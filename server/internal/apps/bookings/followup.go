package bookings

// المرحلة ج (قواعد الحجوزات ٧، ١.٦): قوائم المتابعة، وقت الالتزام وتنبيهاته، الترحيل للتقنيين، «رتّب مسار اليوم»، والأرشفة.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type rowsQ interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func ids(ctx context.Context, x rowsQ, q string, args ...any) ([]string, error) {
	rows, err := x.QueryContext(ctx, q, args...)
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

// holders الموظفين الفعالين اللي عندهم منحة حية للفعل (للتبليغ — مو للصلاحية).
func holders(ctx context.Context, x rowsQ, act core.Action, day time.Time) ([]string, error) {
	return ids(ctx, x, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, day, string(act))
}

// headsOf أعلى كرسي بكل وحدة يقعدون بيها هالناس (المدير لتنبيه «فات»).
func headsOf(ctx context.Context, x rowsQ, people []string, day time.Time) ([]string, error) {
	if len(people) == 0 {
		return nil, nil
	}
	return ids(ctx, x, `SELECT DISTINCT ON (e.unit_id) e.account_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.unit_id IN (SELECT unit_id FROM org_effective_assignments($1) WHERE account_id::text = ANY($2))
		ORDER BY e.unit_id, p.authority_rank DESC`, day, pq.Array(people))
}

// notifyCoordinators (٧.٦) الحجز الجديد يوصل لكل منسّق (غير اللي سجّله).
func notifyCoordinators(ctx context.Context, tx *sql.Tx, booking, code, except string, day time.Time) error {
	to, err := holders(ctx, tx, ActCoordinate, day)
	if err != nil {
		return err
	}
	out := to[:0]
	for _, a := range to {
		if a != except {
			out = append(out, a)
		}
	}
	return notify(ctx, tx, out, booking, "حجز جديد "+code+" — ينتظر التنسيق", "new:"+booking, false)
}

// ═══ ٧.١–٧.٢ قوائم المتابعة — كلها من الحالة بمكان واحد (١.٤) ═══

type FollowRow struct {
	Booking
	Reason      string     `json:"reason"`      // شنو الفايت
	Since       *time.Time `json:"since"`       // من متى
	Responsible *string    `json:"responsible"` // المسؤول
	Attempts    int        `json:"attempts,omitempty"`
	Due         *time.Time `json:"due,omitempty"` // وقت الالتزام
}

// slaDue (٧.٢) من الأبعد بين التسجيل وساعة بداية الموعد (بغداد) + أقل وقت التزام بين خدمات الحجز.
const slaDue = `(GREATEST(b.created_at, ((b.appointment + make_interval(mins => COALESCE(b.start_min, 0)))::timestamp AT TIME ZONE 'Asia/Baghdad'))
	+ make_interval(hours => (SELECT COALESCE(min(s.sla_hours), 48) FROM booking_lines l JOIN services s ON s.id = l.service_id WHERE l.booking_id = b.id AND l.removed_at IS NULL)))`

