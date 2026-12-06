package main

import (
	"math"
	"os"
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
	for _, want := range []string{"const canMove = s.can('stock.move')", "{canMove && <button className=\"btn sm primary\" onClick={() => setMoving(p)}>حركة</button>}", "{moving && canMove && <MoveForm"} {
		if !strings.Contains(src, want) {
			t.Errorf("TestFix_C10: ناقص %q", want)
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
	kit := webFile(t, "ui/kit.tsx")
	for _, want := range []string{"[٠-٩]", "[۰-۹]", "[,٬\\s_]", "return Number.isFinite(n) ? n : null"} {
		if !strings.Contains(kit, want) {
			t.Errorf("TestFix_C33: parseNum ناقص %q", want)
		}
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
	if d := webFile(t, "ui/dialogs.tsx"); !strings.Contains(d, `<button className="btn" autoFocus={danger}`) {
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
	for _, fn := range []string{"export const fmtDate =", "export const fmtDateTime =", "export const today ="} {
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
