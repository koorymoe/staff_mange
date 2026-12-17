package handler

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/service"
)

// ═══ 🧭 أقسام ماتركس (ع 12-17) ═══
// «القائمة الجانبية من اضغط عليهن يرجعني للنظام… اريد من اضغط عليهن يطلعلي تفاصيل لكل وحده منهن
// خاصة بماتركس»: كل بند بقائمة ماتركس اليمنى يفتح قسم **داخل** ماتركس — أرقام حيّة، وقائمة حيّة
// (كل سطر يسأل ماتركس عنه)، وأسئلة جاهزة للقسم.
//
// 🔐 القسم يطلع بس إذا ماتركس نفسه يگدر يجاوب عنه لهالشخص (نفس خريطة الأدوات MatrixToolFilter)،
// والقائمة بنفس نطاق الشاشة بالنظام: الموظف يشوف مشاريعه هو، والمالك والمدير الكل.
// 🔐 أسئلة الأسطر ما بيها اسم زبون أبداً (الاسم يروح للذكاء الخارجي) — كود الحجز أو المشروع بس.
// أسماء الموظفين ينخفون بقناع ماتركس قبل ما يطلعون.

type homeArea struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Sub   string `json:"sub"`
	Icon  string `json:"icon"`
}

// areaItem سطر بالقائمة الحيّة. Ask = سؤال ماتركس عنه (فاضي = سطر للعرض بس).
type areaItem struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	Badge string `json:"badge,omitempty"`
	Tone  string `json:"tone,omitempty"` // red | amber | green | blue | violet
	Ask   string `json:"ask,omitempty"`
}

type areaCtx struct {
	me  string
	top bool
	can func(...string) bool
	has func(string) bool
}

type areaDef struct {
	homeArea
	need []string // فارغ = للكل
	// perms صلاحيات المجال (وحدة منها تكفي) — للقسم الي ماله أداة بالخريطة (التصميم يقرا بـquery_data
	// المحصور بجداوله). المالك والمدير يعبرون.
	perms   []string
	actions []homeActionDef
	build   func(h *MatrixChatHandler, c areaCtx) (tiles []homeTile, items []areaItem, listTitle string)
}

func act(key, title, sub, icon, prompt string, need ...string) homeActionDef {
	return homeActionDef{homeAction: homeAction{Key: key, Title: title, Sub: sub, Icon: icon, Prompt: prompt}, need: need}
}

