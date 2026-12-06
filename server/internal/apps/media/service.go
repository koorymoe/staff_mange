// Package media — الإعلام: المشروع يتحوّل للتصوير (rules/MEDIA.md — مسودة ت٦٨ على قرار (ع) 10-05 و10-08):
// فرع من المشروع مو مرحلة — صاحب المشروع يحوّل بالتفاصيل، الإعلام يحدد موعد التصوير، يصوّر، وينشر ويا الرابط.
package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

var StatusAr = map[string]string{"new": "جديد", "scheduled": "📅 انحدد التصوير", "shot": "📸 تصوّر", "published": "✅ نشرناه", "cancelled": "انلغى"}

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "التحويل مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) team(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, clock.Day(s.now()), string(ActManage))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "media", Title: title, Link: link, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// Request ١ (من صفحة المشروع، بمعاملة المشروع وصلاحيته): يحوّل المشروع للإعلام — أو يحدّث ملاحظات التحويل المفتوح بدل ما يتكرر.
func (s *Service) Request(ctx context.Context, tx *sql.Tx, by core.Actor, projectID, engineerID, projectCode, notes string) (string, error) {
	notes = strings.TrimSpace(notes)
	if utf8.RuneCountInString(notes) > 2000 {
		return "", uerr{Msg: "الملاحظات طويلة"}
	}
	var n any
	if notes != "" {
		n = notes
	}
	var id string
	err := tx.QueryRowContext(ctx, `UPDATE media_briefs SET notes = $2, engineer_id = $3, updated_at = $4 WHERE project_id = $1 AND status IN ('new','scheduled','shot') RETURNING id`,
		projectID, n, engineerID, s.now()).Scan(&id)
	if err == nil {
		return id, audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "media_brief", TargetID: id, Changes: map[string]any{"notes": notes}}))
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO media_briefs (project_id, engineer_id, notes, created_by, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`,
		projectID, engineerID, n, by.ID, s.now()).Scan(&id); err != nil {
		return "", err
	}
	to, err := s.team(ctx, tx)
	if err != nil {
		return "", err
	}
	if err := notify(ctx, tx, to, by.ID, "📸 مشروع "+projectCode+" تحوّل للإعلام — حدد موعد التصوير", "/admin/media", "media:"+id); err != nil {
		return "", err
	}
	return id, audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "media_brief", TargetID: id, Changes: map[string]any{"project": projectID}}))
}

type Brief struct {
	ID           string     `json:"id"`
	ProjectID    string     `json:"projectId"`
	ProjectCode  string     `json:"projectCode"`
	Project      string     `json:"project"`
	Customer     string     `json:"customer"`
	Stage        int        `json:"stage"`
	EngineerID   string     `json:"engineerId"`
	Engineer     string     `json:"engineer"`
	EngineerTel  *string    `json:"engineerPhone"`
	Notes        *string    `json:"notes"`
	Status       string     `json:"status"`
	ShootAt      *time.Time `json:"shootAt"`
	Media        *string    `json:"media"`
	PublishedURL *string    `json:"publishedUrl"`
	MediaNotes   *string    `json:"mediaNotes"`
	CancelReason *string    `json:"cancelReason"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Brief, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, p.id, p.code, p.name_ar, cu.name, p.stage, m.engineer_id, e.display_name, e.phone, m.notes, m.status, m.shoot_at,
			md.display_name, m.published_url, m.media_notes, m.cancel_reason, m.created_at
		FROM media_briefs m JOIN projects p ON p.id = m.project_id JOIN customers cu ON cu.id = p.customer_id JOIN accounts e ON e.id = m.engineer_id
		LEFT JOIN accounts md ON md.id = m.media_id WHERE `+where+`
		ORDER BY (m.status IN ('new','scheduled','shot')) DESC, m.shoot_at NULLS FIRST, m.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Brief{}
	for rows.Next() {
		var b Brief
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.ProjectCode, &b.Project, &b.Customer, &b.Stage, &b.EngineerID, &b.Engineer, &b.EngineerTel, &b.Notes, &b.Status, &b.ShootAt,
			&b.Media, &b.PublishedURL, &b.MediaNotes, &b.CancelReason, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// List ٢ الإعلام: المفتوح كله والمحسوم آخر 90 يوم.
func (s *Service) List(ctx context.Context) ([]Brief, error) {
	return s.list(ctx, `(m.status IN ('new','scheduled','shot') OR m.updated_at > $1::timestamptz - interval '90 days')`, s.now())
}

// ForProject آخر تحويل للمشروع (لصفحة المشروع) — nil إذا ما تحوّل.
func (s *Service) ForProject(ctx context.Context, projectID string) (*Brief, error) {
	// مراجعة 12-04: المفتوح أول، وبعده الأحدث (چان الملغى قبل الموعد يطلع قبل المنشور الأحدث)
	l, err := s.list(ctx, `m.id = (SELECT x.id FROM media_briefs x WHERE x.project_id::text = $1
		ORDER BY (x.status IN ('new','scheduled','shot')) DESC, x.created_at DESC, x.id DESC LIMIT 1)`, projectID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

type StepIn struct {
	Step    string `json:"step"` // schedule · shot · publish · cancel
	ShootAt string `json:"shootAt"`
	URL     string `json:"url"`
	Note    string `json:"note"`
}

// Step ٢ الإعلام يحرّك التحويل: موعد التصوير (يصير هو المصوّر) ← صوّرنا ← نشرنا ويا الرابط، أو إلغاء بسبب. المهندس يتبلّغ.
func (s *Service) Step(ctx context.Context, by core.Actor, id string, in StepIn) error {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 2000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cur, eng, code string
	err = tx.QueryRowContext(ctx, `SELECT m.status, m.engineer_id, p.code FROM media_briefs m JOIN projects p ON p.id = m.project_id WHERE m.id::text = $1 FOR UPDATE OF m`, id).Scan(&cur, &eng, &code)
	if errors.Is(err, sql.ErrNoRows) {
		return errNo
	}
	if err != nil {
		return err
	}
	if cur == "published" || cur == "cancelled" {
		return uerr{Msg: "التحويل " + StatusAr[cur]}
	}
	var n any
	if in.Note != "" {
		n = in.Note
	}
	msg := ""
	switch in.Step {
	case "schedule":
		at, err := time.ParseInLocation("2006-01-02T15:04", in.ShootAt, clock.Baghdad)
		if err != nil {
			return uerr{Msg: "موعد التصوير: التاريخ والساعة"}
		}
		if at.Before(s.now().Add(-time.Hour)) {
			return uerr{Msg: "موعد التصوير فات"}
		}
		if cur == "shot" {
			return uerr{Msg: "تصوّر — الجاي النشر"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_briefs SET status = 'scheduled', shoot_at = $2, media_id = $3, media_notes = COALESCE($4, media_notes), updated_at = $5 WHERE id::text = $1`, id, at, by.ID, n, s.now()); err != nil {
			return err
		}
		msg = fmt.Sprintf("📅 الإعلام يصوّر مشروع %s يوم %s", code, at.In(clock.Baghdad).Format("2006-01-02 15:04"))
	case "shot":
		if cur != "scheduled" {
			return uerr{Msg: "حدد موعد التصوير أول"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_briefs SET status = 'shot', media_notes = COALESCE($2, media_notes), updated_at = $3 WHERE id::text = $1`, id, n, s.now()); err != nil {
			return err
		}
	case "publish":
		u, err := url.Parse(strings.TrimSpace(in.URL))
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return uerr{Msg: "رابط المنشور لازم يبدي بـ https://"}
		}
		if cur != "shot" {
			return uerr{Msg: "النشر بعد التصوير"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_briefs SET status = 'published', published_url = $2, media_notes = COALESCE($3, media_notes), updated_at = $4 WHERE id::text = $1`, id, u.String(), n, s.now()); err != nil {
			return err
		}
		msg = "✅ نشرنا تصوير مشروع " + code
	case "cancel":
		if utf8.RuneCountInString(in.Note) < 3 {
			return uerr{Msg: "اكتب سبب الإلغاء"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_briefs SET status = 'cancelled', cancel_reason = $2, updated_at = $3 WHERE id::text = $1`, id, in.Note, s.now()); err != nil {
			return err
		}
		msg = "الإعلام ألغى تصوير مشروع " + code + ": " + in.Note
	default:
		return uerr{Msg: "الخطوة: موعد، صوّرنا، نشرنا، أو إلغاء"}
	}
	if msg != "" {
		if err := notify(ctx, tx, []string{eng}, by.ID, msg, "/admin/projects", fmt.Sprintf("media:%s:%s:%d", id, in.Step, s.now().Unix())); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "media_brief", TargetID: id, Changes: map[string]any{"step": in.Step}, Reason: in.Note})); err != nil {
		return err
	}
	return tx.Commit()
}
