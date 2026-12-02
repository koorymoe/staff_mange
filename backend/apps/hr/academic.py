"""التطوير الأكاديمي: الخبرة التدريسية، البحوث، الدورات، الإشراف — حفظ وحذف بالصلاحيات والسياسة، وملخّص وتقارير.

الصلاحيات: الموظف على ملفه حسب سياسة القسم («يعدّل مباشرة» فقط للعناصر)، والموارد البشرية بـ hr.change_personal_record
أو رمز القسم (hr.change_teaching / research / training / supervision) بنطاقه. التحقق = توثيق وثيقة الإثبات في نظام الوثائق.
"""

import datetime

from django.core.exceptions import ObjectDoesNotExist, ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from . import policy
from .models import PersonalDocument, Publication, Qualification, Supervision, TeachingExperience, TrainingCourse

SECTIONS = {
    "teaching": (TeachingExperience, ("kind", "institution", "start_date", "end_date", "level", "courses", "evidence", "notes")),
    "research": (Publication, ("title", "kind", "venue", "status", "published_on", "authors", "role", "url", "doi", "evidence", "notes")),
    "training": (TrainingCourse, ("title", "organiser", "field", "start_date", "end_date", "hours", "result", "evidence", "notes")),
    "supervision": (Supervision, ("student_name", "level", "thesis_title", "institution", "start_date", "end_date", "status",
                                  "evidence", "notes")),
}
EVIDENCE_KIND = {"teaching": "experience_proof", "research": "publication_proof", "training": "training_certificate",
                 "supervision": "supervision_order"}


def _plain(value):
    if hasattr(value, "pk"):
        return value.pk
    if hasattr(value, "isoformat"):
        return value.isoformat()
    return value


def items_of(user, section):
    model, _fields = SECTIONS[section]
    return model.objects.filter(user=user).select_related("evidence", "updated_by__profile")


def _owned(section, user, item_id, lock=False):
    model, _fields = SECTIONS[section]
    rows = model.objects.select_for_update() if lock else model.objects
    item = rows.filter(user=user, pk=item_id).first()
    if item is None:
        raise ObjectDoesNotExist("غير موجود لهذا الموظف.")
    return item


def save_item(*, actor, user, section, item_id=None, request=None, **fields):
    model, allowed = SECTIONS[section]
    policy.require_edit(actor, user, section)
    unknown = set(fields) - set(allowed)
    if unknown:
        raise ValidationError({"detail": f"حقول غير مسموحة: {', '.join(sorted(unknown))}"})
    with transaction.atomic():
        item = model(user=user) if item_id is None else _owned(section, user, item_id, lock=True)
        before = {name: _plain(getattr(item, name)) for name in allowed} if item_id else {}
        evidence = fields.get("evidence", item.evidence if item_id else None)
        if evidence is not None and evidence.user_id != user.pk:
            # وثيقة موظف آخر تُعامل كغير موجودة
            raise ValidationError({"evidence": "وثيقة الإثبات لا تخص هذا الموظف."})
        for name, value in fields.items():
            setattr(item, name, value)
        item.updated_by = actor
        item.full_clean(exclude=["user"])
        item.save()
        after = {name: _plain(getattr(item, name)) for name in allowed}
        record_event(AuditLog.Action.UPDATE if item_id else AuditLog.Action.CREATE, actor=actor, target=item, request=request,
                     changes={"event": "academic_saved", "section": section, "user": user.pk,
                              "changed": {name: {"old": before.get(name), "new": value} for name, value in after.items()
                                          if before.get(name) != value}})
    return item


def delete_item(*, actor, user, section, item_id, request=None):
    """حذف سجل أكاديمي (بياناته فقط). وثيقة إثباته تبقى في الوثائق بحالتها ونسخها؛ والسجل الموثَّق لا يحذفه صاحبه."""
    policy.require_edit(actor, user, section)
    with transaction.atomic():
        item = _owned(section, user, item_id, lock=True)
        if actor.pk == user.pk and item.verification == PersonalDocument.Verification.VERIFIED:
            from django.core.exceptions import PermissionDenied
            raise PermissionDenied("السجل الموثَّق لا يحذفه صاحبه؛ راجع الموارد البشرية.")
        _model, allowed = SECTIONS[section]
        record_event(AuditLog.Action.DELETE, actor=actor, target=item, request=request,
                     changes={"event": "academic_deleted", "section": section, "user": user.pk,
                              "was": {name: _plain(getattr(item, name)) for name in allowed}})
        item.delete()


# --- الحسابات ---

