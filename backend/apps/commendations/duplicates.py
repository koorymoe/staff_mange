"""فحص التكرار بمستويين منفصلين.

- مؤكد (يُمنع دائماً، ولا يتجاوزه الإقرار): نفس الجهة + نفس الرقم الموحّد + نفس التاريخ، أو نفس بصمة الملف.
  كتاب بلا رقم لا يدخل الفحص الأول، لكن يُفحص بملفه وبالتشابه. الملغى لا يُحسب.
- محتمل (تحذير؛ يُحفظ فقط بإقرار وسبب): نفس الرقم مع جهة أو تاريخ مختلف؛ نفس الجهة والنوع وتاريخ خلال 30 يوماً مع
  مستفيد مشترك؛ نفس المستفيد والنوع والتاريخ؛ أو درجة تشابه عالية (رقم بالأرقام نفسها، مستفيدون مشتركون، عنوان متقارب،
  تاريخ قريب) فيها مؤشر قوي واحد على الأقل. لكل سجل مشابه درجة وأسباب تُعرض للمراجعة.

السجل الذي يصحّحه هذا الكتاب (supersedes) مستثنى من الفحص: البديل يحمل رقمه وملفه عمداً.
"""

import datetime
import re

from django.db import connection
from django.db.models import Q

from .models import Commendation

WINDOW_DAYS = 30
CONFIRMED_REFERENCE, CONFIRMED_FILE = "same_reference", "same_file"
SAME_NUMBER, NEAR_DATE, SAME_PERSON_DAY = "same_number_elsewhere", "same_issuer_near_date", "same_person_kind_date"


def _live(exclude_ids):
    return Commendation.objects.exclude(state=Commendation.State.CANCELLED).exclude(pk__in=[pk for pk in exclude_ids if pk])


# --- مقارنة ذكية: لكل سجل مشابه درجة (0-100) وأسباب، ليقرر الموظف المخوّل. لا تغيّر قاعدة المنع المؤكد. ---

SIMILAR_NUMBER, SIMILAR_TITLE, SHARED_RECIPIENTS = "similar_number", "similar_title", "shared_recipients"
SAME_ISSUER, SAME_KIND, SAME_DATE, CLOSE_DATE = "same_issuer", "same_kind", "same_date", "close_date"
SCORE_FLOOR = 45  # أقل درجة يُعرض عندها سجلٌ مشابه لم تطابقه قاعدة صريحة.
ARABIC = str.maketrans({"أ": "ا", "إ": "ا", "آ": "ا", "ة": "ه", "ى": "ي", "ؤ": "و", "ئ": "ي"})
DIACRITICS = re.compile(r"[\u064B-\u0652\u0640]")
WORDS = re.compile(r"\w+")
STOP = {"كتاب", "شكر", "وتقدير", "تقدير", "الى", "على", "في", "من", "عن", "السيد", "السيده", "the", "of", "for", "to"}


def _tokens(text):
    text = DIACRITICS.sub("", str(text or "").translate(ARABIC).lower())
    return {word for word in WORDS.findall(text) if len(word) > 1 and word not in STOP}


def _jaccard(left, right):
    return len(left & right) / len(left | right) if left and right else 0.0


def _digits(key):
    return re.sub(r"\D", "", key or "")


def _score(probe, other, recipients):
    """درجة التشابه وأسبابها بين الكتاب الجديد وسجل قائم."""
    reasons, score = [], 0
    if probe["reference_key"] and other.reference_key == probe["reference_key"]:
        reasons.append(SAME_NUMBER)
        score += 40
    elif probe["digits"] and len(probe["digits"]) >= 3 and _digits(other.reference_key) == probe["digits"]:
        reasons.append(SIMILAR_NUMBER)
        score += 25
    if other.issuer_key == probe["issuer_key"]:
        reasons.append(SAME_ISSUER)
        score += 15
    if probe["kind_id"] and other.kind_id == probe["kind_id"]:
        reasons.append(SAME_KIND)
        score += 5
    if probe["letter_date"]:
        gap = abs((other.letter_date - probe["letter_date"]).days)
        if gap == 0:
            reasons.append(SAME_DATE)
            score += 15
        elif gap <= WINDOW_DAYS:
            reasons.append(CLOSE_DATE)
            score += 10 if gap <= 7 else 5
    if probe["users"]:
        theirs = recipients.get(other.pk, set())
        shared = len(probe["users"] & theirs)
        if shared:
            reasons.append(SHARED_RECIPIENTS)
            score += round(25 * shared / max(len(probe["users"] | theirs), 1)) + 5
    similarity = _jaccard(probe["title"], _tokens(other.title))
    if similarity >= 0.5:
        reasons.append(SIMILAR_TITLE)
        score += round(20 * similarity)
    return min(score, 100), reasons, len(probe["users"] & recipients.get(other.pk, set()))


