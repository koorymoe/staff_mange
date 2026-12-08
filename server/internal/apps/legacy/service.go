// Package legacy — المستورد من النظام القديم (docs/MIGRATION-CSV.md ٧): المالك يرفع ZIP «كل البيانات» أو ملفات CSV،
// الفحص يمشي كل القواعد بمعاملة ترجع (ما يكتب ولا صف حي) ويگول «راح ناخذ»، والتطبيق نفس الشي ويتثبت.
// التكرار آمن (legacy_map)، ماكو حذف، الصلاحيات وكلمات السر ما تنتقل، والرواتب للمالك بس (الفعل كله للمالك).
package legacy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"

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

func New(db *sql.DB, f *files.Service) *Service { return &Service{DB: db, Files: f, Now: time.Now} }

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) dir() string { return filepath.Join(s.Files.Dir, "legacy") }

func (s *Service) blobPath(sha string) string { return filepath.Join(s.dir(), sha[:2], sha) }

// MaxUpload حد الحزمة كلها (الصور ويا الـCSV).
const MaxUpload = 4 << 30

type uerr = httpx.UserError

var errNoBatch = httpx.NotFound{Msg: "الدفعة مو موجودة"}

// Incoming ملف مرفوع (اسمه ومحتواه).
type Incoming struct {
	Name string
	Body io.Reader
}

// store يحفظ الرفعة بالقرص باسم بصمتها (ما ينحذف شي).
func (s *Service) store(in Incoming) (upload, error) {
	if err := os.MkdirAll(s.dir(), 0o750); err != nil {
		return upload{}, err
	}
	tmp, err := os.CreateTemp(s.dir(), ".up-*")
	if err != nil {
		return upload{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	head := &bytes.Buffer{}
	n, err := io.Copy(io.MultiWriter(tmp, h, &limitBuf{head, 8}), in.Body)
	if err != nil {
		return upload{}, err
	}
	if n == 0 {
		return upload{}, uerr{Msg: "الملف " + in.Name + " فاضي"}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	dst := s.blobPath(sum)
	if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
		os.MkdirAll(filepath.Dir(dst), 0o750)
		tmp.Sync()
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return upload{}, err
		}
	}
	kind := "csv"
	low := strings.ToLower(in.Name)
	switch {
	case bytes.HasPrefix(head.Bytes(), []byte("PK\x03\x04")):
		kind = "zip"
	case strings.HasSuffix(low, ".json"):
		kind = "json"
	}
	name := filepath.Base(strings.ReplaceAll(in.Name, "\\", "/"))
	return upload{Name: cut(name, 200), SHA256: sum, Size: n, Kind: kind}, nil
}

type limitBuf struct {
	b *bytes.Buffer
	n int
}

func (l *limitBuf) Write(p []byte) (int, error) {
	if room := l.n - l.b.Len(); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		l.b.Write(p[:room])
	}
	return len(p), nil
}

func (s *Service) open(u upload) (*os.File, error) { return os.Open(s.blobPath(u.SHA256)) }

// Report شاشة الفحص/التطبيق (٧.٦).
type Report struct {
	ID         string             `json:"id"`
	Status     string             `json:"status"`
	Phase      string             `json:"phase"`
	Blocked    bool               `json:"blocked"`
	CheckedAt  time.Time          `json:"checkedAt"`
	AppliedAt  *time.Time         `json:"appliedAt,omitempty"`
	Uploads    []upload           `json:"uploads"`
	Manifest   map[string]any     `json:"manifest,omitempty"`
	Salaries   bool               `json:"includesSalaries"`
	Files      []fileCount        `json:"files"`
	Todos      map[string][]todo  `json:"todos"`
	TodoTitles map[string]string  `json:"todoTitles"`
	Issues     map[string][]issue `json:"issues"` // أول 5 لكل ملف
	Totals     map[string]int     `json:"totals"`
	Error      string             `json:"error,omitempty"`
	CanApply   bool               `json:"canApply"`
	Extra      map[string]any     `json:"extra,omitempty"`
}

type phaseResult struct {
	Files  []fileCount       `json:"files"`
	Todos  map[string][]todo `json:"todos"`
	Totals map[string]int    `json:"totals"`
}

