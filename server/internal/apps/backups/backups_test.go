package backups_test

import (
	"testing"

	"alamani/internal/apps/backups"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestBackups(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		backups.Mount(rt, backups.New(e.DB))
	})
	_, staffTok := e.Staff("bkstaff", "موظف")
	e.Expect(staffTok, 404, "GET", "/api/v1/owner/backups", nil, "TestRule_Backups_OwnerOnly")
	o := e.Must(e.Owner, 200, "GET", "/api/v1/owner/backups", nil)
	if o["neverRuns"] != true || o["stale"] != true {
		t.Errorf("TestRule_Backups_EmptyIsStale (ماكو نسخ = تنبيه، مو اطمئنان): %v", o)
	}
	if _, err := e.DB.Exec(`INSERT INTO backup_runs (started_at, ok, error) VALUES (now() - interval '2 hours', false, '')`); err == nil {
		t.Error("TestRule_Backups_FailNeedsError")
	}
	if _, err := e.DB.Exec(`INSERT INTO backup_runs (started_at, ok) VALUES (now() - interval '2 hours', true)`); err == nil {
		t.Error("TestRule_Backups_OkNeedsFile")
	}
	e.DB.Exec(`INSERT INTO backup_runs (started_at, finished_at, ok, error) VALUES (now() - interval '30 hours', now() - interval '30 hours', false, 'pg_dump فشل')`)
	e.DB.Exec(`INSERT INTO backup_runs (started_at, finished_at, ok, file_name, size_bytes, table_count, encrypted, has_files, verified) VALUES (now() - interval '3 hours', now() - interval '3 hours', true, 'alamani_x.tar.gz.gpg', 1048576, 120, true, true, true)`)
	o = e.Must(e.Owner, 200, "GET", "/api/v1/owner/backups", nil)
	if o["stale"] != false || o["ok7"].(float64) != 1 || o["failed7"].(float64) != 1 || o["ageHours"].(float64) != 3 {
		t.Errorf("TestRule_Backups_Overview: %v", o)
	}
	if _, err := e.DB.Exec(`DELETE FROM backup_runs`); err == nil {
		t.Error("TestRule_Backups_Fixed")
	}
}
