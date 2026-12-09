package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"alamani/internal/platform/clock"
)

// ═══ ٩ الذكاء — «يقيّم ويدير ويوزّع الشغل ويراقب» (POWER.md §٩) ═══
//
// الذكاء هنا **قواعد مكتوبة** (PLAN ٩ج: «يجمع الدليل ويطبّق القاعدة، وما يقرر من راسه»): كل قرار إله «ليش؟»
// بأرقامه، ينكتب بسجل الذكاء والتدقيق، والمشرف يگدر يغيّره. ماكو مزوّد خارجي — فما تطلع أسماء ولا صور من السيرفر.

// Finding ملاحظة بالتقييم: نقاط الموظف (staff) أو حالة الجهاز (equipment).
type Finding struct {
	Level  string `json:"level"` // ok · info · warn · danger
	Area   string `json:"area"`  // completeness · evidence · time · timeliness · consistency · notes · equipment
	Text   string `json:"text"`
	Points int    `json:"points,omitempty"` // النقاط اللي انخصمت من 100 (للموظف)
}

type Evaluation struct {
	Score    int       `json:"score"`
	Grade    string    `json:"grade"`
	GradeAr  string    `json:"gradeAr"`
	Findings []Finding `json:"findings"`
	Flags    []string  `json:"flags"`
}

var GradeAr = map[string]string{"excellent": "ممتاز", "good": "جيد", "fair": "مقبول", "poor": "ضعيف"}

// أوزان التقييم (٩.٣) — مجموعها 100.
const (
	wComplete   = 25
	wEvidence   = 20
	wTime       = 15
	wTimely     = 15
	wConsistent = 15
	wNotes      = 10
)

func gradeOf(score int) string {
	switch {
	case score >= 85:
		return "excellent"
	case score >= 70:
		return "good"
	case score >= 50:
		return "fair"
	}
	return "poor"
}

