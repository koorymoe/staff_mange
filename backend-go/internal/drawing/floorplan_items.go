package drawing

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ الأثاث حسب نوع الغرفة، والأجهزة (كاميرات، أكسس بوينت، داتا) فوگ المخطط ═══

// frame إطار محلي لجدار: u على طول الجدار، v لجوّه الغرفة (أمتار).
type frame struct {
	o      Pt // أصل (أمتار)
	ux, uy float64
	vx, vy float64
	L, Dp  float64 // طول الجدار، عمق الغرفة
}

func wallFrame(r Room, side string) frame {
	switch side {
	case "S":
		return frame{Pt{r.X + r.W, r.Y + r.D}, -1, 0, 0, -1, r.W, r.D}
	case "W":
		return frame{Pt{r.X, r.Y + r.D}, 0, -1, 1, 0, r.D, r.W}
	case "E":
		return frame{Pt{r.X + r.W, r.Y}, 0, 1, -1, 0, r.D, r.W}
	}
	return frame{Pt{r.X, r.Y}, 1, 0, 0, 1, r.W, r.D}
}

func (f frame) at(u, v float64) Pt {
	return Pt{f.o.X + f.ux*u + f.vx*v, f.o.Y + f.uy*u + f.vy*v}
}

type furn struct {
	c    *Canvas
	m    mapper
	f    frame
	busy *[]box
}

func (z furn) mark(pts []Pt) {
	if z.busy == nil {
		return
	}
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range pts {
		b.x0, b.y0 = math.Min(b.x0, p.X), math.Min(b.y0, p.Y)
		b.x1, b.y1 = math.Max(b.x1, p.X), math.Max(b.y1, p.Y)
	}
	*z.busy = append(*z.busy, b)
}

var furnSt = Style{Stroke: "#5f6b78", Width: 0.2, Fill: "#ffffff"}
var furnThin = Style{Stroke: "#8a949e", Width: 0.15}

func (z furn) rect(u, v, du, dv float64, st Style) {
	pts := []Pt{z.f.at(u, v), z.f.at(u+du, v), z.f.at(u+du, v+dv), z.f.at(u, v+dv)}
	z.mark(pts)
	for i := range pts {
		pts[i] = z.m.P(pts[i].X, pts[i].Y)
	}
	z.c.Poly("A-FURN", pts, true, st)
}

func (z furn) line(u1, v1, u2, v2 float64, st Style) {
	a, b := z.f.at(u1, v1), z.f.at(u2, v2)
	pa, pb := z.m.P(a.X, a.Y), z.m.P(b.X, b.Y)
	z.c.Line("A-FURN", pa.X, pa.Y, pb.X, pb.Y, st)
}

func (z furn) circle(u, v, r float64, st Style) {
	a := z.f.at(u, v)
	z.mark([]Pt{{a.X - r, a.Y - r}, {a.X + r, a.Y + r}})
	p := z.m.P(a.X, a.Y)
	z.c.Circle("A-FURN", p.X, p.Y, z.m.L(r), st)
}

func (z furn) text(u, v float64, s string, size float64) {
	a := z.f.at(u, v)
	p := z.m.P(a.X, a.Y)
	z.c.Text("A-FURN", p.X, p.Y, s, TextStyle{Size: size, Anchor: "middle", Middle: true, Color: "#8a949e"})
}

// قطع الأثاث (u = بداية على طول الجدار، v = بعد عن الجدار)
func (z furn) bed(u, v, w, l float64, hospital bool) {
	z.rect(u, v, w, l, furnSt)
	z.rect(u+0.08, v+0.06, w-0.16, 0.38, furnThin) // مخدة
	if w > 1.2 {
		z.line(u+w/2, v+0.06, u+w/2, v+0.44, furnThin)
	}
	z.line(u, v+l*0.45, u+w, v+l*0.62, furnThin) // الشرشف
	if hospital {
		z.rect(u-0.25, v+0.05, 0.25, 0.35, furnThin) // جهاز
		z.rect(u-0.15, v-0.05, w+0.3, l+0.25, Style{Stroke: "#9aa5b1", Width: 0.12, Dash: "0.8 0.6"})
	}
}

func (z furn) chair(u, v float64) {
	z.rect(u, v, 0.45, 0.45, furnSt)
	z.line(u, v+0.08, u+0.45, v+0.08, furnThin)
}

func (z furn) wc(u, v float64) {
	z.rect(u, v, 0.45, 0.2, furnSt)
	z.circle(u+0.225, v+0.45, 0.22, furnSt)
}

func (z furn) basin(u, v float64) {
	z.rect(u, v, 0.55, 0.45, furnSt)
	z.circle(u+0.275, v+0.24, 0.15, furnThin)
}

func (z furn) shower(u, v, s float64) {
	z.rect(u, v, s, s, furnSt)
	z.line(u, v, u+s, v+s, furnThin)
	z.line(u+s, v, u, v+s, furnThin)
	z.circle(u+s/2, v+s/2, 0.05, furnThin)
}

func (z furn) desk(u, v, w, d float64) {
	z.rect(u, v, w, d, furnSt)
	z.circle(u+w/2, v+d+0.35, 0.25, furnSt)
}

