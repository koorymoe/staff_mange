from django.conf import settings
from django.contrib.contenttypes.fields import GenericForeignKey
from django.contrib.contenttypes.models import ContentType
from django.db import models

from core.models import TimeStampedModel

IMMUTABLE_MESSAGE = "سجلات التدقيق لا تُعدَّل ولا تُحذف."
SYSTEM_KEY = "_system"


class AuditLogImmutable(ValueError):
    pass


class AuditLogQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise AuditLogImmutable(IMMUTABLE_MESSAGE)

    def bulk_update(self, *args, **kwargs):
        raise AuditLogImmutable(IMMUTABLE_MESSAGE)

    def delete(self):
        raise AuditLogImmutable(IMMUTABLE_MESSAGE)


class AuditLog(TimeStampedModel):

    class Action(models.TextChoices):
        CREATE = "CREATE", "إنشاء"
        READ = "READ", "قراءة"
        UPDATE = "UPDATE", "تعديل"
        SOFT_DELETE = "SOFT_DELETE", "تعطيل"
        DELETE = "DELETE", "حذف"
        RESTORE = "RESTORE", "استعادة"
        LOGIN = "LOGIN", "تسجيل دخول"
        LOGOUT = "LOGOUT", "تسجيل خروج"
        DELIVERY_SENT = "DELIVERY_SENT", "إرسال إشعار"
        DELIVERY_FAILED = "DELIVERY_FAILED", "فشل إرسال إشعار"
        DELIVERY_DELIVERED = "DELIVERY_DELIVERED", "وصول إشعار"
        DELIVERY_ACKNOWLEDGED = "DELIVERY_ACKNOWLEDGED", "إقرار بإشعار"
        DELIVERY_READ = "DELIVERY_READ", "قراءة إشعار"
        DELIVERY_INITIALIZED = "DELIVERY_INITIALIZED", "تهيئة إرسال إشعار"
        TEMPLATE_ACTIVATE = "TEMPLATE_ACTIVATE", "تفعيل قالب"
        TEMPLATE_DEACTIVATE = "TEMPLATE_DEACTIVATE", "تعطيل قالب"
        AUTHZ_DECISION = "AUTHZ_DECISION", "قرار صلاحية"

    actor = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.SET_NULL,
        null=True,
        blank=True,
        related_name="audit_logs",
        verbose_name="المنفّذ",
    )
    action = models.CharField("الإجراء", max_length=32, choices=Action.choices)
    target_content_type = models.ForeignKey(
        ContentType, on_delete=models.SET_NULL, null=True, blank=True, verbose_name="نوع الهدف"
    )
    target_object_id = models.PositiveBigIntegerField("معرّف الهدف", null=True, blank=True)
    target = GenericForeignKey("target_content_type", "target_object_id")

    ip_address = models.GenericIPAddressField("عنوان IP", null=True, blank=True)
    device_type = models.CharField("نوع الجهاز", max_length=32, blank=True)
    device_name = models.CharField("نظام التشغيل", max_length=64, blank=True)
    browser = models.CharField("المتصفح", max_length=64, blank=True)
    user_agent = models.TextField("User-Agent", blank=True)
    changes = models.JSONField("التغييرات", null=True, blank=True)

    objects = AuditLogQuerySet.as_manager()

    class Meta:
        verbose_name = "سجل تدقيق"
        verbose_name_plural = "سجلات التدقيق"
        ordering = ["-created_at"]
        indexes = [
            models.Index(fields=["target_content_type", "target_object_id"]),
            models.Index(fields=["-created_at"], name="audit_log_created_idx"),
        ]

    def __str__(self):
        return f"{self.actor} {self.action} {self.target_label()} @ {self.created_at}"

    def system_operation(self):
        system = self.changes.get(SYSTEM_KEY) if isinstance(self.changes, dict) else None
        return system.get("operation") if isinstance(system, dict) else None

    def actor_label(self):
        if self.actor_id is not None:
            # الاسم الكامل من ملف الشخص؛ وإن لم يوجد ملف أو اسم، نرجع لاسم المستخدم (رقم وظيفي غالباً)
            profile = getattr(self.actor, "profile", None)
            return (profile.name if profile is not None else "") or str(self.actor)
        operation = self.system_operation()
        return f"النظام: {operation}" if operation else "—"

    def target_label(self):
        if self.target_content_type_id is None or self.target_object_id is None:
            return "—"
        content_type = ContentType.objects.get_for_id(self.target_content_type_id)
        model = content_type.model_class()
        if model is None:
            return f"{content_type.app_label}.{content_type.model} #{self.target_object_id}"
        target = model._base_manager.filter(pk=self.target_object_id).first()
        if target is None:
            return f"{model._meta.verbose_name} #{self.target_object_id} (محذوف)"
        return str(target)

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise AuditLogImmutable(IMMUTABLE_MESSAGE)
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise AuditLogImmutable(IMMUTABLE_MESSAGE)
