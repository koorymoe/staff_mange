// Package files — مرفقات بخزن خاص. خدمة بس: كل تطبيق يحفظ ويقدّم ملفاته بمساره وصلاحيته.
package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// Kind نوع ملف مسموح — يتعرف من أول البايتات، مو من الاسم.
type Kind string

const (
	JPEG Kind = "image/jpeg"
	PNG  Kind = "image/png"
	WebP Kind = "image/webp"
	PDF  Kind = "application/pdf"
)

var (
	Images     = []Kind{JPEG, PNG, WebP}
	Documents  = []Kind{PDF}
	ImagesPDFs = []Kind{JPEG, PNG, WebP, PDF}
)

const (
	DefaultMax = 10 << 20
	HardMax    = 50 << 20
)

// Upload طلب حفظ من تطبيق.
type Upload struct {
	App      string      // صاحب الملف (اسم التطبيق)
	Purpose  string      // غرضه بالتطبيق (photo، invoice…)
	Action   core.Action // فعل التطبيق اللي رفع (للتدقيق)
	Name     string      // الاسم الأصلي (للعرض بس)
	Body     io.Reader
	Kinds    []Kind // المسموح
	MaxBytes int64  // 0 = DefaultMax
}

type Ref struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

type Service struct {
	DB  *sql.DB
	Dir string
}

func New(db *sql.DB, dir string) *Service {
	if dir == "" {
		dir = "./data/files"
	}
	return &Service{DB: db, Dir: dir}
}

type uerr = httpx.UserError

var (
	codeRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)
	errNoFile = httpx.NotFound{Msg: "الملف مو موجود"}
)

func detect(head []byte) Kind {
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return JPEG
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return PNG
	case len(head) >= 12 && bytes.HasPrefix(head, []byte("RIFF")) && string(head[8:12]) == "WEBP":
		return WebP
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return PDF
	}
	return ""
}

func (s *Service) path(sha string) string { return filepath.Join(s.Dir, sha[:2], sha[2:4], sha) }

func cleanName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if r < 32 || r == '"' || r == '/' || r == 0x7f {
			return -1
		}
		return r
	}, n)
	if n == "." || n == "" {
		n = "ملف"
	}
	for utf8.RuneCountInString(n) > 200 {
		r := []rune(n)
		n = string(r[len(r)-200:])
	}
	return n
}

