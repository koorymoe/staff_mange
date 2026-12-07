# 🎨 توحيد الواجهات على لغة النظام القديم — v2

> **كلام دازاي (12-07 بالليل):** «تطابقلي بين الشاشات مال النظام، اريد الالوان والترتيبات تاخذهن من هذا النظام القديم، ماريد تسويلي الوان جديدة. على اعتبار انو نظامنا الجديد انبنى من الصفر خطوة خطوة وكلشي مدروس: زر الرجوع المفروض موجود بكل مكان ادخل عليه، نفسه يشبه زر الرجوع بكل خيار، ما يصير بمكان زر الرجوع لونه احمر وجبير وبمكان ثاني مختلف. حتى الحذف نفس الشي. ترتبلي الواجهات على اتم وجه.»

هذا الملف هو **المرجع الوحيد** لشكل الواجهة من هسه. يغلب على قسم «الاتجاه» والألوان بـ`DESIGN.md` (12-04)، وباقي قواعد `DESIGN.md` (الكلام العراقي، الحالات الثلاث، ماكو زر بلا صلاحية، الجداول بطاقات بالموبايل) تبقى مثل ما هي.

**الطريقة:** كل لون ومقاس هنا **مقروء من كود النظام القديم** (`wt-avg/frontend/src`: `index.css`، `ui/classes.ts`، `ui/BackLink.tsx`، `ui/DeleteButton.tsx`، `ui/Modal.tsx`، `ui/StatCard.tsx`، `components/PageHeader.tsx`، `components/EmptyState.tsx`) أو **محسوب من المتصفح** على نسخة قديمة شغّالة (`getComputedStyle` بصفحة الزبائن، فاتح وغامق). ماكو ولا لون مخترع: ألوان Tailwind 4 مكتوبة بالـhex المكافئ لقيمة الـoklch مالتها بالقديم.

**الصور** (مو بالمستودع — بمجلد العمل):
- القديم: `/tmp/claude-0/-home-user/ab9a6f4b-d0a0-53c6-8718-83ae10016613/scratchpad/ui-audit/old/` — الرئيسية، الحجوزات، الزبائن (+غامق +نافذة إضافة)، الموظفين، الدوام، الجرد، الشكاوى، عروض الأسعار، الموردين، الملف، الكتب — كل وحدة `-desk` (1300px) و`-phone` (390px).
- v2: `/tmp/claude-0/-home-user/ab9a6f4b-d0a0-53c6-8718-83ae10016613/scratchpad/ui-audit/v2/` — نفس الأنواع + المشاريع، تطوير الوحدة، تفاصيل حجز.
- النظامين: ولا صفحة بيها سحب جانبي بـ390px (scrollWidth = 390).

---

## ١. لغة النظام القديم (اللي انقرت فعلاً)

### ١.١ الألوان الأكثر استعمالاً (عدّ من ملفات `.tsx` بالقديم)

| الدور | الصنف بالقديم | المرات | hex |
|---|---|---|---|
| خلفية البطاقة | `bg-white` | 1183 | `#ffffff` |
| داخل البطاقة / رأس جدول هادئ | `bg-slate-50` | 450 | `#f8fafc` |
| زر خفيف / شارة محايدة | `bg-slate-100` | 303 | `#f1f5f9` |
| **الكحلي — الزر الرئيسي، التبويب المختار، القائمة** | `bg-[#0f2040]` | 247 (+665 مرة الـhex بكل مكان) | `#0f2040` |
| تحويم الكحلي | `hover:bg-[#1a3a6c]` | 51 | `#1a3a6c` |
| أزرق الشركة (روابط، تركيز، بداية تدرّج) | `brand-500` / `#2c5aad` | 169 | `#2c5aad` |
| نهاية تدرّج رأس الجدول | `brand-800` | — | `#152c58` |
| خلفية الصفحة | `bg-[#f0f4f9]` (`.app-shell`) | — | `#f0f4f9` |
| نص ثانوي | `text-slate-500` | 1395 | `#62748e` |
| تلميح | `text-slate-400` | 1057 | `#90a1b9` |
| نص عادي ثانوي | `text-slate-600` | 944 | `#45556c` |
| نص زر ثانوي | `text-slate-700` | 471 | `#314158` |
| **العناوين** | `text-[#0f2040]` | 370 | `#0f2040` |
| خطر (نص) | `text-red-600` / `text-red-700` | 302 / 306 | `#e7000b` / `#c10007` |
| خطر (سطح) | `bg-red-50` | 256 | `#fef2f2` |
| نجاح (نص) | `text-emerald-700` | 287 | `#007a55` |
| نجاح (سطح / زر) | `bg-emerald-50` / `bg-emerald-600` | 180 / 48 | `#ecfdf5` / `#009966` |
| تنبيه (نص) | `text-amber-700` / `text-amber-800` | 203 / 168 | `#bb4d00` / `#973c00` |
| تنبيه (سطح) | `bg-amber-50` | 198 | `#fffbeb` |
| معلومة | `bg-sky-50` / `text-sky-700` | 94 / 85 | `#f0f9ff` / `#0069a8` |
| حد الحقل | `border-slate-300` | 797 | `#cad5e2` |
| حد البطاقة | `border-slate-200` | 663 | `#e2e8f0` |
| فاصل خفيف | `border-slate-100` | 182 | `#f1f5f9` |

سلّم الكحلي/الأزرق (`@theme` بالقديم): `brand-50 #eef3fb · 100 #d6e2f5 · 200 #adc5eb · 300 #7da3de · 400 #4a7bcb · 500 #2c5aad · 600 #1f4488 · 700 #1a376e · 800 #152c58 · 900 #0f2040`.

### ١.٢ الخط والزوايا والظلال
- **الخط: Tajawal** (400/500/700/900) محفوظ جوّا البرنامج (`frontend/src/fonts.css` + `assets/fonts/*.woff2`) — مو من كوكل. الأساس 16px، وأغلب النص `text-sm` = 14px، والصغير `text-xs` = 12px، والشارات 11px.
- **الزوايا** (عدّ): `rounded-lg` 2020 = **8px** للأزرار والحقول · `rounded-xl` 1307 = 12px · `rounded-2xl` 683 = **16px** للبطاقات والجداول والنوافذ · `rounded-full` 693 للشارات والأقراص.
- **الظلال**: `shadow-sm` 357 (البطاقات) · `shadow` 304 · `shadow-md` 119 (تحويم) · `shadow-xl` (النوافذ). بالغامق الظل يتبدّل بحد `0 0 0 1px rgba(255,255,255,.06)`.

### ١.٣ هيكل الصفحة بالقديم (من الصور)
1. شريط علوي أبيض شفاف `bg-white/80` + ضبابية، ارتفاع 64px، حد سفلي `slate-200/60`.
2. قائمة جانبية كحلية `#0f2040` بلمعة (`glossy-dark`)، العنصر المختار تدرّج `#2563eb → #1e40af` نص أبيض، والباقي `bg-white/4%` نص `blue-100/70`، 13px عريض، زوايا 8px.
3. المحتوى على `#f0f4f9`، حشوة 32px (ديسكتوب) / 12px (موبايل).
4. **«→ رجوع» بأول سطر بكل صفحة عدا الرئيسية** (`GlobalBack` بـ`Layout.tsx`)، على يمين الصفحة، وتحته العنوان.
5. العنوان: أيقونة + نص 24px عريض كحلي، وتحته سطر 12–14px `slate-500`. أزرار الصفحة (إضافة، رفع طلب) على الجهة الثانية (يسار).
6. بطاقات الأرقام الملوّنة (StatCard) ← التبويبات (أقراص) ← بطاقة الفلاتر البيضاء بعناوين ← الجدول برأس كحلي متدرّج.

### ١.٤ شكل كل عنصر بالقديم (القيم المحسوبة من المتصفح)

