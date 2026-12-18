// Package drawing محرّك رسم هندسي دقيق لماتركس (ع 12-17).
//
// «المفروض يكدر يصمم صورة ونتيجه قويه ومخطط… مثلهن وبدقتهن وباحترافيتهن». ماتركس (نموذج لغة)
// ما يرسم بكسلات؛ يعطي «مواصفة» (غرف بالأمتار، أجهزة الشبكة ومنو مربوط بمنو، أحمال الكهرباء)
// وهذا المحرّك يحسب ويرتّب ويرسم بالمسطرة: إطار ولوحة عنوان (ISO 5457 / ISO 7200)، رموز IEC 60617،
// أبعاد بالسنتيمتر، جداول كابلات ومواد. والرسم نفسه يطلع:
//   - SVG للعرض والطباعة (PDF من المتصفح بمقاس A3)،
//   - DXF (R12) يفتح بالأوتوكاد — المخططات المعمارية بمقياس 1:1 بالملم.
//
// الحزمة بلا قاعدة ولا شبكة: مدخلات ← رسم. الحفظ والصلاحيات بـservice.
package drawing

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Pt نقطة على الورقة (ملم، y لتحت).
type Pt struct{ X, Y float64 }

// Style شكل الخط والتعبئة.
type Style struct {
	Stroke  string  // "" = بلا خط
	Width   float64 // ملم
	Fill    string  // "" = بلا تعبئة
	Opacity float64 // شفافية التعبئة (0 = كاملة)
	Dash    string  // مثل "3 1.5"
	Solid   bool    // التعبئة تنكتب SOLID بالـDXF (جدران، رؤوس أسهم)
	Round   bool    // نهايات مدوّرة
}

// TextStyle شكل النص.
type TextStyle struct {
	Size     float64 // ملم (حجم الخط)
	Anchor   string  // start · middle · end
	Bold     bool
	Color    string
	Rotate   float64 // درجات (مع عقارب الساعة)
	Middle   bool    // y = منتصف السطر (وإلا خط القاعدة)
	Italic   bool
	Spacing  float64 // تباعد حروف (ملم)
	NoDXF    bool    // نص زخرفي ما ينكتب بالـDXF
	FontMono bool
}

type kind int

const (
	kLine kind = iota
	kPoly
	kCircle
	kArc
	kText
	kImage
)

type item struct {
	k      kind
	layer  string
	st     Style
	ts     TextStyle
	pts    []Pt
	closed bool
	c      Pt
	r      float64
	a0, a1 float64 // درجات، مع عقارب الساعة من +x
	text   string
	w, h   float64
	href   string
	grp    int // بلوك (رقمه + ١) — ٠ = حر
}

// Layer طبقة: اسم (مثل A-WALL) ولون أوتوكاد (ACI).
type Layer struct {
	Name  string
	Color int
	Desc  string
}

// Canvas ورقة رسم بالملم.
type Canvas struct {
	W, H     float64
	items    []item
	layers   []Layer
	layerSet map[string]bool
	// DXFScale يضرب الإحداثيات بالـDXF: المخطط المعماري 1:100 = 100 (فيصير الرسم بالملم الحقيقي).
	DXFScale float64
	Title    string
	blocks   []dxfBlock
	curBlock int
}

// dxfBlock جهاز كامل كبلوك أوتوكاد: يتحرك ككتلة وحدة ومعلوماته (ATTRIB) تنعدّ
// بـData Extraction — بدل خطوط متفرقة.
type dxfBlock struct {
	name, layer string
	base        Pt
	attrs       [][2]string
}

// BeginBlock كل الي ينرسم لحد EndBlock يصير بلوك واحد بالـDXF (الـSVG ما يتأثر).
func (c *Canvas) BeginBlock(name, layer string, base Pt, attrs [][2]string) {
	c.blocks = append(c.blocks, dxfBlock{name: name, layer: layer, base: base, attrs: attrs})
	c.curBlock = len(c.blocks)
}

// EndBlock يسد البلوك المفتوح.
func (c *Canvas) EndBlock() { c.curBlock = 0 }

