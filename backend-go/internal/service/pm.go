package service

// ═══ 🏗️ مركز القيادة ← المشاريع والمقاولات (12-10 طلب ع) ═══
//
// «سويلي نظام ادارة مشاريع ومقاولات متكامل… مو تنسخ النظام مالتي، اريد واحد جديد وقوي»
// و«الشغل مال الموظفين يبقه بالواجهة الزرقاء — فقط الي اسويله حساب بمركز القيادة يشوف».
//
// فهذا نظام جديد بجداوله (Pm*)، ما يلمس مشاريع نظام الشركة (Project) إلا ربط قراءة اختياري.
// الحارس بالراوتر: توكن مركز القيادة بس (realm=command). والخدمة هي الطريق الوحيد للكتابة:
// تتحقق، وتكتب، وتسجّل الحركة بـPmEvent بنفس المعاملة. ماكو حذف — أرشفة أو إلغاء بسبب.

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

// ErrPmNotFound = 404 (مو موجود أو مؤرشف).
var ErrPmNotFound = errors.New("pm: not found")

// PmUserErr خطأ يطلع للمستخدم كما هو (400).
type PmUserErr string

func (e PmUserErr) Error() string { return string(e) }

type PmService struct {
	db  *sqlx.DB
	now func() time.Time
}

func NewPmService(db *sqlx.DB) *PmService { return &PmService{db: db, now: time.Now} }

