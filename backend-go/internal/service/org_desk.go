package service

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/timeutil"
	"strings"
	"time"

	"staffmange-api/internal/model"
)

// ═══ 🏛️ مكتب المدير (دازاي 10-29) ═══
// «كل مدير يقدّم تقرير المشاكل ومضارها على العمل، ويقدّم خطة تحسين بنسبة إنجاز
// ويا ماتركس — لازم يكون تقدّم مرئي». النائب يشارك الرأي (ملاحظات).
// البند المربوط بمقياس: ماتركس يحسب نسبته من أرقام النظام، مو بالكلام.

// ── المقاييس ──

type OrgMetric struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	LowerBetter bool   `json:"lowerBetter"`
	Unit        string `json:"unit"`
}

var OrgMetrics = []OrgMetric{
	{Key: "members_score", Label: "معدّل تقييم ماتركس لكادر الإدارة", Unit: "%"},
	{Key: "late_stations", Label: "نسبة المحطات المتأخرة أو الفايتة لكادر الإدارة", LowerBetter: true, Unit: "%"},
	{Key: "complaints_open", Label: "شكاوي مفتوحة على كادر الإدارة", LowerBetter: true, Unit: "شكوى"},
	{Key: "issues_open", Label: "مشاكل مفتوحة بتقارير الإدارة", LowerBetter: true, Unit: "مشكلة"},
}

func orgMetric(key string) (OrgMetric, bool) {
	for _, m := range OrgMetrics {
		if m.Key == key {
			return m, true
		}
	}
	return OrgMetric{}, false
}

var baghdad = time.FixedZone("Asia/Baghdad", 3*3600)

// OrgPeriod الشهر الحالي بتوقيت بغداد YYYY-MM.
func OrgPeriod(t time.Time) string { return t.In(baghdad).Format("2006-01") }

func periodRange(period string) (time.Time, time.Time, error) {
	from, to, ok := timeutil.MonthStart(period)
	if !ok {
		return time.Time{}, time.Time{}, errors.New("الفترة لازم بشكل YYYY-MM")
	}
	return from, to, nil
}

// كادر الإدارة بالفترة: كل من چان بيها بأي وكت من الشهر (مو بس الحاليين)
const orgMembersSQL = `SELECT DISTINCT "employeeId" FROM "OrgAssignment" WHERE "divisionId" = $1
	AND "startedAt" < $3 AND ("endedAt" IS NULL OR "endedAt" >= $2)`

// orgSnapshot مقاييس لحظية (بلا تاريخ) — تنحسب للشهر الحالي بس.
var orgSnapshot = map[string]bool{"complaints_open": true, "issues_open": true}

// orgCumulative مقاييس تتجمع خلال الشهر — خط أساسها الشهر الي فات كامل.
var orgCumulative = map[string]bool{"members_score": true, "late_stations": true}

var ErrOrgNoData = errors.New("لا توجد بيانات كافية لهذا الشهر")

// MetricValue قيمة مقياس لإدارة بفترة. ErrOrgNoData إذا ماكو أرقام (فالنسبة ترجع يدوية).
func (s *OrgService) MetricValue(key, divisionID, period string) (float64, error) {
	from, to, err := periodRange(period)
	if err != nil {
		return 0, err
	}
	if orgSnapshot[key] && period != OrgPeriod(time.Now()) {
		return 0, ErrOrgNoData
	}
	var v float64
	switch key {
	case "members_score":
		var r struct {
			P float64 `db:"p"`
			M float64 `db:"m"`
		}
		err = s.db.Get(&r, `SELECT COALESCE(sum(points), 0) AS p, COALESCE(sum("maxPoints"), 0) AS m FROM "MatrixScore"
			WHERE "employeeId" IN (`+orgMembersSQL+`) AND "cancelledAt" IS NULL AND "at" >= $2 AND "at" < $3`, divisionID, from, to)
		if err == nil && r.M == 0 {
			return 0, ErrOrgNoData
		}
		if r.M > 0 {
			v = math.Round(r.P/r.M*1000) / 10
		}
	case "late_stations":
		// نسبة مو عدد — العدد يصعد طول الشهر حتى لو الشغل تحسّن
		var r struct {
			Late float64 `db:"late"`
			All  float64 `db:"total"`
		}
		err = s.db.Get(&r, `SELECT count(*) FILTER (WHERE points < "maxPoints") AS late, count(*) AS total FROM "MatrixScore"
			WHERE "employeeId" IN (`+orgMembersSQL+`) AND "cancelledAt" IS NULL AND "at" >= $2 AND "at" < $3`, divisionID, from, to)
		if err == nil && r.All == 0 {
			return 0, ErrOrgNoData
		}
		if r.All > 0 {
			v = math.Round(r.Late/r.All*1000) / 10
		}
	case "complaints_open":
		err = s.db.Get(&v, `SELECT count(*) FROM "Complaint" WHERE status IN ('NEW', 'IN_PROGRESS')
			AND "assignedToEmployeeId" IN (`+orgMembersSQL+`)`, divisionID, from, to)
	case "issues_open":
		err = s.db.Get(&v, `SELECT count(*) FROM "OrgIssueReport" WHERE "divisionId" = $1 AND status <> 'RESOLVED'`, divisionID)
	default:
		return 0, errors.New("مقياس غير معروف")
	}
	return v, err
}

// ── التقارير والخطة ──

