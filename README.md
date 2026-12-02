# كلية الأسباط الجامعة — النظام الجامعي

| الجزء | التقنيات |
| --- | --- |
| `backend/` | Python 3.13 · Django 5.2 · Django REST Framework · JWT (SimpleJWT) · OpenAPI (drf-spectacular) |
| `frontend/` | Node 24 · Next.js 16 · React 19 · TypeScript · CSS Modules · RTL / عربي |
| `docker/` | Dockerfiles بيئة التطوير، وسكربت النسخ الاحتياطي |
| `scanner-service/` | خدمة المسح الضوئي المحلية على Windows أو لينكس (Python، مستقلة عن الخادم) |
| قاعدة البيانات | PostgreSQL 17 |

### بنية الـBackend

| المجلد | المحتوى |
| --- | --- |
| `config/` | إعداد المشروع وتشغيله: `settings`, `urls`, `wsgi`, `asgi` |
| `core/` | البنية المشتركة: فحص الحالة `health`، قراءة بيانات الطلب، الفاعل النظامي، أدوات Admin |
| `apps/` | تطبيقات النظام (لأغلبها `README.md` خاص) |

| التطبيق | الوظيفة |
| --- | --- |
| `accounts`، `profile` | الحسابات، تسجيل الدخول (JWT ورموز البريد/الهاتف)، الملف الشخصي |
| `organisation`، `authorization`، `audit` | الهيكل التنظيمي، الصلاحيات بالنطاق، سجل التدقيق |
| `geo`، `institution`، `contact_types`، `system_settings` | البيانات المرجعية والإعدادات |
| `document`، `correspondence`، `workflow`، `requests` | الوثائق، المخاطبات، مسارات العمل، الطلبات الإدارية |
| `notifications` | التبليغات وإشعارات النظام والبريد |
| `hr` | الموارد البشرية |
| `commendations` | كتب الشكر والتقدير (ترقيم داخلي تلقائي) |
| `activities` | النشاطات الوظيفية (تقويم، إحصاءات، تصدير) |
| `assignments` | المهام (تكليف، مراحل، اعتماد، تذكير، قوالب، متكررة، تقارير) |
| `archive` | الأرشفة الإلكترونية: التسجيل والترقيم، الإحالة والتتبّع، المواعيد والتصعيد، البحث في المحتوى وOCR، السرية والاحتفاظ والإتلاف، القوالب، QR، المسح الضوئي |
| `finder` | البحث الموحّد عبر الأرشيف والمهام والنشاطات والشكر (قراءة فقط) |

`archive` مستقل: لا يستورده أي تطبيق آخر (اختبار `archive/tests/test_independence.py`)، ويصل إليه غيره عبر سجل التطبيقات فقط.
الاستثناء الوحيد المسموح له هو استخدام `notifications`.

## المتطلبات

- Docker و Docker Compose (الطريقة المعتمدة للتطوير).
- للعمل خارج Docker: Python 3.13، Node 24، PostgreSQL 17.
- لخدمة المسح فقط: Windows 10/11 **أو لينكس (SANE)**، وPython 3.11 أو أحدث على جهاز الموظف.

## التشغيل (تطوير)

```bash
cp .env.example .env
docker compose up --build
```

غيّر `DJANGO_SECRET_KEY` و`POSTGRES_PASSWORD` في `.env` قبل التشغيل. ملف `.env` لا يُرفع إلى Git أبداً.

| الخدمة | العنوان |
| --- | --- |
| الواجهة | http://localhost:3000 |
| API | http://localhost:8000/api/ |
| توثيق API (Swagger) | http://localhost:8000/api/docs/ |
| لوحة الإدارة | http://localhost:8000/admin/ |
| PostgreSQL (للجهاز المحلي فقط) | 127.0.0.1:5432 |

خدمات Compose:

| الخدمة | الدور |
| --- | --- |
| `db` | PostgreSQL. منفذه منشور على `127.0.0.1` فقط؛ الحاويات تتصل به باسم `db` |
| `backend` | Django (`runserver` للتطوير، وgunicorn في الإنتاج) |
| `frontend` | Next.js (`next dev` مع webpack)، ويمرّر `/api/*` إلى الخادم عبر `BACKEND_URL` |
| `notifications-mailer` | إرسال بريد التبليغات كل دقيقة |
| `assignments-scheduler` | كل ساعة: المهام المتكررة وتذكيرها، تذكير إحالات الأرشيف وتصعيدها، فهرسة نص المرفقات وOCR |
| `backup` | نسخة احتياطية يومية مع اختبار استعادة (انظر أدناه) |

