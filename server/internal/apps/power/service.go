// Package power — المولدات والكهرباء (`docs/rules/POWER.md`): المواقع والمولدات ولوحات التوزيع والقواطع،
// قوائم الفحص (الإدامة) وخطط الصيانة، المهام والتقارير الميدانية، القراءات والوقود والدهن، الأعطال،
// سلاسل التوريد (موردين القطع والوقود والفنيين المصلحين)، والذكاء اللي يخطط ويوزّع ويقيّم ويراقب.
package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB    *sql.DB
	Files *files.Service
	Now   func() time.Time
}

func New(db *sql.DB, fs *files.Service) *Service { return &Service{DB: db, Files: fs, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// «هسه» للمعاملة = ساعة الخدمة (power_now() بالقاعدة)
	if _, err := tx.ExecContext(ctx, `SELECT set_config('power.now', $1, true)`, s.now().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return dbErr(err)
	}
	return dbErr(tx.Commit())
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "power: "):
		return uerr{Msg: msg[strings.Index(msg, "power: ")+len("power: "):]}
	case strings.Contains(msg, "power_sites_name"):
		return uerr{Msg: "اسم الموقع مسجّل من قبل"}
	case strings.Contains(msg, "power_generators_serial"):
		return uerr{Msg: "الرقم التسلسلي مسجّل لمولدة ثانية"}
	case strings.Contains(msg, "power_suppliers_name"):
		return uerr{Msg: "المورد مسجّل من قبل بنفس النوع"}
	case strings.Contains(msg, "power_parts_name"):
		return uerr{Msg: "القطعة مسجّلة من قبل"}
	case strings.Contains(msg, "power_checklists_code_key"):
		return uerr{Msg: "رمز القائمة مستعمل"}
	case strings.Contains(msg, "power_parts_qty_check"):
		return uerr{Msg: "الكمية بالمخزن ما تكفي"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

// recordAI قرار الذكاء: بالتدقيق باسم «النظام» + سطر بسجل الذكاء ويا «ليش».
// key (اختياري) يمنع التكرار: نفس الحالة تنكتب مرة وحدة.
func recordAI(ctx context.Context, tx *sql.Tx, kind, level, title, ttype, tid, account string, why map[string]any, key string) (bool, error) {
	w, _ := json.Marshal(why)
	res, err := tx.ExecContext(ctx, `INSERT INTO power_ai_log (kind, level, title, target_type, target_id, account_id, why, event_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (event_key) DO NOTHING`, kind, level, cut(title, 300), nz(ttype), nz(tid), nz(account), w, nz(key))
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	at := "power_ai_" + kind
	if tid == "" { // تنبيه عام (مثل نقص المخزن): بلا هدف
		at = ""
	}
	return true, audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: ActDispatch, TargetType: at, TargetID: tid, Changes: why, Reason: "🤖 " + cut(title, 200)})
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func nz(v string) any {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return v
}

func nzf(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

// holders الموظفين الفعّالين اللي يحملون الفعل (بلا المالك).
func (s *Service) holders(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, act core.Action) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, s.today(), string(act))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func notify(ctx context.Context, tx *sql.Tx, to []string, title, link, key string, high bool) error {
	for _, a := range to {
		k := ""
		if key != "" {
			k = key + ":" + a
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "power", Title: title, Link: link, EventKey: k, High: high}); err != nil {
			return err
		}
	}
	return nil
}

func need(v string, min, max int, msg string) error {
	if l := utf8.RuneCountInString(strings.TrimSpace(v)); l < min || l > max {
		return uerr{Msg: msg}
	}
	return nil
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if utf8.RuneCountInString(r) < 3 {
		return "", uerr{Msg: "السبب إجباري (3 حروف فما فوگ)"}
	}
	return r, nil
}

// ═══ ١ المواقع ═══

var SiteKindAr = map[string]string{"station": "محطة مولدات", "building": "بناية/مقر", "customer": "موقع زبون", "neighborhood": "مولدة حي", "other": "غيرها"}

type SiteIn struct {
	Name         string      `json:"name"`
	Kind         string      `json:"kind"`
	Address      geo.Address `json:"address"`
	Lat          *float64    `json:"lat"`
	Lng          *float64    `json:"lng"`
	ContactName  string      `json:"contactName"`
	ContactPhone string      `json:"contactPhone"`
	Note         string      `json:"note"`
}

