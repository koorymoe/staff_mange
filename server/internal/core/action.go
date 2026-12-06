package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Action رمز ثابت بصيغة app.verb (مثل bookings.confirm). ما يتغير بعد ما ينكتب.
type Action string

var actionRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

// ActionDef تعريف الفعل: وصف عربي (يطلع بشاشة الصلاحيات)، ومنو يگدر يناديه.
type ActionDef struct {
	Code     Action
	LabelAr  string
	Kinds    []Kind // الأنواع المسموحة (موظف، زبون، وكيل، شريك). فاضي = موظف ووكيل
	Public   bool   // بلا دخول أبداً — نادر ولازم يكون مقصود ومكتوب السبب بالوصف
	SelfOnly bool   // على سجلاته هو بس: يعبر بلا محرك بعد فحص النوع، والمعالج لازم يفلتر بـActor.ID
	// OwnerOnly للمالك بس — ماكو دور يفتحه (إدارة الصلاحيات نفسها، بناء الهيكل).
	OwnerOnly bool
	// Authenticated أي داخل من الأنواع المسموحة يعبر بلا محرك — للبيانات المرجعية بس
	// (المحافظات، أنواع الخدمات…). ممنوع على أي شي بيه بيانات ناس أو فلوس.
	Authenticated bool
	// GlobalOnly المحرك يقبل منحة «الشركة كلها» بس (أشياء ما إلها وحدة، مثل حسابات الموظفين).
	GlobalOnly bool
	// Unscoped (لوفي 12-02) يحتاج الصلاحية، بس بياناته ما مربوطة بوحدة — **لازم سبب مكتوب**
	// (مثل «شكل الهيكل»). بلاه، أي فعل عادي ينعتبر مربوط بوحدة والمعالج لازم يفلتر بـScopeOf.
	Unscoped string
	// DirectOnly (لوفي 12-02) الفعل ينعطى **بمنحة مباشرة لشخص بس** (بسبب وتاريخ) — دور المنصب ما يفتحه أبداً،
	// حتى لو الفعل بالدور. لازم سبب مكتوب (مثل «ساعات البيت: قرار دازاي 11-01»).
	DirectOnly string
}

// UnitBound الفعل مربوط بوحدة: الراوتر يحسب النطاق ويسلّمه، والمعالج لازم يفلتر بيه.
func (d ActionDef) UnitBound() bool {
	return !d.Public && !d.SelfOnly && !d.Authenticated && !d.OwnerOnly && !d.GlobalOnly && d.Unscoped == ""
}

var (
	catMu   sync.RWMutex
	catalog = map[Action]ActionDef{}
)

// Define يسجل فعل بالكتالوج. ينادى من init() بكل تطبيق. أي غلط = panic وقت التشغيل،
// حتى ما يطلع نظام بيه فعل بلا وصف أو بصيغة غلط.
func Define(d ActionDef) Action {
	if !actionRe.MatchString(string(d.Code)) {
		panic(fmt.Sprintf("core: رمز فعل غلط %q — الصيغة app.verb", d.Code))
	}
	if d.LabelAr == "" {
		panic(fmt.Sprintf("core: الفعل %q بلا وصف عربي", d.Code))
	}
	if d.Public && (d.OwnerOnly || d.SelfOnly || d.GlobalOnly) {
		panic(fmt.Sprintf("core: الفعل %q عام ومقيّد بنفس الوقت", d.Code))
	}
	if d.Authenticated && (d.Public || d.OwnerOnly || d.SelfOnly || d.GlobalOnly) {
		panic(fmt.Sprintf("core: الفعل %q «أي داخل» ومقيّد بنفس الوقت", d.Code))
	}
	if d.Unscoped != "" && (d.Public || d.SelfOnly || d.Authenticated || d.OwnerOnly || d.GlobalOnly) {
		panic(fmt.Sprintf("core: الفعل %q «بلا وحدة» ومقيّد بشي ثاني بنفس الوقت", d.Code))
	}
	if d.DirectOnly != "" && (d.Public || d.SelfOnly || d.Authenticated || d.OwnerOnly) {
		panic(fmt.Sprintf("core: الفعل %q «بمنحة مباشرة بس» وهو ما يمر بالمحرك أصلاً", d.Code))
	}
	if d.OwnerOnly && d.SelfOnly {
		panic(fmt.Sprintf("core: الفعل %q للمالك ولسجلاته بنفس الوقت", d.Code))
	}
	explicit := len(d.Kinds) > 0
	if d.OwnerOnly {
		d.Kinds = []Kind{Staff}
	}
	if len(d.Kinds) == 0 && !d.Public {
		d.Kinds = []Kind{Staff, Agent}
	}
	// مراجعة الهجوم L2: الوكيل الذكي ممنوع من الفلوس (FINANCE.md) — فعل فلوس للوكيل = غلط بالكود
	if IsMoney(d.Code) {
		if d.Public || d.Authenticated {
			panic(fmt.Sprintf("core: فعل الفلوس %q ما يكون عام أو «أي داخل»", d.Code))
		}
		kinds := []Kind{}
		for _, k := range d.Kinds {
			if k == Agent {
				if explicit {
					panic(fmt.Sprintf("core: فعل الفلوس %q مفتوح للوكيل", d.Code))
				}
				continue
			}
			kinds = append(kinds, k)
		}
		d.Kinds = kinds
	}
	catMu.Lock()
	defer catMu.Unlock()
	if _, dup := catalog[d.Code]; dup {
		panic(fmt.Sprintf("core: الفعل %q متعرّف مرتين", d.Code))
	}
	catalog[d.Code] = d
	return d.Code
}

// moneyApps وmoneyActions أفعال الفلوس: الأموال والرواتب والمشتريات كلها، ودفعات المشاريع والأسعار.
var (
	moneyApps    = []string{"finance.", "payroll.", "purchasing."}
	moneyActions = map[Action]bool{"projects.confirm_payments": true, "gps.prices": true, "services.manage_prices": true}
)

// IsMoney فعل فلوس؟ (الوكيل ممنوع منه — Define يشيله من الأنواع)
func IsMoney(code Action) bool {
	if moneyActions[code] {
		return true
	}
	for _, p := range moneyApps {
		if strings.HasPrefix(string(code), p) {
			return true
		}
	}
	return false
}

// Lookup يرجع تعريف الفعل. ok=false = فعل مو معروف → المحرك يرفض.
func Lookup(code Action) (ActionDef, bool) {
	catMu.RLock()
	defer catMu.RUnlock()
	d, ok := catalog[code]
	return d, ok
}

// Catalog كل الأفعال مرتبة — لشاشة الصلاحيات والاختبارات.
func Catalog() []ActionDef {
	catMu.RLock()
	defer catMu.RUnlock()
	out := make([]ActionDef, 0, len(catalog))
	for _, d := range catalog {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

func (d ActionDef) allows(k Kind) bool {
	if d.Public {
		return true
	}
	for _, x := range d.Kinds {
		if x == k {
			return true
		}
	}
	return false
}
