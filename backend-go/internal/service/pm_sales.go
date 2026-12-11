package service

// ═══ 🏘️ مركز القيادة ← بيع الوحدات بالأقساط (12-10، المرحلة و من خطة المركز) ═══
//
// وحدات مشروعنا العقاري (PmProject) للبيع: حجز بعربون ومدة ← عقد بيع بسعر وخطة أقساط
// (بتاريخ، أو مربوطة بمرحلة إنشاء من جدول المشروع نفسه: «عند إكمال الهيكل» تستحق لمن المرحلة توصل 100%)
// ← سندات قبض ← تسليم. والعربون ينحسب من أول الأقساط تلقائياً.
// وحدة = حجز فعّال واحد وبيع فعّال واحد (UNIQUE جزئي بالقاعدة). ماكو حذف، فسخ وإلغاء بسبب. ماكو غرامات تأخير.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type PmSaleUnit struct {
	ID         string   `db:"id" json:"id"`
	Code       string   `db:"code" json:"code"`
	Block      *string  `db:"block" json:"block"`
	Floor      *int     `db:"floor" json:"floor"`
	Kind       string   `db:"kind" json:"kind"`
	Area       *float64 `db:"area" json:"area"`
	Rooms      *int     `db:"rooms" json:"rooms"`
	Facing     *string  `db:"facing" json:"facing"`
	BasePrice  float64  `db:"basePrice" json:"basePrice"`
	Notes      *string  `db:"notes" json:"notes"`
	Status     string   `db:"status" json:"status"` // available | reserved | sold | delivered
	ResID      *string  `db:"resId" json:"resId"`
	ResBuyer   *string  `db:"resBuyer" json:"resBuyer"`
	ResDeposit *float64 `db:"resDeposit" json:"resDeposit"`
	ResExpires *string  `db:"resExpires" json:"resExpires"`
	SaleID     *string  `db:"saleId" json:"saleId"`
	SaleBuyer  *string  `db:"saleBuyer" json:"saleBuyer"`
	SalePrice  *float64 `db:"salePrice" json:"salePrice"`
	OpenPunch  int      `db:"openPunch" json:"openPunch"` // نواقص مفتوحة على الوحدة بسجل الموقع
}

