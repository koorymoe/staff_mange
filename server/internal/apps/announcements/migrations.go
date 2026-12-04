package announcements

import (
	_ "alamani/internal/apps/org"
	"alamani/internal/platform/db"
)

// الإعلانات (rules/ANNOUNCEMENTS.md — مسودة ت٦٥ على القديم Announcement).
func init() {
	db.Register(db.Migration{Version: 65, App: "announcements", Name: "announcements", SQL: `
CREATE TABLE announcements (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	body        text NOT NULL CHECK (length(btrim(body)) BETWEEN 3 AND 1000),
	unit_id     uuid REFERENCES org_units(id),        -- ١.٢ فاضي = الكل
	important   boolean NOT NULL DEFAULT false,       -- ١.٣ يحتاج «قريت»
	expires_at  timestamptz,                          -- ١.٤ فاضي = بلا انتهاء
	active      boolean NOT NULL DEFAULT true,
	hidden_note text,
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (expires_at IS NULL OR expires_at > created_at),
	CHECK (active OR length(btrim(hidden_note)) >= 3)
);

-- ١.٣ «قريت» — مرة لكل موظف، ما تنشال
CREATE TABLE announcement_reads (
	announcement_id uuid NOT NULL REFERENCES announcements(id),
	account_id      uuid NOT NULL REFERENCES accounts(id),
	at              timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (announcement_id, account_id)
);

CREATE FUNCTION announcements_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'announcements: ماكو حذف — يتخفى بسبب'; END IF;
	IF TG_TABLE_NAME = 'announcement_reads' THEN RAISE EXCEPTION 'announcements: القراءة ما تتغير'; END IF;
	IF (NEW.body, NEW.unit_id, NEW.important, NEW.expires_at, NEW.created_by, NEW.created_at) IS DISTINCT FROM
	   (OLD.body, OLD.unit_id, OLD.important, OLD.expires_at, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'announcements: الإعلان ما يتعدل — اخفيه وانشر غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER announcements_guard BEFORE UPDATE OR DELETE ON announcements FOR EACH ROW EXECUTE FUNCTION announcements_guard();
CREATE TRIGGER announcement_reads_guard BEFORE UPDATE OR DELETE ON announcement_reads FOR EACH ROW EXECUTE FUNCTION announcements_guard();
`})
}
