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

// TestCmdCenterLive كل شاشات مركز القيادة تقرا من جداول النظام الحقيقية: نزرع حجزاً متأخراً،
// وحجزاً منجزاً بمبلغ، وموقعاً، ومصروفاً، ونتأكد إنهن يطلعن بالأرقام والإنذارات والتقارير.
func TestCmdCenterLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	s := NewCmdCenterService(db)
	// خط الأساس قبل الزرع — القاعدة ممكن بيها بيانات اختبارات ثانية
	base, err := s.Overview()
	if err != nil {
		t.Fatal(err)
	}
	tile := func(o *CmdOverview, k string) float64 {
		for _, x := range o.Tiles {
			if x.Key == k {
				return x.Value
			}
		}
		t.Fatalf("ماكو بطاقة %s", k)
		return 0
	}
	baseRep, err := s.Report(s.today().Format("2006-01-02"), s.today().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}

	tag := uuid.NewString()[:8]
	emp, cust, b1, b2, sv := "e-"+tag, "c-"+tag, "b1-"+tag, "b2-"+tag, "s-"+tag
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'فني تجربة القيادة', $2, 'TECHNICIAN', 'ACTIVE')`, emp, "cc_"+tag)
	db.MustExec(`INSERT INTO "Customer" (id, name, phone) VALUES ($1, 'زبون تجربة القيادة', $2)`, cust, "0770"+tag[:7])
	db.MustExec(`INSERT INTO "Service" (id, name) VALUES ($1, 'خدمة تجربة القيادة')`, sv)
	nowUTC := time.Now().UTC()
	// حجز تجاوز موعده بثلاث ساعات وما بدأ
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", "serviceId", status, "scheduledAt", "createdAt", "updatedAt")
		VALUES ($1, $2, $3, $4, 'CONFIRMED', $5, $6, $6)`, b1, "CC-"+tag, cust, sv, nowUTC.Add(-3*time.Hour), nowUTC)
	// حجز منجز هسه بمبلغ
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", "serviceId", status, "scheduledAt", "completedAt", "amountCollected", "createdAt", "updatedAt")
		VALUES ($1, $2, $3, $4, 'COMPLETED', $5, $5, 250000, $5, $5)`, b2, "CD-"+tag, cust, sv, nowUTC)
	db.MustExec(`INSERT INTO "LocationPing" (id, "employeeId", "bookingId", latitude, longitude, "createdAt") VALUES ($1, $2, $3, 33.31, 44.36, $4)`, "p-"+tag, emp, b1, nowUTC)
	db.MustExec(`INSERT INTO "Expense" (id, "employeeId", amount, description, status, "createdAt") VALUES ($1, $2, 15000, 'وقود تجربة', 'PENDING', $3)`, "x-"+tag, emp, nowUTC)
	defer func() {
		db.Exec(`DELETE FROM "LocationPing" WHERE id = $1`, "p-"+tag) //nolint:errcheck
		db.Exec(`DELETE FROM "Expense" WHERE id = $1`, "x-"+tag)      //nolint:errcheck
		db.Exec(`DELETE FROM "Booking" WHERE id IN ($1, $2)`, b1, b2) //nolint:errcheck
		db.Exec(`DELETE FROM "Service" WHERE id = $1`, sv)            //nolint:errcheck
		db.Exec(`DELETE FROM "Customer" WHERE id = $1`, cust)         //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, emp)          //nolint:errcheck
	}()

	o, err := s.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if tile(o, "field") < tile(base, "field")+1 {
		t.Fatal("الموقع الجديد ما انحسب بالميدان", o.Tiles)
	}
	if tile(o, "alerts") < tile(base, "alerts")+1 {
		t.Fatal("الحجز المتأخر ما صار إنذاراً أحمر", o.Tiles)
	}
	ping := false
	for _, p := range o.Pings {
		ping = ping || (p.EmployeeID == emp && p.Booking != nil && *p.Booking == "CC-"+tag)
	}
	if !ping {
		t.Fatal("الموقع ما طلع بخريطة الحركة")
	}
	ev := map[string]bool{}
	for _, e := range o.Events {
		ev[e.Kind+"|"+e.Title] = true
	}
	if !ev["booking|حجز جديد CC-"+tag] || !ev["done|أُنجز الحجز CD-"+tag] || !ev["expense|طلب مصروف 15,000 د.ع"] {
		t.Fatal("الأحداث ناقصة", o.Events)
	}

	al, err := s.Alerts()
	if err != nil {
		t.Fatal(err)
	}
	late, exp := false, false
	for _, a := range al {
		for _, it := range a.Items {
			late = late || (a.Level == "red" && strings.HasPrefix(it, "CC-"+tag))
			exp = exp || (a.Level == "warn" && strings.Contains(it, "وقود تجربة"))
		}
	}
	if !late || !exp {
		t.Fatal("الإنذارات ناقصة", al)
	}

	if _, err := s.Pulse(); err != nil {
		t.Fatal(err)
	}
	ops, err := s.Ops()
	if err != nil {
		t.Fatal(err)
	}
	if ops.Staff.Active < 1 {
		t.Fatal("الكوادر", ops.Staff)
	}
	m, err := s.Money("")
	if err != nil {
		t.Fatal(err)
	}
	if m.In < 250000 || m.Net != m.In-m.Out {
		t.Fatal("المال", m)
	}
	if _, err := s.Money("2026-13"); err == nil {
		t.Fatal("شهر غلط مر")
	}
	if c, err := s.Customers(); err != nil || c.Total < 1 || len(c.Months) != 6 {
		t.Fatal("الزبائن", c, err)
	}
	f, err := s.Field()
	if err != nil {
		t.Fatal(err)
	}
	svc := false
	for _, x := range f.Services {
		svc = svc || (x.Label == "خدمة تجربة القيادة" && x.Open >= 1 && x.Month >= 1 && x.Collected >= 250000)
	}
	if !svc {
		t.Fatal("الخدمة ما طلعت بالميدان", f.Services)
	}
	sp, err := s.Support()
	if err != nil {
		t.Fatal(err)
	}
	if sp.Accounts.PendingCount < 1 || sp.Accounts.PendingSum < 15000 {
		t.Fatal("الحسابات", sp.Accounts)
	}

	day := s.today().Format("2006-01-02")
	rep, err := s.Report(day, day)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Days) != 1 || rep.Totals.Created != baseRep.Totals.Created+2 || rep.Totals.Completed != baseRep.Totals.Completed+1 ||
		rep.Totals.Collected != baseRep.Totals.Collected+250000 {
		t.Fatal("التقرير", rep.Totals, baseRep.Totals)
	}
	for _, bad := range [][2]string{{"x", day}, {day, "2020-01-01"}, {"2024-01-01", "2026-01-01"}} {
		if _, err := s.Report(bad[0], bad[1]); err == nil {
			t.Fatal("مدة غلط مرت", bad)
		}
	}
	if _, err := s.Sessions(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Audit(""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Audit("denied"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ScopeOptions(); err != nil {
		t.Fatal(err)
	}
}