func (in *SiteIn) check() error {
	in.Name = httpx.CleanName(in.Name)
	if err := need(in.Name, 2, 120, "اسم الموقع إجباري (لحد 120 حرف)"); err != nil {
		return err
	}
	if SiteKindAr[in.Kind] == "" {
		return uerr{Msg: "نوع الموقع: محطة، بناية، موقع زبون، مولدة حي، أو غيرها"}
	}
	if (in.Lat == nil) != (in.Lng == nil) {
		return uerr{Msg: "الإحداثيات: خط العرض والطول سوة"}
	}
	in.ContactPhone = strings.TrimSpace(in.ContactPhone)
	if in.ContactPhone != "" && !phoneOK(in.ContactPhone) {
		return uerr{Msg: "رقم الهاتف بصيغة 07xxxxxxxxx"}
	}
	return nil
}

func phoneOK(p string) bool {
	if len(p) != 11 || !strings.HasPrefix(p, "07") {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (s *Service) SaveSite(ctx context.Context, by core.Actor, id string, in SiteIn) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := geo.CheckAddress(ctx, tx, in.Address); err != nil {
			return err
		}
		a := in.Address
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_sites (name, kind, governorate_code, district_code, subdistrict_code, locality_id, address_text, lat, lng, contact_name, contact_phone, note, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, in.Name, in.Kind, nz(a.GovernorateCode), nz(a.DistrictCode), nz(a.SubdistrictCode), nz(a.LocalityID), nz(a.Text),
				nzf(in.Lat), nzf(in.Lng), nz(in.ContactName), nz(in.ContactPhone), nz(in.Note), by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE power_sites SET name=$2, kind=$3, governorate_code=$4, district_code=$5, subdistrict_code=$6, locality_id=$7, address_text=$8, lat=$9, lng=$10, contact_name=$11, contact_phone=$12, note=$13
				WHERE id::text = $1 AND active`, id, in.Name, in.Kind, nz(a.GovernorateCode), nz(a.DistrictCode), nz(a.SubdistrictCode), nz(a.LocalityID), nz(a.Text), nzf(in.Lat), nzf(in.Lng), nz(in.ContactName), nz(in.ContactPhone), nz(in.Note))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "الموقع مو موجود أو متوقف"}
			}
		}
		return record(ctx, tx, by, ActManage, "power_site", id, in, "")
	})
	return id, err
}

type Site struct {
	ID           string   `json:"id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	KindAr       string   `json:"kindAr"`
	Area         string   `json:"area"`
	Address      string   `json:"addressText"`
	Gov          *string  `json:"governorateCode"`
	Dist         *string  `json:"districtCode"`
	Sub          *string  `json:"subdistrictCode"`
	Loc          *string  `json:"localityId"`
	Lat          *float64 `json:"lat"`
	Lng          *float64 `json:"lng"`
	ContactName  *string  `json:"contactName"`
	ContactPhone *string  `json:"contactPhone"`
	Note         *string  `json:"note"`
	Active       bool     `json:"active"`
	Generators   int      `json:"generators"`
	Panels       int      `json:"panels"`
	OpenFaults   int      `json:"openFaults"`
}

func (s *Service) Sites(ctx context.Context) ([]Site, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id, s.code, s.name, s.kind,
		concat_ws(' — ', g.name_ar, d.name_ar, l.name_ar), COALESCE(s.address_text, ''), s.governorate_code, s.district_code, s.subdistrict_code, s.locality_id,
		s.lat::float8, s.lng::float8, s.contact_name, s.contact_phone, s.note, s.active,
		(SELECT count(*) FROM power_generators x WHERE x.site_id = s.id AND x.active),
		(SELECT count(*) FROM power_panels x WHERE x.site_id = s.id AND x.active),
		(SELECT count(*) FROM power_faults x WHERE x.site_id = s.id AND x.status IN ('open','in_progress'))
		FROM power_sites s
		LEFT JOIN geo_divisions g ON g.code = s.governorate_code LEFT JOIN geo_divisions d ON d.code = s.district_code
		LEFT JOIN geo_localities l ON l.id = s.locality_id
		ORDER BY s.active DESC, s.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Site{}
	for rows.Next() {
		var v Site
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.Kind, &v.Area, &v.Address, &v.Gov, &v.Dist, &v.Sub, &v.Loc, &v.Lat, &v.Lng, &v.ContactName, &v.ContactPhone, &v.Note, &v.Active, &v.Generators, &v.Panels, &v.OpenFaults); err != nil {
			return nil, err
		}
		v.KindAr = SiteKindAr[v.Kind]
		out = append(out, v)
	}
	return out, rows.Err()
}

// Deactivate إيقاف أي جهاز/موقع/مورد بسبب (ماكو حذف). الموقع ما يتوقف وبيه أجهزة فعّالة.
func (s *Service) Deactivate(ctx context.Context, by core.Actor, what, id, reason string) error {
	r, err := reasonOK(reason)
	if err != nil {
		return err
	}
	table := map[string]string{"site": "power_sites", "generator": "power_generators", "panel": "power_panels", "breaker": "power_breakers", "supplier": "power_suppliers"}[what]
	if table == "" {
		return httpx.NotFound{Msg: "مو موجود"}
	}
	act := ActManage
	if what == "supplier" {
		act = ActSupply
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var busy bool
		switch what {
		case "site":
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_generators WHERE site_id::text = $1 AND active) OR EXISTS (SELECT 1 FROM power_panels WHERE site_id::text = $1 AND active)`, id).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return uerr{Msg: "الموقع بيه مولدات أو لوحات فعّالة — أوقفها أول"}
			}
		case "panel":
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_breakers WHERE panel_id::text = $1 AND active)`, id).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return uerr{Msg: "اللوحة بيها قواطع فعّالة — أوقفها أول"}
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET active = false, deactivated_at = power_now(), deactivated_by = $2, reason = $3 WHERE id::text = $1 AND active`, id, by.ID, r)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "مو موجود أو متوقف من قبل"}
		}
		// المهام المفتوحة عليه تنلغي ويا السبب
		if what == "generator" || what == "panel" || what == "breaker" {
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'cancelled', cancel_reason = $2 WHERE `+what+`_id::text = $1 AND status IN ('open','assigned','accepted','returned')`, id, "الجهاز توقف: "+r); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_plans SET active = false, deactivated_at = power_now(), reason = $2 WHERE `+what+`_id::text = $1 AND active`, id, "الجهاز توقف: "+r); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, act, "power_"+what, id, map[string]any{"active": false}, r)
	})
}

// ═══ ٢ المولدات ═══

var FuelAr = map[string]string{"diesel": "كاز (ديزل)", "petrol": "بنزين", "gas": "غاز"}
var GenStatusAr = map[string]string{"running": "شغالة", "standby": "واقفة (جاهزة)", "down": "عاطلة", "maintenance": "بالصيانة"}

type GeneratorIn struct {
	SiteID       string   `json:"siteId"`
	Name         string   `json:"name"`
	Brand        string   `json:"brand"`
	Model        string   `json:"model"`
	Serial       string   `json:"serial"`
	KVA          float64  `json:"kva"`
	Fuel         string   `json:"fuel"`
	Phases       int      `json:"phases"`
	TankL        *float64 `json:"tankL"`
	RatedLPH     *float64 `json:"ratedLph"`
	OilL         *float64 `json:"oilL"`
	OilInterval  int      `json:"oilIntervalH"`
	RunHours     float64  `json:"runHours"` // بالإضافة بس — بعدها من القراءات
	AmpsCapacity *int     `json:"ampsCapacity"`
	Commissioned string   `json:"commissionedOn"`
}

func (in *GeneratorIn) check() error {
	in.Name = httpx.CleanName(in.Name)
	if err := need(in.Name, 2, 80, "اسم المولدة إجباري (لحد 80 حرف)"); err != nil {
		return err
	}
	if in.SiteID == "" {
		return uerr{Msg: "الموقع إجباري"}
	}
	if in.KVA <= 0 || in.KVA > 5000 {
		return uerr{Msg: "القدرة (KVA) بين 1 و5000"}
	}
	if FuelAr[in.Fuel] == "" {
		return uerr{Msg: "الوقود: كاز، بنزين، أو غاز"}
	}
	if in.Phases == 0 {
		in.Phases = 3
	}
	if in.Phases != 1 && in.Phases != 3 {
		return uerr{Msg: "الفاز: 1 أو 3"}
	}
	if in.OilInterval == 0 {
		in.OilInterval = 250
	}
	if in.OilInterval < 50 || in.OilInterval > 2000 {
		return uerr{Msg: "تبديل الدهن كل 50–2000 ساعة"}
	}
	if in.RunHours < 0 || in.RunHours > 500000 {
		return uerr{Msg: "ساعات التشغيل بين 0 و500,000"}
	}
	for _, p := range []*float64{in.TankL, in.RatedLPH, in.OilL} {
		if p != nil && *p <= 0 {
			return uerr{Msg: "السعات والاستهلاك أرقام موجبة"}
		}
	}
	if in.Commissioned != "" {
		if _, err := clock.ParseDay(in.Commissioned); err != nil {
			return uerr{Msg: "تاريخ التشغيل الأول غلط"}
		}
	}
	return nil
}

func (s *Service) SaveGenerator(ctx context.Context, by core.Actor, id string, in GeneratorIn) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var comm any
	if in.Commissioned != "" {
		comm = in.Commissioned
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_sites WHERE id::text = $1 AND active)`, in.SiteID).Scan(&ok); err != nil || !ok {
			if err == nil {
				err = uerr{Msg: "الموقع مو موجود أو متوقف"}
			}
			return err
		}
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_generators (site_id, name, brand, model, serial, kva, fuel, phases, tank_l, rated_lph, oil_l, oil_interval_h, run_hours, amps_capacity, commissioned_on, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) RETURNING id`,
				in.SiteID, in.Name, nz(in.Brand), nz(in.Model), nz(in.Serial), in.KVA, in.Fuel, in.Phases, nzf(in.TankL), nzf(in.RatedLPH), nzf(in.OilL), in.OilInterval, in.RunHours, in.AmpsCapacity, comm, by.ID).Scan(&id); err != nil {
				return err
			}
		} else { // الساعات ما تتغير من هنا — من القراءات بس
			res, err := tx.ExecContext(ctx, `UPDATE power_generators SET site_id=$2, name=$3, brand=$4, model=$5, serial=$6, kva=$7, fuel=$8, phases=$9, tank_l=$10, rated_lph=$11, oil_l=$12, oil_interval_h=$13, amps_capacity=$14, commissioned_on=$15
				WHERE id::text = $1 AND active`, id, in.SiteID, in.Name, nz(in.Brand), nz(in.Model), nz(in.Serial), in.KVA, in.Fuel, in.Phases, nzf(in.TankL), nzf(in.RatedLPH), nzf(in.OilL), in.OilInterval, in.AmpsCapacity, comm)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "المولدة مو موجودة أو متوقفة"}
			}
		}
		return record(ctx, tx, by, ActManage, "power_generator", id, in, "")
	})
	return id, err
}

// Alert تنبيه على جهاز: warn قريب · danger فات/خطر.
type Alert struct {
	Level string `json:"level"`
	What  string `json:"what"`
}

type Generator struct {
	ID           string   `json:"id"`
	Code         string   `json:"code"`
	SiteID       string   `json:"siteId"`
	Site         string   `json:"site"`
	Name         string   `json:"name"`
	Brand        *string  `json:"brand"`
	Model        *string  `json:"model"`
	Serial       *string  `json:"serial"`
	KVA          float64  `json:"kva"`
	Fuel         string   `json:"fuel"`
	Phases       int      `json:"phases"`
	TankL        *float64 `json:"tankL"`
	RatedLPH     *float64 `json:"ratedLph"`
	OilL         *float64 `json:"oilL"`
	OilInterval  int      `json:"oilIntervalH"`
	RunHours     float64  `json:"runHours"`
	AmpsCapacity *int     `json:"ampsCapacity"`
	Commissioned *string  `json:"commissionedOn"`
	Status       string   `json:"status"`
	StatusAr     string   `json:"statusAr"`
	StatusAt     string   `json:"statusAt"`
	Active       bool     `json:"active"`
	LastReading  *string  `json:"lastReadingAt"`
	FuelPct      *int     `json:"fuelPct"`
	LoadPct      *int     `json:"loadPct"`
	OilDueIn     *float64 `json:"oilDueInH"` // ساعات لتبديل الدهن (سالب = فات)
	OpenFaults   int      `json:"openFaults"`
	LPH30        *float64 `json:"lph30"`     // معدل الاستهلاك لتر/ساعة آخر 30 يوم
	Health       int      `json:"health"`    // 0–100 (POWER.md ٩.٦)
	Alerts       []Alert  `json:"alerts"`
}

func (s *Service) Generators(ctx context.Context, all bool) ([]Generator, error) {
	where := "g.active"
	if all {
		where = "true"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.code, g.site_id, s.name, g.name, g.brand, g.model, g.serial, g.kva::float8, g.fuel, g.phases,
		g.tank_l::float8, g.rated_lph::float8, g.oil_l::float8, g.oil_interval_h, g.run_hours::float8, g.amps_capacity, to_char(g.commissioned_on, 'YYYY-MM-DD'),
		g.status, g.status_at, g.active,
		r.at, r.fuel_pct, r.load_pct,
		g.oil_interval_h - (g.run_hours - COALESCE((SELECT max(fl.run_hours) FROM power_fuel_logs fl WHERE fl.generator_id = g.id AND fl.kind = 'oil_change' AND fl.voided_at IS NULL), 0))::float8,
		(SELECT count(*) FROM power_faults x WHERE x.generator_id = g.id AND x.status IN ('open','in_progress'))
		FROM power_generators g JOIN power_sites s ON s.id = g.site_id
		LEFT JOIN LATERAL (SELECT at, fuel_pct, load_pct FROM power_readings WHERE generator_id = g.id AND voided_at IS NULL ORDER BY at DESC LIMIT 1) r ON true
		WHERE `+where+` ORDER BY g.active DESC, s.name, g.name`)
	if err != nil {
		return nil, err
	}
	out := []Generator{}
	for rows.Next() {
		var v Generator
		var st time.Time
		var last sql.NullTime
		if err := rows.Scan(&v.ID, &v.Code, &v.SiteID, &v.Site, &v.Name, &v.Brand, &v.Model, &v.Serial, &v.KVA, &v.Fuel, &v.Phases, &v.TankL, &v.RatedLPH, &v.OilL, &v.OilInterval, &v.RunHours, &v.AmpsCapacity, &v.Commissioned,
			&v.Status, &st, &v.Active, &last, &v.FuelPct, &v.LoadPct, &v.OilDueIn, &v.OpenFaults); err != nil {
			rows.Close()
			return nil, err
		}
		v.StatusAr, v.StatusAt = GenStatusAr[v.Status], st.Format(time.RFC3339)
		if last.Valid {
			t := last.Time.Format(time.RFC3339)
			v.LastReading = &t
		}
		out = append(out, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lph, err := s.consumption(ctx, 30)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if c, ok := lph[out[i].ID]; ok {
			out[i].LPH30 = &c
		}
		out[i].Alerts, out[i].Health = s.genAlerts(&out[i])
	}
	return out, nil
}

