package quality

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// اعتراض الموظف على ربطه بشكوى (CUSTOMERS ٥.٥ «والموظف يگدر يعترض»):
// الربط المؤكَّد يبلّغ الموظف ← يشوف الشكوى والدليل بـ«شكاوى انربطت بيّه» ← يعترض مرة وحدة بسبب ←
// رئيس الجودة (عنده «التبديل» و«الشوف») يقبل أو يرفض بملاحظة. المقبول يشيل الربط كدليل — حتى لو الشكوى مسكّرة
// (السجل ما يتغير؛ الاعتراض المقبول هو اللي يلغي أثره). ماكو غرامات، والربط نفسه ما يخصم شي (٥.٥).
func init() {
	db.Register(db.Migration{Version: 76, App: "quality", Name: "complaint_objections", SQL: `
ALTER TABLE complaint_events DROP CONSTRAINT complaint_events_event_check;
ALTER TABLE complaint_events ADD CONSTRAINT complaint_events_event_check CHECK (event IN ('created','assigned','reassigned','contacted','note','handled','reopened','closed','employee_linked','overdue_contact','overdue_resolve','booking_linked','from_followup','objected','objection_accepted','objection_rejected'));

CREATE TABLE complaint_objections (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	complaint_id uuid NOT NULL REFERENCES complaints(id),
	account_id   uuid NOT NULL REFERENCES accounts(id),
	reason       text NOT NULL CHECK (length(btrim(reason)) BETWEEN 5 AND 1000),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	created_at   timestamptz NOT NULL DEFAULT now(),
	UNIQUE (complaint_id, account_id), -- اعتراض واحد لكل موظف على نفس الشكوى
	CHECK ((status = 'pending') = (decided_at IS NULL AND decided_by IS NULL)),
	CHECK (decided_by IS NULL OR decided_by <> account_id),
	CHECK (status = 'pending' OR length(btrim(note)) >= 3)
);
CREATE INDEX complaint_objections_pending ON complaint_objections (created_at) WHERE status = 'pending';

CREATE FUNCTION complaint_objections_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quality: ماكو حذف للاعتراض'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'quality: الاعتراض انحسم — ما يتغير'; END IF;
	IF (NEW.complaint_id, NEW.account_id, NEW.reason, NEW.created_at) IS DISTINCT FROM (OLD.complaint_id, OLD.account_id, OLD.reason, OLD.created_at) THEN
		RAISE EXCEPTION 'quality: الاعتراض ما يتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER complaint_objections_guard BEFORE UPDATE OR DELETE ON complaint_objections FOR EACH ROW EXECUTE FUNCTION complaint_objections_guard();
`})
}

type Objection struct {
	ID        string     `json:"id"`
	AccountID string     `json:"accountId"`
	Name      string     `json:"name"`
	Reason    string     `json:"reason"`
	Status    string     `json:"status"`
	DecidedBy *string    `json:"decidedBy"`
	DecidedAt *time.Time `json:"decidedAt"`
	Note      *string    `json:"note"`
	CreatedAt time.Time  `json:"createdAt"`
}

