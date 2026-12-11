package service

import "time"

// ═══ المرحلة ٦د من البناء على v2 (12-11): التقييم بقواعد v2 — مقارنة فقط ═══
//
// docs/rules/EVALUATION.md (v2، معتمدة من دازاي 12-03):
//   - ٠.٥ السلبي لا يُحتسب إلا بعد تأكيد المسؤول — و٥.١/٥.٢: النجمة ١–٢ بسبب إجباري.
//   - ٠.٧ نسبة الدوام تحت 80٪ ← التقييم × (نسبة الدوام ÷ 80٪).
//   - ٠.٩ لا يُقيَّم المالك ولا مدير النظام.
//   - ٥.٣ المهمة الإضافية: في موعدها كاملة، يوم تأخير نصف، أكثر صفر.
// قراءة فقط: لا تتغيّر نقطة ولا رقم في الشاشات حتى يقرر المالك.

const evalAttendanceFloorV2 = 0.8

// evaluationV2 قسم «فحص الأرقام»: ما يخالف قواعد التقييم في البناء الجديد أو يتغيّر بها.
func (s *MoneyAuditService) evaluationV2(from, to time.Time) AuditSection {
	sec := AuditSection{Title: "📐 التقييم بقواعد البناء الجديد (مقارنة فقط)"}

	// ٠.٩ — نقاط سارية على المالك أو مدير النظام
	sec.Checks = append(sec.Checks, check("eval_v2_admin_scored", "نقاط تقييم على المالك أو مدير النظام",
		"قاعدة البناء الجديد ٠.٩ (وقاعدة النظام الحالي أيضاً): المالك ومدير النظام لا يُقيَّمان. أي نقطة سارية عليهما خطأ.",
		s.list(`SELECT e.name AS ref, s.rule || ' · ' || s.reason AS label, s.points::float8 AS amount,
				to_char(baghdad_date(s."at"), 'YYYY-MM-DD') AS date
			FROM "MatrixScore" s JOIN "Employee" e ON e.id = s."employeeId"
			WHERE s."cancelledAt" IS NULL AND s."at" >= $1 AND s."at" < $2 AND e.role::text IN ('ADMIN', 'OWNER')
			ORDER BY s."at"`, from, to)))

	// ٥.١ و٥.٢ — نجمة أو نجمتان بلا سبب مكتوب
	sec.Checks = append(sec.Checks, check("eval_v2_low_no_reason", "تقييمات سيئة (١–٢) بلا سبب",
		"قاعدة البناء الجديد ٥.١ و٥.٢: التقييم بنجمة أو نجمتين يحتاج سبباً مكتوباً، لأنه يذهب للتأكيد ويؤثر في رقم الموظف.",
		s.list(`SELECT e.name AS ref, 'قيّمه ' || r.name || ' بـ' || x.score || ' من 5' AS label, x.score::float8 AS amount,
				to_char(x."createdAt", 'YYYY-MM-DD') AS date
			FROM (
				SELECT "rateeId" AS ratee, "raterId" AS rater, score, note, "createdAt" FROM "StaffRating"
				UNION ALL
				SELECT "technicianId", "leaderId", score, note, "createdAt" FROM "CrewRating"
			) x JOIN "Employee" e ON e.id = x.ratee JOIN "Employee" r ON r.id = x.rater
			WHERE x.score <= 2 AND btrim(COALESCE(x.note, '')) = '' AND x."createdAt" >= $1 AND x."createdAt" < $2
			  AND e.role::text NOT IN ('ADMIN', 'OWNER')
			ORDER BY x."createdAt"`, from, to)))

	// ٠.٥ — التقييم الدوري السيء يُحتسب اليوم مباشرة، وفي v2 ينتظر تأكيد المسؤول
	n := check("eval_v2_negative_unconfirmed", "تقييمات دورية سيئة تُحتسب بلا تأكيد",
		"قاعدة البناء الجديد ٠.٥: السلبي لا يُحتسب إلا بعد أن يؤكده المسؤول. النظام الحالي يؤكد نجوم الليدر السيئة فقط، أما التقييم الدوري (المسؤول والمراقب) فيُحتسب فوراً. هذه ستبقى معلّقة في البناء الجديد حتى تُؤكَّد.",
		s.list(`SELECT e.name AS ref, 'قيّمه ' || r.name || ' بـ' || x.score || ' من 5' AS label, x.score::float8 AS amount,
				to_char(x."createdAt", 'YYYY-MM-DD') AS date
			FROM "StaffRating" x JOIN "Employee" e ON e.id = x."rateeId" JOIN "Employee" r ON r.id = x."raterId"
			WHERE x.score <= 2 AND x."createdAt" >= $1 AND x."createdAt" < $2 AND e.role::text NOT IN ('ADMIN', 'OWNER')
			ORDER BY x."createdAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٠.٧ — نسبة الدوام تحت 80٪ ← معامل ينزل به الرقم
	n = check("eval_v2_attendance_factor", "موظفون ينخفض رقمهم بمعامل الدوام",
		"قاعدة البناء الجديد ٠.٧: «الغائب لا يأخذ نقاطاً مجاناً» — إذا كانت أيام الدوام تحت 80٪ يُضرب التقييم في (نسبة الدوام ÷ 80٪)، ومن لم يداوم أبداً رقمه صفر. الرقم في العمود هو المعامل بالمئة (50 = نصف الرقم). الأيام من بند الحضور في ماتركس.",
		s.list(`SELECT e.name AS ref,
				'داوم ' || a.present || ' من ' || a.total || ' يوماً (' || round(100.0 * a.present / a.total) || '٪)' AS label,
				round(100 * (a.present::numeric / a.total) / $3)::float8 AS amount, '' AS date
			FROM (SELECT s."employeeId", count(*) FILTER (WHERE s.points > 0) AS present, count(*) AS total
			      FROM "MatrixScore" s
			      WHERE s.rule = 'ATTENDANCE' AND s."cancelledAt" IS NULL AND s."at" >= $1 AND s."at" < $2
			      GROUP BY 1) a
			JOIN "Employee" e ON e.id = a."employeeId"
			WHERE e.role::text NOT IN ('ADMIN', 'OWNER') AND a.total > 0 AND a.present::numeric / a.total < $3
			ORDER BY a.present::numeric / a.total`, from, to, evalAttendanceFloorV2))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	// ٥.٣ — المهام الإضافية المنجزة بعد موعدها: يوم تأخير نصف، أكثر صفر
	n = check("eval_v2_extra_late", "مهام إضافية أُنجزت بعد موعدها",
		"قاعدة البناء الجديد ٥.٣: المهمة الإضافية في موعدها تأخذ درجتها كاملة، وبيوم تأخير نصفها، وبأكثر من يوم صفراً. الرقم في العمود هو أيام التأخير.",
		s.list(`SELECT e.name AS ref, t.title || ' — تأخرت ' ||
				ceil(extract(epoch FROM t."doneAt" - t."dueAt") / 86400)::int || ' يوم ← ' ||
				CASE WHEN t."doneAt" <= t."dueAt" + interval '1 day' THEN 'نصف الدرجة' ELSE 'بلا درجة' END AS label,
				ceil(extract(epoch FROM t."doneAt" - t."dueAt") / 86400)::float8 AS amount,
				to_char(t."doneAt", 'YYYY-MM-DD') AS date
			FROM "ExtraTask" t JOIN "Employee" e ON e.id = t."assignedToId"
			WHERE t."cancelledAt" IS NULL AND t."doneAt" IS NOT NULL AND t."dueAt" IS NOT NULL AND t."doneAt" > t."dueAt"
			  AND t."doneAt" >= $1 AND t."doneAt" < $2 AND e.role::text NOT IN ('ADMIN', 'OWNER')
			ORDER BY t."doneAt"`, from, to))
	n.Warn, n.OK = !n.OK, true
	sec.Checks = append(sec.Checks, n)

	return sec
}
