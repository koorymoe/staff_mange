// Package evaluation — التقييم (قواعد التقييم — معتمدة 12-03). المرحلة أ: البيانات الجديدة (القسم ٥).
// المالك ومدير النظام ما ينقيّمون أبداً · ماكو غرامات · السلبي ما ينحسب إلا بعد التأكيد.
package evaluation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/bookings" // الحجوزات وكادرها ومراحلها
	_ "alamani/internal/apps/design"   // ت٥٩ الأقسام بموعدها
	_ "alamani/internal/apps/finance"  // ت١٢ التدقيق
	_ "alamani/internal/apps/fleet"    // ت٣٥ تقييم السيارات اليومي
	"alamani/internal/apps/notifications"
	_ "alamani/internal/apps/org" // الوحدات والتعيينات
	"alamani/internal/apps/payroll"
	_ "alamani/internal/apps/projects"   // ت١٨ حركة المشاريع
	_ "alamani/internal/apps/purchasing" // ت١٤ طلبات المواد
	_ "alamani/internal/apps/quality"    // ت١١ ت١٣ الشكاوى
	_ "alamani/internal/apps/services"
	_ "alamani/internal/apps/tools" // ت٣ ت١٤ الجرد والنواقص
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Eng core.Scoper         // للتذكير اليومي: نطاق كل مأكِّد
	Att *attendance.Service // الحضور (أيام الدوام والتأخير)
	Pay *payroll.Service    // ٤ الهدف واللي دخّله (نفس دالة الرواتب)
	Now func() time.Time
}

