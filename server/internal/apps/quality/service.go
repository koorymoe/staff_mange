// Package quality — الشكاوى (قواعد الزبائن ٥–٦): أي موظف يسجل، التكليف تلقائي لأقل واحد حمل بوحدة الجودة،
// أربع حالات، المهل من الإعدادات والمتأخر ينبلغ، والموظف المسبّب دليل للتقييم بس.
package quality

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNotYours = httpx.NotFound{Msg: "الشكوى مو موجودة أو مو مكلّف بيها"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

type q interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// ═══ الإعدادات ═══

type Settings struct {
	UnitID        *string `json:"unitId"`
	UnitName      *string `json:"unitName"`
	ContactHours  float64 `json:"contactHours"`
	ResolveDays   float64 `json:"resolveDays"`
	VIPHours      float64 `json:"vipHours"`
	FollowupHours float64 `json:"followupHours"`
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	var st Settings
	err := s.DB.QueryRowContext(ctx, `SELECT q.unit_id, u.name_ar, q.contact_hours, q.resolve_days, q.vip_hours, q.followup_hours
		FROM quality_settings q LEFT JOIN org_units u ON u.id = q.unit_id`).Scan(&st.UnitID, &st.UnitName, &st.ContactHours, &st.ResolveDays, &st.VIPHours, &st.FollowupHours)
	return st, err
}

func (s *Service) SetSettings(ctx context.Context, by core.Actor, in Settings) error {
	for _, v := range []float64{in.ContactHours, in.ResolveDays, in.VIPHours, in.FollowupHours} {
		if v < 0.01 || v > 999 { // مراجعة 12-04 (ثانية): دقة العمود — 0.001 چانت تصير صفر وتطيّح 500
			return uerr{Msg: "المهل لازم أكبر من صفر"}
		}
	}
	if in.UnitID != nil && *in.UnitID != "" {
		var ok bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.id::text = $1 AND u.active)`, *in.UnitID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "وحدة الجودة لازم فعالة بالهيكل الفعال"}
		}
		// C48: وحدة ما بيها أحد يگدر يشوف ويعالج = الشكاوى تروح لناس ما يفتحوها
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (`+handlersSQL+` AND `+canOpen("e.account_id", "$1", true)+`)`, clock.Day(s.now()), *in.UnitID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "هالوحدة ماكو بيها أحد عنده صلاحية شوف ومعالجة الشكاوى — انطي الأدوار أول"}
		}
	} else {
		in.UnitID = nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE quality_settings SET unit_id = $1, contact_hours = $2, resolve_days = $3, vip_hours = $4, followup_hours = $5, updated_by = $6, updated_at = now()`,
		in.UnitID, in.ContactHours, in.ResolveDays, in.VIPHours, in.FollowupHours, by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSettings, TargetType: "quality_settings", TargetID: "1", Changes: in})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ وحدة الجودة: منو بيها، ومنو رئيسها ═══

func (s *Service) unit(ctx context.Context, x q) (string, error) {
	var u sql.NullString
	err := x.QueryRowContext(ctx, `SELECT unit_id FROM quality_settings`).Scan(&u)
	return u.String, err
}

// canOpen شرط SQL: الحساب acc يفتح صفحة الشكاوى (الشوف) — والمعالجة إذا handle. المالك كل الصلاحيات.
// مراجعة الهجوم C4/C48: الكرسي بوحدة الجودة وحده ما يكفي — التكليف والتبليغ للي يگدر يفتح الرابط ويشتغل.
func canOpen(acc, day string, handle bool) string {
	has := func(a core.Action) string {
		return `EXISTS (SELECT 1 FROM authz_live_grants(` + acc + `, ` + day + `) g WHERE g.action = '` + string(a) + `')`
	}
	c := has(ActView)
	if handle {
		c += ` AND ` + has(ActHandle)
	}
	return `(EXISTS (SELECT 1 FROM accounts oa WHERE oa.id = ` + acc + ` AND oa.active AND oa.is_owner) OR (` + c + `))`
}

// handlers (٥.٣) الماسكين كرسي بوحدة الجودة اليوم ويگدرون يشوفون ويعالجون — منهم التكليف التلقائي واليدوي.
const handlersSQL = `SELECT e.account_id FROM org_effective_assignments($1) e JOIN accounts a ON a.id = e.account_id AND a.active AND a.kind = 'staff'
	WHERE e.unit_id::text = $2`

// pickAssignee (٥.٣) أقل واحد شكاوى مفتوحة من الماسكين كرسي بوحدة الجودة اليوم (ويگدر يعالج).
func (s *Service) pickAssignee(ctx context.Context, x q) (string, error) {
	unit, err := s.unit(ctx, x)
	if err != nil || unit == "" {
		return "", err
	}
	var id string
	err = x.QueryRowContext(ctx, handlersSQL+` AND `+canOpen("e.account_id", "$1", true)+`
		GROUP BY e.account_id
		ORDER BY (SELECT count(*) FROM complaints c WHERE c.assignee_id = e.account_id AND c.status <> 'closed')
			+ (SELECT count(*) FROM quality_followups f WHERE f.assignee_id = e.account_id AND f.status = 'pending'), e.account_id LIMIT 1`, clock.Day(s.now()), unit).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// heads رئيس وحدة الجودة (ماسكين أعلى كرسي بيها اليوم) — للتبليغ بالـVIP والمتأخر.
// الرابط صفحة الشكاوى/المتابعة: اللي ما يگدر يفتحها ما يتبلّغ، وإذا ماكو أحد يوصل للمالك (C48).
func (s *Service) heads(ctx context.Context, x q) ([]string, error) {
	unit, err := s.unit(ctx, x)
	if err != nil {
		return nil, err
	}
	var out []string
	if unit != "" {
		rows, err := x.QueryContext(ctx, `SELECT e.account_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
			WHERE e.unit_id = $2 AND p.authority_rank = (SELECT max(p2.authority_rank) FROM org_effective_assignments($1) e2 JOIN org_positions p2 ON p2.id = e2.position_id WHERE e2.unit_id = $2)
			AND `+canOpen("e.account_id", "$1", false), clock.Day(s.now()), unit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		o, err := ownerID(ctx, x)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func ownerID(ctx context.Context, x q) (string, error) {
	var id string
	err := x.QueryRowContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func notify(ctx context.Context, x q, to []string, title, link, key string, high bool, by string) error {
	return notifyCat(ctx, x, "complaint", to, title, link, key, high, by)
}

func notifyCat(ctx context.Context, x q, cat string, to []string, title, link, key string, high bool, by string) error {
	seen := map[string]bool{}
	for _, a := range to {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		if err := notifications.Notify(ctx, x, notifications.New{AccountID: a, Category: cat, Title: title, Link: link, High: high, EventKey: key + ":" + a, CreatedBy: by}); err != nil {
			return err
		}
	}
	return nil
}

func event(ctx context.Context, x q, id, ev, actor, note string) error {
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	_, err := x.ExecContext(ctx, `INSERT INTO complaint_events (complaint_id, event, actor_id, note) VALUES ($1, $2, $3, $4)`, id, ev, nz(actor), nz(note))
	return err
}

// causeSQL الموظف اللي يصير «مسبّب» (دليل للتقييم): موظف، مو المالك ولا مدير النظام (مجموعة exempt) — القاعدة الثابتة «ما ينقيّمون» (L42).
const causeSQL = `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND NOT a.is_owner
	AND NOT EXISTS (SELECT 1 FROM eval_members xm WHERE xm.account_id = a.id AND xm.group_code = 'exempt')`

func checkCause(ctx context.Context, x q, id string) error {
	var ok bool
	if err := x.QueryRowContext(ctx, `SELECT EXISTS (`+causeSQL+` AND a.id::text = $1)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "الموظف مو موجود"}
	}
	return nil
}

