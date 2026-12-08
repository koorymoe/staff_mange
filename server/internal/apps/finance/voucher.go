package finance

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/projects"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ═══ ٥ سندات الصرف ═══

func init() {
	// ٥.٣ سند المشروع ينضاف لكلفة المشروع (ويا المواد)
	projects.ExtraCost = voucherCost
}

func voucherCost(ctx context.Context, tx *sql.Tx, project string) ([]projects.MaterialLine, error) {
	rows, err := tx.QueryContext(ctx, `SELECT code, recipient, amount, paid_at FROM vouchers WHERE project_id = $1 AND status = 'issued' ORDER BY paid_at`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []projects.MaterialLine
	for rows.Next() {
		var code, who string
		var amount int64
		var at time.Time
		if err := rows.Scan(&code, &who, &amount, &at); err != nil {
			return nil, err
		}
		c := code
		out = append(out, projects.MaterialLine{Source: "voucher", Item: "سند صرف — " + who, Qty: 1, Unit: &amount, Total: amount, Ref: &c, At: &at})
	}
	return out, rows.Err()
}

type VoucherIn struct {
	Target       string `json:"target"` // project · booking · external
	ProjectCode  string `json:"projectCode"`
	BookingCode  string `json:"bookingCode"`
	ExternalName string `json:"externalName"`
	Amount       int64  `json:"amount"`
	Recipient    string `json:"recipient"`
	PaidAt       string `json:"paidAt"` // YYYY-MM-DDTHH:MM (بغداد)
	Note         string `json:"note"`
}

// IssueVoucher (٥.١–٥.٢) الحسابات تصدر السند برقم تسلسلي. لحد السقف ينصدر، وفوگه ينتظر موافقة الإدارة.
func (s *Service) IssueVoucher(ctx context.Context, by core.Actor, in VoucherIn) (string, string, error) {
	in.Recipient, in.Note, in.ExternalName = strings.Join(strings.Fields(in.Recipient), " "), strings.TrimSpace(in.Note), strings.Join(strings.Fields(in.ExternalName), " ")
	paid, err := time.ParseInLocation("2006-01-02T15:04", in.PaidAt, clock.Baghdad)
	if err != nil || paid.After(s.now().Add(time.Hour)) {
		return "", "", uerr{Msg: "وقت الصرف غلط (ما يكون بالمستقبل)"}
	}
	if in.Amount <= 0 {
		return "", "", uerr{Msg: "المبلغ أكبر من صفر"}
	}
	if l := utf8.RuneCountInString(in.Recipient); l < 2 || l > 120 {
		return "", "", uerr{Msg: "اكتب المستلم"}
	}
	var id, code string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var project, booking, external any
		switch in.Target {
		case "project":
			var p, st string
			if err := tx.QueryRowContext(ctx, `SELECT id, status FROM projects WHERE code = $1`, strings.ToUpper(strings.TrimSpace(in.ProjectCode))).Scan(&p, &st); err != nil {
				return uerr{Msg: "المشروع مو موجود"}
			}
			if st == "rejected" {
				return uerr{Msg: "المشروع مرفوض"}
			}
			project = p
		case "booking":
			var b string
			if err := tx.QueryRowContext(ctx, `SELECT id FROM bookings WHERE code = $1`, strings.ToUpper(strings.TrimSpace(in.BookingCode))).Scan(&b); err != nil {
				return uerr{Msg: "الحجز مو موجود"}
			}
			booking = b
		case "external":
			if l := utf8.RuneCountInString(in.ExternalName); l < 2 || l > 160 {
				return uerr{Msg: "اكتب الجهة"}
			}
			external = in.ExternalName
		default:
			return uerr{Msg: "السند لمشروع أو حجز أو جهة برّا"}
		}
		cfg, err := s.Config(ctx)
		if err != nil {
			return err
		}
		if code, err = nextCode(ctx, tx, "voucher_counters", "PV", s.today()); err != nil {
			return err
		}
		st, issued := "issued", any(s.now())
		if in.Amount > cfg.VoucherLimit {
			st, issued = "pending", nil
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO vouchers (code, target, project_id, booking_id, external_name, amount, recipient, paid_at, note, status, created_by, issued_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			code, in.Target, project, booking, external, in.Amount, in.Recipient, paid, nz(in.Note), st, by.ID, issued).Scan(&id); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActVoucher, "voucher", id, in, ""); err != nil {
			return err
		}
		if st == "pending" {
			unit, err := rootUnit(ctx, tx)
			if err != nil {
				return err
			}
			amount := in.Amount
			_, _, err = s.WF.Open(ctx, tx, by, workflow.Start{Flow: VoucherFlow, SubjectType: "voucher", SubjectID: id, UnitID: unit, Amount: &amount,
				Title: fmt.Sprintf("سند صرف %s: %d لـ%s", code, in.Amount, in.Recipient), Link: "/admin/vouchers"})
			return err
		}
		return nil
	})
	return id, code, err
}

func onVoucherClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	if o == workflow.Approved {
		_, err := tx.ExecContext(ctx, `UPDATE vouchers SET status = 'issued', issued_at = now() WHERE id::text = $1 AND status = 'pending'`, r.SubjectID)
		return err
	}
	why := "ما انوافق عليه"
	if o == workflow.Withdrawn { // مراجعة 12-04 (ثانية): السحب مو رفض
		why = "انسحب طلب الموافقة"
	}
	_, err := tx.ExecContext(ctx, `UPDATE vouchers SET status = 'cancelled', reason = $2 WHERE id::text = $1 AND status = 'pending'`, r.SubjectID, why)
	return err
}

// CancelVoucher (٥.٢) ما ينحذف — يتلغى بسبب.
func (s *Service) CancelVoucher(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE vouchers SET status = 'cancelled', reason = $2 WHERE id::text = $1 AND status = 'issued'`, id, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "الإلغاء للسند الصادر (المعلّق ينسحب من طلب الموافقة)"}
		}
		return record(ctx, tx, by, ActVoucher, "voucher", id, map[string]any{"status": "cancelled"}, reason)
	})
}

type Voucher struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Target    string     `json:"target"`
	For       string     `json:"for"` // رقم المشروع أو الحجز أو اسم الجهة
	Amount    int64      `json:"amount"`
	Recipient string     `json:"recipient"`
	PaidAt    time.Time  `json:"paidAt"`
	Note      *string    `json:"note"`
	Status    string     `json:"status"`
	Reason    *string    `json:"reason"`
	By        string     `json:"by"`
	IssuedAt  *time.Time `json:"issuedAt"`
}

type VoucherMonth struct {
	Month  string    `json:"month"`
	List   []Voucher `json:"list"`
	Issued int64     `json:"issued"` // ٥.١ مجموع الشهر (الصادر بس)
}

// Vouchers سجل سندات الشهر بترتيب الرقم التسلسلي (الأحدث فوگ) — مو بوقت الصرف المكتوب (قبول النظام).
func (s *Service) Vouchers(ctx context.Context, month string) (VoucherMonth, error) {
	if month == "" {
		month = s.now().In(clock.Baghdad).Format("2006-01")
	}
	from, err := time.ParseInLocation("2006-01", month, clock.Baghdad)
	if err != nil {
		return VoucherMonth{}, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	out := VoucherMonth{Month: month, List: []Voucher{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id, v.code, v.target, COALESCE(p.code, b.code, v.external_name), v.amount, v.recipient, v.paid_at, v.note, v.status, v.reason, a.display_name, v.issued_at
		FROM vouchers v JOIN accounts a ON a.id = v.created_by LEFT JOIN projects p ON p.id = v.project_id LEFT JOIN bookings b ON b.id = v.booking_id
		WHERE v.paid_at >= $1 AND v.paid_at < $2 ORDER BY length(v.code) DESC, v.code DESC`, from, from.AddDate(0, 1, 0))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Voucher
		if err := rows.Scan(&v.ID, &v.Code, &v.Target, &v.For, &v.Amount, &v.Recipient, &v.PaidAt, &v.Note, &v.Status, &v.Reason, &v.By, &v.IssuedAt); err != nil {
			return out, err
		}
		if v.Status == "issued" {
			out.Issued += v.Amount
		}
		out.List = append(out.List, v)
	}
	return out, rows.Err()
}
