// Package geo — المحافظات والأقضية والنواحي (رسمية)، والمناطق (الأحياء) اللي تضيفها الشركة.
package geo

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// البيانات من الجهاز المركزي للإحصاء عن طريق OCHA (COD-AB، رخصة CC BY-IGO) — data/manifest.json
//
//go:embed data/*.csv
var dataFS embed.FS

func sqlStr(s string) string { return "'" + strings.ReplaceAll(strings.TrimSpace(s), "'", "''") + "'" }

func seedSQL() string {
	var b strings.Builder
	b.WriteString(`INSERT INTO geo_divisions (code, level, parent_code, name_ar, name_en) VALUES` + "\n")
	first := true
	for level, f := range []string{"governorates", "districts", "subdistricts"} {
		raw, err := dataFS.ReadFile("data/" + f + ".csv")
		if err != nil {
			panic(err)
		}
		rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		if err != nil {
			panic(err)
		}
		for _, r := range rows[1:] {
			parent := "NULL"
			if level > 0 {
				parent = sqlStr(r[3])
			}
			if !first {
				b.WriteString(",\n")
			}
			first = false
			fmt.Fprintf(&b, "(%s, %d, %s, %s, %s)", sqlStr(r[0]), level, parent, sqlStr(r[2]), sqlStr(r[1]))
		}
	}
	b.WriteString(";\n")
	return b.String()
}

func init() {
	db.Register(db.Migration{Version: 5, App: "geo", Name: "iraq_divisions_localities", SQL: `
CREATE TABLE geo_divisions (
	code        text PRIMARY KEY CHECK (code ~ '^IQG[0-9]{2}(Q[0-9]{2}(N[0-9]{2})?)?$'),
	level       smallint NOT NULL CHECK (level BETWEEN 0 AND 2), -- 0 محافظة · 1 قضاء · 2 ناحية
	parent_code text REFERENCES geo_divisions(code),
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) >= 2),
	name_en     text NOT NULL,
	active      boolean NOT NULL DEFAULT true,
	CHECK ((level = 0) = (parent_code IS NULL)),
	-- الرمز يحمل أبوه: IQG08 ← IQG08Q01 ← IQG08Q01N01
	CHECK (parent_code IS NULL OR code LIKE parent_code || '%')
);
CREATE INDEX geo_divisions_parent ON geo_divisions (parent_code);
` + seedSQL() + `
-- المناطق (الأحياء): ماكو مصدر رسمي شامل، فالشركة تضيفها تحت قضاء أو ناحية
CREATE TABLE geo_localities (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	division_code text NOT NULL REFERENCES geo_divisions(code),
	name_ar       text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	active        boolean NOT NULL DEFAULT true,
	created_by    uuid REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	UNIQUE (division_code, name_ar)
);
CREATE FUNCTION geo_locality_level() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'geo: ماكو حذف — أوقفها'; END IF;
	IF NOT EXISTS (SELECT 1 FROM geo_divisions WHERE code = NEW.division_code AND level >= 1) THEN
		RAISE EXCEPTION 'geo: المنطقة تنضاف تحت قضاء أو ناحية';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER geo_locality_level BEFORE INSERT OR UPDATE OR DELETE ON geo_localities FOR EACH ROW EXECUTE FUNCTION geo_locality_level();
CREATE TRIGGER geo_divisions_no_delete BEFORE DELETE ON geo_divisions FOR EACH ROW EXECUTE FUNCTION geo_locality_level();

-- تسلسل العنوان صحيح: القضاء من المحافظة، والناحية من القضاء (يستعمله كل جدول بيه عنوان)
CREATE FUNCTION geo_address_ok(gov text, dist text, sub text) RETURNS boolean LANGUAGE sql STABLE AS $$
	SELECT (gov IS NULL OR EXISTS (SELECT 1 FROM geo_divisions WHERE code = gov AND level = 0))
	   AND (dist IS NULL OR (gov IS NOT NULL AND EXISTS (SELECT 1 FROM geo_divisions WHERE code = dist AND level = 1 AND parent_code = gov)))
	   AND (sub IS NULL OR (dist IS NOT NULL AND EXISTS (SELECT 1 FROM geo_divisions WHERE code = sub AND level = 2 AND parent_code = dist)))
$$;
`})
}

