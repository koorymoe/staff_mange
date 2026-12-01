// موديل جدول "CompanyNetwork" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (دازاي 11-29) «عدنه شبكة بالشركة، اريد تسجيل الحضور يعتمد عليها»: عناوين الـIP العامة لشبكة الشركة.
func init() {
	register(Table{
		Name: "CompanyNetwork",
		Columns: []Column{
			{Name: "id", Type: "integer", NotNull: true, Default: "1"},
			{Name: "ips", Type: "jsonb", NotNull: true, Default: "'[]'::jsonb"},
			{Name: "updatedById", Type: "text"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "CompanyNetwork_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "company_network_single_row", Def: "CHECK ((id = 1))"},
		},
	})
}
