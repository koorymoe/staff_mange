from pathlib import Path

from django.core.exceptions import ValidationError

PDF_MAGIC = b"%PDF-"
IMAGE_EXTENSIONS = {"jpg", "jpeg", "png"}
ALLOWED_IMAGE_FORMATS = {"JPEG", "PNG"}


def extension_of(file):
    return Path(file.name).suffix.lower().lstrip(".")


def validate_real_file(file):
    ext = extension_of(file)

    if ext == "pdf":
        file.seek(0)
        header = file.read(len(PDF_MAGIC))
        file.seek(0)
        if header != PDF_MAGIC:
            raise ValidationError("Upload a valid PDF file. The file you uploaded was not a real PDF.")
        return

    if ext in IMAGE_EXTENSIONS:
        from PIL import Image, UnidentifiedImageError

        file.seek(0)
        try:
            image = Image.open(file)
            image.verify()
            detected_format = image.format
        except (UnidentifiedImageError, OSError, ValueError) as exc:
            raise ValidationError("Upload a valid image. The file you uploaded was not a valid image.") from exc
        finally:
            file.seek(0)
        if detected_format not in ALLOWED_IMAGE_FORMATS:
            raise ValidationError(
                f"Unsupported image format: {detected_format}. Allowed: {', '.join(sorted(ALLOWED_IMAGE_FORMATS))}."
            )
        return

    raise ValidationError("Unsupported file type. Only JPG, PNG, and PDF are allowed.")