type OrgIssue struct {
	ID         string  `db:"id" json:"id"`
	DivisionID string  `db:"divisionId" json:"divisionId"`
	UnitID     *string `db:"unitId" json:"unitId"`
	AuthorID   *string `db:"authorId" json:"authorId"`
	AuthorName *string `db:"authorName" json:"authorName"`
	Title      string  `db:"title" json:"title"`
	Problem    string  `db:"problem" json:"problem"`
	Impact     string  `db:"impact" json:"impact"`
	Scope      string  `db:"scope" json:"scope"`
	Principle  *int    `db:"principle" json:"principle"`
	Severity   string  `db:"severity" json:"severity"`
	Status     string  `db:"status" json:"status"`
	Resolution *string `db:"resolution" json:"resolution"`
	// خطة الحل (تطوير الوحدة 10-30)
	SolutionPlan *string `db:"solutionPlan" json:"solutionPlan"`
	// Source HUMAN أو MATRIX (التشخيص الذكي 10-30)
	Source     string     `db:"source" json:"source"`
	CreatedAt  time.Time  `db:"createdAt" json:"createdAt"`
	ResolvedAt *time.Time `db:"resolvedAt" json:"resolvedAt"`
}

type OrgPlanItem struct {
	ID             string     `db:"id" json:"id"`
	PlanID         string     `db:"planId" json:"planId"`
	Kind           string     `db:"kind" json:"kind"`
	Title          string     `db:"title" json:"title"`
	IssueID        *string    `db:"issueId" json:"issueId"`
	Metric         *string    `db:"metric" json:"metric"`
	Baseline       *float64   `db:"baseline" json:"baseline"`
	Target         *float64   `db:"target" json:"target"`
	ManualProgress int        `db:"manualProgress" json:"manualProgress"`
	DoneAt         *time.Time `db:"doneAt" json:"doneAt"`
	// الجدول الزمني (تطوير الوحدة 10-30): موعد ومسؤول
	DueDate   *string `db:"dueDate" json:"dueDate"`
	// (دازاي 11-19) 🔁 واجب يومي: بلا موعد ولا «متأخر»
	Recurring bool `db:"recurring" json:"recurring"`
	OwnerID   *string `db:"ownerId" json:"ownerId"`
	OwnerName *string `db:"ownerName" json:"ownerName"`
	Overdue   bool    `db:"-" json:"overdue"`
	// (دازاي 11-06) مسودة ماتركس والمهمة المربوطة
	TaskID *string `db:"taskId" json:"taskId"`
	// (دازاي 11-08) حالة المهمة المربوطة — الخطة تنشاف كخطة وكمهام
	TaskStatus *string    `db:"taskStatus" json:"taskStatus"`
	TaskDueAt  *time.Time `db:"taskDueAt" json:"taskDueAt"`
	TaskDoneAt *time.Time `db:"taskDoneAt" json:"taskDoneAt"`
	TaskLate   int        `db:"-" json:"taskLateDays"`
	Reason     *string    `db:"reason" json:"reason"`
	ByMatrixAI bool       `db:"byMatrix" json:"byMatrixDraft"`
	// محسوبة
	Current  *float64 `db:"-" json:"current"`
	Progress int      `db:"-" json:"progress"`
	ByMatrix bool     `db:"-" json:"byMatrix"`
}

type OrgPlan struct {
	ID          string        `db:"id" json:"id"`
	DivisionID  string        `db:"divisionId" json:"divisionId"`
	UnitID      *string       `db:"unitId" json:"unitId"`
	Period      string        `db:"period" json:"period"`
	Title       string        `db:"title" json:"title"`
	Status      string        `db:"status" json:"status"` // DRAFT | SUBMITTED | APPROVED | RETURNED
	SubmittedAt *time.Time    `db:"submittedAt" json:"submittedAt"`
	ReviewedAt  *time.Time    `db:"reviewedAt" json:"reviewedAt"`
	ReviewNote  *string       `db:"reviewNote" json:"reviewNote"`
	Items       []OrgPlanItem `db:"-" json:"items"`
	Progress    int           `db:"-" json:"progress"`
}

type OrgComment struct {
	ID         string    `db:"id" json:"id"`
	TargetType string    `db:"targetType" json:"targetType"`
	TargetID   string    `db:"targetId" json:"targetId"`
	AuthorName *string   `db:"authorName" json:"authorName"`
	Text       string    `db:"text" json:"text"`
	CreatedAt  time.Time `db:"createdAt" json:"createdAt"`
}

type OrgAuthorityRow struct {
	ID       string   `db:"id" json:"id"`
	Decision string   `db:"decision" json:"decision"`
	Mode     string   `db:"mode" json:"mode"`
	LimitIQD *float64 `db:"limitIQD" json:"limitIQD"`
	Sort     int      `db:"sort" json:"sort"`
}

type OrgDesk struct {
	Division OrgChartDivision `json:"division"`
	Period   string           `json:"period"`
	CanEdit  bool             `json:"canEdit"`
	Issues   []OrgIssue       `json:"issues"`
	Plan     *OrgPlan         `json:"plan"`
	// خطط الوحدات (تطوير الوحدة 10-30) + الوحدات الي المستخدم يعدّل خطتها
	UnitPlans     []*OrgPlan        `json:"unitPlans"`
	EditableUnits []string          `json:"editableUnits"`
	CanReview     bool              `json:"canReview"`
	Comments      []OrgComment      `json:"comments"`
	Authority     []OrgAuthorityRow `json:"authority"`
	Metrics       []OrgMetric       `json:"metrics"`
}

// ── الوصول ──
// يشوف المكتب: المالك ومدير النظام، مدير/نائب الإدارة، مدير/نائب أي وحدة بيها،
// ومدير/نائب «الإدارة» (يراقب الكل). يعدّل الخطة والصلاحيات: مدير/نائب الإدارة + المالك/مدير النظام.
// الي ما يحق له: نرجّع «مو موجود» (مو 403) — حتى ما تنسجل مخالفة على فضول.

