package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

var updateMap = flag.Bool("update", false, "يكتب docs/MAP.md من الكود")

// TestMapIsCurrent «وين أروح» (docs/MAP.md) تتولد من الكود نفسه: التطبيقات، جداولها، أفعالها، مساراتها، وصفحاتها.
// أي تطبيق أو جدول أو فعل أو صفحة جديدة بدون تحديث الخريطة = الاختبار يطيح.
// التحديث: cd server && go test ./cmd/api -run TestMapIsCurrent -update
// TestMap_EveryPageHasFile كل صفحة بالخريطة إلها ملف — حتى «import X, { Y }» و«() => <X mode=… />».
func TestMap_EveryPageHasFile(t *testing.T) {
	for _, p := range pages(t) {
		if p.File == "" {
			t.Errorf("الصفحة %s (%s) بلا ملف بالخريطة", p.Path, p.Label)
		}
	}
}

func TestMapIsCurrent(t *testing.T) {
	got := buildMap(t)
	path := filepath.Join("..", "..", "..", "docs", "MAP.md")
	if *updateMap {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	old, err := os.ReadFile(path)
	if err != nil || string(old) != got {
		t.Fatalf("docs/MAP.md مو محدّثة — شغّل: cd server && go test ./cmd/api -run TestMapIsCurrent -update")
	}
}

type page struct{ Path, Label, Action, File string }

var (
	tableRe   = regexp.MustCompile(`(?i)CREATE TABLE (\w+)`)
	pageRe    = regexp.MustCompile(`\{ path: '([^']+)', label: '([^']+)',.*action: '([^']+)' \}`)
	importRe  = regexp.MustCompile(`import (\w+)?(?:,\s*)?(?:\{([^}]+)\})? from '\./((?:pages|admin)/\w+)'`)
	mappingRe = regexp.MustCompile(`'(/[^']*)': (?:\(\) => <)?(\w+)`)
)

// pages من سجل الواجهة (web/src/lib/pages.ts) وملف كل صفحة (web/src/App.tsx).
func pages(t *testing.T) []page {
	web := filepath.Join("..", "..", "..", "web", "src")
	reg, err := os.ReadFile(filepath.Join(web, "lib", "pages.ts"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := os.ReadFile(filepath.Join(web, "App.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	fileOf := map[string]string{}
	for _, m := range importRe.FindAllStringSubmatch(string(app), -1) {
		names := strings.Split(m[2], ",")
		if m[1] != "" {
			names = append(names, m[1])
		}
		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" {
				fileOf[n] = "web/src/" + m[3] + ".tsx"
			}
		}
	}
	comp := map[string]string{}
	for _, m := range mappingRe.FindAllStringSubmatch(string(app), -1) {
		comp[m[1]] = fileOf[m[2]]
	}
	var out []page
	for _, m := range pageRe.FindAllStringSubmatch(string(reg), -1) {
		out = append(out, page{Path: m[1], Label: m[2], Action: m[3], File: comp[m[1]]})
	}
	if len(out) == 0 {
		t.Fatal("ما لگيت صفحات بـpages.ts — تغيّرت صيغته؟")
	}
	return out
}

func readme(app string) string {
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "apps", app, "README.md"))
	if err != nil {
		return ""
	}
	first := strings.SplitN(string(b), "\n", 2)[0]
	if i := strings.Index(first, "—"); i >= 0 {
		return strings.TrimSpace(first[i+len("—"):])
	}
	return ""
}

func buildMap(t *testing.T) string {
	rt := core.NewRouter(nil, nil)
	mount(rt, build(nil, ""))
	migs, err := db.All()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join("..", "..", "internal", "apps"))
	if err != nil {
		t.Fatal(err)
	}
	var apps []string
	for _, e := range entries {
		if e.IsDir() {
			apps = append(apps, e.Name())
		}
	}
	sort.Strings(apps)
	known := map[string]bool{}
	for _, a := range apps {
		known[a] = true
	}
	appOf := func(code string) string {
		p := strings.SplitN(code, ".", 2)[0]
		if known[p] {
			return p
		}
		return "?"
	}
	routesOf := map[core.Action][]string{}
	for _, r := range rt.Routes() {
		routesOf[r.Action] = append(routesOf[r.Action], r.Pattern)
	}
	pgs := pages(t)

	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w("# وين أروح — خريطة النظام (v2)\n\n")
	w("> **تتولد من الكود** (`server/cmd/api/map_test.go`) — لا تعدلها باليد. أي تطبيق أو جدول أو فعل أو صفحة جديدة والخريطة ما تحدثت = الاختبارات تطيح.\n")
	w("> التحديث: `cd server && go test ./cmd/api -run TestMapIsCurrent -update`\n\n")
	w("## من تصير مشكلة\n")
	w("1. **منو سوّى شنو ومتى:** جدول `audit_log` — كل كتابة وكل رفض (الفعل، السجل، القديم والجديد، السبب). مثال:\n")
	w("   `SELECT at, actor_id, action, outcome, reason, changes FROM audit_log WHERE target_id = '<رقم السجل>' ORDER BY at DESC;`\n")
	w("2. **واحد يگول «الصفحة مو موجودة»:** الرفض يرجع 404 وينسجل بـ`audit_log` بـ`outcome = 'denied'` ويا السبب (`no_grant`، `no_scope`، `needs_global`…). شاشة «صلاحياتي» تبين شنو يملك.\n")
	w("3. **وين الكود:** دوّر الفعل أو المسار بالجدول تحت ← مجلد التطبيق ← `README.md` بيه القواعد، و`service.go` (أو اسم التطبيق) هو مكان الكتابة الوحيد.\n")
	w("4. **التعديل اليدوي على القاعدة:** الحذف ممنوع بالـtriggers بكل التطبيقات، والسجل المسكّر ما يتعدل — التصحيح يصير بسجل جديد أو إيقاف بسبب، مو بتعديل القديم.\n\n")

	w("## التطبيقات\n| التطبيق | شنو | المجلد | الجداول | الأفعال | الصفحات |\n|---|---|---|---|---|---|\n")
	tablesOf := map[string][]string{}
	for _, m := range migs {
		for _, x := range tableRe.FindAllStringSubmatch(m.SQL, -1) {
			tablesOf[m.App] = append(tablesOf[m.App], x[1])
		}
	}
	actionsOf := map[string][]core.ActionDef{}
	for _, d := range core.Catalog() {
		actionsOf[appOf(string(d.Code))] = append(actionsOf[appOf(string(d.Code))], d)
	}
	pagesOf := map[string]int{}
	for _, p := range pgs {
		pagesOf[appOf(p.Action)]++
	}
	for _, a := range apps {
		if readme(a) == "" {
			t.Errorf("التطبيق %s بلا README.md (أول سطر: «# %s — شنو يسوي»)", a, a)
		}
		w("| [%s](#%s) | %s | `server/internal/apps/%s/` | %d | %d | %d |\n", a, a, readme(a), a, len(tablesOf[a]), len(actionsOf[a]), pagesOf[a])
	}
	if len(actionsOf["?"]) > 0 {
		w("\n⚠️ أفعال ما تطابق اسم أي تطبيق: ")
		for _, d := range actionsOf["?"] {
			w("`%s` ", d.Code)
		}
		w("\n")
	}

	who := func(d core.ActionDef) string {
		switch {
		case d.Public:
			return "عام (بلا دخول)"
		case d.SelfOnly:
			return "سجلاته هو"
		case d.Authenticated:
			return "أي داخل"
		case d.OwnerOnly:
			return "المالك بس"
		case d.GlobalOnly:
			return "منحة الشركة كلها"
		case d.Unscoped != "":
			return "بالصلاحية (بلا وحدة)"
		}
		return "بالصلاحية، بنطاق الوحدة"
	}
	for _, a := range apps {
		w("\n## %s\n", a)
		w("- **المجلد:** `server/internal/apps/%s/` — القواعد بـ`README.md`\n", a)
		if ts := tablesOf[a]; len(ts) > 0 {
			w("- **الجداول:** `%s`\n", strings.Join(ts, "` · `"))
		}
		if ds := actionsOf[a]; len(ds) > 0 {
			sort.Slice(ds, func(i, j int) bool { return ds[i].Code < ds[j].Code })
			w("\n| الفعل | شنو | منو | المسارات |\n|---|---|---|---|\n")
			for _, d := range ds {
				rs := routesOf[d.Code]
				routes := "—"
				if len(rs) > 0 {
					routes = "`" + strings.Join(rs, "`<br>`") + "`"
				}
				w("| `%s` | %s | %s | %s |\n", d.Code, d.LabelAr, who(d), routes)
			}
		}
		var mine []page
		for _, p := range pgs {
			if appOf(p.Action) == a {
				mine = append(mine, p)
			}
		}
		if len(mine) > 0 {
			w("\n| الصفحة | المسار | الفعل | الملف |\n|---|---|---|---|\n")
			for _, p := range mine {
				w("| %s | `%s` | `%s` | `%s` |\n", p.Label, p.Path, p.Action, p.File)
			}
		}
	}
	return b.String()
}
