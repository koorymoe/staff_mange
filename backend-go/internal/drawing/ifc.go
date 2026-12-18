package drawing

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// ═══ 🏗️ IFC4 (BIM) — ينفتح بالريفت والأرشيكاد والسكتشاب وFreeCAD وBlenderBIM (ع 12-18) ═══
// جدران حقيقية (IfcWall) بفتحات مقصوصة (IfcOpeningElement) وأبواب وشبابيك تملي الفتحات،
// أرضيات (IfcSlab)، غرف بمساحاتها (IfcSpace + NetFloorArea)، والأجهزة بأصنافها الصحيحة
// (كاميرا = IfcAudioVisualAppliance CAMERA، نقطة شبكة = IfcOutlet DATAOUTLET، كاشف دخان
// = IfcSensor SMOKESENSOR …) ومعلوماتها كخصائص (AMU_Device).

type ifcW struct {
	b    strings.Builder
	n    int
	seed string
	keys map[string]int
}

func (w *ifcW) add(format string, a ...any) int {
	w.n++
	fmt.Fprintf(&w.b, "#%d=", w.n)
	fmt.Fprintf(&w.b, format, a...)
	w.b.WriteString(";\n")
	return w.n
}

// once كيان مشترك (نقطة، اتجاه، لون) ينكتب مرة وحدة.
func (w *ifcW) once(key, format string, a ...any) int {
	if id, ok := w.keys[key]; ok {
		return id
	}
	id := w.add(format, a...)
	w.keys[key] = id
	return id
}

const ifcB64 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_$"

// guid معرّف IFC (22 حرف) ثابت لنفس المواصفة — نفس الرسمة تطلع نفس المعرّفات
// فالريفت يحدّث النموذج المربوط بدل ما يكرره.
func (w *ifcW) guid(key string) string {
	h := sha1.Sum([]byte(w.seed + "|" + key))
	var v [16]byte
	copy(v[:], h[:16])
	v[6] = v[6]&0x0f | 0x50 // UUID v5
	v[8] = v[8]&0x3f | 0x80
	out := make([]byte, 22)
	// ٢ بت أول ثم ٢١ × ٦ بت
	bits := func(from, n int) int {
		x := 0
		for i := 0; i < n; i++ {
			bit := from + i
			if v[bit/8]&(0x80>>(bit%8)) != 0 {
				x |= 1 << (n - 1 - i)
			}
		}
		return x
	}
	out[0] = ifcB64[bits(0, 2)]
	for i := 0; i < 21; i++ {
		out[i+1] = ifcB64[bits(2+6*i, 6)]
	}
	return string(out)
}

