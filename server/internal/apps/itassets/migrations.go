package itassets

import "alamani/internal/platform/db"

// جرد أجهزة تقنية المعلومات (rules/IT-ASSETS.md — مسودة ت٦٤ على القديم ItAsset/ItAssetLog).
func init() {
	db.Register(db.Migration{Version: 64, App: "itassets", Name: "it_assets", SQL: `
CREATE SEQUENCE it_asset_seq;
CREATE TABLE it_assets (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE DEFAULT ('IT-' || lpad(nextval('it_asset_seq')::text, 4, '0')),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	kind           text NOT NULL CHECK (kind IN ('computer','laptop','server','network','printer','camera','phone','other')),
	status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active','repair','spare','retired')),
	brand          text CHECK (brand IS NULL OR length(brand) <= 80),
	model          text CHECK (model IS NULL OR length(model) <= 80),
	serial         text UNIQUE CHECK (serial IS NULL OR length(btrim(serial)) BETWEEN 2 AND 80),
	ip             text CHECK (ip IS NULL OR ip ~ '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'),
	location       text CHECK (location IS NULL OR length(location) <= 120),
	holder_id      uuid REFERENCES accounts(id),
	purchase_date  date,
	warranty_until date,
	notes          text CHECK (notes IS NULL OR length(notes) <= 2000),
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	CHECK (status <> 'retired' OR holder_id IS NULL),
	CHECK (warranty_until IS NULL OR purchase_date IS NULL OR warranty_until >= purchase_date)
);

-- ٢ السجل: يُضاف بس — العطل، التصليح، الصيانة، النقل، تغيير الحالة، ملاحظة
CREATE TABLE it_asset_logs (
	id        bigserial PRIMARY KEY,
	asset_id  uuid NOT NULL REFERENCES it_assets(id),
	kind      text NOT NULL CHECK (kind IN ('note','fault','repair','maintenance','move','status')),
	note      text NOT NULL CHECK (length(btrim(note)) BETWEEN 3 AND 2000),
	cost      bigint CHECK (cost IS NULL OR cost >= 0),
	by_id     uuid NOT NULL REFERENCES accounts(id),
	at        timestamptz NOT NULL DEFAULT now(),
	CHECK (cost IS NULL OR kind IN ('repair','maintenance'))
);
CREATE INDEX it_asset_logs_asset ON it_asset_logs (asset_id, at DESC);

CREATE FUNCTION it_assets_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'itassets: ماكو حذف — الجهاز يتقاعد بسبب'; END IF;
	IF TG_TABLE_NAME = 'it_asset_logs' THEN RAISE EXCEPTION 'itassets: السجل ما يتعدل'; END IF;
	IF OLD.status = 'retired' THEN RAISE EXCEPTION 'itassets: الجهاز المتقاعد ما يتعدل'; END IF;
	IF (NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.created_by, OLD.created_at) THEN RAISE EXCEPTION 'itassets: الرقم ثابت'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER it_assets_guard BEFORE UPDATE OR DELETE ON it_assets FOR EACH ROW EXECUTE FUNCTION it_assets_guard();
CREATE TRIGGER it_asset_logs_guard BEFORE UPDATE OR DELETE ON it_asset_logs FOR EACH ROW EXECUTE FUNCTION it_assets_guard();
`})
}