func (s *Service) evaluate(ctx context.Context, tx *sql.Tx, t *taskRow, in ReportIn, photos int) (*Evaluation, error) {
	ev := &Evaluation{Findings: []Finding{}, Flags: []string{}}
	score := 0
	add := func(level, area, text string, lost int) {
		ev.Findings = append(ev.Findings, Finding{Level: level, Area: area, Text: text, Points: lost})
	}
	flag := func(f string) { ev.Flags = append(ev.Flags, f) }

	// ١) الاكتمال: كل بند انجاوب
	answered, total := 0, len(t.Items)
	var failed []Item
	for _, it := range t.Items {
		a, ok := in.Answers[it.Code]
		has := ok && ((it.Type == "check" && a.OK != nil) || (it.Type == "number" && a.Value != nil) || (it.Type == "text" && strings.TrimSpace(a.Text) != ""))
		if it.Type == "text" && !has { // النص اختياري
			total--
			continue
		}
		if has {
			answered++
			if (it.Type == "check" && !*a.OK) || (it.Type == "number" && outOfRange(it, *a.Value)) {
				failed = append(failed, it)
			}
		}
	}
	if total <= 0 {
		if utf8len(strings.TrimSpace(in.Notes)) >= 10 {
			score += wComplete
			add("ok", "completeness", "التقرير مكتوب بتفاصيل", 0)
		} else {
			got := wComplete / 3
			score += got
			add("warn", "completeness", "ملاحظات التقرير قليلة (أقل من 10 حروف)", wComplete-got)
			flag("ملاحظات ناقصة")
		}
	} else {
		got := int(math.Round(float64(wComplete) * float64(answered) / float64(total)))
		score += got
		if answered == total {
			add("ok", "completeness", fmt.Sprintf("كل البنود انجاوبت (%d)", total), 0)
		} else {
			add("danger", "completeness", fmt.Sprintf("انجاوب %d من %d بند", answered, total), wComplete-got)
			flag("بنود ناقصة")
		}
	}

	// ٢) الدليل: الصور
	if t.MinPhotos <= 0 || photos >= t.MinPhotos {
		score += wEvidence
		add("ok", "evidence", fmt.Sprintf("%d صورة (المطلوب %d)", photos, t.MinPhotos), 0)
	} else {
		got := wEvidence * photos / t.MinPhotos
		score += got
		add("danger", "evidence", fmt.Sprintf("%d صورة بس — المطلوب %d", photos, t.MinPhotos), wEvidence-got)
		flag("صور ناقصة")
	}

	// ٣) الوقت بالموقع: من «وصلت» لحد الرفع ≥ أقل وقت للقائمة
	if t.ArrivedAt.Valid && t.MinMinutes > 0 {
		mins := s.now().Sub(t.ArrivedAt.Time).Minutes()
		if mins >= float64(t.MinMinutes) {
			score += wTime
			add("ok", "time", fmt.Sprintf("%.0f دقيقة بالموقع (أقل شي %d)", mins, t.MinMinutes), 0)
		} else {
			got := int(float64(wTime) * mins / float64(t.MinMinutes))
			score += got
			lvl := "warn"
			if mins < float64(t.MinMinutes)/2 {
				lvl = "danger"
				flag("سريع بشكل غير طبيعي")
			}
			add(lvl, "time", fmt.Sprintf("%.0f دقيقة بس بالموقع — الفحص يحتاج %d دقيقة أقل شي", mins, t.MinMinutes), wTime-got)
		}
	} else {
		score += wTime
	}

	// ٤) بالموعد
	late := s.now().Sub(t.DueAt)
	switch {
	case late <= 0:
		score += wTimely
		add("ok", "timeliness", "انرفع قبل الموعد", 0)
	case late <= 24*time.Hour:
		score += wTimely / 2
		add("warn", "timeliness", fmt.Sprintf("متأخر %s عن الموعد", humanDur(late)), wTimely-wTimely/2)
		flag("متأخر")
	default:
		add("danger", "timeliness", fmt.Sprintf("متأخر %s عن الموعد", humanDur(late)), wTimely)
		flag("متأخر")
	}

	// ٥) الاتساق: العداد، النسخ من التقرير اللي قبله، والمكان
	cons := wConsistent
	if t.GeneratorID.Valid && in.RunHours != nil {
		var cur float64
		var lastAt sql.NullTime
		var lastH sql.NullFloat64
		if err := tx.QueryRowContext(ctx, `SELECT g.run_hours::float8, r.at, r.run_hours::float8 FROM power_generators g
			LEFT JOIN LATERAL (SELECT at, run_hours FROM power_readings WHERE generator_id = g.id AND voided_at IS NULL ORDER BY at DESC LIMIT 1) r ON true WHERE g.id = $1`, t.GeneratorID.String).Scan(&cur, &lastAt, &lastH); err != nil {
			return nil, err
		}
		if *in.RunHours < cur {
			cons -= 8
			add("danger", "consistency", fmt.Sprintf("عداد الساعات %s أقل من المسجّل (%s) — العداد ما يرجع", fmtH(*in.RunHours), fmtH(cur)), 8)
			flag("عداد غلط")
		} else if lastAt.Valid && lastH.Valid && *in.RunHours-lastH.Float64 > s.now().Sub(lastAt.Time).Hours()+0.5 {
			cons -= 8
			add("danger", "consistency", fmt.Sprintf("زادت %s ساعة تشغيل بـ%s ساعة وقت — مستحيل", fmtH(*in.RunHours-lastH.Float64), fmtH(math.Round(s.now().Sub(lastAt.Time).Hours()))), 8)
			flag("عداد غلط")
		}
	}
	if len(in.Answers) >= 3 {
		var prev []byte
		err := tx.QueryRowContext(ctx, `SELECT r.answers FROM power_reports r JOIN power_tasks t ON t.id = r.task_id
			WHERE t.checklist_id::text = $1 AND COALESCE(t.generator_id, t.panel_id, t.breaker_id)::text = $2 AND r.task_id::text <> $3 ORDER BY r.submitted_at DESC LIMIT 1`,
			t.ChecklistID.String, firstNonEmpty(t.GeneratorID.String, t.PanelID.String, t.BreakerID.String), t.ID).Scan(&prev)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if len(prev) > 0 && sameNumbers(prev, in.Answers) {
			cons -= 10
			add("danger", "consistency", "كل الأرقام نفس التقرير السابق بالضبط — احتمال نسخ بلا فحص", 10)
			flag("نسخ من التقرير السابق")
		}
	}
	if in.Lat != nil {
		var slat, slng sql.NullFloat64
		if err := tx.QueryRowContext(ctx, `SELECT lat::float8, lng::float8 FROM power_sites WHERE id = $1`, t.SiteID).Scan(&slat, &slng); err != nil {
			return nil, err
		}
		if slat.Valid {
			if d := haversine(*in.Lat, *in.Lng, slat.Float64, slng.Float64); d > 1000 {
				cons -= 10
				add("danger", "consistency", fmt.Sprintf("انرفع من مكان يبعد %.1f كم عن الموقع", d/1000), 10)
				flag("بعيد عن الموقع")
			} else {
				add("ok", "consistency", fmt.Sprintf("انرفع من الموقع (%.0f متر)", d), 0)
			}
		}
	}
	if cons < 0 {
		cons = 0
	}
	score += cons
	if cons == wConsistent {
		add("ok", "consistency", "القراءات متسقة", 0)
	}

	// ٦) الملاحظات: كل بند فاشل لازم بيه ملاحظة
	if len(failed) == 0 {
		score += wNotes
	} else {
		withNote := 0
		for _, it := range failed {
			a := in.Answers[it.Code]
			if utf8len(strings.TrimSpace(a.Note)) >= 3 {
				withNote++
			}
			lvl := "warn"
			if it.Critical {
				lvl = "danger"
			}
			txt := "الجهاز: «" + it.Label + "» مو سليم"
			if a.Value != nil {
				txt = fmt.Sprintf("الجهاز: «%s» = %s %s (خارج المدى)", it.Label, fmtH(*a.Value), it.Unit)
			}
			if it.Critical {
				txt += " — بند حرج: ينفتح عطل"
			}
			add(lvl, "equipment", txt, 0)
		}
		got := wNotes * withNote / len(failed)
		score += got
		if withNote < len(failed) {
			add("warn", "notes", fmt.Sprintf("%d بند مو سليم بلا ملاحظة تشرح", len(failed)-withNote), wNotes-got)
			flag("بند فاشل بلا شرح")
		}
	}
	if score > 100 {
		score = 100
	}
	ev.Score, ev.Grade = score, gradeOf(score)
	ev.GradeAr = GradeAr[ev.Grade]
	return ev, nil
}

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}

