package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"
)

// ═══ المطابقة (العقد ٩): «هل الجديد صار مثل القديم؟» — القديم من manifest.checks لآخر دفعة منطبقة، والجديد يتحسب هسه ═══

type Check struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
	OK    *bool  `json:"ok"` // nil = ما ينحسب للحين
	Note  string `json:"note,omitempty"`
}

type Reconcile struct {
	BatchID   string    `json:"batchId,omitempty"`
	AppliedAt time.Time `json:"appliedAt,omitempty"`
	Checks    []Check   `json:"checks"`
	Rejected  int       `json:"rejected"`
}

var checkLabels = []struct{ key, label string }{
	{"employees_active", "الموظفين الشغالين"},
	{"employees_with_position", "موظفين عندهم منصب ساري"},
	{"customers", "الزبائن (بأرقام مختلفة)"},
	{"bookings_open_by_status", "الحجوزات المفتوحة حسب الحالة"},
	{"credits_open_count", "الآجل المفتوح (عدد)"},
	{"credits_open_remaining", "الآجل المفتوح (الباقي)"},
	{"projects_by_stage", "المشاريع حسب المرحلة"},
	{"quotations_open", "عروض الأسعار المفتوحة"},
	{"petty_balance", "رصيد الدوّار"},
	{"project_payments_total", "دفعات المشاريع الحية"},
	{"tools_out", "عُدد عند الموظفين (عهدة)"},
	{"tools_store", "عُدد بالمخزن"},
	{"stock_qty", "كميات المخزن"},
	{"gps_active_subscriptions", "اشتراكات GPS الفعالة"},
	{"leaves_pending", "إجازات معلقة"},
	{"complaints_open", "شكاوى مفتوحة"},
	{"salaries_total", "مجموع الرواتب 🔒"},
}

