package service

// ═══ ◆ مركز القيادة ← نظرة عامة والمعلومات والأقسام والتقارير والأمان (12-11 ع) ═══
// «من نضره عامه وانت نازل لازم كلهن يشتغلن وي النظام الجديد»: الشاشات كانت هيكلاً فارغاً
// بانتظار المصدر، وهسه تقرا من نظام الشركة الحقيقي. هذا الملف **قراءة بس** — ما يكتب
// ولا سطر. الأوامر (التوجيهات) تمر على خدمة الهيكل الموجودة (OrgService.IssueDirective)
// حتى تبقى قاعدة واحدة لمن يحق له يصدر ولمن.
//
// ⚠️ أي رقم هنا ينحسب من القاعدة لحظة الطلب. ما نخمّن ولا نملأ فراغ: لمن ماكو بيانات
// يرجع صفر أو قائمة فاضية والواجهة تكتب «لا يوجد».
//
// الوقت: جداول النظام القديمة `timestamp without time zone` مخزونة بتوقيت UTC، فاليوم
// يتحسب بتوقيت بغداد: (col AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Baghdad'.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type CmdCenterService struct {
	db  *sqlx.DB
	now func() time.Time
}

func NewCmdCenterService(db *sqlx.DB) *CmdCenterService {
	return &CmdCenterService{db: db, now: time.Now}
}

// bg عمود بلا منطقة (UTC) ← وقت بغداد. bgz عمود بمنطقة ← وقت بغداد.
func bg(col string) string  { return "((" + col + ") AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')" }
func bgz(col string) string { return "((" + col + ") AT TIME ZONE 'Asia/Baghdad')" }

// secKindAr اسم الحدث الأمني بالعربي. secRed الأنواع الي تعتبر إنذاراً أحمر (الباقي معلومة أو انتباه).
func secKindAr(col string) string {
	return `CASE ` + col + ` WHEN 'ACCOUNT_LOCKED' THEN 'قفل حساب' WHEN 'ACCOUNT_TEMP_LOCKED' THEN 'تعطيل مؤقت بعد محاولات خاطئة'
		WHEN 'ACCOUNT_UNLOCKED' THEN 'فتح حساب' WHEN 'ATTEMPTS_RESET' THEN 'تصفير المحاولات' WHEN 'AUTHZ_VIOLATION' THEN 'محاولة وصول غير مخوّل'
		WHEN 'COMMAND_LOGIN' THEN 'دخول مركز القيادة' WHEN 'LOGIN_FAILED' THEN 'دخول فاشل' WHEN 'LOGIN_WHILE_LOCKED' THEN 'محاولة دخول لحساب مقفول'
		WHEN 'PERMISSIONS_CHANGED' THEN 'تغيير صلاحيات' WHEN 'PRIVILEGED_LOGIN_ATTACK' THEN 'هجوم على حساب إداري' ELSE ` + col + ` END`
}

const secRed = `('ACCOUNT_LOCKED','ACCOUNT_TEMP_LOCKED','AUTHZ_VIOLATION','PRIVILEGED_LOGIN_ATTACK','LOGIN_WHILE_LOCKED')`
const secWarn = `('LOGIN_FAILED','PERMISSIONS_CHANGED')`

const bgToday = `(now() AT TIME ZONE 'Asia/Baghdad')::date`

func (s *CmdCenterService) today() time.Time {
	t := s.now().In(baghdad)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ═══ نظرة عامة ← الوضع الحالي ═══

type CmdTile struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Hint  string  `json:"hint"`
	Tone  string  `json:"tone"`
}

type CmdPing struct {
	EmployeeID string    `db:"employeeId" json:"employeeId"`
	Name       string    `db:"name" json:"name"`
	Lat        float64   `db:"latitude" json:"lat"`
	Lng        float64   `db:"longitude" json:"lng"`
	At         time.Time `db:"at" json:"at"`
	Booking    *string   `db:"booking" json:"booking"`
	Stage      *string   `db:"stage" json:"stage"`
}

type CmdEvent struct {
	At     time.Time `db:"at" json:"at"`
	Kind   string    `db:"kind" json:"kind"`
	Title  string    `db:"title" json:"title"`
	Detail string    `db:"detail" json:"detail"`
	Action *string   `db:"action" json:"action"` // للمشاريع: رمز الحدث (الواجهة تترجمه بقاموس المشاريع)
}

type CmdOverview struct {
	Tiles  []CmdTile  `json:"tiles"`
	Pings  []CmdPing  `json:"pings"`
	Events []CmdEvent `json:"events"`
}

// cmdOpenBookings الحجز الي بعده ما خلص ولا انلغى.
const cmdOpenBookings = `('PENDING','CONFIRMED','WAITING','IN_PROGRESS','PARTIAL')`

// activeDirectiveCounts التوجيهات الفعّالة، والي بعد ناقصها إقرار من جمهورها.
const activeDirectiveCounts = `SELECT count(*) AS total, count(*) FILTER (WHERE acks < audience) AS pending FROM (
	SELECT (SELECT count(*) FROM "OrgDirectiveAck" k WHERE k."directiveId" = d.id AND k."employeeId" IN (` + directiveAudienceSQL + `)) AS acks,
	       (SELECT count(*) FROM (` + directiveAudienceSQL + `) x) AS audience
	FROM "OrgDirective" d WHERE d."archivedAt" IS NULL) t`

func (s *CmdCenterService) Overview() (*CmdOverview, error) {
	out := &CmdOverview{Pings: []CmdPing{}, Events: []CmdEvent{}}
	var b struct {
		Today int `db:"today"`
		Done  int `db:"done"`
		Open  int `db:"open"`
	}
	if err := s.db.Get(&b, `SELECT
		count(*) FILTER (WHERE `+bg(`"scheduledAt"`)+`::date = `+bgToday+` AND status <> 'CANCELLED') AS today,
		count(*) FILTER (WHERE `+bg(`"scheduledAt"`)+`::date = `+bgToday+` AND status = 'COMPLETED') AS done,
		count(*) FILTER (WHERE status IN `+cmdOpenBookings+`) AS open
		FROM "Booking"`); err != nil {
		return nil, fmt.Errorf("bookings: %w", err)
	}
	var field struct {
		Pinged   int `db:"pinged"`
		Missions int `db:"missions"`
		Present  int `db:"present"`
	}
	if err := s.db.Get(&field, `SELECT
		(SELECT count(DISTINCT "employeeId") FROM "LocationPing" WHERE "createdAt" > (now() AT TIME ZONE 'UTC') - interval '60 minutes') AS pinged,
		(SELECT count(*) FROM "Mission" WHERE stage IN ('EN_ROUTE','ARRIVED','WORK_STARTED')) AS missions,
		(SELECT count(DISTINCT "employeeId") FROM "Attendance" WHERE `+bg(`"checkIn"`)+`::date = `+bgToday+` AND "checkOut" IS NULL) AS present`); err != nil {
		return nil, fmt.Errorf("field: %w", err)
	}
	var dir struct {
		Total   int `db:"total"`
		Pending int `db:"pending"`
	}
	if err := s.db.Get(&dir, activeDirectiveCounts); err != nil {
		return nil, fmt.Errorf("directives: %w", err)
	}
	al, err := s.Alerts()
	if err != nil {
		return nil, err
	}
	red := 0
	for _, a := range al {
		if a.Level == "red" {
			red += a.Count
		}
	}
	out.Tiles = []CmdTile{
		{Key: "bookings", Label: "حجوزات اليوم", Value: float64(b.Today), Hint: fmt.Sprintf("منجزة %d · مفتوحة بالكل %d", b.Done, b.Open), Tone: "info"},
		{Key: "field", Label: "كوادر بالميدان", Value: float64(field.Pinged), Hint: fmt.Sprintf("أرسلوا موقعاً خلال ساعة · مهمات جارية %d · حاضرون %d", field.Missions, field.Present), Tone: "ok"},
		{Key: "orders", Label: "أوامر معلّقة", Value: float64(dir.Pending), Hint: fmt.Sprintf("توجيهات بانتظار الإقرار من %d فعّالة", dir.Total), Tone: "warn"},
		{Key: "alerts", Label: "تنبيهات", Value: float64(red), Hint: "حمراء تحتاج قراراً الآن", Tone: "danger"},
	}
	if out.Pings, err = s.Pings(); err != nil {
		return nil, err
	}
	if out.Events, err = s.Events(40); err != nil {
		return nil, err
	}
	return out, nil
}

