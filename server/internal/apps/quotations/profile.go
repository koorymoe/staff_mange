package quotations

// بروشور عرض السعر الأولي (نقل من القديم 12-09): ملف مرافق للعرض يختار بيه الموظف الخدمات وترتيبها،
// والضمان والعمل المماثل لكل خدمة، وشنو يشمل السعر، وشكل الصفحات. ينحفظ ويا العرض (واحد لكل عرض)،
// والكتابة من هنا بس: تقفل العرض، تتحقق، تكتب، وتسجل بالتدقيق بنفس المعاملة.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

func init() {
	db.Register(db.Migration{Version: 100, App: "quotations", Name: "quotation_profiles", SQL: `
CREATE TABLE quotation_profiles (
	quotation_id uuid PRIMARY KEY REFERENCES quotations(id),
	data         jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object' AND octet_length(data::text) <= 20000),
	updated_by   uuid NOT NULL REFERENCES accounts(id),
	updated_at   timestamptz NOT NULL DEFAULT now()
);`})
}

// Profile شكل البروشور — نفس حقول القديم. الخدمات مفاتيح من مكتبة البروشورات بالواجهة.
type Profile struct {
	Services []string          `json:"services,omitempty"`
	Manual   bool              `json:"manual,omitempty"`
	Theme    string            `json:"theme,omitempty"`
	Warranty map[string]string `json:"warranty,omitempty"`
	Works    map[string]string `json:"works,omitempty"`
	Includes []string          `json:"includes,omitempty"`
}

var profileThemes = map[string]bool{"": true, "slides": true, "brochure": true, "classic": true}
var priceIncludes = map[string]bool{"التجهيز": true, "التركيب": true, "البرمجة": true, "الضمان": true}

func keyOK(k string) bool {
	if k == "" || len(k) > 20 {
		return false
	}
	for _, r := range k {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func (p *Profile) check() error {
	if !profileThemes[p.Theme] {
		return uerr{Msg: "شكل البروشور مو معروف"}
	}
	if len(p.Services) > 12 {
		return uerr{Msg: "الخدمات أكثر من اللازم"}
	}
	seen := map[string]bool{}
	for _, k := range p.Services {
		if !keyOK(k) || seen[k] {
			return uerr{Msg: "خدمة البروشور مو صحيحة أو مكررة"}
		}
		seen[k] = true
	}
	for _, m := range []map[string]string{p.Warranty, p.Works} {
		if len(m) > 12 {
			return uerr{Msg: "حقول أكثر من اللازم"}
		}
		for k, v := range m {
			if !keyOK(k) {
				return uerr{Msg: "خدمة البروشور مو صحيحة"}
			}
			m[k] = strings.TrimSpace(v)
			if utf8.RuneCountInString(m[k]) > 200 {
				return uerr{Msg: "نص الضمان أو العمل المماثل أطول من ٢٠٠ حرف"}
			}
		}
	}
	for _, x := range p.Includes {
		if !priceIncludes[x] {
			return uerr{Msg: "«السعر يشمل» بيه خيار مو معروف"}
		}
	}
	return nil
}

func (s *Service) profile(ctx context.Context, id string) (*Profile, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT data FROM quotation_profiles WHERE quotation_id = $1`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p Profile
	return &p, json.Unmarshal(raw, &p)
}

// SaveProfile يحفظ البروشور. اللي يشوف العرض يحفظ بروشوره (نفس القديم)، وغيره «مو موجود».
func (s *Service) SaveProfile(ctx context.Context, by core.Actor, id string, p Profile) error {
	if err := p.check(); err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	lv := s.Level(ctx, by)
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.lock(ctx, tx, by, lv, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO quotation_profiles (quotation_id, data, updated_by) VALUES ($1, $2, $3)
			ON CONFLICT (quotation_id) DO UPDATE SET data = EXCLUDED.data, updated_by = EXCLUDED.updated_by, updated_at = now()`, h.id, raw, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCreate, h.id, map[string]any{"profile": p}, "حفظ بروشور العرض")
	})
}
