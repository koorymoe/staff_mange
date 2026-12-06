# 🚚 خطة نقل البيانات من النظام القديم (avg) للجديد (v2)

> **الحالة: 📝 مسودة من لوفي (12-04 بالليل) — جرد بس، ما انقل شي.** القرارات بالقسم ٤ تنتظر دازاي.
> المصدر: جداول القديم (`avg:backend-go/internal/database/schema_*.go` — **362 جدول**) مقابل جداول الجديد («خريطة النظام» `/admin/system-map`).
> **قرارات ثابتة:** صلاحيات القديم ما تنتقل (كل شي ينعطى من جديد بالمنصب — `ROLES-PROPOSAL.md`) · «مخرجات القديم مو شرط صحيحة» — الأرقام تنحسب من جديد بقواعد v2، والفرق متوقع · فترة تجربة: النظامين سوة ونطابق الأرقام قبل ما نطفي القديم.

## ١. ينتقل (بيانات حقيقية ← جدول بالجديد)
| القديم | الجديد | ملاحظة |
|---|---|---|
| `Employee` (+ `EmployeePhoto`، `EmployeeSkill`) | `accounts` + `profiles` + `skills` | الاسم والهاتف واليوزر. **كلمات السر ما تنتقل** — كل واحد يعيّن من جديد. الراتب ← `payroll_salaries` (المالك يأكده) |
| `OrgUnit`، `OrgDivision`، `Department`، `OrgAssignment` | `org_units` + `org_positions` + `org_position_assignments` | الهيكل الجديد (`STRUCTURE.md`) يتبنى من جديد، والتعيين ينتقل بالمنصب المقابل |
| `Customer`، `VipCustomer`، `CustomerGpsInfo` | `customers` (+ VIP) | الهاتف يتوحد (`07xxxxxxxxx`)، والمكرر يتعلّم بـ«طلب دمج» مو يندمج تلقائي |
| `Service`، `StandardPrice`، `NetworkPriceItem`، `SystemPriceCatalog` | `services` + `service_items` + `service_prices` | السعر الحالي يصير أول سعر بتاريخ النقل |
| `Booking`، `BookingService`، `BookingAssignment`، `BookingVisit`، `BookingStageProof`، `WorkPhoto` | `bookings` + `booking_lines` + `booking_crew` + `booking_stages` + `booking_photos` | الحجوزات المفتوحة كاملة؛ **المسكّرة القديمة تنتقل كتاريخ** (للمتابعة والرجعات) بلا إعادة حساب |
| `Quotation`، `QuotationVersion`، `QuotationItem`، `QuotationTerm` | `quotations` + `quotation_versions` | |
| `Project`، `ProjectPayment`، `ProjectStageLog`، `ProjectContractValue` | `projects` + `project_payments` + `project_events` | المرحلة تتطابق ويا المراحل الثمانية |
| `LeaderInvoice`، `InvoiceAudit`، `CreditSale`، `CreditPayment` | `booking_audits` + `credits` + `credit_payments` | الآجل المفتوح بباقيه؛ المعتمد القديم كتاريخ |
| `Expense`، `ExpensePurchase` | `expenses` | الإيصالات (الملفات) تنتقل لـ`files` |
| `RevolvingFund`، `RevolvingFundTxn` | `petty_boxes` + `petty_moves` | الرصيد الحالي كأول تعبئة |
| `PaymentVoucher` | `vouchers` | الترقيم يكمّل من آخر رقم |
| `Supplier`، `SupplierContact`، `SupplierRating`، `TechSupplier` | `suppliers` (+ التواصل والتقييم) | |
| `ProcurementRequest`، `ProcurementItem`، `ProcurementQuote`، `ProductRequest` | `material_requests` + `material_lines` + العروض | المفتوح بس |
| `Product`، `Material`، `StockIntake` | `stock_products` + `stock_moves` | الرصيد الحالي كحركة «افتتاح» |
| `PersonalTool`، `PersonalToolTemplateItem`، `ToolRequest`، `InventoryCheck`، `TeamInventoryCheck` | `tool_items` + `tool_standard` + `tool_personal` + `tool_requests` + `tool_checks` | |
| `LeaveRequest`، `LateExcuse` | `leave_requests` + `eval_late_excuses` | أرصدة الإجازات كـ«افتتاح» بالسنة |
| `Attendance`، `AttendanceAuto`، `EmployeePresence` | `attendance_checkins` + `attendance_schedules` | آخر 3 أشهر (للتقييم والتقارير)؛ الأقدم أرشيف |
| `RemoteHoursPlan`، `RemoteTimer`، `RemoteWorkEntry` | `remote_plans` + `remote_sessions` | |
| `Complaint`، `ComplaintEvent`، `QualityFollowUp` | `complaints` (+ أحداثها) | |
| `CrewRating`، `StaffRating`، `ExtraTask`، `DailyWorkReport`، `ServiceStandardTime` | `eval_ratings` + `eval_tasks` + `eval_reports` + `eval_standard_times` | آخر شهر — التقييم ينحسب من جديد بقواعد v2 |
| `CostEmployee`، `CostExpense`، `DowntimePeriod`، `MoneySplitConfig` | `payroll_profiles` + `payroll_fixed_costs` + `payroll_downtime` + `payroll_config` | المالك يراجعها بصفحة التكاليف |
| `Notification` | — | ما تنتقل (تبدي فاضية) |

