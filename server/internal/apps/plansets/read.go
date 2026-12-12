package plansets

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Row سطر بالقائمة — ويا اسم منو فتحه (من حسابات الموظفين بالنظام الرئيسي).
type Row struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	Title       string     `json:"title"`
	ProjectCode *string    `json:"projectCode"`
	ProjectName *string    `json:"projectName"`
	QuoteCode   *string    `json:"quotationCode"`
	Customer    *string    `json:"customer"`
	CreatedBy   string     `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	ArchivedAt  *time.Time `json:"archivedAt"`
	Files       int        `json:"files"`
	Groups      int        `json:"groups"`
}

const rowSQL = `SELECT t.id, t.code, t.title, p.code, p.name_ar, q.code, COALESCE(pc.name, qc.name), a.display_name, t.created_at, t.archived_at,
	(SELECT count(*) FROM plan_files f WHERE f.set_id = t.id AND f.removed_at IS NULL),
	(SELECT count(DISTINCT split_part(f.type_code, '.', 1)) FROM plan_files f WHERE f.set_id = t.id AND f.removed_at IS NULL)
	FROM plan_sets t JOIN accounts a ON a.id = t.created_by
	LEFT JOIN projects p ON p.id = t.project_id LEFT JOIN customers pc ON pc.id = p.customer_id
	LEFT JOIN quotations q ON q.id = t.quotation_id LEFT JOIN customers qc ON qc.id = q.customer_id`

func scanRow(sc interface{ Scan(...any) error }) (Row, error) {
	var r Row
	err := sc.Scan(&r.ID, &r.Code, &r.Title, &r.ProjectCode, &r.ProjectName, &r.QuoteCode, &r.Customer, &r.CreatedBy, &r.CreatedAt, &r.ArchivedAt, &r.Files, &r.Groups)
	return r, err
}

func (s *Service) List(ctx context.Context, archived bool, q string) ([]Row, error) {
	rows, err := s.DB.QueryContext(ctx, rowSQL+` WHERE (t.archived_at IS NOT NULL) = $1
		AND ($2 = '' OR t.title ILIKE '%' || $2 || '%' OR t.code ILIKE '%' || $2 || '%' OR p.code ILIKE '%' || $2 || '%')
		ORDER BY t.created_at DESC LIMIT 300`, archived, q)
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

type File struct {
	ID    string    `json:"id"`
	Type  string    `json:"type"`
	Title string    `json:"title"`
	Scale *string   `json:"scale"`
	Name  string    `json:"name"`
	Mime  string    `json:"mime"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
}

type Quote struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Status   string  `json:"status"`
	Customer string  `json:"customer"`
	Owner    string  `json:"owner"` // منو سوّا العرض (موظف)
	Version  *int    `json:"version"`
	Total    *int64  `json:"total"`
	Terms    *string `json:"terms"`
	Lines    []QLine `json:"lines"`
	Subtotal *int64  `json:"subtotal"`
	Discount *int64  `json:"discount"`
	Tax      *int64  `json:"tax"`
}

type QLine struct {
	Desc  string `json:"desc"`
	Unit  string `json:"unit"`
	Qty   string `json:"qty"`
	Price int64  `json:"price"`
	Total int64  `json:"total"`
}

type Detail struct {
	Row
	ProjectID    *string `json:"projectId"`
	QuotationID  *string `json:"quotationId"`
	ProjectOwner *string `json:"projectOwner"` // صاحب المشروع (موظف)
	Site         *string `json:"site"`
	Notes        *string `json:"notes"`
	Company      string  `json:"company"`
	Files        []File  `json:"items"`
	Quote        *Quote  `json:"quotation"`
	Catalog      []Group `json:"catalog"`
}

