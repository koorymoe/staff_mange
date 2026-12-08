// Package itassets — جرد أجهزة تقنية المعلومات (rules/IT-ASSETS.md — مسودة ت٦٤ على القديم ItAsset/ItAssetLog):
// الجهاز ومنو ماسكه، وسجل يُضاف بس (عطل، تصليح، صيانة، نقل، حالة). الموظف يشوف أجهزته ويبلّغ عن عطل.
package itassets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

var KindAr = map[string]string{"computer": "🖥️ حاسبة", "laptop": "💻 لابتوب", "server": "🗄️ مخدّم", "network": "🌐 شبكة", "printer": "🖨️ طابعة", "camera": "📹 كاميرا", "phone": "📱 هاتف", "other": "📦 ثاني"}
var StatusAr = map[string]string{"active": "مستعمل", "repair": "بالتصليح", "spare": "احتياط", "retired": "متقاعد"}
var LogAr = map[string]string{"note": "ملاحظة", "fault": "عطل", "repair": "تصليح", "maintenance": "صيانة", "move": "نقل", "status": "حالة"}

// RepeatRepairs ٣.١ تصليح/صيانة 3 مرات بـ90 يوم ← اقتراح استبدال (القديم).
const RepeatRepairs = 3

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "الجهاز مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type In struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Brand         string `json:"brand"`
	Model         string `json:"model"`
	Serial        string `json:"serial"`
	IP            string `json:"ip"`
	Location      string `json:"location"`
	HolderID      string `json:"holderId"`
	PurchaseDate  string `json:"purchaseDate"`
	WarrantyUntil string `json:"warrantyUntil"`
	Notes         string `json:"notes"`
}

func nz(v string) any {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return v
}

func (in *In) check() error {
	in.Name = strings.TrimSpace(in.Name)
	if l := utf8.RuneCountInString(in.Name); l < 2 || l > 120 {
		return uerr{Msg: "اكتب اسم الجهاز (مثلاً: حاسبة الاستقبال)"}
	}
	if KindAr[in.Kind] == "" {
		return uerr{Msg: "نوع الجهاز مو معروف"}
	}
	// مراجعة 12-04: أغلاط الاستمارة 400 مو 500
	in.Serial, in.Brand, in.Model, in.Location, in.IP = strings.TrimSpace(in.Serial), strings.TrimSpace(in.Brand), strings.TrimSpace(in.Model), strings.TrimSpace(in.Location), strings.TrimSpace(in.IP)
	// قبول النظام (assets): IPv4 بأجزاء 0–255 (300.999.1.1 چان ينقبل لأن الفحص بالشكل بس)
	if in.IP != "" {
		if a, err := netip.ParseAddr(in.IP); err != nil || !a.Is4() {
			return uerr{Msg: "عنوان IP غلط (مثلاً 192.168.1.10)"}
		}
	}
	if in.Serial != "" && (utf8.RuneCountInString(in.Serial) < 2 || utf8.RuneCountInString(in.Serial) > 80) {
		return uerr{Msg: "الرقم التسلسلي 2–80 حرف"}
	}
	if utf8.RuneCountInString(in.Brand) > 80 || utf8.RuneCountInString(in.Model) > 80 || utf8.RuneCountInString(in.Location) > 120 || utf8.RuneCountInString(in.Notes) > 2000 {
		return uerr{Msg: "حقل طويل (الشركة والموديل لحد 80، المكان 120، الملاحظات 2000)"}
	}
	if in.PurchaseDate != "" && in.WarrantyUntil != "" && in.WarrantyUntil < in.PurchaseDate {
		return uerr{Msg: "الضمان لازم بعد تاريخ الشراء"}
	}
	for _, d := range []string{in.PurchaseDate, in.WarrantyUntil} {
		if d != "" {
			if _, err := clock.ParseDay(d); err != nil {
				return uerr{Msg: "التاريخ لازم YYYY-MM-DD"}
			}
		}
	}
	return nil
}

func (s *Service) holderOK(ctx context.Context, tx *sql.Tx, id string) error {
	if id == "" {
		return nil
	}
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "الموظف مو موجود"}
	}
	return nil
}

