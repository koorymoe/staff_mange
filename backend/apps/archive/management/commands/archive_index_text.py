from django.core.management.base import BaseCommand
from django.db.models import Q

from apps.archive.models import ArchiveFile, ArchiveLetter
from apps.archive.services import ocr, search


class Command(BaseCommand):
    help = ("فهرسة نص المرفقات للبحث: طبقة نص PDF، وOCR للصور والممسوح إن كان مثبتاً، ثم تحديث نص البحث للكتب. "
            "يعالج ما لم يُفهرس بعد. بعد تثبيت OCR تُعاد تلقائياً المرفقات التي لم يُعثر فيها على نص. "
            "--all يعيد بناء نص البحث لكل الكتب.")

    def add_arguments(self, parser):
        parser.add_argument("--limit", type=int, default=200)
        parser.add_argument("--all", action="store_true")

    def handle(self, *args, limit, all, **options):
        use_ocr = ocr.available()
        # بلا OCR: الجديد فقط (وما لا نص فيه يُوسم WAIT). مع OCR: الجديد وكل WAIT.
        wanted = Q(text_source__in=["", "WAIT"]) if use_ocr else Q(text_source="")
        pending = ArchiveFile.objects.filter(wanted, is_current=True).order_by("pk")[:limit]
        touched = set()
        for record in pending:
            try:
                with record.file.open("rb") as handle:
                    text, source = search.extract(handle, record.content_type, ocr=use_ocr)
            except OSError:
                continue
            record.text, record.text_source = text, source if text else ("NONE" if use_ocr else "WAIT")
            record.save(update_fields=["text", "text_source", "updated_at"])
            touched.add(record.letter_id)
        letters = ArchiveLetter.objects.all() if all else ArchiveLetter.objects.filter(pk__in=touched)
        count = 0
        for letter in letters.select_related("party").iterator():
            search.refresh(letter)
            count += 1
        self.stdout.write(f"archive index: files {len(pending)}, letters {count}, ocr={'on' if use_ocr else 'off'}")
