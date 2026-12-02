package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// الحجز بالرد ما يحمل راتب ولا إيميل أي موظف — والاسم والرقم والهاتف باقين.
func TestBookingJSONHidesEmployeeFile(t *testing.T) {
	sal, mail, ph := 900000.0, "x@y.z", "0770"
	e := Employee{ID: "e1", Name: "علي", Role: "TECHNICIAN", IsLeader: true, Salary: &sal, Email: &mail, Phone: &ph}
	b := Booking{ID: "b1", TransferEmployee: &e, ExpenseResponsible: &e, Assignments: []BookingAssignment{{ID: "a1", Role: "TECH_1", Employee: e}},
		ScheduleLogs: []ScheduleChangeLog{{ID: "l1", ChangedByID: "e1", Kind: "SCHEDULE", ChangedBy: &e}}}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, bad := range []string{"salary", "900000", "x@y.z", `"email"`} {
		if strings.Contains(s, bad) {
			t.Fatalf("الحجز يسرّب %q: %s", bad, s)
		}
	}
	var back struct {
		ID          string         `json:"id"`
		Transfer    *BookingPerson `json:"transferEmployee"`
		Assignments []struct {
			ID       string        `json:"id"`
			Role     string        `json:"role"`
			Employee BookingPerson `json:"employee"`
		} `json:"assignments"`
	}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != "b1" || back.Transfer == nil || back.Transfer.Name != "علي" || len(back.Assignments) != 1 ||
		back.Assignments[0].Role != "TECH_1" || back.Assignments[0].Employee.ID != "e1" || !back.Assignments[0].Employee.IsLeader ||
		back.Assignments[0].Employee.Phone == nil {
		t.Fatalf("بيانات ناقصة: %s", s)
	}
	if !strings.Contains(s, `"changedBy":{"id":"e1","name":"علي"`) {
		t.Fatalf("سجل الموعد لازم يبقى بيه الاسم: %s", s)
	}
	if strings.Contains(s, `"projectSupervisor"`) || strings.Contains(s, `"confirmedByEmployee"`) {
		t.Fatalf("الفاضي لازم ما يطلع: %s", s)
	}
}
