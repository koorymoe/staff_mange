package handler

import (
	"testing"

	"staffmange-api/internal/service"
)

// اللوحة محفوظة ومشتركة — شيل صاحب الطلب ما يغيّرها على الباقين.
func TestBoardWithoutKeepsSharedBoard(t *testing.T) {
	b := &service.StaffScoreBoard{Staff: []service.StaffScore{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	got := boardWithout(b, "a")
	if len(got.Staff) != 2 || got.Staff[0].ID != "b" || got.Staff[1].ID != "c" {
		t.Fatalf("النسخة غلط: %+v", got.Staff)
	}
	if len(b.Staff) != 3 || b.Staff[0].ID != "a" || b.Staff[1].ID != "b" || b.Staff[2].ID != "c" {
		t.Fatalf("اللوحة المشتركة تغيّرت: %+v", b.Staff)
	}
}
