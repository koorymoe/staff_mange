# وين أروح — خريطة النظام (v2)

> **تتولد من الكود** (`server/cmd/api/map_test.go`) — لا تعدلها باليد. أي تطبيق أو جدول أو فعل أو صفحة جديدة والخريطة ما تحدثت = الاختبارات تطيح.
> التحديث: `cd server && go test ./cmd/api -run TestMapIsCurrent -update`

## من تصير مشكلة
1. **منو سوّى شنو ومتى:** جدول `audit_log` — كل كتابة وكل رفض (الفعل، السجل، القديم والجديد، السبب). مثال:
   `SELECT at, actor_id, action, outcome, reason, changes FROM audit_log WHERE target_id = '<رقم السجل>' ORDER BY at DESC;`
2. **واحد يگول «الصفحة مو موجودة»:** الرفض يرجع 404 وينسجل بـ`audit_log` بـ`outcome = 'denied'` ويا السبب (`no_grant`، `no_scope`، `needs_global`…). شاشة «صلاحياتي» تبين شنو يملك.
3. **وين الكود:** دوّر الفعل أو المسار بالجدول تحت ← مجلد التطبيق ← `README.md` بيه القواعد، و`service.go` (أو اسم التطبيق) هو مكان الكتابة الوحيد.
4. **التعديل اليدوي على القاعدة:** الحذف ممنوع بالـtriggers بكل التطبيقات، والسجل المسكّر ما يتعدل — التصحيح يصير بسجل جديد أو إيقاف بسبب، مو بتعديل القديم.

