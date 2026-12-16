package model

type Permission struct {
	ID    string `db:"id" json:"id"`
	Name  string `db:"name" json:"name"`
	Label string `db:"label" json:"label"`
}

type SetPermissionsRequest struct {
	PermissionIDs []string `json:"permissionIds"`
}

// DefaultPermissions هي القائمة الثابتة لكل الصلاحيات المتاحة بالنظام
var DefaultPermissions = []Permission{
	// ═══ 👤 «أنا» (دازاي 12-11) ═══ «اني انطي صلاحية دوامي ومن انطي ساعتها يطلعله «أنا» ويشوف دوامي بداخلها».
	// البند يظهر بقائمة «أنا» إذا انمنحت صلاحيته وكانت شاشته مسموحة لدوره (والمالك يرى الكل).
	// «دوامي» و«تقييمي» تتجاوز قرار 11-28 (صارتا بالملف الشخصي): المنح يرجّعهما للقائمة.
	// الافتراضي (MeMenuDefaults) = ما يظهر اليوم بالضبط، فالرفع لا يربّح أحداً ولا يخسّره شيئاً.
	{Name: "me_field_tasks", Label: "أنا: مهام الميدان"},
	{Name: "me_handovers", Label: "أنا: حجوزاتي المسلَّمة"},
	{Name: "me_handover_invoices", Label: "أنا: فواتير حجوزاتي المرحَّلة"},
	{Name: "me_paperwork", Label: "أنا: أوراق حجوزاتي السابقة"},
	{Name: "me_service_invoice", Label: "أنا: فاتورة خدمة"},
	{Name: "me_my_work", Label: "أنا: مهامي وإنجازاتي"},
	{Name: "me_service_report", Label: "أنا: تقرير خدمة"},
	{Name: "me_tool_custody", Label: "أنا: عهدة الأدوات"},
	{Name: "me_my_inventory", Label: "أنا: جرد عهدتي"},
	{Name: "me_attendance", Label: "أنا: دوامي"},
	{Name: "me_leaves", Label: "أنا: الإجازات"},
	{Name: "me_remote_hours", Label: "أنا: ساعات العمل من المنزل"},
	{Name: "me_assigned_projects", Label: "أنا: المشاريع الموجَّهة إليّ"},
	{Name: "me_tech_projects", Label: "أنا: مشاريعي"},
	{Name: "me_expenses", Label: "أنا: مصاريفي"},
	{Name: "me_my_position", Label: "أنا: منصبي"},
	{Name: "me_my_rating", Label: "أنا: تقييمي"},
	{Name: "me_manager_requests", Label: "أنا: طلب إلى المدير"},
	{Name: "me_gps_board", Label: "أنا: لوحة الـGPS الخاصة بي"},
	{Name: "me_car_wash", Label: "أنا: غسل السيارات"},
	{Name: "staff_management", Label: "إدارة الكوادر"},
	{Name: "edit_employee_profile", Label: "تعديل ملف الموظف (الراتب/الدوام/الإجازات)"},
	// (ع): «اريد اعدل دور الموظف او اسمه — هاي اريدها صلاحية». تنمنح
	// فرد-فرد، وما تنضاف لأي دور افتراضي.
	{Name: "edit_employee_identity", Label: "تعديل اسم الموظف ودوره"},
	// (ع): صلاحيات تنطى لأي أحد — تنمنح فرد-فرد، ما تنضاف لأي دور افتراضي.
	{Name: "employee_edit_all", Label: "تعديل كل بيانات الموظف"},
	{Name: "employee_suspend", Label: "إيقاف وتفعيل حساب موظف"},
	{Name: "employee_create", Label: "إضافة موظف جديد"},
	{Name: "work_schedule_manage", Label: "تحديد جدول دوام الموظفين"},
	{Name: "remote_hours_manage", Label: "ساعات العمل من البيت — مسؤول (كل الموظفين + التصفير)"},
	{Name: "booking_reopen", Label: "إرجاع حجز منجز للكادر (لتسجيل إنجاز جزئي)"},
	{Name: "duplicate_review", Label: "تدقيق التكرار (حجوزات وزبائن مشتبه بهم + زر «ليس تكراراً»)"},
	{Name: "remote_hours_self", Label: "ساعات العمل من البيت — يسجّل ساعاته هو (عدّاد + يدوي)"},
	{Name: "kpi_management", Label: "تقييم الأداء (KPI)"},
	{Name: "kpi_criteria_management", Label: "إدارة نقاط الكي بي اي (إضافة/حذف)"},
	{Name: "inventory", Label: "جرد الأدوات"},
	// ═══ متابعة الجرد ═══
	// «خليها صلاحية أني أوزعها عليهم» — إداري الكوادر يشوف ويبلّغ
	// المراقب · أبو الكميات يشوف ويوفّر ويستفسر · والمراقب يتخذ
	// الإجراء. صلاحية **رؤية** وحدة، والإجراءات تنفصل حسب موقع كل
	// واحد بدل ما نخترع ثلاث صلاحيات.
	//
	// ⚠️ ما تنضاف لأي RoleDefaultPermissions — تنمنح بالإيد فرد-فرد،
	// نفس مبدأ «اعزل كل شغلة بصلاحية».
	{Name: "inventory_follow", Label: "متابعة الجرد"},
	// ═══ الموافقة على الإجازات ═══
	//
	// ⚠️ الصلاحيتان چانتا مستعملتين بالخادم (LeaveRoutePermission) بس
	// **مو مسجّلتين بالكتالوگ** — يعني ما تظهران بشاشة الصلاحيات
	// إطلاقاً، وصاحب النظام ما يگدر يمنحهن لأي أحد. الحارس موجود
	// والمفتاح مفقود: بند طلبات الإجازات چان يوصله المراقب **بدوره**
	// لا بصلاحية، وغيره ما يوصله ولو أراد صاحب النظام ينطيه.
	//
	// ⚠️ ومفصولتان بالشفت قصداً: مسؤول الشفت الصباحي ما يوافق على
	// إجازة موظف مسائي — كل واحد يبتّ بشفته هو. ومنو تريده يبتّ
	// بالاثنين، تنطيه الصلاحيتين.
	// ═══ الحجز داخل الشركة ═══
	//
	// ⚠️⚠️ نفس علّة الإجازات بالضبط للمرة الرابعة: `booking_internal`
	// **مستعملة بالخادم** (`booking_handler.go` يفحصها قبل ما يسمح
	// بحجز داخلي) بس **مو مسجّلة بالكتالوگ** — يعني ما تظهر بشاشة
	// الصلاحيات وما تنمنح لأي أحد أبداً. الحارس موجود والمفتاح مفقود.
	{Name: "booking_internal", Label: "حجز داخل الشركة"},
	// ═══ فواتير الخدمات ذات الفني الواحد ═══
	//
	// «الداش كام والجي بي اس ما يرادلهن تيم وليدر، يرادلهن فني واحد
	// فقط… واحنه ما نريده يسوي الفاتورة، الي يسوّي الفاتورة هو مسؤول
	// الخدمة نفسها. اريد صلاحيتين… أنطيها للشخص الي يعجبني».
	//
	// ⚠️ صلاحيتان مو وحدة: مسؤول الجي بي اس ما يفوتر داش كام
	// والعكس — «اعزل كل شغلة بصلاحية».
	// ⚠️ وما تنضاف لأي RoleDefaultPermissions: تنمنح بالإيد فرد-فرد.
	{Name: "invoice_gps", Label: "فواتير وتقارير الجي بي اس"},
	{Name: "invoice_dashcam", Label: "فواتير وتقارير الداش كام"},
	// ⚠️⚠️ الفاتورة اليدوية **تشيل الحارس الوحيد على التسعير** (جدول
	// الكلفة). فتنمنح فرد-فرد لمن يوثق بيه، وما تنضاف لأي دور —
	// ولا حتى للّيدر.
	{Name: "invoice_manual", Label: "فاتورة بكلفة يدوية"},
	// ⚠️ «امكانية التعديل فقط لمالك ومدير النظام حالياً، وخليها
	// صلاحية أيضاً بعدين نقرر المن ننطيها» — فما تنضاف لأي دور.
	{Name: "departments_manage", Label: "إدارة الأقسام ومسؤوليها"},
	{Name: "leave_approve_morning", Label: "الموافقة على إجازات الشفت الصباحي"},
	{Name: "leave_approve_evening", Label: "الموافقة على إجازات الشفت المسائي"},
	// موافقة/رفض طلبات الأدوات انفصلت بصلاحية مستقلة. قبل، كانت مربوطة بالدور
	// الوظيفي فقط (ADMIN/HR_COORDINATOR/MONITOR) بدون أي منفذ صلاحية، فإداري
	// الكميات — وهو صاحب الشغلة أصلاً — ما كان يقدر يوافق حتى لو انمنحت له
	// صلاحية "جرد الأدوات". هسه تنمنح لوحدها لأي موظف.
	{Name: "tool_requests_approve", Label: "موافقة/رفض طلبات الأدوات"},
	// ═══ طلب أداة ═══
	// كان محصور بالليدر بحكم الدور: الفني الي تنكسر عدته بالموقع لازم
	// يدور على ليدره حتى يطلبله أداة. صارت صلاحية تنمنح لأي موظف،
	// والليدر يبقى عنده الحق بحكم كونه ليدر (ما ينكسر شغل أحد).
	{Name: "tool_requests", Label: "طلب أداة من المخزن"},
	// ⚠️ كانت مستعملة بحراس المسارات وما معرّفة هنا أبداً — يعني ما
	// تظهر بشاشة الصلاحيات، فما كان يقدر أحد يمنحها. الموظف الي ما
	// دوره فني ما عنده أي طريق لحساب الكلفة.
	{Name: "execution_cost", Label: "حساب كلفة التنفيذ والفواتير"},
	{Name: "complaints", Label: "الشكاوى"},
	{Name: "sales_booking", Label: "إنشاء حجز جديد"},
	{Name: "manage_customers", Label: "إدارة العملاء"},
	{Name: "view_bookings", Label: "عرض الحجوزات"},
	{Name: "coordinator", Label: "تنسيق الحجوزات"},
	{Name: "manage_services", Label: "الخدمات"},
	{Name: "mission_tracking", Label: "تتبع المهام"},
	{Name: "gps_system", Label: "نظام GPS"},
	{Name: "project_management", Label: "إدارة المشاريع (كاملة)"},
	// صلاحية مبسّطة: يضيف مشروع وتفاصيله فقط — ما يشوف الإحصائيات ولا التقارير
	// ولا استمارة الكشف ولا يقدر يرحّل مراحل. تُمنح لأي موظف (حتى ليدر).
	{Name: "project_create_only", Label: "إضافة مشروع (تطلع «المشاريع ← إضافة مشروع» بالعمل)"},
	// عروض الأسعار: ثلاث درجات متدرجة (يُمنح واحدة منهن للموظف عادةً، مو أكثر
	// من وحدة مع بعض) — "quotation_system" القديمة تبقى تشتغل بمفعول
	// quotation_manage_all لأي موظف كانت ممنوحة له سابقاً، بس ما تظهر هنا
	// كخيار جديد حتى ما تختلط الدرجات على المدير.
	{Name: "quotation_create", Label: "عمل عرض سعر (يطلع «عروض الأسعار» داخل المشاريع)"},
	{Name: "quotation_edit_own", Label: "عروض الأسعار: إضافة وتعديل (عروضي فقط)"},
	{Name: "quotation_manage_all", Label: "عروض الأسعار: إضافة وتعديل واطلاع (كل العروض)"},
	{Name: "finance", Label: "المالية"},
	{Name: "expenses", Label: "المصاريف"},
	// ═══ مفاتيح الحسابات الي جانت مفقودة من الكتالوك ═══
	//
	// «منو يدقّق الحسابات لمّا المحاسب ياخذ إجازة؟» — صاحب العمل يريد
	// مفتاحاً بيده ينطيه لأي موظف يريده، مو دور نائب جديد.
	//
	// 🔴 وليش صلاحية جديدة مو `finance` الموجودة: `finance` داخلة
	// بافتراضي دور المراقب (`RoleDefaultPermissions` جوّه)، فلو بنينا
	// عليها القرار المالي صار **كل** مراقب محاسباً بلا قرار من المالك.
	// فهاي تنمنح بالإيد وبس — وما تنضاف لافتراضي أي دور.
	{Name: "finance_audit", Label: "تدقيق ومطابقة الحسابات (بدل المحاسب)"},
	// (دازاي 11-04) محادثات الواتساب مال الحجوزات والجودة: المالك ينطيها بيده، ولا دور ياخذها تلقائياً.
	{Name: "whatsapp_chats", Label: "محادثات الواتساب (الحجوزات والجودة)"},
	{Name: "bot_reports", Label: "بلاغات الموظفين (بوت التلغرام)"},
	// ربط حجزين تاريخيين منفصلين كإنجاز جزئي لنفس الشغلة (شغلة طوّلت
	// أكثر من يوم واستوردت كصفوف منفصلة) — نفس فلسفة `finance_audit`:
	// المالك ينطيها فرد-فرد، ما تدخل بافتراضي أي دور.
	{Name: "booking_partial_link", Label: "ربط الحجوزات الجزئية (تدقيق الحسابات)"},
	// ⚠️ الأربعة الجايات جانن مستعملات بالقائمة وبالخادم و**غير موجودات
	// هنا** — يعني حارس موجود ومفتاح مفقود: الشاشة مقفولة والمالك ما
	// يكدر يفتحها لأي أحد لأن الاسم ما يطلع بشاشة الصلاحيات أصلاً.
	{Name: "expenses_manage", Label: "إدارة المصاريف (موافقة ورفض)"},
	{Name: "revolving_fund", Label: "الدوار (الصرف والتدقيق)"},
	{Name: "gps_install_costs", Label: "حساب تكاليف الشد"},
	{Name: "audit_issues", Label: "بلاغات أخطاء التدقيق"},
	{Name: "leader_invoices_view", Label: "اطلاع على فواتير الليدر"},
	// فاتورة الشغل داخل الشركة: الليدر **أو** إداري الكوادر يسويها
	// ويقدّر مبلغها. معزولة بحكم الكود على الحجز الداخلي — المعالج
	// يرفض أي حجز نوعه مو INTERNAL.
	{Name: "invoice_internal", Label: "فاتورة شغل داخل الشركة (إنشاء وتقدير المبلغ)"},
	{Name: "procurement", Label: "المشتريات"},
	{Name: "procurement_personal", Label: "طلب احتياجات شخصية"},
	{Name: "procurement_customer", Label: "طلب منتج للزبون"},
	// (المرحلة ٧ — 12-11) المخزن بالرصيد على قواعد v2 (INVENTORY ٢): الرصيد من الحركات بس.
	{Name: "stock_view", Label: "المخزن: رؤية الرصيد بكل المواقع والحركات"},
	{Name: "stock_move", Label: "المخزن: تسجيل الحركات (استلام، صرف، إرجاع، نقل، تسوية)"},
	{Name: "stock_manage", Label: "المخزن: إدارة المواقع والحد الأدنى للمواد"},
	{Name: "monitoring", Label: "مراقبة (متابعة المهام والحجوزات والموظفين)"},
	{Name: "auditing", Label: "تدقيق (التحقق من جودة العمل والتقارير والحسابات)"},
	{Name: "content_technician", Label: "صلاحية التقني (إدارة المحتوى التدريبي والخدمات والمواد)"},
	// الموردون انفصلوا بصلاحية مستقلة — كانوا مربوطين بـcontent_technician
	// الواسعة، فمنح موظف حق إضافة مورد كان يفتحله التدريب والخدمات والمنتجات
	// كلها معاه. هسه صلاحية وحدها تُمنح لوحدها.
	{Name: "suppliers_management", Label: "إدارة الموردين (إضافة وتعديل)"},
	// قرار (ع) 10-06: موردين التقنيين — للتقنيين ومسؤولي الخدمات تلقائياً، وبالصلاحية لغيرهم.
	{Name: "tech_suppliers", Label: "موردو التقنيين (يضيف موردين ويطّلع على من يختارهم المدير له)"},
	{Name: "vehicle_management", Label: "إدارة المركبات"},
	// (دازاي 11-16 — بلاغ #47) تعديل وحذف بيانات السيارة الأساسية: المدير، أو من ينطيه المالك
	// إياها فرد-فرد. ما تنضاف لأي دور افتراضي.
	{Name: "vehicle_admin", Label: "تعديل وحذف السيارة (البيانات الأساسية والعداد)"},
	// الطاقة الشمسية: القراءة مفتوحة لأي موظف مسجّل (الفني بالموقع يحتاج
	// يشوف مكوّنات المنظومة ومواصفاتها)، وهذي الصلاحية للي يعدّل الكتالوك
	// والمخزن ويجهّز منظومة لزبون — لأن التجهيز يخصم من المخزن فعلياً.
	{Name: "solar_system", Label: "الطاقة الشمسية (المنظومات والمخزن والتجهيز)"},
	{Name: "quality_control", Label: "الجودة (متابعة مشاكل التنفيذ والرقابة)"},
	// (ل) 11-12 دازاي: «استفسار» — زبون يتصل يسأل عن الطاقة الشمسية: منو يسجّله، ومنو يتواصل وياه
	// (التقنيين)، وابو الجودة يتأكد إن التقني فعلاً اتصل وقدّم عرض مناسب.
	{Name: "solar_prices", Label: "استفسارات الطاقة الشمسية: الأسعار واستهلاك الأجهزة"},
	{Name: "solar_inquiry", Label: "استفسارات الطاقة الشمسية: تسجيل استفسار زبون"},
	{Name: "solar_inquiry_tech", Label: "استفسارات الطاقة الشمسية: التقني الذي يتواصل مع الزبون"},
	{Name: "leader_basket", Label: "سلة الليدر (فاتورة الليدر / المواد والمنظومات المختارة)"},
	{Name: "crew_management", Label: "متابعة تنسيق الحجوزات (حجوزات موجّهة قبل التثبيت)"},
	// unit_technicians: صلاحية ظهور "وحدة التقنيين" كاملة بالقائمة الجانبية —
	// منفصلة عمداً عن content_technician (الأخيرة مستخدمة بأماكن ثانية أوسع:
	// مواد التدريب، الموردين، المنتجات) حتى منح صلاحية واحدة ما يفتح كل شي.
	// ما تُمنح لأي دور افتراضياً — المدير حصراً يشوفها إلا إذا مُنحت يدوياً.
	{Name: "privacy_policy_manage", Label: "إضافة وتعديل سياسات الخصوصية"},
	{Name: "unit_technicians", Label: "وحدة التقنيين (ظهور الوحدة كاملة بالقائمة)"},
	// صلاحية ظهور لكل وحدة إدارية بالقائمة الجانبية. منح صلاحية الوحدة يخلي
	// الموظف يشوفها ويشوف بياناتها، وتبقى صلاحيات الصفحات الداخلية شغالة فوقها
	// (يعني الوحدة تنفتح، وشنو يشوف جواها ينحدد بصلاحياته التفصيلية).
	{Name: "unit_service", Label: "وحدة الخدمة"},
	{Name: "unit_design", Label: "وحدة التصميم"},
	// (ل) 11-22 دازاي: «صلاحية من ضمن وحدة التصميم… تكدر تضيف خانة بالفورما وتحدد مكانها وتكتب اسم ومعلومات»
	{Name: "plan_sheet_fields", Label: "فورما المخطط: إضافة خانات"},
	// (دازاي 11-28) يختار الخدمة ويسوّيلها تفاصيل الفاتورة (البنود والأسعار والحد الأدنى) وتنحفظ
	{Name: "directors_ranking", Label: "تصنيف القيادة (المدراء والنواب ومدراء الوحدات)"},
	{Name: "oversight_view", Label: "رقابة وتدقيق — مشاهدة وتقارير (كل شاشات الرقابة والتدقيق، بلا تعديل)"},
	{Name: "company_costs", Label: "الرواتب والتكاليف والأهداف (ساعات الموظف وراتبه وهدفه اليومي)"},
	{Name: "service_prices", Label: "تفاصيل فاتورة الخدمات (البنود والأسعار)"},
	// ═══ شغل المصممة ═══
	//
	// ⚠️⚠️ `design_forms` چانت مستعملة بـnavTree من زمان — يعني
	// الواجهة تفتح البند لمن يملكها — بس **مو مسجّلة بالكتالوگ**،
	// فما تظهر بشاشة الصلاحيات وما انمنحت لأي أحد أبداً. ومسارات
	// الخادم التسعة كلها `requireAdmin`. يعني دور `DESIGNER` موجود
	// بالنظام وشاشاته مبنية، **والمصممة ما تگدر تشتغل ولا شغلة**.
	{Name: "design_forms", Label: "فورمة التصميم"},
	{Name: "design_gallery", Label: "معرض التصاميم"},
	{Name: "unit_pr", Label: "وحدة الإعلام والعلاقات العامة"},
	{Name: "unit_quality", Label: "وحدة الجودة والسلامة المهنية"},
	{Name: "unit_monitoring", Label: "وحدة الرقابة"},
	{Name: "unit_procurement", Label: "وحدة المشتريات والمخازن"},
	{Name: "unit_finance", Label: "وحدة الحسابات"},
	{Name: "unit_hr", Label: "وحدة الكوادر التنفيذية"},
	{Name: "unit_projects", Label: "وحدة إدارة المشاريع"},
	// ═══ تقنية المعلومات ═══
	//
	// شغل الـIT موجود بالشركة فعلاً (حاسبات ومخدّمات وشبكة داخلية)،
	// وما كان له دور ولا صلاحيات — فالي يشتغل بيه ينحط «تقني» وتنمنح
	// له صلاحيات ما تخص شغله.
	//
	// ⚠️ والوحدة منفصلة عن الصلاحيتين بقصد: المالك يكدر يفتح الوحدة
	// لموظف بلا ما ينطيه الجرد، أو ينطيه الجرد بلا ما تبين الوحدة.
	{Name: "unit_it", Label: "وحدة تقنية المعلومات"},
	{Name: "media", Label: "الإعلام والعلاقات العامة"},
	{Name: "it_assets", Label: "جرد أجهزة تقنية المعلومات"},
	{Name: "it_stats", Label: "إحصائيات تقنية المعلومات"},

	// ═══ صلاحيات المراقب المفصّلة (دازاي 10-25) ═══
	// «اريد انطي لموظف ثاني صلاحية وحده فقط من صلاحيات المراقب». «monitoring»
	// تبقى = الحزمة كاملة؛ وكل وحدة من هذي تفتح شاشتها ومساراتها بس.
	{Name: "mon_inbox", Label: "المراقبة: صندوق المراقب وقراراته (الفواتير والحجوزات)"},
	{Name: "mon_reports", Label: "المراقبة: تدقيق تقارير الحجوزات والمشاريع"},
	{Name: "mon_justifications", Label: "المراقبة: التبريرات (يطلب ويحكم)"},
	{Name: "mon_attendance", Label: "المراقبة: الحضور والدوام والإنجازات اليومية"},
	{Name: "mon_staff", Label: "المراقبة: ملف الموظف وتقييمه وسجله (ماتركس)"},
	{Name: "mon_matrix", Label: "المراقبة: مهام ماتركس وسلسلة الحجز"},
	{Name: "mon_field", Label: "المراقبة: الميدان والمركبات وتأخير المشاريع والمشتريات"},

	// (دازاي 10-26) موظف انتقل من ليدر لمنصب ثاني وبقت عليه فواتير وتقارير حجوزاته
	// القديمة: يسويها لحجوزاته هو بس، والصلاحية تنشال لحالها من يخلّص كلهن.
	{Name: "paperwork_carryover", Label: "إكمال أوراق حجوزاته القديمة (فواتير وتقارير) — مؤقتة، تُزال تلقائياً عند الإنهاء"},

	// ═══ 🤖 الوكلاء (دازاي 10-25) ═══ — ايريس للمالك والمدير بس، ما تنمنح.
	{Name: "agent_matrix", Label: "الوكلاء: محادثة ماتركس (أدواته بحدود صلاحيات الموظف)"},
	{Name: "agent_quality", Label: "الوكلاء: متابعة ابو الجودة (محادثات الواتساب)"},
	{Name: "agent_booking", Label: "الوكلاء: متابعة ابو الحجوزات (محادثات الواتساب)"},

	// (ك) 11-28 زينا: «معالجة الحالات الحرجة» — خطط للموظف الي عنده مشكلة بالشغل (داخلية، ما يشوفها الموظف)
	{Name: "action_plan", Label: "معالجة الحالات الحرجة (خطط الموظفين)"},

	// ═══ 🧮 المعادلات (دازاي 12-16) ═══
	// «اريد انطي صلاحيه لمدير النظام انو يضيف معادلات يدويا او مع ماتركس او يعتمدهن… المدير ينتضر انو انطي صلاحيه».
	// مفتاحين للمالك (PermissionOwnerOnly): ينمنحن للشخص بإيد المالك بس — ما يدخلن دور ولا منصب، ومدير
	// النظام ما يعبرهن تلقائياً. الكتابة وحدها = مسودة تنتظر الاعتماد؛ الاثنين = تدخل الشغل مباشرة مثل المالك.
	{Name: PermFormulasWrite, Label: "المعادلات: كتابة (يدوياً أو مع ماتركس) — تُحفظ مسودة تنتظر الاعتماد"},
	{Name: PermFormulasApprove, Label: "المعادلات: اعتماد (يعتمد المسودات أو يرفضها، ويشغّل ويطفئ ويؤرشف ويرجّع نسخة)"},
}

