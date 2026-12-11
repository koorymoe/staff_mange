package service

import (
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/timeutil"
	"strings"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// ═══ تقييم ماتركس — قرار (ع) 10-05 ═══
// «من يبدي الحجز لحد ما ينتهي ماتركس كون يقيم… الفاتورة بوقتها نقطتين،
// تأخر نقطة وحدة». كل محطة بسلسلة الحجز إلها صاحب، وحكم ماتركس عليها
// (بوقتها / متأخرة / فيها غلط / ما صارت) يصير نقاط لصاحبها:
//
//	بوقتها = ٢ · متأخرة أو بيها غلط = ١ · ما صارت ووقتها فات = ٠ (من أصل ٢)
//
// ونفس الشي يومياً (الحضور، المهام المضافة بموعدها) وأسبوعياً للمشاريع.
// ⚠️ درجة تقييم بس: ماكو فلوس، وما يلمس نقاط الانضباط. المالك ومدير النظام
// ما ينقيّمون. ومفتاح matrix_scoring مطفي لحد ما المالك يشغّله.
//
// التقييم النهائي = ٦٠٪ ماتركس + ٤٠٪ البشر (الليدر، الإداري، المراقب، الجودة).

const (
	ScoreMatrixWeight = 0.6
	ScoreHumanWeight  = 0.4
	scoreLookbackDays = 60
)

// StationPoints نقاط حكم محطة. ok=false: ما تنحسب (بعدها أو ما تنطبق).
func StationPoints(status string) (int, bool) {
	switch status {
	case ChainOK:
		return 2, true
	case ChainLate, ChainIssue:
		return 1, true
	case ChainMissed:
		return 0, true
	}
	return 0, false
}

// TaskPoints مهمة مضافة: بموعدها ٢، خلصت خلال يوم بعد الموعد ١، غير هيچ ٠.
// ok=false: موعدها بعد ما فات ولا خلصت.
func TaskPoints(due time.Time, done *time.Time, now time.Time) (int, bool) {
	if done != nil {
		switch {
		case !done.After(due):
			return 2, true
		case done.Sub(due) <= 24*time.Hour:
			return 1, true
		default:
			return 0, true
		}
	}
	if now.Sub(due) > 24*time.Hour {
		return 0, true
	}
	return 0, false
}

// FinalScore ٠٫٦ ماتركس + ٠٫٤ البشر. بلا تقييم بشري: ماتركس بس.
func FinalScore(matrixPct float64, hasMatrix bool, humanPct float64, hasHuman bool) (float64, bool) {
	switch {
	case hasMatrix && hasHuman:
		return ScoreMatrixWeight*matrixPct + ScoreHumanWeight*humanPct, true
	case hasMatrix:
		return matrixPct, true
	case hasHuman:
		return humanPct, true
	}
	return 0, false
}

type MatrixScoreService struct {
	repo     *repository.MatrixScoreRepository
	chain    *MatrixChainService
	switches *repository.SystemSwitchRepository
	projects func() (*ProjectsReport, error)
	lastRun  time.Time
	boards   scoreMemo[*StaffScoreBoard]
}

func NewMatrixScoreService(repo *repository.MatrixScoreRepository, chain *MatrixChainService,
	switches *repository.SystemSwitchRepository, projects func() (*ProjectsReport, error)) *MatrixScoreService {
	if repo != nil && repo.DB() != nil {
		db := repo.DB()
		scoreWeightsLoader = func() ScoreWeights { return LoadScoreWeights(db) }
		cc := NewCompanyCosts(db)
		moneyMemo, timeMemo := &scoreMemo[map[string]MoneyFact]{}, &scoreMemo[map[string]MoneyFact]{}
		moneyFactsLoader = func(from, _ time.Time) map[string]MoneyFact {
			// الفلوس تنحسب على فترة الشركة كلها، فالمفتاح الفترة
			v, _ := moneyMemo.get(timeutil.PeriodOf(from), func() (map[string]MoneyFact, bool, error) {
				f := cc.MoneyFacts(from, time.Now())
				return f, len(f) > 0, nil
			})
			return v
		}
		timeUseLoader = func(from, to time.Time) map[string]MoneyFact {
			key := from.UTC().Format(time.RFC3339Nano) + "|" + to.UTC().Format(time.RFC3339Nano)
			v, _ := timeMemo.get(key, func() (map[string]MoneyFact, bool, error) {
				// الفاضي ينحفظ (أول الشهر بعده محد خلّص دوام) والفشل لا
				f, err := cc.timeUseFacts(from, to)
				errlog.Err(err)
				return f, err == nil, nil
			})
			return v
		}
	}
	return &MatrixScoreService{repo: repo, chain: chain, switches: switches, projects: projects}
}

func (s *MatrixScoreService) Repo() *repository.MatrixScoreRepository { return s.repo }

func (s *MatrixScoreService) On() bool {
	all, err := s.switches.All()
	return err == nil && all[model.SwitchMatrixScoring]
}

// RunIfDue كل ساعة (إذا المفتاح شغّال).
func (s *MatrixScoreService) RunIfDue() error {
	if !s.On() || time.Since(s.lastRun) < 55*time.Minute {
		return nil
	}
	s.lastRun = time.Now()
	n, err := s.Run(time.Now())
	if n > 0 {
		log.Printf("matrix score: %d نقطة جديدة", n)
	}
	return err
}

// Run يحسب كل الي ما انحسب — الإعادة آمنة (الفريد يمنع التكرار).
func (s *MatrixScoreService) Run(now time.Time) (int, error) {
	defer InvalidateBoard()
	n := 0
	var errs []string
	add := func(r repository.MatrixScoreRow) {
		ok, err := s.repo.Add(r)
		if err != nil {
			errs = append(errs, err.Error())
		} else if ok {
			n++
		}
	}
	if err := s.scoreBookings(now, add); err != nil {
		errs = append(errs, err.Error())
	}
	if err := s.scoreDays(now, add); err != nil {
		errs = append(errs, err.Error())
	}
	if err := s.scoreTasks(now, add); err != nil {
		errs = append(errs, err.Error())
	}
	s.scoreProjects(now, add)
	s.scoreComplaints(now, add) // (دازاي 11-21) مهندس الجودة
	s.scoreProcurement(now, add)
	s.scoreMonitorAudit(now, add)
	s.scoreRatingDuty(now, add)
	s.scoreReportMatch(now, add)
	s.scoreDesign(now, add)
	if len(errs) > 0 {
		return n, errors.New(strings.Join(errs, "; "))
	}
	return n, nil
}

func (s *MatrixScoreService) scoreBookings(now time.Time, add func(repository.MatrixScoreRow)) error {
	facts, err := s.chain.Repo().Since(now.AddDate(0, 0, -scoreLookbackDays))
	if err != nil {
		return err
	}
	_ = s.repo.DropGoneBookings()
	// المحطة الي ما اشتغل عليها أحد: إذا دورها إله موظف واحد بس، هو المسؤول.
	sole := map[string]string{
		ChainRoleAccountant: s.repo.SoleHolder("FINANCE", "finance_audit"),
		ChainRoleQuality:    s.repo.SoleHolder("QUALITY_ENGINEER", "quality_control"),
		ChainRoleMonitor:    s.repo.SoleHolder("MONITOR", "monitoring"),
	}
	// كل حجز: نخلي بس (محطة، موظف) المحسوبة هسه — غيرها ينمسح (صاحب تغيّر،
	// محطة انشالت بالترحيل للتقني، أو رجعت تنتظر).
	var seen, keep []string
	defer func() { _ = s.repo.KeepOnlyStations(seen, keep) }()
	// (دازاي 11-19) «النظام يعذر»: المحطة الي اعتذر عنها وقبل مديره عذره تنحسب كاملة
	excused := map[string]string{}
	var exs []struct {
		K string `db:"k"`
		R string `db:"reason"`
	}
	_ = s.repo.DB().Select(&exs, `SELECT "bookingId" || '|' || "stationKey" || '|' || "employeeId" AS k, reason
		FROM "StationExcuse" WHERE status = 'APPROVED' AND "createdAt" > now() - make_interval(days => $1)`, scoreLookbackDays+30)
	for _, e := range exs {
		excused[e.K] = e.R
	}
	for i := range facts {
		f := &facts[i]
		seen = append(seen, f.ID)
		ch := s.chain.chainOf(f, now)
		label := "حجز " + ch.Code
		for _, st := range ch.Stations {
			if st.Status == ChainNA || st.Status == ChainWaiting {
				continue
			}
			if len(st.Owners) == 0 && st.Status == ChainMissed && sole[st.Role] != "" {
				st.Owners = []ChainOwner{{ID: sole[st.Role]}}
				st.Verdict += " (محسوبة على المسؤول الوحيد بهالدور.)"
			}
			at := f.CreatedAt
			if t := latestOf(st.EndAt, st.StartAt); t != nil {
				at = *t
			}
			for _, o := range st.Owners {
				status := st.Status
				if o.Status != "" {
					status = o.Status
				}
				pts, ok := StationPoints(status)
				if !ok || o.ID == "" {
					continue
				}
				k := f.ID + "|" + st.Key + "|" + o.ID
				keep = append(keep, k)
				reason := fmt.Sprintf("%s · %s: %s", label, st.Title, scoreVerdict(status, st.Verdict))
				if why, ok := excused[k]; ok && pts < 2 {
					pts = 2
					reason += " (عذر مقبول: " + why + ")"
				}
				add(repository.MatrixScoreRow{EmployeeID: o.ID, Source: "BOOKING", SourceID: f.ID, SourceLabel: &label,
					Rule: st.Key, Points: pts, MaxPoints: 2, At: at, Reason: reason})
			}
		}
	}
	// (ع) 10-15: الالتزام بتسجيل المراحل — للي ساق الحجز
	codes := map[string]string{}
	for i := range facts {
		codes[facts[i].ID] = s.chain.chainOf(&facts[i], now).Code
	}
	logs, _ := s.repo.StageLogFacts(seen)
	for _, f := range logs {
		if f.DriverID == nil || f.CompletedAt == nil {
			continue
		}
		pts, why := stageLogPoints(f)
		label := "حجز " + codes[f.BookingID]
		keep = append(keep, f.BookingID+"|STAGE_LOG|"+*f.DriverID)
		add(repository.MatrixScoreRow{EmployeeID: *f.DriverID, Source: "BOOKING", SourceID: f.BookingID, SourceLabel: &label,
			Rule: "STAGE_LOG", Points: pts, MaxPoints: 2, At: *f.CompletedAt, Reason: label + " · تسجيل المراحل: " + why})
	}
	return nil
}

func scoreVerdict(status, verdict string) string {
	head := map[string]string{ChainOK: "صارت بوقتها", ChainLate: "صارت بس متأخرة", ChainIssue: "صارت بس بيها غلط", ChainMissed: "ما صارت ووقتها فات"}[status]
	if verdict == "" || verdict == head {
		return head
	}
	return head + " — " + verdict
}

// scoreDays الحضور لآخر ٣ أيام (ماكو عطلة أسبوعية — قرار (ع) 10-08؛ الإجازة المعتمدة ما تنحسب).
func (s *MatrixScoreService) scoreDays(now time.Time, add func(repository.MatrixScoreRow)) error {
	people, err := s.repo.Scorables()
	if err != nil {
		return err
	}
	today := now.In(debriefLoc)
	for back := 1; back <= 7; back++ { // ٧ أيام: التقرير المتأخر ينكتب خلال أسبوع
		d := today.AddDate(0, 0, -back)
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, debriefLoc)
		present, leave, err := s.repo.DayFacts(day)
		if err != nil {
			return err
		}
		// (المرحلة ٦ب — 12-11) v2 ATTENDANCE.md ١.٥: بيوم العطلة الرسمية ماحد ينحسب غايب،
		// واللي يداوم ينحسب حضوره عادي.
		holiday, err := s.repo.IsHoliday(day)
		if err != nil {
			return err
		}
		key := day.Format("2006-01-02")
		label := "يوم " + key
		// (11-02) تقرير الإنجاز اليومي ينحسب بالتقييم لكل من داوم — حتى موظف
		// المكتب الي ماله حجوزات ولا مهام ينقيّم على شغله اليومي.
		reports, since, rerr := s.repo.DailyReportsOn(day)
		if rerr != nil {
			return rerr
		}
		reportOn := since != "" && key >= since
		for _, p := range people {
			// (دازاي 11-15) «اكتب تقريرك… اني ماريد يتقيم هيج»: كتابة التقرير نفسها ما تنقيّم بعد —
			// التقرير يبقى إجباري (يطلع للموظف)، والتقييم على محتواه بس (REPORT_MATCH: ماتركس يقارن
			// الي كتبه ويا الي صار بالنظام).
			if _, ok := present[p.ID]; ok && reportOn && !leave[p.ID] && scoreDailyReportWriting {
				rl := "تقرير " + key
				r := repository.MatrixScoreRow{EmployeeID: p.ID, Source: "REPORT", SourceID: "daily:" + key, SourceLabel: &rl,
					Rule: "DAILY_REPORT", MaxPoints: 2, At: day.Add(13 * time.Hour).UTC()}
				switch late, wrote := reports[p.ID]; {
				case wrote && !late:
					r.Points, r.Reason = 2, rl+": كتب تقرير إنجازه بيومه."
				case wrote:
					r.Points, r.Reason = 1, rl+": كتب تقرير إنجازه متأخر."
				default:
					r.Points, r.Reason = 0, rl+": داوم وما كتب تقرير إنجازه."
				}
				add(r)
			}
			if leave[p.ID] || p.CreatedAt.After(day.Add(9*time.Hour)) {
				continue
			}
			r := repository.MatrixScoreRow{EmployeeID: p.ID, Source: "DAY", SourceID: key, SourceLabel: &label,
				Rule: "ATTENDANCE", MaxPoints: 2, At: day.Add(12 * time.Hour).UTC()}
			if _, ok := present[p.ID]; ok {
				r.Points, r.Reason = 2, label+": سجّل حضور."
			} else if p.Flexible {
				continue // (دازاي 11-19) دوامه مرن: اليوم الي ما داوم بيه مو غياب
			} else if holiday {
				continue // عطلة رسمية: الغياب ما ينحسب
			} else {
				r.Points, r.Reason = 0, label+": ما سجّل حضور وما عنده إجازة معتمدة."
			}
			add(r)
		}
	}
	return nil
}

