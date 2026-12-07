package legacy

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"alamani/internal/platform/httpx"
)

// ═══ 06–08، 11 🔒 إعدادات الرواتب والتكاليف والتوقف وخطط العمل عن بعد · 14 الأوقات القياسية (العقد ٦) ═══
// كلها «ماكو أرقام مزيفة»: الرقم من القديم حرفياً، والموجود بالجديد ما يتبدل (تنبيه بس) إلا إعدادات 06 (النمط U).

// firstOfMonth أول يوم من شهر لحظة النقل (ببغداد) — قيد valid_from (يوم 1).
func (r *run) firstOfMonth() time.Time {
	d := bdDay(r.asOf)
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func pct(c *x, k string, max float64) (float64, error) {
	v, err := c.need(k)
	if err != nil {
		return 0, err
	}
	n, err := parseNum(k, v)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > max {
		return 0, rerr("E_RANGE", k, "%s = %v برّا المسموح (0–%v)", k, n, max)
	}
	return n, nil
}

// payrollConfig 06 — صف واحد (old_id = config): النسب بس؛ الباقي للعرض بالخريطة.
func payrollConfig(r *run, c *x) (outcome, error) {
	margin, err := pct(c, "margin_pct", 500)
	if err != nil {
		return outcome{}, err
	}
	leader, err := pct(c, "leader_pct", 100)
	if err != nil {
		return outcome{}, err
	}
	tech, err := pct(c, "tech_pct", 100)
	if err != nil {
		return outcome{}, err
	}
	nol, err := pct(c, "noleader_pct", 100)
	if err != nil {
		return outcome{}, err
	}
	if leader+tech > 100 {
		return outcome{}, rerr("E_RANGE", "tech_pct", "نسبة الليدر (%v) + الفني (%v) أكثر من 100", leader, tech)
	}
	extra := map[string]any{}
	for _, k := range cols("revenue_leader_pct revenue_tech_pct revenue_tech_each shift_targets") {
		if v := c.v(k); v != "" {
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		c.warn("W_NO_HOME", "", "إعدادات الإيراد والأهداف بالشفت بالقديم ما إلها مقابل بالجديد — انحفظت بالخريطة للرجوع")
	}
	var m, l, t, n float64
	if err := r.tx.QueryRowContext(r.ctx, `SELECT margin_pct, leader_pct, tech_pct, noleader_pct FROM payroll_config`).Scan(&m, &l, &t, &n); err != nil {
		return outcome{}, err
	}
	o := outcome{Kind: "same", Table: "payroll_config", ID: "config", Data: extra}
	if m == margin && l == leader && t == tech && n == nol {
		return o, nil
	}
	if _, err := r.tx.ExecContext(r.ctx, `UPDATE payroll_config SET margin_pct = $1, leader_pct = $2, tech_pct = $3, noleader_pct = $4, updated_by = $5, updated_at = now()`,
		margin, leader, tech, nol, r.by.ID); err != nil {
		return outcome{}, err
	}
	o.Kind = "updated"
	return o, nil
}

// fixedCost 07 live — آخر شهر مسجّل بالقديم: كلفة ثابتة من أول شهر النقل. نفس الاسم ساري بالجديد ← ربط (وتنبيه إذا المبلغ غير).
func fixedCost(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("kind"))
	if runeLen(name) < 2 || runeLen(name) > 80 {
		return outcome{}, rerr("E_TYPE", "kind", "اسم الكلفة «%s» لازم 2–80 حرف", name)
	}
	amt, err := c.moneyOpt("amount")
	if err != nil {
		return outcome{}, err
	}
	if amt == nil || *amt <= 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "amount", "مبلغ الكلفة لازم أكثر من صفر")
	}
	if _, err := c.need("month"); err != nil {
		return outcome{}, err
	}
	if _, err := time.Parse("2006-01", c.v("month")); err != nil {
		return outcome{}, rerr("E_TYPE", "month", "month «%s» لازم YYYY-MM", c.v("month"))
	}
	from := r.firstOfMonth()
	var id string
	var cur int64
	err = r.tx.QueryRowContext(r.ctx, `SELECT id, amount FROM payroll_fixed_costs WHERE lower(btrim(name_ar)) = lower($1) AND (valid_to IS NULL OR valid_to >= $2) ORDER BY valid_from DESC LIMIT 1`, name, from).Scan(&id, &cur)
	if err == nil {
		if cur != *amt {
			c.warn("W_COST_DIFFERS", "amount", "الكلفة «%s» بالجديد %d وبالقديم %d — ما تبدلت، صحّحها بصفحة الرواتب إذا لازم", name, cur, *amt)
		}
		return outcome{Kind: "linked", Table: "payroll_fixed_costs", ID: id}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return outcome{}, err
	}
	reason := httpx.CleanText(c.v("note"))
	if runeLen(reason) < 3 {
		reason = "كلفة ثابتة من النظام القديم"
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO payroll_fixed_costs (name_ar, amount, valid_from, reason, created_by) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		name, *amt, from, cut(reason, 500), r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "payroll_fixed_costs", ID: id, Created: true}, nil
}

