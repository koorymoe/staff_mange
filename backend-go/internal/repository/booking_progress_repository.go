package repository

import (
	"time"

	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
)

// BookingProgressRepository الإنجاز الجزئي للحجوزات الي تاخذ أكثر من يوم.
type BookingProgressRepository struct {
	db *sqlx.DB
}

func NewBookingProgressRepository(db *sqlx.DB) *BookingProgressRepository {
	return &BookingProgressRepository{db: db}
}

// PartialComplete يقفل يوم شغل على حجز ما انخلص، ويرجّعه للإداري.
//
// كل شي بمعاملة وحدة: لو انسجّل التقرير وما انتغيرت الحالة، الحجز يبقى
// «قيد التنفيذ» وما يوصل للإداري — يعني الكادر راح والحجز معلّق ومحد
// يدري. ولو انعكست، تنضيع معلومة وين وصلوا.
//
// ⚠️ ما نمسح التكليفات: هي الي تصير «الكادر المقترح» لليوم الجاي.
func (r *BookingProgressRepository) PartialComplete(bookingID, reportedByID string, req model.PartialCompleteRequest) (*model.BookingProgressReport, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// رقم اليوم = الي قبله + ١. نحسبه من التقارير مو من partialCount حتى
	// لو انحذف تقرير يدوياً ما ينكسر الترقيم.
	// (11-13) قفل صف الحجز قبل «أكبر رقم + ١»: طلبين بنفس اللحظة چانوا ياخذون نفس الرقم.
	if _, err := tx.Exec(`SELECT 1 FROM "Booking" WHERE id = $1 FOR UPDATE`, bookingID); err != nil {
		return nil, err
	}
	var dayNumber int
	if err = tx.Get(&dayNumber, `
		SELECT COALESCE(MAX("dayNumber"), 0) + 1 FROM "BookingProgressReport" WHERE "bookingId" = $1
	`, bookingID); err != nil {
		return nil, err
	}

	// لقطة الكادر الي اشتغل اليوم — قبل ما يبدّلهم الإداري باچر.
	crew := []string{}
	if err = tx.Select(&crew, `
		SELECT e.name FROM booking_crew_ids($1) c(eid) -- (ع 10-16) الكادر الموحّد
		JOIN "Employee" e ON e.id = c.eid
		ORDER BY e."isLeader" DESC, e.name
	`, bookingID); err != nil {
		return nil, err
	}
	var crewSnapshot *string
	if len(crew) > 0 {
		s := strings.Join(crew, "، ")
		crewSnapshot = &s
	}

	percent := req.PercentDone
	if percent < 0 {
		percent = 0
	}
	if percent > 99 {
		// ١٠٠٪ يعني خلص — لازم يأشّر «تم الإنجاز» مو «إنجاز جزئي»،
		// وإلا يبقى حجز مفتوح للأبد على شغل منتهي.
		percent = 99
	}

	var report model.BookingProgressReport
	if err = tx.Get(&report, `
		INSERT INTO "BookingProgressReport"
			(id, "bookingId", "dayNumber", "reportedById", "workDone", "remainingWork",
			 "percentDone", blockers, "materialsUsed", "crewSnapshot", sheet)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING *
	`, uuid.NewString(), bookingID, dayNumber, reportedByID, req.WorkDone, req.RemainingWork,
		percent, req.Blockers, req.MaterialsUsed, crewSnapshot, req.Sheet); err != nil {
		return nil, err
	}

	// الحجز يرجع للإداري: PARTIAL مو COMPLETED ومو CANCELLED. والموعد
	// ينمسح — الإداري هو الي يحدد اليوم الجاي بعد ما يتفق مع الزبون.
	if _, err = tx.Exec(`
		UPDATE "Booking" SET
			status = 'PARTIAL',
			"partialCount" = "partialCount" + 1,
			"lastPartialAt" = now(),
			"amountCollected" = COALESCE($2, "amountCollected"),
			"updatedAt" = now()
		WHERE id = $1
	`, bookingID, req.AmountCollected); err != nil {
		return nil, err
	}

	// ═══ الطلعة تنسجّل هنا ═══
	// «الطلعة الأولى تختفي ويُحسب بس الطلعة الثانية — إنتاجية الموظف
	// بالضيم». التقرير الجزئي يحفظ الكادر **كنص أسماء**، والنص ما
	// ينعدّ ولا ينربط بموظف. فالطلعة تنسجّل بمعرّفات الكادر، بنفس
	// المعاملة: لو انقفل اليوم وما انسجّلت طلعته، الموظف يشتغل يوم
	// كامل وما ينحسبله.
	if _, err = recordVisitTx(tx, bookingID, "PARTIAL", &percent, &report.ID); err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	report.ReportedBy = r.loadBrief(reportedByID)
	return &report, nil
}