### الترحيلات (يدوية، وبموافقة)

الترحيلات **لا تُطبَّق عند التشغيل**. قبل تطبيقها على قاعدة فيها بيانات: خذ نسخة احتياطية، وراجع الترحيلات الجديدة، ثم:

```bash
docker compose exec backend python manage.py showmigrations
```
```bash
docker compose exec backend python manage.py migrate
```

رموز الصلاحيات الجديدة لا تُنشأ تلقائياً أيضاً. تُضاف من الكتالوج المعتمد (`apps/authorization/codes.py`) بقرار من مدير النظام:

```bash
docker compose exec backend python manage.py add_permission_codes <code> [<code> ...] --dry-run
```

ثم الأمر نفسه بدون `--dry-run` مع `--actor <اسم مدير النظام>`، ثم تُمنح للأدوار من «الأدوار والصلاحيات».

### الحسابات

إنشاء حساب (كلمة المرور تُطلب ولا تُمرَّر في الأمر):

```bash
docker compose exec backend python manage.py create_account --username admin.user
```

إنشاء مستخدم إداري:

```bash
docker compose exec backend python manage.py createsuperuser
```

## نقاط API الحالية

| المسار | الوصف |
| --- | --- |
| `GET /api/health/` | حالة الخدمة والاتصال بقاعدة البيانات |
| `POST /api/auth/token/` | تسجيل الدخول وإصدار `access` و`refresh` |
| `POST /api/auth/token/refresh/` | تجديد `access` |
| `/api/auth/...` | الخروج، `me`، رموز البريد والهاتف، السياسات (انظر `backend/apps/accounts/README.md`) |
| `/api/geo/`، `/api/institutions/`، `/api/documents/`، `/api/contact-methods/`، `/api/workflow/`، `/api/correspondence/` | انظر README كل تطبيق |
| `/api/requests/`، `/api/commendations/`، `/api/activities/`، `/api/assignments/` | الطلبات، الشكر، النشاطات، المهام |
| `/api/archive/` | الأرشفة الإلكترونية |
| `/api/finder/` | البحث الموحّد |

التوثيق الكامل للمسارات: `/api/docs/`.

تمرّر الواجهة طلبات `/api/*` إلى الـBackend عبر `BACKEND_URL`، فلا حاجة لإعداد CORS. تسجيل الدخول للـAPI برمز JWT
يحفظه المتصفح؛ الكوكيز للوحة الإدارة `/admin` فقط.

## الفحص والاختبارات

```bash
docker compose exec backend python manage.py check
```
```bash
docker compose exec backend python manage.py makemigrations --check --dry-run
```
```bash
docker compose exec backend python manage.py test
```
```bash
cd frontend && npm run typecheck && npm run lint && npm test && npm run build
```

اختبارات الخادم تستخدم قاعدة اختبار مؤقتة منفصلة (`test_<اسم القاعدة>`) ولا تمس البيانات. لا تشغّل جولتي اختبار
في الوقت نفسه (تتعارضان على قاعدة الاختبار).

## النسخ الاحتياطي واختبار الاستعادة

خدمة `backup` (السكربت `docker/backup.sh`) تعمل يومياً:

1. `pg_dump` لقاعدة البيانات، وأرشيف `tar.gz` لكل المرفقات.
2. **اختبار استعادة فعلي**: تُستعاد النسخة في قاعدة مؤقتة `restore_check`، وتُقارن أعداد الكتب والمرفقات، وتُفحص بصمة
   SHA-256 لكل مرفق حالي. القاعدة المؤقتة تُحذف بعدها، ولا يُكتب شيء في القاعدة الحية.
3. النتيجة سطر `OK` أو `FAILED` في `backups/restore-check.log`، والنسخ الأقدم من `BACKUP_KEEP_DAYS` (14) تُحذف.

| المتغير | الافتراضي |
| --- | --- |
| `BACKUP_DIR` | `./backups` (مستثنى من Git). يُفضَّل قرص آخر |
| `BACKUP_KEEP_DAYS` | 14 |

النسخ تحوي بيانات شخصية: احفظها خارج الجهاز بشكل دوري ومحمي، ولا ترفعها إلى أي مستودع. الأوقات في السجل بتوقيت UTC.

## خدمة المسح الضوئي (Windows ولينكس)

