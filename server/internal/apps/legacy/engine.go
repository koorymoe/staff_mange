package legacy

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ═══ المحرك: نفس الشغل للفحص والتطبيق (العقد ٧.٣ ٤) ═══
// الدفعة كلها بمعاملة وحدة، وكل صف بـSAVEPOINT: الصف اللي ترفضه القاعدة يرجع وحده والباقي يكمل.
// الفحص = نفس المعاملة وبالآخر ROLLBACK — فـ«راح ناخذ» هو بالضبط اللي يصير بالتطبيق.

type issue struct {
	File  string         `json:"file"`
	Line  int            `json:"line,omitempty"`
	OldID string         `json:"oldId,omitempty"`
	Level string         `json:"level"`
	Code  string         `json:"code"`
	Col   string         `json:"col,omitempty"`
	Msg   string         `json:"message"`
	Data  map[string]any `json:"data,omitempty"`
}

// fileCount «راح ناخذ» لكل ملف (٧.٦).
type fileCount struct {
	File     string `json:"file"`
	Num      int    `json:"num"`
	TitleAr  string `json:"titleAr"`
	Mode     string `json:"mode"`
	Salary   bool   `json:"salary,omitempty"`
	Present  bool   `json:"present"`
	Rows     int    `json:"rows"`
	Create   int    `json:"create"`
	Update   int    `json:"update"`
	Same     int    `json:"same"`
	Link     int    `json:"link"`
	Archive  int    `json:"archive"`
	Rejected int    `json:"rejected"`
	// RejectedArchived من المرفوض: اللي انحفظ بالأرشيف لحد ما يتصلّح (مو داخل بعدد «أرشيف» لأنه مو أرشيف قصداً)
	RejectedArchived int  `json:"rejectedArchived"`
	Errors           int  `json:"errors"`
	Warnings         int  `json:"warnings"`
	Blocked          bool `json:"blocked,omitempty"`
	LiveYet          bool `json:"liveSupported"`
}

type todo struct {
	OldID string `json:"oldId"`
	Code  string `json:"code,omitempty"`
	Text  string `json:"text"`
}

// TodoAr عناوين قوائم «تحتاج شغل بعد النقل» (٧.٦).
var TodoAr = map[string]string{
	"staff_no_password":   "موظفين بلا كلمة سر (عيّنها من «الموظفين والحسابات»)",
	"staff_reactivate":    "موظفين شغالين بالقديم وموقوفين بالجديد (رجّعهم بإيدك إذا لازم)",
	"staff_no_position":   "موظفين بلا منصب",
	"staff_access":        "مقارنة الصلاحيات: دوره بالقديم ← شنو ياخذ بـv2 من منصبه (راجعها قبل التطبيق)",
	"bookings_need_lines": "حجوزات تحتاج بنود",
	"bookings_downgraded": "حجوزات نزلت حالة",
	"credits_rejected":    "آجل ما انقبل",
	"expenses_pending":    "مصاريف معلقة يرفعوها من جديد",
	"petty_outstanding":   "برقبة موظفين من الدوّار",
	"followups_old":       "متابعات جودة معلقة على حجوزات قديمة",
	"contracts_no_lines":  "عقود صيانة بلا بنود",
	"credits_open_old":    "آجل مفتوح بالقديم ما إله مكان بالجديد (مشروع، بلا حجز، أو حجز تاريخ) — تابعه من هنا",
	"bookings_partial":    "حجوزات إنجاز جزئي (بالشغل — الزيارة الجاية)",
	"customers_as_org":    "زبائن دخلوا «جهة» (القديم ما بيه نوع — راجعهم)",
	"allowances_monthly":  "علاوات منصب انكتبت إضافة لشهر النقل بس 🔒 (الأشهر الجاية يدوي)",
	"projects_contract":   "مشاريع قيمة عقدها بلا عقد موقّع (ارفعه)",
}

type run struct {
	ctx             context.Context
	tx              *sql.Tx
	s               *Service
	batch           string
	by              core.Actor
	apply           bool
	asOf            time.Time
	pkg             *pkg
	issues          []issue
	counts          map[string]*fileCount
	rejected        map[string]map[string]string // entity → old_id → السبب
	todos           map[string][]todo
	fileIdx         map[string]fileEntry // 00_files
	saved           map[string]string    // file old_id → files.id
	fresh           []string             // ملفات انحفظت بالصف الحالي (ترجع من saved إذا الصف رجع لـSAVEPOINT)
	usedFile        map[string]bool
	cur             *fileSpec
	curCount        *fileCount
	fallback        int
	blocked         bool
	kids            map[string]map[string][]row  // ملفات 41–45 مفهرسة برقم الحجز القديم
	preDone         map[string]map[string]string // صفوف أبناء انكتبت ويا حجزها
	skippedDeparted int
	creditAudited   map[string]int64 // حجز قديم ← مبلغ الآجل اللي دخل بتدقيقه المعتمد
}

type fileEntry struct {
	OldID, Folder, ZipPath, Name, SHA, OwnerTable string
	Missing                                       bool
	Line                                          int
}

// rowErr رفض صف برمز ورسالة (٧.٥).
type rowErr struct{ Code, Col, Msg string }

func (e rowErr) Error() string { return e.Msg }

func rerr(code, col, format string, a ...any) error {
	return rowErr{Code: code, Col: col, Msg: fmt.Sprintf(format, a...)}
}

// joinRowErrs يجمع أغلاط الصف بغلط واحد: رمز وعمود أول غلط، والرسائل كلها ويا « · ».
func joinRowErrs(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	var first rowErr
	if !errors.As(errs[0], &first) {
		return errs[0]
	}
	for _, e := range errs[1:] {
		var re rowErr
		if !errors.As(e, &re) {
			return e
		}
		first.Msg += " · " + re.Msg
	}
	return first
}