// sameNumbers كل القيم الرقمية (3 فما فوگ) نفس التقرير السابق.
func sameNumbers(prev []byte, cur map[string]Answer) bool {
	var p map[string]Answer
	if json.Unmarshal(prev, &p) != nil {
		return false
	}
	n := 0
	for k, a := range cur {
		if a.Value == nil {
			continue
		}
		b, ok := p[k]
		if !ok || b.Value == nil || *b.Value != *a.Value {
			return false
		}
		n++
	}
	return n >= 3
}

func haversine(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := (lat2-lat1)*math.Pi/180, (lng2-lng1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func humanDur(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%.0f دقيقة", d.Minutes())
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%.0f ساعة", d.Hours())
	}
	return fmt.Sprintf("%.0f يوم", d.Hours()/24)
}

// ═══ ٩.٢ التوزيع ═══

type candidate struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Score    float64            `json:"score"`
	Parts    map[string]float64 `json:"parts"`
	Load     int                `json:"openTasks"`
	MaxOpen  int                `json:"maxOpen"`
	Skills   []string           `json:"skills"`
	Level    int                `json:"level"`
	SkillOK  bool               `json:"skillOk"`
	Note     string             `json:"note,omitempty"`
	Week     int                `json:"tasks7d"`
	homeSite string
}

// requiredSkill المهارة اللي تحتاجها المهمة.
func requiredSkill(kind string, gen, elec bool) string {
	switch {
	case kind == "fuel":
		return "fuel"
	case elec:
		return "electric"
	case gen && kind == "maintenance":
		return "mechanic"
	case gen:
		return "generator"
	}
	return ""
}

// dispatchOne يوزّع مهمة مفتوحة على أنسب موظف (أو يتركها مع سبب). يرجع منو انطاها.
func (s *Service) dispatchOne(ctx context.Context, tx *sql.Tx, task string) (string, error) {
	var code, kind, prio, site, status string
	var gen, pnl, brk sql.NullString
	var declined string
	var due time.Time
	if err := tx.QueryRowContext(ctx, `SELECT code, kind, priority, site_id, status, generator_id, panel_id, breaker_id, declined_by::text, due_at FROM power_tasks WHERE id::text = $1 FOR UPDATE`, task).Scan(
		&code, &kind, &prio, &site, &status, &gen, &pnl, &brk, &declined, &due); err != nil {
		return "", notFound(err, "المهمة")
	}
	if status != "open" {
		return "", nil
	}
	return s.pick(ctx, tx, task, code, kind, prio, site, gen.Valid, pnl.Valid || brk.Valid, parsePgArray(declined), "", due, false)
}