func (s *MatrixScoreService) scoreTasks(now time.Time, add func(repository.MatrixScoreRow)) error {
	tasks, err := s.repo.TasksDue(now.AddDate(0, 0, -scoreLookbackDays), now)
	if err != nil {
		return err
	}
	for _, t := range tasks {
		pts, ok := TaskPoints(t.DueAt, t.DoneAt, now)
		if !ok {
			continue
		}
		label := "مهمة «" + t.Title + "»"
		why := map[int]string{2: "خلصت بموعدها.", 1: "خلصت بس بعد الموعد (خلال يوم).", 0: "ما خلصت بموعدها."}[pts]
		add(repository.MatrixScoreRow{EmployeeID: t.AssignedToID, Source: "TASK", SourceID: t.ID, SourceLabel: &label,
			Rule: "TASK_DUE", Points: pts, MaxPoints: 2, At: t.DueAt, Reason: label + ": " + why})
	}
	return nil
}

// scoreProjects مرة بالأسبوع لكل مشروع مفتوح: حكم عين المشاريع على مشرفه.
func (s *MatrixScoreService) scoreProjects(now time.Time, add func(repository.MatrixScoreRow)) {
	if s.projects == nil {
		return
	}
	rep, err := s.projects()
	if err != nil || rep == nil {
		return
	}
	week := PeerWeek(now).Format("2006-01-02")
	for _, p := range rep.Projects {
		pts, ok := StationPoints(p.Status)
		if !ok || p.OwnerID == "" {
			continue
		}
		label := "مشروع «" + p.Name + "»"
		// (بلاغ #41) المشروع الواكف ينخصم عليه مرة وحدة لكل وقفة بالمرحلة، مو كل أسبوع من جديد:
		// المفتاح ياخذ بداية المرحلة بدل الأسبوع، فتكرار الأسبوع الجاي ما يضيف خصم.
		key := p.ID + "@" + week
		if pts < 2 {
			since := p.CreatedAt
			if p.StageSince != nil {
				since = *p.StageSince
			}
			key = p.ID + "@stuck:" + since.UTC().Format("2006-01-02T15:04")
		}
		add(repository.MatrixScoreRow{EmployeeID: p.OwnerID, Source: "PROJECT", SourceID: key, SourceLabel: &label,
			Rule: "PROJECT_WEEK", Points: pts, MaxPoints: 2, At: now,
			Reason: fmt.Sprintf("%s (أسبوع %s): %s", label, week, p.Verdict)})
	}
}

