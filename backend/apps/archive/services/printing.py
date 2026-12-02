"""قوالب ورقة الطباعة: تحقق صارم من الإعدادات (قيم مقيّدة، نصوص قصيرة)، وحفظ مدقَّق بصلاحية إدارة الإعدادات.

بلا قالب محفوظ تُستعمل الإعدادات الافتراضية: شعار الكلية بالوسط، وباركود أسفل الورقة، والباقي كما هو.
"""

import re

from django.core.exceptions import ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models.printing import PrintLayout
from ._refusal import deciding_block, require

FIELDS = ("registry_number", "direction", "letter_date", "received_or_issued_on", "external_reference", "party",
          "letter_type", "category", "owning_unit", "confidentiality")
# خطوط الورقة: الأربعة الأولى مضمّنة في النظام (مجانية)؛ «من الجهاز» تعمل إن كان الخط منصّباً على حاسبة الطباعة.
# الفارغ = خط النظام المعتاد.
FONTS = ("", "Amiri", "Noto Naskh Arabic", "Noto Kufi Arabic", "Cairo", "Simplified Arabic", "Traditional Arabic", "Arial",
         "Times New Roman")
LINE_HEIGHTS = ("1.2", "1.5", "1.8", "2", "2.5")
DEFAULT = {
    "paper": "A4", "font_size": 13, "font_family": "", "line_height": "1.8", "margin_mm": 16, "accent": "#0f4d34",
    "logo": {"show": True, "position": "center", "size": 90},
    "header": {"right": "", "center": "", "left": "", "show_college": True},
    "qr": {"show": True, "position": "left", "size": 90, "caption": "امسح الرمز للتحقق من صحة الكتاب"},
    "footer": "", "watermark": True, "show_files": True, "fields": list(FIELDS),
}
COLOR = re.compile(r"^#[0-9a-fA-F]{6}$")


def _text(value, limit, name):
    if not isinstance(value, str) or len(value) > limit:
        raise ValidationError({"config": f"«{name}» نص أطول من المسموح ({limit} حرفاً)."})
    return value.strip()


def _int(value, low, high, name):
    if not isinstance(value, int) or isinstance(value, bool) or not low <= value <= high:
        raise ValidationError({"config": f"«{name}» بين {low} و{high}."})
    return value


def _choice(value, allowed, name):
    if value not in allowed:
        raise ValidationError({"config": f"قيمة «{name}» غير مقبولة."})
    return value


def clean(raw):
    """يعيد إعدادات كاملة نظيفة؛ المفقود يأخذ الافتراضي، والمفاتيح الغريبة مرفوضة."""
    if not isinstance(raw, dict) or set(raw) - set(DEFAULT):
        raise ValidationError({"config": "إعدادات غير صالحة."})
    merged = {**DEFAULT, **raw}
    for key in ("logo", "header", "qr"):
        part = raw.get(key, {})
        if not isinstance(part, dict) or set(part) - set(DEFAULT[key]):
            raise ValidationError({"config": "إعدادات غير صالحة."})
        merged[key] = {**DEFAULT[key], **part}
    logo, header, qr = merged["logo"], merged["header"], merged["qr"]
    fields = merged["fields"]
    if not isinstance(fields, list) or len(set(fields)) != len(fields) or set(fields) - set(FIELDS):
        raise ValidationError({"config": "حقول الجدول غير صالحة."})
    if not COLOR.match(str(merged["accent"])):
        raise ValidationError({"config": "اللون بصيغة #RRGGBB."})
    return {
        "paper": _choice(merged["paper"], ("A4", "A5"), "حجم الورق"),
        "font_size": _int(merged["font_size"], 10, 18, "حجم الخط"),
        "font_family": _choice(merged["font_family"], FONTS, "نوع الخط"),
        "line_height": _choice(merged["line_height"], LINE_HEIGHTS, "تباعد الأسطر"),
        "margin_mm": _int(merged["margin_mm"], 8, 30, "الهامش"),
        "accent": merged["accent"],
        "logo": {"show": bool(logo["show"]), "position": _choice(logo["position"], ("right", "center", "left"), "مكان الشعار"),
                 "size": _int(logo["size"], 40, 180, "حجم الشعار")},
        "header": {side: _text(header[side], 400, "رأس الورقة") for side in ("right", "center", "left")}
        | {"show_college": bool(header["show_college"])},
        "qr": {"show": bool(qr["show"]), "position": _choice(qr["position"], ("right", "left"), "مكان الباركود"),
               "size": _int(qr["size"], 60, 180, "حجم الباركود"), "caption": _text(qr["caption"], 120, "جملة الباركود")},
        "footer": _text(merged["footer"], 300, "التذييل"),
        "watermark": bool(merged["watermark"]),
        "show_files": bool(merged["show_files"]),
        "fields": fields,
    }


def layout_for_print(layout_id=None):
    """قالب الطباعة: المطلوب إن وُجد، وإلا الافتراضي، وإلا الإعدادات الافتراضية."""
    from django.db import DatabaseError

    try:
        with transaction.atomic():
            row = PrintLayout.objects.filter(pk=layout_id).first() if layout_id else None
            row = row or PrintLayout.objects.filter(is_default=True).first()
    except DatabaseError:  # قبل تطبيق ترحيل القوالب: الطباعة تعمل بالافتراضي
        row = None
    return {"id": row.pk if row else None, "name": row.name if row else "", "config": clean(row.config) if row else clean({})}


def save(*, actor, name, config, is_default=False, layout_id=None, request=None):
    with deciding_block(actor, request):
        require(actor, codes.MANAGE_SETTINGS)
    name = _text(name, 100, "اسم القالب")
    if not name:
        raise ValidationError({"name": "اكتب اسم القالب."})
    config = clean(config)
    with transaction.atomic():
        row = PrintLayout.objects.select_for_update().get(pk=layout_id) if layout_id else PrintLayout()
        if PrintLayout.objects.filter(name=name).exclude(pk=row.pk).exists():
            raise ValidationError({"name": "يوجد قالب بهذا الاسم."})
        if is_default:
            PrintLayout.objects.filter(is_default=True).exclude(pk=row.pk).update(is_default=False)
        row.name, row.config, row.updated_by = name, config, actor
        row.is_default = bool(is_default) or (row.is_default and layout_id is not None)
        if not PrintLayout.objects.exclude(pk=row.pk).exists():
            row.is_default = True  # أول قالب = الافتراضي
        row.save()
        record_event(AuditLog.Action.UPDATE if layout_id else AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes={"event": "print_layout_saved", "name": name, "default": row.is_default})
    return row


def delete(*, actor, layout_id, request=None):
    with deciding_block(actor, request):
        require(actor, codes.MANAGE_SETTINGS)
    with transaction.atomic():
        row = PrintLayout.objects.select_for_update().get(pk=layout_id)
        if row.is_default:
            raise ValidationError({"detail": "لا يُحذف القالب الافتراضي؛ اجعل قالباً آخر افتراضياً أولاً."})
        record_event(AuditLog.Action.DELETE, actor=actor, target=row, request=request, changes={"event": "print_layout_deleted", "name": row.name})
        row.delete()
