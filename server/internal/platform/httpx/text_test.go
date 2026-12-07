package httpx

import (
	"bytes"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/lib/pq"
)

// مراجعة الهجوم L4/L27: حروف الاتجاه والصفرية العرض ما تنخزن بالأسماء.
func TestFix_L4_L27_CleanName(t *testing.T) {
	in := "علي\u202e محمد\u200b حسن\u2066 كريم\ufeff\u0001"
	if got := CleanName(in); got != "علي محمد حسن كريم" {
		t.Errorf("CleanName: %q", got)
	}
	if got := CleanText("سطر\u200f أول\nسطر ثاني"); got != "سطر أول\nسطر ثاني" {
		t.Errorf("CleanText يبقي السطر الجديد: %q", got)
	}
}

// مراجعة الهجوم L28: % و _ تنقرا حرفياً.
func TestFix_L28_LikeEscape(t *testing.T) {
	if got := LikeEscape(`50%_a\b`); got != `50\%\_a\\b` {
		t.Errorf("LikeEscape: %q", got)
	}
}

// مراجعة الهجوم L16: رقم برّا الحد أو قيد CHECK = 400 مو 500.
func TestFix_L16_RangeAndCheckAre400(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	for _, code := range []string{"22003", "23514"} {
		buf.Reset()
		w := httptest.NewRecorder()
		Fail(w, &pq.Error{Code: pq.ErrorCode(code), Message: "x-" + code})
		if w.Code != 400 {
			t.Errorf("TestFix_L16 %s: %d", code, w.Code)
		}
		// جولة ٣: ينرد 400 بس ينكتب بالسجل هم (لو السبب من السيرفر ما يختفي)
		if !strings.Contains(buf.String(), "x-"+code) {
			t.Errorf("TestFix_L16_Logged %s: %q", code, buf.String())
		}
	}
}