// matrixAreas بترتيب القائمة. «الرئيسية» = الواجهة الأولى (مو هنا).
var matrixAreas = []areaDef{
	{homeArea: homeArea{Key: "projects", Title: "المشاريع", Sub: "حالة المشاريع وتقدّمها، والمتأخر منها ولماذا", Icon: "layers"},
		need: []string{"project_delays"},
		actions: []homeActionDef{
			act("p_late", "المتأخر والمتوقف", "السبب والمسؤول والحل", "trend", "ما المشاريع المتأخرة أو المتوقفة الآن؟ ولماذا، ومن المسؤول، وما الخطوة التالية لكل منها؟"),
			act("p_all", "حالة كل المشاريع", "جدول بالمرحلة والمدة", "layers", "اعرض حالة المشاريع المفتوحة في جدول: المرحلة، وعدد الأيام فيها، والمسؤول، والخطوة التالية."),
			act("p_people", "المسؤولون عن المشاريع", "من يحتاج دعماً", "users", "من المسؤولون عن المشاريع، وكم مشروعاً مفتوحاً ومتأخراً لدى كل منهم؟ ومن يحتاج دعماً؟"),
			act("p_due", "قرب التسليم", "ما يقترب موعده أو فات", "calendar", "ما المشاريع التي يقترب موعد تسليمها أو فات؟ وهل هي جاهزة، وما الذي ينقصها؟"),
		},
		build: (*MatrixChatHandler).areaProjects},
	// (ع 12-17) «مصمم اريده يستخدمه بلتصميم» — يطلع بس للمالك والمدير وأصحاب صلاحيات التصميم.
	{homeArea: homeArea{Key: "design", Title: "التصميم", Sub: "أقسام التصاميم ومواعيدها وما ينتظر المراجعة", Icon: "pen"},
		need:  []string{"query_data"},
		perms: []string{"unit_design", "design_gallery", "design_forms"},
		actions: []homeActionDef{
			act("d_mine", "أقسامي المفتوحة", "مرتّبة حسب الموعد", "list", "ما أقسام التصميم المسندة إليّ وغير المعتمدة؟ رتّبها حسب الموعد، وما المطلوب في كل منها؟"),
			act("d_late", "المتأخر في التصميم", "السبب والخطوة التالية", "trend", "ما أقسام التصميم المتأخرة عن موعدها؟ ومن المسؤول عن كل منها، وما الخطوة التالية؟"),
			act("d_review", "بانتظار المراجعة", "ما رُفع ولم يُعتمد بعد", "check", "ما التصاميم المرفوعة للمراجعة وتنتظر الاعتماد؟ ومنذ متى؟"),
			act("d_tools", "أدوات التصميم", "الأداة المناسبة لكل تخصص", "compass", "ما أدوات التصميم المعتمدة لكل تخصص؟ ومتى أستخدم كل أداة؟"),
		},
		build: (*MatrixChatHandler).areaDesign},
	{homeArea: homeArea{Key: "tasks", Title: "المهام", Sub: "مهامك المفتوحة وما وجّهته لغيرك", Icon: "tasks"},
		actions: []homeActionDef{
			act("t_mine", "مهامي المفتوحة", "مرتّبة حسب الموعد", "list", "ما مهامي المفتوحة؟ رتّبها حسب الموعد والأولوية."),
			act("t_late", "خطة اليوم", "ترتيب العمل على المتأخر", "trend", "ما مهامي المتأخرة؟ اقترح ترتيب العمل عليها اليوم مع سبب الترتيب."),
			act("t_given", "ما وجّهته لغيري", "من تأخر في التنفيذ", "send", "ما المهام التي وجّهتها لغيري وما زالت مفتوحة؟ ومن تأخر فيها؟"),
			{homeAction: homeAction{Key: "t_assign", Title: "توجيه مهمة", Sub: "مهمة لموظف ضمن نطاقك", Icon: "send", Fill: true,
				Prompt: "وجّه مهمة إلى (الموظف): (المطلوب)، وموعدها بعد (عدد الأيام)."}, need: []string{"assign_task"}},
		},
		build: (*MatrixChatHandler).areaTasks},
	{homeArea: homeArea{Key: "staff", Title: "الموظفون", Sub: "الحضور والأداء ومن يحتاج متابعة", Icon: "users"},
		need: []string{"attendance_today", "staff_scores", "team_performance"},
		actions: []homeActionDef{
			act("s_today", "حضور اليوم", "الحاضر والغائب والمتأخر", "users", "ما وضع الدوام اليوم؟ من الحاضر ومن الغائب أو المتأخر، وهل يؤثر ذلك على عمل اليوم؟", "attendance_today"),
			act("s_follow", "من يحتاج متابعة", "بالأرقام ولماذا", "alert", "من الموظف الذي يحتاج متابعة هذا الأسبوع ولماذا؟ بالأرقام.", "staff_scores", "employee_signals", "team_performance"),
			act("s_teams", "أداء الفرق", "هذا الأسبوع مقابل السابق", "chart", "حلّل أداء الفرق في آخر ٧ أيام مقابل الأيام السبعة التي قبلها: أين التحسن، وأين الخلل، وما السبب بالأرقام.", "team_performance"),
			act("s_scores", "التقييمات", "من تحسّن ومن تراجع", "sparkle", "اعرض ترتيب تقييمات الموظفين هذا الشهر، ومن تحسّن ومن تراجع، ولماذا.", "staff_scores"),
		},
		build: (*MatrixChatHandler).areaStaff},
	{homeArea: homeArea{Key: "bookings", Title: "الحجوزات", Sub: "حجوزات اليوم والغد والمتأخر منها", Icon: "calendar"},
		need: []string{"late_bookings"},
		actions: []homeActionDef{
			act("b_late", "الحجوزات المتأخرة", "السبب والخطوة التالية", "trend", "ما الحجوزات المتأخرة الآن ولماذا، وماذا أفعل في كل منها؟"),
			act("b_today", "حجوزات اليوم", "المثبّت والناقص كادر", "calendar", "ما حجوزات اليوم؟ المثبّت منها وما ينقصه كادر والمتأخر."),
			act("b_field", "الميدان الآن", "من وصل ومن تأخر", "pin", "ما وضع الميدان الآن؟ من وصل إلى الموقع، ومن تأخر في الطريق أو في العمل، وأين يجب أن نطلب صور العمل.", "field_timing"),
			act("b_coord", "تنسيق الغد", "اقتراح تكليف الكوادر", "route", "راجع حجوزات الغد المثبّتة التي ليس لها كادر، واقترح تكليفاً لكل منها في جدول. لا تنفّذ قبل موافقتي.", "booking_coordinate"),
		},
		build: (*MatrixChatHandler).areaBookings},
	{homeArea: homeArea{Key: "quality", Title: "الشكاوى والجودة", Sub: "الشكاوى المفتوحة والتزامات الزبائن", Icon: "shield"},
		need: []string{"sla_board", "customer_profile"},
		actions: []homeActionDef{
			act("q_open", "الشكاوى المفتوحة", "الأقدم ومن يتابعها", "headset", "ما الشكاوى المفتوحة الآن؟ وأيها الأقدم، ومن المسؤول عن متابعتها؟"),
			act("q_sla", "التزامات الزبائن", "ما اقترب موعده أو فات", "alert", "ما الحجوزات التي اقترب أو فات موعد الالتزام فيها مع الزبون؟", "sla_board"),
			act("q_repeat", "أكثر مشكلة تتكرر", "السبب والحل", "trend", "ما أكثر مشكلة تتكرر في الشكاوى هذا الشهر؟ وما سببها وحلّها؟"),
			act("q_rating", "تقييم الخدمة", "هذا الشهر مقابل الماضي", "sparkle", "ما تقييم الزبائن للخدمة هذا الشهر مقارنة بالشهر الماضي؟ وما الذي أثّر فيه؟"),
		},
		build: (*MatrixChatHandler).areaQuality},
	{homeArea: homeArea{Key: "reports", Title: "التقارير", Sub: "تقارير جاهزة يكتبها ماتركس من أرقام النظام", Icon: "chart"},
		need: []string{"team_performance", "staff_scores", "money_month"},
		actions: []homeActionDef{
			act("r_week", "التقرير الأسبوعي", "أهم الأرقام وخطوات الأسبوع", "doc", "اكتب لي تقريراً أسبوعياً مختصراً: أهم الأرقام، وما تحسّن، وما تراجع، وثلاث خطوات للأسبوع القادم."),
			act("r_month", "مقارنة شهرية", "هذا الشهر مقابل الماضي", "chart", "قارن هذا الشهر بالشهر الماضي: الحجوزات المنجزة والتأخير والشكاوى، مع السبب بالأرقام."),
			act("r_money", "الوضع المالي", "الإيراد والمصاريف والصافي", "pie", "ما الوضع المالي هذا الشهر؟ الإيراد والمصاريف والصافي، والفواتير المعلّقة، مع مقارنة بالشهر الماضي.", "money_month"),
			act("r_teams", "أداء الفرق", "تقرير بالأرقام", "users", "اكتب تقريراً عن أداء الفرق هذا الشهر: الأفضل والأضعف ولماذا، بالأرقام.", "team_performance", "staff_scores"),
		},
		build: (*MatrixChatHandler).areaReports},
}

