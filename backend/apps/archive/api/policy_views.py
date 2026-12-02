"""مؤشرات الأرشيف، ومحدودية الاطلاع، والطباعة، والاحتفاظ والإتلاف."""

import datetime

from django.contrib.auth import get_user_model
from rest_framework import status
from rest_framework.exceptions import NotFound, ValidationError
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from .. import codes
from ..models import ArchiveLetter, Disposal, RetentionRule
from ..services import files, insights, letters, policy
from ..services._refusal import deciding_block, require
from .base import ArchiveAPIMixin
from .serializers import (
    AccessInputSerializer, DisposeInputSerializer, FileSummarySerializer, LetterDetailSerializer, RestrictInputSerializer,
    RetentionRuleSerializer,
)
from .views import _detail, _valid


def _date(value, name):
    if not value:
        return None
    try:
        return datetime.date.fromisoformat(value)
    except ValueError as error:
        raise ValidationError({name: ["تاريخ غير صالح."]}) from error


class InsightsView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        start, end = _date(request.query_params.get("from"), "from"), _date(request.query_params.get("to"), "to")
        if start and end and start > end:
            raise ValidationError({"to": ["نهاية المدة قبل بدايتها."]})
        return Response(insights.report(request.user, date_from=start, date_to=end, request=request))


class RestrictView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, letter_id):
        data = _valid(RestrictInputSerializer, request.data)
        return Response(_detail(policy.set_restricted(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)),
                                                      restricted=data["restricted"], request=request)))


class AccessView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def _rows(self, request, letter_id):
        return [{"user": {"id": row.user_id, "name": policy._name(row.user)}, "granted_by": policy._name(row.granted_by),
                 "at": row.created_at} for row in policy.access_list(request.user, int(letter_id))]

    def get(self, request, letter_id):
        return Response(self._rows(request, letter_id))

    def post(self, request, letter_id):
        data = _valid(AccessInputSerializer, request.data)
        user = get_user_model().objects.filter(pk=data["user"]).first()
        if user is None:
            raise ValidationError({"user": ["الشخص غير موجود."]})
        policy.change_access(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)), user=user, allow=data["allow"],
                             request=request)
        return Response(self._rows(request, letter_id))


class PrintView(ArchiveAPIMixin, APIView):
    """نسخة الطباعة: بيانات الكتاب مع ختم «طبعه فلان في…». الطلب نفسه يسجّل الطباعة."""
    permission_classes = [IsAuthenticated]

    def post(self, request, letter_id):
        from ..services import printing

        letter, stamp = policy.print_letter(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)), request=request)
        current = list(files.current_files(request.user, letter).select_related("uploaded_by__profile"))
        raw = str(request.data.get("layout", "") if hasattr(request.data, "get") else "")
        layout = printing.layout_for_print(int(raw) if raw.isdigit() else None)
        return Response({"letter": LetterDetailSerializer(letter, context={"files": current}).data, "stamp": stamp, "layout": layout})


class PrintLayoutsView(ArchiveAPIMixin, APIView):
    """قوالب ورقة الطباعة: القراءة والإدارة لمن يدير إعدادات الأرشيف."""
    permission_classes = [IsAuthenticated]

    @staticmethod
    def _out(row):
        from ..services import printing

        return {"id": row.pk, "name": row.name, "is_default": row.is_default, "config": printing.clean(row.config),
                "updated_at": row.updated_at}

    def get(self, request):
        from ..models import PrintLayout
        from ..services import printing

        with deciding_block(request.user, request):
            require(request.user, codes.MANAGE_SETTINGS)
        return Response({"results": [self._out(row) for row in PrintLayout.objects.all()], "defaults": printing.clean({}),
                         "fields": list(printing.FIELDS)})

    def post(self, request):
        from ..services import printing

        data = request.data if isinstance(request.data, dict) else {}
        row = printing.save(actor=request.user, name=data.get("name", ""), config=data.get("config", {}),
                            is_default=bool(data.get("is_default")), request=request)
        return Response(self._out(row), status=status.HTTP_201_CREATED)


