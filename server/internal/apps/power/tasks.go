package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ ٨ المهام ═══

var TaskKindAr = map[string]string{"inspection": "إدامة وفحص", "maintenance": "صيانة", "repair": "تصليح عطل", "reading": "قراءة عدادات", "fuel": "تعبئة وقود"}
var TaskStatusAr = map[string]string{"open": "تنتظر توزيع", "assigned": "انطت للموظف", "accepted": "استلمها", "on_site": "بالموقع", "submitted": "رفع التقرير", "approved": "انقبلت", "returned": "رجعت للتصحيح", "cancelled": "ملغية"}

type TaskIn struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	SiteID      string `json:"siteId"`
	GeneratorID string `json:"generatorId"`
	PanelID     string `json:"panelId"`
	BreakerID   string `json:"breakerId"`
	ChecklistID string `json:"checklistId"`
	FaultID     string `json:"faultId"`
	Priority    string `json:"priority"`
	DueAt       string `json:"dueAt"`
	Note        string `json:"note"`
	AssignTo    string `json:"assignTo"` // فاضي = الذكاء يوزّعها
	planID      string
	planCycle   string
}

// insertTask الطريق الوحيد لكتابة مهمة جديدة (المشرف أو الذكاء: by = nil).
func (s *Service) insertTask(ctx context.Context, tx *sql.Tx, by *core.Actor, in TaskIn, due time.Time) (string, error) {
	if TaskKindAr[in.Kind] == "" {
		return "", uerr{Msg: "نوع المهمة غلط"}
	}
	in.Title = strings.TrimSpace(in.Title)
	if err := need(in.Title, 3, 160, "عنوان المهمة إجباري"); err != nil {
		return "", err
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if PriorityAr[in.Priority] == "" {
		return "", uerr{Msg: "الأولوية غلط"}
	}
	n := 0
	for _, v := range []string{in.GeneratorID, in.PanelID, in.BreakerID} {
		if v != "" {
			n++
		}
	}
	if n > 1 {
		return "", uerr{Msg: "المهمة على جهاز واحد"}
	}
	// الموقع من الجهاز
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
	}
	if in.SiteID == "" {
		return "", uerr{Msg: "حدد الجهاز أو الموقع"}
	}
	if in.Kind == "inspection" || in.Kind == "maintenance" {
		if in.ChecklistID == "" {
			return "", uerr{Msg: "الإدامة والصيانة تحتاج قائمة فحص"}
		}
		var target string
		if err := tx.QueryRowContext(ctx, `SELECT target FROM power_checklists WHERE id::text = $1 AND active`, in.ChecklistID).Scan(&target); err != nil {
			return "", notFound(err, "قائمة الفحص")
		}
		want := map[string]string{"generator": in.GeneratorID, "panel": in.PanelID, "breaker": in.BreakerID}[target]
		if want == "" {
			return "", uerr{Msg: "القائمة لـ" + TargetAr[target] + " — اختار " + TargetAr[target]}
		}
	} else if in.ChecklistID != "" {
		in.ChecklistID = ""
	}
	if in.Kind == "reading" && in.GeneratorID == "" {
		return "", uerr{Msg: "قراءة العدادات لمولدة"}
	}
	var creator any
	if by != nil {
		creator = by.ID
	}
	var plan, cycle any
	if in.planID != "" {
		plan, cycle = in.planID, in.planCycle
	}
	var id string
	err := tx.QueryRowContext(ctx, `INSERT INTO power_tasks (kind, title, site_id, generator_id, panel_id, breaker_id, plan_id, plan_cycle, fault_id, checklist_id, priority, due_at, note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) ON CONFLICT (plan_id, plan_cycle) WHERE plan_id IS NOT NULL DO NOTHING RETURNING id`,
		in.Kind, in.Title, in.SiteID, nz(in.GeneratorID), nz(in.PanelID), nz(in.BreakerID), plan, cycle, nz(in.FaultID), nz(in.ChecklistID), in.Priority, due, nz(in.Note), creator).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil // نفس الدورة انفتحت من قبل
	}
	if err != nil {
		return "", err
	}
	a := core.Actor{Kind: "system"}
	if by != nil {
		a = *by
	}
	return id, record(ctx, tx, a, ActDispatch, "power_task", id, in, "")
}

// CreateTask المشرف يفتح مهمة؛ ويا assignTo يوزّعها بنفسه، بلاه الذكاء يوزّعها بالجولة الجاية (أو هسه).
func (s *Service) CreateTask(ctx context.Context, by core.Actor, in TaskIn) (string, error) {
	due := s.now().Add(24 * time.Hour)
	if in.DueAt != "" {
		t, err := time.Parse(time.RFC3339, in.DueAt)
		if err != nil || t.Before(s.now()) {
			return "", uerr{Msg: "الموعد لازم بالمستقبل"}
		}
		due = t
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = s.insertTask(ctx, tx, &by, in, due); err != nil {
			return err
		}
		if in.AssignTo != "" {
			return s.assign(ctx, tx, &by, id, in.AssignTo, nil)
		}
		_, err = s.dispatchOne(ctx, tx, id)
		return err
	})
	return id, err
}

