"""نسبة اكتمال الملف: بنود أساسية يُفترض أن تُملأ لكل موظف. للعرض والتذكير فقط؛ لا تمنع شيئاً."""

from .models import PersonalDocument, PersonalRecord, Qualification

ITEMS = (
    ("names", "الاسم الرباعي واللقب (عربي)", lambda r, p: bool(r and r.first_name_ar and r.second_name_ar and r.third_name_ar and r.surname_ar)),
    ("names_en", "الاسم بالإنكليزية", lambda r, p: bool(r and r.first_name_en and r.surname_en)),
    ("mother", "اسم الأم", lambda r, p: bool(r and r.mother_first_name_ar and r.mother_second_name_ar)),
    ("birth", "تاريخ ومحل الولادة", lambda r, p: bool(r and r.birth_date and r.birth_governorate_id)),
    ("personal", "الجنس والحالة الاجتماعية", lambda r, p: bool(p and p.gender and p.marital_status)),
    ("address", "عنوان السكن", lambda r, p: bool(p and getattr(p, "address", None) and p.address.administrative_division_id)),
    ("emergency", "جهة اتصال للطوارئ", lambda r, p: bool(p and p.emergency_contacts.filter(is_active=True).exists())),
)


def of(user, documents=True):
    from apps.profile.models import Profile

    record = PersonalRecord.objects.filter(user=user).first()
    profile = Profile.objects.filter(user=user).select_related("address").first()
    checks = [(key, label, test(record, profile)) for key, label, test in ITEMS]
    checks.append(("qualifications", "شهادة دراسية واحدة على الأقل", Qualification.objects.filter(user=user).exists()))
    if documents:
        # القاعدة نفسها التي تحسب بها بطاقات الوثائق وبحث النواقص (لا تُحسب المرفوضة ولا المنتهية ولا المسجّلة بلا ملف).
        from . import checklist

        met = checklist.satisfied(user)
        checks.append(("documents", "البطاقة الوطنية أو هوية الأحوال المدنية", "identity" in met))
        checks.append(("residence", "بطاقة السكن", "residence" in met))
    done = sum(1 for _key, _label, ok in checks if ok)
    return {"percent": round(100 * done / len(checks)), "missing": [{"key": key, "label": label} for key, label, ok in checks if not ok]}