// NewCanvas ورقة فارغة.
func NewCanvas(w, h float64) *Canvas {
	return &Canvas{W: w, H: h, layerSet: map[string]bool{}, DXFScale: 1}
}

// DefineLayer يعرّف طبقة (مرة وحدة).
func (c *Canvas) DefineLayer(name string, aci int, desc string) {
	if c.layerSet[name] {
		return
	}
	c.layerSet[name] = true
	c.layers = append(c.layers, Layer{Name: name, Color: aci, Desc: desc})
}

func (c *Canvas) add(it item) {
	if !c.layerSet[it.layer] {
		c.DefineLayer(it.layer, 7, "")
	}
	it.grp = c.curBlock
	c.items = append(c.items, it)
}

func (c *Canvas) Line(layer string, x1, y1, x2, y2 float64, st Style) {
	c.add(item{k: kLine, layer: layer, st: st, pts: []Pt{{x1, y1}, {x2, y2}}})
}

func (c *Canvas) Poly(layer string, pts []Pt, closed bool, st Style) {
	if len(pts) < 2 {
		return
	}
	cp := append([]Pt(nil), pts...)
	c.add(item{k: kPoly, layer: layer, st: st, pts: cp, closed: closed})
}

func (c *Canvas) Rect(layer string, x, y, w, h float64, st Style) {
	c.Poly(layer, []Pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, true, st)
}

func (c *Canvas) Circle(layer string, cx, cy, r float64, st Style) {
	c.add(item{k: kCircle, layer: layer, st: st, c: Pt{cx, cy}, r: r})
}

// Arc قوس من a0 لـa1 (درجات، مع عقارب الساعة على الشاشة).
func (c *Canvas) Arc(layer string, cx, cy, r, a0, a1 float64, st Style) {
	c.add(item{k: kArc, layer: layer, st: st, c: Pt{cx, cy}, r: r, a0: a0, a1: a1})
}

func (c *Canvas) Text(layer string, x, y float64, s string, ts TextStyle) {
	if strings.TrimSpace(s) == "" {
		return
	}
	if ts.Size == 0 {
		ts.Size = 2.5
	}
	c.add(item{k: kText, layer: layer, ts: ts, c: Pt{x, y}, text: s})
}

// Image صورة مضمّنة (SVG بس) — href = data URL.
func (c *Canvas) Image(layer string, x, y, w, h float64, href string) {
	c.add(item{k: kImage, layer: layer, c: Pt{x, y}, w: w, h: h, href: href})
}

// Arrow رأس سهم مملوء عند (x2,y2) باتجاه الخط.
func (c *Canvas) Arrow(layer string, x1, y1, x2, y2, size float64, color string) {
	a := math.Atan2(y2-y1, x2-x1)
	p1 := Pt{x2 - size*math.Cos(a-0.35), y2 - size*math.Sin(a-0.35)}
	p2 := Pt{x2 - size*math.Cos(a+0.35), y2 - size*math.Sin(a+0.35)}
	c.Poly(layer, []Pt{{x2, y2}, p1, p2}, true, Style{Fill: color, Solid: true})
}

// ── SVG ──

func f(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
	if s == "-0" {
		return "0"
	}
	return s
}

func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

var hexColor = func() func(string) string {
	return func(c string) string {
		c = strings.TrimSpace(c)
		if c == "" {
			return "none"
		}
		if c == "none" || c == "currentColor" {
			return c
		}
		if strings.HasPrefix(c, "#") && (len(c) == 4 || len(c) == 7 || len(c) == 9) {
			for _, r := range c[1:] {
				if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
					return "#000"
				}
			}
			return c
		}
		if strings.HasPrefix(c, "url(#") && strings.HasSuffix(c, ")") {
			return c
		}
		return "#000"
	}
}()

