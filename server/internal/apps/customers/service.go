// Package customers — سجل الزبون: بلا تكرار (الهاتف موحّد وما يتكرر، الاسم رباعي)، البحث، الدمج وفكّه، وVIP.
// القواعد: docs/rules/CUSTOMERS.md (معتمدة 12-03).
package customers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

const (
	MergeFlow = "customers.merge"
	VIPFlow   = "customers.vip"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: MergeFlow, App: "customers", LabelAr: "دمج زبون مكرر", OnClose: onMergeClose})
	workflow.RegisterFlow(workflow.Flow{Code: VIPFlow, App: "customers", LabelAr: "زبون شخصية مهمة (VIP)", OnClose: onVIPClose})
}

type Service struct {
	DB  *sql.DB
	WF  *workflow.Service
	Now func() time.Time
	// Open (٥.٦) مصدر الشكاوى المفتوحة لكل زبون (تطبيق quality يربطه بـmain): أصحابها يطلعون أول ويا شارة.
	Open OpenSource
	// GPS (OUTPUTS «وعدد أجهزة الجي بي اس») عدد أجهزة كل زبون — تطبيق gps يربطه بـmain.
	GPS DeviceSource
}

type DeviceSource interface {
	DeviceCounts(ctx context.Context, customerIDs []string) (map[string]int, error)
}

type OpenSource interface {
	OpenCustomers(ctx context.Context) (map[string]int, error)
}

func New(db *sql.DB, wf *workflow.Service) *Service { return &Service{DB: db, WF: wf, Now: time.Now} }

type uerr = httpx.UserError

var errNoCustomer = httpx.NotFound{Msg: "الزبون مو موجود"}

type q interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// ═══ القواعد ═══

var nonDigit = regexp.MustCompile(`[^0-9]`)

// LatinDigits الأرقام العربية/الهندية ← لاتينية.
func LatinDigits(p string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		}
		return r
	}, p)
}

// NormalizePhone (٢.٢) أي كتابة لرقم موبايل عراقي ← 07XXXXXXXXX. غلط = "".
func NormalizePhone(p string) string {
	p = LatinDigits(strings.TrimSpace(p))
	d := nonDigit.ReplaceAllString(p, "")
	switch {
	case strings.HasPrefix(d, "00964"):
		d = "0" + d[5:]
	case strings.HasPrefix(d, "964"):
		d = "0" + d[3:]
	case len(d) == 10 && strings.HasPrefix(d, "7"):
		d = "0" + d
	}
	if len(d) != 11 || !strings.HasPrefix(d, "07") {
		return ""
	}
	return d
}

// cleanName يلم الفراغات ويشيل حروف الاتجاه والمخفية (مراجعة الهجوم L4/L27 — الاسم ما ينقلب بعين غيرك).
func cleanName(n string) string { return httpx.CleanName(n) }

// ═══ القراءة ═══

