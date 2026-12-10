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

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/quotations"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٤.١ / ٤.٢ العرض والعقد ═══

// contractValue (٤.١) مصدر واحد: الموقّع ثابت، وقبله قيمة آخر نسخة صادرة من العرض المقبول. nil = ماكو قيمة بعد.
func contractValue(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, project string) (*int64, bool, error) {
	var signed sql.NullInt64
	var quoteTotal sql.NullInt64
	err := x.QueryRowContext(ctx, `SELECT p.contract_value,
		(SELECT v.total FROM quotations q JOIN quotation_versions v ON v.quotation_id = q.id AND v.state = 'issued'
			WHERE q.id = p.quotation_id AND q.status = 'accepted' ORDER BY v.number DESC LIMIT 1)
		FROM projects p WHERE p.id::text = $1`, project).Scan(&signed, &quoteTotal)
	if err != nil {
		return nil, false, err
	}
	if signed.Valid {
		return &signed.Int64, true, nil
	}
	if quoteTotal.Valid {
		return &quoteTotal.Int64, false, nil
	}
	return nil, false, nil
}

// LinkQuote (٤.١) يربط عرض سعر واحد بالمشروع (لنفس الزبون). قبل التوقيع يگدر يبدّله.
func (s *Service) LinkQuote(ctx context.Context, by core.Actor, id, quote string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if h.signed {
			return uerr{Msg: "العقد موقّع — العرض ثابت (التعديل يرفع)"}
		}
		var code, customer, st, qowner string
		var booked sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT code, customer_id, status, booking_id, owner_id FROM quotations WHERE id::text = $1`, quote).Scan(&code, &customer, &st, &booked, &qowner)
		// C46: عرض ما يشوفه (مو إله ولا لصاحب المشروع، وما عنده «كل العروض») = «مو موجود» — ما ينخطف لمشروع غيره
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !s.quoteVisible(ctx, by, qowner, h.owner)) {
			return uerr{Msg: "العرض مو موجود"}
		}
		if err != nil {
			return err
		}
		if booked.Valid { // مراجعة 12-04: العرض اللي صار حجز ما يصير عقد مشروع هم
			return uerr{Msg: "العرض انحوّل لحجز — ما يصير عقد مشروع"}
		}
		if customer != h.customer {
			return uerr{Msg: "العرض لزبون ثاني"}
		}
		if st == "rejected" || st == "withdrawn" || st == "expired" {
			return uerr{Msg: "العرض منتهي (مرفوض أو مسحوب أو منتهي الصلاحية)"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET quotation_id = $2 WHERE id = $1`, h.id, quote); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "quotation", h.quote.String, code, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"quotation": quote}, "")
	})
}

// quoteVisible (عروض ١.١/١.٢) العرض يشوفه اللي سواه و«كل العروض» والمالك — وبالمشروع هم عرض صاحب المشروع (الرئيس يربطه بداله).
func (s *Service) quoteVisible(ctx context.Context, by core.Actor, quoteOwner, projectOwner string) bool {
	if quoteOwner == by.ID || quoteOwner == projectOwner || (by.Kind == core.Staff && by.IsOwner) {
		return true
	}
	return s.Auth != nil && s.Auth.Authorize(ctx, by, quotations.ActAll, nil).Allow
}

