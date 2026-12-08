// Package purchasing — المشتريات (قواعد المخزن ٣ — معتمدة 12-03): الموردين، طلب المواد، التسعير والموافقة قبل الشراء، و«تم».
package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/bookings" // طلب للزبون مربوط بحجز
	"alamani/internal/apps/notifications"
	_ "alamani/internal/apps/projects" // المشاريع ٥.٢: طلب مواد للمشروع
	"alamani/internal/apps/stock"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: RequestFlow, App: "purchasing", LabelAr: "طلب مواد (شراء)", AmountLabel: "دينار", OnClose: onRequestClose})
	workflow.RegisterFlow(workflow.Flow{Code: SupplierFlow, App: "purchasing", LabelAr: "مورد جديد", OnClose: onSupplierClose})
}

type Service struct {
	DB  *sql.DB
	WF  *workflow.Service
	Now func() time.Time
}

func New(db *sql.DB, wf *workflow.Service) *Service { return &Service{DB: db, WF: wf, Now: time.Now} }

type uerr = httpx.UserError

var phoneRe = regexp.MustCompile(`^[0-9+ ]{6,20}$`)

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func clean(v string) string { return strings.Join(strings.Fields(v), " ") }

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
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

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	for _, p := range []string{"purchasing: ", "stock: "} {
		if i := strings.Index(err.Error(), p); i >= 0 {
			return uerr{Msg: err.Error()[i+len(p):]}
		}
	}
	if strings.Contains(err.Error(), "suppliers_name_once") {
		return uerr{Msg: "المورد مسجل من قبل بنفس الاسم"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func event(ctx context.Context, tx *sql.Tx, req, kind, from, to, note, by string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO material_events (request_id, kind, from_st, to_st, note, by_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		req, kind, nz(from), nz(to), nz(note), nz(by))
	return err
}

// unitOf وحدة الشخص (أعلى كرسي إله اليوم) — منها يبدي مسار الموافقة.
func (s *Service) unitOf(ctx context.Context, tx *sql.Tx, account string) (string, error) {
	var u string
	err := tx.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, s.today(), account).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — الموافقة تمشي من وحدتك"}
	}
	return u, err
}

// ═══ الإعدادات ═══

type Config struct {
	TwoQuoteLimit    int64 `json:"twoQuoteLimit"`
	ApproveLimit     int64 `json:"approveLimit"`
	PctOverStandard  int   `json:"pctOverStandard"`
	PctSupplierRaise int   `json:"pctSupplierRaise"`
	PctBias          int   `json:"pctBias"`
}

