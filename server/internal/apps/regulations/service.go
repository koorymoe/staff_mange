// Package regulations — لائحة العمل (rules/REGULATIONS.md — ت٦٩ على قرار دازاي 10-30):
// مواد وفقرات بنص رسمي، وكل موظف يوافق على **النص الحالي بالضبط** (بصمته). أي تعديل أو إطفاء يغيّر البصمة فتنطلب موافقة جديدة.
package regulations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

type Clause struct {
	ID      string `json:"id"`
	No      int    `json:"no"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Active  bool   `json:"active"`
}

type Article struct {
	No      int      `json:"no"`
	Title   string   `json:"title"`
	Active  bool     `json:"active"`
	Clauses []Clause `json:"clauses"`
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// text المواد والفقرات. all=false: الفعّال بس (اللي يقراه الموظف وتنحسب منه البصمة).
func text(ctx context.Context, q querier, all bool) ([]Article, error) {
	where := ""
	if !all {
		where = ` WHERE a.active AND c.active`
	}
	rows, err := q.QueryContext(ctx, `SELECT a.no, a.title, a.active, c.id, c.clause_no, c.title, c.content, c.active
		FROM regulation_articles a JOIN regulation_clauses c ON c.article_no = a.no`+where+` ORDER BY a.no, c.clause_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Article{}
	for rows.Next() {
		var a Article
		var c Clause
		if err := rows.Scan(&a.No, &a.Title, &a.Active, &c.ID, &c.No, &c.Title, &c.Content, &c.Active); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].No != a.No {
			a.Clauses = []Clause{}
			out = append(out, a)
		}
		out[len(out)-1].Clauses = append(out[len(out)-1].Clauses, c)
	}
	return out, rows.Err()
}

