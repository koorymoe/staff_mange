package files_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apptest"
)

var (
	jpeg = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("x"), 100)...)
	pdf  = []byte("%PDF-1.7\n" + strings.Repeat("y", 200))
	exe  = append([]byte("MZ\x90\x00"), bytes.Repeat([]byte("z"), 100)...)
)

func up(name string, b []byte, kinds []files.Kind) files.Upload {
	return files.Upload{App: "bookings", Purpose: "photo", Action: "bookings.upload_photo", Name: name, Body: bytes.NewReader(b), Kinds: kinds}
}

func TestSaveOpenServe(t *testing.T) {
	e := apptest.Setup(t, nil)
	ctx := context.Background()
	s := files.New(e.DB, t.TempDir())
	by := e.OwnerActor()

	// نوع من المحتوى مو من الاسم
	if _, err := s.Save(ctx, e.DB, by, up("virus.pdf", exe, files.ImagesPDFs)); err == nil {
		t.Error("ملف تنفيذي باسم pdf عبر")
	}
	if _, err := s.Save(ctx, e.DB, by, up("doc.pdf", pdf, files.Images)); err == nil {
		t.Error("PDF عبر بمكان صور بس")
	}
	if _, err := s.Save(ctx, e.DB, by, up("empty.jpg", nil, files.Images)); err == nil {
		t.Error("ملف فاضي عبر")
	}
	big := up("big.jpg", jpeg, files.Images)
	big.MaxBytes = 50
	if _, err := s.Save(ctx, e.DB, by, big); err == nil {
		t.Error("ملف أكبر من السقف عبر")
	}

	// معاملة راجعة = ماكو سجل
	tx, _ := e.DB.BeginTx(ctx, nil)
	if _, err := s.Save(ctx, tx, by, up("a.jpg", jpeg, files.Images)); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM files`).Scan(&n)
	if n != 0 {
		t.Errorf("سجل من معاملة راجعة: %d", n)
	}

	// حفظ مرتين بنفس المحتوى = ملف واحد بالقرص، سجلين، وتدقيق
	r1, err := s.Save(ctx, e.DB, by, up("../../etc/صورة \"1\".jpg", jpeg, files.Images))
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := s.Save(ctx, e.DB, by, up("b.jpg", jpeg, files.Images))
	if r1.SHA256 != r2.SHA256 || r1.ID == r2.ID || r1.ContentType != "image/jpeg" {
		t.Errorf("البصمة/السجل: %+v %+v", r1, r2)
	}
	if r1.Name != `صورة 1.jpg` {
		t.Errorf("الاسم ما انظّف: %q", r1.Name)
	}
	var audits int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'bookings.upload_photo' AND target_type = 'file'`).Scan(&audits)
	if audits != 2 {
		t.Errorf("التدقيق: %d", audits)
	}

	// تطبيق ثاني ما يفتح الملف
	if _, _, err := s.Open(ctx, r1.ID, "quotations"); err == nil {
		t.Error("تطبيق ثاني فتح الملف")
	}
	if _, _, err := s.Open(ctx, "not-a-uuid", "bookings"); err == nil {
		t.Error("رقم غلط فتح شي")
	}
	// العرض: النوع المخزون، nosniff، خاص
	w := httptest.NewRecorder()
	s.Serve(w, httptest.NewRequest("GET", "/x", nil), r1.ID, "bookings")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(w.Header().Get("Cache-Control"), "private") || !bytes.Equal(w.Body.Bytes(), jpeg) {
		t.Errorf("العرض: %d %v", w.Code, w.Header())
	}

	// عبث بالقرص ينكشف
	os.WriteFile(filepath.Join(s.Dir, r1.SHA256[:2], r1.SHA256[2:4], r1.SHA256), []byte("tampered"), 0o640)
	if _, _, err := s.Open(ctx, r1.ID, "bookings"); err == nil {
		t.Error("ملف معبوث بيه انفتح")
	}

	// الإيقاف: بسبب، وما ينفتح بعده، وما يرجع
	if err := s.Deactivate(ctx, e.DB, by, "bookings.remove_photo", r2.ID, "bookings", "x"); err == nil {
		t.Error("إيقاف بلا سبب")
	}
	if err := s.Deactivate(ctx, e.DB, by, "bookings.remove_photo", r2.ID, "quotations", "غلط بالرفع"); err == nil {
		t.Error("تطبيق ثاني وقف ملف مو إله")
	}
	if err := s.Deactivate(ctx, e.DB, by, "bookings.remove_photo", r2.ID, "bookings", "غلط بالرفع"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Info(ctx, r2.ID, "bookings"); err == nil {
		t.Error("الموقوف ينفتح")
	}

	// القاعدة: ماكو حذف ولا تعديل محتوى ولا إرجاع
	for why, q := range map[string]string{
		"حذف":          `DELETE FROM files WHERE id = $1`,
		"تعديل البصمة": `UPDATE files SET sha256 = repeat('0', 64) WHERE id = $1`,
		"إرجاع موقوف":  `UPDATE files SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL WHERE id = $1`,
	} {
		id := r1.ID
		if why == "إرجاع موقوف" {
			id = r2.ID
		}
		if _, err := e.DB.Exec(q, id); err == nil {
			t.Errorf("القاعدة قبلت %s", why)
		}
	}
}
