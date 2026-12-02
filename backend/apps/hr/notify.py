"""إشعارات الملف الشخصي (إشعارات نظام بعد نجاح المعاملة، ولا تتكرر للحدث نفسه):

  طلب تعديل من الموظف      → من يملك الموافقة على ملفه (بحكم المحرك)، عدا صاحب الطلب.
  الموافقة على الطلب/رفضه   → صاحب الملف (ومن طلبه إن كان غيره)، مع سبب الرفض.
  توثيق وثيقة/رفضها        → صاحب الوثيقة، مع سبب الرفض.
  وثيقة قاربت النفاذ/انتهت  → صاحبها (أمر notify_expiring_documents).
لا تفاصيل حساسة: أسماء الحقول لا قيمها، والحالة الصحية لا تُذكر.
"""

from django.contrib.auth import get_user_model
from django.db import transaction

from . import codes


def _send(user_ids, *, title, body, key, sender):
    ids = sorted({pk for pk in user_ids if pk and pk != getattr(sender, "pk", None)})
    if not ids or sender is None:
        return

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender)

    transaction.on_commit(deliver)


def approvers_of(user, exclude=()):
    """من يملك الموافقة على تعديلات ملف هذا الموظف فعلاً (المحرك يقرر، بنطاقه)."""
    from . import access

    from django.db.models import Q

    # المرشحون: المديرون، وكادر الكلية، ومن لديه دور مسند؛ والمحرك يحسم لكل واحد
    candidates = (get_user_model().objects.filter(is_active=True).exclude(pk__in=[user.pk, *exclude])
                  .filter(Q(is_superuser=True) | Q(user_types__code__in=codes.ELIGIBLE_TYPES) | Q(profile__role_assignments__is_active=True))
                  .distinct())
    return [row.pk for row in candidates if access.may(row, codes.APPROVE_RECORD, user)]


def _name(user):
    profile = getattr(user, "profile", None)
    return getattr(profile, "name", "") or user.get_username()


def change_requested(change, sender):
    if change.requested_by_id != change.user_id:
        return  # تعديلات الموارد البشرية على ملف موجود تُراجع من صندوق الطلبات نفسه؛ الإشعار لطلبات الموظف على ملفه
    _send(approvers_of(change.user), key=f"hr-change:{change.pk}:requested:{change.updated_at:%Y%m%d%H%M%S}",
          title="طلب تعديل ملف بانتظار الموافقة", sender=sender,
          body=f"{_name(change.user)} طلب تعديل ملفه الوظيفي. راجعه من «طلبات تعديل الملفات» بالموارد البشرية.")


def change_reviewed(change, sender):
    approved = change.status == change.Status.APPROVED
    body = ("تمت الموافقة على طلب تعديل ملفك الوظيفي، والتعديل صار نافذاً." if approved else
            f"رُفض طلب تعديل ملفك الوظيفي. السبب: {change.rejection_reason or '—'}")
    _send([change.user_id, change.requested_by_id], key=f"hr-change:{change.pk}:{change.status}",
          title="تمت الموافقة على طلب التعديل" if approved else "رُفض طلب التعديل", body=body, sender=sender)


def document_reviewed(item, sender):
    verified = item.verification_status == item.Verification.VERIFIED
    name = item.title or item.get_kind_display()
    body = (f"وُثّقت وثيقتك «{name}»." if verified else
            f"رُفضت وثيقتك «{name}». السبب: {item.rejection_reason or '—'}. ارفع نسخة صحيحة من ملفك الشخصي.")
    _send([item.user_id], key=f"hr-doc:{item.pk}:{item.verification_status}:{item.verified_at:%Y%m%d%H%M%S}",
          title="وُثّقت وثيقتك" if verified else "رُفضت وثيقتك", body=body, sender=sender)


def document_expiring(item, state, sender):
    name = item.title or item.get_kind_display()
    expired = state == "expired"
    _send([item.user_id], key=f"hr-doc-expiry:{item.pk}:{item.expiry_date:%Y%m%d}:{state}",
          title="انتهت صلاحية وثيقتك" if expired else "وثيقتك تقترب من نهاية صلاحيتها", sender=sender,
          body=(f"انتهت صلاحية «{name}» بتاريخ {item.expiry_date:%Y-%m-%d}. ارفع النسخة المجددة من ملفك الشخصي."
                if expired else f"تنتهي صلاحية «{name}» بتاريخ {item.expiry_date:%Y-%m-%d}. جدّدها وارفع النسخة الجديدة."))


# --- منح فردي في سياسة الملف: الموظف يعرف ما انفتح له، ويُوجَّه إلى مكانه ---

SECTION_NAMES = {
    "names": "الاسم الرباعي واللقب", "mother": "اسم الأم", "birth": "الولادة", "health": "الحالة الصحية",
    "employment": "البيانات الوظيفية", "personal": "الجنس والحالة الاجتماعية والجنسية", "address": "عنوان السكن",
    "contact": "معلومات التواصل (البريد ورقم الهاتف)", "emergency": "جهات الطوارئ", "qualifications": "الشهادات الدراسية",
    "documents": "الوثائق الشخصية", "teaching": "الخبرة التدريسية", "research": "البحوث والإنتاج العلمي",
    "training": "الدورات والتطوير المهني", "supervision": "الإشراف العلمي",
}
EDUCATION = {"qualifications", "teaching", "research", "training", "supervision"}


def _opened_name(key):
    from . import policy

    if not key.startswith(policy.FIELD_PREFIX):
        return key, SECTION_NAMES.get(key, key)
    section, _dot, field = key[len(policy.FIELD_PREFIX):].partition(".")
    labels = dict(policy.field_labels(section))
    return section, labels.get(field, field)


def edit_opened(user, opened, sender):
    """إشعار واحد بكل ما انفتح للموظف في هذا الحفظ، مع رابط إلى تبويبه في الملف الشخصي."""
    if not opened or sender is None or user.pk == getattr(sender, "pk", None):
        return
    from django.utils import timezone

    from . import policy

    lines, sections = [], set()
    for key, mode in opened:
        section, name = _opened_name(key)
        sections.add(section)
        lines.append(f"• {name}" + (" (بموافقة الموارد البشرية)" if mode == policy.Mode.REQUEST else " (مباشرة)"))
    tab = "documents" if sections == {"documents"} else "education" if sections <= EDUCATION else "personal"
    body = ("انفتحت لك صلاحية تعديل في ملفك الشخصي:\n" + "\n".join(lines)
            + "\n\nادخل إلى «الملف الشخصي» من الرابط وعدّلها.")
    key = f"hr-policy-open:{user.pk}:{timezone.now():%Y%m%d%H%M%S%f}"

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=[user.pk], title="صلاحية تعديل جديدة في ملفك", body=body, event_key=key,
                      sender=sender, source="hr", link=f"/profile?tab={tab}")

    transaction.on_commit(deliver)