// Hash ١.٣ بصمة النص الفعّال (المواد والفقرات بالترتيب) — أي تغيير بالنص أو الإطفاء يغيّرها.
func Hash(arts []Article) string {
	h := sha256.New()
	for _, a := range arts {
		fmt.Fprintf(h, "م%d|%s\n", a.No, a.Title)
		for _, c := range a.Clauses {
			fmt.Fprintf(h, "ف%d|%s|%s\n", c.No, c.Title, c.Content)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

type View struct {
	Articles   []Article  `json:"articles"`
	Hash       string     `json:"hash"`
	Accepted   bool       `json:"accepted"`   // وافق على النص الحالي
	AcceptedAt *time.Time `json:"acceptedAt"` // آخر موافقة (حتى لو على نص قديم)
}

// Mine ١ النص الفعّال وحالة موافقتي.
func (s *Service) Mine(ctx context.Context, by core.Actor) (View, error) {
	var v View
	var err error
	if v.Articles, err = text(ctx, s.DB, false); err != nil {
		return v, err
	}
	v.Hash = Hash(v.Articles)
	err = s.DB.QueryRowContext(ctx, `SELECT max(accepted_at), bool_or(hash = $2) FROM regulation_acceptances WHERE account_id = $1`, by.ID, v.Hash).Scan(&v.AcceptedAt, nullBool{&v.Accepted})
	return v, err
}

type nullBool struct{ b *bool }

func (n nullBool) Scan(src any) error {
	if v, ok := src.(bool); ok {
		*n.b = v
	}
	return nil
}

// Accept ١.٣ يوافق على النص اللي قراه بالضبط — إذا النص تغيّر بالأثناء يرفض حتى يقرا الجديد.
func (s *Service) Accept(ctx context.Context, by core.Actor, hash string) error {
	arts, err := text(ctx, s.DB, false)
	if err != nil {
		return err
	}
	if len(arts) == 0 {
		return uerr{Msg: "ماكو نص فعّال"}
	}
	if hash != Hash(arts) {
		return uerr{Msg: "النص تغيّر من فتحته — اقراه من جديد ووافق"}
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO regulation_acceptances (account_id, hash, accepted_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, by.ID, hash, s.now())
	return err
}

// All ٢ للإدارة: كل المواد والفقرات (حتى المطفية) وبصمة النص الحالي.
func (s *Service) All(ctx context.Context) ([]Article, string, error) {
	all, err := text(ctx, s.DB, true)
	if err != nil {
		return nil, "", err
	}
	act, err := text(ctx, s.DB, false)
	return all, Hash(act), err
}

type ClauseIn struct {
	ArticleNo int    `json:"articleNo"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Reason    string `json:"reason"`
}

func (in *ClauseIn) check() error {
	in.Title, in.Content, in.Reason = httpx.CleanName(in.Title), httpx.CleanText(in.Content), strings.TrimSpace(in.Reason)
	if l := utf8.RuneCountInString(in.Title); l < 2 || l > 120 {
		return uerr{Msg: "عنوان الفقرة"}
	}
	if l := utf8.RuneCountInString(in.Content); l < 10 || l > 3000 {
		return uerr{Msg: "نص الفقرة (10–3000)"}
	}
	if utf8.RuneCountInString(in.Reason) < 3 {
		return uerr{Msg: "اكتب سبب التعديل — الكل راح يوافقون من جديد"}
	}
	return nil
}

// SaveClause ٢.١ تعديل فقرة (id) أو إضافة فقرة بآخر المادة — بسبب، وبالسجل.
func (s *Service) SaveClause(ctx context.Context, by core.Actor, id string, in ClauseIn) error {
	if err := in.check(); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	target := id
	if id == "" {
		if in.ArticleNo < 1 || in.ArticleNo > 30 { // مراجعة الهجوم L16: رقم المادة برّا smallint چان 500
			return httpx.NotFound{Msg: "المادة مو موجودة"}
		}
		// مراجعة الهجوم L17: قفل المادة قبل max()+1 — الإضافتين بنفس اللحظة تاخذ كل وحدة رقمها
		var last int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT max(clause_no) FROM regulation_clauses WHERE article_no = a.no), 0)
			FROM regulation_articles a WHERE a.no = $1 FOR UPDATE`, in.ArticleNo).Scan(&last); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "المادة مو موجودة"}
			}
			return err
		}
		if last >= 50 {
			return uerr{Msg: "المادة وصلت 50 فقرة — عدّل فقرة موجودة"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO regulation_clauses (article_no, clause_no, title, content, updated_by, updated_at)
			SELECT a.no, COALESCE((SELECT max(clause_no) FROM regulation_clauses WHERE article_no = a.no), 0) + 1, $2, $3, $4, $5
			FROM regulation_articles a WHERE a.no = $1 RETURNING id`, in.ArticleNo, in.Title, in.Content, by.ID, s.now()).Scan(&target); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "المادة مو موجودة"}
			}
			return err
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE regulation_clauses SET title = $2, content = $3, updated_by = $4, updated_at = $5 WHERE id::text = $1`, id, in.Title, in.Content, by.ID, s.now())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الفقرة مو موجودة"}
		}
	}
	if err := noFines(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "regulation_clause", TargetID: target, Changes: map[string]any{"title": in.Title, "content": in.Content}, Reason: in.Reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// noFines مراجعة 12-04: «ماكو غرامات فلوس» (قرار دازاي) — النص الفعّال ما يفرض غرامة.
// فقرة ٦/٢ «الغرامات» تبقى مطفية لحد ما دازاي يقرر (REGULATIONS ⏸️ ١).
// مراجعة الهجوم C49: الفحص على النص بعد تنظيفه (بلا تشكيل ومد ومخفي) وبكل الصيغ — مو «تُفرض غرامة» بس.
func noFines(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT c.title, c.content FROM regulation_clauses c JOIN regulation_articles a ON a.no = c.article_no
		WHERE c.active AND a.active`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title, content string
		if err := rows.Scan(&title, &content); err != nil {
			return err
		}
		if FineText(title, content) {
			return uerr{Msg: "ماكو غرامات فلوس (قرار دازاي) — النص يفرض غرامة أو خصم فلوس؛ فقرة الغرامات تبقى مطفية لحد قراره"}
		}
	}
	return rows.Err()
}

// fineWords صيغ «عقوبة بالفلوس»: فرض غرامة، تغريم، جزاء/عقوبة مالية، خصم أو استقطاع من الراتب/الأجر/المستحقات.
// كل كلمة بحدها (يسبقها و/ف/ب/ل وال بس) — «التراتب» و«مراتب» مو «راتب».
var fineWords = regexp.MustCompile(w(`فرض|يفرض|تفرض|نفرض|تستوفي|يستوفي|يدفع|تدفع|يلزم|تلزم|يتحمل|تترتب|يترتب|يعاقب|تطبق|يطبق`) + `[^.؛]{0,80}غرام` +
	`|غرام[^.؛]{0,80}` + w(`دينار|تخصم|يخصم|تستقطع|يستقطع|راتب|رواتب|اجر|اجور|مستحقات`) +
	`|` + w(`تغريم|يغرم|تغرم|نغرم|يغرّم`) +
	`|` + w(`جزاء|جزاءات|عقوبه|عقوبات|غرامه|غرامات`) + `\s+(?:ال)?(?:مالي|نقدي)` +
	`|` + w(`خصم|يخصم|تخصم|نخصم|استقطاع|يستقطع|تستقطع|اقتطاع|يقتطع|تقتطع`) + `[^.؛]{0,60}` + w(`راتب|رواتب|اجر|اجور|مستحقات|مكافا`))

// w كلمة من القائمة بحدها: أول النص أو بعد حرف مو حرف عربي/لاتيني، ويا سوابق «و ف ب ل ك» و«ال».
func w(list string) string {
	return `(?:^|[^\p{L}])(?:[وفبلك])?(?:ال|لل)?(?:` + list + `)`
}

// FineText النص (عنوان + محتوى) يفرض عقوبة فلوس؟ العنوان بيه «غرام» بأي صيغة = مرفوض.
func FineText(title, content string) bool {
	t, c := normAr(title), normAr(content)
	return strings.Contains(t, "غرام") || fineWords.MatchString(t) || fineWords.MatchString(c)
}

// normAr يشيل التشكيل والمد والحروف المخفية ويوحّد الألف والتاء المربوطة والياء — حتى الصياغة ما تعبر الفحص.
func normAr(s string) string {
	s = httpx.CleanName(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || r == '\u0640': // تشكيل ومد
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ة':
			r = 'ه'
		case r == 'ى':
			r = 'ي'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// SetActive ٢.٢ إطفاء/تشغيل فقرة أو مادة كاملة (مثل المادة السادسة المسودة) — بسبب.
func (s *Service) SetActive(ctx context.Context, by core.Actor, kind, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب السبب"}
	}
	q := `UPDATE regulation_clauses SET active = $2, updated_by = $3, updated_at = $4 WHERE id::text = $1 AND active <> $2`
	if kind == "article" {
		q = `UPDATE regulation_articles SET active = $2, updated_by = $3, updated_at = $4 WHERE no::text = $1 AND active <> $2`
	} else if kind != "clause" {
		return uerr{Msg: "مادة أو فقرة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, q, id, active, by.ID, s.now())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "مو موجود أو هو أصلاً بهالحالة"}
	}
	if err := noFines(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "regulation_" + kind, TargetID: id, Changes: map[string]any{"active": active}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

type Signer struct {
	Name       string     `json:"name"`
	AcceptedAt *time.Time `json:"acceptedAt"` // على النص الحالي — فاضي = بعد ما وافق
}

// Signers ٢.٣ منو وافق على النص الحالي ومنو بعد (الموظفين الفعّالين بلا المالك).
func (s *Service) Signers(ctx context.Context) ([]Signer, string, error) {
	act, err := text(ctx, s.DB, false)
	if err != nil {
		return nil, "", err
	}
	h := Hash(act)
	rows, err := s.DB.QueryContext(ctx, `SELECT a.display_name, r.accepted_at FROM accounts a LEFT JOIN regulation_acceptances r ON r.account_id = a.id AND r.hash = $1
		WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner ORDER BY r.accepted_at NULLS FIRST, a.display_name`, h)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []Signer{}
	for rows.Next() {
		var x Signer
		if err := rows.Scan(&x.Name, &x.AcceptedAt); err != nil {
			return nil, "", err
		}
		out = append(out, x)
	}
	return out, h, rows.Err()
}
