package service

import (
	"errors"
	"math"
	"time"

	"staffmange-api/internal/repository"
	"staffmange-api/internal/timeutil"
)

// ═══ 🧾 تفاصيل الشفتات (دازاي 12-06) ═══
// «كل شفت اريد اشوف الحجوزات الي دخل منهن فلوس، واريد اشوف اعمال داخل الشركة الي هنه المفروض
//  ينحسبن هنانه، ولكل موظف… اشوف مجموع فلوسهن كلهن… شكد مطلع منه فلوس».
//
// الحجوزات = نفس فواتير «طلّع» بالضبط (shiftInvoicesJoin/Where يستعملهن shiftBrought هم)، فمجموع
// القائمة = رقم الكارت. الشغل الداخلي = نفس تعريف «الأعمال داخل الشركة» (InternalWorksRepository.Monthly)
// للحجوزات الي ثبّتها منسّقين الشفت — تقدير، ما ينضاف لـ«طلّع» ولا يغيّر النسبة.
// هل الشغل الداخلي ينحسب لهدف الشفت؟ سؤال مفتوح للمالك — هنا بس نبيّنه.

// shiftInvoicesJoin / shiftInvoicesWhere فواتير الشفت: فاتورة مو مسحوبة ومو مسودة، بالفترة،
// لحجز ثبّته موظف بشفت (CostEmployee.shift). $1/$2 = بداية ونهاية الفترة.
//   - أي موظف شفته محدد (مو بس BOOKING_ADMIN) — نفس «طلّع» من أول؛ جدول الإداريين يبيّن الباقين «مو إداري حجوزات».
//   - الشفت = شفت الموظف هسه (CostEmployee ما بيه تاريخ): إذا انتقل شفت بنص الفترة، فواتيره كلها تروح للشفت الجديد
//     — نفس الكارت من أول. إذا المالك يريد التاريخ مضبوط لازم ينحفظ شفت المنسّق وقت التثبيت (مو مسوّى).
const shiftInvoicesJoin = ` FROM "LeaderInvoice" li
	JOIN "Booking" b ON b.id = li."bookingId"
	JOIN "CostEmployee" ce ON ce."employeeId" = b."confirmedByEmployeeId" AND ce.shift IS NOT NULL`

const shiftInvoicesWhere = ` WHERE li."revokedAt" IS NULL AND li.status <> 'DRAFT' AND li."createdAt" >= $1 AND li."createdAt" < $2`

// internalInvoiceSQL فاتورة «شغل داخل الشركة» — نفس شرط InternalWorkAmountSQL.
const internalInvoiceSQL = `COALESCE(li.systems::text, '') LIKE '%شغل داخل الشركة%'`

// ShiftBookingRow فاتورة من فواتير الشفت.
type ShiftBookingRow struct {
	InvoiceID string    `db:"invoiceId" json:"invoiceId"`
	BookingID string    `db:"bookingId" json:"bookingId"`
	Code      string    `db:"code" json:"code"`
	Customer  string    `db:"customer" json:"customer"`
	AdminID   string    `db:"adminId" json:"adminId"`
	Admin     string    `db:"admin" json:"admin"` // المنسّق الي ثبّت الحجز
	Leader    *string   `db:"leader" json:"leader"`
	At        time.Time `db:"at" json:"at"`
	Amount    float64   `db:"amount" json:"amount"`
	Internal  bool      `db:"internal" json:"internal"` // فاتورة «شغل داخل الشركة»
}

// ErrShiftInput شهر أو شفت غلط — الهاندلر يرجّعه 400، وغيره 500 بلا نص القاعدة.
type ErrShiftInput string

func (e ErrShiftInput) Error() string { return string(e) }