// ═══ العرض ═══

type RuleLoss struct {
	Rule   string `json:"rule"`
	Title  string `json:"title"`
	Lost   int    `json:"lost"`
	Count  int    `json:"count"`
	Advice string `json:"advice"`
}

type StaffScore struct {
	// (ل) 11-11: الانضباط بالدوام — ١٥٪ من النهائي (من DisciplineStart)
	Discipline  *Discipline       `json:"discipline,omitempty"`
	Group       string            `json:"group"`
	GroupLabel  string            `json:"groupLabel"`
	Reliability *float64          `json:"reliability"`
	RelParts    []ReliabilityPart `json:"reliabilityParts"`
	// (دازاي 11-18) التقييم الجديد للفني: البنود بأوزانها ورأي ماتركس (tech_score.go)
	TechScore   bool       `json:"techScore,omitempty"`
	TechParts   []TechPart `json:"techParts,omitempty"`
	MatrixNotes []string   `json:"matrixNotes,omitempty"`
	// (11-18) قبل/بعد: الرقم بالحسبة القديمة (ماتركس ٦٠ + بشر ٤٠ + الإضافي) قبل الفلوس — للمقارنة بس
	LegacyBase *float64          `json:"legacyBase,omitempty"`
	ruleTotals map[string][2]int // نقاط ماتركس لكل قاعدة (مكسوب/أقصى) — لحسبة الأدوار (role_score.go)
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Role       string            `json:"role"`
	Earned     int               `json:"earned"`
	Max        int               `json:"max"`
	MatrixPct  *float64          `json:"matrixPct"`
	HumanAvg   *float64          `json:"humanAvg"`
	HumanCount int               `json:"humanCount"`
	// RoleViews (دازاي 11-16) إذا تغيّر دوره هالشهر: فترة كل دور، والمختار منها.
	RoleViews []RoleView `json:"roleViews,omitempty"`
	RoleView  string     `json:"roleView,omitempty"`
	// AIOnly (دازاي 11-16) تقييمه من ماتركس بس — تقييمات البشر ما تنحسب.
	AIOnly    bool     `json:"aiOnly,omitempty"`
	HumanPct  *float64 `json:"humanPct"`
	Final     *float64 `json:"final"`
	PrevFinal *float64 `json:"prevFinal"`
	// (دازاي 11-21 — أفكار ٣، المتنبي) التحسّن: معدّل آخر ٣ أشهر قبل هالشهر، والفرق عنه
	Avg3      *float64          `json:"avg3,omitempty"`
	Trend     *float64          `json:"trend,omitempty"`
	NoHuman   bool              `json:"noHuman"`
	TopLosses []RuleLoss        `json:"topLosses"`
	BySource  map[string][2]int `json:"bySource"` // مكسوب/أقصى لكل مصدر
	// معلومات تنعرض بـ«مؤشرات أداء الموظف» وما تدخل بالنسبة (قرار (ع) 10-08).
	Skills     int  `json:"skills"`
	HasLicense bool `json:"hasLicense"`
	IsLeader   bool `json:"isLeader"`
	// (ل) 11-12 دازاي: «النظام يعرف شغل كل واحد، وماتركس ينبّهني إذا التقييم مو صحيح».
	// false = كل نقاطه من الدوام والتقارير والمهام بس — ماكو ولا نقطة من شغل دوره نفسه.
	RoleWork bool `json:"roleWork"`
	// LowEvidence (12-01) البنود الموجودة ما تكفي لرقم نهائي (score_evidence.go)
	LowEvidence bool `json:"lowEvidence,omitempty"`
	// AbsenceAdj (11-29) شكد نزل النهائي بسبب الغياب الطويل (سالب).
	AbsenceAdj float64 `json:"absenceAdj,omitempty"`
	// (دازاي 11-13) شغل برّا دوره (آيتي طلع حجز، مصممة أشرفت على مشروع…): ما
	// يتقيّم عليه مثل أهله — ينكتب بسجله ويزيد تقييمه بس.
	ExtraJobs  int      `json:"extraJobs"`
	ExtraBonus float64  `json:"extraBonus"`
	ExtraList  []string `json:"extraList"`
	// (دازاي 11-13) الفلوس الي دخّلها وتغطية راتبه (نسبة، بلا الراتب نفسه)
	Revenue        float64  `json:"revenue"`
	RevenueJobs    int      `json:"revenueJobs"`
	RevenueKind    string   `json:"revenueKind,omitempty"`
	SalaryCoverage *float64 `json:"salaryCoverage"`
	RevenueAdj     float64  `json:"revenueAdj"`
	RevenueTarget  float64  `json:"revenueTarget,omitempty"` // (11-18) الهدف % من الراتب
	// RevenueGrace (دازاي 11-17) أول أسبوع من الفترة: التغطية ما نقّصت الرقم
	RevenueGrace bool `json:"revenueGrace,omitempty"`
}

