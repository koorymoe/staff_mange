package fleet

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ المرحلة ب (FLEET.md ٢.١–٢.٢، ٢.٧، ٤.٣) — ت٥٥ ═══

var IncidentAr = map[string]string{"fault": "عطل", "damage": "ضرر", "accident": "حادث"}

// ── ٢.١ الحجز المسبق ──

type ReserveIn struct {
	VehicleID string `json:"vehicleId"`
	Purpose   string `json:"purpose"`
	From      string `json:"from"` // RFC3339
	To        string `json:"to"`
}

type Reservation struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	VehicleID   string     `json:"vehicleId"`
	Vehicle     string     `json:"vehicle"`
	Plate       string     `json:"plate"`
	RequesterID string     `json:"requesterId"`
	Requester   string     `json:"requester"`
	Purpose     string     `json:"purpose"`
	From        time.Time  `json:"from"`
	To          time.Time  `json:"to"`
	Status      string     `json:"status"`
	Reason      *string    `json:"reason"`
	DecidedBy   *string    `json:"decidedBy"`
	DecidedAt   *time.Time `json:"decidedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (s *Service) Reserve(ctx context.Context, by core.Actor, in ReserveIn) (string, error) {
	in.Purpose = strings.TrimSpace(in.Purpose)
	if l := utf8.RuneCountInString(in.Purpose); l < 3 || l > 200 {
		return "", uerr{Msg: "اكتب الغرض"}
	}
	from, e1 := time.Parse(time.RFC3339, in.From)
	to, e2 := time.Parse(time.RFC3339, in.To)
	if e1 != nil || e2 != nil || !to.After(from) {
		return "", uerr{Msg: "حدد من ولحد (والنهاية بعد البداية)"}
	}
	if from.Before(s.now().Add(-10 * time.Minute)) {
		return "", uerr{Msg: "الحجز للجاي — مو لوقت فات"}
	}
	if to.Sub(from) > 14*24*time.Hour {
		return "", uerr{Msg: "أطول حجز أسبوعين"}
	}
	var id, code, name string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT name FROM fleet_vehicles WHERE id::text = $1 AND active`, in.VehicleID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_reservations (vehicle_id, requester_id, purpose, from_at, to_at) VALUES ($1, $2, $3, $4, $5) RETURNING id, code`,
			in.VehicleID, by.ID, in.Purpose, from, to).Scan(&id, &code); err != nil {
			var pe *pq.Error
			if errors.As(err, &pe) && pe.Code == "23P01" { // fleet_reservations_no_overlap
				return uerr{Msg: name + " محجوزة (أو بطلب معلّق) بهالوقت — اختار وقت أو سيارة ثانية"}
			}
			return err
		}
		to2, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		if err := notifyAll(ctx, tx, to2, "طلب حجز "+name+" — "+code+" ينتظر موافقتك", "/admin/fleet?tab=reservations", "rsv:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActUse, "fleet_reservation", id, in, "")
	})
	return id, err
}

// DecideReservation (٢.١) إداري السيارات يوافق أو يرفض بسبب — المعلّق بس.
func (s *Service) DecideReservation(ctx context.Context, by core.Actor, id string, approve bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !approve && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الرفض إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var requester, code string
		err := tx.QueryRowContext(ctx, `SELECT requester_id, code FROM fleet_reservations WHERE id::text = $1 AND status = 'pending' FOR UPDATE`, id).Scan(&requester, &code)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود أو انحسم"}
		}
		if err != nil {
			return err
		}
		st, title := "approved", "✅ انوافق على حجزك "+code
		var rs any
		if !approve {
			st, title, rs = "rejected", "❌ انرفض حجزك "+code+": "+reason, reason
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fleet_reservations SET status = $2, reason = $3, decided_by = $4, decided_at = now() WHERE id::text = $1`, id, st, rs, by.ID); err != nil {
			return err
		}
		if err := notifyAll(ctx, tx, []string{requester}, title, "/me/trips", "rsv:"+id+":"+st); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "fleet_reservation", id, map[string]any{"status": st}, reason)
	})
}

