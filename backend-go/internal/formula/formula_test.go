package formula

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

func env() Env {
	return NewEnv(today, map[string]Value{
		"الانجاز":      Num(40),
		"المخطط":       Num(55),
		"قيمة_العقد":   Num(150_000_000),
		"المصروف":      Num(90_000_000),
		"موعد_التسليم": Date(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)),
		"المرحلة":      Str("تنفيذ"),
		"خلص":          Bool(false),
		"الخصم":        Null(),
		"نوع_العمل":    Str("طاقة شمسية"),
	})
}

func known(s string) bool { _, ok := env().Vars[s]; return ok }

func run(t *testing.T, src string) Value {
	t.Helper()
	p, err := Compile(src, known, nil)
	if err != nil {
		t.Fatalf("%q: ترجمة: %v", src, err)
	}
	v, err := p.Eval(env())
	if err != nil {
		t.Fatalf("%q: حساب: %v", src, err)
	}
	return v
}

func TestValues(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"1 + 2 * 3", "7"},
		{"(1 + 2) * 3", "9"},
		{"٢ ^ ٣", "8"},
		{"-2 ^ 2", "-4"},
		{"10%", "0.1"},
		{"قيمة_العقد * 5%", "7500000"},
		{"١٠٠_٠٠٠ / ٤", "25000"},
		{"3٫5 + 1", "4.5"},
		{`اذا الانجاز < المخطط - 10 فـ "أحمر" والا اذا الانجاز < المخطط فـ "أصفر" والا "أخضر"`, "أحمر"},
		{`إذا الإنجاز >= 40 ف "تمام" وإلا "لا"`, "تمام"},
		{`اذا خلص فـ 0 والا اليوم - موعد_التسليم`, "12"},
		{`if not خلص then 1 else 2`, "1"},
		{`اذا قيمة_العقد > 100000000 فـ 5% والا 10%`, "0.05"},
		{"خلي الربح = قيمة_العقد - المصروف\nخلي النسبة = نسبة(الربح، قيمة_العقد)\nتقريب(النسبة)", "40"},
		{"بديل(الخصم، 0) + 1", "1"},
		{"فارغ(الخصم)", "صح"},
		{"الانجاز > 10 والمصروف > 5", "صح"},
		{"الانجاز > 10 و ليس خلص", "صح"},
		{"الانجاز > 50 او المرحلة = \"تنفيذ\"", "صح"},
		{"المرحلة = 'تنفيذ'", "صح"},
		{"يحتوي(نوع_العمل، «طاقة»)", "صح"},
		{"اختار(المرحلة، \"تنفيذ\"، 1، \"تسليم\"، 2، 0)", "1"},
		{"تقريب(1234567، -3)", "1235000"},
		{"ضمن(150، 0، 100)", "100"},
		{"قسمة(5، 0، -1)", "-1"},
		{"اكبر(1، 7، 3) + اصغر(4، 2)", "9"},
		{"موعد_التسليم + 30", "2026-12-31"},
		{"ايام_بين(موعد_التسليم، اليوم)", "12"},
		{"يوم_الاسبوع(اليوم)", "2"}, // 13-12-2026 أحد
		{"\"المتبقي: \" + (قيمة_العقد - المصروف)", "المتبقي: 60000000"},
		{"# ملاحظة\n1 + 1 // تعليق", "2"},
		{"المخطط ≥ 55 و الانجاز ≠ 41", "صح"},
		{"اذا الانجاز > 90 فـ 1", "—"},
	}
	for _, c := range cases {
		if got := run(t, c.src).String(); got != c.want {
			t.Errorf("%q = %q، المتوقع %q", c.src, got, c.want)
		}
	}
}

func errOf(t *testing.T, src string) *Error {
	t.Helper()
	p, err := Compile(src, known, nil)
	if err == nil {
		_, err = p.Eval(env())
	}
	if err == nil {
		t.Fatalf("%q: متوقع خطأ", src)
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("%q: خطأ مو من النوع: %v", src, err)
	}
	return e
}

func TestErrors(t *testing.T) {
	cases := []struct{ src, has string }{
		{"الانجاز +", "ناقصة"},
		{"(1 + 2", "قوس"},
		{"الانجز + 1", "ما أعرف الخانة"},
		{"1 / 0", "قسمة على صفر"},
		{"الخصم + 1", "فارغة"},
		{"اذا الانجاز فـ 1 والا 2", "صح أو غلط"},
		{"اذا الانجاز > 1 1", "فـ"},
		{"1 < 2 < 3", "مقارنتين"},
		{"\"نص\" * 2", "ما ينفع"},
		{"اكبر()", "تاخذ"},
		{"مدري(1)", "ما أعرف دالة"},
		{"خلي س = 1", "سطر أخير"},
		{"5الانجاز", "لازق"},
		{"1 $ 2", "علامة"},
		{"", "فاضية"},
		{strings.Repeat("(", 60) + "1" + strings.Repeat(")", 60), "متداخلة"},
		{"1 2", "ما فهمت"},
	}
	for _, c := range cases {
		e := errOf(t, c.src)
		if !strings.Contains(e.Msg, c.has) {
			t.Errorf("%q: الرسالة %q ما بيها %q", c.src, e.Msg, c.has)
		}
	}
	e := errOf(t, "1 +\n  الانجز")
	if e.Line != 2 || e.Col != 3 || e.Unknown != "الانجز" {
		t.Errorf("المكان: %+v", e)
	}
	if e := errOf(t, "الخصم * 2"); e.NullField != "الخصم" {
		t.Errorf("الخانة الفارغة: %+v", e)
	}
}

func TestRefsAndLimits(t *testing.T) {
	p, err := Compile("خلي س = الانجاز + المخطط\nس + الانجاز + اليوم - اليوم", known, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Refs(), ","); got != "الانجاز,المخطط" {
		t.Errorf("refs = %s", got)
	}
	if _, err := Compile(strings.Repeat("1+", 3000)+"1", nil, nil); err == nil {
		t.Error("لازم يرفض الطويل")
	}
	if Closest("الانجز", []string{"الإنجاز", "المخطط"}) != "الإنجاز" {
		t.Error("الاقتراح")
	}
}
