package finance_test

import (
	"testing"
	"unicode/utf8"

	"alamani/internal/apps/finance"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم C44 جولة ٣: InvoiceKey بـGo = invoice_key بالقاعدة على كل رمز يونيكود (وحده وبين حرفين)
func TestInvoiceKeyMatchesDB(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {})
	bad := 0
	check := func(q string, mk func(r rune) string, args ...any) {
		t.Helper()
		rows, err := e.DB.Query(q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var i int
			var got string
			if err := rows.Scan(&i, &got); err != nil {
				t.Fatal(err)
			}
			n++
			s := mk(rune(i))
			if want := finance.InvoiceKey(s); got != want && bad < 20 {
				bad++
				t.Errorf("TestFix_C44_R3_GoEqualsDB %U %+q: القاعدة %+q و Go %+q", rune(i), s, got, want)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatal("ماكو صفوف")
		}
	}
	// المستويات 4-13 فارغة بيونيكود و15-16 للاستعمال الخاص — نمر عليها بخطوة 97 بس
	all := `FROM generate_series(1, 1114111) i WHERE i NOT BETWEEN 55296 AND 57343 AND (i < 262144 OR i BETWEEN 917504 AND 921599 OR i % 97 = 0)`
	check(`SELECT i, invoice_key(chr(i)) `+all, func(r rune) string { return string(r) })
	check(`SELECT i, invoice_key('A' || chr(i) || 'b' || chr(1633)) FROM generate_series(1, 65535) i WHERE i NOT BETWEEN 55296 AND 57343`, func(r rune) string { return "A" + string(r) + "b\u0661" })
	check(`SELECT i, invoice_key(chr(1601) || chr(i) || chr(12644)) FROM generate_series(1, 65535) i WHERE i NOT BETWEEN 55296 AND 57343`, func(r rune) string { return "ف" + string(r) + "\u3164" })

	strs := []string{"", "INV-1001", "inv\u061c1001", "\uff29\uff2e\uff36\uff0f\uff11\uff10\uff10\uff11", "\U0001d408\U0001d40d\U0001d415\U0001d7cf\U0001d7ce\U0001d7ce\U0001d7cf", "İSTANBUL", "ǅǄǆ", "ﷺ", "\u3371", "\u2460\u2461", "Ⅻ", "ßẞ", "ﬃ", "ΣΑΣ", "Ωℌ",
		"ف\u064eات\u064fور\u064eة \u0661\u0662\u0663", "ۋ\u06f0\u06f1", "\u3164\u115f\u1160\uffa0", "a\u0301", "각", "\U0001d538\U0001d553", "x\u20dd", "\U0001F600inv"}
	for _, s := range strs {
		var got string
		if err := e.DB.QueryRow(`SELECT invoice_key($1)`, s).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := finance.InvoiceKey(s); got != want {
			t.Errorf("TestFix_C44_R3_GoEqualsDB %+q: القاعدة %+q و Go %+q", s, got, want)
		}
	}
	// المفتاح حروف وأرقام بس (الأرقام ASCII)
	for in, want := range map[string]string{"INV\u20601001": "inv1001", "inv(1001)": "inv1001", "ف-\u0661\u0660\u0660\u0663": "ف1003", "\u200b\u061c": "", "\u0640#\u0640": ""} {
		if got := finance.InvoiceKey(in); got != want || !utf8.ValidString(got) {
			t.Errorf("TestFix_C44_R3_KeyShape %+q = %+q (المتوقع %+q)", in, got, want)
		}
	}
}
