# تطبيق Geo

## المسؤولية
البيانات الجغرافية المرجعية: `Continent`، `Country`، `AdministrativeDivisionType`، `CountryAdministrativeLevel`، `AdministrativeDivision`، `Locality`.

## API (`/api/geo/`، JWT، قراءة فقط)
| المسار | المرشحات |
| --- | --- |
| `continents/` | — |
| `countries/` | `continent` |
| `division-types/` | — |
| `administrative-divisions/` | `country` (المستوى الأعلى)، `parent` |
| `localities/` | `administrative_division` |

قيمة مرشح غير رقمية تعيد 400.

## أوامر الإدارة
`python manage.py import_geo_dataset iraq`: يستورد `apps/geo/data/iraq/`، وإعادة تشغيله آمنة.

## الاعتماديات
لا يعتمد على تطبيقات المجال.

## الاختبارات
`docker compose exec backend python manage.py test apps.geo`
