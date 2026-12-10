// demo-power يعبّي «المولدات والكهرباء» ببيانات تجربة واقعية: الحسابات والصلاحيات من الـAPI، وبعدها
// **محاكاة 30 يوم** بنفس خدمة power (نفس القواعد والقيود والذكاء) بساعة مقدّمة يوم بيوم:
// الذكاء يفتح المهام من الخطط ويوزّعها، الفنيين يستلمون ويوصلون ويعبّون الفحص ويرفعون الصور،
// المشرف يقبل أو يرجّع، القراءات والوقود والأعطال والقواطع والتوريد — وكل واحد بشخصيته (ملتزم، متأخر، مستعجل).
// نظام المولدات المستقل (docs/POWER-STANDALONE.md): الأسماء والأرقام كلها وهمية، وما يشتغل إذا البيانات موجودة.
//
//	BASE=http://localhost:8090 DATABASE_URL=… FILES_DIR=… OWNER_USERNAME=owner OWNER_PASSWORD=… DEMO_PASSWORD=… demo-power
package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"alamani/internal/apps/files"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/power"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ─── الـAPI (الحسابات والأدوار) ───

type client struct{ base, tok string }

func (c *client) call(method, path string, body any) (int, map[string]any) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.tok != "" {
		req.Header.Set("Authorization", "Bearer "+c.tok)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func (c *client) must(method, path string, body any) map[string]any {
	code, out := c.call(method, path, body)
	if code < 200 || code > 299 {
		log.Fatalf("⛔ %s %s = %d %v", method, path, code, out)
	}
	return out
}

func login(base, user, pass string) (*client, bool) {
	c := &client{base: base}
	code, out := c.call("POST", "/api/v1/auth/login", map[string]string{"username": user, "password": pass})
	if code != 200 {
		return c, false
	}
	c.tok, _ = out["token"].(string)
	return c, c.tok != ""
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func id(m map[string]any) string {
	if s, ok := m["id"].(string); ok {
		return s
	}
	if a, ok := m["account"].(map[string]any); ok {
		s, _ := a["id"].(string)
		return s
	}
	return ""
}

// ─── شخصية كل فني (المحاكاة) ───

type tech struct {
	user, name string
	skills     []string
	level      int
	acceptMin  [2]int     // كم دقيقة يتأخر بالاستلام
	siteFactor [2]float64 // نسبة وقته بالموقع من أقل وقت للقائمة
	photoExtra int        // صور زيادة عن المطلوب (سالب = ناقص)
	notes      float64    // احتمال يكتب ملاحظة للبند الفاشل
	lateProb   float64    // احتمال يأجّل الشغل لباچر
	ignoreProb float64    // احتمال ما يستلم أبداً (الذكاء ينقلها)
	declineP   float64
	id         string
	actor      core.Actor
	busyUntil  time.Time
	queue      []action
}

type action struct {
	at time.Time
	fn func() error
	t  *tech
}

var techs = []*tech{
	{user: "demo.pw.ahmed", name: "أحمد جبار — فني مولدات أول", skills: []string{"generator", "mechanic"}, level: 3, acceptMin: [2]int{5, 25}, siteFactor: [2]float64{1.15, 1.6}, photoExtra: 1, notes: 1},
	{user: "demo.pw.mustafa", name: "مصطفى ثامر — فني مولدات ووقود", skills: []string{"generator", "fuel"}, level: 2, acceptMin: [2]int{10, 50}, siteFactor: [2]float64{1.0, 1.4}, photoExtra: 0, notes: 0.8, lateProb: 0.05},
	{user: "demo.pw.haider", name: "حيدر سلمان — كهربائي أول", skills: []string{"electric"}, level: 3, acceptMin: [2]int{5, 20}, siteFactor: [2]float64{1.1, 1.5}, photoExtra: 1, notes: 1},
	{user: "demo.pw.abbas", name: "عباس فاضل — كهربائي وفني مولدات", skills: []string{"electric", "generator"}, level: 2, acceptMin: [2]int{30, 150}, siteFactor: [2]float64{0.7, 1.2}, photoExtra: 0, notes: 0.6, lateProb: 0.18, declineP: 0.06},
	{user: "demo.pw.sajjad", name: "سجاد ناصر — فني متدرب", skills: []string{"generator", "electric", "fuel"}, level: 1, acceptMin: [2]int{60, 240}, siteFactor: [2]float64{0.3, 0.9}, photoExtra: -1, notes: 0.2, lateProb: 0.25, ignoreProb: 0.15},
}

// ─── المولدات (للمحاكاة: ساعات التشغيل اليومية والاستهلاك والخزان) ───

type gen struct {
	key, id, name           string
	hoursPerDay, lph, tankL float64
	runHours, level         float64 // العداد والوقود (لتر)
	lastFillHours           float64
	site                    string
	lat, lng                float64
	theftDay                int
}

var (
	ctx        = context.Background()
	rng        = rand.New(rand.NewSource(20261209))
	svc        *power.Service
	conn       *sql.DB
	clk        time.Time
	start      time.Time
	sup        core.Actor
	supl       core.Actor
	gens       = map[string]*gen{}
	sites      = map[string]string{}
	siteLL     = map[string][2]float64{}
	suppliers  = map[string]string{}
	parts      = map[string]string{}
	breakers   []string
	panels     = map[string]string{}
	checklists = map[string]string{}
	stats      = map[string]int{}
	running    bool
)

func at(day int, hh, mm int) time.Time {
	d := start.AddDate(0, 0, day)
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, clock.Baghdad)
}

func set(t time.Time) { clk = t }

func must(err error, what string) {
	if err != nil {
		log.Fatalf("⛔ %s: %v", what, err)
	}
}

// soft خطأ قاعدة متوقع (المحاكاة تمشي): ينحسب بس.
func soft(err error, what string) bool {
	if err != nil {
		stats["رفض: "+what]++
		return false
	}
	return true
}

func between(a, b float64) float64 { return a + rng.Float64()*(b-a) }
func chance(p float64) bool        { return rng.Float64() < p }
func f(v float64) *float64         { return &v }
func ip(v int) *int                { return &v }

func main() {
	base := strings.TrimRight(env("BASE", "http://localhost:8090"), "/")
	pass := env("DEMO_PASSWORD", "Demo-try-123")
	var o *client
	for i := 0; ; i++ {
		var ok bool
		if o, ok = login(base, env("OWNER_USERNAME", "owner"), os.Getenv("OWNER_PASSWORD")); ok {
			break
		}
		if i == 30 {
			log.Fatal("⛔ ما گدرت أدخل بحساب المالك — تأكد من OWNER_USERNAME و OWNER_PASSWORD والسيرفر شغال")
		}
		time.Sleep(2 * time.Second)
	}
	if _, ok := login(base, "demo.pw.sup", pass); ok {
		fmt.Println("✅ بيانات تجربة المولدات موجودة من قبل — ما سويت شي.")
		return
	}
	var err error
	conn, err = sql.Open("postgres", os.Getenv("DATABASE_URL"))
	must(err, "القاعدة")
	defer conn.Close()
	fs := files.New(conn, env("FILES_DIR", "./data/files"))
	svc = power.New(conn, fs)
	svc.Now = func() time.Time { return clk }

	now := time.Now().In(clock.Baghdad)
	today := clock.Day(now)
	start = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, clock.Baghdad).AddDate(0, 0, -30)

	// ── ١) الأدوار والحسابات (الـAPI) ──
	fmt.Println("🛡️  الأدوار والحسابات…")
	role := func(code, name string, acts ...string) string {
		return id(o.must("POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": name, "actions": acts}))
	}
	rField := role("power_field", "فني ميداني", "power.field")
	rSup := role("power_sup", "مشرف المولدات والكهرباء", "power.view", "power.dispatch", "power.manage")
	rSupply := role("power_supply", "التوريد", "power.view", "power.supply")
	from := clock.Format(start.AddDate(0, 0, -15))
	person := func(user, name string, roles ...string) string {
		a := o.must("POST", "/api/v1/accounts", map[string]any{"username": user, "displayName": name, "password": pass})
		aid := id(a)
		for _, r := range roles {
			o.must("POST", "/api/v1/authz/grants", map[string]any{"accountId": aid, "roleId": r, "scope": "global", "startDate": from, "reason": "تجربة المولدات والكهرباء"})
		}
		return aid
	}
	sup = core.Actor{Kind: core.Staff, ID: person("demo.pw.sup", "علي حسين — مشرف المولدات والكهرباء", rSup)}
	supl = core.Actor{Kind: core.Staff, ID: person("demo.pw.supply", "زهراء كريم — سلاسل التوريد", rSupply)}
	for _, t := range techs {
		t.id = person(t.user, t.name, rField)
		t.actor = core.Actor{Kind: core.Staff, ID: t.id}
	}

	set(start.Add(-48 * time.Hour))
	setup()
	simulate(int(today.Sub(clock.Day(start)).Hours() / 24))

	// إشعارات المحاكاة القديمة تنعلّم مقروءة (حتى الجرس يبين اللي صار اليوم بس)
	_, _ = conn.ExecContext(ctx, `UPDATE notifications SET read_at = now() WHERE category = 'power' AND read_at IS NULL AND title NOT LIKE '%اليوم%' AND created_at < now() - interval '1 second' AND event_key NOT LIKE 'power-overdue:%'`)

	keys := make([]string, 0, len(stats))
	for k := range stats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("\n📊 المحاكاة:")
	for _, k := range keys {
		fmt.Printf("   %-40s %d\n", k, stats[k])
	}
	fmt.Printf(`
✅ خلصت تجربة المولدات والكهرباء (30 يوم محاكاة بنفس القواعد).
   افتح: %s  (نظام المولدات المستقل — مو نظام الشركة)
   مدير النظام: %s (كلمة سره نفس OWNER_PASSWORD)
   كلمة سر كل حسابات التجربة: %s
     demo.pw.sup      مشرف المولدات والكهرباء (يقبل التقارير ويوزّع)
     demo.pw.supply   سلاسل التوريد
     demo.pw.ahmed    فني مولدات أول (ملتزم)
     demo.pw.mustafa  فني مولدات ووقود
     demo.pw.haider   كهربائي أول (ملتزم)
     demo.pw.abbas    كهربائي (يتأخر أحياناً)
     demo.pw.sajjad   فني متدرب (مستعجل — الذكاء يراقبه)
`, env("OPEN_URL", base), env("OWNER_USERNAME", "owner"), pass)
}