// genAlerts تنبيهات المولدة وصحتها (POWER.md ٩.٦): الدهن، الوقود، القراءة المتأخرة، الأعطال، الاستهلاك.
func (s *Service) genAlerts(g *Generator) ([]Alert, int) {
	out := []Alert{}
	health := 100
	if !g.Active {
		return out, 0
	}
	if g.OilDueIn != nil {
		switch d := *g.OilDueIn; {
		case d <= 0:
			out = append(out, Alert{"danger", "تبديل الدهن فايت بـ" + fmtH(-d) + " ساعة"})
			health -= 25
		case d <= float64(g.OilInterval)*0.1:
			out = append(out, Alert{"warn", "تبديل الدهن بعد " + fmtH(d) + " ساعة"})
			health -= 5
		}
	}
	if g.FuelPct != nil && *g.FuelPct < 25 {
		out = append(out, Alert{"warn", "الوقود " + itoa(*g.FuelPct) + "٪ — اطلب تعبئة"})
		health -= 5
	}
	if g.Status == "running" {
		if g.LastReading == nil {
			out = append(out, Alert{"warn", "شغالة وماكو قراءة مسجّلة"})
			health -= 10
		} else if t, err := time.Parse(time.RFC3339, *g.LastReading); err == nil && s.now().Sub(t) > 24*time.Hour {
			out = append(out, Alert{"warn", "شغالة وآخر قراءة قبل أكثر من 24 ساعة"})
			health -= 10
		}
	}
	if g.LoadPct != nil && *g.LoadPct < 30 && g.Status == "running" {
		out = append(out, Alert{"warn", "الحمل " + itoa(*g.LoadPct) + "٪ — أقل من 30٪ يسبب ترطيب العادم (wet stacking)"})
		health -= 5
	}
	if g.LoadPct != nil && *g.LoadPct > 100 {
		out = append(out, Alert{"danger", "حمل زايد " + itoa(*g.LoadPct) + "٪"})
		health -= 15
	}
	if g.OpenFaults > 0 {
		out = append(out, Alert{"danger", itoa(g.OpenFaults) + " عطل مفتوح"})
		health -= 20 * g.OpenFaults
	}
	if g.Status == "down" {
		health -= 30
	}
	if g.LPH30 != nil && g.RatedLPH != nil && *g.LPH30 > *g.RatedLPH*fuelFactor {
		out = append(out, Alert{"danger", "الاستهلاك " + fmtH(*g.LPH30) + " لتر/ساعة — أعلى من المصنع بـ" + itoa(int((*g.LPH30 / *g.RatedLPH-1)*100)) + "٪"})
		health -= 15
	}
	if health < 0 {
		health = 0
	}
	return out, health
}

