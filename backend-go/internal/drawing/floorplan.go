package drawing

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ 🏠 المخطط المعماري (بيوت، شركات، مستشفيات) + الكاميرات والشبكة عليه ═══
//
// ماتركس يعطي الغرف كمستطيلات بالأمتار (x يمين = شرق، y تحت = جنوب)، والمحرّك:
//   - يحسب الجدران (خارجي ٢٥ سم، داخلي ١٥ سم) ويدمج المشترك ويفتح الأبواب والشبابيك تلقائياً
//     (كل غرفة توصل للمدخل، والباب يفتح لجوّه الغرفة الخاصة)،
//   - يرسم الأثاث حسب نوع الغرفة، وبطاقة الغرفة (الاسم، المساحة، الأبعاد)،
//   - سلاسل أبعاد (جزئية وكلية)، سهم الشمال، مسطرة المقياس، والمقياس يتختار حتى يملي الورقة،
//   - الأجهزة: كاميرات بمخروط تغطية DORI (IEC 62676-4)، أكسس بوينت بدائرة تغطية، نقاط داتا،
//     والرك؛ وتسليك كل جهاز للرك (عبر الممر إذا موجود) بطول محسوب وجدول كابلات.
// ولو ما انطت إحداثيات (مساحة بس)، يرتّبها على ممر بالنص (ترتيب المستشفيات والشركات).