type Customer struct {
	ID          string      `json:"id"`
	Code        string      `json:"code"`
	Kind        string      `json:"kind"`
	Name        string      `json:"name"`
	ContactName *string     `json:"contactName"`
	Phone       string      `json:"phone"`
	Phone2      *string     `json:"phone2"`
	Address     geo.Address `json:"address"`
	Notes       *string     `json:"notes"`
	VIP         bool        `json:"vip"`
	VIPTitle    *string     `json:"vipTitle"`
	MergedInto  *string     `json:"mergedInto"`
	Active      bool        `json:"active"`
	Reason      *string     `json:"reason,omitempty"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

const cols = `id, code, kind, name, contact_name, phone, phone2, COALESCE(governorate_code, ''), COALESCE(district_code, ''), COALESCE(subdistrict_code, ''),
	COALESCE(locality_id::text, ''), COALESCE(address_text, ''), notes, vip, vip_title, merged_into, active, reason, created_at, updated_at`

func scan(sc interface{ Scan(...any) error }) (Customer, error) {
	var c Customer
	err := sc.Scan(&c.ID, &c.Code, &c.Kind, &c.Name, &c.ContactName, &c.Phone, &c.Phone2, &c.Address.GovernorateCode, &c.Address.DistrictCode,
		&c.Address.SubdistrictCode, &c.Address.LocalityID, &c.Address.Text, &c.Notes, &c.VIP, &c.VIPTitle, &c.MergedInto, &c.Active, &c.Reason, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

type Page struct {
	List  []Customer     `json:"list"`
	Total int            `json:"total"`
	Open  map[string]int `json:"open"` // شكاوى مفتوحة لزبائن هالصفحة
	GPS   map[string]int `json:"gps"`  // أجهزة الـGPS المسلّمة لزبائن هالصفحة
}

// Search (OUTPUTS) بالاسم أو الهاتف أو الكود. المدموج ما يطلع إلا إذا طلبته.
func (s *Service) Search(ctx context.Context, text string, merged bool, offset int) (Page, error) {
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+strconv.Itoa(len(args))))
	}
	if !merged {
		where = append(where, "merged_into IS NULL")
	}
	text = strings.TrimSpace(text)
	// مراجعة 12-04 (ثانية): الأرقام العربية و00964 مثل الحفظ بالضبط
	if d := nonDigit.ReplaceAllString(LatinDigits(text), ""); len(d) >= 4 && len(d) >= len([]rune(text))/2 {
		switch {
		case strings.HasPrefix(d, "00964"):
			d = "0" + d[5:]
		case strings.HasPrefix(d, "964"):
			d = "0" + d[3:]
		}
		add("(phone LIKE '%' || $? || '%' OR phone2 LIKE '%' || $? || '%' OR code ILIKE '%' || $? || '%')", d)
	} else if text != "" {
		add("(name ILIKE '%' || $? || '%' OR contact_name ILIKE '%' || $? || '%' OR code ILIKE '%' || $? || '%')", httpx.LikeEscape(text)) // L28: % و _ حرفية
	}
	if offset < 0 {
		offset = 0
	}
	w := strings.Join(where, " AND ")
	var p Page
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM customers WHERE `+w, args...).Scan(&p.Total); err != nil {
		return p, err
	}
	open := map[string]int{}
	if s.Open != nil {
		var err error
		if open, err = s.Open.OpenCustomers(ctx); err != nil {
			return p, err
		}
	}
	ids := make([]string, 0, len(open))
	for id := range open {
		ids = append(ids, id)
	}
	args = append(args, pq.Array(ids), offset)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM customers WHERE `+w+` ORDER BY active DESC, (id::text = ANY($`+strconv.Itoa(len(args)-1)+`)) DESC, vip DESC, name LIMIT 50 OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	p.List, p.Open = []Customer{}, map[string]int{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return p, err
		}
		if n := open[c.ID]; n > 0 {
			p.Open[c.ID] = n
		}
		p.List = append(p.List, c)
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	rows.Close()
	p.GPS = map[string]int{}
	if s.GPS != nil && len(p.List) > 0 {
		ids := make([]string, len(p.List))
		for i, c := range p.List {
			ids[i] = c.ID
		}
		if p.GPS, err = s.GPS.DeviceCounts(ctx, ids); err != nil {
			return p, err
		}
	}
	return p, nil
}

// Pick اختيار زبون بفورم إنشاء (حجز، عرض، مشروع): الكود والاسم وآخر ٤ من الهاتف بس.
type Pick struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	Phone string `json:"phone"` // «…1234»
}