// SignContract (٤.٢) «عقد موقّع»: العرض لازم مقبول، ويرفع نسخة العقد (صورة أو PDF)، والقيمة تثبت.
func (s *Service) SignContract(ctx context.Context, by core.Actor, id, name string, body io.Reader) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if h.signed {
			return uerr{Msg: "العقد موقّع من قبل — التعديل يرفع"}
		}
		value, _, err := contractValue(ctx, tx, h.id)
		if err != nil {
			return err
		}
		if value == nil {
			return uerr{Msg: "اربط عرض سعر مقبول أول — قيمته هي قيمة العقد"}
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "projects", Purpose: "contract", Action: ActOwn, Name: name, Body: body, Kinds: files.ImagesPDFs})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET contract_value = $2, contract_signed_at = now(), contract_file_id = $3 WHERE id = $1`, h.id, *value, ref.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "contract", "", fmt.Sprint(*value), "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"contract": *value}, "")
	})
}

func (s *Service) ContractFile(ctx context.Context, by core.Actor, id string) (string, error) {
	var file sql.NullString
	err := s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, readAccess)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT contract_file_id FROM projects WHERE id = $1`, h.id).Scan(&file)
	})
	if err == nil && !file.Valid {
		err = httpx.NotFound{Msg: "ماكو عقد موقّع"}
	}
	return file.String, err
}

// ChangeContract (٤.٢) تعديل قيمة العقد الموقّع يرفع لمدير الهندسية بسبب.
func (s *Service) ChangeContract(ctx context.Context, by core.Actor, id string, value int64, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	// C14: نفس حد العروض. مراجعة الهجوم C33: الصفر (أو رقم ما انقرا ووصل null) مو قيمة عقد
	if value <= 0 || value > quotations.MaxAmount {
		return uerr{Msg: "قيمة العقد لازم رقم أكبر من صفر وما تعبر حد المبالغ"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		if !h.signed {
			return uerr{Msg: "العقد مو موقّع — القيمة من العرض"}
		}
		var old int64
		var unit string
		if err := tx.QueryRowContext(ctx, `SELECT contract_value FROM projects WHERE id = $1`, h.id).Scan(&old); err != nil {
			return err
		}
		if old == value {
			return uerr{Msg: "نفس القيمة"}
		}
		var cid string
		if err := tx.QueryRowContext(ctx, `INSERT INTO project_contract_changes (project_id, old_value, new_value, reason, by_id) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			h.id, old, value, reason, by.ID).Scan(&cid); err != nil {
			if strings.Contains(err.Error(), "project_contract_changes_one") {
				return uerr{Msg: "اكو طلب تعديل ينتظر القرار"}
			}
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.parent_id IS NULL LIMIT 1`).Scan(&unit); err != nil {
			return uerr{Msg: "ماكو هيكل فعال"}
		}
		if err := event(ctx, tx, h.id, "contract_change", fmt.Sprint(old), fmt.Sprint(value), reason, by.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActOwn, h.id, map[string]any{"contract_change": value}, reason); err != nil {
			return err
		}
		_, _, err = s.WF.Open(ctx, tx, by, workflow.Start{Flow: ContractFlow, SubjectType: "project_contract_change", SubjectID: cid, UnitID: unit, Amount: &value,
			Title: fmt.Sprintf("تعديل عقد %s: %d ← %d", h.code, old, value), Link: link(h.id)})
		return err
	})
}

func onContractClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	to := map[workflow.Outcome]string{workflow.Approved: "approved", workflow.Rejected: "rejected", workflow.Withdrawn: "withdrawn"}[o]
	var project, by string
	var value int64
	if err := tx.QueryRowContext(ctx, `UPDATE project_contract_changes SET status = $2, decided_at = now() WHERE id::text = $1 AND status = 'pending' RETURNING project_id, new_value, by_id`,
		r.SubjectID, to).Scan(&project, &value, &by); err != nil {
		return err
	}
	title := "تعديل العقد ما انوافق عليه"
	if to == "approved" {
		var pst string // مراجعة 12-04: احتياط — المحسوم يسحب تعديله، بس إذا وصل هنا يرجع رسالة مو 500
		if err := tx.QueryRowContext(ctx, `SELECT status FROM projects WHERE id = $1`, project).Scan(&pst); err != nil {
			return err
		}
		if pst == "done" || pst == "rejected" {
			return uerr{Msg: "المشروع محسوم — التعديل ما ينطبق، ارفضه"}
		}
		if _, err := tx.ExecContext(ctx, `SELECT set_config('projects.contract_change', 'approved', true)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET contract_value = $2 WHERE id = $1`, project, value); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `SELECT set_config('projects.contract_change', '', true)`); err != nil {
			return err
		}
		title = fmt.Sprintf("انوافق على تعديل العقد: %d", value)
	}
	if err := event(ctx, tx, project, "contract_"+to, "", fmt.Sprint(value), "", ""); err != nil {
		return err
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: by, Category: "projects", Title: title, Link: link(project)})
}

