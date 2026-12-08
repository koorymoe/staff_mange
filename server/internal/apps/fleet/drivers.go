package fleet

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/core"
	"alamani/internal/platform/clock"

	"github.com/lib/pq"
)

// ═══ ١.٤ السوّاق المخوّل (قبول النظام — assets) ═══
//
// إداري السيارات يسجّل لكل سوّاق: رقم إجازة السياقة وانتهاؤها، يوم توقيع التعهد، والسيارات المسموحة (أو كلها).
// الإجازة المنتهية أو اللي تخلص خلال 30 يوم = تنبيه (الفاحص)، ومشوار بإجازة منتهية أو بسيارة مو مسموحة أو بتخويل
// مسحوب = تنبيه للمراقب ويا المشوار — **ما يمنع** (مثل ٢.٦: الشغل ما يوقف — ينتظر قرار دازاي).

type DriverIn struct {
	AccountID     string   `json:"accountId"`
	LicenseNo     string   `json:"licenseNo"`
	LicenseExpiry string   `json:"licenseExpiry"`
	PledgeOn      string   `json:"pledgeOn"`
	AllVehicles   bool     `json:"allVehicles"`
	VehicleIDs    []string `json:"vehicleIds"`
	Active        *bool    `json:"active"` // فاضي = فعّال
	Reason        string   `json:"reason"`
}

type Driver struct {
	ID            string    `json:"id"`
	AccountID     string    `json:"accountId"`
	Name          string    `json:"name"`
	LicenseNo     string    `json:"licenseNo"`
	LicenseExpiry time.Time `json:"licenseExpiry"`
	DaysLeft      int       `json:"daysLeft"`
	PledgeOn      *string   `json:"pledgeOn"`
	AllVehicles   bool      `json:"allVehicles"`
	VehicleIDs    []string  `json:"vehicleIds"`
	Vehicles      []string  `json:"vehicles"`
	Active        bool      `json:"active"`
	Reason        *string   `json:"reason"`
	Status        string    `json:"status"` // ok · expiring · expired · revoked
	By            string    `json:"by"`
	At            time.Time `json:"at"`
}

const driverExpirySoon = 30

func (s *Service) SetDriver(ctx context.Context, by core.Actor, in DriverIn) (string, error) {
	in.LicenseNo, in.Reason = strings.TrimSpace(in.LicenseNo), strings.TrimSpace(in.Reason)
	active := in.Active == nil || *in.Active
	if n := utf8.RuneCountInString(in.LicenseNo); n < 3 || n > 40 {
		return "", uerr{Msg: "رقم إجازة السياقة 3–40 حرف"}
	}
	exp, err := clock.ParseDay(in.LicenseExpiry)
	if err != nil {
		return "", uerr{Msg: "تاريخ انتهاء الإجازة غلط"}
	}
	var pledge any
	if p := strings.TrimSpace(in.PledgeOn); p != "" {
		d, err := clock.ParseDay(p)
		if err != nil || d.After(s.today()) {
			return "", uerr{Msg: "يوم توقيع التعهد اليوم أو قبله"}
		}
		pledge = clock.Format(d)
	}
	if !active && utf8.RuneCountInString(in.Reason) < 3 {
		return "", uerr{Msg: "سبب سحب التخويل إجباري"}
	}
	if utf8.RuneCountInString(in.Reason) > 300 {
		return "", uerr{Msg: "السبب طويل"}
	}
	ids := []string{}
	if !in.AllVehicles {
		seen := map[string]bool{}
		for _, v := range in.VehicleIDs {
			if v = strings.TrimSpace(v); v != "" && !seen[v] {
				seen[v] = true
				ids = append(ids, v)
			}
		}
		if active && len(ids) == 0 {
			return "", uerr{Msg: "اختار السيارات المسموحة، أو «كل السيارات»"}
		}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, in.AccountID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "السوّاق لازم موظف فعّال"}
		}
		if len(ids) > 0 {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM fleet_vehicles WHERE id::text = ANY($1)`, pq.Array(ids)).Scan(&n); err != nil {
				return err
			}
			if n != len(ids) {
				return uerr{Msg: "سيارة مو موجودة بالقائمة"}
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_drivers (account_id, license_no, license_expiry, pledge_on, all_vehicles, vehicles, active, reason, by_id)
			VALUES ($1, $2, $3, $4, $5, $6::uuid[], $7, $8, $9) RETURNING id`,
			in.AccountID, in.LicenseNo, clock.Format(exp), pledge, in.AllVehicles, pq.Array(ids), active, nz(in.Reason), by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_driver", in.AccountID, in, in.Reason)
	})
	return id, err
}

