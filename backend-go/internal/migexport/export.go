// Package migexport يصدّر بيانات النظام القديم ملفات CSV للنقل للنظام الجديد (v2)
// — عقد v2:docs/MIGRATION-CSV.md (طلب دازاي 12-06: «تصدير اكسلات لكل البيانات…
// بدل ما اسوي باكاب»).
//
// القواعد: قراءة بس (معاملة وحدة REPEATABLE READ READ ONLY = لقطة وحدة لكل
// الملفات)، بث مباشر (ماكو ملف كامل بالذاكرة)، ملفات الرواتب للمالك بس،
// وماكو أي نداء لخدمة خارجية (صور الموظفين وأسماؤهم ورواتبهم تبقى عدنا).
package migexport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/storage"
)

const FormatVersion = 1

// ErrUnknownFile ملف مو بالعقد.
var ErrUnknownFile = errors.New("ملف غير معروف")

// ErrSalaryFile ملف رواتب بلا إذن رواتب (المعالج يرجّع 404).
var ErrSalaryFile = errors.New("ملف رواتب")

var bom = []byte{0xEF, 0xBB, 0xBF}

type Exporter struct {
	DB    *sqlx.DB
	Store storage.Store // ممكن nil (الاختبار): الصور تطلع missing
}

// Options منو طالب وشنو يطلع.
type Options struct {
	Salaries bool // ملفات الرواتب (المعالج يتأكد إن الطالب المالك)
	Binaries bool // الصور والملفات داخل الـZIP
	ByID     string
}

// FileEntry سطر ملف بـmanifest.
type FileEntry struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	Rows         int    `json:"rows"`
	Live         *int   `json:"live,omitempty"`
	History      *int   `json:"history,omitempty"`
	SHA256       string `json:"sha256"`
	Bytes        int64  `json:"bytes"`
	RoundedMoney int    `json:"rounded_money"`
	Salary       bool   `json:"salary,omitempty"`
}

type MissingBinary struct {
	FileOldID string `json:"file_old_id"`
	Reason    string `json:"reason"`
}

type Manifest struct {
	Format        string `json:"format"`
	FormatVersion int    `json:"format_version"`
	ExportedAt    string `json:"exported_at"`
	ExportedBy    struct {
		OldID string `json:"old_id"`
		Name  string `json:"name"`
	} `json:"exported_by"`
	Source struct {
		System            string `json:"system"`
		GitCommit         string `json:"git_commit"`
		SchemaVersion     string `json:"schema_version"`
		DBTimezoneAssumed string `json:"db_timezone_assumed"`
	} `json:"source"`
	Cutover struct {
		AsOf              string `json:"as_of"`
		AttendanceFrom    string `json:"attendance_from"`
		EvalMonth         string `json:"eval_month"`
		DoneUnauditedDays int    `json:"done_unaudited_days"`
	} `json:"cutover"`
	IncludesSalaries bool        `json:"includes_salaries"`
	IncludesBinaries bool        `json:"includes_binaries"`
	Preview          bool        `json:"preview,omitempty"`
	Files            []FileEntry `json:"files"`
	Binaries         struct {
		Count   int             `json:"count"`
		Bytes   int64           `json:"bytes"`
		Missing []MissingBinary `json:"missing"`
	} `json:"binaries"`
	Checks map[string]any `json:"checks"`
}

// ── اللقطة ──

const doneUnauditedDays = 90

type params struct {
	asOf                         time.Time
	today, attFrom, evalMonth    time.Time
	evalNext, yearStart, yearEnd time.Time
	doneCutoff                   time.Time
}

func newParams(asOf time.Time) params {
	l := asOf.In(baghdad)
	day := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, time.UTC)
	return params{
		asOf:       asOf,
		today:      day,
		attFrom:    month.AddDate(0, -2, 0),
		evalMonth:  month,
		evalNext:   month.AddDate(0, 1, 0),
		yearStart:  time.Date(l.Year(), 1, 1, 0, 0, 0, 0, time.UTC),
		yearEnd:    time.Date(l.Year(), 12, 31, 0, 0, 0, 0, time.UTC),
		doneCutoff: asOf.AddDate(0, 0, -doneUnauditedDays),
	}
}

func dlit(t time.Time) string { return "DATE '" + t.Format("2006-01-02") + "'" }
func tlit(t time.Time) string {
	return "TIMESTAMPTZ '" + t.UTC().Format("2006-01-02 15:04:05.999999") + "+00'"
}