// genericRules قواعد تنطبق على الكل — ما تثبت إن ماتركس يقرا شغل الدور نفسه.
var genericRules = map[string]bool{"ATTENDANCE": true, "DAILY_REPORT": true, "REPORT_MATCH": true, "TASK_DUE": true, "RATING_DUTY": true, "INVENTORY": true}

type StaffScoreBoard struct {
	Month    string       `json:"month"`
	From     string       `json:"from"` // (11-27) أول يوم بالفترة (٢٦)
	To       string       `json:"to"`   // آخر يوم (٢٥)
	On       bool         `json:"on"`
	Staff    []StaffScore `json:"staff"`
	Insights []string     `json:"insights"`
}

type StaffScoreDetail struct {
	StaffScore
	Month  string                      `json:"month"`
	Points []repository.MatrixScoreRow `json:"points"`
	Human  []repository.HumanRow       `json:"human"`
}

var ruleTitles = map[string]string{
	"ATTENDANCE": "تسجيل الحضور", "TASK_DUE": "المهام المضافة بموعدها", "PROJECT_WEEK": "المشاريع", "COMPLAINT_CONTACT": "الاتصال بصاحب الشكوى", "COMPLAINT_RESOLVE": "حل الشكوى",
	"DESIGN_SECTION": "تسليم أقسام التصاميم بموعدها",
	"PROC_RESPONSE":  "الرد على طلبات المواد", "TOOL_RESPONSE": "الرد على طلبات الأدوات",
	"VEHICLE_DAILY": "متابعة السيارات اليومية", "SHORTAGE_RESOLVE": "حل نواقص الجرد",
	"STAGE_LOG": "الالتزام بتسجيل المراحل", "MONITOR_AUDIT": "تدقيق المراقب (غير الحجوزات)", "RATING_DUTY": "واجب التقييم اليومي", "REPORT_MATCH": "صدق تقرير الإنجاز", "DAILY_REPORT": "تقرير الإنجاز اليومي",
}

var ruleAdvice = map[string]string{
	"RATING_DUTY":       "قيّم الي عليك نفس اليوم — الي يفوتك ينكتب بسجل الإهمال.",
	"DAILY_REPORT":      "اكتب تقرير إنجازك بنفس اليوم قبل ما تطلع.",
	"REPORT_MATCH":      "اكتب بتقريرك الي سويته فعلاً واذكر أكواد الحجوزات الي اشتغلت عليها.",
	"ATTENDANCE":        "سجّل حضورك كل يوم دوام أول ما توصل.",
	"STAGE_LOG":         "دوس كل مرحلة بوقتها وبمكانها (انطلاق بالشركة، وصول عند الزبون) — حتى بلا نت تنحفظ.",
	"TASK_DUE":          "خلّص المهام قبل موعدها، وإذا ما تلحق گول للي وجّهها قبل الموعد.",
	"PROJECT_WEEK":      "حرّك المشروع: كل أسبوع لازم يتقدم خطوة ويتسجل عليه شي.",
	"COMPLAINT_CONTACT": "اتصل بصاحب الشكوى خلال ساعتين.",
	"COMPLAINT_RESOLVE": "حل الشكوى خلال ٣ أيام (حجز جديد، تعويض، أو أي حل).",
	"PAPER":             "سوّي الفاتورة والتقرير نفس يوم الإنجاز.",
	"CONTACT":           "اتصل بالزبون أول ما يتسجل الحجز.",
	"CONFIRM":           "ثبّت الموعد ويا الزبون بسرعة.",
	"CREW":              "حدد الكادر قبل يوم الحجز.",
	"RATING":            "قيّم فنيّينك بعد كل حجز.",
	"INVENTORY":         "جرد العدّة بعد كل حجز.",
	"ACCOUNT":           "دقّق واعتمد فواتير الحجوزات خلال يوم.",
	"QUALITY":           "اتصل بالزبون خلال يومين من الإنجاز.",
	"MONITOR":           "احسم بنود الحجز بالتدقيق بسرعة.",
	"ROUTE":             "انطلق للموقع بوقتك.",
	"WORK":              "ابدأ الشغل أول ما توصل.",
	"COMPLETE":          "سجّل الإنجاز أول ما يخلص الشغل.",
	"RECEIVE":           "استلم المواد وجهّزها قبل الانطلاق.",
	"PROC_RESPONSE":     "رد على طلب المواد خلال يوم — نفّذ أو ارفض بسبب.",
	"TOOL_RESPONSE":     "رد على طلب الأداة خلال يوم.",
	"VEHICLE_DAILY":     "قيّم كل السيارات كل يوم من «متابعة السيارات».",
	"SHORTAGE_RESOLVE":  "حل نقص الجرد خلال يومين وأشّره «انحل».",
}

func ruleTitle(rule string) string {
	if t, ok := ruleTitles[rule]; ok {
		return t
	}
	return chainStationTitle(rule)
}

// MonthRange حدود الشهر بتوقيت بغداد. month = «2026-10» أو فارغ للحالي.
// (دازاي 11-27) فترة التقييم = شهر الشركة (٢٦ ← ٢٥)، نفس الفلوس وساعات البيت والتصفير.
func MonthRange(month string, now time.Time) (string, time.Time, time.Time) {
	if from, to, ok := timeutil.PeriodStart(month); ok {
		return month, from, to
	}
	key := timeutil.PeriodOf(now)
	from, to, _ := timeutil.PeriodStart(key)
	return key, from, to
}

// boardTTL (11-12 «النظام بطيء»): لوحة الترتيب (والأقران) تنحسب للشركة كلها مرتين (الشهر والي
// قبله) — هسه تنحفظ دقيقتين. تنمسح أول ما ينحسب شي جديد (Run/تقييم/إلغاء نقطة).
const boardTTL = 2 * time.Minute

// InvalidateBoard يمسح لوحات الترتيب والوقائع المحفوظة.
func InvalidateBoard() { scoreGen.Add(1) }

// Board لوحة الشهر. ⚠️ النتيجة محفوظة ومشتركة بين الطلبات — لا تغيّرها، انسخها أول.
func (s *MatrixScoreService) Board(month string) (*StaffScoreBoard, error) {
	key, _, _ := MonthRange(month, time.Now())
	return s.boards.get(key, func() (*StaffScoreBoard, bool, error) {
		b, err := s.board(month)
		return b, err == nil, err
	})
}

