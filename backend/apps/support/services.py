"""منطق الدعم التقني: تقديم البلاغ، والرد عليه، وتغيير حالته. كل عملية تُسجَّل في التدقيق وتُشعر الطرف الآخر."""

import io

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.base import ContentFile
from django.db import transaction
from PIL import Image, UnidentifiedImageError

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.profile.models import Profile

from . import notify
from .codes import MANAGE_TICKET, VIEW_TICKET
from .models import SupportAttachment, SupportReply, SupportTicket

MAX_IMAGES = 3
MAX_IMAGE_BYTES = 5 * 1024 * 1024
IMAGE_TYPES = {"JPEG": "image/jpeg", "PNG": "image/png", "WEBP": "image/webp"}


def can_view(user, ticket):
    if ticket.requester.user_id == user.pk:
        return True
    return any(engine.authorize(user, code, ticket).allowed for code in (VIEW_TICKET, MANAGE_TICKET))


def can_manage(user, ticket):
    return engine.authorize(user, MANAGE_TICKET, ticket).allowed


def _image(upload):
    """يتأكد أن الملف صورة فعلاً (لا من امتداده) ومن نوعها وحجمها."""
    if upload.size > MAX_IMAGE_BYTES:
        raise ValidationError({"images": "الصورة أكبر من 5 ميغابايت."})
    data = upload.read()
    try:
        with Image.open(io.BytesIO(data)) as image:
            kind = image.format
            image.verify()
    except (UnidentifiedImageError, OSError) as broken:
        raise ValidationError({"images": "الملف ليس صورة صالحة."}) from broken
    if kind not in IMAGE_TYPES:
        raise ValidationError({"images": "الصور المقبولة: JPG وPNG وWEBP."})
    return data, IMAGE_TYPES[kind]


# كل جزء من النظام يظهر بالبلاغ لمن عنده أي صلاحية تبدأ بأحد هذه البادئات.
# الأجزاء غير المذكورة (الدخول، الملف الشخصي، التبليغات، أخرى) تظهر للجميع.
SECTION_PREFIXES = {
    SupportTicket.Section.LEAVES: ("leaves.",),
    SupportTicket.Section.HR: ("hr.", "commendations.", "activities."),
    SupportTicket.Section.ARCHIVE: ("archive.", "correspondence.", "document."),
    SupportTicket.Section.INVENTORY: ("inventory.", "procurement."),
    SupportTicket.Section.HALLS: ("halls.",),
    SupportTicket.Section.TASKS: ("assignments.", "workflow.", "requests."),
}


def allowed_sections(user):
    """الأجزاء التي يگدر المستخدم يبلّغ عنها: ما يملك صلاحيته فقط."""
    from apps.authorization import engine

    if user.is_superuser:
        return list(SupportTicket.Section.values)
    held = set(engine.held_codes(user))
    return [value for value in SupportTicket.Section.values
            if value not in SECTION_PREFIXES or any(code.startswith(SECTION_PREFIXES[value]) for code in held)]


def submit(*, actor, kind, section, title, body, priority=SupportTicket.Priority.NORMAL, page="", images=(), request=None):
    profile = Profile.objects.filter(user_id=actor.pk).first()
    if profile is None:
        raise PermissionDenied("حسابك بلا ملف شخصي؛ راجع مدير النظام.")
    errors = {}
    if kind not in SupportTicket.Kind.values:
        errors["kind"] = "اختر نوع البلاغ."
    if section not in allowed_sections(actor):
        errors["section"] = "اختر الجزء من النظام."
    if priority not in SupportTicket.Priority.values:
        errors["priority"] = "أولوية غير معروفة."
    if not (title or "").strip():
        errors["title"] = "اكتب عنواناً مختصراً."
    if not (body or "").strip():
        errors["body"] = "اكتب التفاصيل."
    if len(images) > MAX_IMAGES:
        errors["images"] = f"{MAX_IMAGES} صور على الأكثر."
    if errors:
        raise ValidationError(errors)
    files = [_image(upload) for upload in images]
    with transaction.atomic():
        ticket = SupportTicket.objects.create(requester=profile, kind=kind, section=section, priority=priority,
                                              title=title.strip()[:200], body=body.strip(), page=(page or "")[:300])
        for data, content_type in files:
            attachment = SupportAttachment(ticket=ticket, content_type=content_type)
            attachment.image.save("screenshot", ContentFile(data), save=False)
            attachment.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=ticket, request=request,
                     changes={"event": "support_ticket_submitted", "kind": kind, "section": section})
        notify.submitted(ticket, actor)
    return ticket


def reply(*, actor, ticket, body="", status_to="", request=None):
    """صاحب البلاغ يرد فقط؛ من يملك support.manage_ticket يرد ويغيّر الحالة."""
    body = (body or "").strip()
    is_owner = ticket.requester.user_id == actor.pk
    manager = can_manage(actor, ticket)
    if not (is_owner or manager):
        raise PermissionDenied("لا تملك صلاحية الرد على هذا البلاغ.")
    if status_to and not manager:
        raise PermissionDenied("تغيير حالة البلاغ لفريق الدعم فقط.")
    if status_to and status_to not in SupportTicket.Status.values:
        raise ValidationError({"status_to": "حالة غير معروفة."})
    if status_to == ticket.status:
        status_to = ""
    if not body and not status_to:
        raise ValidationError({"body": "اكتب الرد."})
    with transaction.atomic():
        ticket = SupportTicket.objects.select_for_update().get(pk=ticket.pk)
        before = ticket.status
        row = SupportReply.objects.create(ticket=ticket, author=actor, body=body, status_to=status_to)
        if status_to:
            ticket.status = status_to
        elif manager and not is_owner and ticket.status == SupportTicket.Status.NEW:
            ticket.status = SupportTicket.Status.IN_PROGRESS  # أول رد من الدعم يعني أن البلاغ قيد المعالجة
        ticket.save(update_fields=["status", "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=ticket, request=request,
                     changes={"event": "support_ticket_replied", "status": [before, ticket.status]})
        notify.replied(ticket, row, actor, from_owner=is_owner)
    return row