func New(db *sql.DB, eng core.Scoper) *Service { return &Service{DB: db, Eng: eng, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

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
	if i := strings.Index(err.Error(), "evaluation: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("evaluation: "):]}
	}
	for k, v := range map[string]string{
		"eval_rating_booking_once":             "قيّمته على هالحجز من قبل",
		"eval_rating_report_once":              "التقرير متقيّم من قبل",
		"eval_reports_account_id_day_key":      "كتبت تقرير اليوم من قبل",
		"eval_late_excuses_account_id_day_key": "قدّمت عذر لهاليوم من قبل",
	} {
		if strings.Contains(err.Error(), k) {
			return uerr{Msg: v}
		}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func notify(ctx context.Context, tx *sql.Tx, to, title, link, key string) error {
	return notifications.Notify(ctx, tx, notifications.New{AccountID: to, Category: "evaluation", Title: title, Link: link, EventKey: key})
}

func clean(v string, min, max int, msg string) (string, error) {
	v = strings.TrimSpace(v)
	if l := utf8.RuneCountInString(v); l < min || l > max {
		return "", uerr{Msg: msg}
	}
	return v, nil
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// evaluated (قاعدة ثابتة) ينقيّم = موظف فعّال مو المالك ولا مأشّر «ما ينقيّم».
func evaluated(ctx context.Context, q querier, id string) (string, error) {
	return staffMember(ctx, q, id, ` AND `+notExempt("a.id"))
}

// staffMember موظف فعّال مو المالك (بلا شرط الإعفاء — لتغيير المجموعة نفسها).
func staffMember(ctx context.Context, q querier, id, extra string) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT a.display_name FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active AND NOT a.is_owner`+extra, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return name, err
}

// covers الموظف ماسك كرسي بوحدة يغطيها النطاق (وإلا 404 — مو موجود بالنسبة إله).
func (s *Service) covers(ctx context.Context, q querier, sc core.Scope, account string) error {
	if sc.All {
		return nil
	}
	var ok bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_effective_assignments($1) WHERE account_id::text = $2 AND unit_id = ANY($3::uuid[]))`,
		s.today(), account, pq.Array(sc.UnitIDs())).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return nil
}

// inScope شرط SQL: العمود col لموظف بالنطاق (الوحدات واليوم يننضافون للـargs).
func (s *Service) inScope(sc core.Scope, col string, args *[]any) string {
	if sc.All {
		return "true"
	}
	*args = append(*args, pq.Array(sc.UnitIDs()), s.today())
	n := len(*args)
	return fmt.Sprintf(`%s IN (SELECT account_id FROM org_effective_assignments($%d::date) WHERE unit_id = ANY($%d::uuid[]))`, col, n, n-1)
}

func statusOf(stars int) string {
	if stars <= 2 {
		return "pending"
	}
	return "counted"
}

func starsOK(stars int, reason string) (string, error) {
	if stars < 1 || stars > 5 {
		return "", uerr{Msg: "النجوم من 1 لـ5"}
	}
	reason = strings.TrimSpace(reason)
	if stars <= 2 && utf8.RuneCountInString(reason) < 3 {
		return "", uerr{Msg: "التقييم السيء (1–2) بسبب"}
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return "", uerr{Msg: "السبب طويل"}
	}
	return reason, nil
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// ═══ ٥.١ النجوم بعد الحجز ═══

type RateTarget struct {
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	Role      string `json:"role"`   // leader · helper
	Source    string `json:"source"` // crew (الليدر يقيّم فنيه) · leader (المنسّق يقيّم الليدر)
}

type ToRate struct {
	BookingID string       `json:"bookingId"`
	Code      string       `json:"code"`
	DoneAt    time.Time    `json:"doneAt"`
	Targets   []RateTarget `json:"targets"`
}

// RateWindow الحجز يتقيّم خلال 14 يوم من إنجازه.
const RateWindow = 14

// bookingTargets منو يگدر by يقيّم بهالحجز: الليدر ← فنيينه · المنسّق اللي ثبّته ← الليدر. (بلا اللي تقيّموا)
func bookingTargets(ctx context.Context, q querier, by, booking string) ([]RateTarget, error) {
	rows, err := q.QueryContext(ctx, `WITH b AS (SELECT id FROM bookings WHERE id::text = $2 AND done_at IS NOT NULL),
		crew AS (SELECT k.account_id, k.role, a.display_name FROM booking_crew k JOIN accounts a ON a.id = k.account_id JOIN b ON b.id = k.booking_id
			WHERE k.removed_at IS NULL AND a.kind = 'staff' AND NOT a.is_owner AND `+notExempt("a.id")+`),
		confirmer AS (SELECT e.by_id FROM booking_events e JOIN b ON b.id = e.booking_id WHERE e.to_status = 'confirmed' AND e.data ? 'crew' ORDER BY e.id DESC LIMIT 1)
		SELECT c.account_id, c.display_name, c.role, CASE WHEN c.role = 'helper' THEN 'crew' ELSE 'leader' END FROM crew c
		WHERE c.account_id::text <> $1 AND (
			(c.role = 'helper' AND EXISTS (SELECT 1 FROM crew l WHERE l.role = 'leader' AND l.account_id::text = $1))
			OR (c.role = 'leader' AND EXISTS (SELECT 1 FROM confirmer f WHERE f.by_id::text = $1)))
		AND NOT EXISTS (SELECT 1 FROM eval_ratings r JOIN b ON b.id = r.booking_id WHERE r.rater_id::text = $1 AND r.subject_id = c.account_id)
		ORDER BY c.role, c.display_name`, by, booking)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RateTarget{}
	for rows.Next() {
		var t RateTarget
		if err := rows.Scan(&t.AccountID, &t.Name, &t.Role, &t.Source); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ToRateList حجوزاتي المنجزة (آخر 14 يوم) اللي بيها أحد ما قيّمته بعد.
func (s *Service) ToRateList(ctx context.Context, by core.Actor) ([]ToRate, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT b.id, b.code, b.done_at FROM bookings b
		WHERE b.done_at IS NOT NULL AND b.done_at >= $2 AND (
			EXISTS (SELECT 1 FROM booking_crew k WHERE k.booking_id = b.id AND k.removed_at IS NULL AND k.role = 'leader' AND k.account_id = $1)
			OR (SELECT e.by_id FROM booking_events e WHERE e.booking_id = b.id AND e.to_status = 'confirmed' AND e.data ? 'crew' ORDER BY e.id DESC LIMIT 1) = $1)
		ORDER BY b.done_at DESC LIMIT 100`, by.ID, s.now().AddDate(0, 0, -RateWindow))
	if err != nil {
		return nil, err
	}
	var list []ToRate
	for rows.Next() {
		var t ToRate
		if err := rows.Scan(&t.BookingID, &t.Code, &t.DoneAt); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, t)
	}
	rows.Close()
	out := []ToRate{}
	for _, t := range list {
		if t.Targets, err = bookingTargets(ctx, s.DB, by.ID, t.BookingID); err != nil {
			return nil, err
		}
		if len(t.Targets) > 0 {
			out = append(out, t)
		}
	}
	return out, nil
}

type RateIn struct {
	SubjectID string `json:"subjectId"`
	Stars     int    `json:"stars"`
	Reason    string `json:"reason"`
}

// RateBooking (٥.١) الليدر يقيّم فنيه، والمنسّق اللي ثبّت الحجز يقيّم الليدر — بعد الإنجاز وخلال 14 يوم، مرة وحدة.
func (s *Service) RateBooking(ctx context.Context, by core.Actor, booking string, in RateIn) error {
	reason, err := starsOK(in.Stars, in.Reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var done sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT done_at FROM bookings WHERE id::text = $1`, booking).Scan(&done); err != nil {
			return httpx.NotFound{Msg: "الحجز مو موجود"}
		}
		if !done.Valid {
			return uerr{Msg: "التقييم بعد إنجاز الحجز"}
		}
		if s.now().Sub(done.Time) > RateWindow*24*time.Hour {
			return uerr{Msg: fmt.Sprintf("فات وقت التقييم (%d يوم من الإنجاز)", RateWindow)}
		}
		targets, err := bookingTargets(ctx, tx, by.ID, booking)
		if err != nil {
			return err
		}
		for _, t := range targets {
			if t.AccountID != in.SubjectID {
				continue
			}
			var id string
			if err := tx.QueryRowContext(ctx, `INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, reason, status) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
				t.AccountID, by.ID, t.Source, booking, in.Stars, nz(reason), statusOf(in.Stars)).Scan(&id); err != nil {
				return err
			}
			return record(ctx, tx, by, ActMine, "eval_rating", id, map[string]any{"booking": booking, "subject": t.AccountID, "stars": in.Stars}, reason)
		}
		return httpx.NotFound{Msg: "ما تگدر تقيّم هالشخص على هالحجز (أو قيّمته)"}
	})
}

// ═══ ٥.٢ التقييم الدوري ═══

// Rate المسؤول (نطاق وحداته) أو المراقب (الكل) أو المالك — نجوم بسبب.
func (s *Service) Rate(ctx context.Context, by core.Actor, sc core.Scope, source string, in RateIn) error {
	if by.IsOwner {
		source = "owner"
	}
	if in.SubjectID == by.ID {
		return uerr{Msg: "ما تقيّم نفسك"}
	}
	reason, err := starsOK(in.Stars, in.Reason)
	if err != nil {
		return err
	}
	if _, err := evaluated(ctx, s.DB, in.SubjectID); err != nil {
		return err
	}
	if err := s.covers(ctx, s.DB, sc, in.SubjectID); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_ratings (subject_id, rater_id, source, stars, reason, status) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			in.SubjectID, by.ID, source, in.Stars, nz(reason), statusOf(in.Stars)).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActTeam, "eval_rating", id, map[string]any{"subject": in.SubjectID, "stars": in.Stars, "source": source}, reason)
	})
}

// ═══ ٥.٥ التقرير اليومي ═══

type Report struct {
	ID        string    `json:"id"`
	AccountID string    `json:"accountId"`
	Name      string    `json:"name"`
	Day       string    `json:"day"`
	Body      string    `json:"body"`
	Stars     *int      `json:"stars"`
	At        time.Time `json:"at"`
}

func (s *Service) WriteReport(ctx context.Context, by core.Actor, body string) (string, error) {
	body, err := clean(body, 10, 4000, "اكتب شنو سوّيت اليوم (10 حروف فما فوگ)")
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO eval_reports (account_id, day, body) VALUES ($1, $2, $3) RETURNING id`, by.ID, s.today(), body).Scan(&id)
	})
	return id, err
}

func (s *Service) reports(ctx context.Context, where string, args ...any) ([]Report, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.account_id, a.display_name, r.day, r.body, x.stars, r.created_at FROM eval_reports r JOIN accounts a ON a.id = r.account_id
		LEFT JOIN eval_ratings x ON x.report_id = r.id WHERE `+where+` ORDER BY r.day DESC, a.display_name LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var x Report
		var d time.Time
		if err := rows.Scan(&x.ID, &x.AccountID, &x.Name, &d, &x.Body, &x.Stars, &x.At); err != nil {
			return nil, err
		}
		x.Day = clock.Format(d)
		out = append(out, x)
	}
	return out, rows.Err()
}

// TeamReports تقارير موظفين النطاق (آخر 14 يوم)، الما متقيّمة أول.
func (s *Service) TeamReports(ctx context.Context, sc core.Scope) ([]Report, error) {
	args := []any{s.today().AddDate(0, 0, -14)}
	return s.reports(ctx, `r.day >= $1 AND `+s.inScope(sc, "r.account_id", &args), args...)
}

// RateReport (٥.٥) المسؤول يقيّم **محتوى** التقرير (الكتابة نفسها ما تنقيّم).
func (s *Service) RateReport(ctx context.Context, by core.Actor, sc core.Scope, id string, stars int, reason string) error {
	reason, err := starsOK(stars, reason)
	if err != nil {
		return err
	}
	var author string
	if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM eval_reports WHERE id::text = $1`, id).Scan(&author); err != nil {
		return httpx.NotFound{Msg: "التقرير مو موجود"}
	}
	if author == by.ID {
		return uerr{Msg: "ما تقيّم تقريرك"}
	}
	if err := s.covers(ctx, s.DB, sc, author); err != nil {
		return httpx.NotFound{Msg: "التقرير مو موجود"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var rid string
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_ratings (subject_id, rater_id, source, report_id, stars, reason, status) VALUES ($1, $2, 'report', $3, $4, $5, $6) RETURNING id`,
			author, by.ID, id, stars, nz(reason), statusOf(stars)).Scan(&rid); err != nil {
			return err
		}
		return record(ctx, tx, by, ActTeam, "eval_rating", rid, map[string]any{"report": id, "stars": stars}, reason)
	})
}

