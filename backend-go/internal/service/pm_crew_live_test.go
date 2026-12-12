package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmCrewLive الفرق وتوزيعها: التحقق، والحجز على مدة مع تخطي الجمعة، ومنع الحجز بموقعين بنفس
// اليوم (بالخدمة وبالقاعدة)، والجدول والفجوات، والإلغاء بسجل كل مشروع، والإيقاف، والإنذار.
func TestPmCrewLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'منسق مواقع', $2, 'ADMIN', 'ACTIVE')`, a, "cw_"+a[:6])
	s := NewPmService(db)
	// نثبّت اليوم على سبت حتى يكون مكان الجمعة معروفاً.
	sat := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) // سبت
	s.now = func() time.Time { return sat }
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	num := func(v int) *int { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "solar", Status: "active", ClientName: "زبون", StartDate: str(day(-30)), EndDate: str(day(60))})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("موقع فرق أول "+a[:4]), mk("موقع فرق ثاني "+a[:4])
	tender, err := s.CreateProject(a, PmProjectInput{Name: "مناقصة فرق " + a[:4], Kind: "solar", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	var party string
	db.Get(&party, `INSERT INTO "PmParty" (name, trade, "createdById") VALUES ($1,'electrical',$2) RETURNING id`, "مقاول فرق "+a[:6], a) //nolint:errcheck
	crewNames := []string{"فرقة التركيب " + a[:4], "فرقة الكهرباء " + a[:4], "فرقة باطن " + a[:4]}
	defer func() {
		db.Exec(`DELETE FROM "PmCrewAssignment" WHERE "createdById"=$1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmCrew" WHERE "createdById"=$1`, a)           //nolint:errcheck
		for _, p := range []string{p1, p2, tender} {
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)        //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmParty" WHERE id=$1`, party) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)    //nolint:errcheck
	}()
	user := func(err error, want string) {
		t.Helper()
		if _, ok := err.(PmUserErr); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("أردنا خطأ «%s»، طلع: %v", want, err)
		}
	}

	// ١) الفرق
	for _, c := range []struct {
		in   PmCrewInput
		want string
	}{
		{PmCrewInput{Name: "ف", Kind: "internal", Size: 4}, "اسم الفرقة"},
		{PmCrewInput{Name: crewNames[0], Kind: "x", Size: 4}, "نوع الفرقة"},
		{PmCrewInput{Name: crewNames[0], Kind: "subcontractor", Size: 4}, "اختر مقاول"},
		{PmCrewInput{Name: crewNames[0], Kind: "internal", PartyID: &party, Size: 4}, "ما تنربط"},
		{PmCrewInput{Name: crewNames[0], Kind: "internal", Size: 0}, "حجم الفرقة"},
		{PmCrewInput{Name: crewNames[0], Kind: "internal", Size: 4, Discipline: str("magic")}, "اختصاص"},
	} {
		_, err := s.AddCrew(a, c.in)
		user(err, c.want)
	}
	c1, err := s.AddCrew(a, PmCrewInput{Name: crewNames[0], Kind: "internal", Size: 6, Leader: str("أبو علي")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AddCrew(a, PmCrewInput{Name: crewNames[0], Kind: "internal", Size: 3})
	user(err, "بنفس الاسم")
	c2, err := s.AddCrew(a, PmCrewInput{Name: crewNames[1], Kind: "internal", Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	c3, err := s.AddCrew(a, PmCrewInput{Name: crewNames[2], Kind: "subcontractor", PartyID: &party, Size: 8})
	if err != nil {
		t.Fatal(err)
	}

	// ٢) الحجز: سبت لسبت = 8 أيام بيهن جمعة وحدة تنتخطى
	n, err := s.AssignCrew(a, p1, PmCrewAssignInput{CrewID: c1, From: day(0), To: day(7)})
	if err != nil || n != 7 {
		t.Fatalf("حجز المدة: %d %v", n, err)
	}
	for _, c := range []struct {
		pid  string
		in   PmCrewAssignInput
		want string
	}{
		{p2, PmCrewAssignInput{CrewID: c1, From: day(3), To: day(4)}, "محجوزة"},
		{p1, PmCrewAssignInput{CrewID: c1, From: day(2)}, "محجوزة"},
		{tender, PmCrewAssignInput{CrewID: c2, From: day(1)}, "متعاقد أو قيد التنفيذ"},
		{p2, PmCrewAssignInput{CrewID: c2, From: day(5), To: day(1)}, "قبل يوم البداية"},
		{p2, PmCrewAssignInput{CrewID: c2, From: day(0), To: day(40)}, "أقصاه"},
		{p2, PmCrewAssignInput{CrewID: c2, From: day(-40)}, "أقدم"},
		{p2, PmCrewAssignInput{CrewID: c2, From: day(1), Headcount: num(0)}, "عدد الحاضرين"},
		{p2, PmCrewAssignInput{CrewID: uuid.NewString(), From: day(1)}, "غير موجودة"},
	} {
		_, err := s.AssignCrew(a, c.pid, c.in)
		user(err, c.want)
	}
	// الفرقة الثانية بالموقع الثاني بعدد أقل، والباطن يوم جمعة صريح
	if _, err := s.AssignCrew(a, p2, PmCrewAssignInput{CrewID: c2, From: day(0), To: day(2), Headcount: num(2)}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.AssignCrew(a, p2, PmCrewAssignInput{CrewID: c3, From: day(6)}); err != nil || n != 1 {
		t.Fatalf("حجز يوم الجمعة الصريح: %d %v", n, err)
	}
	// القاعدة نفسها تمنع الحجز المزدوج
	if _, err := db.Exec(`INSERT INTO "PmCrewAssignment" ("crewId","projectId","workDate",headcount,"createdById") VALUES ($1,$2,$3,3,$4)`, c1, p2, day(1), a); err == nil {
		t.Fatal("القاعدة قبلت فرقة بموقعين بنفس اليوم")
	}

	// ٣) الجدول
	pl, err := s.CrewPlan(day(0), 7, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Days) != 7 || !pl.Days[6].Friday {
		t.Fatalf("الأيام: %+v", pl.Days)
	}
	sites := map[string]PmCrewSite{}
	for _, x := range pl.Sites {
		sites[x.ProjectID] = x
	}
	if sites[p1].ByDay[day(0)] != 6 || sites[p2].ByDay[day(0)] != 2 || sites[p1].Gaps != 0 || sites[p2].Gaps != 3 {
		t.Fatalf("المواقع: %+v %+v", sites[p1], sites[p2])
	}
	if _, ok := sites[tender]; ok {
		t.Fatal("المناقصة ما تطلع بالجدول")
	}
	only, err := s.CrewPlan(day(0), 7, p2)
	if err != nil || len(only.Sites) != 1 || len(only.Slots) != 4 {
		t.Fatalf("جدول مشروع واحد: %+v %v", only, err)
	}

	// ٤) الإنذار: الموقع الثاني بلا فرقة بالأيام الثلاثة الجاية؟ (اليوم وباجر وبعده محجوزة) — لا
	if al, _ := crewAlerts(db, p2, "active", today); len(al) != 0 {
		t.Fatalf("ما لازم إنذار: %+v", al)
	}
	if al, _ := crewAlerts(db, p2, "active", today.AddDate(0, 0, 3)); len(al) != 1 {
		t.Fatalf("لازم إنذار بعد ما تخلص الحجوزات: %+v", al)
	}
	if al, _ := crewAlerts(db, tender, "active", today); len(al) != 0 {
		t.Fatal("مشروع ما استعمل التوزيع ما ينذر")
	}

	// ٥) الإلغاء والإيقاف
	user(s.RetireCrew(a, c1, "توقف"), "محجوز")
	ids := []string{}
	for _, sl := range pl.Slots {
		if sl.CrewID == c1 || sl.CrewID == c2 {
			ids = append(ids, sl.ID)
		}
	}
	_, err = s.CancelCrewSlots(a, PmCrewCancel{IDs: ids, Reason: "x"})
	user(err, "سبب الإلغاء")
	k, err := s.CancelCrewSlots(a, PmCrewCancel{IDs: ids, Reason: "تأجيل لتأخر وصول الألواح"})
	if err != nil || k != len(ids) {
		t.Fatalf("الإلغاء: %d %v", k, err)
	}
	_, err = s.CancelCrewSlots(a, PmCrewCancel{IDs: ids[:1], Reason: "مرة ثانية"})
	user(err, "ملغاة مسبقاً")
	// يبقى يوم السبت الجاي (خارج الجدول المعروض) محجوز للفرقة الأولى
	user(s.RetireCrew(a, c1, "توقف"), "محجوز")
	var rest []string
	db.Select(&rest, `SELECT id FROM "PmCrewAssignment" WHERE "crewId"=$1 AND "cancelledAt" IS NULL`, c1) //nolint:errcheck
	if len(rest) != 1 {
		t.Fatalf("الباقي: %v", rest)
	}
	if _, err := s.CancelCrewSlots(a, PmCrewCancel{IDs: rest, Reason: "انتهى عقد الفرقة"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RetireCrew(a, c1, "انتهى عقد الفرقة"); err != nil {
		t.Fatal(err)
	}
	user(s.RetireCrew(a, c1, "مرة ثانية"), "موقوفة مسبقاً")
	_, err = s.AssignCrew(a, p1, PmCrewAssignInput{CrewID: c1, From: day(9)})
	user(err, "موقوفة")
	// بعد الإيقاف ينحجز نفس الاسم لفرقة جديدة
	if _, err := s.AddCrew(a, PmCrewInput{Name: crewNames[0], Kind: "internal", Size: 5}); err != nil {
		t.Fatal(err)
	}
	// حجز بعد الإلغاء بنفس اليوم يصير
	if _, err := s.AssignCrew(a, p2, PmCrewAssignInput{CrewID: c2, From: day(1)}); err != nil {
		t.Fatal(err)
	}
	var ev int
	db.Get(&ev, `SELECT count(*) FROM "PmEvent" WHERE "projectId" = ANY(ARRAY[$1,$2]) AND action LIKE 'crew.%'`, p1, p2) //nolint:errcheck
	// حجوزات: p1 واحد، p2 ثلاثة · إلغاء: p1 واحد + p2 واحد + p1 واحد (الباقي)
	if ev != 7 {
		t.Fatalf("أحداث المشاريع: %d", ev)
	}
}
