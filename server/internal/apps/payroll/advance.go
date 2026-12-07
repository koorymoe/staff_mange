package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ ٧.٤ / ٧.٨ السلف ═══

type Advance struct {
	ID           string     `json:"id"`
	AccountID    string     `json:"accountId"`
	Name         string     `json:"name"`
	Amount       int64      `json:"amount"`
	Installments int        `json:"installments"`
	Installment  int64      `json:"installment"`
	Note         *string    `json:"note"`
	Status       string     `json:"status"`
	StatusAr     string     `json:"statusAr"`
	StartMonth   *string    `json:"startMonth"`
	Reason       *string    `json:"reason"`
	Paid         int64      `json:"paid"` // من الكشوف المقفولة بس
	Remaining    int64      `json:"remaining"`
	DecidedAt    *time.Time `json:"decidedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

const advCols = `a.id, a.account_id, x.display_name, a.amount, a.installments, a.installment, a.note, a.status, a.start_month, a.reason, a.decided_at, a.created_at,
	(SELECT COALESCE(sum(sl.advance), 0) FROM payroll_slips sl JOIN payroll_runs r ON r.id = sl.run_id AND r.status = 'locked' WHERE sl.advance_id = a.id)`

func scanAdvance(sc interface{ Scan(...any) error }) (Advance, error) {
	var a Advance
	var start sql.NullTime
	err := sc.Scan(&a.ID, &a.AccountID, &a.Name, &a.Amount, &a.Installments, &a.Installment, &a.Note, &a.Status, &start, &a.Reason, &a.DecidedAt, &a.CreatedAt, &a.Paid)
	if start.Valid {
		v := fmtMonth(start.Time)
		a.StartMonth = &v
	}
	a.StatusAr = AdvanceAr[a.Status]
	if a.Status == "active" {
		a.Remaining = a.Amount - a.Paid
	}
	return a, err
}

func (s *Service) advances(ctx context.Context, where string, args ...any) ([]Advance, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+advCols+` FROM payroll_advances a JOIN accounts x ON x.id = a.account_id WHERE `+where+` ORDER BY a.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Advance{}
	for rows.Next() {
		a, err := scanAdvance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Advances (المالك) حسب الحالة: open = تنتظر + فعّالة.
func (s *Service) Advances(ctx context.Context, status string) ([]Advance, error) {
	switch status {
	case "", "open":
		return s.advances(ctx, `a.status IN ('requested','active')`)
	case "all":
		return s.advances(ctx, `true`)
	}
	return s.advances(ctx, `a.status = $1`, status)
}

// installmentOf القسط = المبلغ ÷ الأقساط (لفوگ).
func installmentOf(amount int64, n int) int64 { return (amount + int64(n) - 1) / int64(n) }

// halfOK (٧.٨) القسط ما يعبر نص الراتب.
func halfOK(installment, salary int64) error {
	if installment*2 > salary {
		return uerr{Msg: fmt.Sprintf("القسط %d أكثر من نص الراتب (%d) — زيد عدد الأقساط", installment, salary/2)}
	}
	return nil
}

type AdvanceIn struct {
	Amount       int64  `json:"amount"`
	Installments int    `json:"installments"`
	Note         string `json:"note"`
}

// RequestAdvance (٧.٨) الموظف يطلب: المبلغ والأقساط (لحد 12). سلفة مفتوحة وحدة، والقسط لحد نص راتبه.
func (s *Service) RequestAdvance(ctx context.Context, by core.Actor, in AdvanceIn) (string, error) {
	name, err := staff(ctx, s.DB, by.ID)
	if err != nil {
		return "", err
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Amount <= 0 {
		return "", uerr{Msg: "المبلغ أكبر من صفر"}
	}
	if in.Installments < 1 || in.Installments > MaxInstallments {
		return "", uerr{Msg: fmt.Sprintf("الأقساط من 1 لـ%d", MaxInstallments)}
	}
	if utf8.RuneCountInString(in.Note) > 500 {
		return "", uerr{Msg: "الملاحظة طويلة"}
	}
	salary, err := salaryAt(ctx, s.DB, by.ID, s.thisMonth())
	if err != nil {
		return "", err
	}
	if salary == 0 {
		return "", uerr{Msg: "ما عندك راتب مسجل — راجع الإدارة"}
	}
	if err := halfOK(installmentOf(in.Amount, in.Installments), salary); err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var note any
		if in.Note != "" {
			note = in.Note
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO payroll_advances (account_id, amount, installments, installment, note) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			by.ID, in.Amount, in.Installments, installmentOf(in.Amount, in.Installments), note).Scan(&id); err != nil {
			return err
		}
		return notifyOwners(ctx, tx, "طلب سلفة من "+name, "/admin/payroll?tab=advances", "advance:"+id)
	})
	return id, err
}

// WithdrawAdvance الموظف يسحب طلبه قبل القرار.
func (s *Service) WithdrawAdvance(ctx context.Context, by core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payroll_advances SET status = 'withdrawn' WHERE id::text = $1 AND account_id = $2 AND status = 'requested'`, id, by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "ماكو طلب سلفة ينتظر"}
		}
		return nil
	})
}

type Decision struct {
	Approve      bool   `json:"approve"`
	Installments int    `json:"installments"` // صفر = مثل ما طلب
	Reason       string `json:"reason"`
}

// DecideAdvance (٧.٤) المالك يوافق (ويقدر يعدّل الأقساط) أو يرفض بسبب. الأقساط تبدي من أول شهر كشفه مو مقفول.
func (s *Service) DecideAdvance(ctx context.Context, by core.Actor, id string, d Decision) error {
	start := s.thisMonth()
	return s.tx(ctx, func(tx *sql.Tx) error {
		// الكشوف أول وبعدين السلفة — نفس ترتيب الأقفال بكل الرواتب (C51)
		if err := holdRuns(ctx, tx, start); err != nil {
			return err
		}
		var account string
		var amount int64
		var n int
		err := tx.QueryRowContext(ctx, `SELECT account_id, amount, installments FROM payroll_advances WHERE id::text = $1 AND status = 'requested' FOR UPDATE`, id).Scan(&account, &amount, &n)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "ماكو طلب سلفة ينتظر"}
		}
		if err != nil {
			return err
		}
		if account == by.ID {
			return uerr{Msg: "سلفتك ما توافق عليها انت"}
		}
		if !d.Approve {
			reason, err := reasonOK(d.Reason)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE payroll_advances SET status = 'rejected', reason = $2, decided_by = $3, decided_at = now() WHERE id::text = $1`, id, reason, by.ID); err != nil {
				return err
			}
			if err := record(ctx, tx, by, "advance", id, map[string]any{"status": "rejected"}, reason); err != nil {
				return err
			}
			return notify(ctx, tx, account, "طلب سلفتك انرفض: "+reason, "/me/salary", "advance:"+id)
		}
		if d.Installments != 0 {
			if d.Installments < 1 || d.Installments > MaxInstallments {
				return uerr{Msg: fmt.Sprintf("الأقساط من 1 لـ%d", MaxInstallments)}
			}
			n = d.Installments
		}
		locked, err := lastLocked(ctx, tx)
		if err != nil {
			return err
		}
		if !start.After(locked) {
			start = locked.AddDate(0, 1, 0)
		}
		salary, err := salaryAt(ctx, tx, account, start)
		if err != nil {
			return err
		}
		inst := installmentOf(amount, n)
		if err := halfOK(inst, salary); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_advances SET status = 'active', installments = $2, installment = $3, start_month = $4, decided_by = $5, decided_at = now() WHERE id::text = $1`,
			id, n, inst, start, by.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, by, "advance", id, map[string]any{"status": "active", "installments": n, "start": fmtMonth(start)}, ""); err != nil {
			return err
		}
		return notify(ctx, tx, account, fmt.Sprintf("انوافق على سلفتك: %d قسط من كشف %s", n, fmtMonth(start)), "/me/salary", "advance:"+id)
	})
}
