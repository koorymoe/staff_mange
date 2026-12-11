package service

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// ═══ المرحلة ٧ من البناء على v2 (12-11): المخزن بالرصيد ═══
//
// docs/rules/INVENTORY.md ٢ بـv2 (معتمدة من دازاي 12-03):
//   - ٢.١ المنتجات هي كتالوج "Product" الموجود (نفسه بعروض الأسعار) — ما ينبني كتالوج ثاني.
//   - ٢.٢ الرصيد من الحركات بس: استلام، صرف (لحجز/مشروع/موظف/غيره)، إرجاع، نقل، تسوية بسبب.
//     الحركة ما تتعدل ولا تنحذف، والرصيد ما ينزل تحت الصفر بأي موقع — الحارس بالقاعدة نفسها.
//   - ٢.٣ مخزن واحد بأكثر من موقع، تنضاف من الصفحة، وتتوقف بسبب (والي بيه رصيد ما يتوقف).
//   - ٢.٤ الحد الأدنى: المادة الي ينزل مجموعها تحته تنبّه ماسكي «حركات المخزن» مرة باليوم.
// كله إضافة: ما يتغيّر "Product" ولا أي شاشة موجودة.

const (
	StockPermView   = "stock_view"
	StockPermMove   = "stock_move"
	StockPermManage = "stock_manage"
)

type StockService struct {
	db    *sqlx.DB
	notif *repository.NotificationRepository
}

func NewStockService(db *sqlx.DB, notif *repository.NotificationRepository) *StockService {
	return &StockService{db: db, notif: notif}
}

type StockLocation struct {
	ID        string  `db:"id" json:"id"`
	Name      string  `db:"name" json:"name"`
	Active    bool    `db:"active" json:"active"`
	Reason    *string `db:"reason" json:"reason"`
	Products  int     `db:"products" json:"products"`
	CreatedAt string  `db:"createdAt" json:"createdAt"`
}

func (s *StockService) Locations() ([]StockLocation, error) {
	out := []StockLocation{}
	err := s.db.Select(&out, `
		SELECT l.id, l.name, l.active, l.reason, to_char(l."createdAt", 'YYYY-MM-DD') AS "createdAt",
			(SELECT count(*) FROM (SELECT 1 FROM "StockMove" m WHERE m."locationId" = l.id
				GROUP BY m."productId" HAVING sum(m.qty) <> 0) x)::int AS products
		FROM "StockLocation" l
		ORDER BY l.active DESC, l."createdAt"`)
	return out, err
}

func stockLocName(v string) (string, error) {
	v = strings.TrimSpace(v)
	if n := len([]rune(v)); n < 2 || n > 80 {
		return "", errors.New("اسم الموقع من حرفين إلى ٨٠ حرفاً")
	}
	return v, nil
}

func (s *StockService) CreateLocation(name, by string) (string, error) {
	name, err := stockLocName(name)
	if err != nil {
		return "", err
	}
	var id string
	err = s.db.Get(&id, `INSERT INTO "StockLocation" (name, "createdById") VALUES ($1, NULLIF($2, '')) RETURNING id`, name, by)
	return id, stockErr(err)
}

