// موديل جدول "PmTest" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔬 مركز القيادة ← سجل الاختبارات والقياسات (12-12، الموجة الثانية ٣٤): كل قياس بالموقع برقم TST-001
// لكل مشروع: مقاومة العزل، مقاومة التأريض، جهد وتيار السلاسل الشمسية، زمن فصل قاطع التسرب،
// الاستمرارية والقطبية، مكعبات الخرسانة، اختبار الضغط. القراءة تنقارن بالحد الأدنى والأعلى والنتيجة
// تنحسب منها (القاعدة تضمن المطابقة)، وجهاز القياس لازم معايرته سارية يوم الفحص. الفاشل ينعاد
// باختبار مربوط بيه. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmTest",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "subject", Type: "text", NotNull: true},
			{Name: "unit", Type: "text"},
			{Name: "minValue", Type: "numeric(14,3)"},
			{Name: "maxValue", Type: "numeric(14,3)"},
			{Name: "measured", Type: "numeric(14,3)"},
			{Name: "passed", Type: "boolean", NotNull: true},
			{Name: "testedOn", Type: "date", NotNull: true},
			{Name: "testedBy", Type: "text", NotNull: true},
			{Name: "witness", Type: "text"},
			{Name: "instrument", Type: "text"},
			{Name: "calibratedUntil", Type: "date"},
			{Name: "retestOf", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmTest_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTest_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmTest_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmTest_retestOf_fkey", Def: "FOREIGN KEY (\"retestOf\") REFERENCES \"PmTest\"(id)"},
			{Name: "PmTest_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTest_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTest_kind_check", Def: "CHECK ((kind = ANY (ARRAY['insulation'::text, 'earth'::text, 'voc'::text, 'isc'::text, 'rcd'::text, 'continuity'::text, 'polarity'::text, 'concrete'::text, 'pressure'::text, 'other'::text])))"},
			{Name: "PmTest_text_check", Def: "CHECK (((seq >= 1) AND (char_length(subject) >= 2) AND (char_length(subject) <= 160) AND (char_length(\"testedBy\") >= 2) AND (char_length(\"testedBy\") <= 120) AND ((unit IS NULL) OR (char_length(unit) <= 16))))"},
			{Name: "PmTest_limits_check", Def: "CHECK ((((\"minValue\" IS NULL) OR (\"maxValue\" IS NULL) OR (\"minValue\" <= \"maxValue\")) AND ((measured IS NULL) = ((\"minValue\" IS NULL) AND (\"maxValue\" IS NULL)))))"},
			{Name: "PmTest_result_check", Def: "CHECK (((measured IS NULL) OR (passed = (((\"minValue\" IS NULL) OR (measured >= \"minValue\")) AND ((\"maxValue\" IS NULL) OR (measured <= \"maxValue\"))))))"},
			{Name: "PmTest_calibration_check", Def: "CHECK (((\"calibratedUntil\" IS NULL) OR (\"calibratedUntil\" >= \"testedOn\")))"},
			{Name: "PmTest_retest_check", Def: "CHECK (((\"retestOf\" IS NULL) OR (\"retestOf\" <> id)))"},
			{Name: "PmTest_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmTest_project_idx\" ON public.\"PmTest\" USING btree (\"projectId\", \"testedOn\")",
			"CREATE INDEX \"PmTest_retest_idx\" ON public.\"PmTest\" USING btree (\"retestOf\")",
		},
	})
}
