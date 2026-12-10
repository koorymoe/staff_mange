package desk

import (
	"context"
	"database/sql"
	"log"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/finance"
	"alamani/internal/platform/clock"
)

// Service قراءة بس — مكتب المدير ما يكتب شي.
type Service struct {
	DB       *sql.DB
	Bookings *bookings.Service
	Now      func() time.Time
}

func New(db *sql.DB, bk *bookings.Service) *Service {
	return &Service{DB: db, Bookings: bk, Now: time.Now}
}

type Pulse struct {
	TodayBookings  int `json:"todayBookings"`  // موعدها اليوم
	OpenBookings   int `json:"openBookings"`   // جديد/بانتظار/مثبّت/بالشغل
	NewComplaints  int `json:"newComplaints"`  // شكاوى حالتها «جديدة»
	Late           int `json:"late"`           // قائمة «المتأخرات»
	PaperMissing   int `json:"paperMissing"`   // قائمة «الورق الناقص»
	InField        int `json:"inField"`        // حجوزات بالشغل هسه
	WaitingClient  int `json:"waitingClient"`  // بانتظار الزبون
	NewUnconfirmed int `json:"newUnconfirmed"` // جديد ينتظر تنسيق
}

type Money struct {
	From         string `json:"from"`
	Bookings     int64  `json:"bookings"`
	Credit       int64  `json:"credit"`
	Projects     int64  `json:"projects"`
	Expenses     int64  `json:"expenses"`     // المصاريف المعتمدة هذا الشهر
	ExpensesWait int    `json:"expensesWait"` // مصاريف تنتظر تدقيق
}

type Attendance struct {
	Present int `json:"present"` // سجّلوا حضور اليوم
	Staff   int `json:"staff"`   // الموظفين الفعّالين
}

type Company struct {
	Staff     int `json:"staff"`
	Customers int `json:"customers"`
	Bookings  int `json:"bookings"`
	Gps       int `json:"gps"`
}

type Follow struct {
	Day        string      `json:"day"`
	Pulse      *Pulse      `json:"pulse"`
	Money      *Money      `json:"money"`
	Attendance *Attendance `json:"attendance"`
	Company    *Company    `json:"company"`
}

func (s *Service) Follow(ctx context.Context) Follow {
	now := s.Now().In(clock.Baghdad)
	day := clock.Day(now)
	out := Follow{Day: clock.Format(day)}
	fail := func(part string, err error) bool {
		if err != nil {
			log.Printf("desk: قسم %s ما وصل: %v", part, err)
			return true
		}
		return false
	}

	var p Pulse
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM bookings WHERE appointment = $1::date AND status NOT IN ('cancelled')),
		(SELECT count(*) FROM bookings WHERE status IN ('new','waiting','confirmed','in_progress')),
		(SELECT count(*) FROM complaints WHERE status = 'new'),
		(SELECT count(*) FROM bookings WHERE status = 'in_progress'),
		(SELECT count(*) FROM bookings WHERE status = 'waiting'),
		(SELECT count(*) FROM bookings WHERE status = 'new')`, out.Day).
		Scan(&p.TodayBookings, &p.OpenBookings, &p.NewComplaints, &p.InField, &p.WaitingClient, &p.NewUnconfirmed)
	if !fail("pulse", err) {
		late, err1 := s.Bookings.Follow(ctx, "late")
		paper, err2 := s.Bookings.Follow(ctx, "paperwork")
		if !fail("late", err1) && !fail("paperwork", err2) {
			p.Late, p.PaperMissing = len(late), len(paper)
			out.Pulse = &p
		}
	}

	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, clock.Baghdad)
	var m Money
	m.From = clock.Format(from)
	m.Bookings, m.Credit, m.Projects, err = finance.RevenueOf(ctx, s.DB, from, from.AddDate(0, 1, 0))
	if !fail("money", err) {
		err = s.DB.QueryRowContext(ctx, `SELECT
			(SELECT COALESCE(sum(amount), 0) FROM expenses WHERE status = 'approved' AND spent_on >= $1::date AND spent_on < $2::date),
			(SELECT count(*) FROM expenses WHERE status IN ('submitted','approval'))`, m.From, clock.Format(from.AddDate(0, 1, 0))).Scan(&m.Expenses, &m.ExpensesWait)
		if !fail("expenses", err) {
			out.Money = &m
		}
	}

	var a Attendance
	err = s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(DISTINCT c.account_id) FROM attendance_checkins c JOIN accounts x ON x.id = c.account_id WHERE c.day = $1::date AND x.active AND NOT x.is_owner),
		(SELECT count(*) FROM accounts WHERE kind = 'staff' AND active AND NOT is_owner)`, out.Day).Scan(&a.Present, &a.Staff)
	if !fail("attendance", err) {
		out.Attendance = &a
	}

	var c Company
	err = s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM accounts WHERE kind = 'staff' AND active AND NOT is_owner),
		(SELECT count(*) FROM customers WHERE active),
		(SELECT count(*) FROM bookings),
		(SELECT count(*) FROM gps_devices)`).Scan(&c.Staff, &c.Customers, &c.Bookings, &c.Gps)
	if !fail("company", err) {
		out.Company = &c
	}
	return out
}