func (z furn) table(u, v, w, d float64, chairs bool) {
	z.rect(u, v, w, d, furnSt)
	if !chairs {
		return
	}
	n := int((w - 0.2) / 0.65)
	if n < 1 {
		n = 1
	}
	step := w / float64(n)
	for i := 0; i < n; i++ {
		cu := u + step*(float64(i)+0.5) - 0.225
		z.chair(cu, v-0.55)
		z.rect(cu, v+d+0.1, 0.45, 0.45, furnSt)
		z.line(cu, v+d+0.47, cu+0.45, v+d+0.47, furnThin)
	}
	if d > 0.8 {
		z.rect(u-0.55, v+d/2-0.225, 0.45, 0.45, furnSt)
		z.rect(u+w+0.1, v+d/2-0.225, 0.45, 0.45, furnSt)
	}
}

func (z furn) counter(u, v, w, d float64, label string) {
	z.rect(u, v, w, d, furnSt)
	if label != "" && w > 0.9 {
		z.text(u+w/2, v+d/2, label, 1.3)
	}
}

func doorSides(p *planCalc, r Room) map[string]bool {
	out := map[string]bool{}
	for side, s := range sides(r) {
		for _, o := range p.opens {
			if !o.door || o.horiz != s.horiz || math.Abs(o.pos-s.pos) > eps {
				continue
			}
			if o.a < s.b-eps && o.b > s.a+eps {
				out[side] = true
			}
		}
	}
	return out
}

// bestWall أطول جدار بلا باب (ويفضّل المقابل للباب).
func bestWall(p *planCalc, r Room, wantLong bool) string {
	ds := doorSides(p, r)
	best, score := "N", -1e9
	for _, side := range []string{"N", "E", "S", "W"} {
		f := wallFrame(r, side)
		s := 0.0
		if ds[side] {
			s -= 100
		}
		if ds[opposite[side]] {
			s += 10
		}
		if wantLong {
			s += f.L
		} else {
			s += f.Dp
		}
		if s > score {
			best, score = side, s
		}
	}
	return best
}

func furniture(c *Canvas, m mapper, r Room, t string, p *planCalc) []box {
	busy := []box{}
	if r.W < 1 || r.D < 1 {
		return busy
	}
	side := bestWall(p, r, true)
	z := furn{c, m, wallFrame(r, side), &busy}
	furnish(c, m, r, t, p, z, side)
	if t == "stairs" {
		busy = append(busy, box{r.X, r.Y, r.X + r.W, r.Y + r.D})
	}
	return busy
}