class PrintLayoutView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def put(self, request, layout_id):
        from ..models import PrintLayout
        from ..services import printing

        data = request.data if isinstance(request.data, dict) else {}
        if not PrintLayout.objects.filter(pk=int(layout_id)).exists():
            raise NotFound()
        row = printing.save(actor=request.user, name=data.get("name", ""), config=data.get("config", {}),
                            is_default=bool(data.get("is_default")), layout_id=int(layout_id), request=request)
        return Response(PrintLayoutsView._out(row))

    def delete(self, request, layout_id):
        from ..models import PrintLayout
        from ..services import printing

        if not PrintLayout.objects.filter(pk=int(layout_id)).exists():
            raise NotFound()
        printing.delete(actor=request.user, layout_id=int(layout_id), request=request)
        return Response(status=status.HTTP_204_NO_CONTENT)


class RetentionView(ArchiveAPIMixin, APIView):
    """قاعدة الاحتفاظ المطبقة على الكتاب، وتاريخ استحقاقها، ومحضر الإتلاف إن وُجد."""
    permission_classes = [IsAuthenticated]

    def get(self, request, letter_id):
        letter = letters.get_visible(request.user, int(letter_id))
        rule = policy.rule_for(letter)
        disposal = Disposal.objects.filter(letter=letter).first()
        return Response({
            "rule": None if rule is None else {"id": rule.pk, "name": rule.name, "action": rule.action, "years": rule.years},
            "until": policy.retention_until(letter, rule),
            "disposal": None if disposal is None else {
                "reference": disposal.reference, "reason": disposal.reason, "at": disposal.created_at,
                "by": policy._name(disposal.disposed_by), "files": disposal.files,
            },
        })


class DisposeView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, letter_id):
        data = _valid(DisposeInputSerializer, request.data)
        return Response(_detail(policy.dispose(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)),
                                               reason=data["reason"], reference=data["reference"], request=request)))


class DueForDisposalView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        with deciding_block(request.user, request):
            require(request.user, codes.DISPOSE_LETTER)
        return Response([{
            "id": letter.pk, "registry_number": letter.registry_number, "subject": letter.subject,
            "direction": letter.direction, "letter_date": letter.letter_date, "until": until,
            "rule": {"name": rule.name, "action": rule.action},
        } for letter, rule, until in policy.due_for_disposal(request.user)])


class RetentionRulesView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def _guard(self, request):
        with deciding_block(request.user, request):
            require(request.user, codes.MANAGE_SETTINGS)

    def get(self, request):
        self._guard(request)
        rows = RetentionRule.objects.select_related("category", "letter_type").order_by("-is_active", "name")
        return Response(RetentionRuleSerializer(rows, many=True).data)

    def post(self, request):
        self._guard(request)
        serializer = RetentionRuleSerializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        return Response(RetentionRuleSerializer(_save_rule(request, serializer)).data, status=status.HTTP_201_CREATED)


class RetentionRuleView(RetentionRulesView):

    def patch(self, request, rule_id):
        self._guard(request)
        row = RetentionRule.objects.filter(pk=int(rule_id)).first()
        if row is None:
            raise NotFound()
        serializer = RetentionRuleSerializer(row, data=request.data, partial=True)
        serializer.is_valid(raise_exception=True)
        return Response(RetentionRuleSerializer(_save_rule(request, serializer)).data)


def _save_rule(request, serializer):
    from django.db import IntegrityError, transaction

    from apps.audit.models import AuditLog
    from apps.audit.services import record_event

    try:
        with transaction.atomic():
            row = serializer.save()
            record_event(AuditLog.Action.UPDATE, actor=request.user, target=row, request=request, changes={
                "event": "retention_rule", "years": row.years, "action": row.action, "active": row.is_active})
    except IntegrityError as error:
        raise ValidationError({"detail": ["توجد قاعدة فعّالة لنفس التصنيف والنوع."]}) from error
    return row


__all__ = ["FileSummarySerializer"]


# --- التجميد القانوني، والسلسلة، ورمز QR ---

class HoldView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, letter_id):
        from .serializers import HoldInputSerializer

        data = _valid(HoldInputSerializer, request.data)
        return Response(_detail(policy.set_hold(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)), hold=data["hold"],
                                                reason=data["reason"], request=request)))


