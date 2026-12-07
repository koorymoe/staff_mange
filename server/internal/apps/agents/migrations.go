package agents

import (
	_ "alamani/internal/apps/accounts"
	_ "alamani/internal/apps/audit"
	_ "alamani/internal/apps/customers" // البوابة تبدّل أسماء الزبائن
	_ "alamani/internal/apps/profile"   // والأسماء الكاملة للموظفين
	"alamani/internal/platform/db"
)

// AI-PORT م١ — الأساس: ملف الوكيل كحساب، السلّم، الذاكرة، طلبات التحديث، سجل الأفعال، الصرف والسقوف، وزر الإيقاف.
// الرقم 95 (فوگ أرقام الشغل الجاري اليوم 84–89 حتى ما نتصادم).
func init() {
	db.Register(db.Migration{Version: 95, App: "agents", Name: "agents_foundation", SQL: `
-- ═══ الإعدادات العامة: سقف الكل، زر إيقاف الكل، استثناء أسماء كمال، وأرقام البوابة ═══
CREATE TABLE agent_config (
	id            boolean PRIMARY KEY DEFAULT true CHECK (id),
	daily_usd     numeric(10,2) NOT NULL CHECK (daily_usd > 0 AND daily_usd <= 1000),
	monthly_usd   numeric(10,2) NOT NULL CHECK (monthly_usd > 0 AND monthly_usd <= 30000),
	stopped       boolean NOT NULL,
	stop_reason   text CHECK (stop_reason IS NULL OR length(btrim(stop_reason)) BETWEEN 3 AND 300),
	stopped_by    uuid REFERENCES accounts(id),
	stopped_at    timestamptz,
	-- AI-PORT ٤.٥ (سؤال ٤): كمال بس يعبر الأسماء، وبقرار المالك — الافتراضي ولا اسم
	kamal_names   text NOT NULL DEFAULT 'none' CHECK (kamal_names IN ('none','staff','staff_customers')),
	gate_decided  integer NOT NULL DEFAULT 20 CHECK (gate_decided BETWEEN 5 AND 500),
	gate_pct      integer NOT NULL DEFAULT 80 CHECK (gate_pct BETWEEN 50 AND 100),
	auto_per_day  integer NOT NULL DEFAULT 5 CHECK (auto_per_day BETWEEN 1 AND 100),
	demote_after  integer NOT NULL DEFAULT 3 CHECK (demote_after BETWEEN 1 AND 20),
	updated_by    uuid REFERENCES accounts(id),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (daily_usd <= monthly_usd),
	CHECK (stopped = (stop_reason IS NOT NULL)),
	CHECK (stopped = (stopped_at IS NOT NULL))
);
-- السقف الافتراضي من القديم (config.go): الدماغ الداخلي 2$ + الخارجي 1$ باليوم، والشهر = اليوم × 30.
-- يبدي **موقوف**: المالك يشغّله من «🧠 الذكاء».
INSERT INTO agent_config (daily_usd, monthly_usd, stopped, stop_reason, stopped_at)
VALUES (3, 90, true, 'لسه ما تشغّل — المالك يشغّله من صفحة الذكاء', now());

-- ═══ ملف الوكيل: الوكيل حساب نوعه agent ═══
CREATE TABLE agent_profiles (
	account_id   uuid PRIMARY KEY REFERENCES accounts(id),
	code         text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,30}$'),
	name_ar      text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 40),
	job_ar       text NOT NULL CHECK (length(btrim(job_ar)) BETWEEN 3 AND 300),
	color        text NOT NULL CHECK (color ~ '^#[0-9a-f]{6}$'),
	brain        text NOT NULL CHECK (brain IN ('internal','external')),
	model        text NOT NULL DEFAULT 'haiku' CHECK (model IN ('haiku','sonnet')),
	legacy_code  text CHECK (legacy_code IN ('MATRIX','IRIS','QUALITY','BOOKING')),
	-- AI-PORT ٤.١: الأسماء تعبر لكمال بس — القيد بالقاعدة، مو بالكود
	sees_names   boolean NOT NULL DEFAULT false CHECK (NOT sees_names OR code = 'kamal'),
	daily_usd    numeric(10,2) NOT NULL CHECK (daily_usd > 0 AND daily_usd <= 1000),
	monthly_usd  numeric(10,2) NOT NULL CHECK (monthly_usd > 0 AND monthly_usd <= 30000),
	stopped      boolean NOT NULL DEFAULT true,
	stop_reason  text CHECK (stop_reason IS NULL OR length(btrim(stop_reason)) BETWEEN 3 AND 300),
	stopped_by   uuid REFERENCES accounts(id),
	stopped_at   timestamptz,
	sort_order   integer NOT NULL DEFAULT 100 CHECK (sort_order BETWEEN 0 AND 10000),
	created_by   uuid NOT NULL REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	updated_at   timestamptz NOT NULL DEFAULT now(),
	CHECK (daily_usd <= monthly_usd),
	CHECK (stopped = (stop_reason IS NOT NULL)),
	CHECK (stopped = (stopped_at IS NOT NULL))
);

CREATE FUNCTION agent_profiles_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'agents: ماكو حذف — الوكيل يوقف'; END IF;
	IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind = 'agent') THEN
		RAISE EXCEPTION 'agents: ملف الوكيل لحساب نوعه agent بس';
	END IF;
	IF TG_OP = 'UPDATE' AND (NEW.account_id, NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.code, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'agents: رمز الوكيل ما يتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER agent_profiles_guard BEFORE INSERT OR UPDATE OR DELETE ON agent_profiles FOR EACH ROW EXECUTE FUNCTION agent_profiles_guard();

-- ═══ السلّم: درجة كل وكيل × نوع فعل ═══
-- «ممنوع» ما ينكتب هنا: يجي من الكود (core.AgentForbidden). off · read · suggest · auto
CREATE TABLE agent_levels (
	agent_id    uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind        text NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_]{1,40}$'),
	level       text NOT NULL CHECK (level IN ('off','read','suggest','auto')),
	changed_by  uuid REFERENCES accounts(id),             -- فاضي = النظام (نزول تلقائي بس)
	changed_at  timestamptz NOT NULL,
	reason      text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	PRIMARY KEY (agent_id, kind)
);
CREATE TABLE agent_level_history (
	id          bigserial PRIMARY KEY,
	agent_id    uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind        text NOT NULL,
	from_level  text CHECK (from_level IN ('off','read','suggest','auto')),
	to_level    text NOT NULL CHECK (to_level IN ('off','read','suggest','auto')),
	changed_by  uuid REFERENCES accounts(id),
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	evidence    jsonb NOT NULL DEFAULT '{}',
	at          timestamptz NOT NULL
);
CREATE INDEX agent_level_history_agent ON agent_level_history (agent_id, kind, at DESC);

CREATE FUNCTION agent_level_rank(l text) RETURNS int LANGUAGE sql IMMUTABLE AS $$
	SELECT CASE l WHEN 'off' THEN 0 WHEN 'read' THEN 1 WHEN 'suggest' THEN 2 WHEN 'auto' THEN 3 END
$$;
-- الترقية بإيد المالك بس — حتى لو كود غلط حاول: النظام ينزّل وما يرقّي
CREATE FUNCTION agent_levels_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'agents: ماكو حذف — الدرجة تنزل لـoff'; END IF;
	IF agent_level_rank(NEW.level) > agent_level_rank(CASE WHEN TG_OP = 'UPDATE' THEN OLD.level ELSE 'off' END)
		AND NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.changed_by AND is_owner AND active) THEN
		RAISE EXCEPTION 'agents: الترقية بإيد المالك بس';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER agent_levels_guard BEFORE INSERT OR UPDATE OR DELETE ON agent_levels FOR EACH ROW EXECUTE FUNCTION agent_levels_guard();

-- ═══ نتائج الاقتراحات (للبوابة: ≥20 قرار و≥80٪ قبول بـ30 يوم) ═══
CREATE TABLE agent_outcomes (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	agent_id    uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind        text NOT NULL,
	outcome     text NOT NULL CHECK (outcome IN ('accepted','rejected','undone')),
	ref         text NOT NULL CHECK (length(ref) BETWEEN 1 AND 100),  -- رقم الطلب بالموافقات أو الفعل
	decided_by  uuid REFERENCES accounts(id),
	note        text CHECK (note IS NULL OR length(note) <= 500),
	at          timestamptz NOT NULL,
	UNIQUE (agent_id, kind, ref, outcome)
);
CREATE INDEX agent_outcomes_recent ON agent_outcomes (agent_id, kind, at DESC);

-- ═══ سجل الأفعال: كل محاولة (تلقائي، اقتراح، مرفوض) ويا «ليش؟» ═══
CREATE TABLE agent_actions (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number        bigserial UNIQUE,
	agent_id      uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind          text NOT NULL,
	mode          text NOT NULL CHECK (mode IN ('auto','suggest','refused')),
	target_type   text CHECK (target_type IS NULL OR target_type ~ '^[a-z][a-z0-9_]{1,40}$'),
	target_id     text CHECK (target_id IS NULL OR length(target_id) <= 100),
	summary       text NOT NULL CHECK (length(btrim(summary)) BETWEEN 3 AND 300),
	why           jsonb NOT NULL CHECK (jsonb_typeof(why) = 'object' AND why <> '{}'),  -- «ليش؟» إجباري: الدليل
	refused       text CHECK (refused IS NULL OR length(refused) BETWEEN 2 AND 200),
	undone_at     timestamptz,
	undone_by     uuid REFERENCES accounts(id),
	undo_reason   text,
	created_at    timestamptz NOT NULL,
	CHECK ((mode = 'refused') = (refused IS NOT NULL)),
	CHECK (undone_at IS NULL OR (mode = 'auto' AND undone_by IS NOT NULL AND length(btrim(undo_reason)) >= 3))
);
CREATE INDEX agent_actions_recent ON agent_actions (agent_id, created_at DESC);

-- ═══ الصرف: كل طلب للمزوّد (والمرفوض قبل ما يطلع) ═══
CREATE TABLE agent_usage (
	id          bigserial PRIMARY KEY,
	agent_id    uuid NOT NULL REFERENCES agent_profiles(account_id),
	at          timestamptz NOT NULL,
	day         date NOT NULL,                        -- يوم بغداد
	purpose     text NOT NULL CHECK (purpose ~ '^[a-z][a-z0-9_]{1,40}$'),
	provider    text NOT NULL CHECK (length(provider) BETWEEN 2 AND 40),
	model       text NOT NULL CHECK (length(model) BETWEEN 2 AND 40),
	tokens_in   integer NOT NULL DEFAULT 0 CHECK (tokens_in >= 0),
	tokens_out  integer NOT NULL DEFAULT 0 CHECK (tokens_out >= 0),
	usd         numeric(12,6) NOT NULL DEFAULT 0 CHECK (usd >= 0 AND usd < 1000),
	outcome     text NOT NULL CHECK (outcome IN ('pending','ok','failed','refused_budget','refused_privacy','refused_stopped')),
	note        text CHECK (note IS NULL OR length(note) <= 300),   -- السبب بس، مو المحتوى
	CHECK (outcome IN ('pending','ok','failed') OR usd = 0)
);
CREATE INDEX agent_usage_day ON agent_usage (agent_id, day);
CREATE INDEX agent_usage_all_day ON agent_usage (day);
-- السجل ما يتعدل: بس «ينتظر» يصير نتيجته مرة وحدة
CREATE FUNCTION agent_usage_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'agents: سجل الصرف ما ينحذف'; END IF;
	IF OLD.outcome <> 'pending' OR (NEW.agent_id, NEW.at, NEW.day, NEW.purpose, NEW.provider, NEW.model) IS DISTINCT FROM (OLD.agent_id, OLD.at, OLD.day, OLD.purpose, OLD.provider, OLD.model) THEN
		RAISE EXCEPTION 'agents: سجل الصرف ما يتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER agent_usage_guard BEFORE UPDATE OR DELETE ON agent_usage FOR EACH ROW EXECUTE FUNCTION agent_usage_guard();

-- ═══ الذاكرة: دروس وتعليمات شاشات — المصدر والموافقة ═══
CREATE TABLE agent_memory (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number         bigserial UNIQUE,
	agent_id       uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind           text NOT NULL CHECK (kind IN ('lesson','guide')),
	text           text NOT NULL CHECK (length(btrim(text)) BETWEEN 5 AND 1000),
	context        text CHECK (context IS NULL OR length(context) <= 300),
	route          text CHECK (route IS NULL OR (route ~ '^/' AND length(route) <= 200)),  -- تعليمة الشاشة: وين تطلع
	source         text NOT NULL CHECK (source IN ('owner','agent','legacy')),
	status         text NOT NULL CHECK (status IN ('proposed','active','rejected','retired')),
	proposed_by    uuid REFERENCES accounts(id),
	decided_by     uuid REFERENCES accounts(id),
	decided_at     timestamptz,
	decision_note  text CHECK (decision_note IS NULL OR length(decision_note) <= 500),
	retired_reason text,
	hits           integer NOT NULL DEFAULT 0 CHECK (hits >= 0),
	legacy_id      text UNIQUE CHECK (legacy_id IS NULL OR length(legacy_id) BETWEEN 1 AND 100),
	legacy_at      timestamptz,
	created_at     timestamptz NOT NULL,
	CHECK ((kind = 'guide') = (route IS NOT NULL)),
	CHECK ((source = 'legacy') = (legacy_id IS NOT NULL)),
	CHECK (source <> 'owner' OR status <> 'proposed'),                -- درس المالك فعّال فوراً
	CHECK ((status = 'proposed') = (decided_at IS NULL)),
	CHECK (status = 'proposed' OR decided_by IS NOT NULL),
	CHECK (status <> 'rejected' OR length(btrim(decision_note)) >= 3),
	CHECK ((status = 'retired') = (retired_reason IS NOT NULL)),
	CHECK (retired_reason IS NULL OR length(btrim(retired_reason)) >= 3)
);
CREATE INDEX agent_memory_live ON agent_memory (agent_id, kind) WHERE status IN ('proposed','active');

-- ═══ «طلبات تحديث الوكلاء»: طلب تطوير أو ترقية — المالك يقرر ═══
CREATE TABLE agent_requests (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number         bigserial UNIQUE,
	agent_id       uuid NOT NULL REFERENCES agent_profiles(account_id),
	kind           text NOT NULL CHECK (kind IN ('dev','promotion')),
	title          text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	details        text CHECK (details IS NULL OR length(details) <= 3000),
	needs_code     boolean NOT NULL DEFAULT false,
	action_kind    text CHECK (action_kind IS NULL OR action_kind ~ '^[a-z][a-z0-9_]{1,40}$'),
	to_level       text CHECK (to_level IS NULL OR to_level IN ('read','suggest','auto')),
	status         text NOT NULL DEFAULT 'new' CHECK (status IN ('new','accepted','rejected','done','verifying')),
	decided_by     uuid REFERENCES accounts(id),
	decided_at     timestamptz,
	decision_note  text CHECK (decision_note IS NULL OR length(decision_note) <= 1000),
	verify_result  text CHECK (verify_result IS NULL OR verify_result IN ('found','missing')),
	verify_note    text CHECK (verify_note IS NULL OR length(verify_note) <= 1000),
	verified_at    timestamptz,
	legacy_id      text UNIQUE CHECK (legacy_id IS NULL OR length(legacy_id) BETWEEN 1 AND 100),
	created_at     timestamptz NOT NULL,
	CHECK ((kind = 'promotion') = (action_kind IS NOT NULL AND to_level IS NOT NULL)),
	CHECK (kind = 'dev' OR status IN ('new','accepted','rejected')),
	CHECK ((status = 'new') = (decided_at IS NULL)),
	CHECK (status = 'new' OR decided_by IS NOT NULL),
	CHECK (status <> 'rejected' OR length(btrim(decision_note)) >= 3)
);
CREATE INDEX agent_requests_open ON agent_requests (agent_id) WHERE status IN ('new','verifying');
CREATE UNIQUE INDEX agent_requests_one_promotion ON agent_requests (agent_id, action_kind) WHERE kind = 'promotion' AND status = 'new';

CREATE FUNCTION agents_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'agents: ماكو حذف'; END $$;
CREATE TRIGGER agent_config_no_delete BEFORE DELETE ON agent_config FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
CREATE TRIGGER agent_level_history_no_delete BEFORE UPDATE OR DELETE ON agent_level_history FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
CREATE TRIGGER agent_outcomes_no_delete BEFORE UPDATE OR DELETE ON agent_outcomes FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
CREATE TRIGGER agent_actions_no_delete BEFORE DELETE ON agent_actions FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
CREATE TRIGGER agent_memory_no_delete BEFORE DELETE ON agent_memory FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
CREATE TRIGGER agent_requests_no_delete BEFORE DELETE ON agent_requests FOR EACH ROW EXECUTE FUNCTION agents_no_delete();
`})
	// مراجعة الهجوم 12-07: سجل الصرف «ينتظر» يتسكّر **مرة وحدة** لنتيجة نهائية (چان يتعدل وهو ينتظر بلا حد)،
	// وسجل أفعال الوكيل ما يتعدل إلا التراجع (مرة وحدة، ويا منو وليش).
	db.Register(db.Migration{Version: 96, App: "agents", Name: "agents_ledger_guards", SQL: `
CREATE OR REPLACE FUNCTION agent_usage_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'agents: سجل الصرف ما ينحذف'; END IF;
	IF OLD.outcome <> 'pending' OR NEW.outcome NOT IN ('ok','failed')
		OR (NEW.agent_id, NEW.at, NEW.day, NEW.purpose, NEW.provider, NEW.model) IS DISTINCT FROM (OLD.agent_id, OLD.at, OLD.day, OLD.purpose, OLD.provider, OLD.model) THEN
		RAISE EXCEPTION 'agents: سجل الصرف ما يتعدل';
	END IF;
	RETURN NEW;
END $$;

CREATE FUNCTION agent_actions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.undone_at IS NOT NULL
		OR (NEW.id, NEW.number, NEW.agent_id, NEW.kind, NEW.mode, NEW.target_type, NEW.target_id, NEW.summary, NEW.why, NEW.refused, NEW.created_at)
		   IS DISTINCT FROM (OLD.id, OLD.number, OLD.agent_id, OLD.kind, OLD.mode, OLD.target_type, OLD.target_id, OLD.summary, OLD.why, OLD.refused, OLD.created_at) THEN
		RAISE EXCEPTION 'agents: سجل أفعال الوكيل ما يتعدل — بس التراجع مرة وحدة';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER agent_actions_guard BEFORE UPDATE ON agent_actions FOR EACH ROW EXECUTE FUNCTION agent_actions_guard();
`})
}