// Today تاريخ اليوم ببغداد (منتصف الليل UTC حتى المقارنات بالأيام).
func (s *PmService) Today() time.Time {
	t := s.now().In(baghdad)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ═══ الأنواع ═══

type PmProject struct {
	ID               string         `db:"id" json:"id"`
	Code             string         `db:"code" json:"code"`
	Name             string         `db:"name" json:"name"`
	Kind             string         `db:"kind" json:"kind"`
	Status           string         `db:"status" json:"status"`
	ClientName       string         `db:"clientName" json:"clientName"`
	ClientPhone      *string        `db:"clientPhone" json:"clientPhone"`
	CustomerID       *string        `db:"customerId" json:"customerId"`
	CustomerName     *string        `db:"customerName" json:"customerName"`
	CompanyProjectID *string        `db:"companyProjectId" json:"companyProjectId"`
	CompanyProject   *string        `db:"companyProjectName" json:"companyProjectName"`
	SiteAddress      *string        `db:"siteAddress" json:"siteAddress"`
	ManagerID        *string        `db:"managerId" json:"managerId"`
	ManagerName      *string        `db:"managerName" json:"managerName"`
	ContractValue    float64        `db:"contractValue" json:"contractValue"`
	AdvancePct       float64        `db:"advancePct" json:"advancePct"`
	RetentionPct     float64        `db:"retentionPct" json:"retentionPct"`
	StartDate        *string        `db:"startDate" json:"startDate"`
	EndDate          *string        `db:"endDate" json:"endDate"`
	Notes            *string        `db:"notes" json:"notes"`
	HandoverDate     *string        `db:"handoverDate" json:"handoverDate"` // تسليم المشروع للزبون (بداية فترة الضمان)
	HandoverNote     *string        `db:"handoverNote" json:"handoverNote"`
	HandoverByName   *string        `db:"handoverByName" json:"handoverByName"`
	DlpMonths        int            `db:"dlpMonths" json:"dlpMonths"`
	DlpEnd           *string        `db:"dlpEnd" json:"dlpEnd"`           // نهاية فترة الضمان = التسليم + الأشهر
	Disciplines      pq.StringArray `db:"disciplines" json:"disciplines"` // اختصاصات المشروع (pm.Disciplines)
	CreatedByName    string         `db:"createdByName" json:"createdByName"`
	CreatedAt        time.Time      `db:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time      `db:"updatedAt" json:"updatedAt"`
}

const pmProjectCols = `SELECT p.id, p.code, p.name, p.kind, p.status, p."clientName", p."clientPhone", p."customerId", c.name AS "customerName",
	p."companyProjectId", cp.name AS "companyProjectName", p."siteAddress", p."managerId", m.name AS "managerName",
	p."contractValue"::float8 AS "contractValue", p."advancePct"::float8 AS "advancePct", p."retentionPct"::float8 AS "retentionPct",
	to_char(p."startDate", 'YYYY-MM-DD') AS "startDate", to_char(p."endDate", 'YYYY-MM-DD') AS "endDate", p.notes,
	to_char(p."handoverDate", 'YYYY-MM-DD') AS "handoverDate", p."handoverNote", hb.name AS "handoverByName", p."dlpMonths",
	to_char(p."handoverDate" + make_interval(months => p."dlpMonths"), 'YYYY-MM-DD') AS "dlpEnd", p.disciplines,
	cb.name AS "createdByName", p."createdAt", p."updatedAt"
	FROM "PmProject" p
	LEFT JOIN "Customer" c ON c.id = p."customerId"
	LEFT JOIN "Project" cp ON cp.id = p."companyProjectId"
	LEFT JOIN "Employee" m ON m.id = p."managerId"
	LEFT JOIN "Employee" hb ON hb.id = p."handoverById"
	JOIN "Employee" cb ON cb.id = p."createdById"`

type PmTask struct {
	ID            string  `db:"id" json:"id"`
	Code          string  `db:"code" json:"code"`
	Name          string  `db:"name" json:"name"`
	Weight        float64 `db:"weight" json:"weight"`
	PlannedStart  string  `db:"plannedStart" json:"plannedStart"`
	PlannedEnd    string  `db:"plannedEnd" json:"plannedEnd"`
	ActualStart   *string `db:"actualStart" json:"actualStart"`
	ActualEnd     *string `db:"actualEnd" json:"actualEnd"`
	Progress      int     `db:"progress" json:"progress"`
	OwnerID       *string `db:"ownerId" json:"ownerId"`
	OwnerName     *string `db:"ownerName" json:"ownerName"`
	PredecessorID *string `db:"predecessorId" json:"predecessorId"`
	SortOrder     int     `db:"sortOrder" json:"sortOrder"`
}

type PmBoq struct {
	ID          string  `db:"id" json:"id"`
	Code        string  `db:"code" json:"code"`
	Section     string  `db:"section" json:"section"`
	Description string  `db:"description" json:"description"`
	Unit        string  `db:"unit" json:"unit"`
	Qty         float64 `db:"qty" json:"qty"`
	UnitCost    float64 `db:"unitCost" json:"unitCost"`
	UnitPrice   float64 `db:"unitPrice" json:"unitPrice"`
	DoneQty     float64 `db:"doneQty" json:"doneQty"`
	TaskID      *string `db:"taskId" json:"taskId"`
	Spent       float64 `db:"spent" json:"spent"`
	OverheadPct float64 `db:"overheadPct" json:"overheadPct"`
	ProfitPct   float64 `db:"profitPct" json:"profitPct"`
	Rates       int     `db:"-" json:"rates"`     // سطور تحليل السعر الفعّالة (pm_boq_rate.go)
	RateCost    float64 `db:"-" json:"rateCost"`  // الكلفة المقترحة من التحليل
	RatePrice   float64 `db:"-" json:"ratePrice"` // السعر المقترح من التحليل
}

type PmCost struct {
	ID          string     `db:"id" json:"id"`
	SpentOn     string     `db:"spentOn" json:"spentOn"`
	Category    string     `db:"category" json:"category"`
	Description string     `db:"description" json:"description"`
	Amount      float64    `db:"amount" json:"amount"`
	Vendor      *string    `db:"vendor" json:"vendor"`
	BoqItemID   *string    `db:"boqItemId" json:"boqItemId"`
	CreatedBy   string     `db:"createdByName" json:"createdByName"`
	VoidedAt    *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason  *string    `db:"voidReason" json:"voidReason"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
}

type PmBilling struct {
	ID         string     `db:"id" json:"id"`
	Title      string     `db:"title" json:"title"`
	Kind       string     `db:"kind" json:"kind"`
	Amount     float64    `db:"amount" json:"amount"`
	DueDate    *string    `db:"dueDate" json:"dueDate"`
	Status     string     `db:"status" json:"status"`
	InvoicedAt *time.Time `db:"invoicedAt" json:"invoicedAt"`
	PaidAt     *time.Time `db:"paidAt" json:"paidAt"`
	PaidAmount float64    `db:"paidAmount" json:"paidAmount"`
	Note       *string    `db:"note" json:"note"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

type PmChange struct {
	ID            string     `db:"id" json:"id"`
	Code          string     `db:"code" json:"code"`
	Title         string     `db:"title" json:"title"`
	Reason        string     `db:"reason" json:"reason"`
	Amount        float64    `db:"amount" json:"amount"`
	Days          int        `db:"days" json:"days"`
	Status        string     `db:"status" json:"status"`
	RequestedBy   string     `db:"requestedByName" json:"requestedByName"`
	RequestedByID string     `db:"requestedById" json:"requestedById"`
	DecidedBy     *string    `db:"decidedByName" json:"decidedByName"`
	DecidedAt     *time.Time `db:"decidedAt" json:"decidedAt"`
	DecisionNote  *string    `db:"decisionNote" json:"decisionNote"`
	CreatedAt     time.Time  `db:"createdAt" json:"createdAt"`
}

type PmRisk struct {
	ID          string     `db:"id" json:"id"`
	Kind        string     `db:"kind" json:"kind"`
	Title       string     `db:"title" json:"title"`
	Detail      *string    `db:"detail" json:"detail"`
	Probability int        `db:"probability" json:"probability"`
	Impact      int        `db:"impact" json:"impact"`
	OwnerID     *string    `db:"ownerId" json:"ownerId"`
	OwnerName   *string    `db:"ownerName" json:"ownerName"`
	Mitigation  *string    `db:"mitigation" json:"mitigation"`
	DueDate     *string    `db:"dueDate" json:"dueDate"`
	Status      string     `db:"status" json:"status"`
	ClosedAt    *time.Time `db:"closedAt" json:"closedAt"`
	CloseNote   *string    `db:"closeNote" json:"closeNote"`
}

type PmLog struct {
	ID        string  `db:"id" json:"id"`
	LogDate   string  `db:"logDate" json:"logDate"`
	Workers   int     `db:"workers" json:"workers"`
	Weather   *string `db:"weather" json:"weather"`
	Summary   string  `db:"summary" json:"summary"`
	Problems  *string `db:"problems" json:"problems"`
	CreatedBy string  `db:"createdByName" json:"createdByName"`
}

type PmEvent struct {
	Actor     string    `db:"actorName" json:"actorName"`
	Action    string    `db:"action" json:"action"`
	Detail    string    `db:"detail" json:"detail"`
	CreatedAt time.Time `db:"createdAt" json:"createdAt"`
}

type PmDetail struct {
	Project  PmProject   `json:"project"`
	Metrics  pm.Metrics  `json:"metrics"`
	Tasks    []PmTask    `json:"tasks"`
	Boq      []PmBoq     `json:"boq"`
	Costs    []PmCost    `json:"costs"`
	Billings []PmBilling `json:"billings"`
	Changes  []PmChange  `json:"changes"`
	Risks    []PmRisk    `json:"risks"`
	Logs     []PmLog     `json:"logs"`
	Events   []PmEvent   `json:"events"`
	// المرحلة ج: عقود الباطن والمستخلصات والضمانات (pm_contract.go)
	Subcontracts []PmSubcontract    `json:"subcontracts"`
	Certificates []PmCertificate    `json:"certificates"`
	Bonds        []PmBond           `json:"bonds"`
	CostByCat    map[string]float64 `json:"costByCategory"`
	Today        string             `json:"today"`
	// المرحلة د: المسار الحرج وخط الأساس (pm_schedule.go)
	Schedule PmScheduleInfo `json:"schedule"`
}

type PmCard struct {
	PmProject
	Metrics pm.Metrics `json:"metrics"`
}

type PmPortfolio struct {
	Projects []PmCard           `json:"projects"`
	Totals   map[string]float64 `json:"totals"`
	Alerts   []PmPortfolioAlert `json:"alerts"`
	Today    string             `json:"today"`
	Pulse    map[string]float64 `json:"pulse"` // نبض الشركة: مبيعات، عقارات، باطن، ضمانات، موقع (pm_pulse.go)
}

type PmPortfolioAlert struct {
	ProjectID string `json:"projectId"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Level     string `json:"level"`
	Text      string `json:"text"`
}

// ═══ القراءة ═══

func (s *PmService) metricsFor(q sqlx.Queryer, p PmProject, today time.Time) (pm.Metrics, error) {
	in := pm.Input{Today: today, Status: p.Status, ContractValue: p.ContractValue, RetentionPct: p.RetentionPct, HandedOver: p.HandoverDate != nil}
	if p.StartDate != nil {
		t, _ := time.Parse("2006-01-02", *p.StartDate)
		in.Start = &t
	}
	if p.EndDate != nil {
		t, _ := time.Parse("2006-01-02", *p.EndDate)
		in.End = &t
	}
	var tasks []struct {
		ID, Name                 string
		Weight                   float64
		PlannedStart, PlannedEnd time.Time
		Progress                 int
	}
	if err := sqlx.Select(q, &tasks, `SELECT id AS "id", name AS "name", weight::float8 AS "weight", "plannedStart" AS "plannedstart", "plannedEnd" AS "plannedend", progress AS "progress"
		FROM "PmTask" WHERE "projectId" = $1 AND "archivedAt" IS NULL`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	for _, t := range tasks {
		in.Tasks = append(in.Tasks, pm.Task{ID: t.ID, Name: t.Name, Weight: t.Weight, PlannedStart: t.PlannedStart, PlannedEnd: t.PlannedEnd, Progress: t.Progress})
	}
	var boq []struct{ Qty, DoneQty, UnitCost, UnitPrice float64 }
	if err := sqlx.Select(q, &boq, `SELECT qty::float8 AS "qty", "doneQty"::float8 AS "doneqty", "unitCost"::float8 AS "unitcost", "unitPrice"::float8 AS "unitprice"
		FROM "PmBoqItem" WHERE "projectId" = $1 AND "archivedAt" IS NULL`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	for _, b := range boq {
		in.Boq = append(in.Boq, pm.Boq{Qty: b.Qty, DoneQty: b.DoneQty, UnitCost: b.UnitCost, UnitPrice: b.UnitPrice})
	}
	if err := sqlx.Get(q, &in.CostTotal, `SELECT COALESCE(SUM(amount), 0)::float8 FROM "PmCost" WHERE "projectId" = $1 AND "voidedAt" IS NULL`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	var bills []struct {
		Amount, PaidAmount float64
		Status             string
		DueDate            *time.Time
	}
	if err := sqlx.Select(q, &bills, `SELECT amount::float8 AS "amount", "paidAmount"::float8 AS "paidamount", status AS "status", "dueDate" AS "duedate"
		FROM "PmBilling" WHERE "projectId" = $1 AND "voidedAt" IS NULL`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	for _, b := range bills {
		in.Billings = append(in.Billings, pm.Billing{Amount: b.Amount, PaidAmount: b.PaidAmount, Status: b.Status, DueDate: b.DueDate})
	}
	var chg []struct {
		Amount float64
		Days   int
		Status string
	}
	if err := sqlx.Select(q, &chg, `SELECT amount::float8 AS "amount", days AS "days", status AS "status" FROM "PmChange" WHERE "projectId" = $1`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	for _, c := range chg {
		in.Changes = append(in.Changes, pm.Change{Amount: c.Amount, Days: c.Days, Status: c.Status})
	}
	var risks []struct {
		Title               string
		Probability, Impact int
		Status              string
	}
	if err := sqlx.Select(q, &risks, `SELECT title AS "title", probability AS "probability", impact AS "impact", status AS "status" FROM "PmRisk" WHERE "projectId" = $1`, p.ID); err != nil {
		return pm.Metrics{}, err
	}
	for _, r := range risks {
		in.Risks = append(in.Risks, pm.Risk{Title: r.Title, Probability: r.Probability, Impact: r.Impact, Open: r.Status == "open"})
	}
	m := pm.Compute(in)
	extra, err := contractAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, extra...)
	site, err := siteAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, site...)
	dlp, err := dlpAlerts(q, p, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, dlp...)
	subs, err := submittalAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, subs...)
	tender, err := tenderAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, tender...)
	letters, err := letterAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, letters...)
	meetings, err := meetingAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, meetings...)
	permits, err := permitAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, permits...)
	hdocs, err := handoverDocAlerts(q, p, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, hdocs...)
	dwg, err := drawingAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, dwg...)
	mats, err := materialAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, mats...)
	pos, err := purchaseAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, pos...)
	hse, err := safetyAlerts(q, p.ID, p.Status, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, hse...)
	tst, err := testAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, tst...)
	crw, err := crewAlerts(q, p.ID, p.Status, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, crw...)
	wkl, err := weeklyAlerts(q, p.ID, p.Status, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, wkl...)
	pay, err := payableAlerts(q, p.ID, today)
	if err != nil {
		return pm.Metrics{}, err
	}
	m.Alerts = append(m.Alerts, pay...)
	return m, nil
}

