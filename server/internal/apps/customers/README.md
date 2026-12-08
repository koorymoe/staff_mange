# customers — سجل الزبون: بلا تكرار، البحث، الدمج وفكّه، والـVIP

**القواعد:** `docs/rules/CUSTOMERS.md` (معتمدة من دازاي 12-03). الشكاوى والجودة بتطبيق `quality`.

| القاعدة | شلون |
|---|---|
| ٢.١ الشخص اسمه رباعي، والشركة اسمها + المسؤول | الخدمة + `CHECK` بالقاعدة (٤ كلمات للشخص، والمسؤول إجباري للشركة) |
| ٢.٢ الهاتف يتوحّد وما يتكرر | `NormalizePhone` (+964، 00964، أرقام عربية، مسافات) ← `07XXXXXXXXX`؛ `UNIQUE` بالقاعدة (غير المدموج)؛ الرسالة باسم صاحب الرقم وكوده |
| ٢.٣ كود `CUST-00001` | من sequence بالقاعدة — ما يتصادم وما يتغير (trigger) |
| ٣.١ الدمج طلب + موافقة | `customers.request_merge` ← مسار `customers.merge` (رئيس الوحدة بالسلسلة، أو مسار `default` يرسمه الأدمن) |
| ٣.٢ المدموج ما ينحذف، وسجلاته للأصلي | `merged_into` بس — **السجلات ما تنتقل**: التطبيقات تقرا بـ`customers.Family(ctx, q, id)` (الأصلي + مكرراته)، والسجل الجديد يتفحص بـ`customers.Check` (يرفض المدموج والموقوف). المالك يتبلّغ |
| ٢.٥ «منو عدّل شنو» بالملف نفسه (قبول 12-08) | `GET /api/v1/customers/{id}` يرجّع `history`: أسطر السجل (`audit_log`) بهدف الزبون — الإضافة، كل تعديل بـ[القديم، الجديد] للحقل اللي تغيّر بس، والإيقاف/التشغيل بسببه — ويا منو ووكت (الأحدث أول، لحد 100). الواجهة: «سجل التعديلات» بملف الزبون |
| ٣.٣ الدمج يرجع | `customers.undo_merge` بسبب — لأن ما انتقل شي، الفك يرجّع كلشي بلا ما نلمس جداول غيرنا |
| ٤.١ VIP: العضو يقترح، الرئيس يوافق | `customers.request_vip` ← مسار `customers.vip`؛ `customers.IsVIP` للتطبيقات |

الدمج بطبقة وحدة (ما ينضم لمدموج، والأصلي اللي بيه مكررات ما ينضم لغيره) — trigger.

## الأفعال (كلها `Unscoped`: الزبون للشركة كلها)
| الفعل | المسار |
|---|---|
| `customers.view` | `GET /api/v1/customers?q=&offset=&merged=1` · `GET /api/v1/customers/{id}` |
| `customers.manage` | `POST /api/v1/customers` · `PUT …/{id}` · `POST …/{id}/active` |
| `customers.request_merge` | `POST /api/v1/customers/{id}/merge` `{into, reason}` |
| `customers.undo_merge` | `POST /api/v1/customers/merges/{id}/undo` |
| `customers.request_vip` | `POST /api/v1/customers/{id}/vip` `{add, title, reason}` |

## الواجهة
«الزبائن» `/admin/customers` — بحث، إضافة وتعديل (ويا العنوان)، ملف الزبون (`?open=<id>`): الدمج وفكّه، VIP، الإيقاف.

## بعدين (CUSTOMERS.md)
تطبيق الزبون (دخول بالهاتف + رمز)، الواتساب، وتنبيه الحجوزات المفتوحة — ويا تطبيقاتها.