// assign يعطي المهمة لموظف (المشرف أو الذكاء: by = nil ويا why).
func (s *Service) assign(ctx context.Context, tx *sql.Tx, by *core.Actor, task, to string, why map[string]any) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $3))`, to, s.today(), string(ActField)).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "الموظف لازم يحمل صلاحية «الفني الميداني»"}
	}
	var code, title, status string
	var old sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT code, title, status, assigned_to FROM power_tasks WHERE id::text = $1 FOR UPDATE`, task).Scan(&code, &title, &status, &old); err != nil {
		return notFound(err, "المهمة")
	}
	if status != "open" && status != "assigned" && status != "accepted" && status != "returned" {
		return uerr{Msg: "المهمة " + TaskStatusAr[status] + " — ما يتغير موظفها"}
	}
	if old.Valid && old.String == to {
		return nil
	}
	var byID any
	var w []byte
	if by != nil {
		byID = by.ID
	} else {
		w, _ = json.Marshal(why)
	}
	newStatus := "assigned"
	if status == "returned" {
		newStatus = "returned"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET assigned_to = $2, assigned_by = $3, assigned_at = power_now(), ai_reason = $4, status = $5, accepted_at = NULL, arrived_at = NULL, reminded_at = NULL
		WHERE id::text = $1`, task, to, byID, w, newStatus); err != nil {
		return err
	}
	a := core.Actor{Kind: "system"}
	if by != nil {
		a = *by
	}
	if err := record(ctx, tx, a, ActDispatch, "power_task", task, map[string]any{"assignedTo": map[string]any{"old": old.String, "new": to}, "why": why}, ""); err != nil {
		return err
	}
	if old.Valid {
		if err := notify(ctx, tx, []string{old.String}, "↪️ المهمة "+code+" انتقلت لموظف ثاني", "/me/power", "", false); err != nil {
			return err
		}
	}
	return notify(ctx, tx, []string{to}, "🛠️ مهمة جديدة "+code+": "+cut(title, 80), "/me/power", "", false)
}

// Assign المشرف يغيّر توزيع المهمة.
func (s *Service) Assign(ctx context.Context, by core.Actor, task, to string) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return s.assign(ctx, tx, &by, task, to, nil) })
}

// Step خطوات الموظف: accept · arrive · decline (بسبب).
func (s *Service) Step(ctx context.Context, by core.Actor, task, step string, lat, lng *float64, reason string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status, code string
		var to sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT status, assigned_to, code FROM power_tasks WHERE id::text = $1 FOR UPDATE`, task).Scan(&status, &to, &code); err != nil {
			return notFound(err, "المهمة")
		}
		if !to.Valid || to.String != by.ID {
			return httpx.NotFound{Msg: "المهمة مو إلك"}
		}
		switch step {
		case "accept":
			if status != "assigned" {
				return uerr{Msg: "المهمة " + TaskStatusAr[status]}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'accepted', accepted_at = power_now() WHERE id::text = $1`, task); err != nil {
				return err
			}
		case "arrive":
			if status != "accepted" && status != "assigned" {
				return uerr{Msg: "المهمة " + TaskStatusAr[status]}
			}
			if (lat == nil) != (lng == nil) {
				return uerr{Msg: "الموقع: خط العرض والطول سوة"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'on_site', accepted_at = COALESCE(accepted_at, power_now()), arrived_at = power_now(), arrived_lat = $2, arrived_lng = $3 WHERE id::text = $1`,
				task, nzf(lat), nzf(lng)); err != nil {
				return err
			}
		case "decline":
			r, err := reasonOK(reason)
			if err != nil {
				return err
			}
			if status != "assigned" && status != "accepted" {
				return uerr{Msg: "ما تگدر تعتذر عنها هسه"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'open', assigned_to = NULL, assigned_by = NULL, assigned_at = NULL, accepted_at = NULL, ai_reason = NULL,
				declined_by = array_append(declined_by, $2::uuid) WHERE id::text = $1`, task, by.ID); err != nil {
				return err
			}
			if _, err := recordAI(ctx, tx, "alert", "warn", "اعتذر عن المهمة "+code+": "+cut(r, 100), "task", task, by.ID, map[string]any{"rule": "POWER ٨.٤ الاعتذار يرجّع المهمة للتوزيع", "reason": r}, ""); err != nil {
				return err
			}
			if err := record(ctx, tx, by, ActField, "power_task", task, map[string]any{"step": step}, r); err != nil {
				return err
			}
			_, err = s.dispatchOne(ctx, tx, task)
			return err
		default:
			return uerr{Msg: "الخطوة غلط"}
		}
		return record(ctx, tx, by, ActField, "power_task", task, map[string]any{"step": step, "lat": lat, "lng": lng}, "")
	})
}

// CancelTask المشرف يلغي مهمة بسبب.
func (s *Service) CancelTask(ctx context.Context, by core.Actor, task, reason string) error {
	r, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'cancelled', cancel_reason = $2 WHERE id::text = $1 AND status NOT IN ('approved','cancelled','submitted')`, task, r)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المهمة محسومة أو تقريرها ينتظر — قرر على التقرير أول"}
		}
		return record(ctx, tx, by, ActDispatch, "power_task", task, map[string]any{"status": "cancelled"}, r)
	})
}

// ═══ ٩ التقرير ═══

// Answer جواب بند: سليم/مو سليم، أو رقم، أو نص — ويا ملاحظة.
type Answer struct {
	OK    *bool    `json:"ok,omitempty"`
	Value *float64 `json:"value,omitempty"`
	Text  string   `json:"text,omitempty"`
	Note  string   `json:"note,omitempty"`
}

