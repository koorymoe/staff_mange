// Package httpx — مساعدات الرد والقراءة. كل رد JSON، وكل خطأ {"error": "<عربي>"}.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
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
