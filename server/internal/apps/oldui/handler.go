package oldui

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// Mount مسارات التوافق تحت /api/v1/old — الواجهة القديمة مبنية بـAPI_URL=/api/v1/old (docs/OLD-UI-ON-V2.md).
func Mount(rt *core.Router, s *Service) {
	s.rt = rt
	mountHome(s)
	mountAttendance(s)
	mountBookings(s)
	mountBookingList(s)
	mountBookingCreate(s)
	mountCustomers(s)
	mountCoord(s)
	mountCoordExtra(s)
	mountMisc(s)
	s.mountTools()
	s.mountLeavesInbox()
	s.mountOrgMe()
	s.mountScore()
	s.mountProfile()
	s.mountInventory()
	s.mountPeople()
	s.mountCustomersPage()
	s.mountMyItems()
	s.mountWork()
	s.mountComplaints()
	s.mountFleet()
	s.mountSuppliers()
	s.mountProcurement()
	s.mountProcurementControl()
	s.mountOrgChart()
	s.mountOrgDesk()
	s.mountPermCatalog()
	s.mountExpenses()
	s.mountMoney()
	s.mountBookingsMore()
	s.mountLeader()
	s.mountSecretary()
	s.mountHome2()
	s.mountTasks()
	me := func(r *http.Request) (*Employee, error) { return s.Me(r.Context(), core.ActorFrom(r.Context())) }

	rt.Handle("GET /api/v1/old/auth/me", ActMe, func(w http.ResponseWriter, r *http.Request) {
		e, err := me(r)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, e)
	})
	// صلاحيات القديم المترجمة — لنفسه بس (شاشة صلاحيات الغير تجي ويا الكوادر)
	rt.Handle("GET /api/v1/old/permissions/employee/{id}", ActMe, func(w http.ResponseWriter, r *http.Request) {
		a := core.ActorFrom(r.Context())
		if r.PathValue("id") != a.ID {
			httpx.Fail(w, httpx.NotFound{Msg: "مو موجود"})
			return
		}
		e, err := me(r)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		out := make([]map[string]string, 0, len(e.Permissions))
		for _, p := range e.Permissions {
			out = append(out, map[string]string{"id": p, "name": p, "label": p})
		}
		httpx.JSON(w, 200, out)
	})
	// منح المالك القديمة (core/my-grants) ومشاهدة المنصب (me/view-permissions): بـv2 كلها داخلة بالصلاحيات المترجمة فوگ
	empty := func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, []string{}) }
	rt.Handle("GET /api/v1/old/core/my-grants", ActMe, empty)
	rt.Handle("GET /api/v1/old/me/view-permissions", ActMe, empty)
}
