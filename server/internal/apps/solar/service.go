// Package solar — الطاقة الشمسية (rules/SOLAR.md، مسودة ت٥٧). المرحلة أ: الاستفسار — أي موظف يسأل الزبون
// والنظام يقدّر الحجم والسعر، والتقني يتصل خلال يوم، وأبو الجودة يتأكد ويسكّر.
package solar

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// TechSLA ٢.٢ التقني يتصل خلال 24 ساعة.
const TechSLA = 24 * time.Hour

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errHidden = httpx.NotFound{Msg: "الاستفسار مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func oneOf(v string, ok ...string) bool {
	for _, o := range ok {
		if v == o {
			return true
		}
	}
	return false
}

func nz(v string) any {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return v
}

// ═══ ٤ الإعدادات ═══

type Appliance struct {
	Name  string  `json:"name"`
	MinKw float64 `json:"minKw"`
	MaxKw float64 `json:"maxKw"`
}

type Band struct {
	Kw      float64 `json:"kw"`
	Economy int64   `json:"economy"`
	Mid     int64   `json:"mid"`
	High    int64   `json:"high"`
}

type Settings struct {
	Appliances []Appliance `json:"appliances"`
	Bands      []Band      `json:"bands"`
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	var st Settings
	var a, b []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT appliances, bands FROM solar_settings`).Scan(&a, &b); err != nil {
		return st, err
	}
	if err := json.Unmarshal(a, &st.Appliances); err != nil {
		return st, err
	}
	return st, json.Unmarshal(b, &st.Bands)
}

func (s *Service) SetSettings(ctx context.Context, by core.Actor, in Settings) error {
	seen := map[string]bool{}
	apps := []Appliance{}
	for _, x := range in.Appliances {
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" {
			continue
		}
		if seen[x.Name] || utf8.RuneCountInString(x.Name) > 60 || x.MinKw < 0 || x.MaxKw <= 0 || x.MinKw > x.MaxKw || x.MaxKw > 100 {
			return uerr{Msg: "تأكد: اسم الجهاز ما مكرر، الأرقام موجبة (لحد 100 كيلو واط)، والأقل ما يعبر الأكثر"}
		}
		seen[x.Name] = true
		apps = append(apps, x)
	}
	kws := map[float64]bool{}
	bands := []Band{}
	for _, b := range in.Bands {
		if b.Kw == 0 && b.Economy == 0 && b.Mid == 0 && b.High == 0 {
			continue
		}
		if b.Kw <= 0 || b.Kw > 1000 || kws[b.Kw] || b.Economy < 0 || b.Mid < 0 || b.High < 0 || b.Economy > 999000000000 || b.Mid > 999000000000 || b.High > 999000000000 {
			return uerr{Msg: "كل حجم رقم موجب وما مكرر، والأسعار ما بيها سالب"}
		}
		kws[b.Kw] = true
		bands = append(bands, b)
	}
	sort.Slice(bands, func(i, j int) bool { return bands[i].Kw < bands[j].Kw })
	aj, _ := json.Marshal(apps)
	bj, _ := json.Marshal(bands)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE solar_settings SET appliances = $1, bands = $2, updated_by = $3, updated_at = now()`, string(aj), string(bj), by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSettings, TargetType: "solar_settings", TargetID: "1", Changes: map[string]any{"appliances": len(apps), "bands": len(bands)}})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ ١.٢ التقدير ═══

type Tier struct {
	Tier string `json:"tier"` // economy · mid · high
	Min  int64  `json:"min"`
	Max  int64  `json:"max"`
}

type Estimate struct {
	MinKw float64 `json:"minKw"`
	MaxKw float64 `json:"maxKw"`
	Tiers []Tier  `json:"tiers"`
}

