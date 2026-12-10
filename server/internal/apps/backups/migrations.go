package backups

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 106, App: "backups", Name: "backup_runs", SQL: `
-- سجل النسخ الاحتياطية (نقل BackupRun القديم — 12-10). سكربت النسخ (scripts/backup/backup.sh) يكتب صف لكل تشغيل
-- لأن البرنامج ما يشوف مجلد النسخ على السيرفر. الصف ما يتعدل ولا ينحذف.
CREATE TABLE backup_runs (
	id             bigserial PRIMARY KEY,
	started_at     timestamptz NOT NULL,
	finished_at    timestamptz NOT NULL DEFAULT now(),
	ok             boolean NOT NULL,
	file_name      text CHECK (file_name IS NULL OR length(file_name) <= 200),
	size_bytes     bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
	table_count    integer NOT NULL DEFAULT 0 CHECK (table_count >= 0),
	encrypted      boolean NOT NULL DEFAULT false,
	offsite        boolean NOT NULL DEFAULT false,
	offsite_target text CHECK (offsite_target IS NULL OR length(offsite_target) <= 200),
	has_files      boolean NOT NULL DEFAULT false,
	kept_count     integer NOT NULL DEFAULT 0 CHECK (kept_count >= 0),
	verified       boolean NOT NULL DEFAULT false,
	verify_note    text CHECK (verify_note IS NULL OR length(verify_note) <= 1000),
	warnings       text CHECK (warnings IS NULL OR length(warnings) <= 4000),
	error          text CHECK (error IS NULL OR length(error) <= 4000),
	CHECK (finished_at >= started_at),
	CHECK (ok OR length(btrim(error)) >= 3),
	CHECK (NOT ok OR (file_name IS NOT NULL AND size_bytes > 0))
);
CREATE INDEX backup_runs_started ON backup_runs (started_at DESC);
CREATE FUNCTION backup_runs_fixed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'backups: سجل النسخ ما يتعدل ولا ينحذف'; END $$;
CREATE TRIGGER backup_runs_fixed BEFORE UPDATE OR DELETE ON backup_runs FOR EACH ROW EXECUTE FUNCTION backup_runs_fixed();
`})
}
