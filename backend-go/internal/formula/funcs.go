package formula

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type fnDef struct {
	names   []string // الاسم العربي أولاً
	min     int
	max     int // -1 = بلا حد
	desc    string
	example string
	fn      func(ev *evaluator, n *node, a []Value) Value
	lazy    func(ev *evaluator, n *node) Value // تحسب قيمها بنفسها (بديل)
}

func (f fnDef) arity() string {
	switch {
	case f.max < 0:
		return fmt.Sprintf("%d قيمة أو أكثر", f.min)
	case f.min == f.max:
		return fmt.Sprintf("%d قيمة", f.min)
	}
	return fmt.Sprintf("من %d لـ%d قيم", f.min, f.max)
}

var funcs = map[string]fnDef{}

// FuncDoc وصف دالة للشاشة ولماتركس.
type FuncDoc struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Desc    string   `json:"desc"`
	Example string   `json:"example"`
}

var funcDocs []FuncDoc

func funcNames() []string {
	out := []string{}
	for _, d := range funcDocs {
		out = append(out, d.Name)
	}
	return out
}

// Funcs الدوال الجاهزة.
func Funcs() []FuncDoc { return funcDocs }

func def(f fnDef) {
	for _, n := range f.names {
		funcs[Norm(n)] = f
	}
	funcDocs = append(funcDocs, FuncDoc{Name: f.names[0], Aliases: f.names[1:], Desc: f.desc, Example: f.example})
}

func (ev *evaluator) num(n *node, v Value, i int) float64 {
	if v.K == KNull {
		ev.failNull(n.a[i], v)
	}
	if v.K != KNum {
		ev.fail(n.a[i], "الدالة «%s» تحتاج رقم هنا، مو %s", n.raw, v.KindName())
	}
	return v.N
}