func logRow(ctx context.Context, tx *sql.Tx, asset, kind, note string, cost *int64, by string, at time.Time) error {
	var c any
	if cost != nil {
		c = *cost
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO it_asset_logs (asset_id, kind, note, cost, by_id, at) VALUES ($1, $2, $3, $4, $5, $6)`, asset, kind, note, c, by, at)
	return err
}

func dbErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "it_assets_serial_key") {
		return uerr{Msg: "الرقم التسلسلي مسجّل لجهاز ثاني"}
	}
	if err != nil && strings.Contains(err.Error(), "it_assets_ip_check") {
		return uerr{Msg: "عنوان IP غلط (مثلاً 192.168.1.10)"}
	}
	return err
}

// Create ١.١ جهاز جديد.
func (s *Service) Create(ctx context.Context, by core.Actor, in In) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.holderOK(ctx, tx, in.HolderID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO it_assets (name, kind, brand, model, serial, ip, location, holder_id, purchase_date, warranty_until, notes, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13) RETURNING id`,
			in.Name, in.Kind, nz(in.Brand), nz(in.Model), nz(in.Serial), nz(in.IP), nz(in.Location), nz(in.HolderID), nz(in.PurchaseDate), nz(in.WarrantyUntil), nz(in.Notes), by.ID, s.now()).Scan(&id); err != nil {
			return dbErr(err)
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "it_asset", TargetID: id, Changes: map[string]any{"name": in.Name, "kind": in.Kind}}))
	})
	return id, err
}

// Update ١.٢ تعديل البيانات — الماسك يتبدّل (نقل) والحالة تتبدّل تنكتب بالسجل لحالها.
func (s *Service) Update(ctx context.Context, by core.Actor, id string, in In, status string) error {
	if err := in.check(); err != nil {
		return err
	}
	if StatusAr[status] == "" || status == "retired" {
		return uerr{Msg: "الحالة: مستعمل، بالتصليح، احتياط (التقاعد بزر لحاله بسبب)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var oldStatus string
		var oldHolder sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT status, holder_id FROM it_assets WHERE id::text = $1 FOR UPDATE`, id).Scan(&oldStatus, &oldHolder)
		if errors.Is(err, sql.ErrNoRows) {
			return errNo
		}
		if err != nil {
			return err
		}
		if oldStatus == "retired" {
			return uerr{Msg: "الجهاز متقاعد"}
		}
		if oldHolder.String != in.HolderID { // مراجعة 12-04: ماسك قديم ترك الشغل ما يمنع تعديل الجهاز
			if err := s.holderOK(ctx, tx, in.HolderID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE it_assets SET name = $2, kind = $3, brand = $4, model = $5, serial = $6, ip = $7, location = $8, holder_id = $9,
			purchase_date = $10, warranty_until = $11, notes = $12, status = $13, updated_at = $14 WHERE id::text = $1`,
			id, in.Name, in.Kind, nz(in.Brand), nz(in.Model), nz(in.Serial), nz(in.IP), nz(in.Location), nz(in.HolderID), nz(in.PurchaseDate), nz(in.WarrantyUntil), nz(in.Notes), status, s.now()); err != nil {
			return dbErr(err)
		}
		if oldHolder.String != in.HolderID {
			var from, to string
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT display_name FROM accounts WHERE id::text = $1), 'بلا ماسك'), COALESCE((SELECT display_name FROM accounts WHERE id::text = $2), 'بلا ماسك')`, oldHolder.String, in.HolderID).Scan(&from, &to); err != nil {
				return err
			}
			if err := logRow(ctx, tx, id, "move", "انتقل من "+from+" إلى "+to, nil, by.ID, s.now()); err != nil {
				return err
			}
		}
		if oldStatus != status {
			if err := logRow(ctx, tx, id, "status", StatusAr[oldStatus]+" ← "+StatusAr[status], nil, by.ID, s.now()); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "it_asset", TargetID: id, Changes: map[string]any{"status": status, "holder": in.HolderID}}))
	})
}

// Retire ١.٣ تقاعد الجهاز بسبب — ينزل من عهدة ماسكه وما يتعدل بعد.
func (s *Service) Retire(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب التقاعد"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE it_assets SET status = 'retired', holder_id = NULL, updated_at = $2 WHERE id::text = $1 AND status <> 'retired'`, id, s.now())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNo
		}
		if err := logRow(ctx, tx, id, "status", "تقاعد: "+reason, nil, by.ID, s.now()); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "it_asset", TargetID: id, Changes: map[string]any{"status": "retired"}, Reason: reason}))
	})
}

