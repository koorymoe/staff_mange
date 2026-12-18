package drawing

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ 🌐 مخطط الشبكة: الطوبولوجيا (من الإنترنت للأجهزة) + الرك وخطة العناوين ═══
//
// ماتركس يعطي الأجهزة ومنو مربوط بمنو (uplink)، والمحرّك:
//   - يرتّبها شجرة مرتّبة (طبقات: WAN ← راوتر/فايروول ← كور ← أكسس ← أجهزة)،
//   - يلوّن الوصلات حسب النوع (فايبر، Cat6، لاسلكي) ويكتب السرعة،
//   - يحسب منافذ كل سويج وميزانية الـPoE وينبّه إذا تجاوزت،
//   - يقترح VLAN وعناوين IP إذا ما انطت، ويرسم الرك (وحدات U) وجدول المواد.

// NetDevice جهاز بالشبكة.
type NetDevice struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Name      string  `json:"name,omitempty"`
	Model     string  `json:"model,omitempty"`
	Uplink    string  `json:"uplink,omitempty"`
	Link      string  `json:"link,omitempty"`  // cat6 · cat6a · fiber · wireless · coax
	Speed     string  `json:"speed,omitempty"` // 1G · 10G · 2.5G
	VLAN      int     `json:"vlan,omitempty"`
	IP        string  `json:"ip,omitempty"`
	Count     int     `json:"count,omitempty"` // أجهزة متشابهة (١٢ كاميرا = جهاز واحد بعدد ١٢)
	PoE       float64 `json:"poe,omitempty"`   // واط للوحدة
	Ports     int     `json:"ports,omitempty"`
	PoEBudget float64 `json:"poeBudget,omitempty"`
	Location  string  `json:"location,omitempty"`
	RackU     int     `json:"rackU,omitempty"`
}

// VLAN شبكة منطقية.
type VLAN struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Subnet  string `json:"subnet,omitempty"`
	Gateway string `json:"gateway,omitempty"`
	Purpose string `json:"purpose,omitempty"`
}

// NetSpec مواصفة مخطط الشبكة.
type NetSpec struct {
	Project   string      `json:"project,omitempty"`
	Title     string      `json:"title,omitempty"`
	TitleAr   string      `json:"titleAr,omitempty"`
	DrawingNo string      `json:"drawingNo,omitempty"`
	Devices   []NetDevice `json:"devices"`
	VLANs     []VLAN      `json:"vlans,omitempty"`
}

var netAlias = map[string]string{
	"internet": "isp", "cloud": "isp", "wan": "isp", "isp": "isp", "ont": "ont", "modem": "modem", "router": "router", "wifi_router": "wifi_router",
	"firewall": "firewall", "fw": "firewall", "core": "core_switch", "core_switch": "core_switch", "l3_switch": "core_switch",
	"switch": "switch", "access_switch": "switch", "poe_switch": "poe_switch", "poe": "poe_switch", "ap": "ap", "access_point": "ap", "wifi": "ap",
	"camera": "camera", "bullet": "camera", "cctv": "camera", "dome": "dome", "ptz": "ptz", "nvr": "nvr", "dvr": "nvr", "server": "server", "nas": "server",
	"pc": "pc", "workstation": "pc", "laptop": "laptop", "printer": "printer", "phone": "phone", "ip_phone": "phone", "tv": "tv", "display": "tv",
	"ups": "ups", "patch": "patch", "patch_panel": "patch", "controller": "controller", "access_control": "controller", "reader": "controller",
	"pbx": "server", "media_converter": "ont", "odf": "patch",
}

var netTypeEn = map[string]string{
	"isp": "Internet / ISP", "ont": "ONT / Modem", "modem": "Modem", "router": "Router", "wifi_router": "Wi-Fi Router", "firewall": "Firewall / UTM",
	"core_switch": "Core Switch L3", "switch": "Access Switch", "poe_switch": "PoE Switch", "ap": "Wi-Fi AP", "camera": "IP Camera (Bullet)",
	"dome": "IP Camera (Dome)", "ptz": "PTZ Camera", "nvr": "NVR", "server": "Server", "pc": "Workstation", "laptop": "Laptop", "printer": "Printer",
	"phone": "IP Phone", "tv": "Display", "ups": "UPS", "patch": "Patch Panel", "controller": "Access Control",
}

