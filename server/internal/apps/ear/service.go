package ear

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// قاموس الأذن (نقل من القديم 12-09): الكلمات اللي الأذن لازم تكتبها صح، وتصحيحات «انسمعت غلط هيچ».
// المصادر: SEED ورقة المصطلحات (نفس ورقة القديم)، SYSTEM أسماء من النظام (خدمات، منتجات، عُدد، سيارات، وحدات)،
// OWNER اللي علّمه المالك/المخوّل. ⚠️ أسماء الموظفين ما تنسحب للقاموس (القاموس تلميح للأذن، والأذن مزوّد خارجي —
// ممنوع أسماء الموظفين للذكاء الخارجي). ماكو حذف: «شيل» = إيقاف بسبب، والإعادة ترجّعها.

//go:embed glossary_seed.md
var glossarySeed string

type uerr = httpx.UserError

var notFound = httpx.NotFound{Msg: "مو موجود"}

type Service struct{ DB *sql.DB }

func New(db *sql.DB) *Service { return &Service{DB: db} }

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

var seedFixes = map[string]string{
	"الدش كاب": "الداش كام", "داشكام": "داش كام", "دشكام": "داش كام", "دش كام": "داش كام",
	"جيبي اس": "جي بي اس", "جي بي إس": "جي بي اس",
	"ماتريكس": "ماتركس", "منضومة": "منظومة", "انفيرتر": "انفرتر", "انفرتير": "انفرتر",
	"راوتير": "راوتر", "سوتش": "سويچ", "انضار": "إنذار", "عرض صعر": "عرض سعر",
	"شكبارة": "شخبارك", "شكبارك": "شخبارك", "شخبارة": "شخبارك", "زيان": "زين",
}

var (
	glossLine = regexp.MustCompile(`^- (.+?)(?: ← (.+?))?(?: ← (.+))?$`)
	splitter  = regexp.MustCompile(`[/،,]`)
	parens    = regexp.MustCompile(`\(.*?\)`)
)

func splitTerms(s string) []string {
	out := []string{}
	for _, p := range splitter.Split(s, -1) {
		p = strings.TrimSpace(parens.ReplaceAllString(p, ""))
		if n := utf8.RuneCountInString(p); n >= 2 && n <= 60 {
			out = append(out, p)
		}
	}
	return out
}

// Seed يدخّل ورقة المصطلحات مرة — اللي موجود (حتى لو انشال) ما ينمس، فالمشال ما يرجع وحده.
func (s *Service) Seed(ctx context.Context) error {
	section := ""
	for _, line := range strings.Split(glossarySeed, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			continue
		}
		m := glossLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		meaning := strings.TrimSpace(m[3])
		if meaning == "" {
			meaning = strings.TrimSpace(m[2])
		}
		if utf8.RuneCountInString(meaning) > 200 {
			meaning = string([]rune(meaning)[:200])
		}
		for _, t := range splitTerms(m[1]) {
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO voice_terms (term, meaning, category, source) VALUES ($1, $2, $3, 'SEED') ON CONFLICT DO NOTHING`, t, meaning, section); err != nil {
				return err
			}
		}
	}
	for w, r := range seedFixes {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO voice_fixes (wrong, "right", source) VALUES ($1, $2, 'SEED') ON CONFLICT DO NOTHING`, w, r); err != nil {
			return err
		}
	}
	return nil
}

