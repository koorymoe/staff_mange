package legacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ قراءة الـCSV (العقد ١): BOM، الفاصل من سطر العناوين، RFC4180، وwindows-1256 إذا مو UTF-8 ═══

type table struct {
	Name    string
	Header  []string
	Rows    []row
	Enc1256 bool
	SHA     string
}

type row struct {
	Line int
	V    map[string]string // بعد التنظيف (trim + حروف الاتجاه)
}

func (r row) get(k string) string { return r.V[k] }

// win1256 من 0x80 لـ0xFF (اللي مو مكتوب = Latin-1 نفسه).
var win1256 = map[byte]rune{
	0x80: 0x20AC, 0x81: 0x067E, 0x82: 0x201A, 0x83: 0x0192, 0x84: 0x201E, 0x85: 0x2026, 0x86: 0x2020, 0x87: 0x2021,
	0x88: 0x02C6, 0x89: 0x2030, 0x8A: 0x0679, 0x8B: 0x2039, 0x8C: 0x0152, 0x8D: 0x0686, 0x8E: 0x0698, 0x8F: 0x0688,
	0x90: 0x06AF, 0x91: 0x2018, 0x92: 0x2019, 0x93: 0x201C, 0x94: 0x201D, 0x95: 0x2022, 0x96: 0x2013, 0x97: 0x2014,
	0x98: 0x06A9, 0x99: 0x2122, 0x9A: 0x0691, 0x9B: 0x203A, 0x9C: 0x0153, 0x9D: 0x200C, 0x9E: 0x200D, 0x9F: 0x06BA,
	0xA1: 0x060C, 0xAA: 0x06BE, 0xBA: 0x061B, 0xBF: 0x061F,
	0xC0: 0x06C1, 0xC1: 0x0621, 0xC2: 0x0622, 0xC3: 0x0623, 0xC4: 0x0624, 0xC5: 0x0625, 0xC6: 0x0626, 0xC7: 0x0627,
	0xC8: 0x0628, 0xC9: 0x0629, 0xCA: 0x062A, 0xCB: 0x062B, 0xCC: 0x062C, 0xCD: 0x062D, 0xCE: 0x062E, 0xCF: 0x062F,
	0xD0: 0x0630, 0xD1: 0x0631, 0xD2: 0x0632, 0xD3: 0x0633, 0xD4: 0x0634, 0xD5: 0x0635, 0xD6: 0x0636,
	0xD8: 0x0637, 0xD9: 0x0638, 0xDA: 0x0639, 0xDB: 0x063A, 0xDC: 0x0640, 0xDD: 0x0641, 0xDE: 0x0642, 0xDF: 0x0643,
	0xE1: 0x0644, 0xE3: 0x0645, 0xE4: 0x0646, 0xE5: 0x0647, 0xE6: 0x0648, 0xEC: 0x0649, 0xED: 0x064A,
	0xF0: 0x064B, 0xF1: 0x064C, 0xF2: 0x064D, 0xF3: 0x064E, 0xF5: 0x064F, 0xF6: 0x0650, 0xF8: 0x0651, 0xFA: 0x0652,
	0xFD: 0x200E, 0xFE: 0x200F, 0xFF: 0x06D2,
}

