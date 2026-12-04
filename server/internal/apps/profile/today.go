package profile

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"sort"
	"sync"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// «شغلي اليوم» (PLAN ٣.٥ — «صفحة البداية… ويا بطاقات شغله اليوم بس»): كل تطبيق يسجّل بطاقة بعدّاد،
// وتطلع بأعلى الرئيسية بس للي يحمل فعلها وعنده شي ينتظره (العدّاد > 0). الترتيب ثابت.

var ActToday = core.Define(core.ActionDef{Code: "profile.today", LabelAr: "يشوف «شغلي اليوم» بالرئيسية — اللي ينتظره بكل شغلة إله صلاحيتها", Kinds: []core.Kind{core.Staff}, SelfOnly: true})

// TodayCount يحسب اللي ينتظر الشخص (sc نطاقه للفعل). urgent = بيه متأخر.
type TodayCount func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (n int, urgent bool, err error)

type TodayItem struct {
	Key     string
	LabelAr string // «%d» ينحط بيه العدد
	Icon    string
	Path    string
	Order   int
	Action  core.Action
	Count   TodayCount
}

type TodayCard struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Icon   string `json:"icon"`
	Path   string `json:"path"`
	Count  int    `json:"count"`
	Urgent bool   `json:"urgent"`
}

var (
	todayMu sync.Mutex
	today   []TodayItem
)

// RegisterToday يضيف بطاقة. المفتاح ما يتكرر.
func RegisterToday(t TodayItem) {
	todayMu.Lock()
	defer todayMu.Unlock()
	for _, x := range today {
		if x.Key == t.Key {
			panic("profile: بطاقة مكررة بشغلي اليوم: " + t.Key)
		}
	}
	today = append(today, t)
	sort.SliceStable(today, func(i, j int) bool { return today[i].Order < today[j].Order })
}

// MyToday البطاقات اللي يحمل فعلها وعدّادها > 0. بطاقة فشلت ما توقف الباقي (تنعدّ صفر وتنسجل).
func (s *Service) MyToday(ctx context.Context, a core.Actor) ([]TodayCard, error) {
	caps, err := s.Engine.Capabilities(ctx, a)
	if err != nil {
		return nil, err
	}
	has := map[core.Action]bool{}
	for _, c := range caps {
		has[core.Action(c.Action)] = true
	}
	todayMu.Lock()
	items := append([]TodayItem(nil), today...)
	todayMu.Unlock()
	out := []TodayCard{}
	for _, t := range items {
		if !has[t.Action] {
			continue
		}
		// مراجعة 12-04: النطاق للأفعال المربوطة بوحدة بس (توفير)؛ العام بس (GlobalOnly) يطلع بس للي منحته عامة؛ خطأ = البطاقة تنتخطى
		def, _ := core.Lookup(t.Action)
		var sc core.Scope
		if def.UnitBound() || def.GlobalOnly {
			if sc, err = s.Engine.ScopeFor(ctx, a, t.Action); err != nil {
				log.Printf("today: %s: scope: %v", t.Key, err)
				continue
			}
			if def.GlobalOnly && !sc.All {
				continue
			}
		}
		n, urgent, err := t.Count(ctx, s.DB, a, sc)
		if err != nil {
			log.Printf("today: %s: %v", t.Key, err)
			continue
		}
		if n > 0 {
			out = append(out, TodayCard{Key: t.Key, Label: fmt.Sprintf(t.LabelAr, n), Icon: t.Icon, Path: t.Path, Count: n, Urgent: urgent})
		}
	}
	return out, nil
}

func MountToday(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/me/today", ActToday, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyToday(r.Context(), core.ActorFrom(r.Context()))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": v})
	})
}

// TodayItems نسخة من البطاقات المسجّلة (للاختبار: كل بطاقة بنفس فعل صفحتها).
func TodayItems() []TodayItem {
	todayMu.Lock()
	defer todayMu.Unlock()
	return append([]TodayItem(nil), today...)
}
