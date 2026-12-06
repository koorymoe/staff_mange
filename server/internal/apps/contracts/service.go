// Package contracts — عقود الصيانة الدورية (rules/MAINTENANCE.md): زبون عنده زيارة كل كم شهر، وقبل الموعد
// بأسبوع النظام يفتح حجز الزيارة لحاله (بنفس تسجيل الحجوزات وفحوصه)، ويقدّم الموعد للزيارة الجاية.
// دخل ثابت ما يعتمد على ذاكرة أحد. ماكو حذف — الإيقاف بسبب.
package contracts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

var errAlreadySettled = errors.New("contracts: الزيارة انحسمت بمكان ثاني")

// LeadDays ٢.١ الحجز ينفتح قبل الموعد بأسبوع (مثل القديم).
const LeadDays = 7

type Service struct {
	DB       *sql.DB
	Now      func() time.Time
	Bookings *bookings.Service
	Svcs     *services.Service
	Cust     *customers.Service
	Set      *settings.Service
}

func New(db *sql.DB, b *bookings.Service, sv *services.Service, cu *customers.Service, st *settings.Service) *Service {
	return &Service{DB: db, Now: time.Now, Bookings: b, Svcs: sv, Cust: cu, Set: st}
}

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() string { return clock.Format(clock.Day(s.now())) }

type In struct {
	CustomerID     string                  `json:"customerId"`
	KindID         string                  `json:"kindId"`
	Services       []bookings.ServiceLines `json:"services"`
	Address        *geo.Address            `json:"address"` // فاضي = عنوان الزبون يوم الزيارة
	DeviceCount    *int                    `json:"deviceCount"`
	VehicleType    string                  `json:"vehicleType"`
	IntervalMonths int                     `json:"intervalMonths"`
	NextVisit      string                  `json:"nextVisit"` // YYYY-MM-DD
	Notes          string                  `json:"notes"`
}

type tmpl struct {
	ServiceID string          `json:"serviceId"`
	Lines     []services.Line `json:"lines"`
}

