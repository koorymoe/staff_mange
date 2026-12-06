package model

import "time"

// إحصائية الأعمال داخل الشركة خلال شهر: شنو انخلص جوه، شكد انشتغل جوه،
// ومنو اشتغل — مقابل الشغل الي طلع للزبون.

type InternalWorkServiceRow struct {
	Name   string  `db:"name" json:"name"`
	Count  int     `db:"count" json:"count"`
	Amount float64 `db:"amount" json:"amount"`
}

type InternalWorkCrewRow struct {
	EmployeeName string `db:"employeeName" json:"employeeName"`
	Count        int    `db:"count" json:"count"`
}

type InternalWorkRow struct {
	Code        string     `db:"code" json:"code"`
	CompletedAt *time.Time `db:"completedAt" json:"completedAt"`
	ServiceName string     `db:"serviceName" json:"serviceName"`
	Amount      float64    `db:"amount" json:"amount"`
}

type InternalWorksReport struct {
	Month string `db:"-" json:"month"`

	InHouseCount  int     `db:"inHouseCount" json:"inHouseCount"`
	OnSiteCount   int     `db:"onSiteCount" json:"onSiteCount"`
	InHouseAmount float64 `db:"inHouseAmount" json:"inHouseAmount"`

	Services []InternalWorkServiceRow `db:"-" json:"services"`
	Crew     []InternalWorkCrewRow    `db:"-" json:"crew"`
	Works    []InternalWorkRow        `db:"-" json:"works"`

	// Decor (12-06 بلاغ #73) قسم الديكور داخل الشركة — القيمة تقدير وما تدخل الإيراد.
	Decor DecorSection `db:"-" json:"decor"`
}

// DecorWorkRow عمل ديكور داخل الشركة.
type DecorWorkRow struct {
	BookingID   string     `db:"bookingId" json:"bookingId"`
	Code        string     `db:"code" json:"code"`
	CompletedAt *time.Time `db:"completedAt" json:"completedAt"`
	ServiceName string     `db:"serviceName" json:"serviceName"`
	Crew        string     `db:"crew" json:"crew"`
	Amount      float64    `db:"amount" json:"amount"`
	Transferred bool       `db:"transferred" json:"transferred"` // محوّل صراحةً «عمل داخلي للديكور»
}

// DecorCrewRow إنتاجية واحد من كادر الديكور جوه: كم عمل وشكد قيمتها (حصته).
type DecorCrewRow struct {
	EmployeeName string  `db:"employeeName" json:"employeeName"`
	Count        int     `db:"count" json:"count"`
	Amount       float64 `db:"amount" json:"amount"`
}

type DecorSection struct {
	Count  int            `json:"count"`
	Amount float64        `json:"amount"`
	Works  []DecorWorkRow `json:"works"`
	Crew   []DecorCrewRow `json:"crew"`
}