func loadConfig(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (Config, error) {
	var c Config
	err := x.QueryRowContext(ctx, `SELECT two_quote_limit, approve_limit, pct_over_standard, pct_supplier_raise, pct_bias FROM purchasing_config WHERE id = 1`).
		Scan(&c.TwoQuoteLimit, &c.ApproveLimit, &c.PctOverStandard, &c.PctSupplierRaise, &c.PctBias)
	return c, err
}

func (s *Service) Config(ctx context.Context) (Config, error) { return loadConfig(ctx, s.DB) }

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	if c.TwoQuoteLimit < 0 || c.ApproveLimit < 0 {
		return uerr{Msg: "الحدود ما تكون بالسالب"}
	}
	for _, p := range []int{c.PctOverStandard, c.PctSupplierRaise, c.PctBias} {
		if p < 1 || p > 100 {
			return uerr{Msg: "النسب من 1 لـ100"}
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE purchasing_config SET two_quote_limit = $1, approve_limit = $2, pct_over_standard = $3, pct_supplier_raise = $4, pct_bias = $5,
			updated_by = $6, updated_at = now() WHERE id = 1`, c.TwoQuoteLimit, c.ApproveLimit, c.PctOverStandard, c.PctSupplierRaise, c.PctBias, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSettings, "purchasing_config", "1", c, "")
	})
}

// ═══ ٣.٣ / ٣.١٢ / ٣.١٣ الموردين ═══

type Supplier struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	NameAr       string     `json:"nameAr"`
	Phone        *string    `json:"phone"`
	Contact      *string    `json:"contact"`
	Address      *string    `json:"address"`
	Notes        *string    `json:"notes"`
	Status       string     `json:"status"`
	Reason       *string    `json:"reason"`
	Rating       *float64   `json:"rating"`       // معدل الخمس درجات
	Ratings      int        `json:"ratings"`      // عدد التقييمات
	LastPurchase *time.Time `json:"lastPurchase"` // آخر «تم» منه
	LastContact  *time.Time `json:"lastContact"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (s *Service) Suppliers(ctx context.Context, kinds []string, activeOnly bool) ([]Supplier, error) {
	q := `SELECT s.id, s.kind, s.name_ar, s.phone, s.contact, s.address, s.notes, s.status, s.reason,
		(SELECT round(avg((r.price + r.quality + r.speed + r.commitment + r.dealing) / 5.0), 2) FROM supplier_ratings r WHERE r.supplier_id = s.id),
		(SELECT count(*) FROM supplier_ratings r WHERE r.supplier_id = s.id),
		(SELECT max(done_at) FROM material_lines l WHERE l.provided_supplier = s.id),
		(SELECT max(at) FROM supplier_contacts c WHERE c.supplier_id = s.id), s.created_at
		FROM suppliers s WHERE s.kind = ANY($1)`
	if activeOnly {
		q += ` AND s.status = 'active'`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY s.status = 'active' DESC, s.name_ar`, pqArray(kinds))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Supplier{}
	for rows.Next() {
		var x Supplier
		if err := rows.Scan(&x.ID, &x.Kind, &x.NameAr, &x.Phone, &x.Contact, &x.Address, &x.Notes, &x.Status, &x.Reason, &x.Rating, &x.Ratings, &x.LastPurchase, &x.LastContact, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type SupplierIn struct {
	Kind    string `json:"kind"` // للجديد بس
	NameAr  string `json:"nameAr"`
	Phone   string `json:"phone"`
	Contact string `json:"contact"`
	Address string `json:"address"`
	Notes   string `json:"notes"`
}

// SaveSupplier (٣.١٢) الجديد «بانتظار الموافقة» ويفتح مسار المورد الجديد. التعديل للبيانات بس (النوع ثابت).
func (s *Service) SaveSupplier(ctx context.Context, by core.Actor, kind, id string, in SupplierIn) (string, error) {
	in.NameAr, in.Contact, in.Address, in.Notes = clean(in.NameAr), clean(in.Contact), strings.TrimSpace(in.Address), strings.TrimSpace(in.Notes)
	in.Phone = strings.TrimSpace(in.Phone)
	switch {
	case utf8.RuneCountInString(in.NameAr) < 2 || utf8.RuneCountInString(in.NameAr) > 120:
		return "", uerr{Msg: "اسم المورد من 2 لـ120 حرف"}
	case in.Phone != "" && !phoneRe.MatchString(in.Phone):
		return "", uerr{Msg: "الهاتف أرقام بس"}
	case utf8.RuneCountInString(in.Contact) > 120 || utf8.RuneCountInString(in.Address) > 300 || utf8.RuneCountInString(in.Notes) > 2000:
		return "", uerr{Msg: "حقل طويل"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if id != "" {
			res, err := tx.ExecContext(ctx, `UPDATE suppliers SET name_ar = $3, phone = $4, contact = $5, address = $6, notes = $7 WHERE id::text = $1 AND kind = $2`,
				id, kind, in.NameAr, nz(in.Phone), nz(in.Contact), nz(in.Address), nz(in.Notes))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "المورد مو موجود"}
			}
			return record(ctx, tx, by, kindAction(kind), "supplier", id, in, "")
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO suppliers (kind, name_ar, phone, contact, address, notes, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			kind, in.NameAr, nz(in.Phone), nz(in.Contact), nz(in.Address), nz(in.Notes), by.ID).Scan(&id); err != nil {
			return err
		}
		if err := record(ctx, tx, by, kindAction(kind), "supplier", id, in, ""); err != nil {
			return err
		}
		unit := ""
		if !by.IsOwner {
			var err error
			if unit, err = s.unitOf(ctx, tx, by.ID); err != nil {
				return err
			}
		} else if err := tx.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.parent_id IS NULL LIMIT 1`).Scan(&unit); err != nil {
			return uerr{Msg: "ماكو هيكل فعال"}
		}
		_, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: SupplierFlow, SubjectType: "supplier", SubjectID: id, UnitID: unit,
			Title: "مورد جديد (" + KindAr[kind] + "): " + in.NameAr, Link: supplierPage(kind)})
		return err
	})
	return id, err
}

func onSupplierClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	to, reason := "active", any(nil)
	if o != workflow.Approved {
		to, reason = "rejected", "ما انوافق عليه"
		if o == workflow.Withdrawn {
			reason = "انسحب طلب الموافقة"
		}
	}
	var by, name, kind string
	if err := tx.QueryRowContext(ctx, `UPDATE suppliers SET status = $2, reason = $3, decided_at = now() WHERE id::text = $1 AND status = 'pending' RETURNING created_by, name_ar, kind`,
		r.SubjectID, to, reason).Scan(&by, &name, &kind); err != nil {
		return err
	}
	title := "المورد «" + name + "» انوافق عليه — تگدر تشتري منه"
	if to == "rejected" {
		title = "المورد «" + name + "» ما انوافق عليه"
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: by, Category: "purchasing", Title: title, Link: supplierPage(kind)})
}