| العنصر | الشكل بالقديم |
|---|---|
| **رجوع** (`BackLink`/`GlobalBack`) | «→ رجوع»، خلفية `white/90`، حد `#cad5e2`، نص `#314158`، 12px عريض، حشوة 4×12، زوايا 8px. غامق: خلفية `#0b1d38`، حد `rgba(148,163,184,.5)`، نص `#f1f5f9`. **نفسه بكل مكان** (قرار دازاي 11-15). |
| **حذف** (`DeleteButton`) | «🗑️ حذف»، خلفية بيضاء، حد `#ffa2a2` (red-300)، نص `#e7000b`، 12px عريض، حشوة 4×10، زوايا 8px؛ يسأل دائماً `askConfirm(…, {danger, okLabel:'حذف'})` وينقفل لحد ما يخلص («جاري الحذف…»). |
| **رئيسي** (`BTN_PRIMARY`) | كحلي `#0f2040` نص أبيض، تحويم `#1a3a6c`، 14px عريض، حشوة 8×16، زوايا 8px. غامق: `#1e3a6b`، تحويم `#2a4d86`. |
| **ثانوي** (`BTN_GHOST`) | أبيض، حد `#e2e8f0`، نص `#314158`، تحويم `#f8fafc`. |
| **موافقة** (`BTN_SUCCESS`) | `#009966` نص أبيض، تحويم `#007a55`. |
| **خطر صلب** (`BTN_DANGER`) | `#e7000b` نص أبيض، تحويم `#c10007` — زر التأكيد بنافذة الحذف بس. |
| **رفض / إيقاف بالسطر** (`BTN_DANGER_SOFT`) | `bg #fef2f2`، نص `#c10007`، حلقة `#ffc9c9`، 12px، حشوة 6×12. |
| **تنبيه بالسطر** (`BTN_WARN_SOFT`) | `bg #fffbeb`، نص `#973c00`، حلقة `#fee685`. |
| **تفاصيل / تعديل بالسطر** | «👁 تفاصيل» و«✏️»: خلفية `#f1f5f9`، نص `#45556c`، تحويم `#e2e8f0`، 12px عريض، حشوة 6×10، زوايا 8px. المفتوح: كحلي أبيض. |
| **إلغاء** (بالنوافذ) | حد `#cad5e2`، نص `#45556c`، 14px عريض — **بعد** زر التأكيد. |
| **التبويبات** | أقراص: المختار `#0f2040` نص أبيض؛ الباقي أبيض نص `#62748e` (أو `slate-100`)، 14px عريض، حشوة 8×16، زوايا 8px. |
| **الشارات** | `rounded-full`، حشوة 2×8، 11–12px عريض، سطح `-50` ونص `-700` من نفس اللون (مثلاً «عادي»: `#ecfdf5` / `#007a55`). |
| **بطاقة الرقم** (`StatCard`) | سطح ملوّن خفيف `-50/70` وحد `-100`، العنوان 13px أعرض بلون الحبر، الرقم 24px أعرض كحلي، أيقونة بمربع 48px `rounded-2xl` لونه `-100`. |
| **البطاقة** (`card`) | `rounded-2xl border-slate-200 bg-white p-4 shadow-sm`. |
| **الجدول** | غلاف `rounded-2xl` أبيض بحد؛ رأس **متدرّج** `#2c5aad → #152c58` نص أبيض 14px نصف-عريض، حشوة 12×16؛ الكود بخط ثابت `#1f4488`. (الجداول الصغيرة جوّا البطاقات: رأس `slate-50` نص `slate-500` 12px.) |
| **الحقل** (`.inp`) | حد `#cad5e2`، زوايا 8px، حشوة 8×12، 14px؛ التركيز حد `#2c5aad` + حلقة 2px `rgba(44,90,173,.15)`. العنوان فوگه 12px عريض `slate-500`. غامق: `#1a2236` / نص `#e2e8f2` / حد `#38445f`. |
| **الفلاتر** | بطاقة بيضاء `rounded-2xl` بحد، الحقول بصف وكل حقل بعنوانه («بحث»، «الموقع»، «التصنيف»…). |
| **الفراغ** (`EmptyState`) | بالنص: أيقونة 36px (📭)، عنوان 14px عريض، و**السبب** 12px خافت تحته، وزر اختياري. |
| **النافذة** (`Modal`) | خلفية `black/50`، لوحة بيضاء `rounded-2xl` حد `slate-200` `shadow-xl`؛ رأس: العنوان 18px عريض كحلي + «×» (32px، `slate-400`، تحويم `slate-100`) على الجهة الثانية، وخط تحته `slate-100`؛ المتن حشوة 20px؛ الذيل خط فوگ والأزرار. Esc يسد، والضغط برّا يسد إلا وقت الحفظ. |
| **ترويسة متدرّجة** (`PageHeader`) | `from-[#0f2040] to-[#1a3a6c]` نص أبيض — بـ16 صفحة بس (لوحات)، والأغلب الترويسة البسيطة. |

---

## ٢. جرد v2 (12-07)

### ٢.١ زر الرجوع — **ماكو بأي صفحة**
- `ui/kit.tsx › PageHead` ما بيه رجوع، و`Shell.tsx` ما بيه رجوع عام. يعني **كل الـ109 صفحة بـ`lib/pages.ts`** (عدا الرئيسية `/`) ماكو بيها رجوع — الموظف يرجع بالقائمة أو بالشريط التحتاني بس.
- الاستثناء الوحيد: `admin/DevPlans.tsx:83` «→ رجوع للوحدات» بصنف `btn` عادي (مو شكل القديم، وكلمة مختلفة).
- التفاصيل (حجز، مشروع، زبون، صيت، جهاز، صندوق…) تفتح **نافذة** بـ«✕» — هذا صح (النافذة تتسد، ما ترجع)، بس «✕» بـ`kit.tsx` هو `btn ghost sm` و`Letters.tsx`/`Quotations.tsx` يستعملون زر «إغلاق» نصّي — ثلاث أشكال للسد.

### ٢.٢ أشكال الأزرار حسب دورها (عدّ تلقائي: `ui-audit/btninv.cjs`)

| الدور | الأشكال الموجودة بـv2 (عدد) | المشكلة |
|---|---|---|
| **رئيسي** | `btn primary` (70) · `btn primary sm` / `btn sm primary` (24) · `btn primary lg block` (9) · `btn primary lg` (3) | لونه `#2c5aad` (الأزرق) مو الكحلي؛ ترتيب الأصناف مختلف. |
| **حفظ** | `btn primary` (41) · `btn sm` (2: PayrollB:118، Projects:256) · `btn` (Me:248) · `btn primary sm` · `btn primary lg` | ثلاث حفظات رمادية بدل كحلية. |
| **إضافة** | `btn primary` (24) · `btn` (6) · `btn sm` (2) · `btn primary sm` (2) · `btn ghost sm` (1) | خمس أشكال؛ الكلمة: «+ زبون»، «+ إضافة حد»، «+ بند»، «إضافة». |
| **تعديل** | `btn sm` (10) · `btn` (3) · `btn ghost sm` (3) · `btn sm ghost` (3) · `btn primary` (Me:39) | خمس أشكال؛ «تعديل» / «✏️ تعديل» / «✏️» بس. |
| **حذف/شيل/طرح/سحب** | `btn sm danger` (Paths) · `btn danger` (Structure:121) · `btn` (DevPlans:34) · `btn sm` (Me:51) · `btn block` (FleetB:318) · `btn ghost danger` (Design:167 أرشفة، ITAssets:141 تقاعد) · `btn sm danger` (Grants:46 سحب، Gps:321 حرق) | **سبع أشكال** للإزالة. |
| **رفض** | `btn danger` (5: Approvals، Requests، Letters، FleetB، Projects) · `btn sm` (Complaints:165، Payroll:259) · `btn sm danger` (Bookings:472) · `btn sm ghost` (Gps:285) · `btn` (Quotations:228) | خمس أشكال؛ الموافقة جنبه زرگة (`primary`) بدل خضرة. |
| **إلغاء (سد النموذج)** | `btn` (dialogs، Me:135) · `btn ghost` (Media، Training) · `btn ghost sm` (FinanceB:324) · `btn sm ghost` (Fleet، Gps) | |
| **إلغاء سجل** (حجز، مشوار، سند، عقد، ساعات) | `btn danger` (Bookings:320) · `btn sm danger` (ui/remote.tsx:33) · `btn` (Repairs:93، FleetB:63) · `btn sm` (Employment:63) · `btn sm ghost` (Fleet:39، Fleet:324) | نفس كلمة «إلغاء» تعني «سد النافذة» ومرة «ألغِ السجل». |
| **أزرار حمرة مو حذف** | `btn danger`: «⏸️ إيقاف» (Contracts:109)، «⚠️ بيه مشكلة» (Followups:96)، «🛠️ بلّغ عن عطل» (ITAssets:183)، «↩ إرجاع بملاحظات» (DevPlans:178، Design:242)؛ `btn sm danger`: «سدّها — الزبون ما يرد» (Complaints:137) | الأحمر لازم يبقى للإزالة/الرفض بس. |
| **تنبيه** | `btn warn` (Fleet:65 «🚨 عطل») | |
| **رجوع لمرحلة** | `btn` «↩ رجوع» (Projects:189) | كلمة «رجوع» لفعل مو تنقّل — تلخبط ويا زر الرجوع. |

### ٢.٣ ألوان مو من لوحة القديم (`web/src/index.css` + الصفحات)
- **الفاتح:** `--primary #2c5aad` كزر (القديم الزر كحلي `#0f2040`)، `--primary-hover #244c94`، `--bg #f4f6fb` (القديم `#f0f4f9`)، `--surface-2 #f2f5fa`، `--surface-3 #e9eef6`، `--border #e1e7f0`، `--border-strong #cbd5e3`، `--text #0f1b2d`، `--text-2 #4b5a73`، `--text-3 #8592a8`، `--primary-soft #eaf0fb`، `--danger #d23b2f`، `--danger-soft #fdecea`، `--ok #0f8a5f`، `--ok-soft #e4f5ee`، `--warn #b86e00`، `--warn-soft #fff3dc`، `--sidebar-text #c3cee3`، `--sidebar-muted #7d8db0`، `--sidebar-active #1c3466`، مؤشر القائمة `#7fa6f0`، تدرّجات الشعار والأفاتار `#3d6fd0 / #1c3466 / #1f468f`.
- **الغامق كله جديد:** `#0d1424 #162036 #1d2942 #26344f #2c3a57 #3d4d6e #eef2f9 #b8c3d6 #8b98b0 #4c7fe0 #5f8de6 #1f3157 #ff8077 #3a1b1d #45d39a #143326 #f5b950 #3a2d12 #8db0f5 #0a101d #1d2a45`.
- **بالصفحات:** `admin/PayrollB.tsx:19` و`:218` `var(--accent, #2563eb)` — **`--accent` مو معرّف** فيطلع `#2563eb` دائماً؛ `:19` `var(--ok, #16a34a)`؛ `:192` `var(--danger, #dc2626)`.
- **الخط:** IBM Plex Sans Arabic (القديم Tajawal).
- **الزوايا:** الزر 10px (القديم 8)، النافذة 20px (القديم 16)، الشارة كبسولة ✓.

