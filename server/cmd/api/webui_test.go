package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"alamani/internal/core"
)

// فحوص الواجهة (مراجعة الهجوم — web-ui): تقرا web/src وتطابقها ويا المسارات والسيرفر.

func webFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// webFiles كل ملفات الواجهة (المسار النسبي ← المحتوى).
func webFiles(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "..", "web", "src")
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".tsx") || strings.HasSuffix(p, ".ts")) {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func routeActions() map[string]core.Action {
	rt := core.NewRouter(nil, nil)
	mount(rt, build(nil, ""))
	out := map[string]core.Action{}
	for _, r := range rt.Routes() {
		out[r.Pattern] = r.Action
	}
	return out
}

// TestFix_C9_C17_CreateFormsPickCustomerByOwnAction فورم الحجز والعرض والمشروع يبحث الزبون بمسار تحت فعل الصفحة نفسها،
// ومحد غير صفحة الزبائن ينادي /customers?q= (customers.view).
func TestFix_C9_C17_CreateFormsPickCustomerByOwnAction(t *testing.T) {
	routes := routeActions()
	for pattern, want := range map[string]core.Action{
		"GET /api/v1/bookings/customers":   "bookings.manage",
		"GET /api/v1/quotations/customers": "quotations.create",
		"GET /api/v1/projects/customers":   "projects.own",
	} {
		if routes[pattern] != want {
			t.Errorf("TestFix_C9_C17: %s على %q (المتوقع %s)", pattern, routes[pattern], want)
		}
	}
	for f, src := range webFiles(t) {
		if f != "admin/Customers.tsx" && strings.Contains(src, "'/customers?") {
			t.Errorf("TestFix_C9_C17: %s يبحث بـ/customers (customers.view) — استعمل CustomerPick بمسار فعل الصفحة", f)
		}
	}
	for f, via := range map[string]string{"admin/Bookings.tsx": "/bookings/customers", "admin/Quotations.tsx": "/quotations/customers", "admin/Projects.tsx": "/projects/customers"} {
		if !strings.Contains(webFile(t, f), `<CustomerPick via="`+via+`"`) {
			t.Errorf("TestFix_C9_C17: %s ما يختار الزبون بـ%s", f, via)
		}
	}
}

// TestFix_C8_LeadsTabOnlyForManage تبويب «طلبات البروشور» (GET /bookings/leads = bookings.manage) ما يطلع لحامل الشوف بس.
func TestFix_C8_LeadsTabOnlyForManage(t *testing.T) {
	if routeActions()["GET /api/v1/bookings/leads"] != "bookings.manage" {
		t.Fatal("مسار طلبات البروشور تغيّر فعله — راجع الفحص")
	}
	src := webFile(t, "admin/Bookings.tsx")
	tabs := regexp.MustCompile(`const TABS[^\n]*`).FindString(src)
	if strings.Contains(tabs, "'leads'") {
		t.Error("TestFix_C8: «leads» بالتبويبات الثابتة — يطلع لكل حامل bookings.view")
	}
	for _, want := range []string{"const manage = s.can('bookings.manage')", "manage ? [...TABS, LEADS] : TABS", "manage && new URLSearchParams(location.search).get('leads')", "tab === 'leads' && manage ? <Leads"} {
		if !strings.Contains(src, want) {
			t.Errorf("TestFix_C8: ناقص الشرط %q", want)
		}
	}
}

// TestFix_C10_StockMoveGated زر «حركة» و POST /stock/moves (stock.move) لحامله بس — الشوف (stock.view) قراءة.
func TestFix_C10_StockMoveGated(t *testing.T) {
	if routeActions()["POST /api/v1/stock/moves"] != "stock.move" {
		t.Fatal("مسار حركة المخزن تغيّر فعله — راجع الفحص")
	}
	src := webFile(t, "admin/Stock.tsx")
	for _, want := range []string{"const canMove = s.can('stock.move')", "{moving && canMove && <MoveForm"} {
		if !strings.Contains(src, want) {
			t.Errorf("TestFix_C10: ناقص %q", want)
		}
	}
	// الزر يفتح الحركة بشرط canMove — بأي صنف أو نص (توحيد الواجهات يبدّل الشكل)
	gated := regexp.MustCompile(`\{canMove && <button\b[^>]*onClick=\{\(\) => setMoving\(p\)\}[^>]*>[^<]*حركة</button>\}`)
	opens := regexp.MustCompile(`setMoving\(p\)`)
	if n, g := len(opens.FindAllString(src, -1)), len(gated.FindAllString(src, -1)); g == 0 || n != g {
		t.Errorf("TestFix_C10: %d زر يفتح الحركة، منها %d بس بشرط canMove", n, g)
	}
}

// TestFix_C10_GateCatchesUngated الفحص يمسك زر «حركة» بلا شرط ويقبل الشكل الموحّد.
func TestFix_C10_GateCatchesUngated(t *testing.T) {
	gated := regexp.MustCompile(`\{canMove && <button\b[^>]*onClick=\{\(\) => setMoving\(p\)\}[^>]*>[^<]*حركة</button>\}`)
	for src, ok := range map[string]bool{
		`{canMove && <button className="btn sm primary" onClick={() => setMoving(p)}>⇄ حركة</button>}`:     true,
		`{canMove && <button type="button" className="btn sm" onClick={() => setMoving(p)}>حركة</button>}`: true,
		`<button className="btn sm primary" onClick={() => setMoving(p)}>⇄ حركة</button>`:                  false,
		`{canView && <button className="btn sm primary" onClick={() => setMoving(p)}>⇄ حركة</button>}`:     false,
	} {
		if gated.MatchString(src) != ok {
			t.Errorf("TestFix_C10: %q المتوقع %v", src, ok)
		}
	}
}

// TestFix_C33_NoRawNumberFromPrompt رقم من حوار نصي ما يتحول بـNumber() (الأرقام العربية والفوارز = NaN ← null ← صفر) —
// الأرقام بـaskNumber (يتحقق قبل الحفظ).
func TestFix_C33_NoRawNumberFromPrompt(t *testing.T) {
	assign := regexp.MustCompile(`const (\w+) = [^\n]*await askInput\(`)
	for f, src := range webFiles(t) {
		lines := strings.Split(src, "\n")
		for i, l := range lines {
			m := assign.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			bad := regexp.MustCompile(`Number\(\s*` + m[1] + `\s*\)|\b` + m[1] + `\.replace\(/\[\^\\d\]`)
			for j := i + 1; j < len(lines) && j <= i+6; j++ {
				if bad.MatchString(lines[j]) {
					t.Errorf("TestFix_C33: %s:%d رقم من askInput بـNumber/replace — استعمل askNumber", f, j+1)
				}
			}
		}
	}
	if !strings.Contains(webFile(t, "ui/kit.tsx"), "export { parseNum } from '../lib/num'") {
		t.Error("TestFix_C33: kit ما ياخذ parseNum من lib/num")
	}
}

// nodeRun يشغّل سكربت ES بـnode (يقرا ملفات .ts بلا بناء) بتوقيت جهاز tz، ويرجع stdout.
func nodeRun(t *testing.T, tz, script string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node مو موجود")
	}
	cmd := exec.Command(node, "--input-type=module", "-e", script)
	cmd.Env = append(os.Environ(), "TZ="+tz, "NODE_NO_WARNINGS=1")
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, errb.String())
	}
	return strings.TrimSpace(string(out))
}

