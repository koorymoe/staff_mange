// Package finance — الأموال (قواعد الأموال — معتمدة 12-03): التدقيق اليومي والاعتماد، الآجل، والإيراد.
package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/bookings" // الحجوزات المنجزة + الميدان (تقرير الليدر وصوره)
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	_ "alamani/internal/apps/projects" // ٦.١ دفعات المشاريع المؤكدة بالإيراد
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB    *sql.DB
	WF    *workflow.Service
	Files *files.Service
	Now   func() time.Time
}

func New(db *sql.DB, wf *workflow.Service, fs *files.Service) *Service {
	return &Service{DB: db, WF: wf, Files: fs, Now: time.Now}
}

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 1000 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return dbErr(err)
	}
	return dbErr(tx.Commit())
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if i := strings.Index(err.Error(), "finance: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("finance: "):]}
	}
	if strings.Contains(err.Error(), "booking_audits_invoice_once") {
		return uerr{Msg: "رقم الفاتورة معتمد على حجز ثاني"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func (s *Service) holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(act))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) owners(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM accounts WHERE kind = 'staff' AND active AND is_owner`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// without القائمة بلا حساب معيّن (صاحب الطلب ما يوصله «يحتاج تدقيقك» على طلبه).
func without(ids []string, id string) []string {
	out := ids[:0:0]
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func notifyAll(ctx context.Context, tx *sql.Tx, to []string, title, link, key string) error {
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "finance", Title: title, Link: link, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

// carried آجل الحجز اللي مو ملغي (يتقفل) ويا مدفوعه الفعال. ينادى والتدقيق مو معتمد = آجل جولة قبل (الحجز انعاد فتحه).
func carried(ctx context.Context, tx *sql.Tx, booking string) (id string, amount, paid int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id, amount FROM credits WHERE booking_id::text = $1 AND status IN ('open','paid') FOR UPDATE`, booking).Scan(&id, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, 0, nil
	}
	if err != nil {
		return
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM credit_payments WHERE credit_id = $1 AND status = 'active'`, id).Scan(&paid)
	return
}

// carryOK الحجز اللي على آجله دفعات: تدقيقه يبقى آجل، وباقيه الجديد ما يقل عن اللي انْدفع.
func carryOK(kind string, expected, received, paid int64) error {
	if paid == 0 {
		return nil
	}
	if kind != "credit" {
		return uerr{Msg: fmt.Sprintf("على الحجز آجل انْدفع منه %d — التدقيق يبقى «آجل»", paid)}
	}
	if expected-received < paid {
		return uerr{Msg: fmt.Sprintf("الباقي الجديد (%d) أقل من المدفوع على الآجل (%d) — صحح المستلم", expected-received, paid)}
	}
	return nil
}

// ═══ ١.١ التدقيق اليومي ═══

// منجز = done، أو مسكّر بالورق (برقم فاتورة) أو باعتماد الآجل/المجاني (resolution = finance، C43). المسكّر «بالتلفون» ماكو منه فلوس.
const doneWhere = `(b.status = 'done' OR (b.status = 'closed' AND (b.invoice_no IS NOT NULL OR b.resolution = 'finance')))`

// المتوقع = مجموع البنود. الحجز المستورد من القديم (source_ref avg:…) بلا ولا بند ← bookings.total (صافي فاتورة الليدر بالقديم):
// بنود الجديد تحتاج سعر ساري برقمه والقديم ما بيه بنود مطابقة (MIGRATION-CSV ٦.٤٠ب). أول بند ينضاف ← يرجع للبنود.
const expectedSQL = `(SELECT CASE WHEN b.source_ref LIKE 'avg:%' AND NOT EXISTS (SELECT 1 FROM booking_lines x WHERE x.booking_id = b.id) THEN b.total
	ELSE COALESCE(sum(l.total), 0) END FROM booking_lines l WHERE l.booking_id = b.id AND l.removed_at IS NULL)`

// oldCollectedSQL المستلم بالقديم (amount_collected) للحجز المستورد — اقتراح للمحاسب بس، ما ينكتب تدقيق.
const oldCollectedSQL = `(SELECT (e.data->>'collected')::bigint FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'imported' AND e.data->>'collected' ~ '^[0-9]{1,15}$' ORDER BY e.id LIMIT 1)`

type Row struct {
	BookingID  string     `json:"bookingId"`
	Code       string     `json:"code"`
	Customer   string     `json:"customer"`
	Leader     *string    `json:"leader"`
	DoneAt     *time.Time `json:"doneAt"`         // مراجعة الهجوم C42: null = انعاد فتحه (ما انجز بعد)
	InvoiceNo  *string    `json:"bookingInvoice"` // من ورق الحجز
	Expected   int64      `json:"expected"`
	Verdict    *string    `json:"verdict"`
	VerdictAr  *string    `json:"verdictAr"`
	Kind       *string    `json:"kind"`
	Received   *int64     `json:"received"`
	Note       *string    `json:"note"`
	Status     *string    `json:"status"` // nil = ما تدقق · audited · approved
	Approved   *string    `json:"approvedInvoice"`
	AuditedBy  *string    `json:"auditedBy"`
	AuditedAt  *time.Time `json:"auditedAt"`
	AuditorID  *string    `json:"-"`
	AuditStale bool       `json:"stale"`        // الحجز انعاد فتحه بعد التدقيق
	OldCollect *int64     `json:"oldCollected"` // مستورد: المستلم بالنظام القديم (اقتراح)
	Systems    string     `json:"systems"`      // المنظومات (خدمات بنود الحجز) — لعمود «المنظومات» بفواتير الليدر
}

const rowCols = `b.id, b.code, c.name,
	(SELECT a.display_name FROM booking_crew k JOIN accounts a ON a.id = k.account_id WHERE k.booking_id = b.id AND k.role = 'leader' AND k.removed_at IS NULL LIMIT 1),
	b.done_at, b.invoice_no, ` + expectedSQL + `, ba.verdict, ba.kind, ba.received, ba.note, ba.status, ba.invoice_no, u.display_name, ba.audited_at, ba.audited_by,
	(ba.booking_id IS NOT NULL AND (NOT ` + doneWhere + ` OR ba.round <> b.round)), ` + oldCollectedSQL + `,
	COALESCE((SELECT string_agg(DISTINCT sv.name_ar, '، ') FROM booking_lines l JOIN services sv ON sv.id = l.service_id WHERE l.booking_id = b.id AND l.removed_at IS NULL), '')
	FROM bookings b JOIN customers c ON c.id = b.customer_id LEFT JOIN booking_audits ba ON ba.booking_id = b.id LEFT JOIN accounts u ON u.id = ba.audited_by`

func scanRow(sc interface{ Scan(...any) error }) (Row, error) {
	var r Row
	err := sc.Scan(&r.BookingID, &r.Code, &r.Customer, &r.Leader, &r.DoneAt, &r.InvoiceNo, &r.Expected, &r.Verdict, &r.Kind, &r.Received, &r.Note, &r.Status, &r.Approved,
		&r.AuditedBy, &r.AuditedAt, &r.AuditorID, &r.AuditStale, &r.OldCollect, &r.Systems)
	if r.Verdict != nil {
		v := VerdictAr[*r.Verdict]
		r.VerdictAr = &v
	}
	return r, err
}

func (s *Service) rows(ctx context.Context, where string, args ...any) ([]Row, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+rowCols+` WHERE `+where+` ORDER BY b.done_at LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Queue (١.١) todo = المنجز اللي ما تدقق (ويا المنعاد فتحه بعد التدقيق) · approval = المطابق بانتظار الاعتماد ·
// mine = بلاغات المحاسب هو (غير مطابق/خطأ سعر) · approved = المعتمد بفترة.
func (s *Service) Queue(ctx context.Context, by core.Actor, which, from, to string) ([]Row, error) {
	switch which {
	case "", "todo":
		return s.rows(ctx, doneWhere+` AND (ba.booking_id IS NULL OR ba.round <> b.round)`)
	case "approval":
		// مراجعة الهجوم C38: ويا المعتمد اللي انعاد فتحه — رئيس الحسابات يشوفه ويسحب اعتماده
		return s.rows(ctx, `(ba.status = 'audited' AND ba.verdict = 'match' AND ba.round = b.round) OR (ba.status = 'approved' AND (NOT `+doneWhere+` OR ba.round <> b.round))`)
	case "mine":
		return s.rows(ctx, `ba.verdict <> 'match' AND ba.audited_by = $1`, by.ID)
	case "approved":
		f, t, err := dayRange(from, to)
		if err != nil {
			return nil, err
		}
		return s.rows(ctx, `ba.status = 'approved' AND ba.approved_at >= $1 AND ba.approved_at < $2`, f, t)
	case "all":
		// «فواتير الليدر» (نقل من القديم 12-10): كل المنجز بفترة (يوم الإنجاز) بكل حالاته
		f, t, err := dayRange(from, to)
		if err != nil {
			return nil, err
		}
		return s.rows(ctx, doneWhere+` AND b.done_at >= $1 AND b.done_at < $2`, f, t)
	}
	return nil, uerr{Msg: "قائمة مو معروفة"}
}

// MonitorBox (١.٤) المراقبة: كل غير المطابق وخطأ السعر ويا اسم الليدر.
func (s *Service) MonitorBox(ctx context.Context) ([]Row, error) {
	return s.rows(ctx, `ba.verdict <> 'match'`)
}

func dayRange(from, to string) (time.Time, time.Time, error) {
	f, err1 := time.ParseInLocation("2006-01-02", from, clock.Baghdad)
	t, err2 := time.ParseInLocation("2006-01-02", to, clock.Baghdad)
	if err1 != nil || err2 != nil || t.Before(f) {
		return f, t, uerr{Msg: "الفترة بصيغة 2026-12-01"}
	}
	return f, t.AddDate(0, 0, 1), nil
}

type AuditIn struct {
	Verdict  string `json:"verdict"`  // match · mismatch · price_error
	Kind     string `json:"kind"`     // normal · credit · free (فاضي = normal)
	Received int64  `json:"received"` // اللي دخل فعلاً
	Note     string `json:"note"`
}

// Audit (١.١) حكم المحاسب على حجز منجز. التعديل قبل الاعتماد نسخة جديدة (١.٣). غير المطابق وخطأ السعر بملاحظة ← المراقبة.
func (s *Service) Audit(ctx context.Context, by core.Actor, booking string, in AuditIn) error {
	in.Note = strings.TrimSpace(in.Note)
	if in.Kind == "" {
		in.Kind = "normal"
	}
	if VerdictAr[in.Verdict] == "" || KindAr[in.Kind] == "" {
		return uerr{Msg: "الحكم مطابق أو غير مطابق أو خطأ بالسعر، والنوع عادي أو آجل أو مجاني"}
	}
	if in.Received < 0 || utf8.RuneCountInString(in.Note) > 1000 {
		return uerr{Msg: "المبلغ ما يكون بالسالب"}
	}
	if in.Verdict != "match" && utf8.RuneCountInString(in.Note) < 3 {
		return uerr{Msg: "غير المطابق وخطأ السعر بملاحظة إجبارية"}
	}
	if in.Kind == "free" && (in.Received != 0 || utf8.RuneCountInString(in.Note) < 3) {
		return uerr{Msg: "المجاني مبلغه صفر وبسبب إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var code string
		var expected int64
		var done bool
		var round int
		err := tx.QueryRowContext(ctx, `SELECT b.code, `+expectedSQL+`, `+doneWhere+`, b.round FROM bookings b WHERE b.id::text = $1 FOR UPDATE OF b`, booking).Scan(&code, &expected, &done, &round)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الحجز مو موجود"}
		}
		if err != nil {
			return err
		}
		if !done {
			return uerr{Msg: "التدقيق للحجز المنجز بس — اللي ما انجز ماكو منه مبلغ"}
		}
		if in.Kind == "credit" && in.Received >= expected {
			return uerr{Msg: "الآجل لازم بيه باقي (المستلم أقل من المتوقع)"}
		}
		var st sql.NullString
		var ver int
		if err := tx.QueryRowContext(ctx, `SELECT status, version FROM booking_audits WHERE booking_id = $1 FOR UPDATE`, booking).Scan(&st, &ver); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// مراجعة الهجوم C26: آجل الجولة القديمة بيه دفعات ينتقل ويا الحجز — التدقيق الجديد يبقى آجل وباقيه ما يقل عن المدفوع
		if st.String != "approved" {
			if _, _, paid, err := carried(ctx, tx, booking); err != nil {
				return err
			} else if err := carryOK(in.Kind, expected, in.Received, paid); err != nil {
				return err
			}
		}
		action := "audit"
		switch {
		case !st.Valid:
			ver = 1
			_, err = tx.ExecContext(ctx, `INSERT INTO booking_audits (booking_id, verdict, kind, expected, received, note, audited_by, round) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				booking, in.Verdict, in.Kind, expected, in.Received, nz(in.Note), by.ID, round)
		case st.String == "approved":
			return uerr{Msg: "التدقيق معتمد — اسحب الاعتماد بسبب أول (الحجز المنعاد فتحه ينسحب اعتماده وينعاد تدقيقه)"}
		default:
			action, ver = "edit", ver+1
			_, err = tx.ExecContext(ctx, `UPDATE booking_audits SET version = $2, verdict = $3, kind = $4, expected = $5, received = $6, note = $7, audited_by = $8, audited_at = now(), round = $9 WHERE booking_id = $1`,
				booking, ver, in.Verdict, in.Kind, expected, in.Received, nz(in.Note), by.ID, round)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_audit_versions (booking_id, version, action, verdict, kind, expected, received, note, by_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			booking, ver, action, in.Verdict, in.Kind, expected, in.Received, nz(in.Note), by.ID); err != nil {
			return err
		}
		if in.Verdict != "match" {
			to, err := s.holders(ctx, tx, ActMonitor)
			if err != nil {
				return err
			}
			// مراجعة الهجوم L39: محد ماسك المراقبة = البلاغ للمالك، ما يضيع
			if len(to) == 0 {
				if to, err = s.owners(ctx, tx); err != nil {
					return err
				}
			}
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("تدقيق %s: %s — %s", code, VerdictAr[in.Verdict], in.Note), "/admin/finance-monitor", fmt.Sprintf("fin-flag:%s:%d", booking, ver)); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActAudit, "booking_audit", booking, in, in.Note)
	})
}

// Approve (١.٢) المطابق ينعتمد برقم فاتورة (من ورق الحجز أو يكتبه)، والآجل والمجاني بلا رقم. الآجل يفتح دين بالباقي (٢.١).
func (s *Service) Approve(ctx context.Context, by core.Actor, booking, invoice string) error {
	invoice = strings.TrimSpace(invoice)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, verdict, kind string
		var ver int
		var expected, received int64
		var bookInv sql.NullString
		var done bool
		var customer, auditor string
		err := tx.QueryRowContext(ctx, `SELECT ba.status, ba.verdict, ba.kind, ba.version, ba.expected, ba.received, b.invoice_no, `+doneWhere+` AND ba.round = b.round, b.customer_id, ba.audited_by
			FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id WHERE ba.booking_id::text = $1 FOR UPDATE OF ba, b`, booking).
			Scan(&st, &verdict, &kind, &ver, &expected, &received, &bookInv, &done, &customer, &auditor)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الحجز ما تدقق بعد"}
		}
		if err != nil {
			return err
		}
		switch {
		case st == "approved":
			return uerr{Msg: "معتمد من قبل"}
		case verdict != "match":
			return uerr{Msg: "الاعتماد للمطابق بس — غير المطابق يتصلّح بتدقيق جديد"}
		case !done:
			return uerr{Msg: "الحجز انعاد فتحه — دققه من جديد"}
		case auditor == by.ID && !by.IsOwner: // مراجعة الهجوم C27: اللي يدقق ما يعتمد (مثل المصاريف والدوّار)
			return uerr{Msg: "انت دققت هالحجز — الاعتماد من شخص ثاني"}
		}
		if invoice == "" && bookInv.Valid {
			invoice = bookInv.String
		}
		if kind == "normal" && invoice == "" {
			return uerr{Msg: "الاعتماد برقم فاتورة (إلا الآجل والمجاني)"}
		}
		if utf8.RuneCountInString(invoice) > 60 {
			return uerr{Msg: "رقم الفاتورة طويل"}
		}
		if invoice != "" && InvoiceKey(invoice) == "" { // C44 جولة ٣: رموز مخفية أو فواصل بس = مو رقم
			return uerr{Msg: "رقم الفاتورة لازم بيه حرف أو رقم"}
		}
		if invoice != "" {
			// مراجعة الهجوم C44: الرقم ما يتكرر بين المصدرين (ورق الحجوزات الثانية + المعتمد) — بمفتاح القاعدة الوحيد
			// invoice_key = InvoiceKey (حروف وأرقام بس). الـtrigger يعيد الفحص بقفل (طلبين سوا).
			var other sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT invoice_taken($1::uuid, $2)`, booking, invoice).Scan(&other)
			if err == nil && other.Valid {
				return uerr{Msg: "رقم الفاتورة مستعمل على الحجز " + other.String}
			}
			if err != nil {
				return err
			}
		}
		ver++
		if _, err := tx.ExecContext(ctx, `UPDATE booking_audits SET version = $2, status = 'approved', invoice_no = $3, approved_by = $4, approved_at = now() WHERE booking_id::text = $1`,
			booking, ver, nz(invoice), by.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_audit_versions (booking_id, version, action, verdict, kind, expected, received, invoice_no, by_id) VALUES ($1, $2, 'approve', $3, $4, $5, $6, $7, $8)`,
			booking, ver, verdict, kind, expected, received, nz(invoice), by.ID); err != nil {
			return err
		}
		// مراجعة الهجوم C43: الاعتماد برقم فاتورة = الورق كامل ← الحجز يتسكّر بنفس المعاملة (ما يبقى بـ«الورق الناقص»)
		if err := bookings.CloseFromAudit(ctx, tx, booking, invoice, by.ID); err != nil {
			return err
		}
		changes := map[string]any{"invoice": invoice}
		cid, amount, paid, err := carried(ctx, tx, booking)
		if err != nil {
			return err
		}
		if err := carryOK(kind, expected, received, paid); err != nil {
			return err
		}
		switch {
		case kind == "credit" && cid == "": // ٢.١ الآجل ينفتح بالباقي (والمسحوب قبل انلغى، فينفتح من جديد)
			if _, err := tx.ExecContext(ctx, `INSERT INTO credits (booking_id, customer_id, amount, opened_by) VALUES ($1, $2, $3, $4)`, booking, customer, expected-received, by.ID); err != nil {
				return err
			}
		case kind == "credit":
			// C26: آجل الجولة القديمة يبقى ويا دفعاته، ومبلغه يصير باقي التدقيق الجديد (ما يقل عن المدفوع — trigger)
			left := expected - received
			if _, err := tx.ExecContext(ctx, `SELECT set_config('finance.carry', 'on', true)`); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = $2, status = CASE WHEN $3::bigint = $2::bigint THEN 'paid' ELSE 'open' END,
				closed_at = CASE WHEN $3::bigint = $2::bigint THEN COALESCE(closed_at, now()) END WHERE id = $1`, cid, left, paid); err != nil {
				return err
			}
			changes["credit"] = map[string]any{"id": cid, "from": amount, "to": left, "paid": paid}
		case cid != "": // بلا دفعات (carryOK) — التدقيق الجديد مو آجل فينلغى
			if _, err := tx.ExecContext(ctx, `UPDATE credits SET status = 'void', reason = 'انعاد تدقيق الحجز بلا آجل', closed_at = now() WHERE id = $1`, cid); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActApprove, "booking_audit", booking, changes, "")
	})
}

