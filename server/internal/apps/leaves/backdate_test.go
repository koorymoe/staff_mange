package leaves_test

import (
	"testing"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/leaves"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة 12-04 (ثانية): «إشعار مسبق» ما يرفض الرجعي — الرجعي يحكمه max_backdate_days بس (المرضية بعد ما صارت).
func TestRule_6_6_BackdateIgnoresNotice(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		lv := leaves.New(e.DB, wf)
		leaves.Mount(rt, lv)
		att := attendance.New(e.DB, wf)
		att.Leaves = lv
		attendance.Mount(rt, att)
	})
	O := e.Owner
	day := apptest.Day
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	maint := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "division", "code": "maint", "nameAr": "وحدة m"})["id"].(string)
	p := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": maint, "kindCode": "technician", "code": "tech", "nameAr": "منصب t", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)
	omar, omarTok := e.Staff("omar", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": p, "startDate": day(0)})
	tid := e.Must(O, 201, "POST", "/api/v1/leaves/types", map[string]any{"code": "sick2", "nameAr": "مرضية٢", "unit": "day", "allowsPast": true, "pathCode": "leave_default"})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/leaves/types/"+tid+"/rules", map[string]any{"key": "notice_days", "value": 0, "from": day(0), "reason": "بلا إشعار"})
	e.Must(O, 201, "POST", "/api/v1/leaves/types/"+tid+"/rules", map[string]any{"key": "max_backdate_days", "value": 7, "from": day(0), "reason": "اسبوع"})
	code, out := e.Call(omarTok, "POST", "/api/v1/me/leaves", map[string]any{"typeId": tid, "start": day(-2), "end": day(-2)})
	if code != 201 {
		t.Errorf("TestRule_6_6_BackdateIgnoresNotice: %d %v", code, out)
	}
}
