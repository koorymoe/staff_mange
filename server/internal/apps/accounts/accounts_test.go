package accounts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/dbtest"
)

type env struct {
	t   *testing.T
	srv http.Handler
	svc *accounts.Service
}

func setup(t *testing.T) *env {
	conn := dbtest.Open(t)
	svc := accounts.New(conn)
	rt := core.NewRouter(core.DenyAll{}, audit.Recorder{DB: conn})
	accounts.Mount(rt, svc)
	if _, err := svc.EnsureOwner(context.Background(), "owner", "المالك", "Boss-pass-12345"); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, srv: svc.Authenticate(rt), svc: svc}
}

// do يرسل طلب ويرجع الكود والجسم. token فاضي = بلا دخول.
func (e *env) do(method, path, token string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) login(user, pw string) string {
	code, out := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": user, "password": pw})
	if code != 200 {
		e.t.Fatalf("دخول %s: %d %v", user, code, out)
	}
	return out["token"].(string)
}

func TestOwnerFlow(t *testing.T) {
	e := setup(t)
	owner := e.login("OWNER", "Boss-pass-12345") // اسم المستخدم ما يفرق كبير وصغير

	code, me := e.do("GET", "/api/v1/me", owner, nil)
	if code != 200 || me["isOwner"] != true {
		t.Fatalf("me: %d %v", code, me)
	}
	if _, has := me["passwordHash"]; has {
		t.Fatal("الـhash طلع بالرد!")
	}

	// المالك يفتح حساب موظف — والبيانات الغلط تنرفض بالعربي
	bad := []map[string]string{
		{"username": "ab", "displayName": "علي حسين", "password": "Secret-pass-1"},
		{"username": "ali.h", "displayName": "ع", "password": "Secret-pass-1"},
		{"username": "ali.h", "displayName": "علي حسين", "password": "short"},
		{"username": "ali.h", "displayName": "علي حسين", "password": "my-ali.h-pass", "phone": ""},
		{"username": "ali.h", "displayName": "علي حسين", "password": "Secret-pass-1", "phone": "12345"},
		{"username": "ali.h", "displayName": "علي حسين", "password": "Secret-pass-1", "email": "not-mail"},
	}
	for _, b := range bad {
		if code, out := e.do("POST", "/api/v1/accounts", owner, b); code != 400 {
			t.Errorf("بيانات غلط انقبلت %v: %d %v", b, code, out)
		}
	}
	code, created := e.do("POST", "/api/v1/accounts", owner, map[string]string{
		"username": "Ali.H", "displayName": "  علي   حسين ", "password": "Secret-pass-1", "phone": "+964 770 123 4567"})
	if code != 201 || created["username"] != "ali.h" || created["displayName"] != "علي حسين" || created["phone"] != "07701234567" {
		t.Fatalf("إنشاء: %d %v", code, created)
	}
	if code, _ := e.do("POST", "/api/v1/accounts", owner, map[string]string{"username": "ali.h", "displayName": "ثاني", "password": "Secret-pass-2"}); code != 400 {
		t.Errorf("اسم مكرر انقبل: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/accounts", owner, map[string]string{"username": "ali2", "displayName": "ثاني", "password": "Secret-pass-2", "phone": "07701234567"}); code != 400 {
		t.Errorf("هاتف مكرر انقبل: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/accounts", owner, map[string]any{"username": "x1x", "displayName": "اسم", "password": "Secret-pass-2", "role": "ADMIN"}); code != 400 {
		t.Errorf("حقل مو معروف انقبل: %d", code)
	}

	// الموظف: يشوف نفسه، بس ما يشوف القائمة ولا يفتح حسابات (المحرك يرفض) = 404
	emp := e.login("ali.h", "Secret-pass-1")
	if code, me := e.do("GET", "/api/v1/me", emp, nil); code != 200 || me["username"] != "ali.h" {
		t.Errorf("الموظف يشوف نفسه: %d", code)
	}
	for _, p := range []struct{ m, path string }{{"GET", "/api/v1/accounts"}, {"POST", "/api/v1/accounts"}} {
		if code, _ := e.do(p.m, p.path, emp, map[string]string{}); code != 404 {
			t.Errorf("الموظف وصل %s %s: %d", p.m, p.path, code)
		}
	}
	// بلا دخول = 401، وتوكن مزور = 401
	if code, _ := e.do("GET", "/api/v1/me", "", nil); code != 401 {
		t.Errorf("بلا دخول: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/me", "deadbeef", nil); code != 401 {
		t.Errorf("توكن مزور: %d", code)
	}

	// المالك ما يوقف نفسه، والإيقاف يحتاج سبب، والموقوف تنقطع جلسته وما يدخل
	ownerID := me["id"].(string)
	if code, _ := e.do("POST", "/api/v1/accounts/"+ownerID+"/active", owner, map[string]any{"active": false, "reason": "تجربة"}); code != 400 {
		t.Errorf("المالك وقف نفسه: %d", code)
	}
	id := created["id"].(string)
	if code, _ := e.do("POST", "/api/v1/accounts/"+id+"/active", owner, map[string]any{"active": false}); code != 400 {
		t.Errorf("إيقاف بلا سبب انقبل: %d", code)
	}
	if code, out := e.do("POST", "/api/v1/accounts/"+id+"/active", owner, map[string]any{"active": false, "reason": "ترك العمل"}); code != 200 || out["active"] != false {
		t.Fatalf("إيقاف: %d %v", code, out)
	}
	if code, _ := e.do("GET", "/api/v1/me", emp, nil); code != 401 {
		t.Errorf("جلسة الموقوف بقت شغالة: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "ali.h", "password": "Secret-pass-1"}); code != 401 {
		t.Errorf("الموقوف دخل: %d", code)
	}
	e.do("POST", "/api/v1/accounts/"+id+"/active", owner, map[string]any{"active": true})

	// تعيين كلمة سر جديدة يقطع الجلسات
	emp = e.login("ali.h", "Secret-pass-1")
	if code, _ := e.do("POST", "/api/v1/accounts/"+id+"/password", owner, map[string]string{"password": "Brand-new-pass-9"}); code != 200 {
		t.Fatal("تعيين كلمة السر")
	}
	if code, _ := e.do("GET", "/api/v1/me", emp, nil); code != 401 {
		t.Errorf("الجلسة القديمة بقت بعد تعيين كلمة السر: %d", code)
	}

	// تغيير كلمة سره هو: يحتاج القديمة، ويبقي جلسته الحالية
	emp = e.login("ali.h", "Brand-new-pass-9")
	other := e.login("ali.h", "Brand-new-pass-9")
	if code, _ := e.do("POST", "/api/v1/me/password", emp, map[string]string{"currentPassword": "wrong-wrong-1", "newPassword": "Another-pass-77"}); code != 400 {
		t.Errorf("غيّر بلا القديمة: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/me/password", emp, map[string]string{"currentPassword": "Brand-new-pass-9", "newPassword": "Another-pass-77"}); code != 200 {
		t.Fatal("تغيير كلمة السر")
	}
	if code, _ := e.do("GET", "/api/v1/me", emp, nil); code != 200 {
		t.Errorf("الجلسة الحالية انقطعت: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/me", other, nil); code != 401 {
		t.Errorf("الجلسة الثانية بقت: %d", code)
	}

	// الخروج
	if code, _ := e.do("POST", "/api/v1/auth/logout", emp, nil); code != 200 {
		t.Fatal("خروج")
	}
	if code, _ := e.do("GET", "/api/v1/me", emp, nil); code != 401 {
		t.Errorf("بعد الخروج الجلسة بقت: %d", code)
	}

	// السجل: كل شي انسجل، وما يتعدل ولا ينحذف
	var n int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n)
	if n < 10 {
		t.Errorf("السجل قليل: %d", n)
	}
	var denied int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE outcome = 'denied' AND action = 'accounts.list'`).Scan(&denied)
	if denied != 1 {
		t.Errorf("رفض المحرك ما انسجل: %d", denied)
	}
	if _, err := e.svc.DB.Exec(`DELETE FROM audit_log`); err == nil {
		t.Error("السجل انمسح!")
	}
	if _, err := e.svc.DB.Exec(`UPDATE audit_log SET reason = 'x'`); err == nil {
		t.Error("السجل تعدّل!")
	}
}

func TestLockout(t *testing.T) {
	e := setup(t)
	for i := 0; i < 4; i++ {
		if code, _ := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "owner", "password": "nope-nope-1"}); code != 401 {
			t.Fatalf("محاولة %d: %d", i, code)
		}
	}
	if code, _ := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "owner", "password": "nope-nope-1"}); code != 429 {
		t.Fatalf("الخامسة لازم تقفل: %d", code)
	}
	// حتى الصحيحة ما تفتح وقت القفل
	if code, _ := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "owner", "password": "Boss-pass-12345"}); code != 429 {
		t.Fatalf("القفل انفتح بكلمة السر الصحيحة: %d", code)
	}
	var lockedTries int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE outcome = 'denied' AND reason = 'locked'`).Scan(&lockedTries)
	if lockedTries != 1 { // مراجعة 12-04 (ثانية)
		t.Errorf("TestRule_LockedAttemptAudited: %d", lockedTries)
	}
	// بعد ربع ساعة يفتح
	e.svc.Now = func() time.Time { return time.Now().Add(16 * time.Minute) }
	if code, _ := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "owner", "password": "Boss-pass-12345"}); code != 200 {
		t.Fatalf("بعد القفل: %d", code)
	}
	// حساب مو موجود: نفس الرسالة
	_, a := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "ghost", "password": "whatever-1"})
	_, b := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": "owner", "password": "whatever-1"})
	if a["error"] != b["error"] {
		t.Errorf("الرسالة تكشف وجود الحساب: %v / %v", a, b)
	}
}

