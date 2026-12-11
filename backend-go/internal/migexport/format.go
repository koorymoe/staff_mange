package migexport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// baghdad توقيت الشركة. العراق بلا توقيت صيفي من 2008 — ثابت +03:00 حتى
// ما نعتمد على tzdata بالحاوية.
var baghdad = time.FixedZone("+03", 3*3600)

const tsLayout = "2006-01-02T15:04:05-07:00"

func asString(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case []byte:
		return string(x), true
	case string:
		return x, true
	}
	return "", false
}

func asFloat(v any) (float64, bool, error) {
	switch x := v.(type) {
	case nil:
		return 0, false, nil
	case int64:
		return float64(x), true, nil
	case int32:
		return float64(x), true, nil
	case int:
		return float64(x), true, nil
	case float64:
		return x, true, nil
	case float32:
		return float64(x), true, nil
	}
	if s, ok := asString(v); ok {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, false, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false, fmt.Errorf("رقم غير مقروء %q", s)
		}
		return f, true, nil
	}
	return 0, false, fmt.Errorf("نوع غير متوقع %T", v)
}

// roundDinar أقرب دينار (النص يطلع لفوگ — بعيد عن الصفر).
func roundDinar(f float64) int64 { return int64(math.Round(f)) }

// formatValue يكتب القيمة حسب نوع العمود (العقد القسم ١). rounded = فلوس بيها كسور انقربت.
func formatValue(k kind, v any) (out string, rounded bool, err error) {
	if v == nil {
		return "", false, nil
	}
	switch k {
	case kMoney:
		f, ok, err := asFloat(v)
		if err != nil || !ok {
			return "", false, err
		}
		r := roundDinar(f)
		return strconv.FormatInt(r, 10), float64(r) != f, nil
	case kInt:
		f, ok, err := asFloat(v)
		if err != nil || !ok {
			return "", false, err
		}
		return strconv.FormatInt(int64(math.Round(f)), 10), false, nil
	case kNum:
		f, ok, err := asFloat(v)
		if err != nil || !ok {
			return "", false, err
		}
		return strconv.FormatFloat(f, 'f', -1, 64), false, nil
	case kBool:
		switch x := v.(type) {
		case bool:
			return strconv.FormatBool(x), false, nil
		}
		if s, ok := asString(v); ok {
			b, err := strconv.ParseBool(strings.TrimSpace(s))
			if err != nil {
				return "", false, fmt.Errorf("منطقي غير مقروء %q", s)
			}
			return strconv.FormatBool(b), false, nil
		}
		return "", false, fmt.Errorf("منطقي: نوع غير متوقع %T", v)
	case kDate:
		if t, ok := v.(time.Time); ok {
			// قيمة date تجي منتصف الليل بموقعها — ما نحوّلها (يتغير اليوم)
			return t.Format("2006-01-02"), false, nil
		}
		if s, ok := asString(v); ok {
			s = strings.TrimSpace(s)
			if len(s) >= 10 {
				s = s[:10]
			}
			return s, false, nil
		}
		return "", false, fmt.Errorf("تاريخ: نوع غير متوقع %T", v)
	case kTS:
		if t, ok := v.(time.Time); ok {
			// timestamp بلا منطقة = UTC بالقديم؛ timestamptz = لحظة. الاثنين ← بغداد.
			return t.In(baghdad).Format(tsLayout), false, nil
		}
		return "", false, fmt.Errorf("وقت: نوع غير متوقع %T", v)
	case kJSON:
		s, ok := asString(v)
		if !ok {
			b, err := json.Marshal(v)
			return string(b), false, err
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, []byte(s)); err != nil {
			return s, false, nil
		}
		return buf.String(), false, nil
	default: // نص
		switch x := v.(type) {
		case time.Time:
			return x.In(baghdad).Format(tsLayout), false, nil
		case bool:
			return strconv.FormatBool(x), false, nil
		case int64:
			return strconv.FormatInt(x, 10), false, nil
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64), false, nil
		}
		if s, ok := asString(v); ok {
			return s, false, nil
		}
		return fmt.Sprint(v), false, nil
	}
}

// csvSafe (ل) 12-07 مراجعة: خلية نص تبدي بـ= + - @ أو Tab/CR ينقراها الإكسل معادلة
// (=cmd|… / =HYPERLINK) لما المالك يفتح الملف — تنحط ' قبلها حتى تنقرا نص.
// قابل للعكس (عقد v2:docs/MIGRATION-CSV.md ١): المستورد يشيل ' وحدة بس إذا بعد كل الـ'
// اللي بالبداية يجي واحد من هالحروف — فالقيمة اللي أصلاً تبدي بـ'= ترجع مثل ما هي.
// الأرقام والفلوس والتواريخ ما تمر هنا (سالب = رقم مو معادلة).
func csvSafe(s string) string {
	t := strings.TrimLeft(s, "'")
	if t == "" {
		return s
	}
	switch t[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}
