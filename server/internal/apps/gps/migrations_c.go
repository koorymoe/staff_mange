package gps

import "alamani/internal/platform/db"

// قبول النظام (assets) — GPS.md ١.٢–١.٣ صور المستمسكات (هوية أو بطاقة سكن، وجه وظهر) و٢.٢ صورة الفاتورة:
// ملفات خاصة (files) تنضاف بس — الجديد من نفس النوع يغطي القديم بالعرض، وما ينحذف شي.
func init() {
	db.Register(db.Migration{Version: 98, App: "gps", Name: "gps_files", SQL: `
CREATE TABLE gps_files (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	device_id  uuid NOT NULL REFERENCES gps_devices(id),
	kind       text NOT NULL CHECK (kind IN ('id_front','id_back','invoice')),
	file_id    uuid NOT NULL UNIQUE REFERENCES files(id),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gps_files_device ON gps_files (device_id, kind, at DESC);
CREATE FUNCTION gps_files_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	RAISE EXCEPTION 'gps: المستمسك والفاتورة ما يتعدلون ولا ينحذفون — ارفع جديد';
END $$;
CREATE TRIGGER gps_files_guard BEFORE UPDATE OR DELETE ON gps_files FOR EACH ROW EXECUTE FUNCTION gps_files_guard();
`})
}
