package drawing

import "math"

// ═══ الرموز الكهربائية (IEC 60617) — كلها عمودية: الطرف الأعلى (x, y-h) والأسفل (x, y+h) ═══

const elLayer = "E-SYMB"

func ink(w float64) Style { return Style{Stroke: Ink, Width: w} }

// SymBreaker قاطع دارة (×) — IEC 60617-07-13-05.
func SymBreaker(c *Canvas, x, y, h float64, color string) {
	if color == "" {
		color = Ink
	}
	st := Style{Stroke: color, Width: 0.35}
	c.Line(elLayer, x, y-h, x, y-2.4, st)
	c.Line(elLayer, x-0.9, y-3.3, x+0.9, y-1.5, st)
	c.Line(elLayer, x-0.9, y-1.5, x+0.9, y-3.3, st)
	c.Line(elLayer, x, y+2.4, x-2.2, y-2.0, st)
	c.Line(elLayer, x, y+2.4, x, y+h, st)
}

// SymIsolator مفتاح فصل (عازل) — شفرة وشحطة على الطرف الثابت.
func SymIsolator(c *Canvas, x, y, h float64, color string) {
	if color == "" {
		color = Ink
	}
	st := Style{Stroke: color, Width: 0.35}
	c.Line(elLayer, x, y-h, x, y-2.4, st)
	c.Line(elLayer, x-1, y-2.4, x+1, y-2.4, st)
	c.Line(elLayer, x, y+2.4, x-2.3, y-2.1, st)
	c.Line(elLayer, x, y+2.4, x, y+h, st)
	c.Circle(elLayer, x, y+2.4, 0.45, Style{Fill: color})
}

// SymRCD قاطع تسرب: قاطع + حلقة كشف (toroid) ورابط متقطع.
func SymRCD(c *Canvas, x, y, h float64, color string) {
	SymBreaker(c, x, y, h, color)
	if color == "" {
		color = Ink
	}
	c.Circle(elLayer, x, y+4.6, 1.1, Style{Stroke: color, Width: 0.3})
	c.Line(elLayer, x-1.1, y+4.6, x-3.2, y+4.6, Style{Stroke: color, Width: 0.25, Dash: "0.8 0.6"})
	c.Line(elLayer, x-3.2, y+4.6, x-3.2, y-0.4, Style{Stroke: color, Width: 0.25, Dash: "0.8 0.6"})
	c.Line(elLayer, x-3.2, y-0.4, x-1.3, y-0.4, Style{Stroke: color, Width: 0.25, Dash: "0.8 0.6"})
}

// SymFuse فيوز (gPV للألواح).
func SymFuse(c *Canvas, x, y, h float64, color string) {
	if color == "" {
		color = Ink
	}
	st := Style{Stroke: color, Width: 0.35}
	c.Line(elLayer, x, y-h, x, y+h, st)
	c.Rect(elLayer, x-1, y-2.6, 2, 5.2, Style{Stroke: color, Width: 0.35, Fill: "#ffffff"})
	c.Line(elLayer, x, y-2.6, x, y+2.6, st)
}

// SymEarth رمز الأرضي (IEC 60617-02-15-01) أسفل (x,y).
func SymEarth(c *Canvas, x, y float64, color string) {
	if color == "" {
		color = EarthG
	}
	st := Style{Stroke: color, Width: 0.4}
	c.Line(elLayer, x, y, x, y+2, st)
	c.Line(elLayer, x-2.4, y+2, x+2.4, y+2, st)
	c.Line(elLayer, x-1.6, y+2.9, x+1.6, y+2.9, st)
	c.Line(elLayer, x-0.8, y+3.8, x+0.8, y+3.8, st)
}

// SymSPD مانعة صواعق (Surge Protective Device) بين الخط والأرضي.
func SymSPD(c *Canvas, x, y float64, color string) {
	if color == "" {
		color = Ink
	}
	c.Rect(elLayer, x-1.6, y, 3.2, 5, Style{Stroke: color, Width: 0.35, Fill: "#ffffff"})
	c.Line(elLayer, x, y+0.8, x, y+3.6, Style{Stroke: color, Width: 0.3})
	c.Arrow(elLayer, x, y+1, x, y+4.2, 1.2, color)
	c.Line(elLayer, x, y+5, x, y+7, Style{Stroke: EarthG, Width: 0.35})
	SymEarth(c, x, y+7, EarthG)
}