// webURL رابط file:// لملف بـweb/src (للـimport بـnode).
func webURL(t *testing.T, rel string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "src", rel))
	if err != nil {
		t.Fatal(err)
	}
	return "file://" + filepath.ToSlash(p)
}

// TestFix_C33_CommaOnlyGroupsThousands (الجولة ٢) الفارزة فارزة آلاف بس بين مجاميع ٣ أرقام —
// «1,5» (فارزة ككسر) چانت تصير 15 بالسكوت؛ هسه null فالحوار يگول «الفارزة للآلاف بس» وما يحفظ.
func TestFix_C33_CommaOnlyGroupsThousands(t *testing.T) {
	cases := []struct {
		in   string
		want any // float64 أو nil
	}{
		{"15,000,000", 15000000.0}, {"١٢", 12.0}, {"1,234.5", 1234.5}, {"١٬٢٣٤٫٥", 1234.5}, {"15 000 000", 15000000.0},
		{"1500000", 1500000.0}, {"-5", -5.0}, {"−5", -5.0}, {"٫5", 0.5}, {"1.5", 1.5}, {"۱۲۰", 120.0}, {"1_000", 1000.0},
		{"1,5", nil}, {"1,50", nil}, {"12,34,567", nil}, {"1,,000", nil}, {",5", nil}, {"1 5", nil}, {"1,000 000", nil},
		{"1,0000", nil}, {"abc", nil}, {"1.5 مليون", nil}, {"", nil}, {"1,000,", nil},
	}
	ins := make([]string, len(cases))
	for i, c := range cases {
		ins[i] = c.in
	}
	j, _ := json.Marshal(ins)
	out := nodeRun(t, "UTC", "const { parseNum } = await import('"+webURL(t, "lib/num.ts")+"'); console.log(JSON.stringify("+string(j)+".map(parseNum)))")
	var got []any
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != len(cases) {
		t.Fatalf("خرج node: %q (%v)", out, err)
	}
	for i, c := range cases {
		if got[i] != c.want {
			t.Errorf("TestFix_C33: parseNum(%q) = %v، المتوقع %v", c.in, got[i], c.want)
		}
	}
	if !strings.Contains(webFile(t, "ui/dialogs.tsx"), "الفارزة للآلاف بس") {
		t.Error("TestFix_C33: الحوار ما يوضح ليش «1,5» مرفوض")
	}
}

