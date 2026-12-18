package drawing

import (
	"bytes"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// DXFFile ملف الـDXF الي ينزل للمصمم: نص عربي بترميز ويندوز العربي (ANSI_1256) مع
// $DWGCODEPAGE — هيچ ملفات R12 العربية تنقرا صح بالأوتوكاد وBricsCAD وLibreCAD وDraftSight
// وبرامج الاستيراد (ريفت/سكتشاب). صيغة \U+XXXX وحدها الأوتوكاد يفهمها بس، وغيره
// يطلّعها رموز. الحرف الي ما إله مكان بالترميز يبقى \U+XXXX.
func DXFFile(dxf string) []byte {
	const ver = "$ACADVER\n1\nAC1009\n"
	if i := strings.Index(dxf, ver); i >= 0 && !strings.Contains(dxf, "$DWGCODEPAGE") {
		j := i + len(ver)
		dxf = dxf[:j] + "9\n$DWGCODEPAGE\n3\nANSI_1256\n" + dxf[j:]
	}
	enc := charmap.Windows1256
	var b bytes.Buffer
	b.Grow(len(dxf))
	for i := 0; i < len(dxf); {
		if dxf[i] == '\\' && i+7 <= len(dxf) && dxf[i+1] == 'U' && dxf[i+2] == '+' {
			if v, err := strconv.ParseUint(dxf[i+3:i+7], 16, 32); err == nil {
				if c, ok := enc.EncodeRune(rune(v)); ok {
					b.WriteByte(c)
					i += 7
					continue
				}
			}
		}
		b.WriteByte(dxf[i])
		i++
	}
	return b.Bytes()
}
