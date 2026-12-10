package oldui_test

import (
	"testing"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/leaves"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// الدوام والإجازات من الواجهة القديمة: كلها تمر بخدمات v2 نفسها (نفس القواعد والأرقام).
func TestOldUIAttendanceLeaves(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		lv := leaves.New(e.DB, wf)
		leaves.Mount(rt, lv)
		att := attendance.New(e.DB, wf)
		att.Leaves = lv
		attendance.Mount(rt, att)
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	div := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "division", "code": "maint", "nameAr": "الصيانة"})["id"].(string)
	unit := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": div, "typeCode": "unit", "code": "cam", "nameAr": "الكاميرات"})["id"].(string)
	mgr := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": div, "kindCode": "division_manager", "code": "dm", "nameAr": "مدير الصيانة", "authorityRank": 80, "allowsMultiple": false})["id"].(string)
	tech := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "technician", "code": "tech", "nameAr": "فني كاميرات", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)
	boss, _ := e.Staff("olduiboss", "مدير تجربة")
	sid, tok := e.Staff("olduileave", "موظف تجربة")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": boss, "positionId": mgr, "startDate": apptest.Day(0)})
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sid, "positionId": tech, "startDate": apptest.Day(0)})

	g := e.Must(tok, 200, "GET", "/api/v1/old/attendance/gate", nil)
	if g["required"] != false || g["open"] != false {
		t.Errorf("TestRule_OldUI_GateNeverLocks (البوابة ما تقفل الشاشات — الحضور من الشبكة أو أول شغلة): %v", g)
	}
	// برّا شبكة الشركة: v2 يرفض، والواجهة تشوف السبب
	e.Expect(tok, 400, "POST", "/api/v1/old/attendance/checkin", nil, "TestRule_OldUI_CheckInIsV2")
	e.Expect(tok, 400, "POST", "/api/v1/old/attendance/checkout", nil, "TestRule_OldUI_NoManualCheckout (الانصراف تلقائي — ما نسجّل وقت مو حقيقي)")

	lv := e.Must(tok, 201, "POST", "/api/v1/old/leaves", map[string]any{"startDate": apptest.Day(5), "reason": "(تجربة)", "kind": "REGULAR", "extra": 1})
	if lv["status"] != "PENDING" || lv["startDate"] != apptest.Day(5) || lv["employeeId"] != sid {
		t.Errorf("TestRule_OldUI_LeaveGoesToV2: %v", lv)
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM leave_requests WHERE account_id = $1 AND status = 'pending'`, sid).Scan(&n)
	if n != 1 {
		t.Errorf("الطلب لازم ينكتب بجدول v2: %d", n)
	}
	list := e.Must(tok, 200, "GET", "/api/v1/old/leaves/mine", nil)["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("leaves/mine: %v", list)
	}
	e.Must(tok, 200, "DELETE", "/api/v1/old/leaves/"+lv["id"].(string), nil)
	list = e.Must(tok, 200, "GET", "/api/v1/old/leaves/mine", nil)["list"].([]any)
	if list[0].(map[string]any)["status"] != "CANCELLED" {
		t.Errorf("السحب = CANCELLED بالقديم: %v", list)
	}
	// سجل شهر غيره بلا صلاحية = 404 (من مسار v2 الأصلي)
	e.Expect(tok, 404, "GET", "/api/v1/old/attendance/employee/"+e.OwnerActor().ID+"?month="+apptest.Day(0)[:7], nil, "TestRule_OldUI_OthersNeedV2Scope")
}