// OnMe شكوى انربطت بالموظف كدليل مؤكَّد — يشوف الشكوى والدليل، بلا الزبون وهاتفه.
type OnMe struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	Category    *string    `json:"category"`
	Description string     `json:"description"`
	BookingRef  *string    `json:"bookingRef"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	Evidence    *string    `json:"evidence"` // ملاحظة آخر ربط
	LinkedAt    time.Time  `json:"linkedAt"`
	Objection   *Objection `json:"objection"`
}

const objCols = `o.id, o.account_id, ao.display_name, o.reason, o.status, ad.display_name, o.decided_at, o.note, o.created_at`
const objFrom = ` FROM complaint_objections o JOIN accounts ao ON ao.id = o.account_id LEFT JOIN accounts ad ON ad.id = o.decided_by`

func scanObjection(sc interface{ Scan(...any) error }) (Objection, error) {
	var o Objection
	err := sc.Scan(&o.ID, &o.AccountID, &o.Name, &o.Reason, &o.Status, &o.DecidedBy, &o.DecidedAt, &o.Note, &o.CreatedAt)
	return o, err
}

func (s *Service) objections(ctx context.Context, complaint string) ([]Objection, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+objCols+objFrom+` WHERE o.complaint_id::text = $1 ORDER BY o.created_at`, complaint)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Objection{}
	for rows.Next() {
		o, err := scanObjection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// OnMe (٥.٥) الشكاوى اللي انربطت بيّه كمسبّب مؤكَّد (والمنحسم اعتراضها يبقى يطلع ويا القرار).
func (s *Service) OnMe(ctx context.Context, by core.Actor) ([]OnMe, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.code, ct.name_ar, c.description, c.booking_ref, c.status, c.created_at,
		(SELECT e.note FROM complaint_events e WHERE e.complaint_id = c.id AND e.event = 'employee_linked' ORDER BY e.id DESC LIMIT 1),
		COALESCE((SELECT e.at FROM complaint_events e WHERE e.complaint_id = c.id AND e.event = 'employee_linked' ORDER BY e.id DESC LIMIT 1), c.created_at)
		FROM complaints c LEFT JOIN settings_items ct ON ct.id = c.category_id
		WHERE (c.employee_id::text = $1 AND c.employee_confirmed) OR EXISTS (SELECT 1 FROM complaint_objections o WHERE o.complaint_id = c.id AND o.account_id::text = $1)
		ORDER BY c.created_at DESC LIMIT 200`, by.ID)
	if err != nil {
		return nil, err
	}
	out := []OnMe{}
	for rows.Next() {
		var x OnMe
		if err := rows.Scan(&x.ID, &x.Code, &x.Category, &x.Description, &x.BookingRef, &x.Status, &x.CreatedAt, &x.Evidence, &x.LinkedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		o, err := scanObjection(s.DB.QueryRowContext(ctx, `SELECT `+objCols+objFrom+` WHERE o.complaint_id = $1 AND o.account_id::text = $2`, out[i].ID, by.ID))
		if err == nil {
			out[i].Objection = &o
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return out, nil
}

// Object الموظف يعترض على ربطه — مرة وحدة، بسبب، وتوصل لرئيس الجودة.
func (s *Service) Object(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if l := utf8.RuneCountInString(reason); l < 5 || l > 1000 {
		return uerr{Msg: "اكتب سبب الاعتراض (5 أحرف أو أكثر)"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var code string
	err = tx.QueryRowContext(ctx, `SELECT code FROM complaints WHERE id::text = $1 AND employee_id::text = $2 AND employee_confirmed FOR SHARE`, id, by.ID).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الشكوى مو مربوطة بيك"}
	}
	if err != nil {
		return err
	}
	var oid string
	err = tx.QueryRowContext(ctx, `INSERT INTO complaint_objections (complaint_id, account_id, reason) VALUES ($1, $2, $3)
		ON CONFLICT (complaint_id, account_id) DO NOTHING RETURNING id`, id, by.ID, reason).Scan(&oid)
	if errors.Is(err, sql.ErrNoRows) {
		return uerr{Msg: "اعترضت قبل على هالشكوى"}
	}
	if err != nil {
		return err
	}
	if err := event(ctx, tx, id, "objected", by.ID, reason); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReport, TargetType: "complaint_objection", TargetID: oid,
		Changes: map[string]any{"complaint": code}, Reason: reason})); err != nil {
		return err
	}
	to, err := s.deciders(ctx, tx, by.ID)
	if err != nil {
		return err
	}
	if err := notify(ctx, tx, to, "⚖️ اعتراض على ربط بالشكوى "+code+" — يحتاج قرارك", "/admin/complaints?open="+id, "complaint_objection:"+oid, false, by.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// deciders اللي يحسمون الاعتراض ويفتحون صفحة الشكاوى (التبديل + الشوف)، وإلا المالك.
func (s *Service) deciders(ctx context.Context, x q, except string) ([]string, error) {
	rows, err := x.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner AND a.id::text <> $3
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $4)`, clock.Day(s.now()), string(ActReassign), except, string(ActView))
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		o, err := ownerID(ctx, x)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func init() {
	// ت٧٧: الشكوى المسكّرة ما تتغير — إلا شيل الموظف اللي انقبل اعتراضه (بس هالعمودين)
	db.Register(db.Migration{Version: 77, App: "quality", Name: "objection_unlinks_closed", SQL: `
CREATE OR REPLACE FUNCTION complaints_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quality: ماكو حذف للشكوى'; END IF;
	IF OLD.status = 'closed' THEN
		IF NEW.employee_id IS NULL AND NOT NEW.employee_confirmed AND OLD.employee_id IS NOT NULL
			AND (to_jsonb(NEW) - 'employee_id' - 'employee_confirmed' - 'updated_at') = (to_jsonb(OLD) - 'employee_id' - 'employee_confirmed' - 'updated_at')
			AND EXISTS (SELECT 1 FROM complaint_objections o WHERE o.complaint_id = OLD.id AND o.account_id = OLD.employee_id AND o.status = 'accepted') THEN
			RETURN NEW;
		END IF;
		RAISE EXCEPTION 'quality: الشكوى المغلقة ما تتغير';
	END IF;
	IF (NEW.code, NEW.customer_id, NEW.booking_ref, NEW.description, NEW.vip, NEW.created_by, NEW.created_at, NEW.contact_due, NEW.resolve_due)
		IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.booking_ref, OLD.description, OLD.vip, OLD.created_by, OLD.created_at, OLD.contact_due, OLD.resolve_due) THEN
		RAISE EXCEPTION 'quality: تفاصيل الشكوى ما تتعدل — الملاحظات تنضاف بالسجل';
	END IF;
	RETURN NEW;
END $$;
`})
}

// DecideObjection رئيس الجودة يقبل (يشيل الربط كدليل) أو يرفض — بملاحظة، ومو على نفسه.
func (s *Service) DecideObjection(ctx context.Context, by core.Actor, id, objection string, accept bool, note string) error {
	note = strings.TrimSpace(note)
	if l := utf8.RuneCountInString(note); l < 3 || l > 1000 {
		return uerr{Msg: "اكتب سبب القرار"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var acc, code, status string
	err = tx.QueryRowContext(ctx, `SELECT o.account_id, c.code, o.status FROM complaint_objections o JOIN complaints c ON c.id = o.complaint_id
		WHERE o.id::text = $1 AND o.complaint_id::text = $2 FOR UPDATE OF o`, objection, id).Scan(&acc, &code, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الاعتراض مو موجود"}
	}
	if err != nil {
		return err
	}
	if acc == by.ID {
		return httpx.NotFound{Msg: "الاعتراض مو موجود"}
	}
	if status != "pending" {
		return uerr{Msg: "الاعتراض انحسم قبل"}
	}
	st, ev := "rejected", "objection_rejected"
	if accept {
		st, ev = "accepted", "objection_accepted"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE complaint_objections SET status = $2, decided_by = $3, decided_at = now(), note = $4 WHERE id = $1`, objection, st, by.ID, note); err != nil {
		return err
	}
	if accept { // ٥.٥ القبول يشيل الربط فعلاً (الفلاتر والتقييم يقرون العمود) — حتى بالمسكّرة (ت٧٧)
		if _, err := tx.ExecContext(ctx, `UPDATE complaints SET employee_id = NULL, employee_confirmed = false, updated_at = now() WHERE id::text = $1 AND employee_id::text = $2`, id, acc); err != nil {
			return err
		}
	}
	if err := event(ctx, tx, id, ev, by.ID, note); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReassign, TargetType: "complaint_objection", TargetID: objection,
		Changes: map[string]any{"complaint": code, "status": st}, Reason: note})); err != nil {
		return err
	}
	title := "❌ انرفض اعتراضك على الشكوى " + code
	if accept {
		title = "✅ انقبل اعتراضك على الشكوى " + code + " — انشال الربط"
	}
	if err := notify(ctx, tx, []string{acc}, title, "/me/complaints", "complaint_objection_decided:"+objection, false, by.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// cleared الموظف انقبل اعتراضه على هالشكوى؟ (الربط ما يرجع له)
func cleared(ctx context.Context, x q, complaint, account string) (bool, error) {
	var ok bool
	err := x.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM complaint_objections WHERE complaint_id::text = $1 AND account_id::text = $2 AND status = 'accepted')`, complaint, account).Scan(&ok)
	return ok, err
}
