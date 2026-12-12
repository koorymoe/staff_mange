package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmSafetyLive سجل السلامة: التحقق، والإجراءات التصحيحية وتنفيذها، وشروط الإغلاق (إجراء مفتوح،
// السبب الجذري، إجراء منفّذ للإصابة)، والمؤشرات (أيام بلا إصابة مع انقطاع)، والإنذارات، والإلغاء، وحماية القاعدة.
func TestPmSafetyLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول سلامة', $2, 'ADMIN', 'ACTIVE')`, a, "hs_"+a[:6])
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	num := func(v int) *int { return &v }
	mk := func(name, status string) string {
		in := PmProjectInput{Name: name, Kind: "construction", Status: status, ClientName: "زبون"}
		if status == "active" {
			in.StartDate, in.EndDate = str(day(-60)), str(day(120))
		}
		id, err := s.CreateProject(a, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع سلامة أول", "active"), mk("مشروع سلامة ثاني", "tender")
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`DELETE FROM "PmSafetyAction" WHERE "eventId" IN (SELECT id FROM "PmSafetyEvent" WHERE "projectId"=$1)`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmSafetyEvent" WHERE "projectId"=$1`, p)                                                      //nolint:errcheck
			db.Exec(`DELETE FROM "PmSafetyTalk" WHERE "projectId"=$1`, p)                                                       //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)                                                            //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                                                                   //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()
	user := func(err error, want string) {
		t.Helper()
		if _, ok := err.(PmUserErr); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("أردنا خطأ «%s»، طلع: %v", want, err)
		}
	}
	act := func(txt string, due int) PmSafetyActionInput {
		return PmSafetyActionInput{Action: txt, Owner: "مشرف الموقع", DueOn: day(due)}
	}

	// ١) التحقق
	good := PmSafetyEventInput{Kind: "lost_time", Severity: "high", OccurredOn: day(-10), Place: str("السطح — الصف الثالث"),
		Description: "انزلق فني أثناء تثبيت الألواح وأصيب بكاحله", ImmediateAction: str("إسعاف ونقل للمستشفى"), PersonName: str("فني تجربة"), LostDays: num(4)}
	for _, c := range []struct {
		mod  func(*PmSafetyEventInput)
		want string
	}{
		{func(in *PmSafetyEventInput) { in.Kind = "magic" }, "نوع الحادث"},
		{func(in *PmSafetyEventInput) { in.Severity = "x" }, "درجة الخطورة"},
		{func(in *PmSafetyEventInput) { in.Description = "قصير" }, "وصف ما حدث"},
		{func(in *PmSafetyEventInput) { in.OccurredOn = day(1) }, "بالمستقبل"},
		{func(in *PmSafetyEventInput) { in.OccurredOn = "" }, "تاريخ الحادث مطلوب"},
		{func(in *PmSafetyEventInput) { in.Kind = "near_miss" }, "أيام الانقطاع للإصابة"},
		{func(in *PmSafetyEventInput) { in.LostDays = num(-1) }, "أيام الانقطاع من 0"},
		{func(in *PmSafetyEventInput) { in.Actions = []PmSafetyActionInput{act("سياج", -20)} }, "قبل تاريخ الحادث"},
		{func(in *PmSafetyEventInput) {
			in.Actions = []PmSafetyActionInput{{Action: "سياج مؤقت", Owner: "م", DueOn: day(1)}}
		}, "المسؤول"},
	} {
		in := good
		c.mod(&in)
		_, err := s.AddSafetyEvent(a, p1, in)
		user(err, c.want)
	}

	// ٢) إصابة مع انقطاع ويا إجراءين
	in := good
	in.Actions = []PmSafetyActionInput{act("تركيب خط حياة على السطح", -3), act("حذاء مانع للانزلاق لكل الفنيين", 5)}
	ev1, err := s.AddSafetyEvent(a, p1, in)
	if err != nil {
		t.Fatal(err)
	}
	// ملاحظة بلا إصابة بمشروع ثاني
	ev2, err := s.AddSafetyEvent(a, p2, PmSafetyEventInput{Kind: "near_miss", OccurredOn: day(-2), Description: "سقطت عدة من السقالة قرب عامل بلا إصابة"})
	if err != nil {
		t.Fatal(err)
	}
	sf, err := s.Safety(p1)
	if err != nil {
		t.Fatal(err)
	}
	if len(sf.Events) != 1 || sf.Events[0].Code != "HSE-001" || len(sf.Events[0].Actions) != 2 {
		t.Fatalf("السجل: %+v", sf.Events)
	}
	sm := sf.Summary
	if sm.Open != 1 || sm.OpenInjury != 1 || sm.ActionsOpen != 2 || sm.ActionsLate != 1 || sm.LostDays != 4 || sm.DaysSinceLTI == nil || *sm.DaysSinceLTI != 10 || sm.Injuries30 != 1 {
		t.Fatalf("المؤشرات: %+v", sm)
	}
	late := sf.Events[0].Actions[0]
	if late.LateDays == nil || *late.LateDays != 3 {
		t.Fatalf("الإجراء المتأخر: %+v", late)
	}
	all, err := s.Safety("")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range all.Events {
		seen[e.ID] = true
	}
	if !seen[ev1] || !seen[ev2] || all.Summary.NearMiss30 < 1 {
		t.Fatalf("صفحة كل المشاريع: %+v", all.Summary)
	}

	// الإنذارات: إصابة مفتوحة (خطر) وإجراء متأخر (تحذير)
	alerts, err := safetyAlerts(db, p1, "active", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 2 || alerts[0].Level != "danger" || alerts[1].Level != "warn" {
		t.Fatalf("الإنذارات: %+v", alerts)
	}

	// ٣) الإغلاق: إجراء مفتوح يمنع، والسبب الجذري إجباري
	user(s.CloseSafetyEvent(a, ev1, PmSafetyClose{ClosedOn: day(0), RootCause: str("لا يوجد خط حياة على السطح")}), "ما تنفّذ")
	user(s.DoneSafetyAction(a, late.ID, PmSafetyDone{DoneOn: day(1)}), "بالمستقبل")
	user(s.DoneSafetyAction(a, late.ID, PmSafetyDone{DoneOn: day(-11)}), "قبل تاريخ الحادث")
	if err := s.DoneSafetyAction(a, late.ID, PmSafetyDone{DoneOn: day(-1), Note: str("رُكّب ونُفحص")}); err != nil {
		t.Fatal(err)
	}
	user(s.DoneSafetyAction(a, late.ID, PmSafetyDone{DoneOn: day(0)}), "منفّذ مسبقاً")
	user(s.VoidSafetyAction(a, late.ID, "غلط"), "منفّذ")
	other := sf.Events[0].Actions[1].ID
	user(s.VoidSafetyAction(a, other, "x"), "سبب الإلغاء")
	if err := s.VoidSafetyAction(a, other, "تقرر توحيده بطلب شراء منفصل"); err != nil {
		t.Fatal(err)
	}
	user(s.CloseSafetyEvent(a, ev1, PmSafetyClose{ClosedOn: day(0)}), "السبب الجذري")
	user(s.CloseSafetyEvent(a, ev1, PmSafetyClose{ClosedOn: day(-11), RootCause: str("لا يوجد خط حياة")}), "قبل تاريخ الحادث")
	if err := s.CloseSafetyEvent(a, ev1, PmSafetyClose{ClosedOn: day(0), RootCause: str("لا يوجد خط حياة على السطح")}); err != nil {
		t.Fatal(err)
	}
	user(s.CloseSafetyEvent(a, ev1, PmSafetyClose{ClosedOn: day(0), RootCause: str("لا يوجد خط حياة")}), "مغلق مسبقاً")
	user(s.AddSafetyAction(a, ev1, act("إجراء متأخر", 3)), "مغلق أو ملغى")

	// إصابة بلا أي إجراء منفّذ ما تنغلق
	ev3, err := s.AddSafetyEvent(a, p1, PmSafetyEventInput{Kind: "first_aid", Severity: "low", OccurredOn: day(-1), Description: "جرح بسيط بالإصبع أثناء قص الكيبل"})
	if err != nil {
		t.Fatal(err)
	}
	user(s.CloseSafetyEvent(a, ev3, PmSafetyClose{ClosedOn: day(0), RootCause: str("قفازات غير مناسبة")}), "إجراءً تصحيحياً منفّذاً")
	// الملاحظة تنغلق بلا سبب ولا إجراء
	if err := s.CloseSafetyEvent(a, ev2, PmSafetyClose{ClosedOn: day(0)}); err != nil {
		t.Fatal(err)
	}

	// ٤) أحاديث التوعية والإنذار بانقطاعها
	for _, bad := range []PmSafetyTalkInput{
		{HeldOn: day(-20), Topic: "خط", Attendees: 5, Leader: "مهندس السلامة"},
		{HeldOn: day(-20), Topic: "العمل على المرتفعات", Attendees: 0, Leader: "مهندس السلامة"},
		{HeldOn: day(2), Topic: "العمل على المرتفعات", Attendees: 5, Leader: "مهندس السلامة"},
	} {
		_, err := s.AddSafetyTalk(a, p1, bad)
		if _, ok := err.(PmUserErr); !ok {
			t.Fatalf("حديث غلط انقبل: %+v (%v)", bad, err)
		}
	}
	tk, err := s.AddSafetyTalk(a, p1, PmSafetyTalkInput{HeldOn: day(-20), Topic: "العمل على المرتفعات وخط الحياة", Attendees: 12, Leader: "مهندس السلامة"})
	if err != nil {
		t.Fatal(err)
	}
	alerts, _ = safetyAlerts(db, p1, "active", today)
	found := false
	for _, al := range alerts {
		if strings.Contains(al.Text, "حديث توعية") {
			found = true
		}
	}
	if !found {
		t.Fatalf("إنذار انقطاع التوعية: %+v", alerts)
	}
	if _, err := s.AddSafetyTalk(a, p1, PmSafetyTalkInput{HeldOn: day(0), Topic: "السلامة الكهربائية للمصفوفات", Attendees: 9, Leader: "مهندس السلامة"}); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidSafetyTalk(a, tk, "سُجّل بتاريخ غلط"); err != nil {
		t.Fatal(err)
	}
	user(s.VoidSafetyTalk(a, tk, "مرة ثانية"), "ملغى مسبقاً")
	sf, _ = s.Safety(p1)
	if sf.Summary.Talks30 != 1 || sf.Summary.Attendance30 != 9 || sf.Summary.DaysSinceTalk == nil || *sf.Summary.DaysSinceTalk != 0 {
		t.Fatalf("مؤشرات التوعية: %+v", sf.Summary)
	}

	// ٥) الإلغاء
	if err := s.VoidSafetyEvent(a, ev3, "سُجّل بالمشروع الغلط"); err != nil {
		t.Fatal(err)
	}
	user(s.VoidSafetyEvent(a, ev3, "مرة ثانية"), "ملغى مسبقاً")
	user(s.AddSafetyAction(a, ev3, act("أي شي", 1)), "مغلق أو ملغى")
	sf, _ = s.Safety(p1)
	if sf.Summary.Open != 0 || sf.Summary.RecordedEvents != 1 {
		t.Fatalf("بعد الإلغاء: %+v", sf.Summary)
	}
	alerts, _ = safetyAlerts(db, p1, "active", today)
	if len(alerts) != 0 {
		t.Fatalf("ما لازم يبقى إنذار: %+v", alerts)
	}

	// ٦) حماية القاعدة
	for _, q := range []string{
		`UPDATE "PmSafetyEvent" SET status='closed', "closedOn"=NULL WHERE id='` + ev3 + `'`,
		`UPDATE "PmSafetyEvent" SET "lostDays"=3 WHERE id='` + ev2 + `'`,
		`UPDATE "PmSafetyEvent" SET "rootCause"=NULL WHERE id='` + ev1 + `'`,
		`UPDATE "PmSafetyAction" SET "voidedAt"=now(), "voidedById"='` + a + `', "voidReason"='غلط بالتسجيل' WHERE id='` + late.ID + `'`,
		`UPDATE "PmSafetyTalk" SET attendees=0 WHERE id='` + tk + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'safety.%'`, p1) //nolint:errcheck
	// حادثان + تنفيذ + إلغاء إجراء + إغلاق + حديثان + إلغاء حديث + إلغاء حادث
	if n != 9 {
		t.Fatalf("أحداث المشروع: %d", n)
	}
	var detail string
	db.Get(&detail, `SELECT string_agg(detail, ' | ') FROM "PmEvent" WHERE "projectId"=$1 AND action='safety.event'`, p1) //nolint:errcheck
	if strings.Contains(detail, "فني تجربة") {
		t.Fatal("اسم المصاب طلع بسجل المشروع")
	}
}
