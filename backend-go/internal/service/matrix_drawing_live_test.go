package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestMatrixDrawingLive (ع 12-17) ماتركس يرسم: الأدوات حسب الصلاحية، الحفظ، العرض لصاحبها بس، والـDXF،
// ورمز الرسمة ينضاف حتى لو النموذج نساه.
func TestMatrixDrawingLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مصممة رسومات', $2, 'DESIGNER', 'ACTIVE'), ($3, 'موظف ثاني', $4, 'TECHNICIAN', 'ACTIVE')`,
		a, "mdw_"+a[:6], b, "mdw_"+b[:6])
	defer db.MustExec(`DELETE FROM "Employee" WHERE id IN ($1, $2)`, a, b)
	s := NewMatrixDrawingService(db, nil, nil, nil)

	if tools := s.chatTools(b, false, []string{"agent_matrix"}); len(tools) != 0 {
		t.Fatalf("موظف بلا صلاحية تصميم ما ياخذ أدوات رسم: %d", len(tools))
	}
	tools := s.chatTools(a, false, []string{"unit_design"})
	names := map[string]agentTool{}
	for _, tl := range tools {
		names[tl.Name] = tl
	}
	if _, ok := names["concept_render"]; ok {
		t.Fatal("الصور التصورية بلا مفتاح Gemini ما تنعرض")
	}
	allow := MatrixToolFilter("DESIGNER", []string{"unit_design"})
	for _, n := range []string{"draw_electrical", "draw_floor_plan", "draw_network"} {
		if _, ok := names[n]; !ok || !allow(n) {
			t.Fatalf("الأداة %s لازم تنفتح لوحدة التصميم", n)
		}
	}
	if MatrixToolFilter("TECHNICIAN", []string{"agent_matrix"})("draw_floor_plan") {
		t.Fatal("الفلتر لازم يسد الرسم بلا صلاحية")
	}

	mark := s.DrawingMark(a)
	out, err := names["draw_floor_plan"].Run(map[string]any{
		"project": "فيلا — بغداد", "building": "villa",
		"rooms": []any{
			map[string]any{"name": "Living", "type": "living", "x": 0, "y": 0, "w": 6, "d": 5},
			map[string]any{"name": "Bedroom", "type": "bedroom", "x": 6, "y": 0, "w": 4, "d": 5},
		},
		"devices": []any{map[string]any{"type": "camera", "x": 0.3, "y": 0.3, "dir": 135}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "[[drawing:") {
		t.Fatalf("الرد لازم بيه رمز الرسمة: %s", out)
	}
	ids := s.TokensSince(a, mark)
	if len(ids) != 1 || !strings.Contains(out, ids[0]) {
		t.Fatalf("رسمة وحدة انسوّت: %v", ids)
	}
	if more := s.TokensSince(a, s.DrawingMark(a)); len(more) != 0 {
		t.Fatalf("بعد العلامة الجديدة ماكو رسومات: %v", more)
	}
	d, err := s.Get(a, false, ids[0])
	if err != nil || len(d.Sheets) != 1 || !strings.Contains(d.Sheets[0], "@font-face") || !d.HasDXF {
		t.Fatalf("العرض: %v %+v", err, d)
	}
	if _, err := s.Get(b, false, ids[0]); err != ErrDrawingHidden {
		t.Fatalf("رسمة غيره لازم «مو موجودة»: %v", err)
	}
	if _, err := s.Get(b, true, ids[0]); err != nil {
		t.Fatalf("المالك والمدير يشوفون: %v", err)
	}
	dxf, err := s.Export(a, false, ids[0], "dxf")
	if err != nil || !strings.HasSuffix(string(dxf.Data), "EOF\n") || !strings.Contains(string(dxf.Data), "ANSI_1256") {
		t.Fatalf("DXF: %v", err)
	}
	// صيغ برامج التصميم (ع 12-18): المعماري ← IFC وOBJ، والشبكة بس draw.io
	if d.Formats == nil || strings.Join(d.Formats, ",") != "dxf,ifc,obj" {
		t.Fatalf("الصيغ: %v", d.Formats)
	}
	if f, err := s.Export(a, false, ids[0], "ifc"); err != nil || !strings.HasPrefix(string(f.Data), "ISO-10303-21;") {
		t.Fatalf("IFC: %v", err)
	}
	if f, err := s.Export(a, false, ids[0], "obj"); err != nil || f.Ext != "zip" || len(f.Data) < 200 {
		t.Fatalf("OBJ: %v", err)
	}
	if _, err := s.Export(a, false, ids[0], "drawio"); err != ErrDrawingFormat {
		t.Fatalf("draw.io للمعماري لازم «غير متوفرة»: %v", err)
	}
	if _, err := s.Export(b, false, ids[0], "ifc"); err != ErrDrawingHidden {
		t.Fatalf("صيغة رسمة غيره لازم «مو موجودة»: %v", err)
	}
	if rows, _ := s.List(a); len(rows) != 1 || rows[0].Kind != "floorplan" {
		t.Fatalf("القائمة: %+v", rows)
	}
	// شبكة بمدخلات غلط → خطأ مفهوم، بلا حفظ
	if _, err := names["draw_network"].Run(map[string]any{"devices": []any{}}, nil); err == nil {
		t.Fatal("شبكة بلا أجهزة لازم ترفض")
	}
	// كهرباء من أحمال
	out, err = names["draw_electrical"].Run(map[string]any{"project": "بيت — البصرة", "loads": []any{
		map[string]any{"name": "سبلت 1.5 طن", "watts": 1500, "qty": 2, "dayHours": 8, "nightHours": 4, "surge": 3},
		map[string]any{"name": "إنارة", "watts": 15, "qty": 20, "nightHours": 6},
	}}, nil)
	if err != nil || !strings.Contains(out, "[[drawing:") {
		t.Fatalf("الكهرباء: %v %s", err, out)
	}
}

func TestRenderRejectsNames(t *testing.T) {
	s := &MatrixDrawingService{img: &GeminiImage{}}
	m := &nameMask{ids: map[string]string{}, tag: map[string]int{}}
	m.names = []string{"علي حسين"}
	m.ids["علي حسين"] = "x"
	_, err := s.render("u", map[string]any{"prompt": "Modern villa facade owned by علي حسين at sunset, two floors"}, m)
	if err == nil || !strings.Contains(err.Error(), "اسم") {
		t.Fatalf("الوصف بيه اسم لازم ينرفض قبل ما يطلع: %v", err)
	}
	_, err = s.render("u", map[string]any{"prompt": "قصير"}, nil)
	if err == nil {
		t.Fatal("الوصف القصير لازم ينرفض")
	}
}
