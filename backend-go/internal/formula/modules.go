package formula

import (
	"fmt"
	"sort"
	"strings"
)

// ═══ سجل الأقسام: كل قسم وخاناته ═══
//
// كل قسم = جدول بالقاعدة + خانات (اسم عربي يكتبه المالك بالمعادلة ← تعبير SQL على السجل).
// الخانات كلها قراءة من بيانات النظام الحقيقية — المعادلة ما تكتب بالقاعدة أبداً.
// القيم النصية (الحالة، النوع) تطلع بالعربي حتى يكتب: الحالة = "مكتمل".
// ⚠️ ماكو خانة بيها اسم شخص أو رقم هاتف: المعادلات تروح لماتركس، والأسماء ممنوعة على الذكاء.

// أنواع الخانات ونتائج المعادلات.
const (
	TNum   = "number"
	TMoney = "money"
	TPct   = "percent" // رقم من ١٠٠ (١٠ = ١٠٪)
	TText  = "text"
	TBool  = "yesno"
	TDate  = "date"
	TColor = "color" // نص: أحمر/أصفر/أخضر/أزرق/رمادي
)

// ResultTypes أنواع النتيجة المسموحة.
var ResultTypes = []string{TNum, TMoney, TPct, TText, TBool, TDate, TColor}

var TypeLabels = map[string]string{
	TNum: "رقم", TMoney: "مبلغ (دينار)", TPct: "نسبة ٪", TText: "نص", TBool: "صح/غلط", TDate: "تاريخ", TColor: "لون (أحمر/أصفر/أخضر)",
}

// Field خانة بالقسم.
type Field struct {
	Name string `json:"name"` // كما تنكتب بالمعادلة
	Type string `json:"type"`
	Desc string `json:"desc"`
	SQL  string `json:"-"`
}

// Module قسم بالنظام.
type Module struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Icon   string  `json:"icon"`
	Group  string  `json:"group"`
	Desc   string  `json:"desc"`
	Link   string  `json:"link"` // رابط السجل بالواجهة ({id})
	Fields []Field `json:"fields"`
	From   string  `json:"-"` // `"Table" t` (+ joins)
	Title  string  `json:"-"` // عنوان السجل بالشاشة
	Code   string  `json:"-"` // رمز قصير بلا أسماء (لماتركس)
	Where  string  `json:"-"` // السجلات الفعالة
	Search string  `json:"-"` // نص البحث
	Order  string  `json:"-"`
}

func (m *Module) FieldByNorm(n string) *Field {
	for i := range m.Fields {
		if Norm(m.Fields[i].Name) == n {
			return &m.Fields[i]
		}
	}
	return nil
}

func (m *Module) Known(n string) bool { return m.FieldByNorm(n) != nil }

func (m *Module) FieldNames() []string {
	out := make([]string, len(m.Fields))
	for i, f := range m.Fields {
		out[i] = f.Name
	}
	return out
}

// caseOf يحوّل قيمة رمزية لعربي: الحالة = "مكتمل".
func caseOf(col string, pairs ...string) string {
	var b strings.Builder
	b.WriteString("CASE " + col + "::text")
	for i := 0; i+1 < len(pairs); i += 2 {
		fmt.Fprintf(&b, " WHEN '%s' THEN '%s'", pairs[i], pairs[i+1])
	}
	b.WriteString(" ELSE " + col + "::text END")
	return b.String()
}

const bd = "baghdad_today()"

var modules []*Module
var moduleByKey = map[string]*Module{}

func reg(m *Module) {
	if moduleByKey[m.Key] != nil {
		panic("قسم مكرر: " + m.Key)
	}
	seen := map[string]bool{}
	for _, f := range m.Fields {
		n := Norm(f.Name)
		if seen[n] || reserved(n) || builtinVar(n) {
			panic("خانة مكررة أو محجوزة: " + m.Key + "." + f.Name)
		}
		if _, isFn := funcs[n]; isFn {
			panic("خانة باسم دالة: " + m.Key + "." + f.Name)
		}
		seen[n] = true
	}
	modules = append(modules, m)
	moduleByKey[m.Key] = m
}

// Modules كل الأقسام بترتيبها.
func Modules() []*Module { return modules }

// ModuleByKey القسم أو nil.
func ModuleByKey(k string) *Module { return moduleByKey[k] }

// ModuleKeys للقيود والتحقق.
func ModuleKeys() []string {
	out := make([]string, 0, len(modules))
	for _, m := range modules {
		out = append(out, m.Key)
	}
	sort.Strings(out)
	return out
}

func f(name, typ, desc, sql string) Field { return Field{Name: name, Type: typ, Desc: desc, SQL: sql} }

