package model

import "time"

// PublicHoliday (المرحلة ٦ب — 12-11) عطلة رسمية يحددها المالك (v2 ATTENDANCE.md ١.٥):
// باليوم ماحد ينحسب غايب، واللي يداوم حضوره ينحسب عادي بلا تأخير.
type PublicHoliday struct {
	ID          string     `db:"id" json:"id"`
	Day         string     `db:"day" json:"day"` // YYYY-MM-DD
	Name        string     `db:"name" json:"name"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
	CreatedByID *string    `db:"createdById" json:"createdById,omitempty"`
	StoppedAt   *time.Time `db:"stoppedAt" json:"stoppedAt,omitempty"`
	StoppedByID *string    `db:"stoppedById" json:"stoppedById,omitempty"`
	StopReason  *string    `db:"stopReason" json:"stopReason,omitempty"`
}
