package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func fmtH(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// ═══ ٥ قوائم الفحص ═══

var codeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

type ChecklistIn struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Target     string `json:"target"`
	Kind       string `json:"kind"`
	Items      []Item `json:"items"`
	MinPhotos  int    `json:"minPhotos"`
	MinMinutes int    `json:"minMinutes"`
	Reference  string `json:"reference"`
}

var TargetAr = map[string]string{"generator": "مولدة", "breaker": "قاطع", "panel": "لوحة"}
var CheckKindAr = map[string]string{"inspection": "إدامة وفحص", "maintenance": "صيانة"}

func checkItems(items []Item) error {
	if len(items) == 0 || len(items) > 60 {
		return uerr{Msg: "القائمة لازم بيها 1–60 بند"}
	}
	seen := map[string]bool{}
	for i := range items {
		it := &items[i]
		it.Code, it.Label, it.Method = strings.TrimSpace(it.Code), strings.TrimSpace(it.Label), strings.TrimSpace(it.Method)
		if !codeRe.MatchString(it.Code) || seen[it.Code] {
			return uerr{Msg: fmt.Sprintf("البند %d: الرمز لاتيني صغير بلا تكرار", i+1)}
		}
		seen[it.Code] = true
		if err := need(it.Label, 2, 120, fmt.Sprintf("البند %d: الاسم إجباري", i+1)); err != nil {
			return err
		}
		if err := need(it.Method, 5, 500, fmt.Sprintf("البند «%s»: طريقة الفحص إجبارية (شلون ينفحص)", it.Label)); err != nil {
			return err
		}
		switch it.Type {
		case "check", "text":
			it.Min, it.Max = nil, nil
		case "number":
			if it.Min != nil && it.Max != nil && *it.Min > *it.Max {
				return uerr{Msg: fmt.Sprintf("البند «%s»: الأقل أكبر من الأكثر", it.Label)}
			}
		default:
			return uerr{Msg: fmt.Sprintf("البند «%s»: النوع سليم/رقم/نص", it.Label)}
		}
	}
	return nil
}

// AddChecklist قائمة جديدة (القديمة ما تتعدل — تتوقف وتنضاف نسخة، حتى التقارير القديمة تبقى على بنودها).
func (s *Service) AddChecklist(ctx context.Context, by core.Actor, in ChecklistIn) (string, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if !codeRe.MatchString(in.Code) {
		return "", uerr{Msg: "رمز القائمة لاتيني صغير (مثل gen_daily_v2)"}
	}
	if err := need(in.Name, 3, 120, "اسم القائمة إجباري"); err != nil {
		return "", err
	}
	if TargetAr[in.Target] == "" || CheckKindAr[in.Kind] == "" {
		return "", uerr{Msg: "القائمة لمولدة/قاطع/لوحة، ونوعها إدامة أو صيانة"}
	}
	if in.MinPhotos < 0 || in.MinPhotos > 10 || in.MinMinutes < 0 || in.MinMinutes > 600 {
		return "", uerr{Msg: "الصور 0–10 والدقايق 0–600"}
	}
	if err := checkItems(in.Items); err != nil {
		return "", err
	}
	items, _ := json.Marshal(in.Items)
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_checklists (code, name, target, kind, items, min_photos, min_minutes, reference, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			in.Code, in.Name, in.Target, in.Kind, items, in.MinPhotos, in.MinMinutes, nz(in.Reference), by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, "power_checklist", id, in, "")
	})
	return id, err
}

func (s *Service) SetChecklistActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE power_checklists SET active = $2 WHERE id::text = $1 AND active <> $2`, id, active)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "القائمة مو موجودة"}
		}
		return record(ctx, tx, by, ActManage, "power_checklist", id, map[string]any{"active": active}, reason)
	})
}

type Checklist struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Target     string  `json:"target"`
	Kind       string  `json:"kind"`
	Items      []Item  `json:"items"`
	MinPhotos  int     `json:"minPhotos"`
	MinMinutes int     `json:"minMinutes"`
	Reference  *string `json:"reference"`
	Active     bool    `json:"active"`
	System     bool    `json:"system"`
	Plans      int     `json:"plans"`
}

func (s *Service) Checklists(ctx context.Context, id string) ([]Checklist, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.code, c.name, c.target, c.kind, c.items, c.min_photos, c.min_minutes, c.reference, c.active, c.created_by IS NULL,
		(SELECT count(*) FROM power_plans p WHERE p.checklist_id = c.id AND p.active)
		FROM power_checklists c WHERE ($1 = '' OR c.id::text = $1) ORDER BY c.active DESC, c.target, c.kind, c.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Checklist{}
	for rows.Next() {
		var v Checklist
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.Target, &v.Kind, &raw, &v.MinPhotos, &v.MinMinutes, &v.Reference, &v.Active, &v.System, &v.Plans); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &v.Items); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ═══ ٦ خطط الإدامة والصيانة ═══

var PriorityAr = map[string]string{"low": "واطية", "normal": "عادية", "high": "عالية", "urgent": "عاجلة"}

type PlanIn struct {
	Title       string `json:"title"`
	ChecklistID string `json:"checklistId"`
	TargetType  string `json:"targetType"` // generator · panel · breaker
	TargetID    string `json:"targetId"`
	EveryDays   *int   `json:"everyDays"`
	EveryHours  *int   `json:"everyHours"`
	Priority    string `json:"priority"`
	LeadDays    int    `json:"leadDays"`
	FirstDue    string `json:"firstDue"` // أول موعد (فاضي = اليوم)
}

func (s *Service) AddPlan(ctx context.Context, by core.Actor, in PlanIn) (string, error) {
	in.Title = strings.TrimSpace(in.Title)
	if err := need(in.Title, 3, 120, "عنوان الخطة إجباري"); err != nil {
		return "", err
	}
	if TargetAr[in.TargetType] == "" || in.TargetID == "" {
		return "", uerr{Msg: "الخطة على مولدة أو لوحة أو قاطع"}
	}
	if in.EveryDays == nil && in.EveryHours == nil {
		return "", uerr{Msg: "حدد كل كم يوم و/أو كل كم ساعة تشغيل"}
	}
	if in.EveryDays != nil && (*in.EveryDays < 1 || *in.EveryDays > 1095) {
		return "", uerr{Msg: "كل كم يوم: 1–1095"}
	}
	if in.EveryHours != nil && (*in.EveryHours < 10 || *in.EveryHours > 5000 || in.TargetType != "generator") {
		return "", uerr{Msg: "كل كم ساعة: 10–5000 وللمولدات بس"}
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if PriorityAr[in.Priority] == "" {
		return "", uerr{Msg: "الأولوية غلط"}
	}
	if in.LeadDays < 0 || in.LeadDays > 30 {
		return "", uerr{Msg: "التبكير 0–30 يوم"}
	}
	due := s.today()
	if in.FirstDue != "" {
		d, err := clock.ParseDay(in.FirstDue)
		if err != nil {
			return "", uerr{Msg: "أول موعد غلط"}
		}
		due = d
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var target string
		if err := tx.QueryRowContext(ctx, `SELECT target FROM power_checklists WHERE id::text = $1 AND active`, in.ChecklistID).Scan(&target); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return uerr{Msg: "قائمة الفحص مو موجودة أو متوقفة"}
			}
			return err
		}
		if target != in.TargetType {
			return uerr{Msg: "القائمة لـ" + TargetAr[target] + " مو لـ" + TargetAr[in.TargetType]}
		}
		var hours float64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT run_hours::float8 FROM power_generators WHERE id::text = $1 AND active), 0)`, in.TargetID).Scan(&hours); err != nil {
			return err
		}
		var dueOn any
		if in.EveryDays != nil {
			dueOn = due
		}
		var lastH any
		if in.EveryHours != nil {
			lastH = hours
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_plans (title, checklist_id, `+in.TargetType+`_id, every_days, every_hours, priority, lead_days, next_due_on, last_done_hours, created_by)
			SELECT $1, $2, x.id, $4, $5, $6, $7, $8, $9, $10 FROM power_`+in.TargetType+`s x WHERE x.id::text = $3 AND x.active RETURNING id`,
			in.Title, in.ChecklistID, in.TargetID, in.EveryDays, in.EveryHours, in.Priority, in.LeadDays, dueOn, lastH, by.ID).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return uerr{Msg: "الجهاز مو موجود أو متوقف"}
			}
			return err
		}
		return record(ctx, tx, by, ActManage, "power_plan", id, in, "")
	})
	return id, err
}

func (s *Service) StopPlan(ctx context.Context, by core.Actor, id, reason string) error {
	r, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE power_plans SET active = false, deactivated_at = power_now(), reason = $2 WHERE id::text = $1 AND active`, id, r)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الخطة مو موجودة"}
		}
		return record(ctx, tx, by, ActManage, "power_plan", id, map[string]any{"active": false}, r)
	})
}

