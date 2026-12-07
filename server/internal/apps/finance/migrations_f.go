package finance

import "alamani/internal/platform/db"

// مراجعة الهجوم C44 (جولة ٣): invoice_key كان يشيل قائمة رموز محددة بس — U+061C وU+2060 وU+3164 و( ) * ~ ' ·
// كانت تعبر، فنفس الرقم ينكتب على حجزين. هسه هو نفس InvoiceKey بـGo (invoice_key.go) من نفس الجداول:
// NFKC ← كل رقم عشري = 0-9 وكل حرف = صغير ← يبقى بس الحروف والأرقام (كل رمز ثاني فاصل أو مخفي).
//   - رقم الفاتورة كله ASCII (الأغلب): طريق سريع بنفس النتيجة (lower بـ"C" يصغّر ASCII بس — ما يعتمد على لغة القاعدة).
//   - المفاتيح المخزونة بالفهارس تنحسب من جديد (REINDEX).
//   - رقم مفتاحه فارغ (رموز مخفية بس) ينرفض بالاعتماد وبالورق — كان ينقبل ويطلّع الحجز من «منجز بلا فاتورة».
func init() {
	db.Register(db.Migration{Version: 89, App: "finance", Name: "invoice_key_letters_digits", SQL: `
CREATE OR REPLACE FUNCTION invoice_key(x text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE
RETURN CASE WHEN x !~ '[^\x01-\x7f]' THEN regexp_replace(lower(x COLLATE "C"), '[^0-9a-z]', '', 'g')
	ELSE regexp_replace(translate(normalize(x, NFKC), '` + invoiceMapFrom + `', '` + invoiceMapTo + `'), '[^` + invoiceKeepClass + `]', '', 'g') END;

REINDEX INDEX bookings_invoice_key;
REINDEX INDEX booking_audits_invoice_key;

CREATE OR REPLACE FUNCTION invoice_once() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bid uuid; other text;
BEGIN
	IF NEW.invoice_no IS NULL THEN RETURN NEW; END IF;
	IF TG_TABLE_NAME = 'booking_audits' THEN
		IF NEW.status <> 'approved' OR (TG_OP = 'UPDATE' AND OLD.status = 'approved' AND OLD.invoice_no IS NOT DISTINCT FROM NEW.invoice_no) THEN RETURN NEW; END IF;
		bid := NEW.booking_id;
	ELSE
		IF TG_OP = 'UPDATE' AND OLD.invoice_no IS NOT DISTINCT FROM NEW.invoice_no THEN RETURN NEW; END IF;
		bid := NEW.id;
	END IF;
	-- رقم بلا ولا حرف أو رقم (رموز مخفية أو فواصل بس) مو رقم فاتورة
	IF invoice_key(NEW.invoice_no) = '' THEN
		IF TG_TABLE_NAME = 'bookings' THEN RAISE EXCEPTION 'bookings: رقم الفاتورة لازم بيه حرف أو رقم'; END IF;
		RAISE EXCEPTION 'finance: رقم الفاتورة لازم بيه حرف أو رقم';
	END IF;
	PERFORM pg_advisory_xact_lock(hashtext('invoice:' || invoice_key(NEW.invoice_no)));
	other := invoice_taken(bid, NEW.invoice_no);
	IF other IS NOT NULL THEN
		IF TG_TABLE_NAME = 'bookings' THEN RAISE EXCEPTION 'bookings: رقم الفاتورة مستعمل على الحجز %', other; END IF;
		RAISE EXCEPTION 'finance: رقم الفاتورة مستعمل على الحجز %', other;
	END IF;
	RETURN NEW;
END $$;
`})
}
