package service

import (
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/timeutil"
)

// (دازاي 12-06 + بلاغ #73) يحتاج قاعدة خاصة: TEST_DATABASE_URL — بيانات وهمية بـsmd-.
func smdDB(t *testing.T) *sqlx.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`DELETE FROM "EmployeeCommission" WHERE "leaderInvoiceId" LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "LeaderInvoice" WHERE id LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "BookingAssignment" WHERE "bookingId" LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "BookingService" WHERE "bookingId" LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "BookingDeleteRequest" WHERE "bookingId" LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "Service" WHERE id LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "CostEmployee" WHERE "employeeId" LIKE 'smd-%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'smd-%'`)
	}
	clean()
	t.Cleanup(clean)

	db.MustExec(`INSERT INTO "Employee"(id, name, role, "isLeader") VALUES
		('smd-a1', 'منسق صباحي أ', 'ADMIN', false), ('smd-a2', 'منسق صباحي ب', 'ADMIN', false),
		('smd-a3', 'منسق مسائي', 'ADMIN', false), ('smd-l', 'ليدر تجربة', 'TECHNICIAN', true),
		('smd-t', 'فني تجربة', 'TECHNICIAN', false)`)
	db.MustExec(`INSERT INTO "CostEmployee"("employeeId", kind, shift, salary, "hoursPerDay", "daysPerMonth", "leaveDays") VALUES
		('smd-a1', 'BOOKING_ADMIN', 'MORNING', 500000, 8, 26, 0), ('smd-a2', 'BOOKING_ADMIN', 'MORNING', 500000, 8, 26, 0),
		('smd-a3', 'BOOKING_ADMIN', 'EVENING', 500000, 8, 26, 0), ('smd-l', 'EARNER', 'MORNING', 900000, 8, 26, 0),
		('smd-t', 'EARNER', 'MORNING', 600000, 8, 26, 0)`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('smd-cu', 'زبون تجربة', '07700012121')`)
	db.MustExec(`INSERT INTO "Service"(id, name, division) VALUES ('smd-sd', 'نجارة تجربة', 'DECOR'), ('smd-se', 'كاميرات تجربة', 'ENGINEERING')`)
	bk := func(id, admin, extra string) {
		db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "confirmedByEmployeeId", "serviceId")
			VALUES ($1, upper($1), 'smd-cu', 'CONFIRMED', NULLIF($2, ''), 'smd-se')`, id, admin)
		if extra != "" {
			db.MustExec(`UPDATE "Booking" SET `+extra+` WHERE id = $1`, id)
		}
	}
	done := `status = 'COMPLETED', "completedAt" = now(), "workLocation" = 'IN_HOUSE'`
	bk("smd-b1", "smd-a1", "")
	bk("smd-b2", "smd-a2", done+`, "bookingType" = 'INTERNAL'`)
	bk("smd-b3", "smd-a1", "")
	bk("smd-b4", "smd-a3", "")
	bk("smd-b5", "smd-a1", done+`, "amountCollected" = 15000, "bookingType" = 'INTERNAL'`)
	bk("smd-b6", "smd-a1", done+`, "archivedAt" = now()`)                                            // مؤرشف — برّه
	bk("smd-b7", "smd-t", "") // ثبّته فني شفته صباحي (مو إداري حجوزات) — داخل «طلّع» ويطلع بجدول الإداريين
	bk("smd-d1", "smd-a2", `status = 'COMPLETED', "completedAt" = now(), "amountCollected" = 40000, "bookingType" = 'INTERNAL'`) // ينحوّل للديكور بالتجربة
	bk("smd-d5", "", `status = 'COMPLETED', "completedAt" = now(), "amountCollected" = 25000`)                                // زبون دافع — ما يتحوّل
	bk("smd-d6", "", "")                                                                                                       // زبون شغّال — ما يتحوّل
	bk("smd-d7", "", `status = 'COMPLETED', "completedAt" = now()`)                                                          // زبون خلص بلا فلوس — يتحوّل
	bk("smd-d8", "", `status = 'COMPLETED', "completedAt" = now()`)                                                          // بيه فاتورة زبون — ما يتحوّل
	bk("smd-d2", "", done+`, "serviceId" = 'smd-sd', "amountCollected" = 30000`)                     // خدمة ديكور
	bk("smd-d3", "", done+`, "amountCollected" = 20000`)                                             // شغل هندسي — مو ديكور
	bk("smd-d4", "", done+`, "bookingType" = 'DECOR', "amountCollected" = 10000`)                    // حجز ديكور
	for _, a := range [][3]string{{"smd-d1", "smd-t", "TECH_1"}, {"smd-d1", "smd-l", "TECH_2"}, {"smd-d2", "smd-t", "TECH_1"}, {"smd-d4", "smd-l", "TECH_1"}, {"smd-b1", "smd-t", "TECH_1"}, {"smd-b1", "smd-l", "TECH_2"}, {"smd-b4", "smd-l", "TECH_1"}} {
		db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES (gen_random_uuid()::text, $1, $2, $3::"TechnicianRole")`, a[0], a[1], a[2])
	}
	inv := func(id, booking, status string, total float64, systems, extra string) {
		db.MustExec(`INSERT INTO "LeaderInvoice"(id, "bookingId", "employeeId", "accountingCode", status, "netTotal", systems)
			VALUES ($1, $2, 'smd-l', $1, $3, $4, $5::jsonb)`, id, booking, status, total, systems)
		if extra != "" {
			db.MustExec(`UPDATE "LeaderInvoice" SET `+extra+` WHERE id = $1`, id)
		}
	}
	inv("smd-i1", "smd-b1", "PENDING", 100000, `["كاميرات"]`, "")
	inv("smd-i2", "smd-b2", "PENDING", 50000, `["شغل داخل الشركة"]`, "")
	inv("smd-i3", "smd-b3", "PENDING", 30000, `["كاميرات"]`, `"revokedAt" = now()`) // مسحوبة — برّه
	inv("smd-i4", "smd-b3", "DRAFT", 25000, `["كاميرات"]`, "")                      // مسودة — برّه
	inv("smd-i5", "smd-b4", "PENDING", 70000, `["كاميرات"]`, "")
	inv("smd-i6", "smd-b1", "PENDING", 5000, `["كاميرات"]`, "")
	inv("smd-i7", "smd-d4", "PENDING", 20000, `["شغل داخل الشركة"]`, "") // شغل ديكور داخلي بفاتورة
	inv("smd-i8", "smd-b7", "PENDING", 11000, `["كاميرات"]`, "")
	inv("smd-i9", "smd-d8", "PENDING", 8000, `["كاميرات"]`, "")
	return db
}

func TestShiftMoneyDetails_Live(t *testing.T) {
	db := smdDB(t)
	c := NewCompanyCosts(db)
	month := timeutil.ThisPeriod()
	from, to, _ := timeutil.PeriodStart(month)

	// ١) مجموع قائمة الحجوزات = «طلّع» الكارت بالضبط
	got := c.shiftBrought(from, to)
	for _, sh := range []string{"MORNING", "EVENING"} {
		d, err := c.ShiftMoney(month, sh, "")
		if err != nil {
			t.Fatal(err)
		}
		if d.BookingsTotal != math.Round(got[sh][0]) || d.BookingsCount != int(got[sh][1]) {
			t.Errorf("%s: القائمة %v (%d حجز) ≠ طلّع %v (%v)", sh, d.BookingsTotal, d.BookingsCount, got[sh][0], got[sh][1])
		}
		if d.CustomerTotal+d.InternalInvoices != d.BookingsTotal {
			t.Errorf("%s: زبائن %v + داخلي %v ≠ %v", sh, d.CustomerTotal, d.InternalInvoices, d.BookingsTotal)
		}
	}
	m, _ := c.ShiftMoney(month, "MORNING", "")
	codes := map[string]bool{}
	for _, r := range m.Bookings {
		codes[r.InvoiceID] = true
		if r.InvoiceID == "smd-i2" && !r.Internal {
			t.Error("فاتورة «شغل داخل الشركة» لازم تتعلّم داخلي")
		}
	}
	for id, want := range map[string]bool{"smd-i1": true, "smd-i2": true, "smd-i6": true, "smd-i8": true, "smd-i3": false, "smd-i4": false, "smd-i5": false} {
		if codes[id] != want {
			t.Errorf("الفاتورة %s بالصباحي = %v، المطلوب %v", id, codes[id], want)
		}
	}

	// ٢) الشغل الداخلي = نفس تعريف «الأعمال داخل الشركة» لحجوزات منسّقين الشفت
	rep, err := repository.NewInternalWorksRepository(db).Monthly(month)
	if err != nil {
		t.Fatal(err)
	}
	monthly := map[string]float64{}
	for _, w := range rep.Works {
		monthly[w.Code] = w.Amount
	}
	inList := map[string]bool{}
	for _, r := range m.Internal {
		inList[r.Code] = true
		if a, ok := monthly[r.Code]; !ok || a != r.Amount {
			t.Errorf("%s بقائمة الشفت (%v) بس مو بالتقرير بنفس القيمة (%v، %v)", r.Code, r.Amount, a, ok)
		}
	}
	for _, code := range []string{"SMD-B2", "SMD-B5"} {
		if !inList[code] {
			t.Errorf("%s شغل داخلي خلص لمنسّق صباحي — لازم يطلع", code)
		}
	}
	for _, code := range []string{"SMD-B6", "SMD-D2", "SMD-B1"} {
		if inList[code] {
			t.Errorf("%s ما لازم يطلع بشغل الصباحي الداخلي", code)
		}
	}
	if m.InternalTotal != 15000+50000 {
		t.Errorf("قيمة الشغل الداخلي %v", m.InternalTotal)
	}
	// المستلم والفاتورة الداخلية منفصلين، والفاتورة الي هي أصلاً بـ«طلّع» تنعرف (ما تنحسب مرتين بعين المالك)
	for _, r := range m.Internal {
		if r.Collected+r.Invoices != r.Amount {
			t.Errorf("%s: مستلم %v + فاتورة %v ≠ %v", r.Code, r.Collected, r.Invoices, r.Amount)
		}
		if r.Code == "SMD-B2" && (r.Invoices != 50000 || r.InTalla != 50000) {
			t.Errorf("SMD-B2: فاتورة %v، بطلّع %v", r.Invoices, r.InTalla)
		}
	}
	if m.InternalInTalla != 50000 || m.InternalInTalla > m.InternalInvoices {
		t.Errorf("الداخل أصلاً بطلّع %v (فواتير داخلية بالكارت %v)", m.InternalInTalla, m.InternalInvoices)
	}

	// ٣) فلتر المنسّق: بس الي ثبّتها، ومجموعه = سطره بجدول الإداريين
	a1, _ := c.ShiftMoney(month, "MORNING", "smd-a1")
	if a1.Employee != "منسق صباحي أ" {
		t.Errorf("اسم المنسّق: %q", a1.Employee)
	}
	for _, r := range a1.Bookings {
		if r.AdminID != "smd-a1" {
			t.Errorf("فلتر المنسّق طلّع حجز %s لغيره", r.Code)
		}
	}
	if a1.BookingsTotal != 105000 || len(a1.Bookings) != 2 || a1.BookingsCount != 1 {
		t.Errorf("منسّق أ: %v / %d فاتورة / %d حجز", a1.BookingsTotal, len(a1.Bookings), a1.BookingsCount)
	}
	for _, r := range a1.Internal {
		if r.AdminID != "smd-a1" {
			t.Errorf("فلتر المنسّق بالشغل الداخلي طلّع %s", r.Code)
		}
	}
	if len(a1.Internal) != 1 || a1.Internal[0].Code != "SMD-B5" {
		t.Errorf("شغل منسّق أ الداخلي: %+v", a1.Internal)
	}
	var bad ErrShiftInput
	if _, err := c.ShiftMoney(month, "NIGHT", ""); !errors.As(err, &bad) {
		t.Errorf("شفت غلط لازم يرفض كخطأ إدخال: %v", err)
	}
	if _, err := c.ShiftMoney("2026-99", "MORNING", ""); !errors.As(err, &bad) {
		t.Errorf("شهر غلط لازم يرفض كخطأ إدخال: %v", err)
	}
	// الي ثبّت وهو مو إداري حجوزات: فلتره يوصل لفواتيره
	x, _ := c.ShiftMoney(month, "MORNING", "smd-t")
	if x.BookingsTotal != 11000 || len(x.Bookings) != 1 || x.Bookings[0].InvoiceID != "smd-i8" {
		t.Errorf("فلتر الفني الي ثبّت: %v %+v", x.BookingsTotal, x.Bookings)
	}

	// ٤) الكارت (ShiftDetails) نفسه: X = A + B وما تغيّر «طلّع»
	full, err := c.Report(month, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, sd := range c.ShiftDetails(full) {
		if sd.CustomerTotal+sd.InternalInvoices != sd.Brought {
			t.Errorf("%s: الكارت %v ≠ %v + %v", sd.Shift, sd.Brought, sd.CustomerTotal, sd.InternalInvoices)
		}
		// سطور جدول الإداريين مجموعها = «طلّع» (حتى الي ثبّت وهو مو إداري حجوزات)
		var sum float64
		other := map[string]bool{}
		for _, a := range sd.Admins {
			sum += a.Brought
			other[a.EmployeeID] = a.Other
		}
		if math.Round(sum) != sd.Brought {
			t.Errorf("%s: مجموع الإداريين %v ≠ طلّع %v", sd.Shift, sum, sd.Brought)
		}
		if sd.Shift == "MORNING" {
			if o, ok := other["smd-t"]; !ok || !o {
				t.Errorf("الفني الي ثبّت لازم يطلع «مو إداري حجوزات»: %v %v", ok, o)
			}
			if _, ok := other["smd-l"]; ok {
				t.Error("الليدر ما ثبّت شي — ما يطلع بجدول الإداريين")
			}
			if o := other["smd-a1"]; o {
				t.Error("إداري الحجوزات مو «غيره»")
			}
		}
		if sd.Shift == "MORNING" {
			for _, a := range sd.Admins {
				if a.EmployeeID == "smd-a1" && a.Brought != a1.BookingsTotal {
					t.Errorf("جدول الإداريين %v ≠ فلتر المنسّق %v", a.Brought, a1.BookingsTotal)
				}
			}
		}
	}

	// ٥) «لكل موظف»: سطور فلوسه = «دخّل لحد هسه»
	for _, tg := range full.Targets {
		if !strings.HasPrefix(tg.EmployeeID, "smd-") {
			continue
		}
		em, err := c.EmployeeMoney(full, tg.EmployeeID)
		if err != nil || em == nil {
			t.Fatalf("%s: %v", tg.EmployeeID, err)
		}
		if em.Total != tg.Brought {
			t.Errorf("%s: السطور %v ≠ دخّل %v", tg.Name, em.Total, tg.Brought)
		}
		if tg.EmployeeID == "smd-l" && len(em.Items) == 0 {
			t.Error("الليدر بلا سطور")
		}
	}
	if em, _ := c.EmployeeMoney(full, "smd-a1"); em != nil {
		t.Error("المنسّق مو بالترتيب — ما تطلع فلوسه")
	}
}

func TestDecorInHouse_Live(t *testing.T) {
	db := smdDB(t)
	month := timeutil.ThisPeriod()
	br := repository.NewBookingRepository(db)
	// سجل التدقيق ما ينحذف — نقرا بس الي انكتب بهالتشغيلة
	var start time.Time
	db.Get(&start, `SELECT now() - interval '1 second'`)
	var rule repository.DecorTransferError
	if err := br.MarkInHouseDecor("smd-d1", true, "  ", "smd-a1"); !errors.As(err, &rule) {
		t.Fatal("بلا سبب لازم يرفض")
	}
	if err := br.MarkInHouseDecor("smd-nope", true, "سبب", "smd-a1"); !errors.Is(err, repository.ErrBookingNotFound) {
		t.Errorf("حجز مو موجود: %v", err)
	}
	// (مراجعة 12-06) فلوس زبون حقيقية ما تصير «تقدير» — وحجز شغّال ما يفلت من فحوصات الميدان
	for id, why := range map[string]string{"smd-d5": "مستلم من الزبون", "smd-d8": "فاتورة زبون", "smd-d6": "بعده ما خلص"} {
		if err := br.MarkInHouseDecor(id, true, "تجربة", "smd-a1"); !errors.As(err, &rule) {
			t.Errorf("%s (%s) لازم يرفض: %v", id, why, err)
		}
		var l string
		db.Get(&l, `SELECT "workLocation" FROM "Booking" WHERE id = $1`, id)
		if l == "IN_HOUSE" {
			t.Errorf("%s انحط داخل الشركة رغم الرفض", id)
		}
	}
	if err := br.MarkInHouseDecor("smd-d7", true, "رفوف للمخزن", "smd-a1"); err != nil {
		t.Errorf("حجز زبون خلص بلا فلوس يتحوّل: %v", err)
	}
	if err := br.MarkInHouseDecor("smd-d1", true, "قواطع جبس للمخزن", "smd-a1"); err != nil {
		t.Fatal(err)
	}
	if err := br.MarkInHouseDecor("smd-d1", true, "مرة ثانية", "smd-a1"); err == nil {
		t.Error("التحويل مرتين لازم يرفض")
	}
	var loc string
	db.Get(&loc, `SELECT "workLocation" FROM "Booking" WHERE id = 'smd-d1'`)
	if loc != "IN_HOUSE" {
		t.Errorf("بعد التحويل مكان الشغل %s", loc)
	}
	rep, err := repository.NewInternalWorksRepository(db).Monthly(month)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	var transferred bool
	for _, w := range rep.Decor.Works {
		if strings.HasPrefix(w.Code, "SMD-") {
			got[w.Code] = true
		}
		if w.Code == "SMD-D1" {
			transferred = w.Transferred
		}
	}
	for code, want := range map[string]bool{"SMD-D1": true, "SMD-D2": true, "SMD-D4": true, "SMD-D7": true, "SMD-D3": false, "SMD-D5": false, "SMD-D8": false, "SMD-B2": false} {
		if got[code] != want {
			t.Errorf("قسم الديكور %s = %v، المطلوب %v", code, got[code], want)
		}
	}
	if !transferred {
		t.Error("SMD-D1 لازم يبين «محوّل»")
	}
	var sum float64
	for _, w := range rep.Decor.Works {
		sum += w.Amount
	}
	if rep.Decor.Count != len(rep.Decor.Works) || math.Abs(rep.Decor.Amount-sum) > 0.01 {
		t.Errorf("مجموع القسم %d/%v ≠ %d/%v", rep.Decor.Count, rep.Decor.Amount, len(rep.Decor.Works), sum)
	}
	crew := map[string][2]float64{}
	for _, c := range rep.Decor.Crew {
		crew[c.EmployeeName] = [2]float64{float64(c.Count), c.Amount}
	}
	// D1 (40000) بين الفني والليدر، D2 (30000) للفني، D4 (10000 + فاتورة داخلية 20000) لليدر، D7 بلا كادر
	if v := crew["فني تجربة"]; v[0] != 2 || math.Abs(v[1]-50000) > 0.01 {
		t.Errorf("إنتاجية الفني %v", v)
	}
	if v := crew["ليدر تجربة"]; v[0] != 2 || math.Abs(v[1]-50000) > 0.01 {
		t.Errorf("إنتاجية الليدر %v", v)
	}

	// القيمة تقدير: ما تدخل الإيراد (نفس قاعدة بلاغ #70) — الحجز ما صار له فاتورة ولا تغيّر نوعه
	var typ string
	db.Get(&typ, `SELECT "bookingType"::text FROM "Booking" WHERE id = 'smd-d1'`)
	if typ != "INTERNAL" {
		t.Errorf("التحويل غيّر نوع الحجز: %s", typ)
	}

	// السبب بسجل الحجز، والرجوع يرجّع مكان الشغل مثل ما چان
	acts := repository.NewEmployeeActivityRepository(db)
	all, err := acts.DecorTransfers("smd-d1")
	lines := all[:0]
	for _, l := range all {
		if l.At.After(start) {
			lines = append(lines, l)
		}
	}
	if err != nil || len(lines) != 1 || lines[0].Reason != "قواطع جبس للمخزن" || lines[0].By != "منسق صباحي أ" {
		t.Fatalf("السجل: %+v %v", lines, err)
	}
	if err := br.MarkInHouseDecor("smd-d1", false, "انحسب بالغلط", "smd-a1"); err != nil {
		t.Fatal(err)
	}
	db.Get(&loc, `SELECT "workLocation" FROM "Booking" WHERE id = 'smd-d1'`)
	if loc != "ON_SITE" {
		t.Errorf("الرجوع ما رجّع مكان الشغل: %s", loc)
	}
	allHist, _ := NewEmployeeActivityService(acts).BookingHistory("smd-d1")
	hist := allHist[:0]
	for _, h := range allHist {
		if h.At.After(start) {
			hist = append(hist, h)
		}
	}
	if len(hist) != 2 || !strings.Contains(hist[0].Text, "انحسب بالغلط") || !strings.Contains(hist[1].Text, "قواطع جبس") {
		t.Errorf("سجل الحجز: %+v", hist)
	}
	if err := br.MarkInHouseDecor("smd-d1", false, "مرة ثانية", "smd-a1"); err == nil {
		t.Error("الرجوع لحجز مو محوّل لازم يرفض")
	}
}
