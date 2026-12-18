package service

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"staffmange-api/internal/repository"
)

// ═══ 💵 الحد اليومي بالدولار لكل وكيل (دازاي 10-23: «نتأكد ما يصرف فوك الحد») ═══
// كل نداء لهايكو يمر من NewAIClient: قبل ما يطلع الطلب نشوف شكد صرف الوكيل
// اليوم (بغداد). إذا وصل حده، الطلب ما يطلع أصلاً والميزة ترجع لقواعدها.
// الصرف يتحسب من جدول AiUsage (يبقى بعد إعادة التشغيل) + كل نداء جديد بالذاكرة.
// ⚠️ والضمان الأخير سقف الـWorkspace بالكونسول — هذا يمنع نوصله أصلاً.

const (
	AIAgentMatrix = "MATRIX"
	AIAgentIris   = "IRIS"
)

// ErrAIBudget الوكيل خلّص حده اليومي.
// (مراجعة 12-19) بلا «دولار» ولا «سقف»: نصه ممكن يوصل لموظف عادي عبر err.Error().
var ErrAIBudget = errors.New("الوكيل وصل حده لهذا اليوم — يرجع باچر")

var (
	aiBudgetMu    sync.Mutex
	aiBudgetUSD   = map[string]float64{}
	aiBudgetSpent = map[string]float64{}
	aiBudgetDay   string
)

// SetAIBudget الحد اليومي بالدولار لوكيل (٠ = بلا حد بالكود).
func SetAIBudget(agent string, usd float64) {
	aiBudgetMu.Lock()
	aiBudgetUSD[agent] = usd
	aiBudgetMu.Unlock()
}

func aiAgentOf(feature string) string {
	switch feature {
	case "SECRETARY":
		return AIAgentIris
	case "QUALITY_AGENT":
		return WaAgentQuality
	case "BOOKING_AGENT":
		return WaAgentBooking
	}
	return AIAgentMatrix
}

// aiBudgetRollLocked أول نداء بكل يوم يحمّل صرف اليوم من القاعدة.
func aiBudgetRollLocked() {
	day := time.Now().In(debriefLoc).Format("2006-01-02")
	if day == aiBudgetDay || aiUsageRepo == nil {
		return
	}
	rows, err := aiUsageRepo.Since(1)
	if err != nil {
		return
	}
	// الي انحسب بالذاكرة قبل التحميل ينحفظ أصلاً بالقاعدة (Add)، فنبدي من القاعدة.
	aiBudgetDay = day
	aiBudgetSpent = map[string]float64{}
	for _, r := range rows {
		aiBudgetSpent[aiAgentOf(r.Feature)] += usageCost(r)
	}
}

func aiBudgetAdd(feature, model string, u anthropic.Usage) {
	aiBudgetMu.Lock()
	defer aiBudgetMu.Unlock()
	aiBudgetRollLocked()
	aiBudgetSpent[aiAgentOf(feature)] += usageCost(repository.AiUsageRow{Model: model,
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheRead: u.CacheReadInputTokens, CacheWrite: u.CacheCreationInputTokens})
}

// AIBudgetState صرف اليوم والحد لوكيل.
func AIBudgetState(agent string) (spent, limit float64) {
	aiBudgetMu.Lock()
	defer aiBudgetMu.Unlock()
	aiBudgetRollLocked()
	return aiBudgetSpent[agent], aiBudgetUSD[agent]
}

// NewAIClient عميل Claude لوكيل، والحد اليومي محروس قبل كل طلب.
func NewAIClient(agent, apiKey string) anthropic.Client {
	return anthropic.NewClient(option.WithAPIKey(apiKey),
		option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
			if aiOverBudget(agent) {
				return nil, ErrAIBudget
			}
			return next(req)
		}))
}