func (s *MatrixScoreService) board(month string) (*StaffScoreBoard, error) {
	key, from, to := MonthRange(month, time.Now())
	people, err := s.repo.Scorables()
	if err != nil {
		return nil, err
	}
	cur, err := s.compute(people, from, to)
	if err != nil {
		return nil, err
	}
	s.applyRoleViews(cur, people, from, to)
	prevBy := map[string]*float64{}
	sum, n := map[string]float64{}, map[string]int{}
	for k := 1; k <= 3; k++ {
		prev, _ := s.compute(people, from.AddDate(0, -k, 0), from.AddDate(0, -k+1, 0))
		for _, p := range prev {
			if k == 1 {
				prevBy[p.ID] = p.Final
			}
			if p.Final != nil {
				sum[p.ID] += *p.Final
				n[p.ID]++
			}
		}
	}
	for i := range cur {
		cur[i].PrevFinal = prevBy[cur[i].ID]
		applyTrend(&cur[i], sum[cur[i].ID], n[cur[i].ID])
	}
	sort.SliceStable(cur, func(i, j int) bool {
		a, b := cur[i].Final, cur[j].Final
		if a == nil || b == nil {
			return a != nil
		}
		return *a > *b
	})
	return &StaffScoreBoard{Month: key, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02"),
		On: s.On(), Staff: cur, Insights: boardInsights(cur)}, nil
}

// ErrNotScorable الموظف مو من الي ينقيّمون — غير فشل الحساب.
var ErrNotScorable = errors.New("هذا الموظف لا يُقيَّم (المالك ومدير النظام مستثنيان)")

func (s *MatrixScoreService) Detail(employeeID, month string) (*StaffScoreDetail, error) {
	return s.DetailView(employeeID, month, "")
}

// DetailView (دازاي 11-16) تقييم موظف تغيّر دوره بالشهر: view «prev» = تقييمه بدوره القديم
// (من أول الشهر لحد التغيير)، وغيره = بدوره الحالي (من التغيير). بلا تغيير = الشهر كله.
func (s *MatrixScoreService) DetailView(employeeID, month, view string) (*StaffScoreDetail, error) {
	return s.detail(employeeID, month, view, true)
}

// DetailNoTrend نفس DetailView بلا حساب آخر ٣ أشهر — لتصنيف المدراء الي يحتاج النهائي وبنوده بس.
func (s *MatrixScoreService) DetailNoTrend(employeeID, month, view string) (*StaffScoreDetail, error) {
	return s.detail(employeeID, month, view, false)
}

func (s *MatrixScoreService) detail(employeeID, month, view string, trend bool) (*StaffScoreDetail, error) {
	key, from, to := MonthRange(month, time.Now())
	people, err := s.repo.Scorables()
	if err != nil {
		return nil, err
	}
	var one []repository.Scorable
	for _, p := range people {
		if p.ID == employeeID {
			one = append(one, p)
		}
	}
	if len(one) == 0 {
		return nil, ErrNotScorable
	}
	views := RoleViews(one[0], from, to)
	chosen := ""
	if len(views) > 0 {
		v := views[len(views)-1] // الحالي
		if view == "prev" {
			v = views[0]
		}
		chosen = v.Key
		one[0].Role, one[0].IsLeader = v.Role, v.IsLeader
		from, to = v.From, v.To
	}
	rows, err := s.compute(one, from, to)
	if err != nil {
		return nil, err
	}
	pts, err := s.repo.Scores(from, to, employeeID)
	if err != nil {
		return nil, err
	}
	hum, err := s.repo.Human(from, to, employeeID)
	if err != nil {
		return nil, err
	}
	rows[0].RoleViews, rows[0].RoleView = views, chosen
	// (دازاي 11-21 — المتنبي) التحسّن: لموظف واحد رخيص — آخر ٣ أشهر قبل الشهر
	if _, mFrom, _ := MonthRange(month, time.Now()); trend && (chosen == "" || view != "prev") {
		sum, n := 0.0, 0
		for k := 1; k <= 3; k++ {
			if prev, err := s.compute(one, mFrom.AddDate(0, -k, 0), mFrom.AddDate(0, -k+1, 0)); err == nil && len(prev) == 1 && prev[0].Final != nil {
				if k == 1 {
					rows[0].PrevFinal = prev[0].Final
				}
				sum += *prev[0].Final
				n++
			}
		}
		applyTrend(&rows[0], sum, n)
	}
	return &StaffScoreDetail{StaffScore: rows[0], Month: key, Points: pts, Human: hum}, nil
}

func (s *MatrixScoreService) compute(people []repository.Scorable, from, to time.Time) ([]StaffScore, error) {
	// (11-12 «النظام بطيء»): لموظف واحد نجيب نقاطه هو بس — قبل چانت بطاقة «تقييمي» تسحب نقاط
	// الشركة كلها للشهر بكل فتحة صفحة وتفلتر بالأخير. النتيجة نفسها لأن كل موظف ينحسب لحاله.
	emp := ""
	if len(people) == 1 {
		emp = people[0].ID
	}
	pts, err := s.repo.Scores(from, to, emp)
	if err != nil {
		return nil, err
	}
	hum, err := s.repo.Human(from, to, emp)
	if err != nil {
		return nil, err
	}
	rel, _ := s.repo.ReliabilityFacts(from, to, emp)
	rows := BuildScores(people, pts, hum, rel)
	// (11-19 «الصفحة تضل تحمل») الاستعلامات الثقيلة بس إذا بالناس أحد يحتاجها
	needLeader, needCoord := false, false
	for _, p := range people {
		switch ScoreGroup(p) {
		case GroupLeaders:
			needLeader = true
		case GroupCoordinator, GroupSales:
			needCoord = true
		}
	}
	var jobs []repository.LeaderJob
	var expected map[string]float64
	if needLeader {
		jobs, _ = s.repo.LeaderJobs(from, to, emp)
		expected, _ = s.repo.ExpectedMinutes()
	}
	var coord map[string]repository.CoordFact
	if needCoord {
		var err error
		coord, err = s.repo.CoordFacts(from, to, from.In(baghdad).Format("2006-01"), planItemScoreSQL, emp)
		errlog.Err(err)
	}
	var money map[string]MoneyFact
	if moneyFactsLoader != nil {
		money = moneyFactsLoader(from, to)
	}
	var timeUse map[string]MoneyFact
	if timeUseLoader != nil {
		timeUse = timeUseLoader(from, to)
	}
	applyRoleScoresR(rows, hum, LeaderTimes(jobs, expected), money, timeUse, scoreRulesFor(ScoreEvidenceStart, from, time.Now()), coord)
	if rev, err := s.repo.Revenue(from, to, emp); err == nil {
		sal, _ := s.repo.Salaries(emp)
		ApplyRevenue(rows, rev, sal, from, to, time.Now())
	} else {
		errlog.Err(err)
	}
	ids := make([]string, 0, len(people))
	for _, p := range people {
		ids = append(ids, p.ID)
	}
	if disc, err := Disciplines(s.repo.DB(), ids, from, to, time.Now()); err == nil {
		applyDiscipline(rows, disc)
	} else {
		errlog.Err(err)
	}
	return rows, nil
}

