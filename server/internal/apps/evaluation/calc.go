package evaluation

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/lib/pq"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/finance"
	"alamani/internal/platform/clock"
)

// ═══ المرحلة ب: الحسبة — دالة وحدة (٠.١٣) يقراها الموظف والمدير والمالك ═══

type Group struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Money bool   `json:"money"` // ٤ الفلوس تنعرض (التعديل للي «يدخّل فلوس» بالرواتب بس)
}

// Groups (١) المجموعات — كل مجموعة ترتيبها وحدها.
var Groups = []Group{
	{"tech", "الفني", true}, {"leader", "الليدر", true}, {"decor_tech", "فني الديكور", true}, {"decor_leader", "ليدر الديكور", true},
	{"coordinator", "المنسّق", false}, {"sales", "المبيعات", true}, {"monitor_g", "المراقب", false}, {"accountant", "المحاسب", false},
	{"quality", "الجودة", false}, {"stores", "المخازن", false}, {"technicians", "التقنيين", true}, {"design", "التصميم", false},
	{"projects_g", "إدارة المشاريع", false}, {"support", "الدعم وبقية الأقسام", false}, {"managers", "المدراء ونوابهم", false},
}

// Exempt (قاعدة ثابتة «مدير النظام ما ينقيّم»): المالك يأشّر الحساب من «بنود التقييم» — ما يطلع بالحساب ولا بالاختيار.
// منو مدير النظام قرار المالك (ROLES-PROPOSAL س١) — هنا الأداة بس.
const Exempt = "exempt"

const exemptAr = "ما ينقيّم (مدير النظام)"

// notExempt شرط SQL على حساب col.
func notExempt(col string) string {
	return `NOT EXISTS (SELECT 1 FROM eval_members xm WHERE xm.account_id = ` + col + ` AND xm.group_code = '` + Exempt + `')`
}

func groupOf(code string) (Group, bool) {
	for _, g := range Groups {
		if g.Code == code {
			return g, true
		}
	}
	return Group{}, false
}

// ItemAr أسماء البنود.
var ItemAr = map[string]string{
	"attendance": "الحضور", "tools": "جرد العدّة", "tasks": "المهام الإضافية", "colleagues": "الزملاء",
	"rating_leader": "تقييم الليدر", "rating_boss": "تقييم مسؤوله", "rating_manager": "تقييم المدير", "rating_owner": "تقييم المالك",
	"monitor": "المراقب", "report": "التقرير اليومي ومحتواه", "work_time": "وقت الشغل", "paperwork": "التقارير والورق",
	"rated_crew": "تقييم فنيينه", "confirm_speed": "التواصل والتثبيت", "crew_before": "الكادر قبل الموعد", "postpones": "التأجيلات",
	"registration": "تسجيل الحجوزات", "conversion": "حجوزاته اللي تمّت أو صارت مشروع", "complaints_reg": "تسجيل الشكاوى كاملة",
	"audit_speed": "الاعتماد خلال يوم", "complaint_contact": "الاتصال بصاحب الشكوى", "complaint_resolve": "حل الشكوى",
	"customer_call": "الاتصال بالزبون خلال يوم", "requests": "الرد على الطلبات", "shortages": "حل النواقص", "cars": "السيارات والصيانة",
	"tech_stations": "محطات التقني", "treatment": "المعالجة", "coordination": "التنسيق", "sections": "الأقسام بموعدها",
	"project_moves": "حركة المشروع أسبوعياً", "projects_all": "المشاريع الموجّهة إله", "audit_close": "حسم التدقيق", "coverage": "التغطية",
	"daily_rating": "يقيّم الموظفين يومياً", "approvals_speed": "موافقاتهم وتأكيداتهم بوقتها", "unit_avg": "معدّل تقييم وحدتهم",
}

// techStationsSQL ت٦٠ محطة التقنيين: من الترحيل لأول قرار. المهلة ساعتين بالدوام (8–16 بغداد) — اللي يعبر 4 العصر يكمل باقيه من 8 الصبح —
// وبرّا الدوام 10 الصبح. الملغي وهو عندهم بلا قرار ما ينحسب (مراجعة 12-04).
const techStationsSQL = `WITH t AS (
	SELECT e.booking_id, e.at, (e.at AT TIME ZONE 'Asia/Baghdad') AS l FROM booking_events e
	WHERE e.kind = 'transfer' AND e.data->>'to' = 'technicians' AND e.at >= $1 AND e.at < $2
), dl AS (
	SELECT t.booking_id, t.at, CASE
		WHEN extract(hour FROM t.l) >= 8 AND extract(hour FROM t.l) < 14 THEN t.at + interval '2 hours'
		WHEN extract(hour FROM t.l) >= 8 AND extract(hour FROM t.l) < 16 THEN ((date_trunc('day', t.l) + interval '32 hours') + (t.l + interval '2 hours' - (date_trunc('day', t.l) + interval '16 hours'))) AT TIME ZONE 'Asia/Baghdad'
		WHEN extract(hour FROM t.l) < 8 THEN (date_trunc('day', t.l) + interval '10 hours') AT TIME ZONE 'Asia/Baghdad'
		ELSE (date_trunc('day', t.l) + interval '34 hours') AT TIME ZONE 'Asia/Baghdad' END AS due,
		(SELECT min(d.at) FROM booking_events d WHERE d.booking_id = t.booking_id AND d.at >= t.at
			AND (d.kind IN ('tech_visit','tech_crew') OR (d.kind = 'status' AND d.to_status = 'closed' AND d.data->>'resolution' = 'phone'))) AS decided
	FROM t
)
SELECT count(*) FILTER (WHERE decided <= due), count(*) FROM dl WHERE decided IS NOT NULL OR (due <= $3 AND NOT EXISTS (SELECT 1 FROM bookings b WHERE b.id = dl.booking_id AND b.status = 'cancelled'))`

// ProjectsWeight (١ — دازاي 11-21) بند المشاريع لكل المجموعات، يطلع بس للي عنده مشروع.
const ProjectsWeight = 15

type Item struct {
	Code     string   `json:"code"`
	Label    string   `json:"label"`
	Weight   int      `json:"weight"`
	Score    *float64 `json:"score"` // nil = ماكو بيانات ← الوزن يتوزع (٠.١٠)
	Evidence string   `json:"evidence"`
}

type Note struct {
	Text  string  `json:"text"`
	Minus float64 `json:"minus"`
}

