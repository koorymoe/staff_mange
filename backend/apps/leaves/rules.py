"""محرك القواعد: أي قاعدة تنطبق على نوع وفئة في تاريخ، واعتماد القواعد وإيقافها.

الاختيار (resolve):
1. المعتمدة فقط، والسارية في التاريخ المطلوب.
2. الملزمة (تشريع، تعليمات رسمية) تُقدَّم على غيرها؛ والإعداد التشغيلي أو القرار لا يطغى عليها.
3. الأخص فئةً يُقدَّم على العام، ثم الأحدث سرياناً.
4. لا قاعدة = None. المستدعي يقرر بوضوح «غير معتمد»؛ لا قيم افتراضية.

الاعتماد (approve) منفصل عن الإعداد: من يُعدّ المسودة لا يعتمدها بالضرورة (رمزان مختلفان). لا تُعتمد قاعدة غير ملزمة
لبند تحكمه قاعدة ملزمة سارية في الفترة نفسها، ولا قاعدتان متداخلتان لنفس البند والفئة والمرتبة إلا إذا حلّت إحداهما
محل الأخرى صراحة. القاعدة المعتمدة لا تُعدَّل؛ يُنشأ بديل يحل محلها، ويُغلق سريان القديمة يوماً قبل بدء البديل.
"""

import datetime
from decimal import Decimal, InvalidOperation

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction
from django.db.models import Q
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .models import BINDING_SOURCES, NOT_IMPLEMENTED_KEYS, LeaveRule, RuleEvent, RuleKey, RuleSource

Status = LeaveRule.Status
EDITABLE = ("key", "value", "user_type", "source", "reference_number", "reference_date", "issuer", "description",
            "effective_from", "effective_to", "supersedes")


def _active_on(day):
    return Q(effective_from__lte=day) & (Q(effective_to__isnull=True) | Q(effective_to__gte=day))


def resolve(leave_type, key, user_type, day):
    """القاعدة المطبّقة، أو None. user_type قد يكون None (لا فئة معتمدة للموظف): عندها تُقبل القواعد العامة فقط."""
    # الموقوفة تبقى نافذة ضمن فترتها المغلقة (لاحتساب ما وقع قبل إيقافها)، ولا تنطبق بعدها.
    rows = list(LeaveRule.objects.filter(_active_on(day), leave_type=leave_type, key=key, status__in=[Status.APPROVED, Status.RETIRED])
                .filter(Q(user_type__isnull=True) | Q(user_type=user_type) if user_type else Q(user_type__isnull=True)))
    if not rows:
        return None
    rows.sort(key=lambda rule: (rule.source in BINDING_SOURCES, rule.user_type_id is not None, rule.effective_from, rule.pk),
              reverse=True)
    return rows[0]


def snapshot(rule):
    if rule is None:
        return None
    return {"id": rule.pk, "key": rule.key, "value": str(rule.value), "source": rule.source,
            "reference": rule.reference_number, "effective_from": rule.effective_from.isoformat(),
            "user_type": rule.user_type_id}


# --- الإعداد ---

def _clean(data):
    errors = {}
    if data.get("key") not in RuleKey.values:
        errors["key"] = "قاعدة غير معروفة."
    elif data["key"] in NOT_IMPLEMENTED_KEYS:
        errors["key"] = "هذا البند غير مطبَّق في النظام بعد؛ لا يُنشأ ولا يُعتمد حتى تُنفَّذ آليته بسند معتمد."
    try:
        value = Decimal(str(data.get("value")))
        if value < 0 or value != value.quantize(Decimal("0.01")):
            raise InvalidOperation
        data["value"] = value
    except (InvalidOperation, TypeError, ValueError):
        errors["value"] = "قيمة غير صالحة (رقم موجب بمنزلتين عشريتين على الأكثر)."
    if data.get("source") not in RuleSource.values:
        errors["source"] = "مصدر غير معروف."
    elif data["source"] != RuleSource.OPERATIONAL and not (data.get("reference_number") or "").strip():
        errors["reference_number"] = "رقم المستند أو القرار مطلوب لغير الإعداد التشغيلي."
    start, end = data.get("effective_from"), data.get("effective_to")
    if not isinstance(start, datetime.date):
        errors["effective_from"] = "تاريخ بدء السريان مطلوب."
    elif end is not None and end < start:
        errors["effective_to"] = "نهاية السريان قبل بدايته."
    if errors:
        raise ValidationError(errors)
    for field in ("reference_number", "issuer", "description"):
        data[field] = (data.get(field) or "").strip()
    return data


