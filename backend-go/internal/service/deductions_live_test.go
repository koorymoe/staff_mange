package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// دازاي 12-12: قواعد الخصم المرتّب — مطفية لحد التفعيل، بلا أثر رجعي، بدليل وموافقة واعتراض وسقف.
func TestDeductionsLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`ALTER TABLE "Deduction" DISABLE TRIGGER deduction_guard`)
		db.Exec(`ALTER TABLE "DeductionRule" DISABLE TRIGGER deduction_rule_guard`)
		db.Exec(`DELETE FROM "Deduction" WHERE "ruleId" IN (SELECT id FROM "DeductionRule" WHERE title LIKE 'ded7 %')`)
		db.Exec(`DELETE FROM "DeductionRule" WHERE title LIKE 'ded7 %'`)
		db.Exec(`ALTER TABLE "Deduction" ENABLE TRIGGER deduction_guard`)
		db.Exec(`ALTER TABLE "DeductionRule" ENABLE TRIGGER deduction_rule_guard`)
		db.Exec(`DELETE FROM "QualityFollowUp" WHERE id LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "KpiEvaluation" WHERE "employeeId" LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "OrgUnit" WHERE id LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "OrgDivision" WHERE id LIKE 'ded7_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ded7_%'`)
	}
	cleanup()
	var saved DeductionSettings
	hadSettings := db.Get(&saved, `SELECT "monthlyCapPct", "monthlyCapIQD", "objectionDays" FROM "DeductionSettings" WHERE id = 1`) == nil
	t.Cleanup(func() {
		cleanup()
		if hadSettings {
			db.Exec(`UPDATE "DeductionSettings" SET "monthlyCapPct" = $1, "monthlyCapIQD" = $2, "objectionDays" = $3 WHERE id = 1`, saved.MonthlyCapPct, saved.MonthlyCapIQD, saved.ObjectionDays)
		}
		db.Close()
	})

	for _, e := range []struct {
		id, role string
		salary   any
	}{
		{"ded7_owner", "OWNER", nil}, {"ded7_mon", "MONITOR", nil}, {"ded7_tech", "TECHNICIAN", nil},
		{"ded7_paid", "TECHNICIAN", 1000000}, {"ded7_admin", "ADMIN", nil}, {"ded7_head", "SALES", nil},
		{"ded7_other", "SALES", nil}, {"ded7_mem", "SALES", nil},
	} {
		db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, salary) VALUES ($1, $1, $1, 'x', $2, 'ACTIVE', $3)`, e.id, e.role, e.salary)
	}
	db.MustExec(`INSERT INTO "OrgDivision" (id, name) VALUES ('ded7_div', 'ded7 إدارة')`)
	db.MustExec(`INSERT INTO "OrgUnit" (id, "divisionId", name) VALUES ('ded7_u', 'ded7_div', 'ded7 وحدة')`)
	db.MustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", "unitId", position) VALUES ('ded7_head', 'ded7_div', 'ded7_u', 'DIRECTOR'), ('ded7_mem', 'ded7_div', 'ded7_u', 'MEMBER')`)

	s := NewDeductionService(db, repository.NewNotificationRepository(db))
	owner := DeductionActor{ID: "ded7_owner", IsOwner: true}
	mon := DeductionActor{ID: "ded7_mon", IsMonitor: true}
	other := DeductionActor{ID: "ded7_other"}
	if err := s.SaveSettings("ded7_owner", DeductionSettings{MonthlyCapPct: 10, MonthlyCapIQD: 30000, ObjectionDays: 7}); err != nil {
		t.Fatal(err)
	}
	mine := func(st string) []Deduction {
		t.Helper()
		all, err := s.List(owner, st, "")
		if err != nil {
			t.Fatal(err)
		}
		out := []Deduction{}
		for _, d := range all {
			if strings.HasPrefix(d.RuleTitle, "ded7 ") {
				out = append(out, d)
			}
		}
		return out
	}
	byEmp := func(emp, rule string) *Deduction {
		for _, d := range mine("") {
			if d.EmployeeID == emp && d.RuleID == rule {
				x := d
				return &x
			}
		}
		return nil
	}
	three := 3

	// ١) القاعدة تبدأ مطفأة، والمطفأة ما تكشف شي، واليدوي عليها ممنوع.
	kpi, err := s.CreateRule("ded7_owner", DeductionRuleInput{Title: "ded7 KPI", Trigger: DeductionTriggerKPI, Threshold: &three, AmountKind: "fixed", Amount: 25000, Approver: "monitor"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRule("ded7_owner", DeductionRuleInput{Title: "ded7 بلا حد", Trigger: DeductionTriggerKPI, AmountKind: "fixed", Amount: 1000, Approver: "monitor"}); err == nil {
		t.Error("١ قاعدة شهرية بلا حد")
	}
	db.MustExec(`INSERT INTO "KpiEvaluation" (id, "employeeId", "evaluatorId", points, reason, "deductionAmount", "createdAt")
		VALUES ('ded7_k0', 'ded7_tech', 'ded7_mon', -5, 'قبل التفعيل', 50000, now() - interval '1 minute')`)
	if _, err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if n := len(mine("")); n != 0 {
		t.Fatalf("١ قاعدة مطفأة سجّلت %d خصم", n)
	}
	manual, _ := s.CreateRule("ded7_owner", DeductionRuleInput{Title: "ded7 يدوي", Trigger: DeductionTriggerManual, AmountKind: "fixed", Amount: 20000, Approver: "monitor"})
	ev := []DeductionEvidence{{Label: "رقم الحجز", Value: "B-1"}}
	if _, err := s.CreateManual(mon, manual, "ded7_tech", "كسر جهاز الزبون أثناء التركيب", ev); err == nil {
		t.Error("١ يدوي على قاعدة مطفأة")
	}

	// ٢) التفعيل ما يحسب الي فات: −5 قبل التفعيل ما تنحسب، و−2 −2 بعده = ٤ ≥ ٣.
	if err := s.SetRuleActive(kpi, true); err != nil {
		t.Fatal(err)
	}
	s.SetRuleActive(manual, true)
	time.Sleep(20 * time.Millisecond)
	db.MustExec(`INSERT INTO "KpiEvaluation" (id, "employeeId", "evaluatorId", points, reason, "deductionAmount") VALUES
		('ded7_k1', 'ded7_tech', 'ded7_mon', -2, 'تأخر بالاستجابة', 20000),
		('ded7_k2', 'ded7_tech', 'ded7_mon', -2, 'ترك العدد بالموقع', 20000),
		('ded7_k3', 'ded7_paid', 'ded7_mon', -2, 'نقطتين بس', 20000),
		('ded7_k4', 'ded7_admin', 'ded7_mon', -8, 'المدير ما ينخصم', 80000)`)
	res, err := s.Run()
	if err != nil {
		t.Fatal(err)
	}
	d := byEmp("ded7_tech", kpi)
	if d == nil || d.Amount != 25000 || d.Status != "pending" || !strings.Contains(d.Reason, "4 نقطة") || strings.Count(string(d.EvidenceRaw), "خصم KPI") != 2 {
		t.Fatalf("٢ خصم الـKPI: %+v", d)
	}
	if byEmp("ded7_paid", kpi) != nil || byEmp("ded7_admin", kpi) != nil {
		t.Error("٢ تحت الحد أو مدير انخصم")
	}
	if !strings.Contains(strings.Join(res.Skipped, "|"), "المدير والمالك") {
		t.Errorf("٢ المدير ينذكر بالتخطي: %v", res.Skipped)
	}
	s.Run()
	if n := len(mine("")); n != 1 {
		t.Errorf("٢ الكشف الثاني كرّر: %d", n)
	}

	// ٣) السقف: بلا راتب = ٣٠ ألف؛ ٢٥ موجود فاليدوي (٢٠) ينقص لـ٥ آلاف، والثالث يوقف.
	if _, err := s.CreateManual(mon, manual, "ded7_tech", "قصير", ev); err == nil {
		t.Error("٣ سبب قصير")
	}
	if _, err := s.CreateManual(mon, manual, "ded7_tech", "كسر جهاز الزبون أثناء التركيب", nil); err == nil {
		t.Error("٣ يدوي بلا دليل")
	}
	if _, err := s.CreateManual(other, manual, "ded7_tech", "كسر جهاز الزبون أثناء التركيب", ev); err == nil {
		t.Error("٣ غير المراقب يسجّل يدوي")
	}
	m1, err := s.CreateManual(mon, manual, "ded7_tech", "كسر جهاز الزبون أثناء التركيب", ev)
	if err != nil {
		t.Fatal(err)
	}
	var amt int64
	var reason string
	db.QueryRow(`SELECT amount, reason FROM "Deduction" WHERE id = $1`, m1).Scan(&amt, &reason)
	if amt != 5000 || !strings.Contains(reason, "السقف") {
		t.Errorf("٣ القص للسقف: %d %q", amt, reason)
	}
	if _, err := s.CreateManual(mon, manual, "ded7_tech", "كسر جهاز ثاني أثناء التركيب", ev); err == nil || !strings.Contains(err.Error(), "السقف") {
		t.Errorf("٣ بعد السقف: %v", err)
	}
	// نسبة من الراتب: ٢٪ من مليون = ٢٠ ألف؛ وبلا راتب ما تنحسب.
	pct, _ := s.CreateRule("ded7_owner", DeductionRuleInput{Title: "ded7 نسبة", Trigger: DeductionTriggerManual, AmountKind: "salary_pct", Amount: 2, Approver: "chain"})
	s.SetRuleActive(pct, true)
	if id, err := s.CreateManual(mon, pct, "ded7_paid", "ترك السيارة مفتوحة بالموقع", ev); err != nil {
		t.Fatal(err)
	} else {
		db.QueryRow(`SELECT amount FROM "Deduction" WHERE id = $1`, id).Scan(&amt)
		if amt != 20000 {
			t.Errorf("٣ النسبة: %d", amt)
		}
	}
	if _, err := s.CreateManual(mon, pct, "ded7_other", "ترك السيارة مفتوحة بالموقع", ev); err == nil {
		t.Error("٣ نسبة بلا راتب")
	}

	// ٤) الموافقة: غير المراقب لا، وصاحب الخصم لا، والرفض يحتاج سبب؛ وموافقة المراقب تبلّغ الموظف.
	if err := s.Decide(other, d.ID, true, ""); err != ErrDeductionNotYours {
		t.Errorf("٤ غير المراقب: %v", err)
	}
	if err := s.Decide(DeductionActor{ID: "ded7_tech", IsMonitor: true}, d.ID, true, ""); err != ErrDeductionNotYours {
		t.Errorf("٤ صاحب الخصم: %v", err)
	}
	if err := s.Decide(mon, m1, false, "لا"); err == nil {
		t.Error("٤ رفض بلا سبب")
	}
	if err := s.Decide(mon, m1, false, "الجهاز كان عاطلاً قبل التركيب"); err != nil {
		t.Fatal(err)
	}
	if mineList, _ := s.Mine("ded7_tech"); len(mineList) != 0 {
		t.Errorf("٤ الموظف يشوف قبل الموافقة: %d", len(mineList))
	}
	if err := s.Decide(mon, d.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "Notification" WHERE "employeeId" = 'ded7_tech' AND type = 'DEDUCTION_NOTICE' AND message LIKE '%7 أيام%'`)
	if n != 1 {
		t.Errorf("٤ تبليغ الموظف: %d", n)
	}
	if ml, _ := s.Mine("ded7_tech"); len(ml) != 1 || ml[0].Status != "notified" || ml[0].ObjectionUntil == nil {
		t.Errorf("٤ خصوماتي: %+v", ml)
	}
	// سلسلة الهيكل: رئيس الوحدة يقرر على خصم عضوها، والمراقب لا (إذا القاعدة «chain»).
	db.MustExec(`UPDATE "Employee" SET salary = 1000000 WHERE id = 'ded7_mem'`)
	chainID, err := s.CreateManual(mon, pct, "ded7_mem", "ترك السيارة مفتوحة بالموقع", ev)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(mon, chainID, true, ""); err != ErrDeductionNotYours {
		t.Errorf("٤ المراقب على قاعدة السلسلة: %v", err)
	}
	if lst, _ := s.List(DeductionActor{ID: "ded7_head"}, "pending", ""); len(lst) != 1 || !lst[0].CanDecide {
		t.Errorf("٤ رئيس الوحدة يشوف خصم عضوه بس: %d", len(lst))
	}
	if err := s.Decide(DeductionActor{ID: "ded7_head"}, chainID, true, "ثابت"); err != nil {
		t.Fatal(err)
	}

	// ٥) الاعتراض: غير صاحبه لا، والقصير لا؛ والمالك يحسم بملاحظة (قبول = إلغاء).
	if err := s.Object("ded7_other", d.ID, "اعتراض من غير صاحبه هنا"); err != ErrDeductionNotFound {
		t.Errorf("٥ غير صاحبه: %v", err)
	}
	if err := s.Object("ded7_tech", d.ID, "لا"); err == nil {
		t.Error("٥ اعتراض قصير")
	}
	if err := s.Object("ded7_tech", d.ID, "النقاط انخصمت بسبب عطل السيارة مو تقصيري"); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideObjection(mon, d.ID, true, "تمام"); err != ErrDeductionNotYours {
		t.Errorf("٥ المراقب يحسم الاعتراض: %v", err)
	}
	if err := s.DecideObjection(owner, d.ID, true, ""); err == nil {
		t.Error("٥ حسم بلا ملاحظة")
	}
	if err := s.DecideObjection(owner, d.ID, true, "ثبت عطل السيارة بسجل الأسطول"); err != nil {
		t.Fatal(err)
	}
	if x := byEmp("ded7_tech", kpi); x.Status != "cancelled" {
		t.Errorf("٥ قبول الاعتراض = إلغاء: %s", x.Status)
	}

	// ٦) بلا اعتراض لحد ما تخلص المدة = نهائي؛ والنهائي ما يتغيّر.
	db.MustExec(`UPDATE "Deduction" SET "objectionUntil" = now() - interval '1 second' WHERE id = $1`, chainID)
	if s.Finalize() < 1 {
		t.Error("٦ التثبيت")
	}
	if err := s.Object("ded7_mem", chainID, "متأخر عن المدة بس أريد أعترض"); err == nil {
		t.Error("٦ اعتراض على النهائي")
	}
	if _, err := db.Exec(`UPDATE "Deduction" SET status = 'cancelled', "decisionNote" = 'xxx' WHERE id = $1`, chainID); err == nil {
		t.Error("٦ النهائي تغيّر")
	}
	if _, err := db.Exec(`DELETE FROM "Deduction" WHERE id = $1`, chainID); err == nil {
		t.Error("٦ حذف خصم")
	}
	var openID string
	db.Get(&openID, `SELECT d.id FROM "Deduction" d JOIN "DeductionRule" r ON r.id = d."ruleId" WHERE r.title LIKE 'ded7 %' AND d.status = 'pending' LIMIT 1`)
	if openID != "" {
		if _, err := db.Exec(`UPDATE "Deduction" SET amount = 1 WHERE id = $1`, openID); err == nil {
			t.Error("٦ المبلغ تعدّل")
		}
		if _, err := db.Exec(`UPDATE "Deduction" SET status = 'final' WHERE id = $1`, openID); err == nil {
			t.Error("٦ قفز من الانتظار للنهائي")
		}
	}
	if _, err := db.Exec(`DELETE FROM "DeductionRule" WHERE id = $1`, kpi); err == nil {
		t.Error("٦ حذف قاعدة")
	}
	if err := s.UpdateRule(kpi, DeductionRuleInput{Title: "ded7 KPI", Trigger: DeductionTriggerDiscipline, Threshold: &three, AmountKind: "fixed", Amount: 1000, Approver: "monitor"}); err == nil {
		t.Error("٦ تبديل سبب قاعدة عليها خصومات")
	}

	// ٧) شكوى ثابتة: خصم لكل شكوى بعد التفعيل، والملغي خصمها ما تنحسب.
	comp, _ := s.CreateRule("ded7_owner", DeductionRuleInput{Title: "ded7 شكوى", Trigger: DeductionTriggerComplaint, AmountKind: "fixed", Amount: 10000, Approver: "owner"})
	s.SetRuleActive(comp, true)
	time.Sleep(20 * time.Millisecond)
	db.MustExec(`INSERT INTO "Customer" (id, "customerCode", name, phone, "createdAt") VALUES ('ded7_cu', 990771, 'ded7', '07700000771', now())`)
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", status) VALUES ('ded7_b', 'DED7-B', 'ded7_cu', 'COMPLETED'), ('ded7_b2', 'DED7-B2', 'ded7_cu', 'COMPLETED')`)
	db.MustExec(`INSERT INTO "KpiEvaluation" (id, "employeeId", "evaluatorId", points, reason, "deductionAmount", cancelled) VALUES
		('ded7_kq1', 'ded7_other', 'ded7_mon', -1, 'شكوى', 10000, false), ('ded7_kq2', 'ded7_other', 'ded7_mon', -1, 'شكوى ملغية', 10000, true)`)
	db.MustExec(`INSERT INTO "QualityFollowUp" (id, "bookingId", "customerId", "penalizedEmployeeId", "kpiEvaluationId", "inspectedAt", "inspectionNotes") VALUES
		('ded7_q1', 'ded7_b', 'ded7_cu', 'ded7_other', 'ded7_kq1', now(), 'تسريب ماء بعد التركيب'),
		('ded7_q2', 'ded7_b2', 'ded7_cu', 'ded7_other', 'ded7_kq2', now(), 'ملغية')`)
	s.Run()
	cd := byEmp("ded7_other", comp)
	if cd == nil || !strings.Contains(string(cd.EvidenceRaw), "DED7-B") || !strings.Contains(string(cd.EvidenceRaw), "تسريب") {
		t.Fatalf("٧ خصم الشكوى بدليلها: %+v", cd)
	}
	cnt := 0
	for _, x := range mine("") {
		if x.RuleID == comp {
			cnt++
		}
	}
	if cnt != 1 {
		t.Errorf("٧ الشكوى الملغي خصمها انحسبت: %d", cnt)
	}
	if err := s.Decide(mon, cd.ID, true, ""); err != ErrDeductionNotYours {
		t.Errorf("٧ قاعدة المالك — المراقب ما يقرر: %v", err)
	}
	if err := s.Cancel(owner, cd.ID, "تجربة إلغاء"); err != nil {
		t.Fatal(err)
	}

	// ٨) كشف الشهر: النهائي والمفتوح لكل موظف.
	sheet, err := s.Sheet(deductionMonth(time.Now()).Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range sheet {
		if r.EmployeeID == "ded7_mem" && r.Final != 20000 {
			t.Errorf("٨ الكشف: %+v", r)
		}
	}
}
