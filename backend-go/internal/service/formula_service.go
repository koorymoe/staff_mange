package service

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/formula"
	"staffmange-api/internal/repository"
)

// ═══ 🧮 المعادلات (دازاي 12-13) ═══
// «المعادلات اريدها تكون ادخال يدوي من النظام… كل جزء من النظام يكون بمعادلة… تشمل اف وايلس».
// الخدمة: حفظ المعادلات بنسخ، تجربتها على سجلات حقيقية، وحسابها لأي سجل بأي قسم.
// المعادلة تقرا بس — ما تكتب ولا تغيّر شي بالقاعدة، والتنبيه (notify) يبلّغ المالك والمدير.

type FormulaService struct {
	db    *sqlx.DB
	notif *repository.NotificationRepository
	now   func() time.Time
	agent *MatrixAgent
	// draft بديل ماتركس بالاختبار: ياخذ الطلب والأدوات ويرجّع الجواب
	draft func(task string, tools []agentTool) (string, error)
}

func NewFormulaService(db *sqlx.DB, notif *repository.NotificationRepository) *FormulaService {
	return &FormulaService{db: db, notif: notif, now: time.Now}
}

var (
	ErrFormulaNotFound = errors.New("المعادلة غير موجودة")
	ErrFormulaModule   = errors.New("القسم غير موجود")
)

// FormulaInvalid خطأ بالمعادلة نفسها (يرجع للواجهة بمكانه).
type FormulaInvalid struct{ E *formula.Error }

func (e *FormulaInvalid) Error() string { return e.E.Error() }

type Formula struct {
	ID          string     `db:"id" json:"id"`
	Module      string     `db:"module" json:"module"`
	Name        string     `db:"name" json:"name"`
	Description *string    `db:"description" json:"description"`
	Expression  string     `db:"expression" json:"expression"`
	ResultType  string     `db:"resultType" json:"resultType"`
	Enabled     bool       `db:"enabled" json:"enabled"`
	Notify      bool       `db:"notify" json:"notify"`
	Direction   *string    `db:"direction" json:"direction"` // up: الأعلى أحسن · down: الأقل أحسن (لمقاس الوحدات)
	Version     int        `db:"version" json:"version"`
	SortOrder   int        `db:"sortOrder" json:"sortOrder"`
	CreatedByID *string    `db:"createdById" json:"-"`
	UpdatedByID *string    `db:"updatedById" json:"-"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time  `db:"updatedAt" json:"updatedAt"`
	ArchivedAt  *time.Time `db:"archivedAt" json:"archivedAt,omitempty"`
	ArchivedBy  *string    `db:"archivedById" json:"-"`
	UpdatedBy   *string    `db:"updatedByName" json:"updatedBy"`
	Uses        []string   `db:"-" json:"uses"`
	Error       string     `db:"-" json:"error,omitempty"` // المعادلة صارت غلط (خانة انشالت مثلاً)
}

type FormulaVersion struct {
	ID         string    `db:"id" json:"id"`
	FormulaID  string    `db:"formulaId" json:"formulaId"`
	Version    int       `db:"version" json:"version"`
	Name       string    `db:"name" json:"name"`
	Expression string    `db:"expression" json:"expression"`
	ResultType string    `db:"resultType" json:"resultType"`
	Note       *string   `db:"note" json:"note"`
	Source     string    `db:"source" json:"source"`
	ByID       *string   `db:"byId" json:"-"`
	ByName     *string   `db:"byName" json:"byName"`
	CreatedAt  time.Time `db:"createdAt" json:"createdAt"`
}

// FormulaInput ما يكتبه المالك.
type FormulaInput struct {
	Module      string `json:"module"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Expression  string `json:"expression"`
	ResultType  string `json:"resultType"`
	Enabled     *bool  `json:"enabled"`
	Notify      bool   `json:"notify"`
	Direction   string `json:"direction"` // "" | up | down
	Note        string `json:"note"`
}

const formulaCols = `f.id, f.module, f.name, f.description, f.expression, f."resultType", f.enabled, f.notify, f.direction, f.version, f."sortOrder",
	f."createdById", f."updatedById", f."createdAt", f."updatedAt", f."archivedAt", f."archivedById", e.name AS "updatedByName"`
