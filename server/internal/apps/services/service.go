// Package services — كتالوج الخدمات وإعداداتها وبنود أسعارها (قواعد الخدمات — معتمدة 12-03).
// الحجوزات وعروض الأسعار يحسبون بـQuote ويثبّتون رقم السعر (PriceID) اللي كان ساري يومهم.
package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) today() time.Time {
	if s.Now == nil {
		return clock.Day(time.Now())
	}
	return clock.Day(s.Now())
}

var (
	codeRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
	categories = map[string]string{"gps": "جي بي اس", "dashcam": "داش كام", "cctv": "كاميرات مراقبة", "solar": "طاقة شمسية", "network": "شبكات",
		"smart_home": "منزل ذكي", "alarm": "إنذار", "decor": "ديكور", "other": "أخرى"}
	modes = map[string]string{ModeFixed: "ثابت", ModePerUnit: "بالوحدة", ModeTiers: "شرائح", ModeSteps: "درجات", ModeBaseExtra: "مقطوع + زيادة", ModeVolume: "سعر الوحدة حسب الكمية"}
)

type q interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// ═══ القراءة ═══

type Price struct {
	ID     string  `json:"id"`
	Params Params  `json:"params"`
	From   string  `json:"from"`
	To     *string `json:"to"`
	Reason string  `json:"reason,omitempty"`
}

type Item struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	NameAr    string  `json:"nameAr"`
	UnitLabel *string `json:"unitLabel"`
	Mode      string  `json:"mode"`
	SortOrder int     `json:"sortOrder"`
	Active    bool    `json:"active"`
	Current   *Price  `json:"current"` // الساري اليوم
	Next      *Price  `json:"next,omitempty"`
}

type Svc struct {
	ID              string   `json:"id"`
	Code            string   `json:"code"`
	NameAr          string   `json:"nameAr"`
	Description     *string  `json:"description"`
	Category        string   `json:"category"`
	SLAHours        int      `json:"slaHours"`
	Duration        int      `json:"durationMinutes"` // تقدير مدة الشغل (للتعارض بالوقت — دازاي 12-03)
	Skills          []string `json:"skills"`
	RequiresDevices bool     `json:"requiresDevices"`
	MinPhotos       int      `json:"minPhotos"`
	OwnerPositionID *string  `json:"ownerPositionId"`
	OwnerPosition   *string  `json:"ownerPosition"`
	SortOrder       int      `json:"sortOrder"`
	Active          bool     `json:"active"`
	Reason          *string  `json:"reason,omitempty"`
	Items           []Item   `json:"items"`
}

