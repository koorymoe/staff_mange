package orgdesk

import "time"

type UnitRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type Issue struct {
	ID           string     `json:"id"`
	UnitID       string     `json:"unitId"`
	UnitName     string     `json:"unitName"`
	Title        string     `json:"title"`
	Problem      string     `json:"problem"`
	Impact       string     `json:"impact"`
	Scope        string     `json:"scope"`
	ClauseID     *string    `json:"clauseId"`
	Clause       *string    `json:"clause"`
	Severity     string     `json:"severity"`
	Status       string     `json:"status"`
	Resolution   *string    `json:"resolution"`
	SolutionPlan *string    `json:"solutionPlan"`
	AuthorID     string     `json:"authorId"`
	AuthorName   string     `json:"authorName"`
	CreatedAt    time.Time  `json:"createdAt"`
	ResolvedAt   *time.Time `json:"resolvedAt"`
}

type Comment struct {
	ID         int64     `json:"id"`
	IssueID    string    `json:"issueId"`
	AuthorName string    `json:"authorName"`
	Text       string    `json:"text"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AuthorityRow struct {
	Decision string `json:"decision"`
	Mode     string `json:"mode"`
	LimitIQD *int64 `json:"limitIQD"`
}

type Member struct {
	UnitID     string `json:"unitId"`
	UnitName   string `json:"unitName"`
	Position   string `json:"position"`
	Kind       string `json:"kind"`
	Leadership bool   `json:"leadership"`
	Acting     bool   `json:"acting"`
	Name       string `json:"name"`
}

type PlanRow struct {
	UnitID   string  `json:"unitId"`
	UnitName string  `json:"unitName"`
	PlanID   *string `json:"planId"`
	Status   string  `json:"status"` // none · draft · submitted · approved · returned
	Items    int     `json:"items"`
	Done     int     `json:"done"`
	Late     int     `json:"late"`
	Progress int     `json:"progress"`
}

type Clause struct {
	ID           string `json:"id"`
	Article      int    `json:"article"`
	ArticleTitle string `json:"articleTitle"`
	No           int    `json:"no"`
	Title        string `json:"title"`
}

type Desk struct {
	Unit         UnitRef        `json:"unit"`
	Children     []UnitRef      `json:"children"`
	Month        string         `json:"month"`
	CanManage    bool           `json:"canManage"`
	CanAuthority bool           `json:"canAuthority"`
	Issues       []Issue        `json:"issues"`
	Comments     []Comment      `json:"comments"`
	Authority    []AuthorityRow `json:"authority"`
	Team         []Member       `json:"team"`
	Plans        []PlanRow      `json:"plans"`
	Clauses      []Clause       `json:"clauses"`
}

type IssueIn struct {
	UnitID       string  `json:"unitId"`
	Title        string  `json:"title"`
	Problem      string  `json:"problem"`
	Impact       string  `json:"impact"`
	Scope        string  `json:"scope"`
	ClauseID     *string `json:"clauseId"`
	Severity     string  `json:"severity"`
	SolutionPlan string  `json:"solutionPlan"`
}
