"""يُدخل تصنيفات أنواع المهام وأنواعها من القائمة المعتمدة. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

آمن للتكرار: التصنيف والنوع الموجودان (بالرمز) لا يُغيَّر اسمهما ولا إعداداتهما؛ يُربط النوع الموجود بتصنيفه فقط إن كان
بلا تصنيف. الاسم المختلف عن القائمة يُعرض للمراجعة. الأنواع الجديدة بإعدادات النظام الافتراضية (تحتاج مراجعة، بلا مستند،
بلا مستويات اعتماد) وتُعدَّل من «إعدادات المهام».
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.assignments import services
from apps.assignments.models import AssignmentCategory, AssignmentType

CATALOG = (
    ("ADMIN", "المهام الإدارية", "Administrative tasks", (
        ("ADMIN_TXN", "إنجاز معاملة إدارية", "Administrative Transaction"),
        ("LETTER_PREP", "إعداد كتاب رسمي", "Official Letter Preparation"),
        ("LETTER_REVIEW", "تدقيق كتاب رسمي", "Official Letter Review"),
        ("LETTER_SIGN", "توقيع كتاب رسمي", "Official Letter Signing"),
        ("ADMIN_FOLLOWUP", "متابعة معاملة إدارية", "Administrative Follow-up"),
        ("DOC_ARCHIVE", "أرشفة وثيقة", "Document Archiving"),
        ("MAIL_HANDLING", "استلام وتسليم البريد", "Mail Handling"),
        ("ADMIN_REPORT", "إعداد تقرير إداري", "Administrative Report"),
        ("ADMIN_UPDATE", "تحديث بيانات إدارية", "Administrative Data Update"),
        ("LETTER_REPLY", "الرد على كتاب رسمي", "Official Letter Response"),
    )),
    ("HR", "مهام الموارد البشرية", "Human resources tasks", (
        ("EMP_FILE_REVIEW", "تدقيق ملف موظف", "Employee File Review"),
        ("EMP_UPDATE", "تحديث بيانات موظف", "Employee Data Update"),
        ("ADMIN_ORDER", "إصدار أمر إداري", "Administrative Order"),
        ("LEAVE_PROCESS", "معالجة طلب إجازة", "Leave Request Processing"),
        ("EMP_EVALUATION", "تقييم أداء موظف", "Employee Performance Review"),
        ("EMP_RESUMPTION", "تنظيم مباشرة موظف", "Employee Resumption"),
        ("EMP_DISENGAGEMENT", "تنظيم انفكاك موظف", "Employee Disengagement"),
        ("COMMENDATION", "إصدار كتاب شكر وتقدير", "Commendation Issuance"),
        ("ATTENDANCE_FOLLOWUP", "متابعة الحضور والانصراف", "Attendance Follow-up"),
        ("TRAINING", "تنظيم دورة تدريبية", "Training Organization"),
    )),
    ("ACADEMIC", "المهام الأكاديمية", "Academic tasks", (
        ("ACADEMIC_REVIEW", "تدقيق ملف تدريسي", "Academic Staff Review"),
        ("SCHEDULE_PREP", "إعداد جدول دراسي", "Class Schedule Preparation"),
        ("RESULTS_REVIEW", "تدقيق نتائج الطلبة", "Student Results Review"),
        ("RESULTS_APPROVAL", "المصادقة على النتائج", "Results Approval"),
        ("STUDENT_FOLLOWUP", "متابعة شؤون الطلبة", "Student Affairs Follow-up"),
        ("ACADEMIC_PLAN", "إعداد خطة علمية", "Academic Plan Preparation"),
        ("RESEARCH", "متابعة البحث العلمي", "Research Follow-up"),
        ("ACADEMIC_ACTIVITY", "تنظيم نشاط علمي", "Academic Activity"),
        ("COURSE_APPROVAL", "اعتماد مقرر دراسي", "Course Approval"),
        ("STUDENT_REVIEW", "تدقيق ملف طالب", "Student File Review"),
    )),
    ("FINANCE", "المهام المالية", "Financial tasks", (
        ("PAYMENT_REVIEW", "تدقيق طلب صرف", "Payment Request Review"),
        ("PAYMENT_APPROVAL", "المصادقة على الصرف", "Payment Approval"),
        ("FINANCIAL_REPORT", "إعداد كشف مالي", "Financial Statement Preparation"),
        ("FINANCIAL_DOC_REVIEW", "تدقيق مستند مالي", "Financial Document Review"),
        ("FINANCIAL_DUES", "متابعة المستحقات المالية", "Financial Dues Follow-up"),
        ("BUDGET_PREP", "إعداد الموازنة", "Budget Preparation"),
        ("ACCOUNT_RECON", "تسوية حسابات", "Account Reconciliation"),
    )),
    ("STORES", "مهام المخازن والعهد", "Stores and custody tasks", (
        ("MATERIAL_REQUEST", "طلب تجهيز مواد", "Material Supply Request"),
        ("STOCK_RECEIVING", "استلام مواد مخزنية", "Stock Receiving"),
        ("STOCK_ISSUANCE", "صرف مواد مخزنية", "Stock Issuance"),
        ("CUSTODY_TRANSFER", "نقل عهدة", "Custody Transfer"),
        ("STOCKTAKE", "جرد المخزون", "Inventory Stocktake"),
        ("ASSET_AUDIT", "تدقيق الموجودات", "Asset Audit"),
        ("PURCHASE_REQUEST", "طلب شراء مواد", "Purchase Request"),
        ("ASSET_MAINTENANCE", "صيانة الأصول", "Asset Maintenance"),
    )),
    ("TECH_GENERAL", "مهام تقنية وإدارية عامة", "Technical and general tasks", (
        ("TECH_SUPPORT", "معالجة طلب دعم فني", "Technical Support Request"),
        ("DEVICE_MAINTENANCE", "صيانة جهاز", "Device Maintenance"),
        ("TECH_ISSUE", "متابعة مشكلة تقنية", "Technical Issue Follow-up"),
        ("USER_CREATE", "إنشاء حساب مستخدم", "User Account Creation"),
        ("USER_PERMISSIONS", "مراجعة صلاحيات المستخدمين", "User Permissions Review"),
        ("TASK_FOLLOWUP", "متابعة تنفيذ مهمة", "Task Execution Follow-up"),
        ("MEETING_MINUTES", "إعداد محضر اجتماع", "Meeting Minutes Preparation"),
        ("MEETING_ORG", "تنظيم اجتماع", "Meeting Organization"),
        ("ADMIN_DIRECTIVE", "تنفيذ توجيه إداري", "Administrative Directive"),
    )),
)


class Command(BaseCommand):
    help = "يُدخل تصنيفات أنواع المهام وأنواعها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        categories = {row.code: row for row in AssignmentCategory.objects.all()}
        types = {row.code: row for row in AssignmentType.objects.all()}
        plan, review = [], []
        for c_order, (c_code, c_ar, c_en, rows) in enumerate(CATALOG, start=1):
            if c_code not in categories:
                plan.append(("category", c_code, c_ar, c_en, c_order * 10, None))
            for t_order, (code, name_ar, name_en) in enumerate(rows, start=1):
                row = types.get(code)
                if row is None:
                    plan.append(("type", code, name_ar, name_en, t_order, c_code))
                else:
                    if row.category_id is None:
                        plan.append(("link", code, row.name_ar, "", 0, c_code))
                    if row.name_ar != name_ar:
                        review.append(f"{code}: في النظام «{row.name_ar}» وفي القائمة «{name_ar}» — لم يُغيَّر (عدّليه من الإعدادات إن أردتِ)")
        labels = {"category": "تصنيف جديد", "type": "نوع جديد", "link": "ربط بتصنيف"}
        for kind, code, name_ar, _en, _order, parent in plan:
            self.stdout.write(f"{labels[kind]}: {code} {name_ar}" + (f" ← {parent}" if parent else ""))
        for line in review:
            self.stdout.write(self.style.WARNING(line))
        self.stdout.write(f"المجموع: {len(plan)} تغيير، {len(review)} للمراجعة.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for kind, code, name_ar, name_en, order, _parent in plan:
                if kind == "category":
                    categories[code] = services.save_category(actor=manager, values={
                        "code": code, "name_ar": name_ar, "name_en": name_en, "sort_order": order})
            for kind, code, name_ar, name_en, order, parent in plan:
                if kind == "type":
                    services.save_type(actor=manager, values={"code": code, "name_ar": name_ar, "name_en": name_en,
                                                              "category": categories[parent], "sort_order": order})
                elif kind == "link":
                    services.save_type(actor=manager, values={"category": categories[parent]}, type_id=types[code].pk)
        self.stdout.write(self.style.SUCCESS("تمت إضافة أنواع المهام وتصنيفاتها."))