func (s *Service) candidates(ctx context.Context, tx *sql.Tx, site string, due time.Time, exclude map[string]bool) ([]candidate, error) {
	ids, err := s.holders(ctx, tx, ActField)
	if err != nil {
		return nil, err
	}
	var hasLeave bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('leave_requests') IS NOT NULL`).Scan(&hasLeave); err != nil {
		return nil, err
	}
	var out []candidate
	for _, id := range ids {
		if exclude[id] {
			continue
		}
		c := candidate{ID: id, Parts: map[string]float64{}, Skills: []string{"generator", "electric", "mechanic", "fuel"}, Level: 2, MaxOpen: 6}
		var skills sql.NullString
		var level, maxOpen sql.NullInt64
		var avail sql.NullBool
		var home sql.NullString
		var qual, ontime sql.NullFloat64
		var familiar, sameDay int
		if err := tx.QueryRowContext(ctx, `SELECT a.display_name, ps.skills::text, ps.level, ps.max_open, ps.available, ps.home_site_id,
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.status IN ('assigned','accepted','on_site','returned')),
			(SELECT avg(COALESCE(r.final_score, r.ai_score))::float8 FROM power_reports r WHERE r.by_id = a.id AND r.submitted_at > power_now() - interval '60 days'),
			(SELECT avg(CASE WHEN t.submitted_at <= t.due_at THEN 1.0 ELSE 0.0 END)::float8 FROM power_tasks t WHERE t.assigned_to = a.id AND t.submitted_at IS NOT NULL AND t.submitted_at > power_now() - interval '60 days'),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.site_id::text = $2 AND t.status = 'approved' AND t.reviewed_at > power_now() - interval '90 days'),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.site_id::text = $2 AND t.status IN ('assigned','accepted','on_site') AND t.due_at::date = $3::date),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.assigned_at > power_now() - interval '7 days')
			FROM accounts a LEFT JOIN power_staff ps ON ps.account_id = a.id WHERE a.id = $1`, id, site, due).Scan(&c.Name, &skills, &level, &maxOpen, &avail, &home, &c.Load, &qual, &ontime, &familiar, &sameDay, &c.Week); err != nil {
			return nil, err
		}
		if avail.Valid && !avail.Bool {
			continue // ٩.٢ غير متاح (إجازة/مريض) بإعداد المدير
		}
		// إجازة معتمدة اليوم = ما ينطى (إذا تطبيق الإجازات مربوط)
		var onLeave bool
		if hasLeave {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM leave_requests l WHERE l.account_id = $1 AND l.status = 'approved' AND $2::date BETWEEN l.start_date AND l.end_date)`, id, s.today()).Scan(&onLeave); err != nil {
				return nil, err
			}
		}
		if onLeave {
			continue // إجازة معتمدة اليوم
		}
		if skills.Valid {
			c.Skills = parsePgArray(skills.String)
			c.Level, c.MaxOpen = int(level.Int64), int(maxOpen.Int64)
		}
		c.homeSite = home.String
		q, ot := 75.0, 0.8
		if qual.Valid {
			q = qual.Float64
		}
		if ontime.Valid {
			ot = ontime.Float64
		}
		c.Parts["الحِمل"] = math.Max(0, 30*(1-float64(c.Load)/float64(c.MaxOpen)))
		c.Parts["جودة تقاريره"] = 25 * q / 100
		c.Parts["التزامه بالموعد"] = 20 * ot
		c.Parts["يعرف الموقع"] = math.Min(float64(familiar), 5) * 2
		if c.homeSite == site {
			c.Parts["موقعه الأساسي"] = 10
		}
		if sameDay > 0 {
			c.Parts["عنده شغل بنفس الموقع ذاك اليوم"] = 5
		}
		out = append(out, c)
	}
	// توزيع عادل: اللي اشتغل أقل هالأسبوع ياخذ لحد 15 نقطة (حتى ما ينحمل واحد ويتعطل الباقين)
	most := 0
	for _, c := range out {
		most = max(most, c.Week)
	}
	if most > 0 {
		for i := range out {
			out[i].Parts["توزيع عادل (شغله هالأسبوع)"] = math.Round(15*(1-float64(out[i].Week)/float64(most))*10) / 10
		}
	}
	return out, nil
}

// pick يختار ويوزّع (أو يرجّع بلا توزيع ويسجّل ليش). exceptID = الموظف الحالي بإعادة التوزيع.
func (s *Service) pick(ctx context.Context, tx *sql.Tx, task, code, kind, prio, site string, gen, elec bool, declined []string, exceptID string, due time.Time, reassign bool) (string, error) {
	ex := map[string]bool{}
	for _, d := range declined {
		ex[strings.Trim(d, `"`)] = true
	}
	if exceptID != "" {
		ex[exceptID] = true
	}
	cs, err := s.candidates(ctx, tx, site, due, ex)
	if err != nil {
		return "", err
	}
	need := requiredSkill(kind, gen, elec)
	var ok []candidate
	for i := range cs {
		c := &cs[i]
		if c.Load >= c.MaxOpen {
			continue
		}
		c.SkillOK = need == "" || contains(c.Skills, need) || (need == "mechanic" && contains(c.Skills, "generator"))
		lvl := float64(c.Level) * 2
		if prio == "urgent" || prio == "high" {
			lvl = float64(c.Level) * 5
		}
		c.Parts["الخبرة"] = lvl
		for _, v := range c.Parts {
			c.Score += v
		}
		c.Score = math.Round(c.Score*10) / 10
		ok = append(ok, *c)
	}
	// اللي عنده المهارة أول؛ إذا ماكو أحد، الأقرب بلا المهارة (ويا ملاحظة)
	var skilled []candidate
	for _, c := range ok {
		if c.SkillOK {
			skilled = append(skilled, c)
		}
	}
	pool := skilled
	if len(pool) == 0 {
		pool = ok
	}
	if len(pool) == 0 {
		why := map[string]any{"rule": "POWER ٩.٢ التوزيع", "result": "ماكو موظف متاح", "candidates": len(cs), "skill": SkillAr[need]}
		_, err := recordAI(ctx, tx, "assign", "warn", "ما گدرت أوزّع "+code+": ماكو فني متاح (الكل مشغولين أو بإجازة أو اعتذروا)", "task", task, "", why, "noassign:"+task+":"+clock.Format(s.today()))
		return "", err
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].Score > pool[j].Score })
	best := pool[0]
	if len(skilled) == 0 && need != "" {
		best.Note = "ماكو أحد عنده مهارة «" + SkillAr[need] + "» متاح — انطيتها للأنسب"
	}
	top := pool
	if len(top) > 3 {
		top = top[:3]
	}
	why := map[string]any{"rule": "POWER ٩.٢ التوزيع: الحِمل 30 + الجودة 25 + الالتزام 20 + العدالة 15 + معرفة الموقع 10 + الأساسي 10 + نفس اليوم 5 + الخبرة",
		"skill": SkillAr[need], "chosen": best, "runnersUp": top[1:], "considered": len(cs)}
	kindLog, title := "assign", fmt.Sprintf("وزّعت %s على %s (%.0f نقطة)", code, best.Name, best.Score)
	if reassign {
		kindLog, title = "reassign", fmt.Sprintf("نقلت %s لـ%s — الموظف السابق ما استلمها", code, best.Name)
	}
	if best.Note != "" {
		title += " — " + best.Note
	}
	if err := s.assign(ctx, tx, nil, task, best.ID, why); err != nil {
		return "", err
	}
	_, err = recordAI(ctx, tx, kindLog, "info", title, "task", task, best.ID, why, "")
	return best.ID, err
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if strings.Trim(x, `"`) == v {
			return true
		}
	}
	return false
}

