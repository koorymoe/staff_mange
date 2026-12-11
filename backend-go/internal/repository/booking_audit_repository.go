package repository

import (
	"fmt"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
)

type BookingAuditRepository struct {
	db *sqlx.DB
}

func NewBookingAuditRepository(db *sqlx.DB) *BookingAuditRepository {
	return &BookingAuditRepository{db: db}
}

const auditIssueSelect = `SELECT i.*, b.code AS "bookingCode",
		COALESCE(c.name, '') AS "customerName", e.name AS "raisedByName",
		ld.name AS "leaderName"
	FROM "BookingAuditIssue" i
	JOIN "Booking" b ON b.id = i."bookingId"
	LEFT JOIN "Customer" c ON c.id = b."customerId"
	JOIN "Employee" e ON e.id = i."raisedById"
	LEFT JOIN LATERAL (
		SELECT le.name FROM "LeaderInvoice" li
		JOIN "Employee" le ON le.id = li."employeeId"
		WHERE li."bookingId" = b.id ORDER BY li."createdAt" DESC LIMIT 1
	) ld ON true`

func decorateAuditIssues(rows []model.BookingAuditIssue) []model.BookingAuditIssue {
	for i := range rows {
		rows[i].KindLabel = model.AuditIssueLabels[rows[i].Kind]
		rows[i].RoutedTo = model.AuditRoutedLabel(rows[i].Kind)
	}
	return rows
}

// Verify يأشر الحجز مدقق — بس إذا عنده مبلغ فعلاً.
//
// الشرط داخل الـUPDATE مو بالكود: لو تحققنا بالكود ثم حدّثنا، ممكن
// موظف ثاني يفضّي المبلغ بينهما. وهذا هو بيت القصيد — «مدقق» بلا
// مبلغ يخرب كل الأرباح والإحصائيات.
func (r *BookingAuditRepository) Verify(bookingID string, amount, advance *float64) error {
	var got string
	err := r.db.Get(&got, `
		UPDATE "Booking" SET
			"amountCollected" = COALESCE($2, "amountCollected"),
			"advancePaid" = COALESCE($3, "advancePaid"),
			"amountVerified" = true
		WHERE id = $1
		  AND status = 'COMPLETED'
		  AND COALESCE($2, "amountCollected", 0) > 0
		RETURNING id`, bookingID, amount, advance)
	if err != nil {
		return fmt.Errorf("لا يمكنك تدقيق حجز بلا مبلغ — اكتب المبلغ من الفاتورة أو أشّر خطأ")
	}
	return nil
}

// VerifyFree يأشّر حجزاً مجانياً مدقَّقاً — صافيه صفر وهذا **الصح**.
//
// ⚠️ ليش مو `Verify` بمعامل: شرط `> 0` جوّا الـUPDATE هو **حارس
// الأرباح** كله (التعليق فوگ)، وتمريره بعلم يفتح باب «دقّق بلا مبلغ»
// لأي نداء. فدالة مستقلة بحارسها الخاص.
//
// 🔴 **وحارسها حماية الفلوس**: `COALESCE("amountCollected",0) = 0` —
// حجز عنده مبلغ **مستلم فعلاً** ما ينمسح بضغطة «مجاني». و`allowReset`
// يتخطاه **بس** لمّا فاتورة الحجز مؤشَّرة مجانية من الليدر أصلاً
// (وقتها الصفر يطابق الفاتورة، والمبلغ المكتوب هو الغلط).
func (r *BookingAuditRepository) VerifyFree(bookingID string, allowReset bool) error {
	var got string
	err := r.db.Get(&got, `
		UPDATE "Booking" SET
			"amountCollected" = 0,
			"advancePaid" = 0,
			"amountVerified" = true
		WHERE id = $1
		  AND status = 'COMPLETED'
		  AND ($2 OR COALESCE("amountCollected", 0) = 0)
		RETURNING id`, bookingID, allowReset)
	if err != nil {
		return fmt.Errorf("هذا الحجز عنده مبلغ مستلم — ما ينفع تأشّره مجانياً. صحّح المبلغ أو أشّر خطأ")
	}
	return nil
}

// VerifyCredit (ع) 10-14: «الآجل» — الحجز مدقَّق والمبلغ ما انستلم بعد؛
// الدين ينسجّل بسجل الآجل (CreditSale) والدفعات تنضاف للمستلم وقت توصل.
func (r *BookingAuditRepository) VerifyCredit(bookingID string) error {
	var got string
	err := r.db.Get(&got, `UPDATE "Booking" SET "amountVerified" = true WHERE id = $1 AND status = 'COMPLETED' RETURNING id`, bookingID)
	if err != nil {
		return fmt.Errorf("الآجل للحجز المنجز فقط")
	}
	return nil
}

// OpenCredit يسجّل دين الآجل للحجز (مرة وحدة لكل حجز — التكرار يحدّث المبلغ).
func (r *BookingAuditRepository) OpenCredit(bookingID string, amount float64, note *string, byID string) error {
	_, err := r.db.Exec(`INSERT INTO "CreditSale" (id, kind, "bookingId", title, "customerName", phone, amount, note, "createdById")
		SELECT gen_random_uuid()::text, 'BOOKING', b.id, 'حجز ' || b.code || COALESCE(' — ' || s.name, ''), c.name, c.phone, $2, $3, $4
		FROM "Booking" b LEFT JOIN "Customer" c ON c.id = b."customerId" LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE b.id = $1
		ON CONFLICT ("bookingId") DO UPDATE SET amount = $2, note = COALESCE($3, "CreditSale".note)`, bookingID, amount, note, byID)
	return err
}