// Pings آخر موقع لكل موظف خلال ساعتين، ويا الحجز والمرحلة لو بمهمة.
func (s *CmdCenterService) Pings() ([]CmdPing, error) {
	out := []CmdPing{}
	err := s.db.Select(&out, `SELECT DISTINCT ON (p."employeeId") p."employeeId", e.name, p.latitude, p.longitude,
		(p."createdAt" AT TIME ZONE 'UTC') AS at, b.code AS booking,
		(SELECT m.stage::text FROM "Mission" m WHERE (m."leaderId" = p."employeeId" OR p."employeeId" = ANY(m."memberIds"))
			AND m.stage NOT IN ('COMPLETED','STOPPED') ORDER BY m."assignedAt" DESC NULLS LAST LIMIT 1) AS stage
		FROM "LocationPing" p JOIN "Employee" e ON e.id = p."employeeId"
		LEFT JOIN "Booking" b ON b.id = p."bookingId"
		WHERE p."createdAt" > (now() AT TIME ZONE 'UTC') - interval '2 hours'
		ORDER BY p."employeeId", p."createdAt" DESC`)
	return out, err
}

// Events مجرى أحداث موحّد من جداول النظام: حجوزات، مهمات، توجيهات، شكاوى، مصاريف، أمان، مشاريع.
func (s *CmdCenterService) Events(limit int) ([]CmdEvent, error) {
	out := []CmdEvent{}
	q := `SELECT at, kind, title, detail, action FROM (
		SELECT (b."createdAt" AT TIME ZONE 'UTC') AS at, 'booking' AS kind, 'حجز جديد ' || b.code AS title,
			COALESCE(sv.name, '') || ' · ' || COALESCE(c.name, '') AS detail, NULL::text AS action
			FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId" LEFT JOIN "Customer" c ON c.id = b."customerId"
			WHERE b."createdAt" > (now() AT TIME ZONE 'UTC') - interval '7 days'
		UNION ALL
		SELECT (b."completedAt" AT TIME ZONE 'UTC'), 'done', 'أُنجز الحجز ' || b.code, COALESCE(sv.name, ''), NULL
			FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId"
			WHERE b."completedAt" > (now() AT TIME ZONE 'UTC') - interval '7 days'
		UNION ALL
		SELECT (m."stoppedAt" AT TIME ZONE 'UTC'), 'stop', 'توقفت المهمة ' || m.code, COALESCE(m."stopReason", ''), NULL
			FROM "Mission" m WHERE m."stoppedAt" > (now() AT TIME ZONE 'UTC') - interval '7 days'
		UNION ALL
		SELECT d."issuedAt", 'order', 'توجيه: ' || d.title, COALESCE(e.name, ''), NULL
			FROM "OrgDirective" d LEFT JOIN "Employee" e ON e.id = d."issuedById"
			WHERE d."issuedAt" > now() - interval '7 days'
		UNION ALL
		SELECT (c."createdAt" AT TIME ZONE 'UTC'), 'complaint', 'شكوى جديدة', left(c.description, 120), NULL
			FROM "Complaint" c WHERE c."createdAt" > (now() AT TIME ZONE 'UTC') - interval '7 days'
		UNION ALL
		SELECT (x."createdAt" AT TIME ZONE 'UTC'), 'expense', 'طلب مصروف ' || to_char(x.amount, 'FM999,999,999,990') || ' د.ع', COALESCE(e.name, '') || ' · ' || left(COALESCE(x.description, ''), 80), NULL
			FROM "Expense" x LEFT JOIN "Employee" e ON e.id = x."employeeId"
			WHERE x."createdAt" > (now() AT TIME ZONE 'UTC') - interval '7 days'
		UNION ALL
		SELECT v."createdAt", 'security', 'حدث أمني: ' || ` + secKindAr("v.kind") + `, COALESCE(v."employeeName", '') || ' · ' || left(COALESCE(v.detail, ''), 80), NULL
			FROM "SecurityEvent" v WHERE v."createdAt" > now() - interval '7 days'
		UNION ALL
		SELECT pe."createdAt", 'project', 'مشروع ' || p.code || ' · ' || p.name, left(pe.detail, 100), pe.action
			FROM "PmEvent" pe JOIN "PmProject" p ON p.id = pe."projectId"
			WHERE pe."createdAt" > now() - interval '7 days'
	) u WHERE at IS NOT NULL ORDER BY at DESC LIMIT $1`
	err := s.db.Select(&out, q, limit)
	return out, err
}

// ═══ نظرة عامة ← النبض ═══

type CmdDay struct {
	Day       string  `db:"day" json:"day"`
	Created   int     `db:"created" json:"created"`
	Completed int     `db:"completed" json:"completed"`
	Collected float64 `db:"collected" json:"collected"`
}

type CmdStuck struct {
	Label   string  `db:"label" json:"label"`
	Count   int     `db:"count" json:"count"`
	MaxDays float64 `db:"maxDays" json:"maxDays"`
}

type CmdPulse struct {
	Tiles []CmdTile  `json:"tiles"`
	Days  []CmdDay   `json:"days"`
	Stuck []CmdStuck `json:"stuck"`
}