// AddLog ٢ قيد بالسجل: ملاحظة، تصليح، صيانة (الكلفة للتصليح والصيانة بس).
func (s *Service) AddLog(ctx context.Context, by core.Actor, id, kind, note string, cost *int64) error {
	note = strings.TrimSpace(note)
	if kind != "note" && kind != "repair" && kind != "maintenance" {
		return uerr{Msg: "القيد: ملاحظة، تصليح، أو صيانة"}
	}
	if l := utf8.RuneCountInString(note); l < 3 || l > 2000 {
		return uerr{Msg: "اكتب شنو صار"}
	}
	if cost != nil && (*cost < 0 || kind == "note") {
		return uerr{Msg: "الكلفة للتصليح والصيانة بس"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM it_assets WHERE id::text = $1 AND status <> 'retired')`, id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errNo
		}
		return logRow(ctx, tx, id, kind, note, cost, by.ID, s.now())
	})
}

// ReportFault ٢.٢ الموظف يبلّغ عن عطل بجهاز بعهدته ← قيد «عطل» وتبليغ لتقنية المعلومات.
func (s *Service) ReportFault(ctx context.Context, by core.Actor, id, note string) error {
	note = strings.TrimSpace(note)
	if l := utf8.RuneCountInString(note); l < 5 || l > 2000 {
		return uerr{Msg: "اكتب شنو العطل (5 حروف على الأقل)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var code, name, who string
		err := tx.QueryRowContext(ctx, `SELECT a.code, a.name, ac.display_name FROM it_assets a JOIN accounts ac ON ac.id = a.holder_id
			WHERE a.id::text = $1 AND a.holder_id = $2 AND a.status <> 'retired'`, id, by.ID).Scan(&code, &name, &who)
		if errors.Is(err, sql.ErrNoRows) {
			return errNo
		}
		if err != nil {
			return err
		}
		var logID int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO it_asset_logs (asset_id, kind, note, by_id, at) VALUES ($1, 'fault', $2, $3, $4) RETURNING id`, id, note, by.ID, s.now()).Scan(&logID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND a.id <> $3
			AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, clock.Day(s.now()), string(ActManage), by.ID)
		if err != nil {
			return err
		}
		var to []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return err
			}
			to = append(to, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, a := range to {
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "it", Title: fmt.Sprintf("🛠️ عطل بـ%s %s (%s): %s", code, name, who, note),
				Link: "/admin/it", High: true, EventKey: fmt.Sprintf("itfault:%d:%s", logID, a)}); err != nil {
				return err
			}
		}
		return nil
	})
}

