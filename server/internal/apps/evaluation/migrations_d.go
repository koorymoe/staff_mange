package evaluation

import "alamani/internal/platform/db"

func init() {
	// مراجعة 12-04: سقف الشغل الإضافي (+5) ينكسر بطلبين بنفس اللحظة — قفل لكل موظف وشهر.
	db.Register(db.Migration{Version: 46, App: "evaluation", Name: "extra_work_lock", SQL: `
CREATE OR REPLACE FUNCTION eval_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE total integer;
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'evaluation: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'eval_extra_work' THEN
		-- قفل لكل موظف وشهر: طلبين سوة (+3 و+3) ما يعبرون +5 سوة
		PERFORM pg_advisory_xact_lock(hashtext('eval_extra:' || NEW.account_id::text || ':' || NEW.month::text));
		SELECT COALESCE(sum(points), 0) INTO total FROM eval_extra_work WHERE account_id = NEW.account_id AND month = NEW.month;
		IF TG_OP = 'UPDATE' THEN RAISE EXCEPTION 'evaluation: الشغل الإضافي ما يتعدل'; END IF;
		IF total + NEW.points > 5 THEN RAISE EXCEPTION 'evaluation: الشغل الإضافي لحد +5 بالشهر'; END IF;
		RETURN NEW;
	END IF;
	IF TG_OP = 'INSERT' THEN RETURN NEW; END IF;
	IF TG_TABLE_NAME IN ('eval_reports','eval_standard_times') THEN RAISE EXCEPTION 'evaluation: ما يتعدل — ينضاف بس'; END IF;
	IF TG_TABLE_NAME = 'eval_ratings' THEN
		IF OLD.status <> 'pending' OR to_jsonb(NEW) - 'status' - 'decided_by' - 'decided_at' - 'decision_note' IS DISTINCT FROM to_jsonb(OLD) - 'status' - 'decided_by' - 'decided_at' - 'decision_note' THEN
			RAISE EXCEPTION 'evaluation: التقييم ما يتعدل — السلبي يتأكد مرة وحدة';
		END IF;
	ELSIF TG_TABLE_NAME IN ('eval_problems','eval_late_excuses') THEN
		IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'evaluation: انحسم وما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'eval_tasks' THEN
		IF OLD.status IN ('done','cancelled') THEN RAISE EXCEPTION 'evaluation: المهمة مسكّرة'; END IF;
		IF (NEW.assignee_id, NEW.assigned_by, NEW.title, NEW.due_on, NEW.created_at) IS DISTINCT FROM (OLD.assignee_id, OLD.assigned_by, OLD.title, OLD.due_on, OLD.created_at) THEN
			RAISE EXCEPTION 'evaluation: المهمة ما تتعدل — ألغها وكلّف من جديد';
		END IF;
	END IF;
	RETURN NEW;
END $$;
`})
}