func styleAttrs(st Style) string {
	var b strings.Builder
	fmt.Fprintf(&b, ` fill="%s"`, hexColor(st.Fill))
	if st.Fill != "" && st.Opacity > 0 && st.Opacity < 1 {
		fmt.Fprintf(&b, ` fill-opacity="%s"`, f(st.Opacity))
	}
	if st.Stroke != "" {
		w := st.Width
		if w == 0 {
			w = 0.25
		}
		fmt.Fprintf(&b, ` stroke="%s" stroke-width="%s"`, hexColor(st.Stroke), f(w))
		if st.Dash != "" {
			fmt.Fprintf(&b, ` stroke-dasharray="%s"`, esc(st.Dash))
		}
		if st.Round {
			b.WriteString(` stroke-linecap="round" stroke-linejoin="round"`)
		} else {
			b.WriteString(` stroke-linejoin="miter"`)
		}
	}
	return b.String()
}

func arcPoint(c Pt, r, deg float64) Pt {
	a := deg * math.Pi / 180
	return Pt{c.X + r*math.Cos(a), c.Y + r*math.Sin(a)}
}

// SVG يرجّع الرسم كملف SVG (مقاس الورقة بالملم). extraDefs يضاف بـ<defs> (خطوط وزخارف).
func (c *Canvas) SVG(extraDefs string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%smm" height="%smm" viewBox="0 0 %s %s" font-family="Tajawal, 'Noto Sans Arabic', 'DejaVu Sans', Arial, sans-serif">`,
		f(c.W), f(c.H), f(c.W), f(c.H))
	if c.Title != "" {
		fmt.Fprintf(&b, "<title>%s</title>", esc(c.Title))
	}
	b.WriteString("<defs>" + extraDefs + "</defs>")
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%s" height="%s" fill="#ffffff"/>`, f(c.W), f(c.H))
	cur := ""
	for _, it := range c.items {
		if it.layer != cur {
			if cur != "" {
				b.WriteString("</g>")
			}
			fmt.Fprintf(&b, `<g data-layer="%s">`, esc(it.layer))
			cur = it.layer
		}
		switch it.k {
		case kLine:
			fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s"%s/>`, f(it.pts[0].X), f(it.pts[0].Y), f(it.pts[1].X), f(it.pts[1].Y), styleAttrs(it.st))
		case kPoly:
			var p strings.Builder
			for i, q := range it.pts {
				if i > 0 {
					p.WriteByte(' ')
				}
				p.WriteString(f(q.X) + "," + f(q.Y))
			}
			tag := "polyline"
			if it.closed {
				tag = "polygon"
			}
			fmt.Fprintf(&b, `<%s points="%s"%s/>`, tag, p.String(), styleAttrs(it.st))
		case kCircle:
			fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s"%s/>`, f(it.c.X), f(it.c.Y), f(it.r), styleAttrs(it.st))
		case kArc:
			p0, p1 := arcPoint(it.c, it.r, it.a0), arcPoint(it.c, it.r, it.a1)
			sweep := it.a1 - it.a0
			large := 0
			if math.Abs(sweep) > 180 {
				large = 1
			}
			dir := 1
			if sweep < 0 {
				dir = 0
			}
			fmt.Fprintf(&b, `<path d="M%s,%s A%s,%s 0 %d %d %s,%s"%s/>`, f(p0.X), f(p0.Y), f(it.r), f(it.r), large, dir, f(p1.X), f(p1.Y), styleAttrs(it.st))
		case kText:
			ts := it.ts
			anchor := ts.Anchor
			if anchor == "" {
				anchor = "start"
			}
			col := ts.Color
			if col == "" {
				col = "#111111"
			}
			fmt.Fprintf(&b, `<text x="%s" y="%s" font-size="%s" text-anchor="%s" fill="%s"`, f(it.c.X), f(it.c.Y), f(ts.Size), anchor, hexColor(col))
			if ts.Bold {
				b.WriteString(` font-weight="700"`)
			}
			if ts.Italic {
				b.WriteString(` font-style="italic"`)
			}
			if ts.Middle {
				b.WriteString(` dominant-baseline="central"`)
			}
			if ts.Spacing != 0 {
				fmt.Fprintf(&b, ` letter-spacing="%s"`, f(ts.Spacing))
			}
			if ts.FontMono {
				b.WriteString(` font-family="'DejaVu Sans Mono', Consolas, monospace"`)
			}
			if ts.Rotate != 0 {
				fmt.Fprintf(&b, ` transform="rotate(%s %s %s)"`, f(ts.Rotate), f(it.c.X), f(it.c.Y))
			}
			fmt.Fprintf(&b, `>%s</text>`, esc(it.text))
		case kImage:
			if strings.HasPrefix(it.href, "data:image/") || it.href == logoPlaceholder {
				fmt.Fprintf(&b, `<image x="%s" y="%s" width="%s" height="%s" href="%s" preserveAspectRatio="xMidYMid meet"/>`, f(it.c.X), f(it.c.Y), f(it.w), f(it.h), esc(it.href))
			}
		}
	}
	if cur != "" {
		b.WriteString("</g>")
	}
	b.WriteString("</svg>")
	return b.String()
}

