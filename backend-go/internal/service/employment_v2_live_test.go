package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦ي (12-12): عقود الموظفين بقواعد v2 — مقارنة فقط.
func TestEmploymentV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() { db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ev2_%'`) }
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	// e1 انتهى قبل ٥ أيام · e2 ينتهي بعد ١٠ أيام · e3 بلا نهاية · e4 بعيد (سليم) · e5 مدير (برّا)
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, "contractEndDate") VALUES
		('ev2_1', 'ev2_1', 'ev2_1', 'x', 'TECHNICIAN', 'ACTIVE', baghdad_today() - 5),
		('ev2_2', 'ev2_2', 'ev2_2', 'x', 'TECHNICIAN', 'ACTIVE', baghdad_today() + 10),
		('ev2_3', 'ev2_3', 'ev2_3', 'x', 'TECHNICIAN', 'ACTIVE', NULL),
		('ev2_4', 'ev2_4', 'ev2_4', 'x', 'TECHNICIAN', 'ACTIVE', baghdad_today() + 200),
		('ev2_5', 'ev2_5', 'ev2_5', 'x', 'ADMIN', 'ACTIVE', NULL)`)

	s := &MoneyAuditService{db: db}
	sec := s.employmentV2(time.Now().AddDate(0, 0, -30), time.Now())
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Ref, "ev2_") {
				got[c.Key] = append(got[c.Key], it.Ref)
			}
		}
	}
	want := map[string]string{
		"emp_v2_expired_active": "ev2_1",
		"emp_v2_expiring":       "ev2_2",
		"emp_v2_no_end":         "ev2_3",
	}
	for k, w := range want {
		if strings.Join(got[k], ",") != w {
			t.Errorf("%s: المتوقع %s، والناتج %v", k, w, got[k])
		}
	}
}