func (s *CmdCenterService) Pulse() (*CmdPulse, error) {
	out := &CmdPulse{Days: []CmdDay{}, Stuck: []CmdStuck{}}
	var k struct {
		Due      int      `db:"due"`
		Done     int      `db:"done"`
		Delay    *float64 `db:"delay"`
		Late     int      `db:"late"`
		Arrived  int      `db:"arrived"`
		Done7    int      `db:"done7"`
		Present7 int      `db:"present7"`
	}
	if err := s.db.Get(&k, `SELECT
		count(*) FILTER (WHERE "scheduledAt" BETWEEN (now() AT TIME ZONE 'UTC') - interval '30 days' AND (now() AT TIME ZONE 'UTC') AND status <> 'CANCELLED') AS due,
		count(*) FILTER (WHERE "scheduledAt" BETWEEN (now() AT TIME ZONE 'UTC') - interval '30 days' AND (now() AT TIME ZONE 'UTC') AND status = 'COMPLETED') AS done,
		avg(GREATEST(EXTRACT(EPOCH FROM ("arrivedAt" - "scheduledAt")) / 60, 0)) FILTER (WHERE "arrivedAt" IS NOT NULL AND "arrivedAt" > (now() AT TIME ZONE 'UTC') - interval '30 days') AS delay,
		count(*) FILTER (WHERE "arrivedAt" > (now() AT TIME ZONE 'UTC') - interval '30 days' AND "arrivedAt" > "scheduledAt" + interval '15 minutes') AS late,
		count(*) FILTER (WHERE "arrivedAt" > (now() AT TIME ZONE 'UTC') - interval '30 days') AS arrived,
		count(*) FILTER (WHERE "completedAt" > (now() AT TIME ZONE 'UTC') - interval '7 days') AS done7,
		(SELECT count(DISTINCT a."employeeId") FROM "Attendance" a JOIN "Employee" e ON e.id = a."employeeId"
			WHERE a."checkIn" > (now() AT TIME ZONE 'UTC') - interval '7 days' AND e.role = 'TECHNICIAN') AS present7
		FROM "Booking"`); err != nil {
		return nil, fmt.Errorf("pulse: %w", err)
	}
	rate, delay, prod := 0.0, 0.0, 0.0
	if k.Due > 0 {
		rate = float64(k.Done) * 100 / float64(k.Due)
	}
	if k.Delay != nil {
		delay = *k.Delay
	}
	if k.Present7 > 0 {
		prod = float64(k.Done7) / float64(k.Present7)
	}
	out.Tiles = []CmdTile{
		{Key: "rate", Label: "معدّل الإنجاز", Value: rate, Hint: fmt.Sprintf("%d منجز من %d موعد خلال ٣٠ يوماً", k.Done, k.Due), Tone: "ok"},
		{Key: "delay", Label: "متوسط التأخير (دقيقة)", Value: delay, Hint: fmt.Sprintf("تأخر الوصول عن الموعد · %d وصول متأخر من %d", k.Late, k.Arrived), Tone: "warn"},
		{Key: "prod", Label: "إنتاجية الكادر", Value: prod, Hint: fmt.Sprintf("%d منجز خلال ٧ أيام على %d فنياً حضر", k.Done7, k.Present7), Tone: "info"},
	}
	if err := s.db.Select(&out.Days, `WITH d AS (SELECT generate_series(`+bgToday+` - 13, `+bgToday+`, interval '1 day')::date AS day)
		SELECT to_char(d.day, 'YYYY-MM-DD') AS day,
		(SELECT count(*) FROM "Booking" b WHERE `+bg(`b."createdAt"`)+`::date = d.day) AS created,
		(SELECT count(*) FROM "Booking" b WHERE `+bg(`b."completedAt"`)+`::date = d.day) AS completed,
		(SELECT COALESCE(sum(b."amountCollected"), 0) FROM "Booking" b WHERE `+bg(`b."completedAt"`)+`::date = d.day AND b.status = 'COMPLETED') AS collected
		FROM d ORDER BY d.day`); err != nil {
		return nil, fmt.Errorf("days: %w", err)
	}
	if err := s.db.Select(&out.Stuck, `SELECT label, count, "maxDays" FROM (
		SELECT CASE status::text WHEN 'PENDING' THEN 'حجوزات بانتظار التأكيد' WHEN 'CONFIRMED' THEN 'حجوزات مؤكدة لم تبدأ'
			WHEN 'WAITING' THEN 'حجوزات بالانتظار' WHEN 'IN_PROGRESS' THEN 'حجوزات قيد التنفيذ' ELSE 'حجوزات منجزة جزئياً' END AS label,
			count(*)::int AS count, round((EXTRACT(EPOCH FROM max((now() AT TIME ZONE 'UTC') - "scheduledAt")) / 86400)::numeric, 1)::float8 AS "maxDays"
			FROM "Booking" WHERE status IN `+cmdOpenBookings+` AND "scheduledAt" < (now() AT TIME ZONE 'UTC') - interval '1 day'
			GROUP BY status
		UNION ALL
		SELECT 'مهمات عالقة بمرحلة: ' || CASE stage::text WHEN 'ASSIGNED' THEN 'مُسندة' WHEN 'MATERIALS_PREP' THEN 'تجهيز المواد'
			WHEN 'MATERIALS_READY' THEN 'المواد جاهزة' WHEN 'EN_ROUTE' THEN 'بالطريق' WHEN 'ARRIVED' THEN 'وصلت' ELSE 'بدأ العمل' END,
			count(*)::int, round((EXTRACT(EPOCH FROM max((now() AT TIME ZONE 'UTC') - "updatedAt")) / 86400)::numeric, 1)::float8
			FROM "Mission" WHERE stage NOT IN ('COMPLETED','STOPPED') AND "updatedAt" < (now() AT TIME ZONE 'UTC') - interval '1 day'
			GROUP BY stage
		UNION ALL
		SELECT 'شكاوى مفتوحة أكثر من يومين', count(*)::int, COALESCE(round((EXTRACT(EPOCH FROM max((now() AT TIME ZONE 'UTC') - "createdAt")) / 86400)::numeric, 1), 0)::float8
			FROM "Complaint" WHERE status IN ('NEW','IN_PROGRESS') AND "createdAt" < (now() AT TIME ZONE 'UTC') - interval '2 days'
			HAVING count(*) > 0
		UNION ALL
		SELECT 'مصاريف بانتظار القرار أكثر من يومين', count(*)::int, COALESCE(round((EXTRACT(EPOCH FROM max((now() AT TIME ZONE 'UTC') - "createdAt")) / 86400)::numeric, 1), 0)::float8
			FROM "Expense" WHERE status = 'PENDING' AND "createdAt" < (now() AT TIME ZONE 'UTC') - interval '2 days'
			HAVING count(*) > 0
	) t ORDER BY count DESC`); err != nil {
		return nil, fmt.Errorf("stuck: %w", err)
	}
	return out, nil
}

// ═══ نظرة عامة ← الإنذارات ═══

type CmdAlert struct {
	Level string   `json:"level"` // red | warn
	Title string   `json:"title"`
	Count int      `json:"count"`
	Items []string `json:"items"`
}