// SetGenStatus تغيير حالة المولدة (شغالة/واقفة/عاطلة/بالصيانة) — من الميدان أو المشرف.
func (s *Service) SetGenStatus(ctx context.Context, by core.Actor, act core.Action, id, status, note string) error {
	if GenStatusAr[status] == "" {
		return uerr{Msg: "الحالة: شغالة، واقفة، عاطلة، أو بالصيانة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM power_generators WHERE id::text = $1 AND active FOR UPDATE`, id).Scan(&old); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "المولدة مو موجودة"}
			}
			return err
		}
		if old == status {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET status = $2, status_at = power_now() WHERE id::text = $1`, id, status); err != nil {
			return err
		}
		return record(ctx, tx, by, act, "power_generator", id, map[string]any{"status": map[string]string{"old": old, "new": status}}, note)
	})
}

// ═══ ٣ اللوحات والقواطع ═══

var PanelKindAr = map[string]string{"mdb": "لوحة رئيسية (MDB)", "smdb": "لوحة فرعية (SMDB)", "db": "لوحة توزيع نهائية (DB)", "ats": "مفتاح تحويل (ATS)", "sync": "لوحة تزامن", "meter": "لوحة مقاييس"}
var BreakerKindAr = map[string]string{"mcb": "MCB صغير", "mccb": "MCCB مقولب", "acb": "ACB هوائي", "rccb": "RCCB تفاضلي", "rcbo": "RCBO تفاضلي بحماية", "fuse": "فيوز", "contactor": "كونتاكتر", "isolator": "عازل (سكينة)"}
var BreakerStateAr = map[string]string{"on": "شغال", "off": "مطفي", "tripped": "نازل (فاصل)", "faulty": "عاطل", "locked": "مقفول (LOTO)"}

type PanelIn struct {
	SiteID      string `json:"siteId"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	GeneratorID string `json:"generatorId"`
	RatedA      *int   `json:"ratedA"`
	Note        string `json:"note"`
}

func (s *Service) SavePanel(ctx context.Context, by core.Actor, id string, in PanelIn) (string, error) {
	in.Name = httpx.CleanName(in.Name)
	if err := need(in.Name, 2, 80, "اسم اللوحة إجباري"); err != nil {
		return "", err
	}
	if PanelKindAr[in.Kind] == "" {
		return "", uerr{Msg: "نوع اللوحة غلط"}
	}
	if in.RatedA != nil && (*in.RatedA < 1 || *in.RatedA > 10000) {
		return "", uerr{Msg: "أمبير اللوحة بين 1 و10000"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_sites WHERE id::text = $1 AND active)
			AND ($2 = '' OR EXISTS (SELECT 1 FROM power_generators WHERE id::text = $2 AND active AND site_id::text = $1))`, in.SiteID, in.GeneratorID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "الموقع مو موجود، أو المولدة مو بنفس الموقع"}
		}
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_panels (site_id, name, kind, generator_id, rated_a, note, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
				in.SiteID, in.Name, in.Kind, nz(in.GeneratorID), in.RatedA, nz(in.Note), by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE power_panels SET site_id=$2, name=$3, kind=$4, generator_id=$5, rated_a=$6, note=$7 WHERE id::text = $1 AND active`,
				id, in.SiteID, in.Name, in.Kind, nz(in.GeneratorID), in.RatedA, nz(in.Note))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "اللوحة مو موجودة"}
			}
		}
		return record(ctx, tx, by, ActManage, "power_panel", id, in, "")
	})
	return id, err
}