// ═══ التسجيل (٥.١) ═══

type ReportIn struct {
	CustomerID  string `json:"customerId"`
	BookingRef  string `json:"bookingRef"`
	CategoryID  string `json:"categoryId"`
	Description string `json:"description"`
	EmployeeID  string `json:"employeeId"` // الموظف المسبّب (اختياري — دليل، ما ينأكد إلا بالمعالجة)
}

func hours(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }

func (s *Service) Report(ctx context.Context, by core.Actor, in ReportIn) (string, error) {
	in.Description = strings.TrimSpace(in.Description)
	if l := utf8.RuneCountInString(in.Description); l < 5 || l > 2000 {
		return "", uerr{Msg: "اكتب وصف الشكوى (محايد، بلا حكم)"}
	}
	in.BookingRef = strings.TrimSpace(in.BookingRef)
	if utf8.RuneCountInString(in.BookingRef) > 80 {
		return "", uerr{Msg: "رقم الحجز طويل"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id, err := s.report(ctx, tx, by, in, "")
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// report داخل معاملة — تستعمله المتابعة هم (الزبون عنده مشكلة ← شكوى بنفس اللحظة). pin = مكلّف مقرر (فاضي = التلقائي).
func (s *Service) report(ctx context.Context, tx *sql.Tx, by core.Actor, in ReportIn, pin string) (string, error) {
	if err := customers.Check(ctx, tx, in.CustomerID); err != nil {
		return "", err
	}
	if in.CategoryID != "" {
		if err := settings.Check(ctx, tx, "complaint_types", in.CategoryID); err != nil {
			return "", err
		}
	}
	if in.EmployeeID != "" {
		if err := checkCause(ctx, tx, in.EmployeeID); err != nil {
			return "", err
		}
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return "", err
	}
	vip, title, err := customers.IsVIP(ctx, tx, in.CustomerID)
	if err != nil {
		return "", err
	}
	now := s.now()
	resolve := now.Add(hours(st.ResolveDays * 24))
	if vip {
		resolve = now.Add(hours(st.VIPHours)) // ٦.٣
	}
	assignee := pin
	if assignee == "" {
		if assignee, err = s.pickAssignee(ctx, tx); err != nil {
			return "", err
		}
	}
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	var id, code, custName string
	err = tx.QueryRowContext(ctx, `INSERT INTO complaints (customer_id, booking_ref, category_id, description, vip, assignee_id, employee_id, contact_due, resolve_due, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id, code, (SELECT name FROM customers WHERE id = $1)`,
		in.CustomerID, nz(in.BookingRef), nz(in.CategoryID), in.Description, vip, nz(assignee), nz(in.EmployeeID), now.Add(hours(st.ContactHours)), resolve, by.ID, now).Scan(&id, &code, &custName)
	if err != nil {
		return "", err
	}
	if err := event(ctx, tx, id, "created", by.ID, ""); err != nil {
		return "", err
	}
	if assignee != "" {
		why := "تلقائي — الأقل حملاً بوحدة الجودة"
		if pin != "" {
			why = "من متابعة ما بعد الحجز — نفس اللي اتصل"
		}
		if err := event(ctx, tx, id, "assigned", "", why); err != nil {
			return "", err
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReport, TargetType: "complaint", TargetID: id,
		Changes: map[string]any{"code": code, "customer": in.CustomerID, "vip": vip, "assignee": assignee}})); err != nil {
		return "", err
	}
	// ٥.٤ التبليغ: المكلّف ورئيس الجودة — والـVIP فوري للمالك هم (٤.٢). بلا مكلّف = المالك يعرف
	heads, err := s.heads(ctx, tx)
	if err != nil {
		return "", err
	}
	to := append([]string{assignee}, heads...)
	label := "شكوى جديدة " + code + ": " + custName
	if vip {
		label = "👑 شكوى VIP " + code + ": " + custName + " (" + title + ")"
	}
	if vip || assignee == "" {
		o, err := ownerID(ctx, tx)
		if err != nil {
			return "", err
		}
		to = append(to, o)
		if assignee == "" {
			label += " — ماكو أحد بوحدة الجودة يستلمها"
		}
	}
	if err := notify(ctx, tx, to, label, "/admin/complaints?open="+id, "cmp:"+id, vip, by.ID); err != nil {
		return "", err
	}
	return id, nil
}

// ═══ المعالجة (المكلّف بس) ═══

type Step string

const (
	StepContact Step = "contact" // new ← in_progress: أول اتصال بالزبون
	StepNote    Step = "note"
	StepHandled Step = "handled"   // in_progress ← handled
	StepReopen  Step = "reopen"    // handled ← in_progress (الزبون مو راضي)
	StepClose   Step = "close"     // handled ← closed (الزبون راضي)
	StepNoReply Step = "no_answer" // أي حالة مفتوحة ← closed («سدّها — الزبون ما يرد»)
)

type row struct {
	status, assignee string
	firstContact     bool
}

func lockMine(ctx context.Context, tx *sql.Tx, id, actor string) (row, error) {
	var r row
	var as sql.NullString
	var fc sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT status, assignee_id, first_contact_at FROM complaints WHERE id::text = $1 FOR UPDATE`, id).Scan(&r.status, &as, &fc)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && as.String != actor) {
		return r, errNotYours
	}
	if err == nil && r.status == "closed" { // المكلّف يشوفها أصلاً — نگله السبب الصريح بدل «مو موجودة»
		return r, uerr{Msg: "الشكوى مغلقة — ما يتغير عليها شي"}
	}
	r.assignee, r.firstContact = as.String, fc.Valid
	return r, err
}

// Act خطوة على الشكوى. الملاحظة إجبارية بكل خطوة (هي سجل المعالجة).
func (s *Service) Act(ctx context.Context, by core.Actor, id string, step Step, note string) error {
	note = strings.TrimSpace(note)
	if l := utf8.RuneCountInString(note); l < 3 || l > 1950 { // مراجعة 12-04 (ثانية): مكان لبادئة «الزبون ما يرد» (العمود 2000)
		return uerr{Msg: "اكتب شنو صار (ملاحظة المعالجة)"}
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
	bad := uerr{Msg: "هالخطوة ما تصير بحالة الشكوى الحالية"}
	var set, ev string
	switch step {
	case StepContact:
		if r.status != "new" {
			return bad
		}
		set, ev = `status = 'in_progress', first_contact_at = now()`, "contacted"
	case StepNote:
		set, ev = `status = status`, "note" // C45: updated_at ينضاف تحت — مرتين بنفس الـSET چان يطيّح 500
	case StepHandled:
		if r.status != "in_progress" {
			return bad
		}
		set, ev = `status = 'handled', handled_at = now()`, "handled"
	case StepReopen:
		if r.status != "handled" {
			return bad
		}
		set, ev = `status = 'in_progress', handled_at = NULL`, "reopened"
	case StepClose:
		if r.status != "handled" {
			return uerr{Msg: "الإغلاق بعد «تمت المعالجة» والتأكد ويا الزبون إنه راضي"}
		}
		set, ev = `status = 'closed', closed_at = now(), close_kind = 'satisfied'`, "closed"
	case StepNoReply:
		set, ev = `status = 'closed', closed_at = now(), close_kind = 'no_answer'`, "closed"
		note = "الزبون ما يرد — " + note
	default:
		return uerr{Msg: "الخطوة مو معروفة"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE complaints SET `+set+`, updated_at = now() WHERE id::text = $1`, id); err != nil {
		return err
	}
	if err := event(ctx, tx, id, ev, by.ID, note); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActHandle, TargetType: "complaint", TargetID: id, Changes: map[string]any{"step": step, "from": r.status}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// LinkEmployee (٥.٥) يربط الموظف المسبّب كدليل، ويأكّد إنها بسببه (أو يشيل التأكيد). ما يخصم شي — التقييم يقرر بقواعده.
func (s *Service) LinkEmployee(ctx context.Context, by core.Actor, id, employee string, confirmed bool, note string) error {
	// AI-PORT ٤.٢ (مراجعة الهجوم 12-07): «هالشكوى بسبب فلان» حكم على شخص — بإيد بشر، مو وكيل ذكي
	// (الوكيل يتصل ويكتب ملاحظة ويجمع الدليل بس).
	if by.Kind == core.Agent {
		return uerr{Msg: "ربط الموظف المسبّب حكم على شخص — بإيد موظف، مو وكيل"}
	}
	note = strings.TrimSpace(note)
	if l := utf8.RuneCountInString(note); l < 3 || l > 2000 {
		return uerr{Msg: "اكتب الدليل أو السبب (لحد 2000 حرف)"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lockMine(ctx, tx, id, by.ID); err != nil {
		return err
	}
	var emp any
	if employee != "" {
		if err := checkCause(ctx, tx, employee); err != nil {
			return err
		}
		if c, err := cleared(ctx, tx, id, employee); err != nil {
			return err
		} else if c {
			return uerr{Msg: "هالموظف انقبل اعتراضه على هالشكوى — ما ينربط بيها مرة ثانية"}
		}
		emp = employee
	} else if confirmed {
		return uerr{Msg: "اختار الموظف حتى تأكّد"}
	}
	var was sql.NullString
	var wasConfirmed bool
	if err := tx.QueryRowContext(ctx, `SELECT employee_id, employee_confirmed FROM complaints WHERE id::text = $1`, id).Scan(&was, &wasConfirmed); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE complaints SET employee_id = $2, employee_confirmed = $3, updated_at = now() WHERE id::text = $1`, id, emp, confirmed); err != nil {
		return err
	}
	// ٥.٥ «والموظف يگدر يعترض»: الربط المؤكَّد الجديد يوصله — يشوف الدليل ويعترض من «شكاواي»
	if confirmed && (!wasConfirmed || was.String != employee) {
		var code string
		if err := tx.QueryRowContext(ctx, `SELECT code FROM complaints WHERE id::text = $1`, id).Scan(&code); err != nil {
			return err
		}
		if err := notify(ctx, tx, []string{employee}, "📣 الشكوى "+code+" انربطت بيك كسبب (دليل للتقييم، ما تخصم شي) — تگدر تعترض", "/me/complaints", "complaint_linked:"+id+":"+employee, false, by.ID); err != nil {
			return err
		}
	}
	if err := event(ctx, tx, id, "employee_linked", by.ID, note); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActHandle, TargetType: "complaint", TargetID: id,
		Changes: map[string]any{"employee": employee, "confirmed": confirmed}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// Reassign (٥.٣) رئيس الجودة يبدّل المكلّف (لواحد ماسك كرسي بوحدة الجودة، أو لنفسه) — بسبب.
func (s *Service) Reassign(ctx context.Context, by core.Actor, id, to, reason string) error {
	reason = strings.TrimSpace(reason)
	if l := utf8.RuneCountInString(reason); l < 3 || l > 2000 {
		return uerr{Msg: "اكتب سبب التبديل (لحد 2000 حرف)"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.inUnit(ctx, tx, to); err != nil {
		return err
	}
	var code, old string
	var oldN sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT code, assignee_id FROM complaints WHERE id::text = $1 AND status <> 'closed' FOR UPDATE`, id).Scan(&code, &oldN)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الشكوى مو موجودة أو مغلقة"}
	}
	if err != nil {
		return err
	}
	old = oldN.String
	if old == to {
		return uerr{Msg: "هو المكلّف أصلاً"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE complaints SET assignee_id = $2, updated_at = now() WHERE id::text = $1`, id, to); err != nil {
		return err
	}
	if err := event(ctx, tx, id, "reassigned", by.ID, reason); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReassign, TargetType: "complaint", TargetID: id, Changes: map[string]any{"assignee": []string{old, to}}, Reason: reason})); err != nil {
		return err
	}
	if err := notify(ctx, tx, []string{to}, "انكلّفت بالشكوى "+code, "/admin/complaints?open="+id, "cmp:"+id+":re:"+strconv.FormatInt(s.now().UnixNano(), 36), false, by.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// assignOrphans (٥.٣) الشكاوى المفتوحة اللي انسجلت وماكو أحد بوحدة الجودة يستلمها (قبل الإعدادات، أو الوحدة فرغت)
// تتوزع على الأقل حملاً أول ما يصير أكو — وينبلّغ المكلّف. بلا أحد = تبقى، والمالك يتبلّغ بالمتأخر مثل قبل.
func (s *Service) assignOrphans(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, code FROM complaints WHERE status <> 'closed' AND assignee_id IS NULL ORDER BY vip DESC, created_at FOR UPDATE`)
	if err != nil {
		return 0, err
	}
	type orphan struct{ id, code string }
	var list []orphan
	for rows.Next() {
		var o orphan
		if err := rows.Scan(&o.id, &o.code); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, o)
	}
	rows.Close()
	n := 0
	for _, o := range list {
		to, err := s.pickAssignee(ctx, tx)
		if err != nil || to == "" {
			return n, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE complaints SET assignee_id = $2, updated_at = now() WHERE id = $1`, o.id, to); err != nil {
			return n, err
		}
		if err := event(ctx, tx, o.id, "assigned", "", "تلقائي — انسجلت وماكو أحد بوحدة الجودة، وهسه انوزعت على الأقل حملاً"); err != nil {
			return n, err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: ActReassign, TargetType: "complaint", TargetID: o.id, Changes: map[string]any{"assignee": []string{"", to}}, Reason: "توزيع تلقائي (٥.٣)"}); err != nil {
			return n, err
		}
		if err := notify(ctx, tx, []string{to}, "انكلّفت بالشكوى "+o.code, "/admin/complaints?open="+o.id, "cmp:"+o.id+":orphan", false, ""); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Sweep (٦.٥) المتأخر عن مهلته ينبلغ بيه رئيس الجودة والمكلّف — مرة وحدة لكل مهلة. يشتغل دوري من main.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	made, lateN, err := s.followupSweep(ctx) // ٩ متابعة ما بعد الحجز
	if err != nil {
		return 0, err
	}
	n0 := made + lateN
	now := s.now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	given, err := s.assignOrphans(ctx, tx)
	if err != nil {
		return 0, err
	}
	n0 += given
	rows, err := tx.QueryContext(ctx, `SELECT c.id, c.code, COALESCE(c.assignee_id::text, ''), c.vip,
		(c.first_contact_at IS NULL AND c.status = 'new' AND c.contact_due < $1),
		(c.status IN ('new','in_progress') AND c.resolve_due < $1)
		FROM complaints c WHERE c.status <> 'closed' AND (c.contact_due < $1 OR c.resolve_due < $1)`, now)
	if err != nil {
		return 0, err
	}
	type late struct {
		id, code, assignee    string
		vip, contact, resolve bool
	}
	var list []late
	for rows.Next() {
		var l late
		if err := rows.Scan(&l.id, &l.code, &l.assignee, &l.vip, &l.contact, &l.resolve); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, l)
	}
	rows.Close()
	heads, err := s.heads(ctx, tx)
	if err != nil {
		return 0, err
	}
	n := n0
	for _, l := range list {
		for ev, on := range map[string]bool{"overdue_contact": l.contact, "overdue_resolve": l.resolve} {
			if !on {
				continue
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO complaint_events (complaint_id, event) VALUES ($1, $2) ON CONFLICT DO NOTHING`, l.id, ev)
			if err != nil {
				return 0, err
			}
			if k, _ := res.RowsAffected(); k == 0 {
				continue // انبلغ قبل
			}
			n++
			what := map[string]string{"overdue_contact": "ما انتصل بالزبون بمهلته", "overdue_resolve": "ما انحلت بمهلتها"}[ev]
			if err := notify(ctx, tx, append([]string{l.assignee}, heads...), "⏰ الشكوى "+l.code+": "+what, "/admin/complaints?open="+l.id, "cmp:"+l.id+":"+ev, true, ""); err != nil {
				return 0, err
			}
		}
	}
	return n, tx.Commit()
}

// ═══ القراءة ═══

type Complaint struct {
	ID                string      `json:"id"`
	Code              string      `json:"code"`
	CustomerID        string      `json:"customerId"`
	CustomerCode      string      `json:"customerCode"`
	CustomerName      string      `json:"customerName"`
	BookingRef        *string     `json:"bookingRef"`
	Category          *string     `json:"category"`
	Description       string      `json:"description"`
	VIP               bool        `json:"vip"`
	Status            string      `json:"status"`
	AssigneeID        *string     `json:"assigneeId"`
	Assignee          *string     `json:"assignee"`
	EmployeeID        *string     `json:"employeeId"`
	Employee          *string     `json:"employee"`
	EmployeeConfirmed bool        `json:"employeeConfirmed"`
	ContactDue        time.Time   `json:"contactDue"`
	ResolveDue        time.Time   `json:"resolveDue"`
	FirstContactAt    *time.Time  `json:"firstContactAt"`
	ClosedAt          *time.Time  `json:"closedAt"`
	CloseKind         *string     `json:"closeKind"`
	CreatedBy         string      `json:"createdBy"`
	CreatedAt         time.Time   `json:"createdAt"`
	OverdueContact    bool        `json:"overdueContact"`
	OverdueResolve    bool        `json:"overdueResolve"`
	FixBooking        *string     `json:"fixBooking"`           // ٩ حجز المعالجة
	Objections        []Objection `json:"objections,omitempty"` // ٥.٥ اعتراض الموظف (بالتفاصيل بس)
	Events            []Event     `json:"events,omitempty"`
}

type Event struct {
	Event string    `json:"event"`
	Actor *string   `json:"actor"`
	Note  *string   `json:"note"`
	At    time.Time `json:"at"`
}

const listCols = `SELECT c.id, c.code, c.customer_id, cu.code, cu.name, c.booking_ref, si.name_ar, c.description, c.vip, c.status,
	c.assignee_id, aa.display_name, c.employee_id, ae.display_name, c.employee_confirmed, c.contact_due, c.resolve_due, c.first_contact_at,
	c.closed_at, c.close_kind, ac.display_name, c.created_at, fb.code
	FROM complaints c LEFT JOIN bookings fb ON fb.id = c.fix_booking_id JOIN customers cu ON cu.id = c.customer_id LEFT JOIN settings_items si ON si.id = c.category_id
	LEFT JOIN accounts aa ON aa.id = c.assignee_id LEFT JOIN accounts ae ON ae.id = c.employee_id JOIN accounts ac ON ac.id = c.created_by`

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Complaint, error) {
	rows, err := s.DB.QueryContext(ctx, listCols+` WHERE `+where+` ORDER BY (c.status <> 'closed') DESC, c.vip DESC, c.resolve_due LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	out := []Complaint{}
	for rows.Next() {
		var c Complaint
		if err := rows.Scan(&c.ID, &c.Code, &c.CustomerID, &c.CustomerCode, &c.CustomerName, &c.BookingRef, &c.Category, &c.Description, &c.VIP, &c.Status,
			&c.AssigneeID, &c.Assignee, &c.EmployeeID, &c.Employee, &c.EmployeeConfirmed, &c.ContactDue, &c.ResolveDue, &c.FirstContactAt,
			&c.ClosedAt, &c.CloseKind, &c.CreatedBy, &c.CreatedAt, &c.FixBooking); err != nil {
			return nil, err
		}
		c.OverdueContact = c.Status == "new" && now.After(c.ContactDue)
		c.OverdueResolve = (c.Status == "new" || c.Status == "in_progress") && now.After(c.ResolveDue)
		out = append(out, c)
	}
	return out, rows.Err()
}

type Filter struct {
	Status   string
	VIP      bool
	Overdue  bool
	Mine     bool
	Customer string
	Text     string
	// مراجعة OUTPUTS: «فلاتر الشكاوى: نوع المشكلة، الموظف المسبّب، التاريخ»
	Category string
	Employee string
	From, To string // YYYY-MM-DD بتوقيت بغداد (تاريخ التسجيل)
}

func (s *Service) List(ctx context.Context, by core.Actor, f Filter) ([]Complaint, error) {
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+strconv.Itoa(len(args))))
	}
	switch f.Status {
	case "":
	case "open":
		where = append(where, "c.status <> 'closed'")
	case "new", "in_progress", "handled", "closed":
		add("c.status = $?", f.Status)
	default:
		return nil, uerr{Msg: "الحالة مو معروفة"}
	}
	if f.VIP {
		where = append(where, "c.vip")
	}
	if f.Overdue {
		add("((c.status = 'new' AND c.contact_due < $?) OR (c.status IN ('new','in_progress') AND c.resolve_due < $?))", s.now())
	}
	if f.Mine {
		add("c.assignee_id = $?", by.ID)
	}
	if f.Customer != "" {
		fam, err := customers.Family(ctx, s.DB, f.Customer) // ٣.٢ شكاوى المكررات المدموجة تطلع للأصلي
		if err != nil {
			return nil, err
		}
		args = append(args, pq.Array(fam))
		where = append(where, "c.customer_id::text = ANY($"+strconv.Itoa(len(args))+")")
	}
	if f.Category != "" {
		add("c.category_id::text = $?", f.Category)
	}
	if f.Employee != "" {
		add("c.employee_id::text = $?", f.Employee)
	}
	if f.From != "" && f.To != "" && f.From > f.To {
		return nil, uerr{Msg: "«من» بعد «لـ»"}
	}
	for _, d := range []struct{ v, op string }{{f.From, ">="}, {f.To, "<="}} {
		if d.v == "" {
			continue
		}
		day, err := clock.ParseDay(d.v)
		if err != nil {
			return nil, uerr{Msg: "التاريخ بصيغة 2026-12-04"}
		}
		add("(c.created_at AT TIME ZONE 'Asia/Baghdad')::date "+d.op+" $?::date", clock.Format(day))
	}
	if t := strings.TrimSpace(f.Text); t != "" {
		add("(c.code ILIKE '%' || $? || '%' OR cu.name ILIKE '%' || $? || '%' OR cu.phone LIKE '%' || $? || '%')", t)
	}
	return s.list(ctx, strings.Join(where, " AND "), args...)
}

func (s *Service) Get(ctx context.Context, id string) (Complaint, error) {
	l, err := s.list(ctx, `c.id::text = $1`, id)
	if err != nil {
		return Complaint{}, err
	}
	if len(l) == 0 {
		return Complaint{}, httpx.NotFound{Msg: "الشكوى مو موجودة"}
	}
	c := l[0]
	rows, err := s.DB.QueryContext(ctx, `SELECT e.event, a.display_name, e.note, e.at FROM complaint_events e LEFT JOIN accounts a ON a.id = e.actor_id WHERE e.complaint_id = $1 ORDER BY e.id`, c.ID)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	c.Events = []Event{}
	for rows.Next() {
		var ev Event
		if err := rows.Scan(&ev.Event, &ev.Actor, &ev.Note, &ev.At); err != nil {
			return c, err
		}
		c.Events = append(c.Events, ev)
	}
	if err := rows.Err(); err != nil {
		return c, err
	}
	rows.Close()
	c.Objections, err = s.objections(ctx, c.ID)
	return c, err
}

// Reported (٥.١) الشكاوى اللي سجلها الموظف نفسه — يتابع حالتها (بلا ملاحظات المعالجة).
func (s *Service) Reported(ctx context.Context, by core.Actor) ([]Complaint, error) {
	l, err := s.list(ctx, `c.created_by = $1`, by.ID)
	for i := range l {
		l[i].EmployeeID, l[i].Employee, l[i].EmployeeConfirmed = nil, nil, false
	}
	return l, err
}

// OpenCustomers (٥.٦) الزبائن اللي عدهم شكوى مفتوحة وعددها — لترتيب قائمة الزبائن.
func (s *Service) OpenCustomers(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(cu.merged_into, cu.id), count(*) FROM complaints c JOIN customers cu ON cu.id = c.customer_id
		WHERE c.status <> 'closed' GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// ═══ اختيارات الشاشات ═══

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (s *Service) options(ctx context.Context, query string, args ...any) ([]Option, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Option{}
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// FindCustomer (٥.١) للمسجّل — أي موظف — يلگى الزبون: الكود والاسم وآخر 4 أرقام من الهاتف بس.
func (s *Service) FindCustomer(ctx context.Context, text string) ([]Option, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < 3 {
		return []Option{}, nil
	}
	// مراجعة 12-04: الهاتف بالضبط بس (جزء من الرقم چان يخلي أي موظف يبني رقم أي زبون رقم رقم)، والاسم/الكود من 3 حروف
	// مراجعة 12-04 (ثانية): الرقم بأي كتابة (مسافات، +964، أرقام عربية) يتطابق ويا المحفوظ
	// مراجعة الهجوم L43: «%%%» و«___» چانت تطابق الكل — رموز LIKE تنقرا حرفياً، والكود بالضبط
	ph := customers.NormalizePhone(text)
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
	return s.options(ctx, `SELECT id, code || ' — ' || name || ' (…' || right(phone, 4) || ')' FROM customers
		WHERE merged_into IS NULL AND active AND (name ILIKE '%' || $1 || '%' OR upper(code) = upper($3) OR ($2 <> '' AND (phone = $2 OR phone2 = $2)))
		ORDER BY name LIMIT 10`, like, ph, text)
}

// FilterOptions لفلاتر صفحة الشكاوى: أنواع المشاكل، والموظفين اللي انربطوا بشكوى فعلاً (مو كل الموظفين).
func (s *Service) FilterOptions(ctx context.Context) (map[string][]Option, error) {
	cats, err := s.options(ctx, `SELECT id, name_ar FROM settings_items WHERE kind = 'complaint_types' ORDER BY sort_order, name_ar`)
	if err != nil {
		return nil, err
	}
	emps, err := s.options(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.id IN (SELECT employee_id FROM complaints WHERE employee_id IS NOT NULL) ORDER BY a.display_name`)
	if err != nil {
		return nil, err
	}
	return map[string][]Option{"categories": cats, "employees": emps}, nil
}

// Staff الموظفين الفعالين (لربط الموظف المسبّب).
func (s *Service) Staff(ctx context.Context) ([]Option, error) {
	return s.options(ctx, causeSQL+` AND a.active ORDER BY a.display_name`)
}

// Units الوحدات الفعالة (لاختيار وحدة الجودة).
func (s *Service) Units(ctx context.Context) ([]Option, error) {
	return s.options(ctx, `SELECT u.id, u.name_ar FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.active ORDER BY u.name_ar`)
}
