package costcalc

import "time"

type Bracket struct {
	UpTo      float64 `json:"upTo"` // 0 = «وأكثر»
	UnitPrice int64   `json:"unitPrice"`
}

type Item struct {
	ID           string    `json:"id"`
	Label        string    `json:"label"`
	Unit         string    `json:"unit"`
	Mode         string    `json:"mode"` // flat | tiered | bracket
	BasePrice    int64     `json:"basePrice"`
	IncludedQty  float64   `json:"includedQty"`
	ExtraPerUnit int64     `json:"extraPerUnit"`
	Brackets     []Bracket `json:"brackets"`
	Note         *string   `json:"note"`
	SortOrder    int       `json:"sortOrder"`
	Active       bool      `json:"active"`
	Reason       *string   `json:"reason"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type ItemIn struct {
	Label        string    `json:"label"`
	Unit         string    `json:"unit"`
	Mode         string    `json:"mode"`
	BasePrice    int64     `json:"basePrice"`
	IncludedQty  float64   `json:"includedQty"`
	ExtraPerUnit int64     `json:"extraPerUnit"`
	Brackets     []Bracket `json:"brackets"`
	Note         string    `json:"note"`
	SortOrder    int       `json:"sortOrder"`
}

type NetLine struct {
	ItemID   string  `json:"itemId"`
	Quantity float64 `json:"quantity"`
}

type NetLineResult struct {
	ItemID    string  `json:"itemId"`
	Label     string  `json:"label"`
	Unit      string  `json:"unit"`
	Quantity  float64 `json:"quantity"`
	UnitPrice int64   `json:"unitPrice"`
	BasePart  int64   `json:"basePart"`
	ExtraQty  float64 `json:"extraQty"`
	ExtraPart int64   `json:"extraPart"`
	Total     int64   `json:"total"`
}

type NetResult struct {
	Lines    []NetLineResult `json:"lines"`
	Subtotal int64           `json:"subtotal"`
	Discount int64           `json:"discount"`
	Final    int64           `json:"final"`
	Customer *CustomerPrice  `json:"customer"` // سعر الزبون حسب معادلة التسعير (nil = ماكو معادلة)
}

type CamRow struct {
	NormalCableMeters float64 `json:"normalCableMeters"`
	VipCableMeters    float64 `json:"vipCableMeters"`
	HeightAbove3m     bool    `json:"heightAbove3m"`
}

type CamExtras struct {
	ScreenLarge43       int   `json:"screenLarge43"`
	ScreenSmall43       int   `json:"screenSmall43"`
	Rack                int   `json:"rack"`
	Board               int   `json:"board"`
	IPCameraChange      int   `json:"ipCameraChange"`
	VipInternetMeters   int   `json:"vipInternetMeters"`
	NormalInternetMeter int   `json:"normalInternetMeters"`
	Programming         int64 `json:"programming"`
	Other               int64 `json:"other"`
}

type CamIn struct {
	PlaceType  string    `json:"placeType"`
	SystemType string    `json:"systemType"`
	Rows       []CamRow  `json:"rows"`
	Extras     CamExtras `json:"extras"`
	Discount   int64     `json:"discount"`
}

type CamRowResult struct {
	Index      int     `json:"index"`
	Base       int64   `json:"base"`
	PlaceMult  float64 `json:"placeMult"`
	SystemMult float64 `json:"systemMult"`
	HeightMult float64 `json:"heightMult"`
	Total      int64   `json:"total"`
}

type CamResult struct {
	Rows        []CamRowResult `json:"rows"`
	CameraCount int            `json:"cameraCount"`
	Cameras     int64          `json:"cameras"`
	Extras      int64          `json:"extras"`
	Discount    int64          `json:"discount"`
	Final       int64          `json:"final"`
	Note        string         `json:"note"`
	Customer    *CustomerPrice `json:"customer"`
}
