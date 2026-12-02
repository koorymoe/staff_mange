// Package apptest — بيئة اختبار مشتركة للتطبيقات: قاعدة نظيفة، الأساس (الحسابات، الهيكل، الصلاحيات)
// مربوط، والمالك داخل. كل تطبيق جديد يربط نفسه بـmount ويستعمل Call/Must/Expect.
package apptest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/authz"
	"alamani/internal/apps/org"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/dbtest"
)

type Env struct {
	T       *testing.T
	DB      *sql.DB
	Srv     http.Handler
	Acc     *accounts.Service
	Org     *org.Service
	Eng     *authz.Engine
	Owner   string // توكن المالك
	OwnerID string
}

// Setup يفتح قاعدة نظيفة ويربط الأساس + تطبيقك (mount).
func Setup(t *testing.T, mount func(rt *core.Router, e *Env)) *Env {
	conn := dbtest.Open(t)
	e := &Env{T: t, DB: conn, Acc: accounts.New(conn), Org: org.New(conn), Eng: authz.NewEngine(conn)}
	e.Org.Guard = e.Eng
	rt := core.NewRouter(e.Eng, audit.Recorder{DB: conn})
	accounts.Mount(rt, e.Acc)
	org.Mount(rt, e.Org)
	authz.Mount(rt, authz.New(conn, e.Eng))
	if mount != nil {
		mount(rt, e)
	}
	e.Srv = e.Acc.Authenticate(rt)
	if _, err := e.Acc.EnsureOwner(context.Background(), "boss", "المالك", "Strong-pass-2026"); err != nil {
		t.Fatal(err)
	}
	e.Owner = e.Login("boss", "Strong-pass-2026")
	_, me := e.Call(e.Owner, "GET", "/api/v1/me", nil)
	e.OwnerID = me["id"].(string)
	return e
}

// OwnerActor المالك كممثل (للنداء المباشر على الخدمات).
func (e *Env) OwnerActor() core.Actor {
	return core.Actor{Kind: core.Staff, ID: e.OwnerID, IsOwner: true}
}

// Call طلب على الـAPI. الرد مصفوفة = {"list": [...]}.
func (e *Env) Call(tok, method, path string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	var out map[string]any
	if json.Unmarshal(w.Body.Bytes(), &out) != nil {
		var arr []any
		json.Unmarshal(w.Body.Bytes(), &arr)
		out = map[string]any{"list": arr}
	}
	return w.Code, out
}

// Must الرد لازم يكون want، وإلا الاختبار يوقف.
func (e *Env) Must(tok string, want int, method, path string, body any) map[string]any {
	e.T.Helper()
	code, out := e.Call(tok, method, path, body)
	if code != want {
		e.T.Fatalf("%s %s: %d (المتوقع %d) %v", method, path, code, want, out)
	}
	return out
}

// Expect مثل Must بس يكمل (ويكتب السبب).
func (e *Env) Expect(tok string, want int, method, path string, body any, why string) {
	e.T.Helper()
	if code, out := e.Call(tok, method, path, body); code != want {
		e.T.Errorf("%s: %s %s = %d (المتوقع %d) %v", why, method, path, code, want, out)
	}
}

func (e *Env) Login(u, p string) string {
	_, out := e.Call("", "POST", "/api/v1/auth/login", map[string]string{"username": u, "password": p})
	tok, _ := out["token"].(string)
	return tok
}

// Staff يفتح حساب موظف ويدخله.
func (e *Env) Staff(user, name string) (id, tok string) {
	e.T.Helper()
	a, err := e.Acc.CreateStaff(context.Background(), e.OwnerActor(),
		accounts.NewStaff{Username: user, DisplayName: name, Password: "Secret-pass-1"}, "")
	if err != nil {
		e.T.Fatal(err)
	}
	return a.ID, e.Login(user, "Secret-pass-1")
}

// Day تاريخ اليوم ± أيام بصيغة YYYY-MM-DD.
func Day(off int) string { return clock.Format(clock.Day(time.Now()).AddDate(0, 0, off)) }

// Unit ينشئ هيكل فعال بسيط: الشركة ← الوحدات المطلوبة، ويرجع رقم كل وحدة بكودها ونسخة الهيكل.
func (e *Env) Unit(codes ...string) map[string]string {
	e.T.Helper()
	v := e.Must(e.Owner, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل الاختبار"})
	vid := v["id"].(string)
	root := e.Must(e.Owner, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	out := map[string]string{"_version": vid, "_root": root}
	for _, c := range codes {
		out[c] = e.Must(e.Owner, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "unit", "code": c, "nameAr": "وحدة " + c})["id"].(string)
	}
	return out
}
