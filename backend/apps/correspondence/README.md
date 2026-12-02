# تطبيق Correspondence

## المسؤولية
المخاطبات بين المناصب (`Correspondence`، `CorrespondenceType`) ومسارها غير القابل للتعديل (`CorrespondenceRouteStep`). التوجيه الهرمي في `routing.py`، منفصل عن Workflow.

## الخدمات
`inbox`، `send_correspondence`، `forward_correspondence`، `return_correspondence`، `close_correspondence`. كل إجراء يقفل المخاطبة، ويقرره المحرك على المنصب، ويشترط أن يشغل المستخدم المنصب الآن (`NOT_POSITION_HOLDER`).

## API (`/api/correspondence/`، JWT، غير مقسّم)
| المسار | الملاحظات |
| --- | --- |
| `GET letters/`، `GET letters/{id}/` | صندوق الوارد فقط؛ غير ذلك 404 |
| `POST letters/` | `sender_position`، `target_position`، `correspondence_type`، `subject`، `body` |
| `POST letters/{id}/forward/`، `return/`، `close/` | `note` (مطلوبة للإرجاع) |
| `GET types/` | الأنواع النشطة |

PATCH وPUT وDELETE تعيد 405، وأخطاء القواعد تعيد 400 مع `code`.

## الصلاحيات
`correspondence.view_correspondence`، `add_correspondence`، `forward_correspondence`، `return_correspondence`، `close_correspondence`.

## سلامة السجل
الترحيل `0002_history_integrity` يضيف triggers تمنع حذف المخاطبات، وتعديل حقولها الثابتة أو المخاطبة المغلقة، وتعديل خطوات المسار أو حذفها.

## الاعتماديات
`organisation` (`effective_assignments`، `seat_holders`)، `authorization`، `audit`، `workflow` (`workflow_subject.py`).

## الحالة
الترحيلان `0001` و`0002` منشآن وغير مطبقين، والأكواد تحتاج `sync_catalog` ومنح PositionRole. لا واجهة أمامية بعد.

## الاختبارات
`docker compose exec backend python manage.py test apps.correspondence`
