package service

// ═══ 🗓️ مركز القيادة ← التقرير الأسبوعي للزبون (الموجة الثانية، الوحدة ٣٧) ═══
// الأسبوع يبدي السبت. المسودة تنحسب من بيانات المشروع: نسبة الإنجاز الفعلية والمخططة، وتقدم كل
// مرحلة من آخر تقرير صادر، والمراحل اللي خلصت، ويومية الموقع (ساعات العمل وأعلى عدد والتوقفات)،
// وأيام الفرق، والقياسات، والسلامة، وبنود الموقع، والمواد، ومراحل الأسبوع الجاي. الإصدار (WR-NNN)
// يحفظ صورة كاملة من المسودة ويا كلمة مدير المشروع، فالتقرير يبقى نفسه لو تغيّرت البيانات بعدين.
// بلا كلفة ولا ربح (للزبون). تقرير واحد فعّال لكل أسبوع. ماكو حذف: إلغاء بسبب.

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

type PmWeeklyTask struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	PlannedStart string  `json:"plannedStart"`
	PlannedEnd   string  `json:"plannedEnd"`
	Progress     int     `json:"progress"`
	PrevProgress *int    `json:"prevProgress"` // من آخر تقرير صادر
	ActualEnd    *string `json:"actualEnd"`
}

type PmWeeklyData struct {
	Project struct {
		Code   string  `json:"code"`
		Name   string  `json:"name"`
		Kind   string  `json:"kind"`
		Client string  `json:"client"`
		Site   *string `json:"site"`
		End    *string `json:"endDate"`
	} `json:"project"`
	WeekStart  string         `json:"weekStart"`
	WeekEnd    string         `json:"weekEnd"`
	ActualPct  float64        `json:"actualPct"` // ٠..١٠٠
	PlannedPct float64        `json:"plannedPct"`
	PrevPct    *float64       `json:"prevPct"`  // نسبة آخر تقرير صادر
	PrevCode   *string        `json:"prevCode"` // رقمه
	Tasks      []PmWeeklyTask `json:"tasks"`
	Done       []PmWeeklyTask `json:"done"` // خلصت خلال الأسبوع
	Next       []PmWeeklyTask `json:"next"` // شغّالة أو تبدي الأسبوع الجاي
	Daily      struct {
		LogDays   int          `json:"logDays"`
		ManHours  float64      `json:"manHours"`
		PeakCrew  int          `json:"peakCrew"`
		StopHours float64      `json:"stopHours"`
		Stoppages []PmDailyAgg `json:"stoppages"`
	} `json:"daily"`
	CrewDays int `db:"crewDays" json:"crewDays"` // مجموع الحاضرين المخطط بتوزيع الفرق
	Tests    struct {
		Count  int `db:"count" json:"count"`
		Failed int `db:"failed" json:"failed"`
	} `json:"tests"`
	Safety struct {
		Events       int  `db:"events" json:"events"`
		Injuries     int  `db:"injuries" json:"injuries"`
		Talks        int  `db:"talks" json:"talks"`
		Attendance   int  `db:"attendance" json:"attendance"`
		DaysSinceLTI *int `db:"daysSinceLti" json:"daysSinceLti"`
	} `json:"safety"`
	Site struct {
		Opened int `db:"opened" json:"opened"`
		Closed int `db:"closed" json:"closed"`
		Open   int `db:"open" json:"open"`
	} `json:"site"`
	MaterialIssues int    `json:"materialIssues"` // دفعات مواد انصرفت للموقع
	Generated      string `json:"generated"`
}