// TestFix_C35_RadialMenuUsable كل أيقونة يسجلها السيرفر إلها رمز، والدائرة بس لعدد يكفيه القوس (الباقي لوحة).
func TestFix_C35_RadialMenuUsable(t *testing.T) {
	src := webFile(t, "ui/RadialMenu.tsx")
	icons := regexp.MustCompile(`(?s)export const ICONS[^{]*\{(.*?)\n\}`).FindStringSubmatch(src)
	if icons == nil {
		t.Fatal("ما لگيت ICONS")
	}
	have := map[string]bool{}
	for _, m := range regexp.MustCompile(`(\w+): '`).FindAllStringSubmatch(icons[1], -1) {
		have[m[1]] = true
	}
	used := map[string]bool{}
	filepath.WalkDir(filepath.Join("..", "..", "internal", "apps"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, _ := os.ReadFile(p)
		for _, m := range regexp.MustCompile(`Icon:\s*"([a-z_-]+)"`).FindAllStringSubmatch(string(b), -1) {
			used[m[1]] = true
		}
		return nil
	})
	if len(used) < 10 {
		t.Fatalf("أيقونات السيرفر قليلة؟ %v", used)
	}
	for ic := range used {
		if !have[ic] {
			t.Errorf("TestFix_C35: الأيقونة %q مالها رمز بالقائمة (تطلع •)", ic)
		}
	}
	m := regexp.MustCompile(`export const RADIAL_MAX = (\d+)`).FindStringSubmatch(src)
	gap := regexp.MustCompile(`const GAP = (\d+)`).FindStringSubmatch(src)
	if m == nil || gap == nil || !strings.Contains(src, "items.length <= RADIAL_MAX") {
		t.Fatal("TestFix_C35: الدائرة بلا حد — كل الخيارات على نص دائرة")
	}
	n, _ := strconv.Atoi(m[1])
	g, _ := strconv.Atoi(gap[1])
	// نص دائرة نصف قطرها R = GAP·n/π: الوتر بين خيارين جيران لازم ≥ عرض الخيار (84)
	r := float64(g*n) / math.Pi
	if chord := 2 * r * math.Sin(math.Pi/float64(2*n)); n > 8 || chord < 84 {
		t.Errorf("TestFix_C35: %d خيار بنص دائرة — المسافة %.0f أقل من عرض الخيار", n, chord)
	}
}

