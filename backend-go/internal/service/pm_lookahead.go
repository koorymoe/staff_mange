package service

// ═══ 📅 مركز القيادة ← خطة الأسابيع الثلاثة القادمة (الموجة الثانية، الوحدة ٢٧) — قراءة فقط ═══
// للاجتماع الأسبوعي بالموقع: من الجدول الزمني، المهام المتأخرة، واللي فات موعد بدايتها وما بدت، واللي
// شغّالة أو تبدي خلال الأسابيع الثلاثة الجاية (ويا علامة لكل أسبوع)، واللي تنتظر مهمة سابقة ما خلصت.
// وتحتها كل المواعيد من باقي الأقسام بنفس الفترة (أو فاتت): قرارات الاجتماعات، ردود المراسلات، الرخص
// المطلوبة، طلبات الموقع (فحص، نواقص، استيضاحات…)، وردود الاعتمادات. بلا جدول جديد.

import (
	"sort"
	"time"
)

const pmLookDays = 21

type PmLookTask struct {
	ProjectID    string  `db:"pid" json:"projectId"`
	ProjectName  string  `db:"pname" json:"projectName"`
	Code         string  `db:"code" json:"code"`
	Name         string  `db:"name" json:"name"`
	PlannedStart string  `db:"plannedStart" json:"plannedStart"`
	PlannedEnd   string  `db:"plannedEnd" json:"plannedEnd"`
	Started      bool    `db:"started" json:"started"`
	Progress     int     `db:"progress" json:"progress"`
	OwnerName    *string `db:"ownerName" json:"ownerName"`
	PredCode     *string `db:"predCode" json:"predCode"`
	PredProgress *int    `db:"predProgress" json:"predProgress"`
	LateDays     int     `json:"lateDays"`  // فات نهايتها المخططة
	StartLate    int     `json:"startLate"` // فات بدايتها وما بدت
	Weeks        [3]bool `json:"weeks"`     // شغّالة بالأسبوع 1 و2 و3
	Blocked      bool    `json:"blocked"`   // تبدي بالفترة ومهمتها السابقة ما خلصت
}

type PmLookDue struct {
	ProjectID   string  `db:"pid" json:"projectId"`
	ProjectName string  `db:"pname" json:"projectName"`
	Date        string  `db:"d" json:"date"`
	Kind        string  `db:"kind" json:"kind"` // action | letter | permit | site | submittal
	Label       string  `db:"label" json:"label"`
	Owner       *string `db:"owner" json:"owner"`
	LateDays    int     `db:"lateDays" json:"lateDays"`
}

type PmLookahead struct {
	From  string       `json:"from"`
	To    string       `json:"to"`
	Weeks [3]string    `json:"weeks"` // بداية كل أسبوع
	Tasks []PmLookTask `json:"tasks"`
	Due   []PmLookDue  `json:"due"`
}

const pmLookProjects = `p."archivedAt" IS NULL AND p.status IN ('contracted', 'active', 'on_hold', 'closing') AND ($3 = '' OR p.id = $3)`

