from django.db import models

from core.models import TimeStampedModel

from .choices import DocumentType


class DocumentSequence(TimeStampedModel):
    doc_type = models.CharField("نوع المستند", max_length=20, choices=DocumentType.choices)
    year = models.PositiveSmallIntegerField("السنة")
    last_number = models.PositiveIntegerField("آخر رقم", default=0)

    class Meta:
        verbose_name = "تسلسل ترقيم"
        verbose_name_plural = "تسلسلات الترقيم"
        constraints = [
            models.UniqueConstraint(fields=["doc_type", "year"], name="unique_sequence_per_type_year"),
        ]

    def __str__(self):
        return f"{self.get_doc_type_display()} {self.year}: {self.last_number}"
