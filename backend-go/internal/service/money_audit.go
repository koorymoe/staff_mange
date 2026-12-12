package service

import (
	"fmt"
	"math"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/repository"
)

// ═══ 🔎 فحص الأرقام (دازاي 11-26) ═══
// «هل كل الفواتير بليدر؟ هل كل المبالغ حسبها النظام؟ الصافي صحيح؟ شكد إدخال الشركة؟
//  هل تقييم الموظفين صحيح؟ … لازم النتيجه صحيحه». الفترة من 26 لـ25.
// قراءة بس — ما يغيّر ولا رقم. كل فحص: ✅ أو ❌ ويا العدد وقائمة الي سببته.

type AuditItem struct {
	Ref    string  `db:"ref" json:"ref"`       // كود الحجز/الفاتورة أو اسم الموظف
	Label  string  `db:"label" json:"label"`   // شرح قصير
	Amount float64 `db:"amount" json:"amount"` // مبلغ إذا يخص
	Date   string  `db:"date" json:"date"`
}

type AuditCheck struct {
	Key   string      `json:"key"`
	Title string      `json:"title"`
	Why   string      `json:"why"` // ليش مهم
	OK    bool        `json:"ok"`
	Warn  bool        `json:"warn,omitempty"` // مو خطأ أكيد، بس يستاهل نظرة
	Count int         `json:"count"`
	Value string      `json:"value,omitempty"`
	Items []AuditItem `json:"items,omitempty"`
}

type AuditSection struct {
	Title  string       `json:"title"`
	Checks []AuditCheck `json:"checks"`
}

type AuditMoneyLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note,omitempty"`
	Bold   bool    `json:"bold,omitempty"`
}

type MoneyAudit struct {
	Period   string           `json:"period"`
	From     string           `json:"from"`
	To       string           `json:"to"`
	Problems int              `json:"problems"`
	Money    []AuditMoneyLine `json:"money"`
	Sections []AuditSection   `json:"sections"`
}

const auditListLimit = 60

type MoneyAuditService struct {
	db     *sqlx.DB
	scores *MatrixScoreService
}

func NewMoneyAuditService(db *sqlx.DB, scores *MatrixScoreService) *MoneyAuditService {
	return &MoneyAuditService{db: db, scores: scores}
}

// auditPeriod حدود الفترة (26 → 25) بتوقيت بغداد؛ to حصري (أول يوم بعد النهاية).
func auditPeriod(label string, now time.Time) (string, time.Time, time.Time) {
	if _, err := time.Parse("2006-01", label); err != nil {
		label = repository.PeriodOf(now.In(debriefLoc), 26)
	}
	a, b := repository.PeriodRange(label, 26)
	from := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, debriefLoc)
	to := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, debriefLoc).AddDate(0, 0, 1)
	return label, from, to
}

// الفواتير المحسوبة: مو مسودة ومو ملغية.
const auditInv = `WITH inv AS (
	SELECT li.id, li."bookingId", li."employeeId", li."netTotal"::float8 AS n, li."createdAt", li."isFree", li."accountingCode"
	FROM "LeaderInvoice" li
	WHERE li."revokedAt" IS NULL AND li.status <> 'DRAFT' AND li."createdAt" >= $1 AND li."createdAt" < $2
)`

func (s *MoneyAuditService) list(q string, args ...any) []AuditItem {
	out := []AuditItem{}
	if err := s.db.Select(&out, q, args...); err != nil {
		return []AuditItem{{Ref: "⚠️", Label: "تعذر الفحص: " + err.Error()}}
	}
	return out
}

func check(key, title, why string, items []AuditItem) AuditCheck {
	c := AuditCheck{Key: key, Title: title, Why: why, Count: len(items), OK: len(items) == 0}
	if len(items) > auditListLimit {
		items = items[:auditListLimit]
	}
	c.Items = items
	return c
}

func iqd(v float64) string {
	n := int64(math.Round(v))
	s := fmt.Sprintf("%d", n)
	if n < 0 {
		s = s[1:]
	}
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	if n < 0 {
		out = "-" + out
	}
	return out + " د.ع"
}

