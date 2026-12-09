package main

// المحاكاة: طابور أحداث بوقت مضبوط (دقيقة بدقيقة). كل حدث يمشي بخدمة power نفسها، فكل قاعدة وقيد وتقييم
// وتوزيع للذكاء يصير مثل الحقيقة — الفرق الوحيد إن الساعة مقدّمة.

import (
	"bytes"
	"container/heap"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"log"
	"math"
	"strings"
	"time"

	"alamani/internal/apps/power"
	"alamani/internal/platform/clock"
)

type event struct {
	at  time.Time
	seq int
	fn  func()
}

type queue []*event

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	if q[i].at.Equal(q[j].at) {
		return q[i].seq < q[j].seq
	}
	return q[i].at.Before(q[j].at)
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)   { *q = append(*q, x.(*event)) }
func (q *queue) Pop() any     { o := *q; n := len(o); e := o[n-1]; *q = o[:n-1]; return e }

var (
	evq   queue
	seq   int
	endAt time.Time
)

func schedule(t time.Time, fn func()) {
	if t.Before(clk) {
		t = clk
	}
	if t.After(endAt) {
		return
	}
	seq++
	heap.Push(&evq, &event{at: t, seq: seq, fn: fn})
}

// ─── حالة كل مهمة عند الفني (حتى ما يتكرر الحدث) ───

type tstate struct {
	decided, ignore, accepting, going, submitting, resubmit bool
	startAt                                                 time.Time
}

var (
	tstates   = map[string]*tstate{}
	genByID   = map[string]*gen{}
	clByID    = map[string]power.Checklist{}
	lastAns   = map[string]map[string]power.Answer{}
	returned  = map[string]bool{}
	faultPlan = map[string]repairScript{} // رمز العطل ← شنو يصير بالتصليح
	downGen   = map[string]bool{}
	hold      = map[string]bool{}
	photoN    int
)

type repairScript struct {
	fixed             bool
	rootCause, action string
	part              string
	qty               float64
}

var repairByCategory = map[string]repairScript{
	"battery_starter":  {true, "البطارية ضعيفة (عمرها أكثر من 3 سنين) والأقطاب مأكسدة", "تبديل البطارية بوحدة جديدة 150 أمبير وتنظيف الأقطاب وفحص الشاحن (13.6 فولت)", "battery", 1},
	"overload":         {true, "حمل زايد على الخط — مشتركين جدد انربطوا بلا توزيع", "إعادة توزيع الأحمال بين الفازات ونقل 12 مشترك للخط الثالث؛ التيار نزل من 265 إلى 190 أمبير", "", 0},
	"nuisance_trip":    {true, "براغي القاطع رخوة وتسخن", "شد البراغي بالعزم وتنظيف الوصلات وفحص حراري بعدها", "", 0},
	"earth_fault":      {true, "تسريب أرضي من سرير رقم 4 (كيبل الجهاز مقشور)", "عزل الجهاز وتبديل الكيبل، وتبديل الـRCBO لأن زر الاختبار ما يفصل بثبات", "rcbo", 1},
	"short_circuit":    {true, "كيبل محترق بعلبة التوصيل تحت السلم الكهربائي (رطوبة)", "تبديل 6 متر كيبل وعلبة توصيل محكمة ضد الماي وفحص العزل 500 ميغا أوم", "", 0},
	"overheat":         {false, "الرادييتر مسدود بالعجاج ومضخة الماي تسرب", "نظّفت الرادييتر من برا مؤقتاً — يحتاج ورشة لتبديل المضخة وغسل الرادييتر", "coolant", 20},
	"avr_voltage":      {false, "منظم الفولتية (AVR) عاطل", "ثبّتت الفولتية يدوياً مؤقتاً — يحتاج AVR جديد أو لف من الورشة", "", 0},
	"no_start":         {false, "ماكو كاز يوصل للبخاخات — احتمال مضخة الضخ الأولي", "نفّست المنظومة وما اشتغلت — يحتاج فني بخاخات", "", 0},
	"low_oil_pressure": {true, "مستوى الدهن واطي بسبب تسريب من حلقة الفلتر", "تبديل الحلقة وتكميل الدهن 6 لتر", "oil", 6},
}