func (s *Service) Get(ctx context.Context, id string) (Detail, error) {
	var d Detail
	r, err := scanRow(s.DB.QueryRowContext(ctx, rowSQL+` WHERE t.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, errNo
	}
	if err != nil {
		return d, err
	}
	d.Row, d.Catalog = r, Catalog
	if err := s.DB.QueryRowContext(ctx, `SELECT t.project_id, t.quotation_id, t.site, t.notes, o.display_name, (SELECT company_name FROM quotations_config)
		FROM plan_sets t LEFT JOIN projects p ON p.id = t.project_id LEFT JOIN accounts o ON o.id = p.owner_id WHERE t.id = $1`, r.ID).
		Scan(&d.ProjectID, &d.QuotationID, &d.Site, &d.Notes, &d.ProjectOwner, &d.Company); err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, f.type_code, f.title, f.scale, fl.original_name, fl.content_type, a.display_name, f.at
		FROM plan_files f JOIN files fl ON fl.id = f.file_id JOIN accounts a ON a.id = f.by_id
		WHERE f.set_id = $1 AND f.removed_at IS NULL ORDER BY string_to_array(f.type_code, '.')::int[], f.at`, r.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Files = []File{}
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Type, &f.Title, &f.Scale, &f.Name, &f.Mime, &f.By, &f.At); err != nil {
			return d, err
		}
		d.Files = append(d.Files, f)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	if d.QuotationID != nil {
		q, err := s.quote(ctx, *d.QuotationID)
		if err != nil {
			return d, err
		}
		d.Quote = &q
	}
	return d, nil
}

// quote آخر نسخة صادرة من العرض المربوط (أو المسودة لو ما انصدر بعد) — للحزمة المطبوعة.
func (s *Service) quote(ctx context.Context, id string) (Quote, error) {
	q := Quote{Lines: []QLine{}}
	if err := s.DB.QueryRowContext(ctx, `SELECT q.id, q.code, q.status, c.name, a.display_name FROM quotations q JOIN customers c ON c.id = q.customer_id
		JOIN accounts a ON a.id = q.owner_id WHERE q.id = $1`, id).Scan(&q.ID, &q.Code, &q.Status, &q.Customer, &q.Owner); err != nil {
		return q, err
	}
	var vid sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, number, subtotal, discount, tax, total, terms FROM quotation_versions WHERE quotation_id = $1
		ORDER BY (state = 'issued') DESC, number DESC LIMIT 1`, id).Scan(&vid, &q.Version, &q.Subtotal, &q.Discount, &q.Tax, &q.Total, &q.Terms)
	if errors.Is(err, sql.ErrNoRows) {
		return q, nil
	}
	if err != nil {
		return q, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT description, COALESCE(unit_label, ''), qty::text, unit_price, total FROM quotation_lines WHERE version_id = $1 ORDER BY sort`, vid.String)
	if err != nil {
		return q, err
	}
	defer rows.Close()
	for rows.Next() {
		var l QLine
		if err := rows.Scan(&l.Desc, &l.Unit, &l.Qty, &l.Price, &l.Total); err != nil {
			return q, err
		}
		q.Lines = append(q.Lines, l)
	}
	return q, rows.Err()
}

// FileFor الملف لازم يكون مخطط بسيت (مو مشال) — غيره 404.
func (s *Service) FileFor(ctx context.Context, id string) (string, error) {
	var f string
	err := s.DB.QueryRowContext(ctx, `SELECT file_id FROM plan_files WHERE id::text = $1 AND removed_at IS NULL`, id).Scan(&f)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNo
	}
	return f, err
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Options المشاريع الشغّالة والعروض الحية — للربط.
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
	qt, err := get(`SELECT q.id, q.code || ' — ' || c.name || ' (' || a.display_name || ')' FROM quotations q JOIN customers c ON c.id = q.customer_id
		JOIN accounts a ON a.id = q.owner_id WHERE q.status NOT IN ('withdrawn','rejected') ORDER BY q.created_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"projects": pr, "quotations": qt, "catalog": Catalog}, nil
}
