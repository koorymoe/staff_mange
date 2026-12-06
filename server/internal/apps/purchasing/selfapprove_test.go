package purchasing_test

import (
	"testing"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم C28: اللي طلب المواد ما يوافق على شرائها — الموافقة باسمه (For) فتروح لغيره.
func TestFix_C28_RequesterCannotApprove(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
	})
	O := e.Owner
	u := e.Unit("supply", "supply_procurement", "admin")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, buyerPos := pos(u["supply"], "unit_manager", "supply_head", 60), pos(u["supply_procurement"], "employee", "buyer", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "buyer", "nameAr": "دور buyer", "actions": []string{"purchasing.handle", "purchasing.suppliers_company"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": buyerPos, "roleId": r, "scope": "unit"})
	head, headTok := e.Staff("head", "رئيس التوريد")
	buyer, buyerTok := e.Staff("buyer", "مشتريات")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": head, "positionId": headPos, "startDate": apptest.Day(0)})
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": buyer, "positionId": buyerPos, "startDate": apptest.Day(0)})
	sup := e.Must(buyerTok, 201, "POST", "/api/v1/purchasing/suppliers/company", map[string]any{"nameAr": "مكتب الرافدين", "phone": "07701112233"})["id"].(string)
	for _, tk := range e.Must(O, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any) {
		e.Must(O, 200, "POST", "/api/v1/me/approvals/tasks/"+tk.(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	}
	// رئيس التوريد يطلب لابتوب إله
	id := e.Must(headTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "note": "لابتوب إلي", "lines": []any{map[string]any{"description": "لابتوب ديل", "qty": 1}}})["id"].(string)
	var line string
	e.DB.QueryRow(`SELECT id FROM material_lines WHERE request_id = $1`, id).Scan(&line)
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+id+"/price", map[string]any{"lines": []any{map[string]any{"lineId": line, "supplierId": sup, "unitPrice": 450000}}})
	if ts := e.Must(headTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any); len(ts) != 0 {
		t.Errorf("TestFix_C28: طلبه بمهام موافقته %v", ts)
	}
	var reqBy, st string
	e.DB.QueryRow(`SELECT requested_by, status FROM workflow_requests WHERE subject_id = $1`, id).Scan(&reqBy, &st)
	if reqBy != head || st != "pending" {
		t.Errorf("TestFix_C28: صاحب الموافقة %s (المتوقع الطالب)، الحالة %s", reqBy, st)
	}
}
