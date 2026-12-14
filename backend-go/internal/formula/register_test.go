package formula

import "testing"

// كل بند جاهز بالسجل الموحد ينبني على قسم وحدته بلا خطأ، والناقص إله سبب.
func TestRegisterCompiles(t *testing.T) {
	ready, missing := 0, 0
	seen := map[string]bool{}
	for _, it := range Register() {
		if seen[it.No] {
			t.Errorf("رقم مكرر %s", it.No)
		}
		seen[it.No] = true
		m := ModuleByKey(it.Unit)
		if m == nil || !m.IsUnit() {
			t.Errorf("%s: الوحدة %s مو موجودة", it.No, it.Unit)
			continue
		}
		if !it.Ready() {
			missing++
			if it.Missing == "" {
				t.Errorf("%s: ناقص بلا سبب", it.No)
			}
			continue
		}
		ready++
		if it.Missing != "" || it.Type == "" || (it.Direction != DirUp && it.Direction != DirDown) {
			t.Errorf("%s: بند جاهز ناقص النوع أو الاتجاه", it.No)
		}
		if _, err := Compile(it.Expr, m.Known, nil); err != nil {
			t.Errorf("%s «%s»: %v", it.No, it.Name, err)
		}
	}
	if ready+missing != 40 || ready != 28 || missing != 12 {
		t.Errorf("جاهز %d ناقص %d", ready, missing)
	}
}

func TestNullVar(t *testing.T) {
	known := func(s string) bool { return s == "س" || s == "ص" }
	vals := map[string]Value{"س": Num(5), "ص": Num(0)}
	for src, want := range map[string]string{
		"قسمة(س × 100، ص، بلا_قيمة)": "null",
		"قسمة(س، 2، بلا_قيمة)":       "2.5",
		"قسمة(س، ص، 0)":              "0",
	} {
		p, err := Compile(src, known, nil)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		v, err := p.Eval(Env{Vars: vals})
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		got := v.String()
		if v.IsNull() {
			got = "null"
		}
		if got != want {
			t.Errorf("%s = %s، المفروض %s", src, got, want)
		}
	}
}

// البنود الي خاناتها ممكن تكون فارغة (شهر بلا بيانات) تطلع «—» مو خطأ.
func TestRegisterNullSafe(t *testing.T) {
	for _, it := range Register() {
		if !it.Ready() {
			continue
		}
		m := ModuleByKey(it.Unit)
		p, err := Compile(it.Expr, m.Known, nil)
		if err != nil {
			t.Fatal(err)
		}
		vars := map[string]Value{}
		for _, f := range m.Fields {
			if f.Type == TPct && (f.Name == "انجاز_المشاريع" || f.Name == "مخطط_المشاريع" || f.Name == "الاداء_قبل_التدريب" || f.Name == "الاداء_بعد_التدريب") {
				vars[Norm(f.Name)] = Null()
			} else {
				vars[Norm(f.Name)] = Num(0)
			}
		}
		if _, err := p.Eval(Env{Vars: vars}); err != nil {
			t.Errorf("%s «%s» على شهر فاضي: %v", it.No, it.Name, err)
		}
	}
}
