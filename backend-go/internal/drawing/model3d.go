package drawing

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ 🧊 النموذج الثلاثي (ع 12-18) ═══
// «المصممة طلبت الرسم يكون قوي وبصيغ البرامج مال التصاميم» — نفس المخطط المعماري
// (الغرف والجدران والفتحات والأجهزة) يصير نموذج ثلاثي بالأمتار:
//   IFC4 (BIM) ← ريفت · أرشيكاد · سكتشاب · FreeCAD · نافيسوركس
//   OBJ        ← ثري دي ماكس · بلندر · لومين · تويِن موشن · D5
// المحاور: X شرق، Y شمال، Z فوگ. أصل النموذج = الزاوية الجنوبية الغربية للبناية.

// shape3 منشور: مستطيل أو دائرة مرفوعة من z0 بارتفاع h.
type shape3 struct {
	cx, cy, z0, h float64 // مركز القاعدة (م)
	rot           float64 // درجات عكس عقارب الساعة من +X
	lx, ly        float64 // المستطيل: الطول (على محور الدوران) والعرض
	r             float64 // > 0 = دائرة
	mat           string
}

// elem3 عنصر بالنموذج (جدار، أرضية، غرفة، باب، شباك، فتحة، جهاز).
type elem3 struct {
	kind    string // wall · slab · space · opening · door · window · device
	class   string // صنف IFC
	pre     string // PredefinedType
	objType string
	name    string // إنگليزي (أسماء الملفات والبرامج)
	long    string // عربي
	tag     string
	parts   []shape3 // الجسم (IFC)
	mesh    []shape3 // الجسم بعد قص الفتحات (OBJ) — فارغ = parts
	props   [][2]string
	ext     bool
	area    float64
	host    int // الفتحة: رقم الجدار · الباب/الشباك: رقم الفتحة
	ow, oh  float64
	double  bool
}

type model3 struct {
	project, building, floor, floorAr, title string
	h                                        float64
	w, d                                     float64
	elems                                    []elem3
}

// material لون المادة (RGB 0..1) وشفافيتها.
type material struct {
	r, g, b, t float64
	name       string
}

var materials = map[string]material{
	"wall_ext":   {0.90, 0.88, 0.84, 0, "Exterior wall plaster"},
	"wall_int":   {0.97, 0.96, 0.94, 0, "Interior wall paint"},
	"floor":      {0.86, 0.84, 0.80, 0, "Porcelain floor"},
	"floor_wet":  {0.80, 0.86, 0.90, 0, "Ceramic tiles"},
	"floor_wood": {0.72, 0.56, 0.40, 0, "Wood parquet"},
	"floor_med":  {0.84, 0.92, 0.90, 0, "Vinyl medical floor"},
	"floor_out":  {0.70, 0.74, 0.66, 0, "Outdoor paving"},
	"door":       {0.52, 0.34, 0.20, 0, "Wood door"},
	"frame":      {0.22, 0.23, 0.25, 0, "Aluminium frame"},
	"glass":      {0.55, 0.74, 0.88, 0.6, "Glass"},
	"dev_white":  {0.95, 0.95, 0.95, 0, "Device white"},
	"dev_dark":   {0.12, 0.13, 0.15, 0, "Device black"},
	"dev_red":    {0.80, 0.16, 0.16, 0, "Device red"},
}

func floorMat(t string) string {
	switch t {
	case "bath", "wc", "toilet", "kitchen", "laundry", "pantry":
		return "floor_wet"
	case "bedroom", "master", "guest", "majlis", "office", "meeting":
		return "floor_wood"
	case "ward", "icu", "or", "clinic", "exam", "lab", "xray", "nurse", "pharmacy":
		return "floor_med"
	case "balcony", "yard", "garage":
		return "floor_out"
	}
	return "floor"
}

// asciiName اسم يقبله كل برنامج (3ds Max يتعثر بالعربي بأسماء العناصر).
func asciiName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '/' || r == '.':
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	return out
}

// along نقطة على محور جدار: البداية (x0,y0)، الاتجاه rot، والمسافة t.
func along(x0, y0, rot, t float64) (float64, float64) {
	a := rot * math.Pi / 180
	return x0 + t*math.Cos(a), y0 + t*math.Sin(a)
}