// صلاحيتا المعادلات (دازاي 12-16) — مفتاحا مالك، شوف DefaultPermissions.
const (
	PermFormulasWrite   = "formulas_write"
	PermFormulasApprove = "formulas_approve"
)

// MonitorSubPermissions الصلاحيات الي تكوّن حزمة «المراقبة» — صاحب «monitoring»
// عنده كلهن ضمناً.
var MonitorSubPermissions = []string{"mon_inbox", "mon_reports", "mon_justifications", "mon_attendance", "mon_staff", "mon_matrix", "mon_field"}

// MeMenuPermissions صلاحيات بنود «أنا» بترتيب القائمة.
var MeMenuPermissions = []string{
	"me_field_tasks", "me_handovers", "me_handover_invoices", "me_paperwork", "me_service_invoice",
	"me_my_work", "me_service_report", "me_tool_custody", "me_my_inventory", "me_attendance",
	"me_leaves", "me_remote_hours", "me_assigned_projects", "me_tech_projects", "me_expenses",
	"me_my_position", "me_my_rating", "me_manager_requests", "me_gps_board", "me_car_wash",
}

// MeMenuDefaults (دازاي 12-11) بنود «أنا» الممنوحة افتراضياً لموظف بهذا الدور — نفس زرع الترحيل 0600:
// الكل (والشاشة نفسها تبقى مقيدة بدورها)، عدا «دوامي» و«تقييمي» فهما للمدير والمراقب فقط
// (للباقين بالملف الشخصي منذ 11-28). المالك لا يحتاج شيئاً: يرى الكل.
func MeMenuDefaults(role string) []string {
	if role == "OWNER" {
		return nil
	}
	out := make([]string, 0, len(MeMenuPermissions))
	for _, n := range MeMenuPermissions {
		if (n == "me_attendance" || n == "me_my_rating") && role != "ADMIN" && role != "MONITOR" {
			continue
		}
		out = append(out, n)
	}
	return out
}

