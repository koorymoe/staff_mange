package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmEquipmentMaintLive صيانة المعدات: بنود بالساعات والأيام، الحالة (مستحقة، قريبة، سليمة) من سجل
// التشغيل، الصيانة تصفّر البند، الكلفة على المشروع تنكتب وتنلغى وياها، الإيقاف، وحماية القاعدة.
func TestPmEquipmentMaintLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول صيانة', $2, 'ADMIN', 'ACTIVE')`, a, "em_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	ip := func(v int) *int { return &v }
	fp := func(v float64) *float64 { return &v }
	st, en := day(-60), day(180)
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع صيانة آليات", Kind: "construction", Status: "active", ClientName: "زبون", StartDate: &st, EndDate: &en})
	if err != nil {
		t.Fatal(err)
	}
	eq, err := s.AddEquipment(a, PmEquipmentInput{Name: "مولدة تجربة " + a[:4], Kind: "مولدة", Ownership: "owned", HourlyCost: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmEquipmentService" WHERE "equipmentId"=$1`, eq) //nolint:errcheck
		db.Exec(`DELETE FROM "PmEquipmentPlan" WHERE "equipmentId"=$1`, eq)    //nolint:errcheck
		db.Exec(`DELETE FROM "PmEquipmentUse" WHERE "equipmentId"=$1`, eq)     //nolint:errcheck
		db.Exec(`DELETE FROM "PmCost" WHERE "projectId"=$1`, pid)              //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)             //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmEquipment" WHERE id=$1`, eq)                   //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                       //nolint:errcheck
	}()
	use := func(n int, h float64) {
		t.Helper()
		if _, err := s.AddEquipmentUse(a, pid, PmEquipmentUseInput{EquipmentID: eq, UseDate: day(n), Hours: h}); err != nil {
			t.Fatal(err)
		}
	}
	use(-30, 10)

	for _, bad := range []PmEqPlanInput{
		{Title: "زي"},
		{Title: "تغيير الزيت"},
		{Title: "تغيير الزيت", EveryHours: ip(0)},
		{Title: "تغيير الزيت", EveryDays: ip(4000)},
		{Title: "تغيير الزيت", EveryHours: ip(250), BaseOn: str(day(2))},
		{Title: "تغيير الزيت", EveryHours: ip(250), BaseHours: fp(-1)},
	} {
		if _, err := s.AddEquipmentPlan(a, eq, bad); err == nil {
			t.Fatalf("بند غلط مر %+v", bad)
		}
	}
	oil, err := s.AddEquipmentPlan(a, eq, PmEqPlanInput{Title: "تغيير الزيت والفلتر", EveryHours: ip(30)}) // الأساس = 10 ساعات الحالية
	if err != nil {
		t.Fatal(err)
	}
	cert, err := s.AddEquipmentPlan(a, eq, PmEqPlanInput{Title: "فحص السلامة السنوي", EveryDays: ip(365), BaseOn: str(day(-360))})
	if err != nil {
		t.Fatal(err)
	}
	plan := func(id string) PmEqPlan {
		t.Helper()
		m, err := s.Maintenance()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range m.Plans {
			if p.ID == id {
				return p
			}
		}
		t.Fatalf("البند %s ما طلع", id)
		return PmEqPlan{}
	}
	if p := plan(oil); p.State != "ok" || p.HoursLeft == nil || *p.HoursLeft != 30 || p.LastHours != 10 {
		t.Fatalf("الزيت أول %+v", p)
	}
	if p := plan(cert); p.State != "soon" || p.DaysLeft == nil || *p.DaysLeft != 5 {
		t.Fatalf("الفحص السنوي %+v", p)
	}
	use(-20, 20) // 30 ساعة: باقي 10 من 30 → قريبة؟ لا (10% = 3)
	if p := plan(oil); p.State != "ok" || *p.HoursLeft != 10 {
		t.Fatalf("الزيت بعد 20 ساعة %+v", p)
	}
	use(-10, 8) // باقي 2 → قريبة
	if p := plan(oil); p.State != "soon" {
		t.Fatalf("الزيت قريب %+v", p)
	}
	use(-5, 4) // فات بساعتين → مستحقة
	m, _ := s.Maintenance()
	if p := plan(oil); p.State != "due" || *p.HoursLeft != -2 || m.Plans[0].State != "due" {
		t.Fatalf("الزيت مستحق %+v", p)
	}

	// الصيانة
	for _, bad := range []PmEqServiceInput{
		{Kind: "magic", ServicedOn: day(0), Description: "تغيير زيت"},
		{Kind: "preventive", ServicedOn: day(1), Description: "تغيير زيت"},
		{Kind: "preventive", ServicedOn: day(0), Description: "زي"},
		{Kind: "preventive", ServicedOn: day(0), Description: "تغيير زيت", Cost: fp(10.5)},
		{Kind: "preventive", ServicedOn: day(0), Description: "تغيير زيت", PlanID: str(uuid.NewString())},
	} {
		if _, err := s.AddEquipmentService(a, eq, bad); err == nil {
			t.Fatalf("صيانة غلط مرت %+v", bad)
		}
	}
	sv, err := s.AddEquipmentService(a, eq, PmEqServiceInput{PlanID: &oil, Kind: "preventive", ServicedOn: day(-1), Description: "تغيير الزيت والفلتر", Vendor: str("ورشة الآليات"), Cost: fp(85000), ProjectID: &pid})
	if err != nil {
		t.Fatal(err)
	}
	if p := plan(oil); p.State != "ok" || !p.Serviced || p.LastHours != 42 || *p.HoursLeft != 30 {
		t.Fatalf("الزيت بعد الصيانة %+v", p)
	}
	var costs float64
	db.Get(&costs, `SELECT COALESCE(SUM(amount),0)::float8 FROM "PmCost" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND description LIKE 'صيانة%'`, pid) //nolint:errcheck
	if costs != 85000 {
		t.Fatalf("كلفة الصيانة على المشروع %v", costs)
	}
	if m, _ = s.Maintenance(); m.Summary.CostYear < 85000 {
		t.Fatalf("كلفة السنة %+v", m.Summary)
	}
	// إلغاء الصيانة يرجّع البند مستحقاً ويلغي المصروف
	if err := s.VoidEquipmentService(a, sv, "ص"); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidEquipmentService(a, sv, "انسجلت على المعدة الغلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidEquipmentService(a, sv, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مرتين مر")
	}
	db.Get(&costs, `SELECT COALESCE(SUM(amount),0)::float8 FROM "PmCost" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND description LIKE 'صيانة%'`, pid) //nolint:errcheck
	if p := plan(oil); p.State != "due" || costs != 0 {
		t.Fatalf("بعد إلغاء الصيانة %+v %v", p, costs)
	}
	// الإيقاف
	if err := s.RetireEquipmentPlan(a, cert, "انباعت للمشتري"); err != nil {
		t.Fatal(err)
	}
	if err := s.RetireEquipmentPlan(a, cert, "مرة ثانية"); err == nil {
		t.Fatal("إيقاف مرتين مر")
	}
	if _, err := s.AddEquipmentService(a, eq, PmEqServiceInput{PlanID: &cert, Kind: "inspection", ServicedOn: day(0), Description: "فحص"}); err == nil {
		t.Fatal("صيانة على بند موقوف مرت")
	}
	var events int
	db.Get(&events, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'equipment.service%'`, pid) //nolint:errcheck
	if events != 2 {
		t.Fatalf("أحداث المشروع %d", events)
	}
	// القاعدة تحمي نفسها
	for _, q := range []string{
		`UPDATE "PmEquipmentPlan" SET "everyHours"=NULL, "everyDays"=NULL WHERE id='` + oil + `'`,
		`UPDATE "PmEquipmentPlan" SET "retiredAt"=now(), "retiredById"='` + a + `' WHERE id='` + oil + `'`,
		`UPDATE "PmEquipmentService" SET cost=-1 WHERE id='` + sv + `'`,
		`UPDATE "PmEquipmentService" SET "projectId"=NULL WHERE id='` + sv + `'`,
		`UPDATE "PmEquipmentService" SET kind='magic' WHERE id='` + sv + `'`,
		`UPDATE "PmEquipmentService" SET "voidReason"=NULL WHERE id='` + sv + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
}
