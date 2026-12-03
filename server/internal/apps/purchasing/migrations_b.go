package purchasing

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 35, App: "purchasing", Name: "purchasing_monitoring", SQL: `
-- ═══ ٣.٤ السعر الستاندرد اليدوي (يغلب المحسوب). سجل ينضاف بس — آخر سطر هو الحالي، والفاضي = رجّع للمحسوب ═══
CREATE TABLE purchase_standards (
	id         bigserial PRIMARY KEY,
	product_id uuid NOT NULL REFERENCES stock_products(id),
	price      bigint CHECK (price IS NULL OR price >= 0),
	note       text CHECK (note IS NULL OR length(note) <= 300),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX purchase_standards_cur ON purchase_standards (product_id, id DESC);

-- ═══ ٣.٤ / ٣.١٥ تنبيهات الرقابة — بلا عقوبة: الفرق بالدينار، والمشتري يكتب تبرير ═══
CREATE TABLE purchase_alerts (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	kind          text NOT NULL CHECK (kind IN ('over_standard','cheaper_quote','supplier_raise','bias')),
	request_id    uuid REFERENCES material_requests(id),
	line_id       uuid REFERENCES material_lines(id),
	buyer_id      uuid NOT NULL REFERENCES accounts(id),
	supplier_id   uuid NOT NULL REFERENCES suppliers(id),
	product_id    uuid REFERENCES stock_products(id),
	expected      bigint,                        -- الستاندرد / السعر السابق / أرخص عرض
	actual        bigint,                        -- اللي انشرى بيه / المختار
	diff          bigint NOT NULL DEFAULT 0 CHECK (diff >= 0), -- الفرق بالدينار (على الكمية)
	pct           numeric(7,2) NOT NULL,         -- النسبة (للميل: حصة المورد من مشترياته)
	month         text NOT NULL CHECK (month ~ '^[0-9]{4}-[0-9]{2}$'),
	justification text CHECK (justification IS NULL OR length(btrim(justification)) BETWEEN 5 AND 1000),
	justified_at  timestamptz,
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK ((justification IS NULL) = (justified_at IS NULL)),
	CHECK (kind = 'bias' OR request_id IS NOT NULL),
	CHECK (kind NOT IN ('over_standard','supplier_raise') OR line_id IS NOT NULL)
);
CREATE UNIQUE INDEX purchase_alerts_line_once ON purchase_alerts (kind, line_id) WHERE line_id IS NOT NULL;
CREATE UNIQUE INDEX purchase_alerts_quote_once ON purchase_alerts (request_id) WHERE kind = 'cheaper_quote';
CREATE UNIQUE INDEX purchase_alerts_bias_once ON purchase_alerts (buyer_id, supplier_id, month) WHERE kind = 'bias';
CREATE INDEX purchase_alerts_month ON purchase_alerts (month, created_at DESC);

CREATE FUNCTION purchase_alerts_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'purchasing: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'purchase_standards' THEN RAISE EXCEPTION 'purchasing: السجل ينضاف بس'; END IF;
	-- التنبيه ما يتغير — بس التبرير ينكتب مرة وحدة
	IF OLD.justification IS NOT NULL THEN RAISE EXCEPTION 'purchasing: التبرير انكتب'; END IF;
	IF (NEW.kind, NEW.request_id, NEW.line_id, NEW.buyer_id, NEW.supplier_id, NEW.expected, NEW.actual, NEW.diff, NEW.pct, NEW.month)
		IS DISTINCT FROM (OLD.kind, OLD.request_id, OLD.line_id, OLD.buyer_id, OLD.supplier_id, OLD.expected, OLD.actual, OLD.diff, OLD.pct, OLD.month) THEN
		RAISE EXCEPTION 'purchasing: التنبيه ما يتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER purchase_alerts_guard BEFORE UPDATE OR DELETE ON purchase_alerts FOR EACH ROW EXECUTE FUNCTION purchase_alerts_guard();
CREATE TRIGGER purchase_standards_guard BEFORE UPDATE OR DELETE ON purchase_standards FOR EACH ROW EXECUTE FUNCTION purchase_alerts_guard();
`})
}