var netTypeAr = map[string]string{
	"isp": "الإنترنت", "ont": "مودم/ONT", "modem": "مودم", "router": "راوتر", "wifi_router": "راوتر واي فاي", "firewall": "فايروول",
	"core_switch": "سويج رئيسي", "switch": "سويج", "poe_switch": "سويج PoE", "ap": "أكسس بوينت", "camera": "كاميرا", "dome": "كاميرا دوم",
	"ptz": "كاميرا PTZ", "nvr": "مسجّل NVR", "server": "سيرفر", "pc": "حاسبة", "laptop": "لابتوب", "printer": "طابعة", "phone": "تلفون IP",
	"tv": "شاشة", "ups": "UPS", "patch": "باچ بانل", "controller": "بصمة/تحكم دخول",
}

func netType(t string) string {
	t = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(t, "-", "_")))
	if v, ok := netAlias[t]; ok {
		return v
	}
	return t
}

func isSwitch(t string) bool { return t == "switch" || t == "poe_switch" || t == "core_switch" }
func isCam(t string) bool    { return t == "camera" || t == "dome" || t == "ptz" }

func defaultPoE(t string) float64 {
	switch t {
	case "camera", "dome":
		return 6.5
	case "ptz":
		return 30
	case "ap":
		return 15
	case "phone":
		return 5
	case "controller":
		return 6
	}
	return 0
}

func defaultVLAN(t string) int {
	switch {
	case isCam(t) || t == "nvr":
		return 30
	case t == "pc" || t == "laptop" || t == "printer" || t == "server" || t == "tv":
		return 20
	case t == "phone":
		return 50
	case t == "controller":
		return 60
	}
	return 10
}

var vlanNames = map[int][2]string{
	10: {"MGMT", "إدارة الأجهزة"}, 20: {"DATA", "الموظفين"}, 30: {"CCTV", "الكاميرات"}, 40: {"GUEST", "واي فاي الضيوف"},
	50: {"VOICE", "التلفونات"}, 60: {"SECURITY", "البصمة والتحكم"},
}

type netNode struct {
	NetDevice
	kids    []int
	parent  int
	depth   int
	x, y    float64
	leaves  float64
	bottom  float64 // نهاية التسميات تحت الأيقونة
	used    int     // منافذ مستعملة (سويج)
	poeUsed float64 // واط (سويج)
}

type netCalc struct {
	spec  NetSpec
	nodes []*netNode
	roots []int
	vlans []VLAN
	warn  []string
	maxD  int
}

