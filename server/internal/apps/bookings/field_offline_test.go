package bookings_test

// مراجعة الهجوم (12-06) — الميدان بلا نت: وقت الصور ما يسبق «بدء»، والرفع المتأخر يبين.

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apptest"
)

// TestFix_L38_FieldTimesSanity صورة «بعد الشغل» بوقت قبل «بدء» (أو 2020) تنرفض، والمرحلة/الصورة اللي وصلت متأخرة عن وقتها تتعلّم «رفع متأخر».
func TestFix_L38_FieldTimesSanity(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	back := atMorning(a.bk) // تثبيت اليوم 09:00 مهما كان وقت التشغيل (L35)
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(0), "start": "09:00", "leader": a.t1})
	back()
	// الحجز انسجل قبل 3 ساعات (حتى نگدر نرفع ضغطات قديمة — بلا نت)
	for _, q := range []string{`ALTER TABLE bookings DISABLE TRIGGER USER`, `UPDATE bookings SET created_at = now() - interval '3 hours' WHERE id = '` + b + `'`, `ALTER TABLE bookings ENABLE TRIGGER USER`} {
		if _, err := e.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	ago := func(min int) string {
		return time.Now().Add(-time.Duration(min) * time.Minute).UTC().Format(time.RFC3339)
	}
	stage := func(st, at string, extra map[string]any) {
		t.Helper()
		body := map[string]any{"stage": st, "at": at}
		for k, v := range extra {
			body[k] = v
		}
		e.Must(a.t1Tok, 200, "POST", "/api/v1/me/bookings/"+b+"/stages", body)
	}
	stage("received", ago(150), nil) // بلا نت: انضغطت قبل ساعتين ونص
	stage("materials", ago(140), nil)
	stage("departed", ago(130), map[string]any{"origin": "company"})
	stage("arrived", ago(120), nil)
	stage("started", ago(10), nil) // هاي بوقتها

	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 200)...)
	photo := func(want int, takenAt, why string) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", "after.jpg")
		fw.Write(append(jpeg, []byte(takenAt)...))
		mw.WriteField("takenAt", takenAt)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/bookings/"+b+"/photos", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+a.t1Tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("%s: %d %s", why, w.Code, w.Body.String())
		}
	}
	photo(400, "2020-01-01T00:00:00Z", "TestFix_L38_PhotoFrom2020")
	photo(400, ago(60), "TestFix_L38_PhotoBeforeStarted")
	photo(201, ago(5), "صورة بعد «بدء»")

	f := e.Must(a.omarTok, 200, "GET", "/api/v1/bookings/"+b, nil)["field"].(map[string]any)
	late := map[string]bool{}
	for _, s := range f["stages"].([]any) {
		m := s.(map[string]any)
		late[m["stage"].(string)] = m["lateUpload"] == true
		if _, ok := m["receivedAt"].(string); !ok {
			t.Errorf("TestFix_L38_ReceivedAtShown: %v", m)
		}
	}
	if !late["received"] || !late["arrived"] || late["started"] {
		t.Errorf("TestFix_L38_LateUploadFlag: %v (المتوقع القديمة متأخرة و«بدء» لا)", late)
	}
	ph := f["photos"].([]any)
	if len(ph) != 1 || ph[0].(map[string]any)["lateUpload"] != false {
		t.Errorf("TestFix_L38_PhotoNotLate: %v", ph)
	}
	raw, _ := json.Marshal(f)
	if !bytes.Contains(raw, []byte(`"lateUpload":true`)) {
		t.Errorf("الحقل lateUpload ما يطلع: %s", raw)
	}
}

// TestFix_C31_QueueReplayUnderOtherSession حركة طابور الجهاز تجي باسم صاحبها (?as=). إذا الكوكي صار لحساب ثاني
// (تبويب ثاني طلع ودخل غيره) ما تنكتب ولا تنرفض نهائي — 412 والحركة تبقى لصاحبها. وباسم صاحبها تنقبل عادي.
func TestFix_C31_QueueReplayUnderOtherSession(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	back := atMorning(a.bk)
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(0), "start": "09:00", "leader": a.t1})
	back()
	for _, q := range []string{`ALTER TABLE bookings DISABLE TRIGGER USER`, `UPDATE bookings SET created_at = now() - interval '1 hour' WHERE id = '` + b + `'`, `ALTER TABLE bookings ENABLE TRIGGER USER`} {
		if _, err := e.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	base := "/api/v1/me/bookings/" + b

	// جلسة الليدر، بس الحركة باسم حساب ثاني (t2) — ما تنكتب
	e.Must(a.t1Tok, 412, "POST", base+"/stages?as="+a.t2, map[string]any{"stage": "received", "at": now})
	e.Must(a.t1Tok, 412, "POST", base+"/report?as="+a.t2, map[string]any{"outcome": "complete"})
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("photo", "after.jpg")
	fw.Write(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 200)...))
	mw.WriteField("takenAt", now)
	mw.Close()
	req := httptest.NewRequest("POST", base+"/photos?as="+a.t2, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+a.t1Tok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 412 {
		t.Errorf("TestFix_C31_PhotoOtherAccount: %d %s", w.Code, w.Body.String())
	}
	var n int
	if err := e.DB.QueryRow(`SELECT (SELECT count(*) FROM booking_stages WHERE booking_id::text = $1) + (SELECT count(*) FROM booking_photos WHERE booking_id::text = $1)`, b).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("TestFix_C31_NothingWritten: %d سطر انكتب بجلسة الحساب الغلط", n)
	}

	// باسم صاحب الجلسة (أو بلا as — الضغط المباشر) تنقبل
	e.Must(a.t1Tok, 200, "POST", base+"/stages?as="+a.t1, map[string]any{"stage": "received", "at": now})
	e.Must(a.t1Tok, 200, "POST", base+"/stages", map[string]any{"stage": "materials", "at": now})
}
