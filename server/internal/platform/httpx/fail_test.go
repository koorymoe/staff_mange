package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lib/pq"
)

// مراجعة 12-04 (ثانية): معرّف مو بصيغته = 404 مثل باقي الرفض، مو 500.
func TestRule_BadUUIDIsNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	Fail(w, errors.New(`pq: invalid input syntax for type uuid: "abc"`))
	if w.Code != 404 {
		t.Errorf("TestRule_BadUUIDIsNotFound: %d", w.Code)
	}
	w = httptest.NewRecorder()
	Fail(w, errors.New("شي ثاني"))
	if w.Code != 500 {
		t.Errorf("باقي الأخطاء 500: %d", w.Code)
	}
}

func decodeBody(body string, dst any) error {
	return Decode(httptest.NewRequest("POST", "/", strings.NewReader(body)), dst)
}

// مراجعة الهجوم L19، L29: خطأ القراءة بلا أسماء هياكل Go وأنواعها — اسم الحقل بس.
func TestFix_L19_L29_DecodeErrorHidesGoInternals(t *testing.T) {
	type Address struct {
		LocalityID string `json:"localityId"`
	}
	var in struct {
		TypeID  string  `json:"typeId"`
		Address Address `json:"address"`
	}
	for body, field := range map[string]string{
		`{"typeId":5}`: "typeId",
		`{"address":{"localityId":999999999999999999999999999999}}`: "localityId",
		`{"nope":1}`: "nope",
		`{"typeId":`: "",
	} {
		err := decodeBody(body, &in)
		if err == nil {
			t.Fatalf("%s انقبل", body)
		}
		m := err.Error()
		for _, leak := range []string{"Go struct", "json:", "Address", "of type", "unmarshal"} {
			if strings.Contains(m, leak) {
				t.Errorf("TestFix_L19_L29: %s ← %q (بيه %q)", body, m, leak)
			}
		}
		if field != "" && !strings.Contains(m, field) {
			t.Errorf("اسم الحقل ما طلع: %s ← %q", body, m)
		}
	}
}

// مراجعة الهجوم L19، L48: رمز SQLSTATE «(P0001)» ما يطلع للمستخدم — والرقم العادي بين قوسين يبقى.
func TestFix_L48_NoSQLStateInUserMessage(t *testing.T) {
	for msg, want := range map[string]string{
		"الرصيد بهالموقع ما يكفي (P0001)": "الرصيد بهالموقع ما يكفي",
		"الحد الأقصى (50000)":             "الحد الأقصى (50000)",
	} {
		w := httptest.NewRecorder()
		Fail(w, UserError{Msg: msg})
		var out map[string]string
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 400 || out["error"] != want {
			t.Errorf("TestFix_L48: %q ← %d %q", msg, w.Code, out["error"])
		}
	}
	w := httptest.NewRecorder()
	Fail(w, fmt.Errorf("tx: %w", NotFound{Msg: "مو موجود (P0002)"}))
	if !strings.Contains(w.Body.String(), `"مو موجود"`) {
		t.Errorf("404: %s", w.Body.String())
	}
}

// مراجعة الهجوم L15: حرف NUL بنص الطلب = 400 بالعربي (مو 500)، وبالبحث (القاعدة ترفضه) = 400.
func TestFix_L15_NULIs400(t *testing.T) {
	type item struct {
		Note *string `json:"note"`
	}
	type body struct {
		Name  string          `json:"name"`
		Items []item          `json:"items"`
		Extra map[string]any  `json:"extra"`
		Raw   json.RawMessage `json:"raw"`
	}
	for _, b := range []string{
		`{"name":"\u0000x"}`,
		`{"items":[{"note":"a\u0000"}]}`,
		`{"extra":{"k":["\u0000"]}}`,
		`{"extra":{"\u0000":1}}`,
		`{"raw":{"a":"\u0000"}}`,
	} {
		if err := decodeBody(b, &body{}); err == nil || !strings.Contains(err.Error(), "حرف مو مسموح") {
			t.Errorf("TestFix_L15: %s ← %v", b, err)
		}
	}
	if err := decodeBody(`{"name":"عادي","items":[{"note":null}],"extra":{"a":1},"raw":{"a":"\\u0000"}}`, &body{}); err != nil {
		t.Errorf("نص عادي انرفض: %v", err)
	}
	for _, err := range []error{
		&pq.Error{Code: "22021", Message: `invalid byte sequence for encoding "UTF8": 0x00`},
		fmt.Errorf("list: %w", &pq.Error{Code: "22P05", Message: "unsupported Unicode escape sequence"}),
		errors.New(`pq: invalid byte sequence for encoding "UTF8": 0x00 (22021)`),
	} {
		w := httptest.NewRecorder()
		Fail(w, err)
		if w.Code != 400 {
			t.Errorf("TestFix_L15: %v ← %d", err, w.Code)
		}
	}
}

// مراجعة الهجوم L24: شي زايد بعد الـJSON (فورم text/plain من موقع ثاني) = رفض. المسافات بالآخر عادي.
func TestFix_L24_TrailingDataRejected(t *testing.T) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeBody(`{"username":"owner","password":"x"}=junktrailing`, &in); err == nil {
		t.Error("TestFix_L24: الزايد بعد الـJSON انقبل")
	}
	if err := decodeBody(`{"username":"a"}{"username":"b"}`, &in); err == nil {
		t.Error("TestFix_L24: جسمين انقبلوا")
	}
	if err := decodeBody("{\"username\":\"a\"}\n  ", &in); err != nil {
		t.Errorf("المسافة بالآخر انرفضت: %v", err)
	}
}

// مراجعة الهجوم L19 (الجولة الثانية): بس رمز SQLSTATE حقيقي ينشال — رمز من عدنا بآخر الرسالة يبقى.
func TestFix_L19_OnlyRealSQLStateStripped(t *testing.T) {
	for msg, want := range map[string]string{
		"رقم الوصل (AB12C)":    "رقم الوصل (AB12C)",
		"الموديل (X5000)":      "الموديل (X5000)",
		"ماكو هالسجل (P0002)":  "ماكو هالسجل",
		"بالنص شي غلط (22P02)": "بالنص شي غلط",
	} {
		if got := plain(msg); got != want {
			t.Errorf("TestFix_L19_OnlyRealSQLStateStripped: %q ← %q", msg, got)
		}
	}
}
