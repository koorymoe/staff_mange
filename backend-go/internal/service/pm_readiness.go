package service

// ═══ 🏁 مركز القيادة ← جاهزية التسليم (الموجة الثانية، الوحدة ٣٥) ═══
// قراءة فقط، بلا جداول: تجمع من كل سجلات المشروع شنو باقي قبل ما ينسلّم للزبون — المراحل، النقص
// وعدم المطابقة، القياسات غير المطابقة، التقديمات، ملف التسليم، المخططات كما نُفّذت، الرخص، الأوامر
// التغييرية، حوادث السلامة، والمواد. «مانع» = نفس شروط التسليم الموجودة (نقص حرج أو عدم مطابقة
// عالية) فالقائمة ما تخترع قاعدة جديدة؛ والباقي تنبيه. وصفحة لكل المشاريع القائمة مرتبة بالأقرب
// موعد تسليم.

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

type PmReadyCheck struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Tab   string `json:"tab"`   // تبويب المشروع اللي يعالجه
	Level string `json:"level"` // block | warn
	Count int    `json:"count"`
	OK    bool   `json:"ok"`
	Done  string `json:"done"` // نص البند لما يكون جاهزاً
	Hint  string `json:"hint,omitempty"`
}

type PmReadiness struct {
	ProjectID string         `json:"projectId"`
	Checks    []PmReadyCheck `json:"checks"`
	Ready     int            `json:"ready"`
	Total     int            `json:"total"`
	Blocking  int            `json:"blocking"`
	Handover  *string        `json:"handoverDate"`
}

type pmReadyCounts struct {
	Tasks       int     `db:"tasks"`
	Punch       int     `db:"punch"`
	Ncr         int     `db:"ncr"`
	SiteOther   int     `db:"siteOther"`
	TestFails   int     `db:"testFails"`
	Tests       int     `db:"tests"`
	Submittals  int     `db:"submittals"`
	DocsPending int     `db:"docsPending"`
	Docs        int     `db:"docs"`
	AsBuilt     int     `db:"asBuilt"`
	Drawings    int     `db:"drawings"`
	Permits     int     `db:"permits"`
	Changes     int     `db:"changes"`
	Safety      int     `db:"safety"`
	Materials   int     `db:"materials"`
	Purchases   int     `db:"purchases"`
	Kind        string  `db:"kind"`
	Handover    *string `db:"handoverDate"`
}

