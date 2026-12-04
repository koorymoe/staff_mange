package profile_test

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// الصورة الشخصية: صاحبها بس، صور بس، والقديمة تتوقف.
func TestProfilePhoto(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		p := profile.New(e.DB, e.Eng)
		p.Files = files.New(e.DB, t.TempDir())
		profile.Mount(rt, p)
	})
	a, aTok := e.Staff("photoa", "صاحب الصورة")
	_, bTok := e.Staff("photob", "واحد ثاني")
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89}
	up := func(tok string, name string, body []byte) int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", name)
		fw.Write(body)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/photo", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		return w.Code
	}
	get := func(tok string) (int, string) {
		req := httptest.NewRequest("GET", "/api/v1/me/photo", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		return w.Code, w.Header().Get("Content-Type")
	}
	if c, _ := get(aTok); c != 204 {
		t.Errorf("بلا صورة = 204: %d", c)
	}
	if c := up(aTok, "x.pdf", []byte("%PDF-1.4 not an image")); c != 400 {
		t.Errorf("TestPhoto_ImagesOnly: %d", c)
	}
	if c := up(aTok, "me.png", png); c != 200 {
		t.Fatalf("رفع الصورة: %d", c)
	}
	if c, ct := get(aTok); c != 200 || ct != "image/png" {
		t.Errorf("صاحبها يشوفها: %d %s", c, ct)
	}
	if c, _ := get(bTok); c != 204 {
		t.Errorf("TestPhoto_OwnOnly: الثاني يشوف صورته هو بس (ماكو): %d", c)
	}
	if c := up(aTok, "me2.png", append(png, 0)); c != 200 {
		t.Fatalf("تبديل: %d", c)
	}
	var active int
	e.DB.QueryRow(`SELECT count(*) FROM files WHERE app = 'profile' AND uploaded_by = $1 AND active`, a).Scan(&active)
	if active != 1 {
		t.Errorf("TestPhoto_OldDeactivated: %d ملف فعّال", active)
	}
	e.Must(aTok, 200, "POST", "/api/v1/me/photo/remove", nil)
	if c, _ := get(aTok); c != 204 {
		t.Errorf("بعد الشيل: %d", c)
	}
	e.Expect(aTok, 404, "POST", "/api/v1/me/photo/remove", nil, "ماكو صورة")
	if _, err := e.DB.Exec(`DELETE FROM profile_photos`); err == nil {
		t.Error("ماكو حذف")
	}
}
