"""اسم نوع الإجازة يظهر دائماً كما هو (أُلغي مفهوم النوع الحساس). الدوال باقية لتوحيد الاستدعاء."""

GENERIC_AR = "إجازة (نوع محجوب)"
GENERIC_EN = "Leave (restricted type)"


def type_label(kind, visible=False):
    return kind.name_ar


def type_label_en(kind, visible=False):
    return kind.name_en or kind.name_ar
