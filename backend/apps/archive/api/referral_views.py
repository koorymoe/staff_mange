"""واجهة تتبّع الكتاب: الإحالات، وصندوق «محالة إليّ»، والرد والإغلاق."""

import uuid

from django.contrib.auth import get_user_model
from django.db.models import Q
from rest_framework import status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.parsers import MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.authorization import engine
from apps.organisation.models import OrganisationUnit

from ..models import ArchiveLetter, ArchiveReferral, TrackingSettings
from ..services import deadlines, files, letters, referrals, search
from ..services._refusal import deciding_block, require
from ..uploads import limit_archive_uploads
from .base import ArchiveAPIMixin
from .errors import UploadTooLarge
from .serializers import (
    AnswerInputSerializer, ArchiveInputSerializer, DeadlineInputSerializer, FileSummarySerializer, ReasonInputSerializer,
    ReferInputSerializer, ReferralSerializer, ReplyInputSerializer, SimilarInputSerializer, TrackingSettingsSerializer,
)
from .. import codes
from .views import _detail, _upload_status, _valid

BOXES = ("mine", "sent", "done")


def _addressed(actor, rows):
    ids = [row.pk for row in rows]
    return set(ArchiveReferral.objects.filter(referrals.addressed_q(actor), pk__in=ids,
                                              status__in=ArchiveReferral.OPEN).values_list("pk", flat=True))


def _many(actor, rows):
    rows = list(rows)
    return ReferralSerializer(rows, many=True, context={"addressed": _addressed(actor, rows)}).data


def _one(actor, row):
    return ReferralSerializer(row, context={"addressed": _addressed(actor, [row])}).data


def _recipient(data):
    user = None
    if data.get("to_user"):
        user = get_user_model().objects.filter(pk=data["to_user"]).first()
        if user is None:
            raise ValidationError({"to_user": ["الشخص غير موجود."]})
    return user, data.get("to_unit")


class LetterReferralsView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, letter_id):
        rows = referrals.letter_referrals(request.user, int(letter_id))
        letter = ArchiveLetter.objects.get(pk=int(letter_id))
        return Response({"referrals": _many(request.user, rows), "can_refer": referrals.require_refer(request.user, letter)})

    def post(self, request, letter_id):
        data = _valid(ReferInputSerializer, request.data)
        to_user, to_unit = _recipient(data)
        row = referrals.refer(actor=request.user, letter=ArchiveLetter(pk=int(letter_id)), to_user=to_user,
                              to_unit=to_unit, instruction=data["instruction"], due_date=data.get("due_date"),
                              request=request)
        return Response(_one(request.user, row), status=status.HTTP_201_CREATED)


class LetterTrackingView(ArchiveAPIMixin, APIView):
    """reply: ربط كتاب الرد الصادر؛ close: إغلاق المعاملة؛ reopen: إعادة فتحها."""
    permission_classes = [IsAuthenticated]

    def post(self, request, letter_id, action):
        letter = ArchiveLetter(pk=int(letter_id))
        if action == "reply":
            data = _valid(ReplyInputSerializer, request.data)
            result = referrals.link_reply(actor=request.user, letter=letter, reply=ArchiveLetter(pk=data["reply"]),
                                          request=request)
        elif action == "close":
            data = _valid(ArchiveInputSerializer, request.data)
            result = referrals.close(actor=request.user, letter=letter, note=data["note"], request=request)
        elif action == "reopen":
            data = _valid(ReasonInputSerializer, request.data)
            result = referrals.reopen(actor=request.user, letter=letter, reason=data["reason"], request=request)
        elif action == "deadline":
            data = _valid(DeadlineInputSerializer, request.data)
            result = deadlines.set_deadline(actor=request.user, letter=letter, due_date=data["due_date"],
                                            urgent=data["urgent"], request=request)
        else:
            raise NotFound()
        return Response(_detail(result))


class ReferralInboxView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        box = request.query_params.get("box") or "mine"
        if box not in BOXES:
            raise ValidationError({"box": [f"المسموح: {', '.join(BOXES)}."]})
        rows = referrals.inbox(request.user, box)
        if request.query_params.get("overdue") in ("1", "true"):
            rows = [row for row in rows if referrals.overdue(row)]
        else:
            rows = rows[:200]
        return Response(_many(request.user, rows))


class ReferralCountView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = list(referrals.inbox(request.user, "mine"))
        return Response({"waiting": len(rows), "overdue": sum(1 for row in rows if referrals.overdue(row))})


