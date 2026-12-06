package db_test

import (
	"database/sql"
	"os"
	"sync"
	"testing"

	_ "github.com/lib/pq"

	_ "alamani/internal/apps/accounts" // ترحيلات حقيقية (أنواع وجداول) — مثل السيرفر
	"alamani/internal/platform/db"
)

// مراجعة الهجوم L18: سيرفرين يرحّلون قاعدة فاضية سوا — الاثنين ينجحون (الثاني يستنى القفل).
func TestFix_L18_ConcurrentMigrate(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL مو معرّف")
	}
	for round := 0; round < 3; round++ {
		c0, err := sql.Open("postgres", url)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c0.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
			t.Fatal(err)
		}
		c0.Close()
		var wg sync.WaitGroup
		errs := make([]error, 3)
		for i := range errs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				c, _ := sql.Open("postgres", url)
				defer c.Close()
				errs[i] = db.Migrate(c)
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("TestFix_L18 الجولة %d السيرفر %d: %v", round, i, err)
			}
		}
	}
}
