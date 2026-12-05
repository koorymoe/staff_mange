// Package quotations — عروض الأسعار (قواعد العروض — معتمدة 12-03).
package quotations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	_ "alamani/internal/apps/stock" // بند المنتج من كتالوج المخزن (product_id)
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: DiscountFlow, App: "quotations", LabelAr: "خصم عرض سعر فوگ الحد", AmountLabel: "دينار", OnClose: onDiscountClose})
}

type Service struct {
	DB       *sql.DB
	WF       *workflow.Service
	Auth     core.Authorizer   // ١.١ درجة الشخص (عروضه / الكل)
	Bookings *bookings.Service // ٤.٢ القبول يصير حجز
	Now      func() time.Time
}

func New(db *sql.DB, wf *workflow.Service, auth core.Authorizer, bk *bookings.Service) *Service {
	return &Service{DB: db, WF: wf, Auth: auth, Bookings: bk, Now: time.Now}
}

type uerr = httpx.UserError

var notFound = httpx.NotFound{Msg: "العرض مو موجود"}

func (s *Service) today() time.Time {
	if s.Now == nil {
		return clock.Day(time.Now())
	}
	return clock.Day(s.Now())
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if i := strings.Index(err.Error(), "quotations: "); i >= 0 {
		m := err.Error()[i+len("quotations: "):]
		for en, ar := range StatusAr {
			m = strings.ReplaceAll(m, " "+en, " «"+ar+"»")
		}
		return uerr{Msg: m}
	}
	return err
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

// ═══ ١.١ الدرجة ═══

type Level int

const (
	LevelCreate Level = iota // يسوي ويشوف اللي سواه
	LevelOwn                 // يدير عروضه
	LevelAll                 // كل العروض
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
	return LevelCreate
}

type head struct {
	id, code, status, owner, customer string
	version                           int
}

// lock يقفل العرض ويتأكد إن الشخص يشوفه (١.٢: مو إلك = «مو موجود»).
func (s *Service) lock(ctx context.Context, tx *sql.Tx, by core.Actor, lv Level, id string) (head, error) {
	var h head
	err := tx.QueryRowContext(ctx, `SELECT id, code, status, owner_id, customer_id, current_version FROM quotations WHERE id::text = $1 FOR UPDATE`, id).
		Scan(&h.id, &h.code, &h.status, &h.owner, &h.customer, &h.version)
	if errors.Is(err, sql.ErrNoRows) {
		return h, notFound
	}
	if err == nil && lv != LevelAll && h.owner != by.ID {
		// ١.٢ مو إلك = «مو موجود» + سطر بالسجل (برّا المعاملة — هي راح تنلغي ويا الخطأ) — مراجعة 12-04
		if aerr := audit.Record(ctx, s.DB, audit.FromActor(by, audit.Entry{Action: ActCreate, TargetType: "quotation", TargetID: h.id, Reason: "حاول يعدّل عرض مو إله", Outcome: "denied"})); aerr != nil {
			return h, aerr
		}
		return h, notFound
	}
	return h, err
}

func event(ctx context.Context, tx *sql.Tx, q, kind, from, to string, version int, reason, by string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO quotation_events (quotation_id, kind, from_status, to_status, version, reason, by_id) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		q, kind, nz(from), nz(to), version, nz(reason), nz(by))
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: "quotation", TargetID: id, Changes: ch, Reason: reason}))
}

type config struct {
	validity int
	limit    float64
	tax      float64
	company  string
}