func furnish(c *Canvas, m mapper, r Room, t string, p *planCalc, z furn, side string) {
	L, Dp := z.f.L, z.f.Dp
	area := r.W * r.D
	switch t {
	case "bedroom", "master", "guest":
		bw := 1.6
		if t == "master" {
			bw = 1.8
		}
		if L < 3 {
			bw = 1.0
		}
		if Dp < 2.6 {
			return
		}
		u := (L - bw) / 2
		z.bed(u, 0.08, bw, 2.0, false)
		if u > 0.6 {
			z.rect(u-0.5, 0.08, 0.45, 0.4, furnSt)
			z.rect(u+bw+0.05, 0.08, 0.45, 0.4, furnSt)
		}
		if Dp > 3.4 {
			ww := math.Min(L-0.6, 2.4)
			z.rect((L-ww)/2, Dp-0.68, ww, 0.6, furnSt) // دولاب
			z.line((L-ww)/2, Dp-0.38, (L+ww)/2, Dp-0.38, furnThin)
		}
	case "living", "majlis", "waiting":
		if t == "majlis" || (t == "living" && strings.Contains(r.NameAr, "مضيف")) {
			// مضيف عراقي: گعدة على ثلاث جدران
			z.rect(0.08, 0.08, L-0.16, 0.7, furnSt)
			if Dp > 2.5 {
				z.rect(0.08, 0.78, 0.7, Dp-1.8, furnSt)
				z.rect(L-0.78, 0.78, 0.7, Dp-1.8, furnSt)
			}
			if L > 3 && Dp > 3 {
				z.rect(L/2-0.9, Dp/2-0.3, 1.8, 0.6, furnThin)
			}
			return
		}
		if t == "waiting" {
			n := int((L - 0.4) / 0.55)
			for i := 0; i < n && i < 14; i++ {
				z.chair(0.2+float64(i)*0.55, 0.1)
			}
			if Dp > 3.5 {
				for i := 0; i < n && i < 14; i++ {
					z.chair(0.2+float64(i)*0.55, Dp/2)
				}
			}
			return
		}
		sl := math.Min(L-0.8, 3.2)
		if sl < 1.4 || Dp < 2.6 {
			return
		}
		z.rect((L-sl)/2, 0.1, sl, 0.85, furnSt)
		z.line((L-sl)/2+0.15, 0.3, (L+sl)/2-0.15, 0.3, furnThin)
		z.rect((L-sl)/2-0.95, 0.1, 0.85, 0.85, furnSt)
		z.rect(L/2-0.6, 1.4, 1.2, 0.6, furnThin)
		if Dp > 4 {
			z.rect(L/2-0.9, Dp-0.5, 1.8, 0.4, furnSt) // طاولة التلفزيون
			z.text(L/2, Dp-0.3, "TV", 1.3)
		}
	case "dining":
		w := math.Min(L-1.6, 2.2)
		if w < 1 || Dp < 2.4 {
			return
		}
		z.table((L-w)/2, Dp/2-0.45, w, 0.9, true)
	case "kitchen", "pantry":
		z.counter(0.05, 0.05, L-0.1, 0.6, "")
		z.rect(L*0.3, 0.12, 0.8, 0.45, furnThin) // مغسلة
		z.line(L*0.3+0.4, 0.12, L*0.3+0.4, 0.57, furnThin)
		if L > 2.6 {
			sx := L*0.62 - 0.3
			z.rect(sx, 0.08, 0.6, 0.52, furnThin) // طباخ
			for _, d := range [][2]float64{{0.15, 0.18}, {0.45, 0.18}, {0.15, 0.42}, {0.45, 0.42}} {
				z.circle(sx+d[0], 0.08+d[1], 0.09, furnThin)
			}
		}
		if Dp > 2.4 {
			z.counter(0.05, 0.65, 0.6, math.Min(Dp-1.3, 2.4), "")
			z.rect(L-0.8, 0.65, 0.75, 0.75, furnSt) // ثلاجة
			z.text(L-0.42, 1.02, "REF", 1.1)
		}
		if t == "kitchen" && area > 14 && Dp > 3.6 {
			z.rect(L/2-0.8, Dp/2+0.2, 1.6, 0.8, furnSt) // جزيرة
		}
	case "bath":
		z.wc(0.15, 0.05)
		if L > 1.6 {
			z.basin(0.85, 0.05)
		}
		if L*Dp > 5.5 && Dp > 2.2 {
			z.rect(L-0.8, Dp-1.75, 0.75, 1.7, furnSt) // بانيو
			z.rect(L-0.72, Dp-1.67, 0.59, 1.54, furnThin)
		} else if L > 1.9 || Dp > 2.1 {
			s := math.Min(0.9, math.Min(L, Dp)-0.2)
			z.shower(L-s-0.05, Dp-s-0.05, s)
		}
	case "wc", "toilet":
		z.wc(0.15, 0.05)
		if L > 1.3 {
			z.basin(L-0.6, 0.05)
		}
	case "laundry":
		z.rect(0.1, 0.05, 0.6, 0.6, furnSt)
		z.circle(0.4, 0.35, 0.22, furnThin)
		if L > 1.5 {
			z.rect(0.8, 0.05, 0.6, 0.6, furnSt)
			z.circle(1.1, 0.35, 0.22, furnThin)
		}
	case "office", "clinic", "exam", "nurse":
		if t == "nurse" {
			z.counter(0.3, Dp*0.35, L-0.6, 0.6, "NURSE STN")
			return
		}
		dw := math.Min(1.6, L-0.6)
		if dw < 0.9 {
			return
		}
		z.desk((L-dw)/2, 0.35, dw, 0.75)
		if Dp > 3 {
			z.chair(L/2-0.6, 1.9)
			z.chair(L/2+0.15, 1.9)
		}
		if t == "clinic" || t == "exam" {
			side2 := opposite[side]
			z2 := furn{c, m, wallFrame(r, side2), z.busy}
			if z2.f.L > 2.4 {
				z2.rect(0.15, 0.1, 1.9, 0.7, furnSt) // سرير فحص
				z2.rect(0.15, 0.1, 0.45, 0.7, furnThin)
			}
			z.basin(L-0.7, 0.05)
		} else {
			z.rect(0.1, 0.05, 0.45, math.Min(1.6, Dp-0.4), furnSt) // ملفات
		}
	case "open_office", "classroom":
		cols := int((L - 0.6) / 1.5)
		rows := int((Dp - 0.6) / 1.9)
		if t == "classroom" {
			rows = int((Dp - 1.8) / 1.1)
			cols = int((L - 0.6) / 1.3)
		}
		if cols < 1 || rows < 1 {
			return
		}
		for i := 0; i < cols && i < 20; i++ {
			for j := 0; j < rows && j < 12; j++ {
				if t == "classroom" {
					z.desk(0.4+float64(i)*1.3, 1.5+float64(j)*1.1, 1.1, 0.45)
					continue
				}
				z.desk(0.4+float64(i)*1.5, 0.4+float64(j)*1.9, 1.3, 0.7)
			}
		}
		if t == "classroom" {
			z.rect(L/2-1.2, 0.02, 2.4, 0.08, Style{Stroke: Ink, Width: 0.2, Fill: Ink}) // سبورة
			z.desk(0.4, 0.4, 1.2, 0.6)
		}
	case "meeting":
		w := math.Min(L-2, 4.8)
		d := math.Min(Dp-2.2, 1.2)
		if w < 1.2 || d < 0.7 {
			return
		}
		z.table((L-w)/2, (Dp-d)/2, w, d, true)
		z.rect(L/2-0.9, 0.02, 1.8, 0.08, Style{Stroke: Ink, Width: 0.2, Fill: Ink}) // شاشة
	case "reception", "lobby":
		cw := math.Min(L*0.5, 3)
		if cw < 1.2 || Dp < 2.5 {
			return
		}
		z.counter((L-cw)/2, 0.9, cw, 0.6, "RECEPTION")
		z.circle(L/2, 0.5, 0.22, furnSt)
		if Dp > 4.5 {
			n := int((L - 1) / 0.55)
			for i := 0; i < n && i < 10; i++ {
				z.chair(0.5+float64(i)*0.55, Dp-0.6)
			}
		}
	case "ward", "icu":
		bw, pitch := 0.95, 2.6
		if t == "icu" {
			bw, pitch = 1.0, 3.6
		}
		n := int((L - 0.3) / pitch)
		if n < 1 || Dp < 2.6 {
			return
		}
		pad := (L - float64(n)*pitch) / 2
		for i := 0; i < n && i < 16; i++ {
			z.bed(pad+float64(i)*pitch+(pitch-bw)/2, 0.15, bw, 2.1, true)
		}
	case "or":
		z.rect(r.W/2-0.3, 0, 0, 0, furnThin)
		cu, cv := L/2, Dp/2
		z.rect(cu-0.3, cv-1.0, 0.6, 2.0, furnSt)
		z.circle(cu, cv-0.2, 0.9, Style{Stroke: "#8a949e", Width: 0.15, Dash: "0.6 0.4"})
		z.rect(cu-1.5, cv-0.3, 0.6, 0.6, furnSt)
		z.rect(cu+0.9, cv-0.3, 0.6, 0.6, furnSt)
		z.text(cu, cv+1.25, "OR TABLE", 1.2)
	case "lab", "pharmacy", "store", "storage":
		d := 0.75
		if t != "lab" {
			d = 0.45
		}
		z.rect(0.05, 0.05, L-0.1, d, furnSt)
		if Dp > 2.2 {
			z.rect(0.05, Dp-d-0.05, L-0.1, d, furnSt)
		}
		if t != "lab" {
			for u := 0.4; u < L-0.2; u += 0.4 {
				z.line(u, 0.05, u, 0.05+d, furnThin)
			}
		}
	case "server", "it", "electrical":
		n := int((L - 0.8) / 0.65)
		if n < 1 {
			n = 1
		}
		for i := 0; i < n && i < 6; i++ {
			z.rect(0.4+float64(i)*0.65, 0.3, 0.6, 1.0, Style{Stroke: Ink, Width: 0.25, Fill: "#e3e8ef"})
			z.line(0.4+float64(i)*0.65, 0.3, 0.4+float64(i)*0.65+0.6, 1.3, furnThin)
		}
	case "stairs":
		n := int(math.Max(L, Dp) / 0.28)
		if r.W >= r.D {
			for i := 1; i < n; i++ {
				x := r.X + float64(i)*r.W/float64(n)
				a, b := m.P(x, r.Y), m.P(x, r.Y+r.D)
				c.Line("A-FURN", a.X, a.Y, b.X, b.Y, furnThin)
			}
			a, b := m.P(r.X+0.3, r.Y+r.D/2), m.P(r.X+r.W-0.3, r.Y+r.D/2)
			c.Line("A-FURN", a.X, a.Y, b.X, b.Y, Style{Stroke: Ink, Width: 0.25})
			c.Arrow("A-FURN", a.X, a.Y, b.X, b.Y, 1.6, Ink)
			c.Text("A-FURN", a.X+1, a.Y-1, "UP", TextStyle{Size: 1.6, Bold: true})
		} else {
			for i := 1; i < n; i++ {
				y := r.Y + float64(i)*r.D/float64(n)
				a, b := m.P(r.X, y), m.P(r.X+r.W, y)
				c.Line("A-FURN", a.X, a.Y, b.X, b.Y, furnThin)
			}
			a, b := m.P(r.X+r.W/2, r.Y+r.D-0.3), m.P(r.X+r.W/2, r.Y+0.3)
			c.Line("A-FURN", a.X, a.Y, b.X, b.Y, Style{Stroke: Ink, Width: 0.25})
			c.Arrow("A-FURN", a.X, a.Y, b.X, b.Y, 1.6, Ink)
			c.Text("A-FURN", a.X+1, a.Y-1, "UP", TextStyle{Size: 1.6, Bold: true})
		}
	case "garage":
		if L < 2.6 || Dp < 4.8 {
			return
		}
		z2 := furn{c, m, wallFrame(r, bestWall(p, r, false)), z.busy}
		u := (z2.f.L - 1.85) / 2
		z2.rect(u, 0.4, 1.85, 4.6, furnSt)
		z2.rect(u+0.15, 1.5, 1.55, 1.2, furnThin)
		z2.rect(u+0.15, 3.3, 1.55, 0.9, furnThin)
	case "prayer":
		z.rect(L/2-0.5, 0, 1.0, 0.25, furnThin) // محراب
	}
}