func (s *OrgService) Access(empID, role, divisionID string) (see, edit bool) {
	if model.IsAdminRole(role) {
		return true, true
	}
	rows := []struct {
		Div  string  `db:"divisionId"`
		Unit *string `db:"unitId"`
		Pos  string  `db:"position"`
	}{}
	errlog.Err(s.db.Select(&rows, `SELECT "divisionId", "unitId", position FROM "OrgAssignment" WHERE "employeeId" = $1
		AND "endedAt" IS NULL AND position IN ('DIRECTOR', 'DEPUTY')`, empID))
	// (دازاي 11-01) النائب يشوف بس وما يقرر — القرار للمدير (والنائب يصير مدير
	// بالوكالة تلقائياً بإجازة المدير: org_acting يعيّنه DIRECTOR acting).
	for _, r := range rows {
		if r.Div == "admin" && r.Unit == nil {
			see = true
		}
		if r.Div == divisionID {
			see = true
			if r.Unit == nil && r.Pos == "DIRECTOR" {
				edit = true
			}
		}
	}
	return see, edit
}

var ErrOrgHidden = errors.New("غير موجود")

// UnitAccess تعديل خطة/تشخيص وحدة: مدير أو نائب الوحدة نفسها، أو من يعدّل الإدارة.
func (s *OrgService) UnitAccess(empID, role, divisionID, unitID string) bool {
	if _, edit := s.Access(empID, role, divisionID); edit {
		return true
	}
	var n int
	errlog.Err(s.db.Get(&n, `SELECT count(*) FROM "OrgAssignment" WHERE "employeeId" = $1 AND "unitId" = $2 AND "divisionId" = $3
		AND "endedAt" IS NULL AND position = 'DIRECTOR'`, empID, unitID, divisionID))
	return n > 0
}

// UnitSee اطّلاع على الوحدة: من يعدّلها، أو رئيسها/نائبها (النائب يشوف بس).
func (s *OrgService) UnitSee(empID, role, divisionID, unitID string) bool {
	if see, _ := s.Access(empID, role, divisionID); see {
		return true
	}
	var n int
	errlog.Err(s.db.Get(&n, `SELECT count(*) FROM "OrgAssignment" WHERE "employeeId" = $1 AND "unitId" = $2 AND "divisionId" = $3
		AND "endedAt" IS NULL AND position IN ('DIRECTOR', 'DEPUTY')`, empID, unitID, divisionID))
	return n > 0
}

// planReviewer منو يعتمد الخطة: خطة الوحدة ← مدير/نائب إدارتها (أو الأعلى)؛
// خطة الإدارة ← مدير «الإدارة» أو المالك/مدير النظام.
func (s *OrgService) planReviewer(empID, role, divisionID string, unitID *string) bool {
	if model.IsAdminRole(role) {
		return true
	}
	if unitID != nil {
		_, edit := s.Access(empID, role, divisionID)
		return edit
	}
	var n int
	errlog.Err(s.db.Get(&n, `SELECT count(*) FROM "OrgAssignment" WHERE "employeeId" = $1 AND "divisionId" = 'admin' AND "unitId" IS NULL
		AND "endedAt" IS NULL AND position = 'DIRECTOR'`, empID))
	return n > 0 && divisionID != "admin"
}

func (s *OrgService) Desk(empID, role, divisionID, period string) (*OrgDesk, error) {
	see, edit := s.Access(empID, role, divisionID)
	if !see {
		return nil, ErrOrgHidden
	}
	if period == "" {
		period = OrgPeriod(time.Now())
	}
	if _, _, err := periodRange(period); err != nil {
		return nil, err
	}
	chart, err := s.Chart()
	if err != nil {
		return nil, err
	}
	desk := &OrgDesk{Period: period, CanEdit: edit, Metrics: OrgMetrics, Issues: []OrgIssue{}, Comments: []OrgComment{}, Authority: []OrgAuthorityRow{}}
	found := false
	for _, d := range chart {
		if d.ID == divisionID {
			desk.Division, found = d, true
		}
	}
	if !found {
		return nil, ErrOrgHidden
	}
	if err := s.db.Select(&desk.Issues, `SELECT i.id, i."divisionId", i."unitId", i."authorId", e.name AS "authorName", i.title, i.problem,
		i.impact, i.scope, i.principle, i.severity, i.status, i.resolution, i."solutionPlan", i.source, i."createdAt", i."resolvedAt"
		FROM "OrgIssueReport" i LEFT JOIN "Employee" e ON e.id = i."authorId"
		WHERE i."divisionId" = $1 ORDER BY (i.status = 'RESOLVED'), CASE i.severity WHEN 'HIGH' THEN 0 WHEN 'MEDIUM' THEN 1 ELSE 2 END, i."createdAt" DESC
		LIMIT 200`, divisionID); err != nil {
		return nil, err
	}
	if desk.Plan, err = s.plan(divisionID, period); err != nil {
		return nil, err
	}
	desk.UnitPlans, desk.EditableUnits = []*OrgPlan{}, []string{}
	desk.CanReview = s.planReviewer(empID, role, divisionID, nil) || edit
	for _, u := range desk.Division.Units {
		if s.UnitAccess(empID, role, divisionID, u.ID) {
			desk.EditableUnits = append(desk.EditableUnits, u.ID)
		}
		ups, err := s.plansFor(divisionID, &u.ID, period)
		if err != nil {
			return nil, err
		}
		desk.UnitPlans = append(desk.UnitPlans, ups...)
	}
	if err := s.db.Select(&desk.Comments, `SELECT c.id, c."targetType", c."targetId", e.name AS "authorName", c.text, c."createdAt"
		FROM "OrgComment" c LEFT JOIN "Employee" e ON e.id = c."authorId"
		WHERE (c."targetType" = 'ISSUE' AND c."targetId" IN (SELECT id FROM "OrgIssueReport" WHERE "divisionId" = $1))
		   OR (c."targetType" = 'PLAN_ITEM' AND c."targetId" IN (SELECT i.id FROM "OrgPlanItem" i JOIN "OrgPlan" p ON p.id = i."planId" WHERE p."divisionId" = $1))
		ORDER BY c."createdAt"`, divisionID); err != nil {
		return nil, err
	}
	if err := s.db.Select(&desk.Authority, `SELECT id, decision, mode, "limitIQD", sort FROM "OrgAuthority" WHERE "divisionId" = $1 ORDER BY sort, decision`, divisionID); err != nil {
		return nil, err
	}
	return desk, nil
}