class ThreadView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def _out(self, request, letter_id):
        from ..services import chain

        start, rows, kinds, hidden = chain.thread(request.user, int(letter_id))
        return {"letters": [{
            "id": row.pk, "registry_number": row.registry_number, "subject": row.subject, "direction": row.direction,
            "letter_date": row.letter_date, "party": row.party.name_ar if row.party else None, "current": row.pk == start.pk,
            "link": kinds.get(row.pk, (None, None))[0], "side": kinds.get(row.pk, (None, None))[1],
            "files": [{"id": item.pk, "original_name": item.original_name, "purged": bool(item.purged_at)}
                      for item in row.files.all() if item.is_current],
        } for row in rows], "hidden": hidden}

    def get(self, request, letter_id):
        return Response(self._out(request, letter_id))

    def post(self, request, letter_id):
        from ..services import chain
        from .serializers import LinkInputSerializer

        data = _valid(LinkInputSerializer, request.data)
        letter, other = ArchiveLetter(pk=int(letter_id)), ArchiveLetter(pk=data["target"])
        if data["remove"]:
            chain.unlink(actor=request.user, letter=letter, other=other, request=request)
        else:
            chain.link(actor=request.user, letter=letter, other=other, kind=data["kind"], request=request)
        return Response(self._out(request, letter_id))


class QrView(ArchiveAPIMixin, APIView):
    """رمز QR يفتح صفحة الكتاب؛ الصفحة نفسها تفحص الصلاحيات عند المسح. لا يحمل الرمز أي بيانات من الكتاب."""
    permission_classes = [IsAuthenticated]

    def get(self, request, letter_id):
        import io

        import qrcode
        import qrcode.image.svg
        from django.conf import settings as django_settings
        from django.http import HttpResponse

        letter = letters.get_visible(request.user, int(letter_id))
        base = getattr(django_settings, "FRONTEND_URL", "") or request.query_params.get("base", "")
        if not base.startswith(("http://", "https://")) or len(base) > 200:
            raise ValidationError({"base": ["عنوان الواجهة غير صالح."]})
        image = qrcode.make(f"{base.rstrip('/')}/archive/{letter.pk}", image_factory=qrcode.image.svg.SvgPathImage, box_size=10)
        buffer = io.BytesIO()
        image.save(buffer)
        response = HttpResponse(buffer.getvalue(), content_type="image/svg+xml")
        response["Cache-Control"] = "private, max-age=3600"
        return response



# --- القوالب والاقتراح ---

class TemplatesView(ArchiveAPIMixin, APIView):
    """القوالب الفعّالة لمن يسجّل الصادر؛ وكلها مع الإضافة والتعديل لمن يملك إدارة الإعدادات."""
    permission_classes = [IsAuthenticated]

    def get(self, request):
        from ..models import LetterTemplate
        from .serializers import TemplateSerializer

        rows = LetterTemplate.objects.select_related("signatory__profile").order_by("name")
        if request.query_params.get("all") in ("1", "true"):
            with deciding_block(request.user, request):
                require(request.user, codes.MANAGE_SETTINGS)
        else:
            with deciding_block(request.user, request):
                require(request.user, codes.REGISTER_OUTGOING)
            rows = rows.filter(is_active=True)
        return Response(TemplateSerializer(rows, many=True).data)

    def post(self, request):
        from .serializers import TemplateSerializer

        with deciding_block(request.user, request):
            require(request.user, codes.MANAGE_SETTINGS)
        serializer = TemplateSerializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        return Response(TemplateSerializer(serializer.save()).data, status=status.HTTP_201_CREATED)


class TemplateView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def patch(self, request, template_id):
        from ..models import LetterTemplate
        from .serializers import TemplateSerializer

        with deciding_block(request.user, request):
            require(request.user, codes.MANAGE_SETTINGS)
        row = LetterTemplate.objects.filter(pk=int(template_id)).first()
        if row is None:
            raise NotFound()
        serializer = TemplateSerializer(row, data=request.data, partial=True)
        serializer.is_valid(raise_exception=True)
        return Response(TemplateSerializer(serializer.save()).data)


class SuggestView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        from ..services import search

        party = request.query_params.get("party")
        return Response(search.suggest(letters.visible_letters(request.user).exclude(state="DRAFT"),
                                       subject=(request.query_params.get("subject") or "")[:500],
                                       party=int(party) if party and party.isdigit() else None))