// ── الأجهزة ──

func camGlyph(c *Canvas, x, y, ang, s float64) {
	a := ang * math.Pi / 180
	ca, sa := math.Cos(a), math.Sin(a)
	rot := func(u, v float64) Pt { return Pt{x + (u*ca-v*sa)*s, y + (u*sa+v*ca)*s} }
	body := []Pt{rot(-1.4, -0.8), rot(1.2, -0.8), rot(1.2, 0.8), rot(-1.4, 0.8)}
	lens := []Pt{rot(1.2, -0.55), rot(2.0, -0.9), rot(2.0, 0.9), rot(1.2, 0.55)}
	c.Poly("T-CCTV", body, true, Style{Stroke: "#b71c1c", Width: 0.25, Fill: "#ffffff"})
	c.Poly("T-CCTV", lens, true, Style{Stroke: "#b71c1c", Width: 0.25, Fill: "#e53935", Solid: true})
}

func domeGlyph(c *Canvas, x, y, s float64, ptz bool) {
	c.Circle("T-CCTV", x, y, 1.7*s, Style{Stroke: "#b71c1c", Width: 0.25, Fill: "#ffffff"})
	c.Circle("T-CCTV", x, y, 0.75*s, Style{Fill: "#e53935", Solid: true})
	if ptz {
		c.Circle("T-CCTV", x, y, 2.3*s, Style{Stroke: "#b71c1c", Width: 0.2, Dash: "0.6 0.4"})
	}
}