## ٢. ما ينتقل (وليش)
| المجموعة | الجداول (أمثلة) | ليش |
|---|---|---|
| الصلاحيات القديمة | `Permission`، `EmployeePermission`، `OrgPermissionGrant`، `PermissionException`، `OwnerGrant`… | قرارك: كل شي ينعطى من جديد بالمنصب |
| سجلات وتشغيل | `AuditTrail`، `LoginAudit`، `DeleteLog`، `AdminEditLog`، `BackupRun`، `IdempotencyKey`، `SchemaMigration`، `SeedOnce`، `IntegrityRun`، `SecurityEvent`، `StealthLog` | تبقى بقاعدة القديم كأرشيف للقراءة |
| الذكاء والوكلاء (ماتركس، السكرتير…) | `Ai*`، `Matrix*`، `Agent*`، `Secretary*`، `Assistant*`، `Voice*`، `IraqiPhrase`… (~60) | مرحلة الذكاء بـv2 تنبني من جديد على نفس الـAPI (`PLAN.md` ج) — المعرفة المفيدة (`MatrixLesson`، `AssistantKnowledge`) تنقرا وتنكتب يدوياً |
| التقييم القديم | `MatrixScore`، `KpiEvaluation`، `ScoreWeightConfig`، `DisciplinePoints`، `OrgEvaluation`… | التقييم الجديد ينحسب من الصفر بقواعده (المخرجات القديمة «غلط» — قرارك) |
| مختبر المحاكاة والتدريب الآلي | `Sim*` (~15) | يرجع ويا «المحاكي» (`PLAN.md` ز٣) لو قررت |