// pmReadySQL العدّادات لمشروع واحد ($1). الأقسام تطابق شروط كل وحدة بالضبط.
const pmReadySQL = `SELECT p.kind, to_char(p."handoverDate",'YYYY-MM-DD') AS "handoverDate",
	(SELECT count(*) FROM "PmTask" t WHERE t."projectId"=p.id AND t."archivedAt" IS NULL AND t.progress < 100) AS tasks,
	(SELECT count(*) FROM "PmSiteItem" si WHERE si."projectId"=p.id AND ` + pmSiteOpen + ` AND si.kind='punch' AND si.severity='critical') AS punch,
	(SELECT count(*) FROM "PmSiteItem" si WHERE si."projectId"=p.id AND ` + pmSiteOpen + ` AND si.kind='ncr' AND si.severity IN ('high','critical')) AS ncr,
	(SELECT count(*) FROM "PmSiteItem" si WHERE si."projectId"=p.id AND ` + pmSiteOpen + `
		AND NOT (si.kind='punch' AND si.severity='critical') AND NOT (si.kind='ncr' AND si.severity IN ('high','critical'))) AS "siteOther",
	(SELECT count(*) FROM "PmTest" t WHERE t."projectId"=p.id AND ` + pmTestOpenCond + `) AS "testFails",
	(SELECT count(*) FROM "PmTest" t WHERE t."projectId"=p.id AND t."voidedAt" IS NULL) AS tests,
	(SELECT count(*) FROM "PmSubmittal" s WHERE s."projectId"=p.id AND s.status IN ('submitted','resubmit')
		AND NOT EXISTS (SELECT 1 FROM "PmSubmittal" c WHERE c."parentId"=s.id AND c.status<>'cancelled')) AS submittals,
	(SELECT count(*) FROM "PmHandoverDoc" h WHERE h."projectId"=p.id AND h."voidedAt" IS NULL AND h.required AND h.status IN ('pending','received')) AS "docsPending",
	(SELECT count(*) FROM "PmHandoverDoc" h WHERE h."projectId"=p.id AND h."voidedAt" IS NULL) AS docs,
	(SELECT count(*) FROM (SELECT DISTINCT ON (r."drawingId") r.purpose FROM "PmDrawingRev" r JOIN "PmDrawing" d ON d.id=r."drawingId"
		WHERE d."projectId"=p.id AND d."retiredAt" IS NULL AND r."voidedAt" IS NULL ORDER BY r."drawingId", r.ord DESC) lr WHERE lr.purpose<>'as_built') AS "asBuilt",
	(SELECT count(*) FROM "PmDrawing" d WHERE d."projectId"=p.id AND d."retiredAt" IS NULL) AS drawings,
	(SELECT count(*) FROM "PmPermit" x WHERE x."projectId"=p.id AND x."voidedAt" IS NULL AND x.status IN ('preparing','submitted')) AS permits,
	(SELECT count(*) FROM "PmChange" c WHERE c."projectId"=p.id AND c.status='pending') AS changes,
	(SELECT count(*) FROM "PmSafetyEvent" e WHERE e."projectId"=p.id AND e."voidedAt" IS NULL AND e.status='open') AS safety,
	(SELECT count(*) FROM "PmMaterialRequest" m WHERE m."projectId"=p.id AND m.status IN ('submitted','approved')) AS materials,
	(SELECT count(*) FROM "PmPurchaseOrder" o WHERE o."projectId"=p.id AND o.status='ordered') AS purchases
	FROM "PmProject" p WHERE p.id=$1 AND p."archivedAt" IS NULL`

func readinessFrom(pid string, c pmReadyCounts) *PmReadiness {
	out := &PmReadiness{ProjectID: pid, Checks: []PmReadyCheck{}, Handover: c.Handover}
	add := func(key, label, done, tab, level string, n int, hint string) {
		out.Checks = append(out.Checks, PmReadyCheck{Key: key, Label: label, Done: done, Tab: tab, Level: level, Count: n, OK: n == 0, Hint: hint})
	}
	add("punch", "نقص حرج مفتوح", "لا نقص حرج", "site", "block", c.Punch, "يمنع التسليم")
	add("ncr", "عدم مطابقة عالية مفتوحة", "لا عدم مطابقة عالية", "site", "block", c.Ncr, "يمنع التسليم")
	add("tasks", "مراحل لم تكتمل", "المراحل مكتملة", "plan", "warn", c.Tasks, "")
	add("site", "بنود موقع أخرى مفتوحة", "بنود الموقع مغلقة", "site", "warn", c.SiteOther, "نقص، فحص، استفسار")
	add("tests", "قياسات غير مطابقة بلا إعادة", "القياسات مطابقة", "tests", "warn", c.TestFails, "")
	if (c.Kind == "solar" || c.Kind == "electrical") && c.Tests == 0 {
		add("tests_none", "لا قياسات مسجلة (العزل والتأريض والسلاسل)", "القياسات مسجلة", "tests", "warn", 1, "مشروع كهربائي أو شمسي")
	}
	add("submittals", "تقديمات بانتظار الاعتماد", "التقديمات معتمدة", "submittals", "warn", c.Submittals, "")
	add("docs", "بنود مطلوبة بملف التسليم لم تصل الزبون", "ملف التسليم مكتمل", "handover", "warn", c.DocsPending, "")
	if c.Docs == 0 {
		add("docs_none", "ملف التسليم فارغ", "ملف التسليم موجود", "handover", "warn", 1, "أضف القائمة المعتادة")
	}
	if c.Drawings > 0 {
		add("as_built", "مخططات بلا مراجعة «كما نُفّذ»", "المخططات كما نُفّذت", "drawings", "warn", c.AsBuilt, "")
	}
	add("permits", "رخص لم تصدر", "الرخص صادرة", "permits", "warn", c.Permits, "")
	add("changes", "أوامر تغييرية بلا قرار", "الأوامر التغييرية محسومة", "changes", "warn", c.Changes, "")
	add("safety", "حوادث سلامة مفتوحة", "حوادث السلامة مغلقة", "safety", "warn", c.Safety, "")
	add("materials", "طلبات مواد وأوامر شراء مفتوحة", "المواد مسوّاة", "materials", "warn", c.Materials+c.Purchases, "")
	for _, ch := range out.Checks {
		out.Total++
		if ch.OK {
			out.Ready++
		} else if ch.Level == "block" {
			out.Blocking++
		}
	}
	return out
}

