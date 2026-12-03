package evaluation

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 43, App: "evaluation", Name: "inputs", SQL: `
-- ═══ قواعد التقييم ٥ — البيانات الجديدة (المرحلة أ). ماكو حذف، والمحسوم ما يتغير ═══

-- ٥.٥ التقرير اليومي (للدعم وبقية الأقسام): يكتب شنو سوّى. ينضاف بس
CREATE TABLE eval_reports (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id uuid NOT NULL REFERENCES accounts(id),
	day        date NOT NULL,
	body       text NOT NULL CHECK (length(btrim(body)) BETWEEN 10 AND 4000),
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (account_id, day)
);

-- ٥.١ / ٥.٢ النجوم: بعد الحجز (الليدر لفنيينه، المنسّق لليدر) ودورية (المسؤول، المراقب، المالك) وعلى التقرير اليومي.
-- ٠.٥ السلبي (1–2) ما ينحسب إلا بعد التأكيد: counted = ينحسب · pending = ينتظر · confirmed = تأكد · dismissed = مبرَّر (ما ينحسب)
CREATE TABLE eval_ratings (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	subject_id    uuid NOT NULL REFERENCES accounts(id),
	rater_id      uuid NOT NULL REFERENCES accounts(id),
	source        text NOT NULL CHECK (source IN ('crew','leader','manager','monitor','owner','report')),
	booking_id    uuid REFERENCES bookings(id),
	report_id     uuid REFERENCES eval_reports(id),
	stars         smallint NOT NULL CHECK (stars BETWEEN 1 AND 5),
	reason        text CHECK (reason IS NULL OR length(reason) <= 1000),
	status        text NOT NULL CHECK (status IN ('counted','pending','confirmed','dismissed')),
	decided_by    uuid REFERENCES accounts(id),
	decided_at    timestamptz,
	decision_note text,
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (rater_id <> subject_id),
	CHECK (stars > 2 OR length(btrim(reason)) >= 3),                         -- السلبي بسبب
	CHECK ((stars <= 2) = (status <> 'counted')),                            -- السلبي يمر بالتأكيد
	CHECK ((status IN ('confirmed','dismissed')) = (decided_at IS NOT NULL AND decided_by IS NOT NULL)),
	CHECK (decided_by IS NULL OR (decided_by <> subject_id AND decided_by <> rater_id)),
	CHECK (status <> 'dismissed' OR length(btrim(decision_note)) >= 3),
	CHECK ((source IN ('crew','leader')) = (booking_id IS NOT NULL)),
	CHECK ((source = 'report') = (report_id IS NOT NULL))
);
CREATE UNIQUE INDEX eval_rating_booking_once ON eval_ratings (booking_id, rater_id, subject_id) WHERE booking_id IS NOT NULL;
CREATE UNIQUE INDEX eval_rating_report_once ON eval_ratings (report_id) WHERE report_id IS NOT NULL;
CREATE INDEX eval_ratings_subject ON eval_ratings (subject_id, created_at);

-- ٥.٣ المهام الإضافية: المسؤول يكلّف بموعد ← الموظف «خلصت» ← المسؤول يأكد
CREATE TABLE eval_tasks (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	assignee_id   uuid NOT NULL REFERENCES accounts(id),
	assigned_by   uuid NOT NULL REFERENCES accounts(id),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	details       text CHECK (details IS NULL OR length(details) <= 2000),
	due_on        date NOT NULL,
	status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open','claimed','done','cancelled')),
	claimed_at    timestamptz,
	claim_note    text,
	done_by       uuid REFERENCES accounts(id),
	done_at       timestamptz,
	cancel_reason text,
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (assigned_by <> assignee_id),
	CHECK ((status IN ('claimed','done')) = (claimed_at IS NOT NULL) OR status = 'cancelled'),
	CHECK ((status = 'done') = (done_at IS NOT NULL AND done_by IS NOT NULL)),
	CHECK (done_by IS NULL OR done_by <> assignee_id),
	CHECK (status <> 'cancelled' OR length(btrim(cancel_reason)) >= 3)
);
CREATE INDEX eval_tasks_assignee ON eval_tasks (assignee_id, due_on);

-- ٥.٤ مشاكل الزملاء: تنحسب بس على اللي ثبت غلطه (٠.١٢)
CREATE TABLE eval_problems (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	party_a     uuid NOT NULL REFERENCES accounts(id),
	party_b     uuid NOT NULL REFERENCES accounts(id),
	reported_by uuid NOT NULL REFERENCES accounts(id),
	description text NOT NULL CHECK (length(btrim(description)) BETWEEN 10 AND 2000),
	status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','decided')),
	at_fault    uuid REFERENCES accounts(id),
	decided_by  uuid REFERENCES accounts(id),
	decided_at  timestamptz,
	note        text,
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (party_a <> party_b),
	CHECK (at_fault IS NULL OR at_fault IN (party_a, party_b)),
	CHECK ((status = 'decided') = (decided_at IS NOT NULL AND decided_by IS NOT NULL AND length(btrim(note)) >= 3)),
	CHECK (status = 'decided' OR at_fault IS NULL),
	CHECK (decided_by IS NULL OR decided_by NOT IN (party_a, party_b))
);

-- عذر التأخير (الدوام ٣.٤): المسؤول المباشر يقبل (ما ينحسب) أو يرفض
CREATE TABLE eval_late_excuses (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id uuid NOT NULL REFERENCES accounts(id),
	day        date NOT NULL,
	reason     text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
	decided_by uuid REFERENCES accounts(id),
	decided_at timestamptz,
	note       text,
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (account_id, day),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (decided_by IS NULL OR decided_by <> account_id),
	CHECK (status <> 'rejected' OR length(btrim(note)) >= 3)
);

-- ٥.٧ الشغل الإضافي +1 لحد +5 بالشهر — ما ينقّص أبداً
CREATE TABLE eval_extra_work (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id uuid NOT NULL REFERENCES accounts(id),
	month      date NOT NULL CHECK (extract(day FROM month) = 1),
	points     smallint NOT NULL CHECK (points BETWEEN 1 AND 5),
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	granted_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (granted_by <> account_id)
);

-- ٥.٦ الوقت القياسي: تعديل المالك يغلب المتعلَّم. minutes NULL = «رجّعه للمتعلَّم». ينضاف بس (السجل يبقى)
CREATE TABLE eval_standard_times (
	id         bigserial PRIMARY KEY,
	service_id uuid NOT NULL REFERENCES services(id),
	minutes    integer CHECK (minutes IS NULL OR minutes BETWEEN 1 AND 1440),
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	set_by     uuid NOT NULL REFERENCES accounts(id),
	set_at     timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION eval_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE total integer;
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'evaluation: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'eval_extra_work' THEN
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
CREATE TRIGGER eval_reports_guard BEFORE UPDATE OR DELETE ON eval_reports FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_ratings_guard BEFORE UPDATE OR DELETE ON eval_ratings FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_tasks_guard BEFORE UPDATE OR DELETE ON eval_tasks FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_problems_guard BEFORE UPDATE OR DELETE ON eval_problems FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_late_excuses_guard BEFORE UPDATE OR DELETE ON eval_late_excuses FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_extra_work_guard BEFORE INSERT OR UPDATE OR DELETE ON eval_extra_work FOR EACH ROW EXECUTE FUNCTION eval_guard();
CREATE TRIGGER eval_standard_times_guard BEFORE UPDATE OR DELETE ON eval_standard_times FOR EACH ROW EXECUTE FUNCTION eval_guard();
`})
}
