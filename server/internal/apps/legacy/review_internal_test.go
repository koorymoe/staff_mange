package legacy

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// (مراجعة 12-07) المصدّر يحط ' قبل الخلية اللي تبدي بمعادلة — المستورد يرجعها حرفياً.
func TestUnFormulaRoundTrip(t *testing.T) {
	for _, v := range []string{"=cmd|' /C calc'!A0", "+9647801110013", "-1+1", "@SUM(A1)", "'=already", "'normal", "احمد", "", "'", "a=b", `{"a":1}`, "''-x"} {
		if got := unFormula(csvSafe(v)); got != v {
			t.Errorf("unFormula(csvSafe(%q)) = %q", v, got)
		}
	}
	if got := cleanCell(" '=HYPERLINK(\"x\") "); got != `=HYPERLINK("x")` {
		t.Errorf("cleanCell: %q", got)
	}
	if got := cleanCell("'normal"); got != "'normal" {
		t.Errorf("cleanCell ما لازم يشيل ' من نص عادي: %q", got)
	}
	if csvSafe("=1") != "'=1" || csvSafe("\t=1") != "'\t=1" || csvSafe("07701234567") != "07701234567" {
		t.Error("csvSafe")
	}
	// قيمة الهاتف بعد ' ترجع وتتوحد
	tb, err := parseCSV("15_customers.csv", []byte("\xEF\xBB\xBFold_id,phone,name\r\nc1,'+9647801110013,'=x\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if tb.Rows[0].V["phone"] != "+9647801110013" || tb.Rows[0].V["name"] != "=x" {
		t.Errorf("parseCSV: %v", tb.Rows[0].V)
	}
	if n, ok := normPhone(tb.Rows[0].V["phone"]); !ok || n != "07801110013" {
		t.Errorf("normPhone: %q %v", n, ok)
	}
}

// ملف CSV أكبر من الحد (بالـZIP أو لحاله) أو خربان = block، مو قص ساكت ولا تجاهل.
func TestLoadPkgLimits(t *testing.T) {
	oldMax, oldTotal := maxCSV, maxCSVTotal
	defer func() { maxCSV, maxCSVTotal = oldMax, oldTotal }()
	maxCSV, maxCSVTotal = 1000, 1500
	dir := t.TempDir()
	big := "\xEF\xBB\xBFold_id,name\r\n" + strings.Repeat("x1,aaaaaaaa\r\n", 200) // > 1000 بايت
	small := "\xEF\xBB\xBFold_id,name\r\n" + strings.Repeat("x1,aaaa\r\n", 80)    // ~ 730
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for name, body := range map[string]string{"15_customers.csv": big, "03_employees.csv": small, "24_vehicles.csv": small} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	write := func(name string, b []byte) upload {
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o600)
		kind := "csv"
		if strings.HasSuffix(name, ".zip") {
			kind = "zip"
		}
		return upload{Name: name, SHA256: name, Size: int64(len(b)), Kind: kind}
	}
	ups := []upload{write("all.zip", zb.Bytes()), write("12_services.csv", []byte(big))}
	p, iss, closeAll, err := loadPkg(ups, func(u upload) (*os.File, error) { return os.Open(filepath.Join(dir, u.Name)) })
	if err != nil {
		t.Fatal(err)
	}
	defer closeAll()
	codes := map[string]string{}
	for _, is := range iss {
		codes[is.File] = is.Code + "/" + is.Level
	}
	if codes["15_customers.csv"] != "B_TOO_BIG/block" || codes["12_services.csv"] != "B_TOO_BIG/block" {
		t.Errorf("الكبير لازم block: %v", codes)
	}
	// الصغيرين (737 بايت كل واحد، 1474 سوا < 1500) يدخلون
	if p.tables["03_employees.csv"] == nil || p.tables["24_vehicles.csv"] == nil {
		t.Errorf("الصغار لازم ينقرون: %v", codes)
	}
	// ثالث صغير يعبر المجموع = block
	maxCSVTotal = 1000
	_, iss2, close2, err := loadPkg(ups[:1], func(u upload) (*os.File, error) { return os.Open(filepath.Join(dir, u.Name)) })
	if err != nil {
		t.Fatal(err)
	}
	defer close2()
	total := 0
	for _, is := range iss2 {
		if is.Code == "B_TOO_BIG" && strings.Contains(is.Msg, "سوا") {
			total++
		}
	}
	if total != 1 {
		t.Errorf("مجموع الـCSV فوگ الحد لازم block وحد: %v", iss2)
	}
	if p.tables["15_customers.csv"] != nil || p.tables["12_services.csv"] != nil {
		t.Error("الملف الكبير انقرا مقصوص")
	}
}

// بروفة دازاي 12-10: القديم ما چان يقيّد اسم الدخول — نطلّع اسم صالح بدل ما ينرفض الموظف وكل شي وراه.
func TestRule_Legacy_SafeUsername(t *testing.T) {
	for in, want := range map[string]string{
		"bad user": "bad.user", "ali-hassan": "ali.hassan", "a..b": "a.b", ".x_y.": "x_y",
		"علي": "emp.ck9abcde", "عل ab": "ab" + "", "": "emp.ck9abcde",
	} {
		got := safeUsername(in, "CK9ABCDEFGH")
		if in == "عل ab" {
			want = "emp.ck9abcde" // «ab» أقصر من 3
		}
		if got != want || !usernameRe.MatchString(got) {
			t.Errorf("safeUsername(%q) = %q، المفروض %q", in, got, want)
		}
	}
	if safeUsername("علي", "علي") != "" {
		t.Error("بلا رقم قديم لاتيني لازم يرجع فارغ (E_USERNAME)")
	}
}
