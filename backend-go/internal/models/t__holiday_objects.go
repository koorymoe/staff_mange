// (المرحلة ٦ب — 12-11) العطلة الرسمية ما تنحذف ولا تتعدّل: الإيقاف بس (تاريخ وسبب)، مثل v2.

package models

func init() {
	registerObject(Object{Kind: "fn", Key: "public_holiday_guard()", Def: "CREATE OR REPLACE FUNCTION public.public_holiday_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tIF TG_OP = 'DELETE' THEN\n\t\tRAISE EXCEPTION 'العطلة الرسمية لا تُحذف — تُوقف بسبب وتبقى في السجل';\n\tEND IF;\n\tIF OLD.\"stoppedAt\" IS NOT NULL THEN\n\t\tRAISE EXCEPTION 'العطلة الموقوفة لا تُعدَّل';\n\tEND IF;\n\tIF NEW.day IS DISTINCT FROM OLD.day OR NEW.name IS DISTINCT FROM OLD.name\n\t\tOR NEW.\"createdAt\" IS DISTINCT FROM OLD.\"createdAt\" OR NEW.\"createdById\" IS DISTINCT FROM OLD.\"createdById\" THEN\n\t\tRAISE EXCEPTION 'العطلة الرسمية لا تُعدَّل — تُوقف وتُضاف من جديد';\n\tEND IF;\n\tIF NEW.\"stoppedAt\" IS NOT NULL AND length(btrim(COALESCE(NEW.\"stopReason\", ''))) < 3 THEN\n\t\tRAISE EXCEPTION 'إيقاف العطلة يحتاج سبباً';\n\tEND IF;\n\tRETURN NEW;\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "PublicHoliday.public_holiday_guard_trg", Def: "CREATE TRIGGER public_holiday_guard_trg BEFORE DELETE OR UPDATE ON public.\"PublicHoliday\" FOR EACH ROW EXECUTE FUNCTION public_holiday_guard()"})
	registerObject(Object{Kind: "trg", Key: "PublicHoliday.audit_trail_row", Def: "CREATE TRIGGER audit_trail_row AFTER INSERT OR DELETE OR UPDATE ON public.\"PublicHoliday\" FOR EACH ROW EXECUTE FUNCTION audit_trail_capture()"})
}
