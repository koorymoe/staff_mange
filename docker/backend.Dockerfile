FROM python:3.13-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1

WORKDIR /app

# OCR للأرشيف: Tesseract مع العربية، وpoppler لتحويل صفحات PDF الممسوحة إلى صور.
RUN apt-get update     && apt-get install -y --no-install-recommends tesseract-ocr tesseract-ocr-ara poppler-utils     && rm -rf /var/lib/apt/lists/*

COPY requirements.txt .
RUN pip install -r requirements.txt

EXPOSE 8000

# Migrations are applied by hand, never on start: python manage.py migrate
CMD ["python", "manage.py", "runserver", "0.0.0.0:8000"]
