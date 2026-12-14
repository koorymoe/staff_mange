package formula

import (
	"sort"
	"strings"
)

// كلمات اللغة (بعد Norm) — بالعربي والإنگليزي.
var (
	kwIf   = map[string]bool{"اذا": true, "لو": true, "if": true}
	kwThen = map[string]bool{"ف": true, "فان": true, "اذن": true, "then": true}
	kwElse = map[string]bool{"والا": true, "غيرذلك": true, "غير_ذلك": true, "else": true}
	kwAnd  = map[string]bool{"و": true, "and": true}
	kwOr   = map[string]bool{"او": true, "or": true}
	kwNot  = map[string]bool{"ليس": true, "مو": true, "not": true}
	kwTrue = map[string]bool{"صح": true, "نعم": true, "true": true}
	kwFals = map[string]bool{"غلط": true, "خطا": true, "لا": true, "false": true}
	kwLet  = map[string]bool{"خلي": true, "ليكن": true, "let": true}
)

func reserved(s string) bool {
	return kwIf[s] || kwThen[s] || kwElse[s] || kwAnd[s] || kwOr[s] || kwNot[s] || kwTrue[s] || kwFals[s] || kwLet[s]
}

type nodeKind int

const (
	nLit nodeKind = iota
	nVar
	nCall
	nUnary
	nBinary
	nIf
	nPct
)

type node struct {
	k    nodeKind
	pos  int
	op   string
	name string // للمتغير/الدالة: المطبّع
	raw  string // كما انكتب (للرسائل)
	val  Value
	a    []*node // الأبناء: unary [x]، binary [l r]، if [c t e?]، call [args...]
}

type letStmt struct {
	name, raw string
	pos       int
	expr      *node
}

// Program معادلة مترجمة جاهزة للحساب على أي سجل.
type Program struct {
	src  []rune
	lets []letStmt
	body *node
	refs []string // الخانات المستعملة (أسماؤها المطبّعة، بلا تكرار)
}

const maxDepth = 40