func (r *BookingProgressRepository) loadBrief(id string) *model.EmployeeBrief {
	if id == "" {
		return nil
	}
	var b model.EmployeeBrief
	if err := r.db.Get(&b, `SELECT id, name FROM "Employee" WHERE id = $1`, id); err != nil {
		return nil
	}
	return &b
}

// ProgressRecentRow مشروع/حجز بيه تقارير يومية — لشاشة المراقب (ع 10-16).
type ProgressRecentRow struct {
	BookingID    string    `db:"bookingId" json:"bookingId"`
	BookingCode  string    `db:"bookingCode" json:"bookingCode"`
	CustomerName *string   `db:"customerName" json:"customerName"`
	Reports      int       `db:"reports" json:"reports"`
	LastDay      int       `db:"lastDay" json:"lastDay"`
	LastPercent  int       `db:"lastPercent" json:"lastPercent"`
	LastAt       time.Time `db:"lastAt" json:"lastAt"`
	LeaderName   *string   `db:"leaderName" json:"leaderName"`
	Unreviewed   int       `db:"unreviewed" json:"unreviewed"`
}

// Recent الحجوزات الي انكتبلها تقرير يومي بآخر N يوم، الأحدث أول.
func (r *BookingProgressRepository) Recent(days int) ([]ProgressRecentRow, error) {
	rows := []ProgressRecentRow{}
	err := r.db.Select(&rows, `
		SELECT b.id AS "bookingId", COALESCE(b.code, b.id) AS "bookingCode", c.name AS "customerName",
		       x.reports, x."lastDay", x."lastPercent", x."lastAt", x.unreviewed,
		       (SELECT name FROM "Employee" WHERE id = booking_leader_id(b.id)) AS "leaderName"
		  FROM (SELECT "bookingId", COUNT(*) AS reports, MAX("dayNumber") AS "lastDay",
		               (ARRAY_AGG("percentDone" ORDER BY "createdAt" DESC))[1] AS "lastPercent",
		               MAX("createdAt") AS "lastAt",
		               COUNT(*) FILTER (WHERE "reviewedAt" IS NULL) AS unreviewed
		          FROM "BookingProgressReport" GROUP BY "bookingId") x
		  JOIN "Booking" b ON b.id = x."bookingId"
		  LEFT JOIN "Customer" c ON c.id = b."customerId"
		 WHERE x."lastAt" >= now() - make_interval(days => $1) OR x.unreviewed > 0
		 ORDER BY (x.unreviewed > 0) DESC, x."lastAt" DESC LIMIT 300`, days)
	return rows, err
}

// WorkWindow وقت الشغل الموثوق ومصدره (GPS / ضغطة / التقرير / الانطلاق+٣٠د) — 0378.
type WorkWindow struct {
	StartAt  *time.Time `db:"startAt" json:"startAt"`
	EndAt    *time.Time `db:"endAt" json:"endAt"`
	StartSrc *string    `db:"startSrc" json:"startSrc"`
	EndSrc   *string    `db:"endSrc" json:"endSrc"`
}

