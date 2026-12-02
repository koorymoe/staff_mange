"""الفهرس الموحّد: بحث واحد في كتب الأرشيف والمهام والأنشطة وكتب الشكر، دون نسخ أي وثيقة.

- كل مصدر يجيب بما يراه الشخص فيه، بقواعد تطبيقه نفسه. الأرشيف عبر سجل التطبيقات (لا استيراد)، فيبقى مستقلاً.
- البحث بنص (العنوان/الموضوع/الرقم)، و/أو بشخص (person): ما يخص هذا الموظف في كل مصدر، ضمن ما يراه الطالب.
- الأرشيف لا يربط الكتب بالأشخاص، فالبحث بشخص لا يشمله إلا بنص اسمه.
"""

from django.apps import apps
from django.contrib.auth import get_user_model
from django.db.models import Q
from rest_framework.exceptions import ValidationError
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

LIMIT = 12


def _letters(actor, text, person):
    if not text or not apps.is_installed("apps.archive"):
        return []
    config = apps.get_app_config("archive")
    rows = config.visible_letters(actor)
    rows = config.search_letters(rows, text)
    return [{"source": "archive", "id": row.pk, "title": row.subject, "number": row.registry_number,
             "date": row.letter_date or (row.registered_at.date() if row.registered_at else None),
             "url": f"/archive/{row.pk}"} for row in rows.order_by("-registered_at", "-pk")[:LIMIT]]


def _tasks(actor, text, person):
    from apps.assignments import access, codes

    rows = access.visible(actor, codes.VIEW)
    if text:
        rows = rows.filter(Q(title__icontains=text) | Q(description__icontains=text))
    if person:
        rows = rows.filter(members__user=person)
    return [{"source": "tasks", "id": row.pk, "title": row.title, "number": None, "date": row.due_date,
             "url": f"/assignments/{row.pk}"} for row in rows.distinct().order_by("-created_at")[:LIMIT]]


def _activities(actor, text, person):
    from apps.activities import access, codes

    rows = access.visible(actor, codes.VIEW).exclude(state="CANCELLED")
    if text:
        rows = rows.filter(title__icontains=text)
    if person:
        rows = rows.filter(participants__user=person)
    return [{"source": "activities", "id": row.pk, "title": row.title, "number": None, "date": row.start_date,
             "url": f"/administration/hr/activities/{row.pk}"} for row in rows.distinct().order_by("-start_date")[:LIMIT]]


def _commendations(actor, text, person):
    from apps.commendations import access, codes

    rows = access.visible(actor, codes.VIEW)
    if text:
        rows = rows.filter(Q(title__icontains=text) | Q(reference_number__icontains=text) | Q(serial_number__icontains=text))
    if person:
        rows = rows.filter(recipients__user=person)
    return [{"source": "commendations", "id": row.pk, "title": row.title, "number": row.serial_number or row.reference_number or None,
             "date": row.letter_date, "url": f"/administration/hr/thanks/{row.pk}"}
            for row in rows.distinct().order_by("-pk")[:LIMIT]]


SOURCES = {"archive": _letters, "tasks": _tasks, "activities": _activities, "commendations": _commendations}


class FinderView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        text = (request.query_params.get("q") or "").strip()[:100]
        person_id = request.query_params.get("person") or ""
        person = None
        if person_id:
            if not person_id.isdigit():
                raise ValidationError({"person": ["معرّف غير صالح."]})
            person = get_user_model().objects.filter(pk=int(person_id)).first()
        if len(text) < 2 and person is None:
            return Response({"results": {key: [] for key in SOURCES}})
        results = {}
        for key, source in SOURCES.items():
            try:
                results[key] = source(request.user, text, person)
            except LookupError:
                results[key] = []
        return Response({"results": results})
