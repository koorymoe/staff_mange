// Package profile — ملف الشخص، وقائمته الدائرية.
package profile

import (
	"alamani/internal/apps/files"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/authz"
	"alamani/internal/apps/geo"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

var (
	ActViewOwn   = core.Define(core.ActionDef{Code: "profile.view_own", LabelAr: "يشوف ملفه هو", Kinds: []core.Kind{core.Staff, core.Customer}, SelfOnly: true})
	ActUpdateOwn = core.Define(core.ActionDef{Code: "profile.update_own", LabelAr: "يعدّل بملفه: الطوارئ، العنوان، النبذة، الوضع الليلي", Kinds: []core.Kind{core.Staff, core.Customer}, SelfOnly: true})
	ActMenu      = core.Define(core.ActionDef{Code: "profile.my_menu", LabelAr: "يشوف قائمته الدائرية", Kinds: []core.Kind{core.Staff, core.Customer, core.Agent}, SelfOnly: true})
	ActView      = core.Define(core.ActionDef{Code: "profile.view", LabelAr: "يشوف ملفات الموظفين (بنطاقه: موظفين وحداته)"})
	ActManage    = core.Define(core.ActionDef{Code: "profile.manage", LabelAr: "يعدّل ملفات الموظفين: الاسم الكامل، الجنس، الميلاد (بنطاقه، ومو ملفه هو)"})
)

type Profile struct {
	AccountID       string    `json:"accountId"`
	Username        string    `json:"username"`
	DisplayName     string    `json:"displayName"`
	FullName        string    `json:"fullName"`
	Gender          *string   `json:"gender"`
	BirthDate       *string   `json:"birthDate"`
	EmergencyName   *string   `json:"emergencyName"`
	EmergencyPhone  *string   `json:"emergencyPhone"`
	GovernorateCode *string   `json:"governorateCode"`
	DistrictCode    *string   `json:"districtCode"`
	SubdistrictCode *string   `json:"subdistrictCode"`
	LocalityID      *string   `json:"localityId"`
	AddressText     *string   `json:"addressText"`
	Bio             *string   `json:"bio"`
	Theme           string    `json:"theme"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Service struct {
	DB     *sql.DB
	Engine *authz.Engine
	Now    func() time.Time
	Files  *files.Service // الصورة الشخصية (main يربطها)
}

func New(db *sql.DB, e *authz.Engine) *Service { return &Service{DB: db, Engine: e, Now: time.Now} }

type uerr = httpx.UserError

var errNotFound = httpx.NotFound{Msg: "الملف مو موجود"}

const profileSelect = `SELECT a.id, a.username, a.display_name, p.full_name, p.gender, p.birth_date::text, p.emergency_name, p.emergency_phone,
	p.governorate_code, p.district_code, p.subdistrict_code, p.locality_id, p.address_text, p.bio, p.theme, p.updated_at
	FROM profiles p JOIN accounts a ON a.id = p.account_id WHERE a.id = $1`

// Get يرجع الملف، ويفتحه أول مرة (الاسم الكامل = الاسم الظاهر) لو ما موجود.
func (s *Service) Get(ctx context.Context, accountID string) (Profile, error) {
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO profiles (account_id, full_name)
		SELECT id, display_name FROM accounts WHERE id = $1 AND kind IN ('staff','customer') ON CONFLICT DO NOTHING`, accountID); err != nil {
		return Profile{}, err
	}
	var p Profile
	err := s.DB.QueryRowContext(ctx, profileSelect, accountID).Scan(&p.AccountID, &p.Username, &p.DisplayName, &p.FullName, &p.Gender, &p.BirthDate,
		&p.EmergencyName, &p.EmergencyPhone, &p.GovernorateCode, &p.DistrictCode, &p.SubdistrictCode, &p.LocalityID, &p.AddressText, &p.Bio, &p.Theme, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, errNotFound
	}
	return p, err
}

// OwnUpdate الي يعدّله الشخص بنفسه. الحقل nil = ما يتغير، "" = يمسحه.
type OwnUpdate struct {
	EmergencyName  *string      `json:"emergencyName"`
	EmergencyPhone *string      `json:"emergencyPhone"`
	Address        *geo.Address `json:"address"`
	Bio            *string      `json:"bio"`
	Theme          *string      `json:"theme"`
}

// HRUpdate الي يعدّله الموارد البشرية (بالإضافة لكل شي بـOwnUpdate).
type HRUpdate struct {
	OwnUpdate
	FullName  *string `json:"fullName"`
	Gender    *string `json:"gender"`
	BirthDate *string `json:"birthDate"`
}

