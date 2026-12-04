package handler

import (
	"math"
	"net/http"
	"sort"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/repository"
	"staffmange-api/internal/timeutil"
)

// ═══ 💵 وارد الموظفين — (ك) 11-28 ═══
// طلب سيد عمار: «كل موظف أكتب قباله شقد جاب وارد… أعمال داخل الشركة وخارجها
// والصيانة». فلوس الحجز = نفس «فلوس الحجوزات» (RevenueBookingSQL/RevenueAmountSQL)،
// والحجز الي طلعوله أكثر من واحد **تنقسم فلوسه عليهم بالتساوي** (قرار زينة 11-28)،
// (11-29) هسه المجموع = الحسبة الرسمية (alignRevenue)، والتقسيم بالتساوي يستخدم بس لنسب الأقسام.
type EmployeeRevenueHandler struct{ db *sqlx.DB }

func NewEmployeeRevenueHandler(db *sqlx.DB) *EmployeeRevenueHandler {
	return &EmployeeRevenueHandler{db: db}
}

type EmployeeRevenueRow struct {
	EmployeeID  string  `db:"employeeId" json:"employeeId"`
	Name        string  `db:"name" json:"name"`
	InHouse     float64 `db:"inHouse" json:"inHouse"`
	OnSite      float64 `db:"onSite" json:"onSite"`
	Maintenance float64 `db:"maintenance" json:"maintenance"`
	Total       float64 `db:"total" json:"total"`
	Bookings    int     `db:"bookings" json:"bookings"`
}

// GET /api/employee-stats/revenue?month=YYYY-MM
func (h *EmployeeRevenueHandler) List(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if month == "" {
		month = timeutil.ThisPeriod()
	}
	if !monthRe.MatchString(month) {
		WriteError(w, http.StatusBadRequest, "الشهر غلط")
		return
	}
	rows := []EmployeeRevenueRow{}
	err := h.db.Select(&rows, `
		WITH bk AS (
			SELECT b.id, `+repository.RevenueAmountSQL("b")+` AS amount,
			       CASE WHEN b."bookingType" = 'MAINTENANCE' THEN 'M'
			            WHEN b."workLocation" = 'IN_HOUSE' THEN 'I' ELSE 'O' END AS kind
			FROM "Booking" b
			WHERE `+repository.RevenueBookingSQL("b")+`
			  AND company_period(baghdad_date(b."completedAt")) = $1
		), share AS (
			SELECT ce.eid, bk.kind, bk.amount / COUNT(*) OVER (PARTITION BY bk.id) AS part
			FROM bk CROSS JOIN LATERAL booking_crew_ids(bk.id) ce(eid)
		)
		SELECT e.id AS "employeeId", e.name,
		       COALESCE(SUM(s.part) FILTER (WHERE s.kind = 'I'), 0)::float8 AS "inHouse",
		       COALESCE(SUM(s.part) FILTER (WHERE s.kind = 'O'), 0)::float8 AS "onSite",
		       COALESCE(SUM(s.part) FILTER (WHERE s.kind = 'M'), 0)::float8 AS maintenance,
		       COALESCE(SUM(s.part), 0)::float8 AS total,
		       COUNT(*)::int AS bookings
		FROM share s JOIN "Employee" e ON e.id = s.eid
		WHERE e.role::text NOT IN ('ADMIN', 'OWNER')
		GROUP BY e.id, e.name
		ORDER BY total DESC, e.name`, month)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الوارد")
		return
	}
	// (دازاي 11-29 «الأفضل سوي») الرقم لازم يكون نفسه بكل مكان: المجموع = نفس «الفلوس الي دخّلها»
	// بالتقييم والإحصائيات (حسبة الشركة الرسمية: نسب الليدر/الفنيين، بتاريخ الفاتورة). التقسيم
	// (داخل الشركة / عند الزبون / صيانة) يبقى بنسبته من حجوزاته.
	if from, to, ok := timeutil.PeriodStart(month); ok {
		if rev, err := repository.NewMatrixScoreRepository(h.db).Revenue(from.UTC(), to.UTC(), ""); err == nil {
			rows = alignRevenue(rows, rev)
		}
	}
	// (12-04 بلاغ #70) «داخل الشركة» = قيمة الشغل لأقسام الشركة (تقدير من فاتورة «شغل داخل
	// الشركة») — چان صفر دايماً لأن الإيراد يستثني الحجز الداخلي (قرار (ع) 10-06: الإيراد فلوس
	// حقيقية). فينحسب بروحه وينعرض بعموده، **وما يدخل بالمجموع** (المجموع = نفس رقم التقييم).
	internal := []internalShare{}
	if err := h.db.Select(&internal, `
		WITH ib AS (
			SELECT b.id, `+repository.InternalWorkAmountSQL("b")+` AS amount
			FROM "Booking" b
			WHERE `+repository.InternalWorkBookingSQL("b")+`
			  AND company_period(baghdad_date(b."completedAt")) = $1
		), share AS (
			SELECT ce.eid, ib.amount / COUNT(*) OVER (PARTITION BY ib.id) AS part
			FROM ib CROSS JOIN LATERAL booking_crew_ids(ib.id) ce(eid)
		)
		SELECT e.id AS "employeeId", e.name, COALESCE(SUM(s.part), 0)::float8 AS amount, COUNT(*)::int AS bookings
		FROM share s JOIN "Employee" e ON e.id = s.eid
		WHERE e.role::text NOT IN ('ADMIN', 'OWNER')
		GROUP BY e.id, e.name`, month); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الوارد")
		return
	}
	rows = mergeInternal(rows, internal)
	WriteJSON(w, http.StatusOK, map[string]any{"month": month, "rows": rows})
}

