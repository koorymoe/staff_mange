package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"staffmange-api/internal/authz"
	"strconv"
	"strings"
	"sync"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

var customerLocks sync.Map

func lockCustomer(id string) func() {
	m, _ := customerLocks.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

type BookingHandler struct {
	service     *service.BookingService
	permissions *repository.PermissionRepository
	// reminders اختياري — يُربط من main للتشغيل اليدوي للكنسة
	reminders *service.BookingReminderService
	// timeline اختياري — بدونه المسار يرجّع 503 بدل ما يطيح
	timeline *service.BookingTimelineService
	// inquiry اختياري — ماتركس ينبّه الي سجّل الحجز لو الزبون مستفسر متكرر.
	inquiry func(customerID, employeeID string)
}

// SetInquiryNotifier يربط تنبيه «زبون مستفسر متكرر» بعد إنشاء الحجز.
func (h *BookingHandler) SetInquiryNotifier(f func(customerID, employeeID string)) { h.inquiry = f }

// SetTimelineService يربط خدمة الخط الزمني بعد البناء.
func (h *BookingHandler) SetTimelineService(t *service.BookingTimelineService) { h.timeline = t }

func NewBookingHandler(s *service.BookingService, p *repository.PermissionRepository) *BookingHandler {
	return &BookingHandler{service: s, permissions: p}
}

// requireAllBookings يرفض من ما يشوف حجوزات الشركة.
//
// ⚠️ تنستعمل للمسارات الي **ماكو إلها نطاق شخصي** (بحث بكل
// الحجوزات، عدّادات المحطات، الخط الزمني، سجل التعديلات) —
// وكلها تنستدعى من شاشات ذات صلاحية عريضة أصلاً، فالترفيض هنا
// ما يكسر أحداً. بعكس القائمة الي تضيق لصاحبها.
func (h *BookingHandler) requireAllBookings(w http.ResponseWriter, r *http.Request) bool {
	if h.canSeeAllBookings(r) {
		return true
	}
	authz.Deny(w, r, authz.Bookings) // (11-04 — المرحلة ٤) 404 + سجل، ما نكشف الوجود
	return false
}

// ═══ منو يشوف حجوزات الشركة كلها؟ ═══
//
// ⚠️⚠️ `GET /api/bookings` چان عليه `requireAuth` **بس** — يعني أي
// موظف مسجّل دخول يقرا كل حجوزات الشركة بأسماء الزبائن وأرقامهم
// وعناوينهم بنداء مباشر، حتى لو القائمة الجانبية ما تعرضله الشاشة.
//
// ⚠️⚠️ **وليش ما نحط حارس بسيط بالمسار**: القائمة تنستدعى من ١٥
// موضع بالواجهة، وثلاثة منهن لناس **ما عندهم `view_bookings`
// إطلاقاً** — الليدر بحساب الكلفة (`execution_cost`)، وأبو الكميات
// بطلبات المواد (`procurement`)، والفني بتقرير العمل (بلا أي
// حارس). حارس بالمسار يفرّغ هالثلاث شاشات لناس شغّالين اليوم.
//
// فالحل **يضيق النطاق لا يترفض**: الي ما عنده صلاحية شاملة يشوف
// **حجوزاته هو** بدل حجوزات الشركة. نفس نمط `ExpenseHandler.canSeeAll`
// الموجود أصلاً بالمشروع — ما ينبنى نمط جديد.
// CanSeeAllBookings نفسها للمعالجات الثانية (تقدّم الحجز وطلعاته).
func (h *BookingHandler) CanSeeAllBookings(r *http.Request) bool { return h.canSeeAllBookings(r) }

func (h *BookingHandler) canSeeAllBookings(r *http.Request) bool {
	// (11-04) القاعدة صارت بمحرك الصلاحيات: authz.SeeAllRules[authz.Bookings]
	// (sales_booking منشالة عمداً — تسجيل مو قراءة؛ التفاصيل هناك).
	if h.permissions == nil {
		return authz.SeeAll(r, nil, authz.Bookings)
	}
	return authz.SeeAll(r, h.permissions, authz.Bookings)
}

// GET /api/bookings/internal?status=COMPLETED — حجوزات الشغل داخل
// الشركة وبس.
//
// ⚠️ ليش مسار مستقل: `GET /api/bookings` يضيّق النطاق لحجوزات الموظف
// نفسه لمن ما عنده صلاحية قراءة شاملة (`canSeeAllBookings` فوگ) —
// وهذا **قيد أمان مقصود**، ما ننطي أسماء زبائن الشركة وأرقامهم
// مقابل صلاحية فاتورة. فالي عنده `invoice_internal` جان يفتح سلّة
// الحجوزات ويلگاها **فاضية**، والصلاحية تبقى شكلية.
//
// والحجز الداخلي ماكو بيه زبون خارجي أصلاً — القسم وصاحب الطلب محلّه
// — فقراءته ما تكشف بيانات أي زبون.
func (h *BookingHandler) ListInternal(w http.ResponseWriter, r *http.Request) {
	// 🔴 «ماريد تطلعله كل الحجوزات داخل الشركة، يطلعله فقط الحجز
	// الي توجّه اله». فالي عنده رؤية شاملة (المالك · المدير ·
	// المحاسب · المراقب · إداري الكوادر) يشوف الكل، وغيرهم — يعني
	// صاحب صلاحية الفاتورة الداخلية — يشوف **حجوزاته هو**.
	//
	// ⚠️ والموظف ينجي من **التوكن** مو من الرابط: بلاها يبدّل الرقم
	// ويشوف حجوزات غيره (نفس سبب `ManagerPaperwork`).
	party := middleware.EmployeeIDFromContext(r)
	if authz.Can(r, nil, authz.InternalBookings) { // (11-04) المحرك
		party = ""
	}
	bookings, err := h.service.ListInternal(r.URL.Query().Get("status"), party, 0)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب حجوزات الشغل داخل الشركة")
		return
	}
	WriteJSON(w, http.StatusOK, bookings)
}

