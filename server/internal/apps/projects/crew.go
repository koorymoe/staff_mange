package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٥.١ زيارات الكادر بمحرك الحجوزات: نفس فحص التعارض بالاتجاهين ═══

func init() {
	bookings.ExtraBusy = visitBusy
}

func hhmm(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// visitBusy (يتسجل بـbookings.ExtraBusy) الفني عنده زيارة مشروع موافق عليها تتداخل ويا الوقت؟
func visitBusy(ctx context.Context, x bookings.RowQuerier, account string, sl bookings.Slot, except string) (string, error) {
	var code string
	var st, dur int
	err := x.QueryRowContext(ctx, `SELECT p.code, v.start_min, v.duration_minutes FROM project_visit_crew c JOIN project_visits v ON v.id = c.visit_id JOIN projects p ON p.id = v.project_id
		WHERE c.account_id::text = $1 AND v.status = 'approved' AND v.day = $2 AND v.id::text <> $5
		  AND v.start_min < $4 AND v.start_min + v.duration_minutes > $3 ORDER BY v.start_min LIMIT 1`, account, sl.Day, sl.Start, sl.End(), except).Scan(&code, &st, &dur)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("زيارة مشروع %s من %s لـ%s", code, hhmm(st), hhmm(st+dur)), nil
}

type VisitIn struct {
	Date      string   `json:"date"`  // YYYY-MM-DD
	Start     string   `json:"start"` // HH:MM
	Duration  int      `json:"durationMinutes"`
	Suggested []string `json:"suggested"` // الفنيين المقترحين
	Notes     string   `json:"notes"`
}

func (s *Service) holdersOf(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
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

func notifyAll(ctx context.Context, tx *sql.Tx, to []string, title, link, key string) error {
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "projects", Title: title, Link: link, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

// RequestVisit (٥.١) صاحب المشروع يطلب كادر بموعد ومدة ← إدارة الكوادر.
func (s *Service) RequestVisit(ctx context.Context, by core.Actor, id string, in VisitIn) (string, error) {
	in.Notes = strings.TrimSpace(in.Notes)
	day, err := clock.ParseDay(in.Date)
	if err != nil || day.Before(s.today()) {
		return "", uerr{Msg: "التاريخ غلط (ما يكون بالماضي)"}
	}
	t, err := time.Parse("15:04", in.Start)
	if err != nil {
		return "", uerr{Msg: "ساعة البداية بصيغة 09:30"}
	}
	if in.Duration < 15 || in.Duration > 720 {
		return "", uerr{Msg: "المدة من 15 دقيقة لـ12 ساعة"}
	}
	if utf8.RuneCountInString(in.Notes) > 1000 || len(in.Suggested) > 20 {
		return "", uerr{Msg: "ملاحظات أو مقترحين أكثر من اللازم"}
	}
	var vid string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO project_visits (project_id, day, start_min, duration_minutes, notes, suggested, requested_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			h.id, day, t.Hour()*60+t.Minute(), in.Duration, nz(in.Notes), pq.Array(nonEmpty(in.Suggested)), by.ID).Scan(&vid); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "visit", "", in.Date+" "+in.Start, in.Notes, by.ID); err != nil {
			return err
		}
		to, err := s.holdersOf(ctx, tx, ActCrew)
		if err != nil {
			return err
		}
		return notifyAll(ctx, tx, to, fmt.Sprintf("طلب كادر لمشروع %s: %s %s (%d دقيقة)", h.code, in.Date, in.Start, in.Duration), "/admin/project-visits", "prj-visit:"+vid)
	})
	return vid, err
}