// Room غرفة (أمتار).
type Room struct {
	Name   string  `json:"name"`
	NameAr string  `json:"nameAr,omitempty"`
	Type   string  `json:"type,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	D      float64 `json:"d"`
	Area   float64 `json:"area,omitempty"` // للترتيب التلقائي بس
}

// Door باب يدوي: بين غرفتين، أو على جدار غرفة.
type Door struct {
	Between []string `json:"between,omitempty"`
	Room    string   `json:"room,omitempty"`
	Wall    string   `json:"wall,omitempty"` // N · S · E · W
	At      float64  `json:"at,omitempty"`   // من بداية الجدار (م)
	Width   float64  `json:"width,omitempty"`
}

// Window شباك يدوي.
type Window struct {
	Room  string  `json:"room"`
	Wall  string  `json:"wall"`
	At    float64 `json:"at,omitempty"`
	Width float64 `json:"width,omitempty"`
}

// Device جهاز على المخطط.
type Device struct {
	Type  string   `json:"type"` // camera · dome · ptz · fisheye · ap · data · tv · rack · nvr · switch · reader · smoke
	Label string   `json:"label,omitempty"`
	X     float64  `json:"x"`
	Y     float64  `json:"y"`
	Dir   *float64 `json:"dir,omitempty"`   // درجات من الشمال مع عقارب الساعة (0 فوگ، 90 يمين) — بلا قيمة: لمركز الغرفة
	FOV   float64  `json:"fov,omitempty"`   // زاوية الرؤية
	Range float64  `json:"range,omitempty"` // مدى التغطية (م)
	Res   string   `json:"res,omitempty"`   // 2MP · 4MP · 5MP · 8MP
	PoE   float64  `json:"poe,omitempty"`   // واط
}

// PlanSpec مواصفة المخطط المعماري.
type PlanSpec struct {
	Project     string   `json:"project,omitempty"`
	Title       string   `json:"title,omitempty"`
	TitleAr     string   `json:"titleAr,omitempty"`
	Building    string   `json:"building,omitempty"` // house · villa · office · hospital · clinic · school · shop · warehouse
	Floor       string   `json:"floor,omitempty"`
	Rooms       []Room   `json:"rooms"`
	Doors       []Door   `json:"doors,omitempty"`
	Windows     []Window `json:"windows,omitempty"`
	Entrance    *Door    `json:"entrance,omitempty"`
	Devices     []Device `json:"devices,omitempty"`
	NoCabling   bool     `json:"noCabling,omitempty"`
	NoFurniture bool     `json:"noFurniture,omitempty"`
	DrawingNo   string   `json:"drawingNo,omitempty"`
	Height      float64  `json:"height,omitempty"` // ارتفاع السقف (م) للنموذج الثلاثي — افتراضي ٣
}

const (
	extWall = 0.25
	intWall = 0.15
)

var roomAr = map[string]string{
	"bedroom": "غرفة نوم", "master": "غرفة نوم رئيسية", "living": "صالة", "majlis": "مضيف", "guest": "غرفة ضيوف",
	"dining": "طعام", "kitchen": "مطبخ", "bath": "حمام", "wc": "تواليت", "toilet": "تواليت", "corridor": "ممر", "hall": "هول",
	"stairs": "درج", "store": "مخزن", "storage": "مخزن", "laundry": "غسيل", "garage": "كراج", "balcony": "بالكون",
	"office": "مكتب", "open_office": "مكاتب مفتوحة", "meeting": "اجتماعات", "reception": "استقبال", "lobby": "ردهة",
	"waiting": "انتظار", "server": "غرفة السيرفر", "it": "غرفة الشبكة", "ward": "ردهة مرضى", "icu": "عناية مركزة", "or": "صالة عمليات",
	"clinic": "عيادة", "exam": "فحص", "nurse": "محطة تمريض", "lab": "مختبر", "pharmacy": "صيدلية", "xray": "أشعة",
	"prayer": "مصلى", "classroom": "صف", "shop": "محل", "pantry": "مطبخ صغير", "electrical": "غرفة كهرباء", "yard": "حديقة",
}

var circulation = map[string]bool{"corridor": true, "hall": true, "living": true, "lobby": true, "reception": true, "waiting": true}

func roomType(r Room) string {
	t := strings.ToLower(strings.TrimSpace(r.Type))
	if t != "" {
		return t
	}
	n := strings.ToLower(r.Name + " " + r.NameAr)
	guess := []struct{ k, t string }{
		{"corridor", "corridor"}, {"ممر", "corridor"}, {"master", "master"}, {"bed", "bedroom"}, {"نوم", "bedroom"},
		{"living", "living"}, {"صالة", "living"}, {"majlis", "majlis"}, {"مضيف", "majlis"}, {"dining", "dining"}, {"طعام", "dining"},
		{"kitchen", "kitchen"}, {"مطبخ", "kitchen"}, {"bath", "bath"}, {"حمام", "bath"}, {"wc", "wc"}, {"toilet", "wc"}, {"تواليت", "wc"},
		{"stair", "stairs"}, {"درج", "stairs"}, {"store", "store"}, {"مخزن", "store"}, {"garage", "garage"}, {"كراج", "garage"},
		{"meeting", "meeting"}, {"اجتماع", "meeting"}, {"office", "office"}, {"مكتب", "office"}, {"reception", "reception"}, {"استقبال", "reception"},
		{"waiting", "waiting"}, {"انتظار", "waiting"}, {"server", "server"}, {"سيرفر", "server"}, {"ward", "ward"}, {"ردهة", "ward"},
		{"icu", "icu"}, {"عناية", "icu"}, {"operat", "or"}, {"عمليات", "or"}, {"clinic", "clinic"}, {"عيادة", "clinic"}, {"nurse", "nurse"},
		{"تمريض", "nurse"}, {"lab", "lab"}, {"مختبر", "lab"}, {"hall", "hall"}, {"هول", "hall"}, {"lobby", "lobby"}, {"pharm", "pharmacy"},
		{"صيدل", "pharmacy"}, {"prayer", "prayer"}, {"مصلى", "prayer"}, {"laundry", "laundry"}, {"balcon", "balcony"}, {"class", "classroom"},
	}
	for _, g := range guess {
		if strings.Contains(n, g.k) {
			return g.t
		}
	}
	return "room"
}

// ── هندسة ──

type seg struct {
	horiz bool    // جدار أفقي (y ثابت)
	pos   float64 // y للأفقي، x للعمودي
	a, b  float64 // المدى على الاتجاه الثاني
	ext   bool
	rooms [2]int // -1 = برّا
}

type opening struct {
	horiz  bool
	pos    float64
	a, b   float64
	door   bool
	double bool
	open   bool // فتحة بلا ضلفة
	hinge  float64
	into   int // الغرفة الي يفتح لها (-1 برّا)
	from   int
}

const eps = 0.02

func snap(v float64) float64 { return math.Round(v*20) / 20 }

// sides ترجع جدران الغرفة: N (فوگ) S E W.
func sides(r Room) map[string]seg {
	return map[string]seg{
		"N": {horiz: true, pos: r.Y, a: r.X, b: r.X + r.W},
		"S": {horiz: true, pos: r.Y + r.D, a: r.X, b: r.X + r.W},
		"W": {horiz: false, pos: r.X, a: r.Y, b: r.Y + r.D},
		"E": {horiz: false, pos: r.X + r.W, a: r.Y, b: r.Y + r.D},
	}
}

var opposite = map[string]string{"N": "S", "S": "N", "E": "W", "W": "E"}

type ival struct{ a, b float64 }

func subtract(base ival, cuts []ival) []ival {
	out := []ival{base}
	for _, c := range cuts {
		nxt := []ival{}
		for _, s := range out {
			if c.b <= s.a+eps || c.a >= s.b-eps {
				nxt = append(nxt, s)
				continue
			}
			if c.a > s.a+eps {
				nxt = append(nxt, ival{s.a, c.a})
			}
			if c.b < s.b-eps {
				nxt = append(nxt, ival{c.b, s.b})
			}
		}
		out = nxt
	}
	return out
}

// shared المقطع المشترك بين جدار غرفة i وجدار مقابل بغرفة j.
func shared(ri, rj Room, side string) (ival, bool) {
	si, sj := sides(ri)[side], sides(rj)[opposite[side]]
	if math.Abs(si.pos-sj.pos) > eps {
		return ival{}, false
	}
	a, b := math.Max(si.a, sj.a), math.Min(si.b, sj.b)
	if b-a < 0.3 {
		return ival{}, false
	}
	return ival{a, b}, true
}

type planCalc struct {
	busy               map[int][]box
	bx0, by0, bx1, by1 float64 // حدود البناية (أمتار)
	spec               PlanSpec
	rooms              []Room
	types              []string
	walls              []seg
	opens              []opening
	warn               []string
	adj                map[[2]int]struct {
		side string
		iv   ival
	}
}

func (p *planCalc) idx(name string) int {
	n := strings.TrimSpace(strings.ToLower(name))
	for i, r := range p.rooms {
		if strings.ToLower(r.Name) == n || (r.NameAr != "" && strings.ToLower(r.NameAr) == n) {
			return i
		}
	}
	for i, r := range p.rooms {
		if n != "" && (strings.Contains(strings.ToLower(r.Name), n) || strings.Contains(strings.ToLower(r.NameAr), n)) {
			return i
		}
	}
	return -1
}

// autoLayout ترتيب ممر بالنص: غرف بصفين على جانبي الممر.
func autoLayout(rooms []Room, building string) []Room {
	cw, depth := 1.4, 4.5
	switch building {
	case "hospital", "clinic":
		cw, depth = 2.4, 6.0
	case "office", "school":
		cw, depth = 1.8, 5.0
	}
	out := []Room{}
	banks := [2][]Room{}
	var lens [2]float64
	sorted := append([]Room(nil), rooms...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Area > sorted[j].Area })
	for _, r := range sorted {
		if roomType(r) == "corridor" {
			continue
		}
		a := r.Area
		if a <= 0 {
			a = r.W * r.D
		}
		if a <= 0 {
			a = 12
		}
		w := snap(math.Max(2, a/depth))
		b := 0
		if lens[1] < lens[0] {
			b = 1
		}
		r.W, r.D = w, depth
		banks[b] = append(banks[b], r)
		lens[b] += w
	}
	L := math.Max(lens[0], lens[1])
	for b := 0; b < 2; b++ {
		x := 0.0
		y := 0.0
		if b == 1 {
			y = depth + cw
		}
		for i := range banks[b] {
			r := banks[b][i]
			if lens[b] > 0 && lens[b] < L {
				r.W = snap(r.W * L / lens[b])
			}
			if i == len(banks[b])-1 {
				r.W = snap(L - x)
			}
			r.X, r.Y = x, y
			x += r.W
			out = append(out, r)
		}
	}
	out = append(out, Room{Name: "Corridor", NameAr: "ممر", Type: "corridor", X: 0, Y: depth, W: L, D: cw})
	return out
}

func newPlan(spec PlanSpec) (*planCalc, error) {
	if len(spec.Rooms) == 0 {
		return nil, fmt.Errorf("ماكو غرف — انطي كل غرفة: name و type و x و y و w و d بالأمتار")
	}
	if len(spec.Rooms) > 80 {
		return nil, fmt.Errorf("الغرف كثيرة (%d) — قسّمها على أكثر من طابق (أقصى ٨٠)", len(spec.Rooms))
	}
	rooms := spec.Rooms
	needAuto := false
	for _, r := range rooms {
		if r.W <= 0 || r.D <= 0 {
			needAuto = true
		}
	}
	p := &planCalc{spec: spec, busy: map[int][]box{}}
	if needAuto {
		rooms = autoLayout(rooms, spec.Building)
		p.warn = append(p.warn, "الغرف بلا إحداثيات — رتّبتها تلقائياً على ممر بالنص. للتحكم بالترتيب انطي x و y و w و d لكل غرفة.")
	}
	for i := range rooms {
		r := &rooms[i]
		r.X, r.Y, r.W, r.D = snap(r.X), snap(r.Y), snap(r.W), snap(r.D)
		if r.W < 0.8 || r.D < 0.8 || r.W > 300 || r.D > 300 {
			return nil, fmt.Errorf("أبعاد «%s» غير منطقية (%.2f × %.2f م)", r.Name, r.W, r.D)
		}
		if strings.TrimSpace(r.Name) == "" {
			r.Name = fmt.Sprintf("Room %d", i+1)
		}
	}
	// تداخل
	for i := range rooms {
		for j := i + 1; j < len(rooms); j++ {
			a, b := rooms[i], rooms[j]
			ox := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
			oy := math.Min(a.Y+a.D, b.Y+b.D) - math.Max(a.Y, b.Y)
			if ox > eps && oy > eps && ox*oy > 0.05 {
				return nil, fmt.Errorf("«%s» و«%s» متداخلات بـ%.2f م² — صحّح x/y/w/d (الغرف لازم تتلاصق بالجدار بس)", a.Name, b.Name, ox*oy)
			}
		}
	}
	p.rooms = rooms
	for _, r := range rooms {
		p.types = append(p.types, roomType(r))
	}
	p.walls_()
	p.doors()
	p.windows()
	return p, nil
}

func (p *planCalc) walls_() {
	p.adj = map[[2]int]struct {
		side string
		iv   ival
	}{}
	for i, r := range p.rooms {
		for _, side := range []string{"N", "S", "E", "W"} {
			s := sides(r)[side]
			cuts := []ival{}
			for j, q := range p.rooms {
				if j == i {
					continue
				}
				if iv, ok := shared(r, q, side); ok {
					cuts = append(cuts, iv)
					if i < j {
						p.walls = append(p.walls, seg{horiz: s.horiz, pos: s.pos, a: iv.a, b: iv.b, rooms: [2]int{i, j}})
					}
					k := [2]int{min(i, j), max(i, j)}
					if old, ok := p.adj[k]; !ok || iv.b-iv.a > old.iv.b-old.iv.a {
						sd := side
						if i > j {
							sd = opposite[side]
						}
						p.adj[k] = struct {
							side string
							iv   ival
						}{sd, iv}
					}
				}
			}
			for _, rest := range subtract(ival{s.a, s.b}, cuts) {
				if rest.b-rest.a > eps {
					p.walls = append(p.walls, seg{horiz: s.horiz, pos: s.pos, a: rest.a, b: rest.b, ext: true, rooms: [2]int{i, -1}})
				}
			}
		}
	}
}

func (p *planCalc) doorWidth(i, j int) float64 {
	t := p.types[i]
	if j >= 0 && (t == "corridor" || t == "hall") {
		t = p.types[j]
	}
	switch t {
	case "bath", "wc", "toilet", "store", "storage", "laundry":
		return 0.8
	case "ward", "icu", "or", "xray":
		return 1.4
	case "clinic", "exam", "lab", "nurse", "pharmacy":
		return 1.1
	}
	switch p.spec.Building {
	case "hospital", "clinic":
		return 1.1
	case "office", "school":
		return 1.0
	}
	return 0.9
}

// placeDoor يفتح باب على مقطع مشترك. into = الغرفة الي يفتح لجوّها.
func (p *planCalc) placeDoor(horiz bool, pos float64, iv ival, width float64, into, from int, at float64) {
	l := iv.b - iv.a
	if l < width+0.1 {
		width = math.Max(0.7, l-0.1)
	}
	a := iv.a + 0.2
	if at > 0 {
		a = iv.a + at
	}
	if l < width+0.5 {
		a = iv.a + (l-width)/2
	}
	if a+width > iv.b-0.05 {
		a = iv.b - 0.05 - width
	}
	o := opening{horiz: horiz, pos: pos, a: a, b: a + width, door: true, hinge: a, into: into, from: from}
	if width >= 1.5 {
		o.double = true
	}
	if into >= 0 && from >= 0 && circulation[p.types[into]] && circulation[p.types[from]] {
		o.open = true
	}
	p.opens = append(p.opens, o)
}

func (p *planCalc) doors() {
	n := len(p.rooms)
	linked := map[int]bool{}
	connect := func(i, j int, at float64, width float64) bool {
		k := [2]int{min(i, j), max(i, j)}
		a, ok := p.adj[k]
		if !ok {
			return false
		}
		s := sides(p.rooms[k[0]])[a.side]
		into, from := j, i
		if circulation[p.types[j]] && !circulation[p.types[i]] {
			into, from = i, j
		}
		if width == 0 {
			width = p.doorWidth(i, j)
		}
		p.placeDoor(s.horiz, s.pos, a.iv, width, into, from, at)
		linked[i], linked[j] = true, true
		return true
	}
	// المدخل
	ent := -1
	if p.spec.Entrance != nil {
		ent = p.idx(p.spec.Entrance.Room)
	}
	if ent < 0 {
		for _, t := range []string{"lobby", "reception", "hall", "living", "corridor", "waiting"} {
			for i := range p.rooms {
				if p.types[i] == t && ent < 0 {
					ent = i
				}
			}
		}
	}
	if ent < 0 {
		ent = 0
	}
	ew := 1.2
	if p.spec.Building == "hospital" || p.spec.Building == "office" || p.spec.Building == "school" || p.spec.Building == "clinic" {
		ew = 1.8
	}
	wall := ""
	if p.spec.Entrance != nil {
		wall = strings.ToUpper(strings.TrimSpace(p.spec.Entrance.Wall))
		if p.spec.Entrance.Width > 0 {
			ew = p.spec.Entrance.Width
		}
	}
	best := -1.0
	var bs seg
	for _, w := range p.walls {
		if !w.ext || w.rooms[0] != ent {
			continue
		}
		side := ""
		r := p.rooms[ent]
		switch {
		case w.horiz && math.Abs(w.pos-r.Y) < eps:
			side = "N"
		case w.horiz:
			side = "S"
		case math.Abs(w.pos-r.X) < eps:
			side = "W"
		default:
			side = "E"
		}
		score := w.b - w.a
		if wall != "" && side == wall {
			score += 1000
		} else if wall == "" && side == "S" {
			score += 100
		}
		if score > best {
			best, bs = score, w
		}
	}
	if best > 0 {
		at := 0.0
		if p.spec.Entrance != nil {
			at = p.spec.Entrance.At
		}
		if at == 0 {
			at = math.Max(0.2, (bs.b-bs.a-ew)/2)
		}
		p.placeDoor(bs.horiz, bs.pos, ival{bs.a, bs.b}, ew, ent, -1, at)
		linked[ent] = true
	} else {
		p.warn = append(p.warn, "غرفة المدخل ما إلها جدار خارجي — ما انرسم باب رئيسي")
	}
	// أبواب يدوية
	for _, d := range p.spec.Doors {
		if len(d.Between) == 2 {
			i, j := p.idx(d.Between[0]), p.idx(d.Between[1])
			if i < 0 || j < 0 || !connect(i, j, d.At, d.Width) {
				p.warn = append(p.warn, fmt.Sprintf("باب بين «%s» و«%s» ما ينرسم — ما بيناتهن جدار مشترك", d.Between[0], d.Between[1]))
			}
			continue
		}
		i := p.idx(d.Room)
		if i < 0 {
			p.warn = append(p.warn, "باب على غرفة غير موجودة: "+d.Room)
			continue
		}
		s, ok := sides(p.rooms[i])[strings.ToUpper(d.Wall)]
		if !ok {
			continue
		}
		w := d.Width
		if w == 0 {
			w = p.doorWidth(i, -1)
		}
		p.placeDoor(s.horiz, s.pos, ival{s.a, s.b}, w, i, -1, d.At)
		linked[i] = true
	}
	// ربط تلقائي: كل غرفة توصل للمدخل — نفضّل الربط بغرفة حركة (ممر، صالة)
	vis := map[int]bool{ent: true}
	// المربوطة يدوياً بالمدخل تنحسب
	for changed := true; changed; {
		changed = false
		for _, o := range p.opens {
			if o.into >= 0 && o.from >= 0 && (vis[o.into] != vis[o.from]) {
				vis[o.into], vis[o.from] = true, true
				changed = true
			}
		}
	}
	for len(vis) < n {
		bi, bj, bscore := -1, -1, math.Inf(1)
		keys := make([][2]int, 0, len(p.adj))
		for k := range p.adj {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(x, y int) bool {
			if keys[x][0] != keys[y][0] {
				return keys[x][0] < keys[y][0]
			}
			return keys[x][1] < keys[y][1]
		})
		for _, k := range keys {
			a := p.adj[k]
			i, j := k[0], k[1]
			if vis[i] == vis[j] {
				continue
			}
			v, u := i, j
			if vis[j] {
				v, u = j, i
			}
			score := 10.0
			if circulation[p.types[v]] {
				score = 0
			}
			tu := p.types[u]
			if (tu == "bath" || tu == "wc") && (p.types[v] == "bedroom" || p.types[v] == "master") {
				score = 1
			}
			if tu == "kitchen" && p.types[v] == "dining" {
				score = 0.5
			}
			score -= (a.iv.b - a.iv.a) * 0.01
			if score < bscore {
				bi, bj, bscore = v, u, score
			}
		}
		if bi < 0 {
			for i := range p.rooms {
				if !vis[i] {
					p.warn = append(p.warn, fmt.Sprintf("«%s» ما تلاصق أي غرفة موصولة بالمدخل — ما إلها باب", p.rooms[i].Name))
					vis[i] = true
				}
			}
			break
		}
		connect(bi, bj, 0, 0)
		vis[bj] = true
	}
}

func (p *planCalc) windows() {
	habitable := func(t string) bool {
		switch t {
		case "corridor", "store", "storage", "stairs", "server", "it", "electrical", "or", "garage", "yard", "balcony":
			return false
		}
		return true
	}
	add := func(horiz bool, pos, a, b float64) {
		for _, o := range p.opens {
			if o.horiz == horiz && math.Abs(o.pos-pos) < eps && o.a < b && o.b > a {
				return
			}
		}
		p.opens = append(p.opens, opening{horiz: horiz, pos: pos, a: a, b: b, into: -1, from: -1})
	}
	if len(p.spec.Windows) > 0 {
		for _, w := range p.spec.Windows {
			i := p.idx(w.Room)
			if i < 0 {
				p.warn = append(p.warn, "شباك على غرفة غير موجودة: "+w.Room)
				continue
			}
			s, ok := sides(p.rooms[i])[strings.ToUpper(w.Wall)]
			if !ok {
				continue
			}
			wd := w.Width
			if wd <= 0 {
				wd = 1.2
			}
			at := w.At
			if at <= 0 {
				at = (s.b - s.a - wd) / 2
			}
			add(s.horiz, s.pos, s.a+at, math.Min(s.b-0.1, s.a+at+wd))
		}
		return
	}
	for _, w := range p.walls {
		if !w.ext {
			continue
		}
		i := w.rooms[0]
		t := p.types[i]
		if !habitable(t) {
			continue
		}
		l := w.b - w.a
		if l < 1.4 {
			continue
		}
		wd := math.Min(1.8, math.Round(l*0.4*10)/10)
		if t == "bath" || t == "wc" || t == "toilet" {
			wd = 0.6
		}
		if l > 7 {
			// جدار طويل: شبابيك متكررة
			n := int(l / 3.5)
			for k := 0; k < n; k++ {
				c := w.a + l*(float64(k)+0.5)/float64(n)
				add(w.horiz, w.pos, c-wd/2, c+wd/2)
			}
			continue
		}
		c := (w.a + w.b) / 2
		add(w.horiz, w.pos, c-wd/2, c+wd/2)
	}
}

// ── الرسم ──

type mapper struct {
	ox, oy, k float64
}

func (m mapper) P(x, y float64) Pt   { return Pt{m.ox + x*m.k, m.oy + y*m.k} }
func (m mapper) L(v float64) float64 { return v * m.k }

var planScales = []float64{50, 75, 100, 125, 150, 200, 250, 300, 400, 500, 750, 1000}

func planLayers(c *Canvas) {
	c.DefineLayer("A-WALL", 7, "walls")
	c.DefineLayer("A-DOOR", 4, "doors")
	c.DefineLayer("A-GLAZ", 5, "windows")
	c.DefineLayer("A-FURN", 8, "furniture")
	c.DefineLayer("A-AREA", 2, "room tags")
	c.DefineLayer("A-DIMS", 1, "dimensions")
	c.DefineLayer("A-ANNO", 2, "annotation")
	c.DefineLayer("T-CCTV", 30, "cameras & coverage")
	c.DefineLayer("T-WIFI", 6, "wireless")
	c.DefineLayer("T-DATA", 5, "data & cabling")
}

// FloorPlan يرسم المخطط المعماري (ورقة A3 وحدة).
func FloorPlan(spec PlanSpec) (*Doc, error) {
	p, err := newPlan(spec)
	if err != nil {
		return nil, err
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, r := range p.rooms {
		minX, minY = math.Min(minX, r.X), math.Min(minY, r.Y)
		maxX, maxY = math.Max(maxX, r.X+r.W), math.Max(maxY, r.Y+r.D)
	}
	W, D := maxX-minX, maxY-minY
	p.bx0, p.by0, p.bx1, p.by1 = minX, minY, maxX, maxY
	hasDev := len(spec.Devices) > 0
	availW, availH := 255.0, 160.0
	scale := planScales[len(planScales)-1]
	for _, s := range planScales {
		if W*1000/s <= availW && D*1000/s <= availH {
			scale = s
			break
		}
	}
	k := 1000 / scale
	ox := 25 + 22 + (availW-W*k)/2 - minX*k
	oy := 15 + 22 + (availH-D*k)/2 - minY*k
	m := mapper{ox, oy, k}

	bt := map[string]string{"house": "House", "villa": "Villa", "office": "Office", "hospital": "Hospital", "clinic": "Clinic", "school": "School", "shop": "Shop", "warehouse": "Warehouse"}[spec.Building]
	floor := spec.Floor
	if floor == "" {
		floor = "Ground Floor / الطابق الأرضي"
	}
	titleEn := spec.Title
	if titleEn == "" {
		titleEn = strings.TrimSpace(bt + " Floor Plan")
		if hasDev {
			titleEn = strings.TrimSpace(bt + " — Security & Network Layout")
		}
	}
	titleAr := spec.TitleAr
	if titleAr == "" {
		titleAr = "المخطط المعماري"
		if hasDev {
			titleAr = "مخطط الكاميرات والشبكة"
		}
	}
	no := spec.DrawingNo
	if no == "" {
		no = "AMU-AR-01"
		if hasDev {
			no = "AMU-NW-01"
		}
	}
	sh := NewSheet(TitleInfo{Project: spec.Project, TitleEn: titleEn, TitleAr: titleAr, DrawingNo: no, Scale: fmt.Sprintf("1:%.0f", scale), Discipline: "AR"})
	c := sh.Canvas
	c.DXFScale = scale
	planLayers(c)

	// أرضية الغرف (تلوين خفيف حسب النوع)
	for i, r := range p.rooms {
		q := m.P(r.X, r.Y)
		fill := "#ffffff"
		switch p.types[i] {
		case "corridor", "hall", "lobby":
			fill = "#f6f6f2"
		case "bath", "wc", "toilet", "kitchen", "laundry":
			fill = "#f1f6fa"
		case "balcony", "yard":
			fill = "#f3f8f1"
		}
		c.Rect("A-AREA", q.X, q.Y, m.L(r.W), m.L(r.D), Style{Fill: fill})
		if p.types[i] == "bath" || p.types[i] == "wc" || p.types[i] == "toilet" {
			// بلاط ٣٠×٣٠ إشارة
			step := m.L(0.6)
			for gx := q.X + step; gx < q.X+m.L(r.W)-0.1; gx += step {
				c.Line("A-AREA", gx, q.Y, gx, q.Y+m.L(r.D), Style{Stroke: "#dfe7ee", Width: 0.1})
			}
			for gy := q.Y + step; gy < q.Y+m.L(r.D)-0.1; gy += step {
				c.Line("A-AREA", q.X, gy, q.X+m.L(r.W), gy, Style{Stroke: "#dfe7ee", Width: 0.1})
			}
		}
	}
	if !spec.NoFurniture {
		for i, r := range p.rooms {
			p.busy[i] = furniture(c, m, r, p.types[i], p)
		}
	}
	// الأجهزة (تحت الجدران حتى المخاريط تنقص بالجدار)
	devRows := [][]string{}
	cableTotal := 0.0
	if hasDev {
		devRows, cableTotal = devicesLayer(c, m, p, spec)
	}
	// الجدران
	for _, w := range p.walls {
		th := intWall
		if w.ext {
			th = extWall
		}
		cuts := []ival{}
		for _, o := range p.opens {
			if o.horiz == w.horiz && math.Abs(o.pos-w.pos) < eps {
				cuts = append(cuts, ival{o.a, o.b})
			}
		}
		col := "#3a3a3a"
		if w.ext {
			col = "#1f1f1f"
		}
		for _, s := range subtract(ival{w.a - th/2, w.b + th/2}, cuts) {
			if s.b-s.a < 0.01 {
				continue
			}
			var q Pt
			var ww, hh float64
			if w.horiz {
				q, ww, hh = m.P(s.a, w.pos-th/2), m.L(s.b-s.a), m.L(th)
			} else {
				q, ww, hh = m.P(w.pos-th/2, s.a), m.L(th), m.L(s.b-s.a)
			}
			c.Rect("A-WALL", q.X, q.Y, ww, hh, Style{Fill: col, Solid: true})
		}
	}
	// الأبواب والشبابيك
	for _, o := range p.opens {
		th := intWall
		if o.into < 0 || o.from < 0 {
			th = extWall
		}
		if o.door {
			drawDoor(c, m, p, o, th)
		} else {
			drawWindow(c, m, o, extWall)
		}
	}
	// بطاقات الغرف
	for i, r := range p.rooms {
		busy := append([]box(nil), p.busy[i]...)
		for _, d := range spec.Devices {
			if roomAt(p, d.X, d.Y) == i {
				busy = append(busy, box{d.X - 4/k, d.Y - 3/k, d.X + 10/k, d.Y + 3/k})
			}
		}
		roomTag(c, m, r, p.types[i], busy)
	}
	// الأبعاد
	dims(c, m, p, minX, minY, maxX, maxY)
	// سهم الشمال + مسطرة + عنوان المنظر
	northArrow(c, 395, 28)
	tx := 25 + 22
	ty := 15 + 22 + availH + 14
	c.Circle("A-ANNO", float64(tx)+4, ty-1, 4, Style{Stroke: Ink, Width: 0.5})
	c.Text("A-ANNO", float64(tx)+4, ty-1, "1", TextStyle{Size: 3.4, Bold: true, Anchor: "middle", Middle: true})
	c.Text("A-ANNO", float64(tx)+10, ty-1.4, strings.ToUpper(strings.SplitN(floor, "/", 2)[0])+" PLAN", TextStyle{Size: 3.4, Bold: true})
	if parts := strings.SplitN(floor, "/", 2); len(parts) == 2 {
		c.Text("A-ANNO", float64(tx)+10, ty+3.2, strings.TrimSpace(parts[1]), TextStyle{Size: 2.6, Color: Gray})
	}
	c.Line("A-ANNO", float64(tx)+10, ty+0.4, float64(tx)+90, ty+0.4, Style{Stroke: Ink, Width: 0.5})
	c.Text("A-ANNO", float64(tx)+90, ty-1.4, fmt.Sprintf("SCALE 1:%.0f", scale), TextStyle{Size: 2.4, Anchor: "end"})
	scaleBar(c, float64(tx)+100, ty-2, k)

	// اللوحة اليمين: جدول المساحات (+ الأجهزة)
	px := 25.0 + 22 + availW + 10
	pw := 405 - px
	area := 0.0
	rows := [][]string{}
	for i, r := range p.rooms {
		a := r.W * r.D
		area += a
		name := r.Name
		if r.NameAr != "" {
			name = r.NameAr
		} else if ar := roomAr[p.types[i]]; ar != "" && !strings.ContainsAny(name, "ابتثجحخدذرزسشصضطظعغفقكلمنهوي") {
			name = r.Name + " · " + ar
		}
		rows = append(rows, []string{fmt.Sprint(i + 1), name, fmt.Sprintf("%.1f", a)})
	}
	maxRooms := 24
	if hasDev {
		maxRooms = 12
	}
	if len(rows) > maxRooms {
		rows = append(rows[:maxRooms-1], []string{"…", fmt.Sprintf("+%d", len(rows)-maxRooms+1), ""})
	}
	rows = append(rows, []string{"", "NET AREA / الصافي", fmt.Sprintf("%.1f", area)})
	gross := (W + extWall) * (D + extWall)
	rows = append(rows, []string{"", "GROSS ≈ / الكلي", fmt.Sprintf("%.1f", gross)})
	y := 40.0
	h := c.Table("A-ANNO", px, y, "ROOM SCHEDULE / المساحات (m²)", []Col{{"#", 7, "middle"}, {"Room / الفضاء", pw - 22, "start"}, {"m²", 15, "end"}}, rows, 4.1, 1.85)
	y += h + 5
	legend := []LegendItem{
		{func(c *Canvas, x, y float64) { c.Rect("A-WALL", x, y+1.3, 8, 2.5, Style{Fill: "#1f1f1f"}) }, "Wall 25 cm / جدار خارجي"},
		{func(c *Canvas, x, y float64) { c.Rect("A-WALL", x, y+1.8, 8, 1.5, Style{Fill: "#3a3a3a"}) }, "Partition 15 cm / داخلي"},
		{func(c *Canvas, x, y float64) {
			c.Line("A-DOOR", x+1, y+5, x+1, y, Style{Stroke: Ink, Width: 0.3})
			c.Arc("A-DOOR", x+1, y+5, 5, 270, 360, Style{Stroke: Gray, Width: 0.2})
		}, "Door / باب"},
		{func(c *Canvas, x, y float64) {
			c.Rect("A-GLAZ", x, y+1.3, 8, 2.5, Style{Stroke: Ink, Width: 0.2, Fill: "#ffffff"})
			c.Line("A-GLAZ", x, y+2.55, x+8, y+2.55, Style{Stroke: DataBl, Width: 0.3})
		}, "Window / شباك"},
	}
	if hasDev {
		legend = append(legend,
			LegendItem{func(c *Canvas, x, y float64) { camGlyph(c, x+4, y+2.6, 0, 1) }, "IP camera / كاميرا"},
			LegendItem{func(c *Canvas, x, y float64) { apGlyph(c, x+4, y+2.6, 1) }, "Wi-Fi AP / أكسس بوينت"},
			LegendItem{func(c *Canvas, x, y float64) { dataGlyph(c, x+4, y+2.6, 1, "D") }, "Data outlet Cat6 / نقطة"},
			LegendItem{func(c *Canvas, x, y float64) { rackGlyph(c, x+4, y+2.6, 1) }, "Rack / NVR / رك"},
			LegendItem{func(c *Canvas, x, y float64) {
				c.Poly("T-CCTV", []Pt{{x, y + 2.6}, {x + 8, y}, {x + 8, y + 5.2}}, true, Style{Fill: "#e53935", Opacity: 0.35})
			}, "Identify 250 px/m / تمييز"},
			LegendItem{func(c *Canvas, x, y float64) {
				c.Poly("T-CCTV", []Pt{{x, y + 2.6}, {x + 8, y}, {x + 8, y + 5.2}}, true, Style{Fill: "#fb8c00", Opacity: 0.18})
			}, "Recognize 125 px/m / تعرّف"},
			LegendItem{func(c *Canvas, x, y float64) {
				c.Poly("T-CCTV", []Pt{{x, y + 2.6}, {x + 8, y}, {x + 8, y + 5.2}}, true, Style{Fill: "#fdd835", Opacity: 0.3, Stroke: "#c62828", Width: 0.15, Dash: "1 0.6"})
			}, "Observe 62.5 px/m / مراقبة"},
			LegendItem{func(c *Canvas, x, y float64) {
				c.Line("T-DATA", x, y+2.6, x+8, y+2.6, Style{Stroke: DataBl, Width: 0.35, Dash: "1.6 0.8"})
			}, "Cat6 route / مسار كابل"},
		)
	}
	bx, by, bw, _ := sh.Bottom()
	lw := 88.0
	c.Legend("A-ANNO", bx+bw-lw, by, lw, legend, 2)
	if hasDev && len(devRows) > 0 {
		max := int((212 - y - 12) / 4)
		if max < 3 {
			max = 3
		}
		if len(devRows) > max {
			devRows = append(devRows[:max-1], []string{"…", fmt.Sprintf("+%d", len(devRows)-max+1), "", ""})
		}
		boxes := math.Ceil(cableTotal * 1.1 / 305)
		devRows = append(devRows, []string{"", "Σ Cat6", fmt.Sprintf("%.0f m", cableTotal), fmt.Sprintf("%.0f box", boxes)})
		c.Table("A-ANNO", px, y, "DEVICES & CABLES / الأجهزة والكابلات", []Col{{"ID", 11, "middle"}, {"Device / Room", pw - 40, "start"}, {"Cable", 15, "end"}, {"PoE", 14, "end"}}, devRows, 4, 1.75)
	}
	// ملاحظات تحت
	notes := []string{
		"All dimensions in metres; wall centre-lines unless noted. Verify on site before construction.",
		"External walls 25 cm, internal partitions 15 cm (plastered). Door widths per room use.",
		"Room areas are net (inside wall centre-lines). Furniture indicative only.",
	}
	if spec.Building == "hospital" || spec.Building == "clinic" {
		notes = append(notes, "Patient doors ≥ 1.4 m clear for bed movement; corridors ≥ 2.4 m (HBN 00-04).")
	}
	if hasDev {
		notes = append(notes,
			"Camera coverage per IEC 62676-4 pixel density (identify 250 px/m, recognize 125 px/m); cones clipped to the room.",
			"Cat6 U/UTP, max 90 m permanent link (TIA-568); lengths include 10% + 3 m service loop.",
		)
	}
	notes = append(notes, "Generated by Matrix — for design review; to be checked by the engineer.")
	c.Notes("A-ANNO", bx, by, bw-lw-6, "NOTES / ملاحظات", notes, 1.75)

	d := &Doc{Kind: "floorplan", Title: titleAr, Sheets: []*Canvas{c}, Warnings: p.warn}
	d.Summary = []string{
		fmt.Sprintf("%d غرفة، الأبعاد الكلية %.2f × %.2f م، المساحة الصافية %.1f م² (الكلية ≈ %.1f م²)، المقياس 1:%.0f", len(p.rooms), W, D, area, gross, scale),
	}
	nd, nw := 0, 0
	for _, o := range p.opens {
		if o.door {
			nd++
		} else {
			nw++
		}
	}
	d.Summary = append(d.Summary, fmt.Sprintf("الأبواب %d والشبابيك %d (انحطت تلقائياً حسب نوع كل غرفة)", nd, nw))
	if hasDev {
		d.Summary = append(d.Summary, fmt.Sprintf("الأجهزة %d، مجموع كابل Cat6 ≈ %.0f م (%.0f كرتونة 305م)", len(spec.Devices), cableTotal, math.Ceil(cableTotal*1.1/305)))
	}
	return d, nil
}

func drawDoor(c *Canvas, m mapper, p *planCalc, o opening, th float64) {
	w := o.b - o.a
	// جهة الفتح: لجوّه الغرفة into
	sign := 1.0
	if o.into >= 0 {
		r := p.rooms[o.into]
		if o.horiz {
			if r.Y+r.D/2 < o.pos {
				sign = -1
			}
		} else if r.X+r.W/2 < o.pos {
			sign = -1
		}
	}
	jst := Style{Stroke: Ink, Width: 0.25}
	// حلوق الباب
	if o.horiz {
		for _, x := range []float64{o.a, o.b} {
			q1, q2 := m.P(x, o.pos-th/2), m.P(x, o.pos+th/2)
			c.Line("A-DOOR", q1.X, q1.Y, q2.X, q2.Y, jst)
		}
	} else {
		for _, y := range []float64{o.a, o.b} {
			q1, q2 := m.P(o.pos-th/2, y), m.P(o.pos+th/2, y)
			c.Line("A-DOOR", q1.X, q1.Y, q2.X, q2.Y, jst)
		}
	}
	if o.open {
		return
	}
	leaf := func(h, wl float64, dir float64) {
		// h = موقع المفصلة على الجدار، dir = +1 يفتح باتجاه زيادة المدى
		face := o.pos + sign*th/2
		if o.horiz {
			hp := m.P(h, face)
			tip := m.P(h, face+sign*wl)
			c.Line("A-DOOR", hp.X, hp.Y, tip.X, tip.Y, Style{Stroke: Ink, Width: 0.35})
			// القوس من طرف الضلفة لطرف الفتحة
			a0 := 90.0
			if sign < 0 {
				a0 = 270
			}
			a1 := 0.0
			if dir < 0 {
				a1 = 180
			}
			if sign < 0 && a1 == 0 {
				a1 = 360
			}
			c.Arc("A-DOOR", hp.X, hp.Y, m.L(wl), math.Min(a0, a1), math.Max(a0, a1), Style{Stroke: Gray, Width: 0.18, Dash: ""})
		} else {
			hp := m.P(face, h)
			tip := m.P(face+sign*wl, h)
			c.Line("A-DOOR", hp.X, hp.Y, tip.X, tip.Y, Style{Stroke: Ink, Width: 0.35})
			a0 := 0.0
			if sign < 0 {
				a0 = 180
			}
			a1 := 90.0
			if dir < 0 {
				a1 = 270
			}
			if a0 == 0 && a1 == 270 {
				a0 = 360
			}
			c.Arc("A-DOOR", hp.X, hp.Y, m.L(wl), math.Min(a0, a1), math.Max(a0, a1), Style{Stroke: Gray, Width: 0.18})
		}
	}
	if o.double {
		leaf(o.a, w/2, 1)
		leaf(o.b, w/2, -1)
	} else {
		leaf(o.a, w, 1)
	}
}

func drawWindow(c *Canvas, m mapper, o opening, th float64) {
	st := Style{Stroke: Ink, Width: 0.22}
	gl := Style{Stroke: DataBl, Width: 0.3}
	if o.horiz {
		q := m.P(o.a, o.pos-th/2)
		w, h := m.L(o.b-o.a), m.L(th)
		c.Rect("A-GLAZ", q.X, q.Y, w, h, Style{Stroke: Ink, Width: 0.22, Fill: "#ffffff"})
		c.Line("A-GLAZ", q.X, q.Y+h/2, q.X+w, q.Y+h/2, gl)
		c.Line("A-GLAZ", q.X, q.Y+h*0.35, q.X+w, q.Y+h*0.35, st)
	} else {
		q := m.P(o.pos-th/2, o.a)
		w, h := m.L(th), m.L(o.b-o.a)
		c.Rect("A-GLAZ", q.X, q.Y, w, h, Style{Stroke: Ink, Width: 0.22, Fill: "#ffffff"})
		c.Line("A-GLAZ", q.X+w/2, q.Y, q.X+w/2, q.Y+h, gl)
		c.Line("A-GLAZ", q.X+w*0.35, q.Y, q.X+w*0.35, q.Y+h, st)
	}
}

// box مستطيل محجوز (أمتار) — أثاث أو جهاز، حتى بطاقة الغرفة ما تنطمس.
type box struct{ x0, y0, x1, y1 float64 }

func overlap(a, b box) float64 {
	w := math.Min(a.x1, b.x1) - math.Max(a.x0, b.x0)
	h := math.Min(a.y1, b.y1) - math.Max(a.y0, b.y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

type tagLine struct {
	s    string
	sz   float64
	bold bool
	col  string
}

func roomTag(c *Canvas, m mapper, r Room, t string, busy []box) {
	wmm, hmm := m.L(r.W), m.L(r.D)
	size := math.Max(1.5, math.Min(2.7, math.Min(wmm, hmm)/7))
	name := r.Name
	ar := r.NameAr
	if ar == "" {
		ar = roomAr[t]
	}
	if t == "corridor" && wmm < hmm {
		q := m.P(r.X+r.W/2, r.Y+r.D/2)
		c.Text("A-AREA", q.X, q.Y, Fit(strings.ToUpper(name), size, hmm-4), TextStyle{Size: size, Bold: true, Anchor: "middle", Middle: true, Rotate: -90, Color: Navy})
		return
	}
	lines := []tagLine{{Fit(strings.ToUpper(name), size, wmm-2), size, true, Navy}}
	if ar != "" && !strings.EqualFold(ar, name) {
		lines = append(lines, tagLine{Fit(ar, size*0.92, wmm-2), size * 0.92, false, Ink})
	}
	if t != "corridor" && wmm > 14 && hmm > 10 {
		lines = append(lines, tagLine{fmt.Sprintf("%.1f m² · %.2f×%.2f", r.W*r.D, r.W, r.D), size * 0.72, false, Gray})
	}
	total, tw := 0.0, 0.0
	for _, l := range lines {
		total += l.sz * 1.3
		tw = math.Max(tw, TextWidth(l.s, l.sz))
	}
	// أحسن مكان: أقل تداخل مع الأثاث والأجهزة، وأقرب للنص
	bw, bh := (tw+2.5)/m.k, (total+2)/m.k
	cx, cy := r.X+r.W/2, r.Y+r.D/2
	best, bs := Pt{cx, cy}, math.Inf(1)
	const n = 9
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			x := r.X + bw/2 + (r.W-bw)*float64(i)/(n-1)
			y := r.Y + bh/2 + (r.D-bh)*float64(j)/(n-1)
			if r.W < bw {
				x = cx
			}
			if r.D < bh {
				y = cy
			}
			tb := box{x - bw/2, y - bh/2, x + bw/2, y + bh/2}
			ov := 0.0
			for _, b := range busy {
				ov += overlap(tb, b)
			}
			sc := ov*50 + math.Hypot(x-cx, y-cy)
			if sc < bs {
				best, bs = Pt{x, y}, sc
			}
		}
	}
	q := m.P(best.X, best.Y)
	yy := q.Y - total/2 + lines[0].sz*0.9
	for _, l := range lines {
		c.Text("A-AREA", q.X, yy, l.s, TextStyle{Size: l.sz, Bold: l.bold, Anchor: "middle", Color: l.col})
		yy += l.sz * 1.3
	}
}

func dimChain(c *Canvas, m mapper, vals []float64, horiz bool, off float64, base float64, bold bool) {
	st := Style{Stroke: Ink, Width: 0.18}
	tick := Style{Stroke: Ink, Width: 0.4}
	for i := 0; i+1 < len(vals); i++ {
		a, b := vals[i], vals[i+1]
		if b-a < 0.05 {
			continue
		}
		if horiz {
			p1, p2 := m.P(a, base), m.P(b, base)
			y := p1.Y - off
			c.Line("A-DIMS", p1.X, y, p2.X, y, st)
			for _, x := range []float64{p1.X, p2.X} {
				c.Line("A-DIMS", x, y-1.2, x, y+1.2, st)
				c.Line("A-DIMS", x-0.9, y+0.9, x+0.9, y-0.9, tick)
			}
			txt := fmt.Sprintf("%.2f", b-a)
			sz := 1.9
			if bold {
				sz = 2.2
			}
			if p2.X-p1.X > TextWidth(txt, sz)+1 {
				c.Text("A-DIMS", (p1.X+p2.X)/2, y-0.9, txt, TextStyle{Size: sz, Anchor: "middle", Bold: bold})
			}
		} else {
			p1, p2 := m.P(base, a), m.P(base, b)
			x := p1.X - off
			c.Line("A-DIMS", x, p1.Y, x, p2.Y, st)
			for _, y := range []float64{p1.Y, p2.Y} {
				c.Line("A-DIMS", x-1.2, y, x+1.2, y, st)
				c.Line("A-DIMS", x-0.9, y+0.9, x+0.9, y-0.9, tick)
			}
			txt := fmt.Sprintf("%.2f", b-a)
			sz := 1.9
			if bold {
				sz = 2.2
			}
			if p2.Y-p1.Y > TextWidth(txt, sz)+1 {
				c.Text("A-DIMS", x-0.9, (p1.Y+p2.Y)/2, txt, TextStyle{Size: sz, Anchor: "middle", Rotate: -90, Bold: bold})
			}
		}
	}
}

// dims سلاسل الأبعاد: لكل واجهة جدرانها (من الغرف الي تلمسها)، والكلي فوگ ويسار.
func dims(c *Canvas, m mapper, p *planCalc, minX, minY, maxX, maxY float64) {
	chain := func(on func(r Room) bool, lo, hi func(r Room) float64, a, b float64) []float64 {
		set := map[float64]bool{snap(a): true, snap(b): true}
		for _, r := range p.rooms {
			if on(r) {
				set[snap(lo(r))], set[snap(hi(r))] = true, true
			}
		}
		out := []float64{}
		for v := range set {
			out = append(out, v)
		}
		sort.Float64s(out)
		return out
	}
	xlo := func(r Room) float64 { return r.X }
	xhi := func(r Room) float64 { return r.X + r.W }
	ylo := func(r Room) float64 { return r.Y }
	yhi := func(r Room) float64 { return r.Y + r.D }
	top := chain(func(r Room) bool { return math.Abs(r.Y-minY) < eps }, xlo, xhi, minX, maxX)
	bot := chain(func(r Room) bool { return math.Abs(r.Y+r.D-maxY) < eps }, xlo, xhi, minX, maxX)
	left := chain(func(r Room) bool { return math.Abs(r.X-minX) < eps }, ylo, yhi, minY, maxY)
	right := chain(func(r Room) bool { return math.Abs(r.X+r.W-maxX) < eps }, ylo, yhi, minY, maxY)
	gap := 7.0
	dimChain(c, m, top, true, gap, minY, false)
	dimChain(c, m, []float64{minX, maxX}, true, gap+6, minY, true)
	dimChain(c, m, left, false, gap, minX, false)
	dimChain(c, m, []float64{minY, maxY}, false, gap+6, minX, true)
	if len(bot) > 2 {
		dimChain(c, m, bot, true, -gap, maxY, false)
	}
	if len(right) > 2 {
		dimChain(c, m, right, false, -gap, maxX, false)
	}
	st := Style{Stroke: Light, Width: 0.12}
	for _, x := range top {
		a := m.P(x, minY)
		c.Line("A-DIMS", a.X, a.Y-1.5, a.X, a.Y-gap-7.5, st)
	}
	for _, y := range left {
		a := m.P(minX, y)
		c.Line("A-DIMS", a.X-1.5, a.Y, a.X-gap-7.5, a.Y, st)
	}
	if len(bot) > 2 {
		for _, x := range bot {
			a := m.P(x, maxY)
			c.Line("A-DIMS", a.X, a.Y+1.5, a.X, a.Y+gap+1.5, st)
		}
	}
	if len(right) > 2 {
		for _, y := range right {
			a := m.P(maxX, y)
			c.Line("A-DIMS", a.X+1.5, a.Y, a.X+gap+1.5, a.Y, st)
		}
	}
}

func northArrow(c *Canvas, x, y float64) {
	c.Circle("A-ANNO", x, y, 7, Style{Stroke: Ink, Width: 0.35})
	c.Poly("A-ANNO", []Pt{{x, y - 9}, {x + 3, y + 4}, {x, y + 2}}, true, Style{Fill: Ink, Solid: true})
	c.Poly("A-ANNO", []Pt{{x, y - 9}, {x - 3, y + 4}, {x, y + 2}}, true, Style{Stroke: Ink, Width: 0.3, Fill: "#ffffff"})
	c.Text("A-ANNO", x, y-10.5, "N", TextStyle{Size: 3.4, Bold: true, Anchor: "middle"})
}

func scaleBar(c *Canvas, x, y, k float64) {
	steps := []float64{0, 1, 2, 3, 4, 5}
	if k < 5 {
		steps = []float64{0, 2, 4, 6, 8, 10}
	}
	if k < 2.5 {
		steps = []float64{0, 5, 10, 15, 20, 25}
	}
	for i := 0; i+1 < len(steps); i++ {
		fill := "#ffffff"
		if i%2 == 0 {
			fill = Ink
		}
		c.Rect("A-ANNO", x+steps[i]*k, y, (steps[i+1]-steps[i])*k, 1.6, Style{Stroke: Ink, Width: 0.2, Fill: fill})
	}
	for _, s := range steps {
		c.Text("A-ANNO", x+s*k, y+4.4, fmt.Sprintf("%.0f", s), TextStyle{Size: 1.8, Anchor: "middle"})
	}
	c.Text("A-ANNO", x+steps[len(steps)-1]*k+2, y+1.6, "m", TextStyle{Size: 1.9})
}
