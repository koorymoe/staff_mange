package pm

// ═══ المسار الحرج (CPM) والتوقع من الواقع (12-10، المرحلة د) ═══
//
// كل مرحلة إلها مدة (من المخطط) وسابقة وحدة (نهاية ← بداية، FS). الحساب «من اليوم»:
//   - المرحلة المخلّصة ثابتة على تواريخها الفعلية.
//   - الشغّالة: تخلص بعد ما يخلص الباقي من مدتها من اليوم (المدة × (1 − الإنجاز)).
//   - اللي ما بدت: تبدي بأبعد شي من (بدايتها المخططة، اليوم، نهاية سابقتها + 1).
// الرجعة (backward pass) من نهاية المشروع المتوقعة تطلّع الفسحة (float) لكل مرحلة،
// واللي فسحتها صفر وما مخلّصة = على المسار الحرج: أي يوم تأخير بيها = يوم تأخير بالمشروع كله.
// الحلقات (أ سابقة ب وب سابقة أ) ما تكسر الحساب: السابقة اللي تسوي حلقة تنهمل وتنعلّم.

import (
	"math"
	"sort"
	"time"
)

// CpmTask مدخل المرحلة.
type CpmTask struct {
	ID           string
	Name         string
	Pred         string // فارغ = بلا سابقة
	PlannedStart time.Time
	PlannedEnd   time.Time
	ActualStart  *time.Time
	ActualEnd    *time.Time
	Progress     int
}

// CpmRow نتيجة المرحلة.
type CpmRow struct {
	ID            string `json:"id"`
	ForecastStart string `json:"forecastStart"`
	ForecastEnd   string `json:"forecastEnd"`
	Float         int    `json:"float"`    // أيام فسحة قبل ما تأخّر المشروع
	Critical      bool   `json:"critical"` // على المسار الحرج
	Slip          int    `json:"slip"`     // التوقع − المخطط (موجب = متأخرة)
	Done          bool   `json:"done"`
	Cycle         bool   `json:"cycle"` // سابقتها تسوي حلقة فانهملت
}

// CpmResult النتيجة الكلية.
type CpmResult struct {
	Rows           []CpmRow `json:"rows"`
	PlannedFinish  string   `json:"plannedFinish"`
	ForecastFinish string   `json:"forecastFinish"`
	SlipDays       int      `json:"slipDays"`
	CriticalPath   []string `json:"criticalPath"` // أسماء المراحل بالترتيب
}

func dOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
func days(a, b time.Time) int { return int(math.Round(dOnly(b).Sub(dOnly(a)).Hours() / 24)) }
func ymd(t time.Time) string  { return t.Format("2006-01-02") }

// Cpm يحسب التوقع والمسار الحرج. ترتيب الصفوف = ترتيب المدخل.
func Cpm(tasks []CpmTask, today time.Time) CpmResult {
	today = dOnly(today)
	n := len(tasks)
	res := CpmResult{Rows: make([]CpmRow, n), CriticalPath: []string{}}
	if n == 0 {
		return res
	}
	idx := map[string]int{}
	for i, t := range tasks {
		idx[t.ID] = i
	}
	pred := make([]int, n)
	for i, t := range tasks {
		pred[i] = -1
		if j, ok := idx[t.Pred]; ok && j != i {
			pred[i] = j
		}
	}
	// كسر الحلقات: نمشي السلسلة من كل مرحلة، وإذا رجعنا لنفسها نشيل سابقتها.
	for i := range tasks {
		seen := map[int]bool{i: true}
		for j := pred[i]; j >= 0; j = pred[j] {
			if seen[j] {
				res.Rows[i].Cycle = true
				pred[i] = -1
				break
			}
			seen[j] = true
		}
	}
	es, ef := make([]time.Time, n), make([]time.Time, n)
	state := make([]int, n) // 0 ما محسوبة، 1 محسوبة
	var forward func(i int)
	forward = func(i int) {
		if state[i] == 1 {
			return
		}
		t := tasks[i]
		dur := days(t.PlannedStart, t.PlannedEnd) + 1
		switch {
		case t.Progress >= 100 && t.ActualEnd != nil:
			es[i] = dOnly(t.PlannedStart)
			if t.ActualStart != nil {
				es[i] = dOnly(*t.ActualStart)
			}
			ef[i] = dOnly(*t.ActualEnd)
			res.Rows[i].Done = true
		case t.ActualStart != nil:
			es[i] = dOnly(*t.ActualStart)
			left := int(math.Ceil(float64(dur) * float64(100-t.Progress) / 100))
			if left < 1 {
				left = 1
			}
			ef[i] = today.Add(time.Duration(left-1) * day)
			if ef[i].Before(es[i]) {
				ef[i] = es[i]
			}
		default:
			start := dOnly(t.PlannedStart)
			if start.Before(today) {
				start = today
			}
			if p := pred[i]; p >= 0 {
				forward(p)
				if nx := ef[p].Add(day); nx.After(start) {
					start = nx
				}
			}
			es[i] = start
			ef[i] = start.Add(time.Duration(dur-1) * day)
		}
		state[i] = 1
	}
	for i := range tasks {
		forward(i)
	}
	finish, planned := ef[0], dOnly(tasks[0].PlannedEnd)
	for i, t := range tasks {
		if ef[i].After(finish) {
			finish = ef[i]
		}
		if pe := dOnly(t.PlannedEnd); pe.After(planned) {
			planned = pe
		}
	}
	// الرجعة: أبعد نهاية مسموحة لكل مرحلة = أقرب بداية متأخرة لتوابعها − 1، أو نهاية المشروع.
	succ := make([][]int, n)
	for i, p := range pred {
		if p >= 0 {
			succ[p] = append(succ[p], i)
		}
	}
	lf := make([]time.Time, n)
	done := make([]bool, n)
	var backward func(i int) time.Time
	backward = func(i int) time.Time {
		if done[i] {
			return lf[i]
		}
		l := finish
		for _, s := range succ[i] {
			ls := backward(s).Add(-time.Duration(days(es[s], ef[s])) * day)
			if c := ls.Add(-day); c.Before(l) {
				l = c
			}
		}
		lf[i], done[i] = l, true
		return l
	}
	for i := range tasks {
		backward(i)
	}
	for i, t := range tasks {
		r := &res.Rows[i]
		r.ID, r.ForecastStart, r.ForecastEnd = t.ID, ymd(es[i]), ymd(ef[i])
		r.Slip = days(t.PlannedEnd, ef[i])
		if !r.Done {
			r.Float = days(ef[i], lf[i])
			if r.Float < 0 {
				r.Float = 0
			}
			r.Critical = r.Float == 0
		}
	}
	// المسار الحرج بالترتيب الزمني.
	crit := []int{}
	for i := range tasks {
		if res.Rows[i].Critical {
			crit = append(crit, i)
		}
	}
	sort.SliceStable(crit, func(a, b int) bool { return es[crit[a]].Before(es[crit[b]]) })
	for _, i := range crit {
		res.CriticalPath = append(res.CriticalPath, tasks[i].Name)
	}
	res.PlannedFinish, res.ForecastFinish, res.SlipDays = ymd(planned), ymd(finish), days(planned, finish)
	return res
}
