package httpx

import (
	"errors"
	"net/http/httptest"
	"testing"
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
