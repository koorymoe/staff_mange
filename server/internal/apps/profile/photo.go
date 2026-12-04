package profile

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// الصورة الشخصية (README ⏳ «تحتاج تخزين الملفات» — هسه موجود). صاحبها بس يشوفها ويغيّرها.
// **صور الموظفين ما تروح لأي ذكاء خارجي.**
var ActPhoto = core.Define(core.ActionDef{Code: "profile.photo", LabelAr: "يحط صورته الشخصية أو يغيّرها أو يشيلها (يشوفها هو بس)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})

// PhotoMax حد حجم الصورة.
const PhotoMax = 3 << 20

func init() {
	db.Register(db.Migration{Version: 75, App: "profile", Name: "profile_photos", SQL: `
-- صورة لكل حساب. الشيل = file_id NULL (الملف يتوقف بسبب ويبقى بالسجل).
CREATE TABLE profile_photos (
	account_id uuid PRIMARY KEY REFERENCES accounts(id),
	file_id    uuid REFERENCES files(id),
	set_at     timestamptz NOT NULL DEFAULT now()
);
CREATE FUNCTION profile_photos_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'profile_photos: ماكو حذف'; END $$;
CREATE TRIGGER profile_photos_no_delete BEFORE DELETE ON profile_photos FOR EACH ROW EXECUTE FUNCTION profile_photos_guard();
`})
}

func (s *Service) photoID(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, acc string, lock bool) (string, error) {
	q := `SELECT file_id FROM profile_photos WHERE account_id = $1`
	if lock {
		q += ` FOR UPDATE`
	}
	var id sql.NullString
	err := x.QueryRowContext(ctx, q, acc).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id.String, err
}

// SetPhoto يحط صورة جديدة (والقديمة تتوقف).
func (s *Service) SetPhoto(ctx context.Context, by core.Actor, name string, body io.Reader) error {
	if s.Files == nil {
		return errors.New("profile: الملفات مو مربوطة")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := s.photoID(ctx, tx, by.ID, true)
	if err != nil {
		return err
	}
	ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "profile", Purpose: "photo", Action: ActPhoto, Name: name, Body: body, Kinds: files.Images, MaxBytes: PhotoMax})
	if err != nil {
		return err
	}
	if old != "" {
		if err := s.Files.Deactivate(ctx, tx, by, ActPhoto, old, "profile", "صورة جديدة"); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO profile_photos (account_id, file_id, set_at) VALUES ($1, $2, now())
		ON CONFLICT (account_id) DO UPDATE SET file_id = EXCLUDED.file_id, set_at = EXCLUDED.set_at`, by.ID, ref.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPhoto, TargetType: "account", TargetID: by.ID, Changes: map[string]any{"photo": "set"}})); err != nil {
		return err
	}
	return tx.Commit()
}

// RemovePhoto يشيل صورته.
func (s *Service) RemovePhoto(ctx context.Context, by core.Actor) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := s.photoID(ctx, tx, by.ID, true)
	if err != nil {
		return err
	}
	if old == "" {
		return httpx.NotFound{Msg: "ماكو صورة"}
	}
	if err := s.Files.Deactivate(ctx, tx, by, ActPhoto, old, "profile", "شالها صاحبها"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE profile_photos SET file_id = NULL, set_at = now() WHERE account_id = $1`, by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPhoto, TargetType: "account", TargetID: by.ID, Changes: map[string]any{"photo": "removed"}})); err != nil {
		return err
	}
	return tx.Commit()
}

func mountPhoto(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/me/photo", ActPhoto, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.photoID(r.Context(), s.DB, core.ActorFrom(r.Context()).ID, false)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if id == "" || s.Files == nil {
			w.WriteHeader(http.StatusNoContent) // ماكو صورة — مو خطأ
			return
		}
		s.Files.Serve(w, r, id, "profile")
	})
	rt.Handle("POST /api/v1/me/photo", ActPhoto, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, PhotoMax+(1<<20))
		f, hdr, err := r.FormFile("photo")
		if err != nil {
			httpx.Error(w, 400, "اختار صورة (JPG أو PNG أو WebP، لحد 3 ميگا)")
			return
		}
		defer f.Close()
		if err := s.SetPhoto(r.Context(), core.ActorFrom(r.Context()), hdr.Filename, f); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	rt.Handle("POST /api/v1/me/photo/remove", ActPhoto, func(w http.ResponseWriter, r *http.Request) {
		if err := s.RemovePhoto(r.Context(), core.ActorFrom(r.Context())); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