// ═══ ٩.١ و٩.٦ الجولة الدورية: يخطط، يوزّع، يراقب ═══

type SweepResult struct {
	Planned    int `json:"planned"`
	Assigned   int `json:"assigned"`
	Reminded   int `json:"reminded"`
	Reassigned int `json:"reassigned"`
	Escalated  int `json:"escalated"`
	Alerts     int `json:"alerts"`
}

const (
	remindAfter   = 2 * time.Hour  // ٩.٦ انطت وما استلمها ← تذكير
	reassignAfter = 6 * time.Hour  // ← تنتقل لغيره
	onSiteMax     = 8 * time.Hour  // بالموقع وما رفع تقرير
	readingMax    = 24 * time.Hour // مولدة شغالة بلا قراءة
	maxReassign   = 2              // بعدها تصعيد للمشرف
)

func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var r SweepResult
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('power.sweep'))`); err != nil {
			return err
		}
		var err error
		if r.Planned, err = s.planDue(ctx, tx); err != nil {
			return err
		}
		if r.Alerts, err = s.autoTasks(ctx, tx); err != nil {
			return err
		}
		if r.Assigned, err = s.dispatchOpen(ctx, tx); err != nil {
			return err
		}
		if r.Reminded, r.Reassigned, r.Escalated, err = s.watch(ctx, tx); err != nil {
			return err
		}
		n, err := s.watchAssets(ctx, tx)
		r.Alerts += n
		return err
	})
	return r, err
}

// planDue ٩.١ الخطط اللي حل موعدها (بالأيام أو بساعات التشغيل) ← مهمة (مرة لكل دورة).
func (s *Service) planDue(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT p.id, p.title, p.checklist_id, c.kind, p.generator_id, p.panel_id, p.breaker_id, p.priority, p.lead_days,
		to_char(p.next_due_on, 'YYYY-MM-DD'), p.every_hours, COALESCE(p.last_done_hours, 0)::float8, COALESCE(g.run_hours, 0)::float8
		FROM power_plans p JOIN power_checklists c ON c.id = p.checklist_id AND c.active LEFT JOIN power_generators g ON g.id = p.generator_id
		WHERE p.active AND ((p.next_due_on IS NOT NULL AND p.next_due_on - p.lead_days <= $1::date)
			OR (p.every_hours IS NOT NULL AND COALESCE(p.last_done_hours, 0) + p.every_hours - g.run_hours <= GREATEST(p.every_hours * 0.1, 10)))`, s.today())
	if err != nil {
		return 0, err
	}
	type due struct {
		id, title, cl, kind  string
		gen, pnl, brk, on    sql.NullString
		prio                 string
		lead                 int
		everyH               sql.NullInt64
		lastH, runH          float64
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.title, &d.cl, &d.kind, &d.gen, &d.pnl, &d.brk, &d.prio, &d.lead, &d.on, &d.everyH, &d.lastH, &d.runH); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, d)
	}
	rows.Close()
	n := 0
	for _, d := range list {
		var cycle string
		var dueAt time.Time
		why := map[string]any{"rule": "POWER ٩.١ الخطة حل موعدها", "plan": d.title}
		if d.everyH.Valid && d.lastH+float64(d.everyH.Int64)-d.runH <= math.Max(float64(d.everyH.Int64)*0.1, 10) {
			at := d.lastH + float64(d.everyH.Int64)
			cycle = "h:" + fmtH(at)
			dueAt = s.now().Add(48 * time.Hour)
			why["dueAtHours"], why["runHours"] = at, d.runH
		} else if d.on.Valid {
			cycle = "d:" + d.on.String
			day, _ := clock.ParseDay(d.on.String)
			dueAt = time.Date(day.Year(), day.Month(), day.Day(), 16, 0, 0, 0, clock.Baghdad) // 4 العصر بتوقيت بغداد يوم الموعد
			if dueAt.Before(s.now()) {
				dueAt = s.now().Add(8 * time.Hour)
			}
			why["dueOn"] = d.on.String
		} else {
			continue
		}
		id, err := s.insertTask(ctx, tx, nil, TaskIn{Kind: d.kind, Title: d.title, GeneratorID: d.gen.String, PanelID: d.pnl.String, BreakerID: d.brk.String,
			ChecklistID: d.cl, Priority: d.prio, planID: d.id, planCycle: cycle}, dueAt)
		if err != nil {
			return n, err
		}
		if strings.HasPrefix(cycle, "d:") { // الموعد الجاي يتقدّم من تنفتح المهمة — حتى التأخير ما يوقف الدورة
			if _, err := tx.ExecContext(ctx, `UPDATE power_plans SET next_due_on = CASE WHEN next_due_on < $2::date THEN $2::date ELSE next_due_on END + every_days WHERE id = $1`, d.id, s.today()); err != nil {
				return n, err
			}
		}
		if id == "" {
			continue
		}
		n++
		if _, err := recordAI(ctx, tx, "plan", "info", "فتحت مهمة من الخطة: "+d.title, "task", id, "", why, ""); err != nil {
			return n, err
		}
	}
	return n, nil
}

