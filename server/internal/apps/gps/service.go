// Package gps — اشتراكات الـGPS (`docs/rules/GPS.md`، مسودة ويا القرارات المفوّضة ت٣٣):
// بيع الجهاز باسم اللي سجّله، مسؤول الـGPS يكمّل (فحص ← تفعيل ← تسليم)، الشرائح بدورة حياتها،
// التجديد بموافقة والسعر ينثبت وقتها، متابعة المنتهي (40 يوم + 40 يوم)، والصيانة.
// ⏸️ ربط التجديد بالإيراد و«اللي دخّله» (GPS.md ٣.٤) ينتظر دازاي — يغيّر أرقام الرواتب.
package gps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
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
	Files *files.Service // ١.٣ المستمسكات و٢.٢ الفاتورة (files.go)
	Now   func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

// ٣.٢ مدة كل نوع بالأيام.
var PlanDays = map[string]int{"m3": 90, "m6": 180, "y1": 365}
var PlanAr = map[string]string{"m3": "3 أشهر", "m6": "6 أشهر", "y1": "سنوي"}
var StatusAr = map[string]string{"new": "جديد", "checked": "انفحص", "activated": "تفعّل", "delivered": "انسلّم", "cancelled": "ملغي"}
var OutcomeAr = map[string]string{"will_renew": "راح يجدد", "will_move": "راح يحرّك", "refused": "ما يريد يجدد", "no_answer": "ما رد"}

// ٤.١–٤.٢ نفس الـ40 يوم مرتين: من الانتهاء للاتصال، ومن الرفض للحرق.
const CallAfterDays = 40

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
	case strings.Contains(msg, "gps: "):
		return uerr{Msg: msg[strings.Index(msg, "gps: ")+len("gps: "):]}
	case strings.Contains(msg, "gps_devices_no_once"):
		return uerr{Msg: "رقم الجهاز مسجّل على جهاز ثاني"}
	case strings.Contains(msg, "gps_devices_sim_once"):
		return uerr{Msg: "الشريحة مربوطة بجهاز ثاني"}
	case strings.Contains(msg, "gps_sims_number_key"):
		return uerr{Msg: "رقم الشريحة مسجّل من قبل"}
	case strings.Contains(msg, "gps_renewals_one_open"):
		return uerr{Msg: "بيه طلب تجديد مفتوح"}
	case strings.Contains(msg, "violates check constraint"):
		return uerr{Msg: "البيانات ما تمشي ويا قواعد الـGPS — راجعها"}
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

func clean(v string, max int) (string, error) {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > max {
		return "", uerr{Msg: fmt.Sprintf("النص أطول من %d حرف", max)}
	}
	return v, nil
}

// holders اللي عندهم الصلاحية اليوم (للتبليغ) — المالك يشوف كلشي بالصفحات.
func (s *Service) holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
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

