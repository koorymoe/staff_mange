// Package pm حسابات مشاريع مركز القيادة (12-10 طلب ع): القيمة المكتسبة، الصحة، والإنذارات.
//
// كلها دوال صافية — تاخذ أرقام المشروع وتاريخ اليوم وترجّع المؤشرات. ماكو قاعدة ولا وقت
// من الساعة جوه، حتى الاختبار يثبّت التاريخ ويتأكد من كل رقم.
//
// المصطلحات (مثل PMBOK):
//
//	BAC  الميزانية = مجموع (الكمية × كلفة الوحدة) بجدول الكميات
//	PV   القيمة المخططة لهذا اليوم = BAC × نسبة المخطط
//	EV   القيمة المكتسبة = BAC × نسبة الإنجاز الفعلية
//	AC   الكلفة الفعلية = مجموع المصاريف غير الملغاة
//	SPI  = EV / PV  (أقل من 1 = متأخر)
//	CPI  = EV / AC  (أقل من 1 = صارف أكثر من المنجز)
//	EAC  الكلفة المتوقعة عند الإنجاز = BAC / CPI
package pm

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Task مرحلة بالجدول.
type Task struct {
	ID           string
	Name         string
	Weight       float64
	PlannedStart time.Time
	PlannedEnd   time.Time
	Progress     int // 0..100
}

// Boq بند بجدول الكميات.
type Boq struct {
	Qty, DoneQty, UnitCost, UnitPrice float64
}

// Billing دفعة من الزبون.
type Billing struct {
	Amount, PaidAmount float64
	Status             string // planned | invoiced | paid
	DueDate            *time.Time
}

// Change أمر تغييري.
type Change struct {
	Amount float64
	Days   int
	Status string
}

// Risk خطر أو مشكلة مفتوحة.
type Risk struct {
	Title               string
	Probability, Impact int
	Open                bool
}

// Input كل شي يحتاجه الحساب.
type Input struct {
	Today         time.Time
	Status        string
	HandedOver    bool // المشروع انسلّم للزبون: إنذارات الجدول (SPI والمراحل المتأخرة) ما إلها معنى بعد
	ContractValue float64
	RetentionPct  float64
	Start, End    *time.Time
	Tasks         []Task
	Boq           []Boq
	CostTotal     float64
	Billings      []Billing
	Changes       []Change
	Risks         []Risk
}

// Alert إنذار بسببه — level: danger | warn.
type Alert struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Metrics المؤشرات. الأرقام اللي ما تنحسب (مثلاً CPI بلا مصاريف) تبقى nil — مو صفر، لأن الصفر معلومة غلط.
type Metrics struct {
	PlannedPct      float64  `json:"plannedPct"`
	ActualPct       float64  `json:"actualPct"`
	BAC             float64  `json:"bac"`
	SellBOQ         float64  `json:"sellBoq"`
	PV              float64  `json:"pv"`
	EV              float64  `json:"ev"`
	AC              float64  `json:"ac"`
	SPI             *float64 `json:"spi"`
	CPI             *float64 `json:"cpi"`
	EAC             *float64 `json:"eac"`
	RevisedContract float64  `json:"revisedContract"`
	ChangesApproved float64  `json:"changesApproved"`
	ChangesPending  int      `json:"changesPending"`
	ExtraDays       int      `json:"extraDays"`
	RevisedEnd      *string  `json:"revisedEnd"`
	ForecastEnd     *string  `json:"forecastEnd"`
	DelayDays       int      `json:"delayDays"`
	ForecastCost    float64  `json:"forecastCost"`
	ForecastProfit  float64  `json:"forecastProfit"`
	ForecastMargin  *float64 `json:"forecastMargin"`
	Billed          float64  `json:"billed"`
	Collected       float64  `json:"collected"`
	Receivable      float64  `json:"receivable"`
	Unbilled        float64  `json:"unbilled"`
	CashPosition    float64  `json:"cashPosition"`
	Retention       float64  `json:"retention"`
	OverdueTasks    int      `json:"overdueTasks"`
	OverdueBillings int      `json:"overdueBillings"`
	OpenRisks       int      `json:"openRisks"`
	HighRisks       int      `json:"highRisks"`
	Health          string   `json:"health"` // green | amber | red | idle
	Alerts          []Alert  `json:"alerts"`
}