func newNet(spec NetSpec) (*netCalc, error) {
	if len(spec.Devices) == 0 {
		return nil, fmt.Errorf("ماكو أجهزة — انطي كل جهاز: id و type و uplink (منو مربوط بيه)")
	}
	if len(spec.Devices) > 120 {
		return nil, fmt.Errorf("الأجهزة كثيرة (%d) — جمّع المتشابهة بـcount (مثلاً ٢٤ كاميرا = جهاز واحد count=24)", len(spec.Devices))
	}
	n := &netCalc{spec: spec}
	idx := map[string]int{}
	for i, d := range spec.Devices {
		d.Type = netType(d.Type)
		if strings.TrimSpace(d.ID) == "" {
			d.ID = fmt.Sprintf("%s%d", d.Type, i+1)
		}
		if _, dup := idx[strings.ToLower(d.ID)]; dup {
			return nil, fmt.Errorf("الـid «%s» مكرر", d.ID)
		}
		if d.Count <= 0 {
			d.Count = 1
		}
		if d.Count > 500 {
			d.Count = 500
		}
		if d.PoE == 0 {
			d.PoE = defaultPoE(d.Type)
		}
		if d.Link == "" {
			d.Link = "cat6"
		}
		d.Link = strings.ToLower(d.Link)
		if isSwitch(d.Type) && d.Ports == 0 {
			d.Ports = map[string]int{"core_switch": 24, "switch": 24, "poe_switch": 16}[d.Type]
		}
		if d.Type == "poe_switch" && d.PoEBudget == 0 {
			d.PoEBudget = float64(d.Ports) * 15
			if d.Ports >= 24 {
				d.PoEBudget = 370
			}
		}
		idx[strings.ToLower(d.ID)] = i
		n.nodes = append(n.nodes, &netNode{NetDevice: d, parent: -1})
	}
	for i, nd := range n.nodes {
		up := strings.ToLower(strings.TrimSpace(nd.Uplink))
		if up == "" {
			n.roots = append(n.roots, i)
			continue
		}
		j, ok := idx[up]
		if !ok {
			n.warn = append(n.warn, fmt.Sprintf("«%s» مربوط بـ«%s» وهو مو موجود — رسمته بلا ربط", nd.ID, nd.Uplink))
			n.roots = append(n.roots, i)
			continue
		}
		nd.parent = j
		n.nodes[j].kids = append(n.nodes[j].kids, i)
	}
	// دوائر
	for i := range n.nodes {
		seen := map[int]bool{}
		for k := i; k >= 0; k = n.nodes[k].parent {
			if seen[k] {
				return nil, fmt.Errorf("ربط دائري عند «%s» — كل جهاز إله uplink واحد للأعلى", n.nodes[i].ID)
			}
			seen[k] = true
		}
	}
	// الأعماق + المنافذ والـPoE
	var walk func(i, d int)
	walk = func(i, d int) {
		nd := n.nodes[i]
		nd.depth = d
		if d > n.maxD {
			n.maxD = d
		}
		// الأجهزة الطرفية بالأول، السويجات بعدين (الشجرة أرتب)
		sort.SliceStable(nd.kids, func(a, b int) bool {
			return len(n.nodes[nd.kids[a]].kids) > len(n.nodes[nd.kids[b]].kids)
		})
		for _, k := range nd.kids {
			walk(k, d+1)
			kn := n.nodes[k]
			if kn.Link != "wireless" {
				nd.used += kn.Count
			}
			nd.poeUsed += kn.PoE * float64(kn.Count)
		}
	}
	for _, r := range n.roots {
		walk(r, 0)
	}
	for _, nd := range n.nodes {
		if !isSwitch(nd.Type) {
			continue
		}
		total := nd.used
		if nd.parent >= 0 {
			total++
		}
		if nd.Ports > 0 && total > nd.Ports {
			n.warn = append(n.warn, fmt.Sprintf("%s: المنافذ المطلوبة %d أكثر من %d — كبّر السويج أو ضيف سويج", nd.ID, total, nd.Ports))
		}
		if nd.poeUsed > 0 && nd.Type != "poe_switch" && nd.PoEBudget == 0 {
			n.warn = append(n.warn, fmt.Sprintf("%s: عليه أجهزة PoE (%.0f واط) وهو مو سويج PoE — غيّر النوع لـpoe_switch أو ضيف حاقن", nd.ID, nd.poeUsed))
		}
		if nd.PoEBudget > 0 && nd.poeUsed > nd.PoEBudget*0.8 {
			lvl := "قريب من الحد (٨٠٪)"
			if nd.poeUsed > nd.PoEBudget {
				lvl = "يتجاوز الميزانية"
			}
			n.warn = append(n.warn, fmt.Sprintf("%s: استهلاك PoE %.0f من %.0f واط — %s", nd.ID, nd.poeUsed, nd.PoEBudget, lvl))
		}
	}
	// VLAN + IP
	used := map[int]bool{}
	for _, nd := range n.nodes {
		if nd.VLAN == 0 {
			nd.VLAN = defaultVLAN(nd.Type)
		}
		used[nd.VLAN] = true
		if nd.Type == "ap" {
			used[20], used[40] = true, true
		}
	}
	if len(spec.VLANs) > 0 {
		n.vlans = spec.VLANs
	} else {
		ids := []int{}
		for v := range used {
			if v > 0 && v < 4095 && v != 1 {
				ids = append(ids, v)
			}
		}
		sort.Ints(ids)
		for _, v := range ids {
			nm := vlanNames[v]
			if nm[0] == "" {
				nm = [2]string{fmt.Sprintf("VLAN%d", v), ""}
			}
			n.vlans = append(n.vlans, VLAN{ID: v, Name: nm[0], Purpose: nm[1]})
		}
	}
	for i := range n.vlans {
		v := &n.vlans[i]
		if v.Subnet == "" && v.ID < 256 {
			v.Subnet = fmt.Sprintf("192.168.%d.0/24", v.ID)
		}
		if v.Gateway == "" && v.ID < 256 {
			v.Gateway = fmt.Sprintf("192.168.%d.1", v.ID)
		}
	}
	next := map[int]int{}
	for _, nd := range n.nodes {
		if nd.IP != "" || nd.Type == "isp" || nd.Type == "patch" || nd.Type == "ups" || nd.Type == "ont" || nd.Type == "modem" {
			continue
		}
		if nd.VLAN >= 256 {
			continue
		}
		start := 10
		if isSwitch(nd.Type) || nd.Type == "router" || nd.Type == "firewall" || nd.Type == "nvr" || nd.Type == "server" {
			start = 2
		}
		if next[nd.VLAN] < start {
			next[nd.VLAN] = start
		}
		if nd.Type == "router" || nd.Type == "firewall" {
			nd.IP = fmt.Sprintf("192.168.%d.1", nd.VLAN)
			continue
		}
		a := next[nd.VLAN]
		if nd.Count > 1 {
			nd.IP = fmt.Sprintf("192.168.%d.%d–%d", nd.VLAN, a, a+nd.Count-1)
		} else {
			nd.IP = fmt.Sprintf("192.168.%d.%d", nd.VLAN, a)
		}
		next[nd.VLAN] = a + nd.Count
		if next[nd.VLAN] > 254 {
			n.warn = append(n.warn, fmt.Sprintf("VLAN %d: الأجهزة أكثر من /24 — كبّر الشبكة لـ/23", nd.VLAN))
		}
	}
	return n, nil
}

