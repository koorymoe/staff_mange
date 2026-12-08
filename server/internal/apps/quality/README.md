# quality — الشكاوى (ومتابعة الجودة بعدين ويا الحجوزات)

**القواعد:** `docs/rules/CUSTOMERS.md` ٥–٦ (معتمدة من دازاي 12-03).

| القاعدة | شلون |
|---|---|
| ٥.١ أي موظف يسجل، الزبون إجباري والحجز اختياري، والمعالجة للجودة | `quality.report` (سجلاته هو): يسجل ويتابع اللي سجّلها (بلا الموظف المسبّب). الزبون يتفحص بـ`customers.Check` (يرفض المدموج والموقوف)، والنوع من قائمة `complaint_types` (settings) |
| ٥.٢ أربع حالات | جديدة ← قيد المعالجة (أول اتصال) ← تمت المعالجة ← مغلقة (الزبون راضي)؛ «الزبون مو راضي» يرجّعها؛ «سدّها — ما يرد» من أي حالة مفتوحة. كل خطوة بملاحظة إجبارية، وسجلها `complaint_events` يُضاف بس |
| ٥.٣ التكليف التلقائي | لأقل واحد شكاوى مفتوحة من الماسكين كرسي بـ**وحدة الجودة** (من الإعدادات) اليوم. بلا وحدة/أحد = بلا مكلّف والمالك يتبلّغ، و`Sweep` يوزّع هاليتيمة على الأقل حملاً أول ما يصير أكو أحد (حدث «assigned» من النظام + تبليغ المكلّف). **المكلّف بس يعالج**؛ `quality.reassign` (رئيس الجودة) يبدّل بسبب — لنفسه هم |
| ٥.٤ / ٤.٢ التبليغ | المكلّف ورئيس الجودة (أعلى كرسي بالوحدة)؛ الـVIP فوري ومهم للمالك هم |
| ٥.٥ الموظف المسبّب = دليل بس | `employee_id` + `employee_confirmed` (التأكيد يحتاج موظف) — **ما يخصم شي**؛ تطبيق التقييم يقرا المؤكّد بقواعده |
| ٥.٦ صاحب الشكوى المفتوحة يطلع أول | `OpenCustomers` ← `customers.Service.Open`: البحث يرتّبهم أول ويرجّع العدد (شارة) |
| ٦ المهل من الصفحة | `quality_settings` (اتصال 2 ساعة، حل 3 أيام، VIP 24 ساعة، متابعة 24 ساعة). المتأخر يبين بالقائمة (`?overdue=1`)، و`Sweep` (كل 10 دقايق من main) يبلّغ المكلّف والرئيس **مرة وحدة** لكل مهلة |
| ٣.٢ الدمج | شكاوى المكررات المدموجة تطلع للأصلي (`?customer=` يقرا بـ`customers.Family`) |

القاعدة: ماكو حذف، المغلقة ما تتغير (المكلّف بيها ينگله «الشكوى مغلقة» 400، والغريب 404)، تفاصيل الشكوى (الزبون، الوصف، المهل) ما تتعدل.

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `quality.report` | سجلاته (أي موظف) | `POST/GET /api/v1/me/complaints` · `GET /api/v1/me/complaints/customers?q=` (كود واسم وآخر 4 أرقام بس) |
| `quality.view` | بلا وحدة | `GET /api/v1/complaints?status=open&vip=1&overdue=1&mine=1&customer=&q=` · `GET …/{id}` |
| `quality.handle` | بلا وحدة (والمكلّف بس) | `POST /api/v1/complaints/{id}/act` `{step: contact|note|handled|reopen|close|no_answer, note}` · `POST …/{id}/employee` · `GET /api/v1/quality/staff` |
| `quality.reassign` | رئيس الجودة | `POST /api/v1/complaints/{id}/assign` |
| `quality.manage_settings` | رئيس الجودة | `GET/PUT /api/v1/quality/settings` · `GET /api/v1/quality/units` |

## الواجهة
«الشكاوى اللي سجلتها» `/me/complaints` (أي موظف) · «الشكاوى» `/admin/complaints` (القائمة والفلاتر، فتح الشكوى وخطواتها، التبديل، الإعدادات) · شارة «N مفتوحة» بالزبائن.

## المرحلة ب (قواعد الزبائن ٩ — 12-04، ت٥١–ت٥٣)
| القاعدة | شلون |
|---|---|
| متابعة ما بعد الحجز | `quality_followups` وحدة لكل حجز منجز **من يوم التشغيل** (`followup_since`)، بلا اللي بالمشاريع. `Sweep` يخلقها ويكلّف الأقل حملاً (شكاوى + متابعات)، والمتأخر عن `followup_hours` ينبلغ مرة. النتيجة للمكلّف (أو أي واحد من الجودة إذا بلا مكلّف): `ok` · `problem` (شكوى بنفس المعاملة على نفس المتصل، `booking_ref` = رقم الحجز) · `no_answer` (٣ وتتسكّر). المحسومة ما تتغير (trigger) |
| بند التقييم `customer_call` | `evaluation/calc.go`: أول اتصال ≤ 24 ساعة من الإنجاز ÷ المتابعات (الفريق كله) |
| الصيانة الوقائية | `Preventive`: آخر شغل ٦ أشهر–٣ سنين أو شكوتين بسنة، بلا حجز مفتوح، بالعائلة المدموجة. القرار (`quality_preventive_decisions`، يُضاف بس) يخفي ١٨٠/١٨٠/٧/٣٠ يوم |
| حجز الشكوى | `complaints.fix_booking_id`: حجز نفس الزبون ومو ملغي ← «قيد المعالجة» |

| الفعل | المسار |
|---|---|
| `quality.view` | `GET /api/v1/quality/followups?status=pending|done&mine=1` · `GET /api/v1/quality/preventive` |
| `quality.handle` | `POST /api/v1/quality/followups/{id}/act` `{result: ok|problem|no_answer, note, categoryId}` · `POST /api/v1/quality/preventive/{customer}/decide` · `POST /api/v1/complaints/{id}/booking` |
| `quality.reassign` | `POST /api/v1/quality/followups/{id}/assign` · `GET /api/v1/quality/assignees` (نفس قائمة الموظفين للي عنده التبديل بلا المعالجة) |

الواجهة: «متابعة الزبائن» `/admin/followups` (بانتظار الاتصال، المحسومة، الصيانة الوقائية) · «🔧 ربط حجز معالجة» بالشكوى.

## بعدين
الرجعات (٣٠ يوم) انبنت بالحجوزات (٢.٨).
