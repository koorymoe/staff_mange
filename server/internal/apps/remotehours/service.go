// Package remotehours — ساعات العمل من البيت (قواعد الدوام ٧): عدّاد يبدي ويوقف، خطة شهرية (الساعات المطلوبة وسعر الساعة)،
// الفترة = الشهر الميلادي وتنسكر بموعد يحدده المالك. الصلاحية بمنحة مباشرة بس (مو بالمنصب).
package remotehours

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// monthOf أول يوم بالشهر (بتوقيت بغداد) لوقت t.
func monthOf(t time.Time) time.Time {
	d := clock.Day(t)
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func parseMonth(m string, now time.Time) (time.Time, error) {
	if m == "" {
		return monthOf(now), nil
	}
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return t, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return t, nil
}

type Config struct {
	CloseDay  int `json:"closeDay"`
	CloseHour int `json:"closeHour"`
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	var c Config
	err := s.DB.QueryRowContext(ctx, `SELECT close_day, close_hour FROM remote_config`).Scan(&c.CloseDay, &c.CloseHour)
	return c, err
}

// closesAt (٧.٣) لحظة سكّة شهر m: يوم CloseDay من الشهر اللي بعده الساعة CloseHour (بغداد).
func (c Config) closesAt(m time.Time) time.Time {
	n := m.AddDate(0, 1, c.CloseDay-1)
	return time.Date(n.Year(), n.Month(), n.Day(), c.CloseHour, 0, 0, 0, clock.Baghdad)
}

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	if c.CloseDay < 1 || c.CloseDay > 28 || c.CloseHour < 0 || c.CloseHour > 23 {
		return uerr{Msg: "اليوم من 1 لـ28 والساعة من 0 لـ23"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE remote_config SET close_day = $1, close_hour = $2, updated_by = $3, updated_at = now()`, c.CloseDay, c.CloseHour, by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "remote_config", TargetID: "1", Changes: c})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ العدّاد ═══

type Session struct {
	ID         string     `json:"id"`
	StartedAt  time.Time  `json:"startedAt"`
	EndedAt    *time.Time `json:"endedAt"`
	Running    bool       `json:"running"`
	Hours      float64    `json:"hours"`
	Note       *string    `json:"note"`
	EndNote    *string    `json:"endNote"`
	Voided     bool       `json:"voided"`
	VoidReason *string    `json:"voidReason,omitempty"`
}

func clean(n string, max int) (any, error) {
	n = strings.TrimSpace(n)
	if utf8.RuneCountInString(n) > max {
		return nil, uerr{Msg: "الملاحظة طويلة"}
	}
	if n == "" {
		return nil, nil
	}
	return n, nil
}

// Start يبدي العدّاد (جلسة وحدة شغالة بس).
func (s *Service) Start(ctx context.Context, by core.Actor, note string) error {
	n, err := clean(note, 300)
	if err != nil {
		return err
	}
	now := s.now()
	_, err = s.DB.ExecContext(ctx, `INSERT INTO remote_sessions (account_id, month, started_at, note) VALUES ($1, $2, $3, $4)`, by.ID, monthOf(now), now, n)
	if err != nil && strings.Contains(err.Error(), "remote_one_running") {
		return uerr{Msg: "العدّاد شغال أصلاً"}
	}
	return err
}

// Stop يوقف العدّاد. إذا فترة الجلسة انسكرت، الوقت ينحسب لحد لحظة السكّة بس (٧.٣).
func (s *Service) Stop(ctx context.Context, by core.Actor, note string) error {
	n, err := clean(note, 300)
	if err != nil {
		return err
	}
	cfg, err := s.Config(ctx)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	var started time.Time
	var month time.Time
	err = tx.QueryRowContext(ctx, `SELECT id, started_at, month FROM remote_sessions WHERE account_id = $1 AND ended_at IS NULL AND voided_at IS NULL FOR UPDATE`, by.ID).Scan(&id, &started, &month)
	if errors.Is(err, sql.ErrNoRows) {
		return uerr{Msg: "العدّاد مو شغال"}
	}
	if err != nil {
		return err
	}
	end := s.now()
	if c := cfg.closesAt(month); end.After(c) {
		end = c
		if n == nil {
			n = "انسكرت الفترة — الوقت لحد موعد السكّة"
		}
	}
	if !end.After(started) {
		end = started.Add(time.Second)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE remote_sessions SET ended_at = $2, end_note = $3 WHERE id = $1`, id, end, n); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ الشهر ═══

type Plan struct {
	RequiredHours float64 `json:"requiredHours"`
	HourlyRate    int64   `json:"hourlyRate"`
	From          string  `json:"from"`
	To            *string `json:"to"`
	Reason        string  `json:"reason,omitempty"`
}

type Summary struct {
	Worked      float64 `json:"worked"`
	Required    float64 `json:"required"`
	Remaining   float64 `json:"remaining"`
	Overtime    float64 `json:"overtime"`
	Rate        int64   `json:"rate"`
	Pay         int64   `json:"pay"`         // الساعات × السعر (دينار كامل)
	OvertimePay int64   `json:"overtimePay"` // منها: الإضافي
}

type Month struct {
	Month    string    `json:"month"`
	Plan     *Plan     `json:"plan"`
	Summary  Summary   `json:"summary"`
	Sessions []Session `json:"sessions"`
	Running  *Session  `json:"running"`
	ClosesAt time.Time `json:"closesAt"`
	Closed   bool      `json:"closed"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func (s *Service) month(ctx context.Context, accountID string, m time.Time) (Month, error) {
	cfg, err := s.Config(ctx)
	if err != nil {
		return Month{}, err
	}
	now := s.now()
	closes := cfg.closesAt(m)
	out := Month{Month: m.Format("2006-01"), Sessions: []Session{}, ClosesAt: closes, Closed: now.After(closes)}
	var p Plan
	var from time.Time
	var to sql.NullTime
	err = s.DB.QueryRowContext(ctx, `SELECT required_hours, hourly_rate, valid_from, valid_to, reason FROM remote_plans
		WHERE account_id = $1 AND valid_from <= $2 AND (valid_to IS NULL OR valid_to >= $2)`, accountID, m).Scan(&p.RequiredHours, &p.HourlyRate, &from, &to, &p.Reason)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Month{}, err
	}
	if err == nil {
		p.From = from.Format("2006-01")
		if to.Valid {
			v := to.Time.Format("2006-01")
			p.To = &v
		}
		out.Plan = &p
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, started_at, ended_at, note, end_note, voided_at IS NOT NULL, void_reason FROM remote_sessions
		WHERE account_id = $1 AND month = $2 ORDER BY started_at`, accountID, m)
	if err != nil {
		return Month{}, err
	}
	defer rows.Close()
	var worked float64
	for rows.Next() {
		var x Session
		if err := rows.Scan(&x.ID, &x.StartedAt, &x.EndedAt, &x.Note, &x.EndNote, &x.Voided, &x.VoidReason); err != nil {
			return Month{}, err
		}
		end := now
		if x.EndedAt != nil {
			end = *x.EndedAt
		} else {
			x.Running = !x.Voided
			if end.After(closes) {
				end = closes
			}
		}
		if end.After(x.StartedAt) {
			x.Hours = round2(end.Sub(x.StartedAt).Hours())
		}
		if !x.Voided {
			worked += end.Sub(x.StartedAt).Hours()
		}
		if x.Running {
			r := x
			out.Running = &r
		}
		out.Sessions = append(out.Sessions, x)
	}
	if err := rows.Err(); err != nil {
		return Month{}, err
	}
	sm := Summary{Worked: round2(worked)}
	if out.Plan != nil {
		sm.Required, sm.Rate = out.Plan.RequiredHours, out.Plan.HourlyRate
		sm.Remaining = round2(math.Max(0, sm.Required-worked))
		sm.Overtime = round2(math.Max(0, worked-sm.Required))
		// مراجعة 12-04 (٧.٦): نفس حسبة الكشف (`PayableFor`) — لحد الساعات المطلوبة؛ الإضافي ينعرض بس (ما ينصرف تلقائي)
		// مراجعة 12-04 (ثانية): نفس التقريب بالضبط (الساعات لمرتبتين قبل الضرب) — چان يطلع فرق دنانير بين الشاشة والكشف
		sm.Pay = int64(math.Round(round2(math.Min(sm.Worked, sm.Required)) * float64(sm.Rate)))
		sm.OvertimePay = int64(math.Round(sm.Overtime * float64(sm.Rate)))
	}
	out.Summary = sm
	return out, nil
}

// Mine شهره هو (الخطة وفلوسها تخصه — يشوفها).
func (s *Service) Mine(ctx context.Context, by core.Actor, month string) (Month, error) {
	m, err := parseMonth(month, s.now())
	if err != nil {
		return Month{}, err
	}
	return s.month(ctx, by.ID, m)
}

// ═══ المالك ═══

func (s *Service) staff(ctx context.Context, id string) (string, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id::text = $1 AND kind = 'staff'`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return name, err
}

func (s *Service) AccountMonth(ctx context.Context, id, month string) (Month, error) {
	if _, err := s.staff(ctx, id); err != nil {
		return Month{}, err
	}
	m, err := parseMonth(month, s.now())
	if err != nil {
		return Month{}, err
	}
	return s.month(ctx, id, m)
}

type Row struct {
	AccountID string  `json:"accountId"`
	Name      string  `json:"name"`
	HasPlan   bool    `json:"hasPlan"`
	Running   bool    `json:"running"`
	Summary   Summary `json:"summary"`
}

// Overview كل اللي عدهم خطة أو جلسات بالشهر.
func (s *Service) Overview(ctx context.Context, month string) ([]Row, error) {
	m, err := parseMonth(month, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND (
		EXISTS (SELECT 1 FROM remote_plans p WHERE p.account_id = a.id AND p.valid_from <= $1 AND (p.valid_to IS NULL OR p.valid_to >= $1))
		OR EXISTS (SELECT 1 FROM remote_sessions x WHERE x.account_id = a.id AND x.month = $1)) ORDER BY a.display_name`, m)
	if err != nil {
		return nil, err
	}
	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.AccountID, &r.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	for i := range out {
		v, err := s.month(ctx, out[i].AccountID, m)
		if err != nil {
			return nil, err
		}
		out[i].Summary, out[i].HasPlan, out[i].Running = v.Summary, v.Plan != nil, v.Running != nil
	}
	if out == nil {
		out = []Row{}
	}
	return out, nil
}

