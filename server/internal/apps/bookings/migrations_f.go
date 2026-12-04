package bookings

import "alamani/internal/platform/db"

// عقود الصيانة الدورية (rules/MAINTENANCE.md ٢.١): الحجز اللي يفتحه العقد مصدره «contract» ورقمه بالمرجع.
func init() {
	db.Register(db.Migration{Version: 54, App: "bookings", Name: "source_contract", SQL: `
ALTER TABLE bookings DROP CONSTRAINT bookings_source_check;
ALTER TABLE bookings ADD CONSTRAINT bookings_source_check CHECK (source IN ('staff','partner','customer_app','agent','call','quotation','contract'));
`})
}