func (s *CmdCenterService) Alerts() ([]CmdAlert, error) {
	out := []CmdAlert{}
	add := func(level, title, q string, args ...any) error {
		items := []string{}
		if err := s.db.Select(&items, q, args...); err != nil {
			return fmt.Errorf("%s: %w", title, err)
		}
		if len(items) > 0 {
			a := CmdAlert{Level: level, Title: title, Count: len(items), Items: items}
			if len(a.Items) > 12 {
				a.Items = a.Items[:12]
			}
			out = append(out, a)
		}
		return nil
	}
	steps := []struct{ level, title, q string }{
		{"red", "حجوزات تجاوزت موعدها ولم تبدأ", `SELECT b.code || ' · ' || COALESCE(sv.name, '') || ' · موعدها ' || to_char(` + bg(`b."scheduledAt"`) + `, 'MM-DD HH24:MI')
			FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId"
			WHERE b.status IN ('PENDING','CONFIRMED','WAITING') AND b."scheduledAt" < (now() AT TIME ZONE 'UTC') - interval '2 hours'
			AND b."scheduledAt" > (now() AT TIME ZONE 'UTC') - interval '30 days' ORDER BY b."scheduledAt" LIMIT 200`},
		{"red", "مهمات توقفت خلال ٢٤ ساعة", `SELECT m.code || ' · ' || COALESCE(m."stopReason", 'بلا سبب مكتوب') FROM "Mission" m
			WHERE m.stage = 'STOPPED' AND m."stoppedAt" > (now() AT TIME ZONE 'UTC') - interval '24 hours' ORDER BY m."stoppedAt" DESC LIMIT 200`},
		{"red", "أحداث أمنية خطرة خلال ٢٤ ساعة", `SELECT ` + secKindAr("v.kind") + ` || ' · ' || COALESCE(v."employeeName", '') || ' · ' || to_char(` + bgz(`v."createdAt"`) + `, 'HH24:MI')
			FROM "SecurityEvent" v WHERE v.kind IN ` + secRed + ` AND v."createdAt" > now() - interval '24 hours' ORDER BY v."createdAt" DESC LIMIT 200`},
		{"warn", "دخول فاشل وتغيير صلاحيات خلال ٢٤ ساعة", `SELECT ` + secKindAr("v.kind") + ` || ' · ' || COALESCE(v."employeeName", '') || ' · ' || to_char(` + bgz(`v."createdAt"`) + `, 'HH24:MI')
			FROM "SecurityEvent" v WHERE v.kind IN ` + secWarn + ` AND v."createdAt" > now() - interval '24 hours' ORDER BY v."createdAt" DESC LIMIT 200`},
		{"red", "حسابات مقفولة", `SELECT e.name || ' · ' || COALESCE(e."lockedReason", '') FROM "Employee" e
			WHERE e."lockedAt" IS NOT NULL AND e.status = 'ACTIVE' ORDER BY e."lockedAt" DESC LIMIT 200`},
		{"warn", "شكاوى مفتوحة", `SELECT COALESCE(c.type, 'شكوى') || ' · ' || left(c.description, 80) FROM "Complaint" c
			WHERE c.status IN ('NEW','IN_PROGRESS') ORDER BY c."createdAt" LIMIT 200`},
		{"warn", "مصاريف بانتظار القرار", `SELECT to_char(x.amount, 'FM999,999,999,990') || ' د.ع · ' || COALESCE(e.name, '') || ' · ' || left(COALESCE(x.description, ''), 60)
			FROM "Expense" x LEFT JOIN "Employee" e ON e.id = x."employeeId" WHERE x.status = 'PENDING' ORDER BY x."createdAt" LIMIT 200`},
		{"warn", "تنبيهات وقت الخدمة خلال ٧ أيام", `SELECT COALESCE(b.code, '') || ' · ' || a.kind FROM "SlaAlert" a LEFT JOIN "Booking" b ON b.id = a."bookingId"
			WHERE a."createdAt" > now() - interval '7 days' ORDER BY a."createdAt" DESC LIMIT 200`},
		{"warn", "توجيهات لم يُقرّ بها الجميع", `SELECT title || ' · أقرّ ' || acks || ' من ' || audience FROM (
			SELECT d.title, d."issuedAt",
			(SELECT count(*) FROM "OrgDirectiveAck" k WHERE k."directiveId" = d.id AND k."employeeId" IN (` + directiveAudienceSQL + `)) AS acks,
			(SELECT count(*) FROM (` + directiveAudienceSQL + `) x) AS audience
			FROM "OrgDirective" d WHERE d."archivedAt" IS NULL) t WHERE acks < audience ORDER BY "issuedAt" DESC LIMIT 200`},
	}
	for _, st := range steps {
		if err := add(st.level, st.title, st.q); err != nil {
			return nil, err
		}
	}
	// إنذارات المشاريع من نفس حساب لوحة المشاريع (تأخير، تجاوز كلفة، ضمانات…)
	pf, err := NewPmService(s.db).Portfolio()
	if err != nil {
		return nil, fmt.Errorf("pm alerts: %w", err)
	}
	reds, warns := []string{}, []string{}
	for _, a := range pf.Alerts {
		t := a.Code + " · " + a.Text
		if a.Level == "danger" || a.Level == "red" {
			reds = append(reds, t)
		} else {
			warns = append(warns, t)
		}
	}
	if len(reds) > 0 {
		out = append(out, CmdAlert{Level: "red", Title: "إنذارات المشاريع", Count: len(reds), Items: reds})
	}
	if len(warns) > 0 {
		out = append(out, CmdAlert{Level: "warn", Title: "انتباهات المشاريع", Count: len(warns), Items: warns})
	}
	return out, nil
}

// ═══ المعلومات ═══

type CmdCount struct {
	Label string  `db:"label" json:"label"`
	Count int     `db:"count" json:"count"`
	Sum   float64 `db:"sum" json:"sum"`
}

type CmdOps struct {
	Open     []CmdCount `json:"open"`
	Types    []CmdCount `json:"types"`
	Roles    []CmdCount `json:"roles"`
	Staff    CmdStaff   `json:"staff"`
	Services []CmdCount `json:"services"`
}

type CmdStaff struct {
	Active  int `db:"active" json:"active"`
	OnDuty  int `db:"onDuty" json:"onDuty"`
	Present int `db:"present" json:"present"`
	Leave   int `db:"leave" json:"leave"`
	Online  int `db:"online" json:"online"`
}

var cmdBookingStatusSQL = `CASE status::text WHEN 'PENDING' THEN 'بانتظار التأكيد' WHEN 'CONFIRMED' THEN 'مؤكد' WHEN 'WAITING' THEN 'بالانتظار'
	WHEN 'IN_PROGRESS' THEN 'قيد التنفيذ' WHEN 'PARTIAL' THEN 'منجز جزئياً' WHEN 'COMPLETED' THEN 'منجز' ELSE 'ملغى' END`