func (ev *evaluator) date(n *node, v Value, i int) time.Time {
	if v.K == KNull {
		ev.failNull(n.a[i], v)
	}
	if v.K == KStr {
		if t, ok := parseDate(v.S); ok {
			return t
		}
	}
	if v.K != KDate {
		ev.fail(n.a[i], "الدالة «%s» تحتاج تاريخ هنا، مو %s", n.raw, v.KindName())
	}
	return v.T
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if d := digitVal(r); d >= 0 {
			b.WriteRune(rune('0' + d))
		} else {
			b.WriteRune(r)
		}
	}
	s = b.String()
	for _, l := range []string{"2006-01-02", "2006/01/02", "02/01/2006", "2006-1-2", "2/1/2006"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func nums(ev *evaluator, n *node, a []Value) []float64 {
	out := make([]float64, 0, len(a))
	for i, v := range a {
		out = append(out, ev.num(n, v, i))
	}
	return out
}

func init() {
	def(fnDef{names: []string{"اكبر", "اعلى", "max"}, min: 1, max: -1, desc: "أكبر قيمة", example: "اكبر(س، 0)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			xs := nums(ev, n, a)
			m := xs[0]
			for _, x := range xs[1:] {
				m = math.Max(m, x)
			}
			return Num(m)
		}})
	def(fnDef{names: []string{"اصغر", "اقل", "min"}, min: 1, max: -1, desc: "أصغر قيمة", example: "اصغر(الخصم، 10%)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			xs := nums(ev, n, a)
			m := xs[0]
			for _, x := range xs[1:] {
				m = math.Min(m, x)
			}
			return Num(m)
		}})
	def(fnDef{names: []string{"مجموع", "sum"}, min: 1, max: -1, desc: "مجموع القيم", example: "مجموع(أ، ب، ج)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			s := 0.0
			for _, x := range nums(ev, n, a) {
				s += x
			}
			return Num(s)
		}})
	def(fnDef{names: []string{"معدل", "متوسط", "avg"}, min: 1, max: -1, desc: "معدّل القيم", example: "معدل(أ، ب)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			s := 0.0
			xs := nums(ev, n, a)
			for _, x := range xs {
				s += x
			}
			return Num(s / float64(len(xs)))
		}})
	def(fnDef{names: []string{"تقريب", "قرب", "round"}, min: 1, max: 2, desc: "تقريب. القيمة الثانية عدد المراتب (سالب = لأقرب ألف: -3)", example: "تقريب(س، -3)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x := ev.num(n, a[0], 0)
			d := 0.0
			if len(a) > 1 {
				d = math.Round(ev.num(n, a[1], 1))
			}
			if d < -15 || d > 10 {
				ev.fail(n, "مراتب التقريب بين -15 و10")
			}
			p := math.Pow(10, d)
			return Num(math.Round(x*p) / p)
		}})
	def(fnDef{names: []string{"تنزيل", "floor"}, min: 1, max: 1, desc: "تقريب لتحت", example: "تنزيل(2.7)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(math.Floor(ev.num(n, a[0], 0))) }})
	def(fnDef{names: []string{"تصعيد", "ceil"}, min: 1, max: 1, desc: "تقريب لفوق", example: "تصعيد(2.1)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(math.Ceil(ev.num(n, a[0], 0))) }})
	def(fnDef{names: []string{"مطلق", "abs"}, min: 1, max: 1, desc: "القيمة بلا سالب", example: "مطلق(الفرق)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(math.Abs(ev.num(n, a[0], 0))) }})
	def(fnDef{names: []string{"جذر", "sqrt"}, min: 1, max: 1, desc: "الجذر التربيعي", example: "جذر(16)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x := ev.num(n, a[0], 0)
			if x < 0 {
				ev.fail(n, "ماكو جذر لرقم سالب")
			}
			return Num(math.Sqrt(x))
		}})
	def(fnDef{names: []string{"ضمن", "حصر", "clamp"}, min: 3, max: 3, desc: "يحصر القيمة بين حد أدنى وأعلى", example: "ضمن(س، 0، 100)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x, lo, hi := ev.num(n, a[0], 0), ev.num(n, a[1], 1), ev.num(n, a[2], 2)
			if lo > hi {
				ev.fail(n, "الحد الأدنى أكبر من الأعلى")
			}
			return Num(math.Min(math.Max(x, lo), hi))
		}})
	def(fnDef{names: []string{"قسمة", "div"}, min: 3, max: 3, desc: "قسمة آمنة: إذا المقسوم عليه صفر ترجع القيمة الثالثة (ويصير «بلا_قيمة» حتى تطلع فارغة)", example: "قسمة(المصروف، الميزانية، 0)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x, y := ev.num(n, a[0], 0), ev.num(n, a[1], 1)
			if y == 0 {
				if a[2].K == KNull {
					return Null()
				}
				return Num(ev.num(n, a[2], 2))
			}
			return Num(x / y)
		}})
	def(fnDef{names: []string{"نسبة", "percent"}, min: 2, max: 2, desc: "كم بالمية الجزء من الكل (صفر إذا الكل صفر)", example: "نسبة(المدفوع، قيمة_العقد)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x, y := ev.num(n, a[0], 0), ev.num(n, a[1], 1)
			if y == 0 {
				return Num(0)
			}
			return Num(x / y * 100)
		}})
	def(fnDef{names: []string{"فارغ", "empty"}, min: 1, max: 1, desc: "صح إذا الخانة فارغة (أو نص فاضي)", example: "فارغ(موعد_التسليم)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			return Bool(a[0].K == KNull || (a[0].K == KStr && strings.TrimSpace(a[0].S) == ""))
		}})
	def(fnDef{names: []string{"موجود", "exists"}, min: 1, max: 1, desc: "صح إذا الخانة بيها قيمة", example: "موجود(موعد_التسليم)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			return Bool(!(a[0].K == KNull || (a[0].K == KStr && strings.TrimSpace(a[0].S) == "")))
		}})
	def(fnDef{names: []string{"بديل", "coalesce"}, min: 2, max: -1, desc: "أول قيمة مو فارغة", example: "بديل(الخصم، 0)",
		lazy: func(ev *evaluator, n *node) Value {
			for _, a := range n.a {
				v := ev.eval(a)
				if v.K != KNull {
					return v
				}
			}
			return Null()
		}})
	def(fnDef{names: []string{"يحتوي", "contains"}, min: 2, max: 2, desc: "صح إذا النص بيه الكلمة", example: "يحتوي(نوع_العمل، \"طاقة\")",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			if a[0].K == KNull {
				return Bool(false)
			}
			return Bool(strings.Contains(Norm(a[0].String()), Norm(a[1].String())))
		}})
	def(fnDef{names: []string{"طول", "len"}, min: 1, max: 1, desc: "عدد حروف النص", example: "طول(الملاحظة)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			if a[0].K == KNull {
				return Num(0)
			}
			return Num(float64(len([]rune(a[0].String()))))
		}})
	def(fnDef{names: []string{"نص", "text"}, min: 1, max: 1, desc: "يحوّل القيمة لنص", example: "\"المتبقي: \" + نص(س)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Str(a[0].String()) }})
	def(fnDef{names: []string{"ايام_بين", "days"}, min: 2, max: 2, desc: "عدد الأيام من التاريخ الأول للثاني", example: "ايام_بين(تاريخ_البدء، اليوم)",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			x, y := ev.date(n, a[0], 0), ev.date(n, a[1], 1)
			return Num(math.Round(y.Sub(x).Hours() / 24))
		}})
	def(fnDef{names: []string{"تاريخ", "date"}, min: 1, max: 1, desc: "تاريخ من نص (سنة-شهر-يوم)", example: "تاريخ(\"2026-12-31\")",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Date(ev.date(n, a[0], 0)) }})
	def(fnDef{names: []string{"سنة", "year"}, min: 1, max: 1, desc: "سنة التاريخ", example: "سنة(اليوم)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(float64(ev.date(n, a[0], 0).Year())) }})
	def(fnDef{names: []string{"شهر", "month"}, min: 1, max: 1, desc: "شهر التاريخ (١–١٢)", example: "شهر(اليوم)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(float64(ev.date(n, a[0], 0).Month())) }})
	def(fnDef{names: []string{"يوم", "day"}, min: 1, max: 1, desc: "يوم التاريخ بالشهر", example: "يوم(اليوم)",
		fn: func(ev *evaluator, n *node, a []Value) Value { return Num(float64(ev.date(n, a[0], 0).Day())) }})
	def(fnDef{names: []string{"يوم_الاسبوع", "weekday"}, min: 1, max: 1, desc: "يوم الأسبوع: ١ السبت … ٧ الجمعة", example: "يوم_الاسبوع(اليوم) = 7",
		fn: func(ev *evaluator, n *node, a []Value) Value {
			return Num(float64((int(ev.date(n, a[0], 0).Weekday())+1)%7 + 1))
		}})
	def(fnDef{names: []string{"اختار", "choose"}, min: 3, max: -1, desc: "يختار حسب قيمة: اختار(س، قيمة١، نتيجة١، قيمة٢، نتيجة٢، …، الافتراضي)", example: "اختار(المرحلة، \"تنفيذ\"، 1، \"تسليم\"، 2، 0)",
		lazy: func(ev *evaluator, n *node) Value {
			key := ev.eval(n.a[0])
			rest := n.a[1:]
			for i := 0; i+1 < len(rest); i += 2 {
				c := ev.eval(rest[i])
				if eq, ok := equal(key, c); ok && eq {
					return ev.eval(rest[i+1])
				}
			}
			if len(rest)%2 == 1 {
				return ev.eval(rest[len(rest)-1])
			}
			return Null()
		}})
}