// Withdraw (١.٢) سحب الاعتماد بسبب إجباري — ما يمحي شي (النسخ تبقى). آجل بيه دفعات ما ينسحب قبل إلغائها.
func (s *Service) Withdraw(ctx context.Context, by core.Actor, booking, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, verdict, kind string
		var ver int
		var expected, received int64
		var inv sql.NullString
		var stale bool
		err := tx.QueryRowContext(ctx, `SELECT ba.status, ba.verdict, ba.kind, ba.version, ba.expected, ba.received, ba.invoice_no, NOT `+doneWhere+` OR ba.round <> b.round
			FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id WHERE ba.booking_id::text = $1 FOR UPDATE OF ba`, booking).
			Scan(&st, &verdict, &kind, &ver, &expected, &received, &inv, &stale)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && st != "approved") {
			return uerr{Msg: "السحب للمعتمد بس"}
		}
		if err != nil {
			return err
		}
		if kind == "credit" {
			// مراجعة 12-04: نقفل الآجل قبل العد (نفس ترتيب Pay) — والمسدد ما ينسحب (بيه دفعات)
			cid, _, paid, err := carried(ctx, tx, booking)
			if err != nil {
				return err
			}
			switch {
			case paid > 0 && stale:
				// مراجعة الهجوم C26: الحجز انعاد فتحه — الآجل يبقى ويا دفعاته الحقيقية (ما تنلغى) وينتقل للتدقيق الجديد
			case paid > 0:
				return uerr{Msg: "الآجل بيه دفعات — ألغها بسبب أول"}
			case cid != "":
				if _, err := tx.ExecContext(ctx, `UPDATE credits SET status = 'void', reason = $2, closed_at = now() WHERE id = $1`, cid, reason); err != nil {
					return err
				}
			}
		}
		ver++
		if _, err := tx.ExecContext(ctx, `UPDATE booking_audits SET version = $2, status = 'audited', invoice_no = NULL, approved_by = NULL, approved_at = NULL WHERE booking_id::text = $1`, booking, ver); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_audit_versions (booking_id, version, action, verdict, kind, expected, received, invoice_no, reason, by_id) VALUES ($1, $2, 'withdraw', $3, $4, $5, $6, $7, $8, $9)`,
			booking, ver, verdict, kind, expected, received, inv, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActApprove, "booking_audit", booking, map[string]any{"withdraw": true}, reason)
	})
}

type Version struct {
	Version   int       `json:"version"`
	Action    string    `json:"action"`
	Verdict   string    `json:"verdict"`
	Kind      string    `json:"kind"`
	Expected  int64     `json:"expected"`
	Received  int64     `json:"received"`
	Note      *string   `json:"note"`
	InvoiceNo *string   `json:"invoiceNo"`
	Reason    *string   `json:"reason"`
	By        string    `json:"by"`
	At        time.Time `json:"at"`
}

type AuditDetail struct {
	Row
	Lines    []Line    `json:"lines"` // بنود الحجز (للمطابقة)
	Versions []Version `json:"versions"`
	// C27: هو اللي دقق — الاعتماد من غيره
	SelfAudited bool `json:"selfAudited"`
}

type Line struct {
	Service string  `json:"service"`
	Item    string  `json:"item"`
	Qty     float64 `json:"qty"`
	Total   int64   `json:"total"`
}

// Detail للمطابقة والطباعة: بنود الحجز، ونسخ التدقيق كلها (ما تنمحي).
// Field (FINANCE ١.٤): المحاسب يشوف تقرير الليدر وصور «بعد الشغل» قبل ما يدقق — للحجز اللي بالتدقيق بس.
func (s *Service) Field(ctx context.Context, booking string) (bookings.Field, error) {
	if err := s.auditable(ctx, booking); err != nil {
		return bookings.Field{}, err
	}
	return bookings.FieldOf(ctx, s.DB, booking)
}

func (s *Service) FieldPhoto(ctx context.Context, booking, file string) error {
	if err := s.auditable(ctx, booking); err != nil {
		return err
	}
	return bookings.PhotoIn(ctx, s.DB, booking, file)
}

// Flagged مراجعة الهجوم L39: «فتح» بصندوق البلاغات — المراقبة تقرا الحجز المبلّغ (غير مطابق/خطأ سعر) بس، قراءة.
func (s *Service) Flagged(ctx context.Context, booking string) error {
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_audits WHERE booking_id::text = $1 AND verdict <> 'match')`, booking).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الحجز مو بالبلاغات"}
	}
	return nil
}

