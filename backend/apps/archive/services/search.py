"""البحث داخل الكتب ومحتوى مرفقاتها، والكتب المشابهة قبل التسجيل.

- النص يُستخرج من طبقة النص في PDF عند الرفع (pypdf). الصور والمسح الضوئي تحتاج OCR (ocr.py)، ويُستعمل فقط إن كان مثبتاً.
- البحث يوحّد الحروف العربية (أ إ آ ← ا، ة ← ه، ى ← ي، بلا تشكيل ولا تطويل) في النص المخزَّن وفي عبارة البحث.
- نص البحث (search_text) يُحدَّث من الخدمات فقط، ولا يُعرض للمستخدم إلا مقتطفاً من كتاب يراه.
"""

import logging
import re

from django.db.models import Q

from ..models import ArchiveFile, ArchiveLetter

logger = logging.getLogger(__name__)

MAX_TEXT = 200_000
SNIPPET = 70
_MARKS = re.compile(r"[ً-ْـٰ]")
_SPACES = re.compile(r"\s+")
_WORDS = re.compile(r"[\w؀-ۿ]{3,}")
STOP = {"الى", "على", "عن", "من", "في", "مع", "حول", "بشان", "بخصوص", "كتاب", "كتابكم", "المرقم", "ذي", "العدد", "the", "and", "for"}


def normalise(text):
    text = _MARKS.sub("", (text or "").lower())
    text = text.replace("أ", "ا").replace("إ", "ا").replace("آ", "ا").replace("ة", "ه").replace("ى", "ي").replace("ؤ", "و").replace("ئ", "ي")
    return _SPACES.sub(" ", text).strip()


# --- استخراج النص ---

def extract(upload, kind, *, ocr=False):
    """(text, source) لملف مرفوع. لا يرمي أبداً: الفشل يعني ملفاً بلا نص قابل للبحث.
    عند الرفع: طبقة نص PDF فقط (سريعة). OCR يجري لاحقاً في الخلفية (archive_index_text) لأنه بطيء."""
    text, source = "", "NONE"
    try:
        upload.seek(0)
        if kind == ArchiveFile.Kind.PDF:
            from pypdf import PdfReader

            reader = PdfReader(upload, strict=False)
            text = "\n".join((page.extract_text() or "") for page in reader.pages[:300])
            source = "PDF" if text.strip() else "NONE"
        if not text.strip() and ocr:
            from . import ocr as engine

            upload.seek(0)
            found = engine.read(upload, kind)
            if found:
                text, source = found, "OCR"
    except Exception as error:  # noqa: BLE001 — الاستخراج لا يمنع حفظ المرفق
        logger.info("Archive text extraction failed: %s", type(error).__name__)
        text, source = "", "NONE"
    finally:
        upload.seek(0)
    return text.strip()[:MAX_TEXT], source


# --- نص البحث للكتاب ---

def refresh(letter):
    party = letter.party
    parts = [letter.registry_number or "", letter.external_reference, letter.subject, letter.summary,
             getattr(party, "name_ar", "") or "", getattr(party, "name_en", "") or ""]
    parts += list(ArchiveFile.objects.filter(letter_id=letter.pk, is_current=True).values_list("text", flat=True))
    value = normalise(" ".join(part for part in parts if part))
    if value != letter.search_text:
        ArchiveLetter.objects.filter(pk=letter.pk).update(search_text=value)
        letter.search_text = value
    return letter


def matches_q(phrase):
    """كل كلمة من العبارة يجب أن توجد (ترتيب حر)."""
    words = normalise(phrase).split(" ")
    condition = Q()
    for word in words[:8]:
        if word:
            condition &= Q(search_text__icontains=word)
    return condition


def snippet(letter, phrase):
    """مقتطف حول أول موضع للعبارة في نص المرفقات، إن وُجدت فيه لا في البيانات."""
    words = [word for word in normalise(phrase).split(" ") if word]
    if not words:
        return None
    for text in ArchiveFile.objects.filter(letter_id=letter.pk, is_current=True).exclude(text="").values_list("text", flat=True):
        flat = normalise(text)
        at = flat.find(words[0])
        if at >= 0:
            start = max(0, at - SNIPPET)
            return ("…" if start else "") + flat[start:at + len(words[0]) + SNIPPET] + ("…" if at + SNIPPET < len(flat) else "")
    return None


# --- الكتب المشابهة قبل التسجيل ---

def _keywords(text):
    return [word for word in dict.fromkeys(_WORDS.findall(normalise(text))) if word not in STOP][:10]


def similar(visible, *, subject="", external_reference="", party=None, letter_date=None, exclude=None, limit=5):
    """أقرب الكتب الظاهرة للشخص: نفس رقم كتاب الجهة أولاً، ثم أكثر كلمات الموضوع اشتراكاً."""
    rows = visible.exclude(pk=exclude) if exclude else visible
    reference = (external_reference or "").strip()
    words = _keywords(subject)
    condition = Q(pk__in=[])
    if reference:
        condition |= Q(external_reference__iexact=reference)
    for word in words:
        condition |= Q(search_text__icontains=word)
    if not reference and not words:
        return []
    scored = []
    for row in rows.filter(condition).select_related("party").order_by("-pk")[:300]:
        score, reasons = 0, []
        if reference and row.external_reference.strip().lower() == reference.lower():
            score += 10
            reasons.append("reference")
            if party is not None and row.party_id == getattr(party, "pk", party):
                score += 5
                reasons.append("party")
        common = sum(1 for word in words if word in row.search_text)
        if words and common:
            score += round(6 * common / len(words), 1)
            if common / len(words) >= 0.5:
                reasons.append("subject")
        if letter_date and row.letter_date == letter_date:
            score += 1
            reasons.append("date")
        if score >= 3:
            scored.append((score, row, reasons))
    scored.sort(key=lambda item: (-item[0], -item[1].pk))
    return [(row, reasons) for _score, row, reasons in scored[:limit]]


def suggest(visible, *, subject="", party=None):
    """اقتراح النوع والتصنيف والوحدة المختصة من كتب سابقة مشابهة (عدّ بسيط). القرار للموظف دائماً."""
    from collections import Counter

    from ..models import ArchiveReferral

    found = similar(visible, subject=subject, party=party, limit=30)
    rows = [row for row, _ in found]
    if party and not rows:
        rows = list(visible.filter(party_id=getattr(party, "pk", party)).order_by("-pk")[:30])
    if not rows:
        return {"based_on": 0}
    ids = [row.pk for row in rows]

    def top(values):
        values = [value for value in values if value]
        if not values:
            return None
        value, count = Counter(values).most_common(1)[0]
        return {"id": value, "share": round(100 * count / len(rows))}

    units = ArchiveReferral.objects.filter(letter_id__in=ids, to_unit__isnull=False).values_list("to_unit_id", flat=True)
    return {
        "based_on": len(rows),
        "letter_type": top([row.letter_type_id for row in rows]),
        "category": top([row.category_id for row in rows]),
        "owning_unit": top([row.owning_unit_id for row in rows]),
        "refer_unit": top(list(units)),
    }