func (p params) expand(q string) string {
	return strings.NewReplacer(
		"{AS_OF}", tlit(p.asOf),
		"{DONE_CUTOFF}", tlit(p.doneCutoff),
		"{TODAY}", dlit(p.today),
		"{ATT_FROM}", dlit(p.attFrom),
		"{EVAL_MONTH}", dlit(p.evalMonth),
		"{EVAL_NEXT}", dlit(p.evalNext),
		"{YEAR_START}", dlit(p.yearStart),
		"{YEAR_END}", dlit(p.yearEnd),
		"{YEAR}", strconv.Itoa(p.yearStart.Year()),
	).Replace(q)
}

type snapshot struct {
	tx *sqlx.Tx
	p  params
}

func (e *Exporter) begin(ctx context.Context) (*snapshot, error) {
	tx, err := e.DB.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	// كل أوقات القديم بلا منطقة = UTC؛ والتصدير الكبير ياخذ وقت
	for _, s := range []string{`SET LOCAL TIME ZONE 'UTC'`, `SET LOCAL statement_timeout = '30min'`} {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	var now time.Time
	if err := tx.GetContext(ctx, &now, `SELECT now()`); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return &snapshot{tx: tx, p: newParams(now)}, nil
}

// ── ملف CSV واحد ──

type hashCounter struct {
	w io.Writer
	h hashWriter
	n int64
}

type hashWriter interface {
	io.Writer
	Sum([]byte) []byte
}

func newHashCounter(w io.Writer) *hashCounter { return &hashCounter{w: w, h: sha256.New()} }

func (c *hashCounter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.h.Write(b[:n])
	c.n += int64(n)
	return n, err
}

func (c *hashCounter) entry(name, title string) FileEntry {
	return FileEntry{Name: name, Title: title, SHA256: hex.EncodeToString(c.h.Sum(nil)), Bytes: c.n}
}

func header(cs []column) []string {
	h := make([]string, len(cs))
	for i, c := range cs {
		h[i] = c.Key
	}
	return h
}

func (s *snapshot) writeSpec(ctx context.Context, w io.Writer, f fileSpec) (FileEntry, error) {
	// الاستعلام قبل أول بايت: إذا فشل، المعالج بعده يگدر يرجّع خطأ JSON
	rows, err := s.tx.QueryContext(ctx, s.p.expand(f.SQL))
	if err != nil {
		return FileEntry{}, fmt.Errorf("%s: %w", f.Name(), err)
	}
	defer rows.Close()
	got, _ := rows.Columns()
	if len(got) != len(f.Cols) {
		return FileEntry{}, fmt.Errorf("%s: الاستعلام يُرجع %d عموداً والعقد %d", f.Name(), len(got), len(f.Cols))
	}
	hc := newHashCounter(w)
	if _, err := hc.Write(bom); err != nil {
		return FileEntry{}, err
	}
	cw := csv.NewWriter(hc)
	cw.UseCRLF = true
	if err := cw.Write(header(f.Cols)); err != nil {
		return FileEntry{}, err
	}
	scopeIdx := -1
	for i, c := range f.Cols {
		if c.Key == "scope" {
			scopeIdx = i
		}
	}
	vals := make([]any, len(f.Cols))
	ptrs := make([]any, len(f.Cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	rec := make([]string, len(f.Cols))
	n, live, hist, rounded := 0, 0, 0, 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return FileEntry{}, fmt.Errorf("%s: %w", f.Name(), err)
		}
		for i, c := range f.Cols {
			v, r, err := formatValue(c.Kind, vals[i])
			if err != nil {
				return FileEntry{}, fmt.Errorf("%s عمود %s: %w", f.Name(), c.Key, err)
			}
			if r {
				rounded++
			}
			// (ل) 12-07: kDate هم — عمود تاريخ مخزون نص بالقديم يطلع أول 10 حروف مثل ما هي (ممكن «=cmd|…»)؛
			// التاريخ الصحيح يبدي برقم فما يتأثر.
			if c.Kind == kText || c.Kind == kJSON || c.Kind == kDate {
				v = csvSafe(v)
			}
			rec[i] = v
		}
		if scopeIdx >= 0 {
			if rec[scopeIdx] == "live" {
				live++
			} else {
				hist++
			}
		}
		if err := cw.Write(rec); err != nil {
			return FileEntry{}, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return FileEntry{}, fmt.Errorf("%s: %w", f.Name(), err)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return FileEntry{}, err
	}
	fe := hc.entry(f.Name(), f.Title)
	fe.Rows, fe.RoundedMoney, fe.Salary = n, rounded, f.Salary
	if scopeIdx >= 0 {
		fe.Live, fe.History = &live, &hist
	}
	return fe, nil
}

// ── الملفات الثنائية (القسم ٤) ──

var unsafeID = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func safeID(s string) string { return unsafeID.ReplaceAllString(s, "_") }

func extFor(ct string) string {
	switch ct {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "application/pdf":
		return ".pdf"
	case "image/heic":
		return ".heic"
	case "image/gif":
		return ".gif"
	}
	if exts, err := mime.ExtensionsByType(ct); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

type binRef struct {
	oldID, ownerTable, ownerOldID, folder, value, contentType, originalName, byOldID string
	takenAt                                                                          any
}

// load يجيب بايتات الملف: data URL أو base64 خام بالقاعدة، أو مفتاح/رابط بالتخزين.
func (e *Exporter) load(ctx context.Context, value string) (data []byte, ct, source string, err error) {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "data:") {
		data, ct, err = storage.DecodeDataURL(v)
		return data, ct, "base64", err
	}
	key := v
	if i := strings.Index(v, "/api/files/"); i >= 0 {
		key = v[i+len("/api/files/"):]
		if q := strings.IndexAny(key, "?#"); q >= 0 {
			key = key[:q]
		}
	} else if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return nil, "", "", errors.New("رابط خارجي — ليس في تخزيننا")
	} else if len(v) > 256 && !strings.ContainsAny(v, " \n") {
		// base64 خام بلا «data:»
		if b, derr := base64.StdEncoding.DecodeString(v); derr == nil && len(b) > 0 {
			return b, "", "base64", nil
		}
	}
	if e.Store == nil {
		return nil, "", "", errors.New("التخزين غير مضبوط")
	}
	source = "local"
	if strings.HasPrefix(e.Store.Kind(), "R2") {
		source = "r2"
	}
	data, ct, err = e.Store.Get(ctx, key)
	if err != nil {
		return nil, "", source, errors.New("لم يوجد في التخزين")
	}
	return data, ct, source, nil
}

type binarySink func(path string, data []byte) error

// writeFilesIndex ملف 00: يقرا كل ملف، يحسب حجمه وبصمته، ويسلّمه للـsink (الـZIP).
// sink = nil (ملف 00 لحاله): نحسب البصمات بس.
func (s *snapshot) writeFilesIndex(ctx context.Context, e *Exporter, sink binarySink, m *Manifest) ([]byte, FileEntry, error) {
	rows, err := s.tx.QueryxContext(ctx, fileRefsSQL)
	if err != nil {
		return nil, FileEntry{}, fmt.Errorf("00_files: %w", err)
	}
	var recs [][]string
	usedPath := map[string]bool{}
	for rows.Next() {
		var r binRef
		var ct, on, by sql.NullString
		if err := rows.Scan(&r.oldID, &r.ownerTable, &r.ownerOldID, &r.folder, &r.value, &ct, &on, &r.takenAt, &by); err != nil {
			rows.Close()
			return nil, FileEntry{}, fmt.Errorf("00_files: %w", err)
		}
		r.contentType, r.originalName, r.byOldID = ct.String, on.String, by.String
		data, gotCT, source, lerr := e.load(ctx, r.value)
		r.value = "" // ما نحتفظ بالـbase64 بالذاكرة
		missing := lerr != nil || len(data) == 0
		if sniff := storage.SniffContentType(data); sniff != "" {
			gotCT = sniff
		} else if gotCT == "" || gotCT == "application/octet-stream" {
			gotCT = r.contentType
		}
		if gotCT == "" {
			gotCT = "application/octet-stream"
		}
		ext := extFor(gotCT)
		zipPath := "files/" + r.folder + "/" + safeID(r.oldID) + ext
		if usedPath[zipPath] { // معرّفين بحروف غير لاتينية يصيرون نفس الاسم بعد التنظيف
			h := sha256.Sum256([]byte(r.oldID))
			zipPath = "files/" + r.folder + "/" + safeID(r.oldID) + "-" + hex.EncodeToString(h[:4]) + ext
		}
		usedPath[zipPath] = true
		name := r.originalName
		if name == "" {
			name = safeID(r.oldID) + ext
		}
		size, sum := "", ""
		if missing {
			reason := "لم يوجد في التخزين"
			if lerr != nil {
				reason = lerr.Error()
			}
			if source == "" {
				source = "local"
			}
			m.Binaries.Missing = append(m.Binaries.Missing, MissingBinary{FileOldID: r.oldID, Reason: reason})
		} else {
			h := sha256.Sum256(data)
			size, sum = strconv.Itoa(len(data)), hex.EncodeToString(h[:])
			m.Binaries.Count++
			m.Binaries.Bytes += int64(len(data))
			if sink != nil {
				if err := sink(zipPath, data); err != nil {
					rows.Close()
					return nil, FileEntry{}, err
				}
			}
		}
		taken, _, _ := formatValue(kTS, r.takenAt)
		recs = append(recs, []string{r.oldID, r.ownerTable, r.ownerOldID, r.folder, zipPath, name, gotCT, size, sum, taken, r.byOldID, source, strconv.FormatBool(missing)})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, FileEntry{}, fmt.Errorf("00_files: %w", err)
	}
	var buf bytes.Buffer
	hc := newHashCounter(&buf)
	_, _ = hc.Write(bom)
	cw := csv.NewWriter(hc)
	cw.UseCRLF = true
	_ = cw.Write(header(filesIndexCols))
	for _, r := range recs {
		for i := range r {
			r[i] = csvSafe(r[i]) // اسم الملف الأصلي من المستخدم (=cmd.jpg)
		}
		_ = cw.Write(r)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, FileEntry{}, err
	}
	fe := hc.entry("00_files.csv", "🗂️ فهرس الملفات")
	fe.Rows = len(recs)
	return buf.Bytes(), fe, nil
}

// ── manifest ──

// buildCommit ينطبع وقت البناء إذا البايناري مبني بلا VCS (نسخ المختبر):
//
//	go build -ldflags "-X staffmange-api/internal/migexport.buildCommit=$(git rev-parse HEAD)" ./cmd/api
var buildCommit string

func gitCommit() string {
	var settings []debug.BuildSetting
	if bi, ok := debug.ReadBuildInfo(); ok {
		settings = bi.Settings
	}
	return commitFrom(buildCommit, settings, os.Getenv)
}

// commitFrom (ل) 12-07 بروفة النقل: manifest.source.git_commit طلع «unknown» لبايناري
// المختبر. الترتيب: المطبوع بالبناء ← vcs.revision (و«-dirty» إذا الشجرة بيها
// تعديل ما انحفظ — حتى ما ندّعي commit مو هو) ← GIT_COMMIT ← RENDER_GIT_COMMIT.
func commitFrom(stamped string, settings []debug.BuildSetting, getenv func(string) string) string {
	if v := strings.TrimSpace(stamped); v != "" {
		return v
	}
	rev, dirty := "", false
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev != "" {
		if dirty {
			return rev + "-dirty"
		}
		return rev
	}
	for _, k := range []string{"GIT_COMMIT", "RENDER_GIT_COMMIT"} {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
	}
	return "unknown"
}

func (s *snapshot) manifestBase(ctx context.Context, opt Options) *Manifest {
	m := &Manifest{Format: "avg-csv-export", FormatVersion: FormatVersion}
	m.ExportedAt = time.Now().In(baghdad).Format(tsLayout)
	m.ExportedBy.OldID = opt.ByID
	if opt.ByID != "" {
		_ = s.tx.GetContext(ctx, &m.ExportedBy.Name, `SELECT name FROM "Employee" WHERE id = $1`, opt.ByID)
	}
	m.Source.System = "avg"
	m.Source.GitCommit = gitCommit()
	var sv sql.NullString
	_ = s.tx.GetContext(ctx, &sv, `SELECT max(version) FROM "SchemaMigration"`)
	m.Source.SchemaVersion = sv.String
	m.Source.DBTimezoneAssumed = "UTC"
	m.Cutover.AsOf = s.p.asOf.In(baghdad).Format(tsLayout)
	m.Cutover.AttendanceFrom = s.p.attFrom.Format("2006-01-02")
	m.Cutover.EvalMonth = s.p.evalMonth.Format("2006-01-02")
	m.Cutover.DoneUnauditedDays = doneUnauditedDays
	m.IncludesSalaries = opt.Salaries
	m.IncludesBinaries = opt.Binaries
	m.Binaries.Missing = []MissingBinary{}
	return m
}

// Files قائمة الملفات للواجهة (بلا أعداد).
func Files(salaries bool) []FileEntry {
	out := []FileEntry{{Name: "00_files.csv", Title: "🗂️ فهرس الملفات"}}
	for _, f := range specs {
		if f.Salary && !salaries {
			continue
		}
		out = append(out, FileEntry{Name: f.Name(), Title: f.Title, Salary: f.Salary})
	}
	return out
}

// ── الواجهات ──

// WriteZip الحزمة كلها: files/… ← 00_files.csv ← 01…68 ← manifest.json (آخر شي
// لأن بيه بصمات الكل). كل شي ينكتب stream على w.
func (e *Exporter) WriteZip(ctx context.Context, w io.Writer, opt Options) (*Manifest, error) {
	s, err := e.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer s.tx.Rollback() //nolint:errcheck // قراءة بس
	m := s.manifestBase(ctx, opt)
	zw := zip.NewWriter(w)
	create := func(name string, method uint16) (io.Writer, error) {
		return zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: s.p.asOf.In(baghdad)})
	}
	var sink binarySink
	if opt.Binaries {
		sink = func(path string, data []byte) error {
			fw, err := create(path, zip.Store) // صور وPDF مضغوطة أصلاً
			if err != nil {
				return err
			}
			_, err = fw.Write(data)
			return err
		}
	}
	idx, fe0, err := s.writeFilesIndex(ctx, e, sink, m)
	if err != nil {
		return nil, err
	}
	fw, err := create("00_files.csv", zip.Deflate)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(idx); err != nil {
		return nil, err
	}
	m.Files = append(m.Files, fe0)
	for _, f := range specs {
		if f.Salary && !opt.Salaries {
			continue
		}
		fw, err := create(f.Name(), zip.Deflate)
		if err != nil {
			return nil, err
		}
		fe, err := s.writeSpec(ctx, fw, f)
		if err != nil {
			return nil, err
		}
		m.Files = append(m.Files, fe)
	}
	if m.Checks, err = s.checks(ctx, opt.Salaries); err != nil {
		return nil, err
	}
	fw, err = create("manifest.json", zip.Deflate)
	if err != nil {
		return nil, err
	}
	enc := json.NewEncoder(fw)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return m, zw.Close()
}