type Money struct {
	Target  *int64  `json:"target"`  // null = مخفي (الهدف من الراتب — للمالك بس)، مو صفر (مراجعة الهجوم L1)
	Brought *int64  `json:"brought"` // نفسه
	Ratio   float64 `json:"ratio"`
	Factor  float64 `json:"factor"` // أقل من الهدف: × (0.5 + 0.5 × النسبة)
	Bonus   float64 `json:"bonus"`  // فوگ الهدف: +1 لكل 10٪ لحد +10
	Grace   bool    `json:"grace"`  // ٤.٣ أول 7 أيام: تنعرض بس
}

type Result struct {
	AccountID  string   `json:"accountId"`
	Name       string   `json:"name"`
	Group      string   `json:"group"`
	GroupAr    string   `json:"groupAr"`
	Suggested  bool     `json:"suggested"` // المجموعة مقترحة من المنصب
	Items      []Item   `json:"items"`
	ItemsScore *float64 `json:"itemsScore"` // 0–100 (80٪)
	Notes      []Note   `json:"notes"`
	NotesScore float64  `json:"notesScore"` // 0–100 (20٪)
	Base       *float64 `json:"base"`
	AttPct     *float64 `json:"attendancePct"`
	AttFactor  float64  `json:"attendanceFactor"`
	Money      *Money   `json:"money"`
	Extra      int      `json:"extra"`
	Final      *float64 `json:"final"` // nil = ماكو بيانات
	Rank       int      `json:"rank"`
	Of         int      `json:"of"`
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }
func pf(v float64) *float64 {
	v = r1(math.Max(0, math.Min(100, v)))
	return &v
}

type calc struct {
	s        *Service
	m        time.Time // أول الشهر (UTC)
	from, to time.Time // حدود بغداد
	upto     time.Time // لحد هسه (أو نهاية الشهر)
	day1     string
	dayEnd   string // آخر يوم (للتواريخ)
	std      map[string]int
	excluded map[string]map[string]bool // ت٢٤ الاعتراض المقبول: البند يطلع من شهر الموظف
}

