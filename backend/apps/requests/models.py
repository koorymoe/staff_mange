from django.db import models
from django.db.models import F, Q
from django.utils.translation import get_language

from core.models import TimeStampedModel


class RequestType(TimeStampedModel):
    """نوع الطلب ومساره. workflow_code هو المكان الوحيد الذي يربط النوع بتعريف مسار في workflow."""

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=150)
    name_ar = models.CharField(max_length=150, null=True, blank=True)
    workflow_code = models.SlugField(
        max_length=50, help_text="The code of the workflow definition a request of this type goes through (its ACTIVE version).",
    )
    is_active = models.BooleanField(default=True)
    # جمهور النوع، يضبطه المدير. الفارغ = بلا قيد (السلوك السابق).
    allowed_user_types = models.ManyToManyField(
        "accounts.UserType", blank=True, related_name="+", help_text="Empty: any account type may submit it.",
    )
    allowed_units = models.ManyToManyField(
        "organisation.OrganisationUnit", blank=True, related_name="+", help_text="Empty: any of the requester's units.",
    )
    include_descendants = models.BooleanField(default=False, help_text="The allowed units include the units under them.")
    # طلب تجهيز: يختار المقدّم المواد وكمياتها من كتالوج المخزن بدل كتابتها نصاً.
    asks_for_items = models.BooleanField(default=False, help_text="The requester picks materials and quantities from the stock catalogue.")

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name


class AdministrativeRequest(TimeStampedModel):
    """طلب إداري. حالته وسجله في workflow (WorkflowInstance وWorkflowEvent)، لا هنا: لا حقل حالة ولا سجل أحداث."""

    requester = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="administrative_requests")
    organisation_unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="administrative_requests",
        help_text="Chosen by the requester among the units of their memberships in force.",
    )
    request_type = models.ForeignKey(RequestType, on_delete=models.PROTECT, related_name="requests")
    title = models.CharField(max_length=200)
    body = models.TextField()
    # المواد المطلوبة (لنوع طلب تجهيز): [{"item", "code", "name", "quantity"}] كما كانت عند التقديم.
    items = models.JSONField(default=list, blank=True)
    previous = models.ForeignKey(
        "self", on_delete=models.PROTECT, null=True, blank=True, related_name="follow_ups",
        help_text="An earlier request of the same person this one follows (e.g. after a rejection).",
    )
    is_active = models.BooleanField(default=True, help_text="False: the request no longer goes through a workflow.")

    class Meta:
        ordering = ["-created_at", "-pk"]
        constraints = [
            models.CheckConstraint(condition=~Q(previous=F("id")), name="administrative_request_not_its_own_previous"),
            models.CheckConstraint(condition=~Q(title=""), name="administrative_request_has_title"),
        ]

    def __str__(self):
        return self.title