// plan خطة الإدارة نفسها (بلا وحدة) — هي الي يحسبها ماتركس الحاكم بتقييم المدير.
func (s *OrgService) plan(divisionID, period string) (*OrgPlan, error) {
	return s.planFor(divisionID, nil, period)
}

func (s *OrgService) planFor(divisionID string, unitID *string, period string) (*OrgPlan, error) {
	ps, err := s.plansFor(divisionID, unitID, period)
	if err != nil || len(ps) == 0 {
		return nil, err // ماكو خطة لهالشهر بعد
	}
	return ps[0], nil
}

// plansFor كل خطط الوحدة/الإدارة بالشهر، الأقدم أول (بلاغ #40: أكثر من خطة).
func (s *OrgService) plansFor(divisionID string, unitID *string, period string) ([]*OrgPlan, error) {
	ids := []string{}
	if err := s.db.Select(&ids, `SELECT id FROM "OrgPlan" WHERE "divisionId" = $1 AND "unitId" IS NOT DISTINCT FROM $2 AND period = $3
		ORDER BY "createdAt", id`, divisionID, unitID, period); err != nil {
		return nil, err
	}
	out := []*OrgPlan{}
	for _, id := range ids {
		p, err := s.planByID(divisionID, id, period)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *OrgService) planByID(divisionID, id, period string) (*OrgPlan, error) {
	var p OrgPlan
	if err := s.db.Get(&p, `SELECT id, "divisionId", "unitId", period, title, status, "submittedAt", "reviewedAt", "reviewNote"
		FROM "OrgPlan" WHERE id = $1`, id); err != nil {
		return nil, err
	}
	p.Items = []OrgPlanItem{}
	if err := s.db.Select(&p.Items, `SELECT i.id, i."planId", i.kind, i.title, i."issueId", i.metric, i.baseline, i.target, i."manualProgress", i."doneAt", i.recurring,
		i."dueDate"::text AS "dueDate", i."ownerId", e.name AS "ownerName", i."taskId", i.reason, i."byMatrix",
		t.status AS "taskStatus", t."dueAt" AS "taskDueAt", t."doneAt" AS "taskDoneAt"
		FROM "OrgPlanItem" i LEFT JOIN "Employee" e ON e.id = i."ownerId" LEFT JOIN "ExtraTask" t ON t.id = i."taskId"
		WHERE i."planId" = $1 ORDER BY i."dueDate" NULLS LAST, i."createdAt"`, p.ID); err != nil {
		return nil, err
	}
	sum := 0
	for i := range p.Items {
		it := &p.Items[i]
		it.Progress = it.ManualProgress
		if it.Metric != nil && *it.Metric != "" {
			if cur, err := s.MetricValue(*it.Metric, divisionID, period); err == nil {
				it.Current = &cur
				if it.Baseline != nil && it.Target != nil && *it.Target != *it.Baseline {
					it.ByMatrix = true
					pr := (cur - *it.Baseline) / (*it.Target - *it.Baseline) * 100
					it.Progress = int(math.Round(math.Max(0, math.Min(100, pr))))
				}
			}
		}
		if it.DoneAt != nil {
			it.Progress = 100
		}
		if it.TaskDueAt != nil && it.TaskDoneAt == nil && (it.TaskStatus == nil || (*it.TaskStatus != "DONE" && *it.TaskStatus != "CANCELLED")) {
			if late := int(time.Since(*it.TaskDueAt).Hours() / 24); late > 0 {
				it.TaskLate = late
			}
		}
		it.Overdue = !it.Recurring && it.DoneAt == nil && it.DueDate != nil && *it.DueDate < time.Now().In(baghdad).Format("2006-01-02")
		sum += it.Progress
	}
	if len(p.Items) > 0 {
		p.Progress = int(math.Round(float64(sum) / float64(len(p.Items))))
	}
	return &p, nil
}

// ── الكتابة ──

type OrgIssueInput struct {
	DivisionID string `json:"divisionId"`
	UnitID     string `json:"unitId"`
	Title      string `json:"title"`
	Problem    string `json:"problem"`
	Impact     string `json:"impact"`
	Scope      string `json:"scope"`
	Principle  *int   `json:"principle"`
	Severity   string `json:"severity"`
	// SolutionPlan خطة الحل (اختياري بالتشخيص، ينكتب أو يتعدل بعدين)
	SolutionPlan string `json:"solutionPlan"`
}

func (s *OrgService) AddIssue(empID, role string, in OrgIssueInput) (string, error) {
	if see, _ := s.Access(empID, role, in.DivisionID); !see {
		return "", ErrOrgHidden
	}
	// مشكلة وحدة يكتبها رئيس الوحدة نفسها أو من يعدّل الإدارة
	if in.UnitID != "" && !s.UnitAccess(empID, role, in.DivisionID, in.UnitID) {
		return "", ErrOrgHidden
	}
	in.Title, in.Problem = strings.TrimSpace(in.Title), strings.TrimSpace(in.Problem)
	if len([]rune(in.Title)) < 3 || len([]rune(in.Problem)) < 10 {
		return "", errors.New("اكتب عنوان المشكلة وشرحها (١٠ حروف على الأقل)")
	}
	if in.Scope == "" {
		in.Scope = "SPECIFIC"
	}
	if in.Severity == "" {
		in.Severity = "MEDIUM"
	}
	if in.Principle != nil && (*in.Principle < 1 || *in.Principle > 40) {
		return "", errors.New("رقم الفقرة غير صالح")
	}
	var unit any
	if in.UnitID != "" {
		var div string
		if err := s.db.Get(&div, `SELECT "divisionId" FROM "OrgUnit" WHERE id = $1`, in.UnitID); err != nil || div != in.DivisionID {
			return "", errors.New("الوحدة ليست تابعة لهذه الإدارة")
		}
		unit = in.UnitID
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "OrgIssueReport" ("divisionId", "unitId", "authorId", title, problem, impact, scope, principle, severity, "solutionPlan")
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')) RETURNING id`,
		in.DivisionID, unit, empID, in.Title, in.Problem, strings.TrimSpace(in.Impact), in.Scope, in.Principle, in.Severity, strings.TrimSpace(in.SolutionPlan))
	if err != nil && strings.Contains(err.Error(), "check constraint") {
		return "", errors.New("قيمة غير صالحة بالنطاق أو الخطورة")
	}
	return id, err
}

// SetSolutionPlan يكتب/يعدّل خطة حل مشكلة — كاتبها أو رئيس وحدتها أو من يعدّل الإدارة.
func (s *OrgService) SetSolutionPlan(empID, role, id, plan string) error {
	var r struct {
		Div    string  `db:"divisionId"`
		Unit   *string `db:"unitId"`
		Author *string `db:"authorId"`
	}
	if err := s.db.Get(&r, `SELECT "divisionId", "unitId", "authorId" FROM "OrgIssueReport" WHERE id = $1`, id); err != nil {
		return ErrOrgHidden
	}
	ok := r.Author != nil && *r.Author == empID
	if !ok && r.Unit != nil {
		ok = s.UnitAccess(empID, role, r.Div, *r.Unit)
	}
	if !ok {
		_, ok = s.Access(empID, role, r.Div)
	}
	if !ok {
		return ErrOrgHidden
	}
	plan = strings.TrimSpace(plan)
	if len([]rune(plan)) < 10 {
		return errors.New("اكتب خطة الحل (١٠ حروف على الأقل)")
	}
	_, err := s.db.Exec(`UPDATE "OrgIssueReport" SET "solutionPlan" = $2, status = CASE WHEN status = 'OPEN' THEN 'IN_PROGRESS' ELSE status END WHERE id = $1`, id, plan)
	return err
}

func (s *OrgService) issueDivision(id string) string {
	var d string
	errlog.Err(s.db.Get(&d, `SELECT "divisionId" FROM "OrgIssueReport" WHERE id = $1`, id))
	return d
}

// UpdateIssue يغيّر الحالة/الحل — مدير/نائب الإدارة أو المالك/مدير النظام.
func (s *OrgService) UpdateIssue(empID, role, id, status, resolution string) error {
	if _, edit := s.Access(empID, role, s.issueDivision(id)); !edit {
		return ErrOrgHidden
	}
	if status != "OPEN" && status != "IN_PROGRESS" && status != "RESOLVED" {
		return errors.New("الحالة غير صالحة")
	}
	resolution = strings.TrimSpace(resolution)
	if status == "RESOLVED" && len([]rune(resolution)) < 5 {
		return errors.New("اكتب كيف حُلّت المشكلة")
	}
	_, err := s.db.Exec(`UPDATE "OrgIssueReport" SET status = $2, resolution = NULLIF($3, ''),
		"resolvedAt" = CASE WHEN $2 = 'RESOLVED' THEN COALESCE("resolvedAt", now()) ELSE NULL END WHERE id = $1`, id, status, resolution)
	return err
}

func (s *OrgService) CreatePlan(empID, role, divisionID, unitID, period, title string, extra ...bool) (string, error) {
	var unit any
	if unitID != "" {
		var div string
		if err := s.db.Get(&div, `SELECT "divisionId" FROM "OrgUnit" WHERE id = $1`, unitID); err != nil || div != divisionID {
			return "", errors.New("الوحدة ليست تابعة لهذه الإدارة")
		}
		if !s.UnitAccess(empID, role, divisionID, unitID) {
			return "", ErrOrgHidden
		}
		unit = unitID
	} else if _, edit := s.Access(empID, role, divisionID); !edit {
		return "", ErrOrgHidden
	}
	if period == "" {
		period = OrgPeriod(time.Now())
	}
	if _, _, err := periodRange(period); err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	var id string
	// بلا extra: نفس السلوك القديم — خطة الشهر الموجودة (أول وحدة) تنفتح ويتحدث عنوانها.
	// ويا extra (بلاغ #40): خطة جديدة جنبها، ولازم عنوان يميّزها.
	if len(extra) == 0 || !extra[0] {
		err := s.db.Get(&id, `UPDATE "OrgPlan" SET title = CASE WHEN $4 <> '' THEN $4 ELSE title END
			WHERE id = (SELECT id FROM "OrgPlan" WHERE "divisionId" = $1 AND COALESCE("unitId", '') = COALESCE($2::text, '') AND period = $3
				ORDER BY "createdAt", id LIMIT 1) RETURNING id`, divisionID, unit, period, title)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	} else if title == "" {
		return "", errors.New("اكتب عنوان للخطة الجديدة")
	}
	err := s.db.Get(&id, `INSERT INTO "OrgPlan" ("divisionId", "unitId", period, title, "createdById") VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, divisionID, unit, period, title, empID)
	return id, err
}

func (s *OrgService) planDivision(planID string) (div, period string) {
	sc := s.planScope(planID)
	return sc.Div, sc.Period
}

type orgPlanScope struct {
	Div    string  `db:"divisionId"`
	Unit   *string `db:"unitId"`
	Period string  `db:"period"`
	Status string  `db:"status"`
}

func (s *OrgService) planScope(planID string) orgPlanScope {
	var r orgPlanScope
	errlog.Err(s.db.Get(&r, `SELECT "divisionId", "unitId", period, status FROM "OrgPlan" WHERE id = $1`, planID))
	return r
}

// planEdit يعدّل بنود الخطة: رئيس وحدتها (لخطة الوحدة) أو من يعدّل الإدارة.
func (s *OrgService) planEdit(empID, role string, sc orgPlanScope) bool {
	if sc.Div == "" {
		return false
	}
	if sc.Unit != nil {
		return s.UnitAccess(empID, role, sc.Div, *sc.Unit)
	}
	_, edit := s.Access(empID, role, sc.Div)
	return edit
}

// SubmitPlan رئيس الوحدة/الإدارة يرفع الخطة للي فوكه.
func (s *OrgService) SubmitPlan(empID, role, planID string) ([]string, error) {
	sc := s.planScope(planID)
	if !s.planEdit(empID, role, sc) {
		return nil, ErrOrgHidden
	}
	if sc.Status != "DRAFT" && sc.Status != "RETURNED" {
		return nil, errors.New("الخطة مرفوعة أو معتمدة أصلاً")
	}
	var n int
	errlog.Err(s.db.Get(&n, `SELECT count(*) FROM "OrgPlanItem" WHERE "planId" = $1`, planID))
	if n == 0 {
		return nil, errors.New("أضف بنوداً إلى الخطة قبل أن ترفعها")
	}
	if _, err := s.db.Exec(`UPDATE "OrgPlan" SET status = 'SUBMITTED', "submittedAt" = now() WHERE id = $1`, planID); err != nil {
		return nil, err
	}
	// منو يوصله: مدير/نائب الإدارة لخطة الوحدة، ومدير «الإدارة» لخطة الإدارة
	to := []string{}
	if sc.Unit != nil {
		errlog.Err(s.db.Select(&to, `SELECT "employeeId" FROM "OrgAssignment" WHERE "divisionId" = $1 AND "unitId" IS NULL
			AND position IN ('DIRECTOR', 'DEPUTY') AND "endedAt" IS NULL AND "employeeId" <> $2`, sc.Div, empID))
	} else {
		errlog.Err(s.db.Select(&to, `SELECT "employeeId" FROM "OrgAssignment" WHERE "divisionId" = 'admin' AND "unitId" IS NULL
			AND position = 'DIRECTOR' AND "endedAt" IS NULL AND "employeeId" <> $1`, empID))
	}
	return to, nil
}

// ReviewPlan يعتمد أو يرجّع ويا ملاحظة (الإرجاع لازم بيه ملاحظة).
func (s *OrgService) ReviewPlan(empID, role, planID string, approve bool, note string) (string, error) {
	sc := s.planScope(planID)
	if sc.Div == "" || !s.planReviewer(empID, role, sc.Div, sc.Unit) {
		return "", ErrOrgHidden
	}
	if sc.Status != "SUBMITTED" {
		return "", errors.New("الخطة غير مرفوعة للاعتماد")
	}
	note = strings.TrimSpace(note)
	status := "APPROVED"
	if !approve {
		status = "RETURNED"
		if len([]rune(note)) < 5 {
			return "", errors.New("اكتب ما يجب تعديله لتُرجعها")
		}
	}
	var author string
	errlog.Err(s.db.Get(&author, `SELECT COALESCE("createdById", '') FROM "OrgPlan" WHERE id = $1`, planID))
	_, err := s.db.Exec(`UPDATE "OrgPlan" SET status = $2, "reviewedById" = $3, "reviewedAt" = now(), "reviewNote" = NULLIF($4, '') WHERE id = $1`,
		planID, status, empID, note)
	if err == nil && approve {
		s.planToTasks(planID, empID) // (دازاي 11-06) البنود المعتمدة تصير مهام للمدير والنائب
	}
	return author, err
}

type OrgPlanItemInput struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	IssueID string   `json:"issueId"`
	Metric  string   `json:"metric"`
	Target  *float64 `json:"target"`
	// الجدول الزمني: موعد (YYYY-MM-DD) ومسؤول (من كادر الإدارة)
	DueDate string `json:"dueDate"`
	OwnerID string `json:"ownerId"`
}

// AddPlanItem — إذا مربوط بمقياس، خط الأساس ينحسب هسه من النظام (ماتركس) مو من الإدخال.
func (s *OrgService) AddPlanItem(empID, role, planID string, in OrgPlanItemInput) (string, error) {
	sc := s.planScope(planID)
	div, period := sc.Div, sc.Period
	if !s.planEdit(empID, role, sc) {
		return "", ErrOrgHidden
	}
	// (دازاي 11-08) المالك ومدير النظام يضيفون بأي وقت — حتى على خطة معتمدة
	if (sc.Status == "SUBMITTED" || sc.Status == "APPROVED") && !model.IsAdminRole(role) {
		return "", errors.New("الخطة مرفوعة/معتمدة — تُضاف البنود فقط في المسودة أو بعد الإرجاع")
	}
	var due, owner any
	if in.DueDate != "" {
		d, err := time.ParseInLocation("2006-01-02", in.DueDate, baghdad)
		if err != nil {
			return "", errors.New("الموعد لازم بشكل YYYY-MM-DD")
		}
		due = d.Format("2006-01-02")
	}
	if in.OwnerID != "" {
		var n int
		errlog.Err(s.db.Get(&n, `SELECT count(*) FROM "OrgAssignment" WHERE "employeeId" = $1 AND "divisionId" = $2 AND "endedAt" IS NULL`, in.OwnerID, div))
		if n == 0 {
			return "", errors.New("المسؤول لازم من كادر هالإدارة")
		}
		owner = in.OwnerID
	}
	in.Title = strings.TrimSpace(in.Title)
	if len([]rune(in.Title)) < 3 {
		return "", errors.New("اكتب البند")
	}
	if in.Kind != "PROBLEM" && in.Kind != "DEVELOPMENT" {
		return "", errors.New("نوع البند: حل مشكلة أو تطوير")
	}
	var metric, baseline, target any
	if in.Metric != "" {
		m, ok := orgMetric(in.Metric)
		if !ok {
			return "", errors.New("مقياس غير معروف")
		}
		if in.Target == nil {
			return "", errors.New("حدد الهدف للمقياس")
		}
		if *in.Target < 0 || (m.Unit == "%" && *in.Target > 100) {
			return "", errors.New("هدف غير منطقي")
		}
		if period > OrgPeriod(time.Now()) {
			return "", errors.New("البند المربوط بمقياس يُضاف حين يبدأ شهره")
		}
		// خط الأساس: المقاييس المتجمّعة من الشهر الي فات كامل، واللحظية من هسه
		basePeriod := period
		if orgCumulative[in.Metric] {
			start, _, _ := periodRange(period)
			basePeriod = start.AddDate(0, -1, 0).Format("2006-01")
		}
		base, err := s.MetricValue(in.Metric, div, basePeriod)
		if errors.Is(err, ErrOrgNoData) {
			return "", errors.New("لا توجد أرقام سابقة لهذا المقياس في هذه الإدارة — اجعل البند بنسبة يدوية")
		}
		if err != nil {
			return "", err
		}
		if (m.LowerBetter && *in.Target >= base) || (!m.LowerBetter && *in.Target <= base) {
			return "", fmt.Errorf("الهدف لازم يكون أحسن من الرقم الحالي (%v)", base)
		}
		metric, baseline, target = in.Metric, base, *in.Target
	}
	var issue any
	if in.IssueID != "" {
		if s.issueDivision(in.IssueID) != div {
			return "", errors.New("المشكلة ليست من هذه الإدارة")
		}
		issue = in.IssueID
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "OrgPlanItem" ("planId", kind, title, "issueId", metric, baseline, target, "createdById", "dueDate", "ownerId")
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`, planID, in.Kind, in.Title, issue, metric, baseline, target, empID, due, owner)
	// (دازاي 11-08) بند انضاف على خطة معتمدة (من المالك/مدير النظام) يصير مهمة هسه
	if err == nil && sc.Status == "APPROVED" {
		s.planToTasks(planID, empID)
	}
	return id, err
}

// UpdatePlanItem نسبة يدوية (للبنود بلا مقياس) أو «خلص».
func (s *OrgService) UpdatePlanItem(empID, role, itemID string, manual *int, done *bool, recurring ...*bool) error {
	var planID string
	errlog.Err(s.db.Get(&planID, `SELECT "planId" FROM "OrgPlanItem" WHERE id = $1`, itemID))
	sc := s.planScope(planID)
	// المسؤول عن البند يحدّث نسبته هم
	var isOwner bool
	errlog.Err(s.db.Get(&isOwner, `SELECT COALESCE("ownerId" = $2, false) FROM "OrgPlanItem" WHERE id = $1`, itemID, empID))
	if !isOwner && !s.planEdit(empID, role, sc) {
		return ErrOrgHidden
	}
	if manual != nil {
		if *manual < 0 || *manual > 100 {
			return errors.New("النسبة من ٠ لـ١٠٠")
		}
		if _, err := s.db.Exec(`UPDATE "OrgPlanItem" SET "manualProgress" = $2 WHERE id = $1`, itemID, *manual); err != nil {
			return err
		}
	}
	// (11-19) «🔁 واجب يومي» — يحدده الي يعدّل الخطة (مو صاحب البند لحاله)
	if len(recurring) > 0 && recurring[0] != nil {
		if !s.planEdit(empID, role, sc) {
			return ErrOrgHidden
		}
		if _, err := s.db.Exec(`UPDATE "OrgPlanItem" SET recurring = $2 WHERE id = $1`, itemID, *recurring[0]); err != nil {
			return err
		}
	}
	if done != nil {
		if _, err := s.db.Exec(`UPDATE "OrgPlanItem" SET "doneAt" = CASE WHEN $2 THEN COALESCE("doneAt", now()) ELSE NULL END WHERE id = $1`, itemID, *done); err != nil {
			return err
		}
	}
	return nil
}

// AddComment رأي النائب (أو أي واحد يشوف المكتب) على مشكلة أو بند.
func (s *OrgService) AddComment(empID, role, targetType, targetID, text string) error {
	var div string
	switch targetType {
	case "ISSUE":
		div = s.issueDivision(targetID)
	case "PLAN_ITEM":
		var planID string
		errlog.Err(s.db.Get(&planID, `SELECT "planId" FROM "OrgPlanItem" WHERE id = $1`, targetID))
		div, _ = s.planDivision(planID)
	default:
		return errors.New("نوع غير صالح")
	}
	if see, _ := s.Access(empID, role, div); !see || div == "" {
		return ErrOrgHidden
	}
	text = strings.TrimSpace(text)
	if len([]rune(text)) < 2 {
		return errors.New("اكتب الملاحظة")
	}
	_, err := s.db.Exec(`INSERT INTO "OrgComment" ("targetType", "targetId", "authorId", text) VALUES ($1, $2, $3, $4)`, targetType, targetID, empID, text)
	return err
}

// SetAuthority يبدّل جدول صلاحيات إدارة (المالك ومدير النظام بس — الحارس بالراوت).
func (s *OrgService) SetAuthority(empID, divisionID string, rows []OrgAuthorityRow) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.Get(&n, `SELECT count(*) FROM "OrgDivision" WHERE id = $1`, divisionID); err != nil || n == 0 {
		return errors.New("الإدارة غير موجودة")
	}
	if _, err := tx.Exec(`DELETE FROM "OrgAuthority" WHERE "divisionId" = $1`, divisionID); err != nil {
		return err
	}
	for i, r := range rows {
		r.Decision = strings.TrimSpace(r.Decision)
		if r.Decision == "" {
			continue
		}
		if r.Mode != "DECIDE" && r.Mode != "ESCALATE" {
			return errors.New("كل قرار: يقرر بنفسه أو يرفعه")
		}
		if r.LimitIQD != nil {
			if *r.LimitIQD < 0 {
				return errors.New("السقف ما يكون سالب")
			}
			if err := model.CheckIQD("سقف «"+r.Decision+"»", *r.LimitIQD); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO "OrgAuthority" ("divisionId", decision, mode, "limitIQD", sort, "updatedById") VALUES ($1, $2, $3, $4, $5, $6)`,
			divisionID, r.Decision, r.Mode, r.LimitIQD, i, empID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── 📜 لائحة العمل (10-30) ──

type OrgClause struct {
	No           int    `db:"no" json:"no"`
	Article      int    `db:"article" json:"article"`
	ArticleTitle string `db:"articleTitle" json:"articleTitle"`
	Title        string `db:"title" json:"title"`
	Code         string `db:"code" json:"code"`
}

// Regulations الفقرات الفعّالة بأرقامها (الي تنربط بيها المشاكل) — «م٢/ف١ الدقة والسرعة».
func (s *OrgService) Regulations() ([]OrgClause, error) {
	out := []OrgClause{}
	err := s.db.Select(&out, `SELECT p."principleNo" AS no, p."articleNo" AS article, a.title AS "articleTitle", p."clauseTitle" AS title,
		split_part(p.content, ' — ', 1) AS code
		FROM "PrivacyPolicyPoint" p JOIN "PolicyArticle" a ON a.no = p."articleNo"
		WHERE p."isActive" AND p."principleNo" IS NOT NULL AND p."clauseTitle" IS NOT NULL ORDER BY p."principleNo"`)
	return out, err
}

// MyPlanItem بند خطة الموظف مسؤول عنه — مع سياق خطته (بلا باقي المكتب).
type MyPlanItem struct {
	OrgPlanItem
	DivisionName string  `db:"divisionName" json:"divisionName"`
	UnitName     *string `db:"unitName" json:"unitName"`
	Period       string  `db:"period" json:"period"`
	PlanTitle    string  `db:"planTitle" json:"planTitle"`
	PlanStatus   string  `db:"planStatus" json:"planStatus"`
}

// MyItems بنود الخطط الي الموظف مسؤول عنها (الشهر الحالي والي فات، أو غير المنتهية) —
// عقد قراءة آمن لأي موظف: يشوف بنوده بس ويحدّث نسبتها (UpdatePlanItem يسمح للمسؤول).
func (s *OrgService) MyItems(empID string) ([]MyPlanItem, error) {
	out := []MyPlanItem{}
	err := s.db.Select(&out, `SELECT i.id, i."planId", i.kind, i.title, i."issueId", i.metric, i.baseline, i.target, i."manualProgress", i."doneAt", i.recurring,
		i."dueDate"::text AS "dueDate", i."ownerId", e.name AS "ownerName",
		d.name AS "divisionName", u.name AS "unitName", p.period, p.title AS "planTitle", p.status AS "planStatus"
		FROM "OrgPlanItem" i JOIN "OrgPlan" p ON p.id = i."planId" JOIN "OrgDivision" d ON d.id = p."divisionId"
		LEFT JOIN "OrgUnit" u ON u.id = p."unitId" LEFT JOIN "Employee" e ON e.id = i."ownerId"
		WHERE i."ownerId" = $1 AND (i."doneAt" IS NULL OR p.period >= to_char((now() AT TIME ZONE 'Asia/Baghdad') - interval '1 month', 'YYYY-MM'))
		ORDER BY (i."doneAt" IS NOT NULL), i."dueDate" NULLS LAST LIMIT 100`, empID)
	today := time.Now().In(baghdad).Format("2006-01-02")
	for k := range out {
		it := &out[k].OrgPlanItem
		it.Progress = it.ManualProgress
		if it.DoneAt != nil {
			it.Progress = 100
		}
		it.Overdue = !it.Recurring && it.DoneAt == nil && it.DueDate != nil && *it.DueDate < today
	}
	return out, err
}