def _row(item, code, *, score=None, reasons=(), shared=0):
    return {"id": item.pk, "code": code, "title": item.title, "reference_number": item.reference_number,
            "letter_date": str(item.letter_date), "state": item.state, "issuer_key": item.issuer_key,
            "score": score, "reasons": list(reasons), "shared_recipients": shared}


def find(*, issuer_key, reference_key, letter_date, kind_id, user_ids, sha256="", exclude_ids=(), title=""):
    live = _live(exclude_ids)
    confirmed, seen = [], set()
    if reference_key:
        for item in live.filter(issuer_key=issuer_key, reference_key=reference_key, letter_date=letter_date):
            seen.add(item.pk)
            confirmed.append(_row(item, CONFIRMED_REFERENCE, score=100))
    if sha256:
        for item in live.filter(sha256=sha256).exclude(pk__in=seen):
            seen.add(item.pk)
            confirmed.append(_row(item, CONFIRMED_FILE, score=100))

    # المرشحون: من القواعد الصريحة، ومن جيرانٍ يحتمل تشابههم (نفس الرقم أو أرقامه، أو نفس الجهة أو مستفيد مشترك بتاريخ قريب).
    users = set(user_ids or [])
    probe = {"reference_key": reference_key, "digits": _digits(reference_key), "issuer_key": issuer_key, "kind_id": kind_id,
             "letter_date": letter_date, "users": users, "title": _tokens(title)}
    near = Q()
    if reference_key:
        near |= Q(reference_key=reference_key)
        if len(probe["digits"]) >= 3:
            near |= Q(reference_key__contains=probe["digits"])
    if letter_date:
        window = (letter_date - datetime.timedelta(days=WINDOW_DAYS), letter_date + datetime.timedelta(days=WINDOW_DAYS))
        near |= Q(letter_date__range=window, issuer_key=issuer_key)
        if users:
            near |= Q(letter_date__range=window, recipients__user_id__in=users)
    if not near:
        return {"confirmed": confirmed, "possible": []}
    candidates = list(live.filter(near).exclude(pk__in=seen).distinct()[:200])
    recipients = {}
    for commendation_id, user_id in Commendation.recipients.rel.related_model.objects.filter(
            commendation__in=[item.pk for item in candidates]).values_list("commendation_id", "user_id"):
        recipients.setdefault(commendation_id, set()).add(user_id)

    possible = []
    for item in candidates:
        score, reasons, shared = _score(probe, item, recipients)
        # القواعد الصريحة السابقة تبقى كما هي (تُعرض دائماً)؛ وما سواها بحسب الدرجة.
        if SAME_NUMBER in reasons:
            code = SAME_NUMBER
        elif SAME_ISSUER in reasons and SAME_KIND in reasons and (SAME_DATE in reasons or CLOSE_DATE in reasons) and shared:
            code = NEAR_DATE
        elif SAME_KIND in reasons and SAME_DATE in reasons and shared:
            code = SAME_PERSON_DAY
        elif score >= SCORE_FLOOR and {SIMILAR_NUMBER, SHARED_RECIPIENTS} & set(reasons):
            # الجهة والتاريخ والعنوان وحدها لا تكفي (جهة واحدة قد تصدر كتباً بعنوان واحد لأشخاص مختلفين في يوم واحد):
            # يلزم مؤشر قوي، رقم متقارب أو مستفيد مشترك.
            code = SIMILAR_NUMBER if SIMILAR_NUMBER in reasons else SHARED_RECIPIENTS
        else:
            continue
        possible.append(_row(item, code, score=score, reasons=reasons, shared=shared))
    possible.sort(key=lambda row: -row["score"])
    return {"confirmed": confirmed, "possible": possible}


def lock(issuer_key, reference_key, sha256):
    """قفل استشاري حتى نهاية المعاملة على مفتاحي التكرار المؤكد: طلبان متزامنان لا يمرّان معاً.
    القيدان الفريدان في القاعدة يبقيان الحَكَم الأخير."""
    keys = sorted({f"ref:{issuer_key}:{reference_key}" if reference_key else "", f"file:{sha256}" if sha256 else ""} - {""})
    with connection.cursor() as cursor:
        for key in keys:
            cursor.execute("SELECT pg_advisory_xact_lock(hashtext(%s))", [f"commendations:{key}"])