// Portfolio كل المشاريع غير المؤرشفة ويا مؤشراتها والمجاميع والإنذارات.
func (s *PmService) Portfolio() (*PmPortfolio, error) {
	today := s.Today()
	var ps []PmProject
	if err := s.db.Select(&ps, pmProjectCols+` WHERE p."archivedAt" IS NULL ORDER BY p."createdAt" DESC`); err != nil {
		return nil, err
	}
	out := &PmPortfolio{Projects: []PmCard{}, Alerts: []PmPortfolioAlert{}, Today: today.Format("2006-01-02"), Totals: map[string]float64{}}
	t := out.Totals
	for _, p := range ps {
		m, err := s.metricsFor(s.db, p, today)
		if err != nil {
			return nil, err
		}
		out.Projects = append(out.Projects, PmCard{p, m})
		live := p.Status == "contracted" || p.Status == "active" || p.Status == "on_hold" || p.Status == "closing"
		if live {
			t["live"]++
			t["contract"] += m.RevisedContract
			t["collected"] += m.Collected
			t["receivable"] += m.Receivable
			t["unbilled"] += m.Unbilled
			t["cost"] += m.AC
			t["forecastProfit"] += m.ForecastProfit
			t[m.Health]++
			for _, a := range m.Alerts {
				out.Alerts = append(out.Alerts, PmPortfolioAlert{p.ID, p.Code, p.Name, a.Level, a.Text})
			}
		}
		if p.Status == "lead" || p.Status == "tender" {
			t["pipeline"]++
			t["pipelineValue"] += p.ContractValue
		}
	}
	// الأحمر أول
	sortAlerts(out.Alerts)
	var err error
	if out.Pulse, err = s.pulse(); err != nil {
		return nil, err
	}
	return out, nil
}