func simulate(days int) {
	endAt = time.Now()
	for _, g := range gens {
		genByID[g.id] = g
	}
	cls, err := svc.Checklists(ctx, "")
	must(err, "القوائم")
	for _, c := range cls {
		clByID[c.ID] = c
	}
	set(at(0, 0, 0))
	running = true
	fmt.Printf("🎬 المحاكاة من %s لحد هسه (%d يوم)…\n", clock.Format(clock.Day(start)), days)

	for d := 0; d <= days; d++ {
		d := d
		for _, h := range []int{6, 10, 14, 18, 22} {
			schedule(at(d, h, 0), sweep)
		}
		schedule(at(d, 9, 0), review)
		if d < days-1 {
			schedule(at(d, 17, 30), review) // آخر يوم: تقارير العصر تبقى تنتظر المشرف
		}
		schedule(at(d, 10, 15), supplyCheck)
		schedule(at(d, 8, 45), fuelCheck)
		for m := 0; m < 24*60; m += 15 {
			schedule(at(d, 0, 0).Add(time.Duration(m)*time.Minute), accrue)
		}
		for m := 6*60 + 30; m <= 23*60; m += 15 {
			for _, t := range techs {
				t := t
				schedule(at(d, 0, 0).Add(time.Duration(m)*time.Minute+time.Duration(rng.Intn(5))*time.Minute), func() { poll(t) })
			}
		}
		// القراءات اليومية (دفتر المشغّل)
		schedule(at(d, 20, rng.Intn(40)), func() { reading("hus1", techs[0]); reading("hus2", techs[0]) })
		schedule(at(d, 20, 30+rng.Intn(20)), func() { reading("muw1", techs[1]) })
		if chance(0.8) {
			schedule(at(d, 13, rng.Intn(50)), func() { reading("hq1", techs[3]); reading("mall1", techs[3]) })
		}
		if d%2 == 0 {
			schedule(at(d, 11, rng.Intn(50)), func() { reading("hosp1", techs[2]) })
		}
		script(d, days)
	}
	for evq.Len() > 0 {
		e := heap.Pop(&evq).(*event)
		set(e.at)
		e.fn()
	}
	// نهاية المحاكاة: الإشعارات القديمة مقروءة، وبعدها دورة ذكاء بالوقت الحقيقي
	if _, err := conn.ExecContext(ctx, `UPDATE notifications SET read_at = now() WHERE category = 'power' AND read_at IS NULL`); err != nil {
		log.Printf("⚠️ الإشعارات: %v", err)
	}
	set(time.Now())
	sweep()
}

// ─── الساعة: ساعات التشغيل والوقود يمشون كل ربع ساعة ───

func accrue() {
	for _, g := range gens {
		if downGen[g.key] {
			continue
		}
		hours := g.hoursPerDay / 96 * between(0.85, 1.15)
		if g.key == "hus2" && downGen["hus1"] {
			hours *= 1.3 // الثانية تشيل الحمل
		}
		g.runHours += hours
		g.level -= hours * g.lph * between(0.72, 0.86)
		if g.level < g.tankL*0.06 {
			g.level = g.tankL * 0.06
		}
	}
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }

func reading(key string, t *tech) {
	g := gens[key]
	if downGen[key] {
		return
	}
	status := "standby"
	load := int(between(35, 60))
	if g.hoursPerDay >= 12 {
		status, load = "running", int(between(55, 82))
	}
	in := power.ReadingIn{GeneratorID: g.id, RunHours: r1(g.runHours), FuelPct: ip(int(g.level / g.tankL * 100)), LoadPct: ip(load),
		Voltage: f(r1(between(224, 234))), Freq: f(r1(between(49.8, 50.2))), OilBar: f(r1(between(3.1, 4.2))), CoolantC: ip(int(between(80, 91))),
		BatteryV: f(r1(between(13.2, 13.7))), Status: status}
	kwh := g.runHours * g.lph * 3.1
	in.KWh = f(math.Round(kwh))
	if key == "hus1" && clk.After(at(11, 0, 0)) && clk.Before(at(12, 23, 59)) {
		in.CoolantC = ip(96 + rng.Intn(3)) // قبل العطل: الحرارة تصعد
	}
	if _, flags, err := svc.AddReading(ctx, t.actor, power.ActField, in); soft(err, "قراءة") {
		stats["قراءات"]++
		if len(flags) > 0 {
			stats["قراءات بيها تنبيه"]++
		}
	}
}

// fuelCheck الصبح: اللي خزانها تحت الثلث تتعبّى (المشرف يطلب التنكر والفني يستلم ويسجّل).
func fuelCheck() {
	for _, k := range []string{"hus1", "hus2", "muw1", "hq1", "hosp1", "mall1"} {
		if g := gens[k]; g.level < g.tankL*0.33 {
			fill(g, techs[1])
		}
	}
}

