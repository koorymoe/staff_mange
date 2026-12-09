package quotations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Summary struct {
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	Customer   string     `json:"customer"`
	CustomerID string     `json:"customerId"`
	Phone      string     `json:"phone"`
	Owner      string     `json:"owner"`
	Status     string     `json:"status"`
	Version    int        `json:"version"`
	Total      int64      `json:"total"`    // آخر نسخة
	Subtotal   int64      `json:"subtotal"` // المجموع قبل الخصم (آخر نسخة) — عمود «المجموع» مثل القديم
	Discount   int64      `json:"discount"` // الخصم بالدينار (آخر نسخة)
	ValidUntil *string    `json:"validUntil"`
	Booking    *string    `json:"booking"`
	Reason     *string    `json:"reason,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	DecidedAt  *time.Time `json:"decidedAt,omitempty"`
}

const sumSQL = `SELECT q.id, q.code, c.name, c.id, c.phone, a.display_name, q.status, q.current_version,
	cv.total, cv.subtotal, cv.discount,
	(SELECT valid_until FROM quotation_versions WHERE quotation_id = q.id AND state = 'issued' ORDER BY number DESC LIMIT 1),
	b.code, q.reason, q.created_at, q.updated_at, q.decided_at
	FROM quotations q JOIN customers c ON c.id = q.customer_id JOIN accounts a ON a.id = q.owner_id
	JOIN quotation_versions cv ON cv.quotation_id = q.id AND cv.number = q.current_version LEFT JOIN bookings b ON b.id = q.booking_id `

func scanSum(sc interface{ Scan(...any) error }) (Summary, error) {
	var x Summary
	var valid sql.NullTime
	err := sc.Scan(&x.ID, &x.Code, &x.Customer, &x.CustomerID, &x.Phone, &x.Owner, &x.Status, &x.Version, &x.Total, &x.Subtotal, &x.Discount, &valid, &x.Booking, &x.Reason, &x.CreatedAt, &x.UpdatedAt, &x.DecidedAt)
	if valid.Valid {
		v := clock.Format(valid.Time)
		x.ValidUntil = &v
	}
	return x, err
}

// List (١.١) «الكل» يشوف كل العروض، وغيره اللي سواها بس. 50 بالصفحة بلا بنود.
func (s *Service) List(ctx context.Context, by core.Actor, status, q string, offset int) ([]Summary, Level, error) {
	lv := s.Level(ctx, by)
	where, args := []string{"true"}, []any{}
	if lv != LevelAll {
		args = append(args, by.ID)
		where = append(where, fmt.Sprintf("q.owner_id::text = $%d", len(args)))
	}
	if status != "" {
		if StatusAr[status] == "" {
			return nil, lv, uerr{Msg: "حالة مو معروفة"}
		}
		args = append(args, status)
		where = append(where, fmt.Sprintf("q.status = $%d", len(args)))
	}
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+httpx.LikeEscape(strings.ToLower(q))+"%") // L28: % و _ حرفية
		where = append(where, fmt.Sprintf("(lower(q.code) LIKE $%d OR lower(c.name) LIKE $%d OR c.phone LIKE $%d)", len(args), len(args), len(args)))
	}
	args = append(args, max(offset, 0))
	rows, err := s.DB.QueryContext(ctx, sumSQL+`WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(` ORDER BY q.updated_at DESC LIMIT 50 OFFSET $%d`, len(args)), args...)
	if err != nil {
		return nil, lv, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		x, err := scanSum(rows)
		if err != nil {
			return nil, lv, err
		}
		out = append(out, x)
	}
	return out, lv, rows.Err()
}

type Line struct {
	Kind        string  `json:"kind"`
	ServiceID   *string `json:"serviceId"`
	Item        *string `json:"item"`
	ProductID   *string `json:"productId"`
	Description string  `json:"description"`
	UnitLabel   *string `json:"unitLabel"`
	Qty         float64 `json:"qty"`
	UnitPrice   int64   `json:"unitPrice"`
	Total       int64   `json:"total"`
}

