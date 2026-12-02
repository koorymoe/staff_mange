"""الوثائق الأساسية لملف الموظف: لكل بند الأنواع التي تكفيه، وحالته (لا شيء / بانتظار التوثيق / موثّقة / مرفوضة)."""

from .models import PersonalDocument

# البند: (التسمية، الأنواع التي تكفيه، وصف قصير). البطاقة الوطنية تكفي عن الهوية وشهادة الجنسية القديمتين.
ITEMS = (
    ("identity", "البطاقة الوطنية (أو هوية الأحوال المدنية)", ("national_id", "civil_id"), "وجهان في ملف واحد، أو صورة لكل وجه"),
    ("nationality", "شهادة الجنسية", ("nationality_certificate", "national_id"), "لا تلزم إن رُفعت البطاقة الوطنية"),
    ("residence", "بطاقة السكن", ("residence_card",), "سارية المفعول"),
    ("photo", "صورة شخصية", ("personal_photo",), "حديثة، بخلفية فاتحة"),
    ("graduation", "وثيقة التخرج أو تأييده", ("graduation_certificate", "graduation_confirmation"), "لأعلى شهادة"),
    ("appointment", "أمر التعيين", ("appointment_order",), "الأمر الإداري بالتعيين في الكلية"),
)
# بنود تكفيها وثيقة أخرى فلا تُطلب على حدة (لا تُعدّ «ناقصة» إن وُجدت تلك الوثيقة).
COVERABLE = ("nationality",)
RANK = {PersonalDocument.Verification.VERIFIED: 3, PersonalDocument.Verification.PENDING: 2, PersonalDocument.Verification.REJECTED: 1}


def valid(kinds):
    """الوثائق التي تُحسب «مكتملة» لبند: بملف، موثّقة من جهة مخوّلة، وغير منتهية. «بانتظار التوثيق» لا تُحسب حتى تُوثَّق.
    مصدر واحد للبطاقات والنسبة وبحث النواقص والإحصائيات."""
    from django.db.models import Q
    from django.utils import timezone

    return (PersonalDocument.objects.filter(kind__in=kinds).exclude(file="")
            .filter(verification_status=PersonalDocument.Verification.VERIFIED)
            .filter(Q(expiry_date__isnull=True) | Q(expiry_date__gte=timezone.localdate())))


def satisfied(user):
    """مفاتيح البنود المستوفاة لهذا الموظف بالقاعدة نفسها."""
    return {key for key, _label, kinds, _hint in ITEMS if valid(kinds).filter(user=user).exists()}


def _expiry(date):
    import datetime

    from django.utils import timezone

    if date is None:
        return None
    today = timezone.localdate()
    return "expired" if date < today else "soon" if date <= today + datetime.timedelta(days=60) else None


def of(user):
    """لكل بند: أفضل وثيقة تكفيه (معرّفها وحالتها وانتهاؤها)، ثم ملخّص: المكتمل، الناقص، ما يحتاج تحديثاً، آخر تحديث، ونسبة اكتمال الملف."""
    from django.db.models import Max

    from . import completeness

    best = {}
    for doc in PersonalDocument.objects.filter(user=user).only("pk", "kind", "verification_status", "file", "expiry_date", "updated_at",
                                                                "rejection_reason"):
        state = doc.verification_status if doc.file else "NO_FILE"
        current = best.get(doc.kind)
        if current is None or RANK.get(state, 0) > RANK.get(current[1], 0):
            best[doc.kind] = (doc, state)
    met = satisfied(user)
    rows = []
    for key, label, kinds, hint in ITEMS:
        found = [best[kind] for kind in kinds if kind in best]
        doc, state = max(found, key=lambda pair: RANK.get(pair[1], 0)) if found else (None, "MISSING")
        expiry = _expiry(doc.expiry_date) if doc is not None else None
        # البند مغطّى بوثيقة من نوع آخر (شهادة الجنسية تكفيها البطاقة الوطنية) — بالقاعدة نفسها: موثّقة وغير منتهية.
        covered = key in COVERABLE and key in met and doc is not None and doc.kind != kinds[0]
        reason = {"MISSING": "لم تُرفع بعد", "NO_FILE": "مسجّلة بلا ملف مرفوع",
                  "REJECTED": f"رُفضت: {doc.rejection_reason}" if doc is not None and doc.rejection_reason else "رُفضت"}.get(state, "")
        rows.append({"key": key, "label": label, "kinds": list(kinds), "hint": hint, "state": "COVERED" if covered else state,
                     "document": doc.pk if doc else None, "expiry": expiry, "reason": reason, "required": not covered,
                     "covered_by": dict(PersonalDocument.Kind.choices).get(doc.kind) if covered else None,
                     "needs_update": state in ("REJECTED", "NO_FILE") or expiry is not None})
    done = sum(1 for row in rows if row["key"] in met)
    last = PersonalDocument.objects.filter(user=user).aggregate(last=Max("updated_at"))["last"]
    return {"items": rows, "done": done, "total": len(rows),
            "missing": sum(1 for row in rows if row["key"] not in met and row["state"] in ("MISSING", "NO_FILE")),
            "needs_update": sum(1 for row in rows if row["needs_update"]),
            "verified": sum(1 for row in rows if row["state"] == PersonalDocument.Verification.VERIFIED),
            "last_updated": last, "profile_percent": completeness.of(user)["percent"]}