// ═══ ٤.٤ الدفعات ═══

type PaymentIn struct {
	Amount int64  `json:"amount"`
	PaidOn string `json:"paidOn"` // YYYY-MM-DD
	Note   string `json:"note"`
}

func (s *Service) AddPayment(ctx context.Context, by core.Actor, id string, in PaymentIn) error {
	in.Note = strings.TrimSpace(in.Note)
	if in.Amount <= 0 || in.Amount > quotations.MaxAmount { // C14: بلا سقف چان مجموع دفعتين يفيض ويطيّح قوائم المشاريع للكل
		return uerr{Msg: "المبلغ أكبر من صفر وما يتجاوز حد المبالغ"}
	}
	day, err := time.Parse("2006-01-02", in.PaidOn)
	if err != nil || day.After(s.today()) {
		return uerr{Msg: "تاريخ الدفعة غلط (ما يكون بالمستقبل)"}
	}
	if utf8.RuneCountInString(in.Note) > 500 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		// L45: الدفعة ما تسبق بداية الشغل (المشروع أو حجزه أو عرضه — الأقدم) — قبلها تنقل الإيراد لشهر فات
		var since time.Time
		if err := tx.QueryRowContext(ctx, `SELECT LEAST((p.created_at AT TIME ZONE 'Asia/Baghdad')::date, (b.created_at AT TIME ZONE 'Asia/Baghdad')::date, (q.created_at AT TIME ZONE 'Asia/Baghdad')::date)
			FROM projects p LEFT JOIN bookings b ON b.id = p.booking_id LEFT JOIN quotations q ON q.id = p.quotation_id WHERE p.id = $1`, h.id).Scan(&since); err != nil {
			return err
		}
		if day.Before(since) {
			return uerr{Msg: "تاريخ الدفعة قبل بداية المشروع (" + clock.Format(since) + ")"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_payments (project_id, amount, paid_on, note, recorded_by) VALUES ($1, $2, $3, $4, $5)`, h.id, in.Amount, day, nz(in.Note), by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "payment", "", fmt.Sprint(in.Amount), in.Note, by.ID); err != nil {
			return err
		}
		if err := s.notifyConfirmers(ctx, tx, by.ID, fmt.Sprintf("دفعة %d على المشروع %s تنتظر التأكيد", in.Amount, h.code)); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"payment": in.Amount}, "")
	})
}

func (s *Service) notifyConfirmers(ctx context.Context, tx *sql.Tx, except, title string) error {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner AND a.id <> $3
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(ActPayments), except)
	if err != nil {
		return err
	}
	var to []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		to = append(to, v)
	}
	rows.Close()
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "projects", Title: title, Link: "/admin/project-payments"}); err != nil {
			return err
		}
	}
	return nil
}

// DecidePayment (٤.٤) يأكد الدفعة أو يلغيها بسبب. اللي سجّلها ما يأكدها (القاعدة).
func (s *Service) DecidePayment(ctx context.Context, by core.Actor, payment string, confirm bool, reason string) error {
	to := "confirmed"
	if !confirm {
		to = "cancelled"
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	} else {
		reason = ""
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var project, recorder, st, code string
		var amount int64
		err := tx.QueryRowContext(ctx, `SELECT y.project_id, y.recorded_by, y.status, y.amount, p.code FROM project_payments y JOIN projects p ON p.id = y.project_id WHERE y.id::text = $1 FOR UPDATE`, payment).
			Scan(&project, &recorder, &st, &amount, &code)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الدفعة مو موجودة"}
		}
		if err != nil {
			return err
		}
		if recorder == by.ID {
			return uerr{Msg: "اللي سجّل الدفعة ما يأكدها ولا يلغيها"}
		}
		if st == "cancelled" || (st == "confirmed" && confirm) {
			return uerr{Msg: "الدفعة محسومة"}
		}
		if st == "confirmed" && !confirm { // مراجعة 12-04 (٤.٥): المكتمل انحسب على دفعاته
			var pst string
			if err := tx.QueryRowContext(ctx, `SELECT status FROM projects WHERE id = $1`, project).Scan(&pst); err != nil {
				return err
			}
			if pst == "done" {
				return uerr{Msg: "المشروع مكتمل على هالدفعات — ما تنلغي دفعة مؤكدة"}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE project_payments SET status = $2, decided_by = $3, decided_at = now(), reason = $4 WHERE id::text = $1`, payment, to, by.ID, nz(reason)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, to_v, note, by_id) VALUES ($1, $2, $3, $4, $5)`, project, "payment_"+to, fmt.Sprint(amount), nz(reason), by.ID); err != nil {
			return err
		}
		title := fmt.Sprintf("دفعة %d على %s انأكدت", amount, code)
		if !confirm {
			title = fmt.Sprintf("دفعة %d على %s انلغت: %s", amount, code, reason)
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: recorder, Category: "projects", Title: title, Link: link(project)}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPayments, project, map[string]any{"payment": payment, "status": to}, reason)
	})
}

type Payment struct {
	ID         string     `json:"id"`
	ProjectID  string     `json:"projectId"`
	Project    string     `json:"project"`
	Amount     int64      `json:"amount"`
	PaidOn     time.Time  `json:"paidOn"`
	Note       *string    `json:"note"`
	Status     string     `json:"status"`
	RecordedBy string     `json:"recordedBy"`
	RecordedAt time.Time  `json:"recordedAt"`
	DecidedBy  *string    `json:"decidedBy"`
	DecidedAt  *time.Time `json:"decidedAt"`
	Reason     *string    `json:"reason"`
}

const payCols = `y.id, y.project_id, p.code, y.amount, y.paid_on, y.note, y.status, r.display_name, y.recorded_at, d.display_name, y.decided_at, y.reason
	FROM project_payments y JOIN projects p ON p.id = y.project_id JOIN accounts r ON r.id = y.recorded_by LEFT JOIN accounts d ON d.id = y.decided_by`

func scanPayments(rows *sql.Rows) ([]Payment, error) {
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var x Payment
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.Project, &x.Amount, &x.PaidOn, &x.Note, &x.Status, &x.RecordedBy, &x.RecordedAt, &x.DecidedBy, &x.DecidedAt, &x.Reason); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Payments (للمحاسب) pending = تنتظر التأكيد، أو الكل آخر 300.
func (s *Service) Payments(ctx context.Context, pending bool, project string) ([]Payment, error) {
	where := `($1 = '' OR y.project_id::text = $1)`
	if pending {
		where += ` AND y.status = 'pending'`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+payCols+` WHERE `+where+` ORDER BY y.recorded_at DESC LIMIT 300`, project)
	if err != nil {
		return nil, err
	}
	return scanPayments(rows)
}

// ═══ ٤.٣ حد 30 يوم (بالفاحص) ═══

// Sweep العرض المربوط بلا قبول، أو المقبول بلا عقد موقّع، بعد contract_days ← ينبّه صاحب المشروع ورئيسه (مرة وحدة).
func (s *Service) Sweep(ctx context.Context) (int, error) {
	sent := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT p.id, p.code, p.owner_id, q.status, c.contract_days FROM projects p JOIN quotations q ON q.id = p.quotation_id
			CROSS JOIN projects_config c
			WHERE p.status = 'active' AND p.contract_signed_at IS NULL AND (
				(q.status IN ('draft','pending','issued') AND q.created_at < $1::timestamptz - make_interval(days => c.contract_days))
				OR (q.status = 'accepted' AND q.decided_at < $1::timestamptz - make_interval(days => c.contract_days)))`, s.now())
		if err != nil {
			return err
		}
		type due struct {
			id, code, owner, st string
			days                int
		}
		var list []due
		for rows.Next() {
			var d due
			if err := rows.Scan(&d.id, &d.code, &d.owner, &d.st, &d.days); err != nil {
				rows.Close()
				return err
			}
			list = append(list, d)
		}
		rows.Close()
		for _, d := range list {
			what, key := fmt.Sprintf("عرض السعر صارله %d يوم بلا قبول", d.days), "prj-quote:"+d.id
			if d.st == "accepted" {
				what, key = fmt.Sprintf("العرض مقبول وصارله %d يوم بلا عقد موقّع", d.days), "prj-contract:"+d.id
			}
			if err := s.notifyHeads(ctx, tx, "المشروع "+d.code+": "+what, link(d.id), key, d.owner); err != nil {
				return err
			}
			sent++
		}
		return nil
	})
	return sent, err
}