type Version struct {
	Number     int        `json:"number"`
	State      string     `json:"state"`
	Discount   Discount   `json:"discount"`
	Sums       Sums       `json:"sums"`
	Words      string     `json:"words"` // ٢.٥ الصافي بالحروف
	Terms      *string    `json:"terms"`
	Notes      *string    `json:"notes"`
	PricedOn   *string    `json:"pricedOn"`
	ValidUntil *string    `json:"validUntil"`
	IssuedAt   *time.Time `json:"issuedAt"`
	IssuedBy   *string    `json:"issuedBy"`
	Lines      []Line     `json:"lines"`
}

type Event struct {
	Kind    string    `json:"kind"`
	From    *string   `json:"from"`
	To      *string   `json:"to"`
	Version *int      `json:"version"`
	Reason  *string   `json:"reason"`
	By      *string   `json:"by"`
	At      time.Time `json:"at"`
}

type Detail struct {
	Summary
	Level    Level     `json:"level"` // ٠ يسوي · ١ عروضه · ٢ الكل
	Versions []Version `json:"versions"`
	Events   []Event   `json:"events"`
	Profile  *Profile  `json:"profile"` // بروشور العرض الأولي (nil = تلقائي)
}

func (s *Service) visible(ctx context.Context, by core.Actor, id string) (Summary, Level, error) {
	lv := s.Level(ctx, by)
	x, err := scanSum(s.DB.QueryRowContext(ctx, sumSQL+`WHERE q.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return x, lv, notFound
	}
	if err != nil {
		return x, lv, err
	}
	var owner string
	if err := s.DB.QueryRowContext(ctx, `SELECT owner_id FROM quotations WHERE id = $1`, x.ID).Scan(&owner); err != nil {
		return x, lv, err
	}
	if lv != LevelAll && owner != by.ID {
		// ١.٢ مو إلك = «مو موجود» + سطر بالسجل
		audit.Record(ctx, s.DB, audit.FromActor(by, audit.Entry{Action: ActCreate, TargetType: "quotation", TargetID: x.ID, Reason: "حاول يفتح عرض مو إله", Outcome: "denied"}))
		return x, lv, notFound
	}
	return x, lv, nil
}

func (s *Service) versions(ctx context.Context, id string, only int) ([]Version, error) {
	q := `SELECT v.id, v.number, v.state, COALESCE(v.discount_kind, ''), v.discount_value, v.subtotal, v.discount, v.tax_pct, v.tax, v.total, v.terms, v.notes,
		v.priced_on, v.valid_until, v.issued_at, a.display_name FROM quotation_versions v LEFT JOIN accounts a ON a.id = v.issued_by WHERE v.quotation_id::text = $1`
	args := []any{id}
	if only > 0 {
		q += ` AND v.number = $2`
		args = append(args, only)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY v.number DESC`, args...)
	if err != nil {
		return nil, err
	}
	var out []Version
	var ids []string
	for rows.Next() {
		var v Version
		var vid string
		var priced, valid sql.NullTime
		if err := rows.Scan(&vid, &v.Number, &v.State, &v.Discount.Kind, &v.Discount.Value, &v.Sums.Subtotal, &v.Sums.Discount, &v.Sums.TaxPct, &v.Sums.Tax, &v.Sums.Total,
			&v.Terms, &v.Notes, &priced, &valid, &v.IssuedAt, &v.IssuedBy); err != nil {
			rows.Close()
			return nil, err
		}
		if priced.Valid {
			p := clock.Format(priced.Time)
			v.PricedOn = &p
		}
		if valid.Valid {
			p := clock.Format(valid.Time)
			v.ValidUntil = &p
		}
		if v.Sums.Subtotal > 0 {
			v.Sums.DiscountPct = float64(int64(float64(v.Sums.Discount)/float64(v.Sums.Subtotal)*10000)) / 100
		}
		v.Words = Words(v.Sums.Total) + " دينار عراقي"
		out = append(out, v)
		ids = append(ids, vid)
	}
	rows.Close()
	for i, vid := range ids {
		lines, err := s.DB.QueryContext(ctx, `SELECT kind, service_id, item_code, product_id, description, unit_label, qty, unit_price, total FROM quotation_lines WHERE version_id = $1 ORDER BY sort`, vid)
		if err != nil {
			return nil, err
		}
		out[i].Lines = []Line{}
		for lines.Next() {
			var l Line
			if err := lines.Scan(&l.Kind, &l.ServiceID, &l.Item, &l.ProductID, &l.Description, &l.UnitLabel, &l.Qty, &l.UnitPrice, &l.Total); err != nil {
				lines.Close()
				return nil, err
			}
			out[i].Lines = append(out[i].Lines, l)
		}
		lines.Close()
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, by core.Actor, id string) (Detail, error) {
	x, lv, err := s.visible(ctx, by, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Summary: x, Level: lv, Events: []Event{}}
	if d.Versions, err = s.versions(ctx, x.ID, 0); err != nil {
		return d, err
	}
	if d.Profile, err = s.profile(ctx, x.ID); err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT e.kind, e.from_status, e.to_status, e.version, e.reason, a.display_name, e.at FROM quotation_events e
		LEFT JOIN accounts a ON a.id = e.by_id WHERE e.quotation_id = $1 ORDER BY e.id`, x.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Kind, &e.From, &e.To, &e.Version, &e.Reason, &e.By, &e.At); err != nil {
			return d, err
		}
		d.Events = append(d.Events, e)
	}
	return d, rows.Err()
}

// Print (٥.٢) نسخة للطباعة: المُصدَرة بس (المسودة ما تنطبع للزبون)، ويا اسم الشركة الرسمي وبيانات الزبون.
type Print struct {
	Company  string  `json:"company"`
	Code     string  `json:"code"`
	Customer string  `json:"customer"`
	Contact  *string `json:"contact"`
	Phone    string  `json:"phone"`
	Address  string  `json:"address"`
	Owner    string  `json:"owner"`
	Version
}

func (s *Service) Print(ctx context.Context, by core.Actor, id string, n int) (Print, error) {
	x, _, err := s.visible(ctx, by, id)
	if err != nil {
		return Print{}, err
	}
	vs, err := s.versions(ctx, x.ID, n)
	if err != nil {
		return Print{}, err
	}
	if len(vs) == 0 || vs[0].State != "issued" {
		return Print{}, httpx.NotFound{Msg: "النسخة مو موجودة أو مو مُصدَرة (المسودة ما تنطبع للزبون)"}
	}
	p := Print{Code: x.Code, Customer: x.Customer, Phone: x.Phone, Owner: x.Owner, Version: vs[0]}
	cfg, err := loadConfig(ctx, s.DB)
	if err != nil {
		return p, err
	}
	p.Company = cfg.company
	err = s.DB.QueryRowContext(ctx, `SELECT c.contact_name, concat_ws('، ', g.name_ar, d.name_ar, l.name_ar, c.address_text) FROM customers c
		LEFT JOIN geo_divisions g ON g.code = c.governorate_code LEFT JOIN geo_divisions d ON d.code = c.district_code LEFT JOIN geo_localities l ON l.id = c.locality_id
		WHERE c.id = $1`, x.CustomerID).Scan(&p.Contact, &p.Address)
	return p, err
}

// ═══ الإعدادات وقوالب الشروط ═══

type Config struct {
	ValidityDays     int     `json:"validityDays"`
	DiscountLimitPct float64 `json:"discountLimitPct"`
	TaxPct           float64 `json:"taxPct"`
	CompanyName      string  `json:"companyName"`
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	c, err := loadConfig(ctx, s.DB)
	return Config{ValidityDays: c.validity, DiscountLimitPct: c.limit, TaxPct: c.tax, CompanyName: c.company}, err
}

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	c.CompanyName = httpx.CleanName(c.CompanyName)
	switch {
	case c.ValidityDays < 1 || c.ValidityDays > 365:
		return uerr{Msg: "الصلاحية من يوم لـ365"}
	case c.DiscountLimitPct < 0 || c.DiscountLimitPct > 100 || c.TaxPct < 0 || c.TaxPct > 100:
		return uerr{Msg: "النسب من 0 لـ100"}
	case utf8.RuneCountInString(c.CompanyName) < 2 || utf8.RuneCountInString(c.CompanyName) > 120: // L16: حد العمود — 400 مو 500
		return uerr{Msg: "اسم الشركة الرسمي (لحد 120 حرف)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE quotations_config SET validity_days = $1, discount_limit_pct = $2, tax_pct = $3, company_name = $4, updated_by = $5, updated_at = now()`,
			c.ValidityDays, c.DiscountLimitPct, c.TaxPct, c.CompanyName, by.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSettings, TargetType: "quotations_config", TargetID: "config", Changes: c}))
	})
}

