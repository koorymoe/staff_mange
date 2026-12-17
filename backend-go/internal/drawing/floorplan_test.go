package drawing

import (
	"strings"
	"testing"
)

func f64(v float64) *float64 { return &v }

// فيلا ١٥×١٢ م: صالة بالنص، ٣ غرف نوم، مطبخ، حمامات، مضيف.
func sampleVilla() PlanSpec {
	return PlanSpec{
		Project: "Villa — Baghdad / فيلا سكنية", Building: "villa",
		Rooms: []Room{
			{Name: "Majlis", NameAr: "مضيف", Type: "majlis", X: 0, Y: 0, W: 5.5, D: 4.5},
			{Name: "Master Bedroom", NameAr: "غرفة نوم رئيسية", Type: "master", X: 5.5, Y: 0, W: 5, D: 4.5},
			{Name: "Bath 1", NameAr: "حمام", Type: "bath", X: 10.5, Y: 0, W: 2.2, D: 2.5},
			{Name: "Bedroom 2", NameAr: "غرفة نوم ٢", Type: "bedroom", X: 12.7, Y: 0, W: 3.8, D: 4.5},
			{Name: "Dressing", NameAr: "ملابس", Type: "store", X: 10.5, Y: 2.5, W: 2.2, D: 2.0},
			{Name: "Hall", NameAr: "هول", Type: "hall", X: 0, Y: 4.5, W: 16.5, D: 1.6},
			{Name: "Living", NameAr: "صالة", Type: "living", X: 0, Y: 6.1, W: 6, D: 5.4},
			{Name: "Dining", NameAr: "طعام", Type: "dining", X: 6, Y: 6.1, W: 4, D: 5.4},
			{Name: "Kitchen", NameAr: "مطبخ", Type: "kitchen", X: 10, Y: 6.1, W: 4, D: 3.6},
			{Name: "WC", NameAr: "تواليت", Type: "wc", X: 14, Y: 6.1, W: 2.5, D: 1.8},
			{Name: "Bedroom 3", NameAr: "غرفة نوم ٣", Type: "bedroom", X: 14, Y: 7.9, W: 2.5, D: 3.6},
			{Name: "Laundry", NameAr: "غسيل", Type: "laundry", X: 10, Y: 9.7, W: 4, D: 1.8},
		},
		Entrance: &Door{Room: "Living", Wall: "S"},
	}
}

func TestFloorPlanVilla(t *testing.T) {
	d, err := FloorPlan(sampleVilla())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sheets) != 1 {
		t.Fatalf("أوراق %d", len(d.Sheets))
	}
	svg := d.SVGs()[0]
	validSVG(t, svg)
	validDXF(t, d.DXF())
	for _, w := range d.Warnings {
		if strings.Contains(w, "ما إلها باب") {
			t.Fatalf("غرفة بلا باب: %v", d.Warnings)
		}
	}
	if !strings.Contains(svg, "1:") {
		t.Fatal("ماكو مقياس")
	}
	dump(t, "villa", d)
}

