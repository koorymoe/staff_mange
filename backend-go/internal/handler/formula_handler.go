package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"staffmange-api/internal/core"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/service"
)

// canApproveFormulas المالك، أو الي المالك نطاه «اعتماد المعادلات» (دازاي 12-16). صاحب الكتابة
// وحدها شغله يروح مسودة تنتظر الاعتماد.
func canApproveFormulas(r *http.Request) bool {
	a := core.ActorOf(r)
	return a.Owner() || a.Can(model.PermFormulasApprove)
}

// ═══ 🧮 المعادلات (دازاي 12-13) ═══
type FormulaHandler struct{ svc *service.FormulaService }

func NewFormulaHandler(svc *service.FormulaService) *FormulaHandler {
	return &FormulaHandler{svc: svc}
}

func formulaErr(w http.ResponseWriter, err error) {
	var fi *service.FormulaInvalid
	switch {
	case errors.As(err, &fi):
		WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": fi.Error(), "formulaError": fi.E})
	case errors.Is(err, service.ErrFormulaNotFound), errors.Is(err, service.ErrFormulaModule), errors.Is(err, service.ErrDraftNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrFormulaDupName):
		WriteError(w, http.StatusConflict, err.Error())
	default:
		WriteError(w, http.StatusBadRequest, err.Error())
	}
}

func formulaOut[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		var fi *service.FormulaInvalid
		if errors.As(err, &fi) || errors.Is(err, service.ErrFormulaNotFound) || errors.Is(err, service.ErrFormulaModule) || errors.Is(err, service.ErrDraftNotFound) {
			formulaErr(w, err)
			return
		}
		log.Printf("formulas: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب البيانات")
		return
	}
	WriteJSON(w, http.StatusOK, v)
}

// GET /api/formulas/catalog — الأقسام وخاناتها والدوال وشرح اللغة
func (h *FormulaHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Catalog()
	if err != nil {
		formulaOut(w, c, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"modules": c.Modules, "funcs": c.Funcs, "resultTypes": c.ResultTypes, "guide": service.FormulaGuide()})
}

// GET /api/formulas?module=
func (h *FormulaHandler) List(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.List(r.URL.Query().Get("module"), r.URL.Query().Get("archived") == "1")
	formulaOut(w, v, err)
}

// GET /api/formulas/{id}
func (h *FormulaHandler) Get(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.Get(r.PathValue("id"))
	if err != nil {
		formulaOut(w, f, err)
		return
	}
	vs, err := h.svc.Versions(f.ID)
	formulaOut(w, map[string]any{"formula": f, "versions": vs}, err)
}