func loadConfig(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (config, error) {
	var c config
	err := x.QueryRowContext(ctx, `SELECT validity_days, discount_limit_pct, tax_pct, company_name FROM quotations_config`).Scan(&c.validity, &c.limit, &c.tax, &c.company)
	return c, err
}

// ═══ ٢ البنود ═══

type LineIn struct {
	Kind        string  `json:"kind"` // service · product · manual
	ServiceID   string  `json:"serviceId"`
	Item        string  `json:"item"`
	Qty         float64 `json:"qty"`
	Description string  `json:"description"`
	UnitLabel   string  `json:"unitLabel"`
	UnitPrice   int64   `json:"unitPrice"` // product/manual بس
	ProductID   string  `json:"productId"` // product: من الكتالوج (اختياري) — الوصف والوحدة منه إذا فاضية، والسعر حر
}

type DraftIn struct {
	Lines    []LineIn `json:"lines"`
	Discount Discount `json:"discount"`
	Terms    *string  `json:"terms"` // فاضي = يبقى مثل ما هو (بالجديد: القالب الافتراضي)
	Notes    string   `json:"notes"`
}

// writeLines يكتب بنود المسودة من جديد: الخدمات بسعر الحاسبة بيوم day (٢.١)، والباقي مثل ما انكتب (٢.٢).
func writeLines(ctx context.Context, tx *sql.Tx, version string, in []LineIn, day time.Time) ([]int64, error) {
	if len(in) < 1 || len(in) > 200 {
		return nil, uerr{Msg: "العرض لازم بيه بند وحد لحد 200"}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM quotation_lines WHERE version_id = $1`, version); err != nil {
		return nil, err
	}
	totals := make([]int64, 0, len(in))
	for i, l := range in {
		n := fmt.Sprint(i + 1)
		if l.Qty <= 0 || math.IsNaN(l.Qty) || math.IsInf(l.Qty, 0) {
			return nil, uerr{Msg: "البند " + n + ": الكمية أكبر من صفر"}
		}
		// مراجعة 12-04 (ثانية): الكمية بدقة العمود (مرتبتين) قبل الحساب — چان المجموع ينحسب على 0.125 والمخزون 0.13
		if l.Qty = math.Round(l.Qty*100) / 100; l.Qty < 0.01 {
			return nil, uerr{Msg: "البند " + n + ": أقل كمية 0.01"}
		}
		var desc, unit string
		var unitPrice, total int64
		var sid, item, price, prod any
		switch l.Kind {
		case "service":
			q, err := services.QuoteAt(ctx, tx, l.ServiceID, []services.Line{{Item: l.Item, Qty: l.Qty}}, day)
			if err != nil {
				return nil, err
			}
			var svcName string
			if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM services WHERE id::text = $1`, l.ServiceID).Scan(&svcName); err != nil {
				return nil, err
			}
			desc, unit = svcName+" — "+q.Lines[0].Name, strings.TrimSpace(l.UnitLabel)
			total = q.Lines[0].Total
			unitPrice = int64(math.Round(float64(total) / l.Qty))
			sid, item, price = l.ServiceID, l.Item, q.Lines[0].PriceID
		case "product", "manual":
			desc, unit = strings.Join(strings.Fields(l.Description), " "), strings.TrimSpace(l.UnitLabel)
			if l.Kind == "product" && l.ProductID != "" {
				var name, label string
				var model sql.NullString
				var active bool
				if err := tx.QueryRowContext(ctx, `SELECT name_ar, model, unit_label, active FROM stock_products WHERE id::text = $1`, l.ProductID).Scan(&name, &model, &label, &active); err != nil || !active {
					return nil, uerr{Msg: "البند " + n + ": المنتج مو بالكتالوج أو موقوف"}
				}
				if desc == "" {
					desc = name
					if model.Valid && model.String != "" {
						desc += " (" + model.String + ")"
					}
				}
				if unit == "" {
					unit = label
				}
				prod = l.ProductID
			}
			if d := utf8.RuneCountInString(desc); d < 1 || d > 300 {
				return nil, uerr{Msg: "البند " + n + ": اكتب الوصف (لحد 300 حرف)"}
			}
			if l.UnitPrice < 0 || l.UnitPrice > MaxAmount || float64(l.UnitPrice)*l.Qty > MaxAmount { // مراجعة 12-04 (ثانية): رقم خيالي چان يقلب المجموع
				return nil, uerr{Msg: "البند " + n + ": السعر بين صفر و999 مليار (والبند كله هم)"}
			}
			unitPrice = l.UnitPrice
			total = int64(math.Round(float64(l.UnitPrice) * l.Qty))
		default:
			return nil, uerr{Msg: "البند " + n + ": النوع خدمة أو منتج أو يدوي"}
		}
		if utf8.RuneCountInString(unit) > 30 {
			return nil, uerr{Msg: "البند " + n + ": اسم الوحدة طويل"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO quotation_lines (version_id, sort, kind, service_id, item_code, price_id, description, unit_label, qty, unit_price, total, product_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`, version, i, l.Kind, sid, item, price, desc, nz(unit), l.Qty, unitPrice, total, prod); err != nil {
			return nil, err
		}
		totals = append(totals, total)
	}
	return totals, nil
}

// saveDraft يكتب البنود والخصم والضريبة (من الإعدادات) والشروط على نسخة مسودة.
func saveDraft(ctx context.Context, tx *sql.Tx, version string, in DraftIn, day time.Time, cfg config) (Sums, error) {
	totals, err := writeLines(ctx, tx, version, in.Lines, day)
	if err != nil {
		return Sums{}, err
	}
	sums, err := Totals(totals, in.Discount, cfg.tax)
	if err != nil {
		return sums, uerr{Msg: err.Error()}
	}
	notes := strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(notes) > 2000 {
		return sums, uerr{Msg: "الملاحظات طويلة"}
	}
	q := `UPDATE quotation_versions SET discount_kind = $2, discount_value = $3, subtotal = $4, discount = $5, tax_pct = $6, tax = $7, total = $8, notes = $9`
	args := []any{version, nz(in.Discount.Kind), in.Discount.Value, sums.Subtotal, sums.Discount, sums.TaxPct, sums.Tax, sums.Total, nz(notes)}
	if in.Terms != nil {
		t := strings.TrimSpace(*in.Terms)
		if utf8.RuneCountInString(t) > 10000 {
			return sums, uerr{Msg: "الشروط طويلة"}
		}
		q += `, terms = $10`
		args = append(args, nz(t))
	}
	_, err = tx.ExecContext(ctx, q+` WHERE id = $1`, args...)
	return sums, err
}

// ═══ الإنشاء والمسودة ═══

type CreateIn struct {
	CustomerID string `json:"customerId"`
	DraftIn
}

func nextCode(ctx context.Context, tx *sql.Tx, day time.Time) (string, error) {
	var n int
	err := tx.QueryRowContext(ctx, `INSERT INTO quotation_counters (year, last) VALUES ($1, 1)
		ON CONFLICT (year) DO UPDATE SET last = quotation_counters.last + 1 RETURNING last`, day.Year()).Scan(&n)
	return fmt.Sprintf("QT-%d-%04d", day.Year(), n), err
}

func (s *Service) Create(ctx context.Context, by core.Actor, in CreateIn) (string, string, error) {
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := customers.Check(ctx, tx, in.CustomerID); err != nil {
			return err
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		day := s.today()
		if code, err = nextCode(ctx, tx, day); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO quotations (code, customer_id, owner_id) VALUES ($1, $2, $3) RETURNING id`, code, in.CustomerID, by.ID).Scan(&id); err != nil {
			return err
		}
		var vid string
		// ٥.١ الشروط: القالب الافتراضي إذا ما انكتبت
		if err := tx.QueryRowContext(ctx, `INSERT INTO quotation_versions (quotation_id, number, terms, created_by)
			VALUES ($1, 1, (SELECT body FROM quotation_terms WHERE is_default AND active), $2) RETURNING id`, id, by.ID).Scan(&vid); err != nil {
			return err
		}
		if _, err := saveDraft(ctx, tx, vid, in.DraftIn, day, cfg); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "created", "", "draft", 1, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCreate, id, map[string]any{"code": code, "customer": in.CustomerID}, "")
	})
	return id, code, err
}