// estimate الحجم من الأجهزة (أقل/أكثر × العدد)، والأسعار من الأحجام بالمدى (أو أقرب حجم أكبر، وإلا الأكبر).
func estimate(st Settings, in Intake) Estimate {
	kw := map[string]Appliance{}
	for _, a := range st.Appliances {
		kw[a.Name] = a
	}
	e := Estimate{Tiers: []Tier{}}
	for _, a := range in.Appliances {
		if x, ok := kw[a.Type]; ok {
			e.MinKw += x.MinKw * float64(a.Count)
			e.MaxKw += x.MaxKw * float64(a.Count)
		}
	}
	e.MinKw, e.MaxKw = math.Round(e.MinKw*100)/100, math.Round(e.MaxKw*100)/100
	if e.MaxKw <= 0 || len(st.Bands) == 0 {
		return e
	}
	pick := []Band{}
	for _, b := range st.Bands {
		if b.Kw >= e.MinKw && b.Kw <= e.MaxKw {
			pick = append(pick, b)
		}
	}
	if len(pick) == 0 {
		best := st.Bands[len(st.Bands)-1]
		for _, b := range st.Bands {
			if b.Kw >= e.MaxKw {
				best = b
				break
			}
		}
		pick = []Band{best}
	}
	for _, t := range []struct {
		name string
		get  func(Band) int64
	}{{"economy", func(b Band) int64 { return b.Economy }}, {"mid", func(b Band) int64 { return b.Mid }}, {"high", func(b Band) int64 { return b.High }}} {
		lo, hi := int64(math.MaxInt64), int64(0)
		for _, b := range pick {
			if v := t.get(b); v > 0 {
				lo, hi = min(lo, v), max(hi, v)
			}
		}
		if hi > 0 {
			e.Tiers = append(e.Tiers, Tier{Tier: t.name, Min: lo, Max: hi})
		}
	}
	return e
}

// ═══ ١ الاستفسار ═══

type IntakeAppliance struct {
	Type      string `json:"type"`
	Count     int    `json:"count"`
	Condition string `json:"condition,omitempty"` // old · new
}

type Intake struct {
	HouseArea     *float64          `json:"houseArea,omitempty"`
	RoofArea      *float64          `json:"roofArea,omitempty"`
	HouseType     string            `json:"houseType,omitempty"`
	RoofObstacles *bool             `json:"roofObstacles,omitempty"`
	ObstaclesNote string            `json:"obstaclesNote,omitempty"`
	Usage         string            `json:"usage,omitempty"` // day_night · night · day
	Appliances    []IntakeAppliance `json:"appliances,omitempty"`
}

func (in *Intake) clean() error {
	for _, v := range []*float64{in.HouseArea, in.RoofArea} {
		if v != nil && (*v < 0 || *v > 100000) {
			return uerr{Msg: "المساحة رقم من 0 لحد 100,000 م²"}
		}
	}
	if !oneOf(in.Usage, "", "day_night", "night", "day") {
		return uerr{Msg: "الاستعمال: ليل ونهار، ليل، نهار"}
	}
	in.HouseType, in.ObstaclesNote = strings.TrimSpace(in.HouseType), strings.TrimSpace(in.ObstaclesNote)
	if utf8.RuneCountInString(in.HouseType) > 60 || utf8.RuneCountInString(in.ObstaclesNote) > 300 {
		return uerr{Msg: "حقل طويل"}
	}
	if in.RoofObstacles == nil || !*in.RoofObstacles {
		in.ObstaclesNote = ""
	}
	out := []IntakeAppliance{}
	seen := map[string]bool{}
	for _, a := range in.Appliances {
		a.Type = strings.TrimSpace(a.Type)
		if a.Type == "" || a.Count <= 0 {
			continue
		}
		if a.Count > 100 || utf8.RuneCountInString(a.Type) > 60 || seen[a.Type] {
			return uerr{Msg: "الأجهزة: الاسم ما يتكرر والعدد لحد 100"}
		}
		if !oneOf(a.Condition, "", "old", "new") {
			return uerr{Msg: "حالة الجهاز: قديم أو جديد"}
		}
		seen[a.Type] = true
		out = append(out, a)
	}
	if len(out) > 30 {
		return uerr{Msg: "لحد 30 نوع جهاز"}
	}
	in.Appliances = out
	return nil
}

