package main

import (
	"testing"

	"alamani/internal/apps/profile"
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
