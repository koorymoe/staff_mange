package design

import (
	_ "alamani/internal/apps/files"    // الملفات
	_ "alamani/internal/apps/projects" // الصيت يرتبط بمشروع
	"alamani/internal/platform/db"
)

// صيت التصاميم (rules/DESIGN.md — مسودة ت٥٩، على قرار القديم (ع) 11-08 ودازاي 11-22).
func init() {
	db.Register(db.Migration{Version: 60, App: "design", Name: "design_sets", SQL: `
CREATE SEQUENCE design_set_seq;
-- ١ الصيت = تصاميم مشروع واحد، مقسّمة على تخصصات
CREATE TABLE design_sets (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE DEFAULT ('DS-' || lpad(nextval('design_set_seq')::text, 4, '0')),
	title       text NOT NULL CHECK (length(btrim(title)) BETWEEN 2 AND 200),
	project_id  uuid REFERENCES projects(id),
	notes       text CHECK (notes IS NULL OR length(notes) <= 2000),
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	archived_at timestamptz
);

-- ٢ التخصص: مصمم وموعد ← يرفع ← مراجعة ← معتمد (أو يرجع بملاحظة)
CREATE TABLE design_sections (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	set_id        uuid NOT NULL REFERENCES design_sets(id),
	discipline    text NOT NULL CHECK (discipline ~ '^[a-z_]{2,20}$'),
	status        text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','in_progress','review','approved','returned')),
	assignee_id   uuid REFERENCES accounts(id),
	due_date      date,
	submitted_at  timestamptz,
	review_note   text CHECK (review_note IS NULL OR length(review_note) <= 1000),
	reviewed_by   uuid REFERENCES accounts(id),
	reviewed_at   timestamptz,
	overdue_sent  boolean NOT NULL DEFAULT false, -- ٢.٥ تنبيه فات الموعد مرة وحدة (يرجع مع موعد جديد)
	UNIQUE (set_id, discipline),
	CHECK ((assignee_id IS NULL) = (due_date IS NULL)),
	CHECK (status NOT IN ('review','approved') OR submitted_at IS NOT NULL),
	CHECK (status <> 'returned' OR length(btrim(review_note)) >= 5)
);
CREATE INDEX design_sections_assignee ON design_sections (assignee_id, due_date);

-- ٣ الشغل: ملف مرفوع أو رابط https من الأداة الخارجية — يتشال بسبب، ما ينحذف
CREATE TABLE design_files (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	section_id  uuid NOT NULL REFERENCES design_sections(id),
	title       text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
	file_id     uuid REFERENCES files(id),
	url         text CHECK (url IS NULL OR (url ~ '^https://' AND length(url) <= 2000)),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	removed_at  timestamptz,
	removed_by  uuid REFERENCES accounts(id),
	CHECK ((file_id IS NULL) <> (url IS NULL))
);
CREATE INDEX design_files_section ON design_files (section_id) WHERE removed_at IS NULL;

CREATE FUNCTION design_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'design: ماكو حذف — أرشفة أو شيل بسبب'; END $$;
CREATE FUNCTION design_sections_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF (NEW.set_id, NEW.discipline) IS DISTINCT FROM (OLD.set_id, OLD.discipline) THEN RAISE EXCEPTION 'design: التخصص ما ينقل'; END IF;
	RETURN NEW;
END $$;
CREATE FUNCTION design_files_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.removed_at IS NOT NULL OR (NEW.section_id, NEW.title, NEW.file_id, NEW.url, NEW.by_id, NEW.at) IS DISTINCT FROM (OLD.section_id, OLD.title, OLD.file_id, OLD.url, OLD.by_id, OLD.at) THEN
		RAISE EXCEPTION 'design: الملف ما يتعدل — شيله وارفع غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER design_sets_nodel BEFORE DELETE ON design_sets FOR EACH ROW EXECUTE FUNCTION design_no_delete();
CREATE TRIGGER design_sections_nodel BEFORE DELETE ON design_sections FOR EACH ROW EXECUTE FUNCTION design_no_delete();
CREATE TRIGGER design_files_nodel BEFORE DELETE ON design_files FOR EACH ROW EXECUTE FUNCTION design_no_delete();
CREATE TRIGGER design_sections_guard BEFORE UPDATE ON design_sections FOR EACH ROW EXECUTE FUNCTION design_sections_guard();
CREATE TRIGGER design_files_guard BEFORE UPDATE ON design_files FOR EACH ROW EXECUTE FUNCTION design_files_guard();
`})

	// ١.٢ رمز التخصص يقبل الأرقام — «view3d» (منظور 3D) كان القيد '^[a-z_]' يرفضه فما ينفتح أبداً.
	db.Register(db.Migration{Version: 97, App: "design", Name: "design_discipline_digits", SQL: `
ALTER TABLE design_sections DROP CONSTRAINT design_sections_discipline_check;
ALTER TABLE design_sections ADD CONSTRAINT design_sections_discipline_check CHECK (discipline ~ '^[a-z][a-z0-9_]{1,19}$');
`})
}
