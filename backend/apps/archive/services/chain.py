"""الكتب المترابطة، وكشف المكرر عند التسجيل.

- الربط يحتاج archive.link_letters على الكتابين، والعرض لا يُظهر من السلسلة إلا ما يراه الشخص.
- المكرر: كتاب مسجّل من الجهة نفسها برقم كتابها نفسه في السنة نفسها. التسجيل يُرفض حتى يؤكده الموظف صراحة،
  ويُسجَّل التأكيد في سجل الكتاب. رقم الكتاب السابق لا يُكشف لمن لا يراه.
"""

from django.core.exceptions import ValidationError
from django.db.models import Q

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, LetterLink
from ._refusal import deciding_block

SELF = "لا يُربط الكتاب بنفسه."
UNKNOWN = "الكتاب المطلوب غير موجود أو لا تملك الاطلاع عليه."


class DuplicateLetter(ValidationError):
    def __init__(self, matches):
        self.matches = matches
        super().__init__({"duplicate": "سبق تسجيل كتاب من الجهة نفسها برقم الكتاب نفسه في السنة نفسها."})


def _letters():
    from . import letters

    return letters


def duplicates(letter):
    """الكتب المسجّلة المطابقة (الجهة + رقم كتاب الجهة + السنة)، دون الكتاب نفسه."""
    reference = (letter.external_reference or "").strip()
    if not reference or not letter.party_id:
        return ArchiveLetter.objects.none()
    rows = ArchiveLetter.objects.filter(party_id=letter.party_id, external_reference__iexact=reference,
                                        direction=letter.direction).exclude(state=ArchiveLetter.State.DRAFT).exclude(pk=letter.pk)
    year = letter.letter_date.year if letter.letter_date else None
    return rows.filter(letter_date__year=year) if year else rows.filter(letter_date__isnull=True)


def check_duplicate(actor, letter, *, confirmed):
    found = list(duplicates(letter)[:5])
    if not found:
        return []
    if not confirmed:
        visible = set(_letters().visible_letters(actor).filter(pk__in=[row.pk for row in found]).values_list("pk", flat=True))
        raise DuplicateLetter([{"id": row.pk, "registry_number": row.registry_number} if row.pk in visible else {"id": None, "registry_number": None}
                               for row in found])
    return found


def note_duplicate(letter, actor, found):
    if found:
        ArchiveEvent.objects.create(letter=letter, kind=ArchiveEvent.Kind.DUPLICATE, actor=actor,
                                    details={"matches": [row.pk for row in found]})


# --- السلسلة ---

def link(*, actor, letter, other, kind, request=None):
    letters = _letters()
    if letter.pk == other.pk:
        raise ValidationError({"target": SELF})
    with deciding_block(actor, request):
        source = letters.lock_visible(actor, letter.pk)
        target = letters.visible_letters(actor).filter(pk=other.pk).exclude(state=ArchiveLetter.State.DRAFT).first()
        if target is None:
            raise ValidationError({"target": UNKNOWN})
        letters._require(actor, codes.LINK_LETTERS, source)
        letters._require(actor, codes.LINK_LETTERS, target)
        if LetterLink.objects.filter(Q(source=source, target=target) | Q(source=target, target=source)).exists():
            return source
        LetterLink.objects.create(source=source, target=target, kind=kind, created_by=actor)
        for one, two in ((source, target), (target, source)):
            ArchiveEvent.objects.create(letter=one, kind=ArchiveEvent.Kind.LINKED, actor=actor,
                                        details={"other": two.pk, "registry_number": two.registry_number, "link": kind})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=source, request=request,
                     changes={"event": "letters_linked", "target": target.pk, "kind": kind})
    return source


def unlink(*, actor, letter, other, request=None):
    letters = _letters()
    with deciding_block(actor, request):
        source = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.LINK_LETTERS, source)
        rows = LetterLink.objects.filter(Q(source=source, target_id=other.pk) | Q(source_id=other.pk, target=source))
        if not rows.exists():
            return source
        rows.delete()
        ArchiveEvent.objects.create(letter=source, kind=ArchiveEvent.Kind.UNLINKED, actor=actor, details={"other": other.pk})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=source, request=request,
                     changes={"event": "letters_unlinked", "target": other.pk})
    return source


def thread(actor, letter_id):
    """السلسلة كاملة (بالانتقال عبر الروابط) مما يراه الشخص، مرتبة بالتاريخ، مع مرفقات كل كتاب."""
    letters = _letters()
    start = letters.get_visible(actor, letter_id)
    visible = letters.visible_letters(actor)
    seen, frontier, edges = {start.pk}, [start.pk], []
    while frontier and len(seen) < 60:
        rows = list(LetterLink.objects.filter(Q(source_id__in=frontier) | Q(target_id__in=frontier)))
        frontier = []
        for row in rows:
            edges.append(row)
            for pk in (row.source_id, row.target_id):
                if pk not in seen:
                    seen.add(pk)
                    frontier.append(pk)
    shown = {row.pk: row for row in visible.filter(pk__in=seen).select_related("party").prefetch_related("files")}
    kinds = {}
    for edge in edges:
        if edge.source_id == start.pk:
            kinds[edge.target_id] = (edge.kind, "out")
        elif edge.target_id == start.pk:
            kinds[edge.source_id] = (edge.kind, "in")
    ordered = sorted(shown.values(), key=lambda row: (row.letter_date or row.registered_at.date() if row.registered_at else row.created_at.date(), row.pk))
    hidden = len(seen) - len(shown)
    return start, ordered, kinds, hidden