type ReportIn struct {
	Answers    map[string]Answer `json:"answers"`
	Repair     *RepairInfo       `json:"repair"`
	RunHours   *float64          `json:"runHours"`
	Notes      string            `json:"notes"`
	Lat        *float64          `json:"lat"`
	Lng        *float64          `json:"lng"`
	RootCause  string            `json:"rootCause"`  // للتصليح
	Resolution string            `json:"resolution"` // للتصليح: شنو انسوّى
	Fixed      *bool             `json:"fixed"`      // للتصليح: انحل؟
}

// SubmitReport الموظف يرفع التقرير (بالموقع أو بعد ما يرجعونه للتصحيح) — والذكاء يقيّمه بنفس المعاملة.
func (s *Service) SubmitReport(ctx context.Context, by core.Actor, task string, in ReportIn, photos []Photo) (string, *Evaluation, error) {
	if utf8len(in.Notes) > 3000 {
		return "", nil, uerr{Msg: "الملاحظات لحد 3000 حرف"}
	}
	if len(photos) > 12 {
		return "", nil, uerr{Msg: "لحد 12 صورة"}
	}
	if (in.Lat == nil) != (in.Lng == nil) {
		return "", nil, uerr{Msg: "الموقع: خط العرض والطول سوة"}
	}
	var id string
	var ev *Evaluation
	err := s.tx(ctx, func(tx *sql.Tx) error {
		t, err := s.taskForReport(ctx, tx, task)
		if err != nil {
			return err
		}
		if !t.AssignedTo.Valid || t.AssignedTo.String != by.ID {
			return httpx.NotFound{Msg: "المهمة مو إلك"}
		}
		if t.Status != "on_site" && t.Status != "returned" && t.Status != "accepted" {
			if t.Status == "assigned" {
				return uerr{Msg: "أشّر «وصلت» أول — وقت الوصول جزء من التقرير"}
			}
			return uerr{Msg: "المهمة " + TaskStatusAr[t.Status]}
		}
		if t.Status == "accepted" {
			return uerr{Msg: "أشّر «وصلت» أول — وقت الوصول جزء من التقرير"}
		}
		// تحقق الأجوبة على بنود القائمة
		for code, a := range in.Answers {
			it, ok := t.itemByCode(code)
			if !ok {
				return uerr{Msg: "بند مو بالقائمة: " + code}
			}
			if utf8len(a.Note) > 500 || utf8len(a.Text) > 500 {
				return uerr{Msg: "ملاحظة البند «" + it.Label + "» لحد 500 حرف"}
			}
		}
		if t.Kind == "repair" && in.Fixed == nil {
			return uerr{Msg: "التصليح: انحل العطل لو لا؟"}
		}
		if t.Kind == "repair" && in.Fixed != nil && *in.Fixed {
			if err := need(in.Resolution, 3, 2000, "شنو انسوّى؟ (الحل إجباري)"); err != nil {
				return err
			}
		}
		if t.Kind == "reading" && in.RunHours == nil {
			return uerr{Msg: "قراءة العدادات تحتاج عداد الساعات"}
		}
		ev, err = s.evaluate(ctx, tx, t, in, len(photos))
		if err != nil {
			return err
		}
		store := map[string]any{}
		for k, v := range in.Answers {
			store[k] = v
		}
		if t.Kind == "repair" { // التصليح: انحل؟ والسبب والحل — ينقرون بالقبول
			store["_repair"] = map[string]any{"fixed": in.Fixed != nil && *in.Fixed, "rootCause": strings.TrimSpace(in.RootCause), "resolution": strings.TrimSpace(in.Resolution)}
		}
		ans, _ := json.Marshal(store)
		find, _ := json.Marshal(ev.Findings)
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_reports (task_id, by_id, arrived_at, answers, run_hours, notes, lat, lng, ai_score, ai_grade, ai_findings, ai_flags)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, task, by.ID, t.ArrivedAt, ans, nzf(in.RunHours), nz(in.Notes), nzf(in.Lat), nzf(in.Lng),
			ev.Score, ev.Grade, find, pqArray(ev.Flags)).Scan(&id); err != nil {
			return err
		}
		for _, p := range photos {
			ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "power", Purpose: "report_photo", Action: ActField, Name: p.Name, Body: p.Body, Kinds: files.Images, MaxBytes: 8 << 20})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO power_report_photos (report_id, file_id, item_code) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, id, ref.ID, nz(p.ItemCode)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'submitted', submitted_at = power_now() WHERE id::text = $1`, task); err != nil {
			return err
		}
		if err := record(ctx, tx, by, ActField, "power_report", id, map[string]any{"task": t.Code, "aiScore": ev.Score, "flags": ev.Flags}, ""); err != nil {
			return err
		}
		if err := s.afterReport(ctx, tx, by, t, id, in, ev); err != nil {
			return err
		}
		return nil
	})
	return id, ev, err
}

func utf8len(s string) int { return len([]rune(s)) }

type taskRow struct {
	ID, Code, Kind, Status, Title, SiteID string
	GeneratorID, PanelID, BreakerID       sql.NullString
	FaultID, PlanID, ChecklistID          sql.NullString
	AssignedTo                            sql.NullString
	ArrivedAt, AssignedAt                 sql.NullTime
	DueAt                                 time.Time
	Items                                 []Item
	MinPhotos, MinMinutes                 int
	Checklist                             string
}

func (t *taskRow) itemByCode(c string) (Item, bool) {
	for _, it := range t.Items {
		if it.Code == c {
			return it, true
		}
	}
	return Item{}, false
}

func (s *Service) taskForReport(ctx context.Context, tx *sql.Tx, id string) (*taskRow, error) {
	var t taskRow
	var items []byte
	var minP, minM sql.NullInt64
	var cname sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT t.id, t.code, t.kind, t.status, t.title, t.site_id, t.generator_id, t.panel_id, t.breaker_id, t.fault_id, t.plan_id, t.checklist_id,
		t.assigned_to, t.arrived_at, t.assigned_at, t.due_at, c.items, c.min_photos, c.min_minutes, c.name
		FROM power_tasks t LEFT JOIN power_checklists c ON c.id = t.checklist_id WHERE t.id::text = $1 FOR UPDATE OF t`, id).Scan(&t.ID, &t.Code, &t.Kind, &t.Status, &t.Title, &t.SiteID,
		&t.GeneratorID, &t.PanelID, &t.BreakerID, &t.FaultID, &t.PlanID, &t.ChecklistID, &t.AssignedTo, &t.ArrivedAt, &t.AssignedAt, &t.DueAt, &items, &minP, &minM, &cname); err != nil {
		return nil, notFound(err, "المهمة")
	}
	if len(items) > 0 {
		if err := json.Unmarshal(items, &t.Items); err != nil {
			return nil, err
		}
	}
	t.MinPhotos, t.MinMinutes, t.Checklist = int(minP.Int64), int(minM.Int64), cname.String
	if t.Kind == "repair" || t.Kind == "fuel" || t.Kind == "reading" {
		t.MinPhotos, t.MinMinutes = 1, 5
		if t.Kind == "repair" {
			t.MinPhotos, t.MinMinutes = 2, 15
		}
	}
	return &t, nil
}

