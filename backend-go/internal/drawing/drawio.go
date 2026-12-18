package drawing

import (
	"encoding/xml"
	"fmt"
	"html"
	"strings"
)

// ═══ 🔗 draw.io (ع 12-18) — مخطط الشبكة كملف يتعدّل ═══
// ينفتح بـdraw.io / diagrams.net (ويب ومكتبي وVS Code)، كل جهاز بأيقونة الشبكات
// الرسمية بالبرنامج (mxgraph.networks) وكل وصلة تتحرك ويا الجهاز. ومن هناك:
// File › Export as › VSDX للـVisio، أو PDF/PNG. صفحتين: الطوبولوجيا، وخطة العناوين.

// أسماء الأشكال ومقاساتها من مكتبة draw.io نفسها (Sidebar-Network.js).
var drawioShape = map[string]struct {
	name string
	w, h float64
}{
	"isp": {"cloud", 90, 50}, "ont": {"modem", 100, 30}, "modem": {"modem", 100, 30},
	"router": {"router", 100, 30}, "wifi_router": {"wireless_modem", 100, 85}, "firewall": {"firewall", 100, 100},
	"core_switch": {"switch", 100, 30}, "switch": {"switch", 100, 30}, "poe_switch": {"switch", 100, 30},
	"ap": {"wireless_hub", 100, 85}, "camera": {"security_camera", 100, 75}, "dome": {"security_camera", 100, 75},
	"ptz": {"security_camera", 100, 75}, "nvr": {"nas_filer", 100, 35}, "server": {"server", 90, 100},
	"pc": {"pc", 100, 70}, "laptop": {"laptop", 100, 55}, "printer": {"printer", 100, 100}, "phone": {"phone_2", 100, 90},
	"tv": {"monitor", 80, 65}, "ups": {"ups_small", 70, 100}, "patch": {"patch_panel", 100, 35}, "controller": {"biometric_reader", 60, 100},
}

func xmlAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), `"`, "&quot;")
}