// check (١) نفس فحوص الحجز يوم التسجيل — حتى العقد الغلط ما ينتظر أسبوع قبل الزيارة ليبين.
func (s *Service) check(ctx context.Context, tx *sql.Tx, in *In) (servicesJSON, addressJSON []byte, devices any, vehicle any, err error) {
	in.Notes, in.VehicleType = strings.TrimSpace(in.Notes), strings.TrimSpace(in.VehicleType)
	if in.IntervalMonths < 1 || in.IntervalMonths > 24 {
		return nil, nil, nil, nil, uerr{Msg: "كل كم شهر؟ من 1 لحد 24"}
	}
	if d, e := time.Parse("2006-01-02", in.NextVisit); e != nil || in.NextVisit < s.today() || d.After(s.now().AddDate(3, 0, 0)) {
		return nil, nil, nil, nil, uerr{Msg: "موعد الزيارة الجاية لازم من اليوم وطالع (لحد 3 سنين)"}
	}
	if utf8.RuneCountInString(in.Notes) > 1000 {
		return nil, nil, nil, nil, uerr{Msg: "الملاحظات طويلة"}
	}
	if err := customers.Check(ctx, tx, in.CustomerID); err != nil {
		return nil, nil, nil, nil, err
	}
	if err := settings.Check(ctx, tx, "booking_kinds", in.KindID); err != nil {
		return nil, nil, nil, nil, uerr{Msg: "نوع الحجز مو من القائمة أو موقوف"}
	}
	if l := len(in.Services); l < 1 || l > 5 {
		return nil, nil, nil, nil, uerr{Msg: "اختار خدمة وحدة لحد 5 خدمات"}
	}
	seen := map[string]bool{}
	ids := []string{}
	t := []tmpl{}
	day, _ := time.Parse("2006-01-02", s.today())
	for _, sl := range in.Services {
		if seen[sl.ServiceID] {
			return nil, nil, nil, nil, uerr{Msg: "نفس الخدمة مكررة — حط بنودها سوا"}
		}
		seen[sl.ServiceID] = true
		ids = append(ids, sl.ServiceID)
		if _, err := services.QuoteAt(ctx, tx, sl.ServiceID, sl.Lines, day); err != nil { // البنود والكميات والسعر الساري
			return nil, nil, nil, nil, err
		}
		t = append(t, tmpl{ServiceID: sl.ServiceID, Lines: sl.Lines})
	}
	var needDevices bool
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(bool_or(requires_devices), false) FROM services WHERE id::text = ANY($1)`, ids).Scan(&needDevices); err != nil {
		return nil, nil, nil, nil, err
	}
	if needDevices {
		if in.DeviceCount == nil || *in.DeviceCount < 1 || *in.DeviceCount > 1000 || utf8.RuneCountInString(in.VehicleType) < 2 {
			return nil, nil, nil, nil, uerr{Msg: "هالخدمة تحتاج عدد الأجهزة ونوع المركبة"}
		}
		devices, vehicle = *in.DeviceCount, in.VehicleType
	}
	if in.Address != nil {
		in.Address.Text = strings.TrimSpace(in.Address.Text)
		if err := geo.CheckAddress(ctx, tx, *in.Address); err != nil {
			return nil, nil, nil, nil, err
		}
		if addressJSON, err = json.Marshal(in.Address); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	servicesJSON, err = json.Marshal(t)
	return servicesJSON, addressJSON, devices, vehicle, err
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func jsonOrNil(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

func (s *Service) Create(ctx context.Context, by core.Actor, in In) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	svc, addr, devices, vehicle, err := s.check(ctx, tx, &in)
	if err != nil {
		return "", err
	}
	var id, code string
	if err := tx.QueryRowContext(ctx, `INSERT INTO maintenance_contracts (customer_id, kind_id, services, address, device_count, vehicle_type, interval_months, next_visit, notes, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id, code`,
		in.CustomerID, in.KindID, string(svc), jsonOrNil(addr), devices, vehicle, in.IntervalMonths, in.NextVisit, nz(in.Notes), by.ID).Scan(&id, &code); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "maintenance_contract", TargetID: id,
		Changes: map[string]any{"code": code, "customer": in.CustomerID, "every": in.IntervalMonths, "next": in.NextVisit}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Update (١.٣) كل شي يتعدل إلا الزبون (عقد ثاني = زبون ثاني). الزيارات اللي انفتحت ما تتأثر.
func (s *Service) Update(ctx context.Context, by core.Actor, id string, in In) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var customer string
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT customer_id, active FROM maintenance_contracts WHERE id::text = $1 FOR UPDATE`, id).Scan(&customer, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "العقد مو موجود"}
	}
	if err != nil {
		return err
	}
	if !active {
		return uerr{Msg: "العقد موقوف — رجّعه أول"}
	}
	in.CustomerID = customer
	svc, addr, devices, vehicle, err := s.check(ctx, tx, &in)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE maintenance_contracts SET kind_id = $2, services = $3, address = $4, device_count = $5, vehicle_type = $6,
		interval_months = $7, next_visit = $8, notes = $9, updated_at = now() WHERE id::text = $1`,
		id, in.KindID, string(svc), jsonOrNil(addr), devices, vehicle, in.IntervalMonths, in.NextVisit, nz(in.Notes)); err != nil {
		return err
	}
	return s.recordTx(ctx, tx, by, id, map[string]any{"edit": true, "every": in.IntervalMonths, "next": in.NextVisit}, "")
}

func (s *Service) recordTx(ctx context.Context, tx *sql.Tx, by core.Actor, id string, ch map[string]any, reason string) error {
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "maintenance_contract", TargetID: id, Changes: ch, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// Stop (٣.١) الإيقاف بدل الحذف — بسبب. ما ينفتح حجز بعده.
func (s *Service) Stop(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if l := utf8.RuneCountInString(reason); l < 3 || l > 500 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE maintenance_contracts SET active = false, stop_reason = $2, stopped_at = now(), stopped_by = $3, updated_at = now() WHERE id::text = $1 AND active`, id, reason, by.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "العقد مو موجود أو موقوف أصلاً"}
	}
	return s.recordTx(ctx, tx, by, id, map[string]any{"active": false}, reason)
}

