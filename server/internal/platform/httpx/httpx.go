// Package httpx — مساعدات الرد والقراءة. كل رد JSON، وكل خطأ {"error": "<عربي>"}.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq/pqerror"
)

const MaxBody = 1 << 20 // 1MB — أكبر من هيچ = رفض

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// Decode يقرا JSON بصرامة: حقل مو معروف = خطأ (حتى ما تمر بيانات غلط بصمت).
// مراجعة الهجوم: الرسالة عربية بلا أسماء الهياكل وأنواع Go (L19، L29)، وشي بعد الـJSON = رفض (L24)،
// وحرف NUL بأي نص = رفض (L15 — القاعدة ما تقبله وچان يطلع 500).
func Decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeErr(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return badInput("شي زايد بعد البيانات")
	}
	if hasNUL(reflect.ValueOf(dst), 0) {
		return badInput("بالنص حرف مو مسموح")
	}
	return nil
}

var (
	timeType = reflect.TypeOf(time.Time{})
	rawType  = reflect.TypeOf(json.RawMessage{})
)

func badInput(why string) error { return errors.New("البيانات مو صحيحة: " + why) }

// decodeErr يترجم خطأ JSON لعربي يذكر اسم الحقل بس.
func decodeErr(err error) error {
	var te *json.UnmarshalTypeError
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &te) && te.Field != "":
		f := te.Field
		if i := strings.LastIndex(f, "."); i >= 0 {
			f = f[i+1:]
		}
		return badInput("الحقل ‹" + f + "› نوعه غلط")
	case errors.As(err, &mbe):
		return badInput("الطلب كبير هواية")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return badInput("حقل مو معروف " + strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`))
	}
	return badInput("مو بصيغة JSON")
}

func hasNUL(v reflect.Value, depth int) bool {
	if depth > 32 || v.Type() == timeType {
		return false
	}
	depth++
	switch v.Kind() {
	case reflect.String:
		return strings.ContainsRune(v.String(), 0)
	case reflect.Pointer, reflect.Interface:
		return !v.IsNil() && hasNUL(v.Elem(), depth)
	case reflect.Struct:
		for i := range v.NumField() {
			if hasNUL(v.Field(i), depth) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type() == rawType { // json.RawMessage: نصه بعده مشفّر — نقراه
			var x any
			return json.Unmarshal(v.Bytes(), &x) == nil && hasNUL(reflect.ValueOf(&x), depth)
		}
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return false
		}
		for i := range v.Len() {
			if hasNUL(v.Index(i), depth) {
				return true
			}
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			if hasNUL(it.Key(), depth) || hasNUL(it.Value(), depth) {
				return true
			}
		}
	}
	return false
}

// UserError خطأ موجّه للمستخدم (عربي) — ينرد 400 بنصه. NotFound ينرد 404.
type UserError struct{ Msg string }

func (e UserError) Error() string { return e.Msg }

type NotFound struct{ Msg string }

func (e NotFound) Error() string { return e.Msg }

// Fail يرد على أي خطأ: المستخدم يشوف رسالته، والداخلي يتسجل وينرد بعبارة عامة.
func Fail(w http.ResponseWriter, err error) {
	var ue UserError
	var nf NotFound
	switch {
	case errors.As(err, &nf):
		Error(w, http.StatusNotFound, plain(nf.Msg))
	case errors.As(err, &ue):
		Error(w, http.StatusBadRequest, plain(ue.Msg))
	case strings.Contains(err.Error(), "invalid input syntax for type uuid"):
		// مراجعة 12-04 (ثانية): معرّف مو بصيغته (من الرابط) = مو موجود — 404 مثل كل الرفض، مو 500
		Error(w, http.StatusNotFound, "مو موجود")
	case badText(err):
		// مراجعة الهجوم L15: NUL بنص أو بحث — القاعدة ترفضه (22021، 22P05) = 400 مو 500
		Error(w, http.StatusBadRequest, "البيانات مو صحيحة: بالنص حرف مو مسموح")
	case hasState(err, "22003"):
		// مراجعة الهجوم L16: رقم أكبر من العمود (سنة، عداد، رقم مادة…) = 400 مو 500.
		// ينكتب بالسجل هم — يمكن السبب حسبة من عدنا مو إدخال المستخدم (جولة ٣)
		log.Printf("رقم برّا الحد (رجع 400): %v", err)
		Error(w, http.StatusBadRequest, "البيانات مو صحيحة: رقم برّا الحد")
	case hasState(err, "23514"):
		// مراجعة الهجوم L16: قيد CHECK ما انمسك بالخدمة = 400 مو 500 — وبالسجل حتى ينمسك بالخدمة
		log.Printf("قيد CHECK ما انمسك بالخدمة (رجع 400): %v", err)
		Error(w, http.StatusBadRequest, "البيانات مو صحيحة: قيمة برّا المسموح")
	default:
		log.Printf("خطأ داخلي: %v", err)
		Error(w, http.StatusInternalServerError, "صار خطأ بالسيرفر")
	}
}

var sqlState = regexp.MustCompile(` \([0-9A-Z]{5}\)$`)

// plain يشيل رمز SQLSTATE اللي يلصقه المشغّل بآخر رسالة الـtrigger — مثل «(P0001)» (L19، L48).
// بس رمز حقيقي من قائمة Postgres وبيه حرف (الجولة الثانية): رقم بين قوسين (مبلغ…) أو رمز من عدنا مثل «(AB12C)» يبقى.
func plain(msg string) string {
	if m := sqlState.FindString(msg); m != "" && strings.ContainsAny(m, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") &&
		pqerror.Code(m[2:7]).Name() != "" {
		return msg[:len(msg)-len(m)]
	}
	return msg
}

func badText(err error) bool {
	var st interface{ SQLState() string }
	if errors.As(err, &st) {
		if c := st.SQLState(); c == "22021" || c == "22P05" {
			return true
		}
	}
	m := err.Error()
	return strings.HasSuffix(m, "(22021)") || strings.HasSuffix(m, "(22P05)")
}

// hasState الخطأ من القاعدة بهالرمز (SQLSTATE).
func hasState(err error, code string) bool {
	var st interface{ SQLState() string }
	if errors.As(err, &st) && st.SQLState() == code {
		return true
	}
	return strings.HasSuffix(err.Error(), "("+code+")")
}