// ═══ 🧠 سقف لكل «دماغ» (دازاي 10-28) ═══
// الداخلي (ماتركس + ايريس) والخارجي (الجودة + الحجوزات) — كل دماغ مفتاح واحد وسقف
// واحد يتشاركه وكلاؤه، فما يخلص واحد ورصيد الثاني نايم. إذا سقف الدماغ محطوط
// يغلب على سقف الوكيل.
const (
	AIBrainInternal = "internal"
	AIBrainExternal = "external"
)

var aiBrainUSD = map[string]float64{}

// AIBrainOf دماغ الوكيل.
func AIBrainOf(agent string) string {
	if agent == WaAgentQuality || agent == WaAgentBooking {
		return AIBrainExternal
	}
	return AIBrainInternal
}

// SetAIBrainBudget سقف الدماغ اليومي بالدولار (٠ = يرجع لسقوف الوكلاء).
func SetAIBrainBudget(brain string, usd float64) {
	aiBudgetMu.Lock()
	aiBrainUSD[brain] = usd
	aiBudgetMu.Unlock()
}

// AIBrainState صرف اليوم وسقف الدماغ.
func AIBrainState(brain string) (spent, limit float64) {
	aiBudgetMu.Lock()
	defer aiBudgetMu.Unlock()
	aiBudgetRollLocked()
	for agent, v := range aiBudgetSpent {
		if AIBrainOf(agent) == brain {
			spent += v
		}
	}
	return spent, aiBrainUSD[brain]
}

// aiOverBudget وصل الوكيل (أو دماغه) حده؟
func aiOverBudget(agent string) bool {
	if spent, limit := AIBrainState(AIBrainOf(agent)); limit > 0 {
		return spent >= limit
	}
	spent, limit := AIBudgetState(agent)
	return limit > 0 && spent >= limit
}

// AIEffectiveBudget الصرف والسقف الي ينحسب فعلاً لوكيل: سقف دماغه إذا محطوط (يتشاركه
// ماتركس وكمال)، وإلا سقف الوكيل لحاله. shared = السقف مشترك ويا وكلاء الدماغ.
func AIEffectiveBudget(agent string) (spent, limit float64, shared bool) {
	if s, l := AIBrainState(AIBrainOf(agent)); l > 0 {
		return s, l, true
	}
	s, l := AIBudgetState(agent)
	return s, l, false
}

// AIBudgetText رسالة «خلص الحد» للمستخدم (ع 12-18 «هذا السطر ميصير يطلع لاحد»): بلا أسماء
// إعدادات الخادم — بالأرقام، وتدل على شاشة «الصرف» بكمال (المالك يرفع السقف منها).
//
// ⚠️ هاي للمالك والمدير بس (بيها أرقام الصرف وتعليمات رفع السقف). الموظف العادي ياخذ
// AIBudgetStaffText — استعمل AIBudgetTextFor(top) بأي مكان يوصله موظف.
func AIBudgetText() string {
	spent, limit, _ := AIEffectiveBudget(AIAgentIris)
	if limit > 0 {
		return fmt.Sprintf("💵 خلص حد الصرف اليومي لكمال وماتركس (%.2f$ من %.2f$) — يرجعون باچر، أو ارفع السقف من «الصرف» بكمال.", spent, limit)
	}
	return "💵 خلص حد الصرف اليومي لكمال وماتركس — يرجعون باچر، أو ارفع السقف من «الصرف» بكمال."
}

// AIBudgetStaffText (ع 12-19 «ميصير يطلعن بالواجهات») رسالة «خلص الحد» للموظف العادي:
// بلا أرقام صرف ولا «ارفع السقف» ولا اسم شاشة إدارية — بس إن ماتركس يرجع باچر.
const AIBudgetStaffText = "ماتركس وصل حده لهذا اليوم — يرجع باچر إن شاء الله."

// AIBudgetTextFor يختار الرسالة حسب منو يقراها: top = المالك أو مدير النظام.
func AIBudgetTextFor(top bool) string {
	if top {
		return AIBudgetText()
	}
	return AIBudgetStaffText
}