// visibleAreas أقسام القائمة لهالشخص — «الرئيسية» دائماً أول.
func visibleAreas(c areaCtx) []homeArea {
	out := []homeArea{{Key: "home", Title: "الرئيسية", Sub: "", Icon: "home"}}
	for _, a := range matrixAreas {
		if a.allowed(c) {
			out = append(out, a.homeArea)
		}
	}
	return out
}

// allowed القسم لهالشخص؟ ماتركس يگدر يجاوب عنه (الأداة) + صلاحية المجال إذا القسم يطلبها.
func (a areaDef) allowed(c areaCtx) bool {
	if !c.can(a.need...) {
		return false
	}
	if len(a.perms) == 0 || c.top {
		return true
	}
	for _, p := range a.perms {
		if c.has(p) {
			return true
		}
	}
	return false
}

// GET /api/matrix/home?area=<key>
func (h *MatrixChatHandler) areaView(w http.ResponseWriter, key string, c areaCtx) {
	for _, a := range matrixAreas {
		if a.Key != key {
			continue
		}
		if !a.allowed(c) {
			break // نفس رد المسار المرفوض — القسم مو إله
		}
		actions := []homeAction{}
		for _, d := range a.actions {
			if c.can(d.need...) {
				actions = append(actions, d.homeAction)
			}
		}
		tiles, items, listTitle := a.build(h, c)
		if tiles == nil {
			tiles = []homeTile{}
		}
		if items == nil {
			items = []areaItem{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"area": a.homeArea, "tiles": tiles, "actions": actions, "items": items, "listTitle": listTitle,
		})
		return
	}
	WriteError(w, http.StatusNotFound, "غير موجود")
}

const areaListLimit = 10

func (h *MatrixChatHandler) count(q string, args ...any) (int, bool) {
	var n int
	if err := h.db.Get(&n, q, args...); err != nil {
		errlog.Err(err)
		return 0, false
	}
	return n, true
}

func tileIf(tiles []homeTile, t homeTile, ok bool) []homeTile {
	if ok {
		return append(tiles, t)
	}
	return tiles
}