func init() {
	// (لوفي 12-02) الإيقاف صار بسبب ومنو ومتى، مثل كل التطبيقات. الموقوفة قبل هذا ينكتب سببها «قبل ما يصير السبب إجباري».
	db.Register(db.Migration{Version: 13, App: "geo", Name: "locality_deactivation_reason", SQL: `
ALTER TABLE geo_localities
	ADD COLUMN deactivated_at timestamptz,
	ADD COLUMN deactivated_by uuid REFERENCES accounts(id),
	ADD COLUMN reason text;
UPDATE geo_localities SET deactivated_at = now(), reason = 'أوقفت قبل ما يصير السبب إجباري' WHERE NOT active;
ALTER TABLE geo_localities ADD CONSTRAINT geo_localities_deactivation
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3));
ALTER TABLE geo_localities ADD CONSTRAINT geo_localities_active_clean
	CHECK (NOT active OR (deactivated_at IS NULL AND deactivated_by IS NULL AND reason IS NULL));
`})
}

var (
	ActView   = core.Define(core.ActionDef{Code: "geo.view", LabelAr: "يشوف المحافظات والأقضية والنواحي والمناطق (بيانات مرجعية)", Kinds: []core.Kind{core.Staff, core.Customer, core.Agent, core.Partner}, Authenticated: true})
	ActManage = core.Define(core.ActionDef{Code: "geo.manage_localities", LabelAr: "يضيف منطقة (حي) تحت قضاء أو ناحية، أو يوقفها", GlobalOnly: true})
)

type Division struct {
	Code       string  `json:"code"`
	Level      int     `json:"level"`
	ParentCode *string `json:"parentCode"`
	NameAr     string  `json:"nameAr"`
	NameEn     string  `json:"nameEn"`
}

type Locality struct {
	ID           string  `json:"id"`
	DivisionCode string  `json:"divisionCode"`
	NameAr       string  `json:"nameAr"`
	Active       bool    `json:"active"`
	Reason       *string `json:"reason,omitempty"` // سبب الإيقاف (لشاشة الإدارة بس)
}

type Service struct{ DB *sql.DB }

