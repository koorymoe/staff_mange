// Package plansets — «سيت المخططات» (rules/PLAN-SETS.md): مخططات الشغلة مرتبة على أقسام الحزمة العشرة
// (معماري، إنشائي، كهرباء…)، كل مخطط ملف بنوعه، والحزمة تنطبع بهوية الشركة ويا عرض السعر المربوط.
// نقل «سيت المخططات» القديم ((ك) 11-10) للنظام الأحمر (مركز المشاريع) — 12-10.
package plansets

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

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

func record(ctx context.Context, tx *sql.Tx, by core.Actor, typ, id string, ch map[string]any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: typ, TargetID: id, Changes: ch, Reason: reason}))
}

// ── ١ السيت ──

type SetIn struct {
	Title       string `json:"title"`
	ProjectID   string `json:"projectId"`
	QuotationID string `json:"quotationId"`
	Site        string `json:"site"`
	Notes       string `json:"notes"`
}

func (s *Service) check(ctx context.Context, tx *sql.Tx, in *SetIn) (project, quote, site, notes any, err error) {
	in.Title, in.Site, in.Notes = strings.TrimSpace(in.Title), strings.TrimSpace(in.Site), strings.TrimSpace(in.Notes)
	if l := utf8.RuneCountInString(in.Title); l < 2 || l > 200 {
		return nil, nil, nil, nil, uerr{Msg: "اكتب عنوان السيت (مثلاً: بيت أبو أحمد — المنصور)"}
	}
	if utf8.RuneCountInString(in.Site) > 300 || utf8.RuneCountInString(in.Notes) > 2000 {
		return nil, nil, nil, nil, uerr{Msg: "الموقع أو الملاحظات طويلة"}
	}
	if in.ProjectID != "" {
		var ok bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id::text = $1 AND status IN ('active','hold'))`, in.ProjectID).Scan(&ok); err != nil {
			return
		}
		if !ok {
			return nil, nil, nil, nil, uerr{Msg: "المشروع مو موجود أو مسكّر"}
		}
		project = in.ProjectID
	}
	if in.QuotationID != "" {
		var ok bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM quotations WHERE id::text = $1 AND status NOT IN ('withdrawn','rejected'))`, in.QuotationID).Scan(&ok); err != nil {
			return
		}
		if !ok {
			return nil, nil, nil, nil, uerr{Msg: "عرض السعر مو موجود أو مسحوب/مرفوض"}
		}
		quote = in.QuotationID
	}
	if in.Site != "" {
		site = in.Site
	}
	if in.Notes != "" {
		notes = in.Notes
	}
	return
}

func (s *Service) Create(ctx context.Context, by core.Actor, in SetIn) (string, error) {
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		project, quote, site, notes, err := s.check(ctx, tx, &in)
		if err != nil {
			return err
		}
		var code string
		if err := tx.QueryRowContext(ctx, `INSERT INTO plan_sets (title, project_id, quotation_id, site, notes, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, code`,
			in.Title, project, quote, site, notes, by.ID, s.now()).Scan(&id, &code); err != nil {
			return err
		}
		return record(ctx, tx, by, "plan_set", id, map[string]any{"code": code, "title": in.Title, "project": in.ProjectID, "quotation": in.QuotationID}, "")
	})
	return id, err
}

// Update العنوان والربط والموقع والملاحظات (السيت المؤرشف ما يتعدل — trigger).
func (s *Service) Update(ctx context.Context, by core.Actor, id string, in SetIn) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		project, quote, site, notes, err := s.check(ctx, tx, &in)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE plan_sets SET title = $2, project_id = $3, quotation_id = $4, site = $5, notes = $6 WHERE id::text = $1 AND archived_at IS NULL`,
			id, in.Title, project, quote, site, notes)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNo
		}
		return record(ctx, tx, by, "plan_set", id, map[string]any{"title": in.Title, "project": in.ProjectID, "quotation": in.QuotationID}, "")
	})
}

// Archive ١.٣ أرشفة بسبب — ما ينحذف.
func (s *Service) Archive(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الأرشفة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE plan_sets SET archived_at = $2, archived_by = $3, archive_reason = $4 WHERE id::text = $1 AND archived_at IS NULL`, id, s.now(), by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNo
		}
		return record(ctx, tx, by, "plan_set", id, map[string]any{"archived": true}, reason)
	})
}

// ── ٢ المخططات ──

type FileIn struct {
	SetID, Type, Title, Scale, Name string
	Body                            io.Reader
}

func (s *Service) Upload(ctx context.Context, by core.Actor, in FileIn) (string, error) {
	tname, ok := typeName(in.Type)
	if !ok {
		return "", uerr{Msg: "نوع المخطط مو من الكتالوج"}
	}
	in.Title, in.Scale = strings.TrimSpace(in.Title), strings.TrimSpace(in.Scale)
	if in.Title == "" {
		in.Title = tname
	}
	if utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.Scale) > 30 {
		return "", uerr{Msg: "العنوان أو المقياس طويل"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var archived bool
		err := tx.QueryRowContext(ctx, `SELECT archived_at IS NOT NULL FROM plan_sets WHERE id::text = $1 FOR UPDATE`, in.SetID).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) || archived {
			return errNo
		}
		if err != nil {
			return err
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "plansets", Purpose: "plan_file", Action: ActManage, Name: in.Name, Body: in.Body, Kinds: files.ImagesPDFs, MaxBytes: 20 << 20})
		if err != nil {
			return err
		}
		var scale any
		if in.Scale != "" {
			scale = in.Scale
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO plan_files (set_id, type_code, title, scale, file_id, by_id, at) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			in.SetID, in.Type, in.Title, scale, ref.ID, by.ID, s.now()).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, "plan_file", id, map[string]any{"set": in.SetID, "type": in.Type, "title": in.Title}, "")
	})
	return id, err
}

// Remove المخطط يتشال بسبب ويبقى بالسجل.
func (s *Service) Remove(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب السبب"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE plan_files f SET removed_at = $2, removed_by = $3, remove_reason = $4
			FROM plan_sets t WHERE f.id::text = $1 AND f.removed_at IS NULL AND t.id = f.set_id AND t.archived_at IS NULL`, id, s.now(), by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNo
		}
		return record(ctx, tx, by, "plan_file", id, map[string]any{"removed": true}, reason)
	})
}