### ٢.٤ الترويسات والترتيب
- `PageHead` موحّد بـ108 مكان ✓، بس: `admin/FleetB.tsx:308` (غسل السيارات) كاتب `.page-head` بإيده؛ `pages/Home.tsx:41` عنوانه بإيده (مقبول — الرئيسية).
- العنوان بلا أيقونة ولون `--text` الأسود-الكحلي (القديم: أيقونة + كحلي `#0f2040`).
- **التبويبات نوعين:** شريط بخط تحت (`role="tablist"` بـ28 ملف) و`.seg` رمادي (10 ملفات) — القديم نوع واحد (أقراص كحلية).
- **الفلاتر:** `card row` بحد منقّط وخلفية رمادية بلا عناوين (10 ملفات) — القديم بطاقة بيضاء بعناوين.
- **بطاقات الأرقام** `.stat` بيضاء والرقم ملوّن — القديم سطح ملوّن + أيقونة + رقم كحلي.
- **رأس الجدول** `surface-2` رمادي — القديم كحلي متدرّج للجداول الرئيسية.
- **الفراغ:** `card empty` بـ83 مكان (أيقونة 🗂️ ثابتة بالـCSS، بلا سبب) + `hint` «ماكو…» بـ25 مكان — القديم `EmptyState` بسبب.
- **مسافات بالإيد:** 512 `style={{…}}` (`marginTop` بعشر قيم: 0/4/6/8/10/12/14/16/24/32؛ `maxWidth` بـ15 قيمة). الأكثر: `Solar.tsx` 28، `Projects.tsx` 22، `PayrollB.tsx` 18، `Letters/Complaints/FleetB/Quotations/Training` 16، `Me/EvalScore` 15، `Audit` 14.
- **البطاقة بخط الحالة** (`.card.is-*`) — مو من القديم بس ألوانه من اللوحة؛ تبقى (تنعرف من نظرة) بألوان القديم.

---

## ٣. الرموز (CSS variables) — ألوان القديم بأسماء v2

> **القاعدة:** نخلي **أسماء** المتغيّرات الحالية (حتى الصفحات ما تتغيّر) ونبدّل **القيم** بقيم القديم، ونضيف القليل الناقص. الغامق: دازاي گال 12-04 «الدارك بالقديم غلط وماواضح» — فناخذ **ألوان غامق القديم نفسها** (ماكو لون جديد) بس نرتبها طبقات صح (الصفحة أغمق ← البطاقة ← داخلها) وكل نص ≥ 4.5 تباين، مثل ما القديم سوّى بحبر المعاني.

| المتغيّر | فاتح (القديم) | مصدره | غامق (من غامق القديم) | مصدره |
|---|---|---|---|---|
| `--bg` | `#f0f4f9` | `.app-shell` | `#0b1020` | `html.dark body` |
| `--surface` | `#ffffff` | `bg-white` | `#131a2a` | `html.dark .bg-white` |
| `--surface-2` (داخل البطاقة، رأس هادئ) | `#f8fafc` | slate-50 / `--sf-sunken` | `#182034` | `--sf-sunken` غامق |
| `--surface-3` (تحويم، زر خفيف) | `#f1f5f9` | slate-100 | `#1c2437` | slate-100 غامق |
| `--surface-4` **جديد** (تحويم الخفيف) | `#e2e8f0` | slate-200 | `#26304a` | slate-200 غامق |
| `--border` | `#e2e8f0` | slate-200 | `#26304a` | `--bd-line` غامق |
| `--border-strong` (الحقول) | `#cad5e2` | slate-300 | `#38445f` | حد الحقل غامق |
| `--title` **جديد** (العناوين) | `#0f2040` | `text-[#0f2040]` | `#dbe6f7` | نفس الصنف غامق |
| `--text` | `#1f2937` | `--t-body` | `#d5dce9` | slate-700 غامق |
| `--text-2` | `#62748e` | slate-500 | `#a8b3c9` | slate-500 غامق |
| `--text-3` (تلميح) | `#90a1b9` | slate-400 | `#8f9bb5` | slate-400 غامق |
| `--btn-text` **جديد** (نص الزر الثانوي) | `#314158` | slate-700 | `#d5dce9` | |
| `--soft-text` **جديد** (نص الزر الخفيف) | `#45556c` | slate-600 | `#c2cbdc` | slate-600 غامق |
| `--primary` (الزر الرئيسي، التبويب المختار) | `#0f2040` | `BTN_PRIMARY` | `#1e3a6b` | `html.dark button.bg-[#0f2040]` |
| `--primary-hover` | `#1a3a6c` | | `#2a4d86` | |
| `--primary-text` | `#ffffff` | | `#ffffff` | |
| `--brand` **جديد** (الروابط، التركيز، المؤشرات) | `#2c5aad` | brand-500 | `#9fc0ee` | `text-[#2c5aad]` غامق |
| `--brand-ink` **جديد** (الأكواد، شارة أساسية) | `#1f4488` | brand-600 | `#9fc0ee` | |
| `--primary-soft` | `#eef3fb` | brand-50 | `#121a27` | brand-50 غامق |
| `--thead-from` / `--thead-to` **جديد** | `#2c5aad` / `#152c58` | رأس الجدول | نفسها | ما تنقلب بالقديم |
| `--danger` (زر صلب) | `#e7000b` | red-600 | `#e7000b` | ما ينقلب |
| `--danger-hover` **جديد** | `#c10007` | red-700 | `#c10007` | |
| `--danger-ink` **جديد** (نص أحمر) | `#c10007` | red-700 | `#eba8a8` | `text-red-700` غامق |
| `--danger-soft` | `#fef2f2` | red-50 | `#271212` | |
| `--danger-line` **جديد** | `#ffc9c9` | red-200 | `#673535` | |
| `--danger-edge` **جديد** (حد زر الحذف) | `#ffa2a2` | red-300 | `#633636` | |
| `--ok` (زر الموافقة) | `#009966` | emerald-600 | `#009966` | ما ينقلب |
| `--ok-hover` **جديد** | `#007a55` | emerald-700 | `#007a55` | |
| `--ok-ink` **جديد** | `#007a55` | emerald-700 | `#a8ebd5` | |
| `--ok-soft` | `#ecfdf5` | emerald-50 | `#122720` | |
| `--ok-line` **جديد** | `#a4f4cf` | emerald-200 | `#356756` | |
| `--warn` | `#e17100` | amber-600 | `#e4ce95` | `text-amber-600` غامق |
| `--warn-ink` **جديد** | `#973c00` | amber-800 | `#f2e3bd` | |
| `--warn-soft` | `#fffbeb` | amber-50 | `#272112` | |
| `--warn-line` **جديد** | `#fee685` | amber-200 | `#675935` | |
| `--info` / `--info-ink` | `#0069a8` | sky-700 | `#a8d5eb` | |
| `--info-soft` | `#f0f9ff` | sky-50 | `#122027` | |
| `--info-line` **جديد** | `#b8e6fe` | sky-200 | `#355667` | |
| `--violet-ink` / `--violet-soft` **جديد** | `#7008e7` / `#f5f3ff` | violet | `#bca8eb` / `#181227` | |
| `--sidebar` | `#0f2040` | | `#0f2040` | يبقى كحلي بالوضعين |
| `--sidebar-text` | `rgb(219 234 254 / 70%)` | `text-blue-100/70` | نفسه | |
| `--sidebar-item` **جديد** | `rgb(255 255 255 / 4%)` | `bg-white/[0.04]` | نفسه | |
| `--sidebar-active` | `linear-gradient(to left, #2563eb, #1e40af)` | العنصر المختار | نفسه | |
| `--back-bg` / `--back-border` / `--back-text` **جديد** | `rgb(255 255 255 / 90%)` / `#cad5e2` / `#314158` | `BackLink` | `#0b1d38` / `rgb(148 163 184 / 50%)` / `#f1f5f9` | `html.dark .back-btn` |
| `--input-bg` **جديد** | `#ffffff` | `.inp` | `#1a2236` | `html.dark input` |
| `--overlay` **جديد** | `rgb(0 0 0 / 50%)` | `bg-black/50` | نفسه | |
| `--ring` | `0 0 0 2px rgb(44 90 173 / 15%)` | `.inp:focus` | `0 0 0 2px rgb(159 192 238 / 35%)` | |
| `--shadow-sm` | `0 1px 3px 0 rgb(0 0 0/10%), 0 1px 2px -1px rgb(0 0 0/10%)` | Tailwind `shadow-sm` | `0 0 0 1px rgb(255 255 255/6%)` | الظل يصير حد |
| `--shadow` | `0 4px 6px -1px rgb(0 0 0/10%), 0 2px 4px -2px rgb(0 0 0/10%)` | `shadow-md` | نفس الحد | |
| `--shadow-lg` | `0 20px 25px -5px rgb(0 0 0/10%), 0 8px 10px -6px rgb(0 0 0/10%)` | `shadow-xl` | `0 0 0 1px rgb(255 255 255/8%), 0 20px 40px rgb(0 0 0/50%)` | |
| `--radius` | `16px` | `rounded-2xl` | | |
| `--radius-sm` | `8px` | `rounded-lg` | | |
| `--radius-md` **جديد** | `12px` | `rounded-xl` (أيقونات، بطاقات صغيرة) | | |
| الخط | `'Tajawal', system-ui, sans-serif` | ننسخ `fonts.css` + `assets/fonts/*.woff2` (8 ملفات) من القديم إلى `web/src/assets/fonts` ونشيل `@fontsource/ibm-plex-sans-arabic` | | |

