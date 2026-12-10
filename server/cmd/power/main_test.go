package main

import (
	"strings"
	"testing"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/dbtest"
)

// النظام مستقل: مساراته الأساس + المولدات بس — ولا تطبيق من نظام الشركة (حجوزات، رواتب، زبائن…).
func TestStandaloneOnlyPower(t *testing.T) {
	conn := dbtest.Open(t) // قاعدة نظيفة بترحيلات هالبرنامج بس
	app := build(conn, t.TempDir())
	rt := core.NewRouter(app.Engine, audit.Recorder{DB: conn})
	mount(rt, app)
	allowed := []string{"/api/v1/power/", "/api/v1/me/power/", "/api/v1/auth/", "/api/v1/me", "/api/v1/accounts", "/api/v1/authz/", "/api/v1/org/",
		"/api/v1/geo/", "/api/v1/settings", "/api/v1/system/", "/api/v1/audit", "/api/v1/profile", "/api/v1/notifications"}
	power := 0
	for _, r := range rt.Routes() {
		p := r.Pattern
		if i := strings.IndexByte(p, ' '); i >= 0 {
			p = p[i+1:]
		}
		ok := false
		for _, a := range allowed {
			if strings.HasPrefix(p, a) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("مسار مو من نظام المولدات: %s", r.Pattern)
		}
		if strings.Contains(p, "/power") {
			power++
		}
	}
	if power < 50 {
		t.Fatalf("مسارات المولدات قليلة: %d", power)
	}
	ms, err := db.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		switch m.App {
		case "accounts", "audit", "authz", "files", "geo", "notifications", "org", "power", "profile", "settings", "core", "system":
		default:
			t.Errorf("ترحيل من تطبيق ثاني بقاعدة المولدات: %s (%d_%s)", m.App, m.Version, m.Name)
		}
	}
}