func (s *Service) auditable(ctx context.Context, booking string) error {
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bookings b WHERE b.id::text = $1
		AND (`+doneWhere+` OR EXISTS (SELECT 1 FROM booking_audits ba WHERE ba.booking_id = b.id)))`, booking).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الحجز مو بالتدقيق"}
	}
	return nil
}

func (s *Service) Detail(ctx context.Context, by core.Actor, booking string) (AuditDetail, error) {
	var d AuditDetail
	// مراجعة الهجوم C42: الحجز اللي مو بالتدقيق نفس المو موجود (404)
	if err := s.auditable(ctx, booking); err != nil {
		return d, err
	}
	r, err := scanRow(s.DB.QueryRowContext(ctx, `SELECT `+rowCols+` WHERE b.id::text = $1`, booking))
	if errors.Is(err, sql.ErrNoRows) {
		return d, httpx.NotFound{Msg: "الحجز مو موجود"}
	}
	if err != nil {
		return d, err
	}
	d.Row = r
	d.SelfAudited = r.AuditorID != nil && *r.AuditorID == by.ID && !by.IsOwner
	rows, err := s.DB.QueryContext(ctx, `SELECT sv.name_ar, l.item_name, l.qty::float8, l.total FROM booking_lines l JOIN services sv ON sv.id = l.service_id
		WHERE l.booking_id::text = $1 AND l.removed_at IS NULL ORDER BY l.id`, booking)
	if err != nil {
		return d, err
	}
	d.Lines = []Line{}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.Service, &l.Item, &l.Qty, &l.Total); err != nil {
			rows.Close()
			return d, err
		}
		d.Lines = append(d.Lines, l)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT v.version, v.action, v.verdict, v.kind, v.expected, v.received, v.note, v.invoice_no, v.reason, a.display_name, v.at
		FROM booking_audit_versions v JOIN accounts a ON a.id = v.by_id WHERE v.booking_id::text = $1 ORDER BY v.id`, booking)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Versions = []Version{}
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.Version, &v.Action, &v.Verdict, &v.Kind, &v.Expected, &v.Received, &v.Note, &v.InvoiceNo, &v.Reason, &v.By, &v.At); err != nil {
			return d, err
		}
		d.Versions = append(d.Versions, v)
	}
	return d, rows.Err()
}
