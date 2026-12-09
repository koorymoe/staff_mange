package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"time"

	"alamani/internal/platform/clock"
)

// ═══ ١٠ لوحة القيادة: الأرقام، الكادر، الكلف، وسجل الذكاء ═══

type Overview struct {
	Generators   map[string]int `json:"generators"` // حسب الحالة + total
	Availability *float64       `json:"availability30"`
	KVA          float64        `json:"kvaTotal"`
	Breakers     map[string]int `json:"breakers"`
	Faults       map[string]int `json:"faults"` // مفتوحة حسب الخطورة
	MTTRHours    *float64       `json:"mttrHours"`
	Tasks        map[string]int `json:"tasks"`
	OnTimePct    *int           `json:"onTimePct"`
	AvgScore     *float64       `json:"avgScore"`
	Fuel30       float64        `json:"fuelLiters30"`
	Cost30       Costs          `json:"cost30"`
	Hours30      float64        `json:"runHours30"`
	FuelDaily    []DayValue     `json:"fuelDaily"`
	TasksDaily   []DayTasks     `json:"tasksDaily"`
	Alerts       []GenAlert     `json:"alerts"`
	Feed         []AIEntry      `json:"feed"`
	Plans        PlanStats      `json:"plans"`
	LowParts     int            `json:"lowParts"`
	OpenOrders   int            `json:"openOrders"`
}

type DayValue struct {
	Day   string  `json:"day"`
	Value float64 `json:"value"`
}

type DayTasks struct {
	Day  string `json:"day"`
	Done int    `json:"done"`
	Late int    `json:"late"`
	New  int    `json:"new"`
}

type GenAlert struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level string `json:"level"`
	What  string `json:"what"`
}

type PlanStats struct {
	Active  int `json:"active"`
	Overdue int `json:"overdue"`
	Due7    int `json:"due7"`
}

type Costs struct {
	Fuel       int64 `json:"fuel"`
	Oil        int64 `json:"oil"`
	Parts      int64 `json:"parts"`
	Repairs    int64 `json:"repairs"`
	Contractor int64 `json:"contractor"`
	Total      int64 `json:"total"`
}

