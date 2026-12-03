package evaluation

import (
	"context"
	"database/sql"
	"math"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ ٥.٦ الوقت القياسي لكل خدمة ═══

type StdTime struct {
	ServiceID string     `json:"serviceId"`
	Name      string     `json:"name"`
	Learned   *int       `json:"learned"`  // وسيط آخر 90 يوم (5 حجوزات فما فوگ)
	Samples   int        `json:"samples"`  // كم حجز
	Override  *int       `json:"override"` // تعديل المالك
	Reason    *string    `json:"reason"`
	By        *string    `json:"by"`
	At        *time.Time `json:"at"`
	Effective *int       `json:"effective"` // اللي ينحسب بيه: التعديل، وإلا المتعلَّم
}

// learned وسيط مدة الشغل (بدء العمل ← الإنجاز) للحجوزات اللي بيها خدمة وحدة، آخر 90 يوم.
func learned(ctx context.Context, q querier, now time.Time) (map[string][2]float64, error) {
	rows, err := q.QueryContext(ctx, `WITH one AS (
			SELECT l.booking_id, min(l.service_id::text) AS service_id FROM booking_lines l WHERE l.removed_at IS NULL GROUP BY 1 HAVING count(DISTINCT l.service_id) = 1
		), work AS (
			SELECT s.booking_id, min(s.at) FILTER (WHERE s.stage = 'started') AS st, max(s.at) FILTER (WHERE s.stage = 'finished') AS en
			FROM booking_stages s JOIN bookings b ON b.id = s.booking_id WHERE b.done_at >= $1 GROUP BY 1
		)
		SELECT o.service_id, percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM w.en - w.st) / 60), count(*)
		FROM one o JOIN work w ON w.booking_id = o.booking_id WHERE w.en > w.st GROUP BY 1`, now.AddDate(0, 0, -LearnDays))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]float64{}
	for rows.Next() {
		var id string
		var med, n float64
		if err := rows.Scan(&id, &med, &n); err != nil {
			return nil, err
		}
		out[id] = [2]float64{med, n}
	}
	return out, rows.Err()
}

func (s *Service) StandardTimes(ctx context.Context) ([]StdTime, error) {
	l, err := learned(ctx, s.DB, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id, v.name_ar, o.minutes, o.reason, a.display_name, o.set_at FROM services v
		LEFT JOIN LATERAL (SELECT * FROM eval_standard_times t WHERE t.service_id = v.id ORDER BY t.id DESC LIMIT 1) o ON true
		LEFT JOIN accounts a ON a.id = o.set_by WHERE v.active ORDER BY v.sort_order, v.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StdTime{}
	for rows.Next() {
		var x StdTime
		if err := rows.Scan(&x.ServiceID, &x.Name, &x.Override, &x.Reason, &x.By, &x.At); err != nil {
			return nil, err
		}
		if v, ok := l[x.ServiceID]; ok {
			x.Samples = int(v[1])
			if x.Samples >= LearnMin {
				m := int(math.Round(v[0]))
				x.Learned = &m
			}
		}
		x.Effective = x.Learned
		if x.Override != nil {
			x.Effective = x.Override
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetStandard المالك يعدّل (minutes) أو يرجّعه للمتعلَّم (nil) — بسبب، والسجل يبقى.
func (s *Service) SetStandard(ctx context.Context, by core.Actor, service string, minutes *int, reason string) error {
	reason, err := clean(reason, 3, 500, "اكتب السبب")
	if err != nil {
		return err
	}
	if minutes != nil && (*minutes < 1 || *minutes > 1440) {
		return uerr{Msg: "الوقت من دقيقة لـ24 ساعة"}
	}
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE id::text = $1)`, service).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الخدمة مو موجودة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO eval_standard_times (service_id, minutes, reason, set_by) VALUES ($1, $2, $3, $4) RETURNING id`, service, minutes, reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActStandard, "eval_standard_time", service, map[string]any{"minutes": minutes}, reason)
	})
}
