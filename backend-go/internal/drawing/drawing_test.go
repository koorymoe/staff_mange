package drawing

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"staffmange-api/internal/elecdesign"
)

// dump يكتب الأوراق لمجلد DRAWING_DUMP (للفحص بالعين) — فارغ = ما يكتب.
func dump(t *testing.T, name string, d *Doc) {
	dir := os.Getenv("DRAWING_DUMP")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	for i, s := range d.SVGs() {
		p := filepath.Join(dir, name+"-"+string(rune('1'+i))+".svg")
		if err := os.WriteFile(p, []byte(Embed(s)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, name+".dxf"), DXFFile(d.DXF()), 0o644)
}

// validSVG يتأكد إن الـSVG XML سليم (بلا وسم مكسور أو نص مو مهرّب).
func validSVG(t *testing.T, svg string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("SVG مكسور: %v", err)
		}
	}
}

func validDXF(t *testing.T, dxf string) {
	t.Helper()
	if !strings.HasPrefix(dxf, "0\nSECTION\n") || !strings.HasSuffix(dxf, "0\nEOF\n") {
		t.Fatal("DXF ما يبدي بـSECTION أو ما ينتهي بـEOF")
	}
	if n := strings.Count(dxf, "\n"); n%2 != 0 {
		t.Fatalf("DXF لازم أزواج (كود/قيمة): %d سطر", n)
	}
}

func sampleElec() ElecSpec {
	in := elecdesign.Defaults()
	in.Loads.Items = []elecdesign.Appliance{
		{Name: "سبلت 1.5 طن", Watts: 1500, Qty: 2, DayHours: 8, NightHours: 4, Surge: 3},
		{Name: "إنارة LED", Watts: 20, Qty: 25, DayHours: 2, NightHours: 6, Surge: 1},
		{Name: "ثلاجة", Watts: 300, Qty: 1, DayHours: 12, NightHours: 12, Surge: 3},
		{Name: "غسالة", Watts: 2000, Qty: 1, DayHours: 1, NightHours: 0, Surge: 2},
		{Name: "تلفزيون وراوتر", Watts: 200, Qty: 1, DayHours: 6, NightHours: 4, Surge: 1},
		{Name: "سخان ماء", Watts: 1500, Qty: 1, DayHours: 2, NightHours: 1, Surge: 1},
		{Name: "مضخة ماء", Watts: 750, Qty: 1, DayHours: 1, NightHours: 0, Surge: 3},
	}
	return ElecSpec{Project: "Villa — Baghdad / فيلا سكنية", Inputs: in}
}

func TestElectrical(t *testing.T) {
	d, err := Electrical(sampleElec())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sheets) != 3 {
		t.Fatalf("لازم ٣ أوراق، طلع %d", len(d.Sheets))
	}
	for _, s := range d.SVGs() {
		validSVG(t, s)
		validSVG(t, Embed(s))
	}
	validDXF(t, d.DXF())
	dump(t, "elec", d)
}

func TestElectricalThreePhaseTwoLevel(t *testing.T) {
	sp := sampleElec()
	sp.Inputs.Loads.Phases = 3
	sp.Inputs.Dist.Phases = 3
	sp.Inputs.Dist.Levels = 2
	sp.Inputs.Inverters.UnitPhases = 3
	sp.Inputs.Inverters.UnitKW = 10
	d, err := Electrical(sp)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range d.SVGs() {
		validSVG(t, s)
	}
	dump(t, "elec3", d)
}

func TestElectricalEmpty(t *testing.T) {
	if _, err := Electrical(ElecSpec{}); err == nil {
		t.Fatal("تصميم بلا أحمال لازم يرجّع خطأ واضح")
	}
}
