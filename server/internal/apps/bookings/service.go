// Package bookings — دورة الحجز (قواعد الحجوزات — معتمدة 12-03). المرحلة أ: التسجيل، الحالات، الكادر، التأجيل، الإلغاء، المكرر، الرجعات.
package bookings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/geo"
	_ "alamani/internal/apps/leaves" // ٣.٢ التعارض يقرا الإجازات الموافَق عليها (leave_requests)
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: PostponeFlow, App: "bookings", LabelAr: "تأجيل حجز أكثر من 3 أيام", OnClose: onRequestClose})
	workflow.RegisterFlow(workflow.Flow{Code: DuplicateFlow, App: "bookings", LabelAr: "تأشير حجز مكرر", OnClose: onRequestClose})
}

type Service struct {
	DB *sql.DB
	WF *workflow.Service
	// Presence الحضور الميداني (يتربط بـmain — الحجوزات ما تستورد الحضور)
	Presence interface {
		MarkFieldAt(ctx context.Context, x audit.Execer, accountID, ref string, at time.Time) error
	}
	Files *files.Service // ٥.١ صور «بعد الشغل»
	Now   func() time.Time
	// ToolsCheck (المخزن ١.٢) منو من الكادر ما جرد عدته بهاليوم — «انطلاق» ينتظره. nil = بلا فحص (تطبيق العُدد يربطه بـmain).
	ToolsCheck func(ctx context.Context, tx *sql.Tx, people []string, day time.Time) ([]string, error)
	// ToProjects (المشاريع ٣.١) يبلّغ المشاريع بحجز انحوّل إلهم — تطبيق المشاريع يربطه بـmain. nil = بلا تبليغ.
	ToProjects func(ctx context.Context, tx *sql.Tx, booking, code, reason string) error
}

func New(db *sql.DB, wf *workflow.Service, fs *files.Service) *Service {
	return &Service{DB: db, WF: wf, Files: fs, Now: time.Now}
}

type uerr = httpx.UserError

var (
	StatusAr = map[string]string{"new": "جديد", "waiting": "بانتظار الزبون", "confirmed": "مثبّت", "in_progress": "بالشغل", "done": "منجز", "closed": "مسكّر", "cancelled": "ملغي"}
	ShiftAr  = map[string]string{"morning": "صباحي", "evening": "مسائي"}
)

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// event (١.٣) سطر بقصة الحجز.
func event(ctx context.Context, tx *sql.Tx, booking, kind, from, to string, data any, reason, by string) error {
	raw, _ := json.Marshal(data)
	if data == nil {
		raw = []byte("{}")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO booking_events (booking_id, kind, from_status, to_status, data, reason, by_id) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		booking, kind, nz(from), nz(to), raw, nz(reason), nz(by))
	return err
}

// lockBooking يقفل الحجز ويرجع حالته — كل كتابة تمر منه.
// المرحّل للمشاريع (المشاريع ٣.١، مراجعة الهجوم C5) طلع من دورة الحجز: ما ينكتب عليه شي من هنا (بنود، انتظار، تثبيت، تأجيل، كادر، إلغاء، ميدان…)
// — شغله يكمل بتطبيق المشاريع، وإلا نفس الشغل ينحسب مرتين بالإيراد.
func lockBooking(ctx context.Context, tx *sql.Tx, id string) (status, code string, appt sql.NullTime, shift sql.NullString, err error) {
	var holder string
	err = tx.QueryRowContext(ctx, `SELECT status, code, appointment, shift, holder FROM bookings WHERE id::text = $1 FOR UPDATE`, id).Scan(&status, &code, &appt, &shift, &holder)
	if errors.Is(err, sql.ErrNoRows) {
		err = httpx.NotFound{Msg: "الحجز مو موجود"}
	}
	if err == nil && holder == "projects" {
		err = toProjectsErr
	}
	return
}

var toProjectsErr = uerr{Msg: "الحجز انحوّل للمشاريع — شغله يكمل بتطبيق المشاريع"}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if i := strings.Index(msg, "bookings: "); i >= 0 {
		m := msg[i+len("bookings: "):]
		for en, ar := range StatusAr {
			m = strings.ReplaceAll(m, " "+en, " «"+ar+"»")
		}
		return uerr{Msg: m}
	}
	return err
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return dbErr(err)
	}
	return dbErr(tx.Commit())
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, id string, ch any, reason string) error {
	return recordT(ctx, tx, by, act, "booking", id, ch, reason)
}

func recordT(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason ...string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: strings.Join(reason, "")}))
}

func notifyLead(ctx context.Context, tx *sql.Tx, to, code, lead string) error {
	links, err := linksFor(ctx, tx, []string{to}, "", "/admin/bookings?leads=1")
	if err != nil {
		return err
	}
	return notifications.Notify(ctx, tx, notifications.New{AccountID: to, Category: "bookings", Title: "طلب بروشور جديد " + code + " — اتصل وحوّله لحجز",
		Link: links[to], EventKey: "lead:" + lead})
}

// linksFor (القاعدة الثابتة: المستلم يفتح الصفحة اللي يوديها التبليغ — مراجعة الهجوم C3/C7) رابط كل مستلم من صلاحياته:
// يشوف الحجوزات (أو المالك) ← office؛ التقنيين والحجز عندهم ← صفحتهم؛ وإلا «حجوزاتي» (كل موظف يفتحها).
// booking فاضي = تبليغ مو عن حجز: اللي ما يشوف الحجوزات ياخذه بلا رابط.
func linksFor(ctx context.Context, tx *sql.Tx, to []string, booking, office string) (map[string]string, error) {
	out := map[string]string{}
	if len(to) == 0 {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.id::text,
		a.is_owner OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, d.day) g WHERE g.action = $3),
		EXISTS (SELECT 1 FROM authz_live_grants(a.id, d.day) g WHERE g.action = $4)
		  AND EXISTS (SELECT 1 FROM bookings b WHERE b.id::text = $2 AND b.holder = 'technicians')
		FROM accounts a, (SELECT (now() AT TIME ZONE 'Asia/Baghdad')::date AS day) d
		WHERE a.id::text = ANY($1)`, pq.Array(to), booking, string(ActView), string(ActTechnicians))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var view, tech bool
		if err := rows.Scan(&id, &view, &tech); err != nil {
			return nil, err
		}
		switch {
		case view:
			out[id] = office
		case tech:
			out[id] = "/admin/tech-bookings"
		case booking != "":
			out[id] = "/me/bookings"
		}
	}
	return out, rows.Err()
}

// crewOf الكادر الفعال (للتبليغ).
func crewOf(ctx context.Context, tx *sql.Tx, booking string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT account_id FROM booking_crew WHERE booking_id::text = $1 AND removed_at IS NULL`, booking)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// notify كل تبليغات الحجز تمر منه — الرابط لكل مستلم من linksFor.
func notify(ctx context.Context, tx *sql.Tx, to []string, booking, title, key string, high bool) error {
	links, err := linksFor(ctx, tx, to, booking, "/admin/bookings?open="+booking)
	if err != nil {
		return err
	}
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "bookings", Title: title, Link: links[a],
			High: high, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ ٢ التسجيل ═══

type ServiceLines struct {
	ServiceID string          `json:"serviceId"`
	Lines     []services.Line `json:"lines"`
	// Fixed (العروض ٢.١، ٤.٢) بنود بسعرها المثبّت بالعرض المقبول — تنكتب مثل ما هي (رقم السعر والمجموع) بدل إعادة التسعير
	Fixed []services.QuoteLine `json:"-"`
}

type In struct {
	CustomerID  string         `json:"customerId"`
	KindID      string         `json:"kindId"`
	Urgent      bool           `json:"urgent"`
	Address     *geo.Address   `json:"address"` // فاضي = عنوان الزبون
	Notes       string         `json:"notes"`
	Services    []ServiceLines `json:"services"`
	DeviceCount *int           `json:"deviceCount"`
	VehicleType string         `json:"vehicleType"`
	priceDay    time.Time      // الأسعار من هاليوم بدل اليوم (عرض السعر المقبول — العروض ٤.٢)
}

type Ref struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Status string `json:"status"`
	At     string `json:"at"`
}