// afterReport اللي يصير تلقائي بعد التقرير (POWER.md ٩.٤): القراءة، تبديل الدهن، عطل للبند الحرج، وحالة العطل.
func (s *Service) afterReport(ctx context.Context, tx *sql.Tx, by core.Actor, t *taskRow, report string, in ReportIn, ev *Evaluation) error {
	// ١) عداد الساعات والقراءات من التقرير ← قراءة تشغيل
	if t.GeneratorID.Valid && in.RunHours != nil {
		var cur float64
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT run_hours::float8, code || ' ' || name FROM power_generators WHERE id = $1 FOR UPDATE`, t.GeneratorID.String).Scan(&cur, &name); err != nil {
			return err
		}
		if *in.RunHours >= cur {
			val := func(c string) *float64 {
				if a, ok := in.Answers[c]; ok && a.Value != nil {
					return a.Value
				}
				return nil
			}
			ip := func(p *float64) *int {
				if p == nil {
					return nil
				}
				v := int(*p)
				return &v
			}
			r := ReadingIn{RunHours: *in.RunHours, FuelPct: ip(val("fuel_level")), LoadPct: ip(val("load_pct")), Voltage: val("voltage"), Freq: val("freq"), OilBar: val("oil_pressure"), CoolantC: ip(val("coolant_temp")), BatteryV: val("battery_v")}
			flags := readingFlags(r)
			if _, err := tx.ExecContext(ctx, `INSERT INTO power_readings (generator_id, run_hours, fuel_pct, load_pct, voltage, freq, oil_bar, coolant_c, battery_v, flags, note, by_id, task_id)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, t.GeneratorID.String, r.RunHours, r.FuelPct, r.LoadPct, nzf(r.Voltage), nzf(r.Freq), nzf(r.OilBar), r.CoolantC, nzf(r.BatteryV),
				pqArray(flags), "من تقرير "+t.Code, by.ID, t.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_generators SET run_hours = $2 WHERE id = $1`, t.GeneratorID.String, *in.RunHours); err != nil {
				return err
			}
		}
		// ٢) صيانة بيها «تبديل الدهن» سليم ← سجل تبديل دهن (منه موعد الجاي)
		if a, ok := in.Answers["oil_change"]; ok && a.OK != nil && *a.OK {
			liters := 0.0
			if v, ok := in.Answers["oil_liters"]; ok && v.Value != nil && *v.Value > 0 {
				liters = *v.Value
			} else if err := tx.QueryRowContext(ctx, `SELECT COALESCE(oil_l::float8, 0) FROM power_generators WHERE id = $1`, t.GeneratorID.String).Scan(&liters); err != nil {
				return err
			}
			if liters > 0 {
				if _, err := tx.ExecContext(ctx, `INSERT INTO power_fuel_logs (generator_id, kind, liters, cost, run_hours, on_day, note, by_id) VALUES ($1, 'oil_change', $2, 0, $3, $4, $5, $6)`,
					t.GeneratorID.String, liters, *in.RunHours, s.today(), "من تقرير "+t.Code+" — الكلفة بطلب التوريد", by.ID); err != nil {
					return err
				}
			}
		}
	}
	// ٣) بند حرج مو سليم ← عطل يفتحه الذكاء (مرة لكل تقرير وبند)
	if t.Kind == "inspection" || t.Kind == "maintenance" {
		for _, it := range t.Items {
			if !it.Critical {
				continue
			}
			a, ok := in.Answers[it.Code]
			bad := ok && ((it.Type == "check" && a.OK != nil && !*a.OK) || (it.Type == "number" && a.Value != nil && outOfRange(it, *a.Value)))
			if !bad {
				continue
			}
			domain, cat := "generator", criticalCategory(it.Code, true)
			if !t.GeneratorID.Valid {
				domain, cat = "electric", criticalCategory(it.Code, false)
			}
			desc := "بالفحص " + t.Code + ": «" + it.Label + "» مو سليم"
			if a.Value != nil {
				desc += fmt.Sprintf(" (%s %s)", fmtH(*a.Value), it.Unit)
			}
			if a.Note != "" {
				desc += " — " + a.Note
			}
			fid, err := s.openFault(ctx, tx, nil, FaultIn{SiteID: t.SiteID, GeneratorID: t.GeneratorID.String, PanelID: t.PanelID.String, BreakerID: t.BreakerID.String,
				Domain: domain, Category: cat, Nature: "permanent", EquipmentState: "partial", Description: desc}, "report")
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET report_id = $2 WHERE id = $1`, fid, report); err != nil {
				return err
			}
			if _, err := recordAI(ctx, tx, "fault", "danger", "بند حرج فشل بـ"+t.Code+": "+it.Label+" ← فتحت عطل وتصليح", "fault", fid, by.ID,
				map[string]any{"rule": "POWER ٩.٤ البند الحرج اللي يفشل يفتح عطل", "item": it.Code, "answer": a}, "crit:"+report+":"+it.Code); err != nil {
				return err
			}
		}
	}
	// ٤) التصليح: العطل «قيد التصليح»
	if t.Kind == "repair" && t.FaultID.Valid {
		if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET status = 'in_progress' WHERE id = $1 AND status = 'open'`, t.FaultID.String); err != nil {
			return err
		}
	}
	// ٥) المشرف يتبلّغ — والتقرير الضعيف مهم
	to, err := s.holders(ctx, tx, ActDispatch)
	if err != nil {
		return err
	}
	icon := map[string]string{"excellent": "🟢", "good": "🟢", "fair": "🟡", "poor": "🔴"}[ev.Grade]
	return notify(ctx, tx, to, fmt.Sprintf("%s تقرير %s — تقييم الذكاء %d/100", icon, t.Code, ev.Score), "/admin/power?tab=reports", "power-report:"+report, ev.Grade == "poor")
}

// criticalCategory فئة العطل حسب البند الحرج اللي فشل.
func criticalCategory(item string, gen bool) string {
	if gen {
		switch item {
		case "oil_pressure", "oil_level", "oil_change", "oil_filter":
			return "low_oil_pressure"
		case "coolant_temp":
			return "overheat"
		case "leaks":
			return "leak"
		case "freq":
			return "frequency"
		case "ats_transfer", "ats_mode":
			return "ats"
		case "fuel_water":
			return "fuel_system"
		case "panel_alarms", "shutdowns_armed", "safety_shutdowns":
			return "controller"
		case "loadbank_100", "test_run":
			return "stops"
		case "thermal_scan":
			return "avr_voltage"
		}
		return "other_gen"
	}
	switch item {
	case "insulation":
		return "insulation"
	case "heat_marks", "thermal":
		return "loose_connection"
	case "trip_test":
		return "mechanical"
	case "earth_continuity", "neutral_earth":
		return "neutral"
	case "loto", "cleanliness":
		return "other_elec"
	}
	return "other_elec"
}

func outOfRange(it Item, v float64) bool {
	return (it.Min != nil && v < *it.Min) || (it.Max != nil && v > *it.Max)
}

type ReviewIn struct {
	Decision   string `json:"decision"` // approved · returned
	Note       string `json:"note"`
	FinalScore *int   `json:"finalScore"` // فاضي = تقييم الذكاء
}

// Review المشرف يقبل التقرير أو يرجّعه بسبب (POWER.md ٩.٥).
func (s *Service) Review(ctx context.Context, by core.Actor, report string, in ReviewIn) error {
	if in.Decision != "approved" && in.Decision != "returned" {
		return uerr{Msg: "القرار: قبول أو إرجاع"}
	}
	if in.Decision == "returned" {
		if _, err := reasonOK(in.Note); err != nil {
			return uerr{Msg: "سبب الإرجاع إجباري — الموظف يشوفه"}
		}
	}
	if in.FinalScore != nil && (*in.FinalScore < 0 || *in.FinalScore > 100) {
		return uerr{Msg: "الدرجة 0–100"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var task, byID, code, title string
		var dec sql.NullString
		var ai int
		var runH sql.NullFloat64
		var rootCause, resolution sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT r.task_id, r.by_id, r.decision, r.ai_score, r.run_hours::float8, t.code, t.title FROM power_reports r JOIN power_tasks t ON t.id = r.task_id WHERE r.id::text = $1 FOR UPDATE OF r`,
			report).Scan(&task, &byID, &dec, &ai, &runH, &code, &title); err != nil {
			return notFound(err, "التقرير")
		}
		if dec.Valid {
			return uerr{Msg: "التقرير محسوم من قبل"}
		}
		if byID == by.ID {
			return uerr{Msg: "ما تقرر على تقريرك"}
		}
		final := ai
		if in.FinalScore != nil {
			final = *in.FinalScore
		}
		if _, err := tx.ExecContext(ctx, `UPDATE power_reports SET decision = $2, decided_by = $3, decided_at = power_now(), decision_note = $4, final_score = $5 WHERE id::text = $1`,
			report, in.Decision, by.ID, nz(in.Note), final); err != nil {
			return err
		}
		t, err := s.taskForReport(ctx, tx, task)
		if err != nil {
			return err
		}
		if in.Decision == "returned" {
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'returned', reviewed_by = $2, reviewed_at = power_now(), review_note = $3 WHERE id = $1`, task, by.ID, in.Note); err != nil {
				return err
			}
			if err := notify(ctx, tx, []string{byID}, "↩️ تقرير "+code+" رجع للتصحيح: "+cut(in.Note, 80), "/me/power", "", true); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE power_tasks SET status = 'approved', reviewed_by = $2, reviewed_at = power_now(), review_note = $3 WHERE id = $1`, task, by.ID, nz(in.Note)); err != nil {
				return err
			}
			// الخطة: آخر مرة انسوّت والموعد الجاي
			if t.PlanID.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE power_plans SET last_done_at = power_now(),
					last_done_hours = CASE WHEN every_hours IS NOT NULL THEN COALESCE($2, (SELECT run_hours FROM power_generators g WHERE g.id = generator_id)) END
					WHERE id = $1`, t.PlanID.String, nullF(runH)); err != nil {
					return err
				}
			}
			// التصليح المقبول ويا «انحل» = العطل ينحل بحل التقرير
			if t.Kind == "repair" && t.FaultID.Valid {
				var fixed bool
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE((r.answers->'_repair'->>'fixed')::boolean, false), r.answers->'_repair'->>'rootCause', r.answers->'_repair'->>'resolution'
					FROM power_reports r WHERE r.id::text = $1`, report).Scan(&fixed, &rootCause, &resolution); err != nil {
					return err
				}
				if fixed {
					if err := s.resolveFromReport(ctx, tx, by, t.FaultID.String, rootCause.String, resolution.String); err != nil {
						return err
					}
				}
			}
			if err := notify(ctx, tx, []string{byID}, fmt.Sprintf("✅ تقرير %s انقبل — الدرجة %d", code, final), "/me/power", "", false); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActDispatch, "power_report", report, in, in.Note)
	})
}

