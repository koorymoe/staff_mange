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

// 🦺 (12-10) سجل الموقع: الفحص المرفوض يفتح عدم مطابقة لحاله، وعدم المطابقة يسكّرها غير اللي فتحها،
// والاستفسار يتسكر بجواب، والنقص الحرج يمنع تسليم الوحدة، والإنذارات توصل للوحة المشروع.
func TestPmSiteLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس موقع', $3, 'ADMIN', 'ACTIVE'), ($2, 'مهندس جودة', $4, 'ADMIN', 'ACTIVE')`,
		a, b, "st_"+a[:6], "st_"+b[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		db.Exec(`UPDATE "PmSiteItem" SET "parentId" = NULL WHERE "projectId" IN `+q, a) //nolint:errcheck
		units := `(SELECT id FROM "PmSaleUnit" WHERE "projectId" IN ` + q + `)`
		sales := `(SELECT id FROM "PmSale" WHERE "unitId" IN ` + units + `)`
		db.Exec(`DELETE FROM "PmSiteItem" WHERE "projectId" IN `+q, a)         //nolint:errcheck
		db.Exec(`DELETE FROM "PmSaleInstallment" WHERE "saleId" IN `+sales, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmSale" WHERE "unitId" IN `+units, a)            //nolint:errcheck
		for _, tb := range []string{"PmSaleUnit", "PmEvent", "PmTask"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1, $2)`, a, b)   //nolint:errcheck
	}()
	s := NewPmService(db)
	s.now = func() time.Time { return time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC) }
	str := func(v string) *string { return &v }

	pid, err := s.CreateProject(a, PmProjectInput{Name: "عمارة تجربة للموقع", Kind: "real_estate", Status: "active", ClientName: "الشركة",
		ContractValue: 500_000_000, StartDate: str("2026-01-01"), EndDate: str("2026-12-31")})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateProject(a, PmProjectInput{Name: "مشروع تجربة ثاني", Kind: "solar", Status: "active", ClientName: "زبون", ContractValue: 1, StartDate: str("2026-01-01"), EndDate: str("2026-12-31")})
	if err != nil {
		t.Fatal(err)
	}
	otherTask, _ := s.AddTask(a, other, PmTaskInput{Code: "X", Name: "غريبة", Weight: 1, PlannedStart: "2026-01-01", PlannedEnd: "2026-02-01"})
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "فحص حديد السقف", TaskID: &otherTask}); err == nil {
		t.Fatal("مرحلة من مشروع ثاني مرت")
	}

	// ═ فحص مرفوض ← عدم مطابقة ═
	insp, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "فحص حديد سقف الطابق الأول", Location: str("الطابق 1"), DueDate: str("2026-04-25")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseSiteItem(a, false, insp, PmSiteCloseInput{}); err == nil {
		t.Fatal("فحص تسكّر بلا نتيجة")
	}
	if _, err := s.CloseSiteItem(a, false, insp, PmSiteCloseInput{Result: str("fail")}); err == nil {
		t.Fatal("رفض بلا سبب مر")
	}
	ncr, err := s.CloseSiteItem(a, false, insp, PmSiteCloseInput{Result: str("fail"), Note: str("تباعد الحديد أكثر من المخطط")})
	if err != nil || ncr == "" {
		t.Fatal("الرفض ما فتح عدم مطابقة", err)
	}
	d, _ := s.Site(pid)
	var n *PmSiteItem
	for i := range d.Items {
		if d.Items[i].ID == ncr {
			n = &d.Items[i]
		}
	}
	if n == nil || n.Code != "NCR-001" || n.ParentCode == nil || *n.ParentCode != "INSP-001" || n.Severity != "high" {
		t.Fatalf("NCR %+v", n)
	}
	x, _ := s.Get(pid)
	found := false
	for _, al := range x.Metrics.Alerts {
		found = found || strings.Contains(al.Text, "عدم مطابقة")
	}
	if !found {
		t.Fatalf("إنذار عدم المطابقة ما وصل: %+v", x.Metrics.Alerts)
	}
	if _, err := s.CloseSiteItem(b, false, ncr, PmSiteCloseInput{}); err == nil {
		t.Fatal("عدم مطابقة تسكّرت بلا إجراء")
	}
	if _, err := s.CloseSiteItem(a, false, ncr, PmSiteCloseInput{Action: str("إعادة تربيط الحديد")}); err == nil {
		t.Fatal("اللي فتح عدم المطابقة سكّرها")
	}
	if _, err := s.CloseSiteItem(b, false, ncr, PmSiteCloseInput{RootCause: str("عامل جديد"), Action: str("إعادة تربيط الحديد وفحص ثاني")}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSiteItem(a, ncr, PmSiteInput{Title: "تعديل"}); err == nil {
		t.Fatal("بند مسكّر تعدّل")
	}

	// ═ استفسار ═
	rfi, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "rfi", Title: "ارتفاع الشبابيك بالمطبخ؟", DueDate: str("2026-04-28")})
	d, _ = s.Site(pid)
	if d.Summary["rfi"]["overdue"] != 1 {
		t.Fatalf("الاستفسار المتأخر ما انحسب %+v", d.Summary["rfi"])
	}
	if _, err := s.CloseSiteItem(a, false, rfi, PmSiteCloseInput{Note: str("تم")}); err == nil {
		t.Fatal("استفسار تسكّر بلا جواب")
	}
	if _, err := s.CloseSiteItem(a, false, rfi, PmSiteCloseInput{Answer: str("110 سم من الأرضية")}); err != nil {
		t.Fatal(err)
	}

	// ═ نقص حرج يمنع التسليم ═
	u, _ := s.AddSaleUnit(a, pid, PmSaleUnitInput{Code: "B-1", Kind: "apartment", BasePrice: 100_000_000})
	sale, err := s.CreateSale(a, u, PmSaleInput{BuyerName: "مشتري تجربة", Price: 100_000_000, SaleDate: "2026-04-01",
		Plan: []PmPlanRow{{Label: "كامل", DueKind: "date", DueDate: str("2026-04-01"), Amount: 100_000_000}}})
	if err != nil {
		t.Fatal(err)
	}
	pl, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "تسريب بالحمام", UnitID: &u, Severity: "critical"})
	if err := s.DeliverSale(a, sale, "2026-05-01", "تسليم"); err == nil {
		t.Fatal("انسلمت وحدة بيها نقص حرج")
	}
	if err := s.CancelSiteItem(a, pl, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.StartSiteItem(a, pl); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseSiteItem(a, false, pl, PmSiteCloseInput{Note: str("تبديل الخلاط والفحص بالماء")}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeliverSale(a, sale, "2026-05-01", "تسليم بلا نواقص"); err != nil {
		t.Fatal(err)
	}

	// ═ سلامة: تسجيل بس، ويطلع إنذار ═
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "hse", Title: "سقالة بلا حاجز بالطابق 3", Severity: "critical"}); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(pid)
	found = false
	for _, al := range x.Metrics.Alerts {
		found = found || (al.Level == "danger" && strings.Contains(al.Text, "سلامة"))
	}
	if !found {
		t.Fatal("إنذار السلامة ما وصل")
	}
	pf, err := s.Portfolio()
	if err != nil || pf.Pulse["hseHigh"] < 1 || pf.Pulse["unitsSold"] < 1 {
		t.Fatalf("نبض الشركة ما حسب السلامة/المبيعات: %v %+v", err, pf.Pulse)
	}
}
