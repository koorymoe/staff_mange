"""رموز صلاحيات الإجازات (في الكتالوج apps/authorization/codes.py؛ لا تُنشأ في القاعدة إلا بقرار مدير النظام)."""

VIEW_REQUEST = "leaves.view_request"          # متابعة طلبات موظفي النطاق (الموارد البشرية)
VIEW_SENSITIVE = "leaves.view_sensitive"      # الاطلاع على التفاصيل والمرفقات الحساسة (الطبية) ضمن النطاق
MANAGE_TYPES = "leaves.manage_leavetype"      # إضافة أنواع الإجازات وتعديل سلوكها وتقويم العطل (نطاق عام)
MANAGE_RULES = "leaves.manage_rules"          # إعداد مسودات القواعد
APPROVE_RULES = "leaves.approve_rules"        # اعتماد القواعد أو إيقافها (منفصل عن الإعداد)
MANAGE_BALANCES = "leaves.manage_balances"    # ملف الموظف الوظيفي، والأرصدة الافتتاحية، والتصحيحات، ومنح الاستحقاق
VIEW_REPORTS = "leaves.view_reports"

LEAVE_CODES = (VIEW_REQUEST, VIEW_SENSITIVE, MANAGE_TYPES, MANAGE_RULES, APPROVE_RULES, MANAGE_BALANCES, VIEW_REPORTS)
