from django.db import models

from core.models import TimeStampedModel


class UserTypeAssignment(TimeStampedModel):
    user = models.ForeignKey(
        "accounts.User",
        on_delete=models.CASCADE,
        related_name="user_type_assignments",
        verbose_name="الحساب",
    )
    user_type = models.ForeignKey(
        "accounts.UserType",
        on_delete=models.PROTECT,
        related_name="assignments",
        verbose_name="نوع المستخدم",
    )

    class Meta:
        verbose_name = "إسناد نوع مستخدم"
        verbose_name_plural = "إسنادات أنواع المستخدمين"
        constraints = [
            models.UniqueConstraint(fields=["user", "user_type"], name="unique_user_type_per_account"),
        ]

    def __str__(self):
        return f"{self.user} — {self.user_type}"
