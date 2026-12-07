package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/middleware"
)

// (دازاي 12-06) تصدير كل البيانات للنقل: المالك بس (غيره 404 — حتى مدير النظام)،
// والرواتب بداخل الحزمة للمالك بس. يحتاج TEST_DATABASE_URL = avgtest_mig.
func TestMigrationExport_OwnerOnly_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_mig)")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	h := NewMigrationExportHandler(db, nil)
	call := func(role, target string, fn http.HandlerFunc, file string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		ctx := context.WithValue(r.Context(), middleware.ContextRole, role)
		ctx = context.WithValue(ctx, middleware.ContextEmployeeID, "mx-tester")
		r = r.WithContext(ctx)
		if file != "" {
			r.SetPathValue("file", file)
		}
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	for _, role := range []string{"", "ADMIN", "TECHNICIAN", "MONITOR"} {
		if w := call(role, "/api/owner/migration/export.zip", h.Zip, ""); w.Code != http.StatusNotFound {
			t.Errorf("%q zip: %d", role, w.Code)
		}
		if w := call(role, "/api/owner/migration/manifest.json", h.Manifest, ""); w.Code != http.StatusNotFound {
			t.Errorf("%q manifest: %d", role, w.Code)
		}
		for _, f := range []string{"03_employees.csv", "05_employee_salaries.csv"} {
			if w := call(role, "/api/owner/migration/"+f, h.File, f); w.Code != http.StatusNotFound {
				t.Errorf("%q %s: %d", role, f, w.Code)
			}
		}
	}

	// (ل) 12-07: مفتاح المراجعة (ذكاء خارجي بعين المالك) والدخول المتخفي = 404 — الحزمة بيها صور وأسماء ورواتب
	for _, mark := range []func(context.Context) context.Context{
		middleware.WithAgentReader,
		func(c context.Context) context.Context { return context.WithValue(c, middleware.ContextStealthBy, "owner-x") },
	} {
		for _, tc := range []struct {
			target, file string
			fn           http.HandlerFunc
		}{{"/api/owner/migration/export.zip", "", h.Zip}, {"/api/owner/migration/manifest.json", "", h.Manifest}, {"/api/owner/migration/05_employee_salaries.csv", "05_employee_salaries.csv", h.File}} {
			r := httptest.NewRequest(http.MethodGet, tc.target, nil)
			ctx := context.WithValue(r.Context(), middleware.ContextRole, "OWNER")
			ctx = context.WithValue(ctx, middleware.ContextEmployeeID, "mx-tester")
			r = r.WithContext(mark(ctx))
			if tc.file != "" {
				r.SetPathValue("file", tc.file)
			}
			w := httptest.NewRecorder()
			tc.fn(w, r)
			if w.Code != http.StatusNotFound {
				t.Errorf("مفتاح المراجعة/متخفي %s: %d", tc.target, w.Code)
			}
		}
	}

	names := func(w *httptest.ResponseRecorder) map[string]bool {
		t.Helper()
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/zip" {
			t.Fatalf("zip: %d %s", w.Code, w.Body.String())
		}
		zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, f := range zr.File {
			out[f.Name] = true
		}
		return out
	}
	all := names(call("OWNER", "/api/owner/migration/export.zip", h.Zip, ""))
	for _, f := range []string{"manifest.json", "00_files.csv", "03_employees.csv", "05_employee_salaries.csv", "11_remote_plans.csv", "68_repair_tickets.csv"} {
		if !all[f] {
			t.Errorf("حزمة المالك بلا %s", f)
		}
	}
	noSal := names(call("OWNER", "/api/owner/migration/export.zip?salaries=0&binaries=0", h.Zip, ""))
	for _, f := range []string{"05_employee_salaries.csv", "06_payroll_config.csv", "07_payroll_fixed_costs.csv", "08_payroll_downtime.csv", "11_remote_plans.csv"} {
		if noSal[f] {
			t.Errorf("?salaries=0 وطلع %s", f)
		}
	}
	if !noSal["03_employees.csv"] {
		t.Error("بلا رواتب لازم يبقى الموظفين")
	}

	w := call("OWNER", "/api/owner/migration/03_employees.csv", h.File, "03_employees.csv")
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "\xef\xbb\xbfold_id,name,username,") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("ملف الموظفين: %d %q", w.Code, w.Body.String()[:min(60, w.Body.Len())])
	}
	if w := call("OWNER", "/api/owner/migration/05_employee_salaries.csv?salaries=0", h.File, "05_employee_salaries.csv"); w.Code != http.StatusNotFound {
		t.Errorf("رواتب بـsalaries=0: %d", w.Code)
	}
	if w := call("OWNER", "/api/owner/migration/05_employee_salaries.csv", h.File, "05_employee_salaries.csv"); w.Code != http.StatusOK {
		t.Errorf("رواتب للمالك: %d", w.Code)
	}
	for _, f := range []string{"99_nothing.csv", "..%2Fx.csv", "03_employees.txt"} {
		if w := call("OWNER", "/api/owner/migration/x", h.File, f); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", f, w.Code)
		}
	}
	if w := call("OWNER", "/api/owner/migration/manifest.json", h.Manifest, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"includes_salaries":true`) {
		t.Errorf("manifest: %d", w.Code)
	}
	var n int
	if err := db.Get(&n, `SELECT count(*) FROM "AuditTrail" WHERE entity = 'MigrationExport' AND "actorId" = 'mx-tester'`); err != nil || n == 0 {
		t.Errorf("سجل التدقيق: %d %v", n, err)
	}
}

// (ل) 12-07 مراجعة الأمان: معاينة الأعداد (بيها مجموع الرواتب) تنسجل بالتدقيق هم.
func TestMigrationManifestAudited_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_mig)")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	// AuditTrail ما ينحذف منه (append-only) — معرّف جديد لكل تشغيل
	actor := fmt.Sprintf("mx-man-audit-%d", time.Now().UnixNano())
	h := NewMigrationExportHandler(db, nil)
	r := httptest.NewRequest(http.MethodGet, "/api/owner/migration/manifest.json", nil)
	ctx := context.WithValue(r.Context(), middleware.ContextRole, "OWNER")
	ctx = context.WithValue(ctx, middleware.ContextEmployeeID, actor)
	w := httptest.NewRecorder()
	h.Manifest(w, r.WithContext(ctx))
	if w.Code != http.StatusOK {
		t.Fatalf("manifest: %d", w.Code)
	}
	var n int
	if err := db.Get(&n, `SELECT count(*) FROM "AuditTrail" WHERE entity = 'MigrationExport' AND "entityId" = 'manifest.json' AND "actorId" = $1`, actor); err != nil || n != 1 {
		t.Errorf("المعاينة ما انسجلت بالتدقيق: %d %v", n, err)
	}
	// غير المالك: 404 وبلا سطر تدقيق
	r2 := httptest.NewRequest(http.MethodGet, "/api/owner/migration/manifest.json", nil)
	ctx2 := context.WithValue(r2.Context(), middleware.ContextRole, "ADMIN")
	ctx2 = context.WithValue(ctx2, middleware.ContextEmployeeID, actor)
	w2 := httptest.NewRecorder()
	h.Manifest(w2, r2.WithContext(ctx2))
	if w2.Code != http.StatusNotFound {
		t.Errorf("ADMIN manifest: %d", w2.Code)
	}
}