// TestFix_L36_BookingEventsInArabic كل نوع حدث يكتبه تطبيق الحجوزات إله اسم عربي بقصة الحجز.
func TestFix_L36_BookingEventsInArabic(t *testing.T) {
	src := webFile(t, "admin/Bookings.tsx")
	ev := regexp.MustCompile(`(?s)const EVENT: Record<string, string> = \{(.*?)\n\}`).FindStringSubmatch(src)
	if ev == nil {
		t.Fatal("ما لگيت EVENT")
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "internal", "apps", "bookings", "*.go"))
	kinds := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range regexp.MustCompile(`event\(ctx, \w+, [^,]+, "([a-z_]+)"`).FindAllStringSubmatch(string(b), -1) {
			kinds[m[1]] = true
		}
	}
	if len(kinds) < 10 {
		t.Fatalf("أنواع الأحداث قليلة؟ %v", kinds)
	}
	for k := range kinds {
		if !regexp.MustCompile(`\b` + k + `: '`).MatchString(ev[1]) {
			t.Errorf("TestFix_L36: الحدث %q يطلع بالإنكليزي بقصة الحجز", k)
		}
	}
}

// TestFix_L51_DialogsKeyboard الحوارات: Escape يسد والـTab ما يطلع للخلفية، الخطر يبدي على «إلغاء»، والقائمة تنسد بـEscape، ورابط «تخطى للمحتوى».
func TestFix_L51_DialogsKeyboard(t *testing.T) {
	for f, src := range webFiles(t) {
		if strings.Contains(src, `className="modal"`) && !strings.Contains(src, "useDialogKeys(") {
			t.Errorf("TestFix_L51: %s بيه حوار بلا useDialogKeys (Escape والتركيز)", f)
		}
	}
	kit := webFile(t, "ui/kit.tsx")
	for _, want := range []string{"e.key === 'Escape'", "e.key === 'Tab'", "prev.focus()"} {
		if !strings.Contains(kit, want) {
			t.Errorf("TestFix_L51: useDialogKeys ناقص %q", want)
		}
	}
	// زر «إلغاء» نفسه — بغض النظر عن ترتيب الخصائص (type="button" وغيره)
	cancelFocus := regexp.MustCompile(`<button\b[^\n]*\bclassName="btn"[^\n]*\bautoFocus=\{danger\}[^\n]*>إلغاء</button>`)
	if d := webFile(t, "ui/dialogs.tsx"); !cancelFocus.MatchString(d) {
		t.Error("TestFix_L51: تأكيد الخطر لازم يبدي التركيز على «إلغاء»")
	}
	shell := webFile(t, "Shell.tsx")
	for _, want := range []string{"e.key === 'Escape' && setOpen(false)", `className="skip-link"`, `id="main"`} {
		if !strings.Contains(shell, want) {
			t.Errorf("TestFix_L51: Shell ناقص %q", want)
		}
	}
}

// TestFix_L54_OptionalNoteCanBeEmpty الملاحظة الاختيارية تنترك فاضية — مو «اكتب -».
func TestFix_L54_OptionalNoteCanBeEmpty(t *testing.T) {
	for f, src := range webFiles(t) {
		if strings.Contains(src, "«-» إذا ماكو") {
			t.Errorf("TestFix_L54: %s يطلب «-» للملاحظة الاختيارية", f)
		}
	}
}

