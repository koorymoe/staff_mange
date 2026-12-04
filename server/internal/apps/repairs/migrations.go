package repairs

import (
	_ "alamani/internal/apps/customers" // repair_tickets.customer_id
	"alamani/internal/platform/db"
)

func init() {
	db.Register(db.Migration{Version: 73, App: "repairs", Name: "repair_tickets", SQL: `
-- REPAIRS.md: صيانة أجهزة الزبائن بالورشة (القديم «صيانة الاجهزة» — DeviceMaintenanceTicket):
-- جديدة (موعد) ← استلمنا الجهاز ← سلّمناه (شنو انسوى)، أو إلغاء بسبب. ماكو حذف.
CREATE SEQUENCE repair_ticket_seq;
CREATE TABLE repair_tickets (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code         text NOT NULL UNIQUE DEFAULT ('RP-' || lpad(nextval('repair_ticket_seq')::text, 5, '0')),
	customer_id  uuid NOT NULL REFERENCES customers(id),
	device       text NOT NULL CHECK (char_length(btrim(device)) BETWEEN 2 AND 120),
	serial       text CHECK (serial IS NULL OR char_length(serial) <= 80),
	problem      text NOT NULL CHECK (char_length(btrim(problem)) BETWEEN 3 AND 1000),
	appointment  date,
	status       text NOT NULL DEFAULT 'new' CHECK (status IN ('new','received','delivered','cancelled')),
	created_by   uuid NOT NULL REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	received_at  timestamptz,
	received_by  uuid REFERENCES accounts(id),
	delivered_at timestamptz,
	delivered_by uuid REFERENCES accounts(id),
	work_done    text CHECK (work_done IS NULL OR char_length(btrim(work_done)) BETWEEN 3 AND 1000),
	cancelled_at timestamptz,
	cancelled_by uuid REFERENCES accounts(id),
	cancel_reason text CHECK (cancel_reason IS NULL OR char_length(btrim(cancel_reason)) >= 5),
	CHECK ((received_at IS NULL) = (received_by IS NULL)),
	CHECK ((delivered_at IS NULL) = (delivered_by IS NULL) AND (delivered_at IS NULL) = (work_done IS NULL)),
	CHECK ((cancelled_at IS NULL) = (cancelled_by IS NULL) AND (cancelled_at IS NULL) = (cancel_reason IS NULL)),
	CHECK (delivered_at IS NULL OR (received_at IS NOT NULL AND delivered_at >= received_at)),
	CHECK (status <> 'new' OR (received_at IS NULL AND delivered_at IS NULL AND cancelled_at IS NULL)),
	CHECK (status <> 'received' OR (received_at IS NOT NULL AND delivered_at IS NULL AND cancelled_at IS NULL)),
	CHECK (status <> 'delivered' OR (delivered_at IS NOT NULL AND cancelled_at IS NULL)),
	CHECK (status <> 'cancelled' OR (cancelled_at IS NOT NULL AND delivered_at IS NULL))
);
CREATE INDEX repair_tickets_open ON repair_tickets (status, created_at) WHERE status IN ('new','received');
CREATE INDEX repair_tickets_customer ON repair_tickets (customer_id);

CREATE FUNCTION repairs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'repairs: ماكو حذف'; END IF;
	IF OLD.status IN ('delivered','cancelled') THEN RAISE EXCEPTION 'repairs: التذكرة المسكّرة ما تتعدل'; END IF;
	IF (NEW.code, NEW.customer_id, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'repairs: الرقم والزبون ثابتين';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER repairs_guard BEFORE UPDATE OR DELETE ON repair_tickets FOR EACH ROW EXECUTE FUNCTION repairs_guard();
`})
}
