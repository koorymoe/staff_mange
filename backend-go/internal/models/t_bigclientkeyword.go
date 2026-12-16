// موديل جدول "BigClientKeyword" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (ع 12-16) كلمات فرز الحجوزات الكبيرة: الحجز الي اسم زبونه يبدي بوحدة منهن
// («كلية، جامعة، مؤسسة، شركة، سوق») جهة كبيرة مو بيت ولا زبون عادي. القائمة
// تتعدّل من شاشة «📸 الكادر بالموقع ← كلمات الفرز» بلا تعديل كود. المطابقة بـ
// model.MatchBigClient (تتجاهل «ال» والهمزات والتاء المربوطة).

package models

func init() {
	register(Table{
		Name: "BigClientKeyword",
		Columns: []Column{
			{Name: "word", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "BigClientKeyword_pkey", Def: "PRIMARY KEY (word)"},
			{Name: "BigClientKeyword_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
		},
	})
}