func newRun(ctx context.Context, s *Service, tx *sql.Tx, batch string, by core.Actor, p *pkg, apply bool) *run {
	r := &run{ctx: ctx, tx: tx, s: s, batch: batch, by: by, apply: apply, pkg: p, asOf: s.now(),
		counts: map[string]*fileCount{}, rejected: map[string]map[string]string{}, todos: map[string][]todo{},
		fileIdx: map[string]fileEntry{}, saved: map[string]string{}, usedFile: map[string]bool{},
		kids: map[string]map[string][]row{}, preDone: map[string]map[string]string{}, creditAudited: map[string]int64{}}
	if p.manifest != nil {
		if cut, ok := p.manifest["cutover"].(map[string]any); ok {
			if v, ok := cut["as_of"].(string); ok {
				if t, err := time.Parse(time.RFC3339, v); err == nil {
					r.asOf = t
				}
			}
		}
	}
	return r
}

func (r *run) result() phaseResult {
	var fs []fileCount
	tot := map[string]int{}
	for _, c := range r.counts {
		if c.Present || c.Blocked || c.Errors+c.Warnings > 0 {
			fs = append(fs, *c)
			tot["rows"] += c.Rows
			tot["create"] += c.Create
			tot["update"] += c.Update
			tot["same"] += c.Same
			tot["link"] += c.Link
			tot["archive"] += c.Archive
			tot["rejected"] += c.Rejected
			tot["rejectedArchived"] += c.RejectedArchived
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].Num < fs[j].Num })
	for _, is := range r.issues {
		tot[is.Level]++
	}
	return phaseResult{Files: fs, Todos: r.todos, Totals: tot}
}

// Check يحفظ الرفعات ويفحص كل شي — ما يكتب ولا صف بالجداول الحية (ROLLBACK).
func (s *Service) Check(ctx context.Context, by core.Actor, ins []Incoming) (*Report, error) {
	if len(ins) == 0 {
		return nil, uerr{Msg: "اختار ملف ZIP «كل البيانات» أو ملفات CSV"}
	}
	var ups []upload
	for _, in := range ins {
		u, err := s.store(in)
		if err != nil {
			return nil, err
		}
		ups = append(ups, u)
	}
	return s.CheckStored(ctx, by, ups)
}