func apGlyph(c *Canvas, x, y, s float64) {
	c.Circle("T-WIFI", x, y, 1.9*s, Style{Stroke: WiFiPu, Width: 0.3, Fill: "#ffffff"})
	c.Text("T-WIFI", x, y, "AP", TextStyle{Size: 1.45 * s, Bold: true, Anchor: "middle", Middle: true, Color: WiFiPu})
}

func dataGlyph(c *Canvas, x, y, s float64, l string) {
	c.Poly("T-DATA", []Pt{{x, y - 1.8*s}, {x + 1.8*s, y + 1.3*s}, {x - 1.8*s, y + 1.3*s}}, true, Style{Stroke: DataBl, Width: 0.28, Fill: "#ffffff"})
	c.Text("T-DATA", x, y+0.35*s, l, TextStyle{Size: 1.25 * s, Bold: true, Anchor: "middle", Middle: true, Color: DataBl})
}

func rackGlyph(c *Canvas, x, y, s float64) {
	c.Rect("T-DATA", x-1.9*s, y-1.4*s, 3.8*s, 2.8*s, Style{Stroke: Navy, Width: 0.3, Fill: Navy, Solid: true})
	c.Text("T-DATA", x, y, "RK", TextStyle{Size: 1.4 * s, Bold: true, Anchor: "middle", Middle: true, Color: "#ffffff"})
}

func boxGlyph(c *Canvas, x, y, s float64, l, col, layer string) {
	c.Rect(layer, x-1.6*s, y-1.2*s, 3.2*s, 2.4*s, Style{Stroke: col, Width: 0.28, Fill: "#ffffff"})
	c.Text(layer, x, y, l, TextStyle{Size: 1.2 * s, Bold: true, Anchor: "middle", Middle: true, Color: col})
}

// clipRect قص مضلع بمستطيل (Sutherland–Hodgman).
func clipRect(pts []Pt, x0, y0, x1, y1 float64) []Pt {
	type edge struct {
		in  func(Pt) bool
		cut func(a, b Pt) Pt
	}
	ix := func(a, b Pt, x float64) Pt { t := (x - a.X) / (b.X - a.X); return Pt{x, a.Y + t*(b.Y-a.Y)} }
	iy := func(a, b Pt, y float64) Pt { t := (y - a.Y) / (b.Y - a.Y); return Pt{a.X + t*(b.X-a.X), y} }
	edges := []edge{
		{func(p Pt) bool { return p.X >= x0 }, func(a, b Pt) Pt { return ix(a, b, x0) }},
		{func(p Pt) bool { return p.X <= x1 }, func(a, b Pt) Pt { return ix(a, b, x1) }},
		{func(p Pt) bool { return p.Y >= y0 }, func(a, b Pt) Pt { return iy(a, b, y0) }},
		{func(p Pt) bool { return p.Y <= y1 }, func(a, b Pt) Pt { return iy(a, b, y1) }},
	}
	out := pts
	for _, e := range edges {
		if len(out) == 0 {
			break
		}
		in := out
		out = nil
		prev := in[len(in)-1]
		for _, cur := range in {
			if e.in(cur) {
				if !e.in(prev) {
					out = append(out, e.cut(prev, cur))
				}
				out = append(out, cur)
			} else if e.in(prev) {
				out = append(out, e.cut(prev, cur))
			}
			prev = cur
		}
	}
	return out
}

// hPixels بكسلات العرض حسب دقة الكاميرا.
func hPixels(res string) (float64, string) {
	r := strings.ToUpper(strings.ReplaceAll(res, " ", ""))
	switch {
	case strings.HasPrefix(r, "2"), strings.Contains(r, "1080"):
		return 1920, "2MP"
	case strings.HasPrefix(r, "3"):
		return 2304, "3MP"
	case strings.HasPrefix(r, "5"):
		return 2880, "5MP"
	case strings.HasPrefix(r, "6"):
		return 3072, "6MP"
	case strings.HasPrefix(r, "8"), strings.Contains(r, "4K"):
		return 3840, "8MP"
	case strings.HasPrefix(r, "12"):
		return 4000, "12MP"
	}
	return 2560, "4MP"
}

