package notifications

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 9, App: "notifications", Name: "inbox", SQL: `
CREATE TABLE notifications (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	category    text NOT NULL CHECK (category ~ '^[a-z][a-z0-9_]{1,30}$'),
	title       text NOT NULL CHECK (length(btrim(title)) BETWEEN 2 AND 120),
	body        text CHECK (body IS NULL OR length(body) <= 1000),
	link        text CHECK (link IS NULL OR (link ~ '^/' AND length(link) <= 300)),
	priority    text NOT NULL DEFAULT 'normal' CHECK (priority IN ('normal','high')),
	event_key   text CHECK (event_key IS NULL OR length(event_key) BETWEEN 3 AND 200),
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	read_at     timestamptz,
	CHECK (read_at IS NULL OR read_at >= created_at)
);
-- نفس المفتاح لنفس الشخص = تبليغ واحد
CREATE UNIQUE INDEX notifications_event_once ON notifications (account_id, event_key) WHERE event_key IS NOT NULL;
CREATE INDEX notifications_inbox ON notifications (account_id, created_at DESC);
CREATE INDEX notifications_unread ON notifications (account_id) WHERE read_at IS NULL;

-- ماكو حذف، والتعديل الوحيد: القراءة (مرة وحدة)
CREATE FUNCTION notifications_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'notifications: ماكو حذف'; END IF;
	IF (NEW.account_id, NEW.category, NEW.title, NEW.body, NEW.link, NEW.priority, NEW.event_key, NEW.created_by, NEW.created_at)
		IS DISTINCT FROM (OLD.account_id, OLD.category, OLD.title, OLD.body, OLD.link, OLD.priority, OLD.event_key, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'notifications: التبليغ ما يتعدل — بس يتأشر مقروء';
	END IF;
	IF OLD.read_at IS NOT NULL AND NEW.read_at IS DISTINCT FROM OLD.read_at THEN
		RAISE EXCEPTION 'notifications: المقروء يبقى مقروء';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER notifications_guard BEFORE UPDATE OR DELETE ON notifications FOR EACH ROW EXECUTE FUNCTION notifications_guard();
`})
}