func sortAlerts(a []PmPortfolioAlert) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j].Level == "danger" && a[j-1].Level != "danger"; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// Get المشروع بكل تفاصيله.
func (s *PmService) Get(id string) (*PmDetail, error) {
	today := s.Today()
	d := &PmDetail{Tasks: []PmTask{}, Boq: []PmBoq{}, Costs: []PmCost{}, Billings: []PmBilling{}, Changes: []PmChange{}, Risks: []PmRisk{}, Logs: []PmLog{}, Events: []PmEvent{},
		CostByCat: map[string]float64{}, Today: today.Format("2006-01-02")}
	if err := s.db.Get(&d.Project, pmProjectCols+` WHERE p.id = $1 AND p."archivedAt" IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPmNotFound
		}
		return nil, err
	}
	var err error
	if d.Metrics, err = s.metricsFor(s.db, d.Project, today); err != nil {
		return nil, err
	}
	steps := []struct {
		dst any
		q   string
	}{
		{&d.Tasks, `SELECT t.id, t.code, t.name, t.weight::float8 AS weight, to_char(t."plannedStart", 'YYYY-MM-DD') AS "plannedStart", to_char(t."plannedEnd", 'YYYY-MM-DD') AS "plannedEnd",
			to_char(t."actualStart", 'YYYY-MM-DD') AS "actualStart", to_char(t."actualEnd", 'YYYY-MM-DD') AS "actualEnd", t.progress, t."ownerId", e.name AS "ownerName", t."predecessorId", t."sortOrder"
			FROM "PmTask" t LEFT JOIN "Employee" e ON e.id = t."ownerId" WHERE t."projectId" = $1 AND t."archivedAt" IS NULL ORDER BY t."sortOrder", t."plannedStart", t.code`},
		{&d.Boq, `SELECT b.id, b.code, b.section, b.description, b.unit, b.qty::float8 AS qty, b."unitCost"::float8 AS "unitCost", b."unitPrice"::float8 AS "unitPrice", b."doneQty"::float8 AS "doneQty", b."taskId",
			b."overheadPct"::float8 AS "overheadPct", b."profitPct"::float8 AS "profitPct",
			COALESCE((SELECT SUM(c.amount) FROM "PmCost" c WHERE c."boqItemId" = b.id AND c."voidedAt" IS NULL), 0)::float8 AS spent
			FROM "PmBoqItem" b WHERE b."projectId" = $1 AND b."archivedAt" IS NULL ORDER BY b.section, b.code`},
		{&d.Costs, `SELECT c.id, to_char(c."spentOn", 'YYYY-MM-DD') AS "spentOn", c.category, c.description, c.amount::float8 AS amount, c.vendor, c."boqItemId", e.name AS "createdByName", c."voidedAt", c."voidReason", c."createdAt"
			FROM "PmCost" c JOIN "Employee" e ON e.id = c."createdById" WHERE c."projectId" = $1 ORDER BY c."spentOn" DESC, c."createdAt" DESC LIMIT 500`},
		{&d.Billings, `SELECT id, title, kind, amount::float8 AS amount, to_char("dueDate", 'YYYY-MM-DD') AS "dueDate", status, "invoicedAt", "paidAt", "paidAmount"::float8 AS "paidAmount", note, "voidedAt", "voidReason"
			FROM "PmBilling" WHERE "projectId" = $1 ORDER BY "dueDate" NULLS LAST, "createdAt"`},
		{&d.Changes, `SELECT c.id, c.code, c.title, c.reason, c.amount::float8 AS amount, c.days, c.status, r.name AS "requestedByName", c."requestedById", d.name AS "decidedByName", c."decidedAt", c."decisionNote", c."createdAt"
			FROM "PmChange" c JOIN "Employee" r ON r.id = c."requestedById" LEFT JOIN "Employee" d ON d.id = c."decidedById" WHERE c."projectId" = $1 ORDER BY c."createdAt" DESC`},
		{&d.Risks, `SELECT r.id, r.kind, r.title, r.detail, r.probability, r.impact, r."ownerId", e.name AS "ownerName", r.mitigation, to_char(r."dueDate", 'YYYY-MM-DD') AS "dueDate", r.status, r."closedAt", r."closeNote"
			FROM "PmRisk" r LEFT JOIN "Employee" e ON e.id = r."ownerId" WHERE r."projectId" = $1 ORDER BY (r.status = 'open') DESC, r.probability * r.impact DESC, r."createdAt" DESC`},
		{&d.Logs, `SELECT l.id, to_char(l."logDate", 'YYYY-MM-DD') AS "logDate", l.workers, l.weather, l.summary, l.problems, e.name AS "createdByName"
			FROM "PmDailyLog" l JOIN "Employee" e ON e.id = l."createdById" WHERE l."projectId" = $1 ORDER BY l."logDate" DESC LIMIT 120`},
		{&d.Events, `SELECT e.name AS "actorName", v.action, v.detail, v."createdAt" FROM "PmEvent" v JOIN "Employee" e ON e.id = v."actorId"
			WHERE v."projectId" = $1 ORDER BY v."createdAt" DESC LIMIT 80`},
	}
	for _, st := range steps {
		if err := s.db.Select(st.dst, st.q, id); err != nil {
			return nil, err
		}
	}
	if err := s.contractDetail(d, today); err != nil {
		return nil, err
	}
	if err := s.boqRates(d); err != nil {
		return nil, err
	}
	if err := s.scheduleDetail(d, today); err != nil {
		return nil, err
	}
	for _, c := range d.Costs {
		if c.VoidedAt == nil {
			d.CostByCat[c.Category] += c.Amount
		}
	}
	return d, nil
}

type PmPerson struct {
	ID   string `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
	Role string `db:"role" json:"role"`
}

type PmRef struct {
	ID   string `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
	Sub  string `db:"sub" json:"sub"`
}

// Options الموظفين (من نظام الشركة — قراءة بس) ومشاريع الشركة للربط.
func (s *PmService) Options() (map[string]any, error) {
	people := []PmPerson{}
	if err := s.db.Select(&people, `SELECT id, name, role::text AS role FROM "Employee" WHERE status = 'ACTIVE' ORDER BY name LIMIT 2000`); err != nil {
		return nil, err
	}
	cps := []PmRef{}
	if err := s.db.Select(&cps, `SELECT id, name, code AS sub FROM "Project" ORDER BY "createdAt" DESC LIMIT 300`); err != nil {
		return nil, err
	}
	return map[string]any{"people": people, "companyProjects": cps}, nil
}

// Customers بحث بزبائن نظام الشركة (اسم أو هاتف) — للربط بس.
func (s *PmService) Customers(q string) ([]PmRef, error) {
	q = strings.TrimSpace(q)
	out := []PmRef{}
	if utf8.RuneCountInString(q) < 2 {
		return out, nil
	}
	err := s.db.Select(&out, `SELECT id, name, phone AS sub FROM "Customer" WHERE name ILIKE '%' || $1 || '%' OR phone LIKE '%' || $1 || '%' ORDER BY name LIMIT 20`, q)
	return out, err
}

// ═══ الكتابة ═══

func (s *PmService) tx(projectID, actor, action, detail string, fn func(tx *sqlx.Tx) error) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if projectID != "" {
		var ok bool
		if err := tx.Get(&ok, `SELECT true FROM "PmProject" WHERE id = $1 AND "archivedAt" IS NULL FOR UPDATE`, projectID); err != nil {
			return ErrPmNotFound
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if projectID != "" {
		if _, err := tx.Exec(`INSERT INTO "PmEvent" ("projectId", "actorId", action, detail) VALUES ($1, $2, $3, $4)`, projectID, actor, action, detail); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE "PmProject" SET "updatedAt" = now() WHERE id = $1`, projectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func trim(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

func runes(s string) int { return utf8.RuneCountInString(strings.TrimSpace(s)) }

func pdate(p *string, what string) (*time.Time, error) {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*p))
	if err != nil {
		return nil, PmUserErr(what + ": التاريخ لازم يكون بصيغة سنة-شهر-يوم")
	}
	return &t, nil
}

var pmKinds = []string{"solar", "electrical", "construction", "finishing", "maintenance", "real_estate", "other"}
var pmStatuses = []string{"lead", "tender", "contracted", "active", "on_hold", "closing", "closed", "cancelled"}

type PmProjectInput struct {
	Name             string  `json:"name"`
	Kind             string  `json:"kind"`
	Status           string  `json:"status"`
	ClientName       string  `json:"clientName"`
	ClientPhone      *string `json:"clientPhone"`
	CustomerID       *string `json:"customerId"`
	CompanyProjectID *string `json:"companyProjectId"`
	SiteAddress      *string `json:"siteAddress"`
	ManagerID        *string `json:"managerId"`
	ContractValue    float64 `json:"contractValue"`
	AdvancePct       float64 `json:"advancePct"`
	RetentionPct     float64 `json:"retentionPct"`
	StartDate        *string `json:"startDate"`
	EndDate          *string `json:"endDate"`
	Notes            *string `json:"notes"`
}

func (in *PmProjectInput) check() (*time.Time, *time.Time, error) {
	in.Name, in.ClientName = strings.TrimSpace(in.Name), strings.TrimSpace(in.ClientName)
	switch {
	case runes(in.Name) < 3 || runes(in.Name) > 200:
		return nil, nil, PmUserErr("اسم المشروع من 3 إلى 200 حرف")
	case runes(in.ClientName) < 2 || runes(in.ClientName) > 200:
		return nil, nil, PmUserErr("اكتب اسم الزبون أو الجهة")
	case !oneOf(in.Kind, pmKinds...):
		return nil, nil, PmUserErr("اختار نوع المشروع")
	case !oneOf(in.Status, pmStatuses...):
		return nil, nil, PmUserErr("اختار حالة المشروع")
	case in.ContractValue < 0 || in.ContractValue > 1e13:
		return nil, nil, PmUserErr("قيمة العقد غلط")
	case in.AdvancePct < 0 || in.AdvancePct > 100:
		return nil, nil, PmUserErr("نسبة المقدمة من 0 إلى 100")
	case in.RetentionPct < 0 || in.RetentionPct > 30:
		return nil, nil, PmUserErr("نسبة الضمان (الاستقطاع) من 0 إلى 30")
	}
	in.ContractValue = float64(int64(in.ContractValue))
	sd, err := pdate(in.StartDate, "تاريخ البداية")
	if err != nil {
		return nil, nil, err
	}
	ed, err := pdate(in.EndDate, "تاريخ النهاية")
	if err != nil {
		return nil, nil, err
	}
	if sd != nil && ed != nil && ed.Before(*sd) {
		return nil, nil, PmUserErr("النهاية لازم بعد البداية")
	}
	if (in.Status == "active" || in.Status == "contracted") && (sd == nil || ed == nil) {
		return nil, nil, PmUserErr("المشروع المتعاقد عليه يحتاج تاريخ بداية ونهاية")
	}
	in.ClientPhone, in.CustomerID, in.CompanyProjectID, in.SiteAddress, in.ManagerID, in.Notes =
		trim(in.ClientPhone), trim(in.CustomerID), trim(in.CompanyProjectID), trim(in.SiteAddress), trim(in.ManagerID), trim(in.Notes)
	return sd, ed, nil
}

func fkErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "foreign key") {
		return PmUserErr("أحد الروابط (موظف/زبون/مشروع) غير موجود")
	}
	return err
}