// autoTasks ٩.٦ مهام يفتحها الذكاء: الدهن فات (بلا خطة ساعات)، الوقود واطي.
func (s *Service) autoTasks(ctx context.Context, tx *sql.Tx) (int, error) {
	n := 0
	var cl sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT id FROM power_checklists WHERE code = 'gen_service_250' AND active`).Scan(&cl); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.id, g.code || ' ' || g.name, g.run_hours::float8,
		g.oil_interval_h - (g.run_hours - COALESCE((SELECT max(fl.run_hours) FROM power_fuel_logs fl WHERE fl.generator_id = g.id AND fl.kind = 'oil_change' AND fl.voided_at IS NULL), 0))::float8,
		(SELECT r.fuel_pct FROM power_readings r WHERE r.generator_id = g.id AND r.voided_at IS NULL ORDER BY r.at DESC LIMIT 1),
		(SELECT r.id FROM power_readings r WHERE r.generator_id = g.id AND r.voided_at IS NULL ORDER BY r.at DESC LIMIT 1),
		EXISTS (SELECT 1 FROM power_plans p WHERE p.generator_id = g.id AND p.active AND p.every_hours IS NOT NULL),
		EXISTS (SELECT 1 FROM power_tasks t WHERE t.generator_id = g.id AND t.kind = 'maintenance' AND t.status NOT IN ('approved','cancelled')),
		EXISTS (SELECT 1 FROM power_tasks t WHERE t.generator_id = g.id AND t.kind = 'fuel' AND t.status NOT IN ('approved','cancelled'))
		FROM power_generators g WHERE g.active`)
	if err != nil {
		return 0, err
	}
	type gen struct {
		id, name                     string
		hours                        float64
		oilLeft                      float64
		fuel                         sql.NullInt64
		reading                      sql.NullString
		hasPlan, hasMaint, hasFuelTk bool
	}
	var gs []gen
	for rows.Next() {
		var g gen
		if err := rows.Scan(&g.id, &g.name, &g.hours, &g.oilLeft, &g.fuel, &g.reading, &g.hasPlan, &g.hasMaint, &g.hasFuelTk); err != nil {
			rows.Close()
			return 0, err
		}
		gs = append(gs, g)
	}
	rows.Close()
	for _, g := range gs {
		if g.oilLeft <= 0 && !g.hasPlan && !g.hasMaint && cl.Valid {
			id, err := s.insertTask(ctx, tx, nil, TaskIn{Kind: "maintenance", Title: "تبديل دهن وفلاتر — " + g.name + " (فات " + fmtH(-g.oilLeft) + " ساعة)", GeneratorID: g.id, ChecklistID: cl.String, Priority: "high"}, s.now().Add(24*time.Hour))
			if err != nil {
				return n, err
			}
			n++
			if _, err := recordAI(ctx, tx, "plan", "warn", g.name+": تبديل الدهن فات ← فتحت مهمة صيانة", "task", id, "", map[string]any{"rule": "POWER ٥.٢ الدهن كل oil_interval_h ساعة", "runHours": g.hours, "overBy": -g.oilLeft}, ""); err != nil {
				return n, err
			}
		}
		if g.fuel.Valid && g.fuel.Int64 < 25 && !g.hasFuelTk {
			key := "lowfuel:" + g.reading.String
			var seen bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_ai_log WHERE event_key = $1)`, key).Scan(&seen); err != nil {
				return n, err
			}
			if seen {
				continue
			}
			id, err := s.insertTask(ctx, tx, nil, TaskIn{Kind: "fuel", Title: fmt.Sprintf("تعبئة وقود — %s (%d٪)", g.name, g.fuel.Int64), GeneratorID: g.id, Priority: "high"}, s.now().Add(12*time.Hour))
			if err != nil {
				return n, err
			}
			n++
			if _, err := recordAI(ctx, tx, "plan", "warn", fmt.Sprintf("%s: الوقود %d٪ ← فتحت مهمة تعبئة", g.name, g.fuel.Int64), "task", id, "", map[string]any{"rule": "POWER ٥.٤ الوقود أقل من 25٪", "fuelPct": g.fuel.Int64}, key); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

func (s *Service) dispatchOpen(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM power_tasks WHERE status = 'open' ORDER BY CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, due_at LIMIT 200`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		who, err := s.dispatchOne(ctx, tx, id)
		if err != nil {
			return n, err
		}
		if who != "" {
			n++
		}
	}
	return n, nil
}

