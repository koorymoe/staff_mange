package finance

import (
	"context"
	"time"
)

// ═══ ٦.٣ «🔎 فحص الأرقام» — للمالك ═══

type CheckItem struct {
	Ref    string     `json:"ref"`    // رقم الحجز أو الفاتورة أو المشروع
	Detail string     `json:"detail"` // شنو الغريب
	Amount *int64     `json:"amount,omitempty"`
	At     *time.Time `json:"at,omitempty"`
}

type CheckGroup struct {
	Key   string      `json:"key"`
	Title string      `json:"title"`
	Items []CheckItem `json:"items"`
}

// Checks كل فحص سطر SQL واضح — الرقم يرجع لقاعدة. ١٠٠ لكل فحص.
func (s *Service) Checks(ctx context.Context) ([]CheckGroup, error) {
	checks := []struct{ key, title, sql string }{
		{"done_no_invoice", "منجز بلا فاتورة (ورقه ما انسلّم)",
			`SELECT b.code, 'منجز من ' || to_char(b.done_at AT TIME ZONE 'Asia/Baghdad', 'YYYY-MM-DD'), NULL::bigint, b.done_at
			 FROM bookings b WHERE b.status = 'done' AND b.invoice_no IS NULL
			 UNION ALL -- C44 جولة ٣: رقم مكتوب قبل الإصلاح بلا ولا حرف أو رقم (رموز مخفية) = بلا فاتورة
			 SELECT b.code, 'رقم الفاتورة فارغ (رموز مخفية بس)', NULL::bigint, b.done_at FROM bookings b WHERE b.invoice_no IS NOT NULL AND invoice_key(b.invoice_no) = ''
			 UNION ALL
			 SELECT b.code, 'رقم الفاتورة المعتمد فارغ (رموز مخفية بس)', NULL::bigint, ba.approved_at FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id
			 WHERE ba.status = 'approved' AND ba.invoice_no IS NOT NULL AND invoice_key(ba.invoice_no) = ''
			 ORDER BY 4 NULLS LAST LIMIT 100`},
		// مراجعة الهجوم C44: المصدرين سوا (ورق الحجز + رقم الاعتماد)، بنفس مفتاح المقارنة invoice_key (migrations_e.go)
		{"duplicate_invoice", "رقم فاتورة مكرر على أكثر من حجز",
			`SELECT min(x.raw), string_agg(DISTINCT x.code, '، ' ORDER BY x.code), NULL::bigint, NULL::timestamptz FROM (
			   SELECT btrim(b.invoice_no) AS raw, b.id, b.code FROM bookings b WHERE b.invoice_no IS NOT NULL
			   UNION SELECT btrim(ba.invoice_no), b.id, b.code FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id WHERE ba.status = 'approved' AND ba.invoice_no IS NOT NULL
			 ) x WHERE invoice_key(x.raw) <> '' GROUP BY invoice_key(x.raw) HAVING count(DISTINCT x.id) > 1 LIMIT 100`},
		{"invoice_over_received", "الفاتورة أكبر من المستلم بأكثر من 10٪ (المعتمد العادي)",
			`SELECT b.code, 'المتوقع ' || ba.expected || ' · المستلم ' || ba.received, ba.expected - ba.received, ba.approved_at
			 FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id
			 WHERE ba.status = 'approved' AND ba.kind = 'normal' AND ba.expected * 10 > ba.received * 11 ORDER BY ba.approved_at DESC LIMIT 100`},
		// مراجعة الهجوم L30: العكس هم — المستلم أكبر من المتوقع بأكثر من 10٪ (يمكن دفع زايد، يمكن رقم غلط)
		{"received_over_expected", "المستلم أكبر من المتوقع بأكثر من 10٪ (المعتمد)",
			`SELECT b.code, 'المتوقع ' || ba.expected || ' · المستلم ' || ba.received, ba.received - ba.expected, ba.approved_at
			 FROM booking_audits ba JOIN bookings b ON b.id = ba.booking_id
			 WHERE ba.status = 'approved' AND ba.received * 10 > ba.expected * 11 ORDER BY ba.approved_at DESC LIMIT 100`},
		{"no_crew", "حجز بفاتورة أو منجز بلا كادر",
			`SELECT b.code, COALESCE('فاتورة ' || b.invoice_no, 'منجز'), NULL::bigint, b.done_at FROM bookings b
			 WHERE (b.status = 'done' OR (b.status = 'closed' AND b.invoice_no IS NOT NULL))
			   AND NOT EXISTS (SELECT 1 FROM booking_crew k WHERE k.booking_id = b.id AND k.removed_at IS NULL) LIMIT 100`},
		{"cancelled_payments", "دفعات ملغية (آجل ومشاريع)",
			`SELECT * FROM (
			   SELECT b.code AS ref, 'دفعة آجل ملغية: ' || p.reason AS detail, p.amount AS amount, p.at AS at FROM credit_payments p JOIN credits c ON c.id = p.credit_id JOIN bookings b ON b.id = c.booking_id WHERE p.status = 'cancelled'
			   UNION ALL
			   SELECT pr.code, 'دفعة مشروع ملغية: ' || y.reason, y.amount, y.decided_at FROM project_payments y JOIN projects pr ON pr.id = y.project_id WHERE y.status = 'cancelled'
			 ) x ORDER BY at DESC LIMIT 100`},
		// القديم «المكرر المحتمل» بسجل دفعات المشاريع: نفس المشروع ونفس المبلغ خلال 3 أيام (مو ملغية)
		{"duplicate_project_payment", "دفعة مشروع مكررة محتملة (نفس المبلغ خلال 3 أيام)",
			`SELECT pr.code, 'دفعتين بنفس المبلغ: ' || to_char(x.prev_on, 'YYYY-MM-DD') || ' و' || to_char(x.paid_on, 'YYYY-MM-DD'), x.amount, x.recorded_at
			 FROM (SELECT y.project_id, y.amount, y.paid_on, y.recorded_at,
			         lag(y.paid_on) OVER (PARTITION BY y.project_id, y.amount ORDER BY y.paid_on, y.recorded_at, y.id) AS prev_on
			       FROM project_payments y WHERE y.status <> 'cancelled') x
			 JOIN projects pr ON pr.id = x.project_id
			 WHERE x.prev_on IS NOT NULL AND x.paid_on - x.prev_on <= 3 ORDER BY x.recorded_at DESC LIMIT 100`},
	}
	out := []CheckGroup{}
	for _, c := range checks {
		rows, err := s.DB.QueryContext(ctx, c.sql)
		if err != nil {
			return nil, err
		}
		g := CheckGroup{Key: c.key, Title: c.title, Items: []CheckItem{}}
		for rows.Next() {
			var it CheckItem
			if err := rows.Scan(&it.Ref, &it.Detail, &it.Amount, &it.At); err != nil {
				rows.Close()
				return nil, err
			}
			g.Items = append(g.Items, it)
		}
		rows.Close()
		out = append(out, g)
	}
	return out, nil
}
