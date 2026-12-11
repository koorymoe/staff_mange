package service

import (
	"time"

	"staffmange-api/internal/model"
)

// ═══ المرحلة ٦ز من البناء على v2 (12-11): اشتراكات الـGPS بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/GPS.md (v2، المرحلة أ انبنت عليها):
//   - ١.١ زبون الـGPS هو زبون النظام نفسه — الرقم المكرر بين الجدولين يطلع بـ«طلب دمج».
//   - ٢.٢ التسليم يكون ويا رقم الجهاز (التسليم = بداية الاشتراك).
//   - ٤.١ و٤.٤ المنتهي أكثر من ٤٠ يوماً بلا اتصال «مستحق الاتصال»، والحالة يحسبها الفاحص الدوري
//     ويُشعِر — الحالي لا يحسبها إلا عند فتح الصفحة.
//   - ٤.٢ «ما يريد» + ٤٠ يوماً ثانية = الشريحة تحتاج حرقاً (الحالي يؤشّرها عند فتح الصفحة فقط).
// قراءة فقط: لا يتغيّر طلب ولا شريحة.

// gpsV2 قسم «فحص الأرقام»: ما يخالف قواعد اشتراكات الـGPS في البناء الجديد.
func (s *MoneyAuditService) gpsV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 اشتراكات الـGPS بقواعد البناء الجديد (مقارنة فقط)"}

	// ٢.٢ — تسليم بلا رقم جهاز
	sec.Checks = append(sec.Checks, check("gps_v2_delivered_no_number", "أجهزة سُلّمت بلا رقم جهاز",
		"قاعدة البناء الجديد ٢.٢: مسؤول الـGPS يكمّل «فحص ← تفعيل ← تسليم» ويا رقم الجهاز، والتسليم بداية الاشتراك. هذه سُلّمت في الفترة بلا رقم، فلا يمكن متابعتها ولا تجديدها.",
		s.list(`SELECT COALESCE(NULLIF(btrim(c."fullName"), ''), '—') AS ref,
				'سجّله: ' || COALESCE(e.name, '—') || ' · ' || d."subscriptionType"::text AS label,
				0::float8 AS amount, to_char(d."deliveredAt", 'YYYY-MM-DD') AS date
			FROM "GpsDeviceRequest" d
			LEFT JOIN "GpsCustomer" c ON c.id = d."customerId"
			LEFT JOIN "Employee" e ON e.id = d."employeeId"
			WHERE d.status = 'DELIVERED' AND NULLIF(btrim(COALESCE(d."gpsNumber", '')), '') IS NULL
			  AND d."deliveredAt" >= ($1 AT TIME ZONE 'UTC') AND d."deliveredAt" < ($2 AT TIME ZONE 'UTC')
			ORDER BY d."deliveredAt"`, from, to)))

	// ٤.١ و٤.٤ — منتهٍ أكثر من ٤٠ يوماً ولم يتصل به أحد (الحالة الآن)
	n := check("gps_v2_call_due", "اشتراكات منتهية أكثر من ٤٠ يوماً بلا اتصال",
		"قاعدة البناء الجديد ٤.١ و٤.٤: بعد ٤٠ يوم سماح يصير الاشتراك «مستحق الاتصال»، والفاحص الدوري يُشعر مسؤول الـGPS والجودة. هذه لم يُتصل بها بعد (الحالة الآن، لا تتبع الفترة). الرقم أيام منذ الانتهاء.",
		s.list(`SELECT COALESCE(NULLIF(btrim(c."fullName"), ''), '—') AS ref,
				COALESCE('رقم الجهاز: ' || NULLIF(btrim(d."gpsNumber"), ''), 'بلا رقم جهاز') AS label,
				(baghdad_today() - baghdad_date(d."subscriptionEnd"))::float8 AS amount,
				to_char(d."subscriptionEnd", 'YYYY-MM-DD') AS date
			FROM "GpsDeviceRequest" d
			LEFT JOIN "GpsCustomer" c ON c.id = d."customerId"
			LEFT JOIN "SimCard" sc ON sc.id = d."simCardId"
			WHERE d.status = 'DELIVERED' AND d."subscriptionEnd" IS NOT NULL
			  AND (baghdad_today() - baghdad_date(d."subscriptionEnd")) >= $1
			  AND COALESCE(sc.status::text, '') <> 'BURNED'
			  AND NOT EXISTS (SELECT 1 FROM "GpsRenewalFollowUp" f WHERE f."deviceRequestId" = d.id)
			ORDER BY d."subscriptionEnd"`, model.GpsFollowUpCallAfter))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٤.٢ و٤.٤ — شريحة بلغت مرحلة الحرق ولم تُؤشَّر (الحالة الآن)
	n = check("gps_v2_burn_unmarked", "شرائح بلغت مرحلة الحرق ولم تُؤشَّر",
		"قاعدة البناء الجديد ٤.٢ و٤.٤: «ما يريد» ثم ٤٠ يوماً من مكالمة الرفض = الشريحة تحتاج حرقاً، والفاحص الدوري يؤشّرها وحده. النظام الحالي لا يؤشّرها إلا حين يفتح أحد صفحة المتابعة. الرقم أيام منذ مكالمة الرفض.",
		s.list(`SELECT sc."simNumber" AS ref, COALESCE(NULLIF(btrim(c."fullName"), ''), '—') AS label,
				(baghdad_today() - baghdad_date(f."calledAt"))::float8 AS amount, to_char(f."calledAt", 'YYYY-MM-DD') AS date
			FROM "GpsDeviceRequest" d
			JOIN "SimCard" sc ON sc.id = d."simCardId"
			LEFT JOIN "GpsCustomer" c ON c.id = d."customerId"
			JOIN LATERAL (SELECT outcome, "calledAt" FROM "GpsRenewalFollowUp"
				WHERE "deviceRequestId" = d.id ORDER BY "calledAt" DESC LIMIT 1) f ON true
			WHERE sc.status = 'IN_USE' AND d."subscriptionEnd" IS NOT NULL
			  AND f.outcome = $2 AND (baghdad_today() - baghdad_date(f."calledAt")) >= $1
			ORDER BY f."calledAt"`, model.GpsFollowUpCallAfter, model.FollowUpOutcomeRefused))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ١.١ — زبون الـGPS موجود أيضاً بزبائن النظام (الحالة الآن)
	n = check("gps_v2_customer_twice", "زبائن GPS مسجّلون أيضاً بزبائن النظام",
		"قاعدة البناء الجديد ١.١: زبون الـGPS هو زبون النظام نفسه (جدول واحد)، والرقم المكرر يطلع بـ«طلب دمج». هؤلاء مسجّلون بالجدولين بالرقم نفسه (الحالة الآن، لا تتبع الفترة).",
		s.list(`SELECT COALESCE(NULLIF(btrim(g."fullName"), ''), '—') AS ref,
				'بزبائن النظام: ' || cu.name AS label, 0::float8 AS amount, to_char(g."createdAt", 'YYYY-MM-DD') AS date
			FROM "GpsCustomer" g
			JOIN LATERAL (SELECT x.name FROM "Customer" x
				WHERE phone_norm(x.phone) = phone_norm(g.phone) AND phone_norm(g.phone) <> '' LIMIT 1) cu ON true
			ORDER BY g."createdAt"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
