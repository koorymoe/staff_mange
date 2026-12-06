package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// (مراجعة 12-06) أكواد الأخطاء: إدخال غلط 400، حجز مو موجود 404، ورفض التحويل 400 بنص مفهوم.
// يحتاج TEST_DATABASE_URL (قاعدة خاصة).
func TestShiftDetailsAndDecorErrors_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'smh-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'smh-%'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('smh-cu', 'زبون تجربة', '07700012199')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "amountCollected", "completedAt")
		VALUES ('smh-b1', 'SMH-B1', 'smh-cu', 'COMPLETED', 50000, now())`)

	cc := NewCompanyCostsHandler(service.NewCompanyCosts(db))
	get := func(h http.HandlerFunc, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodGet, target, nil))
		return w
	}
	for target, want := range map[string]int{
		"/x?month=2026-12&shift=NIGHT":   http.StatusBadRequest,
		"/x?month=bad&shift=MORNING":     http.StatusBadRequest,
		"/x?month=2026-12&shift=MORNING": http.StatusOK,
	} {
		if w := get(cc.ShiftMoney, target); w.Code != want {
			t.Errorf("shift-details %s: %d (المطلوب %d) %s", target, w.Code, want, w.Body.String())
		}
	}
	if w := get(cc.EmployeeMoney, "/x?month=bad&employeeId=x"); w.Code != http.StatusBadRequest {
		t.Errorf("employee-details شهر غلط: %d", w.Code)
	}

	bh := NewBookingHandler(service.NewBookingService(repository.NewBookingRepository(db), nil, nil, nil, nil, nil), nil)
	put := func(id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, "/api/bookings/"+id+"/internal-decor", bytes.NewBufferString(`{"on":true,"reason":"تجربة"}`))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		bh.MarkInHouseDecor(w, r)
		return w
	}
	if w := put("smh-nope"); w.Code != http.StatusNotFound {
		t.Errorf("حجز مو موجود: %d %s", w.Code, w.Body.String())
	}
	if w := put("smh-b1"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "فلوس زبون") {
		t.Errorf("حجز زبون دافع: %d %s", w.Code, w.Body.String())
	}
}
