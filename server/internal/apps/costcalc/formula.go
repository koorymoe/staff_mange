package costcalc

// معادلات التسعير (طلب المالك 12-10): «إذا كلفة الشغل ٩ آلاف نطلب من الزبون ١٤ ألف، وإذا ١٩ ألف نطلب ٢٤ ألف».
// المالك يكتب معادلة بنفس أسلوب الإكسل/كوكل شيت: IF و AND و OR و MIN و MAX و ROUND و CEILING...
// المعادلة ما تنفّذ كود أبداً: محلّل صغير هنا يفهم الأرقام والمتغيرات المعروفة والدوال المعروفة بس، وأي شي ثاني = خطأ بالعربي.
//
//   مثال: IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))
//
// الفاصل بين المدخلات: , أو ; أو ، (الإكسل العربي يستعمل ;). الأرقام العربية ٠-٩ مقبولة.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFormulaLen   = 2000
	maxFormulaDepth = 40
)

// FormulaVars المتغيرات اللي تقدر تستعملها المعادلة. كل اسم إله صيغة إنكليزية وعربية.
type FormulaHelp struct {
	Name  string `json:"name"`
	Ar    string `json:"ar"`
	Label string `json:"label"`
}

var FormulaVars = []FormulaHelp{
	{"cost", "الكلفة", "كلفة الشغل (المجموع النهائي من الحاسبة بعد الخصم)"},
	{"count", "العدد", "عدد القطع/الكاميرات/الفقرات بالحساب"},
}

// FormulaFuncs الدوال المعروفة (نفس أسماء الإكسل، ويا اسم عربي).
var FormulaFuncs = []FormulaHelp{
	{"IF", "إذا", "IF(شرط; إذا صح; إذا غلط)"},
	{"AND", "و", "AND(شرط; شرط; ...) — كلها صح"},
	{"OR", "أو", "OR(شرط; شرط; ...) — وحدة منها صح"},
	{"NOT", "ليس", "NOT(شرط)"},
	{"MIN", "أصغر", "MIN(أ; ب; ...)"},
	{"MAX", "أكبر", "MAX(أ; ب; ...)"},
	{"ROUND", "تقريب", "ROUND(رقم; خانات) — خانات -3 = أقرب ألف"},
	{"ROUNDUP", "تقريب_لأعلى", "ROUNDUP(رقم; خانات)"},
	{"ROUNDDOWN", "تقريب_لأسفل", "ROUNDDOWN(رقم; خانات)"},
	{"CEILING", "سقف", "CEILING(رقم; خطوة) — مثلاً CEILING(x; 250) لأقرب 250 لفوك"},
	{"FLOOR", "أرضية", "FLOOR(رقم; خطوة)"},
	{"ABS", "مطلق", "ABS(رقم)"},
}

type FormulaError struct{ Msg string }

func (e FormulaError) Error() string { return e.Msg }

func ferr(f string, a ...any) error { return FormulaError{Msg: fmt.Sprintf(f, a...)} }

// ─── التقطيع ───

type tok struct {
	kind byte // n رقم · i اسم · o عملية · ( ) , · e النهاية
	s    string
	n    float64
	pos  int
}

