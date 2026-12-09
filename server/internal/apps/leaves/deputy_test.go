package leaves_test

import (
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/leaves"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// قبول النظام 12-08 — ATTENDANCE ٦.٣ «مدير إدارة الموظف يوافق (ونائبه وقت إجازة المدير)».
// قبل الإصلاح: مدير الإدارة بإجازة معتمدة اليوم وطلب الموظف يبقى عنده، والنائب ما يوصله شي.
func TestAccept_People_DeputyDuringManagerLeave(t *testing.T) {
	var wf *workflow.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf = workflow.New(e.DB)
		workflow.Mount(rt, wf)
		leaves.Mount(rt, leaves.New(e.DB, wf))
	})
	O := e.Owner
	day := apptest.Day
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	unit := func(parent, typ, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": parent, "typeCode": typ, "code": code, "nameAr": "وحدة " + code})["id"].(string)
	}
	ops := unit(root, "division", "ops")
	staff := unit(ops, "unit", "ops_staff")
	pos := func(unit, kind, code string, rank int, multi bool, reports string) string {
		b := map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi}
		if reports != "" {
			b["reportsTo"] = reports
		}
		return e.Must(O, 201, "POST", "/api/v1/org/positions", b)["id"].(string)
	}
	mgr := pos(ops, "division_manager", "ops_manager", 80, false, "")
	dep := pos(ops, "deputy_division_manager", "ops_deputy", 75, false, mgr)
	member := pos(staff, "unit_member", "ops_staff_member", 20, true, "")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)
	sara, saraTok := e.Staff("sara", "سارة")    // مدير العمليات
	abbas, abbasTok := e.Staff("abbas", "عباس") // نائبه
	zain, zainTok := e.Staff("zain", "زينب")    // موظفة
	for acc, p := range map[string]string{sara: mgr, abbas: dep, zain: member} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": day(0)})
	}
	types := map[string]string{}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/leaves/types", nil)["types"].([]any) {
		m := x.(map[string]any)
		types[m["nameAr"].(string)] = m["id"].(string)
	}
	tasks := func(tok string) []any {
		return e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	}
	ask := func(tok string, body map[string]any) string {
		t.Helper()
		return e.Must(tok, 201, "POST", "/api/v1/me/leaves", body)["id"].(string)
	}
	decideAll := func(tok string) {
		t.Helper()
		for _, x := range tasks(tok) {
			e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+x.(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
		}
	}

	// 1) المدير موجود ← الطلب عنده (مثل قبل)
	ask(zainTok, map[string]any{"typeId": types["مرضية"], "start": day(30), "reason": "نزلة برد"})
	if len(tasks(saraTok)) != 1 || len(tasks(abbasTok)) != 0 {
		t.Fatalf("المدير موجود: عند المدير %d، عند النائب %d", len(tasks(saraTok)), len(tasks(abbasTok)))
	}
	// قبول 12-08: بطاقة الموافقة بيها سبب الموظف
	if title, _ := tasks(saraTok)[0].(map[string]any)["title"].(string); !strings.Contains(title, "السبب: نزلة برد") {
		t.Errorf("الموافق ما يشوف سبب الموظف: %q", title)
	}
	decideAll(saraTok)

	// 2) زمنية بالساعات اليوم ما تخلّيه «بإجازة»
	ask(saraTok, map[string]any{"typeId": types["زمنية"], "start": day(0), "from": "08:00", "to": "09:00"})
	decideAll(O)
	ask(zainTok, map[string]any{"typeId": types["مرضية"], "start": day(31)})
	if len(tasks(saraTok)) != 1 || len(tasks(abbasTok)) != 0 {
		t.Fatalf("الزمنية مو إجازة يوم: عند المدير %d، عند النائب %d", len(tasks(saraTok)), len(tasks(abbasTok)))
	}
	decideAll(saraTok)

	// 3) المدير بإجازة يوم كامل معتمدة (باچر وعقبه) — اليوم بعده موجود؛ ومن باچر النائب ياخذ الطلب وينسجل ليش
	ask(saraTok, map[string]any{"typeId": types["اعتيادية"], "start": day(1), "end": day(2)})
	decideAll(O)
	ask(zainTok, map[string]any{"typeId": types["مرضية"], "start": day(33)})
	if len(tasks(saraTok)) != 1 || len(tasks(abbasTok)) != 0 {
		t.Fatalf("إجازة المدير بعدها ما بدت: عند المدير %d، عند النائب %d", len(tasks(saraTok)), len(tasks(abbasTok)))
	}
	decideAll(saraTok)
	wf.Now = func() time.Time { return time.Now().Add(24 * time.Hour) } // صار باچر: المدير بإجازة
	ask(zainTok, map[string]any{"typeId": types["مرضية"], "start": day(32)})
	if n := len(tasks(saraTok)); n != 0 {
		t.Errorf("المدير بإجازة اليوم وبعده الطلب عنده (%d)", n)
	}
	dt := tasks(abbasTok)
	if len(dt) != 1 {
		t.Fatalf("النائب ما وصله طلب الموظفة والمدير بإجازة (%d)", len(dt))
	}
	var why string
	e.DB.QueryRow(`SELECT note FROM workflow_steps WHERE request_id = $1 AND event = 'skipped' ORDER BY step_no DESC LIMIT 1`, dt[0].(map[string]any)["id"]).Scan(&why)
	if why == "" {
		t.Error("العبور للنائب ما انسجل بالخطوات")
	}
	decideAll(abbasTok)

	// 4) النائب نفسه يطلب والمدير بإجازة ← ما يوافق على طلبه: يبقى عند كرسي المدير (ماكو غيره)
	ask(abbasTok, map[string]any{"typeId": types["مرضية"], "start": day(40)})
	if len(tasks(abbasTok)) != 0 {
		t.Error("النائب صار يوافق على طلبه هو")
	}
}

// قبول 12-08: «دوامي» چان يعرض رصيد هالسنة بس — إجازة كانون الثاني تنطلب بكانون الأول وما يبين رصيد السنة الجاية.
// هسه يطلع رصيد هالسنة واللي بعدها (إذا انحط)، والسنين اللي فاتت لا.
func TestAccept_People_MyBalancesNextYear(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		leaves.Mount(rt, leaves.New(e.DB, wf))
	})
	O := e.Owner
	acc, tok := e.Staff("zain", "زينب")
	tid := e.Must(O, 201, "POST", "/api/v1/leaves/types", map[string]any{"code": "ann_b", "nameAr": "اعتيادية برصيد", "unit": "day", "hasBalance": true, "pathCode": "leave_default"})["id"].(string)
	y := time.Now().Year()
	for _, yr := range []int{y - 1, y, y + 1} {
		e.Must(O, 201, "POST", "/api/v1/leaves/balances", map[string]any{"accounts": []string{acc}, "typeId": tid, "year": yr, "kind": "opening", "amount": 10 + yr - y, "note": "رصيد"})
	}
	years := map[float64]bool{}
	for _, x := range e.Must(tok, 200, "GET", "/api/v1/me/leaves", nil)["balances"].([]any) {
		years[x.(map[string]any)["year"].(float64)] = true
	}
	if !years[float64(y)] || !years[float64(y+1)] || years[float64(y-1)] {
		t.Errorf("أرصدة «دوامي»: %v — المفروض هالسنة والجاية بس", years)
	}
}