// SetSupplierActive يوقف المورد بسبب أو يرجّعه (الموقوف ما ينشرى منه). المعلّق والمرفوض ما يتحركون من هنا.
func (s *Service) SetSupplierActive(ctx context.Context, by core.Actor, kind, id string, active bool, reason string) error {
	from, to := "active", "stopped"
	if active {
		from, to, reason = "stopped", "active", ""
	} else {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE suppliers SET status = $4, reason = $5 WHERE id::text = $1 AND kind = $2 AND status = $3`, id, kind, from, to, nz(reason))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المورد مو موجود أو حالته ما تسمح"}
		}
		return record(ctx, tx, by, kindAction(kind), "supplier", id, map[string]any{"status": to}, reason)
	})
}

type Contact struct {
	Note string    `json:"note"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

func (s *Service) Contacts(ctx context.Context, kind, id string) ([]Contact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.note, a.display_name, c.at FROM supplier_contacts c JOIN suppliers s ON s.id = c.supplier_id JOIN accounts a ON a.id = c.by_id
		WHERE s.id::text = $1 AND s.kind = $2 ORDER BY c.at DESC LIMIT 100`, id, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.Note, &c.By, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) AddContact(ctx context.Context, by core.Actor, kind, id, note string) error {
	note = strings.TrimSpace(note)
	if l := utf8.RuneCountInString(note); l < 2 || l > 1000 {
		return uerr{Msg: "اكتب شنو صار بالتواصل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO supplier_contacts (supplier_id, note, by_id) SELECT id, $3, $4 FROM suppliers WHERE id::text = $1 AND kind = $2`, id, kind, note, by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "المورد مو موجود"}
		}
		return nil
	})
}

// ═══ ٣.١ / ٣.٩ طلب المواد ═══

type LineIn struct {
	ProductID   string  `json:"productId"` // فاضي = نص حر
	Description string  `json:"description"`
	UnitLabel   string  `json:"unitLabel"`
	Qty         float64 `json:"qty"`
}

type RequestIn struct {
	Kind        string   `json:"kind"`        // customer · internal
	BookingCode string   `json:"bookingCode"` // للزبون
	ProjectCode string   `json:"projectCode"` // للمشروع (المشاريع ٥.٢)
	Note        string   `json:"note"`
	Lines       []LineIn `json:"lines"`
}

func nextCode(ctx context.Context, tx *sql.Tx, day time.Time) (string, error) {
	// قبول النظام (assets): العدّاد ما يرجع لرقم مستعمل — لو تأخر عن الموجود (استيراد أو ترميم) يلحگ أكبر رقم
	// بنفس السنة، فما يطلع «رقم مكرر» لكل طلب للأبد.
	var n int
	err := tx.QueryRowContext(ctx, `WITH used AS (
			SELECT COALESCE(max(substring(code from '^MR-\d{4}-(\d+)$')::int), 0) AS top
			FROM material_requests WHERE code LIKE 'MR-' || ($1::int)::text || '-%')
		INSERT INTO material_counters (year, last) SELECT $1::int, top + 1 FROM used
		ON CONFLICT (year) DO UPDATE SET last = GREATEST(material_counters.last, EXCLUDED.last - 1) + 1 RETURNING last`, day.Year()).Scan(&n)
	return fmt.Sprintf("MR-%d-%04d", day.Year(), n), err
}

