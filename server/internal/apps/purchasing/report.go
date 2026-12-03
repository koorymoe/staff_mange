package purchasing

import (
	"context"
	"database/sql"
	"math"
	"time"

	"alamani/internal/platform/clock"
	"alamani/internal/platform/xlsx"
)

// ═══ ٣.٥ التقرير الشهري + إكسل ═══

type Group struct {
	Name   string   `json:"name"`
	Spend  int64    `json:"spend"`
	Lines  int      `json:"lines"`
	Alerts int      `json:"alerts,omitempty"`
	Rating *float64 `json:"rating,omitempty"`
}

type Report struct {
	Month       string   `json:"month"`
	Spend       int64    `json:"spend"`       // مصروف الشهر (المواد اللي «تمّت» بيه)
	PrevSpend   int64    `json:"prevSpend"`   // الشهر السابق
	ChangePct   *float64 `json:"changePct"`   // التغيير ٪ (فاضي إذا السابق صفر)
	CouldSave   int64    `json:"couldSave"`   // «چان ممكن نوفّر»: فرق الأغلى من الستاندرد + اختيار الأغلى
	Requests    int      `json:"requests"`    // الطلبات اللي انفتحت بالشهر
	Done        int      `json:"done"`        // اللي تمّت بالشهر
	OpenNow     int      `json:"openNow"`     // المفتوحة هسه
	Alerts      int      `json:"alerts"`      // تنبيهات الشهر
	Unjustified int      `json:"unjustified"` // منها بلا تبرير
	ByCategory  []Group  `json:"byCategory"`
	BySupplier  []Group  `json:"bySupplier"`
	ByBuyer     []Group  `json:"byBuyer"`
}

// monthRange بداية الشهر ونهايته بتوقيت بغداد. فاضي = الشهر الحالي.
func (s *Service) monthRange(month string) (string, time.Time, time.Time, error) {
	if month == "" {
		month = monthOf(s.now())
	}
	t, err := time.ParseInLocation("2006-01", month, clock.Baghdad)
	if err != nil {
		return "", time.Time{}, time.Time{}, uerr{Msg: "الشهر بصيغة YYYY-MM"}
	}
	return month, t, t.AddDate(0, 1, 0), nil
}

const spendExpr = `COALESCE(sum(round(l.provided_qty * l.provided_price)), 0)::bigint`

func (s *Service) spend(ctx context.Context, from, to time.Time) (int64, error) {
	return SpendOf(ctx, s.DB, from, to)
}

// SpendOf الصرف الفعلي على المشتريات بفترة (المواد اللي «تم» بسعرها الفعلي) — الدالة الوحيدة (صافي الربح يستعملها هم).
func SpendOf(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, from, to time.Time) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT `+spendExpr+` FROM material_lines l WHERE l.done AND l.done_at >= $1 AND l.done_at < $2`, from, to).Scan(&v)
	return v, err
}

func (s *Service) groups(ctx context.Context, q string, from, to time.Time, month string, withAlerts, withRating bool) ([]Group, error) {
	rows, err := s.DB.QueryContext(ctx, q, from, to, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		var g Group
		dst := []any{&g.Name, &g.Spend, &g.Lines}
		if withAlerts {
			dst = append(dst, &g.Alerts)
		}
		if withRating {
			dst = append(dst, &g.Rating)
		}
		if err := rows.Scan(dst...); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) Report(ctx context.Context, month string) (Report, error) {
	var r Report
	month, from, to, err := s.monthRange(month)
	if err != nil {
		return r, err
	}
	r.Month = month
	if r.Spend, err = s.spend(ctx, from, to); err != nil {
		return r, err
	}
	if r.PrevSpend, err = s.spend(ctx, from.AddDate(0, -1, 0), from); err != nil {
		return r, err
	}
	if r.PrevSpend > 0 {
		v := math.Round(float64(r.Spend-r.PrevSpend)*10000/float64(r.PrevSpend)) / 100
		r.ChangePct = &v
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM material_requests WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM material_requests WHERE status = 'done' AND closed_at >= $1 AND closed_at < $2),
		(SELECT count(*) FROM material_requests WHERE status IN ('new','approval','buying')),
		(SELECT count(*) FROM purchase_alerts WHERE month = $3),
		(SELECT count(*) FROM purchase_alerts WHERE month = $3 AND justification IS NULL),
		-- مراجعة 12-04: «چان ممكن نوفّر» من الشراء الفعلي بس، وبلا عد مرتين (عرض أرخص يحسب بس إذا طلبه تم وما بيه تنبيه بند)
		(SELECT COALESCE(sum(a.diff), 0) FROM purchase_alerts a WHERE a.month = $3 AND (a.kind = 'over_standard'
			-- مراجعة 12-04 (ثانية): الطلب انشرى كامل (مو «سكّر الباقي») وباختيار نفس الجولة (التسعير الجديد بالأرخص يلغي تنبيه القديم)
			OR (a.kind = 'cheaper_quote' AND EXISTS (SELECT 1 FROM material_requests r WHERE r.id = a.request_id AND r.status = 'done' AND r.priced_total = a.actual
				AND NOT EXISTS (SELECT 1 FROM material_lines l WHERE l.request_id = r.id AND (NOT l.done OR l.provided_qty < l.qty)))
				AND NOT EXISTS (SELECT 1 FROM purchase_alerts b WHERE b.request_id = a.request_id AND b.kind = 'over_standard'))))`, from, to, month).
		Scan(&r.Requests, &r.Done, &r.OpenNow, &r.Alerts, &r.Unjustified, &r.CouldSave); err != nil {
		return r, err
	}
	if r.ByCategory, err = s.groups(ctx, `SELECT CASE WHEN l.product_id IS NULL THEN 'نص حر (مو بالكتالوج)' ELSE COALESCE(c.name_ar, 'بلا صنف') END, `+spendExpr+`, count(*)::int
		FROM material_lines l LEFT JOIN stock_products p ON p.id = l.product_id LEFT JOIN settings_items c ON c.id = p.category_id
		WHERE l.done AND l.done_at >= $1 AND l.done_at < $2 AND $3 <> '' GROUP BY 1 ORDER BY 2 DESC`, from, to, month, false, false); err != nil {
		return r, err
	}
	if r.BySupplier, err = s.groups(ctx, `SELECT sp.name_ar, `+spendExpr+`, count(*)::int,
		(SELECT count(*)::int FROM purchase_alerts a WHERE a.supplier_id = sp.id AND a.month = $3),
		(SELECT round(avg((x.price + x.quality + x.speed + x.commitment + x.dealing) / 5.0), 2)::float8 FROM supplier_ratings x WHERE x.supplier_id = sp.id)
		FROM material_lines l JOIN suppliers sp ON sp.id = l.provided_supplier
		WHERE l.done AND l.done_at >= $1 AND l.done_at < $2 GROUP BY sp.id, sp.name_ar ORDER BY 2 DESC`, from, to, month, true, true); err != nil {
		return r, err
	}
	r.ByBuyer, err = s.groups(ctx, `SELECT a.display_name, `+spendExpr+`, count(*)::int,
		(SELECT count(*)::int FROM purchase_alerts x WHERE x.buyer_id = a.id AND x.month = $3)
		FROM material_lines l JOIN accounts a ON a.id = l.done_by
		WHERE l.done AND l.done_at >= $1 AND l.done_at < $2 GROUP BY a.id, a.display_name ORDER BY 2 DESC`, from, to, month, true, false)
	return r, err
}

