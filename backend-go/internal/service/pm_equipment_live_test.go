package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmEquipmentLive سجل المعدات: الترقيم، والتحقق، والتشغيل يكتب مصروفه، وحد 24 ساعة باليوم
// عبر المشاريع، والإلغاء يلغي المصروف، ومصروف التشغيل ما ينلغي من شاشة المصاريف.
func TestPmEquipmentLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول آليات', $2, 'ADMIN', 'ACTIVE')`, a, "eq_"+a[:6])
	s := NewPmService(db)
	st, en := s.Today().AddDate(0, -1, 0).Format("2006-01-02"), s.Today().AddDate(0, 6, 0).Format("2006-01-02")
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "construction", Status: "active", ClientName: "زبون", StartDate: &st, EndDate: &en})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع معدات أول"), mk("مشروع معدات ثاني")
	party, err := s.AddParty(a, PmPartyInput{Name: "مؤجر آليات " + a[:6], Trade: "supplier"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`DELETE FROM "PmEquipmentUse" WHERE "projectId"=$1`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmCost" WHERE "projectId"=$1`, p)         //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)        //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)               //nolint:errcheck
		}
		for _, id := range ids {
			db.Exec(`DELETE FROM "PmEquipment" WHERE id=$1`, id) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmParty" WHERE id=$1`, party) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)    //nolint:errcheck
	}()
	for _, b := range []PmEquipmentInput{
		{Name: "ح", Kind: "حفارة", Ownership: "owned"},
		{Name: "حفارة كوماتسو", Kind: "حفارة", Ownership: "leased"},
		{Name: "حفارة كوماتسو", Kind: "حفارة", Ownership: "owned", PartyID: &party},
		{Name: "حفارة كوماتسو", Kind: "حفارة", Ownership: "owned", HourlyCost: -5},
	} {
		if _, err := s.AddEquipment(a, b); err == nil {
			t.Fatalf("معدة غلط مرت %+v", b)
		}
	}
	e1, err := s.AddEquipment(a, PmEquipmentInput{Name: "حفارة كوماتسو PC200", Kind: "حفارة", Ownership: "owned", HourlyCost: 40000})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := s.AddEquipment(a, PmEquipmentInput{Name: "رافعة 25 طن", Kind: "رافعة", Ownership: "rented", PartyID: &party, HourlyCost: 75000})
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, e1, e2)
	var c1, c2 string
	db.Get(&c1, `SELECT code FROM "PmEquipment" WHERE id=$1`, e1) //nolint:errcheck
	db.Get(&c2, `SELECT code FROM "PmEquipment" WHERE id=$1`, e2) //nolint:errcheck
	if !strings.HasPrefix(c1, "EQ-") || c1 >= c2 {
		t.Fatal("الترقيم", c1, c2)
	}
	day := s.Today().Format("2006-01-02")
	u1, err := s.AddEquipmentUse(a, p1, PmEquipmentUseInput{EquipmentID: e1, UseDate: day, Hours: 6})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEquipmentUse(a, p2, PmEquipmentUseInput{EquipmentID: e1, UseDate: day, Hours: 18.5}); err == nil {
		t.Fatal("تجاوز 24 ساعة باليوم عبر المشاريع")
	}
	if _, err := s.AddEquipmentUse(a, p2, PmEquipmentUseInput{EquipmentID: e1, UseDate: day, Hours: 18}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEquipmentUse(a, p1, PmEquipmentUseInput{EquipmentID: e2, UseDate: s.Today().AddDate(0, 0, 1).Format("2006-01-02"), Hours: 2}); err == nil {
		t.Fatal("تشغيل للمستقبل")
	}
	if _, err := s.AddEquipmentUse(a, p1, PmEquipmentUseInput{EquipmentID: e2, UseDate: day, Hours: 2.5}); err != nil {
		t.Fatal(err)
	}
	var cost float64
	db.Get(&cost, `SELECT COALESCE(sum(amount),0)::float8 FROM "PmCost" WHERE "projectId"=$1 AND category='equipment' AND "voidedAt" IS NULL`, p1) //nolint:errcheck
	if cost != 6*40000+2.5*75000 {
		t.Fatal("مصروف المعدات على المشروع", cost)
	}
	// تغيير الكلفة ما يمس التشغيل السابق
	if err := s.UpdateEquipment(a, e1, PmEquipmentInput{Name: "حفارة كوماتسو PC200", Kind: "حفارة", Ownership: "owned", HourlyCost: 50000}); err != nil {
		t.Fatal(err)
	}
	uses, _ := s.EquipmentUses(p1, "")
	if len(uses) != 2 {
		t.Fatal("تشغيل المشروع", uses)
	}
	for _, u := range uses {
		if u.EquipmentID == e1 && (u.Rate != 40000 || u.Amount != 240000) {
			t.Fatal("الكلفة القديمة تغيّرت", u)
		}
	}
	// مصروف التشغيل ما ينلغي من المصاريف
	var costID string
	db.Get(&costID, `SELECT "costId" FROM "PmEquipmentUse" WHERE id=$1`, u1) //nolint:errcheck
	if err := s.VoidCost(a, costID, "تجربة إلغاء مباشر"); err == nil {
		t.Fatal("مصروف التشغيل انلغى من المصاريف")
	}
	if err := s.VoidEquipmentUse(a, u1, "غلط بالساعات"); err != nil {
		t.Fatal(err)
	}
	db.Get(&cost, `SELECT COALESCE(sum(amount),0)::float8 FROM "PmCost" WHERE "projectId"=$1 AND category='equipment' AND "voidedAt" IS NULL`, p1) //nolint:errcheck
	if cost != 2.5*75000 {
		t.Fatal("المصروف ما انلغى ويا التشغيل", cost)
	}
	if err := s.VoidEquipmentUse(a, u1, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مكرر")
	}
	list, err := s.Equipment()
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range list {
		if q.ID == e1 && (q.HoursTotal != 18 || q.CostTotal != 18*40000 || q.LastProject == nil) {
			t.Fatalf("إحصاءات المعدة %+v", q)
		}
	}
	if err := s.RetireEquipment(a, e2, "أُرجعت للمؤجر"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEquipmentUse(a, p1, PmEquipmentUseInput{EquipmentID: e2, UseDate: day, Hours: 1}); err == nil {
		t.Fatal("معدة موقوفة اشتغلت")
	}
	// القاعدة: مبلغ بلا مصروف مرفوض
	if _, err := db.Exec(`INSERT INTO "PmEquipmentUse" ("equipmentId","projectId","useDate",hours,rate,amount,"createdById") VALUES ($1,$2,$3,1,100,100,$4)`, e1, p1, day, a); err == nil {
		t.Fatal("القاعدة قبلت مبلغاً بلا مصروف")
	}
	if _, err := db.Exec(`UPDATE "PmEquipment" SET "retiredAt"=now(), "retiredById"=$2 WHERE id=$1 AND "retiredAt" IS NULL`, e1, a); err == nil {
		t.Fatal("القاعدة قبلت إيقاف معدة بلا سبب")
	}
	if _, err := db.Exec(`UPDATE "PmEquipmentUse" SET "voidedAt"=now(), "voidedById"=$2 WHERE "projectId"=$1 AND "voidedAt" IS NULL`, p1, a); err == nil {
		t.Fatal("القاعدة قبلت إلغاء تشغيل بلا سبب")
	}
}