// Save يحفظ المحتوى بالقرص (باسم بصمته) ويكتب السجل والتدقيق **بمعاملة اللي يناديه** (x).
func (s *Service) Save(ctx context.Context, x audit.Execer, by core.Actor, in Upload) (Ref, error) {
	if !codeRe.MatchString(in.App) || !codeRe.MatchString(in.Purpose) || in.Action == "" || in.Body == nil || len(in.Kinds) == 0 {
		return Ref{}, errors.New("files: طلب حفظ ناقص")
	}
	max := in.MaxBytes
	if max <= 0 {
		max = DefaultMax
	}
	if max > HardMax {
		max = HardMax
	}
	if err := os.MkdirAll(s.Dir, 0o750); err != nil {
		return Ref{}, err
	}
	tmp, err := os.CreateTemp(s.Dir, ".up-*")
	if err != nil {
		return Ref{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	head := make([]byte, 0, 16)
	n, err := io.Copy(io.MultiWriter(tmp, h, &headWriter{&head}), io.LimitReader(in.Body, max+1))
	if err != nil {
		return Ref{}, err
	}
	if n == 0 {
		return Ref{}, uerr{Msg: "الملف فاضي"}
	}
	if n > max {
		return Ref{}, uerr{Msg: fmt.Sprintf("الملف أكبر من %d ميغا", max>>20)}
	}
	kind := detect(head)
	ok := false
	for _, k := range in.Kinds {
		ok = ok || (k == kind && kind != "")
	}
	if !ok {
		return Ref{}, uerr{Msg: "نوع الملف مو مسموح هنا"}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	dst := s.path(sum)
	if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return Ref{}, err
		}
		if err := tmp.Sync(); err != nil {
			return Ref{}, err
		}
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return Ref{}, err
		}
	}
	ref := Ref{Name: cleanName(in.Name), ContentType: string(kind), Size: n, SHA256: sum}
	q, ok2 := x.(interface {
		QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	})
	if !ok2 {
		return Ref{}, errors.New("files: Save يحتاج *sql.Tx أو *sql.DB")
	}
	if err := q.QueryRowContext(ctx, `INSERT INTO files (app, purpose, original_name, content_type, size_bytes, sha256, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, in.App, in.Purpose, ref.Name, ref.ContentType, n, sum, by.ID).Scan(&ref.ID); err != nil {
		return Ref{}, err
	}
	err = audit.Record(ctx, x, audit.FromActor(by, audit.Entry{Action: in.Action, TargetType: "file", TargetID: ref.ID,
		Changes: map[string]any{"app": in.App, "purpose": in.Purpose, "name": ref.Name, "type": ref.ContentType, "size": n, "sha256": sum}}))
	return ref, err
}

type headWriter struct{ b *[]byte }

func (w *headWriter) Write(p []byte) (int, error) {
	if room := 16 - len(*w.b); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		*w.b = append(*w.b, p[:room]...)
	}
	return len(p), nil
}

// Info بيانات الملف — بس إذا للتطبيق نفسه وفعال.
func (s *Service) Info(ctx context.Context, id, app string) (Ref, error) {
	var r Ref
	var owner string
	err := s.DB.QueryRowContext(ctx, `SELECT id, original_name, content_type, size_bytes, sha256, app FROM files WHERE id::text = $1 AND active`, id).
		Scan(&r.ID, &r.Name, &r.ContentType, &r.Size, &r.SHA256, &owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner != app) {
		return Ref{}, errNoFile
	}
	return r, err
}

// Open يفتح المحتوى ويتأكد إن بصمته ما تغيّرت بالقرص.
func (s *Service) Open(ctx context.Context, id, app string) (Ref, []byte, error) {
	r, err := s.Info(ctx, id, app)
	if err != nil {
		return Ref{}, nil, err
	}
	b, err := os.ReadFile(s.path(r.SHA256))
	if err != nil {
		return Ref{}, nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != r.SHA256 {
		return Ref{}, nil, fmt.Errorf("files: بصمة %s ما تطابق القرص — عبث أو تلف", r.ID)
	}
	return r, b, nil
}

// Serve يقدّم الملف — **بعد** ما التطبيق فحص الصلاحية والنطاق بمساره.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, id, app string) {
	ref, b, err := s.Open(r.Context(), id, app)
	if err != nil {
		httpx.Fail(w, err)
		return
	}
	w.Header().Set("Content-Type", ref.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'") // مراجعة 12-04: الـPDF ينعرض بلا سكربتات على نطاقنا
	w.Header().Set("Cache-Control", "private, no-store")
	disp := "inline"
	if r.URL.Query().Get("download") == "1" {
		disp = "attachment"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename*=UTF-8''%s`, disp, urlEscape(ref.Name)))
	w.WriteHeader(200)
	w.Write(b)
}

func urlEscape(s string) string {
	var sb strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.IndexByte("-._~", c) >= 0 {
			sb.WriteByte(c)
		} else {
			fmt.Fprintf(&sb, "%%%02X", c)
		}
	}
	return sb.String()
}

// Deactivate يوقف ملف (بسبب) **بمعاملة اللي يناديه** — يبقى بالسجل، وما ينفتح بعد.
func (s *Service) Deactivate(ctx context.Context, x audit.Execer, by core.Actor, action core.Action, id, app, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	res, err := x.ExecContext(ctx, `UPDATE files SET active = false, deactivated_at = now(), deactivated_by = $3, reason = $4
		WHERE id::text = $1 AND app = $2 AND active`, id, app, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNoFile
	}
	return audit.Record(ctx, x, audit.FromActor(by, audit.Entry{Action: action, TargetType: "file", TargetID: id, Reason: reason,
		Changes: map[string]any{"active": false}}))
}