func (r *run) issue(level, code, col, msg string, line int, oldID string) {
	f := ""
	if r.cur != nil {
		f = r.cur.File()
	}
	r.issueIn(f, level, code, col, msg, line, oldID)
}

func (r *run) issueIn(file, level, code, col, msg string, line int, oldID string) {
	r.issues = append(r.issues, issue{File: file, Line: line, OldID: oldID, Level: level, Code: code, Col: col, Msg: msg})
	if c := r.counts[file]; c != nil {
		switch level {
		case "error":
			c.Errors++
		case "warning":
			c.Warnings++
		case "block":
			c.Blocked = true
		}
	}
	if level == "block" {
		r.blocked = true
	}
}

func (r *run) todo(list string, t todo) { r.todos[list] = append(r.todos[list], t) }

// ═══ الحزمة ═══

type pkg struct {
	tables   map[string]*table
	manifest map[string]any
	zips     []*zip.Reader
	zipFiles map[string]*zip.File
	order    []string
}

var csvName = regexp.MustCompile(`^(\d{2})_([a-z0-9_]+)\.csv$`)

type upload struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Kind   string `json:"kind"` // zip · csv · json
}

// loadPkg يقرا الرفعات (ZIP و/أو CSV) — الأخير يغلب على نفس الاسم (المالك يصلّح ملف ويرفعه ويا الحزمة).
func loadPkg(raws []upload, open func(upload) (*os.File, error)) (*pkg, []issue, func(), error) {
	p := &pkg{tables: map[string]*table{}, zipFiles: map[string]*zip.File{}}
	var iss []issue
	addCSV := func(name string, b []byte) {
		base := strings.ToLower(path.Base(name))
		t, err := parseCSV(base, b)
		if err != nil {
			iss = append(iss, issue{File: base, Level: "block", Code: "B_NOT_CSV", Msg: fmt.Sprintf("الملف %s مو CSV يقرا (تأكد إنه محفوظ CSV UTF-8)", base)})
			return
		}
		if _, ok := p.tables[base]; !ok {
			p.order = append(p.order, base)
		}
		p.tables[base] = t
	}
	// (مراجعة 12-07) حد الـCSV: ملف أكبر من maxCSV أو مجموع أكبر من maxCSVTotal = block (مو قص ساكت:
	// القص كان يقرا نص الملف ويكمل كأنه كامل). zip bomb بملفات صغيرة مضغوطة ينوقف هنا.
	csvTotal := int64(0)
	tooBig := func(name string, n int64) bool {
		base := strings.ToLower(path.Base(name))
		if n > maxCSV {
			iss = append(iss, issue{File: base, Level: "block", Code: "B_TOO_BIG", Msg: fmt.Sprintf("الملف %s أكبر من %d ميغا — قسّمه أو صدّر من جديد", base, maxCSV>>20)})
			return true
		}
		if csvTotal += n; csvTotal > maxCSVTotal {
			iss = append(iss, issue{File: base, Level: "block", Code: "B_TOO_BIG", Msg: fmt.Sprintf("ملفات الـCSV سوا أكبر من %d ميغا — ارفعها على دفعات", maxCSVTotal>>20)})
			return true
		}
		return false
	}
	var opened []*os.File
	closeAll := func() {
		for _, f := range opened {
			f.Close()
		}
	}
	for _, u := range raws {
		fh, err := open(u)
		if err != nil {
			closeAll()
			return nil, nil, nil, err
		}
		opened = append(opened, fh)
		var b []byte
		if u.Kind != "zip" {
			if b, err = io.ReadAll(io.LimitReader(fh, maxCSV+1)); err != nil {
				closeAll()
				return nil, nil, nil, err
			}
			if u.Kind == "csv" && tooBig(u.Name, int64(len(b))) {
				continue
			}
		}
		switch u.Kind {
		case "zip":
			zr, err := zip.NewReader(fh, u.Size)
			if err != nil {
				iss = append(iss, issue{File: u.Name, Level: "block", Code: "B_NOT_CSV", Msg: "الملف " + u.Name + " مو ZIP يقرا"})
				continue
			}
			p.zips = append(p.zips, zr)
			for _, f := range zr.File {
				name := zipKey(f.Name)
				if f.FileInfo().IsDir() {
					continue
				}
				low := strings.ToLower(path.Base(name))
				switch {
				case low == "manifest.json":
					if m, err := readZipMax(f, 16<<20); err != nil {
						iss = append(iss, issue{File: "manifest.json", Level: "block", Code: "B_FORMAT_VERSION", Msg: "manifest.json ما ينقرا من الـZIP — صدّر من جديد"})
					} else {
						var man map[string]any
						if json.Unmarshal(m, &man) != nil {
							iss = append(iss, issue{File: "manifest.json", Level: "block", Code: "B_FORMAT_VERSION", Msg: "manifest.json مو JSON يقرا — صدّر من جديد"})
						} else {
							p.manifest = man
						}
					}
				case strings.HasSuffix(low, ".csv") && !strings.Contains(name, "files/"):
					m, err := readZipMax(f, maxCSV)
					switch {
					case errors.Is(err, errTooBig):
						tooBig(low, maxCSV+1)
					case err != nil:
						iss = append(iss, issue{File: low, Level: "block", Code: "B_NOT_CSV", Msg: fmt.Sprintf("الملف %s ما ينقرا من الـZIP (خربان) — صدّر من جديد", low)})
					case !tooBig(low, int64(len(m))):
						addCSV(low, m)
					}
				default:
					p.zipFiles[name] = f
				}
			}
		case "json":
			var man map[string]any
			if json.Unmarshal(b, &man) != nil {
				iss = append(iss, issue{File: "manifest.json", Level: "block", Code: "B_FORMAT_VERSION", Msg: "manifest.json مو JSON يقرا — صدّر من جديد"})
			} else {
				p.manifest = man
			}
		default:
			addCSV(u.Name, b)
		}
	}
	return p, iss, closeAll, nil
}