// Export الإكسل: الملخص، حسب الصنف والمورد والمشتري، المشتريات سطر سطر، والتنبيهات.
func (s *Service) Export(ctx context.Context, month string) (string, []xlsx.Sheet, error) {
	r, err := s.Report(ctx, month)
	if err != nil {
		return "", nil, err
	}
	_, from, to, _ := s.monthRange(r.Month)
	change := any(nil)
	if r.ChangePct != nil {
		change = *r.ChangePct
	}
	sum := xlsx.Sheet{Name: "الملخص", Header: []string{"البند", "القيمة"}, Rows: [][]any{
		{"الشهر", r.Month}, {"المصروف (دينار)", r.Spend}, {"الشهر السابق (دينار)", r.PrevSpend}, {"التغيير ٪", change},
		{"چان ممكن نوفّر (دينار)", r.CouldSave}, {"طلبات انفتحت", r.Requests}, {"طلبات تمّت", r.Done}, {"مفتوحة هسه", r.OpenNow},
		{"تنبيهات الرقابة", r.Alerts}, {"منها بلا تبرير", r.Unjustified},
	}}
	grp := func(name string, gs []Group, extra bool) xlsx.Sheet {
		h := []string{"الاسم", "المصروف (دينار)", "عدد المواد"}
		if extra {
			h = append(h, "تنبيهات")
		}
		sh := xlsx.Sheet{Name: name, Header: h}
		for _, g := range gs {
			row := []any{g.Name, g.Spend, g.Lines}
			if extra {
				row = append(row, g.Alerts)
			}
			sh.Rows = append(sh.Rows, row)
		}
		return sh
	}
	lines := xlsx.Sheet{Name: "المشتريات", Header: []string{"التاريخ", "الطلب", "المادة", "الكمية", "سعر الوحدة", "المجموع", "المورد", "المشتري"}}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.done_at, r.code, l.description, l.provided_qty::float8, l.provided_price, round(l.provided_qty * l.provided_price)::bigint, sp.name_ar, a.display_name
		FROM material_lines l JOIN material_requests r ON r.id = l.request_id JOIN suppliers sp ON sp.id = l.provided_supplier JOIN accounts a ON a.id = l.done_by
		WHERE l.done AND l.done_at >= $1 AND l.done_at < $2 ORDER BY l.done_at`, from, to)
	if err != nil {
		return "", nil, err
	}
	for rows.Next() {
		var at time.Time
		var code, item, sup, buyer string
		var qty float64
		var price, total int64
		if err := rows.Scan(&at, &code, &item, &qty, &price, &total, &sup, &buyer); err != nil {
			rows.Close()
			return "", nil, err
		}
		lines.Rows = append(lines.Rows, []any{at.In(clock.Baghdad).Format("2006-01-02 15:04"), code, item, qty, price, total, sup, buyer})
	}
	rows.Close()
	al, err := s.Alerts(ctx, r.Month, false, "")
	if err != nil {
		return "", nil, err
	}
	alerts := xlsx.Sheet{Name: "التنبيهات", Header: []string{"التاريخ", "النوع", "الطلب", "المادة", "المشتري", "المورد", "المتوقع", "الفعلي", "الفرق (دينار)", "٪", "التبرير"}}
	for _, a := range al {
		alerts.Rows = append(alerts.Rows, []any{a.CreatedAt.In(clock.Baghdad).Format("2006-01-02"), a.KindAr, deref(a.Request), deref(a.Item), a.Buyer, a.Supplier,
			derefN(a.Expected), derefN(a.Actual), a.Diff, a.Pct, deref(a.Justification)})
	}
	return r.Month, []xlsx.Sheet{sum, grp("حسب الصنف", r.ByCategory, false), grp("حسب المورد", r.BySupplier, true), grp("حسب المشتري", r.ByBuyer, true), lines, alerts}, nil
}

func deref(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefN(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