func notifyAll(ctx context.Context, tx *sql.Tx, to []string, title, link, key string) error {
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "gps", Title: title, Link: link, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ ٣.١ الأسعار ═══

type Price struct {
	ID        string     `json:"id"`
	Plan      string     `json:"plan"`
	PlanAr    string     `json:"planAr"`
	Amount    int64      `json:"amount"`
	ValidFrom time.Time  `json:"validFrom"`
	ValidTo   *time.Time `json:"validTo"`
	Reason    string     `json:"reason"`
	Current   bool       `json:"current"`  // قبول النظام: «ساري هسه» (بيوم بغداد)
	Upcoming  bool       `json:"upcoming"` // يبدي بعدين
}

func (s *Service) Prices(ctx context.Context) ([]Price, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, plan, amount, valid_from, valid_to, reason FROM gps_prices ORDER BY plan, valid_from DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Price{}
	today := clock.Format(s.today())
	for rows.Next() {
		var p Price
		if err := rows.Scan(&p.ID, &p.Plan, &p.Amount, &p.ValidFrom, &p.ValidTo, &p.Reason); err != nil {
			return nil, err
		}
		p.PlanAr = PlanAr[p.Plan]
		p.Upcoming = p.ValidFrom.Format(time.DateOnly) > today
		p.Current = !p.Upcoming && (p.ValidTo == nil || p.ValidTo.Format(time.DateOnly) >= today)
		out = append(out, p)
	}
	return out, rows.Err()
}

type PriceIn struct {
	Plan      string `json:"plan"`
	Amount    int64  `json:"amount"`
	ValidFrom string `json:"validFrom"`
	Reason    string `json:"reason"`
}

// SetPrice سعر جديد من تاريخ (اليوم أو بعده) — يسكّر السعر الحالي باليوم اللي قبله. ما يرجع لورا (ت٣٣).
func (s *Service) SetPrice(ctx context.Context, by core.Actor, in PriceIn) error {
	in.Reason = strings.TrimSpace(in.Reason)
	if PlanDays[in.Plan] == 0 {
		return uerr{Msg: "نوع الاشتراك 3 أشهر أو 6 أشهر أو سنوي"}
	}
	if in.Amount <= 0 {
		return uerr{Msg: "السعر أكبر من صفر"}
	}
	if utf8.RuneCountInString(in.Reason) < 3 {
		return uerr{Msg: "سبب السعر إجباري"}
	}
	from, err := clock.ParseDay(in.ValidFrom)
	if err != nil || from.Before(s.today()) {
		return uerr{Msg: "السعر يبدي من اليوم أو بعده (المعتمد ما يتغير لورا)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('gps-price:' || $1))`, in.Plan); err != nil {
			return err
		}
		var cur sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT max(valid_from) FROM gps_prices WHERE plan = $1`, in.Plan).Scan(&cur); err != nil {
			return err
		}
		if cur.Valid && !from.After(cur.Time) {
			return uerr{Msg: "بيه سعر يبدي " + clock.Format(cur.Time) + " — الجديد لازم بعده"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gps_prices SET valid_to = $2 WHERE plan = $1 AND valid_to IS NULL`, in.Plan, from.AddDate(0, 0, -1)); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_prices (plan, amount, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			in.Plan, in.Amount, from, in.Reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActPrices, "gps_price", id, in, in.Reason)
	})
}

// priceOn سعر النوع بيوم (للتجديد) — ماكو سعر = خطأ واضح.
func priceOn(ctx context.Context, tx *sql.Tx, plan string, day time.Time) (int64, error) {
	var v int64
	err := tx.QueryRowContext(ctx, `SELECT amount FROM gps_prices WHERE plan = $1 AND valid_from <= $2 AND (valid_to IS NULL OR valid_to >= $2)`, plan, day).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, uerr{Msg: "ما محدد سعر لاشتراك " + PlanAr[plan] + " — المالك يحدده من «أسعار الـGPS»"}
	}
	return v, err
}

// ═══ ٤.٣ الشرائح ═══

type Sim struct {
	ID       string     `json:"id"`
	Number   string     `json:"number"`
	ICCID    *string    `json:"iccid"`
	Operator string     `json:"operator"`
	Status   string     `json:"status"`
	Device   *string    `json:"device"`   // كود الجهاز المربوط (غير الملغي)
	Customer *string    `json:"customer"` // زبونه
	Assigned *time.Time `json:"assignedAt"`
	Burned   *time.Time `json:"burnedAt"`
}

