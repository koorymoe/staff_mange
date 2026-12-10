# 📦 عقد النقل بملفات CSV — من القديم (avg) للجديد (v2)

> **الحالة: 📝 عقد مكتوب من لوفي (12-06 بالليل) — يبني عليه وكيلين: المصدّر (avg) والمستورد (v2) كل واحد وحده.**
> طلب دازاي (12-06): «اريد تصدير اكسلات لكل البيانات… بالنظام الجديد رفع معلومات باكسل… بالاعدادات شي اسمه استيراد… بدل ما اسوي باكاب… ارفع اكسلات بصيغة csv، مثلا اكسل يحتوي معلومات الموظفين ورموزهم وترتيباتهم ورواتبهم وكلشي يخصهم، والنظام الجديد يسوي فحص للملف قبل لا ياخذ ويكلي كذا وكذا الي راح اخذه… نوب اجيب اكسل بي الحجوزات وتفاصيلهن وتقاريرهن… بالنهاية من اكمل رفع كل الاكسلات لازم البيانات الي بالنظام الجديد تصير مطابقة للبيانات مال النظام القديم، بحيث يجون الموظفين يكملون شغلهم بالنظام الجديد».
> يكمّل `MIGRATION-PLAN.md` (شنو ينتقل وشنو لا) — هذا الملف يگول **شلون**: كل ملف، كل عمود، من وين، لوين، وشنو ينفحص.
> المصادر اللي انقرت: جداول القديم (`avg:backend-go/internal/database/schema_*.go`، قاعدة `avgfresh` — 359 جدول) وجداول الجديد (ترحيلات `server/internal/apps/*/migrations*.go` لحد النسخة 82) وقيودها (CHECK والـtriggers).

---

## ٠. القواعد الثابتة (ما تنكسر)

| # | القاعدة |
|---|---|
| ٠.١ | **الصلاحيات القديمة ما تنتقل.** ماكو ملف صلاحيات. الدور ينطى بالمنصب (`ROLES-PROPOSAL.md`). أعمدة مثل `old_role` بملف الموظفين **للعرض بس** — المستورد ما يقراها لشي. |
| ٠.٢ | **كلمات السر ما تنتقل.** الحساب ينفتح بلا كلمة سر (`password_hash = NULL`) والمالك يعيّنها بـ«تعيين كلمة سر» (`accounts.reset_password`). المصدّر **ما يطلع** عمود `password` ولا `commandPassword` أبد. |
| ٠.٣ | **الرواتب للمالك بس — بالطرفين.** ملفات الرواتب (`05`، `06`، `07`، `08`، `11`) تطلع بس إذا اللي طالب التصدير هو المالك، وتنقبل بالاستيراد بس من المالك. أي أحد غيره ينطلب منه = **404** (مو 403). |
| ٠.٤ | **ماكو حذف.** المستورد ما يحذف ولا يمسح شي بالجديد — لا بالتطبيق ولا لما يتكرر الاستيراد. الصف اللي اختفى من الملف يبقى بالجديد ويطلع تنبيه. |
| ٠.٥ | **ماكو أرقام مزيفة.** كل رقم بالجديد إما من القديم حرفياً، أو محسوب بقاعدة مكتوبة هنا (مثل تقريب الدينار)، أو قيمة افتراضية للنظام الجديد **مكتوب جنبها تنبيه**. اللي ما إله مصدر = خطأ بالتقرير، مو رقم نخمنه. |
| ٠.٦ | **ماكو هيكل مخترع.** المستورد ما يسوي إدارة ولا وحدة ولا منصب. القديم ينربط بالهيكل الجديد المفعّل (`STRUCTURE.md`) بالرموز، واللي ما إله مقابل ينكتب بالتقرير. |
| ٠.٧ | **صور الموظفين وأسماؤهم ورواتبهم ما تروح لأي ذكاء خارجي** — المصدّر والمستورد ما ينادون أي API خارجي، ولا يرسلون الملفات لأي مكان غير قاعدة الجديد وملفاته. (12-07) ومسارات التصدير بالقديم = 404 لـ«مفتاح المراجعة» (`X-Agent-Reader-Token`، يدخل بعين المالك) وللدخول المتخفي — بجلسة المالك نفسه بس. |
| ٠.٨ | **نفس القيود:** المستورد يكتب بقاعدة الجديد والـtriggers شغالة (ماكو `session_replication_role` ولا تعطيل قيود). اللي ترفضه القاعدة = صف مرفوض برسالة عربية. |
| ٠.٩ | **الواجهة عربي بلهجة عراقية**، ومفاتيح الأعمدة إنگليزي ثابتة (ما تتغير بين النسخ). |
| ٠.١٠ | **التكرار آمن (idempotent):** كل صف يحمل `old_id`، والاستيراد مرة ثانية **يحدّث** بدل ما يكرر. |

---

## ١. شكل ملفات الـCSV

| البند | القاعدة |
|---|---|
| الترميز | **UTF-8 ويا BOM** (`EF BB BF`) بأول الملف — حتى الإكسل يفتح العربي صح. المستورد يقبل الملف بلا BOM، وإذا البايتات مو UTF-8 صحيح يجرب `windows-1256` (حفظ الإكسل العادي) ويطلع تنبيه `W_ENCODING_1256`. |
| الفاصل | فارزة `,`. المستورد يكتشف الفاصل من سطر العناوين (`,` أو `;` أو Tab) لأن الإكسل العربي أحياناً يحفظ بـ`;`. |
| الاقتباس | RFC 4180: الحقل اللي بي فارزة أو `"` أو سطر جديد ينحط بين `"…"`، و`"` جوّاه تصير `""`. نهاية السطر `\r\n`. |
| سطر العناوين | أول سطر = مفاتيح الأعمدة بالإنگليزي **بالضبط** مثل هذا الملف (حروف صغيرة و`_`). الترتيب مو مهم للمستورد (يقرا بالاسم)، بس المصدّر يطلعها بنفس ترتيب الجداول هنا. عمود ناقص لازم = الملف كله ينرفض؛ عمود زايد = تنبيه ويتجاهله. |
| الفارغ | حقل فاضي = `NULL`. ماكو `null` ولا `-` ولا `0` بداله. |
| النص | يتنظف عند المستورد: `trim` + شيل حروف الاتجاه والعرض الصفري (`httpx.CleanName` للأسماء) + توحيد المسافات. |
| المعادلات (12-07) | خلية **نص/JSON** تبدي بـ`=` `+` `-` `@` أو Tab/CR (بعد أي `'` بالبداية) ينقراها الإكسل معادلة (`=cmd\|…`، `=HYPERLINK`) — المصدّر يحط `'` قبلها. المستورد يشيل **`'` وحدة بس** إذا بعد كل الـ`'` اللي بالبداية يجي واحد من هالحروف، فالقيمة الأصلية ترجع حرفياً (حتى اللي أصلاً تبدي بـ`'=`). الأرقام والفلوس والتواريخ ما تتأثر (سالب = رقم). نفس القاعدة بـ«⬇️ كل الأخطاء». |
| منطقي (`bool`) | `true` / `false` (المستورد يقبل كمان `1/0`، `نعم/لا`). |
| تاريخ (`date`) | `YYYY-MM-DD`. المستورد يقبل كمان `YYYY/MM/DD` و`D/M/YYYY` (إعدادات الإكسل العراقية) — وإذا اليوم والشهر الاثنين ≤12 والصيغة بالشرطة المائلة = خطأ `E_DATE_AMBIGUOUS`. |
| وقت (`ts`) | RFC 3339 **ويا الفرق** دائماً: `2026-12-06T21:30:00+03:00`. المصدّر يطلع كل الأوقات بتوقيت بغداد `+03:00`. ⚠️ أعمدة القديم `timestamp without time zone` مخزونة **بالتوقيت العالمي** (`schema_baghdad_date.go`) — المصدّر يعاملها UTC ويحولها. أعمدة `timestamptz` تتحول طبيعي. |
| فلوس (`money`) | **دينار صحيح** بلا فوارز ولا رمز: `250000`. القديم بي `double`/`numeric` — المصدّر يقرّب لأقرب دينار (نص فوگ لفوگ)، ويحسب كم قيمة انقربت بكل ملف بـ`manifest.json` (`rounded_money`). المستورد يقبل كمان `250,000` و`٢٥٠٠٠٠`. |
| هاتف (`phone`) | **نص** كما هو بالقديم — التوحيد عند المستورد (القسم ٥.١). الإكسل يشيل الصفر الأول؛ التوحيد يرجعه. |
| معرّف (`id`) | `old_id` = المعرّف بالقديم **حرفياً** (نص). الأعمدة اللي تأشر على ملف ثاني اسمها `<شي>_old_id`. |
| قائمة | قيم متعددة بخلية وحدة تنفصل بـ` | ` (مسافة، خط، مسافة). مثل `old_secondary_roles`. |
| JSON | عمود `json` = JSON مضغوط بسطر واحد (للأرشيف والتفاصيل اللي ما إلها عمود بالجديد). |
| اسم الملف | `NN_<entity>.csv` — الرقم يمثل ترتيب الاستيراد (القسم ٧). |

**أنواع الأعمدة بالجداول تحت:** `text` · `int` · `num` (عشري) · `money` · `bool` · `date` · `ts` · `phone` · `enum(...)` · `json` · `ref:NN` (يأشر على `old_id` بالملف NN) · `file` (يأشر على `old_id` بـ`00_files.csv`).
**عمود «لازم»:** ✅ = لازم، فاضي = خطأ بالصف · ☑️ = لازم بشرط (مكتوب) · ➖ = اختياري.

### ١.١ أعمدة مشتركة بكل ملف
| المفتاح | النوع | لازم | المعنى |
|---|---|---|---|
| `old_id` | text | ✅ | المعرّف بالقديم — فريد بالملف. مفتاح التكرار الآمن. |
| `scope` | enum(live, history) | ☑️ بملفات الشغل | **live** = شغل مفتوح ينتقل للجداول الحية ويكمّلون عليه · **history** = تاريخ ينحفظ بالأرشيف (`legacy_records`) ويطلع بملف الزبون/الموظف. المصدّر يحسبه بالقاعدة المكتوبة لكل ملف، والمستورد **يتأكد** منه (`E_SCOPE_MISMATCH` إذا الحالة ما تطابق). الملفات اللي ما بيها `scope` = بيانات أساسية (كلها حية). |
| `created_at` | ts | ➖ | وقت الإنشاء بالقديم — ينحفظ بالجديد وين العمود موجود. |

---

## ٢. ملف «كل البيانات» (ZIP)

اسم الملف: `avg-export-YYYYMMDD-HHMM.zip`. جوّاه:
```
manifest.json
00_files.csv … 72_repair_tickets.csv      ← ملف لكل كيان (القسم ٦)
files/<folder>/<name>                     ← الصور والإيصالات والعقود (القسم ٤)
```
- الملفات الفاضية **تطلع برضو** (عناوين بس) — حتى المستورد يعرف إنها صفر مو ناقصة.
- ملفات الرواتب (`05`، `06`، `07`، `08`، `11`) تطلع بس للمالك، وبطلب صريح `?salaries=1` (الافتراضي: تطلع للمالك). بدونها `manifest.includes_salaries = false`.

### ٢.١ `manifest.json`
```json
{
  "format": "avg-csv-export",
  "format_version": 1,
  "exported_at": "2026-12-06T23:10:00+03:00",
  "exported_by": { "old_id": "…", "name": "…" },
  "source": {
    "system": "avg",
    "git_commit": "29c7f5b3…",          // (12-07) المطبوع بالبناء (-ldflags -X migexport.buildCommit) ← vcs.revision (+"-dirty" إذا الشجرة متعدلة) ← GIT_COMMIT ← RENDER_GIT_COMMIT، وإلا "unknown" — للعرض بس، المستورد ما يفحصه
    "schema_version": "0249_…",          // آخر version بـ"SchemaMigration"
    "db_timezone_assumed": "UTC"
  },
  "cutover": {
    "as_of": "2026-12-06T23:10:00+03:00", // لحظة اللقطة (كل الحسابات «اليوم» منها بتوقيت بغداد)
    "attendance_from": "2026-10-01",       // أول يوم من الشهر قبل شهرين = آخر ٣ أشهر
    "eval_month": "2026-12-01",            // شهر التقييم الحالي
    "done_unaudited_days": 90              // القسم ٦ ملف 41
  },
  "includes_salaries": true,
  "files": [
    { "name": "03_employees.csv", "rows": 54, "live": 54, "history": 0, "sha256": "…", "rounded_money": 0 }
  ],
  "binaries": { "count": 1830, "bytes": 912345678, "missing": [ { "file_old_id": "WorkPhoto:…", "reason": "ما انلگه بالتخزين" } ] },
  "checks": { … القسم ٩ … }
}
```
- `sha256` لكل CSV. إذا المالك عدّل الملف بالإكسل وتغيّر = **تنبيه** `W_FILE_EDITED` مو خطأ (التعديل مسموح — هي فكرة الإكسل).
- `format_version` غير `1` = الحزمة كلها تنرفض: «نسخة ملف التصدير مو مدعومة — صدّر من جديد».

---

## ٣. المصدّر بالقديم (avg) — للوكيل اللي يبنيه

| البند | القاعدة |
|---|---|
| المسارات | `GET /api/owner/migration/export.zip` (الحزمة كلها) · `GET /api/owner/migration/{NN_entity}.csv` (ملف واحد) · `GET /api/owner/migration/manifest.json` (معاينة الأعداد بلا ملفات). كلها بقسم `secs["owner"]` مثل `GET /api/owner/old-prices.xlsx` — **غير المالك = 404**. |
| القراءة | `SELECT` بس، بمعاملة وحدة `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY` حتى كل الملفات من نفس اللحظة. ماكو ولا كتابة بالقاعدة (حتى سجل التصدير ينكتب بالـlog بس، أو بجدول موجود للتدقيق إذا موجود). |
| البث | الـZIP ينكتب stream (`archive/zip` على `ResponseWriter`) — ما ينحمل كله بالذاكرة. الصور تنقرا من التخزين (R2 أو القرص) واحد واحد. |
| الملفات المفقودة | صورة ما انلگت = ما يوقف التصدير؛ تنكتب بـ`manifest.binaries.missing` والصف بـ`00_files.csv` يطلع بـ`missing = true`. |
| Base64 | الأعمدة اللي بيها ملف Base64 (`Project.contractPdfBase64`، `signedContractPdfBase64`، `QuotationItem.imageBase64`، `Product.imageBase64`، `VehicleLog.receiptPhotoBase64`، و`receiptImage` إذا كان data-URL) تنفك وتنكتب ملف بـ`files/`. |
| زر بالواجهة | بصفحة المالك (جنب «النسخ الاحتياطي»): «⬇️ تصدير كل البيانات (CSV)» + قائمة الملفات بأعدادها من `manifest.json` وزر لكل ملف. |
| السجل | سطر بـ`backend-go/internal/service/changelog.md` وملاحظة بـ`docs/luffy-handoff-from-naruto.md` (قاعدة avg). |
| اختبار | على `avgtest_mig` بس. |

---

## ٤. الملفات الثنائية (صور، إيصالات، عقود)

### ٤.١ مكانها بالـZIP
`files/<folder>/<file_old_id_safe>.<ext>` — `folder` من الجدول تحت، و`file_old_id_safe` = `old_id` بعد استبدال أي حرف غير `[A-Za-z0-9_-]` بـ`_`.

| folder | المصدر بالقديم | يروح بالجديد (`files.app` / `files.purpose`) | يرتبط بـ |
|---|---|---|---|
| `employees` | `Employee.photoUrl` (مسار `/api/files/<key>`) | `profile` / `photo` | `profile_photos.file_id` |
| `bookings` | `WorkPhoto.fileKey` (`phase` = BEFORE/AFTER) | AFTER: `bookings` / `after_photo` · BEFORE: `legacy` / `before_photo` | AFTER: `booking_photos.file_id` · BEFORE: أرشيف |
| `surveys` | `SurveyPhoto.fileKey` | `legacy` / `survey_photo` (حجز) · `projects` / `project_photo` (مشروع، المرحلة 2) | `project_photos` أو أرشيف |
| `customer_photos` | `CustomerBookingPhoto.key` | `legacy` / `customer_photo` | أرشيف |
| `projects` | `Project.signedContractPdfBase64` · `contractPdfBase64` | `projects` / `contract` · `legacy` / `contract_draft` | `projects.contract_file_id` · أرشيف |
| `quotations` | `QuotationItem.imageBase64` | `legacy` / `quotation_image` | أرشيف |
| `products` | `Product.imageBase64` | `stock` / `product_image` | `stock_products.image_id` |
| `petty` | `RevolvingFundTxn.receiptImage` | `legacy` / `petty_receipt` | أرشيف (القسم ٦ ملف 56) |
| `procurement` | `ProductProcurement.receiptImage` | `legacy` / `purchase_receipt` | أرشيف |
| `fleet` | `VehicleLog.receiptPhotoBase64` · `VehicleDocument.fileUrl` · `VehicleIncidentAttachment.url` | `fleet` / `fuel_receipt` · `legacy` / `vehicle_document` · `fleet` / `incident_photo` | `fleet_logs.receipt_id` · أرشيف · `fleet_incident_photos` |
| `gps` | `GpsCustomer.idCard*Url`، `residenceCard*Url` · `GpsDeviceRequest.invoicePhotoUrl` | `legacy` / `id_card` · `legacy` / `gps_invoice` | أرشيف (المستمسكات ⏸️ بـ`rules/GPS.md`) |
| `tools` | `ToolRequest.returnPhoto` | `tools` / `custody_return` | أرشيف |

- **ماكو ملف بلا صاحب:** كل ملف لازم يأشر عليه صف. المستورد يحفظه بـ`files` (نفس خدمة `files.Service.Save`: SHA256 ومسار `sha[:2]/sha[2:4]/sha`) ويربطه.
- **الأنواع المقبولة بالجديد** (`files_content_type_check`): `image/jpeg`، `image/png`، `image/webp`، `application/pdf`، وحد **50MB**. غيرها (HEIC، GIF…) = `E_FILE_TYPE` «نوع الملف ({type}) ما ينقبل بالجديد — حوّله JPG/PDF وارفعه». الصف اللي ملفه **لازم** (إيصال، عقد موقّع) يتأثر؛ اللي ملفه اختياري ينقبل بلا الملف ويا تنبيه.
- الملف ينفحص بـSHA256 من `00_files.csv`؛ ما يطابق = `E_FILE_HASH` «الملف تخربط بالنقل».
- صور الموظفين ما تمر على أي تحليل ولا ذكاء (٠.٧).

### `00_files.csv` — فهرس الملفات (أول ملف ينقرا)
| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | معرّف الملف = `<Table>:<id>[:<col>]` مثل `WorkPhoto:abc`، `Employee:xyz:photo`، `Project:p1:signed` | — | `legacy_map(entity='file')` | — |
| `owner_table` | text | ✅ | جدول القديم صاحب الملف | — | — | للتقرير |
| `owner_old_id` | text | ✅ | معرّف الصف صاحب الملف | — | — | — |
| `folder` | text | ✅ | من الجدول فوگ | — | `files.app`/`purpose` بالجدول فوگ | — |
| `zip_path` | text | ✅ | المسار جوّا الـZIP | — | — | — |
| `original_name` | text | ✅ | الاسم الأصلي (أو `<old_id>.<ext>`) | `SurveyPhoto.fileName`… | `files.original_name` | 1–200 حرف |
| `content_type` | text | ✅ | النوع | `WorkPhoto.contentType`… أو من البايتات (`storage.SniffContentType`) | `files.content_type` | المستورد يعيد الكشف من البايتات ويثق بيها |
| `size_bytes` | int | ✅ | الحجم | — | `files.size_bytes` | >0 و≤50MB |
| `sha256` | text | ✅ | بصمة الملف (hex صغير) | — | `files.sha256` | 64 حرف |
| `taken_at` | ts | ➖ | وقت الرفع بالقديم | `createdAt` | `booking_photos.taken_at`… | — |
| `by_old_id` | ref:03 | ➖ | منو رفعه | `employeeId`/`uploadedById` | `files.uploaded_by` | ما ينربط = المالك المستورِد |
| `source` | enum(r2, local, base64) | ✅ | منين انقرا | — | — | للتقرير |
| `missing` | bool | ✅ | `true` = ما انلگى بالتخزين (ماكو بالـZIP) | — | — | المستورد ما يدوّره |

---

## ٥. التحويلات المشتركة (المستورد يطبقها بمكان واحد)

### ٥.١ الهاتف
1. شيل كل شي غير الأرقام و`+` (مسافات، شرطات، أقواس، حروف اتجاه)، وحوّل الأرقام العربية والفارسية للاتينية.
2. `+964…` أو `00964…` أو `964…` (13 رقم: `964` + `7XXXXXXXXX`) ← `0` + الباقي.
3. 10 أرقام تبدي بـ`7` ← `0` قبلها (الإكسل شال الصفر).
4. النتيجة لازم تطابق `^07[0-9]{9}$` (قيد `customers_phone_check` و`accounts_phone_check`). ما طابقت = `E_PHONE` «رقم الهاتف {value} مو عراقي صحيح (لازم 07 + 9 أرقام)». بالحقول الاختيارية (هاتف ثاني) = تنبيه ويتشال.
5. الموردين (`suppliers.phone`): قيدهم أوسع `^[0-9+ ]{6,20}$` — نفس التنظيف بلا خطوة ٤ الإجبارية.

