package training_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/training"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/TRAINING.md — الماتشينغ.
func TestTrainingMatching(t *testing.T) {
	now := time.Now()
	var svc *training.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = training.New(e.DB)
		svc.Now = func() time.Time { return now }
		training.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	day := clock.Format(clock.Day(now))
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "trainer", "nameAr": "التدريب", "actions": []string{"training.manage"}})["id"].(string)
	tech, techTok := e.Staff("tech", "فني")
	tech2, _ := e.Staff("tech2", "فني ثاني")
	tech3, _ := e.Staff("tech3", "فني ثالث") // تقييماته كلها ما تفتح شي
	lead, _ := e.Staff("lead", "ليدر")
	tr, trTok := e.Staff("trainer", "مسؤول التدريب")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": tr, "roleId": role, "scope": "global", "startDate": day, "reason": "اختبار"})
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'training'`, acc).Scan(&n)
		return n
	}

	// حجوزات وتقييمات الليدر (بلا قيود الحجز)
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var svcID string
	if err := tx.QueryRow(`INSERT INTO services (code, name_ar, category) VALUES ('cam', 'كاميرات', 'cctv') RETURNING id`).Scan(&svcID); err != nil {
		t.Fatal(err)
	}
	booking := func(code string) string {
		var id string
		if err := tx.QueryRow(`INSERT INTO bookings (code, customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES ($1, gen_random_uuid(), gen_random_uuid(), 'done', $2, 'morning', 600, 60, now()) RETURNING id`, code, day).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total) VALUES ($1, $2, 'x', 'تركيب', 1, gen_random_uuid(), 1000)`, id, svcID); err != nil {
			t.Fatal(err)
		}
		return id
	}
	rate := func(subject, b string, stars int, reason, status string, at time.Time) {
		var dec, note any
		if status == "confirmed" || status == "dismissed" {
			dec = owner
		}
		if status == "dismissed" {
			note = "ما يستاهل"
		}
		if _, err := tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, reason, status, created_at, decided_by, decided_at, decision_note) VALUES ($1, $2, 'crew', $3, $4, NULLIF($5, ''), $6, $7, $8, CASE WHEN $8::uuid IS NULL THEN NULL ELSE now() END, $9)`, subject, lead, b, stars, reason, status, at, dec, note); err != nil {
			t.Fatal(err)
		}
	}
	rate(tech, booking("BK-1"), 2, "ما ركّب الكاميرات صح", "confirmed", now.Add(-time.Hour)) // ✓ إلزامي
	rate(tech, booking("BK-2"), 1, "نفس المشكلة", "confirmed", now.Add(-30*time.Minute))     // نفس الموضوع وبعده مفتوح ← ما يتكرر
	rate(tech3, booking("BK-3"), 2, "سبب", "pending", now.Add(-time.Hour))                   // ما انأكد ← لا
	rate(tech3, booking("BK-4"), 2, "سبب", "dismissed", now.Add(-time.Hour))                 // انرفض ← لا
	rate(tech2, booking("BK-5"), 5, "ممتاز بس ما عنده خبرة بالشبكات", "counted", now)        // ✓ كلمة «ما عنده خبرة»
	rate(tech2, booking("BK-6"), 4, "زين", "counted", now)                                   // لا
	rate(tech3, booking("BK-7"), 1, "قديم", "confirmed", now.AddDate(0, 0, -70))             // أقدم من 60 يوم ← لا
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// ── ١.١ الإلزامي ──
	e.Expect(techTok, 404, "GET", "/api/v1/training/needs", nil, "الموظف ما يشوف الماتشينغ")
	if n, err := svc.Generate(ctx); err != nil || n != 2 {
		t.Fatalf("TestRule_1_1_Generate: %d %v", n, err)
	}
	if n, _ := svc.Generate(ctx); n != 0 {
		t.Error("TestRule_1_1_NoRepeat: ولّد مرة ثانية")
	}
	if notes(tr) != 2 {
		t.Errorf("TestRule_1_1_TrainerNotified: %d", notes(tr))
	}
	list := e.Must(trTok, 200, "GET", "/api/v1/training/needs", nil)["list"].([]any)
	var mand string
	for _, x := range list {
		m := x.(map[string]any)
		if m["accountId"] == tech {
			mand = m["id"].(string)
			if m["topic"] != "كاميرات" || m["dueAt"] == nil || m["kind"] != "booking_issue" {
				t.Errorf("TestRule_1_1_Mandatory: %v", m)
			}
		}
	}
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+mand+"/dismiss", map[string]any{"note": "ما يحتاج"}, "TestRule_1_1_MandatoryNotDismissable")

	// ── ١.٢ الاقتراح ──
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs", map[string]any{"accountId": owner, "topic": "الإدارة", "reason": "اقتراح"}, "TestRule_1_2_NotOwner")
	sug := e.Must(trTok, 201, "POST", "/api/v1/training/needs", map[string]any{"accountId": tech2, "topic": "الشبكات", "reason": "اشتغل عليها بلا خبرة"})["id"].(string)
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+sug+"/dismiss", map[string]any{}, "TestRule_1_2_DismissNeedsReason")
	e.Must(trTok, 200, "POST", "/api/v1/training/needs/"+sug+"/dismiss", map[string]any{"note": "انتدرب برا"})

	// ── ٢ التدريب والتقرير ──
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+mand+"/report", map[string]any{"text": "تدرب زين على التركيب", "score": 4}, "TestRule_2_2_StartFirst")
	t0 := notes(tech)
	e.Must(trTok, 200, "POST", "/api/v1/training/needs/"+mand+"/start", nil)
	if notes(tech) != t0+1 {
		t.Error("TestRule_2_1_EmployeeNotified")
	}
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+mand+"/report", map[string]any{"text": "زين", "score": 4}, "TestRule_2_2_ReportText")
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+mand+"/report", map[string]any{"text": "تدرب زين على التركيب", "score": 6}, "TestRule_2_2_Score")
	o0 := notes(owner)
	e.Must(trTok, 200, "POST", "/api/v1/training/needs/"+mand+"/report", map[string]any{"text": "تدرب يومين على تركيب الكاميرات والتوجيه", "score": 4})
	if notes(owner) != o0+1 {
		t.Error("TestRule_2_2_OwnerGetsReport")
	}
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+mand+"/start", nil, "TestRule_2_Final")
	if _, err := e.DB.Exec(`UPDATE training_needs SET report_score = 5 WHERE id = $1`, mand); err == nil {
		t.Error("TestRule_2_Final: المحسوم تعدّل")
	}

	// ── ٣ الموظف يشوف تدريبه بلا ملاحظة الليدر ──
	mine := e.Must(techTok, 200, "GET", "/api/v1/me/training", nil)["list"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["reason"] != nil || mine[0].(map[string]any)["reportScore"] != 4.0 {
		t.Errorf("TestRule_3_Mine: %v", mine)
	}

	// ── ما يدرّب نفسه ──
	self := e.Must(trTok, 201, "POST", "/api/v1/training/needs", map[string]any{"accountId": tr, "topic": "الإسعافات", "reason": "دورة سنوية"})["id"].(string)
	e.Expect(trTok, 400, "POST", "/api/v1/training/needs/"+self+"/start", nil, "TestRule_2_NotSelf")
	e.Expect(trTok, 404, "POST", "/api/v1/training/needs/"+self+"/dismiss", map[string]any{"note": "ما أحتاجه"}, "TestRule_2_NotSelfDismiss")
	for _, x := range e.Must(trTok, 200, "GET", "/api/v1/training/needs", nil)["list"].([]any) {
		if x.(map[string]any)["accountId"] == tr {
			t.Error("TestRule_3_OwnNotInList: تدريبه يطلعله بالماتشينغ (ويا سبب الحاجة)")
		}
	}

	// ── ١.١ المتأخر: مرة وحدة لوحدة التدريب والمالك ──
	if n, _ := svc.Overdue(ctx); n != 0 {
		t.Error("قبل 7 أيام ماكو متأخر")
	}
	now = now.Add(8 * 24 * time.Hour)
	o1 := notes(owner)
	if n, _ := svc.Overdue(ctx); n != 1 || notes(owner) != o1+1 {
		t.Errorf("TestRule_1_1_Overdue: %d", n)
	}
	if n, _ := svc.Overdue(ctx); n != 0 {
		t.Error("TestRule_1_1_OverdueOnce")
	}
	if _, err := e.DB.Exec(`DELETE FROM training_needs`); err == nil {
		t.Error("ماكو حذف")
	}
}
