// Package announcements — إعلانات الشركة (rules/ANNOUNCEMENTS.md — مسودة ت٦٥ على القديم Announcement):
// الإدارة تنشر للكل أو لوحدة، بانتهاء أو بلا، والمهم يحتاج «قريت» والإدارة تشوف منو قرا ومنو لا.
package announcements

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "الإعلان مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// audienceSQL ١.٢ الجمهور: موظفين فعّالين (بلا المالك) — الكل، أو المعيّنين بالوحدة اليوم.
const audienceSQL = `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
	AND (n.unit_id IS NULL OR a.id IN (SELECT ea.account_id FROM org_effective_assignments($2::date) ea WHERE ea.unit_id = n.unit_id))`

type In struct {
	Body      string `json:"body"`
	UnitID    string `json:"unitId"`
	Important bool   `json:"important"`
	Days      int    `json:"days"` // 0 = بلا انتهاء
}

// Publish ١ ينشر — المهم يوصل تبليغ لكل الجمهور.
func (s *Service) Publish(ctx context.Context, by core.Actor, in In) (string, error) {
	in.Body = strings.TrimSpace(in.Body)
	if l := utf8.RuneCountInString(in.Body); l < 3 || l > 1000 {
		return "", uerr{Msg: "اكتب الإعلان (3–1000 حرف)"}
	}
	if in.Days < 0 || in.Days > 90 {
		return "", uerr{Msg: "المدة: لحد 90 يوم، أو بلا انتهاء"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var unit, exp any
	if in.UnitID != "" {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id WHERE u.id::text = $1 AND u.active AND v.status = 'active')`, in.UnitID).Scan(&ok); err != nil {
			return "", err
		}
		if !ok {
			return "", uerr{Msg: "الوحدة مو موجودة بالهيكل الفعّال"}
		}
		unit = in.UnitID
	}
	if in.Days > 0 {
		exp = s.now().AddDate(0, 0, in.Days)
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO announcements (body, unit_id, important, expires_at, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.Body, unit, in.Important, exp, by.ID, s.now()).Scan(&id); err != nil {
		return "", err
	}
	if in.Important {
		rows, err := tx.QueryContext(ctx, `SELECT x.id FROM announcements n CROSS JOIN LATERAL (`+audienceSQL+`) x WHERE n.id = $1`, id, clock.Day(s.now()))
		if err != nil {
			return "", err
		}
		var to []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return "", err
			}
			to = append(to, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", err
		}
		short := []rune(in.Body)
		if len(short) > 80 {
			short = append(short[:80], '…')
		}
		for _, a := range to {
			if a == by.ID {
				continue
			}
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "announcement", Title: "📢 إعلان مهم: " + string(short), Link: "/", High: true, EventKey: "ann:" + id + ":" + a}); err != nil {
				return "", err
			}
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "announcement", TargetID: id, Changes: map[string]any{"unit": in.UnitID, "important": in.Important, "days": in.Days}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// SetActive ١.٥ يخفيه بسبب أو يرجّعه.
func (s *Service) SetActive(ctx context.Context, by core.Actor, id string, active bool, note string) error {
	note = strings.TrimSpace(note)
	if !active && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب سبب الإخفاء"}
	}
	var n any
	if !active {
		n = note
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE announcements SET active = $2, hidden_note = $3 WHERE id::text = $1 AND active <> $2`, id, active, n)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return errNo
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "announcement", TargetID: id, Changes: map[string]any{"active": active}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// Read ١.٣ «قريت» — على إعلان يخصه وشغّال بس.
func (s *Service) Read(ctx context.Context, by core.Actor, id string) error {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO announcement_reads (announcement_id, account_id, at)
		SELECT n.id, $3, $4 FROM announcements n WHERE n.id::text = $1 AND n.active AND (n.expires_at IS NULL OR n.expires_at > $4)
		AND $3 IN (`+audienceSQL+`) ON CONFLICT DO NOTHING`, id, clock.Day(s.now()), by.ID, s.now())
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		var already bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM announcement_reads WHERE announcement_id::text = $1 AND account_id = $2)`, id, by.ID).Scan(&already); err != nil {
			return err
		}
		if !already {
			return errNo
		}
	}
	return nil
}

