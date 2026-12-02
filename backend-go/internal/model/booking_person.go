package model

import "encoding/json"

// BookingPerson (دازاي 12-02 «النظام بطيء» + خصوصية) الموظف داخل الحجز بالرد: الحقول الي تستعملها
// الشاشات بس. قبل چان ينرسل ملفه كامل (~١ ك.ب للواحد: الراتب، الإيميل، العقد، التدريب، الحظر…) بكل
// تعيين وبكل حجز — الفني يفتح «مهامي» ويوصله راتب ٢٢ زميل، وقائمة المنجز للمدير ١٦ م.ب.
// الحقول بالكود (Go) تبقى كاملة؛ التقليص بالرد بس.
type BookingPerson struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	IsLeader       bool     `json:"isLeader"`
	Position       *string  `json:"position"`
	SecondaryRoles []string `json:"secondaryRoles"`
	OnDuty         bool     `json:"onDuty"`
	Phone          *string  `json:"phone"`
}

func personOf(e *Employee) *BookingPerson {
	if e == nil {
		return nil
	}
	return &BookingPerson{ID: e.ID, Name: e.Name, Role: e.Role, IsLeader: e.IsLeader, Position: e.Position,
		SecondaryRoles: []string(e.SecondaryRoles), OnDuty: e.OnDuty, Phone: e.Phone}
}

func (a BookingAssignment) MarshalJSON() ([]byte, error) {
	type plain BookingAssignment
	return json.Marshal(struct {
		plain
		Employee *BookingPerson `json:"employee"`
	}{plain(a), personOf(&a.Employee)})
}

func (b Booking) MarshalJSON() ([]byte, error) {
	type plain Booking
	return json.Marshal(struct {
		plain
		TransferEmployee    *BookingPerson `json:"transferEmployee,omitempty"`
		ProjectSupervisor   *BookingPerson `json:"projectSupervisor,omitempty"`
		ConfirmedByEmployee *BookingPerson `json:"confirmedByEmployee,omitempty"`
		ExpenseResponsible  *BookingPerson `json:"expenseResponsible,omitempty"`
	}{plain(b), personOf(b.TransferEmployee), personOf(b.ProjectSupervisor), personOf(b.ConfirmedByEmployee), personOf(b.ExpenseResponsible)})
}

// سجل تغيير الموعد چان هو الأثگل بقائمة الحجوزات (٢٫٤ م.ب من ١٧) — كل سطر بيه ملف موظف كامل.
func (l ScheduleChangeLog) MarshalJSON() ([]byte, error) {
	type plain ScheduleChangeLog
	return json.Marshal(struct {
		plain
		ChangedBy *BookingPerson `json:"changedBy,omitempty"`
	}{plain(l), personOf(l.ChangedBy)})
}
