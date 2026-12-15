package formula

// ═══ 📏 مقاس الوحدات (دازاي 12-14) ═══
// «تسويلي بمكتب المدير فدشي اسمه مقاس الوحدات يعني نتيجة هاي المعادلات وتطلع بنسب مئويه».
//
// أقسام المعادلات العادية تحسب لكل سجل (مشروع، حجز، موظف). معادلات «السجل الموحد» تحسب على
// الوحدة كلها، فكل وحدة هنا قسم سجلاته = الأشهر (آخر ١٢ شهر)، وخاناته مجاميع الشهر من بيانات
// النظام الحقيقية. نفس اللغة ونفس الشاشة — بس السجل شهر.
//
// ⚠️ الشهر الحالي محسوب لحد اليوم (الأيام والساعات المنقضية بس)، حتى النسب ما تنظلم بنص الشهر.
// ⚠️ ماكو خانة بيها اسم أو هاتف — مجاميع وأعداد بس.

// UnitGroup اسم مجموعة أقسام الوحدات بالشاشة.
const UnitGroup = "مقاس الوحدات"

// IsUnit صح إذا القسم وحدة (سجلاته أشهر).
func (m *Module) IsUnit() bool { return m.Group == UnitGroup }

const (
	// بداية الشهر ونهايته ونهايته لحد هسه.
	mS  = `t.id::timestamp`
	mE  = `(t.id + interval '1 month')::timestamp`
	mNE = `LEAST((t.id + interval '1 month')::timestamp, (` + bd + ` + 1)::timestamp)`
	// أيام العمل المنقضية بالشهر: بلا جمعة ولا عطلة رسمية.
	unitWorkDays = `(SELECT COUNT(*) FROM generate_series(t.id, LEAST((t.id + interval '1 month')::date, ` + bd + ` + 1) - 1, interval '1 day') d
		WHERE EXTRACT(isodow FROM d) <> 5 AND NOT EXISTS (SELECT 1 FROM "PublicHoliday" h WHERE h.day = d::date AND h."stoppedAt" IS NULL))`
	// الأيام المنقضية بالشهر (كل الأيام).
	unitDays = `GREATEST(0, LEAST((t.id + interval '1 month')::date, ` + bd + ` + 1) - t.id)`
	// موظف بالكادر خلال الشهر: انضم قبل نهايته وما غادر قبل بدايته (المالك ما ينحسب).
	unitStaff = `e.role <> 'OWNER' AND COALESCE(e."hireDate", e."createdAt"::date) < (t.id + interval '1 month')::date
		AND (e.status NOT IN ('ARCHIVED', 'DELETED') OR e."suspendedAt" >= ` + mS + `)`
	// حجز خلص بالشهر.
	unitDone = `b.status = 'COMPLETED' AND b."completedAt" >= ` + mS + ` AND b."completedAt" < ` + mE
	// فاتورة خدمة محسوبة بالشهر (نفس شرط «طلّع»: مو مسحوبة ومو مسودة).
	unitInvoices = `FROM "LeaderInvoice" li WHERE li."revokedAt" IS NULL AND li.status <> 'DRAFT' AND li."createdAt" >= ` + mS + ` AND li."createdAt" < ` + mE
	// صيانة وقائية بسجل المركبة.
	unitPM = `l.type IN ('OIL_CHANGE', 'MAINTENANCE')`
)

// overlapHours ساعات تداخل الفترة [from, to) ويا الشهر لحد هسه.
func overlapHours(from, to string) string {
	return `GREATEST(0, EXTRACT(epoch FROM (LEAST(` + to + `, ` + mNE + `) - GREATEST(` + from + `, ` + mS + `))) / 3600)`
}

func unitModule(key, label, icon, desc string, fields ...Field) *Module {
	return &Module{
		Key: key, Label: label, Icon: icon, Group: UnitGroup, Desc: desc, Link: "",
		From: `(SELECT gs::date AS id FROM generate_series(date_trunc('month', ` + bd + `)::date - interval '11 months',
			date_trunc('month', ` + bd + `)::date, interval '1 month') gs) t`,
		Title:  `'شهر ' || to_char(t.id, 'YYYY-MM') || CASE WHEN t.id = date_trunc('month', ` + bd + `)::date THEN ' (لحد اليوم)' ELSE '' END`,
		Code:   `to_char(t.id, 'YYYY-MM')`,
		Where:  `true`,
		Search: `to_char(t.id, 'YYYY-MM')`,
		Order:  `t.id DESC`,
		Fields: fields,
	}
}