// ShiftInternalRow شغل داخل الشركة خلص بالفترة لحجز ثبّته منسّق الشفت.
type ShiftInternalRow struct {
	BookingID   string     `db:"bookingId" json:"bookingId"`
	Code        string     `db:"code" json:"code"`
	CompletedAt *time.Time `db:"completedAt" json:"completedAt"`
	Service     string     `db:"service" json:"service"`
	Crew        string     `db:"crew" json:"crew"`
	AdminID     string     `db:"adminId" json:"adminId"`
	Admin       string     `db:"admin" json:"admin"`
	Amount      float64    `db:"amount" json:"amount"` // تقدير = Collected + Invoices
	Collected   float64    `db:"collected" json:"collected"`
	Invoices    float64    `db:"invoices" json:"invoices"` // فواتير «شغل داخل الشركة» للحجز
	InTalla     float64    `db:"inTalla" json:"inTalla"`   // منها الي داخلة أصلاً بـ«طلّع» هالفترة
}

// ShiftMoneyDetails قائمتين الشفت ومجاميعهن (محسوبة بالسيرفر).
type ShiftMoneyDetails struct {
	Month      string             `json:"month"`
	Shift      string             `json:"shift"`
	EmployeeID string             `json:"employeeId,omitempty"`
	Employee   string             `json:"employee,omitempty"`
	Bookings   []ShiftBookingRow  `json:"bookings"`
	Internal   []ShiftInternalRow `json:"internal"`
	// BookingsTotal = «طلّع» (بلا فلتر الموظف) = CustomerTotal + InternalInvoices
	BookingsTotal    float64 `json:"bookingsTotal"`
	BookingsCount    int     `json:"bookingsCount"` // حجوزات مميزة
	CustomerTotal    float64 `json:"customerTotal"`
	InternalInvoices float64 `json:"internalInvoices"` // فواتير «شغل داخل الشركة» الي هي أصلاً جوه «طلّع»
	InternalTotal    float64 `json:"internalTotal"`    // شكد طلّع من الشغل الداخلي (تقدير)
	// InternalInTalla جزء InternalTotal الي هو فواتير داخلة أصلاً بـ«طلّع» — حتى المالك ما يحسبها مرتين
	InternalInTalla float64 `json:"internalInTalla"`
}