const formulaFrom = ` FROM "Formula" f LEFT JOIN "Employee" e ON e.id = f."updatedById"`

// ─── الأقسام ───

type FormulaModuleInfo struct {
	*formula.Module
	Count   int `json:"count"`
	Enabled int `json:"enabled"`
}

type FormulaCatalog struct {
	Modules     []FormulaModuleInfo `json:"modules"`
	Funcs       []formula.FuncDoc   `json:"funcs"`
	ResultTypes []map[string]string `json:"resultTypes"`
}

func (s *FormulaService) Catalog() (*FormulaCatalog, error) {
	type cnt struct {
		Module  string `db:"module"`
		Count   int    `db:"n"`
		Enabled int    `db:"en"`
	}
	var cs []cnt
	if err := s.db.Select(&cs, `SELECT module, COUNT(*) AS n, COUNT(*) FILTER (WHERE enabled) AS en FROM "Formula" WHERE "archivedAt" IS NULL GROUP BY module`); err != nil {
		return nil, err
	}
	by := map[string]cnt{}
	for _, c := range cs {
		by[c.Module] = c
	}
	out := &FormulaCatalog{Funcs: formula.Funcs()}
	for _, m := range formula.Modules() {
		out.Modules = append(out.Modules, FormulaModuleInfo{Module: m, Count: by[m.Key].Count, Enabled: by[m.Key].Enabled})
	}
	for _, t := range formula.ResultTypes {
		out.ResultTypes = append(out.ResultTypes, map[string]string{"key": t, "label": formula.TypeLabels[t]})
	}
	return out, nil
}

func module(key string) (*formula.Module, error) {
	m := formula.ModuleByKey(key)
	if m == nil {
		return nil, ErrFormulaModule
	}
	return m, nil
}

// compile يترجم على خانات القسم ويرجّع خطأ مفهوم مع اقتراح أقرب خانة.
func compileFor(m *formula.Module, expr string) (*formula.Program, error) {
	p, err := formula.Compile(expr, m.Known, m.FieldNames())
	if err != nil {
		var fe *formula.Error
		if errors.As(err, &fe) {
			if fe.Unknown != "" {
				if sug := formula.Closest(fe.Unknown, m.FieldNames()); sug != "" {
					fe.Suggest = sug
					fe.Msg += "، تقصد «" + sug + "»؟"
				}
			}
			return nil, &FormulaInvalid{E: fe}
		}
		return nil, err
	}
	return p, nil
}

// ─── القائمة والحفظ ───

func (s *FormulaService) List(moduleKey string, withArchived bool) ([]Formula, error) {
	q := `SELECT ` + formulaCols + formulaFrom + ` WHERE ($1 = '' OR f.module = $1)`
	if !withArchived {
		q += ` AND f."archivedAt" IS NULL`
	}
	q += ` ORDER BY f.module, f."sortOrder", f."createdAt"`
	rows := []Formula{}
	if err := s.db.Select(&rows, q, moduleKey); err != nil {
		return nil, err
	}
	for i := range rows {
		s.annotate(&rows[i])
	}
	return rows, nil
}

func (s *FormulaService) annotate(f *Formula) {
	f.Uses = []string{}
	m := formula.ModuleByKey(f.Module)
	if m == nil {
		f.Error = "القسم ما موجود بعد"
		return
	}
	p, err := compileFor(m, f.Expression)
	if err != nil {
		f.Error = err.Error()
		return
	}
	for _, r := range p.Refs() {
		if fd := m.FieldByNorm(r); fd != nil {
			f.Uses = append(f.Uses, fd.Name)
		}
	}
}

func (s *FormulaService) Get(id string) (*Formula, error) {
	var f Formula
	if err := s.db.Get(&f, `SELECT `+formulaCols+formulaFrom+` WHERE f.id = $1`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFormulaNotFound
		}
		return nil, err
	}
	s.annotate(&f)
	return &f, nil
}