type BreakerIn struct {
	PanelID    string   `json:"panelId"`
	Label      string   `json:"label"`
	Kind       string   `json:"kind"`
	RatingA    float64  `json:"ratingA"`
	Poles      int      `json:"poles"`
	Curve      string   `json:"curve"`
	BreakingKA *float64 `json:"breakingKa"`
	TripMA     *int     `json:"tripMa"`
}

func (s *Service) SaveBreaker(ctx context.Context, by core.Actor, id string, in BreakerIn) (string, error) {
	in.Label = strings.TrimSpace(in.Label)
	if err := need(in.Label, 2, 120, "شنو يغذي القاطع؟ (الوصف إجباري)"); err != nil {
		return "", err
	}
	if BreakerKindAr[in.Kind] == "" {
		return "", uerr{Msg: "نوع القاطع غلط"}
	}
	if in.RatingA <= 0 || in.RatingA > 6300 {
		return "", uerr{Msg: "أمبير القاطع بين 1 و6300"}
	}
	if in.Poles == 0 {
		in.Poles = 1
	}
	if in.Poles < 1 || in.Poles > 4 {
		return "", uerr{Msg: "عدد الأقطاب 1–4"}
	}
	if in.Curve != "" && !strings.Contains("BCDKZ", in.Curve) || len(in.Curve) > 1 {
		return "", uerr{Msg: "المنحنى: B أو C أو D أو K أو Z"}
	}
	if in.TripMA == nil && (in.Kind == "rccb" || in.Kind == "rcbo") {
		return "", uerr{Msg: "القاطع التفاضلي لازم تحدد حساسيته (mA): 10، 30، 100، 300…"}
	}
	if in.TripMA != nil && in.Kind != "rccb" && in.Kind != "rcbo" {
		return "", uerr{Msg: "حساسية التسريب (ملي أمبير) للقاطع التفاضلي بس"}
	}
	if in.TripMA != nil && !map[int]bool{10: true, 30: true, 100: true, 300: true, 500: true, 1000: true}[*in.TripMA] {
		return "", uerr{Msg: "حساسية التفاضلي: 10، 30، 100، 300، 500، أو 1000 ملي أمبير"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_panels WHERE id::text = $1 AND active)`, in.PanelID).Scan(&ok); err != nil || !ok {
			if err == nil {
				err = uerr{Msg: "اللوحة مو موجودة أو متوقفة"}
			}
			return err
		}
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_breakers (panel_id, label, kind, rating_a, poles, curve, breaking_ka, trip_ma, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
				in.PanelID, in.Label, in.Kind, in.RatingA, in.Poles, nz(in.Curve), nzf(in.BreakingKA), in.TripMA, by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE power_breakers SET panel_id=$2, label=$3, kind=$4, rating_a=$5, poles=$6, curve=$7, breaking_ka=$8, trip_ma=$9 WHERE id::text = $1 AND active`,
				id, in.PanelID, in.Label, in.Kind, in.RatingA, in.Poles, nz(in.Curve), nzf(in.BreakingKA), in.TripMA)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "القاطع مو موجود"}
			}
		}
		return record(ctx, tx, by, ActManage, "power_breaker", id, in, "")
	})
	return id, err
}