// CancelReservation (٢.١) صاحبه قبل البداية، والمسؤول قبل النهاية — بسبب.
func (s *Service) CancelReservation(ctx context.Context, by core.Actor, id, reason string, byManager bool) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "سبب الإلغاء إجباري"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var requester string
		var from, to time.Time
		err := tx.QueryRowContext(ctx, `SELECT requester_id, from_at, to_at FROM fleet_reservations WHERE id::text = $1 AND status IN ('pending','approved') FOR UPDATE`, id).Scan(&requester, &from, &to)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !byManager && requester != by.ID) {
			return httpx.NotFound{Msg: "الحجز مو موجود أو انحسم"}
		}
		if err != nil {
			return err
		}
		if (!byManager && !s.now().Before(from)) || (byManager && !s.now().Before(to)) {
			return uerr{Msg: "الإلغاء قبل البداية بس"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fleet_reservations SET status = 'cancelled', reason = $2, decided_by = $3, decided_at = now() WHERE id::text = $1`, id, reason, by.ID); err != nil {
			return err
		}
		act := ActUse
		if byManager {
			act = ActManage
		}
		return record(ctx, tx, by, act, "fleet_reservation", id, map[string]any{"status": "cancelled"}, reason)
	})
}

func (s *Service) reservations(ctx context.Context, where string, args ...any) ([]Reservation, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.code, v.id, v.name, v.plate, r.requester_id, a.display_name, r.purpose, r.from_at, r.to_at, r.status, r.reason, d.display_name, r.decided_at, r.created_at
		FROM fleet_reservations r JOIN fleet_vehicles v ON v.id = r.vehicle_id JOIN accounts a ON a.id = r.requester_id LEFT JOIN accounts d ON d.id = r.decided_by
		WHERE `+where+` ORDER BY (r.status = 'pending') DESC, r.from_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reservation{}
	for rows.Next() {
		var r Reservation
		if err := rows.Scan(&r.ID, &r.Code, &r.VehicleID, &r.Vehicle, &r.Plate, &r.RequesterID, &r.Requester, &r.Purpose, &r.From, &r.To, &r.Status, &r.Reason, &r.DecidedBy, &r.DecidedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MyReservations (٢.٢) كل واحد حجوزاته.
func (s *Service) MyReservations(ctx context.Context, by core.Actor) ([]Reservation, error) {
	return s.reservations(ctx, `r.requester_id = $1 AND r.to_at > $2::timestamptz - interval '30 days'`, by.ID, s.now())
}

// Reservations (٢.٢) المسؤول الكل: المعلّقة، والجاية، وآخر 30 يوم.
func (s *Service) Reservations(ctx context.Context, vehicle string) ([]Reservation, error) {
	if vehicle != "" {
		return s.reservations(ctx, `r.vehicle_id::text = $1 AND r.to_at > $2::timestamptz - interval '30 days'`, vehicle, s.now())
	}
	return s.reservations(ctx, `r.to_at > $1::timestamptz - interval '30 days'`, s.now())
}

// ── ٢.٧ تقييم المشوار ──

type TripRateIn struct {
	Commitment  int    `json:"commitment"`
	Care        int    `json:"care"`
	Driving     int    `json:"driving"`
	Cleanliness int    `json:"cleanliness"`
	Note        string `json:"note"`
}

// RateTrip (٢.٧) إداري السيارات يقيّم المشوار المنتهي مرة وحدة (مو مشواره هو).
func (s *Service) RateTrip(ctx context.Context, by core.Actor, mission string, in TripRateIn) error {
	for _, v := range []int{in.Commitment, in.Care, in.Driving, in.Cleanliness} {
		if v < 1 || v > 5 {
			return uerr{Msg: "كل بند من 1 لـ5"}
		}
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var driver, status string
		err := tx.QueryRowContext(ctx, `SELECT driver_id, status FROM fleet_missions WHERE id::text = $1`, mission).Scan(&driver, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "المشوار مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "done" {
			return uerr{Msg: "التقييم بعد ما يخلص المشوار"}
		}
		if driver == by.ID {
			return uerr{Msg: "ما تقيّم مشوارك إنت"}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO fleet_trip_ratings (mission_id, commitment, care, driving, cleanliness, note, by_id) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
			mission, in.Commitment, in.Care, in.Driving, in.Cleanliness, nz(in.Note), by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المشوار انقيّم قبل — التقييم مرة وحدة"}
		}
		return record(ctx, tx, by, ActManage, "fleet_mission", mission, in, "")
	})
}

// ── ٤.٣ الأعطال والحوادث ──

type IncidentIn struct {
	VehicleID    string `json:"vehicleId"`
	Kind         string `json:"kind"`
	Description  string `json:"description"`
	Place        string `json:"place"`
	DriverID     string `json:"driverId"`
	Witnesses    string `json:"witnesses"`
	PoliceReport string `json:"policeReport"`
}

type Photo struct {
	Name string
	Body io.Reader
}

// MaxIncidentPhotos صور/فيديو العطل (٤.٣).
const MaxIncidentPhotos = 5

// ReportIncident (٤.٣) أي واحد بـ`fleet.use` (أو المسؤول) يبلّغ: الوصف إلزامي، والحادث بمكانه. عطل/حادث مفتوح = السيارة «بالصيانة».
func (s *Service) ReportIncident(ctx context.Context, by core.Actor, act core.Action, in IncidentIn, photos []Photo) (string, error) {
	in.Description, in.Place = strings.TrimSpace(in.Description), strings.TrimSpace(in.Place)
	if IncidentAr[in.Kind] == "" {
		return "", uerr{Msg: "النوع: عطل، ضرر، حادث"}
	}
	if l := utf8.RuneCountInString(in.Description); l < 5 || l > 2000 {
		return "", uerr{Msg: "اكتب شنو صار (الوصف إجباري)"}
	}
	if in.Kind == "accident" && utf8.RuneCountInString(in.Place) < 2 {
		return "", uerr{Msg: "الحادث: اكتب مكانه"}
	}
	if utf8.RuneCountInString(in.Place) > 200 || utf8.RuneCountInString(in.Witnesses) > 300 || utf8.RuneCountInString(in.PoliceReport) > 60 {
		return "", uerr{Msg: "حقل طويل"}
	}
	if len(photos) > MaxIncidentPhotos {
		return "", uerr{Msg: fmt.Sprintf("لحد %d صور", MaxIncidentPhotos)}
	}
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM fleet_vehicles WHERE id::text = $1 AND active`, in.VehicleID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "السيارة مو موجودة أو متوقفة"}
		}
		if err != nil {
			return err
		}
		var driver any
		if in.DriverID != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff')`, in.DriverID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return uerr{Msg: "السوّاق مو موجود"}
			}
			driver = in.DriverID
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO fleet_incidents (vehicle_id, kind, description, place, driver_id, witnesses, police_report, reported_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, code`,
			in.VehicleID, in.Kind, in.Description, nz(in.Place), driver, nz(in.Witnesses), nz(in.PoliceReport), by.ID).Scan(&id, &code); err != nil {
			return err
		}
		for _, p := range photos {
			ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "fleet", Purpose: "incident_photo", Action: act, Name: p.Name, Body: p.Body, Kinds: files.Images})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO fleet_incident_photos (incident_id, file_id) VALUES ($1, $2)`, id, ref.ID); err != nil {
				return err
			}
		}
		to, err := s.holders(ctx, tx, ActManage)
		if err != nil {
			return err
		}
		if in.Kind == "accident" { // الحادث للمراقب هم
			m, err := s.holders(ctx, tx, ActMonitor)
			if err != nil {
				return err
			}
			to = append(to, m...)
		}
		seen, uniq := map[string]bool{by.ID: true}, []string{}
		for _, a := range to {
			if !seen[a] {
				seen[a] = true
				uniq = append(uniq, a)
			}
		}
		if err := notifyAll(ctx, tx, uniq, "🚨 "+IncidentAr[in.Kind]+" "+name+" ("+code+"): "+trimRunes(in.Description, 80), "/admin/fleet?tab=incidents", "inc:"+id); err != nil {
			return err
		}
		return record(ctx, tx, by, act, "fleet_incident", id, map[string]any{"kind": in.Kind, "vehicle": in.VehicleID, "photos": len(photos)}, "")
	})
	return id, err
}

func trimRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// ResolveIncident (٤.٣) إداري السيارات يسكّره ويا كلفة التصليح (0 مسموح) وشنو انسوّى.
func (s *Service) ResolveIncident(ctx context.Context, by core.Actor, id string, cost int64, resolution string) error {
	resolution = strings.TrimSpace(resolution)
	if l := utf8.RuneCountInString(resolution); l < 3 || l > 1000 {
		return uerr{Msg: "اكتب شنو انسوّى"}
	}
	if cost < 0 || cost > 999000000000 {
		return uerr{Msg: "الكلفة رقم من صفر وطالع"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE fleet_incidents SET status = 'resolved', repair_cost = $2, resolution = $3, resolved_by = $4, resolved_at = now() WHERE id::text = $1 AND status = 'open'`, id, cost, resolution, by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "العطل مو موجود أو محلول"}
		}
		return record(ctx, tx, by, ActManage, "fleet_incident", id, map[string]any{"cost": cost}, resolution)
	})
}

type Incident struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	VehicleID    string     `json:"vehicleId"`
	Vehicle      string     `json:"vehicle"`
	Plate        string     `json:"plate"`
	Kind         string     `json:"kind"`
	Description  string     `json:"description"`
	Place        *string    `json:"place"`
	Driver       *string    `json:"driver"`
	Witnesses    *string    `json:"witnesses"`
	PoliceReport *string    `json:"policeReport"`
	Status       string     `json:"status"`
	RepairCost   *int64     `json:"repairCost"`
	Resolution   *string    `json:"resolution"`
	ReportedBy   string     `json:"reportedBy"`
	ReportedAt   time.Time  `json:"reportedAt"`
	ResolvedAt   *time.Time `json:"resolvedAt"`
	Photos       []string   `json:"photos"`
}

func (s *Service) incidents(ctx context.Context, where string, args ...any) ([]Incident, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.code, v.id, v.name, v.plate, i.kind, i.description, i.place, d.display_name, i.witnesses, i.police_report,
		i.status, i.repair_cost, i.resolution, rb.display_name, i.reported_at, i.resolved_at,
		COALESCE((SELECT array_agg(p.file_id::text ORDER BY p.at) FROM fleet_incident_photos p WHERE p.incident_id = i.id), '{}')
		FROM fleet_incidents i JOIN fleet_vehicles v ON v.id = i.vehicle_id LEFT JOIN accounts d ON d.id = i.driver_id JOIN accounts rb ON rb.id = i.reported_by
		WHERE `+where+` ORDER BY (i.status = 'open') DESC, i.reported_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		var x Incident
		if err := rows.Scan(&x.ID, &x.Code, &x.VehicleID, &x.Vehicle, &x.Plate, &x.Kind, &x.Description, &x.Place, &x.Driver, &x.Witnesses, &x.PoliceReport,
			&x.Status, &x.RepairCost, &x.Resolution, &x.ReportedBy, &x.ReportedAt, &x.ResolvedAt, pq.Array(&x.Photos)); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Incidents المسؤول والمراقب: المفتوحة كلها والمحلولة آخر 90 يوم.
func (s *Service) Incidents(ctx context.Context, vehicle string) ([]Incident, error) {
	if vehicle != "" {
		return s.incidents(ctx, `i.vehicle_id::text = $1`, vehicle)
	}
	return s.incidents(ctx, `(i.status = 'open' OR i.resolved_at > now() - interval '90 days')`)
}

// MyIncidents اللي بلّغ عنها الموظف (سجلاته هو).
func (s *Service) MyIncidents(ctx context.Context, by core.Actor) ([]Incident, error) {
	return s.incidents(ctx, `i.reported_by = $1`, by.ID)
}

// IncidentPhoto يتأكد إن الصورة لعطل يشوفه الطالب (الكل للمسؤول/المراقب، واللي بلّغ عنها للموظف).
func (s *Service) IncidentPhoto(ctx context.Context, incident, file, owner string) error {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM fleet_incident_photos p JOIN fleet_incidents i ON i.id = p.incident_id
		WHERE p.incident_id::text = $1 AND p.file_id::text = $2 AND ($3 = '' OR i.reported_by::text = $3))`, incident, file, owner).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الصورة مو موجودة"}
	}
	return nil
}
