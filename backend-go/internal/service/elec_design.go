package service

// ⚡ تصميم الكهرباء (12-10 بطلب دازاي) — بجانب سيت المخططات، بمركز المشاريع (الأحمر).
//
// ثمان فقرات: الأحمال واختيار المنظومة · سلاسل الألواح · الكابلات DC/AC وهبوط الجهد ·
// الإنفرترات · بورد الكهرباء (لوحة التوزيع) · التأريض · بنك البطاريات · بورد الألواح والحماية.
// كل رقم إله «محسوب» و«يدوي» و«معتمد» — اليدوي يغلب. والحساب كله بـinternal/elecdesign.
//
// 🤖 المساعد يقترح وما يقرر: «طبّق» = يكتب رقمه كرقم يدوي باسم الموظف اللي ضغط،
// والاعتماد لرئيس التصميم (مو صاحب التصميم).
//
// الصلاحيات نفس صيت التصاميم: يشتغل = المصمم ووحدة التصميم ومن يدير المشاريع؛
// يعتمد = المالك/المدير ومدير/نائب الهندسة أو وحدة التصميم. الغريب = «مو موجود» (404).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/elecdesign"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/repository"
)

type ElecDesignService struct {
	db     *sqlx.DB
	design *DesignSetService
	notif  *repository.NotificationRepository
}

func NewElecDesignService(db *sqlx.DB, design *DesignSetService, notif *repository.NotificationRepository) *ElecDesignService {
	return &ElecDesignService{db: db, design: design, notif: notif}
}

// Who الموظف اللي يطلب — من المعالج.
type Who struct {
	ID    string
	Role  string
	Perms []string
	// Command: داخل من مركز القيادة (12-10 ع: «فقط الي اسويله حساب بمركز القيادة»).
	// يشتغل ويراجع، والإشعارات ما تروح لنظام الشركة (الموظفين ما يشوفون المركز).
	Command bool
}

func (s *ElecDesignService) CanWork(w Who) bool {
	return w.Command || s.design.CanSeeAll(w.ID, w.Role, w.Perms)
}

func (s *ElecDesignService) CanReview(w Who) bool {
	return w.Command || s.design.CanReview(w.ID, w.Role)
}

// يشوف الكل: المراجع ومن يدير المشاريع. الباقي تصاميمه بس.
func (s *ElecDesignService) seesAll(w Who) bool {
	return s.CanReview(w) || s.design.CanManage(w.ID, w.Role, w.Perms)
}

type ElecDesignRow struct {
	ID           string     `db:"id" json:"id"`
	Code         string     `db:"code" json:"code"`
	Title        string     `db:"title" json:"title"`
	Status       string     `db:"status" json:"status"`
	ProjectID    *string    `db:"projectId" json:"projectId"`
	ProjectName  *string    `db:"projectName" json:"projectName"`
	PlanSetID    *string    `db:"planSetId" json:"planSetId"`
	PlanSetTitle *string    `db:"planSetTitle" json:"planSetTitle"`
	DesignerID   string     `db:"designerId" json:"designerId"`
	DesignerName string     `db:"designerName" json:"designerName"`
	ReviewerName *string    `db:"reviewerName" json:"reviewerName"`
	ReviewNote   *string    `db:"reviewNote" json:"reviewNote"`
	SubmittedAt  *time.Time `db:"submittedAt" json:"submittedAt"`
	ReviewedAt   *time.Time `db:"reviewedAt" json:"reviewedAt"`
	ArchivedAt   *time.Time `db:"archivedAt" json:"archivedAt"`
	CreatedAt    time.Time  `db:"createdAt" json:"createdAt"`
	UpdatedAt    time.Time  `db:"updatedAt" json:"updatedAt"`
}

const elecCols = `SELECT d.id, d.code, d.title, d.status, d."projectId", p.name AS "projectName", d."planSetId", ps.title AS "planSetTitle",
	d."designerId", de.name AS "designerName", rv.name AS "reviewerName", d."reviewNote", d."submittedAt", d."reviewedAt",
	d."archivedAt", d."createdAt", d."updatedAt"
	FROM "ElecDesign" d
	JOIN "Employee" de ON de.id = d."designerId"
	LEFT JOIN "Employee" rv ON rv.id = d."reviewedById"
	LEFT JOIN "Project" p ON p.id = d."projectId"
	LEFT JOIN "PlanSet" ps ON ps.id = d."planSetId"`