### ٥.٢ الأسماء
- `httpx.CleanName` (يشيل حروف الاتجاه والعرض الصفري) + مسافة وحدة بين الكلمات.
- **الزبون الشخص لازم اسم رباعي** (`customers_check`: 4 كلمات أو أكثر لـ`kind = person`). أقل = `E_NAME_4` «اسم الزبون «{name}» مو رباعي — كمّله، أو اكتب `org` بعمود `kind` إذا شركة/جهة». **ما نزيد كلمات من عندنا.**
- اسم الموظف 2–80 حرف (`accounts_display_name_check`)، والاسم الكامل 2–120 (`profiles_full_name_check`).

### ٥.٣ الأوقات والأيام
- «اليوم» = يوم بغداد (`(ts AT TIME ZONE 'Asia/Baghdad')::date`) — مو يوم غرينتش.
- `start_min` = دقائق من نص الليل ببغداد (`HH*60+MM`). `"24:00"` أو `"00:00"` كنهاية دوام = `1440`.

### ٥.٤ الفلوس
- دينار صحيح (`bigint`). قيمة سالبة بعمود ما يقبل سالب = `E_MONEY_NEGATIVE`.

### ٥.٥ منو سوّاها (الأعمدة `*_by`)
- `*_by_old_id` ← حساب الموظف المقابل من `legacy_map(entity='employee')`.
- فاضي أو موظف ما انتقل ← **المالك اللي شغّل الاستيراد**، ويطلع تنبيه وحد لكل ملف `W_ACTOR_FALLBACK` (بعدد الصفوف، مو تنبيه لكل صف). هذا مو تزوير: العمود بالجديد يعني «منو دخّله للنظام»، والأصل يبقى بـ`legacy_map.data`.

### ٥.٥ب الشفت
`MORNING` ← `morning` · `EVENING` ← `evening` · فاضي ← `NULL`.

### ٥.٦ الرقم القديم
- كل صف ينحفظ رقمه القديم المقروء (`code`، `quotationNumber`، رقم السند…) بـ`legacy_map.old_code`، والبحث العام بالجديد يدوّر بيه كمان («الرقم القديم»). حتى الموظف اللي يحفظ رقم حجز قديم يلگاه.

---

## ٦. الملفات واحد واحد (بترتيب الاستيراد)

> **أنماط الاستيراد** (عمود «النمط» بكل ملف):
> **M** = مطابقة بس (ما يسوي جديد — اللي ما إله مقابل يطلع بالتقرير) · **U** = إنشاء أو تحديث (الأعمدة المكتوبة «تتحدث» بس) · **I** = إنشاء مرة وحدة (إذا موجود بالـmap ينترك؛ إذا تغيّر بالملف = تنبيه `W_IMMUTABLE_CHANGED`) · **B** = رصيد (يكتب الفرق بين الرصيد بالملف والرصيد اللي دخّله الاستيراد قبل، كحركة تسوية — ما يكرر) · **A** = أرشيف (`legacy_records`).
> صفوف `scope = history` بأي ملف = **A** دائماً، مهما كان نمط الملف.

### 01_org_divisions.csv — الإدارات القديمة · النمط M
المصدر `"OrgDivision"` (كل الصفوف). الهدف: وحدة نوع `division` بالهيكل **المفعّل** (`org_structure_versions.status = 'active'`).

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | رمز الإدارة القديم (`admin`، `ops`…) | `OrgDivision.id` | — | — |
| `name` | text | ✅ | الاسم | `.name` | — | للعرض |
| `parent_old_id` | ref:01 | ➖ | الإدارة الأب | `.parentId` | — | للعرض |
| `sort` | int | ➖ | الترتيب | `.sort` | — | — |
| `summary` | text | ➖ | الوصف | `.summary` | — | — |
| `v2_unit_code` | text | ☑️ | رمز الوحدة بالجديد | المصدّر يعبيه = `old_id` إذا من الثمانية (`admin, ops, bizdev, eng, quality, supply, contracts, it`)، وإلا فاضي | `org_units.code` | **المالك يگدر يعبيه بالإكسل** |

**الفحص:** `v2_unit_code` فاضي أو ما موجود بالهيكل المفعّل كـ`division` ← `E_ORG_UNMAPPED` «الإدارة «{name}» ما إلها مقابل بالهيكل الجديد — اكتب رمزها بعمود v2_unit_code، أو خليها والتعيينات بيها تنترك». ماكو هيكل مفعّل أصلاً ← الملفات 01–04 كلها تنرفض: `B_NO_ACTIVE_ORG` «ماكو هيكل مفعّل بالجديد — فعّل الهيكل (📐 مسودة من الهيكل الجديد) أول».

### 02_org_units.csv — الوحدات القديمة · النمط M
المصدر `"OrgUnit"`.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | رمز الوحدة (`ops.staff`…) | `OrgUnit.id` | — | — |
| `division_old_id` | ref:01 | ✅ | الإدارة | `.divisionId` | — | — |
| `name` | text | ✅ | الاسم | `.name` | — | — |
| `sort` | int | ➖ | — | `.sort` | — | — |
| `v2_unit_code` | text | ☑️ | رمز الوحدة بالجديد | المصدّر: `old_id` مع `.`←`_` إذا من الخمسطعش (`admin_monitoring, admin_accounts, admin_oversight, ops_audit, ops_fleet, ops_staff, ops_bookings, bizdev_tech, bizdev_training, eng_projects, eng_design, quality_followup, supply_procurement, contracts_media, it_main`) | `org_units.code` (نوع `unit`) | المالك يعدّله |

**الفحص:** نفس `E_ORG_UNMAPPED` «الوحدة «{name}» ما إلها مقابل…». وحدة أبوها بالجديد غير إدارتها بالقديم ← `W_ORG_PARENT_DIFFERS`.

### 03_employees.csv — الموظفين · النمط U
المصدر `"Employee"` (كل الموظفين، الشغالين والموقوفين). الهدف: `accounts` (kind `staff`) + `profiles` + `profile_photos` + `attendance_schedules` + `employment_contracts`.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `Employee.id` | `legacy_map(entity='employee')` | — |
| `name` | text | ✅ | الاسم | `.name` | `accounts.display_name` + `profiles.full_name` | ٥.٢؛ أطول من 80 ← `display_name` يتقص لـ80 والكامل بـ`full_name` + تنبيه |
| `username` | text | ✅ | اسم الدخول | `.username` | `accounts.username` | حروف صغيرة؛ لازم `^[a-z0-9_.]{3,40}$`. **(12-10)** إذا ما يصلح (القديم ما چان يقيّده): يتصلّح تلقائياً — المسافة والشارحة ← نقطة، وغير الصالح ينشال، وإذا ما بقى شي ← `emp.<أول 8 من old_id>`، ومكرر ← `.2`، `.3`… — ويا تنبيه `W_USERNAME_CHANGED` بالاسم الجديد (ما ينربط بحساب موجود بالاسم المصلَّح). `E_USERNAME` بس إذا ما ينصلح أبداً. مكرر (الأصلي الصالح) ← `E_USERNAME_TAKEN`. **ما يتحدث بعد الإنشاء** (اسم الدخول ثابت بالجديد). |
| `phone` | phone | ➖ | الهاتف | `.phone` | `accounts.phone` | ٥.١؛ مكرر بحساب موظف ثاني ← `E_PHONE_TAKEN` |
| `email` | text | ➖ | الإيميل | `.email` | `accounts.email` | حروف صغيرة؛ غلط ← يتشال + `W_EMAIL` |
| `status` | enum(ACTIVE, INACTIVE) | ✅ | الحالة | `.status` | `accounts.active` | INACTIVE أو `suspended_at` ← `active=false`، `deactivated_at = suspended_at` أو وقت الاستيراد، `deactivated_by` = المالك، `deactivation_reason` = `suspended_reason` أو «موقوف بالنظام القديم» |
| `suspended_reason` | text | ➖ | سبب الإيقاف | `.suspendedReason` | `accounts.deactivation_reason` | — |
| `suspended_at` | ts | ➖ | — | `.suspendedAt` | `accounts.deactivated_at` | — |
| `photo_file_old_id` | file | ➖ | الصورة | `.photoUrl` | `profile_photos` (`profile`/`photo`) | ٤ |
| `hire_date` | date | ➖ | تاريخ التعيين | `.hireDate` | `employment_contracts.starts_on` | فاضي ← ماكو عقد + تنبيه `W_NO_HIRE_DATE` |
| `contract_end_date` | date | ➖ | نهاية العقد | `.contractEndDate` | `employment_contracts.ends_on` | موجود ← `kind='fixed'`؛ فاضي ← `kind='open'` |
| `is_trainee` | bool | ➖ | متدرب | `.isTrainee` | — | `true` + `training_to` ← عقد `probation` ينتهي `training_to` (بدل `open`) |
| `training_from` / `training_to` | date | ➖ | فترة التدريب | `.trainingFrom`/`.trainingTo` (نص) | — | لازم تنقرا كتاريخ وإلا تنبيه |
| `shift` | enum(MORNING, EVENING) | ➖ | الشفت | `.shift` | `attendance_schedules.shift` | ٥.٥ب |
| `shift_start` / `shift_end` | text `HH:MM` | ➖ | ساعات الدوام | `.shiftStart`/`.shiftEnd` | `attendance_schedules.start_min/end_min` | ٥.٣ |
| `flexible_hours` | bool | ➖ | دوام مرن | `.flexibleHours` | `attendance_schedules.kind` | `true` ← `flexible` (بلا شفت ولا ساعات)؛ وإلا `fixed` |
| `monthly_leaves` | int | ➖ | إجازات الشهر | `.monthlyLeaves` | — | يستعمله ملف 58 |
| `created_at` | ts | ➖ | — | `.createdAt` | `accounts.created_at` | — |
| `old_role` | text | ➖ | الدور القديم | `.role` | — | **للعرض بس (٠.١)** |
| `old_secondary_roles` | list | ➖ | — | `.secondaryRoles` | — | للعرض بس |
| `old_job_title` | text | ➖ | العنوان الوظيفي | `.jobTitle` | — | للعرض بس (ينحفظ بـ`legacy_map.data`) |
| `old_department` / `old_division` | text | ➖ | القسم/الشعبة القديمة (نص) | `.department`/`.division` | — | للعرض بس — **الهيكل من ملف 04** |
| `is_leader` | bool | ➖ | ليدر | `.isLeader` | منصب الليدر (ملف 04) | (12-07) يحدد منصب الليدر بالهيكل — **٦.٤ب**؛ وينفع لمجموعات التقييم (`eval_members`) — يحددها المالك |
| `has_driving_license` | bool | ➖ | إجازة سوق | `.hasDrivingLicense` | — | للعرض |

**القواعد:**
- **قبل ما يسوي حساب:** يدوّر بحسابات الموظفين بالجديد بنفس الهاتف ثم بنفس اسم الدخول. لگاه ← **يربطه بس** (`legacy_map`) وما يغيّر بيه شي، وتنبيه `W_LINKED_EXISTING` «{name} موجود بالجديد — انربط بحسابه وما تغيّر». هيچ ينربط المالك نفسه.
- الحساب الجديد: `kind='staff'`، `password_hash = NULL`، `is_owner = false` (دائماً).
- **التحديث بالتكرار (U):** للحسابات اللي سوّاها الاستيراد بس — `display_name`، `phone`، `email`، `active` (والإيقاف بسبب)، `full_name`. اسم الدخول ما يتغير.
- جدول الدوام: ينكتب بس إذا ماكو جدول ساري للموظف، `valid_from` = يوم `as_of`، `days = 127` (الجمعة دوام — `ATTENDANCE` ١.٦)، `reason` = «جدول الدوام من النظام القديم». ساعة نهاية = ساعة بداية ← `E_SHIFT_HOURS`.
- عقد التوظيف: ينكتب مرة وحدة (I)، `created_by` = المالك، `note` = «من النظام القديم».

### 04_org_assignments.csv — مناصب الموظفين · النمط I
المصدر `"OrgAssignment"`. `scope`: **live** إذا `endedAt IS NULL` (أو `endedAt` بعد `as_of`)، وإلا **history**.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `OrgAssignment.id` | — | — |
| `scope` | enum | ✅ | — | من `endedAt` | — | — |
| `employee_old_id` | ref:03 | ✅ | الموظف | `.employeeId` | `org_position_assignments.account_id` | — |
| `division_old_id` | ref:01 | ✅ | الإدارة | `.divisionId` | — | للمطابقة |
| `unit_old_id` | ref:02 | ➖ | الوحدة (فاضي = منصب على الإدارة نفسها) | `.unitId` | — | — |
| `position` | enum(DIRECTOR, DEPUTY, MEMBER) | ✅ | الكرسي | `.position` | `org_positions` | جدول ٦.٤أ |
| `acting` | bool | ✅ | بالوكالة | `.acting` | `type` | `true` ← `acting` |
| `acting_until` | ts | ➖ | — | `.actingUntil` | `end_date` | يوم بغداد |
| `started_at` | ts | ✅ | البداية | `.startedAt` | `start_date` | يوم بغداد |
| `ended_at` / `end_reason` | ts / text | ➖ | النهاية | `.endedAt` / `.endReason` | — | للأرشيف |
| `note` | text | ➖ | — | `.note` | `note` | — |
| `created_by_old_id` | ref:03 | ➖ | — | `.createdById` | `created_by` | ٥.٥ |

**٦.٤أ — منصب القديم ← منصب الجديد** (`org_positions.code` بالهيكل المفعّل؛ `<d>` رمز الإدارة و`<u>` رمز الوحدة بعد المطابقة بـ01/02):

| القديم | على وحدة | على الإدارة (بلا وحدة) |
|---|---|---|
| `DIRECTOR` | `<u>_head` (رئيس وحدة، رتبة 60) | `<d>_manager` (مدير إدارة، 80 — وللإدارة العامة 90) |
| `DEPUTY` | `<u>_deputy` (55) | `<d>_deputy` (75 / 85) |
| `MEMBER` | `<u>_member` (20، أكثر من شخص) | ❌ ماكو منصب عضو على الإدارة ← `E_ORG_NO_POSITION` «عضو على إدارة «{d}» بلا وحدة — بالجديد العضو لازم بوحدة؛ حدد الوحدة بعمود unit_old_id» |

**الفحص:**
- المنصب مو موجود (الرمز ما انلگى بالهيكل المفعّل) ← `E_ORG_NO_POSITION`.
- `single_holder = NOT org_positions.allows_multiple`. المنصب الفردي ماسكه واحد ثاني بالجديد (تعيين ساري) ← `E_POSITION_TAKEN` «منصب «{position}» ماسكه {holder} بالجديد — ما نبدّل أحد؛ أنهِ تعيينه أول إذا تريد». ما نلغي تعيين أحد.
- نفس الموظف ونفس المنصب ساري ← يتربط بالـmap بلا تكرار.
- موظف شغال ماله أي تعيين live ← تنبيه بتقرير الملف 03: `W_NO_POSITION` «{name} بلا منصب — ينطى من صفحة الهيكل (بلا منصب ما ياخذ صلاحيات)».
- العلاوة (`allowanceIQD`) **ما تطلع هنا** (فلوس) — تطلع بملف 05.

**٦.٤ب — الليدر (12-07 بروفة النقل).** القديم يميّز الليدر بعلم `Employee.isLeader` بس (مو منصب)، فبالبروفة كل الفنيين نزلوا `<u>_member` وما ينعرف منو الليدر. القاعدة (٠.٦ — المستورد ما يسوي منصب؛ مكتوبة 12-07 والمستورد يطبقها بجولته الجاية — لحدها العلم محفوظ بـ`legacy_map.data`):
- `MEMBER` و`is_leader = true` (ملف 03) **والوحدة بالجديد بيها منصب رمزه `<u>_leader`** (المالك يضيفه بصفحة الهيكل قبل الاستيراد — ينسمح أكثر من شخص) ← التعيين ينكتب على `<u>_leader` بدل `<u>_member`.
- ماكو `<u>_leader` ← يبقى `<u>_member` + `W_LEADER_NO_POSITION` «{name} ليدر بالقديم بس وحدته ما بيها منصب ليدر — ضيف منصب برمز {u}_leader وعيد الرفع، لو خليه عضو» + قائمة «ليدرية بلا منصب ليدر» بالتقرير.
- التكرار: الموظف اللي انربط `<u>_member` وبعدين انضاف `<u>_leader` ← ما نلغي تعيين أحد (٠.٤)؛ تنبيه بس ويبدّله المالك.

### 05_employee_salaries.csv — الرواتب 🔒 للمالك · النمط I
المصدر `"Employee".salary` + `"CostEmployee"` + مجموع `"OrgAssignment".allowanceIQD` الساري. صف لكل موظف.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | = معرّف الموظف | `Employee.id` | — | — |
| `employee_old_id` | ref:03 | ✅ | — | `Employee.id` | `payroll_salaries.account_id` | — |
| `salary` | money | ➖ | الراتب | `Employee.salary` | `payroll_salaries.amount` | >0 وإلا ماكو راتب (تنبيه) |
| `cost_salary` | money | ➖ | الراتب بصفحة التكاليف | `CostEmployee.salary` | — | يختلف عن `salary` ← `W_SALARY_TWO_VALUES` «راتب {name} بالقديم رقمين ({a} و{b}) — انكتب {a}، راجعه» |
| `base_salary` | money | ➖ | الأساسي بالتكاليف | `CostEmployee.baseSalary` | — | للعرض |
| `cost_kind` | enum(EARNER, ADMIN, BOOKING_ADMIN) | ➖ | نوع الكلفة | `CostEmployee.kind` | `payroll_profiles.kind` | حروف صغيرة |
| `cost_shift` | enum | ➖ | — | `CostEmployee.shift` | `payroll_profiles.shift` | ٥.٥ب |
| `hours_per_day` | num | ➖ | — | `.hoursPerDay` | `payroll_profiles.hours_per_day` | 1–16 |
| `days_per_month` | num | ➖ | — | `.daysPerMonth` | `.days_per_month` | 1–31 |
| `daily_target` | money | ➖ | الهدف اليومي | `.dailyTarget` | `.daily_target` | 0 ← `NULL` |
| `leave_days` | num | ➖ | — | `.leaveDays` | — | للعرض |
| `position_allowance` | money | ➖ | علاوة المنصب | مجموع `OrgAssignment.allowanceIQD` الساري | — | >0 ← (12-07 بروفة النقل: 675,000 بالشهر چانت تنترك) `payroll_adjustments(kind='bonus', reason='علاوة منصب من النظام القديم (شهرية)')` لكشف شهر النقل بنفس المبلغ + `W_ALLOWANCE_MONTHLY` وقائمة للمالك (الأشهر الجاية يدوي لحد ما يتقرر مكانها). موجودة لنفس الشهر ← ما تتكرر. الكتابة انرفضت (الكشف مقفول) ← `W_ALLOWANCE_NO_HOME` |

**القواعد:** `payroll_salaries`: `valid_from` = أول يوم من شهر `as_of` (قيد: يوم 1)، `reason` = «الراتب من النظام القديم (avg)»، `created_by` = المالك. إذا الموظف عنده راتب ساري بالجديد: نفس الرقم ← ينترك؛ رقم غير ← **ما نغيّره** + `W_SALARY_DIFFERS` «راتب {name} بالجديد {new} وبالقديم {old} — صحّحه بصفحة الرواتب إذا لازم». `payroll_profiles` U (مسموح يتحدث).

### 06_payroll_config.csv 🔒 · النمط U — صف واحد (أو ولا صف إذا القديم ما بي `CostConfig` ولا `MoneySplitConfig` — 12-07)
| المفتاح | النوع | لازم | المصدر | الهدف |
|---|---|---|---|---|
| `old_id` | text | ✅ | ثابت `config` | — |
| `margin_pct` | num | ✅ | `CostConfig.marginPct` | `payroll_config.margin_pct` |
| `leader_pct` | num | ✅ | `MoneySplitConfig.statsLeaderPct` | `payroll_config.leader_pct` |
| `tech_pct` | num | ✅ | `.statsTechPct` | `payroll_config.tech_pct` |
| `noleader_pct` | num | ✅ | `.statsNoLeaderTechPct` | `payroll_config.noleader_pct` |
| `revenue_leader_pct` / `revenue_tech_pct` / `revenue_tech_each` | num/bool | ➖ | `.revenue*` | — (للعرض؛ ماكو مقابل) |
| `shift_targets` | json | ➖ | `CostConfig.shiftTargets` | — (للعرض) |

### 07_payroll_fixed_costs.csv 🔒 · النمط I
المصدر `"CostExpense"`. `scope`: **live** = صفوف آخر شهر مسجّل (`max(month)`)، الباقي **history**.

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `month` | text `YYYY-MM` | ✅ | `.month` | `payroll_fixed_costs.valid_from` | أول يوم من الشهر |
| `kind` | text | ✅ | `.kind` | `name_ar` | 2–80 |
| `amount` | money | ✅ | `.amount` | `amount` | >0 |
| `note` | text | ➖ | `.note` | `reason` | فاضي ← «كلفة ثابتة من النظام القديم» |

