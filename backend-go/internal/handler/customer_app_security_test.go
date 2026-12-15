package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/mail"
)

// TestVerifyRejectsAlreadyVerified يحرس الثغرة الحرجة: POST /api/c/verify
// باسم مستخدم مؤكَّد مسبقاً (بلا رمز) چان يرجّع توكن جلسة صالح = استيلاء كامل
// على الحساب. بعد الإصلاح لازم يُرفض (400) ولا يُصدر أي توكن.
func TestVerifyRejectsAlreadyVerified(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	db.Exec(`DELETE FROM "CustomerAccount" WHERE id = 'sec-verified'`)
	db.MustExec(`INSERT INTO "CustomerAccount"(id, username, email, "passwordHash", name, phone, "emailVerifiedAt")
		VALUES ('sec-verified','sec_victim','sec_victim@example.org','x','الضحية','07800000000', now())`)
	defer db.Exec(`DELETE FROM "CustomerAccount" WHERE id = 'sec-verified'`)

	h := NewCustomerAppHandler(db, "test-secret-32chars-minimum-key!!", mail.FromEnv(), nil, nil, nil, nil, nil)

	// اسم المستخدم فقط، بلا رمز — نفس هجوم الاستيلاء.
	req := httptest.NewRequest(http.MethodPost, "/api/c/verify",
		strings.NewReader(`{"username":"sec_victim"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Verify(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("الحساب المؤكَّد لازم يُرفض بـ400، لكن رجع %d — الثغرة مفتوحة", rec.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if _, hasToken := body["token"]; hasToken {
		t.Fatalf("أُصدر توكن لحساب مؤكَّد بلا رمز — استيلاء كامل: %s", rec.Body.String())
	}
}

// TestUnderlyingKeyStripsThumbPrefix يحرس تجاوز حارس surveys/ عبر مصغّرة
// thumbs/wNNN/surveys/... — لازم يرجّع المفتاح الفعّال حتى الحارس ينطبق.
func TestUnderlyingKeyStripsThumbPrefix(t *testing.T) {
	cases := map[string]string{
		"thumbs/w320/surveys/abc.jpg.jpg": "surveys/abc.jpg", // مصغّرة كشف → المفتاح يبدي surveys/
		"thumbs/w640/work-photos/x.png.jpg": "work-photos/x.png",
		"surveys/abc.jpg":                   "surveys/abc.jpg", // مفتاح عادي ما يتغيّر
		"work-photos/x.png":                 "work-photos/x.png",
		"thumbs/notawidth/surveys/x.jpg":    "thumbs/notawidth/surveys/x.jpg", // مو عرض صحيح → كما هو
	}
	for in, want := range cases {
		if got := underlyingKey(in); got != want {
			t.Errorf("underlyingKey(%q) = %q، المتوقع %q", in, got, want)
		}
	}
	// الأهم: الحارس لازم ينطبق على مصغّرة الكشف.
	if !strings.HasPrefix(underlyingKey("thumbs/w320/surveys/secret.jpg.jpg"), "surveys/") {
		t.Fatal("مصغّرة الكشف تنلف على حارس surveys/ — الثغرة مفتوحة")
	}
}