// TestFix_L57_MyPagesDistinctIcons صفحات «أنا» كل وحدة بأيقونة (الفني يميّز حجوزاتي من عدتي).
func TestFix_L57_MyPagesDistinctIcons(t *testing.T) {
	src := webFile(t, "lib/pages.ts")
	seen := map[string]string{}
	for _, m := range regexp.MustCompile(`\{ path: '([^']+)', label: '[^']+', icon: '([^']+)', section: 'me'`).FindAllStringSubmatch(src, -1) {
		if other, ok := seen[m[2]]; ok {
			t.Errorf("TestFix_L57: %s و%s نفس الأيقونة %s", other, m[1], m[2])
		}
		seen[m[2]] = m[1]
	}
	if len(seen) < 5 {
		t.Fatalf("صفحات «أنا» قليلة؟ %v", seen)
	}
}

// TestFix_L58_TimesInBaghdad التاريخ والوقت والـ«اليوم» بتوقيت بغداد — مو توقيت الجهاز ولا UTC.
func TestFix_L58_TimesInBaghdad(t *testing.T) {
	kit := webFile(t, "ui/kit.tsx")
	if !strings.Contains(kit, "export { TZ, today, nowLocal, thisMonth, shiftMonth, atBaghdad } from '../lib/time'") {
		t.Error("TestFix_L58: kit ما ياخذ الوقت من lib/time")
	}
	for _, fn := range []string{"export const fmtDate =", "export const fmtDateTime ="} {
		i := strings.Index(kit, fn)
		if i < 0 {
			t.Fatalf("ما لگيت %s", fn)
		}
		if line := kit[i : i+strings.Index(kit[i:], "\n")]; !strings.Contains(line, "timeZone: TZ") {
			t.Errorf("TestFix_L58: %s بلا توقيت بغداد", fn)
		}
	}
	for f, src := range webFiles(t) {
		if strings.Contains(src, "new Date().toISOString().slice(0, 10)") {
			t.Errorf("TestFix_L58: %s ياخذ «اليوم» من UTC", f)
		}
	}
}

// TestFix_L58_NoDeviceTimeZone (الجولة ٢) ماكو شاشة تحسب الوقت بتوقيت الجهاز: الافتراضي (وقت سند الصرف)، الشهر، السنة،
// وقيمة datetime-local تنبعث بتوقيت بغداد (+03:00) مو new Date(v) — بجهاز بتوقيت ثاني چانت تنزاح ساعات أو شهر.
func TestFix_L58_NoDeviceTimeZone(t *testing.T) {
	bad := map[string]*regexp.Regexp{
		"getTimezoneOffset (توقيت الجهاز)":              regexp.MustCompile(`getTimezoneOffset`),
		"السنة/الشهر من ساعة الجهاز":                    regexp.MustCompile(`new Date\(\)\.get(FullYear|Month|Date|Hours)\(`),
		"setMonth على تاريخ محلي ثم UTC":                regexp.MustCompile(`\.setMonth\(`),
		"قيمة datetime-local بـnew Date (توقيت الجهاز)": regexp.MustCompile(`new Date\(\w+\.\w+\)\.toISOString\(\)`),
		"الشهر من UTC":                                  regexp.MustCompile(`toISOString\(\)\.slice\(0, 7\)`),
	}
	for f, src := range webFiles(t) {
		for why, re := range bad {
			if re.MatchString(src) {
				t.Errorf("TestFix_L58: %s — %s", f, why)
			}
		}
	}
	// lib/time بأي توقيت جهاز يعطي نفس وقت بغداد. اللحظة ثابتة: 2026-11-30 22:30 UTC = 2026-12-01 01:30 ببغداد.
	script := `const fixed = Date.UTC(2026, 10, 30, 22, 30); const R = Date
globalThis.Date = class extends R { constructor(...a) { if (a.length) super(...a); else super(fixed) } static now() { return fixed } }
const m = await import('` + webURL(t, "lib/time.ts") + `')
console.log(JSON.stringify([m.today(), m.nowLocal(), m.thisMonth(), m.shiftMonth(m.thisMonth(), -1), m.shiftMonth('2026-01', -1), m.shiftMonth('2026-12', 1), new R(m.atBaghdad('2026-12-01T01:30')).getTime() === fixed]))`
	want := `["2026-12-01","2026-12-01T01:30","2026-12","2026-11","2025-12","2027-01",true]`
	for _, tz := range []string{"UTC", "America/Los_Angeles", "Asia/Tokyo", "Asia/Baghdad"} {
		if got := nodeRun(t, tz, script); got != want {
			t.Errorf("TestFix_L58: بتوقيت جهاز %s: %s، المتوقع %s", tz, got, want)
		}
	}
	if !strings.Contains(webFile(t, "admin/FinanceB.tsx"), "paidAt: nowLocal()") {
		t.Error("TestFix_L58: وقت سند الصرف الافتراضي مو من nowLocal (بغداد)")
	}
}