func (s *FormulaService) Versions(id string) ([]FormulaVersion, error) {
	rows := []FormulaVersion{}
	err := s.db.Select(&rows, `SELECT v.*, e.name AS "byName" FROM "FormulaVersion" v LEFT JOIN "Employee" e ON e.id = v."byId"
		WHERE v."formulaId" = $1 ORDER BY v.version DESC`, id)
	return rows, err
}

func validResultType(t string) bool {
	for _, x := range formula.ResultTypes {
		if x == t {
			return true
		}
	}
	return false
}

func (in *FormulaInput) clean() (*formula.Module, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Note = strings.TrimSpace(in.Note)
	in.Expression = strings.TrimSpace(in.Expression)
	if in.ResultType == "" {
		in.ResultType = formula.TNum
	}
	m, err := module(in.Module)
	if err != nil {
		return nil, err
	}
	switch {
	case len([]rune(in.Name)) < 2 || len([]rune(in.Name)) > 80:
		return nil, errors.New("اسم المعادلة من ٢ لـ٨٠ حرف")
	case len([]rune(in.Description)) > 500:
		return nil, errors.New("الوصف طويل — الحد ٥٠٠ حرف")
	case len([]rune(in.Note)) > 300:
		return nil, errors.New("الملاحظة طويلة — الحد ٣٠٠ حرف")
	case !validResultType(in.ResultType):
		return nil, errors.New("نوع النتيجة غير معروف")
	case in.Notify && in.ResultType != formula.TBool:
		return nil, errors.New("التنبيه يشتغل بس ويا معادلة نتيجتها صح/غلط")
	case in.Direction != "" && in.Direction != formula.DirUp && in.Direction != formula.DirDown:
		return nil, errors.New("اتجاه الأحسن: أعلى أو أقل")
	}
	if _, err := compileFor(m, in.Expression); err != nil {
		return nil, err
	}
	return m, nil
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func uniqueViolation(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23505"
}

var ErrFormulaDupName = errors.New("أكو معادلة بنفس الاسم بهذا القسم — اختار اسم ثاني")

// Create معادلة جديدة + نسختها الأولى. source: manual | matrix.
func (s *FormulaService) Create(actor string, in FormulaInput, source string) (*Formula, error) {
	if _, err := in.clean(); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var id string
	err = tx.Get(&id, `INSERT INTO "Formula"(module, name, description, expression, "resultType", enabled, notify, direction, "sortOrder", "createdById", "updatedById")
		VALUES ($1, $2, $3, $4, $5, $6, $7, $9, COALESCE((SELECT MAX("sortOrder") + 1 FROM "Formula" WHERE module = $1), 0), $8, $8) RETURNING id`,
		in.Module, in.Name, nullStr(in.Description), in.Expression, in.ResultType, enabled, in.Notify, nullStr(actor), nullStr(in.Direction))
	if err != nil {
		if uniqueViolation(err) {
			return nil, ErrFormulaDupName
		}
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO "FormulaVersion"("formulaId", version, name, expression, "resultType", note, source, "byId")
		VALUES ($1, 1, $2, $3, $4, $5, $6, $7)`, id, in.Name, in.Expression, in.ResultType, nullStr(in.Note), source, nullStr(actor)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(id)
}

// Update يعدّل. إذا تغيّر الاسم أو المعادلة أو النوع تنحفظ نسخة جديدة.
func (s *FormulaService) Update(actor, id string, in FormulaInput, source string) (*Formula, error) {
	cur, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if cur.ArchivedAt != nil {
		return nil, errors.New("المعادلة مؤرشفة")
	}
	in.Module = cur.Module
	if _, err := in.clean(); err != nil {
		return nil, err
	}
	enabled := cur.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	changed := in.Name != cur.Name || in.Expression != cur.Expression || in.ResultType != cur.ResultType
	ver := cur.Version
	if changed {
		ver++
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`UPDATE "Formula" SET name = $2, description = $3, expression = $4, "resultType" = $5, enabled = $6, notify = $7,
		version = $8, "updatedById" = $9, "updatedAt" = now(), direction = $11 WHERE id = $1 AND version = $10 AND "archivedAt" IS NULL`,
		id, in.Name, nullStr(in.Description), in.Expression, in.ResultType, enabled, in.Notify, ver, nullStr(actor), cur.Version, nullStr(in.Direction))
	if err != nil {
		if uniqueViolation(err) {
			return nil, ErrFormulaDupName
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errors.New("المعادلة تعدّلت من مكان ثاني هسه — حدّث الصفحة")
	}
	if changed {
		if _, err := tx.Exec(`INSERT INTO "FormulaVersion"("formulaId", version, name, expression, "resultType", note, source, "byId")
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, ver, in.Name, in.Expression, in.ResultType, nullStr(in.Note), source, nullStr(actor)); err != nil {
			return nil, err
		}
	}
	if !in.Notify || !enabled {
		_, _ = tx.Exec(`UPDATE "FormulaAlert" SET active = false, "clearedAt" = now() WHERE "formulaId" = $1 AND active`, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(id)
}

func (s *FormulaService) SetEnabled(actor, id string, on bool) (*Formula, error) {
	res, err := s.db.Exec(`UPDATE "Formula" SET enabled = $2, "updatedById" = $3, "updatedAt" = now() WHERE id = $1 AND "archivedAt" IS NULL`, id, on, nullStr(actor))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrFormulaNotFound
	}
	if !on {
		_, _ = s.db.Exec(`UPDATE "FormulaAlert" SET active = false, "clearedAt" = now() WHERE "formulaId" = $1 AND active`, id)
	}
	return s.Get(id)
}

// Archive يشيلها من الشغل (ماكو حذف — تبقى بنسخها).
func (s *FormulaService) Archive(actor, id string) error {
	res, err := s.db.Exec(`UPDATE "Formula" SET "archivedAt" = now(), "archivedById" = $2, enabled = false, "updatedAt" = now() WHERE id = $1 AND "archivedAt" IS NULL`, id, nullStr(actor))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrFormulaNotFound
	}
	_, _ = s.db.Exec(`UPDATE "FormulaAlert" SET active = false, "clearedAt" = now() WHERE "formulaId" = $1 AND active`, id)
	return nil
}