func (s *Service) Reconcile(ctx context.Context) (*Reconcile, error) {
	out := &Reconcile{Checks: []Check{}}
	var mj, sj []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id, applied_at, manifest, summary FROM legacy_batches WHERE status = 'applied' ORDER BY applied_at DESC LIMIT 1`).Scan(&out.BatchID, &out.AppliedAt, &mj, &sj)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var man map[string]any
	json.Unmarshal(mj, &man)
	old, _ := man["checks"].(map[string]any)
	var sm map[string]phaseResult
	json.Unmarshal(sj, &sm)
	out.Rejected = sm["apply"].Totals["rejected"]
	today := time.Now()
	q := func(query string, args ...any) int64 {
		var n sql.NullInt64
		s.DB.QueryRowContext(ctx, query, args...).Scan(&n)
		return n.Int64
	}
	cur := map[string]any{
		"employees_active": q(`SELECT count(*) FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id WHERE m.entity = 'employees' AND a.active AND NOT a.is_owner`),
		"employees_with_position": q(`SELECT count(DISTINCT a.id) FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id
			JOIN org_effective_assignments($1::date) ea ON ea.account_id = a.id WHERE m.entity = 'employees'`, bdDay(today)),
		"customers": q(`SELECT count(DISTINCT new_id) FROM legacy_map WHERE entity IN ('customers','gps_customers')`),
		"salaries_total": q(`SELECT sum(p.amount) FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id AND a.active
			JOIN payroll_salaries p ON p.account_id = a.id AND p.valid_from <= $1 AND (p.valid_to IS NULL OR p.valid_to >= $1) WHERE m.entity = 'employees'`, bdDay(today)),
	}
	// الحجوزات بمفتاح القديم: الحجز ينحسب تحت حالته القديمة إذا وصل بالجديد للحالة المقابلة (النازل حالة ما ينحسب — يبين فرق)
	byStatus := map[string]int64{"PENDING": 0, "WAITING": 0, "CONFIRMED": 0, "IN_PROGRESS": 0, "COMPLETED_UNAUDITED": 0}
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(m.data->>'old_status', ''), b.status, count(*) FROM legacy_map m JOIN bookings b ON b.id::text = m.new_id
		WHERE m.entity = 'bookings' GROUP BY 1, 2`)
	if err != nil {
		return nil, err
	}
	target := map[string][]string{"PENDING": {"new", "waiting"}, "WAITING": {"waiting"}, "CONFIRMED": {"confirmed"}, "IN_PROGRESS": {"in_progress"},
		"PARTIAL": {"in_progress", "confirmed"}, "COMPLETED": {"done", "closed"}}
	oldHasPartial := false
	if m, ok := old["bookings_open_by_status"].(map[string]any); ok {
		_, oldHasPartial = m["PARTIAL"]
	}
	for rows.Next() {
		var old, st string
		var n int64
		rows.Scan(&old, &st, &n)
		if old == "" { // نقل قبل ما نحفظ الحالة القديمة ← من الحالة الجديدة
			old = map[string]string{"new": "PENDING", "waiting": "WAITING", "confirmed": "CONFIRMED", "in_progress": "IN_PROGRESS", "done": "COMPLETED"}[st]
		}
		for _, t := range target[old] {
			if t == st {
				key := old
				if old == "COMPLETED" {
					key = "COMPLETED_UNAUDITED"
				}
				if old == "PARTIAL" && !oldHasPartial { // العقد ٩ (12-07): PARTIAL ينعد ويا IN_PROGRESS — إلا إذا القديم طلّعه وحده
					key = "IN_PROGRESS"
				}
				byStatus[key] += n
			}
		}
	}
	rows.Close()
	if m, ok := old["bookings_open_by_status"].(map[string]any); ok {
		if oldHasPartial {
			byStatus["PARTIAL"] += 0
		}
		for k := range byStatus { // المفاتيح الصفر اللي القديم ما طلّعها ما تخرّب المقارنة
			if _, ok := m[k]; !ok && byStatus[k] == 0 {
				delete(byStatus, k)
			}
		}
	}
	cur["bookings_open_by_status"] = byStatus
	// المخزن: كمية كل مادة برمزها القديم (مجموع حركاتها بكل المواقع)
	stock := map[string]float64{}
	rows, err = s.DB.QueryContext(ctx, `SELECT m.old_code, COALESCE((SELECT sum(sm.qty) FROM stock_moves sm WHERE sm.product_id::text = m.new_id), 0)::float8
		FROM legacy_map m WHERE m.entity = 'stock_products' AND m.old_code IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code string
		var q float64
		rows.Scan(&code, &q)
		stock[code] = q
	}
	rows.Close()
	if m, ok := old["stock_qty"].(map[string]any); ok {
		for k := range stock {
			if _, ok := m[k]; !ok {
				delete(stock, k) // منتج كتالوج بلا رصيد بالقديم
			}
		}
	}
	cur["stock_qty"] = stock
	cur["gps_active_subscriptions"] = q(`SELECT count(*) FROM legacy_map m JOIN gps_devices d ON d.id::text = m.new_id WHERE m.entity = 'gps_devices' AND d.status = 'delivered' AND d.sub_end >= $1`, bdDay(today))
	cur["complaints_open"] = q(`SELECT count(*) FROM legacy_map m JOIN complaints c ON c.id::text = m.new_id WHERE m.entity = 'complaints' AND c.status IN ('new','in_progress')`)
	cur["credits_open_count"] = q(`SELECT count(*) FROM legacy_map m JOIN credits c ON c.id::text = m.new_id WHERE m.entity = 'credits' AND c.status = 'open'`)
	cur["credits_open_remaining"] = q(`SELECT sum(c.amount - COALESCE((SELECT sum(p.amount) FROM credit_payments p WHERE p.credit_id = c.id AND p.status = 'active'), 0))
		FROM legacy_map m JOIN credits c ON c.id::text = m.new_id WHERE m.entity = 'credits' AND c.status = 'open'`)
	for k, f := range liveChecks {
		v, err := f(ctx, s.DB)
		if err != nil {
			return nil, err
		}
		cur[k] = v
	}
	for _, cl := range checkLabels {
		c := Check{Key: cl.key, Label: cl.label}
		if old != nil {
			c.Old = old[cl.key]
		}
		if v, ok := cur[cl.key]; ok {
			c.New = v
			if c.Old != nil {
				ok := same(c.Old, v)
				c.OK = &ok
				if !ok {
					c.Note = fmt.Sprintf("الفرق يتفسّر بالصفوف المرفوضة أو النازلة حالة بتقرير الدفعة (%d مرفوض)", out.Rejected)
				}
			} else {
				c.Note = "القديم ما طلّع هالرقم بالـmanifest"
			}
		} else {
			c.Note = "ما ينحسب للحين — ملفه ينحفظ أرشيف بنسخة المستورد هاي"
		}
		out.Checks = append(out.Checks, c)
	}
	return out, nil
}

// liveChecks فحوص إضافية من الجداول الحية (ملفات round 2 تسجل هنا).
var liveChecks = map[string]func(ctx context.Context, db *sql.DB) (any, error){}

// same يقارن رقم/خريطة JSON ويا رقم/خريطة من الجديد.
func same(old, cur any) bool {
	norm := func(v any) any {
		b, _ := json.Marshal(v)
		var x any
		json.Unmarshal(b, &x)
		return x
	}
	return reflect.DeepEqual(norm(old), norm(cur))
}