class ReferralActionView(ArchiveAPIMixin, APIView):
    """acknowledge، answer، withdraw، forward (إحالة المستلم إلى غيره)."""
    permission_classes = [IsAuthenticated]

    def post(self, request, referral_id, action):
        row = ArchiveReferral(pk=int(referral_id))
        if action == "acknowledge":
            result = referrals.acknowledge(actor=request.user, referral=row, request=request)
        elif action == "answer":
            data = _valid(AnswerInputSerializer, request.data)
            result = referrals.answer(actor=request.user, referral=row, text=data["answer"], request=request)
        elif action == "withdraw":
            data = _valid(ReasonInputSerializer, request.data)
            result = referrals.withdraw(actor=request.user, referral=row, reason=data["reason"], request=request)
        elif action == "escalate":
            result = deadlines.escalate(actor=request.user, referral=row, request=request)
        elif action == "forward":
            data = _valid(ReferInputSerializer, request.data)
            to_user, to_unit = _recipient(data)
            parent = ArchiveReferral.objects.filter(pk=row.pk).first()
            if parent is None:
                raise NotFound()
            result = referrals.refer(actor=request.user, letter=parent.letter, parent=parent, to_user=to_user,
                                     to_unit=to_unit, instruction=data["instruction"], due_date=data.get("due_date"),
                                     request=request)
            return Response(_one(request.user, result), status=status.HTTP_201_CREATED)
        else:
            raise NotFound()
        return Response(_one(request.user, ArchiveReferral.objects.get(pk=result.pk)))


class ReferralFileView(ArchiveAPIMixin, APIView):
    """مرفق إجابة يرفعه المُحال إليه قبل الإجابة."""
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser]

    def post(self, request, referral_id):
        handler = limit_archive_uploads(request._request)
        row = ArchiveReferral.objects.filter(pk=int(referral_id)).first()
        if row is None:
            raise NotFound()
        files.authorize_answer_upload(actor=request.user, referral=row)
        data = request.data
        if handler.exceeded:
            raise UploadTooLarge()
        uploads = request.FILES.getlist("file")
        if len(uploads) != 1:
            raise ValidationError({"file": ["أرسل ملفاً واحداً."]})
        try:
            upload_id = uuid.UUID(str(data.get("upload_id", "")))
        except ValueError as error:
            raise ValidationError({"upload_id": ["معرّف رفع غير صالح."]}) from error
        answer = _upload_status(upload_id, request.user)
        record = files.add_file(actor=request.user, letter=row.letter, upload=uploads[0], upload_id=upload_id,
                                request=request, referral=row)
        return Response(FileSummarySerializer(record).data, status=answer)


class RecipientsView(ArchiveAPIMixin, APIView):
    """بحث عن شخص أو وحدة للإحالة. لا يكشف إلا الاسم."""
    permission_classes = [IsAuthenticated]

    def get(self, request):
        # The list of names is for those who refer letters, not for every employee.
        if not {codes.REFER_LETTER, codes.RESPOND_REFERRAL, codes.ESCALATE_REFERRAL} & set(engine.held_codes(request.user)):
            raise PermissionDenied("لا تملك صلاحية إحالة الكتب.")
        text = (request.query_params.get("q") or "").strip()[:60]
        people = get_user_model().objects.filter(is_active=True).select_related("profile")
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True)
        if text:
            people = people.filter(Q(profile__display_name__icontains=text) | Q(profile__first_name__icontains=text)
                                   | Q(profile__last_name__icontains=text) | Q(username__icontains=text))
            units = units.filter(Q(name_ar__icontains=text) | Q(name_en__icontains=text))
        rows = []
        for user in people.order_by("pk")[:15]:
            profile = getattr(user, "profile", None)
            rows.append({"kind": "user", "id": user.pk, "name": getattr(profile, "name", "") or user.get_username()})
        for unit in units.order_by("name_ar", "pk")[:15]:
            heads = referrals.unit_heads(unit)
            rows.append({"kind": "unit", "id": unit.pk, "name": unit.name_ar or unit.name_en,
                         "head": ", ".join(getattr(getattr(user, "profile", None), "name", "") or user.get_username()
                                           for user in heads) or None})
        return Response(rows)


class SimilarLettersView(ArchiveAPIMixin, APIView):
    """أقرب الكتب الظاهرة قبل تسجيل كتاب جديد: نفس رقم كتاب الجهة، أو موضوع متقارب."""
    permission_classes = [IsAuthenticated]

    def get(self, request):
        data = _valid(SimilarInputSerializer, request.query_params)
        found = search.similar(letters.visible_letters(request.user), subject=data.get("subject", ""),
                               external_reference=data.get("external_reference", ""), party=data.get("party"),
                               letter_date=data.get("letter_date"), exclude=data.get("exclude"))
        return Response([{
            "id": row.pk, "registry_number": row.registry_number, "subject": row.subject, "direction": row.direction,
            "letter_date": row.letter_date, "party": row.party.name_ar if row.party else None,
            "external_reference": row.external_reference, "reasons": reasons,
        } for row, reasons in found])


SETTINGS_KEYS = ("default_days", "ministry_days", "urgent_days", "remind_days_before", "notify_on_due_day",
                 "notify_referrer_when_late", "escalation_enabled", "escalate_after_days")


class TrackingSettingsView(ArchiveAPIMixin, APIView):
    permission_classes = [IsAuthenticated]

    def _out(self, row):
        from ..services import ocr

        return {**{key: getattr(row, key) for key in SETTINGS_KEYS}, "ocr_available": ocr.available()}

    def get(self, request):
        with deciding_block(request.user, request):
            require(request.user, codes.MANAGE_SETTINGS)
        return Response(self._out(TrackingSettings.current()))

    def put(self, request):
        data = _valid(TrackingSettingsSerializer, request.data)
        return Response(self._out(deadlines.save_settings(actor=request.user, values=data, request=request)))