type field struct {
	col string
	val any
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Service) ownFields(ctx context.Context, in OwnUpdate) ([]field, error) {
	var f []field
	if in.EmergencyName != nil || in.EmergencyPhone != nil {
		if in.EmergencyName == nil || in.EmergencyPhone == nil {
			return nil, uerr{Msg: "اسم ورقم الطوارئ سوة"}
		}
		name, phone := clean(*in.EmergencyName), *in.EmergencyPhone
		if (name == "") != (phone == "") {
			return nil, uerr{Msg: "اسم ورقم الطوارئ سوة — لو تمسح، امسح الاثنين"}
		}
		if phone != "" {
			if phone = accounts.NormPhone(phone); phone == "" {
				return nil, uerr{Msg: "رقم الطوارئ لازم عراقي 11 رقم يبدي بـ07"}
			}
			if l := utf8.RuneCountInString(name); l < 2 || l > 80 {
				return nil, uerr{Msg: "اسم الطوارئ من 2 إلى 80 حرف"}
			}
		}
		f = append(f, field{"emergency_name", nullable(name)}, field{"emergency_phone", nullable(phone)})
	}
	if a := in.Address; a != nil {
		a.Text = clean(a.Text)
		if utf8.RuneCountInString(a.Text) > 300 {
			return nil, uerr{Msg: "العنوان أطول من 300 حرف"}
		}
		if err := geo.CheckAddress(ctx, s.DB, *a); err != nil {
			return nil, err
		}
		f = append(f, field{"governorate_code", nullable(a.GovernorateCode)}, field{"district_code", nullable(a.DistrictCode)},
			field{"subdistrict_code", nullable(a.SubdistrictCode)}, field{"locality_id", nullable(a.LocalityID)}, field{"address_text", nullable(a.Text)})
	}
	if in.Bio != nil {
		b := strings.TrimSpace(*in.Bio)
		if utf8.RuneCountInString(b) > 500 {
			return nil, uerr{Msg: "النبذة أطول من 500 حرف"}
		}
		f = append(f, field{"bio", nullable(b)})
	}
	if in.Theme != nil {
		if t := *in.Theme; t != "light" && t != "dark" && t != "system" {
			return nil, uerr{Msg: "الوضع: فاتح، أو غامق، أو حسب الجهاز"}
		}
		f = append(f, field{"theme", *in.Theme})
	}
	return f, nil
}

func (s *Service) hrFields(ctx context.Context, in HRUpdate) ([]field, error) {
	f, err := s.ownFields(ctx, in.OwnUpdate)
	if err != nil {
		return nil, err
	}
	if in.FullName != nil {
		n := clean(*in.FullName)
		if l := utf8.RuneCountInString(n); l < 2 || l > 120 {
			return nil, uerr{Msg: "الاسم الكامل من 2 إلى 120 حرف"}
		}
		f = append(f, field{"full_name", n})
	}
	if in.Gender != nil {
		if g := *in.Gender; g != "" && g != "male" && g != "female" {
			return nil, uerr{Msg: "الجنس: ذكر أو أنثى"}
		}
		f = append(f, field{"gender", nullable(*in.Gender)})
	}
	if in.BirthDate != nil {
		var v any
		if *in.BirthDate != "" {
			d, err := clock.ParseDay(*in.BirthDate)
			if err != nil {
				return nil, uerr{Msg: "تاريخ الميلاد غلط (YYYY-MM-DD)"}
			}
			today := clock.Day(s.Now())
			if d.Year() < 1930 || d.After(today.AddDate(-15, 0, 0)) {
				return nil, uerr{Msg: "تاريخ الميلاد مو منطقي (العمر لازم 15 سنة أو أكثر)"}
			}
			v = d
		}
		f = append(f, field{"birth_date", v})
	}
	return f, nil
}

