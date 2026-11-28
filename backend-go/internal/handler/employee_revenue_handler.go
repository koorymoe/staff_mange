package handler

import (
	"net/http"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/repository"
	"staffmange-api/internal/timeutil"
)

// ═══ 💵 وارد الموظفين — (ك) 11-28 ═══
// طلب سيد عمار: «كل موظف أكتب قباله شقد جاب وارد… أعمال داخل الشركة وخارجها
// والصيانة». فلوس الحجز = نفس «فلوس الحجوزات» (RevenueBookingSQL/RevenueAmountSQL)،
// والحجز الي طلعوله أكثر من واحد **تنقسم فلوسه عليهم بالتساوي** (قرار زينة 11-28)،
// فمجموع الموظفين = فلوس الحجوزات بالضبط. الشهر = شهر الشركة حسب تاريخ الإنجاز.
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
	WriteJSON(w, http.StatusOK, map[string]any{"month": month, "rows": rows})
}
