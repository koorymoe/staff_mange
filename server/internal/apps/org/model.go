package org

import "time"

type Version struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	EffectiveFrom *string    `json:"effectiveFrom"`
	EffectiveTo   *string    `json:"effectiveTo"`
	ClonedFrom    *string    `json:"clonedFrom"`
	CreatedAt     time.Time  `json:"createdAt"`
	ActivatedAt   *time.Time `json:"activatedAt"`
}

type Unit struct {
	ID        string     `json:"id"`
	VersionID string     `json:"versionId"`
	ParentID  *string    `json:"parentId"`
	TypeCode  string     `json:"typeCode"`
	TypeName  string     `json:"typeName"`
	Code      string     `json:"code"`
	NameAr    string     `json:"nameAr"`
	SortOrder int        `json:"sortOrder"`
	Active    bool       `json:"active"`
	Positions []Position `json:"positions"`
	Children  []*Unit    `json:"children"`
}

type Position struct {
	ID             string   `json:"id"`
	UnitID         string   `json:"unitId"`
	KindCode       string   `json:"kindCode"`
	KindName       string   `json:"kindName"`
	IsLeadership   bool     `json:"isLeadership"`
	Code           string   `json:"code"`
	NameAr         string   `json:"nameAr"`
	AuthorityRank  int      `json:"authorityRank"`
	AllowsMultiple bool     `json:"allowsMultiple"`
	ReportsTo      *string  `json:"reportsTo"`
	SortOrder      int      `json:"sortOrder"`
	Active         bool     `json:"active"`
	Holders        []Holder `json:"holders"`
}

// Holder الماسك الفعلي اليوم (بعد حساب الوكالة).
type Holder struct {
	AssignmentID string `json:"assignmentId"`
	AccountID    string `json:"accountId"`
	DisplayName  string `json:"displayName"`
	Type         string `json:"type"`
	Inactive     bool   `json:"inactive"` // حسابه موقوف: ما يملك شي، بس تعيينه مفتوح ويحجز الكرسي لحد ما ينتهي
}

type Assignment struct {
	ID           string     `json:"id"`
	AccountID    string     `json:"accountId"`
	DisplayName  string     `json:"displayName"`
	PositionID   string     `json:"positionId"`
	PositionName string     `json:"positionName"`
	UnitName     string     `json:"unitName"`
	Type         string     `json:"type"`
	StartDate    string     `json:"startDate"`
	EndDate      *string    `json:"endDate"`
	Note         *string    `json:"note"`
	Active       bool       `json:"active"`
	CancelReason *string    `json:"cancelReason"`
	CreatedAt    time.Time  `json:"createdAt"`
	CancelledAt  *time.Time `json:"cancelledAt"`
}

type Kind struct {
	Code         string `json:"code"`
	NameAr       string `json:"nameAr"`
	IsLeadership bool   `json:"isLeadership"`
	Active       bool   `json:"active"`
}
