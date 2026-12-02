"""الهيكل التنظيمي لكلية الأسباط الجامعة كما فُرّغ من المخطط الورقي.

- name_ar: الاسم كما هو مكتوب في المخطط، دون إضافة أو تصحيح.
- name_en: ترجمة مقترحة فقط، وليست اسماً رسمياً.
- type: رمز نوع الوحدة. الرموز الموجودة في النظام: ACADEMIC (كلية)، PRESIDENCY (رئاسة الكلية)،
  ACADEMIC_DEPT (قسم علمي)، ADMIN_DIVISION (شعبة إدارية)، ADMIN_UNIT (وحدة إدارية).
  NEW_TYPES أدناه أنواع غير موجودة، مقترحة فقط.
- ترتيب الأبناء هو ترتيبهم في الورقة: من اليمين إلى اليسار ثم من الأعلى إلى الأسفل.
- issues: أرقام المسائل المعلّقة في ISSUES؛ لا تُعتمد الوحدة قبل حسمها.
"""

VERSION = {
    "name_ar": "الهيكل التنظيمي المعتمد",
    "name_en": "Approved Organisational Structure",
}

NEW_TYPES = {
    "COUNCIL": {"name_ar": "مجلس", "name_en": "Council"},
    "ASSISTANT_DEANSHIP": {"name_ar": "معاونية", "name_en": "Assistant Deanship"},
    "GROUPING": {"name_ar": "مجموعة أقسام", "name_en": "Departments Group"},
}

ISSUES = {
    "D": "خط أمانة مجلس الكلية يتصل بعمود العميد لا بصندوق المجلس؛ الأب المقترح من الخط: العميد.",
    "B": "«الأقسام العلمية» صندوق بنفس شكل صناديق الشعب معلّق على الخط الأفقي؛ المخطط لا يحسم أنه وحدة فعلية أم عنوان.",
    "A": "الوحدة تتصل بعمود العميد الأوسط من جهته اليمنى، لا بخط شعبة الإعلام.",
    "C": "الشعبة تتصل بعمود العميد الأوسط من جهته اليسرى.",
    "E": "الوحدة تتصل بعمود معاون العميد للشؤون العلمية من أسفله.",
    "N6": "قراءة غير مؤكدة؛ مكتوبة بلا كلمة «وحدة».",
    "N7": "خط صغير؛ القراءة مرجّحة.",
    "N9": "قراءة غير مؤكدة.",
    "N10": "قراءة «الأمم» من خط باهت؛ تحتاج تأكيداً.",
    "N11": "خط صغير جداً؛ القراءة مرجّحة.",
    "N12": "الاسم ينتهي في الصندوق عند «وتقويم»؛ لا يظهر بعده شيء.",
}


def U(code, name_ar, name_en, type, *children, issues=()):
    return {"code": f"ASBAT-{code}", "name_ar": name_ar, "name_en": name_en, "type": type,
            "children": list(children), "issues": tuple(issues)}


def unit(code, name_ar, name_en, *children, issues=()):
    return U(code, name_ar, name_en, "ADMIN_UNIT", *children, issues=issues)


def division(code, name_ar, name_en, *children, issues=()):
    return U(code, name_ar, name_en, "ADMIN_DIVISION", *children, issues=issues)


