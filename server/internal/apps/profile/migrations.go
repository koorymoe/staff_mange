package profile

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 6, App: "profile", Name: "profiles", SQL: `
CREATE TABLE profiles (
	account_id       uuid PRIMARY KEY REFERENCES accounts(id),
	full_name        text NOT NULL CHECK (length(btrim(full_name)) BETWEEN 2 AND 120),
	gender           text CHECK (gender IN ('male','female')),
	birth_date       date CHECK (birth_date >= DATE '1930-01-01'),
	emergency_name   text CHECK (emergency_name IS NULL OR length(btrim(emergency_name)) BETWEEN 2 AND 80),
	emergency_phone  text CHECK (emergency_phone ~ '^07[0-9]{9}$'),
	governorate_code text REFERENCES geo_divisions(code),
	district_code    text REFERENCES geo_divisions(code),
	subdistrict_code text REFERENCES geo_divisions(code),
	locality_id      uuid REFERENCES geo_localities(id),
	address_text     text CHECK (address_text IS NULL OR length(address_text) <= 300),
	bio              text CHECK (bio IS NULL OR length(bio) <= 500),
	theme            text NOT NULL DEFAULT 'system' CHECK (theme IN ('light','dark','system')),
	updated_at       timestamptz NOT NULL DEFAULT now(),
	updated_by       uuid REFERENCES accounts(id),
	-- اسم الطوارئ ورقمه سوة
	CHECK ((emergency_name IS NULL) = (emergency_phone IS NULL))
);

-- العنوان متسلسل صح، والبروفايل للموظف والزبون بس، وما ينحذف
CREATE FUNCTION profiles_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'profile: ماكو حذف'; END IF;
	IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
		RAISE EXCEPTION 'profile: تسلسل العنوان غلط';
	END IF;
	IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind IN ('staff','customer')) THEN
		RAISE EXCEPTION 'profile: البروفايل للموظف والزبون بس';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER profiles_guard BEFORE INSERT OR UPDATE OR DELETE ON profiles FOR EACH ROW EXECUTE FUNCTION profiles_guard();
`})
}