### 08_payroll_downtime.csv 🔒 · النمط I
المصدر `"DowntimePeriod"` (كلها).
| المفتاح | النوع | لازم | المصدر | الهدف |
|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — |
| `start_date` / `end_date` | date | ✅ | `.startDate`/`.endDate` | `payroll_downtime.start_date/end_date` (≤366 يوم) |
| `reason` | text | ✅ | `.reason` | `reason` (≥3) |
| `created_by_old_id` | ref:03 | ➖ | `.createdById` | `created_by` |

### 09_skills.csv — المهارات · النمط U
المصدر `"Skill"`. الهدف `settings_items(kind='skills')`.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `Skill.id` | — | — |
| `name` | text | ✅ | المهارة | `.name` | `name_ar` | 2–80 |
| `service_old_id` | ref:12 | ➖ | خدمتها بالقديم | `.serviceId` | — | ينحفظ بالـmap؛ ربط المهارة بالخدمة بالجديد (`services.skills`) يسويه المالك |
| `category` / `description` | text | ➖ | — | `.category`/`.description` | — | للعرض |

**القاعدة:** مطابقة بالاسم ويا `settings_items` (kind `skills`) الفعالة. ما لگى ← ينشئ بند (`code` = `avg_` + أول 8 حروف من `sha1(old_id)` hex) + تنبيه `W_CREATED_SETTING` «انضافت مهارة «{name}»». (المهارات قائمة مرجعية مو هيكل — ٠.٦ ما تشملها.)

### 10_employee_skills.csv · النمط U
المصدر `"EmployeeSkill"`. الهدف `employee_skills` (مفتاحها الموظف+المهارة).
| المفتاح | النوع | لازم | المصدر | الهدف |
|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `account_id` |
| `skill_old_id` | ref:09 | ✅ | `.skillId` | `skill_id` |
| `can_perform` | bool | ✅ | `.canPerform` | `can_perform` |
| `created_at` | ts | ➖ | `.createdAt` | `set_at` |
`set_by` = المالك؛ `note` = «من النظام القديم».

### 11_remote_plans.csv 🔒 · النمط I
المصدر `"RemoteHoursPlan"` (أجر الساعة = فلوس ← للمالك).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `employeeId` | — | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `remote_plans.account_id` | — |
| `target_hours` | int | ✅ | `.targetHours` | `required_hours` | 1–744 |
| `hourly_rate` | money | ✅ | `.hourlyRateIQD` | `hourly_rate` | ≥0 |
| `set_at` | ts | ➖ | `.setAt` | — | — |
`valid_from` = أول شهر `as_of`، `reason` = «خطة العمل عن بعد من النظام القديم». خطة سارية بالجديد ← تنترك + تنبيه.

### 12_services.csv — الخدمات · النمط M
المصدر `"Service"`. **الخدمات والأسعار ما تنشأ من الاستيراد** — قاعدة الخدمات ٣.٣: «الأسعار الحالية تنطلع من القديم بجدول، دازاي يراجعها ويصححها، وبعدين تندخل بـv2» (`/api/owner/old-prices.xlsx`). الاستيراد يربط بس.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `Service.id` | — | — |
| `name` | text | ✅ | — | `.name` | مطابقة `services.name_ar` | بعد التنظيف ٥.٢ |
| `category` / `division` / `service_kind` | text | ➖ | — | `.category`/`.division`/`.serviceKind` | — | للعرض |
| `sla_hours` / `min_photos` / `requires_device_info` | int/int/bool | ➖ | — | نفس الاسم | — | للمقارنة: يختلف عن الجديد ← تنبيه |
| `v2_service_code` | text | ☑️ | رمز الخدمة بالجديد | المصدّر يخليه فاضي | `services.code` | **المالك يعبيه** إذا الاسم مختلف |

**الفحص:** يطابق بـ`v2_service_code` أول، وإلا بالاسم (الفعالة). ما طابق ← `E_SERVICE_UNMAPPED` «الخدمة «{name}» ما إلها مقابل بالجديد — اكتب رمزها بعمود v2_service_code، أو ضيفها بصفحة الخدمات وعيد الفحص». الحجوزات والعقود اللي تحتاجها تتأثر (تنبيه بيها).

### 13_service_prices_old.csv — أسعار القديم ← بنود الخدمات · النمط U
المصدر: `ServiceInvoiceOption`، `NetworkPriceItem`، `DecorRate`، `SystemPriceCatalog`، `StandardPrice`، `ServiceInvoiceRule`.
**قرار دازاي 12-10 («أسحبها من أسعار القديم»):** البند اللي إله خدمة بالجديد يصير بند سعر (`service_price_items` + `service_prices` من يوم النقل، السبب «من أسعار القديم — راجعه»):
- `ServiceInvoiceOption` و`DecorRate`: بالوحدة، بخدمتها (`service_old_id`).
- `SystemPriceCatalog`: بالوحدة، الخدمة من اسم المنظومة (`details.systemName`؛ «منظومة الصوت» ← «انظمة الصوت»). ما طابق ← `E_SERVICE_UNMAPPED`.
- `NetworkPriceItem`: بخدمة الشبكات — `FLAT` بالوحدة · `TIERED` مقطوع + زيادة (`base_extra`) · `BRACKET` سعر الوحدة حسب الكمية (`volume`).
- سعر أقل من 250 (مثل «1» بالكتالوج) = مو سعر ← أرشيف + `W_PRICE_PLACEHOLDER`. `StandardPrice` و`ServiceInvoiceRule` وغير الفعال ← أرشيف.
- النقل الثاني ما يكتب فوگ البند (السعر صار يتدار بـv2) — إذا تغيّر بالقديم `W_PRICE_MANAGED`.
| المفتاح | النوع | لازم | المعنى |
|---|---|---|---|
| `old_id` | text | ✅ | `<Table>:<id أو key>` |
| `table` | text | ✅ | جدول المصدر |
| `service_old_id` | ref:12 | ➖ | الخدمة |
| `label` / `unit` | text | ➖ | البند والوحدة |
| `mode` | text | ➖ | النمط القديم (`FLAT`…) |
| `price` / `included_qty` / `extra_per_unit` | money/num/money | ➖ | — |
| `details` | json | ➖ | الشرائح وباقي الأعمدة |
| `active` | bool | ➖ | — |

### 14_service_standard_times.csv · النمط I
`"ServiceStandardTime"` ← `eval_standard_times` (`service_id` من 12، `minutes` 1–1440، `reason` = «الوقت القياسي من النظام القديم»، `set_by` = `setById` أو المالك). خدمة ما مطابقة ← تنترك + تنبيه.
أعمدة: `old_id` (= serviceId)، `service_old_id` ✅، `minutes` ✅ int، `set_by_old_id` ➖، `set_at` ➖ ts.

### 15_customers.csv — الزبائن · النمط U
المصدر `"Customer"` + `"VipCustomer"` (آخر صف لكل زبون). الهدف `customers`.

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `Customer.id` | — | — |
| `customer_code` | int | ✅ | رقم الزبون القديم | `.customerCode` | `legacy_map.old_code` | `customers.code` ينطى جديد (`CUST-…`) — القديم ينبحث بيه (٥.٦) |
| `kind` | enum(person, org) | ➖ | شخص لو جهة | (12-07) المصدّر **يقترح `org`** إذا بالاسم كلمة جهة (القائمة تحت)، وإلا فاضي | `customers.kind` | فاضي ← `person` إذا الاسم 4 كلمات+ وما يبدي بكلمة جهة؛ وإلا **`org`** + `W_CUSTOMER_AS_ORG` (12-07، چان `E_NAME_4`). `person` صريح ويا اسم مو رباعي ← `E_NAME_4`. المالك يبدّل للصح |
| `name` | text | ✅ | الاسم | `.name` | `name` | ٥.٢ (2–160) |
| `contact_name` | text | ➖ | اسم المسؤول (للجهة) | فاضي (القديم ما بيه مسؤول — ما نخترع) | `contact_name` | (12-07) `org` وهو فاضي ← «المسؤول» + `W_ORG_NO_CONTACT` (چان `E_REQUIRED`). المالك يكتب اسم الشخص بالملف لو من صفحة الزبون |
| `phone` | phone | ✅ | — | `.phone` | `phone` | ٥.١. موجود بالجديد بزبون ثاني ← **يربط بيه** (ما يكرر) + `W_CUSTOMER_LINKED` |
| `phone2` | phone | ➖ | — | — | `phone2` | — |
| `location` | text | ➖ | العنوان المكتوب | `.location` | `address_text` | ≤300 (أطول ← يتقص والكامل بالملاحظات + تنبيه) |
| `location_url` | text | ➖ | رابط الخريطة | `.locationUrl` | `notes` | يتضاف سطر «الموقع: …» |
| `lat` / `lng` | num | ➖ | — | `COALESCE(lat, mapLatitude)`… | — | ينحفظ بالـmap؛ (`customers` ماكو بيه إحداثيات) |
| `position` | text | ➖ | منصب الزبون | `.position` | — | للعرض |
| `vip` | bool | ✅ | VIP | وجود صف بـ`VipCustomer` | `vip` | — |
| `vip_title` | text | ➖ | لقبه | `VipCustomer.customerPosition` | `vip_title` | 2–120 |
| `vip_note` | text | ➖ | — | `VipCustomer.note`/`.requestSummary` | `notes` | — |
| `false_claim_count` | int | ➖ | ادعاءات كاذبة | `.falseClaimCount` | `notes` | >0 ← سطر بالملاحظات |
| `created_at` | ts | ➖ | — | `.createdAt` | `created_at` | — |

**اقتراح الجهة بالمصدّر (12-07 بروفة النقل — 7 من 12 زبون انرفضوا `E_NAME_4` وجرّوا وياهم 15 حجز وكادرهم ومراحلهم وتقاريرهم وصورهم وشكاويهم):** كلمة من اسم الزبون، بعد شيل «ال» وتوحيد أ/إ/آ←ا وى←ي وه←ة بالآخر، وحدة من: شركة، شركات، مؤسسة، مجموعة، وكالة، مكتب، مكتبة، مركز، مجمع، مدرسة، ثانوية، اعدادية، متوسطة، ابتدائية، جامعة، كلية، معهد، اكاديمية، مطعم، مطاعم، كافية، مقهي، فندق، صيدلية، مختبر، مختبرات، مستشفي، مستوصف، عيادة، معرض، محل، محلات، اسواق، سوق، ماركت، سوبرماركت، هايبرماركت، مول، مخبز، افران، معمل، مصنع، مصرف، بنك، وزارة، مديرية، دائرة، منظمة، جمعية، نقابة، سفارة، قنصلية، مسجد، حسينية، كنيسة، قاعة، عمارة، بناية، مخزن، مستودع، ورشة، كراج، مولدة، مزرعة، صالون، استوديو، محطة (`avg:migexport/sqlhelp.go orgWords`). كلمات تصير اسم شخص (جامع، روضة، نادي…) **مو بالقائمة** — الغلط على شخص أسوأ من جهة ما انلگت (المستورد يلحقها بالقاعدة فوگ). ملف 16 (زبائن الـGPS) أشخاص بالاسم الثلاثي — ما ينطبق عليه.
**هاتف مو صحيح** (`E_PHONE`، مثل `078012`): بيانات — المالك يصحّحه بالإكسل ويرفع الملف مرة ثانية (القائمة ٧.٧).

**القواعد:** المحافظة والقضاء (`governorate_code`…) تبقى فاضية — القديم نص حر، ما نخمن. `notes` ≤1000. **الدمج ما يصير تلقائي** (`MIGRATION-PLAN` ١): زبونين بالقديم صاروا نفس الهاتف بعد التوحيد ← الأول ينشئ والثاني ينربط بيه + `W_DUPLICATE_PHONE` بالتقرير (طلب دمج يدوي إذا لازم).
**التحديث (U):** `name`، `kind`، `contact_name`، `phone2`، `address_text`، `notes`، `vip`، `vip_title` — للزبائن اللي سواهم الاستيراد بس (المربوط بزبون موجود ما يتغير).

### 16_gps_customers.csv — زبائن الـGPS · النمط U
المصدر `"GpsCustomer"`. **نفس جدول `customers`** — ينربط بالهاتف بزبون موجود، وإلا ينشئ.

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | `legacy_map(entity='gps_customer')` | — |
| `full_name` / `father_name` / `grandfather_name` | text | ☑️ | `.fullName`/`.fatherName`/`.grandfatherName` | `customers.name` | تنجمع بمسافة؛ أقل من 4 كلمات ← `E_NAME_4` |
| `phone` | phone | ✅ | `.phone` | `phone` | ٥.١ |
| `address` / `governorate` | text | ➖ | `.address`/`.governorate` | `address_text` | — |
| `id_card_front_file_old_id`، `id_card_back_file_old_id`، `residence_front_file_old_id`، `residence_back_file_old_id` | file | ➖ | `.idCard*Url`/`.residenceCard*Url` | أرشيف (`legacy`/`id_card`) | ٤ — مستمسكات حساسة: تنحفظ بالأرشيف للمالك بس |
| `created_at` | ts | ➖ | `.createdAt` | — | — |

### 17_suppliers.csv — الموردين · النمط U
المصدر `"Supplier"` (`kind=company`) + `"TechSupplier"` (`kind=technician`). `old_id` = `Supplier:<id>` أو `TechSupplier:<id>`.

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | — | — |
| `kind` | enum(company, technician) | ✅ | من الجدول | `suppliers.kind` | — |
| `name` | text | ✅ | `.companyName` | `name_ar` | 2–120؛ مكرر (حروف صغيرة) ← ينربط |
| `owner_name` | text | ➖ | `.ownerName` | `contact` | ≤120 |
| `phone` | text | ➖ | `.phone` | `phone` | ٥.١ (قيد الموردين) |
| `address` / `location_url` | text | ➖ | `.address`/`.locationUrl` | `address` (≤300) / `notes` | — |
| `specialty` / `trader_types` | text/list | ➖ | `TechSupplier.specialty` / `Supplier.traderTypes` | `notes` | — |
| `is_material_supplier` / `is_contractor` / `is_competitor` | bool | ➖ | نفس الأسماء | `notes` | `is_competitor=true` ← **ما ينشئ مورد** (منافس مو مورد) ← أرشيف |
| `notes` | text | ➖ | `.notes` | `notes` | — |
| `created_at` | ts | ➖ | — | `created_at` | — |
`status = 'active'` (كان شغال ويانا)، `created_by` = `createdById` أو المالك، `decided_at` = وقت الاستيراد.

### 18_supplier_contacts.csv · النمط I
`"SupplierContact"` ← `supplier_contacts(supplier_id, note = kind + ': ' + note, by_id, at)`. أعمدة: `old_id`، `supplier_old_id` ✅ ref:17 (من `supplierKind`+`supplierId`)، `kind` ✅، `note` ➖، `by_old_id` ➖، `at` ✅ ts.
`"SupplierRating"` ← **أرشيف** (تقييم الجديد مربوط بطلب شراء بخمس درجات — ما يطابق): يطلع بنفس الملف بـ`scope=history` و`kind = 'RATING'` و`value`.

### 19_stock_products.csv — المواد والمنتجات · النمط U
المصدر `"Material"` (مواد المخزن ويا الرصيد) + `"Product"` (كتالوج العروض والمشتريات). `old_id` = `Material:<id>` أو `Product:<id>`.

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | — | — |
| `code` | text | ➖ | `Material.code` | `stock_products.code` | يطابق `^[A-Za-z0-9][A-Za-z0-9_.-]{1,40}$` وما مستعمل ← ينستعمل؛ وإلا `M-`/`P-` + أول 10 حروف أرقام/لاتيني من `old_id` + تنبيه |
| `name` | text | ✅ | `.name` | `name_ar` | 2–160 |
| `model` | text | ➖ | `Product.modelName` | `model` | ≤80 |
| `unit` | text | ➖ | `Product.unit` | `unit_label` | فاضي ← `قطعة` (افتراضي الجديد) |
| `specs` | text | ➖ | `Product.specs` | `specs` | ≤4000 |
| `sell_price` | money | ➖ | `Material.sellPrice` / `Product.defaultPrice` | `default_price` | ≥0 |
| `wholesale_price` | money | ➖ | `.wholesalePrice` | — | يروح ملف 20 كـ`unit_cost` |
| `profit_per_unit` | money | ➖ | `Material.profitPerUnit` | — | للعرض |
| `image_file_old_id` | file | ➖ | `Product.imageBase64` | `image_id` | ٤ |
| `service_text` / `source` / `availability` | text | ➖ | `Product.*` | — | للعرض |
`min_qty = 0`، `created_by` = المالك. نفس الاسم بين `Material` و`Product` ← منتجين (ما ندمج تلقائي) + تنبيه.

### 20_stock_balances.csv — رصيد المخزن · النمط B
صف لكل `Material` عنده `stockQty`. الهدف: حركة `stock_moves` بموقع `main` (المخزن الرئيسي).

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `Material:<id>` | — | — |
| `product_old_id` | ref:19 | ✅ | — | `product_id` | — |
| `qty` | num | ✅ | `Material.stockQty` | `qty` | الفرق عن اللي دخّله الاستيراد قبل |
| `counted_at` | ts | ➖ | `.stockCountedAt` | `reason` | — |
| `counted_by_old_id` | ref:03 | ➖ | `.stockCountedById` | `by_id` | ٥.٥ |
| `unit_cost` | money | ➖ | `.wholesalePrice` | `unit_cost` | — |
**القاعدة:** `kind='adjust'`، `target='other'`، `ref` = «افتتاح من النظام القديم»، `reason` = «رصيد افتتاحي — جرد القديم {counted_at}». التكرار يكتب **الفرق بس** (رصيد الملف − مجموع حركات الاستيراد السابقة لنفس المادة)، والفرق صفر = ماكو حركة. سالب ← `E_STOCK_NEGATIVE`.

### 21_tool_items.csv — العُدد (الأنواع) · النمط U
المصدر: `"PersonalToolTemplateItem"` + `"OnDemandTool"` + `"TeamInventoryToolCatalog"` (اتحاد بالاسم بعد التنظيف). الهدف `tool_items`.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `<Table>:<id>` | — | الاسم المكرر بين الجداول ← صف واحد، والباقي ينربطون بيه بـ`also_old_ids` |
| `also_old_ids` | list | ➖ | — | — | — |
| `name` | text | ✅ | `.name` | `name_ar` | 2–120 |
| `in_template` | bool | ✅ | موجود بقالب العدة الشخصية | — | ينفع للمالك لما يحط «العدة القياسية» (`tool_standard`) — **ما تنكتب تلقائي** لأنها بالجديد حسب نوع المنصب |
| `store_total` / `store_available` | int | ➖ | `OnDemandTool.totalQuantity`/`.availableQuantity` | `tool_moves` | `adjust` = `store_available`، `reason` = «رصيد افتتاحي من القديم» (نمط B مثل 20) |
| `barcode` | text | ➖ | `OnDemandTool.barcode` | — | للعرض |
`code` = `avg_` + أول 8 من `sha1(old_id)`.

### 22_tool_personal.csv — العدة الشخصية · النمط U
المصدر `"PersonalTool"` مجمّعة بالموظف + اسم الأداة. الهدف `tool_personal(account_id, tool_id, qty)`.
أعمدة: `old_id` (= `employeeId:tool name`)، `employee_old_id` ✅، `tool_old_id` ✅ ref:21 (مطابقة بالاسم)، `qty` ✅ int (عدد الصفوف، 1–100)، `statuses` list (`AVAILABLE`/`CHECKED_OUT`/`DAMAGED`)، `barcodes` list. `DAMAGED` ← تنبيه «عدة {name} عاطلة بالقديم».

### 23_tool_custody.csv — عهدة العُدد المفتوحة · النمط I
المصدر `"ToolRequest"` لأدوات `OnDemandTool`: **live** = `status='APPROVED'` و`takenAt` موجود و`returnedAt` فاضي؛ الباقي **history**.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `tool_custody.account_id` | — |
| `tool_old_id` | ref:21 | ✅ | `.toolId` | `tool_id` | — |
| `taken_at` | ts | ✅ | `.takenAt` | `taken_at` | — |
| `status_old` | text | ✅ | `.status` | — | — |
| `return_requested_at` | ts | ➖ | `.returnRequestedAt` | `status` | موجود ← `returning`، وإلا `out` |
| `return_photo_file_old_id` | file | ➖ | `.returnPhoto` | `photo_id` | — |
| `reason` / `description` | text | ➖ | — | — | أرشيف |
**القاعدة:** القديم ما بيه «وقت إرجاع» ← `due_at` = `as_of` + 7 أيام + تنبيه `W_DEFAULT_DUE` «عهدة {tool} عند {name} بلا موعد إرجاع بالقديم — انحط أسبوع». (قيد `due_at > taken_at`.) ما يكتب حركة مخزن (الرصيد بـ21 هو المتوفر).

