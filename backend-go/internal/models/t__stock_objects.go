// (المرحلة ٧ — 12-11) حراس المخزن بالرصيد (INVENTORY ٢.١–٢.٣ بـv2):
//   - الحركة تنضاف بس، والرصيد ما ينزل تحت الصفر بأي موقع (قفل المنتج يسلسل الحركات المتزامنة).
//   - الموقع ما ينحذف (إيقاف بسبب)، والموقع الي بيه رصيد ما يتوقف.

package models

func init() {
	registerObject(Object{Kind: "fn", Key: "stock_move_guard()", Def: "CREATE OR REPLACE FUNCTION public.stock_move_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nDECLARE bal numeric;\nBEGIN\n\tIF TG_OP <> 'INSERT' THEN\n\t\tRAISE EXCEPTION 'حركة المخزن لا تُعدَّل ولا تُحذف — سجّل تسوية بسبب';\n\tEND IF;\n\tPERFORM 1 FROM \"Product\" WHERE id = NEW.\"productId\" FOR UPDATE;\n\tSELECT COALESCE(sum(qty), 0) + NEW.qty INTO bal FROM \"StockMove\"\n\t\tWHERE \"productId\" = NEW.\"productId\" AND \"locationId\" = NEW.\"locationId\";\n\tIF bal < 0 THEN\n\t\tRAISE EXCEPTION 'الرصيد في هذا الموقع لا يكفي';\n\tEND IF;\n\tRETURN NEW;\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "StockMove.stock_move_guard", Def: "CREATE TRIGGER stock_move_guard BEFORE INSERT OR DELETE OR UPDATE ON public.\"StockMove\" FOR EACH ROW EXECUTE FUNCTION stock_move_guard()"})
	registerObject(Object{Kind: "fn", Key: "stock_location_guard()", Def: "CREATE OR REPLACE FUNCTION public.stock_location_guard()\n RETURNS trigger\n LANGUAGE plpgsql\nAS $function$\nBEGIN\n\tIF TG_OP = 'DELETE' THEN\n\t\tRAISE EXCEPTION 'الموقع لا يُحذف — أوقفه بسبب';\n\tEND IF;\n\tIF OLD.active AND NOT NEW.active AND EXISTS (\n\t\tSELECT 1 FROM \"StockMove\" WHERE \"locationId\" = NEW.id GROUP BY \"productId\" HAVING sum(qty) <> 0) THEN\n\t\tRAISE EXCEPTION 'في هذا الموقع رصيد — انقله أولاً ثم أوقفه';\n\tEND IF;\n\tRETURN NEW;\nEND $function$\n"})
	registerObject(Object{Kind: "trg", Key: "StockLocation.stock_location_guard", Def: "CREATE TRIGGER stock_location_guard BEFORE DELETE OR UPDATE ON public.\"StockLocation\" FOR EACH ROW EXECUTE FUNCTION stock_location_guard()"})
}