// SetAmount يصحّح المبلغ بلا تدقيق — للحجوزات القديمة الي المحاسب
// يمشي عليها وحدة وحدة من فواتير النظام القديم.
func (r *BookingAuditRepository) SetAmount(bookingID string, amount, advance *float64) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET
			"amountCollected" = COALESCE($2, "amountCollected"),
			"advancePaid" = COALESCE($3, "advancePaid")
		WHERE id = $1`, bookingID, amount, advance)
	return err
}

// RaiseIssue يسجّل بلاغ خطأ ويترك الحجز *غير* مدقق.
func (r *BookingAuditRepository) RaiseIssue(bookingID, kind string, note *string, expected, actual *float64, byID string) (*model.BookingAuditIssue, error) {
	var id string
	err := r.db.Get(&id, `
		INSERT INTO "BookingAuditIssue" (id, "bookingId", kind, note, "expectedAmount", "actualAmount", "raisedById")
		VALUES (gen_random_uuid()::text, $1, $2, NULLIF($3,''), $4, $5, $6)
		RETURNING id`, bookingID, kind, derefStr(note), expected, actual, byID)
	if err != nil {
		return nil, err
	}
	var row model.BookingAuditIssue
	if err := r.db.Get(&row, auditIssueSelect+` WHERE i.id = $1`, id); err != nil {
		return nil, err
	}
	return &decorateAuditIssues([]model.BookingAuditIssue{row})[0], nil
}

// List بلاغات الأخطاء. kinds فاضية = الكل.
//
// raisedByID مو فاضي = بلاغات هذا الموظف بس. استعماله الوحيد المحاسب:
// شغله يختلف عن شغل المراقب — البلاغات عنده **صادر** سجّله هو، وعند
// المراقب **وارد** يدقق بيه على الليدر.
func (r *BookingAuditRepository) List(status string, kinds []string, raisedByID string) ([]model.BookingAuditIssue, error) {
	rows := []model.BookingAuditIssue{}
	q := auditIssueSelect + ` WHERE 1=1`
	args := []any{}
	if status != "" {
		args = append(args, status)
		q += fmt.Sprintf(` AND i.status = $%d`, len(args))
	}
	if len(kinds) > 0 {
		args = append(args, kinds)
		q += fmt.Sprintf(` AND i.kind = ANY($%d)`, len(args))
	}
	if raisedByID != "" {
		args = append(args, raisedByID)
		q += fmt.Sprintf(` AND i."raisedById" = $%d`, len(args))
	}
	q += ` ORDER BY (i.status = 'OPEN') DESC, i."createdAt" DESC LIMIT 500`
	err := r.db.Select(&rows, q, args...)
	return decorateAuditIssues(rows), err
}

// Resolve يغلق البلاغ **مع** أثره: منو وليش وشنو سوّى.
//
// ⚠️ چان يكتب `status` و`resolvedAt` بس — فالبلاغ يختفي وماكو
// طريقة تعرف منو سكّره ولا ليش.
func (r *BookingAuditRepository) Resolve(
	id, byID, byName, action, reason string,
) error {
	_, err := r.db.Exec(`
		UPDATE "BookingAuditIssue"
		SET status = 'RESOLVED', "resolvedAt" = now(),
		    "resolvedById" = $2, "resolvedByName" = NULLIF($3,''),
		    "actionKind" = $4, "resolveReason" = NULLIF($5,'')
		WHERE id = $1 AND status = 'OPEN'`, id, byID, byName, action, reason)
	return err
}

// LeaderIDForBooking ليدر الحجز — من فاتورته، نفس منطق اسم الليدر
// بالاستعلام فوگ. البلاغ يتابع **على الليدر** مو على المحاسب.
//
// ⚠️ يرجّع فاضياً بلا خطأ لمن ماكو فاتورة: حجز بلا فاتورة ليدر
// ماكو عليه منو ينعاقب، والمستدعي يقرر شنو يسوي.
func (r *BookingAuditRepository) LeaderIDForBooking(bookingID string) (string, error) {
	var id string
	err := r.db.Get(&id, `
		SELECT "employeeId" FROM "LeaderInvoice"
		WHERE "bookingId" = $1 ORDER BY "createdAt" DESC LIMIT 1`, bookingID)
	if err != nil {
		return "", nil
	}
	return id, nil
}

// Find بلاغ واحد — نحتاجه حتى نعرف الليدر والحجز قبل الإغلاق.
func (r *BookingAuditRepository) Find(id string) (*model.BookingAuditIssue, error) {
	var issue model.BookingAuditIssue
	if err := r.db.Get(&issue, auditIssueSelect+` WHERE i.id = $1`, id); err != nil {
		return nil, err
	}
	return &issue, nil
}

// KindOf نوع البلاغ — نحتاجه حتى نتأكد إن الي يغلقه من الجهة المعنية.
func (r *BookingAuditRepository) KindOf(id string) (string, error) {
	var kind string
	err := r.db.Get(&kind, `SELECT kind FROM "BookingAuditIssue" WHERE id = $1`, id)
	return kind, err
}
