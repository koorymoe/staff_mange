package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/formula"
	"staffmange-api/internal/repository"
)

// دازاي 12-14: 📏 مقاس الوحدات — خانات كل وحدة تنقرا من القاعدة لكل شهر، ومسودات السجل الموحد
// تنزرع مرة وحدة وتنتظر الاعتماد، والمعتمدة تطلع بالمقاس بنسبتها واتجاهها.
func TestFormulaUnitsLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "FormulaDraft" WHERE request LIKE $1 || '%'`, registerPrefix)
		db.Exec(`DELETE FROM "FormulaVersion" WHERE "formulaId" IN (SELECT id FROM "Formula" WHERE module LIKE 'unit_%')`)
		db.Exec(`DELETE FROM "FormulaAlert" WHERE "formulaId" IN (SELECT id FROM "Formula" WHERE module LIKE 'unit_%')`)
		db.Exec(`DELETE FROM "Formula" WHERE module LIKE 'unit_%'`)
		db.Exec(`DELETE FROM "SeedOnce" WHERE key = $1`, registerSeedKey)
		db.Exec(`DELETE FROM "ReworkClaim" WHERE "originalBookingId" LIKE 'ux_%'`)
		db.Exec(`DELETE FROM "BookingVisit" WHERE "bookingId" LIKE 'ux_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'ux_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'ux_cu'`)
		db.Exec(`DELETE FROM "VehicleLog" WHERE "vehicleId" = 'ux_v'`)
		db.Exec(`DELETE FROM "VehicleIncident" WHERE "vehicleId" = 'ux_v'`)
		db.Exec(`DELETE FROM "VehicleMission" WHERE "vehicleId" = 'ux_v'`)
		db.Exec(`DELETE FROM "Vehicle" WHERE id = 'ux_v'`)
		db.Exec(`DELETE FROM "Quotation" WHERE "quotationNumber" LIKE 'UX-%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'ux_emp'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	s := NewFormulaService(db, repository.NewNotificationRepository(db))
	var today time.Time
	db.Get(&today, `SELECT baghdad_today()::timestamp`)
	s.now = func() time.Time { return today.Add(12 * time.Hour) }
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	// ١) كل وحدة: كل خاناتها تنقرا لكل الأشهر بلا خطأ SQL، و١٢ شهر.
	units := 0
	for _, m := range formula.Modules() {
		if !m.IsUnit() {
			continue
		}
		units++
		recs, err := s.loadRecords(m, m.FieldNames(), "", "", 20)
		if err != nil {
			t.Fatalf("الوحدة %s: %v", m.Key, err)
		}
		if len(recs) != 12 || recs[0].ID != month {
			t.Fatalf("الوحدة %s: %d شهر، أولها %s", m.Key, len(recs), recs[0].ID)
		}
	}
	if units != 6 {
		t.Fatalf("الوحدات %d", units)
	}

	read := func(unit, field string) float64 {
		t.Helper()
		m := formula.ModuleByKey(unit)
		recs, err := s.loadRecords(m, []string{field}, month, "", 1)
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s.%s: %v", unit, field, err)
		}
		v := recs[0].vars[formula.Norm(field)]
		if v.IsNull() {
			return -1
		}
		return v.N
	}

	// ٢) الأرقام: قبل وبعد بيانات معروفة بهذا الشهر (القاعدة مشتركة ويا اختبارات ثانية، فنقيس الفرق).
	before := map[string]float64{}
	probes := [][2]string{
		{"unit_staff", "الحجوزات_المنجزة"}, {"unit_staff", "المنجزة_بالوقت"}, {"unit_staff", "ساعات_التنفيذ_الفعلية"},
		{"unit_quality", "منجزة_من_اول_مرة"}, {"unit_quality", "كلفة_اعادة_العمل"},
		{"unit_fleet", "عدد_الاعطال"}, {"unit_fleet", "لترات_الوقود"}, {"unit_fleet", "المسافة_المقطوعة"}, {"unit_fleet", "ايام_التوقف"},
		{"unit_media", "عروض_الاسعار"}, {"unit_media", "العروض_المتعاقد_عليها"},
	}
	for _, p := range probes {
		before[p[0]+"."+p[1]] = read(p[0], p[1])
	}
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('ux_cu', 'زبون مقاس', '07700009191')`)
	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES ('ux_emp', 'ux موظف', 'ADMIN') ON CONFLICT (id) DO NOTHING`)
	// حجز خلص بموعده، وحجز خلص بعد موعده بيومين وانرجعله (زيارة ثانية) — كلهم اليوم.
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "scheduledAt", "startedAt", "completedAt") VALUES
		('ux_b1', 'UX-1', 'ux_cu', 'COMPLETED', baghdad_today() + time '08:00', baghdad_today() + time '09:00', baghdad_today() + time '12:00'),
		('ux_b2', 'UX-2', 'ux_cu', 'COMPLETED', baghdad_today() - 2 + time '08:00', NULL, baghdad_today() + time '13:00')`)
	db.MustExec(`INSERT INTO "BookingVisit"(id, "bookingId", "visitNumber", outcome) VALUES ('ux_bv', 'ux_b2', 2, 'DONE')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status) VALUES ('ux_b3', 'UX-3', 'ux_cu', 'PENDING')`)
	db.MustExec(`INSERT INTO "ReworkClaim"(id, "fixBookingId", "originalBookingId", status, amount, "decidedAt", note, "createdById") VALUES ('ux_rc', 'ux_b3', 'ux_b1', 'APPROVED', 25000, now(), 'خطأ', 'ux_emp')`)
	// مركبة: عطل من يومين بعده مفتوح، تعبئة ٤٠ لتر، مهمة ٢٠٠ كم.
	db.MustExec(`INSERT INTO "Vehicle"(id, name, "plateNumber") VALUES ('ux_v', 'سيارة مقاس', 'UX-1')`)
	db.MustExec(`INSERT INTO "VehicleIncident"(id, "vehicleId", type, description, "createdAt") VALUES ('ux_vi', 'ux_v', 'FAULT', 'عطل', GREATEST(date_trunc('month', baghdad_today()), baghdad_today() - 1)::timestamp)`)
	db.MustExec(`INSERT INTO "VehicleLog"(id, "vehicleId", type, "performedAt", liters, cost) VALUES ('ux_vl', 'ux_v', 'FUEL', baghdad_today() + time '07:00', 40, 30000)`)
	db.MustExec(`INSERT INTO "VehicleMission"(id, "vehicleId", "driverId", purpose, destination, "startOdometer", "startedAt", "endedAt", "distanceKm", status) VALUES
		('ux_vm', 'ux_v', 'ux_emp', 'نقل', 'الموقع', 1000, baghdad_today() + time '08:00', baghdad_today() + time '11:00', 200, 'COMPLETED')`)
	db.MustExec(`INSERT INTO "Quotation"(id, "quotationNumber", "customerName", "netTotal", status, "createdByEmployeeId") VALUES
		('ux_q1', 'UX-Q1', 'زبون', 1000, 'ACCEPTED', 'ux_emp'), ('ux_q2', 'UX-Q2', 'زبون', 2000, 'SENT', 'ux_emp')`)

	want := map[string]float64{
		"unit_staff.الحجوزات_المنجزة": 2, "unit_staff.المنجزة_بالوقت": 1, "unit_staff.ساعات_التنفيذ_الفعلية": 3,
		"unit_quality.منجزة_من_اول_مرة": 0, // الأول عليه «خطأ فني» والثاني إله زيارة ثانية
		"unit_quality.كلفة_اعادة_العمل": 25000,
		"unit_fleet.عدد_الاعطال":        1, "unit_fleet.لترات_الوقود": 40, "unit_fleet.المسافة_المقطوعة": 200,
		"unit_media.عروض_الاسعار": 2, "unit_media.العروض_المتعاقد_عليها": 1,
	}
	for _, p := range probes {
		k := p[0] + "." + p[1]
		d := read(p[0], p[1]) - before[k]
		if w, ok := want[k]; ok && (d < w-0.01 || d > w+0.01) {
			t.Errorf("%s زاد %v، المفروض %v", k, d, w)
		}
	}
	if d := read("unit_fleet", "ايام_التوقف") - before["unit_fleet.ايام_التوقف"]; d <= 0 || d > 2.01 {
		t.Errorf("أيام التوقف زادت %v (عطل مفتوح من أمس أو أول الشهر لهسه)", d)
	}

	// ٣) المسودات: تنزرع مرة وحدة بس.
	n, err := s.SeedRegisterDrafts()
	if err != nil || n != 28 {
		t.Fatalf("الزرع: %d %v", n, err)
	}
	if n, err := s.SeedRegisterDrafts(); err != nil || n != 0 {
		t.Fatalf("الزرع الثاني لازم صفر: %d %v", n, err)
	}
	ds, err := s.Drafts("unit_staff")
	if err != nil {
		t.Fatal(err)
	}
	var sla *FormulaDraft
	for i := range ds {
		if strings.Contains(ds[i].Request, "بند 6أ:") {
			sla = &ds[i]
		}
	}
	if sla == nil || sla.Status != "proposed" || derefStr(sla.Direction) != formula.DirUp {
		t.Fatalf("مسودة SLA: %+v", sla)
	}
	got, err := s.GetDraft(sla.ID)
	if err != nil || got.Test == nil || !got.Test.OK {
		t.Fatalf("تجربة المسودة: %+v %v", got.Test, err)
	}

	// قبل الاعتماد: المقاس فاضي من المعادلات، والبند ينتظر اعتماد، والناقص بسببه.
	um, err := s.UnitMeasures()
	if err != nil {
		t.Fatal(err)
	}
	card := func(um *UnitMeasures, key string) UnitCard {
		for _, u := range um.Units {
			if u.Key == key {
				return u
			}
		}
		t.Fatalf("الوحدة %s ما طلعت", key)
		return UnitCard{}
	}
	staff := card(um, "unit_staff")
	if len(staff.Measures) != 0 || staff.Score != nil || len(staff.Pending) != 9 {
		t.Fatalf("قبل الاعتماد: %+v", staff)
	}
	pend5 := false
	for _, p := range staff.Pending {
		if p.No == "5" && p.Missing != "" && p.DraftID == "" {
			pend5 = true
		}
	}
	if !pend5 {
		t.Errorf("بند ٥ لازم يطلع ناقص بسبب: %+v", staff.Pending)
	}

	// ٤) الاعتماد: SLA (الأعلى أحسن) ودوران الكوادر (الأقل أحسن).
	f, err := s.ApplyDraft("", sla.ID, FormulaInput{})
	if err != nil || derefStr(f.Direction) != formula.DirUp || f.Module != "unit_staff" {
		t.Fatalf("اعتماد SLA: %+v %v", f, err)
	}
	vs, _ := s.Versions(f.ID)
	if len(vs) != 1 || vs[0].Source != "manual" || !strings.Contains(derefStr(vs[0].Note), "السجل الموحد") {
		t.Errorf("نسخة مسودة السجل: %+v", vs)
	}
	um, err = s.UnitMeasures()
	if err != nil {
		t.Fatal(err)
	}
	staff = card(um, "unit_staff")
	if len(staff.Measures) != 1 || len(staff.Pending) != 8 {
		t.Fatalf("بعد الاعتماد: %+v", staff)
	}
	m := staff.Measures[0]
	v, ok := numResult(m.Now)
	if !ok || v <= 0 || v > 100 || m.Score == nil || *m.Score != v || staff.Score == nil || *staff.Score != v {
		t.Fatalf("نتيجة SLA بالمقاس: %+v score=%v", m, staff.Score)
	}

	// معادلة نسبة «الأقل أحسن» تنقلب بالنسبة العامة.
	g, err := s.Create("", FormulaInput{Module: "unit_staff", Name: "نسبة ثابتة للاختبار", Expression: "30", ResultType: formula.TPct, Direction: formula.DirDown}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	um, _ = s.UnitMeasures()
	staff = card(um, "unit_staff")
	if len(staff.Measures) != 2 || staff.Measures[1].Score == nil || *staff.Measures[1].Score != 70 {
		t.Fatalf("القلب: %+v", staff.Measures)
	}
	if want := (v + 70) / 2; staff.Score == nil || *staff.Score < want-0.06 || *staff.Score > want+0.06 {
		t.Errorf("النسبة العامة %v، المفروض %v", staff.Score, want)
	}
	// اتجاه غلط ينرفض، والتعديل يحفظ الاتجاه.
	if _, err := s.Create("", FormulaInput{Module: "unit_staff", Name: "غلط", Expression: "1", ResultType: formula.TPct, Direction: "sideways"}, "manual"); err == nil {
		t.Error("اتجاه غير معروف لازم ينرفض")
	}
	g2, err := s.Update("", g.ID, FormulaInput{Name: g.Name, Expression: "30", ResultType: formula.TPct, Direction: formula.DirUp}, "manual")
	if err != nil || derefStr(g2.Direction) != formula.DirUp {
		t.Fatalf("تعديل الاتجاه: %+v %v", g2, err)
	}

	// الرفض: البند ما يرجع للمقاس كمنتظر، والزرع ما يعيده.
	ds, _ = s.Drafts("unit_fleet")
	for _, d := range ds {
		if strings.Contains(d.Request, "بند 26:") {
			if err := s.RejectDraft(d.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	um, _ = s.UnitMeasures()
	for _, p := range card(um, "unit_fleet").Pending {
		if p.No == "26" {
			t.Error("بند مرفوض رجع ينتظر")
		}
	}
	if n, _ := s.SeedRegisterDrafts(); n != 0 {
		t.Error("الزرع أعاد مسودات")
	}
}
