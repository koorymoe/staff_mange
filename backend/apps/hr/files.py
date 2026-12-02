from django.core.exceptions import ValidationError

MAX_BYTES = 10 * 1024 * 1024

# --- أنواع الملفات المقبولة تُعرف من بدايتها لا من امتدادها فقط ---
SIGNATURES = {
    ".pdf": ("application/pdf", (b"%PDF-",)),
    ".jpg": ("image/jpeg", (b"\xff\xd8\xff",)),
    ".jpeg": ("image/jpeg", (b"\xff\xd8\xff",)),
    ".png": ("image/png", (b"\x89PNG\r\n\x1a\n",)),
}


def inspect(upload):
    from pathlib import Path
    suffix = Path(upload.name or "").suffix.lower()
    if suffix not in SIGNATURES:
        raise ValidationError({"file": "المقبول: PDF أو JPG أو PNG فقط."})
    if not upload.size:
        raise ValidationError({"file": "الملف فارغ."})
    if upload.size > MAX_BYTES:
        raise ValidationError({"file": "أقصى حجم للملف 10 ميغابايت."})
    content_type, heads = SIGNATURES[suffix]
    upload.seek(0)
    head = upload.read(16)
    upload.seek(0)
    if not any(head.startswith(sign) for sign in heads):
        raise ValidationError({"file": "محتوى الملف لا يطابق نوعه."})
    return content_type