TREE = U(
    "COUNCIL", "مجلس الكلية", "College Council", "COUNCIL",
    U(
        "DEAN", "العميد", "Dean", "PRESIDENCY",
        unit("DEAN-OFFICE", "مكتب العميد", "Dean's Office"),
        unit("COUNCIL-SECRETARIAT", "امانة مجلس الكلية", "College Council Secretariat", issues=("D",)),
        unit("MAIL", "وحدة البريد المركزي والقلم السري", "Central Mail and Confidential Records Unit"),
        unit("PROMOTIONS", "وحدة الترقيات العلمية", "Academic Promotions Unit"),
        unit("JOURNAL", "وحدة المجلة العلمية", "Scientific Journal Unit"),
        U(
            "DEPTS", "الأقسام العلمية", "Academic Departments", "GROUPING",
            U("DEPT-PM", "قسم ادارة المشاريع", "Department of Project Management", "ACADEMIC_DEPT"),
            U("DEPT-DM", "قسم الاعلام الرقمي", "Department of Digital Media", "ACADEMIC_DEPT"),
            U("DEPT-LAB", "قسم التحليلات المختبرية", "Department of Laboratory Analysis", "ACADEMIC_DEPT"),
            U("DEPT-CIVIL", "قسم الهندسة المدنية", "Department of Civil Engineering", "ACADEMIC_DEPT"),
            issues=("B",),
        ),
        U(
            "ADM", "معاون العميد للشؤون الادارية", "Assistant Dean for Administrative Affairs", "ASSISTANT_DEANSHIP",
            unit("ADM-OFFICE", "مكتب المعاون", "Assistant Dean's Office (Administrative)"),
            division(
                "ADM-LEGAL", "شعبة الشؤون القانونية", "Legal Affairs Division",
                unit("ADM-LEGAL-CASES", "وحدة الدعاوى", "Lawsuits Unit"),
                unit("ADM-LEGAL-CONTRACTS", "العقود والكفالات", "Contracts and Guarantees", issues=("N6",)),
            ),
            division(
                "ADM-FIN", "شعبة الشؤون المالية", "Financial Affairs Division",
                unit("ADM-FIN-SALARIES", "وحدة الرواتب", "Salaries Unit"),
                unit("ADM-FIN-DISBURSE", "وحدة الصرف", "Disbursement Unit"),
                unit("ADM-FIN-CASH", "وحدة الصندوق", "Cash Office Unit"),
            ),
            division("ADM-ENG", "شعبة الشؤون الهندسية", "Engineering Affairs Division"),
            division(
                "ADM-HR", "شعبة الموارد البشرية", "Human Resources Division",
                unit("ADM-HR-STAFF", "وحدة شؤون الموظفين والتدريسيين", "Staff and Faculty Affairs Unit", issues=("N7",)),
                unit("ADM-HR-HIRING", "وحدة التوظيف", "Recruitment Unit"),
                unit("ADM-HR-FILES", "وحدة الاضابير والبيانات", "Personnel Files and Records Unit"),
            ),
            division(
                "ADM-IT", "شعبة تقنيات المعلومات", "Information Technology Division",
                unit("ADM-IT-MAINT", "وحدة صيانة الحاسبات", "Computer Maintenance Unit"),
                unit("ADM-IT-NET", "وحدة الانترنت والشبكات", "Internet and Networks Unit"),
                unit("ADM-IT-WEB", "وحدة الموقع الالكتروني", "Website Unit"),
            ),
            division(
                "ADM-DIWAN", "شعبة شؤون الديوان", "Diwan Affairs Division",
                unit("ADM-DIWAN-MAINT", "وحدة الصيانة", "Maintenance Unit"),
                unit("ADM-DIWAN-SERVICES", "وحدة الخدمات", "Services Unit"),
                unit("ADM-DIWAN-CIVIL-DEF", "وحدة الدفاع المدني", "Civil Defence Unit"),
            ),
        ),
        division(
            "MEDIA", "شعبة الاعلام والاتصال الحكومي", "Media and Government Communication Division",
            unit("MEDIA-NEWS", "وحدة الاعلام", "Media Unit"),
            unit("MEDIA-RELATIONS", "وحدة العلاقات", "Public Relations Unit"),
        ),
        unit("COUNSELING", "وحدة الارشاد النفسي والتوجيه التربوي", "Psychological Counselling and Educational Guidance Unit", issues=("A",)),
        unit("WOMEN", "وحدة شؤون المرأة", "Women's Affairs Unit", issues=("A",)),
        unit("ORG-STRUCTURES", "وحدة الهياكل التنظيمية", "Organisational Structures Unit", issues=("A",)),
        unit("CITIZENS", "وحدة شؤون المواطنين", "Citizens' Affairs Unit", issues=("A",)),
        division(
            "SEC-PERMITS", "شعبة التصاريح الامنية", "Security Clearances Division",
            unit("SEC-PERMITS-CLEARANCES", "التصاريح الامنية", "Security Clearances"),
            unit("SEC-PERMITS-INFO", "المعلومات", "Information"),
            unit("SEC-PERMITS-SAFETY", "السلامة والأمن", "Safety and Security"),
            issues=("C",),
        ),
        division(
            "AUDIT", "شعبة التدقيق والرقابة", "Audit and Oversight Division",
            unit("AUDIT-PRE", "وحدة التدقيق السابق", "Pre-Audit Unit"),
            unit("AUDIT-FIN-DATA", "وحدة تدقيق البيانات المالية", "Financial Data Audit Unit"),
            unit("AUDIT-CONTRACTS", "وحدة تدقيق العقود", "Contracts Audit Unit"),
            unit("AUDIT-ADMIN", "وحدة الرقابة الادارية", "Administrative Oversight Unit"),
            issues=("C",),
        ),
        division(
            "FOLLOWUP", "شعبة المتابعة", "Follow-up Division",
            unit("FOLLOWUP-SECURITY", "وحدة الامن الجامعي", "University Security Unit"),
            unit("FOLLOWUP-INQUIRY", "وحدة الاستعلامات والتفتيش", "Reception and Inspection Unit"),
            unit("FOLLOWUP-CONTROL", "وحدة السيطرة", "Checkpoint Unit"),
            issues=("C",),
        ),
        U(
            "SCI", "معاون العميد للشؤون العلمية", "Assistant Dean for Scientific Affairs", "ASSISTANT_DEANSHIP",
            unit("SCI-OFFICE", "مكتب المعاون", "Assistant Dean's Office (Scientific)"),
            division(
                "SCI-REG", "شعبة التسجيل وشؤون الطلبة", "Registration and Student Affairs Division",
                unit("SCI-REG-REG", "وحدة التسجيل", "Registration Unit"),
                unit("SCI-REG-CERTS", "وحدة الشهادات والوثائق", "Certificates and Documents Unit"),
                unit("SCI-REG-DATA", "وحدة بيانات الطلبة", "Student Data Unit"),
            ),
            division(
                "SCI-AFFAIRS", "شعبة الشؤون العلمية", "Scientific Affairs Division",
                unit("SCI-AFFAIRS-RESEARCH", "وحدة البحوث", "Research Unit"),
                unit("SCI-AFFAIRS-JOURNAL", "وحدة المجلة", "Journal Unit", issues=("N9",)),
            ),
            division(
                "SCI-PLAN", "شعبة الدراسات والتخطيط والاحصاء", "Studies, Planning and Statistics Division",
                unit("SCI-PLAN-STUDIES", "وحدة الدراسات والتخطيط", "Studies and Planning Unit"),
                unit("SCI-PLAN-STATS", "وحدة الاحصاء والبيانات", "Statistics and Data Unit"),
            ),
            division("SCI-CE", "شعبة التعليم المستمر", "Continuing Education Division"),
            division(
                "SCI-LIB", "شعبة المكتبة", "Library Division",
                unit("SCI-LIB-CATALOG", "وحدة الفهرسة", "Cataloguing Unit"),
                unit("SCI-LIB-2", "وحدة الأمم", "(reading to be verified)", issues=("N10",)),
            ),
            division("SCI-SYSTEMS", "شعبة الأنظمة الدراسية", "Study Systems Division"),
            division(
                "SCI-ACT", "شعبة الأنشطة الطلابية", "Student Activities Division",
                unit("SCI-ACT-ART", "وحدة النشاطات الفنية", "Arts Activities Unit"),
                unit("SCI-ACT-SPORT", "وحدة النشاطات الرياضية", "Sports Activities Unit"),
                unit("SCI-ACT-CULTURE", "وحدة النشاطات الثقافية", "Cultural Activities Unit"),
                unit("SCI-ACT-SCOUT", "وحدة النشاطات الكشفية", "Scouting Activities Unit"),
                unit("SCI-ACT-VOLUNTEER", "وحدة العمل التطوعي", "Volunteering Unit"),
            ),
            unit("SCI-INCUBATOR", "وحدة الحاضنة التكنولوجية والنظام البيئي", "Technology Incubator and Ecosystem Unit", issues=("E", "N11")),
            unit("SCI-GOV-PROGRAM", "وحدة البرنامج الحكومي", "Government Programme Unit"),
            unit("SCI-CAREERS", "وحدة التأهيل والتوظيف والمتابعة", "Qualification, Employment and Follow-up Unit", issues=("E", "N11")),
            unit("SCI-HUMAN-RIGHTS", "وحدة حقوق الانسان", "Human Rights Unit"),
            unit("SCI-CBRN", "وحدة السلامة والامن الكيميائي والبايولوجي والاشعاعي", "Chemical, Biological and Radiological Safety and Security Unit", issues=("E",)),
        ),
        division(
            "QA", "شعبة ضمان الجودة وتقويم", "Quality Assurance and Evaluation Division",
            unit("QA-TRAINING", "وحدة التدريب والتطوير", "Training and Development Unit"),
            unit("QA-EVAL", "وحدة تقويم الاداء الجامعي", "University Performance Evaluation Unit"),
            unit("QA-OHS", "وحدة الصحة والسلامة المهنية وادارة المخاطر", "Occupational Health, Safety and Risk Management Unit"),
            unit("QA-LAB-ACCRED", "وحدة اعتماد المختبرات", "Laboratory Accreditation Unit"),
            issues=("N12",),
        ),
    ),
)