// CheckStored يفحص رفعات انحفظت بالقرص.
func (s *Service) CheckStored(ctx context.Context, by core.Actor, ups []upload) (*Report, error) {
	uj, _ := json.Marshal(ups)
	var id string
	if err := s.DB.QueryRowContext(ctx, `INSERT INTO legacy_batches (uploads, checked_by) VALUES ($1, $2) RETURNING id`, uj, by.ID).Scan(&id); err != nil {
		return nil, err
	}
	res, man, salaries, blocked, issues, err := s.execute(ctx, by, id, ups, false)
	if err != nil {
		s.DB.ExecContext(ctx, `UPDATE legacy_batches SET status = 'failed', error = $2 WHERE id = $1`, id, err.Error())
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := saveIssues(ctx, tx, id, "check", issues); err != nil {
		return nil, err
	}
	sum, _ := json.Marshal(map[string]any{"check": res})
	mj, _ := json.Marshal(man)
	if man == nil {
		mj = nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE legacy_batches SET summary = $2, manifest = $3, includes_salaries = $4, blocked = $5, checked_at = now() WHERE id = $1`,
		id, sum, nullJSON(mj), salaries, blocked); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActImport, TargetType: "legacy_batch", TargetID: id,
		Changes: map[string]any{"phase": "check", "uploads": ups, "totals": res.Totals}})); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Report(ctx, id)
}

func nullJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

// execute يمشي الدفعة بمعاملة: الفحص يرجعها، والتطبيق يثبتها ويا سجل التدقيق والمسائل وحالة الدفعة.
func (s *Service) execute(ctx context.Context, by core.Actor, id string, ups []upload, apply bool) (phaseResult, map[string]any, bool, bool, []issue, error) {
	p, pre, closeAll, err := loadPkg(ups, s.open)
	if err != nil {
		return phaseResult{}, nil, false, false, nil, err
	}
	defer closeAll()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return phaseResult{}, nil, false, false, nil, err
	}
	defer tx.Rollback()
	r := newRun(ctx, s, tx, id, by, p, apply)
	for _, is := range pre {
		r.issueIn(is.File, is.Level, is.Code, is.Col, is.Msg, is.Line, is.OldID)
	}
	if err := r.runAll(); err != nil {
		if errors.Is(err, httpNotFound) {
			return phaseResult{}, nil, false, false, nil, httpx.NotFound{Msg: "مو موجود"}
		}
		return phaseResult{}, nil, false, false, nil, err
	}
	salaries := false
	for _, c := range r.counts {
		if c.Salary && c.Present {
			salaries = true
		}
	}
	res := r.result()
	if apply && !r.blocked {
		if err := r.auditFiles(); err != nil {
			return res, nil, false, false, nil, err
		}
		if err := saveIssues(ctx, tx, id, "apply", r.issues); err != nil {
			return res, nil, false, false, nil, err
		}
		var prev []byte
		tx.QueryRowContext(ctx, `SELECT summary FROM legacy_batches WHERE id = $1`, id).Scan(&prev)
		sm := map[string]any{}
		json.Unmarshal(prev, &sm)
		sm["apply"] = res
		sj, _ := json.Marshal(sm)
		if _, err := tx.ExecContext(ctx, `UPDATE legacy_batches SET status = 'applied', applied_by = $2, applied_at = now(), summary = $3 WHERE id = $1`, id, by.ID, sj); err != nil {
			return res, nil, false, false, nil, err
		}
		if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActImport, TargetType: "legacy_batch", TargetID: id,
			Changes: map[string]any{"phase": "apply", "totals": res.Totals}})); err != nil {
			return res, nil, false, false, nil, err
		}
		if err := tx.Commit(); err != nil {
			return res, nil, false, false, nil, err
		}
	}
	return res, p.manifest, salaries, r.blocked, r.issues, nil
}

func saveIssues(ctx context.Context, tx *sql.Tx, id, phase string, iss []issue) error {
	if len(iss) == 0 {
		return nil
	}
	st, err := tx.PrepareContext(ctx, `INSERT INTO legacy_issues (batch_id, phase, file, line, old_id, level, code, column_key, message_ar) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`)
	if err != nil {
		return err
	}
	defer st.Close()
	for _, is := range iss {
		var line any
		if is.Line > 0 {
			line = is.Line
		}
		if _, err := st.ExecContext(ctx, id, phase, is.File, line, nz(is.OldID), is.Level, is.Code, nz(is.Col), is.Msg); err != nil {
			return err
		}
	}
	return nil
}

// RecheckWindow الفحص يصلح للتطبيق ساعة (٧.٣ ٤).
const RecheckWindow = time.Hour

// Apply يطبق دفعة مفحوصة بس (وما تغيّر الجديد بعد فحصها).
func (s *Service) Apply(ctx context.Context, by core.Actor, id string) (*Report, error) {
	var status string
	var blocked bool
	var checkedAt time.Time
	var uj []byte
	err := s.DB.QueryRowContext(ctx, `SELECT status, blocked, checked_at, uploads FROM legacy_batches WHERE id::text = $1`, id).Scan(&status, &blocked, &checkedAt, &uj)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoBatch
	}
	if err != nil {
		return nil, err
	}
	switch {
	case status == "applied":
		return nil, uerr{Msg: "الدفعة انطبقت قبل — ارفع تصدير جديد إذا تريد تحدّث"}
	case status != "checked":
		return nil, uerr{Msg: "الدفعة مو مفحوصة — ارفعها وافحصها من جديد"}
	case blocked:
		return nil, uerr{Msg: "بالفحص أخطاء تمنع التطبيق (ملف ناقص عمود أو نسخة تصدير غلط) — صلّحها وعيد الفحص"}
	case s.now().Sub(checkedAt) > RecheckWindow:
		return nil, uerr{Msg: "عيد الفحص — مرت أكثر من ساعة والبيانات بالجديد ممكن تغيّرت"}
	}
	var later int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM legacy_batches WHERE status = 'applied' AND applied_at > $1`, checkedAt).Scan(&later)
	if later > 0 {
		return nil, uerr{Msg: "عيد الفحص — البيانات بالجديد تغيّرت (انطبقت دفعة ثانية بعد هذا الفحص)"}
	}
	var ups []upload
	json.Unmarshal(uj, &ups)
	res, err := s.DB.ExecContext(ctx, `UPDATE legacy_batches SET status = 'applying' WHERE id = $1 AND status = 'checked'`, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 { // ضغطتين سوا: وحدة بس تمشي
		return nil, uerr{Msg: "الدفعة دا تنطبق هسه — انتظر النتيجة"}
	}
	_, _, _, blk, _, err := s.execute(ctx, by, id, ups, true)
	if err == nil && blk {
		err = uerr{Msg: "بالتطبيق طلعت أخطاء تمنع — عيد الفحص"}
	}
	if err != nil {
		s.DB.ExecContext(ctx, `UPDATE legacy_batches SET status = 'failed', error = $2 WHERE id = $1 AND status = 'applying'`, id, cut(err.Error(), 2000))
		return nil, err
	}
	return s.Report(ctx, id)
}

// Report تقرير الدفعة (آخر مرحلة: التطبيق إذا انطبقت، وإلا الفحص).
func (s *Service) Report(ctx context.Context, id string) (*Report, error) {
	rep := &Report{ID: id, TodoTitles: TodoAr, Issues: map[string][]issue{}}
	var uj, sj, mj []byte
	var errText sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT status, blocked, checked_at, applied_at, uploads, summary, manifest, includes_salaries, error FROM legacy_batches WHERE id::text = $1`, id).
		Scan(&rep.Status, &rep.Blocked, &rep.CheckedAt, &rep.AppliedAt, &uj, &sj, &mj, &rep.Salaries, &errText)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoBatch
	}
	if err != nil {
		return nil, err
	}
	rep.Error = errText.String
	json.Unmarshal(uj, &rep.Uploads)
	var sm map[string]phaseResult
	json.Unmarshal(sj, &sm)
	rep.Phase = "check"
	if _, ok := sm["apply"]; ok {
		rep.Phase = "apply"
	}
	pr := sm[rep.Phase]
	rep.Files, rep.Todos, rep.Totals = pr.Files, pr.Todos, pr.Totals
	if len(mj) > 0 {
		var m map[string]any
		json.Unmarshal(mj, &m)
		rep.Manifest = map[string]any{}
		for _, k := range []string{"exported_at", "exported_by", "source", "cutover", "includes_salaries", "format_version"} {
			if v, ok := m[k]; ok {
				rep.Manifest[k] = v
			}
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT file, COALESCE(line, 0), COALESCE(old_id, ''), level, code, COALESCE(column_key, ''), message_ar FROM (
		SELECT *, row_number() OVER (PARTITION BY file ORDER BY CASE level WHEN 'block' THEN 0 WHEN 'error' THEN 1 ELSE 2 END, id) AS n
		FROM legacy_issues WHERE batch_id::text = $1 AND phase = $2) q WHERE n <= 5 ORDER BY file, n`, id, rep.Phase)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var is issue
		if err := rows.Scan(&is.File, &is.Line, &is.OldID, &is.Level, &is.Code, &is.Col, &is.Msg); err != nil {
			return nil, err
		}
		rep.Issues[is.File] = append(rep.Issues[is.File], is)
	}
	rep.CanApply = rep.Status == "checked" && !rep.Blocked && s.now().Sub(rep.CheckedAt) <= RecheckWindow
	return rep, rows.Err()
}

