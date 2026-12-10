package service

import (
	"fmt"
	"time"
)

// ═══ المرحلة ٦أ+ من البناء على v2 (12-11): الزبائن والشكاوى بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/CUSTOMERS.md (v2، معتمدة من (ع) 12-03):
//   - ٢.١ اسم الزبون (الشخص) رباعي إجباري — الاسم الثنائي سبّب التكرار.
//   - ٦.٢ الشكوى: اتصال خلال ساعتين، وحل خلال ٣ أيام.
// قراءة فقط: لا يُرفض زبون ولا تتغيّر شكوى. الشاشات كما هي حتى يقرر المالك.

// v2 المهل الأولى (قرار 11-21) — في v2 تُعدَّل من صفحة الإدارة.
const (
	complaintContactHoursV2 = 2
	complaintResolveDaysV2  = 3
)

// customersV2 قسم «فحص الأرقام»: ما يخالف قواعد الزبائن والشكاوى في البناء الجديد.
func (s *MoneyAuditService) customersV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 الزبائن والشكاوى بقواعد البناء الجديد (مقارنة فقط)"}

	// ٢.١ — الاسم أقل من أربعة مقاطع (الجهات والشركات تظهر هنا أيضاً لأن النظام الحالي لا يميّزها)
	n := check("cust_v2_short_name", "زبائن أسماؤهم أقل من رباعية",
		"قاعدة البناء الجديد ٢.١: اسم الزبون الشخص رباعي إجباري، لأن الاسم القصير يسبّب التكرار. النظام الحالي لا يميّز الشركات، فقد تظهر هنا أسماء جهات وهي سليمة. القائمة للأحدث أولاً.",
		s.list(`SELECT COALESCE('CUST-' || lpad(c."customerCode"::text, 5, '0'), c.id) AS ref, c.name AS label, 0::float8 AS amount,
				to_char(c."createdAt", 'YYYY-MM-DD') AS date
			FROM "Customer" c
			WHERE array_length(regexp_split_to_array(btrim(regexp_replace(c.name, '\s+', ' ', 'g')), ' '), 1) < 4
			ORDER BY c."createdAt" DESC`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٦.٢ — الاتصال بعد ساعتين، أو لم يحدث وقد مرّت الساعتان (للشكاوى المسجّلة في الفترة)
	created := `(c."createdAt" AT TIME ZONE 'UTC')`
	sec.Checks = append(sec.Checks, check("compl_v2_contact_late",
		fmt.Sprintf("شكاوى تأخر الاتصال فيها عن %d ساعة", complaintContactHoursV2),
		"قاعدة البناء الجديد ٦.٢: يُتصل بالزبون صاحب الشكوى خلال ساعتين من تسجيلها. هذه تجاوزت المهلة أو لم يُتصل بعد.",
		s.list(`SELECT COALESCE(cu.name, 'بلا زبون') AS ref,
				CASE WHEN c."contactedAt" IS NULL THEN 'لم يُتصل بعد'
					ELSE 'اتُّصل بعد ' || round(extract(epoch FROM c."contactedAt" - `+created+`) / 3600)::int || ' ساعة' END AS label,
				0::float8 AS amount, to_char(c."createdAt", 'YYYY-MM-DD') AS date
			FROM "Complaint" c LEFT JOIN "Customer" cu ON cu.id = c."customerId"
			WHERE c."createdAt" >= $1 AND c."createdAt" < $2
			  AND COALESCE(c."contactedAt", CASE WHEN c.status::text IN ('RESOLVED', 'CLOSED') THEN NULL ELSE now() END)
			      > `+created+` + make_interval(hours => $3)
			ORDER BY c."createdAt"`, from, to, complaintContactHoursV2)))

	// ٦.٢ — الحل بعد ٣ أيام، أو ما زالت مفتوحة وقد مرّت الأيام الثلاثة
	sec.Checks = append(sec.Checks, check("compl_v2_resolve_late",
		fmt.Sprintf("شكاوى تأخر حلّها عن %d أيام", complaintResolveDaysV2),
		"قاعدة البناء الجديد ٦.٢: تُحل الشكوى خلال ٣ أيام، والمتأخرة تُؤشَّر ويُبلَّغ رئيس الجودة (٦.٥). هذه تجاوزت المهلة.",
		s.list(`SELECT COALESCE(cu.name, 'بلا زبون') AS ref,
				CASE WHEN c."resolvedAt" IS NULL THEN 'مفتوحة منذ ' || (baghdad_today() - baghdad_date(`+created+`)) || ' يوم'
					ELSE 'حُلّت بعد ' || (baghdad_date(c."resolvedAt" AT TIME ZONE 'UTC') - baghdad_date(`+created+`)) || ' يوم' END AS label,
				0::float8 AS amount, to_char(c."createdAt", 'YYYY-MM-DD') AS date
			FROM "Complaint" c LEFT JOIN "Customer" cu ON cu.id = c."customerId"
			WHERE c."createdAt" >= $1 AND c."createdAt" < $2
			  AND (CASE WHEN c."resolvedAt" IS NOT NULL THEN c."resolvedAt" AT TIME ZONE 'UTC'
			            WHEN c.status::text IN ('RESOLVED', 'CLOSED') THEN NULL ELSE now() END)
			      > `+created+` + make_interval(days => $3)
			ORDER BY c."createdAt"`, from, to, complaintResolveDaysV2)))
	return sec
}