func (s *Service) Sims(ctx context.Context, status string) ([]Sim, error) {
	where := `true`
	args := []any{}
	if status != "" {
		where, args = `m.status = $1`, append(args, status)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.number, m.iccid, m.operator, m.status, d.code, c.name, m.assigned_at, m.burned_at
		FROM gps_sims m LEFT JOIN gps_devices d ON d.sim_id = m.id AND d.status <> 'cancelled' LEFT JOIN customers c ON c.id = d.customer_id
		WHERE `+where+` ORDER BY m.status, m.number LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sim{}
	for rows.Next() {
		var m Sim
		if err := rows.Scan(&m.ID, &m.Number, &m.ICCID, &m.Operator, &m.Status, &m.Device, &m.Customer, &m.Assigned, &m.Burned); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type SimIn struct {
	Number   string `json:"number"`
	ICCID    string `json:"iccid"`
	Operator string `json:"operator"`
}

func (s *Service) AddSim(ctx context.Context, by core.Actor, in SimIn) (string, error) {
	in.Number, in.ICCID = strings.TrimSpace(in.Number), strings.TrimSpace(in.ICCID)
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_sims (number, iccid, operator, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
			in.Number, nz(in.ICCID), in.Operator, by.ID).Scan(&id); err != nil {
			if strings.Contains(err.Error(), "check constraint") {
				return uerr{Msg: "رقم الشريحة 07xxxxxxxxx، والشبكة زين أو آسيا أو كورك أو غيرها"}
			}
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_sim", id, in, "")
	})
	return id, err
}

// ReleaseSim الشريحة ترجع متوفرة — بس إذا ما مربوطة بجهاز اشتراكه شغّال.
func (s *Service) ReleaseSim(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "السبب إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, err := lockSim(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "in_use" && st != "needs_burn" {
			return uerr{Msg: "الإرجاع للشريحة المستعملة"}
		}
		var live bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM gps_devices WHERE sim_id::text = $1 AND status <> 'cancelled' AND (status <> 'delivered' OR sub_end >= $2))`, id, s.today()).Scan(&live); err != nil {
			return err
		}
		if live {
			return uerr{Msg: "الشريحة بجهاز اشتراكه شغّال — ما ترجع"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'available', released_at = now(), needs_burn_at = NULL WHERE id::text = $1`, id); err != nil {
			return err
		}
		// الجهاز المنتهي يفك الشريحة (حتى تنربط بغيره)
		if _, err := tx.ExecContext(ctx, `UPDATE gps_devices SET sim_id = NULL, updated_at = now() WHERE sim_id::text = $1 AND status = 'delivered'`, id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_sim", id, map[string]any{"status": "available"}, reason)
	})
}

// BurnSim ٤.٢ اللي «تحتاج حرق» (أو المستعملة بجهاز منتهي) تنحرق — ما ترجع بعدها.
func (s *Service) BurnSim(ctx context.Context, by core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, err := lockSim(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "needs_burn" {
			return uerr{Msg: "الحرق للشريحة اللي «تحتاج حرق» بس (بعد 40 يوم من رفض الزبون)"}
		}
		var live bool // مراجعة 12-04: الزبون جدد بعد ما انأشرت ← ما تنحرق
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM gps_devices WHERE sim_id::text = $1 AND status = 'delivered' AND sub_end >= $2)`, id, s.today()).Scan(&live); err != nil {
			return err
		}
		if live {
			return uerr{Msg: "اشتراك الجهاز رجع شغّال (تجدد) — الشريحة ما تنحرق"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'burned', burned_at = now() WHERE id::text = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_sim", id, map[string]any{"status": "burned"}, "")
	})
}

func lockSim(ctx context.Context, tx *sql.Tx, id string) (string, error) {
	var st string
	err := tx.QueryRowContext(ctx, `SELECT status FROM gps_sims WHERE id::text = $1 FOR UPDATE`, id).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "الشريحة مو موجودة"}
	}
	return st, err
}

// ═══ ٢ الأجهزة ═══

type DeviceIn struct {
	CustomerID  string `json:"customerId"`
	Kind        string `json:"kind"`
	Plan        string `json:"plan"`
	BookingCode string `json:"bookingCode"`
	Note        string `json:"note"`
}

// RequestDevice ٢.١ أي موظف بالصلاحية يسجّل بيع — باسمه هو.
func (s *Service) RequestDevice(ctx context.Context, by core.Actor, in DeviceIn) (string, error) {
	if in.Kind != "device_sim" && in.Kind != "device_only" {
		return "", uerr{Msg: "نوع الشراء: جهاز ويا شريحة، أو جهاز بس"}
	}
	if PlanDays[in.Plan] == 0 {
		return "", uerr{Msg: "نوع الاشتراك 3 أشهر أو 6 أشهر أو سنوي"}
	}
	note, err := clean(in.Note, 1000)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var merged sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT merged_into FROM customers WHERE id::text = $1`, in.CustomerID).Scan(&merged)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الزبون مو موجود — سجّله أول بالزبائن"}
		}
		if err != nil {
			return err
		}
		if merged.Valid {
			return uerr{Msg: "الزبون مدموج بزبون ثاني — اختار الأصلي"}
		}
		var booking any
		if code := strings.ToUpper(strings.TrimSpace(in.BookingCode)); code != "" {
			var b, cust string
			if err := tx.QueryRowContext(ctx, `SELECT id, customer_id FROM bookings WHERE code = $1`, code).Scan(&b, &cust); err != nil {
				return uerr{Msg: "الحجز مو موجود"}
			}
			if cust != in.CustomerID {
				return uerr{Msg: "الحجز لزبون ثاني"}
			}
			booking = b
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_devices (customer_id, booking_id, kind, plan, sold_by, note) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			in.CustomerID, booking, in.Kind, in.Plan, by.ID, nz(note)).Scan(&id); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		if err := notifyAll(ctx, tx, to, "طلب جهاز GPS جديد ("+PlanAr[in.Plan]+")", "/admin/gps", "gps-new:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActRequest, "gps_device", id, in, "")
	})
	return id, err
}