func (r *BookingProgressRepository) WorkWindow(bookingID string) (*WorkWindow, error) {
	var w WorkWindow
	if err := r.db.Get(&w, `SELECT * FROM booking_work_window($1)`, bookingID); err != nil {
		return nil, err
	}
	return &w, nil
}

// ReviewBooking «تم التدقيق» على كل تقارير المشروع اليومية الي بعدها معلّكة.
func (r *BookingProgressRepository) ReviewBooking(bookingID, byID, note string) (int64, error) {
	res, err := r.db.Exec(`UPDATE "BookingProgressReport" SET "reviewedAt" = now(), "reviewedById" = $2, "reviewNote" = NULLIF($3,'')
		WHERE "bookingId" = $1 AND "reviewedAt" IS NULL`, bookingID, byID, note)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Reports كل تقارير حجز مرتبة باليوم — هذا الي يقراه الكادر الجاي حتى
// يعرف وين وصل الي قبله.
func (r *BookingProgressRepository) Reports(bookingID string) ([]model.BookingProgressReport, error) {
	rows := []model.BookingProgressReport{}
	if err := r.db.Select(&rows, `
		SELECT * FROM "BookingProgressReport" WHERE "bookingId" = $1 ORDER BY "dayNumber" ASC
	`, bookingID); err != nil {
		return nil, err
	}
	// جلب الأسماء بدفعة وحدة مو استعلام لكل صف
	ids := make([]string, 0, len(rows))
	for _, x := range rows {
		if x.ReportedByID != nil {
			ids = append(ids, *x.ReportedByID)
		}
	}
	if len(ids) > 0 {
		briefs := []model.EmployeeBrief{}
		q, args, err := sqlx.In(`SELECT id, name FROM "Employee" WHERE id IN (?)`, ids)
		if err == nil {
			if err := r.db.Select(&briefs, r.db.Rebind(q), args...); err == nil {
				byID := map[string]model.EmployeeBrief{}
				for _, b := range briefs {
					byID[b.ID] = b
				}
				for i := range rows {
					if rows[i].ReportedByID != nil {
						if b, ok := byID[*rows[i].ReportedByID]; ok {
							c := b
							rows[i].ReportedBy = &c
						}
					}
				}
			}
		}
	}
	return rows, nil
}

// SuggestedCrew الكادر الي اشتغل على الحجز بالأيام الفائتة — النظام
// يقترحهم لأنهم يعرفون الشغل والزبون والطريق، والإداري إله الحق يبدّل.
//
// نجيبهم من ثلاث مصادر حقيقية، وكلها ربط بموظف مو نص:
//
//  1. الليدر المسؤول — ينحفظ بعمود "projectSupervisorId" على الحجز
//     نفسه، مو بجدول التكليفات. وهذا كان سبب اختفائه: الاستعلام
//     القديم يقرا "BookingAssignment" وحده، وجدول التكليفات نوع
//     دوره "TechnicianRole" يعني TECH_1..TECH_3 بس — فالليدر ماكو
//     محل يدخل بيه أصلاً، ويطلع الفني بلا ليدره.
//  2. التكليفات — الفنيين.
//  3. الي كتب تقرير يوم ("reportedById") — أقوى دليل إنه طلع فعلاً،
//     لأنه هو الي سجّل شغل ذاك اليوم.
//
// ولو واحد جا من أكثر من مصدر ننسبه لأعلى دور إله (الليدر قبل الفني
// قبل كاتب التقرير) حتى ما يتكرر بالقائمة.
//
// ⚠️ و"daysWorked" يعدّ التقارير الي كتبها **هو** — قبل كان يعدّ كل
// تقارير الحجز لكل واحد، فالكل يطلع بنفس الرقم وهو رقم غلط.
// الي ماكو إله تقرير يرجع صفر، والواجهة تگول «مكلَّف» ما تگول «صفر يوم».
func (r *BookingProgressRepository) SuggestedCrew(bookingID string) ([]model.SuggestedCrewMember, error) {
	rows := []model.SuggestedCrewMember{}
	err := r.db.Select(&rows, `
		WITH picks AS (
			SELECT b."projectSupervisorId" AS emp, 'LEADER' AS role, 0 AS ord
			FROM "Booking" b
			WHERE b.id = $1 AND b."projectSupervisorId" IS NOT NULL
			UNION ALL
			SELECT a."employeeId", a.role::text, 1
			FROM "BookingAssignment" a
			WHERE a."bookingId" = $1
			UNION ALL
			SELECT p."reportedById", 'REPORTER', 2
			FROM "BookingProgressReport" p
			WHERE p."bookingId" = $1 AND p."reportedById" IS NOT NULL
		), best AS (
			SELECT DISTINCT ON (emp) emp, role, ord
			FROM picks ORDER BY emp, ord
		)
		SELECT k.emp AS "employeeId", e.name, k.role AS role,
		       (SELECT COUNT(*) FROM "BookingProgressReport" p
		         WHERE p."bookingId" = $1 AND p."reportedById" = k.emp) AS "daysWorked"
		FROM best k
		JOIN "Employee" e ON e.id = k.emp
		ORDER BY k.ord, e.name
	`, bookingID)
	if err != nil {
		return nil, err
	}
	// حالة الموظف الحين — الإداري لازم يعرف قبل ما يعتمد الاقتراح إن
	// واحد منهم مأرشف أو موقوف، بدل ما يكتشفها يوم الموعد.
	for i := range rows {
		var status string
		if err := r.db.Get(&status, `SELECT status::text FROM "Employee" WHERE id = $1`, rows[i].EmployeeID); err != nil {
			continue
		}
		rows[i].Available = status == "ACTIVE"
		if !rows[i].Available {
			rows[i].Note = "غير متاح حالياً (" + status + ")"
		}
	}
	return rows, nil
}

// ScheduleContinuation يحدد موعد إكمال حجز منجز جزئياً ويرجّعه للطابور.
//
// ⚠️ ما نستعمل «التأجيل» (Postpone) لهذا: التأجيل يعني الزبون طلب
// تغيير الموعد، وينعد بعداد التأجيلات وينبّه على الزبون الي يأجّل
// كثير. الإكمال شي ثاني تماماً — شغلنا احنا مو تأجيل الزبون، وخلطهم
// يخلي إحصاءات التأجيل كذب.
//
// الحالة ترجع CONFIRMED حتى الحجز يدخل طابور اليوم الجديد عادي،
// والتكليفات تبقى مثل ما هي (الكادر المقترح).
func (r *BookingProgressRepository) ScheduleContinuation(bookingID, scheduledAt, byEmployeeID string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.Get(&status, `SELECT status::text FROM "Booking" WHERE id = $1`, bookingID); err != nil {
		return errors.New("الحجز غير موجود")
	}
	if status != "PARTIAL" {
		return errors.New("هذا الحجز ليس في حالة إنجاز جزئي")
	}

	if _, err := tx.Exec(`
		UPDATE "Booking" SET
			status = 'CONFIRMED',
			"scheduledAt" = $2::timestamp,
			"scheduledEndAt" = $2::timestamp + interval '1 hour',
			"awaitingReschedule" = false,
			"updatedAt" = now()
		WHERE id = $1
	`, bookingID, scheduledAt); err != nil {
		return err
	}
	// نسجّلها بسجل تغييرات الموعد حتى يبقى واضح ليش انتغير
	if _, err := tx.Exec(`
		INSERT INTO "ScheduleChangeLog" (id, "bookingId", "changedById", "newTime", reason, kind)
		VALUES ($1, $2, $3, $4::timestamp, $5, $6)
	`, uuid.NewString(), bookingID, byEmployeeID, scheduledAt, "جدولة إكمال حجز منجز جزئياً", "CONTINUATION"); err != nil {
		return err
	}
	return tx.Commit()
}
