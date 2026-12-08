// Package fleet — سيارات الشركة (`docs/rules/FLEET.md`، مسودة ويا القرارات المفوّضة ت٣٤): السيارة وورقها،
// المشوار بالعداد، سجل الوقود (بوصل) والزيت والصيانة والتنظيف، والتقييم اليومي، والتنبيهات.
// المرحلة ب (phaseb.go): الحجز المسبق، تقييم المشوار، الأعطال والحوادث. ⏸️ القطع، الغسل، بطاقات الوقود، السوّاق المخوّل.
package fleet

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/files"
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
	case strings.Contains(msg, "fleet: "):
		return uerr{Msg: msg[strings.Index(msg, "fleet: ")+len("fleet: "):]}
	case strings.Contains(msg, "fleet_vehicles_plate"):
		return uerr{Msg: "رقم السيارة مسجّل من قبل"}
	case strings.Contains(msg, "fleet_missions_open_vehicle"):
		return uerr{Msg: "السيارة بمشوار مفتوح — لازم ينتهي أول"}
	case strings.Contains(msg, "fleet_missions_open_driver"):
		return uerr{Msg: "عندك (أو عند السوّاق) مشوار مفتوح — أنهيه أول"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func nz(v string) any {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return v
}

func (s *Service) holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	// مراجعة 12-04: روابط التنبيهات كلها لصفحة «السيارات» (fleet.monitor) — فالمستلم لازم يفتحها (چان اللي يحمل fleet.manage بس يوصله رابط 404).
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $3) ORDER BY a.id`, s.today(), string(act), string(ActMonitor))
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

func notifyAll(ctx context.Context, tx *sql.Tx, to []string, title, link, key string) error {
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "fleet", Title: title, Link: link, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ ١ السيارات ═══

type VehicleIn struct {
	Name  string `json:"name"`
	Plate string `json:"plate"`
	Model string `json:"model"`
	Year  *int   `json:"year"`
	Fuel  string `json:"fuel"`
	Odo   int    `json:"odometer"` // بالإضافة بس — بعدها يتحدث من المشاوير
}

// FuelAr أنواع الوقود (نفس قيد القاعدة).
var FuelAr = map[string]string{"petrol": "بنزين", "diesel": "ديزل", "hybrid": "هايبرد", "electric": "كهرباء", "gas": "غاز"}

// check مراجعة الهجوم L16/L49: كل حقل برسالته (چان قيد القاعدة يرجع رسالة وحدة تلوم الاسم والرقم، والرقم الكبير 500).
func (in *VehicleIn) check(add bool) error {
	in.Name, in.Plate, in.Model, in.Fuel = httpx.CleanName(in.Name), strings.TrimSpace(in.Plate), strings.TrimSpace(in.Model), strings.TrimSpace(in.Fuel)
	if l := utf8.RuneCountInString(in.Name); l < 2 || l > 80 {
		return uerr{Msg: "اسم السيارة إجباري (لحد 80 حرف)"}
	}
	if utf8.RuneCountInString(in.Model) > 80 {
		return uerr{Msg: "الموديل لحد 80 حرف"}
	}
	if in.Year != nil && (*in.Year < 1980 || *in.Year > 2100) {
		return uerr{Msg: "سنة الصنع بين 1980 و2100"}
	}
	if in.Fuel != "" && FuelAr[in.Fuel] == "" {
		return uerr{Msg: "الوقود: بنزين، ديزل، هايبرد، كهرباء أو غاز"}
	}
	if !add {
		return nil
	}
	if l := utf8.RuneCountInString(in.Plate); l < 2 || l > 20 {
		return uerr{Msg: "رقم السيارة إجباري (لحد 20 حرف)"}
	}
	if in.Odo < 0 || in.Odo > 3_000_000 {
		return uerr{Msg: "العداد بين 0 و3,000,000"}
	}
	return nil
}

func (s *Service) AddVehicle(ctx context.Context, by core.Actor, in VehicleIn) (string, error) {
	if err := in.check(true); err != nil {
		return "", err
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_vehicles (name, plate, model, year, fuel, odometer, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			in.Name, in.Plate, nz(in.Model), in.Year, nz(in.Fuel), in.Odo, by.ID).Scan(&id); err != nil {
			if strings.Contains(err.Error(), "fleet_vehicles_plate") {
				return uerr{Msg: "هالرقم مسجل لسيارة ثانية"}
			}
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_vehicle", id, in, "")
	})
	return id, err
}

// EditVehicle الاسم والموديل والسنة والوقود (الرقم والعداد ما يتغيرون من هنا).
func (s *Service) EditVehicle(ctx context.Context, by core.Actor, id string, in VehicleIn) error {
	if err := in.check(false); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE fleet_vehicles SET name = $2, model = $3, year = $4, fuel = $5 WHERE id::text = $1 AND active`,
			id, in.Name, nz(in.Model), in.Year, nz(in.Fuel))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		return record(ctx, tx, by, ActManage, "fleet_vehicle", id, in, "")
	})
}

