package fleet

import "alamani/internal/platform/db"

// مراجعة 12-04: المسؤول يلغي مشوار مفتوح غلط (بسبب)، ويصحّح عداد السيارة (بسبب — يتسجل).
func init() {
	db.Register(db.Migration{Version: 51, App: "fleet", Name: "trip_cancel_odometer_fix", SQL: `
ALTER TABLE fleet_missions DROP CONSTRAINT fleet_missions_status_check;
ALTER TABLE fleet_missions ADD CONSTRAINT fleet_missions_status_check CHECK (status IN ('open','done','cancelled'));
ALTER TABLE fleet_missions ADD COLUMN cancel_reason text;
ALTER TABLE fleet_missions ADD CONSTRAINT fleet_missions_cancel_reason CHECK ((status = 'cancelled') = (cancel_reason IS NOT NULL AND length(btrim(cancel_reason)) >= 3));
CREATE OR REPLACE FUNCTION fleet_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'fleet: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'fleet_documents' THEN RAISE EXCEPTION 'fleet: الورقة ما تتعدل — سجّل ورقة جديدة'; END IF;
	IF TG_TABLE_NAME = 'fleet_missions' THEN
		IF OLD.status <> 'open' THEN RAISE EXCEPTION 'fleet: المشوار المنتهي أو الملغي ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'fleet_logs' THEN
		IF OLD.voided_at IS NOT NULL OR to_jsonb(NEW) - '{voided_at,void_reason}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{voided_at,void_reason}'::text[] THEN
			RAISE EXCEPTION 'fleet: السجل ما يتعدل — ألغه بسبب وسجّل من جديد';
		END IF;
	END IF;
	RETURN NEW;
END $$;
`})
}