## ٣. بالقديم وماله تطبيق بالجديد بعد ⚠️ (يحتاج قرارك)
| الشغل | جداول القديم | المقترح |
|---|---|---|
| **السيارات (الأسطول)** | `Vehicle`، `VehicleBooking`، `VehicleLog`، `VehicleMission*`، `VehicleWash*`، `VehicleIncident*`، `VehiclePart`، `FuelCard`… (~20) | ✅ **المرحلة أ انبنت (12-04، ت٣٤)**: السيارات والورق والمشاوير والوقود والصيانة والتقييم اليومي، وبند التقييم صار يقرا منها. ⏸️ ب: الحجز، الأعطال، القطع، الغسل، البطاقات — `rules/FLEET.md` |
| **اشتراكات الـGPS والتجديد** | `GpsCustomer`، `GpsRenewalRequest`، `GpsRenewalFollowUp`، `GpsSubscriptionPrice`، `GpsDeviceRequest`، `GpsMaintenanceRequest`، `SimCard` | ✅ **المرحلة أ انبنت (12-04، ت٣٣)**: البيع والشرائح والتجديد بسعر بتاريخ ومتابعة المنتهي والصيانة. ⏸️ ربط التجديد بالإيراد (قرارك) والمستمسكات — `rules/GPS.md` |
| **الطاقة الشمسية** | `Solar*` (6) | ✅ **المرحلة أ انبنت 12-04 (ت٥٧)**: تطبيق `solar` — الاستفسار والتقدير والتقني والجودة (`SolarInquiry`، `SolarIntakeConfig`). ⏸️ ب: `SolarSystem`/`SolarComponent` (المنظومات بأسعار المخزن)، `SolarInstallation` — `rules/SOLAR.md` |
| **عقود الصيانة** | `MaintenanceContract`، `MaintenanceDecision`، `ContractReminder`، `DeviceMaintenanceTicket` | ✅ **انبنت 12-04 (ت٥٤)**: تطبيق `contracts` (العقد يفتح حجز الزيارة قبل أسبوع) — `rules/MAINTENANCE.md`. و`MaintenanceDecision` (الصيانة الوقائية) انبنت بالجودة (ت٥٢). ✅ `ContractReminder` ← تطبيق `employment` (عقود **الموظفين**، 12-04، ت٧١). ⏸️ ✅ `DeviceMaintenanceTicket` ← تطبيق `repairs` (صيانة الأجهزة، 12-04، ت٧٢) |
| **التدريب** | `Training*` (~15)، `EmployeeTrainingAssignment` | ✅ **الماتشينغ انبنى 12-04 (ت٦١)**: تطبيق `training` (`TrainingMatch` — الإلزامي من تقييم الليدر، الاقتراح، التقرير والتقييم). ✅ **ب (ت٦٦)**: مهارات الموظف (`EmployeeSkill`) ونقص المهارة. ⏸️ المنهج (`TrainingCurriculum`)، المواد (`TrainingMaterial`) — `rules/TRAINING.md` |
| **أصول الـIT** | `ItAsset`، `ItAssetLog` | ✅ **انبنى 12-04 (ت٦٤)**: تطبيق `itassets` — الجرد والسجل والتنبيهات، و«أجهزتي» للموظف — `rules/IT-ASSETS.md` |
| **التصميم** | `Design*` (7) | ✅ **انبنى 12-04 (ت٥٩)**: تطبيق `design` (`DesignSet`/`DesignSection`/`DesignFile`) — الصيت والتخصصات والتكليف والمراجعة، وبند «الأقسام بموعدها» صار يقرا منه. ⏸️ `DesignTool`/`DesignAsset`/`DesignForm` — `rules/DESIGN-WORK.md` |
| **العلاقات والإعلام** | `MediaBrief`، `Exhibition`، `PromoItem`، `Announcement` | ✅ `Announcement` ← تطبيق `announcements` (12-04، ت٦٥). ✅ `MediaBrief` ← تطبيق `media` (12-04، ت٦٨). ⏸️ `Exhibition`، `PromoItem` — `rules/MEDIA.md` |
| **الخطط والتوجيهات** | `OrgPlan`، `OrgPlanItem`، `ActionPlan`، `OrgDirective*`، ~~`PolicyArticle`~~ ✅ (لائحة العمل ← `regulations`، ت٦٩) · تطوير الوحدة ✅ ← `devplans` (ت٧٠) | بند «الخطة» لمدير العمليات ينتظره — ويا مركز القيادة؟ |
| **الموظف: الرسائل والمستمسكات** | `EmployeeLetter`، `EmployeeLedgerEntry`، `EmployeeIdea`، `EmployeeNegligence`، `ManagerRequest`، `StaffRequest` | ✅ `ManagerRequest` ← تطبيق `requests` (12-04، ت٥٨ — «طلب للمدير»). ✅ `EmployeeIdea` ← تطبيق `ideas` (12-04، ت٦٢ — «عندي فكرة»). ✅ `EmployeeLetter` ← تطبيق `letters` (12-04، ت٦٣ — الكتب الرسمية). ⏸️ الباقي (`EmployeeNegligence`، `StaffRequest` — طلب الكادر للمشاريع يغطيه كادر الزيارات بالمشاريع؟) |
| **تطبيق الزبون والدردشة** | `CustomerAccount`، `CustomerOtp`، `CustomerChatMessage`، `CartItem`، `CustomerFavorite`، `WaConversation`، `WaMessage` | مرحلة «تطبيق الزبون والمكالمات» (`PLAN.md` و، د) |
| **مركز القيادة** | `CmdProject`، `CmdProjectLog` | `PLAN.md` ز٢ — آخر شي |

## ٤. أسئلة لدازاي
1. القسم ٣: الأسطول والـGPS **انبنت مرحلتهن الأولى** (بالنيابة — راجعهن). الباقي (الشمسية، عقود الصيانة، التدريب، أصول الـIT، التصميم، الإعلام، الخطط، رسائل الموظف) — أيها قبل التحويل؟
2. التاريخ: الحجوزات والفلوس المسكّرة — ننقل **كلها** لو **آخر سنة** والباقي يبقى بالقديم للقراءة؟
3. كلمات السر: كل موظف يعيّن من جديد (المقترح — أأمن) لو ننقل الحالية؟

## ٥. شلون ينقل (بعد القرارات)
1. سكربت نقل لكل تطبيق (Go، يقرا القديم ويكتب بخدمات الجديد — **نفس القيود**، فالبيانات الغلط تطلع بقائمة بدل ما تدخل). **← صار بملفات CSV (طلب دازاي 12-06): التصدير بالقديم والاستيراد بإعدادات الجديد — العقد الكامل (كل ملف وكل عمود وكل فحص) بـ`MIGRATION-CSV.md`.**
2. تشغيل تجريبي على نسخة من القاعدة ← تقرير «اللي ما انقبل وليش».
3. فترة تجربة: النظامين سوة، ومطابقة الأرقام يومياً (الإيراد، الآجل، المصاريف، الدوام).
4. يوم التحويل: القديم يصير قراءة بس.