type Plan struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Checklist  string   `json:"checklist"`
	Kind       string   `json:"kind"`
	TargetType string   `json:"targetType"`
	TargetID   string   `json:"targetId"`
	Target     string   `json:"target"`
	Site       string   `json:"site"`
	EveryDays  *int     `json:"everyDays"`
	EveryHours *int     `json:"everyHours"`
	Priority   string   `json:"priority"`
	LastDone   *string  `json:"lastDoneAt"`
	NextDueOn  *string  `json:"nextDueOn"`
	HoursLeft  *float64 `json:"hoursLeft"`
	Overdue    bool     `json:"overdue"`
	OpenTask   *string  `json:"openTask"`
}

func (s *Service) Plans(ctx context.Context) ([]Plan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.title, c.name, c.kind,
		CASE WHEN p.generator_id IS NOT NULL THEN 'generator' WHEN p.panel_id IS NOT NULL THEN 'panel' ELSE 'breaker' END,
		COALESCE(p.generator_id, p.panel_id, p.breaker_id),
		COALESCE(g.code || ' ' || g.name, pn.code || ' ' || pn.name, b.code || ' ' || b.label),
		COALESCE(sg.name, sp.name, sb.name),
		p.every_days, p.every_hours, p.priority, p.last_done_at, to_char(p.next_due_on, 'YYYY-MM-DD'),
		CASE WHEN p.every_hours IS NOT NULL THEN (COALESCE(p.last_done_hours, 0) + p.every_hours - g.run_hours)::float8 END,
		(SELECT t.code FROM power_tasks t WHERE t.plan_id = p.id AND t.status NOT IN ('approved','cancelled') ORDER BY t.created_at DESC LIMIT 1)
		FROM power_plans p JOIN power_checklists c ON c.id = p.checklist_id
		LEFT JOIN power_generators g ON g.id = p.generator_id LEFT JOIN power_sites sg ON sg.id = g.site_id
		LEFT JOIN power_panels pn ON pn.id = p.panel_id LEFT JOIN power_sites sp ON sp.id = pn.site_id
		LEFT JOIN power_breakers b ON b.id = p.breaker_id LEFT JOIN power_panels bp ON bp.id = b.panel_id LEFT JOIN power_sites sb ON sb.id = bp.site_id
		WHERE p.active ORDER BY p.next_due_on NULLS LAST, p.title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	today := clock.Format(s.today())
	for rows.Next() {
		var v Plan
		var last sql.NullTime
		if err := rows.Scan(&v.ID, &v.Title, &v.Checklist, &v.Kind, &v.TargetType, &v.TargetID, &v.Target, &v.Site, &v.EveryDays, &v.EveryHours, &v.Priority, &last, &v.NextDueOn, &v.HoursLeft, &v.OpenTask); err != nil {
			return nil, err
		}
		if last.Valid {
			t := last.Time.Format(time.RFC3339)
			v.LastDone = &t
		}
		v.Overdue = (v.NextDueOn != nil && *v.NextDueOn < today) || (v.HoursLeft != nil && *v.HoursLeft < 0)
		out = append(out, v)
	}
	return out, rows.Err()
}

// ═══ ١١ القراءات ═══

type ReadingIn struct {
	GeneratorID string   `json:"generatorId"`
	At          string   `json:"at"` // فاضي = هسه؛ أو وقت فات (لحد 60 يوم — دفتر ورقي)
	RunHours    float64  `json:"runHours"`
	FuelPct     *int     `json:"fuelPct"`
	LoadPct     *int     `json:"loadPct"`
	KWh         *float64 `json:"kwh"`
	Voltage     *float64 `json:"voltage"`
	Freq        *float64 `json:"freq"`
	OilBar      *float64 `json:"oilBar"`
	CoolantC    *int     `json:"coolantC"`
	BatteryV    *float64 `json:"batteryV"`
	Status      string   `json:"status"` // اختياري: يحدّث حالة المولدة
	Note        string   `json:"note"`
	TaskID      string   `json:"taskId"`
}

// readingFlags فحوصات القراءة (POWER.md ٤.٢) — تنبيه، ما تمنع.
func readingFlags(in ReadingIn) []string {
	var f []string
	if in.CoolantC != nil && *in.CoolantC > 98 {
		f = append(f, fmt.Sprintf("حرارة الماي %d°م (أكثر من 98)", *in.CoolantC))
	}
	if in.OilBar != nil && *in.OilBar < 1.5 && (in.LoadPct == nil || *in.LoadPct > 0) {
		f = append(f, fmt.Sprintf("ضغط الدهن %.1f بار (أقل من 1.5)", *in.OilBar))
	}
	if in.Freq != nil && *in.Freq > 0 && (*in.Freq < 49 || *in.Freq > 51) {
		f = append(f, fmt.Sprintf("التردد %.1f هرتز (خارج 49–51)", *in.Freq))
	}
	if in.Voltage != nil && *in.Voltage > 0 && (*in.Voltage < 207 || *in.Voltage > 253) {
		f = append(f, fmt.Sprintf("الفولتية %.0f (خارج 207–253)", *in.Voltage))
	}
	if in.BatteryV != nil && *in.BatteryV < 12.2 {
		f = append(f, fmt.Sprintf("البطارية %.1f فولت (ضعيفة)", *in.BatteryV))
	}
	if in.LoadPct != nil && *in.LoadPct > 100 {
		f = append(f, fmt.Sprintf("حمل زايد %d٪", *in.LoadPct))
	}
	if in.FuelPct != nil && *in.FuelPct < 15 {
		f = append(f, fmt.Sprintf("الوقود %d٪ (أقل من 15)", *in.FuelPct))
	}
	return f
}