// BuildScores يجمع النقاط والتقييمات لكل موظف (منفصلة حتى تنفحص).
// reliabilityOnlyRules قواعد تدخل بالاعتمادية بس (حضور، جرد) — ما تنزّل التقييم.
var reliabilityOnlyRules = map[string]bool{"ATTENDANCE": true, "INVENTORY": true}

func BuildScores(people []repository.Scorable, pts []repository.MatrixScoreRow, hum []repository.HumanRow, rel map[string]repository.ReliabilityFact) []StaffScore {
	groupOf := map[string]string{}
	aiOnly := map[string]bool{}
	for _, p := range people {
		groupOf[p.ID] = ScoreGroup(p)
		aiOnly[p.ID] = p.AIOnly
	}
	type acc struct {
		earned, max int
		loss        map[string]*RuleLoss
		src         map[string][2]int
		rules       map[string][2]int
		hSum, hN    int
		extra       map[string]string // مصدر ← اسمه، الشغل الإضافي الي انسوّى زين
		extraBad    map[string]bool
	}
	by := map[string]*acc{}
	get := func(id string) *acc {
		if by[id] == nil {
			by[id] = &acc{loss: map[string]*RuleLoss{}, src: map[string][2]int{}, rules: map[string][2]int{}, extra: map[string]string{}, extraBad: map[string]bool{}}
		}
		return by[id]
	}
	flexible := map[string]bool{}
	for _, p := range people {
		flexible[p.ID] = p.Flexible
	}
	for _, p := range pts {
		if p.CancelledAt != nil {
			continue
		}
		// (دازاي 11-19) الدوام المرن: «ما سجّل حضور» القديمة ما تنحسب غياب
		if p.Rule == "ATTENDANCE" && p.Points == 0 && flexible[p.EmployeeID] {
			continue
		}
		if !RuleFitsGroup(p.Rule, groupOf[p.EmployeeID]) {
			// شغل إضافي: ينحسب حجزاً/مشروعاً واحداً، ويعدّ إذا كل خطواته الي سوّاها مو صفر.
			a := get(p.EmployeeID)
			key := p.Source + ":" + p.SourceID
			if p.Source == "PROJECT" {
				if i := strings.Index(p.SourceID, "@"); i > 0 {
					key = "PROJECT:" + p.SourceID[:i]
				}
			}
			if p.Points == 0 {
				a.extraBad[key] = true
			}
			label := key
			if p.SourceLabel != nil {
				label = *p.SourceLabel
			}
			a.extra[key] = label
			continue
		}
		a := get(p.EmployeeID)
		rv := a.rules[p.Rule]
		a.rules[p.Rule] = [2]int{rv[0] + p.Points, rv[1] + p.MaxPoints}
		// قرار (ع) 10-06: الاعتمادية رقم منفصل — الحضور والجرد يدخلون بيها بس، مو بالتقييم.
		if reliabilityOnlyRules[p.Rule] {
			continue
		}
		a.earned += p.Points
		a.max += p.MaxPoints
		v := a.src[p.Source]
		a.src[p.Source] = [2]int{v[0] + p.Points, v[1] + p.MaxPoints}
		if lost := p.MaxPoints - p.Points; lost > 0 {
			l := a.loss[p.Rule]
			if l == nil {
				l = &RuleLoss{Rule: p.Rule, Title: ruleTitle(p.Rule), Advice: ruleAdvice[p.Rule]}
				a.loss[p.Rule] = l
			}
			l.Lost += lost
			l.Count++
		}
	}
	for _, h := range hum {
		// قرار (ع) 10-06: كل مجموعة ينحسبلها بس مقيّميها المسموحين.
		// (دازاي 11-16) تقييمه من ماتركس بس — ولا تقييم بشري ينحسب، حتى القديم.
		if aiOnly[h.RateeID] {
			continue
		}
		if g, ok := groupOf[h.RateeID]; ok && !groupRaterStages[g][h.Stage] {
			continue
		}
		a := get(h.RateeID)
		a.hSum += h.Score
		a.hN++
	}
	out := make([]StaffScore, 0, len(people))
	for _, p := range people {
		a := get(p.ID)
		g := groupOf[p.ID]
		s := StaffScore{ID: p.ID, Name: p.Name, Role: p.Role, Earned: a.earned, Max: a.max, HumanCount: a.hN,
			TopLosses: []RuleLoss{}, BySource: a.src, Group: g, GroupLabel: ScoreGroupLabels[g], AIOnly: p.AIOnly}
		for r := range a.rules {
			if !genericRules[r] {
				s.RoleWork = true
				break
			}
		}
		s.ruleTotals = a.rules
		s.RelParts, s.Reliability = BuildReliability(a.rules, rel[p.ID], g)
		s.Skills, s.HasLicense, s.IsLeader = rel[p.ID].Skills, rel[p.ID].HasLicense, p.IsLeader
		if a.max > 0 {
			v := float64(a.earned) * 100 / float64(a.max)
			s.MatrixPct = &v
		}
		if a.hN > 0 {
			avg := float64(a.hSum) / float64(a.hN)
			pct := avg * 20
			s.HumanAvg, s.HumanPct = &avg, &pct
		}
		mp, hp := 0.0, 0.0
		if s.MatrixPct != nil {
			mp = *s.MatrixPct
		}
		if s.HumanPct != nil {
			hp = *s.HumanPct
		}
		if f, ok := FinalScore(mp, s.MatrixPct != nil, hp, s.HumanPct != nil); ok {
			s.Final = &f
		}
		s.ExtraList = []string{}
		for k, label := range a.extra {
			if !a.extraBad[k] {
				s.ExtraJobs++
				s.ExtraList = append(s.ExtraList, label)
			}
		}
		sort.Strings(s.ExtraList)
		if s.ExtraJobs > 0 && s.Final != nil {
			s.ExtraBonus = math.Min(float64(s.ExtraJobs)*ExtraBonusPer, ExtraBonusMax)
			f := math.Min(100, *s.Final+s.ExtraBonus)
			s.Final = &f
		}
		s.NoHuman = s.MatrixPct != nil && s.HumanPct == nil
		for _, l := range a.loss {
			s.TopLosses = append(s.TopLosses, *l)
		}
		sort.Slice(s.TopLosses, func(i, j int) bool { return s.TopLosses[i].Lost > s.TopLosses[j].Lost })
		if len(s.TopLosses) > 3 {
			s.TopLosses = s.TopLosses[:3]
		}
		out = append(out, s)
	}
	return out
}

// applyTrend معدّل الأشهر السابقة (لحد ٣) والفرق عنه.
func applyTrend(s *StaffScore, sum float64, n int) {
	if n == 0 || s.Final == nil {
		return
	}
	avg := sum / float64(n)
	t := *s.Final - avg
	s.Avg3, s.Trend = &avg, &t
}

// TopImprover أكثر واحد صعد عن معدّله (٥ نقاط فما فوق)، ويا الفرق.
func TopImprover(rows []StaffScore) (string, float64) {
	name, best := "", 4.99
	for _, r := range rows {
		if r.Trend != nil && *r.Trend > best {
			name, best = r.Name, *r.Trend
		}
	}
	return name, best
}