// SymPV لوح شمسي — مستطيل بقطر وسهمين ضوء.
func SymPV(c *Canvas, x, y, w, h float64) {
	c.Rect(elLayer, x-w/2, y-h/2, w, h, Style{Stroke: Ink, Width: 0.35, Fill: "#f4f8ff"})
	c.Line(elLayer, x-w/2, y+h/2, x+w/2, y-h/2, ink(0.25))
	c.Line(elLayer, x+w/2+0.4, y-h/2-2.2, x+w/2-1, y-h/2-0.6, Style{Stroke: Amber, Width: 0.25})
	c.Arrow(elLayer, x+w/2+0.4, y-h/2-2.2, x+w/2-1, y-h/2-0.6, 0.8, Amber)
}

// SymInverter عاكس DC/AC: مربع بقطر، «=» فوگ و«~» جوّه (IEC 60617-06-14-03).
func SymInverter(c *Canvas, x, y, s float64) {
	c.Rect(elLayer, x-s/2, y-s/2, s, s, Style{Stroke: Ink, Width: 0.5, Fill: "#ffffff"})
	c.Line(elLayer, x-s/2, y+s/2, x+s/2, y-s/2, ink(0.35))
	c.Line(elLayer, x-s/2+s*0.12, y-s/2+s*0.2, x-s/2+s*0.38, y-s/2+s*0.2, ink(0.4))
	c.Line(elLayer, x-s/2+s*0.12, y-s/2+s*0.29, x-s/2+s*0.38, y-s/2+s*0.29, Style{Stroke: Ink, Width: 0.4, Dash: "1 0.6"})
	// ~
	sx, sy := x+s*0.1, y+s*0.28
	pts := []Pt{}
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16
		pts = append(pts, Pt{sx + t*s*0.3, sy - math.Sin(t*2*math.Pi)*s*0.05})
	}
	c.Poly(elLayer, pts, false, ink(0.4))
}

// SymBattery بنك بطاريات — خليتين (طويل رفيع / قصير عريض).
func SymBattery(c *Canvas, x, y float64) {
	c.Line(elLayer, x, y-6, x, y-2.2, ink(0.35))
	for i, dy := range []float64{-2.2, 0.8} {
		c.Line(elLayer, x-3.2, y+dy, x+3.2, y+dy, ink(0.35))
		c.Line(elLayer, x-1.6, y+dy+1.2, x+1.6, y+dy+1.2, ink(0.9))
		if i == 0 {
			c.Line(elLayer, x, y+dy+1.2, x, y+0.8, Style{Stroke: Ink, Width: 0.3, Dash: "0.6 0.5"})
		}
	}
	c.Line(elLayer, x, y+2, x, y+6, ink(0.35))
	c.Text(elLayer, x+4.2, y-2.6, "+", TextStyle{Size: 2.4, Bold: true, Color: DCRed})
	c.Text(elLayer, x+4.2, y+3.4, "−", TextStyle{Size: 2.4, Bold: true})
}

// SymSource مصدر بدائرة: «G ~» للمولدة، «~» للوطنية.
func SymSource(c *Canvas, x, y, r float64, letter string) {
	c.Circle(elLayer, x, y, r, Style{Stroke: Ink, Width: 0.45, Fill: "#ffffff"})
	if letter != "" {
		c.Text(elLayer, x, y-0.6, letter, TextStyle{Size: r * 0.8, Bold: true, Anchor: "middle", Middle: true})
	}
	pts := []Pt{}
	yy := y + r*0.45
	if letter == "" {
		yy = y
	}
	for i := 0; i <= 12; i++ {
		t := float64(i) / 12
		pts = append(pts, Pt{x - r*0.45 + t*r*0.9, yy - math.Sin(t*2*math.Pi)*r*0.16})
	}
	c.Poly(elLayer, pts, false, ink(0.35))
}

// SymMeter عداد طاقة (kWh).
func SymMeter(c *Canvas, x, y, r float64) {
	c.Circle(elLayer, x, y, r, Style{Stroke: Ink, Width: 0.4, Fill: "#ffffff"})
	c.Text(elLayer, x, y, "kWh", TextStyle{Size: r * 0.62, Bold: true, Anchor: "middle", Middle: true})
}