type Device struct {
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	CustomerID string     `json:"customerId"`
	Customer   string     `json:"customer"`
	Phone      string     `json:"phone"`
	Booking    *string    `json:"booking"`
	Kind       string     `json:"kind"`
	Plan       string     `json:"plan"`
	PlanAr     string     `json:"planAr"`
	SoldBy     string     `json:"soldBy"`
	Note       *string    `json:"note"`
	Status     string     `json:"status"`
	StatusAr   string     `json:"statusAr"`
	DeviceNo   *string    `json:"deviceNo"`
	Sim        *string    `json:"sim"`
	SubStart   *time.Time `json:"subStart"`
	SubEnd     *time.Time `json:"subEnd"`
	DaysLeft   *int       `json:"daysLeft"`
	CreatedAt  time.Time  `json:"createdAt"`
	Install    *Install   `json:"install"` // الشد (منو، يوم، كلفة)
	Files      []DevFile  `json:"files"`   // المستمسكات والفاتورة (الأحدث أول) — تنفتح لمسؤول الـGPS والمالك بس
}

const deviceCols = `d.id, d.code, d.customer_id, c.name, c.phone, b.code, d.kind, d.plan, a.display_name, d.note, d.status, d.device_no, m.number, d.sub_start, d.sub_end, d.created_at,
	gi.installer_id, ia.display_name, gi.installed_on, gi.cost, gi.note
	FROM gps_devices d JOIN customers c ON c.id = d.customer_id JOIN accounts a ON a.id = d.sold_by
	LEFT JOIN gps_installs gi ON gi.device_id = d.id LEFT JOIN accounts ia ON ia.id = gi.installer_id
	LEFT JOIN bookings b ON b.id = d.booking_id LEFT JOIN gps_sims m ON m.id = d.sim_id`

