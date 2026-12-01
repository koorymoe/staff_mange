package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// إذا الحساب فشل لازم يرجع خطأ — مو جواب فاضي ينقري «ماكو تقييم».
func TestMineReturnsErrorWhenScoreFails(t *testing.T) {
	db, err := sqlx.Open("postgres", "postgres://x:x@127.0.0.1:1/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := service.NewMatrixScoreService(repository.NewMatrixScoreRepository(db), nil, nil, nil)
	w := httptest.NewRecorder()
	NewStaffScoreHandler(svc).Mine(w, httptest.NewRequest("GET", "/api/staff-score/me", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("المتوقع 500، رجع %d: %s", w.Code, w.Body.String())
	}
}
