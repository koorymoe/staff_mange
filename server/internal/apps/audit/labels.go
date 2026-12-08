package audit

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ترجمة سطر التدقيق لكلام مفهوم (مثل lib/audit-labels.ts بنظام الجامعة): السبب، نوع السجل، والتعديلات حقل حقل.
// أي رمز مو مترجم ما يطلع خام: السبب ← «سبب تقني»، النوع ← «سجل»، الحقل ← «حقل آخر (…)».

// reasonAr أسباب الرفض والأحداث المكتوبة كرموز (core/authz/accounts).
var reasonAr = map[string]string{
	"no_grant":             "ما عنده صلاحية هالفعل",
	"owner_only":           "للمالك بس",
	"no_scope":             "خارج نطاقه (مو وحدته)",
	"needs_global":         "يحتاج صلاحية على كل الشركة",
	"self_company_wide":    "صلاحية على كل الشركة لنفسه — ممنوعة",
	"no_scoper":            "الفعل ما يعرف نطاق السجل",
	"no_engine":            "محرك الصلاحيات مو شغّال",
	"unknown_action":       "فعل مو معرّف",
	"kind":                 "نوع الحساب ما يسمح",
	"agent_forbidden":      "ممنوع على الوكلاء",
	"error":                "خطأ بفحص الصلاحية",
	"bad_password":         "كلمة سر غلط",
	"unknown_user":         "اسم مستخدم مو موجود",
	"inactive":             "الحساب موقوف",
	"locked":               "الحساب مقفول مؤقتاً (محاولات كثيرة)",
	"bootstrap_owner":      "إنشاء حساب المالك أول مرة",
	"out_of_scope_or_rank": "خارج نطاقه أو رتبته",
}

// targetAr أنواع السجلات (target_type).
var targetAr = map[string]string{
	"account": "حساب", "profile": "ملف شخصي", "session": "جلسة دخول", "file": "ملف مرفق",
	"org_unit": "وحدة", "org_position": "منصب", "org_assignment": "تعيين بمنصب", "org_version": "نسخة الهيكل",
	"authz_role": "دور", "authz_grant": "صلاحية استثنائية", "authz_position_role": "صلاحية منصب",
	"agent": "وكيل", "agent_action": "فعل وكيل", "agent_config": "إعداد وكيل", "agent_memory": "ذاكرة وكيل", "agent_request": "طلب وكيل", "agent_switch": "تشغيل/إيقاف الوكلاء",
	"announcement": "إعلان", "attendance_schedule": "جدول دوام", "attendance_shift_change": "تغيير شفت", "attendance_holiday": "عطلة رسمية",
	"booking": "حجز", "complaint": "شكوى", "complaint_objection": "اعتراض على شكوى", "quality_followup": "متابعة زبون", "quality_settings": "إعدادات الجودة",
	"customer": "زبون", "customer_merge": "دمج زبائن", "customer_vip_request": "طلب VIP",
	"dev_plan": "خطة تطوير", "dev_plan_item": "بند خطة تطوير", "employee_idea": "فكرة موظف", "employee_letter": "رسالة موظف", "employee_skill": "مهارة موظف",
	"employment_contract": "عقد موظف", "geo_locality": "منطقة", "gps_sim": "شريحة GPS", "it_asset": "جهاز تقني",
	"leave_request": "طلب إجازة", "leave_type": "نوع إجازة", "legacy_batch": "دفعة استيراد", "legacy_file": "ملف استيراد",
	"maintenance_contract": "عقد صيانة", "manager_request": "طلب للمدير", "media_brief": "طلب تصوير", "project": "مشروع",
	"quotation": "عرض سعر", "quotation_terms": "شروط العروض", "quotations_config": "إعدادات العروض",
	"regulation_clause": "فقرة باللائحة", "remote_config": "إعداد ساعات البيت", "remote_plan": "خطة ساعات البيت", "remote_session": "جلسة ساعات البيت",
	"repair_ticket": "تذكرة تصليح", "settings_item": "إعداد", "service": "خدمة", "service_price": "سعر خدمة", "service_price_item": "بند سعر",
	"solar_inquiry": "استفسار طاقة شمسية", "solar_settings": "إعدادات الطاقة الشمسية", "training_need": "حاجة تدريب",
	"workflow_definition": "مسار موافقة", "workflow_limit": "حد قرار", "workflow_request": "طلب موافقة",
	"payroll_salary": "راتب", "payroll_run": "كشف رواتب", "payroll_advance": "سلفة",
}

