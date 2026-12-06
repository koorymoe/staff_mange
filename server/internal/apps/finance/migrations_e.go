package finance

import "alamani/internal/platform/db"

// مراجعة الهجوم C44 (الجولة الثانية): رقم الفاتورة واحد بكل مكان.
//   - invoice_key: المفتاح الوحيد للمقارنة — NFKC (الحروف العريضة ＩＮＶ = INV)، الأرقام العربية والفارسية = 0-9،
//     وبلا فراغات وفواصل (- _ . / \ # , ، : ; | + ـ والشرطات الطويلة) ولا حروف الاتجاه والصفرية العرض، وبلا فرق حروف.
//   - invoice_taken: رقم الحجز الثاني اللي ماسك نفس الرقم (ورقه أو اعتماده) — الخدمة تفحص بيه قبل، والـtrigger بعد.
//   - invoice_once: الاعتماد (booking_audits) وورق الحجز (bookings) ما يقبلون رقم مستعمل على حجز ثاني،
//     ويا قفل على المفتاح فطلبين بنفس اللحظة ما يعبرون سوا. الموجود قبل ما ينفحص إلا إذا رقمه تغيّر.
func init() {
	db.Register(db.Migration{Version: 81, App: "finance", Name: "invoice_key_everywhere", SQL: `
CREATE FUNCTION invoice_key(x text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE
RETURN lower(regexp_replace(translate(normalize(x, NFKC), '٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹', '01234567890123456789'),
	'[\s_./\\#,،:;|+\-\u0640\u00ad\u2010-\u2015\u2212\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]', '', 'g'));

CREATE INDEX bookings_invoice_key ON bookings (invoice_key(invoice_no)) WHERE invoice_no IS NOT NULL;
CREATE INDEX booking_audits_invoice_key ON booking_audits (invoice_key(invoice_no)) WHERE invoice_no IS NOT NULL AND status = 'approved';

-- VOLATILE عمداً: بعد القفل يشوف اللي انحفظ هسه
CREATE FUNCTION invoice_taken(bid uuid, inv text) RETURNS text LANGUAGE sql VOLATILE AS $$
	SELECT x.code FROM (
		SELECT b.code FROM bookings b WHERE b.id <> bid AND b.invoice_no IS NOT NULL AND invoice_key(b.invoice_no) = invoice_key(inv)
		UNION ALL
		SELECT b.code FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id
		WHERE ba.booking_id <> bid AND ba.status = 'approved' AND ba.invoice_no IS NOT NULL AND invoice_key(ba.invoice_no) = invoice_key(inv)
	) x ORDER BY x.code LIMIT 1
$$;

CREATE FUNCTION invoice_once() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bid uuid; other text;
BEGIN
	IF NEW.invoice_no IS NULL OR invoice_key(NEW.invoice_no) = '' THEN RETURN NEW; END IF;
	IF TG_TABLE_NAME = 'booking_audits' THEN
		IF NEW.status <> 'approved' OR (TG_OP = 'UPDATE' AND OLD.status = 'approved' AND OLD.invoice_no IS NOT DISTINCT FROM NEW.invoice_no) THEN RETURN NEW; END IF;
		bid := NEW.booking_id;
	ELSE
		IF TG_OP = 'UPDATE' AND OLD.invoice_no IS NOT DISTINCT FROM NEW.invoice_no THEN RETURN NEW; END IF;
		bid := NEW.id;
	END IF;
	PERFORM pg_advisory_xact_lock(hashtext('invoice:' || invoice_key(NEW.invoice_no)));
	other := invoice_taken(bid, NEW.invoice_no);
	IF other IS NOT NULL THEN
		IF TG_TABLE_NAME = 'bookings' THEN RAISE EXCEPTION 'bookings: رقم الفاتورة مستعمل على الحجز %', other; END IF;
		RAISE EXCEPTION 'finance: رقم الفاتورة مستعمل على الحجز %', other;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER booking_audits_invoice_once BEFORE INSERT OR UPDATE OF status, invoice_no ON booking_audits FOR EACH ROW EXECUTE FUNCTION invoice_once();
CREATE TRIGGER bookings_invoice_once BEFORE INSERT OR UPDATE OF invoice_no ON bookings FOR EACH ROW EXECUTE FUNCTION invoice_once();
`})
}