// ═══ ٥.٣ المهام الإضافية ═══

type Task struct {
	ID         string     `json:"id"`
	AssigneeID string     `json:"assigneeId"`
	Assignee   string     `json:"assignee"`
	By         string     `json:"by"`
	Title      string     `json:"title"`
	Details    *string    `json:"details"`
	DueOn      string     `json:"dueOn"`
	Status     string     `json:"status"`
	ClaimedAt  *time.Time `json:"claimedAt"`
	ClaimNote  *string    `json:"claimNote"`
	DoneAt     *time.Time `json:"doneAt"`
	Cancel     *string    `json:"cancelReason"`
	Score      *float64   `json:"score"` // ٥.٣ بموعدها 1 · يوم تأخير 0.5 · أكثر 0 (بعد التأكيد)
}

// TaskScore (٥.٣) من يوم «خلصت» مقابل الموعد.
func TaskScore(due, claimed time.Time) float64 {
	late := clock.Day(claimed).Sub(due).Hours() / 24
	switch {
	case late <= 0:
		return 1
	case late <= 1:
		return 0.5
	}
	return 0
}

func (s *Service) tasks(ctx context.Context, where string, args ...any) ([]Task, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.assignee_id, a.display_name, b.display_name, t.title, t.details, t.due_on, t.status, t.claimed_at, t.claim_note, t.done_at, t.cancel_reason
		FROM eval_tasks t JOIN accounts a ON a.id = t.assignee_id JOIN accounts b ON b.id = t.assigned_by WHERE `+where+` ORDER BY t.status = 'open' DESC, t.due_on LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var due time.Time
		if err := rows.Scan(&t.ID, &t.AssigneeID, &t.Assignee, &t.By, &t.Title, &t.Details, &due, &t.Status, &t.ClaimedAt, &t.ClaimNote, &t.DoneAt, &t.Cancel); err != nil {
			return nil, err
		}
		t.DueOn = clock.Format(due)
		if t.Status == "done" && t.ClaimedAt != nil {
			v := TaskScore(due, *t.ClaimedAt)
			t.Score = &v
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) MyTasks(ctx context.Context, by core.Actor) ([]Task, error) {
	return s.tasks(ctx, `t.assignee_id = $1 AND (t.status IN ('open','claimed') OR t.created_at >= $2)`, by.ID, s.now().AddDate(0, -2, 0))
}

func (s *Service) TeamTasks(ctx context.Context, sc core.Scope, status string) ([]Task, error) {
	args := []any{}
	where := s.inScope(sc, "t.assignee_id", &args)
	if status != "" && status != "all" {
		args = append(args, status)
		where += fmt.Sprintf(` AND t.status = $%d`, len(args))
	}
	return s.tasks(ctx, where, args...)
}

type TaskIn struct {
	AssigneeID string `json:"assigneeId"`
	Title      string `json:"title"`
	Details    string `json:"details"`
	DueOn      string `json:"dueOn"`
}

func (s *Service) AssignTask(ctx context.Context, by core.Actor, sc core.Scope, in TaskIn) (string, error) {
	title, err := clean(in.Title, 3, 200, "اكتب عنوان المهمة")
	if err != nil {
		return "", err
	}
	due, err := clock.ParseDay(in.DueOn)
	if err != nil || due.Before(s.today()) {
		return "", uerr{Msg: "الموعد من اليوم أو بعده"}
	}
	if in.AssigneeID == by.ID {
		return "", uerr{Msg: "ما تكلّف نفسك"}
	}
	if _, err := evaluated(ctx, s.DB, in.AssigneeID); err != nil {
		return "", err
	}
	if err := s.covers(ctx, s.DB, sc, in.AssigneeID); err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_tasks (assignee_id, assigned_by, title, details, due_on) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			in.AssigneeID, by.ID, title, nz(strings.TrimSpace(in.Details)), due).Scan(&id); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActTeam, "eval_task", id, map[string]any{"assignee": in.AssigneeID, "due": in.DueOn}, ""); err != nil {
			return err
		}
		return notify(ctx, tx, in.AssigneeID, "مهمة جديدة: "+title+" — موعدها "+in.DueOn, "/me/evaluation", "eval_task:"+id)
	})
	return id, err
}

