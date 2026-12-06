package payroll

import "alamani/internal/platform/db"

// مراجعة الهجوم (apps-misc):
// C51 — إلغاء الإضافة چان يعبر وقت الاعتماد (الحارس يقرا «مقفول» بلا قفل) فيبقى بكشف مقفول وهو ملغي:
// الحارس هسه يمسك الكشف FOR SHARE قبل الفحص، فيستنى الاعتماد ويرفض بعده.
// C52 — مبلغ الإضافة والمصروف الثابت بلا سقف چان يفيض int64 (صافي بالسالب و500): سقف بالقاعدة مثل الخدمة.
func init() {
	db.Register(db.Migration{Version: 80, App: "payroll", Name: "attack_review_lock_caps", SQL: `
CREATE OR REPLACE FUNCTION payroll_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE m date; r uuid;
BEGIN
	IF TG_TABLE_NAME = 'payroll_salaries' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الراتب ما ينحذف — حط راتب جديد من شهر'; END IF;
		IF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN RAISE EXCEPTION 'payroll: الراتب ما يتعدل — حط راتب جديد من شهر'; END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_advances' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: السلفة ما تنحذف'; END IF;
		IF (NEW.account_id, NEW.amount, NEW.note, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.amount, OLD.note, OLD.created_at) THEN
			RAISE EXCEPTION 'payroll: السلفة ما تتعدل';
		END IF;
		IF OLD.status IN ('rejected','withdrawn','settled') THEN RAISE EXCEPTION 'payroll: السلفة مسكّرة'; END IF;
		IF OLD.status = 'active' AND (NEW.status <> 'settled' OR (NEW.installments, NEW.installment, NEW.start_month) IS DISTINCT FROM (OLD.installments, OLD.installment, OLD.start_month)) THEN
			RAISE EXCEPTION 'payroll: السلفة الفعّالة بس تتسدد';
		END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_runs' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الكشف ما ينحذف'; END IF;
		IF OLD.status = 'locked' THEN RAISE EXCEPTION 'payroll: الكشف مقفول — التصحيح بكشف الشهر الجاي'; END IF;
		IF NEW.month <> OLD.month THEN RAISE EXCEPTION 'payroll: شهر الكشف ما يتغير'; END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_slips' THEN
		r := CASE WHEN TG_OP = 'INSERT' THEN NEW.run_id ELSE OLD.run_id END;
		IF EXISTS (SELECT 1 FROM payroll_runs WHERE id = r AND status = 'locked') THEN
			RAISE EXCEPTION 'payroll: الكشف مقفول — التصحيح بكشف الشهر الجاي';
		END IF;
		IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
		RETURN NEW;
	END IF;
	-- payroll_adjustments
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الإضافة ما تنحذف — تتلغى بسبب'; END IF;
	m := NEW.month;
	-- يستنى أي اعتماد شغال لهالشهر (Lock ماسك الكشف FOR UPDATE) وبعده يشوف «مقفول» — الإضافة والإلغاء
	PERFORM 1 FROM payroll_runs WHERE month = m FOR SHARE;
	IF EXISTS (SELECT 1 FROM payroll_runs WHERE month = m AND status = 'locked') THEN
		RAISE EXCEPTION 'payroll: كشف هالشهر مقفول — التصحيح بكشف الشهر الجاي';
	END IF;
	IF NEW.ref_month IS NOT NULL AND NOT EXISTS (SELECT 1 FROM payroll_runs WHERE month = NEW.ref_month AND status = 'locked') THEN
		RAISE EXCEPTION 'payroll: التصحيح لشهر كشفه مقفول بس';
	END IF;
	IF TG_OP = 'UPDATE' AND (OLD.voided_at IS NOT NULL OR to_jsonb(NEW) - 'voided_at' - 'voided_by' - 'void_reason' IS DISTINCT FROM to_jsonb(OLD) - 'voided_at' - 'voided_by' - 'void_reason') THEN
		RAISE EXCEPTION 'payroll: الإضافة ما تتعدل — تتلغى بسبب';
	END IF;
	RETURN NEW;
END $$;
ALTER TABLE payroll_adjustments ADD CONSTRAINT payroll_adjustments_amount_cap CHECK (abs(amount) <= 1000000000) NOT VALID;
ALTER TABLE payroll_fixed_costs ADD CONSTRAINT payroll_fixed_costs_amount_cap CHECK (amount <= 999999999999) NOT VALID;
`})
}
