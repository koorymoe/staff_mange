package evaluation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ المرحلة ج: الشهر — اعتراض 3 أيام ← قفل (٠.٦، ت٢٤، ت٢٥) ═══

// ObjectionDays (٠.٦) الاعتراض خلال 3 أيام من نهاية الشهر.
const ObjectionDays = 3

func (s *Service) snapshot(ctx context.Context, m time.Time) ([]Result, bool, error) {
	var st string
	err := s.DB.QueryRowContext(ctx, `SELECT status FROM eval_months WHERE month = $1`, m).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && st != "locked") {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT result FROM eval_snapshots WHERE month = $1`, m)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Result{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, false, err
		}
		var r Result
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, false, err
		}
		out = append(out, r)
	}
	return out, true, rows.Err()
}

type MonthInfo struct {
	Month    string     `json:"month"`
	Status   string     `json:"status"` // open (الشهر بعده) · objections · locked
	Deadline *time.Time `json:"deadline"`
	LockedAt *time.Time `json:"lockedAt"`
	Pending  int        `json:"pendingObjections"`
}

func (s *Service) monthInfo(ctx context.Context, m time.Time) (MonthInfo, error) {
	mi := MonthInfo{Month: fmtMonth(m), Status: "open"}
	err := s.DB.QueryRowContext(ctx, `SELECT status, deadline, locked_at, (SELECT count(*) FROM eval_objections o WHERE o.month = e.month AND o.status = 'pending') FROM eval_months e WHERE month = $1`, m).
		Scan(&mi.Status, &mi.Deadline, &mi.LockedAt, &mi.Pending)
	if errors.Is(err, sql.ErrNoRows) {
		return mi, nil
	}
	return mi, err
}

func (s *Service) MonthInfo(ctx context.Context, month string) (MonthInfo, error) {
	m, err := s.monthOr(month)
	if err != nil {
		return MonthInfo{}, err
	}
	return s.monthInfo(ctx, m)
}

// MonthSweep (الفاحص) أول الشهر: الشهر اللي فات ينفتح للاعتراض والكل يتبلّغ برقمه · بعد المهلة وبلا اعتراض معلّق: ينقفل ويتخزن.
func (s *Service) MonthSweep(ctx context.Context) (opened, locked bool, err error) {
	d := s.today()
	cur := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	prev := cur.AddDate(0, -1, 0)
	mi, err := s.monthInfo(ctx, prev)
	if err != nil {
		return false, false, err
	}
	if mi.Status == "open" {
		deadline := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, clock.Baghdad).AddDate(0, 0, ObjectionDays)
		rs, err := s.compute(ctx, prev)
		if err != nil {
			return false, false, err
		}
		if err := s.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO eval_months (month, deadline) VALUES ($1, $2) ON CONFLICT DO NOTHING`, prev, deadline); err != nil {
				return err
			}
			for _, r := range rs {
				if r.Final == nil {
					continue
				}
				if err := notify(ctx, tx, r.AccountID, fmt.Sprintf("تقييمك لشهر %s: %.1f — تگدر تعترض على أي بند لحد %s", fmtMonth(prev), *r.Final, clock.Format(clock.Day(deadline.Add(-time.Second)))),
					"/me/score?month="+fmtMonth(prev), "eval_month:"+fmtMonth(prev)); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	// ت٢٥ أي شهر فاتت مهلته وانحسمت كل اعتراضاته ينقفل — مو بس اللي فات (اعتراض معلّق من شهر قبل ما يخلّيه مفتوح للأبد)
	rows, err := s.DB.QueryContext(ctx, `SELECT e.month FROM eval_months e WHERE e.status = 'objections' AND e.deadline <= $1
		AND NOT EXISTS (SELECT 1 FROM eval_objections o WHERE o.month = e.month AND o.status = 'pending') ORDER BY e.month`, s.now())
	if err != nil {
		return false, false, err
	}
	var due []time.Time
	for rows.Next() {
		var m time.Time
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return false, false, err
		}
		due = append(due, m)
	}
	rows.Close()
	for _, m := range due {
		if err := s.lockMonth(ctx, m); err != nil {
			return false, locked, err
		}
		locked = true
	}
	return false, locked, nil
}

func (s *Service) lockMonth(ctx context.Context, prev time.Time) error {
	rs, err := s.compute(ctx, prev)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, r := range rs {
			raw, err := json.Marshal(r)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO eval_snapshots (month, account_id, result, final) VALUES ($1, $2, $3, $4)`, prev, r.AccountID, raw, r.Final); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE eval_months SET status = 'locked', locked_at = now() WHERE month = $1 AND status = 'objections'`, prev)
		return err
	})
}

