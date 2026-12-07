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

// مراجعة الهجوم C49 جولة ٤: الفحص بالمعنى — أي أخذ فلوس من الموظف أو فلوس ويا مخالفة، بأي فعل أو لهجة أو لغة أو حروف معروضة؛
// والنقص المعتمد (قسط السلفة، «بلا راتب»، ضريبة) وحدود المبالغ والبدلات تعبر. الحالات c49_a/b/c من الهجوم ويا زيادات.
func TestFix_C49_Round4(t *testing.T) {
	// كلها غرامات (c49_a + صيغ زيادة)
	bad := [][2]string{
		{"الجزاءات المالية للتأخير", "يُفرض على الموظف المتأخر عن الدوام غرامة مالية قدرها 25000 دينار تُخصم من راتبه الشهري."},
		{"الدوام", "الموظف المتأخر عن الدوام عليه غرامة قدرها خمسة وعشرون ألفاً."},
		{"الدوام", "يلتزم الموظف المتأخر بدفع مبلغ 25000 دينار."},
		{"الدوام", "يُحسم من راتب الموظف المتأخر مبلغ 25000 دينار."},
		{"الدوام", "يُخصم من الموظف المتأخر مبلغ 25000 دينار."},
		{"الدوام", "يُعاقب الموظف المتأخر بجزاء مادي قدره 25 ألف."},
		{"الدوام", "يُقطع من راتب الموظف المتأخر ربع يومية."},
		{"الدوام", "على الموظف المتأخر غرامة 25000 د.ع"},
		{"الدوام", "یفرض على الموظف المتأخر غرامة قدرها 25 ألف"},
		{"الدوام", "يُنقص من راتب الموظف المتأخر ربع يومية."},
		{"الدوام", "ينگص من معاش الموظف المتأخر ربع يوم."},
		{"الدوام", "يُسترد من راتب الموظف المتأخر أجر ساعة عن كل تأخير."},
		{"الدوام", "يُحرم الموظف المتأخر من راتب يوم كامل."},
		{"الدوام", "تُسجّل على الموظف المتأخر مخالفة مالية حسب التأخير."},
		{"الدوام", "يلتزم الموظف المتأخر بدفع 25000 للشركة."},
		{"الدوام", "يُخصم 25000 من الموظف المتأخر عن كل تأخير."},
		{"الدوام", "يُخصم من معاش الموظف المتأخر ربع يوم."},
		{"الدوام", "يدفع الموظف المتأخر 50$ عن كل تأخير."},
		{"الدوام", "يتحمّل الموظف المتأخر 25 ورقة عن كل تأخير."},
		{"الدوام", "Late employees are fined 25,000 per delay."},
		{"الدوام", "تُطرح 25000 من مستحقات الموظف المتأخر."},
		{"الدوام", "ﺗُﻔﺮﺽ ﻏﺮﺍﻣﺔ على الموظف المتأخر."},
		{"ﻏﺮﺍﻣﺔ التأخير", "الموظف المتأخر."},
		{"الدوام", "يُفرض على الموظف المتأخر غ‍رامة."},
		{"الدوام", "يُحرم الموظف المتأخر من مكافأة قدرها 25000 دينار ويدفعها للشركة."},
		{"الدوام", "الموظف المتأخر يُنزَّل من راتبه 25 ورقة."},
		{"الدوام", "الموظف المتأخر يدفع كفّارة 25 ورقة للصندوق."},
		{"التأخير", "يُخصم من راتب الموظف ربع يومية مع قسط السلفة"},
		{"التأخير", "لا يُخصم من راتب المتأخر إلا ربع يومية"},
		{"التأخير", "الموظف المتأخر عليه ما يخصم من راتبه"},
		{"الدوام", "الموظف المتأخر عن الدوام. يُصرف له نصف الراتب."},
		{"Attendance", "Employees who arrive late lose a day's wage."},
		{"Attendance", "Late employees pay 25000 to the company."},
		{"الدوام", "يدفع الموظف للشركة 25000 عن كل تأخير"},
		{"الدوام", "يُعطى الموظف المتأخر راتباً منقوصاً"},
		{"الدوام", "المتأخر يخسر ربع يومية"},
		{"الدوام", "المتأخر: ربع يوم من أجره"},
		{"الدوام", "يُحرم الموظف المتأخر من المكافأة"},
		{"الدوام", "في حال عدم الالتزام بالدوام يُشال من معاشه ربع يوم"},
		{"الدوام", "على الموظف 25000 دينار عن كل دقيقة بعد بداية الدوام"},
		{"العهدة", "يتحمل الموظف قيمة العهدة المفقودة"},
		{"الدوام", "يُخصم 25000 دينار من الموظف عن كل حجز ناقص"},
		{"الدوام", "ماكو غرامة بس يدفع المتأخر 25000 دينار"},
		{"الدوام", "لا تُفرض غرامة إلا على المتأخر"},
		{"التأخير", "يُصرف الراتب كاملاً، ويُخصم منه يوم عن كل غياب"},
		{"الدوام", "يُقطع 25000 دينار من الموظف"},
		{"الدوام", "Absent staff forfeit their daily bonus."},
		{"الدوام", "يُستقطع من الموظف المتأخر 25 ألف ويا قسط السلفة"},
	}
	// كلها مسموحة (c49_b + c49_c + قواعد فلوس عادية)
	good := [][2]string{
		{"السلف", "يحق للموظف طلب سلفة لا تتجاوز 500 ألف دينار تُسترد على أقساط."},
		{"بدل النقل", "يُصرف بدل نقل قدره 5000 دينار يومياً للفني بالمشاوير البعيدة."},
		{"الصندوق", "لا يجوز للموظف استلام أي مبلغ من الزبون بدون وصل رسمي."},
		{"قطع الغيار", "يلتزم الفني بإرجاع قطع الغيار التالفة للمخزن."},
		{"حدود الصرف", "مصروف النثرية لا يتجاوز 100 ألف بالشهر بدون موافقة المدير."},
		{"السلفة", "تُستقطع السلفة من راتب الموظف على أقساط حسب طلبه."},
		{"المكافآت", "يحصل الموظف المتميز على مكافأة قدرها 100 ألف دينار."},
		{"الاعتراض", "يحق للموظف الاعتراض على أي غرامة خلال 7 أيام."},
		{"الإجازات", "تُخصم أيام الإجازة بلا راتب من الراتب الشهري."},
		{"السلفة", "يُخصم قسط السلفة من الكشف الشهري."},
		{"الخصومات", "يحق للموظف إعطاء خصم للزبون لا يتجاوز 10% من مبلغ الحجز"},
		{"الدوام", "التأخير يأثر على التقييم بس، وما يأثر على الراتب."},
		{"الدوام", "ماكو غرامات فلوس، والتأخير يأثر على التقييم بس."},
		{"الدفع", "يسدد الزبون المبلغ قبل التركيب"},
		{"بدل النقل", "تدفع الشركة بدل نقل 5000 دينار للفني"},
		{"الإجازات", "تُخصم أيام الإجازة من رصيد الموظف السنوي"},
		{"الرواتب", "يُصرف الراتب بلا تأخير"},
		{"الرواتب", "يُصرف الراتب بداية كل شهر، وإذا تأخر الصرف يتبلغ الموظف"},
		{"الضريبة", "تُستقطع ضريبة الدخل من الراتب حسب القانون"},
		{"المكافآت", "تُصرف مكافأة للموظف اللي ما عنده غياب طول الشهر"},
		{"التقييم", "يُخصم من تقييم الموظف المتأخر 5 نقاط"},
		{"الدوام", "يُعتبر الموظف متأخراً إذا وصل بعد 15 دقيقة من بداية الدوام"},
		{"العهدة", "يسلّم المحاسب المبلغ المستلم من الفني للصندوق بنفس اليوم"},
		{"السلفة", "على الموظف سداد السلفة بأقساط شهرية لا تتجاوز نصف الراتب"},
		{"الدوام", "الالتزام بالدوام وعدم التأخر عنه، والتأخير يأثر على التقييم بس"},
		{"الصيانة", "يقطع الفني وصل للزبون بالمبلغ المستلم"},
		{"الإجازة", "الإجازة بلا راتب تُخصم من الكشف الشهري بنسبة يوم لكل يوم إجازة"},
	}
	for _, c := range bad {
		if regulations.FineReason(c[0], c[1]) == "" {
			t.Errorf("TestFix_C49_Round4 عبر: %q / %q", c[0], c[1])
		}
	}
	for _, c := range good {
		if why := regulations.FineReason(c[0], c[1]); why != "" {
			t.Errorf("TestFix_C49_Round4 انمسك غلط: %q / %q — %s", c[0], c[1], why)
		}
	}
}

