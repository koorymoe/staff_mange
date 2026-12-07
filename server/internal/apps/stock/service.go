// Package stock — المخزن (قواعد المخزن ٢ — معتمدة 12-03): المنتجات والمواد، المواقع، والرصيد من الحركات بس.
package stock

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/bookings" // الصرف لحجز (booking_id)
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB    *sql.DB
	Files *files.Service
	Now   func() time.Time
}

func New(db *sql.DB, fs *files.Service) *Service { return &Service{DB: db, Files: fs, Now: time.Now} }

type uerr = httpx.UserError

var (
	locCodeRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
	prodCodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{1,40}$`)
	KindAr     = map[string]string{"receive": "استلام", "issue": "صرف", "return": "إرجاع", "transfer_out": "نقل (طالع)", "transfer_in": "نقل (داخل)", "adjust": "تسوية"}
	TargetAr   = map[string]string{"booking": "حجز", "project": "مشروع", "employee": "موظف", "other": "غيره"}
)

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
	if i := strings.Index(err.Error(), "stock: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("stock: "):]}
	}
	if strings.Contains(err.Error(), "duplicate key") {
		return uerr{Msg: "الرمز أو الاسم مستعمل"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

// ═══ ٢.٣ المواقع ═══

type Location struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	NameAr   string  `json:"nameAr"`
	UnitCode *string `json:"unitCode"`
	Unit     *string `json:"unit"`
	Active   bool    `json:"active"`
	Reason   *string `json:"reason,omitempty"`
}

func (s *Service) Locations(ctx context.Context, all bool) ([]Location, error) {
	q := `SELECT l.id, l.code, l.name_ar, l.unit_code, (SELECT u.name_ar FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = l.unit_code),
		l.active, l.reason FROM stock_locations l`
	if !all {
		q += ` WHERE l.active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY l.active DESC, l.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.Code, &l.NameAr, &l.UnitCode, &l.Unit, &l.Active, &l.Reason); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type LocationIn struct {
	Code     string `json:"code"`
	NameAr   string `json:"nameAr"`
	UnitCode string `json:"unitCode"`
}

func (s *Service) SaveLocation(ctx context.Context, by core.Actor, id string, in LocationIn) (string, error) {
	in.NameAr = strings.Join(strings.Fields(in.NameAr), " ")
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 80 {
		return "", uerr{Msg: "اسم الموقع من 2 لـ80 حرف"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if in.UnitCode != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = $1 AND u.active)`,
				in.UnitCode).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return uerr{Msg: "الوحدة لازم فعالة بالهيكل الفعال"}
			}
		}
		if id == "" {
			if !locCodeRe.MatchString(in.Code) {
				return uerr{Msg: "رمز الموقع: حروف إنكليزية صغيرة وأرقام و_"}
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO stock_locations (code, name_ar, unit_code, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
				in.Code, in.NameAr, nz(in.UnitCode), by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE stock_locations SET name_ar = $2, unit_code = $3 WHERE id::text = $1`, id, in.NameAr, nz(in.UnitCode))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "الموقع مو موجود"}
			}
		}
		return record(ctx, tx, by, ActManage, "stock_location", id, in, "")
	})
	return id, err
}

// SetActive يوقف/يرجّع منتج أو موقع (ماكو حذف). الموقع اللي بيه رصيد ما يتوقف.
func (s *Service) SetActive(ctx context.Context, by core.Actor, table, id string, active bool, reason string) error {
	if !active {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if table == "stock_locations" && !active {
			var held bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM stock_moves WHERE location_id::text = $1 GROUP BY product_id HAVING sum(qty) <> 0)`, id).Scan(&held); err != nil {
				return err
			}
			if held {
				return uerr{Msg: "الموقع بيه رصيد — انقله أول"}
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET active = $2, reason = $3 WHERE id::text = $1 AND active <> $2`, id, active, nz(reason))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "مو موجود أو بنفس الحالة"}
		}
		return record(ctx, tx, by, ActManage, strings.TrimSuffix(table, "s"), id, map[string]any{"active": active}, reason)
	})
}

// ═══ ٢.١ المنتجات ═══

