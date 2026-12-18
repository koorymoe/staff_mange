package repository

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

// ═══ 📸 تنبيهات ماتركس للميدان (ع 12-16) — شوف model/site_alert.go ═══

type SiteAlertRepository struct{ db *sqlx.DB }

func NewSiteAlertRepository(db *sqlx.DB) *SiteAlertRepository { return &SiteAlertRepository{db: db} }

// OnSiteCandidate حجز الكادر مالته وصل لموقعه (أو بدأ الشغل) اليوم وما انبعث عليه تنبيه اليوم.
type OnSiteCandidate struct {
	ID       string    `db:"id"`
	Code     string    `db:"code"`
	Customer *string   `db:"customer"`
	SignalAt time.Time `db:"signalAt"`
	LeaderID *string   `db:"leaderId"`
	Crew     *string   `db:"crew"`
	model.SiteService
}

// siteServiceSQL تفاصيل خدمة الحجز (الاسم المستعار b) — model.SiteService.Label تركّبها (ع 12-18):
// «اريد اعرف الخدمه الي طالعين يشتغلوها كامرات شبكات طاقه شمسيه». الخدمة الرئيسية أول، وبعدها باقي
// خدمات الحجز؛ وخدمات الزبون المعروفة لحجز الصيانة الي ما بيه خدمة.
const siteServiceSQL = `
	(SELECT string_agg(s.name, '، ' ORDER BY COALESCE(s.id = b."serviceId", false) DESC, s.name) FROM "Service" s
	  WHERE s.id = b."serviceId" OR s.id IN (SELECT x."serviceId" FROM "BookingService" x WHERE x."bookingId" = b.id)) AS "svcNames",
	(SELECT string_agg(ct.service, '، ' ORDER BY ct.service) FROM "CustomerServiceTag" ct WHERE ct."customerId" = b."customerId") AS "svcCustomer",
	b."bookingType"::text AS "bookingType", b."deviceCount",
	(SELECT ss.capacity FROM "SolarSystem" ss WHERE ss.id = b."solarSystemId") AS "solarCapacity"`

// onSiteSignalsSQL كل إشارات «الكادر بالموقع» من كل الطرق الي يوصل بيها النظام:
//   - «وصلنا» (arrivedAt) و«بدأنا» (startedAt) على الحجز — أول يوم.
//   - دليل المرحلة (BookingStageProof: ARRIVED/STARTED) — كل ضغطة بوقتها، فتغطي اليوم الثاني والثالث
//     من المشروع الطويل (arrivedAt يبقى على أول يوم)، والوصول التلقائي من الـGPS (verdict = AUTO).
//   - المهمة الميدانية (Mission: ARRIVED/WORK_STARTED).
//
// ⚠️ مو «انطلقنا»: الطلب «هوه بالموقع اطلب منهم صور» — بالطريق ماكو شي يتصوّر.
const onSiteSignalsSQL = `
	SELECT id AS bid, "arrivedAt" AS at FROM "Booking" WHERE "arrivedAt" > now() - interval '30 hours'
	UNION ALL SELECT id, "startedAt" FROM "Booking" WHERE "startedAt" > now() - interval '30 hours'
	UNION ALL SELECT "bookingId", "pressedAt" FROM "BookingStageProof"
		WHERE stage IN ('ARRIVED', 'STARTED') AND "pressedAt" > now() - interval '30 hours'
	UNION ALL SELECT "bookingId", COALESCE("arrivedAt", "workStartedAt") FROM "Mission"
		WHERE stage::text IN ('ARRIVED', 'WORK_STARTED') AND COALESCE("arrivedAt", "workStartedAt") > now() - interval '30 hours'`

