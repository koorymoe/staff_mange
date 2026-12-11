package handler

// ═══ ◆ مركز القيادة ← نظرة عامة والأوامر والمعلومات والأقسام والتقارير والأمان (12-11 ع) ═══
// القراءة كلها من CmdCenterService (قراءة بس). الأوامر = توجيهات الهيكل نفسها
// (OrgService.IssueDirective): نفس قاعدة من يحق له يصدر ولمن، ونفس الإشعار للموظفين،
// والموظف يقرها من نظامه الأزرق «اطّلعت وألتزم».

import (
	"errors"
	"net/http"

	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

type CmdCenterHandler struct {
	svc           *service.CmdCenterService
	org           *service.OrgService
	notifications *repository.NotificationRepository
}

func NewCmdCenterHandler(svc *service.CmdCenterService, org *service.OrgService, n *repository.NotificationRepository) *CmdCenterHandler {
	return &CmdCenterHandler{svc: svc, org: org, notifications: n}
}

func cmdOut[T any](w http.ResponseWriter, where string, v T, err error) {
	if err != nil {
		pmFail(w, where, err)
		return
	}
	WriteJSON(w, http.StatusOK, v)
}

func (h *CmdCenterHandler) Overview(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Overview()
	cmdOut(w, "cmd.overview", v, err)
}

func (h *CmdCenterHandler) Pulse(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Pulse()
	cmdOut(w, "cmd.pulse", v, err)
}

func (h *CmdCenterHandler) Alerts(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Alerts()
	cmdOut(w, "cmd.alerts", v, err)
}

func (h *CmdCenterHandler) Ops(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Ops()
	cmdOut(w, "cmd.ops", v, err)
}

func (h *CmdCenterHandler) Money(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Money(r.URL.Query().Get("month"))
	cmdOut(w, "cmd.money", v, err)
}

func (h *CmdCenterHandler) Customers(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Customers()
	cmdOut(w, "cmd.customers", v, err)
}

func (h *CmdCenterHandler) Field(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Field()
	cmdOut(w, "cmd.field", v, err)
}

func (h *CmdCenterHandler) Support(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Support()
	cmdOut(w, "cmd.support", v, err)
}

func (h *CmdCenterHandler) Report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.Report(q.Get("from"), q.Get("to"))
	cmdOut(w, "cmd.report", v, err)
}

func (h *CmdCenterHandler) Sessions(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Sessions()
	cmdOut(w, "cmd.sessions", v, err)
}

func (h *CmdCenterHandler) Audit(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Audit(r.URL.Query().Get("outcome"))
	cmdOut(w, "cmd.audit", v, err)
}

// ── الأوامر (التوجيهات) ──

func (h *CmdCenterHandler) orderErr(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrOrgHidden) {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	WriteError(w, http.StatusBadRequest, err.Error())
}

// GET /api/command/center/orders — التوجيهات الي يتابعها ويا عدد المقرين، وخيارات النطاق.
func (h *CmdCenterHandler) Orders(w http.ResponseWriter, r *http.Request) {
	emp, role := who(r)
	list, err := h.org.ManagedDirectives(emp, role)
	if err != nil {
		pmFail(w, "cmd.orders", err)
		return
	}
	opts, err := h.svc.ScopeOptions()
	if err != nil {
		pmFail(w, "cmd.orders.scopes", err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"orders": list, "scopes": opts})
}

// POST /api/command/center/orders — {scope, divisionId?, unitId?, title, body, clause?}
func (h *CmdCenterHandler) IssueOrder(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[service.DirectiveInput](w, r)
	if !ok {
		return
	}
	emp, role := who(r)
	id, to, err := h.org.IssueDirective(emp, role, in)
	if err != nil {
		h.orderErr(w, err)
		return
	}
	if h.notifications != nil {
		for _, e := range to {
			_ = h.notifications.Create(e, "ORG_DIRECTIVE", "📣 توجيه جديد: «"+in.Title+"» — اقرأه وأقرّ «اطّلعت وألتزم».")
		}
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "audience": len(to)})
}

// POST /api/command/center/orders/{id}/archive — يوقف التوجيه (ما ينحذف)
func (h *CmdCenterHandler) ArchiveOrder(w http.ResponseWriter, r *http.Request) {
	emp, role := who(r)
	if err := h.org.ArchiveDirective(emp, role, r.PathValue("id")); err != nil {
		h.orderErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
