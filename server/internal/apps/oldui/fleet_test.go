package oldui_test

import (
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/fleet"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// السيارات من الشاشة القديمة: السوّاق يشوف المتاحة ومشاويره، والمسؤول يشوف الكل.
func TestOldUIFleet(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		fleet.Mount(rt, fleet.New(e.DB, files.New(e.DB, t.TempDir())))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, r string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	}
	drv, drvTok := e.Staff("driver", "سوّاق")
	adm, admTok := e.Staff("fleetadm", "إداري")
	_, nobodyTok := e.Staff("nobody", "بلا صلاحية")
	grant(drv, role("fl_use", "fleet.use"))
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	car := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "هايلوكس (تجربة)", "plate": "12345 بغداد", "odometer": 50000})["id"].(string)

	e.Expect(nobodyTok, 404, "GET", "/api/v1/old/vehicles", nil, "TestRule_OldUI_FleetNeedsV2")
	if l := e.Must(drvTok, 200, "GET", "/api/v1/old/vehicles", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["plateNumber"] != "12345 بغداد" {
		t.Fatalf("vehicles: %v", l)
	}
	m := e.Must(drvTok, 201, "POST", "/api/v1/old/vehicle-missions", map[string]any{"vehicleId": car, "purpose": "حجز زبون (تجربة)", "destination": "الكرادة", "startOdometer": 50010})
	if m["status"] != "IN_PROGRESS" || m["requiresToolCheck"] != false {
		t.Fatalf("TestRule_OldUI_TripStartsInV2: %v", m)
	}
	e.Must(drvTok, 200, "PUT", "/api/v1/old/vehicle-missions/"+m["id"].(string)+"/end", map[string]any{"endOdometer": 50030})
	all := e.Must(admTok, 200, "GET", "/api/v1/old/vehicle-missions?status=COMPLETED", nil)["list"].([]any)
	if len(all) != 1 || all[0].(map[string]any)["distanceKm"].(float64) != 20 {
		t.Errorf("TestRule_OldUI_TripsForManager: %v", all)
	}
}