func linkStyle(l string) (Style, string) {
	switch {
	case strings.Contains(l, "fib") || strings.Contains(l, "sfp") || strings.Contains(l, "فايبر"):
		return Style{Stroke: FiberOr, Width: 0.7}, "Fiber"
	case strings.Contains(l, "wire") || strings.Contains(l, "wifi") || strings.Contains(l, "radio") || strings.Contains(l, "لاسلكي"):
		return Style{Stroke: WiFiPu, Width: 0.45, Dash: "1.6 1"}, "Wireless"
	case strings.Contains(l, "coax"):
		return Style{Stroke: Gray, Width: 0.45}, "Coax"
	case strings.Contains(l, "6a"):
		return Style{Stroke: DataBl, Width: 0.55}, "Cat6A"
	}
	return Style{Stroke: DataBl, Width: 0.4}, "Cat6"
}

// Network يرسم مخطط الشبكة (ورقتين: الطوبولوجيا، والرك مع العناوين والمواد).
func Network(spec NetSpec) (*Doc, error) {
	n, err := newNet(spec)
	if err != nil {
		return nil, err
	}
	titleAr := spec.TitleAr
	if titleAr == "" {
		titleAr = "مخطط الشبكة والكاميرات"
	}
	titleEn := spec.Title
	if titleEn == "" {
		titleEn = "Network & CCTV Topology"
	}
	no := spec.DrawingNo
	if no == "" {
		no = "AMU-NW-10"
	}
	d := &Doc{Kind: "network", Title: titleAr}
	d.Sheets = append(d.Sheets, n.topology(TitleInfo{Project: spec.Project, TitleEn: titleEn, TitleAr: titleAr, DrawingNo: no, Scale: "NTS", Sheet: "1 / 2", Discipline: "NW"}))
	d.Sheets = append(d.Sheets, n.rackSheet(TitleInfo{Project: spec.Project, TitleEn: "Rack Elevation, IP Plan & BOM", TitleAr: "الرك وخطة العناوين والمواد", DrawingNo: no + "B", Scale: "NTS", Sheet: "2 / 2", Discipline: "NW"}))
	d.Warnings = n.warn
	total, cams, aps, poe := 0, 0, 0, 0.0
	for _, nd := range n.nodes {
		total += nd.Count
		if isCam(nd.Type) {
			cams += nd.Count
		}
		if nd.Type == "ap" {
			aps += nd.Count
		}
		poe += nd.PoE * float64(nd.Count)
	}
	d.Summary = []string{fmt.Sprintf("%d جهاز (%d كاميرا، %d أكسس بوينت)، %d VLAN، استهلاك PoE الكلي ≈ %.0f واط", total, cams, aps, len(n.vlans), poe)}
	return d, nil
}

