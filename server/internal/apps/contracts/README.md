# contracts — عقود الصيانة الدورية

**القواعد:** `docs/rules/MAINTENANCE.md` (مسودة بالنيابة 12-04، ت٥٤ — على سلوك القديم).

| القاعدة | شلون |
|---|---|
| ١.١ نفس فحوص الحجز | `check`: `customers.Check`، `settings.Check(booking_kinds)`، `services.QuoteAt` لكل خدمة (البند والكمية والسعر الساري)، تفاصيل الأجهزة، `geo.CheckAddress` |
| ٢.١ قبل الموعد بأسبوع، مرة وحدة | `Sweep` (كل 10 دقايق من main): بمعاملة وحدة `FOR UPDATE SKIP LOCKED` ← `contract_visits (contract_id, due_date)` فريدة ← يقدّم `next_visit`. بعدها كل زيارة `pending` ← `bookings.CreateFromContract` (المصدر `contract`، المرجع رقم العقد) |
| ٢.٣ ما انفتح | غلط بيانات (`UserError`/`NotFound`) ← `failed` + السبب + تبليغ مهم لحاملي `contracts.manage` واللي سوّا العقد. غلط نظام ← تبقى `pending` وتنعاد |
| ٣ الإيقاف | `Stop` بسبب، `Resume` بموعد من اليوم. trigger: ماكو حذف، والرقم والزبون ما يتغيرون، والزيارة المحسومة ما تتغير |

## الأفعال
| الفعل | المسار |
|---|---|
| `contracts.view` | `GET /api/v1/contracts?q=&stopped=1` · `GET /api/v1/contracts/{id}` (ويا الزيارات) |
| `contracts.manage` | `POST /api/v1/contracts` · `PUT /api/v1/contracts/{id}` · `POST …/{id}/stop` `{reason}` · `POST …/{id}/resume` `{nextVisit}` · `GET /api/v1/contracts-options` (أنواع الحجز والخدمات) · `GET /api/v1/contracts-customers?q=` |

خيارات الشاشة من مسارات العقود نفسها — حتى اللي يسجّل عقد ما يحتاج صلاحية الخدمات أو الزبائن (ولا يطلب راوت مرفوض).