خدمة محلية على جهاز الموظف تربط السكنر بصفحة الكتاب في الأرشيف وبمرفقات المستند المخزني (زر «مسح ضوئي»/«مسح بالسكنر»). التفاصيل الكاملة:
[`scanner-service/README.md`](scanner-service/README.md).

- تستمع على `127.0.0.1` فقط، وتقبل المصادر الموثوقة فقط مع رمز اقتران، ولا تتصل بالخادم: المتصفح يرفع ملف PDF
  عبر مسار المرفقات الحالي بجلسة المستخدم وصلاحياته (`archive.add_file` و`archive.use_station`).
- **Mock Scanner**: موصل تجريبي يحاكي جهازين وأخطاءهما، يُفعَّل بـ `ASBAT_SCANNER_MOCK=1` للتطوير والاختبار فقط.
- **السكنر الحقيقي**: يُختار الموصل حسب نظام الجهاز تلقائياً — WIA على Windows (تعريف الشركة المصنعة)، وSANE على لينكس
  (`sane-utils`). TWAIN غير مدعوم بعد، والبنية جاهزة لإضافته.
- التثبيت: `install.ps1` على Windows، و`install.sh` على لينكس.

تجربة سريعة بالموصل التجريبي (بلا تثبيت دائم):

```powershell
cd scanner-service
py -m venv .venv
.venv\Scripts\python.exe -m pip install -r requirements.txt
$env:ASBAT_SCANNER_MOCK = "1"
.venv\Scripts\python.exe -m asbat_scanner run
```

ثم في صفحة كتاب: «مسح ضوئي» ← أدخل رمز الاقتران الظاهر في النافذة. التثبيت الدائم (`install.ps1`) يسجّل مهمة تشغيل
عند الدخول، فلا يُشغَّل إلا بقرار مقصود على جهاز الموظف.

## الإنتاج

`docker-compose.prod.yml` فوق ملف التطوير يشغّل الإنتاج:

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

| الموضوع | ما يفعله الإعداد |
| --- | --- |
| تشغيل الخادم | gunicorn بدل `runserver`، و`collectstatic` عند التشغيل، وملفات لوحة الإدارة عبر whitenoise |
| الواجهة | صورة الإنتاج (`next build` ثم `next start`) |
| HTTPS | خدمة `caddy` على 443 بشهادة محلية (`tls internal`)، و80 يحوّل إليها. `SITE_ADDRESS` في `.env` هو عنوان السيرفر |
| المنافذ | الخادم 8000 والواجهة 3000 على `127.0.0.1` فقط؛ الموظفون يدخلون عبر caddy |

وفي `.env` للإنتاج:

| المتغير | القيمة |
| --- | --- |
| `DJANGO_DEBUG` | `False` |
| `DJANGO_HTTPS` و`DJANGO_SECURE_PROXY_HEADER` | `true` (caddy يضبط `X-Forwarded-Proto`) |
| `DJANGO_HSTS_SECONDS` | `0` ما دامت أجهزة الموظفين لا تثق بجذر شهادة caddy بعد |
| `SITE_ADDRESS` | عنوان السيرفر، مثل `192.168.1.50` |
| `DJANGO_ALLOWED_HOSTS` | يضم العنوان نفسه و`backend` |
| `DJANGO_CSRF_TRUSTED_ORIGINS` | `https://` + العنوان (للوحة الإدارة) |
| `DJANGO_SECRET_KEY` و`POSTGRES_PASSWORD` | قويان وخاصان بالإنتاج |
| `EMAIL_*` | حقيقية، و`PHONE_LOGIN_ENABLED=false` ما لم يُربط مزوّد SMS |
| `TRUSTED_PROXIES` | لعنوان العميل في التدقيق |

`media_data` (المرفقات الخاصة) مشمولة بالنسخ الاحتياطي. جذر شهادة caddy لتثبيته على أجهزة الموظفين:
`docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./asbat-root.crt`

## القيود المعروفة

- خدمة المسح اختُبرت بالموصل التجريبي فقط؛ لم يُختبر أي سكنر حقيقي بعد. TWAIN غير مدعوم.
- دقة OCR العربي لم تُقَس على وثائق ممسوحة حقيقية.
- التوقيع الإلكتروني القانوني غير مُنفَّذ (يحتاج جهة إصدار شهادات وإطاراً قانونياً).
- `contact_types.0001_initial` غير مطبّق على قاعدة التطوير الحالية (سابق لهذه المرحلة).
- `npm audit` يُبلغ عن ثغرة عالية في `zod` ضمن اعتماديات التطوير فقط (لا تدخل في حزمة الإنتاج).