// DeactivateVehicle ١.٢ ما تنحذف — تتوقف بسبب، وما تتوقف وهي بمشوار.
func (s *Service) DeactivateVehicle(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الإيقاف إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM fleet_vehicles WHERE id::text = $1 FOR UPDATE`, id); err != nil { // مراجعة 12-04: ويا بدء المشوار
			return err
		}
		var busy bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM fleet_missions WHERE vehicle_id::text = $1 AND status = 'open')`, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return uerr{Msg: "السيارة بمشوار مفتوح"}
		}
		res, err := tx.ExecContext(ctx, `UPDATE fleet_vehicles SET active = false, deactivated_at = now(), reason = $2 WHERE id::text = $1 AND active`, id, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		return record(ctx, tx, by, ActManage, "fleet_vehicle", id, map[string]any{"active": false}, reason)
	})
}

type DocIn struct {
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	ExpiresOn string `json:"expiresOn"`
	Note      string `json:"note"`
}

var DocAr = map[string]string{"insurance": "التأمين", "registration": "السنوية", "inspection": "الفحص الدوري", "other": "ورقة"}

func (s *Service) AddDocument(ctx context.Context, by core.Actor, vehicle string, in DocIn) error {
	if DocAr[in.Kind] == "" {
		return uerr{Msg: "نوع الورقة: تأمين، سنوية، فحص دوري، أو غيرها"}
	}
	exp, err := clock.ParseDay(in.ExpiresOn)
	if err != nil {
		return uerr{Msg: "تاريخ الانتهاء إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_documents (vehicle_id, kind, label, expires_on, note, by_id)
			SELECT id, $2, $3, $4, $5, $6 FROM fleet_vehicles WHERE id::text = $1 AND active RETURNING id`, vehicle, in.Kind, nz(in.Label), exp, nz(in.Note), by.ID).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "السيارة مو موجودة أو متوقفة"}
			}
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_document", id, in, "")
	})
}

// Alert تنبيه على سيارة: warn (قريب) · danger (فات).
type Alert struct {
	Level string `json:"level"`
	What  string `json:"what"`
	Key   string `json:"-"` // للتبليغ مرة وحدة
}

type Vehicle struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Plate    string   `json:"plate"`
	Model    *string  `json:"model"`
	Year     *int     `json:"year"`
	Fuel     *string  `json:"fuel"`
	Odometer int      `json:"odometer"`
	Active   bool     `json:"active"`
	OnTrip   *string  `json:"onTrip"` // اسم السوّاق إذا بمشوار
	Rated    *float64 `json:"ratedToday"`
	Alerts   []Alert  `json:"alerts"`
	Overdue  bool     `json:"maintenanceOverdue"` // ٤.٤
	Replace  *string  `json:"replaceSuggestion"`  // ٤.٥ ليش نقترح استبدالها (فاضي = لا)
}

// alerts ٤.١ و١.٣ بمكان واحد (القائمة والفاحص وبدء المشوار).
func (s *Service) alerts(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, vehicle string, odo int) ([]Alert, bool, error) {
	today := s.today()
	out := []Alert{}
	overdue := false
	// مراجعة 12-04: «غيرها» كل اسم بروحه، والحالية = الأبعد انتهاءً (مو آخر وحدة انكتبت)
	rows, err := x.QueryContext(ctx, `SELECT DISTINCT ON (kind, CASE WHEN kind = 'other' THEN COALESCE(label, '') ELSE '' END) id, kind, label, expires_on
		FROM fleet_documents WHERE vehicle_id::text = $1 ORDER BY kind, CASE WHEN kind = 'other' THEN COALESCE(label, '') ELSE '' END, expires_on DESC, at DESC`, vehicle)
	if err != nil {
		return nil, false, err
	}
	for rows.Next() {
		var id, kind string
		var label sql.NullString
		var exp time.Time
		if err := rows.Scan(&id, &kind, &label, &exp); err != nil {
			rows.Close()
			return nil, false, err
		}
		name := DocAr[kind]
		if label.Valid {
			name = label.String
		}
		switch days := int(exp.Sub(today).Hours() / 24); {
		case days < 0:
			out = append(out, Alert{"danger", name + " منتهية من " + clock.Format(exp), "docexp:" + id})
		case days <= 30:
			out = append(out, Alert{"warn", fmt.Sprintf("%s تنتهي بعد %d يوم", name, days), "docsoon:" + id})
		}
	}
	rows.Close()
	// ٤.٣ عطل أو حادث مفتوح = السيارة «بالصيانة» — نفس قفل الصيانة الفايتة (المسؤول يبدي بسبب)
	ir, err := x.QueryContext(ctx, `SELECT id, code, kind FROM fleet_incidents WHERE vehicle_id::text = $1 AND status = 'open' AND kind IN ('fault','accident') ORDER BY reported_at`, vehicle)
	if err != nil {
		return nil, false, err
	}
	for ir.Next() {
		var id, code, kind string
		if err := ir.Scan(&id, &code, &kind); err != nil {
			ir.Close()
			return nil, false, err
		}
		overdue = true
		out = append(out, Alert{"danger", IncidentAr[kind] + " مفتوح " + code + " — بالصيانة", "inc:" + id})
	}
	ir.Close()
	// ٤.٢ القطع الحالية: قبل 2000 كم أو 30 يوم = قرّب، وفات = أحمر (تنبيه بس — ما تقفل السيارة)
	pr, err := x.QueryContext(ctx, `SELECT id, name, installed_km + life_km, (installed_on + make_interval(months => life_months))::date
		FROM fleet_parts WHERE vehicle_id::text = $1 AND replaced_by IS NULL ORDER BY name`, vehicle)
	if err != nil {
		return nil, false, err
	}
	for pr.Next() {
		var id, name string
		var dueKm sql.NullInt64
		var dueOn sql.NullTime
		if err := pr.Scan(&id, &name, &dueKm, &dueOn); err != nil {
			pr.Close()
			return nil, false, err
		}
		switch {
		case (dueKm.Valid && int(dueKm.Int64) <= odo) || (dueOn.Valid && dueOn.Time.Before(today)):
			out = append(out, Alert{"danger", name + " خلص عمرها — بدّلها", "part:" + id})
		case (dueKm.Valid && int(dueKm.Int64) <= odo+2000) || (dueOn.Valid && !dueOn.Time.After(today.AddDate(0, 0, 30))):
			out = append(out, Alert{"warn", name + " قرّب تبديلها (2000 كم أو 30 يوم)", "partsoon:" + id})
		}
	}
	pr.Close()
	rows, err = x.QueryContext(ctx, `SELECT DISTINCT ON (kind) id, kind, next_on, next_km FROM fleet_logs
		WHERE vehicle_id::text = $1 AND kind IN ('oil','maintenance') AND voided_at IS NULL ORDER BY kind, at DESC`, vehicle)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind string
		var on sql.NullTime
		var km sql.NullInt64
		if err := rows.Scan(&id, &kind, &on, &km); err != nil {
			return nil, false, err
		}
		name := map[string]string{"oil": "تبديل الزيت", "maintenance": "الصيانة"}[kind]
		switch {
		case (on.Valid && on.Time.Before(today)) || (km.Valid && int(km.Int64) <= odo):
			overdue = true
			out = append(out, Alert{"danger", name + " فايت موعده", "due:" + id})
		case (on.Valid && !on.Time.After(today.AddDate(0, 0, 30))) || (km.Valid && int(km.Int64) <= odo+2000):
			out = append(out, Alert{"warn", name + " قرّب (30 يوم أو 2000 كم)", "soon:" + id})
		}
	}
	return out, overdue, rows.Err()
}

func (s *Service) Vehicles(ctx context.Context, all bool) ([]Vehicle, error) {
	where := `v.active`
	if all {
		where = `true`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id, v.name, v.plate, v.model, v.year, v.fuel, v.odometer, v.active,
		(SELECT a.display_name FROM fleet_missions m JOIN accounts a ON a.id = m.driver_id WHERE m.vehicle_id = v.id AND m.status = 'open'),
		(SELECT r.score::float8 FROM fleet_ratings r WHERE r.vehicle_id = v.id AND r.day = $1)
		FROM fleet_vehicles v WHERE `+where+` ORDER BY v.active DESC, v.name`, s.today())
	if err != nil {
		return nil, err
	}
	out := []Vehicle{}
	for rows.Next() {
		var v Vehicle
		if err := rows.Scan(&v.ID, &v.Name, &v.Plate, &v.Model, &v.Year, &v.Fuel, &v.Odometer, &v.Active, &v.OnTrip, &v.Rated); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, v)
	}
	rows.Close()
	for i := range out {
		if out[i].Alerts, out[i].Overdue, err = s.alerts(ctx, s.DB, out[i].ID, out[i].Odometer); err != nil {
			return nil, err
		}
	}
	why, err := s.replaceSuggestions(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if w, ok := why[out[i].ID]; ok {
			out[i].Replace = &w
		}
	}
	return out, nil
}