func (s *Service) parseAt(at string, maxBack int) (time.Time, error) {
	if at == "" {
		return s.now(), nil
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, uerr{Msg: "الوقت غلط"}
	}
	if t.After(s.now().Add(5 * time.Minute)) {
		return time.Time{}, uerr{Msg: "الوقت بالمستقبل"}
	}
	if t.Before(s.now().AddDate(0, 0, -maxBack)) {
		return time.Time{}, uerr{Msg: fmt.Sprintf("أقدم شي %d يوم لورا", maxBack)}
	}
	return t, nil
}

func (s *Service) AddReading(ctx context.Context, by core.Actor, act core.Action, in ReadingIn) (string, []string, error) {
	at, err := s.parseAt(in.At, 60)
	if err != nil {
		return "", nil, err
	}
	if in.RunHours < 0 || in.RunHours > 500000 {
		return "", nil, uerr{Msg: "عداد الساعات بين 0 و500,000"}
	}
	if in.FuelPct != nil && (*in.FuelPct < 0 || *in.FuelPct > 100) || in.LoadPct != nil && (*in.LoadPct < 0 || *in.LoadPct > 150) {
		return "", nil, uerr{Msg: "النسب: الوقود 0–100 والحمل 0–150"}
	}
	if in.Status != "" && GenStatusAr[in.Status] == "" {
		return "", nil, uerr{Msg: "الحالة غلط"}
	}
	flags := readingFlags(in)
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var cur float64
		var site, name string
		if err := tx.QueryRowContext(ctx, `SELECT run_hours::float8, site_id, code || ' ' || name FROM power_generators WHERE id::text = $1 AND active FOR UPDATE`, in.GeneratorID).Scan(&cur, &site, &name); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "المولدة مو موجودة أو متوقفة"}
			}
			return err
		}
		// ٤.١ العداد ما يرجع: أكبر أو يساوي القراءة اللي قبلها، وأصغر أو يساوي اللي بعدها (للقراءة القديمة)
		var before, after sql.NullFloat64
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT max(run_hours)::float8 FROM power_readings WHERE generator_id::text = $1 AND voided_at IS NULL AND at <= $2),
			(SELECT min(run_hours)::float8 FROM power_readings WHERE generator_id::text = $1 AND voided_at IS NULL AND at > $2)`, in.GeneratorID, at).Scan(&before, &after); err != nil {
			return err
		}
		if before.Valid && in.RunHours < before.Float64 {
			return uerr{Msg: fmt.Sprintf("العداد ما يرجع لورا — آخر قراءة قبلها %s ساعة", fmtH(before.Float64))}
		}
		if after.Valid && in.RunHours > after.Float64 {
			return uerr{Msg: fmt.Sprintf("العداد أكبر من قراءة بعدها (%s ساعة)", fmtH(after.Float64))}
		}
		if !before.Valid && !after.Valid && in.RunHours < cur {
			return uerr{Msg: fmt.Sprintf("العداد أقل من عداد المولدة (%s ساعة)", fmtH(cur))}
		}
		if before.Valid {
			var prevAt time.Time
			if err := tx.QueryRowContext(ctx, `SELECT at FROM power_readings WHERE generator_id::text = $1 AND voided_at IS NULL AND at <= $2 ORDER BY at DESC LIMIT 1`, in.GeneratorID, at).Scan(&prevAt); err == nil {
				if hrs := at.Sub(prevAt).Hours(); in.RunHours-before.Float64 > hrs+0.5 {
					flags = append(flags, fmt.Sprintf("زادت %s ساعة تشغيل بـ%s ساعة وقت — مستحيل", fmtH(in.RunHours-before.Float64), fmtH(math.Round(hrs*10)/10)))
				}
			}
		}
		var task any
		if in.TaskID != "" {
			task = in.TaskID
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_readings (generator_id, at, run_hours, fuel_pct, load_pct, kwh, voltage, freq, oil_bar, coolant_c, battery_v, flags, note, by_id, task_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`, in.GeneratorID, at, in.RunHours, in.FuelPct, in.LoadPct, nzf(in.KWh), nzf(in.Voltage), nzf(in.Freq),
			nzf(in.OilBar), in.CoolantC, nzf(in.BatteryV), pqArray(flags), nz(in.Note), by.ID, task).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET run_hours = GREATEST(run_hours, $2) WHERE id::text = $1`, in.GeneratorID, in.RunHours); err != nil {
			return err
		}
		if in.Status != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET status = $2, status_at = power_now() WHERE id::text = $1 AND status <> $2`, in.GeneratorID, in.Status); err != nil {
				return err
			}
		}
		if len(flags) > 0 {
			if _, err := recordAI(ctx, tx, "alert", "warn", name+": "+strings.Join(flags, " · "), "generator", in.GeneratorID, by.ID,
				map[string]any{"rule": "POWER ٤.٢ حدود القراءة", "reading": id, "flags": flags}, "reading:"+id); err != nil {
				return err
			}
			to, err := s.holders(ctx, tx, ActDispatch)
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, to, "⚠️ "+name+": "+flags[0], "/admin/power?tab=generators", "power-reading:"+id, false); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, act, "power_reading", id, in, "")
	})
	return id, flags, err
}

type Reading struct {
	ID       string   `json:"id"`
	At       string   `json:"at"`
	RunHours float64  `json:"runHours"`
	FuelPct  *int     `json:"fuelPct"`
	LoadPct  *int     `json:"loadPct"`
	KWh      *float64 `json:"kwh"`
	Voltage  *float64 `json:"voltage"`
	Freq     *float64 `json:"freq"`
	OilBar   *float64 `json:"oilBar"`
	CoolantC *int     `json:"coolantC"`
	BatteryV *float64 `json:"batteryV"`
	Flags    []string `json:"flags"`
	Note     *string  `json:"note"`
	By       string   `json:"by"`
}

// ═══ ١٢ الوقود والدهن ═══

var FuelKindAr = map[string]string{"fuel": "تعبئة وقود", "oil_change": "تبديل دهن", "oil_topup": "إضافة دهن", "coolant": "ماي/مانع تجمد"}

const fuelFactor = 1.3 // ٥.٣ الاستهلاك أعلى من المصنع أو من معدل المولدة بـ30٪ = تنبيه