// GET /api/bookings/service-paperwork?kind=GPS|DASHCAM
//
// حجوزات النوع المنجزة — منتقي الربط بشاشة فاتورة الخدمة.
//
// ⚠️ **النوع لازم يطابق الصلاحية**: حارس المسار يقبل
// `invoice_gps` **أو** `invoice_dashcam`، فبلا فحص هنا صاحب فاتورة
// الجي بي اس يبدّل الرابط لـ`kind=DASHCAM` ويشوف زبائن مو من شغله.
// والمالك والمدير يشوفون الاثنين.
func (h *BookingHandler) ServicePaperworkByKind(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != model.ServiceInvoiceGps && kind != model.ServiceInvoiceDashcam {
		WriteError(w, http.StatusBadRequest, "نوع الخدمة لازم يكون جي بي اس أو داش كام")
		return
	}
	if !h.mayInvoiceKind(r, kind) {
		authz.Deny(w, r, authz.ServiceInvoices)
		return
	}
	bookings, err := h.service.ListServicePaperworkByKind(kind)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب حجوزات الخدمة")
		return
	}
	WriteJSON(w, http.StatusOK, bookings)
}

// mayInvoiceKind هل هذا الموظف إله فواتير هذا النوع؟
//
// ⚠️ نفس فحص `CreateServiceInvoice` بالضبط (خريطة النوع←الصلاحية +
// `HasPermission`): لو انكتب منطقان، أول تعديل يوصل واحد وينسى
// الثاني — فيصير الموظف يشوف قائمة نوع ما يگدر يفوتره، أو بالعكس.
//
// ⚠️ وفشل قراءة الصلاحيات **يمنع** ما يسمح: خطأ بالقاعدة ما يصير
// يفتح زبائن نوع ثاني.
func (h *BookingHandler) mayInvoiceKind(r *http.Request, kind string) bool {
	switch middleware.RoleFromContext(r) {
	case "ADMIN", "OWNER":
		return true
	}
	if h.permissions == nil {
		return false
	}
	perm, ok := model.ServiceInvoicePermission[kind]
	if !ok {
		return false
	}
	has, err := h.permissions.HasPermission(middleware.EmployeeIDFromContext(r), perm)
	return err == nil && has
}

// SetReminderService يربط خدمة التذكير بعد البناء.
func (h *BookingHandler) SetReminderService(r *service.BookingReminderService) { h.reminders = r }

