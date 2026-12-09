package desk_test

import (
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/desk"
	"alamani/internal/apps/files"
	_ "alamani/internal/apps/gps"     // جدول أجهزة الـGPS (الشركة بالأرقام)
	_ "alamani/internal/apps/quality" // جدول الشكاوى (المؤشرات)
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestDesk(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		bk := bookings.New(e.DB, workflow.New(e.DB), files.New(e.DB, t.TempDir()))
		desk.Mount(rt, desk.New(e.DB, bk))
	})
	ali, aliTok := e.Staff("ali", "علي")
	e.Staff("omar", "عمر")

	// الموظف بلا منحة على مستوى الشركة = «مو موجود»
	e.Expect(aliTok, 404, "GET", "/api/v1/desk/follow", nil, "TestRule_Desk_GlobalOnly")

	// الحضور حقيقي: علي سجّل اليوم وعمر لا — 1 من 2 (المالك ما ينحسب موظف)
	day := clock.Format(clock.Day(time.Now().In(clock.Baghdad)))
	if _, err := e.DB.Exec(`INSERT INTO attendance_checkins (account_id, day, at, source, ip) VALUES ($1, $2, now(), 'network', '10.0.0.1')`, ali, day); err != nil {
		t.Fatal(err)
	}
	f := e.Must(e.Owner, 200, "GET", "/api/v1/desk/follow", nil)
	for _, k := range []string{"pulse", "money", "attendance", "company"} {
		if f[k] == nil {
			t.Errorf("TestRule_Desk_Sections: القسم %s ما وصل", k)
		}
	}
	if a, _ := f["attendance"].(map[string]any); a == nil || a["present"] != 1.0 || a["staff"] != 2.0 {
		t.Errorf("TestRule_Desk_RealAttendance: %v", f["attendance"])
	}
	if f["day"] != day {
		t.Errorf("TestRule_Desk_BaghdadDay: %v != %s", f["day"], day)
	}
}