func decode1256(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if c < 0x80 {
			sb.WriteByte(c)
		} else if r, ok := win1256[c]; ok {
			sb.WriteRune(r)
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

var errNotCSV = errors.New("not csv")

// parseCSV يقرا الملف كله. الخطأ = B_NOT_CSV.
func parseCSV(name string, raw []byte) (*table, error) {
	sum := sha256.Sum256(raw)
	t := &table{Name: name, SHA: hex.EncodeToString(sum[:])}
	b := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	text := string(b)
	if !utf8.Valid(b) {
		text, t.Enc1256 = decode1256(b), true
	}
	if strings.IndexByte(text, 0) >= 0 {
		return nil, errNotCSV
	}
	first := text
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		first = text[:i]
	}
	if strings.TrimSpace(first) == "" {
		return nil, errNotCSV
	}
	sep := ','
	best := strings.Count(first, ",")
	for _, c := range []rune{';', '\t'} {
		if n := strings.Count(first, string(c)); n > best {
			sep, best = c, n
		}
	}
	rd := csv.NewReader(strings.NewReader(text))
	rd.Comma = sep
	rd.FieldsPerRecord = -1
	rd.ReuseRecord = false
	hdr, err := rd.Read()
	if err != nil {
		return nil, errNotCSV
	}
	for _, h := range hdr {
		t.Header = append(t.Header, strings.ToLower(strings.TrimSpace(httpx.CleanText(h))))
	}
	line := 1
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errNotCSV, err)
		}
		line++
		if pl, _ := rd.FieldPos(0); pl > 0 {
			line = pl
		}
		empty := true
		v := make(map[string]string, len(t.Header))
		for i, h := range t.Header {
			if i < len(rec) {
				s := cleanCell(rec[i])
				if s != "" {
					empty = false
				}
				v[h] = s
			}
		}
		if empty {
			continue // سطر فاضي (الإكسل يزيد سطور بالآخر)
		}
		t.Rows = append(t.Rows, row{Line: line, V: v})
	}
	return t, nil
}

func cleanCell(s string) string {
	s = httpx.CleanText(s)
	return strings.TrimSpace(unFormula(strings.TrimSpace(s)))
}

// formulaLead أول حرف يخلي الإكسل يقرا الخلية معادلة (=cmd|… / =HYPERLINK / @SUM…).
func formulaLead(s string) bool {
	t := strings.TrimLeft(s, "'")
	if t == "" {
		return false
	}
	switch t[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	}
	return false
}

// csvSafe (مراجعة 12-07) خلية نص للإكسل: ' قبل اللي يبدي بمعادلة — نفس المصدّر بالقديم (العقد ١).
func csvSafe(s string) string {
	if formulaLead(s) {
		return "'" + s
	}
	return s
}

// unFormula عكس csvSafe (العقد ١): المصدّر يحط ' قبل الخلية اللي تبدي بـ= + - @ حتى الإكسل ما يشغلها
// معادلة — نشيل ' وحدة بس إذا بعد كل الـ' اللي بالبداية يجي واحد منها، فالقيمة الأصلية ترجع حرفياً.
func unFormula(s string) string {
	if strings.HasPrefix(s, "'") && formulaLead(s) {
		return s[1:]
	}
	return s
}

// rowHash بصمة الصف بعد التنظيف (أعمدة مرتبة) — ٧.٢.
func rowHash(v map[string]string) string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s\x1f%s\x1e", k, v[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ═══ أنواع الأعمدة (العقد ١ و٥) ═══

// cellErr خطأ بخلية — يصير E_TYPE/E_DATE_AMBIGUOUS… بالتقرير.
type cellErr struct{ Code, Col, Msg string }

func (e cellErr) Error() string { return e.Msg }

var digitMap = strings.NewReplacer(
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٬", ",", "٫", ".")

func typeErr(col, v, typ string) cellErr {
	return cellErr{"E_TYPE", col, fmt.Sprintf("%s: القيمة «%s» مو %s", col, v, typ)}
}

func parseInt(col, v string) (int64, error) {
	s := strings.ReplaceAll(digitMap.Replace(v), ",", "")
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		if f, e2 := strconv.ParseFloat(s, 64); e2 == nil && f == math.Trunc(f) {
			return int64(f), nil
		}
		return 0, typeErr(col, v, "رقم صحيح")
	}
	return n, nil
}

func parseNum(col, v string) (float64, error) {
	s := strings.ReplaceAll(digitMap.Replace(v), ",", "")
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, typeErr(col, v, "رقم")
	}
	return f, nil
}

