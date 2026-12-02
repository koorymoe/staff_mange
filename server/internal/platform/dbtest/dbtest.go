// Package dbtest — قاعدة نظيفة للاختبارات. تحتاج TEST_DATABASE_URL على قاعدة **مخصصة للاختبار**
// (تنمسح كلها بكل اختبار). بلاها الاختبار يتخطى.
package dbtest

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

func Open(t *testing.T) *sql.DB {
	t.Helper()
	// (لوفي 12-02) أي معالج فعل مربوط بوحدة ما يفلتر بالنطاق = الاختبار يطيح
	core.StrictScope = true
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL مو معرّف — اختبار القاعدة متخطى")
	}
	conn, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(conn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
