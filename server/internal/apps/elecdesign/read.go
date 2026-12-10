package elecdesign

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"alamani/internal/core"
)

// Row سطر بالقائمة — ويا اسم المصمم والمراجع وصاحب المشروع (من حسابات الموظفين بالنظام الرئيسي).
type Row struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	Title        string     `json:"title"`
	Status       string     `json:"status"`
	StatusAr     string     `json:"statusAr"`
	Designer     string     `json:"designer"`
	DesignerID   string     `json:"designerId"`
	Reviewer     *string    `json:"reviewer"`
	ProjectID    *string    `json:"projectId"`
	ProjectCode  *string    `json:"projectCode"`
	ProjectName  *string    `json:"projectName"`
	ProjectOwner *string    `json:"projectOwner"`
	Customer     *string    `json:"customer"`
	PlanSetID    *string    `json:"plansetId"`
	PlanSetCode  *string    `json:"plansetCode"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	ArchivedAt   *time.Time `json:"archivedAt"`
	ReviewNote   *string    `json:"reviewNote"`
}

const rowSQL = `SELECT d.id, d.code, d.title, d.status, a.display_name, d.designer_id, r.display_name, d.project_id, p.code, p.name_ar, o.display_name, c.name,
	d.planset_id, ps.code, d.updated_at, d.archived_at, d.review_note
	FROM elec_designs d JOIN accounts a ON a.id = d.designer_id LEFT JOIN accounts r ON r.id = d.reviewed_by
	LEFT JOIN projects p ON p.id = d.project_id LEFT JOIN accounts o ON o.id = p.owner_id LEFT JOIN customers c ON c.id = p.customer_id
	LEFT JOIN plan_sets ps ON ps.id = d.planset_id`

func scanRow(sc interface{ Scan(...any) error }) (Row, error) {
	var r Row
	err := sc.Scan(&r.ID, &r.Code, &r.Title, &r.Status, &r.Designer, &r.DesignerID, &r.Reviewer, &r.ProjectID, &r.ProjectCode, &r.ProjectName, &r.ProjectOwner, &r.Customer,
		&r.PlanSetID, &r.PlanSetCode, &r.UpdatedAt, &r.ArchivedAt, &r.ReviewNote)
	r.StatusAr = StatusAr[r.Status]
	return r, err
}

// List المصمم يشوف تصاميمه، ورئيس التصميم يشوف الكل.
func (s *Service) List(ctx context.Context, by core.Actor, all, archived bool, status string) ([]Row, error) {
	rows, err := s.DB.QueryContext(ctx, rowSQL+` WHERE (d.archived_at IS NOT NULL) = $1 AND ($2 OR d.designer_id = $3) AND ($4 = '' OR d.status = $4)
		ORDER BY (d.status = 'review') DESC, d.updated_at DESC LIMIT 300`, archived, all, by.ID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type SuggestionRow struct {
	ID        string             `json:"id"`
	Section   string             `json:"section"`
	Code      string             `json:"code"`
	Level     string             `json:"level"`
	Text      string             `json:"text"`
	Why       string             `json:"why"`
	Apply     map[string]float64 `json:"apply"`
	Source    string             `json:"source"`
	Decision  string             `json:"decision"`
	DecidedBy *string            `json:"decidedBy"`
	At        time.Time          `json:"at"`
}

func suggestions(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, id string) ([]SuggestionRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT g.id, g.section, g.code, g.level, g.text, g.why, g.apply, g.source, g.decision, a.display_name, g.created_at
		FROM elec_suggestions g LEFT JOIN accounts a ON a.id = g.decided_by WHERE g.design_id = $1 AND g.decision <> 'stale' ORDER BY g.created_at DESC,
		CASE g.level WHEN 'danger' THEN 0 WHEN 'warn' THEN 1 ELSE 2 END LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SuggestionRow{}
	for rows.Next() {
		var x SuggestionRow
		var ap []byte
		if err := rows.Scan(&x.ID, &x.Section, &x.Code, &x.Level, &x.Text, &x.Why, &ap, &x.Source, &x.Decision, &x.DecidedBy, &x.At); err != nil {
			return nil, err
		}
		if len(ap) > 0 {
			json.Unmarshal(ap, &x.Apply)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type Detail struct {
	Row
	Inputs      Inputs          `json:"inputs"`
	Overrides   Overrides       `json:"overrides"`
	Result      Result          `json:"result"`
	Snapshot    json.RawMessage `json:"snapshot"` // النتيجة يوم الإرسال
	Suggestions []SuggestionRow `json:"suggestions"`
	Sections    any             `json:"sectionKeys"`
	Mine        bool            `json:"mine"`
	Editable    bool            `json:"editable"`
}

// Get المصمم على تصميمه بس (غيره 404)، ورئيس التصميم على الكل.
func (s *Service) Get(ctx context.Context, by core.Actor, id string, all bool) (Detail, error) {
	var d Detail
	r, err := scanRow(s.DB.QueryRowContext(ctx, rowSQL+` WHERE d.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, errNo
	}
	if err != nil {
		return d, err
	}
	if !all && r.DesignerID != by.ID {
		return d, errNo
	}
	d.Row = r
	var in, ov, snap []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT inputs, overrides, result FROM elec_designs WHERE id = $1`, r.ID).Scan(&in, &ov, &snap); err != nil {
		return d, err
	}
	if err := json.Unmarshal(in, &d.Inputs); err != nil {
		return d, err
	}
	if err := json.Unmarshal(ov, &d.Overrides); err != nil {
		return d, err
	}
	if snap != nil {
		d.Snapshot = snap
	} else {
		d.Snapshot = json.RawMessage("null")
	}
	d.Result = Compute(d.Inputs, d.Overrides)
	d.Mine = r.DesignerID == by.ID
	d.Editable = d.Mine && r.ArchivedAt == nil && (r.Status == "draft" || r.Status == "returned")
	d.Sections = SectionKeys
	d.Suggestions, err = suggestions(ctx, s.DB, r.ID)
	return d, err
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (s *Service) Options(ctx context.Context) (map[string]any, error) {
	get := func(q string) ([]Option, error) {
		rows, err := s.DB.QueryContext(ctx, q)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Option{}
		for rows.Next() {
			var o Option
			if err := rows.Scan(&o.ID, &o.Label); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	pr, err := get(`SELECT p.id, p.code || ' — ' || p.name_ar || ' (' || a.display_name || ')' FROM projects p JOIN accounts a ON a.id = p.owner_id
		WHERE p.status IN ('active','hold') ORDER BY p.created_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	ps, err := get(`SELECT id, code || ' — ' || title FROM plan_sets WHERE archived_at IS NULL ORDER BY created_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"projects": pr, "plansets": ps, "defaults": Defaults(), "sectionKeys": SectionKeys}, nil
}
