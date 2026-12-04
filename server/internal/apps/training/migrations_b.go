package training

import (
	_ "alamani/internal/apps/services" // قائمة المهارات ومهارات الخدمة
	"alamani/internal/platform/db"
)

// التدريب ب — المهارات ونقص المهارة (TRAINING.md ١.٥ و٥ — دازاي 11-12: «نقص مهارة/خبرة: يشتغل على خدمة وما عنده مهاراتها ← اقتراح»).
func init() {
	db.Register(db.Migration{Version: 66, App: "training", Name: "skills_gap", SQL: `
-- ٥.١ مهارات الموظف: من قائمة «مهارات الفنيين» — يكدر / ما يكدر (التاريخ بالسجل العام)
CREATE TABLE employee_skills (
	account_id  uuid NOT NULL REFERENCES accounts(id),
	skill_id    uuid NOT NULL REFERENCES settings_items(id),
	can_perform boolean NOT NULL,
	note        text CHECK (note IS NULL OR length(note) <= 500),
	set_by      uuid NOT NULL REFERENCES accounts(id),
	set_at      timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, skill_id)
);
CREATE TRIGGER employee_skills_nodelete BEFORE DELETE ON employee_skills FOR EACH ROW EXECUTE FUNCTION training_guard();

-- ١.٥ نوع ثالث: نقص مهارة (اقتراح يتولّد لحاله)
ALTER TABLE training_needs ADD COLUMN skill_id uuid REFERENCES settings_items(id);
DO $do$ DECLARE c record; BEGIN
	FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'training_needs'::regclass AND contype = 'c' LOOP
		EXECUTE 'ALTER TABLE training_needs DROP CONSTRAINT ' || quote_ident(c.conname);
	END LOOP;
END $do$;
ALTER TABLE training_needs
	ADD CONSTRAINT training_needs_kind CHECK (kind IN ('booking_issue','manual','skill_gap')),
	ADD CONSTRAINT training_needs_topic CHECK (length(btrim(topic)) BETWEEN 2 AND 200),
	ADD CONSTRAINT training_needs_reason CHECK (length(btrim(reason)) BETWEEN 3 AND 1500),
	ADD CONSTRAINT training_needs_status CHECK (status IN ('open','in_training','done','dismissed')),
	ADD CONSTRAINT training_needs_score CHECK (report_score BETWEEN 1 AND 5),
	ADD CONSTRAINT training_needs_mandatory CHECK ((kind = 'booking_issue') = (due_at IS NOT NULL AND rating_id IS NOT NULL)),
	ADD CONSTRAINT training_needs_manual_by CHECK (kind <> 'manual' OR created_by IS NOT NULL),
	ADD CONSTRAINT training_needs_skill CHECK ((kind = 'skill_gap') = (skill_id IS NOT NULL)),
	ADD CONSTRAINT training_needs_dismiss CHECK (status <> 'dismissed' OR (kind <> 'booking_issue' AND length(btrim(dismiss_note)) >= 3 AND dismissed_by <> account_id)),
	ADD CONSTRAINT training_needs_done CHECK (status <> 'done' OR (length(btrim(report_text)) >= 10 AND report_score IS NOT NULL AND started_at IS NOT NULL));
-- ما يتولّد مرتين: مفتوح، أو انلغى بسبب (اللي خلص بتقييم واطي يرجع يتولّد)
CREATE UNIQUE INDEX training_needs_skill_once ON training_needs (account_id, skill_id) WHERE kind = 'skill_gap' AND status IN ('open','in_training','dismissed');
`})
}