type PmWeeklyReport struct {
	ID         string        `db:"id" json:"id"`
	Code       string        `db:"code" json:"code"`
	WeekStart  string        `db:"weekStart" json:"weekStart"`
	ActualPct  float64       `db:"actualPct" json:"actualPct"`
	PlannedPct float64       `db:"plannedPct" json:"plannedPct"`
	Summary    string        `db:"summary" json:"summary"`
	Issues     *string       `db:"issues" json:"issues"`
	NextWeek   *string       `db:"nextWeek" json:"nextWeek"`
	SentTo     *string       `db:"sentTo" json:"sentTo"`
	IssuedOn   string        `db:"issuedOn" json:"issuedOn"`
	CreatedBy  string        `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time    `db:"voidedAt" json:"voidedAt"`
	VoidReason *string       `db:"voidReason" json:"voidReason"`
	RawData    []byte        `db:"snapshot" json:"-"`
	Data       *PmWeeklyData `db:"-" json:"data,omitempty"`
}

type PmWeekly struct {
	Draft   *PmWeeklyData    `json:"draft"`  // فارغ إذا الأسبوع بيه تقرير صادر
	Report  *PmWeeklyReport  `json:"report"` // التقرير الصادر لهذا الأسبوع
	Reports []PmWeeklyReport `json:"reports"`
	Today   string           `json:"today"`
	// CanIssue الإصدار للأسبوع الحالي أو الماضي بس: نسب الإنجاز تنحسب لحد اليوم، فأسبوع أقدم يطلع بأرقام مو أرقامه.
	CanIssue bool `json:"canIssue"`
}

// weekOf السبت اللي يبدي بيه أسبوع التاريخ.
func weekOf(d time.Time) time.Time {
	back := (int(d.Weekday()) - int(time.Saturday) + 7) % 7
	return d.AddDate(0, 0, -back)
}

const pmWeeklyCols = `SELECT w.id, 'WR-' || lpad(w.seq::text, 3, '0') AS code, to_char(w."weekStart",'YYYY-MM-DD') AS "weekStart",
	w."actualPct"::float8 AS "actualPct", w."plannedPct"::float8 AS "plannedPct", w.summary, w.issues, w."nextWeek", w."sentTo",
	to_char(w."issuedOn",'YYYY-MM-DD') AS "issuedOn", e.name AS "createdByName", w."voidedAt", w."voidReason", w.snapshot
	FROM "PmWeeklyReport" w JOIN "Employee" e ON e.id=w."createdById" `

func (s *PmService) weekStart(week string) (time.Time, error) {
	today := s.Today()
	d := today
	if strings.TrimSpace(week) != "" {
		p, err := pdate(&week, "الأسبوع")
		if err != nil {
			return d, err
		}
		d = *p
	}
	start := weekOf(d)
	if start.After(today) {
		return start, PmUserErr("الأسبوع ما بدا بعد")
	}
	return start, nil
}

func (s *PmService) issuable(start time.Time) bool {
	return !start.Before(weekOf(s.Today()).AddDate(0, 0, -7))
}

// Weekly التقرير الأسبوعي: الصادر إذا موجود، وإلا المسودة من البيانات الحالية، ويا قائمة كل التقارير.
func (s *PmService) Weekly(projectID, week string) (*PmWeekly, error) {
	start, err := s.weekStart(week)
	if err != nil {
		return nil, err
	}
	out := &PmWeekly{Reports: []PmWeeklyReport{}, Today: s.Today().Format("2006-01-02")}
	if err := s.db.Select(&out.Reports, pmWeeklyCols+`WHERE w."projectId"=$1 ORDER BY w."voidedAt" IS NOT NULL, w."weekStart" DESC, w.seq DESC`, projectID); err != nil {
		return nil, err
	}
	for i := range out.Reports {
		r := &out.Reports[i]
		if r.VoidedAt == nil && r.WeekStart == start.Format("2006-01-02") {
			var d PmWeeklyData
			if err := json.Unmarshal(r.RawData, &d); err != nil {
				return nil, err
			}
			cp := *r
			cp.Data = &d
			out.Report = &cp
		}
	}
	if out.Report == nil {
		out.CanIssue = s.issuable(start)
		d, err := s.weeklyDraft(projectID, start)
		if err != nil {
			return nil, err
		}
		out.Draft = d
	}
	return out, nil
}

func (s *PmService) weeklyDraft(projectID string, start time.Time) (*PmWeeklyData, error) {
	det, err := s.Get(projectID)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, 6)
	ws, we := start.Format("2006-01-02"), end.Format("2006-01-02")
	today := s.Today()
	d := &PmWeeklyData{WeekStart: ws, WeekEnd: we, Tasks: []PmWeeklyTask{}, Done: []PmWeeklyTask{}, Next: []PmWeeklyTask{}, Generated: today.Format("2006-01-02")}
	p := det.Project
	d.Project.Code, d.Project.Name, d.Project.Kind, d.Project.Client, d.Project.Site, d.Project.End = p.Code, p.Name, p.Kind, p.ClientName, p.SiteAddress, p.EndDate
	d.ActualPct, d.PlannedPct = round2(det.Metrics.ActualPct*100), round2(det.Metrics.PlannedPct*100) // نسبة مئوية

	// آخر تقرير صادر قبل هذا الأسبوع: منه التقدم السابق.
	var prev struct {
		Code string  `db:"code"`
		Pct  float64 `db:"pct"`
		Raw  []byte  `db:"snapshot"`
	}
	prevTask := map[string]int{}
	if err := s.db.Get(&prev, `SELECT 'WR-' || lpad(seq::text, 3, '0') AS code, "actualPct"::float8 AS pct, snapshot FROM "PmWeeklyReport"
		WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "weekStart" < $2 ORDER BY "weekStart" DESC LIMIT 1`, projectID, start); err == nil {
		d.PrevCode, d.PrevPct = &prev.Code, &prev.Pct
		var old PmWeeklyData
		if json.Unmarshal(prev.Raw, &old) == nil {
			for _, t := range old.Tasks {
				prevTask[t.ID] = t.Progress
			}
		}
	}
	nextS, nextE := end.AddDate(0, 0, 1).Format("2006-01-02"), end.AddDate(0, 0, 7).Format("2006-01-02")
	for _, t := range det.Tasks {
		wt := PmWeeklyTask{ID: t.ID, Code: t.Code, Name: t.Name, PlannedStart: t.PlannedStart, PlannedEnd: t.PlannedEnd, Progress: t.Progress, ActualEnd: t.ActualEnd}
		if v, ok := prevTask[t.ID]; ok {
			wt.PrevProgress = &v
		}
		d.Tasks = append(d.Tasks, wt)
		if t.ActualEnd != nil && *t.ActualEnd >= ws && *t.ActualEnd <= we {
			d.Done = append(d.Done, wt)
		}
		if t.Progress < 100 && t.PlannedStart <= nextE && t.PlannedEnd >= nextS {
			d.Next = append(d.Next, wt)
		}
	}

	daily, err := s.DailyReport(projectID, ws, we)
	if err != nil {
		return nil, err
	}
	d.Daily.LogDays, d.Daily.ManHours, d.Daily.PeakCrew, d.Daily.StopHours, d.Daily.Stoppages =
		daily.Totals.LogDays, daily.Totals.ManHours, daily.Totals.PeakCrew, daily.Totals.StopHours, daily.Stoppages

	q := []struct {
		dst  any
		sql  string
		args []any
	}{
		{&d.CrewDays, `SELECT COALESCE(sum(headcount),0) FROM "PmCrewAssignment" WHERE "projectId"=$1 AND "cancelledAt" IS NULL AND "workDate" BETWEEN $2 AND $3`, []any{projectID, ws, we}},
		{&d.Tests, `SELECT count(*) AS count, count(*) FILTER (WHERE NOT passed) AS failed FROM "PmTest" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "testedOn" BETWEEN $2 AND $3`, []any{projectID, ws, we}},
		{&d.Safety, `SELECT
			(SELECT count(*) FROM "PmSafetyEvent" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "occurredOn" BETWEEN $2 AND $3) AS events,
			(SELECT count(*) FROM "PmSafetyEvent" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "occurredOn" BETWEEN $2 AND $3 AND kind = ANY($4)) AS injuries,
			(SELECT count(*) FROM "PmSafetyTalk" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "heldOn" BETWEEN $2 AND $3) AS talks,
			(SELECT COALESCE(sum(attendees),0) FROM "PmSafetyTalk" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND "heldOn" BETWEEN $2 AND $3) AS attendance,
			($3::date - (SELECT max("occurredOn") FROM "PmSafetyEvent" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND kind='lost_time' AND "occurredOn" <= $3)) AS "daysSinceLti"`,
			[]any{projectID, ws, we, pq.Array(pmSafetyInjury)}},
		{&d.Site, `SELECT
			(SELECT count(*) FROM "PmSiteItem" WHERE "projectId"=$1 AND baghdad_date("createdAt") BETWEEN $2 AND $3) AS opened,
			(SELECT count(*) FROM "PmSiteItem" WHERE "projectId"=$1 AND status='closed' AND baghdad_date("closedAt") BETWEEN $2 AND $3) AS closed,
			(SELECT count(*) FROM "PmSiteItem" si WHERE si."projectId"=$1 AND ` + pmSiteOpen + `) AS open`, []any{projectID, ws, we}},
		{&d.MaterialIssues, `SELECT count(*) FROM "PmMaterialIssue" i JOIN "PmMaterialRequest" r ON r.id=i."requestId"
			WHERE r."projectId"=$1 AND i."voidedAt" IS NULL AND i."issuedOn" BETWEEN $2 AND $3`, []any{projectID, ws, we}},
	}
	for _, x := range q {
		if err := s.db.Get(x.dst, x.sql, x.args...); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func round2(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return float64(int(v*100+0.5)) / 100
}

type PmWeeklyInput struct {
	WeekStart string  `json:"weekStart"`
	Summary   string  `json:"summary"`
	Issues    *string `json:"issues"`
	NextWeek  *string `json:"nextWeek"`
	SentTo    *string `json:"sentTo"`
}

// IssueWeekly يصدر تقرير الأسبوع: يحسب المسودة من جديد ويحفظها كما هي ويا كلمة المدير.
func (s *PmService) IssueWeekly(actor, projectID string, in PmWeeklyInput) (string, error) {
	in.Summary = strings.TrimSpace(in.Summary)
	in.Issues, in.NextWeek, in.SentTo = trim(in.Issues), trim(in.NextWeek), trim(in.SentTo)
	switch {
	case runes(in.Summary) < 10 || runes(in.Summary) > 3000:
		return "", PmUserErr("ملخص الأسبوع من 10 إلى 3000 حرف")
	case in.Issues != nil && runes(*in.Issues) > 3000, in.NextWeek != nil && runes(*in.NextWeek) > 3000:
		return "", PmUserErr("النص أطول من 3000 حرف")
	case in.SentTo != nil && runes(*in.SentTo) > 160:
		return "", PmUserErr("«أُرسل إلى» أطول من 160 حرفاً")
	}
	start, err := s.weekStart(in.WeekStart)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(in.WeekStart) != "" && in.WeekStart != start.Format("2006-01-02") {
		return "", PmUserErr("الأسبوع يبدي يوم السبت")
	}
	if !s.issuable(start) {
		return "", PmUserErr("التقرير يصدر للأسبوع الحالي أو الماضي بس — نسب الإنجاز تنحسب لحد اليوم")
	}
	draft, err := s.weeklyDraft(projectID, start)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "weekly.issue", fmt.Sprintf("أسبوع %s · إنجاز %.1f%%", draft.WeekStart, draft.ActualPct), func(tx *sqlx.Tx) error {
		var taken bool
		if err := tx.Get(&taken, `SELECT EXISTS (SELECT 1 FROM "PmWeeklyReport" WHERE "projectId"=$1 AND "weekStart"=$2 AND "voidedAt" IS NULL)`, projectID, start); err != nil {
			return err
		}
		if taken {
			return PmUserErr("تقرير هذا الأسبوع صادر — ألغِه بسبب أولاً إذا تريد تعيده")
		}
		var seq int
		if err := tx.Get(&seq, `SELECT COALESCE(max(seq),0)+1 FROM "PmWeeklyReport" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmWeeklyReport" ("projectId", seq, "weekStart", "actualPct", "plannedPct", snapshot, summary, issues, "nextWeek", "sentTo", "issuedOn", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
			projectID, seq, start, draft.ActualPct, draft.PlannedPct, string(raw), in.Summary, in.Issues, in.NextWeek, in.SentTo, s.Today(), actor)
	})
	return id, err
}

