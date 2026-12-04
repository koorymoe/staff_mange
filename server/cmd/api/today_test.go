package main

import (
	"context"
	"testing"

	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// «شغلي اليوم»: كل بطاقة تودّي لصفحة بنفس فعلها — حتى ما يوصل الموظف لصفحة مخفية عنه (ولا ينطلب راوت مرفوض).
func TestTodayCardsMatchPages(t *testing.T) {
	byPath := map[string]string{}
	for _, p := range pages(t) {
		byPath[p.Path] = p.Action
	}
	items := profile.TodayItems()
	if len(items) == 0 {
		t.Fatal("ماكو بطاقات مسجّلة — التطبيقات ما انستوردت؟")
	}
	for _, it := range items {
		if it.Path == "/" {
			continue // الرئيسية للكل
		}
		act, ok := byPath[it.Path]
		if !ok {
			t.Errorf("بطاقة %s تودّي لـ%s وهي مو بسجل الصفحات", it.Key, it.Path)
		} else if act != string(it.Action) {
			t.Errorf("بطاقة %s فعلها %s وصفحتها %s تحتاج %s", it.Key, it.Action, it.Path, act)
		}
	}
}

// كل بطاقة: استعلامها يمشي على القاعدة الحقيقية (بكل التطبيقات) بلا خطأ — لأن الخطأ وقت التشغيل ينسجل وتنتخطى البطاقة بصمت.
func TestTodayCardsQueriesRun(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {})
	owner := e.OwnerActor()
	staff, _ := e.Staff("today_probe", "موظف فحص")
	for _, it := range profile.TodayItems() {
		for _, a := range []core.Actor{owner, {ID: staff, Kind: core.Staff}} {
			sc := core.Scope{All: a.IsOwner, Units: map[string]bool{}}
			if _, _, err := it.Count(context.Background(), e.DB, a, sc); err != nil {
				t.Errorf("بطاقة %s: %v", it.Key, err)
			}
		}
	}
}