func init() {
	// ─── ١) الكوادر والطلب ───
	reg(unitModule("unit_staff", "الكوادر والطلب", "🧑‍🔧", "الحجوزات والفنيين والإيرادات والكلفة — لكل شهر",
		f("الايرادات", TMoney, "مجموع فواتير الخدمة بالشهر (مو مسحوبة ومو مسودة — نفس «طلّع»)", `(SELECT COALESCE(SUM(li."netTotal"), 0) `+unitInvoices+`)`),
		f("كلفة_المواد", TMoney, "مجموع المواد بنفس الفواتير", `(SELECT COALESCE(SUM(li."materialsTotal"), 0) `+unitInvoices+`)`),
		f("كلفة_الرواتب", TMoney, "رواتب الكادر الي چان بالشركة بهالشهر (بالراتب الحالي لكل موظف، بلا المالك)",
			`(SELECT COALESCE(SUM(COALESCE(ce.salary, e.salary::float8)), 0) FROM "Employee" e LEFT JOIN "CostEmployee" ce ON ce."employeeId" = e.id WHERE `+unitStaff+`)`),
		f("كلفة_الضمان_الداخلي", TMoney, "مبالغ «الخطأ الفني» (إعادة العمل) الي انوافق عليها بالشهر",
			`(SELECT COALESCE(SUM(r.amount), 0)::float8 FROM "ReworkClaim" r WHERE r.status = 'APPROVED' AND r."decidedAt" >= `+mS+` AND r."decidedAt" < `+mE+`)`),
		f("الحجوزات_المجدولة", TNum, "حجوزات موعدها بهالشهر (بلا الملغاة)",
			`(SELECT COUNT(*) FROM "Booking" b WHERE b."scheduledAt" >= `+mS+` AND b."scheduledAt" < `+mE+` AND b."cancelledAt" IS NULL AND b.status <> 'CANCELLED')`),
		f("الحجوزات_المنجزة", TNum, "حجوزات خلصت بالشهر", `(SELECT COUNT(*) FROM "Booking" b WHERE `+unitDone+`)`),
		f("المنجزة_بالوقت", TNum, "من المنجزة: خلصت بيوم موعدها (أو موعد نهايتها) أو قبله",
			`(SELECT COUNT(*) FROM "Booking" b WHERE `+unitDone+` AND b."completedAt"::date <= COALESCE(b."scheduledEndAt"::date, b."scheduledAt"::date))`),
		f("المنفذة_بتوقيت", TNum, "من المنجزة: الي مسجّل وقت بدايتها (حتى ينحسب زمن التنفيذ)",
			`(SELECT COUNT(*) FROM "Booking" b WHERE `+unitDone+` AND b."startedAt" IS NOT NULL AND b."completedAt" > b."startedAt")`),
		f("ساعات_التنفيذ_الفعلية", TNum, "مجموع (الانتهاء − البداية) بالساعات للحجوزات المنجزة الي إلها وقت بداية",
			`(SELECT COALESCE(SUM(EXTRACT(epoch FROM b."completedAt" - b."startedAt") / 3600), 0) FROM "Booking" b WHERE `+unitDone+` AND b."startedAt" IS NOT NULL AND b."completedAt" > b."startedAt")`),
		f("ساعات_قياسية_للمنفذة", TNum, "الوقت القياسي للخدمة (من «الأوقات القياسية») للحجوزات المنجزة الي إلها وقت بداية ووقت قياسي",
			`(SELECT COALESCE(SUM(st.minutes::float8 / 60), 0) FROM "Booking" b JOIN "ServiceStandardTime" st ON st."serviceId" = b."serviceId" WHERE `+unitDone+` AND b."startedAt" IS NOT NULL AND b."completedAt" > b."startedAt")`),
		f("ساعات_فعلية_للقياسية", TNum, "الساعات الفعلية لنفس الحجوزات الي إلها وقت قياسي (حتى المقارنة تكون عادلة)",
			`(SELECT COALESCE(SUM(EXTRACT(epoch FROM b."completedAt" - b."startedAt") / 3600), 0) FROM "Booking" b JOIN "ServiceStandardTime" st ON st."serviceId" = b."serviceId" WHERE `+unitDone+` AND b."startedAt" IS NOT NULL AND b."completedAt" > b."startedAt")`),
		f("عدد_الفنيين", TNum, "الفنيين بالكادر بهالشهر", `(SELECT COUNT(*) FROM "Employee" e WHERE e.role = 'TECHNICIAN' AND `+unitStaff+`)`),
		f("ساعات_الفنيين_المتاحة", TNum, "لكل فني: ساعات يومه (من الكلفة، أو ٨ إذا ما محددة) × أيام العمل المنقضية",
			`(SELECT COALESCE(SUM(COALESCE(ce."hoursPerDay", 8)), 0) * `+unitWorkDays+` FROM "Employee" e LEFT JOIN "CostEmployee" ce ON ce."employeeId" = e.id WHERE e.role = 'TECHNICIAN' AND `+unitStaff+`)`),
		f("ايام_العمل", TNum, "أيام العمل المنقضية بالشهر (بلا الجمعة والعطل الرسمية)", unitWorkDays),
	))

	// ─── ٢) الجودة ───
	reg(unitModule("unit_quality", "الجودة", "⭐", "الشكاوى وإعادة العمل والإصلاح من أول مرة — لكل شهر",
		f("الشكاوى", TNum, "شكاوى انفتحت بالشهر", `(SELECT COUNT(*) FROM "Complaint" c WHERE c."createdAt" >= `+mS+` AND c."createdAt" < `+mE+`)`),
		f("الشكاوى_المحلولة", TNum, "شكاوى انحلّت بالشهر", `(SELECT COUNT(*) FROM "Complaint" c WHERE c."resolvedAt" >= `+mS+` AND c."resolvedAt" < `+mE+`)`),
		f("ساعات_حل_الشكاوى", TNum, "مجموع (الحل − الفتح) بالساعات للشكاوى الي انحلّت بالشهر",
			`(SELECT COALESCE(SUM(EXTRACT(epoch FROM c."resolvedAt" - c."createdAt") / 3600), 0) FROM "Complaint" c WHERE c."resolvedAt" >= `+mS+` AND c."resolvedAt" < `+mE+`)`),
		f("الحجوزات_المنجزة", TNum, "حجوزات خلصت بالشهر", `(SELECT COUNT(*) FROM "Booking" b WHERE `+unitDone+`)`),
		f("منجزة_من_اول_مرة", TNum, "من المنجزة: بلا زيارة ثانية، وبلا إنجاز جزئي، وبلا مطالبة «خطأ فني» عليها",
			`(SELECT COUNT(*) FROM "Booking" b WHERE `+unitDone+` AND b."partialCount" = 0
				AND NOT EXISTS (SELECT 1 FROM "BookingVisit" v WHERE v."bookingId" = b.id AND v."visitNumber" > 1)
				AND NOT EXISTS (SELECT 1 FROM "ReworkClaim" r WHERE r."originalBookingId" = b.id AND r.status <> 'REJECTED'))`),
		f("كلفة_اعادة_العمل", TMoney, "مبالغ «الخطأ الفني» (إعادة العمل) الي انوافق عليها بالشهر",
			`(SELECT COALESCE(SUM(r.amount), 0)::float8 FROM "ReworkClaim" r WHERE r.status = 'APPROVED' AND r."decidedAt" >= `+mS+` AND r."decidedAt" < `+mE+`)`),
		f("انجاز_المشاريع", TPct, "معدل الإنجاز الفعلي لمشاريع مركز القيادة الشغالة — للشهر الحالي بس (الإنجاز ما إله تاريخ)",
			`CASE WHEN t.id = date_trunc('month', `+bd+`)::date THEN (SELECT ROUND(AVG(x.a), 1) FROM (SELECT SUM(k.weight * k.progress) / NULLIF(SUM(k.weight), 0) AS a
				FROM "PmTask" k JOIN "PmProject" p ON p.id = k."projectId" WHERE k."archivedAt" IS NULL AND p."archivedAt" IS NULL AND p.status = 'active' GROUP BY k."projectId") x) END`),
		f("مخطط_المشاريع", TPct, "معدل المفروض ينجز لهذا اليوم حسب جداول نفس المشاريع — للشهر الحالي بس",
			`CASE WHEN t.id = date_trunc('month', `+bd+`)::date THEN (SELECT ROUND(AVG(x.a), 1) FROM (SELECT 100 * SUM(k.weight * LEAST(1, GREATEST(0, (`+bd+` - k."plannedStart" + 1)::numeric / NULLIF(k."plannedEnd" - k."plannedStart" + 1, 0)))) / NULLIF(SUM(k.weight), 0) AS a
				FROM "PmTask" k JOIN "PmProject" p ON p.id = k."projectId" WHERE k."archivedAt" IS NULL AND p."archivedAt" IS NULL AND p.status = 'active' GROUP BY k."projectId") x) END`),
	))

	// ─── ٣) الوقت والتواجد ───
	reg(unitModule("unit_time", "الوقت وتواجد الموظفين", "⏱️", "الحضور والدوران والتدريب — لكل شهر",
		f("ساعات_العمل_الفعلية", TNum, "مجموع (الخروج − الدخول) بسجلات الحضور بالشهر (السجل الي ما بيه خروج ما ينحسب، والسجل فوق ١٦ ساعة ينحسب ١٦)",
			`(SELECT COALESCE(SUM(LEAST(16, EXTRACT(epoch FROM a."checkOut" - a."checkIn") / 3600)), 0) FROM "Attendance" a WHERE a."checkOut" > a."checkIn" AND a."checkIn" >= `+mS+` AND a."checkIn" < `+mE+`)`),
		f("ساعات_الدوام_المقررة", TNum, "لكل موظف بالكادر: ساعات يومه (من الكلفة، أو ٨) × أيام العمل المنقضية",
			`(SELECT COALESCE(SUM(COALESCE(ce."hoursPerDay", 8)), 0) * `+unitWorkDays+` FROM "Employee" e LEFT JOIN "CostEmployee" ce ON ce."employeeId" = e.id WHERE `+unitStaff+`)`),
		f("ايام_الحضور", TNum, "أيام حضور مسجلة (موظف × يوم)", `(SELECT COUNT(DISTINCT (a."employeeId", a."checkIn"::date)) FROM "Attendance" a WHERE a."checkIn" >= `+mS+` AND a."checkIn" < `+mE+`)`),
		f("الموظفين_ببداية_الشهر", TNum, "الكادر بأول يوم بالشهر (بلا المالك)",
			`(SELECT COUNT(*) FROM "Employee" e WHERE e.role <> 'OWNER' AND COALESCE(e."hireDate", e."createdAt"::date) <= t.id AND (e.status NOT IN ('ARCHIVED', 'DELETED') OR e."suspendedAt" >= `+mS+`))`),
		f("الموظفين_بنهاية_الشهر", TNum, "الكادر بآخر الشهر (أو اليوم للشهر الحالي)",
			`(SELECT COUNT(*) FROM "Employee" e WHERE e.role <> 'OWNER' AND COALESCE(e."hireDate", e."createdAt"::date) < `+mNE+` AND (e.status NOT IN ('ARCHIVED', 'DELETED') OR e."suspendedAt" >= `+mNE+`))`),
		f("المغادرون", TNum, "موظفين انأرشفوا (غادروا) بالشهر", `(SELECT COUNT(*) FROM "Employee" e WHERE e.role <> 'OWNER' AND e.status IN ('ARCHIVED', 'DELETED') AND e."suspendedAt" >= `+mS+` AND e."suspendedAt" < `+mE+`)`),
		f("المنضمون", TNum, "موظفين انضموا بالشهر", `(SELECT COUNT(*) FROM "Employee" e WHERE e.role <> 'OWNER' AND COALESCE(e."hireDate", e."createdAt"::date) >= t.id AND COALESCE(e."hireDate", e."createdAt"::date) < (t.id + interval '1 month')::date)`),
		f("ايام_التدريب", TNum, "مجموع (أيام البرنامج × المشاركين) للبرامج الي بدت بالشهر — النظام يسجّل أيام التدريب مو ساعاته",
			`(SELECT COALESCE(SUM(p."durationDays"), 0) FROM "TrainingProgram" p JOIN "TrainingProgramParticipant" pp ON pp."programId" = p.id WHERE p."startDate" >= t.id AND p."startDate" < (t.id + interval '1 month')::date)`),
		f("ايام_العمل", TNum, "أيام العمل المنقضية بالشهر (بلا الجمعة والعطل الرسمية)", unitWorkDays),
	))

	// ─── ٤) التدريب والتقييم المعرفي ───
	reg(unitModule("unit_training", "التدريب والتقييم المعرفي", "🎯", "الاختبارات والبرامج ومتابعة الاحتياج التدريبي — لكل شهر",
		f("عدد_الاختبارات", TNum, "اختبارات انتهت بالشهر", `(SELECT COUNT(*) FROM "TrainingAttempt" x WHERE x."finishedAt" >= `+mS+` AND x."finishedAt" < `+mE+`)`),
		f("مجموع_الدرجات", TNum, "مجموع درجات الاختبارات المنتهية بالشهر", `(SELECT COALESCE(SUM(x.score), 0) FROM "TrainingAttempt" x WHERE x."finishedAt" >= `+mS+` AND x."finishedAt" < `+mE+` AND x.total > 0)`),
		f("مجموع_الدرجات_الكاملة", TNum, "مجموع الدرجة الكاملة لنفس الاختبارات", `(SELECT COALESCE(SUM(x.total), 0) FROM "TrainingAttempt" x WHERE x."finishedAt" >= `+mS+` AND x."finishedAt" < `+mE+` AND x.total > 0)`),
		f("المتدربين", TNum, "المشاركين ببرامج بدت بالشهر", `(SELECT COUNT(*) FROM "TrainingProgram" p JOIN "TrainingProgramParticipant" pp ON pp."programId" = p.id WHERE p."startDate" >= t.id AND p."startDate" < (t.id + interval '1 month')::date)`),
		f("الناجحين", TNum, "منهم الي نجحوا", `(SELECT COUNT(*) FROM "TrainingProgram" p JOIN "TrainingProgramParticipant" pp ON pp."programId" = p.id WHERE p."startDate" >= t.id AND p."startDate" < (t.id + interval '1 month')::date AND pp.passed)`),
		f("كلفة_التدريب", TMoney, "كلفة البرامج الي بدت بالشهر", `(SELECT COALESCE(SUM(p.cost), 0) FROM "TrainingProgram" p WHERE p."startDate" >= t.id AND p."startDate" < (t.id + interval '1 month')::date)`),
		f("احتياجات_متابعة", TNum, "احتياجات تدريبية موعد متابعتها بالشهر وانقاس أداؤها بعد التدريب",
			`(SELECT COUNT(*) FROM "TrainingNeed" n WHERE n."followUpAt" >= `+mS+` AND n."followUpAt" < `+mE+` AND n."currentPct" IS NOT NULL)`),
		f("الاداء_قبل_التدريب", TPct, "معدل الأداء قبل التدريب لنفس الاحتياجات (فارغ إذا ماكو)",
			`(SELECT ROUND(AVG(n."baselinePct")::numeric, 1) FROM "TrainingNeed" n WHERE n."followUpAt" >= `+mS+` AND n."followUpAt" < `+mE+` AND n."currentPct" IS NOT NULL AND n."baselinePct" IS NOT NULL)`),
		f("الاداء_بعد_التدريب", TPct, "معدل الأداء بعد التدريب لنفس الاحتياجات (فارغ إذا ماكو)",
			`(SELECT ROUND(AVG(n."currentPct")::numeric, 1) FROM "TrainingNeed" n WHERE n."followUpAt" >= `+mS+` AND n."followUpAt" < `+mE+` AND n."currentPct" IS NOT NULL)`),
	))

	// ─── ٥) الإعلام والعلاقات والتسويق وعروض الأسعار ───
	reg(unitModule("unit_media", "الإعلام والتسويق وعروض الأسعار", "📣", "عروض الأسعار والمواد الإعلامية — لكل شهر",
		f("عروض_الاسعار", TNum, "عروض أسعار انعملت بالشهر", `(SELECT COUNT(*) FROM "Quotation" q WHERE q."createdAt" >= `+mS+` AND q."createdAt" < `+mE+`)`),
		f("العروض_المتعاقد_عليها", TNum, "منها الي انقبلت أو انربطت بمشروع", `(SELECT COUNT(*) FROM "Quotation" q WHERE q."createdAt" >= `+mS+` AND q."createdAt" < `+mE+` AND (q.status = 'ACCEPTED' OR q."projectId" IS NOT NULL))`),
		f("قيمة_العروض", TMoney, "مجموع صافي العروض", `(SELECT COALESCE(SUM(q."netTotal"), 0)::float8 FROM "Quotation" q WHERE q."createdAt" >= `+mS+` AND q."createdAt" < `+mE+`)`),
		f("قيمة_المتعاقد_عليها", TMoney, "مجموع صافي العروض المتعاقد عليها", `(SELECT COALESCE(SUM(q."netTotal"), 0)::float8 FROM "Quotation" q WHERE q."createdAt" >= `+mS+` AND q."createdAt" < `+mE+` AND (q.status = 'ACCEPTED' OR q."projectId" IS NOT NULL))`),
		f("مواد_اعلامية_منشورة", TNum, "طلبات تصوير انطلب بالشهر وانشر رابطها", `(SELECT COUNT(*) FROM "MediaBrief" m WHERE m."createdAt" >= `+mS+` AND m."createdAt" < `+mE+` AND COALESCE(m."publishedUrl", '') <> '')`),
	))

	// ─── ٦) المعدات والمركبات ───
	incEnd := `COALESCE(i."resolvedAt", now()::timestamp)`
	reg(unitModule("unit_fleet", "المعدات والمركبات", "🚗", "الجاهزية والأعطال والصيانة والوقود — لكل شهر",
		f("عدد_المركبات", TNum, "المركبات الفعالة", `(SELECT COUNT(*) FROM "Vehicle" v WHERE v."isActive")`),
		f("ايام_المركبات", TNum, "المركبات الفعالة × أيام الشهر المنقضية (كل الأيام)", `(SELECT COUNT(*) FROM "Vehicle" v WHERE v."isActive") * `+unitDays),
		f("ايام_عمل_المركبات", TNum, "المركبات الفعالة × أيام العمل المنقضية (بلا الجمعة والعطل)", `(SELECT COUNT(*) FROM "Vehicle" v WHERE v."isActive") * `+unitWorkDays),
		f("ايام_التوقف", TNum, "مجموع أيام توقف المركبات بسبب عطل أو ضرر أو حادث خلال الشهر (من التبليغ للحل، أو لهسه إذا بعده مفتوح)",
			`(SELECT COALESCE(SUM(`+overlapHours(`i."createdAt"`, incEnd)+`), 0) / 24 FROM "VehicleIncident" i WHERE i."createdAt" < `+mE+` AND `+incEnd+` > `+mS+`)`),
		f("عدد_الاعطال", TNum, "أعطال (نوع «عطل») انبلّغت بالشهر", `(SELECT COUNT(*) FROM "VehicleIncident" i WHERE i.type = 'FAULT' AND i."createdAt" >= `+mS+` AND i."createdAt" < `+mE+`)`),
		f("الحوادث_والاضرار", TNum, "حوادث وأضرار انبلّغت بالشهر", `(SELECT COUNT(*) FROM "VehicleIncident" i WHERE i.type <> 'FAULT' AND i."createdAt" >= `+mS+` AND i."createdAt" < `+mE+`)`),
		f("عدد_الاصلاحات", TNum, "أعطال وأضرار انحلّت بالشهر", `(SELECT COUNT(*) FROM "VehicleIncident" i WHERE i."resolvedAt" >= `+mS+` AND i."resolvedAt" < `+mE+`)`),
		f("ساعات_الاصلاح", TNum, "مجموع (الحل − التبليغ) بالساعات للي انحلّت بالشهر",
			`(SELECT COALESCE(SUM(EXTRACT(epoch FROM i."resolvedAt" - i."createdAt") / 3600), 0) FROM "VehicleIncident" i WHERE i."resolvedAt" >= `+mS+` AND i."resolvedAt" < `+mE+`)`),
		f("ساعات_التشغيل", TNum, "مجموع ساعات المهمات الي خلصت بالشهر (من البداية للنهاية)",
			`(SELECT COALESCE(SUM(EXTRACT(epoch FROM m."endedAt" - m."startedAt") / 3600), 0) FROM "VehicleMission" m WHERE m."endedAt" > m."startedAt" AND m."endedAt" >= `+mS+` AND m."endedAt" < `+mE+`)`),
		f("المسافة_المقطوعة", TNum, "مجموع كيلومترات المهمات الي خلصت بالشهر",
			`(SELECT COALESCE(SUM(COALESCE(m."distanceKm", GREATEST(0, m."endOdometer" - m."startOdometer"))), 0) FROM "VehicleMission" m WHERE m."endedAt" >= `+mS+` AND m."endedAt" < `+mE+`)`),
		f("لترات_الوقود", TNum, "لترات التعبئة المسجلة بالشهر", `(SELECT COALESCE(SUM(l.liters), 0) FROM "VehicleLog" l WHERE l.type = 'FUEL' AND l."performedAt" >= `+mS+` AND l."performedAt" < `+mE+`)`),
		f("كلفة_الوقود", TMoney, "كلفة التعبئة المسجلة بالشهر", `(SELECT COALESCE(SUM(l.cost), 0) FROM "VehicleLog" l WHERE l.type = 'FUEL' AND l."performedAt" >= `+mS+` AND l."performedAt" < `+mE+`)`),
		f("كلفة_الصيانة", TMoney, "كلفة الصيانة وتبديل الدهن المسجلة بالشهر + كلفة تصليح الأعطال الي انحلّت بالشهر",
			`(SELECT COALESCE(SUM(l.cost), 0) FROM "VehicleLog" l WHERE `+unitPM+` AND l."performedAt" >= `+mS+` AND l."performedAt" < `+mE+`)
			+ (SELECT COALESCE(SUM(COALESCE(i."repairCost", i.cost)), 0) FROM "VehicleIncident" i WHERE i."resolvedAt" >= `+mS+` AND i."resolvedAt" < `+mE+`)`),
		f("صيانة_وقائية", TNum, "صيانة وتبديل دهن انسوّت بالشهر", `(SELECT COUNT(*) FROM "VehicleLog" l WHERE `+unitPM+` AND l."performedAt" >= `+mS+` AND l."performedAt" < `+mE+`)`),
		f("صيانة_تصحيحية", TNum, "أعطال انبلّغت بالشهر (تحتاج تصليح)", `(SELECT COUNT(*) FROM "VehicleIncident" i WHERE i.type = 'FAULT' AND i."createdAt" >= `+mS+` AND i."createdAt" < `+mE+`)`),
		f("صيانة_مستحقة", TNum, "صيانات موعدها الجاي (حسب آخر صيانة) وقع بالشهر لحد اليوم",
			`(SELECT COUNT(*) FROM "VehicleLog" l WHERE `+unitPM+` AND l."nextDueAt" >= `+mS+` AND l."nextDueAt" < `+mNE+`)`),
		f("صيانة_بموعدها", TNum, "منها الي انسوّت (نفس النوع لنفس المركبة) بموعدها أو قبله",
			`(SELECT COUNT(*) FROM "VehicleLog" l WHERE `+unitPM+` AND l."nextDueAt" >= `+mS+` AND l."nextDueAt" < `+mNE+`
				AND EXISTS (SELECT 1 FROM "VehicleLog" l2 WHERE l2."vehicleId" = l."vehicleId" AND l2.type = l.type AND l2."performedAt" > l."performedAt" AND l2."performedAt"::date <= l."nextDueAt"::date))`),
	))
}