func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	o := &Overview{Generators: map[string]int{}, Breakers: map[string]int{}, Faults: map[string]int{}, Tasks: map[string]int{}}
	from := s.today().AddDate(0, 0, -30)
	gens, err := s.Generators(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, g := range gens {
		o.Generators[g.Status]++
		o.Generators["total"]++
		o.KVA += g.KVA
		for _, a := range g.Alerts {
			o.Alerts = append(o.Alerts, GenAlert{g.ID, g.Code + " " + g.Name, a.Level, a.What})
		}
	}
	if o.Alerts == nil {
		o.Alerts = []GenAlert{}
	}
	q := func(dst ...any) func(string, ...any) error {
		return func(sqlq string, args ...any) error { return s.DB.QueryRowContext(ctx, sqlq, args...).Scan(dst...) }
	}
	// التوفّر = 1 − (دقائق العطل اللي عطّل المولدة ÷ دقائق الفترة × عدد المولدات)
	var downMin float64
	if err := q(&downMin)(`SELECT COALESCE(sum(EXTRACT(epoch FROM (LEAST(COALESCE(resolved_at, power_now()), power_now()) - GREATEST(reported_at, $1::timestamptz))) / 60), 0)::float8
		FROM power_faults WHERE generator_id IS NOT NULL AND equipment_state = 'down' AND COALESCE(resolved_at, power_now()) > $1`, from); err != nil {
		return nil, err
	}
	if n := o.Generators["total"]; n > 0 {
		a := math.Round((1-downMin/(30*24*60*float64(n)))*1000) / 10
		if a < 0 {
			a = 0
		}
		o.Availability = &a
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT state, count(*) FROM power_breakers WHERE active GROUP BY state`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return nil, err
		}
		o.Breakers[k] = n
		o.Breakers["total"] += n
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT severity, count(*) FROM power_faults WHERE status IN ('open','in_progress') GROUP BY severity`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return nil, err
		}
		o.Faults[k] = n
		o.Faults["open"] += n
	}
	rows.Close()
	if err := q(&o.MTTRHours)(`SELECT round((avg(EXTRACT(epoch FROM resolved_at - reported_at)) / 3600)::numeric, 1)::float8 FROM power_faults WHERE resolved_at >= $1`, from); err != nil {
		return nil, err
	}
	var open, active, review, overdue, done30 int
	if err := q(&open, &active, &review, &overdue, &done30)(`SELECT count(*) FILTER (WHERE status = 'open'),
		count(*) FILTER (WHERE status IN ('assigned','accepted','on_site','returned')),
		count(*) FILTER (WHERE status = 'submitted'),
		count(*) FILTER (WHERE status IN ('open','assigned','accepted','on_site','returned') AND due_at < power_now()),
		count(*) FILTER (WHERE status = 'approved' AND reviewed_at >= $1) FROM power_tasks`, from); err != nil {
		return nil, err
	}
	o.Tasks["open"], o.Tasks["active"], o.Tasks["review"], o.Tasks["overdue"], o.Tasks["done30"] = open, active, review, overdue, done30
	if err := q(&o.OnTimePct)(`SELECT round(100.0 * avg(CASE WHEN submitted_at <= due_at THEN 1 ELSE 0 END))::int FROM power_tasks WHERE submitted_at >= $1`, from); err != nil {
		return nil, err
	}
	if err := q(&o.AvgScore)(`SELECT round(avg(COALESCE(final_score, ai_score))::numeric, 1)::float8 FROM power_reports WHERE submitted_at >= $1`, from); err != nil {
		return nil, err
	}
	if err := q(&o.Fuel30)(`SELECT COALESCE(sum(liters), 0)::float8 FROM power_fuel_logs WHERE kind = 'fuel' AND voided_at IS NULL AND on_day >= $1`, from); err != nil {
		return nil, err
	}
	c, err := s.costs(ctx, from, s.today().AddDate(0, 0, 1), "")
	if err != nil {
		return nil, err
	}
	o.Cost30 = c
	if err := q(&o.Hours30)(`SELECT COALESCE(sum(d), 0)::float8 FROM (SELECT max(run_hours) - min(run_hours) AS d FROM power_readings WHERE voided_at IS NULL AND at >= $1 GROUP BY generator_id) x`, from); err != nil {
		return nil, err
	}
	// الوقود يومياً (30 يوم) والمهام
	o.FuelDaily, o.TasksDaily = []DayValue{}, []DayTasks{}
	fd := map[string]float64{}
	rows, err = s.DB.QueryContext(ctx, `SELECT to_char(on_day, 'YYYY-MM-DD'), sum(liters)::float8 FROM power_fuel_logs WHERE kind = 'fuel' AND voided_at IS NULL AND on_day >= $1 GROUP BY on_day`, from)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d string
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			rows.Close()
			return nil, err
		}
		fd[d] = v
	}
	rows.Close()
	td := map[string]*DayTasks{}
	rows, err = s.DB.QueryContext(ctx, `SELECT to_char(timezone('Asia/Baghdad', created_at)::date, 'YYYY-MM-DD'), 'new', count(*) FROM power_tasks WHERE created_at >= $1 GROUP BY 1
		UNION ALL SELECT to_char(timezone('Asia/Baghdad', reviewed_at)::date, 'YYYY-MM-DD'), 'done', count(*) FROM power_tasks WHERE status = 'approved' AND reviewed_at >= $1 GROUP BY 1
		UNION ALL SELECT to_char(timezone('Asia/Baghdad', submitted_at)::date, 'YYYY-MM-DD'), 'late', count(*) FROM power_tasks WHERE submitted_at > due_at AND submitted_at >= $1 GROUP BY 1`, from)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d, k string
		var n int
		if err := rows.Scan(&d, &k, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if td[d] == nil {
			td[d] = &DayTasks{Day: d}
		}
		switch k {
		case "new":
			td[d].New = n
		case "done":
			td[d].Done = n
		case "late":
			td[d].Late = n
		}
	}
	rows.Close()
	for i := 29; i >= 0; i-- {
		d := clock.Format(s.today().AddDate(0, 0, -i))
		o.FuelDaily = append(o.FuelDaily, DayValue{d, fd[d]})
		if t := td[d]; t != nil {
			o.TasksDaily = append(o.TasksDaily, *t)
		} else {
			o.TasksDaily = append(o.TasksDaily, DayTasks{Day: d})
		}
	}
	plans, err := s.Plans(ctx)
	if err != nil {
		return nil, err
	}
	week := clock.Format(s.today().AddDate(0, 0, 7))
	for _, p := range plans {
		o.Plans.Active++
		if p.Overdue {
			o.Plans.Overdue++
		} else if (p.NextDueOn != nil && *p.NextDueOn <= week) || (p.HoursLeft != nil && *p.HoursLeft <= 50) {
			o.Plans.Due7++
		}
	}
	if err := q(&o.LowParts, &o.OpenOrders)(`SELECT (SELECT count(*) FROM power_parts WHERE active AND qty < min_qty), (SELECT count(*) FROM power_orders WHERE status IN ('requested','ordered'))`); err != nil {
		return nil, err
	}
	if o.Feed, err = s.Feed(ctx, 25, ""); err != nil {
		return nil, err
	}
	return o, nil
}

