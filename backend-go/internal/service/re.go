package service

// ═══ 🏢 مركز القيادة ← إدارة عقارات الغير (12-10، المرحلة ز من خطة المركز) ═══
//
// الشركة تدير عقارات لمالكيها: تأجّر الوحدات، تحصّل الإيجار، تصرف على الصيانة، وتسلّم المالك
// صافيه بعد أتعاب الإدارة. كل رقم بالكشف يطلع من الحركات نفسها — ماكو رقم ينكتب مرتين:
//   المحصّل (دفعات المستأجرين، بلا التأمين) − الأتعاب (نسبة من المحصّل) − مصاريف المالك = صافي المالك
//   رصيد المالك = كل صافي − كل المسلّم له.
// الحارس بالراوتر (توكن مركز القيادة بس)، والخدمة الطريق الوحيد للكتابة، وكل حركة تنسجل بـReEvent.
// ماكو حذف — إلغاء بسبب، وإنهاء العقد بملاحظة. وماكو غرامات تأخير تلقائية (قاعدة ع): التأخير تنبيه بس.

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

type ReService struct {
	db  *sqlx.DB
	now func() time.Time
}

func NewReService(db *sqlx.DB) *ReService { return &ReService{db: db, now: time.Now} }

func (s *ReService) Today() time.Time {
	t := s.now().In(baghdad)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ═══ الأنواع ═══

type ReProperty struct {
	ID         string    `db:"id" json:"id"`
	Code       string    `db:"code" json:"code"`
	Name       string    `db:"name" json:"name"`
	Kind       string    `db:"kind" json:"kind"`
	OwnerName  string    `db:"ownerName" json:"ownerName"`
	OwnerPhone *string   `db:"ownerPhone" json:"ownerPhone"`
	CustomerID *string   `db:"customerId" json:"customerId"`
	Address    *string   `db:"address" json:"address"`
	MgmtFeePct float64   `db:"mgmtFeePct" json:"mgmtFeePct"`
	Notes      *string   `db:"notes" json:"notes"`
	CreatedAt  time.Time `db:"createdAt" json:"createdAt"`
	// محسوبة
	Units      int     `db:"units" json:"units"`
	Occupied   int     `db:"occupied" json:"occupied"`
	RentRoll   float64 `db:"rentRoll" json:"rentRoll"`
	Overdue    float64 `db:"overdue" json:"overdue"`
	OwnerOwed  float64 `db:"ownerOwed" json:"ownerOwed"`
	EndingSoon int     `db:"endingSoon" json:"endingSoon"`
}

type ReUnit struct {
	ID         string   `db:"id" json:"id"`
	Code       string   `db:"code" json:"code"`
	Kind       string   `db:"kind" json:"kind"`
	Area       *float64 `db:"area" json:"area"`
	Rooms      *int     `db:"rooms" json:"rooms"`
	AskingRent float64  `db:"askingRent" json:"askingRent"`
	Notes      *string  `db:"notes" json:"notes"`
	LeaseID    *string  `db:"leaseId" json:"leaseId"`
	Tenant     *string  `db:"tenantName" json:"tenantName"`
	Rent       *float64 `db:"monthlyRent" json:"monthlyRent"`
	LeaseEnd   *string  `db:"leaseEnd" json:"leaseEnd"`
	Overdue    float64  `db:"overdue" json:"overdue"`
}

type ReLease struct {
	ID              string  `db:"id" json:"id"`
	Code            string  `db:"code" json:"code"`
	UnitID          string  `db:"unitId" json:"unitId"`
	UnitCode        string  `db:"unitCode" json:"unitCode"`
	TenantName      string  `db:"tenantName" json:"tenantName"`
	TenantPhone     *string `db:"tenantPhone" json:"tenantPhone"`
	StartDate       string  `db:"startDate" json:"startDate"`
	EndDate         string  `db:"endDate" json:"endDate"`
	MonthlyRent     float64 `db:"monthlyRent" json:"monthlyRent"`
	CycleMonths     int     `db:"cycleMonths" json:"cycleMonths"`
	Deposit         float64 `db:"deposit" json:"deposit"`
	DepositPaid     float64 `db:"depositPaid" json:"depositPaid"`
	DepositRefunded float64 `db:"depositRefunded" json:"depositRefunded"`
	Status          string  `db:"status" json:"status"`
	EndedOn         *string `db:"endedOn" json:"endedOn"`
	EndNote         *string `db:"endNote" json:"endNote"`
	Notes           *string `db:"notes" json:"notes"`
	Billed          float64 `db:"billed" json:"billed"`
	Paid            float64 `db:"paid" json:"paid"`
	Overdue         float64 `db:"overdue" json:"overdue"`
	DaysLeft        int     `db:"daysLeft" json:"daysLeft"`
}

type ReCharge struct {
	ID         string     `db:"id" json:"id"`
	LeaseID    string     `db:"leaseId" json:"leaseId"`
	LeaseCode  string     `db:"leaseCode" json:"leaseCode"`
	UnitCode   string     `db:"unitCode" json:"unitCode"`
	Tenant     string     `db:"tenantName" json:"tenantName"`
	Kind       string     `db:"kind" json:"kind"`
	PeriodFrom *string    `db:"periodFrom" json:"periodFrom"`
	PeriodTo   *string    `db:"periodTo" json:"periodTo"`
	DueDate    string     `db:"dueDate" json:"dueDate"`
	Amount     float64    `db:"amount" json:"amount"`
	Paid       float64    `db:"paid" json:"paid"`
	Note       *string    `db:"note" json:"note"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
	LateDays   int        `db:"lateDays" json:"lateDays"`
}

type RePayment struct {
	ID         string     `db:"id" json:"id"`
	ChargeID   string     `db:"chargeId" json:"chargeId"`
	Amount     float64    `db:"amount" json:"amount"`
	PaidOn     string     `db:"paidOn" json:"paidOn"`
	Method     string     `db:"method" json:"method"`
	Note       *string    `db:"note" json:"note"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
	Kind       string     `db:"kind" json:"kind"`
	Tenant     string     `db:"tenantName" json:"tenantName"`
	UnitCode   string     `db:"unitCode" json:"unitCode"`
}

type ReExpense struct {
	ID          string     `db:"id" json:"id"`
	UnitID      *string    `db:"unitId" json:"unitId"`
	UnitCode    *string    `db:"unitCode" json:"unitCode"`
	SpentOn     string     `db:"spentOn" json:"spentOn"`
	Category    string     `db:"category" json:"category"`
	Description string     `db:"description" json:"description"`
	Amount      float64    `db:"amount" json:"amount"`
	ChargeTo    string     `db:"chargeTo" json:"chargeTo"`
	Vendor      *string    `db:"vendor" json:"vendor"`
	CreatedBy   string     `db:"createdByName" json:"createdByName"`
	VoidedAt    *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason  *string    `db:"voidReason" json:"voidReason"`
}

type RePayout struct {
	ID         string     `db:"id" json:"id"`
	Amount     float64    `db:"amount" json:"amount"`
	PaidOn     string     `db:"paidOn" json:"paidOn"`
	Method     string     `db:"method" json:"method"`
	Note       *string    `db:"note" json:"note"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

// ReStatement كشف المالك لفترة.
type ReStatement struct {
	From          string      `json:"from"`
	To            string      `json:"to"`
	Collected     float64     `json:"collected"`
	FeePct        float64     `json:"feePct"`
	Fee           float64     `json:"fee"`
	OwnerExpenses float64     `json:"ownerExpenses"`
	Net           float64     `json:"net"`
	PaidOut       float64     `json:"paidOut"`
	Balance       float64     `json:"balance"` // رصيد المالك لحد نهاية الفترة (كل الصافي − كل المسلّم)
	Payments      []RePayment `json:"payments"`
	Expenses      []ReExpense `json:"expenses"`
	Payouts       []RePayout  `json:"payouts"`
}

type ReAlert struct {
	PropertyID string `json:"propertyId"`
	Property   string `json:"property"`
	Level      string `json:"level"`
	Text       string `json:"text"`
}

type ReOverview struct {
	Properties []ReProperty       `json:"properties"`
	Totals     map[string]float64 `json:"totals"`
	Alerts     []ReAlert          `json:"alerts"`
	DueSoon    []ReCharge         `json:"dueSoon"`
	Today      string             `json:"today"`
}

type ReDetail struct {
	Property  ReProperty  `json:"property"`
	Units     []ReUnit    `json:"units"`
	Leases    []ReLease   `json:"leases"`
	Charges   []ReCharge  `json:"charges"`
	Expenses  []ReExpense `json:"expenses"`
	Payouts   []RePayout  `json:"payouts"`
	Events    []PmEvent   `json:"events"`
	Statement ReStatement `json:"statement"`
	Today     string      `json:"today"`
	Tickets   []ReTicket  `json:"tickets"` // طلبات الصيانة (re_ticket.go)
}

// ═══ القراءة ═══

// المدفوع لكل مطالبة (بلا الملغى)
const reChargeCols = `SELECT c.id, c."leaseId", l.code AS "leaseCode", u.code AS "unitCode", l."tenantName", c.kind,
	to_char(c."periodFrom", 'YYYY-MM-DD') AS "periodFrom", to_char(c."periodTo", 'YYYY-MM-DD') AS "periodTo", to_char(c."dueDate", 'YYYY-MM-DD') AS "dueDate",
	c.amount::float8 AS amount, COALESCE(p.paid, 0)::float8 AS paid, c.note, c."voidedAt", c."voidReason",
	GREATEST(0, $2::date - c."dueDate")::int AS "lateDays"
	FROM "ReCharge" c JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId"
	LEFT JOIN LATERAL (SELECT SUM(amount) AS paid FROM "RePayment" WHERE "chargeId" = c.id AND "voidedAt" IS NULL) p ON true`

// propStats أرقام كل عقار — بنفس الاستعلام للقائمة والتفاصيل.
const rePropCols = `SELECT r.id, r.code, r.name, r.kind, r."ownerName", r."ownerPhone", r."customerId", r.address, r."mgmtFeePct"::float8 AS "mgmtFeePct", r.notes, r."createdAt",
	(SELECT COUNT(*) FROM "ReUnit" u WHERE u."propertyId" = r.id AND u."archivedAt" IS NULL)::int AS units,
	(SELECT COUNT(*) FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId" WHERE u."propertyId" = r.id AND l.status = 'active')::int AS occupied,
	COALESCE((SELECT SUM(l."monthlyRent") FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId" WHERE u."propertyId" = r.id AND l.status = 'active'), 0)::float8 AS "rentRoll",
	COALESCE((SELECT SUM(c.amount - COALESCE((SELECT SUM(p.amount) FROM "RePayment" p WHERE p."chargeId" = c.id AND p."voidedAt" IS NULL), 0))
		FROM "ReCharge" c JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId"
		WHERE u."propertyId" = r.id AND c."voidedAt" IS NULL AND c."dueDate" < $1::date), 0)::float8 AS overdue,
	(SELECT COUNT(*) FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId" WHERE u."propertyId" = r.id AND l.status = 'active' AND l."endDate" <= $1::date + 60)::int AS "endingSoon",
	0::float8 AS "ownerOwed"
	FROM "ReProperty" r`

// ownerTotals صافي المالك والمسلّم له لحد تاريخ (شامل).
func (s *ReService) ownerTotals(q sqlx.Queryer, pid string, feePct float64, from, to time.Time) (collected, ownerExp, paidOut float64, err error) {
	if err = sqlx.Get(q, &collected, `SELECT COALESCE(SUM(p.amount), 0)::float8 FROM "RePayment" p
		JOIN "ReCharge" c ON c.id = p."chargeId" JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId"
		WHERE u."propertyId" = $1 AND p."voidedAt" IS NULL AND c.kind <> 'deposit' AND p."paidOn" BETWEEN $2 AND $3`, pid, from, to); err != nil {
		return
	}
	if err = sqlx.Get(q, &ownerExp, `SELECT COALESCE(SUM(amount), 0)::float8 FROM "ReExpense"
		WHERE "propertyId" = $1 AND "voidedAt" IS NULL AND "chargeTo" = 'owner' AND "spentOn" BETWEEN $2 AND $3`, pid, from, to); err != nil {
		return
	}
	err = sqlx.Get(q, &paidOut, `SELECT COALESCE(SUM(amount), 0)::float8 FROM "RePayout" WHERE "propertyId" = $1 AND "voidedAt" IS NULL AND "paidOn" BETWEEN $2 AND $3`, pid, from, to)
	return
}

func reFee(collected, pct float64) float64 { return float64(int64(collected*pct/100 + 0.5)) }

var reEpoch = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

func (s *ReService) ownerBalance(q sqlx.Queryer, pid string, feePct float64, upTo time.Time) (float64, error) {
	c, e, p, err := s.ownerTotals(q, pid, feePct, reEpoch, upTo)
	if err != nil {
		return 0, err
	}
	return c - reFee(c, feePct) - e - p, nil
}

// Statement كشف المالك لفترة [from, to].
func (s *ReService) Statement(pid, fromS, toS string) (*ReStatement, error) {
	today := s.Today()
	from := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, -1)
	if fromS != "" || toS != "" {
		f, err := pdate(&fromS, "من")
		if err != nil || f == nil {
			return nil, PmUserErr("حدد بداية الكشف")
		}
		t, err := pdate(&toS, "إلى")
		if err != nil || t == nil {
			return nil, PmUserErr("حدد نهاية الكشف")
		}
		if t.Before(*f) || t.Sub(*f) > 3*366*24*time.Hour {
			return nil, PmUserErr("الفترة خاطئة (3 سنوات كحد أقصى)")
		}
		from, to = *f, *t
	}
	var fee float64
	if err := s.db.Get(&fee, `SELECT "mgmtFeePct"::float8 FROM "ReProperty" WHERE id = $1 AND "archivedAt" IS NULL`, pid); err != nil {
		return nil, ErrPmNotFound
	}
	return s.statement(s.db, pid, fee, from, to)
}

func (s *ReService) statement(q sqlx.Queryer, pid string, feePct float64, from, to time.Time) (*ReStatement, error) {
	st := &ReStatement{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), FeePct: feePct, Payments: []RePayment{}, Expenses: []ReExpense{}, Payouts: []RePayout{}}
	var err error
	if st.Collected, st.OwnerExpenses, st.PaidOut, err = s.ownerTotals(q, pid, feePct, from, to); err != nil {
		return nil, err
	}
	st.Fee = reFee(st.Collected, feePct)
	st.Net = st.Collected - st.Fee - st.OwnerExpenses
	if st.Balance, err = s.ownerBalance(q, pid, feePct, to); err != nil {
		return nil, err
	}
	if err := sqlx.Select(q, &st.Payments, `SELECT p.id, p."chargeId", p.amount::float8 AS amount, to_char(p."paidOn", 'YYYY-MM-DD') AS "paidOn", p.method, p.note,
		e.name AS "createdByName", p."voidedAt", p."voidReason", c.kind, l."tenantName", u.code AS "unitCode"
		FROM "RePayment" p JOIN "ReCharge" c ON c.id = p."chargeId" JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId"
		JOIN "Employee" e ON e.id = p."createdById"
		WHERE u."propertyId" = $1 AND p."paidOn" BETWEEN $2 AND $3 ORDER BY p."paidOn", p."createdAt"`, pid, from, to); err != nil {
		return nil, err
	}
	if err := sqlx.Select(q, &st.Expenses, reExpenseCols+` WHERE x."propertyId" = $1 AND x."spentOn" BETWEEN $2 AND $3 ORDER BY x."spentOn"`, pid, from, to); err != nil {
		return nil, err
	}
	if err := sqlx.Select(q, &st.Payouts, rePayoutCols+` WHERE o."propertyId" = $1 AND o."paidOn" BETWEEN $2 AND $3 ORDER BY o."paidOn"`, pid, from, to); err != nil {
		return nil, err
	}
	return st, nil
}

const reExpenseCols = `SELECT x.id, x."unitId", u.code AS "unitCode", to_char(x."spentOn", 'YYYY-MM-DD') AS "spentOn", x.category, x.description, x.amount::float8 AS amount,
	x."chargeTo", x.vendor, e.name AS "createdByName", x."voidedAt", x."voidReason"
	FROM "ReExpense" x LEFT JOIN "ReUnit" u ON u.id = x."unitId" JOIN "Employee" e ON e.id = x."createdById"`

const rePayoutCols = `SELECT o.id, o.amount::float8 AS amount, to_char(o."paidOn", 'YYYY-MM-DD') AS "paidOn", o.method, o.note, e.name AS "createdByName", o."voidedAt", o."voidReason"
	FROM "RePayout" o JOIN "Employee" e ON e.id = o."createdById"`

// Overview كل العقارات ومجاميعها والتنبيهات.
func (s *ReService) Overview() (*ReOverview, error) {
	today := s.Today()
	out := &ReOverview{Properties: []ReProperty{}, Alerts: []ReAlert{}, DueSoon: []ReCharge{}, Totals: map[string]float64{}, Today: today.Format("2006-01-02")}
	if err := s.db.Select(&out.Properties, rePropCols+` WHERE r."archivedAt" IS NULL ORDER BY r.code`, today); err != nil {
		return nil, err
	}
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	t := out.Totals
	for i := range out.Properties {
		p := &out.Properties[i]
		bal, err := s.ownerBalance(s.db, p.ID, p.MgmtFeePct, today)
		if err != nil {
			return nil, err
		}
		p.OwnerOwed = bal
		c, _, _, err := s.ownerTotals(s.db, p.ID, p.MgmtFeePct, monthStart, today)
		if err != nil {
			return nil, err
		}
		t["properties"]++
		t["units"] += float64(p.Units)
		t["occupied"] += float64(p.Occupied)
		t["rentRoll"] += p.RentRoll
		t["overdue"] += p.Overdue
		t["ownerOwed"] += bal
		t["collectedMonth"] += c
		t["feesMonth"] += reFee(c, p.MgmtFeePct)
		if p.Overdue > 0 {
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "danger", fmt.Sprintf("إيجارات متأخرة %s د.ع", pmMoney(p.Overdue))})
		}
		if p.EndingSoon > 0 {
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "warn", fmt.Sprintf("%d عقد إيجار ينتهي خلال 60 يوم", p.EndingSoon)})
		}
		if v := p.Units - p.Occupied; v > 0 {
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "info", fmt.Sprintf("%d وحدة فارغة", v)})
		}
		var urgent, stale, open int
		if err := s.db.QueryRow(`SELECT COUNT(*) FILTER (WHERE priority = 'urgent'), COUNT(*) FILTER (WHERE "createdAt" < now() - interval '7 days'), COUNT(*)
			FROM "ReTicket" WHERE "propertyId" = $1 AND status IN ('open', 'in_progress')`, p.ID).Scan(&urgent, &stale, &open); err != nil {
			return nil, err
		}
		t["ticketsOpen"] += float64(open)
		if urgent > 0 {
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "danger", fmt.Sprintf("%d طلب صيانة مستعجل مفتوح", urgent)})
		} else if stale > 0 { // مفتوح أكثر من أسبوع = أحد ناسيه
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "danger", fmt.Sprintf("%d طلب صيانة مفتوح أكثر من 7 أيام", stale)})
		} else if open > 0 {
			out.Alerts = append(out.Alerts, ReAlert{p.ID, p.Name, "warn", fmt.Sprintf("%d طلب صيانة مفتوح", open)})
		}
	}
	if t["units"] > 0 {
		t["occupancyPct"] = float64(int64(t["occupied"]/t["units"]*1000)) / 10
	}
	if err := s.db.Select(&out.DueSoon, reChargeCols+` WHERE c."voidedAt" IS NULL AND l.status = 'active' AND c."dueDate" <= $1::date + 30
		AND c.amount > COALESCE(p.paid, 0) AND u."archivedAt" IS NULL ORDER BY c."dueDate" LIMIT 50`, today, today); err != nil {
		return nil, err
	}
	for i := 1; i < len(out.Alerts); i++ { // الخطر أول
		for j := i; j > 0 && reLevel(out.Alerts[j].Level) < reLevel(out.Alerts[j-1].Level); j-- {
			out.Alerts[j], out.Alerts[j-1] = out.Alerts[j-1], out.Alerts[j]
		}
	}
	return out, nil
}

func reLevel(l string) int {
	switch l {
	case "danger":
		return 0
	case "warn":
		return 1
	}
	return 2
}

// Get العقار بكل تفاصيله وكشف الشهر الحالي.
func (s *ReService) Get(id string) (*ReDetail, error) {
	today := s.Today()
	d := &ReDetail{Units: []ReUnit{}, Leases: []ReLease{}, Charges: []ReCharge{}, Expenses: []ReExpense{}, Payouts: []RePayout{}, Events: []PmEvent{}, Today: today.Format("2006-01-02")}
	if err := s.db.Get(&d.Property, rePropCols+` WHERE r.id = $2 AND r."archivedAt" IS NULL`, today, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPmNotFound
		}
		return nil, err
	}
	var err error
	if d.Property.OwnerOwed, err = s.ownerBalance(s.db, id, d.Property.MgmtFeePct, today); err != nil {
		return nil, err
	}
	steps := []struct {
		dst  any
		q    string
		args []any
	}{
		{&d.Units, `SELECT u.id, u.code, u.kind, u.area::float8 AS area, u.rooms, u."askingRent"::float8 AS "askingRent", u.notes,
			l.id AS "leaseId", l."tenantName", l."monthlyRent"::float8 AS "monthlyRent", to_char(l."endDate", 'YYYY-MM-DD') AS "leaseEnd",
			COALESCE((SELECT SUM(c.amount - COALESCE((SELECT SUM(p.amount) FROM "RePayment" p WHERE p."chargeId" = c.id AND p."voidedAt" IS NULL), 0))
				FROM "ReCharge" c WHERE c."leaseId" = l.id AND c."voidedAt" IS NULL AND c."dueDate" < $2::date), 0)::float8 AS overdue
			FROM "ReUnit" u LEFT JOIN "ReLease" l ON l."unitId" = u.id AND l.status = 'active'
			WHERE u."propertyId" = $1 AND u."archivedAt" IS NULL ORDER BY u.code`, []any{id, today}},
		{&d.Leases, `SELECT l.id, l.code, l."unitId", u.code AS "unitCode", l."tenantName", l."tenantPhone", to_char(l."startDate", 'YYYY-MM-DD') AS "startDate",
			to_char(l."endDate", 'YYYY-MM-DD') AS "endDate", l."monthlyRent"::float8 AS "monthlyRent", l."cycleMonths", l.deposit::float8 AS deposit,
			l."depositRefunded"::float8 AS "depositRefunded", l.status, to_char(l."endedOn", 'YYYY-MM-DD') AS "endedOn", l."endNote", l.notes,
			COALESCE(x.billed, 0)::float8 AS billed, COALESCE(x.paid, 0)::float8 AS paid, COALESCE(x.overdue, 0)::float8 AS overdue,
			COALESCE(x.dep, 0)::float8 AS "depositPaid", (l."endDate" - $2::date)::int AS "daysLeft"
			FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId"
			LEFT JOIN LATERAL (SELECT SUM(c.amount) FILTER (WHERE c.kind <> 'deposit') AS billed,
				SUM(cp.paid) FILTER (WHERE c.kind <> 'deposit') AS paid,
				SUM(cp.paid) FILTER (WHERE c.kind = 'deposit') AS dep,
				SUM(c.amount - COALESCE(cp.paid, 0)) FILTER (WHERE c."dueDate" < $2::date) AS overdue
				FROM "ReCharge" c LEFT JOIN LATERAL (SELECT SUM(amount) AS paid FROM "RePayment" WHERE "chargeId" = c.id AND "voidedAt" IS NULL) cp ON true
				WHERE c."leaseId" = l.id AND c."voidedAt" IS NULL) x ON true
			WHERE u."propertyId" = $1 ORDER BY (l.status = 'active') DESC, l."startDate" DESC`, []any{id, today}},
		{&d.Charges, reChargeCols + ` WHERE u."propertyId" = $1 AND (c."voidedAt" IS NULL OR c."createdAt" > now() - interval '90 days')
			ORDER BY c."dueDate", u.code LIMIT 600`, []any{id, today}},
		{&d.Expenses, reExpenseCols + ` WHERE x."propertyId" = $1 ORDER BY x."spentOn" DESC LIMIT 300`, []any{id}},
		{&d.Payouts, rePayoutCols + ` WHERE o."propertyId" = $1 ORDER BY o."paidOn" DESC LIMIT 200`, []any{id}},
		{&d.Events, `SELECT e.name AS "actorName", v.action, v.detail, v."createdAt" FROM "ReEvent" v JOIN "Employee" e ON e.id = v."actorId"
			WHERE v."propertyId" = $1 ORDER BY v."createdAt" DESC LIMIT 80`, []any{id}},
	}
	for _, st := range steps {
		if err := s.db.Select(st.dst, st.q, st.args...); err != nil {
			return nil, err
		}
	}
	from := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	st, err := s.statement(s.db, id, d.Property.MgmtFeePct, from, from.AddDate(0, 1, -1))
	if err != nil {
		return nil, err
	}
	d.Statement = *st
	if d.Tickets, err = s.tickets(id); err != nil {
		return nil, err
	}
	return d, nil
}

// ═══ الكتابة ═══

func (s *ReService) tx(propertyID, actor, action, detail string, fn func(tx *sqlx.Tx) error) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if propertyID != "" {
		var ok bool
		if err := tx.Get(&ok, `SELECT true FROM "ReProperty" WHERE id = $1 AND "archivedAt" IS NULL FOR UPDATE`, propertyID); err != nil {
			return ErrPmNotFound
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if propertyID != "" {
		if _, err := tx.Exec(`INSERT INTO "ReEvent" ("propertyId", "actorId", action, detail) VALUES ($1, $2, $3, $4)`, propertyID, actor, action, detail); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE "ReProperty" SET "updatedAt" = now() WHERE id = $1`, propertyID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// propertyOf العقار اللي يخص سطر (وحدة/عقد/مطالبة/دفعة/مصروف/تسليم).
func (s *ReService) propertyOf(table, id string) (string, error) {
	q := map[string]string{
		"ReUnit":    `SELECT "propertyId" FROM "ReUnit" WHERE id = $1`,
		"ReLease":   `SELECT u."propertyId" FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId" WHERE l.id = $1`,
		"ReCharge":  `SELECT u."propertyId" FROM "ReCharge" c JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId" WHERE c.id = $1`,
		"RePayment": `SELECT u."propertyId" FROM "RePayment" p JOIN "ReCharge" c ON c.id = p."chargeId" JOIN "ReLease" l ON l.id = c."leaseId" JOIN "ReUnit" u ON u.id = l."unitId" WHERE p.id = $1`,
		"ReExpense": `SELECT "propertyId" FROM "ReExpense" WHERE id = $1`,
		"RePayout":  `SELECT "propertyId" FROM "RePayout" WHERE id = $1`,
	}[table]
	var pid string
	if err := s.db.Get(&pid, q, id); err != nil {
		return "", ErrPmNotFound
	}
	return pid, nil
}

// ═══ العقار ═══

type RePropertyInput struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	OwnerName  string  `json:"ownerName"`
	OwnerPhone *string `json:"ownerPhone"`
	CustomerID *string `json:"customerId"`
	Address    *string `json:"address"`
	MgmtFeePct float64 `json:"mgmtFeePct"`
	Notes      *string `json:"notes"`
}

func (in *RePropertyInput) check() error {
	in.Name, in.OwnerName = strings.TrimSpace(in.Name), strings.TrimSpace(in.OwnerName)
	in.OwnerPhone, in.CustomerID, in.Address, in.Notes = trim(in.OwnerPhone), trim(in.CustomerID), trim(in.Address), trim(in.Notes)
	switch {
	case runes(in.Name) < 2 || runes(in.Name) > 200:
		return PmUserErr("اسم العقار (مثلاً: عمارة الكرادة)")
	case runes(in.OwnerName) < 2 || runes(in.OwnerName) > 200:
		return PmUserErr("اسم المالك")
	case !oneOf(in.Kind, "residential", "commercial", "mixed", "land", "other"):
		return PmUserErr("نوع العقار")
	case in.MgmtFeePct < 0 || in.MgmtFeePct > 50:
		return PmUserErr("أتعاب الإدارة من 0 إلى 50%")
	}
	return nil
}

func (s *ReService) CreateProperty(actor string, in RePropertyInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('ReProperty.code'))`); err != nil {
			return err
		}
		var n int
		if err := tx.Get(&n, `SELECT COALESCE(MAX(substring(code from 6)::int), 0) + 1 FROM "ReProperty" WHERE code ~ '^PROP-[0-9]+$'`); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "ReProperty" (code, name, kind, "ownerName", "ownerPhone", "customerId", address, "mgmtFeePct", notes, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			fmt.Sprintf("PROP-%04d", n), in.Name, in.Kind, in.OwnerName, in.OwnerPhone, in.CustomerID, in.Address, in.MgmtFeePct, in.Notes, actor); err != nil {
			return fkErr(err)
		}
		_, err := tx.Exec(`INSERT INTO "ReEvent" ("propertyId", "actorId", action, detail) VALUES ($1, $2, 'property.create', $3)`, id, actor, in.Name)
		return err
	})
	return id, err
}

func (s *ReService) UpdateProperty(actor, id string, in RePropertyInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.tx(id, actor, "property.update", fmt.Sprintf("%s · أتعاب %.2f%%", in.Name, in.MgmtFeePct), func(tx *sqlx.Tx) error {
		_, err := tx.Exec(`UPDATE "ReProperty" SET name=$2, kind=$3, "ownerName"=$4, "ownerPhone"=$5, "customerId"=$6, address=$7, "mgmtFeePct"=$8, notes=$9 WHERE id=$1`,
			id, in.Name, in.Kind, in.OwnerName, in.OwnerPhone, in.CustomerID, in.Address, in.MgmtFeePct, in.Notes)
		return fkErr(err)
	})
}

func (s *ReService) ArchiveProperty(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الأرشفة")
	}
	return s.tx(id, actor, "property.archive", reason, func(tx *sqlx.Tx) error {
		var active int
		if err := tx.Get(&active, `SELECT COUNT(*) FROM "ReLease" l JOIN "ReUnit" u ON u.id = l."unitId" WHERE u."propertyId"=$1 AND l.status='active'`, id); err != nil {
			return err
		}
		if active > 0 {
			return PmUserErr("بالعقار عقود إيجار شغّالة — أنهيها أول")
		}
		_, err := tx.Exec(`UPDATE "ReProperty" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1`, id, actor, reason)
		return err
	})
}

// ═══ الوحدات ═══

type ReUnitInput struct {
	Code       string   `json:"code"`
	Kind       string   `json:"kind"`
	Area       *float64 `json:"area"`
	Rooms      *int     `json:"rooms"`
	AskingRent float64  `json:"askingRent"`
	Notes      *string  `json:"notes"`
}

func (in *ReUnitInput) check() error {
	in.Code, in.Notes = strings.TrimSpace(in.Code), trim(in.Notes)
	in.AskingRent = float64(int64(in.AskingRent))
	switch {
	case runes(in.Code) < 1 || runes(in.Code) > 30:
		return PmUserErr("رقم الوحدة (مثلاً: ط2-شقة 4)")
	case !oneOf(in.Kind, "apartment", "house", "shop", "office", "warehouse", "floor", "land", "other"):
		return PmUserErr("نوع الوحدة")
	case in.AskingRent < 0 || in.AskingRent > 1e12:
		return PmUserErr("الإيجار المطلوب")
	case in.Area != nil && (*in.Area <= 0 || *in.Area > 1e7):
		return PmUserErr("المساحة غير صحيحة")
	case in.Rooms != nil && (*in.Rooms < 0 || *in.Rooms > 100):
		return PmUserErr("عدد الغرف غلط")
	}
	return nil
}

func (s *ReService) AddUnit(actor, propertyID string, in ReUnitInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.tx(propertyID, actor, "unit.add", in.Code, func(tx *sqlx.Tx) error {
		err := tx.Get(&id, `INSERT INTO "ReUnit" ("propertyId", code, kind, area, rooms, "askingRent", notes) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			propertyID, in.Code, in.Kind, in.Area, in.Rooms, in.AskingRent, in.Notes)
		return dupErr(err, "رقم الوحدة موجود بالعقار")
	})
	return id, err
}

func (s *ReService) UpdateUnit(actor, id string, in ReUnitInput) error {
	if err := in.check(); err != nil {
		return err
	}
	pid, err := s.propertyOf("ReUnit", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "unit.update", in.Code, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "ReUnit" SET code=$2, kind=$3, area=$4, rooms=$5, "askingRent"=$6, notes=$7, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`,
			id, in.Code, in.Kind, in.Area, in.Rooms, in.AskingRent, in.Notes)
		if err != nil {
			return dupErr(err, "رقم الوحدة موجود بالعقار")
		}
		return mustOne(r)
	})
}

func (s *ReService) ArchiveUnit(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب")
	}
	pid, err := s.propertyOf("ReUnit", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "unit.archive", reason, func(tx *sqlx.Tx) error {
		var active int
		if err := tx.Get(&active, `SELECT COUNT(*) FROM "ReLease" WHERE "unitId"=$1 AND status='active'`, id); err != nil {
			return err
		}
		if active > 0 {
			return PmUserErr("الوحدة فيها عقد ساري — أنهِه أولاً")
		}
		r, err := tx.Exec(`UPDATE "ReUnit" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1 AND "archivedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// ═══ عقود الإيجار ═══

type ReLeaseInput struct {
	TenantName  string  `json:"tenantName"`
	TenantPhone *string `json:"tenantPhone"`
	StartDate   string  `json:"startDate"`
	EndDate     string  `json:"endDate"`
	MonthlyRent float64 `json:"monthlyRent"`
	CycleMonths int     `json:"cycleMonths"`
	Deposit     float64 `json:"deposit"`
	Notes       *string `json:"notes"`
}

// AddLease عقد جديد على وحدة فارغة — وجدول الأقساط يتولّد بنفس المعاملة (والتأمين مطالبة ببداية العقد).
func (s *ReService) AddLease(actor, unitID string, in ReLeaseInput) (string, error) {
	in.TenantName, in.TenantPhone, in.Notes = strings.TrimSpace(in.TenantName), trim(in.TenantPhone), trim(in.Notes)
	in.MonthlyRent, in.Deposit = float64(int64(in.MonthlyRent)), float64(int64(in.Deposit))
	sd, err := pdate(&in.StartDate, "بداية العقد")
	if err != nil {
		return "", err
	}
	ed, err := pdate(&in.EndDate, "نهاية العقد")
	if err != nil {
		return "", err
	}
	switch {
	case runes(in.TenantName) < 2 || runes(in.TenantName) > 200:
		return "", PmUserErr("اسم المستأجر")
	case sd == nil || ed == nil:
		return "", PmUserErr("حدد بداية ونهاية العقد")
	case !ed.After(*sd):
		return "", PmUserErr("النهاية لازم بعد البداية")
	case ed.Sub(*sd) > 20*366*24*time.Hour:
		return "", PmUserErr("أطول عقد 20 سنة")
	case in.MonthlyRent < 1 || in.MonthlyRent > 1e12:
		return "", PmUserErr("الإيجار الشهري")
	case !(in.CycleMonths == 1 || in.CycleMonths == 3 || in.CycleMonths == 6 || in.CycleMonths == 12):
		return "", PmUserErr("الدفع: شهري، كل 3 أشهر، كل 6، أو سنوي")
	case in.Deposit < 0 || in.Deposit > 1e12:
		return "", PmUserErr("التأمين")
	}
	sched := pm.RentSchedule(*sd, *ed, in.MonthlyRent, in.CycleMonths)
	if len(sched) == 0 || len(sched) > 240 {
		return "", PmUserErr("المدة طويلة على الدورية")
	}
	pid, err := s.propertyOf("ReUnit", unitID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "lease.add", fmt.Sprintf("%s · %s شهري", in.TenantName, pmMoney(in.MonthlyRent)), func(tx *sqlx.Tx) error {
		var code string
		if err := tx.Get(&code, `SELECT code FROM "ReUnit" WHERE id=$1 AND "archivedAt" IS NULL FOR UPDATE`, unitID); err != nil {
			return ErrPmNotFound
		}
		var busy int
		if err := tx.Get(&busy, `SELECT COUNT(*) FROM "ReLease" WHERE "unitId"=$1 AND status='active'`, unitID); err != nil {
			return err
		}
		if busy > 0 {
			return PmUserErr("الوحدة " + code + " فيها عقد ساري — أنهِه أولاً")
		}
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('ReLease.code'))`); err != nil {
			return err
		}
		var n int
		if err := tx.Get(&n, `SELECT COALESCE(MAX(substring(code from 5)::int), 0) + 1 FROM "ReLease" WHERE code ~ '^LSE-[0-9]+$'`); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "ReLease" ("unitId", code, "tenantName", "tenantPhone", "startDate", "endDate", "monthlyRent", "cycleMonths", deposit, notes, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			unitID, fmt.Sprintf("LSE-%04d", n), in.TenantName, in.TenantPhone, sd, ed, in.MonthlyRent, in.CycleMonths, in.Deposit, in.Notes, actor); err != nil {
			return err
		}
		if in.Deposit > 0 {
			if _, err := tx.Exec(`INSERT INTO "ReCharge" ("leaseId", kind, "dueDate", amount, note, "createdById") VALUES ($1, 'deposit', $2, $3, 'تأمين العقد', $4)`,
				id, sd, in.Deposit, actor); err != nil {
				return err
			}
		}
		for _, p := range sched {
			if _, err := tx.Exec(`INSERT INTO "ReCharge" ("leaseId", kind, "periodFrom", "periodTo", "dueDate", amount, "createdById") VALUES ($1, 'rent', $2, $3, $4, $5, $6)`,
				id, p.From, p.To, p.Due, p.Amount, actor); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

type ReLeaseEnd struct {
	EndedOn         string  `json:"endedOn"`
	Note            string  `json:"note"`
	DepositRefunded float64 `json:"depositRefunded"`
}

// EndLease إنهاء العقد بتاريخ: الأقساط اللي تبدي بعده وما عليها دفعات تنلغى، والتأمين المرجّع ينسجل.
func (s *ReService) EndLease(actor, id string, in ReLeaseEnd) error {
	in.Note = strings.TrimSpace(in.Note)
	in.DepositRefunded = float64(int64(in.DepositRefunded))
	ed, err := pdate(&in.EndedOn, "تاريخ الإنهاء")
	if err != nil {
		return err
	}
	if ed == nil {
		return PmUserErr("حدد تاريخ الإنهاء")
	}
	if runes(in.Note) < 3 {
		return PmUserErr("اكتب سبب الإنهاء")
	}
	pid, err := s.propertyOf("ReLease", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "lease.end", fmt.Sprintf("%s · %s", in.EndedOn, in.Note), func(tx *sqlx.Tx) error {
		var l struct {
			Status  string    `db:"status"`
			Start   time.Time `db:"startDate"`
			Deposit float64   `db:"deposit"`
			DepPaid float64   `db:"depPaid"`
		}
		if err := tx.Get(&l, `SELECT l.status, l."startDate", l.deposit::float8 AS deposit,
			COALESCE((SELECT SUM(p.amount) FROM "RePayment" p JOIN "ReCharge" c ON c.id = p."chargeId" WHERE c."leaseId" = l.id AND c.kind = 'deposit' AND p."voidedAt" IS NULL AND c."voidedAt" IS NULL), 0)::float8 AS "depPaid"
			FROM "ReLease" l WHERE l.id=$1 FOR UPDATE`, id); err != nil {
			return ErrPmNotFound
		}
		if l.Status != "active" {
			return PmUserErr("العقد منتهي من قبل")
		}
		if ed.Before(l.Start) {
			return PmUserErr("تاريخ الإنهاء قبل بداية العقد")
		}
		if in.DepositRefunded < 0 || in.DepositRefunded > l.DepPaid {
			return PmUserErr(fmt.Sprintf("التأمين المرجّع بين 0 و%s (المستلم منه)", pmMoney(l.DepPaid)))
		}
		var paidAfter int
		if err := tx.Get(&paidAfter, `SELECT COUNT(*) FROM "ReCharge" c WHERE c."leaseId"=$1 AND c.kind='rent' AND c."periodFrom" > $2 AND c."voidedAt" IS NULL
			AND EXISTS (SELECT 1 FROM "RePayment" p WHERE p."chargeId"=c.id AND p."voidedAt" IS NULL)`, id, ed); err != nil {
			return err
		}
		if paidAfter > 0 {
			return PmUserErr("توجد أقساط مدفوعة بعد تاريخ الإنهاء — ألغِ دفعاتها أو غيّر التاريخ")
		}
		if _, err := tx.Exec(`UPDATE "ReCharge" SET "voidedAt"=now(), "voidedById"=$3, "voidReason"='إنهاء العقد قبل الفترة'
			WHERE "leaseId"=$1 AND kind='rent' AND "periodFrom" > $2 AND "voidedAt" IS NULL`, id, ed, actor); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE "ReLease" SET status='ended', "endedOn"=$2, "endedById"=$3, "endNote"=$4, "depositRefunded"=$5, "updatedAt"=now() WHERE id=$1`,
			id, ed, actor, in.Note, in.DepositRefunded)
		return err
	})
}

type ReChargeInput struct {
	Kind    string  `json:"kind"`
	DueDate string  `json:"dueDate"`
	Amount  float64 `json:"amount"`
	Note    *string `json:"note"`
}

// AddCharge مطالبة إضافية على العقد (خدمات، أو غيرها) — مو غرامة.
func (s *ReService) AddCharge(actor, leaseID string, in ReChargeInput) (string, error) {
	in.Note = trim(in.Note)
	in.Amount = float64(int64(in.Amount))
	dd, err := pdate(&in.DueDate, "تاريخ الاستحقاق")
	switch {
	case err != nil:
		return "", err
	case dd == nil:
		return "", PmUserErr("حدد تاريخ الاستحقاق")
	case !oneOf(in.Kind, "service", "other"):
		return "", PmUserErr("نوع المطالبة: خدمات أو أخرى")
	case in.Amount < 1 || in.Amount > 1e12:
		return "", PmUserErr("المبلغ")
	case in.Note == nil:
		return "", PmUserErr("اكتب ما المطالبة")
	}
	pid, err := s.propertyOf("ReLease", leaseID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "charge.add", fmt.Sprintf("%s · %s", *in.Note, pmMoney(in.Amount)), func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "ReCharge" ("leaseId", kind, "dueDate", amount, note, "createdById") VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			leaseID, in.Kind, dd, in.Amount, in.Note, actor)
	})
	return id, err
}