var cmdBookingTypeSQL = `CASE "bookingType"::text WHEN 'REGULAR' THEN 'عادي' WHEN 'MAINTENANCE' THEN 'صيانة' WHEN 'INTERNAL' THEN 'داخلي'
	WHEN 'SOLAR' THEN 'طاقة شمسية' WHEN 'SURVEY' THEN 'كشف' WHEN 'COMPLAINT' THEN 'شكوى' WHEN 'DECOR' THEN 'ديكور' ELSE 'غير محدد' END`

func (s *CmdCenterService) Ops() (*CmdOps, error) {
	out := &CmdOps{Open: []CmdCount{}, Types: []CmdCount{}, Roles: []CmdCount{}, Services: []CmdCount{}}
	steps := []struct {
		dst *[]CmdCount
		q   string
	}{
		{&out.Open, `SELECT ` + cmdBookingStatusSQL + ` AS label, count(*)::int AS count, COALESCE(sum("quotedPrice"), 0) AS sum FROM "Booking"
			WHERE status IN ` + cmdOpenBookings + ` GROUP BY status ORDER BY count DESC`},
		{&out.Types, `SELECT ` + cmdBookingTypeSQL + ` AS label, count(*)::int AS count, COALESCE(sum("amountCollected") FILTER (WHERE status = 'COMPLETED'), 0) AS sum FROM "Booking"
			WHERE "createdAt" > (now() AT TIME ZONE 'UTC') - interval '30 days' GROUP BY "bookingType" ORDER BY count DESC`},
		{&out.Services, `SELECT COALESCE(sv.name, 'بلا خدمة') AS label, count(*)::int AS count, COALESCE(sum(b."amountCollected") FILTER (WHERE b.status = 'COMPLETED'), 0) AS sum
			FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId"
			WHERE b."createdAt" > (now() AT TIME ZONE 'UTC') - interval '30 days' GROUP BY sv.name ORDER BY count DESC LIMIT 15`},
		{&out.Roles, `SELECT role::text AS label, count(*)::int AS count, count(*) FILTER (WHERE "onDuty")::float8 AS sum FROM "Employee"
			WHERE status = 'ACTIVE' GROUP BY role ORDER BY count DESC`},
	}
	for _, st := range steps {
		if err := s.db.Select(st.dst, st.q); err != nil {
			return nil, fmt.Errorf("ops: %w", err)
		}
	}
	if err := s.db.Get(&out.Staff, `SELECT
		(SELECT count(*) FROM "Employee" WHERE status = 'ACTIVE') AS active,
		(SELECT count(*) FROM "Employee" WHERE status = 'ACTIVE' AND "onDuty") AS "onDuty",
		(SELECT count(DISTINCT "employeeId") FROM "Attendance" WHERE `+bg(`"checkIn"`)+`::date = `+bgToday+`) AS present,
		(SELECT count(DISTINCT "employeeId") FROM "LeaveRequest" WHERE status = 'APPROVED' AND `+bgToday+` BETWEEN "startDate" AND "endDate") AS leave,
		(SELECT count(*) FROM "EmployeePresence" WHERE "lastSeenAt" > now() - interval '15 minutes') AS online`); err != nil {
		return nil, fmt.Errorf("staff: %w", err)
	}
	return out, nil
}

type CmdMoneyLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Kind   string  `json:"kind"` // in | out
}

type CmdMoney struct {
	Month string         `json:"month"`
	In    float64        `json:"in"`
	Out   float64        `json:"out"`
	Net   float64        `json:"net"`
	Lines []CmdMoneyLine `json:"lines"`
	Days  []CmdMoneyDay  `json:"days"`
}

type CmdMoneyDay struct {
	Day string  `db:"day" json:"day"`
	In  float64 `db:"in" json:"in"`
	Out float64 `db:"out" json:"out"`
}

// monthRange "YYYY-MM" ← أول يوم وأول يوم بالشهر الجاي (فارغ = الشهر الحالي ببغداد).
func (s *CmdCenterService) monthRange(m string) (time.Time, time.Time, error) {
	if strings.TrimSpace(m) == "" {
		t := s.today()
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC), nil
	}
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return time.Time{}, time.Time{}, PmUserErr("الشهر بصيغة YYYY-MM")
	}
	return t, t.AddDate(0, 1, 0), nil
}

// moneyInSQL / moneyOutSQL مصادر الوارد والصادر — كل سطر باسمه حتى ما ينخلط شي.
const moneyInSQL = `
	SELECT 'محصّل الحجوزات المنجزة' AS label, ` + `((b."completedAt") AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')::date AS day, b."amountCollected"::float8 AS amount
		FROM "Booking" b WHERE b.status = 'COMPLETED' AND b."amountCollected" > 0
	UNION ALL
	SELECT 'مقبوضات دفعات المشاريع', (pb."paidAt" AT TIME ZONE 'Asia/Baghdad')::date, pb."paidAmount"::float8
		FROM "PmBilling" pb WHERE pb."paidAt" IS NOT NULL AND pb."voidedAt" IS NULL AND pb."paidAmount" > 0`

const moneyOutSQL = `
	SELECT 'مصاريف الموظفين المعتمدة' AS label, ((x."createdAt") AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')::date AS day, x.amount::float8 AS amount
		FROM "Expense" x WHERE x.status = 'APPROVED'
	UNION ALL
	SELECT 'مصاريف المشاريع', pc."spentOn", pc.amount::float8
		FROM "PmCost" pc WHERE pc."voidedAt" IS NULL`

func (s *CmdCenterService) Money(month string) (*CmdMoney, error) {
	from, to, err := s.monthRange(month)
	if err != nil {
		return nil, err
	}
	out := &CmdMoney{Month: from.Format("2006-01"), Lines: []CmdMoneyLine{}, Days: []CmdMoneyDay{}}
	rows := []struct {
		Label  string  `db:"label"`
		Kind   string  `db:"kind"`
		Amount float64 `db:"amount"`
	}{}
	if err := s.db.Select(&rows, `SELECT label, kind, sum(amount) AS amount FROM (
		SELECT label, 'in' AS kind, day, amount FROM (`+moneyInSQL+`) i
		UNION ALL SELECT label, 'out', day, amount FROM (`+moneyOutSQL+`) o
	) t WHERE day >= $1 AND day < $2 GROUP BY label, kind ORDER BY kind, amount DESC`, from, to); err != nil {
		return nil, fmt.Errorf("money: %w", err)
	}
	for _, r := range rows {
		out.Lines = append(out.Lines, CmdMoneyLine{Label: r.Label, Amount: r.Amount, Kind: r.Kind})
		if r.Kind == "in" {
			out.In += r.Amount
		} else {
			out.Out += r.Amount
		}
	}
	out.Net = out.In - out.Out
	if err := s.db.Select(&out.Days, `WITH d AS (SELECT generate_series($1::date, $2::date - 1, interval '1 day')::date AS day),
		t AS (SELECT 'in' AS kind, day, amount FROM (`+moneyInSQL+`) i UNION ALL SELECT 'out', day, amount FROM (`+moneyOutSQL+`) o)
		SELECT to_char(d.day, 'YYYY-MM-DD') AS day,
		COALESCE((SELECT sum(amount) FROM t WHERE t.day = d.day AND kind = 'in'), 0) AS in,
		COALESCE((SELECT sum(amount) FROM t WHERE t.day = d.day AND kind = 'out'), 0) AS out
		FROM d ORDER BY d.day`, from, to); err != nil {
		return nil, fmt.Errorf("money days: %w", err)
	}
	return out, nil
}

