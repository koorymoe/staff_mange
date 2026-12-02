from django.core.exceptions import ValidationError
from django.core.validators import FileExtensionValidator
from django.db import models
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .validators import (
    ALLOWED_DOCUMENT_EXTENSIONS,
    document_file_upload_to,
    validate_document_file_is_real,
    validate_document_file_size,
)


class DocumentType(TimeStampedModel):

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=150)
    name_ar = models.CharField(max_length=150, null=True, blank=True)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name


class Document(TimeStampedModel):
    class VerificationStatus(models.TextChoices):
        PENDING = "PENDING", "Pending"
        VERIFIED = "VERIFIED", "Verified"
        REJECTED = "REJECTED", "Rejected"

    profile = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="documents")
    document_type = models.ForeignKey(DocumentType, on_delete=models.PROTECT, related_name="documents")
    document_number = models.CharField(max_length=100, blank=True)
    file = models.FileField(
        upload_to=document_file_upload_to,
        validators=[
            FileExtensionValidator(allowed_extensions=ALLOWED_DOCUMENT_EXTENSIONS),
            validate_document_file_size,
            validate_document_file_is_real,
        ],
    )
    issue_date = models.DateField(null=True, blank=True)
    expiry_date = models.DateField(null=True, blank=True)
    issuing_authority = models.CharField(max_length=255, blank=True)
    verification_status = models.CharField(
        max_length=16, choices=VerificationStatus.choices, default=VerificationStatus.PENDING
    )
    verified_by = models.ForeignKey(
        "accounts.User", null=True, blank=True, on_delete=models.SET_NULL, related_name="verified_documents"
    )
    verified_at = models.DateTimeField(null=True, blank=True)
    verification_note = models.CharField(max_length=500, blank=True, help_text="Free-text note, e.g. a rejection reason.")
    is_active = models.BooleanField(default=True, help_text="False = archived. Archiving, not deletion, retires a Document.")

    class Meta:
        ordering = ["-created_at"]
        indexes = [
            models.Index(fields=["verification_status"]),
            models.Index(fields=["is_active"]),
        ]

    def __str__(self):
        return f"{self.profile} - {self.document_type} ({self.verification_status})"

    def clean(self):
        super().clean()
        if self.issue_date and self.expiry_date and self.expiry_date < self.issue_date:
            raise ValidationError({"expiry_date": _("Expiry date cannot be before issue date.")})
        if self.verification_status == self.VerificationStatus.PENDING and (self.verified_by_id or self.verified_at):
            raise ValidationError(_("A PENDING document cannot have verified_by/verified_at set."))
        if self.verification_status != self.VerificationStatus.PENDING and not self.verified_at:
            raise ValidationError(
                _("VERIFIED/REJECTED documents must go through verify_document()/reject_document().")
            )