// ═══ الأجهزة والموردين والخطط ═══

func setup() {
	fmt.Println("⚡ المواقع والمولدات واللوحات…")
	site := func(key, name, kind string, lat, lng float64, contact, phone string) {
		id, err := svc.SaveSite(ctx, sup, "", power.SiteIn{Name: name, Kind: kind, Lat: f(lat), Lng: f(lng), ContactName: contact, ContactPhone: phone,
			Note: "موقع تجربة", Address: addr(key)})
		must(err, "موقع "+name)
		sites[key], siteLL[key] = id, [2]float64{lat, lng}
	}
	site("hussein", "محطة مولدات حي الحسين", "neighborhood", 32.6160, 44.0310, "أبو حسن — مشغّل المحطة", "07801112233")
	site("hq", "المقر الرئيسي للشركة", "building", 32.6025, 44.0195, "الاستعلامات", "07802223344")
	site("hospital", "مستشفى الرحمة الأهلي", "customer", 32.5960, 44.0420, "م. صفاء — الخدمات الهندسية", "07803334455")
	site("muwazafin", "مولدة حي الموظفين", "neighborhood", 32.6255, 44.0050, "حجي كاظم", "07804445566")
	site("mall", "مجمع الواحة التجاري", "customer", 32.6090, 44.0555, "إدارة المجمع", "07805556677")

	g := func(key, siteKey, name, brand, model string, kva, rated, tank, oil float64, amps int, hours, perDay float64, serial string) {
		in := power.GeneratorIn{SiteID: sites[siteKey], Name: name, Brand: brand, Model: model, Serial: serial, KVA: kva, Fuel: "diesel", Phases: 3,
			TankL: f(tank), RatedLPH: f(rated), OilL: f(oil), OilInterval: 250, RunHours: hours, Commissioned: "2021-06-01"}
		if amps > 0 {
			in.AmpsCapacity = ip(amps)
		}
		id, err := svc.SaveGenerator(ctx, sup, "", in)
		must(err, "مولدة "+name)
		ll := siteLL[siteKey]
		gens[key] = &gen{key: key, id: id, name: name, hoursPerDay: perDay, lph: rated, tankL: tank, runHours: hours, level: tank * 0.8, lastFillHours: hours, site: siteKey, lat: ll[0], lng: ll[1]}
	}
	g("hus1", "hussein", "مولدة الحسين ١", "Perkins", "4008-TAG2A", 500, 82, 2000, 66, 900, 18450, 14, "PK-4008-11873")
	g("hus2", "hussein", "مولدة الحسين ٢", "Cummins", "KTA19-G3", 400, 68, 1600, 50, 700, 22610, 12, "CM-KTA19-55102")
	g("hq1", "hq", "مولدة المقر", "FG Wilson", "P200-3", 200, 34, 600, 22, 0, 6120, 6, "FGW-P200-77410")
	g("hosp1", "hospital", "مولدة المستشفى (احتياط)", "Caterpillar", "C27", 800, 128, 3000, 110, 0, 3380, 3, "CAT-C27-90031")
	g("muw1", "muwazafin", "مولدة الموظفين", "Volvo Penta", "TAD1641GE", 350, 60, 1500, 48, 600, 14220, 13, "VP-1641-31507")
	g("mall1", "mall", "مولدة المجمع", "Doosan", "DP158LD", 250, 44, 1000, 30, 0, 9870, 8, "DS-158-62290")
	gens["hus2"].theftDay = 21 // اليوم 21 من المحاكاة: وقود «مختفي» (الذكاء يمسكه)

	// اللوحات والقواطع
	panel := func(key, siteKey, name, kind, genKey string, rated int) {
		in := power.PanelIn{SiteID: sites[siteKey], Name: name, Kind: kind, RatedA: ip(rated)}
		if genKey != "" {
			in.GeneratorID = gens[genKey].id
		}
		id, err := svc.SavePanel(ctx, sup, "", in)
		must(err, "لوحة "+name)
		panels[key] = id
	}
	panel("hus_mdb", "hussein", "اللوحة الرئيسية — المحطة", "mdb", "hus1", 1600)
	panel("hus_dist", "hussein", "لوحة توزيع الأمبيرات — شارع ١ و٢", "smdb", "", 800)
	panel("hq_ats", "hq", "مفتاح التحويل — المقر", "ats", "hq1", 400)
	panel("hq_db", "hq", "لوحة الطابق الأول", "db", "", 125)
	panel("hosp_mdb", "hospital", "اللوحة الرئيسية — المستشفى", "mdb", "hosp1", 2000)
	panel("hosp_icu", "hospital", "لوحة العناية المركزة", "db", "", 160)
	panel("muw_mdb", "muwazafin", "لوحة مولدة الموظفين", "mdb", "muw1", 1000)
	panel("mall_db", "mall", "لوحة المحلات — الطابق الأرضي", "smdb", "mall1", 400)
	brk := func(p, label, kind string, a float64, poles int, curve string, trip int) string {
		in := power.BreakerIn{PanelID: panels[p], Label: label, Kind: kind, RatingA: a, Poles: poles, Curve: curve}
		if trip > 0 {
			in.TripMA = ip(trip)
		}
		id, err := svc.SaveBreaker(ctx, sup, "", in)
		must(err, "قاطع "+label)
		breakers = append(breakers, id)
		return id
	}
	b := map[string]string{}
	b["hus_main"] = brk("hus_mdb", "القاطع الرئيسي للمولدة ١", "acb", 1000, 4, "", 0)
	b["hus_main2"] = brk("hus_mdb", "القاطع الرئيسي للمولدة ٢", "mccb", 800, 4, "", 0)
	b["hus_s1"] = brk("hus_dist", "خط شارع ١ (الدور 1–40)", "mccb", 250, 4, "", 0)
	b["hus_s2"] = brk("hus_dist", "خط شارع ٢ (الدور 41–85)", "mccb", 250, 4, "", 0)
	b["hus_s3"] = brk("hus_dist", "خط الشارع التجاري", "mccb", 160, 4, "", 0)
	b["hq_gen"] = brk("hq_ats", "تغذية المولدة", "mccb", 400, 4, "", 0)
	b["hq_grid"] = brk("hq_ats", "تغذية الوطنية", "mccb", 400, 4, "", 0)
	b["hq_light"] = brk("hq_db", "إنارة الطابق الأول", "mcb", 16, 1, "B", 0)
	b["hq_sockets"] = brk("hq_db", "البلكات — المكاتب", "rcbo", 20, 2, "C", 30)
	b["hq_ac"] = brk("hq_db", "سبلتات الطابق الأول", "mcb", 32, 3, "C", 0)
	b["hq_server"] = brk("hq_db", "غرفة السيرفرات", "rcbo", 32, 2, "C", 30)
	b["hosp_main"] = brk("hosp_mdb", "القاطع الرئيسي — المولدة", "acb", 1600, 4, "", 0)
	b["hosp_icu"] = brk("hosp_mdb", "تغذية العناية المركزة", "mccb", 160, 4, "", 0)
	b["hosp_or"] = brk("hosp_mdb", "تغذية صالات العمليات", "mccb", 250, 4, "", 0)
	b["icu_beds"] = brk("hosp_icu", "أسرّة العناية ١–٦", "rcbo", 32, 2, "C", 30)
	b["icu_vent"] = brk("hosp_icu", "أجهزة التنفس", "rcbo", 20, 2, "C", 10)
	b["muw_main"] = brk("muw_mdb", "القاطع الرئيسي — مولدة الموظفين", "mccb", 630, 4, "", 0)
	b["muw_l1"] = brk("muw_mdb", "خط الزقاق الأول", "mccb", 200, 4, "", 0)
	b["muw_l2"] = brk("muw_mdb", "خط الزقاق الثاني", "mccb", 200, 4, "", 0)
	b["mall_shops"] = brk("mall_db", "المحلات ١–١٢", "mccb", 125, 4, "", 0)
	b["mall_esc"] = brk("mall_db", "السلم الكهربائي", "mccb", 63, 3, "D", 0)
	b["mall_leak"] = brk("mall_db", "التفاضلي العام", "rccb", 100, 4, "", 300)
	brkKeys = b

	fmt.Println("🚚 الموردين والقطع…")
	supplier := func(key, kind, name, contact, phone, area string, sp ...string) {
		id, err := svc.SaveSupplier(ctx, supl, "", power.SupplierIn{Kind: kind, Name: name, ContactName: contact, Phone: phone, Area: area, Specialties: sp})
		must(err, "مورد "+name)
		suppliers[key] = id
	}
	supplier("rafidain", "parts", "شركة الرافدين لقطع المولدات", "أبو زيد", "07811234567", "كربلاء — شارع الصناعة", "Perkins", "Cummins", "فلاتر", "بطاريات")
	supplier("noor", "parts", "مكتب النور للدهون والفلاتر", "حيدر النور", "07812345678", "كربلاء — حي الحسين", "دهن 15W-40", "فلاتر", "مانع تجمد")
	supplier("elec", "parts", "معرض الضياء للمواد الكهربائية", "م. ضياء", "07813456789", "كربلاء — السوق الكهربائي", "قواطع ABB", "Schneider", "كيبلات")
	supplier("fuel1", "fuel", "محطة تعبئة الحسين الأهلية", "أبو عباس", "07814567890", "كربلاء — طريق بغداد", "كاز (ديزل)", "نقل بالتنكر")
	supplier("fuel2", "fuel", "وكيل المنتجات النفطية — حصة المولدات", "الوكيل", "07815678901", "كربلاء", "الحصة الحكومية")
	supplier("abuali", "contractor", "ورشة أبو علي لتصليح المولدات", "أبو علي", "07816789012", "كربلاء — الحي الصناعي", "محركات ديزل", "رادييترات", "بخاخات")
	supplier("eng", "contractor", "م. حيدر الكعبي — لوحات وكهرباء", "م. حيدر", "07817890123", "كربلاء", "لوحات ATS", "حماية", "فحص حراري")
	supplier("winding", "contractor", "ورشة الأمانة للف الدينمو", "أبو مرتضى", "07818901234", "الحلة", "لف دينمو", "AVR")

	part := func(key, name, no, cat, unit string, min float64) {
		id, err := svc.SavePart(ctx, supl, "", power.PartIn{Name: name, PartNo: no, Category: cat, Unit: unit, MinQty: min})
		must(err, "قطعة "+name)
		parts[key] = id
	}
	part("oilf", "فلتر دهن (Perkins/Cummins)", "LF9009", "filter", "قطعة", 6)
	part("fuelf", "فلتر كاز", "FF5052", "filter", "قطعة", 8)
	part("airf", "فلتر هوا", "AF872", "filter", "قطعة", 3)
	part("oil", "دهن محرك 15W-40", "", "oil", "لتر", 150)
	part("coolant", "مانع تجمد/ماي رادييتر", "", "cooling", "لتر", 40)
	part("battery", "بطارية 12 فولت 150 أمبير", "", "battery", "قطعة", 2)
	part("belt", "سير مروحة", "", "belt", "قطعة", 2)
	part("mccb250", "قاطع MCCB 250 أمبير 4 قطب", "ABB-XT3", "breaker", "قطعة", 1)
	part("mcb32", "قاطع MCB 32 أمبير", "", "breaker", "قطعة", 6)
	part("rcbo", "قاطع RCBO 32 أمبير 30mA", "", "breaker", "قطعة", 4)
	part("avr", "منظم فولتية AVR", "SX460", "electrical", "قطعة", 1)

	// أول تعبئة للمخزن (طلب مستلم)
	order(supl, "rafidain", "parts", "تعبئة مخزن القطع — بداية الشهر", "", "", []power.OrderLine{
		{PartID: parts["oilf"], Qty: 12, UnitCost: 18000}, {PartID: parts["fuelf"], Qty: 16, UnitCost: 12000}, {PartID: parts["airf"], Qty: 5, UnitCost: 45000},
		{PartID: parts["battery"], Qty: 2, UnitCost: 185000}, {PartID: parts["belt"], Qty: 3, UnitCost: 25000}, {PartID: parts["avr"], Qty: 1, UnitCost: 140000}}, -6, 3, 5)
	order(supl, "noor", "parts", "دهن ومانع تجمد", "", "", []power.OrderLine{{PartID: parts["oil"], Qty: 400, UnitCost: 4500}, {PartID: parts["coolant"], Qty: 80, UnitCost: 3000}}, -6, 2, 4)
	order(supl, "elec", "parts", "قواطع احتياط", "", "", []power.OrderLine{{PartID: parts["mcb32"], Qty: 10, UnitCost: 9000}, {PartID: parts["rcbo"], Qty: 4, UnitCost: 38000}}, -6, 2, 5)

	// القوالب
	cls, err := svc.Checklists(ctx, "")
	must(err, "القوائم")
	for _, c := range cls {
		checklists[c.Code] = c.ID
	}

	fmt.Println("🗓️  الكادر وخطط الإدامة والصيانة…")
	homes := map[string]string{"demo.pw.ahmed": "hussein", "demo.pw.haider": "hospital", "demo.pw.mustafa": "muwazafin", "demo.pw.abbas": "hq", "demo.pw.sajjad": "mall"}
	maxOpen := map[string]int{"demo.pw.ahmed": 4, "demo.pw.haider": 4, "demo.pw.mustafa": 5, "demo.pw.abbas": 5, "demo.pw.sajjad": 4}
	for _, t := range techs {
		must(svc.SaveStaff(ctx, sup, power.StaffIn{AccountID: t.id, Skills: t.skills, Level: t.level, HomeSiteID: sites[homes[t.user]], MaxOpen: maxOpen[t.user], Available: true}), "مهارات "+t.name)
	}
	first := clock.Format(clock.Day(start))
	plan := func(title, cl, ttype, target string, days, hours *int, prio string, firstDue string) {
		_, err := svc.AddPlan(ctx, sup, power.PlanIn{Title: title, ChecklistID: checklists[cl], TargetType: ttype, TargetID: target, EveryDays: days, EveryHours: hours, Priority: prio, LeadDays: 0, FirstDue: firstDue})
		must(err, "خطة "+title)
	}
	for _, k := range []string{"hus1", "hus2", "muw1"} {
		plan("الفحص اليومي — "+gens[k].name, "gen_daily", "generator", gens[k].id, ip(1), nil, "normal", first)
	}
	for i, k := range []string{"hus1", "hus2", "hq1", "hosp1", "muw1", "mall1"} {
		plan("الفحص الأسبوعي — "+gens[k].name, "gen_weekly", "generator", gens[k].id, ip(7), nil, "normal", clock.Format(clock.Day(start).AddDate(0, 0, i%5+1)))
		plan("صيانة 250 ساعة — "+gens[k].name, "gen_service_250", "generator", gens[k].id, nil, ip(250), "high", "")
	}
	for i, k := range []string{"hq1", "hosp1", "mall1"} {
		plan("تشغيل شهري تحت الحمل — "+gens[k].name, "gen_monthly_load", "generator", gens[k].id, ip(30), nil, "high", clock.Format(clock.Day(start).AddDate(0, 0, 4+i*6)))
	}
	for i, p := range []string{"hus_mdb", "hus_dist", "hq_db", "hosp_mdb", "hosp_icu", "muw_mdb", "mall_db"} {
		plan("الفحص الشهري — لوحة", "panel_inspect", "panel", panels[p], ip(30), nil, "normal", clock.Format(clock.Day(start).AddDate(0, 0, 2+i*3)))
	}
	for i, k := range []string{"hus_main", "hosp_main", "icu_beds", "icu_vent", "mall_leak", "hq_server"} {
		plan("فحص قاطع دوري", "brk_visual", "breaker", brkKeys[k], ip(180), nil, "normal", clock.Format(clock.Day(start).AddDate(0, 0, 8+i*3)))
	}
	plan("الفحص الكهربائي السنوي — القاطع الرئيسي للمستشفى", "brk_test", "breaker", brkKeys["hosp_main"], ip(365), nil, "high", clock.Format(clock.Day(start).AddDate(0, 0, 17)))

	// آخر تبديل دهن قبل المحاكاة (منه يبدي العد) — بعضها قريب يخلص
	for k, before := range map[string]float64{"hus1": 205, "hus2": 120, "hq1": 60, "hosp1": 30, "muw1": 236, "mall1": 150} {
		g := gens[k]
		set(start.Add(-24 * time.Hour))
		_, _, err := svc.AddFuel(ctx, sup, power.ActDispatch, power.FuelIn{GeneratorID: g.id, Kind: "oil_change", Liters: 40, Cost: 180000, SupplierID: suppliers["noor"],
			RunHours: f(g.runHours - before), OnDay: clock.Format(clock.Day(start.Add(-24*time.Hour)).AddDate(0, 0, -int(before/g.hoursPerDay))), Note: "آخر تبديل قبل النظام"})
		must(err, "دهن سابق")
	}
	// خطط الساعات تبدي من آخر تبديل
	_, _ = conn.ExecContext(ctx, `UPDATE power_plans p SET last_done_hours = (SELECT max(run_hours) FROM power_fuel_logs l WHERE l.generator_id = p.generator_id AND l.kind = 'oil_change') WHERE p.every_hours IS NOT NULL`)
}

