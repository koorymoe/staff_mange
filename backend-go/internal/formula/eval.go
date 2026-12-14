package formula

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Kind نوع القيمة.
type Kind int

const (
	KNull Kind = iota
	KNum
	KStr
	KBool
	KDate
)

// Value قيمة بالمعادلة: رقم أو نص أو صح/غلط أو تاريخ أو فارغ.
type Value struct {
	K    Kind
	N    float64
	S    string
	B    bool
	T    time.Time
	from string // للفارغ: اسم الخانة الي جابته (للرسالة)
}

func Num(n float64) Value { return Value{K: KNum, N: n} }
func Str(s string) Value  { return Value{K: KStr, S: s} }
func Bool(b bool) Value   { return Value{K: KBool, B: b} }
func Date(t time.Time) Value {
	y, m, d := t.Date()
	return Value{K: KDate, T: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}
func Null() Value                { return Value{} }
func (v Value) IsNull() bool     { return v.K == KNull }
func (v Value) KindName() string { return kindName(v.K) }

func kindName(k Kind) string {
	switch k {
	case KNum:
		return "رقم"
	case KStr:
		return "نص"
	case KBool:
		return "صح/غلط"
	case KDate:
		return "تاريخ"
	}
	return "فارغ"
}

// JSON شكل القيمة للواجهة.
func (v Value) JSON() any {
	switch v.K {
	case KNum:
		if math.IsInf(v.N, 0) || math.IsNaN(v.N) {
			return nil
		}
		return v.N
	case KStr:
		return v.S
	case KBool:
		return v.B
	case KDate:
		return v.T.Format("2006-01-02")
	}
	return nil
}

// String عرض بسيط.
func (v Value) String() string {
	switch v.K {
	case KNum:
		if v.N == math.Trunc(v.N) && math.Abs(v.N) < 1e15 {
			return strconv.FormatInt(int64(v.N), 10)
		}
		return strconv.FormatFloat(v.N, 'f', -1, 64)
	case KStr:
		return v.S
	case KBool:
		if v.B {
			return "صح"
		}
		return "غلط"
	case KDate:
		return v.T.Format("2006-01-02")
	}
	return "—"
}

// Env خانات السجل (أسماؤها مطبّعة بـNorm) واليوم.
type Env struct {
	Vars  map[string]Value
	Today time.Time
}

// NewEnv يبني بيئة ويطبّع الأسماء.
func NewEnv(today time.Time, vars map[string]Value) Env {
	m := make(map[string]Value, len(vars))
	for k, v := range vars {
		m[Norm(k)] = v
	}
	return Env{Vars: m, Today: today}
}

const maxSteps = 200000

type evaluator struct {
	src   []rune
	env   Env
	local map[string]Value
	steps int
}

func builtinVar(s string) bool { return s == "اليوم" || s == "today" || nullVar(s) }

// nullVar «بلا_قيمة»: قيمة فارغة مقصودة — مثل قسمة(أ، ب، بلا_قيمة) حتى الشهر الي ما بيه بيانات
// يطلع «—» مو صفر (الصفر رقم وهمي).
func nullVar(s string) bool { return s == "بلا_قيمه" || s == "null" }

// Eval يحسب المعادلة على السجل.
func (p *Program) Eval(env Env) (res Value, err error) {
	ev := &evaluator{src: p.src, env: env, local: map[string]Value{}}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*Error); ok {
				err = e
				return
			}
			panic(r)
		}
	}()
	for _, l := range p.lets {
		ev.local[l.name] = ev.eval(l.expr)
	}
	v := ev.eval(p.body)
	if v.K == KNum && (math.IsInf(v.N, 0) || math.IsNaN(v.N)) {
		ev.fail(p.body, "النتيجة طلعت رقم مو معقول (لا نهاية)")
	}
	return v, nil
}

func (ev *evaluator) fail(n *node, format string, a ...any) {
	panic(errAt(ev.src, n.pos, format, a...))
}

func (ev *evaluator) failNull(n *node, v Value) {
	e := errAt(ev.src, n.pos, "الخانة «%s» فارغة بهذا السجل — استعمل بديل(%s، 0) أو فارغ(%s)", v.from, v.from, v.from)
	if v.from == "" {
		e.Msg = "قيمة فارغة بالحساب — استعمل بديل(…، 0)"
	}
	e.NullField = v.from
	panic(e)
}

func (ev *evaluator) eval(n *node) Value {
	ev.steps++
	if ev.steps > maxSteps {
		ev.fail(n, "الحساب طويل كلش")
	}
	switch n.k {
	case nLit:
		return n.val
	case nVar:
		if v, ok := ev.local[n.name]; ok {
			return v
		}
		if nullVar(n.name) {
			return Null()
		}
		if builtinVar(n.name) {
			return Date(ev.env.Today)
		}
		v, ok := ev.env.Vars[n.name]
		if !ok {
			ev.fail(n, "ما أعرف الخانة «%s»", n.raw)
		}
		if v.K == KNull {
			v.from = n.raw
		}
		return v
	case nPct:
		x := ev.eval(n.a[0])
		if x.K == KNull {
			ev.failNull(n, x)
		}
		if x.K != KNum {
			ev.fail(n, "علامة %% تنحط بعد رقم، مو %s", x.KindName())
		}
		return Num(x.N / 100)
	case nUnary:
		x := ev.eval(n.a[0])
		if x.K == KNull {
			ev.failNull(n, x)
		}
		if n.op == "not" {
			if x.K != KBool {
				ev.fail(n, "«ليس» تنحط قبل شرط (صح/غلط)، مو %s", x.KindName())
			}
			return Bool(!x.B)
		}
		if x.K != KNum {
			ev.fail(n, "علامة السالب تنحط قبل رقم، مو %s", x.KindName())
		}
		return Num(-x.N)
	case nIf:
		c := ev.eval(n.a[0])
		if c.K == KNull {
			ev.failNull(n.a[0], c)
		}
		if c.K != KBool {
			ev.fail(n.a[0], "شرط «اذا» لازم يطلع صح أو غلط (مثل س > ٥)، مو %s", c.KindName())
		}
		if c.B {
			return ev.eval(n.a[1])
		}
		if len(n.a) > 2 {
			return ev.eval(n.a[2])
		}
		return Null()
	case nCall:
		f := funcs[n.name]
		if f.lazy != nil {
			return f.lazy(ev, n)
		}
		args := make([]Value, len(n.a))
		for i, a := range n.a {
			args[i] = ev.eval(a)
		}
		return f.fn(ev, n, args)
	case nBinary:
		return ev.binary(n)
	}
	ev.fail(n, "خطأ داخلي")
	return Null()
}