type internalShare struct {
	EmployeeID string  `db:"employeeId"`
	Name       string  `db:"name"`
	Amount     float64 `db:"amount"`
	Bookings   int     `db:"bookings"`
}

// mergeInternal يحط قيمة الشغل الداخلي بعمود «داخل الشركة» — **بلا ما يغيّر المجموع**
// (فلوس حقيقية بس). الي ما عنده غير شغل داخلي يطلع بالقائمة هم، ومجموعه صفر.
func mergeInternal(rows []EmployeeRevenueRow, internal []internalShare) []EmployeeRevenueRow {
	at := map[string]int{}
	for i, r := range rows {
		at[r.EmployeeID] = i
	}
	for _, x := range internal {
		amt := math.Round(x.Amount)
		if amt <= 0 && x.Bookings == 0 {
			continue
		}
		if i, ok := at[x.EmployeeID]; ok {
			rows[i].InHouse += amt
			rows[i].Bookings += x.Bookings
			continue
		}
		rows = append(rows, EmployeeRevenueRow{EmployeeID: x.EmployeeID, Name: x.Name, InHouse: amt, Bookings: x.Bookings})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Total != rows[j].Total {
			return rows[i].Total > rows[j].Total
		}
		return rows[i].InHouse > rows[j].InHouse
	})
	return rows
}

// alignRevenue يخلي مجموع كل موظف = فلوسه الرسمية (WORK + GPS)، ويوزّعها على أقسامه بنفس نسبها.
func alignRevenue(rows []EmployeeRevenueRow, rev []repository.RevenueRow) []EmployeeRevenueRow {
	official := map[string]float64{}
	for _, r := range rev {
		if r.Kind == "WORK" || r.Kind == "GPS" {
			official[r.EmployeeID] += r.Amount
		}
	}
	out := make([]EmployeeRevenueRow, 0, len(rows))
	for _, x := range rows {
		o := math.Round(official[x.EmployeeID])
		if o <= 0 {
			continue
		}
		if x.Total > 0 {
			f := o / x.Total
			x.InHouse, x.OnSite, x.Maintenance = math.Round(x.InHouse*f), math.Round(x.OnSite*f), math.Round(x.Maintenance*f)
			x.OnSite += o - (x.InHouse + x.OnSite + x.Maintenance) // فرق التقريب
		} else {
			x.InHouse, x.OnSite, x.Maintenance = 0, o, 0
		}
		x.Total = o
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out
}
