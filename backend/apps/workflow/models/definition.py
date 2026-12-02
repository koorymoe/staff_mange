from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from ..subjects import KEY_PATTERN, check_registered
from .choices import DefinitionStatus, WithdrawPolicy


def require_draft(definition_id):
    status = WorkflowDefinition.objects.filter(pk=definition_id).values_list("status", flat=True).first()
    if status is not None and status != DefinitionStatus.DRAFT:
        raise ValidationError(_("This workflow definition is %(status)s and can no longer be modified.")
                              % {"status": DefinitionStatus(status).label})


class WorkflowDefinition(TimeStampedModel):

    code = models.SlugField(max_length=50)
    name_en = models.CharField(max_length=255)
    name_ar = models.CharField(max_length=255, null=True, blank=True)
    subject_type = models.CharField(max_length=100)
    version = models.PositiveIntegerField()
    status = models.CharField(
        max_length=16, choices=DefinitionStatus.choices, default=DefinitionStatus.DRAFT, editable=False
    )
    activated_at = models.DateTimeField(null=True, blank=True, editable=False)
    predecessor = models.ForeignKey(
        "self", on_delete=models.PROTECT, null=True, blank=True, related_name="successors",
        help_text="The earlier version of the same workflow this one replaces.",
    )

    # خيارات يضبطها المدير لكل مسار؛ الافتراضي هو السلوك السابق نفسه.
    withdraw_policy = models.CharField(max_length=16, choices=WithdrawPolicy.choices, default=WithdrawPolicy.BEFORE_WORK)
    past_handlers_see = models.BooleanField(
        default=False, help_text="Whoever took an action on a run keeps seeing it after it leaves them.",
    )

    class Meta:
        ordering = ["code", "subject_type", "-version"]
        constraints = [
            models.UniqueConstraint(
                fields=["code", "subject_type", "version"], name="unique_workflow_definition_version"
            ),
            models.UniqueConstraint(
                fields=["code", "subject_type"], condition=Q(status=DefinitionStatus.ACTIVE),
                name="unique_active_workflow_definition",
            ),
            models.CheckConstraint(condition=Q(version__gte=1), name="workflow_definition_version_positive"),
            models.CheckConstraint(
                condition=Q(status__in=DefinitionStatus.values), name="workflow_definition_status_valid"
            ),
            models.CheckConstraint(
                condition=Q(subject_type__regex=KEY_PATTERN), name="workflow_definition_subject_type_shape"
            ),
            models.CheckConstraint(
                condition=Q(status=DefinitionStatus.DRAFT, activated_at__isnull=True)
                | (~Q(status=DefinitionStatus.DRAFT) & Q(activated_at__isnull=False)),
                name="workflow_definition_activated_at_matches_status",
            ),
            models.CheckConstraint(
                condition=~Q(predecessor_id=F("id")), name="workflow_definition_predecessor_not_self"
            ),
            models.UniqueConstraint(fields=["id", "code", "subject_type"], name="unique_workflow_definition_identity"),
            models.CheckConstraint(
                condition=Q(withdraw_policy__in=WithdrawPolicy.values), name="workflow_definition_withdraw_policy_valid"
            ),
        ]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def _subject_type_written(self):
        if self.pk is None or self._state.adding:
            return True
        stored = WorkflowDefinition.objects.filter(pk=self.pk).values_list("subject_type", flat=True).first()
        return stored != self.subject_type

    def save(self, *args, **kwargs):
        if self._subject_type_written():
            check_registered(self.subject_type)
        super().save(*args, **kwargs)

    @property
    def is_draft(self):
        return self.status == DefinitionStatus.DRAFT

    def __str__(self):
        return f"{self.name} (v{self.version})"

    def clean(self):
        super().clean()
        if self.pk is not None:
            require_draft(self.pk)
        if self._subject_type_written():
            check_registered(self.subject_type)
        predecessor = self.predecessor
        if predecessor is None:
            return
        if self.pk is not None and predecessor.pk == self.pk:
            raise ValidationError({"predecessor": _("A version cannot replace itself.")})
        if (predecessor.code, predecessor.subject_type) != (self.code, self.subject_type):
            raise ValidationError({"predecessor": _("The predecessor is an earlier version of the same workflow.")})
        if self.version is not None and predecessor.version >= self.version:
            raise ValidationError({"predecessor": _("The predecessor has a lower version number.")})
        if predecessor.is_draft:
            raise ValidationError({"predecessor": _("A draft cannot be a predecessor: only a published version can.")})