// draftOf النسخة المفتوحة (مسودة أو بانتظار الموافقة).
func draftOf(ctx context.Context, tx *sql.Tx, q string) (string, string, int, error) {
	var id, state string
	var n int
	err := tx.QueryRowContext(ctx, `SELECT id, state, number FROM quotation_versions WHERE quotation_id = $1 AND state <> 'issued'`, q).Scan(&id, &state, &n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, uerr{Msg: "ماكو نسخة مفتوحة — سوّي نسخة جديدة"}
	}
	return id, state, n, err
}

// UpdateDraft المسودة تتعدل بحرية (٣.٢).
func (s *Service) UpdateDraft(ctx context.Context, by core.Actor, id string, in DraftIn) error {
	lv := s.Level(ctx, by)
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.lock(ctx, tx, by, lv, id)
		if err != nil {
			return err
		}
		if h.status != "draft" {
			return uerr{Msg: "العرض " + StatusAr[h.status] + " — التعديل للمسودة بس (المُصدَر: نسخة جديدة)"}
		}
		vid, _, n, err := draftOf(ctx, tx, h.id)
		if err != nil {
			return err
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		sums, err := saveDraft(ctx, tx, vid, in, s.today(), cfg)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE quotations SET updated_at = now() WHERE id = $1`, h.id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCreate, h.id, map[string]any{"version": n, "total": sums.Total}, "")
	})
}

// Issue (٣.٢) يثبّت النسخة: أسعار الخدمات بيوم الإصدار، والصلاحية من الإعدادات. الخصم فوگ الحد ← موافقة (٢.٣).
func (s *Service) Issue(ctx context.Context, by core.Actor, id string) (string, error) {
	lv := s.Level(ctx, by)
	result := "issued"
	err := s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.lock(ctx, tx, by, lv, id)
		if err != nil {
			return err
		}
		if h.status != "draft" {
			return uerr{Msg: "العرض " + StatusAr[h.status] + " — الإصدار للمسودة"}
		}
		vid, _, n, err := draftOf(ctx, tx, h.id)
		if err != nil {
			return err
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		// نعيد التسعير بيوم الإصدار من البنود نفسها
		in, err := draftInput(ctx, tx, vid)
		if err != nil {
			return err
		}
		day := s.today()
		sums, err := saveDraft(ctx, tx, vid, in, day, cfg)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE quotation_versions SET priced_on = $2 WHERE id = $1`, vid, day); err != nil {
			return err
		}
		if NeedsApproval(sums, cfg.limit) && !by.IsOwner { // مراجعة 12-04: المالك يقرّ خصمه بنفسه (چان العرض يعلگ «ينتظر» للأبد)
			result = "pending"
			unit, err := s.unitOf(ctx, tx, by.ID)
			if err != nil {
				return err
			}
			amount := sums.Discount
			wf, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: DiscountFlow, SubjectType: "quotation_version", SubjectID: vid, UnitID: unit, Amount: &amount,
				Title: fmt.Sprintf("خصم %s٪ (%d دينار) على %s v%d — الحد %s٪", trim(sums.DiscountPct), sums.Discount, h.code, n, trim(cfg.limit)), Link: "/admin/quotations?open=" + h.id})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE quotation_versions SET state = 'pending', workflow_id = $2 WHERE id = $1`, vid, wf); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = 'pending', updated_at = now() WHERE id = $1`, h.id); err != nil {
				return err
			}
			if err := event(ctx, tx, h.id, "status", "draft", "pending", n, "", by.ID); err != nil {
				return err
			}
			return record(ctx, tx, by, ActCreate, h.id, map[string]any{"status": "pending", "discountPct": sums.DiscountPct}, "")
		}
		if err := issueTx(ctx, tx, h.id, vid, "draft", n, by.ID, s.today(), cfg); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCreate, h.id, map[string]any{"status": "issued", "version": n, "total": sums.Total}, "")
	})
	return result, err
}

