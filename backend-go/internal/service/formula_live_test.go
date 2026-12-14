package service

import (
	"errors"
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

// دازاي 12-13: 🧮 المعادلات — كل قسم يقرا خاناته صح من القاعدة، والمعادلة تنحفظ بنسخ وتنجرّب وتنبّه.
func TestFormulasLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "FormulaAlert" WHERE "formulaId" IN (SELECT id FROM "Formula" WHERE name LIKE 'fx7 %')`)
		db.Exec(`DELETE FROM "FormulaDraft" WHERE request LIKE 'fx7 %'`)
		db.Exec(`DELETE FROM "FormulaVersion" WHERE "formulaId" IN (SELECT id FROM "Formula" WHERE name LIKE 'fx7 %')`)
		db.Exec(`DELETE FROM "Formula" WHERE name LIKE 'fx7 %'`)
		db.Exec(`DELETE FROM "PmCost" WHERE "projectId" LIKE 'fx7_%'`)
		db.Exec(`DELETE FROM "PmBoqItem" WHERE "projectId" LIKE 'fx7_%'`)
		db.Exec(`DELETE FROM "PmTask" WHERE "projectId" LIKE 'fx7_%'`)
		db.Exec(`DELETE FROM "PmProject" WHERE id LIKE 'fx7_%'`)
		db.Exec(`DELETE FROM "Notification" WHERE type = 'FORMULA_ALERT' AND message LIKE '%fx7 %'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'fx7_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	s := NewFormulaService(db, repository.NewNotificationRepository(db))
	s.now = func() time.Time { return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC) }

	// ١) كل قسم: كل خاناته تنقرا بلا خطأ SQL.
	for _, m := range formula.Modules() {
		if _, err := s.loadRecords(m, m.FieldNames(), "", "", 5); err != nil {
			t.Errorf("القسم %s: %v", m.Key, err)
		}
		if _, err := s.loadRecords(m, nil, "", "بحث", 5); err != nil {
			t.Errorf("بحث القسم %s: %v", m.Key, err)
		}
	}

	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES ('fx7_owner', 'fx7 owner', 'OWNER')`)
	db.MustExec(`INSERT INTO "PmProject"(id, code, name, kind, status, "clientName", "contractValue", "retentionPct", "createdById", "startDate", "endDate")
		VALUES ('fx7_p1', 'FX7-1', 'fx7 مشروع أول', 'solar', 'active', 'زبون اول', 150000000, 10, 'fx7_owner', '2026-11-01', '2026-12-31'),
		       ('fx7_p2', 'FX7-2', 'fx7 مشروع ثاني', 'construction', 'active', 'زبون ثاني', 50000000, 5, 'fx7_owner', NULL, NULL)`)
	db.MustExec(`INSERT INTO "PmTask"("projectId", code, name, weight, "plannedStart", "plannedEnd", progress)
		VALUES ('fx7_p1', 'T1', 'أساس', 1, baghdad_today() - 60, baghdad_today() - 30, 80),
		       ('fx7_p1', 'T2', 'هيكل', 1, baghdad_today() + 5, baghdad_today() + 35, 0)`)
	db.MustExec(`INSERT INTO "PmBoqItem"("projectId", code, description, unit, qty, "unitCost", "unitPrice", "doneQty")
		VALUES ('fx7_p1', 'B1', 'لوح', 'عدد', 100, 500000, 700000, 40)`)
	db.MustExec(`INSERT INTO "PmCost"("projectId", "spentOn", category, description, amount, "createdById")
		VALUES ('fx7_p1', '2026-12-01', 'material', 'ألواح', 30000000, 'fx7_owner')`)

	// ٢) التجربة على سجل حقيقي.
	expr := `اذا الانجاز < المخطط - 10 فـ "أحمر" والا اذا الانجاز < المخطط فـ "أصفر" والا "أخضر"`
	tr, err := s.Test("pm_projects", expr, formula.TColor, "fx7_p1", 0)
	if err != nil || !tr.OK || len(tr.Records) != 1 {
		t.Fatalf("التجربة: %+v %v", tr, err)
	}
	// المخطط يُحسب على اليوم الفعلي (baghdad_today) فالمراحل نسبةً لليوم: T1 خلصت (١٠٠٪) وT2 بعدها
	// ما بدت (٠٪) ← ٥٠٪؛ الإنجاز (٨٠ + ٠) / ٢ = ٤٠٪ ← أصفر (مو أقل من ٥٠ - ١٠).
	if r := tr.Records[0]; r.Value != "yellow" || r.Inputs["الانجاز"] != "40٪" || r.Inputs["المخطط"] != "50٪" {
		t.Errorf("نتيجة التجربة: %+v", r)
	}
	// على مشروع بلا جدول: الخانة فارغة ← خطأ مفهوم.
	tr, _ = s.Test("pm_projects", expr, formula.TColor, "fx7_p2", 0)
	if tr.OK || len(tr.Records) != 1 || !strings.Contains(tr.Records[0].Error, "فارغة") {
		t.Errorf("الفارغ: %+v", tr)
	}
	// غلط بالاسم ← اقتراح.
	tr, _ = s.Test("pm_projects", "الانجز + 1", formula.TNum, "", 0)
	if tr.OK || tr.Error == nil || tr.Error.Suggest != "الانجاز" {
		t.Errorf("الاقتراح: %+v", tr.Error)
	}
	// النوع ما يطابق.
	tr, _ = s.Test("pm_projects", "قيمة_العقد", formula.TBool, "fx7_p1", 0)
	if tr.OK || !strings.Contains(tr.Records[0].Error, "صح/غلط") {
		t.Errorf("النوع: %+v", tr.Records)
	}

	// ٣) الحفظ والنسخ.
	f, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 لون المشروع", Expression: expr, ResultType: formula.TColor}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || len(f.Uses) != 2 {
		t.Errorf("المعادلة: %+v", f)
	}
	if _, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "FX7 لون المشروع", Expression: "1"}, "manual"); !errors.Is(err, ErrFormulaDupName) {
		t.Errorf("الاسم المكرر: %v", err)
	}
	var fi *FormulaInvalid
	if _, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 غلط", Expression: "1 +"}, "manual"); !errors.As(err, &fi) {
		t.Errorf("المعادلة الغلط لازم تنرفض: %v", err)
	}
	profit, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 الربح", Expression: "قيمة_العقد - المصروف", ResultType: formula.TMoney}, "matrix")
	if err != nil {
		t.Fatal(err)
	}
	f2, err := s.Update("fx7_owner", profit.ID, FormulaInput{Name: "fx7 الربح", Expression: "خلي الكلفة = المصروف\nقيمة_العقد - الكلفة - 1000", ResultType: formula.TMoney, Note: "تجربة"}, "manual")
	if err != nil || f2.Version != 2 {
		t.Fatalf("التعديل: %+v %v", f2, err)
	}
	vs, _ := s.Versions(profit.ID)
	if len(vs) != 2 || vs[0].Version != 2 || vs[1].Source != "matrix" {
		t.Errorf("النسخ: %+v", vs)
	}
	f3, err := s.Restore("fx7_owner", profit.ID, 1)
	if err != nil || f3.Version != 3 || f3.Expression != "قيمة_العقد - المصروف" {
		t.Errorf("الرجوع: %+v %v", f3, err)
	}

	// ٤) النتائج: بطاقة السجل وجدول القسم.
	rr, err := s.RecordResults("pm_projects", "fx7_p1")
	if err != nil || len(rr.Results) < 2 {
		t.Fatalf("بطاقة السجل: %+v %v", rr, err)
	}
	got := map[string]FormulaResult{}
	for _, r := range rr.Results {
		got[r.Name] = r
	}
	if got["fx7 الربح"].Display != "120,000,000 د.ع" || got["fx7 لون المشروع"].Value != "yellow" {
		t.Errorf("النتائج: %+v", got)
	}
	sh, err := s.Sheet("pm_projects", "FX7", 0)
	if err != nil || len(sh.Rows) != 2 {
		t.Fatalf("الجدول: %+v %v", sh, err)
	}
	if _, err := s.SetEnabled("fx7_owner", f.ID, false); err != nil {
		t.Fatal(err)
	}
	rr, _ = s.RecordResults("pm_projects", "fx7_p1")
	for _, r := range rr.Results {
		if r.FormulaID == f.ID {
			t.Error("المطفأة ما لازم تنحسب")
		}
	}

	// ٥) التنبيه: أول مرة ينبلّغ، ثاني مرة لا، ومن يرجع غلط ينسد.
	al, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 صارف أكثر", Expression: "المصروف > 10000000", ResultType: formula.TBool, Notify: true}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 تنبيه رقم", Expression: "1", ResultType: formula.TNum, Notify: true}, "manual"); err == nil {
		t.Error("التنبيه لازم يكون صح/غلط")
	}
	countNotes := func() int {
		var n int
		db.Get(&n, `SELECT COUNT(*) FROM "Notification" WHERE type = 'FORMULA_ALERT' AND message LIKE '%fx7 صارف%' AND "employeeId" = 'fx7_owner'`)
		return n
	}
	if _, err := s.RunAlerts(); err != nil {
		t.Fatal(err)
	}
	if countNotes() != 1 {
		t.Errorf("التنبيه الأول: %d", countNotes())
	}
	s.RunAlerts()
	if countNotes() != 1 {
		t.Errorf("ما لازم يتكرر: %d", countNotes())
	}
	db.MustExec(`UPDATE "PmCost" SET amount = 1000 WHERE "projectId" = 'fx7_p1'`)
	s.RunAlerts()
	var active int
	db.Get(&active, `SELECT COUNT(*) FROM "FormulaAlert" WHERE "formulaId" = $1 AND active`, al.ID)
	if active != 0 {
		t.Errorf("لازم ينسد: %d", active)
	}

	// ٦) الأرشفة: تختفي من القائمة والاسم يرجع متاح.
	if err := s.Archive("fx7_owner", al.ID); err != nil {
		t.Fatal(err)
	}
	ls, _ := s.List("pm_projects", false)
	for _, x := range ls {
		if x.ID == al.ID {
			t.Error("المؤرشفة ظهرت")
		}
	}
	if _, err := s.Create("fx7_owner", FormulaInput{Module: "pm_projects", Name: "fx7 صارف أكثر", Expression: "صح", ResultType: formula.TBool}, "manual"); err != nil {
		t.Errorf("الاسم بعد الأرشفة: %v", err)
	}

	// ٧) ماتركس: يجرّب ويحفظ مسودة، والمالك يعتمد (ويعدّل) — بلا ماتركس حقيقي.
	s.draft = func(task string, tools []agentTool) (string, error) {
		if !strings.Contains(task, "الانجاز") || !strings.Contains(task, "fx7 احمر اذا متاخر") {
			t.Errorf("الطلب ناقص: %s", task)
		}
		by := map[string]agentTool{}
		for _, x := range tools {
			by[x.Name] = x
		}
		out, err := by["formula_try"].Run(map[string]any{"expression": "الانجاز <", "resultType": "yesno"}, nil)
		if err != nil || !strings.Contains(out, "❌") {
			t.Errorf("التجربة الغلط: %q %v", out, err)
		}
		if _, err := by["formula_propose"].Run(map[string]any{"name": "fx7 متأخر", "expression": "الانجاز <", "resultType": "yesno"}, nil); err == nil {
			t.Error("ما لازم تنحفظ مسودة غلط")
		}
		out, _ = by["formula_try"].Run(map[string]any{"expression": "الانجاز < المخطط", "resultType": "yesno"}, nil)
		if !strings.Contains(out, "FX7-1: صح") {
			t.Errorf("التجربة: %q", out)
		}
		return by["formula_propose"].Run(map[string]any{"name": "fx7 متأخر", "expression": "الانجاز < المخطط", "resultType": "yesno", "notify": true}, nil)
	}
	d, err := s.Draft("fx7_owner", DraftRequest{Module: "pm_projects", Request: "fx7 احمر اذا متاخر"})
	if err != nil || d.Status != "proposed" || d.Test == nil || !d.Test.OK && len(d.Test.Records) == 0 {
		t.Fatalf("المسودة: %+v %v", d, err)
	}
	if ls, _ := s.List("pm_projects", false); len(ls) != 3 {
		t.Errorf("المسودة ما لازم تدخل الشغل قبل الاعتماد: %d", len(ls))
	}
	af, err := s.ApplyDraft("fx7_owner", d.ID, FormulaInput{Name: "fx7 متأخر عن الجدول"})
	if err != nil || af.Name != "fx7 متأخر عن الجدول" || !af.Notify || af.ResultType != formula.TBool {
		t.Fatalf("الاعتماد: %+v %v", af, err)
	}
	if vs, _ := s.Versions(af.ID); len(vs) != 1 || vs[0].Source != "matrix" {
		t.Errorf("مصدر النسخة: %+v", vs)
	}
	if _, err := s.ApplyDraft("fx7_owner", d.ID, FormulaInput{}); err == nil {
		t.Error("ما تنعتمد مرتين")
	}
	s.draft = func(string, []agentTool) (string, error) {
		return "ماكو خانة للرواتب بهذا القسم", nil
	}
	d, _ = s.Draft("fx7_owner", DraftRequest{Module: "pm_projects", Request: "fx7 رواتب"})
	if d.Status != "failed" || d.Reply == nil {
		t.Errorf("المسودة الفاشلة: %+v", d)
	}
}