type Terms struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Body      string  `json:"body"`
	IsDefault bool    `json:"isDefault"`
	Active    bool    `json:"active"`
	Reason    *string `json:"reason,omitempty"`
}

func (s *Service) TermsList(ctx context.Context, all bool) ([]Terms, error) {
	q := `SELECT id, name, body, is_default, active, reason FROM quotation_terms`
	if !all {
		q += ` WHERE active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY is_default DESC, active DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Terms{}
	for rows.Next() {
		var t Terms
		if err := rows.Scan(&t.ID, &t.Name, &t.Body, &t.IsDefault, &t.Active, &t.Reason); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type TermsIn struct {
	Name      string `json:"name"`
	Body      string `json:"body"`
	IsDefault bool   `json:"isDefault"`
}

// SaveTerms يضيف قالب (id فاضي) أو يعدّله. تعديل القالب ما يغيّر العروض القديمة — الشروط تنحفظ ويا كل نسخة (٥.١).
func (s *Service) SaveTerms(ctx context.Context, by core.Actor, id string, in TermsIn) (string, error) {
	in.Name, in.Body = strings.Join(strings.Fields(in.Name), " "), strings.TrimSpace(in.Body)
	if l := utf8.RuneCountInString(in.Name); l < 2 || l > 80 {
		return "", uerr{Msg: "اسم القالب من 2 لـ80 حرف"}
	}
	if l := utf8.RuneCountInString(in.Body); l < 10 || l > 10000 {
		return "", uerr{Msg: "نص الشروط من 10 لـ10000 حرف"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if in.IsDefault {
			if _, err := tx.ExecContext(ctx, `UPDATE quotation_terms SET is_default = false WHERE is_default AND id::text <> $1`, id); err != nil {
				return err
			}
		}
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO quotation_terms (name, body, is_default, created_by) VALUES ($1, $2, $3, $4) RETURNING id`, in.Name, in.Body, in.IsDefault, by.ID).Scan(&id); err != nil {
				if strings.Contains(err.Error(), "duplicate key") {
					return uerr{Msg: "اسم القالب مستعمل"}
				}
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE quotation_terms SET name = $2, body = $3, is_default = $4, updated_at = now() WHERE id::text = $1 AND active`, id, in.Name, in.Body, in.IsDefault)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "القالب مو موجود أو موقوف"}
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSettings, TargetType: "quotation_terms", TargetID: id, Changes: in}))
	})
	return id, err
}

func (s *Service) StopTerms(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE quotation_terms SET active = false, is_default = false, reason = $2 WHERE id::text = $1 AND active`, id, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "القالب مو موجود أو موقوف"}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSettings, TargetType: "quotation_terms", TargetID: id, Reason: reason}))
	})
}
