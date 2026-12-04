// Package httpx — مساعدات الرد والقراءة. كل رد JSON، وكل خطأ {"error": "<عربي>"}.
package httpx

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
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
func Decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("البيانات مو صحيحة: " + err.Error())
	}
	return nil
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
		Error(w, http.StatusNotFound, nf.Msg)
	case errors.As(err, &ue):
		Error(w, http.StatusBadRequest, ue.Msg)
	case strings.Contains(err.Error(), "invalid input syntax for type uuid"):
		// مراجعة 12-04 (ثانية): معرّف مو بصيغته (من الرابط) = مو موجود — 404 مثل كل الرفض، مو 500
		Error(w, http.StatusNotFound, "مو موجود")
	default:
		log.Printf("خطأ داخلي: %v", err)
		Error(w, http.StatusInternalServerError, "صار خطأ بالسيرفر")
	}
}