func (s *Service) devices(ctx context.Context, where string, args ...any) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+deviceCols+` WHERE `+where+` LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	today := s.today()
	for rows.Next() {
		var d Device
		var iid, iname, inote *string
		var ion *time.Time
		var icost *int64
		if err := rows.Scan(&d.ID, &d.Code, &d.CustomerID, &d.Customer, &d.Phone, &d.Booking, &d.Kind, &d.Plan, &d.SoldBy, &d.Note, &d.Status, &d.DeviceNo, &d.Sim, &d.SubStart, &d.SubEnd, &d.CreatedAt,
			&iid, &iname, &ion, &icost, &inote); err != nil {
			return nil, err
		}
		if iid != nil {
			d.Install = &Install{InstallerID: *iid, Installer: *iname, InstalledOn: *ion, Cost: *icost, Note: inote}
		}
		d.PlanAr, d.StatusAr = PlanAr[d.Plan], StatusAr[d.Status]
		if d.SubEnd != nil {
			n := int(d.SubEnd.Sub(today).Hours() / 24)
			d.DaysLeft = &n
		}
		d.Files = []DevFile{}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.attachFiles(ctx, out)
}

// Devices للمسؤول: open = اللي بعده ما انسلّم · active · expired · all. q = اسم/هاتف/كود/رقم جهاز.
func (s *Service) Devices(ctx context.Context, which, q string) ([]Device, error) {
	where := `d.status IN ('new','checked','activated')`
	args := []any{s.today()}
	switch which {
	case "active":
		where = `d.status = 'delivered' AND d.sub_end >= $1`
	case "expired":
		where = `d.status = 'delivered' AND d.sub_end < $1`
	case "all":
		where = `true`
	}
	where = `$1::date IS NOT NULL AND ` + where
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+q+"%")
		where += ` AND (c.name ILIKE $2 OR c.phone LIKE $2 OR d.code ILIKE $2 OR d.device_no ILIKE $2)`
	}
	return s.devices(ctx, where+` ORDER BY d.created_at DESC`, args...)
}

func (s *Service) DeviceByID(ctx context.Context, id string) (Device, error) {
	l, err := s.devices(ctx, `d.id::text = $1`, id)
	if err != nil {
		return Device{}, err
	}
	if len(l) == 0 {
		return Device{}, httpx.NotFound{Msg: "الجهاز مو موجود"}
	}
	return l[0], nil
}

type AdvanceIn struct {
	To       string `json:"to"` // checked · activated · delivered
	DeviceNo string `json:"deviceNo"`
	SimID    string `json:"simId"`
}

// Advance ٢.٢ فحص ← تفعيل (رقم الجهاز والشريحة) ← تسليم (يبدي الاشتراك من يوم التسليم).
func (s *Service) Advance(ctx context.Context, by core.Actor, id string, in AdvanceIn) error {
	next := map[string]string{"new": "checked", "checked": "activated", "activated": "delivered"}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, kind, plan, code string
		var sim sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT status, kind, plan, code, sim_id FROM gps_devices WHERE id::text = $1 FOR UPDATE`, id).Scan(&st, &kind, &plan, &code, &sim)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if next[st] == "" || next[st] != in.To {
			return uerr{Msg: "الخطوة الجاية للجهاز «" + StatusAr[next[st]] + "» (" + StatusAr[st] + " هسه)"}
		}
		switch in.To {
		case "checked":
			_, err = tx.ExecContext(ctx, `UPDATE gps_devices SET status = 'checked', handled_by = $2, updated_at = now() WHERE id::text = $1`, id, by.ID)
		case "activated":
			no := strings.TrimSpace(in.DeviceNo)
			if utf8.RuneCountInString(no) < 3 {
				return uerr{Msg: "رقم الجهاز إجباري بالتفعيل"}
			}
			var simID any
			if kind == "device_sim" {
				// ٢.٣ الشريحة لازم متوفرة — القفل يخلي واحد بس يفوز
				st, err := lockSim(ctx, tx, in.SimID)
				if err != nil {
					return uerr{Msg: "اختار شريحة"}
				}
				if st != "available" {
					return uerr{Msg: "الشريحة مو متوفرة — اختار غيرها"}
				}
				if _, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'in_use', assigned_at = now() WHERE id::text = $1`, in.SimID); err != nil {
					return err
				}
				simID = in.SimID
			}
			_, err = tx.ExecContext(ctx, `UPDATE gps_devices SET status = 'activated', device_no = $2, sim_id = $3, handled_by = $4, updated_at = now() WHERE id::text = $1`, id, no, simID, by.ID)
		case "delivered":
			day := s.today()
			_, err = tx.ExecContext(ctx, `UPDATE gps_devices SET status = 'delivered', sub_start = $2, sub_end = $3, handled_by = $4, updated_at = now() WHERE id::text = $1`,
				id, day, day.AddDate(0, 0, PlanDays[plan]), by.ID)
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_device", id, map[string]any{"status": in.To, "deviceNo": in.DeviceNo, "simId": in.SimID}, "")
	})
}

// CancelDevice الطلب اللي ما انسلّم ينلغي بسبب — شريحته ترجع متوفرة.
func (s *Service) CancelDevice(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الإلغاء إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st string
		var sim sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT status, sim_id FROM gps_devices WHERE id::text = $1 FOR UPDATE`, id).Scan(&st, &sim)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if st == "delivered" || st == "cancelled" {
			return uerr{Msg: "الإلغاء للطلب اللي ما انسلّم"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gps_devices SET status = 'cancelled', cancel_reason = $2, updated_at = now() WHERE id::text = $1`, id, reason); err != nil {
			return err
		}
		if sim.Valid {
			if _, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'available', released_at = now() WHERE id = $1 AND status = 'in_use'`, sim.String); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActManage, "gps_device", id, map[string]any{"status": "cancelled"}, reason)
	})
}

