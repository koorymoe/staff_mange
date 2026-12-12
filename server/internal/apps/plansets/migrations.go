package plansets

import (
	_ "alamani/internal/apps/files"      // الملفات
	_ "alamani/internal/apps/projects"   // السيت يرتبط بمشروع
	_ "alamani/internal/apps/quotations" // والحزمة تطلع ويا عرض السعر
	"alamani/internal/platform/db"
)

// سيت المخططات (rules/PLAN-SETS.md — نقل «سيت المخططات» القديم (ك) 11-10 للنظام الأحمر 12-10).
func init() {
	db.Register(db.Migration{Version: 160, App: "plansets", Name: "plan_sets", SQL: `
CREATE SEQUENCE plan_set_seq;
-- ١ السيت = مخططات شغلة وحدة (مشروع اختياري) ويا عرض سعرها
CREATE TABLE plan_sets (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE DEFAULT ('PS-' || lpad(nextval('plan_set_seq')::text, 4, '0')),
	title          text NOT NULL CHECK (length(btrim(title)) BETWEEN 2 AND 200),
	project_id     uuid REFERENCES projects(id),
	quotation_id   uuid REFERENCES quotations(id),
	site           text CHECK (site IS NULL OR length(site) <= 300),   -- موقع المشروع بالفورما
	notes          text CHECK (notes IS NULL OR length(notes) <= 2000),
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	archived_at    timestamptz,
	archived_by    uuid REFERENCES accounts(id),
	archive_reason text,
	CHECK ((archived_at IS NULL) = (archived_by IS NULL)),
	CHECK (archived_at IS NULL OR length(btrim(archive_reason)) >= 3)
);

-- ٢ المخطط: ملف (صورة/PDF) بنوع من الكتالوج — ما يتعدل، يتشال بسبب ويبقى بالسجل
CREATE TABLE plan_files (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	set_id        uuid NOT NULL REFERENCES plan_sets(id),
	type_code     text NOT NULL CHECK (type_code ~ '^([1-9]|10)\.[0-9]{1,2}$'),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
	scale         text CHECK (scale IS NULL OR length(scale) <= 30),
	file_id       uuid NOT NULL REFERENCES files(id),
	by_id         uuid NOT NULL REFERENCES accounts(id),
	at            timestamptz NOT NULL DEFAULT now(),
	removed_at    timestamptz,
	removed_by    uuid REFERENCES accounts(id),
	remove_reason text,
	CHECK ((removed_at IS NULL) = (removed_by IS NULL)),
	CHECK (removed_at IS NULL OR length(btrim(remove_reason)) >= 3)
);
CREATE INDEX plan_files_set ON plan_files (set_id, type_code) WHERE removed_at IS NULL;

CREATE FUNCTION plansets_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'plansets: ماكو حذف — أرشفة أو شيل بسبب'; END $$;
CREATE FUNCTION plan_sets_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.archived_at IS NOT NULL THEN RAISE EXCEPTION 'plansets: السيت مؤرشف'; END IF;
	IF (NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.created_by, OLD.created_at) THEN RAISE EXCEPTION 'plansets: الرقم والمنشئ ثابتين'; END IF;
	RETURN NEW;
END $$;
CREATE FUNCTION plan_files_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.removed_at IS NOT NULL OR (NEW.set_id, NEW.type_code, NEW.title, NEW.scale, NEW.file_id, NEW.by_id, NEW.at) IS DISTINCT FROM (OLD.set_id, OLD.type_code, OLD.title, OLD.scale, OLD.file_id, OLD.by_id, OLD.at) THEN
		RAISE EXCEPTION 'plansets: المخطط ما يتعدل — شيله وارفع غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER plan_sets_nodel BEFORE DELETE ON plan_sets FOR EACH ROW EXECUTE FUNCTION plansets_no_delete();
CREATE TRIGGER plan_files_nodel BEFORE DELETE ON plan_files FOR EACH ROW EXECUTE FUNCTION plansets_no_delete();
CREATE TRIGGER plan_sets_guard BEFORE UPDATE ON plan_sets FOR EACH ROW EXECUTE FUNCTION plan_sets_guard();
CREATE TRIGGER plan_files_guard BEFORE UPDATE ON plan_files FOR EACH ROW EXECUTE FUNCTION plan_files_guard();
`})
}