// var مو const حتى الاختبار يصغّرها.
var (
	maxCSV      int64 = 200 << 20 // ملف CSV واحد
	maxCSVTotal int64 = 1 << 30   // كل الـCSV بالدفعة (بالذاكرة سوا)
)

var errTooBig = errors.New("too big")

// readZipMax يقرا ملف من الـZIP لحد max — أكبر = errTooBig (مو قص ساكت؛ الحجم بالفهرس ممكن يكذب).
func readZipMax(f *zip.File, max int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errTooBig
	}
	return b, nil
}

func zipKey(p string) string { return strings.TrimPrefix(path.Clean("/"+p), "/") }

func shaSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, files.HardMax+1))
}

// ═══ التشغيل ═══

type outcome struct {
	Kind    string // created · updated · same · linked · matched
	Table   string
	ID      string
	Code    string
	Data    map[string]any
	Created bool
}

// mapRow صف بـlegacy_map.
type mapRow struct {
	Table, ID, Hash string
	Created         bool
	Data            map[string]any
}

func (r *run) mapGet(entity, oldID string) (*mapRow, error) {
	var m mapRow
	var data []byte
	err := r.tx.QueryRowContext(r.ctx, `SELECT new_table, new_id, row_hash, created, data FROM legacy_map WHERE entity = $1 AND old_id = $2`, entity, oldID).
		Scan(&m.Table, &m.ID, &m.Hash, &m.Created, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal(data, &m.Data)
	return &m, nil
}

func (r *run) mapPut(entity, oldID string, o outcome, hash string) error {
	data, _ := json.Marshal(o.Data)
	if o.Data == nil {
		data = []byte("{}")
	}
	_, err := r.tx.ExecContext(r.ctx, `INSERT INTO legacy_map (entity, old_id, new_table, new_id, old_code, row_hash, created, data, first_batch, last_batch)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)
		ON CONFLICT (entity, old_id) DO UPDATE SET old_code = COALESCE(EXCLUDED.old_code, legacy_map.old_code), row_hash = EXCLUDED.row_hash,
			data = EXCLUDED.data, last_batch = EXCLUDED.last_batch, updated_at = now()`,
		entity, oldID, o.Table, o.ID, nz(o.Code), hash, o.Created, data, r.batch)
	return err
}

func nz(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// x سياق الصف للمعالج.
type x struct {
	r        *run
	row      row
	OldID    string
	Hash     string
	Existing *mapRow
}

func (c *x) v(k string) string { return c.row.V[k] }

func (c *x) warn(code, col, format string, a ...any) {
	c.r.issue("warning", code, col, fmt.Sprintf(format, a...), c.row.Line, c.OldID)
}

func (c *x) need(k string) (string, error) {
	v := c.v(k)
	if v == "" {
		return "", rerr("E_REQUIRED", k, "العمود %s لازم", k)
	}
	return v, nil
}

func (c *x) intOpt(k string) (*int64, error) {
	if c.v(k) == "" {
		return nil, nil
	}
	n, err := parseInt(k, c.v(k))
	return &n, err
}

func (c *x) moneyOpt(k string) (*int64, error) {
	if c.v(k) == "" {
		return nil, nil
	}
	n, err := parseMoney(k, c.v(k))
	return &n, err
}

func (c *x) numOpt(k string) (*float64, error) {
	if c.v(k) == "" {
		return nil, nil
	}
	n, err := parseNum(k, c.v(k))
	return &n, err
}

func (c *x) boolOpt(k string, def bool) (bool, error) {
	if c.v(k) == "" {
		return def, nil
	}
	return parseBool(k, c.v(k))
}

func (c *x) dateOpt(k string) (*time.Time, error) {
	if c.v(k) == "" {
		return nil, nil
	}
	d, err := parseDate(k, c.v(k))
	return &d, err
}

func (c *x) tsOpt(k string) (*time.Time, error) {
	if c.v(k) == "" {
		return nil, nil
	}
	t, err := parseTS(k, c.v(k))
	return &t, err
}

// ref يحوّل <x>_old_id لمعرّف بالجديد (٧.٣ ٣). فاضي = "".
func (c *x) ref(col, entity string) (string, error) {
	v := c.v(col)
	if v == "" {
		return "", nil
	}
	return c.r.resolve(col, entity, v)
}

func (r *run) resolve(col, entity, v string) (string, error) {
	if why, ok := r.rejected[entity][v]; ok {
		return "", rerr("E_REF_REJECTED", col, "يأشر على %s %s اللي ما انقبل (%s)", entity, v, why)
	}
	m, err := r.mapGet(entity, v)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", rerr("E_REF_MISSING", col, "يأشر على %s %s اللي ما موجود", entity, v)
	}
	return m.ID, nil
}

// actor منو سوّاها (٥.٥): الموظف المقابل، وإلا المالك المستورِد ويا تنبيه وحد للملف.
func (c *x) actor(col string) string {
	if v := c.v(col); v != "" {
		if m, _ := c.r.mapGet("employees", v); m != nil {
			return m.ID
		}
	}
	c.r.fallback++
	return c.r.by.ID
}

// fileID يحفظ ملف من الحزمة (٤) بتطبيق وغرض، ويرجع رقمه. فاضي/مفقود = "" بلا خطأ إلا إذا لازم.
func (c *x) fileID(col, app, purpose string, required bool) (string, error) {
	v := c.v(col)
	if v == "" {
		if required {
			return "", rerr("E_REQUIRED", col, "العمود %s لازم", col)
		}
		return "", nil
	}
	id, err := c.r.saveFile(v, app, purpose)
	if err != nil {
		var re rowErr
		if !required && errors.As(err, &re) {
			c.warn(re.Code, col, "%s — انقبل بلا الملف", re.Msg)
			return "", nil
		}
		return "", err
	}
	return id, nil
}

func (r *run) saveFile(oldID, app, purpose string) (string, error) {
	if id, ok := r.saved[oldID]; ok {
		r.usedFile[oldID] = true
		return id, nil
	}
	if m, _ := r.mapGet("files", oldID); m != nil {
		r.saved[oldID] = m.ID
		r.usedFile[oldID] = true
		return m.ID, nil
	}
	fe, ok := r.fileIdx[oldID]
	if !ok {
		return "", rerr("E_REF_MISSING", "", "الملف %s مو بفهرس الملفات (00_files)", oldID)
	}
	if fe.Missing {
		return "", rerr("E_FILE_MISSING", "", "الملف %s ما انلگى بالقديم وقت التصدير", oldID)
	}
	if why, ok := r.rejected["files"][oldID]; ok {
		return "", rerr("E_REF_REJECTED", "", "الملف %s ما انقبل (%s)", oldID, why)
	}
	zf := r.pkg.zipFiles[zipKey(fe.ZipPath)]
	if zf == nil {
		return "", rerr("E_FILE_MISSING", "zip_path", "الملف %s مو بالحزمة", fe.ZipPath)
	}
	b, err := readZip(zf)
	if err != nil {
		return "", rerr("E_FILE_MISSING", "zip_path", "الملف %s ما ينقرا من الحزمة", fe.ZipPath)
	}
	sum := sha256.Sum256(b)
	if fe.SHA != "" && hex.EncodeToString(sum[:]) != strings.ToLower(fe.SHA) {
		return "", rerr("E_FILE_HASH", "sha256", "الملف %s تخربط بالنقل (البصمة ما تطابق)", fe.ZipPath)
	}
	ref, err := r.s.Files.Save(r.ctx, r.tx, r.by, files.Upload{App: app, Purpose: purpose, Action: ActImport, Name: fe.Name,
		Body: bytes.NewReader(b), Kinds: files.ImagesPDFs, MaxBytes: files.HardMax})
	if err != nil {
		var ue interface{ Error() string }
		ue = err
		if strings.Contains(ue.Error(), "نوع الملف") {
			return "", rerr("E_FILE_TYPE", "content_type", "نوع الملف %s ما ينقبل بالجديد — حوّله JPG/PDF وارفعه", fe.Name)
		}
		return "", rerr("E_FILE_TYPE", "", "الملف %s ما انحفظ: %s", fe.Name, err.Error())
	}
	r.saved[oldID] = ref.ID
	r.fresh = append(r.fresh, oldID)
	r.usedFile[oldID] = true
	if err := r.mapPut("files", oldID, outcome{Table: "files", ID: ref.ID, Created: true, Data: map[string]any{"app": app, "purpose": purpose, "zip": fe.ZipPath}}, fe.SHA); err != nil {
		return "", err
	}
	return ref.ID, nil
}

// avgCode رمز ثابت من old_id (المهارات، العدد…): avg_ + أول 8 من sha1.
func avgCode(oldID string) string {
	h := sha1.Sum([]byte(oldID))
	return "avg_" + hex.EncodeToString(h[:])[:8]
}

// dbErr يحوّل رفض القاعدة لرسالة عربية (E_DB).
func dbErr(err error) error {
	var re rowErr
	if errors.As(err, &re) {
		return re
	}
	var ce cellErr
	if errors.As(err, &ce) {
		return rowErr{ce.Code, ce.Col, ce.Msg}
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		msg := pe.Message
		switch pe.Code {
		case "23514":
			msg = "قيمة برّا المسموح (" + pe.Constraint + ")"
		case "23505":
			msg = "مكرر بالجديد (" + pe.Constraint + ")"
		case "23P01":
			msg = "يتداخل ويا موجود بالجديد (" + pe.Constraint + ")"
		case "23503":
			msg = "يأشر على شي مو موجود (" + pe.Constraint + ")"
		case "23502":
			msg = "قيمة لازمة ناقصة (" + pe.Column + ")"
		}
		return rowErr{"E_DB", "", "القاعدة رفضت: " + msg}
	}
	return err
}

// runAll يمشي الملفات بالترتيب. الخطأ الراجع = خلل داخلي (مو صف غلط).
func (r *run) runAll() error {
	if _, err := r.tx.ExecContext(r.ctx, `SELECT pg_advisory_xact_lock($1)`, applyLock); err != nil {
		return err
	}
	specs := allSpecs()
	byName := map[string]*fileSpec{}
	for _, sp := range specs {
		byName[sp.File()] = sp
		r.counts[sp.File()] = &fileCount{File: sp.File(), Num: sp.Num, TitleAr: sp.TitleAr, Mode: sp.Mode, Salary: sp.Salary, LiveYet: sp.Live != nil || sp.Mode == "A"}
	}
	for _, n := range r.pkg.order {
		if byName[n] == nil {
			r.issueIn(n, "warning", "W_UNKNOWN_FILE", "", fmt.Sprintf("الملف %s مو من ملفات العقد — تجاهلناه", n), 0, "")
		}
	}
	r.checkManifest(byName)
	if r.blocked {
		return nil
	}
	for _, sp := range specs {
		t := r.pkg.tables[sp.File()]
		if t == nil {
			continue
		}
		c := r.counts[sp.File()]
		c.Present, c.Rows = true, len(t.Rows)
		if err := r.runFile(sp, t); err != nil {
			return err
		}
	}
	// ملفات بالفهرس ما أشّر عليها صف — تنحفظ بالأرشيف حتى ما يضيع شي (٤)
	if r.fileIdx != nil {
		ids := make([]string, 0, len(r.fileIdx))
		for id := range r.fileIdx {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			fe := r.fileIdx[id]
			if r.usedFile[id] || fe.Missing {
				continue
			}
			if _, err := r.tx.ExecContext(r.ctx, `SAVEPOINT f`); err != nil {
				return err
			}
			folder := fe.Folder
			if !purposeRe.MatchString(folder) {
				folder = "other"
			}
			mark := len(r.fresh)
			if _, err := r.saveFile(id, "legacy", folder); err != nil {
				if _, e2 := r.tx.ExecContext(r.ctx, `ROLLBACK TO SAVEPOINT f`); e2 != nil {
					return e2
				}
				r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT f`)
				r.forgetFiles(mark)
				var re rowErr
				if !errors.As(dbErr(err), &re) { // خلل داخلي (مو صف غلط) — چان type assertion يطيّح السيرفر
					return err
				}
				r.issueIn("00_files.csv", "error", re.Code, re.Col, re.Msg, fe.Line, id)
				continue
			}
			r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT f`)
		}
	}
	return nil
}

var purposeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)

