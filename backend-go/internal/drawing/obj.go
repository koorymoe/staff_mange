package drawing

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ 🧊 OBJ (ع 12-18) — ثري دي ماكس · بلندر · لومين · تويِن موشن · D5 · Rhino ═══
// نفس النموذج الثلاثي كشبكة مثلثات بمواد ملوّنة (MTL)، والجدران مقصوصة عند الأبواب
// والشبابيك. الوحدة متر، والمحور الصاعد Y (معيار OBJ). ملف مضغوط: model.obj + model.mtl.

// FloorPlanOBJ النموذج الثلاثي كملف مضغوط (OBJ + MTL + تعليمات).
func FloorPlanOBJ(spec PlanSpec) ([]byte, error) {
	m, err := buildModel(spec)
	if err != nil {
		return nil, err
	}
	var obj strings.Builder
	obj.WriteString("# AMU / Matrix — 3D model from the floor plan\n# Units: metres · Y up · origin = south-west corner\n")
	fmt.Fprintf(&obj, "# Project: %s\nmtllib model.mtl\n", asciiName(m.project))
	used := map[string]bool{}
	nv := 0
	names := map[string]int{}
	for _, e := range m.elems {
		if e.kind == "space" || e.kind == "opening" {
			continue
		}
		parts := e.mesh
		if len(parts) == 0 {
			parts = e.parts
		}
		if len(parts) == 0 {
			continue
		}
		n := asciiName(e.name)
		if n == "" {
			n = e.kind
		}
		names[n]++
		if names[n] > 1 {
			n = fmt.Sprintf("%s_%d", n, names[n])
		}
		fmt.Fprintf(&obj, "o %s\n", n)
		cur := ""
		for _, s := range parts {
			mat := s.mat
			if mat == "" {
				mat = "wall_int"
			}
			if mat != cur {
				fmt.Fprintf(&obj, "usemtl %s\n", mat)
				cur = mat
				used[mat] = true
			}
			nv = prismOBJ(&obj, s, nv)
		}
	}
	var mtl strings.Builder
	mtl.WriteString("# AMU / Matrix materials\n")
	keys := make([]string, 0, len(used))
	for k := range used {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		mt := materials[k]
		fmt.Fprintf(&mtl, "newmtl %s\nKa %.3f %.3f %.3f\nKd %.3f %.3f %.3f\nKs 0.050 0.050 0.050\nNs 20\nd %.2f\nillum 2\n# %s\n\n",
			k, mt.r*0.3, mt.g*0.3, mt.b*0.3, mt.r, mt.g, mt.b, 1-mt.t, mt.name)
	}
	readme := "AMU / Matrix — 3D model\r\n\r\n" +
		"model.obj + model.mtl (keep them in the same folder).\r\n" +
		"Units: metres. Up axis: Y. Origin: south-west corner of the building.\r\n\r\n" +
		"3ds Max: File > Import > model.obj (Units: Meters).\r\n" +
		"Blender: File > Import > Wavefront (.obj).\r\n" +
		"Lumion / Twinmotion / D5: Import model > model.obj.\r\n" +
		"SketchUp / Revit / ArchiCAD: use the .ifc download instead (BIM).\r\n"
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range []struct{ name, body string }{{"model.obj", obj.String()}, {"model.mtl", mtl.String()}, {"README.txt", readme}} {
		fw, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// prismOBJ يكتب منشور (مستطيل أو دائرة ٢٤ ضلع) — الوجوه للبرّا.
func prismOBJ(b *strings.Builder, s shape3, nv int) int {
	var ring [][2]float64
	if s.r > 0 {
		for i := 0; i < 24; i++ {
			a := 2 * math.Pi * float64(i) / 24
			ring = append(ring, [2]float64{s.cx + s.r*math.Cos(a), s.cy + s.r*math.Sin(a)})
		}
	} else {
		a := s.rot * math.Pi / 180
		c, sn := math.Cos(a), math.Sin(a)
		for _, q := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} { // عكس عقارب الساعة
			lx, ly := q[0]*s.lx/2, q[1]*s.ly/2
			ring = append(ring, [2]float64{s.cx + lx*c - ly*sn, s.cy + lx*sn + ly*c})
		}
	}
	n := len(ring)
	// OBJ: (x, z, -y) — Y لفوگ
	for _, z := range []float64{s.z0, s.z0 + s.h} {
		for _, p := range ring {
			fmt.Fprintf(b, "v %.4f %.4f %.4f\n", p[0], z, -p[1])
		}
	}
	bot, top := nv+1, nv+1+n
	// القاع (للتحت: عكس الترتيب) والسطح (للفوگ)
	b.WriteString("f")
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(b, " %d", bot+i)
	}
	b.WriteString("\nf")
	for i := 0; i < n; i++ {
		fmt.Fprintf(b, " %d", top+i)
	}
	b.WriteString("\n")
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		fmt.Fprintf(b, "f %d %d %d %d\n", bot+i, bot+j, top+j, top+i)
	}
	return nv + 2*n
}