// costs ١٠.٣ الكلف بفترة (لكل المولدات أو وحدة): الوقود، الدهن، القطع المصروفة، تصليح الأعطال، شغل المقاولين.
func (s *Service) costs(ctx context.Context, from, to time.Time, gen string) (Costs, error) {
	var c Costs
	err := s.DB.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT sum(cost) FROM power_fuel_logs WHERE kind = 'fuel' AND voided_at IS NULL AND on_day >= $1 AND on_day < $2 AND ($3 = '' OR generator_id::text = $3)), 0)::bigint,
		COALESCE((SELECT sum(cost) FROM power_fuel_logs WHERE kind <> 'fuel' AND voided_at IS NULL AND on_day >= $1 AND on_day < $2 AND ($3 = '' OR generator_id::text = $3)), 0)::bigint,
		COALESCE((SELECT sum(-delta * unit_cost) FROM power_part_moves WHERE kind = 'use' AND at >= $1 AND at < $2 AND ($3 = '' OR generator_id::text = $3)), 0)::bigint,
		COALESCE((SELECT sum(repair_cost) FROM power_faults WHERE resolved_at >= $1 AND resolved_at < $2 AND ($3 = '' OR generator_id::text = $3)), 0)::bigint,
		COALESCE((SELECT sum(total) FROM power_orders WHERE kind = 'service' AND status = 'received' AND received_at >= $1 AND received_at < $2 AND ($3 = '' OR generator_id::text = $3)), 0)::bigint`,
		from, to, gen).Scan(&c.Fuel, &c.Oil, &c.Parts, &c.Repairs, &c.Contractor)
	c.Total = c.Fuel + c.Oil + c.Parts + c.Repairs + c.Contractor
	return c, err
}

type GenCost struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Site     string   `json:"site"`
	KVA      float64  `json:"kva"`
	Costs    Costs    `json:"costs"`
	Liters   float64  `json:"liters"`
	Hours    float64  `json:"runHours"`
	KWh      *float64 `json:"kwh"`
	PerHour  *int64   `json:"perHour"`
	PerKWh   *int64   `json:"perKwh"`
	LPH      *float64 `json:"lph"`
	RatedLPH *float64 `json:"ratedLph"`
	Faults   int      `json:"faults"`
	Downtime int      `json:"downtimeMin"`
}

// CostReport ١٠.٣ كلف الشهر لكل مولدة: الكلفة/ساعة تشغيل، والكلفة/كيلوواط ساعة (إذا العداد يسجّل).
func (s *Service) CostReport(ctx context.Context, month string) ([]GenCost, Costs, error) {
	start, err := time.ParseInLocation("2006-01", month, clock.Baghdad)
	if err != nil {
		return nil, Costs{}, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	end := start.AddDate(0, 1, 0)
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.code || ' ' || g.name, s.name, g.kva::float8, g.rated_lph::float8,
		COALESCE((SELECT sum(liters) FROM power_fuel_logs l WHERE l.generator_id = g.id AND l.kind = 'fuel' AND l.voided_at IS NULL AND l.on_day >= $1 AND l.on_day < $2), 0)::float8,
		COALESCE((SELECT max(run_hours) - min(run_hours) FROM power_readings r WHERE r.generator_id = g.id AND r.voided_at IS NULL AND r.at >= $1 AND r.at < $2), 0)::float8,
		(SELECT max(kwh) - min(kwh) FROM power_readings r WHERE r.generator_id = g.id AND r.voided_at IS NULL AND r.kwh IS NOT NULL AND r.at >= $1 AND r.at < $2)::float8,
		(SELECT count(*) FROM power_faults f WHERE f.generator_id = g.id AND f.reported_at >= $1 AND f.reported_at < $2),
		COALESCE((SELECT sum(downtime_min) FROM power_faults f WHERE f.generator_id = g.id AND f.resolved_at >= $1 AND f.resolved_at < $2), 0)
		FROM power_generators g JOIN power_sites s ON s.id = g.site_id WHERE g.active ORDER BY s.name, g.name`, start, end)
	if err != nil {
		return nil, Costs{}, err
	}
	var out []GenCost
	for rows.Next() {
		var v GenCost
		if err := rows.Scan(&v.ID, &v.Name, &v.Site, &v.KVA, &v.RatedLPH, &v.Liters, &v.Hours, &v.KWh, &v.Faults, &v.Downtime); err != nil {
			rows.Close()
			return nil, Costs{}, err
		}
		out = append(out, v)
	}
	rows.Close()
	if out == nil {
		out = []GenCost{}
	}
	for i := range out {
		v := &out[i]
		if v.Costs, err = s.costs(ctx, start, end, v.ID); err != nil {
			return nil, Costs{}, err
		}
		if v.Hours > 0 {
			ph := int64(math.Round(float64(v.Costs.Total) / v.Hours))
			v.PerHour = &ph
			if v.Liters > 0 {
				l := math.Round(v.Liters/v.Hours*10) / 10
				v.LPH = &l
			}
		}
		if v.KWh != nil && *v.KWh > 0 {
			pk := int64(math.Round(float64(v.Costs.Total) / *v.KWh))
			v.PerKWh = &pk
		}
	}
	all, err := s.costs(ctx, start, end, "")
	return out, all, err
}