// Lookahead خطة الأسابيع الثلاثة لمشروع (projectID) أو لكل المشاريع الجارية (فارغ).
func (s *PmService) Lookahead(projectID string) (*PmLookahead, error) {
	if projectID != "" {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
	}
	today := s.Today()
	to := today.AddDate(0, 0, pmLookDays-1)
	out := &PmLookahead{From: today.Format("2006-01-02"), To: to.Format("2006-01-02"), Tasks: []PmLookTask{}, Due: []PmLookDue{}}
	for w := 0; w < 3; w++ {
		out.Weeks[w] = today.AddDate(0, 0, 7*w).Format("2006-01-02")
	}
	var tasks []PmLookTask
	if err := s.db.Select(&tasks, `SELECT p.id AS pid, p.name AS pname, t.code, t.name,
		to_char(t."plannedStart", 'YYYY-MM-DD') AS "plannedStart", to_char(t."plannedEnd", 'YYYY-MM-DD') AS "plannedEnd",
		(t."actualStart" IS NOT NULL OR t.progress > 0) AS started, t.progress, e.name AS "ownerName", pr.code AS "predCode", pr.progress AS "predProgress"
		FROM "PmTask" t JOIN "PmProject" p ON p.id = t."projectId" LEFT JOIN "Employee" e ON e.id = t."ownerId"
		LEFT JOIN "PmTask" pr ON pr.id = t."predecessorId" AND pr."archivedAt" IS NULL
		WHERE t."archivedAt" IS NULL AND t.progress < 100 AND t."plannedStart" <= $2::date AND $1::date IS NOT NULL AND `+pmLookProjects+`
		ORDER BY t."plannedStart", p.name, t."sortOrder"`, today, to, projectID); err != nil {
		return nil, err
	}
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
	days := func(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }
	for _, t := range tasks {
		st, en := day(t.PlannedStart), day(t.PlannedEnd)
		if en.Before(today) {
			t.LateDays = days(en, today)
		}
		if !t.Started && st.Before(today) {
			t.StartLate = days(st, today)
		}
		for w := 0; w < 3; w++ {
			ws := today.AddDate(0, 0, 7*w)
			we := ws.AddDate(0, 0, 6)
			t.Weeks[w] = !st.After(we) && (!en.Before(ws) || t.LateDays > 0) // المتأخرة تبقى شغّالة لحد ما تخلص
		}
		t.Blocked = !t.Started && t.PredProgress != nil && *t.PredProgress < 100
		out.Tasks = append(out.Tasks, t)
	}
	// المتأخرة أولاً، ثم اللي ما بدت وفات موعدها، ثم بالبداية
	sort.SliceStable(out.Tasks, func(i, j int) bool {
		a, b := out.Tasks[i], out.Tasks[j]
		if (a.LateDays > 0) != (b.LateDays > 0) {
			return a.LateDays > 0
		}
		if (a.StartLate > 0) != (b.StartLate > 0) {
			return a.StartLate > 0
		}
		return a.PlannedStart < b.PlannedStart
	})
	if err := s.db.Select(&out.Due, `SELECT x.pid, p.name AS pname, to_char(x.d, 'YYYY-MM-DD') AS d, x.kind, x.label, x.owner,
		GREATEST(0, $1::date - x.d) AS "lateDays"
		FROM (
			SELECT m."projectId" AS pid, a."dueDate" AS d, 'action' AS kind, 'قرار اجتماع: ' || a.text AS label, a.owner
				FROM "PmMeetingAction" a JOIN "PmMeeting" m ON m.id = a."meetingId"
				WHERE a.status = 'open' AND m."voidedAt" IS NULL AND a."dueDate" IS NOT NULL
			UNION ALL
			SELECT l."projectId", l."replyDue", 'letter',
				CASE l.direction WHEN 'in' THEN 'ردنا على ' ELSE 'ردهم على ' END || `+pmLetterCode("l")+` || ': ' || l.subject, l.party
				FROM "PmLetter" l WHERE `+pmLetterOpen+` AND l."replyDue" IS NOT NULL
			UNION ALL
			SELECT r."projectId", r."neededBy", 'permit', 'رخصة مطلوبة: ' || r.title, r.authority
				FROM "PmPermit" r WHERE r."voidedAt" IS NULL AND r.status IN ('preparing', 'submitted') AND r."neededBy" IS NOT NULL
			UNION ALL
			SELECT si."projectId", si."dueDate", 'site', si.title, si.responsible
				FROM "PmSiteItem" si WHERE `+pmSiteOpen+` AND si."dueDate" IS NOT NULL
			UNION ALL
			SELECT sb."projectId", sb."dueDate", 'submittal', 'رد الاعتماد: ' || sb.title, sb.reviewer
				FROM "PmSubmittal" sb WHERE sb.status = 'submitted' AND sb."dueDate" IS NOT NULL
		) x JOIN "PmProject" p ON p.id = x.pid
		WHERE x.d <= $2::date AND `+pmLookProjects+`
		ORDER BY x.d, p.name`, today, to, projectID); err != nil {
		return nil, err
	}
	return out, nil
}