// OnSiteCandidates الحجوزات الي كادرها بالموقع هسه وما انبعث عليها تنبيه اليوم.
//
// الحجز لازم يكون شغّال: مو منجز ولا ملغي ولا مؤرشف ولا متوقف، والشغل عند الزبون (الورشة
// ماكو «موقع» يطلب منه صور). والإنجاز الجزئي: الإشارة لازم تكون بعد آخر «خلصنا جزء» — يعني
// طلعة جديدة مو بقايا الطلعة الي خلصت.
func (r *SiteAlertRepository) OnSiteCandidates() ([]OnSiteCandidate, error) {
	out := []OnSiteCandidate{}
	err := r.db.Select(&out, `
		WITH sig AS (`+onSiteSignalsSQL+`),
		today AS (SELECT bid, min(at) AS first, max(at) AS last FROM sig
			WHERE at IS NOT NULL AND baghdad_date(at) = baghdad_today() GROUP BY bid)
		SELECT b.id, b.code::text AS code, COALESCE(c.name, b."internalEmployeeName") AS customer,
		       t.first AS "signalAt", booking_leader_id(b.id) AS "leaderId",
		       (SELECT string_agg(e.name, '، ' ORDER BY e."isLeader" DESC, e.name) FROM "Employee" e
		         WHERE e.id IN (SELECT booking_crew_ids(b.id))) AS crew,`+siteServiceSQL+`
		FROM today t
		JOIN "Booking" b ON b.id = t.bid
		LEFT JOIN "Customer" c ON c.id = b."customerId"
		WHERE b."archivedAt" IS NULL AND b.status::text NOT IN ('COMPLETED', 'CANCELLED')
		  AND b."workStoppedAt" IS NULL AND b."workLocation" = 'ON_SITE'
		  AND t.last > COALESCE(b."lastPartialAt", '-infinity'::timestamp)
		  AND NOT EXISTS (SELECT 1 FROM "SiteAlert" a WHERE a."bookingId" = b.id AND a.kind = 'ON_SITE' AND a.day = baghdad_today())
		ORDER BY t.first`)
	return out, err
}

// BigCandidate حجز جديد (آخر يومين) ما انفرز بعد.
type BigCandidate struct {
	ID          string     `db:"id"`
	Code        string     `db:"code"`
	Customer    string     `db:"customer"`
	CreatedAt   time.Time  `db:"createdAt"`
	ScheduledAt *time.Time `db:"scheduledAt"`
}

// BigCandidates الحجوزات الجديدة الي ما انبعث عليها تنبيه «جهة كبيرة». الفرز نفسه بـGo
// (model.MatchBigClient) — الكلمات تتغيّر من الشاشة، والتوحيد العربي أوضح هناك.
func (r *SiteAlertRepository) BigCandidates() ([]BigCandidate, error) {
	out := []BigCandidate{}
	err := r.db.Select(&out, `
		SELECT b.id, b.code::text AS code, c.name AS customer, b."createdAt", b."scheduledAt"
		FROM "Booking" b JOIN "Customer" c ON c.id = b."customerId"
		WHERE b."archivedAt" IS NULL AND b.status::text <> 'CANCELLED'
		  AND b."createdAt" > now() - interval '48 hours'
		  AND NOT EXISTS (SELECT 1 FROM "SiteAlert" a WHERE a."bookingId" = b.id AND a.kind = 'BIG_CLIENT')
		ORDER BY b."createdAt"`)
	return out, err
}

// Insert يسجّل التنبيه — مرة وحدة للحجز بكل يوم (الفهرس الفريد). يرجّع false إذا انسجّل قبل
// (سيرفرين بنفس اللحظة، أو دورة سبقت) — وقتها ما ننبّه مرة ثانية.
func (r *SiteAlertRepository) Insert(bookingID, kind string, signalAt *time.Time, crew, leaderID, keyword *string) (string, bool, error) {
	var id string
	err := r.db.Get(&id, `
		INSERT INTO "SiteAlert" ("bookingId", kind, day, "signalAt", crew, "leaderId", keyword)
		VALUES ($1, $2, baghdad_today(), $3, $4, $5, $6)
		ON CONFLICT ("bookingId", kind, day) DO NOTHING
		RETURNING id`, bookingID, kind, signalAt, crew, leaderID, keyword)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return id, true, nil
}

// NotifyHolders ينبّه كل موظف نشط عنده الصلاحية — إلا كادر الحجز نفسه (ما ينطلب منه يصوّر نفسه).
func (r *SiteAlertRepository) NotifyHolders(bookingID, notifType, message string) (int64, error) {
	res, err := r.db.Exec(`
		INSERT INTO "Notification" (id, "employeeId", type, message)
		SELECT gen_random_uuid()::text, e.id, $2, $3
		FROM "Employee" e
		WHERE e.status = 'ACTIVE' AND `+model.HasPermSQL(`e.id`, `= $4`)+`
		  AND e.id NOT IN (SELECT x FROM booking_crew_ids($1) x WHERE x IS NOT NULL)`,
		bookingID, notifType, model.Rebrand(message), model.PermSitePhotoAlerts)
	if err != nil {
		return 0, logFail("SiteAlertHolders", bookingID, notifType, err)
	}
	return res.RowsAffected()
}

