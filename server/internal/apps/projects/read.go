package projects

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"alamani/internal/apps/media"
	"alamani/internal/core"
)

type Project struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	NameAr       string     `json:"nameAr"`
	CustomerID   string     `json:"customerId"`
	Customer     string     `json:"customer"`
	Booking      *string    `json:"booking"`
	OwnerID      string     `json:"ownerId"`
	Owner        string     `json:"owner"`
	Stage        int        `json:"stage"`
	StageAr      string     `json:"stageAr"`
	Status       string     `json:"status"`
	StatusAr     string     `json:"statusAr"`
	Reason       *string    `json:"reason"`
	Quotation    *string    `json:"quotation"` // رقم العرض
	QuoteStatus  *string    `json:"quoteStatus"`
	Value        *int64     `json:"value"`  // قيمة العقد (٤.١)
	Signed       bool       `json:"signed"` // موقّع (٤.٢)
	Paid         int64      `json:"paid"`   // المؤكد
	Pending      int64      `json:"pending"`
	LastMoveAt   time.Time  `json:"lastMoveAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	ClosedAt     *time.Time `json:"closedAt"`
	UnpaidReason *string    `json:"unpaidReason,omitempty"`
	WorkTypeID   *string    `json:"workTypeId"`
	WorkType     *string    `json:"workType"`
	// حدود المراحل (نقل «حدود مراحل المشروع» القديمة 12-10)
	StageSince  time.Time `json:"stageSince"`
	StageDays   int       `json:"stageDays"`
	StageLimit  int       `json:"stageLimit"`
	OverLimit   bool      `json:"overLimit"`
	DelayReason *string   `json:"delayReason"` // آخر سبب تأخير مكتوب لهالمرحلة
}

const projCols = `p.id, p.code, p.name_ar, p.customer_id, c.name, b.code, p.owner_id, o.display_name, p.stage, p.status, p.reason, q.code, q.status,
	COALESCE(p.contract_value, (SELECT v.total FROM quotation_versions v WHERE v.quotation_id = q.id AND v.state = 'issued' AND q.status = 'accepted' ORDER BY v.number DESC LIMIT 1)),
	p.contract_signed_at IS NOT NULL,
	(SELECT COALESCE(sum(amount), 0) FROM project_payments y WHERE y.project_id = p.id AND y.status = 'confirmed'),
	(SELECT COALESCE(sum(amount), 0) FROM project_payments y WHERE y.project_id = p.id AND y.status = 'pending'),
	p.last_move_at, p.created_at, p.closed_at, p.unpaid_reason, p.work_type_id, wt.name_ar,
	COALESCE((SELECT max(e.at) FROM project_events e WHERE e.project_id = p.id AND e.kind = 'stage'), p.created_at),
	(SELECT r.reason FROM project_delay_reasons r WHERE r.project_id = p.id AND r.stage = p.stage ORDER BY r.at DESC LIMIT 1)
	FROM projects p JOIN customers c ON c.id = p.customer_id JOIN accounts o ON o.id = p.owner_id LEFT JOIN settings_items wt ON wt.id = p.work_type_id
	LEFT JOIN bookings b ON b.id = p.booking_id LEFT JOIN quotations q ON q.id = p.quotation_id`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var x Project
	err := sc.Scan(&x.ID, &x.Code, &x.NameAr, &x.CustomerID, &x.Customer, &x.Booking, &x.OwnerID, &x.Owner, &x.Stage, &x.Status, &x.Reason, &x.Quotation, &x.QuoteStatus,
		&x.Value, &x.Signed, &x.Paid, &x.Pending, &x.LastMoveAt, &x.CreatedAt, &x.ClosedAt, &x.UnpaidReason, &x.WorkTypeID, &x.WorkType, &x.StageSince, &x.DelayReason)
	x.StageAr, x.StatusAr = StageAr[x.Stage], StatusAr[x.Status]
	return x, err
}

type Filter struct {
	Status string // open (الافتراضي: ماشي + بانتظار الزبون) · active · hold · done · rejected · all
	Stage  int
	Q      string
	Work   string // نوع العمل (settings_items.id)
}

// List (٢.١) الكل للرئيس والنائب، ومشاريعه للعضو. mine = اللي صاحبها أو موجّهة إله (لأي موظف).
func (s *Service) List(ctx context.Context, by core.Actor, f Filter, mine bool) ([]Project, error) {
	conds, args := []string{}, []any{}
	add := func(c string, v ...any) {
		for _, x := range v {
			args = append(args, x)
			c = strings.Replace(c, "$?", fmt.Sprintf("$%d", len(args)), 1)
		}
		conds = append(conds, c)
	}
	if mine { // نفس شرط open: صاحبه، الموجّه إله، كادر الزيارة، ومدير الهندسية على المتصعّد/تعديل العقد
		args = append(args, by.ID, s.today())
		a, d := fmt.Sprintf("$%d::uuid", len(args)-1), fmt.Sprintf("$%d::date", len(args))
		conds = append(conds, `(p.owner_id = `+a+` OR `+viewerSQL("p.id", a)+` OR `+readerSQL("p.id", a, d)+`)`)
	} else if s.Level(ctx, by) != LevelAll {
		add(`p.owner_id = $?`, by.ID)
	}
	switch f.Status {
	case "", "open":
		conds = append(conds, `p.status IN ('active','hold')`)
	case "all":
	default:
		add(`p.status = $?`, f.Status)
	}
	if f.Stage >= 1 && f.Stage <= 8 {
		add(`p.stage = $?`, f.Stage)
	}
	if f.Work != "" {
		add(`p.work_type_id::text = $?`, f.Work)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add(`(lower(p.name_ar) LIKE $? OR lower(p.code) LIKE $? OR lower(c.name) LIKE $?)`, "%"+strings.ToLower(q)+"%", "%"+strings.ToLower(q)+"%", "%"+strings.ToLower(q)+"%")
	}
	if len(conds) == 0 {
		conds = append(conds, "true")
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+projCols+` WHERE `+strings.Join(conds, " AND ")+` ORDER BY p.status = 'active' DESC, p.last_move_at LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	lim, err := s.limitMap(ctx)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		x, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		s.judgeLimit(&x, lim)
		out = append(out, x)
	}
	return out, rows.Err()
}

