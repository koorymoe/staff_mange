package finance

import "alamani/internal/platform/db"

// مراجعة الهجوم (12-06): حمايات بالقاعدة ورا الخدمة.
//   - C1: الدفعة ما تعبر باقي الآجل حتى لو طلبين بنفس اللحظة (الـtrigger يقفل الآجل ويعد بلقطة جديدة).
//   - C27: اللي دقق ما يعتمد تدقيقه (إلا المالك).
//   - C26: مبلغ الآجل يتغير بس بنقل آجل الجولة القديمة للتدقيق الجديد (finance.carry)، وما يقل عن المدفوع.
//   - C44: رقم الفاتورة المعتمد ما يتكرر بلا فرق حروف وفراغات (حتى اللي بالنص).
func init() {
	db.Register(db.Migration{Version: 78, App: "finance", Name: "attack_review_guards", SQL: `
CREATE FUNCTION credit_payments_cap() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE amt bigint; st text; paid bigint;
BEGIN
	SELECT amount, status INTO amt, st FROM credits WHERE id = NEW.credit_id FOR UPDATE;
	IF st IS DISTINCT FROM 'open' THEN RAISE EXCEPTION 'finance: الآجل مو مفتوح'; END IF;
	SELECT COALESCE(sum(amount), 0) INTO paid FROM credit_payments WHERE credit_id = NEW.credit_id AND status = 'active';
	IF paid + NEW.amount > amt THEN RAISE EXCEPTION 'finance: الدفعة تعبر باقي الآجل (الباقي %)', amt - paid; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER credit_payments_cap BEFORE INSERT ON credit_payments FOR EACH ROW EXECUTE FUNCTION credit_payments_cap();

CREATE OR REPLACE FUNCTION finance_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE carry boolean := current_setting('finance.carry', true) IS NOT DISTINCT FROM 'on';
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'finance: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'booking_audit_versions' THEN RAISE EXCEPTION 'finance: النسخ تنضاف بس'; END IF;
	IF TG_TABLE_NAME = 'booking_audits' THEN
		IF OLD.status = 'approved' AND NEW.status = 'approved' THEN RAISE EXCEPTION 'finance: المعتمد ما يتعدل — اسحب الاعتماد بسبب'; END IF;
		IF NEW.version <> OLD.version + 1 THEN RAISE EXCEPTION 'finance: كل تغيير نسخة جديدة'; END IF;
		IF NEW.status = 'approved' AND NEW.approved_by = NEW.audited_by
			AND NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.approved_by AND is_owner) THEN
			RAISE EXCEPTION 'finance: انت دققت هالحجز — الاعتماد من شخص ثاني';
		END IF;
	ELSIF TG_TABLE_NAME = 'credits' THEN
		IF OLD.status = 'void' THEN RAISE EXCEPTION 'finance: الآجل الملغي ما ينعاد'; END IF;
		IF OLD.status = 'paid' AND NEW.status <> 'open' AND NOT (carry AND NEW.status = 'paid') THEN RAISE EXCEPTION 'finance: الآجل المسدد يرجع مفتوح بس (إلغاء دفعة)'; END IF;
		IF NEW.booking_id <> OLD.booking_id OR (NEW.amount <> OLD.amount AND NOT carry) THEN RAISE EXCEPTION 'finance: مبلغ الآجل ثابت'; END IF;
		IF NEW.amount <> OLD.amount AND NEW.amount < (SELECT COALESCE(sum(amount), 0) FROM credit_payments WHERE credit_id = OLD.id AND status = 'active') THEN
			RAISE EXCEPTION 'finance: مبلغ الآجل أقل من المدفوع';
		END IF;
	ELSIF TG_TABLE_NAME = 'credit_payments' THEN
		IF OLD.status = 'cancelled' THEN RAISE EXCEPTION 'finance: الدفعة الملغية ما تتغير'; END IF;
		IF NEW.amount <> OLD.amount OR NEW.paid_on <> OLD.paid_on OR NEW.credit_id <> OLD.credit_id THEN RAISE EXCEPTION 'finance: الدفعة ما تتعدل — ألغها بسبب'; END IF;
	END IF;
	RETURN NEW;
END $$;

DROP INDEX booking_audits_invoice_once;
CREATE UNIQUE INDEX booking_audits_invoice_once ON booking_audits (lower(regexp_replace(invoice_no, '\s', '', 'g'))) WHERE invoice_no IS NOT NULL AND status = 'approved';
`})
}