// ClaimTask الموظف يگول «خلصت» (يومها هو اللي ينحسب مقابل الموعد).
func (s *Service) ClaimTask(ctx context.Context, by core.Actor, id, note string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var boss, title string
		err := tx.QueryRowContext(ctx, `UPDATE eval_tasks SET status = 'claimed', claimed_at = $3, claim_note = $4 WHERE id::text = $1 AND assignee_id = $2 AND status = 'open' RETURNING assigned_by, title`,
			id, by.ID, s.now(), nz(strings.TrimSpace(note))).Scan(&boss, &title)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "ماكو مهمة مفتوحة إلك بهالرقم"}
		}
		if err != nil {
			return err
		}
		return notify(ctx, tx, boss, "خلصت المهمة «"+title+"» — أكدها", "/admin/eval-team?tab=tasks", "eval_task_claim:"+id)
	})
}

func (s *Service) taskInScope(ctx context.Context, tx *sql.Tx, sc core.Scope, id string) (string, string, error) {
	var assignee, status string
	if err := tx.QueryRowContext(ctx, `SELECT assignee_id, status FROM eval_tasks WHERE id::text = $1 FOR UPDATE`, id).Scan(&assignee, &status); err != nil {
		return "", "", httpx.NotFound{Msg: "المهمة مو موجودة"}
	}
	if err := s.covers(ctx, tx, sc, assignee); err != nil {
		return "", "", httpx.NotFound{Msg: "المهمة مو موجودة"}
	}
	return assignee, status, nil
}