func fill(g *gen, by *tech) {
	if g.theftDay > 0 && clk.After(at(g.theftDay, 0, 0)) {
		g.level -= 620 // اختفى من الخزان قبل التعبئة — الذكاء لازم يمسكه
		if g.level < 0 {
			g.level = 0
		}
		g.theftDay = 0
	}
	liters := math.Round((g.tankL*0.95-g.level)/10) * 10
	if liters < 50 {
		return
	}
	supKey, price := "fuel1", int64(900)
	if chance(0.45) {
		supKey, price = "fuel2", 400 // الحصة الحكومية
	}
	h := r1(g.runHours)
	_, anomaly, err := svc.AddFuel(ctx, by.actor, power.ActField, power.FuelIn{GeneratorID: g.id, Kind: "fuel", Liters: liters, Cost: int64(liters) * price, SupplierID: suppliers[supKey],
		ReceiptNo: fmt.Sprintf("%d", 40000+rng.Intn(9000)), RunHours: &h})
	if soft(err, "وقود") {
		g.level += liters
		stats["تعبئات وقود"]++
		if anomaly != "" {
			stats["استهلاك غير طبيعي (الذكاء)"]++
		}
	}
}

func sweep() {
	r, err := svc.Sweep(ctx)
	if !soft(err, "دورة الذكاء") {
		log.Printf("⚠️ دورة الذكاء %s: %v", clk.Format("01-02 15:04"), err)
		return
	}
	stats["ذكاء: مهام من الخطط"] += r.Planned
	stats["ذكاء: توزيع"] += r.Assigned
	stats["ذكاء: تذكير"] += r.Reminded
	stats["ذكاء: نقل لفني ثاني"] += r.Reassigned
	stats["ذكاء: تصعيد"] += r.Escalated
	stats["ذكاء: تنبيهات"] += r.Alerts
}

// ─── الفني ───

func working(now time.Time, urgent bool) bool {
	h := now.In(clock.Baghdad).Hour()
	if urgent {
		return h >= 7 && h < 23
	}
	return h >= 8 && h < 19
}

func poll(t *tech) {
	tasks, err := svc.Tasks(ctx, power.TaskFilter{Status: "active", Assignee: t.id})
	if err != nil {
		log.Printf("⚠️ مهام %s: %v", t.user, err)
		return
	}
	for _, k := range tasks {
		k := k
		sk := k.ID + "|" + t.id // الحالة لكل فني على المهمة (إذا انتقلت لغيره يبدي من جديد)
		st := tstates[sk]
		if st == nil {
			st = &tstate{}
			tstates[sk] = st
		}
		urgent := k.Priority == "urgent" || (k.Kind == "repair" && k.Priority == "high")
		switch k.Status {
		case "assigned":
			if !st.decided {
				st.decided = true
				if !urgent && chance(t.ignoreProb) {
					st.ignore = true // ما يشوف المهمة — الذكاء يذكّره وبعدها ينقلها
					stats["فني ما استلم (تجاهل)"]++
				} else if !urgent && chance(t.declineP) {
					if soft(svc.Step(ctx, t.actor, k.ID, "decline", nil, nil, "عندي شغلة بموقع بعيد هسه وما ألحق اليوم"), "اعتذار") {
						stats["اعتذار عن مهمة"]++
					}
					continue
				}
			}
			if st.ignore || st.accepting || !working(clk, true) {
				continue
			}
			st.accepting = true
			delay := time.Duration(t.acceptMin[0]+rng.Intn(t.acceptMin[1]-t.acceptMin[0]+1)) * time.Minute
			if urgent {
				delay /= 3
			}
			schedule(clk.Add(delay), func() {
				st.accepting = false
				if soft(svc.Step(ctx, t.actor, k.ID, "accept", nil, nil, ""), "استلام") {
					stats["استلام مهمة"]++
				}
			})
		case "accepted":
			if st.going || t.busyUntil.After(clk) {
				continue
			}
			if st.startAt.IsZero() {
				st.startAt = clk
				if !urgent && chance(t.lateProb) {
					n := clk.AddDate(0, 0, 1)
					st.startAt = time.Date(n.Year(), n.Month(), n.Day(), 9+rng.Intn(3), rng.Intn(60), 0, 0, clock.Baghdad)
					stats["فني أجّل الشغل لباچر"]++
				}
			}
			if clk.Before(st.startAt) || !working(clk, urgent) {
				continue
			}
			st.going = true
			travel := time.Duration(15+rng.Intn(35)) * time.Minute
			t.busyUntil = clk.Add(travel + 3*time.Hour)
			schedule(clk.Add(travel), func() { arrive(t, k, st) })
		case "on_site":
			if !st.submitting && !st.going { // وصل قبل (بعد إعادة تشغيل) — يكمّل
				st.submitting = true
				schedule(clk.Add(20*time.Minute), func() { submit(t, k, false) })
			}
		case "returned":
			if st.resubmit || !working(clk, false) {
				continue
			}
			st.resubmit = true
			schedule(clk.Add(time.Duration(30+rng.Intn(120))*time.Minute), func() {
				submit(t, k, true)
				st.resubmit = false
			})
		}
	}
}

func near(lat, lng float64, far bool) (*float64, *float64) {
	if far {
		return f(lat + 0.021), f(lng - 0.012) // ~2.6 كم
	}
	return f(lat + between(-0.0004, 0.0004)), f(lng + between(-0.0004, 0.0004))
}