type PlanIn struct {
	RequiredHours float64 `json:"requiredHours"`
	HourlyRate    int64   `json:"hourlyRate"`
	From          string  `json:"from"` // "2026-12" — هالشهر أو بعده
	Reason        string  `json:"reason"`
}

// SetPlan خطة من شهر: اللي قبلها تتسكّر بآخر الشهر اللي قبله.
func (s *Service) SetPlan(ctx context.Context, by core.Actor, id string, in PlanIn) error {
	if _, err := s.staff(ctx, id); err != nil {
		return err
	}
	from, err := time.Parse("2006-01", in.From)
	if err != nil {
		return uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	if from.Before(monthOf(s.now())) {
		return uerr{Msg: "الخطة من هالشهر أو بعده — الأشهر اللي فاتت ما تتغير"}
	}
	if in.RequiredHours <= 0 || in.RequiredHours > 744 || math.IsNaN(in.RequiredHours) {
		return uerr{Msg: "الساعات المطلوبة من 1 لـ744 بالشهر"}
	}
	if in.HourlyRate < 0 || in.HourlyRate > 100_000_000 {
		return uerr{Msg: "سعر الساعة غلط"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) < 3 {
		return uerr{Msg: "اكتب السبب"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM accounts WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	var later bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM remote_plans WHERE account_id = $1 AND valid_from >= $2)`, id, from).Scan(&later); err != nil {
		return err
	}
	if later {
		return uerr{Msg: "اكو خطة من هالشهر أو بعده"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE remote_plans SET valid_to = $2 WHERE account_id = $1 AND (valid_to IS NULL OR valid_to >= $3)`, id, from.AddDate(0, 0, -1), from); err != nil {
		return err
	}
	var pid string
	if err := tx.QueryRowContext(ctx, `INSERT INTO remote_plans (account_id, required_hours, hourly_rate, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		id, in.RequiredHours, in.HourlyRate, from, in.Reason, by.ID).Scan(&pid); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "remote_plan", TargetID: pid,
		Changes: map[string]any{"account": id, "requiredHours": in.RequiredHours, "hourlyRate": in.HourlyRate, "from": in.From}, Reason: in.Reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// Void المالك يلغي جلسة (مثلاً نسى العدّاد شغال) — بسبب، وتبقى بالسجل وما تنحسب.
func (s *Service) Void(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإلغاء"}
	}
	cfg, err := s.Config(ctx)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// مراجعة 12-04 (ثانية): الفترة المسكّرة انصرفت بالكشف — الإلغاء بعدها يفرّق الشاشة عن الكشف (ت٤٣)؛ التصحيح بإضافة/خصم بالشهر الجاي
	var month time.Time
	if err := tx.QueryRowContext(ctx, `SELECT month FROM remote_sessions WHERE id::text = $1 FOR UPDATE`, id).Scan(&month); err == nil && s.now().After(cfg.closesAt(month)) {
		return uerr{Msg: "فترة هالجلسة انسكرت — التصحيح يصير بإضافة أو خصم بكشف الشهر الجاي"}
	}
	res, err := tx.ExecContext(ctx, `UPDATE remote_sessions SET voided_at = now(), voided_by = $2, void_reason = $3 WHERE id::text = $1 AND voided_at IS NULL`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "الجلسة مو موجودة أو ملغية"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "remote_session", TargetID: id,
		Changes: map[string]any{"voided": true}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// Export الإكسل: الملخص (الساعات والفلوس) ويوم بيوم (كل جلسة).
func (s *Service) Export(ctx context.Context, month string) ([]xlsx.Sheet, error) {
	m, err := parseMonth(month, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.Overview(ctx, month)
	if err != nil {
		return nil, err
	}
	sum := xlsx.Sheet{Name: "الملخص", Header: []string{"الموظف", "الساعات المشتغلة", "المطلوبة", "الباقي", "الإضافي", "سعر الساعة", "المستحق", "منه الإضافي"}}
	days := xlsx.Sheet{Name: "الجلسات", Header: []string{"الموظف", "التاريخ", "من", "لحد", "الساعات", "ملاحظة", "ملغية"}}
	hm := func(t *time.Time) any {
		if t == nil {
			return "شغال"
		}
		return t.In(clock.Baghdad).Format("15:04")
	}
	for _, r := range rows {
		x := r.Summary
		sum.Rows = append(sum.Rows, []any{r.Name, x.Worked, x.Required, x.Remaining, x.Overtime, x.Rate, x.Pay, x.OvertimePay})
		v, err := s.month(ctx, r.AccountID, m)
		if err != nil {
			return nil, err
		}
		for _, se := range v.Sessions {
			note := ""
			if se.Note != nil {
				note = *se.Note
			}
			if se.EndNote != nil {
				note = strings.TrimSpace(note + " " + *se.EndNote)
			}
			voided := ""
			if se.Voided {
				voided = "ملغية: " + *se.VoidReason
			}
			st := se.StartedAt
			days.Rows = append(days.Rows, []any{r.Name, clock.Format(clock.Day(st)), hm(&st), hm(se.EndedAt), se.Hours, note, voided})
		}
	}
	return []xlsx.Sheet{sum, days}, nil
}

// Payable (الرواتب ٧.٦) أجر ساعات البيت لشهر m (أول الشهر): الساعات المشتغلة (بلا الملغية) **لحد الساعات المطلوبة بالخطة** × سعر الساعة.
// بلا خطة ← صفر. closed = الفترة انسكرت (الكشف ما ينسحب قبلها).
type Payable struct {
	Hours  float64   `json:"hours"`
	Rate   int64     `json:"rate"`
	Amount int64     `json:"amount"`
	Closed bool      `json:"closed"`
	Closes time.Time `json:"closesAt"`
}

func (s *Service) PayableFor(ctx context.Context, accountID string, m time.Time) (Payable, error) {
	v, err := s.month(ctx, accountID, m)
	if err != nil {
		return Payable{}, err
	}
	p := Payable{Closed: v.Closed, Closes: v.ClosesAt}
	if v.Plan != nil {
		p.Hours = round2(math.Min(v.Summary.Worked, v.Plan.RequiredHours))
		p.Rate = v.Plan.HourlyRate
		p.Amount = int64(math.Round(p.Hours * float64(p.Rate)))
	}
	return p, nil
}

// MonthClosed هل فترة شهر m انسكرت (ولوكتها).
func (s *Service) MonthClosed(ctx context.Context, m time.Time) (bool, time.Time, error) {
	cfg, err := s.Config(ctx)
	if err != nil {
		return false, time.Time{}, err
	}
	at := cfg.closesAt(m)
	return s.now().After(at), at, nil
}