type Panel struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	SiteID      string    `json:"siteId"`
	Site        string    `json:"site"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	KindAr      string    `json:"kindAr"`
	GeneratorID *string   `json:"generatorId"`
	Generator   *string   `json:"generator"`
	RatedA      *int      `json:"ratedA"`
	Note        *string   `json:"note"`
	Active      bool      `json:"active"`
	Breakers    []Breaker `json:"breakers"`
}

type Breaker struct {
	ID         string   `json:"id"`
	Code       string   `json:"code"`
	PanelID    string   `json:"panelId"`
	Label      string   `json:"label"`
	Kind       string   `json:"kind"`
	KindAr     string   `json:"kindAr"`
	RatingA    float64  `json:"ratingA"`
	Poles      int      `json:"poles"`
	Curve      *string  `json:"curve"`
	BreakingKA *float64 `json:"breakingKa"`
	TripMA     *int     `json:"tripMa"`
	State      string   `json:"state"`
	StateAr    string   `json:"stateAr"`
	StateAt    string   `json:"stateAt"`
	LastTest   *string  `json:"lastTestOn"`
	Trips7     int      `json:"trips7"`
	OpenFaults int      `json:"openFaults"`
	Active     bool     `json:"active"`
}

// Panels اللوحات وقواطعها (الفعّالة).
func (s *Service) Panels(ctx context.Context) ([]Panel, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.code, p.site_id, s.name, p.name, p.kind, p.generator_id, g.name, p.rated_a, p.note, p.active
		FROM power_panels p JOIN power_sites s ON s.id = p.site_id LEFT JOIN power_generators g ON g.id = p.generator_id
		WHERE p.active ORDER BY s.name, p.name`)
	if err != nil {
		return nil, err
	}
	out := []Panel{}
	idx := map[string]int{}
	for rows.Next() {
		var v Panel
		if err := rows.Scan(&v.ID, &v.Code, &v.SiteID, &v.Site, &v.Name, &v.Kind, &v.GeneratorID, &v.Generator, &v.RatedA, &v.Note, &v.Active); err != nil {
			rows.Close()
			return nil, err
		}
		v.KindAr, v.Breakers = PanelKindAr[v.Kind], []Breaker{}
		idx[v.ID] = len(out)
		out = append(out, v)
	}
	rows.Close()
	bs, err := s.Breakers(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, b := range bs {
		if i, ok := idx[b.PanelID]; ok {
			out[i].Breakers = append(out[i].Breakers, b)
		}
	}
	return out, nil
}

