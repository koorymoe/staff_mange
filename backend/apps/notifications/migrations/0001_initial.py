import django.core.validators
import django.db.models.deletion
import django.utils.timezone
from django.conf import settings
from django.db import migrations, models

import apps.document.validators
import apps.notifications.models


class Migration(migrations.Migration):

    initial = True

    dependencies = [
        ("accounts", "0010_phone_login_code"),
        ("organisation", "0002_position_allows_multiple_holders_positionassignment"),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.CreateModel(
            name="Notification",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("title", models.CharField(max_length=200, verbose_name="العنوان")),
                ("body", models.TextField(verbose_name="النص")),
                ("priority", models.CharField(choices=[("NORMAL", "عادي"), ("IMPORTANT", "مهم"), ("URGENT", "عاجل")], default="NORMAL", max_length=16, verbose_name="الأولوية")),
                ("category", models.CharField(choices=[("ANNOUNCEMENT", "تبليغ"), ("CIRCULAR", "تعميم إداري"), ("MEETING", "اجتماع"), ("REMINDER", "تذكير")], default="ANNOUNCEMENT", max_length=16, verbose_name="النوع")),
                ("sender_title", models.CharField(blank=True, max_length=255, verbose_name="صفة المرسل")),
                ("requires_acknowledgement", models.BooleanField(default=False, verbose_name="يتطلب إقراراً بالاستلام")),
                ("send_email", models.BooleanField(default=False, verbose_name="إرسال بالبريد الإلكتروني")),
                ("publish_at", models.DateTimeField(default=django.utils.timezone.now, verbose_name="وقت النشر")),
                ("expires_at", models.DateTimeField(blank=True, null=True, verbose_name="ينتهي في")),
                ("withdrawn_at", models.DateTimeField(blank=True, null=True, verbose_name="سُحب في")),
                ("sender", models.ForeignKey(on_delete=django.db.models.deletion.PROTECT, related_name="sent_notifications", to=settings.AUTH_USER_MODEL, verbose_name="المرسل")),
                ("withdrawn_by", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="withdrawn_notifications", to=settings.AUTH_USER_MODEL, verbose_name="سحبه")),
            ],
            options={
                "verbose_name": "تبليغ",
                "verbose_name_plural": "التبليغات",
                "ordering": ["-publish_at", "-pk"],
                "indexes": [
                    models.Index(fields=["publish_at"], name="notificatio_publish_6a1f0c_idx"),
                    models.Index(fields=["sender", "-publish_at"], name="notificatio_sender__b7d2e1_idx"),
                ],
                "constraints": [
                    models.CheckConstraint(condition=models.Q(("expires_at__isnull", True), ("expires_at__gt", models.F("publish_at")), _connector="OR"), name="notification_expires_after_publish"),
                    models.CheckConstraint(condition=models.Q(models.Q(("withdrawn_at__isnull", True), ("withdrawn_by__isnull", True)), models.Q(("withdrawn_at__isnull", False), ("withdrawn_by__isnull", False)), _connector="OR"), name="notification_withdrawal_consistent"),
                ],
            },
        ),
        migrations.CreateModel(
            name="NotificationAudience",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("kind", models.CharField(choices=[("ALL", "الجميع"), ("UNIT", "وحدة تنظيمية"), ("POSITION", "منصب"), ("USER_TYPE", "نوع مستخدم"), ("USER", "شخص محدد")], max_length=16, verbose_name="النوع")),
                ("include_descendants", models.BooleanField(default=True, verbose_name="تشمل الوحدات التابعة")),
                ("notification", models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name="audiences", to="notifications.notification")),
                ("position", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+", to="organisation.position")),
                ("unit", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+", to="organisation.organisationunit")),
                ("user", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+", to=settings.AUTH_USER_MODEL)),
                ("user_type", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+", to="accounts.usertype")),
            ],
            options={
                "verbose_name": "جمهور تبليغ",
                "verbose_name_plural": "جمهور التبليغات",
                "constraints": [
                    models.CheckConstraint(
                        condition=models.Q(
                            models.Q(("kind", "ALL"), ("position__isnull", True), ("unit__isnull", True), ("user__isnull", True), ("user_type__isnull", True)),
                            models.Q(("kind", "UNIT"), ("position__isnull", True), ("unit__isnull", False), ("user__isnull", True), ("user_type__isnull", True)),
                            models.Q(("kind", "POSITION"), ("position__isnull", False), ("unit__isnull", True), ("user__isnull", True), ("user_type__isnull", True)),
                            models.Q(("kind", "USER_TYPE"), ("position__isnull", True), ("unit__isnull", True), ("user__isnull", True), ("user_type__isnull", False)),
                            models.Q(("kind", "USER"), ("position__isnull", True), ("unit__isnull", True), ("user__isnull", False), ("user_type__isnull", True)),
                            _connector="OR",
                        ),
                        name="notification_audience_matches_kind",
                    ),
                ],
            },
        ),
        migrations.CreateModel(
            name="NotificationDelivery",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("read_at", models.DateTimeField(blank=True, null=True, verbose_name="قُرئ في")),
                ("acknowledged_at", models.DateTimeField(blank=True, null=True, verbose_name="أُقرّ في")),
                ("email", models.EmailField(blank=True, max_length=254, verbose_name="البريد وقت الإرسال")),
                ("email_status", models.CharField(choices=[("NONE", "بدون بريد"), ("PENDING", "بالانتظار"), ("SENT", "أُرسل"), ("FAILED", "فشل"), ("NOT_AVAILABLE", "لا يوجد بريد")], default="NONE", max_length=16, verbose_name="حالة البريد")),
                ("email_sent_at", models.DateTimeField(blank=True, null=True)),
                ("email_attempts", models.PositiveSmallIntegerField(default=0)),
                ("email_error", models.CharField(blank=True, max_length=255)),
                ("notification", models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name="deliveries", to="notifications.notification")),
                ("recipient", models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name="notification_deliveries", to=settings.AUTH_USER_MODEL)),
            ],
            options={
                "verbose_name": "استلام تبليغ",
                "verbose_name_plural": "استلام التبليغات",
                "indexes": [
                    models.Index(fields=["recipient", "read_at"], name="notificatio_recipie_4c9e2a_idx"),
                    models.Index(fields=["email_status"], name="notificatio_email_s_8f3b5d_idx"),
                ],
                "constraints": [models.UniqueConstraint(fields=("notification", "recipient"), name="unique_notification_recipient")],
            },
        ),
        migrations.CreateModel(
            name="NotificationAttachment",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("file", models.FileField(upload_to=apps.notifications.models.attachment_upload_to, validators=[django.core.validators.FileExtensionValidator(allowed_extensions=["pdf", "jpg", "jpeg", "png"]), apps.notifications.models.validate_attachment_size, apps.document.validators.validate_document_file_is_real])),
                ("name", models.CharField(max_length=255, verbose_name="اسم الملف")),
                ("size", models.PositiveIntegerField(verbose_name="الحجم")),
                ("notification", models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name="attachments", to="notifications.notification")),
            ],
            options={"verbose_name": "مرفق تبليغ", "verbose_name_plural": "مرفقات التبليغات", "ordering": ["pk"]},
        ),
    ]
