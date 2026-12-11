package service

import (
	"time"
)

// ═══ المرحلة ٦ط من البناء على v2 (12-11): كتالوج الخدمات بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/SERVICES.md (v2، معتمدة 12-03):
//   - ١.١ الخدمة مصدر الحجز: كل حجز بخدمة واحدة على الأقل.
//   - ٢.٢ الخدمة تنربط بمهارات حتى الحجز يقترح الفني الي عنده المهارة.
//   - ٢.٥ مسؤول الخدمة (GPS والداش كام): الفاتورة والتقرير عليه — فلازم يكون إلها مسؤول.
//   - ٢.٦ نوع الخدمة مؤشَّر دائماً (بالقديم الـGPS ما چانت مؤشّرة فقواعد ورقها ما انطبقت — غلط).
// قراءة فقط: لا تتغيّر خدمة ولا حجز.

// servicesV2 قسم «فحص الأرقام»: ما يخالف قواعد كتالوج الخدمات في البناء الجديد.
func (s *MoneyAuditService) servicesV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 الخدمات بقواعد البناء الجديد (مقارنة فقط)"}

	// ٢.٦ — خدمة GPS أو داش كام بلا نوع مؤشَّر (الحالة الآن)
	sec.Checks = append(sec.Checks, check("svc_v2_kind_unmarked", "خدمات GPS أو داش كام بلا نوع مؤشَّر",
		"قاعدة البناء الجديد ٢.٦: نوع الخدمة مؤشَّر دائماً، وإلا فقواعد الأوراق ومسؤول الخدمة لا تنطبق على حجوزاتها. هذه أسماؤها GPS أو داش كام ونوعها فارغ (الحالة الآن، لا تتبع الفترة).",
		s.list(`SELECT sv.name AS ref, 'القسم: ' || sv.division AS label, 0::float8 AS amount,
				to_char(sv."createdAt", 'YYYY-MM-DD') AS date
			FROM "Service" sv
			WHERE NULLIF(btrim(COALESCE(sv."serviceKind", '')), '') IS NULL
			  AND (sv.name ~* '(gps|dash)' OR sv.name ~ '(جي ?بي ?اس|داش)')
			ORDER BY sv.name`)))

	// ٢.٥ — خدمة ورقها على مسؤولها وبلا مسؤول (الحالة الآن)
	sec.Checks = append(sec.Checks, check("svc_v2_paperwork_no_manager", "خدمات أوراقها على المسؤول وليس لها مسؤول",
		"قاعدة البناء الجديد ٢.٥: الخدمة التي فاتورتها وتقريرها على مسؤولها (GPS والداش كام) يجب أن يكون لها مسؤول فعّال، وإلا فلا أحد يتولّى أوراقها. الحالة الآن.",
		s.list(`SELECT sv.name AS ref, COALESCE(sv."serviceKind", '—') AS label, 0::float8 AS amount,
				to_char(sv."createdAt", 'YYYY-MM-DD') AS date
			FROM "Service" sv
			WHERE sv."managerHandlesPaperwork"
			  AND NOT EXISTS (SELECT 1 FROM "ServiceManager" m
				JOIN "Employee" e ON e.id = m."employeeId" AND e.status::text = 'ACTIVE'
				WHERE m."serviceId" = sv.id)
			ORDER BY sv.name`)))

	// ٢.٢ — خدمة بلا أي مهارة (الحالة الآن)
	n := check("svc_v2_no_skill", "خدمات غير مربوطة بأي مهارة",
		"قاعدة البناء الجديد ٢.٢: تُربط الخدمة بمهارات، ويقترح الحجز الفني الذي يملك المهارة. هذه بلا مهارة، فلا اقتراح لها. الرقم عدد حجوزاتها في الفترة.",
		s.list(`SELECT sv.name AS ref, 'القسم: ' || sv.division AS label,
				(SELECT count(*) FROM "Booking" b WHERE b."serviceId" = sv.id
				   AND b."createdAt" >= ($1 AT TIME ZONE 'UTC') AND b."createdAt" < ($2 AT TIME ZONE 'UTC'))::float8 AS amount,
				to_char(sv."createdAt", 'YYYY-MM-DD') AS date
			FROM "Service" sv
			WHERE NOT EXISTS (SELECT 1 FROM "Skill" k WHERE k."serviceId" = sv.id)
			ORDER BY 3 DESC, sv.name`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ١.١ — حجز بلا خدمة
	sec.Checks = append(sec.Checks, check("svc_v2_booking_no_service", "حجوزات بلا خدمة",
		"قاعدة البناء الجديد ١.١: الخدمة مصدر الحجز، وكل حجز بخدمة واحدة على الأقل (منها مدته ووقت التزامه وفاتورته). هذه حجوزات أُنشئت في الفترة بلا أي خدمة.",
		s.list(`SELECT b.code AS ref, COALESCE(NULLIF(btrim(c.name), ''), '—') || ' · ' || b.status::text AS label,
				0::float8 AS amount, to_char(b."createdAt", 'YYYY-MM-DD') AS date
			FROM "Booking" b
			LEFT JOIN "Customer" c ON c.id = b."customerId"
			WHERE b."createdAt" >= ($1 AT TIME ZONE 'UTC') AND b."createdAt" < ($2 AT TIME ZONE 'UTC')
			  AND b."serviceId" IS NULL
			  AND NOT EXISTS (SELECT 1 FROM "BookingService" bs WHERE bs."bookingId" = b.id)
			ORDER BY b."createdAt"`, from, to)))

	return sec
}