// GET /api/bookings/manager-paperwork — حجوزات خدماتي الي ورقها عليّ.
//
// ⚠️ بلا معرّف موظف بالطلب: **الي بالتوكن هو الي ينحسب**. لو أخذناه
// من الرابط، أي موظف يبدّل الرقم ويشوف حجوزات غيره.
func (h *BookingHandler) ManagerPaperwork(w http.ResponseWriter, r *http.Request) {
	bookings, err := h.service.ListManagerPaperwork(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الورق")
		return
	}
	WriteJSON(w, http.StatusOK, bookings)
}

// GET /api/v1/bookings?status=&customerId=&assignedTo=me
//
// الفني يريد مهامه هو — كانت الواجهة تنزّل كل حجوزات الشركة (بكل
// تعييناتها وزبائنها وخدماتها) وتفلترها بالمتصفح حتى تلكه سبع مهام.
// يعني ميغابايتات تمشي بالشبكة كل ما يفتح الصفحة، والتأخير يكبر كل ما
// تتراكم الحجوزات. هسه الفلترة بقاعدة البيانات: JOIN على التعيين
// ويرجع حجوزاته هو بس.
//
// وهو قيد أمان بعد: الفني ما عاد يوصل لبيانات زبائن الشركة كلها من
// مسار عام، حتى لو الواجهة طلبتها.
func (h *BookingHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("assignedTo") == "me" {
		bookings, err := h.service.ListAssignedTo(middleware.EmployeeIDFromContext(r))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب مهامك")
			return
		}
		WriteJSON(w, http.StatusOK, bookings)
		return
	}
	// ⚠️ بلا صلاحية شاملة ← حجوزاته هو، مو ٤٠٣: تقرير العمل وحساب
	// الكلفة وطلبات المواد كلهن ينادون هالمسار لناس ما عندهم
	// `view_bookings`. الترفيض يفرّغ شاشاتهم؛ التضييق يخليهم
	// يشوفون شغلهم هم — وهذا الصح أصلاً.
	if !h.canSeeAllBookings(r) {
		bookings, err := h.service.ListAssignedTo(middleware.EmployeeIDFromContext(r))
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب حجوزاتك")
			return
		}
		WriteJSON(w, http.StatusOK, bookings)
		return
	}
	// ?handover=all — حجوزات التقنيين المرحّلة (المالك والمدير)
	if r.URL.Query().Get("handover") == "all" {
		bookings, err := h.service.ListHandovers()
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب حجوزات التقنيين")
			return
		}
		WriteJSON(w, http.StatusOK, bookings)
		return
	}
	// limit اختياري: الشاشة الي تعرض «آخر كذا حجز» تطلب عددها بس، بدل ما
	// يمشي أرشيف الشركة كله بالشبكة كل مرة تنفتح.
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	bookings, err := h.service.List(r.URL.Query().Get("status"), r.URL.Query().Get("customerId"), r.URL.Query().Get("date"), limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات")
		return
	}
	WriteJSON(w, http.StatusOK, bookings)
}