func nonEmpty(v []string) []string {
	out := []string{}
	for _, x := range v {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

type visitRow struct {
	project, code, requester, status string
	sl                               bookings.Slot
}

func lockVisit(ctx context.Context, tx *sql.Tx, id string) (visitRow, error) {
	var v visitRow
	err := tx.QueryRowContext(ctx, `SELECT v.project_id, p.code, v.requested_by, v.status, v.day, v.start_min, v.duration_minutes FROM project_visits v JOIN projects p ON p.id = v.project_id
		WHERE v.id::text = $1 FOR UPDATE OF v`, id).Scan(&v.project, &v.code, &v.requester, &v.status, &v.sl.Day, &v.sl.Start, &v.sl.Dur)
	if errors.Is(err, sql.ErrNoRows) {
		return v, httpx.NotFound{Msg: "الزيارة مو موجودة"}
	}
	v.sl.Day = clock.Day(v.sl.Day)
	return v, err
}

// DecideVisit (٥.١) إدارة الكوادر: توافق وتعيّن الفنيين (نفس فحص تعارض الحجوزات والإجازات والزيارات) أو ترفض بسبب.
func (s *Service) DecideVisit(ctx context.Context, by core.Actor, id string, approve bool, crew []string, reason string) error {
	crew = nonEmpty(crew)
	if !approve {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	} else if len(crew) == 0 || len(crew) > 20 {
		return uerr{Msg: "عيّن فني واحد عالأقل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		v, err := lockVisit(ctx, tx, id)
		if err != nil {
			return err
		}
		if v.status != "pending" {
			return uerr{Msg: "الطلب " + VisitAr[v.status]}
		}
		to, title := "rejected", fmt.Sprintf("طلب الكادر لمشروع %s انرفض: %s", v.code, reason)
		if approve {
			var pst string // مراجعة 12-04: المشروع المحسوم ما ياخذ كادر
			if err := tx.QueryRowContext(ctx, `SELECT status FROM projects WHERE id = $1`, v.project).Scan(&pst); err != nil {
				return err
			}
			if pst == "done" || pst == "rejected" {
				return uerr{Msg: "المشروع محسوم — ارفض الطلب"}
			}
			to = "approved"
			if err := bookings.CheckFree(ctx, tx, crew, v.sl, id); err != nil {
				return err
			}
			for _, a := range crew {
				if _, err := tx.ExecContext(ctx, `INSERT INTO project_visit_crew (visit_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, a); err != nil {
					return err
				}
			}
			title = fmt.Sprintf("انوافق على كادر مشروع %s: %s %s", v.code, clock.Format(v.sl.Day), hhmm(v.sl.Start))
			if err := notifyAll(ctx, tx, crew, fmt.Sprintf("عندك زيارة مشروع %s يوم %s من %s لـ%s", v.code, clock.Format(v.sl.Day), hhmm(v.sl.Start), hhmm(v.sl.End())), link(v.project), "prj-visit-crew:"+id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE project_visits SET status = $2, reason = $3, decided_by = $4, decided_at = now() WHERE id::text = $1`, id, to, nz(reason), by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, v.project, "visit_"+to, "", clock.Format(v.sl.Day)+" "+hhmm(v.sl.Start), reason, by.ID); err != nil {
			return err
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: v.requester, Category: "projects", Title: title, Link: link(v.project)}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCrew, v.project, map[string]any{"visit": id, "status": to, "crew": crew}, reason)
	})
}

// CloseVisit صاحب المشروع: done «تمت التلبية» (الموافق عليها) أو cancel بسبب (المعلّقة أو الموافق عليها — والوقت ينفك).
func (s *Service) CloseVisit(ctx context.Context, by core.Actor, id, action, reason string) error {
	if action == "cancel" {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	} else if action != "done" {
		return uerr{Msg: "إجراء مو معروف"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		v, err := lockVisit(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, _, err := s.open(ctx, tx, by, v.project, manageAccess); err != nil {
			return err
		}
		to := "cancelled"
		if action == "done" {
			if v.status != "approved" {
				return uerr{Msg: "«تمت التلبية» للزيارة الموافق عليها بس"}
			}
			// C47: قبل موعدها ما تتسكّر «تمت» — چان وقت الكادر ينفك وينحجزون فوگها (٥.١)؛ قبل الموعد = إلغاء بسبب
			start := time.Date(v.sl.Day.Year(), v.sl.Day.Month(), v.sl.Day.Day(), 0, 0, 0, 0, clock.Baghdad).Add(time.Duration(v.sl.Start) * time.Minute)
			if s.now().Before(start) {
				return uerr{Msg: "الزيارة بعد ما بدت (" + clock.Format(v.sl.Day) + " " + hhmm(v.sl.Start) + ") — «تمت التلبية» بعد موعدها"}
			}
			to = "done"
		} else if v.status != "pending" && v.status != "approved" {
			return uerr{Msg: "الزيارة " + VisitAr[v.status]}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE project_visits SET status = $2, reason = $3, decided_by = COALESCE(decided_by, $4), decided_at = COALESCE(decided_at, now()) WHERE id::text = $1`, id, to, nz(reason), by.ID); err != nil {
			return err
		}
		return event(ctx, tx, v.project, "visit_"+to, "", clock.Format(v.sl.Day)+" "+hhmm(v.sl.Start), reason, by.ID)
	})
}

type Visit struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Project   string    `json:"project"`
	Name      string    `json:"name"`
	Day       time.Time `json:"day"`
	Start     string    `json:"start"`
	Duration  int       `json:"durationMinutes"`
	Notes     *string   `json:"notes"`
	Suggested []string  `json:"suggested"` // الأسماء
	Crew      []string  `json:"crew"`
	Status    string    `json:"status"`
	StatusAr  string    `json:"statusAr"`
	Reason    *string   `json:"reason"`
	Requester string    `json:"requester"`
}

const visitCols = `v.id, v.project_id, p.code, p.name_ar, v.day, v.start_min, v.duration_minutes, v.notes,
	ARRAY(SELECT a.display_name FROM accounts a WHERE a.id = ANY(v.suggested) ORDER BY a.display_name),
	ARRAY(SELECT a.display_name FROM project_visit_crew c JOIN accounts a ON a.id = c.account_id WHERE c.visit_id = v.id ORDER BY a.display_name),
	v.status, v.reason, r.display_name
	FROM project_visits v JOIN projects p ON p.id = v.project_id JOIN accounts r ON r.id = v.requested_by`

func scanVisits(rows *sql.Rows) ([]Visit, error) {
	defer rows.Close()
	out := []Visit{}
	for rows.Next() {
		var v Visit
		var st int
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.Project, &v.Name, &v.Day, &st, &v.Duration, &v.Notes, pq.Array(&v.Suggested), pq.Array(&v.Crew), &v.Status, &v.Reason, &v.Requester); err != nil {
			return nil, err
		}
		v.Start, v.StatusAr = hhmm(st), VisitAr[v.Status]
		out = append(out, v)
	}
	return out, rows.Err()
}

// Visits (لإدارة الكوادر) pending = تنتظر، upcoming = الموافق عليها من اليوم.
func (s *Service) Visits(ctx context.Context, which string) ([]Visit, error) {
	where := `v.status = 'pending'`
	if which == "upcoming" {
		where = `v.status = 'approved' AND v.day >= $1::date`
	} else {
		where += ` AND $1::date IS NOT NULL`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+visitCols+` WHERE `+where+` ORDER BY v.day, v.start_min LIMIT 300`, s.today())
	if err != nil {
		return nil, err
	}
	return scanVisits(rows)
}

// CrewOptions (٥.١) الفنيين بحالتهم بوقت الزيارة (مشغول بحجز أو زيارة، أو بإجازة) — من محرك الحجوزات.
func (s *Service) CrewOptions(ctx context.Context, id string) ([]bookings.CrewOption, error) {
	var day time.Time
	var st, dur int
	if err := s.DB.QueryRowContext(ctx, `SELECT day, start_min, duration_minutes FROM project_visits WHERE id::text = $1`, id).Scan(&day, &st, &dur); err != nil {
		return nil, httpx.NotFound{Msg: "الزيارة مو موجودة"}
	}
	if s.Bookings == nil {
		return []bookings.CrewOption{}, nil
	}
	return s.Bookings.CrewOptions(ctx, clock.Format(day), hhmm(st), dur, "")
}