## التطبيقات
| التطبيق | شنو | المجلد | الجداول | الأفعال | الصفحات |
|---|---|---|---|---|---|
| [accounts](#accounts) | الحسابات والدخول | `server/internal/apps/accounts/` | 2 | 10 | 2 |
| [agents](#agents) | الذكاء الداخلي: الوكلاء حسابات، سلّم التطوير، الذاكرة، طلبات التحديث، السقوف، وبوابة الخصوصية | `server/internal/apps/agents/` | 11 | 4 | 1 |
| [announcements](#announcements) | الإعلانات: الإدارة تنشر للكل أو لوحدة بانتهاء، والمهم يحتاج «قريت» وتشوف منو قرا | `server/internal/apps/announcements/` | 2 | 2 | 1 |
| [attendance](#attendance) | الدوام: الجداول، العطل الرسمية، الحضور، وحساب اليوم والشهر | `server/internal/apps/attendance/` | 5 | 6 | 3 |
| [audit](#audit) | التدقيق | `server/internal/apps/audit/` | 1 | 1 | 1 |
| [authz](#authz) | محرك الصلاحيات | `server/internal/apps/authz/` | 5 | 3 | 5 |
| [backups](#backups) | حالة النسخ الاحتياطية للمالك وحده (نقل OwnerBackups القديم 12-10) | `server/internal/apps/backups/` | 1 | 1 | 1 |
| [bookings](#bookings) | دورة الحجز: التسجيل، الحالة الوحدة، الكادر والتعارض، التأجيل، الإلغاء والمكرر، الرجعات | `server/internal/apps/bookings/` | 11 | 9 | 4 |
| [contracts](#contracts) | عقود الصيانة الدورية | `server/internal/apps/contracts/` | 2 | 2 | 1 |
| [costcalc](#costcalc) | حاسبات الكلفة: كلفة الشبكات وكلفة الكاميرات (نقل «حساب الكلفة» القديم 12-10) | `server/internal/apps/costcalc/` | 2 | 3 | 1 |
| [customers](#customers) | سجل الزبون: بلا تكرار، البحث، الدمج وفكّه، والـVIP | `server/internal/apps/customers/` | 3 | 5 | 1 |
| [design](#design) | صيت التصاميم: تصاميم المشروع بالتخصصات، مصمم وموعد لكل تخصص، يرفع ويرسل، ورئيس التصميم يعتمد أو يرجّع | `server/internal/apps/design/` | 3 | 3 | 3 |
| [desk](#desk) | «مكتب المدير»: لوحة المتابعة بالأرقام بالرئيسية (نقل من AdminHome القديم 12-09) | `server/internal/apps/desk/` | 0 | 1 | 0 |
| [devplans](#devplans) | تطوير الوحدة: مدير الوحدة يرفع تشخيصه وخطة تطوير وحدته الشهرية لمدير إدارته، اللي يعتمدها أو يرجّعها بملاحظة | `server/internal/apps/devplans/` | 2 | 2 | 2 |
| [ear](#ear) | «قاموس الأذن»: كلمات الشغل واللهجة وتصحيحات الصوت (نقل من VoiceTermsPage القديم 12-09) | `server/internal/apps/ear/` | 2 | 1 | 1 |
| [elecdesign](#elecdesign) | تصميم الكهرباء: ثمان فقرات هندسية بإدخال يدوي ومحرك يحسب، مساعد يقترح وما يقرر، ورئيس يعتمد — وحاسبة الطاقة الشمسية | `server/internal/apps/elecdesign/` | 3 | 4 | 0 |
| [employment](#employment) | عقود الموظفين: بداية ونهاية عقد كل موظف، التجديد بلا تداخل، وتنبيه قبل الانتهاء بشهر | `server/internal/apps/employment/` | 1 | 1 | 1 |
| [evaluation](#evaluation) | التقييم | `server/internal/apps/evaluation/` | 12 | 7 | 8 |
| [files](#files) | الملفات (المرفقات) بخزن خاص | `server/internal/apps/files/` | 1 | 0 | 0 |
| [finance](#finance) | الأموال: التدقيق والآجل والإيراد، المصاريف والدوّار والسندات وفحص الأرقام | `server/internal/apps/finance/` | 12 | 10 | 12 |
| [fleet](#fleet) | سيارات الشركة: السيارة وورقها، المشوار بالعداد، الوقود بوصل والزيت والصيانة، التقييم اليومي، والتنبيهات | `server/internal/apps/fleet/` | 12 | 4 | 3 |
| [geo](#geo) | المحافظات والأقضية والنواحي والمناطق | `server/internal/apps/geo/` | 2 | 2 | 1 |
| [gps](#gps) | اشتراكات الـGPS: بيع الجهاز، الشرائح، التجديد بسعر بتاريخ، متابعة المنتهي، والصيانة | `server/internal/apps/gps/` | 8 | 5 | 5 |
| [ideas](#ideas) | عندي فكرة: الموظف يقترح تحسين لشغله، ومسؤول وحدته يرد خلال 48 ساعة، واللي تنطبق شغل إضافي بتقييمه | `server/internal/apps/ideas/` | 1 | 2 | 2 |
| [itassets](#itassets) | أجهزة تقنية المعلومات: الجرد ومنو ماسكه، وسجل العطل والتصليح، والموظف يبلّغ عن عطل بجهازه | `server/internal/apps/itassets/` | 2 | 2 | 2 |
| [leaves](#leaves) | الإجازات: الأنواع وقواعدها، الرصيد، والطلبات بمسار موافقة | `server/internal/apps/leaves/` | 4 | 4 | 2 |
| [legacy](#legacy) | الاستيراد من النظام القديم: رفع ZIP «كل البيانات» أو CSV، فحص يگول «شنو راح ياخذ»، وتطبيق آمن يتكرر | `server/internal/apps/legacy/` | 4 | 1 | 1 |
| [letters](#letters) | الكتب الرسمية: الموظف يقدّم كتاب لجهة بالإدارة، والإدارة توافق أو ترفض بسبب، والموافق عليه ينطبع | `server/internal/apps/letters/` | 1 | 2 | 2 |
| [media](#media) | الإعلام: المشروع يتحوّل للتصوير من صفحته، والإعلام يحدد الموعد ويصوّر وينشر ويا الرابط | `server/internal/apps/media/` | 1 | 1 | 1 |
| [notifications](#notifications) | التبليغات | `server/internal/apps/notifications/` | 1 | 2 | 1 |
| [oldui](#oldui) | الواجهة القديمة تشتغل على سيرفر v2 بنفس شكلها (طبقة توافق) | `server/internal/apps/oldui/` | 2 | 3 | 0 |
| [org](#org) | الهيكل والمناصب | `server/internal/apps/org/` | 6 | 6 | 2 |
| [orgdesk](#orgdesk) | مكتب الإدارة: مشاكل الإدارة ووحداتها وخطة حلها، وجدول الصلاحيات (DOA)، والفريق وخطط الشهر بمكان واحد | `server/internal/apps/orgdesk/` | 5 | 4 | 1 |
| [payroll](#payroll) | الرواتب: الراتب الثابت، السلف، الكشف الشهري، والتكاليف والأهداف وصافي الربح | `server/internal/apps/payroll/` | 9 | 3 | 4 |
| [plansets](#plansets) | سيت المخططات: مخططات الشغلة على أقسام الحزمة العشرة، والحزمة تنطبع بهوية الشركة ويا عرض السعر | `server/internal/apps/plansets/` | 2 | 2 | 0 |
| [profile](#profile) | ملف الشخص والقائمة الدائرية | `server/internal/apps/profile/` | 2 | 7 | 1 |
| [projects](#projects) | المشاريع: المراحل، الدرجات، الاستلام من الحجز، الصور والتقارير، العرض والعقد والدفعات | `server/internal/apps/projects/` | 16 | 7 | 7 |
| [purchasing](#purchasing) | المشتريات: الموردين، طلب المواد، التسعير والموافقة قبل الشراء، و«تم» للمخزن | `server/internal/apps/purchasing/` | 11 | 7 | 6 |
| [quality](#quality) | الشكاوى (ومتابعة الجودة بعدين ويا الحجوزات) | `server/internal/apps/quality/` | 6 | 5 | 3 |
| [quotations](#quotations) | عروض الأسعار: ثلاث درجات، نسخ مُصدَرة لقطة، الخصم بالحد والموافقة، والقبول يصير حجز | `server/internal/apps/quotations/` | 8 | 4 | 2 |
| [regulations](#regulations) | لائحة العمل: النص الرسمي بمواد وفقرات، وكل موظف يوافق على النص الحالي، وأي تعديل يطلب موافقة جديدة | `server/internal/apps/regulations/` | 3 | 2 | 2 |
| [remotehours](#remotehours) | ساعات العمل من البيت: عدّاد، خطة شهرية وفلوسها، وسكّة الفترة | `server/internal/apps/remotehours/` | 3 | 2 | 2 |
| [repairs](#repairs) | صيانة الأجهزة: جهاز الزبون (كاميرا، إنذار، بصمة…) بالورشة — تسجيل، استلام، تسليم ويا شنو انسوى | `server/internal/apps/repairs/` | 1 | 1 | 1 |
| [requests](#requests) | طلب للمدير: أي موظف يرفع ملاحظة أو نقص أو طلب، والمدير يرد، واللي بلا رد يومين يتذكّر | `server/internal/apps/requests/` | 1 | 2 | 2 |
| [services](#services) | كتالوج الخدمات: الإعدادات، بنود الأسعار بأنماطها الستة، الأسعار بتواريخ، وحاسبة السعر | `server/internal/apps/services/` | 3 | 3 | 1 |
| [settings](#settings) | القوائم المرجعية (الإعدادات) | `server/internal/apps/settings/` | 1 | 2 | 1 |
| [solar](#solar) | الطاقة الشمسية: استفسار الزبون والتقدير التقريبي، التقني خلال يوم، وأبو الجودة يتأكد | `server/internal/apps/solar/` | 2 | 4 | 4 |
| [stock](#stock) | المخزن: المنتجات والمواد، المواقع، الرصيد من الحركات، والحد الأدنى | `server/internal/apps/stock/` | 3 | 4 | 1 |
| [system](#system) | صحة السيرفر وكتالوج الأفعال | `server/internal/apps/system/` | 0 | 4 | 2 |
| [tools](#tools) | العُدد: العدة القياسية، الجرد قبل الطلعة، النواقص، طلب الأداة، مخزن الأدوات، والعهدة | `server/internal/apps/tools/` | 10 | 3 | 3 |
| [training](#training) | الماتشينغ: منو يحتاج تدريب وعلى شنو — إلزامي من مشكلة بحجز، أو اقتراح — ووحدة التدريب تدرّب وتكتب التقرير | `server/internal/apps/training/` | 2 | 2 | 2 |
| [whatsapp](#whatsapp) | محادثات واتساب الشركة: الوارد من Meta، والموظف يستلم ويرد ويسكّر | `server/internal/apps/whatsapp/` | 2 | 2 | 1 |
| [workflow](#workflow) | محرك الموافقات «يقرر / يرفع» | `server/internal/apps/workflow/` | 4 | 5 | 3 |

## accounts
- **المجلد:** `server/internal/apps/accounts/` — القواعد بـ`README.md`
- **الجداول:** `accounts` · `sessions`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `accounts.change_own_email` | يضيف إيميله هو أو يغيّره (القديم: «الموظف يضيفه بنفسه») | سجلاته هو | `PUT /api/v1/me/email` |
| `accounts.change_own_password` | يغيّر كلمة سره هو (يحتاج القديمة) | سجلاته هو | `POST /api/v1/me/password` |
| `accounts.create_staff` | يفتح حساب موظف جديد (للمالك بس — STRUCTURE: ما تدخل بأي منصب أو دور) | المالك بس | `POST /api/v1/accounts` |
| `accounts.edit_contact` | يعدّل اسم الموظف الظاهر وهاتفه وإيميله (بالسجل — اسم الدخول ما يتغير) | منحة الشركة كلها | `PUT /api/v1/accounts/{id}/contact` |
| `accounts.list` | يشوف قائمة حسابات الموظفين | منحة الشركة كلها | `GET /api/v1/accounts` |
| `accounts.login` | تسجيل الدخول (عام: لازم قبل أي شي، ومحمي بحد محاولات وقفل) | عام (بلا دخول) | `POST /api/v1/auth/login` |
| `accounts.logout` | تسجيل الخروج من جلسته | سجلاته هو | `POST /api/v1/auth/logout` |
| `accounts.me` | يشوف حسابه هو | سجلاته هو | `GET /api/v1/me` |
| `accounts.reset_password` | يعيّن كلمة سر جديدة لموظف (تنقطع كل جلساته) | منحة الشركة كلها | `POST /api/v1/accounts/{id}/password` |
| `accounts.set_active` | يوقف حساب موظف أو يرجعه (بسبب، وما ينحذف) — للمالك بس | المالك بس | `POST /api/v1/accounts/{id}/active` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| كلمة السر | `/me/password` | `accounts.change_own_password` | `web/src/pages/Me.tsx` |
| الموظفين والحسابات | `/admin/people` | `accounts.list` | `web/src/admin/People.tsx` |

## agents
- **المجلد:** `server/internal/apps/agents/` — القواعد بـ`README.md`
- **الجداول:** `agent_config` · `agent_profiles` · `agent_levels` · `agent_level_history` · `agent_outcomes` · `agent_actions` · `agent_usage` · `agent_memory` · `agent_requests` · `kamal_conversations` · `kamal_messages`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `agents.kamal_chat` | يحچي ويا كمال (السكرتير): يسأله عن اليوم والحجوزات والموافقات — محادثاته هو بس | بالصلاحية (بلا وحدة) | `DELETE /api/v1/old/secretary/conversations/{id}`<br>`GET /api/v1/kamal/conversations`<br>`GET /api/v1/kamal/conversations/{id}/messages`<br>`GET /api/v1/kamal/today`<br>`GET /api/v1/old/secretary/agenda`<br>`GET /api/v1/old/secretary/conversations`<br>`GET /api/v1/old/secretary/history`<br>`GET /api/v1/old/secretary/notes`<br>`GET /api/v1/old/secretary/reminders`<br>`GET /api/v1/old/secretary/today`<br>`GET /api/v1/old/secretary/voice-mode`<br>`PATCH /api/v1/kamal/conversations/{id}`<br>`PATCH /api/v1/old/secretary/conversations/{id}`<br>`POST /api/v1/kamal/conversations`<br>`POST /api/v1/kamal/conversations/{id}/close`<br>`POST /api/v1/kamal/message`<br>`POST /api/v1/old/secretary/conversations`<br>`POST /api/v1/old/secretary/message`<br>`PUT /api/v1/old/secretary/voice-mode` |
| `agents.manage` | يدير الوكلاء: يجهّز الفريق، السقوف، الإيقاف، الذاكرة، طلبات التحديث، والتراجع عن فعل وكيل | المالك بس | `POST /api/v1/agents/actions/{id}/undo`<br>`POST /api/v1/agents/agent/{id}/stop`<br>`POST /api/v1/agents/memory`<br>`POST /api/v1/agents/memory/{id}/decide`<br>`POST /api/v1/agents/memory/{id}/retire`<br>`POST /api/v1/agents/requests/{id}/decide`<br>`POST /api/v1/agents/requests/{id}/done`<br>`POST /api/v1/agents/stop-all`<br>`POST /api/v1/agents/team`<br>`PUT /api/v1/agents/agent/{id}`<br>`PUT /api/v1/agents/config` |
| `agents.promote` | يرقّي وكيل أو ينزّله بسلّم التطوير (يقترح ← ينفّذ لحاله) بسبب | المالك بس | `POST /api/v1/agents/agent/{id}/levels/{kind}` |
| `agents.view` | 🧠 الذكاء: يشوف الوكلاء ودرجاتهم وآخر أفعالهم وصرفهم وطلبات تحديثهم | المالك بس | `GET /api/v1/agents/actions`<br>`GET /api/v1/agents/agent/{id}/levels`<br>`GET /api/v1/agents/memory`<br>`GET /api/v1/agents/overview`<br>`GET /api/v1/agents/requests`<br>`GET /api/v1/agents/spend` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الذكاء | `/admin/ai` | `agents.view` | `web/src/admin/Ai.tsx` |

## announcements
- **المجلد:** `server/internal/apps/announcements/` — القواعد بـ`README.md`
- **الجداول:** `announcements` · `announcement_reads`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `announcements.manage` | ينشر إعلان للكل أو لوحدة، يخفيه، ويشوف منو قرا المهم | منحة الشركة كلها | `GET /api/v1/announcements`<br>`GET /api/v1/announcements/units`<br>`GET /api/v1/announcements/{id}/readers`<br>`POST /api/v1/announcements`<br>`POST /api/v1/announcements/{id}/active` |
| `announcements.view` | يشوف إعلانات الشركة بالرئيسية ويأشّر «قريت» على المهم | سجلاته هو | `GET /api/v1/me/announcements`<br>`GET /api/v1/old/announcements`<br>`POST /api/v1/me/announcements/{id}/read` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الإعلانات | `/admin/announcements` | `announcements.manage` | `web/src/admin/Announcements.tsx` |

## attendance
- **المجلد:** `server/internal/apps/attendance/` — القواعد بـ`README.md`
- **الجداول:** `attendance_schedules` · `attendance_holidays` · `attendance_networks` · `attendance_checkins` · `attendance_shift_changes`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `attendance.check_in` | يسجّل حضوره من شبكة الشركة (تلقائي أول ما يفتح النظام) | سجلاته هو | `POST /api/v1/me/attendance/check-in`<br>`POST /api/v1/old/attendance/checkin`<br>`POST /api/v1/old/attendance/checkout` |
| `attendance.manage_calendar` | يحدد العطل الرسمية وشبكة الشركة | منحة الشركة كلها | `GET /api/v1/attendance/holidays`<br>`GET /api/v1/attendance/networks`<br>`POST /api/v1/attendance/holidays`<br>`POST /api/v1/attendance/holidays/{id}/stop`<br>`POST /api/v1/attendance/networks`<br>`POST /api/v1/attendance/networks/{id}/stop` |
| `attendance.manage_schedules` | يحط جداول دوام الموظفين بوحداته (شفت، ساعات، أيام، أو مرن) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/attendance/accounts/{id}/schedules`<br>`POST /api/v1/attendance/accounts/{id}/schedules` |
| `attendance.my` | يشوف دوامه هو (يوم يوم، والشهر) | سجلاته هو | `GET /api/v1/me/attendance`<br>`GET /api/v1/old/attendance/employee/{id}`<br>`GET /api/v1/old/attendance/gate`<br>`GET /api/v1/old/attendance/open` |
| `attendance.request_shift_change` | يطلب تغيير شفته ليوم معين (بموافقة) | سجلاته هو | `GET /api/v1/me/attendance/shift-changes`<br>`POST /api/v1/me/attendance/shift-changes` |
| `attendance.view` | يشوف دوام الموظفين بوحداته (نفس أرقام الموظف) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/attendance/accounts/{id}`<br>`GET /api/v1/attendance/export`<br>`GET /api/v1/attendance/team` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| دوامي | `/me/attendance` | `attendance.my` | `web/src/pages/MyAttendance.tsx` |
| الدوام | `/admin/attendance` | `attendance.view` | `web/src/admin/Attendance.tsx` |
| العطل وشبكة الشركة | `/admin/attendance-calendar` | `attendance.manage_calendar` | `web/src/admin/AttendanceCalendar.tsx` |

## audit
- **المجلد:** `server/internal/apps/audit/` — القواعد بـ`README.md`
- **الجداول:** `audit_log`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `audit.view` | يشوف سجل التدقيق (منو سوى شنو وإمتى وعلى أي سجل، والمرفوض) — بلا سطور الرواتب وأفعال المالك | منحة الشركة كلها | `GET /api/v1/audit` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| سجل التدقيق | `/admin/audit` | `audit.view` | `web/src/admin/Audit.tsx` |

## authz
- **المجلد:** `server/internal/apps/authz/` — القواعد بـ`README.md`
- **الجداول:** `authz_roles` · `authz_role_permissions` · `authz_position_roles` · `authz_role_grants` · `authz_action_rules`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `authz.inspect` | يشوف الأدوار والمنح، ومعاينة صلاحيات أي موظف | المالك بس | `GET /api/v1/authz/accounts/{id}/capabilities`<br>`GET /api/v1/authz/actions`<br>`GET /api/v1/authz/grants`<br>`GET /api/v1/authz/position-roles`<br>`GET /api/v1/authz/roles`<br>`GET /api/v1/old/permissions/catalog` |
| `authz.manage` | يدير الأدوار وصلاحياتها، وأدوار المناصب، والمنح المباشرة | المالك بس | `POST /api/v1/authz/grants`<br>`POST /api/v1/authz/grants/{id}/revoke`<br>`POST /api/v1/authz/position-roles`<br>`POST /api/v1/authz/position-roles/{id}/withdraw`<br>`POST /api/v1/authz/roles`<br>`POST /api/v1/authz/roles/{id}/active`<br>`POST /api/v1/authz/roles/{id}/permissions`<br>`POST /api/v1/authz/roles/{id}/window` |
| `authz.my_capabilities` | يشوف صلاحياته هو ونطاقها | سجلاته هو | `GET /api/v1/me/capabilities` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| صلاحياتي | `/me/capabilities` | `authz.my_capabilities` | `web/src/pages/Me.tsx` |
| الأدوار | `/admin/roles` | `authz.inspect` | `web/src/admin/Roles.tsx` |
| صلاحيات المناصب | `/admin/position-roles` | `authz.inspect` | `web/src/admin/PositionRoles.tsx` |
| الاستثناءات | `/admin/grants` | `authz.inspect` | `web/src/admin/Grants.tsx` |
| معاينة صلاحيات موظف | `/admin/preview` | `authz.inspect` | `web/src/admin/Preview.tsx` |

## backups
- **المجلد:** `server/internal/apps/backups/` — القواعد بـ`README.md`
- **الجداول:** `backup_runs`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `backups.view` | يشوف حالة النسخ الاحتياطية وسجل تشغيلها (للمالك بس) | المالك بس | `GET /api/v1/owner/backups` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| النسخ الاحتياطية | `/admin/backups` | `backups.view` | `web/src/admin/Backups.tsx` |

## bookings
- **المجلد:** `server/internal/apps/bookings/` — القواعد بـ`README.md`
- **الجداول:** `bookings` · `booking_lines` · `booking_crew` · `booking_events` · `booking_requests` · `booking_stages` · `booking_reports` · `booking_photos` · `bookings_config` · `partner_keys` · `booking_leads`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `bookings.coordinate` | ينسّق: يعيّن الكادر ويثبّت الموعد ويأجل لحد 3 أيام (أكثر بموافقة) | بالصلاحية (بلا وحدة) | `DELETE /api/v1/old/bookings/{id}/assign`<br>`GET /api/v1/bookings/crew-options`<br>`GET /api/v1/old/employees/match`<br>`POST /api/v1/bookings/{id}/confirm`<br>`POST /api/v1/bookings/{id}/postpone`<br>`PUT /api/v1/bookings/{id}/crew`<br>`PUT /api/v1/old/bookings/{id}/assign`<br>`PUT /api/v1/old/bookings/{id}/confirm`<br>`PUT /api/v1/old/bookings/{id}/postpone`<br>`PUT /api/v1/old/bookings/{id}/schedule` |
| `bookings.field` | الليدر: يسجل مراحل الميدان والصور وتقرير العمل لحجوزاته | سجلاته هو | `GET /api/v1/old/paperwork/handover-bookings`<br>`POST /api/v1/me/bookings/{id}/photos`<br>`POST /api/v1/me/bookings/{id}/report`<br>`POST /api/v1/me/bookings/{id}/stages`<br>`POST /api/v1/old/bookings/{id}/stage-proof`<br>`POST /api/v1/old/leader-invoices`<br>`PUT /api/v1/old/bookings/{id}/accept`<br>`PUT /api/v1/old/bookings/{id}/arrived`<br>`PUT /api/v1/old/bookings/{id}/complete`<br>`PUT /api/v1/old/bookings/{id}/depart`<br>`PUT /api/v1/old/bookings/{id}/materials-ready`<br>`PUT /api/v1/old/bookings/{id}/start` |
| `bookings.manage` | يسجل حجز ويعدّل بنوده، بانتظار الزبون، يلغي بسبب، يطلب «مكرر»، يأكد الرجعة | بالصلاحية (بلا وحدة) | `GET /api/v1/bookings-open/{customer}`<br>`GET /api/v1/bookings/customers`<br>`GET /api/v1/bookings/leads`<br>`POST /api/v1/bookings`<br>`POST /api/v1/bookings/leads/{id}/convert`<br>`POST /api/v1/bookings/leads/{id}/dismiss`<br>`POST /api/v1/bookings/lines/{id}/remove`<br>`POST /api/v1/bookings/{id}/cancel`<br>`POST /api/v1/bookings/{id}/duplicate`<br>`POST /api/v1/bookings/{id}/lines`<br>`POST /api/v1/bookings/{id}/location`<br>`POST /api/v1/bookings/{id}/paperwork`<br>`POST /api/v1/bookings/{id}/replied`<br>`POST /api/v1/bookings/{id}/return`<br>`POST /api/v1/bookings/{id}/transfer`<br>`POST /api/v1/bookings/{id}/wait`<br>`POST /api/v1/old/bookings`<br>`POST /api/v1/old/bookings/{id}/delete-request`<br>`PUT /api/v1/old/bookings/{id}/waiting` |
| `bookings.my` | يشوف الحجوزات اللي هو بكادرها | سجلاته هو | `GET /api/v1/me/bookings`<br>`GET /api/v1/me/bookings/route`<br>`GET /api/v1/me/bookings/{id}`<br>`GET /api/v1/me/bookings/{id}/photos/{file}`<br>`GET /api/v1/old/bookings` |
| `bookings.partner` | واجهة الشريك (البروشور): الخدمات وطلب حجز — بلا دخول، بمفتاح X-Partner-Key يتفحص بالمعالج | عام (بلا دخول) | `GET /api/v1/partner/governorates`<br>`GET /api/v1/partner/services`<br>`POST /api/v1/partner/bookings` |
| `bookings.reopen` | يعيد فتح حجز منجز أو مسكّر (بسبب) — وحدة التدقيق | بالصلاحية (بلا وحدة) | `POST /api/v1/bookings/{id}/reopen` |
| `bookings.settings` | إعدادات الحجوزات: موقع الشركة ومفاتيح شركاء البروشور | بالصلاحية (بلا وحدة) | `GET /api/v1/bookings/settings`<br>`POST /api/v1/bookings/partner-keys`<br>`POST /api/v1/bookings/partner-keys/{id}/stop`<br>`PUT /api/v1/bookings/settings` |
| `bookings.technicians` | التقنيين: يشوف الحجوزات المرحّلة إلهم ويقرر (انحلّت بالتلفون، زيارة، يحتاج طاقم) | بالصلاحية (بلا وحدة) | `GET /api/v1/bookings/technicians`<br>`GET /api/v1/bookings/technicians/{id}`<br>`POST /api/v1/bookings/{id}/tech` |
| `bookings.view` | يشوف الحجوزات وقصة كل حجز | بالصلاحية (بلا وحدة) | `GET /api/v1/bookings`<br>`GET /api/v1/bookings/follow/{list}`<br>`GET /api/v1/bookings/{id}`<br>`GET /api/v1/bookings/{id}/photos/{file}`<br>`GET /api/v1/old/bookings/paged`<br>`GET /api/v1/old/bookings/station-counts` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| حجوزاتي | `/me/bookings` | `bookings.my` | `web/src/pages/MyBookings.tsx` |
| الحجوزات | `/admin/bookings` | `bookings.view` | `web/src/admin/Bookings.tsx` |
| حجوزات التقنيين | `/admin/tech-bookings` | `bookings.technicians` | `web/src/admin/TechBookings.tsx` |
| إعدادات الحجوزات | `/admin/booking-settings` | `bookings.settings` | `web/src/admin/BookingSettings.tsx` |

## contracts
- **المجلد:** `server/internal/apps/contracts/` — القواعد بـ`README.md`
- **الجداول:** `maintenance_contracts` · `contract_visits`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `contracts.manage` | يسجّل عقد صيانة دوري، يعدّله، يوقفه أو يرجّعه | بالصلاحية (بلا وحدة) | `GET /api/v1/contracts-customers`<br>`GET /api/v1/contracts-options`<br>`POST /api/v1/contracts`<br>`POST /api/v1/contracts/{id}/resume`<br>`POST /api/v1/contracts/{id}/stop`<br>`PUT /api/v1/contracts/{id}` |
| `contracts.view` | يشوف عقود الصيانة الدورية وزياراتها | بالصلاحية (بلا وحدة) | `GET /api/v1/contracts`<br>`GET /api/v1/contracts/{id}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| عقود الصيانة | `/admin/contracts` | `contracts.view` | `web/src/admin/Contracts.tsx` |

## costcalc
- **المجلد:** `server/internal/apps/costcalc/` — القواعد بـ`README.md`
- **الجداول:** `cost_network_items` · `cost_pricing_formulas`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `costcalc.formulas` | يكتب معادلات التسعير (الكلفة ← سعر الزبون) بأسلوب الإكسل ويجرّبها ويطفيها | منحة الشركة كلها | `GET /api/v1/costcalc/formulas`<br>`POST /api/v1/costcalc/formulas`<br>`POST /api/v1/costcalc/formulas/try`<br>`POST /api/v1/costcalc/formulas/{id}/off` |
| `costcalc.prices` | يدير أسعار حاسبة الشبكات: يضيف فقرة ويعدّلها ويوقفها بسبب | منحة الشركة كلها | `GET /api/v1/costcalc/network/prices`<br>`POST /api/v1/costcalc/network/prices`<br>`POST /api/v1/costcalc/network/prices/{id}/active`<br>`PUT /api/v1/costcalc/network/prices/{id}` |
| `costcalc.use` | يستعمل حاسبات الكلفة (الشبكات والكاميرات) — رقم تقريبي، ما ينحفظ | بالصلاحية (بلا وحدة) | `GET /api/v1/costcalc/camera/options`<br>`GET /api/v1/costcalc/network/items`<br>`POST /api/v1/costcalc/camera/calc`<br>`POST /api/v1/costcalc/network/calc`<br>`POST /api/v1/costcalc/price` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| حساب الكلفة | `/admin/cost-calc` | `costcalc.use` | `web/src/admin/CostCalc.tsx` |

## customers
- **المجلد:** `server/internal/apps/customers/` — القواعد بـ`README.md`
- **الجداول:** `customers` · `customer_merges` · `customer_vip_requests`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `customers.manage` | يضيف زبون ويعدّل بياناته ويوقفه (بسبب) | بالصلاحية (بلا وحدة) | `POST /api/v1/customers`<br>`POST /api/v1/customers/{id}/active`<br>`POST /api/v1/old/customers`<br>`PUT /api/v1/customers/{id}`<br>`PUT /api/v1/old/customers/{id}` |
| `customers.request_merge` | يطلب دمج زبون مكرر بالأصلي (بموافقة) | بالصلاحية (بلا وحدة) | `POST /api/v1/customers/{id}/merge` |
| `customers.request_vip` | يقترح زبون شخصية مهمة (VIP) أو يشيلها (بموافقة) | بالصلاحية (بلا وحدة) | `POST /api/v1/customers/{id}/vip` |
| `customers.undo_merge` | يفك دمج زبونين (بسبب) — كلشي يرجع لمكانه | بالصلاحية (بلا وحدة) | `POST /api/v1/customers/merges/{id}/undo` |
| `customers.view` | يشوف الزبائن ويبحث (اسم، هاتف، كود) ويفتح ملف الزبون | بالصلاحية (بلا وحدة) | `GET /api/v1/customers`<br>`GET /api/v1/customers/{id}`<br>`GET /api/v1/customers/{id}/bookings`<br>`GET /api/v1/old/customers`<br>`GET /api/v1/old/customers/lookup`<br>`GET /api/v1/old/customers/page`<br>`GET /api/v1/old/customers/{id}`<br>`GET /api/v1/old/vip-customers/ids` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الزبائن | `/admin/customers` | `customers.view` | `web/src/admin/Customers.tsx` |

## design
- **المجلد:** `server/internal/apps/design/` — القواعد بـ`README.md`
- **الجداول:** `design_sets` · `design_sections` · `design_files`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `design.manage` | يفتح صيت تصاميم لمشروع، يختار التخصصات، ويكلّف المصمم بموعد | بالصلاحية (بلا وحدة) | `GET /api/v1/design/files/{id}`<br>`GET /api/v1/design/options`<br>`GET /api/v1/design/sets`<br>`GET /api/v1/design/sets/{id}`<br>`POST /api/v1/design/sections/{id}/assign`<br>`POST /api/v1/design/sets`<br>`POST /api/v1/design/sets/{id}/archive`<br>`POST /api/v1/design/sets/{id}/disciplines` |
| `design.review` | رئيس التصميم: يعتمد التخصص أو يرجّعه بملاحظة | بالصلاحية (بلا وحدة) | `GET /api/v1/design/review`<br>`GET /api/v1/design/review/files/{id}`<br>`POST /api/v1/design/review/{id}` |
| `design.work` | المصمم: يشوف التخصصات المكلّف بيها، يرفع شغله (ملف أو رابط) ويرسله للمراجعة | بالصلاحية (بلا وحدة) | `GET /api/v1/me/designs`<br>`GET /api/v1/me/designs/files/{id}`<br>`POST /api/v1/me/designs/files/{id}/remove`<br>`POST /api/v1/me/designs/{id}/file`<br>`POST /api/v1/me/designs/{id}/link`<br>`POST /api/v1/me/designs/{id}/submit` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| تصاميمي | `/me/designs` | `design.work` | `web/src/admin/Design.tsx` |
| صيت التصاميم | `/admin/design` | `design.manage` | `web/src/admin/Design.tsx` |
| مراجعة التصاميم | `/admin/design-review` | `design.review` | `web/src/admin/Design.tsx` |

## desk
- **المجلد:** `server/internal/apps/desk/` — القواعد بـ`README.md`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `desk.follow` | يشوف «المتابعة» بمكتب المدير: أرقام الشركة اليوم (الحجوزات، الشكاوى، الدوام، الإيراد) | منحة الشركة كلها | `GET /api/v1/desk/follow` |

## devplans
- **المجلد:** `server/internal/apps/devplans/` — القواعد بـ`README.md`
- **الجداول:** `dev_plans` · `dev_plan_items`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `devplans.review` | مدير الإدارة: يعتمد خطط وحداته أو يرجّعها بملاحظة | بالصلاحية، بنطاق الوحدة | `GET /api/v1/devplans-review`<br>`POST /api/v1/devplans-review/{id}` |
| `devplans.write` | مدير الوحدة: يكتب خطة تطوير وحدته الشهرية (المشاكل وحلها، والتطوير) ويرفعها لمدير إدارته | بالصلاحية، بنطاق الوحدة | `GET /api/v1/devplans/staff`<br>`GET /api/v1/devplans/units`<br>`GET /api/v1/devplans/{id}`<br>`POST /api/v1/devplans`<br>`POST /api/v1/devplans/items/{id}/progress`<br>`POST /api/v1/devplans/items/{id}/remove`<br>`POST /api/v1/devplans/{id}/items`<br>`POST /api/v1/devplans/{id}/submit`<br>`PUT /api/v1/devplans/{id}/diagnosis` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| تطوير الوحدة | `/admin/devplans` | `devplans.write` | `web/src/admin/DevPlans.tsx` |
| اعتماد خطط الوحدات | `/admin/devplans-review` | `devplans.review` | `web/src/admin/DevPlans.tsx` |

## ear
- **المجلد:** `server/internal/apps/ear/` — القواعد بـ`README.md`
- **الجداول:** `voice_terms` · `voice_fixes`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `ear.manage` | يشوف ويعلّم «قاموس الأذن»: كلمات الشغل واللهجة وتصحيحات الصوت | منحة الشركة كلها | `GET /api/v1/ear`<br>`POST /api/v1/ear/fixs/stop`<br>`POST /api/v1/ear/harvest`<br>`POST /api/v1/ear/terms`<br>`POST /api/v1/ear/terms/stop` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| قاموس الأذن | `/admin/ear` | `ear.manage` | `web/src/admin/Ear.tsx` |

## elecdesign
- **المجلد:** `server/internal/apps/elecdesign/` — القواعد بـ`README.md`
- **الجداول:** `elec_designs` · `elec_suggestions` · `elec_settings`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `elecdesign.calc` | حاسبة الطاقة الشمسية: السعة والألواح والبطارية والكلفة — كل رقم يدوي، ما ينحفظ | بالصلاحية (بلا وحدة) | `GET /api/v1/elec/solar-calc`<br>`POST /api/v1/elec/solar-calc` |
| `elecdesign.review` | رئيس التصميم الكهربائي: يشوف كل التصاميم ويعتمد أو يرجّع بملاحظة | بالصلاحية (بلا وحدة) | `GET /api/v1/elec/review`<br>`GET /api/v1/elec/review/{id}`<br>`POST /api/v1/elec/review/{id}`<br>`POST /api/v1/elec/review/{id}/archive` |
| `elecdesign.settings` | يعدّل افتراضيات حاسبة الطاقة الشمسية (ساعات الشمس، اللوح، أسعار الكيلوواط…) | منحة الشركة كلها | `PUT /api/v1/elec/solar-settings` |
| `elecdesign.work` | مصمم الكهرباء: يفتح تصميم، يكتب الأحمال والمنتجات بإيده، يشغّل المساعد ويقبل أو يرفض اقتراحاته، ويرسل للاعتماد | بالصلاحية (بلا وحدة) | `GET /api/v1/elec/designs`<br>`GET /api/v1/elec/designs/{id}`<br>`GET /api/v1/elec/options`<br>`POST /api/v1/elec/designs`<br>`POST /api/v1/elec/designs/{id}/archive`<br>`POST /api/v1/elec/designs/{id}/copilot`<br>`POST /api/v1/elec/designs/{id}/submit`<br>`POST /api/v1/elec/preview`<br>`POST /api/v1/elec/suggestions/{id}`<br>`PUT /api/v1/elec/designs/{id}` |

## employment
- **المجلد:** `server/internal/apps/employment/` — القواعد بـ`README.md`
- **الجداول:** `employment_contracts`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `employment.manage` | يسجّل عقود الموظفين (البداية والنهاية والتجديد) ويتابع اللي تنتهي — بلا رواتب | منحة الشركة كلها | `GET /api/v1/employment`<br>`GET /api/v1/employment/{account}`<br>`POST /api/v1/employment/contracts/{id}/void`<br>`POST /api/v1/employment/{account}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| عقود الموظفين | `/admin/employment` | `employment.manage` | `web/src/admin/Employment.tsx` |

## evaluation
- **المجلد:** `server/internal/apps/evaluation/` — القواعد بـ`README.md`
- **الجداول:** `eval_reports` · `eval_ratings` · `eval_tasks` · `eval_problems` · `eval_late_excuses` · `eval_extra_work` · `eval_standard_times` · `eval_weights` · `eval_members` · `eval_months` · `eval_snapshots` · `eval_objections`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `evaluation.confirm` | يأكد التقييم السلبي لموظفين وحداته (أو يقبل مبرره) ويحكم بمشاكل الزملاء | بالصلاحية، بنطاق الوحدة | `GET /api/v1/evaluation/confirm`<br>`POST /api/v1/evaluation/confirm/objections/{id}`<br>`POST /api/v1/evaluation/confirm/problems/{id}`<br>`POST /api/v1/evaluation/confirm/ratings/{id}` |
| `evaluation.monitor` | المراقب: يقيّم أي موظف (نجوم بسبب) | بالصلاحية (بلا وحدة) | `GET /api/v1/evaluation/monitor/people`<br>`POST /api/v1/evaluation/monitor/ratings` |
| `evaluation.my` | يقيّم كادر حجوزاته بعد الإنجاز، ويتابع مهامه وتقريره اليومي وعذر تأخيره، ويسجّل مشكلة | سجلاته هو | `GET /api/v1/me/evaluation`<br>`GET /api/v1/me/evaluation/month`<br>`GET /api/v1/me/evaluation/objections`<br>`GET /api/v1/me/evaluation/people`<br>`GET /api/v1/me/evaluation/score`<br>`GET /api/v1/old/achievements/mine`<br>`GET /api/v1/old/extra-tasks/mine`<br>`GET /api/v1/old/me/daily-reports`<br>`GET /api/v1/old/me/rating-duty`<br>`GET /api/v1/old/me/work-gate`<br>`GET /api/v1/old/staff-score/me`<br>`POST /api/v1/me/evaluation/bookings/{id}/rate`<br>`POST /api/v1/me/evaluation/excuses`<br>`POST /api/v1/me/evaluation/objections`<br>`POST /api/v1/me/evaluation/problems`<br>`POST /api/v1/me/evaluation/report`<br>`POST /api/v1/me/evaluation/tasks/{id}/claim`<br>`POST /api/v1/old/achievements`<br>`POST /api/v1/old/me/daily-report`<br>`POST /api/v1/old/me/rating-duty`<br>`PUT /api/v1/old/extra-tasks/{id}/complete`<br>`PUT /api/v1/old/extra-tasks/{id}/seen`<br>`PUT /api/v1/old/extra-tasks/{id}/start` |
| `evaluation.standard_times` | الأوقات القياسية للخدمات: يعدّلها أو يرجّعها للمتعلَّم | المالك بس | `GET /api/v1/evaluation/standard-times`<br>`PUT /api/v1/evaluation/standard-times/{service}` |
| `evaluation.team` | يقيّم موظفين وحداته دورياً، ويكلّفهم بمهام ويأكدها، ويقيّم تقاريرهم، ويعطي شغل إضافي، ويحسم أعذار التأخير | بالصلاحية، بنطاق الوحدة | `GET /api/v1/evaluation/team/excuses`<br>`GET /api/v1/evaluation/team/people`<br>`GET /api/v1/evaluation/team/reports`<br>`GET /api/v1/evaluation/team/tasks`<br>`POST /api/v1/evaluation/team/excuses/{id}/decide`<br>`POST /api/v1/evaluation/team/extra`<br>`POST /api/v1/evaluation/team/ratings`<br>`POST /api/v1/evaluation/team/reports/{id}/rate`<br>`POST /api/v1/evaluation/team/tasks`<br>`POST /api/v1/evaluation/team/tasks/{id}/cancel`<br>`POST /api/v1/evaluation/team/tasks/{id}/confirm`<br>`POST /api/v1/old/extra-tasks`<br>`PUT /api/v1/old/extra-tasks/{id}/cancel` |
| `evaluation.view` | يشوف تقييمات موظفين وحداته بالتفصيل (كل بند وحسبته ودليله) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/evaluation/results` |
| `evaluation.weights` | بنود التقييم: أوزان كل مجموعة من شهر، ومجموعة كل موظف | المالك بس | `GET /api/v1/evaluation/members`<br>`GET /api/v1/evaluation/weights`<br>`POST /api/v1/evaluation/weights/{group}`<br>`PUT /api/v1/evaluation/members/{account}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| تقييماتي | `/me/evaluation` | `evaluation.my` | `web/src/admin/Evaluation.tsx` |
| تقييمي الشهري | `/me/score` | `evaluation.my` | `web/src/admin/EvalScore.tsx` |
| تقييم فريقي | `/admin/eval-team` | `evaluation.team` | `web/src/admin/Evaluation.tsx` |
| تنتظر تأكيدك | `/admin/eval-confirm` | `evaluation.confirm` | `web/src/admin/Evaluation.tsx` |
| تقييم المراقب | `/admin/eval-monitor` | `evaluation.monitor` | `web/src/admin/Evaluation.tsx` |
| الأوقات القياسية | `/admin/standard-times` | `evaluation.standard_times` | `web/src/admin/Evaluation.tsx` |
| التقييمات | `/admin/eval-results` | `evaluation.view` | `web/src/admin/EvalScore.tsx` |
| بنود التقييم | `/admin/eval-weights` | `evaluation.weights` | `web/src/admin/EvalScore.tsx` |

## files
- **المجلد:** `server/internal/apps/files/` — القواعد بـ`README.md`
- **الجداول:** `files`

## finance
- **المجلد:** `server/internal/apps/finance/` — القواعد بـ`README.md`
- **الجداول:** `finance_config` · `booking_audits` · `booking_audit_versions` · `credits` · `credit_payments` · `expense_counters` · `expenses` · `expense_events` · `petty_boxes` · `petty_moves` · `voucher_counters` · `vouchers`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `finance.approve` | يعتمد التدقيق المطابق (برقم الفاتورة) ويسحب الاعتماد بسبب | بالصلاحية (بلا وحدة) | `POST /api/v1/finance/audits/{booking}/approve`<br>`POST /api/v1/finance/audits/{booking}/withdraw`<br>`PUT /api/v1/old/leader-invoices/{id}/approve` |
| `finance.audit` | يدقق الحجوزات المنجزة (الحكم والمستلم)، ويتابع الآجل ودفعاته | بالصلاحية (بلا وحدة) | `GET /api/v1/finance/audits`<br>`GET /api/v1/finance/audits/{booking}`<br>`GET /api/v1/finance/audits/{booking}/field`<br>`GET /api/v1/finance/audits/{booking}/photos/{file}`<br>`GET /api/v1/finance/credits`<br>`GET /api/v1/finance/credits/export`<br>`GET /api/v1/finance/credits/{id}`<br>`GET /api/v1/finance/expenses`<br>`GET /api/v1/finance/expenses/{id}/receipt`<br>`GET /api/v1/old/credits`<br>`GET /api/v1/old/credits/{id}/payments`<br>`GET /api/v1/old/leader-invoices/delete-requests`<br>`GET /api/v1/old/leader-invoices/page`<br>`POST /api/v1/finance/credit-payments/{id}/cancel`<br>`POST /api/v1/finance/credits/{id}/payments`<br>`POST /api/v1/finance/expenses/{id}/check`<br>`POST /api/v1/old/credits`<br>`POST /api/v1/old/credits/{id}/payments`<br>`PUT /api/v1/finance/audits/{booking}`<br>`PUT /api/v1/old/leader-invoices/{id}/audit` |
| `finance.checks` | فحص الأرقام: منجز بلا فاتورة، مكرر، الفاتورة أكبر من المستلم، بلا كادر، دفعات ملغية | المالك بس | `GET /api/v1/finance/checks` |
| `finance.monitor` | صندوق بلاغات التدقيق: غير المطابق وخطأ السعر ويا اسم الليدر | بالصلاحية (بلا وحدة) | `GET /api/v1/finance/monitor`<br>`GET /api/v1/finance/monitor/{booking}`<br>`GET /api/v1/finance/monitor/{booking}/field`<br>`GET /api/v1/finance/monitor/{booking}/photos/{file}` |
| `finance.my_expenses` | يرفع مصروف بإيصال ويتابع مصاريفه | سجلاته هو | `GET /api/v1/me/expenses`<br>`GET /api/v1/me/expenses/{id}/receipt`<br>`GET /api/v1/old/expense-types`<br>`POST /api/v1/me/expenses`<br>`POST /api/v1/me/expenses/{id}/resubmit`<br>`POST /api/v1/old/expenses` |
| `finance.my_petty` | يصرف من صندوقه الدوّار ببيان | سجلاته هو | `GET /api/v1/me/petty`<br>`POST /api/v1/me/petty/spend` |
| `finance.petty` | الصناديق الدوّارة: فتح ومبلغ وتسوية وتعبئة وطلب تصفية (مو لصندوقه) | بالصلاحية (بلا وحدة) | `GET /api/v1/finance/petty`<br>`GET /api/v1/finance/petty-holders`<br>`GET /api/v1/finance/petty/{id}`<br>`POST /api/v1/finance/petty`<br>`POST /api/v1/finance/petty/{id}/close`<br>`POST /api/v1/finance/petty/{id}/settle`<br>`POST /api/v1/finance/petty/{id}/topup` |
| `finance.revenue` | يشوف الإيراد: المقبوض فعلاً من الحجوزات والآجل ودفعات المشاريع | بالصلاحية (بلا وحدة) | `GET /api/v1/finance/revenue` |
| `finance.settings` | إعدادات الأموال: أيام تأخر الآجل وسقف المصروف والسند | منحة الشركة كلها | `GET /api/v1/finance/settings`<br>`PUT /api/v1/finance/settings` |
| `finance.vouchers` | يصدر سندات الصرف ويلغيها بسبب (فوگ السقف موافقة الإدارة) | بالصلاحية (بلا وحدة) | `GET /api/v1/finance/vouchers`<br>`GET /api/v1/old/vouchers`<br>`POST /api/v1/finance/vouchers`<br>`POST /api/v1/finance/vouchers/{id}/cancel`<br>`POST /api/v1/old/vouchers`<br>`POST /api/v1/old/vouchers/{id}/cancel` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| مصاريفي | `/me/expenses` | `finance.my_expenses` | `web/src/admin/FinanceB.tsx` |
| صندوقي الدوّار | `/me/petty` | `finance.my_petty` | `web/src/admin/FinanceB.tsx` |
| تدقيق الحسابات | `/admin/finance-audit` | `finance.audit` | `web/src/admin/Finance.tsx` |
| فواتير الليدر | `/admin/leader-invoices` | `finance.audit` | `web/src/admin/Finance.tsx` |
| الآجل | `/admin/credits` | `finance.audit` | `web/src/admin/Finance.tsx` |
| بلاغات التدقيق | `/admin/finance-monitor` | `finance.monitor` | `web/src/admin/Finance.tsx` |
| الإيراد | `/admin/revenue` | `finance.revenue` | `web/src/admin/Finance.tsx` |
| إدارة المصاريف | `/admin/expenses` | `finance.audit` | `web/src/admin/FinanceB.tsx` |
| الصناديق الدوّارة | `/admin/petty` | `finance.petty` | `web/src/admin/FinanceB.tsx` |
| سندات الصرف | `/admin/vouchers` | `finance.vouchers` | `web/src/admin/FinanceB.tsx` |
| فحص الأرقام | `/admin/number-checks` | `finance.checks` | `web/src/admin/FinanceB.tsx` |
| إعدادات الأموال | `/admin/finance-settings` | `finance.settings` | `web/src/admin/FinanceB.tsx` |

## fleet
- **المجلد:** `server/internal/apps/fleet/` — القواعد بـ`README.md`
- **الجداول:** `fleet_vehicles` · `fleet_documents` · `fleet_missions` · `fleet_logs` · `fleet_ratings` · `fleet_reservations` · `fleet_trip_ratings` · `fleet_incidents` · `fleet_incident_photos` · `fleet_parts` · `fleet_washes` · `fleet_drivers`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `fleet.manage` | إداري السيارات: السيارات وورقها، الصيانة والزيت، التقييم اليومي، وبدء مشوار بسيارة صيانتها فايتة بسبب | بالصلاحية (بلا وحدة) | `GET /api/v1/fleet/drivers`<br>`POST /api/v1/fleet/authorized`<br>`POST /api/v1/fleet/incidents`<br>`POST /api/v1/fleet/incidents/{id}/resolve`<br>`POST /api/v1/fleet/logs`<br>`POST /api/v1/fleet/logs/{id}/void`<br>`POST /api/v1/fleet/parts`<br>`POST /api/v1/fleet/reservations/{id}/cancel`<br>`POST /api/v1/fleet/reservations/{id}/decide`<br>`POST /api/v1/fleet/trips`<br>`POST /api/v1/fleet/trips/{id}/cancel`<br>`POST /api/v1/fleet/trips/{id}/end`<br>`POST /api/v1/fleet/trips/{id}/rate`<br>`POST /api/v1/fleet/vehicles`<br>`POST /api/v1/fleet/vehicles/{id}/deactivate`<br>`POST /api/v1/fleet/vehicles/{id}/documents`<br>`POST /api/v1/fleet/vehicles/{id}/odometer`<br>`PUT /api/v1/fleet/ratings/{vehicle}`<br>`PUT /api/v1/fleet/vehicles/{id}`<br>`PUT /api/v1/old/vehicle-bookings/{id}/decide` |
| `fleet.monitor` | يشوف السيارات والمشاوير والسجل والتنبيهات (قراءة بس — المراقب) | بالصلاحية (بلا وحدة) | `GET /api/v1/fleet/authorized`<br>`GET /api/v1/fleet/incidents`<br>`GET /api/v1/fleet/incidents/{id}/photos/{file}`<br>`GET /api/v1/fleet/logs`<br>`GET /api/v1/fleet/logs/{id}/receipt`<br>`GET /api/v1/fleet/parts`<br>`GET /api/v1/fleet/ratings`<br>`GET /api/v1/fleet/reservations`<br>`GET /api/v1/fleet/trips`<br>`GET /api/v1/fleet/vehicles`<br>`GET /api/v1/old/vehicles/alerts` |
| `fleet.use` | يبدي مشواره بسيارة الشركة وينهيه، ويسجّل تعبئة الوقود بوصل | بالصلاحية (بلا وحدة) | `GET /api/v1/fleet/available`<br>`GET /api/v1/me/fleet/incidents`<br>`GET /api/v1/me/fleet/incidents/{id}/photos/{file}`<br>`GET /api/v1/me/fleet/reservations`<br>`GET /api/v1/me/fuel/{id}/receipt`<br>`GET /api/v1/me/trips`<br>`GET /api/v1/old/vehicle-bookings`<br>`GET /api/v1/old/vehicle-missions`<br>`GET /api/v1/old/vehicles`<br>`GET /api/v1/old/vehicles/options`<br>`POST /api/v1/me/fleet/incidents`<br>`POST /api/v1/me/fleet/reservations`<br>`POST /api/v1/me/fleet/reservations/{id}/cancel`<br>`POST /api/v1/me/fuel`<br>`POST /api/v1/me/trips`<br>`POST /api/v1/me/trips/{id}/end`<br>`POST /api/v1/old/vehicle-bookings`<br>`POST /api/v1/old/vehicle-missions`<br>`PUT /api/v1/old/vehicle-bookings/{id}/cancel`<br>`PUT /api/v1/old/vehicle-missions/{id}/end` |
| `fleet.wash` | عامل الغسل: يأشّر «تم الغسل» للسيارة مرة باليوم (والتراجع بنفس اليوم) | بالصلاحية (بلا وحدة) | `DELETE /api/v1/old/car-wash/{vehicle}`<br>`GET /api/v1/fleet/wash`<br>`GET /api/v1/old/car-wash`<br>`POST /api/v1/fleet/wash/{vehicle}`<br>`POST /api/v1/fleet/wash/{vehicle}/undo`<br>`POST /api/v1/old/car-wash/{vehicle}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| مشاويري | `/me/trips` | `fleet.use` | `web/src/admin/Fleet.tsx` |
| غسل السيارات | `/me/wash` | `fleet.wash` | `web/src/admin/FleetB.tsx` |
| السيارات | `/admin/fleet` | `fleet.monitor` | `web/src/admin/Fleet.tsx` |

## geo
- **المجلد:** `server/internal/apps/geo/` — القواعد بـ`README.md`
- **الجداول:** `geo_divisions` · `geo_localities`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `geo.manage_localities` | يضيف منطقة (حي) تحت قضاء أو ناحية، أو يوقفها | منحة الشركة كلها | `GET /api/v1/geo/localities/manage`<br>`POST /api/v1/geo/localities`<br>`POST /api/v1/geo/localities/{id}/active` |
| `geo.view` | يشوف المحافظات والأقضية والنواحي والمناطق (بيانات مرجعية) | أي داخل | `GET /api/v1/geo/divisions`<br>`GET /api/v1/geo/localities` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| المناطق | `/admin/localities` | `geo.manage_localities` | `web/src/admin/Localities.tsx` |

## gps
- **المجلد:** `server/internal/apps/gps/` — القواعد بـ`README.md`
- **الجداول:** `gps_prices` · `gps_sims` · `gps_devices` · `gps_renewals` · `gps_followups` · `gps_maintenance` · `gps_files` · `gps_installs`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `gps.followup` | متابعة الاشتراكات المنتهية: قائمة المستحق والاتصال بالزبون وتسجيل النتيجة (الجودة) | بالصلاحية (بلا وحدة) | `GET /api/v1/gps/followup`<br>`POST /api/v1/gps/followup/{id}` |
| `gps.install_costs` | يشوف تقرير تكاليف شد أجهزة الـGPS: شهر × كادر (الحسابات) | بالصلاحية (بلا وحدة) | `GET /api/v1/gps/install-costs` |
| `gps.manage` | مسؤول الـGPS: يكمّل الأجهزة (فحص، تفعيل، تسليم)، يوافق التجديد، يدير الشرائح والصيانة | بالصلاحية (بلا وحدة) | `GET /api/v1/gps/devices`<br>`GET /api/v1/gps/devices/{id}`<br>`GET /api/v1/gps/devices/{id}/files/{file}`<br>`GET /api/v1/gps/installers`<br>`GET /api/v1/gps/maintenance`<br>`GET /api/v1/gps/renewals`<br>`GET /api/v1/gps/sims`<br>`POST /api/v1/gps/devices/{id}/advance`<br>`POST /api/v1/gps/devices/{id}/cancel`<br>`POST /api/v1/gps/devices/{id}/files`<br>`POST /api/v1/gps/devices/{id}/install`<br>`POST /api/v1/gps/maintenance/{id}`<br>`POST /api/v1/gps/renewals/{id}/decide`<br>`POST /api/v1/gps/sims`<br>`POST /api/v1/gps/sims/{id}/burn`<br>`POST /api/v1/gps/sims/{id}/release` |
| `gps.prices` | يحدد سعر كل نوع اشتراك بتاريخ سريان | منحة الشركة كلها | `GET /api/v1/gps/prices/all`<br>`POST /api/v1/gps/prices` |
| `gps.request` | يسجّل بيع جهاز GPS أو تجديد أو صيانة باسمه ويتابع طلباته، ويشوف أسعار الاشتراك | بالصلاحية (بلا وحدة) | `GET /api/v1/gps/prices`<br>`GET /api/v1/gps/requests/lookup`<br>`GET /api/v1/gps/requests/mine`<br>`POST /api/v1/gps/requests/devices`<br>`POST /api/v1/gps/requests/devices/{id}/files`<br>`POST /api/v1/gps/requests/maintenance`<br>`POST /api/v1/gps/requests/renewals` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| طلبات الـGPS مالتي | `/me/gps` | `gps.request` | `web/src/admin/Gps.tsx` |
| تكاليف الشد | `/admin/gps-install-costs` | `gps.install_costs` | `web/src/admin/GpsInstallCosts.tsx` |
| الـGPS | `/admin/gps` | `gps.manage` | `web/src/admin/Gps.tsx` |
| متابعة الـGPS المنتهي | `/admin/gps-followup` | `gps.followup` | `web/src/admin/Gps.tsx` |
| أسعار اشتراك الـGPS | `/admin/gps-prices` | `gps.prices` | `web/src/admin/Gps.tsx` |

## ideas
- **المجلد:** `server/internal/apps/ideas/` — القواعد بـ`README.md`
- **الجداول:** `employee_ideas`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `ideas.review` | يرد على أفكار موظفين وحداته خلال 48 ساعة: نطبقها / نجربها / لا وليش | بالصلاحية، بنطاق الوحدة | `GET /api/v1/ideas`<br>`POST /api/v1/ideas/{id}/decide` |
| `ideas.submit` | «عندي فكرة»: يقترح تحسين لشغله ويشوف الرد | سجلاته هو | `GET /api/v1/me/ideas`<br>`POST /api/v1/me/ideas` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| عندي فكرة | `/me/ideas` | `ideas.submit` | `web/src/pages/Ideas.tsx` |
| أفكار الموظفين | `/admin/ideas` | `ideas.review` | `web/src/pages/Ideas.tsx` |

## itassets
- **المجلد:** `server/internal/apps/itassets/` — القواعد بـ`README.md`
- **الجداول:** `it_assets` · `it_asset_logs`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `itassets.manage` | تقنية المعلومات: جرد الأجهزة (حاسبات، شبكة، طابعات…) وسجل صيانتها ومنو ماسكها | بالصلاحية (بلا وحدة) | `GET /api/v1/it/assets`<br>`GET /api/v1/it/assets/{id}`<br>`GET /api/v1/it/staff`<br>`POST /api/v1/it/assets`<br>`POST /api/v1/it/assets/{id}/logs`<br>`POST /api/v1/it/assets/{id}/retire`<br>`PUT /api/v1/it/assets/{id}` |
| `itassets.mine` | يشوف الأجهزة اللي بعهدته ويبلّغ عن عطل | سجلاته هو | `GET /api/v1/me/devices`<br>`POST /api/v1/me/devices/{id}/fault` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| أجهزتي | `/me/devices` | `itassets.mine` | `web/src/admin/ITAssets.tsx` |
| أجهزة تقنية المعلومات | `/admin/it` | `itassets.manage` | `web/src/admin/ITAssets.tsx` |

## leaves
- **المجلد:** `server/internal/apps/leaves/` — القواعد بـ`README.md`
- **الجداول:** `leave_types` · `leave_rules` · `leave_requests` · `leave_balance_entries`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `leaves.manage` | يدير الإجازات: الأنواع وقواعدها، ومسار كل نوع، والأرصدة | منحة الشركة كلها | `GET /api/v1/leaves/balances`<br>`GET /api/v1/leaves/types`<br>`GET /api/v1/leaves/types/{id}/rules`<br>`POST /api/v1/leaves/balances`<br>`POST /api/v1/leaves/rules/{id}/stop`<br>`POST /api/v1/leaves/types`<br>`POST /api/v1/leaves/types/{id}/active`<br>`POST /api/v1/leaves/types/{id}/rules`<br>`PUT /api/v1/leaves/types/{id}` |
| `leaves.my` | يطلب إجازته ويتابعها ويسحبها، ويشوف رصيده | سجلاته هو | `DELETE /api/v1/old/leaves/{id}`<br>`GET /api/v1/me/leaves`<br>`GET /api/v1/old/leaves/mine`<br>`POST /api/v1/me/leaves`<br>`POST /api/v1/me/leaves/{id}/withdraw`<br>`POST /api/v1/old/leaves` |
| `leaves.request_for` | يقدّم إجازة بالنيابة عن موظف بوحداته (مثلاً تلفونه مطفي) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/leaves/for/types`<br>`POST /api/v1/leaves/for/{account}` |
| `leaves.view` | يشوف إجازات الموظفين بوحداته (بلا موافقة — الموافقة من المسار) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/leaves` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الإجازات | `/admin/leaves` | `leaves.view` | `web/src/admin/Leaves.tsx` |
| إعدادات الإجازات | `/admin/leave-settings` | `leaves.manage` | `web/src/admin/LeaveSettings.tsx` |

## legacy
- **المجلد:** `server/internal/apps/legacy/` — القواعد بـ`README.md`
- **الجداول:** `legacy_batches` · `legacy_map` · `legacy_issues` · `legacy_records`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `legacy.import` | يستورد بيانات النظام القديم من ملفات CSV (فحص قبل التطبيق) ويشوف تقرير المطابقة والأرشيف | المالك بس | `GET /api/v1/legacy/batches`<br>`GET /api/v1/legacy/batches/{id}`<br>`GET /api/v1/legacy/batches/{id}/issues.csv`<br>`GET /api/v1/legacy/find`<br>`GET /api/v1/legacy/reconcile`<br>`GET /api/v1/legacy/records`<br>`GET /api/v1/legacy/spec`<br>`POST /api/v1/legacy/batches/{id}/apply`<br>`POST /api/v1/legacy/check` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| استيراد البيانات | `/admin/legacy-import` | `legacy.import` | `web/src/admin/LegacyImport.tsx` |

## letters
- **المجلد:** `server/internal/apps/letters/` — القواعد بـ`README.md`
- **الجداول:** `employee_letters`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `letters.decide` | صندوق الكتب الرسمية: يوافق أو يرفض بسبب | منحة الشركة كلها | `GET /api/v1/letters`<br>`POST /api/v1/letters/{id}/decide` |
| `letters.send` | كتاب رسمي للإدارة: يقدّم ويشوف الجواب ويطبع الموافق عليه | سجلاته هو | `GET /api/v1/me/letters`<br>`POST /api/v1/me/letters`<br>`POST /api/v1/me/letters/{id}/withdraw` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| كتاب رسمي | `/me/letters` | `letters.send` | `web/src/pages/Letters.tsx` |
| الكتب الرسمية | `/admin/letters` | `letters.decide` | `web/src/pages/Letters.tsx` |

## media
- **المجلد:** `server/internal/apps/media/` — القواعد بـ`README.md`
- **الجداول:** `media_briefs`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `media.manage` | الإعلام: يشوف المشاريع المحوّلة للتصوير، يحدد الموعد، ويأشّر صوّرنا ونشرنا ويا الرابط | بالصلاحية (بلا وحدة) | `GET /api/v1/media/briefs`<br>`POST /api/v1/media/briefs/{id}/step` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الإعلام (التصوير) | `/admin/media` | `media.manage` | `web/src/admin/Media.tsx` |

## notifications
- **المجلد:** `server/internal/apps/notifications/` — القواعد بـ`README.md`
- **الجداول:** `notifications`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `notifications.my_inbox` | يشوف تبليغاته هو | سجلاته هو | `GET /api/v1/me/notifications`<br>`GET /api/v1/old/notifications` |
| `notifications.read` | يأشّر تبليغاته كمقروءة | سجلاته هو | `POST /api/v1/me/notifications/read-all`<br>`POST /api/v1/me/notifications/{id}/read`<br>`POST /api/v1/old/notifications/read-all`<br>`POST /api/v1/old/notifications/{id}/read` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| إشعاراتي | `/me/notifications` | `notifications.my_inbox` | `web/src/pages/Notifications.tsx` |

## oldui
- **المجلد:** `server/internal/apps/oldui/` — القواعد بـ`README.md`
- **الجداول:** `oldui_coord_drafts` · `oldui_leader_statements`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `oldui.me` | يشوف حسابه وصلاحياته بشكل الواجهة القديمة (مترجمة من منصبه وصلاحياته اليدوية) | سجلاته هو | `GET /api/v1/old/ai/agent-names`<br>`GET /api/v1/old/ai/my-watch`<br>`GET /api/v1/old/auth/me`<br>`GET /api/v1/old/core/my-grants`<br>`GET /api/v1/old/duties/me`<br>`GET /api/v1/old/files/token`<br>`GET /api/v1/old/justifications/mine`<br>`GET /api/v1/old/matrix-courier/state`<br>`GET /api/v1/old/me/money-target`<br>`GET /api/v1/old/me/profile`<br>`GET /api/v1/old/me/view-permissions`<br>`GET /api/v1/old/org/my-items`<br>`GET /api/v1/old/peer/me`<br>`GET /api/v1/old/permissions/employee/{id}`<br>`GET /api/v1/old/privacy-policy`<br>`GET /api/v1/old/privacy-policy/status`<br>`GET /api/v1/old/system/switches`<br>`GET /api/v1/old/training-center/my-exam` |
| `oldui.people` | دليل الموظفين بالواجهة القديمة: الاسم والدور واللقب (بيانات مرجعية للقوائم)، والهاتف لأدوار الإدارة بس | أي داخل | `GET /api/v1/old/employees`<br>`GET /api/v1/old/employees/supervisors` |
| `oldui.relay` | مسار توافق يوزّع على أفعال v2 الأصلية (كل نداء يتفحص بفعله، والما عنده ولا واحد يطلعله 404) | أي داخل | `DELETE /api/v1/old/suppliers/{id}`<br>`DELETE /api/v1/old/tech-suppliers/{id}`<br>`GET /api/v1/old/bookings/{id}/history`<br>`GET /api/v1/old/bookings/{id}/timeline`<br>`GET /api/v1/old/dashboard/finance-summary`<br>`GET /api/v1/old/dashboard/summary`<br>`GET /api/v1/old/dashboard/today-pulse`<br>`GET /api/v1/old/expenses`<br>`GET /api/v1/old/extra-tasks`<br>`GET /api/v1/old/gps/stats`<br>`GET /api/v1/old/leader-invoices`<br>`GET /api/v1/old/procurement`<br>`GET /api/v1/old/procurement-policy`<br>`GET /api/v1/old/procurement-standards`<br>`GET /api/v1/old/procurement/alerts`<br>`GET /api/v1/old/procurement/stats`<br>`GET /api/v1/old/supplier-relations`<br>`GET /api/v1/old/supplier-relations/{kind}/{id}/timeline`<br>`GET /api/v1/old/suppliers`<br>`GET /api/v1/old/suppliers/scores`<br>`GET /api/v1/old/suppliers/specialties`<br>`GET /api/v1/old/tech-suppliers`<br>`GET /api/v1/old/tech-suppliers/can`<br>`GET /api/v1/old/tech-suppliers/mine`<br>`GET /api/v1/old/work-reports`<br>`GET /api/v1/old/work-reports/counts`<br>`POST /api/v1/old/procurement`<br>`POST /api/v1/old/procurement/{id}/remind`<br>`POST /api/v1/old/procurement/{id}/review`<br>`POST /api/v1/old/supplier-relations/{kind}/{id}/contact`<br>`POST /api/v1/old/suppliers`<br>`POST /api/v1/old/suppliers/specialties`<br>`POST /api/v1/old/suppliers/{id}/rate`<br>`POST /api/v1/old/tech-suppliers`<br>`PUT /api/v1/old/expenses/{id}/status`<br>`PUT /api/v1/old/procurement-alerts/{id}`<br>`PUT /api/v1/old/procurement-policy`<br>`PUT /api/v1/old/procurement-policy/ceiling`<br>`PUT /api/v1/old/procurement-standards`<br>`PUT /api/v1/old/procurement/{id}/fulfill`<br>`PUT /api/v1/old/procurement/{id}/status`<br>`PUT /api/v1/old/supplier-relations/policy`<br>`PUT /api/v1/old/suppliers/{id}`<br>`PUT /api/v1/old/tech-suppliers/access/{employee}` |

## org
- **المجلد:** `server/internal/apps/org/` — القواعد بـ`README.md`
- **الجداول:** `org_structure_versions` · `org_unit_types` · `org_units` · `org_position_kinds` · `org_positions` · `org_position_assignments`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `org.activate_version` | يفعّل نسخة هيكل جديدة (القديمة تتأرشف والتعيينات تنتقل) | المالك بس | `POST /api/v1/org/versions/{id}/activate` |
| `org.assign_position` | يعيّن موظف بمنصب أو ينهي تعيينه أو يلغيه (بسبب) — بنطاقه وبرتبة ≤ رتبته | بالصلاحية، بنطاق الوحدة | `POST /api/v1/org/assignments`<br>`POST /api/v1/org/assignments/{id}/cancel`<br>`POST /api/v1/org/assignments/{id}/end` |
| `org.manage_structure` | يبني الهيكل: نسخ، وحدات، مناصب، أنواع مناصب (ما ينحذف شي) | المالك بس | `POST /api/v1/org/position-kinds`<br>`POST /api/v1/org/positions`<br>`POST /api/v1/org/positions/{id}/active`<br>`POST /api/v1/org/units`<br>`POST /api/v1/org/units/{id}/active`<br>`POST /api/v1/org/versions`<br>`POST /api/v1/org/versions/blueprint`<br>`POST /api/v1/org/versions/{id}/discard`<br>`PUT /api/v1/org/positions/{id}`<br>`PUT /api/v1/org/units/{id}` |
| `org.my_positions` | يشوف مناصبه هو | سجلاته هو | `GET /api/v1/me/positions`<br>`GET /api/v1/old/org/me` |
| `org.view` | يشوف الهيكل والوحدات والمناصب ومنو ماسكها اليوم | بالصلاحية (بلا وحدة) | `GET /api/v1/old/org/chart`<br>`GET /api/v1/org/position-kinds`<br>`GET /api/v1/org/tree`<br>`GET /api/v1/org/versions` |
| `org.view_history` | يشوف تاريخ تعيينات منصب (بنطاقه: مناصب وحداته) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/org/positions/{id}/assignments` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| مناصبي | `/me/positions` | `org.my_positions` | `web/src/pages/Me.tsx` |
| الهيكل والمناصب | `/admin/structure` | `org.view` | `web/src/admin/Structure.tsx` |

## orgdesk
- **المجلد:** `server/internal/apps/orgdesk/` — القواعد بـ`README.md`
- **الجداول:** `org_issues` · `org_issue_comments` · `org_authority` · `org_directives` · `org_directive_acks`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `orgdesk.authority` | يعدّل جدول الصلاحيات (DOA) للإدارات: شنو يقرر المدير لحاله وشنو يرفعه وسقفه | منحة الشركة كلها | `PUT /api/v1/orgdesk/units/{id}/authority` |
| `orgdesk.manage` | مدير الإدارة: يغيّر حالة مشاكل إدارته ويكتب خطة حلها | بالصلاحية، بنطاق الوحدة | `GET /api/v1/orgdesk/directives`<br>`GET /api/v1/orgdesk/units/{id}/outputs`<br>`POST /api/v1/orgdesk/directives`<br>`POST /api/v1/orgdesk/directives/{id}/archive`<br>`POST /api/v1/orgdesk/issues/{id}/status` |
| `orgdesk.my_directives` | يشوف التوجيهات الموجهة إله (الشركة وإدارته ووحدته) ويقرّ إنه قراها | سجلاته هو | `GET /api/v1/me/directives`<br>`GET /api/v1/old/org/directives/mine`<br>`POST /api/v1/me/directives/{id}/ack`<br>`POST /api/v1/old/org/directives/{id}/ack` |
| `orgdesk.view` | يفتح مكتب إدارته: المشاكل والخطط والفريق وجدول الصلاحيات، ويبلّغ عن مشكلة ويعلّق | بالصلاحية، بنطاق الوحدة | `GET /api/v1/old/org/desk/{id}`<br>`GET /api/v1/old/org/regulations`<br>`GET /api/v1/orgdesk`<br>`GET /api/v1/orgdesk/units/{id}`<br>`PATCH /api/v1/old/org/issues/{id}`<br>`POST /api/v1/old/org/comments`<br>`POST /api/v1/old/org/issues`<br>`POST /api/v1/orgdesk/issues`<br>`POST /api/v1/orgdesk/issues/{id}/comments`<br>`PUT /api/v1/old/org/authority/{id}`<br>`PUT /api/v1/orgdesk/issues/{id}/solution` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| مكتب الإدارة | `/admin/orgdesk` | `orgdesk.view` | `web/src/admin/OrgDesk.tsx` |

## payroll
- **المجلد:** `server/internal/apps/payroll/` — القواعد بـ`README.md`
- **الجداول:** `payroll_salaries` · `payroll_advances` · `payroll_runs` · `payroll_slips` · `payroll_adjustments` · `payroll_config` · `payroll_profiles` · `payroll_downtime` · `payroll_fixed_costs`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `payroll.manage` | الرواتب: الراتب الثابت، السلف، الإضافات، والكشف الشهري واعتماده والإكسل | المالك بس | `GET /api/v1/payroll/advances`<br>`GET /api/v1/payroll/config`<br>`GET /api/v1/payroll/downtime`<br>`GET /api/v1/payroll/fixed-costs`<br>`GET /api/v1/payroll/profit`<br>`GET /api/v1/payroll/runs`<br>`GET /api/v1/payroll/runs/{month}`<br>`GET /api/v1/payroll/runs/{month}/export`<br>`GET /api/v1/payroll/salaries`<br>`GET /api/v1/payroll/salaries/{account}`<br>`GET /api/v1/payroll/targets`<br>`POST /api/v1/payroll/adjustments`<br>`POST /api/v1/payroll/adjustments/{id}/void`<br>`POST /api/v1/payroll/advances/{id}/decide`<br>`POST /api/v1/payroll/downtime`<br>`POST /api/v1/payroll/downtime/{id}/stop`<br>`POST /api/v1/payroll/fixed-costs`<br>`POST /api/v1/payroll/fixed-costs/{id}/stop`<br>`POST /api/v1/payroll/runs/{month}/draft`<br>`POST /api/v1/payroll/runs/{month}/lock`<br>`POST /api/v1/payroll/salaries/{account}`<br>`PUT /api/v1/payroll/margin`<br>`PUT /api/v1/payroll/profiles/{account}`<br>`PUT /api/v1/payroll/split` |
| `payroll.my` | يشوف راتبه وكشوفه المقفولة وهدفه ووين وصل الفريق (بلا أسماء)، ويطلب سلفة | سجلاته هو | `GET /api/v1/me/salary`<br>`GET /api/v1/me/target`<br>`POST /api/v1/me/advances`<br>`POST /api/v1/me/advances/{id}/withdraw` |
| `payroll.totals` | يشوف مجموع رواتب الشهر (بلا أسماء ولا رواتب أحد) | بالصلاحية (بلا وحدة) | `GET /api/v1/payroll/totals` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| راتبي | `/me/salary` | `payroll.my` | `web/src/admin/Payroll.tsx` |
| هدفي والفريق | `/me/target` | `payroll.my` | `web/src/admin/PayrollB.tsx` |
| الرواتب | `/admin/payroll` | `payroll.manage` | `web/src/admin/Payroll.tsx` |
| مجموع الرواتب | `/admin/payroll-totals` | `payroll.totals` | `web/src/admin/PayrollB.tsx` |

## plansets
- **المجلد:** `server/internal/apps/plansets/` — القواعد بـ`README.md`
- **الجداول:** `plan_sets` · `plan_files`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `plansets.manage` | يفتح سيت مخططات لمشروع، يرفع المخططات بأقسامها، يشيل ملف بسبب، ويأرشف | بالصلاحية (بلا وحدة) | `GET /api/v1/plansets-options`<br>`POST /api/v1/plansets`<br>`POST /api/v1/plansets/files/{id}/remove`<br>`POST /api/v1/plansets/{id}/archive`<br>`POST /api/v1/plansets/{id}/files`<br>`PUT /api/v1/plansets/{id}` |
| `plansets.view` | يشوف سيتات المخططات وملفاتها ويطبع الحزمة (المخططات + عرض السعر بهوية الشركة) | بالصلاحية (بلا وحدة) | `GET /api/v1/plansets`<br>`GET /api/v1/plansets/files/{id}`<br>`GET /api/v1/plansets/{id}` |

## profile
- **المجلد:** `server/internal/apps/profile/` — القواعد بـ`README.md`
- **الجداول:** `profiles` · `profile_photos`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `profile.manage` | يعدّل ملفات الموظفين: الاسم الكامل، الجنس، الميلاد (بنطاقه، ومو ملفه هو) | بالصلاحية، بنطاق الوحدة | `PUT /api/v1/profiles/{id}` |
| `profile.my_menu` | يشوف قائمته الدائرية | سجلاته هو | `GET /api/v1/me/menu` |
| `profile.photo` | يحط صورته الشخصية أو يغيّرها أو يشيلها (يشوفها هو بس) | سجلاته هو | `GET /api/v1/me/photo`<br>`POST /api/v1/me/photo`<br>`POST /api/v1/me/photo/remove` |
| `profile.today` | يشوف «شغلي اليوم» بالرئيسية — اللي ينتظره بكل شغلة إله صلاحيتها | سجلاته هو | `GET /api/v1/me/today` |
| `profile.update_own` | يعدّل بملفه: الطوارئ، العنوان، النبذة، الوضع الليلي | سجلاته هو | `PUT /api/v1/me/profile` |
| `profile.view` | يشوف ملفات الموظفين (بنطاقه: موظفين وحداته) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/profiles/{id}` |
| `profile.view_own` | يشوف ملفه هو | سجلاته هو | `GET /api/v1/me/profile` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| ملفي | `/me` | `profile.view_own` | `web/src/pages/Me.tsx` |

## projects
- **المجلد:** `server/internal/apps/projects/` — القواعد بـ`README.md`
- **الجداول:** `projects_config` · `project_counters` · `projects` · `project_viewers` · `project_photos` · `project_reports` · `project_payments` · `project_contract_changes` · `project_events` · `project_visits` · `project_visit_crew` · `project_deadlines` · `project_escalations` · `project_watchers` · `project_stage_limits` · `project_delay_reasons`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `projects.all` | كل مشاريع الشركة، ويوجّه المشروع لعضو (الرئيس والنائب) | بالصلاحية (بلا وحدة) | `PUT /api/v1/projects/{id}/owner` |
| `projects.assigned` | يشوف المشاريع الموجّهة إله ويرفع صور وتقارير | سجلاته هو | `GET /api/v1/me/projects`<br>`GET /api/v1/me/projects/{id}`<br>`GET /api/v1/me/projects/{id}/contract`<br>`GET /api/v1/me/projects/{id}/materials`<br>`GET /api/v1/me/projects/{id}/photos/{photo}`<br>`POST /api/v1/me/projects/{id}/photos`<br>`POST /api/v1/me/projects/{id}/reports` |
| `projects.confirm_payments` | يأكد دفعات المشاريع أو يلغيها بسبب (المحاسب) | بالصلاحية (بلا وحدة) | `GET /api/v1/projects/money`<br>`GET /api/v1/projects/payments`<br>`POST /api/v1/projects/payments/{id}/cancel`<br>`POST /api/v1/projects/payments/{id}/confirm` |
| `projects.crew` | يوافق على طلبات كادر المشاريع ويعيّن الفنيين (بفحص التعارض) | بالصلاحية (بلا وحدة) | `GET /api/v1/projects/visits`<br>`GET /api/v1/projects/visits/{id}/crew-options`<br>`POST /api/v1/projects/visits/{id}/decide` |
| `projects.monitor` | يتابع المشاريع: الواكف، المهلة، التصعيد، «المراقب متابع» (بلا نقاط) | بالصلاحية (بلا وحدة) | `GET /api/v1/projects/followup`<br>`POST /api/v1/projects/{id}/deadline`<br>`POST /api/v1/projects/{id}/escalate`<br>`POST /api/v1/projects/{id}/watch` |
| `projects.own` | يسوي مشروع ويدير مشاريعه: المراحل، العرض والعقد، الدفعات، الموجّه إلهم، واستلام الحجوزات | بالصلاحية (بلا وحدة) | `GET /api/v1/projects`<br>`GET /api/v1/projects/customers`<br>`GET /api/v1/projects/inbox`<br>`GET /api/v1/projects/options`<br>`POST /api/v1/projects`<br>`POST /api/v1/projects/inbox/{booking}/receive`<br>`POST /api/v1/projects/visits/{id}/cancel`<br>`POST /api/v1/projects/visits/{id}/done`<br>`POST /api/v1/projects/{id}/advance`<br>`POST /api/v1/projects/{id}/back`<br>`POST /api/v1/projects/{id}/contract`<br>`POST /api/v1/projects/{id}/contract-change`<br>`POST /api/v1/projects/{id}/delay-reason`<br>`POST /api/v1/projects/{id}/hold`<br>`POST /api/v1/projects/{id}/media`<br>`POST /api/v1/projects/{id}/payments`<br>`POST /api/v1/projects/{id}/quotation`<br>`POST /api/v1/projects/{id}/reject`<br>`POST /api/v1/projects/{id}/resume`<br>`POST /api/v1/projects/{id}/viewers`<br>`POST /api/v1/projects/{id}/visits`<br>`POST /api/v1/projects/{id}/work-type` |
| `projects.settings` | إعدادات المشاريع: حد العرض والعقد وأيام الواكف | منحة الشركة كلها | `GET /api/v1/projects/settings`<br>`GET /api/v1/projects/stage-limits`<br>`PUT /api/v1/projects/settings`<br>`PUT /api/v1/projects/stage-limits` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| مشاريعي | `/me/projects` | `projects.assigned` | `web/src/pages/MyProjects.tsx` |
| المشاريع | `/admin/projects` | `projects.own` | `web/src/admin/Projects.tsx` |
| فلوس المشاريع | `/admin/project-payments` | `projects.confirm_payments` | `web/src/admin/ProjectPayments.tsx` |
| إحصائيات المشاريع | `/admin/project-stats` | `projects.confirm_payments` | `web/src/admin/ProjectStats.tsx` |
| كادر المشاريع | `/admin/project-visits` | `projects.crew` | `web/src/admin/ProjectVisits.tsx` |
| إعدادات المشاريع | `/admin/project-settings` | `projects.settings` | `web/src/admin/ProjectSettings.tsx` |
| متابعة المشاريع | `/admin/project-followup` | `projects.monitor` | `web/src/admin/ProjectFollowup.tsx` |

## purchasing
- **المجلد:** `server/internal/apps/purchasing/` — القواعد بـ`README.md`
- **الجداول:** `purchasing_config` · `suppliers` · `supplier_contacts` · `material_counters` · `material_requests` · `material_lines` · `material_quotes` · `supplier_ratings` · `material_events` · `purchase_standards` · `purchase_alerts`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `purchasing.handle` | يشوف طلبات المواد ويسعّرها (والعروض) ويرفضها ويأشّر «تم» ويقيّم المورد | بالصلاحية (بلا وحدة) | `GET /api/v1/purchasing/locations`<br>`GET /api/v1/purchasing/my-alerts`<br>`GET /api/v1/purchasing/requests`<br>`GET /api/v1/purchasing/requests/{id}`<br>`GET /api/v1/purchasing/supplier-options`<br>`POST /api/v1/purchasing/alerts/{id}/justify`<br>`POST /api/v1/purchasing/requests/{id}/close-rest`<br>`POST /api/v1/purchasing/requests/{id}/lines/{line}/done`<br>`POST /api/v1/purchasing/requests/{id}/price`<br>`POST /api/v1/purchasing/requests/{id}/reject`<br>`POST /api/v1/purchasing/requests/{id}/reprice` |
| `purchasing.monitor` | يشوف تنبيهات رقابة الأسعار وتبريراتها والأسعار الستاندرد | بالصلاحية (بلا وحدة) | `GET /api/v1/purchasing/alerts`<br>`GET /api/v1/purchasing/standards`<br>`GET /api/v1/purchasing/standards/{product}/history` |
| `purchasing.my` | يطلب مواد (للزبون أو احتياج) ويتابع طلباته | سجلاته هو | `GET /api/v1/me/purchasing`<br>`GET /api/v1/me/purchasing/{id}`<br>`POST /api/v1/me/purchasing`<br>`POST /api/v1/me/purchasing/{id}/withdraw` |
| `purchasing.reports` | يشوف تقرير المشتريات الشهري وينزّله إكسل | بالصلاحية (بلا وحدة) | `GET /api/v1/purchasing/report`<br>`GET /api/v1/purchasing/report.xlsx` |
| `purchasing.settings` | يغيّر حد العرضين وحد الموافقة ونسب رقابة الأسعار | منحة الشركة كلها | `GET /api/v1/purchasing/settings`<br>`PUT /api/v1/purchasing/settings`<br>`PUT /api/v1/purchasing/standards/{product}` |
| `purchasing.suppliers_company` | يدير موردين الشركة وسجل التواصل وياهم | بالصلاحية (بلا وحدة) | `GET /api/v1/purchasing/suppliers/company`<br>`GET /api/v1/purchasing/suppliers/company/{id}/contacts`<br>`POST /api/v1/purchasing/suppliers/company`<br>`POST /api/v1/purchasing/suppliers/company/{id}/active`<br>`POST /api/v1/purchasing/suppliers/company/{id}/contacts`<br>`PUT /api/v1/purchasing/suppliers/company/{id}` |
| `purchasing.suppliers_tech` | يدير موردين التقنيين وسجل التواصل وياهم | بالصلاحية (بلا وحدة) | `GET /api/v1/purchasing/suppliers/technician`<br>`GET /api/v1/purchasing/suppliers/technician/{id}/contacts`<br>`POST /api/v1/purchasing/suppliers/technician`<br>`POST /api/v1/purchasing/suppliers/technician/{id}/active`<br>`POST /api/v1/purchasing/suppliers/technician/{id}/contacts`<br>`PUT /api/v1/purchasing/suppliers/technician/{id}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| طلباتي للمواد | `/me/purchasing` | `purchasing.my` | `web/src/pages/MyPurchasing.tsx` |
| المشتريات | `/admin/purchasing` | `purchasing.handle` | `web/src/admin/Purchasing.tsx` |
| موردين الشركة | `/admin/suppliers` | `purchasing.suppliers_company` | `web/src/admin/Suppliers.tsx` |
| موردين التقنيين | `/admin/tech-suppliers` | `purchasing.suppliers_tech` | `web/src/admin/Suppliers.tsx` |
| رقابة المشتريات | `/admin/purchase-monitor` | `purchasing.monitor` | `web/src/admin/PurchaseMonitor.tsx` |
| تقرير المشتريات | `/admin/purchase-report` | `purchasing.reports` | `web/src/admin/PurchaseReport.tsx` |

## quality
- **المجلد:** `server/internal/apps/quality/` — القواعد بـ`README.md`
- **الجداول:** `quality_settings` · `complaints` · `complaint_events` · `quality_followups` · `quality_preventive_decisions` · `complaint_objections`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `quality.handle` | يعالج الشكاوى المكلّف بيها: اتصال، ملاحظة، تمت المعالجة، الإغلاق، ربط الموظف المسبّب | بالصلاحية (بلا وحدة) | `GET /api/v1/quality/staff`<br>`POST /api/v1/complaints/{id}/act`<br>`POST /api/v1/complaints/{id}/booking`<br>`POST /api/v1/complaints/{id}/employee`<br>`POST /api/v1/quality/followups/{id}/act`<br>`POST /api/v1/quality/preventive/{customer}/decide`<br>`PUT /api/v1/old/complaints/{id}`<br>`PUT /api/v1/old/complaints/{id}/contact`<br>`PUT /api/v1/old/complaints/{id}/no-answer`<br>`PUT /api/v1/old/complaints/{id}/no-answer-close`<br>`PUT /api/v1/old/complaints/{id}/notes`<br>`PUT /api/v1/old/complaints/{id}/resolve` |
| `quality.manage_settings` | يحدد وحدة الجودة ومهل الشكاوى والمتابعة | بالصلاحية (بلا وحدة) | `GET /api/v1/quality/settings`<br>`GET /api/v1/quality/units`<br>`PUT /api/v1/quality/settings` |
| `quality.reassign` | يبدّل المكلّف بالشكوى (بسبب) — رئيس الجودة | بالصلاحية (بلا وحدة) | `GET /api/v1/quality/assignees`<br>`POST /api/v1/complaints/{id}/assign`<br>`POST /api/v1/complaints/{id}/objections/{objection}`<br>`POST /api/v1/quality/followups/{id}/assign` |
| `quality.report` | يسجل شكوى زبون (أي موظف) ويتابع اللي سجّلها | سجلاته هو | `GET /api/v1/me/complaints`<br>`GET /api/v1/me/complaints/customers`<br>`GET /api/v1/me/complaints/on-me`<br>`GET /api/v1/old/complaints`<br>`POST /api/v1/me/complaints`<br>`POST /api/v1/me/complaints/{id}/object`<br>`POST /api/v1/old/complaints` |
| `quality.view` | يشوف كل الشكاوى وفلاترها والمتأخر | بالصلاحية (بلا وحدة) | `GET /api/v1/complaints`<br>`GET /api/v1/complaints-filters`<br>`GET /api/v1/complaints/{id}`<br>`GET /api/v1/old/complaints/{id}/events`<br>`GET /api/v1/quality/followups`<br>`GET /api/v1/quality/preventive` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الشكاوى اللي سجلتها | `/me/complaints` | `quality.report` | `web/src/pages/MyComplaints.tsx` |
| الشكاوى | `/admin/complaints` | `quality.view` | `web/src/admin/Complaints.tsx` |
| متابعة الزبائن | `/admin/followups` | `quality.view` | `web/src/admin/Followups.tsx` |

## quotations
- **المجلد:** `server/internal/apps/quotations/` — القواعد بـ`README.md`
- **الجداول:** `quotations_config` · `quotation_terms` · `quotation_counters` · `quotations` · `quotation_versions` · `quotation_lines` · `quotation_events` · `quotation_profiles`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `quotations.all` | كل عروض الشركة (الرئيس والنائب) | بالصلاحية (بلا وحدة) | — |
| `quotations.create` | يسوي عرض سعر ويشوف اللي سواه بس (أساس كل درجات العروض) | بالصلاحية (بلا وحدة) | `GET /api/v1/quotations`<br>`GET /api/v1/quotations/customers`<br>`GET /api/v1/quotations/terms`<br>`GET /api/v1/quotations/{id}`<br>`GET /api/v1/quotations/{id}/print/{n}`<br>`POST /api/v1/quotations`<br>`POST /api/v1/quotations/{id}/accept`<br>`POST /api/v1/quotations/{id}/booking`<br>`POST /api/v1/quotations/{id}/issue`<br>`POST /api/v1/quotations/{id}/reject`<br>`POST /api/v1/quotations/{id}/revise`<br>`POST /api/v1/quotations/{id}/withdraw`<br>`PUT /api/v1/quotations/{id}/draft`<br>`PUT /api/v1/quotations/{id}/profile` |
| `quotations.own` | يدير عروضه: نسخ جديدة، قبول، رفض، سحب، تحويل لحجز | بالصلاحية (بلا وحدة) | — |
| `quotations.settings` | إعدادات العروض: الصلاحية، حد الخصم، الضريبة، اسم الشركة، قوالب الشروط | بالصلاحية (بلا وحدة) | `GET /api/v1/quotations/settings`<br>`POST /api/v1/quotations/settings/terms`<br>`POST /api/v1/quotations/settings/terms/{id}/stop`<br>`PUT /api/v1/quotations/settings`<br>`PUT /api/v1/quotations/settings/terms/{id}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| عروض الأسعار | `/admin/quotations` | `quotations.create` | `web/src/admin/Quotations.tsx` |
| إعدادات العروض | `/admin/quotation-settings` | `quotations.settings` | `web/src/admin/QuotationSettings.tsx` |

## regulations
- **المجلد:** `server/internal/apps/regulations/` — القواعد بـ`README.md`
- **الجداول:** `regulation_articles` · `regulation_clauses` · `regulation_acceptances`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `regulations.manage` | يعدّل نص لائحة العمل (فقرات ومواد) ويشوف منو وافق — أي تعديل يطلب موافقة جديدة من الكل | منحة الشركة كلها | `GET /api/v1/regulations`<br>`GET /api/v1/regulations/signers`<br>`POST /api/v1/regulations/clauses`<br>`POST /api/v1/regulations/{kind}/{id}/active`<br>`PUT /api/v1/regulations/clauses/{id}` |
| `regulations.read` | يقرا لائحة العمل ويوافق على نصها الحالي | سجلاته هو | `GET /api/v1/me/regulations`<br>`POST /api/v1/me/regulations/accept` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| لائحة العمل | `/me/regulations` | `regulations.read` | `web/src/pages/Regulations.tsx` |
| إدارة لائحة العمل | `/admin/regulations` | `regulations.manage` | `web/src/pages/Regulations.tsx` |

## remotehours
- **المجلد:** `server/internal/apps/remotehours/` — القواعد بـ`README.md`
- **الجداول:** `remote_config` · `remote_plans` · `remote_sessions`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `remotehours.manage` | يدير ساعات البيت: الخطة والسعر، الجلسات، موعد سكّة الفترة، والإكسل | المالك بس | `GET /api/v1/remote`<br>`GET /api/v1/remote/accounts/{id}`<br>`GET /api/v1/remote/config`<br>`GET /api/v1/remote/export`<br>`POST /api/v1/remote/accounts/{id}/plan`<br>`POST /api/v1/remote/sessions/{id}/void`<br>`PUT /api/v1/remote/config` |
| `remotehours.track` | يحسب ساعات شغله من البيت (عدّاد)، ويشوف خطته وفلوسها | بالصلاحية (بلا وحدة) | `GET /api/v1/me/remote`<br>`POST /api/v1/me/remote/start`<br>`POST /api/v1/me/remote/stop` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| ساعات البيت | `/me/remote` | `remotehours.track` | `web/src/pages/MyRemote.tsx` |
| ساعات البيت | `/admin/remote` | `remotehours.manage` | `web/src/admin/Remote.tsx` |

## repairs
- **المجلد:** `server/internal/apps/repairs/` — القواعد بـ`README.md`
- **الجداول:** `repair_tickets`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `repairs.manage` | صيانة الأجهزة: يسجّل جهاز الزبون (كاميرا، إنذار، بصمة…) ويستلمه ويسلّمه بعد التصليح | بالصلاحية (بلا وحدة) | `GET /api/v1/repairs`<br>`GET /api/v1/repairs/customers`<br>`POST /api/v1/repairs`<br>`POST /api/v1/repairs/{id}/step` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| صيانة الأجهزة | `/admin/repairs` | `repairs.manage` | `web/src/admin/Repairs.tsx` |

## requests
- **المجلد:** `server/internal/apps/requests/` — القواعد بـ`README.md`
- **الجداول:** `manager_requests`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `requests.inbox` | صندوق طلبات الموظفين للمدير: يقرا ويرد (انعمل / مرفوض بسبب) | منحة الشركة كلها | `GET /api/v1/requests`<br>`POST /api/v1/requests/{id}/handle` |
| `requests.send` | يرفع طلب أو ملاحظة للمدير ويتابع ردّه | سجلاته هو | `GET /api/v1/me/requests`<br>`POST /api/v1/me/requests`<br>`POST /api/v1/me/requests/{id}/withdraw` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| طلب للمدير | `/me/requests` | `requests.send` | `web/src/pages/Requests.tsx` |
| طلبات الموظفين | `/admin/requests` | `requests.inbox` | `web/src/pages/Requests.tsx` |

## services
- **المجلد:** `server/internal/apps/services/` — القواعد بـ`README.md`
- **الجداول:** `services` · `service_price_items` · `service_prices`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `services.manage` | يضيف ويعدّل الخدمات وإعداداتها وبنود أسعارها (بلا الأسعار نفسها) | بالصلاحية (بلا وحدة) | `GET /api/v1/services/manage`<br>`POST /api/v1/services`<br>`POST /api/v1/services/items/{id}/active`<br>`POST /api/v1/services/{id}/active`<br>`POST /api/v1/services/{id}/items`<br>`PUT /api/v1/services/items/{id}`<br>`PUT /api/v1/services/{id}` |
| `services.manage_prices` | يحط أسعار الخدمات (بتاريخ سريان) — رئيس ونائب التقنيين والخدمات | بالصلاحية (بلا وحدة) | `GET /api/v1/services/items/{id}/prices`<br>`POST /api/v1/services/items/{id}/prices` |
| `services.view` | يشوف الخدمات وأسعارها الحالية (بيانات مرجعية) | أي داخل | `GET /api/v1/old/free-work-reasons`<br>`GET /api/v1/old/services`<br>`GET /api/v1/old/system-price-catalog`<br>`GET /api/v1/services`<br>`POST /api/v1/old/leader-invoices/estimate`<br>`POST /api/v1/services/quote` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| الخدمات وأسعارها | `/admin/services` | `services.manage` | `web/src/admin/Services.tsx` |

## settings
- **المجلد:** `server/internal/apps/settings/` — القواعد بـ`README.md`
- **الجداول:** `settings_items`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `settings.manage` | يدير القوائم المرجعية: يضيف، يعدّل الاسم والترتيب، يوقف (بسبب) | منحة الشركة كلها | `GET /api/v1/settings/manage/{kind}`<br>`POST /api/v1/settings/manage/{kind}`<br>`POST /api/v1/settings/manage/{kind}/{id}/active`<br>`PUT /api/v1/settings/manage/{kind}/{id}` |
| `settings.view` | يشوف القوائم المرجعية (للاختيار بالفورمات) | أي داخل | `GET /api/v1/settings/lists`<br>`GET /api/v1/settings/lists/{kind}` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| القوائم المرجعية | `/admin/settings` | `settings.manage` | `web/src/admin/Settings.tsx` |

## solar
- **المجلد:** `server/internal/apps/solar/` — القواعد بـ`README.md`
- **الجداول:** `solar_settings` · `solar_inquiries`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `solar.inquiry` | يسجّل استفسار طاقة شمسية (أسئلة المكالمة والتقدير التقريبي) ويتابع اللي سجّلها | بالصلاحية (بلا وحدة) | `GET /api/v1/me/solar/appliances`<br>`GET /api/v1/me/solar/inquiries`<br>`POST /api/v1/me/solar/estimate`<br>`POST /api/v1/me/solar/inquiries` |
| `solar.settings` | جدول استهلاك الأجهزة وأسعار المنظومات حسب الحجم | منحة الشركة كلها | `GET /api/v1/solar/settings`<br>`PUT /api/v1/solar/settings` |
| `solar.tech` | تقني الطاقة الشمسية: يستلم الاستفسار ويتصل بالزبون ويسجّل النتيجة | بالصلاحية (بلا وحدة) | `GET /api/v1/solar/inquiries`<br>`POST /api/v1/solar/inquiries/{id}/claim`<br>`POST /api/v1/solar/inquiries/{id}/contact` |
| `solar.verify` | أبو الجودة: يتصل بالزبون ويتأكد من التقني ويسكّر الاستفسار | بالصلاحية (بلا وحدة) | `GET /api/v1/solar/verify`<br>`POST /api/v1/solar/inquiries/{id}/verify` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| استفسار طاقة شمسية | `/me/solar` | `solar.inquiry` | `web/src/admin/Solar.tsx` |
| استفسارات الطاقة الشمسية | `/admin/solar` | `solar.tech` | `web/src/admin/Solar.tsx` |
| تأكيد استفسارات الطاقة الشمسية | `/admin/solar-verify` | `solar.verify` | `web/src/admin/Solar.tsx` |
| إعدادات الطاقة الشمسية | `/admin/solar-settings` | `solar.settings` | `web/src/admin/Solar.tsx` |

## stock
- **المجلد:** `server/internal/apps/stock/` — القواعد بـ`README.md`
- **الجداول:** `stock_locations` · `stock_products` · `stock_moves`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `stock.catalog` | يشوف كتالوج المنتجات (بلا الرصيد) — بيانات مرجعية لعروض الأسعار | أي داخل | `GET /api/v1/stock/catalog`<br>`GET /api/v1/stock/products/{id}/image` |
| `stock.move` | يسجل حركات المخزن (استلام، صرف، إرجاع، نقل، تسوية) بمواقع وحدته | بالصلاحية، بنطاق الوحدة | `POST /api/v1/stock/moves` |
| `stock.products` | يدير المنتجات والمواد والمواقع (ماكو حذف — إيقاف بسبب) | بالصلاحية (بلا وحدة) | `POST /api/v1/stock/locations`<br>`POST /api/v1/stock/locations/{id}/active`<br>`POST /api/v1/stock/products`<br>`POST /api/v1/stock/products/{id}/active`<br>`POST /api/v1/stock/products/{id}/image`<br>`PUT /api/v1/stock/locations/{id}`<br>`PUT /api/v1/stock/products/{id}` |
| `stock.view` | يشوف رصيد المخزن بكل المواقع وحركاته | بالصلاحية (بلا وحدة) | `GET /api/v1/stock/locations`<br>`GET /api/v1/stock/moves`<br>`GET /api/v1/stock/people`<br>`GET /api/v1/stock/products` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| المخزن | `/admin/stock` | `stock.view` | `web/src/admin/Stock.tsx` |

## system
- **المجلد:** `server/internal/apps/system/` — القواعد بـ`README.md`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `system.catalog` | يشوف كل أفعال النظام ووصفها (شاشة الصلاحيات) | بالصلاحية (بلا وحدة) | `GET /api/v1/system/catalog` |
| `system.health` | فحص إن السيرفر شغال (عام: يحتاجه المراقب الخارجي) | عام (بلا دخول) | `GET /api/v1/system/health` |
| `system.map` | خريطة النظام: كل تطبيق وشنو بيه (جداوله، صلاحياته، صفحاته، قواعده) وحالته | المالك بس | `GET /api/v1/system/map` |
| `system.whats_new` | يشوف «شنو الجديد» بالنظام | سجلاته هو | `GET /api/v1/whats-new` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| شنو الجديد | `/me/whats-new` | `system.whats_new` | `web/src/pages/WhatsNew.tsx` |
| خريطة النظام | `/admin/system-map` | `system.map` | `web/src/admin/SystemMap.tsx` |

## tools
- **المجلد:** `server/internal/apps/tools/` — القواعد بـ`README.md`
- **الجداول:** `tool_items` · `tool_standard` · `tool_personal` · `tool_checks` · `tool_check_lines` · `tool_shortages` · `tool_moves` · `tool_requests` · `tool_custody` · `tool_events`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `tools.kits` | يدير الأدوات والعدة القياسية لكل نوع منصب، ويتابع الجرد والنواقص | بالصلاحية (بلا وحدة) | `GET /api/v1/tools/kits`<br>`GET /api/v1/tools/overview`<br>`GET /api/v1/tools/shortages`<br>`POST /api/v1/tools/items`<br>`POST /api/v1/tools/items/{id}/active`<br>`POST /api/v1/tools/shortages/{id}`<br>`PUT /api/v1/tools/kits/{kind}` |
| `tools.my` | عدته وجرده اليومي، طلب أداة، وعهدة أداة من المخزن (لنفسه) | سجلاته هو | `GET /api/v1/me/tools`<br>`GET /api/v1/me/tools/custody/{id}/photo`<br>`GET /api/v1/old/inventory/checks/mine`<br>`GET /api/v1/old/inventory/ondemand`<br>`GET /api/v1/old/inventory/personal`<br>`GET /api/v1/old/inventory/requests`<br>`GET /api/v1/old/inventory/vehicle`<br>`GET /api/v1/old/tool-custody`<br>`POST /api/v1/me/tools/check`<br>`POST /api/v1/me/tools/custody`<br>`POST /api/v1/me/tools/custody/{id}/return`<br>`POST /api/v1/me/tools/requests`<br>`POST /api/v1/old/inventory/checks`<br>`POST /api/v1/old/inventory/requests`<br>`POST /api/v1/old/tool-custody/take`<br>`POST /api/v1/old/tool-custody/{id}/return`<br>`PUT /api/v1/me/tools/personal` |
| `tools.store` | مخزن الأدوات: الاستلام والتسوية، صرف الطلبات الموافَق عليها، وتدقيق إرجاع العهدة | بالصلاحية (بلا وحدة) | `GET /api/v1/tools/custody/{id}/photo`<br>`GET /api/v1/tools/store`<br>`POST /api/v1/old/tool-custody/{id}/verify`<br>`POST /api/v1/tools/custody/{id}/verify`<br>`POST /api/v1/tools/requests/{id}/dispense`<br>`POST /api/v1/tools/store/{tool}/receive` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| عدتي | `/me/tools` | `tools.my` | `web/src/pages/MyTools.tsx` |
| العُدد | `/admin/tools` | `tools.kits` | `web/src/admin/Tools.tsx` |
| مخزن الأدوات | `/admin/tool-store` | `tools.store` | `web/src/admin/ToolStore.tsx` |

## training
- **المجلد:** `server/internal/apps/training/` — القواعد بـ`README.md`
- **الجداول:** `training_needs` · `employee_skills`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `training.manage` | وحدة التدريب: الماتشينغ — يشوف منو يحتاج تدريب وعلى شنو، يبدي التدريب ويكتب التقرير ويقيّم الموظف | بالصلاحية (بلا وحدة) | `GET /api/v1/training/needs`<br>`GET /api/v1/training/skills/{account}`<br>`GET /api/v1/training/staff`<br>`POST /api/v1/training/needs`<br>`POST /api/v1/training/needs/{id}/dismiss`<br>`POST /api/v1/training/needs/{id}/report`<br>`POST /api/v1/training/needs/{id}/start`<br>`PUT /api/v1/training/skills/{account}/{skill}` |
| `training.mine` | يشوف تدريباته هو (الموضوع والموعد والتقرير) | سجلاته هو | `GET /api/v1/me/skills`<br>`GET /api/v1/me/training` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| تدريبي | `/me/training` | `training.mine` | `web/src/admin/Training.tsx` |
| الماتشينغ (التدريب) | `/admin/training` | `training.manage` | `web/src/admin/Training.tsx` |

## whatsapp
- **المجلد:** `server/internal/apps/whatsapp/` — القواعد بـ`README.md`
- **الجداول:** `wa_conversations` · `wa_messages`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `whatsapp.chats` | يشوف محادثات واتساب الشركة ويستلمها ويرد على الزبون ويسكّرها | بالصلاحية (بلا وحدة) | `GET /api/v1/whatsapp/conversations`<br>`GET /api/v1/whatsapp/conversations/{id}`<br>`POST /api/v1/whatsapp/conversations/{id}/close`<br>`POST /api/v1/whatsapp/conversations/{id}/release`<br>`POST /api/v1/whatsapp/conversations/{id}/send`<br>`POST /api/v1/whatsapp/conversations/{id}/takeover` |
| `whatsapp.webhook` | استلام رسائل الواتساب من Meta (عام: Meta تنادي بلا دخول — التوقيع X-Hub-Signature-256 يتفحص بالمعالج، وبلا سر = مرفوض) | عام (بلا دخول) | `GET /api/v1/whatsapp/webhook`<br>`POST /api/v1/whatsapp/webhook` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| محادثات الواتساب | `/admin/whatsapp` | `whatsapp.chats` | `web/src/admin/WhatsApp.tsx` |

## workflow
- **المجلد:** `server/internal/apps/workflow/` — القواعد بـ`README.md`
- **الجداول:** `workflow_requests` · `workflow_steps` · `workflow_limits` · `workflow_definitions`

| الفعل | شنو | منو | المسارات |
|---|---|---|---|
| `workflow.decide` | يقرر على الطلبات اللي بانتظار كرسيه: يوافق، يرفض، أو يرفع للأعلى | سجلاته هو | `GET /api/v1/me/approvals/tasks`<br>`GET /api/v1/old/leaves/inbox`<br>`GET /api/v1/old/leaves/pending-count`<br>`POST /api/v1/me/approvals/tasks/{id}/decide`<br>`PUT /api/v1/old/leaves/{id}/decide` |
| `workflow.manage_limits` | يدير حدود القرار (DOA): منو يقرر لحد شكد بكل مسار | منحة الشركة كلها | `GET /api/v1/workflow/flows`<br>`GET /api/v1/workflow/limits`<br>`POST /api/v1/workflow/limits`<br>`POST /api/v1/workflow/limits/{id}/stop` |
| `workflow.manage_paths` | يرسم مسارات الموافقة: خطوات بكراسي، مسودة ← منشور | منحة الشركة كلها | `GET /api/v1/workflow/paths`<br>`GET /api/v1/workflow/paths/options`<br>`POST /api/v1/workflow/paths`<br>`POST /api/v1/workflow/paths/{id}/discard`<br>`POST /api/v1/workflow/paths/{id}/publish`<br>`PUT /api/v1/workflow/paths/{id}` |
| `workflow.monitor` | يتابع طلبات الموافقة بوحداته (قراءة بس) | بالصلاحية، بنطاق الوحدة | `GET /api/v1/workflow/requests` |
| `workflow.my_requests` | يشوف طلبات الموافقة اللي فتحها هو ويسحبها | سجلاته هو | `GET /api/v1/me/approvals/requests`<br>`POST /api/v1/me/approvals/requests/{id}/remind`<br>`POST /api/v1/me/approvals/requests/{id}/withdraw` |

| الصفحة | المسار | الفعل | الملف |
|---|---|---|---|
| موافقاتي | `/me/approvals` | `workflow.my_requests` | `web/src/pages/Approvals.tsx` |
| حدود القرار | `/admin/approvals` | `workflow.manage_limits` | `web/src/admin/Approvals.tsx` |
| مسارات الموافقة | `/admin/paths` | `workflow.manage_paths` | `web/src/admin/Paths.tsx` |
