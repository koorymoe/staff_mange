package handler

import (
	"log"
	"net/http"
	"strings"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
	"staffmange-api/internal/storage"
)

// VoiceTaskHandler مهمة بالفويس: المدير يسجّل، ويرجعله مسودة مهمة يعدّلها
// ويوجّهها بنفسه من نفس شاشة المهام الإضافية. الصوت ما ينحفظ.
type VoiceTaskHandler struct {
	voice     *service.VoiceAnalysisService
	employees *repository.EmployeeRepository
	// targets نطاق الموجّه (ع 12-16): المسودة تختار من موظفين نطاقه بس.
	targets *repository.PermissionTargetRepository
}

// SetTargets يركّب نطاق الموجّهين.
func (h *VoiceTaskHandler) SetTargets(t *repository.PermissionTargetRepository) { h.targets = t }

func NewVoiceTaskHandler(v *service.VoiceAnalysisService, e *repository.EmployeeRepository) *VoiceTaskHandler {
	return &VoiceTaskHandler{voice: v, employees: e}
}

// POST /api/extra-tasks/voice-draft — حقل «file».
func (h *VoiceTaskHandler) Draft(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceBytes+64<<10)
	if err := r.ParseMultipartForm(maxVoiceBytes); err != nil {
		WriteError(w, http.StatusBadRequest, "التسجيل الصوتي أطول من المسموح (٣ دقائق)")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "لا يوجد تسجيل صوتي في الطلب")
		return
	}
	defer file.Close()
	data, err := storage.ReadLimited(file, maxVoiceBytes)
	if err != nil {
		WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	}
	ct := sniffAudio(data)
	if ct == "" {
		WriteError(w, http.StatusBadRequest, "صيغة الصوت غير مدعومة")
		return
	}
	list, err := h.employees.List()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الموظفين")
		return
	}
	// (ع 12-16) الموجّه المحدد بنطاق: المسودة ما تقترح موظف برّا نطاقه.
	allowed := map[string]bool(nil)
	if h.targets != nil && !model.IsAdminRole(middleware.RoleFromContext(r)) {
		all, ids, err := h.targets.AllowedEmployeeIDs(middleware.EmployeeIDFromContext(r), "extra_tasks_assign")
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب نطاقك")
			return
		}
		if !all {
			allowed = make(map[string]bool, len(ids))
			for _, id := range ids {
				allowed[id] = true
			}
		}
	}
	emps := make([]service.VoiceTaskEmployee, 0, len(list))
	for _, e := range list {
		if allowed != nil && !allowed[e.ID] {
			continue
		}
		emps = append(emps, service.VoiceTaskEmployee{ID: e.ID, Name: e.Name})
	}
	d, err := h.voice.TaskDraft(r.Context(), data, ct, emps)
	if err != nil {
		// (مراجعة 12-19) الموجّه مو بالضرورة المالك: نص الخطأ الفني (اسم الموديل، المفتاح،
		// الحد اليومي، رد المزوّد) ينكتب بالسجل، والمستخدم ياخذ رسالة يفهمها.
		log.Printf("voice task draft: %v", err)
		WriteError(w, http.StatusBadGateway, voiceDraftUserMsg(err))
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// voiceDraftUserMsg يترك بس الرسائل الي يگدر المستخدم يسوي بيها شي (ما انسمع كلام)،
// والباقي «تعذّر» عام — بلا تفاصيل الخادم.
func voiceDraftUserMsg(err error) string {
	if m := err.Error(); strings.HasPrefix(m, "ما انسمع كلام") {
		return m
	}
	return "تعذّر تحويل الفويس لمهمة هسه — جرّب مرة ثانية أو اكتبها بإيدك"
}