// ═══ الإعدادات ═══

type Config struct {
	ContractDays int `json:"contractDays"`
	StallDays    int `json:"stallDays"`
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	var c Config
	err := s.DB.QueryRowContext(ctx, `SELECT contract_days, stall_days FROM projects_config WHERE id = 1`).Scan(&c.ContractDays, &c.StallDays)
	return c, err
}

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	if c.ContractDays < 1 || c.ContractDays > 365 || c.StallDays < 1 || c.StallDays > 365 {
		return uerr{Msg: "الأيام من 1 لـ365"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE projects_config SET contract_days = $1, stall_days = $2, updated_by = $3, updated_at = now() WHERE id = 1`, c.ContractDays, c.StallDays, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSettings, "config", c, "")
	})
}

// ═══ «💰 فلوس المشاريع» (نقل ProjectPaymentsPage القديم 12-10) ═══

type MoneyRow struct {
	ProjectID     string `json:"projectId"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Stage         int    `json:"stage"`
	StageAr       string `json:"stageAr"`
	Owner         string `json:"owner"`
	ContractValue *int64 `json:"contractValue"`
	Paid          int64  `json:"paid"`       // المؤكد بس
	Unverified    int64  `json:"unverified"` // ينتظر تأكيد المحاسب
	Payments      int    `json:"payments"`   // الدفعات الغير ملغية
}

// Money كل مشروع غير مرفوض: قيمة العقد، والمؤكد، واللي ينتظر التأكيد، وعدد الدفعات — للمحاسب.
func (s *Service) Money(ctx context.Context) ([]MoneyRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.code, p.name_ar, p.stage, a.display_name, p.contract_value,
			COALESCE(sum(y.amount) FILTER (WHERE y.status = 'confirmed'), 0), COALESCE(sum(y.amount) FILTER (WHERE y.status = 'pending'), 0),
			count(y.id) FILTER (WHERE y.status <> 'cancelled')
		FROM projects p JOIN accounts a ON a.id = p.owner_id LEFT JOIN project_payments y ON y.project_id = p.id
		WHERE p.status <> 'rejected' GROUP BY p.id, a.display_name ORDER BY p.code DESC LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyRow{}
	for rows.Next() {
		var m MoneyRow
		if err := rows.Scan(&m.ProjectID, &m.Code, &m.Name, &m.Stage, &m.Owner, &m.ContractValue, &m.Paid, &m.Unverified, &m.Payments); err != nil {
			return nil, err
		}
		m.StageAr = StageAr[m.Stage]
		out = append(out, m)
	}
	return out, rows.Err()
}
