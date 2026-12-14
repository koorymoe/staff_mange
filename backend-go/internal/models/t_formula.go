// موديل جداول «🧮 المعادلات» — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (دازاي 12-13) «كل جزء بالنظام اريد اخليله معادلات… ادخال يدوي». المعادلة يكتبها المالك (أو
// ماتركس يكتب مسودة والمالك يعتمدها) — كل تعديل نسخة بـFormulaVersion، وماكو حذف: أرشفة.
// القسم (module) يتحقق منه الكود (internal/formula) مو القاعدة، حتى قسم جديد ما يحتاج ترحيل.

package models

func init() {
	register(Table{
		Name: "Formula",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "module", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "description", Type: "text"},
			{Name: "expression", Type: "text", NotNull: true},
			{Name: "resultType", Type: "text", NotNull: true, Default: "'number'::text"},
			{Name: "enabled", Type: "boolean", NotNull: true, Default: "true"},
			{Name: "notify", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "version", Type: "integer", NotNull: true, Default: "1"},
			{Name: "sortOrder", Type: "integer", NotNull: true, Default: "0"},
			{Name: "createdById", Type: "text"},
			{Name: "updatedById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "direction", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "Formula_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "Formula_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Formula_updatedById_fkey", Def: "FOREIGN KEY (\"updatedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Formula_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Formula_text_check", Def: "CHECK (((char_length(btrim(name)) >= 2) AND (char_length(name) <= 80) AND (char_length(module) >= 2) AND (char_length(module) <= 60) AND (char_length(btrim(expression)) >= 1) AND (char_length(expression) <= 5000) AND ((description IS NULL) OR (char_length(description) <= 500))))"},
			{Name: "Formula_resultType_check", Def: "CHECK ((\"resultType\" = ANY (ARRAY['number'::text, 'money'::text, 'percent'::text, 'text'::text, 'yesno'::text, 'date'::text, 'color'::text])))"},
			{Name: "Formula_version_check", Def: "CHECK ((version >= 1))"},
			{Name: "Formula_notify_check", Def: "CHECK (((NOT notify) OR (\"resultType\" = 'yesno'::text)))"},
			{Name: "Formula_direction_check", Def: "CHECK (((direction IS NULL) OR (direction = ANY (ARRAY['up'::text, 'down'::text]))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"Formula_module_name_key\" ON public.\"Formula\" USING btree (module, lower(name)) WHERE (\"archivedAt\" IS NULL)",
		},
	})
	register(Table{
		Name: "FormulaVersion",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "formulaId", Type: "text", NotNull: true},
			{Name: "version", Type: "integer", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "expression", Type: "text", NotNull: true},
			{Name: "resultType", Type: "text", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "source", Type: "text", NotNull: true, Default: "'manual'::text"},
			{Name: "byId", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "FormulaVersion_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "FormulaVersion_formula_version_key", Def: "UNIQUE (\"formulaId\", version)"},
			{Name: "FormulaVersion_formulaId_fkey", Def: "FOREIGN KEY (\"formulaId\") REFERENCES \"Formula\"(id)"},
			{Name: "FormulaVersion_byId_fkey", Def: "FOREIGN KEY (\"byId\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "FormulaVersion_source_check", Def: "CHECK ((source = ANY (ARRAY['manual'::text, 'matrix'::text, 'restore'::text])))"},
		},
	})
	register(Table{
		Name: "FormulaDraft",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "module", Type: "text", NotNull: true},
			{Name: "request", Type: "text", NotNull: true},
			{Name: "formulaId", Type: "text"},
			{Name: "name", Type: "text"},
			{Name: "description", Type: "text"},
			{Name: "expression", Type: "text"},
			{Name: "resultType", Type: "text"},
			{Name: "reply", Type: "text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'proposed'::text"},
			{Name: "appliedFormulaId", Type: "text"},
			{Name: "createdById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "direction", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "FormulaDraft_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "FormulaDraft_formulaId_fkey", Def: "FOREIGN KEY (\"formulaId\") REFERENCES \"Formula\"(id)"},
			{Name: "FormulaDraft_appliedFormulaId_fkey", Def: "FOREIGN KEY (\"appliedFormulaId\") REFERENCES \"Formula\"(id)"},
			{Name: "FormulaDraft_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "FormulaDraft_status_check", Def: "CHECK ((status = ANY (ARRAY['proposed'::text, 'failed'::text, 'applied'::text, 'rejected'::text])))"},
			{Name: "FormulaDraft_direction_check", Def: "CHECK (((direction IS NULL) OR (direction = ANY (ARRAY['up'::text, 'down'::text]))))"},
			{Name: "FormulaDraft_request_check", Def: "CHECK (((char_length(btrim(request)) >= 3) AND (char_length(request) <= 1500)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"FormulaDraft_actor_idx\" ON public.\"FormulaDraft\" USING btree (\"createdById\", \"createdAt\" DESC)",
		},
	})
	register(Table{
		Name: "FormulaAlert",
		Columns: []Column{
			{Name: "formulaId", Type: "text", NotNull: true},
			{Name: "recordId", Type: "text", NotNull: true},
			{Name: "active", Type: "boolean", NotNull: true, Default: "true"},
			{Name: "since", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "clearedAt", Type: "timestamp with time zone"},
			{Name: "notifiedAt", Type: "timestamp with time zone"},
		},
		Constraints: []Constraint{
			{Name: "FormulaAlert_pkey", Def: "PRIMARY KEY (\"formulaId\", \"recordId\")"},
			{Name: "FormulaAlert_formulaId_fkey", Def: "FOREIGN KEY (\"formulaId\") REFERENCES \"Formula\"(id)"},
		},
		Indexes: []string{
			"CREATE INDEX \"FormulaAlert_active_idx\" ON public.\"FormulaAlert\" USING btree (\"formulaId\") WHERE active",
		},
	})
}
