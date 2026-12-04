// Package design — «صيت التصاميم» (rules/DESIGN-WORK.md — مسودة ت٥٩): تصاميم المشروع مقسّمة على تخصصات،
// كل تخصص إله مصمم وموعد، يرفع شغله (ملف أو رابط) ويرسله، ورئيس التصميم يعتمد أو يرجّع بملاحظة.
// المعتمد بموعده هو بند «الأقسام بموعدها» بتقييم مجموعة التصميم.
package design

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

type Discipline struct {
	Code string `json:"code"`
	Ar   string `json:"ar"`
	Icon string `json:"icon"`
}

// Disciplines ١.٢ التخصصات — نفس قائمة القديم (15).
var Disciplines = []Discipline{
	{"arch", "معماري", "🏛️"}, {"struct", "إنشائي", "🧱"}, {"topview", "مخطط علوي", "🗺️"}, {"view3d", "منظور 3D", "🧊"},
	{"interior", "ديكور داخلي", "🛋️"}, {"ceramic", "سيراميك", "🔲"}, {"windows", "شبابيك وأبواب", "🪟"}, {"electrical", "كهرباء", "⚡"},
	{"cameras", "كاميرات", "📹"}, {"network", "شبكات", "🌐"}, {"audio", "صوتيات", "🔊"}, {"fire", "إنذار حريق", "🔥"},
	{"smart", "سمارت هوم", "🏠"}, {"solar", "طاقة شمسية", "☀️"}, {"contracting", "مقاولات", "🏗️"},
}

func discipline(code string) (Discipline, bool) {
	for _, d := range Disciplines {
		if d.Code == code {
			return d, true
		}
	}
	return Discipline{}, false
}

var StatusAr = map[string]string{"todo": "ما بلش", "in_progress": "بالشغل", "review": "بالمراجعة", "approved": "معتمد", "returned": "راجع للتعديل"}

type Service struct {
	DB    *sql.DB
	Files *files.Service
	Now   func() time.Time
}

func New(db *sql.DB, fs *files.Service) *Service { return &Service{DB: db, Files: fs, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// holders حاملين الفعل اليوم (حسابات موظفين فعّالة).
func (s *Service) holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, clock.Day(s.now()), string(act))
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

func (s *Service) holds(ctx context.Context, tx *sql.Tx, acc string, act core.Action) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $3))`, acc, clock.Day(s.now()), string(act)).Scan(&ok)
	return ok, err
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string, high bool) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "design", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, typ, id string, ch map[string]any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: typ, TargetID: id, Changes: ch, Reason: reason}))
}

// ── ١ الصيت ──

type SetIn struct {
	Title       string   `json:"title"`
	ProjectID   string   `json:"projectId"`
	Notes       string   `json:"notes"`
	Disciplines []string `json:"disciplines"`
}

func (s *Service) CreateSet(ctx context.Context, by core.Actor, in SetIn) (string, error) {
	in.Title, in.Notes = strings.TrimSpace(in.Title), strings.TrimSpace(in.Notes)
	if l := utf8.RuneCountInString(in.Title); l < 2 || l > 200 {
		return "", uerr{Msg: "اكتب عنوان الصيت (مثلاً: بيت أبو أحمد — الطابق الأول)"}
	}
	if utf8.RuneCountInString(in.Notes) > 2000 {
		return "", uerr{Msg: "الملاحظات طويلة"}
	}
	if len(in.Disciplines) == 0 {
		return "", uerr{Msg: "اختار تخصص واحد على الأقل"}
	}
	seen := map[string]bool{}
	for _, c := range in.Disciplines {
		if _, ok := discipline(c); !ok || seen[c] {
			return "", uerr{Msg: "تخصص مو معروف أو مكرر: " + c}
		}
		seen[c] = true
	}
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var project, notes any
		if in.ProjectID != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id::text = $1 AND status IN ('active','hold'))`, in.ProjectID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return uerr{Msg: "المشروع مو موجود أو مسكّر"}
			}
			project = in.ProjectID
		}
		if in.Notes != "" {
			notes = in.Notes
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO design_sets (title, project_id, notes, created_by, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id, code`,
			in.Title, project, notes, by.ID, s.now()).Scan(&id, &code); err != nil {
			return err
		}
		for _, c := range in.Disciplines {
			if _, err := tx.ExecContext(ctx, `INSERT INTO design_sections (set_id, discipline) VALUES ($1, $2)`, id, c); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActManage, "design_set", id, map[string]any{"code": code, "disciplines": in.Disciplines}, "")
	})
	return id, err
}

// AddDiscipline ١.٢ تخصص جديد للصيت بعد ما انفتح.
func (s *Service) AddDiscipline(ctx context.Context, by core.Actor, setID, code string) error {
	if _, ok := discipline(code); !ok {
		return uerr{Msg: "تخصص مو معروف"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO design_sections (set_id, discipline) SELECT id, $2 FROM design_sets WHERE id::text = $1 AND archived_at IS NULL
			ON CONFLICT (set_id, discipline) DO NOTHING`, setID, code)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM design_sets WHERE id::text = $1 AND archived_at IS NULL)`, setID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return errNo
			}
			return uerr{Msg: "التخصص موجود بالصيت"}
		}
		return record(ctx, tx, by, ActManage, "design_set", setID, map[string]any{"addDiscipline": code}, "")
	})
}

// Archive ١.٣ الصيت يتأرشف بسبب (ما ينحذف) — يطلع من شغل المصممين.
func (s *Service) Archive(ctx context.Context, by core.Actor, setID, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الأرشفة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE design_sets SET archived_at = $2 WHERE id::text = $1 AND archived_at IS NULL`, setID, s.now())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNo
		}
		return record(ctx, tx, by, ActManage, "design_set", setID, map[string]any{"archived": true}, reason)
	})
}

