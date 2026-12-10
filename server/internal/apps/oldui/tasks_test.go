package oldui_test

import (
	"testing"

	"alamani/internal/apps/evaluation"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// المهام الإضافية القديمة = مهام التقييم بـv2، وواجباتي وعين ماتركس من «شنو عليّ اليوم».
func TestOldUITasksAndDuties(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		evaluation.Mount(rt, evaluation.New(e.DB, e.Eng))
		p := profile.New(e.DB, e.Eng)
		profile.MountToday(rt, p)
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	sid, stok := e.Staff("taskstaff", "موظف المهام")
	e.Must(O, 201, "POST", "/api/v1/old/extra-tasks", map[string]any{"assignedToId": sid, "title": "جرد المخزن (تجربة)", "dueAt": apptest.Day(1) + "T00:00:00Z"})
	code, _ := e.Call(stok, "GET", "/api/v1/old/extra-tasks/mine", nil)
	if code != 200 {
		t.Fatalf("mine: %d", code)
	}
	var id string
	if err := e.DB.QueryRow(`SELECT id FROM eval_tasks WHERE assignee_id = $1`, sid).Scan(&id); err != nil {
		t.Fatalf("TestRule_OldUI_TaskIsEvalTask: %v", err)
	}
	done := e.Must(stok, 200, "PUT", "/api/v1/old/extra-tasks/"+id+"/complete", map[string]any{"doneNote": "خلصت (تجربة)"})
	if done["status"] != "IN_PROGRESS" {
		t.Errorf("TestRule_OldUI_TaskCompleteIsClaim (ينتظر تأكيد المسؤول): %v", done)
	}
	e.Expect(stok, 404, "PUT", "/api/v1/old/extra-tasks/"+id+"/cancel", map[string]any{"reason": "ما أريدها"}, "TestRule_OldUI_TaskCancelNeedsTeam")
	if d := e.Must(stok, 200, "GET", "/api/v1/old/duties/me", nil); d["verdict"] != "OFF" {
		t.Errorf("duties: %v", d)
	}
	if w := e.Must(stok, 200, "GET", "/api/v1/old/ai/my-watch", nil); w["level"] == nil {
		t.Errorf("watch: %v", w)
	}
}