// buildModel يبني النموذج الثلاثي من نفس حسابات المخطط (نفس الغرف والفتحات والأسماء).
func buildModel(spec PlanSpec) (*model3, error) {
	p, err := newPlan(spec)
	if err != nil {
		return nil, err
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, r := range p.rooms {
		minX, minY = math.Min(minX, r.X), math.Min(minY, r.Y)
		maxX, maxY = math.Max(maxX, r.X+r.W), math.Max(maxY, r.Y+r.D)
	}
	p.bx0, p.by0, p.bx1, p.by1 = minX, minY, maxX, maxY
	H := spec.Height
	if H <= 0 {
		H = 3.0
	}
	H = math.Max(2.4, math.Min(H, 8))
	// المخطط: x يمين، y لتحت (جنوب). النموذج: y شمال.
	X := func(x float64) float64 { return x - minX }
	Y := func(y float64) float64 { return maxY - y }

	bt := map[string]string{"house": "House", "villa": "Villa", "office": "Office", "hospital": "Hospital", "clinic": "Clinic", "school": "School", "shop": "Shop", "warehouse": "Warehouse"}[spec.Building]
	m := &model3{project: strings.TrimSpace(spec.Project), building: strings.TrimSpace(bt + " Building"), h: H, w: maxX - minX, d: maxY - minY}
	if m.project == "" {
		m.project = "AMU Project"
	}
	m.title = firstNonBlank(spec.Title, strings.TrimSpace(bt+" Floor Plan"))
	m.floor, m.floorAr = "Ground Floor", "الطابق الأرضي"
	if f := strings.TrimSpace(spec.Floor); f != "" {
		en, ar := f, ""
		if i := strings.Index(f, "/"); i >= 0 {
			en, ar = strings.TrimSpace(f[:i]), strings.TrimSpace(f[i+1:])
		}
		if hasArabic(en) && ar == "" {
			en, ar = "Floor", en
		}
		m.floor, m.floorAr = firstNonBlank(en, "Floor"), ar
	}

	// ── الأرضيات والغرف ──
	for i, r := range p.rooms {
		t := p.types[i]
		ar := firstNonBlank(r.NameAr, roomAr[t])
		en := r.Name
		if hasArabic(en) || strings.TrimSpace(en) == "" {
			tt := strings.ReplaceAll(t, "_", " ")
			if tt == "" {
				tt = "room"
			}
			en = fmt.Sprintf("%s%s %02d", strings.ToUpper(tt[:1]), tt[1:], i+1)
		}
		cx, cy := X(r.X+r.W/2), Y(r.Y+r.D/2)
		m.elems = append(m.elems, elem3{kind: "slab", class: "IFCSLAB", pre: "FLOOR", name: "Floor - " + en, long: ar,
			parts: []shape3{{cx: cx, cy: cy, z0: -0.15, h: 0.15, lx: r.W, ly: r.D, mat: floorMat(t)}},
			props: [][2]string{{"Room", en}, {"Finish", materials[floorMat(t)].name}}})
		m.elems = append(m.elems, elem3{kind: "space", class: "IFCSPACE", name: en, long: ar, tag: fmt.Sprintf("%02d", i+1),
			parts: []shape3{{cx: cx, cy: cy, z0: 0, h: H, lx: r.W, ly: r.D}}, area: r.W * r.D,
			props: [][2]string{{"RoomType", t}, {"NameAr", ar}, {"Width_m", fmt.Sprintf("%.2f", r.W)}, {"Depth_m", fmt.Sprintf("%.2f", r.D)}}})
	}

	// ── الجدران بفتحاتها ──
	doorH := math.Min(2.1, H-0.25)
	nDoor, nWin, nWall := 0, 0, 0
	for _, wl := range p.walls {
		th := intWall
		mat := "wall_int"
		if wl.ext {
			th, mat = extWall, "wall_ext"
		}
		// محور الجدار ممدود نص سمك من الطرفين حتى الزوايا تتسكّر
		var x0, y0, rot float64
		if wl.horiz {
			x0, y0, rot = X(wl.a-th/2), Y(wl.pos), 0
		} else {
			// عمودي بالمخطط (y لتحت) = من الشمال للجنوب؛ نمشي من الجنوب للشمال
			x0, y0, rot = X(wl.pos), Y(wl.b+th/2), 90
		}
		L := wl.b - wl.a + th
		nWall++
		wi := len(m.elems)
		cx, cy := along(x0, y0, rot, L/2)
		name := fmt.Sprintf("Wall-%02d", nWall)
		kindAr := "جدار داخلي"
		if wl.ext {
			kindAr = "جدار خارجي"
		}
		m.elems = append(m.elems, elem3{kind: "wall", class: "IFCWALL", pre: map[bool]string{true: "STANDARD", false: "PARTITIONING"}[wl.ext],
			name: name, long: kindAr, tag: name, ext: wl.ext,
			parts: []shape3{{cx: cx, cy: cy, z0: 0, h: H, rot: rot, lx: L, ly: th, mat: mat}},
			props: [][2]string{{"Thickness_mm", fmt.Sprintf("%.0f", th*1000)}, {"Height_m", fmt.Sprintf("%.2f", H)}, {"Length_m", fmt.Sprintf("%.2f", L)}}})
		type cut struct{ t0, t1, z0, z1 float64 }
		cuts := []cut{}
		for _, o := range p.opens {
			if o.horiz != wl.horiz || math.Abs(o.pos-wl.pos) > eps {
				continue
			}
			mid := (o.a + o.b) / 2
			if mid < wl.a-eps || mid > wl.b+eps {
				continue
			}
			w := o.b - o.a
			var t0 float64
			if wl.horiz {
				t0 = o.a - wl.a + th/2
			} else {
				t0 = wl.b - o.b + th/2
			}
			t1 := t0 + w
			z0, z1 := 0.0, doorH
			if !o.door {
				z0, z1 = 0.9, math.Min(2.1, H-0.3)
				if w <= 0.8 { // شباك تهوية (حمام/مطبخ) عالي
					z0 = math.Min(1.6, z1-0.4)
				}
			}
			cuts = append(cuts, cut{t0, t1, z0, z1})
			ocx, ocy := along(x0, y0, rot, (t0+t1)/2)
			oi := len(m.elems)
			m.elems = append(m.elems, elem3{kind: "opening", class: "IFCOPENINGELEMENT", pre: "OPENING", name: fmt.Sprintf("Opening-%s-%d", name, len(cuts)),
				parts: []shape3{{cx: ocx, cy: ocy, z0: z0, h: z1 - z0, rot: rot, lx: w, ly: th + 0.1}}, host: wi})
			if o.door {
				nDoor++
				tag := fmt.Sprintf("D%02d", nDoor)
				d := elem3{kind: "door", class: "IFCDOOR", pre: "DOOR", name: "Door " + tag, long: "باب", tag: tag, host: oi, ow: w, oh: z1 - z0, double: o.double}
				if o.open {
					d.long = "فتحة"
				}
				// الچارچوب + الضلفة (أو ضلفتين)
				fr := 0.05
				d.parts = append(d.parts,
					frameBar(x0, y0, rot, t0, t0+fr, 0, z1, th+0.02),
					frameBar(x0, y0, rot, t1-fr, t1, 0, z1, th+0.02),
					frameBar(x0, y0, rot, t0, t1, z1-fr, z1, th+0.02))
				if !o.open {
					if o.double {
						half := (w - 2*fr) / 2
						d.parts = append(d.parts, leaf(x0, y0, rot, t0+fr, t0+fr+half-0.005, z1-fr), leaf(x0, y0, rot, t0+fr+half+0.005, t1-fr, z1-fr))
					} else {
						d.parts = append(d.parts, leaf(x0, y0, rot, t0+fr, t1-fr, z1-fr))
					}
				}
				d.props = [][2]string{{"Width_mm", fmt.Sprintf("%.0f", w*1000)}, {"Height_mm", fmt.Sprintf("%.0f", (z1-z0)*1000)}}
				m.elems = append(m.elems, d)
			} else {
				nWin++
				tag := fmt.Sprintf("W%02d", nWin)
				wn := elem3{kind: "window", class: "IFCWINDOW", pre: "WINDOW", name: "Window " + tag, long: "شباك", tag: tag, host: oi, ow: w, oh: z1 - z0}
				fr := 0.05
				wn.parts = append(wn.parts,
					frameBar(x0, y0, rot, t0, t0+fr, z0, z1, 0.08), frameBar(x0, y0, rot, t1-fr, t1, z0, z1, 0.08),
					frameBar(x0, y0, rot, t0, t1, z0, z0+fr, 0.08), frameBar(x0, y0, rot, t0, t1, z1-fr, z1, 0.08))
				if w > 1.2 { // قاطع بالنص
					mid := (t0 + t1) / 2
					wn.parts = append(wn.parts, frameBar(x0, y0, rot, mid-fr/2, mid+fr/2, z0, z1, 0.08))
				}
				gcx, gcy := along(x0, y0, rot, (t0+t1)/2)
				wn.parts = append(wn.parts, shape3{cx: gcx, cy: gcy, z0: z0 + fr, h: z1 - z0 - 2*fr, rot: rot, lx: w - 2*fr, ly: 0.012, mat: "glass"})
				wn.props = [][2]string{{"Width_mm", fmt.Sprintf("%.0f", w*1000)}, {"Height_mm", fmt.Sprintf("%.0f", (z1-z0)*1000)}, {"Sill_mm", fmt.Sprintf("%.0f", z0*1000)}}
				m.elems = append(m.elems, wn)
			}
		}
		// قطع الجدار بعد الفتحات (لـOBJ — البرامج ما تقص لحالها)
		sort.Slice(cuts, func(i, j int) bool { return cuts[i].t0 < cuts[j].t0 })
		piece := func(t0, t1, z0, z1 float64) {
			if t1-t0 < 0.005 || z1-z0 < 0.005 {
				return
			}
			pcx, pcy := along(x0, y0, rot, (t0+t1)/2)
			m.elems[wi].mesh = append(m.elems[wi].mesh, shape3{cx: pcx, cy: pcy, z0: z0, h: z1 - z0, rot: rot, lx: t1 - t0, ly: th, mat: mat})
		}
		t := 0.0
		for _, c := range cuts {
			piece(t, c.t0, 0, H)
			piece(c.t0, c.t1, 0, c.z0)
			piece(c.t0, c.t1, c.z1, H)
			t = math.Max(t, c.t1)
		}
		piece(t, L, 0, H)
	}

	// ── الأجهزة (نفس الأسماء الي بالمخطط: CAM-01 …) ──
	if len(spec.Devices) > 0 {
		devs, infos, _, _ := p.resolveDevices(spec)
		// طول الكيبل نفس حساب المخطط
		cab := cableLengths(p, spec, devs)
		for i, d := range devs {
			inf := infos[i]
			inf.cable = cab[i]
			e := device3(d, inf, H, X(d.X), Y(d.Y), camDir(p, d))
			m.elems = append(m.elems, e)
		}
	}
	return m, nil
}

// frameBar قطعة چارچوب على محور الجدار من t0 لـt1 وبين z0 وz1.
func frameBar(x0, y0, rot, t0, t1, z0, z1, depth float64) shape3 {
	cx, cy := along(x0, y0, rot, (t0+t1)/2)
	return shape3{cx: cx, cy: cy, z0: z0, h: z1 - z0, rot: rot, lx: t1 - t0, ly: depth, mat: "frame"}
}

// leaf ضلفة باب مسكّرة بنص الجدار.
func leaf(x0, y0, rot, t0, t1, top float64) shape3 {
	cx, cy := along(x0, y0, rot, (t0+t1)/2)
	return shape3{cx: cx, cy: cy, z0: 0.01, h: top - 0.01, rot: rot, lx: t1 - t0, ly: 0.045, mat: "door"}
}

// cableLengths نفس حساب طول الكيبل بالمخطط (ممر رئيسي ← الرك، ×١٫١ + ٣ م).
func cableLengths(p *planCalc, spec PlanSpec, devs []Device) []float64 {
	out := make([]float64, len(devs))
	if spec.NoCabling {
		return out
	}
	rack, spine := -1, -1
	for i, d := range devs {
		if d.Type == "rack" && rack < 0 {
			rack = i
		}
	}
	for i, r := range p.rooms {
		if p.types[i] == "corridor" || p.types[i] == "hall" || p.types[i] == "lobby" {
			if spine < 0 || r.W*r.D > p.rooms[spine].W*p.rooms[spine].D {
				spine = i
			}
		}
	}
	if rack < 0 {
		return out
	}
	R := devs[rack]
	for i, d := range devs {
		if i == rack || d.Type == "smoke" || d.Type == "rack" {
			continue
		}
		var l float64
		if spine >= 0 {
			s := p.rooms[spine]
			if s.W >= s.D {
				yb := s.Y + s.D/2
				l = math.Abs(yb-d.Y) + math.Abs(R.X-d.X) + math.Abs(R.Y-yb)
			} else {
				xb := s.X + s.W/2
				l = math.Abs(xb-d.X) + math.Abs(R.Y-d.Y) + math.Abs(R.X-xb)
			}
		} else {
			l = math.Abs(R.Y-d.Y) + math.Abs(R.X-d.X)
		}
		out[i] = math.Ceil(l*1.1 + 3)
	}
	return out
}

var defaultPoEPlan = map[string]float64{"camera": 6.5, "dome": 6.5, "fisheye": 6.5, "ptz": 30, "ap": 15, "reader": 5}

// device3 الجهاز كجسم بارتفاع تركيبه الحقيقي وصنف IFC الصحيح.
func device3(d Device, inf devInfo, H, x, y, dir float64) elem3 {
	poe := d.PoE
	if poe == 0 {
		poe = defaultPoEPlan[d.Type]
	}
	e := elem3{kind: "device", name: inf.id, tag: inf.id, props: deviceAttrs(d, inf, poe)}
	rot := 90 - dir // من الشمال مع عقارب الساعة ← من الشرق عكسها
	sh := func(z0, h, lx, ly, r float64, mat string) shape3 {
		return shape3{cx: x, cy: y, z0: z0, h: h, rot: rot, lx: lx, ly: ly, r: r, mat: mat}
	}
	switch d.Type {
	case "camera":
		e.class, e.pre, e.long = "IFCAUDIOVISUALAPPLIANCE", "CAMERA", "كاميرا بوليت"
		// الجسم متجه للهدف + قاعدة على السقف
		bx, by := x+0.06*math.Cos(rot*math.Pi/180), y+0.06*math.Sin(rot*math.Pi/180)
		e.parts = []shape3{sh(H-0.18, 0.18, 0, 0, 0.035, "dev_white"),
			{cx: bx, cy: by, z0: H - 0.3, h: 0.09, rot: rot, lx: 0.24, ly: 0.09, mat: "dev_white"}}
	case "dome", "fisheye":
		e.class, e.pre, e.long = "IFCAUDIOVISUALAPPLIANCE", "CAMERA", "كاميرا دوم"
		e.parts = []shape3{sh(H-0.09, 0.09, 0, 0, 0.065, "dev_white"), sh(H-0.12, 0.03, 0, 0, 0.045, "dev_dark")}
	case "ptz":
		e.class, e.pre, e.long = "IFCAUDIOVISUALAPPLIANCE", "CAMERA", "كاميرا PTZ"
		e.parts = []shape3{sh(H-0.12, 0.12, 0, 0, 0.04, "dev_white"), sh(H-0.32, 0.2, 0, 0, 0.1, "dev_white")}
	case "ap":
		e.class, e.pre, e.long = "IFCCOMMUNICATIONSAPPLIANCE", "ROUTER", "أكسس بوينت واي فاي"
		e.objType = "Wi-Fi Access Point"
		e.parts = []shape3{sh(H-0.035, 0.035, 0, 0, 0.11, "dev_white")}
	case "smoke":
		e.class, e.pre, e.long = "IFCSENSOR", "SMOKESENSOR", "كاشف دخان"
		e.parts = []shape3{sh(H-0.05, 0.05, 0, 0, 0.055, "dev_white")}
	case "data":
		e.class, e.pre, e.long = "IFCOUTLET", "DATAOUTLET", "نقطة شبكة Cat6"
		e.parts = []shape3{sh(0.3, 0.086, 0.086, 0.025, 0, "dev_white")}
	case "reader":
		e.class, e.pre, e.long = "IFCSENSOR", "IDENTIFIERSENSOR", "قارئ بطاقات/بصمة"
		e.parts = []shape3{sh(1.15, 0.13, 0.08, 0.035, 0, "dev_dark")}
	case "tv":
		e.class, e.pre, e.long = "IFCAUDIOVISUALAPPLIANCE", "DISPLAY", "شاشة"
		e.parts = []shape3{sh(1.3, 0.62, 1.1, 0.05, 0, "dev_dark")}
	case "rack":
		e.class, e.pre, e.long = "IFCCOMMUNICATIONSAPPLIANCE", "USERDEFINED", "كابينة شبكة (رك)"
		e.objType = "Network rack 42U"
		e.parts = []shape3{sh(0, 2.0, 0.6, 0.8, 0, "dev_dark")}
	case "nvr", "switch":
		e.class, e.pre, e.long = "IFCCOMMUNICATIONSAPPLIANCE", "NETWORKAPPLIANCE", map[string]string{"nvr": "مسجّل NVR", "switch": "سويج"}[d.Type]
		e.parts = []shape3{sh(1.0, 0.045, 0.44, 0.33, 0, "dev_dark")}
	default:
		e.class, e.pre, e.long = "IFCCOMMUNICATIONSAPPLIANCE", "USERDEFINED", d.Type
		e.objType = firstNonBlank(d.Type, "Device")
		e.parts = []shape3{sh(1.0, 0.2, 0.2, 0.2, 0, "dev_dark")}
	}
	if inf.room != "" {
		e.long += " — " + inf.room
	}
	return e
}

func firstNonBlank(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func hasArabic(s string) bool {
	for _, r := range s {
		if r >= 0x0600 && r <= 0x06FF {
			return true
		}
	}
	return false
}