func nullF(v sql.NullFloat64) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}

func (s *Service) resolveFromReport(ctx context.Context, tx *sql.Tx, by core.Actor, fault, root, resolution string) error {
	var state string
	var reported time.Time
	var gen, brk sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT equipment_state, reported_at, generator_id, breaker_id FROM power_faults WHERE id = $1 AND status IN ('open','in_progress') FOR UPDATE`, fault).Scan(&state, &reported, &gen, &brk); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var down any
	if state != "working" {
		down = int(s.now().Sub(reported).Minutes())
	}
	if strings.TrimSpace(resolution) == "" {
		resolution = "انحل بالتصليح (من التقرير)"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE power_faults SET status = 'resolved', root_cause = $2, resolution = $3, resolved_by = $4, resolved_at = power_now(), downtime_min = $5 WHERE id = $1`,
		fault, nz(root), resolution, by.ID, down); err != nil {
		return err
	}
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
	return record(ctx, tx, by, ActDispatch, "power_fault", fault, map[string]any{"status": "resolved", "from": "report"}, "")
}

// ═══ القوائم ═══

type Task struct {
	ID          string          `json:"id"`
	Code        string          `json:"code"`
	Kind        string          `json:"kind"`
	KindAr      string          `json:"kindAr"`
	Title       string          `json:"title"`
	Site        string          `json:"site"`
	SiteLat     *float64        `json:"siteLat"`
	SiteLng     *float64        `json:"siteLng"`
	Target      *string         `json:"target"`
	GeneratorID *string         `json:"generatorId"`
	PanelID     *string         `json:"panelId"`
	BreakerID   *string         `json:"breakerId"`
	Checklist   *string         `json:"checklist"`
	ChecklistID *string         `json:"checklistId"`
	FaultCode   *string         `json:"faultCode"`
	Priority    string          `json:"priority"`
	PriorityAr  string          `json:"priorityAr"`
	DueAt       string          `json:"dueAt"`
	Overdue     bool            `json:"overdue"`
	Status      string          `json:"status"`
	StatusAr    string          `json:"statusAr"`
	AssigneeID  *string         `json:"assigneeId"`
	Assignee    *string         `json:"assignee"`
	ByAI        bool            `json:"byAi"`
	AIReason    json.RawMessage `json:"aiReason"`
	AssignedAt  *string         `json:"assignedAt"`
	AcceptedAt  *string         `json:"acceptedAt"`
	ArrivedAt   *string         `json:"arrivedAt"`
	SubmittedAt *string         `json:"submittedAt"`
	ReviewNote  *string         `json:"reviewNote"`
	Note        *string         `json:"note"`
	CreatedByAI bool            `json:"createdByAi"`
	CreatedAt   string          `json:"createdAt"`
	AIScore     *int            `json:"aiScore"`
	ReportID    *string         `json:"reportId"`
}

