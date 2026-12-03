# purchasing — المشتريات: الموردين، طلب المواد، التسعير والموافقة قبل الشراء، و«تم» للمخزن

**القواعد:** `docs/rules/INVENTORY.md` ٣ (معتمدة 12-03، وقرارات البناء ٣.٨–٣.١٥). ثالث التطبيقات (بعد `tools` و`stock`).
**المرحلة أ** (هاي): الموردين، الطلب، الدورة، والمخزن. **المرحلة ب** (بعدين): رقابة الأسعار (٣.٤) والتقرير الشهري وإكسل (٣.٥).

| القاعدة | شلون |
|---|---|
| ٣.١ طلب مواد واحد | `material_requests` + `material_lines`. الحالات: بانتظار التوفير (`new`) ← بانتظار الموافقة (`approval`) ← جاري التوفير (`buying`) ← تم التوفير (`done`)، أو مرفوض/مسحوب بسبب. «تم» **لكل مادة** بعد ما تتوفر فعلاً (الكمية لحد المطلوب، والسعر الفعلي والمورد). الطالب يتبلّغ بكل مادة، وإذا جزء «توفّر X من Y». المحسوم ما ينعاد، والمادة اللي تمّت ما تتغير (trigger) |
| ٣.٦ الرقم | `MR-سنة-0001` من `material_counters` (ما يتصادم وما يوقف بـ9999) |
| ٣.٨ الموافقة قبل الشراء | `Price`: كل مادة بمورد فعال وسعر ← المجموع ← `WF.Open` بمسار `purchasing.request`. **مرسومين** (ترحيل 34): `default` = رئيس وحدة `supply` (سلاسل التوريد) · `over_limit` (المجموع فوگ `approve_limit`، 2,000,000) = هو وبعده رئيس `admin`. الموافقة ← `buying`، الرفض ← يرجع `new` للتسعير (جولة جديدة، والعروض القديمة تبقى). ماكو «تم» قبل `buying` |
| ٣.٩ منو يطلب | أي موظف (`purchasing.my`، لنفسه). للزبون: رقم حجز مو ملغي ولا مسكّر. المادة من الكتالوج (`stock_products`) أو نص حر. **«للشراء» من العُدد** ← `FromTools` (متربط بـ`tools.Service.ToPurchase` بـmain) يفتح طلب احتياج باسم صاحب طلب الأداة، مرة وحدة لكل طلب أداة |
| ٣.١٠ العرضين على المجموع | فوگ `two_quote_limit` (500,000) لازم مورد ثاني بالعروض (`material_quotes`). عرض أرخص من المختار ← **تبرير إجباري** (ينحفظ ويروح للرقابة بالمرحلة ب) |
| ٣.١١ «تم» والمخزن | مادة الكتالوج ← `stock.Post` استلام لموقع (بكلفة الوحدة، والمرجع رقم الطلب). وإذا للزبون: صرف للحجز فوراً. النص الحر ما يدخل المخزن |
| ٣.١٢ المورد الجديد | `pending` وما ينشرى منه ← مسار `purchasing.supplier` **مرسوم للمالك** (كرسي `owner` الجديد بمحرك الموافقات). موافق = `active`، مرفوض = `rejected` بسبب |
| ٣.١٣ نوعين وصلاحيتين | `suppliers.kind`: `company` (`purchasing.suppliers_company`) و`technician` (`purchasing.suppliers_tech`) — كل نوع بمساره وصفحته. «العلاقات» = `supplier_contacts` (سجل ينضاف بس) + آخر شراء وآخر تواصل |
| ٣.١٤ التقييم ويا «تم» | خمس درجات (1–5) — إجباري أول «تم» لكل مورد بالطلب (`UNIQUE`)، والمورد إله معدل |

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `purchasing.my` (SelfOnly) | أي موظف | `GET/POST /api/v1/me/purchasing` · `GET …/{id}` · `POST …/{id}/withdraw` |
| `purchasing.handle` (Unscoped) | المشتريات | `GET /api/v1/purchasing/requests[/{id}]` · `POST …/{id}/price` · `POST …/{id}/reject` · `POST …/{id}/lines/{line}/done` · `GET /api/v1/purchasing/supplier-options` · `GET …/locations` |
| `purchasing.suppliers_company` / `purchasing.suppliers_tech` (Unscoped) | سلاسل التوريد / تطوير الأعمال | `GET/POST /api/v1/purchasing/suppliers/{company\|technician}` · `PUT …/{id}` · `POST …/{id}/active` · `GET/POST …/{id}/contacts` |
| `purchasing.settings` (GlobalOnly) | الإدارة | `GET/PUT /api/v1/purchasing/settings` (الحدّين ونسب الرقابة) |

## الواجهة
«طلباتي للمواد» `/me/purchasing` · «المشتريات» `/admin/purchasing` · «موردين الشركة» `/admin/suppliers` · «موردين التقنيين» `/admin/tech-suppliers`.

## بعدين
المرحلة ب: السعر الستاندرد وتنبيهات الرقابة (٣.٤، ٣.١٥) والتقرير الشهري وإكسل (٣.٥) · سلة الليدر والتكلفة على الحجز ويا الأموال (٣.٧).