type Product struct {
	ID           string             `json:"id"`
	Code         string             `json:"code"`
	NameAr       string             `json:"nameAr"`
	Model        *string            `json:"model"`
	UnitLabel    string             `json:"unitLabel"`
	CategoryID   *string            `json:"categoryId"`
	Category     *string            `json:"category"`
	Specs        *string            `json:"specs"`
	ImageID      *string            `json:"imageId"`
	DefaultPrice int64              `json:"defaultPrice"`
	MinQty       *float64           `json:"minQty"` // null بالكتالوج (مو للمخزن) — مو صفر وهمي (L1)
	Active       bool               `json:"active"`
	Reason       *string            `json:"reason,omitempty"`
	Total        *float64           `json:"total"`
	ByLocation   map[string]float64 `json:"byLocation,omitempty"` // رقم الموقع ← الرصيد
	BelowMin     *bool              `json:"belowMin"`
}

// Catalog (لعروض الأسعار) المنتجات الفعالة بلا رصيد.
func (s *Service) Catalog(ctx context.Context, q string) ([]Product, error) {
	return s.products(ctx, false, q, false)
}

// Products ويا الرصيد لكل موقع.
func (s *Service) Products(ctx context.Context, all bool, q string) ([]Product, error) {
	return s.products(ctx, all, q, true)
}

func (s *Service) products(ctx context.Context, all bool, q string, balances bool) ([]Product, error) {
	where, args := []string{"true"}, []any{}
	if !all {
		where = append(where, "p.active")
	}
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+httpx.LikeEscape(strings.ToLower(q))+"%") // L28: % و _ حرفية
		where = append(where, fmt.Sprintf("(lower(p.name_ar) LIKE $%d OR lower(p.code) LIKE $%d OR lower(COALESCE(p.model,'')) LIKE $%d)", len(args), len(args), len(args)))
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.code, p.name_ar, p.model, p.unit_label, p.category_id, c.name_ar, p.specs, p.image_id, p.default_price, p.min_qty, p.active, p.reason,
		COALESCE((SELECT sum(qty) FROM stock_moves m WHERE m.product_id = p.id), 0)
		FROM stock_products p LEFT JOIN settings_items c ON c.id = p.category_id WHERE `+strings.Join(where, " AND ")+` ORDER BY p.active DESC, p.name_ar LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	out := []Product{}
	idx := map[string]int{}
	for rows.Next() {
		var p Product
		var minQty, total float64
		if err := rows.Scan(&p.ID, &p.Code, &p.NameAr, &p.Model, &p.UnitLabel, &p.CategoryID, &p.Category, &p.Specs, &p.ImageID, &p.DefaultPrice, &minQty, &p.Active, &p.Reason, &total); err != nil {
			rows.Close()
			return nil, err
		}
		// مراجعة الهجوم L1: الكتالوج (بلا رصيد) يرجع الحد والمجموع null — مو صفر يبين كأنه رقم حقيقي
		if balances {
			below := minQty > 0 && total < minQty
			p.MinQty, p.Total, p.BelowMin = &minQty, &total, &below
		}
		idx[p.ID] = len(out)
		out = append(out, p)
	}
	rows.Close()
	if !balances || len(out) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(out))
	for _, p := range out {
		ids = append(ids, p.ID)
	}
	br, err := s.DB.QueryContext(ctx, `SELECT product_id, location_id, sum(qty) FROM stock_moves WHERE product_id::text = ANY($1) GROUP BY 1, 2 HAVING sum(qty) <> 0`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer br.Close()
	for br.Next() {
		var pid, lid string
		var q float64
		if err := br.Scan(&pid, &lid, &q); err != nil {
			return nil, err
		}
		p := &out[idx[pid]]
		if p.ByLocation == nil {
			p.ByLocation = map[string]float64{}
		}
		p.ByLocation[lid] = q
	}
	return out, br.Err()
}

type ProductIn struct {
	Code         string  `json:"code"` // للجديد بس
	NameAr       string  `json:"nameAr"`
	Model        string  `json:"model"`
	UnitLabel    string  `json:"unitLabel"`
	CategoryID   string  `json:"categoryId"`
	Specs        string  `json:"specs"`
	DefaultPrice int64   `json:"defaultPrice"`
	MinQty       float64 `json:"minQty"`
}