// ── ٢ التخصص ──

type section struct {
	id, setID, discipline, status, title, code string
	assignee                                   sql.NullString
	archived                                   bool
}

func (s *Service) section(ctx context.Context, tx *sql.Tx, id string) (section, error) {
	var x section
	err := tx.QueryRowContext(ctx, `SELECT c.id, c.set_id, c.discipline, c.status, c.assignee_id, t.title, t.code, t.archived_at IS NOT NULL
		FROM design_sections c JOIN design_sets t ON t.id = c.set_id WHERE c.id::text = $1 FOR UPDATE OF c`, id).
		Scan(&x.id, &x.setID, &x.discipline, &x.status, &x.assignee, &x.title, &x.code, &x.archived)
	if errors.Is(err, sql.ErrNoRows) {
		return x, errNo
	}
	return x, err
}

func (x section) label() string {
	d, _ := discipline(x.discipline)
	return d.Icon + " " + d.Ar + " — " + x.title
}

type AssignIn struct {
	AssigneeID string `json:"assigneeId"`
	Due        string `json:"due"`
	Reason     string `json:"reason"`
}

// Assign ٢.١ المصمم والموعد. تبديل تكليف موجود يحتاج سبب (يأثر على التقييم).
func (s *Service) Assign(ctx context.Context, by core.Actor, id string, in AssignIn) error {
	due, err := clock.ParseDay(in.Due) // UTC مثل clock.Day (مراجعة: اليوم چان ينرفض)
	if err != nil {
		return uerr{Msg: "الموعد لازم تاريخ"}
	}
	if due.Before(clock.Day(s.now())) {
		return uerr{Msg: "الموعد لازم من اليوم وطالع"}
	}
	if due.After(clock.Day(s.now()).AddDate(1, 0, 0)) {
		return uerr{Msg: "الموعد أبعد من سنة"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	return s.tx(ctx, func(tx *sql.Tx) error {
		x, err := s.section(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.archived {
			return errNo
		}
		if x.status == "approved" || x.status == "review" {
			return uerr{Msg: "التخصص " + StatusAr[x.status] + " — ما يتبدّل تكليفه هسه"}
		}
		if x.assignee.Valid && utf8.RuneCountInString(in.Reason) < 3 {
			return uerr{Msg: "التخصص مكلّف من قبل — اكتب سبب التبديل"}
		}
		ok, err := s.holds(ctx, tx, in.AssigneeID, ActWork)
		if err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "هذا الشخص ما عنده صلاحية مصمم"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE design_sections SET assignee_id = $2, due_date = $3, overdue_sent = false WHERE id = $1`, x.id, in.AssigneeID, clock.Format(due)); err != nil {
			return err
		}
		if err := notify(ctx, tx, []string{in.AssigneeID}, "", "✏️ تكليف تصميم: "+x.label()+" · الموعد "+clock.Format(due), "/me/designs", "dsec:"+x.id+":assign:"+in.AssigneeID+":"+clock.Format(due), false); err != nil {
			return err
		}
		if x.assignee.Valid && x.assignee.String != in.AssigneeID {
			if err := notify(ctx, tx, []string{x.assignee.String}, "", "التخصص "+x.label()+" انتقل لغيرك", "/me/designs", "dsec:"+x.id+":moved:"+clock.Format(due), false); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActManage, "design_section", x.id, map[string]any{"assignee": in.AssigneeID, "due": clock.Format(due)}, in.Reason)
	})
}

// mine المصمم يشتغل على تخصصه هو بس، وبصيت مو مؤرشف (غيره = 404).
func (s *Service) mine(ctx context.Context, tx *sql.Tx, by core.Actor, id string) (section, error) {
	x, err := s.section(ctx, tx, id)
	if err != nil {
		return x, err
	}
	if x.archived || !x.assignee.Valid || x.assignee.String != by.ID {
		return x, errNo
	}
	return x, nil
}

func editable(x section) error {
	if x.status == "review" || x.status == "approved" {
		return uerr{Msg: "التخصص " + StatusAr[x.status] + " — ما يتعدل شغله هسه"}
	}
	return nil
}

func cleanTitle(t, fallback string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		t = fallback
	}
	if utf8.RuneCountInString(t) > 200 {
		return "", uerr{Msg: "العنوان طويل"}
	}
	return t, nil
}

func (s *Service) addFile(ctx context.Context, tx *sql.Tx, by core.Actor, x section, title string, fileID, link any) (string, error) {
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO design_files (section_id, title, file_id, url, by_id, at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		x.id, title, fileID, link, by.ID, s.now()).Scan(&id); err != nil {
		return "", err
	}
	if x.status == "todo" {
		if _, err := tx.ExecContext(ctx, `UPDATE design_sections SET status = 'in_progress' WHERE id = $1`, x.id); err != nil {
			return "", err
		}
	}
	return id, record(ctx, tx, by, ActWork, "design_section", x.id, map[string]any{"file": id}, "")
}

// AddLink ٢.٢ رابط https للشغل بالأداة الخارجية.
func (s *Service) AddLink(ctx context.Context, by core.Actor, id, title, link string) (string, error) {
	link = strings.TrimSpace(link)
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(link) > 2000 {
		return "", uerr{Msg: "الرابط لازم يبدي بـ https://"}
	}
	title, err = cleanTitle(title, u.Host)
	if err != nil {
		return "", err
	}
	var out string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		x, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		if err := editable(x); err != nil {
			return err
		}
		out, err = s.addFile(ctx, tx, by, x, title, nil, link)
		return err
	})
	return out, err
}

// Upload ٢.٢ ملف (صورة أو PDF) بخزن الملفات الخاص.
func (s *Service) Upload(ctx context.Context, by core.Actor, id, title, name string, body io.Reader) (string, error) {
	title, err := cleanTitle(title, name)
	if err != nil {
		return "", err
	}
	var out string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		x, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		if err := editable(x); err != nil {
			return err
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "design", Purpose: "design_file", Action: ActWork, Name: name, Body: body, Kinds: files.ImagesPDFs, MaxBytes: 20 << 20})
		if err != nil {
			return err
		}
		out, err = s.addFile(ctx, tx, by, x, title, ref.ID, nil)
		return err
	})
	return out, err
}

// RemoveFile ٢.٢ المصمم يشيل ملفه قبل الإرسال (بسبب) — يبقى بالسجل.
func (s *Service) RemoveFile(ctx context.Context, by core.Actor, fileID, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب السبب"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var sec, owner string
		var file sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT section_id, file_id, by_id FROM design_files WHERE id::text = $1 AND removed_at IS NULL FOR UPDATE`, fileID).Scan(&sec, &file, &owner)
		if errors.Is(err, sql.ErrNoRows) {
			return errNo
		}
		if err != nil {
			return err
		}
		x, err := s.mine(ctx, tx, by, sec)
		if err != nil {
			return err
		}
		if owner != by.ID {
			return uerr{Msg: "هذا الملف رفعه غيرك — تشيل ملفاتك إنت بس"}
		}
		if err := editable(x); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE design_files SET removed_at = $2, removed_by = $3 WHERE id::text = $1`, fileID, s.now(), by.ID); err != nil {
			return err
		}
		if file.Valid {
			if err := s.Files.Deactivate(ctx, tx, by, ActWork, file.String, "design", reason); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActWork, "design_file", fileID, map[string]any{"removed": true}, reason)
	})
}

// Submit ٢.٣ يرسل للمراجعة — لازم ملف أو رابط واحد على الأقل. رؤساء التصميم يتبلّغون.
func (s *Service) Submit(ctx context.Context, by core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		x, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		if err := editable(x); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM design_files WHERE section_id = $1 AND removed_at IS NULL`, x.id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return uerr{Msg: "ارفع ملف أو رابط الشغل أول"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE design_sections SET status = 'review', submitted_at = $2 WHERE id = $1`, x.id, s.now()); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActReview)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, to, by.ID, "🔍 تصميم للمراجعة: "+x.label(), "/admin/design-review", fmt.Sprintf("dsec:%s:submit:%d", x.id, s.now().Unix()), false); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWork, "design_section", x.id, map[string]any{"status": "review"}, "")
	})
}

// Review ٢.٤ يعتمد (من المراجعة بس) أو يرجّع بملاحظة (حتى بعد الاعتماد). ما يراجع شغله هو.
func (s *Service) Review(ctx context.Context, by core.Actor, id, decision, note string) error {
	note = strings.TrimSpace(note)
	if decision != "approve" && decision != "return" {
		return uerr{Msg: "القرار: اعتماد أو إرجاع"}
	}
	if decision == "return" && utf8.RuneCountInString(note) < 5 {
		return uerr{Msg: "اكتب ملاحظة الإرجاع (شنو يتعدل) — 5 أحرف على الأقل"}
	}
	if utf8.RuneCountInString(note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		x, err := s.section(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.archived {
			return errNo
		}
		var own bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM design_files WHERE section_id = $1 AND removed_at IS NULL AND by_id = $2)`, x.id, by.ID).Scan(&own); err != nil {
			return err
		}
		if (x.assignee.Valid && x.assignee.String == by.ID) || own {
			return uerr{Msg: "ما تراجع شغلك إنت — غيرك يراجعه"}
		}
		status := "approved"
		if decision == "return" {
			status = "returned"
			if x.status != "review" && x.status != "approved" {
				return uerr{Msg: "التخصص " + StatusAr[x.status] + " — الإرجاع للمرسل أو المعتمد بس"}
			}
		} else if x.status != "review" {
			return uerr{Msg: "التخصص " + StatusAr[x.status] + " — الاعتماد للي بالمراجعة بس"}
		}
		var n any
		if note != "" {
			n = note
		}
		if _, err := tx.ExecContext(ctx, `UPDATE design_sections SET status = $2, review_note = $3, reviewed_by = $4, reviewed_at = $5 WHERE id = $1`, x.id, status, n, by.ID, s.now()); err != nil {
			return err
		}
		if x.assignee.Valid {
			msg := "✅ انعتمد: " + x.label()
			if status == "returned" {
				msg = "↩️ رجع للتعديل: " + x.label() + " — " + note
			}
			if err := notify(ctx, tx, []string{x.assignee.String}, "", msg, "/me/designs", fmt.Sprintf("dsec:%s:%s:%d", x.id, status, s.now().Unix()), status == "returned"); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActReview, "design_section", x.id, map[string]any{"status": status}, note)
	})
}

// Sweep ٢.٥ فات الموعد وما انرسل ← تنبيه للمصمم ومسؤولي الصيت (مرة لكل موعد).
func (s *Service) Sweep(ctx context.Context) (int, error) {
	var n int
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `UPDATE design_sections c SET overdue_sent = true FROM design_sets t, accounts a
			WHERE t.id = c.set_id AND a.id = c.assignee_id AND t.archived_at IS NULL AND c.status IN ('todo','in_progress','returned')
			AND c.due_date < $1 AND NOT c.overdue_sent RETURNING c.id, c.discipline, t.title, a.id, a.display_name, c.due_date`, clock.Day(s.now()))
		if err != nil {
			return err
		}
		type late struct{ id, disc, title, acc, name, due string }
		var list []late
		for rows.Next() {
			var l late
			var due time.Time
			if err := rows.Scan(&l.id, &l.disc, &l.title, &l.acc, &l.name, &due); err != nil {
				rows.Close()
				return err
			}
			l.due = due.Format("2006-01-02")
			list = append(list, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(list) == 0 {
			return nil
		}
		managers, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		for _, l := range list {
			x := section{discipline: l.disc, title: l.title}
			if err := notify(ctx, tx, []string{l.acc}, "", "⏰ فات موعد تصميمك: "+x.label()+" (كان "+l.due+")", "/me/designs", "dsec:"+l.id+":late:"+l.due, true); err != nil {
				return err
			}
			if err := notify(ctx, tx, managers, l.acc, "⏰ "+l.name+" فاته موعد: "+x.label(), "/admin/design", "dsec:"+l.id+":late:"+l.due, false); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

// ── القراءة ──

type File struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	URL         *string   `json:"url"`
	FileID      *string   `json:"fileId"`
	ContentType *string   `json:"contentType"`
	By          string    `json:"by"`
	At          time.Time `json:"at"`
}

type Section struct {
	ID          string     `json:"id"`
	SetID       string     `json:"setId"`
	SetCode     string     `json:"setCode"`
	SetTitle    string     `json:"setTitle"`
	Project     *string    `json:"project"`
	Discipline  string     `json:"discipline"`
	Label       string     `json:"label"` // الأيقونة واسم التخصص
	Status      string     `json:"status"`
	AssigneeID  *string    `json:"assigneeId"`
	Assignee    *string    `json:"assignee"`
	Due         *string    `json:"due"`
	Overdue     bool       `json:"overdue"`
	SubmittedAt *time.Time `json:"submittedAt"`
	ReviewNote  *string    `json:"reviewNote"`
	Reviewer    *string    `json:"reviewer"`
	ReviewedAt  *time.Time `json:"reviewedAt"`
	Files       []File     `json:"files"`
}

func (s *Service) sections(ctx context.Context, where string, args ...any) ([]Section, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, t.id, t.code, t.title, p.code || ' · ' || p.name_ar, c.discipline, c.status, c.assignee_id, a.display_name,
			to_char(c.due_date, 'YYYY-MM-DD'), COALESCE(c.due_date < `+todaySQL+` AND c.status IN ('todo','in_progress','returned'), false), c.submitted_at, c.review_note, r.display_name, c.reviewed_at
		FROM design_sections c JOIN design_sets t ON t.id = c.set_id LEFT JOIN projects p ON p.id = t.project_id
		LEFT JOIN accounts a ON a.id = c.assignee_id LEFT JOIN accounts r ON r.id = c.reviewed_by
		WHERE `+where+` ORDER BY t.created_at DESC, c.due_date NULLS LAST, c.discipline LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	out := []Section{}
	idx := map[string]int{}
	var ids []string
	for rows.Next() {
		var x Section
		if err := rows.Scan(&x.ID, &x.SetID, &x.SetCode, &x.SetTitle, &x.Project, &x.Discipline, &x.Status, &x.AssigneeID, &x.Assignee, &x.Due, &x.Overdue, &x.SubmittedAt, &x.ReviewNote, &x.Reviewer, &x.ReviewedAt); err != nil {
			rows.Close()
			return nil, err
		}
		x.Files = []File{}
		d, _ := discipline(x.Discipline)
		x.Label = d.Icon + " " + d.Ar
		idx[x.ID] = len(out)
		ids = append(ids, x.ID)
		out = append(out, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	fr, err := s.DB.QueryContext(ctx, `SELECT d.section_id, d.id, d.title, d.url, d.file_id, f.content_type, a.display_name, d.at FROM design_files d
		JOIN accounts a ON a.id = d.by_id LEFT JOIN files f ON f.id = d.file_id WHERE d.removed_at IS NULL AND d.section_id::text = ANY($1) ORDER BY d.at`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer fr.Close()
	for fr.Next() {
		var sec string
		var f File
		if err := fr.Scan(&sec, &f.ID, &f.Title, &f.URL, &f.FileID, &f.ContentType, &f.By, &f.At); err != nil {
			return nil, err
		}
		out[idx[sec]].Files = append(out[idx[sec]].Files, f)
	}
	return out, fr.Err()
}

const todaySQL = `(now() AT TIME ZONE 'Asia/Baghdad')::date`

// Mine ٢ تخصصاتي (بصيتات مو مؤرشفة).
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Section, error) {
	return s.sections(ctx, `c.assignee_id = $1 AND t.archived_at IS NULL AND (c.status <> 'approved' OR c.reviewed_at > now() - interval '30 days')`, by.ID)
}

// ForReview ٢.٤ اللي بالمراجعة، واللي انحسم آخر 14 يوم.
func (s *Service) ForReview(ctx context.Context) ([]Section, error) {
	return s.sections(ctx, `t.archived_at IS NULL AND (c.status = 'review' OR (c.status IN ('approved','returned') AND c.reviewed_at > now() - interval '14 days'))`)
}

type Set struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Title     string    `json:"title"`
	ProjectID *string   `json:"projectId"`
	Project   *string   `json:"project"`
	Customer  *string   `json:"customer"`
	Notes     *string   `json:"notes"`
	By        string    `json:"by"`
	CreatedAt time.Time `json:"createdAt"`
	Archived  bool      `json:"archived"`
	Total     int       `json:"total"`
	Approved  int       `json:"approved"`
	Review    int       `json:"review"`
	Late      int       `json:"late"`
	Sections  []Section `json:"sections,omitempty"`
}

func (s *Service) sets(ctx context.Context, where string, args ...any) ([]Set, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.code, t.title, t.project_id, p.code || ' · ' || p.name_ar, cu.name, t.notes, a.display_name, t.created_at, t.archived_at IS NOT NULL,
			(SELECT count(*) FROM design_sections c WHERE c.set_id = t.id),
			(SELECT count(*) FROM design_sections c WHERE c.set_id = t.id AND c.status = 'approved'),
			(SELECT count(*) FROM design_sections c WHERE c.set_id = t.id AND c.status = 'review'),
			(SELECT count(*) FROM design_sections c WHERE c.set_id = t.id AND c.status IN ('todo','in_progress','returned') AND c.due_date < `+todaySQL+`)
		FROM design_sets t JOIN accounts a ON a.id = t.created_by LEFT JOIN projects p ON p.id = t.project_id LEFT JOIN customers cu ON cu.id = p.customer_id
		WHERE `+where+` ORDER BY t.archived_at IS NOT NULL, t.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Set{}
	for rows.Next() {
		var x Set
		if err := rows.Scan(&x.ID, &x.Code, &x.Title, &x.ProjectID, &x.Project, &x.Customer, &x.Notes, &x.By, &x.CreatedAt, &x.Archived, &x.Total, &x.Approved, &x.Review, &x.Late); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Sets ١ الصيتات: الفعّالة، والمؤرشفة إذا انطلبت.
func (s *Service) Sets(ctx context.Context, archived bool) ([]Set, error) {
	if archived {
		return s.sets(ctx, `t.archived_at IS NOT NULL`)
	}
	return s.sets(ctx, `t.archived_at IS NULL`)
}

func (s *Service) Set(ctx context.Context, id string) (Set, error) {
	l, err := s.sets(ctx, `t.id::text = $1`, id)
	if err != nil {
		return Set{}, err
	}
	if len(l) == 0 {
		return Set{}, errNo
	}
	x := l[0]
	x.Sections, err = s.sections(ctx, `t.id::text = $1`, id)
	return x, err
}

type Opt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Options الخيارات: التخصصات، المصممين (حاملين design.work اليوم)، والمشاريع الفعّالة.
func (s *Service) Options(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"disciplines": Disciplines}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		q := func(key, query string, args ...any) error {
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			l := []Opt{}
			for rows.Next() {
				var o Opt
				if err := rows.Scan(&o.ID, &o.Label); err != nil {
					return err
				}
				l = append(l, o)
			}
			out[key] = l
			return rows.Err()
		}
		if err := q("designers", `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND a.active
			AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.display_name`, clock.Day(s.now()), string(ActWork)); err != nil {
			return err
		}
		return q("projects", `SELECT p.id, p.code || ' · ' || p.name_ar || ' — ' || cu.name FROM projects p JOIN customers cu ON cu.id = p.customer_id
			WHERE p.status IN ('active','hold') ORDER BY p.created_at DESC LIMIT 300`)
	})
	return out, err
}

// FileFor يرجع ملف الخزن — للمسؤول والمراجع أي ملف بالصيت، وللمصمم ملفات تخصصه بس.
func (s *Service) FileFor(ctx context.Context, by core.Actor, id string, all bool) (string, error) {
	var file string
	var assignee sql.NullString
	var archived bool
	err := s.DB.QueryRowContext(ctx, `SELECT d.file_id, c.assignee_id, t.archived_at IS NOT NULL FROM design_files d JOIN design_sections c ON c.id = d.section_id
		JOIN design_sets t ON t.id = c.set_id WHERE d.id::text = $1 AND d.removed_at IS NULL AND d.file_id IS NOT NULL`, id).Scan(&file, &assignee, &archived)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !all && (assignee.String != by.ID || archived)) {
		return "", errNo
	}
	return file, err
}