// WriteCSV ملف واحد (`NN_entity.csv`). ملف رواتب بلا Salaries = ErrSalaryFile.
func (e *Exporter) WriteCSV(ctx context.Context, w io.Writer, name string, opt Options) (FileEntry, error) {
	var spec fileSpec
	isIndex := strings.TrimSuffix(name, ".csv") == "00_files"
	if !isIndex {
		var ok bool
		if spec, ok = specByName(name); !ok {
			return FileEntry{}, ErrUnknownFile
		}
		if spec.Salary && !opt.Salaries {
			return FileEntry{}, ErrSalaryFile
		}
	}
	s, err := e.begin(ctx)
	if err != nil {
		return FileEntry{}, err
	}
	defer s.tx.Rollback() //nolint:errcheck // قراءة بس
	if isIndex {          // 00: البصمات تنحسب من البايتات (ما تنكتب)
		m := s.manifestBase(ctx, opt)
		idx, fe, err := s.writeFilesIndex(ctx, e, nil, m)
		if err != nil {
			return FileEntry{}, err
		}
		_, err = w.Write(idx)
		return fe, err
	}
	return s.writeSpec(ctx, w, spec)
}

// Preview manifest بلا ملفات: الأعداد والبصمات من نفس اللقطة، والصور تنعد بس
// (ما تنقرا من التخزين).
func (e *Exporter) Preview(ctx context.Context, opt Options) (*Manifest, error) {
	s, err := e.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer s.tx.Rollback() //nolint:errcheck // قراءة بس
	m := s.manifestBase(ctx, opt)
	m.Preview = true
	var nFiles int
	if err := s.tx.GetContext(ctx, &nFiles, `SELECT count(*) FROM (`+fileRefsSQL+`) z`); err != nil {
		return nil, fmt.Errorf("00_files: %w", err)
	}
	m.Files = append(m.Files, FileEntry{Name: "00_files.csv", Title: "🗂️ فهرس الملفات", Rows: nFiles})
	m.Binaries.Count = nFiles
	for _, f := range specs {
		if f.Salary && !opt.Salaries {
			continue
		}
		fe, err := s.writeSpec(ctx, io.Discard, f)
		if err != nil {
			return nil, err
		}
		m.Files = append(m.Files, fe)
	}
	if m.Checks, err = s.checks(ctx, opt.Salaries); err != nil {
		return nil, err
	}
	return m, nil
}
