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

	// ⚠️ لناروتو: رقم 112 جديد (12-10). «فاتورة الليدر» بالواجهة القديمة = إفادة (قرار دازاي: «تبقى الشاشة كإفادة للمحاسب»).
	// الليدر يكتب شنو سوى وبكم، وتنحفظ هنا؛ المحاسب يشوفها ويا تدقيق v2 والحكم يبقى بـfinance (مو هنا).
	// إفادة فعالة وحدة لكل حجز؛ التصحيح = توقيف القديمة بسبب + إفادة جديدة (ماكو حذف).
	db.Register(db.Migration{Version: 112, App: "oldui", Name: "leader_statements", SQL: `
CREATE TABLE oldui_leader_statements (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id     uuid NOT NULL REFERENCES bookings(id),
	account_id     uuid NOT NULL REFERENCES accounts(id),
	payload        jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
	device_count   int NOT NULL CHECK (device_count >= 0),
	execution_cost numeric(14,0) NOT NULL CHECK (execution_cost >= 0),
	materials_total numeric(14,0) NOT NULL CHECK (materials_total >= 0),
	discount       numeric(14,0) NOT NULL CHECK (discount >= 0),
	net_total      numeric(14,0) NOT NULL CHECK (net_total >= 0),
	is_free        boolean NOT NULL DEFAULT false,
	free_reason_id uuid REFERENCES settings_items(id),
	free_note      text CHECK (free_note IS NULL OR length(free_note) <= 500),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text CHECK (reason IS NULL OR length(btrim(reason)) >= 3),
	created_at     timestamptz NOT NULL DEFAULT now(),
	CHECK (is_free = (free_reason_id IS NOT NULL)),
	CHECK (NOT is_free OR net_total = 0),
	CHECK (net_total = CASE WHEN is_free THEN 0 ELSE execution_cost + materials_total - discount END),
	CHECK (active = (deactivated_at IS NULL) AND active = (deactivated_by IS NULL) AND active = (reason IS NULL))
);
CREATE UNIQUE INDEX oldui_leader_statements_one ON oldui_leader_statements (booking_id) WHERE active;
CREATE INDEX oldui_leader_statements_account ON oldui_leader_statements (account_id, created_at DESC);
CREATE FUNCTION oldui_leader_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'oldui: ماكو حذف — الإفادة تتوقف بسبب'; END $$;
CREATE TRIGGER oldui_leader_no_delete BEFORE DELETE ON oldui_leader_statements FOR EACH ROW EXECUTE FUNCTION oldui_leader_no_delete();
`})
}