// DORI مسافة كثافة البكسل (IEC 62676-4): d = px / (2·D·tan(fov/2)).
func doriDist(px, fov, density float64) float64 {
	if fov >= 180 {
		fov = 180
	}
	return px / (2 * density * math.Tan(fov*math.Pi/360))
}

func roomAt(p *planCalc, x, y float64) int {
	for i, r := range p.rooms {
		if x >= r.X-eps && x <= r.X+r.W+eps && y >= r.Y-eps && y <= r.Y+r.D+eps {
			return i
		}
	}
	return -1
}

type devInfo struct {
	id, kind, room string
	cable, poe     float64
}

var devPrefix = map[string]string{"camera": "CAM", "dome": "CAM", "ptz": "PTZ", "fisheye": "CAM", "ap": "AP", "data": "D", "tv": "TV", "rack": "RK", "reader": "AC", "smoke": "SD", "nvr": "RK", "switch": "RK"}

func devType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch t {
	case "bullet", "cam", "cctv", "ip_camera", "camera":
		return "camera"
	case "dome", "turret":
		return "dome"
	case "ptz", "speed_dome":
		return "ptz"
	case "fisheye", "panoramic", "360":
		return "fisheye"
	case "ap", "access_point", "wifi", "wap":
		return "ap"
	case "data", "outlet", "lan", "rj45", "data_point":
		return "data"
	case "rack", "cabinet", "nvr", "switch", "dvr":
		return "rack"
	case "reader", "access", "access_control", "fingerprint":
		return "reader"
	case "smoke", "detector", "fire":
		return "smoke"
	case "tv", "display", "screen":
		return "tv"
	}
	return t
}

// devicesLayer يرسم الأجهزة والتغطية والتسليك. يرجّع صفوف الجدول ومجموع الكابل.
// resolveDevices الأجهزة بعد التوحيد: الأنواع، الرك التلقائي، الأسماء (CAM-01)، والغرفة —
// نفسها للمخطط والـDXF والنموذج الثلاثي (IFC/OBJ) حتى الأسماء تتطابق.
func (p *planCalc) resolveDevices(spec PlanSpec) (devs []Device, infos []devInfo, rack, spine int) {
	devs = append([]Device(nil), spec.Devices...)
	for i := range devs {
		devs[i].Type = devType(devs[i].Type)
	}
	// الرك: المعطى، وإلا يتحط تلقائياً بغرفة الشبكة/المخزن
	rack = -1
	for i, d := range devs {
		if d.Type == "rack" {
			rack = i
			break
		}
	}
	needsCable := false
	for _, d := range devs {
		if d.Type != "rack" && d.Type != "smoke" {
			needsCable = true
		}
	}
	if rack < 0 && needsCable {
		pick := -1
		for _, t := range []string{"server", "it", "electrical", "store", "storage", "office", "reception", "lobby", "living", "hall"} {
			for i := range p.rooms {
				if p.types[i] == t && pick < 0 {
					pick = i
				}
			}
		}
		if pick < 0 {
			pick = 0
		}
		r := p.rooms[pick]
		devs = append(devs, Device{Type: "rack", Label: "RK-01", X: r.X + 0.45, Y: r.Y + 0.45})
		rack = len(devs) - 1
		p.warn = append(p.warn, fmt.Sprintf("ما انطى موقع للرك — حطيته بـ«%s». غيّره بجهاز type=rack إذا تريد مكان ثاني.", r.Name))
	}
	// العمود الفقري للتسليك: أكبر ممر
	spine = -1
	for i, r := range p.rooms {
		if p.types[i] == "corridor" || p.types[i] == "hall" || p.types[i] == "lobby" {
			if spine < 0 || r.W*r.D > p.rooms[spine].W*p.rooms[spine].D {
				spine = i
			}
		}
	}
	counters := map[string]int{}
	infos = make([]devInfo, len(devs))
	for i, d := range devs {
		pre := devPrefix[d.Type]
		if pre == "" {
			pre = "X"
		}
		counters[pre]++
		id := fmt.Sprintf("%s-%02d", pre, counters[pre])
		if d.Label != "" && len([]rune(d.Label)) <= 8 {
			id = d.Label
		}
		ri := roomAt(p, d.X, d.Y)
		rn := ""
		if ri >= 0 {
			rn = p.rooms[ri].Name
			if p.rooms[ri].NameAr != "" {
				rn = p.rooms[ri].NameAr
			}
		}
		infos[i] = devInfo{id: id, kind: d.Type, room: rn, poe: d.PoE}
	}
	return devs, infos, rack, spine
}