type StaffCard struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Skills      []string `json:"skills"`
	Level       *int     `json:"level"`
	Available   bool     `json:"available"`
	HomeSite    *string  `json:"homeSite"`
	MaxOpen     *int     `json:"maxOpen"`
	Open        int      `json:"openTasks"`
	Assigned30  int      `json:"assigned30"`
	Done30      int      `json:"done30"`
	OnTimePct   *int     `json:"onTimePct"`
	AvgScore    *float64 `json:"avgScore"`
	Returned30  int      `json:"returned30"`
	AvgAcceptM  *int     `json:"avgAcceptMin"`
	AvgSiteM    *int     `json:"avgOnSiteMin"`
	Overdue     int      `json:"overdueNow"`
	Declined30  int      `json:"declined30"`
	Faults30    int      `json:"faultsFound30"`
	Flags30     int      `json:"flags30"`
	LastSeen    *string  `json:"lastReportAt"`
	Rating      string   `json:"rating"`   // ١٠.٢ ممتاز/جيد/يحتاج متابعة/ضعيف
	RatingAr    string   `json:"ratingAr"`
}

// StaffBoard ١٠.٢ مراقبة الكادر: كل فني ميداني وشغله آخر 30 يوم.
func (s *Service) StaffBoard(ctx context.Context) ([]StaffCard, error) {
	ids, err := s.holders(ctx, s.DB, ActField)
	if err != nil {
		return nil, err
	}
	out := []StaffCard{}
	for _, id := range ids {
		var v StaffCard
		var skills sql.NullString
		var avail sql.NullBool
		var last sql.NullTime
		v.ID = id
		if err := s.DB.QueryRowContext(ctx, `SELECT a.display_name, ps.skills::text, ps.level, ps.available, hs.name, ps.max_open,
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.status IN ('assigned','accepted','on_site','returned')),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.assigned_at > power_now() - interval '30 days'),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.status = 'approved' AND t.reviewed_at > power_now() - interval '30 days'),
			(SELECT round(100.0 * avg(CASE WHEN t.submitted_at <= t.due_at THEN 1 ELSE 0 END))::int FROM power_tasks t WHERE t.assigned_to = a.id AND t.submitted_at > power_now() - interval '30 days'),
			(SELECT round(avg(COALESCE(r.final_score, r.ai_score))::numeric, 1)::float8 FROM power_reports r WHERE r.by_id = a.id AND r.submitted_at > power_now() - interval '30 days'),
			(SELECT count(*) FROM power_reports r WHERE r.by_id = a.id AND r.decision = 'returned' AND r.decided_at > power_now() - interval '30 days'),
			(SELECT round(avg(EXTRACT(epoch FROM t.accepted_at - t.assigned_at) / 60))::int FROM power_tasks t WHERE t.assigned_to = a.id AND t.accepted_at IS NOT NULL AND t.assigned_at > power_now() - interval '30 days'),
			(SELECT round(avg(EXTRACT(epoch FROM r.submitted_at - r.arrived_at) / 60))::int FROM power_reports r WHERE r.by_id = a.id AND r.arrived_at IS NOT NULL AND r.submitted_at > power_now() - interval '30 days'),
			(SELECT count(*) FROM power_tasks t WHERE t.assigned_to = a.id AND t.status IN ('assigned','accepted','on_site','returned') AND t.due_at < power_now()),
			(SELECT count(*) FROM power_tasks t WHERE a.id = ANY(t.declined_by) AND t.created_at > power_now() - interval '30 days'),
			(SELECT count(*) FROM power_faults f WHERE f.reported_by = a.id AND f.reported_at > power_now() - interval '30 days')
				+ (SELECT count(*) FROM power_faults f JOIN power_reports r ON r.id = f.report_id WHERE r.by_id = a.id AND f.reported_at > power_now() - interval '30 days'),
			(SELECT count(*) FROM power_reports r WHERE r.by_id = a.id AND cardinality(r.ai_flags) > 0 AND r.submitted_at > power_now() - interval '30 days'),
			(SELECT max(submitted_at) FROM power_reports r WHERE r.by_id = a.id)
			FROM accounts a LEFT JOIN power_staff ps ON ps.account_id = a.id LEFT JOIN power_sites hs ON hs.id = ps.home_site_id WHERE a.id = $1`, id).Scan(
			&v.Name, &skills, &v.Level, &avail, &v.HomeSite, &v.MaxOpen, &v.Open, &v.Assigned30, &v.Done30, &v.OnTimePct, &v.AvgScore, &v.Returned30, &v.AvgAcceptM, &v.AvgSiteM,
			&v.Overdue, &v.Declined30, &v.Faults30, &v.Flags30, &last); err != nil {
			return nil, err
		}
		v.Available = !avail.Valid || avail.Bool
		v.Skills = []string{}
		if skills.Valid {
			for _, x := range parsePgArray(skills.String) {
				v.Skills = append(v.Skills, x)
			}
		}
		v.LastSeen = ts(last)
		// ١٠.٢ التصنيف: الدرجة + الالتزام − المرجوع والمتأخر
		switch {
		case v.AvgScore == nil && v.Assigned30 == 0:
			v.Rating = "none"
		case v.AvgScore != nil && *v.AvgScore >= 85 && (v.OnTimePct == nil || *v.OnTimePct >= 85) && v.Overdue == 0:
			v.Rating = "excellent"
		case v.AvgScore != nil && *v.AvgScore >= 70 && (v.OnTimePct == nil || *v.OnTimePct >= 70):
			v.Rating = "good"
		case v.AvgScore != nil && *v.AvgScore < 50 || v.Overdue >= 3:
			v.Rating = "poor"
		default:
			v.Rating = "watch"
		}
		v.RatingAr = map[string]string{"none": "ما اشتغل بعد", "excellent": "ممتاز", "good": "جيد", "watch": "يحتاج متابعة", "poor": "ضعيف"}[v.Rating]
		out = append(out, v)
	}
	return out, nil
}