func (ev *evaluator) boolOf(n *node) bool {
	v := ev.eval(n)
	if v.K == KNull {
		ev.failNull(n, v)
	}
	if v.K != KBool {
		ev.fail(n, "«و» و«او» تربط شروط (صح/غلط)، وهذا %s", v.KindName())
	}
	return v.B
}

func (ev *evaluator) binary(n *node) Value {
	switch n.op {
	case "and":
		return Bool(ev.boolOf(n.a[0]) && ev.boolOf(n.a[1]))
	case "or":
		return Bool(ev.boolOf(n.a[0]) || ev.boolOf(n.a[1]))
	}
	l, r := ev.eval(n.a[0]), ev.eval(n.a[1])
	// المساواة تقبل الفارغ: س = فارغ؟ ما عدنا كلمة فارغ، بس (س = "") للنص و فارغ(س) للكل.
	if n.op == "=" || n.op == "!=" {
		if l.K == KNull || r.K == KNull {
			eq := l.K == r.K
			return Bool(eq == (n.op == "="))
		}
		eq, ok := equal(l, r)
		if !ok {
			ev.fail(n, "ما ينقارن %s ويا %s", l.KindName(), r.KindName())
		}
		return Bool(eq == (n.op == "="))
	}
	if l.K == KNull {
		ev.failNull(n.a[0], l)
	}
	if r.K == KNull {
		ev.failNull(n.a[1], r)
	}
	switch n.op {
	case "<", ">", "<=", ">=":
		c, ok := compare(l, r)
		if !ok {
			ev.fail(n, "ما ينقارن %s ويا %s بـ«%s»", l.KindName(), r.KindName(), n.op)
		}
		switch n.op {
		case "<":
			return Bool(c < 0)
		case ">":
			return Bool(c > 0)
		case "<=":
			return Bool(c <= 0)
		}
		return Bool(c >= 0)
	case "+":
		switch {
		case l.K == KNum && r.K == KNum:
			return Num(l.N + r.N)
		case l.K == KStr || r.K == KStr:
			s := l.String() + r.String()
			if len(s) > 20000 {
				ev.fail(n, "النص طويل كلش")
			}
			return Str(s)
		case l.K == KDate && r.K == KNum:
			return Date(l.T.AddDate(0, 0, int(math.Round(r.N))))
		case l.K == KNum && r.K == KDate:
			return Date(r.T.AddDate(0, 0, int(math.Round(l.N))))
		}
	case "-":
		switch {
		case l.K == KNum && r.K == KNum:
			return Num(l.N - r.N)
		case l.K == KDate && r.K == KDate:
			return Num(math.Round(l.T.Sub(r.T).Hours() / 24))
		case l.K == KDate && r.K == KNum:
			return Date(l.T.AddDate(0, 0, -int(math.Round(r.N))))
		}
	case "*":
		if l.K == KNum && r.K == KNum {
			return Num(l.N * r.N)
		}
	case "/":
		if l.K == KNum && r.K == KNum {
			if r.N == 0 {
				ev.fail(n, "قسمة على صفر — استعمل قسمة(أ، ب، 0) حتى ترجع 0 إذا المقسوم عليه صفر")
			}
			return Num(l.N / r.N)
		}
	case "^":
		if l.K == KNum && r.K == KNum {
			v := math.Pow(l.N, r.N)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				ev.fail(n, "الأس طلع رقم مو معقول")
			}
			return Num(v)
		}
	}
	ev.fail(n, "ما ينفع «%s» بين %s و%s", n.op, l.KindName(), r.KindName())
	return Null()
}

func equal(l, r Value) (bool, bool) {
	if l.K != r.K {
		return false, false
	}
	switch l.K {
	case KNum:
		return math.Abs(l.N-r.N) < 1e-9, true
	case KStr:
		return Norm(strings.TrimSpace(l.S)) == Norm(strings.TrimSpace(r.S)), true
	case KBool:
		return l.B == r.B, true
	case KDate:
		return l.T.Equal(r.T), true
	}
	return true, true
}

func compare(l, r Value) (int, bool) {
	if l.K != r.K {
		return 0, false
	}
	switch l.K {
	case KNum:
		switch {
		case l.N < r.N:
			return -1, true
		case l.N > r.N:
			return 1, true
		}
		return 0, true
	case KDate:
		return l.T.Compare(r.T), true
	case KStr:
		return strings.Compare(l.S, r.S), true
	}
	return 0, false
}

// Run ترجمة وحساب بخطوة.
func Run(src string, env Env) (Value, error) {
	p, err := Compile(src, nil, nil)
	if err != nil {
		return Null(), err
	}
	return p.Eval(env)
}

var _ = fmt.Sprintf
