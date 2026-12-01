// موديل جدول "ReworkScan" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (دازاي 11-30) ماتركس يربط حجز الشكوى/الصيانة بالحجز الأصلي ويحكم: خطأ الكادر الأول لو لا.
// سطر لكل حجز انفحص (حتى ما ينعاد)، والحكم وسببه، والطلب الي انفتح إذا خطأ.
func init() {
	register(Table{
		Name: "ReworkScan",
		Columns: []Column{
			{Name: "fixBookingId", Type: "text", NotNull: true},
			{Name: "originalBookingId", Type: "text", NotNull: true},
			{Name: "verdict", Type: "text", NotNull: true},
			{Name: "reason", Type: "text"},
			{Name: "claimId", Type: "text"},
			{Name: "scannedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReworkScan_pkey", Def: "PRIMARY KEY (\"fixBookingId\")"},
			{Name: "ReworkScan_fixBookingId_fkey", Def: "FOREIGN KEY (\"fixBookingId\") REFERENCES \"Booking\"(id) ON DELETE CASCADE"},
			{Name: "ReworkScan_originalBookingId_fkey", Def: "FOREIGN KEY (\"originalBookingId\") REFERENCES \"Booking\"(id) ON DELETE CASCADE"},
			{Name: "ReworkScan_claimId_fkey", Def: "FOREIGN KEY (\"claimId\") REFERENCES \"ReworkClaim\"(id) ON DELETE SET NULL"},
			{Name: "rework_scan_verdict_ok", Def: "CHECK ((verdict = ANY (ARRAY['PREV_CREW'::text, 'NOT_CREW'::text, 'UNKNOWN'::text, 'SAME_CREW'::text])))"},
		},
	})
}