// create يكتب الطلب وبنوده (بمعاملة) — للطلب العادي ولـ«للشراء» من العُدد.
func (s *Service) create(ctx context.Context, tx *sql.Tx, requester string, in RequestIn, toolRequest string) (string, string, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 1000 {
		return "", "", uerr{Msg: "الملاحظة طويلة"}
	}
	if len(in.Lines) < 1 || len(in.Lines) > 100 {
		return "", "", uerr{Msg: "الطلب لازم بيه مادة وحدة لحد 100"}
	}
	var booking, project any
	switch in.Kind {
	case "internal":
	case "customer":
		var id, st string
		err := tx.QueryRowContext(ctx, `SELECT id, status FROM bookings WHERE code = $1`, strings.ToUpper(strings.TrimSpace(in.BookingCode))).Scan(&id, &st)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", uerr{Msg: "الحجز مو موجود"}
		}
		if err != nil {
			return "", "", err
		}
		if st == "cancelled" || st == "closed" {
			return "", "", uerr{Msg: "الحجز ملغي أو مسكّر"}
		}
		booking = id
	case "project":
		// المشاريع ٥.٢ (ترحيل 38)
		var id, st string
		if err := tx.QueryRowContext(ctx, `SELECT id, status FROM projects WHERE code = $1`, strings.ToUpper(strings.TrimSpace(in.ProjectCode))).Scan(&id, &st); err != nil {
			return "", "", uerr{Msg: "المشروع مو موجود"}
		}
		// مراجعة 12-04 (المشاريع ٢.٢): اللي ما يشوف المشروع = «مو موجود»
		var can bool
		if err := tx.QueryRowContext(ctx, `SELECT p.owner_id::text = $2
			OR EXISTS (SELECT 1 FROM project_viewers v WHERE v.project_id = p.id AND v.account_id::text = $2 AND v.active)
			OR EXISTS (SELECT 1 FROM project_visits x JOIN project_visit_crew c ON c.visit_id = x.id WHERE x.project_id = p.id AND c.account_id::text = $2)
			OR EXISTS (SELECT 1 FROM authz_live_grants($2::uuid, $3) g WHERE g.action IN ('projects.all','projects.crew'))
			FROM projects p WHERE p.id = $1`, id, requester, s.today()).Scan(&can); err != nil {
			return "", "", err
		}
		if !can {
			return "", "", uerr{Msg: "المشروع مو موجود"}
		}
		if st != "active" && st != "hold" {
			return "", "", uerr{Msg: "المشروع مكتمل أو مرفوض"}
		}
		project = id
	default:
		return "", "", uerr{Msg: "نوع الطلب: للزبون أو للمشروع أو احتياج"}
	}
	code, err := nextCode(ctx, tx, s.today())
	if err != nil {
		return "", "", err
	}
	src, tr := "manual", any(nil)
	if toolRequest != "" {
		src, tr = "tools", toolRequest
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO material_requests (code, kind, booking_id, project_id, requester_id, note, source, tool_request_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		code, in.Kind, booking, project, requester, nz(in.Note), src, tr).Scan(&id); err != nil {
		return "", "", err
	}
	for i, l := range in.Lines {
		n := fmt.Sprint(i + 1)
		if l.Qty <= 0 || math.IsNaN(l.Qty) || math.IsInf(l.Qty, 0) || l.Qty > 1e7 {
			return "", "", uerr{Msg: "المادة " + n + ": الكمية أكبر من صفر"}
		}
		desc, unit := clean(l.Description), strings.TrimSpace(l.UnitLabel)
		var prod any
		if l.ProductID != "" {
			var name, label string
			var active bool
			if err := tx.QueryRowContext(ctx, `SELECT name_ar, unit_label, active FROM stock_products WHERE id::text = $1`, l.ProductID).Scan(&name, &label, &active); err != nil || !active {
				return "", "", uerr{Msg: "المادة " + n + ": مو بالكتالوج أو موقوفة"}
			}
			if desc == "" {
				desc = name
			}
			if unit == "" {
				unit = label
			}
			prod = l.ProductID
		}
		if d := utf8.RuneCountInString(desc); d < 2 || d > 300 {
			return "", "", uerr{Msg: "المادة " + n + ": اكتب شنو المادة"}
		}
		if utf8.RuneCountInString(unit) > 30 {
			return "", "", uerr{Msg: "المادة " + n + ": اسم الوحدة طويل"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO material_lines (request_id, sort, product_id, description, unit_label, qty) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, i, prod, desc, nz(unit), l.Qty); err != nil {
			return "", "", err
		}
	}
	if err := event(ctx, tx, id, "status", "", "new", in.Note, requester); err != nil {
		return "", "", err
	}
	return id, code, s.notifyHandlers(ctx, tx, "طلب مواد جديد "+code, "/admin/purchasing?id="+id, "mr-new:"+id)
}

func (s *Service) notifyHandlers(ctx context.Context, tx *sql.Tx, title, link, key string) error {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), string(ActHandle))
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
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "purchasing", Title: title, Link: link, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, by core.Actor, in RequestIn) (string, string, error) {
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, code, err = s.create(ctx, tx, by.ID, in, ""); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "material_request", id, map[string]any{"code": code, "kind": in.Kind}, "")
	})
	return id, code, err
}

// FromTools (٣.٩) «للشراء» من العُدد ← طلب احتياج باسم صاحب طلب الأداة. يتربط بـtools.Service.ToPurchase.
func (s *Service) FromTools(ctx context.Context, tx *sql.Tx, by core.Actor, account, toolRequest, tool string, qty int) error {
	id, code, err := s.create(ctx, tx, account, RequestIn{Kind: "internal", Note: "من طلب أداة (العُدد)", Lines: []LineIn{{Description: tool, UnitLabel: "قطعة", Qty: float64(qty)}}}, toolRequest)
	if err != nil {
		return err
	}
	return record(ctx, tx, by, ActHandle, "material_request", id, map[string]any{"code": code, "from": "tools"}, "")
}

