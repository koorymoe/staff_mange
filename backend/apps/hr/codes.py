VIEW_RECORD = "hr.view_personal_record"
CHANGE_RECORD = "hr.change_personal_record"
APPROVE_RECORD = "hr.approve_personal_record"

HR_CODES = (VIEW_RECORD, CHANGE_RECORD, APPROVE_RECORD)

# --- من يملك ملفاً شخصياً: الموظفون والتدريسيون فقط ---
ELIGIBLE_TYPES = ("employee", "teaching_staff")

# --- أقسام الملف: لكل قسم رمز تعديل خاص به (إضافة إلى CHANGE_RECORD الذي يشمل الأقسام كلها) ---
SECTION_KEYS = ("names", "mother", "birth", "health", "employment", "personal", "address", "contact", "emergency", "qualifications", "documents",
                "teaching", "research", "training", "supervision")
SECTION_CODES = tuple(f"hr.change_{key}" for key in SECTION_KEYS)
# من يحمل أياً منها يصل إلى قائمة الموظفين (بنطاقه) ليعمل على ما يخصه.
READ_CODES = (VIEW_RECORD, CHANGE_RECORD, APPROVE_RECORD, *SECTION_CODES)
# قراءة الوثائق الشخصية (قائمة، ملف، نسخ سابقة، سجل، بحث، عدّادات): عرض الملف أو تعديله كله أو تعديل الوثائق — كلٌّ بنطاقه.
# صلاحية قسم آخر (مثل الحالة الصحية وحدها) لا تمنح قراءة الوثائق.
DOCUMENT_READ_CODES = (VIEW_RECORD, CHANGE_RECORD, "hr.change_documents")
