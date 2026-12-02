"""ربط التكليف بمعاملة قائمة (مخاطبة، طلب إداري، وثيقة) بدل تكرار بياناتها.

- الرابط مرجع فقط: لا نسخ لبيانات المعاملة، ولا اعتماد بين التطبيقين في النماذج.
- كل عرض يُفحص بصلاحيات التطبيق المالك للمعاملة: من لا يرى المعاملة يرى «مرجع غير متاح لك» بلا عنوانها.
- الأرشيف عبر سجل التطبيقات (apps.get_app_config) لا الاستيراد، فيبقى الأرشيف مستقلاً: يقرر هو ما يراه الشخص.
"""

from django.db.models import Q

CORRESPONDENCE, REQUEST, DOCUMENT, ARCHIVE = "CORRESPONDENCE", "REQUEST", "DOCUMENT", "ARCHIVE"
KINDS = (CORRESPONDENCE, REQUEST, DOCUMENT, ARCHIVE)


def _correspondence(actor):
    from apps.correspondence.models import Correspondence
    from apps.correspondence.services import inbox

    return inbox(actor) | Correspondence.objects.filter(created_by=actor)


def _requests(actor):
    from apps.profile.models import Profile
    from apps.requests.models import AdministrativeRequest
    from apps.requests.workflow_subject import REQUEST as SUBJECT
    from apps.workflow.services.queries import visible_instances

    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    handled = visible_instances(actor).filter(subject_type=SUBJECT.key).values("subject_id")
    return AdministrativeRequest.objects.filter(Q(requester=profile) | Q(pk__in=handled)) if profile else AdministrativeRequest.objects.filter(pk__in=handled)


def _documents(actor):
    from apps.document.services import visible_documents

    return visible_documents(actor)


def _archive(actor):
    from django.apps import apps

    return apps.get_app_config("archive").visible_letters(actor)


VISIBLE = {CORRESPONDENCE: _correspondence, REQUEST: _requests, DOCUMENT: _documents, ARCHIVE: _archive}
SEARCH = {CORRESPONDENCE: ("subject",), REQUEST: ("title",), DOCUMENT: ("title", "document_number"),
          ARCHIVE: ("registry_number", "subject", "external_reference")}
URL = {REQUEST: "/requests/{id}", ARCHIVE: "/archive/{id}"}


def visible(actor, kind):
    if kind not in VISIBLE or actor is None or not getattr(actor, "is_authenticated", False):
        return None
    return VISIBLE[kind](actor)


def describe(row, kind):
    label = str(row)
    number = getattr(row, "document_number", "") or getattr(row, "registry_number", "") or ""
    return {"kind": kind, "id": row.pk, "label": f"{number} — {label}" if number and number not in label else label,
            "url": URL[kind].format(id=row.pk) if kind in URL else None}


def find(actor, kind, object_id):
    rows = visible(actor, kind)
    return rows.filter(pk=object_id).first() if rows is not None else None


def search(actor, kind, text, limit=20):
    rows = visible(actor, kind)
    if rows is None:
        return []
    text = (text or "").strip()
    if text:
        condition = Q(pk=int(text)) if text.isdigit() else Q()
        for field in SEARCH[kind]:
            try:
                rows.model._meta.get_field(field)
            except Exception:  # noqa: BLE001 — حقل غير موجود في هذا التطبيق
                continue
            condition |= Q(**{f"{field}__icontains": text})
        rows = rows.filter(condition)
    return [describe(row, kind) for row in rows.order_by("-pk")[:limit]]