func (s *Service) SaveProduct(ctx context.Context, by core.Actor, id string, in ProductIn) (string, error) {
	in.NameAr, in.Model, in.UnitLabel, in.Specs = strings.Join(strings.Fields(in.NameAr), " "), strings.TrimSpace(in.Model), strings.TrimSpace(in.UnitLabel), strings.TrimSpace(in.Specs)
	if in.UnitLabel == "" {
		in.UnitLabel = "قطعة"
	}
	switch {
	case utf8.RuneCountInString(in.NameAr) < 2 || utf8.RuneCountInString(in.NameAr) > 160:
		return "", uerr{Msg: "اسم المنتج من 2 لـ160 حرف"}
	case utf8.RuneCountInString(in.Model) > 80 || utf8.RuneCountInString(in.UnitLabel) > 30 || utf8.RuneCountInString(in.Specs) > 4000:
		return "", uerr{Msg: "حقل طويل"}
	case in.DefaultPrice < 0 || in.MinQty < 0 || math.IsNaN(in.MinQty):
		return "", uerr{Msg: "السعر والحد الأدنى ما يكونون بالسالب"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if in.CategoryID != "" {
			if err := settings.Check(ctx, tx, "product_categories", in.CategoryID); err != nil {
				return uerr{Msg: "الصنف مو من القائمة أو موقوف"}
			}
		}
		if id == "" {
			if !prodCodeRe.MatchString(in.Code) {
				return uerr{Msg: "رمز المنتج: حروف إنكليزية وأرقام و_ . -"}
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO stock_products (code, name_ar, model, unit_label, category_id, specs, default_price, min_qty, created_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`, in.Code, in.NameAr, nz(in.Model), in.UnitLabel, nz(in.CategoryID), nz(in.Specs), in.DefaultPrice, in.MinQty, by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE stock_products SET name_ar = $2, model = $3, unit_label = $4, category_id = $5, specs = $6, default_price = $7, min_qty = $8, updated_at = now() WHERE id::text = $1`,
				id, in.NameAr, nz(in.Model), in.UnitLabel, nz(in.CategoryID), nz(in.Specs), in.DefaultPrice, in.MinQty)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "المنتج مو موجود"}
			}
		}
		return record(ctx, tx, by, ActManage, "stock_product", id, in, "")
	})
	return id, err
}

func (s *Service) SetImage(ctx context.Context, by core.Actor, id, name string, body io.Reader) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "stock", Purpose: "product_image", Action: ActManage, Name: name, Body: body, Kinds: files.Images})
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE stock_products SET image_id = $2, updated_at = now() WHERE id::text = $1`, id, ref.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "المنتج مو موجود"}
		}
		return record(ctx, tx, by, ActManage, "stock_product", id, map[string]any{"image": ref.ID}, "")
	})
}

func (s *Service) ImageOf(ctx context.Context, id string) (string, error) {
	var img sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT image_id FROM stock_products WHERE id::text = $1`, id).Scan(&img)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !img.Valid) {
		return "", httpx.NotFound{Msg: "ماكو صورة"}
	}
	return img.String, err
}

// ═══ ٢.٢ الحركات ═══

type MoveIn struct {
	Kind       string  `json:"kind"` // receive · issue · return · transfer · adjust
	ProductID  string  `json:"productId"`
	LocationID string  `json:"locationId"`
	ToLocation string  `json:"toLocationId"` // للنقل
	Qty        float64 `json:"qty"`          // موجب دائماً (التسوية: موجب أو سالب)
	Target     string  `json:"target"`       // للصرف: booking · project · employee · other
	BookingID  string  `json:"bookingId"`
	AccountID  string  `json:"accountId"`
	Ref        string  `json:"ref"`
	UnitCost   *int64  `json:"unitCost"`
	Reason     string  `json:"reason"`
	// المشاريع ٥.٢: الصرف لمشروع برقمه (مو نص). ProjectID يتعبّى من الرقم.
	ProjectCode string `json:"projectCode"`
	ProjectID   string `json:"-"`
}