// CreateProject مشروع جديد بكود PRJ-0001.
func (s *PmService) CreateProject(actor string, in PmProjectInput) (string, error) {
	sd, ed, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmProject.code'))`); err != nil {
			return err
		}
		var n int
		if err := tx.Get(&n, `SELECT COALESCE(MAX(substring(code from 5)::int), 0) + 1 FROM "PmProject" WHERE code ~ '^PRJ-[0-9]+$'`); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "PmProject" (code, name, kind, status, "clientName", "clientPhone", "customerId", "companyProjectId", "siteAddress", "managerId",
			"contractValue", "advancePct", "retentionPct", "startDate", "endDate", notes, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`,
			fmt.Sprintf("PRJ-%04d", n), in.Name, in.Kind, in.Status, in.ClientName, in.ClientPhone, in.CustomerID, in.CompanyProjectID, in.SiteAddress, in.ManagerID,
			in.ContractValue, in.AdvancePct, in.RetentionPct, sd, ed, in.Notes, actor); err != nil {
			return fkErr(err)
		}
		_, err := tx.Exec(`INSERT INTO "PmEvent" ("projectId", "actorId", action, detail) VALUES ($1, $2, 'project.create', $3)`, id, actor, in.Name)
		return err
	})
	return id, err
}

func (s *PmService) UpdateProject(actor, id string, in PmProjectInput) error {
	sd, ed, err := in.check()
	if err != nil {
		return err
	}
	return s.tx(id, actor, "project.update", in.Name+" · "+in.Status, func(tx *sqlx.Tx) error {
		if in.Status == "closed" {
			if err := canCloseProject(tx, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE "PmProject" SET name=$2, kind=$3, status=$4, "clientName"=$5, "clientPhone"=$6, "customerId"=$7, "companyProjectId"=$8, "siteAddress"=$9,
			"managerId"=$10, "contractValue"=$11, "advancePct"=$12, "retentionPct"=$13, "startDate"=$14, "endDate"=$15, notes=$16 WHERE id=$1`,
			id, in.Name, in.Kind, in.Status, in.ClientName, in.ClientPhone, in.CustomerID, in.CompanyProjectID, in.SiteAddress, in.ManagerID,
			in.ContractValue, in.AdvancePct, in.RetentionPct, sd, ed, in.Notes)
		return fkErr(err)
	})
}

func (s *PmService) ArchiveProject(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الأرشفة")
	}
	return s.tx(id, actor, "project.archive", reason, func(tx *sqlx.Tx) error {
		_, err := tx.Exec(`UPDATE "PmProject" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1`, id, actor, reason)
		return err
	})
}

// ═══ المراحل ═══

type PmTaskInput struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Weight        float64 `json:"weight"`
	PlannedStart  string  `json:"plannedStart"`
	PlannedEnd    string  `json:"plannedEnd"`
	ActualStart   *string `json:"actualStart"`
	ActualEnd     *string `json:"actualEnd"`
	Progress      int     `json:"progress"`
	OwnerID       *string `json:"ownerId"`
	PredecessorID *string `json:"predecessorId"`
	SortOrder     int     `json:"sortOrder"`
}

func (in *PmTaskInput) check() (ps, pe, as, ae *time.Time, err error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	switch {
	case runes(in.Code) < 1 || runes(in.Code) > 20:
		return nil, nil, nil, nil, PmUserErr("رقم المرحلة (مثل 1 أو 2.3)")
	case runes(in.Name) < 2 || runes(in.Name) > 200:
		return nil, nil, nil, nil, PmUserErr("اسم المرحلة من 2 إلى 200 حرف")
	case in.Weight <= 0 || in.Weight > 1000:
		return nil, nil, nil, nil, PmUserErr("وزن المرحلة أكبر من صفر")
	case in.Progress < 0 || in.Progress > 100:
		return nil, nil, nil, nil, PmUserErr("الإنجاز من 0 إلى 100")
	}
	if ps, err = pdate(&in.PlannedStart, "بداية المخطط"); err != nil {
		return
	}
	if pe, err = pdate(&in.PlannedEnd, "نهاية المخطط"); err != nil {
		return
	}
	if ps == nil || pe == nil {
		return nil, nil, nil, nil, PmUserErr("المرحلة تحتاج بداية ونهاية مخططة")
	}
	if pe.Before(*ps) {
		return nil, nil, nil, nil, PmUserErr("نهاية المرحلة لازم بعد بدايتها")
	}
	if as, err = pdate(in.ActualStart, "البداية الفعلية"); err != nil {
		return
	}
	if ae, err = pdate(in.ActualEnd, "النهاية الفعلية"); err != nil {
		return
	}
	if in.Progress == 100 && ae == nil {
		return nil, nil, nil, nil, PmUserErr("المرحلة الخالصة 100% تحتاج تاريخ نهاية فعلي")
	}
	if as != nil && ae != nil && ae.Before(*as) {
		return nil, nil, nil, nil, PmUserErr("النهاية الفعلية لازم بعد البداية الفعلية")
	}
	in.OwnerID, in.PredecessorID = trim(in.OwnerID), trim(in.PredecessorID)
	return
}