func boardInsights(rows []StaffScore) []string {
	out := []string{}
	if name, d := TopImprover(rows); name != "" {
		out = append(out, fmt.Sprintf("📈 أكثر واحد تحسّن هالشهر: %s (+%.0f عن معدّله بآخر ٣ أشهر).", name, d))
	}
	scored := 0
	var low, pending, noWork []string
	for _, r := range rows {
		if r.Final == nil {
			continue
		}
		if !r.RoleWork {
			noWork = append(noWork, r.Name+" ("+r.GroupLabel+")")
		}
		scored++
		// رقم ماتركس لحاله ناقص — ما يتسمّى «تحت ٦٠٪» قبل ما يقيّمه إنسان.
		if r.NoHuman {
			pending = append(pending, r.Name)
			continue
		}
		if *r.Final < 60 {
			low = append(low, r.Name)
		}
	}
	if scored == 0 {
		return []string{"بعد ماكو نقاط هالشهر. أول ما يشتغل التقييم، ماتركس يحسب كل حجز ويوم دوام ومشروع."}
	}
	out = append(out, fmt.Sprintf("انحسب تقييم %d موظف هالشهر.", scored))
	if len(low) > 0 {
		more := ""
		if len(low) > 4 {
			more = fmt.Sprintf(" و%d غيرهم", len(low)-4)
			low = low[:4]
		}
		out = append(out, "تحت ٦٠٪: "+strings.Join(low, "، ")+more+".")
	}
	if len(pending) > 0 {
		more := ""
		if len(pending) > 4 {
			more = fmt.Sprintf(" و%d غيرهم", len(pending)-4)
			pending = pending[:4]
		}
		out = append(out, "بانتظار تقييم بشري (رقمهم من ماتركس بس): "+strings.Join(pending, "، ")+more+".")
	}
	if len(noWork) > 0 {
		more := ""
		if len(noWork) > 4 {
			more = fmt.Sprintf(" و%d غيرهم", len(noWork)-4)
			noWork = noWork[:4]
		}
		out = append(out, "⚠️ تقييم مو كامل: "+strings.Join(noWork, "، ")+more+" — نقاطهم بس من الدوام والتقارير والمهام، ماتركس ما لگى شغل محسوب من دورهم نفسه هالشهر. راجع إذا شغلهم يتسجّل بالنظام.")
	}
	return out
}

// ═══ تقييمات البشر بمحطاتها ═══

var ratingStages = map[string][]string{
	"COORD_LEADER": {"LEADER"},                // الإداري يقيّم الليدر لمن يرجع
	"AUDIT":        {"LEADER", "COORDINATOR"}, // المراقب لمن يدقق الحجز
	"QUALITY_CALL": {"LEADER", "COORDINATOR"}, // الجودة بعد الاتصال بالزبون
}

// PeriodKey فترة التقييم الدوري: نص الشهر («2026-10-A» أو «-B»).
func PeriodKey(now time.Time) string {
	t := now.In(debriefLoc)
	half := "A"
	if t.Day() > 15 {
		half = "B"
	}
	return t.Format("2006-01") + "-" + half
}

func validScore(score int) error {
	if score < 1 || score > 5 {
		return errors.New("التقييم من ١ لـ٥")
	}
	return nil
}

// RateOnBooking تقييم بمحطة حجز — الطرف لازم يكون فعلاً ليدر/إداري الحجز.
func (s *MatrixScoreService) RateOnBooking(stage, raterID, bookingID, rateeID string, score int, note *string) error {
	defer InvalidateBoard()
	roles, ok := ratingStages[stage]
	if !ok {
		return errors.New("محطة تقييم غير معروفة")
	}
	if err := validScore(score); err != nil {
		return err
	}
	if rateeID == raterID {
		return errors.New("ما تقدر تقيّم نفسك")
	}
	// نفس شروط الطوابير: الحجز خالص، والإداري يقيّم بس ليدر حجز هو ثبّته أو سجّله.
	done, handled, err := s.repo.BookingRateState(bookingID, raterID)
	if err != nil {
		return errors.New("الحجز غير موجود")
	}
	if !done {
		return errors.New("الحجز بعده ما خلص — التقييم بعد الإنجاز")
	}
	if stage == "COORD_LEADER" && !handled {
		return errors.New("تقيّم فقط ليدرية الحجوزات التي ثبّتّها أو سجّلتها أنت")
	}
	parties, err := s.repo.BookingParties(bookingID)
	if err != nil {
		return err
	}
	for _, p := range parties {
		if p.RateeID != rateeID {
			continue
		}
		for _, r := range roles {
			if p.Role == r {
				return s.repo.SaveRating(repository.StaffRatingInput{RaterID: raterID, RateeID: rateeID, Stage: stage,
					BookingID: bookingID, Score: score, Note: note})
			}
		}
	}
	return errors.New("هذا الموظف ليس طرفاً في هذا الحجز في هذه المحطة")
}

// RatePeriodic المراقب يقيّم المكاتب (المحاسب، المصممة، التقنيين…) كل نص شهر.
func (s *MatrixScoreService) RatePeriodic(raterID, raterRole, rateeID string, score int, note *string) error {
	defer InvalidateBoard()
	if err := validScore(score); err != nil {
		return err
	}
	if rateeID == raterID {
		return errors.New("ما تقدر تقيّم نفسك")
	}
	people, err := s.repo.Scorables()
	if err != nil {
		return err
	}
	for _, p := range people {
		if p.ID == rateeID {
			if p.AIOnly {
				return repository.ErrAIOnlyRatee
			}
			stage := periodicStage(raterRole)
			if !periodicAllowed(stage, p) {
				return errors.New("هذا الموظف يقيّمه غيرك (حسب مجموعته)")
			}
			return s.repo.SaveRating(repository.StaffRatingInput{RaterID: raterID, RateeID: rateeID, Stage: stage,
				Period: PeriodKey(time.Now()), Score: score, Note: note})
		}
	}
	return errors.New("هذا الموظف لا يُقيَّم")
}

type BookingRatingState struct {
	Parties []repository.PendingStaffRating `json:"parties"`
	Mine    map[string]int                  `json:"mine"`
}

func (s *MatrixScoreService) BookingRatings(stage, raterID, bookingID string) (*BookingRatingState, error) {
	roles := ratingStages[stage]
	all, err := s.repo.BookingParties(bookingID)
	if err != nil {
		return nil, err
	}
	out := &BookingRatingState{Parties: []repository.PendingStaffRating{}}
	for _, p := range all {
		for _, r := range roles {
			if p.Role == r && p.RateeID != raterID {
				out.Parties = append(out.Parties, p)
			}
		}
	}
	out.Mine, err = s.repo.RatedOn(raterID, bookingID, stage)
	return out, err
}

type PeriodicState struct {
	Period string                `json:"period"`
	People []repository.Scorable `json:"people"`
	Mine   map[string]int        `json:"mine"`
}