### 24_vehicles.csv — السيارات · النمط U
`"Vehicle"` ← `fleet_vehicles`.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `name` | text | ✅ | `.name` | `name` | 2–80 |
| `plate` | text | ✅ | `.plateNumber` | `plate` | 2–20؛ مكرر (بلا مسافات، حروف كبيرة) ← ينربط |
| `model` / `year` | text/int | ➖ | `.model`/`.year` | `model`/`year` | 1980–2100 |
| `fuel` | text | ➖ | `.fuelType` | `fuel` | `بنزين/petrol`←`petrol`، `ديزل/كاز/gasoil/diesel`←`diesel`، `هايبرد`←`hybrid`، `كهرباء`←`electric`، `غاز`←`gas`؛ غيرها ← فاضي + تنبيه |
| `odometer` | int | ✅ | `.currentOdometer` | `odometer` | 0–3,000,000 |
| `active` | bool | ✅ | `.isActive` | `active` | `false` ← `reason` = «موقفة بالنظام القديم» |
| `color` / `type` / `chassis_number` / `engine_number` / `condition` | text | ➖ | نفس الأسماء | — | ينحفظ بالـmap |

### 25_vehicle_documents.csv · النمط U
`"VehicleDocument"` ← `fleet_documents`. أعمدة: `old_id`، `vehicle_old_id` ✅، `document_type` ✅ (`INSURANCE`←`insurance`، `ANNUAL_LICENSE`←`registration`، `INSPECTION`←`inspection`، `OTHER`←`other`)، `document_number` ➖ (← `label`، ≤80)، `issue_date` ➖ date، `expiry_date` ☑️ date (← `expires_on`؛ **فاضي ← أرشيف** لأن الجديد يحتاجه)، `file_old_id` ➖ (أرشيف)، `notes` ➖ (← `note`).

### 26_vehicle_logs.csv — الوقود والزيت والصيانة · النمط I
`"VehicleLog"`. `scope`: **live** = آخر 12 شهر للسيارات الفعالة؛ الباقي history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `vehicle_old_id` | ref:24 | ✅ | `.vehicleId` | `vehicle_id` | — |
| `type` | text | ✅ | `.type` | `kind` | `FUEL`←`fuel`، `OIL_CHANGE`←`oil`، `MAINTENANCE`←`maintenance`، `CLEANING`←`cleaning`، `TIRE`/`OTHER`←`maintenance` + النوع بالملاحظة |
| `performed_at` | ts | ✅ | `.performedAt` | `at` | — |
| `cost` | money | ➖ | `.cost` | `cost` | فاضي ← 0 (الجديد يقبل 0) + تنبيه للوقود |
| `odometer` / `next_due_odometer` | int | ➖ | `.odometer`/`.nextDueOdometer` | `odometer`/`next_km` | `next_*` للزيت والصيانة بس |
| `next_due_at` | ts | ➖ | `.nextDueAt` | `next_on` | يوم بغداد |
| `liters` | num | ➖ | `.liters` | `liters` | >0 |
| `station` / `receipt_no` | text | ➖ | `.stationName`/`.receiptNumber` | `station`/`receipt_no` | ≤120 / ≤60 |
| `receipt_file_old_id` | file | ➖ | `.receiptPhotoBase64` | `receipt_id` | `fleet`/`fuel_receipt` |
| `notes` | text | ➖ | `.notes` | `note` | — |
| `recorded_by_old_id` | ref:03 | ➖ | `COALESCE(filledByEmployeeId, recordedById)` | `by_id` | ٥.٥ |

### 27_vehicle_parts.csv · النمط I
`"VehiclePart"`: **live** = `replacedAt` فاضي. أعمدة: `old_id`، `scope`، `vehicle_old_id` ✅، `part_type` ✅ (← `name` 2–60)، `installed_at` ✅ ts (← `installed_on` يوم بغداد)، `installed_odometer` ✅ (← `installed_km`)، `life_km` ➖ (100–1,000,000؛ برّا ← فاضي + تنبيه)، `life_months` ➖ (1–240)، `cost` ➖ money، `notes` ➖، `replaced_at` ➖.

### 28_vehicle_missions.csv — المشاوير · النمط I
`"VehicleMission"`: **live** = `status='IN_PROGRESS'` (← `open`) أو انتهى خلال آخر 3 أشهر (← `done`)؛ الباقي history.
أعمدة: `old_id`، `scope`، `vehicle_old_id` ✅، `driver_old_id` ✅ ref:03، `purpose` ✅ (3–200)، `destination` ✅ (2–200)، `started_at` ✅ ts، `ended_at` ➖ ts، `start_odometer` ✅، `end_odometer` ☑️ (لازم للمنتهي؛ ≥ البداية والفرق ≤2000 وإلا `E_TRIP_KM`)، `status` ✅ (`IN_PROGRESS`/`COMPLETED`/غيرها ← history)، `notes` ➖. `code` = `TRIP-…` جديد، `started_by` = السائق.

### 29_vehicle_incidents.csv · النمط I
`"VehicleIncident"`: **live** = `status='OPEN'`. أعمدة: `old_id`، `scope`، `vehicle_old_id` ✅، `type` ✅ (← `kind`: `ACCIDENT`/`حادث`←`accident`، `DAMAGE`/`ضرر`←`damage`، غيرها ←`fault`)، `description` ✅ (5–2000)، `location` ☑️ (← `place`؛ لازم للحادث)، `driver_old_id` ➖، `people_present` ➖ (← `witnesses` ≤300)، `police_report_number` ➖ (≤60)، `cost`/`repair_cost` ➖ money، `reported_by_old_id` ➖، `created_at` ✅، `attachment_file_old_ids` ➖ list (← `fleet_incident_photos`).

### 30_vehicle_reservations.csv · النمط I
`"VehicleBooking"`: **live** = `status IN ('PENDING','APPROVED')` و`endAt ≥ as_of`. أعمدة: `old_id`، `scope`، `vehicle_old_id` ✅، `requested_by_old_id` ✅، `purpose` ✅، `start_at`/`end_at` ✅ ts، `status` ✅ (← `pending`/`approved`)، `approved_by_old_id` ➖ (← `decided_by`)، `decided_at` ➖، `rejection_reason` ➖. `code` جديد `RSV-…`.

### 31_vehicle_daily.csv — تقييم السيارة اليومي والغسل · النمط I
`"VehicleDailyRating"` + `"VehicleWashLog"` لشهر `eval_month` (يدخل بالتقييم)؛ الأقدم history.
| المفتاح | النوع | المصدر | الهدف |
|---|---|---|---|
| `old_id` | text ✅ | `VehicleDailyRating:<id>` أو `VehicleWashLog:<id>` | — |
| `scope` | enum ✅ | — | — |
| `vehicle_old_id` | ref:24 ✅ | `.vehicleId` | `vehicle_id` |
| `day` | date ✅ | `.ratedDate` / `.washDate` | `day` |
| `exterior_clean`، `exterior_condition`، `tires`، `glass`، `lights`، `technical`، `interior_clean`، `seats`، `interior_dirt`، `smell` | int ➖ | `exteriorClean`، `exteriorCondition`، `tireCondition`، `glassClean`، `lightsCondition`، `technicalFaults`، `interiorClean`، `seatsCondition`، `interiorDirt`، `smell` | `fleet_ratings.scores` (نفس رموز `fleet.Items`)؛ `score` يحسبه `fleet.Score` |
| `wash` | int ➖ | `.wash` | — (الغسل من `VehicleWashLog`) |
| `fault_description` | text ➖ | `.faultDescription` | `fault` |
| `by_old_id` | ref:03 ➖ | `.recordedById` / `.employeeId` | `by_id` |
| `is_wash` | bool ✅ | من الجدول | `true` ← `fleet_washes(vehicle_id, day, by_id)` |
قيمة برّا مدى الجديد ← البند يتشال + تنبيه (ما نحوّل المقياس).

### 32_gps_sims.csv — الشرائح · النمط U
`"SimCard"` ← `gps_sims`. أعمدة: `old_id`، `sim_number` ✅ phone (← `number`، ٥.١)، `iccid` ➖ (10–22 رقم)، `operator` ✅ (`ZAIN/ASIACELL/KOREK/OTHER` ← حروف صغيرة)، `status` ✅ (`AVAILABLE`←`available`، `IN_USE`←`in_use`، `NEEDS_BURN`←`needs_burn`، `BURNED`←`burned`)، `customer_old_id` ➖ ref:16/15، `assigned_at`/`released_at`/`burned_at` ➖ ts، `notes` ➖، `created_at` ➖. `created_by` = المالك.

### 33_gps_devices.csv — أجهزة واشتراكات الـGPS · النمط U
`"GpsDeviceRequest"` ← `gps_devices`. `scope`: **live** = `status <> 'REJECTED'`؛ المرفوض history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `customer_old_id` | ref:16 | ✅ | `.customerId` (`GpsCustomer`) | `customer_id` | عبر `legacy_map(gps_customer)` |
| `sold_by_old_id` | ref:03 | ✅ | `.employeeId` | `sold_by` | ٥.٥ |
| `handled_by_old_id` | ref:03 | ➖ | `.adminId` / `.assignedTechnicianId` | `handled_by` | — |
| `purchase_type` | enum(DEVICE_SIM, DEVICE_ONLY) | ✅ | `.purchaseType` | `kind` | حروف صغيرة |
| `subscription_type` | enum(THREE_MONTHS, SIX_MONTHS, YEARLY) | ✅ | `.subscriptionType` | `plan` | `m3`/`m6`/`y1` |
| `status` | enum | ✅ | `.status` + الأعلام | `status` | `isDelivered`←`delivered`؛ `isActivated`←`activated`؛ `isChecked`←`checked`؛ `PENDING/APPROVED`←`new`؛ `REJECTED`← history |
| `gps_number` | text | ➖ | `.gpsNumber` | `device_no` | 3–40؛ مكرر بجهاز فعال ← `E_DEVICE_NO_TAKEN` |
| `sim_old_id` | ref:32 | ➖ | `.simCardId` | `sim_id` | الشريحة مربوطة بجهاز ثاني ← `E_SIM_TAKEN` |
| `subscription_start` / `subscription_end` | ts | ➖ | `.subscriptionStart`/`.subscriptionEnd` | `sub_start`/`sub_end` | يوم بغداد |
| `subscription_status` | enum(ACTIVE, EXPIRED, CANCELLED) | ✅ | `.subscriptionStatus` | — | `CANCELLED` ← `status='cancelled'` + `cancel_reason` = «ملغي بالنظام القديم» |
| `notes` | text | ➖ | `.notes` | `note` | — |
| `invoice_file_old_id` | file | ➖ | `.invoicePhotoUrl` | أرشيف | — |
| `residence_card_number` | text | ➖ | — | أرشيف | — |
| `credentials_message` | text | ➖ | — | **ما ينحفظ** | (مراجعة الأمان 12-07) يوزر/باسورد منصة التتبع للزبون — كلمات السر ما تنتقل (٠.٢): المصدّر يطلّعه فاضي دايماً، والمستورد ما يكتبه بالأرشيف حتى لو تصدير قديم طلّعه |
| `delivered_at` / `activation_date` / `created_at` | ts | ➖ | — | `created_at` | — |
`code` = `GPS-…` جديد. `"CustomerGpsInfo"` (الجدول البسيط القديم) ← أرشيف بنفس الملف بـ`scope=history` و`old_id = CustomerGpsInfo:<id>`.

### 34_gps_prices.csv · النمط I
`"GpsSubscriptionPrice"` ← `gps_prices`. أعمدة: `old_id`، `subscription_type` ✅ (← `plan`)، `price` ✅ money (>0)، `created_at` ➖. **live** = آخر سعر لكل مدة؛ الأقدم history. `valid_from` = يوم `as_of`، `reason` = «سعر الاشتراك من النظام القديم». سعر ساري بالجديد لنفس المدة: نفس الرقم ← ينترك؛ غير ← تنبيه وما يتبدل.

### 35_gps_renewals.csv · النمط I
`"GpsRenewalRequest"`: **live** = `status='PENDING'`؛ الباقي history (التجديد المعتمد مبين بـ`sub_end` بالجهاز). أعمدة: `old_id`، `scope`، `device_old_id` ✅ ref:33، `requested_by_old_id` ✅، `subscription_type` ✅ (← `plan`)، `price` ➖ money، `new_end_date` ➖ ts، `status` ✅، `created_at` ✅.

### 36_gps_followups.csv · النمط I
`"GpsRenewalFollowUp"` ← `gps_followups` (كلها — تاريخ المتابعة يحسب مهلة الأربعين). أعمدة: `old_id`، `device_old_id` ✅، `outcome` ✅ (`WILL_RENEW/WILL_MOVE/REFUSED/NO_ANSWER` ← حروف صغيرة)، `notes` ➖، `called_by_old_id` ➖، `called_at` ✅ ts، `sub_end` ✅ date (= `subscriptionEnd` للجهاز وقتها — المصدّر يحطه من الجهاز).

### 37_gps_maintenance.csv · النمط I
`"GpsMaintenanceRequest"`: **live** = `PENDING`/`IN_PROGRESS`. القديم مربوط بالزبون مو بالجهاز: المصدّر يحط `device_old_id` إذا الزبون عنده **جهاز واحد** بس، وإلا فاضي ← `E_GPS_DEVICE_AMBIGUOUS` «طلب صيانة GPS لزبون عنده {n} أجهزة — حدد الجهاز بعمود device_old_id». أعمدة: `old_id`، `scope`، `customer_old_id` ✅، `device_old_id` ☑️، `problem_description` ✅ (5–2000)، `status` ✅، `admin_notes` ➖، `requested_by_old_id` ✅، `handled_by_old_id` ➖، `created_at` ✅، `resolved_at` ➖.

### 38_quotations.csv — عروض الأسعار · النمط I
`"Quotation"`. `scope`: **live** = `status IN ('NEW','SENT')` و(`validUntil` فاضي أو ≥ يوم `as_of`)، أو مربوط بمشروع live (ملف 47)؛ الباقي history.

| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `quotation_number` | text | ✅ | `.quotationNumber` | `legacy_map.old_code` | `quotations.code` جديد `QT-YYYY-NNNN` (قيد) |
| `customer_old_id` | ref:15 | ☑️ | المصدّر: زبون القديم بنفس الهاتف بعد التوحيد | `customer_id` | فاضي ← يدوّر بالجديد بالهاتف؛ ما لگى ← `E_QUOTE_NO_CUSTOMER` «عرض {no}: الزبون «{name}» مو مسجل — سجله بملف الزبائن أو اكتب customer_old_id» |
| `customer_name` / `customer_phone` / `customer_address` | text | ➖ | `.customerName`/`.customerPhone`/`.customerAddress` | — | للمطابقة والأرشيف |
| `project_name` | text | ➖ | `.projectName` | `quotation_versions.notes` | — |
| `status` | enum(NEW, SENT, ACCEPTED, REJECTED) | ✅ | `.status` | جدول ٦.٣٨أ | — |
| `grand_total` | money | ✅ | `.grandTotal` | `subtotal` | لازم = مجموع البنود (ملف 39) وإلا `W_TOTAL_MISMATCH` |
| `discount_percent` / `discount_value` | num/money | ➖ | — | `discount_kind`/`discount_value`/`discount` | النسبة >0 ← `pct`؛ وإلا المبلغ >0 ← `amount` |
| `tax_percent` / `tax_value` | num/money | ➖ | — | `tax_pct`/`tax` | — |
| `net_total` | money | ✅ | `.netTotal` | `total` | لازم = المجموع − الخصم + الضريبة (±1 دينار) وإلا تنبيه |
| `terms` | text | ➖ | `.terms` (JSON) | `terms` | البنود سطر سطر (≤10000) |
| `notes` / `duration` | text | ➖ | `.notes`/`.duration` | `notes` | — |
| `valid_until` | date | ➖ | `.validUntil` | `valid_until` | — |
| `created_by_old_id` | ref:03 | ✅ | `.createdByEmployeeId` | `owner_id`، `created_by` | — |
| `created_at` | ts | ✅ | `.createdAt` | `created_at` | — |
| `project_old_id` | ref:47 | ➖ | `.projectId` | `projects.quotation_id` | — |
| `layout` / `cover` / `annex` / `profile` | text/json | ➖ | — | أرشيف | — |

**٦.٣٨أ — الحالة وإعادة التشغيل** (الجديد يبدي العرض `draft` دائماً — `quotations_guard`):
1. `INSERT quotations (status='draft', current_version=1)` + `quotation_versions (number=1, state='draft')` + البنود (ملف 39).
2. `SENT` ← النسخة `state='issued'` (`issued_at` = `created_at`، `issued_by` = المنشئ) والعرض `draft→issued`.
3. `ACCEPTED` (live لأن مشروعه live) ← بعد 2: `issued→accepted`، `decided_at` = وقت الاستيراد.
4. `NEW` ← يبقى `draft`.
5. نسخ القديم (`"QuotationVersion".snapshot`) ← أرشيف بس.
حدث `quotation_events(kind='imported')` وحد لكل عرض.

### 39_quotation_items.csv · النمط I (ويا العرض)
`"QuotationItem"` ← `quotation_lines` بالنسخة 1 (نفس `scope` عرضه).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `quotation_old_id` | ref:38 | ✅ | `.quotationId` | `version_id` | — |
| `sort` | int | ✅ | `.sortIndex` | `sort` | — |
| `product_name` | text | ✅ | `.productName` | `description` | + ` — ` + الموديل + المواصفات؛ 1–300 |
| `model_name` / `specs` / `category` | text | ➖ | — | `description` | — |
| `unit` | text | ➖ | `.unit` | `unit_label` | ≤30 |
| `quantity` | num | ✅ | `.quantity` | `qty` | >0 |
| `unit_price` | money | ✅ | `.unitPrice` | `unit_price` | ≥0 |
| `total_price` | money | ✅ | `.totalPrice` | `total` | ≠ الكمية×السعر ← تنبيه، وينكتب `total_price` كما هو |
| `image_file_old_id` | file | ➖ | `.imageBase64` | أرشيف | — |
`kind = 'manual'` (ماكو ربط مضمون بخدمة أو منتج بالجديد).

### 40_bookings.csv — الحجوزات · النمط I
المصدر `"Booking"`. **أهم ملف.**

**قاعدة `scope` (المصدّر يحسبها):** **live** إذا ماكو `archivedAt` ولا `cancelledAt` ولا `settledLegacyAt`، و:
- `status IN ('PENDING','WAITING','CONFIRMED','IN_PROGRESS','PARTIAL')` (12-07: `WAITING` و`PARTIAL` حالات حقيقية بالقديم — المصدّر چان يحسبهن live والعقد ما ذاكرهن، فالمستورد رفضهن `E_SCOPE_MISMATCH`)، أو
- `status = 'COMPLETED'` و`completedAt ≥ as_of − done_unaudited_days` (90) وفاتورته (`LeaderInvoice`) مو `APPROVED` (يعني بعده بطريق الحسابات)، أو
- عليه آجل مفتوح (ملف 44 live)، أو مشروع live مربوط بيه (ملف 47)، أو شكوى مفتوحة (ملف 66).
**الباقي history** (يروح أرشيف ويطلع بقصة الزبون).

