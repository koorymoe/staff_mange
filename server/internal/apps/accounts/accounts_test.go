package accounts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	// حتى الصحيحة ما تفتح وقت القفل — من نفس الجهاز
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

// from يرسل طلب دخول من عنوان معيّن (وهيدرات إضافية).
func (e *env) from(remote string, body string, hdr map[string]string) (int, map[string]any) {
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(body))
	req.RemoteAddr = remote
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func loginBody(u, p string) string {
	b, _ := json.Marshal(map[string]string{"username": u, "password": p})
	return string(b)
}

// مراجعة الهجوم C11: الغريب اللي يغلط 5 مرات يقفل نفسه بس — صاحب الحساب (حتى المالك)
// يدخل بكلمة سره من جهازه. القفل ما يتجاوز بالتبديل بين أسماء كبيرة وصغيرة.
func TestFix_C11_LockoutIsPerSourceNotPerAccount(t *testing.T) {
	e := setup(t)
	for i := 0; i < 5; i++ {
		e.from("198.51.100.66:1000", loginBody("OWNER", "nope-nope-1"), nil)
	}
	if code, _ := e.from("198.51.100.66:2000", loginBody("owner", "Boss-pass-12345"), nil); code != 429 {
		t.Errorf("المهاجم نفسه لازم يبقى مقفول (حتى بالصحيحة): %d", code)
	}
	if code, out := e.from("203.0.113.5:3000", loginBody("owner", "Boss-pass-12345"), nil); code != 200 {
		t.Fatalf("TestFix_C11: المالك انقفل من جهازه بسبب غريب: %d %v", code, out)
	}
	// والدخول الصحيح ما يفتح قفل المهاجم
	if code, _ := e.from("198.51.100.66:4000", loginBody("owner", "nope-nope-2"), nil); code != 429 {
		t.Errorf("قفل المهاجم انفتح بدخول صاحب الحساب: %d", code)
	}
}

// مراجعة الهجوم C25، C36: القفل نفسه للاسم الموجود واللي مو موجود — ما يكشف الحسابات.
func TestFix_C25_C36_LockoutDoesNotRevealAccounts(t *testing.T) {
	e := setup(t)
	seq := func(remote, user string) (codes []int, msgs []any) {
		for i := 0; i < 6; i++ {
			c, out := e.from(remote, loginBody(user, "totally-wrong-pw"), nil)
			codes, msgs = append(codes, c), append(msgs, out["error"])
		}
		return
	}
	realC, realM := seq("198.51.100.1:1", "owner")
	ghostC, ghostM := seq("198.51.100.2:1", "zzz_no_such_user_xyz")
	if fmt.Sprint(realC, realM) != fmt.Sprint(ghostC, ghostM) {
		t.Errorf("TestFix_C25_C36: الموجود %v %v ≠ مو الموجود %v %v", realC, realM, ghostC, ghostM)
	}
	if realC[4] != 429 {
		t.Errorf("الخامسة لازم تقفل: %v", realC)
	}
}

// مراجعة الهجوم C11 (تزامن): 20 محاولة غلط بنفس اللحظة من نفس الجهاز — بس 5 تنفحص، والباقي مقفول.
func TestFix_C11_ConcurrentGuessesStayWithinLimit(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := map[error]int{}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.Login(context.Background(), "owner", "nope-nope-1", "198.51.100.77", "")
			mu.Lock()
			got[err]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	var checked int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE outcome = 'denied' AND reason = 'bad_password'`).Scan(&checked)
	if checked != 5 || got[accounts.ErrBadLogin] != 4 || got[accounts.ErrLocked] != 16 {
		t.Errorf("TestFix_C11_Concurrent: انفحصت %d، النتائج %v", checked, got)
	}
	if _, err := e.svc.Login(context.Background(), "owner", "Boss-pass-12345", "198.51.100.77", ""); err != accounts.ErrLocked {
		t.Errorf("بعد التخمين المتزامن الجهاز لازم مقفول: %v", err)
	}
	if _, err := e.svc.Login(context.Background(), "owner", "Boss-pass-12345", "203.0.113.9", ""); err != nil {
		t.Errorf("المالك من جهازه: %v", err)
	}
}

// مراجعة الهجوم C37: حد الدخول (10 بالدقيقة) ما يتجاوز بكتابة X-Real-IP مختلف كل مرة.
func TestFix_C37_LoginLimiterIgnoresSpoofedRealIP(t *testing.T) {
	e := setup(t)
	limited := 0
	for i := 0; i < 15; i++ {
		code, _ := e.from(fmt.Sprintf("127.0.0.1:%d", 40000+i), loginBody("enum_target", "x"), map[string]string{"X-Real-IP": fmt.Sprintf("10.3.0.%d", i+1)})
		if code == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Error("TestFix_C37: X-Real-IP المزوّر كسر حد الدخول")
	}
	var spoofed int
	e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE ip LIKE '10.3.0.%'`).Scan(&spoofed)
	if spoofed != 0 {
		t.Errorf("TestFix_C37: عنوان مزوّر انكتب بالسجل (%d)", spoofed)
	}
}