type FuelIn struct {
	GeneratorID string   `json:"generatorId"`
	Kind        string   `json:"kind"`
	Liters      float64  `json:"liters"`
	Cost        int64    `json:"cost"`
	SupplierID  string   `json:"supplierId"`
	ReceiptNo   string   `json:"receiptNo"`
	RunHours    *float64 `json:"runHours"`
	OnDay       string   `json:"onDay"`
	Note        string   `json:"note"`
}

func (s *Service) AddFuel(ctx context.Context, by core.Actor, act core.Action, in FuelIn) (string, string, error) {
	if FuelKindAr[in.Kind] == "" {
		return "", "", uerr{Msg: "النوع: تعبئة وقود، تبديل دهن، إضافة دهن، أو ماي"}
	}
	if in.Liters <= 0 || in.Liters > 100000 {
		return "", "", uerr{Msg: "اللترات رقم موجب"}
	}
	if in.Cost < 0 {
		return "", "", uerr{Msg: "المبلغ ما يكون سالب"}
	}
	day := s.today()
	if in.OnDay != "" {
		d, err := clock.ParseDay(in.OnDay)
		if err != nil || d.After(s.today()) || d.Before(s.today().AddDate(0, 0, -60)) {
			return "", "", uerr{Msg: "اليوم: من اليوم لحد 60 يوم لورا"}
		}
		day = d
	}
	if in.Kind == "oil_change" && in.RunHours == nil {
		return "", "", uerr{Msg: "تبديل الدهن يحتاج عداد الساعات (منه ينحسب الموعد الجاي)"}
	}
	var id, anomaly string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var rated sql.NullFloat64
		var cur float64
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT rated_lph::float8, run_hours::float8, code || ' ' || name FROM power_generators WHERE id::text = $1 AND active FOR UPDATE`, in.GeneratorID).Scan(&rated, &cur, &name); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "المولدة مو موجودة أو متوقفة"}
			}
			return err
		}
		if in.SupplierID != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_suppliers WHERE id::text = $1 AND active AND kind IN ('fuel','parts'))`, in.SupplierID).Scan(&ok); err != nil || !ok {
				if err == nil {
					err = uerr{Msg: "المورد مو موجود (لازم مورد وقود أو قطع)"}
				}
				return err
			}
		}
		// ٥.٣ الاستهلاك من تعبئة لتعبئة بالعداد: لترات هالتعبئة ÷ الساعات من التعبئة اللي قبلها
		if in.Kind == "fuel" && in.RunHours != nil {
			var prevH sql.NullFloat64
			if err := tx.QueryRowContext(ctx, `SELECT run_hours::float8 FROM power_fuel_logs WHERE generator_id::text = $1 AND kind = 'fuel' AND voided_at IS NULL AND run_hours IS NOT NULL
				AND run_hours < $2 ORDER BY run_hours DESC LIMIT 1`, in.GeneratorID, *in.RunHours).Scan(&prevH); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if prevH.Valid && *in.RunHours-prevH.Float64 >= 5 {
				lph := in.Liters / (*in.RunHours - prevH.Float64)
				var avg sql.NullFloat64
				if err := tx.QueryRowContext(ctx, `SELECT avg(lph) FROM (SELECT l.liters / NULLIF(l.run_hours - LAG(l.run_hours) OVER (ORDER BY l.run_hours), 0) AS lph
					FROM power_fuel_logs l WHERE l.generator_id::text = $1 AND l.kind = 'fuel' AND l.voided_at IS NULL AND l.run_hours IS NOT NULL) x WHERE lph > 0`, in.GeneratorID).Scan(&avg); err != nil {
					return err
				}
				switch {
				case rated.Valid && lph > rated.Float64*fuelFactor:
					anomaly = fmt.Sprintf("%.1f لتر/ساعة — أعلى من استهلاك المصنع (%.1f) بـ%.0f٪", lph, rated.Float64, (lph/rated.Float64-1)*100)
				case avg.Valid && avg.Float64 > 0 && lph > avg.Float64*fuelFactor:
					anomaly = fmt.Sprintf("%.1f لتر/ساعة — أعلى من معدل المولدة (%.1f) بـ%.0f٪", lph, avg.Float64, (lph/avg.Float64-1)*100)
				}
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_fuel_logs (generator_id, kind, liters, cost, supplier_id, receipt_no, run_hours, on_day, note, anomaly, by_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, in.GeneratorID, in.Kind, in.Liters, in.Cost, nz(in.SupplierID), nz(in.ReceiptNo), nzf(in.RunHours), day, nz(in.Note), nz(anomaly), by.ID).Scan(&id); err != nil {
			return err
		}
		if in.RunHours != nil && *in.RunHours > cur {
			if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET run_hours = $2 WHERE id::text = $1`, in.GeneratorID, *in.RunHours); err != nil {
				return err
			}
		}
		if anomaly != "" {
			if _, err := recordAI(ctx, tx, "alert", "danger", name+": استهلاك وقود غير طبيعي — "+anomaly, "fuel", id, by.ID,
				map[string]any{"rule": "POWER ٥.٣ الاستهلاك > 1.3× المصنع أو المعدل", "liters": in.Liters, "runHours": in.RunHours, "detail": anomaly, "possible": "تسريب، سرقة وقود، حمل زايد، أو بخاخات/فلتر هوا"}, "fuel:"+id); err != nil {
				return err
			}
			to, err := s.holders(ctx, tx, ActDispatch)
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, to, "⛽ "+name+": استهلاك وقود غير طبيعي", "/admin/power?tab=fuel", "power-fuel:"+id, true); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, act, "power_fuel", id, in, "")
	})
	return id, anomaly, err
}

func (s *Service) VoidLog(ctx context.Context, by core.Actor, table, id, reason string) error {
	r, err := reasonOK(reason)
	if err != nil {
		return err
	}
	t := map[string]string{"fuel": "power_fuel_logs", "reading": "power_readings"}[table]
	if t == "" {
		return httpx.NotFound{Msg: "مو موجود"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE `+t+` SET voided_at = power_now(), void_reason = $2 WHERE id::text = $1 AND voided_at IS NULL`, id, r)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "السجل مو موجود أو ملغي"}
		}
		return record(ctx, tx, by, ActDispatch, "power_"+table, id, map[string]any{"voided": true}, r)
	})
}

type FuelLog struct {
	ID          string   `json:"id"`
	GeneratorID string   `json:"generatorId"`
	Generator   string   `json:"generator"`
	Kind        string   `json:"kind"`
	KindAr      string   `json:"kindAr"`
	Liters      float64  `json:"liters"`
	Cost        int64    `json:"cost"`
	Supplier    *string  `json:"supplier"`
	ReceiptNo   *string  `json:"receiptNo"`
	RunHours    *float64 `json:"runHours"`
	OnDay       string   `json:"onDay"`
	Note        *string  `json:"note"`
	Anomaly     *string  `json:"anomaly"`
	By          string   `json:"by"`
	Voided      *string  `json:"voidReason"`
}

