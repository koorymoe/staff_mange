package drawing

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

// ═══ المستند: ورقة أو أكثر + تضمين الخط واللوغو بالعرض ═══

const logoPlaceholder = "__LOGO__"

var (
	//go:embed assets/logo.png
	logoPNG []byte
	//go:embed assets/tajawal-400-arabic.woff2
	font400ar []byte
	//go:embed assets/tajawal-400-latin.woff2
	font400la []byte
	//go:embed assets/tajawal-700-arabic.woff2
	font700ar []byte
	//go:embed assets/tajawal-700-latin.woff2
	font700la []byte
)

// Doc مخطط جاهز: أوراق SVG + تحذيرات الفحص + ملخص يرجع لماتركس.
type Doc struct {
	Kind     string
	Title    string
	Sheets   []*Canvas
	Warnings []string
	Summary  []string
}

func fontFace(weight string, data []byte, rng string) string {
	return "@font-face{font-family:'Tajawal';font-weight:" + weight + ";src:url(data:font/woff2;base64," +
		base64.StdEncoding.EncodeToString(data) + ") format('woff2');unicode-range:" + rng + "}"
}

const (
	rngAr = "U+0600-06FF,U+0750-077F,U+08A0-08FF,U+200C-200E,U+FB50-FDFF,U+FE70-FEFC"
	rngLa = "U+0000-00FF,U+0131,U+0152-0153,U+02C6,U+02DA,U+02DC,U+2000-206F,U+20AC,U+2122,U+2190-2193,U+2212,U+2215"
)

var embeddedDefs = func() string {
	return "<style>" + fontFace("400", font400ar, rngAr) + fontFace("400", font400la, rngLa) +
		fontFace("700", font700ar, rngAr) + fontFace("700", font700la, rngLa) + "</style>"
}()

// SVGs أوراق المستند كنصوص SVG خام (بلا خط مضمّن — للحفظ).
func (d *Doc) SVGs() []string {
	out := make([]string, 0, len(d.Sheets))
	for _, s := range d.Sheets {
		out = append(out, s.SVG(""))
	}
	return out
}

// Embed يضمّن الخط واللوغو بـSVG محفوظ — حتى يطلع نفس الشكل بأي جهاز وبالطباعة،
// ولما ينفتح كصورة (<img>) الي ما تقرا خطوط الصفحة.
func Embed(svg string) string {
	logo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG)
	svg = strings.Replace(svg, `href="`+logoPlaceholder+`"`, `href="`+logo+`"`, -1)
	return strings.Replace(svg, "<defs>", "<defs>"+embeddedDefs, 1)
}

// DXF المستند كله بملف واحد: الأوراق جنب بعض (كل ورقة تزحف ٤٥٠ ملم × المقياس).
func (d *Doc) DXF() string {
	if len(d.Sheets) == 0 {
		return ""
	}
	if len(d.Sheets) == 1 {
		return d.Sheets[0].DXF()
	}
	base := d.Sheets[0]
	all := NewCanvas(base.W, base.H)
	all.DXFScale = base.DXFScale
	gap := base.W + 30
	for i, s := range d.Sheets {
		for _, l := range s.layers {
			all.DefineLayer(l.Name, l.Color, l.Desc)
		}
		dx := gap * float64(i)
		off := len(all.blocks)
		for _, bl := range s.blocks {
			bl.base = Pt{bl.base.X + dx, bl.base.Y}
			all.blocks = append(all.blocks, bl)
		}
		for _, it := range s.items {
			cp := it
			cp.pts = make([]Pt, len(it.pts))
			for k, p := range it.pts {
				cp.pts[k] = Pt{p.X + dx, p.Y}
			}
			cp.c = Pt{it.c.X + dx, it.c.Y}
			if cp.grp > 0 {
				cp.grp += off
			}
			all.items = append(all.items, cp)
		}
	}
	all.W = gap*float64(len(d.Sheets)-1) + base.W
	return all.DXF()
}