var brkKeys map[string]string

func addr(key string) (a geo.Address) {
	a.Text = map[string]string{"hussein": "كربلاء — حي الحسين، قرب الجامع", "hq": "كربلاء — شارع الإسكان", "hospital": "كربلاء — طريق النجف", "muwazafin": "كربلاء — حي الموظفين", "mall": "كربلاء — حي النصر"}[key]
	var gov, dist sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT g.code, (SELECT d.code FROM geo_divisions d WHERE d.parent_code = g.code AND d.level = 1 ORDER BY (d.name_ar LIKE '%كربلاء%') DESC, d.code LIMIT 1)
		FROM geo_divisions g WHERE g.level = 0 AND (g.name_en ILIKE '%karbala%' OR g.name_ar LIKE '%كربلاء%') LIMIT 1`).Scan(&gov, &dist); err == nil {
		a.GovernorateCode, a.DistrictCode = gov.String, dist.String
	}
	return
}

func order(by core.Actor, supKey, kind, title, gen, fault string, lines []power.OrderLine, dayRequested, leadDays, quality int) string {
	if !running {
		set(at(dayRequested, 10, 0))
	}
	in := power.OrderIn{SupplierID: suppliers[supKey], Kind: kind, Title: title, GeneratorID: gen, FaultID: fault, Lines: lines, NeededBy: clock.Format(clock.Day(at(dayRequested+max(leadDays, 2), 12, 0)))}
	id, err := svc.AddOrder(ctx, by, in)
	must(err, "طلب "+title)
	stats["طلبات توريد"]++
	if leadDays < 0 {
		return id
	}
	if !running {
		set(at(dayRequested, 13, 0))
	}
	must(svc.OrderStep(ctx, by, id, power.OrderStepIn{Step: "ordered"}), "طلب")
	if quality > 0 {
		recv := func() {
			soft(svc.OrderStep(ctx, by, id, power.OrderStepIn{Step: "received", Quality: ip(quality)}), "استلام")
		}
		t := at(dayRequested+leadDays, 11, 30)
		if running {
			schedule(t, recv)
		} else {
			set(t)
			recv()
		}
	}
	return id
}
