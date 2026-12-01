package handler

import (
	"net/http"
	"regexp"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
	"staffmange-api/internal/timeutil"
)

// ═══ 🏢 شبكة الشركة ووقت الموظفين — دازاي 11-29 ═══
type CompanyNetworkHandler struct{ svc *service.CompanyNetwork }

func NewCompanyNetworkHandler(s *service.CompanyNetwork) *CompanyNetworkHandler {
	return &CompanyNetworkHandler{svc: s}
}

// GET /api/company-network — العناوين، وعنوانك هسه (حتى «ضيف شبكتي الحالية»)
func (h *CompanyNetworkHandler) Get(w http.ResponseWriter, r *http.Request) {
	ip := middleware.ClientIP(r)
	WriteJSON(w, http.StatusOK, map[string]any{"ips": h.svc.IPs(), "myIp": ip, "onCompany": h.svc.IsCompany(ip)})
}

// PUT /api/company-network {ips:[...]}
func (h *CompanyNetworkHandler) Put(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IPs []string `json:"ips"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.SetIPs(in.IPs, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.Get(w, r)
}

var dayRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// GET /api/attendance/idle?date=YYYY-MM-DD — كل موظف: وصل، أول شغل، والوقت الي بيناتهم
func (h *CompanyNetworkHandler) Idle(w http.ResponseWriter, r *http.Request) {
	day := r.URL.Query().Get("date")
	if day == "" {
		day = timeutil.Today()
	}
	if !dayRe.MatchString(day) {
		WriteError(w, http.StatusBadRequest, "التاريخ غلط")
		return
	}
	rows, err := h.svc.IdleReport(day)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"date": day, "rows": rows, "networkSet": len(h.svc.IPs()) > 0})
}