// List الكلمات (الفعّالة) بالبحث والمصدر — 300 بالحد، والتصحيحات كلها، والمجموع الكلي.
func (s *Service) List(ctx context.Context, q, source string) (Lexicon, error) {
	out := Lexicon{Terms: []Term{}, Fixes: []Fix{}}
	if source != "" && source != "SEED" && source != "SYSTEM" && source != "OWNER" {
		return out, uerr{Msg: "مصدر مو معروف"}
	}
	like := "%" + httpx.LikeEscape(strings.ToLower(strings.TrimSpace(q))) + "%"
	rows, err := s.DB.QueryContext(ctx, `SELECT id, term, meaning, category, source FROM voice_terms
		WHERE active AND ($1 = '' OR source = $1) AND (lower(term) LIKE $2 OR lower(meaning) LIKE $2)
		ORDER BY (source = 'OWNER') DESC, (source = 'SEED') DESC, created_at DESC, term LIMIT 300`, source, like)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var t Term
		if err := rows.Scan(&t.ID, &t.Term, &t.Meaning, &t.Category, &t.Source); err != nil {
			rows.Close()
			return out, err
		}
		out.Terms = append(out.Terms, t)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id, wrong, "right", source FROM voice_fixes WHERE active AND ($1 = '' OR source = $1) AND (lower(wrong) LIKE $2 OR lower("right") LIKE $2) ORDER BY created_at DESC, wrong`, source, like)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var f Fix
		if err := rows.Scan(&f.ID, &f.Wrong, &f.Right, &f.Source); err != nil {
			return out, err
		}
		out.Fixes = append(out.Fixes, f)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, s.DB.QueryRowContext(ctx, `SELECT count(*) FROM voice_terms WHERE active`).Scan(&out.Total)
}

func clean(v string, min, max int, what string) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	if n := utf8.RuneCountInString(v); n < min || n > max {
		if min == 0 {
			return "", uerr{Msg: what + " أطول من " + itoa(max) + " حرف"}
		}
		return "", uerr{Msg: what + " لازم بين " + itoa(min) + " و" + itoa(max) + " حرف"}
	}
	return v, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	d := ""
	for ; n > 0; n /= 10 {
		d = string(rune('0'+n%10)) + d
	}
	return d
}

// Learn يعلّم الأذن كلمة (وشكلها الغلط إذا معروف). الكلمة الموجودة: يتحدّث معناها، والمشالة ترجع.
func (s *Service) Learn(ctx context.Context, by core.Actor, in LearnIn) error {
	term, err := clean(in.Term, 2, 60, "الكلمة")
	if err != nil {
		return err
	}
	meaning, err := clean(in.Meaning, 0, 200, "المعنى")
	if err != nil {
		return err
	}
	heard := ""
	if strings.TrimSpace(in.HeardAs) != "" {
		if heard, err = clean(in.HeardAs, 2, 60, "الشكل الغلط"); err != nil {
			return err
		}
		if strings.EqualFold(heard, term) {
			return uerr{Msg: "الشكل الغلط نفس الكلمة الصح"}
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO voice_terms (term, meaning, category, source, created_by) VALUES ($1, $2, 'تعلّم', 'OWNER', $3)
			ON CONFLICT ((lower(btrim(term)))) DO UPDATE SET meaning = COALESCE(NULLIF(EXCLUDED.meaning, ''), voice_terms.meaning),
				active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL, updated_at = now()
			RETURNING id`, term, meaning, by.ID).Scan(&id)
		if err != nil {
			return err
		}
		if heard != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO voice_fixes (wrong, "right", source, created_by) VALUES ($1, $2, 'OWNER', $3)
				ON CONFLICT ((lower(btrim(wrong)))) DO UPDATE SET "right" = EXCLUDED."right", source = 'OWNER', created_by = EXCLUDED.created_by,
					active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL`, heard, term, by.ID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "voice_term", TargetID: id,
			Changes: map[string]string{"term": term, "meaning": meaning, "heardAs": heard}, Reason: "علّم الأذن كلمة"}))
	})
}

// Stop يشيل كلمة أو تصحيح (إيقاف بسبب — ماكو حذف).
func (s *Service) Stop(ctx context.Context, by core.Actor, kind string, in StopIn) error {
	table, target := "voice_terms", "voice_term"
	if kind == "fix" {
		table, target = "voice_fixes", "voice_fix"
	}
	reason, err := clean(in.Reason, 3, 200, "السبب")
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, `UPDATE `+table+` SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3
			WHERE id::text = $1 AND active RETURNING id`, in.ID, by.ID, reason).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: target, TargetID: id, Reason: reason}))
	})
}

// Harvest يسحب أسماء من النظام (الخدمات، المنتجات وموديلاتها، العُدد، السيارات، الوحدات) — بلا أسماء ناس.
func (s *Service) Harvest(ctx context.Context, by core.Actor) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO voice_terms (term, meaning, category, source)
			SELECT DISTINCT ON (lower(btrim(name))) btrim(name), cat, 'النظام — ' || cat, 'SYSTEM' FROM (
				SELECT name_ar AS name, 'خدمة' AS cat FROM services WHERE active
				UNION ALL SELECT name_ar, 'منتج' FROM stock_products WHERE active
				UNION ALL SELECT model, 'منتج' FROM stock_products WHERE active AND model IS NOT NULL
				UNION ALL SELECT name_ar, 'عدّة' FROM tool_items WHERE active
				UNION ALL SELECT name, 'سيارة' FROM fleet_vehicles WHERE active
				UNION ALL SELECT name_ar, 'قسم' FROM org_units WHERE active
			) x WHERE length(btrim(name)) BETWEEN 2 AND 60
			ON CONFLICT DO NOTHING`)
		if err != nil {
			return err
		}
		k, _ := res.RowsAffected()
		n = int(k)
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "voice_term", TargetID: "harvest",
			Changes: map[string]int{"added": n}, Reason: "سحب كلمات النظام للقاموس"}))
	})
	return n, err
}