| المفتاح | النوع | لازم | المعنى | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|---|
| `old_id` | text | ✅ | — | `.id` | — | — |
| `scope` | enum | ✅ | — | القاعدة فوگ | — | — |
| `code` | text | ✅ | رقم الحجز القديم | `.code` | `bookings.code` | ينحفظ كما هو إذا `^[A-Za-z0-9-]{1,30}$` وما مستعمل؛ وإلا يبقى الافتراضي `BK-…` والقديم بـ`old_code` |
| `customer_old_id` | ref:15 | ✅ | الزبون | `.customerId` | `customer_id` | الزبون ما انقبل ← `E_REF_REJECTED` «زبون الحجز {code} ما انقبل ({reason})» |
| `booking_type` | enum(REGULAR, MAINTENANCE, INTERNAL, SOLAR, SURVEY, COMPLAINT, DECOR) | ✅ | — | `.bookingType` | `kind_id` | `settings_items(kind='booking_kinds')`: `REGULAR`←`install`، `MAINTENANCE`←`maint`، والباقي (12-07 — القديم بي 7 قيم مو 2) ← نفس القيمة بحروف صغيرة (`internal`، `solar`، `survey`، `complaint`، `decor`). ما انلگى ← `E_SETUP` «نوع الحجز «{v}» مو موجود بقائمة «أنواع الحجز» بالجديد — ضيفه بالقوائم المرجعية برمز {code} وعيد الفحص» |
| `maintenance_type` / `work_type` / `project_speed` | text | ➖ | — | — | `booking_events.data` | — |
| `urgent` | bool | ✅ | مستعجل | `priority='URGENT' OR urgency='ASAP'` | `urgent` | — |
| `status_old` | enum(PENDING, WAITING, CONFIRMED, IN_PROGRESS, PARTIAL, COMPLETED, CANCELLED) | ✅ | الحالة القديمة **كما هي** | `.status` | جدول ٦.٤٠أ | — |
| `waiting_since` / `waiting_kind` / `waiting_note` | ts/text/text | ➖ | بانتظار الزبون | `.waitingSince`/`.waitingKind`/`.waitingNote` | `waiting_since` | — |
| `scheduled_at` | ts | ➖ | الموعد | `.scheduledAt` | `appointment` + `start_min` | يوم بغداد + دقائق |
| `scheduled_end_at` | ts | ➖ | نهاية الموعد | `.scheduledEndAt` | `duration_minutes` | النهاية − البداية (15–720، نفس اليوم)؛ فاضي ← `60` + `W_DEFAULT_DURATION` «مدة الحجز {code} مو مسجلة بالقديم — انحطت ساعة، عدّلها» |
| `shift` | enum | ➖ | — | `.shift` | `shift` | ٥.٥ب؛ فاضي ويا موعد ← من ساعة البداية وحد `bookings_config.shift_split` |
| `address` / `address_description` | text | ➖ | — | `.address`/`.addressDescription` | `address_text` | تنجمع ` — `؛ ≤300 |
| `location_url` / `map_location` | text | ➖ | — | — | `notes` | — |
| `lat` / `lng` | num | ➖ | — | `COALESCE(mapLatitude…)` | `lat`/`lng` | الاثنين أو ولا واحد |
| `notes` / `admin_notes` / `crew_notes` / `project_notes` | text | ➖ | — | — | `notes` | تنجمع بعناوين؛ ≤2000 (الزايد بالحدث) |
| `device_count` / `vehicle_type` | int/text | ➖ | — | `.deviceCount`/`.vehicleType` | نفسها | **الاثنين سوة أو ولا واحد** (`bookings_check6`): واحد بس ← يتشالون ويروحون للملاحظات + تنبيه |
| `service_old_ids` | list | ✅ | الخدمات | `"BookingService".serviceId` (+ `Booking.serviceId` القديم) | `booking_events.data.services` | ٦.٤٠ب |
| `quoted_price` | money | ➖ | السعر المتفق | `.quotedPrice` | `total` | ٦.٤٠ب |
| `amount_collected` / `advance_paid` | money | ➖ | المستلم والعربون | نفس الأسماء | `booking_events.data` | — |
| `invoice_net_total` | money | ➖ | صافي فاتورة الليدر | `LeaderInvoice.netTotal` | `total` (للمنجز) | — |
| `invoice_status` / `external_invoice_no` | text | ➖ | — | `LeaderInvoice.status`/`.externalInvoiceNumber` | `invoice_no` | ≤60 |
| `holder_hint` | enum(bookings, technicians, projects) | ✅ | منو ماسكه | المصدّر: `transferToProjects`←`projects`؛ `handoverToId` موجود وماكو `techDecision` ←`technicians`؛ وإلا `bookings` | `holder` | — |
| `accepted_at`، `materials_ready_at`، `departed_at`، `arrived_at`، `started_at`، `completed_at` | ts | ➖ | أوقات المراحل | الأعمدة بنفس الاسم | `booking_stages` | ٦.٤٠أ (احتياط إذا ماكو صف بـ42) |
| `work_stopped_at` / `work_stop_reason` | ts/text | ➖ | — | — | التقرير (ملف 43) | — |
| `cancelled_at` / `cancel_reason` / `archived_at` / `archive_reason` | ts/text | ➖ | — | — | أرشيف | — |
| `parent_booking_old_id` / `partial_job_booking_old_id` | ref:40 | ➖ | — | — | `return_of` (إذا live) | — |
| `source_old` / `partner_old_id` / `customer_account_old_id` | text | ➖ | المصدر | `.source`/`.partnerId` | `source` | `PARTNER`←`partner`، `CUSTOMER_APP`←`customer_app`، غيرها ←`staff`؛ `source_ref` = `avg:` + الرقم القديم |
| `internal_employee_name` / `internal_department` | text | ➖ | الحجز الداخلي | — | `notes` | — |
| `created_by_old_id` | ref:03 | ➖ | — | `.createdById` | `created_by` | ٥.٥ |
| `created_at` / `updated_at` | ts | ✅ | — | — | `created_at` | — |

**٦.٤٠أ — إعادة تشغيل الحالة (live بس).** الجديد يبدي الحجز `new` ويمشي بالأسهم (`booking_step_ok`) وكل خطوة تحتاج دليل (`bookings_guard`). المستورد يمشيها بمعاملة وحدة لكل حجز، **بالأدلة الموجودة بالقديم بس**:

| القديم | يوصل بالجديد لـ | الخطوات والدليل المطلوب | إذا الدليل ناقص |
|---|---|---|---|
| `PENDING` بلا `waitingSince` | `new` | `INSERT` بس | — |
| `PENDING` ويا `waitingSince` | `waiting` | `new→waiting` | — |
| `WAITING` (12-07) | `waiting` | `new→waiting`، `waiting_since` من الملف | `waiting_since` فاضي (القديم يفرضه بالتحديث بس، مو بالإنشاء) ← يبقى `new` + `W_STATE_DOWNGRADED` «… ماكو وقت بداية الانتظار» — ما نخترع وقت |
| `CONFIRMED` | `confirmed` | ليدر بـ`booking_crew` (ملف 41، `TECH_1` أو `isLeader`) + موعد كامل (`appointment`, `shift`, `start_min`, `duration_minutes`) ← `new→confirmed` | ماكو ليدر أو ماكو موعد ← يبقى `new` + `W_STATE_DOWNGRADED` «الحجز {code} مثبّت بالقديم بس ماكو ليدر/موعد — دخل جديد» |
| `IN_PROGRESS` | `in_progress` | فوگها: مرحلة `started` (ملف 42 أو `started_at`) ← `confirmed→in_progress` | ماكو بداية ← يبقى `confirmed` + نفس التنبيه |
| `PARTIAL` (12-07) | `in_progress` | نفس `IN_PROGRESS` (ليدر + موعد + `started`) ← `confirmed→in_progress`. آخر تقرير live بملف 43 ينكتب `booking_reports` (`STOPPED` ← `stopped` بسببه). وتنبيه `W_PARTIAL` (٧.٥). مرحلة «إنجاز» (`finished`) ما تنكتب. النسبة وشنو باقي من آخر صف `BookingProgressReport:` (ملف 43، `sheet.percentDone`/`remainingWork`) تنحط بالحدث | ماكو `started` ← يبقى `confirmed` (الزيارة الجاية) + `W_STATE_DOWNGRADED`؛ ماكو ليدر/موعد ← `new` + نفس التنبيه. الكادر والمراحل والتقرير **ما ينرفضون ويا الحجز** — ينزلون ويا الحالة اللي وصلها |
| `COMPLETED` (live) | `done` | فوگها: تقرير (ملف 43) + مرحلة `finished` (`completed_at`) ← `in_progress→done`، `done_at = completed_at`، `invoice_no` | ماكو تقرير ← يبقى `in_progress` + `W_STATE_DOWNGRADED` «… ماكو تقرير عمل — الليدر يكمّله» |
| `COMPLETED` + آجل مفتوح وفاتورته `APPROVED` | `closed` | فوگها: `done→closed` + `booking_audits` (ملف 44) | ماكو دليل للإنجاز ← **الحجز والآجل ينرفضون**: `E_CREDIT_NO_BOOKING` «آجل {amount} على الحجز {code} ما ينقل لأن الحجز ما عنده دليل إنجاز — يحتاج قرار» |

- كل الأوقات بالمراحل **من القديم** (`pressedAt`/`receivedAt` أو أعمدة الحجز). **ما نخترع وقت.**
- `round = 1` دائماً. `holder` و`crew_requested=false`.
- حدث وحيد `booking_events(kind='imported', data = {old_id, old_code, old_status, services[], quoted_price, amount_collected, advance_paid, notes_overflow, downgraded_reason})`، `by_id` = المالك.
- الحجز اللي `return_of` / `duplicate_of` يأشر على حجز history ← يتشال الربط ويبقى بالحدث.

**٦.٤٠ب — البنود والسعر.** بنود الجديد (`booking_lines`) لازم سعر ساري برقمه (`price_id`) — والقديم ما بيه بنود مطابقة. لذلك:
- **الحجز الحي ينقل بلا بنود**، و`total` = `quoted_price` (للجديد والمثبّت والبالشغل) أو `invoice_net_total` (للمنجز/المسكّر)، وإلا `0`.
- الخدمات تنحفظ بالحدث، والحجز يطلع بقائمة «حجوزات تحتاج بنود» بتقرير الاستيراد — المنسق يضيف البنود بالجديد (تنحسب بسعر يوم الإضافة — BOOKINGS ٢.٣).
- خدمة ما مطابقة (ملف 12) ← تنبيه بس (الحجز ينقل).

### 41_booking_crew.csv · النمط I (ويا الحجز)
`"BookingAssignment"` ← `booking_crew` (نفس `scope` حجزه).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `booking_old_id` | ref:40 | ✅ | `.bookingId` | `booking_id` | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `account_id` | الموظف موقوف بالجديد ← تنبيه |
| `role` | enum(TECH_1, TECH_2, TECH_3) | ✅ | `.role` | `role` | `TECH_1` ← `leader`، غيرها ← `helper`؛ أكثر من ليدر ← الأقدم ليدر والباقي مساعد + تنبيه |
| `is_leader_flag` | bool | ➖ | `Employee.isLeader` | — | ماكو `TECH_1` ← اللي `isLeader=true` يصير ليدر + تنبيه |
| `assigned_by_old_id` | ref:03 | ➖ | `.assignedById` | `assigned_by` | ٥.٥ |
| `created_at` | ts | ✅ | `.createdAt` | `assigned_at` | — |
`BookingVisit`/`BookingVisitCrew` (الزيارات المتعددة) ← أرشيف بنفس الملف (`old_id = BookingVisitCrew:<id>`، `scope=history`).

### 42_booking_stages.csv · النمط I (ويا الحجز)
`"BookingStageProof"` ← `booking_stages` (round 1).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `booking_old_id` | ref:40 | ✅ | — | `booking_id` | — |
| `stage` | enum | ✅ | `.stage` | `stage` | `ACCEPTED`←`received`، `MATERIALS`←`materials`، `DEPARTED`←`departed`، `ARRIVED`←`arrived`، `STARTED`←`started`، `COMPLETED`←`finished` |
| `employee_old_id` | ref:03 | ➖ | `.employeeId` | `by_id` | ٥.٥ |
| `pressed_at` | ts | ✅ | `.pressedAt` | `at` | — |
| `received_at` | ts | ✅ | `.receivedAt` | `received_at` | قيد `at ≤ received_at + 5 دقايق`: إذا الضغط بعد الاستلام بأكثر ← `received_at = pressed_at` + تنبيه |
| `offline` | bool | ➖ | `.offline` | — | — |
| `lat` / `lng` | num | ➖ | — | `lat`/`lng` | الاثنين أو ولا واحد |
| `accuracy_m` / `distance_m` | num | ➖ | `.accuracy`/`.distanceM` | `accuracy_m`/`distance_m` | تقريب لعدد صحيح ≥0 |
| `verdict` | text | ➖ | `.verdict` | `booking_events.data` | — |
- المرحلة مرة وحدة لكل حجز (`UNIQUE(booking_id, round, stage)`): أول ضغطة تنكتب والباقي أرشيف.
- `crew` = حسابات كادر الحجز الحي وقتها (ملف 41).
- مرحلة ماكو إلها صف هنا بس إلها عمود وقت بالحجز (`started_at`…) ← تنكتب من العمود، `by_id` = الليدر، `received_at = at`.

### 43_booking_reports.csv · النمط I (ويا الحجز)
`"WorkReport"` ← `booking_reports` (آخر تقرير للحجز الحي؛ الباقي أرشيف).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `booking_old_id` | ref:40 | ✅ | `.bookingId` | `booking_id` | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `by_id` | — |
| `work_status` | enum(COMPLETED, STOPPED) | ✅ | `.workStatus` | `outcome` | `complete`/`stopped` |
| `events` | text | ➖ | `.events` | `problems` | ≤2000 |
| `extra_requests` | text | ➖ | `.extraRequests` | `extra_requests` | ≤2000 |
| `cleaned_site` / `gave_info` | bool | ✅ | `.cleanedSite`/`.gaveInfo` | `site_cleaned`/`customer_informed` | — |
| `stop_reason` | text | ➖ | `.stopReason` | `stop_reason` | — |
| `notes` / `sheet` | text/json | ➖ | — | أرشيف | — |
| `created_at` | ts | ✅ | — | `at` | — |
`BookingProgressReport` و`BookingSurveyReport` ← أرشيف بنفس الملف (`old_id = BookingProgressReport:<id>`).

### 44_booking_photos.csv · النمط I (ويا الحجز)
`"WorkPhoto"` (+ `"SurveyPhoto"` لحجز، `"CustomerBookingPhoto"`): أعمدة `old_id`، `booking_old_id` ✅، `phase` ✅ (`BEFORE`/`AFTER`/`SURVEY`/`CUSTOMER`)، `file_old_id` ✅، `employee_old_id` ➖، `created_at` ✅. **AFTER لحجز live** ← `booking_photos(round 1, file_id, taken_at = created_at, by_id)`؛ غيرها ← أرشيف (الملف ينحفظ بـ`legacy`).

### 45_booking_audits.csv — فاتورة الليدر والتدقيق · النمط I
`"LeaderInvoice"` (+ `LeaderInvoiceMaterialItem` و`LeaderInvoiceAdjustment` بعمود `details`). `scope` = نفس حجزه.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `booking_old_id` | ref:40 | ✅ | `.bookingId` | `booking_audits.booking_id` | فاتورة بلا حجز ← أرشيف |
| `leader_old_id` | ref:03 | ✅ | `.employeeId` | — | — |
| `accounting_code` | text | ✅ | `.accountingCode` | `legacy_map.old_code` | — |
| `status` | text | ✅ | `.status` (`DRAFT/SUBMITTED/APPROVED`) | ٦.٤٥أ | — |
| `execution_cost` / `materials_total` / `discount_value` / `net_total` | money | ✅ | نفس الأسماء | `expected` = `net_total` | — |
| `is_free` / `free_reason_note` | bool/text | ➖ | `.isFree`/`.freeReasonNote` | `kind='free'` | — |
| `audit_verdict` | enum(MATCHED, MISMATCH, PRICE_ERROR, FREE, CREDIT) | ➖ | `.auditVerdict` | `verdict`/`kind` | `MATCHED`←`match`، `MISMATCH`←`mismatch`، `PRICE_ERROR`←`price_error`، `FREE`← kind `free`، `CREDIT`← kind `credit` |
| `audit_note` | text | ➖ | `.auditNote` | `note` | لازم ≥3 حروف إذا مو `match` أو مجاني — فاضي ← «تدقيق من النظام القديم» |
| `audited_amount` | money | ➖ | `.auditedAmount` | `received` | فاضي ← `net_total` |
| `audited_by_old_id` / `audited_at` | ref:03/ts | ➖ | — | `audited_by`/`audited_at` | — |
| `approved_by_old_id` / `approved_at` | ref:03/ts | ➖ | — | `approved_by`/`approved_at` | — |
| `external_invoice_no` | text | ➖ | `.externalInvoiceNumber` | `invoice_no` | — |
| `details` | json | ➖ | الأنظمة والبنود والمواد والتعديلات | أرشيف | — |

**٦.٤٥أ:** الحجز الحي `done` بلا تدقيق (`auditVerdict` فاضي) ← **ماكو صف** (المحاسب يدققه بالجديد). مدقق ومو معتمد ← `booking_audits(status='audited')`. معتمد (للحجز المسكّر بسبب آجل) ← `status='approved'` و`verdict='match'` (القيد `booking_audits_check3`). نوع `credit` لازم `received < expected`. نسخة `booking_audit_versions(action='audit'…)` وحدة.
**(12-07 — المستورد بعد بروفة ١):** التدقيق ينكتب **ويا الحجز** (ملف 40) من آخر صف 45 له (أو `invoice_status` بملف 40): معتمد بالقديم ← `booking_audits` معتمد (`version=2`، نسختين `audit`+`approve`) و`expected` = `bookings.total`، والحجز `done→closed` بنفس `bookings.CloseFromAudit` (برقم الفاتورة) — فما يرجع بقائمة المحاسب. عليه آجل حي (46) ← `kind='credit'` و`received = expected − amount`. `OK`/`MATCHED` ← `match`. الفاتورة معتمدة بلا رقم (`normal`) ← يبقى «مدقق» + `W_AUDIT_NO_INVOICE`. رقم الفاتورة مستعمل لو أي رفض ← يبقى «منجز» + `W_AUDIT_SKIPPED`. صف 45 نفسه يبقى أرشيف (التفاصيل). المنجز غير المدقق: شاشة التدقيق تاخذ المتوقع من `bookings.total` (المستورد بلا بنود) وتعبّي «المستلم» من `amount_collected` كاقتراح ويا تنبيه.

### 46_credits.csv — الآجل · النمط I
`"CreditSale"`. `scope`: **live** = `settledAt` فاضي و`amount − مجموع الدفعات > 0`؛ الباقي history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `kind` | enum(BOOKING, PROJECT, …) | ✅ | `.kind` | — | `PROJECT` ← **ما يدخل `credits`** (آجل الجديد للحجوزات بس) ← أرشيف + `W_PROJECT_CREDIT` «آجل مشروع {title}: يتابع بدفعات المشروع» |
| `booking_old_id` | ref:40 | ☑️ | `.bookingId` | `booking_id` | لازم للـBOOKING |
| `project_old_id` | ref:47 | ➖ | `.projectId` | — | — |
| `customer_name` / `phone` / `title` | text | ➖ | — | — | `customer_id` = زبون الحجز |
| `amount` | money | ✅ | `.amount` | `amount` | >0 |
| `paid_total` | money | ✅ | مجموع `CreditPayment.amount` | — | للمطابقة (ملف 47) |
| `due_date` | date | ➖ | `.dueDate` | — | الحدث |
| `note` | text | ➖ | `.note` | `reason` | — |
| `created_by_old_id` / `created_at` | ref:03/ts | ➖ | — | `opened_by`/`opened_at` | — |
`status='open'`. **(12-07 — صار حي):** `BOOKING` على حجز حي ← `credits(booking_id, customer_id = زبون الحجز, amount, opened_by, opened_at, reason = «يستحق {due_date} · {note} · من النظام القديم»)` (الجديد ما بيه عمود موعد). حجز تاريخ / `PROJECT` / غيرها (يدوي بلا حجز) ← أرشيف + قائمة «آجل مفتوح بالقديم ما إله مكان» + `W_PROJECT_CREDIT` / `W_CREDIT_NO_BOOKING` / `W_CREDIT_BOOKING_HISTORY`. الحجز مفتوح عليه آجل بالجديد ← ربط (`W_CREDIT_LINKED`). الآجل ما دخل بتدقيق معتمد بنفس المبلغ ← `W_CREDIT_NOT_AUDITED`.

### 47_credit_payments.csv · النمط I
`"CreditPayment"` (نفس `scope` آجله) ← `credit_payments(credit_id, amount, paid_on, note, status='active', by_id, at)`. أعمدة: `old_id`، `credit_old_id` ✅، `amount` ✅ money، `paid_at` ✅ date، `note` ➖، `by_old_id` ➖، `created_at` ➖. المجموع يتجاوز مبلغ الآجل ← القاعدة ترفض (`credit_payments_cap`) ← `E_CREDIT_OVERPAID`. (12-07 — صار حي) آجله أرشيف ← الدفعة أرشيف. بالآخر: مجموع الدفعات ≠ `paid_total` ← `W_CREDIT_PAID_DIFFERS`؛ المسدد كامل ← `paid`.

### 48_projects.csv — المشاريع · النمط I
`"Project"` (+ `ProjectContractValue`). `scope`: **live** = `stage NOT IN ('✅ مكتمل','❌ مرفوض')`؛ الباقي history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `code` | text | ✅ | `.code` | `old_code` | `projects.code` جديد `PRJ-YYYY-NNNN` (قيد) |
| `name` | text | ✅ | `.name` | `name_ar` | 2–160 |
| `customer_old_id` | ref:15 | ☑️ | المصدّر: زبون حجزه، وإلا زبون بنفس هاتف `.phone` | `customer_id` | ما لگى ← `E_PROJECT_NO_CUSTOMER` |
| `booking_old_id` | ref:40 | ➖ | `.bookingId` | `booking_id` | إذا الحجز live |
| `stage` | text | ✅ | `.stage` | `stage` | جدول ٦.٤٨أ |
| `responsible_old_id` | ref:03 | ☑️ | `COALESCE(delegatedToEmployeeId, responsibleEmployeeId, createdByEmployeeId)` | `owner_id` | فاضي ← `E_PROJECT_NO_OWNER` |
| `surveyor_old_id` | ref:03 | ➖ | `.surveyorEmployeeId` | `project_watchers` | — |
| `contract_value` | money | ➖ | `ProjectContractValue.amount` (وإلا `.price` إذا رقم) | `contract_value` | ٦.٤٨ب |
| `contract_set_at` | ts | ➖ | `ProjectContractValue.setAt` | `contract_signed_at` | — |
| `signed_contract_file_old_id` | file | ➖ | `.signedContractPdfBase64` | `contract_file_id` (`projects`/`contract`) | — |
| `draft_contract_file_old_id` | file | ➖ | `.contractPdfBase64` | أرشيف | — |
| `rep` / `phone` / `location` / `location_url` / `work_type` / `ref_person` / `staff` / `time` / `task` / `priority` / `delivery_date` | text | ➖ | نفس الأسماء | `notes` | بعناوين |
| `survey` | json | ➖ | `.survey` | أرشيف | — |
| `created_by_old_id` / `created_at` / `updated_at` | — | ✅ | — | `created_by`/`created_at`/`last_move_at` | — |

