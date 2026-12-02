"""يُدخل أنواع الكتب والتصنيفات (الرئيسية ثم الفرعية) من القائمة المعتمدة. الافتراضي «عرض فقط»؛ التنفيذ يحتاج
--confirm و--actor. يمر عبر خدمة الحفظ نفسها (الصلاحية والتحقق والتدقيق).

آمن للتكرار: الموجود بالرمز لا يُغيَّر؛ الاسم المختلف يُعرض للمراجعة. التصنيفات الفرعية بلا اسم إنكليزي (لم يرد في القائمة).
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.archive.models import Category, LetterType
from apps.archive.services.catalogs import save_catalog_row

LETTER_TYPES = (
    # الكتب الإدارية الرسمية
    ("ADMIN", "كتاب إداري", "Administrative Letter"),
    ("ADMIN_ORDER", "أمر إداري", "Administrative Order"),
    ("UNIVERSITY_ORDER", "أمر جامعي", "University Order"),
    ("ADMIN_CIRCULAR", "تعميم إداري", "Administrative Circular"),
    ("ADMIN_DIRECTIVE", "توجيه إداري", "Administrative Directive"),
    ("INTERNAL_MEMO", "مذكرة داخلية", "Internal Memorandum"),
    ("MEETING_MINUTES", "محضر اجتماع", "Meeting Minutes"),
    ("CONFIRMATION", "كتاب تأييد", "Confirmation Letter"),
    ("NO_OBJECTION", "كتاب عدم ممانعة", "No Objection Letter"),
    ("AUTHORIZATION", "كتاب تخويل", "Authorization Letter"),
    ("DELEGATION", "كتاب تفويض", "Delegation Letter"),
    ("INQUIRY", "كتاب استفسار", "Inquiry Letter"),
    ("OFFICIAL_REPLY", "كتاب جواب", "Official Reply"),
    ("FOLLOWUP", "كتاب متابعة", "Follow-up Letter"),
    # الموارد البشرية
    ("APPOINTMENT", "أمر تعيين", "Appointment Order"),
    ("RESUMPTION", "أمر مباشرة", "Resumption Order"),
    ("DISENGAGEMENT", "أمر انفكاك", "Disengagement Order"),
    ("ASSIGNMENT", "أمر تكليف", "Assignment Order"),
    ("TRANSFER", "أمر نقل", "Transfer Order"),
    ("SECONDMENT", "أمر تنسيب", "Secondment Order"),
    ("PROMOTION", "أمر ترقية", "Promotion Order"),
    ("LEAVE_ORDER", "أمر إجازة", "Leave Order"),
    ("COMMENDATION", "كتاب شكر وتقدير", "Commendation Letter"),
    ("DISCIPLINARY", "كتاب عقوبة إدارية", "Disciplinary Letter"),
    ("TERMINATION", "كتاب إنهاء خدمة", "Termination Letter"),
    ("ENTITLEMENT", "كتاب استحقاق", "Entitlement Letter"),
    # الأكاديمية والعلمية
    ("ACADEMIC", "كتاب أكاديمي", "Academic Letter"),
    ("ACADEMIC_ORDER", "أمر جامعي أكاديمي", "Academic University Order"),
    ("ACADEMIC_PROMOTION", "كتاب ترقية علمية", "Academic Promotion Letter"),
    ("COMMITTEE", "كتاب تشكيل لجنة", "Committee Formation Letter"),
    ("ACADEMIC_ACCREDITATION", "كتاب اعتماد علمي", "Academic Accreditation Letter"),
    ("DEPT_ESTABLISHMENT", "كتاب استحداث قسم", "Department Establishment Letter"),
    ("STUDY_OPENING", "كتاب فتح دراسة", "Study Program Opening Letter"),
    ("RESULTS", "كتاب نتائج دراسية", "Academic Results Letter"),
    ("STUDENT_ADMISSION", "كتاب قبول طالب", "Student Admission Letter"),
    ("GRAD_CONFIRMATION", "كتاب تأييد تخرج", "Graduation Confirmation"),
    ("CERT_EQUIVALENCY", "كتاب معادلة شهادة", "Certificate Equivalency Letter"),
    ("RESEARCH", "كتاب بحث علمي", "Scientific Research Letter"),
    # المالية والمحاسبية
    ("FINANCIAL", "كتاب مالي", "Financial Letter"),
    ("PAYMENT_REQUEST", "طلب صرف", "Payment Request"),
    ("FIN_ALLOC", "كتاب تخصيص مالي", "Financial Allocation Letter"),
    ("FIN_SETTLEMENT", "كتاب تسوية حسابية", "Financial Settlement Letter"),
    ("FIN_CLAIM", "كتاب مطالبة مالية", "Financial Claim"),
    ("SALARY_CONFIRM", "كتاب تأييد راتب", "Salary Confirmation"),
    ("DEDUCTION", "كتاب استقطاع", "Deduction Letter"),
    ("BUDGET", "كتاب موازنة", "Budget Letter"),
    # المخازن والمشتريات والعهد
    ("PURCHASE", "طلب شراء", "Purchase Request"),
    ("PURCHASE_ORDER", "أمر شراء", "Purchase Order"),
    ("GOODS_RECEIPT", "محضر استلام مواد", "Goods Receipt Report"),
    ("CUSTODY_HANDOVER", "محضر تسليم عهدة", "Custody Handover Report"),
    ("INVENTORY", "محضر جرد", "Inventory Report"),
    ("MATERIAL_TRANSFER", "كتاب نقل مواد", "Material Transfer Letter"),
    ("ASSET_DISPOSAL", "كتاب شطب موجودات", "Asset Disposal Letter"),
    ("SUPPLY_REQUEST", "طلب تجهيز", "Supply Request"),
    # القانونية والرقابية
    ("LEGAL", "كتاب قانوني", "Legal Letter"),
    ("CLARIFICATION", "كتاب استيضاح", "Clarification Request"),
    ("WARNING", "كتاب إنذار", "Warning Letter"),
    ("INVESTIGATION", "كتاب تحقيق", "Investigation Letter"),
    ("INVESTIGATION_MINUTES", "محضر تحقيق", "Investigation Minutes"),
    ("AUDIT", "كتاب تدقيق", "Audit Letter"),
    ("OVERSIGHT", "كتاب رقابي", "Oversight Letter"),
    ("COMPLAINT", "كتاب شكوى", "Complaint Letter"),
    # العلاقات الخارجية والمخاطبات
    ("MINISTRY", "كتاب إلى وزارة", "Ministry Correspondence"),
    ("UNIVERSITY", "كتاب إلى جامعة", "University Correspondence"),
    ("GOVERNMENT", "كتاب إلى دائرة حكومية", "Government Correspondence"),
    ("PRIVATE_ENTITY", "كتاب إلى جهة أهلية", "Private Entity Correspondence"),
    ("INVITATION", "كتاب دعوة", "Invitation Letter"),
    ("PARTICIPATION", "كتاب مشاركة", "Participation Letter"),
    ("COOPERATION", "كتاب تعاون", "Cooperation Letter"),
    ("MOU", "مذكرة تفاهم", "Memorandum of Understanding"),
)

MAIN_CATEGORIES = (
    ("ADMIN", "الشؤون الإدارية", "Administrative Affairs"),
    ("HR", "الموارد البشرية", "Human Resources"),
    ("ACADEMIC", "الشؤون الأكاديمية", "Academic Affairs"),
    ("STUDENTS", "شؤون الطلبة", "Student Affairs"),
    ("FINANCE", "الشؤون المالية", "Financial Affairs"),
    ("STORES", "المخازن والمشتريات", "Stores and Procurement"),
    ("LEGAL", "الشؤون القانونية", "Legal Affairs"),
    ("RESEARCH", "البحث العلمي", "Scientific Research"),
    ("QUALITY", "الجودة والاعتماد الأكاديمي", "Quality and Accreditation"),
    ("PR", "العلاقات العامة والإعلام", "Public Relations and Media"),
    ("ENGINEERING", "الشؤون الهندسية والصيانة", "Engineering and Maintenance"),
    ("IT", "تقنية المعلومات", "Information Technology"),
    ("COMMITTEES", "اللجان والاجتماعات", "Committees and Meetings"),
    ("EXTERNAL", "الكتب والمراسلات الخارجية", "External Correspondence"),
)

SUB_CATEGORIES = (
    ("APPOINTMENTS", "التعيينات", "HR"),
    ("PROMOTIONS", "الترقيات", "HR"),
    ("LEAVES", "الإجازات", "HR"),
    ("RESUMPTIONS", "المباشرات والانفكاكات", "HR"),
    ("COMMENDATIONS", "الشكر والتقدير", "HR"),
    ("DISCIPLINARY", "العقوبات الإدارية", "HR"),
    ("ATTENDANCE", "الحضور والانصراف", "HR"),
    ("STUDY_PLANS", "الخطط الدراسية", "ACADEMIC"),
    ("EXAMS_RESULTS", "النتائج والامتحانات", "ACADEMIC"),
    ("SCI_PROMOTIONS", "الترقيات العلمية", "ACADEMIC"),
    ("ADMISSIONS", "قبول الطلبة", "STUDENTS"),
    ("REGISTRATION", "تسجيل الطلبة", "STUDENTS"),
    ("CERTIFICATES", "التأييدات والوثائق", "STUDENTS"),
    ("PAYMENTS", "الصرفيات", "FINANCE"),
    ("BUDGET", "الموازنة", "FINANCE"),
    ("SETTLEMENTS", "السلف والتسويات", "FINANCE"),
    ("PURCHASES", "طلبات الشراء", "STORES"),
    ("RECEIVING", "استلام المواد", "STORES"),
    ("ISSUANCE", "صرف المواد", "STORES"),
    ("ASSETS", "العهد والأصول", "STORES"),
    ("STOCKTAKE", "الجرد السنوي", "STORES"),
    ("CONTRACTS", "العقود والاتفاقيات", "LEGAL"),
    ("INVESTIGATIONS", "التحقيقات", "LEGAL"),
    ("PUBLICATIONS", "البحوث والنشر العلمي", "RESEARCH"),
    ("INSTITUTIONAL_ACC", "الاعتماد المؤسسي", "QUALITY"),
    ("LAB_ACCREDITATION", "اعتماد المختبرات", "QUALITY"),
    ("MAINTENANCE", "الصيانة", "ENGINEERING"),
    ("TECH_SUPPORT", "الدعم الفني", "IT"),
    ("MINUTES", "محاضر الاجتماعات", "COMMITTEES"),
    ("FORMATION", "تشكيل اللجان", "COMMITTEES"),
)


class Command(BaseCommand):
    help = "يُدخل أنواع الكتب والتصنيفات الرئيسية والفرعية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def _plan(self, model, rows):
        existing = {row.code: row for row in model.objects.all()}
        add, review = [], []
        for row in rows:
            found = existing.get(row[0])
            if found is None:
                add.append(row)
            elif found.name_ar != row[1]:
                review.append(f"{row[0]}: في النظام «{found.name_ar}» وفي القائمة «{row[1]}» — لم يُغيَّر")
        return add, review

    def handle(self, *args, confirm, actor, **options):
        types, r1 = self._plan(LetterType, LETTER_TYPES)
        mains, r2 = self._plan(Category, MAIN_CATEGORIES)
        subs, r3 = self._plan(Category, SUB_CATEGORIES)
        for title, rows in (("نوع كتاب", types), ("تصنيف رئيسي", mains), ("تصنيف فرعي", subs)):
            for row in rows:
                self.stdout.write(f"{title}: {row[0]} {row[1]}" + (f" ← يتبع {row[2]}" if title == "تصنيف فرعي" else ""))
        for line in r1 + r2 + r3:
            self.stdout.write(self.style.WARNING(line))
        self.stdout.write(f"المجموع: {len(types)} نوع، {len(mains)} رئيسي، {len(subs)} فرعي؛ {len(r1 + r2 + r3)} للمراجعة.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for code, name_ar, name_en in types:
                save_catalog_row(actor=manager, catalog_name="letter-types", code=code, name_ar=name_ar, name_en=name_en)
            for code, name_ar, name_en in mains:
                save_catalog_row(actor=manager, catalog_name="categories", code=code, name_ar=name_ar, name_en=name_en, parent=None)
            parents = {row.code: row for row in Category.objects.filter(parent__isnull=True)}
            for code, name_ar, parent in subs:
                if parent not in parents:
                    raise CommandError(f"التصنيف الرئيسي {parent} غير موجود.")
                save_catalog_row(actor=manager, catalog_name="categories", code=code, name_ar=name_ar, parent=parents[parent])
        self.stdout.write(self.style.SUCCESS("تمت إضافة أنواع الكتب والتصنيفات."))