// Resume (٣.٢) يرجع بموعد جديد (من اليوم وطالع) — المواعيد اللي فاتت وهو موقوف ما تنفتح.
func (s *Service) Resume(ctx context.Context, by core.Actor, id, next string) error {
	if _, e := time.Parse("2006-01-02", next); e != nil || next < s.today() {
		return uerr{Msg: "موعد الزيارة الجاية لازم من اليوم وطالع"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var customer string
	err = tx.QueryRowContext(ctx, `SELECT customer_id FROM maintenance_contracts WHERE id::text = $1 AND NOT active FOR UPDATE`, id).Scan(&customer)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "العقد مو موجود أو شغّال أصلاً"}
	}
	if err != nil {
		return err
	}
	if err := customers.Check(ctx, tx, customer); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE maintenance_contracts SET active = true, stop_reason = NULL, stopped_at = NULL, stopped_by = NULL, next_visit = $2, updated_at = now() WHERE id::text = $1`, id, next); err != nil {
		return err
	}
	return s.recordTx(ctx, tx, by, id, map[string]any{"active": true, "next": next}, "")
}

// ═══ ٢ الزيارات: قبل الموعد بأسبوع ينفتح الحجز لحاله ═══

type SweepResult struct{ Booked, Failed int }

// Sweep يشتغل دوري من main: (أ) يحجز موعد كل عقد مستحق (مرة وحدة لكل موعد) ويقدّم الموعد، (ب) يفتح حجز كل زيارة معلّقة.
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var r SweepResult
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	// (أ) المطالبة بالموعد وتقديمه بنفس المعاملة — خادمين سوة ما يفتحون زيارتين
	if _, err := tx.ExecContext(ctx, `WITH due AS (
			SELECT id, next_visit FROM maintenance_contracts WHERE active AND next_visit <= $1::date + $2::int FOR UPDATE SKIP LOCKED
		), claimed AS (
			INSERT INTO contract_visits (contract_id, due_date) SELECT id, next_visit FROM due ON CONFLICT DO NOTHING RETURNING contract_id
		)
		UPDATE maintenance_contracts c SET next_visit = (c.next_visit + make_interval(months => c.interval_months))::date, updated_at = now()
		FROM due WHERE c.id = due.id`, s.today(), LeadDays); err != nil {
		return r, err
	}
	if err := tx.Commit(); err != nil {
		return r, err
	}
	// (ب) كل زيارة معلّقة ← حجز (كل وحدة بمعاملتها — وحدة غلط ما توقف الباقي)
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id FROM contract_visits v WHERE v.status = 'pending' ORDER BY v.id LIMIT 200`)
	if err != nil {
		return r, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return r, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, v := range ids {
		ok, err := s.openVisit(ctx, v)
		if err != nil { // غلط نظام بزيارة وحدة ما يوقف الباقي — تبقى معلّقة وتنعاد
			log.Printf("contracts: زيارة %d: %v", v, err)
			continue
		}
		if ok {
			r.Booked++
		} else {
			r.Failed++
		}
	}
	return r, nil
}