// ═══ ٢ المشوار ═══

type TripIn struct {
	VehicleID   string `json:"vehicleId"`
	DriverID    string `json:"driverId"` // المسؤول بس يبدي لغيره (٢.٣)
	Purpose     string `json:"purpose"`
	Destination string `json:"destination"`
	StartKm     int    `json:"startKm"`
	Override    string `json:"override"` // ٤.٤ صيانة فايتة — المسؤول بس، بسبب
}

// StartTrip byManager = جاي من «إداري السيارات» (يگدر يحدد السوّاق ويتجاوز الصيانة الفايتة بسبب).
func (s *Service) StartTrip(ctx context.Context, by core.Actor, in TripIn, byManager bool) (string, error) {
	in.Purpose, in.Destination, in.Override = strings.TrimSpace(in.Purpose), strings.TrimSpace(in.Destination), strings.TrimSpace(in.Override)
	if !byManager {
		in.DriverID, in.Override = by.ID, ""
	}
	if utf8.RuneCountInString(in.Purpose) < 3 || utf8.RuneCountInString(in.Destination) < 2 {
		return "", uerr{Msg: "الغرض والوجهة إجباريين"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var odo int
		var name string
		err := tx.QueryRowContext(ctx, `SELECT odometer, name FROM fleet_vehicles WHERE id::text = $1 AND active FOR UPDATE`, in.VehicleID).Scan(&odo, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if err != nil {
			return err
		}
		if in.StartKm < odo { // ٢.٤
			return uerr{Msg: fmt.Sprintf("عداد البداية أقل من عداد السيارة (%d) — تأكد من الرقم", odo)}
		}
		if in.StartKm > 3000000 { // مراجعة 12-04 (ثانية): حد العمود — 400 مو 500
			return uerr{Msg: "العداد أكثر من 3,000,000 — تأكد من الرقم"}
		}
		if in.StartKm > odo+2000 { // مراجعة 12-04: غلطة رقم تقفل السيارة — الفرق الكبير يصححه المسؤول بسبب
			return uerr{Msg: fmt.Sprintf("عداد البداية أكثر من عداد السيارة (%d) بـ2000 كم — تأكد، أو خل إداري السيارات يصحح العداد", odo)}
		}
		var driverOK bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, in.DriverID).Scan(&driverOK); err != nil {
			return err
		}
		if !driverOK {
			return uerr{Msg: "السوّاق لازم موظف فعال"}
		}
		al, overdue, err := s.alerts(ctx, tx, in.VehicleID, in.StartKm)
		if err != nil {
			return err
		}
		if overdue && utf8.RuneCountInString(in.Override) < 3 {
			why := "صيانتها فايتة"
			for _, a := range al {
				if a.Level == "danger" && strings.HasPrefix(a.Key, "inc:") {
					why = "عليها " + a.What
					break
				}
			}
			if byManager {
				return uerr{Msg: name + " " + why + " — اكتب سبب البدء رغم هذا"}
			}
			return uerr{Msg: name + " " + why + " — كلّم إداري السيارات"}
		}
		if !overdue {
			in.Override = ""
		}
		// ٢.٦ الحجز الموافق للسوّاق على هالسيارة (من ساعة قبل بدايته لحد نهايته) ينربط — وبلا حجز يمشي والمراقب يشوفه
		var rsv sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT id FROM fleet_reservations WHERE vehicle_id::text = $1 AND requester_id::text = $2 AND status = 'approved'
			AND $3::timestamptz BETWEEN from_at - interval '1 hour' AND to_at ORDER BY from_at LIMIT 1`, in.VehicleID, in.DriverID, s.now()).Scan(&rsv); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_missions (vehicle_id, driver_id, purpose, destination, start_km, override, started_by, reservation_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			in.VehicleID, in.DriverID, in.Purpose, in.Destination, in.StartKm, nz(in.Override), by.ID, rsv).Scan(&id); err != nil {
			return err
		}
		// ١.٤ السوّاق المخوّل (قبول النظام): إجازة منتهية، سيارة مو مسموحة، أو تخويل مسحوب ← تنبيه للمراقب (ما يمنع)
		issue, err := s.driverIssue(ctx, tx, in.DriverID, in.VehicleID)
		if err != nil {
			return err
		}
		if issue != "" {
			to, err := s.holders(ctx, tx, ActMonitor)
			if err != nil {
				return err
			}
			var driver string
			if err := tx.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, in.DriverID).Scan(&driver); err != nil {
				return err
			}
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("مشوار %s ويا %s: %s", name, driver, issue), "/admin/fleet?tab=trips", "fleet-trip-driver:"+id); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActUse, "fleet_mission", id, in, in.Override)
	})
	return id, err
}

// EndTrip ٢.٥ السوّاق أو المسؤول: عداد النهاية ≥ البداية و≤ 2000 كم، والسيارة ياخذ عدادها.
func (s *Service) EndTrip(ctx context.Context, by core.Actor, id string, endKm int, byManager bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		// مراجعة 12-04: السيارة أول ثم المشوار (نفس ترتيب البدء — بدونه deadlock)
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM fleet_vehicles WHERE id = (SELECT vehicle_id FROM fleet_missions WHERE id::text = $1) FOR UPDATE`, id); err != nil {
			return err
		}
		var driver, vehicle, st string
		var start int
		err := tx.QueryRowContext(ctx, `SELECT driver_id, vehicle_id, status, start_km FROM fleet_missions WHERE id::text = $1 FOR UPDATE`, id).Scan(&driver, &vehicle, &st, &start)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !byManager && driver != by.ID) {
			return httpx.NotFound{Msg: "المشوار مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "open" {
			return uerr{Msg: "المشوار منتهي من قبل"}
		}
		if endKm < start {
			return uerr{Msg: fmt.Sprintf("عداد النهاية أقل من البداية (%d)", start)}
		}
		if endKm > 3000000 { // مراجعة 12-04 (ثانية): حد العمود — 400 مو 500
			return uerr{Msg: "العداد أكثر من 3,000,000 — تأكد من الرقم"}
		}
		if endKm-start > 2000 {
			return uerr{Msg: "أكثر من 2000 كم بمشوار وحد — تأكد من الرقم"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fleet_missions SET status = 'done', end_km = $2, ended_by = $3, ended_at = now() WHERE id::text = $1`, id, endKm, by.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fleet_vehicles SET odometer = GREATEST(odometer, $2) WHERE id = $1`, vehicle, endKm); err != nil {
			return err
		}
		return record(ctx, tx, by, ActUse, "fleet_mission", id, map[string]any{"endKm": endKm}, "")
	})
}

