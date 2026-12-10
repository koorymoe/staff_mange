package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// 🏢 (12-10) إدارة عقارات الغير: عقار ← وحدة ← عقد بأقساط تتولد ← تحصيل ← مصروف ← كشف المالك وتسليمه،
// ووحدة ما بيها إلا عقد فعّال واحد، والدفعة ما تزيد، والتسليم ما يزيد على الرصيد، والإنهاء يلغي الأقساط الجاية.
func TestReLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a := uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير أملاك', $2, 'ADMIN', 'ACTIVE')`, a, "re_"+a[:6])
	// تنظيف بـdefer مو t.Cleanup: Cleanup يشتغل بعد defer db.Close() فكان يفشل بصمت ويخلي بقايا
	defer func() {
		q := `(SELECT id FROM "ReProperty" WHERE "createdById" = $1)`
		db.Exec(`DELETE FROM "ReTicket" WHERE "propertyId" IN `+q, a)  //nolint:errcheck
		db.Exec(`DELETE FROM "RePayment" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "ReCharge" WHERE "createdById" = $1`, a)  //nolint:errcheck
		db.Exec(`DELETE FROM "ReLease" WHERE "createdById" = $1`, a)   //nolint:errcheck
		for _, tb := range []string{"ReExpense", "RePayout", "ReEvent", "ReUnit"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "propertyId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "ReProperty" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)              //nolint:errcheck
	}()
	s := NewReService(db)
	s.now = func() time.Time { return time.Date(2026, 3, 20, 9, 0, 0, 0, time.UTC) }

	pid, err := s.CreateProperty(a, RePropertyInput{Name: "عمارة تجربة", Kind: "residential", OwnerName: "مالك تجربة", MgmtFeePct: 10})
	if err != nil {
		t.Fatal(err)
	}
	u1, err := s.AddUnit(a, pid, ReUnitInput{Code: "A1", Kind: "apartment", AskingRent: 600_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddUnit(a, pid, ReUnitInput{Code: "A1", Kind: "shop"}); err == nil {
		t.Fatal("رقم وحدة مكرر مر")
	}
	if _, err := s.AddUnit(a, pid, ReUnitInput{Code: "A2", Kind: "apartment"}); err != nil {
		t.Fatal(err)
	}
	l1, err := s.AddLease(a, u1, ReLeaseInput{TenantName: "مستأجر تجربة", StartDate: "2026-01-01", EndDate: "2026-12-31", MonthlyRent: 500_000, CycleMonths: 3, Deposit: 500_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLease(a, u1, ReLeaseInput{TenantName: "ثاني", StartDate: "2026-02-01", EndDate: "2026-12-31", MonthlyRent: 1, CycleMonths: 1}); err == nil {
		t.Fatal("عقد ثاني فعّال على نفس الوحدة مر")
	}
	d, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	var rents, dep []ReCharge
	for _, c := range d.Charges {
		if c.Kind == "rent" {
			rents = append(rents, c)
		} else if c.Kind == "deposit" {
			dep = append(dep, c)
		}
	}
	if len(rents) != 4 || rents[0].Amount != 1_500_000 || len(dep) != 1 {
		t.Fatalf("الأقساط %d %+v", len(rents), rents)
	}
	// متأخر: قسط كانون الثاني (1.5م) + التأمين (0.5م) — نيسان بعده
	if d.Property.Overdue != 2_000_000 || d.Property.Occupied != 1 || d.Property.Units != 2 {
		t.Fatalf("prop %+v", d.Property)
	}
	if _, err := s.PayCharge(a, rents[0].ID, RePayInput{Amount: 1_600_000, PaidOn: "2026-01-05"}); err == nil {
		t.Fatal("دفعة أكثر من المطالبة مرت")
	}
	if _, err := s.PayCharge(a, rents[0].ID, RePayInput{Amount: 1_000, PaidOn: "2026-05-01"}); err == nil {
		t.Fatal("دفعة بالمستقبل مرت")
	}
	if _, err := s.PayCharge(a, rents[0].ID, RePayInput{Amount: 1_500_000, PaidOn: "2026-01-05"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayCharge(a, dep[0].ID, RePayInput{Amount: 500_000, PaidOn: "2026-01-05"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddExpense(a, pid, ReExpenseInput{SpentOn: "2026-01-20", Category: "maintenance", Description: "تصليح مضخة", Amount: 100_000, ChargeTo: "owner"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddExpense(a, pid, ReExpenseInput{SpentOn: "2026-01-21", Category: "cleaning", Description: "تنظيف", Amount: 50_000, ChargeTo: "company"}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Statement(pid, "2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	// المحصّل 1.5م (التأمين مو دخل المالك) − أتعاب 10% (150 ألف) − مصروف المالك 100 ألف = 1.25م
	if st.Collected != 1_500_000 || st.Fee != 150_000 || st.OwnerExpenses != 100_000 || st.Net != 1_250_000 || st.Balance != 1_250_000 {
		t.Fatalf("كشف %+v", st)
	}
	if _, err := s.AddPayout(a, pid, RePayInput{Amount: 1_300_000, PaidOn: "2026-02-01"}); err == nil {
		t.Fatal("تسليم أكثر من الرصيد مر")
	}
	if _, err := s.AddPayout(a, pid, RePayInput{Amount: 1_000_000, PaidOn: "2026-02-01", Method: "transfer"}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.Statement(pid, "2026-02-01", "2026-02-28")
	if st.PaidOut != 1_000_000 || st.Balance != 250_000 {
		t.Fatalf("كشف شباط %+v", st)
	}
	// إنهاء العقد بنهاية حزيران: الأقساط اللي تبدي بعده تنلغى (تموز وتشرين الأول)
	if err := s.EndLease(a, l1, ReLeaseEnd{EndedOn: "2026-06-30", Note: "المستأجر طلع", DepositRefunded: 600_000}); err == nil {
		t.Fatal("ترجيع تأمين أكثر من المستلم مر")
	}
	if err := s.EndLease(a, l1, ReLeaseEnd{EndedOn: "2026-06-30", Note: "المستأجر طلع", DepositRefunded: 500_000}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Get(pid)
	live := 0
	for _, c := range d.Charges {
		if c.Kind == "rent" && c.VoidedAt == nil {
			live++
		}
	}
	if live != 2 || d.Property.Occupied != 0 {
		t.Fatalf("بعد الإنهاء: أقساط %d مشغول %d", live, d.Property.Occupied)
	}
	if _, err := s.AddLease(a, u1, ReLeaseInput{TenantName: "مستأجر جديد", StartDate: "2026-07-01", EndDate: "2027-06-30", MonthlyRent: 550_000, CycleMonths: 12}); err != nil {
		t.Fatal(err)
	}
	ov, err := s.Overview()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range ov.Properties {
		if p.ID == pid && p.OwnerOwed == 250_000 && p.Occupied == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("overview %+v", ov.Properties)
	}
	// ═ طلبات الصيانة ═
	sp := func(v string) *string { return &v }
	if _, err := s.AddTicket(a, pid, ReTicketInput{Title: "x"}); err == nil {
		t.Fatal("تذكرة بلا وصف مرت")
	}
	tk, err := s.AddTicket(a, pid, ReTicketInput{UnitID: &u1, Title: "تسريب ماء بالمطبخ", Priority: "urgent", ReportedBy: sp("المستأجر")})
	if err != nil {
		t.Fatal(err)
	}
	ov, _ = s.Overview()
	urgent := false
	for _, al := range ov.Alerts {
		urgent = urgent || (al.PropertyID == pid && al.Level == "danger" && strings.Contains(al.Text, "صيانة"))
	}
	if !urgent {
		t.Fatalf("إنذار الصيانة المستعجلة ما طلع %+v", ov.Alerts)
	}
	if err := s.CloseTicket(a, tk, ReTicketClose{Note: "تبديل الحنفية", Cost: 75_000}); err == nil {
		t.Fatal("كلفة بلا جهة مرت")
	}
	if err := s.StartTicket(a, tk, sp("فني تجربة")); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseTicket(a, tk, ReTicketClose{Note: "تبديل الحنفية", Cost: 75_000, ChargeTo: sp("tenant")}); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelTicket(a, tk, "تجربة"); err == nil {
		t.Fatal("إلغاء تذكرة مسكّرة مر")
	}
	tk2, _ := s.AddTicket(a, pid, ReTicketInput{Title: "صبغ الدرج"})
	if err := s.CloseTicket(a, tk2, ReTicketClose{Note: "انصبغ", Cost: 200_000, ChargeTo: sp("tenant")}); err == nil {
		t.Fatal("كلفة على مستأجر بلا عقد مرت")
	}
	if err := s.CloseTicket(a, tk2, ReTicketClose{Note: "انصبغ", Cost: 200_000, ChargeTo: sp("owner"), Vendor: sp("صباغ تجربة")}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Get(pid)
	svc, exp := 0.0, 0.0
	for _, c := range d.Charges {
		if c.Kind == "service" && c.VoidedAt == nil && strings.Contains(*c.Note, "TKT-001") {
			svc += c.Amount
		}
	}
	for _, e := range d.Expenses {
		if e.VoidedAt == nil && strings.Contains(e.Description, "TKT-002") {
			exp += e.Amount
		}
	}
	if svc != 75_000 || exp != 200_000 || len(d.Tickets) != 2 || d.Tickets[0].Status != "done" {
		t.Fatalf("الصيانة: مطالبة %v مصروف %v تذاكر %+v", svc, exp, d.Tickets)
	}
	// طلب عادي منسي أكثر من أسبوع = إنذار أحمر
	tk3, _ := s.AddTicket(a, pid, ReTicketInput{Title: "تنظيف الخزانات"})
	if _, err := s.db.Exec(`UPDATE "ReTicket" SET "createdAt" = now() - interval '9 days' WHERE id = $1`, tk3); err != nil {
		t.Fatal(err)
	}
	ov, _ = s.Overview()
	stale := false
	for _, al := range ov.Alerts {
		stale = stale || (al.PropertyID == pid && al.Level == "danger" && strings.Contains(al.Text, "أكثر من 7 أيام"))
	}
	if !stale {
		t.Fatalf("إنذار الطلب المنسي ما طلع %+v", ov.Alerts)
	}
	if err := s.CancelTicket(a, tk3, "تجربة"); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveProperty(a, pid, "تجربة"); err == nil {
		t.Fatal("أرشفة عقار بيه عقد شغّال مرت")
	}
}