**تُشال:** `--sidebar-muted` يصير `rgb(148 163 184)` (slate-400 الأصلي بالقائمة)، وتدرّجات الشعار `#3d6fd0` تصير `--brand → --primary`. `PayrollB.tsx`: `var(--accent, #2563eb)` ← `var(--brand)`، و`var(--ok, #16a34a)` ← `var(--ok)`، و`var(--danger, #dc2626)` ← `var(--danger-ink)`.

---

## ٤. المواصفة الوحيدة لكل عنصر

> كل عنصر = **مكوّن واحد أو صنف واحد** بـ`web/src/ui/kit.tsx` / `index.css`. الصفحة ما تختار لون ولا مقاس. «المقاس بالموبايل» هو الفرق الوحيد عن القديم: الهدف ≥ 44px للإصبع (قاعدة 7 بـ`DESIGN.md`) — الشكل واللون نفسه.

### ٤.١ رجوع — `<BackButton />` (صنف `.back-btn`)
- **الشكل:** «→ رجوع» بالضبط (ما تتغيّر الكلمة: لا «رجوع للوحدات» ولا «↩»)، `--back-bg` / حد `--back-border` / نص `--back-text`، 12px عريض (700)، حشوة 4px 12px، زوايا 8px، تحويم خلفية `--surface` كاملة. موبايل: ارتفاع 36px.
- **المكان:** أول سطر بالمحتوى، **فوگ العنوان**، على يمين الصفحة (بداية السطر)، وتحته 12px.
- **وين يطلع:** **بكل صفحة عدا الرئيسية `/` وشاشة الدخول.** يتحط **مرة وحدة بـ`Shell.tsx`** فوگ `<Outlet/>` (مثل `GlobalBack` بالقديم) — مو صفحة صفحة، حتى الصفحة الجديدة تاخذه لحالها.
- **الفعل:** إذا أكو تاريخ داخل النظام (`history.state.idx > 0`) ← `navigate(-1)`، وإلا ← `/`.
- **الشاشات الفرعية داخل نفس الصفحة** (مثل محرّر خطة الوحدة بـ`DevPlans.tsx`): ما تحط زر ثاني. تسجّل نفسها بـ`useBack(() => setOpen(null))` والزر العام يرجع خطوة داخلها أول. (الأفضل: تفتح بـ`?open=id` فالرجوع العادي يكفي.)
- **النوافذ ما بيها رجوع** — بيها «×» (٤.١٣).
- كلمة «رجوع» **ممنوعة** لأي فعل ثاني (مثل رجوع المشروع لمرحلة قبل) ← «↩ إرجاع لمرحلة …».

### ٤.٢ حذف / إزالة — `<DeleteButton confirm="…" onConfirm={…} />` (صنف `.btn.del`)
- **الشكل:** خلفية `--surface`، حد `--danger-edge`، نص `--danger` (غامق: `--danger-ink`)، 12px عريض، حشوة 4px 10px، زوايا 8px، تحويم `--danger-soft`. موبايل: ارتفاع 36px.
- **الكلمة:** «🗑️ حذف» افتراضياً. للإزالة اللي مو حذف حرفياً (شيل، طرح المسودة، سحب الاستثناء، إيقاف، أرشفة، تقاعد، حرق الشريحة) **نفس الشكل بالضبط** والكلمة فعلها: «🗑️ شيل»، «🗑️ طرح المسودة»، «⏹ سحب»، «⏹ إيقاف»، «📦 أرشفة».
- **دائماً يسأل** `askConfirm(سؤال, { danger: true, ok: 'حذف' /الفعل/ })` (أو `askInput` إذا يحتاج سبب)، وينقفل وهو يشتغل («جاري…»).
- **المكان:** آخر زر بالسطر/البطاقة (أقصى اليسار)، **بعيد** عن الحفظ. بالنافذة: بالذيل على الجهة الثانية من الحفظ (يسار)، مو جنبه.
- **زر التأكيد** بنافذة السؤال: صلب `--danger` نص أبيض، تحويم `--danger-hover`.

### ٤.٣ رئيسي — `.btn.primary`
- كحلي `--primary` نص أبيض، تحويم `--primary-hover`، 14px عريض، حشوة 8px 16px، زوايا 8px، `--shadow-sm`. موبايل: 44px.
- **واحد بس بكل منطقة** (الترويسة، النافذة، البطاقة). الكبير (`.lg.block`) للخطوة الوحيدة بشاشة الموبايل (مثل «سجّل الحضور»): حشوة 12px، 16px، نفس الألوان، زوايا 12px.

### ٤.٤ ثانوي — `.btn` (بلا إضافة)
- `--surface`، حد `--border`، نص `--btn-text`، تحويم `--surface-2`، نفس مقاس الرئيسي. للتصدير (⬇ إكسل)، الطباعة، «التفاصيل» بالترويسة، الأسهم.

### ٤.٥ خفيف بالسطر — `.btn.soft.sm` (تفاصيل، تعديل، فتح)
- `--surface-3`، نص `--soft-text`، تحويم `--surface-4`، 12px عريض، حشوة 6px 10px، زوايا 8px. المفتوح حالياً (`aria-pressed`): كحلي نص أبيض.
- **تفاصيل:** «👁 تفاصيل» (مو «الملف»/«التفاصيل»/«…»).
- **تعديل:** «✏️ تعديل» دائماً بنص (مو أيقونة لحالها، مو رئيسي، مو ghost). مكانه: أول زر بالسطر بعد «تفاصيل».

### ٤.٦ حفظ
- `.btn.primary` بكلمة «حفظ» (أو «حفظ + الشي»: «حفظ الزبون»، «حفظ الجدول»). **أول** زر بذيل النموذج/النافذة (يمين)، و«إلغاء» بعده. بالنموذج داخل الصفحة: آخر النموذج على اليمين.
- ممنوع حفظ رمادي (`btn sm` / `btn`).

### ٤.٧ إلغاء
- **«إلغاء» لحالها = سد النموذج بلا حفظ:** `.btn` ثانوي (حد `--border-strong`، نص `--text-2`، 14px عريض)، دائماً **بعد** زر التأكيد.
- **إلغاء سجل** (حجز، مشوار، سند، عقد، ساعات بيت): هذا فعل خطر ← شكل `.btn.danger-soft` (٤.٩) وكلمته فيها الشي: «✕ إلغاء الحجز»، «✕ إلغاء السند» — مو «إلغاء» لحالها، ويسأل السبب بـ`askInput`.

### ٤.٨ إضافة
- `.btn.primary` بكلمة «+ إضافة X» (القديم: «+ إضافة زبون»). بالموبايل يجوز «+ X» إذا ضاگ (`aria-label` كامل).
- **المكان:** بالترويسة، الجهة الثانية من العنوان (يسار بالديسكتوب)، وبالموبايل تحت العنوان بعرض كامل. الإضافة داخل قائمة صغيرة جوّا بطاقة (بند، شريحة، توقف): `.btn.soft.sm` «+ بند» بآخر القائمة.

### ٤.٩ قرار: موافقة / رفض
- **موافقة:** `.btn.success` — `--ok` نص أبيض، تحويم `--ok-hover`، «✓ موافقة» / «✓ اعتماد» / «✓ قبول».
- **رفض:** `.btn.danger-soft` — خلفية `--danger-soft`، نص `--danger-ink`، حد 1px `--danger-line`، «✕ رفض». يسأل السبب.
- **ترتيبهم:** موافقة أول (يمين) ثم رفض. بالسطر الاثنين `sm`.
- **تنبيه/مشكلة** (بلّغ عن عطل، بيه مشكلة، الزبون ما يرد، إرجاع بملاحظات): `.btn.warn-soft` — `--warn-soft` / نص `--warn-ink` / حد `--warn-line`. **مو أحمر.**

