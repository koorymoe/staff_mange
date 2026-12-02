from django.contrib.auth.models import AbstractBaseUser, PermissionsMixin, UserManager
from django.contrib.auth.validators import UnicodeUsernameValidator
from django.db import models, transaction
from django.db.models.functions import Lower
from django.utils import timezone

from core.models import TimeStampedModel

from apps.profile.models import Profile

DELETION_MESSAGE = "Accounts cannot be deleted; deactivate them instead."


class AccountDeletionError(Exception):
    pass


# --- الاستثناء الوحيد: أمر purge_test_accounts يحذف حسابات تجربة معطّلة بعد فحصها، داخل هذا السياق فقط ---
import contextlib  # noqa: E402
import contextvars  # noqa: E402

_PURGE = contextvars.ContextVar("account_purge", default=frozenset())


@contextlib.contextmanager
def allow_test_account_purge(user_ids):
    """يسمح بحذف هذه الحسابات بعينها فقط (معطّلة، غير مديرة) طوال الكتلة، ثم يعود المنع."""
    token = _PURGE.set(frozenset(user_ids))
    try:
        yield
    finally:
        _PURGE.reset(token)


class AccountQuerySet(models.QuerySet):
    def delete(self):
        raise AccountDeletionError(DELETION_MESSAGE)


class AccountManager(UserManager.from_queryset(AccountQuerySet)):
    pass


class User(AbstractBaseUser, PermissionsMixin, TimeStampedModel):
    username = models.CharField(
        "اسم المستخدم",
        max_length=150,
        unique=True,
        validators=[UnicodeUsernameValidator()],
        error_messages={"unique": "يوجد حساب بهذا الاسم."},
    )
    email = models.EmailField("البريد الإلكتروني", blank=True)
    email_verified = models.BooleanField("البريد موثّق", default=False, editable=False)
    user_types = models.ManyToManyField(
        "accounts.UserType",
        through="accounts.UserTypeAssignment",
        blank=True,
        related_name="users",
        verbose_name="أنواع المستخدم",
    )
    student_number = models.CharField("الرقم الجامعي", max_length=32, blank=True)
    employee_number = models.CharField("الرقم الوظيفي", max_length=32, blank=True)
    is_active = models.BooleanField("نشط", default=True)
    # كلمة مرور أعطاها المدير: لا يصل صاحبها لأي خدمة حتى يغيّرها بنفسه (البوابة في authentication.py)
    must_change_password = models.BooleanField("يجب تغيير كلمة المرور", default=False)
    is_staff = models.BooleanField("صلاحية لوحة الإدارة", default=False)
    date_joined = models.DateTimeField("تاريخ الانضمام", default=timezone.now)

    objects = AccountManager()

    USERNAME_FIELD = "username"
    EMAIL_FIELD = "email"
    REQUIRED_FIELDS = ["email"]

    LOGIN_IDENTIFIER_FIELDS = {
        "student": "student_number",
        "employee": "employee_number",
        "teaching_staff": "employee_number",  # التدريسي موظف في الكلية: رقمه الوظيفي
    }

    class Meta:
        db_table = "accounts_user"
        verbose_name = "حساب"
        verbose_name_plural = "الحسابات"
        constraints = [
            models.UniqueConstraint(Lower("username"), name="unique_username_ci"),
            models.UniqueConstraint(Lower("email"), condition=~models.Q(email=""), name="unique_email_ci"),
            models.UniqueConstraint(
                Lower("student_number"), condition=~models.Q(student_number=""), name="unique_student_number_ci"
            ),
            models.UniqueConstraint(
                Lower("employee_number"), condition=~models.Q(employee_number=""), name="unique_employee_number_ci"
            ),
        ]

    def __str__(self):
        return self.username

    def clean(self):
        super().clean()
        self.email = self.__class__.objects.normalize_email(self.email)
        for field in self.LOGIN_IDENTIFIER_FIELDS.values():
            setattr(self, field, getattr(self, field).strip())

    @classmethod
    def from_db(cls, db, field_names, values):
        user = super().from_db(db, field_names, values)
        user._saved_email = user.__dict__.get("email")
        return user

    def save(self, *args, **kwargs):
        creating = self._state.adding
        # set_password يضع _password؛ وAbstractBaseUser.save يصفّره بعد الحفظ، لذا نقرؤه هنا
        password_changed = not creating and getattr(self, "_password", None) is not None
        saved_email = getattr(self, "_saved_email", None)
        if saved_email is not None and saved_email.lower() != self.email.lower():
            self.email_verified = False
            if kwargs.get("update_fields") is not None:
                kwargs["update_fields"] = {*kwargs["update_fields"], "email_verified"}
        with transaction.atomic():
            super().save(*args, **kwargs)
            if creating:
                Profile.objects.get_or_create(user=self)
            if password_changed:
                from ..tokens import revoke_all_refresh_tokens

                revoke_all_refresh_tokens(self)
        self._saved_email = self.email

    def delete(self, *args, **kwargs):
        if self.pk in _PURGE.get() and not self.is_active and not self.is_superuser and not self.is_staff:
            return super().delete(*args, **kwargs)
        raise AccountDeletionError(DELETION_MESSAGE)
