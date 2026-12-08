package purchasing

import (
	"log"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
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
	list := func(w http.ResponseWriter, err error, v any) { reply(w, err, 200, map[string]any{"list": v}) }
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ── الموظف: طلباته (٣.٩) ──
	rt.Handle("GET /api/v1/me/purchasing", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), r.URL.Query().Get("status"), actor(r).ID)
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/me/purchasing/{id}", ActMine, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), r.PathValue("id"), actor(r).ID)
		reply(w, err, 200, d)
	})
	rt.Handle("POST /api/v1/me/purchasing", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in RequestIn
		if decode(w, r, &in) {
			id, code, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id, "code": code})
		}
	})
	rt.Handle("POST /api/v1/me/purchasing/{id}/withdraw", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── المشتريات: التسعير والرفض و«تم» (٣.٨، ٣.١١، ٣.١٤) ──
	rt.Handle("GET /api/v1/purchasing/requests", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), r.URL.Query().Get("status"), "")
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/purchasing/requests/{id}", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), r.PathValue("id"), "")
		reply(w, err, 200, d)
	})
	rt.Handle("POST /api/v1/purchasing/requests/{id}/price", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in PriceIn
		if decode(w, r, &in) {
			reply(w, s.Price(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/purchasing/requests/{id}/reject", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Reject(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/purchasing/requests/{id}/reprice", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.ReturnToPricing(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/purchasing/requests/{id}/close-rest", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CloseRest(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/purchasing/requests/{id}/lines/{line}/done", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in DoneIn
		if decode(w, r, &in) {
			reply(w, s.Done(r.Context(), actor(r), r.PathValue("id"), r.PathValue("line"), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/purchasing/locations", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Locations(r.Context())
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/purchasing/supplier-options", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Suppliers(r.Context(), []string{"company", "technician"}, true)
		list(w, err, v)
	})

	// ── الموردين: صلاحية لكل نوع (٣.١٣) ──
	for _, kind := range []string{"company", "technician"} {
		act := kindAction(kind)
		base := "/api/v1/purchasing/suppliers/" + kind
		rt.Handle("GET "+base, act, func(w http.ResponseWriter, r *http.Request) {
			v, err := s.Suppliers(r.Context(), []string{kind}, false)
			list(w, err, v)
		})
		rt.Handle("POST "+base, act, func(w http.ResponseWriter, r *http.Request) {
			var in SupplierIn
			if decode(w, r, &in) {
				id, err := s.SaveSupplier(r.Context(), actor(r), kind, "", in)
				reply(w, err, 201, map[string]string{"id": id})
			}
		})
		rt.Handle("PUT "+base+"/{id}", act, func(w http.ResponseWriter, r *http.Request) {
			var in SupplierIn
			if decode(w, r, &in) {
				_, err := s.SaveSupplier(r.Context(), actor(r), kind, r.PathValue("id"), in)
				reply(w, err, 200, ok)
			}
		})
		rt.Handle("POST "+base+"/{id}/active", act, func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Active bool   `json:"active"`
				Reason string `json:"reason"`
			}
			if decode(w, r, &in) {
				reply(w, s.SetSupplierActive(r.Context(), actor(r), kind, r.PathValue("id"), in.Active, in.Reason), 200, ok)
			}
		})
		rt.Handle("GET "+base+"/{id}/contacts", act, func(w http.ResponseWriter, r *http.Request) {
			v, err := s.Contacts(r.Context(), kind, r.PathValue("id"))
			list(w, err, v)
		})
		rt.Handle("POST "+base+"/{id}/contacts", act, func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Note string `json:"note"`
			}
			if decode(w, r, &in) {
				reply(w, s.AddContact(r.Context(), actor(r), kind, r.PathValue("id"), in.Note), 201, ok)
			}
		})
	}

	// ── ٣.٤ الرقابة ──
	rt.Handle("GET /api/v1/purchasing/alerts", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Alerts(r.Context(), q.Get("month"), q.Get("open") == "1", "")
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/purchasing/my-alerts", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Alerts(r.Context(), "", r.URL.Query().Get("open") == "1", actor(r).ID)
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/purchasing/alerts/{id}/justify", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Justification string `json:"justification"`
		}
		if decode(w, r, &in) {
			reply(w, s.Justify(r.Context(), actor(r), r.PathValue("id"), in.Justification), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/purchasing/standards", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Standards(r.Context())
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/purchasing/standards/{product}/history", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.PriceHistory(r.Context(), r.PathValue("product"))
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/purchasing/standards/{product}", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Price *int64 `json:"price"`
			Note  string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetStandard(r.Context(), actor(r), r.PathValue("product"), in.Price, in.Note), 200, ok)
		}
	})

	// ── ٣.٥ التقرير الشهري ──
	rt.Handle("GET /api/v1/purchasing/report", ActReports, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Report(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/purchasing/report.xlsx", ActReports, func(w http.ResponseWriter, r *http.Request) {
		month, sheets, err := s.Export(r.Context(), r.URL.Query().Get("month"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="purchasing-`+month+`.xlsx"`)
		w.Header().Set("Cache-Control", "private, no-store")
		if err := xlsx.Write(w, sheets...); err != nil {
			log.Printf("purchasing: export: %v", err)
		}
	})

	// ── الإعدادات ──
	rt.Handle("GET /api/v1/purchasing/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		reply(w, err, 200, c)
	})
	rt.Handle("PUT /api/v1/purchasing/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var c Config
		if decode(w, r, &c) {
			reply(w, s.SetConfig(r.Context(), actor(r), c), 200, ok)
		}
	})
}