// fieldAr أسماء الحقول بالتعديلات (changes).
var fieldAr = map[string]string{
	"code": "الرمز", "nameAr": "الاسم", "name": "الاسم", "displayName": "الاسم الظاهر", "username": "اسم المستخدم", "email": "الإيميل", "phone": "الهاتف",
	"active": "فعّال", "sortOrder": "الترتيب", "unitId": "الوحدة", "unit": "الوحدة", "kindCode": "نوع المنصب", "kind": "النوع", "type": "النوع", "typeCode": "النوع",
	"allowsMultiple": "يقبل أكثر من واحد", "authorityRank": "الرتبة", "reportsTo": "يرجع لـ", "accountId": "الموظف", "account": "الموظف",
	"startDate": "من تاريخ", "endDate": "لتاريخ", "start": "البداية", "end": "النهاية", "from": "من", "to": "لـ", "date": "التاريخ", "days": "الأيام",
	"scope": "النطاق", "roleId": "الدور", "positionId": "المنصب", "parentId": "يتبع", "ownerPositionId": "منصب المسؤول",
	"theme": "المظهر", "reason": "السبب", "description": "الوصف", "note": "ملاحظة", "shift": "الشفت", "actions": "الأفعال",
	"customer": "الزبون", "created": "انشأ", "legacy": "من القديم", "dailyUsd": "السقف اليومي ($)", "services": "الخدمات",
	"uploads": "الملفات", "item": "البند", "duration": "المدة", "durationMinutes": "المدة (دقيقة)", "mode": "الوضع", "phase": "المرحلة",
	"unitLabel": "الوحدة", "totals": "المجاميع", "params": "الإعدادات", "crew": "الكادر", "vip": "VIP", "minPhotos": "أقل عدد صور",
	"assignee": "المكلّف", "skills": "المهارات", "requiresDevices": "يحتاج أجهزة", "category": "الصنف", "slaHours": "مهلة الإنجاز (ساعة)",
	"number": "الرقم", "important": "مهم", "priority": "الأولوية", "cloneFrom": "منسوخ من", "ended": "انتهى", "removed": "انشال",
	"moved": "انتقل", "usernameTag": "وسم اسم المستخدم", "archived": "مؤرشف", "status": "الحالة", "device": "الجهاز", "amount": "المبلغ",
	"title": "العنوان", "body": "النص", "price": "السعر", "stage": "المرحلة", "result": "النتيجة", "stars": "النجوم",
	// تقرير الاستيراد (legacy.import)
	"rows": "الصفوف", "same": "بلا تغيير", "create": "جديد", "update": "تحديث", "link": "ربط بموجود", "archive": "أرشيف",
	"rejected": "مرفوض", "rejectedArchived": "مرفوض ومحفوظ بالأرشيف", "error": "أخطاء", "errors": "أخطاء", "warning": "تنبيهات", "warnings": "تنبيهات",
	"block": "موانع", "blocked": "ممنوع", "batch": "الدفعة", "file": "الملف", "size": "الحجم", "sha256": "البصمة", "failed": "فشل",
}

type Change struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

var (
	codeRe = regexp.MustCompile(`^[a-z][a-z0-9_:]*$`)
	uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// ReasonAr السبب بالعربي: الرمز يترجم، والنص العربي (سبب كتبه إنسان) يطلع مثل ما هو.
func ReasonAr(r string) string {
	r = strings.TrimSpace(r)
	if v, ok := reasonAr[r]; ok {
		return v
	}
	if codeRe.MatchString(r) {
		return "سبب تقني"
	}
	return r
}

func TargetAr(t string) string {
	if v, ok := targetAr[t]; ok {
		return v
	}
	return "سجل"
}

// Short رقم السجل المختصر (#أول ٨) بدل الـUUID الطويل؛ غير الـUUID يطلع مثل ما هو.
func Short(id string) string {
	if uuidRe.MatchString(id) {
		return "#" + id[:8]
	}
	return id
}

func fieldName(k string) string {
	if v, ok := fieldAr[k]; ok {
		return v
	}
	return "حقل آخر (" + strings.Join(strings.FieldsFunc(k, func(r rune) bool { return r == '_' || r == '.' }), " ") + ")"
}

func value(v any) string {
	switch x := v.(type) {
	case nil:
		return "—"
	case bool:
		if x {
			return "نعم"
		}
		return "لا"
	case string:
		if x == "" {
			return "—"
		}
		return Short(x)
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprintf("%g", x)
	case []any:
		if len(x) == 2 {
			return "من «" + value(x[0]) + "» إلى «" + value(x[1]) + "»"
		}
		parts := make([]string, len(x))
		for i, y := range x {
			parts[i] = value(y)
		}
		return strings.Join(parts, "، ")
	case map[string]any:
		o, hasOld := x["old"]
		n, hasNew := x["new"]
		if hasOld && hasNew && len(x) == 2 {
			return "من «" + value(o) + "» إلى «" + value(n) + "»"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fieldName(k) + ": " + value(x[k])
		}
		return strings.Join(parts, "، ")
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ChangesAr التعديلات حقل حقل بالعربي (بترتيب ثابت).
func ChangesAr(raw []byte) []Change {
	out := []Change{}
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return out
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, Change{Field: fieldName(k), Value: value(m[k])})
	}
	return out
}
