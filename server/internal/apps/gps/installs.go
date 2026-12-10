package gps

// ═══ تكاليف الشد (نقل «حساب تكاليف الشد» القديم — GpsInstallCostsPage، 12-10) ═══
// بالقديم جانت مخزونة بملاحظات الطلب («منفّذ الشد: فلان · تكلفة الشد: 5000»). هنا سجل صريح لكل جهاز:
// منو شدّه، بيا يوم، وشكد كلّف (دينار كامل). مسؤول الـGPS يسجّله ويصححه (بالتدقيق)، والتقرير شهر × كادر.

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

func init() {
	db.Register(db.Migration{Version: 110, App: "gps", Name: "gps_installs", SQL: `
CREATE TABLE gps_installs (
	device_id    uuid PRIMARY KEY REFERENCES gps_devices(id),
	installer_id uuid NOT NULL REFERENCES accounts(id),
	installed_on date NOT NULL,
	cost         numeric(14,0) NOT NULL CHECK (cost >= 0),
	note         text CHECK (note IS NULL OR length(note) <= 500),
	recorded_by  uuid NOT NULL REFERENCES accounts(id),
	recorded_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gps_installs_on ON gps_installs (installed_on);
CREATE FUNCTION gps_installs_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'gps: ماكو حذف — الشد يتصحح'; END $$;
CREATE TRIGGER gps_installs_no_delete BEFORE DELETE ON gps_installs FOR EACH ROW EXECUTE FUNCTION gps_installs_no_delete();
`})
}

type InstallIn struct {
	InstallerID string `json:"installerId"`
	InstalledOn string `json:"installedOn"`
	Cost        int64  `json:"cost"`
	Note        string `json:"note"`
}

type Install struct {
	Installer   string    `json:"installer"`
	InstallerID string    `json:"installerId"`
	InstalledOn time.Time `json:"installedOn"`
	Cost        int64     `json:"cost"`
	Note        *string   `json:"note"`
}

// RecordInstall يسجّل (أو يصحح) شد جهاز مفعّل أو مسلّم.
func (s *Service) RecordInstall(ctx context.Context, by core.Actor, id string, in InstallIn) error {
	if in.Cost < 0 || in.Cost > 100_000_000 {
		return httpx.UserError{Msg: "الكلفة لازم بين 0 و100,000,000"}
	}
	day, err := clock.ParseDay(in.InstalledOn)
	if err != nil {
		return httpx.UserError{Msg: "يوم الشد مو مفهوم (YYYY-MM-DD)"}
	}
	if day.After(s.today()) {
		return httpx.UserError{Msg: "يوم الشد ما يكون بالمستقبل"}
	}
	if len([]rune(in.Note)) > 500 {
		return httpx.UserError{Msg: "الملاحظة أطول من 500 حرف"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st, code string
		if err := tx.QueryRowContext(ctx, `SELECT status, code FROM gps_devices WHERE id::text = $1 FOR UPDATE`, id).Scan(&st, &code); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "الجهاز مو موجود"}
			}
			return err
		}
		if st != "activated" && st != "delivered" {
			return httpx.UserError{Msg: "الشد ينسجل بعد التفعيل"}
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, in.InstallerID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.UserError{Msg: "اختار منو شدّ الجهاز (موظف فعّال)"}
		}
		var old map[string]any
		var oi string
		var oc int64
		var od time.Time
		if err := tx.QueryRowContext(ctx, `SELECT installer_id, cost, installed_on FROM gps_installs WHERE device_id = $1`, id).Scan(&oi, &oc, &od); err == nil {
			old = map[string]any{"installerId": oi, "cost": oc, "installedOn": clock.Format(od)}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO gps_installs (device_id, installer_id, installed_on, cost, note, recorded_by) VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)
			ON CONFLICT (device_id) DO UPDATE SET installer_id = EXCLUDED.installer_id, installed_on = EXCLUDED.installed_on, cost = EXCLUDED.cost,
				note = EXCLUDED.note, recorded_by = EXCLUDED.recorded_by, recorded_at = now()`, id, in.InstallerID, day, in.Cost, in.Note, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "gps_device", id, map[string]any{"install": in, "before": old, "device": code}, "")
	})
}

type Installer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) Installers(ctx context.Context) ([]Installer, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Installer{}
	for rows.Next() {
		var i Installer
		if err := rows.Scan(&i.ID, &i.Name); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

type CostRow struct {
	Month    string `json:"month"`
	Employee string `json:"employee"`
	Installs int    `json:"installs"`
	Total    int64  `json:"total"`
}

type CostByEmployee struct {
	Employee string `json:"employee"`
	Installs int    `json:"installs"`
	Total    int64  `json:"total"`
}

type CostSummary struct {
	Rows          []CostRow        `json:"rows"`
	ByEmployee    []CostByEmployee `json:"byEmployee"`
	GrandTotal    int64            `json:"grandTotal"`
	TotalInstalls int              `json:"totalInstalls"`
	MonthCount    int              `json:"monthCount"`
	Missing       int              `json:"missing"` // أجهزة مسلّمة بلا شد مسجّل
}

// InstallCosts التقرير: شهر × كادر، والإجمالي لكل كادر. year = 0 = الكل.
func (s *Service) InstallCosts(ctx context.Context, year int) (CostSummary, error) {
	sum := CostSummary{Rows: []CostRow{}, ByEmployee: []CostByEmployee{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT to_char(i.installed_on, 'YYYY-MM'), a.display_name, count(*), sum(i.cost)::bigint
		FROM gps_installs i JOIN accounts a ON a.id = i.installer_id JOIN gps_devices d ON d.id = i.device_id
		WHERE d.status <> 'cancelled' AND ($1 = 0 OR extract(year FROM i.installed_on) = $1)
		GROUP BY 1, 2 ORDER BY 1 DESC, 4 DESC`, year)
	if err != nil {
		return sum, err
	}
	defer rows.Close()
	months := map[string]bool{}
	people := map[string]*CostByEmployee{}
	for rows.Next() {
		var r CostRow
		if err := rows.Scan(&r.Month, &r.Employee, &r.Installs, &r.Total); err != nil {
			return sum, err
		}
		sum.Rows = append(sum.Rows, r)
		sum.GrandTotal += r.Total
		sum.TotalInstalls += r.Installs
		months[r.Month] = true
		if people[r.Employee] == nil {
			people[r.Employee] = &CostByEmployee{Employee: r.Employee}
		}
		people[r.Employee].Installs += r.Installs
		people[r.Employee].Total += r.Total
	}
	if err := rows.Err(); err != nil {
		return sum, err
	}
	for _, p := range people {
		sum.ByEmployee = append(sum.ByEmployee, *p)
	}
	sort.Slice(sum.ByEmployee, func(i, j int) bool { return sum.ByEmployee[i].Total > sum.ByEmployee[j].Total })
	sum.MonthCount = len(months)
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM gps_devices d WHERE d.status = 'delivered' AND NOT EXISTS (SELECT 1 FROM gps_installs i WHERE i.device_id = d.id)`).Scan(&sum.Missing)
	return sum, err
}
