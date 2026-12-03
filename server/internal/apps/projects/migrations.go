package projects

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 36, App: "projects", Name: "projects", SQL: `
CREATE TABLE projects_config (
	id            integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
	contract_days integer NOT NULL DEFAULT 30 CHECK (contract_days BETWEEN 1 AND 365), -- ٤.٣
	stall_days    integer NOT NULL DEFAULT 14 CHECK (stall_days BETWEEN 1 AND 365),    -- ٦.١
	updated_by    uuid REFERENCES accounts(id),
	updated_at    timestamptz NOT NULL DEFAULT now()
);
INSERT INTO projects_config (id) VALUES (1);

CREATE TABLE project_counters (year integer PRIMARY KEY, last integer NOT NULL);

-- ═══ ١ المراحل: 1 اتصال · 2 كشف · 3 عرض سعر · 4 عقد · 5 تجهيز المنتجات · 6 التنفيذ · 7 التسليم والاستلام · 8 مكتمل ═══
CREATE TABLE projects (
	id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code               text NOT NULL UNIQUE CHECK (code ~ '^PRJ-[0-9]{4}-[0-9]{4,}$'), -- ١.٤
	name_ar            text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 160),
	customer_id        uuid NOT NULL REFERENCES customers(id),
	booking_id         uuid UNIQUE REFERENCES bookings(id),       -- ٣.١ حجز واحد = مشروع واحد
	owner_id           uuid NOT NULL REFERENCES accounts(id),     -- ٢.١ صاحب المشروع (الموجّه إله)
	stage              smallint NOT NULL DEFAULT 1 CHECK (stage BETWEEN 1 AND 8),
	status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active','hold','rejected','done')), -- ١.٢
	reason             text,
	notes              text CHECK (notes IS NULL OR length(notes) <= 2000),
	quotation_id       uuid UNIQUE REFERENCES quotations(id),     -- ٤.١ عرض واحد
	contract_value     bigint CHECK (contract_value IS NULL OR contract_value >= 0), -- ٤.٢ يثبت بالتوقيع
	contract_signed_at timestamptz,
	contract_file_id   uuid REFERENCES files(id),
	unpaid_reason      text,                                      -- ٤.٥ الباقي غير المدفوع
	last_move_at       timestamptz NOT NULL DEFAULT now(),        -- ٦.١
	created_by         uuid NOT NULL REFERENCES accounts(id),
	created_at         timestamptz NOT NULL DEFAULT now(),
	closed_at          timestamptz,
	CHECK (status <> 'rejected' OR length(btrim(reason)) >= 3),
	CHECK ((status = 'done') = (stage = 8)),
	CHECK ((contract_signed_at IS NULL) = (contract_value IS NULL)),
	CHECK ((contract_signed_at IS NULL) = (contract_file_id IS NULL))
);
CREATE INDEX projects_owner ON projects (owner_id, status);
CREATE INDEX projects_status ON projects (status, stage);

-- ٢.١ الموجّه إلهم (يشوفون ويرفعون صور وتقارير)
CREATE TABLE project_viewers (
	project_id uuid NOT NULL REFERENCES projects(id),
	account_id uuid NOT NULL REFERENCES accounts(id),
	active     boolean NOT NULL DEFAULT true,
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (project_id, account_id)
);

-- ١.٣ صور المتابعة ويا اسم المرحلة، والتقارير (زيارة · كشف · ملاحظة)
CREATE TABLE project_photos (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id uuid NOT NULL REFERENCES projects(id),
	stage      smallint NOT NULL CHECK (stage BETWEEN 1 AND 8),
	file_id    uuid NOT NULL REFERENCES files(id),
	caption    text CHECK (caption IS NULL OR length(caption) <= 300),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE project_reports (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id uuid NOT NULL REFERENCES projects(id),
	kind       text NOT NULL CHECK (kind IN ('visit','survey','note')),
	stage      smallint NOT NULL CHECK (stage BETWEEN 1 AND 8),
	body       text NOT NULL CHECK (length(btrim(body)) BETWEEN 3 AND 8000),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);

-- ٤.٤ الدفعات: صاحب المشروع يسجّل، وغيره يأكد
CREATE TABLE project_payments (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id   uuid NOT NULL REFERENCES projects(id),
	amount       bigint NOT NULL CHECK (amount > 0),
	paid_on      date NOT NULL,
	note         text CHECK (note IS NULL OR length(note) <= 500),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','confirmed','cancelled')),
	recorded_by  uuid NOT NULL REFERENCES accounts(id),
	recorded_at  timestamptz NOT NULL DEFAULT now(),
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	reason       text,
	CHECK (decided_by IS NULL OR decided_by <> recorded_by),
	CHECK ((status = 'pending') = (decided_by IS NULL)),
	CHECK (status <> 'cancelled' OR length(btrim(reason)) >= 3)
);
CREATE INDEX project_payments_project ON project_payments (project_id, status);

-- ٤.٢ تعديل العقد الموقّع — يرفع
CREATE TABLE project_contract_changes (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id uuid NOT NULL REFERENCES projects(id),
	old_value  bigint NOT NULL,
	new_value  bigint NOT NULL CHECK (new_value >= 0),
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	decided_at timestamptz
);
CREATE UNIQUE INDEX project_contract_changes_one ON project_contract_changes (project_id) WHERE status = 'pending';

CREATE TABLE project_events (
	id         bigserial PRIMARY KEY,
	project_id uuid NOT NULL REFERENCES projects(id),
	kind       text NOT NULL,
	from_v     text,
	to_v       text,
	note       text,
	by_id      uuid REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX project_events_p ON project_events (project_id, id);

-- ═══ الحمايات: ماكو حذف، السجلات تنضاف بس، المحسوم ما ينعاد، والقيمة الموقّعة ما تتغير إلا بموافقة ═══
CREATE FUNCTION projects_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'projects: ماكو حذف'; END IF;
	IF TG_TABLE_NAME IN ('project_photos','project_reports','project_events') THEN RAISE EXCEPTION 'projects: السجل ينضاف بس'; END IF;
	IF TG_TABLE_NAME = 'projects' THEN
		IF OLD.status IN ('rejected','done') THEN RAISE EXCEPTION 'projects: المشروع المحسوم ما ينعاد'; END IF;
		IF NEW.code <> OLD.code OR NEW.customer_id <> OLD.customer_id OR NEW.created_by <> OLD.created_by THEN RAISE EXCEPTION 'projects: الرقم والزبون ثابتين'; END IF;
		IF OLD.booking_id IS NOT NULL AND NEW.booking_id IS DISTINCT FROM OLD.booking_id THEN RAISE EXCEPTION 'projects: الحجز المربوط ثابت'; END IF;
		IF OLD.contract_signed_at IS NOT NULL AND NEW.quotation_id IS DISTINCT FROM OLD.quotation_id THEN RAISE EXCEPTION 'projects: العقد موقّع — العرض ثابت'; END IF;
		IF OLD.contract_signed_at IS NOT NULL AND NEW.contract_value IS DISTINCT FROM OLD.contract_value
			AND current_setting('projects.contract_change', true) IS DISTINCT FROM 'approved' THEN
			RAISE EXCEPTION 'projects: قيمة العقد الموقّع تتغير بموافقة بس';
		END IF;
	ELSIF TG_TABLE_NAME = 'project_payments' THEN
		IF OLD.status = 'cancelled' THEN RAISE EXCEPTION 'projects: الدفعة الملغية ما تتغير'; END IF;
		IF NEW.amount <> OLD.amount OR NEW.paid_on <> OLD.paid_on OR NEW.recorded_by <> OLD.recorded_by THEN RAISE EXCEPTION 'projects: الدفعة ما تتعدل — ألغها وسجّل غيرها'; END IF;
	ELSIF TG_TABLE_NAME = 'project_contract_changes' THEN
		IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'projects: الطلب المحسوم ما ينعاد'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER projects_guard BEFORE UPDATE OR DELETE ON projects FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_viewers_guard BEFORE DELETE ON project_viewers FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_photos_guard BEFORE UPDATE OR DELETE ON project_photos FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_reports_guard BEFORE UPDATE OR DELETE ON project_reports FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_events_guard BEFORE UPDATE OR DELETE ON project_events FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_payments_guard BEFORE UPDATE OR DELETE ON project_payments FOR EACH ROW EXECUTE FUNCTION projects_guard();
CREATE TRIGGER project_contract_changes_guard BEFORE UPDATE OR DELETE ON project_contract_changes FOR EACH ROW EXECUTE FUNCTION projects_guard();

-- ٤.٢ تعديل العقد الموقّع: مدير الهندسية (الأدمن يگدر يرسم غيره)
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at)
VALUES ('projects.contract_change', 'default', 1, 'تعديل عقد موقّع — مدير الهندسية',
	'[{"name": "موافقة مدير الهندسية", "seat": "unit", "unit": "eng"}]', 'active', now());
`})
}
