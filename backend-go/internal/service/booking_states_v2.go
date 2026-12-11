package service

import (
	"fmt"
	"strings"
	"time"

	"staffmange-api/internal/repository"
)

// ═══ المرحلة ٦أ من البناء على v2 (12-11): حالات الحجز بتعريف v2 — مقارنة فقط ═══
//
// docs/rules/BOOKINGS.md (v2، معتمدة من (ع) 12-03) ١.١: سبع حالات، والحجز بحالة واحدة دائماً:
// جديد ← مثبّت ← بالشغل ← منجز ← مسكّر، وبجانبها «بانتظار الزبون» و«ملغي».
// النظام الحالي فيه سبع قيم أخرى (منها «جزئي») وعلامات متفرقة. هذا القسم يحسب لكل حجز حالته
// بتعريف v2 من بياناته الحالية، ويبيّن الحجوزات التي سيتغيّر وصفها أو التي تخالف قواعد v2.
// قراءة فقط: لا يتغيّر أي حجز ولا أي رقم في الشاشات — التبديل قرار المالك بعد مراجعة الفرق.

// BookingStateV2SQL حالة الحجز بتعريف v2 (نص عربي). q = اسم جدول الحجز في الاستعلام.
//   - «مثبّت» يحتاج ليدراً وموعداً (القاعدة ٣.١)؛ المثبّت مع الزبون بلا كادر أو موعد يبقى «جديد».
//   - «بالشغل» يشمل «جزئي» (v2 لا تعرف الجزئي: الحجز يبقى بالشغل حتى يُنجز).
//   - «مسكّر» = منجز وأوراقه كاملة (القاعدة ٥.٢): فاتورة غير مسحوبة وغير مسودة، وتقرير عمل.
//     العمل الداخلي لا فاتورة عليه، فيكفيه التقرير.
func BookingStateV2SQL(q string) string {
	return `CASE ` + q + `.status::text
		WHEN 'CANCELLED' THEN 'ملغي'
		WHEN 'WAITING' THEN 'بانتظار الزبون'
		WHEN 'PENDING' THEN 'جديد'
		WHEN 'CONFIRMED' THEN CASE WHEN ` + q + `."scheduledAt" IS NOT NULL AND ` + repository.BookingLeaderSQL(q) + ` IS NOT NULL
			THEN 'مثبّت' ELSE 'جديد' END
		WHEN 'IN_PROGRESS' THEN 'بالشغل'
		WHEN 'PARTIAL' THEN 'بالشغل'
		WHEN 'COMPLETED' THEN CASE WHEN ` + bookingPaperDoneV2SQL(q) + ` THEN 'مسكّر' ELSE 'منجز' END
		ELSE ` + q + `.status::text END`
}

func bookingPaperDoneV2SQL(q string) string {
	return `(EXISTS (SELECT 1 FROM "WorkReport" w WHERE w."bookingId" = ` + q + `.id)
		AND (` + q + `."bookingType"::text = 'INTERNAL' OR EXISTS (SELECT 1 FROM "LeaderInvoice" li
			WHERE li."bookingId" = ` + q + `.id AND li."revokedAt" IS NULL AND li.status <> 'DRAFT')))`
}

// v2StateOrder ترتيب الحالات كما في القاعدة ١.١.
var v2StateOrder = []string{"جديد", "بانتظار الزبون", "مثبّت", "بالشغل", "منجز", "مسكّر", "ملغي"}