# المناصب: المخطط يسمّي ثلاثة فقط؛ الباقي اقتراح بالقاعدة ويحتاج تأكيداً منك وحدةً وحدة.
CHART_POSITIONS = {"ASBAT-DEAN": "DEAN", "ASBAT-ADM": "ADMIN_ASSISTANT", "ASBAT-SCI": "SCIENTIFIC_ASSISTANT"}
POSITION_PARENT = {"ASBAT-ADM": "ASBAT-DEAN", "ASBAT-SCI": "ASBAT-DEAN"}
POSITION_KIND_EN = {
    "DEAN": "College Dean",
    "ADMIN_ASSISTANT": "Assistant Dean for Administrative Affairs",
    "SCIENTIFIC_ASSISTANT": "Assistant Dean for Scientific Affairs",
}
RULE_POSITIONS = {
    "ACADEMIC_DEPT": "DEPARTMENT_HEAD",
    "ADMIN_DIVISION": "DIVISION_HEAD",
    "ADMIN_UNIT": "UNIT_HEAD",
}
OFFICE_CODES = {"ASBAT-DEAN-OFFICE", "ASBAT-ADM-OFFICE", "ASBAT-SCI-OFFICE"}
NEEDS_CONFIRMATION = {"ASBAT-COUNCIL-SECRETARIAT": "COUNCIL_SECRETARY"}
POSITION_KINDS = {
    "DEAN": "عميد الكلية",
    "SCIENTIFIC_ASSISTANT": "معاون العميد للشؤون العلمية",
    "ADMIN_ASSISTANT": "معاون العميد للشؤون الادارية",
    "DEPARTMENT_HEAD": "رئيس قسم",
    "DIVISION_HEAD": "رئيس شعبة",
    "UNIT_HEAD": "مسؤول وحدة",
    "OFFICE_MANAGER": "مدير مكتب",
    "COUNCIL_SECRETARY": "أمين مجلس الكلية",
}