def create_rule(*, actor, leave_type, request=None, **data):
    data = _clean({field: data.get(field) for field in EDITABLE})
    with transaction.atomic():
        rule = LeaveRule.objects.create(leave_type=leave_type, created_by=actor, status=Status.DRAFT, **data)
        RuleEvent.objects.create(rule=rule, action="CREATED", actor=actor, changes=_view(rule))
        record_event(AuditLog.Action.CREATE, actor=actor, target=rule, request=request, changes=_view(rule))
    return rule


def update_draft(*, actor, rule, request=None, **data):
    with transaction.atomic():
        locked = LeaveRule.objects.select_for_update().get(pk=rule.pk)
        if locked.status != Status.DRAFT:
            raise ValidationError({"detail": "القاعدة المعتمدة أو الموقوفة لا تُعدَّل؛ أنشئ قاعدة بديلة تحل محلها."})
        before = _view(locked)
        merged = {field: getattr(locked, field) for field in EDITABLE}
        merged.update({field: value for field, value in data.items() if field in EDITABLE})
        merged = _clean(merged)
        for field, value in merged.items():
            setattr(locked, field, value)
        locked.save()
        after = _view(locked)
        changes = {key: {"old": before[key], "new": after[key]} for key in after if before[key] != after[key]}
        if changes:
            RuleEvent.objects.create(rule=locked, action="EDITED", actor=actor, changes=changes)
            record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes)
    return locked


def _view(rule):
    return {"key": rule.key, "value": str(rule.value), "user_type": rule.user_type_id, "source": rule.source,
            "reference_number": rule.reference_number, "reference_date": rule.reference_date.isoformat() if rule.reference_date else None,
            "issuer": rule.issuer, "effective_from": rule.effective_from.isoformat(),
            "effective_to": rule.effective_to.isoformat() if rule.effective_to else None,
            "supersedes": rule.supersedes_id, "description": rule.description}


def _overlap(rule):
    rows = LeaveRule.objects.filter(leave_type=rule.leave_type, key=rule.key, status=Status.APPROVED).exclude(pk=rule.pk)
    if rule.effective_to:
        rows = rows.filter(effective_from__lte=rule.effective_to)
    rows = rows.filter(Q(effective_to__isnull=True) | Q(effective_to__gte=rule.effective_from))
    return rows


def _require_other_person(rule, actor):
    """فصل المهام: لا يعتمد القاعدة من أنشأها أو عدّلها. الاستثناء الوحيد: superuser فعّال ورمز leaves.approve_rules
    موجود وفعّال في الفهرس (قرار المالك). يُعيد True إن طُبّق الاستثناء ليُسجَّل. لا يمتد إلى الإحلال أو الإيقاف أو غيرهما."""
    from .access import superuser_for
    from .codes import APPROVE_RULES

    authors = set(RuleEvent.objects.filter(rule=rule, action__in=["CREATED", "EDITED"]).values_list("actor_id", flat=True))
    authors.add(rule.created_by_id)
    if getattr(actor, "pk", None) not in authors:
        return False
    if superuser_for(actor, APPROVE_RULES):
        return True
    raise PermissionDenied("لا يعتمد القاعدة من صاغها أو عدّلها؛ يعتمدها مخوّل آخر.")


def _check_replacement(old, new):
    """من يحل محل من. المشروع يوثّق فقط أن التشريع والتعليمات ملزمة وأن الإعداد التشغيلي أدناها؛ لا ترتيب موثّقاً بين
    المصادر الأخرى. لذلك: يحل البديل محل قاعدة من مصدره نفسه، أو محل إعداد تشغيلي. ما عدا ذلك يُرفض هنا ويحتاج مراجعة
    قانونية (إيقاف القاعدة القديمة بسند إلغائها ثم اعتماد الجديدة)، فلا تُنهى قاعدة ملزمة بإعداد أو قرار."""
    if new.source == old.source or old.source == RuleSource.OPERATIONAL:
        return
    raise ValidationError({"supersedes": "لا تحل قاعدة من مصدر «%s» محل قاعدة من مصدر «%s» تلقائياً؛ هذه الحالة تحتاج مراجعة "
                                         "قانونية: أوقف القديمة بسند إلغائها ثم اعتمد الجديدة." % (new.get_source_display(), old.get_source_display())})