// watch ٩.٦ مراقبة الكادر: ما استلم ← تذكير ثم نقل؛ فات الموعد ← تصعيد؛ بالموقع طويل بلا تقرير.
func (s *Service) watch(ctx context.Context, tx *sql.Tx) (reminded, reassigned, escalated int, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT t.id, t.code, t.title, t.kind, t.priority, t.site_id, t.status, t.assigned_to, a.display_name, t.assigned_at, t.arrived_at, t.due_at, t.reminded_at,
		t.generator_id IS NOT NULL, (t.panel_id IS NOT NULL OR t.breaker_id IS NOT NULL), t.declined_by::text
		FROM power_tasks t LEFT JOIN accounts a ON a.id = t.assigned_to WHERE t.status IN ('open','assigned','accepted','on_site','returned')`)
	if err != nil {
		return
	}
	type row struct {
		id, code, title, kind, prio, site, status string
		to, name                                  sql.NullString
		asg, arr                                  sql.NullTime
		due                                       time.Time
		rem                                       sql.NullTime
		gen, elec                                 bool
		declined                                  string
	}
	var list []row
	for rows.Next() {
		var x row
		if err = rows.Scan(&x.id, &x.code, &x.title, &x.kind, &x.prio, &x.site, &x.status, &x.to, &x.name, &x.asg, &x.arr, &x.due, &x.rem, &x.gen, &x.elec, &x.declined); err != nil {
			rows.Close()
			return
		}
		list = append(list, x)
	}
	rows.Close()
	now := s.now()
	disp, err := s.holders(ctx, tx, ActDispatch)
	if err != nil {
		return
	}
	for _, x := range list {
		if x.status == "assigned" && x.asg.Valid {
			wait := now.Sub(x.asg.Time)
			if wait >= reassignAfter {
				// انتقلت مرتين وبعدها ما أحد استلمها = المشكلة مو بالموظف: تتصعّد للمشرف وتبقى وياه
				var moved int
				if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM power_ai_log WHERE kind = 'reassign' AND target_id::text = $1`, x.id).Scan(&moved); err != nil {
					return
				}
				if moved >= maxReassign {
					var ok bool
					if ok, err = recordAI(ctx, tx, "escalate", "danger", "المهمة "+x.code+" انتقلت "+itoa(moved)+" مرات وما أحد استلمها — تحتاج قرار المشرف", "task", x.id, x.to.String,
						map[string]any{"rule": "POWER ٩.٦ بعد نقلتين بلا استلام: تصعيد بدل النقل", "moves": moved, "waiting": wait.String()}, "reassign-max:"+x.id); err != nil {
						return
					}
					if ok {
						escalated++
						var to []string
						if to, err = s.holders(ctx, tx, ActDispatch); err != nil {
							return
						}
						if err = notify(ctx, tx, to, "🚩 المهمة "+x.code+" ما أحد استلمها بعد نقلتين", "/admin/power?tab=tasks", "power-stuck:"+x.id, true); err != nil {
							return
						}
					}
					continue
				}
				var who string
				if who, err = s.pick(ctx, tx, x.id, x.code, x.kind, x.prio, x.site, x.gen, x.elec, parsePgArray(x.declined), x.to.String, x.due, true); err != nil {
					return
				}
				if who != "" {
					reassigned++
					continue
				}
			} else if wait >= remindAfter && !x.rem.Valid {
				if _, err = tx.ExecContext(ctx, `UPDATE power_tasks SET reminded_at = power_now() WHERE id = $1`, x.id); err != nil {
					return
				}
				if err = notify(ctx, tx, []string{x.to.String}, "⏰ تذكير: المهمة "+x.code+" تنتظر استلامك من "+humanDur(wait), "/me/power", "power-remind:"+x.id, true); err != nil {
					return
				}
				if _, err = recordAI(ctx, tx, "remind", "info", "ذكّرت "+x.name.String+" بالمهمة "+x.code+" (ما استلمها "+humanDur(wait)+")", "task", x.id, x.to.String,
					map[string]any{"rule": "POWER ٩.٦ ما استلم خلال ساعتين ← تذكير، وبعد 6 ساعات تنتقل", "waiting": wait.String()}, "remind:"+x.id+":"+x.asg.Time.Format(time.RFC3339)); err != nil {
					return
				}
				reminded++
			}
		}
		if x.status == "on_site" && x.arr.Valid && now.Sub(x.arr.Time) > onSiteMax {
			var ok bool
			if ok, err = recordAI(ctx, tx, "escalate", "warn", x.name.String+" بالموقع من "+humanDur(now.Sub(x.arr.Time))+" وما رفع تقرير "+x.code, "task", x.id, x.to.String,
				map[string]any{"rule": "POWER ٩.٦ بالموقع أكثر من 8 ساعات بلا تقرير", "arrivedAt": x.arr.Time}, "onsite:"+x.id); err != nil {
				return
			}
			if ok {
				escalated++
				if err = notify(ctx, tx, disp, "🕓 "+x.code+": بالموقع من "+humanDur(now.Sub(x.arr.Time))+" بلا تقرير", "/admin/power?tab=tasks", "power-onsite:"+x.id, false); err != nil {
					return
				}
			}
		}
		if x.due.Before(now) {
			who := "ماكو أحد"
			if x.name.Valid {
				who = x.name.String
			}
			var ok bool
			if ok, err = recordAI(ctx, tx, "escalate", "danger", "فات موعد "+x.code+" ("+TaskStatusAr[x.status]+" — "+who+")", "task", x.id, x.to.String,
				map[string]any{"rule": "POWER ٩.٦ فات الموعد ← تصعيد للمشرف", "dueAt": x.due, "status": x.status}, "overdue:"+x.id); err != nil {
				return
			}
			if ok {
				escalated++
				to := append([]string{}, disp...)
				if x.to.Valid {
					to = append(to, x.to.String)
				}
				if err = notify(ctx, tx, to, "🔴 فات موعد المهمة "+x.code+": "+cut(x.title, 60), "/admin/power?tab=tasks", "power-overdue:"+x.id, true); err != nil {
					return
				}
			}
		}
	}
	return
}