func (s *Service) Breakers(ctx context.Context, id string) ([]Breaker, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT b.id, b.code, b.panel_id, b.label, b.kind, b.rating_a::float8, b.poles, b.curve, b.breaking_ka::float8, b.trip_ma, b.state, b.state_at,
		to_char(b.last_test_on, 'YYYY-MM-DD'),
		(SELECT count(*) FROM power_breaker_events e WHERE e.breaker_id = b.id AND e.kind = 'trip' AND e.at > power_now() - interval '7 days'),
		(SELECT count(*) FROM power_faults f WHERE f.breaker_id = b.id AND f.status IN ('open','in_progress')), b.active
		FROM power_breakers b WHERE b.active AND ($1 = '' OR b.id::text = $1) ORDER BY b.code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Breaker{}
	for rows.Next() {
		var v Breaker
		var at time.Time
		if err := rows.Scan(&v.ID, &v.Code, &v.PanelID, &v.Label, &v.Kind, &v.RatingA, &v.Poles, &v.Curve, &v.BreakingKA, &v.TripMA, &v.State, &at, &v.LastTest, &v.Trips7, &v.OpenFaults, &v.Active); err != nil {
			return nil, err
		}
		v.KindAr, v.StateAr, v.StateAt = BreakerKindAr[v.Kind], BreakerStateAr[v.State], at.Format(time.RFC3339)
		out = append(out, v)
	}
	return out, rows.Err()
}

