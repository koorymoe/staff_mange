package legacy

import "alamani/internal/platform/db"

// المستورد من النظام القديم (docs/MIGRATION-CSV.md ٧.٢). ماكو حذف بأي جدول؛ الخريطة والأرشيف يتحدثون بالتكرار بس.
// فرق عن العقد (مكتوب بالـREADME): الحزمة المرفوعة (ZIP/CSV) ما تنحفظ بجدول files — قيده يقبل صور وPDF بس —
// فتنحفظ بالقرص بمسار بصمتها وتنكتب بـuploads، والمسائل بيها «phase» (فحص/تطبيق) لأن ما ننمسح شي.
func init() {
	db.Register(db.Migration{Version: 88, App: "legacy", Name: "legacy_import", SQL: `
CREATE TABLE legacy_batches (
	id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	status            text NOT NULL DEFAULT 'checked' CHECK (status IN ('checked','applying','applied','failed','superseded')),
	manifest          jsonb,
	uploads           jsonb NOT NULL,            -- [{name, sha256, size}] — الملف بالقرص بمسار بصمته
	includes_salaries boolean NOT NULL DEFAULT false,
	summary           jsonb NOT NULL DEFAULT '{}',
	blocked           boolean NOT NULL DEFAULT false,
	checked_by        uuid NOT NULL REFERENCES accounts(id),
	checked_at        timestamptz NOT NULL DEFAULT now(),
	applied_by        uuid REFERENCES accounts(id),
	applied_at        timestamptz,
	error             text,
	CHECK ((status = 'applied') = (applied_at IS NOT NULL AND applied_by IS NOT NULL))
);

CREATE TABLE legacy_map (
	entity      text NOT NULL,
	old_id      text NOT NULL,
	new_table   text NOT NULL,
	new_id      text NOT NULL,
	old_code    text,
	row_hash    text NOT NULL,
	created     boolean NOT NULL,
	data        jsonb NOT NULL DEFAULT '{}',
	first_batch uuid NOT NULL REFERENCES legacy_batches(id),
	last_batch  uuid NOT NULL REFERENCES legacy_batches(id),
	updated_at  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (entity, old_id)
);
CREATE INDEX legacy_map_code ON legacy_map (lower(old_code)) WHERE old_code IS NOT NULL;
CREATE INDEX legacy_map_new ON legacy_map (new_table, new_id);

CREATE TABLE legacy_issues (
	id         bigserial PRIMARY KEY,
	batch_id   uuid NOT NULL REFERENCES legacy_batches(id),
	phase      text NOT NULL CHECK (phase IN ('check','apply')),
	file       text NOT NULL,
	line       int,
	old_id     text,
	level      text NOT NULL CHECK (level IN ('block','error','warning')),
	code       text NOT NULL,
	column_key text,
	message_ar text NOT NULL,
	data       jsonb
);
CREATE INDEX legacy_issues_batch ON legacy_issues (batch_id, phase, file, id);

CREATE TABLE legacy_records (
	entity        text NOT NULL,
	old_id        text NOT NULL,
	old_code      text,
	title_ar      text NOT NULL,
	occurred_on   date,
	customer_id   uuid REFERENCES customers(id),
	account_id    uuid REFERENCES accounts(id),
	parent_entity text,
	parent_old_id text,
	file_ids      uuid[] NOT NULL DEFAULT '{}',
	data          jsonb NOT NULL,
	row_hash      text NOT NULL,
	batch_id      uuid NOT NULL REFERENCES legacy_batches(id),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (entity, old_id)
);
CREATE INDEX legacy_records_customer ON legacy_records (customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX legacy_records_account ON legacy_records (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX legacy_records_code ON legacy_records (lower(old_code)) WHERE old_code IS NOT NULL;
CREATE INDEX legacy_records_parent ON legacy_records (parent_entity, parent_old_id);

-- ماكو حذف؛ المسائل تنضاف بس؛ الدفعة المطبّقة ما ترجع
CREATE FUNCTION legacy_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'legacy: ماكو حذف من %', TG_TABLE_NAME; END IF;
	IF TG_TABLE_NAME = 'legacy_issues' THEN RAISE EXCEPTION 'legacy: المسائل تنضاف بس'; END IF;
	IF TG_TABLE_NAME = 'legacy_batches' THEN
		IF OLD.status IN ('applied','superseded') AND to_jsonb(NEW) IS DISTINCT FROM to_jsonb(OLD) THEN
			RAISE EXCEPTION 'legacy: الدفعة المطبّقة ما تتغير';
		END IF;
		RETURN NEW;
	END IF;
	IF (to_jsonb(NEW) ->> 'entity', to_jsonb(NEW) ->> 'old_id') IS DISTINCT FROM (to_jsonb(OLD) ->> 'entity', to_jsonb(OLD) ->> 'old_id') THEN
		RAISE EXCEPTION 'legacy: المفتاح القديم ثابت';
	END IF;
	IF TG_TABLE_NAME = 'legacy_map' AND (to_jsonb(NEW) - '{old_code,row_hash,data,last_batch,updated_at}'::text[]) IS DISTINCT FROM (to_jsonb(OLD) - '{old_code,row_hash,data,last_batch,updated_at}'::text[]) THEN
		RAISE EXCEPTION 'legacy: الربط ثابت';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER legacy_batches_guard BEFORE UPDATE OR DELETE ON legacy_batches FOR EACH ROW EXECUTE FUNCTION legacy_guard();
CREATE TRIGGER legacy_map_guard BEFORE UPDATE OR DELETE ON legacy_map FOR EACH ROW EXECUTE FUNCTION legacy_guard();
CREATE TRIGGER legacy_issues_guard BEFORE UPDATE OR DELETE ON legacy_issues FOR EACH ROW EXECUTE FUNCTION legacy_guard();
CREATE TRIGGER legacy_records_guard BEFORE UPDATE OR DELETE ON legacy_records FOR EACH ROW EXECUTE FUNCTION legacy_guard();
`})
}