def approve(*, actor, rule, reason="", request=None):
    reason = (reason or "").strip()
    with transaction.atomic():
        locked = LeaveRule.objects.select_for_update().get(pk=rule.pk)
        if locked.status != Status.DRAFT:
            raise ValidationError({"detail": "تُعتمد المسودات فقط."})
        if locked.key in NOT_IMPLEMENTED_KEYS:
            raise ValidationError({"key": "هذا البند غير مطبَّق في النظام بعد؛ لا يُعتمد."})
        exempt = _require_other_person(locked, actor)
        others = _overlap(locked)
        if locked.supersedes_id:
            old = LeaveRule.objects.select_for_update().get(pk=locked.supersedes_id)
            if old.leave_type_id != locked.leave_type_id or old.key != locked.key or old.status != Status.APPROVED:
                raise ValidationError({"supersedes": "تحل القاعدة محل قاعدة معتمدة لنفس النوع والبند فقط."})
            if old.effective_from >= locked.effective_from:
                raise ValidationError({"effective_from": "يبدأ سريان البديل بعد بدء القاعدة التي يحل محلها."})
            _check_replacement(old, locked)
            others = others.exclude(pk=old.pk)
        if locked.source not in BINDING_SOURCES:
            same_scope = others.filter(Q(user_type__isnull=True) | Q(user_type=locked.user_type_id))
            if same_scope.filter(source__in=BINDING_SOURCES).exists():
                raise ValidationError({"source": "يحكم هذا البند تشريع أو تعليمات سارية؛ لا يُعتمد إعداد أو قرار يتجاوزه."})
        clash = others.filter(user_type=locked.user_type_id, source__in=BINDING_SOURCES if locked.binding else
                              [source for source in RuleSource.values if source not in BINDING_SOURCES])
        if clash.exists():
            raise ValidationError({"effective_from": "توجد قاعدة معتمدة لنفس البند والفئة في الفترة نفسها؛ اجعل هذه تحل محلها."})
        now = timezone.now()
        if locked.supersedes_id:
            old.effective_to = locked.effective_from - datetime.timedelta(days=1)
            old.save(update_fields=["effective_to", "updated_at"])
            RuleEvent.objects.create(rule=old, action="SUPERSEDED", actor=actor, changes={"effective_to": old.effective_to.isoformat(),
                                                                                       "by": locked.pk}, reason=reason)
        locked.status, locked.approved_by, locked.approved_at, locked.status_reason = Status.APPROVED, actor, now, reason
        locked.save(update_fields=["status", "approved_by", "approved_at", "status_reason", "updated_at"])
        RuleEvent.objects.create(rule=locked, action="SELF_EXEMPT" if exempt else "APPROVED", actor=actor, reason=reason)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"status": {"old": Status.DRAFT, "new": Status.APPROVED}, "reason": reason,
                              "self_approval_exemption": exempt})
    return locked


def retire(*, actor, rule, reason, reference="", request=None):
    """إيقاف قاعدة معتمدة من الآن فصاعداً (لا أثر رجعي): يُغلق سريانها بتاريخ اليوم، وما طُبّق قبلها يبقى.
    القاعدة الملزمة (تشريع أو تعليمات) لا تُوقف إلا برقم مستند إلغائها أو تعديلها."""
    reason = (reason or "").strip()
    reference = (reference or "").strip()
    if not reason:
        raise ValidationError({"reason": "سبب الإيقاف مطلوب."})
    with transaction.atomic():
        locked = LeaveRule.objects.select_for_update().get(pk=rule.pk)
        if locked.status != Status.APPROVED:
            raise ValidationError({"detail": "تُوقف القواعد المعتمدة فقط."})
        if locked.binding and not reference:
            raise ValidationError({"reference": "إيقاف قاعدة ملزمة يتطلب رقم مستند إلغائها أو تعديلها."})
        if reference:
            reason = "%s (السند: %s)" % (reason, reference)
        today = timezone.localdate()
        end = max(locked.effective_from, today) if locked.effective_to is None or locked.effective_to > today else locked.effective_to
        locked.status, locked.retired_by, locked.retired_at, locked.status_reason = Status.RETIRED, actor, timezone.now(), reason
        locked.effective_to = end
        locked.save(update_fields=["status", "retired_by", "retired_at", "status_reason", "effective_to", "updated_at"])
        RuleEvent.objects.create(rule=locked, action="RETIRED", actor=actor, reason=reason, changes={"effective_to": end.isoformat()})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"status": {"old": Status.APPROVED, "new": Status.RETIRED}, "reason": reason})
    return locked