func arrive(t *tech, k power.Task, st *tstate) {
	var la, ln *float64
	if k.SiteLat != nil {
		la, ln = near(*k.SiteLat, *k.SiteLng, false)
	}
	if !soft(svc.Step(ctx, t.actor, k.ID, "arrive", la, ln, ""), "وصول") {
		st.going = false
		t.busyUntil = clk
		return
	}
	stats["وصول للموقع"]++
	min := 15
	if k.ChecklistID != nil {
		min = clByID[*k.ChecklistID].MinMinutes
	} else if k.Kind == "fuel" || k.Kind == "reading" {
		min = 5
	}
	dur := time.Duration(float64(min)*between(t.siteFactor[0], t.siteFactor[1])*float64(time.Minute)) + time.Duration(rng.Intn(4))*time.Minute
	if k.Kind == "repair" {
		dur = time.Duration(40+rng.Intn(100)) * time.Minute
	}
	t.busyUntil = clk.Add(dur + 10*time.Minute)
	st.submitting = true
	if k.FaultCode != nil && hold[*k.FaultCode] {
		return // التصليح بعده شغال بالموقع (آخر يوم)
	}
	schedule(clk.Add(dur), func() { submit(t, k, false); st.going = false })
}

// ─── التقرير ───

// عيوب مكتوبة بالسيناريو: البند يطلع فاشل بهالمولدة بهالفترة.
type defect struct {
	gen, checklist, item, note string
	from, to                   int
}

var defects = []defect{
	{"hus1", "gen_weekly", "radiator_fins", "زعانف الرادييتر مسدودة عجاج من الجهة الخلفية — تحتاج غسل", 9, 12},
	{"hus1", "gen_daily", "surroundings", "أكياس وكراتين مكدسة يم فتحة الهوا — شلتها", 10, 11},
	{"hus2", "gen_daily", "leaks", "نضح كاز خفيف من وصلة الفلتر — شديت الكلبس", 20, 20},
	{"muw1", "gen_weekly", "belts", "سير المروحة بيه تشققات — ينطلب سير جديد", 14, 16},
	{"hq1", "gen_daily", "air_filter", "المؤشر أحمر — فلتر الهوا لازم يتبدل", 6, 8},
}

func defectFor(g *gen, cl power.Checklist, item string) (bool, string) {
	if g == nil {
		return false, ""
	}
	d := int(clk.Sub(start).Hours() / 24)
	for _, x := range defects {
		if x.gen == g.key && x.checklist == cl.Code && x.item == item && d >= x.from && d <= x.to {
			return true, x.note
		}
	}
	return false, ""
}

func value(it power.Item, g *gen) float64 {
	switch it.Code {
	case "fuel_level":
		if g != nil {
			return math.Round(g.level / g.tankL * 100)
		}
	case "battery_v":
		return r1(between(12.4, 12.8))
	case "run_hours":
		if g != nil {
			return r1(g.runHours)
		}
	case "load_pct":
		return math.Round(between(45, 78))
	case "run_minutes":
		return float64(30 + rng.Intn(20))
	case "oil_pressure":
		return r1(between(3.0, 4.3))
	case "coolant_temp":
		return math.Round(between(79, 92))
	case "voltage", "voltage_l1", "voltage_l2", "voltage_l3":
		return math.Round(between(222, 236))
	case "freq":
		return r1(between(49.8, 50.2))
	case "oil_liters":
		if g != nil {
			return math.Round(g.lph * 0.8)
		}
	case "insulation":
		return math.Round(between(300, 1800))
	case "contact_res":
		return math.Round(between(45, 110))
	case "rcd_trip_ms":
		return math.Round(between(14, 38))
	case "load_current":
		return math.Round(between(20, 140))
	case "tripped_count":
		return 0
	}
	lo, hi := 0.0, 100.0
	if it.Min != nil {
		lo = *it.Min
	}
	if it.Max != nil && *it.Max < 100000 {
		hi = *it.Max
	}
	return math.Round(between(lo, lo+(hi-lo)*0.6))
}

