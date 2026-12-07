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
	byStatus := map[string]int64{}
	rows, err := s.DB.QueryContext(ctx, `SELECT b.status, count(*) FROM legacy_map m JOIN bookings b ON b.id::text = m.new_id WHERE m.entity = 'bookings' GROUP BY b.status`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st string
		var n int64
		rows.Scan(&st, &n)
		byStatus[st] = n
	}
	rows.Close()
	cur["bookings_open_by_status"] = map[string]int64{"PENDING": byStatus["new"], "WAITING": byStatus["waiting"], "CONFIRMED": byStatus["confirmed"],
		"IN_PROGRESS": byStatus["in_progress"], "COMPLETED_UNAUDITED": byStatus["done"]}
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
