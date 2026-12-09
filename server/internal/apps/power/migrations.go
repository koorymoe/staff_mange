package power

import "alamani/internal/platform/db"

// المولدات والكهرباء (`docs/rules/POWER.md`).
// ⚠️ أرقام الترحيلات 150–159 محجوزة لفرع generators-electricity حتى ما تتصادم ويا شغل v2 الماشي (AGENTS.md ٧).
func init() {
	db.Register(db.Migration{Version: 150, App: "power", Name: "power_assets_ops_tasks", SQL: `
-- ═══ الوقت: «هسه» من الخدمة (نفس ساعة s.Now بالمعاملة) — حتى المحاكاة والاختبار يمشون بنفس القواعد ═══
CREATE FUNCTION power_now() RETURNS timestamptz LANGUAGE sql STABLE AS $$
	SELECT COALESCE(NULLIF(current_setting('power.now', true), '')::timestamptz, now())
$$;

-- ═══ ١ المواقع: محطة مولدات، بناية، موقع زبون، مولدة حي… — العنوان بنفس قيد geo ═══
CREATE SEQUENCE power_site_seq;
CREATE TABLE power_sites (
	id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code             text NOT NULL UNIQUE DEFAULT ('SITE-' || lpad(nextval('power_site_seq')::text, 3, '0')),
	name             text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	kind             text NOT NULL CHECK (kind IN ('station','building','customer','neighborhood','other')),
	governorate_code text REFERENCES geo_divisions(code),
	district_code    text REFERENCES geo_divisions(code),
	subdistrict_code text REFERENCES geo_divisions(code),
	locality_id      uuid REFERENCES geo_localities(id),
	address_text     text CHECK (address_text IS NULL OR length(address_text) <= 300),
	lat              numeric(9,6) CHECK (lat IS NULL OR lat BETWEEN -90 AND 90),
	lng              numeric(9,6) CHECK (lng IS NULL OR lng BETWEEN -180 AND 180),
	contact_name     text CHECK (contact_name IS NULL OR length(contact_name) <= 80),
	contact_phone    text CHECK (contact_phone IS NULL OR contact_phone ~ '^07[0-9]{9}$'),
	note             text CHECK (note IS NULL OR length(note) <= 1000),
	active           boolean NOT NULL DEFAULT true,
	deactivated_at   timestamptz,
	deactivated_by   uuid REFERENCES accounts(id),
	reason           text,
	created_by       uuid NOT NULL REFERENCES accounts(id),
	created_at       timestamptz NOT NULL DEFAULT power_now(),
	CHECK ((lat IS NULL) = (lng IS NULL)),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX power_sites_name ON power_sites (lower(btrim(name))) WHERE active;

-- ═══ ٢ المولدات ═══
CREATE SEQUENCE power_gen_seq;
CREATE TABLE power_generators (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code            text NOT NULL UNIQUE DEFAULT ('GEN-' || lpad(nextval('power_gen_seq')::text, 3, '0')),
	site_id         uuid NOT NULL REFERENCES power_sites(id),
	name            text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	brand           text CHECK (brand IS NULL OR length(brand) <= 60),
	model           text CHECK (model IS NULL OR length(model) <= 80),
	serial          text CHECK (serial IS NULL OR length(serial) <= 80),
	kva             numeric(7,1) NOT NULL CHECK (kva > 0 AND kva <= 5000),
	fuel            text NOT NULL CHECK (fuel IN ('diesel','petrol','gas')),
	phases          smallint NOT NULL DEFAULT 3 CHECK (phases IN (1,3)),
	tank_l          numeric(8,1) CHECK (tank_l IS NULL OR (tank_l > 0 AND tank_l <= 100000)),
	rated_lph       numeric(6,2) CHECK (rated_lph IS NULL OR (rated_lph > 0 AND rated_lph <= 2000)),
	oil_l           numeric(6,1) CHECK (oil_l IS NULL OR (oil_l > 0 AND oil_l <= 2000)),
	oil_interval_h  integer NOT NULL DEFAULT 250 CHECK (oil_interval_h BETWEEN 50 AND 2000),
	run_hours       numeric(9,1) NOT NULL DEFAULT 0 CHECK (run_hours BETWEEN 0 AND 500000),
	amps_capacity   integer CHECK (amps_capacity IS NULL OR amps_capacity BETWEEN 1 AND 20000),
	commissioned_on date,
	status          text NOT NULL DEFAULT 'standby' CHECK (status IN ('running','standby','down','maintenance')),
	status_at       timestamptz NOT NULL DEFAULT power_now(),
	active          boolean NOT NULL DEFAULT true,
	deactivated_at  timestamptz,
	deactivated_by  uuid REFERENCES accounts(id),
	reason          text,
	created_by      uuid NOT NULL REFERENCES accounts(id),
	created_at      timestamptz NOT NULL DEFAULT power_now(),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX power_generators_serial ON power_generators (upper(btrim(serial))) WHERE serial IS NOT NULL AND btrim(serial) <> '';

-- ═══ ٣ الكهرباء: لوحات التوزيع والقواطع ═══
CREATE SEQUENCE power_panel_seq;
CREATE TABLE power_panels (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE DEFAULT ('PNL-' || lpad(nextval('power_panel_seq')::text, 3, '0')),
	site_id        uuid NOT NULL REFERENCES power_sites(id),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	kind           text NOT NULL CHECK (kind IN ('mdb','smdb','db','ats','sync','meter')),
	generator_id   uuid REFERENCES power_generators(id),
	rated_a        integer CHECK (rated_a IS NULL OR rated_a BETWEEN 1 AND 10000),
	note           text CHECK (note IS NULL OR length(note) <= 500),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT power_now(),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);

CREATE SEQUENCE power_breaker_seq;
CREATE TABLE power_breakers (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE DEFAULT ('BRK-' || lpad(nextval('power_breaker_seq')::text, 4, '0')),
	panel_id       uuid NOT NULL REFERENCES power_panels(id),
	label          text NOT NULL CHECK (length(btrim(label)) BETWEEN 2 AND 120),
	kind           text NOT NULL CHECK (kind IN ('mcb','mccb','acb','rccb','rcbo','fuse','contactor','isolator')),
	rating_a       numeric(7,1) NOT NULL CHECK (rating_a > 0 AND rating_a <= 6300),
	poles          smallint NOT NULL DEFAULT 1 CHECK (poles IN (1,2,3,4)),
	curve          text CHECK (curve IS NULL OR curve IN ('B','C','D','K','Z')),
	breaking_ka    numeric(5,1) CHECK (breaking_ka IS NULL OR (breaking_ka > 0 AND breaking_ka <= 200)),
	trip_ma        integer CHECK (trip_ma IS NULL OR trip_ma IN (10,30,100,300,500,1000)),
	state          text NOT NULL DEFAULT 'on' CHECK (state IN ('on','off','tripped','faulty','locked')),
	state_at       timestamptz NOT NULL DEFAULT power_now(),
	last_test_on   date,
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT power_now(),
	CHECK (kind IN ('rccb','rcbo') OR trip_ma IS NULL),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);

-- ═══ ٤ سلاسل التوريد: موردين القطع والوقود، والفنيين المصلحين (مقاولين) ═══
CREATE SEQUENCE power_supplier_seq;
CREATE TABLE power_suppliers (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE DEFAULT ('SUP-' || lpad(nextval('power_supplier_seq')::text, 3, '0')),
	kind           text NOT NULL CHECK (kind IN ('parts','fuel','contractor')),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	contact_name   text CHECK (contact_name IS NULL OR length(contact_name) <= 80),
	phone          text CHECK (phone IS NULL OR phone ~ '^07[0-9]{9}$'),
	specialties    text[] NOT NULL DEFAULT '{}',
	area           text CHECK (area IS NULL OR length(area) <= 120),
	note           text CHECK (note IS NULL OR length(note) <= 1000),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT power_now(),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX power_suppliers_name ON power_suppliers (kind, lower(btrim(name))) WHERE active;

CREATE SEQUENCE power_part_seq;
CREATE TABLE power_parts (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code       text NOT NULL UNIQUE DEFAULT ('PRT-' || lpad(nextval('power_part_seq')::text, 4, '0')),
	name       text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	part_no    text CHECK (part_no IS NULL OR length(part_no) <= 60),
	category   text NOT NULL CHECK (category IN ('filter','oil','belt','battery','electrical','breaker','cable','engine','cooling','fuel','other')),
	unit       text NOT NULL DEFAULT 'قطعة' CHECK (length(btrim(unit)) BETWEEN 1 AND 20),
	min_qty    numeric(10,2) NOT NULL DEFAULT 0 CHECK (min_qty >= 0),
	qty        numeric(10,2) NOT NULL DEFAULT 0 CHECK (qty >= 0),
	last_cost  numeric(14,0) CHECK (last_cost IS NULL OR last_cost >= 0),
	active     boolean NOT NULL DEFAULT true,
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT power_now()
);
CREATE UNIQUE INDEX power_parts_name ON power_parts (lower(btrim(name))) WHERE active;

-- ═══ ٥ قوائم الفحص (الإدامة والصيانة): كل بند بطريقة فحصه ومداه ═══
CREATE TABLE power_checklists (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{2,40}$'),
	name        text NOT NULL CHECK (length(btrim(name)) BETWEEN 3 AND 120),
	target      text NOT NULL CHECK (target IN ('generator','breaker','panel')),
	kind        text NOT NULL CHECK (kind IN ('inspection','maintenance')),
	items       jsonb NOT NULL CHECK (jsonb_typeof(items) = 'array' AND jsonb_array_length(items) BETWEEN 1 AND 60),
	min_photos  smallint NOT NULL DEFAULT 1 CHECK (min_photos BETWEEN 0 AND 10),
	min_minutes smallint NOT NULL DEFAULT 5 CHECK (min_minutes BETWEEN 0 AND 600),
	reference   text CHECK (reference IS NULL OR length(reference) <= 300),
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid REFERENCES accounts(id), -- فاضي = قالب النظام (من البحث)
	created_at  timestamptz NOT NULL DEFAULT power_now()
);

-- ═══ ٦ خطط الإدامة والصيانة: كل كم يوم و/أو كل كم ساعة تشغيل ═══
CREATE TABLE power_plans (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	title           text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 120),
	checklist_id    uuid NOT NULL REFERENCES power_checklists(id),
	generator_id    uuid REFERENCES power_generators(id),
	panel_id        uuid REFERENCES power_panels(id),
	breaker_id      uuid REFERENCES power_breakers(id),
	every_days      integer CHECK (every_days IS NULL OR every_days BETWEEN 1 AND 1095),
	every_hours     integer CHECK (every_hours IS NULL OR every_hours BETWEEN 10 AND 5000),
	priority        text NOT NULL DEFAULT 'normal' CHECK (priority IN ('low','normal','high','urgent')),
	lead_days       smallint NOT NULL DEFAULT 1 CHECK (lead_days BETWEEN 0 AND 30),
	last_done_at    timestamptz,
	last_done_hours numeric(9,1),
	next_due_on     date,
	active          boolean NOT NULL DEFAULT true,
	deactivated_at  timestamptz,
	reason          text,
	created_by      uuid NOT NULL REFERENCES accounts(id),
	created_at      timestamptz NOT NULL DEFAULT power_now(),
	CHECK (every_days IS NOT NULL OR every_hours IS NOT NULL),
	CHECK (num_nonnulls(generator_id, panel_id, breaker_id) = 1),
	CHECK (every_hours IS NULL OR generator_id IS NOT NULL),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);

-- ═══ ٧ الكادر الميداني: مهاراته وحِمله (الذكاء يوزّع عليها) ═══
CREATE TABLE power_staff (
	account_id   uuid PRIMARY KEY REFERENCES accounts(id),
	skills       text[] NOT NULL CHECK (array_length(skills, 1) >= 1 AND skills <@ ARRAY['generator','electric','mechanic','fuel']::text[]),
	level        smallint NOT NULL DEFAULT 2 CHECK (level BETWEEN 1 AND 3),
	home_site_id uuid REFERENCES power_sites(id),
	max_open     smallint NOT NULL DEFAULT 6 CHECK (max_open BETWEEN 1 AND 30),
	available    boolean NOT NULL DEFAULT true,
	note         text CHECK (note IS NULL OR length(note) <= 300),
	updated_by   uuid NOT NULL REFERENCES accounts(id),
	updated_at   timestamptz NOT NULL DEFAULT power_now()
);

-- ═══ ٨ الأعطال: مولدة أو لوحة أو قاطع — الطبيعة (دائمي/عابر/متقطع) وحالة الجهاز (شغال/جزئي/عاطل) ═══
CREATE SEQUENCE power_fault_seq;
CREATE TABLE power_faults (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code            text NOT NULL UNIQUE DEFAULT ('FLT-' || lpad(nextval('power_fault_seq')::text, 5, '0')),
	site_id         uuid NOT NULL REFERENCES power_sites(id),
	generator_id    uuid REFERENCES power_generators(id),
	panel_id        uuid REFERENCES power_panels(id),
	breaker_id      uuid REFERENCES power_breakers(id),
	domain          text NOT NULL CHECK (domain IN ('generator','electric')),
	category_id     uuid NOT NULL REFERENCES settings_items(id), -- power_gen_faults أو power_elec_faults (settings)
	nature          text NOT NULL CHECK (nature IN ('permanent','transient','intermittent')),
	equipment_state text NOT NULL CHECK (equipment_state IN ('working','partial','down')),
	severity        text NOT NULL CHECK (severity IN ('minor','major','critical')),
	description     text NOT NULL CHECK (length(btrim(description)) BETWEEN 5 AND 2000),
	source          text NOT NULL CHECK (source IN ('staff','report','ai','breaker')),
	reported_by     uuid REFERENCES accounts(id), -- فاضي = الذكاء فتحه
	reported_at     timestamptz NOT NULL DEFAULT power_now(),
	status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_progress','resolved','closed')),
	root_cause      text CHECK (root_cause IS NULL OR length(root_cause) <= 1000),
	resolution      text CHECK (resolution IS NULL OR length(resolution) <= 2000),
	repair_cost     numeric(14,0) NOT NULL DEFAULT 0 CHECK (repair_cost >= 0),
	contractor_id   uuid REFERENCES power_suppliers(id),
	resolved_by     uuid REFERENCES accounts(id),
	resolved_at     timestamptz,
	downtime_min    integer CHECK (downtime_min IS NULL OR downtime_min >= 0),
	report_id       uuid,
	CHECK (num_nonnulls(generator_id, panel_id, breaker_id) <= 1),
	CHECK ((status IN ('resolved','closed')) = (resolved_at IS NOT NULL)),
	CHECK (status NOT IN ('resolved','closed') OR length(btrim(resolution)) >= 3)
);
CREATE INDEX power_faults_open ON power_faults (status, severity) WHERE status IN ('open','in_progress');

CREATE TABLE power_fault_photos (
	fault_id uuid NOT NULL REFERENCES power_faults(id),
	file_id  uuid NOT NULL REFERENCES files(id),
	PRIMARY KEY (fault_id, file_id)
);

-- ═══ ٩ المهام: الذكاء (أو المشرف) يفتحها ويوزّعها، والموظف يقبل ويوصل ويرفع تقرير ═══
CREATE SEQUENCE power_task_seq;
CREATE TABLE power_tasks (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('PWR-' || lpad(nextval('power_task_seq')::text, 5, '0')),
	kind          text NOT NULL CHECK (kind IN ('inspection','maintenance','repair','reading','fuel')),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 160),
	site_id       uuid NOT NULL REFERENCES power_sites(id),
	generator_id  uuid REFERENCES power_generators(id),
	panel_id      uuid REFERENCES power_panels(id),
	breaker_id    uuid REFERENCES power_breakers(id),
	plan_id       uuid REFERENCES power_plans(id),
	plan_cycle    text,
	fault_id      uuid REFERENCES power_faults(id),
	checklist_id  uuid REFERENCES power_checklists(id),
	priority      text NOT NULL DEFAULT 'normal' CHECK (priority IN ('low','normal','high','urgent')),
	due_at        timestamptz NOT NULL,
	note          text CHECK (note IS NULL OR length(note) <= 1000),
	status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open','assigned','accepted','on_site','submitted','approved','returned','cancelled')),
	assigned_to   uuid REFERENCES accounts(id),
	assigned_by   uuid REFERENCES accounts(id), -- فاضي ويا assigned_to = الذكاء وزّعها
	assigned_at   timestamptz,
	ai_reason     jsonb,
	accepted_at   timestamptz,
	arrived_at    timestamptz,
	arrived_lat   numeric(9,6),
	arrived_lng   numeric(9,6),
	submitted_at  timestamptz,
	reviewed_by   uuid REFERENCES accounts(id),
	reviewed_at   timestamptz,
	review_note   text,
	reminded_at   timestamptz,
	declined_by   uuid[] NOT NULL DEFAULT '{}', -- اللي اعتذروا عنها (الذكاء ما يرجعها إلهم)
	created_by    uuid REFERENCES accounts(id), -- فاضي = الذكاء فتحها (خطة، عطل، فحص)
	created_at    timestamptz NOT NULL DEFAULT power_now(),
	cancel_reason text,
	CHECK (num_nonnulls(generator_id, panel_id, breaker_id) <= 1),
	CHECK (status IN ('open','cancelled') OR (assigned_to IS NOT NULL AND assigned_at IS NOT NULL)),
	CHECK (status <> 'cancelled' OR length(btrim(cancel_reason)) >= 3),
	CHECK ((plan_id IS NULL) = (plan_cycle IS NULL)),
	CHECK (kind NOT IN ('inspection','maintenance') OR checklist_id IS NOT NULL)
);
CREATE UNIQUE INDEX power_tasks_plan_cycle ON power_tasks (plan_id, plan_cycle) WHERE plan_id IS NOT NULL;
CREATE INDEX power_tasks_open ON power_tasks (status, due_at) WHERE status NOT IN ('approved','cancelled');
CREATE INDEX power_tasks_assignee ON power_tasks (assigned_to, status);

-- ═══ ١٠ التقارير: إجابات قائمة الفحص + صور + وقت الوصول والرفع + تقييم الذكاء + قرار المشرف ═══
CREATE TABLE power_reports (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	task_id        uuid NOT NULL REFERENCES power_tasks(id),
	by_id          uuid NOT NULL REFERENCES accounts(id),
	arrived_at     timestamptz,
	submitted_at   timestamptz NOT NULL DEFAULT power_now(),
	answers        jsonb NOT NULL CHECK (jsonb_typeof(answers) = 'object'),
	run_hours      numeric(9,1) CHECK (run_hours IS NULL OR run_hours BETWEEN 0 AND 500000),
	notes          text CHECK (notes IS NULL OR length(notes) <= 3000),
	lat            numeric(9,6),
	lng            numeric(9,6),
	ai_score       smallint NOT NULL CHECK (ai_score BETWEEN 0 AND 100),
	ai_grade       text NOT NULL CHECK (ai_grade IN ('excellent','good','fair','poor')),
	ai_findings    jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(ai_findings) = 'array'),
	ai_flags       text[] NOT NULL DEFAULT '{}',
	decision       text CHECK (decision IS NULL OR decision IN ('approved','returned')),
	decided_by     uuid REFERENCES accounts(id),
	decided_at     timestamptz,
	decision_note  text CHECK (decision_note IS NULL OR length(decision_note) <= 1000),
	final_score    smallint CHECK (final_score IS NULL OR final_score BETWEEN 0 AND 100),
	CHECK ((decision IS NULL) = (decided_at IS NULL)),
	CHECK (decision IS DISTINCT FROM 'returned' OR length(btrim(decision_note)) >= 3)
);
CREATE INDEX power_reports_task ON power_reports (task_id, submitted_at DESC);
ALTER TABLE power_faults ADD CONSTRAINT power_faults_report FOREIGN KEY (report_id) REFERENCES power_reports(id);

CREATE TABLE power_report_photos (
	report_id uuid NOT NULL REFERENCES power_reports(id),
	file_id   uuid NOT NULL REFERENCES files(id),
	item_code text CHECK (item_code IS NULL OR length(item_code) <= 40),
	PRIMARY KEY (report_id, file_id)
);

-- ═══ ١١ قراءات التشغيل (العداد، الوقود، الحمل، الفولتية…) ═══
CREATE TABLE power_readings (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	generator_id uuid NOT NULL REFERENCES power_generators(id),
	at           timestamptz NOT NULL DEFAULT power_now(),
	run_hours    numeric(9,1) NOT NULL CHECK (run_hours BETWEEN 0 AND 500000),
	fuel_pct     smallint CHECK (fuel_pct IS NULL OR fuel_pct BETWEEN 0 AND 100),
	load_pct     smallint CHECK (load_pct IS NULL OR load_pct BETWEEN 0 AND 150),
	kwh          numeric(12,1) CHECK (kwh IS NULL OR kwh >= 0),
	voltage      numeric(5,1) CHECK (voltage IS NULL OR voltage BETWEEN 0 AND 1000),
	freq         numeric(4,1) CHECK (freq IS NULL OR freq BETWEEN 0 AND 70),
	oil_bar      numeric(4,1) CHECK (oil_bar IS NULL OR oil_bar BETWEEN 0 AND 20),
	coolant_c    smallint CHECK (coolant_c IS NULL OR coolant_c BETWEEN -30 AND 150),
	battery_v    numeric(4,1) CHECK (battery_v IS NULL OR battery_v BETWEEN 0 AND 60),
	flags        text[] NOT NULL DEFAULT '{}',
	note         text CHECK (note IS NULL OR length(note) <= 500),
	by_id        uuid NOT NULL REFERENCES accounts(id),
	task_id      uuid REFERENCES power_tasks(id),
	created_at   timestamptz NOT NULL DEFAULT power_now(),
	voided_at    timestamptz,
	void_reason  text,
	CHECK ((voided_at IS NULL) = (void_reason IS NULL))
);
CREATE INDEX power_readings_gen ON power_readings (generator_id, at DESC) WHERE voided_at IS NULL;

-- ═══ ١٢ الوقود والدهن والماي ═══
CREATE TABLE power_fuel_logs (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	generator_id uuid NOT NULL REFERENCES power_generators(id),
	kind         text NOT NULL CHECK (kind IN ('fuel','oil_change','oil_topup','coolant')),
	liters       numeric(8,1) NOT NULL CHECK (liters > 0 AND liters <= 100000),
	cost         numeric(14,0) NOT NULL CHECK (cost >= 0),
	supplier_id  uuid REFERENCES power_suppliers(id),
	receipt_no   text CHECK (receipt_no IS NULL OR length(receipt_no) <= 60),
	run_hours    numeric(9,1) CHECK (run_hours IS NULL OR run_hours BETWEEN 0 AND 500000),
	on_day       date NOT NULL,
	note         text CHECK (note IS NULL OR length(note) <= 500),
	anomaly      text CHECK (anomaly IS NULL OR length(anomaly) <= 300),
	by_id        uuid NOT NULL REFERENCES accounts(id),
	at           timestamptz NOT NULL DEFAULT power_now(),
	voided_at    timestamptz,
	void_reason  text,
	CHECK ((voided_at IS NULL) = (void_reason IS NULL))
);
CREATE INDEX power_fuel_gen ON power_fuel_logs (generator_id, kind, on_day DESC) WHERE voided_at IS NULL;

-- ═══ ١٣ حركات القواطع (فصل، إرجاع، فحص، تبديل…) ═══
CREATE TABLE power_breaker_events (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	breaker_id uuid NOT NULL REFERENCES power_breakers(id),
	kind       text NOT NULL CHECK (kind IN ('trip','reset','off','on','lockout','unlock','test','replace','faulty')),
	cause      text CHECK (cause IS NULL OR cause IN ('overload','short','earth','arc','undervoltage','mechanical','manual','unknown')),
	load_a     numeric(7,1) CHECK (load_a IS NULL OR load_a >= 0),
	result     text CHECK (result IS NULL OR result IN ('pass','fail')),
	note       text CHECK (note IS NULL OR length(note) <= 500),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	task_id    uuid REFERENCES power_tasks(id),
	at         timestamptz NOT NULL DEFAULT power_now(),
	CHECK (kind <> 'test' OR result IS NOT NULL)
);
CREATE INDEX power_breaker_events_b ON power_breaker_events (breaker_id, at DESC);

-- ═══ ١٤ طلبات التوريد: قطع، وقود، أو شغل مقاول ═══
CREATE SEQUENCE power_order_seq;
CREATE TABLE power_orders (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('PO-' || lpad(nextval('power_order_seq')::text, 5, '0')),
	supplier_id   uuid NOT NULL REFERENCES power_suppliers(id),
	kind          text NOT NULL CHECK (kind IN ('parts','fuel','service')),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 160),
	generator_id  uuid REFERENCES power_generators(id),
	fault_id      uuid REFERENCES power_faults(id),
	lines         jsonb NOT NULL CHECK (jsonb_typeof(lines) = 'array' AND jsonb_array_length(lines) BETWEEN 1 AND 50),
	total         numeric(14,0) NOT NULL CHECK (total >= 0),
	status        text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested','ordered','received','cancelled')),
	needed_by     date,
	note          text CHECK (note IS NULL OR length(note) <= 1000),
	requested_by  uuid NOT NULL REFERENCES accounts(id),
	requested_at  timestamptz NOT NULL DEFAULT power_now(),
	ordered_at    timestamptz,
	received_at   timestamptz,
	received_by   uuid REFERENCES accounts(id),
	quality       smallint CHECK (quality IS NULL OR quality BETWEEN 1 AND 5),
	cancel_reason text,
	CHECK ((status = 'received') = (received_at IS NOT NULL)),
	CHECK (status <> 'cancelled' OR length(btrim(cancel_reason)) >= 3)
);

CREATE TABLE power_part_moves (
	id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	part_id   uuid NOT NULL REFERENCES power_parts(id),
	delta     numeric(10,2) NOT NULL CHECK (delta <> 0),
	kind      text NOT NULL CHECK (kind IN ('receive','use','adjust')),
	unit_cost numeric(14,0) CHECK (unit_cost IS NULL OR unit_cost >= 0),
	order_id  uuid REFERENCES power_orders(id),
	task_id   uuid REFERENCES power_tasks(id),
	fault_id  uuid REFERENCES power_faults(id),
	generator_id uuid REFERENCES power_generators(id),
	note      text CHECK (note IS NULL OR length(note) <= 300),
	by_id     uuid NOT NULL REFERENCES accounts(id),
	at        timestamptz NOT NULL DEFAULT power_now(),
	CHECK (kind <> 'use' OR delta < 0),
	CHECK (kind <> 'receive' OR delta > 0),
	CHECK (kind = 'adjust' OR unit_cost IS NOT NULL)
);

-- ═══ ١٥ سجل الذكاء: كل قرار (خطة، توزيع، تقييم، تنبيه، تصعيد) ويا «ليش» ═══
CREATE TABLE power_ai_log (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	at          timestamptz NOT NULL DEFAULT power_now(),
	kind        text NOT NULL CHECK (kind IN ('plan','assign','reassign','evaluate','alert','escalate','fault','remind')),
	level       text NOT NULL DEFAULT 'info' CHECK (level IN ('info','warn','danger')),
	title       text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 300),
	target_type text CHECK (target_type IS NULL OR target_type IN ('task','report','fault','generator','breaker','fuel','plan','staff')),
	target_id   uuid,
	account_id  uuid REFERENCES accounts(id),
	why         jsonb NOT NULL CHECK (jsonb_typeof(why) = 'object' AND why <> '{}'::jsonb),
	event_key   text UNIQUE
);
CREATE INDEX power_ai_log_at ON power_ai_log (at DESC);

-- ═══ ماكو حذف بأي جدول — والسجلات المحسومة ما تتغير ═══
CREATE FUNCTION power_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'power: ماكو حذف — أوقفه بسبب'; END IF;
	IF TG_TABLE_NAME IN ('power_ai_log','power_breaker_events','power_part_moves','power_report_photos','power_fault_photos') THEN
		RAISE EXCEPTION 'power: السجل ما يتعدل';
	ELSIF TG_TABLE_NAME = 'power_sites' THEN
		IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
			RAISE EXCEPTION 'power: العنوان غلط: القضاء لازم من المحافظة، والناحية من القضاء';
		END IF;
	ELSIF TG_TABLE_NAME IN ('power_readings','power_fuel_logs') THEN
		IF OLD.voided_at IS NOT NULL OR to_jsonb(NEW) - '{voided_at,void_reason}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{voided_at,void_reason}'::text[] THEN
			RAISE EXCEPTION 'power: السجل ما يتعدل — ألغه بسبب وسجّل من جديد';
		END IF;
	ELSIF TG_TABLE_NAME = 'power_tasks' THEN
		IF OLD.status IN ('approved','cancelled') THEN RAISE EXCEPTION 'power: المهمة المحسومة ما تتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'power_reports' THEN
		IF OLD.decision IS NOT NULL THEN RAISE EXCEPTION 'power: التقرير المحسوم ما يتغير'; END IF;
		IF to_jsonb(NEW) - '{decision,decided_by,decided_at,decision_note,final_score}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{decision,decided_by,decided_at,decision_note,final_score}'::text[] THEN
			RAISE EXCEPTION 'power: التقرير ما يتعدل بعد الرفع';
		END IF;
	ELSIF TG_TABLE_NAME = 'power_faults' THEN
		IF OLD.status = 'closed' THEN RAISE EXCEPTION 'power: العطل المسكّر ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'power_orders' THEN
		IF OLD.status IN ('received','cancelled') THEN RAISE EXCEPTION 'power: الطلب المحسوم ما يتغير'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER power_sites_guard BEFORE INSERT OR UPDATE OR DELETE ON power_sites FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_generators_guard BEFORE DELETE ON power_generators FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_panels_guard BEFORE DELETE ON power_panels FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_breakers_guard BEFORE DELETE ON power_breakers FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_suppliers_guard BEFORE DELETE ON power_suppliers FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_parts_guard BEFORE DELETE ON power_parts FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_checklists_guard BEFORE DELETE ON power_checklists FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_plans_guard BEFORE DELETE ON power_plans FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_staff_guard BEFORE DELETE ON power_staff FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_faults_guard BEFORE UPDATE OR DELETE ON power_faults FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_fault_photos_guard BEFORE UPDATE OR DELETE ON power_fault_photos FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_tasks_guard BEFORE UPDATE OR DELETE ON power_tasks FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_reports_guard BEFORE UPDATE OR DELETE ON power_reports FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_report_photos_guard BEFORE UPDATE OR DELETE ON power_report_photos FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_readings_guard BEFORE UPDATE OR DELETE ON power_readings FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_fuel_logs_guard BEFORE UPDATE OR DELETE ON power_fuel_logs FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_breaker_events_guard BEFORE UPDATE OR DELETE ON power_breaker_events FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_orders_guard BEFORE UPDATE OR DELETE ON power_orders FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_part_moves_guard BEFORE UPDATE OR DELETE ON power_part_moves FOR EACH ROW EXECUTE FUNCTION power_guard();
CREATE TRIGGER power_ai_log_guard BEFORE UPDATE OR DELETE ON power_ai_log FOR EACH ROW EXECUTE FUNCTION power_guard();
`})
}