type Created struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Existing bool   `json:"existing"`        // ٢.٤ نفس الحجز انسجل قبل دقيقتين
	Returns  []Ref  `json:"possibleReturns"` // ٢.٨ محتمل رجعة — المسجل يأكد أو ينفي
}

// priceLines (٢.٣) يسعّر البنود بسعر اليوم (رقم السعر يتخزن ويا كل بند).
func priceLines(ctx context.Context, tx *sql.Tx, booking, by string, sl ServiceLines, day time.Time) (int64, error) {
	var q services.Quote
	if len(sl.Fixed) > 0 { // مراجعة 12-04: سعر تغيّر بنفس يوم العرض چان يغيّر مبلغ الحجز
		q.Lines = sl.Fixed
		for _, l := range sl.Fixed {
			q.Total += l.Total
		}
	} else {
		var err error
		if q, err = services.QuoteAt(ctx, tx, sl.ServiceID, sl.Lines, day); err != nil {
			return 0, err
		}
	}
	for _, l := range q.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total, added_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			booking, sl.ServiceID, l.Item, l.Name, l.Qty, l.PriceID, l.Total, nz(by)); err != nil {
			return 0, err
		}
	}
	return q.Total, nil
}

func refreshTotal(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE bookings SET total = COALESCE((SELECT sum(total) FROM booking_lines WHERE booking_id = $1 AND removed_at IS NULL), 0), updated_at = now() WHERE id = $1`, id)
	return err
}

func (s *Service) Create(ctx context.Context, by core.Actor, in In) (Created, error) {
	return s.create(ctx, by.ID, "staff", "", in, &by, nil)
}

// CreateFromQuote (العروض ٤.٢) العرض المقبول يصير حجز «جديد» بنفس بنود الخدمات وأسعار يوم إصداره (نفس أرقام الأسعار).
// after يربط العرض بالحجز بنفس المعاملة.
func (s *Service) CreateFromQuote(ctx context.Context, by core.Actor, in In, code string, priced time.Time, after func(*sql.Tx, string) error) (Created, error) {
	in.priceDay = priced
	return s.create(ctx, by.ID, "quotation", code, in, &by, after)
}

// CreateFromContract (MAINTENANCE.md ٢.١) زيارة العقد الدورية تصير حجز «جديد» بسعر اليوم — المصدر «contract» ورقم العقد بالمرجع،
// والمسجّل = اللي سوّا العقد (النظام ضغط بالنيابة عنه). يمر بنفس التسجيل: الفحوص والتكرار وتبليغ المنسّقين.
// after يشتغل بنفس المعاملة (العقد يأشّر زيارته «انحجزت») — إذا فشل، الحجز ما ينفتح، فما يصير حجزين لنفس الموعد.
func (s *Service) CreateFromContract(ctx context.Context, byID, contractCode string, in In, after func(*sql.Tx, string) error) (Created, error) {
	return s.create(ctx, byID, "contract", contractCode, in, nil, after)
}

// create التسجيل الوحيد لكل المصادر (٢.٥). after (اختياري) يشتغل بنفس المعاملة على الحجز الجديد (مثل ربط طلب البروشور).
func (s *Service) create(ctx context.Context, byID, source, sourceRef string, in In, by *core.Actor, after func(*sql.Tx, string) error) (Created, error) {
	var out Created
	in.Notes, in.VehicleType = strings.TrimSpace(in.Notes), strings.TrimSpace(in.VehicleType)
	if l := len(in.Services); l < 1 || l > 5 {
		return out, uerr{Msg: "اختار خدمة وحدة لحد 5 خدمات"}
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, sl := range in.Services {
		if seen[sl.ServiceID] {
			return out, uerr{Msg: "نفس الخدمة مكررة — حط بنودها سوا"}
		}
		seen[sl.ServiceID] = true
		ids = append(ids, sl.ServiceID)
	}
	sort.Strings(ids)
	if utf8.RuneCountInString(in.Notes) > 2000 {
		return out, uerr{Msg: "الملاحظات طويلة"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		// ٢.٤ قفل على الزبون: حجزين بنفس اللحظة ما يعبرون فحص التكرار سوا
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('booking-customer:' || $1))`, in.CustomerID); err != nil {
			return err
		}
		if err := customers.Check(ctx, tx, in.CustomerID); err != nil {
			return err
		}
		if err := settings.Check(ctx, tx, "booking_kinds", in.KindID); err != nil {
			return uerr{Msg: "نوع الحجز مو من القائمة أو موقوف"}
		}
		// العنوان: المكتوب، وإلا عنوان الزبون
		addr := geo.Address{}
		if in.Address != nil {
			addr = *in.Address
			addr.Text = strings.TrimSpace(addr.Text)
		} else if err := tx.QueryRowContext(ctx, `SELECT COALESCE(governorate_code,''), COALESCE(district_code,''), COALESCE(subdistrict_code,''), COALESCE(locality_id::text,''), COALESCE(address_text,'')
			FROM customers WHERE id::text = $1`, in.CustomerID).Scan(&addr.GovernorateCode, &addr.DistrictCode, &addr.SubdistrictCode, &addr.LocalityID, &addr.Text); err != nil {
			return err
		}
		if err := geo.CheckAddress(ctx, tx, addr); err != nil {
			return err
		}
		// ٢.١ تفاصيل الأجهزة للخدمات المأشّرة
		var needDevices bool
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(bool_or(requires_devices), false) FROM services WHERE id::text = ANY($1)`, ids).Scan(&needDevices); err != nil {
			return err
		}
		var devices any
		vehicle := any(nil)
		if needDevices {
			if in.DeviceCount == nil || *in.DeviceCount < 1 || utf8.RuneCountInString(in.VehicleType) < 2 {
				return uerr{Msg: "هالخدمة تحتاج عدد الأجهزة ونوع المركبة"}
			}
			devices, vehicle = *in.DeviceCount, in.VehicleType
		}
		// ٢.٤ نفس الزبون والخدمات والعنوان خلال دقيقتين = نفس الحجز.
		// مو للعرض والعقد (مراجعة الهجوم C30): تحويلهم محمي بربطه (after)، والدمج چان يرجع حجز غيره بلا ربط ولا السعر المتفق
		if source != "quotation" && source != "contract" {
			err := tx.QueryRowContext(ctx, `SELECT b.id, b.code FROM bookings b
				WHERE b.customer_id::text = $1 AND b.created_at > now() - interval '2 minutes' AND b.status <> 'cancelled'
				  AND COALESCE(b.address_text,'') = $2 AND COALESCE(b.locality_id::text,'') = $3
				  AND (SELECT array_agg(DISTINCT service_id::text ORDER BY service_id::text) FROM booking_lines WHERE booking_id = b.id) = $4::text[]
				ORDER BY b.created_at LIMIT 1`, in.CustomerID, addr.Text, addr.LocalityID, ids).Scan(&out.ID, &out.Code)
			if err == nil {
				out.Existing = true
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO bookings (customer_id, kind_id, urgent, source, source_ref, governorate_code, district_code, subdistrict_code, locality_id, address_text,
			notes, device_count, vehicle_type, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id, code`,
			in.CustomerID, in.KindID, in.Urgent, source, nz(sourceRef), nz(addr.GovernorateCode), nz(addr.DistrictCode), nz(addr.SubdistrictCode), nz(addr.LocalityID), nz(addr.Text),
			nz(in.Notes), devices, vehicle, nz(byID)).Scan(&out.ID, &out.Code); err != nil {
			return err
		}
		day := s.today()
		if !in.priceDay.IsZero() {
			day = in.priceDay
		}
		for _, sl := range in.Services {
			if _, err := priceLines(ctx, tx, out.ID, byID, sl, day); err != nil {
				return err
			}
		}
		if err := refreshTotal(ctx, tx, out.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, out.ID, "created", "", "new", map[string]any{"source": source}, "", byID); err != nil {
			return err
		}
		if by != nil {
			if err := record(ctx, tx, *by, ActManage, out.ID, map[string]any{"code": out.Code, "customer": in.CustomerID, "services": ids}, ""); err != nil {
				return err
			}
		}
		if after != nil {
			if err := after(tx, out.ID); err != nil {
				return err
			}
		}
		if err := notifyCoordinators(ctx, tx, out.ID, out.Code, byID, day); err != nil { // ٧.٦
			return err
		}
		var err error
		out.Returns, err = returnCandidates(ctx, tx, out.ID)
		return err
	})
	if out.Returns == nil {
		out.Returns = []Ref{}
	}
	return out, err
}

