package service

import (
	"time"
)

// ═══ المرحلة ٦ح من البناء على v2 (12-11): عروض الأسعار بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/QUOTATIONS.md (v2، معتمدة 12-03):
//   - ٢.٢ الكمية والسعر ما يصيرن سالبات (والكمية صفر بند فارغ).
//   - ٢.٤ الصافي = المجموع − الخصم + (المجموع − الخصم) × الضريبة.
//   - ٢.٥ المبالغ بالدينار كامل بلا كسور.
//   - ٣.٣ الصلاحية دائماً (الافتراضي ١٥ يوماً) وبعدها «منتهٍ» تلقائياً.
//   - ٤.١ العرض لزبون من سجل الزبائن دائماً، وعرض فعّال واحد لكل مشروع.
// قراءة فقط: لا يتغيّر عرض ولا بند.

// quotationV2 قسم «فحص الأرقام»: ما يخالف قواعد عروض الأسعار في البناء الجديد.
func (s *MoneyAuditService) quotationV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 عروض الأسعار بقواعد البناء الجديد (مقارنة فقط)"}

	// ٢.٤ — المجموع لا يساوي البنود، أو الصافي لا يساوي المجموع − الخصم + الضريبة
	sec.Checks = append(sec.Checks, check("quot_v2_totals_mismatch", "عروض لا تطابق أرقامها بنودها",
		"قاعدة البناء الجديد ٢.٤: المجموع = مجموع البنود، والصافي = المجموع − الخصم + (المجموع − الخصم) × الضريبة. هذه عروض أُنشئت في الفترة وفرقها أكثر من دينار واحد. الرقم هو الفرق في الصافي.",
		s.list(`SELECT q."quotationNumber" AS ref,
				q."customerName" || ' · المجموع ' || round(q."grandTotal")::text || ' والبنود ' || round(COALESCE(i.sum, 0))::text AS label,
				round((q."netTotal" - (q."grandTotal" - q."discountValue" + q."taxValue"))::numeric)::float8 AS amount,
				to_char(q."createdAt", 'YYYY-MM-DD') AS date
			FROM "Quotation" q
			LEFT JOIN LATERAL (SELECT SUM("totalPrice") AS sum FROM "QuotationItem" WHERE "quotationId" = q.id) i ON true
			WHERE q."createdAt" >= ($1 AT TIME ZONE 'UTC') AND q."createdAt" < ($2 AT TIME ZONE 'UTC')
			  AND (abs(q."grandTotal" - COALESCE(i.sum, 0)) > 1
			    OR abs(q."netTotal" - (q."grandTotal" - q."discountValue" + q."taxValue")) > 1)
			ORDER BY q."createdAt"`, from, to)))

	// ٢.٢ — بند بكمية صفر أو سالبة، أو بسعر سالب
	sec.Checks = append(sec.Checks, check("quot_v2_bad_item", "بنود بكمية أو سعر غير صحيح",
		"قاعدة البناء الجديد ٢.٢: الكمية وسعر الوحدة لا يكونان سالبين، والكمية صفر تعني بنداً فارغاً. الرقم سعر الوحدة.",
		s.list(`SELECT q."quotationNumber" AS ref,
				it."productName" || ' · الكمية ' || it.quantity::text AS label,
				it."unitPrice"::float8 AS amount, to_char(q."createdAt", 'YYYY-MM-DD') AS date
			FROM "QuotationItem" it
			JOIN "Quotation" q ON q.id = it."quotationId"
			WHERE q."createdAt" >= ($1 AT TIME ZONE 'UTC') AND q."createdAt" < ($2 AT TIME ZONE 'UTC')
			  AND (it.quantity <= 0 OR it."unitPrice" < 0)
			ORDER BY q."createdAt", it."sortIndex"`, from, to)))

	// ٢.٥ — كسور دينار في المبالغ
	n := check("quot_v2_fractions", "عروض بمبالغ فيها كسور دينار",
		"قاعدة البناء الجديد ٢.٥: المبالغ بالدينار كاملاً بلا كسور. النظام الحالي يحسب الخصم والضريبة بالنسبة فتنتج كسور. الرقم هو الصافي كما هو محفوظ.",
		s.list(`SELECT q."quotationNumber" AS ref, q."customerName" AS label,
				q."netTotal"::float8 AS amount, to_char(q."createdAt", 'YYYY-MM-DD') AS date
			FROM "Quotation" q
			WHERE q."createdAt" >= ($1 AT TIME ZONE 'UTC') AND q."createdAt" < ($2 AT TIME ZONE 'UTC')
			  AND (q."grandTotal" <> trunc(q."grandTotal") OR q."discountValue" <> trunc(q."discountValue")
			    OR q."taxValue" <> trunc(q."taxValue") OR q."netTotal" <> trunc(q."netTotal"))
			ORDER BY q."createdAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٣.٣ — عرض مفتوح انتهت صلاحيته أو بلا صلاحية (الحالة الآن)
	n = check("quot_v2_expired_open", "عروض مفتوحة انتهت صلاحيتها أو بلا صلاحية",
		"قاعدة البناء الجديد ٣.٣: لكل عرض صلاحية (الافتراضي ١٥ يوماً)، وبعدها يصير «منتهياً» تلقائياً والتجديد نسخة بأسعار اليوم. هذه ما زالت «جديد» أو «مُرسَل» (الحالة الآن، لا تتبع الفترة). الرقم أيام منذ انتهاء الصلاحية، وصفر إذا لم تُحدَّد.",
		s.list(`SELECT q."quotationNumber" AS ref,
				q."customerName" || ' · ' || CASE q.status::text WHEN 'NEW' THEN 'جديد' ELSE 'مُرسَل' END
					|| CASE WHEN q."validUntil" IS NULL THEN ' · بلا صلاحية' ELSE '' END AS label,
				COALESCE((baghdad_today() - q."validUntil"), 0)::float8 AS amount,
				COALESCE(to_char(q."validUntil", 'YYYY-MM-DD'), to_char(q."createdAt", 'YYYY-MM-DD')) AS date
			FROM "Quotation" q
			WHERE q.status::text IN ('NEW', 'SENT')
			  AND (q."validUntil" IS NULL OR q."validUntil" < baghdad_today())
			ORDER BY q."validUntil" NULLS FIRST, q."createdAt"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٤.١ — العرض لا يعود لزبون في سجل الزبائن
	n = check("quot_v2_no_customer", "عروض لزبون غير موجود بسجل الزبائن",
		"قاعدة البناء الجديد ٤.١: العرض لزبون من سجل الزبائن دائماً. النظام الحالي يكتب اسم الزبون ورقمه نصاً، وهذه أرقامها لا تطابق أي زبون مسجّل (أو بلا رقم). عروض أُنشئت في الفترة.",
		s.list(`SELECT q."quotationNumber" AS ref,
				q."customerName" || COALESCE(' · ' || NULLIF(btrim(q."customerPhone"), ''), ' · بلا رقم') AS label,
				q."netTotal"::float8 AS amount, to_char(q."createdAt", 'YYYY-MM-DD') AS date
			FROM "Quotation" q
			WHERE q."createdAt" >= ($1 AT TIME ZONE 'UTC') AND q."createdAt" < ($2 AT TIME ZONE 'UTC')
			  AND NOT EXISTS (SELECT 1 FROM "Customer" c
				WHERE phone_norm(q."customerPhone") <> '' AND phone_norm(c.phone) = phone_norm(q."customerPhone"))
			ORDER BY q."createdAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٤.١ — أكثر من عرض مفتوح لمشروع واحد (الحالة الآن)
	n = check("quot_v2_project_multi", "مشاريع لها أكثر من عرض مفتوح",
		"قاعدة البناء الجديد ٤.١: عرض فعّال واحد لكل مشروع، وأي تعديل نسخة جديدة منه لا عرض ثانٍ. هذه مشاريع لها أكثر من عرض «جديد» أو «مُرسَل» (الحالة الآن). الرقم عدد العروض المفتوحة.",
		s.list(`SELECT COALESCE(NULLIF(btrim(p.name), ''), q."projectId") AS ref,
				string_agg(q."quotationNumber", '، ' ORDER BY q."createdAt") AS label,
				count(*)::float8 AS amount, to_char(max(q."createdAt"), 'YYYY-MM-DD') AS date
			FROM "Quotation" q
			LEFT JOIN "Project" p ON p.id = q."projectId"
			WHERE q."projectId" IS NOT NULL AND q.status::text IN ('NEW', 'SENT')
			GROUP BY q."projectId", p.name
			HAVING count(*) > 1
			ORDER BY max(q."createdAt")`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