// List — scope: mine (تصاميمي) · review (بانتظار اعتمادي) · all (الكل لمن يشوف الكل).
func (s *ElecDesignService) List(w Who, scope string) ([]ElecDesignRow, error) {
	if !s.CanWork(w) && !s.CanReview(w) {
		return nil, ErrDesignHidden
	}
	rows := []ElecDesignRow{}
	switch scope {
	case "review":
		if !s.CanReview(w) {
			return nil, ErrDesignHidden
		}
		return rows, s.db.Select(&rows, elecCols+` WHERE d."archivedAt" IS NULL AND d.status = 'review' AND d."designerId" <> $1 ORDER BY d."submittedAt"`, w.ID)
	case "all":
		if !s.seesAll(w) {
			return nil, ErrDesignHidden
		}
		return rows, s.db.Select(&rows, elecCols+` WHERE d."archivedAt" IS NULL ORDER BY d."updatedAt" DESC LIMIT 300`)
	default:
		return rows, s.db.Select(&rows, elecCols+` WHERE d."archivedAt" IS NULL AND d."designerId" = $1 ORDER BY d."updatedAt" DESC`, w.ID)
	}
}

type ElecSuggestionRow struct {
	ID          string          `db:"id" json:"id"`
	Section     string          `db:"section" json:"section"`
	Code        string          `db:"code" json:"code"`
	Level       string          `db:"level" json:"level"`
	Text        string          `db:"text" json:"text"`
	Why         string          `db:"why" json:"why"`
	Apply       json.RawMessage `db:"apply" json:"apply"`
	Decision    string          `db:"decision" json:"decision"`
	DecidedName *string         `db:"decidedName" json:"decidedBy"`
	CreatedAt   time.Time       `db:"createdAt" json:"at"`
}

type ElecDesignDetail struct {
	ElecDesignRow
	Inputs      elecdesign.Inputs    `json:"inputs"`
	Overrides   elecdesign.Overrides `json:"overrides"`
	Result      elecdesign.Result    `json:"result"`
	Snapshot    json.RawMessage      `json:"snapshot"`
	Suggestions []ElecSuggestionRow  `json:"suggestions"`
	SectionKeys any                  `json:"sectionKeys"`
	Mine        bool                 `json:"mine"`
	Editable    bool                 `json:"editable"`
	CanReview   bool                 `json:"canReview"`
}

type elecRaw struct {
	ElecDesignRow
	Inputs    json.RawMessage `db:"inputs"`
	Overrides json.RawMessage `db:"overrides"`
	Snapshot  json.RawMessage `db:"snapshot"`
}

// open يجيب التصميم إذا مسموح يشوفه — وإلا «مو موجود».
func (s *ElecDesignService) open(q sqlx.Queryer, w Who, id string, lock bool) (*elecRaw, error) {
	var d elecRaw
	sel := strings.Replace(elecCols, `d."updatedAt"`, `d."updatedAt", d.inputs, d.overrides, COALESCE(d.snapshot, 'null'::jsonb) AS snapshot`, 1) + ` WHERE d.id = $1`
	if lock {
		sel += ` FOR UPDATE OF d`
	}
	if err := sqlx.Get(q, &d, sel, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrDesignHidden
		}
		return nil, err
	}
	if d.DesignerID != w.ID && !s.seesAll(w) {
		return nil, ErrDesignHidden
	}
	return &d, nil
}

func decode(d *elecRaw) (elecdesign.Inputs, elecdesign.Overrides) {
	var in elecdesign.Inputs
	ov := elecdesign.Overrides{}
	errlog.Err(json.Unmarshal(d.Inputs, &in))
	errlog.Err(json.Unmarshal(d.Overrides, &ov))
	in.Fill()
	return in, ov
}

func (d *elecRaw) editable(w Who) bool {
	return d.ArchivedAt == nil && d.DesignerID == w.ID && (d.Status == "draft" || d.Status == "returned")
}

func (s *ElecDesignService) Get(w Who, id string) (*ElecDesignDetail, error) {
	d, err := s.open(s.db, w, id, false)
	if err != nil {
		return nil, err
	}
	in, ov := decode(d)
	sugs := []ElecSuggestionRow{}
	if err := s.db.Select(&sugs, `SELECT g.id, g.section, g.code, g.level, g.text, g.why, COALESCE(g.apply, 'null'::jsonb) AS apply, g.decision, e.name AS "decidedName", g."createdAt"
		FROM "ElecSuggestion" g LEFT JOIN "Employee" e ON e.id = g."decidedById"
		WHERE g."designId" = $1 AND g.decision <> 'stale' ORDER BY g."createdAt" DESC LIMIT 100`, id); err != nil {
		return nil, err
	}
	return &ElecDesignDetail{
		ElecDesignRow: d.ElecDesignRow, Inputs: in, Overrides: ov, Result: elecdesign.Compute(in, ov),
		Snapshot: d.Snapshot, Suggestions: sugs, SectionKeys: sectionKeys(),
		Mine: d.DesignerID == w.ID, Editable: d.editable(w), CanReview: s.CanReview(w) && d.DesignerID != w.ID,
	}, nil
}