// WeeklyReport تقرير صادر كما انحفظ.
func (s *PmService) WeeklyReport(id string) (*PmWeeklyReport, error) {
	var r PmWeeklyReport
	if err := s.db.Get(&r, pmWeeklyCols+`JOIN "PmProject" p ON p.id=w."projectId" WHERE w.id=$1 AND p."archivedAt" IS NULL`, id); err != nil {
		return nil, ErrPmNotFound
	}
	var d PmWeeklyData
	if err := json.Unmarshal(r.RawData, &d); err != nil {
		return nil, err
	}
	r.Data = &d
	return &r, nil
}

// VoidWeekly يلغي تقريراً صادراً (بسبب)، فينفتح الأسبوع لتقرير جديد.
func (s *PmService) VoidWeekly(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var w struct {
		Project string `db:"projectId"`
		Code    string `db:"code"`
	}
	if err := s.db.Get(&w, `SELECT "projectId", 'WR-' || lpad(seq::text, 3, '0') AS code FROM "PmWeeklyReport" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	return s.tx(w.Project, actor, "weekly.void", w.Code+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmWeeklyReport" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return PmUserErr(w.Code + " ملغى مسبقاً")
		}
		return nil
	})
}

// weeklyAlerts مشروع قيد التنفيذ بدأ يصدر تقارير أسبوعية وما صدر تقرير الأسبوع الماضي.
func weeklyAlerts(q sqlx.Queryer, pid, status string, today time.Time) ([]pm.Alert, error) {
	if status != "active" {
		return []pm.Alert{}, nil
	}
	var last *time.Time
	if err := sqlx.Get(q, &last, `SELECT max("weekStart") FROM "PmWeeklyReport" WHERE "projectId"=$1 AND "voidedAt" IS NULL`, pid); err != nil {
		return nil, err
	}
	if last == nil {
		return []pm.Alert{}, nil
	}
	prevWeek := weekOf(today).AddDate(0, 0, -7)
	if last.Before(prevWeek) {
		return []pm.Alert{{Level: "warn", Text: "لم يصدر التقرير الأسبوعي للزبون عن الأسبوع الماضي"}}, nil
	}
	return []pm.Alert{}, nil
}