// StageCounts بطاقات المراحل فوگ الصفحة (بنفس نطاق القائمة، المفتوحة).
func (s *Service) StageCounts(ctx context.Context, by core.Actor) (map[int]int, error) {
	q, args := `SELECT stage, count(*) FROM projects WHERE status IN ('active','hold')`, []any{}
	if s.Level(ctx, by) != LevelAll {
		q += ` AND owner_id = $1`
		args = append(args, by.ID)
	}
	rows, err := s.DB.QueryContext(ctx, q+` GROUP BY stage`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var k, n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

type Photo struct {
	ID      string    `json:"id"`
	Stage   int       `json:"stage"`
	StageAr string    `json:"stageAr"`
	Caption *string   `json:"caption"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

type Report struct {
	Kind    string    `json:"kind"`
	KindAr  string    `json:"kindAr"`
	StageAr string    `json:"stageAr"`
	Body    string    `json:"body"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

type Event struct {
	Kind string    `json:"kind"`
	From *string   `json:"from"`
	To   *string   `json:"to"`
	Note *string   `json:"note"`
	By   *string   `json:"by"`
	At   time.Time `json:"at"`
}

type Viewer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Change struct {
	Old    int64     `json:"old"`
	New    int64     `json:"new"`
	Reason string    `json:"reason"`
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

type Detail struct {
	Project
	Manage   bool         `json:"manage"` // يدير (لو يشوف بس)
	Upload   bool         `json:"upload"` // يرفع صور وتقارير (الموجّه إله والكادر — مو القراءة بس)
	Notes    *string      `json:"notes"`
	Viewers  []Viewer     `json:"viewers"`
	Photos   []Photo      `json:"photos"`
	Reports  []Report     `json:"reports"`
	Media    *media.Brief `json:"media"` // ت٦٨ آخر تحويل للإعلام
	Payments []Payment    `json:"payments"`
	Changes  []Change     `json:"changes"`
	Visits   []Visit      `json:"visits"`   // ٥.١
	Deadline *Deadline    `json:"deadline"` // ٦.٢ المهلة المفتوحة
	Watched  bool         `json:"watched"`  // 👁️ المراقب متابع
	Events   []Event      `json:"events"`
}

type Deadline struct {
	Due  time.Time `json:"due"`
	Note string    `json:"note"`
}

func (s *Service) Get(ctx context.Context, by core.Actor, id string) (Detail, error) {
	var d Detail
	err := s.tx(ctx, func(tx *sql.Tx) error {
		h, acc, err := s.open(ctx, tx, by, id, readAccess)
		if err != nil {
			return err
		}
		d.Manage, d.Upload = acc == manageAccess, acc >= viewAccess
		if d.Project, err = scanProject(tx.QueryRowContext(ctx, `SELECT `+projCols+` WHERE p.id = $1`, h.id)); err != nil {
			return err
		}
		lim, err := s.limitMap(ctx)
		if err != nil {
			return err
		}
		s.judgeLimit(&d.Project, lim)
		if err := tx.QueryRowContext(ctx, `SELECT notes FROM projects WHERE id = $1`, h.id).Scan(&d.Notes); err != nil {
			return err
		}
		each := func(q string, fn func(*sql.Rows) error) error {
			rows, err := tx.QueryContext(ctx, q, h.id)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				if err := fn(rows); err != nil {
					return err
				}
			}
			return rows.Err()
		}
		d.Viewers, d.Photos, d.Reports, d.Changes, d.Events = []Viewer{}, []Photo{}, []Report{}, []Change{}, []Event{}
		if err := each(`SELECT a.id, a.display_name FROM project_viewers v JOIN accounts a ON a.id = v.account_id WHERE v.project_id = $1 AND v.active ORDER BY a.display_name`, func(r *sql.Rows) error {
			var v Viewer
			err := r.Scan(&v.ID, &v.Name)
			d.Viewers = append(d.Viewers, v)
			return err
		}); err != nil {
			return err
		}
		if err := each(`SELECT f.id, f.stage, f.caption, a.display_name, f.at FROM project_photos f JOIN accounts a ON a.id = f.by_id WHERE f.project_id = $1 ORDER BY f.at DESC`, func(r *sql.Rows) error {
			var p Photo
			err := r.Scan(&p.ID, &p.Stage, &p.Caption, &p.By, &p.At)
			p.StageAr = StageAr[p.Stage]
			d.Photos = append(d.Photos, p)
			return err
		}); err != nil {
			return err
		}
		if err := each(`SELECT r.kind, r.stage, r.body, a.display_name, r.at FROM project_reports r JOIN accounts a ON a.id = r.by_id WHERE r.project_id = $1 ORDER BY r.at DESC`, func(r *sql.Rows) error {
			var x Report
			var st int
			err := r.Scan(&x.Kind, &st, &x.Body, &x.By, &x.At)
			x.KindAr, x.StageAr = ReportAr[x.Kind], StageAr[st]
			d.Reports = append(d.Reports, x)
			return err
		}); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT `+payCols+` WHERE y.project_id = $1 ORDER BY y.paid_on DESC`, h.id)
		if err != nil {
			return err
		}
		if d.Payments, err = scanPayments(rows); err != nil {
			return err
		}
		vr, err := tx.QueryContext(ctx, `SELECT `+visitCols+` WHERE v.project_id = $1 ORDER BY v.day DESC, v.start_min DESC`, h.id)
		if err != nil {
			return err
		}
		if d.Visits, err = scanVisits(vr); err != nil {
			return err
		}
		var dl Deadline
		if err := tx.QueryRowContext(ctx, `SELECT due, note FROM project_deadlines WHERE project_id = $1 AND status = 'open'`, h.id).Scan(&dl.Due, &dl.Note); err == nil {
			d.Deadline = &dl
		} else if err != sql.ErrNoRows {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project_watchers WHERE project_id = $1 AND active)`, h.id).Scan(&d.Watched); err != nil {
			return err
		}
		if err := each(`SELECT old_value, new_value, reason, status, at FROM project_contract_changes WHERE project_id = $1 ORDER BY at DESC`, func(r *sql.Rows) error {
			var c Change
			err := r.Scan(&c.Old, &c.New, &c.Reason, &c.Status, &c.At)
			d.Changes = append(d.Changes, c)
			return err
		}); err != nil {
			return err
		}
		return each(`SELECT e.kind, e.from_v, e.to_v, e.note, a.display_name, e.at FROM project_events e LEFT JOIN accounts a ON a.id = e.by_id WHERE e.project_id = $1 ORDER BY e.id`, func(r *sql.Rows) error {
			var e Event
			err := r.Scan(&e.Kind, &e.From, &e.To, &e.Note, &e.By, &e.At)
			d.Events = append(d.Events, e)
			return err
		})
	})
	if err == nil && s.Media != nil {
		d.Media, err = s.Media.ForProject(ctx, d.ID)
	}
	return d, err
}

type Opt struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Options (للصفحة) أعضاء المشاريع (للتوجيه) والموظفين (للموجّه إلهم) وعروض زبون المشروع اللي يشوفها (project = المشروع اللي يديره).
func (s *Service) Options(ctx context.Context, by core.Actor, project string) (map[string][]Opt, error) {
	out := map[string][]Opt{"members": {}, "staff": {}, "quotes": {}}
	q := func(key, sql string, args ...any) error {
		rows, err := s.DB.QueryContext(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o Opt
			if err := rows.Scan(&o.ID, &o.Name); err != nil {
				return err
			}
			out[key] = append(out[key], o)
		}
		return rows.Err()
	}
	if err := q("members", `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action IN ($2, $3)) ORDER BY a.display_name`, s.today(), string(ActOwn), string(ActAll)); err != nil {
		return nil, err
	}
	if err := q("staff", `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active ORDER BY display_name`); err != nil {
		return nil, err
	}
	if project != "" {
		// C46: عروض الزبون اللي يشوفها بس (نفس شرط LinkQuote) — مو كل عروض الزبون بأرقامها
		var h head
		if err := s.tx(ctx, func(tx *sql.Tx) error {
			var err error
			h, _, err = s.open(ctx, tx, by, project, manageAccess)
			return err
		}); err != nil {
			return nil, err
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT q.id, q.code || ' — ' || q.status, q.owner_id FROM quotations q WHERE q.customer_id = $1 AND q.status NOT IN ('rejected','withdrawn','expired')
			AND q.booking_id IS NULL AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.quotation_id = q.id) ORDER BY q.created_at DESC`, h.customer)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var o Opt
			var owner string
			if err := rows.Scan(&o.ID, &o.Name, &owner); err != nil {
				return nil, err
			}
			if s.quoteVisible(ctx, by, owner, h.owner) {
				out["quotes"] = append(out["quotes"], o)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