func trim(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}

func issueTx(ctx context.Context, tx *sql.Tx, q, vid, from string, n int, by string, day time.Time, cfg config) error {
	if _, err := tx.ExecContext(ctx, `UPDATE quotation_versions SET state = 'issued', issued_at = now(), issued_by = $2, valid_until = $3 WHERE id = $1`,
		vid, nz(by), day.AddDate(0, 0, cfg.validity)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = 'issued', updated_at = now() WHERE id = $1`, q); err != nil {
		return err
	}
	return event(ctx, tx, q, "status", from, "issued", n, "", by)
}

// draftInput يقرا بنود المسودة كمدخلات (لإعادة التسعير ونسخها).
func draftInput(ctx context.Context, tx *sql.Tx, vid string) (DraftIn, error) {
	var in DraftIn
	var dk sql.NullString
	var notes sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT discount_kind, discount_value, notes FROM quotation_versions WHERE id = $1`, vid).Scan(&dk, &in.Discount.Value, &notes); err != nil {
		return in, err
	}
	in.Discount.Kind, in.Notes = dk.String, notes.String
	rows, err := tx.QueryContext(ctx, `SELECT kind, COALESCE(service_id::text, ''), COALESCE(item_code, ''), qty, description, COALESCE(unit_label, ''), unit_price, COALESCE(product_id::text, '')
		FROM quotation_lines WHERE version_id = $1 ORDER BY sort`, vid)
	if err != nil {
		return in, err
	}
	defer rows.Close()
	for rows.Next() {
		var l LineIn
		if err := rows.Scan(&l.Kind, &l.ServiceID, &l.Item, &l.Qty, &l.Description, &l.UnitLabel, &l.UnitPrice, &l.ProductID); err != nil {
			return in, err
		}
		in.Lines = append(in.Lines, l)
	}
	return in, rows.Err()
}

