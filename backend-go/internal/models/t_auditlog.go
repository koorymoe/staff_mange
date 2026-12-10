// موديل جدول "AuditLog" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٢ — 12-10) سجل التدقيق الموحّد على طريقة v2: سطر لكل كتابة ولكل رفض يمر على
// النواة — منو، شنو (الفعل)، على أي سجل، النتيجة، والـIP. يُضاف بس (trigger يرفض التعديل
// والحذف). تفاصيل «شنو تغيّر» بالحقول تبقى بـ"AuditTrail" (triggers الجداول).

package models

func init() {
	register(Table{
		Name: "AuditLog",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "at", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "actorId", Type: "text"},
			{Name: "actorKind", Type: "text", NotNull: true, Default: "'employee'::text"},
			{Name: "stealth", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "action", Type: "text", NotNull: true},
			{Name: "method", Type: "text", NotNull: true},
			{Name: "pattern", Type: "text", NotNull: true},
			{Name: "targetId", Type: "text"},
			{Name: "outcome", Type: "text", NotNull: true},
			{Name: "status", Type: "integer", NotNull: true},
			{Name: "ip", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "AuditLog_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "AuditLog_outcome_check", Def: "CHECK ((outcome = ANY (ARRAY['ok'::text, 'denied'::text, 'failed'::text])))"},
		},
		Indexes: []string{
			"CREATE INDEX \"AuditLog_at\" ON public.\"AuditLog\" USING btree (at DESC)",
			"CREATE INDEX \"AuditLog_actor_at\" ON public.\"AuditLog\" USING btree (\"actorId\", at DESC)",
			"CREATE INDEX \"AuditLog_action_at\" ON public.\"AuditLog\" USING btree (action, at DESC)",
		},
	})
}