def merged_days(periods, today=None):
    """أيام الفترات بعد دمج المتداخل والمتصل (لا تُحسب الفترة المتداخلة مرتين). end=None: مستمرة حتى اليوم."""
    today = today or timezone.localdate()
    spans = sorted((start, min(end or today, today)) for start, end in periods if start and start <= today)
    total, current = 0, None
    for start, end in spans:
        if end < start:
            continue
        if current is None or start > current[1] + datetime.timedelta(days=1):
            if current:
                total += (current[1] - current[0]).days + 1
            current = [start, end]
        else:
            current[1] = max(current[1], end)
    if current:
        total += (current[1] - current[0]).days + 1
    return total


def _years(days):
    return round(days / 365.25, 1)


def unique_publications(items):
    """البحوث بلا تكرار: يُعدّ البحثان واحداً إن اتفقا في الـ DOI أو في العنوان (بعد توحيد المسافات والحالة)."""
    seen_doi, seen_title, out = set(), set(), []
    for item in items:
        title = " ".join(item.title.lower().split())
        if (item.doi and item.doi in seen_doi) or title in seen_title:
            continue
        seen_title.add(title)
        if item.doi:
            seen_doi.add(item.doi)
        out.append(item)
    return out


def summary(user):
    verified = PersonalDocument.Verification.VERIFIED
    qualifications = list(Qualification.objects.filter(user=user).prefetch_related("documents"))

    def qualification_verified(item):
        return any(doc.verification_status == verified and doc.file for doc in item.documents.all())

    completed = [item for item in qualifications if item.status == Qualification.Status.GRADUATED]
    ongoing = [item for item in qualifications if item.status == Qualification.Status.IN_PROGRESS]
    latest = max((item for item in completed if qualification_verified(item)),
                 key=lambda item: (item.award_date or datetime.date(item.graduation_year or 1, 1, 1)), default=None)

    teaching = list(TeachingExperience.objects.filter(user=user).select_related("evidence"))
    publications = list(Publication.objects.filter(user=user).select_related("evidence"))
    courses = list(TrainingCourse.objects.filter(user=user).select_related("evidence"))
    supervisions = list(Supervision.objects.filter(user=user).select_related("evidence"))

    published = unique_publications(item for item in publications if item.status == Publication.Status.PUBLISHED)
    return {
        "qualifications": {
            "completed": len(completed), "ongoing": len(ongoing),
            "verified": sum(1 for item in completed if qualification_verified(item)),
            "latest_verified": {"id": latest.pk, "degree": latest.get_degree_display(), "specialization": latest.general_specialization,
                                "institution": latest.institution_name, "year": latest.graduation_year} if latest else None,
        },
        "teaching": {
            "count": len(teaching),
            # الاعتماد: فترات بإثبات موثّق فقط؛ والمسجّل: كل الفترات. كلاهما بلا عدّ مزدوج للتداخل.
            "verified_years": _years(merged_days([(item.start_date, item.end_date) for item in teaching if item.verification == verified])),
            "recorded_years": _years(merged_days([(item.start_date, item.end_date) for item in teaching])),
        },
        "research": {
            "published": len(published),
            "verified": sum(1 for item in published if item.verification == verified),
            "in_progress": sum(1 for item in publications if item.status in (Publication.Status.DRAFT, Publication.Status.ACCEPTED)),
            "withdrawn": sum(1 for item in publications if item.status == Publication.Status.WITHDRAWN),
        },
        "training": {
            "count": len(courses),
            "verified": sum(1 for item in courses if item.verification == verified),
            "hours": sum(item.hours or 0 for item in courses),
            "verified_hours": sum(item.hours or 0 for item in courses if item.verification == verified),
        },
        "supervision": {
            "ongoing": sum(1 for item in supervisions if item.status == Supervision.Status.ONGOING),
            "completed": sum(1 for item in supervisions if item.status == Supervision.Status.COMPLETED),
        },
    }


def _norm(text):
    return " ".join((text or "").split()).lower()


def verified_courses(courses):
    """الدورة الموثّقة: لها وثيقة إثبات بملف، حالتها «موثّقة». بانتظار التوثيق أو بلا إثبات = غير موثّقة."""
    return (courses.filter(evidence__isnull=False, evidence__archived_at__isnull=True,
                           evidence__verification_status=PersonalDocument.Verification.VERIFIED).exclude(evidence__file=""))