func (s *ReService) VoidCharge(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.propertyOf("ReCharge", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "charge.void", reason, func(tx *sqlx.Tx) error {
		var paid float64
		if err := tx.Get(&paid, `SELECT COALESCE((SELECT SUM(amount) FROM "RePayment" WHERE "chargeId"=c.id AND "voidedAt" IS NULL), 0)::float8 FROM "ReCharge" c WHERE c.id=$1 FOR UPDATE`, id); err != nil {
			return ErrPmNotFound
		}
		if paid > 0 {
			return PmUserErr("المطالبة عليها دفعات — ألغي الدفعات أول")
		}
		r, err := tx.Exec(`UPDATE "ReCharge" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

type RePayInput struct {
	Amount float64 `json:"amount"`
	PaidOn string  `json:"paidOn"`
	Method string  `json:"method"`
	Note   *string `json:"note"`
}

func (in *RePayInput) check(today time.Time) (*time.Time, error) {
	in.Amount, in.Note = float64(int64(in.Amount)), trim(in.Note)
	if in.Method == "" {
		in.Method = "cash"
	}
	d, err := pdate(&in.PaidOn, "تاريخ الدفع")
	switch {
	case err != nil:
		return nil, err
	case d == nil:
		return nil, PmUserErr("حدد تاريخ الدفع")
	case d.After(today):
		return nil, PmUserErr("تاريخ الدفع بالمستقبل")
	case !oneOf(in.Method, "cash", "transfer", "cheque"):
		return nil, PmUserErr("طريقة الدفع")
	case in.Amount < 1:
		return nil, PmUserErr("المبلغ")
	}
	return d, nil
}

// PayCharge دفعة مستأجر على مطالبة — ما تزيد على الباقي.
func (s *ReService) PayCharge(actor, chargeID string, in RePayInput) (string, error) {
	d, err := in.check(s.Today())
	if err != nil {
		return "", err
	}
	pid, err := s.propertyOf("ReCharge", chargeID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "payment.add", pmMoney(in.Amount), func(tx *sqlx.Tx) error {
		var c struct {
			Amount float64    `db:"amount"`
			Paid   float64    `db:"paid"`
			Voided *time.Time `db:"voidedAt"`
		}
		if err := tx.Get(&c, `SELECT c.amount::float8 AS amount, c."voidedAt",
			COALESCE((SELECT SUM(amount) FROM "RePayment" WHERE "chargeId"=c.id AND "voidedAt" IS NULL), 0)::float8 AS paid
			FROM "ReCharge" c WHERE c.id=$1 FOR UPDATE`, chargeID); err != nil {
			return ErrPmNotFound
		}
		if c.Voided != nil {
			return PmUserErr("المطالبة ملغاة")
		}
		if in.Amount > c.Amount-c.Paid {
			return PmUserErr(fmt.Sprintf("المتبقي على المطالبة %s فقط", pmMoney(c.Amount-c.Paid)))
		}
		return tx.Get(&id, `INSERT INTO "RePayment" ("chargeId", amount, "paidOn", method, note, "createdById") VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			chargeID, in.Amount, d, in.Method, in.Note, actor)
	})
	return id, err
}