// bookingStatesV2 قسم «فحص الأرقام»: توزيع الحجوزات على حالات v2، وما سيختلف.
func (s *MoneyAuditService) bookingStatesV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 حالات الحجز بتعريف البناء الجديد (مقارنة فقط)"}

	type row struct {
		State string `db:"state"`
		N     int    `db:"n"`
	}
	var rows []row
	dist := AuditCheck{Key: "bk_v2_states", Title: "توزيع الحجوزات الحالية على حالات البناء الجديد",
		Why: "في البناء الجديد للحجز حالة واحدة فقط من سبع، ومنها تُحسب كل القوائم، فيظهر الرقم نفسه في كل شاشة. الأرشيف غير محسوب. لا يتغيّر أي حجز قبل موافقتك.",
		OK:  true}
	if err := s.db.Select(&rows, `SELECT `+BookingStateV2SQL("b")+` AS state, count(*)::int AS n
		FROM "Booking" b WHERE b."archivedAt" IS NULL GROUP BY 1`); err != nil {
		dist.OK, dist.Count, dist.Value = false, 1, "تعذر الحساب: "+err.Error()
	} else {
		got := map[string]int{}
		for _, r := range rows {
			got[r.State] = r.N
		}
		parts := []string{}
		for _, st := range v2StateOrder {
			parts = append(parts, fmt.Sprintf("%s %d", st, got[st]))
			delete(got, st)
		}
		for st, n := range got { // قيمة غير متوقعة — تظهر ولا تختفي
			parts = append(parts, fmt.Sprintf("⚠️ %s %d", st, n))
			dist.Warn = true
		}
		dist.Value = strings.Join(parts, " · ")
	}
	sec.Checks = append(sec.Checks, dist)

	// معلومة: «مثبّت» اليوم ويُحسب «جديداً» في v2 — الوصف يتغيّر، والحجز نفسه لا.
	c := check("bk_v2_confirmed_unready", "حجوزات «مثبّتة» اليوم وتُحسب «جديدة» في البناء الجديد",
		"قاعدة البناء الجديد ٣.١: التثبيت يحتاج ليدراً وموعداً. هذه ثُبّتت مع الزبون وينقصها أحدهما، فتظهر «جديدة» حتى يكتمل التنسيق.",
		s.list(`SELECT b.code AS ref, concat_ws(' و', CASE WHEN b."scheduledAt" IS NULL THEN 'بلا موعد' END,
				CASE WHEN `+repository.BookingLeaderSQL("b")+` IS NULL THEN 'بلا ليدر' END) AS label,
				0::float8 AS amount, to_char(COALESCE(b."confirmedAt", b."createdAt"), 'YYYY-MM-DD') AS date
			FROM "Booking" b WHERE b."archivedAt" IS NULL AND b.status = 'CONFIRMED'
			  AND (b."scheduledAt" IS NULL OR `+repository.BookingLeaderSQL("b")+` IS NULL)
			ORDER BY COALESCE(b."confirmedAt", b."createdAt")`))
	c.Warn, c.OK = !c.OK, true
	sec.Checks = append(sec.Checks, c)

	// مخالفة: v2 ٤.٤ «ما يبدي حجز بلا ليدر».
	sec.Checks = append(sec.Checks, check("bk_v2_work_no_leader", "حجوزات قيد التنفيذ بلا ليدر",
		"قاعدة البناء الجديد ٤.٤: لا يبدأ حجز بلا ليدر. هذه بدأت ولا ليدر عليها، فلا يُعرف من يسجّل مراحلها وتقريرها.",
		s.list(`SELECT b.code AS ref, CASE b.status::text WHEN 'PARTIAL' THEN 'جزئي' ELSE 'قيد التنفيذ' END AS label,
				0::float8 AS amount, to_char(COALESCE(b."startedAt", b."createdAt"), 'YYYY-MM-DD') AS date
			FROM "Booking" b WHERE b."archivedAt" IS NULL AND b.status IN ('IN_PROGRESS', 'PARTIAL')
			  AND `+repository.BookingLeaderSQL("b")+` IS NULL
			ORDER BY COALESCE(b."startedAt", b."createdAt")`)))

	// مخالفة ضمن الفترة: v2 ٥.١ «منجز» يحتاج تقرير العمل.
	sec.Checks = append(sec.Checks, check("bk_v2_done_no_report", "حجوزات أُنجزت في الفترة بلا تقرير عمل",
		"قاعدة البناء الجديد ٥.١: لا يُقبل «تم» بلا تقرير العمل. هذه أُنجزت بلا تقرير، فلن تصل إلى «مسكّر» حتى يُكتب.",
		s.list(`SELECT b.code AS ref, COALESCE(sv.name, 'بلا خدمة') AS label, `+repository.RevenueAmountSQL("b")+`::float8 AS amount,
				to_char(b."completedAt", 'YYYY-MM-DD') AS date
			FROM "Booking" b LEFT JOIN "Service" sv ON sv.id = b."serviceId"
			WHERE b."archivedAt" IS NULL AND b.status = 'COMPLETED' AND b."completedAt" >= $1 AND b."completedAt" < $2
			  AND NOT EXISTS (SELECT 1 FROM "WorkReport" w WHERE w."bookingId" = b.id)
			ORDER BY b."completedAt"`, from, to)))

	// معلومة: «جزئي» غير موجود في v2.
	p := check("bk_v2_partial", "حجوزات «جزئية» تُحسب «بالشغل» في البناء الجديد",
		"البناء الجديد لا يعرف حالة «جزئي»: الحجز يبقى «بالشغل» حتى يُنجز، والزيارة التالية موعد داخله.",
		s.list(`SELECT b.code AS ref, 'جزئي' AS label, 0::float8 AS amount,
				to_char(COALESCE(b."lastPartialAt", b."startedAt", b."createdAt"), 'YYYY-MM-DD') AS date
			FROM "Booking" b WHERE b."archivedAt" IS NULL AND b.status = 'PARTIAL'
			ORDER BY COALESCE(b."lastPartialAt", b."startedAt", b."createdAt")`))
	p.Warn, p.OK = !p.OK, true
	sec.Checks = append(sec.Checks, p)
	return sec
}
