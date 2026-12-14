// Package formula محرك «🧮 المعادلات» (دازاي 12-13): لغة تعابير صغيرة بالعربي يكتبها المالك
// من الشاشة بدون مبرمج — حساب ومقارنة واذا/والا ومتغيرات (خلي) ودوال جاهزة.
//
// آمنة بالتصميم: ماكو حلقات ولا وصول لقاعدة ولا ملفات ولا شبكة — المعادلة تشوف بس الخانات الي
// ينطيها القسم (Env)، وكل شي إله حد (طول النص، العمق، الخطوات). الخطأ يرجع برسالة عربية ومكان.
package formula

import (
	"fmt"
	"strings"
	"unicode"
)

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tStr
	tIdent
	tOp
	tSemi
)

type token struct {
	k   tokKind
	s   string  // النص (للمعرّف: بعد التطبيع)
	raw string  // النص كما انكتب
	n   float64 // للرقم
	pos int     // مكان أول حرف (بالحروف مو البايتات)
}

const (
	MaxSourceRunes = 5000
	maxTokens      = 2500
)

// Error خطأ بمكانه — Line وCol يبدون من ١.
type Error struct {
	Pos       int    `json:"pos"`
	Line      int    `json:"line"`
	Col       int    `json:"col"`
	Msg       string `json:"msg"`
	Unknown   string `json:"unknown,omitempty"`   // خانة ما معروفة
	Suggest   string `json:"suggest,omitempty"`   // أقرب خانة لها
	NullField string `json:"nullField,omitempty"` // خانة فارغة بهالسجل
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("سطر %d، حرف %d: %s", e.Line, e.Col, e.Msg)
	}
	return e.Msg
}

func errAt(src []rune, pos int, format string, a ...any) *Error {
	e := &Error{Pos: pos, Msg: fmt.Sprintf(format, a...)}
	if pos >= 0 && src != nil {
		e.Line, e.Col = 1, 1
		for i := 0; i < pos && i < len(src); i++ {
			if src[i] == '\n' {
				e.Line++
				e.Col = 1
			} else {
				e.Col++
			}
		}
	}
	return e
}

// Norm يطبّع الكلمة حتى «إذا» و«اذا» و«اذآ» تصير وحدة، و«نسبة» و«نسبه» وحدة:
// يشيل التطويل والتشكيل، يوحّد الألف والياء والتاء المربوطة، ويصغّر اللاتيني.
func Norm(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == 'ـ': // تطويل
			continue
		case r >= 0x064B && r <= 0x065F, r == 0x0670: // تشكيل
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ى':
			r = 'ي'
		case r == 'ة':
			r = 'ه'
		default:
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func digitVal(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 0x0660 && r <= 0x0669: // ٠-٩
		return int(r - 0x0660)
	case r >= 0x06F0 && r <= 0x06F9: // ۰-۹
		return int(r - 0x06F0)
	}
	return -1
}

func isIdentStart(r rune) bool {
	return r == '_' || r == 'ـ' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || digitVal(r) >= 0 || unicode.Is(unicode.Mn, r)
}

func lex(src []rune) ([]token, *Error) {
	if len(src) > MaxSourceRunes {
		return nil, errAt(nil, -1, "المعادلة طويلة — الحد %d حرف", MaxSourceRunes)
	}
	var out []token
	i := 0
	for i < len(src) {
		r := src[i]
		if len(out) > maxTokens {
			return nil, errAt(src, i, "المعادلة طويلة كلش — قسّمها")
		}
		switch {
		case unicode.IsSpace(r) || r == '‏' || r == '‎' || r == '‌' || r == '‍':
			i++
		case r == '#' || (r == '/' && i+1 < len(src) && src[i+1] == '/'): // ملاحظة لآخر السطر
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case r == ';' || r == '؛':
			out = append(out, token{k: tSemi, s: ";", raw: string(r), pos: i})
			i++
		case digitVal(r) >= 0:
			start := i
			n, frac, scale, seenDot := 0.0, 0.0, 1.0, false
			for i < len(src) {
				c := src[i]
				if d := digitVal(c); d >= 0 {
					if seenDot {
						scale /= 10
						frac += float64(d) * scale
					} else {
						n = n*10 + float64(d)
					}
					i++
				} else if (c == '.' || c == '٫') && !seenDot && i+1 < len(src) && digitVal(src[i+1]) >= 0 {
					seenDot = true
					i++
				} else if (c == '_' || c == '٬') && i+1 < len(src) && digitVal(src[i+1]) >= 0 {
					i++ // فاصل آلاف: 100_000_000
				} else {
					break
				}
			}
			if i < len(src) && isIdentStart(src[i]) && src[i] != '_' {
				return nil, errAt(src, start, "رقم لازق بكلمة «%s» — حط مسافة أو علامة بيناتهم", string(src[start:min(i+6, len(src))]))
			}
			out = append(out, token{k: tNum, n: n + frac, raw: string(src[start:i]), pos: start})
		case r == '"' || r == '\'' || r == '«' || r == '“':
			closeR := r
			switch r {
			case '«':
				closeR = '»'
			case '“':
				closeR = '”'
			}
			start := i
			i++
			var b strings.Builder
			for i < len(src) && src[i] != closeR {
				if src[i] == '\n' {
					return nil, errAt(src, start, "النص ما انسد — ناقص علامة الإغلاق %c", closeR)
				}
				b.WriteRune(src[i])
				i++
			}
			if i >= len(src) {
				return nil, errAt(src, start, "النص ما انسد — ناقص علامة الإغلاق %c", closeR)
			}
			i++
			out = append(out, token{k: tStr, s: b.String(), raw: string(src[start:i]), pos: start})
		case isIdentStart(r):
			start := i
			for i < len(src) && isIdentPart(src[i]) {
				i++
			}
			raw := string(src[start:i])
			out = append(out, token{k: tIdent, s: Norm(raw), raw: raw, pos: start})
		default:
			start := i
			two := ""
			if i+1 < len(src) {
				two = string(src[i : i+2])
			}
			switch two {
			case "<=", ">=", "==", "!=", "&&", "||", "<>":
				if two == "<>" {
					two = "!="
				}
				out = append(out, token{k: tOp, s: two, raw: two, pos: start})
				i += 2
				continue
			}
			op := ""
			switch r {
			case '+', '-', '*', '/', '^', '(', ')', '<', '>', '=', '!', ':':
				op = string(r)
			case ',', '،':
				op = ","
			case '%', '٪':
				op = "%"
			case '×':
				op = "*"
			case '÷':
				op = "/"
			case '≤':
				op = "<="
			case '≥':
				op = ">="
			case '≠':
				op = "!="
			case '−', '–':
				op = "-"
			default:
				return nil, errAt(src, i, "علامة ما أعرفها «%c»", r)
			}
			out = append(out, token{k: tOp, s: op, raw: string(r), pos: start})
			i++
		}
	}
	out = append(out, token{k: tEOF, pos: len(src)})
	return out, nil
}