// Pick مراجعة الهجوم C9/C17: الفورم ما ينادي /customers (customers.view) — بحث ضيق تحت فعل الصفحة نفسها.
// الهاتف بالضبط بس (جزء منه ويا آخر ٤ يبني الرقم)، والاسم/الكود جزء، والموقوف والمدموج ما يطلعون.
func (s *Service) Pick(ctx context.Context, text string) ([]Pick, error) {
	out := []Pick{}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < 2 || utf8.RuneCountInString(text) > 100 {
		return out, nil
	}
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, code, name, right(phone, 4) FROM customers
		WHERE merged_into IS NULL AND active AND (name ILIKE '%' || $1 || '%' OR contact_name ILIKE '%' || $1 || '%' OR code ILIKE '%' || $1 || '%'
			OR ($2 <> '' AND (phone = $2 OR phone2 = $2)))
		ORDER BY vip DESC, name LIMIT 10`, like, NormalizePhone(text))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Pick
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Phone); err != nil {
			return nil, err
		}
		p.Phone = "…" + p.Phone
		out = append(out, p)
	}
	return out, rows.Err()
}

type Detail struct {
	Customer
	MergedFrom []Customer `json:"mergedFrom"` // المكررات اللي اندمجت بيه
	Target     *Customer  `json:"target"`     // إذا هو مدموج: بمنو
	Merges     []Merge    `json:"merges"`
	VIPReqs    []VIPReq   `json:"vipRequests"`
	History    []Change   `json:"history"` // ٢.٥ «منو عدّل شنو» بملف الزبون نفسه (من السجل — القديم والجديد)
}

// Change سطر من سجل الزبون: الإضافة، التعديل ([القديم، الجديد] لكل حقل)، الإيقاف والتشغيل بسببه.
type Change struct {
	Action  string         `json:"action"`
	Changes map[string]any `json:"changes"`
	Reason  *string        `json:"reason"`
	By      *string        `json:"by"`
	At      time.Time      `json:"at"`
}

type Merge struct {
	ID         string     `json:"id"`
	SourceID   string     `json:"sourceId"`
	SourceName string     `json:"sourceName"`
	TargetID   string     `json:"targetId"`
	TargetName string     `json:"targetName"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	UndoneAt   *time.Time `json:"undoneAt"`
	UndoReason *string    `json:"undoReason"`
}

type VIPReq struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Title     *string   `json:"title"`
	Reason    string    `json:"reason"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) one(ctx context.Context, x q, id string) (Customer, error) {
	c, err := scan(x.QueryRowContext(ctx, `SELECT `+cols+` FROM customers WHERE id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, errNoCustomer
	}
	return c, err
}

