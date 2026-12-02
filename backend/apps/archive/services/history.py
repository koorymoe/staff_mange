from ..models import ArchiveEvent
from . import letters


# --- سجل أحداث الكتاب ---

def letter_events(actor, letter_id):
    letter = letters.get_visible(actor, letter_id)
    return ArchiveEvent.objects.filter(letter=letter).select_related("actor__profile").order_by("created_at", "pk")