// covers (٢.٣) الموقع بنطاق الشخص: وحدته (برمزها) بالوحدات المغطاة، أو نطاقه الشركة كلها.
func covers(ctx context.Context, tx *sql.Tx, sc core.Scope, loc string) (string, error) {
	var name string
	var unit sql.NullString
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT name_ar, unit_code, active FROM stock_locations WHERE id::text = $1`, loc).Scan(&name, &unit, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "الموقع مو موجود"}
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "", uerr{Msg: "الموقع «" + name + "» موقوف"}
	}
	if sc.All {
		return name, nil
	}
	if !unit.Valid {
		return "", httpx.NotFound{Msg: "الموقع مو موجود"}
	}
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		WHERE u.code = $1 AND u.id::text = ANY($2))`, unit.String, pq.Array(sc.UnitIDs())).Scan(&ok); err != nil {
		return "", err
	}
	if !ok {
		return "", httpx.NotFound{Msg: "الموقع مو موجود"} // برّا نطاقه = مو موجود
	}
	return name, nil
}

func insertMove(ctx context.Context, tx *sql.Tx, in MoveIn, loc string, qty float64, kind string, transfer any, by string) error {
	if in.ProjectID != "" && kind == "issue" {
		// عمود project_id يضيفه تطبيق المشاريع (ترحيل 37) — ينكتب بس للصرف لمشروع
		_, err := tx.ExecContext(ctx, `INSERT INTO stock_moves (product_id, location_id, qty, kind, target, ref, reason, by_id, project_id)
			VALUES ($1, $2, $3, 'issue', 'project', $4, $5, $6, $7)`, in.ProductID, loc, qty, nz(in.Ref), nz(in.Reason), by, in.ProjectID)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO stock_moves (product_id, location_id, qty, kind, target, booking_id, account_id, ref, transfer_id, unit_cost, reason, by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		in.ProductID, loc, qty, kind, nz(in.Target), nz(in.BookingID), nz(in.AccountID), nz(in.Ref), transfer, in.UnitCost, nz(in.Reason), by)
	return err
}

// projectByCode (المشاريع ٥.٢) المشروع لازم ماشي أو بانتظار الزبون. يرجع رقمه الداخلي.
func projectByCode(ctx context.Context, tx *sql.Tx, code string) (string, error) {
	var id, st string
	if err := tx.QueryRowContext(ctx, `SELECT id, status FROM projects WHERE code = $1`, strings.ToUpper(strings.TrimSpace(code))).Scan(&id, &st); err != nil {
		return "", uerr{Msg: "المشروع مو موجود"}
	}
	if st != "active" && st != "hold" {
		return "", uerr{Msg: "المشروع مكتمل أو مرفوض"}
	}
	return id, nil
}

// Move (٢.٢) يسجل حركة. الرصيد ما ينزل تحت الصفر (القاعدة)، والمادة اللي تنزل تحت حدها تنبّه المخزن (٢.٤).
func (s *Service) Move(ctx context.Context, by core.Actor, sc core.Scope, in MoveIn) error {
	in.Ref, in.Reason = strings.TrimSpace(in.Ref), strings.TrimSpace(in.Reason)
	in.Qty = math.Round(in.Qty*100) / 100 // مراجعة 12-04 (ثانية): دقة العمود — 0.004 چانت تصير صفر وتطيّح 500
	if in.Qty == 0 || math.IsNaN(in.Qty) || math.Abs(in.Qty) > 1e9 || (in.Kind != "adjust" && in.Qty < 0) {
		return uerr{Msg: "الكمية غلط"}
	}
	if in.Kind != "issue" {
		in.Target, in.BookingID, in.AccountID = "", "", ""
	}
	if in.Kind != "receive" {
		in.UnitCost = nil
	}
	switch in.Kind {
	case "receive", "return":
	case "issue":
		if TargetAr[in.Target] == "" {
			return uerr{Msg: "الصرف لمنو؟ حجز، مشروع، موظف، أو غيره"}
		}
		if in.Target != "booking" {
			in.BookingID = ""
		}
		if in.Target != "employee" {
			in.AccountID = ""
		}
		if in.Target != "project" {
			in.ProjectCode = ""
		}
		if in.Target == "project" {
			if strings.TrimSpace(in.ProjectCode) == "" {
				return uerr{Msg: "اكتب رقم المشروع (PRJ-…)"}
			}
			in.Ref = strings.ToUpper(strings.TrimSpace(in.ProjectCode)) // يتأكد بالمعاملة
		}
		if in.Target == "other" && utf8.RuneCountInString(in.Ref) < 2 {
			return uerr{Msg: "اكتب الجهة"}
		}
	case "transfer":
		if in.ToLocation == "" || in.ToLocation == in.LocationID {
			return uerr{Msg: "اختار موقع ثاني للنقل"}
		}
	case "adjust":
		if _, err := reasonOK(in.Reason); err != nil {
			return uerr{Msg: "التسوية بسبب"}
		}
	default:
		return uerr{Msg: "نوع الحركة مو معروف"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		var active bool
		var minQty, before float64
		err := tx.QueryRowContext(ctx, `SELECT name_ar, active, min_qty, COALESCE((SELECT sum(qty) FROM stock_moves WHERE product_id = p.id), 0) FROM stock_products p WHERE id::text = $1 FOR UPDATE`,
			in.ProductID).Scan(&name, &active, &minQty, &before)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "المنتج مو موجود"}
		}
		if err != nil {
			return err
		}
		if !active && in.Kind == "receive" { // مراجعة 12-04 (٢.٣): الموقوف ينقل ويصرف (حتى الموقع يتسكّر) — بس ما يندخل جديد
			return uerr{Msg: "المنتج موقوف"}
		}
		if _, err := covers(ctx, tx, sc, in.LocationID); err != nil {
			return err
		}
		if in.Target == "booking" {
			var st string
			if err := tx.QueryRowContext(ctx, `SELECT status FROM bookings WHERE id::text = $1`, in.BookingID).Scan(&st); err != nil {
				return uerr{Msg: "الحجز مو موجود"}
			}
			if st == "cancelled" || st == "closed" {
				return uerr{Msg: "الحجز ملغي أو مسكّر"}
			}
		}
		if in.ProjectCode != "" {
			if in.ProjectID, err = projectByCode(ctx, tx, in.ProjectCode); err != nil {
				return err
			}
		}
		if in.Target == "employee" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, in.AccountID).Scan(&ok); err != nil || !ok {
				return uerr{Msg: "الموظف مو موجود"}
			}
		}
		delta := in.Qty
		switch in.Kind {
		case "issue":
			delta = -in.Qty
			err = insertMove(ctx, tx, in, in.LocationID, delta, "issue", nil, by.ID)
		case "transfer":
			if _, err := covers(ctx, tx, sc, in.ToLocation); err != nil {
				return err
			}
			var t string
			if err := tx.QueryRowContext(ctx, `SELECT gen_random_uuid()::text`).Scan(&t); err != nil {
				return err
			}
			if err := insertMove(ctx, tx, in, in.LocationID, -in.Qty, "transfer_out", t, by.ID); err != nil {
				return err
			}
			delta = 0
			err = insertMove(ctx, tx, in, in.ToLocation, in.Qty, "transfer_in", t, by.ID)
		default:
			err = insertMove(ctx, tx, in, in.LocationID, in.Qty, in.Kind, nil, by.ID)
		}
		if err != nil {
			return err
		}
		// ٢.٤ نزل تحت الحد بهالحركة ← تنبيه للمخزن (مرة باليوم لكل مادة)
		if after := before + delta; minQty > 0 && after < minQty && before >= minQty {
			if err := alertMin(ctx, tx, in.ProductID, name, after, minQty, s.today()); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActMove, "stock_product", in.ProductID, in, in.Reason)
	})
}