func normalize(src string) string {
	var b strings.Builder
	for _, r := range src {
		switch {
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r == '٫':
			b.WriteRune('.')
		case r == '،' || r == '؛' || r == ';':
			b.WriteRune(',')
		case r == '×':
			b.WriteRune('*')
		case r == '÷':
			b.WriteRune('/')
		case r == '≤':
			b.WriteString("<=")
		case r == '≥':
			b.WriteString(">=")
		case r == '≠':
			b.WriteString("<>")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func lex(src string) ([]tok, error) {
	s := normalize(src)
	out := []tok{}
	i := 0
	for i < len(s) {
		r, w := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r) || r == '‏' || r == '‎' || r == '=' && i == 0:
			i += w
		case r >= '0' && r <= '9' || r == '.':
			j := i
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' || s[j] == '_') {
				j++
			}
			n, err := strconv.ParseFloat(strings.ReplaceAll(s[i:j], "_", ""), 64)
			if err != nil {
				return nil, ferr("الرقم «%s» مو مفهوم", s[i:j])
			}
			out = append(out, tok{kind: 'n', n: n, s: s[i:j], pos: i})
			i = j
		case unicode.IsLetter(r) || r == '_':
			j := i
			for j < len(s) {
				r2, w2 := utf8.DecodeRuneInString(s[j:])
				if !(unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_' || unicode.Is(unicode.Mn, r2)) {
					break
				}
				j += w2
			}
			out = append(out, tok{kind: 'i', s: s[i:j], pos: i})
			i = j
		case strings.ContainsRune("+-*/^(),%", r):
			out = append(out, tok{kind: byte(r), s: string(r), pos: i})
			i += w
		case r == '<' || r == '>' || r == '=' || r == '!':
			two := ""
			if i+1 < len(s) {
				two = s[i : i+2]
			}
			switch two {
			case "<=", ">=", "<>", "!=", "==":
				if two == "!=" {
					two = "<>"
				}
				if two == "==" {
					two = "="
				}
				out = append(out, tok{kind: 'o', s: two, pos: i})
				i += 2
			default:
				if r == '!' {
					return nil, ferr("الحرف «!» مو مفهوم — استعمل <> لـ«مو يساوي»")
				}
				out = append(out, tok{kind: 'o', s: string(r), pos: i})
				i++
			}
		default:
			return nil, ferr("الحرف «%c» مو مفهوم بالمعادلة", r)
		}
	}
	return append(out, tok{kind: 'e', pos: len(s)}), nil
}

// ─── الشجرة ───

type node interface {
	eval(v map[string]float64) (float64, error)
}

type num float64
type ref string
type neg struct{ x node }
type bin struct {
	op   string
	l, r node
}
type call struct {
	fn   string
	args []node
}