// onDiscountClose نتيجة موافقة الخصم بنفس معاملة القرار: موافق = يُصدَر بأسعاره (اللي شافها الموافق)، مرفوض = يرجع مسودة.
func onDiscountClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	var q, state string
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT quotation_id, state, number FROM quotation_versions WHERE id::text = $1 FOR UPDATE`, r.SubjectID).Scan(&q, &state, &n); err != nil {
		return err
	}
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM quotations WHERE id = $1 FOR UPDATE`, q).Scan(&status); err != nil {
		return err
	}
	if state != "pending" || status != "pending" {
		return nil // انسحب قبل القرار
	}
	if o == workflow.Approved {
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		return issueTx(ctx, tx, q, r.SubjectID, "pending", n, "", clock.Day(time.Now()), cfg)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE quotation_versions SET state = 'draft', workflow_id = NULL WHERE id::text = $1`, r.SubjectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = 'draft', updated_at = now() WHERE id = $1`, q); err != nil {
		return err
	}
	return event(ctx, tx, q, "status", "pending", "draft", n, "الخصم ما انقبل", "")
}

// ═══ بعد الإصدار (درجة «عروضه» أو «الكل») ═══

func (s *Service) manage(ctx context.Context, by core.Actor) (Level, error) {
	lv := s.Level(ctx, by)
	if lv == LevelCreate {
		return lv, notFound // ١.١ «يسوي» بس: ما يدير بعد الإصدار
	}
	return lv, nil
}

