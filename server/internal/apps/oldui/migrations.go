package oldui

import "alamani/internal/platform/db"

func init() {
	// ⚠️ لناروتو: رقم 111 جديد (12-10). التنسيق القديم خطوات (تثبيت ← موعد ← كادر)، وv2 يثبّت بخطوة وحدة
	// (الموعد والكادر سوا). المسودة تحفظ الخطوات لحد ما تكمل، وبعدها التثبيت الحقيقي يصير بخدمة v2 (applied_at).
	db.Register(db.Migration{Version: 111, App: "oldui", Name: "coord_drafts", SQL: `
CREATE TABLE oldui_coord_drafts (
	booking_id   uuid PRIMARY KEY REFERENCES bookings(id),
	confirmed_by uuid REFERENCES accounts(id),
	confirmed_at timestamptz,
	scheduled_at timestamptz,
	leader_id    uuid REFERENCES accounts(id),
	helper_ids   uuid[] NOT NULL DEFAULT '{}',
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	applied_at   timestamptz,
	updated_by   uuid NOT NULL REFERENCES accounts(id),
	updated_at   timestamptz NOT NULL DEFAULT now(),
	CHECK ((confirmed_by IS NULL) = (confirmed_at IS NULL)),
	CHECK (applied_at IS NULL OR (confirmed_at IS NOT NULL AND scheduled_at IS NOT NULL AND leader_id IS NOT NULL)),
	CHECK (leader_id IS NULL OR NOT leader_id = ANY (helper_ids)),
	CHECK (cardinality(helper_ids) <= 2)
);
CREATE FUNCTION oldui_coord_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'oldui: ماكو حذف — المسودة تتعدل أو تنطبق'; END $$;
CREATE TRIGGER oldui_coord_no_delete BEFORE DELETE ON oldui_coord_drafts FOR EACH ROW EXECUTE FUNCTION oldui_coord_no_delete();
`})
}
