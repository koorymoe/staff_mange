# تطبيق Audit

## المسؤولية
سجل تدقيق غير قابل للتعديل (`AuditLog`): الأحداث، وقرارات الرفض من محرك Authorization (`AUTHZ_DECISION`)، وتسجيل الدخول والخروج.

## الخدمات
- `record_event`: نقطة الكتابة في السجل.
- `sanitize_changes`: يحذف القيم الحساسة قبل الحفظ.
- `signals.py`: يسجل الدخول والخروج، ويُحمَّل في `AuditConfig.ready`.

## API
لا يوجد. العرض من لوحة Django Admin، للقراءة فقط.

## الاعتماديات
تستخدمه معظم التطبيقات، ولا يعتمد على تطبيقات المجال.

## الاختبارات
`docker compose exec backend python manage.py test apps.audit`