// ConfirmTask المسؤول يأكد اللي خلصها الموظف (مو نفسه).
func (s *Service) ConfirmTask(ctx context.Context, by core.Actor, sc core.Scope, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		assignee, st, err := s.taskInScope(ctx, tx, sc, id)
		if err != nil {
			return err
		}
		if assignee == by.ID {
			return uerr{Msg: "ما تأكد مهمتك"}
		}
		if st != "claimed" {
			return uerr{Msg: "التأكيد بعد ما يگول الموظف «خلصت»"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_tasks SET status = 'done', done_by = $2, done_at = now() WHERE id::text = $1`, id, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActTeam, "eval_task", id, map[string]any{"status": "done"}, "")
	})
}

func (s *Service) CancelTask(ctx context.Context, by core.Actor, sc core.Scope, id, reason string) error {
	reason, err := clean(reason, 3, 500, "اكتب سبب الإلغاء")
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		assignee, _, err := s.taskInScope(ctx, tx, sc, id)
		if err != nil {
			return err
		}
		if assignee == by.ID {
			return uerr{Msg: "مهمتك ما تلغيها انت"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_tasks SET status = 'cancelled', cancel_reason = $2 WHERE id::text = $1`, id, reason); err != nil {
			return err
		}
		return record(ctx, tx, by, ActTeam, "eval_task", id, map[string]any{"status": "cancelled"}, reason)
	})
}

// ═══ ٥.٤ مشاكل الزملاء ═══

type ProblemIn struct {
	PartyA      string `json:"partyA"`
	PartyB      string `json:"partyB"`
	Description string `json:"description"`
}

func (s *Service) ReportProblem(ctx context.Context, by core.Actor, in ProblemIn) (string, error) {
	desc, err := clean(in.Description, 10, 2000, "اوصف المشكلة (10 حروف فما فوگ)")
	if err != nil {
		return "", err
	}
	if in.PartyA == in.PartyB {
		return "", uerr{Msg: "المشكلة بين اثنين"}
	}
	for _, p := range []string{in.PartyA, in.PartyB} {
		if _, err := evaluated(ctx, s.DB, p); err != nil {
			return "", err
		}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_problems (party_a, party_b, reported_by, description) VALUES ($1, $2, $3, $4) RETURNING id`,
			in.PartyA, in.PartyB, by.ID, desc).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "eval_problem", id, map[string]any{"a": in.PartyA, "b": in.PartyB}, "")
	})
	return id, err
}

// DecideProblem (٠.١٢) مدير الإدارة يحكم: منو الغلطان (أو ماحد) — بس هو ينحسب عليه.
func (s *Service) DecideProblem(ctx context.Context, by core.Actor, sc core.Scope, id, atFault, note string) error {
	note, err := clean(note, 3, 1000, "اكتب الحكم وسببه")
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var a, b string
		if err := tx.QueryRowContext(ctx, `SELECT party_a, party_b FROM eval_problems WHERE id::text = $1 AND status = 'pending' FOR UPDATE`, id).Scan(&a, &b); err != nil {
			return httpx.NotFound{Msg: "ماكو مشكلة تنتظر بهالرقم"}
		}
		if s.covers(ctx, tx, sc, a) != nil && s.covers(ctx, tx, sc, b) != nil {
			return httpx.NotFound{Msg: "ماكو مشكلة تنتظر بهالرقم"}
		}
		// يحكم على الغلطان بس إذا هو بنطاقه — و«ماحد غلطان» يحتاج الطرفين بنطاقه
		blame := []string{atFault}
		if atFault == "" {
			blame = []string{a, b}
		}
		for _, p := range blame {
			if p != "" && p != a && p != b {
				continue // يرفضه الفحص اللي بعده
			}
			if err := s.covers(ctx, tx, sc, p); err != nil {
				return uerr{Msg: "الحكم على موظف برّا وحداتك — يحكم بيها مسؤوله"}
			}
		}
		if by.ID == a || by.ID == b {
			return uerr{Msg: "انت طرف بالمشكلة — يحكم بيها غيرك"}
		}
		if atFault != "" && atFault != a && atFault != b {
			return uerr{Msg: "الغلطان واحد من الطرفين (أو ماحد)"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_problems SET status = 'decided', at_fault = $2, decided_by = $3, decided_at = now(), note = $4 WHERE id::text = $1`, id, nz(atFault), by.ID, note); err != nil {
			return err
		}
		return record(ctx, tx, by, ActConfirm, "eval_problem", id, map[string]any{"atFault": atFault}, note)
	})
}

