package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// (ع 12-16) «اريد صلاحيه انطيها لموظف… يبلغ الموظف المعني انو هذا الكادر حاليا طالع يشتغل…
// الان هوه بالموقع اطلب منهم صور… وماتركس يقيم الحجوزات الي اسمائهن تبدا كلية او جامعه او
// مؤسسه او شركة او سوق… يفرزهن النظام وايضا يدز بيهن اشعار».
func TestSiteAlertsLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "SiteAlert" WHERE "bookingId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "BookingStageProof" WHERE "bookingId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "WorkPhoto" WHERE "bookingId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "BookingAssignment" WHERE "bookingId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "Service" WHERE id LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "EmployeePermission" WHERE "employeeId" LIKE 'sa9_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'sa9_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	// الدفعة الأولى من البذور تتكرر بأي قاعدة نظيفة — والكلمات الخمس من الترحيل 0613
	var kw int
	if err := db.Get(&kw, `SELECT count(*) FROM "BigClientKeyword" WHERE word IN ('كلية','جامعة','مؤسسة','شركة','سوق')`); err != nil || kw != 5 {
		t.Fatalf("كلمات الفرز الأولى: %d %v", kw, err)
	}
	var perm int
	if err := db.Get(&perm, `SELECT count(*) FROM "Permission" WHERE name = $1`, model.PermSitePhotoAlerts); err != nil || perm != 1 {
		t.Fatalf("الصلاحية بالكتالوج: %d %v", perm, err)
	}

	s := NewSiteAlertService(repository.NewSiteAlertRepository(db))
	// القاعدة ممكن بيها حجوزات من اختبارات ثانية (وصلت اليوم) — دورة أولى تاخذهن قبل بياناتنا،
	// حتى العدّ تحت يكون لحجوزات هالاختبار بس.
	if _, _, err := s.Scan(); err != nil {
		t.Fatal(err)
	}

	db.MustExec(`INSERT INTO "Employee"(id, name, role, phone, "isLeader") VALUES
		('sa9_holder', 'sa9 متابع الصور', 'HR_COORDINATOR', NULL, false),
		('sa9_lead', 'sa9 ليدر', 'TECHNICIAN', '07700009001', true),
		('sa9_tech', 'sa9 فني', 'TECHNICIAN', '07700009002', false),
		('sa9_plain', 'sa9 موظف بلا صلاحية', 'SALES', NULL, false)`)
	// الليدر نفسه عنده الصلاحية — ما ينطلب منه يصوّر نفسه
	for _, e := range []string{"sa9_holder", "sa9_lead"} {
		db.MustExec(`INSERT INTO "EmployeePermission"(id, "employeeId", "permissionId") SELECT gen_random_uuid()::text, $1, id FROM "Permission" WHERE name = $2`, e, model.PermSitePhotoAlerts)
	}
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES
		('sa9_c_home', 'sa9 ابو علي', '07700009101'),
		('sa9_c_uni', 'الجامعة المستنصرية sa9', '07700009102'),
		('sa9_c_shop', 'سوقي sa9', '07700009103')`)
	ins := func(id, cust, status, extra string) {
		db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status) VALUES ($1, upper($1), $2, $3::"BookingStatus")`, id, cust, status)
		if extra != "" {
			db.MustExec(`UPDATE "Booking" SET `+extra+` WHERE id = $1`, id)
		}
		db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES (gen_random_uuid()::text, $1, 'sa9_lead', 'TECH_1'), (gen_random_uuid()::text, $1, 'sa9_tech', 'TECH_2')`, id)
	}
	// (ع 12-18) الخدمة الي طالعين يشتغلوها: الرئيسية + خدمة ثانية بالحجز + عدد الأجهزة
	db.MustExec(`INSERT INTO "Service"(id, name) VALUES ('sa9_svc_cam', 'sa9 كاميرات مراقبة'), ('sa9_svc_net', 'sa9 شبكات')`)
	// ١) وصل اليوم (بيت عادي) ← تنبيه بالموقع
	ins("sa9_arr", "sa9_c_home", "IN_PROGRESS", `"arrivedAt" = now() AT TIME ZONE 'UTC' - interval '5 minutes', "startedAt" = now() AT TIME ZONE 'UTC', "serviceId" = 'sa9_svc_net', "deviceCount" = 8`)
	db.MustExec(`INSERT INTO "BookingService"("bookingId", "serviceId") VALUES ('sa9_arr', 'sa9_svc_net'), ('sa9_arr', 'sa9_svc_cam')`)
	// ٢) جامعة، ثاني يوم من المشروع: arrivedAt من أمس بس ضغطة «وصلنا» اليوم بدليل المرحلة — حجز طاقة شمسية بلا خدمة
	ins("sa9_day2", "sa9_c_uni", "CONFIRMED", `"arrivedAt" = now() AT TIME ZONE 'UTC' - interval '2 days', "createdAt" = now() - interval '5 days', "bookingType" = 'SOLAR'`)
	db.MustExec(`INSERT INTO "BookingStageProof"(id, "bookingId", stage, "employeeId", "pressedAt") VALUES (gen_random_uuid()::text, 'sa9_day2', 'ARRIVED', 'sa9_lead', now() AT TIME ZONE 'UTC' - interval '1 minute')`)
	// ٣) انطلق بس (بالطريق) ← ماكو تنبيه
	ins("sa9_road", "sa9_c_home", "CONFIRMED", `"departedAt" = now() AT TIME ZONE 'UTC'`)
	// ٤) شغل بالورشة ← ماكو «موقع»
	ins("sa9_shop", "sa9_c_home", "IN_PROGRESS", `"startedAt" = now() AT TIME ZONE 'UTC', "workLocation" = 'IN_HOUSE'`)
	// ٥) خلص ← ماكو تنبيه
	ins("sa9_done", "sa9_c_home", "COMPLETED", `"arrivedAt" = now() AT TIME ZONE 'UTC', "completedAt" = now()`)
	// ٦) حجز جديد لجامعة ← تنبيه جهة كبيرة (بلا وصول)
	ins("sa9_newuni", "sa9_c_uni", "PENDING", ``)
	// ٧) «سوقي» مو «سوق» ← ماكو تنبيه
	ins("sa9_newshop", "sa9_c_shop", "PENDING", ``)

	onSite, big, err := s.Scan()
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		B string  `db:"bookingId"`
		K string  `db:"kind"`
		W *string `db:"keyword"`
		C *string `db:"crew"`
		L *string `db:"leaderId"`
	}
	if err := db.Select(&got, `SELECT "bookingId", kind, keyword, crew, "leaderId" FROM "SiteAlert" WHERE "bookingId" LIKE 'sa9_%' ORDER BY "bookingId", kind`); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, g := range got {
		k := g.B + ":" + g.K
		if g.W != nil {
			k += ":" + *g.W
		}
		keys = append(keys, k)
		if g.K == model.SiteAlertOnSite && (g.C == nil || !strings.Contains(*g.C, "sa9 ليدر") || g.L == nil || *g.L != "sa9_lead") {
			t.Errorf("%s: الكادر/الليدر ناقص: %v %v", g.B, g.C, g.L)
		}
	}
	// sa9_day2 انخلق قبل ٥ أيام — ما ينبّه «حجز جديد» (أكثر من يومين)، بس تنبيه بالموقع يبين إنه جهة كبيرة
	want := "sa9_arr:ON_SITE,sa9_day2:ON_SITE:جامعة,sa9_newuni:BIG_CLIENT:جامعة"
	if strings.Join(keys, ",") != want {
		t.Fatalf("التنبيهات:\n %s\nالمتوقع:\n %s", strings.Join(keys, ","), want)
	}
	if onSite != 2 || big != 1 {
		t.Errorf("العدد: بالموقع %d كبيرة %d", onSite, big)
	}

	// الإشعارات: صاحب الصلاحية ياخذ الثلاثة، والليدر (من الكادر) ياخذ بس الحجز الكبير الجديد
	// (هو كادره بعد، فما ياخذه) — والموظف بلا صلاحية ولا شي.
	count := func(emp, typ string) int {
		var n int
		db.Get(&n, `SELECT count(*) FROM "Notification" WHERE "employeeId" = $1 AND type = $2 AND message LIKE '%«SA9_%'`, emp, typ)
		return n
	}
	if count("sa9_holder", repository.SiteNotifOnSite) != 2 || count("sa9_holder", repository.SiteNotifBigClient) != 1 {
		t.Errorf("صاحب الصلاحية: بالموقع %d كبيرة %d", count("sa9_holder", repository.SiteNotifOnSite), count("sa9_holder", repository.SiteNotifBigClient))
	}
	if n := count("sa9_lead", repository.SiteNotifOnSite) + count("sa9_lead", repository.SiteNotifBigClient); n != 0 {
		t.Errorf("الليدر من الكادر ما ينطلب منه يصوّر نفسه: %d", n)
	}
	if n := count("sa9_plain", repository.SiteNotifOnSite) + count("sa9_tech", repository.SiteNotifOnSite); n != 0 {
		t.Errorf("بلا صلاحية: %d", n)
	}
	var msg string
	db.Get(&msg, `SELECT message FROM "Notification" WHERE "employeeId" = 'sa9_holder' AND message LIKE '%SA9_DAY2%' AND type = $1`, repository.SiteNotifOnSite)
	if !strings.Contains(msg, "«SA9_DAY2»") || !strings.Contains(msg, "اطلب صور") || !strings.Contains(msg, "جهة كبيرة") ||
		!strings.Contains(msg, "الخدمة: طاقة شمسية.") {
		t.Errorf("نص التنبيه: %s", msg)
	}
	// الخدمة الرئيسية أول (شبكات) وبعدها الثانية، وعدد الأجهزة
	db.Get(&msg, `SELECT message FROM "Notification" WHERE "employeeId" = 'sa9_holder' AND message LIKE '%«SA9_ARR»%' AND type = $1`, repository.SiteNotifOnSite)
	if !strings.Contains(msg, "🛠️ الخدمة: sa9 شبكات، sa9 كاميرات مراقبة · 8 أجهزة.") {
		t.Errorf("الخدمة بنص التنبيه: %s", msg)
	}

	// دورة ثانية بنفس اليوم ← ولا تنبيه مكرر
	if a, b, err := s.Scan(); err != nil || a+b != 0 {
		t.Errorf("الدورة الثانية: %d %d %v", a, b, err)
	}

	// ٨) التنبيه البارز: الثلاثة، وبيهم أرقام الكادر
	live, err := s.Live()
	if err != nil {
		t.Fatal(err)
	}
	mine := 0
	var arrID string
	for _, a := range live {
		if strings.HasPrefix(a.BookingID, "sa9_") {
			mine++
			if a.BookingID == "sa9_arr" {
				arrID = a.ID
				if len(a.CrewContacts) != 2 || a.CrewContacts[0].Phone == nil || !a.CrewContacts[0].IsLeader || a.LeaderPhone == nil {
					t.Errorf("أرقام الكادر: %+v", a.CrewContacts)
				}
				if a.Service != "sa9 شبكات، sa9 كاميرات مراقبة · 8 أجهزة" || a.DeviceCount == nil || *a.DeviceCount != 8 {
					t.Errorf("الخدمة بالبطاقة: %q", a.Service)
				}
			}
			if a.BookingID == "sa9_day2" && (a.Service != "طاقة شمسية" || a.BookingType != "SOLAR") {
				t.Errorf("خدمة الشمسية بالبطاقة: %q %q", a.Service, a.BookingType)
			}
		}
	}
	if mine != 3 || arrID == "" {
		t.Fatalf("البارز: %d", mine)
	}

	// ٩) «تواصلت وطلبت الصور» ← ينزاح من البارز، وإشعاره يصير مقروء، والثاني يلگاه منعالج
	if err := s.Handle(arrID, "sa9_holder", "دزوا ٣ صور"); err != nil {
		t.Fatal(err)
	}
	if err := s.Handle(arrID, "sa9_holder", ""); err != ErrSiteAlertHandled {
		t.Errorf("المرة الثانية: %v", err)
	}
	if err := s.Handle("مو-موجود", "sa9_holder", ""); err != ErrSiteAlertNotFound {
		t.Errorf("غير موجود: %v", err)
	}
	var unread int
	db.Get(&unread, `SELECT count(*) FROM "Notification" WHERE "employeeId" = 'sa9_holder' AND read = false AND message LIKE '%«SA9_ARR»%'`)
	if unread != 0 {
		t.Errorf("إشعار الحجز المنعالج بعده غير مقروء")
	}
	live, _ = s.Live()
	for _, a := range live {
		if a.ID == arrID {
			t.Errorf("المنعالج بعده بالبارز")
		}
	}
	day, err := s.ListDay("")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range day {
		if a.ID == arrID && (a.HandledAt == nil || a.HandledBy == nil || *a.HandledBy != "sa9 متابع الصور") {
			t.Errorf("السجل: %+v", a)
		}
	}
	if _, err := s.ListDay("2026-13-40"); err != ErrSiteAlertBadDay {
		t.Errorf("تاريخ غلط: %v", err)
	}

	// ١٠) الفرز: الجامعة تطلع بالحجوزات الكبيرة، والي كادرها بالموقع اليوم أول
	bigs, kws, err := s.BigBookings("active")
	if err != nil || len(kws) < 5 {
		t.Fatal(err, kws)
	}
	order := []string{}
	for _, b := range bigs {
		if strings.HasPrefix(b.ID, "sa9_") {
			order = append(order, b.ID+":"+b.Keyword)
		}
	}
	if strings.Join(order, ",") != "sa9_day2:جامعة,sa9_newuni:جامعة" {
		t.Errorf("الفرز: %v", order)
	}

	// ١١) الكلمات تتعدّل: «جامعه» = «جامعة» (ما تتكرر)، والفارغة تنشال
	before, _ := s.Keywords()
	t.Cleanup(func() { _, _ = s.SetKeywords(before, "") })
	after, err := s.SetKeywords(append(append([]string{}, before...), "جامعه", "  مستشفى  ", ""), "sa9_holder")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before)+1 || after[len(after)-1] != "مستشفى" {
		t.Errorf("الكلمات: %v", after)
	}
}
