package quality

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/bookings" // المتابعة تقرا الحجوزات المنجزة (bookings) — جداولها لازم قبلنا
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ متابعة ما بعد الحجز (قواعد الزبائن ٩ + ٦.٤) ═══
// كل حجز منجز تنخلق إله متابعة تلقائياً، وتتكلّف لأقل واحد حمل بوحدة الجودة. الجودة تتصل خلال يوم:
// تمام (الزبون راضي) · مشكلة (تنفتح شكوى مربوطة بالحجز، بنفس المتصل) · ما يرد (٣ محاولات وتتسكّر).

// FollowupAttempts ٣ محاولات «ما رد» وتتسكّر (ت٥١).
const FollowupAttempts = 3

var errFollowup = httpx.NotFound{Msg: "المتابعة مو موجودة أو مو مكلّف بيها"}

// followupSweep يخلق متابعات الحجوزات المنجزة الجديدة، ويبلّغ بالمتأخر مرة وحدة.
func (s *Service) followupSweep(ctx context.Context) (made, late int, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	// الحجوزات المنجزة من يوم تشغيل المتابعة، بلا اللي راحت للمشاريع (متابعتها بالمشروع)
	rows, err := tx.QueryContext(ctx, `SELECT b.id, b.customer_id, b.done_at, b.done_at + make_interval(secs => qs.followup_hours * 3600)
		FROM bookings b CROSS JOIN quality_settings qs
		WHERE b.status IN ('done','closed') AND b.done_at >= qs.followup_since AND b.holder <> 'projects'
		  AND NOT EXISTS (SELECT 1 FROM quality_followups f WHERE f.booking_id = b.id)
		ORDER BY b.done_at LIMIT 500`)
	if err != nil {
		return 0, 0, err
	}
	type nb struct {
		id, customer string
		done, due    time.Time
	}
	var list []nb
	for rows.Next() {
		var b nb
		if err := rows.Scan(&b.id, &b.customer, &b.done, &b.due); err != nil {
			rows.Close()
			return 0, 0, err
		}
		list = append(list, b)
	}
	rows.Close()
	for _, b := range list {
		who, err := s.pickAssignee(ctx, tx) // يتحسب من جديد لكل وحدة — الحمل يتوزع
		if err != nil {
			return 0, 0, err
		}
		var as any
		if who != "" {
			as = who
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO quality_followups (booking_id, customer_id, done_at, due_at, assignee_id) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			b.id, b.customer, b.done, b.due, as); err != nil {
			return 0, 0, err
		}
		made++
	}
	// ٦.٥ المتأخر: المكلّف ورئيس الجودة (وبلا مكلّف المالك) — مرة وحدة
	lr, err := tx.QueryContext(ctx, `UPDATE quality_followups f SET overdue_sent = true FROM bookings b
		WHERE b.id = f.booking_id AND f.status = 'pending' AND NOT f.overdue_sent AND f.due_at < $1
		RETURNING f.id, b.code, COALESCE(f.assignee_id::text, '')`, s.now())
	if err != nil {
		return 0, 0, err
	}
	type lt struct{ id, code, assignee string }
	var lates []lt
	for lr.Next() {
		var l lt
		if err := lr.Scan(&l.id, &l.code, &l.assignee); err != nil {
			lr.Close()
			return 0, 0, err
		}
		lates = append(lates, l)
	}
	lr.Close()
	if len(lates) > 0 {
		heads, err := s.heads(ctx, tx)
		if err != nil {
			return 0, 0, err
		}
		for _, l := range lates {
			to := append([]string{l.assignee}, heads...)
			if l.assignee == "" {
				o, err := ownerID(ctx, tx)
				if err != nil {
					return 0, 0, err
				}
				to = append(to, o)
			}
			if err := notifyCat(ctx, tx, "followup", to, "⏰ متابعة الحجز "+l.code+": ما انتصل بالزبون خلال مهلته", "/admin/followups?open="+l.id, "fu:"+l.id+":late", true, ""); err != nil {
				return 0, 0, err
			}
			late++
		}
	}
	return made, late, tx.Commit()
}