// downtime 08 — فترات التوقف كلها. نفس الفترة موجودة ← ربط.
func downtime(r *run, c *x) (outcome, error) {
	s, err := c.need("start_date")
	if err != nil {
		return outcome{}, err
	}
	e, err := c.need("end_date")
	if err != nil {
		return outcome{}, err
	}
	from, err := parseDate("start_date", s)
	if err != nil {
		return outcome{}, err
	}
	to, err := parseDate("end_date", e)
	if err != nil {
		return outcome{}, err
	}
	if to.Before(from) || to.Sub(from) > 366*24*time.Hour {
		return outcome{}, rerr("E_RANGE", "end_date", "فترة التوقف لازم النهاية بعد البداية وبحدود سنة")
	}
	reason := httpx.CleanText(c.v("reason"))
	if runeLen(reason) < 3 {
		return outcome{}, rerr("E_REQUIRED", "reason", "سبب التوقف لازم (3 حروف أو أكثر)")
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM payroll_downtime WHERE start_date = $1 AND end_date = $2 AND stopped_at IS NULL`, from, to).Scan(&id)
	if id != "" {
		return outcome{Kind: "linked", Table: "payroll_downtime", ID: id}, nil
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO payroll_downtime (start_date, end_date, reason, created_by) VALUES ($1,$2,$3,$4) RETURNING id`,
		from, to, cut(reason, 500), c.actor("created_by_old_id")).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "payroll_downtime", ID: id, Created: true}, nil
}

// remotePlan 11 — خطة من أول شهر النقل. خطة سارية بالجديد ← تنترك ويا تنبيه.
func remotePlan(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	hv, err := c.need("target_hours")
	if err != nil {
		return outcome{}, err
	}
	hours, err := parseNum("target_hours", hv)
	if err != nil {
		return outcome{}, err
	}
	if hours <= 0 || hours > 744 {
		return outcome{}, rerr("E_RANGE", "target_hours", "ساعات الخطة %v برّا 1–744", hours)
	}
	rate, err := c.moneyOpt("hourly_rate")
	if err != nil {
		return outcome{}, err
	}
	if rate == nil {
		return outcome{}, rerr("E_REQUIRED", "hourly_rate", "العمود hourly_rate لازم")
	}
	if *rate < 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "hourly_rate", "أجر الساعة سالب")
	}
	from := r.firstOfMonth()
	var id string
	var curH float64
	var curR int64
	err = r.tx.QueryRowContext(r.ctx, `SELECT id, required_hours, hourly_rate FROM remote_plans WHERE account_id::text = $1 AND (valid_to IS NULL OR valid_to >= $2) ORDER BY valid_from DESC LIMIT 1`, acc, from).Scan(&id, &curH, &curR)
	if err == nil {
		if curH != hours || curR != *rate {
			c.warn("W_PLAN_DIFFERS", "target_hours", "خطة العمل عن بعد بالجديد (%v ساعة × %d) غير القديم (%v × %d) — ما تبدلت", curH, curR, hours, *rate)
		}
		return outcome{Kind: "linked", Table: "remote_plans", ID: id}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return outcome{}, err
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO remote_plans (account_id, required_hours, hourly_rate, valid_from, reason, created_by) VALUES ($1,$2,$3,$4,'خطة العمل عن بعد من النظام القديم',$5) RETURNING id`,
		acc, hours, *rate, from, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "remote_plans", ID: id, Created: true}, nil
}

// standardTime 14 — الوقت القياسي للخدمة. نفس الرقم آخر سجل ← ربط؛ رقم غير بالجديد ← ما يتبدل وتنبيه؛ ماكو ← ينضاف.
func standardTime(r *run, c *x) (outcome, error) {
	svc, err := c.ref("service_old_id", "services")
	if err != nil {
		if re, ok := err.(rowErr); ok && re.Code == "E_REF_REJECTED" {
			c.warn("W_SERVICE_UNMAPPED", "service_old_id", "الخدمة %s ما إلها مقابل — الوقت القياسي انترك", c.v("service_old_id"))
			return outcome{Kind: "same"}, nil
		}
		return outcome{}, err
	}
	if svc == "" {
		return outcome{}, rerr("E_REQUIRED", "service_old_id", "العمود service_old_id لازم")
	}
	mv, err := c.need("minutes")
	if err != nil {
		return outcome{}, err
	}
	mins, err := parseInt("minutes", mv)
	if err != nil {
		return outcome{}, err
	}
	if mins < 1 || mins > 1440 {
		return outcome{}, rerr("E_RANGE", "minutes", "الوقت القياسي %d دقيقة برّا 1–1440", mins)
	}
	var id int64
	var cur sql.NullInt64
	err = r.tx.QueryRowContext(r.ctx, `SELECT id, minutes FROM eval_standard_times WHERE service_id::text = $1 ORDER BY id DESC LIMIT 1`, svc).Scan(&id, &cur)
	if err == nil {
		if !cur.Valid || cur.Int64 != mins {
			c.warn("W_STDTIME_DIFFERS", "minutes", "الوقت القياسي بالجديد غير القديم (%d دقيقة) — ما تبدل، صحّحه من صفحة الأوقات القياسية إذا لازم", mins)
		}
		return outcome{Kind: "linked", Table: "eval_standard_times", ID: fmt.Sprint(id)}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return outcome{}, err
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO eval_standard_times (service_id, minutes, reason, set_by) VALUES ($1,$2,'الوقت القياسي من النظام القديم',$3) RETURNING id`,
		svc, mins, c.actor("set_by_old_id")).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "eval_standard_times", ID: fmt.Sprint(id), Created: true}, nil
}