func (s *Service) List(ctx context.Context, all bool) ([]Svc, error) {
	where := `s.active`
	if all {
		where = `true`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id, s.code, s.name_ar, s.description, s.category, s.sla_hours, s.duration_minutes, s.skills, s.requires_devices, s.min_photos,
		s.owner_position_id, p.name_ar, s.sort_order, s.active, s.reason
		FROM services s LEFT JOIN org_positions p ON p.id = s.owner_position_id WHERE `+where+` ORDER BY s.active DESC, s.sort_order, s.name_ar`)
	if err != nil {
		return nil, err
	}
	var out []Svc
	idx := map[string]int{}
	for rows.Next() {
		var x Svc
		var skills pq.StringArray
		if err := rows.Scan(&x.ID, &x.Code, &x.NameAr, &x.Description, &x.Category, &x.SLAHours, &x.Duration, &skills, &x.RequiresDevices, &x.MinPhotos,
			&x.OwnerPositionID, &x.OwnerPosition, &x.SortOrder, &x.Active, &x.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		x.Skills, x.Items = []string(skills), []Item{}
		if x.Skills == nil {
			x.Skills = []string{}
		}
		idx[x.ID] = len(out)
		out = append(out, x)
	}
	rows.Close()
	if len(out) == 0 {
		return []Svc{}, nil
	}
	day := s.today()
	irows, err := s.DB.QueryContext(ctx, `SELECT i.service_id, i.id, i.code, i.name_ar, i.unit_label, i.mode, i.sort_order, i.active,
		cp.id, cp.params, cp.valid_from, cp.valid_to, np.id, np.params, np.valid_from
		FROM service_price_items i
		LEFT JOIN service_prices cp ON cp.item_id = i.id AND cp.valid_from <= $1 AND (cp.valid_to IS NULL OR cp.valid_to >= $1)
		LEFT JOIN LATERAL (SELECT id, params, valid_from FROM service_prices WHERE item_id = i.id AND valid_from > $1 ORDER BY valid_from LIMIT 1) np ON true
		WHERE `+map[bool]string{true: "true", false: "i.active"}[all]+` ORDER BY i.active DESC, i.sort_order, i.name_ar`, day)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var sid string
		var it Item
		var cid, nid sql.NullString
		var cpar, npar []byte
		var cf, nf sql.NullTime
		var ct sql.NullTime
		if err := irows.Scan(&sid, &it.ID, &it.Code, &it.NameAr, &it.UnitLabel, &it.Mode, &it.SortOrder, &it.Active, &cid, &cpar, &cf, &ct, &nid, &npar, &nf); err != nil {
			return nil, err
		}
		if cid.Valid {
			p := &Price{ID: cid.String, From: clock.Format(cf.Time)}
			if ct.Valid {
				v := clock.Format(ct.Time)
				p.To = &v
			}
			json.Unmarshal(cpar, &p.Params)
			it.Current = p
		}
		if nid.Valid {
			p := &Price{ID: nid.String, From: clock.Format(nf.Time)}
			json.Unmarshal(npar, &p.Params)
			it.Next = p
		}
		if i, ok := idx[sid]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

func (s *Service) PriceHistory(ctx context.Context, itemID string) ([]Price, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, params, valid_from, valid_to, reason FROM service_prices WHERE item_id::text = $1 ORDER BY valid_from DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Price{}
	for rows.Next() {
		var p Price
		var raw []byte
		var f time.Time
		var t sql.NullTime
		if err := rows.Scan(&p.ID, &raw, &f, &t, &p.Reason); err != nil {
			return nil, err
		}
		json.Unmarshal(raw, &p.Params)
		p.From = clock.Format(f)
		if t.Valid {
			v := clock.Format(t.Time)
			p.To = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ═══ حساب السعر للتطبيقات (٣.٢) ═══

type Line struct {
	Item string  `json:"item"` // رمز البند
	Qty  float64 `json:"qty"`
}

type QuoteLine struct {
	Item    string  `json:"item"`
	Name    string  `json:"name"`
	Qty     float64 `json:"qty"`
	Total   int64   `json:"total"`
	PriceID string  `json:"priceId"` // التطبيق يثبّته: السعر اللي كان ساري يومه
}

type Quote struct {
	ServiceID string      `json:"serviceId"`
	Day       string      `json:"day"`
	Lines     []QuoteLine `json:"lines"`
	Total     int64       `json:"total"`
}

// QuoteAt يحسب سعر خدمة ببنودها بيوم معيّن. بند بلا سعر ساري = خطأ واضح (ما نحسب صفر بصمت).
func QuoteAt(ctx context.Context, x q, serviceID string, lines []Line, day time.Time) (Quote, error) {
	day = clock.Day(day) // يوم بغداد دائماً (بين 00:00 و03:00 بغداد، UTC بعده باليوم اللي فات)
	out := Quote{ServiceID: serviceID, Day: clock.Format(day), Lines: []QuoteLine{}}
	var active bool
	err := x.QueryRowContext(ctx, `SELECT active FROM services WHERE id::text = $1`, serviceID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return out, uerr{Msg: "الخدمة مو موجودة أو موقوفة"}
	}
	if err != nil {
		return out, err
	}
	if len(lines) == 0 {
		return out, uerr{Msg: "اختار بند واحد على الأقل"}
	}
	for _, l := range lines {
		var name, mode, pid string
		var raw []byte
		err := x.QueryRowContext(ctx, `SELECT i.name_ar, i.mode, p.id, p.params FROM service_price_items i
			JOIN service_prices p ON p.item_id = i.id AND p.valid_from <= $3 AND (p.valid_to IS NULL OR p.valid_to >= $3)
			WHERE i.service_id::text = $1 AND i.code = $2 AND i.active`, serviceID, l.Item, day).Scan(&name, &mode, &pid, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			return out, uerr{Msg: "البند «" + l.Item + "» ما إله سعر ساري بهاليوم أو موقوف"}
		}
		if err != nil {
			return out, err
		}
		var p Params
		if err := json.Unmarshal(raw, &p); err != nil {
			return out, err
		}
		// مراجعة الهجوم C29: الكمية بدقة العمود (مرتبتين) قبل الحساب — المحسوب = المخزون والمطبوع (10.004 چانت تنحسب درجة «أكثر من 10» وتنخزن 10.00)
		qty := math.Round(l.Qty*100) / 100
		t, err := Total(mode, p, qty)
		if err != nil {
			return out, uerr{Msg: name + ": " + err.Error()}
		}
		if out.Total > MaxTotal-t {
			return out, uerr{Msg: "المجموع أكثر من 999 مليار"}
		}
		out.Lines = append(out.Lines, QuoteLine{Item: l.Item, Name: name, Qty: qty, Total: t, PriceID: pid})
		out.Total += t
	}
	return out, nil
}

func (s *Service) Quote(ctx context.Context, serviceID string, lines []Line) (Quote, error) {
	return QuoteAt(ctx, s.DB, serviceID, lines, s.today())
}

// ═══ الخدمة ═══

type SvcIn struct {
	Code            string   `json:"code"` // للجديدة بس
	NameAr          string   `json:"nameAr"`
	Description     string   `json:"description"`
	Category        string   `json:"category"`
	SLAHours        int      `json:"slaHours"`
	Duration        int      `json:"durationMinutes"` // تقدير مدة الشغل (للتعارض بالوقت — دازاي 12-03)
	Skills          []string `json:"skills"`
	RequiresDevices bool     `json:"requiresDevices"`
	MinPhotos       int      `json:"minPhotos"`
	OwnerPositionID string   `json:"ownerPositionId"`
	SortOrder       int      `json:"sortOrder"`
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Service) check(ctx context.Context, in *SvcIn) error {
	in.NameAr = strings.Join(strings.Fields(in.NameAr), " ")
	in.Description = strings.TrimSpace(in.Description)
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 120 {
		return uerr{Msg: "اسم الخدمة من 2 لـ120 حرف"}
	}
	if utf8.RuneCountInString(in.Description) > 2000 {
		return uerr{Msg: "الوصف طويل"}
	}
	if categories[in.Category] == "" {
		return uerr{Msg: "نوع الخدمة مو معروف"}
	}
	if in.SLAHours == 0 {
		in.SLAHours = 48 // ٢.١ الافتراضي
	}
	if in.Duration == 0 {
		in.Duration = 60
	}
	if in.Duration < 15 || in.Duration > 720 {
		return uerr{Msg: "مدة الشغل التقديرية من 15 دقيقة لـ12 ساعة"}
	}
	if in.SLAHours < 1 || in.SLAHours > 8760 {
		return uerr{Msg: "وقت الالتزام بالساعات (1 فما فوق)"}
	}
	if in.MinPhotos < 0 || in.MinPhotos > 50 {
		return uerr{Msg: "أقل عدد صور من 0 لـ50"}
	}
	seen := map[string]bool{}
	clean := []string{}
	for _, sk := range in.Skills {
		if seen[sk] {
			continue
		}
		seen[sk] = true
		if err := settings.Check(ctx, s.DB, "skills", sk); err != nil {
			return uerr{Msg: "مهارة مو من قائمة المهارات أو موقوفة"}
		}
		clean = append(clean, sk)
	}
	in.Skills = clean
	if in.OwnerPositionID != "" {
		var ok bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_positions p JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active' WHERE p.id::text = $1 AND p.active)`, in.OwnerPositionID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "مسؤول الخدمة لازم منصب فعال بالهيكل الفعال"}
		}
	}
	return nil
}

