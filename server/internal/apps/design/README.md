# design — صيت التصاميم: تصاميم المشروع بالتخصصات، مصمم وموعد لكل تخصص، يرفع ويرسل، ورئيس التصميم يعتمد أو يرجّع

**القواعد:** `docs/rules/DESIGN-WORK.md` (مسودة بالنيابة 12-04، ت٥٩ — على القديم `DesignSet/DesignSection/DesignFile`، قرار (ع) 11-08 ودازاي 11-22).

| القاعدة | شلون |
|---|---|
| ١.١ الصيت | عنوان، مشروع (اختياري)، ملاحظات، رقم `DS-0001`. ماكو حذف — أرشفة بسبب |
| ١.٢ التخصصات | 15 تخصص ثابت (معماري، إنشائي، … مقاولات). ينضافون بعد الفتح، ما يتكررون |
| ٢.١ التكليف | مصمم (لازم حامل `design.work` اليوم) وموعد (من اليوم لسنة). تبديل تكليف موجود **بسبب**. المعتمد والمرسل ما يتبدّلون |
| ٢.٢ الشغل | ملف (صورة/PDF لحد 20MB بخزن الملفات) أو رابط `https://`. الملف ما يتعدل — يتشال بسبب قبل الإرسال ويبقى بالسجل |
| ٢.٣ الإرسال | المصمم بس، ولازم ملف واحد على الأقل ← «بالمراجعة» وحاملي `design.review` يتبلّغون |
| ٢.٤ المراجعة | اعتماد (من المراجعة بس) أو إرجاع **بملاحظة ٥ أحرف+** (حتى بعد الاعتماد). ما يراجع شغله هو |
| ٢.٥ فات الموعد | `Sweep`: مرة لكل موعد ← المصمم (مهم) ومسؤولي الصيت |
| ٣ التقييم | بند «الأقسام بموعدها» (مجموعة التصميم، وزن 40): معتمد وآخر إرسال قبل نهاية يوم الموعد ÷ تخصصاته اللي موعدها بالشهر وفات (أو انعتمد) |

| الفعل | المسار |
|---|---|
| `design.manage` | `GET/POST /api/v1/design/sets` · `GET /api/v1/design/sets/{id}` · `POST …/{id}/disciplines` · `POST …/{id}/archive` · `POST /api/v1/design/sections/{id}/assign` · `GET /api/v1/design/options` · `GET /api/v1/design/files/{id}` |
| `design.review` | `GET /api/v1/design/review` · `POST /api/v1/design/review/{id}` `{decision: approve|return, note}` · `GET /api/v1/design/review/files/{id}` |
| `design.work` (موظف) | `GET /api/v1/me/designs` · `POST /api/v1/me/designs/{id}/link|file|submit` · `POST /api/v1/me/designs/files/{id}/remove` · `GET /api/v1/me/designs/files/{id}` |

الرفض = 404 (المصمم على تخصصه بس). الصفحات: «صيت التصاميم» `/admin/design` · «مراجعة التصاميم» `/admin/design-review` · «تصاميمي» `/me/designs`.