// NetworkDrawio مخطط الشبكة كملف draw.io.
func NetworkDrawio(spec NetSpec) ([]byte, error) {
	n, err := newNet(spec)
	if err != nil {
		return nil, err
	}
	titleAr := firstNonBlank(spec.TitleAr, "مخطط الشبكة والكاميرات")
	titleEn := firstNonBlank(spec.Title, "Network & CCTV Topology")
	n.topology(TitleInfo{Project: spec.Project, TitleEn: titleEn, TitleAr: titleAr, Scale: "NTS", Discipline: "NW"}) // يحسب المواقع
	const k = 4.2                                                                                                    // ملم الورقة ← بكسل draw.io
	cells := []string{}
	cell := func(s string) { cells = append(cells, s) }
	head := fmt.Sprintf(`<b>%s</b><br>%s`, html.EscapeString(titleEn), html.EscapeString(titleAr))
	if spec.Project != "" {
		head += "<br><font color=\"#6b7480\">" + html.EscapeString(spec.Project) + "</font>"
	}
	cell(fmt.Sprintf(`<mxCell id="title" value="%s" style="text;html=1;align=left;verticalAlign=top;fontSize=16;fontColor=#0b3d91;" vertex="1" parent="1"><mxGeometry x="20" y="10" width="620" height="70" as="geometry"/></mxCell>`, xmlAttr(head)))
	ids := map[*netNode]string{}
	for i, nd := range n.nodes {
		id := fmt.Sprintf("n%d", i)
		ids[nd] = id
		sh, ok := drawioShape[nd.Type]
		if !ok {
			sh = drawioShape["server"]
		}
		// الأيقونات بعرض ٦٠ بكسل تقريباً مع الحفاظ على النسبة
		sc := 60 / sh.w
		if sh.h*sc > 62 {
			sc = 62 / sh.h
		}
		w, h := sh.w*sc, sh.h*sc
		x, y := (nd.x-25)*k-w/2, (nd.y-15)*k+40-h/2
		name := nd.Name
		if name == "" {
			name = firstNonBlank(netTypeEn[nd.Type], nd.Type)
		}
		lbl := "<b>" + html.EscapeString(strings.ToUpper(nd.ID)) + "</b> · " + html.EscapeString(name)
		if nd.Count > 1 {
			lbl += fmt.Sprintf(` <font color="#c62828"><b>×%d</b></font>`, nd.Count)
		}
		sub := []string{}
		if nd.Model != "" {
			sub = append(sub, nd.Model)
		}
		if isSwitch(nd.Type) && nd.Ports > 0 {
			ps := fmt.Sprintf("%d/%d ports", nd.used+map[bool]int{true: 1}[nd.parent >= 0], nd.Ports)
			if nd.PoEBudget > 0 {
				ps += fmt.Sprintf(" · PoE %.0f/%.0fW", nd.poeUsed, nd.PoEBudget)
			}
			sub = append(sub, ps)
		}
		if nd.IP != "" {
			sub = append(sub, fmt.Sprintf("VLAN %d · %s", nd.VLAN, nd.IP))
		}
		if nd.Location != "" {
			sub = append(sub, nd.Location)
		}
		for _, s := range sub {
			lbl += `<br><font color="#6b7480" style="font-size:10px">` + html.EscapeString(s) + "</font>"
		}
		style := "shape=mxgraph.networks." + sh.name + ";html=1;outlineConnect=0;fillColor=#E3ECF8;strokeColor=#0b3d91;gradientColor=none;strokeWidth=1.5;" +
			"verticalLabelPosition=bottom;verticalAlign=top;labelPosition=center;align=center;fontSize=11;fontColor=#0b3d91;whiteSpace=wrap;"
		if isCam(nd.Type) {
			style = strings.Replace(style, "fillColor=#E3ECF8", "fillColor=#FDECEA", 1)
			style = strings.Replace(style, "strokeColor=#0b3d91", "strokeColor=#c62828", 1)
		}
		// معلومات الجهاز كخصائص (Edit Data بالبرنامج) — نفس بلوكات الأوتوكاد
		attrs := ""
		for _, a := range n.attrs(nd) {
			if a[0] == "ID" {
				continue
			}
			attrs += fmt.Sprintf(` %s="%s"`, strings.ToLower(a[0]), xmlAttr(a[1]))
		}
		cells = append(cells, fmt.Sprintf(`<object id="%s" label="%s"%s><mxCell style="%s" vertex="1" parent="1"><mxGeometry x="%.0f" y="%.0f" width="%.0f" height="%.0f" as="geometry"/></mxCell></object>`,
			id, xmlAttr(lbl), attrs, style, x, y, w, h))
	}
	for i, nd := range n.nodes {
		if nd.parent < 0 {
			continue
		}
		p := n.nodes[nd.parent]
		st, lbl := linkStyle(nd.Link)
		if nd.Speed != "" {
			lbl += " " + nd.Speed
		}
		if nd.Count > 1 && nd.Link != "wireless" {
			lbl = fmt.Sprintf("%d× %s", nd.Count, lbl)
		}
		style := fmt.Sprintf("edgeStyle=orthogonalEdgeStyle;rounded=0;html=1;endArrow=none;strokeColor=%s;strokeWidth=%.1f;fontSize=10;fontColor=%s;labelBackgroundColor=#ffffff;",
			st.Stroke, st.Width*4, st.Stroke)
		if st.Dash != "" {
			style += "dashed=1;"
		}
		cell(fmt.Sprintf(`<mxCell id="e%d" value="%s" style="%s" edge="1" parent="1" source="%s" target="%s"><mxGeometry relative="1" as="geometry"/></mxCell>`,
			i, xmlAttr(lbl), style, ids[p], ids[nd]))
	}
	page1 := strings.Join(cells, "")

	// ── الصفحة الثانية: VLANs وخطة العناوين ──
	var t strings.Builder
	t.WriteString(`<table border="1" cellpadding="4" style="border-collapse:collapse;font-size:11px;"><tr style="background:#0b3d91;color:#fff;"><th>VLAN</th><th>Name</th><th>Subnet</th><th>Gateway</th><th>Purpose</th></tr>`)
	for _, v := range n.vlans {
		fmt.Fprintf(&t, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>", v.ID, html.EscapeString(v.Name), html.EscapeString(v.Subnet), html.EscapeString(v.Gateway), html.EscapeString(v.Purpose))
	}
	t.WriteString(`</table>`)
	var ipT strings.Builder
	ipT.WriteString(`<table border="1" cellpadding="4" style="border-collapse:collapse;font-size:11px;"><tr style="background:#0b3d91;color:#fff;"><th>ID</th><th>Device</th><th>Model</th><th>Qty</th><th>VLAN</th><th>IP</th><th>Uplink</th></tr>`)
	rows := 0
	for _, nd := range n.nodes {
		up := ""
		if nd.parent >= 0 {
			up = n.nodes[nd.parent].ID
		}
		name := firstNonBlank(nd.Name, netTypeEn[nd.Type], nd.Type)
		vl := ""
		if nd.VLAN > 0 {
			vl = fmt.Sprintf("%d", nd.VLAN)
		}
		fmt.Fprintf(&ipT, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(nd.ID), html.EscapeString(name), html.EscapeString(nd.Model), max(nd.Count, 1), vl, html.EscapeString(nd.IP), html.EscapeString(up))
		rows++
	}
	ipT.WriteString(`</table>`)
	page2 := fmt.Sprintf(`<mxCell id="t1" value="%s" style="text;html=1;align=left;verticalAlign=top;fontSize=16;fontColor=#0b3d91;" vertex="1" parent="1"><mxGeometry x="20" y="10" width="600" height="40" as="geometry"/></mxCell>`,
		xmlAttr("<b>VLANs &amp; IP Plan</b> · خطة الشبكات المنطقية والعناوين"))
	page2 += fmt.Sprintf(`<mxCell id="t2" value="%s" style="text;html=1;align=left;verticalAlign=top;overflow=fill;" vertex="1" parent="1"><mxGeometry x="20" y="60" width="760" height="%d" as="geometry"/></mxCell>`,
		xmlAttr(t.String()), 30+26*len(n.vlans))
	page2 += fmt.Sprintf(`<mxCell id="t3" value="%s" style="text;html=1;align=left;verticalAlign=top;overflow=fill;" vertex="1" parent="1"><mxGeometry x="20" y="%d" width="760" height="%d" as="geometry"/></mxCell>`,
		xmlAttr(ipT.String()), 110+26*len(n.vlans), 30+26*rows)

	model := func(body string) string {
		return `<mxGraphModel dx="1200" dy="800" grid="1" gridSize="10" guides="1" tooltips="1" connect="1" arrows="1" fold="1" page="1" pageScale="1" pageWidth="1654" pageHeight="1169" math="0" shadow="0">` +
			`<root><mxCell id="0"/><mxCell id="1" parent="0"/>` + body + `</root></mxGraphModel>`
	}
	out := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<mxfile host="AMU" agent="AMU Matrix" version="24.0.0">` +
		`<diagram id="topology" name="Topology">` + model(page1) + `</diagram>` +
		`<diagram id="ipplan" name="VLAN &amp; IP Plan">` + model(page2) + `</diagram>` +
		`</mxfile>` + "\n"
	return []byte(out), nil
}