func (s *Service) newCalc(ctx context.Context, m time.Time) (*calc, error) {
	from := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, clock.Baghdad)
	to := from.AddDate(0, 1, 0)
	upto := to
	if now := s.now(); now.Before(to) {
		upto = now
	}
	c := &calc{s: s, m: m, from: from, to: to, upto: upto, day1: clock.Format(m), dayEnd: clock.Format(m.AddDate(0, 1, -1)), std: map[string]int{}, excluded: map[string]map[string]bool{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT account_id, item FROM eval_objections WHERE month = $1 AND status = 'accepted'`, m)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a, it string
		if err := rows.Scan(&a, &it); err != nil {
			rows.Close()
			return nil, err
		}
		if c.excluded[a] == nil {
			c.excluded[a] = map[string]bool{}
		}
		c.excluded[a][it] = true
	}
	rows.Close()
	st, err := s.StandardTimes(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range st {
		if x.Effective != nil {
			c.std[x.ServiceID] = *x.Effective
		}
	}
	return c, nil
}

// ratio نسبة بسيطة: n من d (nil إذا d صفر).
func ratio(n, d float64) *float64 {
	if d <= 0 {
		return nil
	}
	return pf(n * 100 / d)
}

func (c *calc) one(ctx context.Context, q string, args ...any) (float64, float64, error) {
	var n, d sql.NullFloat64
	err := c.s.DB.QueryRowContext(ctx, q, args...).Scan(&n, &d)
	return n.Float64, d.Float64, err
}

// stars ت١ معدّل النجوم × 20 (المنحسب والمأكد بس).
func (c *calc) stars(ctx context.Context, acc string, sources ...string) (*float64, string, error) {
	var avg sql.NullFloat64
	var n int
	err := c.s.DB.QueryRowContext(ctx, `SELECT avg(stars)::float8, count(*) FROM eval_ratings WHERE subject_id::text = $1 AND source = ANY($2) AND status IN ('counted','confirmed') AND created_at >= $3 AND created_at < $4`,
		acc, pq.Array(sources), c.from, c.to).Scan(&avg, &n)
	if err != nil || n == 0 {
		return nil, "", err
	}
	return pf(avg.Float64 * 20), fmt.Sprintf("%d تقييم بمعدّل %.1f نجمة", n, avg.Float64), nil
}

// item يحسب بند لموظف. nil = ماكو بيانات.
func (c *calc) item(ctx context.Context, code, acc string, att *attendance.MonthView) (*float64, string, error) {
	switch code {
	case "attendance": // ت٢
		if att == nil || att.Summary.Workdays == 0 {
			return nil, "", nil
		}
		late := 0
		for _, d := range att.Days {
			if d.Status != attendance.StLate {
				continue
			}
			var ok bool
			if err := c.s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM eval_late_excuses WHERE account_id::text = $1 AND day = $2 AND status = 'accepted')`, acc, d.Date).Scan(&ok); err != nil {
				return nil, "", err
			}
			if !ok {
				late++
			}
		}
		sm := att.Summary
		return ratio(float64(sm.Present)-0.5*float64(late), float64(sm.Workdays)),
			fmt.Sprintf("حضر %d من %d يوم، تأخير بلا عذر %d", sm.Present, sm.Workdays, late), nil
	case "tools": // ت٣
		var checks, present int
		var complete sql.NullFloat64
		if err := c.s.DB.QueryRowContext(ctx, `SELECT count(DISTINCT k.id), avg(LEAST(1, l.present::float8 / l.expected))
			FROM tool_checks k JOIN tool_check_lines l ON l.check_id = k.id WHERE k.account_id::text = $1 AND k.day BETWEEN $2 AND $3`, acc, c.day1, c.dayEnd).Scan(&checks, &complete); err != nil {
			return nil, "", err
		}
		if att != nil {
			present = att.Summary.Present
		}
		if checks == 0 && present == 0 {
			return nil, "", nil
		}
		reg := 1.0
		if present > 0 {
			reg = math.Min(1, float64(checks)/float64(present))
		}
		return pf(reg * complete.Float64 * 100), fmt.Sprintf("جرد %d يوم من %d حضور، اكتمال العدّة %.0f٪", checks, present, complete.Float64*100), nil
	case "tasks": // ت٤
		rows, err := c.s.DB.QueryContext(ctx, `SELECT due_on, status, claimed_at FROM eval_tasks WHERE assignee_id::text = $1 AND due_on BETWEEN $2 AND $3 AND status <> 'cancelled'`, acc, c.day1, c.dayEnd)
		if err != nil {
			return nil, "", err
		}
		defer rows.Close()
		var sum float64
		var n, done int
		for rows.Next() {
			var due time.Time
			var st string
			var claimed sql.NullTime
			if err := rows.Scan(&due, &st, &claimed); err != nil {
				return nil, "", err
			}
			switch {
			case st == "done":
				sum += TaskScore(due, claimed.Time)
				n++
				done++
			case st == "open" && clock.Day(c.upto).After(due):
				n++ // فات موعدها وبعدها مفتوحة = صفر
			}
		}
		if n == 0 {
			return nil, "", rows.Err()
		}
		return pf(sum * 100 / float64(n)), fmt.Sprintf("%d مهمة (%d انأكدت)", n, done), rows.Err()
	case "colleagues": // ٠.١٢
		var n int
		if err := c.s.DB.QueryRowContext(ctx, `SELECT count(*) FROM eval_problems WHERE at_fault::text = $1 AND decided_at >= $2 AND decided_at < $3`, acc, c.from, c.to).Scan(&n); err != nil {
			return nil, "", err
		}
		// «الزملاء» يتبع الحضور (ت٢٣): «شون أگول ماعنده مشاكل وهو ببيتهم؟»
		if att == nil || att.Summary.Workdays == 0 {
			return nil, "", nil
		}
		if c.excluded[acc]["attendance"] { // مراجعة 12-04 (ثانية): اعتراض الحضور المقبول = «كأنه ماكو بيانات» حضور — ما يضرب الزملاء
			return pf(math.Max(0, 100-25*float64(n))), fmt.Sprintf("%d مشكلة ثبت غلطه بيها (الحضور طلع باعتراض)", n), nil
		}
		pres := float64(att.Summary.Present) / float64(att.Summary.Workdays)
		return pf(math.Max(0, 100-25*float64(n)) * pres), fmt.Sprintf("%d مشكلة ثبت غلطه بيها · × حضوره %.0f٪", n, pres*100), nil
	case "rating_leader":
		return c.stars(ctx, acc, "crew")
	case "rating_boss":
		return c.stars(ctx, acc, "leader", "manager", "owner")
	case "rating_manager":
		return c.stars(ctx, acc, "manager", "owner")
	case "rating_owner":
		return c.stars(ctx, acc, "owner")
	case "monitor":
		return c.stars(ctx, acc, "monitor")
	case "report":
		return c.stars(ctx, acc, "report")
	case "work_time": // ٢ الوقت القياسي
		rows, err := c.s.DB.QueryContext(ctx, `SELECT b.id, (SELECT min(l.service_id::text) FROM booking_lines l WHERE l.booking_id = b.id AND l.removed_at IS NULL),
			(SELECT count(DISTINCT l.service_id) FROM booking_lines l WHERE l.booking_id = b.id AND l.removed_at IS NULL),
			extract(epoch FROM max(s.at) FILTER (WHERE s.stage = 'finished') - min(s.at) FILTER (WHERE s.stage = 'started')) / 60
			FROM bookings b JOIN booking_crew k ON k.booking_id = b.id AND k.removed_at IS NULL AND k.role = 'leader' AND k.account_id::text = $1
			JOIN booking_stages s ON s.booking_id = b.id WHERE b.done_at >= $2 AND b.done_at < $3 GROUP BY b.id`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		defer rows.Close()
		var sum float64
		var n int
		for rows.Next() {
			var id string
			var svc sql.NullString
			var kinds int
			var mins sql.NullFloat64
			if err := rows.Scan(&id, &svc, &kinds, &mins); err != nil {
				return nil, "", err
			}
			std, ok := c.std[svc.String]
			if kinds != 1 || !ok || !mins.Valid || mins.Float64 <= 0 {
				continue // الخدمة بلا وقت قياسي ما تنحسب
			}
			switch over := mins.Float64 - float64(std); {
			case over <= 15:
				sum++
			case over <= 60:
				sum += 0.5
			}
			n++
		}
		if n == 0 {
			return nil, "", rows.Err()
		}
		return pf(sum * 100 / float64(n)), fmt.Sprintf("%d حجز مقابل الوقت القياسي", n), rows.Err()
	case "paperwork": // ت٧
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE (SELECT min(e.at) FROM booking_events e WHERE e.booking_id = b.id AND e.to_status = 'closed') <= b.done_at + interval '48 hours'), count(*)
			FROM bookings b JOIN booking_crew k ON k.booking_id = b.id AND k.removed_at IS NULL AND k.role = 'leader' AND k.account_id::text = $1
			WHERE b.done_at >= $2 AND b.done_at < $3 AND (b.done_at + interval '48 hours' <= $4 OR b.status = 'closed')
			  -- SERVICES ٢.٥: خدمة إلها مسؤول (GPS، داش كام) = الورق عليه، تأخيره ما ينحسب على الليدر
			  AND NOT EXISTS (SELECT 1 FROM booking_lines l JOIN services sv ON sv.id = l.service_id WHERE l.booking_id = b.id AND l.removed_at IS NULL AND sv.owner_position_id IS NOT NULL)`, acc, c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز تسكّر بالورق خلال 48 ساعة", n, d), nil
	case "rated_crew": // ت٨
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE EXISTS (SELECT 1 FROM eval_ratings r WHERE r.booking_id = h.booking_id AND r.subject_id = h.account_id AND r.rater_id::text = $1)), count(*)
			FROM booking_crew h JOIN bookings b ON b.id = h.booking_id
			JOIN booking_crew k ON k.booking_id = b.id AND k.removed_at IS NULL AND k.role = 'leader' AND k.account_id::text = $1
			WHERE h.removed_at IS NULL AND h.role = 'helper' AND b.done_at >= $2 AND b.done_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("قيّم %.0f من %.0f فني", n, d), nil
	case "confirm_speed", "crew_before", "postpones": // ت٥ ت٦
		q := `WITH mine AS (SELECT DISTINCT ON (e.booking_id) e.booking_id, e.by_id, e.at FROM booking_events e WHERE e.to_status = 'confirmed' AND e.data ? 'crew' ORDER BY e.booking_id, e.id DESC)
			SELECT %s, count(*) FROM mine JOIN bookings b ON b.id = mine.booking_id WHERE mine.by_id::text = $1 AND mine.at >= $2 AND mine.at < $3`
		num := map[string]string{
			"confirm_speed": `count(*) FILTER (WHERE mine.at <= b.created_at + interval '24 hours')`,
			"crew_before":   `count(*) FILTER (WHERE (SELECT min(k.assigned_at) FROM booking_crew k WHERE k.booking_id = b.id AND k.role = 'leader') < (b.appointment::timestamp AT TIME ZONE 'Asia/Baghdad'))`,
			"postpones":     `count(*) FILTER (WHERE EXISTS (SELECT 1 FROM booking_requests r WHERE r.booking_id = b.id AND r.kind = 'postpone' AND r.status = 'approved'))`,
		}[code]
		n, d, err := c.one(ctx, fmt.Sprintf(q, num), acc, c.from, c.to)
		if err != nil || d == 0 {
			return nil, "", err
		}
		if code == "postpones" {
			return pf(100 - n*100/d), fmt.Sprintf("%.0f تأجيل من %.0f حجز ثبّته", n, d), nil
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز ثبّته", n, d), nil
	case "registration": // ت٩
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE EXISTS (SELECT 1 FROM booking_events e WHERE e.booking_id = b.id AND e.to_status = 'confirmed' AND e.data ? 'crew')), count(*)
			FROM bookings b WHERE b.created_by::text = $1 AND b.created_at >= $2 AND b.created_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز سجّله وصل «مثبّت»", n, d), nil
	case "conversion": // ت١٠
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE b.status IN ('done','closed') OR EXISTS (SELECT 1 FROM projects p WHERE p.booking_id = b.id)),
			count(*) FILTER (WHERE b.status IN ('done','closed','cancelled') OR EXISTS (SELECT 1 FROM projects p WHERE p.booking_id = b.id))
			FROM bookings b WHERE b.created_by::text = $1 AND b.created_at >= $2 AND b.created_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f تمّت أو صارت مشروع", n, d), nil
	case "complaints_reg": // ت١١
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE booking_ref IS NOT NULL AND array_length(regexp_split_to_array(btrim(description), '\s+'), 1) >= 5), count(*)
			FROM complaints WHERE created_by::text = $1 AND created_at >= $2 AND created_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f شكوى كاملة", n, d), nil
	case "audit_speed": // ت١٢
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE a.audited_at <= b.done_at + interval '24 hours'), count(*)
			FROM booking_audits a JOIN bookings b ON b.id = a.booking_id WHERE a.audited_by::text = $1 AND a.audited_at >= $2 AND a.audited_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f تدقيق خلال يوم", n, d), nil
	case "complaint_contact", "complaint_resolve": // ت١٣ — على الفريق كله
		col, full, half := "first_contact_at", "2 hours", "24 hours"
		if code == "complaint_resolve" {
			col, full, half = "handled_at", "3 days", "7 days"
		}
		n, d, err := c.one(ctx, fmt.Sprintf(`SELECT sum(CASE WHEN %[1]s <= created_at + interval '%[2]s' THEN 1 WHEN %[1]s <= created_at + interval '%[3]s' THEN 0.5 ELSE 0 END), count(*)
			FROM complaints WHERE created_at >= $1 AND created_at < $2 AND (%[1]s IS NOT NULL OR created_at + interval '%[3]s' <= $3)`, col, full, half), c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f شكوى (الفريق كله)", n, d), nil
	case "customer_call": // ت٥١ (EVALUATION ٦٠) — الاتصال بالزبون خلال يوم من الإنجاز، على الفريق كله (مثل الشكاوى ت١٣)
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE first_call_at <= done_at + interval '24 hours'), count(*)
			FROM quality_followups WHERE done_at >= $1 AND done_at < $2 AND (first_call_at IS NOT NULL OR done_at + interval '24 hours' <= $3)`, c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز انتصل بزبونه خلال يوم (الفريق كله)", n, d), nil
	case "sections": // ت٥٩ (DESIGN-WORK ٣): تخصصاته اللي موعدها بالشهر — بموعده = انعتمد (أو بعده بالمراجعة) وآخر إرسال قبل نهاية يوم الموعد.
		// مراجعة 12-04: تأخير المراجع ما ينحسب على المصمم — المرسل بموعده وبعده بالمراجعة = بموعده
		// اللي فات موعده وما انعتمد = متأخر · اللي موعده بعد ما إجه وما انعتمد ما ينحسب
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE status IN ('approved','review') AND submitted_at < ((due_date + 1)::timestamp AT TIME ZONE 'Asia/Baghdad')), count(*)
			FROM design_sections c JOIN design_sets t ON t.id = c.set_id WHERE c.assignee_id::text = $1 AND t.archived_at IS NULL
			AND c.due_date BETWEEN $2 AND $3 AND (c.status IN ('approved','review') OR ((c.due_date + 1)::timestamp AT TIME ZONE 'Asia/Baghdad') <= $4)`, acc, c.day1, c.dayEnd, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f تخصص انعتمد بموعده", n, d), nil
	case "tech_stations": // ت٦٠ — المرحّل للتقنيين بالشهر: قرارهم (بالتلفون/زيارة/طاقم) خلال ساعتين، على الفريق كله (التقنيين مجموعة مشتركة)
		// اللي انرحّل برا الدوام (قبل 8 الصبح أو بعد 4 العصر) مهلته 10 الصبح (يوم العمل اللي بعده)
		n, d, err := c.one(ctx, techStationsSQL, c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز مرحّل انقرر بوقته (الفريق كله)", n, d), nil
	case "treatment": // ت٦٠ — اللي سكّره بالتلفون وما رجع الزبون عليه برجعة خلال 30 يوم.
		// مراجعة 12-04: النافذة = الحجوزات اللي تسكّرت قبل شهر (من -30 يوم لـ-30 يوم) حتى كل وحدة تاخذ 30 يوم كاملة قبل ما الشهر يتقفل
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM bookings r WHERE r.return_of = b.id AND r.created_at <= b.done_at + interval '30 days')), count(*)
			FROM bookings b WHERE b.resolution = 'phone' AND b.closed_by::text = $1 AND b.done_at >= $2::timestamptz - interval '30 days' AND b.done_at < $3::timestamptz - interval '30 days'`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f حجز سكّره بالتلفون (قبل شهر) وما رجع الزبون خلال 30 يوم", n, d), nil
	case "coordination": // ت٦٠ — الحجوزات اللي ثبّتها: التثبيت خلال يوم + الليدر قبل الموعد (نص ونص).
		// مراجعة 12-04: موعد بعده ما إجه وبلا ليدر ما ينحسب بشق الليدر لحد ما يجي
		var n1, n2, d, d2 float64
		err := c.s.DB.QueryRowContext(ctx, `WITH mine AS (SELECT DISTINCT ON (e.booking_id) e.booking_id, e.by_id, e.at FROM booking_events e WHERE e.to_status = 'confirmed' AND e.data ? 'crew' ORDER BY e.booking_id, e.id DESC)
			SELECT count(*) FILTER (WHERE mine.at <= b.created_at + interval '24 hours'),
				count(*) FILTER (WHERE (SELECT min(k.assigned_at) FROM booking_crew k WHERE k.booking_id = b.id AND k.role = 'leader') < (b.appointment::timestamp AT TIME ZONE 'Asia/Baghdad')), count(*),
				count(*) FILTER (WHERE EXISTS (SELECT 1 FROM booking_crew k WHERE k.booking_id = b.id AND k.role = 'leader') OR (b.appointment::timestamp AT TIME ZONE 'Asia/Baghdad') <= $4)
			FROM mine JOIN bookings b ON b.id = mine.booking_id WHERE mine.by_id::text = $1 AND mine.at >= $2 AND mine.at < $3`, acc, c.from, c.to, c.upto).Scan(&n1, &n2, &d, &d2)
		if err != nil {
			return nil, "", err
		}
		return ratio(n1+n2, d+d2), fmt.Sprintf("ثبّت %.0f حجز: %.0f خلال يوم، و%.0f الليدر قبل الموعد", d, n1, n2), nil
	case "requests": // ت١٤
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE priced_at <= created_at + interval '24 hours'), count(*) FROM material_requests
			WHERE created_at >= $1 AND created_at < $2 AND (priced_at IS NOT NULL OR (created_at + interval '24 hours' <= $3 AND status NOT IN ('withdrawn','rejected')))`, c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f طلب تسعّر خلال 24 ساعة", n, d), nil
	case "shortages": // ت١٤
		n, d, err := c.one(ctx, `SELECT count(*) FILTER (WHERE resolved_at <= created_at + interval '3 days'), count(*) FROM tool_shortages
			WHERE created_at >= $1 AND created_at < $2 AND (resolved_at IS NOT NULL OR created_at + interval '3 days' <= $3)`, c.from, c.to, c.upto)
		if err != nil {
			return nil, "", err
		}
		return ratio(n, d), fmt.Sprintf("%.0f من %.0f نقص انحل خلال 3 أيام", n, d), nil
	case "cars": // ت٣٥ (FLEET.md ٦): أيام حضوره اللي انقيّمت بيها كل السيارات الفعّالة **ذاك اليوم** ÷ أيام دوامه. ماكو سيارات = ماكو بيانات
		// مراجعة 12-04 (ثانية): يوم ما داوم بيه ما ينحسب له، والسيارة تنحسب من يوم إضافتها لحد إيقافها (مو «فعّالة هسه»)
		if att == nil || att.Summary.Workdays == 0 {
			return nil, "", nil
		}
		rows, err := c.s.DB.QueryContext(ctx, `SELECT d::date, (SELECT count(*) FROM fleet_vehicles v
				WHERE (v.created_at AT TIME ZONE 'Asia/Baghdad')::date <= d AND (v.deactivated_at IS NULL OR (v.deactivated_at AT TIME ZONE 'Asia/Baghdad')::date > d)),
			(SELECT count(DISTINCT r.vehicle_id) FROM fleet_ratings r JOIN fleet_vehicles v ON v.id = r.vehicle_id WHERE r.day = d
				AND (v.created_at AT TIME ZONE 'Asia/Baghdad')::date <= d AND (v.deactivated_at IS NULL OR (v.deactivated_at AT TIME ZONE 'Asia/Baghdad')::date > d))
			FROM generate_series($1::date, LEAST($2::date - 1, $3::date), interval '1 day') d`,
			c.from.Format("2006-01-02"), c.to.Format("2006-01-02"), clock.Day(c.upto).Format("2006-01-02"))
		if err != nil {
			return nil, "", err
		}
		full, anyCars := map[string]bool{}, false // full موجود = بذاك اليوم چانت سيارات
		for rows.Next() {
			var d time.Time
			var cars, rated int
			if err := rows.Scan(&d, &cars, &rated); err != nil {
				rows.Close()
				return nil, "", err
			}
			if cars > 0 {
				anyCars = true
				full[clock.Format(d)] = rated >= cars
			}
		}
		rows.Close()
		if !anyCars {
			return nil, "", nil
		}
		// مراجعة 12-04 (ثانية ب): المقام أيام دوامه (حاضر/متأخر/غايب) اللي چانت بيها سيارات — قبل أول سيارة = ماكو بيانات، مو صفر
		days, work := 0, 0
		for _, d := range att.Days {
			all, had := full[d.Date]
			if !had {
				continue
			}
			switch d.Status {
			case attendance.StPresent, attendance.StLate:
				work++
				if all {
					days++
				}
			case attendance.StAbsent:
				work++
			}
		}
		if work == 0 {
			return nil, "", nil
		}
		return ratio(float64(days), float64(work)), fmt.Sprintf("كل السيارات انقيّمت بـ%d يوم من أيام دوامه (%d)", days, work), nil
	case "daily_rating": // ت١٥ — بأيام حضوره بس (مراجعة 12-04 ثانية)
		if att == nil || att.Summary.Workdays == 0 {
			return nil, "", nil
		}
		rows, err := c.s.DB.QueryContext(ctx, `SELECT DISTINCT to_char((created_at AT TIME ZONE 'Asia/Baghdad')::date, 'YYYY-MM-DD') FROM eval_ratings WHERE rater_id::text = $1 AND created_at >= $2 AND created_at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		rated := map[string]bool{}
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				rows.Close()
				return nil, "", err
			}
			rated[d] = true
		}
		rows.Close()
		days := 0
		for _, d := range att.Days {
			if (d.Status == attendance.StPresent || d.Status == attendance.StLate) && rated[d.Date] {
				days++
			}
		}
		return ratio(float64(days), float64(att.Summary.Workdays)), fmt.Sprintf("قيّم بـ%d يوم من %d", days, att.Summary.Workdays), nil
	case "approvals_speed": // ت١٦
		n, d, err := c.one(ctx, `WITH s AS (SELECT actor_id, event, at, lag(at) OVER (PARTITION BY request_id ORDER BY id) AS prev FROM workflow_steps)
			SELECT count(*) FILTER (WHERE at <= prev + interval '48 hours'), count(*) FROM s
			WHERE actor_id::text = $1 AND event IN ('approved','rejected','raised') AND at >= $2 AND at < $3`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		n2, d2, err := c.one(ctx, `SELECT count(*) FILTER (WHERE decided_at <= created_at + interval '48 hours'), count(*) FROM (
			SELECT decided_at, created_at FROM eval_ratings WHERE decided_by::text = $1 AND decided_at >= $2 AND decided_at < $3
			UNION ALL SELECT decided_at, created_at FROM eval_problems WHERE decided_by::text = $1 AND decided_at >= $2 AND decided_at < $3
			UNION ALL SELECT decided_at, created_at FROM eval_objections WHERE decided_by::text = $1 AND decided_at >= $2 AND decided_at < $3
			UNION ALL SELECT decided_at, created_at FROM eval_late_excuses WHERE decided_by::text = $1 AND decided_at >= $2 AND decided_at < $3) x`, acc, c.from, c.to)
		if err != nil {
			return nil, "", err
		}
		return ratio(n+n2, d+d2), fmt.Sprintf("%.0f من %.0f قرار خلال 48 ساعة", n+n2, d+d2), nil
	case "project_moves", "projects_all": // ت١٨
		return c.projectMoves(ctx, acc)
	}
	return nil, "", nil // ⏸️ ماكو مصدر بعد (ت١٣ ت١٤ ت١٥ ت٢٢) — الوزن يتوزع
}