// مكتب شركة مع كاميرات وأكسس بوينت ونقاط داتا.
func sampleOffice() PlanSpec {
	return PlanSpec{
		Project: "Head Office — 1st Floor / مكتب شركة", Building: "office", Floor: "First Floor / الطابق الأول",
		Rooms: []Room{
			{Name: "Reception", NameAr: "استقبال", Type: "reception", X: 0, Y: 0, W: 6, D: 6.8},
			{Name: "Manager", NameAr: "المدير", Type: "office", X: 6, Y: 0, W: 5, D: 5},
			{Name: "Meeting", NameAr: "اجتماعات", Type: "meeting", X: 11, Y: 0, W: 6, D: 5},
			{Name: "Server", NameAr: "غرفة السيرفر", Type: "server", X: 17, Y: 0, W: 3, D: 5},
			{Name: "Corridor", NameAr: "ممر", Type: "corridor", X: 6, Y: 5, W: 14, D: 1.8},
			{Name: "Open Office", NameAr: "مكاتب مفتوحة", Type: "open_office", X: 0, Y: 6.8, W: 12, D: 6.7},
			{Name: "Accounts", NameAr: "الحسابات", Type: "office", X: 12, Y: 6.8, W: 4, D: 6.7},
			{Name: "WC", NameAr: "تواليت", Type: "wc", X: 16, Y: 6.8, W: 2, D: 3},
			{Name: "Pantry", NameAr: "مطبخ", Type: "pantry", X: 18, Y: 6.8, W: 2, D: 3},
			{Name: "Store", NameAr: "مخزن", Type: "store", X: 16, Y: 9.8, W: 4, D: 3.7},
		},
		Devices: []Device{
			{Type: "camera", X: 0.3, Y: 0.3, Dir: f64(135), Res: "4MP"},
			{Type: "dome", X: 5.7, Y: 5.7, Res: "4MP"},
			{Type: "dome", X: 0.4, Y: 13.1, Dir: f64(45), Res: "5MP"},
			{Type: "dome", X: 11.6, Y: 6.4, Dir: f64(225), Res: "5MP"},
			{Type: "camera", X: 6.3, Y: 5.9, Dir: f64(90), Res: "4MP", FOV: 60},
			{Type: "ap", X: 3, Y: 3},
			{Type: "ap", X: 6, Y: 9.8},
			{Type: "ap", X: 14, Y: 2.5},
			{Type: "data", X: 1, Y: 7}, {Type: "data", X: 4, Y: 7}, {Type: "data", X: 7, Y: 7}, {Type: "data", X: 10, Y: 7},
			{Type: "data", X: 8.5, Y: 0.4}, {Type: "data", X: 14, Y: 0.4}, {Type: "data", X: 14, Y: 13},
			{Type: "reader", X: 17.3, Y: 4.7},
			{Type: "rack", X: 19.3, Y: 0.5},
		},
	}
}

func TestFloorPlanOfficeDevices(t *testing.T) {
	d, err := FloorPlan(sampleOffice())
	if err != nil {
		t.Fatal(err)
	}
	svg := d.SVGs()[0]
	validSVG(t, svg)
	validDXF(t, d.DXF())
	if !strings.Contains(svg, "CAM-01") || !strings.Contains(svg, "AP-03") || !strings.Contains(svg, "Σ Cat6") {
		t.Fatal("الأجهزة أو جدول الكابلات ناقص")
	}
	dump(t, "office", d)
}

// جناح مستشفى بترتيب تلقائي (مساحات بس).
func TestFloorPlanHospitalAuto(t *testing.T) {
	d, err := FloorPlan(PlanSpec{
		Project: "General Hospital — Ward Wing / مستشفى", Building: "hospital",
		Rooms: []Room{
			{Name: "Lobby", Type: "lobby", Area: 60}, {Name: "Ward A", Type: "ward", Area: 54}, {Name: "Ward B", Type: "ward", Area: 54},
			{Name: "ICU", Type: "icu", Area: 72}, {Name: "Nurse Station", Type: "nurse", Area: 24}, {Name: "Clinic 1", Type: "clinic", Area: 20},
			{Name: "Clinic 2", Type: "clinic", Area: 20}, {Name: "Pharmacy", Type: "pharmacy", Area: 24}, {Name: "Lab", Type: "lab", Area: 30},
			{Name: "WC M", Type: "wc", Area: 12}, {Name: "WC F", Type: "wc", Area: 12}, {Name: "Operating Room", Type: "or", Area: 42},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	validSVG(t, d.SVGs()[0])
	if len(d.Warnings) == 0 || !strings.Contains(d.Warnings[0], "تلقائياً") {
		t.Fatalf("لازم ينبّه على الترتيب التلقائي: %v", d.Warnings)
	}
	for _, w := range d.Warnings {
		if strings.Contains(w, "ما إلها باب") {
			t.Fatalf("غرفة بلا باب: %v", d.Warnings)
		}
	}
	dump(t, "hospital", d)
}

func TestFloorPlanOverlap(t *testing.T) {
	_, err := FloorPlan(PlanSpec{Rooms: []Room{{Name: "A", X: 0, Y: 0, W: 4, D: 4}, {Name: "B", X: 3, Y: 3, W: 4, D: 4}}})
	if err == nil || !strings.Contains(err.Error(), "متداخلات") {
		t.Fatalf("التداخل لازم يرفض: %v", err)
	}
	if _, err := FloorPlan(PlanSpec{}); err == nil {
		t.Fatal("بلا غرف لازم يرفض")
	}
}
