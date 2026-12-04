package attendance_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// مراجعة 12-04 (ثانية): يوم الاتصال بعد نص الليل يقرا تبديل الشفت الموافَق عليه (١.٤، ت٤١).
func TestRule_1_4_DutyDayReadsShiftChange(t *testing.T) {
	y, m, d := time.Now().In(clock.Baghdad).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	now := time.Date(y, m, d, 10, 0, 0, 0, clock.Baghdad)
	var svc *attendance.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = attendance.New(e.DB, workflow.New(e.DB))
		svc.Now = func() time.Time { return now }
		attendance.Mount(rt, svc)
	})
	ctx := context.Background()
	zaid, _ := e.Staff("zaid", "زيد")
	if _, err := e.DB.Exec(`INSERT INTO attendance_schedules (account_id, kind, shift, start_min, end_min, days, valid_from, reason, created_by) VALUES ($1, 'fixed', 'evening', 1320, 360, 127, $2, 'ليلي', $1)`, zaid, day.AddDate(0, 0, -5)); err != nil {
		t.Fatal(err)
	}
	// الشفت الطبيعي: اتصال 01:00 اليوم = لشفت البارحة
	if err := svc.MarkFieldAt(ctx, e.DB, zaid, "", time.Date(y, m, d, 1, 0, 0, 0, clock.Baghdad)); err != nil {
		t.Fatal(err)
	}
	// اليوم تبديل لشفت صبح 07:00–15:00 ← اتصال 06:50 لليوم مو للبارحة
	if _, err := e.DB.Exec(`INSERT INTO attendance_shift_changes (account_id, day, shift, start_min, end_min, reason, status, decided_at) VALUES ($1, $2, 'morning', 420, 900, 'تبديل', 'approved', now())`, zaid, day); err != nil {
		t.Fatal(err)
	}
	if err := svc.MarkFieldAt(ctx, e.DB, zaid, "", time.Date(y, m, d, 6, 50, 0, 0, clock.Baghdad)); err != nil {
		t.Fatal(err)
	}
	var yday, today int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE day = $2), count(*) FILTER (WHERE day = $3) FROM attendance_checkins WHERE account_id = $1`, zaid, day.AddDate(0, 0, -1), day).Scan(&yday, &today)
	if yday != 1 || today != 1 {
		t.Errorf("TestRule_1_4_DutyDayReadsShiftChange (البارحة %d، اليوم %d)", yday, today)
	}
}
