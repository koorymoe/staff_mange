package gps_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"time"

	_ "alamani/internal/apps/bookings"
	_ "alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/gps"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// قبول النظام (assets) — GPS.md ١.٢–١.٣ المستمسكات ملفات خاصة (مسؤول الـGPS والمالك بس، وكل فتح ينسجل)،
// و٢.٢ صورة الفاتورة ويا التفعيل/التسليم. و٣.١: «ساري هسه» مميز عن السعر الجاي.
func TestFix_Accept_GPSFiles(t *testing.T) {
	var svc *gps.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = gps.New(e.DB)
		svc.Files = files.New(e.DB, t.TempDir())
		gps.Mount(rt, svc)
	})
	O := e.Owner
	day := func(off int) string { return clock.Format(clock.Day(time.Now()).AddDate(0, 0, off)) }
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day(0), "reason": "اختبار"})
	}
	seller, sellerTok := e.Staff("seller", "بياع")
	seller2, seller2Tok := e.Staff("seller2", "بياع ثاني")
	admin, adminTok := e.Staff("gpsadmin", "مسؤول الجي بي اس")
	sell := role("gps_sell", "gps.request")
	grant(seller, sell)
	grant(seller2, sell)
	grant(admin, role("gps_adm", "gps.manage", "gps.request"))
	var cust string
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'كرار حسن عباس جاسم', '07701119988') RETURNING id`).Scan(&cust)

	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{9}, 100)...)
	up := func(tok, path, kind string, want int) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("kind", kind)
		fw, _ := mw.CreateFormFile("file", "id.jpg")
		fw.Write(jpeg)
		mw.Close()
		req := httptest.NewRequest("POST", path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("رفع %s على %s: %d (المتوقع %d) %v", kind, path, w.Code, want, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	d1 := e.Must(sellerTok, 201, "POST", "/api/v1/gps/requests/devices", map[string]any{"customerId": cust, "kind": "device_only", "plan": "y1"})["id"].(string)
	// ١.٢ البايع يرفع وجه وظهر ويا طلبه — وغيره لا
	front := up(sellerTok, "/api/v1/gps/requests/devices/"+d1+"/files", "id_front", 201)
	up(sellerTok, "/api/v1/gps/requests/devices/"+d1+"/files", "id_back", 201)
	up(seller2Tok, "/api/v1/gps/requests/devices/"+d1+"/files", "id_front", 404)
	up(sellerTok, "/api/v1/gps/requests/devices/"+d1+"/files", "invoice", 400) // الفاتورة لمسؤول الـGPS
	// ١.٣ البايع ما يفتحها — مسؤول الـGPS والمالك بس، وكل فتح ينسجل
	e.Expect(sellerTok, 404, "GET", "/api/v1/gps/devices/"+d1+"/files/"+front, nil, "TestFix_Accept_GPS_1_3_SellerCannotOpen")
	for _, tok := range []string{adminTok, O} {
		req := httptest.NewRequest("GET", "/api/v1/gps/devices/"+d1+"/files/"+front, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), jpeg) {
			t.Errorf("TestFix_Accept_GPS_1_3_ManagerOpens: %d", w.Code)
		}
	}
	var opened int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'gps_device' AND target_id = $1 AND changes ? 'opened'`, d1).Scan(&opened)
	if opened != 2 {
		t.Errorf("TestFix_Accept_GPS_1_3_EveryOpenLogged: %d", opened)
	}
	dev := e.Must(adminTok, 200, "GET", "/api/v1/gps/devices/"+d1, nil)
	if fs := dev["files"].([]any); len(fs) != 2 {
		t.Errorf("الجهاز يبين ملفاته: %v", fs)
	}
	// المستمسكات تطلع ويا جهاز ثاني لنفس الزبون
	d2 := e.Must(sellerTok, 201, "POST", "/api/v1/gps/requests/devices", map[string]any{"customerId": cust, "kind": "device_only", "plan": "m3"})["id"].(string)
	if fs := e.Must(adminTok, 200, "GET", "/api/v1/gps/devices/"+d2, nil)["files"].([]any); len(fs) != 2 {
		t.Errorf("مستمسكات الزبون ويا جهازه الثاني: %v", fs)
	}
	e.Must(adminTok, 200, "GET", "/api/v1/gps/devices/"+d2+"/files/"+front, nil)

	// ٢.٢ الفاتورة: بعد الفحص، ويا التفعيل/التسليم
	up(adminTok, "/api/v1/gps/devices/"+d1+"/files", "invoice", 400) // لسه جديد
	e.Must(adminTok, 200, "POST", "/api/v1/gps/devices/"+d1+"/advance", map[string]any{"to": "checked"})
	inv := up(adminTok, "/api/v1/gps/devices/"+d1+"/files", "invoice", 201)
	e.Must(adminTok, 200, "POST", "/api/v1/gps/devices/"+d1+"/advance", map[string]any{"to": "activated", "deviceNo": "IMEI-778899"})
	e.Expect(adminTok, 404, "GET", "/api/v1/gps/devices/"+d2+"/files/"+inv, nil, "الفاتورة لجهازها بس")
	if _, err := e.DB.Exec(`DELETE FROM gps_files`); err == nil {
		t.Error("TestFix_Accept_GPS_FilesNoDelete")
	}

	// ٣.١ «ساري هسه» مميز عن الجاي
	e.Must(O, 201, "POST", "/api/v1/gps/prices", map[string]any{"plan": "y1", "amount": 150000, "validFrom": day(0), "reason": "سعر الموسم"})
	e.Must(O, 201, "POST", "/api/v1/gps/prices", map[string]any{"plan": "y1", "amount": 170000, "validFrom": day(30), "reason": "سعر الموسم الجاي"})
	cur, next := 0, 0
	for _, p := range e.Must(sellerTok, 200, "GET", "/api/v1/gps/prices", nil)["list"].([]any) {
		p := p.(map[string]any)
		if p["current"] == true {
			cur++
			if p["amount"].(float64) != 150000 {
				t.Errorf("الساري هسه: %v", p)
			}
		}
		if p["upcoming"] == true {
			next++
		}
	}
	if cur != 1 || next != 1 {
		t.Errorf("TestFix_Accept_GPS_PriceCurrent: ساري %d، جاي %d", cur, next)
	}
}