### ٤.١٠ التبويبات والاختيار — `<Tabs>` (صنف `.tabs`)
- نوع **واحد** بدل `role="tablist"` المخطط و`.seg`: أقراص بصف. المختار `--primary` نص أبيض `--shadow-sm`؛ الباقي `--surface` نص `--text-2` حد 1px `--border`؛ 14px عريض، حشوة 8px 16px، زوايا 8px، فراغ 8px.
- العدد جوّا التبويب: كبسولة 12px (المختار: `rgb(255 255 255/20%)`، الباقي `--surface-3`).
- **المكان:** تحت بطاقات الأرقام وفوگ الفلاتر.
- **الموبايل:** صف واحد يسحب بالعرض **داخله** (ماكو سحب للصفحة)، مو سطرين.
- `.seg` (اختيار من اثنين/ثلاثة داخل نموذج) ياخذ نفس الألوان.

### ٤.١١ الفلاتر — `.filters`
- بطاقة بيضاء (`--surface`، حد `--border`، `--radius`، حشوة 16px)، الحقول بصف يلتف، **كل حقل بعنوانه** فوگه (12px عريض `--text-2`). البحث أول حقل وأعرضه، بعدسة.
- مو منقّطة ومو رمادية.

### ٤.١٢ الشارات — `.badge`
- كبسولة، حشوة 2px 8px، 12px عريض (11px بالجداول)، بلا حد. الألوان (سطح / نص):
  `ok` `--ok-soft`/`--ok-ink` · `danger` `--danger-soft`/`--danger-ink` · `warn` `--warn-soft`/`--warn-ink` · `info` `--info-soft`/`--info-ink` · `primary` `--primary-soft`/`--brand-ink` · `violet` `--violet-soft`/`--violet-ink` · بلا صنف `--surface-3`/`--btn-text`.
- الحالة كلمة + لون دائماً (قاعدة 4).

### ٤.١٣ النافذة — `<Modal>`
- الخلفية `--overlay`. اللوحة `--surface`، حد `--border`، `--radius` (16px)، `--shadow-lg`، أعرض شي 560px (`md`)؛ `lg` 672px للتفاصيل الكبيرة.
- **الرأس:** العنوان 18px عريض `--title`، و«×» بالجهة الثانية: مربع 32px، 20px، لون `--text-3`، تحويم `--surface-3`، `aria-label="سد"`. خط تحته `--surface-3`. **«×» هو الطريقة الوحيدة للسد بالرأس** (مو «إغلاق» نصّي ولا «✕» ghost).
- **المتن:** حشوة 20px، يسحب لحاله.
- **الذيل:** خط فوگه `--surface-3`، الأزرار: الرئيسي/الحفظ ← إلغاء، و(إذا أكو) الحذف بالجهة الثانية.
- **الموبايل:** تطلع من تحت بعرض الشاشة (قاعدة 7 بـ`DESIGN.md` — يبقى، بس بألوان وزوايا القديم: 16px فوگ).
- `askConfirm`/`askInput` نفس اللوحة (`sm` 384px).

### ٤.١٤ الحقول — `.field` + `.input`
- العنوان فوگ: 13px عريض `--text-2`. الحقل: `--input-bg`، حد `--border-strong`، زوايا 8px، حشوة 8px 12px، 14px (16px بالموبايل حتى آيفون ما يكبّر). التركيز: حد `--brand` + `--ring`. الغلط: حد `--danger-edge` والرسالة 12px `--danger-ink` تحته.

### ٤.١٥ بطاقة الرقم — `<Stat tone label value icon? hint? to?>`
- مثل `StatCard` القديم: سطح `--<tone>-soft` (70٪)، حد `--<tone>-line`، `--radius`، حشوة 14px؛ العنوان 13px أعرض بلون `--<tone>-ink`؛ الرقم 24px أعرض `--title`؛ الأيقونة بمربع 48px `--radius` لونه `--<tone>-soft` أغمق شوية؛ إذا قابلة للضغط: سهم «‹» صغير بدائرة بيضاء + ترتفع 2px بالتحويم.
- tones: `slate` (افتراضي) · `blue` (info) · `green` (ok) · `amber` (warn) · `red` (danger) · `violet`.

### ٤.١٦ الجدول
- الغلاف: `--surface`، حد `--border`، `--radius`، `--shadow-sm`، `overflow:hidden`.
- **الجدول الرئيسي بالصفحة:** رأس متدرّج `linear-gradient(to left, var(--thead-from), var(--thead-to))` نص أبيض 14px (600)، حشوة 12px 16px. الخلايا 14px، حشوة 12px 16px، خط فاصل `--surface-3`، تحويم السطر `--surface-2`. الكود: خط ثابت 14px (600) `--brand-ink`.
- **الجدول الصغير جوّا بطاقة/نافذة:** رأس `--surface-2` نص `--text-2` 12px.
- **الموبايل:** يبقى «كل سطر بطاقة» (`tableLabels.ts`) بألوان البطاقة الجديدة.

### ٤.١٧ البطاقة — `.card`
- `--surface`، حد `--border`، `--radius` (16px)، حشوة 16px (20px ديسكتوب)، `--shadow-sm`. خط الحالة (`.is-ok|warn|danger|info|muted`) 4px بلون `--ok|--warn|--danger|--brand|--border-strong`.

### ٤.١٨ الفراغ — `<Empty title reason? action? icon?>`
- مثل `EmptyState` القديم: بالنص، أيقونة 36px (افتراضي 📭)، العنوان 14px عريض `--text`، **السبب** 12px `--text-3` («ماكو حجوزات بهالتصفية — غيّر التاريخ»)، زر اختياري تحته. جوّا `.card`. يبدّل `card empty` و`hint «ماكو…»`.

### ٤.١٩ ترويسة الصفحة — `<PageHead title icon? sub? actions?>`
```
[→ رجوع]                                        ← من Shell، مو من PageHead
[🧾] العنوان (24px عريض، --title)          [ثانوي] [+ إضافة X]
     سطر الشرح (14px، --text-2)
[بطاقات الأرقام]
[التبويبات]
[الفلاتر]
[الجدول / البطاقات]
```
- العنوان + الأيقونة على اليمين، **الأزرار على اليسار** (الرئيسي آخر واحد = أقصى اليسار)، ومسافة تحت الترويسة 20px.
- **الموبايل:** العنوان فوگ، والأزرار تحته بعرض كامل (الرئيسي أول).
- **ترويسة واحدة بكل الصفحات** — ماكو `.page-head` بالإيد، وماكو ترويسة متدرّجة.

### ٤.٢٠ القائمة الجانبية والشريط العلوي
- القائمة: `--sidebar` + لمعة القديم (`radial-gradient(120% 55% at 18% -8%, rgb(255 255 255/14%), transparent 60%)`)، العنصر 13px عريض حشوة 6px 8px زوايا 8px خلفيته `--sidebar-item` ونصه `--sidebar-text`؛ المختار `--sidebar-active` نص أبيض + خط 3px `#7dd3fc` (sky-300) على الحافة.
- الشريط العلوي: `--surface` 80٪ + ضبابية، 64px، حد سفلي `--border` 60٪.

### ٤.٢١ المسافات
بدل 512 `style={{…}}`: سلّم واحد `--s1:4px --s2:8px --s3:12px --s4:16px --s5:20px --s6:24px --s8:32px` وأصناف `.mt-1/2/3/4/6` و`.gap-*`، وعروض الحقول بالفلاتر `.w-sm (160px) .w-md (220px) .w-lg (320px)`. المسافة بين أقسام الصفحة 16px، وبين البطاقات 12px.

---

## ٥. اللي يتغيّر بـv2 (بالترتيب)

### الدفعة أ — الأساس (ملف وحد يقلب أغلب النظام)
1. **`web/src/index.css`**: القيم بالقسم ٣ (فاتح + `:root[data-theme='dark']`)؛ الأصناف الجديدة `.back-btn`، `.btn.del`، `.btn.success`، `.btn.danger` (صلب)، `.btn.danger-soft`، `.btn.warn-soft`، `.btn.soft`، `.tabs`، `.filters`، `.stat` الجديد، رأس الجدول المتدرّج، `.empty` الجديد، النافذة، القائمة؛ تبديل `.row[role=tablist]` و`.seg` بنفس شكل `.tabs` (حتى الـ38 ملف يتبدّلون بلا لمس لحد ما ننظفهم)؛ `.card.row:has(> .input)` يصير شكل `.filters`؛ سلّم المسافات.
   - `.btn.danger` الحالي (سطح أحمر خفيف) يصير **`.btn.danger-soft`**، و`.btn.danger` صلب للتأكيد بس — يعني كل الصفحات اللي تستعمل `btn danger` تتراجع بالدفعة ج.