const day = 24 * time.Hour

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// plannedFrac نسبة المخطط لمدة [s,e] بيوم t: صفر قبلها، واحد بعدها، وخطي بينهن (اليوم الأخير ينحسب).
func plannedFrac(s, e, t time.Time) float64 {
	s, e, t = dayOf(s), dayOf(e), dayOf(t)
	if t.Before(s) {
		return 0
	}
	if !t.Before(e) {
		return 1
	}
	total := e.Sub(s).Hours()/24 + 1
	done := t.Sub(s).Hours()/24 + 1
	return done / total
}

func ptr(v float64) *float64   { r := math.Round(v*1000) / 1000; return &r }
func dstr(t time.Time) *string { s := t.Format("2006-01-02"); return &s }

// Compute يحسب كل المؤشرات.
func Compute(in Input) Metrics {
	m := Metrics{Alerts: []Alert{}}
	today := dayOf(in.Today)

	// ═══ الجدول: نسبة المخطط والفعلي ═══
	var wSum, wPlan, wDone float64
	for _, t := range in.Tasks {
		w := t.Weight
		if w <= 0 {
			continue
		}
		wSum += w
		wPlan += w * plannedFrac(t.PlannedStart, t.PlannedEnd, today)
		wDone += w * float64(t.Progress) / 100
		if dayOf(t.PlannedEnd).Before(today) && t.Progress < 100 {
			m.OverdueTasks++
		}
	}
	// جدول الكميات: الأساس، وإذا ماكو مراحل الإنجاز منه
	var boqDone float64
	for _, b := range in.Boq {
		m.BAC += b.Qty * b.UnitCost
		m.SellBOQ += b.Qty * b.UnitPrice
		boqDone += math.Min(b.DoneQty, b.Qty) * b.UnitCost
	}
	switch {
	case wSum > 0:
		m.PlannedPct = wPlan / wSum
		m.ActualPct = wDone / wSum
	default:
		if m.BAC > 0 {
			m.ActualPct = boqDone / m.BAC
		}
		if in.Start != nil && in.End != nil {
			m.PlannedPct = plannedFrac(*in.Start, *in.End, today)
		}
	}

	m.AC = in.CostTotal
	m.PV = m.BAC * m.PlannedPct
	m.EV = m.BAC * m.ActualPct
	if m.PlannedPct > 0 {
		m.SPI = ptr(m.ActualPct / m.PlannedPct)
	}
	if m.AC > 0 && m.BAC > 0 {
		m.CPI = ptr(m.EV / m.AC)
		if *m.CPI > 0 {
			m.EAC = ptr(m.BAC / *m.CPI)
		}
	}

	// ═══ العقد والأوامر التغييرية ═══
	for _, c := range in.Changes {
		switch c.Status {
		case "approved":
			m.ChangesApproved += c.Amount
			m.ExtraDays += c.Days
		case "pending":
			m.ChangesPending++
		}
	}
	m.RevisedContract = in.ContractValue + m.ChangesApproved
	m.Retention = m.RevisedContract * in.RetentionPct / 100
	if in.End != nil {
		re := dayOf(*in.End).Add(time.Duration(m.ExtraDays) * day)
		m.RevisedEnd = dstr(re)
		// التاريخ المتوقع: المدة على سرعة الإنجاز (SPI). بلا SPI أو بعد الإنجاز = المعدّل.
		fe := re
		if in.Start != nil && m.SPI != nil && *m.SPI > 0 && m.ActualPct < 1 && *m.SPI < 1 {
			dur := re.Sub(dayOf(*in.Start)).Hours() / 24
			fe = dayOf(*in.Start).Add(time.Duration(math.Ceil(dur / *m.SPI)) * day)
		}
		m.ForecastEnd = dstr(fe)
		if d := int(fe.Sub(re).Hours() / 24); d > 0 {
			m.DelayDays = d
		}
	}

	// ═══ الكلفة والربح المتوقع ═══
	m.ForecastCost = m.BAC
	if m.EAC != nil {
		m.ForecastCost = *m.EAC
	}
	if m.ForecastCost < m.AC {
		m.ForecastCost = m.AC
	}
	m.ForecastProfit = m.RevisedContract - m.ForecastCost
	if m.RevisedContract > 0 && m.ForecastCost > 0 {
		m.ForecastMargin = ptr(m.ForecastProfit / m.RevisedContract)
	}

	// ═══ الفلوس ═══
	for _, b := range in.Billings {
		if b.Status == "invoiced" || b.Status == "paid" {
			m.Billed += b.Amount
		}
		m.Collected += b.PaidAmount
		if b.Status != "paid" && b.DueDate != nil && dayOf(*b.DueDate).Before(today) {
			m.OverdueBillings++
		}
	}
	m.Receivable = m.Billed - m.Collected
	m.Unbilled = math.Max(0, m.RevisedContract-m.Billed)
	m.CashPosition = m.Collected - m.AC

	// ═══ المخاطر ═══
	var high []string
	for _, r := range in.Risks {
		if !r.Open {
			continue
		}
		m.OpenRisks++
		if r.Probability*r.Impact >= 15 {
			m.HighRisks++
			high = append(high, r.Title)
		}
	}
	sort.Strings(high)

	// ═══ الصحة والإنذارات ═══
	red, amber := false, false
	add := func(level, text string) {
		m.Alerts = append(m.Alerts, Alert{level, text})
		if level == "danger" {
			red = true
		} else {
			amber = true
		}
	}
	if m.SPI != nil && !in.HandedOver {
		switch {
		case *m.SPI < 0.85:
			add("danger", fmt.Sprintf("متأخر بالجدول: المنجز %.0f%% والمفروض %.0f%% (SPI %.2f)", m.ActualPct*100, m.PlannedPct*100, *m.SPI))
		case *m.SPI < 0.95:
			add("warn", fmt.Sprintf("تأخير خفيف: المنجز %.0f%% والمفروض %.0f%%", m.ActualPct*100, m.PlannedPct*100))
		}
	}
	if m.CPI != nil {
		switch {
		case *m.CPI < 0.9:
			add("danger", fmt.Sprintf("الكلفة طالعة أكثر من المنجز (CPI %.2f) — الكلفة المتوقعة %s", *m.CPI, money(m.ForecastCost)))
		case *m.CPI < 0.97:
			add("warn", fmt.Sprintf("الكلفة تميل للزيادة (CPI %.2f)", *m.CPI))
		}
	}
	if m.RevisedContract > 0 && m.ForecastProfit < 0 {
		add("danger", "الربح المتوقع بالسالب: "+money(m.ForecastProfit))
	}
	if m.OverdueTasks > 0 && !in.HandedOver {
		add("warn", fmt.Sprintf("%d مرحلة فات موعدها وما خلصت", m.OverdueTasks))
	}
	if m.OverdueBillings > 0 {
		add("danger", fmt.Sprintf("%d دفعة فات موعدها وما استلمناها", m.OverdueBillings))
	}
	for _, h := range high {
		add("danger", "خطر عالي مفتوح: "+h)
	}
	if m.ChangesPending > 0 {
		add("warn", fmt.Sprintf("%d أمر تغييري ينتظر قرار", m.ChangesPending))
	}
	if m.CashPosition < 0 && m.AC > 0 {
		add("warn", "صارفين أكثر من المستلم بـ"+money(-m.CashPosition))
	}

	switch {
	case in.Status == "lead" || in.Status == "tender" || in.Status == "closed" || in.Status == "cancelled":
		m.Health = "idle"
	case red:
		m.Health = "red"
	case amber:
		m.Health = "amber"
	default:
		m.Health = "green"
	}
	return m
}

// money يكتب المبلغ بالدينار بفواصل.
func money(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	out := []byte{}
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	if neg {
		return "-" + string(out) + " د.ع"
	}
	return string(out) + " د.ع"
}