func (s *ReService) VoidPayment(actor, id, reason string) error {
	return s.voidRow(actor, "RePayment", "payment.void", id, reason)
}

func (s *ReService) voidRow(actor, table, action, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.propertyOf(table, id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, action, reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "`+table+`" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// ═══ المصاريف والتسليم للمالك ═══

type ReExpenseInput struct {
	UnitID      *string `json:"unitId"`
	SpentOn     string  `json:"spentOn"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	ChargeTo    string  `json:"chargeTo"`
	Vendor      *string `json:"vendor"`
}

func (s *ReService) AddExpense(actor, propertyID string, in ReExpenseInput) (string, error) {
	in.Description, in.UnitID, in.Vendor = strings.TrimSpace(in.Description), trim(in.UnitID), trim(in.Vendor)
	in.Amount = float64(int64(in.Amount))
	d, err := pdate(&in.SpentOn, "التاريخ")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدد التاريخ")
	case !oneOf(in.Category, "maintenance", "utility", "tax", "insurance", "cleaning", "commission", "other"):
		return "", PmUserErr("فئة المصروف")
	case runes(in.Description) < 2 || runes(in.Description) > 300:
		return "", PmUserErr("وصف المصروف")
	case in.Amount < 1 || in.Amount > 1e12:
		return "", PmUserErr("المبلغ")
	case !oneOf(in.ChargeTo, "owner", "company"):
		return "", PmUserErr("على من: المالك أو الشركة")
	}
	var id string
	err = s.tx(propertyID, actor, "expense.add", fmt.Sprintf("%s · %s", in.Description, pmMoney(in.Amount)), func(tx *sqlx.Tx) error {
		if in.UnitID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "ReUnit" WHERE id=$1 AND "propertyId"=$2`, *in.UnitID, propertyID); err != nil {
				return PmUserErr("الوحدة ليست من هذا العقار")
			}
		}
		return tx.Get(&id, `INSERT INTO "ReExpense" ("propertyId", "unitId", "spentOn", category, description, amount, "chargeTo", vendor, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, propertyID, in.UnitID, d, in.Category, in.Description, in.Amount, in.ChargeTo, in.Vendor, actor)
	})
	return id, err
}

func (s *ReService) VoidExpense(actor, id, reason string) error {
	return s.voidRow(actor, "ReExpense", "expense.void", id, reason)
}

// AddPayout تسليم فلوس للمالك — ما يزيد على رصيده.
func (s *ReService) AddPayout(actor, propertyID string, in RePayInput) (string, error) {
	d, err := in.check(s.Today())
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(propertyID, actor, "payout.add", pmMoney(in.Amount), func(tx *sqlx.Tx) error {
		var fee float64
		if err := tx.Get(&fee, `SELECT "mgmtFeePct"::float8 FROM "ReProperty" WHERE id=$1`, propertyID); err != nil {
			return ErrPmNotFound
		}
		bal, err := s.ownerBalance(tx, propertyID, fee, s.Today())
		if err != nil {
			return err
		}
		if in.Amount > bal {
			return PmUserErr(fmt.Sprintf("رصيد المالك %s فقط", pmMoney(bal)))
		}
		return tx.Get(&id, `INSERT INTO "RePayout" ("propertyId", amount, "paidOn", method, note, "createdById") VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			propertyID, in.Amount, d, in.Method, in.Note, actor)
	})
	return id, err
}

func (s *ReService) VoidPayout(actor, id, reason string) error {
	return s.voidRow(actor, "RePayout", "payout.void", id, reason)
}

// Customers نفس بحث زبائن الشركة (لربط المالك بزبون).
func (s *ReService) Customers(q string) ([]PmRef, error) { return NewPmService(s.db).Customers(q) }