// projectMoves (ت١٨، EVALUATION «المشاريع لكل المجموعات») لكل مشروع فعّال إله: الأسابيع اللي تحرّك بيها ÷ (المتحرّكة + الوقفات)،
// والوقفة (أسابيع متتالية بلا حركة) = صفر **مرة وحدة**، وأسابيع «⏸️ بانتظار الزبون» ما تنحسب (PROJECTS ١.٢، ٦.١). nil = ماكو شي ينحسب.
func (c *calc) projectMoves(ctx context.Context, acc string) (*float64, string, error) {
	weeks := int(math.Ceil(c.upto.Sub(c.from).Hours() / (24 * 7)))
	if weeks < 1 {
		return nil, "", nil
	}
	rows, err := c.s.DB.QueryContext(ctx, `SELECT p.id, p.created_at FROM projects p WHERE p.owner_id::text = $1 AND p.created_at < $2
		AND (p.status IN ('active','hold') OR EXISTS (SELECT 1 FROM project_events e WHERE e.project_id = p.id AND e.kind = 'status' AND e.to_v IN ('done','rejected') AND e.at >= $3))`, acc, c.upto, c.from)
	if err != nil {
		return nil, "", err
	}
	type proj struct {
		id      string
		created time.Time
	}
	var ps []proj
	for rows.Next() {
		var p proj
		if err := rows.Scan(&p.id, &p.created); err != nil {
			rows.Close()
			return nil, "", err
		}
		ps = append(ps, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ps) == 0 {
		return nil, "", err
	}
	moved, stalls := 0, 0
	for _, p := range ps {
		er, err := c.s.DB.QueryContext(ctx, `SELECT kind, COALESCE(to_v, ''), at FROM project_events WHERE project_id = $1 AND at < $2 ORDER BY at, id`, p.id, c.upto)
		if err != nil {
			return nil, "", err
		}
		var evs []projEvent
		for er.Next() {
			var e projEvent
			if err := er.Scan(&e.Kind, &e.To, &e.At); err != nil {
				er.Close()
				return nil, "", err
			}
			evs = append(evs, e)
		}
		er.Close()
		if err := er.Err(); err != nil {
			return nil, "", err
		}
		m, st := projectWeeks(p.created, evs, c.from, weeks)
		moved, stalls = moved+m, stalls+st
	}
	if moved+stalls == 0 {
		return nil, "", nil // كله «بانتظار الزبون» بهالشهر
	}
	return ratio(float64(moved), float64(moved+stalls)), fmt.Sprintf("%d مشروع — تحرّك %d أسبوع، ووقف %d مرة (الوقفة صفر مرة وحدة؛ «بانتظار الزبون» ما ينحسب)", len(ps), moved, stalls), nil
}

// notMove سجلات المتابعة (مهلة، فات موعدها، تصعيد) مو حركة — PROJECTS ٦.١ الحركة = مرحلة، صورة، تقرير، دفعة، زيارة (مراجعة 12-05).
var notMove = map[string]bool{"deadline": true, "deadline_set": true, "escalation": true}

type projEvent struct {
	Kind, To string
	At       time.Time
}

// projectWeeks لمشروع واحد: الأسابيع المطلوبة (فعّال بأي وقت بيها، مو «بانتظار الزبون» ولا محسوم) — المتحرّكة، وعدد الوقفات.
// أسبوع «بانتظار» بين أسبوعين واكفين ما يقطع الوقفة (نفس الوقفة).
func projectWeeks(created time.Time, evs []projEvent, from time.Time, weeks int) (moved, stalls int) {
	stateAt := func(t time.Time) string { // الحالة بلحظة t
		st := "active"
		for _, e := range evs {
			if e.At.After(t) {
				break
			}
			if e.Kind == "status" && e.To != "" {
				st = e.To
			}
		}
		return st
	}
	inRun := false
	for w := 0; w < weeks; w++ {
		a := from.AddDate(0, 0, 7*w)
		b := a.AddDate(0, 0, 7)
		if !created.Before(b) {
			continue
		}
		begin := a
		if created.After(a) {
			begin = created
		}
		due := stateAt(begin) == "active"
		move := false
		for _, e := range evs {
			if !e.At.Before(begin) && e.At.Before(b) && !notMove[e.Kind] {
				move = true
				if e.Kind == "status" && e.To == "active" {
					due = true
				}
			}
		}
		if !due {
			continue
		}
		if move {
			moved++
			inRun = false
		} else if !inRun {
			stalls++
			inRun = true
		}
	}
	return moved, stalls
}

// notes (٣) ملاحظات التحسين — قواعد ثابتة.
func notes(group string, items []Item) (float64, []Note) {
	sc := map[string]*float64{}
	weight := map[string]int{}
	for _, it := range items {
		sc[it.Code], weight[it.Code] = it.Score, it.Weight
	}
	var out []Note
	minus := 0.0
	under := func(code string, limit, cut float64, text string) {
		if v := sc[code]; v != nil && *v < limit {
			out = append(out, Note{Text: text, Minus: cut})
			minus += cut
		}
	}
	switch group {
	case "tech", "decor_tech":
		under("rating_leader", 70, 30, "يحتاج تدريب (تقييم الليدر تحت 70٪)")
		under("attendance", 90, 30, "يحتاج يجي بوقته (الحضور تحت 90٪)")
		under("tasks", 80, 20, "يحتاج يكمّل مهامه أسرع (تحت 80٪)")
		under("tools", 90, 20, "يحتاج ينتبه لعدّته (تحت 90٪)")
	case "leader", "decor_leader":
		under("work_time", 70, 30, "يحتاج يلتزم بالوقت القياسي (تحت 70٪)")
		under("paperwork", 80, 25, "يحتاج يسلّم الورق بوقته (تحت 80٪)")
		under("rating_boss", 70, 25, "يحتاج تدريب (تقييم مسؤوله تحت 70٪)")
		under("rated_crew", 100, 10, "ما يقيّم كل فنيينه")
		under("attendance", 90, 10, "يحتاج يجي بوقته (تحت 90٪)")
	case "coordinator":
		under("confirm_speed", 70, 30, "التثبيت بطيء (تحت 70٪)")
		under("crew_before", 70, 25, "الكادر يتعيّن متأخر (تحت 70٪)")
		under("postpones", 70, 20, "التأجيلات كثيرة")
		under("attendance", 90, 10, "يحتاج يجي بوقته (تحت 90٪)")
	default:
		for _, it := range items {
			limit := 70.0
			if it.Code == "attendance" {
				limit = 90
			}
			under(it.Code, limit, float64(it.Weight), "يحتاج يحسّن: "+it.Label)
		}
	}
	return math.Max(0, 100-minus), out
}

// members الموظفين اللي ينقيّمون ويا مجموعتهم (المحددة، وإلا المقترحة من المنصب — ت١٩).
func (s *Service) members(ctx context.Context) ([]Result, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name, m.group_code,
		(SELECT CASE
			WHEN bool_or(op.kind_code = 'team_leader') THEN 'leader'
			WHEN bool_or(k.is_leadership) THEN 'managers'
			WHEN bool_or(op.kind_code = 'technician') THEN 'tech'
			WHEN bool_or(op.kind_code = 'coordinator') THEN 'coordinator'
			WHEN bool_or(op.kind_code = 'accountant') THEN 'accountant'
			ELSE 'support' END
		 FROM org_effective_assignments($1) x JOIN org_positions op ON op.id = x.position_id JOIN org_position_kinds k ON k.code = op.kind_code WHERE x.account_id = a.id)
		FROM accounts a LEFT JOIN eval_members m ON m.account_id = a.id
		WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner ORDER BY a.display_name, a.id`, s.today())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Result
	for rows.Next() {
		var r Result
		var set, sug sql.NullString
		if err := rows.Scan(&r.AccountID, &r.Name, &set, &sug); err != nil {
			return nil, err
		}
		r.Group = set.String
		if !set.Valid {
			r.Group, r.Suggested = sug.String, true
			if r.Group == "" {
				r.Group = "support"
			}
		}
		g, _ := groupOf(r.Group)
		r.GroupAr = g.Name
		if r.Group == Exempt {
			r.GroupAr = exemptAr
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// weights الأوزان السارية لكل مجموعة بشهر m.
func (s *Service) weights(ctx context.Context, m time.Time) (map[string][]Item, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT w.group_code, w.item, w.weight FROM eval_weights w
		WHERE w.valid_from = (SELECT max(valid_from) FROM eval_weights x WHERE x.group_code = w.group_code AND x.valid_from <= $1) AND w.weight > 0
		ORDER BY w.group_code, w.weight DESC, w.item`, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Item{}
	for rows.Next() {
		var g string
		var it Item
		if err := rows.Scan(&g, &it.Code, &it.Weight); err != nil {
			return nil, err
		}
		it.Label = ItemAr[it.Code]
		out[g] = append(out[g], it)
	}
	return out, rows.Err()
}

// Compute (٠.١٣) تقييم كل الموظفين لشهر m — الحسبة الوحيدة. الشهر المقفول يرجع من المخزون (ما ينحسب من جديد).
func (s *Service) Compute(ctx context.Context, m time.Time) ([]Result, error) {
	if rs, ok, err := s.snapshot(ctx, m); err != nil || ok {
		return rs, err
	}
	return s.compute(ctx, m)
}

func (s *Service) compute(ctx context.Context, m time.Time) ([]Result, error) {
	c, err := s.newCalc(ctx, m)
	if err != nil {
		return nil, err
	}
	ws, err := s.weights(ctx, m)
	if err != nil {
		return nil, err
	}
	all, err := s.members(ctx)
	if err != nil {
		return nil, err
	}
	people := all[:0:0]
	for _, p := range all {
		if p.Group != Exempt {
			people = append(people, p)
		}
	}
	var targets map[string][2]int64
	if s.Pay != nil {
		targets = map[string][2]int64{}
		ts, err := s.Pay.Targets(ctx, fmtMonth(m))
		if err != nil {
			return nil, err
		}
		for _, t := range ts.Earners {
			targets[t.AccountID] = [2]int64{t.Target, t.Brought}
		}
		// ٤.١ البيّاع: اللي دخّله = المستلم من الحجوزات اللي سجّلها (مو حصة كادر)
		for _, p := range people {
			t, ok := targets[p.AccountID]
			if !ok || p.Group != "sales" {
				continue
			}
			var b int64
			if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT sum(a.received) FROM booking_audits a JOIN bookings k ON k.id = a.booking_id
				WHERE k.created_by::text = $1 AND `+finance.ApprovedNow("a")+` AND a.approved_at >= $2 AND a.approved_at < $3), 0)
				+ COALESCE((SELECT sum(p.amount) FROM credit_payments p JOIN credits c ON c.id = p.credit_id JOIN bookings k ON k.id = c.booking_id
				WHERE k.created_by::text = $1 AND p.status = 'active' AND p.paid_on >= $4::date AND p.paid_on < $5::date), 0)`,
				p.AccountID, c.from, c.to, c.from.Format("2006-01-02"), c.to.Format("2006-01-02")).Scan(&b); err != nil {
				return nil, err
			}
			targets[p.AccountID] = [2]int64{t[0], b}
		}
	}
	for i := range people {
		if err := c.score(ctx, &people[i], ws[people[i].Group], targets); err != nil {
			return nil, err
		}
	}
	// المدراء: معدّل وحداتهم بعد ما ينحسب الكل (ت١٧)
	byID := map[string]*Result{}
	for i := range people {
		byID[people[i].AccountID] = &people[i]
	}
	for i := range people {
		r := &people[i]
		for j, it := range r.Items {
			if it.Code != "unit_avg" {
				continue
			}
			ids, err := s.unitMembers(ctx, r.AccountID)
			if err != nil {
				return nil, err
			}
			var sum float64
			n := 0
			for _, id := range ids {
				if o := byID[id]; o != nil && o.Final != nil && o.Group != "managers" {
					sum += math.Min(100, *o.Final)
					n++
				}
			}
			if n > 0 && !c.excluded[r.AccountID]["unit_avg"] {
				r.Items[j].Score, r.Items[j].Evidence = pf(sum/float64(n)), fmt.Sprintf("معدّل %d موظف بوحداته", n)
				if err := c.finish(ctx, r, targets); err != nil {
					return nil, err
				}
			}
		}
	}
	rank(people)
	if people == nil {
		people = []Result{}
	}
	return people, nil
}

func (s *Service) unitMembers(ctx context.Context, acc string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT y.account_id FROM org_effective_assignments($1) x
		JOIN org_positions op ON op.id = x.position_id JOIN org_position_kinds k ON k.code = op.kind_code AND k.is_leadership
		JOIN org_effective_assignments($1) y ON y.unit_id = x.unit_id WHERE x.account_id::text = $2 AND y.account_id::text <> $2`, s.today(), acc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (c *calc) score(ctx context.Context, r *Result, ws []Item, targets map[string][2]int64) error {
	var att *attendance.MonthView
	if c.s.Att != nil {
		v, err := c.s.Att.Month(ctx, r.AccountID, fmtMonth(c.m))
		if err != nil {
			return err
		}
		att = &v
	}
	r.Items = []Item{}
	hasProjects := false
	for _, w := range ws {
		it := w
		if it.Code == "project_moves" {
			hasProjects = true
		}
		var err error
		if it.Score, it.Evidence, err = c.item(ctx, it.Code, r.AccountID, att); err != nil {
			return fmt.Errorf("%s/%s: %w", r.Name, it.Code, err)
		}
		if c.excluded[r.AccountID][it.Code] {
			it.Score, it.Evidence = nil, "اعتراض مقبول — البند طلع من هالشهر"
		}
		r.Items = append(r.Items, it)
	}
	if !hasProjects { // ١ المشاريع لكل المجموعات — بس للي عنده مشروع
		if v, ev, err := c.projectMoves(ctx, r.AccountID); err != nil {
			return err
		} else if v != nil && !c.excluded[r.AccountID]["projects_all"] {
			r.Items = append(r.Items, Item{Code: "projects_all", Label: ItemAr["projects_all"], Weight: ProjectsWeight, Score: v, Evidence: ev})
		}
	}
	if att != nil && att.Summary.Workdays > 0 {
		r.AttPct = pf(float64(att.Summary.Present) * 100 / float64(att.Summary.Workdays))
	}
	var extra sql.NullInt64
	if err := c.s.DB.QueryRowContext(ctx, `SELECT sum(points) FROM eval_extra_work WHERE account_id::text = $1 AND month = $2`, r.AccountID, c.m).Scan(&extra); err != nil {
		return err
	}
	r.Extra = int(min(5, extra.Int64)) // ٠.١١ لحد +5 حتى لو طلبين سوة عبروه
	return c.finish(ctx, r, targets)
}

// finish الترتيب: البنود (80) + الملاحظات (20) ← × عامل الدوام (٠.٧) ← الفلوس (٤) ← + الشغل الإضافي (٠.١١).
func (c *calc) finish(_ context.Context, r *Result, targets map[string][2]int64) error {
	var sum, w float64
	for _, it := range r.Items {
		if it.Score != nil {
			sum += *it.Score * float64(it.Weight)
			w += float64(it.Weight)
		}
	}
	r.ItemsScore, r.Base, r.Final, r.Money = nil, nil, nil, nil
	r.NotesScore, r.Notes = notes(r.Group, r.Items)
	if r.Notes == nil {
		r.Notes = []Note{}
	}
	r.AttFactor = 1
	if w == 0 {
		return nil // ماكو بيانات
	}
	r.ItemsScore = pf(sum / w)
	base := *r.ItemsScore*0.8 + r.NotesScore*0.2
	r.Base = pf(base)
	final := base
	// مراجعة 12-04 (ثانية): اعتراض مقبول على «الحضور» يطلّعه من الشهر — فعامل الدوام ما ينطبق هم (چان البند يطلع والعامل يبقى يكسر النتيجة)
	if r.AttPct != nil && *r.AttPct < 80 && !c.excluded[r.AccountID]["attendance"] { // ٠.٧
		r.AttFactor = *r.AttPct / 80
		final *= r.AttFactor
	}
	if t, ok := targets[r.AccountID]; ok && t[0] > 0 { // ٤
		mo := &Money{Target: &t[0], Brought: &t[1], Ratio: r1(float64(t[1]) * 100 / float64(t[0])), Factor: 1}
		mo.Grace = c.upto.Before(c.from.AddDate(0, 0, 7)) // ٤.٣ أول 7 أيام
		mo.Factor, mo.Bonus = MoneyEffect(t[0], t[1])
		if !mo.Grace {
			final = final*mo.Factor + mo.Bonus
		}
		r.Money = mo
	}
	final += float64(r.Extra)
	v := r1(math.Max(0, math.Min(110, final)))
	r.Final = &v
	return nil
}

// MoneyEffect (٤.٢) أقل من الهدف: × (0.5 + 0.5 × اللي دخّله ÷ الهدف) · فوگه: +1 لكل 10٪ لحد +10.
func MoneyEffect(target, brought int64) (factor, bonus float64) {
	x := float64(brought) / float64(target)
	if x < 1 {
		return 0.5 + 0.5*x, 0
	}
	return 1, math.Min(10, math.Floor((x-1)*10+1e-9))
}

// rank كل مجموعة ترتيبها وحدها (٠.٣).
func rank(rs []Result) {
	by := map[string][]*Result{}
	for i := range rs {
		if rs[i].Final != nil {
			by[rs[i].Group] = append(by[rs[i].Group], &rs[i])
		}
	}
	for _, list := range by {
		sort.SliceStable(list, func(i, j int) bool { return *list[i].Final > *list[j].Final })
		for i, r := range list {
			r.Rank, r.Of = i+1, len(list)
		}
	}
}

func fmtMonth(t time.Time) string { return t.Format("2006-01") }

func parseMonth(m string) (time.Time, error) {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return t, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return t, nil
}
