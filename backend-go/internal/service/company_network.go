package service

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

// ═══ 🏢 شبكة الشركة — دازاي 11-29 ═══
// «اريد تسجيل الحضور يعتمد عليها: من يجي تسجيل دخول من هذا الـIP… الوقت ينحسب من وقت الاتصال بالشبكة.
// ونريد نحسب ضياع الوقت: الموظف اجه ٨ وورا ساعتين طلع حجز — هاي الساعتين شنو سوّى بيهن».
//   • أي طلب من موظف داخل على النظام من IP الشركة ينسجّل «موجود بالشركة» (أول وآخر مرة باليوم).
//   • تسجيل الحضور من شبكة الشركة: وقت الحضور = أول مرة اتصل بالشبكة اليوم (إذا أبچر).
//   • تقرير الوقت: وصل، أول شغل (طلع لحجز أو بدأ شغل داخل الشركة)، والوقت الي بيناتهم.

type CompanyNetwork struct {
	db       *sqlx.DB
	mu       sync.Mutex
	ips      map[string]bool
	loadedAt time.Time
	lastW    map[string]time.Time
}

func NewCompanyNetwork(db *sqlx.DB) *CompanyNetwork {
	return &CompanyNetwork{db: db, lastW: map[string]time.Time{}}
}

func (c *CompanyNetwork) load() map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ips != nil && time.Since(c.loadedAt) < time.Minute {
		return c.ips
	}
	list := []string{}
	var raw []byte
	if err := c.db.Get(&raw, `SELECT ips FROM "CompanyNetwork" WHERE id = 1`); err == nil {
		_ = json.Unmarshal(raw, &list)
	}
	m := map[string]bool{}
	for _, ip := range list {
		m[ip] = true
	}
	c.ips, c.loadedAt = m, time.Now()
	return m
}

// IPs عناوين الشركة.
func (c *CompanyNetwork) IPs() []string {
	out := []string{}
	for ip := range c.load() {
		out = append(out, ip)
	}
	return out
}

// SetIPs يحفظ عناوين الشركة (IP عام، واحد أو أكثر).
func (c *CompanyNetwork) SetIPs(ips []string, by string) error {
	clean := []string{}
	seen := map[string]bool{}
	for _, ip := range ips {
		ip = strings.TrimSpace(ip)
		if ip == "" || seen[ip] {
			continue
		}
		if net.ParseIP(ip) == nil {
			return errors.New("عنوان غلط: " + ip)
		}
		seen[ip] = true
		clean = append(clean, ip)
	}
	if len(clean) > 10 {
		return errors.New("الحد الأقصى ١٠ عناوين")
	}
	b, _ := json.Marshal(clean)
	_, err := c.db.Exec(`INSERT INTO "CompanyNetwork" (id, ips, "updatedById", "updatedAt") VALUES (1, $1::jsonb, NULLIF($2, ''), now())
		ON CONFLICT (id) DO UPDATE SET ips = $1::jsonb, "updatedById" = NULLIF($2, ''), "updatedAt" = now()`, string(b), by)
	c.mu.Lock()
	c.ips = nil
	c.mu.Unlock()
	return err
}

// IsCompany هل هذا العنوان شبكة الشركة؟
func (c *CompanyNetwork) IsCompany(ip string) bool { return ip != "" && c.load()[ip] }

// Record ينسجّل الموظف موجود بالشركة (مرة كل دقيقتين بالكثير).
func (c *CompanyNetwork) Record(empID, ip string) {
	if empID == "" || !c.IsCompany(ip) {
		return
	}
	c.mu.Lock()
	if time.Since(c.lastW[empID]) < 2*time.Minute {
		c.mu.Unlock()
		return
	}
	c.lastW[empID] = time.Now()
	c.mu.Unlock()
	_, _ = c.db.Exec(`INSERT INTO "NetworkPresence" ("employeeId", day) VALUES ($1, baghdad_today())
		ON CONFLICT ("employeeId", day) DO UPDATE SET "lastSeen" = CURRENT_TIMESTAMP`, empID)
}