type BatchRow struct {
	ID        string         `json:"id"`
	Status    string         `json:"status"`
	CheckedAt time.Time      `json:"checkedAt"`
	AppliedAt *time.Time     `json:"appliedAt,omitempty"`
	Uploads   []upload       `json:"uploads"`
	Totals    map[string]int `json:"totals"`
}

func (s *Service) Batches(ctx context.Context) ([]BatchRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, status, checked_at, applied_at, uploads, summary FROM legacy_batches ORDER BY checked_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BatchRow{}
	for rows.Next() {
		var b BatchRow
		var uj, sj []byte
		if err := rows.Scan(&b.ID, &b.Status, &b.CheckedAt, &b.AppliedAt, &uj, &sj); err != nil {
			return nil, err
		}
		json.Unmarshal(uj, &b.Uploads)
		var sm map[string]phaseResult
		json.Unmarshal(sj, &sm)
		if p, ok := sm["apply"]; ok {
			b.Totals = p.Totals
		} else {
			b.Totals = sm["check"].Totals
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// IssuesCSV كل المسائل بسطر — المالك يصلّح بالإكسل ويرجع يرفع (UTF-8 ويا BOM).
func (s *Service) IssuesCSV(ctx context.Context, id string, w io.Writer) error {
	var phase string
	err := s.DB.QueryRowContext(ctx, `SELECT CASE WHEN summary ? 'apply' THEN 'apply' ELSE 'check' END FROM legacy_batches WHERE id::text = $1`, id).Scan(&phase)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoBatch
	}
	if err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT file, COALESCE(line::text, ''), COALESCE(old_id, ''), level, code, COALESCE(column_key, ''), message_ar
		FROM legacy_issues WHERE batch_id::text = $1 AND phase = $2 ORDER BY file, line NULLS FIRST, id`, id, phase)
	if err != nil {
		return err
	}
	defer rows.Close()
	w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	cw.Write([]string{"file", "line", "old_id", "level", "code", "column", "message"})
	for rows.Next() {
		rec := make([]string, 7)
		if err := rows.Scan(&rec[0], &rec[1], &rec[2], &rec[3], &rec[4], &rec[5], &rec[6]); err != nil {
			return err
		}
		for i, v := range rec {
			rec[i] = csvSafe(v) // ما ينقرا معادلة بالإكسل (= + - @ Tab CR)
		}
		cw.Write(rec)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	return rows.Err()
}

// Record صف أرشيف «من النظام القديم».
type Record struct {
	Entity     string         `json:"entity"`
	OldID      string         `json:"oldId"`
	OldCode    string         `json:"oldCode,omitempty"`
	Title      string         `json:"title"`
	OccurredOn string         `json:"occurredOn,omitempty"`
	CustomerID string         `json:"customerId,omitempty"`
	AccountID  string         `json:"accountId,omitempty"`
	Data       map[string]any `json:"data"`
	Files      []string       `json:"fileIds"`
	Live       bool           `json:"live,omitempty"` // مو أرشيف: انتقل للجداول الحية
}

func (s *Service) Records(ctx context.Context, entity, customer, account, q string) ([]Record, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT entity, old_id, COALESCE(old_code, ''), title_ar, COALESCE(occurred_on::text, ''), COALESCE(customer_id::text, ''), COALESCE(account_id::text, ''), data, file_ids::text[]
		FROM legacy_records
		WHERE ($1 = '' OR entity = $1) AND ($2 = '' OR customer_id::text = $2) AND ($3 = '' OR account_id::text = $3)
		  AND ($4 = '' OR lower(old_code) = lower($4) OR old_id = $4 OR title_ar ILIKE '%' || $5 || '%'
		       OR parent_old_id IN (SELECT m.old_id FROM legacy_map m WHERE lower(m.old_code) = lower($4)))
		ORDER BY occurred_on DESC NULLS LAST, entity, old_id LIMIT 200`, entity, customer, account, strings.TrimSpace(q), httpx.LikeEscape(strings.TrimSpace(q)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var rc Record
		var dj []byte
		var fids pq.StringArray
		if err := rows.Scan(&rc.Entity, &rc.OldID, &rc.OldCode, &rc.Title, &rc.OccurredOn, &rc.CustomerID, &rc.AccountID, &dj, &fids); err != nil {
			return nil, err
		}
		json.Unmarshal(dj, &rc.Data)
		rc.Files = append([]string{}, fids...)
		out = append(out, rc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// بروفة 12-07: الرقم القديم لشي انتقل للحي (حجز، زبون، آجل…) يطلع هم — وين صار بالجديد
	if q = strings.TrimSpace(q); q != "" && entity == "" && customer == "" && account == "" {
		live, err := s.DB.QueryContext(ctx, `SELECT entity, old_id, COALESCE(old_code, ''), new_table, COALESCE(data->>'code', new_id), COALESCE(data->>'status', '') FROM legacy_map
			WHERE (lower(old_code) = lower($1) OR old_id = $1) AND entity <> 'files' ORDER BY entity LIMIT 50`, q)
		if err != nil {
			return nil, err
		}
		defer live.Close()
		for live.Next() {
			var rc Record
			var table, code, st string
			if err := live.Scan(&rc.Entity, &rc.OldID, &rc.OldCode, &table, &code, &st); err != nil {
				return nil, err
			}
			rc.Title = strings.TrimSpace("↪️ انتقل للجديد — " + liveTitleAr[table] + " " + code)
			rc.Data = map[string]any{"بالجديد": code, "الجدول": table}
			if st != "" {
				rc.Data["الحالة"] = st
			}
			rc.Live, rc.Files = true, []string{}
			out = append(out, rc)
		}
		return out, live.Err()
	}
	return out, nil
}

var liveTitleAr = map[string]string{"bookings": "حجز", "customers": "زبون", "credits": "آجل", "complaints": "شكوى", "gps_devices": "جهاز GPS", "quotations": "عرض سعر",
	"projects": "مشروع", "accounts": "موظف", "fleet_vehicles": "سيارة", "stock_products": "مادة", "suppliers": "مورد", "leave_requests": "طلب إجازة", "tool_items": "عدة"}

// Lookup البحث بالرقم القديم (٥.٦): وين صار بالجديد.
type Lookup struct {
	Entity  string `json:"entity"`
	OldID   string `json:"oldId"`
	OldCode string `json:"oldCode,omitempty"`
	Table   string `json:"table"`
	NewID   string `json:"newId"`
	Created bool   `json:"created"`
}

func (s *Service) Find(ctx context.Context, q string) ([]Lookup, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []Lookup{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT entity, old_id, COALESCE(old_code, ''), new_table, new_id, created FROM legacy_map
		WHERE lower(old_code) = lower($1) OR old_id = $1 ORDER BY entity LIMIT 50`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lookup{}
	for rows.Next() {
		var l Lookup
		if err := rows.Scan(&l.Entity, &l.OldID, &l.OldCode, &l.Table, &l.NewID, &l.Created); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

var _ = fmt.Sprintf
