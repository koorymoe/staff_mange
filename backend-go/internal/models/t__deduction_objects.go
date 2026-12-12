// (دازاي 12-12) حراس قواعد الخصم:
//   - القاعدة ما تنحذف (تنطفي).
//   - الخصم ما ينحذف، وتفاصيله ما تتعدل، والمسكّر ما يتغيّر، والحالة تمشي بالترتيب بس.

package models

func init() {
	registerObject(Object{Kind: "fn", Key: "deduction_rule_guard()", Def: "CREATE OR REPLACE FUNCTION public.deduction_rule_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tRAISE EXCEPTION 'قاعدة الخصم لا تُحذف — أطفئها';\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "DeductionRule.deduction_rule_guard", Def: "CREATE TRIGGER deduction_rule_guard BEFORE DELETE ON public.\"DeductionRule\" FOR EACH ROW EXECUTE FUNCTION deduction_rule_guard()"})
	registerObject(Object{Kind: "fn", Key: "deduction_guard()", Def: "CREATE OR REPLACE FUNCTION public.deduction_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tIF TG_OP = 'DELETE' THEN\n\t\tRAISE EXCEPTION 'الخصم لا يُحذف — يُلغى بسبب';\n\tEND IF;\n\tIF OLD.status IN ('final', 'rejected', 'cancelled') THEN\n\t\tRAISE EXCEPTION 'الخصم مُغلق ولا يتغيّر';\n\tEND IF;\n\tIF (NEW.\"ruleId\", NEW.\"employeeId\", NEW.month, NEW.amount, NEW.reason, NEW.evidence, NEW.\"evidenceKey\", NEW.approver, NEW.\"createdById\", NEW.\"createdAt\")\n\t\tIS DISTINCT FROM (OLD.\"ruleId\", OLD.\"employeeId\", OLD.month, OLD.amount, OLD.reason, OLD.evidence, OLD.\"evidenceKey\", OLD.approver, OLD.\"createdById\", OLD.\"createdAt\") THEN\n\t\tRAISE EXCEPTION 'تفاصيل الخصم (المبلغ والسبب والدليل) لا تُعدَّل';\n\tEND IF;\n\tIF NEW.status <> OLD.status AND NOT (\n\t\t(OLD.status = 'pending' AND NEW.status IN ('notified', 'rejected', 'cancelled'))\n\t\tOR (OLD.status = 'notified' AND NEW.status IN ('objected', 'final', 'cancelled'))\n\t\tOR (OLD.status = 'objected' AND NEW.status IN ('final', 'cancelled'))) THEN\n\t\tRAISE EXCEPTION 'انتقال غير مسموح لحالة الخصم: % ← %', OLD.status, NEW.status;\n\tEND IF;\n\tRETURN NEW;\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "Deduction.deduction_guard", Def: "CREATE TRIGGER deduction_guard BEFORE DELETE OR UPDATE ON public.\"Deduction\" FOR EACH ROW EXECUTE FUNCTION deduction_guard()"})
}
