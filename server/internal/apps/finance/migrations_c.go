package finance

import "alamani/internal/platform/db"

// مراجعة 12-04: التدقيق مربوط بجولة الحجز — الحجز المنعاد فتحه (جولة جديدة) يرجع للتدقيق وما ينعتمد بالتدقيق القديم.
func init() {
	db.Register(db.Migration{Version: 47, App: "finance", Name: "audit_round", SQL: `
ALTER TABLE booking_audits ADD COLUMN round integer NOT NULL DEFAULT 1 CHECK (round >= 1);
ALTER TABLE booking_audits DISABLE TRIGGER booking_audits_guard;
UPDATE booking_audits ba SET round = b.round FROM bookings b WHERE b.id = ba.booking_id;
ALTER TABLE booking_audits ENABLE TRIGGER booking_audits_guard;
`})
}