func init() {
	// ═══ مركز القيادة: المشاريع والمقاولات ═══
	pmStatus := caseOf("t.status", "lead", "عميل محتمل", "tender", "مناقصة", "contracted", "متعاقد", "active", "شغال", "on_hold", "متوقف", "closing", "بالإغلاق", "closed", "مغلق", "cancelled", "ملغي")
	pmKind := caseOf("t.kind", "solar", "طاقة شمسية", "electrical", "كهرباء", "construction", "إنشاء", "finishing", "تشطيب", "maintenance", "صيانة", "real_estate", "عقار", "other", "أخرى")
	taskW := `FROM "PmTask" k WHERE k."projectId" = t.id AND k."archivedAt" IS NULL`
	reg(&Module{
		Key: "pm_projects", Label: "مشاريع مركز القيادة", Icon: "🏗️", Group: "مركز القيادة",
		Desc: "كل مشروع مقاولات: العقد والجدول والكلفة والفلوس", Link: "",
		From: `"PmProject" t`, Title: `t.code || ' — ' || t.name`, Code: `t.code`, Where: `t."archivedAt" IS NULL`,
		Search: `t.code || ' ' || t.name`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("قيمة_العقد", TMoney, "قيمة العقد ويا الزبون", `t."contractValue"`),
			f("نسبة_المقدمة", TPct, "نسبة المقدمة من العقد (١٠ = ١٠٪)", `t."advancePct"`),
			f("نسبة_المحتجز", TPct, "نسبة المحتجز (الضمان) من كل مستخلص", `t."retentionPct"`),
			f("تاريخ_البدء", TDate, "بداية المشروع", `t."startDate"`),
			f("تاريخ_الانتهاء", TDate, "نهاية المشروع حسب العقد", `t."endDate"`),
			f("تاريخ_التسليم", TDate, "يوم التسليم الفعلي (فارغ إذا ما تسلّم)", `t."handoverDate"`),
			f("اشهر_الضمان", TNum, "مدة الضمان بالأشهر بعد التسليم", `t."dlpMonths"`),
			f("الحالة", TText, "عميل محتمل · مناقصة · متعاقد · شغال · متوقف · بالإغلاق · مغلق · ملغي", pmStatus),
			f("النوع", TText, "طاقة شمسية · كهرباء · إنشاء · تشطيب · صيانة · عقار · أخرى", pmKind),
			f("الميزانية", TMoney, "مجموع (الكمية × كلفة الوحدة) بجدول الكميات", `(SELECT COALESCE(SUM(b.qty * b."unitCost"), 0) FROM "PmBoqItem" b WHERE b."projectId" = t.id AND b."archivedAt" IS NULL)`),
			f("قيمة_البنود", TMoney, "مجموع (الكمية × سعر البيع) بجدول الكميات", `(SELECT COALESCE(SUM(b.qty * b."unitPrice"), 0) FROM "PmBoqItem" b WHERE b."projectId" = t.id AND b."archivedAt" IS NULL)`),
			f("المنجز", TMoney, "قيمة المنجز: مجموع (الكمية المنجزة × سعر البيع)", `(SELECT COALESCE(SUM(b."doneQty" * b."unitPrice"), 0) FROM "PmBoqItem" b WHERE b."projectId" = t.id AND b."archivedAt" IS NULL)`),
			f("الانجاز", TPct, "نسبة الإنجاز الفعلية من مراحل الجدول (موزونة) — فارغ إذا ماكو جدول", `(SELECT ROUND(SUM(k.weight * k.progress) / NULLIF(SUM(k.weight), 0), 1) `+taskW+`)`),
			f("المخطط", TPct, "النسبة المفروض توصلها لهذا اليوم حسب الجدول — فارغ إذا ماكو جدول",
				`(SELECT ROUND(100 * SUM(k.weight * LEAST(1, GREATEST(0, (`+bd+` - k."plannedStart" + 1)::numeric / NULLIF(k."plannedEnd" - k."plannedStart" + 1, 0)))) / NULLIF(SUM(k.weight), 0), 1) `+taskW+`)`),
			f("المصروف", TMoney, "مجموع المصاريف الفعلية على المشروع (غير الملغاة)", `(SELECT COALESCE(SUM(c.amount), 0) FROM "PmCost" c WHERE c."projectId" = t.id AND c."voidedAt" IS NULL)`),
			f("المفوتر", TMoney, "مجموع الدفعات الي انطلبت من الزبون", `(SELECT COALESCE(SUM(x.amount), 0) FROM "PmBilling" x WHERE x."projectId" = t.id AND x."voidedAt" IS NULL AND x.status <> 'planned')`),
			f("المقبوض", TMoney, "مجموع الي استلمناه من الزبون", `(SELECT COALESCE(SUM(x."paidAmount"), 0) FROM "PmBilling" x WHERE x."projectId" = t.id AND x."voidedAt" IS NULL)`),
			f("عدد_المستخلصات", TNum, "المستخلصات المعتمدة أو المدفوعة", `(SELECT COUNT(*) FROM "PmCertificate" c WHERE c."projectId" = t.id AND c."voidedAt" IS NULL AND c."subcontractId" IS NULL AND c.status <> 'draft')`),
			f("مراحل_متأخرة", TNum, "مراحل فات موعد انتهائها وما خلصت", `(SELECT COUNT(*) `+taskW+` AND k."plannedEnd" < `+bd+` AND k.progress < 100)`),
			f("عدد_المراحل", TNum, "عدد مراحل الجدول", `(SELECT COUNT(*) `+taskW+`)`),
		},
	})
	reg(&Module{
		Key: "pm_certificates", Label: "المستخلصات", Icon: "🧾", Group: "مركز القيادة",
		Desc: "مستخلصات الزبون والباطن", Link: "",
		From:  `"PmCertificate" t JOIN "PmProject" p ON p.id = t."projectId"`,
		Title: `p.code || ' — مستخلص ' || t.seq || CASE WHEN t."subcontractId" IS NOT NULL THEN ' (باطن)' ELSE '' END`,
		Code:  `p.code || '/م' || t.seq`, Where: `t."voidedAt" IS NULL`, Search: `p.code || ' ' || p.name`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("التسلسل", TNum, "رقم المستخلص بالمشروع", `t.seq`),
			f("نهاية_الفترة", TDate, "آخر يوم بفترة المستخلص", `t."periodEnd"`),
			f("المنجز_التراكمي", TMoney, "المنجز من البداية لحد هالمستخلص", `t."grossToDate"`),
			f("المنجز_السابق", TMoney, "المنجز بالمستخلصات السابقة", `t."prevGross"`),
			f("منجز_الفترة", TMoney, "المنجز بهالفترة بس", `t."thisGross"`),
			f("المحتجز", TMoney, "المبلغ المحجوز ضمان", `t.retention`),
			f("استرداد_المقدمة", TMoney, "الي انسترد من المقدمة", `t."advanceRecovery"`),
			f("الخصومات", TMoney, "الخصومات اليدوية", `t.deductions`),
			f("الصافي", TMoney, "الصافي المستحق", `t.net`),
			f("المدفوع", TMoney, "الي اندفع منه", `t."paidAmount"`),
			f("الحالة", TText, "مسودة · معتمد · مدفوع", caseOf("t.status", "draft", "مسودة", "approved", "معتمد", "paid", "مدفوع")),
			f("باطن", TBool, "صح إذا مستخلص مقاول باطن", `t."subcontractId" IS NOT NULL`),
			f("قيمة_العقد", TMoney, "قيمة عقد المشروع", `p."contractValue"`),
			f("نسبة_المحتجز", TPct, "نسبة المحتجز بعقد المشروع", `p."retentionPct"`),
			f("نسبة_المقدمة", TPct, "نسبة المقدمة بعقد المشروع", `p."advancePct"`),
		},
	})
	reg(&Module{
		Key: "pm_boq", Label: "بنود جدول الكميات", Icon: "📋", Group: "مركز القيادة",
		Desc: "كل بند: كميته وكلفته وسعره والمنجز", Link: "",
		From: `"PmBoqItem" t JOIN "PmProject" p ON p.id = t."projectId"`, Title: `p.code || ' — ' || t.code || ' ' || left(t.description, 60)`,
		Code: `p.code || '/' || t.code`, Where: `t."archivedAt" IS NULL AND p."archivedAt" IS NULL`, Search: `p.code || ' ' || t.code || ' ' || t.description`, Order: `p.code, t.code`,
		Fields: []Field{
			f("الكمية", TNum, "كمية البند", `t.qty`),
			f("الكمية_المنجزة", TNum, "المنجز من الكمية", `t."doneQty"`),
			f("كلفة_الوحدة", TMoney, "كلفة الوحدة علينا", `t."unitCost"`),
			f("سعر_الوحدة", TMoney, "سعر بيع الوحدة للزبون", `t."unitPrice"`),
			f("نسبة_غير_المباشر", TPct, "نسبة المصاريف غير المباشرة بتحليل السعر", `t."overheadPct"`),
			f("نسبة_الربح", TPct, "نسبة الربح بتحليل السعر", `t."profitPct"`),
			f("القسم", TText, "قسم البند بالجدول", `t.section`),
			f("الوحدة", TText, "وحدة القياس (م٢، م٣، عدد…)", `t.unit`),
			f("مصروف_البند", TMoney, "المصاريف المسجلة على هالبند", `(SELECT COALESCE(SUM(c.amount), 0) FROM "PmCost" c WHERE c."boqItemId" = t.id AND c."voidedAt" IS NULL)`),
		},
	})
	reg(&Module{
		Key: "pm_tasks", Label: "مراحل الجدول الزمني", Icon: "🗓️", Group: "مركز القيادة",
		Desc: "مراحل كل مشروع ومواعيدها", Link: "",
		From: `"PmTask" t JOIN "PmProject" p ON p.id = t."projectId"`, Title: `p.code || ' — ' || t.name`,
		Code: `p.code || '/' || COALESCE(t.code, left(t.id, 6))`, Where: `t."archivedAt" IS NULL AND p."archivedAt" IS NULL`, Search: `p.code || ' ' || t.name`, Order: `p.code, t."sortOrder"`,
		Fields: []Field{
			f("الوزن", TNum, "وزن المرحلة من المشروع", `t.weight`),
			f("البدء_المخطط", TDate, "", `t."plannedStart"`),
			f("الانتهاء_المخطط", TDate, "", `t."plannedEnd"`),
			f("البدء_الفعلي", TDate, "فارغ إذا ما بدت", `t."actualStart"`),
			f("الانتهاء_الفعلي", TDate, "فارغ إذا ما خلصت", `t."actualEnd"`),
			f("الانجاز", TPct, "نسبة إنجاز المرحلة", `t.progress`),
		},
	})
	reg(&Module{
		Key: "pm_subcontracts", Label: "عقود الباطن", Icon: "🤝", Group: "مركز القيادة",
		Desc: "عقود المقاولين الثانويين", Link: "",
		From: `"PmSubcontract" t JOIN "PmProject" p ON p.id = t."projectId"`, Title: `p.code || ' — ' || t.code || ' ' || t.title`,
		Code: `p.code || '/' || t.code`, Where: `t."archivedAt" IS NULL`, Search: `p.code || ' ' || t.code || ' ' || t.title`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("قيمة_العقد", TMoney, "قيمة عقد الباطن", `t.value`),
			f("نسبة_المحتجز", TPct, "", `t."retentionPct"`),
			f("المقدمة", TMoney, "المقدمة المدفوعة للمقاول", `t."advanceAmount"`),
			f("تاريخ_البدء", TDate, "", `t."startDate"`),
			f("تاريخ_الانتهاء", TDate, "", `t."endDate"`),
			f("الحالة", TText, "شغال · مكتمل · منهي", caseOf("t.status", "active", "شغال", "completed", "مكتمل", "terminated", "منهي")),
			f("المحتجز_المطلق", TMoney, "الي انطلق من المحتجز", `t."retentionReleased"`),
			f("المستخلص_له", TMoney, "مجموع صافي مستخلصاته المعتمدة", `(SELECT COALESCE(SUM(c.net), 0) FROM "PmCertificate" c WHERE c."subcontractId" = t.id AND c."voidedAt" IS NULL AND c.status <> 'draft')`),
			f("المدفوع_له", TMoney, "الي اندفعله من مستخلصاته", `(SELECT COALESCE(SUM(c."paidAmount"), 0) FROM "PmCertificate" c WHERE c."subcontractId" = t.id AND c."voidedAt" IS NULL)`),
		},
	})
	reg(&Module{
		Key: "pm_sales", Label: "بيع الوحدات السكنية", Icon: "🏘️", Group: "العقارات",
		Desc: "كل بيعة: السعر والأقساط والمقبوض", Link: "",
		From: `"PmSale" t JOIN "PmSaleUnit" u ON u.id = t."unitId"`, Title: `t.code || ' — وحدة ' || u.code`,
		Code: `t.code`, Where: `true`, Search: `t.code || ' ' || u.code`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("السعر", TMoney, "سعر البيع", `t.price`),
			f("تاريخ_البيع", TDate, "", `t."saleDate"`),
			f("نسبة_الوسيط", TPct, "عمولة الوسيط", `t."brokerPct"`),
			f("الحالة", TText, "فعالة · ملغية", caseOf("t.status", "active", "فعالة", "cancelled", "ملغية")),
			f("تاريخ_الاستلام", TDate, "يوم تسليم الوحدة للمشتري", `t."deliveredOn"`),
			f("المساحة", TNum, "مساحة الوحدة م٢", `u.area`),
			f("الطابق", TNum, "", `u.floor`),
			f("الغرف", TNum, "", `u.rooms`),
			f("السعر_الاساسي", TMoney, "السعر المعلن للوحدة", `u."basePrice"`),
			f("نوع_الوحدة", TText, "", `u.kind`),
			f("مجموع_الاقساط", TMoney, "مجموع كل الأقساط", `(SELECT COALESCE(SUM(i.amount), 0) FROM "PmSaleInstallment" i WHERE i."saleId" = t.id AND i."voidedAt" IS NULL)`),
			f("المستحق_لليوم", TMoney, "الأقساط الي حل موعدها لحد اليوم", `(SELECT COALESCE(SUM(i.amount), 0) FROM "PmSaleInstallment" i WHERE i."saleId" = t.id AND i."voidedAt" IS NULL AND i."dueDate" <= `+bd+`)`),
			f("المقبوض", TMoney, "الي استلمناه", `(SELECT COALESCE(SUM(r.amount), 0) FROM "PmSaleReceipt" r JOIN "PmSaleInstallment" i ON i.id = r."installmentId" WHERE i."saleId" = t.id AND r."voidedAt" IS NULL AND i."voidedAt" IS NULL)`),
		},
	})
	reg(&Module{
		Key: "re_leases", Label: "عقود الإيجار", Icon: "🏢", Group: "العقارات",
		Desc: "كل إيجار: المبلغ والمستحق والمقبوض", Link: "",
		From: `"ReLease" t JOIN "ReUnit" u ON u.id = t."unitId"`, Title: `t.code || ' — وحدة ' || u.code`,
		Code: `t.code`, Where: `true`, Search: `t.code || ' ' || u.code`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("الايجار_الشهري", TMoney, "", `t."monthlyRent"`),
			f("دورة_الدفع", TNum, "كل كم شهر يندفع (١، ٣، ٦، ١٢)", `t."cycleMonths"`),
			f("التامين", TMoney, "مبلغ التأمين", `t.deposit`),
			f("التامين_المسترد", TMoney, "", `t."depositRefunded"`),
			f("تاريخ_البدء", TDate, "", `t."startDate"`),
			f("تاريخ_الانتهاء", TDate, "", `t."endDate"`),
			f("الحالة", TText, "فعال · منتهي", caseOf("t.status", "active", "فعال", "ended", "منتهي")),
			f("المساحة", TNum, "مساحة الوحدة م٢", `u.area`),
			f("الايجار_المطلوب", TMoney, "الإيجار المعلن للوحدة", `u."askingRent"`),
			f("المستحق_لليوم", TMoney, "المطالبات الي حل موعدها", `(SELECT COALESCE(SUM(c.amount), 0) FROM "ReCharge" c WHERE c."leaseId" = t.id AND c."voidedAt" IS NULL AND c."dueDate" <= `+bd+`)`),
			f("المقبوض", TMoney, "الي استلمناه", `(SELECT COALESCE(SUM(p.amount), 0) FROM "RePayment" p JOIN "ReCharge" c ON c.id = p."chargeId" WHERE c."leaseId" = t.id AND p."voidedAt" IS NULL AND c."voidedAt" IS NULL)`),
		},
	})

	// ═══ نظام الشركة ═══
	bkStatus := caseOf("t.status", "PENDING", "معلق", "CONFIRMED", "مؤكد", "IN_PROGRESS", "قيد التنفيذ", "COMPLETED", "مكتمل", "CANCELLED", "ملغي", "WAITING", "بالانتظار", "PARTIAL", "جزئي")
	bkType := caseOf(`t."bookingType"`, "REGULAR", "عادي", "MAINTENANCE", "صيانة", "INTERNAL", "داخلي", "SOLAR", "طاقة شمسية", "SURVEY", "كشف", "COMPLAINT", "شكوى", "DECOR", "ديكور")
	reg(&Module{
		Key: "bookings", Label: "الحجوزات", Icon: "📋", Group: "نظام الشركة",
		Desc: "كل حجز: السعر والمبالغ والمواعيد والحالة", Link: "/bookings",
		From: `"Booking" t`, Title: `COALESCE(t.code, '#' || t."sequenceNumber")`, Code: `COALESCE(t.code, '#' || t."sequenceNumber")`,
		Where: `t."archivedAt" IS NULL`, Search: `COALESCE(t.code, '') || ' ' || t."sequenceNumber"`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("السعر_المعروض", TMoney, "السعر المتفق عليه ويا الزبون", `t."quotedPrice"`),
			f("المبلغ_المستلم", TMoney, "الي استلمه الكادر", `t."amountCollected"`),
			f("المقدمة", TMoney, "المقدمة المدفوعة", `t."advancePaid"`),
			f("عدد_الاجهزة", TNum, "", `t."deviceCount"`),
			f("عدد_الانظمة", TNum, "", `t."systemCount"`),
			f("الحالة", TText, "معلق · مؤكد · قيد التنفيذ · مكتمل · ملغي · بالانتظار · جزئي", bkStatus),
			f("النوع", TText, "عادي · صيانة · داخلي · طاقة شمسية · كشف · شكوى · ديكور", bkType),
			f("الاولوية", TText, "عادي · مستعجل", caseOf("t.priority", "NORMAL", "عادي", "URGENT", "مستعجل")),
			f("موعد_الحجز", TDate, "", `baghdad_date(t."scheduledAt")`),
			f("تاريخ_الانجاز", TDate, "فارغ إذا ما خلص", `baghdad_date(t."completedAt")`),
			f("تاريخ_الانشاء", TDate, "", `baghdad_date(t."createdAt")`),
			f("دقائق_الاستجابة", TNum, "", `t."responseMinutes"`),
			f("مرات_التاجيل", TNum, "", `t."postponeCount"`),
			f("محاولات_الاتصال", TNum, "", `t."contactAttempts"`),
			f("عدد_الكادر", TNum, "عدد الموظفين المكلّفين", `(SELECT COUNT(*) FROM "BookingAssignment" a WHERE a."bookingId" = t.id)`),
			f("المبلغ_مؤكد", TBool, "المحاسبة أكدت المبلغ", `t."amountVerified"`),
			f("عدد_الشكاوى", TNum, "الشكاوى على هالحجز", `(SELECT COUNT(*) FROM "Complaint" c WHERE c."bookingId" = t.id)`),
		},
	})
	reg(&Module{
		Key: "projects", Label: "المشاريع (نظام الشركة)", Icon: "🏗️", Group: "نظام الشركة",
		Desc: "مشاريع الشركة ومراحلها ودفعاتها", Link: "/projects",
		From: `"Project" t`, Title: `t.code`, Code: `t.code`, Where: `true`, Search: `t.code || ' ' || COALESCE(t."workType", '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("المرحلة", TText, "مرحلة المشروع كما تنكتب بالنظام", `t.stage`),
			f("نوع_العمل", TText, "", `t."workType"`),
			f("الاولوية", TText, "", `t.priority`),
			f("قيمة_العقد", TMoney, "قيمة العقد المسجلة — فارغ إذا ما انسجلت", `(SELECT v.amount FROM "ProjectContractValue" v WHERE v."projectId" = t.id)`),
			f("المدفوع", TMoney, "مجموع الدفعات (غير الملغاة)", `(SELECT COALESCE(SUM(x.amount), 0) FROM "ProjectPayment" x WHERE x."projectId" = t.id AND x."cancelledAt" IS NULL)`),
			f("المدفوع_المؤكد", TMoney, "الدفعات الي المحاسب أكدها", `(SELECT COALESCE(SUM(x.amount), 0) FROM "ProjectPayment" x WHERE x."projectId" = t.id AND x."cancelledAt" IS NULL AND x."verifiedAt" IS NOT NULL)`),
			f("موعد_التسليم", TDate, "فارغ إذا ما مكتوب كتاريخ", `CASE WHEN t."deliveryDate" ~ '^\d{4}-\d{2}-\d{2}' THEN left(t."deliveryDate", 10)::date END`),
			f("تاريخ_الانشاء", TDate, "", `baghdad_date(t."createdAt")`),
			f("بانتظار_الزبون_من", TDate, "من يوم انتظار رد الزبون — فارغ إذا مو بالانتظار", `baghdad_date(t."waitingCustomerSince")`),
			f("عنده_عقد", TBool, "العقد مرفوع", `t."contractPdfBase64" IS NOT NULL`),
			f("عنده_عقد_موقع", TBool, "العقد الموقّع مرفوع", `t."signedContractPdfBase64" IS NOT NULL`),
		},
	})
	reg(&Module{
		Key: "quotations", Label: "عروض الأسعار", Icon: "📄", Group: "نظام الشركة",
		Desc: "كل عرض: المجموع والخصم والضريبة والحالة", Link: "/quotations",
		From: `"Quotation" t`, Title: `COALESCE(t."quotationNumber", left(t.id, 8))`, Code: `COALESCE(t."quotationNumber", left(t.id, 8))`,
		Where: `true`, Search: `COALESCE(t."quotationNumber", '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("المجموع", TMoney, "المجموع قبل الخصم", `t."grandTotal"`),
			f("نسبة_الخصم", TPct, "", `t."discountPercent"`),
			f("قيمة_الخصم", TMoney, "", `t."discountValue"`),
			f("الصافي", TMoney, "بعد الخصم", `t."netTotal"`),
			f("نسبة_الضريبة", TPct, "", `t."taxPercent"`),
			f("قيمة_الضريبة", TMoney, "", `t."taxValue"`),
			f("الحالة", TText, "جديد · مرسل · مقبول · مرفوض", caseOf("t.status", "NEW", "جديد", "SENT", "مرسل", "ACCEPTED", "مقبول", "REJECTED", "مرفوض")),
			f("تاريخ_الانشاء", TDate, "", `baghdad_date(t."createdAt")`),
			f("صالح_لغاية", TDate, "", `t."validUntil"`),
			f("عدد_البنود", TNum, "", `(SELECT COUNT(*) FROM "QuotationItem" i WHERE i."quotationId" = t.id)`),
			f("مرتبط_بمشروع", TBool, "", `t."projectId" IS NOT NULL`),
		},
	})
	reg(&Module{
		Key: "leader_invoices", Label: "فواتير الخدمة", Icon: "🧾", Group: "نظام الشركة",
		Desc: "فواتير الليدر بعد كل حجز", Link: "/leader-invoices",
		From: `"LeaderInvoice" t`, Title: `COALESCE(t."accountingCode", left(t.id, 8))`, Code: `COALESCE(t."accountingCode", left(t.id, 8))`,
		Where: `t."revokedAt" IS NULL`, Search: `COALESCE(t."accountingCode", '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("كلفة_التنفيذ", TMoney, "", `t."executionCost"`),
			f("مجموع_المواد", TMoney, "", `t."materialsTotal"`),
			f("الخصم", TMoney, "", `t."discountValue"`),
			f("الصافي", TMoney, "", `t."netTotal"`),
			f("عدد_الاجهزة", TNum, "", `t."totalDeviceCount"`),
			f("الحالة", TText, "حالة الفاتورة كما بالنظام", `t.status`),
			f("مجانية", TBool, "", `t."isFree"`),
			f("المبلغ_المدقق", TMoney, "المبلغ بعد التدقيق — فارغ إذا ما تدققت", `t."auditedAmount"`),
			f("حكم_التدقيق", TText, "", `t."auditVerdict"`),
			f("تاريخ_الانشاء", TDate, "", `baghdad_date(t."createdAt")`),
		},
	})
	reg(&Module{
		Key: "customers", Label: "الزبائن", Icon: "🧑‍💼", Group: "نظام الشركة",
		Desc: "كل زبون: حجوزاته ومدفوعاته وشكاويه", Link: "/customers",
		From: `"Customer" t`, Title: `'زبون #' || t."customerCode" || ' — ' || t.name`, Code: `'زبون #' || t."customerCode"`,
		Where: `true`, Search: `t."customerCode"::text || ' ' || t.name`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("عدد_الحجوزات", TNum, "", `(SELECT COUNT(*) FROM "Booking" b WHERE b."customerId" = t.id AND b."archivedAt" IS NULL)`),
			f("الحجوزات_المكتملة", TNum, "", `(SELECT COUNT(*) FROM "Booking" b WHERE b."customerId" = t.id AND b.status = 'COMPLETED')`),
			f("مجموع_المدفوع", TMoney, "مجموع المبالغ المستلمة من حجوزاته", `(SELECT COALESCE(SUM(b."amountCollected"), 0) FROM "Booking" b WHERE b."customerId" = t.id AND b."archivedAt" IS NULL)`),
			f("عدد_الشكاوى", TNum, "", `(SELECT COUNT(*) FROM "Complaint" c WHERE c."customerId" = t.id)`),
			f("اخر_حجز", TDate, "تاريخ آخر حجز — فارغ إذا ماكو", `(SELECT baghdad_date(MAX(b."scheduledAt")) FROM "Booking" b WHERE b."customerId" = t.id)`),
			f("تاريخ_التسجيل", TDate, "", `baghdad_date(t."createdAt")`),
			f("ادعاءات_كاذبة", TNum, "", `t."falseClaimCount"`),
		},
	})
	reg(&Module{
		Key: "employees", Label: "الموظفين", Icon: "👥", Group: "نظام الشركة",
		Desc: "بيانات الموظف الوظيفية وشغله", Link: "/employee-dossier",
		From: `"Employee" t`, Title: `t.name`, Code: `'موظف ' || left(t.id, 6)`,
		Where: `t.status = 'ACTIVE' AND t.role <> 'OWNER'`, Search: `t.name || ' ' || COALESCE(t."jobTitle", '')`, Order: `t.name`,
		Fields: []Field{
			f("الراتب", TMoney, "", `t.salary`),
			f("سنوات_الخبرة", TNum, "", `t."experienceYears"`),
			f("تاريخ_التعيين", TDate, "", `t."hireDate"`),
			f("نهاية_العقد", TDate, "", `t."contractEndDate"`),
			f("المستوى", TNum, "المستوى الوظيفي", `t."jobLevel"`),
			f("ليدر", TBool, "", `t."isLeader"`),
			f("متدرب", TBool, "", `t."isTrainee"`),
			f("الدور", TText, "الدور بالنظام (بالإنگليزي مثل TECHNICIAN)", `t.role::text`),
			f("الاجازات_الشهرية", TNum, "", `t."monthlyLeaves"`),
			f("حجوزات_الشهر", TNum, "حجوزات مكتملة هالشهر هو مكلّف بيها", `(SELECT COUNT(DISTINCT b.id) FROM "BookingAssignment" a JOIN "Booking" b ON b.id = a."bookingId" WHERE a."employeeId" = t.id AND b.status = 'COMPLETED' AND date_trunc('month', baghdad_date(b."completedAt")) = date_trunc('month', `+bd+`))`),
			f("شكاوى_الشهر", TNum, "شكاوى مرتبطة بيه آخر ٣٠ يوم", `(SELECT COUNT(*) FROM "Complaint" c WHERE c."relatedEmployeeId" = t.id AND c."createdAt" >= now() - interval '30 days')`),
		},
	})
	reg(&Module{
		Key: "complaints", Label: "الشكاوى", Icon: "📣", Group: "نظام الشركة",
		Desc: "شكاوى الزبائن وحلها", Link: "/complaints",
		From: `"Complaint" t`, Title: `'شكوى ' || left(t.id, 6)`, Code: `'شكوى ' || left(t.id, 6)`, Where: `true`, Search: `left(t.id, 8)`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("الحالة", TText, "جديدة · قيد المعالجة · محلولة · مغلقة", caseOf("t.status", "NEW", "جديدة", "IN_PROGRESS", "قيد المعالجة", "RESOLVED", "محلولة", "CLOSED", "مغلقة")),
			f("النوع", TText, "", `t.type`),
			f("تاريخ_الشكوى", TDate, "", `baghdad_date(t."createdAt")`),
			f("تاريخ_الحل", TDate, "فارغ إذا ما انحلت", `baghdad_date(t."resolvedAt")`),
			f("تقييم_الزبون", TNum, "", `t."customerRating"`),
			f("مرات_عدم_الرد", TNum, "", `t."noAnswerCount"`),
			f("تم_الاتصال", TBool, "", `t."contactedAt" IS NOT NULL`),
		},
	})
	reg(&Module{
		Key: "procurement", Label: "طلبات المواد والمشتريات", Icon: "🛒", Group: "المشتريات والمخازن",
		Desc: "طلبات المواد وكلفتها", Link: "/procurement",
		From: `"ProcurementRequest" t`, Title: `COALESCE(t.code, left(t.id, 8))`, Code: `COALESCE(t.code, left(t.id, 8))`, Where: `true`, Search: `COALESCE(t.code, '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("الكلفة", TMoney, "", `t."totalCost"`),
			f("الحالة", TText, "معلق · قيد التجهيز · مجهز · مرفوض", caseOf("t.status", "PENDING", "معلق", "IN_PROGRESS", "قيد التجهيز", "FULFILLED", "مجهز", "REJECTED", "مرفوض")),
			f("النوع", TText, "", `t."requestType"`),
			f("تاريخ_الطلب", TDate, "", `baghdad_date(t."createdAt")`),
			f("تاريخ_التجهيز", TDate, "", `baghdad_date(t."fulfilledAt")`),
			f("عدد_المواد", TNum, "", `(SELECT COUNT(*) FROM "ProcurementItem" i WHERE i."requestId" = t.id)`),
			f("مجموع_المواد", TMoney, "مجموع أسعار المواد بالطلب", `(SELECT COALESCE(SUM(i."totalPrice"), 0) FROM "ProcurementItem" i WHERE i."requestId" = t.id)`),
		},
	})
	reg(&Module{
		Key: "materials", Label: "المواد والمخزن", Icon: "📦", Group: "المشتريات والمخازن",
		Desc: "أسعار المواد وكمياتها بالمخزن", Link: "/products",
		From: `"Material" t`, Title: `t.name`, Code: `COALESCE(t.code, t.name)`, Where: `true`, Search: `t.name || ' ' || COALESCE(t.code, '')`, Order: `t.name`,
		Fields: []Field{
			f("سعر_البيع", TMoney, "", `t."sellPrice"`),
			f("ربح_الوحدة", TMoney, "", `t."profitPerUnit"`),
			f("سعر_الجملة", TMoney, "", `t."wholesalePrice"`),
			f("الكمية_بالمخزن", TNum, "", `t."stockQty"`),
			f("اخر_جرد", TDate, "", `baghdad_date(t."stockCountedAt")`),
		},
	})
	reg(&Module{
		Key: "expenses", Label: "المصاريف", Icon: "💸", Group: "الحسابات",
		Desc: "مصاريف الموظفين", Link: "/expenses",
		From: `"Expense" t`, Title: `'مصروف ' || left(t.id, 6)`, Code: `'مصروف ' || left(t.id, 6)`, Where: `true`, Search: `COALESCE(t.description, '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("المبلغ", TMoney, "", `t.amount`),
			f("الحالة", TText, "معلق · موافق · مرفوض", caseOf("t.status", "PENDING", "معلق", "APPROVED", "موافق", "REJECTED", "مرفوض")),
			f("التاريخ", TDate, "", `baghdad_date(t."createdAt")`),
			f("على_حجز", TBool, "", `t."bookingId" IS NOT NULL`),
		},
	})
	reg(&Module{
		Key: "credits", Label: "الآجل", Icon: "⏳", Group: "الحسابات",
		Desc: "المبالغ الآجلة على الزبائن وتسديدها", Link: "/credits",
		From: `"CreditSale" t`, Title: `t.title`, Code: `'آجل ' || left(t.id, 6)`, Where: `true`, Search: `t.title`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("المبلغ", TMoney, "", `t.amount`),
			f("المسدد", TMoney, "", `(SELECT COALESCE(SUM(p.amount), 0) FROM "CreditPayment" p WHERE p."creditId" = t.id)`),
			f("تاريخ_الاستحقاق", TDate, "", `t."dueDate"`),
			f("مسدد_بالكامل", TBool, "", `t."settledAt" IS NOT NULL`),
			f("تاريخ_الانشاء", TDate, "", `baghdad_date(t."createdAt")`),
		},
	})
	reg(&Module{
		Key: "vehicles", Label: "المركبات", Icon: "🚗", Group: "العدد والمركبات",
		Desc: "سيارات الشركة", Link: "/vehicles",
		From: `"Vehicle" t`, Title: `t.name || ' ' || COALESCE(t."plateNumber", '')`, Code: `COALESCE(t."plateNumber", t.name)`, Where: `true`, Search: `t.name || ' ' || COALESCE(t."plateNumber", '')`, Order: `t.name`,
		Fields: []Field{
			f("سنة_الصنع", TNum, "", `t.year`),
			f("العداد", TNum, "قراءة العداد الحالية (كم)", `t."currentOdometer"`),
			f("فعالة", TBool, "", `t."isActive"`),
			f("الحالة", TText, "", `t.condition`),
			f("نوع_الوقود", TText, "", `t."fuelType"`),
			f("النوع", TText, "", `t.type`),
		},
	})
	reg(&Module{
		Key: "maintenance_contracts", Label: "عقود الصيانة الدورية", Icon: "🔄", Group: "نظام الشركة",
		Desc: "زيارات الصيانة الدورية للزبائن", Link: "/maintenance-contracts",
		From: `"MaintenanceContract" t`, Title: `'عقد صيانة ' || left(t.id, 6)`, Code: `'عقد صيانة ' || left(t.id, 6)`, Where: `true`, Search: `COALESCE(t.address, '')`, Order: `t."createdAt" DESC`,
		Fields: []Field{
			f("كل_كم_شهر", TNum, "", `t."intervalMonths"`),
			f("الزيارة_الجاية", TDate, "", `t."nextVisitDate"`),
			f("فعال", TBool, "", `t.active`),
		},
	})
}
