package finance

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 39, App: "finance", Name: "finance_audit_credit", SQL: `
CREATE TABLE finance_config (
	id                  integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
	credit_overdue_days integer NOT NULL DEFAULT 30 CHECK (credit_overdue_days BETWEEN 1 AND 365), -- ٢.٢
	updated_by          uuid REFERENCES accounts(id),
	updated_at          timestamptz NOT NULL DEFAULT now()
);
INSERT INTO finance_config (id) VALUES (1);

-- ═══ ١ التدقيق: حكم المحاسب على الحجز المنجز (الحالي)، وكل تغيير نسخة ما تنمحي (١.٣) ═══
CREATE TABLE booking_audits (
	booking_id   uuid PRIMARY KEY REFERENCES bookings(id),
	version      integer NOT NULL DEFAULT 1,
	verdict      text NOT NULL CHECK (verdict IN ('match','mismatch','price_error')),
	kind         text NOT NULL DEFAULT 'normal' CHECK (kind IN ('normal','credit','free')),
	expected     bigint NOT NULL CHECK (expected >= 0),  -- مجموع بنود الحجز وقت التدقيق
	received     bigint NOT NULL CHECK (received >= 0),  -- اللي دخل فعلاً
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	status       text NOT NULL DEFAULT 'audited' CHECK (status IN ('audited','approved')),
	invoice_no   text CHECK (invoice_no IS NULL OR length(btrim(invoice_no)) BETWEEN 1 AND 60),
	audited_by   uuid NOT NULL REFERENCES accounts(id),
	audited_at   timestamptz NOT NULL DEFAULT now(),
	approved_by  uuid REFERENCES accounts(id),
	approved_at  timestamptz,
	CHECK (verdict = 'match' OR length(btrim(note)) >= 3),                       -- ١.١
	CHECK (kind <> 'free' OR (received = 0 AND length(btrim(note)) >= 3)),         -- المجاني صفر بسبب
	CHECK (kind <> 'credit' OR received < expected),                              -- الآجل بيه باقي
	CHECK (status <> 'approved' OR verdict = 'match'),                            -- ١.٢ المطابق بس ينعتمد
	CHECK (status <> 'approved' OR kind <> 'normal' OR invoice_no IS NOT NULL),   -- ١.٢ برقم فاتورة (إلا الآجل والمجاني)
	CHECK ((status = 'approved') = (approved_by IS NOT NULL AND approved_at IS NOT NULL))
);
CREATE INDEX booking_audits_status ON booking_audits (status, audited_at);
CREATE UNIQUE INDEX booking_audits_invoice_once ON booking_audits (lower(btrim(invoice_no))) WHERE invoice_no IS NOT NULL AND status = 'approved';

CREATE TABLE booking_audit_versions (
	id         bigserial PRIMARY KEY,
	booking_id uuid NOT NULL REFERENCES bookings(id),
	version    integer NOT NULL,
	action     text NOT NULL CHECK (action IN ('audit','edit','approve','withdraw')),
	verdict    text NOT NULL,
	kind       text NOT NULL,
	expected   bigint NOT NULL,
	received   bigint NOT NULL,
	note       text,
	invoice_no text,
	reason     text,
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	CHECK (action <> 'withdraw' OR length(btrim(reason)) >= 3)
);
CREATE INDEX booking_audit_versions_b ON booking_audit_versions (booking_id, id);

-- ═══ ٢ الآجل: ينفتح باعتماد تدقيق «آجل» بالباقي، ويتسدد بدفعات ═══
CREATE TABLE credits (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	customer_id uuid NOT NULL REFERENCES customers(id),
	amount      bigint NOT NULL CHECK (amount > 0),
	status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','paid','void')),
	opened_by   uuid NOT NULL REFERENCES accounts(id),
	opened_at   timestamptz NOT NULL DEFAULT now(),
	closed_at   timestamptz,
	reason      text,
	CHECK (status <> 'void' OR length(btrim(reason)) >= 3)
);
CREATE UNIQUE INDEX credits_open_once ON credits (booking_id) WHERE status = 'open';
CREATE INDEX credits_status ON credits (status, opened_at);

CREATE TABLE credit_payments (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	credit_id   uuid NOT NULL REFERENCES credits(id),
	amount      bigint NOT NULL CHECK (amount > 0),
	paid_on     date NOT NULL,
	note        text CHECK (note IS NULL OR length(note) <= 500),
	status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active','cancelled')),
	reason      text,
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	CHECK (status <> 'cancelled' OR length(btrim(reason)) >= 3)
);
CREATE INDEX credit_payments_c ON credit_payments (credit_id, status);

-- ═══ الحمايات: ماكو حذف، النسخ تنضاف بس، المعتمد ما يتعدل إلا بسحب الاعتماد ═══
CREATE FUNCTION finance_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'finance: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'booking_audit_versions' THEN RAISE EXCEPTION 'finance: النسخ تنضاف بس'; END IF;
	IF TG_TABLE_NAME = 'booking_audits' THEN
		IF OLD.status = 'approved' AND NEW.status = 'approved' THEN RAISE EXCEPTION 'finance: المعتمد ما يتعدل — اسحب الاعتماد بسبب'; END IF;
		IF NEW.version <> OLD.version + 1 THEN RAISE EXCEPTION 'finance: كل تغيير نسخة جديدة'; END IF;
	ELSIF TG_TABLE_NAME = 'credits' THEN
		IF OLD.status = 'void' THEN RAISE EXCEPTION 'finance: الآجل الملغي ما ينعاد'; END IF;
		IF OLD.status = 'paid' AND NEW.status <> 'open' THEN RAISE EXCEPTION 'finance: الآجل المسدد يرجع مفتوح بس (إلغاء دفعة)'; END IF;
		IF NEW.amount <> OLD.amount OR NEW.booking_id <> OLD.booking_id THEN RAISE EXCEPTION 'finance: مبلغ الآجل ثابت'; END IF;
	ELSIF TG_TABLE_NAME = 'credit_payments' THEN
		IF OLD.status = 'cancelled' THEN RAISE EXCEPTION 'finance: الدفعة الملغية ما تتغير'; END IF;
		IF NEW.amount <> OLD.amount OR NEW.paid_on <> OLD.paid_on OR NEW.credit_id <> OLD.credit_id THEN RAISE EXCEPTION 'finance: الدفعة ما تتعدل — ألغها بسبب'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER booking_audits_guard BEFORE UPDATE OR DELETE ON booking_audits FOR EACH ROW EXECUTE FUNCTION finance_guard();
CREATE TRIGGER booking_audit_versions_guard BEFORE UPDATE OR DELETE ON booking_audit_versions FOR EACH ROW EXECUTE FUNCTION finance_guard();
CREATE TRIGGER credits_guard BEFORE UPDATE OR DELETE ON credits FOR EACH ROW EXECUTE FUNCTION finance_guard();
CREATE TRIGGER credit_payments_guard BEFORE UPDATE OR DELETE ON credit_payments FOR EACH ROW EXECUTE FUNCTION finance_guard();
`})
}
