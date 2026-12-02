package remotehours

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 19, App: "remotehours", Name: "plans_sessions", SQL: `
-- ═══ موعد سكّة الفترة (٧.٣): الشهر الميلادي ينسكر بيوم close_day من الشهر اللي بعده الساعة close_hour (يحدده المالك) ═══
CREATE TABLE remote_config (
	id         boolean PRIMARY KEY DEFAULT true CHECK (id),
	close_day  smallint NOT NULL DEFAULT 1 CHECK (close_day BETWEEN 1 AND 28),
	close_hour smallint NOT NULL DEFAULT 0 CHECK (close_hour BETWEEN 0 AND 23),
	updated_by uuid REFERENCES accounts(id),
	updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO remote_config DEFAULT VALUES;
CREATE FUNCTION remote_config_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'remotehours: الإعداد ما ينحذف'; END $$;
CREATE TRIGGER remote_config_no_delete BEFORE DELETE ON remote_config FOR EACH ROW EXECUTE FUNCTION remote_config_no_delete();

-- ═══ خطة الموظف (٧.٢): الساعات المطلوبة بالشهر وسعر الساعة (فلوس — المالك بس). من شهر، ما تتداخل، ما تتعدل ═══
CREATE TABLE remote_plans (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id     uuid NOT NULL REFERENCES accounts(id),
	required_hours numeric(6,2) NOT NULL CHECK (required_hours > 0 AND required_hours <= 744),
	hourly_rate    numeric(14,0) NOT NULL CHECK (hourly_rate >= 0),
	valid_from     date NOT NULL CHECK (extract(day FROM valid_from) = 1),
	valid_to       date,
	reason         text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by     uuid REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from),
	CONSTRAINT remote_plan_no_overlap EXCLUDE USING gist (account_id WITH =, daterange(valid_from, valid_to, '[]') WITH &&)
);
CREATE FUNCTION remote_plans_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'remotehours: ماكو حذف للخطة — حط خطة جديدة من شهر'; END IF;
	IF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN RAISE EXCEPTION 'remotehours: الخطة ما تتعدل — حط خطة جديدة من شهر'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER remote_plans_guard BEFORE UPDATE OR DELETE ON remote_plans FOR EACH ROW EXECUTE FUNCTION remote_plans_guard();

-- ═══ العدّاد (٧.٢ «أني من أشتغل أحسب وقتي»): جلسة تبدي وتوقف. ما تتعدل؛ المالك يلغيها بسبب ═══
CREATE TABLE remote_sessions (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	month       date NOT NULL CHECK (extract(day FROM month) = 1), -- شهر البداية (بغداد)
	started_at  timestamptz NOT NULL,
	ended_at    timestamptz,
	note        text CHECK (note IS NULL OR length(note) <= 300),
	end_note    text CHECK (end_note IS NULL OR length(end_note) <= 300),
	voided_at   timestamptz,
	voided_by   uuid REFERENCES accounts(id),
	void_reason text,
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (ended_at IS NULL OR ended_at > started_at),
	CHECK ((voided_at IS NULL) = (void_reason IS NULL)),
	CHECK (void_reason IS NULL OR length(btrim(void_reason)) >= 3)
);
CREATE UNIQUE INDEX remote_one_running ON remote_sessions (account_id) WHERE ended_at IS NULL AND voided_at IS NULL;
CREATE INDEX remote_sessions_month ON remote_sessions (account_id, month);
CREATE FUNCTION remote_sessions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'remotehours: ماكو حذف — المالك يلغي الجلسة بسبب'; END IF;
	IF (NEW.account_id, NEW.month, NEW.started_at, NEW.note, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.month, OLD.started_at, OLD.note, OLD.created_at) THEN
		RAISE EXCEPTION 'remotehours: الجلسة ما تتعدل';
	END IF;
	IF OLD.ended_at IS NOT NULL AND (NEW.ended_at, NEW.end_note) IS DISTINCT FROM (OLD.ended_at, OLD.end_note) THEN
		RAISE EXCEPTION 'remotehours: الجلسة الموقوفة ما يتغير وقتها';
	END IF;
	IF OLD.voided_at IS NOT NULL AND to_jsonb(NEW) IS DISTINCT FROM to_jsonb(OLD) THEN
		RAISE EXCEPTION 'remotehours: الجلسة الملغية ما تتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER remote_sessions_guard BEFORE UPDATE OR DELETE ON remote_sessions FOR EACH ROW EXECUTE FUNCTION remote_sessions_guard();
`})
}