const applyLock int64 = 0x6c6567616379 // "legacy"

func (r *run) checkManifest(byName map[string]*fileSpec) {
	m := r.pkg.manifest
	if m == nil {
		r.issueIn("manifest.json", "warning", "B_NO_MANIFEST", "", "ماكو manifest.json — راح نفحص الملفات بلا مقارنة بالأعداد", 0, "")
		return
	}
	if v, _ := m["format_version"].(float64); v != 1 {
		r.issueIn("manifest.json", "block", "B_FORMAT_VERSION", "", fmt.Sprintf("نسخة ملف التصدير (%v) مو مدعومة — صدّر من جديد من النظام القديم", m["format_version"]), 0, "")
		return
	}
	if fs, ok := m["files"].([]any); ok {
		for _, f := range fs {
			fm, _ := f.(map[string]any)
			name, _ := fm["name"].(string)
			sha, _ := fm["sha256"].(string)
			t := r.pkg.tables[strings.ToLower(name)]
			if t == nil {
				if byName[strings.ToLower(name)] != nil {
					r.issueIn(name, "warning", "W_FILE_ABSENT", "", fmt.Sprintf("الملف %s مكتوب بالـmanifest بس مو بالحزمة", name), 0, "")
				}
				continue
			}
			if sha != "" && !strings.EqualFold(sha, t.SHA) {
				r.issueIn(name, "warning", "W_FILE_EDITED", "", fmt.Sprintf("الملف %s متعدل بعد التصدير — راح نفحصه كله", name), 0, "")
			}
			if rows, ok := fm["rows"].(float64); ok && int(rows) != len(t.Rows) && sha != "" && strings.EqualFold(sha, t.SHA) {
				r.issueIn(name, "warning", "W_ROWS_DIFFER", "", fmt.Sprintf("الملف %s: الـmanifest يگول %d صف ولگينا %d", name, int(rows), len(t.Rows)), 0, "")
			}
		}
	}
}