// parseMoney دينار صحيح (يقبل 250,000 و٢٥٠٠٠٠ — والكسر يتقرّب نص فوگ لفوگ).
func parseMoney(col, v string) (int64, error) {
	s := strings.ReplaceAll(digitMap.Replace(v), ",", "")
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(s), "IQD"), "د.ع"))
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1e15 {
		return 0, typeErr(col, v, "مبلغ بالدينار")
	}
	return int64(math.Floor(f + 0.5)), nil
}

func parseBool(col, v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "نعم", "yes", "y", "t", "صح":
		return true, nil
	case "false", "0", "لا", "no", "n", "f", "خطأ":
		return false, nil
	}
	return false, typeErr(col, v, "true/false")
}

var slashDate = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)

// parseDate YYYY-MM-DD، ويقبل YYYY/MM/DD وD/M/YYYY (العراقي) — اليوم والشهر ≤12 ومختلفين = غامض.
func parseDate(col, v string) (time.Time, error) {
	s := strings.TrimSpace(digitMap.Replace(v))
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') {
		s = s[:10] // تاريخ ويا وقت بعمود تاريخ (الإكسل) — اليوم بس
	}
	for _, f := range []string{"2006-01-02", "2006/01/02", "2006-1-2", "2006/1/2"} {
		if d, err := time.Parse(f, s); err == nil {
			return d, nil
		}
	}
	if m := slashDate.FindStringSubmatch(s); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a <= 12 && b <= 12 && a != b {
			return time.Time{}, cellErr{"E_DATE_AMBIGUOUS", col, fmt.Sprintf("%s: التاريخ «%s» يحتمل يوم/شهر — اكتبه YYYY-MM-DD", col, v)}
		}
		if d, err := time.Parse("2/1/2006", s); err == nil {
			return d, nil
		}
	}
	return time.Time{}, typeErr(col, v, "تاريخ YYYY-MM-DD")
}

// parseTS RFC3339 ويا الفرق؛ بلا فرق = توقيت بغداد (الإكسل يشيله أحياناً).
func parseTS(col, v string) (time.Time, error) {
	s := strings.TrimSpace(digitMap.Replace(v))
	for _, f := range []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00", "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	for _, f := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006/01/02 15:04:05", "2006/01/02 15:04"} {
		if t, err := time.ParseInLocation(f, s, clock.Baghdad); err == nil {
			return t, nil
		}
	}
	d, err := parseDate(col, s)
	if err == nil {
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, clock.Baghdad), nil
	}
	if ce, ok := err.(cellErr); ok && ce.Code == "E_DATE_AMBIGUOUS" {
		return time.Time{}, ce
	}
	return time.Time{}, typeErr(col, v, "وقت (2026-12-06T21:30:00+03:00)")
}

var phoneRe = regexp.MustCompile(`^07[0-9]{9}$`)

// normPhone العقد ٥.١. فاضي = "" بلا خطأ.
func normPhone(v string) (string, bool) {
	s := digitMap.Replace(v)
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '+' {
			b.WriteRune(r)
		}
	}
	d := strings.TrimPrefix(b.String(), "+")
	switch {
	case strings.HasPrefix(d, "00964"):
		d = "0" + d[5:]
	case strings.HasPrefix(d, "964") && len(d) == 13:
		d = "0" + d[3:]
	case len(d) == 10 && strings.HasPrefix(d, "7"):
		d = "0" + d
	}
	return d, phoneRe.MatchString(d)
}

// minutes "HH:MM" ← دقائق من نص الليل (٥.٣) — "24:00" = 1440.
func parseHM(col, v string) (int, error) {
	s := strings.TrimSpace(digitMap.Replace(v))
	t, err := time.Parse("15:04", s)
	if err != nil {
		if t2, e2 := time.Parse("15:04:05", s); e2 == nil {
			t, err = t2, nil
		}
	}
	if err != nil {
		if s == "24:00" {
			return 1440, nil
		}
		return 0, typeErr(col, v, "ساعة HH:MM")
	}
	return t.Hour()*60 + t.Minute(), nil
}

func bdDay(t time.Time) time.Time { return clock.Day(t) }

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func cut(s string, n int) string {
	if runeLen(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, "|") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