2. **الخط:** نسخ `wt-avg/frontend/src/fonts.css` + `assets/fonts/*.woff2` إلى `web/src/assets/fonts/`، استيراده بـ`main.tsx`، وشيل `@fontsource/ibm-plex-sans-arabic` (main.tsx:5–8 + package.json).
3. **`web/src/ui/kit.tsx`**: `BackButton` + `useBack`، `DeleteButton`، `Tabs`، `Stat`، `Empty`؛ `PageHead` ياخذ `icon` و`actions`؛ `Modal` بالرأس/الذيل الجديد (`footer`، `size`) و«×».
4. **`web/src/Shell.tsx`**: `BackButton` فوگ `<Outlet/>` لكل مسار غير `/`؛ القائمة بشكل ٤.٢٠.
5. **`web/src/ui/dialogs.tsx`**: زر التأكيد الخطر صلب أحمر، «إلغاء» ثانوي، اللوحة `sm`.

### الدفعة ب — زر الرجوع والترويسات
6. `admin/DevPlans.tsx:83, 132` — شيل «→ رجوع للوحدات» واستعمل `useBack` (أو `?open=`).
7. `admin/Projects.tsx:189` — «↩ رجوع» ← «↩ إرجاع لمرحلة …» (`btn warn-soft`).
8. `admin/FleetB.tsx:308` — `.page-head` بالإيد ← `PageHead`.
9. كل `PageHead` ياخذ أيقونته من `lib/pages.ts` (`icon`) تلقائياً إذا الصفحة ما انطت.

### الدفعة ج — الأزرار حسب الدور (من الجرد ٢.٢ والملحق)
10. **حذف/إزالة ← `DeleteButton`:** `admin/Paths.tsx:74, 163` · `admin/Structure.tsx:121` · `admin/DevPlans.tsx:34` · `pages/Me.tsx:51` · `admin/FleetB.tsx:318` · `admin/Design.tsx:167` (أرشفة) · `admin/ITAssets.tsx:141` (تقاعد) · `admin/Grants.tsx:46` (سحب) · `admin/Gps.tsx:321` (حرق) · `admin/Approvals.tsx:73` و`admin/AttendanceCalendar.tsx:52, 69` و`admin/Fleet.tsx:206` (إيقاف) · `admin/People.tsx:62` (إيقاف حساب — `'btn sm' + ' danger'`).
11. **رفض ← `danger-soft` + موافقة ← `success`:** `pages/Approvals.tsx:153` · `pages/Requests.tsx:101` · `pages/Letters.tsx:126` · `admin/FleetB.tsx:60` · `admin/Projects.tsx:192` · `admin/Complaints.tsx:165` · `admin/Payroll.tsx:259` · `admin/Bookings.tsx:472` · `admin/Gps.tsx:284–285` · `admin/Quotations.tsx:228` · `admin/Evaluation.tsx:209, 252` · `admin/Design.tsx:241` · `admin/DevPlans.tsx:178` · `admin/Finance.tsx:122` (اعتماد) · `pages/Ideas.tsx`.
12. **إلغاء سجل ← «✕ إلغاء الـX» `danger-soft`:** `admin/Bookings.tsx:320` · `ui/remote.tsx:33` · `admin/Repairs.tsx:93` · `admin/FleetB.tsx:63` · `admin/Employment.tsx:63` · `admin/Fleet.tsx:39, 324` · `admin/Gps.tsx:230` · `admin/FinanceB.tsx:324` · `admin/Media.tsx:62` · `admin/Evaluation.tsx:180` · `admin/Training.tsx:72`.
13. **أحمر مو حذف ← `warn-soft`:** `admin/Contracts.tsx:109` (إيقاف ← `DeleteButton` «⏹ إيقاف») · `admin/Followups.tsx:96` · `admin/ITAssets.tsx:183` · `admin/Complaints.tsx:137` · `admin/Design.tsx:242` · `admin/DevPlans.tsx:178` (إرجاع) · `admin/Fleet.tsx:65` (`btn warn` ← `warn-soft`).
14. **حفظ رمادي ← `primary`:** `admin/PayrollB.tsx:118` · `admin/Projects.tsx:256` · `pages/Me.tsx:248`.
15. **تعديل ← `soft sm` «✏️ تعديل»:** `admin/Customers.tsx:174` · `admin/Evaluation.tsx:308` · `admin/Fleet.tsx:204` (و`:385` «تعديل/تقييم» كان `primary`) · `admin/LeaveSettings.tsx:51` · `admin/Contracts.tsx:108` · `admin/ITAssets.tsx:141` · `admin/Quotations.tsx:216` · `admin/PayrollB.tsx:66, 74` · `pages/Regulations.tsx:70` · `admin/Stock.tsx:78` · `admin/Structure.tsx:161` (✏️ لحالها) · `admin/Suppliers.tsx:56` · `pages/Me.tsx:39` (كان رئيسي).
16. **إضافة ← «+ إضافة X» `primary` بالترويسة:** `admin/BookingSettings.tsx:62` · `admin/DevPlans.tsx:114` · `admin/PayrollB.tsx:127, 137` · `admin/Payroll.tsx:138` · `admin/Bookings.tsx:147` · `admin/Evaluation.tsx:171, 222` · والكلمات المختصرة «+ زبون»، «+ مشروع»، «+ عطلة»، «+ شبكة»، «+ سيارة»… بكل الصفحات.
17. **تفاصيل ← «👁 تفاصيل» `soft sm`:** `admin/Customers.tsx` («الملف»)، `admin/Attendance.tsx:40` («التفاصيل»)، `admin/Bookings.tsx:95, 429` («…»)، وكل `setOpen(x.id)}>…`.
18. **«إغلاق» النصّي ← «×» النافذة:** `pages/Letters.tsx:33` · `admin/Quotations.tsx:315` · `admin/Bookings.tsx:383`.

### الدفعة د — التبويبات، الفلاتر، الأرقام، الفراغ، الجداول
19. **التبويبات ← `<Tabs>`** (28 ملف بـ`role="tablist"` + 10 بـ`.seg`): ProjectPayments، Media، Contracts، Design، DevPlans، Payroll، Training، Solar، ProjectVisits، ProjectFollowup، Projects، Purchasing، ITAssets، Employment، Finance، Bookings، FinanceB، Gps، Stock، Followups، Evaluation، Tools، Fleet، Ideas، Approvals، Requests، Letters؛ و`.seg`: Announcements، Training، Solar، ITAssets، FleetB، Ideas، Approvals، MyBookings، Me، Requests. (`LegacyImport.tsx` لصاحبه.)
20. **الفلاتر ← `.filters` بعناوين:** Contracts، Payroll، BookingSettings، Bookings، Stock، Quotations، Evaluation، Tools، MyPurchasing، MyRemote.
21. **الأرقام ← `<Stat>`** بكل `.stats` (Projects، Bookings، Finance، Gps، Stock، Payroll، Attendance، الرئيسية…).
22. **الفراغ ← `<Empty reason>`**: 83 `card empty` + 25 `hint «ماكو…»` + `td.empty` (2).
23. **الجداول الرئيسية** تاخذ الرأس المتدرّج (صنف بالـCSS على `.table-wrap > .table:not(.inner)`؛ الجداول الصغيرة جوّا النوافذ `.inner`).
24. **المسافات:** تنظيف `style={{…}}` بالأكثر: Solar، Projects، PayrollB، Letters، Complaints، FleetB، Quotations، Training، Me، EvalScore، Audit.

### الدفعة هـ — الفحص
- `npx tsc -b && npx eslint src && npx vite build` + صور قبل/بعد (ديسكتوب 1300 + موبايل 390، فاتح + غامق) لنفس الصفحات بالقسم الأول، و`scrollWidth = 390` بكل صفحة.
- فحوص `grep` تنضاف للـCI (تفشل إذا رجعت):
  - ماكو `#[0-9a-f]{3,6}` ولا `rgb(` بملفات `.tsx`.
  - ماكو `className="btn danger"` على زر كلمته مو حذف/إزالة (والأحسن: ماكو `btn danger` إلا بـ`dialogs.tsx` و`DeleteButton`).
  - ماكو «رجوع» بزر غير `BackButton`، وماكو «إغلاق» كزر نصّي بنافذة.
  - ماكو `role="tablist"` ولا `className="seg"` خارج `<Tabs>`.

---

