package bookings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// قبول النظام 12-08 — الحجوزات.

// TestAccept_Bookings_PartnerGovernorate (٢.٦) موقع الشريك يرسل المحافظة باسمها («كربلاء»، «محافظة النجف الأشرف»،
// «الديوانية») أو برمزها، وياخذ قائمة الرموز بمفتاحه من GET /api/v1/partner/governorates.
func TestAccept_Bookings_PartnerGovernorate(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		notifications.Mount(rt, notifications.NewService(e.DB))
		bookings.Mount(rt, bookings.New(e.DB, wf, files.New(e.DB, t.TempDir())))
	})
	ctx, own := context.Background(), e.OwnerActor()
	sv := services.New(e.DB)
	svc, err := sv.Create(ctx, own, services.SvcIn{Code: "gps", NameAr: "جي بي اس", Category: "gps", SLAHours: 24})
	if err != nil {
		t.Fatal(err)
	}
	key := e.Must(e.Owner, 201, "POST", "/api/v1/bookings/partner-keys", map[string]any{"name": "مطبعة النور"})["key"].(string)
	pcall := func(method, path string, body any) (int, []byte) {
		var buf bytes.Buffer
		json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("X-Partner-Key", key)
		req.RemoteAddr = "10.0.0.77:5555"
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	code := func(name string) string {
		var c string
		if err := e.DB.QueryRow(`SELECT code FROM geo_divisions WHERE parent_code IS NULL AND name_ar = $1`, name).Scan(&c); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return c
	}

	c, body := pcall("GET", "/api/v1/partner/governorates", nil)
	var govs []map[string]string
	json.Unmarshal(body, &govs)
	found := false
	for _, g := range govs {
		found = found || (g["name"] == "كربلاء" && g["code"] == code("كربلاء"))
	}
	if c != 200 || len(govs) != 18 || !found {
		t.Errorf("TestAccept_Bookings_PartnerGovernorate: قائمة المحافظات للشريك %d %s", c, body)
	}

	phone := 0
	for in, want := range map[string]string{
		"كربلاء": "كربلاء", "محافظة النجف الأشرف": "النجف", "الديوانية": "القادسية", "الأنبار": "الانبار", "صلاح الدين": "صلاح الدين",
		"ذي قار": "ذي قار", code("بغداد"): "بغداد",
	} {
		phone++
		c, body := pcall("POST", "/api/v1/partner/bookings", map[string]any{"name": "أبو حسن", "phone": "0790111220" + string(rune('0'+phone)),
			"services": []string{svc}, "governorate": in, "address": "حي الحسين"})
		var got string
		e.DB.QueryRow(`SELECT governorate_code FROM booking_leads ORDER BY created_at DESC, code DESC LIMIT 1`).Scan(&got)
		if c != 201 || got != code(want) {
			t.Errorf("TestAccept_Bookings_PartnerGovernorate: «%s» ← %d %s (المحافظة %s، المتوقع %s)", in, c, body, got, code(want))
		}
	}
	if c, body := pcall("POST", "/api/v1/partner/bookings", map[string]any{"name": "أبو حسن", "phone": "07901112299",
		"services": []string{svc}, "governorate": "مدينة الخيال", "address": "حي الحسين"}); c != 400 || !bytes.Contains(body, []byte("/api/v1/partner/governorates")) {
		t.Errorf("TestAccept_Bookings_PartnerGovernorate: محافظة مو معروفة لازم 400 ويا وين الرموز: %d %s", c, body)
	}
}
