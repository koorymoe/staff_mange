package evaluation_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/evaluation"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ت٧ «الورق خلال 48 ساعة» + SERVICES ٢.٥: حجز بخدمة إلها مسؤول (GPS/داش كام) الورق على المسؤول — ما ينحسب على الليدر.
func TestRule_Paperwork_OwnedServiceNotOnLeader(t *testing.T) {
	var svc *evaluation.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { svc = evaluation.New(e.DB, e.Eng) })
	ctx := context.Background()
	lead, _ := e.Staff("plead", "ليدر")
	own := e.OwnerActor().ID
	now := time.Now()
	m := clock.Day(now)
	m = time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, time.UTC)
	done := time.Date(m.Year(), m.Month(), 1, 9, 0, 0, 0, clock.Baghdad)
	if now.Sub(done) < 72*time.Hour { // أول الشهر: نحسب الشهر اللي قبله
		m = m.AddDate(0, -1, 0)
		done = time.Date(m.Year(), m.Month(), 1, 9, 0, 0, 0, clock.Baghdad)
	}
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var owned string
	must(tx.QueryRow(`INSERT INTO services (code, name_ar, category, owner_position_id) VALUES ('gpsx', 'جي بي اس', 'gps', gen_random_uuid()) RETURNING id`).Scan(&owned))
	book := func(closeAfter time.Duration, withOwned bool) {
		var b string
		must(tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'done', $1, 'morning', 600, 60, $2) RETURNING id`, clock.Format(done), done).Scan(&b))
		_, err := tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, b, lead, own)
		must(err)
		_, err = tx.Exec(`INSERT INTO booking_events (booking_id, kind, to_status, at) VALUES ($1, 'status', 'closed', $2)`, b, done.Add(closeAfter))
		must(err)
		if withOwned {
			_, err = tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total) VALUES ($1, $2, 'device', 'جهاز', 1, gen_random_uuid(), 0)`, b, owned)
			must(err)
		}
	}
	book(24*time.Hour, false) // بوقته
	book(96*time.Hour, true)  // متأخر — بس الورق على مسؤول الخدمة
	must(tx.Commit())
	v, why, err := evaluation.ItemForTest(ctx, svc, m, "paperwork", lead)
	if err != nil || v == nil || *v != 100 {
		t.Errorf("الليدر ما يتحاسب على ورق خدمة إلها مسؤول: %v %q %v", v, why, err)
	}
}