func (s *PmService) samePredecessor(tx *sqlx.Tx, projectID string, pred *string, self string) error {
	if pred == nil {
		return nil
	}
	if *pred == self {
		return PmUserErr("المرحلة ما تسبق نفسها")
	}
	var ok bool
	if err := tx.Get(&ok, `SELECT true FROM "PmTask" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *pred, projectID); err != nil {
		return PmUserErr("المرحلة السابقة ليست من هذا المشروع")
	}
	// ماكو حلقات: سلسلة السوابق من السابقة الجديدة ما توصل للمرحلة نفسها (12-10، المسار الحرج).
	if self != "" {
		var loop bool
		if err := tx.Get(&loop, `WITH RECURSIVE ch(id, depth) AS (SELECT $1::text, 0 UNION ALL
			SELECT t."predecessorId", ch.depth + 1 FROM "PmTask" t JOIN ch ON t.id = ch.id WHERE t."predecessorId" IS NOT NULL AND ch.depth < 500)
			SELECT EXISTS (SELECT 1 FROM ch WHERE id = $2)`, *pred, self); err != nil {
			return err
		}
		if loop {
			return PmUserErr("هذه السابقة تُحدث حلقة (المرحلة تعود لتسبق نفسها)")
		}
	}
	return nil
}

func (s *PmService) AddTask(actor, projectID string, in PmTaskInput) (string, error) {
	ps, pe, as, ae, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "task.add", in.Code+" "+in.Name, func(tx *sqlx.Tx) error {
		if err := s.samePredecessor(tx, projectID, in.PredecessorID, ""); err != nil {
			return err
		}
		return fkErr(tx.Get(&id, `INSERT INTO "PmTask" ("projectId", code, name, weight, "plannedStart", "plannedEnd", "actualStart", "actualEnd", progress, "ownerId", "predecessorId", "sortOrder")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, projectID, in.Code, in.Name, in.Weight, ps, pe, as, ae, in.Progress, in.OwnerID, in.PredecessorID, in.SortOrder))
	})
	return id, err
}

func (s *PmService) projectOf(table, id string) (string, error) {
	var pid string
	err := s.db.Get(&pid, `SELECT "projectId" FROM "`+table+`" WHERE id = $1`, id)
	if err != nil {
		return "", ErrPmNotFound
	}
	return pid, nil
}

func (s *PmService) UpdateTask(actor, taskID string, in PmTaskInput) error {
	ps, pe, as, ae, err := in.check()
	if err != nil {
		return err
	}
	pid, err := s.projectOf("PmTask", taskID)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "task.update", fmt.Sprintf("%s %s · %d%%", in.Code, in.Name, in.Progress), func(tx *sqlx.Tx) error {
		if err := s.samePredecessor(tx, pid, in.PredecessorID, taskID); err != nil {
			return err
		}
		r, err := tx.Exec(`UPDATE "PmTask" SET code=$2, name=$3, weight=$4, "plannedStart"=$5, "plannedEnd"=$6, "actualStart"=$7, "actualEnd"=$8, progress=$9, "ownerId"=$10,
			"predecessorId"=$11, "sortOrder"=$12, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`, taskID, in.Code, in.Name, in.Weight, ps, pe, as, ae, in.Progress, in.OwnerID, in.PredecessorID, in.SortOrder)
		if err != nil {
			return fkErr(err)
		}
		return mustOne(r)
	})
}

func mustOne(r sql.Result) error {
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrPmNotFound
	}
	return nil
}

// archiveRow أرشفة سطر (مرحلة/بند) بسبب.
func (s *PmService) archiveRow(actor, table, action, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب (3 حروف أو أكثر)")
	}
	pid, err := s.projectOf(table, id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, action, reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "`+table+`" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1 AND "archivedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

func (s *PmService) ArchiveTask(actor, id, reason string) error {
	return s.archiveRow(actor, "PmTask", "task.archive", id, reason)
}

// ═══ جدول الكميات ═══

type PmBoqInput struct {
	Code        string  `json:"code"`
	Section     string  `json:"section"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Qty         float64 `json:"qty"`
	UnitCost    float64 `json:"unitCost"`
	UnitPrice   float64 `json:"unitPrice"`
	DoneQty     float64 `json:"doneQty"`
	TaskID      *string `json:"taskId"`
}

func (in *PmBoqInput) check() error {
	in.Code, in.Section, in.Description, in.Unit = strings.TrimSpace(in.Code), strings.TrimSpace(in.Section), strings.TrimSpace(in.Description), strings.TrimSpace(in.Unit)
	switch {
	case runes(in.Code) < 1 || runes(in.Code) > 30:
		return PmUserErr("رقم البند")
	case runes(in.Description) < 2 || runes(in.Description) > 500:
		return PmUserErr("وصف البند")
	case runes(in.Unit) < 1 || runes(in.Unit) > 20:
		return PmUserErr("الوحدة (م، م²، عدد، كغم…)")
	case in.Qty <= 0:
		return PmUserErr("الكمية أكبر من صفر")
	case in.UnitCost < 0 || in.UnitPrice < 0 || in.DoneQty < 0:
		return PmUserErr("الأرقام ما تكون بالسالب")
	case in.DoneQty > in.Qty*2:
		return PmUserErr("المنجز أكثر من ضعف الكمية — راجع الرقم")
	}
	in.UnitCost, in.UnitPrice = float64(int64(in.UnitCost)), float64(int64(in.UnitPrice))
	in.TaskID = trim(in.TaskID)
	return nil
}

func dupErr(err error, msg string) error {
	if err != nil && strings.Contains(err.Error(), "duplicate key") {
		return PmUserErr(msg)
	}
	return fkErr(err)
}

func (s *PmService) taskInProject(tx *sqlx.Tx, pid string, tid *string) error {
	if tid == nil {
		return nil
	}
	var ok bool
	if err := tx.Get(&ok, `SELECT true FROM "PmTask" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *tid, pid); err != nil {
		return PmUserErr("المرحلة ليست من هذا المشروع")
	}
	return nil
}

