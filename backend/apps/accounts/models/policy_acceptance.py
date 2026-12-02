from django.conf import settings
from django.db import models


class PolicyAcceptance(models.Model):
    user = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        related_name="policy_acceptances",
        verbose_name="الحساب",
    )
    policy = models.ForeignKey(
        "accounts.Policy",
        on_delete=models.PROTECT,
        related_name="acceptances",
        verbose_name="السياسة",
    )
    policy_version = models.PositiveIntegerField("إصدار السياسة")
    accepted_at = models.DateTimeField("تاريخ الموافقة", auto_now_add=True)

    class Meta:
        verbose_name = "موافقة على سياسة"
        verbose_name_plural = "الموافقات على السياسات"
        ordering = ["-accepted_at"]
        constraints = [
            models.UniqueConstraint(fields=["user", "policy"], name="unique_policy_acceptance"),
        ]

    def __str__(self):
        return f"{self.user} - {self.policy.code} v{self.policy_version}"
