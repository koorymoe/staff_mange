package service

import (
	"time"
)

// ═══ المرحلة ٦ي من البناء على v2 (12-12): عقود الموظفين بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/EMPLOYMENT.md (v2):
//   - ١.١ ثلاث أنواع: تجربة، محدد المدة (بتاريخ نهاية)، مفتوح — والمفتوح يُختار صراحة، مو فراغ.
//   - ١.٢ ماكو موظف فعّال بلا عقد ساري: التجديد عقد جديد يبدي اليوم الي بعد نهاية الحالي.
//   - ٣.١ ينتهي خلال ٣٠ يوماً بلا تجديد = تنبيه، ومرة ثانية «مهم» بآخر أسبوع.
// المدير والمالك برّا (ما إلهم عقد بالنظام). قراءة فقط.

// employmentV2 قسم «فحص الأرقام»: ما يخالف قواعد عقود الموظفين في البناء الجديد (الحالة الآن).
func (s *MoneyAuditService) employmentV2(_, _ time.Time) AuditSection {
	sec := AuditSection{Title: "📐 عقود الموظفين بقواعد البناء الجديد (مقارنة فقط)"}

	// ١.٢ — عقد انتهى والموظف ما زال فعّالاً
	sec.Checks = append(sec.Checks, check("emp_v2_expired_active", "موظفون فعّالون انتهت عقودهم",
		"قاعدة البناء الجديد ١.٢: لا يبقى موظف فعّال بلا عقد ساري، والتجديد عقد جديد يبدأ في اليوم التالي لنهاية الحالي. هؤلاء انتهت عقودهم ولم تُجدَّد (الحالة الآن). الرقم أيام منذ الانتهاء.",
		s.list(`SELECT e.name AS ref, COALESCE(e."jobTitle", e.role::text) AS label,
				(baghdad_today() - e."contractEndDate"::date)::float8 AS amount,
				to_char(e."contractEndDate", 'YYYY-MM-DD') AS date
			FROM "Employee" e
			WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
			  AND e."contractEndDate" IS NOT NULL AND e."contractEndDate"::date < baghdad_today()
			ORDER BY e."contractEndDate"`)))

	// ٣.١ — ينتهي خلال ٣٠ يوماً
	n := check("emp_v2_expiring", "عقود تنتهي خلال ٣٠ يوماً",
		"قاعدة البناء الجديد ٣.١: العقد الذي ينتهي خلال ٣٠ يوماً بلا تجديد يُنبَّه عليه، ومرة ثانية «مهم» في آخر أسبوع. للمتابعة (الحالة الآن). الرقم الأيام الباقية.",
		s.list(`SELECT e.name AS ref, COALESCE(e."jobTitle", e.role::text) AS label,
				(e."contractEndDate"::date - baghdad_today())::float8 AS amount,
				to_char(e."contractEndDate", 'YYYY-MM-DD') AS date
			FROM "Employee" e
			WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
			  AND e."contractEndDate" IS NOT NULL
			  AND e."contractEndDate"::date BETWEEN baghdad_today() AND baghdad_today() + 30
			ORDER BY e."contractEndDate"`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ١.١ — بلا تاريخ نهاية (المفتوح في البناء الجديد يُختار صراحة)
	n = check("emp_v2_no_end", "موظفون بلا تاريخ نهاية للعقد",
		"قاعدة البناء الجديد ١.١: نوع العقد تجربة أو محدد المدة أو مفتوح، والمفتوح يُختار صراحة لا يُترك فارغاً. النظام الحالي لا يفرّق بين «مفتوح» و«لم يُكتب». هؤلاء بلا تاريخ نهاية (الحالة الآن).",
		s.list(`SELECT e.name AS ref, COALESCE(e."jobTitle", e.role::text) AS label, 0::float8 AS amount,
				COALESCE(to_char(e."hireDate", 'YYYY-MM-DD'), '') AS date
			FROM "Employee" e
			WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
			  AND e."contractEndDate" IS NULL
			ORDER BY e.name`))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