type TaskFilter struct {
	Status   string // open · active · review · done · all
	Assignee string
	Mine     bool
}

func ts(t sql.NullTime) *string {
	if !t.Valid {
		return nil
	}
	v := t.Time.Format(time.RFC3339)
	return &v
}

func (s *Service) Tasks(ctx context.Context, f TaskFilter) ([]Task, error) {
	cond := "true"
	switch f.Status {
	case "open":
		cond = "t.status = 'open'"
	case "active":
		cond = "t.status IN ('open','assigned','accepted','on_site','returned')"
	case "review":
		cond = "t.status = 'submitted'"
	case "done":
		cond = "t.status IN ('approved','cancelled')"
	}
	limit := 400
	if f.Mine {
		cond = "(t.status NOT IN ('approved','cancelled') OR t.reviewed_at > power_now() - interval '14 days')"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.code, t.kind, t.title, s.name, s.lat::float8, s.lng::float8,
		COALESCE(g.code || ' ' || g.name, p.code || ' ' || p.name, b.code || ' ' || b.label), t.generator_id, t.panel_id, t.breaker_id, c.name, t.checklist_id, fl.code,
		t.priority, t.due_at, t.status, t.assigned_to, a.display_name, t.assigned_to IS NOT NULL AND t.assigned_by IS NULL, t.ai_reason,
		t.assigned_at, t.accepted_at, t.arrived_at, t.submitted_at, t.review_note, t.note, t.created_by IS NULL, t.created_at, r.ai_score, r.id
		FROM power_tasks t JOIN power_sites s ON s.id = t.site_id
		LEFT JOIN power_generators g ON g.id = t.generator_id LEFT JOIN power_panels p ON p.id = t.panel_id LEFT JOIN power_breakers b ON b.id = t.breaker_id
		LEFT JOIN power_checklists c ON c.id = t.checklist_id LEFT JOIN power_faults fl ON fl.id = t.fault_id LEFT JOIN accounts a ON a.id = t.assigned_to
		LEFT JOIN LATERAL (SELECT id, ai_score FROM power_reports WHERE task_id = t.id ORDER BY submitted_at DESC LIMIT 1) r ON true
		WHERE `+cond+` AND ($1 = '' OR t.assigned_to::text = $1)
		ORDER BY CASE t.status WHEN 'submitted' THEN 0 WHEN 'returned' THEN 1 WHEN 'on_site' THEN 2 WHEN 'accepted' THEN 3 WHEN 'assigned' THEN 4 WHEN 'open' THEN 5 ELSE 9 END,
		CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, t.due_at LIMIT $2`, f.Assignee, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	now := s.now()
	for rows.Next() {
		var v Task
		var due, created time.Time
		var asg, acc, arr, sub sql.NullTime
		var why []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Kind, &v.Title, &v.Site, &v.SiteLat, &v.SiteLng, &v.Target, &v.GeneratorID, &v.PanelID, &v.BreakerID, &v.Checklist, &v.ChecklistID, &v.FaultCode,
			&v.Priority, &due, &v.Status, &v.AssigneeID, &v.Assignee, &v.ByAI, &why, &asg, &acc, &arr, &sub, &v.ReviewNote, &v.Note, &v.CreatedByAI, &created, &v.AIScore, &v.ReportID); err != nil {
			return nil, err
		}
		v.KindAr, v.PriorityAr, v.StatusAr = TaskKindAr[v.Kind], PriorityAr[v.Priority], TaskStatusAr[v.Status]
		v.DueAt, v.CreatedAt = due.Format(time.RFC3339), created.Format(time.RFC3339)
		v.AssignedAt, v.AcceptedAt, v.ArrivedAt, v.SubmittedAt = ts(asg), ts(acc), ts(arr), ts(sub)
		v.Overdue = due.Before(now) && v.Status != "approved" && v.Status != "cancelled" && v.Status != "submitted"
		if len(why) > 0 {
			v.AIReason = why
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type Report struct {
	ID         string            `json:"id"`
	TaskID     string            `json:"taskId"`
	TaskCode   string            `json:"taskCode"`
	TaskTitle  string            `json:"taskTitle"`
	Kind       string            `json:"kind"`
	Checklist  *string           `json:"checklist"`
	Items      []Item            `json:"items"`
	By         string            `json:"by"`
	ByID       string            `json:"byId"`
	ArrivedAt  *string           `json:"arrivedAt"`
	Submitted  string            `json:"submittedAt"`
	Minutes    *int              `json:"minutesOnSite"`
	Answers    map[string]Answer `json:"answers"`
	Repair     *RepairInfo       `json:"repair"`
	RunHours   *float64          `json:"runHours"`
	Notes      *string           `json:"notes"`
	Lat        *float64          `json:"lat"`
	Lng        *float64          `json:"lng"`
	AIScore    int               `json:"aiScore"`
	AIGrade    string            `json:"aiGrade"`
	Findings   []Finding         `json:"findings"`
	Flags      []string          `json:"flags"`
	Decision   *string           `json:"decision"`
	DecidedBy  *string           `json:"decidedBy"`
	DecisionNt *string           `json:"decisionNote"`
	FinalScore *int              `json:"finalScore"`
	Photos     []ReportPhoto     `json:"photos"`
}

type RepairInfo struct {
	Fixed      bool   `json:"fixed"`
	RootCause  string `json:"rootCause"`
	Resolution string `json:"resolution"`
}

type ReportPhoto struct {
	FileID   string  `json:"fileId"`
	ItemCode *string `json:"itemCode"`
}

// Reports التقارير (للمشرف: كلها أو اللي تنتظر؛ للموظف: مالته) — id = تقرير واحد.
func (s *Service) Reports(ctx context.Context, pending bool, by, task, id string, limit int) ([]Report, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.task_id, t.code, t.title, t.kind, c.name, c.items, a.display_name, r.by_id, r.arrived_at, r.submitted_at, r.answers, r.run_hours::float8, r.notes,
		r.lat::float8, r.lng::float8, r.ai_score, r.ai_grade, r.ai_findings, r.ai_flags, r.decision, d.display_name, r.decision_note, r.final_score,
		COALESCE((SELECT json_agg(json_build_object('fileId', p.file_id, 'itemCode', p.item_code)) FROM power_report_photos p WHERE p.report_id = r.id), '[]')
		FROM power_reports r JOIN power_tasks t ON t.id = r.task_id JOIN accounts a ON a.id = r.by_id LEFT JOIN accounts d ON d.id = r.decided_by
		LEFT JOIN power_checklists c ON c.id = t.checklist_id
		WHERE (NOT $1 OR r.decision IS NULL) AND ($2 = '' OR r.by_id::text = $2) AND ($3 = '' OR r.task_id::text = $3) AND ($4 = '' OR r.id::text = $4)
		ORDER BY (r.decision IS NULL) DESC, r.submitted_at DESC LIMIT $5`, pending, by, task, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var v Report
		var arr sql.NullTime
		var sub time.Time
		var items, ans, find, photos []byte
		var flags string
		if err := rows.Scan(&v.ID, &v.TaskID, &v.TaskCode, &v.TaskTitle, &v.Kind, &v.Checklist, &items, &v.By, &v.ByID, &arr, &sub, &ans, &v.RunHours, &v.Notes, &v.Lat, &v.Lng,
			&v.AIScore, &v.AIGrade, &find, &flags, &v.Decision, &v.DecidedBy, &v.DecisionNt, &v.FinalScore, &photos); err != nil {
			return nil, err
		}
		v.ArrivedAt, v.Submitted = ts(arr), sub.Format(time.RFC3339)
		if arr.Valid {
			m := int(sub.Sub(arr.Time).Minutes())
			v.Minutes = &m
		}
		v.Items = []Item{}
		if len(items) > 0 {
			_ = json.Unmarshal(items, &v.Items)
		}
		var raw map[string]json.RawMessage
		_ = json.Unmarshal(ans, &raw)
		v.Answers = map[string]Answer{}
		for k, b := range raw {
			if k == "_repair" {
				var ri RepairInfo
				if json.Unmarshal(b, &ri) == nil {
					v.Repair = &ri
				}
				continue
			}
			var a Answer
			if json.Unmarshal(b, &a) == nil {
				v.Answers[k] = a
			}
		}
		_ = json.Unmarshal(find, &v.Findings)
		_ = json.Unmarshal(photos, &v.Photos)
		v.Flags = parsePgArray(flags)
		for i := range v.Flags {
			v.Flags[i] = strings.Trim(v.Flags[i], `"`)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// PhotoAllowed الصورة تابعة لتقرير أو عطل يشوفه الطالب (الموظف: مالته بس).
func (s *Service) PhotoAllowed(ctx context.Context, file, owner string) (bool, error) {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_report_photos p JOIN power_reports r ON r.id = p.report_id WHERE p.file_id::text = $1 AND ($2 = '' OR r.by_id::text = $2))
		OR EXISTS (SELECT 1 FROM power_fault_photos p JOIN power_faults f ON f.id = p.fault_id WHERE p.file_id::text = $1 AND ($2 = '' OR f.reported_by::text = $2))`, file, owner).Scan(&ok)
	return ok, err
}

// ═══ «مهامي» ═══

type MyTaskDetail struct {
	Task      Task       `json:"task"`
	Checklist *Checklist `json:"checklist"`
	Reports   []Report   `json:"reports"`
	Fault     *Fault     `json:"fault"`
	LastHours *float64   `json:"lastRunHours"`
}

func (s *Service) ownsTask(ctx context.Context, account, task string) error {
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM power_tasks WHERE id::text = $1 AND assigned_to::text = $2 AND status IN ('accepted','on_site','returned','submitted'))`, task, account).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "المهمة مو إلك أو مو مفتوحة"}
	}
	return nil
}