func (s *PmService) AddBoq(actor, projectID string, in PmBoqInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.tx(projectID, actor, "boq.add", in.Code+" "+in.Description, func(tx *sqlx.Tx) error {
		if err := s.taskInProject(tx, projectID, in.TaskID); err != nil {
			return err
		}
		return dupErr(tx.Get(&id, `INSERT INTO "PmBoqItem" ("projectId", code, section, description, unit, qty, "unitCost", "unitPrice", "doneQty", "taskId")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, projectID, in.Code, in.Section, in.Description, in.Unit, in.Qty, in.UnitCost, in.UnitPrice, in.DoneQty, in.TaskID), "رقم البند مكرر بهذا المشروع")
	})
	return id, err
}

func (s *PmService) UpdateBoq(actor, id string, in PmBoqInput) error {
	if err := in.check(); err != nil {
		return err
	}
	pid, err := s.projectOf("PmBoqItem", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "boq.update", fmt.Sprintf("%s · منجز %g من %g", in.Code, in.DoneQty, in.Qty), func(tx *sqlx.Tx) error {
		if err := s.taskInProject(tx, pid, in.TaskID); err != nil {
			return err
		}
		r, err := tx.Exec(`UPDATE "PmBoqItem" SET code=$2, section=$3, description=$4, unit=$5, qty=$6, "unitCost"=$7, "unitPrice"=$8, "doneQty"=$9, "taskId"=$10, "updatedAt"=now()
			WHERE id=$1 AND "archivedAt" IS NULL`, id, in.Code, in.Section, in.Description, in.Unit, in.Qty, in.UnitCost, in.UnitPrice, in.DoneQty, in.TaskID)
		if err != nil {
			return dupErr(err, "رقم البند مكرر بهذا المشروع")
		}
		return mustOne(r)
	})
}

func (s *PmService) ArchiveBoq(actor, id, reason string) error {
	return s.archiveRow(actor, "PmBoqItem", "boq.archive", id, reason)
}

// ═══ الكلفة الفعلية ═══

var pmCostCats = []string{"material", "labor", "equipment", "subcontract", "transport", "overhead", "other"}

type PmCostInput struct {
	SpentOn     string  `json:"spentOn"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	Vendor      *string `json:"vendor"`
	BoqItemID   *string `json:"boqItemId"`
}

func (s *PmService) AddCost(actor, projectID string, in PmCostInput) (string, error) {
	in.Description = strings.TrimSpace(in.Description)
	d, err := pdate(&in.SpentOn, "تاريخ الصرف")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("تاريخ الصرف")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الصرف ما يكون بالمستقبل")
	case !oneOf(in.Category, pmCostCats...):
		return "", PmUserErr("اختار فئة المصروف")
	case runes(in.Description) < 2 || runes(in.Description) > 300:
		return "", PmUserErr("وصف المصروف")
	case in.Amount < 1 || in.Amount > 1e13:
		return "", PmUserErr("المبلغ أكبر من صفر")
	}
	in.Vendor, in.BoqItemID = trim(in.Vendor), trim(in.BoqItemID)
	var id string
	err = s.tx(projectID, actor, "cost.add", fmt.Sprintf("%s · %.0f", in.Description, in.Amount), func(tx *sqlx.Tx) error {
		if in.BoqItemID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "PmBoqItem" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *in.BoqItemID, projectID); err != nil {
				return PmUserErr("البند ليس من هذا المشروع")
			}
		}
		return fkErr(tx.Get(&id, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "boqItemId", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, projectID, d, in.Category, in.Description, int64(in.Amount), in.Vendor, in.BoqItemID, actor))
	})
	return id, err
}

func (s *PmService) VoidCost(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.projectOf("PmCost", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "cost.void", reason, func(tx *sqlx.Tx) error {
		// (12-11) مصروف تشغيل معدة ينلغي من سجل المعدات، حتى يبقى التشغيل ومصروفه متطابقين
		var linked bool
		if err := tx.Get(&linked, `SELECT EXISTS (SELECT 1 FROM "PmEquipmentUse" WHERE "costId"=$1 AND "voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		if linked {
			return PmUserErr("هذا مصروف تشغيل معدة: ألغِ التشغيل من تبويب المعدات")
		}
		r, err := tx.Exec(`UPDATE "PmCost" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// ═══ دفعات الزبون ═══

type PmBillingInput struct {
	Title   string  `json:"title"`
	Kind    string  `json:"kind"`
	Amount  float64 `json:"amount"`
	DueDate *string `json:"dueDate"`
	Note    *string `json:"note"`
}

func (s *PmService) AddBilling(actor, projectID string, in PmBillingInput) (string, error) {
	in.Title = strings.TrimSpace(in.Title)
	d, err := pdate(in.DueDate, "تاريخ الاستحقاق")
	switch {
	case err != nil:
		return "", err
	case runes(in.Title) < 2 || runes(in.Title) > 200:
		return "", PmUserErr("عنوان الدفعة (مثلاً: مستخلص رقم 2)")
	case !oneOf(in.Kind, "advance", "progress", "final", "retention", "variation"):
		return "", PmUserErr("نوع الدفعة")
	case in.Amount < 1 || in.Amount > 1e13:
		return "", PmUserErr("المبلغ أكبر من صفر")
	}
	var id string
	err = s.tx(projectID, actor, "billing.add", fmt.Sprintf("%s · %.0f", in.Title, in.Amount), func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmBilling" ("projectId", title, kind, amount, "dueDate", note, "createdById") VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			projectID, in.Title, in.Kind, int64(in.Amount), d, trim(in.Note), actor)
	})
	return id, err
}

type PmBillingStep struct {
	Action     string  `json:"action"` // invoice | pay | void
	PaidAmount float64 `json:"paidAmount"`
	Reason     string  `json:"reason"`
}

// StepBilling مخطط ← مفوتر ← مستلم (جزئي يبقى «مفوتر» لحد ما يكمل)، أو إلغاء بسبب.
func (s *PmService) StepBilling(actor, id string, in PmBillingStep) error {
	pid, err := s.projectOf("PmBilling", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "billing."+in.Action, fmt.Sprintf("%.0f %s", in.PaidAmount, in.Reason), func(tx *sqlx.Tx) error {
		var b struct {
			Status     string     `db:"status"`
			Amount     float64    `db:"amount"`
			PaidAmount float64    `db:"paidAmount"`
			VoidedAt   *time.Time `db:"voidedAt"`
		}
		if err := tx.Get(&b, `SELECT status, amount::float8 AS amount, "paidAmount"::float8 AS "paidAmount", "voidedAt" FROM "PmBilling" WHERE id=$1 FOR UPDATE`, id); err != nil {
			return ErrPmNotFound
		}
		if b.VoidedAt != nil {
			return PmUserErr("الدفعة ملغاة")
		}
		switch in.Action {
		case "invoice":
			if b.Status != "planned" {
				return PmUserErr("الدفعة مفوترة من قبل")
			}
			_, err := tx.Exec(`UPDATE "PmBilling" SET status='invoiced', "invoicedAt"=now(), "updatedAt"=now() WHERE id=$1`, id)
			return err
		case "pay":
			if b.Status == "planned" {
				return PmUserErr("فوتر الدفعة أول")
			}
			paid := b.PaidAmount + float64(int64(in.PaidAmount))
			if in.PaidAmount < 1 || paid > b.Amount {
				return PmUserErr(fmt.Sprintf("المبلغ المستلم لازم بين 1 و%.0f", b.Amount-b.PaidAmount))
			}
			st := "invoiced"
			if paid == b.Amount {
				st = "paid"
			}
			_, err := tx.Exec(`UPDATE "PmBilling" SET "paidAmount"=$2, status=$3, "paidAt"=now(), "updatedAt"=now() WHERE id=$1`, id, paid, st)
			return err
		case "void":
			if runes(in.Reason) < 3 {
				return PmUserErr("اكتب سبب الإلغاء")
			}
			if b.PaidAmount > 0 {
				return PmUserErr("الدفعة فيها مبلغ مستلم — لا يمكن إلغاؤها")
			}
			_, err := tx.Exec(`UPDATE "PmBilling" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3, "updatedAt"=now() WHERE id=$1`, id, actor, strings.TrimSpace(in.Reason))
			return err
		}
		return PmUserErr("حركة غير معروفة")
	})
}

// ═══ الأوامر التغييرية ═══

type PmChangeInput struct {
	Title  string  `json:"title"`
	Reason string  `json:"reason"`
	Amount float64 `json:"amount"`
	Days   int     `json:"days"`
}

func (s *PmService) AddChange(actor, projectID string, in PmChangeInput) (string, error) {
	in.Title, in.Reason = strings.TrimSpace(in.Title), strings.TrimSpace(in.Reason)
	switch {
	case runes(in.Title) < 2 || runes(in.Title) > 200:
		return "", PmUserErr("عنوان الأمر التغييري")
	case runes(in.Reason) < 3:
		return "", PmUserErr("اكتب سبب التغيير")
	case in.Days < -365 || in.Days > 3650:
		return "", PmUserErr("الأيام بين -365 و3650")
	case in.Amount == 0 && in.Days == 0:
		return "", PmUserErr("التغيير لازم يغيّر المبلغ أو المدة")
	}
	var id string
	err := s.tx(projectID, actor, "change.add", fmt.Sprintf("%s · %.0f · %d يوم", in.Title, in.Amount, in.Days), func(tx *sqlx.Tx) error {
		var n int
		if err := tx.Get(&n, `SELECT COUNT(*) + 1 FROM "PmChange" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmChange" ("projectId", code, title, reason, amount, days, "requestedById") VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			projectID, fmt.Sprintf("CO-%02d", n), in.Title, in.Reason, int64(in.Amount), in.Days, actor)
	})
	return id, err
}

// DecideChange موافقة أو رفض. الي طلبه ما يوافق عليه بنفسه، إلا المالك.
func (s *PmService) DecideChange(actor, actorRole string, isOwner bool, id, decision, note string) error {
	if decision != "approved" && decision != "rejected" {
		return PmUserErr("القرار: موافقة أو رفض")
	}
	note = strings.TrimSpace(note)
	if decision == "rejected" && runes(note) < 3 {
		return PmUserErr("اكتب سبب الرفض")
	}
	pid, err := s.projectOf("PmChange", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "change."+decision, note, func(tx *sqlx.Tx) error {
		var st, req string
		if err := tx.QueryRow(`SELECT status, "requestedById" FROM "PmChange" WHERE id=$1 FOR UPDATE`, id).Scan(&st, &req); err != nil {
			return ErrPmNotFound
		}
		if st != "pending" {
			return PmUserErr("الأمر انقرر من قبل")
		}
		if req == actor && !isOwner {
			return PmUserErr("من طلب التغيير لا يوافق عليه بنفسه — دع غيره يقرر")
		}
		var n *string
		if note != "" {
			n = &note
		}
		_, err := tx.Exec(`UPDATE "PmChange" SET status=$2, "decidedById"=$3, "decidedAt"=now(), "decisionNote"=$4 WHERE id=$1`, id, decision, actor, n)
		return err
	})
}

// ═══ المخاطر ═══

type PmRiskInput struct {
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Detail      *string `json:"detail"`
	Probability int     `json:"probability"`
	Impact      int     `json:"impact"`
	OwnerID     *string `json:"ownerId"`
	Mitigation  *string `json:"mitigation"`
	DueDate     *string `json:"dueDate"`
}

func (in *PmRiskInput) check() (*time.Time, error) {
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case !oneOf(in.Kind, "risk", "issue"):
		return nil, PmUserErr("خطر (ممكن يصير) لو مشكلة (صايرة)")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return nil, PmUserErr("عنوان الخطر")
	case in.Probability < 1 || in.Probability > 5 || in.Impact < 1 || in.Impact > 5:
		return nil, PmUserErr("الاحتمال والأثر من 1 إلى 5")
	}
	in.Detail, in.OwnerID, in.Mitigation = trim(in.Detail), trim(in.OwnerID), trim(in.Mitigation)
	return pdate(in.DueDate, "موعد المعالجة")
}

func (s *PmService) AddRisk(actor, projectID string, in PmRiskInput) (string, error) {
	d, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "risk.add", fmt.Sprintf("%s · %d×%d", in.Title, in.Probability, in.Impact), func(tx *sqlx.Tx) error {
		return fkErr(tx.Get(&id, `INSERT INTO "PmRisk" ("projectId", kind, title, detail, probability, impact, "ownerId", mitigation, "dueDate", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, projectID, in.Kind, in.Title, in.Detail, in.Probability, in.Impact, in.OwnerID, in.Mitigation, d, actor))
	})
	return id, err
}

func (s *PmService) UpdateRisk(actor, id string, in PmRiskInput) error {
	d, err := in.check()
	if err != nil {
		return err
	}
	pid, err := s.projectOf("PmRisk", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "risk.update", fmt.Sprintf("%s · %d×%d", in.Title, in.Probability, in.Impact), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmRisk" SET kind=$2, title=$3, detail=$4, probability=$5, impact=$6, "ownerId"=$7, mitigation=$8, "dueDate"=$9, "updatedAt"=now()
			WHERE id=$1 AND status='open'`, id, in.Kind, in.Title, in.Detail, in.Probability, in.Impact, in.OwnerID, in.Mitigation, d)
		if err != nil {
			return fkErr(err)
		}
		return mustOne(r)
	})
}

func (s *PmService) CloseRisk(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("كيف حُلّ؟ اكتب ملاحظة الإغلاق")
	}
	pid, err := s.projectOf("PmRisk", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "risk.close", note, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmRisk" SET status='closed', "closedAt"=now(), "closedById"=$2, "closeNote"=$3, "updatedAt"=now() WHERE id=$1 AND status='open'`, id, actor, note)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// ═══ يومية الموقع ═══

type PmLogInput struct {
	LogDate  string  `json:"logDate"`
	Workers  int     `json:"workers"`
	Weather  *string `json:"weather"`
	Summary  string  `json:"summary"`
	Problems *string `json:"problems"`
}

// SaveLog وحدة لكل يوم — نفس اليوم ينعدّل.
func (s *PmService) SaveLog(actor, projectID string, in PmLogInput) error {
	in.Summary = strings.TrimSpace(in.Summary)
	d, err := pdate(&in.LogDate, "التاريخ")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("التاريخ")
	case d.After(s.Today()):
		return PmUserErr("اليومية لا تُكتب للمستقبل")
	case in.Workers < 0 || in.Workers > 5000:
		return PmUserErr("عدد العمال")
	case runes(in.Summary) < 3 || runes(in.Summary) > 4000:
		return PmUserErr("ماذا أُنجز اليوم؟")
	}
	return s.tx(projectID, actor, "log.save", in.LogDate, func(tx *sqlx.Tx) error {
		_, err := tx.Exec(`INSERT INTO "PmDailyLog" ("projectId", "logDate", workers, weather, summary, problems, "createdById") VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT ("projectId", "logDate") DO UPDATE SET workers=EXCLUDED.workers, weather=EXCLUDED.weather, summary=EXCLUDED.summary, problems=EXCLUDED.problems, "updatedAt"=now()`,
			projectID, d, in.Workers, trim(in.Weather), in.Summary, trim(in.Problems), actor)
		return err
	})
}