func (n *netCalc) topology(info TitleInfo) *Canvas {
	sh := NewSheet(info)
	c := sh.Canvas
	c.DefineLayer("N-DEVC", 5, "devices")
	c.DefineLayer("N-LINK", 4, "links")
	c.DefineLayer("N-TEXT", 7, "labels")
	x0, y0, w := 32.0, 24.0, 366.0
	h := 178.0
	// عرض كل ورقة = ١، والأب = مجموع أولاده
	var leaves func(i int) float64
	leaves = func(i int) float64 {
		nd := n.nodes[i]
		if len(nd.kids) == 0 {
			nd.leaves = 1
			return 1
		}
		s := 0.0
		for _, k := range nd.kids {
			s += leaves(k)
		}
		nd.leaves = s
		return s
	}
	tot := 0.0
	for _, r := range n.roots {
		tot += leaves(r)
	}
	slot := w / tot
	s := math.Min(1, math.Max(0.55, slot/22))
	tier := math.Min(42, h/float64(n.maxD+1))
	var place func(i int, left float64)
	place = func(i int, left float64) {
		nd := n.nodes[i]
		nd.x = left + nd.leaves*slot/2
		nd.y = y0 + 8 + tier*float64(nd.depth)
		l := left
		for _, k := range nd.kids {
			place(k, l)
			l += n.nodes[k].leaves * slot
		}
	}
	l := x0
	for _, r := range n.roots {
		place(r, l)
		l += n.nodes[r].leaves * slot
	}
	// الطبقات (خلفية)
	tiers := map[int]string{}
	for _, nd := range n.nodes {
		t := ""
		switch {
		case nd.Type == "isp" || nd.Type == "ont" || nd.Type == "modem":
			t = "WAN / مزوّد الخدمة"
		case nd.Type == "router" || nd.Type == "firewall" || nd.Type == "wifi_router":
			t = "EDGE / الحماية والتوجيه"
		case nd.Type == "core_switch":
			t = "CORE / القلب"
		case isSwitch(nd.Type):
			t = "ACCESS / التوزيع"
		default:
			t = "ENDPOINTS / الأجهزة"
		}
		if _, ok := tiers[nd.depth]; !ok {
			tiers[nd.depth] = t
		}
	}
	for dd := 0; dd <= n.maxD; dd++ {
		yy := y0 + 8 + tier*float64(dd)
		if dd%2 == 0 {
			c.Rect("N-TEXT", 25, yy-tier/2, 380, tier, Style{Fill: "#f7f9fc"})
		}
		c.Text("N-TEXT", 27, yy-tier/2+3.4, tiers[dd], TextStyle{Size: 1.9, Bold: true, Color: Gray})
	}
	// التسميات أول (حتى الوصلة تبدي من تحتها)
	type lbl struct {
		x, y float64
		s    string
		ts   TextStyle
		node *netNode
	}
	labels := []lbl{}
	for _, nd := range n.nodes {
		name := nd.Name
		if name == "" {
			name = netTypeEn[nd.Type]
			if name == "" {
				name = nd.Type
			}
		}
		lw := math.Max(slot-1, 14)
		yy := nd.y + 6.6*s + 2
		labels = append(labels, lbl{nd.x, yy, Fit(strings.ToUpper(nd.ID)+" · "+name, 1.75, lw), TextStyle{Size: 1.75, Bold: true, Anchor: "middle", Color: Navy}, nd})
		sub := []string{}
		if nd.Model != "" {
			sub = append(sub, nd.Model)
		}
		if isSwitch(nd.Type) {
			ports := fmt.Sprintf("%d/%d ports", nd.used+map[bool]int{true: 1}[nd.parent >= 0], nd.Ports)
			if nd.PoEBudget > 0 {
				ports += fmt.Sprintf(" · PoE %.0f/%.0fW", nd.poeUsed, nd.PoEBudget)
			}
			sub = append(sub, ports)
		}
		if nd.IP != "" {
			sub = append(sub, fmt.Sprintf("V%d · %s", nd.VLAN, nd.IP))
		}
		if nd.Location != "" {
			sub = append(sub, nd.Location)
		}
		for _, sline := range sub {
			yy += 2.3
			labels = append(labels, lbl{nd.x, yy, Fit(sline, 1.5, lw), TextStyle{Size: 1.5, Anchor: "middle", Color: Gray}, nd})
		}
		nd.bottom = yy + 1.2
	}
	// الوصلات (مربّعة: نازل من تحت التسمية، أفقي، نازل)
	for _, nd := range n.nodes {
		if nd.parent < 0 {
			continue
		}
		p := n.nodes[nd.parent]
		st, lbl := linkStyle(nd.Link)
		ym := math.Max(p.y+tier*0.52, p.bottom+2)
		if lim := nd.y - 6*s - 4; ym > lim {
			ym = lim
		}
		pts := []Pt{{p.x, p.bottom}, {p.x, ym}, {nd.x, ym}, {nd.x, nd.y - 6*s}}
		c.Poly("N-LINK", pts, false, st)
		txt := lbl
		if nd.Speed != "" {
			txt += " " + nd.Speed
		}
		if nd.Count > 1 && nd.Link != "wireless" {
			txt = fmt.Sprintf("%d× %s", nd.Count, txt)
		}
		c.Text("N-LINK", nd.x+1, nd.y-6*s-1.2, txt, TextStyle{Size: 1.6, Color: st.Stroke})
	}
	// الأجهزة — كل جهاز بتسمياته بلوك واحد بالـDXF (يتحرك ككتلة ومعلوماته تنعدّ)
	for _, nd := range n.nodes {
		c.BeginBlock(nd.ID, "N-DEVC", Pt{nd.x, nd.y}, n.attrs(nd))
		DeviceIcon(c, nd.Type, nd.x, nd.y, s)
		if nd.Count > 1 {
			bx := nd.x + 7*s
			c.Circle("N-DEVC", bx, nd.y-4.2*s, 2.6, Style{Fill: DCRed, Solid: true})
			c.Text("N-DEVC", bx, nd.y-4.2*s, fmt.Sprintf("×%d", nd.Count), TextStyle{Size: 1.7, Bold: true, Anchor: "middle", Middle: true, Color: "#ffffff"})
		}
		for _, l := range labels {
			if l.node == nd {
				c.Text("N-TEXT", l.x, l.y, l.s, l.ts)
			}
		}
		c.EndBlock()
	}
	// الدليل والملاحظات
	bx, by, bw, _ := sh.Bottom()
	lw := 92.0
	items := []LegendItem{
		{func(c *Canvas, x, y float64) {
			c.Line("N-LINK", x, y+2.6, x+8, y+2.6, Style{Stroke: FiberOr, Width: 0.7})
		}, "Fiber OM3/OS2 / فايبر"},
		{func(c *Canvas, x, y float64) {
			c.Line("N-LINK", x, y+2.6, x+8, y+2.6, Style{Stroke: DataBl, Width: 0.4})
		}, "Cat6 U/UTP / كيبل شبكة"},
		{func(c *Canvas, x, y float64) {
			c.Line("N-LINK", x, y+2.6, x+8, y+2.6, Style{Stroke: WiFiPu, Width: 0.45, Dash: "1.6 1"})
		}, "Wireless / لاسلكي"},
		{func(c *Canvas, x, y float64) {
			c.Circle("N-DEVC", x+4, y+2.6, 2.2, Style{Fill: DCRed})
			c.Text("N-DEVC", x+4, y+2.6, "×n", TextStyle{Size: 1.5, Bold: true, Anchor: "middle", Middle: true, Color: "#ffffff"})
		}, "Quantity / العدد"},
	}
	c.Legend("N-TEXT", bx+bw-lw, by, lw, items, 2)
	notes := []string{
		"Logical topology — not to scale. Physical routes per the floor layout drawings.",
		"Horizontal cabling Cat6 U/UTP to TIA-568, ≤ 90 m permanent link; backbone fiber between buildings/floors.",
		"VLANs: management, staff data, CCTV and guest Wi-Fi isolated; inter-VLAN routing at the core/firewall.",
		"PoE budget per switch ≤ 80% of rated; UPS on rack and PoE switches (≥ 15 min).",
		"Generated by Matrix — for design review; to be checked by the engineer.",
	}
	c.Notes("N-TEXT", bx, by, bw-lw-6, "NOTES / ملاحظات", notes, 1.75)
	return c
}