// AdjustCheckIn تسجيل حضور من شبكة الشركة: يرجع وقت الحضور لأول اتصال بالشبكة اليوم (إذا أبچر).
func (c *CompanyNetwork) AdjustCheckIn(attendanceID, empID, ip string) (bool, error) {
	if !c.IsCompany(ip) {
		return false, nil
	}
	c.Record(empID, ip)
	res, err := c.db.Exec(`UPDATE "Attendance" a SET "checkIn" = p."firstSeen"
		FROM "NetworkPresence" p
		WHERE a.id = $1 AND a."employeeId" = $2 AND p."employeeId" = $2 AND p.day = baghdad_today()
		  AND p."firstSeen" < a."checkIn"`, attendanceID, empID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// IdleRow يوم موظف: وصل، أول شغل، والوقت الي بيناتهم.
type IdleRow struct {
	EmployeeID    string     `db:"employeeId" json:"employeeId"`
	Name          string     `db:"name" json:"name"`
	Role          string     `db:"role" json:"role"`
	Arrived       *time.Time `db:"arrived" json:"arrived"`
	LastSeen      *time.Time `db:"lastSeen" json:"lastSeen"`
	OnNetwork     bool       `db:"onNetwork" json:"onNetwork"`
	FirstWork     *time.Time `db:"firstWork" json:"firstWork"`
	FirstWorkWhat *string    `db:"firstWorkWhat" json:"firstWorkWhat"`
	InHouseJobs   int        `db:"inHouseJobs" json:"inHouseJobs"`
	FieldJobs     int        `db:"fieldJobs" json:"fieldJobs"`
	IdleMinutes   *int       `db:"idleMinutes" json:"idleMinutes"`
}

// IdleReport يوم كامل (YYYY-MM-DD) لكل الكادر الميداني والي اتصلوا بالشبكة.
func (c *CompanyNetwork) IdleReport(day string) ([]IdleRow, error) {
	rows := []IdleRow{}
	err := c.db.Select(&rows, `
		WITH emp AS (
			SELECT e.id, e.name, e.role::text AS role FROM "Employee" e
			WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
		), arr AS (
			SELECT e.id,
			       LEAST(p."firstSeen", (SELECT min(a."checkIn") FROM "Attendance" a WHERE a."employeeId" = e.id AND baghdad_date(a."checkIn") = $1::date)) AS arrived,
			       GREATEST(p."lastSeen", (SELECT max(a."checkOut") FROM "Attendance" a WHERE a."employeeId" = e.id AND baghdad_date(a."checkIn") = $1::date)) AS "lastSeen",
			       p."employeeId" IS NOT NULL AS "onNetwork"
			FROM emp e LEFT JOIN "NetworkPresence" p ON p."employeeId" = e.id AND p.day = $1::date
		), jobs AS (
			-- شغل اليوم: طلعة لحجز (أول وقت تحرك/وصل/بدأ) أو شغل داخل الشركة (بدأ)
			SELECT ce.eid AS id, b.code, b."workLocation" = 'IN_HOUSE' AS inhouse,
			       COALESCE(m."departedAt", b."departedAt", m."arrivedAt", b."arrivedAt", m."workStartedAt", b."startedAt") AS at
			FROM "Booking" b
			LEFT JOIN LATERAL (SELECT "departedAt", "arrivedAt", "workStartedAt" FROM "Mission" WHERE "bookingId" = b.id ORDER BY "assignedAt" DESC LIMIT 1) m ON true
			CROSS JOIN LATERAL booking_crew_ids(b.id) ce(eid)
			WHERE baghdad_date(COALESCE(m."departedAt", b."departedAt", m."arrivedAt", b."arrivedAt", m."workStartedAt", b."startedAt", b."completedAt")) = $1::date
		), firstj AS (
			SELECT DISTINCT ON (id) id, at, CASE WHEN inhouse THEN 'شغل داخل الشركة ' ELSE 'طلع لحجز ' END || code AS what
			FROM jobs WHERE at IS NOT NULL ORDER BY id, at
		), cnt AS (
			SELECT id, count(DISTINCT code) FILTER (WHERE inhouse)::int AS ih, count(DISTINCT code) FILTER (WHERE NOT inhouse)::int AS fj FROM jobs GROUP BY id
		)
		SELECT e.id AS "employeeId", e.name, e.role, a.arrived, a."lastSeen", a."onNetwork",
		       f.at AS "firstWork", f.what AS "firstWorkWhat", COALESCE(n.ih, 0) AS "inHouseJobs", COALESCE(n.fj, 0) AS "fieldJobs",
		       CASE WHEN a.arrived IS NOT NULL AND f.at IS NOT NULL AND f.at > a.arrived THEN (EXTRACT(EPOCH FROM f.at - a.arrived) / 60)::int
		            WHEN a.arrived IS NOT NULL AND f.at IS NULL AND a."lastSeen" > a.arrived THEN (EXTRACT(EPOCH FROM a."lastSeen" - a.arrived) / 60)::int END AS "idleMinutes"
		FROM emp e JOIN arr a ON a.id = e.id
		LEFT JOIN firstj f ON f.id = e.id LEFT JOIN cnt n ON n.id = e.id
		WHERE a.arrived IS NOT NULL
		ORDER BY "idleMinutes" DESC NULLS LAST, e.name`, day)
	return rows, err
}

func timeNowBaghdadDay() string { return time.Now().In(time.FixedZone("Baghdad", 3*3600)).Format("2006-01-02") }
