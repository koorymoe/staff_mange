package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// storyEmitter محرّك القصص — واجهة صغيرة: المعالج يعرف Emit بس.
type storyEmitter interface {
	Emit(req model.EmitStoryRequest)
}

// ExtraTaskHandler المهام الإضافية — المدير يوجّه شغل لموظف.
type ExtraTaskHandler struct {
	repo          *repository.ExtraTaskRepository
	notifications *repository.NotificationRepository
	stories       storyEmitter
	// targets نطاق الموجّه (ع 12-16) — منو يكدر يوجّهلهم. nil = بلا نطاق (الشركة كلها).
	targets *repository.PermissionTargetRepository
}

func NewExtraTaskHandler(r *repository.ExtraTaskRepository, n *repository.NotificationRepository) *ExtraTaskHandler {
	return &ExtraTaskHandler{repo: r, notifications: n}
}

// SetStories يركّب محرّك القصص بعد الإنشاء — اختياري، والتوجيه يشتغل بدونه.
func (h *ExtraTaskHandler) SetStories(e storyEmitter) { h.stories = e }

// SetTargets يركّب نطاق الموجّهين (ع 12-16).
func (h *ExtraTaskHandler) SetTargets(t *repository.PermissionTargetRepository) { h.targets = t }

// POST /api/extra-tasks — توجيه مهمة (للمدير).
func (h *ExtraTaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateExtraTaskRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	// (ع 12-16) النطاق يتفحص بالسيرفر مو بس بالقائمة: إخفاء الاسم بالشاشة
	// ما يمنع طلب مباشر لموظف برّا النطاق.
	if !h.mayAssignTo(r, req.AssignedToID) {
		WriteError(w, http.StatusForbidden, "هذا الموظف خارج نطاق توجيهك — راجع المدير إن احتجت إلى توجيه مهمة إليه")
		return
	}
	task, err := h.repo.Create(req, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// ⚠️ الإشعار هو الي يخلي المهمة «توصل» فعلاً. بدونه الموظف لازم
	// يفتح الشاشة بنفسه ويتصفّح — يعني نفس مشكلة التلفون بشكل ثاني.
	// وفشله ما يرجّع خطأ: المهمة انحفظت، وإفشال الطلب يخلي المدير
	// يعيد التوجيه فتنكرر المهمة.
	if h.notifications != nil {
		urgent := ""
		if task.Priority == model.ExtraTaskUrgent {
			urgent = "🔴 مستعجلة — "
		}
		_ = h.notifications.Create(task.AssignedToID, "extra_task",
			fmt.Sprintf("📋 %sمهمة جديدة موجّهة إليك: %s", urgent, task.Title))
	}

	// ⚠️ القصة **بعد** ما تنحفظ المهمة، ومرسِلها هو الموجِّه نفسه —
	// نفس قرار (ع): الموظف يعرف منو دزّها إله، مو «رسالة من النظام».
	if h.stories != nil && task != nil {
		reason := "بلا تفاصيل إضافية"
		if task.Description != nil && strings.TrimSpace(*task.Description) != "" {
			reason = *task.Description
		}
		h.stories.Emit(model.EmitStoryRequest{
			EventID:     task.ID,
			EventKind:   model.StoryEventAdminMessage,
			SenderID:    task.AssignedByID,
			RecipientID: task.AssignedToID,
			Payload: map[string]any{
				"title":  "مهمة موجّهة إليك: " + task.Title,
				"reason": reason,
				"link":   "/my-extra-tasks",
			},
		})
	}
	WriteJSON(w, http.StatusCreated, task)
}

// GET /api/extra-tasks/mine?includeDone=1 — مهام الموظف نفسه.
//
// ⚠️ المعرّف من التوكن مو من الطلب: بدونه أي موظف يقرا مهام غيره
// بتبديل رقم بالرابط.
func (h *ExtraTaskHandler) Mine(w http.ResponseWriter, r *http.Request) {
	rows, err := h.repo.ListForEmployee(
		middleware.EmployeeIDFromContext(r),
		r.URL.Query().Get("includeDone") == "1")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب مهامك")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/extra-tasks?status=&assigneeId= — للمدير.
//
// (ع 12-16) الموجّه المحدد بنطاق يشوف مهام نطاقه والي وجّهها هو بس — مو مهام كل الشركة.
func (h *ExtraTaskHandler) List(w http.ResponseWriter, r *http.Request) {
	all, ids, err := h.scope(r)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب المهام")
		return
	}
	var limit *repository.ExtraTaskLimit
	if !all {
		limit = &repository.ExtraTaskLimit{AssigneeIDs: ids, AssignedByID: middleware.EmployeeIDFromContext(r)}
	}
	rows, err := h.repo.ListAll(r.URL.Query().Get("status"), r.URL.Query().Get("assigneeId"), limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب المهام")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/extra-tasks/mine/count — عدّاد الشارة بالقائمة.
func (h *ExtraTaskHandler) MyOpenCount(w http.ResponseWriter, r *http.Request) {
	n, err := h.repo.OpenCountForEmployee(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر العدّ")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"count": n})
}

// PUT /api/extra-tasks/{id}/seen
func (h *ExtraTaskHandler) MarkSeen(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.MarkSeen(r.PathValue("id"), middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /api/extra-tasks/{id}/start
func (h *ExtraTaskHandler) Start(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.repo.Start(id, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondTask(w, id)
}

// PUT /api/extra-tasks/{id}/complete
func (h *ExtraTaskHandler) Complete(w http.ResponseWriter, r *http.Request) {
	var req model.CompleteExtraTaskRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	note := strings.TrimSpace(req.DoneNote)
	// ⚠️ العدّ بالحروف مو بالبايتات — الحرف العربي بايتين وأكثر.
	if utf8.RuneCountInString(note) < 5 {
		WriteError(w, http.StatusBadRequest, "اكتب ما فعلته بالضبط — «تم» لا تكفي")
		return
	}
	id := r.PathValue("id")
	employeeID := middleware.EmployeeIDFromContext(r)
	if err := h.repo.Complete(id, employeeID, note); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// نبلّغ الي وجّهها إنها انخلصت — هو الي ينتظر النتيجة.
	if task, err := h.repo.FindByID(id); err == nil && task != nil &&
		task.AssignedByID != nil && h.notifications != nil {
		who := ""
		if task.AssignedToName != nil {
			who = *task.AssignedToName
		}
		_ = h.notifications.Create(*task.AssignedByID, "extra_task_done",
			fmt.Sprintf("✅ %s خلّص المهمة: %s", who, task.Title))
	}
	h.respondTask(w, id)
}

// PUT /api/extra-tasks/{id}/cancel — المدير يلغي بسبب.
func (h *ExtraTaskHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) < 3 {
		WriteError(w, http.StatusBadRequest, "اكتب سبب الإلغاء")
		return
	}
	id := r.PathValue("id")
	if !h.requireAssigner(w, r, id) {
		return
	}
	if err := h.repo.Cancel(id, reason); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// الموظف لازم يعرف إنها انلغت — وإلا يشتغل بشي ما عاد مطلوب.
	if task, err := h.repo.FindByID(id); err == nil && task != nil && h.notifications != nil {
		_ = h.notifications.Create(task.AssignedToID, "extra_task_cancelled",
			fmt.Sprintf("✖️ انلغت المهمة «%s» — السبب: %s", task.Title, reason))
	}
	h.respondTask(w, id)
}

func (h *ExtraTaskHandler) respondTask(w http.ResponseWriter, id string) {
	task, err := h.repo.FindByID(id)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب المهمة")
		return
	}
	WriteJSON(w, http.StatusOK, task)
}

// PUT /api/extra-tasks/{id}/extend {days} — (دازاي 11-15) قرار من لوحة الإجراءات: مدّد الموعد.
func (h *ExtraTaskHandler) Extend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"days"`
	}
	if err := DecodeJSON(r, &req); err != nil || req.Days < 1 || req.Days > 60 {
		WriteError(w, http.StatusBadRequest, "اختار كم يوم (١–٦٠)")
		return
	}
	id := r.PathValue("id")
	if !h.requireAssigner(w, r, id) {
		return
	}
	due := time.Now().AddDate(0, 0, req.Days)
	if err := h.repo.Extend(id, due); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if task, err := h.repo.FindByID(id); err == nil && task != nil && h.notifications != nil {
		_ = h.notifications.Create(task.AssignedToID, "extra_task_extended",
			fmt.Sprintf("⏰ انمدّ موعد المهمة «%s» %d يوم — موعدها الجديد %s", task.Title, req.Days, due.In(baghdadLoc()).Format("2006-01-02")))
	}
	h.respondTask(w, id)
}

// POST /api/extra-tasks/{id}/remind — (دازاي 11-15) قرار من لوحة الإجراءات: ذكّر الموظف.
func (h *ExtraTaskHandler) Remind(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, err := h.repo.FindByID(id)
	if err != nil || task == nil || (task.Status != "NEW" && task.Status != "IN_PROGRESS") {
		WriteError(w, http.StatusNotFound, "المهمة غير موجودة أو منتهية")
		return
	}
	if !canManageExtraTask(middleware.RoleFromContext(r), middleware.EmployeeIDFromContext(r), task) {
		WriteError(w, http.StatusNotFound, "المهمة غير موجودة أو منتهية")
		return
	}
	if h.notifications != nil {
		_ = h.notifications.Create(task.AssignedToID, "extra_task_reminder", fmt.Sprintf("🔔 تذكير من الإدارة: المهمة «%s» تنتظرك", task.Title))
	}
	h.respondTask(w, id)
}

// canManageExtraTask الإلغاء/التمديد/التذكير لمن وجّه المهمة بس — والمدير والمالك.
func canManageExtraTask(role, actorID string, task *model.ExtraTask) bool {
	if task == nil {
		return false
	}
	if model.IsAdminRole(role) {
		return true
	}
	return actorID != "" && task.AssignedByID != nil && *task.AssignedByID == actorID
}

// requireAssigner يرجّع 404 إذا المهمة مو موجودة أو مو من توجيه المستخدم.
func (h *ExtraTaskHandler) requireAssigner(w http.ResponseWriter, r *http.Request, id string) bool {
	task, err := h.repo.FindByID(id)
	if err != nil || !canManageExtraTask(middleware.RoleFromContext(r), middleware.EmployeeIDFromContext(r), task) {
		WriteError(w, http.StatusNotFound, "المهمة غير موجودة")
		return false
	}
	return true
}

// ═══ نطاق الموجّه — (ع 12-16) «اريد احدد الموظفين الي ينطيهم مهام» ═══

// extraTasksPerm الصلاحية الي ينحسب عليها النطاق.
const extraTasksPerm = "extra_tasks_assign"

// scope نطاق صاحب الطلب: all=true للمدير والمالك، ولمن ما انحدد إله نطاق.
func (h *ExtraTaskHandler) scope(r *http.Request) (bool, []string, error) {
	if h.targets == nil || model.IsAdminRole(middleware.RoleFromContext(r)) {
		return true, nil, nil
	}
	return h.targets.AllowedEmployeeIDs(middleware.EmployeeIDFromContext(r), extraTasksPerm)
}

// mayAssignTo يكدر يوجّه لهالموظف؟ خطأ بالقراءة = لا (يضيّق ما يوسّع).
func (h *ExtraTaskHandler) mayAssignTo(r *http.Request, employeeID string) bool {
	if h.targets == nil || model.IsAdminRole(middleware.RoleFromContext(r)) {
		return true
	}
	ok, err := h.targets.Allows(middleware.EmployeeIDFromContext(r), extraTasksPerm, employeeID)
	return err == nil && ok
}

// GET /api/extra-tasks/assignable — منو يكدر صاحب الطلب يوجّهله.
// all=true = الشركة كلها؛ وإلا employeeIds هي القائمة، وtargets وصف النطاق للعرض.
func (h *ExtraTaskHandler) Assignable(w http.ResponseWriter, r *http.Request) {
	all, ids, err := h.scope(r)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب نطاقك")
		return
	}
	out := map[string]any{"all": all, "employeeIds": []string{}, "targets": []repository.PermissionTarget{}}
	if !all {
		out["employeeIds"] = ids
		if t, err := h.targets.List(middleware.EmployeeIDFromContext(r), extraTasksPerm); err == nil {
			out["targets"] = t
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

// GET /api/extra-tasks/assigners/{employeeId}/targets — (المدير) نطاق موجّه، ويا خيارات الهيكل.
func (h *ExtraTaskHandler) TargetsGet(w http.ResponseWriter, r *http.Request) {
	if h.targets == nil {
		WriteError(w, http.StatusServiceUnavailable, "النطاق غير متاح")
		return
	}
	id := r.PathValue("employeeId")
	targets, err := h.targets.List(id, extraTasksPerm)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب النطاق")
		return
	}
	org, err := h.targets.OrgOptions()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الهيكل")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"targets": targets, "org": org})
}

// PUT /api/extra-tasks/assigners/{employeeId}/targets {targets:[{kind,targetId}], reason}
// (المدير) يبدّل النطاق كامل. targets فاضية = الشركة كلها.
func (h *ExtraTaskHandler) TargetsPut(w http.ResponseWriter, r *http.Request) {
	if h.targets == nil {
		WriteError(w, http.StatusServiceUnavailable, "النطاق غير متاح")
		return
	}
	var req struct {
		Targets []repository.PermissionTarget `json:"targets"`
		Reason  string                        `json:"reason"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	id := r.PathValue("employeeId")
	if err := h.targets.Replace(id, extraTasksPerm, req.Targets, middleware.EmployeeIDFromContext(r), req.Reason); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	targets, err := h.targets.List(id, extraTasksPerm)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "حُفظ النطاق، لكن تعذر جلبه")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"targets": targets})
}
