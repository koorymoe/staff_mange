package drawing

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func dumpFile(name string, data []byte) {
	if dir := os.Getenv("DRAWING_DUMP"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
	}
}

var ifcRef = regexp.MustCompile(`#(\d+)`)
var ifcDef = regexp.MustCompile(`(?m)^#(\d+)=`)
var ifcGUID = regexp.MustCompile(`IFC[A-Z]+\('([0-9A-Za-z_$]{22})'`)

// checkIFC: كل مرجع معرّف، والمعرّفات فريدة، والنص ASCII (الـSTEP ما يقبل غيره).
func checkIFC(t *testing.T, data []byte) string {
	t.Helper()
	s := string(data)
	if !strings.HasPrefix(s, "ISO-10303-21;") || !strings.Contains(s, "FILE_SCHEMA(('IFC4'))") || !strings.HasSuffix(s, "END-ISO-10303-21;\n") {
		t.Fatal("ترويسة IFC ناقصة")
	}
	for i, r := range s {
		if r > 0x7e || (r < 0x20 && r != '\n') {
			t.Fatalf("حرف غير ASCII بالـIFC عند %d: %q", i, r)
		}
	}
	defs := map[string]bool{}
	for _, m := range ifcDef.FindAllStringSubmatch(s, -1) {
		if defs[m[1]] {
			t.Fatalf("#%s متكرر", m[1])
		}
		defs[m[1]] = true
	}
	body := s[strings.Index(s, "DATA;"):]
	for _, m := range ifcRef.FindAllStringSubmatch(body, -1) {
		if !defs[m[1]] {
			t.Fatalf("مرجع #%s مو معرّف", m[1])
		}
	}
	seen := map[string]bool{}
	for _, m := range ifcGUID.FindAllStringSubmatch(s, -1) {
		if seen[m[1]] {
			t.Fatalf("GlobalId متكرر %s", m[1])
		}
		seen[m[1]] = true
		if !strings.ContainsRune("0123", rune(m[1][0])) {
			t.Fatalf("GlobalId غلط %s", m[1])
		}
	}
	return s
}

