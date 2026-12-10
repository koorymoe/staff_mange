// Package projects — المشاريع (قواعد المشاريع — معتمدة 12-03): المراحل، الصلاحيات، الاستلام من الحجز، العرض والعقد والدفعات.
package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/bookings" // ٣.١ الحجز المحوّل · ٥.١ فحص التعارض
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/media"
	"alamani/internal/apps/notifications"
	_ "alamani/internal/apps/quotations" // ٤.١ العرض المربوط
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: ContractFlow, App: "projects", LabelAr: "تعديل عقد مشروع موقّع", AmountLabel: "دينار", OnClose: onContractClose})
}

type Service struct {
	DB       *sql.DB
	WF       *workflow.Service
	Auth     core.Authorizer
	Files    *files.Service
	Bookings *bookings.Service // ٥.١ خيارات الكادر (مشغول/إجازة) — اختياري
	Media    *media.Service    // ت٦٨ «📸 إعلام»: التحويل للتصوير — اختياري
	Now      func() time.Time
}

func New(db *sql.DB, wf *workflow.Service, auth core.Authorizer, fs *files.Service) *Service {
	return &Service{DB: db, WF: wf, Auth: auth, Files: fs, Now: time.Now}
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
	if i := strings.Index(err.Error(), "projects: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("projects: "):]}
	}
	if strings.Contains(err.Error(), "projects_quotation_id_key") {
		return uerr{Msg: "العرض مربوط بمشروع ثاني"}
	}
	if strings.Contains(err.Error(), "projects_booking_id_key") {
		return uerr{Msg: "الحجز مربوط بمشروع ثاني (حجز واحد = مشروع واحد)"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: "project", TargetID: id, Changes: ch, Reason: reason}))
}