func (s *Service) FuelLogs(ctx context.Context, gen string, days int) ([]FuelLog, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.generator_id, g.code || ' ' || g.name, l.kind, l.liters::float8, l.cost::bigint, sp.name, l.receipt_no, l.run_hours::float8,
		to_char(l.on_day, 'YYYY-MM-DD'), l.note, l.anomaly, a.display_name, l.void_reason
		FROM power_fuel_logs l JOIN power_generators g ON g.id = l.generator_id JOIN accounts a ON a.id = l.by_id LEFT JOIN power_suppliers sp ON sp.id = l.supplier_id
		WHERE ($1 = '' OR l.generator_id::text = $1) AND l.on_day >= $2 ORDER BY l.on_day DESC, l.at DESC LIMIT 500`, gen, s.today().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FuelLog{}
	for rows.Next() {
		var v FuelLog
		if err := rows.Scan(&v.ID, &v.GeneratorID, &v.Generator, &v.Kind, &v.Liters, &v.Cost, &v.Supplier, &v.ReceiptNo, &v.RunHours, &v.OnDay, &v.Note, &v.Anomaly, &v.By, &v.Voided); err != nil {
			return nil, err
		}
		v.KindAr = FuelKindAr[v.Kind]
		out = append(out, v)
	}
	return out, rows.Err()
}

// consumption معدل الاستهلاك (لتر/ساعة) لكل مولدة من تعبئات آخر N يوم بالعداد.
func (s *Service) consumption(ctx context.Context, days int) (map[string]float64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT generator_id, sum(liters)::float8 / NULLIF(sum(dh), 0) FROM (
			SELECT generator_id, liters, run_hours - LAG(run_hours) OVER (PARTITION BY generator_id ORDER BY run_hours) AS dh, on_day
			FROM power_fuel_logs WHERE kind = 'fuel' AND voided_at IS NULL AND run_hours IS NOT NULL) x
		WHERE dh > 0 AND on_day >= $1 GROUP BY generator_id`, s.today().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var id string
		var v sql.NullFloat64
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		if v.Valid {
			out[id] = math.Round(v.Float64*10) / 10
		}
	}
	return out, rows.Err()
}

// ═══ ١٣ حركات القواطع ═══

var BreakerEventAr = map[string]string{"trip": "فصل (نزل)", "reset": "إرجاع", "off": "إطفاء", "on": "تشغيل", "lockout": "قفل LOTO", "unlock": "فك القفل", "test": "فحص", "replace": "تبديل", "faulty": "عاطل"}
var CauseAr = map[string]string{"overload": "حمل زايد", "short": "قصر (شورت)", "earth": "تسريب أرضي", "arc": "قوس/شرارة", "undervoltage": "فولتية واطية", "mechanical": "ميكانيكي", "manual": "يدوي", "unknown": "ما معروف"}

var eventState = map[string]string{"trip": "tripped", "reset": "on", "on": "on", "off": "off", "lockout": "locked", "unlock": "off", "faulty": "faulty", "replace": "on"}

type BreakerEventIn struct {
	BreakerID string   `json:"breakerId"`
	Kind      string   `json:"kind"`
	Cause     string   `json:"cause"`
	LoadA     *float64 `json:"loadA"`
	Result    string   `json:"result"`
	Note      string   `json:"note"`
	TaskID    string   `json:"taskId"`
}

const tripRepeat = 3 // ٦.٤ ثلاث فصلات بأسبوع = عطل «فصل متكرر» يفتحه الذكاء

