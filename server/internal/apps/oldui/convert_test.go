package oldui

import "testing"

func TestOldBookingShape(t *testing.T) {
	m := map[string]any{"id": "b1", "code": "BK-1", "status": "in_progress", "shift": "evening", "appointment": "2026-12-20", "urgent": true,
		"customer": "زبون (تجربة)", "lines": []any{map[string]any{"serviceId": "s1", "service": "كاميرات"}, map[string]any{"serviceId": "s1", "service": "كاميرات"}},
		"crew": []any{map[string]any{"accountId": "a1", "name": "ليدر", "role": "leader"}},
		"field": map[string]any{"round": 1.0, "stages": []any{map[string]any{"round": 1.0, "stage": "received", "at": "2026-12-20T11:00:00Z"},
			map[string]any{"round": 0.0, "stage": "arrived", "at": "2026-12-19T11:00:00Z"}}}}
	b := oldBooking(m)
	if b["status"] != "IN_PROGRESS" || b["shift"] != "EVENING" || b["priority"] != "URGENT" {
		t.Errorf("TestRule_OldUI_BookingStatus: %v %v %v", b["status"], b["shift"], b["priority"])
	}
	if b["acceptedAt"] != "2026-12-20T11:00:00Z" || b["arrivedAt"] != nil {
		t.Errorf("TestRule_OldUI_StagesFromCurrentRound (مراحل الجولة الحالية بس): %v %v", b["acceptedAt"], b["arrivedAt"])
	}
	if len(b["services"].([]map[string]any)) != 1 || b["leaderName"] != "ليدر" {
		t.Errorf("الخدمات بلا تكرار والليدر: %v", b)
	}
	if sc := scheduled(m); sc == nil {
		t.Error("المسائي بلا ساعة = بداية الشفت")
	}
	if RoleFor("", nil, false) != "SALES" {
		t.Error("بلا دور")
	}
}