// Restore يرجّع نسخة قديمة (كنسخة جديدة — التاريخ ما ينمسح).
func (s *FormulaService) Restore(actor, id string, version int) (*Formula, error) {
	cur, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	var v FormulaVersion
	if err := s.db.Get(&v, `SELECT v.*, NULL::text AS "byName" FROM "FormulaVersion" v WHERE v."formulaId" = $1 AND v.version = $2`, id, version); err != nil {
		return nil, errors.New("النسخة غير موجودة")
	}
	desc := ""
	if cur.Description != nil {
		desc = *cur.Description
	}
	notify := cur.Notify && v.ResultType == formula.TBool
	return s.Update(actor, id, FormulaInput{Name: v.Name, Description: desc, Expression: v.Expression, ResultType: v.ResultType,
		Notify: notify, Note: fmt.Sprintf("رجوع للنسخة %d", version)}, "restore")
}

// Reorder يرتّب معادلات القسم.
func (s *FormulaService) Reorder(moduleKey string, ids []string) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE "Formula" SET "sortOrder" = $3 WHERE id = $1 AND module = $2`, id, moduleKey, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ─── السجلات والحساب ───

// FormulaRecord سجل بالقسم.
type FormulaRecord struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Code  string `json:"code"`
	vars  map[string]formula.Value
}

// FormulaResult نتيجة معادلة على سجل.
type FormulaResult struct {
	FormulaID  string `json:"formulaId,omitempty"`
	Name       string `json:"name,omitempty"`
	ResultType string `json:"resultType"`
	Value      any    `json:"value"`
	Display    string `json:"display"`
	Error      string `json:"error,omitempty"`
	ErrorAt    *int   `json:"errorAt,omitempty"`
}

func (s *FormulaService) today() time.Time {
	return s.now().UTC().Add(3 * time.Hour)
}

// loadRecords يجيب السجلات بالخانات المطلوبة بس. id فاضي = أول limit سجل (ويا بحث q).
func (s *FormulaService) loadRecords(m *formula.Module, need []string, id, q string, limit int) ([]FormulaRecord, error) {
	fields := []*formula.Field{}
	seen := map[string]bool{}
	for _, n := range need {
		if fd := m.FieldByNorm(formula.Norm(n)); fd != nil && !seen[fd.Name] {
			seen[fd.Name] = true
			fields = append(fields, fd)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `SELECT t.id::text AS "__id", (%s)::text AS "__title", (%s)::text AS "__code"`, m.Title, m.Code)
	for i, fd := range fields {
		fmt.Fprintf(&b, `, (%s) AS "f%d"`, fd.SQL, i)
	}
	fmt.Fprintf(&b, ` FROM %s WHERE (%s)`, m.From, m.Where)
	args := []any{}
	if id != "" {
		args = append(args, id)
		fmt.Fprintf(&b, ` AND t.id::text = $%d`, len(args))
	}
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+q+"%")
		fmt.Fprintf(&b, ` AND (%s) ILIKE $%d`, m.Search, len(args))
	}
	fmt.Fprintf(&b, ` ORDER BY %s LIMIT %d`, m.Order, limit)
	rows, err := s.db.Queryx(b.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("قراءة قسم %s: %w", m.Key, err)
	}
	defer rows.Close()
	out := []FormulaRecord{}
	for rows.Next() {
		vals, err := rows.SliceScan()
		if err != nil {
			return nil, err
		}
		r := FormulaRecord{ID: asString(vals[0]), Title: asString(vals[1]), Code: asString(vals[2]), vars: map[string]formula.Value{}}
		for i, fd := range fields {
			r.vars[formula.Norm(fd.Name)] = toValue(fd.Type, vals[3+i])
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	case string:
		return x
	}
	return fmt.Sprint(v)
}

func toValue(typ string, v any) formula.Value {
	if v == nil {
		return formula.Null()
	}
	switch typ {
	case formula.TNum, formula.TMoney, formula.TPct:
		switch x := v.(type) {
		case float64:
			return formula.Num(x)
		case int64:
			return formula.Num(float64(x))
		case []byte:
			if n, err := strconv.ParseFloat(string(x), 64); err == nil {
				return formula.Num(n)
			}
		case string:
			if n, err := strconv.ParseFloat(x, 64); err == nil {
				return formula.Num(n)
			}
		}
		return formula.Null()
	case formula.TBool:
		if b, ok := v.(bool); ok {
			return formula.Bool(b)
		}
		return formula.Null()
	case formula.TDate:
		if t, ok := v.(time.Time); ok {
			return formula.Date(t)
		}
		return formula.Null()
	}
	return formula.Str(asString(v))
}

// Display عرض النتيجة حسب نوعها.
func formulaDisplay(typ string, v formula.Value) string {
	if v.IsNull() {
		return "—"
	}
	switch typ {
	case formula.TMoney:
		if v.K == formula.KNum {
			return groupThousands(math.Round(v.N)) + " د.ع"
		}
	case formula.TPct:
		if v.K == formula.KNum {
			return strconv.FormatFloat(math.Round(v.N*10)/10, 'f', -1, 64) + "٪"
		}
	case formula.TNum:
		if v.K == formula.KNum {
			if v.N == math.Trunc(v.N) {
				return groupThousands(v.N)
			}
			return strconv.FormatFloat(math.Round(v.N*100)/100, 'f', -1, 64)
		}
	}
	return v.String()
}

func groupThousands(n float64) string {
	neg := n < 0
	s := strconv.FormatInt(int64(math.Abs(n)), 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// typeOK النتيجة تطابق النوع المعلن؟
func typeOK(typ string, v formula.Value) string {
	if v.IsNull() {
		return ""
	}
	want := map[string]formula.Kind{formula.TNum: formula.KNum, formula.TMoney: formula.KNum, formula.TPct: formula.KNum,
		formula.TText: formula.KStr, formula.TColor: formula.KStr, formula.TBool: formula.KBool, formula.TDate: formula.KDate}[typ]
	if typ == formula.TText {
		return "" // النص يقبل أي شي (ينعرض كنص)
	}
	if v.K != want {
		return fmt.Sprintf("النتيجة طلعت %s بس نوع المعادلة «%s»", v.KindName(), formula.TypeLabels[typ])
	}
	if typ == formula.TColor && colorOf(v.S) == "" {
		return "اللون لازم يكون: أحمر · أصفر · أخضر · أزرق · رمادي"
	}
	return ""
}

func colorOf(s string) string {
	switch formula.Norm(strings.TrimSpace(s)) {
	case "احمر", "red":
		return "red"
	case "اصفر", "yellow":
		return "yellow"
	case "اخضر", "green":
		return "green"
	case "ازرق", "blue":
		return "blue"
	case "رمادي", "gray":
		return "gray"
	}
	return ""
}

func (s *FormulaService) evalOne(p *formula.Program, typ string, r FormulaRecord) FormulaResult {
	res := FormulaResult{ResultType: typ}
	v, err := p.Eval(formula.Env{Vars: r.vars, Today: s.today()})
	if err != nil {
		res.Error = err.Error()
		var fe *formula.Error
		if errors.As(err, &fe) && fe.Pos >= 0 {
			pos := fe.Pos
			res.ErrorAt = &pos
		}
		res.Display = "⚠️"
		return res
	}
	if msg := typeOK(typ, v); msg != "" {
		res.Error = msg
		res.Display = "⚠️"
		return res
	}
	res.Value = v.JSON()
	if typ == formula.TColor && v.K == formula.KStr {
		res.Value = colorOf(v.S)
	}
	res.Display = formulaDisplay(typ, v)
	return res
}

// FormulaTest نتيجة تجربة.
type FormulaTest struct {
	OK      bool               `json:"ok"`
	Error   *formula.Error     `json:"error,omitempty"`
	Uses    []string           `json:"uses"`
	Records []FormulaTestEntry `json:"records"`
}

type FormulaTestEntry struct {
	FormulaRecord
	Inputs map[string]string `json:"inputs"`
	FormulaResult
}

// Test يترجم ويحسب على سجل محدد أو أول limit سجلات.
func (s *FormulaService) Test(moduleKey, expr, resultType, recordID string, limit int) (*FormulaTest, error) {
	m, err := module(moduleKey)
	if err != nil {
		return nil, err
	}
	if resultType == "" {
		resultType = formula.TNum
	}
	if !validResultType(resultType) {
		return nil, errors.New("نوع النتيجة غير معروف")
	}
	out := &FormulaTest{Uses: []string{}, Records: []FormulaTestEntry{}}
	p, err := compileFor(m, expr)
	if err != nil {
		var fi *FormulaInvalid
		if errors.As(err, &fi) {
			out.Error = fi.E
			return out, nil
		}
		return nil, err
	}
	for _, r := range p.Refs() {
		if fd := m.FieldByNorm(r); fd != nil {
			out.Uses = append(out.Uses, fd.Name)
		}
	}
	if limit <= 0 || limit > 50 {
		limit = 8
	}
	recs, err := s.loadRecords(m, out.Uses, recordID, "", limit)
	if err != nil {
		return nil, err
	}
	out.OK = true
	for _, r := range recs {
		e := FormulaTestEntry{FormulaRecord: r, Inputs: map[string]string{}, FormulaResult: s.evalOne(p, resultType, r)}
		for _, u := range out.Uses {
			fd := m.FieldByNorm(formula.Norm(u))
			e.Inputs[u] = formulaDisplay(fd.Type, r.vars[formula.Norm(u)])
		}
		if e.Error != "" {
			out.OK = false
		}
		out.Records = append(out.Records, e)
	}
	return out, nil
}

// Records سجلات القسم للاختيار (بحث).
func (s *FormulaService) Records(moduleKey, q string) ([]FormulaRecord, error) {
	m, err := module(moduleKey)
	if err != nil {
		return nil, err
	}
	return s.loadRecords(m, nil, "", q, 30)
}

type enabledFormula struct {
	Formula
	prog *formula.Program
}

func (s *FormulaService) enabled(m *formula.Module, onlyNotify bool) ([]enabledFormula, []string, error) {
	fs := []Formula{}
	q := `SELECT ` + formulaCols + formulaFrom + ` WHERE f.module = $1 AND f.enabled AND f."archivedAt" IS NULL`
	if onlyNotify {
		q += ` AND f.notify`
	}
	if err := s.db.Select(&fs, q+` ORDER BY f."sortOrder", f."createdAt"`, m.Key); err != nil {
		return nil, nil, err
	}
	out := []enabledFormula{}
	need := map[string]bool{}
	for _, f := range fs {
		ef := enabledFormula{Formula: f}
		if p, err := compileFor(m, f.Expression); err == nil {
			ef.prog = p
			for _, r := range p.Refs() {
				need[r] = true
			}
		} else {
			ef.Error = err.Error()
		}
		out = append(out, ef)
	}
	names := []string{}
	for n := range need {
		names = append(names, n)
	}
	sort.Strings(names)
	return out, names, nil
}

func (s *FormulaService) resultsFor(fs []enabledFormula, r FormulaRecord) []FormulaResult {
	out := []FormulaResult{}
	for _, f := range fs {
		var res FormulaResult
		if f.prog == nil {
			res = FormulaResult{ResultType: f.ResultType, Display: "⚠️", Error: f.Error}
		} else {
			res = s.evalOne(f.prog, f.ResultType, r)
		}
		res.FormulaID, res.Name = f.ID, f.Name
		out = append(out, res)
	}
	return out
}

// RecordResults كل المعادلات المفعّلة بالقسم محسوبة على سجل — هذا الي تعرضه بطاقة السجل.
type RecordResults struct {
	Module  string          `json:"module"`
	Record  *FormulaRecord  `json:"record"`
	Results []FormulaResult `json:"results"`
}

func (s *FormulaService) RecordResults(moduleKey, recordID string) (*RecordResults, error) {
	m, err := module(moduleKey)
	if err != nil {
		return nil, err
	}
	fs, need, err := s.enabled(m, false)
	if err != nil {
		return nil, err
	}
	out := &RecordResults{Module: m.Key, Results: []FormulaResult{}}
	if len(fs) == 0 {
		return out, nil
	}
	recs, err := s.loadRecords(m, need, recordID, "", 1)
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return out, nil
	}
	out.Record = &recs[0]
	out.Results = s.resultsFor(fs, recs[0])
	return out, nil
}

// FormulaSheet كل السجلات × كل المعادلات (جدول النتائج).
type FormulaSheet struct {
	Formulas []Formula         `json:"formulas"`
	Rows     []FormulaSheetRow `json:"rows"`
}

type FormulaSheetRow struct {
	FormulaRecord
	Results []FormulaResult `json:"results"`
}

func (s *FormulaService) Sheet(moduleKey, q string, limit int) (*FormulaSheet, error) {
	m, err := module(moduleKey)
	if err != nil {
		return nil, err
	}
	fs, need, err := s.enabled(m, false)
	if err != nil {
		return nil, err
	}
	out := &FormulaSheet{Formulas: []Formula{}, Rows: []FormulaSheetRow{}}
	for _, f := range fs {
		out.Formulas = append(out.Formulas, f.Formula)
	}
	if len(fs) == 0 {
		return out, nil
	}
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	recs, err := s.loadRecords(m, need, "", q, limit)
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		out.Rows = append(out.Rows, FormulaSheetRow{FormulaRecord: r, Results: s.resultsFor(fs, r)})
	}
	return out, nil
}

// ─── التنبيهات ───

// RunAlerts يحسب معادلات التنبيه (صح/غلط ويا notify) على كل سجلات أقسامها: أول ما تصير «صح»
// لسجل ينبلّغ المالك والمدير مرة وحدة، ومن ترجع «غلط» تنسد — وإذا رجعت «صح» ينبلّغون من جديد.
func (s *FormulaService) RunAlerts() (int, error) {
	sent := 0
	for _, m := range formula.Modules() {
		fs, need, err := s.enabled(m, true)
		if err != nil {
			return sent, err
		}
		if len(fs) == 0 {
			continue
		}
		recs, err := s.loadRecords(m, need, "", "", 3000)
		if err != nil {
			log.Printf("[formulas] تنبيهات %s: %v", m.Key, err)
			continue
		}
		for _, f := range fs {
			if f.prog == nil {
				continue
			}
			var open []string
			if err := s.db.Select(&open, `SELECT "recordId" FROM "FormulaAlert" WHERE "formulaId" = $1 AND active`, f.ID); err != nil {
				return sent, err
			}
			isOpen := map[string]bool{}
			for _, id := range open {
				isOpen[id] = true
			}
			var fired []FormulaRecord
			for _, r := range recs {
				res := s.evalOne(f.prog, formula.TBool, r)
				on := res.Error == "" && res.Value == true
				switch {
				case on && !isOpen[r.ID]:
					if _, err := s.db.Exec(`INSERT INTO "FormulaAlert"("formulaId", "recordId", active, since, "clearedAt", "notifiedAt")
						VALUES ($1, $2, true, now(), NULL, now())
						ON CONFLICT ("formulaId", "recordId") DO UPDATE SET active = true, since = now(), "clearedAt" = NULL, "notifiedAt" = now()`, f.ID, r.ID); err != nil {
						return sent, err
					}
					fired = append(fired, r)
				case !on && isOpen[r.ID]:
					_, _ = s.db.Exec(`UPDATE "FormulaAlert" SET active = false, "clearedAt" = now() WHERE "formulaId" = $1 AND "recordId" = $2`, f.ID, r.ID)
				}
			}
			if len(fired) > 0 && s.notif != nil {
				titles := []string{}
				for i, r := range fired {
					if i == 5 {
						titles = append(titles, fmt.Sprintf("و%d غيرهم", len(fired)-5))
						break
					}
					titles = append(titles, r.Title)
				}
				msg := fmt.Sprintf("🧮 تنبيه «%s» (%s): %s", f.Name, m.Label, strings.Join(titles, "، "))
				_ = s.notif.CreateForRoles([]string{"OWNER", "ADMIN"}, "FORMULA_ALERT", msg)
				sent += len(fired)
			}
		}
	}
	return sent, nil
}

// ActiveAlerts التنبيهات المفتوحة هسه (للشاشة).
type FormulaAlertRow struct {
	FormulaID string    `db:"formulaId" json:"formulaId"`
	Name      string    `db:"name" json:"name"`
	Module    string    `db:"module" json:"module"`
	RecordID  string    `db:"recordId" json:"recordId"`
	Since     time.Time `db:"since" json:"since"`
	Title     string    `db:"-" json:"title"`
}

func (s *FormulaService) ActiveAlerts() ([]FormulaAlertRow, error) {
	rows := []FormulaAlertRow{}
	if err := s.db.Select(&rows, `SELECT a."formulaId", f.name, f.module, a."recordId", a.since FROM "FormulaAlert" a
		JOIN "Formula" f ON f.id = a."formulaId" WHERE a.active AND f.enabled AND f.notify AND f."archivedAt" IS NULL
		ORDER BY a.since DESC LIMIT 200`); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Title = rows[i].RecordID
		if m := formula.ModuleByKey(rows[i].Module); m != nil {
			if recs, err := s.loadRecords(m, nil, rows[i].RecordID, "", 1); err == nil && len(recs) == 1 {
				rows[i].Title = recs[0].Title
			}
		}
	}
	return rows, nil
}

// StartFormulaAlerts كل ٣٠ دقيقة.
func StartFormulaAlerts(s *FormulaService) {
	go func() {
		// 📑 مسودات السجل الموحد: مرة وحدة بأول تشغيل بعد التحديث (تنتظر اعتماد المالك).
		if n, err := s.SeedRegisterDrafts(); err != nil {
			log.Printf("[formulas] مسودات السجل الموحد: %v", err)
		} else if n > 0 {
			log.Printf("[formulas] انزرعت %d مسودة من السجل الموحد — تنتظر اعتماد المالك", n)
		}
		time.Sleep(7 * time.Minute)
		for {
			if n, err := s.RunAlerts(); err != nil {
				log.Printf("[formulas] التنبيهات: %v", err)
			} else if n > 0 {
				log.Printf("[formulas] تنبيهات جديدة: %d", n)
			}
			time.Sleep(30 * time.Minute)
		}
	}()
}