// Revise (٣.٢–٣.٣) نسخة جديدة من آخر مُصدَرة (تعديل أو تجديد المنتهي) — القديمة تبقى بالسجل.
func (s *Service) Revise(ctx context.Context, by core.Actor, id string) (int, error) {
	lv, err := s.manage(ctx, by)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.lock(ctx, tx, by, lv, id)
		if err != nil {
			return err
		}
		if h.status != "issued" && h.status != "expired" {
			return uerr{Msg: "النسخة الجديدة للمُصدَر أو المنتهي"}
		}
		var last string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM quotation_versions WHERE quotation_id = $1 AND state = 'issued' ORDER BY number DESC LIMIT 1`, h.id).Scan(&last); err != nil {
			return err
		}
		in, err := draftInput(ctx, tx, last)
		if err != nil {
			return err
		}
		// مراجعة 12-04 (٣.٢–٣.٣): بند خدمة انوقف أو ماله سعر اليوم ما يمنع النسخة الجديدة — يطلع منها وينكتب بالقصة (يضيف بديله بالتعديل)
		var kept []LineIn
		var dropped []string
		for _, l := range in.Lines {
			if l.Kind == "service" {
				if _, qerr := services.QuoteAt(ctx, tx, l.ServiceID, []services.Line{{Item: l.Item, Qty: l.Qty}}, s.today()); qerr != nil {
					dropped = append(dropped, l.Description)
					continue
				}
			}
			kept = append(kept, l)
		}
		if len(kept) == 0 {
			return uerr{Msg: "كل بنود العرض ماإلها سعر اليوم — سوّ عرض جديد"}
		}
		in.Lines = kept
		n = h.version + 1
		var vid string
		if err := tx.QueryRowContext(ctx, `INSERT INTO quotation_versions (quotation_id, number, terms, created_by) SELECT $1, $2, terms, $3 FROM quotation_versions WHERE id = $4 RETURNING id`,
			h.id, n, by.ID, last).Scan(&vid); err != nil {
			return err
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := saveDraft(ctx, tx, vid, in, s.today(), cfg); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = 'draft', current_version = $2, updated_at = now() WHERE id = $1`, h.id, n); err != nil {
			return err
		}
		note := ""
		if len(dropped) > 0 {
			note = "طلعت بنود ماإلها سعر اليوم: " + strings.Join(dropped, "، ")
		}
		if err := event(ctx, tx, h.id, "status", h.status, "draft", n, note, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"version": n, "dropped": dropped}, note)
	})
	return n, err
}