func alertMin(ctx context.Context, tx *sql.Tx, product, name string, after, min float64, day time.Time) error {
	// عضو المخزن (يحرّك) **ويشوف الرصيد** — مراجعة 12-04: التنبيه بيه رصيد الشركة كله ورابط صفحة stock.view،
	// فاللي يحرّك بموقع وحدته بس وما يشوف الرصيد ما يوصله.
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $3)`, day, string(ActMove), string(ActView))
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
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "stock",
			Title: fmt.Sprintf("«%s» نزل تحت حده: %s من %s", name, trim(after), trim(min)), Link: "/admin/stock?q=" + name,
			EventKey: "stock-min:" + product + ":" + clock.Format(day)}); err != nil {
			return err
		}
	}
	return nil
}

func trim(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}

type Move struct {
	ID       int64     `json:"id"`
	Product  string    `json:"product"`
	Location string    `json:"location"`
	Qty      float64   `json:"qty"`
	Kind     string    `json:"kind"`
	KindAr   string    `json:"kindAr"`
	Target   *string   `json:"target"`
	Booking  *string   `json:"booking"`
	Account  *string   `json:"account"`
	Ref      *string   `json:"ref"`
	UnitCost *int64    `json:"unitCost"`
	Reason   *string   `json:"reason"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

