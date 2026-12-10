package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/elecdesign"
)

// ⚡ (12-10) تصميم الكهرباء: المصمم يحفظ ويطبّق اقتراح ويرسل، والمراجع غيره يعتمد، والفني ما يشوف شي.
func TestElecDesignLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	des, rev, tech := uuid.NewString(), uuid.NewString(), uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES
		($1, 'مصممة', $4, 'DESIGNER', 'ACTIVE'), ($2, 'مراجع', $5, 'ADMIN', 'ACTIVE'), ($3, 'فني', $6, 'TECHNICIAN', 'ACTIVE')`,
		des, rev, tech, "ed_"+des[:6], "ed_"+rev[:6], "ed_"+tech[:6])
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "ElecSuggestion" WHERE "designId" IN (SELECT id FROM "ElecDesign" WHERE "designerId" = $1)`, des) //nolint:errcheck
		db.Exec(`DELETE FROM "ElecDesign" WHERE "designerId" = $1`, des)                                                       //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1, $2, $3)`, des, rev, tech)                                             //nolint:errcheck
	})
	s := NewElecDesignService(db, NewDesignSetService(db, nil, nil), nil)
	D, R, T := Who{ID: des, Role: "DESIGNER"}, Who{ID: rev, Role: "ADMIN"}, Who{ID: tech, Role: "TECHNICIAN"}

	if _, err := s.Create(T, ElecDesignInput{Title: "فني"}); err != ErrDesignHidden {
		t.Fatal("الفني سوّى تصميم")
	}
	id, err := s.Create(D, ElecDesignInput{Title: "بيت تجربة"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(T, id); err != ErrDesignHidden {
		t.Fatal("الفني شاف التصميم")
	}
	if err := s.Submit(D, id); err == nil {
		t.Fatal("انرسل بلا أحمال")
	}
	in := elecdesign.Defaults()
	in.Loads.Items = []elecdesign.Appliance{{Name: "مكيف", Watts: 1800, Qty: 2, DayHours: 8, NightHours: 4, Surge: 3}, {Name: "إنارة", Watts: 15, Qty: 20, DayHours: 2, NightHours: 6, Surge: 1}}
	in.Battery.UnitAh = 50 // بطاريات صغيرة ← المساعد يقترح خلايا أكبر
	if _, err := s.Save(D, id, ElecSaveInput{Inputs: in, Overrides: elecdesign.Overrides{"bad": 1}}); err == nil {
		t.Fatal("رقم يدوي على حقل مو معروف انقبل")
	}
	if _, err := s.Save(D, id, ElecSaveInput{Inputs: in, Overrides: elecdesign.Overrides{"ats.mainBreaker": 63}}); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Get(D, id)
	if d.Overrides["ats.mainBreaker"] != 63 || !d.Editable {
		t.Fatalf("اليدوي ما انحفظ: %+v", d.Overrides)
	}
	if _, err := s.Copilot(D, id); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Get(D, id)
	var apply string
	for _, g := range d.Suggestions {
		if g.Decision == "pending" && string(g.Apply) != "null" {
			apply = g.ID
			break
		}
	}
	if apply != "" {
		if err := s.Decide(D, apply, "accepted"); err != nil {
			t.Fatal(err)
		}
		if err := s.Decide(D, apply, "accepted"); err == nil {
			t.Fatal("نفس الاقتراح انطبق مرتين")
		}
	}
	if err := s.Submit(D, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(D, id, ElecSaveInput{Inputs: in}); err == nil {
		t.Fatal("انعدّل وهو مرسل")
	}
	if err := s.Review(D, id, "approve", "تمام تمام"); err == nil {
		t.Fatal("المصمم اعتمد تصميمه")
	}
	if err := s.Review(R, id, "return", ""); err == nil {
		t.Fatal("انرجع بلا سبب")
	}
	if err := s.Review(R, id, "approve", "مطابق للمواصفات"); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.List(R, "all")
	found := false
	for _, r := range rows {
		if r.ID == id && r.Status == "approved" {
			found = true
		}
	}
	if !found {
		t.Fatal("المراجع ما شاف المعتمد")
	}
	if err := s.Archive(D, id, "x"); err == nil {
		t.Fatal("أرشفة بلا سبب")
	}
}
