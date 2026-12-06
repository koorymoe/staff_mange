package workflow

import (
	"context"
	"database/sql"
	"regexp"
	"sort"
	"sync"
)

// Outcome نتيجة الطلب اللي تنسلّم لتطبيقه.
type Outcome string

const (
	Approved  Outcome = "approved"
	Rejected  Outcome = "rejected"
	Withdrawn Outcome = "withdrawn"
)

// Flow مسار موافقة يسجّله تطبيقه بالكود (مثل «خصم على حجز» بتطبيق الحجوزات).
type Flow struct {
	Code        string `json:"code"` // app.verb — مثل bookings.discount
	App         string `json:"app"`
	LabelAr     string `json:"label"`
	AmountLabel string `json:"amountLabel,omitempty"` // «دينار»، «يوم»… فاضي = المسار بلا مبلغ
	// Against الطلب «باسم» صاحبه بس رقابةً عليه (فتحه غيره، مثل تصفية صندوقه): صاحبه ما يسحبه ولا يطلعله زر السحب.
	// اللي فتحه صاحبه بنفسه يسحبه عادي.
	Against bool `json:"-"`
	// OnClose ينادى **داخل نفس المعاملة** لما الطلب يتسكّر — التطبيق يغيّر حالة سجله هنا.
	// خطأ منه = القرار كله يرجع (الطلب يبقى مفتوح).
	OnClose func(ctx context.Context, tx *sql.Tx, r Request, o Outcome) error `json:"-"`
}

var (
	fmu    sync.RWMutex
	flows  = map[string]Flow{}
	flowRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

// RegisterFlow ينادى من init() بالتطبيق صاحب المسار. غلط = panic وقت التشغيل.
func RegisterFlow(f Flow) {
	if !flowRe.MatchString(f.Code) || f.App == "" || f.LabelAr == "" {
		panic("workflow: مسار ناقص أو بصيغة غلط: " + f.Code)
	}
	fmu.Lock()
	defer fmu.Unlock()
	if _, dup := flows[f.Code]; dup {
		panic("workflow: مسار مسجل مرتين: " + f.Code)
	}
	flows[f.Code] = f
}

func Flows() []Flow {
	fmu.RLock()
	defer fmu.RUnlock()
	out := make([]Flow, 0, len(flows))
	for _, f := range flows {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

func flowOf(code string) (Flow, bool) {
	fmu.RLock()
	defer fmu.RUnlock()
	f, ok := flows[code]
	return f, ok
}