// مراجعة الهجوم L24: فورم من موقع ثاني (text/plain، أو Sec-Fetch-Site: cross-site) ما يگدر يدخّل
// متصفح الضحية بحساب المهاجم — والشي الزايد بعد الـJSON مرفوض.
func TestFix_L24_LoginRefusesCrossSiteForms(t *testing.T) {
	e := setup(t)
	body := loginBody("owner", "Boss-pass-12345")
	if c, _ := e.from("198.51.100.20:1", body+"=junktrailing", map[string]string{"Content-Type": "text/plain"}); c != 403 {
		t.Errorf("TestFix_L24 text/plain: %d", c)
	}
	if c, _ := e.from("198.51.100.20:1", body, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); c != 403 {
		t.Errorf("TestFix_L24 form: %d", c)
	}
	if c, _ := e.from("198.51.100.20:1", body, map[string]string{"Sec-Fetch-Site": "cross-site"}); c != 403 {
		t.Errorf("TestFix_L24 cross-site: %d", c)
	}
	if c, _ := e.from("198.51.100.20:1", body+"=junktrailing", nil); c != 400 {
		t.Errorf("TestFix_L24 زايد بعد الـJSON: %d", c)
	}
	if c, out := e.from("198.51.100.20:1", body, map[string]string{"Content-Type": "application/json; charset=utf-8", "Sec-Fetch-Site": "same-origin"}); c != 200 {
		t.Errorf("الدخول العادي من الواجهة: %d %v", c, out)
	}
}

// مراجعة الهجوم L24 (الجولة الثانية): fetch بـBlob بلا نوع يطلع بلا Content-Type وبلا preflight —
// لو المتصفح ما يرسل Sec-Fetch-Site (سفاري القديم) چان يعبر. بلا نوع ويا Origin = مرفوض.
func TestFix_L24_BrowserLoginWithoutContentTypeRefused(t *testing.T) {
	e := setup(t)
	body := loginBody("owner", "Boss-pass-12345")
	if c, _ := e.from("198.51.100.21:1", body, map[string]string{"Content-Type": "", "Origin": "https://evil.example"}); c != 403 {
		t.Errorf("TestFix_L24 بلا Content-Type ويا Origin: %d", c)
	}
	if c, out := e.from("198.51.100.21:1", body, map[string]string{"Content-Type": ""}); c != 200 {
		t.Errorf("برنامج بلا متصفح (بلا نوع وبلا Origin): %d %v", c, out)
	}
	if c, out := e.from("198.51.100.21:1", body, map[string]string{"Origin": "http://localhost:8080"}); c != 200 {
		t.Errorf("الواجهة (JSON ويا Origin): %d %v", c, out)
	}
}

