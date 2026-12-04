package quality

import "alamani/internal/platform/db"

// المرحلة ب (قواعد الزبائن ٩ — «بعد الحجوزات»، معتمدة 12-03): متابعة ما بعد الحجز، الصيانة الوقائية، وحجز الشكوى.
func init() {
	db.Register(db.Migration{Version: 53, App: "quality", Name: "followups_preventive", SQL: `
-- ٦.٤/٩ المتابعة تبدي من يوم تشغيلها — الحجوزات المنجزة قبلها ما تغرّق القائمة (ت٥١)
ALTER TABLE quality_settings ADD COLUMN followup_since timestamptz NOT NULL DEFAULT now();

-- ═══ متابعة ما بعد الحجز (٩): وحدة لكل حجز منجز ═══
-- بانتظار ← تمام (الزبون راضي) · مشكلة (تنفتح شكوى مربوطة بالحجز) · ما يرد (بعد ٣ محاولات)
CREATE TABLE quality_followups (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id    uuid NOT NULL UNIQUE REFERENCES bookings(id),
	customer_id   uuid NOT NULL REFERENCES customers(id),
	done_at       timestamptz NOT NULL,
	due_at        timestamptz NOT NULL, -- ٦.٤ الإنجاز + مهلة المتابعة (يوم)
	assignee_id   uuid REFERENCES accounts(id),
	status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','ok','problem','no_answer')),
	attempts      integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
	first_call_at timestamptz, -- أول اتصال (حتى لو ما رد) — منه بند التقييم «الاتصال خلال يوم»
	note          text CHECK (note IS NULL OR length(note) <= 2000),
	complaint_id  uuid REFERENCES complaints(id),
	decided_by    uuid REFERENCES accounts(id),
	decided_at    timestamptz,
	overdue_sent  boolean NOT NULL DEFAULT false,
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK ((status = 'problem') = (complaint_id IS NOT NULL)),
	CHECK (status = 'pending' OR first_call_at IS NOT NULL),
	CHECK (status <> 'no_answer' OR attempts = 3)
);
CREATE INDEX quality_followups_open ON quality_followups (due_at) WHERE status = 'pending';
CREATE INDEX quality_followups_assignee ON quality_followups (assignee_id) WHERE status = 'pending';
CREATE FUNCTION quality_followups_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quality: المتابعة ما تنحذف'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'quality: المتابعة المحسومة ما تتغير'; END IF;
	IF (NEW.booking_id, NEW.customer_id, NEW.done_at, NEW.due_at) IS DISTINCT FROM (OLD.booking_id, OLD.customer_id, OLD.done_at, OLD.due_at) THEN
		RAISE EXCEPTION 'quality: تفاصيل المتابعة ما تتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER quality_followups_guard BEFORE UPDATE OR DELETE ON quality_followups FOR EACH ROW EXECUTE FUNCTION quality_followups_guard();

-- ═══ الصيانة الوقائية (٩): قرار الجودة على الزبون يخفيه من القائمة لمدة (مثل القديم، بلاغ #55) ═══
CREATE TABLE quality_preventive_decisions (
	id           bigserial PRIMARY KEY,
	customer_id  uuid NOT NULL REFERENCES customers(id),
	decision     text NOT NULL CHECK (decision IN ('booked','declined','no_answer','postponed')),
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	hidden_until timestamptz NOT NULL,
	by_id        uuid NOT NULL REFERENCES accounts(id),
	at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX quality_preventive_customer ON quality_preventive_decisions (customer_id, hidden_until DESC);
CREATE FUNCTION quality_preventive_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'quality: قرارات الصيانة الوقائية تنضاف بس'; END $$;
CREATE TRIGGER quality_preventive_append_only BEFORE UPDATE OR DELETE ON quality_preventive_decisions FOR EACH ROW EXECUTE FUNCTION quality_preventive_append_only();

-- ═══ حجز الشكوى (٩): ربطه يخلي الشكوى «قيد المعالجة» ═══
ALTER TABLE complaints ADD COLUMN fix_booking_id uuid REFERENCES bookings(id);
ALTER TABLE complaint_events DROP CONSTRAINT complaint_events_event_check;
ALTER TABLE complaint_events ADD CONSTRAINT complaint_events_event_check CHECK (event IN ('created','assigned','reassigned','contacted','note','handled','reopened','closed','employee_linked','overdue_contact','overdue_resolve','booking_linked','from_followup'));
`})
}
