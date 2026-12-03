package bookings

import "alamani/internal/platform/db"

func init() {
	// دازاي 12-03: التعارض بالوقت مو بالوردية — الموعد = يوم + ساعة بداية + مدة، والوردية تنحسب منها.
	db.Register(db.Migration{Version: 28, App: "bookings", Name: "time_slots", SQL: `
ALTER TABLE bookings
	ADD COLUMN start_min        smallint CHECK (start_min BETWEEN 0 AND 1439),
	ADD COLUMN duration_minutes integer CHECK (duration_minutes BETWEEN 15 AND 720),
	ADD CONSTRAINT bookings_slot_whole CHECK ((appointment IS NULL) = (start_min IS NULL) AND (start_min IS NULL) = (duration_minutes IS NULL)),
	ADD CONSTRAINT bookings_slot_same_day CHECK (start_min + duration_minutes <= 1440);
CREATE INDEX bookings_day_slot ON bookings (appointment, start_min) WHERE status IN ('confirmed','in_progress');

ALTER TABLE booking_requests
	ADD COLUMN to_start    smallint CHECK (to_start BETWEEN 0 AND 1439),
	ADD COLUMN to_duration integer CHECK (to_duration BETWEEN 15 AND 720),
	ADD CONSTRAINT booking_requests_slot CHECK ((kind = 'postpone') = (to_start IS NOT NULL AND to_duration IS NOT NULL));

-- حد الوردية (الصباحي قبله والمسائي بعده) — للعرض والتقارير بس، من «إعدادات الحجوزات»
ALTER TABLE bookings_config ADD COLUMN shift_split smallint NOT NULL DEFAULT 840 CHECK (shift_split BETWEEN 360 AND 1200);

CREATE OR REPLACE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف — الغيه بسبب'; END IF;
	IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
		RAISE EXCEPTION 'bookings: تسلسل العنوان غلط';
	END IF;
	IF TG_OP = 'INSERT' THEN
		IF NEW.status <> 'new' OR NEW.round <> 1 THEN RAISE EXCEPTION 'bookings: الحجز يبدي «جديد»'; END IF;
		RETURN NEW;
	END IF;
	IF (NEW.code, NEW.customer_id, NEW.source, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.source, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'bookings: الكود والزبون والمصدر ما يتغيرون';
	END IF;
	IF NEW.round <> OLD.round AND NOT (NEW.round = OLD.round + 1 AND OLD.status IN ('done','closed') AND NEW.status = 'in_progress') THEN
		RAISE EXCEPTION 'bookings: الجولة تزيد بإعادة الفتح بس';
	END IF;
	IF NEW.status <> OLD.status THEN
		-- ٧.٣ التقني يسكّره «انحلّت بالتلفون» (المرحّل له بس، وما انطلب له طاقم)
		IF NEW.status = 'closed' AND OLD.status IN ('new','waiting','confirmed') THEN
			IF NEW.resolution IS DISTINCT FROM 'phone' OR OLD.holder <> 'technicians' OR OLD.crew_requested THEN
				RAISE EXCEPTION 'bookings: «انحلّت بالتلفون» للمرحّل للتقنيين وبلا طلب طاقم بس';
			END IF;
			RETURN NEW;
		END IF;
		IF NOT booking_step_ok(OLD.status, NEW.status) THEN
			RAISE EXCEPTION 'bookings: ما يصير من % لـ%', OLD.status, NEW.status;
		END IF;
		-- ٣.١ التثبيت بليدر
		IF NEW.status = 'confirmed' AND NOT EXISTS (SELECT 1 FROM booking_crew WHERE booking_id = NEW.id AND role = 'leader' AND removed_at IS NULL) THEN
			RAISE EXCEPTION 'bookings: التثبيت يحتاج ليدر';
		END IF;
		-- ٤.٤ «بالشغل» بضغطة «بدء»، وإعادة الفتح (٥.٤) بجولة جديدة
		IF NEW.status = 'in_progress' AND OLD.status = 'confirmed'
		   AND NOT EXISTS (SELECT 1 FROM booking_stages WHERE booking_id = NEW.id AND round = NEW.round AND stage = 'started') THEN
			RAISE EXCEPTION 'bookings: «بالشغل» يبدي بضغطة «بدء»';
		END IF;
		IF NEW.status = 'in_progress' AND OLD.status IN ('done','closed') AND NEW.round <> OLD.round + 1 THEN
			RAISE EXCEPTION 'bookings: إعادة الفتح بجولة جديدة';
		END IF;
		-- ٥.١ «منجز» بالتقرير وضغطة «إنجاز» بنفس الجولة
		IF NEW.status = 'done' AND (
			NOT EXISTS (SELECT 1 FROM booking_reports WHERE booking_id = NEW.id AND round = NEW.round) OR
			NOT EXISTS (SELECT 1 FROM booking_stages WHERE booking_id = NEW.id AND round = NEW.round AND stage = 'finished')) THEN
			RAISE EXCEPTION 'bookings: «منجز» يحتاج تقرير العمل وضغطة «إنجاز»';
		END IF;
	ELSIF OLD.status IN ('cancelled','closed') AND (NEW.appointment, NEW.shift, NEW.start_min, NEW.duration_minutes, NEW.holder, NEW.invoice_no, NEW.resolution, NEW.crew_requested) IS DISTINCT FROM (OLD.appointment, OLD.shift, OLD.start_min, OLD.duration_minutes, OLD.holder, OLD.invoice_no, OLD.resolution, OLD.crew_requested) THEN
		RAISE EXCEPTION 'bookings: الحجز الملغي/المسكّر ما يتغير';
	END IF;
	RETURN NEW;
END $$;
`})
}
