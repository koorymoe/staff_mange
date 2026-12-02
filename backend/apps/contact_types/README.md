# تطبيق Contact Types

## المسؤولية
وسائل تواصل الأشخاص (`ContactMethod`) وأنواعها (`ContactMethodType`). المالك هو `Profile`، ولا توجد وسائل تواصل للمؤسسات.

## الخدمات
`visible_contact_methods`، `create_contact_method`، `update_contact_method`، `deactivate_contact_method`، `reactivate_contact_method`. الوسيلة تُعطَّل ولا تُحذف.

## API (`/api/contact-methods/`، JWT، غير مقسّم)
| المسار | الملاحظات |
| --- | --- |
| `GET types/` | الأنواع |
| `GET /`، `GET {id}/` | المرشحات `profile`، `is_active` |
| `POST /` | `profile` اختياري (افتراضياً ملف المستخدم) |
| `PATCH {id}/` | تعديل النوع أو القيمة أو الرقم |
| `DELETE {id}/` | تعطيل |
| `POST {id}/reactivate/` | إعادة تفعيل |

## الصلاحيات
`contact_types.view_contactmethod`، `add_contactmethod`، `change_contactmethod`، `delete_contactmethod`. ملكية الوسيلة لا تمنح شيئاً بذاتها؛ المالك يحتاج منحة SELF.

## الاعتماديات
`accounts` (Profile، PhoneNumber)، `authorization`، `audit`.

## الحالة
الترحيل `0001` منشأ وغير مطبق، والأكواد تحتاج `sync_catalog`. لا واجهة أمامية بعد.

## الاختبارات
`docker compose exec backend python manage.py test apps.contact_types`