func (r *run) runFile(sp *fileSpec, t *table) error {
	r.cur, r.curCount, r.fallback = sp, r.counts[sp.File()], 0
	defer func() { r.cur = nil }()
	if t.Enc1256 {
		r.issue("warning", "W_ENCODING_1256", "", fmt.Sprintf("الملف %s مو UTF-8 — قريناه كـWindows-1256، تأكد من العربي", sp.File()), 0, "")
	}
	have := map[string]bool{}
	for _, h := range t.Header {
		have[h] = true
	}
	req := append([]string{"old_id"}, sp.Required...)
	if sp.Scope && sp.Live != nil {
		req = append(req, "scope")
	}
	for _, k := range req {
		if !have[k] {
			r.issue("block", "B_HEADER", k, fmt.Sprintf("الملف %s: العمود %s ناقص", sp.File(), k), 1, "")
		}
	}
	if r.curCount.Blocked {
		return nil // ملف ناقص عمود ينرفض كله (والتطبيق ينتظر تصحيحه)
	}
	if sp.Known != nil {
		known := map[string]bool{"old_id": true, "scope": true, "created_at": true}
		for _, k := range append(sp.Required, sp.Known...) {
			known[k] = true
		}
		for _, h := range t.Header {
			if !known[h] && h != "" {
				r.issue("warning", "W_UNKNOWN_COLUMN", h, fmt.Sprintf("العمود %s بالملف %s مو معروف — تجاهلناه", h, sp.File()), 1, "")
			}
		}
	}
	if sp.Salary && !r.by.IsOwner {
		return httpNotFound // ٠.٣ — ما يوصل أصلاً (الفعل للمالك بس)
	}
	if sp.Before != nil {
		if err := sp.Before(r, t); err != nil {
			return err
		}
		if r.curCount.Blocked {
			return nil
		}
	}
	seen := map[string]int{}
	for _, rw := range t.Rows {
		oid := rw.V["old_id"]
		if oid == "" {
			r.issue("error", "E_REQUIRED", "old_id", "العمود old_id لازم", rw.Line, "")
			r.curCount.Rejected++
			continue
		}
		if l, dup := seen[oid]; dup {
			r.issue("error", "E_DUP_OLD_ID", "old_id", fmt.Sprintf("%s مكرر بالملف (سطر %d)", oid, l), rw.Line, oid)
			r.curCount.Rejected++
			continue
		}
		seen[oid] = rw.Line
		if err := r.runRow(sp, rw); err != nil {
			return err
		}
	}
	if r.fallback > 0 {
		r.issue("warning", "W_ACTOR_FALLBACK", "", fmt.Sprintf("%d صف بلا صاحب بالقديم — انسجلوا باسمك", r.fallback), 0, "")
	}
	// ٧.٤: صف بالخريطة واختفى من الملف ← ينترك ويا تنبيه
	ent := sp.Entity
	var missing int
	rows, err := r.tx.QueryContext(r.ctx, `SELECT old_id FROM legacy_map WHERE entity = $1`, ent)
	if err != nil {
		return err
	}
	for rows.Next() {
		var o string
		rows.Scan(&o)
		if _, ok := seen[o]; !ok {
			missing++
		}
	}
	rows.Close()
	if missing > 0 {
		r.issue("warning", "W_MISSING_FROM_FILE", "", fmt.Sprintf("%d صف موجود بالجديد من نقل سابق واختفى من الملف — بقى مثل ما هو", missing), 0, "")
	}
	if sp.After != nil {
		return sp.After(r)
	}
	return nil
}

