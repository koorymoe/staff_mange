# projects — المشاريع: المراحل، الدرجات، الاستلام من الحجز، الصور والتقارير، العرض والعقد والدفعات

**القواعد:** `docs/rules/PROJECTS.md` (معتمدة 12-03). **المرحلة أ** (هاي): ١–٤. **المرحلة ب** (بعدين): الكادر والمواد (٥) والواكف والمراقبة (٦).

| القاعدة | شلون |
|---|---|
| ١.١ ثمان مراحل وحدة وحدة | `projects.stage` 1–8 (اتصال · كشف · عرض سعر · عقد · تجهيز المنتجات · التنفيذ · التسليم والاستلام · مكتمل). `Advance` +1 بس، `Back` −1 **بسبب**. المكتمل نهائي |
| ١.٢ بانتظار الزبون / مرفوض | `status`: `hold` (بسبب — ما يتقدم، و`resume` يرجّعه لنفس المرحلة) · `rejected` (بسبب، نهائي). المحسوم ما ينعاد (trigger) |
| ١.٣ الصور والتقارير | `project_photos` (ويا رقم المرحلة، `files` الأصلية) و`project_reports` (زيارة · كشف · ملاحظة) — صاحبه والموجّه إلهم، سجلات تنضاف بس |
| ١.٤ ماكو حذف + الرقم | trigger يرفض الحذف بكل الجداول. `PRJ-سنة-0001` من `project_counters` |
| ٢.١ ثلاث درجات | `projects.own` يسوي ويدير مشاريعه (صاحبها `owner_id`) · `projects.all` (فوگها) الكل ويوجّه لعضو (`Assign` — لعضو عنده الصلاحية بس) · الموجّه إله (`project_viewers`، `projects.assigned` SelfOnly) يشوف ويرفع صور وتقارير بس |
| ٢.٢ مو إلك = مو موجود | `open()` يحدد الوصول (يدير/يشوف/لا) — اللا = 404 |
| ٣.١ الحجوزات تحوّل، والمشاريع تستلم | `bookings.Transfer(…, "projects", سبب)` ← `holder = 'projects'`، يطلع من **كل قوائم متابعة الحجوزات وفحص وقت الالتزام**، و`bookings.Service.ToProjects = projects.Inbound` (بـmain) يبلّغ أعضاء المشاريع ورئيسهم. `Inbox` الحجوزات المحوّلة غير المستلمة ← `Receive`: مشروع جديد بزبون الحجز أو ربط بمشروع موجود لنفس الزبون. **حجز واحد = مشروع واحد** (`UNIQUE` + الحجز المربوط ثابت) |
| ٤.١ عرض واحد = قيمة العقد | `quotation_id UNIQUE` (لنفس الزبون، مو منتهي). القيمة = آخر نسخة صادرة من العرض **المقبول** (مصدر واحد)، لحد التوقيع |
| ٤.٢ العقد الموقّع | `SignContract` (العرض مقبول + ملف صورة/PDF) يثبّت `contract_value`. بعدها العرض ثابت والقيمة **ما تتغير إلا بموافقة** (trigger + `ChangeContract` ← مسار `projects.contract_change` مرسوم لمدير وحدة `eng`)، طلب وحد ينتظر |
| ٤.٣ حد 30 يوم | `Sweep` (بالفاحص): العرض المربوط بلا قبول، أو المقبول بلا توقيع، بعد `contract_days` (30، من الصفحة) ← صاحب المشروع ورئيسه، مرة وحدة |
| ٤.٤ الدفعات | صاحب المشروع يسجّل (`pending`، ما تكون بالمستقبل) ← `projects.confirm_payments` يأكد أو يلغي بسبب. **اللي سجّلها ما يأكدها** (الخدمة + `CHECK`). الدفعة ما تتعدل — تتلغى وتنسجل غيرها |
| ٤.٥ ما يكتمل بلا فلوسه | «مكتمل» يحتاج قيمة عقد + دفعة **مؤكدة** وحدة عالأقل، والباقي غير المدفوع **بسبب** (`unpaid_reason`) |

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `projects.own` (Unscoped) | عضو إدارة المشاريع | `GET/POST /api/v1/projects` · `GET …/options` · `GET …/inbox` · `POST …/inbox/{booking}/receive` · `POST …/{id}/advance\|back\|hold\|resume\|reject` · `POST …/{id}/viewers` · `POST …/{id}/quotation` · `POST …/{id}/contract` · `POST …/{id}/contract-change` · `POST …/{id}/payments` |
| `projects.all` (Unscoped) | الرئيس والنائب | (كل المشاريع بنفس المسارات) · `PUT /api/v1/projects/{id}/owner` |
| `projects.assigned` (SelfOnly) | أي موظف موجّه إله | `GET /api/v1/me/projects[/{id}]` · `POST …/{id}/photos` · `POST …/{id}/reports` · `GET …/{id}/photos/{photo}` · `GET …/{id}/contract` |
| `projects.confirm_payments` (Unscoped) | المحاسب | `GET /api/v1/projects/payments` · `POST …/payments/{id}/confirm\|cancel` |
| `projects.settings` (GlobalOnly) | الإدارة | `GET/PUT /api/v1/projects/settings` |

## الواجهة
«المشاريع» `/admin/projects` (بطاقات المراحل، الصندوق، المشروع) · «مشاريعي» `/me/projects` · «دفعات المشاريع» `/admin/project-payments` · وبالحجز زر «تحويل للمشاريع».

## بعدين
المرحلة ب: زيارات الكادر بمحرك الحجوزات (٥.١)، المواد والكلفة (٥.٢)، الواكف والمهلة والتصعيد (٦) · التأكيد ينتقل لتطبيق الأموال.