func (s *MoneyAuditService) Run(label string) (*MoneyAudit, error) {
	period, from, to := auditPeriod(label, time.Now())
	a := &MoneyAudit{Period: period, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02")}

	// ── ١) الفواتير والليدر ──
	inv := AuditSection{Title: "🧾 الفواتير والليدر"}
	inv.Checks = append(inv.Checks, check("no_leader", "فواتير بلا ليدر",
		"في الفاتورة بلا ليدر لا تذهب حصة الليدر لأحد وتُحسب للشركة، ويأخذ الفنيون نسبة «بلا ليدر».",
		s.list(auditInv+`,`+auditCrew+`
			SELECT COALESCE(b.code, inv."accountingCode") AS ref, 'الكادر بلا ليدر' AS label, inv.n AS amount, to_char(inv."createdAt", 'YYYY-MM-DD') AS date
			FROM inv LEFT JOIN cnt ON cnt.inv = inv.id LEFT JOIN "Booking" b ON b.id = inv."bookingId"
			WHERE NOT COALESCE(cnt.has_lead, false) AND COALESCE(cnt.techs, 0) > 0 ORDER BY inv."createdAt"`, from, to)))
	inv.Checks = append(inv.Checks, check("no_crew", "فواتير بلا كادر أبد",
		"أموالها لا تُحسب لأي فني في الإحصائيات (إلا إذا كان من فوترها ليدراً).",
		s.list(auditInv+`,`+auditCrew+`
			SELECT COALESCE(b.code, inv."accountingCode") AS ref, 'ماكو عمولات ولا تكليف' AS label, inv.n AS amount, to_char(inv."createdAt", 'YYYY-MM-DD') AS date
			FROM inv LEFT JOIN cnt ON cnt.inv = inv.id LEFT JOIN "Booking" b ON b.id = inv."bookingId"
			WHERE cnt.inv IS NULL ORDER BY inv."createdAt"`, from, to)))
	inv.Checks = append(inv.Checks, check("dup_invoice", "أكثر من فاتورة لنفس الحجز",
		"قد تُحسب الأموال مرتين.",
		s.list(auditInv+`
			SELECT COALESCE(b.code, '?') AS ref, count(*)::text || ' فواتير' AS label, sum(inv.n) AS amount, to_char(min(inv."createdAt"), 'YYYY-MM-DD') AS date
			FROM inv LEFT JOIN "Booking" b ON b.id = inv."bookingId" WHERE inv."bookingId" IS NOT NULL
			GROUP BY b.code, inv."bookingId" HAVING count(*) > 1 ORDER BY 4`, from, to)))
	inv.Checks = append(inv.Checks, check("done_no_invoice", "حجوزات مكتملة بلا فاتورة",
		"عمل انتهى لكن أمواله غير داخلة في أي حساب.",
		s.list(`SELECT b.code AS ref, COALESCE(s.name, 'بلا خدمة') || CASE WHEN b."bookingType"::text = 'INTERNAL' THEN ' (داخلي)' ELSE '' END AS label,
				COALESCE(b."amountCollected", 0) AS amount, to_char(b."completedAt", 'YYYY-MM-DD') AS date
			FROM "Booking" b LEFT JOIN "Service" s ON s.id = b."serviceId"
			WHERE b.status = 'COMPLETED' AND b."completedAt" >= $1 AND b."completedAt" < $2 AND b."bookingType"::text <> 'INTERNAL'
			  AND NOT EXISTS (SELECT 1 FROM "LeaderInvoice" li WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL AND li.status <> 'DRAFT')
			ORDER BY b."completedAt"`, from, to)))
	inv.Checks = append(inv.Checks, check("drafts", "فواتير مسودة (ما منحسبة)",
		"المسودة لا تدخل في أي رقم حتى تُعتمد.",
		s.list(`SELECT COALESCE(b.code, li."accountingCode") AS ref, 'مسودة' AS label, li."netTotal"::float8 AS amount, to_char(li."createdAt", 'YYYY-MM-DD') AS date
			FROM "LeaderInvoice" li LEFT JOIN "Booking" b ON b.id = li."bookingId"
			WHERE li.status = 'DRAFT' AND li."revokedAt" IS NULL AND li."createdAt" >= $1 AND li."createdAt" < $2 ORDER BY li."createdAt"`, from, to)))
	inv.Checks = append(inv.Checks, check("zero_invoice", "فواتير مبلغها صفر (ليست مجانية)",
		"فاتورة بلا مبلغ وغير مؤشّرة مجانية = نسيان إدخال.",
		s.list(auditInv+`
			SELECT COALESCE(b.code, inv."accountingCode") AS ref, 'المبلغ صفر' AS label, inv.n AS amount, to_char(inv."createdAt", 'YYYY-MM-DD') AS date
			FROM inv LEFT JOIN "Booking" b ON b.id = inv."bookingId" WHERE inv.n <= 0 AND NOT inv."isFree" ORDER BY inv."createdAt"`, from, to)))
	a.Sections = append(a.Sections, inv)

	// ── ٢) هل النظام حسب كل المبالغ؟ ──
	calc := AuditSection{Title: "🧮 هل المبالغ محسوبة صح؟"}
	calc.Checks = append(calc.Checks, check("collected_mismatch", "المستلم بالحجز يختلف عن مبلغ الفاتورة",
		"المبلغ المكتوب «مستلم» في الحجز لا يساوي صافي الفاتورة (فرق أكثر من 1,000 د.ع).",
		s.list(auditInv+`
			SELECT b.code AS ref, 'المستلم ' || to_char(b."amountCollected", 'FM999,999,999,990') || ' · الفاتورة ' || to_char(inv.n, 'FM999,999,999,990') AS label,
				(b."amountCollected" - inv.n) AS amount, to_char(inv."createdAt", 'YYYY-MM-DD') AS date
			FROM inv JOIN "Booking" b ON b.id = inv."bookingId"
			WHERE b."amountCollected" IS NOT NULL AND abs(b."amountCollected" - inv.n) > 1000 ORDER BY abs(b."amountCollected" - inv.n) DESC`, from, to)))
	calc.Checks = append(calc.Checks, check("not_collected", "فواتير بلا مبلغ مستلم بالحجز",
		"الفاتورة موجودة لكن لم يُكتب في الحجز كم استُلم فعلاً.",
		s.list(auditInv+`
			SELECT b.code AS ref, 'ما مسجّل مستلم' AS label, inv.n AS amount, to_char(inv."createdAt", 'YYYY-MM-DD') AS date
			FROM inv JOIN "Booking" b ON b.id = inv."bookingId"
			WHERE b."amountCollected" IS NULL AND inv.n > 0 ORDER BY inv."createdAt"`, from, to)))

	// مطابقة: مجموع حصص الإحصائيات = المتوقع من كل فاتورة حسب النسب
	ms := repository.LoadMoneySplit(s.db)
	var tot struct {
		Invoices int     `db:"invoices"`
		Total    float64 `db:"total"`
		Expected float64 `db:"expected"`
	}
	_ = s.db.Get(&tot, auditInv+`,`+auditCrew+`
		SELECT count(*)::int AS invoices, COALESCE(sum(inv.n), 0)::float8 AS total,
			COALESCE(sum(CASE WHEN cnt.inv IS NULL THEN 0
				ELSE inv.n * ((CASE WHEN cnt.has_lead THEN $3::float8 ELSE 0 END) + (CASE WHEN cnt.techs > 0 THEN (CASE WHEN cnt.has_lead THEN $4::float8 ELSE $5::float8 END) ELSE 0 END)) / 100.0 END), 0)::float8 AS expected
		FROM inv LEFT JOIN cnt ON cnt.inv = inv.id`, from, to, ms.StatsLeaderPct, ms.StatsTechPct, ms.StatsNoLeaderTechPct)
	rev, _ := s.scores.Repo().Revenue(from, to, "")
	var work, booked, proj, gps float64
	for _, r := range rev {
		switch r.Kind {
		case "WORK":
			work += r.Amount
		case "BOOKED":
			booked += r.Amount
		case "PROJECT":
			proj += r.Amount
		case "GPS":
			gps += r.Amount
		}
	}
	var rework float64
	_ = s.db.Get(&rework, `SELECT COALESCE(sum(amount), 0)::float8 FROM "ReworkAdjustment" WHERE "createdAt" >= $1 AND "createdAt" < $2`, from, to)
	var leaderOnly float64 // فواتير بلا كادر والي فوترها ليدر: ياخذ نسبة الليدر
	_ = s.db.Get(&leaderOnly, auditInv+`,`+auditCrew+`
		SELECT COALESCE(sum(inv.n * $3::float8 / 100.0), 0)::float8 FROM inv JOIN "Employee" e ON e.id = inv."employeeId"
		WHERE e."isLeader" AND e.role::text <> 'SERVICE_MANAGER' AND NOT EXISTS (SELECT 1 FROM crew2 WHERE crew2.inv = inv.id)`, from, to, ms.StatsLeaderPct)
	diff := work - (tot.Expected + leaderOnly + rework)
	c := AuditCheck{Key: "split_match", Title: "حصص الموظفين بالإحصائيات = النسب × الفواتير",
		Why:   fmt.Sprintf("النسب الحالية: ليدر %.0f٪ · فنيين %.0f٪ (يتقاسمونها) · فني بلا ليدر %.0f٪.", ms.StatsLeaderPct, ms.StatsTechPct, ms.StatsNoLeaderTechPct),
		Value: fmt.Sprintf("المحسوب %s · المتوقع %s · الفرق %s", iqd(work), iqd(tot.Expected+leaderOnly+rework), iqd(diff))}
	c.OK = math.Abs(diff) < 1
	if !c.OK {
		c.Count = 1
	}
	calc.Checks = append(calc.Checks, c)
	calc.Checks = append(calc.Checks, AuditCheck{Key: "booked_match", Title: "«الحجوزات التي سجّلها» = مجموع الفواتير",
		Why: "كل فاتورة تُحسب مرة واحدة لمن سجّل الحجز.", OK: math.Abs(booked-tot.Total) < 1 || booked <= tot.Total,
		Warn: booked < tot.Total-1, Value: fmt.Sprintf("المحسوب %s من %s (الفرق = فواتير حجوزها بلا منشئ)", iqd(booked), iqd(tot.Total))})
	a.Sections = append(a.Sections, calc)

	// ── ٢ب) المرحلة ٥ (12-10): الإيراد بتعريف v2 — مقارنة فقط، لا يغيّر أي رقم ──
	a.Sections = append(a.Sections, s.revenueV2(from, to))
	// ── ٢ج) المرحلة ٦أ (12-11): حالات الحجز بتعريف v2 — مقارنة فقط ──
	a.Sections = append(a.Sections, s.bookingStatesV2(from, to))
	a.Sections = append(a.Sections, s.customersV2(from, to))
	a.Sections = append(a.Sections, s.attendanceV2(from, to))
	a.Sections = append(a.Sections, s.evaluationV2(from, to))
	a.Sections = append(a.Sections, s.procurementV2(from, to))
	a.Sections = append(a.Sections, s.fleetV2(from, to))
	a.Sections = append(a.Sections, s.gpsV2(from, to))
	a.Sections = append(a.Sections, s.quotationV2(from, to))
	a.Sections = append(a.Sections, s.servicesV2(from, to))
	a.Sections = append(a.Sections, s.employmentV2(from, to))

	// ── ٣) إدخال الشركة والصافي ──
	var cp repository.CompanyProfit
	cp, _ = s.scores.Repo().CompanyProfit(from, to)
	var salaries, expenses float64
	var costPeople int
	_ = s.db.Get(&salaries, `SELECT COALESCE(sum(salary), 0)::float8 FROM "CostEmployee"`)
	_ = s.db.Get(&costPeople, `SELECT count(*)::int FROM "CostEmployee"`)
	_ = s.db.Get(&expenses, `SELECT COALESCE(sum(amount), 0)::float8 FROM "CostExpense" WHERE month = $1`, period)
	a.Money = []AuditMoneyLine{
		{Label: "فواتير الحجوزات (المعتمدة)", Amount: cp.Total, Note: fmt.Sprintf("%d فاتورة", cp.Invoices)},
		{Label: "دفعات المشاريع", Amount: proj},
		{Label: "تجديد اشتراكات الـGPS", Amount: gps},
		{Label: "إدخال الشركة الكلي", Amount: cp.Total + proj + gps, Bold: true},
		{Label: fmt.Sprintf("− حصة الليادر (%.0f٪)", ms.RevenueLeaderPct), Amount: -cp.Leaders},
		{Label: fmt.Sprintf("− حصة الفنيين (%.0f٪)", ms.RevenueTechPct), Amount: -cp.Techs},
		{Label: "= حصة الشركة من الحجوزات", Amount: cp.Company, Bold: true},
		{Label: "− الرواتب (من التكاليف)", Amount: -salaries, Note: fmt.Sprintf("%d موظف مدخّل", costPeople)},
		{Label: "− مصاريف الشهر (من التكاليف)", Amount: -expenses},
		{Label: "= الصافي (حصة الشركة + المشاريع + الـGPS − الرواتب − المصاريف)", Amount: cp.Company + proj + gps - salaries - expenses, Bold: true},
	}
	money := AuditSection{Title: "💰 الصافي"}
	money.Checks = append(money.Checks, AuditCheck{Key: "split_sum", Title: "الليادر + الفنيين + الشركة = مجموع الفواتير",
		Why: "إذا لم يتساويا فهناك أموال ضائعة في الحساب.", OK: math.Abs(cp.Leaders+cp.Techs+cp.Company-cp.Total) < 1,
		Value: fmt.Sprintf("%s + %s + %s = %s", iqd(cp.Leaders), iqd(cp.Techs), iqd(cp.Company), iqd(cp.Total))})
	money.Checks = append(money.Checks, AuditCheck{Key: "company_negative", Title: "حصة الشركة ليست بالسالب",
		Why: "إذا نسب الفنيين «لكل فني» والكادر كبير، ممكن حصتهم تعبر الفاتورة.", OK: cp.Company >= 0, Value: iqd(cp.Company)})
	money.Checks = append(money.Checks, AuditCheck{Key: "costs_entered", Title: "الرواتب والمصاريف مدخّلة",
		Why: "بدونها الصافي والأهداف يطلعن غلط.", OK: costPeople > 0 && expenses > 0, Warn: costPeople > 0 && expenses == 0,
		Value: fmt.Sprintf("%d موظف · مصاريف %s", costPeople, iqd(expenses))})
	a.Sections = append(a.Sections, money)

	// ── ٤) التقييم ──
	a.Sections = append(a.Sections, s.scoreChecks())

	for _, sec := range a.Sections {
		for _, c := range sec.Checks {
			if !c.OK {
				a.Problems++
			}
		}
	}
	return a, nil
}

// auditCrew نفس كادر الإحصائيات (workCrewSQL) — مكرر هنا حتى الفحص يقرا نفس الشي.
const auditCrew = `
	crew AS (
		(SELECT DISTINCT ON (ec."leaderInvoiceId", ec."employeeId") ec."leaderInvoiceId" AS inv, ec."employeeId", (ec.role = 'LEADER') AS lead
		FROM "EmployeeCommission" ec WHERE ec."leaderInvoiceId" IN (SELECT id FROM inv)
		ORDER BY ec."leaderInvoiceId", ec."employeeId", (ec.role = 'LEADER') DESC)
		UNION ALL
		SELECT inv.id, a."employeeId", (a."employeeId" = booking_leader_id(inv."bookingId"))
		FROM inv JOIN "BookingAssignment" a ON a."bookingId" = inv."bookingId"
		WHERE NOT EXISTS (SELECT 1 FROM "EmployeeCommission" ec WHERE ec."leaderInvoiceId" = inv.id)
	), crew2 AS (
		SELECT c.* FROM crew c JOIN "Employee" e ON e.id = c."employeeId" WHERE e.role::text <> 'SERVICE_MANAGER'
	), cnt AS (
		SELECT inv, bool_or(lead) AS has_lead, count(*) FILTER (WHERE NOT lead) AS techs FROM crew2 GROUP BY 1
	)`

func (s *MoneyAuditService) scoreChecks() AuditSection {
	sec := AuditSection{Title: "⭐ التقييم"}
	b, err := s.scores.Board("")
	if err != nil {
		sec.Checks = append(sec.Checks, AuditCheck{Key: "board", Title: "لوحة التقييم", Why: "تعذر حسابها: " + err.Error()})
		return sec
	}
	var noScore, noRole, out, noMax, bigDrop []AuditItem
	for _, p := range b.Staff {
		switch {
		case p.Final == nil:
			noScore = append(noScore, AuditItem{Ref: p.Name, Label: p.GroupLabel})
		case *p.Final < 0 || *p.Final > 100:
			out = append(out, AuditItem{Ref: p.Name, Label: fmt.Sprintf("النتيجة %.1f", *p.Final), Amount: *p.Final})
		}
		if p.Max == 0 && p.Final != nil {
			noMax = append(noMax, AuditItem{Ref: p.Name, Label: "لا توجد أي نقطة ماتركس"})
		}
		if !p.RoleWork && p.Final != nil {
			noRole = append(noRole, AuditItem{Ref: p.Name, Label: p.GroupLabel + " — نقاطه كلها دوام وتقارير"})
		}
		if p.Final != nil && p.PrevFinal != nil && *p.PrevFinal-*p.Final >= 25 {
			bigDrop = append(bigDrop, AuditItem{Ref: p.Name, Label: fmt.Sprintf("من %.0f إلى %.0f", *p.PrevFinal, *p.Final), Amount: *p.Final - *p.PrevFinal})
		}
	}
	sec.Checks = append(sec.Checks,
		// (11-29) الفترات توحّدت 11-27: التقييم والفلوس والتصفير كلها من 26 لـ25
		AuditCheck{Key: "score_period", Title: "فترة التقييم", OK: true,
			Why:   "التقييم والفلوس وساعات البيت كلها بنفس فترة الشركة (من 26 لـ25)، والتصفير يوم 25 الساعة 11 بالليل.",
			Value: "فترة " + b.Month},
		check("no_score", "موظفين فعّالين بلا تقييم", "لا توجد بيانات كافية لإخراج رقم له.", noScore),
		check("no_role_work", "تقييمه لا يتضمن عمل دوره", "كل نقاطه من الدوام والتقارير — ماتركس ما يقرا شغل دوره الحقيقي.", noRole),
		check("no_matrix", "لا توجد نقاط ماتركس إطلاقاً", "نتيجته من تقييم البشر فقط.", noMax),
		check("out_of_range", "نتيجة برّا 0–100", "خطأ حسبة أكيد.", out),
		check("big_drop", "نزل 25 نقطة أو أكثر عن الشهر الماضي", "ليس خطأً مؤكداً — لكنه يستحق أن تراجع السبب.", bigDrop),
	)
	for i := range sec.Checks {
		if sec.Checks[i].Key == "big_drop" || sec.Checks[i].Key == "no_role_work" {
			sec.Checks[i].Warn = !sec.Checks[i].OK
			sec.Checks[i].OK = true
		}
	}
	return sec
}

// revenueV2 (المرحلة ٥ من البناء على v2 — 12-10) يقارن الإيراد بتعريف اليوم مع تعريف v2
// (docs/rules/FINANCE.md ٦.١ — معتمد من (ع) 12-03): **المقبوض فعلاً** = مستلم الحجوزات
// التي اعتمدها المحاسب (بالمبلغ الذي كتبه إن وُجد) + دفعات الآجل. المشاريع لا تتغيّر.
// قراءة فقط: لا يبدّل التعريف المستعمل في الشاشات — التبديل قرار المالك بعد مراجعة الفرق.
func (s *MoneyAuditService) revenueV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 الإيراد بتعريف البناء الجديد (مقارنة فقط)"}
	const approved = `EXISTS (SELECT 1 FROM "LeaderInvoice" li WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL AND li.status = 'APPROVED')`
	var today, audited, credit float64
	var errs []error
	get := func(dst *float64, q string, args ...any) { errs = append(errs, s.db.Get(dst, q, args...)) }
	get(&today, `SELECT COALESCE(SUM(`+repository.RevenueAmountSQL("b")+`), 0)::float8 FROM "Booking" b
		WHERE `+repository.RevenueBookingSQL("b")+` AND b."completedAt" >= $1 AND b."completedAt" < $2`, from, to)
	get(&audited, `SELECT COALESCE(SUM(COALESCE((SELECT li."auditedAmount" FROM "LeaderInvoice" li
			WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL AND li.status = 'APPROVED' AND li."auditedAmount" IS NOT NULL
			ORDER BY li."approvedAt" DESC NULLS LAST LIMIT 1), `+repository.RevenueAmountSQL("b")+`)), 0)::float8
		FROM "Booking" b WHERE `+repository.RevenueBookingSQL("b")+` AND b."completedAt" >= $1 AND b."completedAt" < $2 AND `+approved, from, to)
	get(&credit, `SELECT COALESCE(SUM(amount), 0)::float8 FROM "CreditPayment" WHERE "paidAt" >= $1::date AND "paidAt" < $2::date`, from, to)
	v2 := audited + credit
	cmp := AuditCheck{Key: "rev_v2_compare", Title: "الإيراد: التعريف الحالي مقابل تعريف البناء الجديد",
		Why: "التعريف الحالي يحتسب كل حجز منجز. وتعريف البناء الجديد يحتسب المقبوض فعلاً فقط: حجوزات اعتمدها المحاسب (بالمبلغ الذي دوّنه) ودفعات الآجل. لا يتغيّر أي رقم في الشاشات قبل موافقتك.",
		OK:  true, Warn: math.Abs(today-v2) >= 1,
		Value: fmt.Sprintf("الحالي %s · الجديد %s (حجوزات معتمدة %s + دفعات آجل %s) · الفرق %s", iqd(today), iqd(v2), iqd(audited), iqd(credit), iqd(v2-today))}
	for _, err := range errs {
		if err != nil {
			cmp.OK, cmp.Warn, cmp.Count, cmp.Value = false, false, 1, "تعذر الحساب: "+err.Error()
			break
		}
	}
	sec.Checks = append(sec.Checks, cmp)
	c := check("rev_unapproved", "حجوزات محتسبة اليوم ولم يعتمدها المحاسب",
		"هذه تدخل الإيراد الحالي، ولن تدخله بتعريف البناء الجديد حتى يعتمدها المحاسب.",
		s.list(`SELECT b.code AS ref, COALESCE((SELECT CASE li.status WHEN 'DRAFT' THEN 'فاتورة مسودة' ELSE 'بانتظار الاعتماد' END
				FROM "LeaderInvoice" li WHERE li."bookingId" = b.id AND li."revokedAt" IS NULL ORDER BY li."createdAt" DESC LIMIT 1), 'بلا فاتورة') AS label,
				`+repository.RevenueAmountSQL("b")+`::float8 AS amount, to_char(b."completedAt", 'YYYY-MM-DD') AS date
			FROM "Booking" b WHERE `+repository.RevenueBookingSQL("b")+` AND b."completedAt" >= $1 AND b."completedAt" < $2
			  AND `+repository.RevenueAmountSQL("b")+` > 0 AND NOT `+approved+`
			ORDER BY b."completedAt"`, from, to))
	// معلومة للمقارنة، لا خطأ: الحجز المنجز ينتظر دوره عند المحاسب
	c.Warn, c.OK = !c.OK, true
	sec.Checks = append(sec.Checks, c)
	return sec
}