## ٥ب. وين وصلنا (12-07 بالليل)
- **انعمل:** الدفعة أ كلها · الدفعة ب (6، 7؛ 8 و9 من PageHead) · الدفعة ج: 10–15 + «إغلاق» النصّي بنوافذ الطباعة (18) — كل إزالة/إيقاف/سحب بصنف `btn del`، الموافقة `success`، الرفض وإلغاء السجل `danger-soft «✕ …»`، الأحمر اللي مو حذف `warn-soft`، التعديل بالسطر `btn sm soft «✏️ تعديل»`.
- **الفحص الآلي** (`ui-audit/audit.cjs` بمجلد العمل، كمالك، كل صفحات `lib/pages.ts` ديسكتوب 1300 + موبايل 390، و10 صفحات غامق): رجوع واحد بنفس الـDOM والمكان بكل صفحة عدا الرئيسية، ماكو لون برّا الرموز بالأزرار والعناوين ورؤوس الجداول، ماكو سحب جانبي، ماكو أخطاء كونسول ولا API فاشل. المقارنة: `ui-audit/compare.html`.
- **12-07 الظهر — 16 و17 والدفعة د انعملت لصفحات A–F (227cf488) ولكل صفحات `admin/` من G لـZ + `pages/Ideas` و`pages/Letters`** (e774df73، 8a3b58d1، dbe0beeb، 61b8ba13): AddButton/DetailsButton/EditButton/SaveButton+CancelButton، `<Tabs>` بدل row-tablist، الفلاتر `.filters` بعناوين، `<Stat icon>`، `<Empty reason>`، الإزالة والإيقاف والسحب بـ`DeleteButton` (يسأل)، «✕» جوّا الشارات صار زر حذف منفصل (المناطق، الموجّه إلهم بالمشروع، ماسك المنصب)، العناوين بلا إيموجي مكرر. الفحص الآلي بعدها: نظيف لكل الصفحات (رجوع واحد، ماكو سحب جانبي، ماكو لون برّا الرموز، ماكو أخطاء). خيارات النماذج اللي هي radiogroup (`.seg` بالطاقة الشمسية والأفكار والتدريب) بقت radio — شكلها نفس التبويب من الـCSS.
- **باقي (قبل الظهر):** 16 (كلمة «+ إضافة X»)، 17 («👁 تفاصيل»)، الدفعة د كلها (التبويبات بالكود — شكلها صار نفس الشي من الـCSS، الفلاتر بعناوين، أيقونات الأرقام، `Empty` بسبب، المسافات)، و«✕» الصغير جوّا الشارات ونماذج الحجز. `admin/Ai.tsx` و`admin/LegacyImport.tsx` لأصحابهم.

## ٦. قرارات تحتاج كلمة دازاي
1. **الغامق:** اخترت ألوان غامق القديم نفسها بس بطبقات صح (لأنه گال 12-04 إن غامق القديم «غلط وماواضح»). إذا يريده **حرفياً** مثل القديم (البطاقة أغمق من الصفحة: `#131a2a` على `#182034`) نبدّل `--bg` بـ`#182034`.
2. **النافذة بالموبايل:** خليتها تطلع من تحت (قاعدة 12-04) بشكل القديم. القديم كان يطلعها بالنص من فوگ.
3. **حجم الأزرار بالموبايل:** القديم أزرار السطر صغيرة (~26px). خليت نفس الشكل بس ارتفاع ≥ 36–44px للإصبع.
4. **رأس الجدول المتدرّج** للجداول الرئيسية بس (مثل الزبائن والموظفين بالقديم)، والصغيرة هادئة — القديم كان مخلوط (16 متدرّج، ~80 هادئ).

---

## ملحق — جرد كل ملف (آلي)
الأعمدة: عدد `PageHead` · تبويبات `role="tablist"` · `.seg` · فلاتر `card row` · فراغ `card empty` · `style={{` · الأزرار الحساسة (الدور@السطر[الصنف]«الكلمة»). السكربتات: `ui-audit/btninv.cjs` و`ui-audit/perfile.cjs` بمجلد العمل. (`admin/LegacyImport.tsx` مستثنى — لصاحبه.)