**٦.٤٨أ — المراحل** (الجديد ثمانية — PROJECTS ١.١):
| القديم | الجديد |
|---|---|
| `1. اتصال بالزبون` | 1 |
| `2. مرحلة الكشف` | 2 |
| `3. عرض السعر`، `🔁 إعادة التسعير` | 3 |
| `4. العقد`، `📸 الإعلام` | 4 (الإعلام بالجديد طلب تصوير جانبي `media_briefs` — تنبيه) |
| `5. تجهيز المنتجات` | 5 |
| `6. البدء بالتنفيذ` | 6 |
| `7. التسليم والاستلام` | 7 |
| `✅ مكتمل` / `❌ مرفوض` | history |
| غيرها | `E_PROJECT_STAGE` «مرحلة «{stage}» ما إلها مقابل» |
`status='active'`.

**٦.٤٨ب — العقد:** القيد يگول قيمة العقد ووقت التوقيع وملف العقد **سوة أو ولا واحد**. فإذا ماكو ملف عقد موقّع ← القيمة ما تنكتب بالعمود، تروح للملاحظات + `W_CONTRACT_NO_FILE` «مشروع {name}: قيمة العقد {v} بلا عقد موقّع — ارفع العقد بالجديد».

### 49_project_payments.csv · النمط I
`"ProjectPayment"` (نفس `scope` مشروعه) ← `project_payments`.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `project_old_id` | ref:48 | ✅ | — | `project_id` | — |
| `amount` | money | ✅ | `.amount` | `amount` | >0 |
| `paid_at` | date | ✅ | `.paidAt` | `paid_on` | — |
| `method` / `receipt_no` / `note` | text | ➖ | — | `note` | تنجمع |
| `created_by_old_id` | ref:03 | ➖ | `.createdById` | `recorded_by` | ٥.٥ |
| `verified_by_old_id` / `verified_at` | ref:03/ts | ➖ | — | `decided_by`/`decided_at` | موجود ← `confirmed`؛ نفس المسجّل ← `decided_by` = المالك + تنبيه (القيد: المؤكد غير المسجّل) |
| `cancelled_at` / `cancel_reason` | ts/text | ➖ | — | `status='cancelled'`، `reason` | السبب ≥3 |
ماكو تأكيد ولا إلغاء ← `pending`.

### 50_project_events.csv · النمط I
`"ProjectStageLog"` (← `kind='stage'`، `from_v`/`to_v` = أرقام المراحل بعد ٦.٤٨أ كنص، `at = createdAt`، `by_id` فاضي) + `"ProjectDelayReason"` (← `kind='note'`، `note` = «سبب تأخير ({stage}): {reason}»، `by_id` = الموظف، `at = createdAt`). الحدثين ينضافون بس (`projects_guard`). أعمدة: `old_id` (`<Table>:<id>`)، `project_old_id` ✅، `kind` ✅ (`STAGE`/`DELAY`)، `from_stage`/`to_stage` ➖، `reason` ➖، `employee_old_id` ➖، `created_at` ✅.

### 51_expenses.csv — المصاريف · النمط A
`"Expense"` (+ `ExpensePurchase` بـ`details`). **كلها أرشيف**: المصروف بالجديد يحتاج إيصال (`receipt_id NOT NULL`) ونوع، والقديم ما بيه إيصال. المعلّق (`PENDING`) يطلع بتقرير الاستيراد «مصاريف معلقة — يرفعها صاحبها بالجديد ويا الإيصال» بالمبالغ.
أعمدة: `old_id`، `employee_old_id` ✅، `amount` ✅ money، `description` ➖، `status` ✅، `booking_old_id` ➖، `created_at` ✅، `details` ➖ json.

### 52_petty_boxes.csv — الصندوق الدوّار · النمط I
`"RevolvingFund"` ← `petty_boxes` + أول حركة.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `name` | text | ✅ | `.name` | `name_ar` | 2–80 |
| `balance` | money | ✅ | `.balance` | `petty_moves(kind='topup')` | >0 ← حركة تعبئة بالرصيد، `statement` = «رصيد افتتاحي من النظام القديم» |
| `active` | bool | ✅ | `.isActive` | — | `false` ← أرشيف |
| `holder_old_id` | ref:03 | ✅ | المصدّر يقترح: منو سوّى آخر `TOPUP` (`createdById`) | `holder_id` | **المالك يتأكد منه**؛ ماسك عنده صندوق ثاني ← `E_PETTY_HOLDER` |
| `ceiling` | money | ✅ | **المصدّر يخليه فاضي** — القديم ماكو بيه سقف | `ceiling` | فاضي ← `E_PETTY_CEILING` «اكتب سقف الصندوق «{name}» بعمود ceiling» (ما نخمّنه) |
| `outstanding_with_employees` | json | ➖ | مجموع `DISBURSE` ناقص `SETTLEMENT` المعتمدة لكل موظف | — | >0 ← `W_PETTY_OUTSTANDING` «برقبة {name} {amount} من الدوّار القديم — سوّها قبل التحويل» |

### 53_petty_moves.csv · النمط A
`"RevolvingFundTxn"` كلها أرشيف (`kind`, `amount`, `spent/returned`, `status`, `receipt_file_old_id`, `booking_old_id`, `employee_old_id`، `created_at`). الرصيد ينتقل من 52 بس.

### 54_vouchers.csv — سندات الصرف · النمط A
`"PaymentVoucher"` كلها أرشيف (`number`, `target_kind`, `project_old_id`, `booking_old_id`, `external_name`, `purpose`, `amount`, `paid_at`, `recipient_kind`, `recipient_old_id`, `note`, `created_by_old_id`, `cancelled_at`, `cancel_reason`).
**الترقيم يكمّل (MIGRATION-PLAN):** `voucher_counters(year = سنة as_of).last = max(number)` إذا أكبر من الموجود — السند الجاي بالجديد `PV-<السنة>-<max+1>`. (القديم رقم واحد متسلسل؛ الجديد بالسنة.)

### 55_leave_balances.csv — أرصدة الإجازات · النمط B
صف لكل موظف لسنة `as_of`. القديم ما بيه دفتر رصيد — بي «إجازات بالشهر» (`Employee.monthlyLeaves`) والطلبات الموافق عليها.
| المفتاح | النوع | لازم | المصدر | الهدف |
|---|---|---|---|---|
| `old_id` | text | ✅ | `<employeeId>:<year>` | — |
| `employee_old_id` | ref:03 | ✅ | — | `account_id` |
| `year` | int | ✅ | سنة `as_of` | `year` |
| `monthly_leaves` | int | ✅ | `Employee.monthlyLeaves` | `opening` = ×12 |
| `approved_days` | num | ✅ | مجموع أيام `LeaveRequest` المعتمدة اللي تقع بالسنة (أيام بغداد، شاملة) | `adjust` = سالب |
| `pending_days` | num | ✅ | نفسها للمعلّقة | — (للعرض) |
**القاعدة:** ينكتب **بس** إذا نوع `annual` بالجديد `has_balance = true`. وإلا ← تنبيه وحد `W_NO_BALANCE_TYPE` «الإجازة الاعتيادية بالجديد بلا رصيد — الأرصدة ما انكتبت (فعّل الرصيد وعيد الملف)». `opening` (≥3 حروف ملاحظة: «رصيد سنوي من القديم: {m} يوم بالشهر × 12») و`adjust` (`-approved_days`، «المستهلك بالقديم لحد {as_of}»). التكرار يكتب الفرق (`B`).

### 56_leave_requests.csv — طلبات الإجازة · النمط I
`"LeaveRequest"`. `scope`: **live** = `status IN ('PENDING','PRELIMINARY')`، أو `APPROVED` و`endDate ≥ attendance_from` (يأثر على الدوام والتعارض)؛ الباقي history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `account_id` | — |
| `kind` | enum(REGULAR, URGENT) | ✅ | `.kind` | `type_id` = نوع `annual` | `URGENT` ← نفس النوع و«(مستعجلة)» بالسبب |
| `start_date` / `end_date` | date | ✅ | — | نفسها | — |
| `reason` | text | ➖ | `.reason` | `reason` | ≤500 |
| `route` | enum(MORNING, EVENING) | ➖ | `.route` | — | — |
| `status` | text | ✅ | `.status` | ٦.٥٦أ | — |
| `decided_by_old_id` / `decided_at` / `decision_note` | — | ➖ | — | `decided_at` | — |
| `preliminary_by_old_id` / `preliminary_at` | — | ➖ | — | الأرشيف | — |
| `created_at` | ts | ✅ | — | `created_at` | — |
**٦.٥٦أ:** `unit_id` = وحدة تعيين الموظف الساري (ملف 04) — ماكو ← `E_LEAVE_NO_UNIT` «{name} بلا وحدة بالجديد — طلب إجازته ما ينقل؛ عيّنه وعيد الملف». `amount` = عدد الأيام شاملة.
- `PENDING`/`PRELIMINARY` ← **يتقدم من جديد بخدمة الإجازات** (`leaves.Service` باسم الموظف) حتى يمشي بمحرك الموافقات وينحجز رصيده. الخدمة ترفض (تاريخ فايت مثلاً) ← `E_SERVICE_REJECTED` برسالة الخدمة نفسها.
- `APPROVED` ← `INSERT` مباشر `status='approved'`، `decided_at` (القيد: معلّق ⇔ بلا وقت قرار)، بلا حجز رصيد (الرصيد انحسب بـ55). القاعدة ترفض ← أرشيف + تنبيه.

### 57_late_excuses.csv — تبرير التأخير · النمط I
`"LateExcuse"` لشهر `eval_month`؛ الأقدم history. ← `eval_late_excuses` (فريد: موظف + يوم).
أعمدة: `old_id`، `scope`، `employee_old_id` ✅، `date` ✅، `minutes` ➖، `reason` ✅ (3–500)، `status` ✅ (`PENDING`←`pending`، `APPROVED`←`accepted`، `REJECTED`←`rejected` — ملاحظة الرفض ≥3 وإلا «مرفوض بالنظام القديم»)، `decided_by_old_id` ➖ (نفس الموظف ← المالك)، `decided_at` ➖، `decision_note` ➖، `created_at` ✅.

### 58_attendance.csv — الحضور (آخر ٣ أشهر) · النمط I
`"Attendance"` من `attendance_from` (+ `AttendanceAuto`). الأقدم **ما يطلع** (يبقى بقاعدة القديم للقراءة).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | `ref` = `avg:` + old_id | — |
| `employee_old_id` | ref:03 | ✅ | `.employeeId` | `account_id` | — |
| `day` | date | ✅ | يوم بغداد لـ`.checkIn` | `day` | — |
| `check_in` | ts | ✅ | `.checkIn` | `at` | — |
| `check_out` | ts | ➖ | `.checkOut` | أرشيف | الجديد حضور بس |
| `approved_out` | bool | ➖ | `.approvedOut` | أرشيف | — |
| `auto_reason` | text | ➖ | `AttendanceAuto.reason` | أرشيف | — |
`source='network'` (القديم ما يفرّق — مكتوب هنا كقرار)، `ip` فاضي. أكثر من صف بنفس اليوم ← أول حضور ينكتب (`UNIQUE(account_id, day)`) والباقي أرشيف. `attendance_checkins` ينضاف بس (append-only).

### 59_remote_sessions.csv — ساعات العمل عن بعد (الشهر الحالي) · النمط I
`"RemoteWorkEntry"` لشهر `eval_month`؛ الأقدم history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `employee_old_id` | ref:03 | ✅ | — | `account_id` | — |
| `work_date` | date | ✅ | `.workDate` | `month` | أول الشهر |
| `seconds` | int | ✅ | `.seconds` | `ended_at − started_at` | >0 |
| `source` | enum(MANUAL, TIMER) | ✅ | `.source` | `note` | — |
| `note` | text | ➖ | `.note` | `note` | — |
| `created_at` | ts | ✅ | `.createdAt` | `ended_at` | `started_at = created_at − seconds` |
| `closed_at` | ts | ➖ | `.closedAt` | — | — |
القديم يسجل «مدة» مو «من–إلى»: `ended_at = created_at` و`started_at = ended_at − seconds` — **مكتوب بالملاحظة** «مدة من القديم ({source})»، و`MANUAL` يطلع تنبيه. `"RemoteTimer"` الشغال ← تنبيه «مؤقت {name} شغال بالقديم — يسده قبل التحويل».

### 60_complaints.csv — الشكاوي · النمط I
`"Complaint"`. `scope`: **live** = `status IN ('NEW','IN_PROGRESS')`، أو `RESOLVED` وماكو تدقيق (`auditVerdict` فاضي)؛ الباقي history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `customer_old_id` | ref:15 | ✅ | `.customerId` | `customer_id` | — |
| `booking_old_id` | ref:40 | ➖ | `.bookingId` | `booking_ref` (نص) | رقم الحجز (الجديد لو القديم) |
| `type` | text | ✅ | `.type` | `category_id` | `settings_items(kind='complaint_types')` بالرمز بعد الحروف الصغيرة (`LATE`←`late`، `QUALITY`←`quality`)؛ ما لگى ← فاضي + تنبيه |
| `description` | text | ✅ | `.description` | `description` | 5–2000 |
| `status` | enum | ✅ | `.status` | `status` | `NEW`←`new`، `IN_PROGRESS`←`in_progress`، `RESOLVED`←`handled` |
| `assigned_to_old_id` | ref:03 | ➖ | `.assignedToEmployeeId` | `assignee_id` | — |
| `related_employee_old_id` / `related_employee_name` | ref:03/text | ➖ | — | `employee_id` | `employee_confirmed=false` |
| `resolution` / `notes` | text | ➖ | — | حدث `note` | — |
| `contacted_at` / `contacted_by_old_id` | ts/ref | ➖ | — | `first_contact_at` | — |
| `customer_rating` | int | ➖ | — | الحدث | — |
| `no_answer_count` / `next_call_at` | int/ts | ➖ | — | الحدث | — |
| `created_by_old_id` / `created_at` | — | ✅ | — | `created_by`/`created_at` | — |
| `resolved_at` | ts | ☑️ لـ`RESOLVED` | `.resolvedAt` | `handled_at` | (12-07) بلاه المحلولة تنزل `in_progress` + `W_STATE_DOWNGRADED` |
`code` جديد `CMP-…`. `vip` = زبونه VIP. `contact_due` / `resolve_due` = `created_at` + مهل `quality_settings` (`contact_hours`، `resolve_days`؛ VIP: `vip_hours`) — **قاعدة الجديد على وقت القديم** (فممكن تطلع متأخرة — هذا صدق).

### 61_complaint_events.csv · النمط I
`"ComplaintEvent"` (نفس `scope` شكواه) ← `complaint_events`: `CREATED`←`created`، `ASSIGNED`←`assigned`، `CONTACTED`←`contacted`، `NOTED`/`RATED`/`AUDITED`/`NO_ANSWER`←`note` (النوع القديم بأول الملاحظة)، `RESOLVED`←`handled`، `BOOKED`←`booking_linked`. أعمدة: `old_id`، `complaint_old_id` ✅، `kind` ✅، `detail` ➖ (≤2000)، `by_old_id` ➖، `by_name` ➖، `created_at` ✅.

### 62_quality_followups.csv · النمط I
`"QualityFollowUp"`: **live** = `status='PENDING'` وحجزه live بالجديد (`done`/`closed`)؛ الباقي history (+ قائمة «متابعات معلقة على حجوزات قديمة» بالتقرير). ← `quality_followups(booking_id, customer_id, done_at = completed_at للحجز، due_at = done_at + followup_hours، status='pending')`. أعمدة: `old_id`، `scope`، `booking_old_id` ✅، `customer_old_id` ✅، `status` ✅، `contact_notes` ➖، `contacted_by_old_id` ➖، `contacted_at` ➖، `customer_rating`/`crew_rating` ➖، `created_at` ✅.

### 63_maintenance_contracts.csv — عقود الصيانة · النمط I
`"MaintenanceContract"`: **live** = `active=true`.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `.id` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `customer_old_id` | ref:15 | ✅ | — | `customer_id` | — |
| `service_old_id` | ref:12 | ✅ | `.serviceId` | `services` = `[{"serviceId": <v2>, "lines": []}]` | خدمة ما مطابقة ← `E_SERVICE_UNMAPPED` |
| `interval_months` | int | ✅ | `.intervalMonths` | `interval_months` | 1–24 |
| `next_visit_date` | date | ✅ | `.nextVisitDate` | `next_visit` | — |
| `address` | text | ➖ | `.address` | `notes` | `address` = `NULL` (= عنوان الزبون يوم الزيارة) |
| `notes` | text | ➖ | `.notes` | `notes` | ≤1000 |
| `last_booking_old_id` / `last_generated_at` / `last_error` | — | ➖ | — | أرشيف | — |
| `created_by_old_id` / `created_at` | — | ➖ | — | `created_by`/`created_at` | — |
`kind_id` = `booking_kinds/maint`. البنود فاضية ← `W_CONTRACT_NO_LINES` «عقد {code}: بنود الزيارة فاضية — كمّلها قبل {next_visit}».

### 64_eval_ratings.csv — تقييمات الشهر · النمط I
`"CrewRating"` (ليدر يقيّم فني ← `source='leader'`) + `"StaffRating"` (← `source` حسب `stage`: `crew`/`leader`/`manager`؛ غيرها ← `manager` + تنبيه) لشهر `eval_month`؛ الأقدم history.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `<Table>:<id>` | — | — |
| `scope` | enum | ✅ | — | — | — |
| `subject_old_id` | ref:03 | ✅ | `technicianId` / `rateeId` | `subject_id` | ≠ المقيّم |
| `rater_old_id` | ref:03 | ✅ | `leaderId` / `raterId` | `rater_id` | — |
| `booking_old_id` | ref:40 | ➖ | `bookingId` | `booking_id` | إذا live، وإلا فاضي |
| `stage` | text | ➖ | `StaffRating.stage` | `source` | — |
| `score` | int | ✅ | `.score` | `stars` | 1–5 |
| `note` | text | ☑️ | `.note` | `reason` | 1–2 نجمة لازم سبب ≥3 حروف وإلا `E_RATING_REASON` |
| `review_status` | text | ➖ | `CrewRating.reviewStatus` | `status` | ≥3 نجوم ← `counted`؛ ≤2 ← `pending` (يتراجع بالجديد) |
| `created_at` | ts | ✅ | — | `created_at` | — |

### 65_eval_tasks.csv — المهام الإضافية · النمط I
`"ExtraTask"`: **live** = `status IN ('NEW','IN_PROGRESS')` أو انتهت بشهر `eval_month`. ← `eval_tasks`.
أعمدة: `old_id`، `scope`، `title` ✅ (3–200)، `description` ➖ (← `details` ≤2000)، `assigned_to_old_id` ✅، `assigned_by_old_id` ☑️ (نفس المكلَّف أو فاضي ← المالك؛ القيد: المكلِّف غير المكلَّف)، `due_at` ➖ (← `due_on` يوم بغداد؛ فاضي ← يوم الإنشاء + تنبيه)، `status` ✅ (`NEW`←`open`، `IN_PROGRESS`←`claimed`، `DONE`←`done`، `CANCELLED`←`cancelled`)، `done_at`/`done_note` ➖ (`done_by` = المكلِّف — القيد يمنع المكلَّف)، `cancel_reason` ➖ (≥3)، `priority` ➖، `estimated_minutes`/`estimated_cost` ➖ (أرشيف)، `created_at` ✅.

### 66_eval_reports.csv — التقارير اليومية · النمط I
`"DailyWorkReport"` لشهر `eval_month` ← `eval_reports(account_id, day, body)` (فريد: موظف + يوم؛ النص 10–4000 وإلا أرشيف + تنبيه). أعمدة: `old_id`، `scope`، `employee_old_id` ✅، `day` ✅، `body` ✅، `late` ➖، `created_at` ✅.

### 67_it_assets.csv — أصول IT · النمط U
`"ItAsset"` ← `it_assets`. أعمدة: `old_id`، `name` ✅، `kind` ✅ (حروف صغيرة؛ برّا `computer/laptop/server/network/printer/camera/phone/other` ← `other`)، `status` ✅ (`ACTIVE`←`active`، `REPAIR`←`repair`، `SPARE`←`spare`، `RETIRED`←`retired` بلا ماسك)، `brand`/`model`/`serial_number`/`ip_address`/`location` ➖، `assigned_employee_old_id` ➖ (← `holder_id`)، `purchase_date`/`warranty_until` ➖، `notes` ➖، `created_by_old_id`/`created_at` ➖. `"ItAssetLog"` ← `it_asset_logs` بنفس الملف (`old_id = ItAssetLog:<id>`).