// ── DXF (R12 / AC1009) — يفتح بكل نسخ الأوتوكاد وLibreCAD وDraftSight ──

func dxfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			b.WriteByte(' ')
		case r < 128:
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, `\U+%04X`, r)
		}
	}
	return b.String()
}

func dxfLayerName(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "0"
	}
	return b.String()
}

// dxfTextStyle نمط النص بالـDXF: خط TrueType (Arial) — خط الأوتوكاد الافتراضي txt.shx
// ما بيه حروف عربية فكل النص العربي چان يطلع «؟؟؟» عند المصمم.
const dxfTextStyle = "AMU"

// DXF يرجّع الرسم كملف DXF. الإحداثيات × DXFScale، وy تنقلب (الأوتوكاد y لفوگ).
// الأجهزة (BeginBlock) تنكتب بلوكات بمعلوماتها، والباقي كيانات حرة.
func (c *Canvas) DXF() string {
	k := c.DXFScale
	if k <= 0 {
		k = 1
	}
	var b strings.Builder
	w := func(code int, v string) { fmt.Fprintf(&b, "%d\n%s\n", code, v) }
	w(0, "SECTION")
	w(2, "HEADER")
	w(9, "$ACADVER")
	w(1, "AC1009")
	w(9, "$INSBASE")
	w(10, "0.0")
	w(20, "0.0")
	w(30, "0.0")
	w(9, "$EXTMIN")
	w(10, "0.0")
	w(20, "0.0")
	w(9, "$EXTMAX")
	w(10, f(c.W*k))
	w(20, f(c.H*k))
	w(9, "$LTSCALE")
	w(40, f(k))
	w(9, "$TEXTSTYLE")
	w(7, dxfTextStyle)
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "TABLES")
	w(0, "TABLE")
	w(2, "LTYPE")
	w(70, "2")
	w(0, "LTYPE")
	w(2, "CONTINUOUS")
	w(70, "0")
	w(3, "Solid line")
	w(72, "65")
	w(73, "0")
	w(40, "0.0")
	w(0, "LTYPE")
	w(2, "DASHED")
	w(70, "0")
	w(3, "__ __ __")
	w(72, "65")
	w(73, "2")
	w(40, "4.5")
	w(49, "3.0")
	w(49, "-1.5")
	w(0, "ENDTAB")
	w(0, "TABLE")
	w(2, "LAYER")
	w(70, strconv.Itoa(len(c.layers)+1))
	w(0, "LAYER")
	w(2, "0")
	w(70, "0")
	w(62, "7")
	w(6, "CONTINUOUS")
	for _, l := range c.layers {
		w(0, "LAYER")
		w(2, dxfLayerName(l.Name))
		w(70, "0")
		col := l.Color
		if col <= 0 {
			col = 7
		}
		w(62, strconv.Itoa(col))
		w(6, "CONTINUOUS")
	}
	w(0, "ENDTAB")
	w(0, "TABLE")
	w(2, "STYLE")
	w(70, "2")
	w(0, "STYLE")
	w(2, "STANDARD")
	w(70, "0")
	w(40, "0.0")
	w(41, "1.0")
	w(50, "0.0")
	w(71, "0")
	w(42, "2.5")
	w(3, "txt")
	w(4, "")
	w(0, "STYLE")
	w(2, dxfTextStyle)
	w(70, "0")
	w(40, "0.0")
	w(41, "1.0")
	w(50, "0.0")
	w(71, "0")
	w(42, "2.5")
	w(3, "arial.ttf")
	w(4, "")
	w(0, "ENDTAB")
	w(0, "ENDSEC")

	// الإحداثيات: حرة (نسبة لأصل الورقة) أو داخل بلوك (نسبة لنقطة البلوك)
	pageX := func(x float64) string { return f(x * k) }
	pageY := func(y float64) string { return f((c.H - y) * k) }
	names := c.blockNames()
	if len(c.blocks) > 0 {
		w(0, "SECTION")
		w(2, "BLOCKS")
		for bi, bl := range c.blocks {
			bx := func(x float64) string { return f((x - bl.base.X) * k) }
			by := func(y float64) string { return f((bl.base.Y - y) * k) }
			w(0, "BLOCK")
			w(8, "0")
			w(2, names[bi])
			if len(bl.attrs) > 0 {
				w(70, "2")
			} else {
				w(70, "0")
			}
			w(10, "0.0")
			w(20, "0.0")
			w(30, "0.0")
			w(3, names[bi])
			for _, it := range c.items {
				if it.grp == bi+1 {
					c.dxfEntity(w, it, k, bx, by)
				}
			}
			for ai, a := range bl.attrs {
				w(0, "ATTDEF")
				w(8, dxfLayerName(bl.layer))
				w(10, "0.0")
				w(20, f(-float64(ai+1)*2.2*k))
				w(30, "0.0")
				w(40, f(1.2*k))
				w(1, dxfText(a[1]))
				w(3, a[0])
				w(2, a[0])
				w(70, "1") // مخفية: المعلومة تنقرا وتنعدّ، والرسمة تبقى نظيفة
				w(7, dxfTextStyle)
			}
			w(0, "ENDBLK")
			w(8, "0")
		}
		w(0, "ENDSEC")
	}
	w(0, "SECTION")
	w(2, "ENTITIES")
	for _, it := range c.items {
		if it.grp == 0 {
			c.dxfEntity(w, it, k, pageX, pageY)
		}
	}
	for bi, bl := range c.blocks {
		ly := dxfLayerName(bl.layer)
		w(0, "INSERT")
		w(8, ly)
		if len(bl.attrs) > 0 {
			w(66, "1")
		}
		w(2, names[bi])
		w(10, pageX(bl.base.X))
		w(20, pageY(bl.base.Y))
		w(30, "0.0")
		if len(bl.attrs) == 0 {
			continue
		}
		for ai, a := range bl.attrs {
			w(0, "ATTRIB")
			w(8, ly)
			w(10, pageX(bl.base.X))
			w(20, f((c.H-bl.base.Y)*k-float64(ai+1)*2.2*k))
			w(30, "0.0")
			w(40, f(1.2*k))
			w(1, dxfText(a[1]))
			w(2, a[0])
			w(70, "1")
			w(7, dxfTextStyle)
		}
		w(0, "SEQEND")
		w(8, ly)
	}
	w(0, "ENDSEC")
	w(0, "EOF")
	return b.String()
}