// event يسجل الحركة ويصفّر عداد الواكف (٦.١).
func event(ctx context.Context, tx *sql.Tx, project, kind, from, to, note, by string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, from_v, to_v, note, by_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		project, kind, nz(from), nz(to), nz(note), nz(by)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE projects SET last_move_at = now() WHERE id = $1 AND status IN ('active','hold')`, project)
	return err
}

// ═══ ٢ الدرجات والوصول ═══

type Level int

const (
	LevelNone Level = iota
	LevelOwn        // مشاريعه
	LevelAll        // كل المشاريع
)

func (s *Service) Level(ctx context.Context, a core.Actor) Level {
	if a.Kind == core.Staff && a.IsOwner {
		return LevelAll
	}
	if s.Auth != nil && s.Auth.Authorize(ctx, a, ActAll, nil).Allow {
		return LevelAll
	}
	if s.Auth != nil && s.Auth.Authorize(ctx, a, ActOwn, nil).Allow {
		return LevelOwn
	}
	return LevelNone
}

type access int

const (
	noAccess   access = iota
	readAccess        // مراجعة 12-04: المراقبة تقرا بس (ما ترفع صور ولا تقارير — تصفّر عدّاد الوكوف)
	viewAccess
	manageAccess
)

type head struct {
	id, code, owner, customer, status string
	stage                             int
	signed                            bool
	quote                             sql.NullString
}

// link رابط تبليغ المشروع: «مشاريعي» تفتح أي مشروع يوصله open — فكل من يتبلّغ (وعنده وصول) يفتحه، بلا شرط projects.own (C16/C18).
func link(project string) string { return "/me/projects?id=" + project }

// viewerSQL (٢.١) «موجّه إله» يشوف ويرفع صور وتقارير: موجّه إله بالاسم، أو كادر زيارة موافق عليها أو تمّت (٥.١ — C16).
// شرط واحد للفتح (open) وقائمة «مشاريعي».
func viewerSQL(p, acc string) string {
	return `(EXISTS (SELECT 1 FROM project_viewers pv WHERE pv.project_id = ` + p + ` AND pv.account_id = ` + acc + ` AND pv.active)
		OR EXISTS (SELECT 1 FROM project_visit_crew vc JOIN project_visits vv ON vv.id = vc.visit_id
			WHERE vv.project_id = ` + p + ` AND vc.account_id = ` + acc + ` AND vv.status IN ('approved','done')))`
}

// engHeadsSQL مدير الهندسية: ماسكين أعلى كرسي بوحدة eng بالهيكل الفعال اليوم (٦.٢ التصعيد · ٤.٢ تعديل العقد).
func engHeadsSQL(day string) string {
	return `WITH eh AS (SELECT e.account_id, p.authority_rank FROM org_effective_assignments(` + day + `) e JOIN org_positions p ON p.id = e.position_id
			JOIN org_units u ON u.id = e.unit_id JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = 'eng')
		SELECT account_id FROM eh WHERE authority_rank = (SELECT max(authority_rank) FROM eh)`
}

// readerSQL يقرا بس (C18): مدير الهندسية على المشروع اللي انصعّد (٦.٢)، واللي ينتظر قراره تعديل العقد (٤.٢ — كرسيه أو وكيله).
func readerSQL(p, acc, day string) string {
	return `((` + acc + ` IN (` + engHeadsSQL(day) + `) AND EXISTS (SELECT 1 FROM project_escalations px WHERE px.project_id = ` + p + `))
		OR EXISTS (SELECT 1 FROM project_contract_changes cc JOIN workflow_requests w ON w.subject_id = cc.id::text AND w.flow = '` + ContractFlow + `' AND w.status = 'pending'
			WHERE cc.project_id = ` + p + ` AND cc.status = 'pending' AND w.step_position IN (
				SELECT position_id FROM org_effective_assignments(` + day + `) WHERE account_id = ` + acc + `
				UNION SELECT ps.predecessor_id FROM org_effective_assignments(` + day + `) e JOIN org_positions ps ON ps.id = e.position_id
					WHERE e.account_id = ` + acc + ` AND ps.predecessor_id IS NOT NULL)))`
}

// open يقفل المشروع ويحدد الوصول: الكل/صاحبه = يدير · موجّه إله = يشوف · غيره = «مو موجود» (٢.٢).
func (s *Service) open(ctx context.Context, tx *sql.Tx, by core.Actor, id string, need access) (head, access, error) {
	var h head
	err := tx.QueryRowContext(ctx, `SELECT id, code, owner_id, customer_id, status, stage, contract_signed_at IS NOT NULL, quotation_id FROM projects WHERE id::text = $1 FOR UPDATE`, id).
		Scan(&h.id, &h.code, &h.owner, &h.customer, &h.status, &h.stage, &h.signed, &h.quote)
	if errors.Is(err, sql.ErrNoRows) {
		return h, noAccess, httpx.NotFound{Msg: "المشروع مو موجود"}
	}
	if err != nil {
		return h, noAccess, err
	}
	acc := noAccess
	switch lv := s.Level(ctx, by); {
	case lv == LevelAll, lv == LevelOwn && h.owner == by.ID:
		acc = manageAccess
	case h.owner == by.ID:
		acc = viewAccess
	default:
		var view, read bool
		if err := tx.QueryRowContext(ctx, `SELECT `+viewerSQL("$1::uuid", "$2::uuid")+`, `+readerSQL("$1::uuid", "$2::uuid", "$3::date"), h.id, by.ID, s.today()).Scan(&view, &read); err != nil {
			return h, noAccess, err
		}
		switch {
		case view:
			acc = viewAccess
		case read, s.Auth != nil && s.Auth.Authorize(ctx, by, ActMonitor, nil).Allow:
			acc = readAccess // ٦.٢ المراقبة تشوف
		}
	}
	if acc < need {
		return h, acc, httpx.NotFound{Msg: "المشروع مو موجود"}
	}
	return h, acc, nil
}

// closeOpen مراجعة 12-04: المشروع انحسم (مكتمل/مرفوض) ← تعديل العقد المعلّق ينسحب، الزيارات المعلّقة/الموافقة تنلغي (الكادر يتحرر)، والمهلة المفتوحة تتسكّر «انحققت».
func (s *Service) closeOpen(ctx context.Context, tx *sql.Tx, by core.Actor, project, reason string) error {
	var wf sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT w.id FROM project_contract_changes c JOIN workflow_requests w ON w.subject_id = c.id::text AND w.flow = 'projects.contract_change' AND w.status = 'pending'
		WHERE c.project_id = $1 AND c.status = 'pending'`, project).Scan(&wf); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if wf.Valid && s.WF != nil {
		if err := s.WF.WithdrawFor(ctx, tx, by, wf.String, reason); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE project_visits SET status = 'cancelled', reason = $2 WHERE project_id = $1 AND status IN ('pending','approved') AND day >= $3`, project, reason, s.today()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE project_deadlines SET status = 'met', closed_at = now() WHERE project_id = $1 AND status = 'open'`, project)
	return err
}