// SymATS مفتاح تحويل تلقائي — مدخلين فوگ (A يسار، B يمين) ومخرج تحت.
func SymATS(c *Canvas, x, y, w, h float64, title string) {
	c.Rect(elLayer, x-w/2, y-h/2, w, h, Style{Stroke: Ink, Width: 0.5, Fill: "#fbfcfe"})
	a, b := Pt{x - w*0.25, y - h/2 + 2.6}, Pt{x + w*0.25, y - h/2 + 2.6}
	o := Pt{x, y + h/2 - 2.6}
	c.Circle(elLayer, a.X, a.Y, 0.55, Style{Fill: Ink})
	c.Circle(elLayer, b.X, b.Y, 0.55, Style{Fill: Ink})
	c.Circle(elLayer, o.X, o.Y, 0.55, Style{Fill: Ink})
	c.Line(elLayer, o.X, o.Y, a.X+0.8, a.Y+1.2, ink(0.4))
	c.Line(elLayer, a.X, y-h/2, a.X, a.Y, ink(0.35))
	c.Line(elLayer, b.X, y-h/2, b.X, b.Y, ink(0.35))
	c.Line(elLayer, o.X, o.Y, o.X, y+h/2, ink(0.35))
	c.Text(elLayer, x+w/2-1.2, y+h/2-1.4, title, TextStyle{Size: 1.9, Bold: true, Anchor: "end", Color: Navy})
}

// SymLoadArrow نهاية دائرة خارجة (سهم لتحت).
func SymLoadArrow(c *Canvas, x, y float64) {
	c.Arrow(elLayer, x, y-3, x, y, 1.4, Ink)
}

// ═══ رموز الشبكات والكاميرات — أيقونات مسطّحة ١٤×١٠ ملم متمركزة ═══

const nwLayer = "N-DEVC"

func nwBox(c *Canvas, x, y, w, h float64, fill string) {
	c.Rect(nwLayer, x-w/2, y-h/2, w, h, Style{Stroke: Navy, Width: 0.4, Fill: fill})
}

func dblArrow(c *Canvas, x1, y1, x2, y2 float64, col string) {
	c.Line(nwLayer, x1, y1, x2, y2, Style{Stroke: col, Width: 0.35})
	c.Arrow(nwLayer, x1, y1, x2, y2, 1.1, col)
}

