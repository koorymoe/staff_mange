package elecdesign

import (
	_ "alamani/internal/apps/notifications"
	_ "alamani/internal/apps/plansets" // التصميم يرتبط بسيت المخططات
	_ "alamani/internal/apps/projects" // وبالمشروع
	"alamani/internal/platform/db"
)

// تصميم الكهرباء (rules/ELEC-DESIGN.md — طلب المالك 12-10: المحور الأول «إعداد التصاميم والمخططات واختيار المنتجات»).
func init() {
	db.Register(db.Migration{Version: 161, App: "elecdesign", Name: "elec_designs", SQL: `
CREATE SEQUENCE elec_design_seq;
-- ١ التصميم: كل المدخلات يدوية (jsonb محمي)، والأرقام اليدوية فوگ المحسوب، ولقطة النتيجة يوم الإرسال
CREATE TABLE elec_designs (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('ED-' || lpad(nextval('elec_design_seq')::text, 4, '0')),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 2 AND 200),
	project_id    uuid REFERENCES projects(id),
	planset_id    uuid REFERENCES plan_sets(id),
	designer_id   uuid NOT NULL REFERENCES accounts(id),
	status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','review','approved','returned')),
	inputs        jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(inputs) = 'object' AND octet_length(inputs::text) <= 100000),
	overrides     jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(overrides) = 'object' AND octet_length(overrides::text) <= 20000),
	result        jsonb CHECK (result IS NULL OR jsonb_typeof(result) = 'object'),
	submitted_at  timestamptz,
	review_note   text CHECK (review_note IS NULL OR length(review_note) <= 1000),
	reviewed_by   uuid REFERENCES accounts(id),
	reviewed_at   timestamptz,
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	archived_at   timestamptz,
	archived_by   uuid REFERENCES accounts(id),
	archive_reason text,
	CHECK (status NOT IN ('review','approved') OR (submitted_at IS NOT NULL AND result IS NOT NULL)),
	CHECK (status <> 'approved' OR (reviewed_by IS NOT NULL AND reviewed_by <> designer_id)),
	CHECK (status <> 'returned' OR length(btrim(review_note)) >= 5),
	CHECK ((archived_at IS NULL) = (archived_by IS NULL)),
	CHECK (archived_at IS NULL OR length(btrim(archive_reason)) >= 3)
);
CREATE INDEX elec_designs_designer ON elec_designs (designer_id, status) WHERE archived_at IS NULL;

-- ٢ اقتراحات المساعد: تنسجل، والقرار بإيد موظف (قبول = الرقم ينكتب يدوي، تجاهل)، والمحسوم ما يتغير
CREATE TABLE elec_suggestions (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	design_id   uuid NOT NULL REFERENCES elec_designs(id),
	section     text NOT NULL CHECK (section IN ('loads','pv','cables','inverters','ats','earthing','battery','board')),
	code        text NOT NULL CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	level       text NOT NULL CHECK (level IN ('info','warn','danger')),
	text        text NOT NULL CHECK (length(btrim(text)) BETWEEN 2 AND 500),
	why         text NOT NULL CHECK (length(why) <= 1000),
	apply       jsonb CHECK (apply IS NULL OR jsonb_typeof(apply) = 'object'),
	source      text NOT NULL DEFAULT 'rules' CHECK (source IN ('rules','ai')),
	created_at  timestamptz NOT NULL DEFAULT now(),
	decision    text NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending','accepted','ignored','stale')),
	decided_by  uuid REFERENCES accounts(id),
	decided_at  timestamptz,
	CHECK (decision IN ('pending','stale') OR (decided_by IS NOT NULL AND decided_at IS NOT NULL))
);
CREATE INDEX elec_suggestions_design ON elec_suggestions (design_id, created_at DESC);

-- ٣ افتراضيات حاسبة الطاقة الشمسية (سطر واحد)
CREATE TABLE elec_settings (
	id          boolean PRIMARY KEY DEFAULT true CHECK (id),
	solar       jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(solar) = 'object' AND octet_length(solar::text) <= 4000),
	updated_by  uuid REFERENCES accounts(id),
	updated_at  timestamptz NOT NULL DEFAULT now()
);
INSERT INTO elec_settings DEFAULT VALUES;

CREATE FUNCTION elec_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'elecdesign: ماكو حذف — أرشفة بسبب'; END $$;
CREATE FUNCTION elec_designs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.archived_at IS NOT NULL THEN RAISE EXCEPTION 'elecdesign: التصميم مؤرشف'; END IF;
	IF (NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.created_by, OLD.created_at) THEN RAISE EXCEPTION 'elecdesign: الرقم والمنشئ ثابتين'; END IF;
	-- المرسل والمعتمد ما تتغير أرقامه — يرجع للتعديل أول
	IF OLD.status IN ('review','approved') AND (NEW.inputs, NEW.overrides, NEW.result) IS DISTINCT FROM (OLD.inputs, OLD.overrides, OLD.result) THEN
		RAISE EXCEPTION 'elecdesign: التصميم % — ما يتعدل', OLD.status;
	END IF;
	RETURN NEW;
END $$;
CREATE FUNCTION elec_suggestions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.decision <> 'pending' OR (NEW.design_id, NEW.section, NEW.code, NEW.text, NEW.apply, NEW.source, NEW.created_at) IS DISTINCT FROM (OLD.design_id, OLD.section, OLD.code, OLD.text, OLD.apply, OLD.source, OLD.created_at) THEN
		RAISE EXCEPTION 'elecdesign: الاقتراح المحسوم ما يتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER elec_designs_nodel BEFORE DELETE ON elec_designs FOR EACH ROW EXECUTE FUNCTION elec_no_delete();
CREATE TRIGGER elec_suggestions_nodel BEFORE DELETE ON elec_suggestions FOR EACH ROW EXECUTE FUNCTION elec_no_delete();
CREATE TRIGGER elec_settings_nodel BEFORE DELETE ON elec_settings FOR EACH ROW EXECUTE FUNCTION elec_no_delete();
CREATE TRIGGER elec_designs_guard BEFORE UPDATE ON elec_designs FOR EACH ROW EXECUTE FUNCTION elec_designs_guard();
CREATE TRIGGER elec_suggestions_guard BEFORE UPDATE ON elec_suggestions FOR EACH ROW EXECUTE FUNCTION elec_suggestions_guard();
`})
}