func live(h head) error {
	if h.status == "rejected" || h.status == "done" {
		return uerr{Msg: "المشروع " + StatusAr[h.status] + " — ما يتحرك"}
	}
	return nil
}

func (s *Service) notifyHeads(ctx context.Context, tx *sql.Tx, title, link, key string, extra ...string) error {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(ActAll))
	if err != nil {
		return err
	}
	to := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		to[v] = true
	}
	rows.Close()
	for _, x := range extra {
		if x != "" {
			to[x] = true
		}
	}
	for a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "projects", Title: title, Link: link, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ الإنشاء ═══

type CreateIn struct {
	NameAr     string `json:"nameAr"`
	CustomerID string `json:"customerId"`
	Notes      string `json:"notes"`
	OwnerID    string `json:"ownerId"`    // للكل بس — فاضي = اللي سواه
	WorkTypeID string `json:"workTypeId"` // نوع العمل (اختياري، من القائمة)
}

func nextCode(ctx context.Context, tx *sql.Tx, day time.Time) (string, error) {
	var n int
	err := tx.QueryRowContext(ctx, `INSERT INTO project_counters (year, last) VALUES ($1, 1)
		ON CONFLICT (year) DO UPDATE SET last = project_counters.last + 1 RETURNING last`, day.Year()).Scan(&n)
	return fmt.Sprintf("PRJ-%d-%04d", day.Year(), n), err
}

func (s *Service) create(ctx context.Context, tx *sql.Tx, by core.Actor, in CreateIn, booking string) (string, string, error) {
	in.NameAr, in.Notes = strings.Join(strings.Fields(in.NameAr), " "), strings.TrimSpace(in.Notes)
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 160 {
		return "", "", uerr{Msg: "اسم المشروع من 2 لـ160 حرف"}
	}
	if utf8.RuneCountInString(in.Notes) > 2000 {
		return "", "", uerr{Msg: "الملاحظات طويلة"}
	}
	lv := s.Level(ctx, by)
	if lv == LevelNone {
		return "", "", httpx.NotFound{Msg: "مو موجود"}
	}
	owner := by.ID
	if in.OwnerID != "" && in.OwnerID != by.ID {
		if lv != LevelAll {
			return "", "", uerr{Msg: "توجيه المشروع لغيرك للرئيس والنائب"}
		}
		if err := s.checkMember(ctx, tx, in.OwnerID); err != nil {
			return "", "", err
		}
		owner = in.OwnerID
	}
	if err := customers.Check(ctx, tx, in.CustomerID); err != nil {
		return "", "", err
	}
	if err := checkWorkType(ctx, tx, in.WorkTypeID); err != nil {
		return "", "", err
	}
	code, err := nextCode(ctx, tx, s.today())
	if err != nil {
		return "", "", err
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO projects (code, name_ar, customer_id, booking_id, owner_id, notes, created_by, work_type_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		code, in.NameAr, in.CustomerID, nz(booking), owner, nz(in.Notes), by.ID, nz(strings.TrimSpace(in.WorkTypeID))).Scan(&id); err != nil {
		return "", "", err
	}
	if err := event(ctx, tx, id, "stage", "", "1", in.Notes, by.ID); err != nil {
		return "", "", err
	}
	if owner != by.ID {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: owner, Category: "projects", Title: "انوجّه إلك مشروع " + code + ": " + in.NameAr, Link: link(id)}); err != nil {
			return "", "", err
		}
	}
	return id, code, record(ctx, tx, by, ActOwn, id, map[string]any{"code": code, "owner": owner, "booking": booking}, "")
}

