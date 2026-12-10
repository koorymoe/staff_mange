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

// 🛡 (12-11) التسليم وفترة الضمان: ما ينسلّم وعليه نقص حرج، النقص بعد التسليم = عيب ضمان،
// ما يتسكّر وعليه عيب مفتوح، والوحدة المستلمة إلها ضمانها، وتنبيهات نهاية الفترة والمحتجز.
func TestPmDlpLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس تسليم', $2, 'ADMIN', 'ACTIVE')`, a, "dl_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		units := `(SELECT id FROM "PmSaleUnit" WHERE "projectId" IN ` + q + `)`
		sales := `(SELECT id FROM "PmSale" WHERE "unitId" IN ` + units + `)`
		db.Exec(`DELETE FROM "PmSiteItem" WHERE "projectId" IN `+q, a)         //nolint:errcheck
		db.Exec(`DELETE FROM "PmSaleInstallment" WHERE "saleId" IN `+sales, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmSale" WHERE "unitId" IN `+units, a)            //nolint:errcheck
		for _, tb := range []string{"PmSaleUnit", "PmEvent", "PmTask"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	at := func(d string) {
		tm, _ := time.Parse("2006-01-02", d)
		s.now = func() time.Time { return tm.Add(9 * time.Hour) }
	}
	at("2026-05-01")
	str := func(v string) *string { return &v }
	alert := func(pid, level, text string) bool {
		x, err := s.Get(pid)
		if err != nil {
			t.Fatal(err)
		}
		for _, al := range x.Metrics.Alerts {
			if al.Level == level && strings.Contains(al.Text, text) {
				return true
			}
		}
		return false
	}

	in := PmProjectInput{Name: "فيلا تجربة للتسليم", Kind: "construction", Status: "active", ClientName: "زبون تجربة",
		ContractValue: 300_000_000, RetentionPct: 5, StartDate: str("2025-06-01"), EndDate: str("2026-04-30")}
	pid, err := s.CreateProject(a, in)
	if err != nil {
		t.Fatal(err)
	}

	// ═ التسليم ═
	crit, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "شق بجدار الصالة", Severity: "critical"})
	if err := s.HandoverProject(a, pid, PmHandoverInput{Date: "2026-04-15", DlpMonths: 12}); err == nil || !strings.Contains(err.Error(), "نقص حرج") {
		t.Fatal("انسلّم وعليه نقص حرج", err)
	}
	if err := s.CancelSiteItem(a, crit, "انعالج قبل الكشف"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []PmHandoverInput{{Date: "2026-06-01", DlpMonths: 12}, {Date: "2026-04-15", DlpMonths: 61}, {Date: "2025-01-01", DlpMonths: 12}, {DlpMonths: 12}} {
		if err := s.HandoverProject(a, pid, bad); err == nil {
			t.Fatalf("تسليم غلط مر %+v", bad)
		}
	}
	if err := s.HandoverProject(a, pid, PmHandoverInput{Date: "2026-04-15", DlpMonths: 12, Note: str("محضر استلام موقّع")}); err != nil {
		t.Fatal(err)
	}
	if err := s.HandoverProject(a, pid, PmHandoverInput{Date: "2026-04-16", DlpMonths: 12}); err == nil {
		t.Fatal("انسلّم مرتين")
	}
	x, _ := s.Get(pid)
	if x.Project.Status != "closing" || x.Project.DlpEnd == nil || *x.Project.DlpEnd != "2027-04-15" || x.Project.HandoverByName == nil {
		t.Fatalf("التسليم ما انحفظ صح %+v", x.Project)
	}

	// ═ النقص بعد التسليم = عيب ضمان ═
	def, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "تسريب من سقف الحمام"})
	insp, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "فحص بعد الإصلاح"})
	d, _ := s.Site(pid)
	for _, it := range d.Items {
		if (it.ID == def) != it.Dlp {
			t.Fatalf("علامة الضمان غلط على %s: %v", it.Code, it.Dlp)
		}
	}
	if !alert(pid, "warn", "عيب ضمان مفتوح") {
		t.Fatal("تنبيه العيب المفتوح ما طلع")
	}
	closed := in
	closed.Status = "closed"
	if err := s.UpdateProject(a, pid, closed); err == nil || !strings.Contains(err.Error(), "عيب ضمان") {
		t.Fatal("تسكّر وعليه عيب مفتوح", err)
	}
	at("2027-04-01")
	if !alert(pid, "danger", "تخلص بعد 14 يوم") {
		t.Fatal("إنذار قرب نهاية الضمان ما طلع")
	}
	if _, err := s.CloseSiteItem(a, false, def, PmSiteCloseInput{Note: str("عزل السقف من جديد")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseSiteItem(a, false, insp, PmSiteCloseInput{Result: str("pass")}); err != nil {
		t.Fatal(err)
	}

	// ═ بعد نهاية الفترة ═
	at("2027-05-01")
	if !alert(pid, "warn", "إطلاق محتجزنا (5%)") || !alert(pid, "warn", "يكدر يتسكّر") {
		t.Fatal("تنبيهات نهاية الضمان ما طلعت")
	}
	late, _ := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "باب يحتاج تعديل بعد الضمان"})
	d, _ = s.Site(pid)
	for _, it := range d.Items {
		if it.ID == late && it.Dlp {
			t.Fatal("نقص بعد نهاية الضمان انحسب عيب ضمان")
		}
	}
	if err := s.UpdateProject(a, pid, closed); err != nil {
		t.Fatal(err)
	}

	// ═ ضمان الوحدة المستلمة بمشروع بعده ما تسلّم ═
	at("2026-05-01")
	in2 := in
	in2.Name, in2.Kind, in2.RetentionPct = "عمارة تجربة للضمان", "real_estate", 0
	in2.EndDate = str("2027-12-31")
	p2, err := s.CreateProject(a, in2)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := s.AddSaleUnit(a, p2, PmSaleUnitInput{Code: "C-1", Kind: "apartment", BasePrice: 90_000_000})
	sale, err := s.CreateSale(a, u, PmSaleInput{BuyerName: "مشتري تجربة", Price: 90_000_000, SaleDate: "2026-04-01",
		Plan: []PmPlanRow{{Label: "كامل", DueKind: "date", DueDate: str("2026-04-01"), Amount: 90_000_000}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeliverSale(a, sale, "2026-04-20", "تسليم"); err != nil {
		t.Fatal(err)
	}
	ud, _ := s.AddSiteItem(a, p2, PmSiteInput{Kind: "punch", Title: "مفتاح كهرباء عاطل", UnitID: &u})
	gen, _ := s.AddSiteItem(a, p2, PmSiteInput{Kind: "punch", Title: "صبغ الممر العام"})
	d, _ = s.Site(p2)
	for _, it := range d.Items {
		if (it.ID == ud) != it.Dlp || (it.ID == gen && it.Dlp) {
			t.Fatalf("ضمان الوحدة غلط على %s: %v", it.Code, it.Dlp)
		}
	}
	if !alert(p2, "warn", "وحدات مستلمة") {
		t.Fatal("تنبيه عيب الوحدة المستلمة ما طلع")
	}
}