type CmdCustomers struct {
	Total     int        `db:"total" json:"total"`
	NewMonth  int        `db:"newMonth" json:"newMonth"`
	Repeat    int        `db:"repeat" json:"repeat"`
	Complaint int        `db:"complaint" json:"complaint"`
	Months    []CmdCount `json:"months"`
	Places    []CmdCount `json:"places"`
}

func (s *CmdCenterService) Customers() (*CmdCustomers, error) {
	out := &CmdCustomers{Months: []CmdCount{}, Places: []CmdCount{}}
	if err := s.db.Get(out, `SELECT
		(SELECT count(*) FROM "Customer") AS total,
		(SELECT count(*) FROM "Customer" WHERE date_trunc('month', `+bg(`"createdAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad')) AS "newMonth",
		(SELECT count(*) FROM (SELECT "customerId" FROM "Booking" WHERE status <> 'CANCELLED' GROUP BY "customerId" HAVING count(*) > 1) r) AS repeat,
		(SELECT count(*) FROM "Complaint" WHERE status IN ('NEW','IN_PROGRESS')) AS complaint`); err != nil {
		return nil, fmt.Errorf("customers: %w", err)
	}
	if err := s.db.Select(&out.Months, `WITH m AS (SELECT generate_series(date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad') - interval '5 months',
			date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad'), interval '1 month') AS m)
		SELECT to_char(m.m, 'YYYY-MM') AS label,
		(SELECT count(*) FROM "Customer" c WHERE date_trunc('month', `+bg(`c."createdAt"`)+`) = m.m)::int AS count,
		(SELECT count(*) FROM "Booking" b WHERE date_trunc('month', `+bg(`b."createdAt"`)+`) = m.m AND b.status <> 'CANCELLED')::float8 AS sum
		FROM m ORDER BY m.m`); err != nil {
		return nil, fmt.Errorf("customer months: %w", err)
	}
	if err := s.db.Select(&out.Places, `SELECT COALESCE(NULLIF(trim(split_part(location, '-', 1)), ''), 'بلا موقع') AS label, count(*)::int AS count, 0::float8 AS sum
		FROM "Customer" GROUP BY 1 ORDER BY count DESC LIMIT 10`); err != nil {
		return nil, fmt.Errorf("customer places: %w", err)
	}
	return out, nil
}

// ═══ الأقسام ═══

type CmdDivision struct {
	ID      string `db:"id" json:"id"`
	Name    string `db:"name" json:"name"`
	Staff   int    `db:"staff" json:"staff"`
	Present int    `db:"present" json:"present"`
	Units   int    `db:"units" json:"units"`
	Head    string `db:"head" json:"head"`
}

type CmdField struct {
	Services  []CmdFieldRow `json:"services"`
	Divisions []CmdDivision `json:"divisions"`
}

type CmdFieldRow struct {
	Label     string  `db:"label" json:"label"`
	Open      int     `db:"open" json:"open"`
	Today     int     `db:"today" json:"today"`
	Month     int     `db:"month" json:"month"`
	Collected float64 `db:"collected" json:"collected"`
}

func (s *CmdCenterService) Field() (*CmdField, error) {
	out := &CmdField{Services: []CmdFieldRow{}, Divisions: []CmdDivision{}}
	if err := s.db.Select(&out.Services, `SELECT COALESCE(NULLIF(sv.category, ''), sv.name, 'بلا خدمة') AS label,
		count(*) FILTER (WHERE b.status IN `+cmdOpenBookings+`)::int AS open,
		count(*) FILTER (WHERE `+bg(`b."scheduledAt"`)+`::date = `+bgToday+` AND b.status <> 'CANCELLED')::int AS today,
		count(*) FILTER (WHERE b.status = 'COMPLETED' AND date_trunc('month', `+bg(`b."completedAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad'))::int AS month,
		COALESCE(sum(b."amountCollected") FILTER (WHERE b.status = 'COMPLETED' AND date_trunc('month', `+bg(`b."completedAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad')), 0) AS collected
		FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId"
		GROUP BY 1 HAVING count(*) FILTER (WHERE b.status IN `+cmdOpenBookings+`) > 0
			OR count(*) FILTER (WHERE b."createdAt" > (now() AT TIME ZONE 'UTC') - interval '60 days') > 0
		ORDER BY open DESC, month DESC LIMIT 30`); err != nil {
		return nil, fmt.Errorf("field services: %w", err)
	}
	if err := s.db.Select(&out.Divisions, `SELECT dv.id, dv.name,
		(SELECT count(DISTINCT a."employeeId") FROM "OrgAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
			WHERE a."divisionId" = dv.id AND a."endedAt" IS NULL AND e.status = 'ACTIVE')::int AS staff,
		(SELECT count(DISTINCT a."employeeId") FROM "OrgAssignment" a JOIN "Attendance" t ON t."employeeId" = a."employeeId"
			WHERE a."divisionId" = dv.id AND a."endedAt" IS NULL AND `+bg(`t."checkIn"`)+`::date = `+bgToday+`)::int AS present,
		(SELECT count(*) FROM "OrgUnit" u WHERE u."divisionId" = dv.id)::int AS units,
		COALESCE((SELECT e.name FROM "OrgAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
			WHERE a."divisionId" = dv.id AND a."endedAt" IS NULL AND a."unitId" IS NULL AND a.position = 'DIRECTOR' LIMIT 1), '') AS head
		FROM "OrgDivision" dv ORDER BY dv.sort, dv.name`); err != nil {
		return nil, fmt.Errorf("divisions: %w", err)
	}
	return out, nil
}

type CmdSupport struct {
	Stock struct {
		Items     int        `db:"items" json:"items"`
		Tracked   int        `db:"tracked" json:"tracked"`
		Out       int        `db:"out" json:"out"`
		Value     float64    `db:"value" json:"value"`
		CountedAt *time.Time `db:"countedAt" json:"countedAt"`
	} `json:"stock"`
	Low   []CmdCount `json:"low"`
	Fleet struct {
		Vehicles int `db:"vehicles" json:"vehicles"`
		Running  int `db:"running" json:"running"`
		KmMonth  int `db:"kmMonth" json:"kmMonth"`
		Incident int `db:"incident" json:"incident"`
	} `json:"fleet"`
	Running  []CmdCount `json:"running"`
	Accounts struct {
		PendingCount int     `db:"pendingCount" json:"pendingCount"`
		PendingSum   float64 `db:"pendingSum" json:"pendingSum"`
		Approved     float64 `db:"approved" json:"approved"`
		Collected    float64 `db:"collected" json:"collected"`
		Unverified   int     `db:"unverified" json:"unverified"`
	} `json:"accounts"`
}

func (s *CmdCenterService) Support() (*CmdSupport, error) {
	out := &CmdSupport{Low: []CmdCount{}, Running: []CmdCount{}}
	// الكمية الفارغة (NULL) = مادة ما تنتابع كميتها، مو نافدة
	if err := s.db.Get(&out.Stock, `SELECT count(*)::int AS items, count(*) FILTER (WHERE "stockQty" IS NOT NULL)::int AS tracked,
		count(*) FILTER (WHERE "stockQty" IS NOT NULL AND "stockQty" <= 0)::int AS out,
		COALESCE(sum(GREATEST("stockQty", 0) * COALESCE("wholesalePrice", 0)), 0)::float8 AS value, max("stockCountedAt") AS "countedAt" FROM "Material"`); err != nil {
		return nil, fmt.Errorf("stock: %w", err)
	}
	if err := s.db.Select(&out.Low, `SELECT name AS label, COALESCE("stockQty", 0)::int AS count, COALESCE("wholesalePrice", 0)::float8 AS sum FROM "Material"
		WHERE "stockQty" IS NOT NULL AND "stockQty" <= 0 ORDER BY name LIMIT 20`); err != nil {
		return nil, fmt.Errorf("low stock: %w", err)
	}
	if err := s.db.Get(&out.Fleet, `SELECT
		(SELECT count(*) FROM "Vehicle" WHERE "isActive")::int AS vehicles,
		(SELECT count(*) FROM "VehicleMission" WHERE "endedAt" IS NULL AND "startedAt" IS NOT NULL)::int AS running,
		(SELECT COALESCE(sum("distanceKm"), 0) FROM "VehicleMission" WHERE date_trunc('month', `+bg(`"startedAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad'))::int AS "kmMonth",
		(SELECT count(*) FROM "VehicleIncident" WHERE "createdAt" > (now() AT TIME ZONE 'UTC') - interval '30 days')::int AS incident`); err != nil {
		return nil, fmt.Errorf("fleet: %w", err)
	}
	if err := s.db.Select(&out.Running, `SELECT v.name || ' · ' || COALESCE(e.name, '') || ' · ' || COALESCE(m.destination, '') AS label,
		(EXTRACT(EPOCH FROM ((now() AT TIME ZONE 'UTC') - m."startedAt")) / 60)::int AS count, 0::float8 AS sum
		FROM "VehicleMission" m JOIN "Vehicle" v ON v.id = m."vehicleId" LEFT JOIN "Employee" e ON e.id = m."driverId"
		WHERE m."endedAt" IS NULL AND m."startedAt" IS NOT NULL ORDER BY m."startedAt" LIMIT 20`); err != nil {
		return nil, fmt.Errorf("running: %w", err)
	}
	if err := s.db.Get(&out.Accounts, `SELECT
		(SELECT count(*) FROM "Expense" WHERE status = 'PENDING')::int AS "pendingCount",
		(SELECT COALESCE(sum(amount), 0) FROM "Expense" WHERE status = 'PENDING')::float8 AS "pendingSum",
		(SELECT COALESCE(sum(amount), 0) FROM "Expense" WHERE status = 'APPROVED' AND date_trunc('month', `+bg(`"createdAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad'))::float8 AS approved,
		(SELECT COALESCE(sum("amountCollected"), 0) FROM "Booking" WHERE status = 'COMPLETED' AND date_trunc('month', `+bg(`"completedAt"`)+`) = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad'))::float8 AS collected,
		(SELECT count(*) FROM "Booking" WHERE status = 'COMPLETED' AND "amountCollected" > 0 AND NOT COALESCE("amountVerified", false))::int AS unverified`); err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	return out, nil
}

// ═══ التقارير ═══

type CmdReportDay struct {
	Day        string  `db:"day" json:"day"`
	Created    int     `db:"created" json:"created"`
	Completed  int     `db:"completed" json:"completed"`
	Cancelled  int     `db:"cancelled" json:"cancelled"`
	Collected  float64 `db:"collected" json:"collected"`
	Expenses   float64 `db:"expenses" json:"expenses"`
	Customers  int     `db:"customers" json:"customers"`
	Complaints int     `db:"complaints" json:"complaints"`
	Resolved   int     `db:"resolved" json:"resolved"`
	Attendance int     `db:"attendance" json:"attendance"`
	Missions   int     `db:"missions" json:"missions"`
	Directives int     `db:"directives" json:"directives"`
}

type CmdReport struct {
	From   string         `json:"from"`
	To     string         `json:"to"`
	Totals CmdReportDay   `json:"totals"`
	Days   []CmdReportDay `json:"days"`
}

// Report يجمع مؤشرات النظام يوماً بيوم بين تاريخين (ضمناً)، حدّه سنة.
func (s *CmdCenterService) Report(fromS, toS string) (*CmdReport, error) {
	from, err := time.Parse("2006-01-02", fromS)
	if err != nil {
		return nil, PmUserErr("تاريخ البداية")
	}
	to, err := time.Parse("2006-01-02", toS)
	if err != nil {
		return nil, PmUserErr("تاريخ النهاية")
	}
	if to.Before(from) {
		return nil, PmUserErr("النهاية قبل البداية")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return nil, PmUserErr("المدة أطول من سنة")
	}
	out := &CmdReport{From: fromS, To: toS, Days: []CmdReportDay{}}
	if err := s.db.Select(&out.Days, `WITH d AS (SELECT generate_series($1::date, $2::date, interval '1 day')::date AS day)
		SELECT to_char(d.day, 'YYYY-MM-DD') AS day,
		(SELECT count(*) FROM "Booking" b WHERE `+bg(`b."createdAt"`)+`::date = d.day)::int AS created,
		(SELECT count(*) FROM "Booking" b WHERE b.status = 'COMPLETED' AND `+bg(`b."completedAt"`)+`::date = d.day)::int AS completed,
		(SELECT count(*) FROM "Booking" b WHERE b.status = 'CANCELLED' AND `+bg(`b."scheduledAt"`)+`::date = d.day)::int AS cancelled,
		(SELECT COALESCE(sum(b."amountCollected"), 0) FROM "Booking" b WHERE b.status = 'COMPLETED' AND `+bg(`b."completedAt"`)+`::date = d.day)::float8 AS collected,
		(SELECT COALESCE(sum(x.amount), 0) FROM "Expense" x WHERE x.status = 'APPROVED' AND `+bg(`x."createdAt"`)+`::date = d.day)::float8 AS expenses,
		(SELECT count(*) FROM "Customer" c WHERE `+bg(`c."createdAt"`)+`::date = d.day)::int AS customers,
		(SELECT count(*) FROM "Complaint" c WHERE `+bg(`c."createdAt"`)+`::date = d.day)::int AS complaints,
		(SELECT count(*) FROM "Complaint" c WHERE `+bg(`c."resolvedAt"`)+`::date = d.day)::int AS resolved,
		(SELECT count(DISTINCT a."employeeId") FROM "Attendance" a WHERE `+bg(`a."checkIn"`)+`::date = d.day)::int AS attendance,
		(SELECT count(*) FROM "Mission" m WHERE `+bg(`m."completedAt"`)+`::date = d.day)::int AS missions,
		(SELECT count(*) FROM "OrgDirective" o WHERE `+bgz(`o."issuedAt"`)+`::date = d.day)::int AS directives
		FROM d ORDER BY d.day`, from, to); err != nil {
		return nil, fmt.Errorf("report: %w", err)
	}
	t := &out.Totals
	t.Day = fromS + " → " + toS
	for _, d := range out.Days {
		t.Created += d.Created
		t.Completed += d.Completed
		t.Cancelled += d.Cancelled
		t.Collected += d.Collected
		t.Expenses += d.Expenses
		t.Customers += d.Customers
		t.Complaints += d.Complaints
		t.Resolved += d.Resolved
		t.Attendance += d.Attendance
		t.Missions += d.Missions
		t.Directives += d.Directives
	}
	return out, nil
}

// ═══ الأمان ═══

type CmdSession struct {
	Name     string    `db:"name" json:"name"`
	Role     string    `db:"role" json:"role"`
	LastSeen time.Time `db:"lastSeenAt" json:"lastSeenAt"`
}

type CmdLogin struct {
	At       time.Time `db:"at" json:"at"`
	Username string    `db:"username" json:"username"`
	Name     *string   `db:"name" json:"name"`
	Success  bool      `db:"success" json:"success"`
	IP       *string   `db:"ip" json:"ip"`
	Agent    *string   `db:"agent" json:"agent"`
}

type CmdSessions struct {
	Online    []CmdSession `json:"online"`
	Logins    []CmdLogin   `json:"logins"`
	Failed24  int          `json:"failed24"`
	Locked    int          `json:"locked"`
	Suspended int          `json:"suspended"`
}

func (s *CmdCenterService) Sessions() (*CmdSessions, error) {
	out := &CmdSessions{Online: []CmdSession{}, Logins: []CmdLogin{}}
	if err := s.db.Select(&out.Online, `SELECT e.name, e.role::text AS role, p."lastSeenAt" FROM "EmployeePresence" p JOIN "Employee" e ON e.id = p."employeeId"
		WHERE p."lastSeenAt" > now() - interval '15 minutes' ORDER BY p."lastSeenAt" DESC LIMIT 300`); err != nil {
		return nil, fmt.Errorf("online: %w", err)
	}
	if err := s.db.Select(&out.Logins, `SELECT (l."createdAt" AT TIME ZONE 'UTC') AS at, l.username, e.name, l.success, l."ipAddress" AS ip, left(l."userAgent", 140) AS agent
		FROM "LoginAudit" l LEFT JOIN "Employee" e ON e.id = l."employeeId" ORDER BY l."createdAt" DESC LIMIT 100`); err != nil {
		return nil, fmt.Errorf("logins: %w", err)
	}
	if err := s.db.QueryRow(`SELECT
		(SELECT count(*) FROM "LoginAudit" WHERE NOT success AND "createdAt" > (now() AT TIME ZONE 'UTC') - interval '24 hours'),
		(SELECT count(*) FROM "Employee" WHERE "lockedAt" IS NOT NULL AND status = 'ACTIVE'),
		(SELECT count(*) FROM "Employee" WHERE status = 'SUSPENDED')`).Scan(&out.Failed24, &out.Locked, &out.Suspended); err != nil {
		return nil, fmt.Errorf("security counts: %w", err)
	}
	return out, nil
}

type CmdAudit struct {
	At      time.Time `db:"at" json:"at"`
	Actor   *string   `db:"actor" json:"actor"`
	Kind    string    `db:"actorKind" json:"actorKind"`
	Action  string    `db:"action" json:"action"`
	Method  string    `db:"method" json:"method"`
	Pattern string    `db:"pattern" json:"pattern"`
	Outcome string    `db:"outcome" json:"outcome"`
	Status  int       `db:"status" json:"status"`
	IP      *string   `db:"ip" json:"ip"`
}

type CmdSecEvent struct {
	At     time.Time `db:"at" json:"at"`
	Name   *string   `db:"name" json:"name"`
	Kind   string    `db:"kind" json:"kind"`
	Detail *string   `db:"detail" json:"detail"`
	IP     *string   `db:"ip" json:"ip"`
}

type CmdAuditOut struct {
	Rows   []CmdAudit    `json:"rows"`
	Events []CmdSecEvent `json:"events"`
}

// Audit آخر الحركات الحساسة من سجل التدقيق. outcome فارغ = الكل، وإلا فلتر بالنتيجة.
// الحركات الخفية (stealth) ما تطلع هنا — هي لحساب المالك بس بشاشتها.
func (s *CmdCenterService) Audit(outcome string) (*CmdAuditOut, error) {
	out := &CmdAuditOut{Rows: []CmdAudit{}, Events: []CmdSecEvent{}}
	if err := s.db.Select(&out.Rows, `SELECT a.at, e.name AS actor, a."actorKind", a.action, a.method, a.pattern, a.outcome, a.status, a.ip
		FROM "AuditLog" a LEFT JOIN "Employee" e ON e.id = a."actorId"
		WHERE NOT a.stealth AND ($1 = '' OR a.outcome = $1) ORDER BY a.at DESC LIMIT 200`, strings.TrimSpace(outcome)); err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}
	if err := s.db.Select(&out.Events, `SELECT v."createdAt" AS at, v."employeeName" AS name, `+secKindAr("v.kind")+` AS kind, v.detail, v.ip
		FROM "SecurityEvent" v ORDER BY v."createdAt" DESC LIMIT 100`); err != nil {
		return nil, fmt.Errorf("security events: %w", err)
	}
	return out, nil
}

// ═══ الأوامر: خيارات النطاق (الإدارات والوحدات) ═══

type CmdScopeOption struct {
	DivisionID string  `db:"divisionId" json:"divisionId"`
	Division   string  `db:"division" json:"division"`
	UnitID     *string `db:"unitId" json:"unitId"`
	Unit       *string `db:"unit" json:"unit"`
}

func (s *CmdCenterService) ScopeOptions() ([]CmdScopeOption, error) {
	out := []CmdScopeOption{}
	err := s.db.Select(&out, `SELECT dv.id AS "divisionId", dv.name AS division, u.id AS "unitId", u.name AS unit
		FROM "OrgDivision" dv LEFT JOIN "OrgUnit" u ON u."divisionId" = dv.id ORDER BY dv.sort, dv.name, u.sort, u.name`)
	return out, err
}