### 68_repair_tickets.csv — صيانة الأجهزة · النمط I
`"DeviceMaintenanceTicket"`: **live** = `deliveredAt` فاضي. ← `repair_tickets(customer_id, device = deviceTypeName, serial, problem, appointment, received_at, status: مستلم ← received وإلا new)`. أعمدة: `old_id`، `scope`، `customer_old_id` ✅، `device_type_name` ✅، `problem` ✅، `device_serial` ➖، `appointment_date` ➖، `received_at` ➖، `delivered_at` ➖، `invoice_number` ➖ (أرشيف)، `employee_old_id` ✅ (← `created_by`)، `created_at` ✅.

### ٦ب. الذكاء — 90 لـ93 (AI-PORT.md م١، 12-07)
الوكلاء بـv2 حسابات `agent` بتطبيق `agents` («🧠 الذكاء»). **ما ينقل:** المحادثات، السجلات، الصرف، الدقة، الامتحانات، السلّم القديم ودرجاته (الخدمات تغيّرت — السلّم يبدي من الصفر، سؤال ١٢)، وأي شي بيه اسم زبون أو راتب. **ينقل:** اللي علّمه المالك للوكلاء، وطلبات التطوير اللي بعدها مفتوحة، والأسماء اللي سمّاهم بيها.
> **شرط قبل الاستيراد:** «جهّز الفريق» من صفحة الذكاء (يفتح الوكلاء موقوفين). وكيل ناقص = `E_AGENT_MISSING` للسطر (مو للملف كله).
> **كلشي ينزل «ينتظر المالك»** — ولا درس قديم يصير فعّال بلا ما يشوفه. التكرار آمن: `old_id` ← `legacy_id` فريد؛ المكرر يتحدث نصّه بس إذا بعده ينتظر، وقرار المالك (فعّل/رفض/تقاعد) ما ينمسح.
> **الوكيل القديم ← v2** (`agents.LegacyAgent`): `MATRIX` ← `gm` (المدير العام؛ شغل ماتركس انقسم على أربعة — `target_agent` يحدد غيره: `coordinator` · `auditor` · `performance`)، `IRIS` ← `kamal`، `QUALITY` ← `quality`، `BOOKING` ← `customer_service`. غيرها = `E_AGENT_UNKNOWN`.
> المستورد يناديها بمعاملته: `agents.ImportAgentName` · `agents.ImportMemory` · `agents.ImportDevRequest` (`server/internal/apps/agents/legacy.go`).

#### 90_ai_agent_names.csv — أسماء الوكلاء · النمط U
`"AiAgentName"` كله (4 صفوف بالأكثر). ← `agent_profiles.name_ar` + `accounts.display_name` — **بس إذا الوكيل بعده بالاسم الافتراضي** (المالك إذا سمّاه بالجديد ما ينكتب فوگه). `MATRIX` يسمّي `gm` بس.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `AiAgentName:<agent>` | — | — |
| `agent` | enum | ✅ | `.agent` | الوكيل | `MATRIX`/`IRIS`/`QUALITY`/`BOOKING` |
| `name` | text | ✅ | `.name` | `name_ar` | 2–40 حرف وإلا `E_AI_NAME` |
| `updated_at` | ts | ➖ | `."updatedAt"` | — | أرشيف |

#### 91_ai_lessons.csv — دروس الوكلاء · النمط I
`"MatrixLesson"` اللي `active = true` (الحالتين `ACTIVE` و`PROPOSED`). ← `agent_memory(kind='lesson', source='legacy', status='proposed', legacy_id, legacy_at)`. `active = false` ← أرشيف (A).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `MatrixLesson:<id>` | `legacy_id` | — |
| `agent` | enum | ✅ | `.agent` | الوكيل | الجدول فوگ |
| `target_agent` | text | ➖ | — | الوكيل | المصدّر يتركه فاضي؛ المالك يعدّله بالملف إذا يريد وكيل ثاني |
| `text` | text | ✅ | `.text` | `text` | 5–1000 (الأطول ينقص لـ1000 بـ«…»)؛ أقصر = `E_AI_MEMORY` |
| `context` | text | ➖ | `.context` | `context` | ≤300 (ينقص) |
| `old_status` | text | ➖ | `.status` | — | أرشيف بس — الكل ينزل «ينتظر» |
| `created_by_old_id` | ref:03 | ➖ | `."createdById"` | — | أرشيف (الدرس يبين «من القديم») |
| `created_at` | ts | ✅ | `."createdAt"` | `legacy_at` | — |
> **الخصوصية:** المصدّر يشيل السطر اللي نصّه بيه رقم تلفون أو كلمة راتب ويا رقم (نفس فحص بوابة v2 — `agents/gateway.go`) ويكتبه بالتقرير «انشال للخصوصية» — الدرس يدخل تعليمات الوكيل، والبوابة ترفض الطلب كله لو بيه راتب.

#### 92_ai_guide_rules.csv — تعليمات الشاشات · النمط I
`"MatrixGuideRule"` اللي `enabled = true` (عدا البذور `seed-*` — v2 يكتب تعليماته). ← `agent_memory(kind='guide', route, source='legacy', status='proposed')`. `enabled = false` ← أرشيف.
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `MatrixGuideRule:<id>` | `legacy_id` | — |
| `agent` | enum | ✅ | `MATRIX` دائماً | الوكيل | ← `gm` إلا إذا `target_agent` |
| `target_agent` | text | ➖ | — | الوكيل | مثل 91 |
| `route` | text | ✅ | `.route` | `route` | يبدي بـ`/` (≤200) — **مسار القديم كما هو**؛ المالك يصحّحه للجديد قبل ما يفعّله (التقرير يعدّها «تحتاج مسار») |
| `text` | text | ✅ | `.text` | `text` | 5–1000 |
| `match` · `groups` · `only_if_pending` · `priority` | text | ➖ | نفس الأعمدة | `context` | ينكتبن سطر واحد `match=…؛ groups=…؛ pending=…؛ priority=…` (≤300) |
| `created_at` | ts | ✅ | `."createdAt"` | `legacy_at` | — |

#### 93_ai_dev_requests.csv — طلبات تطوير الوكلاء · النمط I
`"AiSuggestion"`: **live** = `status IN ('NEW','ACCEPTED','VERIFYING')` ← `agent_requests(kind='dev', status='new', legacy_id)` — كلها ترجع «جديد» ينتظر المالك من جديد (قرار القديم بالأرشيف). `REJECTED`/`DONE` ← أرشيف (A).
| المفتاح | النوع | لازم | المصدر | الهدف | التحويل |
|---|---|---|---|---|---|
| `old_id` | text | ✅ | `AiSuggestion:<id>` | `legacy_id` | — |
| `scope` | enum | ✅ | — | — | `live` / `history` |
| `agent` | enum | ✅ | `.agent` | الوكيل | الجدول فوگ |
| `title` | text | ✅ | `.title` | `title` | 3–200 وإلا `E_AI_REQUEST` |
| `details` | text | ➖ | `.details` | `details` | ≤3000 (ينقص) |
| `needs_code` | bool | ✅ | `."needsCode"` | `needs_code` | — |
| `old_status` | text | ✅ | `.status` | — | أرشيف |
| `created_at` | ts | ✅ | `."createdAt"` | `created_at` | — |

> **ما يطلع بأي ملف (MIGRATION-PLAN ٢):** الصلاحيات (`Permission`، `EmployeePermission`، `OrgPermissionGrant`، `OwnerGrant`…)، السجلات والتشغيل (`AuditTrail`، `LoginAudit`، `DeleteLog`، `BackupRun`، `IdempotencyKey`…)، الإشعارات (`Notification`، `PushSubscription`)، الذكاء والوكلاء (`Ai*`، `Matrix*`، `Agent*`، `Secretary*`، `Assistant*`، `Voice*`) **إلا** تعريفاتهم اللي تنقل بـ90–93 (الذاكرة وطلبات التطوير المفتوحة والأسماء — 12-07)، التقييم القديم (`MatrixScore`، `KpiEvaluation`، `DisciplinePoints`…)، المحاكاة (`Sim*`)، تطبيق الزبون (`CustomerAccount`، `CustomerOtp`، `CartItem`، `WaMessage`…). تبقى بقاعدة القديم للقراءة.
> **بعدين (ملف جديد بنسخة صيغة 1 بلا كسر):** التدريب (`Training*`)، التصميم (`Design*`)، الإعلام (`MediaBrief`، `Exhibition`)، الخطط، الأفكار والكتب والطلبات (`EmployeeIdea`، `EmployeeLetter`، `ManagerRequest`)، الشمسية (`Solar*`)، طلبات الشراء المفتوحة (`ProcurementRequest`/`ProductRequest`). الأرقام 69–89 محجوزة إلها (و90–93 للذكاء — تحت).

---

## ٧. المستورد بالجديد (v2) — للوكيل اللي يبنيه

### ٧.١ المكان والصلاحية
- تطبيق جديد `server/internal/apps/legacy` (اسم ثابت). فعل وحيد: `legacy.import` بـ`OwnerOnly: true` — «يستورد بيانات النظام القديم من ملفات CSV ويشوف تقرير المطابقة». **غير المالك = 404** بكل المسارات.
- صفحة «📥 استيراد من النظام القديم» بمجموعة **الإعدادات** (`web/src/lib/pages.ts`)، بلا `window.alert/confirm/prompt` (حوارات `askConfirm`).
- المسارات (`/api/v1/legacy/...`):
  | الفعل | المسار | الشغل |
  |---|---|---|
  | رفع وفحص | `POST /legacy/check` (multipart: ZIP أو CSV واحد أو أكثر) | يحفظ الحزمة، يفحص كل شي، **ما يكتب ولا صف بالجداول الحية**، يرجع رقم الدفعة والتقرير |
  | التقرير | `GET /legacy/batches/{id}` | لكل ملف: «راح ناخذ» (جديد/تحديث/بلا تغيير/أرشيف) + الأخطاء + التنبيهات بأمثلة |
  | الأخطاء كإكسل | `GET /legacy/batches/{id}/issues.csv` | كل خطأ بسطر: الملف، رقم السطر، `old_id`، الرمز، الرسالة، العمود — حتى المالك يصلّح بالإكسل ويرجع يرفع |
  | التطبيق | `POST /legacy/batches/{id}/apply` | يطبق دفعة **مفحوصة** بس (وما تغيّرت بعد الفحص)، بالترتيب ٧.٣ |
  | المطابقة | `GET /legacy/reconcile` | القسم ٩ |
  | الأرشيف | `GET /legacy/records?entity=&customer=&account=&q=` | يقرا الأرشيف (يستعمله ملف الزبون والموظف «من النظام القديم») |
- الملفات المرفوعة تنحفظ بـ`files` (`app='legacy'`, `purpose='batch'`) — ماكو حذف.

### ٧.٢ جداول التطبيق (ترحيل واحد — **شوف أعلى Version مستعمل قبل ما تضيف**)
```sql
CREATE TABLE legacy_batches (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  status text NOT NULL DEFAULT 'checked' CHECK (status IN ('checked','applying','applied','failed','superseded')),
  manifest jsonb, file_ids uuid[] NOT NULL,             -- ملفات الدفعة بـ files
  includes_salaries boolean NOT NULL DEFAULT false,
  summary jsonb NOT NULL DEFAULT '{}',                  -- الأعداد لكل ملف
  checked_by uuid NOT NULL REFERENCES accounts(id), checked_at timestamptz NOT NULL DEFAULT now(),
  applied_by uuid REFERENCES accounts(id), applied_at timestamptz, error text
);
CREATE TABLE legacy_map (                               -- old_id → الجديد (أساس التكرار الآمن)
  entity text NOT NULL,                                 -- اسم الملف بلا رقم: employees, customers, gps_customer, file…
  old_id text NOT NULL,
  new_table text NOT NULL, new_id text NOT NULL,
  old_code text,                                        -- الرقم القديم المقروء (٥.٦) — عليه فهرس للبحث
  row_hash text NOT NULL,                               -- sha256 للصف بعد التنظيف (أعمدة مرتبة)
  created boolean NOT NULL,                             -- true = الاستيراد سواه · false = انربط بموجود
  data jsonb NOT NULL DEFAULT '{}',                     -- الأعمدة «للعرض بس» والأصل
  first_batch uuid NOT NULL REFERENCES legacy_batches(id), last_batch uuid NOT NULL REFERENCES legacy_batches(id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (entity, old_id)
);
CREATE TABLE legacy_issues (
  id bigserial PRIMARY KEY, batch_id uuid NOT NULL REFERENCES legacy_batches(id),
  file text NOT NULL, line int, old_id text, level text NOT NULL CHECK (level IN ('block','error','warning')),
  code text NOT NULL, column_key text, message_ar text NOT NULL, data jsonb
);
CREATE TABLE legacy_records (                           -- الأرشيف (scope=history والملفات A)
  entity text NOT NULL, old_id text NOT NULL,
  old_code text, title_ar text NOT NULL,                -- سطر للعرض: «حجز RS1G — تنصيب GPS — مسكّر»
  occurred_on date,
  customer_id uuid REFERENCES customers(id), account_id uuid REFERENCES accounts(id),
  parent_entity text, parent_old_id text,               -- الصف الأب (مثلاً مراحل الحجز ← الحجز)
  file_ids uuid[] NOT NULL DEFAULT '{}',
  data jsonb NOT NULL, row_hash text NOT NULL,
  batch_id uuid NOT NULL REFERENCES legacy_batches(id), updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (entity, old_id)
);
```
- ماكو `DELETE` بأي منها (trigger مثل باقي التطبيقات). `legacy_records` و`legacy_map` يتحدثون بالتكرار (`data`، `row_hash`، `last_batch`) — ما ينمسحون.
- الأرشيف بيه رواتب؟ لا — ملفات الرواتب ما عدها صفوف history إلا 07 (تكاليف قديمة)؛ تنحفظ بـ`legacy_records` بـ`entity='payroll_fixed_costs'` وقراءتها للمالك بس.

### ٧.٣ الترتيب والمعاملات
1. `manifest.json` ← `00_files.csv` (الملفات تنحفظ أول) ← `01`…`68` بالرقم ← `90`…`93` (الذكاء — آخر شي، يحتاج الفريق جاهز).
2. **كل كيان حي بمعاملة وحدة** (الحجز ويا كادره ومراحله وتقريره وصوره وتدقيقه؛ العرض ويا نسخته وبنوده؛ المشروع ويا دفعاته وأحداثه). يفشل ← ترجع معاملته بس، والصف ينكتب خطأ، والباقي يكمل.
3. صف يأشر على صف **انرفض** أو **ما موجود** (لا بالحزمة ولا بالـmap من دفعة قبل) ← `E_REF_REJECTED` / `E_REF_MISSING` «{file} سطر {line}: يأشر على {ref_file} {old_id} اللي ما انقبل/ما موجود».
4. **الفحص = نفس التطبيق بلا كتابة:** الفحص يمشي كل القواعد (بالـSQL داخل معاملة تنرجع `ROLLBACK` بالآخر، أو بالتحقق بالكود) حتى «راح ناخذ» يطابق اللي يصير فعلاً بالتطبيق. تطبيق دفعة تغيّر الجديد بعد فحصها (أكثر من ساعة، أو دفعة ثانية انطبقت) ← «عيد الفحص — البيانات بالجديد تغيّرت».
5. دفعة وحدة تنطبق بوقت واحد (`pg_advisory_xact_lock` على رقم ثابت للتطبيق).
6. `audit.Record` وحد لكل ملف بالتطبيق (`legacy.import`، الهدف اسم الملف، التغييرات = الأعداد)، ووحد للدفعة كلها.

### ٧.٤ التكرار (الرفع مرة ثانية)
| حالة الصف | النمط U | النمط I | النمط B | النمط A | النمط M |
|---|---|---|---|---|---|
| مو بالـmap | ينشئ | ينشئ | يكتب الحركة | يكتب الأرشيف | يطابق |
| بالـmap ونفس `row_hash` | «بلا تغيير» | «بلا تغيير» | الفرق صفر | «بلا تغيير» | — |
| بالـmap و`row_hash` تغيّر | يحدّث الأعمدة المسموحة بس (المكتوبة بكل ملف) | ينترك + `W_IMMUTABLE_CHANGED` «{file} {old_id} تغيّر بالقديم بس بالجديد ما يتعدل — صحّحه بالجديد» | يكتب الفرق | يحدّث | يعيد المطابقة |
| صف **history** صار **live** (انفتح بالقديم) | — | ينشئ بالحي + الأرشيف يبقى | — | — | — |
| صف **live** صار **history** (انحسم بالقديم بعد التصدير الأول) | — | **ما يتغير بالجديد** + `W_CLOSED_IN_OLD` «{code} انحسم بالقديم بعد النقل — كمّله بالجديد» | — | — | — |
| صف بالـmap واختفى من الملف | ينترك + `W_MISSING_FROM_FILE` | نفسها | نفسها | نفسها | — |

> الفكرة: بفترة التجربة (النظامين سوة) المالك يصدّر ويستورد كل يوم؛ البيانات الأساسية تتحدث، والشغل الحي ما ينكتب فوگه — اللي تغيّر يطلع بالتقرير.

### ٧.٥ رموز الأخطاء والتنبيهات (الرسائل للواجهة حرفياً)
| الرمز | المستوى | الرسالة |
|---|---|---|
| `B_FORMAT_VERSION` | block | «نسخة ملف التصدير ({v}) مو مدعومة — صدّر من جديد من النظام القديم» |
| `B_NO_MANIFEST` | warning | «ماكو manifest.json — راح نفحص الملفات بلا مقارنة بالأعداد» |
| `B_HEADER` | block | «الملف {file}: العمود {col} ناقص» |
| `B_NOT_CSV` | block | «الملف {file} مو CSV يقرا (تأكد إنه محفوظ CSV UTF-8)» — وكمان ملف بالـZIP خربان «ما ينقرا من الـZIP (خربان) — صدّر من جديد» |
| `B_TOO_BIG` | block | «الملف {file} أكبر من 200 ميغا — قسّمه أو صدّر من جديد» · «ملفات الـCSV سوا أكبر من 1024 ميغا — ارفعها على دفعات» (12-07: كان ينقص ساكت) |
| `B_SALARIES_NOT_OWNER` | — | (ما يوصل — 404) |
| `B_NO_ACTIVE_ORG` | block | «ماكو هيكل مفعّل بالجديد — فعّل الهيكل أول» |
| `W_ENCODING_1256` | warning | «الملف {file} مو UTF-8 — قريناه كـWindows-1256، تأكد من العربي» |
| `W_FILE_EDITED` | warning | «الملف {file} متعدل بعد التصدير — راح نفحصه كله» |
| `W_UNKNOWN_COLUMN` | warning | «العمود {col} بالملف {file} مو معروف — تجاهلناه» |
| `E_DUP_OLD_ID` | error | «{old_id} مكرر بالملف» |
| `E_REQUIRED` | error | «العمود {col} لازم» |
| `E_TYPE` | error | «{col}: القيمة «{v}» مو {type}» |
| `E_DATE_AMBIGUOUS` | error | «{col}: التاريخ «{v}» يحتمل يوم/شهر — اكتبه YYYY-MM-DD» |
| `E_ENUM` | error | «{col}: «{v}» مو من القيم المقبولة ({list})» |
| `E_PHONE` | error | «رقم الهاتف {v} مو عراقي صحيح (لازم 07 + 9 أرقام)» |
| `E_NAME_4` | error | «اسم الزبون «{name}» مو رباعي — كمّله، أو اكتب org بعمود kind إذا شركة/جهة» |
| `E_USERNAME` / `E_USERNAME_TAKEN` | error | «اسم الدخول «{v}» ما يصلح…» / «اسم الدخول «{v}» مأخوذ بالجديد» |
| `W_USERNAME_CHANGED` | warning | «اسم الدخول «{v}» ما يصلح بالجديد — صار «{new}»» |
| `E_PHONE_TAKEN` | error | «الهاتف {v} لموظف ثاني بالجديد ({name})» |
| `E_ORG_UNMAPPED` / `E_ORG_NO_POSITION` / `E_POSITION_TAKEN` | error | (القسم ٦ ملف 01/02/04) |
| `E_SERVICE_UNMAPPED` | error | «الخدمة «{name}» ما إلها مقابل بالجديد — اكتب رمزها بعمود v2_service_code» |
| `E_REF_MISSING` / `E_REF_REJECTED` | error | «يأشر على {ref_file} {old_id} اللي ما موجود / ما انقبل ({reason})» |
| `E_SCOPE_MISMATCH` | error | «{old_id}: الحالة «{status}» ما تطابق {scope}» |
| `E_FILE_TYPE` / `E_FILE_HASH` / `E_FILE_MISSING` | error | «نوع الملف ما ينقبل…» / «الملف تخربط بالنقل» / «الملف {zip_path} مو بالحزمة» |
| `E_CREDIT_NO_BOOKING` / `E_CREDIT_OVERPAID` | error | (ملف 46/47) |
| `E_PETTY_HOLDER` / `E_PETTY_CEILING` | error | (ملف 52) |
| `E_LEAVE_NO_UNIT` | error | (ملف 56) |
| `E_SERVICE_REJECTED` | error | رسالة خدمة الجديد نفسها |
| `E_DB` | error | «القاعدة رفضت: {رسالة القيد العربية}» — رسائل الـtriggers بالجديد عربية أصلاً؛ والـCHECK تتحول برمز القيد لرسالة (`httpx.Fail` 23514) |
| `W_ACTOR_FALLBACK` | warning | «{n} صف بلا صاحب بالقديم — انسجلوا باسمك» |
| `W_LINKED_EXISTING` / `W_CUSTOMER_LINKED` / `W_DUPLICATE_PHONE` | warning | (ملف 03/15) |
| `W_STATE_DOWNGRADED` / `W_DEFAULT_DURATION` / `W_DEFAULT_DUE` | warning | (ملف 40/23) |
| `W_AUDIT_SKIPPED` / `W_AUDIT_NO_INVOICE` / `W_CREDIT_NOT_AUDITED` / `W_CREDIT_NO_BOOKING` / `W_CREDIT_PAID_DIFFERS` | warning | (12-07، ملفات 40/45–47) — شوف ٦.٤٥أ و46–47 |
| (12-07) أي صف حي ينرفض | — | ينحفظ بالأرشيف كمان (رسالته تنتهي «انحفظ بالأرشيف لحد ما يتصلّح») — ما يختفي؛ ولما ينقبل برفع جاي، صف الأرشيف يبقى وعنوانه يبدي «↪️ انتقل للجديد» |
| `W_PARTIAL` | warning | (12-07، ملف 40) «الحجز {code} «شغل جزئي» بالقديم — دخل «بالشغل» ويا تقرير التوقف؛ الليدر يكمّله (أو يأجله لزيارة ثانية)» |
| `E_SETUP` | error | (12-07) شي لازم ينسوّى بالجديد قبل الاستيراد (٧.٧) — مثل نوع الحجز: «نوع الحجز «{v}» مو موجود بقائمة «أنواع الحجز» بالجديد — ضيفه بالقوائم المرجعية برمز {code} وعيد الفحص» |
| `W_CUSTOMER_AS_ORG` / `W_ORG_NO_CONTACT` | warning | (12-07، ملف 15) «الزبون «{name}» مو رباعي / يبين اسم جهة وعمود kind فاضي — دخل «جهة»؛ إذا شخص كمّل اسمه الرباعي واكتب person وعيد الملف» / «الجهة «{name}» بلا اسم مسؤول بالقديم — انكتب «المسؤول»، عدّله من صفحة الزبون» |
| `W_LEADER_NO_POSITION` | warning | (12-07، ملف 04) «{name} ليدر بالقديم بس وحدته ما بيها منصب ليدر — ضيف منصب برمز {u}_leader وعيد الرفع، لو خليه عضو» |
| `W_IMMUTABLE_CHANGED` / `W_CLOSED_IN_OLD` / `W_MISSING_FROM_FILE` | warning | (٧.٤) |
| `W_REACTIVATE_MANUAL` | warning | (ملف 03، مراجعة الأمان 12-07) موظف شغال بالقديم وحسابه موقوف بالجديد: إعادة النقل **ما ترجّعه لحاله** (ممكن المالك وقفه بالجديد) — قائمة `staff_reactivate` |
| `W_SALARY_DIFFERS` / `W_SALARY_TWO_VALUES` / `W_ALLOWANCE_MONTHLY` / `W_ALLOWANCE_NO_HOME` | warning | (ملف 05) — بتقرير المالك بس |
| `E_AGENT_MISSING` | error | «الوكيل مو موجود — «جهّز الفريق» من صفحة الذكاء أول» (ملفات 90–93) |
| `E_AGENT_UNKNOWN` / `E_AI_NAME` / `E_AI_MEMORY` / `E_AI_REQUEST` | error | (ملفات 90–93 — الرسالة من `agents/legacy.go` حرفياً) |