// AuthorizedDrivers التخويل الحالي لكل سوّاق (الأحدث)، المنتهي والقريب أول.
func (s *Service) AuthorizedDrivers(ctx context.Context) ([]Driver, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.account_id, a.display_name, d.license_no, d.license_expiry, to_char(d.pledge_on, 'YYYY-MM-DD'),
			d.all_vehicles, d.vehicles::text[], COALESCE((SELECT array_agg(v.name ORDER BY v.name) FROM fleet_vehicles v WHERE v.id = ANY(d.vehicles)), '{}'),
			d.active, d.reason, b.display_name, d.at
		FROM (SELECT DISTINCT ON (account_id) * FROM fleet_drivers ORDER BY account_id, at DESC, id) d
		JOIN accounts a ON a.id = d.account_id JOIN accounts b ON b.id = d.by_id
		ORDER BY d.active DESC, d.license_expiry, a.display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	today := s.today()
	out := []Driver{}
	for rows.Next() {
		var d Driver
		if err := rows.Scan(&d.ID, &d.AccountID, &d.Name, &d.LicenseNo, &d.LicenseExpiry, &d.PledgeOn, &d.AllVehicles, pq.Array(&d.VehicleIDs), pq.Array(&d.Vehicles), &d.Active, &d.Reason, &d.By, &d.At); err != nil {
			return nil, err
		}
		if exp, err := clock.ParseDay(d.LicenseExpiry.Format(time.DateOnly)); err == nil {
			d.DaysLeft = int(exp.Sub(today).Hours() / 24)
		}
		switch {
		case !d.Active:
			d.Status = "revoked"
		case d.DaysLeft < 0:
			d.Status = "expired"
		case d.DaysLeft <= driverExpirySoon:
			d.Status = "expiring"
		default:
			d.Status = "ok"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// driverIssue شنو الغلط بتخويل السوّاق لهالسيارة اليوم — "" = تمام أو ماكو تخويل مسجّل (ما ينبّه لحد ما ينسجل).
func (s *Service) driverIssue(ctx context.Context, tx *sql.Tx, driver, vehicle string) (string, error) {
	var active, all bool
	var expiry time.Time
	var vehicles []string
	err := tx.QueryRowContext(ctx, `SELECT active, license_expiry, all_vehicles, vehicles::text[] FROM fleet_drivers WHERE account_id::text = $1 ORDER BY at DESC, id LIMIT 1`, driver).
		Scan(&active, &expiry, &all, pq.Array(&vehicles))
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	switch {
	case !active:
		return "تخويل السياقة مالته مسحوب", nil
	case expiry.Format(time.DateOnly) < clock.Format(s.today()):
		return "إجازة السياقة مالته منتهية من " + expiry.Format(time.DateOnly), nil
	case !all:
		for _, v := range vehicles {
			if v == vehicle {
				return "", nil
			}
		}
		return "هالسيارة مو من السيارات المسموحة إله", nil
	}
	return "", nil
}

// driverChecks للفاحص: الإجازة المنتهية (مرة) واللي تخلص خلال 30 يوم (مرة) لكل تخويل فعّال.
func (s *Service) driverChecks(ctx context.Context, tx *sql.Tx) ([][3]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT d.id, a.display_name, to_char(d.license_expiry, 'YYYY-MM-DD'), d.license_expiry < $1::date
		FROM (SELECT DISTINCT ON (account_id) * FROM fleet_drivers ORDER BY account_id, at DESC, id) d JOIN accounts a ON a.id = d.account_id
		WHERE d.active AND a.active AND d.license_expiry <= $1::date + $2::int ORDER BY d.license_expiry`, clock.Format(s.today()), driverExpirySoon)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][3]string
	for rows.Next() {
		var id, name, exp string
		var expired bool
		if err := rows.Scan(&id, &name, &exp, &expired); err != nil {
			return nil, err
		}
		if expired {
			out = append(out, [3]string{"fleet-license-expired:" + id, fmt.Sprintf("إجازة سياقة %s منتهية (%s)", name, exp), "/admin/fleet?tab=drivers"})
		} else {
			out = append(out, [3]string{"fleet-license-soon:" + id, fmt.Sprintf("إجازة سياقة %s تنتهي %s", name, exp), "/admin/fleet?tab=drivers"})
		}
	}
	return out, rows.Err()
}
