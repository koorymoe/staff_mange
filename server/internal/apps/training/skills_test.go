package training_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/training"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/TRAINING.md ١.٥ و٥ — المهارات ونقص المهارة.
func TestSkillGaps(t *testing.T) {
	now := time.Now()
	var svc *training.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = training.New(e.DB)
		svc.Now = func() time.Time { return now }
		training.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "trainer", "nameAr": "التدريب", "actions": []string{"training.manage"}})["id"].(string)
	tech, techTok := e.Staff("tech1", "فني")
	tech2, _ := e.Staff("tech2", "فني ثاني")
	tr, trTok := e.Staff("trainer1", "مسؤول التدريب")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": tr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)

	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var ipcam, nvr, svcID string
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('skills', 'ipcam', 'برمجة كاميرات IP') RETURNING id`).Scan(&ipcam)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('skills', 'nvr', 'إعداد NVR') RETURNING id`).Scan(&nvr)
	if err := tx.QueryRow(`INSERT INTO services (code, name_ar, category, skills) VALUES ('cam', 'كاميرات', 'cctv', ARRAY[$1, $2]::uuid[]) RETURNING id`, ipcam, nvr).Scan(&svcID); err != nil {
		t.Fatal(err)
	}
	booking := func(code string, done time.Time, crew ...string) {
		var id string
		if err := tx.QueryRow(`INSERT INTO bookings (code, customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES ($1, gen_random_uuid(), gen_random_uuid(), 'done', $2, 'morning', 600, 60, $3) RETURNING id`, code, clock.Format(clock.Day(done)), done).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total) VALUES ($1, $2, 'x', 'تركيب', 1, gen_random_uuid(), 1000)`, id, svcID)
		for _, c := range crew {
			if _, err := tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'helper', $2)`, id, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	booking("BK-1", now.Add(-time.Hour), tech, owner)
	booking("BK-2", now.AddDate(0, 0, -100), tech2) // أقدم من 90 يوم
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// ── ٥.٢ المسؤول يحدد مهارة: الفني «يكدر» على NVR ──
	e.Expect(techTok, 404, "GET", "/api/v1/training/skills/"+tech, nil, "الموظف ما يحدد مهارات")
	e.Expect(trTok, 404, "PUT", "/api/v1/training/skills/"+tr+"/"+nvr, map[string]any{"canPerform": true}, "TestRule_5_2_NotSelf")
	e.Must(trTok, 200, "PUT", "/api/v1/training/skills/"+tech+"/"+nvr, map[string]any{"canPerform": true, "note": "يعرفها من شغله السابق"})

	// ── ١.٥ نقص المهارة: كاميرات IP بس (NVR عنده)، والمالك والقديم ما ينحسبون، وما يتكرر ──
	if n, err := svc.Gaps(ctx); err != nil || n != 1 {
		t.Fatalf("TestRule_1_5_Gaps: %d %v", n, err)
	}
	if n, _ := svc.Gaps(ctx); n != 0 {
		t.Error("TestRule_1_5_NoRepeat")
	}
	var gap string
	for _, x := range e.Must(trTok, 200, "GET", "/api/v1/training/needs", nil)["list"].([]any) {
		if m := x.(map[string]any); m["kind"] == "skill_gap" {
			gap = m["id"].(string)
			if m["accountId"] != tech || m["topic"] != "برمجة كاميرات IP" {
				t.Errorf("TestRule_1_5_GapShape: %v", m)
			}
		}
	}
	// ── ٥.٣ التدريب بتقييم 3+ ← المهارة «يكدر» ──
	e.Must(trTok, 200, "POST", "/api/v1/training/needs/"+gap+"/start", nil)
	e.Must(trTok, 200, "POST", "/api/v1/training/needs/"+gap+"/report", map[string]any{"text": "تدرّب على برمجة الكاميرات يوم كامل", "score": 4})
	for _, sk := range e.Must(techTok, 200, "GET", "/api/v1/me/skills", nil)["list"].([]any) {
		if m := sk.(map[string]any); m["id"] == ipcam && m["canPerform"] != true {
			t.Errorf("TestRule_5_3_PassMarksSkill: %v", m)
		}
	}
	if n, _ := svc.Gaps(ctx); n != 0 {
		t.Error("TestRule_5_3_NoGapAfterPass")
	}

	// ── ٥.٢ «ما يكدر» يرجّع النقص، و«يكدر» يسكّر المفتوح ──
	e.Must(trTok, 200, "PUT", "/api/v1/training/skills/"+tech+"/"+nvr, map[string]any{"canPerform": false, "note": "ضعيف بيها"})
	if n, _ := svc.Gaps(ctx); n != 1 {
		t.Errorf("TestRule_5_2_CannotReopensGap: %d", n)
	}
	e.Must(trTok, 200, "PUT", "/api/v1/training/skills/"+tech+"/"+nvr, map[string]any{"canPerform": true})
	var open int
	e.DB.QueryRow(`SELECT count(*) FROM training_needs WHERE kind = 'skill_gap' AND status IN ('open','in_training')`).Scan(&open)
	if open != 0 {
		t.Errorf("TestRule_5_2_CanClosesGap: %d", open)
	}
	// مراجعة 12-04: بعد «يكدر» (يسكّر لحاله) ورجع «ما يكدر» ← النقص يرجع
	e.Must(trTok, 200, "PUT", "/api/v1/training/skills/"+tech+"/"+nvr, map[string]any{"canPerform": false})
	if n, _ := svc.Gaps(ctx); n != 1 {
		t.Errorf("TestRule_5_2_GapReturnsAfterAutoClose: %d", n)
	}
	// الضغط بلا ملاحظة ما يمسح ملاحظة نفس الحالة
	e.Must(trTok, 200, "PUT", "/api/v1/training/skills/"+tech+"/"+ipcam, map[string]any{"canPerform": true})
	for _, sk := range e.Must(trTok, 200, "GET", "/api/v1/training/skills/"+tech, nil)["list"].([]any) {
		if m := sk.(map[string]any); m["id"] == ipcam && m["note"] != "من تقرير التدريب" {
			t.Errorf("TestRule_5_2_KeepNote: %v", m)
		}
	}
	for _, sk := range e.Must(techTok, 200, "GET", "/api/v1/me/skills", nil)["list"].([]any) {
		if sk.(map[string]any)["note"] != nil {
			t.Error("TestRule_5_4_NoNoteToEmployee")
		}
	}
	// BOOKINGS ٣.٣: اقتراح الكادر يعلّم المهارات الناقصة — الفني «يكدر» IP و«ما يكدر» NVR، والثاني ما انحددله شي
	var bk1 string
	e.DB.QueryRow(`SELECT id FROM bookings WHERE code = 'BK-1'`).Scan(&bk1)
	opts, err := bookings.New(e.DB, nil, nil).CrewOptions(ctx, clock.Format(clock.Day(now).AddDate(0, 0, 1)), "10:00", 60, bk1)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, o := range opts {
		if o.SkillsNeed != 2 {
			t.Fatalf("TestRule_B3_3_SkillsNeed: %+v", o)
		}
		got[o.ID] = strings.Join(o.Missing, "+")
	}
	if got[tech] != "إعداد NVR" || got[tech2] != "برمجة كاميرات IP+إعداد NVR" && got[tech2] != "إعداد NVR+برمجة كاميرات IP" {
		t.Errorf("TestRule_B3_3_CrewSkills: %v", got)
	}
	if opts, _ := bookings.New(e.DB, nil, nil).CrewOptions(ctx, clock.Format(clock.Day(now).AddDate(0, 0, 1)), "10:00", 60, ""); len(opts) == 0 || opts[0].SkillsNeed != 0 {
		t.Error("بلا حجز ما ينحسب شي")
	}
	if _, err := e.DB.Exec(`DELETE FROM employee_skills`); err == nil {
		t.Error("ماكو حذف")
	}
}