var httpNotFound = errors.New("not found")

func (r *run) runRow(sp *fileSpec, rw row) error {
	oid := rw.V["old_id"]
	c := &x{r: r, row: rw, OldID: oid, Hash: rowHash(rw.V)}
	if _, err := r.tx.ExecContext(r.ctx, `SAVEPOINT r`); err != nil {
		return err
	}
	mark := len(r.fresh)
	kind, err := r.rowBody(sp, c)
	if err != nil {
		// ROLLBACK TO يخلي الـSAVEPOINT عايش — RELEASE حتى ما تتكدس subtransactions بكل صف مرفوض
		// (مئات الصفوف المرفوضة = مئات subxact بمعاملة وحدة ← بطء Postgres)
		if _, e2 := r.tx.ExecContext(r.ctx, `ROLLBACK TO SAVEPOINT r`); e2 != nil {
			return e2
		}
		if _, e2 := r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT r`); e2 != nil {
			return e2
		}
		r.forgetFiles(mark)
		e := dbErr(err)
		var re rowErr
		if !errors.As(e, &re) {
			return err // خلل داخلي
		}
		msg := re.Msg
		// بروفة 12-07: الصف الحي اللي ينرفض ينحفظ بالأرشيف حتى ما يختفي (يبين بالبحث بالرقم القديم وبقصة الزبون)
		if !sp.Salary && sp.Num != 0 && r.archiveQuiet(sp, c) {
			msg += " — انحفظ بالأرشيف لحد ما يتصلّح"
			r.curCount.RejectedArchived++
		}
		r.issue("error", re.Code, re.Col, msg, rw.Line, oid)
		r.curCount.Rejected++
		if r.rejected[sp.Entity] == nil {
			r.rejected[sp.Entity] = map[string]string{}
		}
		r.rejected[sp.Entity][oid] = re.Msg
		return nil
	}
	if _, err := r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT r`); err != nil {
		return err
	}
	switch kind {
	case "created":
		r.curCount.Create++
	case "updated":
		r.curCount.Update++
	case "same":
		r.curCount.Same++
	case "linked", "matched":
		r.curCount.Link++
	case "archive", "archive_updated":
		r.curCount.Archive++
	case "archive_same":
		r.curCount.Same++
	case "rejected_pre":
		r.curCount.Rejected++
	}
	return nil
}

