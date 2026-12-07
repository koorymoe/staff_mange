package regulations_test

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"alamani/internal/apps/regulations"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/REGULATIONS.md — لائحة العمل.
func TestRegulations(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { regulations.Mount(rt, regulations.New(e.DB)) })
	O := e.Owner
	_, aliTok := e.Staff("ali1", "علي")
	_, saraTok := e.Staff("sara1", "سارة")
	hr, hrTok := e.Staff("hr1", "الإدارة")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "regs", "nameAr": "اللائحة", "actions": []string{"regulations.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(time.Now())), "reason": "اختبار"})
	mine := func(tok string) map[string]any { return e.Must(tok, 200, "GET", "/api/v1/me/regulations", nil) }

	// ── ١ النص الرسمي: خمس مواد بعشرين فقرة، والسادسة مطفية ──
	v := mine(aliTok)
	arts := v["articles"].([]any)
	n := 0
	for _, a := range arts {
		n += len(a.(map[string]any)["clauses"].([]any))
	}
	if len(arts) != 5 || n != 20 || v["accepted"] != false {
		t.Fatalf("TestRule_1_1_OfficialText: %d مواد، %d فقرة", len(arts), n)
	}
	first := arts[0].(map[string]any)["clauses"].([]any)[0].(map[string]any)
	if !strings.HasPrefix(first["content"].(string), "م1/ف1 — التراتب الإداري") {
		t.Errorf("TestRule_1_1_DazaiWording: %v", first["content"])
	}

	// ── ١.٣ الموافقة على النص اللي قراه بالضبط ──
	e.Expect(aliTok, 400, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": strings.Repeat("0", 64)}, "TestRule_1_3_ExactText")
	e.Must(aliTok, 200, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": v["hash"]})
	if mine(aliTok)["accepted"] != true || mine(saraTok)["accepted"] != false {
		t.Error("TestRule_1_3_PerEmployee")
	}

	// ── ٢ تعديل الإدارة بسبب ← الكل يوافق من جديد ──
	e.Expect(aliTok, 404, "GET", "/api/v1/regulations", nil, "الموظف ما يعدّل")
	cid := first["id"].(string)
	e.Expect(hrTok, 400, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "التراتب", "content": "نص جديد للفقرة الأولى"}, "TestRule_2_1_Reason")
	e.Must(hrTok, 200, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "التراتب الإداري", "content": "م1/ف1 — نص معدّل للتجربة", "reason": "تصحيح لغوي"})
	if mine(aliTok)["accepted"] != false {
		t.Error("TestRule_2_1_EditNeedsNewAcceptance")
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": v["hash"]}, "TestRule_1_3_OldHashRejected")

	// ── ٢.٢ تفعيل المادة السادسة (المالك/الإدارة) ← تطلع للكل ──
	e.Expect(hrTok, 400, "POST", "/api/v1/regulations/article/6/active", map[string]any{"active": true, "reason": "قرار المالك"}, "TestRule_NoFines_Article")
	var fine string
	e.DB.QueryRow(`SELECT id FROM regulation_clauses WHERE article_no = 6 AND clause_no = 2`).Scan(&fine)
	e.Must(hrTok, 200, "POST", "/api/v1/regulations/clause/"+fine+"/active", map[string]any{"active": false, "reason": "ماكو غرامات"})
	e.Must(hrTok, 200, "POST", "/api/v1/regulations/article/6/active", map[string]any{"active": true, "reason": "قرار المالك"})
	e.Expect(hrTok, 400, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "الغرامات", "content": "تُفرض غرامة على المتأخر", "reason": "تجربة"}, "TestRule_NoFines_Edit")
	if a := mine(saraTok)["articles"].([]any); len(a) != 6 {
		t.Errorf("TestRule_2_2_Article6: %d", len(a))
	}
	s := e.Must(hrTok, 200, "GET", "/api/v1/regulations/signers", nil)["list"].([]any)
	for _, x := range s {
		if x.(map[string]any)["acceptedAt"] != nil {
			t.Errorf("TestRule_2_3_SignersCurrentText: %v", x)
		}
	}
	if _, err := e.DB.Exec(`DELETE FROM regulation_acceptances`); err == nil {
		t.Error("الموافقة ما تنشال")
	}
}

