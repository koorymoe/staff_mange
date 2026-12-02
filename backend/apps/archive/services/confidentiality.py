from apps.authorization import engine

from ..models import ConfidentialityLevel


# --- متطلبات الاطلاع ---

def required_codes(level, levels=None):
    levels = levels if levels is not None else ConfidentialityLevel.objects.all()
    return sorted({row.required_code for row in levels if row.rank <= level.rank and row.required_code})


def may_view_level(actor, level, resource=None):
    if not level.is_active:
        return False
    return all(engine.authorize(actor, code, resource).allowed for code in required_codes(level))


# --- حماية إعدادات الدرجات ---

def configuration_problems(levels):
    active = sorted((level for level in levels if level.is_active), key=lambda level: level.rank)
    problems = []
    if not active:
        problems.append("يجب أن تبقى درجة سرية فعّالة واحدة على الأقل.")
    elif active[0].required_code:
        problems.append("أدنى درجة فعّالة يجب ألا تتطلب صلاحية إضافية، وإلا حُجبت كل الكتب عمّن يملك العرض فقط.")
    used = [level.required_code for level in active if level.required_code]
    if len(used) != len(set(used)):
        problems.append("لا تُستخدم صلاحية الاطلاع نفسها لدرجتين.")
    return problems