// returnCandidates (٢.٨) حجوزات نفس الزبون (وعائلته المدموجة) بخدمة مشتركة خلال 30 يوم قبله.
func returnCandidates(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) ([]Ref, error) {
	var cust string
	var at time.Time
	if err := x.QueryRowContext(ctx, `SELECT customer_id, created_at FROM bookings WHERE id::text = $1`, id).Scan(&cust, &at); err != nil {
		return nil, err
	}
	fam, err := customers.Family(ctx, x, cust)
	if err != nil {
		return nil, err
	}
	rows, err := x.QueryContext(ctx, `SELECT b.id, b.code, b.status, b.created_at FROM bookings b
		WHERE b.customer_id::text = ANY($1) AND b.id::text <> $2 AND b.status <> 'cancelled'
		  AND b.created_at < $3 AND b.created_at >= $3 - interval '30 days'
		  AND EXISTS (SELECT 1 FROM booking_lines o JOIN booking_lines m ON m.service_id = o.service_id AND m.booking_id::text = $2 AND m.removed_at IS NULL
		              WHERE o.booking_id = b.id AND o.removed_at IS NULL)
		ORDER BY b.created_at DESC`, fam, id, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ref{}
	for rows.Next() {
		var r Ref
		var t time.Time
		if err := rows.Scan(&r.ID, &r.Code, &r.Status, &t); err != nil {
			return nil, err
		}
		r.At = t.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}

// DecideReturn (٢.٨) المسجل يأكد إنه رجعة على حجز معيّن (من المقترحات) أو ينفي (of فاضي). مرة وحدة.
func (s *Service) DecideReturn(ctx context.Context, by core.Actor, id, of string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, _, _, _, err := lockBooking(ctx, tx, id); err != nil {
			return err
		}
		var decided bool
		if err := tx.QueryRowContext(ctx, `SELECT return_decided FROM bookings WHERE id::text = $1`, id).Scan(&decided); err != nil {
			return err
		}
		if decided {
			return uerr{Msg: "الرجعة انحسمت قبل"}
		}
		code := ""
		if of != "" {
			cands, err := returnCandidates(ctx, tx, id)
			if err != nil {
				return err
			}
			for _, c := range cands {
				if c.ID == of {
					code = c.Code
				}
			}
			if code == "" {
				return uerr{Msg: "هذا الحجز مو من المحتملات (نفس الزبون والخدمة خلال 30 يوم)"}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET return_of = $2, return_decided = true, updated_at = now() WHERE id::text = $1`, id, nz(of)); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "return", "", "", map[string]any{"of": code}, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"returnOf": code}, "")
	})
}

// ═══ البنود بعد التسجيل (٢.٣: بسعر يوم التغيير) ═══

func editable(status string) error {
	if status == "done" || status == "closed" || status == "cancelled" {
		return uerr{Msg: "الحجز " + StatusAr[status] + " — بنوده ما تتغير"}
	}
	return nil
}

func (s *Service) AddLines(ctx context.Context, by core.Actor, id string, sl ServiceLines) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := editable(st); err != nil {
			return err
		}
		t, err := priceLines(ctx, tx, id, by.ID, sl, s.today())
		if err != nil {
			return err
		}
		if err := refreshTotal(ctx, tx, id); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "lines_added", "", "", map[string]any{"service": sl.ServiceID, "lines": sl.Lines, "total": t}, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"addLines": sl}, "")
	})
}

func (s *Service) RemoveLine(ctx context.Context, by core.Actor, lineID, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var booking, name string
		err := tx.QueryRowContext(ctx, `SELECT booking_id, item_name FROM booking_lines WHERE id::text = $1 AND removed_at IS NULL`, lineID).Scan(&booking, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "البند مو موجود أو منشال"}
		}
		if err != nil {
			return err
		}
		st, _, _, _, err := lockBooking(ctx, tx, booking)
		if err != nil {
			return err
		}
		if err := editable(st); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM booking_lines WHERE booking_id = $1 AND removed_at IS NULL AND id::text <> $2`, booking, lineID).Scan(&left); err != nil {
			return err
		}
		if left == 0 {
			return uerr{Msg: "آخر بند ما ينشال — الحجز لازم بيه بند (أو الغِ الحجز)"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE booking_lines SET removed_at = now(), removed_by = $2, remove_reason = $3 WHERE id::text = $1`, lineID, by.ID, reason); err != nil {
			return err
		}
		if err := refreshTotal(ctx, tx, booking); err != nil {
			return err
		}
		if err := event(ctx, tx, booking, "line_removed", "", "", map[string]any{"item": name}, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, booking, map[string]any{"removeLine": name}, reason)
	})
}

// ═══ ٣ التثبيت والكادر ═══

type Crew struct {
	Leader  string   `json:"leader"`
	Helpers []string `json:"helpers"`
}

func (c *Crew) members() ([]string, error) {
	if c.Leader == "" {
		return nil, uerr{Msg: "اختار الليدر"}
	}
	all := []string{c.Leader}
	seen := map[string]bool{c.Leader: true}
	for _, h := range c.Helpers {
		if seen[h] {
			return nil, uerr{Msg: "نفس الشخص ما ياخذ خانتين بالحجز"} // ٣.٢
		}
		seen[h] = true
		all = append(all, h)
	}
	if len(all) > 20 {
		return nil, uerr{Msg: "الكادر كبير"}
	}
	return all, nil
}

// Slot (٣.١–٣.٢، دازاي 12-03) الموعد: يوم + ساعة بداية + مدة. التعارض = وقتين يتداخلون بنفس اليوم، مو نفس الوردية.
type Slot struct {
	Day   time.Time
	Start int // دقيقة من بداية اليوم
	Dur   int // دقائق
}

func (sl Slot) End() int  { return sl.Start + sl.Dur }
func hhmm(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }
func (sl Slot) String() string {
	return clock.Format(sl.Day) + " " + hhmm(sl.Start) + "–" + hhmm(sl.End())
}
func (sl Slot) Equal(o Slot) bool {
	return sl.Day.Equal(o.Day) && sl.Start == o.Start && sl.Dur == o.Dur
}

// shiftOf الوردية تنحسب من ساعة البداية (حد الوردية من إعدادات الحجوزات) — للعرض والتقارير بس.
func shiftOf(ctx context.Context, tx *sql.Tx, start int) (string, error) {
	var split int
	if err := tx.QueryRowContext(ctx, `SELECT shift_split FROM bookings_config`).Scan(&split); err != nil {
		return "", err
	}
	if start < split {
		return "morning", nil
	}
	return "evening", nil
}

// slotOf موعد الحجز الحالي (false = ما إله موعد).
func slotOf(ctx context.Context, tx *sql.Tx, id string) (Slot, bool, error) {
	var day sql.NullTime
	var start, dur sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT appointment, start_min, duration_minutes FROM bookings WHERE id::text = $1`, id).Scan(&day, &start, &dur); err != nil {
		return Slot{}, false, err
	}
	if !day.Valid || !start.Valid {
		return Slot{}, false, nil
	}
	return Slot{Day: day.Time, Start: int(start.Int64), Dur: int(dur.Int64)}, true, nil
}

// suggestedDuration مجموع مدد خدمات الحجز (الكادر يسويها ورا بعض).
func suggestedDuration(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (int, error) {
	var d int
	err := x.QueryRowContext(ctx, `SELECT COALESCE(sum(s.duration_minutes), 60) FROM services s
		WHERE s.id IN (SELECT l.service_id FROM booking_lines l WHERE l.booking_id::text = $1 AND l.removed_at IS NULL)`, id).Scan(&d)
	if d > 720 {
		d = 720
	}
	return d, err
}

// conflicts (٣.٢) الشخص موظف فعال، ووقته ما يتداخل ويا حجز ثاني، ومو بإجازة موافَق عليها بهالوقت. يقفل الشخص واليوم.
// ExtraBusy (المشاريع ٥.١) وقت مشغول من تطبيق ثاني (زيارات المشاريع): يرجع وصف الانشغال أو "".
// تطبيق المشاريع يسجله بـinit — هيچ الحجز ما ينحجز فوگ زيارة، والزيارة ما تنحجز فوگ حجز.
var ExtraBusy func(ctx context.Context, x RowQuerier, account string, sl Slot, exceptVisit string) (string, error)

// RowQuerier قاعدة أو معاملة.
type RowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// CheckFree (للتطبيقات — المشاريع ٥.١) نفس فحص التعارض مال الحجوزات: الحجوزات، الإجازات، والوقت المشغول الثاني.
// exceptVisit = الزيارة نفسها (لا تتعارض ويا نفسها).
func CheckFree(ctx context.Context, tx *sql.Tx, people []string, sl Slot, exceptVisit string) error {
	return conflictsExcept(ctx, tx, "", people, sl, exceptVisit)
}

func conflicts(ctx context.Context, tx *sql.Tx, booking string, people []string, sl Slot) error {
	return conflictsExcept(ctx, tx, booking, people, sl, "")
}

func conflictsExcept(ctx context.Context, tx *sql.Tx, booking string, people []string, sl Slot, exceptVisit string) error {
	sorted := append([]string(nil), people...)
	sort.Strings(sorted)
	for _, p := range sorted {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('crew:' || $1 || ':' || $2))`, p, clock.Format(sl.Day)); err != nil {
			return err
		}
	}
	for _, p := range people {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active`, p).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "واحد من الكادر مو موظف فعال"}
		}
		if err != nil {
			return err
		}
		var code string
		var os, oe int
		err = tx.QueryRowContext(ctx, `SELECT b.code, b.start_min, b.start_min + b.duration_minutes FROM booking_crew c JOIN bookings b ON b.id = c.booking_id
			WHERE c.account_id::text = $1 AND c.removed_at IS NULL AND b.id::text <> $2 AND b.status IN ('confirmed','in_progress') AND b.holder <> 'projects'
			  AND b.appointment = $3 AND b.start_min < $5 AND b.start_min + b.duration_minutes > $4
			ORDER BY b.start_min LIMIT 1`, p, booking, sl.Day, sl.Start, sl.End()).Scan(&code, &os, &oe)
		if err == nil {
			return uerr{Msg: fmt.Sprintf("%s عنده حجز %s من %s لـ%s — يتداخل ويا هالوقت", name, code, hhmm(os), hhmm(oe))}
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// إجازة يوم كامل، أو إجازة ساعات تتداخل ويا الوقت
		var onLeave bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM leave_requests WHERE account_id::text = $1 AND status = 'approved' AND $2 BETWEEN start_date AND end_date
			AND (from_min IS NULL OR (from_min < $4 AND to_min > $3)))`, p, sl.Day, sl.Start, sl.End()).Scan(&onLeave); err != nil {
			return err
		}
		if onLeave {
			return uerr{Msg: name + " بإجازة بهالوقت"}
		}
		if ExtraBusy != nil {
			what, err := ExtraBusy(ctx, tx, p, sl, exceptVisit)
			if err != nil {
				return err
			}
			if what != "" {
				return uerr{Msg: name + " عنده " + what + " — يتداخل ويا هالوقت"}
			}
		}
	}
	return nil
}

// setCrew يبدّل الكادر الفعال باللي انطى: المنشال يطلع بسبب (٣.٤)، والجديد ينضاف. يرجع المنضافين والمنشالين.
func setCrew(ctx context.Context, tx *sql.Tx, booking string, c Crew, by, reason string) (added, removed []string, err error) {
	want := map[string]string{c.Leader: "leader"}
	for _, h := range c.Helpers {
		want[h] = "helper"
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, account_id, role FROM booking_crew WHERE booking_id::text = $1 AND removed_at IS NULL`, booking)
	if err != nil {
		return nil, nil, err
	}
	type slot struct{ id, acc, role string }
	var cur []slot
	for rows.Next() {
		var x slot
		if err := rows.Scan(&x.id, &x.acc, &x.role); err != nil {
			rows.Close()
			return nil, nil, err
		}
		cur = append(cur, x)
	}
	rows.Close()
	keep := map[string]bool{}
	for _, x := range cur {
		if want[x.acc] == x.role {
			keep[x.acc] = true
			continue
		}
		r := reason
		if r == "" {
			r = "تبديل الكادر"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE booking_crew SET removed_at = now(), removed_by = $2, remove_reason = $3 WHERE id = $1`, x.id, by, r); err != nil {
			return nil, nil, err
		}
		removed = append(removed, x.acc)
	}
	for acc, role := range want {
		if keep[acc] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, $3, $4)`, booking, acc, role, by); err != nil {
			return nil, nil, err
		}
		added = append(added, acc)
	}
	return added, removed, nil
}

type ConfirmIn struct {
	Date     string `json:"date"`
	Start    string `json:"start"`    // ساعة البداية HH:MM
	Duration int    `json:"duration"` // دقائق — صفر = مجموع مدد خدمات الحجز
	Crew
}

// parseSlot يقرا الموعد: يوم مو ماضي، ساعة HH:MM، ومدة 15 دقيقة لـ12 ساعة تخلص بنفس اليوم.
func parseSlot(date, start string, dur int, today time.Time) (Slot, error) {
	d, err := clock.ParseDay(date)
	if err != nil {
		return Slot{}, uerr{Msg: "التاريخ بصيغة 2026-12-01"}
	}
	if d.Before(today) {
		return Slot{}, uerr{Msg: "الموعد ما يكون بالماضي"}
	}
	t, err := time.Parse("15:04", start)
	if err != nil {
		return Slot{}, uerr{Msg: "ساعة البداية بصيغة 09:30"}
	}
	sl := Slot{Day: d, Start: t.Hour()*60 + t.Minute(), Dur: dur}
	if dur != 0 && (dur < 15 || dur > 720) {
		return Slot{}, uerr{Msg: "المدة من 15 دقيقة لـ12 ساعة"}
	}
	return sl, nil
}

// passed بداية الموعد فاتت (يوم ماضي، أو اليوم بساعة قبل هسه — بغداد).
func passed(sl Slot, now time.Time) bool {
	today := clock.Day(now)
	if sl.Day.Before(today) {
		return true
	}
	l := now.In(clock.Baghdad)
	return sl.Day.Equal(today) && sl.Start < l.Hour()*60+l.Minute()
}

// fill يكمّل المدة (مجموع الخدمات إذا ما انطت) ويتأكد إن الشغل يخلص بنفس اليوم.
func fill(ctx context.Context, tx *sql.Tx, id string, sl *Slot) error {
	if sl.Dur == 0 {
		d, err := suggestedDuration(ctx, tx, id)
		if err != nil {
			return err
		}
		sl.Dur = d
	}
	if sl.End() > 24*60 {
		return uerr{Msg: "الشغل لازم يخلص بنفس اليوم (" + hhmm(sl.Start) + " + " + fmt.Sprint(sl.Dur) + " دقيقة)"}
	}
	return nil
}

// setSlot يكتب الموعد (والوردية المحسوبة) ويا تغييرات ثانية بنفس الجملة.
func setSlot(ctx context.Context, tx *sql.Tx, id string, sl Slot, extra string) error {
	shift, err := shiftOf(ctx, tx, sl.Start)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE bookings SET `+extra+` appointment = $2, start_min = $3, duration_minutes = $4, shift = $5, updated_at = now() WHERE id::text = $1`,
		id, sl.Day, sl.Start, sl.Dur, shift)
	return err
}

// Confirm (٣.١) يثبّت حجز جديد أو بانتظار الزبون: ليدر + موعد + وردية، بلا تعارض.
func (s *Service) Confirm(ctx context.Context, by core.Actor, id string, in ConfirmIn) error {
	sl, err := parseSlot(in.Date, in.Start, in.Duration, s.today())
	if err != nil {
		return err
	}
	// مراجعة الهجوم L35: ساعة بداية فاتت اليوم = موعد بالماضي (والليدر يطلع «متأخر» على موعد ما چان موجود)
	if passed(sl, s.now()) {
		return uerr{Msg: "ساعة البداية فاتت — اختار وقت جاي"}
	}
	people, err := in.members()
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "new" && st != "waiting" {
			return uerr{Msg: "الحجز " + StatusAr[st] + " — التثبيت للجديد أو بانتظار الزبون (والموعد الجديد للمثبّت = تأجيل)"}
		}
		if err := fill(ctx, tx, id, &sl); err != nil {
			return err
		}
		if err := conflicts(ctx, tx, id, people, sl); err != nil {
			return err
		}
		added, _, err := setCrew(ctx, tx, id, in.Crew, by.ID, "")
		if err != nil {
			return err
		}
		if err := setSlot(ctx, tx, id, sl, "status = 'confirmed', waiting_since = NULL,"); err != nil {
			return err
		}
		data := map[string]any{"date": in.Date, "start": hhmm(sl.Start), "duration": sl.Dur, "crew": people}
		if err := event(ctx, tx, id, "status", st, "confirmed", data, "", by.ID); err != nil {
			return err
		}
		if err := notify(ctx, tx, added, id, "انضفت لحجز "+code+" — "+sl.String(), "", false); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCoordinate, id, data, "")
	})
}

// ChangeCrew (٣.٤) يبدّل كادر حجز مثبّت (المبدّل يطلع ويتبلّغ) — نفس فحص التعارض.
func (s *Service) ChangeCrew(ctx context.Context, by core.Actor, id string, c Crew, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	people, err := c.members()
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "confirmed" {
			return uerr{Msg: "تبديل الكادر للحجز المثبّت (الجديد يتثبّت بكادره)"}
		}
		sl, _, err := slotOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := conflicts(ctx, tx, id, people, sl); err != nil {
			return err
		}
		added, removed, err := setCrew(ctx, tx, id, c, by.ID, reason)
		if err != nil {
			return err
		}
		if len(added)+len(removed) == 0 {
			return uerr{Msg: "نفس الكادر — ماكو تغيير"}
		}
		if err := event(ctx, tx, id, "crew", "", "", map[string]any{"added": added, "removed": removed}, reason, by.ID); err != nil {
			return err
		}
		if err := notify(ctx, tx, added, id, "انضفت لحجز "+code+" — "+sl.String(), "", false); err != nil {
			return err
		}
		if err := notify(ctx, tx, removed, id, "انشلت من حجز "+code+": "+reason, "", true); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCoordinate, id, map[string]any{"added": added, "removed": removed}, reason)
	})
}

// ═══ ٣.٥ التأجيل ═══

type PostponeIn struct {
	Date     string `json:"date"`
	Start    string `json:"start"`
	Duration int    `json:"duration"` // صفر = نفس مدة الموعد الحالي
	Reason   string `json:"reason"`
}

// Postpone يرجع "done" إذا انطبق، أو "pending" إذا راح للموافقة (أكثر من 3 أيام).
func (s *Service) Postpone(ctx context.Context, by core.Actor, id string, in PostponeIn) (string, error) {
	reason, err := reasonOK(in.Reason)
	if err != nil {
		return "", err
	}
	sl, err := parseSlot(in.Date, in.Start, in.Duration, s.today())
	if err != nil {
		return "", err
	}
	result := "done"
	err = s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "confirmed" {
			return uerr{Msg: "التأجيل للحجز المثبّت"}
		}
		cur, _, err := slotOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if sl.Dur == 0 {
			sl.Dur = cur.Dur
		}
		if sl.End() > 24*60 {
			return uerr{Msg: "الشغل لازم يخلص بنفس اليوم"}
		}
		if sl.Equal(cur) {
			return uerr{Msg: "نفس الموعد"}
		}
		// مراجعة الهجوم L35: اليوم والساعة سوا — نفس اليوم بساعة أبچر مو تأجيل، ووقت فات اليوم ما ينأجل إله
		if sl.Day.Before(cur.Day) || (sl.Day.Equal(cur.Day) && sl.Start < cur.Start) {
			return uerr{Msg: "التأجيل لموعد بعد الحالي — الموعد الأقرب يتغير بتثبيت جديد"}
		}
		if passed(sl, s.now()) {
			return uerr{Msg: "ساعة الموعد الجديد فاتت — اختار وقت جاي"}
		}
		days := int(sl.Day.Sub(cur.Day).Hours()/24 + 0.5)
		if days <= MaxPostpone { // مراجعة 12-04 (ثانية): تأجيل قصير وطلب طويل مفتوح ← الموافقة المتأخرة چانت ترجّع الموعد القديم فوگ الجديد
			var open bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_requests WHERE booking_id::text = $1 AND status = 'pending')`, id).Scan(&open); err != nil {
				return err
			}
			if open {
				return uerr{Msg: "اكو طلب مفتوح على هالحجز — اسحبه أو انتظر قراره قبل التأجيل"}
			}
		}
		if days > MaxPostpone {
			result = "pending"
			unit, err := s.unitOf(ctx, tx, by.ID)
			if err != nil {
				return err
			}
			shift, err := shiftOf(ctx, tx, sl.Start)
			if err != nil {
				return err
			}
			var rid string
			if err := tx.QueryRowContext(ctx, `INSERT INTO booking_requests (booking_id, kind, to_date, to_shift, to_start, to_duration, reason, requested_by)
				VALUES ($1, 'postpone', $2, $3, $4, $5, $6, $7) RETURNING id`, id, sl.Day, shift, sl.Start, sl.Dur, reason, by.ID).Scan(&rid); err != nil {
				if strings.Contains(err.Error(), "booking_request_one_open") {
					return uerr{Msg: "اكو طلب مفتوح على هالحجز"}
				}
				return err
			}
			wf, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: PostponeFlow, SubjectType: "booking_request", SubjectID: rid, UnitID: unit,
				Title: fmt.Sprintf("تأجيل %s %d يوم (%s ← %s): %s", code, days, cur.String(), sl.String(), reason), Link: "/admin/bookings?open=" + id})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE booking_requests SET workflow_id = $2 WHERE id = $1`, rid, wf); err != nil {
				return err
			}
			if err := event(ctx, tx, id, "postpone_requested", "", "", map[string]any{"to": sl.String(), "days": days}, reason, by.ID); err != nil {
				return err
			}
			return record(ctx, tx, by, ActCoordinate, id, map[string]any{"postponeRequest": sl.String(), "days": days}, reason)
		}
		if err := applyPostpone(ctx, tx, id, code, cur, sl, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActCoordinate, id, map[string]any{"postpone": sl.String()}, reason)
	})
	return result, err
}

func applyPostpone(ctx context.Context, tx *sql.Tx, id, code string, from, to Slot, reason, by string) error {
	people, err := crewOf(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := conflicts(ctx, tx, id, people, to); err != nil {
		return err
	}
	if err := setSlot(ctx, tx, id, to, ""); err != nil {
		return err
	}
	if err := event(ctx, tx, id, "postpone", "", "", map[string]any{"from": from.String(), "to": to.String()}, reason, by); err != nil {
		return err
	}
	return notify(ctx, tx, people, id, "تأجّل حجز "+code+" لـ"+to.String()+": "+reason, "", true)
}

// ═══ ١.٦ بانتظار الزبون ═══

func (s *Service) Wait(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "new" && st != "confirmed" {
			return uerr{Msg: "الحجز " + StatusAr[st] + " — «بانتظار الزبون» للجديد أو المثبّت"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'waiting', waiting_since = now(), updated_at = now() WHERE id::text = $1`, id); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", st, "waiting", nil, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"status": "waiting"}, reason)
	})
}