// CancelTrip مراجعة 12-04: المسؤول يلغي مشوار مفتوح انفتح غلط (بسبب) — العداد ما يتغير.
func (s *Service) CancelTrip(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الإلغاء إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE fleet_missions SET status = 'cancelled', cancel_reason = $2, ended_by = $3, ended_at = now() WHERE id::text = $1 AND status = 'open'`, id, reason, by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المشوار مو مفتوح"}
		}
		return record(ctx, tx, by, ActManage, "fleet_mission", id, map[string]any{"status": "cancelled"}, reason)
	})
}

// SetOdometer مراجعة 12-04: تصحيح عداد السيارة (فوگ أو جوّا) بسبب — بس إذا ماكو مشوار مفتوح.
func (s *Service) SetOdometer(ctx context.Context, by core.Actor, id string, odometer int, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب التصحيح إجباري"}
	}
	if odometer < 0 || odometer > 3000000 {
		return uerr{Msg: "العداد بين 0 و3,000,000"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old int
		err := tx.QueryRowContext(ctx, `SELECT odometer FROM fleet_vehicles WHERE id::text = $1 AND active FOR UPDATE`, id).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if err != nil {
			return err
		}
		var busy bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM fleet_missions WHERE vehicle_id::text = $1 AND status = 'open')`, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return uerr{Msg: "السيارة بمشوار مفتوح — أنهيه أو ألغه أول"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fleet_vehicles SET odometer = $2 WHERE id::text = $1`, id, odometer); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_vehicle", id, map[string]any{"odometer": map[string]int{"from": old, "to": odometer}}, reason)
	})
}

type Trip struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	VehicleID   string     `json:"vehicleId"`
	Vehicle     string     `json:"vehicle"`
	Plate       string     `json:"plate"`
	Driver      string     `json:"driver"`
	Purpose     string     `json:"purpose"`
	Destination string     `json:"destination"`
	StartKm     int        `json:"startKm"`
	EndKm       *int       `json:"endKm"`
	Distance    *int       `json:"distance"`
	Status      string     `json:"status"`
	Override    *string    `json:"override"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     *time.Time `json:"endedAt"`
	DriverID    string     `json:"driverId"`
	Reserved    *string    `json:"reservation"` // ٢.٦ رقم الحجز (فاضي = بلا حجز)
	Rating      *float64   `json:"rating"`      // ٢.٧ معدل تقييم المشوار (1–5)
}

func (s *Service) trips(ctx context.Context, where string, args ...any) ([]Trip, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.code, v.id, v.name, v.plate, a.display_name, m.purpose, m.destination, m.start_km, m.end_km, m.status, m.override, m.started_at, m.ended_at,
		m.driver_id, rv.code, (tr.commitment + tr.care + tr.driving + tr.cleanliness)::float8 / 4
		FROM fleet_missions m JOIN fleet_vehicles v ON v.id = m.vehicle_id JOIN accounts a ON a.id = m.driver_id
		LEFT JOIN fleet_reservations rv ON rv.id = m.reservation_id LEFT JOIN fleet_trip_ratings tr ON tr.mission_id = m.id WHERE `+where+` ORDER BY m.started_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trip{}
	for rows.Next() {
		var t Trip
		if err := rows.Scan(&t.ID, &t.Code, &t.VehicleID, &t.Vehicle, &t.Plate, &t.Driver, &t.Purpose, &t.Destination, &t.StartKm, &t.EndKm, &t.Status, &t.Override, &t.StartedAt, &t.EndedAt,
			&t.DriverID, &t.Reserved, &t.Rating); err != nil {
			return nil, err
		}
		if t.EndKm != nil && t.Status == "done" {
			d := *t.EndKm - t.StartKm
			t.Distance = &d
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Drivers الموظفين الفعّالين (للمسؤول يبدي مشوار لسوّاق) — الاسم بس.
func (s *Service) Drivers(ctx context.Context) ([]Person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active AND NOT is_owner ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) MyTrips(ctx context.Context, by core.Actor) ([]Trip, error) {
	return s.trips(ctx, `m.driver_id = $1`, by.ID)
}

// Trips open = المفتوحة · وإلا آخر 500 (ويا سيارة معيّنة اختياري).
func (s *Service) Trips(ctx context.Context, open bool, vehicle string) ([]Trip, error) {
	where, args := `true`, []any{}
	if vehicle != "" {
		where, args = `m.vehicle_id::text = $1`, append(args, vehicle)
	}
	if open {
		where += ` AND m.status = 'open'`
	}
	return s.trips(ctx, where, args...)
}

// ═══ ٣ السجل ═══

type LogIn struct {
	VehicleID string  `json:"vehicleId"`
	Kind      string  `json:"kind"`
	Cost      int64   `json:"cost"`
	Odometer  *int    `json:"odometer"`
	Liters    float64 `json:"liters"`
	Station   string  `json:"station"`
	ReceiptNo string  `json:"receiptNo"`
	NextOn    string  `json:"nextOn"`
	NextKm    *int    `json:"nextKm"`
	Note      string  `json:"note"`
}

var KindAr = map[string]string{"fuel": "وقود", "oil": "تبديل زيت", "maintenance": "صيانة", "cleaning": "تنظيف"}

// AddLog fuel = بوصل (receipt) ولترات · oil/maintenance ويا الموعد الجاي (تاريخ أو كم) · cleaning.
// ٣.٣ الوقود: أعلى من معدل آخر 5 تعبئات بـ40٪ ← مأشّر ويتبلّغ المراقب.
func (s *Service) AddLog(ctx context.Context, by core.Actor, act core.Action, in LogIn, receiptName string, receipt io.Reader) (string, error) {
	if KindAr[in.Kind] == "" {
		return "", uerr{Msg: "النوع: وقود، زيت، صيانة، تنظيف"}
	}
	if in.Cost < 0 || in.Liters < 0 {
		return "", uerr{Msg: "ماكو أرقام بالسالب"}
	}
	if in.Odometer != nil && (*in.Odometer < 0 || *in.Odometer > 3000000) {
		return "", uerr{Msg: "العداد بين 0 و3,000,000"}
	}
	if in.Kind == "fuel" && (receipt == nil || in.Liters <= 0 || in.Cost <= 0) {
		return "", uerr{Msg: "الوقود بوصل (صورة) ومبلغ ولترات — إجباري"}
	}
	var nextOn any
	if in.Kind == "oil" || in.Kind == "maintenance" {
		if strings.TrimSpace(in.NextOn) != "" {
			d, err := clock.ParseDay(in.NextOn)
			if err != nil || !d.After(s.today()) {
				return "", uerr{Msg: "الموعد الجاي بالمستقبل"}
			}
			nextOn = d
		}
		if nextOn == nil && in.NextKm == nil {
			return "", uerr{Msg: "حدد الموعد الجاي (تاريخ أو كم) — منه ينحسب التنبيه"}
		}
	} else {
		in.NextOn, in.NextKm = "", nil
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var odo int
		var name string
		err := tx.QueryRowContext(ctx, `SELECT odometer, name FROM fleet_vehicles WHERE id::text = $1 AND active FOR UPDATE`, in.VehicleID).Scan(&odo, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if err != nil {
			return err
		}
		// مراجعة 12-04: عداد السجل بين عداد السيارة و+2000 (غلطة رقم چانت تقفل السيارة للأبد)
		if in.Odometer != nil && (*in.Odometer < odo || *in.Odometer > odo+2000 || *in.Odometer > 3000000) {
			return uerr{Msg: fmt.Sprintf("العداد لازم بين %d و%d (عداد السيارة) — الفرق الكبير يصححه إداري السيارات", odo, odo+2000)}
		}
		cur := odo
		if in.Odometer != nil {
			cur = *in.Odometer
		}
		if in.NextKm != nil && *in.NextKm <= cur {
			return uerr{Msg: fmt.Sprintf("الكم الجاي لازم أكثر من العداد (%d)", cur)}
		}
		var file any
		if receipt != nil {
			ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "fleet", Purpose: "fuel_receipt", Action: act, Name: receiptName, Body: receipt, Kinds: files.ImagesPDFs})
			if err != nil {
				return err
			}
			file = ref.ID
		}
		anomaly := false
		if in.Kind == "fuel" {
			var avg sql.NullFloat64
			if err := tx.QueryRowContext(ctx, `SELECT avg(cost)::float8 FROM (SELECT cost FROM fleet_logs WHERE vehicle_id::text = $1 AND kind = 'fuel' AND voided_at IS NULL ORDER BY at DESC LIMIT 5) x`, in.VehicleID).Scan(&avg); err != nil {
				return err
			}
			anomaly = avg.Valid && avg.Float64 > 0 && float64(in.Cost) > avg.Float64*1.4
		}
		var liters any
		if in.Liters > 0 {
			liters = in.Liters
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_logs (vehicle_id, kind, cost, odometer, liters, station, receipt_no, receipt_id, next_on, next_km, note, anomaly, by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING id`,
			in.VehicleID, in.Kind, in.Cost, in.Odometer, liters, nz(in.Station), nz(in.ReceiptNo), file, nextOn, in.NextKm, nz(in.Note), anomaly, by.ID).Scan(&id); err != nil {
			return err
		}
		// مراجعة 12-04 (ثانية): وصل الموظف (fleet.use) دليل بس — ما يحرّك عداد السيارة (چان يگدر يدفعه لگدام بلا مشوار ويقفلها على غيره
		// ويخلّي صيانتها «فايتة»). العداد يتحرك من نهاية المشوار وتصحيح المسؤول وسجلات المسؤول بس (FLEET.md ١.١)
		if in.Odometer != nil && act == ActManage {
			if _, err := tx.ExecContext(ctx, `UPDATE fleet_vehicles SET odometer = GREATEST(odometer, $2) WHERE id::text = $1`, in.VehicleID, *in.Odometer); err != nil {
				return err
			}
		}
		if anomaly {
			to, err := s.holders(ctx, tx, ActMonitor)
			if err != nil {
				return err
			}
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("تعبئة وقود %s بـ%d — أعلى من معدلها بـ40٪", name, in.Cost), "/admin/fleet?tab=logs", "fleet-fuel:"+id); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, act, "fleet_log", id, in, "")
	})
	return id, err
}

func (s *Service) VoidLog(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الإلغاء إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE fleet_logs SET voided_at = now(), void_reason = $2 WHERE id::text = $1 AND voided_at IS NULL`, id, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "السجل مو موجود أو ملغي"}
		}
		return record(ctx, tx, by, ActManage, "fleet_log", id, map[string]any{"void": true}, reason)
	})
}

type Log struct {
	ID        string     `json:"id"`
	Vehicle   string     `json:"vehicle"`
	Kind      string     `json:"kind"`
	KindAr    string     `json:"kindAr"`
	Cost      int64      `json:"cost"`
	Odometer  *int       `json:"odometer"`
	Liters    *float64   `json:"liters"`
	Station   *string    `json:"station"`
	ReceiptNo *string    `json:"receiptNo"`
	Receipt   bool       `json:"hasReceipt"`
	NextOn    *time.Time `json:"nextOn"`
	NextKm    *int       `json:"nextKm"`
	Note      *string    `json:"note"`
	Anomaly   bool       `json:"anomaly"`
	By        string     `json:"by"`
	At        time.Time  `json:"at"`
	Voided    *string    `json:"voidReason"`
}

func (s *Service) Logs(ctx context.Context, vehicle, kind string) ([]Log, error) {
	where, args := `true`, []any{}
	if vehicle != "" {
		args = append(args, vehicle)
		where += fmt.Sprintf(` AND l.vehicle_id::text = $%d`, len(args))
	}
	if kind != "" {
		args = append(args, kind)
		where += fmt.Sprintf(` AND l.kind = $%d`, len(args))
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, v.name, l.kind, l.cost, l.odometer, l.liters::float8, l.station, l.receipt_no, l.receipt_id IS NOT NULL, l.next_on, l.next_km, l.note, l.anomaly, a.display_name, l.at, l.void_reason
		FROM fleet_logs l JOIN fleet_vehicles v ON v.id = l.vehicle_id JOIN accounts a ON a.id = l.by_id WHERE `+where+` ORDER BY l.at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Log{}
	for rows.Next() {
		var l Log
		if err := rows.Scan(&l.ID, &l.Vehicle, &l.Kind, &l.Cost, &l.Odometer, &l.Liters, &l.Station, &l.ReceiptNo, &l.Receipt, &l.NextOn, &l.NextKm, &l.Note, &l.Anomaly, &l.By, &l.At, &l.Voided); err != nil {
			return nil, err
		}
		l.KindAr = KindAr[l.Kind]
		out = append(out, l)
	}
	return out, rows.Err()
}

// ReceiptOf وصل التعبئة — owner فاضي = المسؤول/المراقب، وإلا لازم هو اللي سجّله.
func (s *Service) ReceiptOf(ctx context.Context, id, owner string) (string, error) {
	var file sql.NullString
	var by string
	err := s.DB.QueryRowContext(ctx, `SELECT receipt_id, by_id FROM fleet_logs WHERE id::text = $1`, id).Scan(&file, &by)
	if err != nil || !file.Valid || (owner != "" && by != owner) {
		return "", httpx.NotFound{Msg: "الوصل مو موجود"}
	}
	return file.String, nil
}

// ═══ ٥.١ التقييم اليومي ═══

// Items البنود وأوزانها (قرار (ع) 10-09). الغسل يدخل بالشهري بس (المرحلة ب).
var Items = []struct {
	Code   string  `json:"code"`
	Label  string  `json:"label"`
	Weight float64 `json:"weight"`
}{
	{"exterior_clean", "النظافة الخارجية", 7}, {"exterior_condition", "الحالة الخارجية", 10}, {"tires", "التايرات", 10}, {"glass", "الزجاج", 5}, {"lights", "الأضوية", 5},
	{"technical", "الأعطال الفنية", 25}, {"interior_clean", "النظافة الداخلية", 10}, {"seats", "المقاعد", 7}, {"interior_dirt", "الأوساخ الداخلية", 8}, {"smell", "الريحة", 5},
}

// Score الفارغ ما ينحسب لا بالبسط ولا بالمقام. nil = ماكو ولا بند.
func Score(scores map[string]int) *float64 {
	var sum, w float64
	for _, it := range Items {
		if v, ok := scores[it.Code]; ok {
			sum += float64(v) * it.Weight
			w += it.Weight
		}
	}
	if w == 0 {
		return nil
	}
	v := math.Round(sum/(w*4)*1000) / 10
	return &v
}

type RateIn struct {
	Scores map[string]int `json:"scores"`
	Fault  string         `json:"fault"`
}

// Rate تقييم اليوم (بغداد) — ينحفظ أو يتعدل بنفس اليوم بس.
func (s *Service) Rate(ctx context.Context, by core.Actor, vehicle string, in RateIn) error {
	known := map[string]bool{}
	for _, it := range Items {
		known[it.Code] = true
	}
	for k, v := range in.Scores {
		if !known[k] || v < 0 || v > 4 {
			return uerr{Msg: "كل بند من 0 لـ4"}
		}
	}
	sc := Score(in.Scores)
	if sc == nil {
		return uerr{Msg: "قيّم بند واحد على الأقل"}
	}
	fault := strings.TrimSpace(in.Fault)
	if utf8.RuneCountInString(fault) > 1000 {
		return uerr{Msg: "وصف العطل طويل"}
	}
	raw, _ := json.Marshal(in.Scores)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM fleet_vehicles WHERE id::text = $1 AND active)`, vehicle).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.NotFound{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO fleet_ratings (vehicle_id, day, scores, score, fault, by_id) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (vehicle_id, day) DO UPDATE SET scores = EXCLUDED.scores, score = EXCLUDED.score, fault = EXCLUDED.fault, by_id = EXCLUDED.by_id, at = now()`,
			vehicle, s.today(), string(raw), *sc, nz(fault), by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_rating", vehicle, in, "")
	})
}

