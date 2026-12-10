package main

import (
	"testing"

	"alamani/internal/apps/system"
)

// TestSystemMapComplete «خريطة النظام» (PLAN ز١): كل تطبيق بالكود إله وصف ومجموعة — تطبيق جديد بلا وصف = الاختبار يطيح.
func TestSystemMapComplete(t *testing.T) {
	apps, err := system.BuildMap()
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) < 26 {
		t.Errorf("التطبيقات: %d", len(apps))
	}
	for _, a := range apps {
		if a.Group == "أخرى" || a.What == "" {
			t.Errorf("التطبيق %s بلا وصف بالخريطة (internal/apps/system/map.go)", a.App)
		}
		if a.App != "system" && a.App != "audit" && a.App != "desk" && a.App != "oldui" && len(a.Tables) == 0 { // desk وoldui: قراءة بس من جداول غيره
			t.Errorf("التطبيق %s بلا جداول؟", a.App)
		}
	}
}