// Readiness جاهزية تسليم المشروع.
func (s *PmService) Readiness(projectID string) (*PmReadiness, error) {
	return readinessOf(s.db, projectID)
}

func readinessOf(q sqlx.Queryer, projectID string) (*PmReadiness, error) {
	var c pmReadyCounts
	if err := sqlx.Get(q, &c, pmReadySQL, projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPmNotFound
		}
		return nil, err
	}
	return readinessFrom(projectID, c), nil
}

type PmReadyRow struct {
	ProjectID string         `db:"id" json:"projectId"`
	Code      string         `db:"code" json:"code"`
	Name      string         `db:"name" json:"name"`
	Kind      string         `db:"kind" json:"kind"`
	Status    string         `db:"status" json:"status"`
	EndDate   *string        `db:"endDate" json:"endDate"`
	DaysLeft  *int           `db:"daysLeft" json:"daysLeft"` // سالب = فات موعد التسليم
	Ready     int            `db:"-" json:"ready"`
	Total     int            `db:"-" json:"total"`
	Blocking  int            `db:"-" json:"blocking"`
	Open      []PmReadyCheck `db:"-" json:"open"` // البنود غير الجاهزة بس
}

type PmReadyBoard struct {
	Projects []PmReadyRow `json:"projects"`
	Today    string       `json:"today"`
}

// ReadinessBoard كل المشاريع القائمة اللي ما انسلّمت (متعاقد، قيد التنفيذ، متوقف، بالإغلاق)
// مرتبة بالأقرب موعد نهاية.
func (s *PmService) ReadinessBoard() (*PmReadyBoard, error) {
	today := s.Today()
	out := &PmReadyBoard{Projects: []PmReadyRow{}, Today: today.Format("2006-01-02")}
	if err := s.db.Select(&out.Projects, `SELECT p.id, p.code, p.name, p.kind, p.status, to_char(p."endDate",'YYYY-MM-DD') AS "endDate",
		(p."endDate" - $1::date) AS "daysLeft"
		FROM "PmProject" p WHERE p."archivedAt" IS NULL AND p."handoverDate" IS NULL AND p.status IN ('contracted','active','on_hold','closing')
		ORDER BY p."endDate" NULLS LAST, p.name`, today); err != nil {
		return nil, err
	}
	for i := range out.Projects {
		r, err := readinessOf(s.db, out.Projects[i].ProjectID)
		if err != nil {
			return nil, err
		}
		row := &out.Projects[i]
		row.Ready, row.Total, row.Blocking, row.Open = r.Ready, r.Total, r.Blocking, []PmReadyCheck{}
		for _, ch := range r.Checks {
			if !ch.OK {
				row.Open = append(row.Open, ch)
			}
		}
	}
	return out, nil
}
