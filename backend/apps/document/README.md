# تطبيق Document

## المسؤولية
مستندات الأشخاص (`Document`) وأنواعها (`DocumentType`)، مع التحقق والرفض والأرشفة.

## الخدمات
`visible_documents`، `create_document`، `update_document`، `open_file`، `verify_document`، `reject_document`، `archive_document`، `restore_document`، `delete_document`. كل قرار يمر عبر `engine.authorize`، والرفض يُسجَّل في Audit.

## API (`/api/documents/`، JWT)
| المسار | الملاحظات |
| --- | --- |
| `GET types/` | الأنواع |
| `GET /`، `GET {id}/` | ما يسمح به المحرك؛ المرشحات `mine`، `is_active`، `verification_status`؛ القائمة مقسّمة صفحات |
| `POST /` | `multipart/form-data`؛ المالك هو المستخدم دائماً |
| `GET {id}/file/` | تنزيل الملف بعد قرار الصلاحية |
| `POST {id}/verify/`، `reject/`، `archive/`، `restore/` | الإجراءات |

الملفات المقبولة: `jpg`، `jpeg`، `png`، `pdf`، بحد أقصى 20MB (`validators.py`). لا يُخدم `MEDIA_URL` مباشرة.

## الصلاحيات
`codes.py`: `document.view_document`، `add_document`، `change_document`، `verify_document`، `reject_document`، `archive_document`، `restore_document`. يُسجَّل المستند لدى المحرك بمالكه فقط (`resources.py`)، فتصل إليه منح SELF أو GLOBAL.

## الاعتماديات
`accounts` (Profile)، `authorization`، `audit`، `workflow` (`workflow_subject.py`).

## الاختبارات
`docker compose exec backend python manage.py test apps.document`