func (s *Service) write(ctx context.Context, by core.Actor, act core.Action, ttype string, do func(*sql.Tx) (string, any, error)) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id, ch, err := do(tx)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return "", uerr{Msg: "الرمز أو الاسم مستعمل"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Service) Create(ctx context.Context, by core.Actor, in SvcIn) (string, error) {
	if !codeRe.MatchString(in.Code) {
		return "", uerr{Msg: "الرمز: حروف إنكليزية صغيرة وأرقام و_ (مثل gps_install)"}
	}
	if err := s.check(ctx, &in); err != nil {
		return "", err
	}
	return s.write(ctx, by, ActManage, "service", func(tx *sql.Tx) (string, any, error) {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO services (code, name_ar, description, category, sla_hours, skills, requires_devices, min_photos, owner_position_id, sort_order, created_by, duration_minutes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			in.Code, in.NameAr, nz(in.Description), in.Category, in.SLAHours, pq.Array(in.Skills), in.RequiresDevices, in.MinPhotos, nz(in.OwnerPositionID), in.SortOrder, by.ID, in.Duration).Scan(&id)
		return id, in, err
	})
}

func (s *Service) Update(ctx context.Context, by core.Actor, id string, in SvcIn) error {
	if err := s.check(ctx, &in); err != nil {
		return err
	}
	_, err := s.write(ctx, by, ActManage, "service", func(tx *sql.Tx) (string, any, error) {
		res, err := tx.ExecContext(ctx, `UPDATE services SET name_ar = $2, description = $3, category = $4, sla_hours = $5, skills = $6, requires_devices = $7,
			min_photos = $8, owner_position_id = $9, sort_order = $10, duration_minutes = $11, updated_at = now() WHERE id::text = $1`,
			id, in.NameAr, nz(in.Description), in.Category, in.SLAHours, pq.Array(in.Skills), in.RequiresDevices, in.MinPhotos, nz(in.OwnerPositionID), in.SortOrder, in.Duration)
		if err != nil {
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "الخدمة مو موجودة"}
		}
		return id, in, nil
	})
	return err
}

