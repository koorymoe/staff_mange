package fleet

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"alamani/internal/platform/clock"
)

// ═══ ٨ فحوصات المراقب (قبول النظام — assets) ═══
//
// تنتقل كتنبيهات للمراقب (fleet.monitor) — كل حالة مرة وحدة (مفتاح الحدث بالمشوار أو بالسجل)، وبس آخر 30 يوم
// حتى أول تشغيل بعد استيراد القديم ما يغرّق الجرس:
//   - أكثر من 50 كم بين مشوارين بلا مشوار مسجّل (بداية المشوار − نهاية اللي قبله لنفس السيارة)
//   - وقود لكل 100 كم أعلى من 1.4× معدل السيارة (من تعبئة لتعبئة بالعداد؛ المعدل من 3 فترات سابقة فما فوگ)
//   - وقود بلا مشوار ذاك اليوم (بتوقيت بغداد — يتفحص بعد ما يخلص اليوم، حتى اللي عبّى الصبح قبل المشوار ما ينحسب)
//
// «بلا وصل» ما يصير أصلاً (الوصل إجباري بالقاعدة — ٣.٢).

const (
	gapKm        = 50
	fuelFactor   = 1.4
	fuelMinPrior = 3
	monitorDays  = 30
)

func (s *Service) monitorChecks(ctx context.Context, tx *sql.Tx) (int, error) {
	to, err := s.holders(ctx, tx, ActMonitor)
	if err != nil || len(to) == 0 {
		return 0, err
	}
	since := s.now().Add(-monitorDays * 24 * time.Hour)
	today := clock.Format(s.today())
	type hit struct{ key, title, link string }
	var hits []hit
	collect := func(q string, args []any, f func(*sql.Rows) (hit, error)) error {
		rows, err := tx.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			h, err := f(rows)
			if err != nil {
				return err
			}
			hits = append(hits, h)
		}
		return rows.Err()
	}

	// ١) +50 كم بين مشوارين
	if err := collect(`WITH m AS (
			SELECT m.id, m.code, m.vehicle_id, m.start_km, m.started_at,
				LAG(m.end_km) OVER w AS prev_end, LAG(m.code) OVER w AS prev_code
			FROM fleet_missions m WHERE m.status IN ('open','done')
			WINDOW w AS (PARTITION BY m.vehicle_id ORDER BY m.started_at, m.id))
		SELECT m.id, m.code, m.prev_code, v.name, m.start_km - m.prev_end
		FROM m JOIN fleet_vehicles v ON v.id = m.vehicle_id
		WHERE m.prev_end IS NOT NULL AND m.start_km - m.prev_end > $1 AND m.started_at >= $2
		ORDER BY m.started_at`, []any{gapKm, since}, func(r *sql.Rows) (hit, error) {
		var id, code, prev, car string
		var km int
		err := r.Scan(&id, &code, &prev, &car, &km)
		return hit{"fleet-gap:" + id, fmt.Sprintf("%s: %d كم بين المشوار %s و%s بلا مشوار مسجّل", car, km, prev, code), "/admin/fleet?tab=trips"}, err
	}); err != nil {
		return 0, err
	}

	// ٢) وقود/100 كم أعلى من 1.4× معدل السيارة
	if err := collect(`WITH f AS (
			SELECT l.id, l.vehicle_id, l.liters::float8 AS liters, l.at,
				(l.odometer - LAG(l.odometer) OVER w)::float8 AS km
			FROM fleet_logs l WHERE l.kind = 'fuel' AND l.voided_at IS NULL AND l.odometer IS NOT NULL
			WINDOW w AS (PARTITION BY l.vehicle_id ORDER BY l.at, l.id)),
		g AS (
			SELECT f.id, f.vehicle_id, f.at, 100 * f.liters / f.km AS per100,
				SUM(f.liters) OVER p AS prev_l, SUM(f.km) OVER p AS prev_km, COUNT(*) OVER p AS prev_n
			FROM f WHERE f.km > 0
			WINDOW p AS (PARTITION BY f.vehicle_id ORDER BY f.at, f.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING))
		SELECT g.id, v.name, g.per100, 100 * g.prev_l / g.prev_km
		FROM g JOIN fleet_vehicles v ON v.id = g.vehicle_id
		WHERE g.prev_n >= $1 AND g.at >= $2 AND g.prev_km > 0 AND g.per100 > $3 * (100 * g.prev_l / g.prev_km)
		ORDER BY g.at`, []any{fuelMinPrior, since, fuelFactor}, func(r *sql.Rows) (hit, error) {
		var id, car string
		var per, avg float64
		err := r.Scan(&id, &car, &per, &avg)
		return hit{"fleet-fuel100:" + id, fmt.Sprintf("%s: صرف الوقود %.1f لتر/100 كم — معدلها %.1f (أعلى من 1.4 مرة)", car, per, avg), "/admin/fleet?tab=logs"}, err
	}); err != nil {
		return 0, err
	}

	// ٣) وقود بلا مشوار ذاك اليوم
	if err := collect(`SELECT l.id, v.name, to_char((l.at AT TIME ZONE 'Asia/Baghdad')::date, 'YYYY-MM-DD')
		FROM fleet_logs l JOIN fleet_vehicles v ON v.id = l.vehicle_id
		WHERE l.kind = 'fuel' AND l.voided_at IS NULL AND l.at >= $1 AND (l.at AT TIME ZONE 'Asia/Baghdad')::date < $2::date
		AND NOT EXISTS (SELECT 1 FROM fleet_missions m WHERE m.vehicle_id = l.vehicle_id AND m.status IN ('open','done')
			AND (m.started_at AT TIME ZONE 'Asia/Baghdad')::date <= (l.at AT TIME ZONE 'Asia/Baghdad')::date
			AND COALESCE((m.ended_at AT TIME ZONE 'Asia/Baghdad')::date, $2::date) >= (l.at AT TIME ZONE 'Asia/Baghdad')::date)
		ORDER BY l.at`, []any{since, today}, func(r *sql.Rows) (hit, error) {
		var id, car, d string
		err := r.Scan(&id, &car, &d)
		return hit{"fleet-fuelnotrip:" + id, fmt.Sprintf("%s: تعبئة وقود يوم %s وماكو مشوار ذاك اليوم", car, d), "/admin/fleet?tab=logs"}, err
	}); err != nil {
		return 0, err
	}

	// ١.٤ / ٨ سوّاق إجازته منتهية (أو تخلص خلال 30 يوم)
	drv, err := s.driverChecks(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, d := range drv {
		hits = append(hits, hit{d[0], d[1], d[2]})
	}

	for _, h := range hits {
		if err := notifyAll(ctx, tx, to, h.title, h.link, h.key); err != nil {
			return 0, err
		}
	}
	return len(hits), nil
}
