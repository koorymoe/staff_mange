package bookings

import "alamani/internal/platform/db"

// مراجعة الهجوم C43 (٥.٢ + الأموال ١.٢): الآجل والمجاني يتعتمدون بلا رقم فاتورة — الاعتماد نفسه يسكّر الحجز «بالحسابات».
func init() {
	db.Register(db.Migration{Version: 82, App: "bookings", Name: "closed_by_finance", SQL: `
ALTER TABLE bookings DROP CONSTRAINT bookings_resolution_check;
ALTER TABLE bookings ADD CONSTRAINT bookings_resolution_check CHECK (resolution IN ('phone','finance'));
`})
}