func devicesLayer(c *Canvas, m mapper, p *planCalc, spec PlanSpec) ([][]string, float64) {
	devs, infos, rack, spine := p.resolveDevices(spec)
	// التسليك أول (تحت الرموز)
	total := 0.0
	if rack >= 0 && !spec.NoCabling {
		R := devs[rack]
		for i, d := range devs {
			if i == rack || d.Type == "smoke" || d.Type == "rack" {
				continue
			}
			var path []Pt
			if spine >= 0 {
				s := p.rooms[spine]
				if s.W >= s.D {
					yb := s.Y + s.D/2
					path = []Pt{{d.X, d.Y}, {d.X, yb}, {R.X, yb}, {R.X, R.Y}}
				} else {
					xb := s.X + s.W/2
					path = []Pt{{d.X, d.Y}, {xb, d.Y}, {xb, R.Y}, {R.X, R.Y}}
				}
			} else {
				path = []Pt{{d.X, d.Y}, {d.X, R.Y}, {R.X, R.Y}}
			}
			l := 0.0
			mp := []Pt{}
			for k := range path {
				if k > 0 {
					l += math.Abs(path[k].X-path[k-1].X) + math.Abs(path[k].Y-path[k-1].Y)
				}
				mp = append(mp, m.P(path[k].X, path[k].Y))
			}
			cl := math.Ceil(l*1.1 + 3)
			infos[i].cable = cl
			total += cl
			if cl > 90 {
				p.warn = append(p.warn, fmt.Sprintf("%s: الكابل %.0f م — يتجاوز ٩٠ م (TIA-568). حط سويج فرعي أقرب أو فايبر.", infos[i].id, cl))
			}
			c.Poly("T-DATA", mp, false, Style{Stroke: DataBl, Width: 0.3, Dash: "1.6 0.8", Opacity: 0.8})
		}
	}
	// التغطية
	for _, d := range devs {
		switch d.Type {
		case "camera", "dome", "ptz", "fisheye":
			coverage(c, m, p, d)
		case "ap":
			// دائرة التغطية (جدران طابوق: ≈ ٩ م) مقصوصة على حدود البناية
			r := d.Range
			if r <= 0 {
				r = 9
			}
			pts := []Pt{}
			for a := 0; a < 360; a += 5 {
				rad := float64(a) * math.Pi / 180
				pts = append(pts, Pt{d.X + r*math.Cos(rad), d.Y + r*math.Sin(rad)})
			}
			pts = clipRect(pts, p.bx0, p.by0, p.bx1, p.by1)
			for i := range pts {
				pts[i] = m.P(pts[i].X, pts[i].Y)
			}
			if len(pts) > 2 {
				c.Poly("T-WIFI", pts, true, Style{Stroke: WiFiPu, Width: 0.18, Dash: "1.2 0.8", Fill: WiFiPu, Opacity: 0.045})
			}
		}
	}
	// الرموز والتسميات
	rows := [][]string{}
	for i, d := range devs {
		q := m.P(d.X, d.Y)
		inf := infos[i]
		poe := d.PoE
		c.BeginBlock(inf.id, "T-DATA", q, nil)
		switch d.Type {
		case "camera":
			camGlyph(c, q.X, q.Y, camDir(p, d)-90, 1)
			if poe == 0 {
				poe = 6.5
			}
		case "dome", "fisheye":
			domeGlyph(c, q.X, q.Y, 1, false)
			if poe == 0 {
				poe = 6.5
			}
		case "ptz":
			domeGlyph(c, q.X, q.Y, 1, true)
			if poe == 0 {
				poe = 30
			}
		case "ap":
			apGlyph(c, q.X, q.Y, 1)
			if poe == 0 {
				poe = 15
			}
		case "data":
			dataGlyph(c, q.X, q.Y, 1, "D")
		case "rack":
			rackGlyph(c, q.X, q.Y, 1)
		case "reader":
			boxGlyph(c, q.X, q.Y, 1, "AC", Amber, "T-DATA")
			if poe == 0 {
				poe = 5
			}
		case "smoke":
			c.Circle("T-DATA", q.X, q.Y, 1.6, Style{Stroke: DCRed, Width: 0.28, Fill: "#ffffff"})
			c.Text("T-DATA", q.X, q.Y, "S", TextStyle{Size: 1.5, Bold: true, Anchor: "middle", Middle: true, Color: DCRed})
		case "tv":
			boxGlyph(c, q.X, q.Y, 1, "TV", Gray, "T-DATA")
		default:
			boxGlyph(c, q.X, q.Y, 1, strings.ToUpper(firstN(d.Type, 2)), Gray, "T-DATA")
		}
		col := map[string]string{"camera": "#b71c1c", "dome": "#b71c1c", "ptz": "#b71c1c", "fisheye": "#b71c1c", "ap": WiFiPu, "rack": Navy}[d.Type]
		if col == "" {
			col = DataBl
		}
		c.Text("A-ANNO", q.X+2.6, q.Y-2.2, inf.id, TextStyle{Size: 1.7, Bold: true, Color: col})
		c.blocks[len(c.blocks)-1].attrs = deviceAttrs(d, inf, poe)
		c.EndBlock()
		kind := map[string]string{"camera": "Bullet", "dome": "Dome", "ptz": "PTZ", "fisheye": "Fisheye 360°", "ap": "Wi-Fi 6 AP", "data": "Cat6 outlet", "rack": "Rack / NVR", "reader": "Access ctrl", "smoke": "Smoke det.", "tv": "Display"}[d.Type]
		if kind == "" {
			kind = d.Type
		}
		if d.Type == "camera" || d.Type == "dome" || d.Type == "ptz" || d.Type == "fisheye" {
			_, rl := hPixels(d.Res)
			kind += " " + rl
		}
		desc := kind
		if inf.room != "" {
			desc += " · " + inf.room
		}
		cab := ""
		if inf.cable > 0 {
			cab = fmt.Sprintf("%.0f", inf.cable)
		}
		pw := ""
		if poe > 0 {
			pw = fmt.Sprintf("%.1f W", poe)
		}
		rows = append(rows, []string{inf.id, desc, cab, pw})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })
	return rows, total
}