### ٧.٦ التقرير «راح ناخذ» (شاشة الفحص)
لكل ملف بطاقة: **اسم الملف بالعربي** («👷 الموظفين»…) · «جديد {n} · تحديث {n} · بلا تغيير {n} · للأرشيف {n} · مرفوض {n}» · أول 5 أخطاء بأمثلة وزر «⬇️ كل الأخطاء (إكسل)» · وتحتها **الأشياء اللي تحتاج شغل بعد النقل** (قوائم):
«حجوزات تحتاج بنود» · «حجوزات نزلت حالة» · «موظفين بلا منصب» · «موظفين بلا كلمة سر» (كلهم — تذكير بالتعيين) · «مصاريف معلقة يرفعوها من جديد» · «آجل ما انقبل» · «برقبة موظفين من الدوّار» · «متابعات جودة معلقة على حجوزات قديمة» · «عقود صيانة بلا بنود».
زر «✅ طبّق» يبين بس إذا ماكو `block`، ويسأل تأكيد (`askConfirm`) بالأعداد. الأخطاء ما تمنع التطبيق — الصفوف الغلط تنترك وتنصلّح وتنرفع مرة ثانية.
(12-07) وقوائم كمان: «حجوزات إنجاز جزئي» (`W_PARTIAL`) · «زبائن دخلوا جهة» (`W_CUSTOMER_AS_ORG`) · «ليدرية بلا منصب ليدر» (`W_LEADER_NO_POSITION`).

### ٧.٧ قائمة المالك قبل الاستيراد (12-07 — من بروفة النقل ١)
اللي يخلي الرفع الأول يمشي بلا رفض بالجملة. كلها **بالجديد** (المستورد ما يسوي هيكل ولا قوائم — ٠.٦):
1. **الخدمات (ملف 12):** بالبروفة 19 من 27 خدمة قديمة انرفضت `E_SERVICE_UNMAPPED` (كل الديكور وغيرها). سوّيها بصفحة الخدمات، لو اكتب رمزها بعمود `v2_service_code`. فئات الخدمات بالجديد: `gps`، `dashcam`، `cctv`، `solar`، `network`، `smart_home`، `alarm`، `decor`، `other` — **الحريق ← `alarm`**؛ **البصمة والانتركم** ماكو إلهن فئة (بالبروفة نزلن `other`) — سؤال ١٠.٩.
2. **أنواع الحجوزات (الإعدادات):** `install`، `maint`، وكمان `internal`، `solar`، `survey`، `complaint`، `decor` إذا بالقديم حجوزات منها (ملف 40 `booking_type`).
3. **أنواع الشكاوي (الإعدادات `complaint_types`):** رمز لكل `type` قديم بحروف صغيرة (ملف 60) — وإلا الشكوى تدخل بلا نوع + تنبيه.
4. **منصب الليدر:** بكل وحدة بيها ليدرية، منصب رمزه `<u>_leader` (أكثر من شخص) — ٦.٤ب.
5. **الهواتف الغلط:** افتح «⬇️ كل الأخطاء» بعد أول فحص، صحّح `E_PHONE` بالإكسل (مثل `078012`) وارفع الملف مرة ثانية — التكرار آمن (٧.٤).
6. **الزبائن الجهات:** راجع عمود `kind` بملف 15 قبل الرفع — المصدّر يقترح `org` بكلمات الجهة، والباقي اللي مو رباعي يدخل جهة بتنبيه؛ بدّل اللي غلط، واكتب `contact_name` إذا تعرف المسؤول.

---

## ٨. ترتيب ملفات الحزمة (مرجع سريع)

| # | الملف | المصدر بالقديم | الهدف بالجديد | النمط | live / history |
|---|---|---|---|---|---|
| 00 | files | (كل الملفات) | `files` | U | — |
| 01 | org_divisions | `OrgDivision` | `org_units` (division) | M | — |
| 02 | org_units | `OrgUnit` | `org_units` (unit) | M | — |
| 03 | employees | `Employee` | `accounts`، `profiles`، `profile_photos`، `attendance_schedules`، `employment_contracts` | U | — |
| 04 | org_assignments | `OrgAssignment` | `org_position_assignments` | I | ساري / منتهي |
| 05 🔒 | employee_salaries | `Employee.salary`، `CostEmployee` | `payroll_salaries`، `payroll_profiles` | I/U | — |
| 06 🔒 | payroll_config | `CostConfig`، `MoneySplitConfig` | `payroll_config` | U | — |
| 07 🔒 | payroll_fixed_costs | `CostExpense` | `payroll_fixed_costs` | I | آخر شهر / الأقدم |
| 08 🔒 | payroll_downtime | `DowntimePeriod` | `payroll_downtime` | I | — |
| 09 | skills | `Skill` | `settings_items(skills)` | U | — |
| 10 | employee_skills | `EmployeeSkill` | `employee_skills` | U | — |
| 11 🔒 | remote_plans | `RemoteHoursPlan` | `remote_plans` | I | — |
| 12 | services | `Service` | `services` | M | — |
| 13 | service_prices_old | أسعار القديم | `service_price_items` + `service_prices` | U | — |
| 14 | service_standard_times | `ServiceStandardTime` | `eval_standard_times` | I | — |
| 15 | customers | `Customer`، `VipCustomer` | `customers` | U | — |
| 16 | gps_customers | `GpsCustomer` | `customers` | U | — |
| 17 | suppliers | `Supplier`، `TechSupplier` | `suppliers` | U | — |
| 18 | supplier_contacts | `SupplierContact` (+ `SupplierRating`) | `supplier_contacts` | I | التقييم أرشيف |
| 19 | stock_products | `Material`، `Product` | `stock_products` | U | — |
| 20 | stock_balances | `Material.stockQty` | `stock_moves` (adjust) | B | — |
| 21 | tool_items | قالب العدة، `OnDemandTool`، كتالوج الفريق | `tool_items`، `tool_moves` | U/B | — |
| 22 | tool_personal | `PersonalTool` | `tool_personal` | U | — |
| 23 | tool_custody | `ToolRequest` | `tool_custody` | I | مستلمة ما رجعت / الباقي |
| 24 | vehicles | `Vehicle` | `fleet_vehicles` | U | — |
| 25 | vehicle_documents | `VehicleDocument` | `fleet_documents` | U | — |
| 26 | vehicle_logs | `VehicleLog` | `fleet_logs` | I | آخر 12 شهر |
| 27 | vehicle_parts | `VehiclePart` | `fleet_parts` | I | ما تبدلت |
| 28 | vehicle_missions | `VehicleMission` | `fleet_missions` | I | مفتوح + آخر 3 أشهر |
| 29 | vehicle_incidents | `VehicleIncident` | `fleet_incidents` | I | مفتوح |
| 30 | vehicle_reservations | `VehicleBooking` | `fleet_reservations` | I | معلق/موافق للمستقبل |
| 31 | vehicle_daily | `VehicleDailyRating`، `VehicleWashLog` | `fleet_ratings`، `fleet_washes` | I | شهر التقييم |
| 32 | gps_sims | `SimCard` | `gps_sims` | U | — |
| 33 | gps_devices | `GpsDeviceRequest` (+ `CustomerGpsInfo`) | `gps_devices` | U | غير المرفوض |
| 34 | gps_prices | `GpsSubscriptionPrice` | `gps_prices` | I | آخر سعر |
| 35 | gps_renewals | `GpsRenewalRequest` | `gps_renewals` | I | المعلق |
| 36 | gps_followups | `GpsRenewalFollowUp` | `gps_followups` | I | — |
| 37 | gps_maintenance | `GpsMaintenanceRequest` | `gps_maintenance` | I | المفتوح |
| 38 | quotations | `Quotation` (+ `QuotationVersion`) | `quotations`، `quotation_versions` | I | جديد/مرسل ساري |
| 39 | quotation_items | `QuotationItem` | `quotation_lines` | I | ويا العرض |
| 40 | bookings | `Booking` (+ `BookingService`) | `bookings`، `booking_events` | I | ٦.٤٠ |
| 41 | booking_crew | `BookingAssignment` (+ الزيارات) | `booking_crew` | I | ويا الحجز |
| 42 | booking_stages | `BookingStageProof` | `booking_stages` | I | ويا الحجز |
| 43 | booking_reports | `WorkReport` (+ التقدم والكشف) | `booking_reports` | I | ويا الحجز |
| 44 | booking_photos | `WorkPhoto`، `SurveyPhoto`، `CustomerBookingPhoto` | `booking_photos` | I | AFTER للحي |
| 45 | booking_audits | `LeaderInvoice` (+ المواد والتعديلات) | `booking_audits`، `booking_audit_versions` | I | ويا الحجز |
| 46 | credits | `CreditSale` | `credits` | I | باقي عليه |
| 47 | credit_payments | `CreditPayment` | `credit_payments` | I | ويا الآجل |
| 48 | projects | `Project`، `ProjectContractValue` | `projects` | I | غير المكتمل/المرفوض |
| 49 | project_payments | `ProjectPayment` | `project_payments` | I | ويا المشروع |
| 50 | project_events | `ProjectStageLog`، `ProjectDelayReason` | `project_events` | I | ويا المشروع |
| 51 | expenses | `Expense`، `ExpensePurchase` | أرشيف | A | — |
| 52 | petty_boxes | `RevolvingFund` | `petty_boxes`، `petty_moves` | I | الفعال |
| 53 | petty_moves | `RevolvingFundTxn` | أرشيف | A | — |
| 54 | vouchers | `PaymentVoucher` | أرشيف + `voucher_counters` | A | — |
| 55 | leave_balances | `Employee.monthlyLeaves` + `LeaveRequest` | `leave_balance_entries` | B | السنة |
| 56 | leave_requests | `LeaveRequest` | `leave_requests` | I | معلق + معتمد بنافذة الدوام |
| 57 | late_excuses | `LateExcuse` | `eval_late_excuses` | I | شهر التقييم |
| 58 | attendance | `Attendance` (+ `AttendanceAuto`) | `attendance_checkins` | I | آخر 3 أشهر (الأقدم ما يطلع) |
| 59 | remote_sessions | `RemoteWorkEntry` | `remote_sessions` | I | شهر التقييم |
| 60 | complaints | `Complaint` | `complaints` | I | المفتوحة |
| 61 | complaint_events | `ComplaintEvent` | `complaint_events` | I | ويا الشكوى |
| 62 | quality_followups | `QualityFollowUp` | `quality_followups` | I | معلقة على حجز حي |
| 63 | maintenance_contracts | `MaintenanceContract` | `maintenance_contracts` | I | الفعالة |
| 64 | eval_ratings | `CrewRating`، `StaffRating` | `eval_ratings` | I | شهر التقييم |
| 65 | eval_tasks | `ExtraTask` | `eval_tasks` | I | المفتوحة + الشهر |
| 66 | eval_reports | `DailyWorkReport` | `eval_reports` | I | شهر التقييم |
| 67 | it_assets | `ItAsset`، `ItAssetLog` | `it_assets`، `it_asset_logs` | U | — |
| 68 | repair_tickets | `DeviceMaintenanceTicket` | `repair_tickets` | I | ما تسلّمت |
| 90 | ai_agent_names | `AiAgentName` | `agent_profiles.name_ar` | U | — |
| 91 | ai_lessons | `MatrixLesson` | `agent_memory` (lesson، ينتظر المالك) | I | الفعّالة / الباقي أرشيف |
| 92 | ai_guide_rules | `MatrixGuideRule` | `agent_memory` (guide، ينتظر المالك) | I | المفعّلة / الباقي أرشيف |
| 93 | ai_dev_requests | `AiSuggestion` | `agent_requests` (dev، جديد) | I | المفتوحة / المحسومة أرشيف |

---

## ٩. المطابقة — «هل الجديد صار مثل القديم؟»

المصدّر يحسب بـ`manifest.checks` (بنفس اللقطة) والمستورد يحسب نفسها من الجديد بعد التطبيق (`GET /legacy/reconcile`)، والشاشة تبين ✅ أو ❌ ويا الفرق والسبب (الصفوف المرفوضة اللي تفسّره):

| الفحص | بالقديم (`manifest.checks`) | بالجديد |
|---|---|---|
| `employees_active` | موظفين `ACTIVE` بلا إيقاف **وغير `OWNER`** (12-07) | حسابات `staff` فعالة منقولة (غير المالك) |
| `employees_with_position` | موظفين **`ACTIVE` بلا إيقاف** عندهم تعيين ساري (12-07) | حسابات عندها تعيين ساري (من الـmap) |
| `customers` | عدد `Customer` + `GpsCustomer` بأرقام مختلفة | زبائن بالـmap (مميزين) |
| `bookings_open_by_status` | `{PENDING, WAITING, CONFIRMED, IN_PROGRESS, COMPLETED_UNAUDITED}` — `WAITING` = الحالة `WAITING` أو `PENDING` ويا `waitingSince`؛ **`PARTIAL` ينعد ويا `IN_PROGRESS`** (12-07، لأن يدخل «بالشغل» — ٦.٤٠أ) | `{new, waiting, confirmed, in_progress, done}` للمنقولة — والفرق = النازلة حالة (بالتقرير) |
| `credits_open_count` / `credits_open_remaining` | عدد ومجموع الباقي (دينار) | نفسها من `credits` + `credit_payments` الفعالة |
| `projects_by_stage` | عدد لكل مرحلة (بعد ٦.٤٨أ) | `projects.stage` |
| `project_payments_total` | مجموع الدفعات غير الملغية للمشاريع الحية | نفسها |
| `quotations_open` | `NEW`+`SENT` الساري | `draft`+`issued` |
| `petty_balance` | `RevolvingFund.balance` الفعال | مجموع `petty_moves` للصناديق المنقولة |
| `stock_qty` | `{code: qty}` | مجموع `stock_moves` بالموقع `main` لكل مادة |
| `tools_store` / `tools_out` | المتوفر / المستلم | `tool_moves` / `tool_custody` المفتوحة |
| `gps_active_subscriptions` | `subscriptionStatus='ACTIVE'` و`status` ∈ `APPROVED`/`DELIVERED` و`subscriptionEnd ≥ اليوم` (12-07: المعلّق بلا تواريخ كان ينحسب) | `gps_devices` غير الملغية بـ`sub_end ≥ اليوم` |
| `vehicles_active` / `vehicle_docs_expiring_30d` | — | — |
| `leaves_pending` | `PENDING`+`PRELIMINARY` | `leave_requests` معلقة منقولة |
| `attendance_days_3m` | أيام حضور من `attendance_from` | `attendance_checkins` منقولة |
| `complaints_open` | `NEW`+`IN_PROGRESS` | `new`+`in_progress` |
| `salaries_total` 🔒 | مجموع `Employee.salary` للفعالين | مجموع `payroll_salaries` السارية للمنقولين — **للمالك بس** |

**الهدف:** كل سطر ✅، أو ❌ بسبب مكتوب بالتقرير (صف مرفوض ينتظر تصحيح، أو قاعدة جديدة مقصودة — مثل «مخرجات القديم مو شرط صحيحة»). المطابقة اليومية بفترة التجربة (MIGRATION-PLAN ٥.٣) تعيد نفس الجدول.

---

## ١٠. أسئلة لدازاي (القرارات الافتراضية مكتوبة فوگ — تمشي لحد ما تگول غيرها)
1. **الحجوزات المسكّرة** تروح أرشيف (تبين بقصة الزبون والبحث بالرقم القديم) مو جداول حية — لأن الجديد ما يقبل حجز «مسكّر» بلا أدلة مراحله. موافق؟
2. **المنجزة بلا اعتماد** أقدم من 90 يوم ← أرشيف (ما تدخل طابور المحاسب بالجديد). الرقم 90 زين؟
3. **الآجل المفتوح** على حجز ما عنده دليل إنجاز ← ينرفض وينكتب بالتقرير (ما نخترع مراحل). شلون تريد نتعامل وياه؟
4. **المصاريف المعلقة** ما تنقل (الجديد يحتاج إيصال) — صاحبها يرفعها من جديد. موافق؟
5. **الصندوق الدوّار:** سقف الصندوق وماسكه تكتبهن انت بالملف (القديم ما بيه سقف). والمبالغ اللي «برقبة» موظفين تتسوّى قبل التحويل؟
6. **أرصدة الإجازات:** القديم ما بيه رصيد — اقتراحنا «إجازات الشهر × 12 − المستهلك هالسنة» كافتتاح، بس إذا فعّلت رصيد الاعتيادية بالجديد. موافق؟
7. **سندات الصرف:** تبقى أرشيف والترقيم بالجديد يكمل من آخر رقم قديم. موافق، لو تريد سندات هالشهر تدخل حية؟
8. **مدة الحجز** اللي ما مسجلة بالقديم ← ساعة (افتراضي الجديد) ويا تنبيه. وعهدة العُدد بلا موعد ← أسبوع. موافق؟
9. (12-07) **فئات الخدمات:** البصمة والانتركم ماكو إلهن فئة بالجديد (الحريق ينزل «إنذار» `alarm`). نضيف فئة «دخول وبصمة» (`access`)، لو يبقن «أخرى»؟
10. (12-07) **الإنجاز الجزئي:** الحجز `PARTIAL` بالقديم يدخل الجديد «بالشغل» ويا تقرير التوقف وتنبيه، والمنسق ينسّق الزيارة الجاية. لو تفضّل يدخل «مثبّت» ينتظر الزيارة الجاية؟