type Objection struct {
	ID        string     `json:"id"`
	Month     string     `json:"month"`
	AccountID string     `json:"accountId"`
	Name      string     `json:"name"`
	Item      string     `json:"item"`
	ItemAr    string     `json:"itemAr"`
	Reason    string     `json:"reason"`
	Status    string     `json:"status"`
	Note      *string    `json:"note"`
	At        time.Time  `json:"at"`
	DecidedAt *time.Time `json:"decidedAt"`
}

func (s *Service) objections(ctx context.Context, where string, args ...any) ([]Objection, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id, o.month, o.account_id, a.display_name, o.item, o.reason, o.status, o.note, o.created_at, o.decided_at
		FROM eval_objections o JOIN accounts a ON a.id = o.account_id WHERE `+where+` ORDER BY o.created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Objection{}
	for rows.Next() {
		var x Objection
		var m time.Time
		if err := rows.Scan(&x.ID, &m, &x.AccountID, &x.Name, &x.Item, &x.Reason, &x.Status, &x.Note, &x.At, &x.DecidedAt); err != nil {
			return nil, err
		}
		x.Month, x.ItemAr = fmtMonth(m), ItemAr[x.Item]
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) MyObjections(ctx context.Context, by core.Actor) ([]Objection, error) {
	return s.objections(ctx, `o.account_id = $1 AND o.created_at >= $2`, by.ID, s.now().AddDate(0, -3, 0))
}

// Object (٠.٦) الموظف يعترض على بند بسبب — خلال مهلة الشهر بس.
func (s *Service) Object(ctx context.Context, by core.Actor, month, item, reason string) (string, error) {
	m, err := parseMonth(month)
	if err != nil {
		return "", err
	}
	if _, ok := ItemAr[item]; !ok {
		return "", uerr{Msg: "البند مو معروف"}
	}
	reason, err = clean(reason, 3, 1000, "اكتب سبب الاعتراض")
	if err != nil {
		return "", err
	}
	mi, err := s.monthInfo(ctx, m)
	if err != nil {
		return "", err
	}
	if mi.Status != "objections" || !s.now().Before(*mi.Deadline) {
		return "", uerr{Msg: fmt.Sprintf("الاعتراض خلال %d أيام من نهاية الشهر بس", ObjectionDays)}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_objections (month, account_id, item, reason) VALUES ($1, $2, $3, $4) RETURNING id`, m, by.ID, item, reason).Scan(&id); err != nil {
			if strings.Contains(err.Error(), "eval_objections_month_account_id_item_key") {
				return uerr{Msg: "اعترضت على هالبند من قبل"}
			}
			return err
		}
		return record(ctx, tx, by, ActMine, "eval_objection", id, map[string]any{"month": month, "item": item}, reason)
	})
	return id, err
}

// PendingObjections المدير: اعتراضات موظفين نطاقه اللي تنتظر.
func (s *Service) PendingObjections(ctx context.Context, by core.Actor, sc core.Scope) ([]Objection, error) {
	if sc.Empty() {
		return []Objection{}, nil
	}
	args := []any{by.ID}
	return s.objections(ctx, `o.status = 'pending' AND o.account_id <> $1 AND `+s.inScope(sc, "o.account_id", &args), args...)
}

// DecideObjection (٠.٦) مدير إدارته يقبل (البند يطلع — ت٢٤) أو يرفض بسبب.
func (s *Service) DecideObjection(ctx context.Context, by core.Actor, sc core.Scope, id string, accept bool, note string) error {
	if !accept {
		var err error
		if note, err = clean(note, 3, 1000, "اكتب سبب الرفض"); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var who, item string
		if err := tx.QueryRowContext(ctx, `SELECT account_id, item FROM eval_objections WHERE id::text = $1 AND status = 'pending' FOR UPDATE`, id).Scan(&who, &item); err != nil {
			return httpx.NotFound{Msg: "ماكو اعتراض ينتظر بهالرقم"}
		}
		if err := s.covers(ctx, tx, sc, who); err != nil {
			return httpx.NotFound{Msg: "ماكو اعتراض ينتظر بهالرقم"}
		}
		if who == by.ID {
			return uerr{Msg: "اعتراضك يحسمه غيرك"}
		}
		st := "rejected"
		if accept {
			st = "accepted"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eval_objections SET status = $2, decided_by = $3, decided_at = now(), note = $4 WHERE id::text = $1`, id, st, by.ID, nz(note)); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActConfirm, "eval_objection", id, map[string]any{"status": st}, note); err != nil {
			return err
		}
		msg := "اعتراضك على «" + ItemAr[item] + "» انقبل — البند طلع من شهرك"
		if !accept {
			msg = "اعتراضك على «" + ItemAr[item] + "» انرفض: " + note
		}
		return notify(ctx, tx, who, msg, "/me/score", "eval_objection:"+id)
	})
}
