package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ ٤ الصندوق الدوّار ═══

type Box struct {
	ID       string    `json:"id"`
	Name     string    `json:"nameAr"`
	HolderID string    `json:"holderId"`
	Holder   string    `json:"holder"`
	Ceiling  int64     `json:"ceiling"`
	Balance  int64     `json:"balance"`
	Pending  int       `json:"pending"` // صرف ينتظر التسوية
	Status   string    `json:"status"`
	Created  time.Time `json:"createdAt"`
	Moves    []PMove   `json:"moves,omitempty"`
}

type PMove struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Amount     int64     `json:"amount"`
	Booking    *string   `json:"booking"`
	Statement  *string   `json:"statement"`
	Review     *string   `json:"review"`
	ReviewNote *string   `json:"reviewNote"`
	By         string    `json:"by"`
	At         time.Time `json:"at"`
}

const boxCols = `b.id, b.name_ar, b.holder_id, a.display_name, b.ceiling,
	(SELECT COALESCE(sum(m.amount), 0) FROM petty_moves m WHERE m.box_id = b.id),
	(SELECT count(*) FROM petty_moves m WHERE m.box_id = b.id AND m.review = 'pending'), b.status, b.created_at
	FROM petty_boxes b JOIN accounts a ON a.id = b.holder_id`

func scanBox(sc interface{ Scan(...any) error }) (Box, error) {
	var b Box
	err := sc.Scan(&b.ID, &b.Name, &b.HolderID, &b.Holder, &b.Ceiling, &b.Balance, &b.Pending, &b.Status, &b.Created)
	return b, err
}