type parser struct {
	src   []rune
	toks  []token
	i     int
	depth int
	known func(string) bool // nil = يقبل أي خانة
	local map[string]bool
	refs  map[string]bool
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token { t := p.toks[p.i]; p.i++; return t }
func (p *parser) isOp(s string) bool {
	t := p.peek()
	return t.k == tOp && t.s == s
}
func (p *parser) isKw(set map[string]bool) bool {
	t := p.peek()
	return t.k == tIdent && set[t.s]
}
func (p *parser) fail(t token, format string, a ...any) *Error {
	return errAt(p.src, t.pos, format, a...)
}

// Compile يترجم المعادلة. known يرجّع صح إذا الخانة معروفة بالقسم (nil = بلا فحص)،
// وnames أسماء الخانات للاقتراح عند الغلط بالاسم.
func Compile(src string, known func(string) bool, names []string) (*Program, error) {
	rs := []rune(src)
	toks, lerr := lex(rs)
	if lerr != nil {
		return nil, lerr
	}
	p := &parser{src: rs, toks: toks, known: known, local: map[string]bool{}, refs: map[string]bool{}}
	prog := &Program{src: rs}
	for {
		for p.peek().k == tSemi {
			p.next()
		}
		if !p.isKw(kwLet) {
			break
		}
		if len(prog.lets) >= 60 {
			return nil, p.fail(p.peek(), "متغيرات «خلي» كثيرة — الحد ٦٠")
		}
		p.next()
		nt := p.next()
		if nt.k != tIdent || reserved(nt.s) {
			return nil, p.fail(nt, "بعد «خلي» اكتب اسم، مثل: خلي الربح = قيمة_العقد - الكلفة")
		}
		if _, isFn := funcs[nt.s]; isFn {
			return nil, p.fail(nt, "«%s» اسم دالة جاهزة — اختار اسم ثاني", nt.raw)
		}
		if !p.isOp("=") {
			return nil, p.fail(p.peek(), "بعد «خلي %s» لازم علامة = وبعدها القيمة", nt.raw)
		}
		p.next()
		e, err := p.expr()
		if err != nil {
			return nil, err
		}
		prog.lets = append(prog.lets, letStmt{name: nt.s, raw: nt.raw, pos: nt.pos, expr: e})
		p.local[nt.s] = true
	}
	if p.peek().k == tEOF {
		if len(prog.lets) > 0 {
			return nil, p.fail(p.peek(), "بعد «خلي» لازم سطر أخير بيه النتيجة")
		}
		return nil, p.fail(p.peek(), "المعادلة فاضية")
	}
	body, err := p.expr()
	if err != nil {
		return nil, err
	}
	for p.peek().k == tSemi {
		p.next()
	}
	if t := p.peek(); t.k != tEOF {
		if t.k == tIdent && kwLet[t.s] {
			return nil, p.fail(t, "«خلي» لازم تجي قبل السطر الأخير — النتيجة آخر شي")
		}
		return nil, p.fail(t, "ما فهمت «%s» هنا — يمكن ناقص علامة (+ - * /) أو «و» أو «او» قبلها", t.raw)
	}
	prog.body = body
	for r := range p.refs {
		prog.refs = append(prog.refs, r)
	}
	sort.Strings(prog.refs)
	_ = names
	return prog, nil
}

// Refs الخانات الي تستعملها المعادلة.
func (p *Program) Refs() []string { return p.refs }

func (p *parser) enter(t token) *Error {
	p.depth++
	if p.depth > maxDepth {
		return p.fail(t, "المعادلة متداخلة كلش (أقواس أو اذا جوه اذا) — بسّطها بـ«خلي»")
	}
	return nil
}

func (p *parser) expr() (*node, *Error) {
	t := p.peek()
	if err := p.enter(t); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	if p.isKw(kwIf) {
		p.next()
		c, err := p.expr()
		if err != nil {
			return nil, err
		}
		if p.isKw(kwThen) || p.isOp(":") {
			p.next()
		} else {
			return nil, p.fail(p.peek(), "بعد شرط «اذا» اكتب «فـ» وبعدها النتيجة، مثل: اذا س > ٥ فـ ١ والا ٠")
		}
		th, err := p.expr()
		if err != nil {
			return nil, err
		}
		n := &node{k: nIf, pos: t.pos, a: []*node{c, th}}
		if p.isKw(kwElse) {
			p.next()
			el, err := p.expr()
			if err != nil {
				return nil, err
			}
			n.a = append(n.a, el)
		}
		return n, nil
	}
	return p.or()
}

func (p *parser) or() (*node, *Error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.isKw(kwOr) || p.isOp("||") {
		t := p.next()
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = &node{k: nBinary, op: "or", pos: t.pos, a: []*node{l, r}}
	}
	return l, nil
}

func (p *parser) and() (*node, *Error) {
	l, err := p.not()
	if err != nil {
		return nil, err
	}
	for p.splitWaw() || p.isKw(kwAnd) || p.isOp("&&") {
		t := p.next()
		r, err := p.not()
		if err != nil {
			return nil, err
		}
		l = &node{k: nBinary, op: "and", pos: t.pos, a: []*node{l, r}}
	}
	return l, nil
}

// splitWaw «والمصروف > 5» = «و المصروف > 5»: الواو لازگة بالكلمة الي بعدها (عادة بالكتابة العربية).
// يفصلها بس إذا الكلمة كلها ما معروفة وبلا الواو معروفة.
func (p *parser) splitWaw() bool {
	t := p.peek()
	if t.k != tIdent || !strings.HasPrefix(t.s, "و") || len([]rune(t.s)) < 2 || reserved(t.s) || p.isName(t.s) {
		return false
	}
	rest := strings.TrimPrefix(t.s, "و")
	if !(p.isName(rest) || kwIf[rest] || kwNot[rest] || kwTrue[rest] || kwFals[rest]) {
		return false
	}
	rawRest := []rune(t.raw)[1:]
	a := token{k: tIdent, s: "و", raw: "و", pos: t.pos}
	b := token{k: tIdent, s: rest, raw: string(rawRest), pos: t.pos + 1}
	toks := append([]token{}, p.toks[:p.i]...)
	toks = append(toks, a, b)
	p.toks = append(toks, p.toks[p.i+1:]...)
	return true
}

func (p *parser) isName(s string) bool {
	if p.local[s] || builtinVar(s) {
		return true
	}
	if _, ok := funcs[s]; ok {
		return true
	}
	return p.known != nil && p.known(s)
}

func (p *parser) not() (*node, *Error) {
	if p.isKw(kwNot) || p.isOp("!") {
		t := p.next()
		if err := p.enter(t); err != nil {
			return nil, err
		}
		defer func() { p.depth-- }()
		x, err := p.not()
		if err != nil {
			return nil, err
		}
		return &node{k: nUnary, op: "not", pos: t.pos, a: []*node{x}}, nil
	}
	return p.cmp()
}

func (p *parser) cmp() (*node, *Error) {
	l, err := p.add()
	if err != nil {
		return nil, err
	}
	t := p.peek()
	if t.k == tOp {
		switch t.s {
		case "<", ">", "<=", ">=", "=", "==", "!=":
			p.next()
			r, err := p.add()
			if err != nil {
				return nil, err
			}
			op := t.s
			if op == "==" {
				op = "="
			}
			if nt := p.peek(); nt.k == tOp && strings.Contains("<>=!", nt.s[:1]) {
				return nil, p.fail(nt, "مقارنتين ورا بعض — استعمل «و»، مثل: س > ١ و س < ٥")
			}
			return &node{k: nBinary, op: op, pos: t.pos, a: []*node{l, r}}, nil
		}
	}
	return l, nil
}

func (p *parser) add() (*node, *Error) {
	l, err := p.mul()
	if err != nil {
		return nil, err
	}
	for p.isOp("+") || p.isOp("-") {
		t := p.next()
		r, err := p.mul()
		if err != nil {
			return nil, err
		}
		l = &node{k: nBinary, op: t.s, pos: t.pos, a: []*node{l, r}}
	}
	return l, nil
}

func (p *parser) mul() (*node, *Error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.isOp("*") || p.isOp("/") {
		t := p.next()
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = &node{k: nBinary, op: t.s, pos: t.pos, a: []*node{l, r}}
	}
	return l, nil
}

func (p *parser) unary() (*node, *Error) {
	if p.isOp("-") || p.isOp("+") {
		t := p.next()
		if err := p.enter(t); err != nil {
			return nil, err
		}
		defer func() { p.depth-- }()
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		if t.s == "+" {
			return x, nil
		}
		return &node{k: nUnary, op: "neg", pos: t.pos, a: []*node{x}}, nil
	}
	return p.pow()
}

func (p *parser) pow() (*node, *Error) {
	b, err := p.postfix()
	if err != nil {
		return nil, err
	}
	if p.isOp("^") {
		t := p.next()
		e, err := p.unary() // يمين: ٢^٣^٢ = ٢^(٣^٢)، و٢^-١ تشتغل
		if err != nil {
			return nil, err
		}
		return &node{k: nBinary, op: "^", pos: t.pos, a: []*node{b, e}}, nil
	}
	return b, nil
}

func (p *parser) postfix() (*node, *Error) {
	x, err := p.primary()
	if err != nil {
		return nil, err
	}
	for p.isOp("%") {
		t := p.next()
		x = &node{k: nPct, pos: t.pos, a: []*node{x}}
	}
	return x, nil
}

func (p *parser) primary() (*node, *Error) {
	t := p.next()
	switch t.k {
	case tNum:
		return &node{k: nLit, pos: t.pos, val: Num(t.n)}, nil
	case tStr:
		return &node{k: nLit, pos: t.pos, val: Str(t.s)}, nil
	case tOp:
		if t.s == "(" {
			if err := p.enter(t); err != nil {
				return nil, err
			}
			defer func() { p.depth-- }()
			e, err := p.expr()
			if err != nil {
				return nil, err
			}
			if !p.isOp(")") {
				return nil, p.fail(p.peek(), "ناقص قوس إغلاق «)»")
			}
			p.next()
			return e, nil
		}
		return nil, p.fail(t, "ما متوقع «%s» هنا", t.raw)
	case tIdent:
		switch {
		case kwTrue[t.s]:
			return &node{k: nLit, pos: t.pos, val: Bool(true)}, nil
		case kwFals[t.s]:
			return &node{k: nLit, pos: t.pos, val: Bool(false)}, nil
		case kwIf[t.s]:
			p.i--
			return p.expr()
		case reserved(t.s):
			return nil, p.fail(t, "ما متوقع كلمة «%s» هنا", t.raw)
		}
		if p.isOp("(") {
			f, ok := funcs[t.s]
			if !ok {
				return nil, p.fail(t, "ما أعرف دالة باسم «%s»%s", t.raw, suggestText(t.s, funcNames()))
			}
			p.next()
			if err := p.enter(t); err != nil {
				return nil, err
			}
			defer func() { p.depth-- }()
			var args []*node
			if !p.isOp(")") {
				for {
					a, err := p.expr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if len(args) > 50 {
						return nil, p.fail(t, "قيم كثيرة بالدالة — الحد ٥٠")
					}
					if p.isOp(",") {
						p.next()
						continue
					}
					break
				}
			}
			if !p.isOp(")") {
				return nil, p.fail(p.peek(), "ناقص قوس إغلاق «)» للدالة «%s» — أو فاصلة «،» بين القيم", t.raw)
			}
			p.next()
			if len(args) < f.min || (f.max >= 0 && len(args) > f.max) {
				return nil, p.fail(t, "الدالة «%s» تاخذ %s — مثال: %s", t.raw, f.arity(), f.example)
			}
			return &node{k: nCall, pos: t.pos, name: t.s, raw: t.raw, a: args}, nil
		}
		if !p.local[t.s] && !builtinVar(t.s) && p.known != nil && !p.known(t.s) {
			e := p.fail(t, "ما أعرف الخانة «%s» بهذا القسم", t.raw)
			e.Unknown = t.raw
			return nil, e
		}
		if !p.local[t.s] && !builtinVar(t.s) {
			p.refs[t.s] = true
		}
		return &node{k: nVar, pos: t.pos, name: t.s, raw: t.raw}, nil
	case tSemi:
		return nil, p.fail(t, "ناقص قيمة قبل «%s»", t.raw)
	}
	return nil, p.fail(t, "المعادلة ناقصة — خلصت قبل ما تكمل")
}

// اقتراح أقرب اسم (مسافة تعديل صغيرة).
func suggestText(s string, names []string) string {
	if b := Closest(s, names); b != "" {
		return "، تقصد «" + b + "»؟"
	}
	return ""
}

// Closest أقرب اسم لـs (بعد التطبيع) أو "" إذا بعيد.
func Closest(s string, names []string) string {
	s = Norm(s)
	best, bd, bp := "", 1<<30, -1
	for _, n := range names {
		nn := Norm(n)
		d := editDistance(s, nn)
		p := commonPrefix(s, nn) // التعادل: الي يبدي مثلها أقرب
		if d < bd || (d == bd && p > bp) {
			best, bd, bp = n, d, p
		}
	}
	lim := len([]rune(s))/3 + 1
	if bd <= lim {
		return best
	}
	return ""
}

func commonPrefix(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	i := 0
	for i < len(ra) && i < len(rb) && ra[i] == rb[i] {
		i++
	}
	return i
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