func (r *run) rowBody(sp *fileSpec, c *x) (string, error) {
	scope := ""
	if sp.Scope && sp.Live == nil {
		scope = strings.ToLower(c.v("scope"))
	} else if sp.Scope {
		scope = strings.ToLower(c.v("scope"))
		if scope != "live" && scope != "history" {
			return "", rerr("E_ENUM", "scope", "scope: «%s» مو من القيم المقبولة (live, history)", c.v("scope"))
		}
	}
	if k, ok := r.preDone[sp.Entity][c.OldID]; ok {
		if k == "created" {
			return "pre", nil
		}
		r.archiveQuiet(sp, c) // ابن انرفض ويا حجزه ← أرشيف
		return "rejected_pre", nil
	}
	existing, err := r.mapGet(sp.Entity, c.OldID)
	if err != nil {
		return "", err
	}
	c.Existing = existing
	if sp.Mode == "A" || scope == "history" || sp.Live == nil {
		if sp.Live == nil && sp.Mode != "A" && scope != "history" {
			r.notLive(sp)
		}
		if existing != nil && scope == "history" && sp.Mode == "I" {
			c.warn("W_CLOSED_IN_OLD", "scope", "%s انحسم بالقديم بعد النقل — كمّله بالجديد", c.OldID)
		}
		return r.archive(sp, c)
	}
	if sp.Mode == "I" && existing != nil {
		if existing.Hash != c.Hash {
			c.warn("W_IMMUTABLE_CHANGED", "", "%s %s تغيّر بالقديم بس بالجديد ما يتعدل — صحّحه بالجديد", sp.File(), c.OldID)
		}
		r.tx.ExecContext(r.ctx, `UPDATE legacy_map SET last_batch = $3, updated_at = now() WHERE entity = $1 AND old_id = $2`, sp.Entity, c.OldID, r.batch)
		return "same", nil
	}
	if sp.Mode == "U" && existing != nil && existing.Hash == c.Hash && !sp.AlwaysRun {
		r.tx.ExecContext(r.ctx, `UPDATE legacy_map SET last_batch = $3, updated_at = now() WHERE entity = $1 AND old_id = $2`, sp.Entity, c.OldID, r.batch)
		return "same", nil
	}
	o, err := sp.Live(r, c)
	if err != nil {
		return "", err
	}
	if o.Kind == "archive" {
		return r.archive(sp, c)
	}
	if o.ID != "" {
		if existing != nil {
			o.Created = existing.Created
		}
		if err := r.mapPut(sp.Entity, c.OldID, o, c.Hash); err != nil {
			return "", err
		}
		// كان مرفوض ومحفوظ بالأرشيف بنقل سابق ← هسه انتقل للحي: صف الأرشيف يبقى (ماكو حذف) بس عنوانه يگول وين صار
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE legacy_records SET title_ar = left('↪️ انتقل للجديد — ' || title_ar, 300), data = data || '{"moved_live": true}', batch_id = $3, updated_at = now()
			WHERE entity = $1 AND old_id = $2 AND NOT (data ? 'moved_live')`, sp.Entity, c.OldID, r.batch); err != nil {
			return "", err
		}
	}
	return o.Kind, nil
}

// archiveQuiet يكتب الصف بالأرشيف بـSAVEPOINT وحده — فشله ما يأثر (يرجع false).
func (r *run) archiveQuiet(sp *fileSpec, c *x) bool {
	if _, err := r.tx.ExecContext(r.ctx, `SAVEPOINT aq`); err != nil {
		return false
	}
	mark := len(r.fresh)
	if _, err := r.archive(sp, c); err != nil {
		r.tx.ExecContext(r.ctx, `ROLLBACK TO SAVEPOINT aq`)
		r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT aq`)
		r.forgetFiles(mark)
		return false
	}
	r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT aq`)
	return true
}

// forgetFiles (مراجعة 12-07) الملفات اللي انحفظت بعد mark وبعدها الـSAVEPOINT رجع: صف files وlegacy_map
// انمسحوا ويا الرجوع، فلازم تطلع من الكاش — وإلا الصف اللي بعده (أو أرشيف نفس الصف المرفوض)
// ياخذ معرّف ملف مو موجود (file_ids بالأرشيف بلا FK = ملف ضايع ساكت).
func (r *run) forgetFiles(mark int) {
	for _, oid := range r.fresh[mark:] {
		delete(r.saved, oid)
	}
	r.fresh = r.fresh[:mark]
}

func (r *run) notLive(sp *fileSpec) {
	if r.curCount.LiveYet {
		return
	}
	if !sp.warnedNotLive {
		sp.warnedNotLive = true
		r.issue("warning", "W_ARCHIVE_ONLY", "", fmt.Sprintf("الملف %s للحين ينحفظ بالأرشيف بس (يبين بقصة الزبون/الموظف والبحث بالرقم القديم) — نقله للجداول الحية بنسخة المستورد الجاية", sp.File()), 0, "")
	}
}

// archive يكتب/يحدّث صف الأرشيف (legacy_records) — صفوف history والملفات A.
func (r *run) archive(sp *fileSpec, c *x) (string, error) {
	data := map[string]any{}
	for k, v := range c.row.V {
		if v != "" && !secretCols[k] {
			data[k] = v
		}
	}
	title := r.autoTitle(sp, c)
	if sp.Title != nil {
		title = sp.Title(c)
	}
	code := ""
	for _, k := range []string{"code", "quotation_number", "accounting_code", "number", "customer_code"} {
		if c.v(k) != "" {
			code = c.v(k)
			break
		}
	}
	var occurred any
	for _, k := range []string{"created_at", "performed_at", "started_at", "paid_at", "date", "day", "start_date", "work_date", "pressed_at", "taken_at", "at"} {
		if v := c.v(k); v != "" {
			if t, err := parseTS(k, v); err == nil {
				occurred = clock.Format(bdDay(t))
				break
			}
		}
	}
	var cust, acc any
	for _, k := range []string{"customer_old_id"} {
		if v := c.v(k); v != "" {
			if m, _ := r.mapGet("customers", v); m != nil {
				cust = m.ID
			} else if m, _ := r.mapGet("gps_customers", v); m != nil {
				cust = m.ID
			}
		}
	}
	if cust == nil && c.v("booking_old_id") != "" {
		r.tx.QueryRowContext(r.ctx, `SELECT customer_id FROM legacy_records WHERE entity = 'bookings' AND old_id = $1`, c.v("booking_old_id")).Scan(&cust)
		if cust == nil {
			if m, _ := r.mapGet("bookings", c.v("booking_old_id")); m != nil {
				r.tx.QueryRowContext(r.ctx, `SELECT customer_id FROM bookings WHERE id::text = $1`, m.ID).Scan(&cust)
			}
		}
	}
	for _, k := range []string{"employee_old_id", "subject_old_id", "driver_old_id", "assigned_to_old_id"} {
		if v := c.v(k); v != "" {
			if m, _ := r.mapGet("employees", v); m != nil {
				acc = m.ID
				break
			}
		}
	}
	fileIDs := []string{}
	for k, v := range c.row.V {
		if v == "" || !(strings.HasSuffix(k, "file_old_id") || strings.HasSuffix(k, "file_old_ids")) {
			continue
		}
		for _, fid := range splitList(v) {
			purpose := "archive"
			if fe, ok := r.fileIdx[fid]; ok && purposeRe.MatchString(fe.Folder) {
				purpose = fe.Folder
			}
			id, err := r.saveFile(fid, "legacy", purpose)
			if err != nil {
				c.warn("W_FILE_SKIPPED", k, "ملف %s ما انحفظ ويا الأرشيف: %s", fid, dbErr(err).Error())
				continue
			}
			fileIDs = append(fileIDs, id)
		}
	}
	sort.Strings(fileIDs)
	var parentEnt, parentID any
	for _, k := range []string{"booking_old_id", "quotation_old_id", "project_old_id", "credit_old_id", "complaint_old_id", "vehicle_old_id", "device_old_id", "supplier_old_id"} {
		if v := c.v(k); v != "" {
			parentEnt, parentID = strings.TrimSuffix(k, "_old_id")+"s", v
			break
		}
	}
	dj, _ := json.Marshal(data)
	var prevHash, prevTitle string
	err := r.tx.QueryRowContext(r.ctx, `SELECT row_hash, title_ar FROM legacy_records WHERE entity = $1 AND old_id = $2`, sp.Entity, c.OldID).Scan(&prevHash, &prevTitle)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if prevHash == c.Hash {
		if t := cut(title, 300); t != prevTitle && !strings.HasPrefix(prevTitle, "↪️") {
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE legacy_records SET title_ar = $3, updated_at = now() WHERE entity = $1 AND old_id = $2`, sp.Entity, c.OldID, t); err != nil {
				return "", err
			}
		}
		return "archive_same", nil
	}
	_, err = r.tx.ExecContext(r.ctx, `INSERT INTO legacy_records (entity, old_id, old_code, title_ar, occurred_on, customer_id, account_id, parent_entity, parent_old_id, file_ids, data, row_hash, batch_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (entity, old_id) DO UPDATE SET old_code = EXCLUDED.old_code, title_ar = EXCLUDED.title_ar, occurred_on = EXCLUDED.occurred_on,
			customer_id = COALESCE(EXCLUDED.customer_id, legacy_records.customer_id), account_id = COALESCE(EXCLUDED.account_id, legacy_records.account_id),
			parent_entity = EXCLUDED.parent_entity, parent_old_id = EXCLUDED.parent_old_id, file_ids = EXCLUDED.file_ids,
			data = EXCLUDED.data, row_hash = EXCLUDED.row_hash, batch_id = EXCLUDED.batch_id, updated_at = now()`,
		sp.Entity, c.OldID, nz(code), cut(title, 300), occurred, cust, acc, parentEnt, parentID, pq.Array(fileIDs), dj, c.Hash, r.batch)
	if err != nil {
		return "", err
	}
	if prevHash != "" {
		return "archive_updated", nil
	}
	return "archive", nil
}