func (s *Service) SetActive(ctx context.Context, by core.Actor, table, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	ttype := map[string]string{"services": "service", "service_price_items": "service_price_item"}[table]
	_, err := s.write(ctx, by, ActManage, ttype, func(tx *sql.Tx) (string, any, error) {
		qy, args := `UPDATE `+table+` SET active = false, deactivated_at = now(), reason = $2 WHERE id::text = $1 AND active`, []any{id, reason}
		if table == "services" {
			qy, args = `UPDATE services SET active = false, deactivated_at = now(), deactivated_by = $3, reason = $2 WHERE id::text = $1 AND active`, []any{id, reason, by.ID}
		}
		if active {
			qy, args = `UPDATE `+table+` SET active = true, deactivated_at = NULL, reason = NULL`+map[bool]string{true: ", deactivated_by = NULL", false: ""}[table == "services"]+` WHERE id::text = $1 AND NOT active`, []any{id}
		}
		res, err := tx.ExecContext(ctx, qy, args...)
		if err != nil {
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "مو موجود أو بنفس الحالة"}
		}
		return id, map[string]any{"active": active, "reason": reason}, nil
	})
	return err
}

// ═══ بنود الأسعار ═══

type ItemIn struct {
	Code      string `json:"code"` // للجديد بس
	NameAr    string `json:"nameAr"`
	UnitLabel string `json:"unitLabel"`
	Mode      string `json:"mode"` // للجديد بس
	SortOrder int    `json:"sortOrder"`
}

func (in *ItemIn) clean() error {
	in.NameAr, in.UnitLabel = strings.Join(strings.Fields(in.NameAr), " "), strings.TrimSpace(in.UnitLabel)
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 120 {
		return uerr{Msg: "اسم البند من 2 لـ120 حرف"}
	}
	if utf8.RuneCountInString(in.UnitLabel) > 30 {
		return uerr{Msg: "اسم الوحدة طويل"}
	}
	return nil
}

