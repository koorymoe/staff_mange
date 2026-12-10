// (المرحلة ٢ — 12-10) سجل التدقيق الموحّد (AuditLog) يُضاف إليه بس: لا تعديل ولا حذف ولا تفريغ.

package models

func init() {
	registerObject(Object{Kind: "fn", Key: "audit_log_immutable()", Def: "CREATE OR REPLACE FUNCTION public.audit_log_immutable()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tRAISE EXCEPTION 'سجل التدقيق يُضاف إليه فقط — لا يُعدَّل ولا يُحذف';\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "AuditLog.audit_log_no_change", Def: "CREATE TRIGGER audit_log_no_change BEFORE DELETE OR UPDATE ON public.\"AuditLog\" FOR EACH ROW EXECUTE FUNCTION audit_log_immutable()"})
	registerObject(Object{Kind: "trg", Key: "AuditLog.audit_log_no_truncate", Def: "CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON public.\"AuditLog\" FOR EACH STATEMENT EXECUTE FUNCTION audit_log_immutable()"})
}