// ifcS نص STEP: العربي بـ\X2\ (UTF-16)، والفاصلة العليا تتضاعف.
func ifcS(s string) string {
	if strings.TrimSpace(s) == "" {
		return "$"
	}
	var b strings.Builder
	b.WriteByte('\'')
	var wide []rune
	flush := func() {
		if len(wide) == 0 {
			return
		}
		b.WriteString(`\X2\`)
		for _, u := range utf16.Encode(wide) {
			fmt.Fprintf(&b, "%04X", u)
		}
		b.WriteString(`\X0\`)
		wide = wide[:0]
	}
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			flush()
			b.WriteByte(' ')
		case r >= 0x20 && r < 0x7f:
			flush()
			switch r {
			case '\'':
				b.WriteString("''")
			case '\\':
				b.WriteString(`\\`)
			default:
				b.WriteRune(r)
			}
		case r >= 0x7f:
			wide = append(wide, r)
		}
	}
	flush()
	b.WriteByte('\'')
	return b.String()
}

// ifcR رقم حقيقي بصيغة STEP (لازم بيه نقطة).
func ifcR(v float64) string {
	v = math.Round(v*1e6) / 1e6
	if v == 0 {
		return "0."
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += "."
	}
	return s
}

func (w *ifcW) point3(x, y, z float64) int {
	k := "p3|" + ifcR(x) + "|" + ifcR(y) + "|" + ifcR(z)
	return w.once(k, "IFCCARTESIANPOINT((%s,%s,%s))", ifcR(x), ifcR(y), ifcR(z))
}

func (w *ifcW) dir3(x, y, z float64) int {
	k := "d3|" + ifcR(x) + "|" + ifcR(y) + "|" + ifcR(z)
	return w.once(k, "IFCDIRECTION((%s,%s,%s))", ifcR(x), ifcR(y), ifcR(z))
}

// placement3 موقع + اتجاه (دوران حول Z).
func (w *ifcW) placement3(x, y, z, rot float64) int {
	a := rot * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	if math.Abs(c) < 1e-9 {
		c = 0
	}
	if math.Abs(s) < 1e-9 {
		s = 0
	}
	return w.add("IFCAXIS2PLACEMENT3D(#%d,#%d,#%d)", w.point3(x, y, z), w.dir3(0, 0, 1), w.dir3(c, s, 0))
}

// FloorPlanIFC المخطط المعماري كنموذج BIM بصيغة IFC4.
func FloorPlanIFC(spec PlanSpec) ([]byte, error) {
	m, err := buildModel(spec)
	if err != nil {
		return nil, err
	}
	seed, _ := json.Marshal(spec)
	w := &ifcW{seed: string(seed), keys: map[string]int{}}

	// ── الوحدات والسياق ──
	wcs := w.add("IFCAXIS2PLACEMENT3D(#%d,$,$)", w.point3(0, 0, 0))
	north := w.add("IFCDIRECTION((0.,1.))")
	ctx := w.add("IFCGEOMETRICREPRESENTATIONCONTEXT($,'Model',3,1.E-05,#%d,#%d)", wcs, north)
	body := w.add("IFCGEOMETRICREPRESENTATIONSUBCONTEXT('Body','Model',*,*,*,*,#%d,$,.MODEL_VIEW.,$)", ctx)
	u1 := w.add("IFCSIUNIT(*,.LENGTHUNIT.,$,.METRE.)")
	u2 := w.add("IFCSIUNIT(*,.AREAUNIT.,$,.SQUARE_METRE.)")
	u3 := w.add("IFCSIUNIT(*,.VOLUMEUNIT.,$,.CUBIC_METRE.)")
	u4 := w.add("IFCSIUNIT(*,.PLANEANGLEUNIT.,$,.RADIAN.)")
	units := w.add("IFCUNITASSIGNMENT((#%d,#%d,#%d,#%d))", u1, u2, u3, u4)
	proj := w.add("IFCPROJECT('%s',$,%s,%s,$,$,$,(#%d),#%d)", w.guid("project"), ifcS(m.project), ifcS(m.title+" — AMU / Matrix"), ctx, units)

	// ── الموقع ← البناية ← الطابق ──
	sitePl := w.add("IFCLOCALPLACEMENT($,#%d)", wcs)
	site := w.add("IFCSITE('%s',$,'Site',$,$,#%d,$,$,.ELEMENT.,$,$,$,$,$)", w.guid("site"), sitePl)
	bldPl := w.add("IFCLOCALPLACEMENT(#%d,#%d)", sitePl, wcs)
	bld := w.add("IFCBUILDING('%s',$,%s,$,$,#%d,$,%s,.ELEMENT.,$,$,$)", w.guid("building"), ifcS(m.building), bldPl, ifcS(m.project))
	stPl := w.add("IFCLOCALPLACEMENT(#%d,#%d)", bldPl, wcs)
	storey := w.add("IFCBUILDINGSTOREY('%s',$,%s,$,$,#%d,$,%s,.ELEMENT.,0.)", w.guid("storey"), ifcS(m.floor), stPl, ifcS(m.floorAr))
	w.add("IFCRELAGGREGATES('%s',$,$,$,#%d,(#%d))", w.guid("agg-site"), proj, site)
	w.add("IFCRELAGGREGATES('%s',$,$,$,#%d,(#%d))", w.guid("agg-bld"), site, bld)
	w.add("IFCRELAGGREGATES('%s',$,$,$,#%d,(#%d))", w.guid("agg-storey"), bld, storey)

	// ── الألوان ──
	style := func(mat string) int {
		mt, ok := materials[mat]
		if !ok {
			return 0
		}
		if id, ok := w.keys["style|"+mat]; ok {
			return id
		}
		col := w.add("IFCCOLOURRGB($,%s,%s,%s)", ifcR(mt.r), ifcR(mt.g), ifcR(mt.b))
		sh := w.add("IFCSURFACESTYLESHADING(#%d,%s)", col, ifcR(mt.t))
		return w.once("style|"+mat, "IFCSURFACESTYLE(%s,.BOTH.,(#%d))", ifcS(mt.name), sh)
	}
	prof2 := w.add("IFCAXIS2PLACEMENT2D(#%d,$)", w.add("IFCCARTESIANPOINT((0.,0.))"))

	ids := make([]int, len(m.elems))
	contained, spaces := []int{}, []int{}
	for i, e := range m.elems {
		if len(e.parts) == 0 {
			continue
		}
		b := e.parts[0]
		// العنصر بموقعه واتجاهه، وأجزاؤه نسبةً إله
		lp := w.add("IFCLOCALPLACEMENT(#%d,#%d)", stPl, w.placement3(b.cx, b.cy, 0, b.rot))
		ar := b.rot * math.Pi / 180
		ca, sa := math.Cos(ar), math.Sin(ar)
		solids := []string{}
		for _, s := range e.parts {
			dx, dy := s.cx-b.cx, s.cy-b.cy
			lx, ly := dx*ca+dy*sa, -dx*sa+dy*ca
			var prof int
			if s.r > 0 {
				prof = w.add("IFCCIRCLEPROFILEDEF(.AREA.,$,#%d,%s)", prof2, ifcR(s.r))
			} else {
				prof = w.add("IFCRECTANGLEPROFILEDEF(.AREA.,$,#%d,%s,%s)", prof2, ifcR(s.lx), ifcR(s.ly))
			}
			sol := w.add("IFCEXTRUDEDAREASOLID(#%d,#%d,#%d,%s)", prof, w.placement3(lx, ly, s.z0, s.rot-b.rot), w.dir3(0, 0, 1), ifcR(s.h))
			if st := style(s.mat); st > 0 {
				w.add("IFCSTYLEDITEM(#%d,(#%d),$)", sol, st)
			}
			solids = append(solids, "#"+strconv.Itoa(sol))
		}
		rep := w.add("IFCSHAPEREPRESENTATION(#%d,'Body','SweptSolid',(%s))", body, strings.Join(solids, ","))
		pds := w.add("IFCPRODUCTDEFINITIONSHAPE($,$,(#%d))", rep)
		g := w.guid(fmt.Sprintf("elem|%d|%s|%s", i, e.kind, e.name))
		desc := ifcS(e.long)
		switch e.kind {
		case "wall":
			ids[i] = w.add("IFCWALL('%s',$,%s,%s,$,#%d,#%d,%s,.%s.)", g, ifcS(e.name), desc, lp, pds, ifcS(e.tag), e.pre)
		case "slab":
			ids[i] = w.add("IFCSLAB('%s',$,%s,%s,$,#%d,#%d,$,.FLOOR.)", g, ifcS(e.name), desc, lp, pds)
		case "space":
			ids[i] = w.add("IFCSPACE('%s',$,%s,$,$,#%d,#%d,%s,.ELEMENT.,.INTERNAL.,$)", g, ifcS(e.tag+" "+e.name), lp, pds, ifcS(e.long))
		case "opening":
			ids[i] = w.add("IFCOPENINGELEMENT('%s',$,%s,$,$,#%d,#%d,$,.OPENING.)", g, ifcS(e.name), lp, pds)
		case "door":
			op := "SINGLE_SWING_LEFT"
			if e.double {
				op = "DOUBLE_DOOR_SINGLE_SWING"
			}
			ids[i] = w.add("IFCDOOR('%s',$,%s,%s,$,#%d,#%d,%s,%s,%s,.DOOR.,.%s.,$)", g, ifcS(e.name), desc, lp, pds, ifcS(e.tag), ifcR(e.oh), ifcR(e.ow), op)
		case "window":
			ids[i] = w.add("IFCWINDOW('%s',$,%s,%s,$,#%d,#%d,%s,%s,%s,.WINDOW.,.SINGLE_PANEL.,$)", g, ifcS(e.name), desc, lp, pds, ifcS(e.tag), ifcR(e.oh), ifcR(e.ow))
		default: // device
			ids[i] = w.add("%s('%s',$,%s,%s,%s,#%d,#%d,%s,.%s.)", e.class, g, ifcS(e.name), desc, ifcS(e.objType), lp, pds, ifcS(e.tag), e.pre)
		}
		switch e.kind {
		case "space":
			spaces = append(spaces, ids[i])
		case "opening":
		default:
			contained = append(contained, ids[i])
		}
	}
	// ── العلاقات: الفتحة تقص الجدار، والباب/الشباك يملي الفتحة ──
	for i, e := range m.elems {
		switch e.kind {
		case "opening":
			w.add("IFCRELVOIDSELEMENT('%s',$,$,$,#%d,#%d)", w.guid(fmt.Sprintf("void|%d", i)), ids[e.host], ids[i])
		case "door", "window":
			w.add("IFCRELFILLSELEMENT('%s',$,$,$,#%d,#%d)", w.guid(fmt.Sprintf("fill|%d", i)), ids[e.host], ids[i])
		}
	}
	refs := func(xs []int) string {
		s := make([]string, len(xs))
		for i, x := range xs {
			s[i] = "#" + strconv.Itoa(x)
		}
		return strings.Join(s, ",")
	}
	if len(contained) > 0 {
		w.add("IFCRELCONTAINEDINSPATIALSTRUCTURE('%s',$,'Storey elements',$,(%s),#%d)", w.guid("contained"), refs(contained), storey)
	}
	if len(spaces) > 0 {
		w.add("IFCRELAGGREGATES('%s',$,'Spaces',$,#%d,(%s))", w.guid("agg-spaces"), storey, refs(spaces))
	}
	// ── الخصائص والكميات ──
	for i, e := range m.elems {
		if ids[i] == 0 {
			continue
		}
		if e.kind == "wall" {
			ext := w.add("IFCPROPERTYSINGLEVALUE('IsExternal',$,IFCBOOLEAN(.%s.),$)", map[bool]string{true: "T", false: "F"}[e.ext])
			ps := w.add("IFCPROPERTYSET('%s',$,'Pset_WallCommon',$,(#%d))", w.guid(fmt.Sprintf("pswc|%d", i)), ext)
			w.add("IFCRELDEFINESBYPROPERTIES('%s',$,$,$,(#%d),#%d)", w.guid(fmt.Sprintf("rpswc|%d", i)), ids[i], ps)
		}
		if e.kind == "space" && e.area > 0 {
			q := w.add("IFCQUANTITYAREA('NetFloorArea',$,$,%s,$)", ifcR(e.area))
			eq := w.add("IFCELEMENTQUANTITY('%s',$,'Qto_SpaceBaseQuantities',$,$,(#%d))", w.guid(fmt.Sprintf("qto|%d", i)), q)
			w.add("IFCRELDEFINESBYPROPERTIES('%s',$,$,$,(#%d),#%d)", w.guid(fmt.Sprintf("rqto|%d", i)), ids[i], eq)
		}
		if len(e.props) == 0 {
			continue
		}
		ps := []int{}
		for _, kv := range e.props {
			ps = append(ps, w.add("IFCPROPERTYSINGLEVALUE(%s,$,IFCLABEL(%s),$)", ifcS(kv[0]), ifcS(kv[1])))
		}
		set := "AMU_Element"
		if e.kind == "device" {
			set = "AMU_Device"
		}
		pset := w.add("IFCPROPERTYSET('%s',$,'%s',$,(%s))", w.guid(fmt.Sprintf("ps|%d", i)), set, refs(ps))
		w.add("IFCRELDEFINESBYPROPERTIES('%s',$,$,$,(#%d),#%d)", w.guid(fmt.Sprintf("rps|%d", i)), ids[i], pset)
	}

	var out strings.Builder
	out.WriteString("ISO-10303-21;\nHEADER;\n")
	out.WriteString("FILE_DESCRIPTION(('ViewDefinition [ReferenceView_V1.2]'),'2;1');\n")
	fmt.Fprintf(&out, "FILE_NAME(%s,'%s',('Matrix'),('Al-Amani United'),'AMU Drawing Engine','AMU staffmanage','');\n",
		ifcS(asciiName(m.project)+".ifc"), time.Now().UTC().Format("2006-01-02T15:04:05"))
	out.WriteString("FILE_SCHEMA(('IFC4'));\nENDSEC;\nDATA;\n")
	out.WriteString(w.b.String())
	out.WriteString("ENDSEC;\nEND-ISO-10303-21;\n")
	return []byte(out.String()), nil
}