// RoleDefaultPermissions هي الصلاحيات الافتراضية لكل دور وظيفي
var RoleDefaultPermissions = map[string][]string{
	"ADMIN":             {},
	"SALES":             {"sales_booking", "complaints", "quotation_create"}, // (دازاي 11-15) البياع يعمل عرض سعر
	"HR_COORDINATOR":    {"staff_management", "edit_employee_profile", "coordinator", "manage_customers", "view_bookings", "manage_services", "inventory", "complaints", "mission_tracking", "sales_booking", "invoice_internal"},
	"TECHNICIAN":        {"expenses"},
	"PROJECT_MANAGER":   {"project_management", "expenses", "mission_tracking", "quotation_edit_own"},                                                                                                                                                                                       // (دازاي 11-15) عروضه فقط
	"MONITOR":           {"staff_management", "edit_employee_profile", "kpi_management", "view_bookings", "manage_customers", "manage_services", "mission_tracking", "inventory", "complaints", "finance", "monitoring", "auditing", "quality_control", "gps_system", "vehicle_management"}, // (ع) 10-17: متابعة المركبات للمراقب
	"FINANCE":           {"finance", "view_bookings", "unit_finance"},                                                                                                                                                                                                                       // unit_finance: تقرير ٢ — شاشات التدقيق جوّا الوحدة
	"GPS_ADMIN":         {"gps_system"},
	"QUALITY_ENGINEER":  {"auditing", "complaints", "quality_control", "sales_booking", "kpi_management"},
	"ENGINEER":          {"expenses", "quotation_manage_all", "project_management"},
	"PROCUREMENT_ADMIN": {"procurement", "inventory", "tool_requests_approve"},
	"CAR_WASHER":        {},
	"SERVICE_DEVELOPER": {},
	// ⚠️ بلا `view_bookings`: قراره الصريح إن المصممة **ما تشوف
	// الحجوزات** — شغلها الفورمة والتصاميم والمهام الموجّهة لها.
	"DESIGNER":        {"design_forms", "design_gallery", "unit_design"},
	"SERVICE_MANAGER": {"content_technician", "manage_services"},
	// ⚠️ **بلا فلوس وبلا كوادر وبلا حجوزات**: الـIT يشوف أجهزته
	// وإحصائياته وبس. وأي شي غير هذا ينمنح بالإيد من شاشة الصلاحيات.
	"IT_SUPPORT": {"unit_it", "it_assets", "it_stats"},
	// الإعلام: يشوف المشاريع المحوّلة إلهم بتفاصيلها حتى يصوّرون — وبس.
	"MEDIA":            {"media"},
	"PUBLIC_RELATIONS": {"media", "unit_pr", "vip_manual_add"}, // قرار (ع) 10-08: يضيف شخصيات مهمة
	// تقرير ٢: التقني كان يأخذ صلاحياته من migrate.go بس، وما يقبله الدور الثانوي.
	"TECHNICAL": {"unit_technicians", "content_technician"},
}

