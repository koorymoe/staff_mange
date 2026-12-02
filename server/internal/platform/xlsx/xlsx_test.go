package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestWriteValidWorkbook(t *testing.T) {
	var buf bytes.Buffer
	err := Write(&buf,
		Sheet{Name: "الدوام: كانون/الأول", Header: []string{"الموظف", "الأيام", "التأخير"}, Rows: [][]any{{"عمر <&>", 22, 1.5}, {"=1+1", int64(3), nil}}},
		Sheet{Name: "", Header: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		files[f.Name] = string(b)
		// كل جزء XML لازم ينقرا
		if err := xml.Unmarshal(b, new(struct{})); err != nil {
			t.Errorf("%s مو XML صحيح: %v", f.Name, err)
		}
	}
	for _, want := range []string{"[Content_Types].xml", "xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml", "xl/styles.xml"} {
		if files[want] == "" {
			t.Errorf("ناقص %s", want)
		}
	}
	s1 := files["xl/worksheets/sheet1.xml"]
	if !strings.Contains(s1, `rightToLeft="1"`) || !strings.Contains(s1, "عمر &lt;&amp;&gt;") || !strings.Contains(s1, "<v>22</v>") || !strings.Contains(s1, "<v>1.5</v>") {
		t.Errorf("الورقة: %s", s1)
	}
	if !strings.Contains(s1, `t="inlineStr"`) || strings.Contains(s1, "<f>") {
		t.Error("النص اللي يبدي بـ= لازم يبقى نص مو معادلة")
	}
	if !strings.Contains(files["xl/workbook.xml"], `name="الدوام- كانون-الأول"`) || !strings.Contains(files["xl/workbook.xml"], `name="Sheet2"`) {
		t.Errorf("أسماء الأوراق: %s", files["xl/workbook.xml"])
	}
	if col(0) != "A" || col(25) != "Z" || col(26) != "AA" {
		t.Error("أسماء الأعمدة")
	}
}
