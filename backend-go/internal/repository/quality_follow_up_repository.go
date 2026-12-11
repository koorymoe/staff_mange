package repository

import (
	"errors"
	"staffmange-api/internal/errlog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

type QualityFollowUpRepository struct {
	db *sqlx.DB
}

func NewQualityFollowUpRepository(db *sqlx.DB) *QualityFollowUpRepository {
	return &QualityFollowUpRepository{db: db}
}

func (r *QualityFollowUpRepository) hydrate(q *model.QualityFollowUp) {
	var booking model.Booking
	if err := r.db.Get(&booking, `SELECT * FROM "Booking" WHERE id = $1`, q.BookingID); err == nil {
		q.Booking = &booking
	}
	var customer model.Customer
	if err := r.db.Get(&customer, `SELECT * FROM "Customer" WHERE id = $1`, q.CustomerID); err == nil {
		q.Customer = &customer
	}
	if q.ContactedByEmployeeID != nil {
		var brief model.EmployeeBrief
		if err := r.db.Get(&brief, `SELECT id, name FROM "Employee" WHERE id = $1`, *q.ContactedByEmployeeID); err == nil {
			q.ContactedByEmployee = &brief
		}
	}
	q.Financials = r.loadFinancials(q.BookingID)
	// تفاصيل التنفيذ: منو طلع، ومتى بدا وخلّص. مهندس الجودة يحتاجها
	// قبل ما يتصل حتى يسأل سؤال محدد بدل سؤال عام.
	q.Execution = r.ExecutionOf(q.BookingID)
	if q.InspectedByID != nil {
		var b model.EmployeeBrief
		if err := r.db.Get(&b, `SELECT id, name FROM "Employee" WHERE id = $1`, *q.InspectedByID); err == nil {
			q.InspectedBy = &b
		}
	}
	if q.PenalizedEmployeeID != nil {
		var b model.EmployeeBrief
		if err := r.db.Get(&b, `SELECT id, name FROM "Employee" WHERE id = $1`, *q.PenalizedEmployeeID); err == nil {
			q.PenalizedEmployee = &b
		}
	}
	for _, x := range []struct {
		id  *string
		out **model.EmployeeBrief
	}{{q.MonitorByID, &q.MonitorBy}, {q.MonitorTargetID, &q.MonitorTarget}} {
		if x.id != nil {
			var b model.EmployeeBrief
			if err := r.db.Get(&b, `SELECT id, name FROM "Employee" WHERE id = $1`, *x.id); err == nil {
				*x.out = &b
			}
		}
	}
	if q.LinkedBookingID != nil {
		var lb model.QualityLinkedBooking
		if err := r.db.Get(&lb, `SELECT id, code, status::text AS status FROM "Booking" WHERE id = $1`, *q.LinkedBookingID); err == nil {
			q.LinkedBooking = &lb
		}
	}
}

// loadFinancials يجمع تفاصيل الحجز ومشروعه المرتبط وأمواله باستعلام واحد.
//
// الفارق يُحسب هنا بالسيرفر (مو بالواجهة) حتى يبقى تعريف واحد للفارق بكل
// الشاشات — الفارق = المتفق عليه ناقص (العربون + المستلم).
func (r *QualityFollowUpRepository) loadFinancials(bookingID string) *model.QualityFollowUpFinancials {
	var f model.QualityFollowUpFinancials
	err := r.db.Get(&f, `
		SELECT
			b.code                       AS "bookingCode",
			s.name                       AS "serviceName",
			b.address                    AS "location",
			b.notes                      AS "workDetails",
			p.id                         AS "projectId",
			p.code                       AS "projectCode",
			p.name                       AS "projectName",
			p.stage                      AS "projectStage",
			b."quotedPrice"              AS "quotedPrice",
			p.price                      AS "projectPrice",
			b."advancePaid"              AS "advancePaid",
			b."amountCollected"          AS "amountCollected"
		FROM "Booking" b
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		LEFT JOIN "Project" p ON p."bookingId" = b.id
		WHERE b.id = $1`, bookingID)
	if err != nil {
		return nil
	}
	finishFinancials(&f)
	return &f
}

// finishFinancials يحسب المتفق/المستلم/الفارق — تعريف واحد للصف وللدفعة.
func finishFinancials(f *model.QualityFollowUpFinancials) {
	// السعر المعتمد: سعر المشروع إذا الحجز انرحّل لمشروع، وإلا السعر المتفق بالحجز
	if f.ProjectPrice != nil && *f.ProjectPrice > 0 {
		f.AgreedTotal = *f.ProjectPrice
	} else if f.QuotedPrice != nil {
		f.AgreedTotal = *f.QuotedPrice
	}
	if f.AdvancePaid != nil {
		f.ReceivedTotal += *f.AdvancePaid
	}
	if f.AmountCollected != nil {
		f.ReceivedTotal += *f.AmountCollected
	}
	f.Difference = f.AgreedTotal - f.ReceivedTotal
}

// CreateForBooking تنشئ سطر متابعة جودة تلقائياً لحجز اكتمل (idempotent — ما تكرر لو
// تكرر استدعاء Complete على نفس الحجز بالخطأ).
func (r *QualityFollowUpRepository) CreateForBooking(bookingID, customerID string) error {
	_, err := r.db.Exec(`
		INSERT INTO "QualityFollowUp" (id, "bookingId", "customerId")
		VALUES (gen_random_uuid()::text, $1, $2)
		ON CONFLICT ("bookingId") DO NOTHING
	`, bookingID, customerID)
	return err
}

func (r *QualityFollowUpRepository) List() ([]model.QualityFollowUp, error) {
	items := []model.QualityFollowUp{}
	if err := r.db.Select(&items, `SELECT * FROM "QualityFollowUp" ORDER BY "createdAt" DESC`); err != nil {
		return nil, err
	}
	r.hydrateMany(items)
	return items, nil
}

// hydrateMany نفس hydrate بالضبط، بس بدفعات (= ANY) بدل ~١٠ استعلامات لكل
// صف — (ع) 10-16: «مكتب الجودة نص دقيقة يحمّل» جان ~٧٠٠٠ استعلام متسلسل.
func (r *QualityFollowUpRepository) hydrateMany(items []model.QualityFollowUp) {
	if len(items) == 0 {
		return
	}
	bookingIDs := []string{}
	customerIDs := []string{}
	empIDs := []string{}
	for _, q := range items {
		bookingIDs = append(bookingIDs, q.BookingID)
		if q.LinkedBookingID != nil {
			bookingIDs = append(bookingIDs, *q.LinkedBookingID)
		}
		customerIDs = append(customerIDs, q.CustomerID)
		for _, e := range []*string{q.ContactedByEmployeeID, q.InspectedByID, q.PenalizedEmployeeID, q.MonitorByID, q.MonitorTargetID} {
			if e != nil {
				empIDs = append(empIDs, *e)
			}
		}
	}

	bookings := map[string]*model.Booking{}
	var bl []model.Booking
	if err := r.db.Select(&bl, `SELECT * FROM "Booking" WHERE id = ANY($1)`, pq.Array(bookingIDs)); err == nil {
		for i := range bl {
			bookings[bl[i].ID] = &bl[i]
		}
	}
	// (ل) 11-25 دازاي «كل الحجوزات تطلع بلا خدمة وبلا ليدر» بصفحة الجودة: الحجز چان ينجاب بلا خدماته
	// وبلا ليدره، فالواجهة تكتب «⚠️ بلا خدمة» و«بلا ليدر» لكل شي. هسه ترتبط الخدمات (الرئيسية والمتعددة) والليدر.
	type svcRow struct {
		BookingID string `db:"bid"`
		model.Service
		Main bool `db:"main"`
	}
	var sl []svcRow
	errlog.Err(r.db.Select(&sl, `
		SELECT x.bid, s.id, s.name, x.main FROM (
			SELECT b.id AS bid, b."serviceId" AS sid, true AS main FROM "Booking" b WHERE b.id = ANY($1) AND b."serviceId" IS NOT NULL
			UNION
			SELECT bs."bookingId", bs."serviceId", false FROM "BookingService" bs WHERE bs."bookingId" = ANY($1)
		) x JOIN "Service" s ON s.id = x.sid ORDER BY x.main DESC, s.name`, pq.Array(bookingIDs)))
	for _, x := range sl {
		b := bookings[x.BookingID]
		if b == nil {
			continue
		}
		sv := x.Service
		if x.Main && b.Service == nil {
			b.Service = &sv
		}
		dup := false
		for _, e := range b.Services {
			dup = dup || e.ID == sv.ID
		}
		if !dup {
			b.Services = append(b.Services, sv)
		}
	}
	var ll []struct {
		BookingID string  `db:"bid"`
		LeaderID  *string `db:"lid"`
		Name      *string `db:"name"`
	}
	errlog.Err(r.db.Select(&ll, `SELECT b.id AS bid, booking_leader_id(b.id) AS lid, e.name FROM "Booking" b
		LEFT JOIN "Employee" e ON e.id = booking_leader_id(b.id) WHERE b.id = ANY($1)`, pq.Array(bookingIDs)))
	for _, x := range ll {
		if b := bookings[x.BookingID]; b != nil && x.LeaderID != nil {
			b.LeaderID, b.LeaderName = x.LeaderID, x.Name
		}
	}

	customers := map[string]*model.Customer{}
	var cl []model.Customer
	if err := r.db.Select(&cl, `SELECT * FROM "Customer" WHERE id = ANY($1)`, pq.Array(customerIDs)); err == nil {
		for i := range cl {
			customers[cl[i].ID] = &cl[i]
		}
	}
	emps := map[string]model.EmployeeBrief{}
	var el []model.EmployeeBrief
	if err := r.db.Select(&el, `SELECT id, name FROM "Employee" WHERE id = ANY($1)`, pq.Array(empIDs)); err == nil {
		for _, e := range el {
			emps[e.ID] = e
		}
	}
	fins := map[string]*model.QualityFollowUpFinancials{}
	var fl []struct {
		BookingID string `db:"bid"`
		model.QualityFollowUpFinancials
	}
	if err := r.db.Select(&fl, `
		SELECT DISTINCT ON (b.id)
			b.id AS bid,
			b.code AS "bookingCode", s.name AS "serviceName", b.address AS "location", b.notes AS "workDetails",
			p.id AS "projectId", p.code AS "projectCode", p.name AS "projectName", p.stage AS "projectStage",
			b."quotedPrice" AS "quotedPrice", p.price AS "projectPrice",
			b."advancePaid" AS "advancePaid", b."amountCollected" AS "amountCollected"
		FROM "Booking" b
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		LEFT JOIN "Project" p ON p."bookingId" = b.id
		WHERE b.id = ANY($1)
		ORDER BY b.id`, pq.Array(bookingIDs)); err == nil {
		for i := range fl {
			f := fl[i].QualityFollowUpFinancials
			finishFinancials(&f)
			fins[fl[i].BookingID] = &f
		}
	}
	crew := map[string][]model.BookingCrewMember{}
	var crl []struct {
		BookingID string `db:"bid"`
		model.BookingCrewMember
	}
	errlog.Err(r.db.Select(&crl, `
		SELECT a."bookingId" AS bid, a."employeeId", e.name, a.role::text AS role, e."isLeader"
		FROM "BookingAssignment" a
		JOIN "Employee" e ON e.id = a."employeeId"
		WHERE a."bookingId" = ANY($1)
		ORDER BY e."isLeader" DESC, a.role ASC`, pq.Array(bookingIDs)))
	for _, c := range crl {
		crew[c.BookingID] = append(crew[c.BookingID], c.BookingCrewMember)
	}
	reports := map[string][]model.BookingProgressReport{}
	var rl []model.BookingProgressReport
	errlog.Err(r.db.Select(&rl, `SELECT * FROM "BookingProgressReport" WHERE "bookingId" = ANY($1) ORDER BY "dayNumber" ASC`, pq.Array(bookingIDs)))
	for _, x := range rl {
		reports[x.BookingID] = append(reports[x.BookingID], x)
	}

	brief := func(id *string) *model.EmployeeBrief {
		if id == nil {
			return nil
		}
		if e, ok := emps[*id]; ok {
			return &e
		}
		return nil
	}
	for i := range items {
		q := &items[i]
		q.Booking = bookings[q.BookingID]
		q.Customer = customers[q.CustomerID]
		q.ContactedByEmployee = brief(q.ContactedByEmployeeID)
		q.Financials = fins[q.BookingID]
		q.Execution = executionFrom(bookings[q.BookingID], crew[q.BookingID], reports[q.BookingID])
		q.InspectedBy = brief(q.InspectedByID)
		q.PenalizedEmployee = brief(q.PenalizedEmployeeID)
		q.MonitorBy = brief(q.MonitorByID)
		q.MonitorTarget = brief(q.MonitorTargetID)
		if q.LinkedBookingID != nil {
			if lb := bookings[*q.LinkedBookingID]; lb != nil {
				q.LinkedBooking = &model.QualityLinkedBooking{ID: lb.ID, Code: lb.Code, Status: lb.Status}
			}
		}
	}
}

func (r *QualityFollowUpRepository) Update(id, status string, contactedByEmployeeID string, contactNotes *string) (*model.QualityFollowUp, error) {
	var q model.QualityFollowUp
	err := r.db.Get(&q, `
		UPDATE "QualityFollowUp" SET
			status = $2,
			"contactNotes" = COALESCE($3, "contactNotes"),
			"contactedByEmployeeId" = $4,
			"contactedAt" = now()
		WHERE id = $1
		RETURNING *
	`, id, status, contactNotes, contactedByEmployeeID)
	if err != nil {
		return nil, err
	}
	r.hydrate(&q)
	return &q, nil
}

// LinkToBooking تربط متابعة جودة بحجز صيانة حقيقي انسوّى لهذا الزبون —
// المتابعة تبقى معلّقة (CONVERTED) لحد ما هذا الحجز ينجز، وقتها
// RecontactDue تحوّلها تلقائياً لـRECONTACT.
//
// ⚠️ الشرط `status = 'CONTACTED_ISSUE'` يمنع ربط متابعة انسكّرت أو
// انربطت من قبل — الزر يظهر بالواجهة بس بهذي الحالة، وهذا يحرسها
// من الخادم لو تكرر النداء أو انفتحت شاشتين.
func (r *QualityFollowUpRepository) LinkToBooking(id, bookingID string) (*model.QualityFollowUp, error) {
	var q model.QualityFollowUp
	err := r.db.Get(&q, `
		UPDATE "QualityFollowUp" SET
			status = 'CONVERTED',
			"linkedBookingId" = $2
		WHERE id = $1 AND status = 'CONTACTED_ISSUE'
		RETURNING *
	`, id, bookingID)
	if err != nil {
		return nil, errors.New("المتابعة ليست في حالة تسمح بالتحويل — ربما أُغلقت أو رُبطت من قبل")
	}
	r.hydrate(&q)
	return &q, nil
}

// RecontactDue تدوّر على متابعات CONVERTED حجزها المربوط اكتمل، وتحوّلها
// لـRECONTACT — هذا الي يرجّع مهندس الجودة يتصل بالزبون مرة ثانية.
// ترجّع الصفوف الي انحوّلت (بعد الهيدريشن) حتى الخدمة تقدر تنبّه
// الموظف الأصلي الي تواصل معه أول مرة.
func (r *QualityFollowUpRepository) RecontactDue() ([]model.QualityFollowUp, error) {
	ids := []string{}
	if err := r.db.Select(&ids, `
		UPDATE "QualityFollowUp" q SET status = 'RECONTACT'
		FROM "Booking" b
		WHERE q."linkedBookingId" = b.id
		  AND q.status = 'CONVERTED'
		  AND b.status = 'COMPLETED'
		RETURNING q.id
	`); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	items := []model.QualityFollowUp{}
	if err := r.db.Select(&items, `SELECT * FROM "QualityFollowUp" WHERE id = ANY($1)`, pq.Array(ids)); err != nil {
		return nil, err
	}
	for i := range items {
		r.hydrate(&items[i])
	}
	return items, nil
}

// ══════════════════════════════════════════════════════════════════
// حكم الجودة والكشف
// ══════════════════════════════════════════════════════════════════

// qualityKpiPoints كم نقطة تنخصم على شكوى زبون مثبتة.
//
// نقطة وحدة: هي معيار «شكوى الزبائن» من معايير الكي بي اي الثمانية.
// ما نخصم أكثر — الشكوى الوحدة ما تلغي تقييم الموظف كله.
const qualityKpiPoints = 1

// LeaderOf يرجّع **الليدر** المسؤول عن حجز — ولا أحد غيره.
//
// ⚠️ ماكو بديل: إذا الكادر ما بيه ليدر، نرجّع فاضي وما ينغرم أحد.
// كان عندنا بديل ياخذ TECH_1، وهذا غلط — الفني ما يتحمّل مسؤولية
// شغل الفريق قدام الزبون، وهاي مسؤولية الليدر حصراً بقرار صاحب
// العمل. الأفضل ما ينغرم أحد على إن ينغرم واحد مو مسؤول.
//
// والحجز الي بلا ليدر ما تروح شكواه بالهوا: الإدارة تنبّه بإشعار
// حتى تعرف إن أكو شكوى بلا مسؤول وتحدد المسؤول بنفسها.
func (r *QualityFollowUpRepository) LeaderOf(bookingID string) (string, error) {
	var id string
	err := r.db.Get(&id, `
		SELECT id FROM (SELECT booking_leader_id($1) AS id) x WHERE id IS NOT NULL -- (ع 10-16) التعريف الموحّد`, bookingID)
	return id, err
}

// ExecutionOf تفاصيل تنفيذ الحجز — منو طلع، ومتى بدا وخلّص، وشكد استغرق.
func (r *QualityFollowUpRepository) ExecutionOf(bookingID string) *model.BookingExecutionDetail {
	var row struct {
		StartedAt       *time.Time `db:"startedAt"`
		CompletedAt     *time.Time `db:"completedAt"`
		CompletionNotes *string    `db:"completionNotes"`
		WorkStoppedAt   *time.Time `db:"workStoppedAt"`
		WorkStopReason  *string    `db:"workStopReason"`
	}
	if err := r.db.Get(&row, `
		SELECT "startedAt", "completedAt", "completionNotes", "workStoppedAt", "workStopReason"
		FROM "Booking" WHERE id = $1`, bookingID); err != nil {
		return nil
	}

	d := &model.BookingExecutionDetail{
		StartedAt:       row.StartedAt,
		CompletedAt:     row.CompletedAt,
		CompletionNotes: row.CompletionNotes,
		WorkStoppedAt:   row.WorkStoppedAt,
		WorkStopReason:  row.WorkStopReason,
		Crew:            []model.BookingCrewMember{},
		ProgressReports: []model.BookingProgressReport{},
	}
	// المدة تنحسب هنا بالسيرفر حتى تكون وحدة بكل مكان بدل ما كل شاشة
	// تحسبها بطريقتها.
	if row.StartedAt != nil && row.CompletedAt != nil {
		m := int(row.CompletedAt.Sub(*row.StartedAt).Minutes())
		if m >= 0 {
			d.DurationMinutes = &m
		}
	}
	errlog.Err(r.db.Select(&d.Crew, `
		SELECT a."employeeId", e.name, a.role::text AS role, e."isLeader"
		FROM "BookingAssignment" a
		JOIN "Employee" e ON e.id = a."employeeId"
		WHERE a."bookingId" = $1
		ORDER BY e."isLeader" DESC, a.role ASC`, bookingID))
	errlog.Err(r.db.Select(&d.ProgressReports, `
		SELECT * FROM "BookingProgressReport" WHERE "bookingId" = $1 ORDER BY "dayNumber" ASC`, bookingID))

	return d
}

// MonitorVerdict تقييم المراقب لشغل مهندس الجودة على متابعة وحدة.
// الهدف: المهندس الي تواصل، أو الي يختاره المراقب للحالات الي ما انتصل بيها.
func (r *QualityFollowUpRepository) MonitorVerdict(id, byID, verdict, note, targetID string) (*model.QualityFollowUp, error) {
	var q model.QualityFollowUp
	err := r.db.Get(&q, `
		UPDATE "QualityFollowUp" SET "monitorVerdict" = $2, "monitorNote" = NULLIF($3,''), "monitorById" = $4,
		       "monitorAt" = now(), "monitorTargetId" = COALESCE(NULLIF($5,''), "contactedByEmployeeId")
		 WHERE id = $1 RETURNING *`, id, verdict, note, byID, targetID)
	if err != nil {
		return nil, err
	}
	r.hydrate(&q)
	return &q, nil
}

// executionFrom نفس ExecutionOf من بيانات محمّلة مسبقاً (للدفعة).
func executionFrom(b *model.Booking, crew []model.BookingCrewMember, reports []model.BookingProgressReport) *model.BookingExecutionDetail {
	if b == nil {
		return nil
	}
	d := &model.BookingExecutionDetail{
		StartedAt:       b.StartedAt,
		CompletedAt:     b.CompletedAt,
		CompletionNotes: b.CompletionNotes,
		WorkStoppedAt:   b.WorkStoppedAt,
		WorkStopReason:  b.WorkStopReason,
		Crew:            crew,
		ProgressReports: reports,
	}
	if d.Crew == nil {
		d.Crew = []model.BookingCrewMember{}
	}
	if d.ProgressReports == nil {
		d.ProgressReports = []model.BookingProgressReport{}
	}
	if b.StartedAt != nil && b.CompletedAt != nil {
		m := int(b.CompletedAt.Sub(*b.StartedAt).Minutes())
		if m >= 0 {
			d.DurationMinutes = &m
		}
	}
	return d
}

// Verdict يسجّل حكم مهندس الجودة بعد ما يتصل بالزبون.
//
// كل شي بمعاملة وحدة: لو انسجّل الحكم وما انخصمت النقطة، الليدر يبقى
// نظيف بالسجل والشكوى بلا أثر. ولو انعكست، تنزل غرامة بلا سبب مكتوب.
//
// يرجّع معرّف الموظف الي انغرم (فاضي إذا ما انغرم أحد).
func (r *QualityFollowUpRepository) Verdict(id, byEmployeeID string, req model.QualityVerdictRequest) (penalizedID string, err error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var cur struct {
		BookingID  string  `db:"bookingId"`
		ReportType *string `db:"reportType"`
	}
	if err = tx.Get(&cur, `SELECT "bookingId", "reportType" FROM "QualityFollowUp" WHERE id = $1 FOR UPDATE`, id); err != nil {
		return "", errors.New("متابعة الجودة غير موجودة")
	}
	// (11-07) FOR UPDATE فوگ: بلا القفل طلبين بنفس اللحظة يقرون reportType فاضي سوه ويخصمون مرتين.
	// ⚠️ الحكم ينكتب مرة وحدة. بدون هذا الفحص، ضغطتين على «تقرير سلبي»
	// تخصمن نقطتين من الليدر — ولا وحدة منهن غلط بنظر النظام. انكشفت
	// بفحص حي (انخصمت -٢ بدل -١).
	if cur.ReportType != nil && *cur.ReportType != "" {
		return "", errors.New("بُتّ في هذه المتابعة من قبل — لا تُعاد")
	}
	bookingID := cur.BookingID

	status := "CONTACTED_OK"
	inspection := "NONE"
	if req.ReportType == "NEGATIVE" {
		status = "CONTACTED_ISSUE"
		if req.NeedsInspection {
			inspection = "PENDING"
		}
	}
	// الزبون مارد — ما نگدر نطلّع حكم واضح لا إيجابي ولا سلبي، فما
	// نغرّم الليدر بناءً على تخمين ولا نبرّئه بناءً على تخمين. تنسكّر
	// مباشرة بلا خصم ولا كشف — نفس روح «ما نعرف أشرف من تفسير مخترع».
	if req.ReportType == "STUBBORN" {
		status = "CLOSED"
	}

	// ── الخصم ──
	// ينزل فوراً بالتقرير السلبي، إلا إذا المهندس طلب كشف — وقتها
	// ينتظر نتيجة الكشف، لأن الزبون ممكن يكون يجذب.
	var kpiID *string
	var penalized *string
	if req.ReportType == "NEGATIVE" && !req.NeedsInspection {
		leaderID, lerr := r.leaderOfTx(tx, bookingID)
		if lerr == nil && leaderID != "" {
			newID, derr := r.deductQualityPointTx(tx, leaderID, byEmployeeID, req.Notes)
			if derr != nil {
				return "", derr
			}
			kpiID = &newID
			penalized = &leaderID
		}
	}

	if _, err = tx.Exec(`
		UPDATE "QualityFollowUp" SET
			status = $2,
			"reportType" = $3,
			"inspectionStatus" = $4,
			"contactNotes" = NULLIF($5,''),
			"contactedByEmployeeId" = $6,
			"contactedAt" = now(),
			"kpiEvaluationId" = $7,
			"penalizedEmployeeId" = $8
		WHERE id = $1`, id, status, req.ReportType, inspection, req.Notes, byEmployeeID, kpiID, penalized); err != nil {
		return "", err
	}

	if err = tx.Commit(); err != nil {
		return "", err
	}
	if penalized != nil {
		return *penalized, nil
	}
	return "", nil
}

// Inspect نتيجة الكشف الميداني على شكوى موقوفة.
//
//	كلام الزبون صح  → تنزل الغرامة الحين
//	كلام الزبون كذب → ما ينغرم أحد، وينزاد عداد الشكاوى الكاذبة للزبون
func (r *QualityFollowUpRepository) Inspect(id, byEmployeeID string, req model.QualityInspectionRequest) (penalizedID string, err error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var row struct {
		BookingID  string `db:"bookingId"`
		CustomerID string `db:"customerId"`
		Inspection string `db:"inspectionStatus"`
	}
	if err = tx.Get(&row, `
		SELECT "bookingId", "customerId", "inspectionStatus"
		FROM "QualityFollowUp" WHERE id = $1 FOR UPDATE`, id); err != nil {
		return "", errors.New("متابعة الجودة غير موجودة")
	}
	if row.Inspection != "PENDING" {
		return "", errors.New("هذه المتابعة لا تنتظر كشفاً")
	}

	var kpiID *string
	var penalized *string

	if req.Result == "CUSTOMER_RIGHT" {
		leaderID, lerr := r.leaderOfTx(tx, row.BookingID)
		if lerr == nil && leaderID != "" {
			newID, derr := r.deductQualityPointTx(tx, leaderID, byEmployeeID,
				"شكوى زبون تأكدت بالكشف: "+req.Notes)
			if derr != nil {
				return "", derr
			}
			kpiID = &newID
			penalized = &leaderID
		}
	} else {
		// الزبون كان يجذب — العلامة تروح عليه هو، والكادر يبقى نظيف.
		if _, err = tx.Exec(`
			UPDATE "Customer" SET
				"falseClaimCount" = "falseClaimCount" + 1,
				"lastFalseClaimAt" = now(),
				"falseClaimNote" = NULLIF($2,'')
			WHERE id = $1`, row.CustomerID, req.Notes); err != nil {
			return "", err
		}
	}

	if _, err = tx.Exec(`
		UPDATE "QualityFollowUp" SET
			"inspectionStatus" = 'DONE',
			"inspectionResult" = $2,
			"inspectionNotes" = NULLIF($3,''),
			"inspectedById" = $4,
			"inspectedAt" = now(),
			"kpiEvaluationId" = COALESCE($5, "kpiEvaluationId"),
			"penalizedEmployeeId" = COALESCE($6, "penalizedEmployeeId")
		WHERE id = $1`, id, req.Result, req.Notes, byEmployeeID, kpiID, penalized); err != nil {
		return "", err
	}

	if err = tx.Commit(); err != nil {
		return "", err
	}
	if penalized != nil {
		return *penalized, nil
	}
	return "", nil
}

// leaderOfTx نفس LeaderOf بس داخل المعاملة — الليدر حصراً، بلا بديل.
func (r *QualityFollowUpRepository) leaderOfTx(tx *sqlx.Tx, bookingID string) (string, error) {
	var id string
	err := tx.Get(&id, `
		SELECT id FROM (SELECT booking_leader_id($1) AS id) x WHERE id IS NOT NULL -- (ع 10-16) التعريف الموحّد`, bookingID)
	return id, err
}

// deductQualityPointTx يخصم نقطة معيار «شكوى الزبائن» من الليدر.
//
// نستعمل نفس جدول التقييمات الموجود (KpiEvaluation) مو جدول جديد —
// حتى الخصم يطلع بتقييم الموظف الشهري وبترتيبه متل أي تقييم ثاني،
// وينلغى بنفس الطريقة لو انكشف إنه غلط.
func (r *QualityFollowUpRepository) deductQualityPointTx(tx *sqlx.Tx, employeeID, evaluatorID, notes string) (string, error) {
	reason := model.QualityKpiCriterion
	if strings.TrimSpace(notes) != "" {
		reason += ": " + strings.TrimSpace(notes)
	}
	var id string
	err := tx.Get(&id, `
		INSERT INTO "KpiEvaluation" (id, "employeeId", "evaluatorId", points, reason, "deductionAmount")
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		uuid.NewString(), employeeID, evaluatorID, -qualityKpiPoints, reason,
		float64(qualityKpiPoints)*10000)
	return id, err
}

// ByBooking متابعة الجودة لحجز — للخط الزمني.
// bookingId عليه قيد فريد، فأقصى شي صف واحد.
func (r *QualityFollowUpRepository) ByBooking(bookingID string) (*model.QualityFollowUp, error) {
	var row model.QualityFollowUp
	err := r.db.Get(&row, `SELECT * FROM "QualityFollowUp" WHERE "bookingId" = $1`, bookingID)
	if err != nil {
		return nil, nil // ماكو متابعة — مو خطأ
	}
	return &row, nil
}