func (s *Service) Moves(ctx context.Context, product, location string) ([]Move, error) {
	where, args := []string{"true"}, []any{}
	if product != "" {
		args = append(args, product)
		where = append(where, fmt.Sprintf("m.product_id::text = $%d", len(args)))
	}
	if location != "" {
		args = append(args, location)
		where = append(where, fmt.Sprintf("m.location_id::text = $%d", len(args)))
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, p.name_ar, l.name_ar, m.qty, m.kind, m.target, b.code, a.display_name, m.ref, m.unit_cost, m.reason, u.display_name, m.at
		FROM stock_moves m JOIN stock_products p ON p.id = m.product_id JOIN stock_locations l ON l.id = m.location_id JOIN accounts u ON u.id = m.by_id
		LEFT JOIN bookings b ON b.id = m.booking_id LEFT JOIN accounts a ON a.id = m.account_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY m.id DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Move{}
	for rows.Next() {
		var m Move
		if err := rows.Scan(&m.ID, &m.Product, &m.Location, &m.Qty, &m.Kind, &m.Target, &m.Booking, &m.Account, &m.Ref, &m.UnitCost, &m.Reason, &m.By, &m.At); err != nil {
			return nil, err
		}
		m.KindAr = KindAr[m.Kind]
		out = append(out, m)
	}
	return out, rows.Err()
}

// BelowMin (للملخص اليومي — ٤.١) عدد المواد تحت حدها.
func BelowMin(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var n int
	err := x.QueryRowContext(ctx, `SELECT count(*) FROM stock_products p WHERE p.active AND p.min_qty > 0
		AND COALESCE((SELECT sum(qty) FROM stock_moves m WHERE m.product_id = p.id), 0) < p.min_qty`).Scan(&n)
	return n, err
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// People (للصرف لموظف) الموظفين الفعالين: الاسم بس.
func (s *Service) People(ctx context.Context) ([]Person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active ORDER BY display_name`)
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

// Post (للتطبيقات — المشتريات ٣.١١) استلام لموقع أو صرف لحجز بمعاملة التطبيق نفسه. الصلاحية صلاحية التطبيق،
// والرصيد يمسكه الـtrigger مثل أي حركة.
func Post(ctx context.Context, tx *sql.Tx, byID string, in MoveIn) error {
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM stock_products WHERE id::text = $1`, in.ProductID).Scan(&active); err != nil {
		return uerr{Msg: "المنتج مو موجود"}
	}
	var locOK bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM stock_locations WHERE id::text = $1`, in.LocationID).Scan(&locOK); err != nil || !locOK {
		return uerr{Msg: "الموقع مو موجود أو موقوف"}
	}
	switch {
	case in.Kind == "receive" && in.Qty > 0:
		if !active {
			return uerr{Msg: "المنتج موقوف"}
		}
		in.Target, in.BookingID, in.AccountID = "", "", ""
		return dbErr(insertMove(ctx, tx, in, in.LocationID, in.Qty, "receive", nil, byID))
	case in.Kind == "issue" && in.Qty > 0 && in.Target == "booking" && in.BookingID != "":
		in.UnitCost, in.AccountID = nil, ""
		return dbErr(insertMove(ctx, tx, in, in.LocationID, -in.Qty, "issue", nil, byID))
	case in.Kind == "issue" && in.Qty > 0 && in.Target == "project" && in.ProjectID != "":
		in.UnitCost, in.AccountID, in.BookingID = nil, "", ""
		return dbErr(insertMove(ctx, tx, in, in.LocationID, -in.Qty, "issue", nil, byID))
	}
	return errors.New("stock.Post: حركة مو مدعومة")
}