func (s *MatrixScoreService) Periodic(raterID, raterRole string) (*PeriodicState, error) {
	people, err := s.repo.Scorables()
	if err != nil {
		return nil, err
	}
	out := &PeriodicState{Period: PeriodKey(time.Now()), People: []repository.Scorable{}}
	stage := periodicStage(raterRole)
	for _, p := range people {
		if p.ID != raterID && periodicAllowed(stage, p) {
			out.People = append(out.People, p)
		}
	}
	out.Mine, err = s.repo.StageRated(raterID, stage, out.Period)
	return out, err
}

// scoreRatingDuty (11-02 — ٩.٢) كل يوم فات المقيّم بيه تقييم: عوّض = ١، ما عوّض = ٠ (من ٢).
func (s *MatrixScoreService) scoreRatingDuty(now time.Time, add func(repository.MatrixScoreRow)) {
	rows, err := s.repo.Negligence(now.AddDate(0, 0, -scoreLookbackDays))
	if err != nil {
		return
	}
	for _, n := range rows {
		label := "واجب تقييم " + n.Day
		pts, why := 0, label+": ما عوّض التقييمات الفايتة. "+n.Detail
		if n.CompensatedAt != nil {
			pts, why = 1, label+": عوّض متأخر. "+n.Detail
		}
		add(repository.MatrixScoreRow{EmployeeID: n.EmployeeID, Source: "DUTY", SourceID: n.ID, SourceLabel: &label,
			Rule: "RATING_DUTY", Points: pts, MaxPoints: 2, At: n.CreatedAt, Reason: why})
	}
}

// scoreDailyReportWriting (دازاي 11-15): مطفي — كتابة التقرير ما تنقيّم، بس محتواه.
const scoreDailyReportWriting = false

// scoreReportMatch (11-02 — ٩.٤) تقرير الإنجاز مقابل الشغل المسجّل: مطابق/مبرّر = ٢، جزئي = ١، بلا أثر = ٠.
func (s *MatrixScoreService) scoreReportMatch(now time.Time, add func(repository.MatrixScoreRow)) {
	rows, err := s.repo.ReportMatches(now.AddDate(0, 0, -scoreLookbackDays))
	if err != nil {
		return
	}
	for _, m := range rows {
		label := "تقرير إنجاز " + m.Day
		pts := map[string]int{"MATCH": 2, "PARTIAL": 1}[m.Status]
		why := label + ": " + m.Note
		switch {
		case m.Verdict != nil && *m.Verdict == "JUSTIFIED":
			pts, why = 2, why+" (المراقب: مبرّر)"
		case m.Verdict != nil && *m.Verdict == "UNJUSTIFIED":
			pts, why = 0, why+" (المراقب: مو مبرّر)"
		case m.Status == "NO_TRACE":
			// (٩.٦) موظف المكتب شغله ورق ومكالمات ما تتسجّل — «بلا أثر» وحده مو دليل.
			// ما ينحسب لحد ما المراقب يحكم (الإشعار يوصله).
			continue
		}
		add(repository.MatrixScoreRow{EmployeeID: m.EmployeeID, Source: "REPORT", SourceID: m.ID, SourceLabel: &label,
			Rule: "REPORT_MATCH", Points: pts, MaxPoints: 2, At: m.CreatedAt, Reason: why})
	}
}

// scoreDesign (ل) 11-12 دازاي: «المصمم چان يتحاسب على عدد الحجوزات — كل واحد يتقيّم حسب شغله».
// شغل المصمم الحقيقي = أقسام صيت التصاميم الموكّلة إله بموعد: سلّمها للمراجعة بموعدها = ٢،
// متأخر = ١، فات الموعد وما سلّم = ٠، ورجعت من المراجعة للتعديل = ١ («بيها غلط»).
func (s *MatrixScoreService) scoreDesign(now time.Time, add func(repository.MatrixScoreRow)) {
	rows, err := s.repo.DesignSectionsDue(now.AddDate(0, 0, -scoreLookbackDays), now)
	if err != nil {
		return
	}
	for _, r := range rows {
		pts, why, ok := DesignSectionPoints(r.Status, r.DueEnd, r.SubmittedAt, now)
		if !ok {
			continue
		}
		label := "تصميم «" + r.SetTitle + " · " + r.Discipline + "»"
		add(repository.MatrixScoreRow{EmployeeID: r.AssigneeID, Source: "DESIGN", SourceID: r.ID, SourceLabel: &label,
			Rule: "DESIGN_SECTION", Points: pts, MaxPoints: 2, At: r.DueEnd, Reason: label + ": " + why})
	}
}

// DesignSectionPoints نقاط قسم تصميم. dueEnd = نهاية يوم الموعد (بغداد). ok=false = بعد ما ينحكم.
func DesignSectionPoints(status string, dueEnd time.Time, submitted *time.Time, now time.Time) (int, string, bool) {
	switch {
	case status == "RETURNED":
		return 1, "رجع من المراجعة للتعديل.", true
	case submitted != nil && !submitted.After(dueEnd):
		return 2, "سلّمه للمراجعة بموعده.", true
	case submitted != nil:
		return 1, "سلّمه بس بعد الموعد.", true
	case now.After(dueEnd):
		return 0, "فات موعده وما تسلّم.", true
	}
	return 0, "", false
}

// RoleView فترة دور واحد بالشهر (دازاي 11-16).
type RoleView struct {
	Key      string    `json:"key"` // prev | current
	Role     string    `json:"role"`
	IsLeader bool      `json:"isLeader"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
}

// RoleViews فترتين إذا الدور تغيّر بنص [from,to): القديم لحد التغيير، والحالي من بعده.
// بلا تغيير بالفترة = فاضية (التقييم عادي على الشهر كله).
func RoleViews(p repository.Scorable, from, to time.Time) []RoleView {
	if p.RoleChangedAt == nil || p.PrevRole == nil || *p.PrevRole == "" {
		return nil
	}
	at := *p.RoleChangedAt
	if !at.After(from) || !at.Before(to) {
		return nil
	}
	prevLeader := p.PrevIsLeader != nil && *p.PrevIsLeader
	return []RoleView{
		{Key: "prev", Role: *p.PrevRole, IsLeader: prevLeader, From: from, To: at},
		{Key: "current", Role: p.Role, IsLeader: p.IsLeader, From: at, To: to},
	}
}

// applyRoleViews بلوحة التقييم: الي تغيّر دوره هالشهر ينحسب بدوره الحالي من يوم التغيير بس —
// شغل دوره القديم ما ينحسب عليه (ويبقى ينشاف من صفحته بزر «دوره القديم»).
func (s *MatrixScoreService) applyRoleViews(rows []StaffScore, people []repository.Scorable, from, to time.Time) {
	idx := map[string]int{}
	for i, r := range rows {
		idx[r.ID] = i
	}
	for _, p := range people {
		views := RoleViews(p, from, to)
		i, ok := idx[p.ID]
		if len(views) == 0 || !ok {
			continue
		}
		cur := views[len(views)-1]
		one := p
		one.Role, one.IsLeader = cur.Role, cur.IsLeader
		got, err := s.compute([]repository.Scorable{one}, cur.From, cur.To)
		if err != nil || len(got) == 0 {
			errlog.Err(err)
			continue
		}
		got[0].RoleViews, got[0].RoleView = views, cur.Key
		rows[i] = got[0]
	}
}