// Replied «الزبون رد»: يرجع مثبّت (حدثه بلا «crew» — التثبيت ينحسب للمنسّق اللي ثبّت، مو اللي ضغط «رد») إذا موعده باقي وكادره موجود، وإلا جديد (الموعد الفايت ينشال).
func (s *Service) Replied(ctx context.Context, by core.Actor, id, note string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, appt, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "waiting" {
			return uerr{Msg: "الحجز مو بانتظار الزبون"}
		}
		var leader bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_crew WHERE booking_id::text = $1 AND role = 'leader' AND removed_at IS NULL)`, id).Scan(&leader); err != nil {
			return err
		}
		to := "new"
		q := `UPDATE bookings SET status = 'new', appointment = NULL, shift = NULL, start_min = NULL, duration_minutes = NULL, waiting_since = NULL, updated_at = now() WHERE id::text = $1`
		note = strings.TrimSpace(note)
		if appt.Valid && !appt.Time.Before(s.today()) && leader {
			// مراجعة 12-04 (٣.٢): وقت الانتظار ما يحجز الكادر — يمكن انحجزوا بحجز ثاني أو بإجازة. يرجع مثبّت بس إذا بعدهم فاضين.
			sl, _, err := slotOf(ctx, tx, id)
			if err != nil {
				return err
			}
			people, err := crewOf(ctx, tx, id)
			if err != nil {
				return err
			}
			var ue uerr
			switch cerr := conflicts(ctx, tx, id, people, sl); {
			case cerr == nil:
				to = "confirmed"
				q = `UPDATE bookings SET status = 'confirmed', waiting_since = NULL, updated_at = now() WHERE id::text = $1`
			case errors.As(cerr, &ue):
				note = strings.TrimSpace(note + " — رجع جديد: " + ue.Msg)
			default:
				return cerr
			}
		}
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", st, to, nil, note, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"status": to}, "")
	})
}

// ═══ ٦ الإلغاء والمكرر ═══

func (s *Service) Cancel(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := cancelTx(ctx, tx, s.WF, id, code, st, reason, by.ID, nil); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"status": "cancelled"}, reason)
	})
}

func cancelTx(ctx context.Context, tx *sql.Tx, wf *workflow.Service, id, code, from, reason, by string, duplicateOf *string) error {
	if from != "new" && from != "waiting" && from != "confirmed" {
		return uerr{Msg: "الحجز " + StatusAr[from] + " — ما ينلغي"}
	}
	// مراجعة 12-04: طلب تأجيل/«مكرر» مفتوح على الحجز الملغي ينسحب — وإلا يبقى معلّق والموافقة عليه تفشل دايماً
	if err := withdrawOpen(ctx, tx, wf, id, by, "الحجز انلغى: "+reason); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'cancelled', cancel_reason = $2, duplicate_of = $3, waiting_since = NULL, updated_at = now() WHERE id::text = $1`,
		id, reason, duplicateOf); err != nil {
		return err
	}
	if err := event(ctx, tx, id, "status", from, "cancelled", nil, reason, by); err != nil {
		return err
	}
	people, err := crewOf(ctx, tx, id)
	if err != nil {
		return err
	}
	return notify(ctx, tx, people, id, "انلغى حجز "+code+": "+reason, "", true) // ٦.١
}