// POST /api/bookings/{id}/decor — «🪚 أضف شغل ديكور» من حجز الشعبة (ع 10-16).
func (h *BookingHandler) CreateDecor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID   string  `json:"serviceId"`
		Timing      string  `json:"timing"`
		ScheduledAt *string `json:"scheduledAt"`
		Notes       *string `json:"notes"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	b, err := h.service.CreateDecor(r.PathValue("id"), req.ServiceID, req.Timing, req.ScheduledAt, req.Notes)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, b)
}

// GET /api/bookings/{id}/decor — حجوزات الديكور المربوطة.
func (h *BookingHandler) DecorChildren(w http.ResponseWriter, r *http.Request) {
	if !h.canSeeAllBookings(r) {
		WriteJSON(w, http.StatusOK, []model.Booking{})
		return
	}
	rows, err := h.service.DecorChildren(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب حجوزات الديكور")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/v1/bookings
func (h *BookingHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateBookingRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	// حجز داخل الشركة للإداري فما فوق حصراً — موظف المبيعات ما يقدر
	// يسجّل شغل داخلي، لأنه شغل شركة مو بيع لزبون.
	if req.BookingType != nil && *req.BookingType == "INTERNAL" {
		var perms authz.PermLister
		if h.permissions != nil {
			perms = h.permissions
		}
		if !authz.Can(r, perms, authz.InternalBookingCreate) { // (11-04) المحرك
			WriteError(w, http.StatusNotFound, "حجز داخل الشركة يسجّله الإداري فما فوق")
			return
		}
	}
	// (ع) 10-14: الحجز المكرر — طلبين لنفس الزبون ينتظرون بعض (قفل لكل زبون)،
	// والثاني يرجّع الحجز الأول بدل ما يسوي واحد جديد.
	unlock := lockCustomer(req.CustomerID)
	defer unlock()
	if dup := h.service.RecentDuplicate(req); dup != "" {
		if existing, err := h.service.Get(dup); err == nil && existing != nil {
			WriteJSON(w, http.StatusOK, existing)
			return
		}
	}
	booking, err := h.service.Create(req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// منو أدخل الحجز — «بانتظار التثبيت» كانت تعرضه بلا ما تگول
	// لمنو ترجع لو المعلومة ناقصة.
	h.service.RecordCreator(booking.ID, middleware.EmployeeIDFromContext(r))
	if h.inquiry != nil {
		h.inquiry(booking.CustomerID, middleware.EmployeeIDFromContext(r))
	}
	if fresh, err := h.service.Get(booking.ID); err == nil && fresh != nil {
		booking = fresh
	}
	WriteJSON(w, http.StatusCreated, booking)
}

// PUT /api/v1/bookings/{id}/confirm
func (h *BookingHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	var req model.ConfirmBookingRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.Confirm(r.PathValue("id"), req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/v1/bookings/{id}/details
func (h *BookingHandler) UpdateDetails(w http.ResponseWriter, r *http.Request) {
	var req model.UpdateBookingDetailsRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.UpdateDetails(r.PathValue("id"), req, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// GET /api/v1/bookings/{id}/schedule-log
func (h *BookingHandler) ScheduleLog(w http.ResponseWriter, r *http.Request) {
	if !h.requireAllBookings(w, r) {
		return
	}
	logs, err := h.service.ScheduleLog(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب سجل التعديلات")
		return
	}
	WriteJSON(w, http.StatusOK, logs)
}

// PUT /api/v1/bookings/{id}/schedule
func (h *BookingHandler) Schedule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ScheduledAt string `json:"scheduledAt"`
		// ChangedByID ما ننقراه من الطلب — كان يخلي أي واحد ينسب تغيير
		// الموعد لموظف ثاني بسجل التعديلات (تزوير هوية). نعتمد التوكن.
		ChangedByID string `json:"-"`
	}
	if err := DecodeJSON(r, &body); err != nil || body.ScheduledAt == "" {
		WriteError(w, http.StatusBadRequest, "حدد موعد الحجز")
		return
	}
	booking, err := h.service.SetSchedule(r.PathValue("id"), middleware.EmployeeIDFromContext(r), body.ScheduledAt)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/v1/bookings/{id}/assign
// Unassign يشيل موظف من خانة كادر بالحجز.
func (h *BookingHandler) Unassign(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.Unassign(r.PathValue("id"), r.URL.Query().Get("role"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

func (h *BookingHandler) Assign(w http.ResponseWriter, r *http.Request) {
	var req model.AssignBookingRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.Assign(r.PathValue("id"), req, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/v1/bookings/{id}/supervisor
func (h *BookingHandler) Supervisor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EmployeeID *string `json:"employeeId"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.SetSupervisor(r.PathValue("id"), body.EmployeeID)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/v1/bookings/{id}/start
// يقبل جسم اختياري { missingToolIds: string[] } — لو مُرسل، تُسجَّل لقطة الأدوات
// الشخصية الناقصة عند الموظف بلحظة الاستلام قبل ما نكمل نفس منطق الاستلام العادي.
func (h *BookingHandler) Start(w http.ResponseWriter, r *http.Request) {
	var req model.AcceptBookingRequest
	_ = DecodeJSON(r, &req) // الجسم اختياري بالكامل، تجاهل خطأ فك الترميز لو الطلب بلا جسم
	booking, err := h.service.StartWithToolsCheck(r.PathValue("id"), middleware.EmployeeIDFromContext(r), req.MissingToolIDs)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/confirmation-contacted
// يسجّل "تم" الإداري بعد تواصله فعلياً مع الزبون — خطوة سابقة ومنفصلة عن التثبيت
// (Confirm) نفسه، يستخدمها المراقب (صلاحية crew_management) للتدقيق قبل التثبيت.
// ReturnToCrew يرجّع حجز محوّل لإدارة المشاريع رجعة لكادر الشد.
func (h *BookingHandler) ReturnToCrew(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note *string `json:"note"`
	}
	_ = DecodeJSON(r, &req)
	// السبب إجباري: إداري الكوادر لازم يعرف ليش رجع له الحجز
	if req.Note == nil || strings.TrimSpace(*req.Note) == "" {
		WriteError(w, http.StatusBadRequest, "لازم تكتب سبب إرجاع الحجز لكادر الشد")
		return
	}
	booking, err := h.service.ReturnToCrew(r.PathValue("id"), req.Note, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "تعذر إرجاع الحجز لكادر الشد")
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

func (h *BookingHandler) MarkConfirmationContacted(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.MarkConfirmationContacted(r.PathValue("id"), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/arrived
func (h *BookingHandler) MarkArrived(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.MarkArrived(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/unverify — يرجّع الحجز للتدقيق (مدير النظام)
func (h *BookingHandler) Unverify(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.Unverify(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/stop-work
func (h *BookingHandler) StopWork(w http.ResponseWriter, r *http.Request) {
	var req model.StopWorkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	booking, err := h.service.StopWork(r.PathValue("id"), req.Reason, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/resume-work
func (h *BookingHandler) ResumeWork(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.ResumeWork(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/materials-ready
func (h *BookingHandler) SetMaterialsReady(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.SetMaterialsReady(r.PathValue("id"), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/v1/bookings/{id}/complete
func (h *BookingHandler) Complete(w http.ResponseWriter, r *http.Request) {
	var req model.CompleteBookingRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.Complete(r.PathValue("id"), req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// GET /api/bookings/paged — صفحة وحدة من محطة معيّنة.
//
// «أريدك تسويلي مثلها للحجوزات، حتى لا يضل يحمّل السيرفر بتحميل كل
// الحجوزات — يحمّل جزء جزء».
//
// ⚠️ مسار مستقل مو تعديل على `/bookings`: عشرات الشاشات تنادي الأصلي
// وتتوقع مصفوفة. تغيير شكل جوابه يكسرهن كلهن بضربة وحدة.
func (h *BookingHandler) Paged(w http.ResponseWriter, r *http.Request) {
	if !h.requireAllBookings(w, r) {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	items, total, err := h.service.ListPaged(repository.BookingPageQuery{
		Bucket:   q.Get("bucket"),
		Search:   q.Get("search"),
		Date:     q.Get("date"),
		Month:    q.Get("month"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات")
		return
	}
	if items == nil {
		items = []model.Booking{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
		"page":  page,
	})
}

// GET /api/bookings/locate?q=... — «وين هذا الحجز؟»
func (h *BookingHandler) Locate(w http.ResponseWriter, r *http.Request) {
	if !h.requireAllBookings(w, r) {
		return
	}
	items, err := h.service.LocateBookings(r.URL.Query().Get("q"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر البحث")
		return
	}
	if items == nil {
		items = []repository.BookingLocation{}
	}
	WriteJSON(w, http.StatusOK, items)
}

// GET /api/bookings/station-counts — كم حجز بكل محطة.
func (h *BookingHandler) StationCounts(w http.ResponseWriter, r *http.Request) {
	if !h.requireAllBookings(w, r) {
		return
	}
	counts, err := h.service.StationCounts()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر حساب العدّادات")
		return
	}
	WriteJSON(w, http.StatusOK, counts)
}

// POST /api/bookings/{id}/settle-legacy — «تم الإنجاز بدون تفاصيل»
//
// «هذا الخيار يكون مؤقت فقط للمالك، راح أدخل من حساب المالك أسوي —
// لأن هذني حجوزات قديمة احنا مشتغّليهن وما نعرف الكادر الي طلع ولا
// التكلفة».
//
// ⚠️ محصور بالمالك بحارس المسار، ومو بإخفاء الزر: الزر المخفي يبقى
// مساره مفتوح لأي واحد يعرف عنوانه.
func (h *BookingHandler) SettleLegacy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	// الملاحظة اختيارية — نتجاهل خطأ التحليل لو الجسم فاضي
	_ = DecodeJSON(r, &req)
	booking, err := h.service.SettleLegacy(r.PathValue("id"), middleware.EmployeeIDFromContext(r), req.Note)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// GET /api/bookings/pending-audit
// نفس منطق List بحالة PENDING بالضبط، لكن بمسار مستقل يُحمى بصلاحية crew_management
// (يستخدمه المراقب لتدقيق الحجوزات الموجّهة قبل ما يثبّتها الإداري — يشوف فيها هل
// الإداري ضغط "تم" (تواصل مع الزبون) قبل التثبيت الفعلي أو لا، عبر حقل
// confirmationContactedAt).
func (h *BookingHandler) PendingAudit(w http.ResponseWriter, r *http.Request) {
	bookings, err := h.service.List("PENDING", "", "", 0)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات")
		return
	}
	// (ع) 10-13: الي تواصل وياه الإداري بموعد مناسب يختفي من هنا
	out := bookings[:0]
	for _, b := range bookings {
		if b.ConfirmationContactedAt == nil {
			out = append(out, b)
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

// GET /api/bookings/{id}/tool-checks
// لقطات الأدوات الناقصة المسجّلة عند استلام هذا الحجز (Feature 2) — يستخدمها
// الإداري/المراقب لمراجعة شنو كان ناقص عند كل موظف استلم هذا الحجز.
func (h *BookingHandler) ToolChecks(w http.ResponseWriter, r *http.Request) {
	checks, err := h.service.ListToolChecks(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب لقطات الأدوات")
		return
	}
	WriteJSON(w, http.StatusOK, checks)
}

// PUT /api/v1/bookings/{id}/verify
func (h *BookingHandler) Verify(w http.ResponseWriter, r *http.Request) {
	booking, err := h.service.Verify(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// ═══ الأرشيف والتأجيل والانتظار ═══

// GET /api/bookings/archived
func (h *BookingHandler) ListArchived(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	rows, err := h.service.ListArchived(limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب أرشيف الحجوزات")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// DELETE /api/bookings/{id} — حذف من الشاشات، حفظ بالأرشيف
func (h *BookingHandler) ArchiveBooking(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = DecodeJSON(r, &body)
	b, err := h.service.Archive(r.PathValue("id"), middleware.EmployeeIDFromContext(r), body.Reason)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/partial-job-link — ربط/فك ربط بحجز آخر كإنجاز
// جزئي لنفس الشغلة (حراستها صلاحية `booking_partial_link` بالخادم).
func (h *BookingHandler) SetPartialJobLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	b, err := h.service.SetPartialJobLink(r.PathValue("id"), body.Code)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/mark-survey — تأشير حجز قديم ككشف بأثر رجعي
// من شاشة تدقيق الحسابات + ربطه بالحجز الحقيقي (حراستها booking_partial_link).
func (h *BookingHandler) MarkAsSurveyRetroactively(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	b, err := h.service.MarkAsSurveyRetroactively(r.PathValue("id"), middleware.EmployeeIDFromContext(r), body.Code)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/send-to-survey — {leaderId}
func (h *BookingHandler) SendToSurvey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LeaderID string `json:"leaderId"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	b, err := h.service.SendToSurvey(r.PathValue("id"), body.LeaderID, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/restore
func (h *BookingHandler) RestoreBooking(w http.ResponseWriter, r *http.Request) {
	b, err := h.service.Restore(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/postpone
func (h *BookingHandler) Postpone(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ScheduledAt string `json:"scheduledAt"`
		Reason      string `json:"reason"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات التأجيل غير صحيحة")
		return
	}
	b, err := h.service.Postpone(r.PathValue("id"), body.ScheduledAt, body.Reason, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// POST /api/bookings/waiting-reminder-sweep — تشغيل يدوي للكنسة
// (للفحص وللإدارة)، نفس أسلوب كنسة الانضباط.
func (h *BookingHandler) RunWaitingReminderSweep(w http.ResponseWriter, r *http.Request) {
	if h.reminders == nil {
		WriteError(w, http.StatusServiceUnavailable, "خدمة التذكير غير مربوطة")
		return
	}
	n, err := h.reminders.RunWaitingReminderSweep()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"reminded": n})
}

// GET /api/bookings/postponed — المؤجلة بلا موعد، طابور قرارات الإداري
func (h *BookingHandler) ListPostponed(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.ListPostponed()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات المؤجلة")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// PUT /api/bookings/{id}/waiting — الزبون ما رد
func (h *BookingHandler) MarkWaiting(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
		// kind: NO_ANSWER (افتراضي) أو CUSTOMER_DECISION.
		// ⚠️ الافتراضي «ما رد» مقصود: أي نداء قديم من شاشة ما
		// انتحدّثت بعد يبقى يشتغل بمعناه الأصلي بلا ما ينقلب معناه.
		Kind string `json:"kind"`
	}
	_ = DecodeJSON(r, &body)
	b, err := h.service.MarkWaiting(r.PathValue("id"), body.Note, middleware.EmployeeIDFromContext(r), body.Kind)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/resume — الزبون رد، يرجع للطابور
func (h *BookingHandler) ResumeFromWaiting(w http.ResponseWriter, r *http.Request) {
	b, err := h.service.ResumeFromWaiting(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/type — تغيير نوع الحجز.
//
// للمالك ومدير النظام حصراً (مقيّد بالراوتر): نوع الحجز يأثر على
// الإحصاءات والعمولات وحساب الصيانة، فمو قرار إداري يومي.
func (h *BookingHandler) ChangeType(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BookingType string `json:"bookingType"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	allowed := map[string]bool{"REGULAR": true, "MAINTENANCE": true, "INTERNAL": true, "SOLAR": true, "SURVEY": true, "COMPLAINT": true}
	if !allowed[req.BookingType] {
		WriteError(w, http.StatusBadRequest, "نوع حجز غير معروف")
		return
	}
	booking, err := h.service.ChangeType(r.PathValue("id"), req.BookingType, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/internal-decor {on, reason} — (12-06 بلاغ #73) «عمل داخلي للديكور».
// نفس صلاحية تغيير نوع الحجز (المالك ومدير النظام).
func (h *BookingHandler) MarkInHouseDecor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On     bool   `json:"on"`
		Reason string `json:"reason"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	booking, err := h.service.MarkInHouseDecor(r.PathValue("id"), req.On, req.Reason, middleware.EmployeeIDFromContext(r))
	var rule repository.DecorTransferError
	switch {
	case errors.Is(err, repository.ErrBookingNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
		return
	case errors.As(err, &rule):
		WriteError(w, http.StatusBadRequest, rule.Error())
		return
	case err != nil:
		log.Printf("internal-decor %s: %v", r.PathValue("id"), err)
		WriteError(w, http.StatusInternalServerError, "تعذر التحويل")
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// ═══ تتبّع المراحل ═══

// PUT /api/bookings/{id}/crew-notes — ملاحظة الإداري للكادر المنفّذ.
func (h *BookingHandler) SetCrewNotes(w http.ResponseWriter, r *http.Request) {
	h.setNote(w, r, "/crew-notes", h.service.SetCrewNotes)
}

// PUT /api/bookings/{id}/project-notes — ملاحظة الإداري لمدير المشاريع.
func (h *BookingHandler) SetProjectNotes(w http.ResponseWriter, r *http.Request) {
	h.setNote(w, r, "/project-notes", h.service.SetProjectNotes)
}

// setNote الجسم المشترك للملاحظتين — نفس الشكل بالضبط، والفرق بالدالة
// الي تنحفظ بيها. تكرار الجسم مرتين يعني إصلاح أي عيب لازم ينعمل مرتين.
func (h *BookingHandler) setNote(
	w http.ResponseWriter, r *http.Request, suffix string,
	save func(id, note, byEmployeeID string) (*model.Booking, error),
) {
	id := strings.TrimSuffix(extractID(r.URL.Path, "/api/bookings/"), suffix)
	var req struct {
		Note string `json:"note"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := save(id, req.Note, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// PUT /api/bookings/{id}/cancel — إلغاء بسبب مكتوب.
func (h *BookingHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(extractID(r.URL.Path, "/api/bookings/"), "/cancel")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	booking, err := h.service.Cancel(id, req.Reason, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// GET /api/bookings/stage-bucket?bucket=...  — حجوزات سلّة وحدة.
func (h *BookingHandler) ListByStageBucket(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.ListByStageBucket(r.URL.Query().Get("bucket"), 0)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/bookings/stage-bucket-counts — أرقام فوق التبويبات.
func (h *BookingHandler) StageBucketCounts(w http.ResponseWriter, r *http.Request) {
	counts, err := h.service.StageBucketCounts()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر حساب الأعداد")
		return
	}
	WriteJSON(w, http.StatusOK, counts)
}

// GET /api/bookings/{id}/timeline — قصة الحجز كاملة + التأخيرات.
func (h *BookingHandler) Timeline(w http.ResponseWriter, r *http.Request) {
	if !h.requireAllBookings(w, r) {
		return
	}
	if h.timeline == nil {
		WriteError(w, http.StatusServiceUnavailable, "الخط الزمني غير مربوط")
		return
	}
	tl, err := h.timeline.Build(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, tl)
}

// ═══ ترحيل الحجز للتقني (0326) ═══

func (h *BookingHandler) handoverReply(w http.ResponseWriter, b *model.Booking, err error) {
	if errors.Is(err, service.ErrNotHandoverOwner) {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

// PUT /api/bookings/{id}/handover — الإداري يرحّل الحجز لتقني أو مسؤول خدمة.
func (h *BookingHandler) Handover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EmployeeID string `json:"employeeId"`
		Reason     string `json:"reason"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	b, err := h.service.Handover(r.PathValue("id"), body.EmployeeID, body.Reason, middleware.EmployeeIDFromContext(r))
	h.handoverReply(w, b, err)
}

// PUT /api/bookings/{id}/tech/{step} — خطوات التقني: contacted · diagnosis · crew · resolve.
func (h *BookingHandler) TechStep(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text     string `json:"text"`
		Decision string `json:"decision"`
		VisitAt  string `json:"visitAt"`
	}
	_ = DecodeJSON(r, &body)
	id, me := r.PathValue("id"), middleware.EmployeeIDFromContext(r)
	var b *model.Booking
	var err error
	switch r.PathValue("step") {
	case "contacted":
		b, err = h.service.TechContacted(id, me, body.Text)
	case "decide":
		b, err = h.service.TechDecide(id, me, body.Decision, body.Text, body.VisitAt)
	case "visited":
		b, err = h.service.TechVisited(id, me)
	case "diagnosis":
		b, err = h.service.TechDiagnose(id, me, body.Text)
	case "crew":
		b, err = h.service.TechRequestCrew(id, me, body.Text)
	case "resolve":
		b, err = h.service.TechResolve(id, me, body.Text)
	case "no-answer":
		b, err = h.service.TechWaiting(id, me, body.Text, "NO_ANSWER")
	case "await-customer":
		b, err = h.service.TechWaiting(id, me, body.Text, "CUSTOMER_DECISION")
	case "postpone":
		b, err = h.service.TechPostpone(id, me, body.VisitAt, body.Text)
	case "resume":
		b, err = h.service.TechResume(id, me)
	default:
		WriteError(w, http.StatusNotFound, "خطوة غير معروفة")
		return
	}
	h.handoverReply(w, b, err)
}

// GET /api/bookings/handover-candidates — التقنيين ومسؤولي الخدمات.
func (h *BookingHandler) HandoverCandidates(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.HandoverCandidates()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/bookings/returned-from-projects — محطة «↩️ رجعت من المشاريع» (المنسّق).
func (h *BookingHandler) ReturnedFromProjects(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.Repo().ReturnedFromProjects()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات الراجعة")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// PUT /api/bookings/{id}/return-handled — «✅ استلمته».
func (h *BookingHandler) ReturnHandled(w http.ResponseWriter, r *http.Request) {
	ok, err := h.service.Repo().HandleReturn(r.PathValue("id"), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	if !ok {
		WriteError(w, http.StatusConflict, "هذا الحجز مستلم من قبل")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// CanCreateInternal (ون بيس) يسجّل حجز داخل الشركة؟ نفس شرط Create.
func (h *BookingHandler) CanCreateInternal(r *http.Request) bool {
	var perms authz.PermLister
	if h.permissions != nil {
		perms = h.permissions
	}
	return authz.Can(r, perms, authz.InternalBookingCreate)
}