func (s *Service) apply(ctx context.Context, by core.Actor, act core.Action, accountID string, f []field) (Profile, error) {
	if _, err := s.Get(ctx, accountID); err != nil { // يفتحه لو ما موجود
		return Profile{}, err
	}
	if len(f) == 0 {
		return s.Get(ctx, accountID)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback()
	cols := make([]string, 0, len(f))
	vals := []any{accountID, by.ID}
	changes := map[string]any{}
	for _, x := range f {
		vals = append(vals, x.val)
		cols = append(cols, x.col+" = $"+itoa(len(vals)))
		changes[x.col] = x.val
	}
	if _, err := tx.ExecContext(ctx, `UPDATE profiles SET `+strings.Join(cols, ", ")+`, updated_at = now(), updated_by = $2 WHERE account_id = $1`, vals...); err != nil {
		if strings.Contains(err.Error(), "تسلسل العنوان") {
			return Profile{}, uerr{Msg: "العنوان غلط: القضاء لازم من المحافظة، والناحية من القضاء"}
		}
		return Profile{}, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: "profile", TargetID: accountID, Changes: changes})); err != nil {
		return Profile{}, err
	}
	if err := tx.Commit(); err != nil {
		return Profile{}, err
	}
	return s.Get(ctx, accountID)
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func (s *Service) UpdateOwn(ctx context.Context, by core.Actor, in OwnUpdate) (Profile, error) {
	f, err := s.ownFields(ctx, in)
	if err != nil {
		return Profile{}, err
	}
	return s.apply(ctx, by, ActUpdateOwn, by.ID, f)
}

// covers هل النطاق (اللي حسبه الراوتر) يغطي الموظف (بوحدات مناصبه اليوم)؟
func (s *Service) covers(ctx context.Context, by core.Actor, set core.Scope, accountID string) (bool, error) {
	if set.Empty() {
		return false, nil
	}
	if set.All || (set.Self && accountID == by.ID) {
		return true, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT unit_id FROM org_effective_assignments($1) WHERE account_id = $2`, clock.Day(s.Now()), accountID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		rows.Scan(&u)
		if set.Units[u] {
			return true, nil
		}
	}
	return false, rows.Err()
}

// staffOnly ملفات الموظفين بس من هنا (الزبون إله تطبيقه).
func (s *Service) staffOnly(ctx context.Context, id string) error {
	var kind string
	err := s.DB.QueryRowContext(ctx, `SELECT kind FROM accounts WHERE id = $1`, id).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && kind != "staff") {
		return errNotFound
	}
	return err
}

func (s *Service) View(ctx context.Context, by core.Actor, sc core.Scope, accountID string) (Profile, error) {
	if err := s.staffOnly(ctx, accountID); err != nil {
		return Profile{}, err
	}
	if ok, err := s.covers(ctx, by, sc, accountID); err != nil || !ok {
		if err == nil {
			err = errNotFound // برّا نطاقه = كأنه مو موجود
		}
		return Profile{}, err
	}
	return s.Get(ctx, accountID)
}

func (s *Service) UpdateHR(ctx context.Context, by core.Actor, sc core.Scope, accountID string, in HRUpdate) (Profile, error) {
	if accountID == by.ID {
		return Profile{}, uerr{Msg: "ملفك تعدّله من «ملفي» — الاسم والميلاد يعدّلها غيرك"}
	}
	if err := s.staffOnly(ctx, accountID); err != nil {
		return Profile{}, err
	}
	if ok, err := s.covers(ctx, by, sc, accountID); err != nil || !ok {
		if err == nil {
			err = errNotFound
		}
		return Profile{}, err
	}
	f, err := s.hrFields(ctx, in)
	if err != nil {
		return Profile{}, err
	}
	return s.apply(ctx, by, ActManage, accountID, f)
}

func (s *Service) MyMenu(ctx context.Context, a core.Actor) ([]MenuItem, error) {
	caps, err := s.Engine.Capabilities(ctx, a)
	if err != nil {
		return nil, err
	}
	has := map[core.Action]bool{}
	for _, c := range caps {
		has[core.Action(c.Action)] = true
	}
	return Menu(func(act core.Action) bool { return has[act] }), nil
}

func Mount(rt *core.Router, s *Service) {
	mountPhoto(rt, s)
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, v)
	}
	rt.Handle("GET /api/v1/me/profile", ActViewOwn, func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Get(r.Context(), actor(r).ID)
		reply(w, err, p)
	})
	rt.Handle("PUT /api/v1/me/profile", ActUpdateOwn, func(w http.ResponseWriter, r *http.Request) {
		var in OwnUpdate
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		p, err := s.UpdateOwn(r.Context(), actor(r), in)
		reply(w, err, p)
	})
	rt.Handle("GET /api/v1/me/menu", ActMenu, func(w http.ResponseWriter, r *http.Request) {
		m, err := s.MyMenu(r.Context(), actor(r))
		reply(w, err, m)
	})
	rt.Handle("GET /api/v1/profiles/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		p, err := s.View(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"))
		reply(w, err, p)
	})
	rt.Handle("PUT /api/v1/profiles/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in HRUpdate
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		p, err := s.UpdateHR(r.Context(), actor(r), sc, r.PathValue("id"), in)
		reply(w, err, p)
	})
}
