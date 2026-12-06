package repository

import (
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
)

// InternalWorksRepository إحصائية الأعمال الي انجزت *داخل الشركة* بشهر
// معيّن — شنو انخلص جوه، وشكد انشتغل جوه، ومنو اشتغل.
type InternalWorksRepository struct {
	db *sqlx.DB
}

func NewInternalWorksRepository(db *sqlx.DB) *InternalWorksRepository {
	return &InternalWorksRepository{db: db}
}

// workLocationOrEmpty يرجع القيمة بس إذا كانت معروفة — أي شي غيرها
// يصير فاضي حتى COALESCE(NULLIF(...)) تبقي القديم بدل ما تخرب العمود.
func workLocationOrEmpty(v *string) string {
	if v != nil && model.ValidWorkLocation(*v) {
		return *v
	}
	return ""
}

// Monthly ملخص الشهر (بصيغة YYYY-MM).
//
// نحسب المنجز داخل الشركة مقابل المنجز عند الزبون بنفس الاستعلام، حتى
// النسبة تطلع من نفس المجموعة ولا تحتاج طلب ثاني.
func (r *InternalWorksRepository) Monthly(month string) (*model.InternalWorksReport, error) {
	rep := &model.InternalWorksReport{
		Month:    month,
		Services: []model.InternalWorkServiceRow{},
		Crew:     []model.InternalWorkCrewRow{},
		Works:    []model.InternalWorkRow{},
	}

	// قرار (ع) 10-09: مبلغ الشغل = المستلم + فواتيره الداخلية («سعّر» أو الفاتورة الداخلية)
	if err := r.db.Get(rep, `
		SELECT
			COUNT(*) FILTER (WHERE b."workLocation" = 'IN_HOUSE')                AS "inHouseCount",
			COUNT(*) FILTER (WHERE b."workLocation" <> 'IN_HOUSE')               AS "onSiteCount",
			COALESCE(SUM(`+InternalWorkAmountSQL("b")+`) FILTER (WHERE b."workLocation" = 'IN_HOUSE'), 0) AS "inHouseAmount"
		FROM "Booking" b
		WHERE b.status = 'COMPLETED' AND `+BookingCountableSQL("b")+`
		  AND company_period(baghdad_date(b."completedAt")) = $1
	`, month); err != nil {
		return nil, err
	}

	// شنو الأعمال الي انخلصت جوه — مصنّفة بالخدمة
	if err := r.db.Select(&rep.Services, `
		SELECT COALESCE(s.name, 'بلا خدمة') AS name,
		       COUNT(*) AS count,
		       COALESCE(SUM(`+InternalWorkAmountSQL("b")+`), 0) AS amount
		FROM "Booking" b
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE b.status = 'COMPLETED' AND `+BookingCountableSQL("b")+`
		  AND b."workLocation" = 'IN_HOUSE'
		  AND company_period(baghdad_date(b."completedAt")) = $1
		GROUP BY s.name
		ORDER BY count DESC
	`, month); err != nil {
		return nil, err
	}

	// شكد اشتغل كل واحد جوه — من كادر الحجز نفسه
	if err := r.db.Select(&rep.Crew, `
		SELECT e.name AS "employeeName", COUNT(DISTINCT b.id) AS count
		FROM "Booking" b
		JOIN "BookingAssignment" a ON a."bookingId" = b.id
		JOIN "Employee" e ON e.id = a."employeeId"
		WHERE b.status = 'COMPLETED' AND `+BookingCountableSQL("b")+`
		  AND b."workLocation" = 'IN_HOUSE'
		  AND company_period(baghdad_date(b."completedAt")) = $1
		GROUP BY e.name
		ORDER BY count DESC
	`, month); err != nil {
		return nil, err
	}

	// تفاصيل الأعمال نفسها — بلا معلومات الزبون، الإحصائية ما تحتاجها
	if err := r.db.Select(&rep.Works, `
		SELECT b.code, b."completedAt", COALESCE(s.name, '—') AS "serviceName",
		       `+InternalWorkAmountSQL("b")+` AS amount
		FROM "Booking" b
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE b.status = 'COMPLETED' AND `+BookingCountableSQL("b")+`
		  AND b."workLocation" = 'IN_HOUSE'
		  AND company_period(baghdad_date(b."completedAt")) = $1
		ORDER BY b."completedAt" DESC
		LIMIT 500
	`, month); err != nil {
		return nil, err
	}

	if err := r.decor(month, rep); err != nil {
		return nil, err
	}
	return rep, nil
}