func sectionKeys() []map[string]string {
	out := []map[string]string{}
	for _, k := range elecdesign.SectionKeys {
		out = append(out, map[string]string{"Key": k.Key, "Title": k.Title, "Icon": k.Icon})
	}
	return out
}

type ElecDesignInput struct {
	Title     string `json:"title"`
	ProjectID string `json:"projectId"`
	PlanSetID string `json:"planSetId"`
}

func (s *ElecDesignService) Create(w Who, in ElecDesignInput) (string, error) {
	if !s.CanWork(w) {
		return "", ErrDesignHidden
	}
	in.Title = strings.TrimSpace(in.Title)
	if n := utf8.RuneCountInString(in.Title); n < 2 || n > 200 {
		return "", errors.New("العنوان من 2 إلى 200 حرف")
	}
	inputs, _ := json.Marshal(elecdesign.Defaults())
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	// الرقم ED-0001 بالتسلسل — القفل يمنع رقمين متشابهين
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('ElecDesign.code'))`); err != nil {
		return "", err
	}
	var n int
	if err := tx.Get(&n, `SELECT COALESCE(MAX(substring(code FROM 4)::int), 0) + 1 FROM "ElecDesign"`); err != nil {
		return "", err
	}
	var id string
	err = tx.Get(&id, `INSERT INTO "ElecDesign" (code, title, "projectId", "planSetId", "designerId", inputs)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6) RETURNING id`,
		fmt.Sprintf("ED-%04d", n), in.Title, in.ProjectID, in.PlanSetID, w.ID, inputs)
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return "", errors.New("المشروع أو سيت المخططات غير موجود")
		}
		return "", err
	}
	return id, tx.Commit()
}

type ElecSaveInput struct {
	Title     *string              `json:"title"`
	Inputs    elecdesign.Inputs    `json:"inputs"`
	Overrides elecdesign.Overrides `json:"overrides"`
}

// Save المدخلات والأرقام اليدوية — والاقتراحات المعلّقة تصير «قديمة».
func (s *ElecDesignService) Save(w Who, id string, in ElecSaveInput) (elecdesign.Result, error) {
	if in.Overrides == nil {
		in.Overrides = elecdesign.Overrides{}
	}
	in.Inputs.Fill()
	if err := elecdesign.Validate(in.Inputs, in.Overrides); err != nil {
		return elecdesign.Result{}, err
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return elecdesign.Result{}, err
	}
	defer func() { _ = tx.Rollback() }()
	d, err := s.open(tx, w, id, true)
	if err != nil {
		return elecdesign.Result{}, err
	}
	if !d.editable(w) {
		return elecdesign.Result{}, errors.New("التصميم غير قابل للتعديل (مرسل أو معتمد، أو ليس لك)")
	}
	title := d.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if n := utf8.RuneCountInString(title); n < 2 || n > 200 {
			return elecdesign.Result{}, errors.New("العنوان من 2 إلى 200 حرف")
		}
	}
	ib, _ := json.Marshal(in.Inputs)
	ob, _ := json.Marshal(in.Overrides)
	if _, err := tx.Exec(`UPDATE "ElecDesign" SET title = $2, inputs = $3, overrides = $4, "updatedAt" = now() WHERE id = $1`, id, title, ib, ob); err != nil {
		return elecdesign.Result{}, err
	}
	if _, err := tx.Exec(`UPDATE "ElecSuggestion" SET decision = 'stale' WHERE "designId" = $1 AND decision = 'pending'`, id); err != nil {
		return elecdesign.Result{}, err
	}
	return elecdesign.Compute(in.Inputs, in.Overrides), tx.Commit()
}

// Preview حساب بلا حفظ (الواجهة تحسب وهي تكتب).
func (s *ElecDesignService) Preview(w Who, in ElecSaveInput) (elecdesign.Result, error) {
	if !s.CanWork(w) && !s.CanReview(w) {
		return elecdesign.Result{}, ErrDesignHidden
	}
	in.Inputs.Fill()
	if err := elecdesign.Validate(in.Inputs, in.Overrides); err != nil {
		return elecdesign.Result{}, err
	}
	return elecdesign.Compute(in.Inputs, in.Overrides), nil
}

// Copilot يشغّل المساعد على آخر حفظ: الاقتراحات القديمة المعلّقة تصير «قديمة» وتنكتب الجديدة.
func (s *ElecDesignService) Copilot(w Who, id string) (int, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	d, err := s.open(tx, w, id, true)
	if err != nil {
		return 0, err
	}
	if !d.editable(w) {
		return 0, errors.New("يعمل المساعد على المسودة فقط")
	}
	in, ov := decode(d)
	list := elecdesign.Suggest(in, ov, elecdesign.Compute(in, ov))
	if _, err := tx.Exec(`UPDATE "ElecSuggestion" SET decision = 'stale' WHERE "designId" = $1 AND decision = 'pending'`, id); err != nil {
		return 0, err
	}
	for _, g := range list {
		var apply any
		if len(g.Apply) > 0 {
			b, _ := json.Marshal(g.Apply)
			apply = b
		}
		if _, err := tx.Exec(`INSERT INTO "ElecSuggestion" ("designId", section, code, level, text, why, apply) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, g.Section, g.Code, g.Level, g.Text, g.Why, apply); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit()
}