// Boxes للإدارة (كل الصناديق غير المصفّاة) أو holder = صندوق الماسك.
func (s *Service) Boxes(ctx context.Context, holder string) ([]Box, error) {
	where, args := `b.status <> 'closed'`, []any{}
	if holder != "" {
		where += ` AND b.holder_id = $1`
		args = append(args, holder)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+boxCols+` WHERE `+where+` ORDER BY b.name_ar`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Box{}
	for rows.Next() {
		b, err := scanBox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Box الصندوق ويا حركاته. holder غير فاضي = بس إذا هو ماسكه.
func (s *Service) Box(ctx context.Context, id, holder string) (Box, error) {
	b, err := scanBox(s.DB.QueryRowContext(ctx, `SELECT `+boxCols+` WHERE b.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && holder != "" && b.HolderID != holder) {
		return b, httpx.NotFound{Msg: "الصندوق مو موجود"}
	}
	if err != nil {
		return b, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.kind, m.amount, k.code, m.statement, m.review, m.review_note, a.display_name, m.at
		FROM petty_moves m JOIN accounts a ON a.id = m.by_id LEFT JOIN bookings k ON k.id = m.booking_id WHERE m.box_id = $1 ORDER BY m.id DESC LIMIT 300`, b.ID)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	b.Moves = []PMove{}
	for rows.Next() {
		var m PMove
		if err := rows.Scan(&m.ID, &m.Kind, &m.Amount, &m.Booking, &m.Statement, &m.Review, &m.ReviewNote, &m.By, &m.At); err != nil {
			return b, err
		}
		b.Moves = append(b.Moves, m)
	}
	return b, rows.Err()
}

// OpenBox (٤.١) رئيس الحسابات يفتح صندوق لماسك ويحدد مبلغه، ويعبّيه بأول تعبئة.
func (s *Service) OpenBox(ctx context.Context, by core.Actor, name, holder string, ceiling int64) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if l := utf8.RuneCountInString(name); l < 2 || l > 80 {
		return "", uerr{Msg: "اسم الصندوق من 2 لـ80 حرف"}
	}
	if ceiling <= 0 {
		return "", uerr{Msg: "مبلغ الصندوق أكبر من صفر"}
	}
	if holder == by.ID {
		return "", uerr{Msg: "ما تفتح صندوق لنفسك — التعبئة لازم من غير الماسك"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, holder).Scan(&ok); err != nil || !ok {
			return uerr{Msg: "الماسك لازم موظف فعال"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO petty_boxes (name_ar, holder_id, ceiling, created_by) VALUES ($1, $2, $3, $4) RETURNING id`, name, holder, ceiling, by.ID).Scan(&id); err != nil {
			if strings.Contains(err.Error(), "petty_boxes_holder_once") {
				return uerr{Msg: "الموظف ماسك صندوق من قبل"}
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO petty_moves (box_id, kind, amount, statement, by_id) VALUES ($1, 'topup', $2, 'أول تعبئة', $3)`, id, ceiling, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPetty, "petty_box", id, map[string]any{"holder": holder, "ceiling": ceiling}, "")
	})
	return id, err
}

type SpendIn struct {
	Amount      int64  `json:"amount"`
	BookingCode string `json:"bookingCode"`
	Statement   string `json:"statement"`
}

// Spend (٤.١) الماسك يصرف من صندوقه: البيان إجباري (حجز مربوط أو وصف 5 حروف فما فوگ)، والرصيد ما ينزل تحت الصفر.
func (s *Service) Spend(ctx context.Context, by core.Actor, in SpendIn) error {
	in.Statement, in.BookingCode = strings.TrimSpace(in.Statement), strings.ToUpper(strings.TrimSpace(in.BookingCode))
	if in.Amount <= 0 {
		return uerr{Msg: "المبلغ أكبر من صفر"}
	}
	if in.BookingCode == "" && utf8.RuneCountInString(in.Statement) < 5 {
		return uerr{Msg: "بيان الصرف إجباري: حجز مربوط أو وصف من 5 حروف فما فوگ"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var box, st string
		// مراجعة 12-04: FOR UPDATE — طلب التصفية بنفس اللحظة ما يفوّت صرف معلّق بصندوق ينسد
		err := tx.QueryRowContext(ctx, `SELECT id, status FROM petty_boxes WHERE holder_id = $1 AND status <> 'closed' FOR UPDATE`, by.ID).Scan(&box, &st)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "ماعندك صندوق"}
		}
		if err != nil {
			return err
		}
		if st != "active" {
			return uerr{Msg: "الصندوق بالتصفية"}
		}
		var booking any
		if in.BookingCode != "" {
			var b string
			if err := tx.QueryRowContext(ctx, `SELECT id FROM bookings WHERE code = $1`, in.BookingCode).Scan(&b); err != nil {
				return uerr{Msg: "الحجز مو موجود"}
			}
			booking = b
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO petty_moves (box_id, kind, amount, booking_id, statement, review, by_id) VALUES ($1, 'spend', $2, $3, $4, 'pending', $5)`,
			box, -in.Amount, booking, nz(in.Statement), by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPettyHold, "petty_box", box, in, "")
	})
}

type SettleIn struct {
	Approve []int64          `json:"approve"`
	Reject  map[int64]string `json:"reject"` // رقم الحركة ← السبب
}

// Settle (٤.٢) التسوية بموافقة غير الماسك: يقبل الصرف أو يرفضه بسبب، والمقبول يتعبّى للصندوق.
func (s *Service) Settle(ctx context.Context, by core.Actor, box string, in SettleIn) (int64, error) {
	var refill int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var holder, st, name string
		if err := tx.QueryRowContext(ctx, `SELECT holder_id, status, name_ar FROM petty_boxes WHERE id::text = $1 FOR UPDATE`, box).Scan(&holder, &st, &name); err != nil {
			return httpx.NotFound{Msg: "الصندوق مو موجود"}
		}
		if holder == by.ID {
			return uerr{Msg: "ماسك الصندوق ما يسوّي تسويته"}
		}
		if st == "closed" {
			return uerr{Msg: "الصندوق مصفّى"}
		}
		if len(in.Approve)+len(in.Reject) == 0 {
			return uerr{Msg: "اختار حركات للتسوية"}
		}
		review := func(id int64, to, note string) (int64, error) {
			var amount int64
			err := tx.QueryRowContext(ctx, `UPDATE petty_moves SET review = $3, review_note = $4, reviewed_by = $5, reviewed_at = now()
				WHERE id = $1 AND box_id::text = $2 AND review = 'pending' RETURNING amount`, id, box, to, nz(note), by.ID).Scan(&amount)
			if errors.Is(err, sql.ErrNoRows) {
				return 0, uerr{Msg: fmt.Sprintf("الحركة %d مو صرف ينتظر من هالصندوق", id)}
			}
			return amount, err
		}
		for _, id := range in.Approve {
			a, err := review(id, "approved", "")
			if err != nil {
				return err
			}
			refill -= a
		}
		for id, note := range in.Reject {
			note, err := reasonOK(note)
			if err != nil {
				return uerr{Msg: "رفض الصرف بسبب"}
			}
			if _, err := review(id, "rejected", note); err != nil {
				return err
			}
		}
		if refill > 0 && st == "active" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO petty_moves (box_id, kind, amount, statement, by_id) VALUES ($1, 'topup', $2, 'تعبئة بالتسوية', $3)`, box, refill, by.ID); err != nil {
				return err
			}
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: holder, Category: "finance", Title: fmt.Sprintf("تسوية «%s»: انقبل %d", name, refill), Link: "/me/petty"}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPetty, "petty_box", box, in, "")
	})
	return refill, err
}