type Ann struct {
	ID         string     `json:"id"`
	Body       string     `json:"body"`
	UnitID     *string    `json:"unitId"`
	Unit       *string    `json:"unit"`
	Important  bool       `json:"important"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	Active     bool       `json:"active"`
	Expired    bool       `json:"expired"`
	HiddenNote *string    `json:"hiddenNote,omitempty"`
	By         string     `json:"by"`
	CreatedAt  time.Time  `json:"createdAt"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	Reads      *int       `json:"reads,omitempty"`
	Audience   *int       `json:"audience,omitempty"`
}

// Mine ٢ الإعلانات الشغّالة اللي تخصني — المهم اللي ما قريته فوق.
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Ann, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.body, n.unit_id, u.name_ar, n.important, n.expires_at, n.created_at, c.display_name, r.at
		FROM announcements n JOIN accounts c ON c.id = n.created_by LEFT JOIN org_units u ON u.id = n.unit_id
		LEFT JOIN announcement_reads r ON r.announcement_id = n.id AND r.account_id = $1
		WHERE n.active AND (n.expires_at IS NULL OR n.expires_at > $3) AND $1 IN (`+audienceSQL+`)
		ORDER BY (n.important AND r.at IS NULL) DESC, n.created_at DESC LIMIT 20`, by.ID, clock.Day(s.now()), s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ann{}
	for rows.Next() {
		x := Ann{Active: true}
		if err := rows.Scan(&x.ID, &x.Body, &x.UnitID, &x.Unit, &x.Important, &x.ExpiresAt, &x.CreatedAt, &x.By, &x.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// All ٣ للإدارة: كلها (آخر 200) ويا عدد القراءة للمهم.
func (s *Service) All(ctx context.Context) ([]Ann, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.body, n.unit_id, u.name_ar, n.important, n.expires_at, n.active, n.hidden_note, n.created_at, c.display_name,
			(SELECT count(*) FROM announcement_reads r WHERE r.announcement_id = n.id), (SELECT count(*) FROM (`+strings.Replace(audienceSQL, "$2::date", "$1::date", 1)+`) x)
		FROM announcements n JOIN accounts c ON c.id = n.created_by LEFT JOIN org_units u ON u.id = n.unit_id ORDER BY n.created_at DESC LIMIT 200`, clock.Day(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ann{}
	for rows.Next() {
		var x Ann
		var reads, aud int
		if err := rows.Scan(&x.ID, &x.Body, &x.UnitID, &x.Unit, &x.Important, &x.ExpiresAt, &x.Active, &x.HiddenNote, &x.CreatedAt, &x.By, &reads, &aud); err != nil {
			return nil, err
		}
		x.Expired = x.ExpiresAt != nil && !x.ExpiresAt.After(s.now())
		if x.Important {
			x.Reads, x.Audience = &reads, &aud
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type Reader struct {
	Name   string     `json:"name"`
	ReadAt *time.Time `json:"readAt"`
}

// Readers ٣ منو قرا المهم ومنو بعد.
func (s *Service) Readers(ctx context.Context, id string) ([]Reader, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.display_name, r.at FROM announcements n CROSS JOIN LATERAL (`+audienceSQL+`) x JOIN accounts a ON a.id = x.id
		LEFT JOIN announcement_reads r ON r.announcement_id = n.id AND r.account_id = x.id WHERE n.id::text = $1 ORDER BY r.at NULLS FIRST, a.display_name`, id, clock.Day(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reader{}
	for rows.Next() {
		var r Reader
		if err := rows.Scan(&r.Name, &r.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type Opt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Units الوحدات الفعّالة (للنشر لوحدة).
func (s *Service) Units(ctx context.Context) ([]Opt, error) {
	// مراجعة الهجوم L53: الاسم ويا مسار الأب (بلا الجذر) — وحدتين بنفس الاسم ما يتشابهن بالقائمة
	rows, err := s.DB.QueryContext(ctx, `WITH RECURSIVE t AS (
			SELECT u.id, u.name_ar AS path, true AS root FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id
			WHERE v.status = 'active' AND u.active AND u.parent_id IS NULL
			UNION ALL
			SELECT c.id, CASE WHEN t.root THEN c.name_ar ELSE t.path || ' › ' || c.name_ar END, false FROM org_units c JOIN t ON c.parent_id = t.id WHERE c.active)
		SELECT id, path FROM t ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opt{}
	for rows.Next() {
		var o Opt
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
