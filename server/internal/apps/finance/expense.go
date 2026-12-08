package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٣ المصاريف ═══

func init() {
	settings.RegisterList(settings.List{Kind: "expense_types", App: "finance", LabelAr: "أنواع المصاريف"})
	workflow.RegisterFlow(workflow.Flow{Code: ExpenseFlow, App: "finance", LabelAr: "مصروف", AmountLabel: "دينار", OnClose: onExpenseClose})
	workflow.RegisterFlow(workflow.Flow{Code: VoucherFlow, App: "finance", LabelAr: "سند صرف فوگ السقف", AmountLabel: "دينار", OnClose: onVoucherClose})
	// مراجعة الهجوم C2: التصفية «باسم» الماسك (حتى ما يقرر على صندوقه) بس عليه — ما يسحبها ولا يطلعله زر السحب
	workflow.RegisterFlow(workflow.Flow{Code: PettyCloseFlow, App: "finance", LabelAr: "تصفية صندوق دوّار", AmountLabel: "دينار", Against: true, OnClose: onPettyClose})
}

func nextCode(ctx context.Context, tx *sql.Tx, table, prefix string, day time.Time) (string, error) {
	var n int
	err := tx.QueryRowContext(ctx, `INSERT INTO `+table+` (year, last) VALUES ($1, 1) ON CONFLICT (year) DO UPDATE SET last = `+table+`.last + 1 RETURNING last`, day.Year()).Scan(&n)
	return fmt.Sprintf("%s-%d-%04d", prefix, day.Year(), n), err
}

// rootUnit وحدة يبدي منها المسار المرسوم (المسارات بوحدات برموزها، فالوحدة هنا شكلية).
func rootUnit(ctx context.Context, tx *sql.Tx) (string, error) {
	var u string
	if err := tx.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.parent_id IS NULL LIMIT 1`).Scan(&u); err != nil {
		return "", uerr{Msg: "ماكو هيكل فعال"}
	}
	return u, nil
}

type ExpenseIn struct {
	TypeID      string `json:"typeId"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	SpentOn     string `json:"spentOn"`
}

// SubmitExpense (٣.١) الموظف يرفع: النوع من القائمة، المبلغ، الوصف، والإيصال إجباري.
func (s *Service) SubmitExpense(ctx context.Context, by core.Actor, in ExpenseIn, name string, receipt io.Reader) (string, string, error) {
	in.Description = strings.TrimSpace(in.Description)
	day, err := clock.ParseDay(in.SpentOn)
	if err != nil || day.After(s.today()) {
		return "", "", uerr{Msg: "تاريخ المصروف غلط (ما يكون بالمستقبل)"}
	}
	if in.Amount <= 0 {
		return "", "", uerr{Msg: "المبلغ أكبر من صفر"}
	}
	if l := utf8.RuneCountInString(in.Description); l < 3 || l > 1000 {
		return "", "", uerr{Msg: "اكتب وصف المصروف"}
	}
	if receipt == nil {
		return "", "", uerr{Msg: "صورة الإيصال إجبارية"}
	}
	var id, code string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := settings.Check(ctx, tx, "expense_types", in.TypeID); err != nil {
			return uerr{Msg: "نوع المصروف مو من القائمة"}
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "finance", Purpose: "expense_receipt", Action: ActExpenseMine, Name: name, Body: receipt, Kinds: files.ImagesPDFs})
		if err != nil {
			return err
		}
		if code, err = nextCode(ctx, tx, "expense_counters", "EX", s.today()); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO expenses (code, account_id, type_id, amount, description, spent_on, receipt_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			code, by.ID, in.TypeID, in.Amount, in.Description, day, ref.ID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_events (expense_id, kind, file_id, by_id) VALUES ($1, 'submitted', $2, $3)`, id, ref.ID, by.ID); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActAudit)
		if err != nil {
			return err
		}
		// قبول النظام (finance): صاحب المصروف ما يدققه (٣.٢) — فـ«يحتاج تدقيق» ما يوصله
		to = without(to, by.ID)
		if err := notifyAll(ctx, tx, to, fmt.Sprintf("مصروف جديد %s: %d", code, in.Amount), "/admin/expenses", "fin-exp:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActExpenseMine, "expense", id, in, "")
	})
	return id, code, err
}

// Resubmit (٣.٢) المرجّع «ناقص» يرجع بإيصال جديد — القديم يبقى بالسجل.
func (s *Service) Resubmit(ctx context.Context, by core.Actor, id, note, name string, receipt io.Reader) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var owner, st string
		if err := tx.QueryRowContext(ctx, `SELECT account_id, status FROM expenses WHERE id::text = $1 FOR UPDATE`, id).Scan(&owner, &st); err != nil || owner != by.ID {
			return httpx.NotFound{Msg: "المصروف مو موجود"}
		}
		if st != "returned" {
			return uerr{Msg: "الإرجاع للمصروف الناقص بس"}
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "finance", Purpose: "expense_receipt", Action: ActExpenseMine, Name: name, Body: receipt, Kinds: files.ImagesPDFs})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expenses SET status = 'submitted', reason = NULL, receipt_id = $2 WHERE id::text = $1`, id, ref.ID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO expense_events (expense_id, kind, note, file_id, by_id) VALUES ($1, 'resubmitted', $2, $3, $4)`, id, nz(strings.TrimSpace(note)), ref.ID, by.ID); err != nil {
			return err
		}
		// مراجعة 12-04 (ثانية): كل حركة فلوس بسجل التدقيق العام هم
		return record(ctx, tx, by, ActExpenseMine, "expense", id, map[string]any{"status": "submitted", "receipt": ref.ID}, "")
	})
}

// CheckExpense (٣.٢) المحاسب يدقق الإيصال: ok ← الموافقة بالمحرك (رئيس الحسابات لحد السقف، وفوگه الإدارة) · short ← يرجع للموظف بسبب.
// اللي رفع المصروف ما يدققه، والمحرك ما يخليه يوافق عليه (صاحب الطلب).
func (s *Service) CheckExpense(ctx context.Context, by core.Actor, id string, ok bool, reason string) error {
	if !ok {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var owner, st, code string
		var amount int64
		err := tx.QueryRowContext(ctx, `SELECT account_id, status, code, amount FROM expenses WHERE id::text = $1 FOR UPDATE`, id).Scan(&owner, &st, &code, &amount)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "المصروف مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "submitted" {
			return uerr{Msg: "التدقيق للمصروف اللي ينتظر"}
		}
		if owner == by.ID {
			return uerr{Msg: "ما تدقق مصروفك"}
		}
		if !ok {
			if _, err := tx.ExecContext(ctx, `UPDATE expenses SET status = 'returned', reason = $2 WHERE id::text = $1`, id, reason); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO expense_events (expense_id, kind, note, by_id) VALUES ($1, 'returned', $2, $3)`, id, reason, by.ID); err != nil {
				return err
			}
			if err := record(ctx, tx, by, ActAudit, "expense", id, map[string]any{"status": "returned"}, reason); err != nil {
				return err
			}
			return notifications.Notify(ctx, tx, notifications.New{AccountID: owner, Category: "finance", Title: "المصروف " + code + " ناقص: " + reason, Link: "/me/expenses"})
		}
		cfg, err := s.Config(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expenses SET status = 'approval', checked_by = $2, checked_at = now() WHERE id::text = $1`, id, by.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_events (expense_id, kind, by_id) VALUES ($1, 'checked', $2)`, id, by.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActAudit, "expense", id, map[string]any{"status": "approval"}, ""); err != nil {
			return err
		}
		unit, err := rootUnit(ctx, tx)
		if err != nil {
			return err
		}
		path := workflow.DefaultPath
		if amount > cfg.ExpenseLimit {
			path = "over_limit"
		}
		_, _, err = s.WF.Open(ctx, tx, by, workflow.Start{Flow: ExpenseFlow, SubjectType: "expense", SubjectID: id, UnitID: unit, Amount: &amount, For: owner, Path: path,
			Title: "مصروف " + code, Link: "/admin/expenses"})
		return err
	})
}

func onExpenseClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	to, reason := "approved", any(nil)
	if o != workflow.Approved {
		to, reason = "rejected", "ما انوافق عليه"
		if o == workflow.Withdrawn {
			to, reason = "withdrawn", "انسحب طلب الموافقة"
		}
	}
	var owner, code string
	if err := tx.QueryRowContext(ctx, `UPDATE expenses SET status = $2, reason = $3, decided_at = now() WHERE id::text = $1 AND status = 'approval' RETURNING account_id, code`, r.SubjectID, to, reason).Scan(&owner, &code); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO expense_events (expense_id, kind) VALUES ($1, $2)`, r.SubjectID, to); err != nil {
		return err
	}
	title := "انوافق على المصروف " + code
	if to != "approved" {
		title = "المصروف " + code + " ما انوافق عليه"
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: owner, Category: "finance", Title: title, Link: "/me/expenses"})
}

type Expense struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	Account     string     `json:"account"`
	Type        string     `json:"type"`
	Amount      int64      `json:"amount"`
	Description string     `json:"description"`
	SpentOn     time.Time  `json:"spentOn"`
	Status      string     `json:"status"`
	Reason      *string    `json:"reason"`
	CheckedBy   *string    `json:"checkedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedAt   *time.Time `json:"decidedAt"`
}

// Expenses mine = مصاريف الشخص (٣.١) · وإلا للمحاسب حسب الحالة.
func (s *Service) Expenses(ctx context.Context, account, status string) ([]Expense, error) {
	where, args := `true`, []any{}
	if account != "" {
		args = append(args, account)
		where = `e.account_id = $1`
	} else if status != "" && status != "all" {
		args = append(args, status)
		where = `e.status = $1`
	} else if status == "" {
		where = `e.status IN ('submitted','approval')`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id, e.code, a.display_name, t.name_ar, e.amount, e.description, e.spent_on, e.status, e.reason, c.display_name, e.created_at, e.decided_at
		FROM expenses e JOIN accounts a ON a.id = e.account_id JOIN settings_items t ON t.id = e.type_id LEFT JOIN accounts c ON c.id = e.checked_by
		WHERE `+where+` ORDER BY e.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expense{}
	for rows.Next() {
		var x Expense
		if err := rows.Scan(&x.ID, &x.Code, &x.Account, &x.Type, &x.Amount, &x.Description, &x.SpentOn, &x.Status, &x.Reason, &x.CheckedBy, &x.CreatedAt, &x.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ReceiptOf الإيصال: صاحبه أو المحاسب.
func (s *Service) ReceiptOf(ctx context.Context, id, owner string) (string, error) {
	var file, acc string
	if err := s.DB.QueryRowContext(ctx, `SELECT receipt_id, account_id FROM expenses WHERE id::text = $1`, id).Scan(&file, &acc); err != nil || (owner != "" && acc != owner) {
		return "", httpx.NotFound{Msg: "المصروف مو موجود"}
	}
	return file, nil
}
