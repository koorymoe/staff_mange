// موديل جدول "SiteAlert" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (ع 12-16) 📸 تنبيهات ماتركس للميدان: «اريد صلاحيه انطيها لموظف… يبلغ الموظف المعني انو
// هذا الكادر حاليا طالع يشتغل… الان هوه بالموقع اطلب منهم صور». والحجوزات الكبيرة
// («كلية، جامعة، مؤسسة، شركة، سوق») ينفرزن وينبّه عليهن.
//
// الصف = تنبيه واحد:
//   - ON_SITE    الكادر وصل لموقع الحجز (أو بدأ الشغل) اليوم — صف لكل حجز بكل يوم، فالمشروع
//     الي ياخذ كم يوم ينبّه كل يوم يطلعله الكادر.
//   - BIG_CLIENT حجز جديد لجهة كبيرة — صف واحد للحجز (يوم انفرز).
//
// handledAt = صاحب الصلاحية تواصل وطلب الصور (أو اطّلع على الحجز الكبير) — يختفي من
// التنبيه البارز عند كل أصحاب الصلاحية، ويبقى بالسجل.

package models

func init() {
	register(Table{
		Name: "SiteAlert",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "bookingId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "day", Type: "date", NotNull: true},
			// وقت الإشارة: أول «وصلنا/بدأنا» اليوم، أو وقت إنشاء الحجز الكبير
			{Name: "signalAt", Type: "timestamp without time zone"},
			// أسماء الكادر وقت التنبيه (نص) والليدر حتى يتصل بيه صاحب الصلاحية
			{Name: "crew", Type: "text"},
			{Name: "leaderId", Type: "text"},
			// الكلمة الي انفرز بيها الحجز (جامعة، شركة…) — فارغ = حجز عادي
			{Name: "keyword", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "handledAt", Type: "timestamp with time zone"},
			{Name: "handledById", Type: "text"},
			{Name: "handledNote", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "SiteAlert_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "SiteAlert_bookingId_fkey", Def: "FOREIGN KEY (\"bookingId\") REFERENCES \"Booking\"(id) ON DELETE CASCADE"},
			{Name: "SiteAlert_leaderId_fkey", Def: "FOREIGN KEY (\"leaderId\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "SiteAlert_handledById_fkey", Def: "FOREIGN KEY (\"handledById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "SiteAlert_kind_check", Def: "CHECK ((kind = ANY (ARRAY['ON_SITE'::text, 'BIG_CLIENT'::text])))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"SiteAlert_uq\" ON public.\"SiteAlert\" USING btree (\"bookingId\", kind, day)",
			"CREATE INDEX \"SiteAlert_day\" ON public.\"SiteAlert\" USING btree (day, kind)",
		},
	})
}