// Withdraw الطالب يسحب طلبه قبل التسعير.
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE material_requests SET status = 'withdrawn', reason = $3, closed_at = now() WHERE id::text = $1 AND requester_id = $2 AND status = 'new'`, id, by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "تگدر تسحب طلبك بس قبل ما يتسعّر"}
		}
		if err := event(ctx, tx, id, "status", "new", "withdrawn", reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "material_request", id, map[string]any{"status": "withdrawn"}, reason)
	})
}

// Reject عضو المشتريات يرفض الطلب بسبب (قبل الموافقة).
func (s *Service) Reject(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var requester, code string
		err := tx.QueryRowContext(ctx, `UPDATE material_requests SET status = 'rejected', reason = $2, closed_at = now() WHERE id::text = $1 AND status = 'new' RETURNING requester_id, code`, id, reason).Scan(&requester, &code)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الرفض للطلب اللي بانتظار التوفير بس"}
		}
		if err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", "new", "rejected", reason, by.ID); err != nil {
			return err
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "purchasing", Title: "طلب المواد " + code + " انرفض: " + reason, Link: "/me/purchasing"}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActHandle, "material_request", id, map[string]any{"status": "rejected"}, reason)
	})
}

// ═══ ٣.٨ / ٣.١٠ التسعير ← الموافقة ═══

type PriceLine struct {
	LineID     string `json:"lineId"`
	SupplierID string `json:"supplierId"`
	UnitPrice  int64  `json:"unitPrice"`
}

type QuoteIn struct {
	SupplierID string `json:"supplierId"`
	Total      int64  `json:"total"`
	Note       string `json:"note"`
}

type PriceIn struct {
	Lines         []PriceLine `json:"lines"`
	Quotes        []QuoteIn   `json:"quotes"` // عروض موردين ثانيين على الطلب كله
	Justification string      `json:"justification"`
}

func activeSupplier(ctx context.Context, tx *sql.Tx, id string) (string, error) {
	var name, st string
	if err := tx.QueryRowContext(ctx, `SELECT name_ar, status FROM suppliers WHERE id::text = $1`, id).Scan(&name, &st); err != nil {
		return "", uerr{Msg: "المورد مو موجود"}
	}
	if st != "active" {
		return "", uerr{Msg: "المورد «" + name + "» مو فعال (معلّق أو موقوف) — ما ينشرى منه"}
	}
	return name, nil
}

// Price يسعّر كل مادة (مورد وسعر)، ويسجل العروض، ويفتح الموافقة بمجموع الطلب (٣.٨). فوگ حد العرضين لازم مورد ثاني (٣.١٠).
func (s *Service) Price(ctx context.Context, by core.Actor, id string, in PriceIn) error {
	in.Justification = strings.TrimSpace(in.Justification)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var code, status, forAcc string
		var round int
		// مراجعة الهجوم C28: الموافقة باسم صاحب الطلب (For) — هو والمسعّر ما يوافقون. المالك أو الموقوف = المسعّر مثل قبل
		err := tx.QueryRowContext(ctx, `SELECT r.code, r.status, r.round, CASE WHEN a.active AND a.kind = 'staff' AND NOT a.is_owner THEN a.id::text ELSE '' END
			FROM material_requests r JOIN accounts a ON a.id = r.requester_id WHERE r.id::text = $1 FOR UPDATE OF r`, id).Scan(&code, &status, &round, &forAcc)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "new" {
			return uerr{Msg: "التسعير للطلب اللي بانتظار التوفير بس"}
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		type ln struct {
			qty float64
			set bool
		}
		lines := map[string]*ln{}
		rows, err := tx.QueryContext(ctx, `SELECT id, qty FROM material_lines WHERE request_id::text = $1`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var lid string
			var q float64
			if err := rows.Scan(&lid, &q); err != nil {
				rows.Close()
				return err
			}
			lines[lid] = &ln{qty: q}
		}
		rows.Close()
		var total int64
		bySupplier := map[string]int64{}
		for _, p := range in.Lines {
			l := lines[p.LineID]
			if l == nil || l.set {
				return uerr{Msg: "مادة مو من هالطلب أو مكررة"}
			}
			if p.UnitPrice < 0 {
				return uerr{Msg: "السعر ما يكون بالسالب"}
			}
			if p.UnitPrice > MaxUnitPrice || float64(p.UnitPrice)*l.qty > MaxLineTotal { // مراجعة 12-04 (ثانية): رقم خيالي چان يقلب سالب بالضرب ويعبر الفحوصات
				return uerr{Msg: "السعر كبير بشكل مو معقول — تأكد من الرقم"}
			}
			if _, err := activeSupplier(ctx, tx, p.SupplierID); err != nil {
				return err
			}
			l.set = true
			t := int64(math.Round(float64(p.UnitPrice) * l.qty))
			total += t
			bySupplier[p.SupplierID] += t
			if _, err := tx.ExecContext(ctx, `UPDATE material_lines SET supplier_id = $2, unit_price = $3 WHERE id::text = $1`, p.LineID, p.SupplierID, p.UnitPrice); err != nil {
				return err
			}
		}
		for _, l := range lines {
			if !l.set {
				return uerr{Msg: "سعّر كل المواد"}
			}
		}
		round++
		suppliers := map[string]bool{}
		for sid, t := range bySupplier {
			suppliers[sid] = true
			if _, err := tx.ExecContext(ctx, `INSERT INTO material_quotes (request_id, round, supplier_id, total, chosen, by_id) VALUES ($1, $2, $3, $4, true, $5)`, id, round, sid, t, by.ID); err != nil {
				return err
			}
		}
		cheaper, minAlt := false, int64(-1)
		for _, q := range in.Quotes {
			if suppliers[q.SupplierID] {
				return uerr{Msg: "العرض الثاني لازم من مورد غير المختار"}
			}
			if q.Total < 0 || utf8.RuneCountInString(q.Note) > 500 {
				return uerr{Msg: "العرض الثاني غلط"}
			}
			if _, err := activeSupplier(ctx, tx, q.SupplierID); err != nil {
				return err
			}
			suppliers[q.SupplierID] = true
			if q.Total < total {
				cheaper = true
			}
			if minAlt < 0 || q.Total < minAlt {
				minAlt = q.Total
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO material_quotes (request_id, round, supplier_id, total, chosen, note, by_id) VALUES ($1, $2, $3, $4, false, $5, $6)`,
				id, round, q.SupplierID, q.Total, nz(strings.TrimSpace(q.Note)), by.ID); err != nil {
				return err
			}
		}
		// ٣.١٠ فوگ حد العرضين: مورد ثاني على الطلب
		if total > cfg.TwoQuoteLimit && len(in.Quotes) == 0 { // مراجعة 12-04: تقسيم المواد على موردين مو «عرض ثاني»
			return uerr{Msg: fmt.Sprintf("المجموع %d فوگ حد العرضين (%d) — ضيف عرض من مورد ثاني", total, cfg.TwoQuoteLimit)}
		}
		// اختيار الأغلى = تبرير (والتنبيه بالرقابة)
		if cheaper && utf8.RuneCountInString(in.Justification) < 5 {
			return uerr{Msg: "اكو عرض أرخص — اكتب ليش اخترت الأغلى"}
		}
		// ٣.٤ اختار الأغلى بالنسبة ← تنبيه للرقابة (والتبرير وياه)
		if cheaper && total*100 > minAlt*int64(100+cfg.PctOverStandard) {
			main, best := "", int64(-1)
			for sid, t := range bySupplier {
				if t > best {
					main, best = sid, t
				}
			}
			if err := s.raise(ctx, tx, alert{kind: "cheaper_quote", request: id, buyer: by.ID, supplier: main, expected: minAlt, actual: total,
				diff: total - minAlt, pct: pctOver(total, minAlt), justification: in.Justification}); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE material_requests SET status = 'approval', round = $2, priced_total = $3, justification = $4, priced_by = $5, priced_at = now() WHERE id::text = $1`,
			id, round, total, nz(in.Justification), by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", "new", "approval", fmt.Sprint(total), by.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActHandle, "material_request", id, map[string]any{"total": total, "round": round}, in.Justification); err != nil {
			return err
		}
		unit, err := s.unitOf(ctx, tx, by.ID)
		if err != nil && !by.IsOwner {
			return err
		}
		if by.IsOwner && unit == "" {
			if err := tx.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.parent_id IS NULL LIMIT 1`).Scan(&unit); err != nil {
				return uerr{Msg: "ماكو هيكل فعال"}
			}
		}
		path := workflow.DefaultPath
		if total > cfg.ApproveLimit {
			path = "over_limit" // ٣.٨ فوگ الحد يرفع
		}
		_, _, err = s.WF.Open(ctx, tx, by, workflow.Start{Flow: RequestFlow, SubjectType: "material_request", SubjectID: id, UnitID: unit, Amount: &total,
			Title: "شراء مواد " + code, Link: "/admin/purchasing?id=" + id, Path: path, For: forAcc})
		return err
	})
}

func onRequestClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	to, note := "buying", ""
	if o != workflow.Approved {
		to, note = "new", "الموافقة ما مشت — يرجع للتسعير"
	}
	var code, pricer, requester string
	if err := tx.QueryRowContext(ctx, `UPDATE material_requests SET status = $2 WHERE id::text = $1 AND status = 'approval' RETURNING code, priced_by, requester_id`, r.SubjectID, to).
		Scan(&code, &pricer, &requester); err != nil {
		return err
	}
	if err := event(ctx, tx, r.SubjectID, "status", "approval", to, note, ""); err != nil {
		return err
	}
	if to == "buying" {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "purchasing", Title: "طلب المواد " + code + ": جاري التوفير", Link: "/me/purchasing"}); err != nil {
			return err
		}
		return notifications.Notify(ctx, tx, notifications.New{AccountID: pricer, Category: "purchasing", Title: "انوافق على شراء " + code + " — اشتري وأشّر «تم»", Link: "/admin/purchasing?id=" + r.SubjectID})
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: pricer, Category: "purchasing", Title: "شراء " + code + " ما انوافق عليه — رجع للتسعير", Link: "/admin/purchasing?id=" + r.SubjectID})
}

// ═══ ٣.١ / ٣.١١ / ٣.١٤ «تم» ═══

type Rating struct {
	Price      int `json:"price"`
	Quality    int `json:"quality"`
	Speed      int `json:"speed"`
	Commitment int `json:"commitment"`
	Dealing    int `json:"dealing"`
}

func (r Rating) ok() bool {
	for _, v := range []int{r.Price, r.Quality, r.Speed, r.Commitment, r.Dealing} {
		if v < 1 || v > 5 {
			return false
		}
	}
	return true
}

type DoneIn struct {
	Qty        float64 `json:"qty"`        // شكد توفّر فعلاً (لحد الكمية المطلوبة)
	UnitPrice  int64   `json:"unitPrice"`  // السعر الفعلي
	SupplierID string  `json:"supplierId"` // فاضي = المسعَّر
	LocationID string  `json:"locationId"` // لمادة الكتالوج: وين تدخل
	Rating     *Rating `json:"rating"`     // إجباري أول مرة لكل مورد بالطلب
}