var lists = map[string]struct {
	where, reason, since, resp, order string
}{
	// (أ) إله موعد وما طلعوله بيومه  ·  (ب) جديد صارله يومين وما تثبّت
	"late": {
		where: `(b.status = 'confirmed' AND b.appointment < $1 AND NOT EXISTS (SELECT 1 FROM booking_stages st WHERE st.booking_id = b.id AND st.round = b.round AND st.stage = 'departed'))
			OR (b.status = 'new' AND b.created_at < now() - make_interval(days => ` + fmt.Sprint(LateNewDays) + `))`,
		reason: `CASE WHEN b.status = 'confirmed' THEN 'ما طلعوله الكادر بيوم موعده' ELSE 'جديد صارله يومين وما تثبّت' END`,
		since:  `CASE WHEN b.status = 'confirmed' THEN (b.appointment::timestamp AT TIME ZONE 'Asia/Baghdad') ELSE b.created_at END`,
		resp: `CASE WHEN b.status = 'confirmed' THEN (SELECT a.display_name FROM booking_crew c JOIN accounts a ON a.id = c.account_id WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL)
			ELSE (SELECT display_name FROM accounts WHERE id = b.created_by) END`,
		order: `since`,
	},
	// ٥.٣ منجز بلا ورق — المسؤول: مسؤول الخدمة إذا إلها (٢.٥ الخدمات)، وإلا الليدر
	"paperwork": {
		where:  `b.status = 'done'`,
		reason: `'منجز وناقصه الورق (الفاتورة)'`,
		since:  `b.done_at`,
		resp: `COALESCE((SELECT a.display_name FROM booking_lines l JOIN services s ON s.id = l.service_id
				JOIN org_effective_assignments($1) e ON e.position_id = s.owner_position_id JOIN accounts a ON a.id = e.account_id
				WHERE l.booking_id = b.id AND l.removed_at IS NULL LIMIT 1),
			(SELECT a.display_name FROM booking_crew c JOIN accounts a ON a.id = c.account_id WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL))`,
		order: `since`,
	},
	"waiting": {
		where:  `b.status = 'waiting'`,
		reason: `(SELECT e.reason FROM booking_events e WHERE e.booking_id = b.id AND e.to_status = 'waiting' ORDER BY e.id DESC LIMIT 1)`,
		since:  `b.waiting_since`,
		resp:   `(SELECT a.display_name FROM booking_events e JOIN accounts a ON a.id = e.by_id WHERE e.booking_id = b.id AND e.to_status = 'waiting' ORDER BY e.id DESC LIMIT 1)`,
		order:  `since`,
	},
	"technicians": {
		where:  `b.holder = 'technicians' AND b.status IN ('new','waiting','confirmed')`,
		reason: `(SELECT e.reason FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		since:  `(SELECT e.at FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		resp:   `(SELECT a.display_name FROM booking_events e JOIN accounts a ON a.id = e.by_id WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		order:  `since`,
	},
	// ١.٤ «↗️ مرحّل لإدارة أخرى» — المرحّل للمشاريع (فتح المشروع نفسه بقائمة الاستلام بتطبيق المشاريع)
	"projects": {
		where:  `b.holder = 'projects' AND b.status NOT IN ('cancelled','closed')`,
		reason: `(SELECT e.reason FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		since:  `(SELECT e.at FROM booking_events e WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		resp:   `(SELECT a.display_name FROM booking_events e JOIN accounts a ON a.id = e.by_id WHERE e.booking_id = b.id AND e.kind = 'transfer' ORDER BY e.id DESC LIMIT 1)`,
		order:  `since DESC`, // مراجعة 12-04: الأحدث أول (چان الحد 300 يخفي الجديد)
	},
	// ٧.٢ لوحة وقت الالتزام: المفتوح اللي قرب أو فات
	"sla": {
		where:  `b.status IN ('new','waiting','confirmed','in_progress') AND ` + slaDue + ` < now() + make_interval(hours => ` + fmt.Sprint(SLAWarnHours) + `)`,
		reason: `CASE WHEN ` + slaDue + ` < now() THEN 'فات وقت الالتزام' ELSE 'قرب وقت الالتزام' END`,
		since:  slaDue,
		resp:   `(SELECT a.display_name FROM booking_crew c JOIN accounts a ON a.id = c.account_id WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL)`,
		order:  `since`,
	},
}

// Follow قائمة متابعة: late · paperwork · waiting · technicians · projects · sla.
func (s *Service) Follow(ctx context.Context, list string) ([]FollowRow, error) {
	l, ok := lists[list]
	if !ok {
		return nil, uerr{Msg: "قائمة مو معروفة"}
	}
	cols := strings.Replace(listSQL, "SELECT b.id,", "SELECT "+l.reason+", "+l.since+" AS since, "+l.resp+", "+
		"(SELECT count(*) FROM booking_events e WHERE e.booking_id = b.id AND e.to_status = 'waiting'), "+slaDue+", b.id,", 1)
	notProjects := ` AND b.holder <> 'projects'`
	if list == "projects" {
		notProjects = ""
		// اللي انفتحله مشروع خلص من «المرحّل» — جدول المشاريع من تطبيق ثاني (بالسيرفر موجود دايماً؛ باختبار الحجوزات لحاله لا)
		var has bool
		if err := s.DB.QueryRowContext(ctx, `SELECT to_regclass('projects') IS NOT NULL`).Scan(&has); err != nil {
			return nil, err
		}
		if has {
			notProjects = ` AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.booking_id = b.id)`
		}
	}
	rows, err := s.DB.QueryContext(ctx, cols+`WHERE (`+l.where+`)`+notProjects+` AND $1::date IS NOT NULL ORDER BY `+l.order+` NULLS LAST LIMIT 300`, s.today())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FollowRow{}
	for rows.Next() {
		var f FollowRow
		var reason sql.NullString
		var due sql.NullTime
		b, err := scanBooking(prefixed{rows, []any{&reason, &f.Since, &f.Responsible, &f.Attempts, &due}})
		if err != nil {
			return nil, err
		}
		f.Booking, f.Reason = b, reason.String
		if due.Valid {
			f.Due = &due.Time
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// prefixed يقرا أعمدة زايدة قبل أعمدة الحجز.
type prefixed struct {
	sc  interface{ Scan(...any) error }
	pre []any
}

func (p prefixed) Scan(dst ...any) error {
	return p.sc.Scan(append(append([]any{}, p.pre...), dst...)...)
}

// ═══ ٧.٣ الترحيل للتقنيين ═══

// المشاريع ٣.١: to = projects ← يطلع من متابعة الحجوزات والمتأخرات ويوصل لصندوق المشاريع.
func (s *Service) Transfer(ctx context.Context, by core.Actor, id, to, reason string) error {
	if to == "" {
		to = "technicians"
	}
	if to != "technicians" && to != "projects" {
		return uerr{Msg: "الترحيل للتقنيين أو للمشاريع"}
	}
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		var holder string
		if err := tx.QueryRowContext(ctx, `SELECT holder FROM bookings WHERE id::text = $1`, id).Scan(&holder); err != nil {
			return err
		}
		if st != "new" && st != "waiting" && st != "confirmed" {
			return uerr{Msg: "الحجز " + StatusAr[st] + " — الترحيل للمفتوح بس"}
		}
		if holder != "bookings" {
			return uerr{Msg: "الحجز مرحّل أصلاً"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET holder = $2, updated_at = now() WHERE id::text = $1`, id, to); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "transfer", "", "", map[string]any{"to": to}, reason, by.ID); err != nil {
			return err
		}
		if to == "projects" {
			// طلب تأجيل/«مكرر» مفتوح ينسحب — الحجز طلع من دورة الحجز، والموافقة عليه بعدين چانت تفشل (مراجعة الهجوم C5)
			if err := withdrawOpen(ctx, tx, s.WF, id, by.ID, "الحجز انحوّل للمشاريع: "+reason); err != nil {
				return err
			}
			// الكادر (إذا مثبّت) يتبلّغ إن الحجز طلع من شغله — ما يكمل مراحله (مراجعة الهجوم C5)
			crew, err := crewOf(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, crew, id, "حجز "+code+" انحوّل للمشاريع — ما يكمل من حجوزاتك", "", true); err != nil {
				return err
			}
			if s.ToProjects != nil {
				if err := s.ToProjects(ctx, tx, id, code, reason); err != nil {
					return err
				}
			}
		} else {
			who, err := holders(ctx, tx, ActTechnicians, s.today())
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, who, id, "انرحّل إلكم حجز "+code+": "+reason, "transfer:"+id+":"+time.Now().Format(time.RFC3339Nano), false); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"holder": to}, reason)
	})
}

