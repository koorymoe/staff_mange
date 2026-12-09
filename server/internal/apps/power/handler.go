package power

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}
	list := func(v any) map[string]any { return map[string]any{"list": v} }
	created := func(w http.ResponseWriter, id string, err error) { reply(w, err, 201, map[string]string{"id": id}) }
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ═══ القراءة (power.view) ═══
	rt.Handle("GET /api/v1/power/overview", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Overview(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/power/sites", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Sites(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/generators", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Generators(r.Context(), r.URL.Query().Get("all") == "1")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/generators/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.GeneratorFile(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/power/panels", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Panels(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/breaker-events", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.BreakerEvents(r.Context(), r.URL.Query().Get("breaker"), 200)
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/tasks", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Tasks(r.Context(), TaskFilter{Status: r.URL.Query().Get("status"), Assignee: r.URL.Query().Get("assignee")})
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/reports", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Reports(r.Context(), q.Get("pending") == "1", q.Get("by"), q.Get("task"), q.Get("id"), 150)
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/faults", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Faults(r.Context(), r.URL.Query().Get("open") == "1", "")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/fault-categories", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.FaultCategories(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/power/fuel", ActView, func(w http.ResponseWriter, r *http.Request) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		if days <= 0 || days > 400 {
			days = 60
		}
		v, err := s.FuelLogs(r.Context(), r.URL.Query().Get("generator"), days)
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/plans", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plans(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/checklists", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Checklists(r.Context(), "")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/staff", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.StaffBoard(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/costs", ActView, func(w http.ResponseWriter, r *http.Request) {
		m := r.URL.Query().Get("month")
		if m == "" {
			m = clock.Format(s.today())[:7]
		}
		v, all, err := s.CostReport(r.Context(), m)
		reply(w, err, 200, map[string]any{"list": v, "total": all, "month": m})
	})
	rt.Handle("GET /api/v1/power/ai", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Feed(r.Context(), 200, r.URL.Query().Get("kind"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/suppliers", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Suppliers(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/parts", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Parts(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/orders", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Orders(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/power/files/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		s.servePhoto(w, r, "")
	})

	// ═══ الإدارة (power.manage) ═══
	rt.Handle("POST /api/v1/power/sites", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SiteIn
		if decode(w, r, &in) {
			id, err := s.SaveSite(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/sites/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SiteIn
		if decode(w, r, &in) {
			_, err := s.SaveSite(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/generators", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in GeneratorIn
		if decode(w, r, &in) {
			id, err := s.SaveGenerator(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/generators/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in GeneratorIn
		if decode(w, r, &in) {
			_, err := s.SaveGenerator(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/panels", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in PanelIn
		if decode(w, r, &in) {
			id, err := s.SavePanel(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/panels/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in PanelIn
		if decode(w, r, &in) {
			_, err := s.SavePanel(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/breakers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in BreakerIn
		if decode(w, r, &in) {
			id, err := s.SaveBreaker(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/breakers/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in BreakerIn
		if decode(w, r, &in) {
			_, err := s.SaveBreaker(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/deactivate/{what}/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			what := r.PathValue("what")
			if what == "supplier" {
				httpx.Error(w, 404, "مو موجود")
				return
			}
			reply(w, s.Deactivate(r.Context(), actor(r), what, r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/checklists", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ChecklistIn
		if decode(w, r, &in) {
			id, err := s.AddChecklist(r.Context(), actor(r), in)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/power/checklists/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetChecklistActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/plans", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in PlanIn
		if decode(w, r, &in) {
			id, err := s.AddPlan(r.Context(), actor(r), in)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/power/plans/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.StopPlan(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/power/staff/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in StaffIn
		if decode(w, r, &in) {
			in.AccountID = r.PathValue("id")
			reply(w, s.SaveStaff(r.Context(), actor(r), in), 200, ok)
		}
	})

	// ═══ المشرف (power.dispatch) ═══
	rt.Handle("GET /api/v1/power/field-staff", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.StaffBoard(r.Context())
		out := []map[string]any{}
		for _, c := range v {
			out = append(out, map[string]any{"id": c.ID, "name": c.Name, "open": c.Open, "available": c.Available, "skills": c.Skills})
		}
		reply(w, err, 200, list(out))
	})
	rt.Handle("POST /api/v1/power/tasks", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in TaskIn
		if decode(w, r, &in) {
			id, err := s.CreateTask(r.Context(), actor(r), in)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/power/tasks/{id}/assign", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			AccountID string `json:"accountId"`
		}
		if decode(w, r, &in) {
			reply(w, s.Assign(r.Context(), actor(r), r.PathValue("id"), in.AccountID), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/tasks/{id}/cancel", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelTask(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/reports/{id}/review", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in ReviewIn
		if decode(w, r, &in) {
			reply(w, s.Review(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/faults/{id}/status", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in ResolveIn
		if decode(w, r, &in) {
			reply(w, s.ResolveFault(r.Context(), actor(r), ActDispatch, r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/generators/{id}/status", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetGenStatus(r.Context(), actor(r), ActDispatch, r.PathValue("id"), in.Status, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/void/{table}/{id}", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.VoidLog(r.Context(), actor(r), r.PathValue("table"), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/ai/run", ActDispatch, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Sweep(r.Context())
		reply(w, err, 200, v)
	})
	// المشرف يسجّل مثل الميدان (قراءة، وقود، حركة قاطع، عطل)
	ops := func(prefix string, act core.Action) {
		rt.Handle("POST "+prefix+"/readings", act, func(w http.ResponseWriter, r *http.Request) {
			var in ReadingIn
			if decode(w, r, &in) {
				id, flags, err := s.AddReading(r.Context(), actor(r), act, in)
				reply(w, err, 201, map[string]any{"id": id, "flags": flags})
			}
		})
		rt.Handle("POST "+prefix+"/fuel", act, func(w http.ResponseWriter, r *http.Request) {
			var in FuelIn
			if decode(w, r, &in) {
				id, an, err := s.AddFuel(r.Context(), actor(r), act, in)
				reply(w, err, 201, map[string]any{"id": id, "anomaly": an})
			}
		})
		rt.Handle("POST "+prefix+"/breaker-events", act, func(w http.ResponseWriter, r *http.Request) {
			var in BreakerEventIn
			if decode(w, r, &in) {
				id, err := s.BreakerEvent(r.Context(), actor(r), act, in)
				created(w, id, err)
			}
		})
		rt.Handle("POST "+prefix+"/faults", act, func(w http.ResponseWriter, r *http.Request) {
			var in FaultIn
			photos, cleanup, err := readMultipart(w, r, &in, 5)
			defer cleanup()
			if err != nil {
				httpx.Error(w, 400, err.Error())
				return
			}
			id, err := s.ReportFault(r.Context(), actor(r), in, photos)
			created(w, id, err)
		})
	}
	ops("/api/v1/power", ActDispatch)

	// ═══ سلاسل التوريد (power.supply) ═══
	rt.Handle("POST /api/v1/power/suppliers", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in SupplierIn
		if decode(w, r, &in) {
			id, err := s.SaveSupplier(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/suppliers/{id}", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in SupplierIn
		if decode(w, r, &in) {
			_, err := s.SaveSupplier(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/suppliers/{id}/deactivate", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Deactivate(r.Context(), actor(r), "supplier", r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/parts", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in PartIn
		if decode(w, r, &in) {
			id, err := s.SavePart(r.Context(), actor(r), "", in)
			created(w, id, err)
		}
	})
	rt.Handle("PUT /api/v1/power/parts/{id}", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in PartIn
		if decode(w, r, &in) {
			_, err := s.SavePart(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/parts/use", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in UsePartIn
		if decode(w, r, &in) {
			reply(w, s.UsePart(r.Context(), actor(r), ActSupply, in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/power/orders", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in OrderIn
		if decode(w, r, &in) {
			id, err := s.AddOrder(r.Context(), actor(r), in)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/power/orders/{id}/step", ActSupply, func(w http.ResponseWriter, r *http.Request) {
		var in OrderStepIn
		if decode(w, r, &in) {
			reply(w, s.OrderStep(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})

	// ═══ الميدان (power.field) — «مهامي بالمولدات» ═══
	rt.Handle("GET /api/v1/me/power/tasks", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Tasks(r.Context(), TaskFilter{Assignee: actor(r).ID, Mine: true})
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/me/power/tasks/{id}", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyTask(r.Context(), actor(r).ID, r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/me/power/tasks/{id}/step", ActField, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Step   string   `json:"step"`
			Lat    *float64 `json:"lat"`
			Lng    *float64 `json:"lng"`
			Reason string   `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Step(r.Context(), actor(r), r.PathValue("id"), in.Step, in.Lat, in.Lng, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/power/tasks/{id}/report", ActField, func(w http.ResponseWriter, r *http.Request) {
		var in ReportIn
		photos, cleanup, err := readMultipart(w, r, &in, 12)
		defer cleanup()
		if err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, ev, err := s.SubmitReport(r.Context(), actor(r), r.PathValue("id"), in, photos)
		reply(w, err, 201, map[string]any{"id": id, "evaluation": ev})
	})
	rt.Handle("GET /api/v1/me/power/assets", ActField, func(w http.ResponseWriter, r *http.Request) {
		g, err := s.Generators(r.Context(), false)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		p, err := s.Panels(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		type lite struct {
			ID     string  `json:"id"`
			Name   string  `json:"name"`
			Site   string  `json:"site"`
			Hours  float64 `json:"runHours"`
			Status string  `json:"status"`
		}
		gl := []lite{}
		for _, x := range g {
			gl = append(gl, lite{x.ID, x.Code + " " + x.Name, x.Site, x.RunHours, x.Status})
		}
		reply(w, nil, 200, map[string]any{"generators": gl, "panels": p})
	})
	rt.Handle("GET /api/v1/me/power/fault-categories", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.FaultCategories(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/me/power/faults", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Faults(r.Context(), false, actor(r).ID)
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/me/power/score", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyScore(r.Context(), actor(r).ID)
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/me/power/parts", ActField, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Parts(r.Context())
		for i := range v {
			v[i].LastCost = nil // الأسعار لسلاسل التوريد
		}
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/me/power/parts/use", ActField, func(w http.ResponseWriter, r *http.Request) {
		var in UsePartIn
		if decode(w, r, &in) {
			if in.Adjust || in.TaskID == "" {
				httpx.Error(w, 400, "الصرف من الميدان على مهمة بس")
				return
			}
			if err := s.ownsTask(r.Context(), actor(r).ID, in.TaskID); err != nil {
				httpx.Fail(w, err)
				return
			}
			reply(w, s.UsePart(r.Context(), actor(r), ActField, in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/me/power/files/{id}", ActField, func(w http.ResponseWriter, r *http.Request) {
		s.servePhoto(w, r, actor(r).ID)
	})
	ops("/api/v1/me/power", ActField)
}

func (s *Service) servePhoto(w http.ResponseWriter, r *http.Request, owner string) {
	ok, err := s.PhotoAllowed(r.Context(), r.PathValue("id"), owner)
	if err != nil {
		httpx.Fail(w, err)
		return
	}
	if !ok {
		httpx.Error(w, 404, "مو موجود")
		return
	}
	s.Files.Serve(w, r, r.PathValue("id"), "power")
}

// readMultipart: «data» JSON صارم (يرفض الحقول المو معروفة) + الصور (photo أو photo:<رمز البند>).
// لو الطلب JSON عادي (بلا صور) ينقرا مثل أي طلب.
func readMultipart(w http.ResponseWriter, r *http.Request, dst any, max int) ([]Photo, func(), error) {
	noop := func() {}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return nil, noop, httpx.Decode(r, dst)
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(max)*8<<20+1<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		return nil, noop, errors.New("الملفات أكبر من المسموح (8 ميغا للصورة)")
	}
	cleanup := func() { _ = r.MultipartForm.RemoveAll() }
	dec := json.NewDecoder(bytes.NewReader([]byte(r.FormValue("data"))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return nil, cleanup, errors.New("البيانات مو صحيحة: " + err.Error())
	}
	var out []Photo
	for key, fhs := range r.MultipartForm.File {
		if !strings.HasPrefix(key, "photo") {
			return nil, cleanup, errors.New("ملف مو معروف: " + key)
		}
		code := strings.TrimPrefix(strings.TrimPrefix(key, "photo"), ":")
		for _, fh := range fhs {
			f, err := fh.Open()
			if err != nil {
				return nil, cleanup, err
			}
			out = append(out, Photo{Name: fh.Filename, Body: readCloser{f}, ItemCode: code})
		}
	}
	if len(out) > max {
		return nil, cleanup, errors.New("لحد " + strconv.Itoa(max) + " صور")
	}
	return out, cleanup, nil
}

type readCloser struct{ io.ReadCloser }

func (r readCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err == io.EOF {
		r.ReadCloser.Close()
	}
	return n, err
}