// Divisions بلا parent = المحافظات، ويا parent = اللي تحته.
func (s *Service) Divisions(ctx context.Context, parent string) ([]Division, error) {
	q, args := `SELECT code, level, parent_code, name_ar, name_en FROM geo_divisions WHERE active AND parent_code IS NULL ORDER BY name_ar`, []any{}
	if parent != "" {
		q, args = `SELECT code, level, parent_code, name_ar, name_en FROM geo_divisions WHERE active AND parent_code = $1 ORDER BY name_ar`, []any{parent}
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Division{}
	for rows.Next() {
		var d Division
		if err := rows.Scan(&d.Code, &d.Level, &d.ParentCode, &d.NameAr, &d.NameEn); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Localities مناطق قضاء أو ناحية. all = ويا الموقوفة (لشاشة الإدارة، حتى ترجعها).
func (s *Service) Localities(ctx context.Context, division string, all bool) ([]Locality, error) {
	q := `SELECT id, division_code, name_ar, active, reason FROM geo_localities WHERE division_code = $1`
	if !all {
		q += ` AND active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY active DESC, name_ar`, division)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Locality{}
	for rows.Next() {
		var l Locality
		if err := rows.Scan(&l.ID, &l.DivisionCode, &l.NameAr, &l.Active, &l.Reason); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) AddLocality(ctx context.Context, by core.Actor, division, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if l := utf8.RuneCountInString(name); l < 2 || l > 80 {
		return "", httpx.UserError{Msg: "اسم المنطقة من 2 إلى 80 حرف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO geo_localities (division_code, name_ar, created_by) VALUES ($1,$2,$3) RETURNING id`, division, name, by.ID).Scan(&id); err != nil {
		m := err.Error()
		switch {
		case strings.Contains(m, "geo_localities_division_code_name_ar_key"):
			var active bool
			s.DB.QueryRowContext(ctx, `SELECT active FROM geo_localities WHERE division_code = $1 AND name_ar = $2`, division, name).Scan(&active)
			if !active {
				return "", httpx.UserError{Msg: "المنطقة موجودة بس موقوفة — رجّعها بدل ما تضيفها"}
			}
			return "", httpx.UserError{Msg: "المنطقة موجودة بنفس القضاء/الناحية"}
		case strings.Contains(m, "قضاء أو ناحية"), strings.Contains(m, "division_code_fkey"):
			return "", httpx.UserError{Msg: "المنطقة تنضاف تحت قضاء أو ناحية"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "geo_locality", TargetID: id, Changes: map[string]string{"division": division, "name": name}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// SetLocalityActive يوقف (بسبب إجباري) أو يرجّع منطقة. الإيقاف ما يمس العناوين القديمة —
// بس المنطقة ما تنقبل بعنوان جديد.
func (s *Service) SetLocalityActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return httpx.UserError{Msg: "اكتب سبب الإيقاف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var was bool
	err = tx.QueryRowContext(ctx, `SELECT active FROM geo_localities WHERE id::text = $1 FOR UPDATE`, id).Scan(&was)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "المنطقة مو موجودة"}
	}
	if err != nil {
		return err
	}
	if was == active {
		return httpx.UserError{Msg: map[bool]string{true: "المنطقة فعالة أصلاً", false: "المنطقة موقوفة أصلاً"}[active]}
	}
	if active {
		_, err = tx.ExecContext(ctx, `UPDATE geo_localities SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL WHERE id = $1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE geo_localities SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id = $1`, id, by.ID, reason)
	}
	if err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "geo_locality", TargetID: id,
		Changes: map[string]any{"active": []bool{was, active}}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// Address عنوان مفصّل — أي تطبيق بيه عنوان يستعمله ويفحصه هنا.
type Address struct {
	GovernorateCode string `json:"governorateCode"`
	DistrictCode    string `json:"districtCode"`
	SubdistrictCode string `json:"subdistrictCode"`
	LocalityID      string `json:"localityId"`
	Text            string `json:"text"` // أقرب نقطة دالة، الشارع، الدار
}

// CheckAddress يتأكد من التسلسل (القضاء من المحافظة…) والمنطقة من نفس القضاء/الناحية.
func CheckAddress(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, a Address) error {
	null := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	var ok bool
	if err := q.QueryRowContext(ctx, `SELECT geo_address_ok($1, $2, $3)`, null(a.GovernorateCode), null(a.DistrictCode), null(a.SubdistrictCode)).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.UserError{Msg: "العنوان غلط: القضاء لازم من المحافظة، والناحية من القضاء"}
	}
	if a.LocalityID != "" {
		var div string
		err := q.QueryRowContext(ctx, `SELECT division_code FROM geo_localities WHERE id = $1 AND active`, a.LocalityID).Scan(&div)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && div != a.DistrictCode && div != a.SubdistrictCode) {
			return httpx.UserError{Msg: "المنطقة مو من نفس القضاء أو الناحية"}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func Mount(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/geo/divisions", ActView, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Divisions(r.Context(), r.URL.Query().Get("parent"))
		reply(w, err, d)
	})
	rt.Handle("GET /api/v1/geo/localities", ActView, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Localities(r.Context(), r.URL.Query().Get("division"), false)
		reply(w, err, l)
	})
	rt.Handle("GET /api/v1/geo/localities/manage", ActManage, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Localities(r.Context(), r.URL.Query().Get("division"), true)
		reply(w, err, l)
	})
	rt.Handle("POST /api/v1/geo/localities", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			DivisionCode string `json:"divisionCode"`
			NameAr       string `json:"nameAr"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.AddLocality(r.Context(), core.ActorFrom(r.Context()), in.DivisionCode, in.NameAr)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/geo/localities/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.SetLocalityActive(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in.Active, in.Reason), map[string]bool{"ok": true})
	})
}

func reply(w http.ResponseWriter, err error, v any) {
	if err != nil {
		httpx.Fail(w, err)
		return
	}
	httpx.JSON(w, 200, v)
}