type AIEntry struct {
	ID       string          `json:"id"`
	At       string          `json:"at"`
	Kind     string          `json:"kind"`
	Level    string          `json:"level"`
	Title    string          `json:"title"`
	Target   *string         `json:"targetType"`
	TargetID *string         `json:"targetId"`
	Account  *string         `json:"account"`
	Why      json.RawMessage `json:"why"`
}

func (s *Service) Feed(ctx context.Context, limit int, kind string) ([]AIEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.at, l.kind, l.level, l.title, l.target_type, l.target_id, a.display_name, l.why
		FROM power_ai_log l LEFT JOIN accounts a ON a.id = l.account_id WHERE ($2 = '' OR l.kind = $2) ORDER BY l.at DESC LIMIT $1`, limit, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIEntry{}
	for rows.Next() {
		var v AIEntry
		var at time.Time
		var why []byte
		if err := rows.Scan(&v.ID, &at, &v.Kind, &v.Level, &v.Title, &v.Target, &v.TargetID, &v.Account, &why); err != nil {
			return nil, err
		}
		v.At, v.Why = at.Format(time.RFC3339), why
		out = append(out, v)
	}
	return out, rows.Err()
}

// GeneratorDetail ملف المولدة: القراءات والوقود والأعطال والمهام والخطط.
type GeneratorDetail struct {
	Generator Generator `json:"generator"`
	Readings  []Reading `json:"readings"`
	Fuel      []FuelLog `json:"fuel"`
	Faults    []Fault   `json:"faults"`
	Tasks     []Task    `json:"tasks"`
	Plans     []Plan    `json:"plans"`
	Cost90    Costs     `json:"cost90"`
}

func (s *Service) GeneratorFile(ctx context.Context, id string) (*GeneratorDetail, error) {
	gs, err := s.Generators(ctx, true)
	if err != nil {
		return nil, err
	}
	d := &GeneratorDetail{}
	found := false
	for _, g := range gs {
		if g.ID == id {
			d.Generator, found = g, true
		}
	}
	if !found {
		return nil, notFound(sql.ErrNoRows, "المولدة")
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.at, r.run_hours::float8, r.fuel_pct, r.load_pct, r.kwh::float8, r.voltage::float8, r.freq::float8, r.oil_bar::float8, r.coolant_c, r.battery_v::float8,
		r.flags::text, r.note, a.display_name FROM power_readings r JOIN accounts a ON a.id = r.by_id WHERE r.generator_id::text = $1 AND r.voided_at IS NULL ORDER BY r.at DESC LIMIT 60`, id)
	if err != nil {
		return nil, err
	}
	d.Readings = []Reading{}
	for rows.Next() {
		var v Reading
		var at time.Time
		var flags string
		if err := rows.Scan(&v.ID, &at, &v.RunHours, &v.FuelPct, &v.LoadPct, &v.KWh, &v.Voltage, &v.Freq, &v.OilBar, &v.CoolantC, &v.BatteryV, &flags, &v.Note, &v.By); err != nil {
			rows.Close()
			return nil, err
		}
		v.At = at.Format(time.RFC3339)
		v.Flags = []string{}
		for _, f := range parsePgArray(flags) {
			v.Flags = append(v.Flags, trimQ(f))
		}
		d.Readings = append(d.Readings, v)
	}
	rows.Close()
	if d.Fuel, err = s.FuelLogs(ctx, id, 120); err != nil {
		return nil, err
	}
	all, err := s.Faults(ctx, false, "")
	if err != nil {
		return nil, err
	}
	d.Faults = []Fault{}
	for _, f := range all {
		if f.GeneratorID != nil && *f.GeneratorID == id {
			d.Faults = append(d.Faults, f)
		}
	}
	ts, err := s.Tasks(ctx, TaskFilter{Status: "all"})
	if err != nil {
		return nil, err
	}
	d.Tasks = []Task{}
	for _, t := range ts {
		if t.GeneratorID != nil && *t.GeneratorID == id && len(d.Tasks) < 40 {
			d.Tasks = append(d.Tasks, t)
		}
	}
	ps, err := s.Plans(ctx)
	if err != nil {
		return nil, err
	}
	d.Plans = []Plan{}
	for _, p := range ps {
		if p.TargetID == id {
			d.Plans = append(d.Plans, p)
		}
	}
	d.Cost90, err = s.costs(ctx, s.today().AddDate(0, 0, -90), s.today().AddDate(0, 0, 1), id)
	return d, err
}

func trimQ(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return s
}