// TestFix_L59_FileButtonsKeyboard زر الملف (label.btn + input[hidden]) يوصله الـTab: الإدخال شفاف، مو display:none.
func TestFix_L59_FileButtonsKeyboard(t *testing.T) {
	css := webFile(t, "index.css")
	if !regexp.MustCompile(`label\.btn > input\[type=file\]\[hidden\] \{ display: block;[^}]*opacity: 0`).MatchString(css) || !strings.Contains(css, "label.btn:focus-within") {
		t.Error("TestFix_L59: زر الملف ما يوصله الكيبورد")
	}
}

// TestFix_L39_MonitorOpens «فتح» بصندوق البلاغات يفتح التفاصيل بمسار المراقبة (finance.monitor)، مو زر ميت.
func TestFix_L39_MonitorOpens(t *testing.T) {
	routes := routeActions()
	for _, p := range []string{"GET /api/v1/finance/monitor/{booking}", "GET /api/v1/finance/monitor/{booking}/field", "GET /api/v1/finance/monitor/{booking}/photos/{file}"} {
		if routes[p] != "finance.monitor" {
			t.Errorf("TestFix_L39: %s على %q", p, routes[p])
		}
	}
	src := webFile(t, "admin/Finance.tsx")
	if strings.Contains(src, "onOpen={() => undefined}") || !strings.Contains(src, "api<Detail>('/finance/monitor/' + id)") || !strings.Contains(src, `base="/finance/monitor/"`) {
		t.Error("TestFix_L39: «فتح» بالصندوق ميت أو ينادي مسار التدقيق")
	}
}

// TestFix_L47_PriceCalculatorUsed حاسبة السعر (/services/quote) تنعرض بفورم الحجز والإضافة والعرض قبل الحفظ.
func TestFix_L47_PriceCalculatorUsed(t *testing.T) {
	if !strings.Contains(webFile(t, "ui/PriceCalc.tsx"), "post<Quote>('/services/quote', g)") {
		t.Error("TestFix_L47: الحاسبة ما تنادي /services/quote")
	}
	if routeActions()["POST /api/v1/services/quote"] != "services.view" {
		t.Error("TestFix_L47: /services/quote مو لكل موظف")
	}
	for f, n := range map[string]int{"admin/Bookings.tsx": 2, "admin/Quotations.tsx": 1} {
		if c := strings.Count(webFile(t, f), "<QuoteTotal"); c < n {
			t.Errorf("TestFix_L47: %s بيه %d حاسبة (المتوقع %d)", f, c, n)
		}
	}
}