type FollowupResult string

const (
	FollowOK       FollowupResult = "ok"        // اتصلنا — تمام
	FollowProblem  FollowupResult = "problem"   // اتصلنا — بيه مشكلة ← شكوى
	FollowNoAnswer FollowupResult = "no_answer" // ما رد (محاولة)
)

type FollowupIn struct {
	Result     FollowupResult `json:"result"`
	Note       string         `json:"note"`
	CategoryID string         `json:"categoryId"` // نوع المشكلة (للشكوى)
}

// Followup نتيجة الاتصال. المكلّف بس — والمتابعة بلا مكلّف ياخذها أي واحد من الجودة (تصير عليه).
func (s *Service) Followup(ctx context.Context, by core.Actor, id string, in FollowupIn) (string, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 1900 {
		return "", uerr{Msg: "الملاحظة طويلة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var assignee sql.NullString
	var customer, code string
	var attempts int
	// الزبون المدموج بعد الحجز: الشكوى على الأصلي (مراجعة 12-04 الليل)
	err = tx.QueryRowContext(ctx, `SELECT f.assignee_id, COALESCE(cu.merged_into, cu.id), b.code, f.attempts FROM quality_followups f JOIN bookings b ON b.id = f.booking_id JOIN customers cu ON cu.id = f.customer_id
		WHERE f.id::text = $1 AND f.status = 'pending' FOR UPDATE OF f`, id).Scan(&assignee, &customer, &code, &attempts)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && assignee.Valid && assignee.String != by.ID) {
		return "", errFollowup
	}
	if err != nil {
		return "", err
	}
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	complaint := ""
	switch in.Result {
	case FollowOK:
		_, err = tx.ExecContext(ctx, `UPDATE quality_followups SET status = 'ok', assignee_id = $2, first_call_at = COALESCE(first_call_at, now()), note = $3, decided_by = $2, decided_at = now() WHERE id::text = $1`,
			id, by.ID, nz(in.Note))
	case FollowNoAnswer:
		if attempts+1 >= FollowupAttempts {
			_, err = tx.ExecContext(ctx, `UPDATE quality_followups SET status = 'no_answer', attempts = $3, assignee_id = $2, first_call_at = COALESCE(first_call_at, now()), note = $4, decided_by = $2, decided_at = now() WHERE id::text = $1`,
				id, by.ID, FollowupAttempts, nz(in.Note))
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE quality_followups SET attempts = attempts + 1, assignee_id = $2, first_call_at = COALESCE(first_call_at, now()), note = $3 WHERE id::text = $1`,
				id, by.ID, nz(in.Note))
		}
	case FollowProblem:
		if utf8.RuneCountInString(in.Note) < 5 {
			return "", uerr{Msg: "اكتب شنو المشكلة (تصير وصف الشكوى)"}
		}
		// الشكوى على نفس المتصل — هو اللي سمع الزبون
		complaint, err = s.report(ctx, tx, by, ReportIn{CustomerID: customer, BookingRef: code, CategoryID: in.CategoryID, Description: in.Note}, by.ID)
		if err != nil {
			return "", err
		}
		if err = event(ctx, tx, complaint, "from_followup", by.ID, "من متابعة الحجز "+code); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `UPDATE quality_followups SET status = 'problem', assignee_id = $2, first_call_at = COALESCE(first_call_at, now()), note = $3, complaint_id = $4, decided_by = $2, decided_at = now() WHERE id::text = $1`,
			id, by.ID, in.Note, complaint)
	default:
		return "", uerr{Msg: "النتيجة مو معروفة"}
	}
	if err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActHandle, TargetType: "quality_followup", TargetID: id,
		Changes: map[string]any{"result": in.Result, "booking": code, "complaint": complaint}, Reason: in.Note})); err != nil {
		return "", err
	}
	return complaint, tx.Commit()
}

// AssignFollowup رئيس الجودة يبدّل المكلّف بالمتابعة (لواحد بوحدة الجودة) — بسبب.
func (s *Service) AssignFollowup(ctx context.Context, by core.Actor, id, to, reason string) error {
	reason = strings.TrimSpace(reason)
	if l := utf8.RuneCountInString(reason); l < 3 || l > 1000 {
		return uerr{Msg: "اكتب سبب التبديل"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.inUnit(ctx, tx, to); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE quality_followups SET assignee_id = $2 WHERE id::text = $1 AND status = 'pending' AND assignee_id IS DISTINCT FROM $2`, id, to)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "المتابعة مو موجودة أو محسومة أو هو المكلّف أصلاً"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReassign, TargetType: "quality_followup", TargetID: id, Changes: map[string]any{"assignee": to}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// inUnit المكلّف (تبديل الشكوى أو المتابعة) ماسك كرسي بوحدة الجودة ويگدر يشوف ويعالج (C4).
func (s *Service) inUnit(ctx context.Context, x q, acc string) error {
	unit, err := s.unit(ctx, x)
	if err != nil {
		return err
	}
	var ok bool
	if err := x.QueryRowContext(ctx, `SELECT EXISTS (`+handlersSQL+` AND e.account_id::text = $3 AND `+canOpen("e.account_id", "$1", true)+`)`, clock.Day(s.now()), unit, acc).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "المكلّف لازم ماسك كرسي بوحدة الجودة وعنده صلاحية شوف ومعالجة الشكاوى"}
	}
	return nil
}

// Assignees (L46) اللي يصير ينكلّفون: نفس شرط inUnit — القائمة ما تعرض اختيار ينرفض.
func (s *Service) Assignees(ctx context.Context) ([]Option, error) {
	unit, err := s.unit(ctx, s.DB)
	if err != nil || unit == "" {
		return []Option{}, err
	}
	return s.options(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.id IN (`+handlersSQL+` AND `+canOpen("e.account_id", "$1", true)+`) ORDER BY a.display_name`, clock.Day(s.now()), unit)
}

type FollowupRow struct {
	ID          string     `json:"id"`
	BookingID   string     `json:"bookingId"`
	BookingCode string     `json:"bookingCode"`
	CustomerID  string     `json:"customerId"`
	Customer    string     `json:"customer"`
	Phone       string     `json:"phone"`
	VIP         bool       `json:"vip"`
	Services    string     `json:"services"`
	Leader      *string    `json:"leader"`
	DoneAt      time.Time  `json:"doneAt"`
	DueAt       time.Time  `json:"dueAt"`
	Overdue     bool       `json:"overdue"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	AssigneeID  *string    `json:"assigneeId"`
	Assignee    *string    `json:"assignee"`
	Note        *string    `json:"note"`
	Complaint   *string    `json:"complaint"`
	ComplaintID *string    `json:"complaintId"`
	DecidedAt   *time.Time `json:"decidedAt"`
}

// Followups القائمة: pending (الافتراضي) أو done (آخر 30 يوم). mine = المكلّف بيها أنا.
func (s *Service) Followups(ctx context.Context, by core.Actor, status string, mine bool) ([]FollowupRow, error) {
	where := `f.status = 'pending'`
	switch status {
	case "", "pending":
	case "done":
		where = `f.status <> 'pending' AND f.decided_at > now() - interval '30 days'`
	default:
		return nil, uerr{Msg: "الحالة مو معروفة"}
	}
	args := []any{}
	if mine {
		args = append(args, by.ID)
		where += ` AND f.assignee_id = $1`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, b.id, b.code, cu.id, cu.name, cu.phone, cu.vip,
		COALESCE((SELECT string_agg(DISTINCT sv.name_ar, '، ') FROM booking_lines l JOIN services sv ON sv.id = l.service_id WHERE l.booking_id = b.id AND l.removed_at IS NULL), ''),
		(SELECT a.display_name FROM booking_crew c JOIN accounts a ON a.id = c.account_id WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL),
		f.done_at, f.due_at, f.status, f.attempts, f.assignee_id, aa.display_name, f.note, cm.code, f.complaint_id, f.decided_at
		FROM quality_followups f JOIN bookings b ON b.id = f.booking_id JOIN customers cu ON cu.id = f.customer_id
		LEFT JOIN accounts aa ON aa.id = f.assignee_id LEFT JOIN complaints cm ON cm.id = f.complaint_id
		WHERE `+where+` ORDER BY (f.status = 'pending') DESC, cu.vip DESC, f.due_at LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	out := []FollowupRow{}
	for rows.Next() {
		var r FollowupRow
		if err := rows.Scan(&r.ID, &r.BookingID, &r.BookingCode, &r.CustomerID, &r.Customer, &r.Phone, &r.VIP, &r.Services, &r.Leader,
			&r.DoneAt, &r.DueAt, &r.Status, &r.Attempts, &r.AssigneeID, &r.Assignee, &r.Note, &r.Complaint, &r.ComplaintID, &r.DecidedAt); err != nil {
			return nil, err
		}
		r.Overdue = r.Status == "pending" && now.After(r.DueAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ═══ الصيانة الوقائية (٩): آخر شغل بين ٦ أشهر و٣ سنين، أو شكوتين بسنة، وماكو حجز مفتوح ═══

// PreventiveDecisions كل قرار يخفي الزبون من القائمة لمدة (مثل القديم — بلاغ #55).
var PreventiveDecisions = map[string]struct {
	Label string
	Days  int
}{
	"booked":    {"اتصلت — حجز صيانة", 180},
	"declined":  {"اتصلت — ما يريد", 180},
	"no_answer": {"ما رد", 7},
	"postponed": {"أجّل شهر", 30},
}

type PreventiveRow struct {
	CustomerID    string     `json:"customerId"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	VIP           bool       `json:"vip"`
	LastDone      time.Time  `json:"lastDone"`
	LastBooking   string     `json:"lastBooking"`
	Services      string     `json:"services"`
	Months        int        `json:"months"`
	Complaints    int        `json:"complaints"`
	LastComplaint *time.Time `json:"lastComplaint"`
	Kind          string     `json:"kind"` // late = فات ٦ أشهر · complaints = شكاوى متكررة
}

func (s *Service) Preventive(ctx context.Context) ([]PreventiveRow, error) {
	now := s.now()
	rows, err := s.DB.QueryContext(ctx, `
		WITH fam AS (SELECT id, COALESCE(merged_into, id) AS root FROM customers),
		last AS (
			SELECT DISTINCT ON (fam.root) fam.root, b.done_at, b.code, b.id AS bid
			FROM bookings b JOIN fam ON fam.id = b.customer_id
			WHERE b.status IN ('done','closed') AND b.done_at IS NOT NULL
			ORDER BY fam.root, b.done_at DESC
		), comp AS (
			SELECT fam.root, count(*) AS n, max(c.created_at) AS at FROM complaints c JOIN fam ON fam.id = c.customer_id
			WHERE c.created_at > $1::timestamptz - interval '365 days' GROUP BY 1
		)
		SELECT k.id, k.code, k.name, k.phone, k.vip, l.done_at, l.code,
			COALESCE((SELECT string_agg(DISTINCT sv.name_ar, '، ') FROM booking_lines bl JOIN services sv ON sv.id = bl.service_id WHERE bl.booking_id = l.bid AND bl.removed_at IS NULL), ''),
			(extract(year FROM age($1::timestamptz, l.done_at)) * 12 + extract(month FROM age($1::timestamptz, l.done_at)))::int,
			COALESCE(comp.n, 0)::int, comp.at,
			CASE WHEN l.done_at < $1::timestamptz - interval '6 months' THEN 'late' ELSE 'complaints' END
		FROM last l JOIN customers k ON k.id = l.root LEFT JOIN comp ON comp.root = l.root
		WHERE k.active AND k.merged_into IS NULL
		  AND ((l.done_at < $1::timestamptz - interval '6 months' AND l.done_at > $1::timestamptz - interval '3 years') OR COALESCE(comp.n, 0) >= 2)
		  AND NOT EXISTS (SELECT 1 FROM bookings o JOIN fam f2 ON f2.id = o.customer_id WHERE f2.root = l.root AND o.status IN ('new','waiting','confirmed','in_progress'))
		  AND NOT EXISTS (SELECT 1 FROM quality_preventive_decisions d JOIN fam f3 ON f3.id = d.customer_id WHERE f3.root = l.root AND d.hidden_until > $1::timestamptz)
		ORDER BY k.vip DESC, COALESCE(comp.n, 0) DESC, l.done_at ASC
		LIMIT 300`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PreventiveRow{}
	for rows.Next() {
		var r PreventiveRow
		if err := rows.Scan(&r.CustomerID, &r.Code, &r.Name, &r.Phone, &r.VIP, &r.LastDone, &r.LastBooking, &r.Services, &r.Months, &r.Complaints, &r.LastComplaint, &r.Kind); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) DecidePreventive(ctx context.Context, by core.Actor, customer, decision, note string) error {
	d, ok := PreventiveDecisions[decision]
	if !ok {
		return uerr{Msg: "القرار مو معروف"}
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	var nn any
	if note != "" {
		nn = note
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO quality_preventive_decisions (customer_id, decision, note, hidden_until, by_id)
		SELECT c.id, $2, $3, $4, $5 FROM customers c WHERE c.id::text = $1 AND c.merged_into IS NULL`,
		customer, decision, nn, s.now().AddDate(0, 0, d.Days), by.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return httpx.NotFound{Msg: "الزبون مو موجود"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActHandle, TargetType: "customer", TargetID: customer,
		Changes: map[string]any{"preventive": decision, "days": d.Days}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ حجز الشكوى (٩): ربط حجز الزبون بالشكوى يخليها «قيد المعالجة» ═══

func (s *Service) LinkBooking(ctx context.Context, by core.Actor, id, bookingCode string) error {
	bookingCode = strings.TrimSpace(strings.ToUpper(bookingCode))
	if bookingCode == "" {
		return uerr{Msg: "اكتب رقم الحجز"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := lockMine(ctx, tx, id, by.ID)
	if err != nil {
		return err
	}
	// الحجز لازم لنفس الزبون (أو مكرراته المدموجة) ومو ملغي
	var bid string
	err = tx.QueryRowContext(ctx, `SELECT b.id FROM bookings b JOIN customers bc ON bc.id = b.customer_id, complaints c JOIN customers cc ON cc.id = c.customer_id
		WHERE c.id::text = $1 AND b.code = $2 AND b.status <> 'cancelled' AND COALESCE(bc.merged_into, bc.id) = COALESCE(cc.merged_into, cc.id)`, id, bookingCode).Scan(&bid)
	if errors.Is(err, sql.ErrNoRows) {
		return uerr{Msg: "الحجز مو موجود، أو ملغي، أو لزبون ثاني"}
	}
	if err != nil {
		return err
	}
	set := `fix_booking_id = $2, updated_at = now()`
	if r.status == "new" {
		set += `, status = 'in_progress', first_contact_at = COALESCE(first_contact_at, now())`
	}
	if _, err := tx.ExecContext(ctx, `UPDATE complaints SET `+set+` WHERE id::text = $1`, id, bid); err != nil {
		return err
	}
	if err := event(ctx, tx, id, "booking_linked", by.ID, "حجز المعالجة "+bookingCode); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActHandle, TargetType: "complaint", TargetID: id, Changes: map[string]any{"fixBooking": bookingCode, "from": r.status}})); err != nil {
		return err
	}
	return tx.Commit()
}