// ═══ عذر التأخير ═══

// ExcuseWindow العذر خلال 7 أيام من اليوم.
const ExcuseWindow = 7

func (s *Service) SubmitExcuse(ctx context.Context, by core.Actor, day, reason string) (string, error) {
	d, err := clock.ParseDay(day)
	if err != nil || d.After(s.today()) || s.today().Sub(d) > ExcuseWindow*24*time.Hour {
		return "", uerr{Msg: fmt.Sprintf("العذر ليوم من آخر %d أيام", ExcuseWindow)}
	}
	reason, err = clean(reason, 3, 500, "اكتب العذر")
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO eval_late_excuses (account_id, day, reason) VALUES ($1, $2, $3) RETURNING id`, by.ID, d, reason).Scan(&id)
	})
	return id, err
}

type Excuse struct {
	ID        string  `json:"id"`
	AccountID string  `json:"accountId"`
	Name      string  `json:"name"`
	Day       string  `json:"day"`
	Reason    string  `json:"reason"`
	Status    string  `json:"status"`
	Note      *string `json:"note"`
}

func (s *Service) excuses(ctx context.Context, where string, args ...any) ([]Excuse, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id, x.account_id, a.display_name, x.day, x.reason, x.status, x.note FROM eval_late_excuses x JOIN accounts a ON a.id = x.account_id
		WHERE `+where+` ORDER BY x.status = 'pending' DESC, x.day DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Excuse{}
	for rows.Next() {
		var x Excuse
		var d time.Time
		if err := rows.Scan(&x.ID, &x.AccountID, &x.Name, &d, &x.Reason, &x.Status, &x.Note); err != nil {
			return nil, err
		}
		x.Day = clock.Format(d)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) TeamExcuses(ctx context.Context, sc core.Scope) ([]Excuse, error) {
	args := []any{s.today().AddDate(0, 0, -45)}
	return s.excuses(ctx, `x.day >= $1 AND `+s.inScope(sc, "x.account_id", &args), args...)
}

// DecideExcuse المسؤول المباشر: مقبول (التأخير ما ينحسب) أو مرفوض بسبب.
func (s *Service) DecideExcuse(ctx context.Context, by core.Actor, sc core.Scope, id string, accept bool, note string) error {
	note = strings.TrimSpace(note)
	if !accept && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "الرفض بسبب"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var who string
		if err := tx.QueryRowContext(ctx, `SELECT account_id FROM eval_late_excuses WHERE id::text = $1 AND status = 'pending' FOR UPDATE`, id).Scan(&who); err != nil {
			return httpx.NotFound{Msg: "ماكو عذر ينتظر بهالرقم"}
		}
		if err := s.covers(ctx, tx, sc, who); err != nil {
			return httpx.NotFound{Msg: "ماكو عذر ينتظر بهالرقم"}
		}
		if who == by.ID {
			return uerr{Msg: "عذرك يحسمه مسؤولك"}
		}
		st := "rejected"
		if accept {
			st = "accepted"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_late_excuses SET status = $2, decided_by = $3, decided_at = now(), note = $4 WHERE id::text = $1`, id, st, by.ID, nz(note)); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActTeam, "eval_excuse", id, map[string]any{"status": st}, note); err != nil {
			return err
		}
		return notify(ctx, tx, who, map[bool]string{true: "عذر تأخيرك انقبل", false: "عذر تأخيرك انرفض: " + note}[accept], "/me/evaluation", "eval_excuse:"+id)
	})
}

// ═══ ٥.٧ الشغل الإضافي ═══