func (s *Service) BreakerEvent(ctx context.Context, by core.Actor, act core.Action, in BreakerEventIn) (string, error) {
	if BreakerEventAr[in.Kind] == "" {
		return "", uerr{Msg: "الحركة غلط"}
	}
	if in.Cause != "" && CauseAr[in.Cause] == "" {
		return "", uerr{Msg: "السبب غلط"}
	}
	if in.Kind == "trip" && in.Cause == "" {
		in.Cause = "unknown"
	}
	if in.Kind == "test" && in.Result != "pass" && in.Result != "fail" {
		return "", uerr{Msg: "نتيجة الفحص: نجح أو فشل"}
	}
	if in.Kind != "test" {
		in.Result = ""
	}
	if in.Kind == "faulty" || in.Kind == "replace" {
		if err := need(in.Note, 3, 500, "اكتب شنو صار (ملاحظة إجبارية)"); err != nil {
			return "", err
		}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var state, label, site, panel string
		var rating float64
		if err := tx.QueryRowContext(ctx, `SELECT b.state, b.code || ' ' || b.label, p.site_id, b.panel_id, b.rating_a::float8 FROM power_breakers b JOIN power_panels p ON p.id = b.panel_id
			WHERE b.id::text = $1 AND b.active FOR UPDATE OF b`, in.BreakerID).Scan(&state, &label, &site, &panel, &rating); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "القاطع مو موجود"}
			}
			return err
		}
		// ٦.٢ القاطع المقفول (LOTO) ما يرجع يشتغل إلا بفك القفل
		if state == "locked" && (in.Kind == "on" || in.Kind == "reset") {
			return uerr{Msg: "القاطع مقفول (LOTO) — فك القفل أول"}
		}
		if (in.Kind == "reset") && state != "tripped" {
			return uerr{Msg: "الإرجاع للقاطع النازل بس"}
		}
		var task any
		if in.TaskID != "" {
			task = in.TaskID
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_breaker_events (breaker_id, kind, cause, load_a, result, note, by_id, task_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.BreakerID, in.Kind, nz(in.Cause), nzf(in.LoadA), nz(in.Result), nz(in.Note), by.ID, task).Scan(&id); err != nil {
			return err
		}
		if ns := eventState[in.Kind]; ns != "" && ns != state {
			if _, err := tx.ExecContext(ctx, `UPDATE power_breakers SET state = $2, state_at = power_now() WHERE id::text = $1`, in.BreakerID, ns); err != nil {
				return err
			}
		}
		if in.Kind == "test" {
			if _, err := tx.ExecContext(ctx, `UPDATE power_breakers SET last_test_on = $2 WHERE id::text = $1`, in.BreakerID, s.today()); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, by, act, "power_breaker_event", id, in, ""); err != nil {
			return err
		}
		// ٦.٣ تيار الحمل أكثر من أمبير القاطع = تنبيه (القاطع صغير أو الحمل زايد)
		if in.LoadA != nil && *in.LoadA > rating {
			if _, err := recordAI(ctx, tx, "alert", "warn", fmt.Sprintf("%s: الحمل %.0f أمبير أكثر من القاطع (%.0f)", label, *in.LoadA, rating), "breaker", in.BreakerID, by.ID,
				map[string]any{"rule": "POWER ٦.٣ الحمل > أمبير القاطع", "loadA": *in.LoadA, "ratingA": rating}, "brkload:"+id); err != nil {
				return err
			}
		}
		// ٦.٤ فصل متكرر: 3 بأسبوع ← عطل «فصل متكرر» (مرة لكل أسبوع)
		if in.Kind == "trip" {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM power_breaker_events WHERE breaker_id::text = $1 AND kind = 'trip' AND at > power_now() - interval '7 days'`, in.BreakerID).Scan(&n); err != nil {
				return err
			}
			cat := "nuisance_trip"
			switch in.Cause {
			case "short":
				cat = "short_circuit"
			case "earth":
				cat = "earth_fault"
			case "overload":
				cat = "overload"
			case "arc":
				cat = "arc"
			}
			if n >= tripRepeat || in.Cause == "short" || in.Cause == "earth" || in.Cause == "arc" {
				var open bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_faults WHERE breaker_id::text = $1 AND status IN ('open','in_progress'))`, in.BreakerID).Scan(&open); err != nil {
					return err
				}
				if !open {
					nature := "transient"
					desc := fmt.Sprintf("القاطع %s فصل (%s)", label, CauseAr[in.Cause])
					if n >= tripRepeat {
						nature = "intermittent"
						desc = fmt.Sprintf("القاطع %s فصل %d مرات خلال 7 أيام — آخرها: %s", label, n, CauseAr[in.Cause])
					}
					fid, err := s.openFault(ctx, tx, nil, FaultIn{SiteID: site, BreakerID: in.BreakerID, Domain: "electric", Category: cat, Nature: nature, EquipmentState: "partial", Description: desc}, "breaker")
					if err != nil {
						return err
					}
					if _, err := recordAI(ctx, tx, "fault", "danger", "فتح عطل على "+label+": "+desc, "fault", fid, "",
						map[string]any{"rule": "POWER ٦.٤ فصل متكرر (3 بأسبوع) أو قصر/تسريب أرضي/قوس", "trips7": n, "cause": in.Cause, "event": id}, "brkfault:"+id); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	return id, err
}

type BreakerEvent struct {
	ID      string   `json:"id"`
	Breaker string   `json:"breaker"`
	Panel   string   `json:"panel"`
	Kind    string   `json:"kind"`
	KindAr  string   `json:"kindAr"`
	Cause   *string  `json:"cause"`
	CauseAr string   `json:"causeAr"`
	LoadA   *float64 `json:"loadA"`
	Result  *string  `json:"result"`
	Note    *string  `json:"note"`
	By      string   `json:"by"`
	At      string   `json:"at"`
}

func (s *Service) BreakerEvents(ctx context.Context, breaker string, limit int) ([]BreakerEvent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id, b.code || ' ' || b.label, p.name, e.kind, e.cause, e.load_a::float8, e.result, e.note, a.display_name, e.at
		FROM power_breaker_events e JOIN power_breakers b ON b.id = e.breaker_id JOIN power_panels p ON p.id = b.panel_id JOIN accounts a ON a.id = e.by_id
		WHERE ($1 = '' OR e.breaker_id::text = $1) ORDER BY e.at DESC LIMIT $2`, breaker, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BreakerEvent{}
	for rows.Next() {
		var v BreakerEvent
		var at time.Time
		if err := rows.Scan(&v.ID, &v.Breaker, &v.Panel, &v.Kind, &v.Cause, &v.LoadA, &v.Result, &v.Note, &v.By, &at); err != nil {
			return nil, err
		}
		v.KindAr, v.At = BreakerEventAr[v.Kind], at.Format(time.RFC3339)
		if v.Cause != nil {
			v.CauseAr = CauseAr[*v.Cause]
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ═══ ٧ الأعطال ═══

var NatureAr = map[string]string{"permanent": "دائمي", "transient": "عابر (ديناميكي — يرجع لحاله)", "intermittent": "متقطع (يرجع يتكرر)"}
var EquipStateAr = map[string]string{"working": "شغال", "partial": "شغال جزئي", "down": "ما شغال"}
var SeverityAr = map[string]string{"minor": "بسيط", "major": "متوسط", "critical": "حرج"}
var FaultStatusAr = map[string]string{"open": "مفتوح", "in_progress": "قيد التصليح", "resolved": "انحل", "closed": "مسكّر"}

type FaultIn struct {
	SiteID         string `json:"siteId"`
	GeneratorID    string `json:"generatorId"`
	PanelID        string `json:"panelId"`
	BreakerID      string `json:"breakerId"`
	Domain         string `json:"domain"`
	Category       string `json:"category"` // رمز الفئة بقائمة settings (أو الـid)
	Nature         string `json:"nature"`
	EquipmentState string `json:"equipmentState"`
	Severity       string `json:"severity"` // فاضي = اقتراح الذكاء من الفئة والحالة
	Description    string `json:"description"`
}

// openFault الطريق الوحيد لفتح عطل (من الموظف، من التقرير، من القاطع، أو من الذكاء): by = nil يعني الذكاء.
func (s *Service) openFault(ctx context.Context, tx *sql.Tx, by *core.Actor, in FaultIn, source string) (string, error) {
	if in.Domain != "generator" && in.Domain != "electric" {
		return "", uerr{Msg: "العطل: مولدة أو كهرباء"}
	}
	if NatureAr[in.Nature] == "" {
		return "", uerr{Msg: "طبيعة العطل: دائمي، عابر، أو متقطع"}
	}
	if EquipStateAr[in.EquipmentState] == "" {
		return "", uerr{Msg: "حالة الجهاز: شغال، شغال جزئي، أو ما شغال"}
	}
	in.Description = strings.TrimSpace(in.Description)
	if err := need(in.Description, 5, 2000, "وصف العطل إجباري (5 حروف فما فوگ)"); err != nil {
		return "", err
	}
	kind := KindGenFaults
	if in.Domain == "electric" {
		kind = KindElecFaults
	}
	var catID, catCode string
	if err := tx.QueryRowContext(ctx, `SELECT id, code FROM settings_items WHERE kind = $1 AND (code = $2 OR id::text = $2) AND active`, kind, in.Category).Scan(&catID, &catCode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", uerr{Msg: "فئة العطل مو موجودة بالقائمة أو موقوفة"}
		}
		return "", err
	}
	if err := settings.Check(ctx, tx, kind, catID); err != nil {
		return "", err
	}
	if in.Severity == "" {
		in.Severity = SeverityHint(catCode)
		if in.EquipmentState == "down" {
			in.Severity = "critical"
		} else if in.EquipmentState == "working" && in.Severity == "critical" && in.Nature == "transient" {
			in.Severity = "major"
		}
	}
	if SeverityAr[in.Severity] == "" {
		return "", uerr{Msg: "الخطورة: بسيط، متوسط، أو حرج"}
	}
	// الموقع من الجهاز نفسه (ما ينكتب غلط)
	switch {
	case in.GeneratorID != "":
		if err := tx.QueryRowContext(ctx, `SELECT site_id FROM power_generators WHERE id::text = $1 AND active`, in.GeneratorID).Scan(&in.SiteID); err != nil {
			return "", notFound(err, "المولدة")
		}
	case in.PanelID != "":
		if err := tx.QueryRowContext(ctx, `SELECT site_id FROM power_panels WHERE id::text = $1 AND active`, in.PanelID).Scan(&in.SiteID); err != nil {
			return "", notFound(err, "اللوحة")
		}
	case in.BreakerID != "":
		if err := tx.QueryRowContext(ctx, `SELECT p.site_id FROM power_breakers b JOIN power_panels p ON p.id = b.panel_id WHERE b.id::text = $1 AND b.active`, in.BreakerID).Scan(&in.SiteID); err != nil {
			return "", notFound(err, "القاطع")
		}
	default:
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_sites WHERE id::text = $1 AND active)`, in.SiteID).Scan(&ok); err != nil || !ok {
			if err == nil {
				err = uerr{Msg: "حدد الجهاز أو الموقع"}
			}
			return "", err
		}
	}
	var reporter any
	if by != nil {
		reporter = by.ID
	}
	var id, code string
	if err := tx.QueryRowContext(ctx, `INSERT INTO power_faults (site_id, generator_id, panel_id, breaker_id, domain, category_id, nature, equipment_state, severity, description, source, reported_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id, code`, in.SiteID, nz(in.GeneratorID), nz(in.PanelID), nz(in.BreakerID), in.Domain, catID, in.Nature, in.EquipmentState,
		in.Severity, in.Description, source, reporter).Scan(&id, &code); err != nil {
		return "", err
	}
	// ٧.٣ المولدة «ما شغالة» = عاطلة؛ القاطع العاطل = faulty
	if in.GeneratorID != "" && in.EquipmentState == "down" {
		if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET status = 'down', status_at = power_now() WHERE id::text = $1 AND status <> 'down'`, in.GeneratorID); err != nil {
			return "", err
		}
	}
	if in.BreakerID != "" && in.EquipmentState == "down" {
		if _, err := tx.ExecContext(ctx, `UPDATE power_breakers SET state = 'faulty', state_at = power_now() WHERE id::text = $1 AND state <> 'faulty'`, in.BreakerID); err != nil {
			return "", err
		}
	}
	a := core.Actor{Kind: "system"}
	if by != nil {
		a = *by
	}
	if err := audit_(ctx, tx, a, "power_fault", id, in); err != nil {
		return "", err
	}
	// ٧.٤ كل عطل يفتح مهمة تصليح بأولوية من خطورته — والذكاء يوزّعها
	prio := map[string]string{"minor": "normal", "major": "high", "critical": "urgent"}[in.Severity]
	hours := map[string]int{"minor": 72, "major": 24, "critical": 4}[in.Severity]
	if _, err := s.insertTask(ctx, tx, nil, TaskIn{Kind: "repair", Title: "تصليح " + code + ": " + cut(in.Description, 100), FaultID: id,
		GeneratorID: in.GeneratorID, PanelID: in.PanelID, BreakerID: in.BreakerID, SiteID: in.SiteID, Priority: prio}, s.now().Add(time.Duration(hours)*time.Hour)); err != nil {
		return "", err
	}
	to, err := s.holders(ctx, tx, ActDispatch)
	if err != nil {
		return "", err
	}
	icon := map[string]string{"minor": "🔧", "major": "⚠️", "critical": "🚨"}[in.Severity]
	if err := notify(ctx, tx, to, icon+" عطل "+SeverityAr[in.Severity]+" "+code+": "+cut(in.Description, 70), "/admin/power?tab=faults", "power-fault:"+id, in.Severity == "critical"); err != nil {
		return "", err
	}
	return id, nil
}

func audit_(ctx context.Context, tx *sql.Tx, by core.Actor, ttype, id string, ch any) error {
	return record(ctx, tx, by, ActField, ttype, id, ch, "")
}

func notFound(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: what + " مو موجودة أو متوقفة"}
	}
	return err
}

// ReportFault الموظف أو المشرف يبلّغ عن عطل (ويا صور لحد 5).
func (s *Service) ReportFault(ctx context.Context, by core.Actor, in FaultIn, photos []Photo) (string, error) {
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = s.openFault(ctx, tx, &by, in, "staff"); err != nil {
			return err
		}
		for _, p := range photos {
			ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "power", Purpose: "fault_photo", Action: ActField, Name: p.Name, Body: p.Body, Kinds: files.Images, MaxBytes: 8 << 20})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO power_fault_photos (fault_id, file_id) VALUES ($1, $2)`, id, ref.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// Photo صورة مرفوعة (اسم + محتوى).
type Photo struct {
	Name     string
	Body     io.Reader
	ItemCode string
}

type ResolveIn struct {
	Status       string `json:"status"` // in_progress · resolved · closed
	RootCause    string `json:"rootCause"`
	Resolution   string `json:"resolution"`
	RepairCost   int64  `json:"repairCost"`
	ContractorID string `json:"contractorId"`
}

// ResolveFault ٧.٥: قيد التصليح ← انحل (السبب الجذري والحل والكلفة والمقاول) ← مسكّر (المشرف يتأكد).
func (s *Service) ResolveFault(ctx context.Context, by core.Actor, act core.Action, id string, in ResolveIn) error {
	if in.RepairCost < 0 {
		return uerr{Msg: "الكلفة ما تكون سالبة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status, state string
		var gen, brk sql.NullString
		var reported time.Time
		if err := tx.QueryRowContext(ctx, `SELECT status, equipment_state, generator_id, breaker_id, reported_at FROM power_faults WHERE id::text = $1 FOR UPDATE`, id).Scan(&status, &state, &gen, &brk, &reported); err != nil {
			return notFound(err, "العطل")
		}
		switch in.Status {
		case "in_progress":
			if status != "open" {
				return uerr{Msg: "العطل مو مفتوح"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET status = 'in_progress' WHERE id::text = $1`, id); err != nil {
				return err
			}
		case "resolved":
			if status != "open" && status != "in_progress" {
				return uerr{Msg: "العطل محسوم من قبل"}
			}
			if err := need(in.Resolution, 3, 2000, "شنو انسوّى؟ (الحل إجباري)"); err != nil {
				return err
			}
			if in.ContractorID != "" {
				var ok bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_suppliers WHERE id::text = $1 AND kind = 'contractor' AND active)`, in.ContractorID).Scan(&ok); err != nil || !ok {
					if err == nil {
						err = uerr{Msg: "الفني المصلّح مو موجود بالموردين (نوع مقاول)"}
					}
					return err
				}
			}
			var down any
			if state != "working" {
				down = int(s.now().Sub(reported).Minutes())
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET status = 'resolved', root_cause = $2, resolution = $3, repair_cost = $4, contractor_id = $5, resolved_by = $6, resolved_at = power_now(), downtime_min = $7
				WHERE id::text = $1`, id, nz(in.RootCause), strings.TrimSpace(in.Resolution), in.RepairCost, nz(in.ContractorID), by.ID, down); err != nil {
				return err
			}
			// المولدة ترجع «واقفة» إذا ماكو عطل ثاني يعطّلها؛ والقاطع العاطل يرجع «مطفي»
			if gen.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET status = 'standby', status_at = power_now() WHERE id = $1 AND status IN ('down','maintenance')
					AND NOT EXISTS (SELECT 1 FROM power_faults f WHERE f.generator_id = $1 AND f.status IN ('open','in_progress') AND f.equipment_state = 'down')`, gen.String); err != nil {
					return err
				}
			}
			if brk.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE power_breakers SET state = 'off', state_at = power_now() WHERE id = $1 AND state = 'faulty'`, brk.String); err != nil {
					return err
				}
			}
		case "closed":
			if act != ActDispatch {
				return httpx.NotFound{Msg: "مو موجود"}
			}
			if status != "resolved" {
				return uerr{Msg: "يتسكّر بعد ما ينحل"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET status = 'closed' WHERE id::text = $1`, id); err != nil {
				return err
			}
		default:
			return uerr{Msg: "الحالة: قيد التصليح، انحل، أو مسكّر"}
		}
		return record(ctx, tx, by, act, "power_fault", id, in, "")
	})
}