const siteAlertSelect = `
	SELECT a.id, a."bookingId", a.kind, to_char(a.day, 'YYYY-MM-DD') AS day, a."signalAt", a.crew, a."leaderId",
	       a.keyword, a."createdAt", a."handledAt", h.name AS "handledByName", a."handledNote",
	       b.code::text AS code, COALESCE(c.name, b."internalEmployeeName") AS customer, b.address, b."scheduledAt",
	       b.status::text AS status, l.name AS "leaderName", l.phone AS "leaderPhone",
	       (SELECT count(*) FROM "WorkPhoto" w WHERE w."bookingId" = a."bookingId" AND baghdad_date(w."createdAt") = a.day)::int AS "photosToday",
	       (SELECT count(*) FROM "WorkPhoto" w WHERE w."bookingId" = a."bookingId")::int AS "photosTotal",
	       (SELECT max(w."createdAt") FROM "WorkPhoto" w WHERE w."bookingId" = a."bookingId") AS "lastPhotoAt",` + siteServiceSQL + `
	FROM "SiteAlert" a
	JOIN "Booking" b ON b.id = a."bookingId"
	LEFT JOIN "Customer" c ON c.id = b."customerId"
	LEFT JOIN "Employee" l ON l.id = a."leaderId"
	LEFT JOIN "Employee" h ON h.id = a."handledById"`

// ListDay تنبيهات يوم (الافتراضي اليوم): الي ما انعالج أول، وبعدين الأحدث.
func (r *SiteAlertRepository) ListDay(day string) ([]model.SiteAlert, error) {
	out := []model.SiteAlert{}
	if err := r.db.Select(&out, siteAlertSelect+`
		WHERE a.day = $1::date
		ORDER BY a."handledAt" IS NOT NULL, a."createdAt" DESC`, day); err != nil {
		return nil, err
	}
	return out, r.fill(out)
}

// Live التنبيه البارز: الي ما انعالج من اليوم، والحجز بعده شغّال (المنجز والملغي ينزاحن).
func (r *SiteAlertRepository) Live() ([]model.SiteAlert, error) {
	out := []model.SiteAlert{}
	if err := r.db.Select(&out, siteAlertSelect+`
		WHERE a.day = baghdad_today() AND a."handledAt" IS NULL AND b."archivedAt" IS NULL
		  AND b.status::text NOT IN ('CANCELLED')
		  AND NOT (a.kind = 'ON_SITE' AND b.status::text = 'COMPLETED')
		ORDER BY a."createdAt" DESC
		LIMIT 20`); err != nil {
		return nil, err
	}
	return out, r.fill(out)
}

// fill جملة الخدمة («كاميرات مراقبة · ٨ أجهزة») وأرقام الكادر لكل تنبيه.
func (r *SiteAlertRepository) fill(list []model.SiteAlert) error {
	for i := range list {
		list[i].Service = list[i].SiteService.Label()
	}
	return r.attachCrew(list)
}

// attachCrew أرقام الكادر لكل تنبيه — حتى صاحب الصلاحية يتصل بضغطة.
func (r *SiteAlertRepository) attachCrew(list []model.SiteAlert) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, 0, len(list))
	for _, a := range list {
		ids = append(ids, a.BookingID)
	}
	rows := []model.SiteCrew{}
	if err := r.db.Select(&rows, `
		SELECT DISTINCT x.bid AS "bookingId", e.id, e.name, e.phone, e."isLeader"
		FROM unnest($1::text[]) x(bid)
		CROSS JOIN LATERAL booking_crew_ids(x.bid) c(eid)
		JOIN "Employee" e ON e.id = c.eid
		ORDER BY e."isLeader" DESC, e.name`, pq.Array(ids)); err != nil {
		return err
	}
	by := map[string][]model.SiteCrew{}
	for _, c := range rows {
		by[c.BookingID] = append(by[c.BookingID], c)
	}
	for i := range list {
		list[i].CrewContacts = by[list[i].BookingID]
		if list[i].CrewContacts == nil {
			list[i].CrewContacts = []model.SiteCrew{}
		}
	}
	return nil
}