type Log struct {
	ID   int64     `json:"id"`
	Kind string    `json:"kind"`
	Note string    `json:"note"`
	Cost *int64    `json:"cost,omitempty"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

type Asset struct {
	ID            string   `json:"id"`
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Status        string   `json:"status"`
	Brand         *string  `json:"brand"`
	Model         *string  `json:"model"`
	Serial        *string  `json:"serial"`
	IP            *string  `json:"ip"`
	Location      *string  `json:"location"`
	HolderID      *string  `json:"holderId"`
	Holder        *string  `json:"holder"`
	PurchaseDate  *string  `json:"purchaseDate"`
	WarrantyUntil *string  `json:"warrantyUntil"`
	Notes         *string  `json:"notes"`
	Repairs90     int      `json:"repairs90"`
	Cost90        *int64   `json:"cost90,omitempty"`
	OpenFault     bool     `json:"openFault"`
	Alerts        []string `json:"alerts"`
	Logs          []Log    `json:"logs,omitempty"`
}

func (s *Service) assets(ctx context.Context, where string, args ...any) ([]Asset, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.code, a.name, a.kind, a.status, a.brand, a.model, a.serial, a.ip, a.location, a.holder_id, h.display_name,
			to_char(a.purchase_date, 'YYYY-MM-DD'), to_char(a.warranty_until, 'YYYY-MM-DD'), a.notes,
			(SELECT count(*) FROM it_asset_logs l WHERE l.asset_id = a.id AND l.kind IN ('repair','maintenance') AND l.at > now() - interval '90 days'),
			(SELECT sum(l.cost) FROM it_asset_logs l WHERE l.asset_id = a.id AND l.at > now() - interval '90 days'),
			COALESCE((SELECT l.kind = 'fault' FROM it_asset_logs l WHERE l.asset_id = a.id AND l.kind IN ('fault','repair','maintenance') ORDER BY l.at DESC, l.id DESC LIMIT 1), false),
			a.warranty_until IS NOT NULL AND a.warranty_until BETWEEN `+todaySQL+` AND `+todaySQL+` + 30
		FROM it_assets a LEFT JOIN accounts h ON h.id = a.holder_id WHERE `+where+` ORDER BY a.status = 'retired', a.code LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		var x Asset
		var warranty bool
		if err := rows.Scan(&x.ID, &x.Code, &x.Name, &x.Kind, &x.Status, &x.Brand, &x.Model, &x.Serial, &x.IP, &x.Location, &x.HolderID, &x.Holder,
			&x.PurchaseDate, &x.WarrantyUntil, &x.Notes, &x.Repairs90, &x.Cost90, &x.OpenFault, &warranty); err != nil {
			return nil, err
		}
		x.Alerts = []string{}
		if x.OpenFault {
			x.Alerts = append(x.Alerts, "🛠️ بيه عطل مبلّغ وما انصلح")
		}
		if x.Repairs90 >= RepeatRepairs {
			x.Alerts = append(x.Alerts, fmt.Sprintf("🔁 انصلح %d مرات بـ90 يوم — فكّر تستبدله", x.Repairs90))
		}
		if x.Status == "active" && x.HolderID == nil {
			x.Alerts = append(x.Alerts, "👤 مستعمل بلا ماسك")
		}
		if warranty {
			x.Alerts = append(x.Alerts, "📅 الضمان يخلص خلال شهر")
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

const todaySQL = `(now() AT TIME ZONE 'Asia/Baghdad')::date`

func (s *Service) List(ctx context.Context) ([]Asset, error) { return s.assets(ctx, `true`) }

// logs السجل. للموظف (mine): العطل والتصليح والصيانة بس، ومن يوم استلمه هو — بلا ماسكين قبله ولا ملاحظات داخلية (مراجعة 12-04).
func (s *Service) logs(ctx context.Context, id string, mine bool) ([]Log, error) {
	cost := !mine
	where := `l.asset_id::text = $1`
	if mine {
		where += ` AND l.kind IN ('fault','repair','maintenance') AND l.at >= COALESCE((SELECT max(m.at) FROM it_asset_logs m WHERE m.asset_id = l.asset_id AND m.kind = 'move'),
			(SELECT a.created_at FROM it_assets a WHERE a.id = l.asset_id))`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.kind, l.note, l.cost, a.display_name, l.at FROM it_asset_logs l JOIN accounts a ON a.id = l.by_id
		WHERE `+where+` ORDER BY l.at DESC, l.id DESC LIMIT 200`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Log{}
	for rows.Next() {
		var l Log
		if err := rows.Scan(&l.ID, &l.Kind, &l.Note, &l.Cost, &l.By, &l.At); err != nil {
			return nil, err
		}
		if !cost {
			l.Cost = nil
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Asset, error) {
	l, err := s.assets(ctx, `a.id::text = $1`, id)
	if err != nil {
		return Asset{}, err
	}
	if len(l) == 0 {
		return Asset{}, errNo
	}
	x := l[0]
	x.Logs, err = s.logs(ctx, id, false)
	return x, err
}

// Mine ٢.٢ أجهزتي: اللي بعهدتي — بلا الكلف.
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Asset, error) {
	l, err := s.assets(ctx, `a.holder_id = $1 AND a.status <> 'retired'`, by.ID)
	if err != nil {
		return nil, err
	}
	for i := range l {
		l[i].Cost90, l[i].Notes, l[i].IP = nil, nil, nil
		if l[i].Logs, err = s.logs(ctx, l[i].ID, true); err != nil {
			return nil, err
		}
		if len(l[i].Logs) > 5 {
			l[i].Logs = l[i].Logs[:5]
		}
	}
	return l, nil
}

type Opt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (s *Service) Staff(ctx context.Context) ([]Opt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opt{}
	for rows.Next() {
		var o Opt
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
