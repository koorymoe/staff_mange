package service

import "time"

// ═══ المرحلة ٦هـ من البناء على v2 (12-11): المشتريات والعُدد بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/INVENTORY.md (v2، معتمدة من دازاي 12-03):
//   - ٣.٢ و٣.١٠ شراء فوق حد العرضين (من الصفحة، 500,000 افتراضياً) يحتاج عرض مورد ثانٍ.
//   - ٣.٨ الموافقة قبل الشراء، ومن غير المشتري نفسه.
//   - ٣.١٤ تقييم المورد إجباري مع «تم» — فالشراء يحتاج مورداً معروفاً.
//   - ٤.١ طلبات الأدوات المعلّقة أكثر من ٣ أيام تُذكَّر.
// قراءة فقط: لا يتغيّر طلب ولا شراء.

const toolRequestStaleDaysV2 = 3

// procurementV2 قسم «فحص الأرقام»: ما يخالف قواعد المشتريات والعُدد في البناء الجديد.
func (s *MoneyAuditService) procurementV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 المشتريات والعُدد بقواعد البناء الجديد (مقارنة فقط)"}
	done := `FROM "ProcurementRequest" p LEFT JOIN "Employee" e ON e.id = p."fulfilledById"
		WHERE p.status = 'FULFILLED' AND p."fulfilledAt" >= ($1 AT TIME ZONE 'UTC') AND p."fulfilledAt" < ($2 AT TIME ZONE 'UTC')`

	// ٣.٢ و٣.١٠ — فوق حد العرضين بلا عرض من مورد ثانٍ
	sec.Checks = append(sec.Checks, check("pur_v2_two_quotes", "مشتريات فوق حد العرضين بلا عرض مورد ثانٍ",
		"قاعدة البناء الجديد ٣.٢ و٣.١٠ (والنظام الحالي أيضاً): الشراء الذي يتجاوز مجموعه حد العرضين المحدد في إعدادات الشراء يحتاج عرضاً من مورد ثانٍ على الطلب نفسه.",
		s.list(`SELECT p.code AS ref, 'اشترى: ' || COALESCE(e.name, '—') || ' · عروض من ' ||
				(SELECT count(DISTINCT q."supplierId") FROM "ProcurementQuote" q WHERE q."procurementId" = p.id) || ' مورد' AS label,
				COALESCE(p."totalCost", 0)::float8 AS amount, to_char(p."fulfilledAt", 'YYYY-MM-DD') AS date
			`+done+`
			  AND COALESCE(p."totalCost", 0) > COALESCE((SELECT "quoteThreshold" FROM "PurchasePolicy" WHERE id = 1), 500000)
			  AND (SELECT count(DISTINCT q."supplierId") FROM "ProcurementQuote" q WHERE q."procurementId" = p.id) < 2
			ORDER BY p."fulfilledAt"`, from, to)))

	// ٣.٨ — اشتُري بلا موافقة سابقة من شخص آخر
	n := check("pur_v2_no_prior_approval", "مشتريات بلا موافقة قبل الشراء",
		"قاعدة البناء الجديد ٣.٨: الدورة «الطالب يرفع ← المشتريات تسعّر ← الموافقة ← الشراء». هذه الطلبات أُغلقت بـ«تم» دون أن يوافق عليها أحد قبلها، فسجّل النظام الحالي المشتري نفسه موافقاً.",
		s.list(`SELECT p.code AS ref, 'اشترى ووافق: ' || COALESCE(e.name, '—') AS label,
				COALESCE(p."totalCost", 0)::float8 AS amount, to_char(p."fulfilledAt", 'YYYY-MM-DD') AS date
			`+done+`
			  AND p."decidedAt" = p."fulfilledAt" AND p."decidedById" IS NOT DISTINCT FROM p."fulfilledById"
			ORDER BY p."fulfilledAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٣.١٤ — شراء بلا مورد: لا يمكن تقييم المورد معه
	n = check("pur_v2_no_supplier", "مشتريات بلا مورد مسجّل",
		"قاعدة البناء الجديد ٣.١٤: تقييم المورد إجباري مع «تم»، والشراء لا يُغلق بلا تقييم. هذه الطلبات أُغلقت بلا مورد، فلا يمكن تقييمها.",
		s.list(`SELECT p.code AS ref, 'اشترى: ' || COALESCE(e.name, '—') AS label,
				COALESCE(p."totalCost", 0)::float8 AS amount, to_char(p."fulfilledAt", 'YYYY-MM-DD') AS date
			`+done+` AND p."supplierId" IS NULL
			ORDER BY p."fulfilledAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٤.١ — طلبات أدوات معلّقة أكثر من ٣ أيام (حالة الآن، بلا فترة)
	sec.Checks = append(sec.Checks, check("tools_v2_stale_requests", "طلبات أدوات معلّقة أكثر من ٣ أيام",
		"قاعدة البناء الجديد ٤.١: طلب الأداة المعلّق أكثر من ثلاثة أيام يُذكَّر به أعضاء المخزن يومياً. هذه معلّقة الآن (لا تتبع الفترة).",
		s.list(`SELECT e.name AS ref, COALESCE(NULLIF(btrim(t.reason), ''), 'بلا سبب') || ' · معلّق منذ ' ||
				(baghdad_today() - (t."requestedAt" AT TIME ZONE 'UTC' AT TIME ZONE 'Asia/Baghdad')::date) || ' يوم' AS label,
				0::float8 AS amount, to_char(t."requestedAt", 'YYYY-MM-DD') AS date
			FROM "ToolRequest" t JOIN "Employee" e ON e.id = t."employeeId"
			WHERE t.status = 'PENDING' AND t."requestedAt" < (now() AT TIME ZONE 'UTC') - make_interval(days => $1)
			ORDER BY t."requestedAt"`, toolRequestStaleDaysV2)))

	// ١.٥ — تسليم عهدة ينتظر تدقيق عضو المخزن أكثر من يومين (حالة الآن، بلا فترة)
	n = check("tools_v2_return_unverified", "تسليم عُهد ينتظر التدقيق أكثر من يومين",
		"قاعدة البناء الجديد ١.٥: الموظف يسلّم الأداة بصورة، وعضو المخزن يدقّق: صحيح فترجع للمخزن، أو غير صحيح فترجع لعهدته. هذه سُلّمت ولم تُدقَّق بعد، فتبقى بعهدة الموظف (الحالة الآن). الرقم أيام الانتظار.",
		s.list(`SELECT e.name AS ref, COALESCE(NULLIF(btrim(t.description), ''), COALESCE(t."toolId", '—')) AS label,
				(baghdad_today() - (t."returnRequestedAt" AT TIME ZONE 'Asia/Baghdad')::date)::float8 AS amount,
				to_char(t."returnRequestedAt" AT TIME ZONE 'Asia/Baghdad', 'YYYY-MM-DD') AS date
			FROM "ToolRequest" t JOIN "Employee" e ON e.id = t."employeeId"
			WHERE t.status = 'APPROVED' AND t."returnedAt" IS NULL AND t."returnRequestedAt" IS NOT NULL
			  AND t."returnRequestedAt" < now() - interval '2 days'
			ORDER BY t."returnRequestedAt"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
