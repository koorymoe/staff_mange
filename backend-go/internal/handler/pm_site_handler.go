package handler

// ═══ 🦺 مركز القيادة ← سجل الموقع (فحص، عدم مطابقة، نواقص، سلامة، استفسارات) — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

func (h *PmHandler) Site(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Site(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.site", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddSiteItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSiteInput](w, r); ok {
		id, err := h.svc.AddSiteItem(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.site.add", id, err)
	}
}

func (h *PmHandler) UpdateSiteItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSiteInput](w, r); ok {
		pmDone(w, "pm.site.update", h.svc.UpdateSiteItem(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) StartSiteItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := pmDecode[struct{}](w, r); ok {
		pmDone(w, "pm.site.start", h.svc.StartSiteItem(pmMe(r), r.PathValue("id")))
	}
}

func (h *PmHandler) CloseSiteItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSiteCloseInput](w, r); ok {
		owner := middleware.RoleFromContext(r) == "OWNER"
		ncr, err := h.svc.CloseSiteItem(pmMe(r), owner, r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.site.close", err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "ncrId": ncr})
	}
}

func (h *PmHandler) CancelSiteItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.site.cancel", h.svc.CancelSiteItem(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

// SaveBaseline يجمّد الجدول الحالي كخط أساس (المرحلة د).
func (h *PmHandler) SaveBaseline(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Label string  `json:"label"`
		Note  *string `json:"note"`
	}](w, r)
	if ok {
		id, err := h.svc.SaveBaseline(pmMe(r), r.PathValue("id"), in.Label, in.Note)
		pmCreated(w, "pm.baseline.save", id, err)
	}
}

// HandoverProject يسلّم المشروع للزبون ويبدي فترة الضمان.
func (h *PmHandler) HandoverProject(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmHandoverInput](w, r); ok {
		pmDone(w, "pm.handover", h.svc.HandoverProject(pmMe(r), r.PathValue("id"), in))
	}
}