// attrs معلومات الجهاز ببلوك الأوتوكاد.
func (n *netCalc) attrs(nd *netNode) [][2]string {
	a := [][2]string{{"ID", nd.ID}, {"TYPE", nd.Type}}
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			a = append(a, [2]string{k, v})
		}
	}
	add("NAME", nd.Name)
	add("MODEL", nd.Model)
	if nd.Count > 1 {
		add("QTY", fmt.Sprintf("%d", nd.Count))
	}
	add("IP", nd.IP)
	if nd.VLAN > 0 {
		add("VLAN", fmt.Sprintf("%d", nd.VLAN))
	}
	if nd.parent >= 0 {
		add("UPLINK", n.nodes[nd.parent].ID)
		add("LINK", nd.Link)
	}
	add("LOCATION", nd.Location)
	return a
}

func (n *netCalc) rackSheet(info TitleInfo) *Canvas {
	sh := NewSheet(info)
	c := sh.Canvas
	c.DefineLayer("N-RACK", 5, "rack")
	c.DefineLayer("N-TEXT", 7, "tables")
	// الرك: الأجهزة الي تنركّب (راوتر، فايروول، سويجات، NVR، سيرفر، UPS) + باچ بانل لكل سويج أكسس
	type ru struct {
		label string
		u     int
		fill  string
		kind  string
	}
	units := []ru{}
	cats := 0
	for _, nd := range n.nodes {
		if !isSwitch(nd.Type) {
			continue
		}
		for _, k := range nd.kids {
			kn := n.nodes[k]
			if kn.Link != "wireless" && !strings.Contains(kn.Link, "fib") && !isSwitch(kn.Type) {
				cats += kn.Count
			}
		}
	}
	add := func(t string, f func(nd *netNode) bool, u int, fill string) {
		for _, nd := range n.nodes {
			if !f(nd) {
				continue
			}
			uu := u
			if nd.RackU > 0 {
				uu = nd.RackU
			}
			lbl := strings.ToUpper(nd.ID)
			if nd.Model != "" {
				lbl += " · " + nd.Model
			} else if e := netTypeEn[nd.Type]; e != "" {
				lbl += " · " + e
			}
			for k := 0; k < nd.Count && k < 4; k++ {
				units = append(units, ru{lbl, uu, fill, t})
			}
		}
	}
	add("edge", func(nd *netNode) bool { return nd.Type == "ont" || nd.Type == "modem" }, 1, "#eef5ff")
	add("edge", func(nd *netNode) bool { return nd.Type == "router" || nd.Type == "firewall" }, 1, "#fdecea")
	units = append(units, ru{"Cable manager 1U", 1, "#f2f2f2", "cm"})
	add("core", func(nd *netNode) bool { return nd.Type == "core_switch" }, 1, "#e7f0fd")
	pp := int(math.Ceil(float64(cats) / 24))
	for i := 0; i < pp; i++ {
		units = append(units, ru{fmt.Sprintf("Patch panel Cat6 24P #%d", i+1), 1, "#ffffff", "pp"})
		units = append(units, ru{"Cable manager 1U", 1, "#f2f2f2", "cm"})
	}
	add("sw", func(nd *netNode) bool { return nd.Type == "switch" || nd.Type == "poe_switch" }, 1, "#e7f0fd")
	add("srv", func(nd *netNode) bool { return nd.Type == "nvr" }, 2, "#f3e8fd")
	add("srv", func(nd *netNode) bool { return nd.Type == "server" }, 2, "#f3e8fd")
	units = append(units, ru{"PDU 8-way", 1, "#fff6e0", "pdu"})
	hasUPS := false
	for _, nd := range n.nodes {
		if nd.Type == "ups" {
			hasUPS = true
		}
	}
	if hasUPS {
		add("ups", func(nd *netNode) bool { return nd.Type == "ups" }, 2, "#fff0d6")
	} else {
		units = append(units, ru{"UPS 2kVA rack (proposed)", 2, "#fff0d6", "ups"})
	}
	usedU := 0
	for _, u := range units {
		usedU += u.u
	}
	sizes := []int{9, 12, 15, 22, 27, 32, 42, 47}
	rackU := 47
	for _, sz := range sizes {
		if float64(usedU)*1.3 <= float64(sz) {
			rackU = sz
			break
		}
	}
	if usedU > 47 {
		n.warn = append(n.warn, fmt.Sprintf("الرك يحتاج %dU — أكثر من رك 47U، قسّمه على رَكّين", usedU))
	}
	uh := math.Min(4.4, 176/float64(rackU))
	rw := uh * 482.6 / 44.45
	rx, ry := 40.0, 30.0
	rh := uh * float64(rackU)
	c.Text("N-RACK", rx+rw/2, ry-8, fmt.Sprintf("RACK ELEVATION %dU 19\"", rackU), TextStyle{Size: 2.6, Bold: true, Anchor: "middle", Color: Navy})
	c.Text("N-RACK", rx+rw/2, ry-4, fmt.Sprintf("Used %dU · Spare %dU", usedU, rackU-usedU), TextStyle{Size: 2, Anchor: "middle", Color: Gray})
	c.Rect("N-RACK", rx-4, ry-1.5, rw+8, rh+3, Style{Stroke: Ink, Width: 0.6, Fill: "#2b2f36", Solid: true})
	c.Rect("N-RACK", rx, ry, rw, rh, Style{Stroke: Ink, Width: 0.2, Fill: "#ffffff"})
	for i := 0; i <= rackU; i++ {
		yy := ry + float64(i)*uh
		c.Line("N-RACK", rx, yy, rx+rw, yy, Style{Stroke: "#e1e5ea", Width: 0.1})
		if i < rackU {
			c.Text("N-RACK", rx-5.2, yy+uh*0.7, fmt.Sprint(rackU-i), TextStyle{Size: math.Min(1.6, uh*0.5), Anchor: "end", Color: "#c9d0d8"})
		}
	}
	yy := ry
	for _, u := range units {
		hh := float64(u.u) * uh
		c.Rect("N-RACK", rx+0.6, yy+0.15, rw-1.2, hh-0.3, Style{Stroke: Navy, Width: 0.25, Fill: u.fill})
		if u.kind == "pp" || u.kind == "sw" || u.kind == "core" {
			for p := 0; p < 24; p++ {
				px := rx + 4 + float64(p%12)*(rw-14)/12
				py := yy + hh*0.25 + float64(p/12)*hh*0.32
				c.Rect("N-RACK", px, py, (rw-14)/12*0.7, hh*0.22, Style{Stroke: "#8a949e", Width: 0.08, Fill: "#dfe5ec"})
			}
		}
		c.Line("N-RACK", rx+rw+4.2, yy+hh/2, rx+rw+6.5, yy+hh/2, Style{Stroke: Gray, Width: 0.15})
		c.Text("N-RACK", rx+rw+7.2, yy+hh/2, Fit(u.label, 1.8, 60), TextStyle{Size: 1.8, Middle: true, Color: Ink})
		c.Text("N-RACK", rx+rw-1.5, yy+hh/2, fmt.Sprintf("%dU", u.u), TextStyle{Size: math.Min(1.5, hh*0.45), Anchor: "end", Middle: true, Color: Gray})
		yy += hh
	}
	// جدول VLAN
	tx := 160.0
	tw := 245.0
	rows := [][]string{}
	for _, v := range n.vlans {
		rows = append(rows, []string{fmt.Sprint(v.ID), v.Name, v.Subnet, v.Gateway, v.Purpose})
	}
	y := 22.0
	h := c.Table("N-TEXT", tx, y, "VLAN PLAN / خطة الشبكات المنطقية (مقترحة)", []Col{{"VLAN", 14, "middle"}, {"Name", 26, "start"}, {"Subnet", 40, "start"}, {"Gateway", 34, "start"}, {"Purpose / الغرض", tw - 114, "start"}}, rows, 4, 1.8)
	y += h + 5
	// خطة العناوين
	rows = [][]string{}
	for _, nd := range n.nodes {
		if nd.Type == "isp" || nd.Type == "patch" {
			continue
		}
		up := strings.ToUpper(nd.Uplink)
		_, lk := linkStyle(nd.Link)
		if nd.Uplink == "" {
			lk = ""
		}
		name := nd.Name
		if name == "" {
			name = netTypeAr[nd.Type]
		}
		rows = append(rows, []string{strings.ToUpper(nd.ID), fmt.Sprint(nd.Count), name, fmt.Sprintf("%d", nd.VLAN), nd.IP, strings.TrimSpace(up + " " + lk)})
	}
	maxRows := int((150 - y) / 3.8)
	if maxRows < 4 {
		maxRows = 4
	}
	if len(rows) > maxRows {
		rows = append(rows[:maxRows-1], []string{"…", "", fmt.Sprintf("+%d", len(rows)-maxRows+1), "", "", ""})
	}
	h = c.Table("N-TEXT", tx, y, "IP PLAN / خطة العناوين", []Col{{"ID", 24, "start"}, {"Qty", 10, "middle"}, {"Device / الجهاز", 66, "start"}, {"VLAN", 12, "middle"}, {"IP", 58, "start"}, {"Uplink / الربط", tw - 170, "start"}}, rows, 3.8, 1.7)
	y += h + 5
	// المواد
	bom := map[string]int{}
	order := []string{}
	for _, nd := range n.nodes {
		if nd.Type == "isp" {
			continue
		}
		k := netTypeEn[nd.Type]
		if k == "" {
			k = nd.Type
		}
		if nd.Model != "" {
			k += " — " + nd.Model
		}
		if isSwitch(nd.Type) {
			k += fmt.Sprintf(" %dP", nd.Ports)
		}
		if _, ok := bom[k]; !ok {
			order = append(order, k)
		}
		bom[k] += nd.Count
	}
	if pp > 0 {
		order = append(order, "Patch panel Cat6 24P + cable managers")
		bom["Patch panel Cat6 24P + cable managers"] = pp
	}
	order = append(order, fmt.Sprintf("Rack cabinet %dU 19\" + PDU", rackU))
	bom[fmt.Sprintf("Rack cabinet %dU 19\" + PDU", rackU)] = 1
	if cats > 0 {
		k := "Cat6 U/UTP cable box 305 m (≈45 m/run avg)"
		order = append(order, k)
		bom[k] = int(math.Ceil(float64(cats) * 45 / 305))
		k2 := "RJ45 Cat6 keystone + patch cords"
		order = append(order, k2)
		bom[k2] = cats
	}
	rows = [][]string{}
	for i, k := range order {
		rows = append(rows, []string{fmt.Sprint(i + 1), k, fmt.Sprint(bom[k])})
	}
	rh2 := math.Max(3.0, math.Min(3.8, (212-y-9)/float64(len(rows))))
	if fit := int((212 - y - 9) / rh2); len(rows) > fit && fit > 3 {
		rows = append(rows[:fit-1], []string{"…", fmt.Sprintf("+%d more — see Matrix summary", len(rows)-fit+1), ""})
	}
	c.Table("N-TEXT", tx, y, "BILL OF MATERIALS / جدول المواد", []Col{{"#", 8, "middle"}, {"Item / المادة", tw - 28, "start"}, {"Qty", 20, "middle"}}, rows, rh2, 1.7)
	bx, by, bw, _ := sh.Bottom()
	notes := []string{
		"Rack layout top-down: edge → core → patch/cable managers → access switches → NVR/servers → PDU → UPS (heaviest at bottom).",
		"IP addresses proposed where not given: gateway .1, network devices from .2, endpoints from .10.",
		"Label every cable both ends (TIA-606); test and certify each permanent link.",
		"Generated by Matrix — for design review; to be checked by the engineer.",
	}
	c.Notes("N-TEXT", bx, by, bw, "NOTES / ملاحظات", notes, 1.75)
	return c
}