// TestFix_L23_SweepDetectsNotFound فحص الأدوار يلگى «الصفحة غير موجودة» بالـtestid، ويضغط التبويبات.
func TestFix_L23_SweepDetectsNotFound(t *testing.T) {
	if !strings.Contains(webFile(t, "pages/NotFound.tsx"), `data-testid="not-found"`) {
		t.Error("TestFix_L23: NotFound بلا data-testid")
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "e2e", "role-sweep.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "page.locator('h1')") || !strings.Contains(s, "[data-testid=not-found]") || !strings.Contains(s, "[role=tablist] button") || !strings.Contains(s, "route.fulfill(") {
		t.Error("TestFix_L23: role-sweep ما يلگى الصفحة الغايبة أو ما يضغط التبويبات (أو يكتب على السيرفر)")
	}
}

// TestFix_L23_SweepKnowsOwnerOnly (الجولة ٢) الفحص ياخذ «منو» من docs/MAP.md: فعل «المالك بس» ما ينفحص بموظف
// (چان رفض «ما تنمنح بدور» ينحسب «سجلاته هو» فالموظف بلا منحة ← «الصفحة مو موجودة» كاذبة)، وحد الدخول ينطر مو يوقف.
func TestFix_L23_SweepKnowsOwnerOnly(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "e2e", "role-sweep.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "selfOnly = true") || !strings.Contains(s, "docs/MAP.md") || !strings.Contains(s, "who[action] === 'المالك بس'") || !strings.Contains(s, "const selfOnly = NO_GRANT.includes(who[action])") {
		t.Error("TestFix_L23: role-sweep يخمّن «سجلاته هو» من رفض الدور بدل عمود «منو» بالخريطة")
	}
	if strings.Contains(s, "حد الدخول وقف الفحص") || !strings.Contains(s, "waitForTimeout(61000)") {
		t.Error("TestFix_L23: حد الدخول (429) يوقف الفحص بدل ما ينطر ويعيد")
	}
	// نفس قراءة السكربت للخريطة: كل فعل بصفحة إله «منو»، وأفعال «المالك بس» فعلاً OwnerOnly بالكتالوج
	mp, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "MAP.md"))
	if err != nil {
		t.Fatal(err)
	}
	who := map[string]string{}
	for _, m := range regexp.MustCompile("(?m)^\\| `([a-z_.]+)` \\| [^|\n]+ \\| ([^|\n]+?) \\|").FindAllStringSubmatch(string(mp), -1) {
		who[m[1]] = strings.TrimSpace(m[2])
	}
	owner := 0
	for _, m := range regexp.MustCompile(`path: '([^']+)'[^}]*?action: '([^']+)'`).FindAllStringSubmatch(webFile(t, "lib/pages.ts"), -1) {
		w, ok := who[m[2]]
		if !ok {
			t.Errorf("TestFix_L23: %s (%s) مو بعمود «منو» بالخريطة", m[2], m[1])
			continue
		}
		d, _ := core.Lookup(core.Action(m[2]))
		if (w == "المالك بس") != d.OwnerOnly {
			t.Errorf("TestFix_L23: %s بالخريطة %q والكتالوج OwnerOnly=%v", m[2], w, d.OwnerOnly)
		}
		if w == "المالك بس" {
			owner++
		}
	}
	if owner == 0 {
		t.Error("TestFix_L23: ما لگيت ولا فعل «المالك بس» بالصفحات — القراءة غلط")
	}
}

// TestFix_Prof_MenuNameIsTitle (توحيد ٤.١٩) اسم الصفحة بالقائمة (pages.ts) نفسه عنوانها (PageHead) — الموظف يعرف وين هو.
// المقارنة بالحروف بس (الإيموجي والرموز تنشال) مثل فحص القبول.
func TestFix_Prof_MenuNameIsTitle(t *testing.T) {
	strip := regexp.MustCompile(`[^\x{0600}-\x{06FF}A-Za-z ]`)
	norm := func(s string) string { return strings.Join(strings.Fields(strip.ReplaceAllString(s, "")), " ") }
	head := regexp.MustCompile(`<PageHead[^>]*?title=(?:"([^"]*)"|\{([^}]*)\})`)
	lit := regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	passed := regexp.MustCompile(`<([A-Z]\w*)[^>]*?\stitle="([^"]*)"`) // <SupplierList title="…" /> ← PageHead title={title}
	for _, p := range pages(t) {
		src := webFile(t, strings.TrimPrefix(p.File, "web/src/"))
		titles := map[string]bool{}
		for _, m := range head.FindAllStringSubmatch(src, -1) {
			titles[norm(m[1])] = true
			for _, l := range lit.FindAllStringSubmatch(m[2], -1) {
				titles[norm(l[1]+l[2])] = true
			}
			if strings.TrimSpace(m[2]) == "title" {
				for _, x := range passed.FindAllStringSubmatch(src, -1) {
					if x[1] != "PageHead" && x[1] != "Modal" && x[1] != "Empty" && x[1] != "Stat" {
						titles[norm(x[2])] = true
					}
				}
			}
		}
		if !titles[norm(p.Label)] {
			t.Errorf("%s: اسم القائمة «%s» ما يطلع عنوان (PageHead) بـ%s", p.Path, p.Label, p.File)
		}
	}
}