type InquiryIn struct {
	CustomerName string `json:"customerName"`
	Phone        string `json:"phone"`
	Area         string `json:"area"`
	Note         string `json:"note"`
	Intake       Intake `json:"intake"`
	SiteVisitAt  string `json:"siteVisitAt"` // RFC3339 — ١.٣ (أ)
	Answered     bool   `json:"answered"`    // ١.٣ (ب) جاوبه وبس يستفسر
}

// Preview ١.٢ التقدير قبل الحفظ (نفس الحسبة).
func (s *Service) Preview(ctx context.Context, in Intake) (Estimate, error) {
	if err := in.clean(); err != nil {
		return Estimate{}, err
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return Estimate{}, err
	}
	return estimate(st, in), nil
}

func (s *Service) holders(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, act core.Action) ([]string, error) {
	rows, err := x.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, clock.Day(s.now()), string(act))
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

func notify(ctx context.Context, tx *sql.Tx, to []string, link, title, key string, high bool) error {
	seen := map[string]bool{}
	for _, a := range to {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "solar", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

func ownerID(ctx context.Context, tx *sql.Tx) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s *Service) Create(ctx context.Context, by core.Actor, in InquiryIn) (string, error) {
	in.CustomerName = strings.TrimSpace(in.CustomerName)
	if l := utf8.RuneCountInString(in.CustomerName); l < 2 || l > 120 {
		return "", uerr{Msg: "اكتب اسم الزبون"}
	}
	phone := customers.NormalizePhone(in.Phone)
	if len(phone) != 11 || !strings.HasPrefix(phone, "07") {
		return "", uerr{Msg: "رقم الهاتف لازم 07xxxxxxxxx"}
	}
	if utf8.RuneCountInString(in.Area) > 120 || utf8.RuneCountInString(in.Note) > 1000 {
		return "", uerr{Msg: "حقل طويل"}
	}
	if err := in.Intake.clean(); err != nil {
		return "", err
	}
	var visit any
	if strings.TrimSpace(in.SiteVisitAt) != "" {
		v, err := time.Parse(time.RFC3339, in.SiteVisitAt)
		if err != nil || v.Before(s.now().Add(-time.Hour)) || v.After(s.now().AddDate(0, 3, 0)) {
			return "", uerr{Msg: "موعد الكشف لازم بالجاي (لحد 3 أشهر)"}
		}
		visit = v
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return "", err
	}
	est := estimate(st, in.Intake)
	ij, _ := json.Marshal(in.Intake)
	tj, _ := json.Marshal(est.Tiers)
	var minKw, maxKw any
	if est.MaxKw > 0 {
		minKw, maxKw = est.MinKw, est.MaxKw
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var answered any
	if in.Answered && visit == nil {
		answered = s.now()
	}
	var id string
	var number int
	if err := tx.QueryRowContext(ctx, `INSERT INTO solar_inquiries (customer_name, phone, area, note, intake, est_min_kw, est_max_kw, est_tiers, site_visit_at, answered_at, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id, number`,
		in.CustomerName, phone, nz(in.Area), nz(in.Note), string(ij), minKw, maxKw, string(tj), visit, answered, by.ID, s.now()).Scan(&id, &number); err != nil {
		return "", err
	}
	// ١.٣ وين يروح
	var to []string
	link := "/admin/solar"
	title := fmt.Sprintf("☀️ استفسار طاقة شمسية #%d — تواصل ويا الزبون وسجّل النتيجة (خلال 24 ساعة)", number)
	switch {
	case visit != nil:
		to, err = s.holders(ctx, tx, ActTech)
		title = fmt.Sprintf("☀️ استفسار #%d: الزبون يريد كشف موقعي %s", number, visit.(time.Time).In(clock.Baghdad).Format("2006-01-02 15:04"))
	case answered != nil:
		to, err = s.holders(ctx, tx, ActVerify)
		link = "/admin/solar-verify"
		title = fmt.Sprintf("⭐ استفسار #%d: الموظف جاوب الزبون (بس يستفسر) — اتصل وتأكد", number)
	default:
		to, err = s.holders(ctx, tx, ActTech)
	}
	if err != nil {
		return "", err
	}
	if err := notify(ctx, tx, to, link, title, "sol:"+id, false); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActInquiry, TargetType: "solar_inquiry", TargetID: id,
		Changes: map[string]any{"number": number, "visit": visit != nil, "answered": answered != nil, "kw": []float64{est.MinKw, est.MaxKw}}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Claim ٢.١ التقني يستلم (حتى ما يتصلون اثنين).
func (s *Service) Claim(ctx context.Context, by core.Actor, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE solar_inquiries SET tech_id = $2, tech_claimed_at = now()
		WHERE id::text = $1 AND tech_id IS NULL AND tech_outcome IS NULL AND verified_at IS NULL`, id, by.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr{Msg: "الاستفسار ماخذه تقني ثاني أو انسجلت نتيجته"}
	}
	return nil
}

type TechIn struct {
	Outcome     string `json:"outcome"` // just_asking · wants_install · no_answer · not_interested
	Note        string `json:"note"`
	QuoteGiven  *bool  `json:"quoteGiven"`
	QuoteAmount *int64 `json:"quoteAmount"`
}

// TechContact ٢.١ نتيجة اتصال التقني ← يروح لأبو الجودة. اللي استلمه بس (أو ما مستلم = ياخذه).
func (s *Service) TechContact(ctx context.Context, by core.Actor, id string, in TechIn) error {
	if !oneOf(in.Outcome, "just_asking", "wants_install", "no_answer", "not_interested") {
		return uerr{Msg: "اختار نتيجة الاتصال"}
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Outcome != "no_answer" && utf8.RuneCountInString(in.Note) < 5 {
		return uerr{Msg: "اكتب شنو حچيتوا (جملة وحدة على الأقل)"}
	}
	if utf8.RuneCountInString(in.Note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	if in.QuoteAmount != nil && (*in.QuoteAmount < 0 || *in.QuoteAmount > 999000000000) {
		return uerr{Msg: "مبلغ العرض رقم موجب"}
	}
	if in.QuoteGiven == nil || !*in.QuoteGiven {
		in.QuoteAmount = nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var number int
	err = tx.QueryRowContext(ctx, `UPDATE solar_inquiries SET tech_id = COALESCE(tech_id, $2), tech_claimed_at = COALESCE(tech_claimed_at, now()), tech_outcome = $3, tech_note = $4,
		tech_at = now(), quote_given = $5, quote_amount = $6
		WHERE id::text = $1 AND (tech_id IS NULL OR tech_id = $2) AND tech_outcome IS NULL AND verified_at IS NULL RETURNING number`,
		id, by.ID, in.Outcome, nz(in.Note), in.QuoteGiven, in.QuoteAmount).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return errHidden
	}
	if err != nil {
		return err
	}
	to, err := s.holders(ctx, tx, ActVerify)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("⭐ استفسار #%d: التقني سجّل اتصاله — اتصل بالزبون وتأكد", number)
	if in.Outcome == "no_answer" {
		title = fmt.Sprintf("⭐ استفسار #%d: التقني كاتب «ما رد» — اتصل بالزبون واسأله: اتصل بيك التقني؟", number)
	}
	if err := notify(ctx, tx, to, "/admin/solar-verify", title, "sol:"+id+":tech", false); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActTech, TargetType: "solar_inquiry", TargetID: id, Changes: in})); err != nil {
		return err
	}
	return tx.Commit()
}

type VerifyIn struct {
	Reached    bool   `json:"reached"`
	TechCalled string `json:"techCalled"` // yes · no · unsure
	Intent     string `json:"intent"`     // just_asking · wants_install · not_interested
	GotQuote   string `json:"gotQuote"`
	QuoteFair  string `json:"quoteFair"`
	Note       string `json:"note"`
}

// Verify ٣.١ أبو الجودة يسكّر — حتى قبل التقني. ٣.٢ المفارقة تنبّه المالك.
func (s *Service) Verify(ctx context.Context, by core.Actor, id string, in VerifyIn) error {
	if in.Reached {
		if !oneOf(in.TechCalled, "yes", "no", "unsure") || !oneOf(in.Intent, "just_asking", "wants_install", "not_interested") ||
			!oneOf(in.GotQuote, "yes", "no", "unsure") || !oneOf(in.QuoteFair, "yes", "no", "unsure") {
			return uerr{Msg: "جاوب على كل الأسئلة"}
		}
	} else {
		in.TechCalled, in.Intent, in.GotQuote, in.QuoteFair = "", "", "", ""
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var number int
	var outcome, tech sql.NullString
	err = tx.QueryRowContext(ctx, `UPDATE solar_inquiries SET verified_by = $2, verified_at = now(), q_reached = $3, q_tech_called = $4, q_intent = $5, q_got_quote = $6, q_quote_fair = $7, q_note = $8
		WHERE id::text = $1 AND verified_at IS NULL RETURNING number, tech_outcome, (SELECT display_name FROM accounts WHERE id = tech_id)`,
		id, by.ID, in.Reached, nz(in.TechCalled), nz(in.Intent), nz(in.GotQuote), nz(in.QuoteFair), nz(in.Note)).Scan(&number, &outcome, &tech)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الاستفسار مو موجود أو مسكّر"}
	}
	if err != nil {
		return err
	}
	if outcome.Valid && outcome.String != "no_answer" && in.TechCalled == "no" {
		o, err := ownerID(ctx, tx)
		if err != nil {
			return err
		}
		name := tech.String
		if name == "" {
			name = "—"
		}
		if err := notify(ctx, tx, []string{o}, "/admin/solar-verify", fmt.Sprintf("🚩 استفسار #%d: التقني %s كاتب «اتصلت» والزبون يگول ما اتصل بيه أحد", number, name), "sol:"+id+":mismatch", true); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActVerify, TargetType: "solar_inquiry", TargetID: id, Changes: in})); err != nil {
		return err
	}
	return tx.Commit()
}

// Sweep ٢.٢ المتأخر (24 ساعة بلا تقني، ومو «جاوبه» ولا «كشف») ينبلغ مرة وحدة.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `UPDATE solar_inquiries SET overdue_sent = true
		WHERE NOT overdue_sent AND tech_outcome IS NULL AND verified_at IS NULL AND answered_at IS NULL AND site_visit_at IS NULL AND created_at < $1
		RETURNING id, number`, s.now().Add(-TechSLA))
	if err != nil {
		return 0, err
	}
	type late struct {
		id     string
		number int
	}
	var list []late
	for rows.Next() {
		var l late
		if err := rows.Scan(&l.id, &l.number); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, l)
	}
	rows.Close()
	if len(list) == 0 {
		return 0, tx.Commit()
	}
	t, err := s.holders(ctx, tx, ActTech)
	if err != nil {
		return 0, err
	}
	v, err := s.holders(ctx, tx, ActVerify)
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		msg := fmt.Sprintf("⏰ استفسار طاقة شمسية #%d: فاتت 24 ساعة وما تواصل تقني", l.number)
		if err := notify(ctx, tx, t, "/admin/solar", msg, "sol:"+l.id+":late", true); err != nil {
			return 0, err
		}
		if err := notify(ctx, tx, v, "/admin/solar-verify", msg, "sol:"+l.id+":late", true); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit()
}

// ═══ القراءة ═══

type Inquiry struct {
	ID           string          `json:"id"`
	Number       int             `json:"number"`
	CustomerName string          `json:"customerName"`
	Phone        string          `json:"phone"`
	Area         *string         `json:"area"`
	Note         *string         `json:"note"`
	Intake       json.RawMessage `json:"intake"`
	EstMinKw     *float64        `json:"estMinKw"`
	EstMaxKw     *float64        `json:"estMaxKw"`
	EstTiers     json.RawMessage `json:"estTiers"`
	SiteVisitAt  *time.Time      `json:"siteVisitAt"`
	AnsweredAt   *time.Time      `json:"answeredAt"`
	CreatedBy    string          `json:"createdBy"`
	CreatedAt    time.Time       `json:"createdAt"`
	TechID       *string         `json:"techId"`
	Tech         *string         `json:"tech"`
	TechOutcome  *string         `json:"techOutcome"`
	TechNote     *string         `json:"techNote"`
	TechAt       *time.Time      `json:"techAt"`
	QuoteGiven   *bool           `json:"quoteGiven"`
	QuoteAmount  *int64          `json:"quoteAmount"`
	VerifiedBy   *string         `json:"verifiedBy"`
	VerifiedAt   *time.Time      `json:"verifiedAt"`
	QReached     *bool           `json:"qReached"`
	QTechCalled  *string         `json:"qTechCalled"`
	QIntent      *string         `json:"qIntent"`
	QGotQuote    *string         `json:"qGotQuote"`
	QQuoteFair   *string         `json:"qQuoteFair"`
	QNote        *string         `json:"qNote"`
	Stage        string          `json:"stage"` // new · tech_done · closed
	Overdue      bool            `json:"overdue"`
	Mismatch     bool            `json:"mismatch"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Inquiry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT q.id, q.number, q.customer_name, q.phone, q.area, q.note, q.intake, q.est_min_kw::float8, q.est_max_kw::float8, q.est_tiers,
		q.site_visit_at, q.answered_at, c.display_name, q.created_at, q.tech_id, t.display_name, q.tech_outcome, q.tech_note, q.tech_at, q.quote_given, q.quote_amount,
		v.display_name, q.verified_at, q.q_reached, q.q_tech_called, q.q_intent, q.q_got_quote, q.q_quote_fair, q.q_note
		FROM solar_inquiries q JOIN accounts c ON c.id = q.created_by LEFT JOIN accounts t ON t.id = q.tech_id LEFT JOIN accounts v ON v.id = q.verified_by
		WHERE `+where+` ORDER BY (q.verified_at IS NULL) DESC, q.created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	out := []Inquiry{}
	for rows.Next() {
		var x Inquiry
		if err := rows.Scan(&x.ID, &x.Number, &x.CustomerName, &x.Phone, &x.Area, &x.Note, &x.Intake, &x.EstMinKw, &x.EstMaxKw, &x.EstTiers,
			&x.SiteVisitAt, &x.AnsweredAt, &x.CreatedBy, &x.CreatedAt, &x.TechID, &x.Tech, &x.TechOutcome, &x.TechNote, &x.TechAt, &x.QuoteGiven, &x.QuoteAmount,
			&x.VerifiedBy, &x.VerifiedAt, &x.QReached, &x.QTechCalled, &x.QIntent, &x.QGotQuote, &x.QQuoteFair, &x.QNote); err != nil {
			return nil, err
		}
		switch {
		case x.VerifiedAt != nil:
			x.Stage = "closed"
		case x.TechOutcome != nil || (x.AnsweredAt != nil && x.SiteVisitAt == nil):
			x.Stage = "tech_done"
		default:
			x.Stage = "new"
			x.Overdue = x.AnsweredAt == nil && x.SiteVisitAt == nil && now.Sub(x.CreatedAt) > TechSLA
		}
		x.Mismatch = x.TechOutcome != nil && *x.TechOutcome != "no_answer" && x.QTechCalled != nil && *x.QTechCalled == "no"
		out = append(out, x)
	}
	return out, rows.Err()
}

// Mine ١.٤ المسجّل يشوف اللي سجّلها.
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Inquiry, error) {
	return s.list(ctx, `q.created_by = $1 AND q.created_at > $2::timestamptz - interval '90 days'`, by.ID, s.now())
}

// All ١.٤ التقني والجودة: الكل آخر 90 يوم (والمفتوح كله).
func (s *Service) All(ctx context.Context) ([]Inquiry, error) {
	return s.list(ctx, `(q.verified_at IS NULL OR q.created_at > $1::timestamptz - interval '90 days')`, s.now())
}