// decide يقبل أو يرفض أو يسحب.
func (s *Service) decide(ctx context.Context, by core.Actor, id, to, reason string, from ...string) error {
	lv, err := s.manage(ctx, by)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.lock(ctx, tx, by, lv, id)
		if err != nil {
			return err
		}
		ok := false
		for _, f := range from {
			ok = ok || h.status == f
		}
		if !ok {
			return uerr{Msg: "العرض " + StatusAr[h.status] + " — ما يصير «" + StatusAr[to] + "»"}
		}
		if to == "accepted" {
			var valid time.Time
			if err := tx.QueryRowContext(ctx, `SELECT valid_until FROM quotation_versions WHERE quotation_id = $1 AND state = 'issued' ORDER BY number DESC LIMIT 1`, h.id).Scan(&valid); err != nil {
				return err
			}
			if valid.Before(s.today()) {
				return uerr{Msg: "صلاحية العرض خلصت — جدده بنسخة جديدة بأسعار اليوم"}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = $2, reason = $3, decided_by = $4, decided_at = now(), updated_at = now() WHERE id = $1`, h.id, to, nz(reason), by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, h.id, "status", h.status, to, h.version, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"status": to}, reason)
	})
}

func (s *Service) Accept(ctx context.Context, by core.Actor, id string) error {
	return s.decide(ctx, by, id, "accepted", "", "issued")
}

func (s *Service) Reject(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.decide(ctx, by, id, "rejected", reason, "issued")
}

// Withdraw (٣.٤) ماكو حذف — سحب بسبب. بانتظار الموافقة ما ينسحب (يستنى القرار).
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.decide(ctx, by, id, "withdrawn", reason, "draft", "issued")
}

type BookingIn struct {
	KindID      string `json:"kindId"`
	Urgent      bool   `json:"urgent"`
	Notes       string `json:"notes"`
	DeviceCount *int   `json:"deviceCount"`
	VehicleType string `json:"vehicleType"`
}

// ToBooking (٤.٢) العرض المقبول يصير حجز «جديد» بنفس بنود الخدمات وأسعار يوم الإصدار. مرة وحدة.
func (s *Service) ToBooking(ctx context.Context, by core.Actor, id string, in BookingIn) (bookings.Created, error) {
	lv, err := s.manage(ctx, by)
	if err != nil {
		return bookings.Created{}, err
	}
	var h head
	var priced time.Time
	var bin bookings.In
	var gap string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if h, err = s.lock(ctx, tx, by, lv, id); err != nil {
			return err
		}
		var booked sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT booking_id FROM quotations WHERE id = $1`, h.id).Scan(&booked); err != nil {
			return err
		}
		if h.status != "accepted" || booked.Valid {
			return uerr{Msg: "التحويل للعرض المقبول، ومرة وحدة"}
		}
		// مراجعة 12-04 (٤.١–٤.٢): العرض اللي صار عقد مشروع ما يصير حجز هم (الإيراد ينحسب مرتين)
		var hasProjects bool
		if err := tx.QueryRowContext(ctx, `SELECT to_regclass('projects') IS NOT NULL`).Scan(&hasProjects); err != nil {
			return err
		}
		if hasProjects {
			var inProject bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE quotation_id = $1)`, h.id).Scan(&inProject); err != nil {
				return err
			}
			if inProject {
				return uerr{Msg: "العرض مربوط بمشروع (عقده) — ما يصير حجز هم"}
			}
		}
		var vid string
		if err := tx.QueryRowContext(ctx, `SELECT id, priced_on FROM quotation_versions WHERE quotation_id = $1 AND state = 'issued' ORDER BY number DESC LIMIT 1`, h.id).Scan(&vid, &priced); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT service_id, item_code, qty, price_id, total, description FROM quotation_lines WHERE version_id = $1 AND kind = 'service' ORDER BY sort`, vid)
		if err != nil {
			return err
		}
		idx := map[string]int{}
		for rows.Next() {
			var sid, item, priceID, desc string
			var qty float64
			var total int64
			if err := rows.Scan(&sid, &item, &qty, &priceID, &total, &desc); err != nil {
				rows.Close()
				return err
			}
			if _, ok := idx[sid]; !ok {
				idx[sid] = len(bin.Services)
				bin.Services = append(bin.Services, bookings.ServiceLines{ServiceID: sid})
			}
			sl := &bin.Services[idx[sid]]
			sl.Lines = append(sl.Lines, services.Line{Item: item, Qty: qty})
			sl.Fixed = append(sl.Fixed, services.QuoteLine{Item: item, Name: desc, Qty: qty, Total: total, PriceID: priceID}) // ٢.١ نفس رقم السعر والمبلغ
		}
		rows.Close()
		if len(bin.Services) == 0 {
			return uerr{Msg: "العرض بلا بنود خدمات — ما يصير حجز"}
		}
		// الفرق بين المتفق والمنقول (خصم، ضريبة، بنود حرة) ما يضيع: ينكتب بملاحظات الحجز حتى المحاسب يطابق على المتفق
		gap, err = quoteGap(ctx, tx, vid, h.code)
		return err
	})
	if err != nil {
		return bookings.Created{}, err
	}
	notes := strings.TrimSpace(in.Notes)
	if gap != "" {
		notes = strings.TrimSpace(gap + "\n" + notes)
		if r := []rune(notes); len(r) > 2000 {
			notes = string(r[:2000])
		}
	}
	bin.CustomerID, bin.KindID, bin.Urgent, bin.Notes, bin.DeviceCount, bin.VehicleType = h.customer, in.KindID, in.Urgent, notes, in.DeviceCount, in.VehicleType
	return s.Bookings.CreateFromQuote(ctx, by, bin, h.code, priced, func(tx *sql.Tx, booking string) error {
		res, err := tx.ExecContext(ctx, `UPDATE quotations SET booking_id = $2 WHERE id = $1 AND status = 'accepted' AND booking_id IS NULL`, h.id, booking)
		if err != nil {
			return dbErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "العرض انحوّل قبل"}
		}
		if err := event(ctx, tx, h.id, "booking", "", "", h.version, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"booking": booking}, "")
	})
}