// مراجعة الهجوم C49: «ماكو غرامات فلوس» ما ينعبر بصياغة ثانية.
func TestFix_C49_NoFinesAnyWording(t *testing.T) {
	for _, c := range [][2]string{
		{"الجزاءات المالية للتأخير", "نص عادي عن الدوام والالتزام بالوقت"},
		{"التأخير", "يُفرض على الموظف المتأخر عن الدوام غرامة مالية قدرها 25000 دينار تُخصم من راتبه الشهري."},
		{"التأخير", "يُخصم من راتب الموظف المتأخر مبلغ عن كل ساعة"},
		{"التأخير", "يتحمل الموظف جزاءً ماليًّا عند التأخير"},
		{"التأخير", "يستقطع من مستحقات الموظف عند الغياب"},
		{"التأخير", "يُغرَّم المتأخر عن الدوام"},
		{"التأخير", "عقوبة نقدية على كل غياب"},
		{"التأخير", "تـفـرض غـرامـة على المتأخر"},
		{"التأخير", "تُفرض​ غرامة على المتأخر"},
		// جولة ٣: الصيغ اللي عبرت بالهجوم
		{"التأخير", "الموظف المتأخر عن الدوام عليه غرامة قدرها خمسة وعشرون ألفاً"},
		{"التأخير", "يلتزم الموظف المتأخر بدفع مبلغ 25000 دينار"},
		{"التأخير", "يُحسم من راتب الموظف المتأخر مبلغ 25000 دينار"},
		{"التأخير", "يُخصم من الموظف المتأخر مبلغ 25000 دينار"},
		{"التأخير", "يُعاقب الموظف المتأخر بجزاء مادي قدره 25 ألف"},
		{"التأخير", "يُقطع من راتب الموظف المتأخر ربع يومية"},
		{"التأخير", "على الموظف المتأخر غرامة 25000 د.ع"},
		{"التأخير", "یفرض على الموظف المتأخر غرامة قدرها 25 ألف"},
		{"التأخير", "على المتأخر ٢٥٬٠٠٠ د. ع عن كل يوم"},
		{"التأخير", "يستقطع من الأجر ربع يوم"},
		{"التأخير", "عقوبة مالية على الغياب"},
		{"التأخير", "يُلزم المتأخر بتسديد 25 الف"},
		{"التأخير", "الغياب بلا عذر: 50000 دينار"},
		{"التأخير", "يحق للموظف الاعتراض على الغرامة البالغة 25000 دينار التي تفرض عليه"},
		{"التأخير", "یُخـصـم مـن راتـبـه"},
	} {
		if !regulations.FineText(c[0], c[1]) {
			t.Errorf("TestFix_C49 عبر: %q / %q", c[0], c[1])
		}
	}
	// نصوص عادية ما تنمسك غلط
	for _, c := range [][2]string{
		{"قطع الغيار", "يسلّم الفني قطع الغيار التالفة للمخزن بنفس اليوم"},
		{"المكافآت", "تصرف الشركة مكافأة 50 ألف دينار للموظف المتميز"},
		{"الضبط المالي", "الالتزام بتكاليف ومصروفات الكوادر وفق الضوابط المالية"},
		{"المهلة", "يحق للموظف الاعتراض على أي قرار تقييم أو غرامة خلال سبعة أيام"},
		{"العقوبات", "عقوبات المادة السادسة إدارية بس: تنبيه ثم سحب المنصب"},
		{"استقطاب", "استقطاب الزبائن وتحقيق ألف حجز بالسنة"},
	} {
		if why := regulations.FineReason(c[0], c[1]); why != "" {
			t.Errorf("TestFix_C49 انمسك غلط: %q / %q — %s", c[0], c[1], why)
		}
	}
	// النص الرسمي (غير ٦/٢) ما ينمسك غلط — حتى ٦/٤ «الاعتراض على… غرامة» و«التراتب»
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { regulations.Mount(rt, regulations.New(e.DB)) })
	rows, err := e.DB.Query(`SELECT article_no, clause_no, title, content FROM regulation_clauses`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a, c int
		var ti, co string
		rows.Scan(&a, &c, &ti, &co)
		if got := regulations.FineText(ti, co); got != (a == 6 && c == 2) {
			t.Errorf("TestFix_C49 النص الرسمي %d/%d: %v", a, c, got)
		}
	}
	// ونفس الصياغة من الرابط
	e.Expect(e.Owner, 400, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "الجزاءات المالية للتأخير",
		"content": "يُفرض على الموظف المتأخر عن الدوام غرامة مالية قدرها 25000 دينار تُخصم من راتبه الشهري.", "reason": "تجربة"}, "TestFix_C49_HTTP")
	e.Expect(e.Owner, 400, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "التأخير",
		"content": "يُخصم من راتب الموظف المتأخر مبلغ عن كل ساعة", "reason": "تجربة"}, "TestFix_C49_Deduction")
	// والسبب يطلع بالرسالة
	if _, b := e.Call(e.Owner, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "التأخير",
		"content": "يُحسم من راتب الموظف المتأخر مبلغ 25000 دينار", "reason": "تجربة"}); !strings.Contains(fmt.Sprint(b), "يحسم") {
		t.Errorf("TestFix_C49_Reason: %v", b)
	}
}

// مراجعة الهجوم L17 + L16: الإضافات بنفس اللحظة كلها تنجح بأرقام متتالية، ورقم مادة برّا الحد = 404 مو 500.
func TestFix_L17_ConcurrentAddClause(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { regulations.Mount(rt, regulations.New(e.DB)) })
	e.Expect(e.Owner, 404, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1000000, "title": "نص تجربة", "content": "نص تجربة للفحص", "reason": "تجربة"}, "TestFix_L16_ArticleRange")
	const n = 6
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.Call(e.Owner, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 2, "title": "نص تجربة", "content": "نص تجربة للفحص رقم " + strconv.Itoa(i), "reason": "تجربة"})
		}(i)
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Errorf("TestFix_L17 الطلب %d: %d", i, c)
		}
	}
	var cnt, mx int
	e.DB.QueryRow(`SELECT count(*), max(clause_no) FROM regulation_clauses WHERE article_no = 2`).Scan(&cnt, &mx)
	if cnt != 4+n || mx != 4+n {
		t.Errorf("TestFix_L17 الأرقام: %d فقرة، آخر رقم %d", cnt, mx)
	}
}
