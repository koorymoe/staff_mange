package service

import "time"

// ═══ المرحلة ٦ج من البناء على v2 (12-11): الدوام والإجازات بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/ATTENDANCE.md (v2، معتمدة من دازاي 12-02):
//   - ٥.٢ الإجازة المعتمدة لا تُحتسب غياباً.
//   - ٥.٣ الدوام المرن: اليوم الذي لم يداوم فيه ليس غياباً.
//   - ٦.٣ مدير إدارة الموظف (أو نائبه) يوافق على إجازته — النظام الحالي يوجّهها بالشفت.
// قراءة فقط: لا يتغيّر غياب ولا إجازة. التعديل الفعلي بقرار المالك بعد مراجعة الفرق.

// absenceSQL غياب ماتركس الساري (بند الحضور بلا نقاط) في الفترة — بلا المدير والمالك.
const absenceSQL = `FROM "MatrixScore" s JOIN "Employee" e ON e.id = s."employeeId"
	WHERE s.rule = 'ATTENDANCE' AND s.points = 0 AND s."cancelledAt" IS NULL
	  AND s."at" >= $1 AND s."at" < $2 AND e.role::text NOT IN ('ADMIN', 'OWNER')`

// attendanceV2 قسم «فحص الأرقام»: ما يخالف قواعد الدوام والإجازات في البناء الجديد.
func (s *MoneyAuditService) attendanceV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 الدوام والإجازات بقواعد البناء الجديد (مقارنة فقط)"}

	// ٥.٢ — غياب مكتوب في يوم تغطيه إجازة معتمدة
	sec.Checks = append(sec.Checks, check("att_v2_absent_on_leave", "غياب مكتوب في يوم إجازة معتمدة",
		"قاعدة البناء الجديد ٥.٢: الإجازة المعتمدة لا تُحتسب غياباً. هذه أيام كُتب فيها غياب والموظف في إجازة معتمدة، فتُلغى في البناء الجديد.",
		s.list(`SELECT e.name AS ref, 'غياب يوم ' || to_char(baghdad_date(s."at"), 'YYYY-MM-DD') AS label,
				0::float8 AS amount, to_char(baghdad_date(s."at"), 'YYYY-MM-DD') AS date
			`+absenceSQL+`
			  AND EXISTS (SELECT 1 FROM "LeaveRequest" l WHERE l."employeeId" = s."employeeId" AND l.status = 'APPROVED'
			              AND baghdad_date(s."at") BETWEEN l."startDate" AND l."endDate")
			ORDER BY s."at"`, from, to)))

	// ٥.٣ — غياب على صاحب دوام مرن
	n := check("att_v2_absent_flexible", "غياب مكتوب على أصحاب الدوام المرن",
		"قاعدة البناء الجديد ٥.٣: صاحب الدوام المرن لا يُحتسب عليه غياب في اليوم الذي لم يداوم فيه. الحكم هنا بحسب إعداد الموظف الحالي، فإن تغيّر دوامه خلال الفترة فقد يظهر يوم سليم.",
		s.list(`SELECT e.name AS ref, 'غياب يوم ' || to_char(baghdad_date(s."at"), 'YYYY-MM-DD') AS label,
				0::float8 AS amount, to_char(baghdad_date(s."at"), 'YYYY-MM-DD') AS date
			`+absenceSQL+` AND e."flexibleHours"
			ORDER BY s."at"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٦.٣ — من وافق على الإجازة ليس مدير إدارة الموظف ولا نائبه
	n = check("lv_v2_approver", "إجازات وافق عليها غير مدير إدارة الموظف",
		"قاعدة البناء الجديد ٦.٣: يوافق على الإجازة مدير إدارة الموظف أو نائبه. النظام الحالي يوجّه الطلب بحسب الشفت إلى صاحب صلاحية الموافقة، فهذه الإجازات المعتمدة في الفترة وافق عليها شخص آخر (موافقات المالك لا تظهر هنا).",
		s.list(`SELECT e.name AS ref,
				'وافق: ' || COALESCE(d.name, '—') || ' · ' ||
				COALESCE((SELECT string_agg(DISTINCT v.name, '، ') FROM "OrgAssignment" a JOIN "OrgDivision" v ON v.id = a."divisionId"
				          WHERE a."employeeId" = l."employeeId" AND a."endedAt" IS NULL), 'بلا إدارة') AS label,
				(l."endDate" - l."startDate" + 1)::float8 AS amount, to_char(l."startDate", 'YYYY-MM-DD') AS date
			FROM "LeaveRequest" l
			JOIN "Employee" e ON e.id = l."employeeId"
			LEFT JOIN "Employee" d ON d.id = l."decidedById"
			WHERE l.status = 'APPROVED' AND l."decidedAt" >= $1 AND l."decidedAt" < $2
			  AND COALESCE(d.role::text, '') <> 'OWNER'
			  AND NOT EXISTS (
				SELECT 1 FROM "OrgAssignment" m JOIN "OrgAssignment" me ON me."divisionId" = m."divisionId"
				WHERE me."employeeId" = l."employeeId" AND me."endedAt" IS NULL
				  AND m."employeeId" = l."decidedById" AND m.position IN ('DIRECTOR', 'DEPUTY')
				  AND m."startedAt" <= l."decidedAt" AND (m."endedAt" IS NULL OR m."endedAt" > l."decidedAt"))
			ORDER BY l."decidedAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