func (s *Service) GrantExtra(ctx context.Context, by core.Actor, sc core.Scope, account string, points int, reason string) error {
	reason, err := clean(reason, 3, 500, "اكتب شنو الشغل الإضافي")
	if err != nil {
		return err
	}
	if points < 1 || points > 5 {
		return uerr{Msg: "من +1 لـ+5"}
	}
	if account == by.ID {
		return uerr{Msg: "ما تعطي نفسك"}
	}
	if _, err := evaluated(ctx, s.DB, account); err != nil {
		return err
	}
	if err := s.covers(ctx, s.DB, sc, account); err != nil {
		return err
	}
	d := s.today()
	month := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_extra_work (account_id, month, points, reason, granted_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			account, month, points, reason, by.ID).Scan(&id); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActTeam, "eval_extra", id, map[string]any{"account": account, "points": points}, reason); err != nil {
			return err
		}
		return notify(ctx, tx, account, fmt.Sprintf("+%d شغل إضافي: %s", points, reason), "/me/evaluation", "eval_extra:"+id)
	})
}

// ═══ ٥.٨ صندوق التأكيد (٠.٥) ═══

type Rating struct {
	ID        string     `json:"id"`
	SubjectID string     `json:"subjectId"`
	Subject   string     `json:"subject"`
	Rater     string     `json:"rater"`
	Source    string     `json:"source"`
	SourceAr  string     `json:"sourceAr"`
	Booking   *string    `json:"booking"`
	Stars     int        `json:"stars"`
	Reason    *string    `json:"reason"`
	Status    string     `json:"status"`
	Note      *string    `json:"note"`
	At        time.Time  `json:"at"`
	DecidedAt *time.Time `json:"decidedAt"`
}

type Problem struct {
	ID          string     `json:"id"`
	PartyA      string     `json:"partyA"`
	AName       string     `json:"aName"`
	PartyB      string     `json:"partyB"`
	BName       string     `json:"bName"`
	By          string     `json:"by"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	AtFault     *string    `json:"atFault"`
	Note        *string    `json:"note"`
	At          time.Time  `json:"at"`
	DecidedAt   *time.Time `json:"decidedAt"`
}

type Queue struct {
	Ratings    []Rating    `json:"ratings"`
	Problems   []Problem   `json:"problems"`
	Objections []Objection `json:"objections"` // ٠.٦
}

func (s *Service) ratings(ctx context.Context, where string, args ...any) ([]Rating, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.subject_id, a.display_name, b.display_name, r.source, k.code, r.stars, r.reason, r.status, r.decision_note, r.created_at, r.decided_at
		FROM eval_ratings r JOIN accounts a ON a.id = r.subject_id JOIN accounts b ON b.id = r.rater_id LEFT JOIN bookings k ON k.id = r.booking_id
		WHERE `+where+` ORDER BY r.created_at LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rating{}
	for rows.Next() {
		var x Rating
		if err := rows.Scan(&x.ID, &x.SubjectID, &x.Subject, &x.Rater, &x.Source, &x.Booking, &x.Stars, &x.Reason, &x.Status, &x.Note, &x.At, &x.DecidedAt); err != nil {
			return nil, err
		}
		x.SourceAr = SourceAr[x.Source]
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) problems(ctx context.Context, where string, args ...any) ([]Problem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.party_a, a.display_name, p.party_b, b.display_name, c.display_name, p.description, p.status, p.at_fault, p.note, p.created_at, p.decided_at
		FROM eval_problems p JOIN accounts a ON a.id = p.party_a JOIN accounts b ON b.id = p.party_b JOIN accounts c ON c.id = p.reported_by
		WHERE `+where+` ORDER BY p.created_at LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Problem{}
	for rows.Next() {
		var x Problem
		if err := rows.Scan(&x.ID, &x.PartyA, &x.AName, &x.PartyB, &x.BName, &x.By, &x.Description, &x.Status, &x.AtFault, &x.Note, &x.At, &x.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ConfirmQueue «⚖️ تنتظر تأكيدك»: السلبي لموظفين النطاق (مو اللي انت قيّمته ولا اللي عليك)، والمشاكل اللي طرف منها بنطاقك (وانت مو طرف).
func (s *Service) ConfirmQueue(ctx context.Context, by core.Actor, sc core.Scope) (Queue, error) {
	var q Queue
	if sc.Empty() {
		return Queue{Ratings: []Rating{}, Problems: []Problem{}, Objections: []Objection{}}, nil
	}
	args := []any{by.ID}
	var err error
	if q.Ratings, err = s.ratings(ctx, `r.status = 'pending' AND r.subject_id <> $1 AND r.rater_id <> $1 AND `+s.inScope(sc, "r.subject_id", &args), args...); err != nil {
		return q, err
	}
	args = []any{by.ID}
	a := s.inScope(sc, "p.party_a", &args)
	b := s.inScope(sc, "p.party_b", &args)
	if q.Problems, err = s.problems(ctx, `p.status = 'pending' AND $1 NOT IN (p.party_a, p.party_b) AND (`+a+` OR `+b+`)`, args...); err != nil {
		return q, err
	}
	q.Objections, err = s.PendingObjections(ctx, by, sc)
	return q, err
}

// DecideRating (٠.٥) يأكد السلبي (ينحسب) أو يقبل المبرر (ما ينحسب — بسبب).
func (s *Service) DecideRating(ctx context.Context, by core.Actor, sc core.Scope, id string, confirm bool, note string) error {
	note = strings.TrimSpace(note)
	if !confirm && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب المبرر اللي قبلته"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var subject, rater string
		if err := tx.QueryRowContext(ctx, `SELECT subject_id, rater_id FROM eval_ratings WHERE id::text = $1 AND status = 'pending' FOR UPDATE`, id).Scan(&subject, &rater); err != nil {
			return httpx.NotFound{Msg: "ماكو تقييم ينتظر بهالرقم"}
		}
		if err := s.covers(ctx, tx, sc, subject); err != nil {
			return httpx.NotFound{Msg: "ماكو تقييم ينتظر بهالرقم"}
		}
		if by.ID == subject || by.ID == rater {
			return uerr{Msg: "يأكده غيرك (انت طرف بيه)"}
		}
		st := "dismissed"
		if confirm {
			st = "confirmed"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_ratings SET status = $2, decided_by = $3, decided_at = now(), decision_note = $4 WHERE id::text = $1`, id, st, by.ID, nz(note)); err != nil {
			return err
		}
		return record(ctx, tx, by, ActConfirm, "eval_rating", id, map[string]any{"status": st}, note)
	})
}