// shortID أول ٨ محارف من المعرّف — يكفي ماتركس يلگاه (LIKE 'xxxx%') وما يطوّل رسالة الموظف.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// areaClip سطر واحد بحد أقصى (مع «…» إذا انقطع).
func areaClip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// ── المشاريع: نفس حكم أداة project_delays. الموظف يشوف مشاريعه هو بس ──
func (h *MatrixChatHandler) areaProjects(c areaCtx) ([]homeTile, []areaItem, string) {
	if h.home.ProjectsReport == nil {
		return nil, nil, ""
	}
	rep, err := h.home.ProjectsReport()
	if err != nil || rep == nil {
		log.Printf("matrix area projects: %v", err)
		return nil, nil, ""
	}
	mine := func(p service.ProjectVerdict) bool {
		if c.top {
			return true
		}
		for _, id := range []*string{p.ResponsibleID, p.DelegatedToID, p.CreatedByID, p.SurveyorID} {
			if id != nil && *id == c.me {
				return true
			}
		}
		return p.OwnerID == c.me
	}
	rank := map[string]int{service.ChainMissed: 0, service.ChainLate: 1, service.ChainIssue: 2}
	var open []service.ProjectVerdict
	late, overLimit, today := 0, 0, 0
	for _, p := range rep.Projects {
		if !service.ProjectOpen(p.Stage) || !mine(p) {
			continue
		}
		open = append(open, p)
		if p.Status == service.ChainLate || p.Status == service.ChainMissed {
			late++
		}
		if p.OverLimit {
			overLimit++
		}
		if p.WorkedToday {
			today++
		}
	}
	sort.SliceStable(open, func(i, j int) bool {
		ri, ok := rank[open[i].Status]
		if !ok {
			ri = 9
		}
		rj, ok := rank[open[j].Status]
		if !ok {
			rj = 9
		}
		if ri != rj {
			return ri < rj
		}
		return open[i].DaysInStage > open[j].DaysInStage
	})
	tiles := []homeTile{
		{Key: "p_open", Label: "مشروع قيد التنفيذ", Value: len(open), Tone: "violet", Icon: "layers",
			Ask: "اعرض حالة المشاريع المفتوحة في جدول: المرحلة، وعدد الأيام فيها، والمسؤول، والخطوة التالية."},
		{Key: "p_late", Label: "متأخر أو متوقف", Value: late, Tone: "red", Icon: "trend",
			Ask: "ما المشاريع المتأخرة أو المتوقفة الآن؟ ولماذا، ومن المسؤول، وما الخطوة التالية لكل منها؟"},
		{Key: "p_over", Label: "تجاوز مدة مرحلته", Value: overLimit, Tone: "amber", Icon: "alert",
			Ask: "ما المشاريع التي تجاوزت المدة المسموحة لمرحلتها؟ وكم تجاوزت، ولماذا؟"},
		{Key: "p_today", Label: "اشتُغل عليه اليوم", Value: today, Tone: "green", Icon: "check"},
	}
	items := []areaItem{}
	for _, p := range open {
		if len(items) >= areaListLimit {
			break
		}
		badge, tone := "ضمن الوقت", "green"
		switch p.Status {
		case service.ChainMissed:
			badge, tone = "فات موعده", "red"
		case service.ChainLate:
			badge, tone = "متأخر", "amber"
		case service.ChainIssue:
			badge, tone = "فيه خلل", "amber"
		}
		sub := fmt.Sprintf("%s · %d يوم في المرحلة", p.Stage, p.DaysInStage)
		if p.OwnerName != "" {
			sub += " · المسؤول: " + p.OwnerName
		}
		title := p.Name
		if p.Code != "" {
			title = p.Code + " — " + p.Name
		}
		items = append(items, areaItem{Key: p.ID, Title: title, Sub: sub, Badge: badge, Tone: tone,
			Ask: "حلّل المشروع " + p.Code + ": لماذا هو في هذا الوضع، ومن المسؤول، وما الخطوة التالية؟"})
	}
	return tiles, items, "المشاريع المفتوحة — الأحوج للمتابعة أولاً"
}