// Handle «تواصلت وطلبت الصور» (أو «اطّلعت» على الحجز الكبير) — يختفي من التنبيه البارز عند الكل،
// وإشعاراته بالجرس تصير مقروءة عند كل أصحاب الصلاحية. يرجّع false إذا انعالج قبل.
func (r *SiteAlertRepository) Handle(id, byID string, note *string) (bool, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var row struct {
		Kind string `db:"kind"`
		Code string `db:"code"`
	}
	if err := tx.Get(&row, `
		UPDATE "SiteAlert" a SET "handledAt" = now(), "handledById" = $2, "handledNote" = $3
		FROM "Booking" b WHERE a.id = $1 AND b.id = a."bookingId" AND a."handledAt" IS NULL
		RETURNING a.kind, b.code::text AS code`, id, byID, note); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	typ := SiteNotifOnSite
	if row.Kind == model.SiteAlertBigClient {
		typ = SiteNotifBigClient
	}
	if _, err := tx.Exec(`UPDATE "Notification" SET read = true
		WHERE type = $1 AND read = false AND "createdAt" > now() - interval '3 days'
		  AND position($2 in message) > 0`, typ, "«"+row.Code+"»"); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// أنواع إشعارات الجرس (الواجهة توجّهها لشاشة «📸 الكادر بالموقع»).
const (
	SiteNotifOnSite    = "SITE_PHOTOS"
	SiteNotifBigClient = "BIG_CLIENT"
)

// Exists التنبيه موجود؟ (للرد 404 الصحيح بدل «انعالج قبل»)
func (r *SiteAlertRepository) Exists(id string) bool {
	var n int
	_ = r.db.Get(&n, `SELECT count(*) FROM "SiteAlert" WHERE id = $1`, id)
	return n > 0
}

// HasAlertFor الحجز عليه تنبيه (أي نوع).
func (r *SiteAlertRepository) HasAlertFor(bookingID string) bool {
	var n int
	_ = r.db.Get(&n, `SELECT count(*) FROM "SiteAlert" WHERE "bookingId" = $1`, bookingID)
	return n > 0
}

// BookingsForSort الحجوزات الي تنفرز: active = الشغّالة (مو منجزة ولا ملغية)، recent = آخر ٩٠ يوم.
func (r *SiteAlertRepository) BookingsForSort(scope string) ([]model.BigBooking, error) {
	where := `b.status::text NOT IN ('COMPLETED', 'CANCELLED')`
	if scope == "recent" {
		where = `b."createdAt" > now() - interval '90 days'`
	}
	out := []model.BigBooking{}
	err := r.db.Select(&out, `
		SELECT b.id, b.code::text AS code, c.name AS customer, b.status::text AS status, b."scheduledAt", b."createdAt", b.address,
		       EXISTS (SELECT 1 FROM "SiteAlert" a WHERE a."bookingId" = b.id AND a.kind = 'ON_SITE' AND a.day = baghdad_today()) AS "onSiteToday"
		FROM "Booking" b JOIN "Customer" c ON c.id = b."customerId"
		WHERE b."archivedAt" IS NULL AND `+where+`
		ORDER BY b."scheduledAt" NULLS LAST, b."createdAt" DESC
		LIMIT 5000`)
	return out, err
}

// Keywords كلمات الفرز.
func (r *SiteAlertRepository) Keywords() ([]string, error) {
	out := []string{}
	err := r.db.Select(&out, `SELECT word FROM "BigClientKeyword" ORDER BY "createdAt", word`)
	return out, err
}

// SetKeywords يبدّل القائمة كلها بمعاملة وحدة (الشاشة ترسل القائمة كاملة).
func (r *SiteAlertRepository) SetKeywords(words []string, byID string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM "BigClientKeyword" WHERE NOT (word = ANY($1))`, pq.Array(words)); err != nil {
		return err
	}
	for _, w := range words {
		if _, err := tx.Exec(`INSERT INTO "BigClientKeyword" (word, "createdById") VALUES ($1, NULLIF($2, '')) ON CONFLICT (word) DO NOTHING`, w, byID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