// ShiftMoney تفاصيل شفت بفترة؛ employeeID فاضي = الشفت كله، وإلا بس الي ثبّتها هالمنسّق.
func (c *CompanyCosts) ShiftMoney(month, shift, employeeID string) (*ShiftMoneyDetails, error) {
	if shift != "MORNING" && shift != "EVENING" {
		return nil, ErrShiftInput("الشفت غلط")
	}
	from, to, ok := timeutil.PeriodStart(month)
	if !ok {
		return nil, ErrShiftInput("الشهر غلط")
	}
	d := &ShiftMoneyDetails{Month: month, Shift: shift, EmployeeID: employeeID, Bookings: []ShiftBookingRow{}, Internal: []ShiftInternalRow{}}
	if employeeID != "" {
		// الاسم بس إذا هو من موظفين هالشفت (أسماء الصفحة نفسها)
		_ = c.db.Get(&d.Employee, `SELECT e.name FROM "Employee" e JOIN "CostEmployee" ce ON ce."employeeId" = e.id
			WHERE e.id = $1 AND ce.shift = $2`, employeeID, shift)
	}
	if err := c.db.Select(&d.Bookings, `SELECT li.id AS "invoiceId", b.id AS "bookingId", b.code,
			COALESCE(cu.name, li."customerName", '—') AS customer, ce."employeeId" AS "adminId", ea.name AS admin,
			COALESCE(el.name, ei.name) AS leader, li."createdAt" AS at, COALESCE(li."netTotal", 0)::float8 AS amount,
			(`+internalInvoiceSQL+`) AS internal`+
		shiftInvoicesJoin+`
		JOIN "Employee" ea ON ea.id = ce."employeeId"
		LEFT JOIN "Customer" cu ON cu.id = b."customerId"
		LEFT JOIN "Employee" el ON el.id = booking_leader_id(b.id)
		LEFT JOIN "Employee" ei ON ei.id = li."employeeId"`+
		shiftInvoicesWhere+` AND ce.shift = $3 AND ($4 = '' OR ce."employeeId" = $4)
		ORDER BY li."createdAt" DESC`, from.UTC(), to.UTC(), shift, employeeID); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range d.Bookings {
		d.BookingsTotal += r.Amount
		if r.Internal {
			d.InternalInvoices += r.Amount
		}
		if !seen[r.BookingID] {
			seen[r.BookingID] = true
			d.BookingsCount++
		}
	}
	d.BookingsTotal, d.InternalInvoices = math.Round(d.BookingsTotal), math.Round(d.InternalInvoices)
	d.CustomerTotal = d.BookingsTotal - d.InternalInvoices
	// نفس تعريف InternalWorksRepository.Monthly: منجز، IN_HOUSE، مو مؤرشف/مطلوب حذفه، بفترة الإنجاز
	if err := c.db.Select(&d.Internal, `SELECT b.id AS "bookingId", b.code, b."completedAt", COALESCE(s.name, '—') AS service,
			COALESCE((SELECT string_agg(DISTINCT e.name, '، ') FROM "BookingAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
			          WHERE a."bookingId" = b.id), '') AS crew,
			ce."employeeId" AS "adminId", ea.name AS admin,
			(`+repository.InternalWorkAmountSQL("b")+`)::float8 AS amount,
			COALESCE(b."amountCollected", 0)::float8 AS collected,
			COALESCE((SELECT SUM(li."netTotal") FROM "LeaderInvoice" li WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL
			          AND `+internalInvoiceSQL+`), 0)::float8 AS invoices,
			COALESCE((SELECT SUM(li."netTotal") FROM "LeaderInvoice" li WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL
			          AND li.status <> 'DRAFT' AND li."createdAt" >= $4 AND li."createdAt" < $5
			          AND `+internalInvoiceSQL+`), 0)::float8 AS "inTalla"
		FROM "Booking" b
		JOIN "CostEmployee" ce ON ce."employeeId" = b."confirmedByEmployeeId" AND ce.shift = $2
		JOIN "Employee" ea ON ea.id = ce."employeeId"
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE `+repository.InternalWorkBookingSQL("b")+`
		  AND company_period(baghdad_date(b."completedAt")) = $1
		  AND ($3 = '' OR ce."employeeId" = $3)
		ORDER BY b."completedAt" DESC`, month, shift, employeeID, from.UTC(), to.UTC()); err != nil {
		return nil, err
	}
	for _, r := range d.Internal {
		d.InternalTotal += r.Amount
		d.InternalInTalla += r.InTalla
	}
	d.InternalTotal, d.InternalInTalla = math.Round(d.InternalTotal), math.Round(d.InternalInTalla)
	return d, nil
}

// ─── «ولكل موظف»: الفلوس الي دخّلها هالفترة سطر سطر ───

// EmployeeMoneyDetails نفس مصدر «دخّل لحد هسه» (Revenue: WORK + GPS) لكل فاتورة.
type EmployeeMoneyDetails struct {
	Month      string                   `json:"month"`
	EmployeeID string                   `json:"employeeId"`
	Name       string                   `json:"name"`
	Items      []repository.RevenueItem `json:"items"`
	Total      float64                  `json:"total"` // = «دخّل لحد هسه»
}

// EmployeeMoney سطور موظف «يدخّل فلوس» — الي مو بالترتيب يرجع nil (ما نطلّع فلوس غيرهم).
func (c *CompanyCosts) EmployeeMoney(rep *CostsReport, employeeID string) (*EmployeeMoneyDetails, error) {
	var name string
	for _, t := range rep.Targets {
		if t.EmployeeID == employeeID {
			name = t.Name
		}
	}
	if name == "" {
		return nil, nil
	}
	from, to, ok := timeutil.PeriodStart(rep.Month)
	if !ok {
		return nil, errors.New("الشهر غلط")
	}
	items, err := repository.NewMatrixScoreRepository(c.db).RevenueItems(from.UTC(), to.UTC(), employeeID)
	if err != nil {
		return nil, err
	}
	d := &EmployeeMoneyDetails{Month: rep.Month, EmployeeID: employeeID, Name: name, Items: items}
	for _, it := range items {
		d.Total += it.Amount
	}
	d.Total = math.Round(d.Total)
	return d, nil
}