func (s *StockService) RenameLocation(id, name string) error {
	name, err := stockLocName(name)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE "StockLocation" SET name = $2 WHERE id = $1`, id, name)
	if err != nil {
		return stockErr(err)
	}
	return oneStockRow(res)
}

// SetLocationActive الإيقاف بسبب (٣ أحرف فأكثر)، والإرجاع يمسح السبب. ماكو حذف.
func (s *StockService) SetLocationActive(id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && len([]rune(reason)) < 3 {
		return errors.New("اكتب سبب إيقاف الموقع")
	}
	if active {
		reason = ""
	}
	res, err := s.db.Exec(`UPDATE "StockLocation" SET active = $2, reason = NULLIF($3, '') WHERE id = $1`, id, active, reason)
	if err != nil {
		return stockErr(err)
	}
	return oneStockRow(res)
}

type StockBalance struct {
	ProductID string             `json:"productId"`
	Name      string             `json:"name"`
	Model     *string            `json:"model"`
	Unit      *string            `json:"unit"`
	MinQty    float64            `json:"minQty"`
	Total     float64            `json:"total"`
	Below     bool               `json:"below"`
	ByLoc     map[string]float64 `json:"byLocation"`
}

// Balances الرصيد لكل منتج إله حركة أو حد أدنى، موزّعاً على المواقع.
func (s *StockService) Balances() ([]StockBalance, error) {
	var rows []struct {
		ProductID string          `db:"productId"`
		Name      string          `db:"name"`
		Model     *string         `db:"modelName"`
		Unit      *string         `db:"unit"`
		MinQty    float64         `db:"minQty"`
		Location  sql.NullString  `db:"locationId"`
		Qty       sql.NullFloat64 `db:"qty"`
	}
	err := s.db.Select(&rows, `
		WITH b AS (SELECT "productId", "locationId", sum(qty)::float8 AS qty FROM "StockMove" GROUP BY 1, 2),
		     p AS (SELECT DISTINCT "productId" FROM b UNION SELECT "productId" FROM "StockMinimum" WHERE "minQty" > 0)
		SELECT pr.id AS "productId", pr.name, pr."modelName", pr.unit,
			COALESCE(mn."minQty", 0)::float8 AS "minQty", b."locationId", b.qty
		FROM p JOIN "Product" pr ON pr.id = p."productId"
		LEFT JOIN "StockMinimum" mn ON mn."productId" = pr.id
		LEFT JOIN b ON b."productId" = pr.id
		ORDER BY pr.name`)
	if err != nil {
		return nil, err
	}
	out := []StockBalance{}
	idx := map[string]int{}
	for _, r := range rows {
		i, ok := idx[r.ProductID]
		if !ok {
			out = append(out, StockBalance{ProductID: r.ProductID, Name: r.Name, Model: r.Model, Unit: r.Unit, MinQty: r.MinQty, ByLoc: map[string]float64{}})
			i = len(out) - 1
			idx[r.ProductID] = i
		}
		if r.Location.Valid && r.Qty.Valid && r.Qty.Float64 != 0 {
			out[i].ByLoc[r.Location.String] = r.Qty.Float64
			out[i].Total += r.Qty.Float64
		}
	}
	for i := range out {
		out[i].Below = out[i].MinQty > 0 && out[i].Total < out[i].MinQty
	}
	return out, nil
}

type StockMoveRow struct {
	ID         string   `db:"id" json:"id"`
	At         string   `db:"at" json:"at"`
	Kind       string   `db:"kind" json:"kind"`
	Qty        float64  `db:"qty" json:"qty"`
	Product    string   `db:"product" json:"product"`
	Location   string   `db:"location" json:"location"`
	Target     *string  `db:"target" json:"target"`
	Booking    *string  `db:"booking" json:"booking"`
	Employee   *string  `db:"employee" json:"employee"`
	Ref        *string  `db:"ref" json:"ref"`
	TransferID *string  `db:"transferId" json:"transferId"`
	UnitCost   *float64 `db:"unitCost" json:"unitCost"`
	Reason     *string  `db:"reason" json:"reason"`
	By         string   `db:"by" json:"by"`
}

// Moves آخر الحركات (٣٠٠)، وبالإمكان لمنتج أو لموقع.
func (s *StockService) Moves(productID, locationID string) ([]StockMoveRow, error) {
	out := []StockMoveRow{}
	err := s.db.Select(&out, `
		SELECT m.id, to_char(m.at AT TIME ZONE 'Asia/Baghdad', 'YYYY-MM-DD HH24:MI') AS at, m.kind, m.qty::float8 AS qty,
			p.name AS product, l.name AS location, m.target, b.code AS booking, e.name AS employee, m.ref,
			m."transferId", m."unitCost"::float8 AS "unitCost", m.reason, COALESCE(x.name, '—') AS by
		FROM "StockMove" m
		JOIN "Product" p ON p.id = m."productId"
		JOIN "StockLocation" l ON l.id = m."locationId"
		LEFT JOIN "Booking" b ON b.id = m."bookingId"
		LEFT JOIN "Employee" e ON e.id = m."employeeId"
		LEFT JOIN "Employee" x ON x.id = m."byId"
		WHERE ($1 = '' OR m."productId" = $1) AND ($2 = '' OR m."locationId" = $2)
		ORDER BY m.at DESC, m.id
		LIMIT 300`, productID, locationID)
	return out, err
}

type StockMoveInput struct {
	Kind       string  `json:"kind"` // receive | issue | return | transfer | adjust
	ProductID  string  `json:"productId"`
	LocationID string  `json:"locationId"`
	ToLocation string  `json:"toLocationId"` // للنقل
	Qty        float64 `json:"qty"`          // موجب دائماً، إلا التسوية (موجب أو سالب)
	Target     string  `json:"target"`       // للصرف: booking | project | employee | other
	BookingID  string  `json:"bookingId"`
	EmployeeID string  `json:"employeeId"`
	Ref        string  `json:"ref"`
	UnitCost   *int64  `json:"unitCost"`
	Reason     string  `json:"reason"`
}

// Move يسجّل الحركة (أو سطري النقل بمعاملة وحدة) ويرجّع رقمها.
func (s *StockService) Move(in StockMoveInput, by string) (string, error) {
	in.Ref, in.Reason = strings.TrimSpace(in.Ref), strings.TrimSpace(in.Reason)
	if in.ProductID == "" || in.LocationID == "" {
		return "", errors.New("اختر المادة والموقع")
	}
	if in.Qty == 0 || (in.Kind != "adjust" && in.Qty < 0) {
		return "", errors.New("الكمية يجب أن تكون أكبر من صفر")
	}
	if in.UnitCost != nil && *in.UnitCost < 0 {
		return "", errors.New("كلفة الوحدة لا تكون سالبة")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	if err := activeLocation(tx, in.LocationID); err != nil {
		return "", err
	}
	ins := func(loc, kind string, qty float64, target, booking, emp, ref, transfer, reason string, cost *int64) (string, error) {
		var id string
		err := tx.Get(&id, `INSERT INTO "StockMove" ("productId", "locationId", qty, kind, target, "bookingId", "employeeId",
				ref, "transferId", "unitCost", reason, "byId")
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), $10, NULLIF($11, ''), $12)
			RETURNING id`, in.ProductID, loc, qty, kind, target, booking, emp, ref, transfer, cost, reason, by)
		return id, stockErr(err)
	}

	var id string
	switch in.Kind {
	case "receive":
		id, err = ins(in.LocationID, "receive", in.Qty, "", "", "", in.Ref, "", in.Reason, in.UnitCost)
	case "return":
		id, err = ins(in.LocationID, "return", in.Qty, "", "", "", in.Ref, "", in.Reason, nil)
	case "issue":
		switch in.Target {
		case "booking":
			var bk struct {
				ID     string `db:"id"`
				Status string `db:"status"`
			}
			if e := tx.Get(&bk, `SELECT id, status::text AS status FROM "Booking" WHERE id = $1 OR code = $1 LIMIT 1`, strings.TrimSpace(in.BookingID)); e != nil {
				return "", errors.New("الحجز غير موجود")
			}
			if bk.Status == "CANCELLED" || bk.Status == "COMPLETED" {
				return "", errors.New("لا يُصرف لحجز ملغى أو مكتمل")
			}
			in.BookingID = bk.ID
			in.EmployeeID = ""
		case "employee":
			if in.EmployeeID == "" {
				return "", errors.New("اختر الموظف")
			}
			in.BookingID = ""
		case "project", "other":
			if len([]rune(in.Ref)) < 2 {
				return "", errors.New("اكتب المشروع أو الجهة المصروف لها")
			}
			in.BookingID, in.EmployeeID = "", ""
		default:
			return "", errors.New("اختر لمن يُصرف: حجز أو مشروع أو موظف أو غيره")
		}
		id, err = ins(in.LocationID, "issue", -in.Qty, in.Target, in.BookingID, in.EmployeeID, in.Ref, "", in.Reason, nil)
	case "transfer":
		if in.ToLocation == "" || in.ToLocation == in.LocationID {
			return "", errors.New("اختر موقعاً آخر للنقل إليه")
		}
		if err := activeLocation(tx, in.ToLocation); err != nil {
			return "", err
		}
		var transfer string
		if err := tx.Get(&transfer, `SELECT gen_random_uuid()::text`); err != nil {
			return "", err
		}
		if id, err = ins(in.LocationID, "transfer_out", -in.Qty, "", "", "", in.Ref, transfer, in.Reason, nil); err == nil {
			_, err = ins(in.ToLocation, "transfer_in", in.Qty, "", "", "", in.Ref, transfer, in.Reason, nil)
		}
	case "adjust":
		if len([]rune(in.Reason)) < 3 {
			return "", errors.New("التسوية تحتاج سبباً")
		}
		id, err = ins(in.LocationID, "adjust", in.Qty, "", "", "", in.Ref, "", in.Reason, nil)
	default:
		return "", errors.New("نوع الحركة غير معروف")
	}
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", stockErr(err)
	}
	s.checkMinimum(in.ProductID)
	return id, nil
}

// SetMinimum الحد الأدنى للمادة (صفر = بلا حد).
func (s *StockService) SetMinimum(productID string, minQty float64, by string) error {
	if minQty < 0 {
		return errors.New("الحد الأدنى لا يكون سالباً")
	}
	_, err := s.db.Exec(`INSERT INTO "StockMinimum" ("productId", "minQty", "setById") VALUES ($1, $2, NULLIF($3, ''))
		ON CONFLICT ("productId") DO UPDATE SET "minQty" = EXCLUDED."minQty", "setById" = EXCLUDED."setById", "setAt" = now(), "notifiedOn" = NULL`,
		productID, minQty, by)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23503" {
			return errors.New("المادة غير موجودة")
		}
		return err
	}
	s.checkMinimum(productID)
	return nil
}

// checkMinimum ٢.٤: المجموع تحت الحد = تبليغ ماسكي «حركات المخزن» مرة باليوم.
func (s *StockService) checkMinimum(productID string) {
	var row struct {
		Name  string  `db:"name"`
		Total float64 `db:"total"`
		Min   float64 `db:"minQty"`
	}
	err := s.db.Get(&row, `
		UPDATE "StockMinimum" mn SET "notifiedOn" = baghdad_today()
		FROM "Product" p
		WHERE mn."productId" = $1 AND p.id = mn."productId" AND mn."minQty" > 0
		  AND mn."notifiedOn" IS DISTINCT FROM baghdad_today()
		  AND (SELECT COALESCE(sum(qty), 0) FROM "StockMove" WHERE "productId" = $1) < mn."minQty"
		RETURNING p.name, mn."minQty"::float8 AS "minQty",
			(SELECT COALESCE(sum(qty), 0) FROM "StockMove" WHERE "productId" = $1)::float8 AS total`, productID)
	if err != nil || s.notif == nil {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Printf("stock minimum: %v", err)
		}
		return
	}
	msg := fmt.Sprintf("📦 «%s» تحت الحد الأدنى: الرصيد %s والحد %s", row.Name, trimQty(row.Total), trimQty(row.Min))
	if err := s.notif.CreateForPermission(StockPermMove, "STOCK_MIN", msg); err != nil {
		log.Printf("stock minimum notify: %v", err)
	}
}

func trimQty(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

func activeLocation(tx *sqlx.Tx, id string) error {
	var active bool
	if err := tx.Get(&active, `SELECT active FROM "StockLocation" WHERE id = $1`, id); err != nil {
		return errors.New("الموقع غير موجود")
	}
	if !active {
		return errors.New("الموقع موقوف")
	}
	return nil
}

func oneStockRow(res sql.Result) error {
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الموقع غير موجود")
	}
	return nil
}

// stockErr يحوّل رسائل حراس القاعدة والقيود لنص يفهمه الموظف.
func stockErr(err error) error {
	if err == nil {
		return nil
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		switch {
		case pe.Code == "P0001":
			return errors.New(pe.Message)
		case pe.Code == "23505":
			return errors.New("يوجد موقع فعّال بهذا الاسم")
		case pe.Code == "23503":
			return errors.New("المادة أو الموقع أو الحجز أو الموظف غير موجود")
		case pe.Code == "23514":
			return errors.New("بيانات الحركة لا تطابق نوعها")
		}
	}
	return err
}
