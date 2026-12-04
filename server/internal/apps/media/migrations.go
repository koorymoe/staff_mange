package media

// projects (v36) هو اللي يستورد هذا التطبيق — فالجدول ينبني بعده بالترتيب (v67) بلا استيراد عكسي.
import "alamani/internal/platform/db"

// الإعلام — تحويل المشروع للتصوير (rules/MEDIA.md — مسودة ت٦٨ على قرار (ع) 10-05 و10-08).
func init() {
	db.Register(db.Migration{Version: 67, App: "media", Name: "media_briefs", SQL: `
CREATE TABLE media_briefs (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id    uuid NOT NULL REFERENCES projects(id),
	engineer_id   uuid NOT NULL REFERENCES accounts(id),          -- ١.١ المهندس المشرف (صاحب المشروع يوم التحويل)
	notes         text CHECK (notes IS NULL OR length(notes) <= 2000),
	status        text NOT NULL DEFAULT 'new' CHECK (status IN ('new','scheduled','shot','published','cancelled')),
	shoot_at      timestamptz,
	media_id      uuid REFERENCES accounts(id),
	published_url text CHECK (published_url IS NULL OR (published_url ~ '^https://' AND length(published_url) <= 2000)),
	media_notes   text CHECK (media_notes IS NULL OR length(media_notes) <= 2000),
	cancel_reason text,
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (status NOT IN ('scheduled','shot','published') OR (shoot_at IS NOT NULL AND media_id IS NOT NULL)),
	CHECK ((status = 'published') = (published_url IS NOT NULL)),
	CHECK (status <> 'cancelled' OR length(btrim(cancel_reason)) >= 3)
);
-- ١.٢ تحويل مفتوح واحد لكل مشروع
CREATE UNIQUE INDEX media_briefs_open ON media_briefs (project_id) WHERE status IN ('new','scheduled','shot');

CREATE FUNCTION media_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'media: ماكو حذف — يتلغى بسبب'; END IF;
	IF OLD.status IN ('published','cancelled') THEN RAISE EXCEPTION 'media: المحسوم ما يتغير'; END IF;
	IF (NEW.project_id, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.project_id, OLD.created_by, OLD.created_at) THEN RAISE EXCEPTION 'media: المشروع ثابت'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER media_briefs_guard BEFORE UPDATE OR DELETE ON media_briefs FOR EACH ROW EXECUTE FUNCTION media_guard();
`})
}
