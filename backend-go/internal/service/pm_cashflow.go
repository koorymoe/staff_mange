package service

// ═══ 💵 مركز القيادة ← التدفق النقدي (الموجة الثانية، الوحدة ٢٥) ═══
// قراءة فقط، بلا جدول جديد: كل الأرقام من السجلات الموجودة، وما ينحسب شي مفترض.
//   الداخل الفعلي: المستلم من دفعات الزبون (بتاريخ آخر استلام للدفعة) + إيصالات أقساط البيع.
//   الخارج الفعلي: المصاريف المسجلة (ومنها صرف مستخلصات الباطن والمعدات).
//   الداخل المتوقع: باقي دفعات الزبون غير المستلمة بتاريخ استحقاقها + باقي أقساط البيع بتاريخها
//                   (قسط المرحلة: يوم إنجازها، وإذا ما خلصت فنهايتها المخططة بالجدول).
//   الخارج الملتزم به: مستخلصات الباطن المعتمدة غير المصروفة (مستحقة الآن).
//   بلا تاريخ: دفعات بلا تاريخ استحقاق، وقيمة عقود الباطن اللي بعد ما انستخلصت.
// المشروع = مشروع واحد؛ بدونه = كل المشاريع غير المؤرشفة.

import (
	"sort"
	"time"
)

type PmCashMonth struct {
	Month      string  `json:"month"` // YYYY-MM
	InActual   float64 `json:"inActual"`
	OutActual  float64 `json:"outActual"`
	InExpected float64 `json:"inExpected"`
	OutDue     float64 `json:"outDue"`
}

type PmCashItem struct {
	ProjectID   string  `db:"pid" json:"projectId"`
	ProjectName string  `db:"pname" json:"projectName"`
	Date        *string `db:"d" json:"date"`
	Dir         string  `db:"dir" json:"dir"` // in | out
	Actual      bool    `db:"actual" json:"-"`
	Amount      float64 `db:"amt" json:"amount"`
	Source      string  `db:"src" json:"source"` // billing | sale | cost | cert | supplier
	Label       string  `db:"label" json:"label"`
	LateDays    int     `json:"lateDays"`
}

type PmCashTotals struct {
	InToDate      float64 `json:"inToDate"`
	OutToDate     float64 `json:"outToDate"`
	Net           float64 `json:"net"`
	OverdueIn     float64 `json:"overdueIn"`     // داخل متوقع فات تاريخه وما انستلم
	PayableNow    float64 `json:"payableNow"`    // مستخلصات باطن معتمدة غير مصروفة وفواتير موردين حلّ موعدها
	Next90In      float64 `json:"next90In"`      // داخل متوقع خلال 90 يوماً (غير المتأخر)
	UndatedIn     float64 `json:"undatedIn"`     // داخل متوقع بلا تاريخ
	LaterIn       float64 `json:"laterIn"`       // داخل متوقع بعد نافذة الأشهر
	SubsRemaining float64 `json:"subsRemaining"` // قيمة عقود الباطن الفعّالة غير المستخلصة بعد
}

type PmCashFlow struct {
	Months   []PmCashMonth `json:"months"`
	Totals   PmCashTotals  `json:"totals"`
	Upcoming []PmCashItem  `json:"upcoming"` // المتأخر والمستحق خلال 90 يوماً، بالتاريخ
}

const pmCashBack, pmCashAhead = 6, 6

// فواتير الموردين: فواتير المشروع بفئة كلفة بس، لأن فاتورة أمر الشراء كلفتها تجي من صرف المواد.
const pmCashEvents = `
	SELECT b."projectId" AS pid, b."paidAt"::date AS d, 'in' AS dir, true AS actual, b."paidAmount"::float8 AS amt, 'billing' AS src, 'دفعة زبون: ' || b.title AS label
		FROM "PmBilling" b WHERE b."voidedAt" IS NULL AND b."paidAmount" > 0
	UNION ALL
	SELECT b."projectId", b."dueDate", 'in', false, (b.amount - b."paidAmount")::float8, 'billing', 'دفعة زبون: ' || b.title
		FROM "PmBilling" b WHERE b."voidedAt" IS NULL AND b.status <> 'paid' AND b.amount > b."paidAmount"
	UNION ALL
	SELECT u."projectId", r."paidOn", 'in', true, r.amount::float8, 'sale', 'قسط ' || s.code || ': ' || i.label
		FROM "PmSaleReceipt" r JOIN "PmSaleInstallment" i ON i.id = r."installmentId" JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId"
		WHERE r."voidedAt" IS NULL
	UNION ALL
	SELECT u."projectId", COALESCE(` + pmInstDue + `, t."plannedEnd"), 'in', false,
		(i.amount - COALESCE((SELECT SUM(x.amount) FROM "PmSaleReceipt" x WHERE x."installmentId" = i.id AND x."voidedAt" IS NULL), 0))::float8, 'sale', 'قسط ' || s.code || ': ' || i.label
		FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" JOIN "PmSaleUnit" u ON u.id = s."unitId" LEFT JOIN "PmTask" t ON t.id = i."taskId"
		WHERE i."voidedAt" IS NULL AND s.status = 'active'
	UNION ALL
	SELECT c."projectId", c."spentOn", 'out', true, c.amount::float8, 'cost', c.description
		FROM "PmCost" c WHERE c."voidedAt" IS NULL
	UNION ALL
	SELECT c."projectId", $1::date, 'out', false, (c.net - c."paidAmount")::float8, 'cert', 'مستخلص ' || sc.code || ' رقم ' || c.seq || ' — ' || pa.name
		FROM "PmCertificate" c JOIN "PmSubcontract" sc ON sc.id = c."subcontractId" JOIN "PmParty" pa ON pa.id = sc."partyId"
		WHERE c."voidedAt" IS NULL AND c.status = 'approved' AND c.net > c."paidAmount"
	UNION ALL
	SELECT i."projectId", i."dueDate", 'out', false, (i.amount - ` + pmSIPaid + `)::float8, 'supplier', 'فاتورة مورد SI-' || lpad(i.seq::text, 3, '0') || ' — ' || pa.name
		FROM "PmSupplierInvoice" i JOIN "PmParty" pa ON pa.id = i."partyId"
		WHERE i."voidedAt" IS NULL AND i."projectId" IS NOT NULL AND i.category IS NOT NULL AND i.amount > ` + pmSIPaid + ``

