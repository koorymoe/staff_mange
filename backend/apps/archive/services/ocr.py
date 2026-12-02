"""التعرّف الضوئي على النص العربي للصور وملفات PDF الممسوحة.

يعمل فقط إن كان Tesseract مع اللغة العربية وpytesseract (وpdf2image للـPDF) مثبتة في الصورة؛ وإلا يعيد "" بهدوء،
فيبقى البحث على طبقة نص PDF والبيانات. لا شيء هنا يمنع حفظ مرفق.
"""

import logging

logger = logging.getLogger(__name__)
LANGUAGES = "ara+eng"
MAX_PAGES = 20


def available():
    try:
        import pytesseract

        return "ara" in pytesseract.get_languages(config="")
    except Exception:  # noqa: BLE001
        return False


def read(upload, kind):
    if not available():
        return ""
    import pytesseract
    from PIL import Image

    try:
        if kind == "application/pdf":
            from pdf2image import convert_from_bytes

            images = convert_from_bytes(upload.read(), dpi=200, first_page=1, last_page=MAX_PAGES)
        else:
            images = [Image.open(upload)]
        return "\n".join(pytesseract.image_to_string(image, lang=LANGUAGES) for image in images).strip()
    except Exception as error:  # noqa: BLE001
        logger.info("Archive OCR failed: %s", type(error).__name__)
        return ""