func (s *Service) Get(ctx context.Context, id string) (Detail, error) {
	c, err := s.one(ctx, s.DB, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Customer: c, MergedFrom: []Customer{}, Merges: []Merge{}, VIPReqs: []VIPReq{}}
	if c.MergedInto != nil {
		t, err := s.one(ctx, s.DB, *c.MergedInto)
		if err != nil {
			return Detail{}, err
		}
		d.Target = &t
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM customers WHERE merged_into = $1 ORDER BY name`, c.ID)
	if err != nil {
		return Detail{}, err
	}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			rows.Close()
			return Detail{}, err
		}
		d.MergedFrom = append(d.MergedFrom, m)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT m.id, m.source_id, sc.name, m.target_id, tc.name, m.reason, m.status, m.created_at, m.undone_at, m.undo_reason
		FROM customer_merges m JOIN customers sc ON sc.id = m.source_id JOIN customers tc ON tc.id = m.target_id
		WHERE m.source_id = $1 OR m.target_id = $1 ORDER BY m.created_at DESC`, c.ID)
	if err != nil {
		return Detail{}, err
	}
	for rows.Next() {
		var m Merge
		if err := rows.Scan(&m.ID, &m.SourceID, &m.SourceName, &m.TargetID, &m.TargetName, &m.Reason, &m.Status, &m.CreatedAt, &m.UndoneAt, &m.UndoReason); err != nil {
			rows.Close()
			return Detail{}, err
		}
		d.Merges = append(d.Merges, m)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id, action, title, reason, status, created_at FROM customer_vip_requests WHERE customer_id = $1 ORDER BY created_at DESC`, c.ID)
	if err != nil {
		return Detail{}, err
	}
	for rows.Next() {
		var v VIPReq
		if err := rows.Scan(&v.ID, &v.Action, &v.Title, &v.Reason, &v.Status, &v.CreatedAt); err != nil {
			rows.Close()
			return Detail{}, err
		}
		d.VIPReqs = append(d.VIPReqs, v)
	}
	rows.Close()
	d.History, err = s.history(ctx, c.ID)
	return d, err
}

// history سجل الزبون نفسه (الأحدث أول، لحد 100): نفس أسطر شاشة التدقيق بهدف «customer»، الناجحة بس.
func (s *Service) history(ctx context.Context, id string) ([]Change, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.action, l.changes, l.reason, CASE WHEN l.actor_kind = 'system' THEN 'النظام' ELSE a.display_name END, l.at
		FROM audit_log l LEFT JOIN accounts a ON a.id = l.actor_id
		WHERE l.target_type = 'customer' AND l.target_id = $1 AND l.outcome = 'ok' AND (l.changes <> '{}'::jsonb OR l.reason IS NOT NULL) ORDER BY l.at DESC, l.id DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Change{}
	for rows.Next() {
		var c Change
		var raw []byte
		if err := rows.Scan(&c.Action, &raw, &c.Reason, &c.By, &c.At); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c.Changes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Family (للتطبيقات — ٣.٢) الزبون + كل المكررات المدموجة بيه: سجلاته (حجوزات، شكاوى) تنعرض للأصلي بلا ما تنتقل،
// فالدمج يرجع بلا ما نلمس جداول غيرنا.
func Family(ctx context.Context, x q, id string) ([]string, error) {
	rows, err := x.QueryContext(ctx, `SELECT id FROM customers WHERE id::text = $1 OR merged_into::text = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Check (للتطبيقات) الزبون موجود وفعال ومو مدموج — حتى السجلات الجديدة تنكتب على الأصلي.
func Check(ctx context.Context, x q, id string) error {
	var active bool
	var merged sql.NullString
	err := x.QueryRowContext(ctx, `SELECT active, merged_into FROM customers WHERE id::text = $1`, id).Scan(&active, &merged)
	if errors.Is(err, sql.ErrNoRows) {
		return uerr{Msg: "الزبون مو موجود"}
	}
	if err != nil {
		return err
	}
	if merged.Valid {
		return uerr{Msg: "هالزبون مدموج بزبون ثاني — استعمل الأصلي"}
	}
	if !active {
		return uerr{Msg: "الزبون موقوف"}
	}
	return nil
}

// IsVIP (للتطبيقات — ٤.٢).
func IsVIP(ctx context.Context, x q, id string) (bool, string, error) {
	var vip bool
	var title sql.NullString
	err := x.QueryRowContext(ctx, `SELECT vip, vip_title FROM customers WHERE id::text = $1`, id).Scan(&vip, &title)
	return vip, title.String, err
}

// ═══ الكتابة ═══

type In struct {
	Kind        string      `json:"kind"` // person · org (للجديد بس)
	Name        string      `json:"name"`
	ContactName string      `json:"contactName"`
	Phone       string      `json:"phone"`
	Phone2      string      `json:"phone2"`
	Address     geo.Address `json:"address"`
	Notes       string      `json:"notes"`
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// check يتحقق من القواعد ويرجّع الهواتف الموحّدة.
func (s *Service) check(ctx context.Context, kind string, in *In) error {
	in.Name, in.ContactName = cleanName(in.Name), cleanName(in.ContactName)
	switch kind {
	case "person":
		if len(strings.Fields(in.Name)) < 4 {
			return uerr{Msg: "اسم الزبون رباعي إجباري (مثلاً: أحمد علي حسين كاظم)"}
		}
		in.ContactName = ""
	case "org":
		if utf8.RuneCountInString(in.Name) < 2 {
			return uerr{Msg: "اسم الشركة/الجهة"}
		}
		if l := utf8.RuneCountInString(in.ContactName); l < 2 || l > 120 { // مراجعة 12-04 (ثانية): حد العمود — 400 مو 500
			return uerr{Msg: "اسم الشخص المسؤول بالشركة إجباري (لحد 120 حرف)"}
		}
	default:
		return uerr{Msg: "نوع الزبون: شخص أو شركة"}
	}
	if utf8.RuneCountInString(in.Name) > 160 {
		return uerr{Msg: "الاسم طويل"}
	}
	p := NormalizePhone(in.Phone)
	if p == "" {
		return uerr{Msg: "رقم الموبايل غلط (مثلاً 07701234567)"}
	}
	in.Phone = p
	if in.Phone2 != "" {
		if in.Phone2 = NormalizePhone(in.Phone2); in.Phone2 == "" || in.Phone2 == p {
			return uerr{Msg: "الرقم الثاني غلط أو نفس الأول"}
		}
	}
	in.Notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(in.Notes) > 1000 || utf8.RuneCountInString(in.Address.Text) > 300 {
		return uerr{Msg: "الملاحظات أو العنوان طويل"}
	}
	return geo.CheckAddress(ctx, s.DB, in.Address)
}

// phoneTaken (٢.٢) رسالة باسم الزبون صاحب الرقم بدل خطأ عام.
func (s *Service) phoneTaken(ctx context.Context, phone, except string) error {
	// مراجعة 12-04 (٢.٢): رقم المدموج محجوز هم — بدونه المكرر اللي انشال يرجع بزبون جديد
	var code, name string
	var mcode, mname sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT c.code, c.name, m.code, m.name FROM customers c LEFT JOIN customers m ON m.id = c.merged_into
		WHERE (c.phone = $1 OR c.phone2 = $1) AND c.id::text <> $2 AND (c.merged_into IS NULL OR c.merged_into::text <> $2) ORDER BY c.merged_into IS NOT NULL LIMIT 1`, phone, except).Scan(&code, &name, &mcode, &mname)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if mcode.Valid {
		return uerr{Msg: "الرقم " + phone + " لزبون مدموج بـ" + mname.String + " (" + mcode.String + ") — افتح ملف الأصلي"}
	}
	return uerr{Msg: "الرقم " + phone + " مسجّل للزبون " + name + " (" + code + ") — افتح ملفه بدل ما تسجله مرة ثانية"}
}

func (s *Service) Create(ctx context.Context, by core.Actor, in In) (Customer, error) {
	if err := s.check(ctx, in.Kind, &in); err != nil {
		return Customer{}, err
	}
	for _, p := range []string{in.Phone, in.Phone2} {
		if p != "" {
			if err := s.phoneTaken(ctx, p, ""); err != nil {
				return Customer{}, err
			}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Customer{}, err
	}
	defer tx.Rollback()
	a := in.Address
	c, err := scan(tx.QueryRowContext(ctx, `INSERT INTO customers (kind, name, contact_name, phone, phone2, governorate_code, district_code, subdistrict_code, locality_id, address_text, notes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12) RETURNING `+cols,
		in.Kind, in.Name, nz(in.ContactName), in.Phone, nz(in.Phone2), nz(a.GovernorateCode), nz(a.DistrictCode), nz(a.SubdistrictCode), nz(a.LocalityID), nz(strings.TrimSpace(a.Text)), nz(in.Notes), by.ID))
	if err != nil {
		if strings.Contains(err.Error(), "customers_phone_once") {
			return Customer{}, s.phoneTaken(ctx, in.Phone, "")
		}
		return Customer{}, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "customer", TargetID: c.ID, Changes: map[string]any{"created": c.Code, "kind": in.Kind}})); err != nil {
		return Customer{}, err
	}
	return c, tx.Commit()
}

func (s *Service) Update(ctx context.Context, by core.Actor, id string, in In) (Customer, error) {
	old, err := s.one(ctx, s.DB, id)
	if err != nil {
		return Customer{}, err
	}
	if old.MergedInto != nil {
		return Customer{}, uerr{Msg: "الزبون مدموج — عدّل الأصلي"}
	}
	if err := s.check(ctx, old.Kind, &in); err != nil {
		return Customer{}, err
	}
	for _, p := range []string{in.Phone, in.Phone2} {
		if p != "" {
			if err := s.phoneTaken(ctx, p, id); err != nil {
				return Customer{}, err
			}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Customer{}, err
	}
	defer tx.Rollback()
	a := in.Address
	c, err := scan(tx.QueryRowContext(ctx, `UPDATE customers SET name = $2, contact_name = $3, phone = $4, phone2 = $5, governorate_code = $6, district_code = $7,
		subdistrict_code = $8, locality_id = $9, address_text = $10, notes = $11, updated_by = $12, updated_at = now() WHERE id = $1 RETURNING `+cols,
		id, in.Name, nz(in.ContactName), in.Phone, nz(in.Phone2), nz(a.GovernorateCode), nz(a.DistrictCode), nz(a.SubdistrictCode), nz(a.LocalityID), nz(strings.TrimSpace(a.Text)), nz(in.Notes), by.ID))
	if err != nil {
		if strings.Contains(err.Error(), "customers_phone_once") {
			return Customer{}, s.phoneTaken(ctx, in.Phone, id)
		}
		return Customer{}, err
	}
	ch := map[string]any{}
	diff := func(k string, o, n any) {
		if o != n {
			ch[k] = []any{o, n}
		}
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	diff("name", old.Name, c.Name)
	diff("contactName", str(old.ContactName), str(c.ContactName))
	diff("phone", old.Phone, c.Phone)
	diff("phone2", str(old.Phone2), str(c.Phone2))
	diff("address", old.Address, c.Address)
	diff("notes", str(old.Notes), str(c.Notes))
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "customer", TargetID: id, Changes: ch})); err != nil {
		return Customer{}, err
	}
	return c, tx.Commit()
}

func (s *Service) SetActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	qy := `UPDATE customers SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3, updated_by = $2, updated_at = now() WHERE id::text = $1 AND active`
	args := []any{id, by.ID, reason}
	if active {
		qy, args = `UPDATE customers SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL, updated_by = $2, updated_at = now() WHERE id::text = $1 AND NOT active`, []any{id, by.ID}
	}
	res, err := tx.ExecContext(ctx, qy, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "الزبون مو موجود أو بنفس الحالة"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "customer", TargetID: id, Changes: map[string]any{"active": active}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ الطلبات بمحرك الموافقات ═══

func (s *Service) unitOf(ctx context.Context, x q, account string) (string, error) {
	var u string
	err := x.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, clock.Day(s.Now()), account).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		// L41: المالك بلا كرسي — الطلب من رأس الهيكل الفعال، والمحرك يحسمه بنفس اللحظة (مثل خصم العرض)
		if e := x.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
			WHERE u.parent_id IS NULL AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = $1 AND a.is_owner AND a.active) LIMIT 1`, account).Scan(&u); e == nil {
			return u, nil
		}
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — الطلب يمشي بمسار وحدتك"}
	}
	return u, err
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

// RequestMerge (٣.١) يطلب دمج source (المكرر) بـtarget (الأصلي).
func (s *Service) RequestMerge(ctx context.Context, by core.Actor, source, target, reason string) (string, error) {
	reason, err := reasonOK(reason)
	if err != nil {
		return "", err
	}
	if source == target {
		return "", uerr{Msg: "اختار زبونين مختلفين"}
	}
	src, err := s.one(ctx, s.DB, source)
	if err != nil {
		return "", err
	}
	tgt, err := s.one(ctx, s.DB, target)
	if err != nil {
		return "", err
	}
	if src.MergedInto != nil || tgt.MergedInto != nil {
		return "", uerr{Msg: "واحد منهم مدموج أصلاً — ادمج بالأصلي"}
	}
	var hasFamily bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE merged_into = $1)`, src.ID).Scan(&hasFamily); err != nil {
		return "", err
	}
	if hasFamily {
		return "", uerr{Msg: "المكرر بيه زبائن مدموجين — ادمج بالعكس (هو الأصلي)، أو فك دمجهم أول"}
	}
	unit, err := s.unitOf(ctx, s.DB, by.ID)
	if err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO customer_merges (source_id, target_id, reason, requested_by) VALUES ($1, $2, $3, $4) RETURNING id`,
		src.ID, tgt.ID, reason, by.ID).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "customer_merge_one_open") {
			return "", uerr{Msg: "اكو طلب دمج مفتوح على هالزبون"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActMerge, TargetType: "customer_merge", TargetID: id,
		Changes: map[string]any{"source": src.Code, "target": tgt.Code}, Reason: reason})); err != nil {
		return "", err
	}
	wfID, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: MergeFlow, SubjectType: "customer_merge", SubjectID: id, UnitID: unit,
		Title: "دمج " + src.Code + " (" + src.Name + ") بـ" + tgt.Code + " (" + tgt.Name + ")", Link: "/admin/customers?open=" + tgt.ID})
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE customer_merges SET workflow_id = $2 WHERE id = $1 AND workflow_id IS NULL`, id, wfID); err != nil { // المالك ينحسم بنفس اللحظة (مراجعة 12-04)
		return "", err
	}
	return id, tx.Commit()
}

// onMergeClose (٣.٢) الموافقة: المكرر يتأشر «مدموج بالأصلي» (ما ينحذف، وسجلاته تنعرض للأصلي)، والمالك يتبلّغ.
func onMergeClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	var src, tgt string
	err := tx.QueryRowContext(ctx, `UPDATE customer_merges SET status = $2, decided_at = now(), workflow_id = COALESCE(workflow_id, $3::uuid) WHERE id::text = $1 AND status = 'pending' RETURNING source_id, target_id`,
		r.SubjectID, string(o), r.ID).Scan(&src, &tgt)
	if err != nil {
		return err
	}
	if o != workflow.Approved {
		return nil
	}
	// مراجعة 12-04 (٣.٢): نقفل الزبونين بترتيب ثابت — موافقتين سوة (أ←ب وب←ج) چانت تسوي سلسلة
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM customers WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, src, tgt); err != nil {
		return err
	}

	res, err := tx.ExecContext(ctx, `UPDATE customers SET merged_into = $2, updated_at = now() WHERE id = $1 AND merged_into IS NULL`, src, tgt)
	if err != nil {
		if strings.Contains(err.Error(), "طبقة وحدة") {
			return uerr{Msg: "ما يصير الدمج: واحد منهم صار مدموج من بعد الطلب"}
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 { // مراجعة 12-04 (ثانية): انتدمج بطلب ثاني بالنص — لا نسجّله «اندمج» وهو ما صار
		return uerr{Msg: "ما يصير الدمج: المكرر انتدمج بطلب ثاني من بعد هذا الطلب"}
	}
	return notifyOwner(ctx, tx, "اندمج زبون مكرر: "+r.Title, "dm:"+r.SubjectID)
}

func notifyOwner(ctx context.Context, tx *sql.Tx, title, key string) error {
	var owner string
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active LIMIT 1`).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: owner, Category: "customers", Title: title, Link: "/admin/customers", EventKey: key})
}

