package bookings

import "alamani/internal/platform/db"

func init() {
	// العروض ٤.٢: مصدر «عرض سعر» — الحجز من عرض مقبول.
	db.Register(db.Migration{Version: 29, App: "bookings", Name: "source_quotation", SQL: `
ALTER TABLE bookings DROP CONSTRAINT bookings_source_check;
ALTER TABLE bookings ADD CONSTRAINT bookings_source_check CHECK (source IN ('staff','partner','customer_app','agent','call','quotation'));
`})
}