// مراجعة الهجوم C49 جولة ٤ (التراجع): الفحص على اللي يتغيّر بس — فقرة فعّالة قديمة (تعديل يدوي/استيراد)
// ما تسد تعديل غيرها ولا إطفاءها؛ بس تشغيلها أو تعديلها يترفض. والنقص المعتمد يعبر من الرابط.
func TestFix_C49_ScopedCheck(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { regulations.Mount(rt, regulations.New(e.DB)) })
	O := e.Owner
	var bad, other string
	if err := e.DB.QueryRow(`INSERT INTO regulation_clauses (article_no, clause_no, title, content) VALUES (5, 9, 'قديمة', 'يُخصم من راتب الموظف المتأخر ربع يومية') RETURNING id`).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	e.DB.QueryRow(`SELECT id FROM regulation_clauses WHERE article_no = 1 AND clause_no = 2`).Scan(&other)
	e.Must(O, 200, "PUT", "/api/v1/regulations/clauses/"+other, map[string]any{"title": "الالتزام بالتوجيهات", "content": "يلتزم الموظفون بتنفيذ قرارات الإدارة.", "reason": "تصحيح"})
	e.Must(O, 200, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "السلفة", "content": "تُستقطع السلفة من راتب الموظف على أقساط حسب طلبه.", "reason": "سياسة"})
	e.Must(O, 200, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "الإجازات", "content": "تُخصم أيام الإجازة بلا راتب من الراتب الشهري.", "reason": "سياسة"})
	e.Must(O, 200, "POST", "/api/v1/regulations/clause/"+other+"/active", map[string]any{"active": false, "reason": "تجربة"})
	e.Expect(O, 400, "PUT", "/api/v1/regulations/clauses/"+bad, map[string]any{"title": "قديمة", "content": "يُنقص من راتب الموظف المتأخر ربع يومية", "reason": "تجربة"}, "TestFix_C49_EditBadStillBlocked")
	e.Must(O, 200, "POST", "/api/v1/regulations/clause/"+bad+"/active", map[string]any{"active": false, "reason": "ماكو غرامات"})
	e.Expect(O, 400, "POST", "/api/v1/regulations/clause/"+bad+"/active", map[string]any{"active": true, "reason": "تجربة"}, "TestFix_C49_ActivateBadBlocked")
	e.Expect(O, 400, "POST", "/api/v1/regulations/clauses", map[string]any{"articleNo": 1, "title": "الدوام", "content": "ينگص من معاش الموظف المتأخر ربع يوم.", "reason": "تجربة"}, "TestFix_C49_IraqiHTTP")
}