// Topup (٤.٢) تعبئة يدوية بموافقة غير الماسك — ما تعبر مبلغ الصندوق (trigger).
func (s *Service) Topup(ctx context.Context, by core.Actor, box string, amount int64, note string) error {
	if amount <= 0 {
		return uerr{Msg: "المبلغ أكبر من صفر"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var holder, st string
		if err := tx.QueryRowContext(ctx, `SELECT holder_id, status FROM petty_boxes WHERE id::text = $1 FOR UPDATE`, box).Scan(&holder, &st); err != nil {
			return httpx.NotFound{Msg: "الصندوق مو موجود"}
		}
		if holder == by.ID {
			return uerr{Msg: "ماسك الصندوق ما يعبّيه لنفسه"}
		}
		if st != "active" {
			return uerr{Msg: "الصندوق مو فعال"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO petty_moves (box_id, kind, amount, statement, by_id) VALUES ($1, 'topup', $2, $3, $4)`, box, amount, nz(strings.TrimSpace(note)), by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPetty, "petty_box", box, map[string]any{"topup": amount}, note)
	})
}

// RequestClose (٤.٢) التصفية ترفع: الصندوق يصير «بالتصفية» والصرف يوقف، والقرار بالمحرك (الإدارة). بس بعد تسوية كل الصرف.
func (s *Service) RequestClose(ctx context.Context, by core.Actor, box, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var holder, st, name string
		var bal int64
		var pending int
		// مراجعة الهجوم C1: القفل أول والعد بجملة ثانية — بنفس الجملة العد من لقطة قبل انتظار القفل فيفوّت صرف هسه انسجل
		if err := tx.QueryRowContext(ctx, `SELECT holder_id, status, name_ar FROM petty_boxes WHERE id::text = $1 FOR UPDATE`, box).Scan(&holder, &st, &name); err != nil {
			return httpx.NotFound{Msg: "الصندوق مو موجود"}
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0), count(*) FILTER (WHERE review = 'pending') FROM petty_moves WHERE box_id::text = $1`, box).Scan(&bal, &pending); err != nil {
			return err
		}
		if st != "active" {
			return uerr{Msg: "الصندوق مو فعال"}
		}
		if pending > 0 {
			return uerr{Msg: "سوِّ تسوية الصرف المعلّق أول"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE petty_boxes SET status = 'closing' WHERE id::text = $1`, box); err != nil {
			return err
		}
		unit, err := rootUnit(ctx, tx)
		if err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActPetty, "petty_box", box, map[string]any{"close": bal}, reason); err != nil {
			return err
		}
		_, _, err = s.WF.Open(ctx, tx, by, workflow.Start{Flow: PettyCloseFlow, SubjectType: "petty_box", SubjectID: box, UnitID: unit, Amount: &bal, For: holder,
			Title: "تصفية صندوق «" + name + "»: " + reason, Link: "/admin/petty"})
		return err
	})
}

func onPettyClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	if o == workflow.Withdrawn {
		// مراجعة الهجوم C2: الطلب «باسم» الماسك (حتى ما يقرر على صندوقه) — بس هو ما يسحب تصفية فتحها غيره
		var byHolder bool
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(r.decided_by = b.holder_id AND (SELECT s.actor_id FROM workflow_steps s WHERE s.request_id = r.id AND s.event = 'opened' LIMIT 1) <> b.holder_id, false)
			FROM workflow_requests r JOIN petty_boxes b ON b.id::text = r.subject_id WHERE r.id::text = $1`, r.ID).Scan(&byHolder); err != nil {
			return err
		}
		if byHolder {
			return uerr{Msg: "تصفية الصندوق ما يسحبها ماسكه — القرار للإدارة"}
		}
	}
	if o != workflow.Approved {
		_, err := tx.ExecContext(ctx, `UPDATE petty_boxes SET status = 'active' WHERE id::text = $1 AND status = 'closing'`, r.SubjectID)
		return err
	}
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM petty_moves WHERE box_id::text = $1 AND review = 'pending'`, r.SubjectID).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return uerr{Msg: "بالصندوق صرف ما تدقق — دققه أول وبعدين وافق على التصفية"}
	}
	var bal int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM petty_moves WHERE box_id::text = $1`, r.SubjectID).Scan(&bal); err != nil {
		return err
	}
	if bal > 0 {
		var by string
		if err := tx.QueryRowContext(ctx, `SELECT requested_by FROM workflow_requests WHERE id::text = $1`, r.ID).Scan(&by); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO petty_moves (box_id, kind, amount, statement, by_id) VALUES ($1, 'close', $2, 'تصفية — الباقي رجع', $3)`, r.SubjectID, -bal, by); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE petty_boxes SET status = 'closed', closed_at = now() WHERE id::text = $1 AND status = 'closing'`, r.SubjectID)
	return err
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Holders الموظفين الفعّالين اللي ينفتح الهم صندوق (مو المالك، ومو اللي عنده صندوق مفتوح).
func (s *Service) Holders(ctx context.Context) ([]Person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND NOT EXISTS (SELECT 1 FROM petty_boxes b WHERE b.holder_id = a.id AND b.status <> 'closed') ORDER BY a.display_name`)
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