func (s *Service) AddItem(ctx context.Context, by core.Actor, serviceID string, in ItemIn) (string, error) {
	if !codeRe.MatchString(in.Code) {
		return "", uerr{Msg: "رمز البند: حروف إنكليزية صغيرة وأرقام و_ (مثل install)"}
	}
	if modes[in.Mode] == "" {
		return "", uerr{Msg: "النمط مو معروف"}
	}
	if err := in.clean(); err != nil {
		return "", err
	}
	return s.write(ctx, by, ActManage, "service_price_item", func(tx *sql.Tx) (string, any, error) {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO service_price_items (service_id, code, name_ar, unit_label, mode, sort_order, created_by)
			SELECT id, $2, $3, $4, $5, $6, $7 FROM services WHERE id::text = $1 RETURNING id`, serviceID, in.Code, in.NameAr, nz(in.UnitLabel), in.Mode, in.SortOrder, by.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, httpx.NotFound{Msg: "الخدمة مو موجودة"}
		}
		return id, in, err
	})
}

func (s *Service) UpdateItem(ctx context.Context, by core.Actor, id string, in ItemIn) error {
	if err := in.clean(); err != nil {
		return err
	}
	_, err := s.write(ctx, by, ActManage, "service_price_item", func(tx *sql.Tx) (string, any, error) {
		res, err := tx.ExecContext(ctx, `UPDATE service_price_items SET name_ar = $2, unit_label = $3, sort_order = $4 WHERE id::text = $1`, id, in.NameAr, nz(in.UnitLabel), in.SortOrder)
		if err != nil {
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "البند مو موجود"}
		}
		return id, in, nil
	})
	return err
}

type PriceIn struct {
	Params Params `json:"params"`
	From   string `json:"from"`
	Reason string `json:"reason"`
}

// SetPrice (٣.٢) سعر من تاريخ (اليوم أو بعده): اللي قبله يتسكّر باليوم اللي قبله. ما يرجع للماضي ولا يتعدل.
func (s *Service) SetPrice(ctx context.Context, by core.Actor, itemID string, in PriceIn) (string, error) {
	from, err := clock.ParseDay(in.From)
	if err != nil {
		return "", uerr{Msg: "تاريخ السريان بصيغة 2026-12-01"}
	}
	if from.Before(s.today()) {
		return "", uerr{Msg: "السعر ما يرجع للماضي — يسري من اليوم أو بعده"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) < 3 {
		return "", uerr{Msg: "اكتب سبب السعر"}
	}
	return s.write(ctx, by, ActPrices, "service_price", func(tx *sql.Tx) (string, any, error) {
		var mode string
		var active, later bool
		err := tx.QueryRowContext(ctx, `SELECT mode, active, EXISTS (SELECT 1 FROM service_prices WHERE item_id = i.id AND valid_from >= $2)
			FROM service_price_items i WHERE id::text = $1 FOR UPDATE`, itemID, from).Scan(&mode, &active, &later)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, httpx.NotFound{Msg: "البند مو موجود"}
		}
		if err != nil {
			return "", nil, err
		}
		if !active {
			return "", nil, uerr{Msg: "البند موقوف"}
		}
		if err := in.Params.Validate(mode); err != nil {
			return "", nil, uerr{Msg: err.Error()}
		}
		if later {
			return "", nil, uerr{Msg: "اكو سعر يسري من هالتاريخ أو بعده"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE service_prices SET valid_to = $2 WHERE item_id::text = $1 AND (valid_to IS NULL OR valid_to >= $3)`, itemID, from.AddDate(0, 0, -1), from); err != nil {
			return "", nil, err
		}
		raw, _ := json.Marshal(in.Params)
		var id string
		err = tx.QueryRowContext(ctx, `INSERT INTO service_prices (item_id, params, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			itemID, raw, from, in.Reason, by.ID).Scan(&id)
		return id, map[string]any{"item": itemID, "params": in.Params, "from": in.From}, err
	})
}

// Options اختيارات الشاشة: الأنواع والأنماط والمناصب الفعالة (لمسؤول الخدمة).
func (s *Service) Options(ctx context.Context) (map[string]any, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.name_ar || ' — ' || u.name_ar FROM org_positions p
		JOIN org_units u ON u.id = p.unit_id JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active'
		WHERE p.active ORDER BY u.name_ar, p.authority_rank DESC, p.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type opt struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	pos := []opt{}
	for rows.Next() {
		var o opt
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		pos = append(pos, o)
	}
	return map[string]any{"categories": categories, "modes": modes, "positions": pos}, rows.Err()
}