// TechDecide (٧.٣) التقني يقرر: phone (انحلّت بالتلفون ← تتسكّر) · visit (زيارة/كشف — يبقى عندهم) · crew (يحتاج طاقم ← يرجع للحجوزات، وبعدها ما يتسكّر بالتلفون).
func (s *Service) TechDecide(ctx context.Context, by core.Actor, id, decision, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) < 3 || utf8.RuneCountInString(note) > 500 {
		return uerr{Msg: "اكتب شنو صار"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		var holder string
		var crewReq bool
		if err := tx.QueryRowContext(ctx, `SELECT holder, crew_requested FROM bookings WHERE id::text = $1`, id).Scan(&holder, &crewReq); err != nil {
			return err
		}
		if holder != "technicians" || (st != "new" && st != "waiting" && st != "confirmed") {
			return httpx.NotFound{Msg: "الحجز مو مرحّل للتقنيين"}
		}
		switch decision {
		case "phone":
			if crewReq {
				return uerr{Msg: "انطلب لهالحجز طاقم — ما يتسكّر بالتلفون"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'closed', resolution = 'phone', done_at = now(), closed_by = $2, waiting_since = NULL, updated_at = now() WHERE id::text = $1`, id, by.ID); err != nil {
				return err
			}
			if err := event(ctx, tx, id, "status", st, "closed", map[string]any{"resolution": "phone"}, note, by.ID); err != nil {
				return err
			}
		case "visit":
			if err := event(ctx, tx, id, "tech_visit", "", "", nil, note, by.ID); err != nil {
				return err
			}
		case "crew":
			if _, err := tx.ExecContext(ctx, `UPDATE bookings SET holder = 'bookings', crew_requested = true, updated_at = now() WHERE id::text = $1`, id); err != nil {
				return err
			}
			if err := event(ctx, tx, id, "tech_crew", "", "", nil, note, by.ID); err != nil {
				return err
			}
			to, err := holders(ctx, tx, ActCoordinate, s.today())
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, to, id, "التقنيين يطلبون طاقم لحجز "+code+": "+note, "crew:"+id, true); err != nil {
				return err
			}
		default:
			return uerr{Msg: "القرار: بالتلفون، زيارة، أو طاقم"}
		}
		return record(ctx, tx, by, ActTechnicians, id, map[string]any{"decision": decision}, note)
	})
}

// ═══ ٧.٥ «رتّب مسار اليوم» ═══

type Config struct {
	CompanyLat *float64 `json:"companyLat"`
	CompanyLng *float64 `json:"companyLng"`
	ShiftSplit string   `json:"shiftSplit"` // HH:MM — قبله صباحي وبعده مسائي (للعرض)
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	var c Config
	var split int
	err := s.DB.QueryRowContext(ctx, `SELECT company_lat, company_lng, shift_split FROM bookings_config`).Scan(&c.CompanyLat, &c.CompanyLng, &split)
	c.ShiftSplit = hhmm(split)
	return c, err
}

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	if (c.CompanyLat == nil) != (c.CompanyLng == nil) || (c.CompanyLat != nil && (*c.CompanyLat < 29 || *c.CompanyLat > 38 || *c.CompanyLng < 38 || *c.CompanyLng > 49)) {
		return uerr{Msg: "موقع الشركة لازم داخل العراق (الرقمين سوا)"}
	}
	if c.ShiftSplit == "" {
		c.ShiftSplit = "14:00"
	}
	t, err := time.Parse("15:04", c.ShiftSplit)
	split := t.Hour()*60 + t.Minute()
	if err != nil || split < 360 || split > 1200 {
		return uerr{Msg: "حد الوردية بين 06:00 و20:00"}
	}
	_, err = s.write(ctx, by, ActSettings, "bookings_config", func(tx *sql.Tx) (string, any, error) {
		_, err := tx.ExecContext(ctx, `UPDATE bookings_config SET company_lat = $1, company_lng = $2, shift_split = $4, updated_by = $3, updated_at = now()`, c.CompanyLat, c.CompanyLng, by.ID, split)
		return "config", c, err
	})
	return err
}

type RouteStop struct {
	Booking
	FromPrev *int `json:"fromPrev"` // متر من المحطة اللي قبلها (أو الشركة)
}

type Route struct {
	Start      *Config     `json:"start"`
	Ordered    []RouteStop `json:"ordered"`    // بساعة البداية، وويا كل وحدة بُعدها عن اللي قبلها
	NoLocation []Booking   `json:"noLocation"` // بلا موقع — منفصلة
}

// MyRoute (٧.٥) حجوزات الفني بيوم بساعة البداية، ويا البعد بين المحطات. اللي بلا موقع منفصلة.
func (s *Service) MyRoute(ctx context.Context, account, date string) (Route, error) {
	r := Route{Ordered: []RouteStop{}, NoLocation: []Booking{}}
	day, err := clock.ParseDay(date)
	if err != nil {
		return r, uerr{Msg: "اليوم بصيغة 2026-12-01"}
	}
	mine, err := s.Mine(ctx, account)
	if err != nil {
		return r, err
	}
	c, err := s.Config(ctx)
	if err != nil {
		return r, err
	}
	var left []Booking
	for _, b := range mine {
		if b.Appointment == nil || *b.Appointment != clock.Format(day) || (b.Status != "confirmed" && b.Status != "in_progress") {
			continue
		}
		if b.Lat == nil {
			r.NoLocation = append(r.NoLocation, b)
		} else {
			left = append(left, b)
		}
	}
	// بساعة البداية (التعارض بالوقت يضمن ما يتداخلون)، وويا كل وحدة بُعدها عن اللي قبلها (الشركة أول مرة)
	sort.Slice(left, func(i, j int) bool { return *left[i].Start < *left[j].Start })
	if c.CompanyLat != nil {
		r.Start = &c
	}
	for i, b := range left {
		var d *int
		switch {
		case i > 0:
			v := meters(*left[i-1].Lat, *left[i-1].Lng, *b.Lat, *b.Lng)
			d = &v
		case r.Start != nil:
			v := meters(*c.CompanyLat, *c.CompanyLng, *b.Lat, *b.Lng)
			d = &v
		}
		r.Ordered = append(r.Ordered, RouteStop{Booking: b, FromPrev: d})
	}
	sort.Slice(r.NoLocation, func(i, j int) bool { return *r.NoLocation[i].Start < *r.NoLocation[j].Start })
	return r, nil
}

func (s *Service) write(ctx context.Context, by core.Actor, act core.Action, ttype string, do func(*sql.Tx) (string, any, error)) (string, error) {
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ch any
		var err error
		if id, ch, err = do(tx); err != nil {
			return err
		}
		return recordT(ctx, tx, by, act, ttype, id, ch)
	})
	return id, err
}

// ═══ الشغل الدوري: ٧.٢ تنبيهات وقت الالتزام (مرة وحدة لكل حجز) + ١.٦ أرشفة «بانتظار الزبون» ═══

type SweepResult struct {
	Warned, Overdue, Archived int
}

// مراجعة الهجوم L20: كل حجز بمعاملته — حجز واحد يفشل يطلع بالخطأ وما يرجّع أرشفة وتنبيهات الباقين.
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	var errs []error
	day := s.today()
	// ١.٦ بانتظار الزبون 5 أيام ← ملغي «استفسار فقط»
	stale := `status = 'waiting' AND waiting_since < now() - make_interval(days => ` + fmt.Sprint(WaitArchive) + `)`
	old, err := ids(ctx, s.DB, `SELECT id FROM bookings WHERE `+stale)
	if err != nil {
		return res, err
	}
	for _, id := range old {
		done := false
		err := s.tx(ctx, func(tx *sql.Tx) error {
			var code string
			err := tx.QueryRowContext(ctx, `SELECT code FROM bookings WHERE id = $1 AND `+stale+` FOR UPDATE`, id).Scan(&code)
			if errors.Is(err, sql.ErrNoRows) {
				return nil // تغيّر بالأثناء
			}
			if err != nil {
				return err
			}
			done = true
			return cancelTx(ctx, tx, s.WF, id, code, "waiting", fmt.Sprintf("استفسار فقط — بانتظار الزبون %d أيام", WaitArchive), "", nil)
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("أرشفة %s: %w", id, err))
		} else if done {
			res.Archived++
		}
	}
	// ٧.٢ قرب (للمنسقين) وفات (للمدير) — مرة وحدة: مفتاح التبليغ يمنع التكرار، والقصة تنكتب أول مرة بس
	type due struct {
		id, code string
		over     bool
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT b.id, b.code, `+slaDue+` < now() FROM bookings b
		WHERE b.status IN ('new','waiting','confirmed','in_progress') AND b.holder <> 'projects' AND `+slaDue+` < now() + make_interval(hours => `+fmt.Sprint(SLAWarnHours)+`)`)
	if err != nil {
		return res, errors.Join(append(errs, err)...)
	}
	var dues []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.code, &d.over); err != nil {
			rows.Close()
			return res, errors.Join(append(errs, err)...)
		}
		dues = append(dues, d)
	}
	rows.Close()
	if len(dues) == 0 {
		return res, errors.Join(errs...)
	}
	coords, err := holders(ctx, s.DB, ActCoordinate, day)
	if err != nil {
		return res, errors.Join(append(errs, err)...)
	}
	heads, err := headsOf(ctx, s.DB, coords, day)
	if err != nil {
		return res, errors.Join(append(errs, err)...)
	}
	for _, d := range dues {
		kind, to, title := "sla_warn", coords, "قرب وقت الالتزام بحجز "+d.code
		if d.over {
			kind, to, title = "sla_over", heads, "فات وقت الالتزام بحجز "+d.code
		}
		sent := false
		err := s.tx(ctx, func(tx *sql.Tx) error {
			var seen bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_events WHERE booking_id = $1 AND kind = $2)
				FROM bookings WHERE id = $1 FOR UPDATE`, d.id, kind).Scan(&seen); err != nil || seen {
				return err
			}
			if err := event(ctx, tx, d.id, kind, "", "", nil, "", ""); err != nil {
				return err
			}
			sent = true
			return notify(ctx, tx, to, d.id, title, kind+":"+d.id, d.over)
		})
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("تنبيه %s: %w", d.code, err))
		case sent && d.over:
			res.Overdue++
		case sent:
			res.Warned++
		}
	}
	return res, errors.Join(errs...)
}