func TestDBRefusesBadRows(t *testing.T) {
	conn := dbtest.Open(t)
	bad := []string{
		`INSERT INTO accounts (kind, username, display_name, password_hash) VALUES ('boss','abc','اسم','h')`,
		`INSERT INTO accounts (kind, username, display_name, password_hash) VALUES ('staff','ABC','اسم','h')`,
		`INSERT INTO accounts (kind, username, display_name) VALUES ('staff','abc','اسم')`,
		`INSERT INTO accounts (kind, username, display_name, password_hash, phone) VALUES ('staff','abc','اسم','h','0770')`,
		`INSERT INTO accounts (kind, username, display_name, password_hash, active) VALUES ('staff','abc','اسم','h', false)`,
		`INSERT INTO accounts (kind, username, display_name, password_hash, is_owner) VALUES ('customer','abc','اسم','h', true)`,
	}
	for _, q := range bad {
		if _, err := conn.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
	conn.Exec(`INSERT INTO accounts (kind, username, display_name, password_hash, is_owner) VALUES ('staff','own1','اسم','h', true)`)
	if _, err := conn.Exec(`INSERT INTO accounts (kind, username, display_name, password_hash, is_owner) VALUES ('staff','own2','اسم','h', true)`); err == nil {
		t.Error("مالكين اثنين!")
	}
}

func TestNormPhone(t *testing.T) {
	for in, want := range map[string]string{"07701234567": "07701234567", "+964 770 123 4567": "07701234567", "٠٧٧٠١٢٣٤٥٦٧": "07701234567", "7701234567": "07701234567", "009647701234567": "07701234567", "0770": "", "abc": ""} {
		if got := accounts.NormPhone(in); got != want {
			t.Errorf("NormPhone(%q) = %q، المتوقع %q", in, got, want)
		}
	}
}

// القديم: «الإيميل: الموظف يضيفه بنفسه، والإدارة تكتبه» — والإدارة تعدّل الاسم والهاتف (بالسجل).
func TestContact(t *testing.T) {
	e := setup(t)
	owner := e.login("owner", "Boss-pass-12345")
	mk := func(user, phone string) string {
		code, out := e.do("POST", "/api/v1/accounts", owner, map[string]string{"username": user, "displayName": "موظف " + user, "phone": phone, "password": "Secret-pass-12"})
		if code != 201 {
			t.Fatalf("فتح %s: %d %v", user, code, out)
		}
		return out["id"].(string)
	}
	a, b := mk("sami", "07701112233"), mk("huda", "07701112244")
	code, out := e.do("PUT", "/api/v1/accounts/"+a+"/contact", owner, map[string]string{"displayName": "  سامي   علي ", "phone": "+964 770 111 2299", "email": "Sami@Example.com"})
	if code != 200 || out["displayName"] != "سامي علي" || out["phone"] != "07701112299" || out["email"] != "sami@example.com" {
		t.Fatalf("الإدارة تعدّل: %d %v", code, out)
	}
	if code, _ := e.do("PUT", "/api/v1/accounts/"+b+"/contact", owner, map[string]string{"displayName": "هدى", "email": "sami@example.com"}); code != 400 {
		t.Errorf("إيميل مكرر: %d", code)
	}
	if code, _ := e.do("PUT", "/api/v1/accounts/"+b+"/contact", owner, map[string]string{"displayName": "هدى", "phone": "07701112299"}); code != 400 {
		t.Errorf("هاتف مكرر: %d", code)
	}
	var ownerID string
	e.svc.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&ownerID)
	if code, _ := e.do("PUT", "/api/v1/accounts/"+ownerID+"/contact", owner, map[string]string{"displayName": "المالك"}); code != 400 {
		t.Errorf("المالك ما يتعدل من هنا: %d", code)
	}

	// الموظف: إيميله هو بس
	sami := e.login("sami", "Secret-pass-12")
	if code, _ := e.do("PUT", "/api/v1/me/email", sami, map[string]string{"email": "بلا@"}); code != 400 {
		t.Errorf("إيميل غلط: %d", code)
	}
	if code, out := e.do("PUT", "/api/v1/me/email", sami, map[string]string{"email": " New@Mail.iq "}); code != 200 || out["email"] != "new@mail.iq" {
		t.Errorf("إيميله: %d %v", code, out)
	}
	if code, _ := e.do("PUT", "/api/v1/accounts/"+b+"/contact", sami, map[string]string{"displayName": "تجربة"}); code != 404 {
		t.Errorf("موظف يعدّل غيره: %d (لازم 404)", code)
	}
	if code, out := e.do("PUT", "/api/v1/me/email", sami, map[string]string{"email": ""}); code != 200 || out["email"] != nil {
		t.Errorf("يشيل إيميله: %d %v", code, out)
	}
	var n int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action IN ('accounts.edit_contact','accounts.change_own_email') AND outcome = 'ok'`).Scan(&n)
	if n != 3 {
		t.Errorf("السجل: %d (لازم 3)", n)
	}
}
