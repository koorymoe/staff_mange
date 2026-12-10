package handler

import (
	"net/http"
	"strconv"
	"time"

	"staffmange-api/internal/core"
	"staffmange-api/internal/service"
)

// AuditLogHandler (المرحلة ٢ — 12-10) شاشة سجل التدقيق الموحّد.
type AuditLogHandler struct {
	svc      *service.AuditLogService
	policies *core.Policies
}

func NewAuditLogHandler(svc *service.AuditLogService, policies *core.Policies) *AuditLogHandler {
	return &AuditLogHandler{svc: svc, policies: policies}
}

// GET /api/audit-log?who=&action=&target=&outcome=&from=&to=&before=&limit=
func (h *AuditLogHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	f := service.AuditFilter{Who: q.Get("who"), Action: q.Get("action"), Target: q.Get("target"),
		Outcome: q.Get("outcome"), From: q.Get("from"), To: q.Get("to"), Before: q.Get("before"), Limit: limit,
		HideStealth: !core.ActorOf(r).Owner()}
	switch f.Outcome {
	case "", "ok", "denied", "failed":
	default:
		WriteError(w, http.StatusBadRequest, "نتيجة غير معروفة")
		return
	}
	for _, d := range []string{f.From, f.To} {
		if d != "" && !validDate(d) {
			WriteError(w, http.StatusBadRequest, "صيغة التاريخ غير صحيحة")
			return
		}
	}
	if f.Before != "" {
		if _, err := time.Parse(time.RFC3339Nano, f.Before); err != nil {
			WriteError(w, http.StatusBadRequest, "صيغة الصفحة غير صحيحة")
			return
		}
	}
	hidden := []string{}
	if !core.ActorOf(r).Owner() {
		hidden = h.policies.OwnerOnlyActions()
	}
	rows, err := h.svc.List(f, hidden, func(act string) string {
		if rule, ok := h.policies.Rule(core.Action(act)); ok {
			return rule.Label
		}
		return ""
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذّر تحميل السجل")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

func validDate(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	for i, c := range s {
		if i != 4 && i != 7 && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