// checkMember صاحب المشروع لازم موظف فعال عنده projects.own.
func (s *Service) checkMember(ctx context.Context, tx *sql.Tx, account string) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active
		AND (a.is_owner OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action IN ($3, $4))))`, account, s.today(), string(ActOwn), string(ActAll)).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "الموجّه إله لازم عضو بإدارة المشاريع"}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, by core.Actor, in CreateIn) (string, string, error) {
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, code, err = s.create(ctx, tx, by, in, "")
		return err
	})
	return id, code, err
}

// ═══ ٣.١ صندوق المشاريع: الحجوزات المحوّلة ═══

// Inbound (يتربط بـbookings.Service.ToProjects) يبلّغ المشاريع بحجز انحوّل إلهم.
func (s *Service) Inbound(ctx context.Context, tx *sql.Tx, booking, code, reason string) error {
	// جولة ٤ (C3): الرابط صفحة المشاريع (projects.own) — فيوصل لأعضاء المشاريع بس، مو لماسك projects.all بلاها
	for _, a := range s.members(ctx, tx) {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "projects", Title: "انحوّل للمشاريع حجز " + code + ": " + reason,
			Link: "/admin/projects?inbox=1", EventKey: "prj-in:" + booking}); err != nil {
			return err
		}
	}
	return nil
}

// members أعضاء المشاريع (projects.own) — يستلمون من الصندوق.
func (s *Service) members(ctx context.Context, tx *sql.Tx) []string {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(ActOwn))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if rows.Scan(&v) == nil {
			out = append(out, v)
		}
	}
	return out
}

type InboxRow struct {
	BookingID   string    `json:"bookingId"`
	Code        string    `json:"code"`
	CustomerID  string    `json:"customerId"`
	Customer    string    `json:"customer"`
	Phone       string    `json:"phone"`
	Reason      *string   `json:"reason"`
	By          *string   `json:"by"`
	At          time.Time `json:"at"`
	BookingNote *string   `json:"notes"`
}

func (s *Service) Inbox(ctx context.Context) ([]InboxRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT b.id, b.code, c.id, c.name, c.phone,
		(SELECT e.reason FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1),
		(SELECT a.display_name FROM booking_events e JOIN accounts a ON a.id = e.by_id WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1),
		COALESCE((SELECT e.at FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1), b.created_at), b.notes
		FROM bookings b JOIN customers c ON c.id = b.customer_id
		WHERE b.holder = 'projects' AND b.status NOT IN ('cancelled','closed') AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.booking_id = b.id)
		ORDER BY 8`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxRow{}
	for rows.Next() {
		var x InboxRow
		if err := rows.Scan(&x.BookingID, &x.Code, &x.CustomerID, &x.Customer, &x.Phone, &x.Reason, &x.By, &x.At, &x.BookingNote); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type ReceiveIn struct {
	ProjectID string `json:"projectId"` // يربطه بمشروع موجود — أو فاضي = مشروع جديد
	NameAr    string `json:"nameAr"`
	Notes     string `json:"notes"`
}

// Receive (٣.١) يستلم الحجز: مشروع جديد بزبون الحجز، أو ربط بمشروع موجود لنفس الزبون. حجز واحد = مشروع واحد.
func (s *Service) Receive(ctx context.Context, by core.Actor, booking string, in ReceiveIn) (string, error) {
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var code, customer, holder, st string
		err := tx.QueryRowContext(ctx, `SELECT code, customer_id, holder, status FROM bookings WHERE id::text = $1 FOR UPDATE`, booking).Scan(&code, &customer, &holder, &st)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && holder != "projects") {
			return httpx.NotFound{Msg: "الحجز مو بصندوق المشاريع"}
		}
		if err != nil {
			return err
		}
		if st == "cancelled" || st == "closed" {
			return uerr{Msg: "الحجز ملغي أو مسكّر"}
		}
		if in.ProjectID == "" {
			id, _, err = s.create(ctx, tx, by, CreateIn{NameAr: in.NameAr, CustomerID: customer, Notes: in.Notes}, booking)
			return err
		}
		h, _, err := s.open(ctx, tx, by, in.ProjectID, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if h.customer != customer {
			return uerr{Msg: "الحجز لزبون ثاني"}
		}
		res, err := tx.ExecContext(ctx, `UPDATE projects SET booking_id = $2 WHERE id = $1 AND booking_id IS NULL`, h.id, booking)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المشروع مربوط بحجز ثاني (حجز واحد = مشروع واحد)"}
		}
		id = h.id
		if err := event(ctx, tx, h.id, "booking", "", code, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"booking": booking}, "")
	})
	return id, err
}

