package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmHandoverDocLive ملف التسليم: التحقق، القائمة المعتادة بلا تكرار، الاستلام والتسليم والإعفاء
// بالترتيب، ضمانات المصنّع، الملخص، التنبيهات بعد تسليم المشروع، الإلغاء، وحماية القاعدة.
func TestPmHandoverDocLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول تسليم', $2, 'ADMIN', 'ACTIVE')`, a, "hd_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	no := false
	pid, err := s.CreateProject(a, PmProjectInput{Name: "منظومة تسليم تجريبية", Kind: "solar", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmHandoverDoc" WHERE "projectId"=$1`, pid) //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)       //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)              //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                 //nolint:errcheck
	}()

	for _, bad := range []PmHandoverDocInput{
		{Kind: "poster", Title: "بند"},
		{Kind: "as_built", Title: "مخ"},
		{Kind: "as_built", Title: "مخططات", WarrantyUntil: str(day(30))},
		{Kind: "warranty", Title: "ضمان", WarrantyFrom: str(day(10)), WarrantyUntil: str(day(5))},
		{Kind: "warranty", Title: "ضمان", Source: str(strings.Repeat("م", 161))},
	} {
		if _, err := s.AddHandoverDoc(a, pid, bad); err == nil {
			t.Fatalf("بند غلط مر %+v", bad)
		}
	}
	n, err := s.AddHandoverStarter(a, pid)
	if err != nil || n != 9 { // 3 مشتركة + 6 للطاقة الشمسية
		t.Fatalf("القائمة المعتادة %d %v", n, err)
	}
	if _, err := s.AddHandoverStarter(a, pid); err == nil {
		t.Fatal("القائمة المعتادة انضافت مرتين")
	}
	opt, err := s.AddHandoverDoc(a, pid, PmHandoverDocInput{Kind: "spares", Title: "ألواح احتياطية", Required: &no})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.HandoverDocs(pid)
	byTitle := map[string]string{}
	for _, d := range got.Docs {
		byTitle[d.Title] = d.ID
	}
	inv, train, sld := byTitle["ضمان العاكس (الإنفرتر) من المصنّع"], byTitle["تدريب الزبون على التشغيل"], byTitle["المخطط الأحادي للمنظومة (Single Line Diagram)"]
	if inv == "" || train == "" || sld == "" || got.Summary.Required != 9 || got.Summary.Pending != 9 || got.Docs[0].Code != "HD-001" {
		t.Fatalf("الملف %+v", got.Summary)
	}

	// الاستلام: بلا تاريخ أو بالمستقبل مرفوض؛ تواريخ الضمان لغير الضمان مرفوضة
	if err := s.ReceiveHandoverDoc(a, inv, PmHandoverReceive{ReceivedOn: day(1)}); err == nil {
		t.Fatal("استلام بالمستقبل مر")
	}
	if err := s.ReceiveHandoverDoc(a, sld, PmHandoverReceive{ReceivedOn: day(0), WarrantyUntil: str(day(9))}); err == nil {
		t.Fatal("ضمان على مخطط مر")
	}
	if err := s.ReceiveHandoverDoc(a, inv, PmHandoverReceive{ReceivedOn: day(-5), Source: str("مورد العواكس"), Serials: str("INV-001، INV-002"), WarrantyFrom: str(day(-400)), WarrantyUntil: str(day(40))}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReceiveHandoverDoc(a, inv, PmHandoverReceive{ReceivedOn: day(-5)}); err == nil {
		t.Fatal("استلام مرتين مر")
	}
	// التسليم: قبل الاستلام أو بلا مستلم مرفوض؛ التدريب يتسلّم مباشرة
	if err := s.DeliverHandoverDoc(a, inv, PmHandoverDeliver{DeliveredOn: day(-6), DeliveredTo: "مهندس الزبون"}); err == nil {
		t.Fatal("تسليم قبل الاستلام مر")
	}
	if err := s.DeliverHandoverDoc(a, inv, PmHandoverDeliver{DeliveredOn: day(0), DeliveredTo: "م"}); err == nil {
		t.Fatal("تسليم بلا مستلم مر")
	}
	if err := s.DeliverHandoverDoc(a, inv, PmHandoverDeliver{DeliveredOn: day(-1), DeliveredTo: "مهندس الزبون"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeliverHandoverDoc(a, train, PmHandoverDeliver{DeliveredOn: day(0), DeliveredTo: "فريق تشغيل الزبون"}); err != nil {
		t.Fatal(err)
	}
	if err := s.WaiveHandoverDoc(a, inv, "سُلّم مسبقاً"); err == nil {
		t.Fatal("إعفاء بند مسلَّم مر")
	}
	if err := s.WaiveHandoverDoc(a, byTitle["ضمان البطاريات من المصنّع"], "ما بيها بطاريات"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.HandoverDocs(pid)
	sm := got.Summary
	if sm.Required != 8 || sm.Delivered != 2 || sm.Pending != 6 || sm.Waived != 1 || sm.Warranties != 1 || sm.WarrantySoon != 1 {
		t.Fatalf("الملخص %+v", sm)
	}
	var p PmProject
	p.ID = pid
	al, err := handoverDocAlerts(db, p, s.Today())
	if err != nil || len(al) != 1 || !strings.Contains(al[0].Text, "ضمان مصنّع") {
		t.Fatalf("تنبيه قبل تسليم المشروع %+v %v", al, err)
	}
	hd := day(-1)
	p.HandoverDate = &hd
	al, _ = handoverDocAlerts(db, p, s.Today())
	if len(al) != 2 || !strings.Contains(al[0].Text, "6 من بنود") {
		t.Fatalf("تنبيه بعد تسليم المشروع %+v", al)
	}

	// الإلغاء
	if err := s.VoidHandoverDoc(a, opt, "ص"); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidHandoverDoc(a, opt, "انضاف بالغلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidHandoverDoc(a, opt, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مرتين مر")
	}
	var events int
	db.Get(&events, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'handover_doc.%'`, pid) //nolint:errcheck
	if events != 7 {                                                                                             // starter + add + receive + deliver×2 + waive + void
		t.Fatalf("أحداث السجل %d", events)
	}

	// القاعدة تحمي نفسها
	for _, q := range []string{
		`UPDATE "PmHandoverDoc" SET status='delivered' WHERE id='` + sld + `'`,
		`UPDATE "PmHandoverDoc" SET status='received' WHERE id='` + sld + `'`,
		`UPDATE "PmHandoverDoc" SET "deliveredTo"=NULL WHERE id='` + train + `'`,
		`UPDATE "PmHandoverDoc" SET "warrantyUntil"=now()::date WHERE id='` + sld + `'`,
		`UPDATE "PmHandoverDoc" SET "warrantyUntil"="warrantyFrom" WHERE id='` + inv + `'`,
		`UPDATE "PmHandoverDoc" SET "deliveredOn"="receivedOn" - 1 WHERE id='` + inv + `'`,
		`UPDATE "PmHandoverDoc" SET status='waived' WHERE id='` + sld + `'`,
		`UPDATE "PmHandoverDoc" SET "voidReason"=NULL WHERE id='` + opt + `'`,
		`UPDATE "PmHandoverDoc" SET "receivedOn"=now()::date WHERE id='` + sld + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
}
