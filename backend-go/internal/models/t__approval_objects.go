// (المرحلة ٧ب — 12-12) حراس محرّك الموافقات (مثل workflow بـv2):
//   - الطلب ما ينحذف، والمسكّر ما يتغيّر، وتفاصيله (المسار، السجل، العنوان، المبلغ، صاحبه) ما تتعدل.
//   - الخطوات تنضاف بس.

package models

func init() {
	registerObject(Object{Kind: "fn", Key: "approval_request_guard()", Def: "CREATE OR REPLACE FUNCTION public.approval_request_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tIF TG_OP = 'DELETE' THEN\n\t\tRAISE EXCEPTION 'طلب الموافقة لا يُحذف — اسحبه أو ارفضه';\n\tEND IF;\n\tIF OLD.status <> 'pending' THEN\n\t\tRAISE EXCEPTION 'طلب الموافقة مُغلق ولا يتغيّر';\n\tEND IF;\n\tIF (NEW.flow, NEW.\"subjectType\", NEW.\"subjectId\", NEW.title, NEW.link, NEW.amount, NEW.\"requestedById\", NEW.\"createdAt\")\n\t\tIS DISTINCT FROM (OLD.flow, OLD.\"subjectType\", OLD.\"subjectId\", OLD.title, OLD.link, OLD.amount, OLD.\"requestedById\", OLD.\"createdAt\") THEN\n\t\tRAISE EXCEPTION 'تفاصيل طلب الموافقة لا تُعدَّل — اسحبه وافتح غيره';\n\tEND IF;\n\tRETURN NEW;\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "ApprovalRequest.approval_request_guard", Def: "CREATE TRIGGER approval_request_guard BEFORE DELETE OR UPDATE ON public.\"ApprovalRequest\" FOR EACH ROW EXECUTE FUNCTION approval_request_guard()"})
	registerObject(Object{Kind: "fn", Key: "approval_step_append_only()", Def: "CREATE OR REPLACE FUNCTION public.approval_step_append_only()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tRAISE EXCEPTION 'خطوات طلب الموافقة تُضاف فقط';\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "ApprovalStep.approval_step_append_only", Def: "CREATE TRIGGER approval_step_append_only BEFORE DELETE OR UPDATE ON public.\"ApprovalStep\" FOR EACH ROW EXECUTE FUNCTION approval_step_append_only()"})
}