// ═══ ١ المراحل ═══

// Advance (١.١) المرحلة اللي بعدها — وحدة وحدة. «مكتمل» (٤.٥) بس بقيمة عقد ودفعة مؤكدة، والباقي بسبب.
func (s *Service) Advance(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if h.status == "hold" {
			return uerr{Msg: "المشروع بانتظار الزبون — رجّعه أول"}
		}
		to := h.stage + 1
		if to == 8 {
			value, _, err := contractValue(ctx, tx, h.id)
			if err != nil {
				return err
			}
			if value == nil {
				return uerr{Msg: "ما يكتمل بلا قيمة عقد (عرض مقبول)"}
			}
			var pendingChange bool // مراجعة 12-04 (٤.٢): ٤.٥ ينحسب على القيمة الأخيرة
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project_contract_changes WHERE project_id = $1 AND status = 'pending')`, h.id).Scan(&pendingChange); err != nil {
				return err
			}
			if pendingChange {
				return uerr{Msg: "بيه تعديل عقد ينتظر الموافقة — احسمه أول"}
			}
			var paid int64
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0), count(*) FROM project_payments WHERE project_id = $1 AND status = 'confirmed'`, h.id).Scan(&paid, &n); err != nil {
				return err
			}
			if n == 0 {
				return uerr{Msg: "ما يكتمل بلا دفعة مؤكدة وحدة عالأقل"}
			}
			if paid < *value {
				if _, err := reasonOK(reason); err != nil {
					return uerr{Msg: fmt.Sprintf("الباقي %d غير مدفوع — اكتب السبب", *value-paid)}
				}
			} else {
				reason = ""
			}
			// L44: سبب الحالة الجانبية القديم (الاستئناف/التوقف) ما يبقى على المكتمل — سببه بالسجل
			_, err = tx.ExecContext(ctx, `UPDATE projects SET stage = 8, status = 'done', reason = NULL, unpaid_reason = $2, closed_at = now() WHERE id = $1`, h.id, nz(reason))
			if err != nil {
				return err
			}
			if err := s.closeOpen(ctx, tx, by, h.id, "المشروع اكتمل"); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE projects SET stage = $2 WHERE id = $1`, h.id, to); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "stage", fmt.Sprint(h.stage), fmt.Sprint(to), reason, by.ID); err != nil {
			return err
		}
		if to == 8 {
			if err := s.notifyHeads(ctx, tx, "اكتمل المشروع "+h.code, link(h.id), "prj-done:"+h.id); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"stage": to}, reason)
	})
}

// Back (١.١) يرجع لمرحلة قبلها بسبب.
func (s *Service) Back(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if h.status == "hold" { // مراجعة 12-04 (١.٢): الاستئناف يرجع لنفس المرحلة
			return uerr{Msg: "المشروع بانتظار الزبون — استأنفه أول"}
		}
		if h.stage <= 1 {
			return uerr{Msg: "هاي أول مرحلة"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET stage = $2 WHERE id = $1`, h.id, h.stage-1); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "stage", fmt.Sprint(h.stage), fmt.Sprint(h.stage-1), reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"stage": h.stage - 1}, reason)
	})
}

