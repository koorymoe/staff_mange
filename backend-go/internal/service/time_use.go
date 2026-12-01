package service

// ═══ ⏱️ استغلال وقت الدوام (دازاي 11-30) ═══
// «هذا وقت دوامه يمته؟ شوكت سجّل حضور؟ شكد اشتغل، كم حجز طلع؟ المفروض كل ساعة الها سعر حسب الهدف.»
//   • الدوام = من تسجيل الحضور لتسجيل الانصراف (اليوم الي بلا انصراف ما ينحسب).
//   • المنتج = وقت حجوزاته ذاك اليوم: من طلع/وصل/بدأ ← لحد ما خلّص، مقصوص على وقت دوامه.
//   • ساعة باليوم مسموحة (أكل، طريق، انتظار) — الضايع = الدوام − المنتج − ساعة.
//   • قيمة الضايع = ساعاته × سعر ساعته من هدفه اليومي (تكاليف الشركة والأهداف).
//   • النسبة = المنتج ÷ (الدوام − الساعة المسموحة)، وسقفها ١٠٠.

import (
	"fmt"
	"math"
	"time"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/timeutil"
)

const timeUseAllowanceMin = 60 // قرار دازاي 11-30: ساعة ضايعة مقبولة باليوم

type TimeUse struct {
	EmployeeID    string  `db:"employeeId" json:"employeeId"`
	Days          int     `db:"days" json:"days"`
	WorkedMin     float64 `db:"worked" json:"workedMin"`
	ProductiveMin float64 `db:"productive" json:"productiveMin"`
	IdleMin       float64 `db:"idle" json:"idleMin"`
	Hourly        float64 `db:"-" json:"hourly"`
	IdleValue     float64 `db:"-" json:"idleValue"`
	Pct           float64 `db:"-" json:"pct"`
}

// TimeUse لكل موظف بالفترة [from, to).
func (c *CompanyCosts) TimeUse(from, to time.Time) (map[string]*TimeUse, error) {
	rows := []TimeUse{}
	err := c.db.Select(&rows, `
		WITH att AS (
			SELECT a."employeeId" AS e, baghdad_date(a."checkIn") AS d, min(a."checkIn") AS ci, max(a."checkOut") AS co
			FROM "Attendance" a
			WHERE a."checkIn" >= $1 AND a."checkIn" < $2
			GROUP BY 1, 2
			HAVING max(a."checkOut") IS NOT NULL AND max(a."checkOut") > min(a."checkIn")
		), jobs AS MATERIALIZED ( -- مرة وحدة: بلاها booking_crew_ids تنعاد لكل موظف ويوم
			SELECT ce.eid AS e, COALESCE(b."departedAt", b."arrivedAt", b."startedAt") AS s, b."completedAt" AS f
			FROM "Booking" b CROSS JOIN LATERAL booking_crew_ids(b.id) ce(eid)
			WHERE b."completedAt" >= $1 - interval '1 day' AND b."completedAt" < $2 + interval '1 day'
			  AND COALESCE(b."departedAt", b."arrivedAt", b."startedAt") IS NOT NULL
		), day AS (
			SELECT a.e, a.d, extract(epoch FROM a.co - a.ci) / 60 AS worked,
			       LEAST(extract(epoch FROM a.co - a.ci) / 60, COALESCE((
			         SELECT sum(GREATEST(0, extract(epoch FROM LEAST(j.f, a.co) - GREATEST(j.s, a.ci)) / 60))
			         FROM jobs j WHERE j.e = a.e AND j.s < a.co AND j.f > a.ci), 0)) AS productive
			FROM att a
		)
		SELECT e AS "employeeId", count(*)::int AS days, sum(worked)::float8 AS worked, sum(productive)::float8 AS productive,
		       sum(GREATEST(0, worked - productive - $3))::float8 AS idle
		FROM day GROUP BY e`, from, to, timeUseAllowanceMin)
	if err != nil {
		return nil, err
	}
	hourly := map[string]float64{}
	if rep, err := c.Report(timeutil.PeriodOf(from), time.Now()); err == nil {
		for _, t := range rep.Targets {
			hourly[t.EmployeeID] = t.Hourly
		}
	} else {
		errlog.Err(err)
	}
	out := map[string]*TimeUse{}
	for i := range rows {
		r := &rows[i]
		base := r.WorkedMin - float64(r.Days*timeUseAllowanceMin)
		r.Pct = 100
		if base > 0 {
			r.Pct = math.Min(100, math.Round(r.ProductiveMin/base*1000)/10)
		}
		r.Hourly = hourly[r.EmployeeID]
		r.IdleValue = math.Round(r.IdleMin / 60 * r.Hourly)
		out[r.EmployeeID] = r
	}
	return out, nil
}

// TimeUseFacts للتقييم: النسبة وجملة «ضاع منك…».
func (c *CompanyCosts) TimeUseFacts(from, to time.Time) map[string]MoneyFact {
	out, err := c.timeUseFacts(from, to)
	errlog.Err(err)
	return out
}

func (c *CompanyCosts) timeUseFacts(from, to time.Time) (map[string]MoneyFact, error) {
	out := map[string]MoneyFact{}
	tu, err := c.TimeUse(from, to)
	if err != nil {
		return out, err
	}
	for id, r := range tu {
		d := fmt.Sprintf("%d يوم دوام: اشتغل %s من %s", r.Days, fmtHM(r.ProductiveMin), fmtHM(r.WorkedMin))
		if r.IdleMin > 0 {
			d += fmt.Sprintf(" · ضاع %s (فوق ساعة باليوم)", fmtHM(r.IdleMin))
			if r.IdleValue > 0 {
				d += fmt.Sprintf(" = %s د.ع من هدفه", fmtIQD(r.IdleValue))
			}
		}
		out[id] = MoneyFact{Pct: r.Pct, Detail: d}
	}
	return out, nil
}

func fmtHM(min float64) string {
	m := int(math.Round(min))
	if m < 60 {
		return fmt.Sprintf("%d دقيقة", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%d ساعة", m/60)
	}
	return fmt.Sprintf("%d:%02d ساعة", m/60, m%60)
}
