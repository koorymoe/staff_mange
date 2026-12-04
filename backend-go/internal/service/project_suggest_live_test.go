package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// (12-04 بلاغ #67) اللي يضيف المشروع يقترح منو يتوجّه إله — اقتراح بس: ينحفظ
// ويطلع للإدارة، بس المشروع ما يتوجّه، والموظف الغلط ينرفض.
func TestProjectSuggestedDelegateLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`DELETE FROM "Project" WHERE name LIKE 'ps-%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ps-%'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Employee"(id, name, role, status) VALUES ('ps-by', 'ps مدير خدمة', 'SERVICE_MANAGER', 'ACTIVE'), ('ps-eng', 'ps مهندس', 'ENGINEER', 'ACTIVE'), ('ps-off', 'ps منفك', 'ENGINEER', 'INACTIVE')`)
	repo := repository.NewProjectRepository(db)
	svc := NewProjectService(repo)
	str := func(s string) *string { return &s }
	by := "ps-by"

	p, err := svc.Create(model.CreateProjectRequest{Name: "ps-أ", SuggestedDelegateID: str("ps-eng"), SuggestedDelegateNote: str("  عنده خبرة طاقة  ")}, &by)
	if err != nil {
		t.Fatal(err)
	}
	if p.SuggestedDelegateID == nil || *p.SuggestedDelegateID != "ps-eng" || p.SuggestedDelegateNote == nil || *p.SuggestedDelegateNote != "عنده خبرة طاقة" {
		t.Errorf("TestRule_67_SuggestionSaved: %v %v", p.SuggestedDelegateID, p.SuggestedDelegateNote)
	}
	if p.DelegatedToEmployeeID != nil {
		t.Errorf("TestRule_67_SuggestionDoesNotDelegate: انوجّه لـ%v", *p.DelegatedToEmployeeID)
	}
	if ok, _ := repo.IsDelegatedTo(p.ID, "ps-eng"); ok {
		t.Error("TestRule_67_SuggestionDoesNotDelegate: المقترح صار يتحكم بالمشروع")
	}
	// الإدارة تشوف الاقتراح ويا اسمه بالقائمة
	list, err := repo.List()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		if x.ID == p.ID {
			found = x.SuggestedDelegateName != nil && *x.SuggestedDelegateName == "ps مهندس"
		}
	}
	if !found {
		t.Error("TestRule_67_AdminSeesSuggestion: الاسم ما طلع بالقائمة")
	}
	for _, bad := range []string{"ps-off", "ps-ghost"} {
		if _, err := svc.Create(model.CreateProjectRequest{Name: "ps-ب", SuggestedDelegateID: str(bad)}, &by); err == nil {
			t.Errorf("TestRule_67_SuggestActiveOnly: %s انقبل", bad)
		}
	}
	// بلا اقتراح مثل قبل
	if p2, err := svc.Create(model.CreateProjectRequest{Name: "ps-ج", SuggestedDelegateID: str("")}, &by); err != nil || p2.SuggestedDelegateID != nil {
		t.Errorf("بلا اقتراح: %v %v", err, p2)
	}
}
