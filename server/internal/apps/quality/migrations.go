package quality

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 21, App: "quality", Name: "complaints", SQL: `
-- ═══ إعدادات الجودة (قواعد الزبائن ٦.١ — تندخل من الصفحة، القيم الأولى من قرار 11-21) ═══
CREATE TABLE quality_settings (
	id             boolean PRIMARY KEY DEFAULT true CHECK (id),
	unit_id        uuid REFERENCES org_units(id), -- وحدة «متابعة الجودة والشكاوي»: منها التكليف التلقائي (٥.٣)
	contact_hours  numeric(5,2) NOT NULL DEFAULT 2 CHECK (contact_hours > 0),   -- ٦.٢ اتصال خلال ساعتين
	resolve_days   numeric(5,2) NOT NULL DEFAULT 3 CHECK (resolve_days > 0),    -- ٦.٢ حل خلال ٣ أيام
	vip_hours      numeric(5,2) NOT NULL DEFAULT 24 CHECK (vip_hours > 0),      -- ٦.٣ VIP خلال ٢٤ ساعة
	followup_hours numeric(5,2) NOT NULL DEFAULT 24 CHECK (followup_hours > 0), -- ٦.٤ متابعة ما بعد الحجز (ويا الحجوزات)
	updated_by     uuid REFERENCES accounts(id),
	updated_at     timestamptz NOT NULL DEFAULT now()
);
INSERT INTO quality_settings DEFAULT VALUES;
CREATE FUNCTION quality_settings_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'quality: الإعدادات ما تنحذف'; END $$;
CREATE TRIGGER quality_settings_no_delete BEFORE DELETE ON quality_settings FOR EACH ROW EXECUTE FUNCTION quality_settings_no_delete();

CREATE SEQUENCE complaint_code_seq;

-- ═══ الشكوى (٥): أربع حالات، مكلّف، مهل، والموظف المسبّب دليل بس ═══
CREATE TABLE complaints (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('CMP-' || lpad(nextval('complaint_code_seq')::text, 5, '0')),
	customer_id   uuid NOT NULL REFERENCES customers(id), -- ٥.١ إجباري
	booking_ref   text CHECK (booking_ref IS NULL OR length(booking_ref) BETWEEN 1 AND 80), -- ٥.١ الحجز اختياري (يرتبط بتطبيق الحجوزات بعدين)
	category_id   uuid REFERENCES settings_items(id), -- نوع المشكلة (قائمة complaint_types)
	description   text NOT NULL CHECK (length(btrim(description)) BETWEEN 5 AND 2000),
	vip           boolean NOT NULL DEFAULT false, -- ٤.٢ وقت التسجيل
	status        text NOT NULL DEFAULT 'new' CHECK (status IN ('new','in_progress','handled','closed')), -- ٥.٢
	assignee_id   uuid REFERENCES accounts(id), -- ٥.٣
	employee_id   uuid REFERENCES accounts(id), -- ٥.٥ الموظف المسبّب (دليل)
	employee_confirmed boolean NOT NULL DEFAULT false,
	contact_due   timestamptz NOT NULL,
	resolve_due   timestamptz NOT NULL,
	first_contact_at timestamptz,
	handled_at    timestamptz,
	closed_at     timestamptz,
	close_kind    text CHECK (close_kind IN ('satisfied','no_answer')),
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'closed') = (closed_at IS NOT NULL AND close_kind IS NOT NULL)),
	CHECK (status NOT IN ('handled','closed') OR handled_at IS NOT NULL OR close_kind = 'no_answer'),
	CHECK (NOT employee_confirmed OR employee_id IS NOT NULL)
);
CREATE INDEX complaints_open ON complaints (status) WHERE status <> 'closed';
CREATE INDEX complaints_customer ON complaints (customer_id);
CREATE INDEX complaints_assignee ON complaints (assignee_id) WHERE status <> 'closed';

-- ماكو حذف، والمغلقة ما تتغير، وتفاصيلها ما تتعدل
CREATE FUNCTION complaints_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quality: ماكو حذف للشكوى'; END IF;
	IF OLD.status = 'closed' THEN RAISE EXCEPTION 'quality: الشكوى المغلقة ما تتغير'; END IF;
	IF (NEW.code, NEW.customer_id, NEW.booking_ref, NEW.description, NEW.vip, NEW.created_by, NEW.created_at, NEW.contact_due, NEW.resolve_due)
		IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.booking_ref, OLD.description, OLD.vip, OLD.created_by, OLD.created_at, OLD.contact_due, OLD.resolve_due) THEN
		RAISE EXCEPTION 'quality: تفاصيل الشكوى ما تتعدل — الملاحظات تنضاف بالسجل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER complaints_guard BEFORE UPDATE OR DELETE ON complaints FOR EACH ROW EXECUTE FUNCTION complaints_guard();

-- سجل الشكوى: كل خطوة (منو، شنو، ملاحظة) — يُضاف بس
CREATE TABLE complaint_events (
	id           bigserial PRIMARY KEY,
	complaint_id uuid NOT NULL REFERENCES complaints(id),
	event        text NOT NULL CHECK (event IN ('created','assigned','reassigned','contacted','note','handled','reopened','closed','employee_linked','overdue_contact','overdue_resolve')),
	actor_id     uuid REFERENCES accounts(id), -- NULL = النظام
	note         text CHECK (note IS NULL OR length(note) <= 2000),
	at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX complaint_events_by ON complaint_events (complaint_id, id);
-- المتأخر ينبلغ مرة وحدة
CREATE UNIQUE INDEX complaint_overdue_once ON complaint_events (complaint_id, event) WHERE event IN ('overdue_contact','overdue_resolve');
CREATE FUNCTION complaint_events_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'quality: سجل الشكوى ينضاف بس'; END $$;
CREATE TRIGGER complaint_events_append_only BEFORE UPDATE OR DELETE ON complaint_events FOR EACH ROW EXECUTE FUNCTION complaint_events_append_only();
`})
}