// openVisit يفتح حجز الزيارة. ما انفتح (خدمة انوقفت، زبون موقوف، سعر ماكو…) ← ينكتب السبب ويتبلّغ مسؤولين العقود (٢.٣).
func (s *Service) openVisit(ctx context.Context, visit int64) (bool, error) {
	var c struct {
		id, code, customer, kind, creator, due string
		svc                                    []byte
		addr                                   []byte
		devices                                sql.NullInt64
		vehicle, notes                         sql.NullString
		active                                 bool
	}
	err := s.DB.QueryRowContext(ctx, `SELECT m.id, m.code, m.customer_id, m.kind_id, m.created_by, v.due_date::text, m.services, m.address, m.device_count, m.vehicle_type, m.notes, m.active
		FROM contract_visits v JOIN maintenance_contracts m ON m.id = v.contract_id WHERE v.id = $1 AND v.status = 'pending'`, visit).
		Scan(&c.id, &c.code, &c.customer, &c.kind, &c.creator, &c.due, &c.svc, &c.addr, &c.devices, &c.vehicle, &c.notes, &c.active)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil // انحسمت بمكان ثاني
	}
	if err != nil {
		return false, err
	}
	in := bookings.In{CustomerID: c.customer, KindID: c.kind}
	var fail error
	var t []tmpl
	if err := json.Unmarshal(c.svc, &t); err != nil {
		return false, err
	}
	for _, x := range t {
		in.Services = append(in.Services, bookings.ServiceLines{ServiceID: x.ServiceID, Lines: x.Lines})
	}
	if c.addr != nil {
		var a geo.Address
		if err := json.Unmarshal(c.addr, &a); err != nil {
			return false, err
		}
		in.Address = &a
	}
	if c.devices.Valid {
		n := int(c.devices.Int64)
		in.DeviceCount, in.VehicleType = &n, c.vehicle.String
	}
	in.Notes = fmt.Sprintf("🔄 زيارة صيانة دورية حسب العقد %s — موعدها %s. تواصل ويا الزبون وثبّت الوقت.", c.code, c.due)
	if c.notes.Valid && c.notes.String != "" {
		in.Notes += " ملاحظات العقد: " + c.notes.String
	}
	if !c.active {
		fail = uerr{Msg: "العقد انوقف قبل ما تنفتح الزيارة"}
	} else {
		// الحجز وتأشير الزيارة بمعاملة وحدة (مراجعة 12-04 الليل): إذا ما تأشّرت، الحجز ما ينفتح — ما يصير حجزين لنفس الموعد
		_, fail = s.Bookings.CreateFromContract(ctx, c.creator, c.code, in, func(tx *sql.Tx, booking string) error {
			res, err := tx.ExecContext(ctx, `UPDATE contract_visits SET status = 'booked', booking_id = $2, settled_at = now() WHERE id = $1 AND status = 'pending'`, visit, booking)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return errAlreadySettled
			}
			return nil
		})
		if fail == nil || errors.Is(fail, errAlreadySettled) {
			return fail == nil, nil
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var ue uerr
	msg := "ما گدرت أفتح الحجز"
	if errors.As(fail, &ue) {
		msg = ue.Msg
	} else if nf := (httpx.NotFound{}); errors.As(fail, &nf) {
		msg = nf.Msg
	} else {
		return false, fail // غلط بالنظام مو بالبيانات — تبقى معلّقة وتنعاد بالدورة الجاية
	}
	if utf8.RuneCountInString(msg) > 450 {
		msg = string([]rune(msg)[:450])
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_visits SET status = 'failed', error = $2, settled_at = now() WHERE id = $1 AND status = 'pending'`, visit, msg); err != nil {
		return false, err
	}
	to, err := managers(ctx, tx, s.today())
	if err != nil {
		return false, err
	}
	to = append(to, c.creator)
	seen := map[string]bool{}
	for _, a := range to {
		if seen[a] {
			continue
		}
		seen[a] = true
		// القاعدة الثابتة (الحجوزات C3): الرابط بس للي يفتح الصفحة (contracts.view) — المنشئ أو الماسك manage بلاها ياخذه بلا رابط
		var view bool
		if err := tx.QueryRowContext(ctx, `SELECT a.is_owner OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $3) FROM accounts a WHERE a.id::text = $1`,
			a, s.today(), string(ActView)).Scan(&view); err != nil {
			return false, err
		}
		link := ""
		if view {
			link = "/admin/contracts?open=" + c.id
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "contract", High: true,
			Title: "🔄 زيارة العقد " + c.code + " (" + c.due + ") ما انفتح حجزها: " + msg + " — افتحه بإيدك من «حجز جديد» أو صحّح العقد",
			Link:  link, EventKey: fmt.Sprintf("con-fail:%d:%s", visit, a)}); err != nil {
			return false, err
		}
	}
	return false, tx.Commit()
}

func managers(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, day string) ([]string, error) {
	rows, err := x.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, day, string(ActManage))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ═══ القراءة ═══

type Visit struct {
	DueDate     string     `json:"dueDate"`
	Status      string     `json:"status"`
	BookingID   *string    `json:"bookingId"`
	BookingCode *string    `json:"bookingCode"`
	BookingStat *string    `json:"bookingStatus"`
	Error       *string    `json:"error"`
	At          time.Time  `json:"at"`
	SettledAt   *time.Time `json:"settledAt"`
}

type Contract struct {
	ID             string          `json:"id"`
	Code           string          `json:"code"`
	CustomerID     string          `json:"customerId"`
	CustomerCode   string          `json:"customerCode"`
	Customer       string          `json:"customer"`
	Phone          string          `json:"phone"`
	KindID         string          `json:"kindId"`
	Kind           string          `json:"kind"`
	Services       json.RawMessage `json:"services"`
	ServiceNames   string          `json:"serviceNames"`
	Address        json.RawMessage `json:"address"`
	DeviceCount    *int            `json:"deviceCount"`
	VehicleType    *string         `json:"vehicleType"`
	IntervalMonths int             `json:"intervalMonths"`
	NextVisit      string          `json:"nextVisit"`
	OpensOn        string          `json:"opensOn"` // يوم ينفتح حجزها (الموعد − أسبوع)
	Notes          *string         `json:"notes"`
	Active         bool            `json:"active"`
	StopReason     *string         `json:"stopReason"`
	CreatedBy      string          `json:"createdBy"`
	CreatedAt      time.Time       `json:"createdAt"`
	Last           *Visit          `json:"last"`
	Visits         []Visit         `json:"visits,omitempty"`
}

const cols = `SELECT m.id, m.code, cu.id, cu.code, cu.name, cu.phone, m.kind_id, si.name_ar, m.services,
	COALESCE((SELECT string_agg(sv.name_ar, '، ' ORDER BY sv.name_ar) FROM jsonb_array_elements(m.services) x JOIN services sv ON sv.id::text = x->>'serviceId'), ''),
	m.address, m.device_count, m.vehicle_type, m.interval_months, m.next_visit::text, (m.next_visit - 7)::text, m.notes, m.active, m.stop_reason, ac.display_name, m.created_at,
	lv.due_date::text, lv.status, lv.booking_id, lb.code, lb.status, lv.error, lv.created_at, lv.settled_at
	FROM maintenance_contracts m JOIN customers cu ON cu.id = m.customer_id JOIN settings_items si ON si.id = m.kind_id JOIN accounts ac ON ac.id = m.created_by
	LEFT JOIN LATERAL (SELECT * FROM contract_visits v WHERE v.contract_id = m.id ORDER BY v.due_date DESC LIMIT 1) lv ON true
	LEFT JOIN bookings lb ON lb.id = lv.booking_id`

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Contract, error) {
	rows, err := s.DB.QueryContext(ctx, cols+` WHERE `+where+` ORDER BY m.active DESC, m.next_visit LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contract{}
	for rows.Next() {
		var c Contract
		var addr []byte
		var ld, ls sql.NullString
		var lv Visit
		var lat sql.NullTime
		if err := rows.Scan(&c.ID, &c.Code, &c.CustomerID, &c.CustomerCode, &c.Customer, &c.Phone, &c.KindID, &c.Kind, &c.Services, &c.ServiceNames,
			&addr, &c.DeviceCount, &c.VehicleType, &c.IntervalMonths, &c.NextVisit, &c.OpensOn, &c.Notes, &c.Active, &c.StopReason, &c.CreatedBy, &c.CreatedAt,
			&ld, &ls, &lv.BookingID, &lv.BookingCode, &lv.BookingStat, &lv.Error, &lat, &lv.SettledAt); err != nil {
			return nil, err
		}
		if addr != nil {
			c.Address = addr
		}
		if ld.Valid {
			lv.DueDate, lv.Status, lv.At = ld.String, ls.String, lat.Time
			c.Last = &lv
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) List(ctx context.Context, text string, stopped bool) ([]Contract, error) {
	where, args := "m.active", []any{}
	if stopped {
		where = "NOT m.active"
	}
	if t := strings.TrimSpace(text); t != "" {
		args = append(args, t)
		where += ` AND (m.code ILIKE '%' || $1 || '%' OR cu.name ILIKE '%' || $1 || '%' OR cu.code ILIKE '%' || $1 || '%' OR cu.phone LIKE '%' || $1 || '%')`
	}
	return s.list(ctx, where, args...)
}

func (s *Service) Get(ctx context.Context, id string) (Contract, error) {
	l, err := s.list(ctx, `m.id::text = $1`, id)
	if err != nil {
		return Contract{}, err
	}
	if len(l) == 0 {
		return Contract{}, httpx.NotFound{Msg: "العقد مو موجود"}
	}
	c := l[0]
	rows, err := s.DB.QueryContext(ctx, `SELECT v.due_date::text, v.status, v.booking_id, b.code, b.status, v.error, v.created_at, v.settled_at
		FROM contract_visits v LEFT JOIN bookings b ON b.id = v.booking_id WHERE v.contract_id = $1 ORDER BY v.due_date DESC LIMIT 60`, c.ID)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	c.Visits = []Visit{}
	for rows.Next() {
		var v Visit
		if err := rows.Scan(&v.DueDate, &v.Status, &v.BookingID, &v.BookingCode, &v.BookingStat, &v.Error, &v.At, &v.SettledAt); err != nil {
			return c, err
		}
		c.Visits = append(c.Visits, v)
	}
	return c, rows.Err()
}

// ═══ اختيارات الشاشة — من تطبيقاتها، بصلاحية العقود (حتى ما ينطلب راوت مرفوض) ═══

type Options struct {
	Kinds    []settings.Item `json:"kinds"`
	Services []services.Svc  `json:"services"`
}

func (s *Service) Options(ctx context.Context) (Options, error) {
	var o Options
	var err error
	if o.Kinds, err = s.Set.Items(ctx, "booking_kinds", false); err != nil {
		return o, err
	}
	o.Services, err = s.Svcs.List(ctx, false)
	return o, err
}

type CustomerOpt struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

func (s *Service) FindCustomer(ctx context.Context, text string) ([]CustomerOpt, error) {
	out := []CustomerOpt{}
	if utf8.RuneCountInString(strings.TrimSpace(text)) < 2 {
		return out, nil
	}
	p, err := s.Cust.Search(ctx, text, false, 0)
	if err != nil {
		return nil, err
	}
	for i, c := range p.List {
		if i >= 10 {
			break
		}
		out = append(out, CustomerOpt{ID: c.ID, Code: c.Code, Name: c.Name, Phone: c.Phone})
	}
	return out, nil
}