// ═══ ٤ الكادر الميداني ═══

var SkillAr = map[string]string{"generator": "مولدات", "electric": "كهرباء", "mechanic": "ميكانيك", "fuel": "وقود"}

type StaffIn struct {
	AccountID  string   `json:"accountId"`
	Skills     []string `json:"skills"`
	Level      int      `json:"level"`
	HomeSiteID string   `json:"homeSiteId"`
	MaxOpen    int      `json:"maxOpen"`
	Available  bool     `json:"available"`
	Note       string   `json:"note"`
}

func (s *Service) SaveStaff(ctx context.Context, by core.Actor, in StaffIn) error {
	if len(in.Skills) == 0 {
		return uerr{Msg: "مهارة وحدة على الأقل"}
	}
	for _, k := range in.Skills {
		if SkillAr[k] == "" {
			return uerr{Msg: "المهارات: مولدات، كهرباء، ميكانيك، وقود"}
		}
	}
	if in.Level == 0 {
		in.Level = 2
	}
	if in.Level < 1 || in.Level > 3 {
		return uerr{Msg: "المستوى 1 (مبتدئ) – 3 (خبير)"}
	}
	if in.MaxOpen == 0 {
		in.MaxOpen = 6
	}
	if in.MaxOpen < 1 || in.MaxOpen > 30 {
		return uerr{Msg: "أقصى مهام مفتوحة 1–30"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active
			AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $3))`, in.AccountID, s.today(), string(ActField)).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "الموظف لازم يحمل صلاحية «الفني الميداني» (power.field)"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO power_staff (account_id, skills, level, home_site_id, max_open, available, note, updated_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (account_id) DO UPDATE SET skills = EXCLUDED.skills, level = EXCLUDED.level, home_site_id = EXCLUDED.home_site_id, max_open = EXCLUDED.max_open,
			available = EXCLUDED.available, note = EXCLUDED.note, updated_by = EXCLUDED.updated_by, updated_at = power_now()`,
			in.AccountID, pqArray(in.Skills), in.Level, nz(in.HomeSiteID), in.MaxOpen, in.Available, nz(in.Note), by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "power_staff", in.AccountID, in, "")
	})
}

// pqArray مصفوفة نصوص لـPostgreSQL (القيم من قائمة معروفة).
func pqArray(v []string) string {
	q := make([]string, len(v))
	for i, x := range v {
		q[i] = `"` + strings.ReplaceAll(strings.ReplaceAll(x, `\`, `\\`), `"`, `\"`) + `"`
	}
	return "{" + strings.Join(q, ",") + "}"
}