// SecondaryRoleForbidden الأدوار الي **ما تنمنح أبداً** كدور ثانوي.
//
// 🔴 المالك ومدير النظام: دورهما يفتح كل شي بالنظام — الفلوس والصلاحيات
// والحذف والأرشفة. ومنحهما «كدور ثاني» يعني ترقية كاملة بلا ما تبين
// بقائمة الموظفين (الدور الأساسي يبقى «فني»). وهذا بالضبط الي يخلي
// تسريب صلاحية صامتاً.
//
// ⚠️ والمنع **بالخادم مو بالواجهة**: قيد بالواجهة وحدها يُتخطّى بطلب
// مباشر على المسار.
var SecondaryRoleForbidden = map[string]bool{
	"OWNER": true,
	"ADMIN": true,
}

// SanitizeSecondaryRoles ينظّف قائمة الأدوار الثانوية الجاية من الواجهة:
// يشيل المجهول والممنوع والمكرَّر والدور الأساسي نفسه.
//
// ⚠️ ويرجّع قائمة فاضية مو nil — العمود `NOT NULL DEFAULT '{}'`.
func SanitizeSecondaryRoles(primary string, in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{primary: true}
	for _, r := range in {
		if r == "" || seen[r] || SecondaryRoleForbidden[r] {
			continue
		}
		// مجهول = ما نعرف صلاحياته، فما نخزنه. وأي دور بالنظام موجود
		// بهالخريطة (حتى لو حزمته فاضية مثل ADMIN).
		if _, known := RoleDefaultPermissions[r]; !known {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}