// SetStatus (١.٢) hold «بانتظار الزبون» بسبب · resume يرجع لنفس المرحلة · reject نهائي بسبب.
func (s *Service) SetStatus(ctx context.Context, by core.Actor, id, action, reason string) error {
	if action != "resume" {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		to := map[string]string{"hold": "hold", "resume": "active", "reject": "rejected"}[action]
		switch {
		case to == "":
			return uerr{Msg: "إجراء مو معروف"}
		case action == "hold" && h.status == "hold", action == "resume" && h.status != "hold":
			return uerr{Msg: "المشروع " + StatusAr[h.status]}
		}
		q := `UPDATE projects SET status = $2, reason = $3 WHERE id = $1`
		if to == "rejected" {
			q = `UPDATE projects SET status = $2, reason = $3, closed_at = now() WHERE id = $1`
		}
		col := nz(reason)
		if to == "active" { // L44: «يرجع يمشي» يشيل سبب التوقف (الملاحظة تنكتب بالسجل)
			col = nil
		}
		if _, err := tx.ExecContext(ctx, q, h.id, to, col); err != nil {
			return err
		}
		if to == "rejected" {
			if err := s.closeOpen(ctx, tx, by, h.id, "المشروع انرفض: "+reason); err != nil {
				return err
			}
		}
		if err := event(ctx, tx, h.id, "status", h.status, to, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"status": to}, reason)
	})
}

// Assign (٢.١) الرئيس والنائب يوجّهون المشروع لعضو.
func (s *Service) Assign(ctx context.Context, by core.Actor, id, owner string) error {
	if s.Level(ctx, by) != LevelAll {
		return httpx.NotFound{Msg: "مو موجود"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if err := s.checkMember(ctx, tx, owner); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET owner_id = $2 WHERE id = $1`, h.id, owner); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "owner", h.owner, owner, "", by.ID); err != nil {
			return err
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: owner, Category: "projects", Title: "انوجّه إلك المشروع " + h.code, Link: link(h.id)}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActAll, h.id, map[string]any{"owner": owner}, "")
	})
}

// SetViewer (٢.١) يضيف أو يشيل موجّه إله (يشوف ويرفع صور وتقارير).
func (s *Service) SetViewer(ctx context.Context, by core.Actor, id, account string, active bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, account).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "الموظف مو موجود"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_viewers (project_id, account_id, active, by_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (project_id, account_id) DO UPDATE SET active = $3, by_id = $4, at = now()`, h.id, account, active, by.ID); err != nil {
			return err
		}
		if active {
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: account, Category: "projects", Title: "انوجّه إلك المشروع " + h.code + " (متابعة)", Link: link(h.id)}); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"viewer": account, "active": active}, "")
	})
}

// ═══ ١.٣ الصور والتقارير (صاحبه والموجّه إلهم) ═══

func (s *Service) AddPhoto(ctx context.Context, by core.Actor, id, caption, name string, body io.Reader) error {
	caption = strings.TrimSpace(caption)
	if utf8.RuneCountInString(caption) > 300 {
		return uerr{Msg: "الوصف طويل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, viewAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "projects", Purpose: "project_photo", Action: ActAssigned, Name: name, Body: body, Kinds: files.Images})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_photos (project_id, stage, file_id, caption, by_id) VALUES ($1, $2, $3, $4, $5)`, h.id, h.stage, ref.ID, nz(caption), by.ID); err != nil {
			return err
		}
		return event(ctx, tx, h.id, "photo", "", StageAr[h.stage], caption, by.ID)
	})
}

func (s *Service) AddReport(ctx context.Context, by core.Actor, id, kind, body string) error {
	body = strings.TrimSpace(body)
	if ReportAr[kind] == "" {
		return uerr{Msg: "نوع التقرير: زيارة أو كشف أو ملاحظة"}
	}
	if l := utf8.RuneCountInString(body); l < 3 || l > 8000 {
		return uerr{Msg: "اكتب التقرير"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, viewAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_reports (project_id, kind, stage, body, by_id) VALUES ($1, $2, $3, $4, $5)`, h.id, kind, h.stage, body, by.ID); err != nil {
			return err
		}
		return event(ctx, tx, h.id, "report", "", ReportAr[kind], "", by.ID)
	})
}

// PhotoFile صورة المشروع لمن يشوفه.
func (s *Service) PhotoFile(ctx context.Context, by core.Actor, id, photo string) (string, error) {
	var file string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, readAccess)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT file_id FROM project_photos WHERE id::text = $1 AND project_id = $2`, photo, h.id).Scan(&file); err != nil {
			return httpx.NotFound{Msg: "الصورة مو موجودة"}
		}
		return nil
	})
	return file, err
}