| الملف | PageHead | tablist | seg | فلاتر | فراغ | style | الأزرار |
|---|---|---|---|---|---|---|---|
| `Shell.tsx` | 0 | 0 | 0 | 0 | 0 | 1 | — |
| `admin/Announcements.tsx` | 1 | 0 | 1 | 0 | 1 | 10 | — |
| `admin/Approvals.tsx` | 1 | 0 | 0 | 0 | 1 | 1 | add@59[btn primary]«+ إضافة حد» |
| `admin/Attendance.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | save@109[btn primary]«حفظ الجدول» |
| `admin/AttendanceCalendar.tsx` | 1 | 0 | 0 | 0 | 0 | 3 | add@46[btn primary]«+ عطلة»<br>add@62[btn primary]«+ شبكة» |
| `admin/Audit.tsx` | 1 | 0 | 0 | 0 | 1 | 14 | — |
| `admin/BookingSettings.tsx` | 1 | 0 | 0 | 1 | 1 | 3 | save@60[btn primary]«حفظ»<br>add@62[btn]«+ مفتاح» |
| `admin/Bookings.tsx` | 1 | 1 | 0 | 1 | 3 | 12 | add@147[btn primary]«إضافة»<br>cancel@320[btn danger]«withReason('إلغاء ' + »<br>close@383[btn ghost sm]«✕»<br>save@413[btn primary]«حفظ»<br>reject@472[btn sm danger]«dismiss(l)}>رفض» |
| `admin/Complaints.tsx` | 1 | 0 | 0 | 0 | 1 | 16 | delete@165[btn sm primary]«decide(o, true)}>قبول »<br>reject@165[btn sm]«decide(o, false)}>رفض»<br>save@213[btn primary]«حفظ» |
| `admin/Contracts.tsx` | 1 | 1 | 0 | 1 | 1 | 7 | edit@108[btn]«onEdit(c)}>✏️ تعديل» |
| `admin/Customers.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | save@108[btn primary]«حفظ»<br>edit@174[btn sm]«onEdit(c)}>تعديل» |
| `admin/Design.tsx` | 3 | 2 | 0 | 0 | 3 | 13 | save@202[btn primary]«حفظ»<br>edit@242[btn danger]«decide(x, 'return')}>↩»<br>add@308[btn primary]«إضافة» |
| `admin/DevPlans.tsx` | 3 | 2 | 0 | 0 | 2 | 11 | delete@34[btn]«onRemove(x)}>شيل البند»<br>add@114[btn]«+ إضافة البند» |
| `admin/Employment.tsx` | 1 | 2 | 0 | 0 | 1 | 5 | cancel@63[btn sm]«voidIt(c)}>إلغاء» |
| `admin/EvalScore.tsx` | 4 | 0 | 0 | 0 | 1 | 15 | save@198[btn primary]«حفظ» |
| `admin/Evaluation.tsx` | 5 | 1 | 0 | 2 | 8 | 10 | save@96[btn primary sm]«حفظ»<br>add@171[btn primary sm]«+ مهمة»<br>add@222[btn primary sm]«إضافة»<br>edit@308[btn sm]«set(s, false)}>تعديل» |
| `admin/Finance.tsx` | 4 | 2 | 0 | 0 | 3 | 13 | — |
| `admin/FinanceB.tsx` | 7 | 1 | 0 | 0 | 6 | 8 | cancel@324[btn ghost sm]«cancel(v)}>إلغاء»<br>save@368[btn primary]«حفظ» |
| `admin/Fleet.tsx` | 2 | 1 | 0 | 0 | 4 | 3 | cancel@39[btn sm ghost]«onCancel(t)}>إلغاء»<br>edit@204[btn sm]«setForm(v)}>تعديل»<br>save@240[btn primary]«حفظ»<br>cancel@324[btn sm ghost]«voidLog(l)}>إلغاء»<br>save@415[btn primary]«حفظ» |
| `admin/FleetB.tsx` | 0 | 0 | 1 | 0 | 3 | 16 | reject@60[btn danger]«reject(r)}>✕ رفض»<br>save@223[btn primary]«x < 1)}>حفظ التقييم»<br>save@293[btn primary]«حفظ»<br>delete@318[btn block]«act(w, true)}>↩ شيل ال» |
| `admin/Followups.tsx` | 1 | 1 | 0 | 0 | 2 | 12 | — |
| `admin/Gps.tsx` | 4 | 1 | 0 | 0 | 9 | 5 | cancel@230[btn sm ghost]«cancel(x)}>إلغاء»<br>reject@285[btn sm ghost]«decide(r, false)}>رفض»<br>add@349[btn primary]«إضافة»<br>save@451[btn primary]«حفظ السعر» |
| `admin/Grants.tsx` | 1 | 0 | 0 | 0 | 1 | 0 | add@114[btn primary]«إضافة» |
| `admin/ITAssets.tsx` | 2 | 1 | 1 | 0 | 2 | 11 | save@97[btn primary]«حفظ»<br>edit@141[btn]«onEdit(a)}>✏️ تعديل / »<br>add@149[btn primary]«إضافة للسجل» |
| `admin/LeaveSettings.tsx` | 1 | 0 | 0 | 0 | 0 | 2 | edit@51[btn sm]«setEdit(t)}>تعديل»<br>save@102[btn primary]«حفظ»<br>add@154[btn primary]«+ قاعدة»<br>add@201[btn primary]«إضافة» |
| `admin/Leaves.tsx` | 1 | 0 | 0 | 0 | 1 | 0 | — |
| `admin/Localities.tsx` | 1 | 0 | 0 | 0 | 0 | 4 | add@71[btn primary]«إضافة» |
| `admin/Media.tsx` | 1 | 1 | 0 | 0 | 1 | 4 | cancel@62[btn ghost]«cancel(b)}>إلغاء»<br>save@84[btn primary]«حفظ» |
| `admin/Paths.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | edit@72[btn sm]«setEdit(p)}>تعديل»<br>delete@74[btn sm danger]«discard(p)}>طرح»<br>delete@163[btn sm danger]«setSteps(steps.filter(»<br>save@169[btn primary]«حفظ المسودة» |
| `admin/Payroll.tsx` | 2 | 1 | 0 | 1 | 3 | 9 | add@138[btn ghost sm]«setAdj(true)}>+ إضافة »<br>add@188[btn primary]«إضافة»<br>save@227[btn primary]«حفظ»<br>reject@259[btn sm]«reject(a)}>رفض» |
| `admin/PayrollB.tsx` | 2 | 0 | 0 | 0 | 3 | 18 | edit@66[btn ghost sm]«setEdit(t)}>تعديل»<br>edit@74[btn ghost sm]«setEdit(p)}>تعديل»<br>save@97[btn primary]«حفظ»<br>save@118[btn sm]«حفظ»<br>add@127[btn sm]«+ توقف»<br>add@137[btn sm]«+ مصروف ثابت»<br>save@160[btn primary]«حفظ» |
| `admin/People.tsx` | 1 | 0 | 0 | 0 | 1 | 3 | edit@60[btn sm]«setEditFor(a)}>تعديل»<br>save@133[btn primary]«حفظ»<br>save@157[btn primary]«حفظ»<br>save@192[btn primary]«حفظ» |
| `admin/PositionRoles.tsx` | 1 | 0 | 0 | 0 | 1 | 0 | add@111[btn primary]«إضافة» |
| `admin/Preview.tsx` | 1 | 0 | 0 | 0 | 0 | 1 | — |
| `admin/ProjectFollowup.tsx` | 1 | 1 | 0 | 0 | 1 | 1 | — |
| `admin/ProjectPayments.tsx` | 1 | 1 | 0 | 0 | 1 | 1 | — |
| `admin/ProjectVisits.tsx` | 1 | 1 | 0 | 0 | 1 | 1 | — |
| `admin/Projects.tsx` | 1 | 1 | 0 | 0 | 2 | 22 | reject@192[btn danger]«withReason('رفض المشرو»<br>add@236[btn]«+ دفعة»<br>save@256[btn sm]«حفظ»<br>add@309[btn]«+ طلب كادر» |
| `admin/PurchaseMonitor.tsx` | 1 | 0 | 0 | 0 | 1 | 1 | — |
| `admin/PurchaseReport.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | — |
| `admin/Purchasing.tsx` | 1 | 1 | 0 | 0 | 2 | 8 | save@222[btn primary]«حفظ» |
| `admin/QuotationSettings.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | save@39[btn primary]«حفظ»<br>edit@48[btn sm]«setEdit(t)}>تعديل»<br>save@75[btn primary]«حفظ» |
| `admin/Quotations.tsx` | 1 | 0 | 0 | 3 | 1 | 16 | save@181[btn primary]«حفظ المسودة»<br>edit@216[btn]«onEdit(x)}>تعديل المسو»<br>reject@228[btn]«withReason('رفض ' + x.»<br>close@315[btn]«إغلاق» |
| `admin/Remote.tsx` | 1 | 0 | 0 | 0 | 1 | 1 | save@100[btn primary]«حفظ الخطة» |
| `admin/Repairs.tsx` | 1 | 0 | 0 | 0 | 1 | 9 | cancel@93[btn]«step(x, 'cancel')}>إلغ» |
| `admin/Roles.tsx` | 1 | 0 | 0 | 0 | 1 | 4 | add@136[btn primary]«إضافة»<br>save@190[btn primary]«حفظ» |
| `admin/Services.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | edit@80[btn sm]«setEdit(sv)}>تعديل»<br>save@164[btn primary]«حفظ»<br>add@185[btn primary]«إضافة»<br>save@233[btn primary]«حفظ السعر» |
| `admin/Settings.tsx` | 1 | 0 | 0 | 0 | 1 | 2 | add@61[btn primary]«+ إضافة»<br>edit@75[btn sm]«rename(it)}>تعديل» |
| `admin/Solar.tsx` | 3 | 1 | 3 | 0 | 1 | 28 | save@222[btn primary]«حفظ»<br>save@254[btn primary]«حفظ وتسكير»<br>save@284[btn primary]«حفظ» |
| `admin/Stock.tsx` | 1 | 1 | 0 | 1 | 2 | 5 | edit@78[btn sm ghost]«setEditing(p)}>تعديل»<br>save@192[btn primary]«حفظ»<br>add@209[btn primary]«+ موقع» |
| `admin/Structure.tsx` | 1 | 0 | 0 | 0 | 2 | 5 | delete@121[btn danger]«discard(v)}>🗑️ طرح ال»<br>edit@161[btn sm ghost]«✏️»<br>add@239[btn primary]«إضافة»<br>add@283[btn primary]«إضافة» |
| `admin/Suppliers.tsx` | 1 | 0 | 0 | 0 | 1 | 0 | edit@56[btn sm ghost]«setEdit(x)}>تعديل»<br>save@86[btn primary]«حفظ» |
| `admin/SystemMap.tsx` | 1 | 0 | 0 | 0 | 0 | 6 | — |
| `admin/TechBookings.tsx` | 1 | 0 | 0 | 0 | 1 | 0 | — |
| `admin/ToolStore.tsx` | 1 | 0 | 0 | 0 | 2 | 1 | — |
| `admin/Tools.tsx` | 1 | 1 | 0 | 1 | 1 | 3 | edit@65[btn sm]«setKit(k)}>تعديل»<br>add@74[btn primary]«+ أداة»<br>save@108[btn primary]«حفظ» |
| `admin/Training.tsx` | 2 | 1 | 2 | 0 | 3 | 16 | cancel@72[btn ghost]«dismiss(n)}>إلغاء»<br>add@135[btn primary]«إضافة»<br>save@158[btn primary]«حفظ التقرير» |
| `pages/Approvals.tsx` | 1 | 1 | 1 | 0 | 1 | 6 | reject@153[btn danger]«decide(r, 'reject')}>✕» |
| `pages/Home.tsx` | 0 | 0 | 0 | 0 | 0 | 2 | — |
| `pages/Ideas.tsx` | 2 | 1 | 1 | 0 | 2 | 7 | — |
| `pages/Letters.tsx` | 2 | 1 | 0 | 0 | 2 | 16 | close@33[btn]«إغلاق»<br>reject@126[btn danger]«decide(x, false)}>✕ رف» |
| `pages/Me.tsx` | 4 | 0 | 1 | 0 | 2 | 15 | edit@39[btn primary]«setEdit(true)}>✏️ تعدي»<br>delete@51[btn sm]«شيل»<br>save@134[btn primary]«حفظ»<br>cancel@135[btn]«إلغاء»<br>save@248[btn]«حفظ» |
| `pages/MyAttendance.tsx` | 1 | 0 | 0 | 0 | 0 | 4 | — |
| `pages/MyBookings.tsx` | 1 | 0 | 1 | 0 | 1 | 10 | — |
| `pages/MyComplaints.tsx` | 1 | 0 | 0 | 0 | 1 | 6 | — |
| `pages/MyProjects.tsx` | 1 | 0 | 0 | 0 | 0 | 0 | — |
| `pages/MyPurchasing.tsx` | 1 | 0 | 0 | 1 | 1 | 4 | — |
| `pages/MyRemote.tsx` | 1 | 0 | 0 | 1 | 0 | 3 | — |
| `pages/MyTools.tsx` | 1 | 0 | 0 | 0 | 0 | 12 | save@64[btn primary lg]«✓ حفظ الجرد» |
| `pages/NotFound.tsx` | 0 | 0 | 0 | 0 | 1 | 0 | — |
| `pages/Notifications.tsx` | 1 | 0 | 0 | 0 | 1 | 4 | — |
| `pages/Regulations.tsx` | 2 | 0 | 0 | 0 | 0 | 12 | edit@70[btn ghost sm]«setEditing(…)}>تعديل»<br>save@96[btn primary]«حفظ» |
| `pages/Requests.tsx` | 2 | 1 | 1 | 0 | 2 | 9 | reject@101[btn danger]«handle(r, 'rejected')}» |
| `pages/WhatsNew.tsx` | 1 | 0 | 0 | 0 | 0 | 3 | — |
| `ui/CustomerBookings.tsx` | 0 | 0 | 0 | 0 | 0 | 2 | — |
| `ui/CustomerPick.tsx` | 0 | 0 | 0 | 0 | 0 | 1 | — |
| `ui/RadialMenu.tsx` | 0 | 0 | 0 | 0 | 0 | 4 | — |
| `ui/attendance.tsx` | 0 | 0 | 0 | 0 | 1 | 2 | — |
| `ui/bookingField.tsx` | 0 | 0 | 0 | 0 | 0 | 4 | — |
| `ui/complaints.tsx` | 0 | 0 | 0 | 0 | 0 | 1 | — |
| `ui/dialogs.tsx` | 0 | 0 | 0 | 0 | 0 | 1 | cancel@31[btn]«done(false)}>إلغاء»<br>save@59[btn primary]«حفظ»<br>cancel@60[btn]«done(null)}>إلغاء» |
| `ui/kit.tsx` | 0 | 0 | 0 | 0 | 1 | 0 | close@75[btn ghost sm]«✕» |
| `ui/remote.tsx` | 0 | 0 | 0 | 0 | 1 | 2 | cancel@33[btn sm danger]«onVoid(s)}>إلغاء» |