// POST /api/formulas/test {module, expression, resultType, recordId}
func (h *FormulaHandler) Test(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Module     string `json:"module"`
		Expression string `json:"expression"`
		ResultType string `json:"resultType"`
		RecordID   string `json:"recordId"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	v, err := h.svc.Test(in.Module, in.Expression, in.ResultType, in.RecordID, 8)
	if err != nil && !errors.Is(err, service.ErrFormulaModule) {
		formulaErr(w, err)
		return
	}
	formulaOut(w, v, err)
}

// GET /api/formulas/records?module=&q=
func (h *FormulaHandler) Records(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Records(r.URL.Query().Get("module"), r.URL.Query().Get("q"))
	formulaOut(w, v, err)
}

// GET /api/formulas/results?module=&id= — بطاقة السجل
func (h *FormulaHandler) Results(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.RecordResults(r.URL.Query().Get("module"), r.URL.Query().Get("id"))
	formulaOut(w, v, err)
}

// GET /api/formulas/sheet?module=&q=&limit=
func (h *FormulaHandler) Sheet(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	v, err := h.svc.Sheet(r.URL.Query().Get("module"), r.URL.Query().Get("q"), limit)
	formulaOut(w, v, err)
}

// GET /api/formulas/alerts
func (h *FormulaHandler) Alerts(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ActiveAlerts()
	formulaOut(w, v, err)
}

// GET /api/formulas/units — «📏 مقاس الوحدات»
func (h *FormulaHandler) Units(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.UnitMeasures()
	formulaOut(w, v, err)
}

// POST /api/formulas
func (h *FormulaHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in service.FormulaInput
	if !decodeOr400(w, r, &in) {
		return
	}
	actor := middleware.EmployeeIDFromContext(r)
	if !canApproveFormulas(r) {
		h.propose(w, actor, "", in)
		return
	}
	f, err := h.svc.Create(actor, in, "manual")
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, f)
}

// propose كتابة بلا اعتماد: تنحفظ مسودة وتنتظر (202 ويا {draft}).
func (h *FormulaHandler) propose(w http.ResponseWriter, actor, formulaID string, in service.FormulaInput) {
	d, err := h.svc.ProposeManual(actor, formulaID, in)
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"draft": d})
}

// PUT /api/formulas/{id}
func (h *FormulaHandler) Update(w http.ResponseWriter, r *http.Request) {
	var in service.FormulaInput
	if !decodeOr400(w, r, &in) {
		return
	}
	actor := middleware.EmployeeIDFromContext(r)
	if !canApproveFormulas(r) {
		h.propose(w, actor, r.PathValue("id"), in)
		return
	}
	f, err := h.svc.Update(actor, r.PathValue("id"), in, "manual")
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, f)
}

// POST /api/formulas/{id}/enabled {enabled}
func (h *FormulaHandler) SetEnabled(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	f, err := h.svc.SetEnabled(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in.Enabled)
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, f)
}

// POST /api/formulas/{id}/archive
func (h *FormulaHandler) Archive(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Archive(middleware.EmployeeIDFromContext(r), r.PathValue("id")); err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/formulas/{id}/restore {version}
func (h *FormulaHandler) Restore(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int `json:"version"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	f, err := h.svc.Restore(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in.Version)
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, f)
}

// POST /api/formulas/reorder {module, ids}
func (h *FormulaHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Module string   `json:"module"`
		IDs    []string `json:"ids"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if len(in.IDs) > 200 {
		WriteError(w, http.StatusBadRequest, "قائمة طويلة")
		return
	}
	if err := h.svc.Reorder(in.Module, in.IDs); err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ─── ماتركس ───

// GET /api/formulas/drafts?module=
func (h *FormulaHandler) Drafts(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Drafts(r.URL.Query().Get("module"))
	formulaOut(w, v, err)
}

// GET /api/formulas/drafts/{id}
func (h *FormulaHandler) GetDraft(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetDraft(r.PathValue("id"))
	formulaOut(w, v, err)
}

// POST /api/formulas/drafts {module, request, formulaId}
func (h *FormulaHandler) Draft(w http.ResponseWriter, r *http.Request) {
	var in service.DraftRequest
	if !decodeOr400(w, r, &in) {
		return
	}
	d, err := h.svc.Draft(middleware.EmployeeIDFromContext(r), in)
	if err != nil {
		if errors.Is(err, service.ErrAgentOff) {
			WriteError(w, http.StatusServiceUnavailable, "ماتركس غير متاح هسه — تگدر تكتب المعادلة بإيدك")
			return
		}
		if errors.Is(err, service.ErrFormulaDraftFailed) {
			WriteError(w, http.StatusBadGateway, err.Error())
			return
		}
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// POST /api/formulas/drafts/{id}/apply {name?, expression?, resultType?, description?, notify?}
func (h *FormulaHandler) ApplyDraft(w http.ResponseWriter, r *http.Request) {
	var in service.FormulaInput
	if !decodeOr400(w, r, &in) {
		return
	}
	f, err := h.svc.ApplyDraft(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in)
	if err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, f)
}

// POST /api/formulas/drafts/{id}/reject
func (h *FormulaHandler) RejectDraft(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RejectDraft(r.PathValue("id")); err != nil {
		formulaErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
