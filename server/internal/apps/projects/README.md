# projects — المشاريع: المراحل، الدرجات، الاستلام من الحجز، الصور والتقارير، العرض والعقد والدفعات

**القواعد:** `docs/rules/PROJECTS.md` (معتمدة 12-03). **المرحلة أ:** ١–٤. **المرحلة ب:** الكادر والمواد (٥) والواكف والمراقبة (٦).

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
| ٥.١ زيارات الكادر بمحرك الحجوزات | `project_visits` (ترحيل 37): صاحب المشروع يطلب (يوم، ساعة، مدة، مقترحين) ← `projects.crew` (إدارة الكوادر) توافق وتعيّن بـ`bookings.CheckFree` — **نفس فحص الحجوزات** (حجوزاته، إجازاته، القفل لكل شخص ويوم). وبالعكس: `bookings.ExtraBusy = visitBusy` (بـinit) فالحجز وخيارات الكادر يشوفون الزيارة الموافق عليها. الحالات: قيد الانتظار · موافق · مرفوض (بسبب) · تمت التلبية · ملغية (بسبب — تفك الوقت). الموعد ثابت (trigger) |
| ٥.٢ المواد وكلفتها | الصرف من المخزن **برقم المشروع** (`stock_moves.project_id`، `projectCode` بالحركة — النص بلا رقم ينرفض). طلب مواد نوع «للمشروع» (`material_requests.project_id`، ترحيل 38 بالمشتريات) يمشي بدورة المشتريات، و«تم» لمادة كتالوج = استلام وصرف للمشروع. `Materials`: الكلفة = المصروف من المخزن بآخر كلفة استلام قبل الصرف + المشتريات النص الحر، مقابل قيمة العقد (الباقي)، والطلبات المفتوحة |
| ٦.١ الواكف | `StallSweep` (بالفاحص): ماشي (مو بانتظار الزبون) بلا حركة `stall_days` (14، من الصفحة) ← رئيس المشاريع وصاحبه. المفتاح بآخر حركة: نفس الوقفة مرة وحدة، والوقفة الجديدة تنبّه من جديد. أي حركة (`event`) تصفّر العداد |
| ٦.٢ المراقبة بلا نقاط | `projects.monitor` يشوف كل المشاريع (بلا إدارة): ⏰ مهلة (وحدة مفتوحة، صاحبه يتبلّغ؛ بعد موعدها: تحرّك = انلتزمت، ما تحرّك = فاتت ← صاحبه واللي حطها) · 📌 تصعيد (لمدير وحدة `eng` والمالك وصاحبه) · 👁️ متابع. **ماكو نقاط ولا غرامات** |

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `projects.own` (Unscoped) | عضو إدارة المشاريع | `POST /api/v1/projects/{id}/visits` · `POST …/visits/{id}/done\|cancel` · `GET/POST /api/v1/projects` · `GET …/options` · `GET …/inbox` · `POST …/inbox/{booking}/receive` · `POST …/{id}/advance\|back\|hold\|resume\|reject` · `POST …/{id}/viewers` · `POST …/{id}/quotation` · `POST …/{id}/contract` · `POST …/{id}/contract-change` · `POST …/{id}/payments` |
| `projects.all` (Unscoped) | الرئيس والنائب | (كل المشاريع بنفس المسارات) · `PUT /api/v1/projects/{id}/owner` |
| `projects.assigned` (SelfOnly) | أي موظف موجّه إله | `GET /api/v1/me/projects/{id}/materials` · `GET /api/v1/me/projects[/{id}]` · `POST …/{id}/photos` · `POST …/{id}/reports` · `GET …/{id}/photos/{photo}` · `GET …/{id}/contract` |
| `projects.confirm_payments` (Unscoped) | المحاسب | `GET /api/v1/projects/payments` · `POST …/payments/{id}/confirm\|cancel` |
| `projects.crew` (Unscoped) | إدارة الكوادر | `GET /api/v1/projects/visits` · `GET …/visits/{id}/crew-options` · `POST …/visits/{id}/decide` |
| `projects.monitor` (Unscoped) | المراقبة | `GET /api/v1/projects/followup` · `POST …/{id}/deadline\|escalate\|watch` |
| `projects.settings` (GlobalOnly) | الإدارة | `GET/PUT /api/v1/projects/settings` |

## الواجهة
«المشاريع» `/admin/projects` (بطاقات المراحل، الصندوق، المشروع) · «مشاريعي» `/me/projects` · «دفعات المشاريع» `/admin/project-payments` · «كادر المشاريع» `/admin/project-visits` · «متابعة المشاريع» `/admin/project-followup` · وبالحجز زر «تحويل للمشاريع».

## بعدين
التأكيد ينتقل لتطبيق الأموال · بند «حركة المشروع» ويا التقييم (٦.٣).