// TestFix_Prof_EmptyHasReason (توحيد ٤.١٨) كل فراغ بـ<Empty> ويا سبب — ماكو «card empty» خام («ماكو مهام» بلا ليش).
func TestFix_Prof_EmptyHasReason(t *testing.T) {
	raw := regexp.MustCompile(`className=["'][^"']*\bempty\b[^"']*["']`)
	for rel, src := range webFiles(t) {
		if rel == "ui/kit.tsx" {
			continue
		}
		for _, line := range strings.Split(src, "\n") {
			for _, m := range raw.FindAllString(line, -1) {
				if !strings.Contains(m, "empty-") && !strings.Contains(line, "empty-reason") {
					t.Errorf("%s: فراغ خام بلا سبب %s — استعمل <Empty title reason>", rel, m)
				}
			}
		}
		for i := 0; ; {
			j := strings.Index(src[i:], "<Empty ")
			if j < 0 {
				break
			}
			i += j
			end := strings.Index(src[i:], "/>")
			if end < 0 || !strings.Contains(src[i:i+end], "reason=") {
				t.Errorf("%s: <Empty> بلا reason: %.80s", rel, src[i:])
			}
			i += 7
		}
	}
}

// TestFix_Prof_SelectedTabCountSolid (توحيد ٣ الغامق) عدّاد التبويب المختار بلون صلب وتباين مضمون — مو أبيض شفاف فوگ الأزرق.
func TestFix_Prof_SelectedTabCountSolid(t *testing.T) {
	css := webFile(t, "index.css")
	m := regexp.MustCompile(`\.tabs > button\[aria-selected='true'\] \.count \{([^}]*)\}`).FindStringSubmatch(css)
	if m == nil || strings.Contains(m[1], "/ ") || strings.Contains(m[1], "rgba") || !strings.Contains(m[1], "var(--primary-text)") {
		t.Fatalf("عدّاد التبويب المختار لازم خلفية صلبة ونص --primary-text: %v", m)
	}
}

// TestFix_Prof_UniParity (قبول professional — مقارنة بالجامعة): جرس الإشعارات بالشريط العلوي بعدّاد (بس لماسك صفحة الإشعارات)،
// فلاتر الحجوزات وسجل التدقيق بالرابط، والإعلانات بالرئيسية ما تتكدّس بلا حد.
func TestFix_Prof_UniParity(t *testing.T) {
	shell := webFile(t, "Shell.tsx")
	top := shell[strings.Index(shell, `<header className="topbar">`):strings.Index(shell, `</header>`)]
	if !strings.Contains(top, `{has('/me/notifications') && <Bell`) || !strings.Contains(shell, `'/me/notifications?unread=1'`) {
		t.Error("جرس الإشعارات بالشريط العلوي (مشروط بـhas) ويا عدد غير المقروء")
	}
	for _, f := range []string{"admin/Bookings.tsx", "admin/Audit.tsx"} {
		if !strings.Contains(webFile(t, f), "useUrlFilters(") {
			t.Errorf("%s: الفلاتر لازم بالرابط (useUrlFilters)", f)
		}
	}
	if ann := webFile(t, "admin/Announcements.tsx"); !strings.Contains(ann, "list.slice(0, HOME_ANN)") {
		t.Error("الإعلانات بالرئيسية بحد (HOME_ANN) والباقي بزر")
	}
}
