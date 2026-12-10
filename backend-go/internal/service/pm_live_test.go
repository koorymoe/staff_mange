package service

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// 🏗️ (12-10) مشاريع مركز القيادة: دورة كاملة — مشروع، مرحلة، بند، مصروف، دفعة، أمر تغييري، خطر، يومية —
// والقيود: ماكو حذف، الإلغاء بسبب، والي طلب التغيير ما يوافق عليه بنفسه.
func TestPmLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير مشاريع', $3, 'ADMIN', 'ACTIVE'), ($2, 'مهندس موقع', $4, 'TECHNICIAN', 'ACTIVE')`,
		a, b, "pm_"+a[:6], "pm_"+b[:6])
	// تنظيف بـdefer مو t.Cleanup: Cleanup يشتغل بعد defer db.Close() فكان يفشل بصمت ويخلي بقايا
	defer func() {
		for _, tb := range []string{"PmEvent", "PmDailyLog", "PmRisk", "PmChange", "PmBilling", "PmCost", "PmBoqItem", "PmTask"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN (SELECT id FROM "PmProject" WHERE "createdById" = $1)`, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1, $2)`, a, b)   //nolint:errcheck
	}()
	s := NewPmService(db)
	s.now = func() time.Time { return time.Date(2026, 2, 19, 9, 0, 0, 0, time.UTC) }
	str := func(v string) *string { return &v }

	if _, err := s.CreateProject(a, PmProjectInput{Name: "مح", Kind: "solar", Status: "lead", ClientName: "x"}); err == nil {
		t.Fatal("اسم قصير مر")
	}
	if _, err := s.CreateProject(a, PmProjectInput{Name: "منظومة مستشفى", Kind: "solar", Status: "active", ClientName: "دائرة الصحة"}); err == nil {
		t.Fatal("مشروع فعّال بلا تواريخ مر")
	}
	pid, err := s.CreateProject(a, PmProjectInput{Name: "منظومة مستشفى الحسين", Kind: "solar", Status: "active", ClientName: "دائرة صحة كربلاء", ManagerID: &b,
		ContractValue: 120_000_000, RetentionPct: 5, StartDate: str("2026-01-01"), EndDate: str("2026-04-10")})
	if err != nil {
		t.Fatal(err)
	}
	tid, err := s.AddTask(a, pid, PmTaskInput{Code: "1", Name: "التوريد والتركيب", Weight: 1, PlannedStart: "2026-01-01", PlannedEnd: "2026-04-10", Progress: 40, OwnerID: &b})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(a, tid, PmTaskInput{Code: "1", Name: "التوريد والتركيب", Weight: 1, PlannedStart: "2026-01-01", PlannedEnd: "2026-04-10", Progress: 100}); err == nil {
		t.Fatal("100% بلا تاريخ نهاية فعلي مر")
	}
	bid, err := s.AddBoq(a, pid, PmBoqInput{Code: "A1", Description: "ألواح 600 واط", Unit: "عدد", Qty: 100, UnitCost: 1_000_000, UnitPrice: 1_200_000, DoneQty: 40})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBoq(a, pid, PmBoqInput{Code: "A1", Description: "مكرر", Unit: "عدد", Qty: 1}); err == nil {
		t.Fatal("رقم بند مكرر مر")
	}
	cid, err := s.AddCost(a, pid, PmCostInput{SpentOn: "2026-02-01", Category: "material", Description: "دفعة ألواح", Amount: 50_000_000, BoqItemID: &bid})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCost(a, pid, PmCostInput{SpentOn: "2026-03-01", Category: "material", Description: "مستقبل", Amount: 5}); err == nil {
		t.Fatal("مصروف بالمستقبل مر")
	}
	bill, err := s.AddBilling(a, pid, PmBillingInput{Title: "مقدمة", Kind: "advance", Amount: 30_000_000, DueDate: str("2026-01-15")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.StepBilling(a, bill, PmBillingStep{Action: "pay", PaidAmount: 1}); err == nil {
		t.Fatal("استلام قبل الفوترة مر")
	}
	if err := s.StepBilling(a, bill, PmBillingStep{Action: "invoice"}); err != nil {
		t.Fatal(err)
	}
	if err := s.StepBilling(a, bill, PmBillingStep{Action: "pay", PaidAmount: 30_000_001}); err == nil {
		t.Fatal("استلام أكثر من الدفعة مر")
	}
	if err := s.StepBilling(a, bill, PmBillingStep{Action: "pay", PaidAmount: 30_000_000}); err != nil {
		t.Fatal(err)
	}
	co, err := s.AddChange(a, pid, PmChangeInput{Title: "ألواح إضافية", Reason: "طلب الزبون", Amount: 10_000_000, Days: 10})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DecideChange(a, "ADMIN", false, co, "approved", ""); err == nil {
		t.Fatal("الطالب وافق لنفسه")
	}
	if err := s.DecideChange(b, "TECHNICIAN", false, co, "approved", "تمام"); err != nil {
		t.Fatal(err)
	}
	rid, err := s.AddRisk(a, pid, PmRiskInput{Kind: "risk", Title: "تأخر الشحنة", Probability: 4, Impact: 4})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLog(a, pid, PmLogInput{LogDate: "2026-02-18", Workers: 6, Summary: "تركيب 20 لوح"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLog(a, pid, PmLogInput{LogDate: "2026-02-18", Workers: 7, Summary: "تعديل نفس اليوم"}); err != nil {
		t.Fatal(err)
	}

	d, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	m := d.Metrics
	if m.EV != 40_000_000 || m.AC != 50_000_000 || *m.CPI != 0.8 || m.RevisedContract != 130_000_000 || m.Collected != 30_000_000 || m.HighRisks != 1 || m.Health != "red" {
		t.Fatalf("المؤشرات %+v", m)
	}
	if len(d.Logs) != 1 || d.Logs[0].Workers != 7 || d.Boq[0].Spent != 50_000_000 || d.Project.ManagerName == nil || len(d.Events) < 8 {
		t.Fatalf("التفاصيل logs=%d spent=%v events=%d", len(d.Logs), d.Boq[0].Spent, len(d.Events))
	}

	// الإلغاء بسبب، ومصروف ملغى ما ينحسب
	if err := s.VoidCost(a, cid, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidCost(a, cid, "انكتب مرتين"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseRisk(a, rid, "وصلت"); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Get(pid)
	if d.Metrics.AC != 0 || d.Metrics.HighRisks != 0 {
		t.Fatalf("بعد الإلغاء %+v", d.Metrics)
	}
	pf, err := s.Portfolio()
	if err != nil || pf.Totals["live"] < 1 {
		t.Fatalf("المحفظة %v %+v", err, pf)
	}
	if err := s.ArchiveProject(a, pid, "تجربة"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(pid); !errors.Is(err, ErrPmNotFound) {
		t.Fatal("المؤرشف بعده يبين")
	}
	if _, err := s.AddTask(a, pid, PmTaskInput{Code: "2", Name: "بعد الأرشفة", Weight: 1, PlannedStart: "2026-01-01", PlannedEnd: "2026-01-02"}); !errors.Is(err, ErrPmNotFound) {
		t.Fatal("كتابة على مؤرشف مرت")
	}
}