// watchAssets ٩.٦ مراقبة الأجهزة: مولدة شغالة بلا قراءة، قطع تحت الحد، عطل حرج بلا أحد بالموقع.
func (s *Service) watchAssets(ctx context.Context, tx *sql.Tx) (int, error) {
	n := 0
	day := clock.Format(s.today())
	disp, err := s.holders(ctx, tx, ActDispatch)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.id, g.code || ' ' || g.name, (SELECT max(at) FROM power_readings r WHERE r.generator_id = g.id AND r.voided_at IS NULL)
		FROM power_generators g WHERE g.active AND g.status = 'running'`)
	if err != nil {
		return 0, err
	}
	type gr struct {
		id, name string
		last     sql.NullTime
	}
	var gs []gr
	for rows.Next() {
		var g gr
		if err := rows.Scan(&g.id, &g.name, &g.last); err != nil {
			rows.Close()
			return 0, err
		}
		gs = append(gs, g)
	}
	rows.Close()
	for _, g := range gs {
		if g.last.Valid && s.now().Sub(g.last.Time) < readingMax {
			continue
		}
		ok, err := recordAI(ctx, tx, "alert", "warn", g.name+": شغالة وما انسجلت قراءة من 24 ساعة", "generator", g.id, "",
			map[string]any{"rule": "POWER ٤.٣ المولدة الشغالة تنقرا كل يوم", "lastReading": g.last.Time}, "noreading:"+g.id+":"+day)
		if err != nil {
			return n, err
		}
		if ok {
			n++
			if err := notify(ctx, tx, disp, "📟 "+g.name+": ماكو قراءة من 24 ساعة", "/admin/power?tab=generators", "power-noreading:"+g.id+":"+day, false); err != nil {
				return n, err
			}
		}
	}
	// القطع تحت الحد الأدنى ← سلاسل التوريد (مرة باليوم)
	sup, err := s.holders(ctx, tx, ActSupply)
	if err != nil {
		return n, err
	}
	var low []string
	pr, err := tx.QueryContext(ctx, `SELECT name || ' (' || qty::text || ' ' || unit || ')' FROM power_parts WHERE active AND qty < min_qty ORDER BY name`)
	if err != nil {
		return n, err
	}
	for pr.Next() {
		var v string
		if err := pr.Scan(&v); err != nil {
			pr.Close()
			return n, err
		}
		low = append(low, v)
	}
	pr.Close()
	if len(low) > 0 {
		ok, err := recordAI(ctx, tx, "alert", "warn", fmt.Sprintf("%d قطعة تحت الحد الأدنى: %s", len(low), strings.Join(low, "، ")), "", "", "",
			map[string]any{"rule": "POWER ٨ مخزن القطع: الكمية < الحد الأدنى", "parts": low}, "lowparts:"+day)
		if err != nil {
			return n, err
		}
		if ok {
			n++
			if err := notify(ctx, tx, sup, fmt.Sprintf("📦 %d قطعة غيار تحت الحد — اطلب توريد", len(low)), "/admin/power?tab=supply", "power-lowparts:"+day, false); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}