func submit(t *tech, k power.Task, again bool) {
	var g *gen
	if k.GeneratorID != nil {
		g = genByID[*k.GeneratorID]
	}
	in := power.ReportIn{Answers: map[string]power.Answer{}}
	minPhotos := 1
	var cl power.Checklist
	var key string
	failedItem := ""
	if k.ChecklistID != nil {
		cl = clByID[*k.ChecklistID]
		minPhotos = cl.MinPhotos
		key = cl.ID + "|" + strings.Join([]string{deref(k.GeneratorID), deref(k.PanelID), deref(k.BreakerID)}, "")
		sloppy := t.level == 1 && !again
		if prev := lastAns[key]; sloppy && prev != nil && chance(0.3) {
			for c, a := range prev {
				in.Answers[c] = a // نسخ التقرير السابق بلا فحص
			}
			stats["نسخ تقرير سابق (فني)"]++
		} else {
			for _, it := range cl.Items {
				if sloppy && !it.Critical && chance(0.12) {
					continue // بند ما انجاوب
				}
				a := power.Answer{}
				switch it.Type {
				case "check":
					ok := true
					if bad, note := defectFor(g, cl, it.Code); bad {
						ok = false
						a.Note = note
						failedItem = it.Code
					} else if !it.Critical && chance(0.025) {
						ok = false
						if chance(t.notes) {
							a.Note = "يحتاج متابعة — بلّغت المشرف"
						}
						failedItem = it.Code
					}
					a.OK = &ok
				case "number":
					v := value(it, g)
					a.Value = &v
				case "text":
					if chance(0.3) {
						a.Text = "ما انأخذت عينة هالمرة"
					}
				}
				in.Answers[it.Code] = a
			}
		}
		if t.level >= 2 || again {
			lastAns[key] = in.Answers
		} else if lastAns[key] == nil {
			lastAns[key] = in.Answers
		}
	}
	if g != nil {
		h := r1(g.runHours)
		if t.level == 1 && !again && chance(0.15) {
			h = r1(g.runHours - between(8, 30)) // قرا العداد غلط
		}
		in.RunHours = &h
		if a, ok := in.Answers["run_hours"]; ok && a.Value != nil {
			*a.Value = h
		}
	}
	switch k.Kind {
	case "fuel":
		if g != nil {
			before := g.level
			fill(g, t)
			in.Notes = fmt.Sprintf("عبّيت %.0f لتر — الخزان صار %.0f٪", g.level-before, g.level/g.tankL*100)
		}
	case "repair":
		minPhotos = 2
		rs := repairScript{true, "سبب العطل انفحص بالموقع", "انصلح العطل وتأكدت إن الجهاز يشتغل طبيعي", "", 0}
		if k.FaultCode != nil {
			if x, ok := faultPlan[*k.FaultCode]; ok {
				rs = x
			} else if f := faultByCode(*k.FaultCode); f != nil {
				if x, ok := repairByCategory[f.CategoryKey]; ok {
					rs = x
				}
			}
		}
		fixed := rs.fixed
		in.Fixed, in.RootCause, in.Resolution = &fixed, rs.rootCause, rs.action
		in.Notes = rs.action
		if rs.part != "" {
			soft(svc.UsePart(ctx, t.actor, power.ActField, power.UsePartIn{PartID: parts[rs.part], Qty: rs.qty, TaskID: k.ID, Note: "صرف على التصليح"}), "صرف قطعة")
		}
	default:
		if t.level >= 2 && chance(0.4) {
			in.Notes = []string{"كل شي طبيعي", "نظّفت المكان حول المولدة", "المشغّل بلّغ إن الحمل يزيد بالليل", "الفحص تمام — ماكو ملاحظات", "شديت براغي غطا اللوحة"}[rng.Intn(5)]
		}
		if failedItem != "" && in.Notes == "" {
			in.Notes = "بيه بند يحتاج متابعة — موضح بالصور"
		}
	}
	// صيانة 250 ساعة: صرف الفلاتر والدهن من المخزن
	if cl.Code == "gen_service_250" && g != nil && !again {
		soft(svc.UsePart(ctx, t.actor, power.ActField, power.UsePartIn{PartID: parts["oilf"], Qty: 1, TaskID: k.ID, GeneratorID: g.id}), "صرف فلتر")
		soft(svc.UsePart(ctx, t.actor, power.ActField, power.UsePartIn{PartID: parts["fuelf"], Qty: 2, TaskID: k.ID, GeneratorID: g.id}), "صرف فلتر")
		soft(svc.UsePart(ctx, t.actor, power.ActField, power.UsePartIn{PartID: parts["oil"], Qty: math.Round(g.lph * 0.8), TaskID: k.ID, GeneratorID: g.id}), "صرف دهن")
	}
	if k.SiteLat != nil {
		in.Lat, in.Lng = near(*k.SiteLat, *k.SiteLng, t.level == 1 && chance(0.12))
	}
	n := minPhotos + t.photoExtra
	if again {
		n = minPhotos + 1
	}
	if n < 0 {
		n = 0
	}
	var ph []power.Photo
	for i := 0; i < n; i++ {
		code := ""
		if i == 0 && failedItem != "" {
			code = failedItem
		}
		ph = append(ph, power.Photo{Name: fmt.Sprintf("IMG_%d.jpg", 1000+photoN), Body: bytes.NewReader(photo()), ItemCode: code})
	}
	if again {
		in.Notes = strings.TrimSpace(in.Notes + " — صححت حسب ملاحظة المشرف وصورت كل البنود")
	}
	_, ev, err := svc.SubmitReport(ctx, t.actor, k.ID, in, ph)
	if !soft(err, "رفع تقرير") {
		log.Printf("⚠️ تقرير %s (%s): %v", k.Code, t.user, err)
		return
	}
	stats["تقارير مرفوعة"]++
	stats["تقييم "+ev.GradeAr]++
	if g != nil && in.RunHours != nil && *in.RunHours > g.runHours {
		g.runHours = *in.RunHours
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func faultByCode(code string) *power.Fault {
	fs, err := svc.Faults(ctx, false, "")
	if err != nil {
		return nil
	}
	for i := range fs {
		if fs[i].Code == code {
			return &fs[i]
		}
	}
	return nil
}

// photo صورة JPEG وهمية (ألوان وأشكال) — بدل كاميرا الفني. كل وحدة غير.
func photo() []byte {
	photoN++
	w, h := 480, 360
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	base := color.RGBA{uint8(60 + rng.Intn(80)), uint8(60 + rng.Intn(80)), uint8(60 + rng.Intn(60)), 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8(rng.Intn(18))
			img.Set(x, y, color.RGBA{base.R + n + uint8(y/12), base.G + n, base.B + n + uint8(x/16), 255})
		}
	}
	for i := 0; i < 5; i++ {
		c := color.RGBA{uint8(rng.Intn(255)), uint8(rng.Intn(255)), uint8(rng.Intn(255)), 255}
		x0, y0 := rng.Intn(w-80), rng.Intn(h-60)
		for y := y0; y < y0+30+rng.Intn(60); y++ {
			for x := x0; x < x0+40+rng.Intn(80) && x < w; x++ {
				if y < h {
					img.Set(x, y, c)
				}
			}
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 55})
	return b.Bytes()
}

// ─── المشرف وسلاسل التوريد ───

func review() {
	rs, err := svc.Reports(ctx, true, "", "", "", 200)
	if err != nil {
		log.Printf("⚠️ التقارير: %v", err)
		return
	}
	for _, r := range rs {
		if r.AIScore < 65 && !returned[r.TaskID] {
			why := "التقرير ناقص: " + strings.Join(r.Flags, "، ") + " — كمّل البنود وصوّر كل شي ورجّع ارفعه"
			if soft(svc.Review(ctx, sup, r.ID, power.ReviewIn{Decision: "returned", Note: why}), "إرجاع") {
				returned[r.TaskID] = true
				stats["مشرف: إرجاع تقرير"]++
			}
			continue
		}
		if soft(svc.Review(ctx, sup, r.ID, power.ReviewIn{Decision: "approved"}), "قبول") {
			stats["مشرف: قبول تقرير"]++
		}
	}
}

func supplyCheck() {
	ps, err := svc.Parts(ctx)
	if err != nil {
		return
	}
	os, err := svc.Orders(ctx)
	if err != nil {
		return
	}
	pending := map[string]bool{}
	for _, o := range os {
		if o.Status == "requested" || o.Status == "ordered" {
			for _, l := range o.Lines {
				pending[l.PartID] = true
			}
		}
	}
	d := int(clk.Sub(start).Hours() / 24)
	for _, p := range ps {
		if !p.Low || pending[p.ID] {
			continue
		}
		supKey, lead := "rafidain", 3
		switch p.Category {
		case "oil", "cooling":
			supKey, lead = "noor", 2
		case "breaker":
			supKey, lead = "elec", 2
		}
		qty := math.Max(p.MinQty*2-p.Qty, 1)
		cost := int64(20000)
		if p.LastCost != nil {
			cost = *p.LastCost
		}
		order(supl, supKey, "parts", "إعادة تعبئة: "+p.Name, "", "", []power.OrderLine{{PartID: p.ID, Qty: math.Ceil(qty), UnitCost: cost}}, d, lead, 4+rng.Intn(2))
		pending[p.ID] = true
		stats["طلب تعبئة مخزن (نقص)"]++
	}
}

// ─── السيناريو: أحداث مكتوبة بأيام معينة ───

func script(d, days int) {
	b := brkKeys
	switch d {
	case 1:
		schedule(at(d, 11, 0), func() {
			order(supl, "fuel2", "fuel", "حصة الكاز الحكومية — الشهر الحالي", gens["hus1"].id, "", []power.OrderLine{{Name: "كاز (ديزل) حصة مولدات الأحياء", Qty: 12000, UnitCost: 400}}, d, 4, 4)
		})
	case 3:
		schedule(at(d, 10, 40), func() {
			fault(techs[1], power.FaultIn{SiteID: sites["hq"], GeneratorID: gens["hq1"].id, Domain: "generator", Category: "battery_starter", Nature: "intermittent", EquipmentState: "partial",
				Description: "المولدة تتأخر بالتشغيل والسلف يدور ببطء — البطارية 11.6 فولت الصبح"}, 2)
		})
	case 5, 6, 8:
		hh := map[int]int{5: 21, 6: 22, 8: 21}[d]
		schedule(at(d, hh, 10+rng.Intn(30)), func() {
			if soft2(svc.BreakerEvent(ctx, techs[0].actor, power.ActField, power.BreakerEventIn{BreakerID: b["hus_s2"], Kind: "trip", Cause: "overload", LoadA: f(r1(between(258, 272))), Note: "نزل وقت الذروة"})) {
				stats["فصل قاطع"]++
			}
		})
		schedule(at(d, hh+1, 5), func() {
			soft2(svc.BreakerEvent(ctx, techs[0].actor, power.ActField, power.BreakerEventIn{BreakerID: b["hus_s2"], Kind: "reset", Note: "رجّعته بعد ما خففنا الحمل"}))
		})
	case 9:
		schedule(at(d, 9, 30), func() {
			_, err := svc.CreateTask(ctx, sup, power.TaskIn{Kind: "inspection", Title: "فحص حراري للوحة التوزيع بعد الفصلات المتكررة", SiteID: sites["hussein"], PanelID: panels["hus_dist"],
				ChecklistID: checklists["panel_inspect"], Priority: "high", DueAt: at(d, 18, 0).Format(time.RFC3339), Note: "شوف السخونة على خط شارع ٢ بالذات"})
			soft(err, "مهمة يدوية")
		})
	case 12:
		schedule(at(d, 15, 20), func() {
			g := gens["hus1"]
			in := power.ReadingIn{GeneratorID: g.id, RunHours: r1(g.runHours), CoolantC: ip(104), OilBar: f(2.6), LoadPct: ip(84), Status: "running", Note: "إنذار حرارة على الشاشة"}
			soft2r(svc.AddReading(ctx, techs[0].actor, power.ActField, in))
		})
		schedule(at(d, 15, 35), func() {
			code := fault(techs[0], power.FaultIn{SiteID: sites["hussein"], GeneratorID: gens["hus1"].id, Domain: "generator", Category: "overheat", Nature: "permanent", EquipmentState: "down", Severity: "critical",
				Description: "المولدة طفت على حماية الحرارة (104°م) — الماي ينقص والمروحة شغالة. نقلنا الحمل على المولدة ٢"}, 3)
			downGen["hus1"] = true
			_ = code
		})
	case 16:
		schedule(at(d, 19, 45), func() {
			soft2(svc.BreakerEvent(ctx, techs[2].actor, power.ActField, power.BreakerEventIn{BreakerID: b["icu_beds"], Kind: "trip", Cause: "earth", Note: "التفاضلي فصل وما يرضى يرجع"}))
			stats["فصل قاطع"]++
		})
	case 19:
		schedule(at(d, 10, 30), func() {
			id := order(supl, "elec", "parts", "قاطع MCCB 250 احتياط لخطوط الحسين", "", "", []power.OrderLine{{PartID: parts["mccb250"], Qty: 2, UnitCost: 310000}}, d, -1, 0)
			soft(svc.OrderStep(ctx, supl, id, power.OrderStepIn{Step: "ordered"}), "طلب")
			schedule(at(25, 12, 0), func() { // وصل متأخر 4 أيام
				soft(svc.OrderStep(ctx, supl, id, power.OrderStepIn{Step: "received", Quality: ip(3)}), "استلام")
			})
		})
	case 24:
		schedule(at(d, 18, 10), func() {
			soft2(svc.BreakerEvent(ctx, techs[3].actor, power.ActField, power.BreakerEventIn{BreakerID: b["mall_esc"], Kind: "trip", Cause: "short", Note: "صوت طگة وريحة احتراق"}))
			stats["فصل قاطع"]++
		})
	case 27:
		schedule(at(d, 10, 0), func() {
			code := fault(techs[1], power.FaultIn{SiteID: sites["muwazafin"], GeneratorID: gens["muw1"].id, Domain: "generator", Category: "avr_voltage", Nature: "intermittent", EquipmentState: "partial", Severity: "major",
				Description: "الفولتية تتذبذب بين 190 و260 — المشتركين يشتكون من احتراق شواحن"}, 2)
			if code != "" {
				schedule(at(d, 17, 45), func() {
					id := order(supl, "winding", "service", "فحص ولف/تبديل AVR مولدة الموظفين", gens["muw1"].id, faultID(code), []power.OrderLine{{Name: "فحص AVR وتبديله", Qty: 1, UnitCost: 275000}}, d, -1, 0)
					soft(svc.OrderStep(ctx, supl, id, power.OrderStepIn{Step: "ordered"}), "طلب")
				})
			}
		})
	}
	if d == days-1 {
		schedule(at(d, 18, 0), func() {
			code := fault(techs[2], power.FaultIn{SiteID: sites["hospital"], GeneratorID: gens["hosp1"].id, Domain: "generator", Category: "no_start", Nature: "permanent", EquipmentState: "down", Severity: "critical",
				Description: "بالتشغيل التجريبي المولدة تدوّر وما تشتغل — ماكو دخان من العادم. المستشفى بلا احتياط هسه"}, 2)
			hold[code] = true
			downGen["hosp1"] = true
		})
	}
	// المولدة ١ بالحسين: المقاول يصلّحها
	if d == 12 {
		schedule(at(d, 17, 50), func() {
			fl := faultForGen("hus1")
			if fl == nil {
				return
			}
			soft(svc.ResolveFault(ctx, sup, power.ActDispatch, fl.ID, power.ResolveIn{Status: "in_progress"}), "قيد التصليح")
			id := order(sup, "abuali", "service", "غسل رادييتر وتبديل مضخة ماي — مولدة الحسين ١", gens["hus1"].id, fl.ID,
				[]power.OrderLine{{Name: "أجور غسل الرادييتر وتبديل المضخة", Qty: 1, UnitCost: 350000}, {Name: "مضخة ماي Perkins 4008 (تجاري)", Qty: 1, UnitCost: 420000}}, d, -1, 0)
			soft(svc.OrderStep(ctx, sup, id, power.OrderStepIn{Step: "ordered"}), "طلب")
			schedule(at(14, 13, 30), func() {
				soft(svc.OrderStep(ctx, sup, id, power.OrderStepIn{Step: "received", Quality: ip(5)}), "استلام")
				soft(svc.ResolveFault(ctx, sup, power.ActDispatch, fl.ID, power.ResolveIn{Status: "resolved", RootCause: "الرادييتر مسدود بالعجاج ومضخة الماي تسرب من الحشوة",
					Resolution: "ورشة أبو علي: غسل الرادييتر بالضغط وتبديل مضخة الماي وتعبئة مانع تجمد — تشغيل 2 ساعة تحت الحمل والحرارة 86°م", RepairCost: 770000, ContractorID: suppliers["abuali"]}), "حل العطل")
				downGen["hus1"] = false
				g := gens["hus1"]
				soft2r(svc.AddReading(ctx, techs[0].actor, power.ActField, power.ReadingIn{GeneratorID: g.id, RunHours: r1(g.runHours), CoolantC: ip(86), OilBar: f(3.8), LoadPct: ip(70), Status: "running", Note: "بعد التصليح"}))
			})
			schedule(at(15, 9, 0), func() {
				soft(svc.ResolveFault(ctx, sup, power.ActDispatch, fl.ID, power.ResolveIn{Status: "closed"}), "تسكير")
			})
		})
	}
	// بعد ما ينحل عطل القاطع يرجع يشتغل
	for _, x := range []struct {
		day int
		key string
		t   *tech
	}{{18, "icu_beds", techs[2]}, {26, "mall_esc", techs[3]}, {10, "hus_s2", techs[0]}} {
		if d == x.day {
			x := x
			schedule(at(d, 12, 0), func() {
				soft2(svc.BreakerEvent(ctx, x.t.actor, power.ActField, power.BreakerEventIn{BreakerID: b[x.key], Kind: "on", Note: "رجع يشتغل بعد التصليح"}))
			})
		}
	}
}

func soft2(_ string, err error) bool { return soft(err, "حركة قاطع") }
func soft2r(_ string, _ []string, err error) bool {
	return soft(err, "قراءة")
}

func fault(t *tech, in power.FaultIn, photos int) string {
	var ph []power.Photo
	for i := 0; i < photos; i++ {
		ph = append(ph, power.Photo{Name: fmt.Sprintf("IMG_%d.jpg", 1000+photoN), Body: bytes.NewReader(photo())})
	}
	id, err := svc.ReportFault(ctx, t.actor, in, ph)
	if !soft(err, "بلاغ عطل") {
		log.Printf("⚠️ عطل: %v", err)
		return ""
	}
	stats["أعطال بلّغ عنها الفنيين"]++
	fs, _ := svc.Faults(ctx, false, "")
	for _, x := range fs {
		if x.ID == id {
			return x.Code
		}
	}
	return ""
}

func faultID(code string) string {
	if f := faultByCode(code); f != nil {
		return f.ID
	}
	return ""
}

func faultForGen(key string) *power.Fault {
	fs, _ := svc.Faults(ctx, true, "")
	for i := range fs {
		if fs[i].GeneratorID != nil && *fs[i].GeneratorID == gens[key].id {
			return &fs[i]
		}
	}
	return nil
}