type PmSaleReceipt struct {
	ID         string     `db:"id" json:"id"`
	Amount     float64    `db:"amount" json:"amount"`
	PaidOn     string     `db:"paidOn" json:"paidOn"`
	Method     string     `db:"method" json:"method"`
	Note       *string    `db:"note" json:"note"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

type PmInstallment struct {
	ID           string          `db:"id" json:"id"`
	SaleID       string          `db:"saleId" json:"saleId"`
	Seq          int             `db:"seq" json:"seq"`
	Label        string          `db:"label" json:"label"`
	DueKind      string          `db:"dueKind" json:"dueKind"`
	DueDate      *string         `db:"dueDate" json:"dueDate"` // الفعلي: التاريخ، أو يوم إكمال المرحلة
	TaskID       *string         `db:"taskId" json:"taskId"`
	TaskName     *string         `db:"taskName" json:"taskName"`
	TaskProgress *int            `db:"taskProgress" json:"taskProgress"`
	Amount       float64         `db:"amount" json:"amount"`
	Paid         float64         `db:"paid" json:"paid"`
	LateDays     int             `db:"lateDays" json:"lateDays"`
	Receipts     []PmSaleReceipt `db:"-" json:"receipts"`
}

type PmSale struct {
	ID           string          `db:"id" json:"id"`
	Code         string          `db:"code" json:"code"`
	UnitID       string          `db:"unitId" json:"unitId"`
	UnitCode     string          `db:"unitCode" json:"unitCode"`
	BuyerName    string          `db:"buyerName" json:"buyerName"`
	BuyerPhone   *string         `db:"buyerPhone" json:"buyerPhone"`
	Price        float64         `db:"price" json:"price"`
	SaleDate     string          `db:"saleDate" json:"saleDate"`
	BrokerName   *string         `db:"brokerName" json:"brokerName"`
	BrokerPct    float64         `db:"brokerPct" json:"brokerPct"`
	Status       string          `db:"status" json:"status"`
	DeliveredOn  *string         `db:"deliveredOn" json:"deliveredOn"`
	DeliveryNote *string         `db:"deliveryNote" json:"deliveryNote"`
	CancelReason *string         `db:"cancelReason" json:"cancelReason"`
	Note         *string         `db:"note" json:"note"`
	Collected    float64         `db:"collected" json:"collected"`
	Overdue      float64         `db:"overdue" json:"overdue"`
	BrokerDuePct float64         `db:"brokerDuePct" json:"brokerDuePct"`
	BrokerPaidAt *time.Time      `db:"brokerPaidAt" json:"brokerPaidAt"`
	Commission   float64         `db:"-" json:"commission"`
	CommissionOK bool            `db:"-" json:"commissionDue"` // المقبوض وصل نسبة الاستحقاق والعمولة ما انصرفت
	Installments []PmInstallment `db:"-" json:"installments"`
	Transfers    []PmTransfer    `db:"-" json:"transfers"`
}

type PmTransfer struct {
	ID            string  `db:"id" json:"id"`
	SaleID        string  `db:"saleId" json:"saleId"`
	FromName      string  `db:"fromName" json:"fromName"`
	ToName        string  `db:"toName" json:"toName"`
	Fee           float64 `db:"fee" json:"fee"`
	TransferredOn string  `db:"transferredOn" json:"transferredOn"`
	Note          *string `db:"note" json:"note"`
	CreatedBy     string  `db:"createdByName" json:"createdByName"`
}

type PmReservation struct {
	ID         string  `db:"id" json:"id"`
	UnitID     string  `db:"unitId" json:"unitId"`
	UnitCode   string  `db:"unitCode" json:"unitCode"`
	BuyerName  string  `db:"buyerName" json:"buyerName"`
	BuyerPhone *string `db:"buyerPhone" json:"buyerPhone"`
	Deposit    float64 `db:"deposit" json:"deposit"`
	ExpiresOn  string  `db:"expiresOn" json:"expiresOn"`
	Status     string  `db:"status" json:"status"`
	CloseNote  *string `db:"closeNote" json:"closeNote"`
	Note       *string `db:"note" json:"note"`
	CreatedBy  string  `db:"createdByName" json:"createdByName"`
	CreatedAt  string  `db:"createdOn" json:"createdOn"`
}

type PmSalesDetail struct {
	Units        []PmSaleUnit       `json:"units"`
	Sales        []PmSale           `json:"sales"`
	Reservations []PmReservation    `json:"reservations"`
	Totals       map[string]float64 `json:"totals"`
}

// الاستحقاق الفعلي للقسط: تاريخه، أو يوم ما خلصت مرحلته (100%).
const pmInstDue = `CASE WHEN i."dueKind" = 'date' THEN i."dueDate" WHEN t.progress = 100 AND t."archivedAt" IS NULL THEN t."actualEnd" END`

const pmInstCols = `SELECT i.id, i."saleId", i.seq, i.label, i."dueKind", to_char(` + pmInstDue + `, 'YYYY-MM-DD') AS "dueDate", i."taskId", t.name AS "taskName", t.progress AS "taskProgress",
	i.amount::float8 AS amount, COALESCE((SELECT SUM(r.amount) FROM "PmSaleReceipt" r WHERE r."installmentId" = i.id AND r."voidedAt" IS NULL), 0)::float8 AS paid,
	GREATEST(0, $2::date - COALESCE(` + pmInstDue + `, $2::date))::int AS "lateDays"
	FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId" LEFT JOIN "PmTask" t ON t.id = i."taskId"`

// expireReservations الحجوزات اللي فات موعدها ترجع «منتهية» — تنكتب بنفس معاملة أي حجز/بيع جديد.
func expireReservations(tx *sqlx.Tx, today time.Time, actor string) error {
	_, err := tx.Exec(`UPDATE "PmReservation" SET status='expired', "closedAt"=now(), "closedById"=$2, "closeNote"='انتهت مدة الحجز'
		WHERE status='active' AND "expiresOn" < $1::date`, today, actor)
	return err
}

// Sales بيع وحدات مشروع: الوحدات بحالتها، والعقود بأقساطها وسنداتها، والحجوزات.
func (s *PmService) Sales(projectID string) (*PmSalesDetail, error) {
	today := s.Today()
	d := &PmSalesDetail{Units: []PmSaleUnit{}, Sales: []PmSale{}, Reservations: []PmReservation{}, Totals: map[string]float64{}}
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	if err := s.db.Select(&d.Units, `SELECT u.id, u.code, u.block, u.floor, u.kind, u.area::float8 AS area, u.rooms, u.facing, u."basePrice"::float8 AS "basePrice", u.notes,
		CASE WHEN s.id IS NOT NULL AND s."deliveredOn" IS NOT NULL THEN 'delivered' WHEN s.id IS NOT NULL THEN 'sold'
			WHEN r.id IS NOT NULL AND r."expiresOn" >= $2::date THEN 'reserved' ELSE 'available' END AS status,
		CASE WHEN r."expiresOn" >= $2::date THEN r.id END AS "resId", CASE WHEN r."expiresOn" >= $2::date THEN r."buyerName" END AS "resBuyer",
		CASE WHEN r."expiresOn" >= $2::date THEN r.deposit::float8 END AS "resDeposit", CASE WHEN r."expiresOn" >= $2::date THEN to_char(r."expiresOn", 'YYYY-MM-DD') END AS "resExpires",
		s.id AS "saleId", s."buyerName" AS "saleBuyer", s.price::float8 AS "salePrice",
		(SELECT COUNT(*) FROM "PmSiteItem" si WHERE si."unitId" = u.id AND si.kind = 'punch' AND si.status IN ('open', 'in_progress'))::int AS "openPunch"
		FROM "PmSaleUnit" u
		LEFT JOIN "PmReservation" r ON r."unitId" = u.id AND r.status = 'active'
		LEFT JOIN "PmSale" s ON s."unitId" = u.id AND s.status = 'active'
		WHERE u."projectId" = $1 AND u."archivedAt" IS NULL ORDER BY u.block NULLS LAST, u.floor NULLS LAST, u.code`, projectID, today); err != nil {
		return nil, err
	}
	if err := s.db.Select(&d.Sales, `SELECT s.id, s.code, s."unitId", u.code AS "unitCode", s."buyerName", s."buyerPhone", s.price::float8 AS price, to_char(s."saleDate", 'YYYY-MM-DD') AS "saleDate",
		s."brokerName", s."brokerPct"::float8 AS "brokerPct", s."brokerDuePct"::float8 AS "brokerDuePct", s."brokerPaidAt", s.status, to_char(s."deliveredOn", 'YYYY-MM-DD') AS "deliveredOn", s."deliveryNote", s."cancelReason", s.note,
		0::float8 AS collected, 0::float8 AS overdue
		FROM "PmSale" s JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE u."projectId" = $1 ORDER BY (s.status = 'active') DESC, s."saleDate" DESC`, projectID); err != nil {
		return nil, err
	}
	var insts []PmInstallment
	if err := s.db.Select(&insts, pmInstCols+` WHERE u."projectId" = $1 AND i."voidedAt" IS NULL ORDER BY i.seq`, projectID, today); err != nil {
		return nil, err
	}
	var recs []struct {
		PmSaleReceipt
		InstallmentID string `db:"installmentId"`
	}
	if err := s.db.Select(&recs, `SELECT r.id, r."installmentId", r.amount::float8 AS amount, to_char(r."paidOn", 'YYYY-MM-DD') AS "paidOn", r.method, r.note, e.name AS "createdByName", r."voidedAt", r."voidReason"
		FROM "PmSaleReceipt" r JOIN "PmSaleInstallment" i ON i.id = r."installmentId" JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId"
		JOIN "Employee" e ON e.id = r."createdById" WHERE u."projectId" = $1 ORDER BY r."paidOn", r."createdAt"`, projectID); err != nil {
		return nil, err
	}
	byInst := map[string][]PmSaleReceipt{}
	for _, r := range recs {
		byInst[r.InstallmentID] = append(byInst[r.InstallmentID], r.PmSaleReceipt)
	}
	var trs []PmTransfer
	if err := s.db.Select(&trs, `SELECT t.id, t."saleId", t."fromName", t."toName", t.fee::float8 AS fee, to_char(t."transferredOn", 'YYYY-MM-DD') AS "transferredOn", t.note, e.name AS "createdByName"
		FROM "PmSaleTransfer" t JOIN "PmSale" s ON s.id = t."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId" JOIN "Employee" e ON e.id = t."createdById"
		WHERE u."projectId" = $1 ORDER BY t."transferredOn", t."createdAt"`, projectID); err != nil {
		return nil, err
	}
	trBySale := map[string][]PmTransfer{}
	for _, tr := range trs {
		trBySale[tr.SaleID] = append(trBySale[tr.SaleID], tr)
	}
	bySale := map[string][]PmInstallment{}
	for _, i := range insts {
		i.Receipts = byInst[i.ID]
		if i.Receipts == nil {
			i.Receipts = []PmSaleReceipt{}
		}
		bySale[i.SaleID] = append(bySale[i.SaleID], i)
	}
	t := d.Totals
	for k := range d.Sales {
		sl := &d.Sales[k]
		sl.Installments = bySale[sl.ID]
		if sl.Installments == nil {
			sl.Installments = []PmInstallment{}
		}
		for _, i := range sl.Installments {
			sl.Collected += i.Paid
			if i.DueDate != nil && i.LateDays > 0 && i.Amount > i.Paid {
				sl.Overdue += i.Amount - i.Paid
			}
		}
		sl.Transfers = trBySale[sl.ID]
		if sl.Transfers == nil {
			sl.Transfers = []PmTransfer{}
		}
		sl.Commission = pmCommission(sl.Price, sl.BrokerPct)
		sl.CommissionOK = sl.Status == "active" && sl.Commission > 0 && sl.BrokerPaidAt == nil && sl.Collected >= sl.Price*sl.BrokerDuePct/100
		if sl.Status == "active" {
			t["salesValue"] += sl.Price
			t["collected"] += sl.Collected
			t["overdue"] += sl.Overdue
			t["remaining"] += sl.Price - sl.Collected
			t["commission"] += sl.Commission
			if sl.CommissionOK {
				t["commissionDue"] += sl.Commission
			}
		}
	}
	for _, u := range d.Units {
		t["units"]++
		t[u.Status]++
		if u.Status == "available" {
			t["availableValue"] += u.BasePrice
		}
	}
	if err := s.db.Select(&d.Reservations, `SELECT r.id, r."unitId", u.code AS "unitCode", r."buyerName", r."buyerPhone", r.deposit::float8 AS deposit, to_char(r."expiresOn", 'YYYY-MM-DD') AS "expiresOn",
		CASE WHEN r.status = 'active' AND r."expiresOn" < $2::date THEN 'expired' ELSE r.status END AS status, r."closeNote", r.note, e.name AS "createdByName", to_char(r."createdAt", 'YYYY-MM-DD') AS "createdOn"
		FROM "PmReservation" r JOIN "PmSaleUnit" u ON u.id = r."unitId" JOIN "Employee" e ON e.id = r."createdById"
		WHERE u."projectId" = $1 ORDER BY r."createdAt" DESC LIMIT 200`, projectID, today); err != nil {
		return nil, err
	}
	return d, nil
}

// SalesOverview كل المشاريع اللي بيها وحدات للبيع — للوحة العقارات.
type PmSalesRow struct {
	ProjectID string  `db:"projectId" json:"projectId"`
	Code      string  `db:"code" json:"code"`
	Name      string  `db:"name" json:"name"`
	Units     int     `db:"units" json:"units"`
	Sold      int     `db:"sold" json:"sold"`
	Reserved  int     `db:"reserved" json:"reserved"`
	Value     float64 `db:"value" json:"value"`
	Collected float64 `db:"collected" json:"collected"`
	Overdue   float64 `db:"overdue" json:"overdue"`
	Due30     float64 `db:"due30" json:"due30"`
}

func (s *PmService) SalesOverview() ([]PmSalesRow, error) {
	out := []PmSalesRow{}
	today := s.Today()
	err := s.db.Select(&out, `WITH inst AS (
			SELECT u."projectId", i.amount, `+pmInstDue+` AS due,
				COALESCE((SELECT SUM(r.amount) FROM "PmSaleReceipt" r WHERE r."installmentId" = i.id AND r."voidedAt" IS NULL), 0) AS paid
			FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" AND s.status = 'active' JOIN "PmSaleUnit" u ON u.id = s."unitId"
			LEFT JOIN "PmTask" t ON t.id = i."taskId" WHERE i."voidedAt" IS NULL)
		SELECT p.id AS "projectId", p.code, p.name,
			(SELECT COUNT(*) FROM "PmSaleUnit" u WHERE u."projectId" = p.id AND u."archivedAt" IS NULL)::int AS units,
			(SELECT COUNT(*) FROM "PmSale" s JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE u."projectId" = p.id AND s.status = 'active')::int AS sold,
			(SELECT COUNT(*) FROM "PmReservation" r JOIN "PmSaleUnit" u ON u.id = r."unitId" WHERE u."projectId" = p.id AND r.status = 'active' AND r."expiresOn" >= $1::date)::int AS reserved,
			COALESCE((SELECT SUM(s.price) FROM "PmSale" s JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE u."projectId" = p.id AND s.status = 'active'), 0)::float8 AS value,
			COALESCE((SELECT SUM(paid) FROM inst WHERE inst."projectId" = p.id), 0)::float8 AS collected,
			COALESCE((SELECT SUM(amount - paid) FROM inst WHERE inst."projectId" = p.id AND due < $1::date), 0)::float8 AS overdue,
			COALESCE((SELECT SUM(amount - paid) FROM inst WHERE inst."projectId" = p.id AND due BETWEEN $1::date AND $1::date + 30), 0)::float8 AS due30
		FROM "PmProject" p WHERE p."archivedAt" IS NULL AND EXISTS (SELECT 1 FROM "PmSaleUnit" u WHERE u."projectId" = p.id AND u."archivedAt" IS NULL)
		ORDER BY p.code`, today)
	return out, err
}

// ═══ الوحدات ═══

type PmSaleUnitInput struct {
	Code      string   `json:"code"`
	Block     *string  `json:"block"`
	Floor     *int     `json:"floor"`
	Kind      string   `json:"kind"`
	Area      *float64 `json:"area"`
	Rooms     *int     `json:"rooms"`
	Facing    *string  `json:"facing"`
	BasePrice float64  `json:"basePrice"`
	Notes     *string  `json:"notes"`
}

func (in *PmSaleUnitInput) check() error {
	in.Code, in.Block, in.Facing, in.Notes = strings.TrimSpace(in.Code), trim(in.Block), trim(in.Facing), trim(in.Notes)
	in.BasePrice = float64(int64(in.BasePrice))
	switch {
	case runes(in.Code) < 1 || runes(in.Code) > 30:
		return PmUserErr("رقم الوحدة")
	case !oneOf(in.Kind, "apartment", "house", "villa", "shop", "office", "land", "other"):
		return PmUserErr("نوع الوحدة")
	case in.BasePrice < 1 || in.BasePrice > 1e13:
		return PmUserErr("السعر الأساسي")
	case in.Area != nil && (*in.Area <= 0 || *in.Area > 1e7):
		return PmUserErr("المساحة غير صحيحة")
	case in.Rooms != nil && (*in.Rooms < 0 || *in.Rooms > 100):
		return PmUserErr("عدد الغرف غير صحيح")
	case in.Floor != nil && (*in.Floor < -5 || *in.Floor > 200):
		return PmUserErr("الطابق غير صحيح")
	}
	return nil
}

func (s *PmService) AddSaleUnit(actor, projectID string, in PmSaleUnitInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.tx(projectID, actor, "unit.add", in.Code+" · "+pmMoney(in.BasePrice), func(tx *sqlx.Tx) error {
		err := tx.Get(&id, `INSERT INTO "PmSaleUnit" ("projectId", code, block, floor, kind, area, rooms, facing, "basePrice", notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			projectID, in.Code, in.Block, in.Floor, in.Kind, in.Area, in.Rooms, in.Facing, in.BasePrice, in.Notes)
		return dupErr(err, "رقم الوحدة موجود في المشروع")
	})
	return id, err
}

func (s *PmService) UpdateSaleUnit(actor, id string, in PmSaleUnitInput) error {
	if err := in.check(); err != nil {
		return err
	}
	pid, err := s.projectOf("PmSaleUnit", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "unit.update", in.Code+" · "+pmMoney(in.BasePrice), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSaleUnit" SET code=$2, block=$3, floor=$4, kind=$5, area=$6, rooms=$7, facing=$8, "basePrice"=$9, notes=$10, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`,
			id, in.Code, in.Block, in.Floor, in.Kind, in.Area, in.Rooms, in.Facing, in.BasePrice, in.Notes)
		if err != nil {
			return dupErr(err, "رقم الوحدة موجود في المشروع")
		}
		return mustOne(r)
	})
}

func (s *PmService) ArchiveSaleUnit(actor, id, reason string) error {
	var busy int
	if err := s.db.Get(&busy, `SELECT (SELECT COUNT(*) FROM "PmSale" WHERE "unitId"=$1 AND status='active') + (SELECT COUNT(*) FROM "PmReservation" WHERE "unitId"=$1 AND status='active' AND "expiresOn" >= $2::date)`,
		id, s.Today()); err != nil {
		return err
	}
	if busy > 0 {
		return PmUserErr("الوحدة محجوزة أو مبيعة — لا يمكن إزالتها")
	}
	return s.archiveRow(actor, "PmSaleUnit", "unit.archive", id, reason)
}

// ═══ الحجز ═══

type PmReserveInput struct {
	BuyerName  string  `json:"buyerName"`
	BuyerPhone *string `json:"buyerPhone"`
	Deposit    float64 `json:"deposit"`
	ExpiresOn  string  `json:"expiresOn"`
	Note       *string `json:"note"`
}

func (s *PmService) unitLock(tx *sqlx.Tx, unitID string, today time.Time, actor string) (code string, err error) {
	if err = expireReservations(tx, today, actor); err != nil {
		return
	}
	if err = tx.Get(&code, `SELECT code FROM "PmSaleUnit" WHERE id=$1 AND "archivedAt" IS NULL FOR UPDATE`, unitID); err != nil {
		return "", ErrPmNotFound
	}
	var sold int
	if err = tx.Get(&sold, `SELECT COUNT(*) FROM "PmSale" WHERE "unitId"=$1 AND status='active'`, unitID); err != nil {
		return
	}
	if sold > 0 {
		return "", PmUserErr("الوحدة " + code + " مبيعة")
	}
	return code, nil
}

func (s *PmService) Reserve(actor, unitID string, in PmReserveInput) (string, error) {
	in.BuyerName, in.BuyerPhone, in.Note = strings.TrimSpace(in.BuyerName), trim(in.BuyerPhone), trim(in.Note)
	in.Deposit = float64(int64(in.Deposit))
	today := s.Today()
	ex, err := pdate(&in.ExpiresOn, "نهاية الحجز")
	switch {
	case err != nil:
		return "", err
	case ex == nil || ex.Before(today):
		return "", PmUserErr("يجب أن تكون نهاية الحجز اليوم أو بعده")
	case ex.Sub(today) > 180*24*time.Hour:
		return "", PmUserErr("أطول حجز 6 أشهر")
	case runes(in.BuyerName) < 2 || runes(in.BuyerName) > 200:
		return "", PmUserErr("اسم الحاجز")
	case in.Deposit < 0 || in.Deposit > 1e13:
		return "", PmUserErr("العربون")
	}
	pid, err := s.projectOf("PmSaleUnit", unitID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "reservation.add", fmt.Sprintf("%s · عربون %s حتى %s", in.BuyerName, pmMoney(in.Deposit), in.ExpiresOn), func(tx *sqlx.Tx) error {
		code, err := s.unitLock(tx, unitID, today, actor)
		if err != nil {
			return err
		}
		var res int
		if err := tx.Get(&res, `SELECT COUNT(*) FROM "PmReservation" WHERE "unitId"=$1 AND status='active'`, unitID); err != nil {
			return err
		}
		if res > 0 {
			return PmUserErr("الوحدة " + code + " محجوزة")
		}
		return tx.Get(&id, `INSERT INTO "PmReservation" ("unitId", "buyerName", "buyerPhone", deposit, "expiresOn", note, "createdById") VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			unitID, in.BuyerName, in.BuyerPhone, in.Deposit, ex, in.Note, actor)
	})
	return id, err
}

func (s *PmService) CancelReservation(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("اكتب سبب إلغاء الحجز (وما حصل للعربون)")
	}
	var pid string
	if err := s.db.Get(&pid, `SELECT u."projectId" FROM "PmReservation" r JOIN "PmSaleUnit" u ON u.id = r."unitId" WHERE r.id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	return s.tx(pid, actor, "reservation.cancel", note, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmReservation" SET status='cancelled', "closedAt"=now(), "closedById"=$2, "closeNote"=$3 WHERE id=$1 AND status='active'`, id, actor, note)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("الحجز غير فعّال")
		}
		return nil
	})
}

// ═══ البيع ═══

type PmPlanRow struct {
	Label   string  `json:"label"`
	DueKind string  `json:"dueKind"`
	DueDate *string `json:"dueDate"`
	TaskID  *string `json:"taskId"`
	Amount  float64 `json:"amount"`
}

type PmSaleInput struct {
	BuyerName  string      `json:"buyerName"`
	BuyerPhone *string     `json:"buyerPhone"`
	CustomerID *string     `json:"customerId"`
	Price      float64     `json:"price"`
	SaleDate   string      `json:"saleDate"`
	BrokerName *string     `json:"brokerName"`
	BrokerPct  float64     `json:"brokerPct"`
	BrokerDue  *float64    `json:"brokerDuePct"` // العمولة تستحق لمن المقبوض يوصل هالنسبة من السعر (افتراضي 30%)
	Note       *string     `json:"note"`
	Plan       []PmPlanRow `json:"plan"`
}

// CreateSale عقد بيع بخطة أقساط مجموعها = السعر. الحجز الفعّال (إن وجد) يتحوّل، وعربونه ينحسب من أول الأقساط.
func (s *PmService) CreateSale(actor, unitID string, in PmSaleInput) (string, error) {
	in.BuyerName, in.BuyerPhone, in.CustomerID, in.BrokerName, in.Note = strings.TrimSpace(in.BuyerName), trim(in.BuyerPhone), trim(in.CustomerID), trim(in.BrokerName), trim(in.Note)
	in.Price = float64(int64(in.Price))
	today := s.Today()
	sd, err := pdate(&in.SaleDate, "تاريخ البيع")
	switch {
	case err != nil:
		return "", err
	case sd == nil || sd.After(today):
		return "", PmUserErr("تاريخ البيع اليوم أو قبله")
	case runes(in.BuyerName) < 2 || runes(in.BuyerName) > 200:
		return "", PmUserErr("اسم المشتري")
	case in.Price < 1 || in.Price > 1e13:
		return "", PmUserErr("سعر البيع")
	case in.BrokerPct < 0 || in.BrokerPct > 10:
		return "", PmUserErr("عمولة الوسيط من 0 إلى 10%")
	case in.BrokerPct > 0 && in.BrokerName == nil:
		return "", PmUserErr("اكتب اسم الوسيط")
	case len(in.Plan) == 0 || len(in.Plan) > 240:
		return "", PmUserErr("خطة الدفع: قسط واحد على الأقل")
	case in.BrokerDue != nil && (*in.BrokerDue < 0 || *in.BrokerDue > 100):
		return "", PmUserErr("نسبة استحقاق العمولة من 0 إلى 100")
	}
	brokerDue := 30.0
	if in.BrokerDue != nil {
		brokerDue = *in.BrokerDue
	}
	var sum float64
	dates := make([]*time.Time, len(in.Plan))
	for i := range in.Plan {
		p := &in.Plan[i]
		p.Label, p.Amount, p.TaskID = strings.TrimSpace(p.Label), float64(int64(p.Amount)), trim(p.TaskID)
		if runes(p.Label) < 2 {
			p.Label = fmt.Sprintf("القسط %d", i+1)
		}
		if runes(p.Label) > 120 {
			return "", PmUserErr("اسم القسط طويل")
		}
		if p.Amount < 1 {
			return "", PmUserErr(fmt.Sprintf("يجب أن يكون مبلغ «%s» أكبر من صفر", p.Label))
		}
		switch p.DueKind {
		case "date":
			d, err := pdate(p.DueDate, p.Label)
			if err != nil {
				return "", err
			}
			if d == nil {
				return "", PmUserErr("«" + p.Label + "» يحتاج تاريخ")
			}
			dates[i], p.TaskID = d, nil
		case "milestone":
			if p.TaskID == nil {
				return "", PmUserErr("«" + p.Label + "» يحتاج مرحلة من جدول المشروع")
			}
		default:
			return "", PmUserErr("نوع الاستحقاق: تاريخ أو مرحلة")
		}
		sum += p.Amount
	}
	if sum != in.Price {
		return "", PmUserErr(fmt.Sprintf("يجب أن يساوي مجموع الأقساط %s السعر %s", pmMoney(sum), pmMoney(in.Price)))
	}
	pid, err := s.projectOf("PmSaleUnit", unitID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "sale.add", fmt.Sprintf("%s · %s", in.BuyerName, pmMoney(in.Price)), func(tx *sqlx.Tx) error {
		if _, err := s.unitLock(tx, unitID, today, actor); err != nil {
			return err
		}
		for _, p := range in.Plan {
			if p.TaskID != nil {
				var ok bool
				if err := tx.Get(&ok, `SELECT true FROM "PmTask" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *p.TaskID, pid); err != nil {
					return PmUserErr("المرحلة ليست من جدول هذا المشروع")
				}
			}
		}
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmSale.code'))`); err != nil {
			return err
		}
		var n int
		if err := tx.Get(&n, `SELECT COALESCE(MAX(substring(code from 6)::int), 0) + 1 FROM "PmSale" WHERE code ~ '^SALE-[0-9]+$'`); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "PmSale" ("unitId", code, "buyerName", "buyerPhone", "customerId", price, "saleDate", "brokerName", "brokerPct", "brokerDuePct", note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
			unitID, fmt.Sprintf("SALE-%04d", n), in.BuyerName, in.BuyerPhone, in.CustomerID, in.Price, sd, in.BrokerName, in.BrokerPct, brokerDue, in.Note, actor); err != nil {
			return fkErr(err)
		}
		instIDs := make([]string, len(in.Plan))
		for i, p := range in.Plan {
			if err := tx.Get(&instIDs[i], `INSERT INTO "PmSaleInstallment" ("saleId", seq, label, "dueKind", "dueDate", "taskId", amount) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
				id, i+1, p.Label, p.DueKind, dates[i], p.TaskID, p.Amount); err != nil {
				return err
			}
		}
		// الحجز الفعّال يتحوّل، وعربونه سند قبض على أول الأقساط بالترتيب.
		var res struct {
			ID      string    `db:"id"`
			Deposit float64   `db:"deposit"`
			On      time.Time `db:"on"`
		}
		err := tx.Get(&res, `SELECT id, deposit::float8 AS deposit, "createdAt"::date AS "on" FROM "PmReservation" WHERE "unitId"=$1 AND status='active' FOR UPDATE`, unitID)
		if err == nil {
			if _, err := tx.Exec(`UPDATE "PmReservation" SET status='converted', "closedAt"=now(), "closedById"=$2, "closeNote"=$3 WHERE id=$1`, res.ID, actor, "تحوّل لبيع"); err != nil {
				return err
			}
			left := res.Deposit
			for i, p := range in.Plan {
				if left <= 0 {
					break
				}
				amt := p.Amount
				if amt > left {
					amt = left
				}
				if _, err := tx.Exec(`INSERT INTO "PmSaleReceipt" ("installmentId", amount, "paidOn", method, note, "createdById") VALUES ($1,$2,$3,'cash','عربون الحجز',$4)`,
					instIDs[i], amt, res.On, actor); err != nil {
					return err
				}
				left -= amt
			}
		}
		return nil
	})
	return id, err
}

func (s *PmService) saleProject(table, id string) (string, error) {
	q := map[string]string{
		"PmSale":            `SELECT u."projectId" FROM "PmSale" s JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE s.id=$1`,
		"PmSaleInstallment": `SELECT u."projectId" FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE i.id=$1`,
		"PmSaleReceipt":     `SELECT u."projectId" FROM "PmSaleReceipt" r JOIN "PmSaleInstallment" i ON i.id = r."installmentId" JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId" WHERE r.id=$1`,
	}[table]
	var pid string
	if err := s.db.Get(&pid, q, id); err != nil {
		return "", ErrPmNotFound
	}
	return pid, nil
}

type PmReceiptInput struct {
	Amount float64 `json:"amount"`
	PaidOn string  `json:"paidOn"`
	Method string  `json:"method"`
	Note   *string `json:"note"`
}

// PayInstallment سند قبض على قسط — ما يزيد على الباقي منه.
func (s *PmService) PayInstallment(actor, instID string, in PmReceiptInput) (string, error) {
	in.Amount, in.Note = float64(int64(in.Amount)), trim(in.Note)
	if in.Method == "" {
		in.Method = "cash"
	}
	d, err := pdate(&in.PaidOn, "تاريخ القبض")
	switch {
	case err != nil:
		return "", err
	case d == nil || d.After(s.Today()):
		return "", PmUserErr("تاريخ القبض اليوم أو قبله")
	case !oneOf(in.Method, "cash", "transfer", "cheque"):
		return "", PmUserErr("طريقة الدفع")
	case in.Amount < 1:
		return "", PmUserErr("المبلغ")
	}
	pid, err := s.saleProject("PmSaleInstallment", instID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "receipt.add", pmMoney(in.Amount), func(tx *sqlx.Tx) error {
		var i struct {
			Amount float64 `db:"amount"`
			Paid   float64 `db:"paid"`
			Status string  `db:"status"`
			Label  string  `db:"label"`
		}
		if err := tx.Get(&i, `SELECT i.amount::float8 AS amount, i.label, s.status,
			COALESCE((SELECT SUM(amount) FROM "PmSaleReceipt" WHERE "installmentId"=i.id AND "voidedAt" IS NULL), 0)::float8 AS paid
			FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" WHERE i.id=$1 AND i."voidedAt" IS NULL FOR UPDATE OF i`, instID); err != nil {
			return ErrPmNotFound
		}
		if i.Status != "active" {
			return PmUserErr("عقد البيع مفسوخ")
		}
		if in.Amount > i.Amount-i.Paid {
			return PmUserErr(fmt.Sprintf("الباقي من «%s» %s فقط", i.Label, pmMoney(i.Amount-i.Paid)))
		}
		return tx.Get(&id, `INSERT INTO "PmSaleReceipt" ("installmentId", amount, "paidOn", method, note, "createdById") VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			instID, in.Amount, d, in.Method, in.Note, actor)
	})
	return id, err
}

func (s *PmService) VoidReceipt(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.saleProject("PmSaleReceipt", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "receipt.void", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSaleReceipt" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// DeliverSale تسليم الوحدة للمشتري (محضر استلام بملاحظة).
func (s *PmService) DeliverSale(actor, id, on, note string) error {
	note = strings.TrimSpace(note)
	d, err := pdate(&on, "تاريخ التسليم")
	switch {
	case err != nil:
		return err
	case d == nil || d.After(s.Today()):
		return PmUserErr("تاريخ التسليم اليوم أو قبله")
	case runes(note) < 3:
		return PmUserErr("اكتب ملاحظة الاستلام (النواقص إن وجدت)")
	}
	pid, err := s.saleProject("PmSale", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "sale.deliver", on+" · "+note, func(tx *sqlx.Tx) error {
		var st string
		var sd time.Time
		var del *time.Time
		if err := tx.QueryRow(`SELECT status, "saleDate", "deliveredOn" FROM "PmSale" WHERE id=$1 FOR UPDATE`, id).Scan(&st, &sd, &del); err != nil {
			return ErrPmNotFound
		}
		if st != "active" {
			return PmUserErr("العقد مفسوخ")
		}
		if del != nil {
			return PmUserErr("الوحدة مسلّمة من قبل")
		}
		if d.Before(sd) {
			return PmUserErr("التسليم قبل تاريخ البيع")
		}
		var critical int
		if err := tx.Get(&critical, `SELECT COUNT(*) FROM "PmSiteItem" si JOIN "PmSale" s ON s."unitId" = si."unitId"
			WHERE s.id=$1 AND si.kind='punch' AND si.severity='critical' AND si.status IN ('open', 'in_progress')`, id); err != nil {
			return err
		}
		if critical > 0 {
			return PmUserErr(fmt.Sprintf("على الوحدة %d نقص حرج مفتوح في سجل الموقع — أغلقه قبل التسليم", critical))
		}
		_, err := tx.Exec(`UPDATE "PmSale" SET "deliveredOn"=$2, "deliveryNote"=$3, "updatedAt"=now() WHERE id=$1`, id, d, note)
		return err
	})
}

// CancelSale فسخ العقد بسبب — الوحدة ترجع متاحة، والسندات تبقى بالسجل (الإرجاع للمشتري يتسجل برا).
func (s *PmService) CancelSale(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الفسخ")
	}
	pid, err := s.saleProject("PmSale", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "sale.cancel", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSale" SET status='cancelled', "cancelledAt"=now(), "cancelledById"=$2, "cancelReason"=$3, "updatedAt"=now()
			WHERE id=$1 AND status='active' AND "deliveredOn" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("العقد مفسوخ أو الوحدة مسلّمة")
		}
		return nil
	})
}