func TestFloorPlanIFC(t *testing.T) {
	for name, spec := range map[string]PlanSpec{"villa": sampleVilla(), "office": sampleOffice()} {
		data, err := FloorPlanIFC(spec)
		if err != nil {
			t.Fatal(err)
		}
		s := checkIFC(t, data)
		for _, want := range []string{"IFCWALL(", "IFCDOOR(", "IFCWINDOW(", "IFCSPACE(", "IFCSLAB(", "IFCRELVOIDSELEMENT(", "IFCRELFILLSELEMENT(", "Qto_SpaceBaseQuantities", "Pset_WallCommon", `\X2\`} {
			if !strings.Contains(s, want) {
				t.Fatalf("%s: ناقص %s", name, want)
			}
		}
		if name == "office" {
			for _, want := range []string{"IFCAUDIOVISUALAPPLIANCE(", ".CAMERA.", "IFCCOMMUNICATIONSAPPLIANCE(", "AMU_Device", "'CAM-01'"} {
				if !strings.Contains(s, want) {
					t.Fatalf("office: ناقص %s", want)
				}
			}
		}
		// نفس المواصفة = نفس الملف (عدا الوكت بالترويسة) — الريفت يحدّث الربط بدل ما يكرر
		again, _ := FloorPlanIFC(spec)
		strip := func(b []byte) string { return regexp.MustCompile(`FILE_NAME\([^\n]*`).ReplaceAllString(string(b), "") }
		if strip(data) != strip(again) {
			t.Fatalf("%s: الـIFC مو ثابت", name)
		}
		dumpFile(name+".ifc", data)
	}
}

func TestFloorPlanOBJ(t *testing.T) {
	data, err := FloorPlanOBJ(sampleOffice())
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		files[f.Name] = string(b)
	}
	obj, mtl := files["model.obj"], files["model.mtl"]
	if obj == "" || mtl == "" || files["README.txt"] == "" {
		t.Fatal("الملف المضغوط ناقص")
	}
	nv := strings.Count(obj, "\nv ")
	for _, line := range strings.Split(obj, "\n") {
		if strings.HasPrefix(line, "f ") {
			for _, f := range strings.Fields(line)[1:] {
				i, err := strconv.Atoi(f)
				if err != nil || i < 1 || i > nv {
					t.Fatalf("وجه يأشّر لرأس غلط: %s", line)
				}
			}
		}
		if strings.HasPrefix(line, "usemtl ") && !strings.Contains(mtl, "newmtl "+strings.TrimPrefix(line, "usemtl ")+"\n") {
			t.Fatalf("مادة ناقصة: %s", line)
		}
	}
	for _, want := range []string{"o Wall-01", "o Door_D01", "o Window_W01", "o CAM-01", "usemtl glass"} {
		if !strings.Contains(obj, want) {
			t.Fatalf("ناقص %s", want)
		}
	}
	dumpFile("office-3d.zip", data)
}

func TestNetworkDrawio(t *testing.T) {
	data, err := NetworkDrawio(sampleNet())
	if err != nil {
		t.Fatal(err)
	}
	type cell struct {
		ID     string `xml:"id,attr"`
		Source string `xml:"source,attr"`
		Target string `xml:"target,attr"`
		Edge   string `xml:"edge,attr"`
	}
	type object struct {
		ID   string `xml:"id,attr"`
		Cell cell   `xml:"mxCell"`
	}
	type root struct {
		Cells   []cell   `xml:"mxCell"`
		Objects []object `xml:"object"`
	}
	type diagram struct {
		Name  string `xml:"name,attr"`
		Model struct {
			Root root `xml:"root"`
		} `xml:"mxGraphModel"`
	}
	var f struct {
		XMLName  xml.Name  `xml:"mxfile"`
		Diagrams []diagram `xml:"diagram"`
	}
	if err := xml.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Diagrams) != 2 {
		t.Fatalf("الصفحات %d", len(f.Diagrams))
	}
	r := f.Diagrams[0].Model.Root
	ids := map[string]bool{}
	for _, o := range r.Objects {
		ids[o.ID] = true
	}
	edges := 0
	for _, c := range r.Cells {
		if c.Edge == "1" {
			edges++
			if !ids[c.Source] || !ids[c.Target] {
				t.Fatalf("وصلة لجهاز مو موجود: %+v", c)
			}
		}
	}
	nc, _ := newNet(sampleNet())
	if len(r.Objects) < 5 || edges != len(r.Objects)-len(nc.roots) {
		t.Fatalf("أجهزة %d ووصلات %d", len(r.Objects), edges)
	}
	if !bytes.Contains(data, []byte("shape=mxgraph.networks.switch")) || !bytes.Contains(data, []byte("shape=mxgraph.networks.security_camera")) {
		t.Fatal("أيقونات الشبكة ناقصة")
	}
	dumpFile("network.drawio", data)
}

func TestDXFFileArabic(t *testing.T) {
	d, err := FloorPlan(sampleVilla())
	if err != nil {
		t.Fatal(err)
	}
	raw := d.DXF()
	out := DXFFile(raw)
	if !bytes.Contains(out, []byte("$DWGCODEPAGE\n3\nANSI_1256\n")) {
		t.Fatal("ماكو $DWGCODEPAGE")
	}
	if bytes.Contains(out, []byte(`\U+0627`)) {
		t.Fatal("الألف بقت \\U+ — ما تحوّلت للترميز العربي")
	}
	if !bytes.Contains(out, []byte{0xC7}) { // ا بـWindows-1256
		t.Fatal("ماكو حروف عربية بالترميز")
	}
	if !strings.Contains(raw, "arial.ttf") {
		t.Fatal("نمط النص مو TrueType")
	}
}
