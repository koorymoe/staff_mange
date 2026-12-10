package whatsapp

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 108, App: "whatsapp", Name: "conversations", SQL: `
-- محادثات الواتساب (نقل WaConversation القديم — 12-10). محادثة وحدة لكل رقم.
-- new = وصلت رسالة وما أحد ماسكها · human = موظف ماسكها ويرد · closed = تسكّرت (أي رسالة جديدة ترجعها new).
CREATE TABLE wa_conversations (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	wa_phone     text NOT NULL UNIQUE CHECK (wa_phone ~ '^[0-9]{8,15}$'),
	phone        text CHECK (phone IS NULL OR phone ~ '^07[0-9]{9}$'), -- الموحّد إذا عراقي (للربط بالزبون)
	profile_name text CHECK (profile_name IS NULL OR length(profile_name) <= 120),
	status       text NOT NULL DEFAULT 'new' CHECK (status IN ('new','human','closed')),
	taken_by     uuid REFERENCES accounts(id),
	taken_at     timestamptz,
	closed_by    uuid REFERENCES accounts(id),
	closed_at    timestamptz,
	last_in_at   timestamptz,
	last_at      timestamptz NOT NULL DEFAULT now(),
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'human') = (taken_by IS NOT NULL AND taken_at IS NOT NULL)),
	CHECK (status <> 'closed' OR (closed_by IS NOT NULL AND closed_at IS NOT NULL))
);
CREATE INDEX wa_conversations_list ON wa_conversations (status, last_at DESC);
CREATE INDEX wa_conversations_phone ON wa_conversations (phone) WHERE phone IS NOT NULL;

CREATE TABLE wa_messages (
	id              bigserial PRIMARY KEY,
	conversation_id uuid NOT NULL REFERENCES wa_conversations(id),
	direction       text NOT NULL CHECK (direction IN ('in','out')),
	kind            text NOT NULL CHECK (kind IN ('text','audio','call','other')),
	body            text NOT NULL CHECK (length(body) BETWEEN 1 AND 4096),
	meta_id         text UNIQUE CHECK (meta_id IS NULL OR length(meta_id) <= 200),
	sent_by         uuid REFERENCES accounts(id),
	at              timestamptz NOT NULL DEFAULT now(),
	CHECK ((direction = 'out') = (sent_by IS NOT NULL))
);
CREATE INDEX wa_messages_conv ON wa_messages (conversation_id, at);
CREATE FUNCTION wa_no_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'whatsapp: الرسالة ما تتعدل ولا تنحذف'; END $$;
CREATE TRIGGER wa_messages_fixed BEFORE UPDATE OR DELETE ON wa_messages FOR EACH ROW EXECUTE FUNCTION wa_no_change();
CREATE FUNCTION wa_conv_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'whatsapp: المحادثة ما تنحذف — تتسكّر'; END $$;
CREATE TRIGGER wa_conversations_no_delete BEFORE DELETE ON wa_conversations FOR EACH ROW EXECUTE FUNCTION wa_conv_no_delete();
`})
}