// Decide «طبّق» يكتب أرقام الاقتراح كأرقام يدوية — أو «تجاهل». القرار باسم الموظف.
func (s *ElecDesignService) Decide(w Who, sugID, decision string) error {
	if decision != "accepted" && decision != "ignored" {
		return errors.New("القرار: طبّق أو تجاهل")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var g struct {
		DesignID string          `db:"designId"`
		Decision string          `db:"decision"`
		Apply    json.RawMessage `db:"apply"`
	}
	if err := tx.Get(&g, `SELECT "designId", decision, COALESCE(apply, 'null'::jsonb) AS apply FROM "ElecSuggestion" WHERE id = $1 FOR UPDATE`, sugID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrDesignHidden
		}
		return err
	}
	d, err := s.open(tx, w, g.DesignID, true)
	if err != nil {
		return err
	}
	if !d.editable(w) {
		return errors.New("التصميم غير قابل للتعديل")
	}
	if g.Decision != "pending" {
		return errors.New("الاقتراح محسوم أو قديم — شغّل المساعد من جديد")
	}
	if decision == "accepted" {
		apply := map[string]float64{}
		if len(g.Apply) == 0 || string(g.Apply) == "null" || json.Unmarshal(g.Apply, &apply) != nil || len(apply) == 0 {
			return errors.New("هذا الاقتراح معلومة فقط — لا يوجد رقم يُطبَّق")
		}
		in, ov := decode(d)
		for k, v := range apply {
			ov[k] = v
		}
		if err := elecdesign.Validate(in, ov); err != nil {
			return err
		}
		ob, _ := json.Marshal(ov)
		if _, err := tx.Exec(`UPDATE "ElecDesign" SET overrides = $2, "updatedAt" = now() WHERE id = $1`, d.ID, ob); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE "ElecSuggestion" SET decision = $2, "decidedById" = $3, "decidedAt" = now() WHERE id = $1`, sugID, decision, w.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func dangerCount(r elecdesign.Result) int {
	n := 0
	for _, s := range r.Sections {
		for _, c := range s.Checks {
			if c.Level == "danger" {
				n++
			}
		}
	}
	return n
}

// Submit يرسل للاعتماد: يثبّت نسخة من النتيجة ويبلّغ المراجعين.
func (s *ElecDesignService) Submit(w Who, id string) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	d, err := s.open(tx, w, id, true)
	if err != nil {
		return err
	}
	if !d.editable(w) {
		return errors.New("التصميم مرسل أو معتمد أصلاً")
	}
	in, ov := decode(d)
	if len(in.Loads.Items) == 0 {
		if _, ok := ov["loads.peakW"]; !ok {
			return errors.New("اكتب الأحمال (أو الحمل الأقصى بإيدك) قبل الإرسال")
		}
	}
	snap, _ := json.Marshal(elecdesign.Compute(in, ov))
	if _, err := tx.Exec(`UPDATE "ElecDesign" SET status = 'review', snapshot = $2, "submittedAt" = now(), "reviewNote" = NULL, "updatedAt" = now() WHERE id = $1`, id, snap); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.notif != nil && !w.Command {
		msg := "⚡ تصميم الكهرباء «" + d.Title + "» (" + d.Code + ") ينتظر اعتمادك."
		reviewers := []string{}
		errlog.Err(s.db.Select(&reviewers, `SELECT DISTINCT "employeeId" FROM "OrgAssignment" WHERE "endedAt" IS NULL AND position IN ('DIRECTOR', 'DEPUTY')
			AND (("divisionId" = 'eng' AND "unitId" IS NULL) OR "unitId" = 'eng.design') AND "employeeId" <> $1`, w.ID))
		if len(reviewers) == 0 {
			_ = s.notif.CreateForRoles([]string{"ADMIN", "OWNER"}, "DESIGN_REVIEW", msg)
		}
		for _, r := range reviewers {
			_ = s.notif.Create(r, "DESIGN_REVIEW", msg)
		}
	}
	return nil
}

// Review اعتماد أو إرجاع — مو لصاحب التصميم. الخطر يحتاج ملاحظة، والإرجاع يحتاج سبب.
func (s *ElecDesignService) Review(w Who, id, action, note string) error {
	if !s.CanReview(w) {
		return ErrDesignHidden
	}
	note = strings.TrimSpace(note)
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	d, err := s.open(tx, w, id, true)
	if err != nil {
		return err
	}
	if d.DesignerID == w.ID {
		return errors.New("ما تعتمد تصميمك — يعتمده غيرك")
	}
	if d.Status != "review" && !(action == "return" && d.Status == "approved") {
		return errors.New("التصميم ليس بانتظار الاعتماد")
	}
	switch action {
	case "approve":
		var r elecdesign.Result
		errlog.Err(json.Unmarshal(d.Snapshot, &r))
		if dangerCount(r) > 0 && utf8.RuneCountInString(note) < 5 {
			return errors.New("في التصميم خطر — اكتب ملاحظة الاعتماد (لماذا هو مقبول)")
		}
		_, err = tx.Exec(`UPDATE "ElecDesign" SET status = 'approved', "reviewedById" = $2, "reviewedAt" = now(), "reviewNote" = NULLIF($3, ''), "updatedAt" = now() WHERE id = $1`, id, w.ID, note)
	case "return":
		if utf8.RuneCountInString(note) < 3 {
			return errors.New("اكتب سبب الإرجاع")
		}
		_, err = tx.Exec(`UPDATE "ElecDesign" SET status = 'returned', "reviewedById" = $2, "reviewedAt" = now(), "reviewNote" = $3, "updatedAt" = now() WHERE id = $1`, id, w.ID, note)
	default:
		return errors.New("القرار: اعتماد أو إرجاع")
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.notif != nil && !w.Command {
		msg := map[string]string{"approve": "✅ انعتمد تصميم الكهرباء «" + d.Title + "»", "return": "↩️ رجع تصميم الكهرباء «" + d.Title + "»: " + note}[action]
		_ = s.notif.Create(d.DesignerID, "DESIGN_REVIEW", msg)
	}
	return nil
}

// Archive أرشفة بسبب (ماكو حذف) — صاحب التصميم أو المراجع.
func (s *ElecDesignService) Archive(w Who, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return errors.New("اكتب سبب الأرشفة")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	d, err := s.open(tx, w, id, true)
	if err != nil {
		return err
	}
	if d.ArchivedAt != nil {
		return errors.New("مؤرشف أصلاً")
	}
	if d.DesignerID != w.ID && !s.CanReview(w) {
		return ErrDesignHidden
	}
	if _, err := tx.Exec(`UPDATE "ElecDesign" SET "archivedAt" = now(), "archivedById" = $2, "archiveReason" = $3 WHERE id = $1`, id, w.ID, reason); err != nil {
		return err
	}
	return tx.Commit()
}

type ElecOptions struct {
	Projects []ProjectOption     `json:"projects"`
	PlanSets []map[string]any    `json:"planSets"`
	Defaults elecdesign.Inputs   `json:"defaults"`
	Sections []map[string]string `json:"sections"`
	CanWork  bool                `json:"canWork"`
	SeesAll  bool                `json:"seesAll"`
	Review   bool                `json:"canReview"`
}

func (s *ElecDesignService) Options(w Who) (ElecOptions, error) {
	if !s.CanWork(w) && !s.CanReview(w) {
		return ElecOptions{}, ErrDesignHidden
	}
	out := ElecOptions{Projects: s.design.Projects(), PlanSets: []map[string]any{}, Defaults: elecdesign.Defaults(), Sections: sectionKeys(),
		CanWork: s.CanWork(w), SeesAll: s.seesAll(w), Review: s.CanReview(w)}
	rows, err := s.db.Queryx(`SELECT id, title FROM "PlanSet" WHERE "archivedAt" IS NULL AND NOT "isTemplate" ORDER BY "createdAt" DESC LIMIT 200`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title string
		if rows.Scan(&id, &title) == nil {
			out.PlanSets = append(out.PlanSets, map[string]any{"id": id, "title": title})
		}
	}
	return out, rows.Err()
}
