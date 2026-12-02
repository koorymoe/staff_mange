package files

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 10, App: "files", Name: "files", SQL: `
CREATE TABLE files (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	app           text NOT NULL CHECK (app ~ '^[a-z][a-z0-9_]{1,30}$'),
	purpose       text NOT NULL CHECK (purpose ~ '^[a-z][a-z0-9_]{1,30}$'),
	original_name text NOT NULL CHECK (length(original_name) BETWEEN 1 AND 200),
	content_type  text NOT NULL CHECK (content_type IN ('image/jpeg','image/png','image/webp','application/pdf')),
	size_bytes    bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 52428800),
	sha256        text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
	uploaded_by   uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	active        boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason        text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE INDEX files_app ON files (app, purpose);
CREATE INDEX files_sha ON files (sha256);

-- ماكو حذف، والمحتوى ما يتغير (بس الإيقاف)
CREATE FUNCTION files_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'files: ماكو حذف — يتوقف بسبب'; END IF;
	IF (NEW.app, NEW.purpose, NEW.original_name, NEW.content_type, NEW.size_bytes, NEW.sha256, NEW.uploaded_by, NEW.created_at)
		IS DISTINCT FROM (OLD.app, OLD.purpose, OLD.original_name, OLD.content_type, OLD.size_bytes, OLD.sha256, OLD.uploaded_by, OLD.created_at) THEN
		RAISE EXCEPTION 'files: الملف ما يتعدل — ارفع واحد جديد';
	END IF;
	IF NOT OLD.active AND NEW.active THEN RAISE EXCEPTION 'files: الموقوف ما يرجع'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER files_guard BEFORE UPDATE OR DELETE ON files FOR EACH ROW EXECUTE FUNCTION files_guard();
`})
}