func (s *Service) MyTask(ctx context.Context, account, id string) (*MyTaskDetail, error) {
	ts, err := s.Tasks(ctx, TaskFilter{Assignee: account, Status: "all"})
	if err != nil {
		return nil, err
	}
	d := &MyTaskDetail{}
	found := false
	for _, t := range ts {
		if t.ID == id {
			d.Task, found = t, true
		}
	}
	if !found {
		return nil, httpx.NotFound{Msg: "المهمة مو إلك"}
	}
	if d.Task.ChecklistID != nil {
		cl, err := s.Checklists(ctx, *d.Task.ChecklistID)
		if err != nil {
			return nil, err
		}
		if len(cl) == 1 {
			d.Checklist = &cl[0]
		}
	}
	if d.Reports, err = s.Reports(ctx, false, account, id, "", 20); err != nil {
		return nil, err
	}
	if d.Task.FaultCode != nil {
		fs, err := s.Faults(ctx, false, "")
		if err != nil {
			return nil, err
		}
		for i := range fs {
			if fs[i].Code == *d.Task.FaultCode {
				d.Fault = &fs[i]
			}
		}
	}
	if d.Task.GeneratorID != nil {
		var h float64
		if err := s.DB.QueryRowContext(ctx, `SELECT run_hours::float8 FROM power_generators WHERE id::text = $1`, *d.Task.GeneratorID).Scan(&h); err == nil {
			d.LastHours = &h
		}
	}
	return d, nil
}

// MyScore بطاقة الموظف نفسه (نفس أرقام «مراقبة الكادر») وآخر تقاريره.
func (s *Service) MyScore(ctx context.Context, account string) (map[string]any, error) {
	board, err := s.StaffBoard(ctx)
	if err != nil {
		return nil, err
	}
	var me any
	for _, c := range board {
		if c.ID == account {
			me = c
		}
	}
	reps, err := s.Reports(ctx, false, account, "", "", 15)
	if err != nil {
		return nil, err
	}
	return map[string]any{"card": me, "reports": reps}, nil
}