// deviceAttrs معلومات الجهاز ببلوك الأوتوكاد (ATTRIB) — تنعدّ بـDATAEXTRACTION.
func deviceAttrs(d Device, inf devInfo, poe float64) [][2]string {
	a := [][2]string{{"ID", inf.id}, {"TYPE", d.Type}}
	if inf.room != "" {
		a = append(a, [2]string{"ROOM", inf.room})
	}
	if d.Res != "" {
		a = append(a, [2]string{"RESOLUTION", d.Res})
	}
	if poe > 0 {
		a = append(a, [2]string{"POE_W", fmt.Sprintf("%.1f", poe)})
	}
	if inf.cable > 0 {
		a = append(a, [2]string{"CABLE_M", fmt.Sprintf("%.0f", inf.cable)})
	}
	return a
}

func firstN(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// camDir اتجاه الكاميرا (درجات من الشمال مع عقارب الساعة). بلا اتجاه: لمركز غرفتها.
func camDir(p *planCalc, d Device) float64 {
	if d.Dir != nil {
		return *d.Dir
	}
	ri := roomAt(p, d.X, d.Y)
	if ri < 0 {
		return 180
	}
	r := p.rooms[ri]
	dx, dy := r.X+r.W/2-d.X, r.Y+r.D/2-d.Y
	if math.Hypot(dx, dy) < 0.1 {
		return 180
	}
	return math.Atan2(dy, dx)*180/math.Pi + 90
}

func coverage(c *Canvas, m mapper, p *planCalc, d Device) {
	fov := d.FOV
	if fov <= 0 {
		fov = map[string]float64{"camera": 90, "dome": 100, "ptz": 360, "fisheye": 360}[d.Type]
	}
	if fov > 360 {
		fov = 360
	}
	px, _ := hPixels(d.Res)
	full := fov >= 359
	dir := camDir(p, d) - 90 // زاوية الشاشة
	// الغرفة: نقطة قدّام الكاميرا شوية
	ri := roomAt(p, d.X, d.Y)
	if !full {
		ax := d.X + 0.4*math.Cos(dir*math.Pi/180)
		ay := d.Y + 0.4*math.Sin(dir*math.Pi/180)
		if k := roomAt(p, ax, ay); k >= 0 {
			ri = k
		}
	}
	var x0, y0, x1, y1 float64
	if ri >= 0 {
		r := p.rooms[ri]
		x0, y0, x1, y1 = r.X, r.Y, r.X+r.W, r.Y+r.D
	} else {
		// برّا البناية (حديقة، شارع): حدود البناية + ٦ م
		x0, y0, x1, y1 = p.bx0-6, p.by0-6, p.bx1+6, p.by1+6
	}
	effFov := fov
	if full {
		effFov = 110 // عدسة الـPTZ عند أوسع زاوية / الفشآي بعد التصحيح تقريباً
		if d.Type == "fisheye" {
			effFov = 180
		}
	}
	maxR := d.Range
	if maxR <= 0 {
		maxR = math.Min(doriDist(px, effFov, 62.5), 40)
	}
	cone := func(rad float64) []Pt {
		pts := []Pt{}
		if !full {
			pts = append(pts, Pt{d.X, d.Y})
		}
		a0, a1 := dir-fov/2, dir+fov/2
		if full {
			a0, a1 = 0, 360
		}
		n := int(math.Max(8, (a1-a0)/4))
		for k := 0; k <= n; k++ {
			a := (a0 + (a1-a0)*float64(k)/float64(n)) * math.Pi / 180
			pts = append(pts, Pt{d.X + rad*math.Cos(a), d.Y + rad*math.Sin(a)})
		}
		pts = clipRect(pts, x0, y0, x1, y1)
		for i := range pts {
			pts[i] = m.P(pts[i].X, pts[i].Y)
		}
		return pts
	}
	bands := []struct {
		density float64
		col     string
		op      float64
	}{{62.5, "#fdd835", 0.14}, {125, "#fb8c00", 0.15}, {250, "#e53935", 0.2}}
	for bi, b := range bands {
		rad := math.Min(doriDist(px, effFov, b.density), maxR)
		pts := cone(rad)
		if len(pts) < 3 {
			continue
		}
		st := Style{Fill: b.col, Opacity: b.op}
		if bi == 0 {
			st.Stroke, st.Width, st.Dash = "#c62828", 0.15, "1 0.6"
		}
		c.Poly("T-CCTV", pts, true, st)
	}
}