// Sweep (٥.٨) تذكير يومي لكل مأكِّد بعدد اللي ينتظره بنطاقه — مرة باليوم.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	if s.Eng == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(ActConfirm))
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	sent := 0
	for _, id := range ids {
		a := core.Actor{ID: id, Kind: core.Staff}
		sc, err := s.Eng.ScopeFor(ctx, a, ActConfirm)
		if err != nil {
			return sent, err
		}
		q, err := s.ConfirmQueue(ctx, a, sc)
		if err != nil {
			return sent, err
		}
		if n := len(q.Ratings) + len(q.Problems) + len(q.Objections); n > 0 {
			key := "eval_confirm:" + clock.Format(s.today())
			var done bool
			if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE account_id = $1 AND event_key = $2)`, id, key).Scan(&done); err != nil || done {
				if err != nil {
					return sent, err
				}
				continue // مرة باليوم
			}
			if err := s.tx(ctx, func(tx *sql.Tx) error {
				return notify(ctx, tx, id, fmt.Sprintf("⚖️ %d تنتظر تأكيدك (تقييم سلبي، مشكلة، أو اعتراض)", n), "/admin/eval-confirm", key)
			}); err != nil {
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// ═══ «تقييماتي» — اللي يخص الموظف ═══

type Mine struct {
	ToRate   []ToRate `json:"toRate"`
	Tasks    []Task   `json:"tasks"`
	Report   *Report  `json:"todayReport"`
	Excuses  []Excuse `json:"excuses"`
	Received []Rating `json:"received"` // النجوم اللي جاته هالشهر (بلا اسم المقيّم للمعلّق)
}

func (s *Service) Mine(ctx context.Context, by core.Actor) (Mine, error) {
	var m Mine
	var err error
	if m.ToRate, err = s.ToRateList(ctx, by); err != nil {
		return m, err
	}
	if m.Tasks, err = s.MyTasks(ctx, by); err != nil {
		return m, err
	}
	rs, err := s.reports(ctx, `r.account_id = $1 AND r.day = $2`, by.ID, s.today())
	if err != nil {
		return m, err
	}
	if len(rs) > 0 {
		m.Report = &rs[0]
	}
	if m.Excuses, err = s.excuses(ctx, `x.account_id = $1 AND x.day >= $2`, by.ID, s.today().AddDate(0, 0, -45)); err != nil {
		return m, err
	}
	d := s.today()
	if m.Received, err = s.ratings(ctx, `r.subject_id = $1 AND r.created_at >= $2`, by.ID, time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, clock.Baghdad)); err != nil {
		return m, err
	}
	for i := range m.Received {
		m.Received[i].Rater = "" // يشوف المصدر (الليدر، المسؤول…) بلا اسم
	}
	return m, nil
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// People الموظفين اللي ينقيّمون بالنطاق (للاختيار بالصفحات). all = الشركة كلها (للمراقب ومشاكل الزملاء).
func (s *Service) People(ctx context.Context, sc core.Scope, except string) ([]Person, error) {
	args := []any{except}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner AND `+notExempt("a.id")+` AND a.id::text <> $1 AND `+s.inScope(sc, "a.id", &args)+` ORDER BY a.display_name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