// حدود معقولة للسعر (د.ع) — حتى الضرب بـ100 والنِسَب ما يعبر int64
const (
	MaxUnitPrice = 10_000_000_000    // 10 مليار للقطعة
	MaxLineTotal = 1_000_000_000_000 // ترليون للبند
)

// Done يأشّر مادة «تم» بعد ما تتوفر فعلاً: الكتالوج يدخل المخزن، وللزبون ينصرف للحجز. الطالب يتبلّغ بشكد توفّر.
func (s *Service) Done(ctx context.Context, by core.Actor, reqID, lineID string, in DoneIn) error {
	if in.Qty <= 0 || math.IsNaN(in.Qty) || in.UnitPrice < 0 {
		return uerr{Msg: "اكتب شكد توفّر فعلاً وسعره"}
	}
	if in.UnitPrice > MaxUnitPrice || float64(in.UnitPrice)*in.Qty > MaxLineTotal { // مراجعة 12-04 (ثانية): نفس الحد — ما يقلب سالب فيعبر سقف الموافَق عليه
		return uerr{Msg: "السعر كبير بشكل مو معقول — تأكد من الرقم"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var code, status, kind, requester string
		var booking sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT code, status, kind, requester_id, booking_id FROM material_requests WHERE id::text = $1 FOR UPDATE`, reqID).Scan(&code, &status, &kind, &requester, &booking)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "buying" {
			return uerr{Msg: "«تم» بعد الموافقة بس (جاري التوفير)"}
		}
		var desc string
		var qty float64
		var product, priced, unit sql.NullString
		var done bool
		var approved sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT description, qty, product_id, supplier_id, unit_label, done, unit_price FROM material_lines WHERE id::text = $1 AND request_id::text = $2`, lineID, reqID).
			Scan(&desc, &qty, &product, &priced, &unit, &done, &approved)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "المادة مو من هالطلب"}
		}
		if err != nil {
			return err
		}
		if done {
			return uerr{Msg: "المادة متأشّرة «تم» من قبل"}
		}
		if in.Qty > qty {
			return uerr{Msg: fmt.Sprintf("المطلوب %s بس", trim(qty))}
		}
		// مراجعة 12-04 (٣.٨): ماكو فلوس تنصرف فوگ الموافَق عليه — الفرق فوگ نسبة الرقابة يرجع للتسعير والموافقة
		capCfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		if approved.Valid && in.UnitPrice*100 > approved.Int64*int64(100+capCfg.PctOverStandard) {
			return uerr{Msg: fmt.Sprintf("السعر %d أعلى من الموافَق عليه (%d) بأكثر من %d٪ — رجّع الطلب للتسعير وموافقة جديدة", in.UnitPrice, approved.Int64, capCfg.PctOverStandard)}
		}
		if in.SupplierID == "" {
			in.SupplierID = priced.String
		}
		if _, err := activeSupplier(ctx, tx, in.SupplierID); err != nil {
			return err
		}
		// ٣.١٤ التقييم ويا «تم» — مرة لكل مورد بالطلب
		var rated bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM supplier_ratings WHERE request_id::text = $1 AND supplier_id::text = $2)`, reqID, in.SupplierID).Scan(&rated); err != nil {
			return err
		}
		if !rated {
			if in.Rating == nil || !in.Rating.ok() {
				return uerr{Msg: "قيّم المورد (خمس درجات من 1 لـ5) ويا «تم»"}
			}
			r := in.Rating
			if _, err := tx.ExecContext(ctx, `INSERT INTO supplier_ratings (request_id, supplier_id, price, quality, speed, commitment, dealing, by_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				reqID, in.SupplierID, r.Price, r.Quality, r.Speed, r.Commitment, r.Dealing, by.ID); err != nil {
				return err
			}
		}
		// ٣.١١ الكتالوج يدخل المخزن، وللزبون ينصرف للحجز
		var loc any
		if product.Valid {
			if in.LocationID == "" {
				return uerr{Msg: "مادة من الكتالوج — اختار الموقع اللي تدخله"}
			}
			loc = in.LocationID
			cost := in.UnitPrice
			mv := stock.MoveIn{Kind: "receive", ProductID: product.String, LocationID: in.LocationID, Qty: in.Qty, UnitCost: &cost, Ref: code}
			if err := stock.Post(ctx, tx, by.ID, mv); err != nil {
				return err
			}
			// مراجعة 12-04: الحجز الملغي أو المشروع المحسوم ما ينصرف إله — يدخل المخزن بس
			var live bool
			switch kind {
			case "customer":
				if err := tx.QueryRowContext(ctx, `SELECT status NOT IN ('cancelled') FROM bookings WHERE id = $1`, booking.String).Scan(&live); err != nil {
					return err
				}
			case "project":
				if err := tx.QueryRowContext(ctx, `SELECT p.status IN ('active','hold') FROM material_requests r JOIN projects p ON p.id = r.project_id WHERE r.id::text = $1`, reqID).Scan(&live); err != nil {
					return err
				}
			}
			if kind == "customer" && live {
				if err := stock.Post(ctx, tx, by.ID, stock.MoveIn{Kind: "issue", ProductID: product.String, LocationID: in.LocationID, Qty: in.Qty, Target: "booking", BookingID: booking.String, Ref: code}); err != nil {
					return err
				}
			}
			if kind == "project" && live { // المشاريع ٥.٢: اللي يتوفر ينصرف للمشروع
				var pid, pcode string
				if err := tx.QueryRowContext(ctx, `SELECT p.id, p.code FROM material_requests r JOIN projects p ON p.id = r.project_id WHERE r.id::text = $1`, reqID).Scan(&pid, &pcode); err != nil {
					return err
				}
				if err := stock.Post(ctx, tx, by.ID, stock.MoveIn{Kind: "issue", ProductID: product.String, LocationID: in.LocationID, Qty: in.Qty, Target: "project", ProjectID: pid, Ref: pcode + " · " + code}); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE material_lines SET done = true, provided_qty = $2, provided_price = $3, provided_supplier = $4, location_id = $5, done_by = $6, done_at = now() WHERE id::text = $1`,
			lineID, in.Qty, in.UnitPrice, in.SupplierID, loc, by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, reqID, "line_done", "", "", desc+": "+trim(in.Qty), by.ID); err != nil {
			return err
		}
		// ٣.٤ الرقابة بعد الشراء الفعلي
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		if err := s.checkLine(ctx, tx, cfg, reqID, lineID, by.ID, in.SupplierID, product.String, in.Qty, in.UnitPrice); err != nil {
			return err
		}
		// ٣.١ الطالب يتبلّغ — وإذا جزء، شكد توفّر
		title := "توفّرت «" + desc + "» (" + code + ")"
		if in.Qty < qty {
			title = fmt.Sprintf("توفّر %s من %s «%s» (%s)", trim(in.Qty), trim(qty), desc, code)
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "purchasing", Title: title, Link: "/me/purchasing"}); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM material_lines WHERE request_id::text = $1 AND NOT done`, reqID).Scan(&left); err != nil {
			return err
		}
		if left == 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE material_requests SET status = 'done', closed_at = now() WHERE id::text = $1`, reqID); err != nil {
				return err
			}
			if err := event(ctx, tx, reqID, "status", "buying", "done", "", by.ID); err != nil {
				return err
			}
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "purchasing", Title: "تم توفير طلب المواد " + code, Link: "/me/purchasing"}); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActHandle, "material_request", reqID, map[string]any{"line": lineID, "qty": in.Qty, "price": in.UnitPrice, "supplier": in.SupplierID}, "")
	})
}

// ReturnToPricing مراجعة 12-04: «جاري التوفير» يرجع للتسعير (السعر تغيّر أو المورد ما عنده) — بس إذا ما تمّت ولا مادة.
func (s *Service) ReturnToPricing(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "السبب إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status string
		var done int
		err := tx.QueryRowContext(ctx, `SELECT r.status, (SELECT count(*) FROM material_lines l WHERE l.request_id = r.id AND l.done) FROM material_requests r WHERE r.id::text = $1 FOR UPDATE`, id).Scan(&status, &done)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "buying" || done > 0 {
			return uerr{Msg: "الإرجاع للتسعير من «جاري التوفير» وقبل ما تتم أي مادة"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE material_requests SET status = 'new' WHERE id::text = $1`, id); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", "buying", "new", reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActHandle, "material_request", id, map[string]any{"status": "new"}, reason)
	})
}

// CloseRest مراجعة 12-04: المواد الباقية ما تتوفر — الطلب يتسكّر باللي تم (سبب إجباري، والطالب يتبلّغ).
func (s *Service) CloseRest(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "السبب إجباري (ليش ما تتوفر)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status, requester, code string
		var done int
		err := tx.QueryRowContext(ctx, `SELECT r.status, r.requester_id, r.code, (SELECT count(*) FROM material_lines l WHERE l.request_id = r.id AND l.done) FROM material_requests r WHERE r.id::text = $1 FOR UPDATE`, id).Scan(&status, &requester, &code, &done)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "buying" || done == 0 {
			return uerr{Msg: "التسكير باللي تم لـ«جاري التوفير» وبعد ما تتم مادة وحدة على الأقل (وإلا رجّعه للتسعير)"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE material_requests SET status = 'done', reason = $2, closed_at = now() WHERE id::text = $1`, id, reason); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", "buying", "done", "الباقي ما يتوفر: "+reason, by.ID); err != nil {
			return err
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "purchasing", Title: "تسكّر طلب المواد " + code + " باللي توفّر — " + reason, Link: "/me/purchasing"}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActHandle, "material_request", id, map[string]any{"status": "done", "partial": true}, reason)
	})
}

func trim(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}
