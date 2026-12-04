package training

import (
	_ "alamani/internal/apps/bookings"   // الحجز مصدر الحاجة
	_ "alamani/internal/apps/evaluation" // تقييم الليدر
	"alamani/internal/platform/db"
)

// الماتشينغ (rules/TRAINING.md — مسودة ت٦١ على قرار دازاي 11-12).
func init() {
	db.Register(db.Migration{Version: 61, App: "training", Name: "training_needs", SQL: `
CREATE TABLE training_needs (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id    uuid NOT NULL REFERENCES accounts(id),
	kind          text NOT NULL CHECK (kind IN ('booking_issue','manual')),     -- ١.١ إلزامي من حجز · ١.٢ اقتراح
	topic         text NOT NULL CHECK (length(btrim(topic)) BETWEEN 2 AND 200),
	reason        text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 1500),
	booking_id    uuid REFERENCES bookings(id),
	rating_id     uuid UNIQUE REFERENCES eval_ratings(id),                      -- التقييم الواحد يفتح حاجة وحدة
	status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_training','done','dismissed')),
	due_at        timestamptz,
	created_by    uuid REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	started_at    timestamptz,
	started_by    uuid REFERENCES accounts(id),
	done_at       timestamptz,
	report_text   text,
	report_score  smallint CHECK (report_score BETWEEN 1 AND 5),
	reported_by   uuid REFERENCES accounts(id),
	dismiss_note  text,
	dismissed_by  uuid REFERENCES accounts(id),
	overdue_sent  boolean NOT NULL DEFAULT false,
	CHECK ((kind = 'booking_issue') = (due_at IS NOT NULL AND rating_id IS NOT NULL)),
	CHECK (kind = 'booking_issue' OR created_by IS NOT NULL),
	CHECK (status <> 'dismissed' OR (kind = 'manual' AND length(btrim(dismiss_note)) >= 3)),  -- ١.١ الإلزامي ما ينلغي
	CHECK (status <> 'done' OR (length(btrim(report_text)) >= 10 AND report_score IS NOT NULL AND started_at IS NOT NULL))
);
CREATE INDEX training_needs_account ON training_needs (account_id, status);

CREATE FUNCTION training_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'training: ماكو حذف'; END IF;
	IF OLD.status IN ('done','dismissed') THEN RAISE EXCEPTION 'training: المحسوم ما يتغير'; END IF;
	IF (NEW.account_id, NEW.kind, NEW.topic, NEW.reason, NEW.booking_id, NEW.rating_id, NEW.due_at, NEW.created_at) IS DISTINCT FROM
	   (OLD.account_id, OLD.kind, OLD.topic, OLD.reason, OLD.booking_id, OLD.rating_id, OLD.due_at, OLD.created_at) THEN
		RAISE EXCEPTION 'training: أصل الحاجة ثابت';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER training_needs_guard BEFORE UPDATE OR DELETE ON training_needs FOR EACH ROW EXECUTE FUNCTION training_guard();
`})
}