// DeviceIcon يرسم أيقونة جهاز شبكة/أمني بمركز (x,y). s = مقياس (1 = ١٤ ملم عرض).
func DeviceIcon(c *Canvas, typ string, x, y, s float64) {
	w, h := 14*s, 9*s
	switch typ {
	case "cloud", "internet", "isp":
		pts := []Pt{}
		for i := 0; i <= 40; i++ {
			t := float64(i) / 40 * 2 * math.Pi
			r := 1 + 0.18*math.Sin(5*t)
			pts = append(pts, Pt{x + w*0.5*r*math.Cos(t), y + h*0.42*r*math.Sin(t)})
		}
		c.Poly(nwLayer, pts, true, Style{Stroke: Navy, Width: 0.4, Fill: "#eef5ff"})
		c.Text(nwLayer, x, y, "WAN", TextStyle{Size: 2.4 * s, Bold: true, Anchor: "middle", Middle: true, Color: Navy})
	case "ont", "modem":
		nwBox(c, x, y, w, h*0.75, "#f2f6fb")
		for i := 0; i < 3; i++ {
			c.Circle(nwLayer, x-w*0.3+float64(i)*2.2*s, y+h*0.18, 0.45*s, Style{Fill: "#2e7d32"})
		}
		c.Text(nwLayer, x+w*0.18, y-0.4*s, map[bool]string{true: "ONT", false: "MODEM"}[typ == "ont"], TextStyle{Size: 2 * s, Bold: true, Anchor: "middle", Middle: true, Color: Navy})
	case "router", "wifi_router":
		c.Circle(nwLayer, x, y, h*0.55, Style{Stroke: Navy, Width: 0.4, Fill: "#e7f0fd"})
		r := h * 0.42
		for _, a := range []float64{45, 135, 225, 315} {
			rad := a * math.Pi / 180
			dx, dy := math.Cos(rad), math.Sin(rad)
			if a == 45 || a == 225 {
				dblArrow(c, x+dx*r*0.2, y+dy*r*0.2, x+dx*r, y+dy*r, Navy)
			} else {
				dblArrow(c, x+dx*r, y+dy*r, x+dx*r*0.2, y+dy*r*0.2, Navy)
			}
		}
		if typ == "wifi_router" {
			wifiArcs(c, x, y-h*0.55, s)
		}
	case "firewall":
		nwBox(c, x, y, w, h, "#fdecea")
		for i := 1; i < 3; i++ {
			yy := y - h/2 + h*float64(i)/3
			c.Line(nwLayer, x-w/2, yy, x+w/2, yy, Style{Stroke: "#b71c1c", Width: 0.3})
		}
		for row := 0; row < 3; row++ {
			off := 0.0
			if row%2 == 1 {
				off = w / 6
			}
			for k := 1; k < 3; k++ {
				xx := x - w/2 + off + w*float64(k)/3
				if xx < x+w/2-0.5 {
					c.Line(nwLayer, xx, y-h/2+h*float64(row)/3, xx, y-h/2+h*float64(row+1)/3, Style{Stroke: "#b71c1c", Width: 0.3})
				}
			}
		}
	case "core_switch", "switch", "poe_switch":
		fill := "#e7f0fd"
		if typ == "core_switch" {
			fill = "#dbe7fb"
		}
		nwBox(c, x, y, w, h*0.7, fill)
		dblArrow(c, x-w*0.36, y-h*0.12, x+w*0.36, y-h*0.12, Navy)
		dblArrow(c, x+w*0.36, y+h*0.12, x-w*0.36, y+h*0.12, Navy)
		if typ == "poe_switch" {
			c.Rect(nwLayer, x+w/2-4.6*s, y-h*0.35-3*s, 4.6*s, 2.8*s, Style{Fill: Amber})
			c.Text(nwLayer, x+w/2-2.3*s, y-h*0.35-1.6*s, "PoE", TextStyle{Size: 1.6 * s, Bold: true, Anchor: "middle", Middle: true, Color: "#ffffff"})
		}
		if typ == "core_switch" {
			c.Rect(nwLayer, x-w/2-0.8*s, y-h*0.35-0.8*s, w+1.6*s, h*0.7+1.6*s, Style{Stroke: Navy, Width: 0.25})
		}
	case "ap", "access_point":
		c.Circle(nwLayer, x, y+h*0.18, h*0.3, Style{Stroke: Navy, Width: 0.4, Fill: "#efe7fb"})
		c.Circle(nwLayer, x, y+h*0.18, 0.7*s, Style{Fill: WiFiPu})
		wifiArcs(c, x, y-h*0.05, s)
	case "camera", "bullet":
		c.Poly(nwLayer, []Pt{{x - w*0.42, y - h*0.22}, {x + w*0.22, y - h*0.22}, {x + w*0.36, y - h*0.05}, {x + w*0.36, y + h*0.12}, {x - w*0.42, y + h*0.12}}, true, Style{Stroke: Ink, Width: 0.4, Fill: "#f1f1f1"})
		c.Circle(nwLayer, x+w*0.36, y+h*0.03, h*0.1, Style{Fill: Ink})
		c.Line(nwLayer, x-w*0.1, y+h*0.12, x-w*0.1, y+h*0.36, ink(0.4))
		c.Line(nwLayer, x-w*0.26, y+h*0.36, x+w*0.06, y+h*0.36, ink(0.5))
	case "dome", "ptz":
		c.Line(nwLayer, x-w*0.36, y-h*0.18, x+w*0.36, y-h*0.18, ink(0.6))
		c.Arc(nwLayer, x, y-h*0.18, h*0.36, 0, 180, Style{Stroke: Ink, Width: 0.4, Fill: "#f1f1f1"})
		c.Circle(nwLayer, x, y+h*0.02, h*0.09, Style{Fill: Ink})
		if typ == "ptz" {
			c.Text(nwLayer, x, y+h*0.42, "PTZ", TextStyle{Size: 1.6 * s, Bold: true, Anchor: "middle", Color: Navy})
		}
	case "nvr", "dvr":
		nwBox(c, x, y, w, h*0.6, "#f2f2f2")
		for i := 0; i < 4; i++ {
			c.Rect(nwLayer, x-w*0.42+float64(i)*2.6*s, y-h*0.18, 2.1*s, h*0.36, Style{Stroke: Gray, Width: 0.2, Fill: "#ffffff"})
		}
		c.Text(nwLayer, x+w*0.24, y, "NVR", TextStyle{Size: 2 * s, Bold: true, Anchor: "middle", Middle: true})
	case "server":
		c.Rect(nwLayer, x-w*0.22, y-h*0.5, w*0.44, h, Style{Stroke: Navy, Width: 0.4, Fill: "#eceff3"})
		for i := 0; i < 3; i++ {
			yy := y - h*0.32 + float64(i)*h*0.22
			c.Line(nwLayer, x-w*0.15, yy, x+w*0.15, yy, ink(0.3))
		}
		c.Circle(nwLayer, x+w*0.12, y+h*0.32, 0.5*s, Style{Fill: "#2e7d32"})
	case "pc", "workstation", "laptop":
		c.Rect(nwLayer, x-w*0.36, y-h*0.45, w*0.72, h*0.6, Style{Stroke: Ink, Width: 0.4, Fill: "#e3f2fd"})
		c.Line(nwLayer, x, y+h*0.15, x, y+h*0.32, ink(0.5))
		c.Line(nwLayer, x-w*0.18, y+h*0.34, x+w*0.18, y+h*0.34, ink(0.6))
	case "printer":
		c.Rect(nwLayer, x-w*0.34, y-h*0.15, w*0.68, h*0.4, Style{Stroke: Ink, Width: 0.4, Fill: "#eeeeee"})
		c.Rect(nwLayer, x-w*0.22, y-h*0.42, w*0.44, h*0.27, Style{Stroke: Ink, Width: 0.3, Fill: "#ffffff"})
		c.Rect(nwLayer, x-w*0.22, y+h*0.25, w*0.44, h*0.15, Style{Stroke: Ink, Width: 0.3, Fill: "#ffffff"})
	case "phone", "ip_phone":
		c.Rect(nwLayer, x-w*0.3, y-h*0.25, w*0.6, h*0.55, Style{Stroke: Ink, Width: 0.4, Fill: "#eeeeee"})
		c.Rect(nwLayer, x-w*0.34, y-h*0.42, w*0.68, h*0.18, Style{Stroke: Ink, Width: 0.4, Fill: "#d7d7d7"})
		for i := 0; i < 3; i++ {
			for j := 0; j < 2; j++ {
				c.Circle(nwLayer, x-w*0.12+float64(i)*w*0.12, y-h*0.02+float64(j)*h*0.18, 0.35*s, Style{Fill: Ink})
			}
		}
	case "tv", "display":
		c.Rect(nwLayer, x-w*0.42, y-h*0.42, w*0.84, h*0.66, Style{Stroke: Ink, Width: 0.5, Fill: "#263238"})
		c.Line(nwLayer, x-w*0.12, y+h*0.38, x+w*0.12, y+h*0.38, ink(0.6))
	case "ups":
		nwBox(c, x, y, w*0.6, h, "#fff8e1")
		c.Poly(nwLayer, []Pt{{x + 0.8*s, y - h*0.32}, {x - 1.6*s, y + 0.4*s}, {x + 0.4*s, y + 0.4*s}, {x - 0.8*s, y + h*0.32}, {x + 1.8*s, y - 0.8*s}, {x - 0.2*s, y - 0.8*s}}, true, Style{Fill: Amber, Solid: true})
	case "patch", "patch_panel":
		nwBox(c, x, y, w, h*0.4, "#f5f5f5")
		for i := 0; i < 8; i++ {
			c.Rect(nwLayer, x-w*0.44+float64(i)*w*0.11, y-h*0.08, w*0.07, h*0.16, Style{Fill: Ink})
		}
	case "controller", "access_control", "reader":
		nwBox(c, x, y, w*0.5, h, "#e8f5e9")
		c.Rect(nwLayer, x-w*0.15, y-h*0.32, w*0.3, h*0.2, Style{Fill: "#2e7d32"})
		for i := 0; i < 3; i++ {
			c.Circle(nwLayer, x, y+float64(i)*h*0.16-0.02, 0.4*s, Style{Fill: Ink})
		}
	case "rack":
		c.Rect(nwLayer, x-w*0.3, y-h*0.5, w*0.6, h, Style{Stroke: Ink, Width: 0.5, Fill: "#37474f"})
		for i := 0; i < 4; i++ {
			c.Line(nwLayer, x-w*0.22, y-h*0.32+float64(i)*h*0.2, x+w*0.22, y-h*0.32+float64(i)*h*0.2, Style{Stroke: "#b0bec5", Width: 0.4})
		}
	default:
		nwBox(c, x, y, w, h*0.7, "#f2f2f2")
	}
}

func wifiArcs(c *Canvas, x, y, s float64) {
	for i, r := range []float64{1.6, 2.9, 4.2} {
		c.Arc(nwLayer, x, y, r*s, 225, 315, Style{Stroke: WiFiPu, Width: 0.35 + float64(i)*0.02, Round: true})
	}
}