// withdrawOpen يسحب طلب التأجيل/«مكرر» المفتوح على الحجز (الحجز انلغى أو طلع من دورة الحجز).
func withdrawOpen(ctx context.Context, tx *sql.Tx, wf *workflow.Service, id, by, note string) error {
	if wf == nil {
		return nil
	}
	var open sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT workflow_id FROM booking_requests WHERE booking_id::text = $1 AND status = 'pending'`, id).Scan(&open); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !open.Valid {
		return nil
	}
	return wf.WithdrawFor(ctx, tx, core.Actor{ID: by, Kind: core.Staff}, open.String, note)
}

// RequestDuplicate (٦.٢) يطلب تأشير الحجز «مكرر» على الأصلي — بموافقة (مسار bookings.duplicate يرسمه الأدمن لمراقبة الوحدات).
func (s *Service) RequestDuplicate(ctx context.Context, by core.Actor, id, original, reason string) (string, error) {
	reason, err := reasonOK(reason)
	if err != nil {
		return "", err
	}
	if id == original {
		return "", uerr{Msg: "اختار الحجز الأصلي (مو نفسه)"}
	}
	var rid string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "new" && st != "waiting" && st != "confirmed" {
			return uerr{Msg: "الحجز " + StatusAr[st] + " — ما يتأشر مكرر"}
		}
		var ocode, ost, ocust, cust string
		err = tx.QueryRowContext(ctx, `SELECT o.code, o.status, o.customer_id, b.customer_id FROM bookings o, bookings b WHERE o.id::text = $1 AND b.id::text = $2`, original, id).Scan(&ocode, &ost, &ocust, &cust)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الحجز الأصلي مو موجود"}
		}
		if err != nil {
			return err
		}
		if ost == "cancelled" {
			return uerr{Msg: "الأصلي ملغي — اختار الحجز الماشي"}
		}
		fam, err := customers.Family(ctx, tx, cust)
		if err != nil {
			return err
		}
		same := false
		for _, f := range fam {
			same = same || f == ocust
		}
		if !same {
			fam2, err := customers.Family(ctx, tx, ocust)
			if err != nil {
				return err
			}
			for _, f := range fam2 {
				same = same || f == cust
			}
		}
		if !same {
			return uerr{Msg: "الحجزين لزبونين مختلفين — هذا مو تكرار"}
		}
		unit, err := s.unitOf(ctx, tx, by.ID)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO booking_requests (booking_id, kind, original_id, reason, requested_by) VALUES ($1, 'duplicate', $2, $3, $4) RETURNING id`,
			id, original, reason, by.ID).Scan(&rid); err != nil {
			if strings.Contains(err.Error(), "booking_request_one_open") {
				return uerr{Msg: "اكو طلب مفتوح على هالحجز"}
			}
			return err
		}
		wf, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: DuplicateFlow, SubjectType: "booking_request", SubjectID: rid, UnitID: unit,
			Title: code + " مكرر من " + ocode + ": " + reason, Link: "/admin/bookings?open=" + id})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE booking_requests SET workflow_id = $2 WHERE id = $1`, rid, wf); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "duplicate_requested", "", "", map[string]any{"original": ocode}, reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"duplicateOf": ocode}, reason)
	})
	return rid, err
}

// onRequestClose نتيجة التأجيل الطويل أو المكرر — بنفس معاملة القرار.
func onRequestClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	var booking, kind, reason, requester string
	var toDate sql.NullTime
	var toStart, toDur sql.NullInt64
	var original sql.NullString
	err := tx.QueryRowContext(ctx, `UPDATE booking_requests SET status = $2, decided_at = now() WHERE id::text = $1 AND status = 'pending'
		RETURNING booking_id, kind, to_date, to_start, to_duration, original_id, reason, requested_by`, r.SubjectID, string(o)).Scan(&booking, &kind, &toDate, &toStart, &toDur, &original, &reason, &requester)
	if err != nil {
		return err
	}
	if o != workflow.Approved { // الرفض والسحب ينسجلون حتى على المرحّل للمشاريع (ما يغيرون الحجز)
		return event(ctx, tx, booking, kind+"_"+string(o), "", "", nil, "", "")
	}
	st, code, _, _, err := lockBooking(ctx, tx, booking)
	if err != nil {
		return err
	}
	switch kind {
	case "postpone":
		if st != "confirmed" {
			return uerr{Msg: "الحجز صار " + StatusAr[st] + " — التأجيل ما ينطبق"}
		}
		if passed(Slot{Day: toDate.Time, Start: int(toStart.Int64)}, time.Now()) { // مراجعة 12-04 + الهجوم L35 (الساعة كمان)
			return uerr{Msg: "موعد التأجيل فات — ارفض الطلب وخل يطلب موعد جديد"}
		}
		cur, _, err := slotOf(ctx, tx, booking)
		if err != nil {
			return err
		}
		return applyPostpone(ctx, tx, booking, code, cur, Slot{Day: toDate.Time, Start: int(toStart.Int64), Dur: int(toDur.Int64)}, reason, requester)
	default: // duplicate
		if st != "new" && st != "waiting" && st != "confirmed" {
			return uerr{Msg: "الحجز صار " + StatusAr[st] + " — ما يتأشر مكرر"}
		}
		var ocode string
		if err := tx.QueryRowContext(ctx, `SELECT code FROM bookings WHERE id = $1`, original.String).Scan(&ocode); err != nil {
			return err
		}
		o := original.String
		return cancelTx(ctx, tx, nil, booking, code, st, "مكرر من "+ocode, requester, &o) // الطلب المفتوح هو هذا نفسه
	}
}

// ═══ القراءة ═══

type Line struct {
	ID        string  `json:"id"`
	ServiceID string  `json:"serviceId"`
	Service   string  `json:"service"`
	Item      string  `json:"item"`
	Name      string  `json:"name"`
	Qty       float64 `json:"qty"`
	Total     int64   `json:"total"`
	PriceID   string  `json:"priceId"`
	Removed   bool    `json:"removed"`
	Reason    *string `json:"reason,omitempty"`
}

type Member struct {
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	Role      string `json:"role"`
}

type Event struct {
	Kind   string          `json:"kind"`
	From   *string         `json:"from"`
	To     *string         `json:"to"`
	Data   json.RawMessage `json:"data"`
	Reason *string         `json:"reason"`
	By     *string         `json:"by"`
	At     time.Time       `json:"at"`
}

type Booking struct {
	ID            string    `json:"id"`
	Code          string    `json:"code"`
	CustomerID    string    `json:"customerId"`
	Customer      string    `json:"customer"`
	CustomerCode  string    `json:"customerCode"`
	Phone         string    `json:"phone"`
	Kind          string    `json:"kind"`
	Urgent        bool      `json:"urgent"`
	Source        string    `json:"source"`
	Address       string    `json:"address"`
	Notes         *string   `json:"notes"`
	DeviceCount   *int      `json:"deviceCount"`
	VehicleType   *string   `json:"vehicleType"`
	Status        string    `json:"status"`
	Holder        string    `json:"holder"`
	Appointment   *string   `json:"appointment"`
	Shift         *string   `json:"shift"`
	Start         *string   `json:"start"`    // ساعة البداية
	Duration      *int      `json:"duration"` // دقائق
	CancelReason  *string   `json:"cancelReason,omitempty"`
	DuplicateOf   *string   `json:"duplicateOf,omitempty"`
	ReturnOf      *string   `json:"returnOf,omitempty"`
	ReturnDecided bool      `json:"returnDecided"`
	Total         int64     `json:"total"`
	Leader        *string   `json:"leader"`
	CreatedAt     time.Time `json:"createdAt"`
	// التفاصيل (Get بس)
	Lines   []Line   `json:"lines,omitempty"`
	Crew    []Member `json:"crew,omitempty"`
	Events  []Event  `json:"events,omitempty"`
	Returns []Ref    `json:"possibleReturns,omitempty"`
	Pending *string  `json:"pendingRequest,omitempty"`
	Field   *Field   `json:"field,omitempty"` // ٤–٥ المراحل والصور والتقرير
	// SuggestedDuration مجموع مدد خدماته (افتراضي التثبيت)
	SuggestedDuration int `json:"suggestedDuration,omitempty"`
	// المرحلة ب
	Lat       *float64   `json:"lat,omitempty"`
	Lng       *float64   `json:"lng,omitempty"`
	DoneAt    *time.Time `json:"doneAt,omitempty"`
	InvoiceNo *string    `json:"invoiceNo,omitempty"`
	// Resolution طريقة التسكير: phone (بالتلفون — ما ينعاد فتحه) · finance (اعتماد آجل/مجاني)
	Resolution *string `json:"resolution,omitempty"`
}

const listSQL = `SELECT b.id, b.code, c.id, c.name, c.code, c.phone, k.name_ar, b.urgent, b.source,
	concat_ws('، ', g.name_ar, d.name_ar, l.name_ar, b.address_text), b.notes, b.device_count, b.vehicle_type, b.status, b.holder, b.appointment, b.shift,
	b.cancel_reason, dup.code, ret.code, b.return_decided, b.total,
	(SELECT a.display_name FROM booking_crew bc JOIN accounts a ON a.id = bc.account_id WHERE bc.booking_id = b.id AND bc.role = 'leader' AND bc.removed_at IS NULL),
	b.created_at, b.lat, b.lng, b.done_at, b.invoice_no, b.start_min, b.duration_minutes, b.resolution
	FROM bookings b JOIN customers c ON c.id = b.customer_id JOIN settings_items k ON k.id = b.kind_id
	LEFT JOIN geo_divisions g ON g.code = b.governorate_code LEFT JOIN geo_divisions d ON d.code = b.district_code LEFT JOIN geo_localities l ON l.id = b.locality_id
	LEFT JOIN bookings dup ON dup.id = b.duplicate_of LEFT JOIN bookings ret ON ret.id = b.return_of `

func scanBooking(sc interface{ Scan(...any) error }) (Booking, error) {
	var b Booking
	var appt sql.NullTime
	var startMin sql.NullInt64
	err := sc.Scan(&b.ID, &b.Code, &b.CustomerID, &b.Customer, &b.CustomerCode, &b.Phone, &b.Kind, &b.Urgent, &b.Source, &b.Address, &b.Notes, &b.DeviceCount, &b.VehicleType,
		&b.Status, &b.Holder, &appt, &b.Shift, &b.CancelReason, &b.DuplicateOf, &b.ReturnOf, &b.ReturnDecided, &b.Total, &b.Leader, &b.CreatedAt, &b.Lat, &b.Lng, &b.DoneAt, &b.InvoiceNo, &startMin, &b.Duration, &b.Resolution)
	if appt.Valid {
		v := clock.Format(appt.Time)
		b.Appointment = &v
	}
	if startMin.Valid {
		v := hhmm(int(startMin.Int64))
		b.Start = &v
	}
	return b, err
}

type Filter struct {
	Status string
	Q      string
	Offset int
}

func (s *Service) List(ctx context.Context, f Filter) ([]Booking, error) {
	where, args := []string{"true"}, []any{}
	if f.Status != "" {
		if StatusAr[f.Status] == "" {
			return nil, uerr{Msg: "حالة مو معروفة"}
		}
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("b.status = $%d", len(args)))
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, "%"+httpx.LikeEscape(strings.ToLower(q))+"%", customers.NormalizePhone(q)) // L28: % و _ حرفية
		where = append(where, fmt.Sprintf("(lower(b.code) LIKE $%d OR lower(c.name) LIKE $%d OR c.phone = $%d OR lower(c.code) LIKE $%d)", len(args)-1, len(args)-1, len(args), len(args)-1))
	}
	args = append(args, max(f.Offset, 0))
	rows, err := s.DB.QueryContext(ctx, listSQL+`WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(` ORDER BY b.created_at DESC, b.id DESC LIMIT 100 OFFSET $%d`, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Booking, error) {
	b, err := scanBooking(s.DB.QueryRowContext(ctx, listSQL+`WHERE b.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, httpx.NotFound{Msg: "الحجز مو موجود"}
	}
	if err != nil {
		return b, err
	}
	b.Lines, b.Crew, b.Events = []Line{}, []Member{}, []Event{}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.service_id, s.name_ar, l.item_code, l.item_name, l.qty, l.total, l.price_id, l.removed_at IS NOT NULL, l.remove_reason
		FROM booking_lines l JOIN services s ON s.id = l.service_id WHERE l.booking_id = $1 ORDER BY l.added_at, s.name_ar`, b.ID)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.ID, &l.ServiceID, &l.Service, &l.Item, &l.Name, &l.Qty, &l.Total, &l.PriceID, &l.Removed, &l.Reason); err != nil {
			rows.Close()
			return b, err
		}
		b.Lines = append(b.Lines, l)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT c.account_id, a.display_name, c.role FROM booking_crew c JOIN accounts a ON a.id = c.account_id
		WHERE c.booking_id = $1 AND c.removed_at IS NULL ORDER BY c.role DESC, a.display_name`, b.ID)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.AccountID, &m.Name, &m.Role); err != nil {
			rows.Close()
			return b, err
		}
		b.Crew = append(b.Crew, m)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT e.kind, e.from_status, e.to_status, e.data, e.reason, a.display_name, e.at FROM booking_events e
		LEFT JOIN accounts a ON a.id = e.by_id WHERE e.booking_id = $1 ORDER BY e.id`, b.ID)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Kind, &e.From, &e.To, &e.Data, &e.Reason, &e.By, &e.At); err != nil {
			rows.Close()
			return b, err
		}
		b.Events = append(b.Events, e)
	}
	rows.Close()
	if !b.ReturnDecided {
		if b.Returns, err = returnCandidates(ctx, s.DB, b.ID); err != nil {
			return b, err
		}
	}
	var pending sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT kind FROM booking_requests WHERE booking_id = $1 AND status = 'pending'`, b.ID).Scan(&pending); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return b, err
	}
	if pending.Valid {
		b.Pending = &pending.String
	}
	f, err := s.field(ctx, b.ID)
	if err != nil {
		return b, err
	}
	b.Field = &f
	if b.SuggestedDuration, err = suggestedDuration(ctx, s.DB, b.ID); err != nil {
		return b, err
	}
	return b, nil
}

// CrewOption موظف للتنسيق ويا حالته بيوم ووردية (مشغول بحجز، بإجازة).
type CrewOption struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Busy    *string `json:"busy"`
	OnLeave bool    `json:"onLeave"`
	// BOOKINGS ٣.٣ / SERVICES ٢.٢: مهارات خدمات الحجز — اقتراح مو إجبار
	SkillsNeed int      `json:"skillsNeed"`
	Missing    []string `json:"missing"`
}

// CrewOptions: booking اختياري — إذا انطى، كل فني ينعلّم بالمهارات الناقصة عنده من مهارات خدمات الحجز.
func (s *Service) CrewOptions(ctx context.Context, date, start string, dur int, booking string) ([]CrewOption, error) {
	sl, err := parseSlot(date, start, dur, time.Time{})
	if err != nil {
		return nil, err
	}
	if sl.Dur == 0 {
		sl.Dur = 60
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name,
		(SELECT b.code || ' ' || to_char(make_time(b.start_min / 60, b.start_min % 60, 0), 'HH24:MI') || '–' || to_char(make_time(((b.start_min + b.duration_minutes) / 60) % 24, (b.start_min + b.duration_minutes) % 60, 0), 'HH24:MI')
		   FROM booking_crew c JOIN bookings b ON b.id = c.booking_id WHERE c.account_id = a.id AND c.removed_at IS NULL
		   AND b.status IN ('confirmed','in_progress') AND b.holder <> 'projects' AND b.appointment = $1 AND b.start_min < $3 AND b.start_min + b.duration_minutes > $2 ORDER BY b.start_min LIMIT 1),
		EXISTS (SELECT 1 FROM leave_requests lr WHERE lr.account_id = a.id AND lr.status = 'approved' AND $1 BETWEEN lr.start_date AND lr.end_date
		   AND (lr.from_min IS NULL OR (lr.from_min < $3 AND lr.to_min > $2)))
		FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner ORDER BY a.display_name`, sl.Day, sl.Start, sl.End())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CrewOption{}
	for rows.Next() {
		var o CrewOption
		if err := rows.Scan(&o.ID, &o.Name, &o.Busy, &o.OnLeave); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if ExtraBusy != nil { // زيارات المشاريع (المشاريع ٥.١)
		for i := range out {
			if out[i].Busy != nil {
				continue
			}
			what, err := ExtraBusy(ctx, s.DB, out[i].ID, sl, "")
			if err != nil {
				return nil, err
			}
			if what != "" {
				out[i].Busy = &what
			}
		}
	}
	if booking != "" {
		if err := s.markSkills(ctx, booking, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// markSkills: «يكدر» من مهارات الفنيين (تطبيق التدريب — إذا موجود). اللي ما انحددت تنحسب ناقصة.
func (s *Service) markSkills(ctx context.Context, booking string, out []CrewOption) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT si.id, si.name_ar, si.sort_order FROM booking_lines l JOIN services sv ON sv.id = l.service_id
		CROSS JOIN LATERAL unnest(sv.skills) k(id) JOIN settings_items si ON si.id = k.id
		WHERE l.booking_id::text = $1 AND l.removed_at IS NULL ORDER BY si.sort_order, si.name_ar`, booking)
	if err != nil {
		return err
	}
	type sk struct{ id, name string }
	var need []sk
	ids := []string{}
	for rows.Next() {
		var x sk
		var ord int
		if err := rows.Scan(&x.id, &x.name, &ord); err != nil {
			rows.Close()
			return err
		}
		need = append(need, x)
		ids = append(ids, x.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(need) == 0 {
		return err
	}
	have := map[string]bool{}
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT to_regclass('employee_skills') IS NOT NULL`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		r2, err := s.DB.QueryContext(ctx, `SELECT account_id::text || '/' || skill_id::text FROM employee_skills WHERE can_perform AND skill_id::text = ANY($1)`, pq.Array(ids))
		if err != nil {
			return err
		}
		for r2.Next() {
			var k string
			if err := r2.Scan(&k); err != nil {
				r2.Close()
				return err
			}
			have[k] = true
		}
		r2.Close()
		if err := r2.Err(); err != nil {
			return err
		}
	}
	for i := range out {
		out[i].SkillsNeed = len(need)
		out[i].Missing = []string{}
		for _, x := range need {
			if !have[out[i].ID+"/"+x.id] {
				out[i].Missing = append(out[i].Missing, x.name)
			}
		}
	}
	return nil
}

func (s *Service) unitOf(ctx context.Context, tx *sql.Tx, account string) (string, error) {
	var u string
	err := tx.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, s.today(), account).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — الطلب يمشي بمسار وحدتك"}
	}
	return u, err
}
