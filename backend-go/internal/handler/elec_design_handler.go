package handler

import (
	"errors"
	"log"
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// ⚡ تصميم الكهرباء (12-10) — الصلاحيات بالخدمة (نفس صيت التصاميم): الغريب «مو موجود».
type ElecDesignHandler struct {
	svc   *service.ElecDesignService
	perms *repository.PermissionRepository
}

func NewElecDesignHandler(s *service.ElecDesignService, p *repository.PermissionRepository) *ElecDesignHandler {
	return &ElecDesignHandler{svc: s, perms: p}
}

func (h *ElecDesignHandler) who(r *http.Request) service.Who {
	me := middleware.EmployeeIDFromContext(r)
	var perms []string
	if h.perms != nil {
		perms, _ = h.perms.Names(me)
	}
	return service.Who{ID: me, Role: middleware.RoleFromContext(r), Perms: perms, Command: middleware.RealmFromContext(r) == service.RealmCommand}
}

func (h *ElecDesignHandler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrDesignHidden) {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	WriteError(w, http.StatusBadRequest, err.Error())
}

func (h *ElecDesignHandler) internal(w http.ResponseWriter, where string, err error) {
	if errors.Is(err, service.ErrDesignHidden) {
		h.fail(w, err)
		return
	}
	log.Printf("elec design %s: %v", where, err)
	WriteError(w, http.StatusInternalServerError, "تعذر")
}

// GET /api/elec-designs/options
func (h *ElecDesignHandler) Options(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Options(h.who(r))
	if err != nil {
		h.internal(w, "options", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

// GET /api/elec-designs?scope=mine|review|all
func (h *ElecDesignHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.List(h.who(r), r.URL.Query().Get("scope"))
	if err != nil {
		h.internal(w, "list", err)
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/elec-designs
func (h *ElecDesignHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in service.ElecDesignInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	id, err := h.svc.Create(h.who(r), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// GET /api/elec-designs/{id}
func (h *ElecDesignHandler) Get(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Get(h.who(r), r.PathValue("id"))
	if err != nil {
		h.internal(w, "get", err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// PUT /api/elec-designs/{id}
func (h *ElecDesignHandler) Save(w http.ResponseWriter, r *http.Request) {
	var in service.ElecSaveInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	res, err := h.svc.Save(h.who(r), r.PathValue("id"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// POST /api/elec-designs/preview — حساب بلا حفظ
func (h *ElecDesignHandler) Preview(w http.ResponseWriter, r *http.Request) {
	var in service.ElecSaveInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	res, err := h.svc.Preview(h.who(r), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// POST /api/elec-designs/{id}/copilot
func (h *ElecDesignHandler) Copilot(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.Copilot(h.who(r), r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"count": n})
}

// POST /api/elec-suggestions/{id} {decision: accepted|ignored}
func (h *ElecDesignHandler) Decide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.Decide(h.who(r), r.PathValue("id"), in.Decision); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/elec-designs/{id}/submit
func (h *ElecDesignHandler) Submit(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Submit(h.who(r), r.PathValue("id")); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/elec-designs/{id}/review {action: approve|return, note}
func (h *ElecDesignHandler) Review(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.Review(h.who(r), r.PathValue("id"), in.Action, in.Note); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/elec-designs/{id}/archive {reason}
func (h *ElecDesignHandler) Archive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.Archive(h.who(r), r.PathValue("id"), in.Reason); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