// quoteGap نص «المتفق غير المنقول» للنسخة vid — فاضي إذا الحجز يساوي العرض بالضبط.
func quoteGap(ctx context.Context, tx *sql.Tx, vid, code string) (string, error) {
	var discount, tax, total, services int64
	if err := tx.QueryRowContext(ctx, `SELECT v.discount, v.tax, v.total, COALESCE((SELECT sum(l.total) FROM quotation_lines l WHERE l.version_id = v.id AND l.kind = 'service'), 0)
		FROM quotation_versions v WHERE v.id = $1`, vid).Scan(&discount, &tax, &total, &services); err != nil {
		return "", err
	}
	rows, err := tx.QueryContext(ctx, `SELECT description, total FROM quotation_lines WHERE version_id = $1 AND kind <> 'service' ORDER BY sort`, vid)
	if err != nil {
		return "", err
	}
	var extra []string
	for rows.Next() {
		var d string
		var t int64
		if err := rows.Scan(&d, &t); err != nil {
			rows.Close()
			return "", err
		}
		extra = append(extra, d+" ("+groupDigits(t)+")")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if total == services && len(extra) == 0 {
		return "", nil
	}
	parts := []string{"⚠️ من عرض " + code + ": المتفق بالعرض " + groupDigits(total) + " وبنود الخدمات بالحجز " + groupDigits(services)}
	if discount > 0 {
		parts = append(parts, "خصم "+groupDigits(discount))
	}
	if tax > 0 {
		parts = append(parts, "ضريبة "+groupDigits(tax))
	}
	if len(extra) > 0 {
		parts = append(parts, "بنود ما انتقلت للحجز: "+strings.Join(extra, "، "))
	}
	return strings.Join(parts, " · ") + " — المحاسب يطابق على المتفق.", nil
}

func groupDigits(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// ═══ ٣.٣ الشغل الدوري: تنبيه قبل يومين، وبعد الصلاحية «منتهي» ═══

func (s *Service) Sweep(ctx context.Context) (warned, expired int, err error) {
	day := s.today()
	err = s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT q.id, q.code, q.owner_id, v.number, v.valid_until FROM quotations q
			JOIN quotation_versions v ON v.quotation_id = q.id AND v.number = (SELECT max(number) FROM quotation_versions WHERE quotation_id = q.id AND state = 'issued')
			WHERE q.status = 'issued' AND v.valid_until <= $1::date + 2 FOR UPDATE OF q`, day)
		if err != nil {
			return err
		}
		type due struct {
			id, code, owner string
			n               int
			until           time.Time
		}
		var list []due
		for rows.Next() {
			var d due
			if err := rows.Scan(&d.id, &d.code, &d.owner, &d.n, &d.until); err != nil {
				rows.Close()
				return err
			}
			list = append(list, d)
		}
		rows.Close()
		for _, d := range list {
			if d.until.Before(day) {
				if _, err := tx.ExecContext(ctx, `UPDATE quotations SET status = 'expired', updated_at = now() WHERE id = $1`, d.id); err != nil {
					return err
				}
				if err := event(ctx, tx, d.id, "status", "issued", "expired", d.n, "خلصت الصلاحية", ""); err != nil {
					return err
				}
				expired++
				continue
			}
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: d.owner, Category: "quotations",
				Title: "صلاحية العرض " + d.code + " تخلص " + clock.Format(d.until) + " — تابع الزبون أو جدده", Link: "/admin/quotations?open=" + d.id,
				EventKey: fmt.Sprintf("qt-exp:%s:%d", d.id, d.n)}); err != nil {
				return err
			}
			warned++
		}
		return nil
	})
	return
}

func (s *Service) unitOf(ctx context.Context, tx *sql.Tx, account string) (string, error) {
	var u string
	err := tx.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, s.today(), account).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — موافقة الخصم تمشي بمسار وحدتك"}
	}
	return u, err
}