// CashFlow التدفق النقدي لمشروع (projectID) أو لكل المشاريع غير المؤرشفة (projectID فارغ).
func (s *PmService) CashFlow(projectID string) (*PmCashFlow, error) {
	if projectID != "" {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
	}
	today := s.Today()
	var items []PmCashItem
	if err := s.db.Select(&items, `SELECT e.pid, p.name AS pname, to_char(e.d, 'YYYY-MM-DD') AS d, e.dir, e.actual, e.amt, e.src, e.label
		FROM (`+pmCashEvents+`) e JOIN "PmProject" p ON p.id = e.pid
		WHERE p."archivedAt" IS NULL AND ($2 = '' OR e.pid = $2) AND e.amt > 0`, today, projectID); err != nil {
		return nil, err
	}
	out := &PmCashFlow{Upcoming: []PmCashItem{}}
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	idx := map[string]int{}
	for k := -pmCashBack; k <= pmCashAhead; k++ {
		m := first.AddDate(0, k, 0).Format("2006-01")
		idx[m] = len(out.Months)
		out.Months = append(out.Months, PmCashMonth{Month: m})
	}
	thisMonth := idx[first.Format("2006-01")]
	t := &out.Totals
	horizon := today.AddDate(0, 0, 90)
	for _, it := range items {
		var d time.Time
		if it.Date != nil {
			d, _ = time.Parse("2006-01-02", *it.Date)
		}
		mi, inWindow := -1, false
		if it.Date != nil {
			mi, inWindow = idx[d.Format("2006-01")]
		}
		switch {
		case it.Actual && it.Dir == "in":
			t.InToDate += it.Amount
			if inWindow {
				out.Months[mi].InActual += it.Amount
			}
		case it.Actual:
			t.OutToDate += it.Amount
			if inWindow {
				out.Months[mi].OutActual += it.Amount
			}
		case it.Dir == "out" && it.Date != nil && d.After(today): // فاتورة مورد موعدها جاي: بشهرها
			if inWindow {
				out.Months[mi].OutDue += it.Amount
			}
			if !d.After(horizon) {
				out.Upcoming = append(out.Upcoming, it)
			}
		case it.Dir == "out": // مستحق الآن (ومنه فاتورة مورد فات موعدها)
			if it.Date != nil && d.Before(today) {
				it.LateDays = int(today.Sub(d).Hours() / 24)
			}
			t.PayableNow += it.Amount
			out.Months[thisMonth].OutDue += it.Amount
			out.Upcoming = append(out.Upcoming, it)
		case it.Date == nil:
			t.UndatedIn += it.Amount
		case d.Before(today):
			t.OverdueIn += it.Amount
			it.LateDays = int(today.Sub(d).Hours() / 24)
			out.Months[thisMonth].InExpected += it.Amount // المتأخر يُنتظر الآن
			out.Upcoming = append(out.Upcoming, it)
		default:
			if inWindow {
				out.Months[mi].InExpected += it.Amount
			} else {
				t.LaterIn += it.Amount
			}
			if !d.After(horizon) {
				t.Next90In += it.Amount
				out.Upcoming = append(out.Upcoming, it)
			}
		}
	}
	t.Net = t.InToDate - t.OutToDate
	sort.SliceStable(out.Upcoming, func(i, j int) bool {
		a, b := out.Upcoming[i].Date, out.Upcoming[j].Date
		if *a != *b {
			return *a < *b
		}
		return out.Upcoming[i].Amount > out.Upcoming[j].Amount
	})
	if err := s.db.Get(&t.SubsRemaining, `SELECT COALESCE(SUM(GREATEST(0, sc.value - COALESCE((SELECT MAX(c."grossToDate") FROM "PmCertificate" c WHERE c."subcontractId" = sc.id AND c."voidedAt" IS NULL), 0))), 0)::float8
		FROM "PmSubcontract" sc JOIN "PmProject" p ON p.id = sc."projectId"
		WHERE sc.status = 'active' AND sc."archivedAt" IS NULL AND p."archivedAt" IS NULL AND ($1 = '' OR sc."projectId" = $1)`, projectID); err != nil {
		return nil, err
	}
	return out, nil
}