def report_people(people, *, unit=None, subtree=False, specialization=""):
    """يضيّق موظفي النطاق (لا يوسّعه أبداً): وحدة بانتماء فعّال اليوم (وما تحتها إن subtree)، وتخصص مؤهل مكتمل.
    وحدة خارج النطاق أو غير موجودة تعطي نتيجة فارغة، فلا يُكشف شيء عنها."""
    if unit is not None:
        from apps.organisation.models import OrganisationUnit

        from .access import _memberships_in_force

        units = {unit}
        if subtree:
            parents = dict(OrganisationUnit.objects.values_list("pk", "parent_id"))
            changed = True
            while changed:
                changed = False
                for child, parent in parents.items():
                    if parent in units and child not in units:
                        units.add(child)
                        changed = True
        people = people.filter(pk__in=_memberships_in_force().filter(organisation_unit_id__in=units).values("profile__user_id"))
    if specialization:
        wanted = _norm(specialization)
        holders = {user_id for user_id, value in Qualification.objects.filter(
            user__in=people, status=Qualification.Status.GRADUATED).values_list("user_id", "general_specialization") if _norm(value) == wanted}
        people = people.filter(pk__in=holders)
    return people


def report_period(mode="last_365", year=None, today=None):
    """الفترة: «آخر 365 يوماً» = من (اليوم − 364) إلى اليوم شاملاً (365 يوماً)؛ «سنة تقويمية» = 1/1 إلى 31/12 من السنة المختارة.
    الدورة تقع في الفترة بتاريخ بدايتها."""
    today = today or timezone.localdate()
    if mode == "calendar":
        return {"mode": "calendar", "year": year, "start": datetime.date(year, 1, 1), "end": datetime.date(year, 12, 31)}
    return {"mode": "last_365", "year": None, "start": today - datetime.timedelta(days=364), "end": today}


def report(people, *, unit=None, subtree=False, specialization="", period=None):
    """تقرير التطوير على موظفي النطاق، كله ضمن فترة واحدة:
    - شيوع الدورات والمجالات: الدورات التي بدأت في الفترة، مسجّلةً وموثّقةً منفصلتين.
    - المتدرّب: موظف له دورة موثّقة واحدة على الأقل بدأت في الفترة؛ يُعدّ مرة واحدة.
    - التخصصات التي تحتاج تطويراً: أصحاب التخصص (كلٌّ مرة) بلا دورة موثّقة في الفترة.
    - الدورات المسجّلة غير الموثّقة في الفترة تُعرض للمراجعة ولا تُعدّ تدريباً."""
    from collections import Counter

    period = period or report_period()
    people = report_people(people, unit=unit, subtree=subtree, specialization=specialization)
    courses = TrainingCourse.objects.filter(user__in=people, start_date__gte=period["start"], start_date__lte=period["end"])
    verified = verified_courses(courses)
    verified_ids = set(verified.values_list("pk", flat=True))
    titles = Counter(" ".join(title.split()) for title in courses.values_list("title", flat=True))
    titles_ok = Counter(" ".join(title.split()) for title in verified.values_list("title", flat=True))
    fields = Counter(field.strip() for field in courses.exclude(field="").values_list("field", flat=True))
    fields_ok = Counter(field.strip() for field in verified.exclude(field="").values_list("field", flat=True))
    trained = set(verified.values_list("user_id", flat=True))
    recorded_people = set(courses.values_list("user_id", flat=True))
    by_specialization, untrained = Counter(), Counter()
    pairs, shown = set(), {}
    for user_id, value in Qualification.objects.filter(
            user__in=people, status=Qualification.Status.GRADUATED).order_by("pk").values_list("user_id", "general_specialization"):
        # التخصص الواحد بكتابات مختلفة (حالة الأحرف والمسافات) تخصص واحد، يُعرض بأقدم كتابة مسجّلة؛ والموظف داخله مرة واحدة
        key = shown.setdefault(_norm(value), " ".join(value.split()))
        if (user_id, key) in pairs:
            continue
        pairs.add((user_id, key))
        by_specialization[key] += 1
        if user_id not in trained:
            untrained[key] += 1
    pending = (courses.exclude(pk__in=verified_ids).select_related("user__profile", "evidence").order_by("-start_date", "-pk")[:50])

    def name(user):
        return user.profile.name if hasattr(user, "profile") else user.get_username()

    return {
        "filters": {"unit": unit, "subtree": bool(subtree), "specialization": specialization or None},
        "period": {"mode": period["mode"], "year": period["year"], "start": period["start"], "end": period["end"]},
        "courses": {"recorded": courses.count(), "verified": len(verified_ids)},
        "top_courses": [{"title": title, "count": count, "verified": titles_ok.get(title, 0)} for title, count in titles.most_common(10)],
        "top_fields": [{"field": field, "count": count, "verified": fields_ok.get(field, 0)} for field, count in fields.most_common(10)],
        "needs_development": [{"specialization": key, "staff": by_specialization[key], "untrained": count}
                              for key, count in untrained.most_common(10)],
        "people": people.count(),
        "trained": len(trained),
        "with_unverified_only": len(recorded_people - trained),
        "unverified_courses": [{"id": item.pk, "person": name(item.user), "user_id": item.user_id, "title": item.title,
                                "start_date": item.start_date, "verification": item.verification} for item in pending],
    }