type Fault struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	Site        string   `json:"site"`
	Target      string   `json:"target"`
	GeneratorID *string  `json:"generatorId"`
	BreakerID   *string  `json:"breakerId"`
	PanelID     *string  `json:"panelId"`
	Domain      string   `json:"domain"`
	Category    string   `json:"category"`
	CategoryKey string   `json:"categoryCode"`
	Nature      string   `json:"nature"`
	NatureAr    string   `json:"natureAr"`
	State       string   `json:"equipmentState"`
	StateAr     string   `json:"equipmentStateAr"`
	Severity    string   `json:"severity"`
	SeverityAr  string   `json:"severityAr"`
	Description string   `json:"description"`
	Source      string   `json:"source"`
	Reporter    *string  `json:"reporter"`
	ReportedAt  string   `json:"reportedAt"`
	Status      string   `json:"status"`
	StatusAr    string   `json:"statusAr"`
	RootCause   *string  `json:"rootCause"`
	Resolution  *string  `json:"resolution"`
	RepairCost  int64    `json:"repairCost"`
	Contractor  *string  `json:"contractor"`
	ResolvedAt  *string  `json:"resolvedAt"`
	DowntimeMin *int     `json:"downtimeMin"`
	Photos      []string `json:"photos"`
	Task        *string  `json:"task"`
	TaskStatus  *string  `json:"taskStatus"`
	Assignee    *string  `json:"assignee"`
}

