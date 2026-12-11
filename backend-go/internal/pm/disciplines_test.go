package pm

import (
	"testing"
	"unicode/utf8"
)

// المكتبة لازم تحترم قيود القاعدة (طول الرقم والوصف والوحدة) وما تتكرر مفاتيحها.
func TestDisciplinesLibrary(t *testing.T) {
	if len(Disciplines) < 15 {
		t.Fatalf("المكتبة ناقصة: %d", len(Disciplines))
	}
	keys, prefixes := map[string]bool{}, map[string]bool{}
	for _, d := range Disciplines {
		if keys[d.Key] || prefixes[d.Prefix] {
			t.Fatalf("مفتاح أو بادئة مكررة: %s %s", d.Key, d.Prefix)
		}
		keys[d.Key], prefixes[d.Prefix] = true, true
		if len(d.Phases) == 0 || len(d.Items) == 0 {
			t.Fatalf("%s بلا مراحل أو بنود", d.Key)
		}
		codes := map[string]bool{}
		for _, p := range d.Phases {
			if codes["p"+p.Code] || utf8.RuneCountInString(d.Prefix+"-"+p.Code) > 20 || utf8.RuneCountInString(p.Name) < 2 || utf8.RuneCountInString(p.Name) > 200 {
				t.Fatalf("%s مرحلة غير صالحة %q", d.Key, p.Code)
			}
			codes["p"+p.Code] = true
		}
		for _, it := range d.Items {
			n := utf8.RuneCountInString(it.Description)
			if codes["i"+it.Code] || utf8.RuneCountInString(d.Prefix+"-"+it.Code) > 30 || n < 2 || n > 500 ||
				utf8.RuneCountInString(it.Unit) < 1 || utf8.RuneCountInString(it.Unit) > 20 {
				t.Fatalf("%s بند غير صالح %q", d.Key, it.Code)
			}
			codes["i"+it.Code] = true
		}
	}
	if _, ok := DisciplineOf("roads"); !ok {
		t.Fatal("DisciplineOf")
	}
	if _, ok := DisciplineOf("nope"); ok {
		t.Fatal("مفتاح وهمي انقبل")
	}
}