// blockNames أسماء البلوكات: من اسم الجهاز (CAM-01) وما تتكرر.
func (c *Canvas) blockNames() []string {
	out := make([]string, len(c.blocks))
	seen := map[string]int{}
	for i, bl := range c.blocks {
		n := "AMU_" + dxfLayerName(bl.name)
		if n == "AMU_0" {
			n = fmt.Sprintf("AMU_DEV%d", i+1)
		}
		seen[n]++
		if seen[n] > 1 {
			n = fmt.Sprintf("%s_%d", n, seen[n])
		}
		out[i] = n
	}
	return out
}

// dxfEntity يكتب كيان واحد بالإحداثيات المعطاة (ورقة أو بلوك).
func (c *Canvas) dxfEntity(w func(int, string), it item, k float64, X, Y func(float64) string) {
	ly := dxfLayerName(it.layer)
	lt := func(st Style) {
		if st.Dash != "" {
			w(6, "DASHED")
		}
	}
	switch it.k {
	case kLine:
		w(0, "LINE")
		w(8, ly)
		lt(it.st)
		w(10, X(it.pts[0].X))
		w(20, Y(it.pts[0].Y))
		w(30, "0.0")
		w(11, X(it.pts[1].X))
		w(21, Y(it.pts[1].Y))
		w(31, "0.0")
	case kPoly:
		if it.st.Solid && it.st.Fill != "" && (len(it.pts) == 3 || len(it.pts) == 4) {
			p := it.pts
			q := []Pt{p[0], p[1], p[len(p)-1], p[2]} // SOLID بترتيب متعرّج
			if len(p) == 3 {
				q = []Pt{p[0], p[1], p[2], p[2]}
			}
			w(0, "SOLID")
			w(8, ly)
			for i, v := range q {
				w(10+i, X(v.X))
				w(20+i, Y(v.Y))
				w(30+i, "0.0")
			}
			if it.st.Stroke == "" {
				return
			}
		}
		if it.st.Stroke == "" && !(it.st.Fill != "" && !it.st.Solid) {
			return
		}
		w(0, "POLYLINE")
		w(8, ly)
		lt(it.st)
		w(66, "1")
		w(10, "0.0")
		w(20, "0.0")
		w(30, "0.0")
		if it.closed {
			w(70, "1")
		} else {
			w(70, "0")
		}
		for _, v := range it.pts {
			w(0, "VERTEX")
			w(8, ly)
			w(10, X(v.X))
			w(20, Y(v.Y))
			w(30, "0.0")
		}
		w(0, "SEQEND")
		w(8, ly)
	case kCircle:
		w(0, "CIRCLE")
		w(8, ly)
		lt(it.st)
		w(10, X(it.c.X))
		w(20, Y(it.c.Y))
		w(30, "0.0")
		w(40, f(it.r*k))
	case kArc:
		a0, a1 := it.a0, it.a1
		if a1 < a0 {
			a0, a1 = a1, a0
		}
		// مع عقارب الساعة بالشاشة = عكسها بعد قلب y
		s, e := norm360(-a1), norm360(-a0)
		w(0, "ARC")
		w(8, ly)
		lt(it.st)
		w(10, X(it.c.X))
		w(20, Y(it.c.Y))
		w(30, "0.0")
		w(40, f(it.r*k))
		w(50, f(s))
		w(51, f(e))
	case kText:
		if it.ts.NoDXF {
			return
		}
		h := it.ts.Size * 0.7 * k
		w(0, "TEXT")
		w(8, ly)
		w(10, X(it.c.X))
		w(20, Y(it.c.Y))
		w(30, "0.0")
		w(40, f(h))
		w(1, dxfText(it.text))
		if it.ts.Rotate != 0 {
			w(50, f(norm360(-it.ts.Rotate)))
		}
		w(7, dxfTextStyle)
		ha := 0
		switch it.ts.Anchor {
		case "middle":
			ha = 1
		case "end":
			ha = 2
		}
		va := 0
		if it.ts.Middle {
			va = 2
		}
		if ha != 0 || va != 0 {
			w(72, strconv.Itoa(ha))
			w(73, strconv.Itoa(va))
			w(11, X(it.c.X))
			w(21, Y(it.c.Y))
			w(31, "0.0")
		}
	}
}

func norm360(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	return a
}

// TextWidth تقدير عرض النص (ملم) — للتوسيط والقص بلا قياس خط حقيقي.
func TextWidth(s string, size float64) float64 {
	wd := 0.0
	for _, r := range s {
		switch {
		case r == ' ':
			wd += 0.28
		case r >= '0' && r <= '9', r == '.', r == ',':
			wd += 0.52
		case r >= 'A' && r <= 'Z':
			wd += 0.62
		case r < 128:
			wd += 0.5
		case r >= 0x0600 && r <= 0x06FF:
			wd += 0.5
		default:
			wd += 0.6
		}
	}
	return wd * size
}

// Fit يقص النص حتى ما يطلع عن العرض.
func Fit(s string, size, maxW float64) string {
	if TextWidth(s, size) <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && TextWidth(string(r)+"…", size) > maxW {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