// secretCols (مراجعة 12-07) أعمدة بيها كلمات سر أو مفاتيح دخول — ما تنحفظ بالأرشيف أبداً حتى لو
// تصدير قديم طلّعها (credentials_message = يوزر/باسورد منصة التتبع مال الزبون؛ العقد ٠.٢).
var secretCols = map[string]bool{"credentials_message": true, "password": true, "password_hash": true, "command_password": true, "token": true, "api_key": true}

// record تدقيق التطبيق: سطر لكل ملف ووحد للدفعة (٧.٣ ٦).
func (r *run) auditFiles() error {
	names := make([]string, 0, len(r.counts))
	for n, c := range r.counts {
		if c.Present {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		c := r.counts[n]
		if err := audit.Record(r.ctx, r.tx, audit.FromActor(r.by, audit.Entry{Action: ActImport, TargetType: "legacy_file", TargetID: n,
			Changes: map[string]any{"batch": r.batch, "rows": c.Rows, "create": c.Create, "update": c.Update, "same": c.Same, "link": c.Link, "archive": c.Archive, "rejected": c.Rejected}})); err != nil {
			return err
		}
	}
	return nil
}

// autoTitle عنوان مقروء لصف الأرشيف (بروفة 12-07: كانت معرّفات خام): الاسم/العنوان + الموظف + المبلغ + الرقم + السنة.
func (r *run) autoTitle(sp *fileSpec, c *x) string {
	parts := []string{sp.TitleAr}
	for _, k := range []string{"name", "title", "customer_name", "product_name", "external_name", "purpose", "kind", "description", "reason", "problem_description"} {
		if v := strings.TrimSpace(c.v(k)); v != "" {
			parts = append(parts, cut(v, 60))
			break
		}
	}
	for _, k := range []string{"employee_old_id", "subject_old_id", "driver_old_id", "requested_by_old_id"} {
		if v := c.v(k); v != "" {
			if m, _ := r.mapGet("employees", v); m != nil {
				var n string
				r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, m.ID).Scan(&n)
				if n != "" {
					parts = append(parts, "· "+n)
				}
			}
			break
		}
	}
	for _, k := range []string{"amount", "balance", "net_total", "grand_total", "price", "total_price"} {
		if v := c.v(k); v != "" {
			if n, err := parseMoney(k, v); err == nil {
				parts = append(parts, "· "+fmtMoney(n)+" د.ع")
				break
			}
		}
	}
	for _, k := range []string{"code", "quotation_number", "number", "accounting_code", "subscription_type", "year"} {
		if v := c.v(k); v != "" {
			parts = append(parts, "· "+v)
			break
		}
	}
	if len(parts) == 1 {
		parts = append(parts, c.OldID)
	}
	return strings.Join(parts, " ")
}
