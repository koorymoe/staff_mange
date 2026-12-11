package repository

import (
	"errors"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/model"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ═══ تقييم ماتركس + تقييمات البشر ═══
// ⚠️ درجة تقييم بس — ما يلمس الفلوس ولا نقاط الانضباط ولا KpiEvaluation.

type MatrixScoreRepository struct{ db *sqlx.DB }

// DB للحسابات الي تقرا جداول ثانية ويه النقاط (الانضباط بالدوام).
func (r *MatrixScoreRepository) DB() *sqlx.DB { return r.db }

func NewMatrixScoreRepository(db *sqlx.DB) *MatrixScoreRepository {
	return &MatrixScoreRepository{db: db}
}

type MatrixScoreRow struct {
	ID          string     `db:"id" json:"id"`
	EmployeeID  string     `db:"employeeId" json:"employeeId"`
	Source      string     `db:"source" json:"source"`
	SourceID    string     `db:"sourceId" json:"sourceId"`
	SourceLabel *string    `db:"sourceLabel" json:"sourceLabel"`
	Rule        string     `db:"rule" json:"rule"`
	Points      int        `db:"points" json:"points"`
	MaxPoints   int        `db:"maxPoints" json:"maxPoints"`
	Reason      string     `db:"reason" json:"reason"`
	At          time.Time  `db:"at" json:"at"`
	CancelledAt *time.Time `db:"cancelledAt" json:"cancelledAt"`
	CancelNote  *string    `db:"cancelNote" json:"cancelNote"`
}

// Add نقطة وحدة — إذا انحسبت قبل (نفس الموظف/المصدر/القاعدة) ما تتكرر؛ بس
// إذا الحكم تغيّر (محطة «ما صارت» وصارت بعدين متأخرة) تتحدّث. الملغية ما تنلمس.
func (r *MatrixScoreRepository) Add(s MatrixScoreRow) (bool, error) {
	res, err := r.db.Exec(`
		INSERT INTO "MatrixScore" ("employeeId", source, "sourceId", "sourceLabel", rule, points, "maxPoints", reason, "at")
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9
		WHERE EXISTS (SELECT 1 FROM "Employee" e WHERE e.id = $1 AND e.role::text NOT IN ('ADMIN', 'OWNER'))
		ON CONFLICT ("employeeId", source, "sourceId", rule) DO UPDATE
		SET points = EXCLUDED.points, reason = EXCLUDED.reason, "at" = EXCLUDED."at"
		WHERE "MatrixScore"."cancelledAt" IS NULL AND "MatrixScore".points <> EXCLUDED.points`,
		s.EmployeeID, s.Source, s.SourceID, s.SourceLabel, s.Rule, s.Points, s.MaxPoints, s.Reason, s.At)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Scorable الموظفين الي ينقيّمون — الكل عدا المالك ومدير النظام.
type Scorable struct {
	ID               string    `db:"id" json:"id"`
	Name             string    `db:"name" json:"name"`
	Role             string    `db:"role" json:"role"`
	CreatedAt        time.Time `db:"createdAt" json:"-"`
	IsLeader         bool      `db:"isLeader" json:"isLeader"`
	IsServiceManager bool      `db:"isServiceManager" json:"isServiceManager"`
	IsCoordinator    bool      `db:"isCoordinator" json:"isCoordinator"`
	OffSystem        bool      `db:"offSystemWork" json:"offSystemWork"`
	AIOnly           bool      `db:"aiOnlyRating" json:"aiOnlyRating"`
	// (دازاي 11-19) «ما اتحدد بجدول دوام، أداوم براحتي» — ما ينحسب عليه غياب ولا أيام دوام
	Flexible bool `db:"flexibleHours" json:"-"`
	// (دازاي 11-16) تغيير الدور: الدور القبلي لحد RoleChangedAt — التقييم ينقسم حسب كل دور.
	RoleChangedAt *time.Time `db:"roleChangedAt" json:"-"`
	PrevRole      *string    `db:"prevRole" json:"-"`
	PrevIsLeader  *bool      `db:"prevIsLeader" json:"-"`
	Division      string     `db:"division" json:"division"`
}

func (r *MatrixScoreRepository) Scorables() ([]Scorable, error) {
	rows := []Scorable{}
	err := r.db.Select(&rows, `SELECT id, name, `+model.EffectiveRoleSQL(`"Employee".id`, `"Employee".role`)+` AS role, "createdAt", COALESCE("isLeader", false) AS "isLeader", COALESCE(division, 'ENGINEERING') AS division, "offSystemWork", "aiOnlyRating", COALESCE("flexibleHours", false) AS "flexibleHours", "roleChangedAt", "prevRole", "prevIsLeader",
		EXISTS (SELECT 1 FROM "ServiceManager" sm WHERE sm."employeeId" = "Employee".id) AS "isServiceManager",
		EXISTS (SELECT 1 FROM "EmployeePermission" ep JOIN "Permission" pm ON pm.id = ep."permissionId"
		        WHERE ep."employeeId" = "Employee".id AND pm.name = 'coordinator') AS "isCoordinator"
		FROM "Employee" WHERE status = 'ACTIVE' AND role::text NOT IN ('ADMIN', 'OWNER') ORDER BY name`)
	return rows, err
}

// DayFacts حضور يوم + الإجازات المعتمدة بيه.
// IsHoliday (المرحلة ٦ب — 12-11) اليوم عطلة رسمية سارية؟ (v2 ATTENDANCE.md ١.٥)
func (r *MatrixScoreRepository) IsHoliday(day time.Time) (bool, error) {
	var ok bool
	err := r.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "PublicHoliday" WHERE day = $1::date AND "stoppedAt" IS NULL)`, day.Format("2006-01-02"))
	return ok, err
}

func (r *MatrixScoreRepository) DayFacts(day time.Time) (present map[string]time.Time, onLeave map[string]bool, err error) {
	present, onLeave = map[string]time.Time{}, map[string]bool{}
	type att struct {
		EmployeeID string    `db:"employeeId"`
		CheckIn    time.Time `db:"checkIn"`
	}
	rows := []att{}
	if err = r.db.Select(&rows, `SELECT "employeeId", min("checkIn") AS "checkIn" FROM "Attendance"
		WHERE date::date = $1::date GROUP BY 1`, day.Format("2006-01-02")); err != nil {
		return
	}
	for _, a := range rows {
		present[a.EmployeeID] = a.CheckIn
	}
	ids := []string{}
	if err = r.db.Select(&ids, `SELECT DISTINCT "employeeId" FROM "LeaveRequest"
		WHERE status = 'APPROVED' AND $1::date BETWEEN "startDate" AND "endDate"`, day.Format("2006-01-02")); err != nil {
		return
	}
	for _, id := range ids {
		onLeave[id] = true
	}
	return
}

// TaskDue مهمة مضافة موعدها فات أو خلصت.
type TaskDue struct {
	ID           string     `db:"id"`
	Title        string     `db:"title"`
	AssignedToID string     `db:"assignedToId"`
	DueAt        time.Time  `db:"dueAt"`
	DoneAt       *time.Time `db:"doneAt"`
}

// TasksDue المهام الي موعدها بين from وto (ما ملغية).
func (r *MatrixScoreRepository) TasksDue(from, to time.Time) ([]TaskDue, error) {
	rows := []TaskDue{}
	err := r.db.Select(&rows, `SELECT id, title, "assignedToId", "dueAt", "doneAt" FROM "ExtraTask"
		WHERE "dueAt" >= $1 AND "dueAt" < $2 AND status <> 'CANCELLED'`, from, to)
	return rows, err
}

// ═══ تقييمات البشر ═══

type StaffRatingInput struct {
	RaterID   string
	RateeID   string
	Stage     string
	BookingID string
	Period    string
	Score     int
	Note      *string
}

// ErrAIOnlyRatee (دازاي 11-16) الموظف تقييمه من ماتركس بس — ماكو تقييم بشري إله.
var ErrAIOnlyRatee = errors.New("هذا الموظف لا يُقيَّم")

func (r *MatrixScoreRepository) SaveRating(in StaffRatingInput) error {
	var aiOnly bool
	if err := r.db.Get(&aiOnly, `SELECT EXISTS (SELECT 1 FROM "Employee" WHERE id = $1 AND "aiOnlyRating")`, in.RateeID); err != nil {
		return err
	}
	if aiOnly {
		return ErrAIOnlyRatee
	}
	_, err := r.db.Exec(`
		INSERT INTO "StaffRating" ("raterId", "rateeId", stage, "bookingId", period, score, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT ("raterId", "rateeId", stage, "bookingId", period)
		DO UPDATE SET score = EXCLUDED.score, note = EXCLUDED.note, "createdAt" = now()`,
		in.RaterID, in.RateeID, in.Stage, in.BookingID, in.Period, in.Score, in.Note)
	return err
}

// HumanRow تقييم بشري واحد (من StaffRating أو CrewRating).
type HumanRow struct {
	RateeID   string    `db:"rateeId" json:"-"`
	RaterName *string   `db:"raterName" json:"raterName"`
	Stage     string    `db:"stage" json:"stage"`
	Code      *string   `db:"code" json:"code"`
	Score     int       `db:"score" json:"score"`
	Note      *string   `db:"note" json:"note"`
	At        time.Time `db:"at" json:"at"`
}

const humanSQL = `
	SELECT * FROM (
		SELECT s."rateeId", e.name AS "raterName", s.stage, b.code, s.score, s.note, s."createdAt" AS "at"
		FROM "StaffRating" s JOIN "Employee" e ON e.id = s."raterId"
		LEFT JOIN "Booking" b ON b.id = NULLIF(s."bookingId", '')
		UNION ALL
		SELECT c."technicianId", e.name, 'LEADER_CREW', b.code, c.score, c.note, c."createdAt"
		FROM "CrewRating" c JOIN "Employee" e ON e.id = c."leaderId" JOIN "Booking" b ON b.id = c."bookingId"
		-- (دازاي 11-18) تقييم الليدر السيء (١–٢) ما ينحسب إلا بعد ما يأكده مدير الإدارة/نائبه
		WHERE c.score >= 3 OR c."reviewStatus" = 'CONFIRMED'
	) h`

func (r *MatrixScoreRepository) Human(from, to time.Time, employeeID string) ([]HumanRow, error) {
	rows := []HumanRow{}
	q := humanSQL + ` WHERE h."at" >= $1 AND h."at" < $2`
	args := []any{from, to}
	if employeeID != "" {
		q += ` AND h."rateeId" = $3`
		args = append(args, employeeID)
	}
	err := r.db.Select(&rows, q+` ORDER BY h."at" DESC`, args...)
	return rows, err
}

func (r *MatrixScoreRepository) Scores(from, to time.Time, employeeID string) ([]MatrixScoreRow, error) {
	rows := []MatrixScoreRow{}
	q := `SELECT id, "employeeId", source, "sourceId", "sourceLabel", rule, points, "maxPoints", reason, "at", "cancelledAt", "cancelNote"
		FROM "MatrixScore" WHERE "at" >= $1 AND "at" < $2`
	args := []any{from, to}
	if employeeID != "" {
		q += ` AND "employeeId" = $3`
		args = append(args, employeeID)
	}
	err := r.db.Select(&rows, q+` ORDER BY "at" DESC`, args...)
	return rows, err
}

// KeepOnlyStations يمسح نقاط الحجوزات الي ما عادت بالحساب الحالي: محطة صارت
// NA/تنتظر، أو انشالت (حجز مرحّل للتقني)، أو صاحبها تغيّر. keep = "حجز|قاعدة|موظف".
// الملغية يدوياً (cancelledAt) تبقى.
func (r *MatrixScoreRepository) KeepOnlyStations(bookingIDs, keep []string) error {
	if len(bookingIDs) == 0 {
		return nil
	}
	_, err := r.db.Exec(`DELETE FROM "MatrixScore" m WHERE m.source = 'BOOKING' AND m."cancelledAt" IS NULL
		AND m."sourceId" = ANY($1) AND NOT (m."sourceId" || '|' || m.rule || '|' || m."employeeId" = ANY($2))`,
		pq.Array(bookingIDs), pq.Array(keep))
	return err
}

// DropGoneBookings نقاط حجوزات انلغت أو تأرشفت أو انطلب حذفها — ما تنحسب على أحد.
func (r *MatrixScoreRepository) DropGoneBookings() error {
	_, err := r.db.Exec(`DELETE FROM "MatrixScore" m WHERE m.source = 'BOOKING' AND m."cancelledAt" IS NULL
		AND EXISTS (SELECT 1 FROM "Booking" b WHERE b.id = m."sourceId"
		            AND (b.status::text = 'CANCELLED' OR NOT (` + BookingCountableSQL("b") + `)))`)
	if err != nil {
		return err
	}
	// والمهام الملغية أو المحذوفة بعد ما انحسبت.
	_, err = r.db.Exec(`DELETE FROM "MatrixScore" m WHERE m.source = 'TASK' AND m."cancelledAt" IS NULL
		AND NOT EXISTS (SELECT 1 FROM "ExtraTask" t WHERE t.id = m."sourceId" AND t.status <> 'CANCELLED')`)
	return err
}

// SoleHolder الموظف الوحيد الفعّال بهالدور ("" إذا ماكو أو أكثر من واحد).
// المحطة الي ما اشتغل عليها أحد تنحسب على صاحب الدور إذا هو وحده المسؤول.
func (r *MatrixScoreRepository) SoleHolder(role, perm string) string {
	ids := []string{}
	errlog.Err(r.db.Select(&ids, `SELECT DISTINCT e.id FROM "Employee" e WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
		AND (e.role::text = $1 OR `+model.HasPermSQL(`e.id`, `= $2`)+`
		     OR e.id IN `+model.OrgRoleEmployeesSQL(`ARRAY[$1]::text[]`)+`) LIMIT 2`, role, perm))
	if len(ids) == 1 {
		return ids[0]
	}
	return ""
}

func (r *MatrixScoreRepository) Cancel(id, byID, note string) error {
	_, err := r.db.Exec(`UPDATE "MatrixScore" SET "cancelledAt" = now(), "cancelledById" = $2, "cancelNote" = $3
		WHERE id = $1 AND "cancelledAt" IS NULL`, id, byID, note)
	return err
}

// ═══ تقييمات تنتظر ═══

// PendingStaffRating حجز ينتظر تقييم من هالشخص بهالمحطة.
type PendingStaffRating struct {
	BookingID string `db:"bookingId" json:"bookingId"`
	Code      string `db:"code" json:"code"`
	RateeID   string `db:"rateeId" json:"rateeId"`
	RateeName string `db:"rateeName" json:"rateeName"`
	Role      string `db:"role" json:"role"` // LEADER | COORDINATOR
}

// PendingCoordLeader حجوزات رجعت منجزة بآخر ٧ أيام والإداري (الي ثبّتها) ما قيّم ليدرها.
func (r *MatrixScoreRepository) PendingCoordLeader(raterID string) ([]PendingStaffRating, error) {
	rows := []PendingStaffRating{}
	err := r.db.Select(&rows, `
		SELECT b.id AS "bookingId", b.code, l.id AS "rateeId", l.name AS "rateeName", 'LEADER' AS role
		FROM "Booking" b
		JOIN "Employee" l ON l.id = booking_leader_id(b.id)
		WHERE b.status::text IN ('COMPLETED', 'PARTIAL') AND l.role::text NOT IN ('ADMIN', 'OWNER')
		  -- (ع) 11-08: «رجعت منجزة» = completedAt مو updatedAt — أي تعديل على حجز قديم (أو تسوية
		  -- OLD) چان يرجّعه للشاشة «قيّمه». ونفس شرط واجب التقييم (rating_duty): بلا OLD.
		  AND b."completedAt" >= now() - interval '7 days' AND upper(b.code) NOT LIKE 'OLD%'
		  AND (b."confirmedByEmployeeId" = $1 OR b."createdById" = $1)
		  AND l.id <> $1 AND `+model.CoordRaterSQL("$1")+`
		  AND NOT EXISTS (SELECT 1 FROM "StaffRating" s WHERE s."raterId" = $1 AND s."bookingId" = b.id AND s.stage = 'COORD_LEADER')
		ORDER BY b."updatedAt" DESC LIMIT 20`, raterID)
	return rows, err
}

// BookingRateState الحجز خالص؟ والمقيّم هو مثبّته أو مسجّله؟
func (r *MatrixScoreRepository) BookingRateState(bookingID, raterID string) (done, handled bool, err error) {
	var x struct {
		Done    bool `db:"done"`
		Handled bool `db:"handled"`
	}
	err = r.db.Get(&x, `SELECT b.status::text IN ('COMPLETED', 'PARTIAL') AS done,
		(b."confirmedByEmployeeId" = $2 OR b."createdById" = $2) IS TRUE AS handled
		FROM "Booking" b WHERE b.id = $1`, bookingID, raterID)
	return x.Done, x.Handled, err
}

// BookingParties الليدر والإداري لحجز — للتقييم بالتدقيق واتصال الجودة.
func (r *MatrixScoreRepository) BookingParties(bookingID string) ([]PendingStaffRating, error) {
	rows := []PendingStaffRating{}
	err := r.db.Select(&rows, `
		SELECT b.id AS "bookingId", b.code, p.id AS "rateeId", p.name AS "rateeName", p.role
		FROM "Booking" b
		JOIN LATERAL (
			SELECT e.id, e.name, 'LEADER' AS role FROM "Employee" e
			WHERE e.id = booking_leader_id(b.id) AND e.role::text NOT IN ('ADMIN', 'OWNER')
			UNION
			SELECT e.id, e.name, 'COORDINATOR' FROM "Employee" e WHERE e.id = COALESCE(b."confirmedByEmployeeId", b."createdById") AND e.role::text NOT IN ('ADMIN', 'OWNER')
		) p ON true
		WHERE b.id = $1`, bookingID)
	return rows, err
}

// RatedOn التقييمات الي سواها هالشخص على حجز بمحطة.
func (r *MatrixScoreRepository) RatedOn(raterID, bookingID, stage string) (map[string]int, error) {
	type row struct {
		RateeID string `db:"rateeId"`
		Score   int    `db:"score"`
	}
	rows := []row{}
	err := r.db.Select(&rows, `SELECT "rateeId", score FROM "StaffRating" WHERE "raterId" = $1 AND "bookingId" = $2 AND stage = $3`,
		raterID, bookingID, stage)
	out := map[string]int{}
	for _, x := range rows {
		out[x.RateeID] = x.Score
	}
	return out, err
}

// StageRated تقييمات دورية لهالمقيّم بمحطة وفترة.
func (r *MatrixScoreRepository) StageRated(raterID, stage, period string) (map[string]int, error) {
	type row struct {
		RateeID string `db:"rateeId"`
		Score   int    `db:"score"`
	}
	rows := []row{}
	err := r.db.Select(&rows, `SELECT "rateeId", score FROM "StaffRating" WHERE "raterId" = $1 AND stage = $2 AND period = $3`,
		raterID, stage, period)
	out := map[string]int{}
	for _, x := range rows {
		out[x.RateeID] = x.Score
	}
	return out, err
}

// PendingAudit حجوزات خلصت بآخر ٧ أيام والمراقب بعد ما قيّم ليدرها وإداريها.
func (r *MatrixScoreRepository) PendingAudit(raterID string) ([]PendingStaffRating, error) {
	rows := []PendingStaffRating{}
	err := r.db.Select(&rows, `
		SELECT b.id AS "bookingId", b.code, p.id AS "rateeId", p.name AS "rateeName", p.role
		FROM "Booking" b
		JOIN LATERAL (
			SELECT e.id, e.name, 'LEADER' AS role FROM "Employee" e
			WHERE e.id = booking_leader_id(b.id) AND e.role::text NOT IN ('ADMIN', 'OWNER')
			UNION
			SELECT e.id, e.name, 'COORDINATOR' FROM "Employee" e WHERE e.id = COALESCE(b."confirmedByEmployeeId", b."createdById") AND e.role::text NOT IN ('ADMIN', 'OWNER')
		) p ON true
		WHERE b.status::text IN ('COMPLETED', 'PARTIAL')
		  AND b."completedAt" >= now() - interval '7 days' AND upper(b.code) NOT LIKE 'OLD%'
		  AND upper(b.code) NOT LIKE 'OLD%'
		  AND p.id <> $1
		  AND NOT EXISTS (SELECT 1 FROM "StaffRating" s WHERE s."raterId" = $1 AND s."bookingId" = b.id
		                  AND s.stage = 'AUDIT' AND s."rateeId" = p.id)
		ORDER BY b."updatedAt" DESC, p.role DESC LIMIT 60`, raterID)
	return rows, err
}

// ReliabilityFacts وقائع الاعتمادية بفترة: جلسات الحضور، الانصراف التلقائي، الشكاوى.
type ReliabilityFact struct {
	Sessions   int `db:"sessions"`
	Auto       int `db:"auto"`
	Complaints int `db:"complaints"`
	// قرار (ع) 10-08 — «مؤشرات أداء الموظف»: الإجازات، المشاكل ويا الزملاء،
	// العدّة (ضياع/تلف)، خصومات KPI. ومعلومات تنعرض بس (ما تدخل بالنسبة):
	// المهارات، إجازة السوق.
	LeaveDays  int  `db:"leaveDays"`
	Issues     int  `db:"issues"`
	ToolLosses int  `db:"toolLosses"`
	KpiHits    int  `db:"kpiHits"`
	Skills     int  `db:"skills"`
	HasLicense bool `db:"hasLicense"`
}

// employeeID فاضي = الكل؛ غير فاضي = هالموظف بس (بطاقة «تقييمي» ما تحسب الشركة كلها — 11-12 البطء).
func (r *MatrixScoreRepository) ReliabilityFacts(from, to time.Time, employeeID string) (map[string]ReliabilityFact, error) {
	type row struct {
		ID string `db:"id"`
		ReliabilityFact
	}
	rows := []row{}
	err := r.db.Select(&rows, `SELECT e.id,
		(SELECT count(*) FROM "Attendance" a WHERE a."employeeId" = e.id AND a."checkIn" >= ($1::timestamptz AT TIME ZONE 'UTC') AND a."checkIn" < ($2::timestamptz AT TIME ZONE 'UTC') AND a."checkOut" IS NOT NULL)::int AS sessions,
		(SELECT count(*) FROM "AttendanceAuto" au JOIN "Attendance" a ON a.id = au."attendanceId"
		  WHERE au."employeeId" = e.id AND a."checkIn" >= ($1::timestamptz AT TIME ZONE 'UTC') AND a."checkIn" < ($2::timestamptz AT TIME ZONE 'UTC')
		    AND NOT EXISTS (SELECT 1 FROM "AttendanceClaim" c WHERE c."attendanceId" = a.id AND c.status IN ('OK','APPROVED') AND c.kind = 'WORKED'))::int AS auto,
		(SELECT count(*) FROM "Complaint" c WHERE c."relatedEmployeeId" = e.id AND c."createdAt" >= ($1::timestamptz AT TIME ZONE 'UTC') AND c."createdAt" < ($2::timestamptz AT TIME ZONE 'UTC'))::int AS complaints,
		(SELECT COALESCE(sum(GREATEST(0, LEAST(l."endDate", ($2::timestamptz AT TIME ZONE 'Asia/Baghdad')::date - 1) - GREATEST(l."startDate", ($1::timestamptz AT TIME ZONE 'Asia/Baghdad')::date) + 1)), 0)
		   FROM "LeaveRequest" l WHERE l."employeeId" = e.id AND l.status::text = 'APPROVED')::int AS "leaveDays",
		(SELECT count(*) FROM "WorkplaceIssue" wi WHERE wi."faultDecided" AND wi."faultEmployeeId" = e.id
		   AND wi."createdAt" >= $1::timestamptz AND wi."createdAt" < $2::timestamptz)::int AS issues,
		(SELECT count(*) FROM "PersonalToolEvent" pe WHERE pe."employeeId" = e.id AND pe."toStatus" IN ('LOST','DAMAGED')
		   AND pe."createdAt" >= ($1::timestamptz AT TIME ZONE 'UTC') AND pe."createdAt" < ($2::timestamptz AT TIME ZONE 'UTC'))::int AS "toolLosses",
		(SELECT count(*) FROM "KpiEvaluation" k WHERE k."employeeId" = e.id AND k.points < 0
		   AND k."createdAt" >= ($1::timestamptz AT TIME ZONE 'UTC') AND k."createdAt" < ($2::timestamptz AT TIME ZONE 'UTC'))::int AS "kpiHits",
		(SELECT count(*) FROM "EmployeeSkill" es WHERE es."employeeId" = e.id AND es."canPerform")::int AS skills,
		e."hasDrivingLicense" AS "hasLicense"
		FROM "Employee" e WHERE e.status = 'ACTIVE' AND ($3 = '' OR e.id = $3)`, from, to, employeeID)
	out := map[string]ReliabilityFact{}
	for _, x := range rows {
		out[x.ID] = x.ReliabilityFact
	}
	return out, err
}

// StageLogFact بيانات بند «الالتزام بتسجيل المراحل» لحجز (ع) 10-15.
type StageLogFact struct {
	BookingID       string     `db:"id"`
	DriverID        *string    `db:"driverId"`
	DepartedAt      *time.Time `db:"departedAt"`
	ArrivedAt       *time.Time `db:"arrivedAt"`
	StartedAt       *time.Time `db:"startedAt"`
	CompletedAt     *time.Time `db:"completedAt"`
	AutoArrivedAt   *time.Time `db:"autoArrivedAt"`
	AutoCompletedAt *time.Time `db:"autoCompletedAt"`
	Batch           int        `db:"batch"`
	Far             int        `db:"far"`
	AutoArrive      bool       `db:"autoArrive"`
}

// StageLogFacts الحجوزات المكتملة الي انطلقت بالنظام الجديد (بيها انطلاق) —
// السائق = منو ضغط «انطلاق»، وإلا التيم ليدر.
func (r *MatrixScoreRepository) StageLogFacts(ids []string) ([]StageLogFact, error) {
	rows := []StageLogFact{}
	if len(ids) == 0 {
		return rows, nil
	}
	err := r.db.Select(&rows, `SELECT b.id,
		COALESCE((SELECT p."employeeId" FROM "BookingStageProof" p WHERE p."bookingId" = b.id AND p.stage = 'DEPARTED' AND p."employeeId" IS NOT NULL ORDER BY p."pressedAt" LIMIT 1), b."projectSupervisorId") AS "driverId",
		b."departedAt", b."arrivedAt", b."startedAt", b."completedAt", b."autoArrivedAt", b."autoCompletedAt",
		(SELECT count(*) FROM "BookingStageProof" p WHERE p."bookingId" = b.id AND p.verdict = 'BATCH')::int AS batch,
		(SELECT count(*) FROM "BookingStageProof" p WHERE p."bookingId" = b.id AND p.verdict = 'FAR')::int AS far,
		EXISTS (SELECT 1 FROM "BookingStageProof" p WHERE p."bookingId" = b.id AND p.verdict = 'AUTO') AS "autoArrive"
		FROM "Booking" b WHERE b.id = ANY($1) AND b.status::text = 'COMPLETED' AND b."departedAt" IS NOT NULL`, pq.Array(ids))
	return rows, err
}

// NegligenceRow سجل إهمال (٩.٢).
type NegligenceRow struct {
	ID            string     `db:"id"`
	EmployeeID    string     `db:"employeeId"`
	Day           string     `db:"day"`
	Detail        string     `db:"detail"`
	CompensatedAt *time.Time `db:"compensatedAt"`
	CreatedAt     time.Time  `db:"createdAt"`
}

func (r *MatrixScoreRepository) Negligence(since time.Time) ([]NegligenceRow, error) {
	rows := []NegligenceRow{}
	err := r.db.Select(&rows, `SELECT id, "employeeId", to_char(day, 'YYYY-MM-DD') AS day, detail, "compensatedAt", "createdAt"
		FROM "EmployeeNegligence" WHERE kind = 'MISSED_RATINGS' AND "voidedAt" IS NULL AND "createdAt" >= $1`, since)
	return rows, err
}

type ReportMatchRow struct {
	ID         string    `db:"id"`
	EmployeeID string    `db:"employeeId"`
	Day        string    `db:"day"`
	Status     string    `db:"status"`
	Note       string    `db:"note"`
	Verdict    *string   `db:"reviewVerdict"`
	CreatedAt  time.Time `db:"createdAt"`
}

// ReportMatches نتائج مطابقة تقارير الإنجاز (٩.٤) — بلا الأدمن والمالك.
func (r *MatrixScoreRepository) ReportMatches(since time.Time) ([]ReportMatchRow, error) {
	rows := []ReportMatchRow{}
	err := r.db.Select(&rows, `SELECT m.id, m."employeeId", to_char(m.day, 'YYYY-MM-DD') AS day, m.status, m.note, m."reviewVerdict", m."createdAt"
		FROM "DailyReportMatch" m JOIN "Employee" e ON e.id = m."employeeId"
		WHERE m."createdAt" >= $1 AND e.role::text NOT IN ('ADMIN','OWNER')`, since)
	return rows, err
}

// DailyReportsOn تقارير الإنجاز ليوم: موظف ← متأخر؟ + يوم تشغيل الإلزام (٩.١).
func (r *MatrixScoreRepository) DailyReportsOn(day time.Time) (map[string]bool, string, error) {
	rows := []struct {
		ID   string `db:"employeeId"`
		Late bool   `db:"late"`
	}{}
	if err := r.db.Select(&rows, `SELECT "employeeId", late FROM "DailyWorkReport" WHERE day = $1::date`, day.Format("2006-01-02")); err != nil {
		return nil, "", err
	}
	out := map[string]bool{}
	for _, x := range rows {
		out[x.ID] = x.Late
	}
	var since string
	errlog.Err(r.db.Get(&since, `SELECT value FROM "OrgGovernorState" WHERE key = 'daily_report_since'`))
	return out, since, nil
}

// DesignSectionRow قسم تصميم موكّل لمصمم بموعد.
type DesignSectionRow struct {
	ID          string     `db:"id"`
	AssigneeID  string     `db:"assigneeId"`
	Discipline  string     `db:"discipline"`
	SetTitle    string     `db:"setTitle"`
	Status      string     `db:"status"`
	DueEnd      time.Time  `db:"dueEnd"`
	SubmittedAt *time.Time `db:"submittedAt"`
}

// DesignSectionsDue (ل) 11-12: أقسام التصاميم الي موعدها بالفترة (أو تسلّمت بيها) — للتقييم.
func (r *MatrixScoreRepository) DesignSectionsDue(from, to time.Time) ([]DesignSectionRow, error) {
	rows := []DesignSectionRow{}
	err := r.db.Select(&rows, `
		SELECT s.id, s."assigneeId", s.discipline, COALESCE(d.title, '') AS "setTitle", s.status,
		       ((s."dueDate" + 1)::timestamp AT TIME ZONE 'Asia/Baghdad') AS "dueEnd", s."submittedAt"
		  FROM "DesignSection" s JOIN "DesignSet" d ON d.id = s."setId"
		 WHERE s."assigneeId" IS NOT NULL AND s."dueDate" IS NOT NULL AND d."archivedAt" IS NULL
		   AND ((s."dueDate" + 1)::timestamp AT TIME ZONE 'Asia/Baghdad') BETWEEN $1::timestamptz AND $2::timestamptz + interval '30 days'`, from, to)
	return rows, err
}

// ═══ الوقت القياسي لكل خدمة (دازاي 11-18 — تقييم الليدر) ═══

// jobMinutesSQL مدة الشغل لكل حجز خلص: من بدء العمل (أو الوصول) لحد الإنجاز، بالدقايق.
const jobMinutesSQL = `
	SELECT b.id AS "bookingId", b."serviceId", booking_leader_id(b.id) AS "leaderId", b."completedAt",
	       EXTRACT(EPOCH FROM (b."completedAt" - COALESCE(m."workStartedAt", b."startedAt", m."arrivedAt", b."arrivedAt"))) / 60 AS minutes
	FROM "Booking" b
	LEFT JOIN LATERAL (SELECT "workStartedAt", "arrivedAt" FROM "Mission" WHERE "bookingId" = b.id ORDER BY "assignedAt" DESC LIMIT 1) m ON true
	WHERE b.status::text IN ('COMPLETED', 'PARTIAL') AND b."completedAt" IS NOT NULL
	  AND COALESCE(m."workStartedAt", b."startedAt", m."arrivedAt", b."arrivedAt") IS NOT NULL`

// serviceMinutesSQL نفس المدة بلا الليدر — لحساب الوقت القياسي (booking_leader_id ثقيلة على ٩٠ يوم).
const serviceMinutesSQL = `
	SELECT b."serviceId",
	       EXTRACT(EPOCH FROM (b."completedAt" - COALESCE(m."workStartedAt", b."startedAt", m."arrivedAt", b."arrivedAt"))) / 60 AS minutes
	FROM "Booking" b
	LEFT JOIN LATERAL (SELECT "workStartedAt", "arrivedAt" FROM "Mission" WHERE "bookingId" = b.id ORDER BY "assignedAt" DESC LIMIT 1) m ON true
	WHERE b.status::text IN ('COMPLETED', 'PARTIAL') AND b."completedAt" > now() - interval '90 days'
	  AND COALESCE(m."workStartedAt", b."startedAt", m."arrivedAt", b."arrivedAt") IS NOT NULL`

// (11-19 «الصفحة تضل تحمل») الوقت القياسي ينحسب مرة كل ١٥ دقيقة مو لكل موظف.
var expectedCache struct {
	sync.Mutex
	at  time.Time
	val map[string]float64
}

type LeaderJob struct {
	BookingID   string    `db:"bookingId"`
	ServiceID   *string   `db:"serviceId"`
	LeaderID    *string   `db:"leaderId"`
	CompletedAt time.Time `db:"completedAt"`
	Minutes     float64   `db:"minutes"`
}

// LeaderJobs الحجوزات الي خلصت بالفترة ومدة شغلها، لكل ليدر.
func (r *MatrixScoreRepository) LeaderJobs(from, to time.Time, employeeID string) ([]LeaderJob, error) {
	out := []LeaderJob{}
	// (دازاي 11-29) «الموظف يشوف روحه جيد ويطلع يمه سيء»: الفلتر المسبق (كادر/مهمة) چان يطيّح حجوزات
	// الليدر الي انحسب ليدرها من طريق ثاني (مشرف المشروع، طلعة جديدة) — فبند «الوقت» يختفي من «تقييمي»
	// ويطلع أعلى من لوحة الزملاء. هسه نفس تعريف الليدر الموحّد (booking_leader_id) للوحة وللموظف.
	err := r.db.Select(&out, `SELECT * FROM (`+jobMinutesSQL+` AND b."completedAt" >= $1 AND b."completedAt" < $2) j
		WHERE j."leaderId" IS NOT NULL AND j.minutes > 0 AND ($3 = '' OR j."leaderId" = $3)`, from, to, employeeID)
	return out, err
}

type ServiceStandard struct {
	ServiceID string   `db:"serviceId" json:"serviceId"`
	Name      string   `db:"name" json:"name"`
	Learned   *float64 `db:"learned" json:"learned"` // وسيط آخر ٩٠ يوم (٥ عيّنات أو أكثر)
	Samples   int      `db:"samples" json:"samples"`
	Override  *int     `db:"override" json:"override"` // تعديل المالك/المدير
}

// ServiceStandards كل خدمة فعّالة: الوقت المتعلَّم من الشغل والتعديل اليدوي.
func (r *MatrixScoreRepository) ServiceStandards() ([]ServiceStandard, error) {
	out := []ServiceStandard{}
	err := r.db.Select(&out, `
		WITH j AS (SELECT * FROM (`+serviceMinutesSQL+`) x WHERE x.minutes BETWEEN 5 AND 1440)
		SELECT s.id AS "serviceId", s.name,
		       CASE WHEN count(j.*) >= 5 THEN round(percentile_cont(0.5) WITHIN GROUP (ORDER BY j.minutes)::numeric)::float8 END AS learned,
		       count(j.*)::int AS samples, st.minutes AS override
		FROM "Service" s
		LEFT JOIN j ON j."serviceId" = s.id
		LEFT JOIN "ServiceStandardTime" st ON st."serviceId" = s.id
		GROUP BY s.id, s.name, st.minutes
		ORDER BY count(j.*) DESC, s.name`)
	return out, err
}

// ExpectedMinutes الوقت المعتمد لكل خدمة: التعديل اليدوي، وإلا المتعلَّم.
func (r *MatrixScoreRepository) ExpectedMinutes() (map[string]float64, error) {
	expectedCache.Lock()
	defer expectedCache.Unlock()
	if expectedCache.val != nil && time.Since(expectedCache.at) < 15*time.Minute {
		return expectedCache.val, nil
	}
	rows, err := r.ServiceStandards()
	out := map[string]float64{}
	for _, x := range rows {
		switch {
		case x.Override != nil:
			out[x.ServiceID] = float64(*x.Override)
		case x.Learned != nil:
			out[x.ServiceID] = *x.Learned
		}
	}
	if err == nil {
		expectedCache.val, expectedCache.at = out, time.Now()
	}
	return out, err
}

// SetServiceStandard يحط تعديل يدوي (minutes nil = يرجع للمتعلَّم).
func (r *MatrixScoreRepository) SetServiceStandard(serviceID string, minutes *int, by string) error {
	expectedCache.Lock()
	expectedCache.val = nil
	expectedCache.Unlock()
	if minutes == nil {
		_, err := r.db.Exec(`DELETE FROM "ServiceStandardTime" WHERE "serviceId" = $1`, serviceID)
		return err
	}
	_, err := r.db.Exec(`INSERT INTO "ServiceStandardTime" ("serviceId", minutes, "setById") VALUES ($1, $2, $3)
		ON CONFLICT ("serviceId") DO UPDATE SET minutes = EXCLUDED.minutes, "setById" = EXCLUDED."setById", "setAt" = now()`, serviceID, *minutes, by)
	return err
}

// ═══ المنسّق بالنظامين (دازاي 11-19) ═══
// CoordFact: موقعه بالهيكل (مدير/نائب إدارة)، درجة خطته للشهر، والتأجيلات بالحجوزات الي ثبّتها.
type CoordFact struct {
	EmployeeID string   `db:"employeeId"`
	Position   *string  `db:"position"` // DIRECTOR | DEPUTY | nil
	Plan       *float64 `db:"plan"`     // المدير: خطة إدارته كلها؛ النائب: بنوده هو
	PlanItems  int      `db:"planItems"`
	Confirmed  int      `db:"confirmed"`
	Postpones  int      `db:"postpones"`
	// (11-19) البيّاع: حجوزاته الي سجّلها بالفترة — كم انجزت وكم انلغت
	Completed int `db:"completed"`
	Cancelled int `db:"cancelled"`
	// (دازاي 11-21) «في حال تحول الحجز الى مشروع ينحسب الهم مسجلين مشروع»
	Projects int `db:"projects"`
}

// CoordFacts لكل موظف (أو واحد): planItemScore نفس معادلة تصنيف المدراء (org_director_ranking).
func (r *MatrixScoreRepository) CoordFacts(from, to time.Time, period, planItemScore, employeeID string) (map[string]CoordFact, error) {
	rows := []CoordFact{}
	err := r.db.Select(&rows, `
		WITH pos AS (
			SELECT DISTINCT ON (a."employeeId") a."employeeId", a.position, a."divisionId"
			FROM "OrgAssignment" a WHERE a."endedAt" IS NULL AND a."unitId" IS NULL AND a.position IN ('DIRECTOR','DEPUTY')
			ORDER BY a."employeeId", (a.position = 'DIRECTOR') DESC
		)
		SELECT e.id AS "employeeId", pos.position,
		  (SELECT avg(`+planItemScore+`)::float8 FROM "OrgPlanItem" i JOIN "OrgPlan" p ON p.id = i."planId"
		    WHERE p.period = $3 AND ((pos.position = 'DIRECTOR' AND p."divisionId" = pos."divisionId") OR (pos.position = 'DEPUTY' AND i."ownerId" = e.id))) AS plan,
		  (SELECT count(*) FROM "OrgPlanItem" i JOIN "OrgPlan" p ON p.id = i."planId"
		    WHERE p.period = $3 AND ((pos.position = 'DIRECTOR' AND p."divisionId" = pos."divisionId") OR (pos.position = 'DEPUTY' AND i."ownerId" = e.id)))::int AS "planItems",
		  (SELECT count(*) FROM "Booking" b WHERE b."confirmedByEmployeeId" = e.id AND b."scheduledAt" >= $1 AND b."scheduledAt" < $2)::int AS confirmed,
		  (SELECT COALESCE(sum(b."postponeCount"), 0) FROM "Booking" b WHERE b."confirmedByEmployeeId" = e.id AND b."scheduledAt" >= $1 AND b."scheduledAt" < $2)::int AS postpones,
		  (SELECT count(*) FROM "Booking" b WHERE b."createdById" = e.id AND b."createdAt" >= $1 AND b."createdAt" < $2 AND b.status::text IN ('COMPLETED','PARTIAL')
		     AND NOT EXISTS (SELECT 1 FROM "Project" pj WHERE pj."bookingId" = b.id))::int AS completed,
		  (SELECT count(*) FROM "Booking" b WHERE b."createdById" = e.id AND b."createdAt" >= $1 AND b."createdAt" < $2 AND b.status::text = 'CANCELLED'
		     AND NOT EXISTS (SELECT 1 FROM "Project" pj WHERE pj."bookingId" = b.id))::int AS cancelled,
		  -- (11-21) المشروع الي طلع من حجزه، أو سجّله هو مباشرة — ينحسب إله «تم» (حتى لو الحجز انلغى لأنه صار مشروع)
		  (SELECT count(DISTINCT pj.id) FROM "Project" pj LEFT JOIN "Booking" b ON b.id = pj."bookingId"
		     WHERE pj."createdAt" >= $1 AND pj."createdAt" < $2 AND pj.stage <> '❌ مرفوض'
		       AND (b."createdById" = e.id OR (pj."bookingId" IS NULL AND pj."createdByEmployeeId" = e.id)))::int AS projects
		FROM "Employee" e LEFT JOIN pos ON pos."employeeId" = e.id
		WHERE e.status = 'ACTIVE' AND ($4 = '' OR e.id = $4)`, from, to, period, employeeID)
	out := map[string]CoordFact{}
	for _, x := range rows {
		out[x.EmployeeID] = x
	}
	return out, err
}