// UndoMerge (٣.٣) فك الدمج: المكرر يرجع زبون مستقل وسجلاته ترجعله (لأن ما انتقلت أصلاً).
func (s *Service) UndoMerge(ctx context.Context, by core.Actor, mergeID, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var src, tgt string
	err = tx.QueryRowContext(ctx, `UPDATE customer_merges SET undone_at = now(), undone_by = $2, undo_reason = $3
		WHERE id::text = $1 AND status = 'approved' AND undone_at IS NULL RETURNING source_id, target_id`, mergeID, by.ID, reason).Scan(&src, &tgt)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الدمج مو موجود أو انفك"}
	}
	if err != nil {
		return err
	}
	// مراجعة 12-04 (٢.٢): الرقمين (الأساسي والثاني) ما يكونون لزبون ثالث فعّال — الفهرس يغطي الأساسي بس
	// مراجعة 12-04 (ثانية): والأصل نفسه هم (رقمه الثاني ممكن صار رقم المكرر بعد الدمج)
	var clash sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT o.code FROM customers c JOIN customers o ON o.id <> c.id AND o.merged_into IS NULL
		AND (o.phone IN (c.phone, c.phone2) OR o.phone2 IN (c.phone, c.phone2)) WHERE c.id = $1 LIMIT 1`, src).Scan(&clash); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if clash.Valid {
		return uerr{Msg: "رقم من أرقام المكرر صار للزبون " + clash.String + " بعد الدمج — غيّره هناك أول"}
	}
	var phone string
	if err := tx.QueryRowContext(ctx, `UPDATE customers SET merged_into = NULL, updated_by = $2, updated_at = now() WHERE id = $1 AND merged_into = $3 RETURNING phone`, src, by.ID, tgt).Scan(&phone); err != nil {
		if errors.Is(err, sql.ErrNoRows) { // مراجعة 12-04 (ثانية): ما نفك دمج ثاني غير هذا
			return httpx.NotFound{Msg: "هالدمج مو قائم"}
		}
		if strings.Contains(err.Error(), "customers_phone_once") {
			return uerr{Msg: "رقم المكرر صار لزبون ثاني بعد الدمج — غيّره هناك أول"}
		}
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActUnmerge, TargetType: "customer_merge", TargetID: mergeID,
		Changes: map[string]any{"source": src, "target": tgt}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// RequestVIP (٤.١) اقتراح إضافة VIP (ويا الصفة) أو شيلها — بموافقة.
func (s *Service) RequestVIP(ctx context.Context, by core.Actor, customer string, add bool, title, reason string) (string, error) {
	reason, err := reasonOK(reason)
	if err != nil {
		return "", err
	}
	c, err := s.one(ctx, s.DB, customer)
	if err != nil {
		return "", err
	}
	if c.MergedInto != nil {
		return "", uerr{Msg: "الزبون مدموج — اشتغل على الأصلي"}
	}
	if add == c.VIP {
		return "", uerr{Msg: map[bool]string{true: "الزبون VIP أصلاً", false: "الزبون مو VIP"}[add]}
	}
	action, t := "remove", any(nil)
	if add {
		title = cleanName(title)
		if l := utf8.RuneCountInString(title); l < 2 || l > 120 {
			return "", uerr{Msg: "اكتب صفته أو منصبه"}
		}
		action, t = "add", title
	}
	unit, err := s.unitOf(ctx, s.DB, by.ID)
	if err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO customer_vip_requests (customer_id, action, title, reason, requested_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		c.ID, action, t, reason, by.ID).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "customer_vip_one_open") {
			return "", uerr{Msg: "اكو طلب VIP مفتوح على هالزبون"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActVIP, TargetType: "customer_vip_request", TargetID: id,
		Changes: map[string]any{"customer": c.Code, "action": action, "title": t}, Reason: reason})); err != nil {
		return "", err
	}
	label := "إضافة VIP: " + c.Name + " (" + title + ")"
	if !add {
		label = "شيل VIP: " + c.Name
	}
	wfID, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: VIPFlow, SubjectType: "customer_vip_request", SubjectID: id, UnitID: unit, Title: label, Link: "/admin/customers?open=" + c.ID})
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE customer_vip_requests SET workflow_id = $2 WHERE id = $1 AND workflow_id IS NULL`, id, wfID); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func onVIPClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	var cust, action string
	var title sql.NullString
	err := tx.QueryRowContext(ctx, `UPDATE customer_vip_requests SET status = $2, decided_at = now(), workflow_id = COALESCE(workflow_id, $3::uuid) WHERE id::text = $1 AND status = 'pending' RETURNING customer_id, action, title`,
		r.SubjectID, string(o), r.ID).Scan(&cust, &action, &title)
	if err != nil || o != workflow.Approved {
		return err
	}
	var merged sql.NullString // مراجعة 12-04 (٤.٢): انضم لزبون ثاني بعد الطلب ← ما ينطبق
	if err := tx.QueryRowContext(ctx, `SELECT merged_into FROM customers WHERE id = $1 FOR UPDATE`, cust).Scan(&merged); err != nil {
		return err
	}
	if merged.Valid {
		return uerr{Msg: "الزبون اندمج بزبون ثاني بعد الطلب — قدّم الطلب على الأصلي"}
	}
	if action == "add" {
		_, err = tx.ExecContext(ctx, `UPDATE customers SET vip = true, vip_title = $2, updated_at = now() WHERE id = $1`, cust, title.String)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE customers SET vip = false, vip_title = NULL, updated_at = now() WHERE id = $1`, cust)
	}
	return err
}
