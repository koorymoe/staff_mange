package service

import "time"

// ═══ المرحلة ٦و من البناء على v2 (12-11): السيارات بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/FLEET.md (v2، قُبلت بالنظام 12-08):
//   - ٢.٤ عداد البداية أقل من آخر عداد للسيارة يُرفض (الحالي ينبّه فقط).
//   - ٢.٥ المشوار فوق ٢٠٠٠ كم يُرفض، والمفتوح فوق ٢٤ ساعة تنبيه.
//   - ٢.٦ المشوار بلا حجز موافق يمشي مع تنبيه للمراقب.
//   - ٣.٢ صورة وصل الوقود إلزامية (الحالي اختيارية).
//   - ٣.٣ تعبئة أغلى بـ٤٠٪ من معدل آخر ٥ تعبئات للسيارة نفسها تنبيه.
//   - ١.٣ و١.٤ ورق منتهٍ لسيارة فعّالة، وإجازة سوق منتهية لسائق مخوّل (الحالة الآن).
// قراءة فقط: لا يتغيّر مشوار ولا سجل.

const (
	fleetMaxTripKmV2     = 2000
	fleetOpenTripHoursV2 = 24
	fleetFuelSpikeV2     = 1.4
)

// fleetV2 قسم «فحص الأرقام»: ما يخالف قواعد السيارات في البناء الجديد.
func (s *MoneyAuditService) fleetV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 السيارات بقواعد البناء الجديد (مقارنة فقط)"}
	inPeriod := `m."startedAt" >= ($1 AT TIME ZONE 'UTC') AND m."startedAt" < ($2 AT TIME ZONE 'UTC')`

	// ٢.٤ — العداد رجع إلى الوراء
	sec.Checks = append(sec.Checks, check("fleet_v2_odometer_back", "مشاوير بدأت بعداد أقل من عداد نهاية المشوار السابق",
		"قاعدة البناء الجديد ٢.٤: عداد البداية الأقل من آخر عداد للسيارة يُرفض. النظام الحالي يقبله وينبّه فقط، فهذه المشاوير كانت ستُرفض.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref,
				'السائق: ' || COALESCE(e.name, '—') || ' · بدأ بـ' || m."startOdometer" || ' والسابق انتهى بـ' || prev.end_odo AS label,
				(prev.end_odo - m."startOdometer")::float8 AS amount, to_char(m."startedAt", 'YYYY-MM-DD') AS date
			FROM "VehicleMission" m
			JOIN "Vehicle" v ON v.id = m."vehicleId"
			LEFT JOIN "Employee" e ON e.id = m."driverId"
			CROSS JOIN LATERAL (SELECT p."endOdometer" AS end_odo FROM "VehicleMission" p
				WHERE p."vehicleId" = m."vehicleId" AND p.id <> m.id AND p."endOdometer" IS NOT NULL AND p."startedAt" < m."startedAt"
				ORDER BY p."startedAt" DESC LIMIT 1) prev
			WHERE `+inPeriod+` AND m.status <> 'CANCELLED' AND m."startOdometer" < prev.end_odo
			ORDER BY m."startedAt"`, from, to)))

	// ٢.٥ — مشوار أطول من الحد
	sec.Checks = append(sec.Checks, check("fleet_v2_long_trip", "مشاوير أطول من ٢٠٠٠ كم",
		"قاعدة البناء الجديد ٢.٥: المشوار الواحد فوق ٢٠٠٠ كم يُرفض عند الإغلاق (غالباً خطأ في كتابة العداد). النظام الحالي يقبله. الرقم بالكيلومتر.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, 'السائق: ' || COALESCE(e.name, '—') || ' · ' || m.destination AS label,
				COALESCE(m."distanceKm", m."endOdometer" - m."startOdometer")::float8 AS amount, to_char(m."startedAt", 'YYYY-MM-DD') AS date
			FROM "VehicleMission" m JOIN "Vehicle" v ON v.id = m."vehicleId" LEFT JOIN "Employee" e ON e.id = m."driverId"
			WHERE `+inPeriod+` AND m."endOdometer" IS NOT NULL
			  AND COALESCE(m."distanceKm", m."endOdometer" - m."startOdometer") > $3
			ORDER BY m."startedAt"`, from, to, fleetMaxTripKmV2)))

	// ٢.٥ — مشوار مفتوح أكثر من ٢٤ ساعة (الحالة الآن)
	n := check("fleet_v2_open_trip", "مشاوير مفتوحة أكثر من ٢٤ ساعة",
		"قاعدة البناء الجديد ٢.٥: المشوار المفتوح أكثر من ٢٤ ساعة يُنبَّه عليه. هذه مفتوحة الآن (لا تتبع الفترة). الرقم بالساعات.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, 'السائق: ' || COALESCE(e.name, '—') || ' · ' || m.destination AS label,
				floor(extract(epoch FROM (now() AT TIME ZONE 'UTC') - m."startedAt") / 3600)::float8 AS amount,
				to_char(m."startedAt", 'YYYY-MM-DD') AS date
			FROM "VehicleMission" m JOIN "Vehicle" v ON v.id = m."vehicleId" LEFT JOIN "Employee" e ON e.id = m."driverId"
			WHERE m."endedAt" IS NULL AND m.status <> 'CANCELLED'
			  AND m."startedAt" < (now() AT TIME ZONE 'UTC') - make_interval(hours => $1)
			ORDER BY m."startedAt"`, fleetOpenTripHoursV2))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٢.٦ — مشوار بلا حجز موافق يغطي وقته
	n = check("fleet_v2_no_booking", "مشاوير بلا حجز موافق",
		"قاعدة البناء الجديد ٢.٦: المشوار بلا حجز موافق على السيارة نفسها في وقته يمشي، لكن يُنبَّه المراقب.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, 'السائق: ' || COALESCE(e.name, '—') || ' · ' || m.purpose AS label,
				0::float8 AS amount, to_char(m."startedAt", 'YYYY-MM-DD') AS date
			FROM "VehicleMission" m JOIN "Vehicle" v ON v.id = m."vehicleId" LEFT JOIN "Employee" e ON e.id = m."driverId"
			WHERE `+inPeriod+` AND m.status <> 'CANCELLED'
			  AND NOT EXISTS (SELECT 1 FROM "VehicleBooking" b WHERE b."vehicleId" = m."vehicleId" AND b.status = 'APPROVED'
				AND m."startedAt" >= b."startAt" - interval '1 hour' AND m."startedAt" <= b."endAt")
			ORDER BY m."startedAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	fuel := `FROM "VehicleLog" l JOIN "Vehicle" v ON v.id = l."vehicleId"
		LEFT JOIN "Employee" e ON e.id = COALESCE(l."filledByEmployeeId", l."recordedById")
		WHERE l.type = 'FUEL' AND l."performedAt" >= ($1 AT TIME ZONE 'UTC') AND l."performedAt" < ($2 AT TIME ZONE 'UTC')`

	// ٣.٢ — وقود بلا صورة وصل
	sec.Checks = append(sec.Checks, check("fleet_v2_fuel_no_receipt", "تعبئات وقود بلا صورة وصل",
		"قاعدة البناء الجديد ٣.٢: صورة وصل الوقود إلزامية، والتعبئة بلاها لا تُحفظ. النظام الحالي يجعلها اختيارية.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, 'عبّأ: ' || COALESCE(e.name, '—') ||
				COALESCE(' · ' || NULLIF(btrim(l."stationName"), ''), '') AS label,
				COALESCE(l.cost, 0)::float8 AS amount, to_char(l."performedAt", 'YYYY-MM-DD') AS date
			`+fuel+` AND NULLIF(btrim(COALESCE(l."receiptPhotoBase64", '')), '') IS NULL
			ORDER BY l."performedAt"`, from, to)))

	// ٣.٣ — تعبئة أغلى بـ٤٠٪ من معدل آخر ٥ تعبئات للسيارة
	n = check("fleet_v2_fuel_spike", "تعبئات أغلى بـ٤٠٪ من معدل السيارة",
		"قاعدة البناء الجديد ٣.٣: كلفة التعبئة الأعلى بـ٤٠٪ من معدل آخر خمس تعبئات للسيارة نفسها تُنبِّه المراقب.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, 'عبّأ: ' || COALESCE(e.name, '—') || ' · المعدل ' ||
				to_char(round(prev.avg_cost), 'FM999,999,999') AS label,
				l.cost::float8 AS amount, to_char(l."performedAt", 'YYYY-MM-DD') AS date
			FROM "VehicleLog" l JOIN "Vehicle" v ON v.id = l."vehicleId"
			LEFT JOIN "Employee" e ON e.id = COALESCE(l."filledByEmployeeId", l."recordedById")
			CROSS JOIN LATERAL (SELECT avg(x.cost) AS avg_cost, count(*) AS n FROM (SELECT p.cost FROM "VehicleLog" p
				WHERE p."vehicleId" = l."vehicleId" AND p.type = 'FUEL' AND p.cost > 0 AND p."performedAt" < l."performedAt"
				ORDER BY p."performedAt" DESC LIMIT 5) x) prev
			WHERE l.type = 'FUEL' AND l."performedAt" >= ($1 AT TIME ZONE 'UTC') AND l."performedAt" < ($2 AT TIME ZONE 'UTC')
			  AND prev.n >= 3 AND l.cost > prev.avg_cost * $3
			ORDER BY l."performedAt"`, from, to, fleetFuelSpikeV2))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ١.٣ — ورق منتهٍ لسيارة فعّالة (الحالة الآن)
	n = check("fleet_v2_docs_expired", "ورق منتهٍ لسيارات فعّالة",
		"قاعدة البناء الجديد ١.٣: الورقة المنتهية (تأمين، سنوية، فحص…) لسيارة فعّالة تظهر بالأحمر. هذه منتهية الآن (لا تتبع الفترة). الرقم أيام منذ الانتهاء.",
		s.list(`SELECT v.name || ' · ' || v."plateNumber" AS ref, d."documentType" || COALESCE(' · ' || NULLIF(btrim(d."documentNumber"), ''), '') AS label,
				(baghdad_today() - (d."expiryDate" AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')::date)::float8 AS amount,
				to_char(d."expiryDate", 'YYYY-MM-DD') AS date
			FROM "VehicleDocument" d JOIN "Vehicle" v ON v.id = d."vehicleId"
			WHERE v."isActive" AND d."expiryDate" IS NOT NULL
			  AND (d."expiryDate" AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')::date < baghdad_today()
			  AND NOT EXISTS (SELECT 1 FROM "VehicleDocument" n2 WHERE n2."vehicleId" = d."vehicleId" AND n2."documentType" = d."documentType"
				AND n2."expiryDate" > d."expiryDate")
			ORDER BY d."expiryDate"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ١.٤ — سائق مخوّل إجازته منتهية (الحالة الآن)
	n = check("fleet_v2_license_expired", "سائقون مخوّلون بإجازة سوق منتهية",
		"قاعدة البناء الجديد ١.٤: إجازة السوق المنتهية لسائق مخوّل تُنبِّه المراقب. هذه منتهية الآن (لا تتبع الفترة). الرقم أيام منذ الانتهاء.",
		s.list(`SELECT e.name AS ref, 'إجازة: ' || COALESCE(NULLIF(btrim(dr."licenseNumber"), ''), '—') AS label,
				(baghdad_today() - dr."licenseExpiry")::float8 AS amount, to_char(dr."licenseExpiry", 'YYYY-MM-DD') AS date
			FROM "VehicleDriver" dr JOIN "Employee" e ON e.id = dr."employeeId"
			WHERE dr.authorized AND dr."licenseExpiry" IS NOT NULL AND dr."licenseExpiry" < baghdad_today()
			  AND e.status::text = 'ACTIVE'
			ORDER BY dr."licenseExpiry"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