// مراجعة الهجوم C25، C36 (الجولة الثانية): وقت القفل الاسم الموجود چان يكتب سطر بالسجل واللي مو موجود لا —
// فرق ملي ثانية يكشف الحسابات. هسه الاثنين نفس الشغل: سطر «locked» لكل محاولة، وسطر لكل غلطة.
func TestFix_C25_C36_LockedPathSameWork(t *testing.T) {
	e := setup(t)
	for i := 0; i < 7; i++ {
		e.from("198.51.100.31:1", loginBody("owner", "totally-wrong-pw"), nil)
		e.from("198.51.100.32:1", loginBody("zzz_no_such_user_xyz", "totally-wrong-pw"), nil)
	}
	count := func(q string) (n int) {
		e.svc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'accounts.login' AND outcome = 'denied' AND ` + q).Scan(&n)
		return
	}
	realLocked, ghostLocked := count(`reason = 'locked' AND actor_id IS NOT NULL`), count(`reason = 'locked' AND actor_kind = 'anonymous'`)
	realBad, ghostBad := count(`reason = 'bad_password'`), count(`reason = 'unknown_user'`)
	if realLocked != 2 || ghostLocked != realLocked || realBad != 5 || ghostBad != realBad {
		t.Errorf("TestFix_C25_C36_LockedPathSameWork: مقفول %d/%d · غلط %d/%d", realLocked, ghostLocked, realBad, ghostBad)
	}
	var u string
	e.svc.DB.QueryRow(`SELECT changes->>'usernameTag' FROM audit_log WHERE reason = 'unknown_user' LIMIT 1`).Scan(&u)
	if !strings.HasPrefix(u, "h:") {
		t.Errorf("بصمة الاسم المجرّب ما انسجلت: %q", u)
	}
}

// مراجعة الهجوم C25، C36 (الجولة ٤): اللي يكتب كلمة السر بخانة الاسم — النص ما ينحفظ بالسجل أبداً
// (لا بالسطر «unknown_user» ولا «locked»)، بس بصمة ثابتة تربط التكرار.
func TestFix_C25_C36_UnknownUsernameNeverStoredInClear(t *testing.T) {
	e := setup(t)
	typed := "Demo-try-123"
	for i := 0; i < 7; i++ {
		e.from("198.51.100.41:1", loginBody(typed, typed), nil)
	}
	e.from("198.51.100.42:1", loginBody("other-guess-456", "x"), nil)
	rows, err := e.svc.DB.Query(`SELECT changes::text, changes->>'usernameTag', reason FROM audit_log
		WHERE action = 'accounts.login' AND actor_kind = 'anonymous' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tags := map[string]int{}
	n := 0
	for rows.Next() {
		var ch, tag, reason string
		rows.Scan(&ch, &tag, &reason)
		n++
		if l := strings.ToLower(ch); strings.Contains(l, "demo-try") || strings.Contains(l, "other-guess") {
			t.Errorf("TestFix_C25_C36: النص المكتوب انحفظ بالسجل (%s): %s", reason, ch)
		}
		if !strings.HasPrefix(tag, "h:") || len(tag) != 18 {
			t.Errorf("TestFix_C25_C36: بصمة غلط %q", tag)
		}
		tags[tag]++
	}
	if n != 8 || len(tags) != 2 {
		t.Errorf("TestFix_C25_C36: لازم 8 أسطر وبصمتين (نفس الاسم = نفس البصمة): %d %v", n, tags)
	}
	// المفتاح من سر السيرفر: نفس السر = نفس البصمة بين تشغيلين، وسر ثاني = بصمة ثانية
	tagOf := func(secret, ip string) (tag string) {
		e.svc.SetLoginKey(secret)
		e.from(ip+":1", loginBody(typed, "x"), nil)
		e.svc.DB.QueryRow(`SELECT changes->>'usernameTag' FROM audit_log WHERE ip = $1 ORDER BY id DESC LIMIT 1`, ip).Scan(&tag)
		return
	}
	a, b, c := tagOf("server-secret-AAAAAAAAAAAAAAAAAAAAAAAAAAAA", "198.51.100.43"), tagOf("server-secret-AAAAAAAAAAAAAAAAAAAAAAAAAAAA", "198.51.100.44"), tagOf("server-secret-BBBBBBBBBBBBBBBBBBBBBBBBBBBB", "198.51.100.45")
	if a == "" || a != b || a == c {
		t.Errorf("TestFix_C25_C36: البصمة ما تتبع سر السيرفر: %q %q %q", a, b, c)
	}
}

// الأسطر القديمة (قبل الإصلاح) بيها الاسم واضح — الترحيل يبدله ببصمة بلا حذف، والسجل يرجع ما يتعدل.
func TestFix_C25_C36_MigrationRedactsOldRows(t *testing.T) {
	e := setup(t)
	db := e.svc.DB
	for _, q := range []string{`ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_change`,
		`INSERT INTO audit_log (actor_kind, action, outcome, reason, ip, changes) VALUES
			('anonymous','accounts.login','denied','unknown_user','10.0.0.1','{"username":"my-secret-pass-1"}'),
			('anonymous','accounts.login','denied','locked','10.0.0.1','{"username":"my-secret-pass-1"}'),
			('anonymous','accounts.login','denied','unknown_user','10.0.0.2','{"username":"another-typo"}')`,
		`ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_change`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var before int
	db.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&before)
	if _, err := db.Exec(accounts.RedactLoginNamesSQL); err != nil {
		t.Fatal(err)
	}
	var after, clear, distinct int
	db.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&after)
	db.QueryRow(`SELECT count(*) FROM audit_log WHERE changes::text LIKE '%secret-pass%' OR changes::text LIKE '%another-typo%' OR changes ? 'username'`).Scan(&clear)
	db.QueryRow(`SELECT count(DISTINCT changes->>'usernameTag') FROM audit_log WHERE ip IN ('10.0.0.1','10.0.0.2') AND changes->>'usernameTag' LIKE 'o:%'`).Scan(&distinct)
	if after != before || clear != 0 || distinct != 2 {
		t.Errorf("TestFix_C25_C36 الترحيل: قبل %d بعد %d · واضح %d · بصمات %d", before, after, clear, distinct)
	}
	if _, err := db.Exec(`UPDATE audit_log SET reason = 'x'`); err == nil {
		t.Error("TestFix_C25_C36: السجل صار يتعدل بعد الترحيل!")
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

// مراجعة الهجوم L4: الاسم الظاهر بلا حروف اتجاه (RLO…) وصفرية العرض — بالفتح وبالتعديل.
func TestFix_L4_DisplayNameClean(t *testing.T) {
	e := setup(t)
	owner := e.login("owner", "Boss-pass-12345")
	code, out := e.do("POST", "/api/v1/accounts", owner, map[string]string{"username": "sara", "displayName": "سارة\u202e علي\u200b", "password": "Secret-pass-12"})
	if code != 201 || out["displayName"] != "سارة علي" {
		t.Fatalf("TestFix_L4_Create: %d %q", code, out["displayName"])
	}
	id := out["id"].(string)
	if code, out := e.do("PUT", "/api/v1/accounts/"+id+"/contact", owner, map[string]string{"displayName": "سارة\u2066 حسن\ufeff"}); code != 200 || out["displayName"] != "سارة حسن" {
		t.Errorf("TestFix_L4_Edit: %d %q", code, out["displayName"])
	}
	if code, _ := e.do("POST", "/api/v1/accounts", owner, map[string]string{"username": "ghost", "displayName": "\u200b\u202e\u200b", "password": "Secret-pass-12"}); code != 400 {
		t.Errorf("TestFix_L4_InvisibleOnly: %d", code)
	}
	var stored string
	e.svc.DB.QueryRow(`SELECT display_name FROM accounts WHERE id = $1`, id).Scan(&stored)
	if strings.ContainsAny(stored, "\u202e\u200b\u2066\ufeff") {
		t.Errorf("TestFix_L4_Stored: %q", stored)
	}
}

// مراجعة الهجوم L18: كذا سيرفر يشتغلون سوا على قاعدة جديدة — واحد يفتح المالك والباقي بلا خطأ.
func TestFix_L18_ConcurrentEnsureOwner(t *testing.T) {
	conn := dbtest.Open(t)
	svc := accounts.New(conn)
	const n = 5
	var wg sync.WaitGroup
	made := make([]bool, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			made[i], errs[i] = svc.EnsureOwner(context.Background(), "owner", "المالك", "Boss-pass-12345")
		}(i)
	}
	close(start)
	wg.Wait()
	k := 0
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Errorf("TestFix_L18 سيرفر %d طاح: %v", i, errs[i])
		}
		if made[i] {
			k++
		}
	}
	var owners int
	conn.QueryRow(`SELECT count(*) FROM accounts WHERE is_owner`).Scan(&owners)
	if k != 1 || owners != 1 {
		t.Errorf("TestFix_L18: فتحوا %d، المالكين %d", k, owners)
	}
}
