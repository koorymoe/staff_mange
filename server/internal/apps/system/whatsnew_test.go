package system

import "testing"

// الملف لازم ينقرا: كل يوم بيه سطر واحد على الأقل، والتواريخ من الأحدث للأقدم.
func TestWhatsNewParses(t *testing.T) {
	days := WhatsNew()
	if len(days) == 0 {
		t.Fatal("whatsnew.md فاضي أو ما ينقرا")
	}
	for i, d := range days {
		if len(d.Items) == 0 {
			t.Errorf("%s بلا أسطر", d.Date)
		}
		if i > 0 && d.Date >= days[i-1].Date {
			t.Errorf("الترتيب: %s بعد %s (الأحدث فوق)", d.Date, days[i-1].Date)
		}
	}
}