func (n num) eval(map[string]float64) (float64, error) { return float64(n), nil }
func (n ref) eval(v map[string]float64) (float64, error) {
	return v[string(n)], nil
}
func (n neg) eval(v map[string]float64) (float64, error) {
	x, err := n.x.eval(v)
	return -x, err
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (n bin) eval(v map[string]float64) (float64, error) {
	l, err := n.l.eval(v)
	if err != nil {
		return 0, err
	}
	r, err := n.r.eval(v)
	if err != nil {
		return 0, err
	}
	switch n.op {
	case "+":
		return l + r, nil
	case "-":
		return l - r, nil
	case "*":
		return l * r, nil
	case "/":
		if r == 0 {
			return 0, ferr("قسمة على صفر")
		}
		return l / r, nil
	case "^":
		return math.Pow(l, r), nil
	case "<":
		return b2f(l < r), nil
	case "<=":
		return b2f(l <= r), nil
	case ">":
		return b2f(l > r), nil
	case ">=":
		return b2f(l >= r), nil
	case "=":
		return b2f(l == r), nil
	case "<>":
		return b2f(l != r), nil
	}
	return 0, ferr("عملية مو معروفة %s", n.op)
}

func roundTo(x, digits float64, f func(float64) float64) float64 {
	p := math.Pow(10, math.Trunc(digits))
	return f(x*p) / p
}

func awayZero(f func(float64) float64) func(float64) float64 {
	return func(x float64) float64 {
		if x < 0 {
			return -f(-x)
		}
		return f(x)
	}
}

func (n call) eval(v map[string]float64) (float64, error) {
	if n.fn == "IF" { // الفرع اللي ما ينختار ما ينحسب (نفس الإكسل)
		c, err := n.args[0].eval(v)
		if err != nil {
			return 0, err
		}
		if c != 0 {
			return n.args[1].eval(v)
		}
		if len(n.args) == 3 {
			return n.args[2].eval(v)
		}
		return 0, nil
	}
	a := make([]float64, len(n.args))
	for i, x := range n.args {
		y, err := x.eval(v)
		if err != nil {
			return 0, err
		}
		a[i] = y
	}
	arg := func(i int, def float64) float64 {
		if i < len(a) {
			return a[i]
		}
		return def
	}
	switch n.fn {
	case "AND":
		for _, x := range a {
			if x == 0 {
				return 0, nil
			}
		}
		return 1, nil
	case "OR":
		for _, x := range a {
			if x != 0 {
				return 1, nil
			}
		}
		return 0, nil
	case "NOT":
		return b2f(a[0] == 0), nil
	case "MIN", "MAX":
		m := a[0]
		for _, x := range a[1:] {
			if n.fn == "MIN" && x < m || n.fn == "MAX" && x > m {
				m = x
			}
		}
		return m, nil
	case "ROUND":
		return roundTo(a[0], arg(1, 0), math.Round), nil
	case "ROUNDUP":
		return roundTo(a[0], arg(1, 0), awayZero(math.Ceil)), nil
	case "ROUNDDOWN":
		return roundTo(a[0], arg(1, 0), awayZero(math.Floor)), nil
	case "CEILING", "FLOOR":
		step := arg(1, 1)
		if step == 0 {
			return 0, nil
		}
		f := math.Ceil
		if n.fn == "FLOOR" {
			f = math.Floor
		}
		return f(a[0]/step) * step, nil
	case "ABS":
		return math.Abs(a[0]), nil
	}
	return 0, ferr("دالة مو معروفة %s", n.fn)
}

// ─── المحلّل ───

type parser struct {
	t     []tok
	i     int
	depth int
	used  map[string]bool
}

func (p *parser) peek() tok { return p.t[p.i] }
func (p *parser) next() tok { t := p.t[p.i]; p.i++; return t }

func (p *parser) enter() error {
	p.depth++
	if p.depth > maxFormulaDepth {
		return ferr("المعادلة متداخلة هواية (أكثر من %d مستوى)", maxFormulaDepth)
	}
	return nil
}

// المقارنة أوطى أولوية، بعدها + -، بعدها * / %، بعدها ^، بعدها السالب.
func (p *parser) expr() (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	l, err := p.sum()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == 'o' {
		op := p.next().s
		r, err := p.sum()
		if err != nil {
			return nil, err
		}
		l = bin{op, l, r}
	}
	return l, nil
}

func (p *parser) sum() (node, error) {
	l, err := p.term()
	if err != nil {
		return nil, err
	}
	for k := p.peek().kind; k == '+' || k == '-'; k = p.peek().kind {
		p.next()
		r, err := p.term()
		if err != nil {
			return nil, err
		}
		l = bin{string(k), l, r}
	}
	return l, nil
}

func (p *parser) term() (node, error) {
	l, err := p.power()
	if err != nil {
		return nil, err
	}
	for k := p.peek().kind; k == '*' || k == '/'; k = p.peek().kind {
		p.next()
		r, err := p.power()
		if err != nil {
			return nil, err
		}
		l = bin{string(k), l, r}
	}
	return l, nil
}

func (p *parser) power() (node, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == '^' {
		p.next()
		r, err := p.power()
		if err != nil {
			return nil, err
		}
		return bin{"^", l, r}, nil
	}
	return l, nil
}

func (p *parser) unary() (node, error) {
	switch p.peek().kind {
	case '-':
		p.next()
		x, err := p.unary()
		return neg{x}, err
	case '+':
		p.next()
		return p.unary()
	}
	x, err := p.atom()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == '%' { // 25% = 0.25
		p.next()
		x = bin{"/", x, num(100)}
	}
	return x, nil
}

func lookupFunc(s string) string {
	for _, f := range FormulaFuncs {
		if strings.EqualFold(s, f.Name) || s == f.Ar {
			return f.Name
		}
	}
	return ""
}

func lookupVar(s string) string {
	for _, v := range FormulaVars {
		if strings.EqualFold(s, v.Name) || s == v.Ar || s == strings.TrimPrefix(v.Ar, "ال") {
			return v.Name
		}
	}
	return ""
}

var funcArgs = map[string][2]int{ // أقل وأكثر عدد مدخلات (0 = بلا حد)
	"IF": {2, 3}, "AND": {1, 0}, "OR": {1, 0}, "NOT": {1, 1}, "MIN": {1, 0}, "MAX": {1, 0},
	"ROUND": {1, 2}, "ROUNDUP": {1, 2}, "ROUNDDOWN": {1, 2}, "CEILING": {1, 2}, "FLOOR": {1, 2}, "ABS": {1, 1},
}

func (p *parser) atom() (node, error) {
	t := p.next()
	switch t.kind {
	case 'n':
		return num(t.n), nil
	case '(':
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		if p.next().kind != ')' {
			return nil, ferr("ناقص قوس «)»")
		}
		return x, nil
	case 'i':
		if p.peek().kind == '(' {
			fn := lookupFunc(t.s)
			if fn == "" {
				return nil, ferr("الدالة «%s» مو معروفة — المعروفة: IF، AND، OR، NOT، MIN، MAX، ROUND، ROUNDUP، ROUNDDOWN، CEILING، FLOOR، ABS", t.s)
			}
			p.next()
			args := []node{}
			if p.peek().kind != ')' {
				for {
					a, err := p.expr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if p.peek().kind != ',' {
						break
					}
					p.next()
				}
			}
			if p.next().kind != ')' {
				return nil, ferr("ناقص قوس «)» بعد مدخلات %s", fn)
			}
			lim := funcArgs[fn]
			if len(args) < lim[0] || lim[1] > 0 && len(args) > lim[1] {
				return nil, ferr("%s تاخذ %s", fn, argsAr(lim))
			}
			return call{fn, args}, nil
		}
		if v := lookupVar(t.s); v != "" {
			p.used[v] = true
			return ref(v), nil
		}
		return nil, ferr("«%s» مو معروف — المتغيرات: الكلفة (cost)، العدد (count)", t.s)
	case 'e':
		return nil, ferr("المعادلة ناقصة بالآخر")
	}
	return nil, ferr("«%s» بمكان غلط", t.s)
}

func argsAr(l [2]int) string {
	switch {
	case l[1] == 0:
		return fmt.Sprintf("%d مدخل أو أكثر", l[0])
	case l[0] == l[1]:
		return fmt.Sprintf("%d مدخل", l[0])
	}
	return fmt.Sprintf("من %d إلى %d مدخلات", l[0], l[1])
}

// Formula معادلة محلّلة وجاهزة للحساب.
type Formula struct {
	root node
	Uses []string
}

func ParseFormula(src string) (*Formula, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, ferr("اكتب المعادلة")
	}
	if utf8.RuneCountInString(src) > maxFormulaLen {
		return nil, ferr("المعادلة أطول من %d حرف", maxFormulaLen)
	}
	t, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{t: t, used: map[string]bool{}}
	root, err := p.expr()
	if err != nil {
		return nil, err
	}
	if k := p.peek(); k.kind != 'e' {
		if k.kind == ')' {
			return nil, ferr("اكو قوس «)» زايد")
		}
		return nil, ferr("«%s» بمكان غلط — يمكن ناقص عملية أو فاصل", k.s)
	}
	f := &Formula{root: root, Uses: []string{}}
	for _, v := range FormulaVars {
		if p.used[v.Name] {
			f.Uses = append(f.Uses, v.Name)
		}
	}
	if !p.used["cost"] {
		return nil, ferr("المعادلة لازم تستعمل «الكلفة» — وإلا كل الشغلات تطلع بنفس السعر")
	}
	return f, nil
}

// Price يحسب سعر الزبون بالدينار الكامل.
func (f *Formula) Price(cost, count float64) (int64, error) {
	x, err := f.root.eval(map[string]float64{"cost": cost, "count": count})
	if err != nil {
		return 0, err
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || x > 1e13 {
		return 0, ferr("النتيجة مو رقم صالح")
	}
	if x < 0 {
		return 0, ferr("النتيجة طلعت بالسالب (%s)", strconv.FormatFloat(x, 'f', 0, 64))
	}
	return int64(math.Round(x)), nil
}
