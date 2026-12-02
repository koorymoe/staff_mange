# تطبيق Institution

## المسؤولية
المؤسسات (`Institution`، `InstitutionAlias`) وأنواعها، ومناصب القيادة وتاريخها (`InstitutionLeadershipPosition`، `InstitutionLeadership`).

## الخدمات
`create_institution`، `update_institution`، `appoint_institution_leader`، `end_institution_leadership`.

## API (`/api/institutions/`، JWT، قراءة فقط)
| المسار | الملاحظات |
| --- | --- |
| `types/`، `leadership-positions/` | القوائم المرجعية |
| `/`، `{id}/` | القائمة مقسّمة صفحات |
| `{id}/current-leadership/`، `{id}/leadership-history/` | غير مقسّمة |

الكتابة من لوحة Django Admin عبر الخدمات.

## الاعتماديات
`geo`، `audit`.

## الاختبارات
`docker compose exec backend python manage.py test apps.institution`