// DecorWorkSQL (12-06 بلاغ #73) «شغل ديكور» — بالترتيب:
//  1. محوّل صراحةً «عمل داخلي للديكور» (inHouseDivision = DECOR) — أوثق إشارة، الإدارة قررتها؛
//  2. حجز ديكور (bookingType DECOR، 0379)؛
//  3. خدمته (الرئيسية أو أي خدمة بالحجز) من شعبة الديكور (Service.division، seed_decor_skills).
//
// ما نعتمد شعبة الكادر (Employee.division): فني الديكور ممكن يساعد بشغل هندسي وبالعكس —
// الشغل يتعرّف من نفسه مو من منو اشتغله. وما نعتمد بنود فاتورة الديكور: الشغل الداخلي أغلبه بلا فاتورة.
func DecorWorkSQL(q string) string {
	return `(` + q + `."inHouseDivision" = 'DECOR' OR ` + q + `."bookingType"::text = 'DECOR'
		OR EXISTS (SELECT 1 FROM "Service" ds WHERE ds.id = ` + q + `."serviceId" AND ds.division = 'DECOR')
		OR EXISTS (SELECT 1 FROM "BookingService" dbs JOIN "Service" ds ON ds.id = dbs."serviceId"
		           WHERE dbs."bookingId" = ` + q + `.id AND ds.division = 'DECOR'))`
}

// decor قسم الديكور: نفس تعريف «الأعمال داخل الشركة» (منجز، IN_HOUSE، بالفترة) + DecorWorkSQL.
// قيمة كل عمل تنقسم على كادره بالتساوي، فمجموع الكادر = مجموع القسم. تقدير — ما يدخل الإيراد ولا الأهداف (مثل بلاغ #70).
func (r *InternalWorksRepository) decor(month string, rep *model.InternalWorksReport) error {
	rep.Decor = model.DecorSection{Works: []model.DecorWorkRow{}, Crew: []model.DecorCrewRow{}}
	where := InternalWorkBookingSQL("b") + ` AND ` + DecorWorkSQL("b") + `
		  AND company_period(baghdad_date(b."completedAt")) = $1`
	if err := r.db.Select(&rep.Decor.Works, `
		SELECT b.id AS "bookingId", b.code, b."completedAt", COALESCE(s.name, '—') AS "serviceName",
		       COALESCE((SELECT string_agg(DISTINCT e.name, '، ') FROM "BookingAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
		                 WHERE a."bookingId" = b.id), '') AS crew,
		       (`+InternalWorkAmountSQL("b")+`)::float8 AS amount,
		       (b."inHouseDivision" IS NOT DISTINCT FROM 'DECOR') AS transferred
		FROM "Booking" b
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE `+where+`
		ORDER BY b."completedAt" DESC
		LIMIT 500
	`, month); err != nil {
		return err
	}
	for _, w := range rep.Decor.Works {
		rep.Decor.Count++
		rep.Decor.Amount += w.Amount
	}
	return r.db.Select(&rep.Decor.Crew, `
		WITH w AS (
			SELECT b.id, (`+InternalWorkAmountSQL("b")+`)::float8 AS amount FROM "Booking" b WHERE `+where+`
		), c AS (
			SELECT DISTINCT a."bookingId", a."employeeId" FROM "BookingAssignment" a WHERE a."bookingId" IN (SELECT id FROM w)
		), n AS (
			SELECT "bookingId", count(*) AS k FROM c GROUP BY 1
		)
		SELECT e.name AS "employeeName", count(*)::int AS count, COALESCE(sum(w.amount / n.k), 0)::float8 AS amount
		FROM c JOIN w ON w.id = c."bookingId" JOIN n ON n."bookingId" = c."bookingId" JOIN "Employee" e ON e.id = c."employeeId"
		GROUP BY e.id, e.name
		ORDER BY amount DESC, count DESC
	`, month)
}
