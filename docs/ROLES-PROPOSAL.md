# 🛡️ مقترح توزيع الصلاحيات بالنظام الجديد

> **الحالة: 📝 مقترح من لوفي (12-04 بالليل) — ينتظر موافقة دازاي.** ما تغيّر شي بالنظام: هذا ورق بس، ينطبق وقت التحويل من صفحة «الأدوار» و«أدوار المناصب».
> **المبدأ:** الصلاحية تنعطى **بالمنصب** (مو للشخص)، ونطاقها **وحدته** إلا إذا الشغل يحتاج الشركة كلها. صلاحيات القديم **ما تنتقل** (قرارك). المالك ما يحتاج شي — عنده الكل.
> المصدر: كتالوج الأفعال بالكود (119 فعل) — «خريطة النظام» `/admin/system-map` تطلعهن كلهن ويا شرح كل وحدة.

## ٠. تلقائية لكل موظف (ما تنعطى — «سجلاته هو»)
حسابي وملفي ودائرتي، إشعاراتي، موافقاتي، دوامي وحضوري، إجازاتي، مصاريفي، صندوقي الدوّار، راتبي وهدفي، تقييماتي وتقييمي، عدّتي، طلباتي للمواد، حجوزاتي (اللي أنا بكادرها)، مشاريعي.

## ١. الأدوار المقترحة
| الدور | ينعطى للمنصب | الصلاحيات | النطاق |
|---|---|---|---|
| **أساسي لكل موظف** | كل المناصب | `services.view` · `stock.catalog` · `geo.view` · `quality.report` · `org.view` | وحدته |
| **الليدر** | ليدر | `bookings.field` | وحدته |
| **المنسّق** | منسّق | `bookings.coordinate` · `bookings.manage` · `bookings.view` · `customers.view` · `customers.manage` · `customers.request_merge` · `quotations.create` | الشركة |
| **المبيعات** | موظف المبيعات | `bookings.manage` · `bookings.view` · `customers.view` · `customers.manage` · `customers.request_vip` · `quotations.create` · `quotations.own` | الشركة |
| **المحاسب** | محاسب | `finance.audit` · `finance.vouchers` · `projects.confirm_payments` · `payroll.totals` | الشركة |
| **رئيس الحسابات** | رئيس/مدير الحسابات | المحاسب + `finance.approve` · `finance.petty` · `finance.revenue` | الشركة |
| **الجودة** | مهندس الجودة | `quality.handle` · `quality.view` · `bookings.view` · `customers.view` | الشركة |
| **رئيس الجودة** | رئيس الجودة | الجودة + `quality.reassign` · `quality.manage_settings` | الشركة |
| **المخازن (إداري الكميات)** | إداري الكميات | `tools.store` · `tools.kits` · `stock.view` · `stock.move` · `stock.products` · `purchasing.handle` | الشركة |
| **المشتريات** | المشتريات | `purchasing.handle` · `purchasing.suppliers_company` · `purchasing.reports` · `stock.view` | الشركة |
| **التقنيين** | مهندس/تقني | `bookings.technicians` · `purchasing.suppliers_tech` | الشركة |
| **المراقب** | المراقب | `finance.monitor` · `purchasing.monitor` · `projects.monitor` · `evaluation.monitor` · `quality.view` · `bookings.view` | الشركة |
| **مهندس المشاريع** | مهندس مشاريع | `projects.own` · `quotations.create` · `quotations.own` | الشركة |
| **كادر المشاريع** | مدير العمليات أو منسّق المشاريع | `projects.crew` | الشركة |
| **المسؤول المباشر** | رئيس قسم / مدير وحدة / ليدر فريق | `attendance.view` · `leaves.view` · `leaves.request_for` · `evaluation.team` · `profile.view` · `workflow.decide` · `workflow.monitor` | **وحدته** |
| **مدير الإدارة ونائبه** | مدير إدارة / نائب | المسؤول المباشر + `attendance.manage_schedules` · `evaluation.confirm` · `evaluation.view` · `org.view_history` · `org.assign_position` | **إدارته** |
| **مدير العمليات** | مدير إدارة العمليات | مدير الإدارة + `bookings.reopen` · `bookings.settings` · `projects.all` · `quotations.all` · `customers.undo_merge` | الشركة |
| **الإدارة (مدير الإدارة العامة)** | مدير عام | `finance.revenue` · `evaluation.view` (الكل) · `purchasing.reports` · `projects.all` | الشركة |
| **ساعات البيت** | — | `remotehours.track` | **منحة مباشرة لشخص بس** (قاعدة الدوام) |

## ٢. للمالك ومدير النظام بس (ما تنحط بدور)
- **المالك بس (OwnerOnly — النظام يرفضها بأي دور):** الصلاحيات نفسها (`authz.*`)، الرواتب (`payroll.manage`)، فحص الأرقام (`finance.checks`)، ساعات البيت (`remotehours.manage`)، بنود التقييم والأوقات القياسية، خريطة النظام.
- **عامة (GlobalOnly — تنعطى بنطاق الشركة بس):** فتح الحسابات وإيقافها وكلمات السر · القوائم المرجعية · العطل وشبكة الشركة · أنواع الإجازات · مسارات الموافقة وحدود القرار · إعدادات الأموال والمشاريع والمشتريات · المناطق. **أقترح:** تبقى عندك، أو لمدير النظام بس.

## ٣. اللي يحتاج قرارك
1. **منو «مدير النظام»** إذا تريد واحد يساعدك بالإعدادات العامة (القسم ٢)؟
2. **المنسّق والمبيعات بنطاق الشركة** (لأن الحجز يجي من كل مكان) — لو تريدهم بوحداتهم؟
3. **مدير العمليات يشوف كل المشاريع والعروض** — موافق؟