func (s *Service) Faults(ctx context.Context, open bool, reporter string) ([]Fault, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, f.code, s.name, COALESCE(g.code || ' ' || g.name, p.code || ' ' || p.name, b.code || ' ' || b.label, s.name),
		f.generator_id, f.breaker_id, f.panel_id, f.domain, c.name_ar, c.code, f.nature, f.equipment_state, f.severity, f.description, f.source, a.display_name, f.reported_at,
		f.status, f.root_cause, f.resolution, f.repair_cost::bigint, sp.name, f.resolved_at, f.downtime_min,
		COALESCE((SELECT array_agg(fp.file_id::text) FROM power_fault_photos fp WHERE fp.fault_id = f.id), '{}'),
		t.code, t.status, ta.display_name
		FROM power_faults f JOIN power_sites s ON s.id = f.site_id JOIN settings_items c ON c.id = f.category_id
		LEFT JOIN power_generators g ON g.id = f.generator_id LEFT JOIN power_panels p ON p.id = f.panel_id LEFT JOIN power_breakers b ON b.id = f.breaker_id
		LEFT JOIN accounts a ON a.id = f.reported_by LEFT JOIN power_suppliers sp ON sp.id = f.contractor_id
		LEFT JOIN LATERAL (SELECT code, status, assigned_to FROM power_tasks WHERE fault_id = f.id ORDER BY created_at DESC LIMIT 1) t ON true
		LEFT JOIN accounts ta ON ta.id = t.assigned_to
		WHERE (NOT $1 OR f.status IN ('open','in_progress')) AND ($2 = '' OR f.reported_by::text = $2)
		ORDER BY (f.status IN ('open','in_progress')) DESC, CASE f.severity WHEN 'critical' THEN 0 WHEN 'major' THEN 1 ELSE 2 END, f.reported_at DESC LIMIT 300`, open, reporter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Fault{}
	for rows.Next() {
		var v Fault
		var rep time.Time
		var res sql.NullTime
		var photos []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Site, &v.Target, &v.GeneratorID, &v.BreakerID, &v.PanelID, &v.Domain, &v.Category, &v.CategoryKey, &v.Nature, &v.State, &v.Severity, &v.Description, &v.Source, &v.Reporter, &rep,
			&v.Status, &v.RootCause, &v.Resolution, &v.RepairCost, &v.Contractor, &res, &v.DowntimeMin, &photos, &v.Task, &v.TaskStatus, &v.Assignee); err != nil {
			return nil, err
		}
		v.NatureAr, v.StateAr, v.SeverityAr, v.StatusAr, v.ReportedAt = NatureAr[v.Nature], EquipStateAr[v.State], SeverityAr[v.Severity], FaultStatusAr[v.Status], rep.Format(time.RFC3339)
		if res.Valid {
			t := res.Time.Format(time.RFC3339)
			v.ResolvedAt = &t
		}
		v.Photos = parsePgArray(string(photos))
		out = append(out, v)
	}
	return out, rows.Err()
}

// parsePgArray يقرا مصفوفة نصوص PostgreSQL ({a,"b c","d\"e"}) — ويا الاقتباس والهروب.
func parsePgArray(s string) []string {
	out := []string{}
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return out
	}
	body := []rune(s[1 : len(s)-1])
	if len(body) == 0 {
		return out
	}
	var cur []rune
	inQ, esc, quoted := false, false, false
	for _, r := range body {
		switch {
		case esc:
			cur, esc = append(cur, r), false
		case r == '\\':
			esc = true
		case r == '"':
			inQ, quoted = !inQ, true
		case r == ',' && !inQ:
			v := string(cur)
			if !quoted && v == "NULL" {
				v = ""
			}
			out, cur, quoted = append(out, v), nil, false
		default:
			cur = append(cur, r)
		}
	}
	return append(out, string(cur))
}

// FaultCategories فئات الأعطال الفعّالة (للفورم).
func (s *Service) FaultCategories(ctx context.Context) (map[string][]map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, code, name_ar FROM settings_items WHERE kind IN ($1, $2) AND active ORDER BY kind, sort_order, name_ar`, KindGenFaults, KindElecFaults)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]map[string]string{"generator": {}, "electric": {}}
	for rows.Next() {
		var k, c, n string
		if err := rows.Scan(&k, &c, &n); err != nil {
			return nil, err
		}
		d := "generator"
		if k == KindElecFaults {
			d = "electric"
		}
		out[d] = append(out[d], map[string]string{"code": c, "name": n, "severity": SeverityHint(c)})
	}
	return out, rows.Err()
}