type Rating struct {
	VehicleID string         `json:"vehicleId"`
	Vehicle   string         `json:"vehicle"`
	Plate     string         `json:"plate"`
	Scores    map[string]int `json:"scores"`
	Score     *float64       `json:"score"`
	Fault     *string        `json:"fault"`
	By        *string        `json:"by"`
}

// Ratings يوم: كل السيارات الفعّالة ويا تقييمها (الفارغ = ما انقيّمت).
func (s *Service) Ratings(ctx context.Context, day string) ([]Rating, error) {
	d := s.today()
	if day != "" {
		var err error
		if d, err = clock.ParseDay(day); err != nil {
			return nil, uerr{Msg: "اليوم غلط"}
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id, v.name, v.plate, r.scores, r.score::float8, r.fault, a.display_name
		FROM fleet_vehicles v LEFT JOIN fleet_ratings r ON r.vehicle_id = v.id AND r.day = $1 LEFT JOIN accounts a ON a.id = r.by_id
		WHERE v.active ORDER BY v.name`, d)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rating{}
	for rows.Next() {
		var r Rating
		var raw []byte
		if err := rows.Scan(&r.VehicleID, &r.Vehicle, &r.Plate, &raw, &r.Score, &r.Fault, &r.By); err != nil {
			return nil, err
		}
		r.Scores = map[string]int{}
		if raw != nil {
			_ = json.Unmarshal(raw, &r.Scores)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ═══ الفاحص (٤.١، ١.٣، ٥.٧) ═══

type SweepResult struct{ Alerts, Unrated, Monitor int }

// Sweep كل تنبيه «فات» أو «قرّب» يوصل لإداري السيارات مرة وحدة، والسيارات اللي ما انقيّمت تتذكّر من الساعة 2 (مرة باليوم).
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	err := s.tx(ctx, func(tx *sql.Tx) error {
		// ٨ فحوصات المراقب (monitor.go) — للمراقب حتى لو ماكو إداري سيارات
		n, err := s.monitorChecks(ctx, tx)
		if err != nil {
			return err
		}
		res.Monitor = n
		to, err := s.holders(ctx, tx, ActManage)
		if err != nil || len(to) == 0 {
			return err
		}
		type v struct {
			id, name string
			odo      int
			rated    bool
		}
		rows, err := tx.QueryContext(ctx, `SELECT v.id, v.name, v.odometer, EXISTS (SELECT 1 FROM fleet_ratings r WHERE r.vehicle_id = v.id AND r.day = $1) FROM fleet_vehicles v WHERE v.active ORDER BY v.name`, s.today())
		if err != nil {
			return err
		}
		var list []v
		for rows.Next() {
			var x v
			if err := rows.Scan(&x.id, &x.name, &x.odo, &x.rated); err != nil {
				rows.Close()
				return err
			}
			list = append(list, x)
		}
		rows.Close()
		var unrated []string
		for _, x := range list {
			al, _, err := s.alerts(ctx, tx, x.id, x.odo)
			if err != nil {
				return err
			}
			for _, a := range al {
				if err := notifyAll(ctx, tx, to, x.name+": "+a.What, "/admin/fleet", "fleet-alert:"+a.Key); err != nil {
					return err
				}
				res.Alerts++
			}
			if !x.rated {
				unrated = append(unrated, x.name)
			}
		}
		// ٢.٥ مشوار مفتوح أكثر من 24 ساعة (مراجعة 12-04)
		trows, err := tx.QueryContext(ctx, `SELECT m.id, m.code, v.name, a.display_name FROM fleet_missions m JOIN fleet_vehicles v ON v.id = m.vehicle_id JOIN accounts a ON a.id = m.driver_id
			WHERE m.status = 'open' AND m.started_at < $1`, s.now().Add(-24*time.Hour))
		if err != nil {
			return err
		}
		type open struct{ id, code, car, driver string }
		var stale []open
		for trows.Next() {
			var o open
			if err := trows.Scan(&o.id, &o.code, &o.car, &o.driver); err != nil {
				trows.Close()
				return err
			}
			stale = append(stale, o)
		}
		trows.Close()
		for _, o := range stale {
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("مشوار %s (%s ويا %s) مفتوح أكثر من 24 ساعة", o.code, o.car, o.driver), "/admin/fleet?tab=trips", "fleet-trip24:"+o.id); err != nil {
				return err
			}
			res.Alerts++
		}
		if len(unrated) > 0 && s.now().In(clock.Baghdad).Hour() >= 14 {
			names := unrated
			if len(names) > 8 {
				names = append(names[:8:8], "…")
			}
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("%d سيارة ما انقيّمت اليوم: %s", len(unrated), strings.Join(names, "، ")), "/admin/fleet?tab=ratings", "fleet-unrated:"+clock.Format(s.today())); err != nil {
				return err
			}
			res.Unrated = len(unrated)
		}
		return nil
	})
	return res, err
}