// ═══ ٣.٢ التجديد ═══

type RenewalIn struct {
	DeviceID string `json:"deviceId"`
	Plan     string `json:"plan"`
	Note     string `json:"note"`
}

func (s *Service) RequestRenewal(ctx context.Context, by core.Actor, in RenewalIn) (string, error) {
	if PlanDays[in.Plan] == 0 {
		return "", uerr{Msg: "نوع الاشتراك 3 أشهر أو 6 أشهر أو سنوي"}
	}
	note, err := clean(in.Note, 1000)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var st, code string
		err := tx.QueryRowContext(ctx, `SELECT status, code FROM gps_devices WHERE id::text = $1`, in.DeviceID).Scan(&st, &code)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "delivered" {
			return uerr{Msg: "التجديد للجهاز المسلّم"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_renewals (device_id, plan, requested_by, note) VALUES ($1, $2, $3, $4) RETURNING id`, in.DeviceID, in.Plan, by.ID, nz(note)).Scan(&id); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		if err := notifyAll(ctx, tx, to, "طلب تجديد "+code+" ("+PlanAr[in.Plan]+")", "/admin/gps?tab=renewals", "gps-renew:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActRequest, "gps_renewal", id, in, "")
	})
	return id, err
}

type Renewal struct {
	ID          string     `json:"id"`
	DeviceID    string     `json:"deviceId"`
	Device      string     `json:"device"`
	Customer    string     `json:"customer"`
	Plan        string     `json:"plan"`
	PlanAr      string     `json:"planAr"`
	RequestedBy string     `json:"requestedBy"`
	Note        *string    `json:"note"`
	Status      string     `json:"status"`
	Price       *int64     `json:"price"`
	CurrentEnd  *time.Time `json:"currentEnd"`
	NewEnd      *time.Time `json:"newEnd"`
	Reason      *string    `json:"reason"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (s *Service) renewals(ctx context.Context, where string, args ...any) ([]Renewal, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, d.id, d.code, c.name, r.plan, a.display_name, r.note, r.status, r.price, d.sub_end, r.new_end, r.reason, r.created_at
		FROM gps_renewals r JOIN gps_devices d ON d.id = r.device_id JOIN customers c ON c.id = d.customer_id JOIN accounts a ON a.id = r.requested_by
		WHERE `+where+` ORDER BY r.created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Renewal{}
	for rows.Next() {
		var r Renewal
		if err := rows.Scan(&r.ID, &r.DeviceID, &r.Device, &r.Customer, &r.Plan, &r.RequestedBy, &r.Note, &r.Status, &r.Price, &r.CurrentEnd, &r.NewEnd, &r.Reason, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.PlanAr = PlanAr[r.Plan]
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Renewals(ctx context.Context, status string) ([]Renewal, error) {
	if status == "" {
		status = "pending"
	}
	return s.renewals(ctx, `r.status = $1`, status)
}

// DecideRenewal الموافقة: النهاية الجديدة = (النهاية الحالية أو اليوم، الأبعد) + مدة النوع، والسعر ينثبت بسعر اليوم (٣.٢–٣.٣).
func (s *Service) DecideRenewal(ctx context.Context, by core.Actor, id string, approve bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !approve && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الرفض إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, plan, device, requester string
		err := tx.QueryRowContext(ctx, `SELECT status, plan, device_id, requested_by FROM gps_renewals WHERE id::text = $1 FOR UPDATE`, id).Scan(&st, &plan, &device, &requester)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "طلب التجديد مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "pending" {
			return uerr{Msg: "الطلب محسوم من قبل"}
		}
		var code string
		var end time.Time
		var sim sql.NullString
		var kind string
		if err := tx.QueryRowContext(ctx, `SELECT code, sub_end, sim_id, kind FROM gps_devices WHERE id = $1 FOR UPDATE`, device).Scan(&code, &end, &sim, &kind); err != nil {
			return err
		}
		// مراجعة 12-04 (ثانية): جهاز «ويا شريحة» انفكت شريحته ما يتجدد بفلوس وهو بلا شريحة (GPS ٢.١)
		if approve && kind == "device_sim" && !sim.Valid {
			return uerr{Msg: "شريحة الجهاز انفكت — يحتاج شريحة جديدة قبل التجديد"}
		}
		if approve && sim.Valid { // مراجعة 12-04: التجديد يرجّع الشريحة المأشّرة للحرق، والمحروقة ما تتجدد
			st, err := lockSim(ctx, tx, sim.String)
			if err != nil {
				return err
			}
			if st == "burned" {
				return uerr{Msg: "شريحة الجهاز انحرقت — يحتاج شريحة جديدة (طلب جهاز جديد)"}
			}
			if st == "needs_burn" {
				if _, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'in_use', needs_burn_at = NULL WHERE id = $1`, sim.String); err != nil {
					return err
				}
			}
		}
		title := "انرفض تجديد " + code + ": " + reason
		if approve {
			today := s.today()
			price, err := priceOn(ctx, tx, plan, today)
			if err != nil {
				return err
			}
			base := end
			if today.After(base) {
				base = today
			}
			newEnd := base.AddDate(0, 0, PlanDays[plan])
			if _, err := tx.ExecContext(ctx, `UPDATE gps_devices SET sub_end = $2, plan = $3, updated_at = now() WHERE id = $1`, device, newEnd, plan); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE gps_renewals SET status = 'approved', price = $2, new_end = $3, decided_by = $4, decided_at = now(), reason = $5 WHERE id::text = $1`,
				id, price, newEnd, by.ID, nz(reason)); err != nil {
				return err
			}
			title = "انوافق تجديد " + code + " لحد " + clock.Format(newEnd)
		} else if _, err := tx.ExecContext(ctx, `UPDATE gps_renewals SET status = 'rejected', decided_by = $2, decided_at = now(), reason = $3 WHERE id::text = $1`, id, by.ID, reason); err != nil {
			return err
		}
		if requester != by.ID {
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: requester, Category: "gps", Title: title, Link: "/me/gps", EventKey: "gps-renew-done:" + id, CreatedBy: by.ID}); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActManage, "gps_renewal", id, map[string]any{"approve": approve}, reason)
	})
}

// ═══ ٥ الصيانة ═══

type MaintIn struct {
	DeviceID    string `json:"deviceId"`
	Description string `json:"description"`
}

func (s *Service) RequestMaintenance(ctx context.Context, by core.Actor, in MaintIn) (string, error) {
	desc := strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(desc); n < 5 || n > 2000 {
		return "", uerr{Msg: "اوصف المشكلة (5 حروف فما فوگ)"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var st, code string
		err := tx.QueryRowContext(ctx, `SELECT status, code FROM gps_devices WHERE id::text = $1`, in.DeviceID).Scan(&st, &code)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "delivered" {
			return uerr{Msg: "الصيانة للجهاز المسلّم"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_maintenance (device_id, description, requested_by) VALUES ($1, $2, $3) RETURNING id`, in.DeviceID, desc, by.ID).Scan(&id); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		if err := notifyAll(ctx, tx, to, "صيانة جهاز "+code, "/admin/gps?tab=maintenance", "gps-maint:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActRequest, "gps_maintenance", id, in, "")
	})
	return id, err
}

type Maint struct {
	ID          string     `json:"id"`
	DeviceID    string     `json:"deviceId"`
	Device      string     `json:"device"`
	Customer    string     `json:"customer"`
	Phone       string     `json:"phone"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Note        *string    `json:"note"`
	RequestedBy string     `json:"requestedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	DoneAt      *time.Time `json:"doneAt"`
}

func (s *Service) maintenance(ctx context.Context, where string, args ...any) ([]Maint, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id, d.id, d.code, c.name, c.phone, x.description, x.status, x.note, a.display_name, x.created_at, x.done_at
		FROM gps_maintenance x JOIN gps_devices d ON d.id = x.device_id JOIN customers c ON c.id = d.customer_id JOIN accounts a ON a.id = x.requested_by
		WHERE `+where+` ORDER BY x.created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Maint{}
	for rows.Next() {
		var m Maint
		if err := rows.Scan(&m.ID, &m.DeviceID, &m.Device, &m.Customer, &m.Phone, &m.Description, &m.Status, &m.Note, &m.RequestedBy, &m.CreatedAt, &m.DoneAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) Maintenance(ctx context.Context, open bool) ([]Maint, error) {
	if open {
		return s.maintenance(ctx, `x.status <> 'done'`)
	}
	return s.maintenance(ctx, `true`)
}

// UpdateMaintenance قيد العمل ← تم، ويا ملاحظة (تم = ملاحظة إجبارية: شنو انسوّى).
func (s *Service) UpdateMaintenance(ctx context.Context, by core.Actor, id, status, note string) error {
	note = strings.TrimSpace(note)
	if status != "in_progress" && status != "done" {
		return uerr{Msg: "الحالة قيد العمل أو تم"}
	}
	if status == "done" && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب شنو انسوّى"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, requester string
		err := tx.QueryRowContext(ctx, `SELECT status, requested_by FROM gps_maintenance WHERE id::text = $1 FOR UPDATE`, id).Scan(&st, &requester)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "طلب الصيانة مو موجود"}
		}
		if err != nil {
			return err
		}
		if st == "done" || st == status {
			return uerr{Msg: "الطلب بهالحالة من قبل"}
		}
		if status == "done" && st != "in_progress" { // ٥.١ قيد العمل ← تم
			return uerr{Msg: "حوّله «قيد العمل» أول"}
		}
		done := any(nil)
		if status == "done" {
			done = s.now()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gps_maintenance SET status = $2, note = COALESCE($3, note), handled_by = $4, done_at = $5 WHERE id::text = $1`, id, status, nz(note), by.ID, done); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_maintenance", id, map[string]any{"status": status}, note)
	})
}

// ═══ طلباتي ═══

type Mine struct {
	Devices     []Device  `json:"devices"`
	Renewals    []Renewal `json:"renewals"`
	Maintenance []Maint   `json:"maintenance"`
}

func (s *Service) Mine(ctx context.Context, by core.Actor) (Mine, error) {
	var m Mine
	var err error
	if m.Devices, err = s.devices(ctx, `d.sold_by = $1 ORDER BY d.created_at DESC`, by.ID); err != nil {
		return m, err
	}
	if m.Renewals, err = s.renewals(ctx, `r.requested_by = $1`, by.ID); err != nil {
		return m, err
	}
	m.Maintenance, err = s.maintenance(ctx, `x.requested_by = $1`, by.ID)
	return m, err
}

// Lookup للي يسجّل تجديد/صيانة: الأجهزة المسلّمة **بهاتف الزبون بالضبط** بس — الكود متسلسل وينحزر (مراجعة 12-04).
func (s *Service) Lookup(ctx context.Context, q string) ([]Device, error) {
	q = strings.TrimSpace(q)
	if len(q) != 11 || !strings.HasPrefix(q, "07") {
		return []Device{}, nil
	}
	return s.devices(ctx, `d.status = 'delivered' AND c.phone = $1 ORDER BY d.code`, q)
}

// DeviceCounts (لقائمة الزبائن) عدد الأجهزة المسلّمة لكل زبون (ويا المدموجين بيه) — بلا الملغية واللي بعدها ما انسلّمت.
func (s *Service) DeviceCounts(ctx context.Context, customerIDs []string) (map[string]int, error) {
	out := map[string]int{}
	// ويا أجهزة المكررات المدموجة بيه (الدمج ما ينقل السجلات — customers ٣.٢)
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(c.merged_into, c.id), count(*) FROM gps_devices d JOIN customers c ON c.id = d.customer_id
		WHERE d.status = 'delivered' AND COALESCE(c.merged_into, c.id)::text = ANY($1) GROUP BY 1`, pq.Array(customerIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}