// ── المهام: مهامي والي وجّهتها (نفس أداة my_tasks) ──
func (h *MatrixChatHandler) areaTasks(c areaCtx) ([]homeTile, []areaItem, string) {
	var tiles []homeTile
	n, ok := h.count(`SELECT count(*) FROM "ExtraTask" WHERE "assignedToId" = $1 AND status IN ('NEW','IN_PROGRESS')`, c.me)
	tiles = tileIf(tiles, homeTile{Key: "t_mine", Label: "مهمة مفتوحة لي", Value: n, Tone: "violet", Icon: "list",
		Ask: "ما مهامي المفتوحة؟ رتّبها حسب الموعد والأولوية."}, ok)
	n, ok = h.count(`SELECT count(*) FROM "ExtraTask" WHERE "assignedToId" = $1 AND status IN ('NEW','IN_PROGRESS') AND "dueAt" < now()`, c.me)
	tiles = tileIf(tiles, homeTile{Key: "t_late", Label: "متأخرة عن موعدها", Value: n, Tone: "red", Icon: "alert",
		Ask: "ما مهامي المتأخرة؟ اقترح ترتيب العمل عليها اليوم مع سبب الترتيب."}, ok)
	n, ok = h.count(`SELECT count(*) FROM "ExtraTask" WHERE "assignedById" = $1 AND "assignedToId" IS DISTINCT FROM $1 AND status IN ('NEW','IN_PROGRESS')`, c.me)
	tiles = tileIf(tiles, homeTile{Key: "t_given", Label: "وجّهتها لغيري ومفتوحة", Value: n, Tone: "blue", Icon: "send",
		Ask: "ما المهام التي وجّهتها لغيري وما زالت مفتوحة؟ ومن تأخر فيها؟"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "ExtraTask" WHERE "assignedToId" = $1 AND status = 'DONE' AND "doneAt" >= date_trunc('month', now())`, c.me)
	tiles = tileIf(tiles, homeTile{Key: "t_done", Label: "أنجزتها هذا الشهر", Value: n, Tone: "green", Icon: "check"}, ok)

	var rows []struct {
		ID       string     `db:"id"`
		Title    string     `db:"title"`
		Priority string     `db:"priority"`
		DueAt    *time.Time `db:"dueAt"`
		Status   string     `db:"status"`
		Mine     bool       `db:"mine"`
		Other    *string    `db:"other"`
	}
	if err := h.db.Select(&rows, `SELECT t.id, t.title, t.priority, t."dueAt", t.status, (t."assignedToId" = $1) AS mine,
			CASE WHEN t."assignedToId" = $1 THEN (CASE WHEN t."assignedById" IS DISTINCT FROM $1 THEN b.name END) ELSE a.name END AS other
		FROM "ExtraTask" t
		LEFT JOIN "Employee" a ON a.id = t."assignedToId"
		LEFT JOIN "Employee" b ON b.id = t."assignedById"
		WHERE t.status IN ('NEW','IN_PROGRESS') AND (t."assignedToId" = $1 OR t."assignedById" = $1)
		ORDER BY (t."assignedToId" = $1) DESC, t."dueAt" NULLS LAST, t."createdAt" DESC LIMIT $2`, c.me, areaListLimit); err != nil {
		errlog.Err(err)
	}
	now := time.Now()
	items := make([]areaItem, 0, len(rows))
	for _, t := range rows {
		var sub []string
		if t.Mine {
			if t.Other != nil && *t.Other != "" {
				sub = append(sub, "من "+*t.Other)
			}
		} else if t.Other != nil {
			sub = append(sub, "وجّهتها إلى "+*t.Other)
		}
		badge, tone := "", "blue"
		if t.DueAt != nil {
			days := int(t.DueAt.Sub(now).Hours() / 24)
			switch {
			case t.DueAt.Before(now):
				badge, tone = fmt.Sprintf("متأخرة %d يوم", max(1, -days)), "red"
			case days == 0:
				badge, tone = "اليوم", "amber"
			default:
				badge = fmt.Sprintf("باقي %d يوم", days)
			}
		}
		if t.Priority == "URGENT" {
			sub = append(sub, "عاجلة")
			if tone == "blue" {
				tone = "amber"
			}
		}
		if t.Status == "IN_PROGRESS" {
			sub = append(sub, "قيد التنفيذ")
		}
		ask := "ما المطلوب في المهمة «" + areaClip(t.Title, 80) + "»؟ وما الذي يجب فعله لإنهائها؟"
		if !t.Mine {
			ask = "ما وضع المهمة «" + areaClip(t.Title, 80) + "» التي وجّهتها؟ هل تأخرت، وماذا أفعل؟"
		}
		items = append(items, areaItem{Key: t.ID, Title: areaClip(t.Title, 90), Sub: strings.Join(sub, " · "), Badge: badge, Tone: tone, Ask: ask})
	}
	return tiles, items, "المهام المفتوحة — مهامك أولاً ثم ما وجّهته"
}

// ── التصميم: أقسام صيتات التصاميم. المصمم يشوف المسند إله، ووحدة التصميم والمالك والمدير الكل ──
var designStatusLabel = map[string]string{"TODO": "لم يبدأ", "IN_PROGRESS": "قيد العمل", "REVIEW": "للمراجعة", "RETURNED": "مُعاد للتعديل"}

func designDisciplineName(code string) string {
	for _, d := range service.DesignDisciplines {
		if d.Code == code {
			return d.Name
		}
	}
	return code
}

func (h *MatrixChatHandler) areaDesign(c areaCtx) ([]homeTile, []areaItem, string) {
	all := c.top || c.has("unit_design")
	open := `FROM "DesignSection" x JOIN "DesignSet" s ON s.id = x."setId"
		WHERE s."archivedAt" IS NULL AND ($2 OR x."assigneeId" = $1)`
	var tiles []homeTile
	whose := "المسندة إليّ"
	if all {
		whose = "المفتوحة"
	}
	n, ok := h.count(`SELECT count(*) `+open+` AND x.status <> 'APPROVED'`, c.me, all)
	label := "قسم مسند لي"
	if all {
		label = "قسم تصميم مفتوح"
	}
	tiles = tileIf(tiles, homeTile{Key: "d_open", Label: label, Value: n, Tone: "violet", Icon: "pen",
		Ask: "ما أقسام التصميم " + whose + "؟ رتّبها حسب الموعد، وما الخطوة التالية لكل منها؟"}, ok)
	n, ok = h.count(`SELECT count(*) `+open+` AND x.status <> 'APPROVED' AND x."dueDate" < baghdad_today()`, c.me, all)
	tiles = tileIf(tiles, homeTile{Key: "d_late", Label: "متأخر عن موعده", Value: n, Tone: "red", Icon: "alert",
		Ask: "ما أقسام التصميم المتأخرة عن موعدها؟ ولماذا تأخرت، وما الحل؟"}, ok)
	n, ok = h.count(`SELECT count(*) `+open+` AND x.status = 'REVIEW'`, c.me, all)
	tiles = tileIf(tiles, homeTile{Key: "d_review", Label: "بانتظار المراجعة", Value: n, Tone: "amber", Icon: "doc",
		Ask: "ما التصاميم المرفوعة للمراجعة وتنتظر الاعتماد؟ ومنذ متى؟"}, ok)
	n, ok = h.count(`SELECT count(*) `+open+` AND x.status = 'APPROVED' AND x."reviewedAt" >= date_trunc('month', now())`, c.me, all)
	tiles = tileIf(tiles, homeTile{Key: "d_done", Label: "اعتُمد هذا الشهر", Value: n, Tone: "green", Icon: "check"}, ok)

	var rows []struct {
		ID         string     `db:"id"`
		Discipline string     `db:"discipline"`
		Status     string     `db:"status"`
		DueDate    *time.Time `db:"dueDate"`
		Late       bool       `db:"late"`
		Set        string     `db:"title"`
		Assignee   *string    `db:"assignee"`
	}
	if err := h.db.Select(&rows, `SELECT x.id, x.discipline, x.status, x."dueDate", s.title, a.name AS assignee,
			COALESCE(x."dueDate" < baghdad_today(), false) AS late
		FROM "DesignSection" x JOIN "DesignSet" s ON s.id = x."setId"
		LEFT JOIN "Employee" a ON a.id = x."assigneeId"
		WHERE s."archivedAt" IS NULL AND x.status <> 'APPROVED' AND ($2 OR x."assigneeId" = $1)
		ORDER BY late DESC, x."dueDate" NULLS LAST, s."createdAt" DESC LIMIT $3`, c.me, all, areaListLimit); err != nil {
		errlog.Err(err)
	}
	items := make([]areaItem, 0, len(rows))
	for _, x := range rows {
		disc := designDisciplineName(x.Discipline)
		// العنوان (اسم الصيت) للشاشة بس — السؤال بالمعرّف، لأن اسم الصيت ممكن بيه اسم زبون
		sub := []string{areaClip(x.Set, 60)}
		if all && x.Assignee != nil && *x.Assignee != "" {
			sub = append(sub, *x.Assignee)
		} else if all {
			sub = append(sub, "بلا مصمم")
		}
		badge, tone := designStatusLabel[x.Status], "blue"
		switch {
		case x.Late:
			badge, tone = "متأخر", "red"
		case x.Status == "REVIEW":
			tone = "amber"
		case x.Status == "RETURNED":
			tone = "violet"
		}
		if x.DueDate != nil {
			sub = append(sub, "الموعد "+x.DueDate.Format("2006-01-02"))
		}
		items = append(items, areaItem{Key: x.ID, Title: "تصميم " + disc, Sub: strings.Join(sub, " · "), Badge: badge, Tone: tone,
			Ask: "حلّل قسم التصميم «" + disc + "» (معرّفه يبدأ بـ " + shortID(x.ID) + "): ما حالته وموعده، وما الذي ينقصه، وما الخطوة التالية؟"})
	}
	title := "أقسام التصميم المسندة إليك — المتأخر أولاً"
	if all {
		title = "أقسام التصميم المفتوحة — المتأخر أولاً"
	}
	return tiles, items, title
}

// ── الموظفون: الحضور اليوم ومن لم يسجّل ──
func (h *MatrixChatHandler) areaStaff(c areaCtx) ([]homeTile, []areaItem, string) {
	var row struct {
		Active  int `db:"active"`
		Present int `db:"present"`
	}
	var tiles []homeTile
	if err := h.db.Get(&row, `SELECT count(*) AS active,
		count(*) FILTER (WHERE EXISTS (SELECT 1 FROM "Attendance" x WHERE x."employeeId" = e.id AND x.date = baghdad_today())) AS present
		FROM "Employee" e WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN','OWNER')`); err != nil {
		errlog.Err(err)
	} else {
		tiles = append(tiles,
			homeTile{Key: "s_active", Label: "موظف نشط", Value: row.Active, Tone: "blue", Icon: "users"},
			homeTile{Key: "s_present", Label: "حاضر اليوم", Value: row.Present, Tone: "green", Icon: "check",
				Ask: "ما وضع الدوام اليوم؟ من الحاضر ومن الغائب أو المتأخر، وهل يؤثر ذلك على عمل اليوم؟"},
			homeTile{Key: "s_absent", Label: "لم يسجّل حضوره بعد", Value: max(0, row.Active-row.Present), Tone: "red", Icon: "alert",
				Ask: "من لم يسجّل حضوره اليوم؟ ومن منهم لديه إجازة أو عذر، وما أثر ذلك على حجوزات اليوم؟"})
	}
	if !c.can("attendance_today") && !c.top {
		return tiles, nil, ""
	}
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := h.db.Select(&rows, `SELECT e.id, e.name FROM "Employee" e
		WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN','OWNER') AND COALESCE(e.name, '') <> ''
		  AND NOT EXISTS (SELECT 1 FROM "Attendance" x WHERE x."employeeId" = e.id AND x.date = baghdad_today())
		ORDER BY e.name LIMIT $1`, areaListLimit); err != nil {
		errlog.Err(err)
	}
	items := make([]areaItem, 0, len(rows))
	for _, e := range rows {
		items = append(items, areaItem{Key: e.ID, Title: e.Name, Sub: "لم يسجّل حضوره اليوم", Badge: "غائب حتى الآن", Tone: "amber",
			Ask: "هل لدى " + e.Name + " إجازة أو عذر اليوم؟ وما أثر غيابه على عمل اليوم؟"})
	}
	return tiles, items, "لم يسجّلوا حضورهم اليوم"
}

// ── الحجوزات: اليوم والغد والمتأخر (نفس تعريف «المتأخر» الموحّد) ──
func (h *MatrixChatHandler) areaBookings(c areaCtx) ([]homeTile, []areaItem, string) {
	var tiles []homeTile
	n, ok := h.count(`SELECT count(*) FROM "Booking" WHERE "scheduledAt" IS NOT NULL AND baghdad_date("scheduledAt") = baghdad_today() AND status::text <> 'CANCELLED'`)
	tiles = tileIf(tiles, homeTile{Key: "b_today", Label: "حجز اليوم", Value: n, Tone: "blue", Icon: "calendar",
		Ask: "ما حجوزات اليوم؟ المثبّت منها وما ينقصه كادر والمتأخر."}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Booking" WHERE "scheduledAt" IS NOT NULL AND baghdad_date("scheduledAt") = baghdad_today() + 1 AND status::text <> 'CANCELLED'`)
	tiles = tileIf(tiles, homeTile{Key: "b_tomorrow", Label: "حجز الغد", Value: n, Tone: "violet", Icon: "calendar",
		Ask: "ما حجوزات الغد؟ وهل لكل منها كادر وموعد مثبّت؟"}, ok)
	var items []areaItem
	if h.home.LateFocus != nil {
		lf, err := h.home.LateFocus()
		if err != nil {
			log.Printf("matrix area bookings: %v", err)
		} else if lf != nil {
			if lf.Recent != nil {
				tiles = append(tiles,
					homeTile{Key: "b_late", Label: "متأخر ومفتوح الآن", Value: lf.Recent.OpenNow, Tone: "red", Icon: "trend",
						Ask: "ما الحجوزات المتأخرة الآن ولماذا، وماذا أفعل في كل منها؟"},
					homeTile{Key: "b_unstaffed", Label: "متأخر بلا كادر (أسبوع)", Value: lf.Recent.Unstaffed, Tone: "amber", Icon: "users",
						Ask: "ما الحجوزات المتأخرة بسبب نقص الكادر هذا الأسبوع؟ ومن يمكن تكليفه؟"})
			}
			for _, b := range lf.Items {
				if len(items) >= areaListLimit {
					break
				}
				if b.CompletedAt != nil {
					continue // خلص متأخر — القائمة للمفتوح
				}
				title := b.Code
				if b.Customer != nil && *b.Customer != "" {
					title += " — " + *b.Customer
				}
				var sub []string
				if s := deref(b.Service); s != "" {
					sub = append(sub, s)
				}
				if b.Unstaffed {
					sub = append(sub, "بلا كادر")
				} else if l := deref(b.Leader); l != "" {
					sub = append(sub, "الليدر: "+l)
				}
				if r := deref(b.Reason); r != "" {
					sub = append(sub, areaClip(r, 60))
				}
				items = append(items, areaItem{Key: b.ID, Title: title, Sub: strings.Join(sub, " · "),
					Badge: fmt.Sprintf("متأخر %d يوم", b.DaysLate), Tone: "red",
					Ask: "حلّل الحجز " + b.Code + ": لماذا تأخر، وما الذي ينقصه، وما الخطوة التالية؟"})
			}
		}
	}
	return tiles, items, "حجوزات متأخرة ما زالت مفتوحة"
}

// ── الجودة: الشكاوى المفتوحة (القائمة لصاحب الشكاوى أو الجودة) ──
func (h *MatrixChatHandler) areaQuality(c areaCtx) ([]homeTile, []areaItem, string) {
	var tiles []homeTile
	n, ok := h.count(`SELECT count(*) FROM "Complaint" WHERE status::text IN ('NEW','IN_PROGRESS')`)
	tiles = tileIf(tiles, homeTile{Key: "q_open", Label: "شكوى مفتوحة", Value: n, Tone: "red", Icon: "headset",
		Ask: "ما الشكاوى المفتوحة الآن؟ وأيها الأقدم، ومن المسؤول عن متابعتها؟"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Complaint" WHERE baghdad_date("createdAt") = baghdad_today()`)
	tiles = tileIf(tiles, homeTile{Key: "q_new", Label: "شكوى جديدة اليوم", Value: n, Tone: "amber", Icon: "alert"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Complaint" WHERE "createdAt" >= date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "q_month", Label: "شكوى هذا الشهر", Value: n, Tone: "violet", Icon: "chart",
		Ask: "ما أكثر مشكلة تتكرر في الشكاوى هذا الشهر؟ وما سببها وحلّها؟"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Complaint" WHERE status::text IN ('RESOLVED','CLOSED') AND "resolvedAt" >= date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "q_done", Label: "حُلّت هذا الشهر", Value: n, Tone: "green", Icon: "check"}, ok)
	if !c.top && !c.has("complaints") && !c.has("quality_control") {
		return tiles, nil, ""
	}
	var rows []struct {
		ID          string    `db:"id"`
		Type        *string   `db:"type"`
		Description string    `db:"description"`
		Status      string    `db:"status"`
		CreatedAt   time.Time `db:"createdAt"`
		Code        *string   `db:"code"`
	}
	if err := h.db.Select(&rows, `SELECT c.id, c.type, COALESCE(c.description, '') AS description, c.status::text AS status, c."createdAt", b.code
		FROM "Complaint" c LEFT JOIN "Booking" b ON b.id = c."bookingId"
		WHERE c.status::text IN ('NEW','IN_PROGRESS') ORDER BY c."createdAt" LIMIT $1`, areaListLimit); err != nil {
		errlog.Err(err)
	}
	items := make([]areaItem, 0, len(rows))
	for _, q := range rows {
		title := "شكوى"
		if t := deref(q.Type); t != "" {
			title = "شكوى: " + t
		}
		if q.Code != nil && *q.Code != "" {
			title += " — " + *q.Code
		}
		days := int(time.Since(q.CreatedAt).Hours() / 24)
		badge, tone := "جديدة", "red"
		if q.Status == "IN_PROGRESS" {
			badge, tone = "قيد المعالجة", "amber"
		}
		if days > 0 {
			badge += fmt.Sprintf(" · %d يوم", days)
		}
		it := areaItem{Key: q.ID, Title: title, Sub: areaClip(q.Description, 110), Badge: badge, Tone: tone}
		if q.Code != nil && *q.Code != "" {
			it.Ask = "حلّل الشكوى على الحجز " + *q.Code + ": ما سببها، ومن المسؤول، وما الحل المقترح؟"
		}
		items = append(items, it)
	}
	return tiles, items, "الشكاوى المفتوحة — الأقدم أولاً"
}

// ── التقارير: أرقام الشهر (عدّ من النظام، بلا فلوس) ──
func (h *MatrixChatHandler) areaReports(c areaCtx) ([]homeTile, []areaItem, string) {
	var tiles []homeTile
	n, ok := h.count(`SELECT count(*) FROM "Booking" WHERE status::text = 'COMPLETED' AND "completedAt" >= date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "r_done", Label: "حجز منجز هذا الشهر", Value: n, Tone: "green", Icon: "check",
		Ask: "قارن الحجوزات المنجزة هذا الشهر بالشهر الماضي: العدد والتأخير، مع السبب بالأرقام."}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Booking" WHERE status::text = 'COMPLETED' AND "completedAt" >= date_trunc('month', now()) - interval '1 month' AND "completedAt" < date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "r_prev", Label: "منجز الشهر الماضي", Value: n, Tone: "blue", Icon: "calendar"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "Complaint" WHERE "createdAt" >= date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "r_complaints", Label: "شكوى هذا الشهر", Value: n, Tone: "red", Icon: "headset"}, ok)
	n, ok = h.count(`SELECT count(*) FROM "ExtraTask" WHERE status = 'DONE' AND "doneAt" >= date_trunc('month', now())`)
	tiles = tileIf(tiles, homeTile{Key: "r_tasks", Label: "مهمة منجزة هذا الشهر", Value: n, Tone: "violet", Icon: "list"}, ok)
	return tiles, nil, ""
}
