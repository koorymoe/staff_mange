package oldui

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"alamani/internal/platform/httpx"
)

// الموردين بالشاشة القديمة ← موردين v2 (purchasing): نوعين، كل نوع بصلاحيته.
// «موردين الشركة» = company · «موردين التقنيين» = technician. الحذف = إيقاف بسبب (ماكو حذف).
// اللي مو بـv2: التخصصات، تقييم النجوم الحر (التقييم صار من طلب الشراء بعد «تم»)، وتخصيص المورد لكل تقني.

type v2Supplier struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	NameAr       string     `json:"nameAr"`
	Phone        *string    `json:"phone"`
	Contact      *string    `json:"contact"`
	Address      *string    `json:"address"`
	Notes        *string    `json:"notes"`
	Status       string     `json:"status"`
	Rating       *float64   `json:"rating"`
	Ratings      int        `json:"ratings"`
	LastPurchase *time.Time `json:"lastPurchase"`
	LastContact  *time.Time `json:"lastContact"`
	CreatedAt    time.Time  `json:"createdAt"`
}

const (
	supCompany = "/api/v1/purchasing/suppliers/company"
	supTech    = "/api/v1/purchasing/suppliers/technician"
)

func sval(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func supplierOld(v v2Supplier) map[string]any {
	avg := 0.0
	if v.Rating != nil {
		avg = *v.Rating
	}
	return map[string]any{
		"id": v.ID, "companyName": v.NameAr, "ownerName": sval(v.Contact), "phone": sval(v.Phone),
		"address": v.Address, "locationUrl": nil, "lat": nil, "lng": nil,
		"isCompetitor": false, "isMaterialSupplier": v.Kind == "company", "isContractor": false, "traderTypes": []string{},
		"notes": v.Notes, "specialties": []any{}, "avgRating": avg, "ratingCount": v.Ratings, "ratings": []any{},
		"status": v.Status,
	}
}

func techSupplierOld(v v2Supplier) map[string]any {
	return map[string]any{
		"id": v.ID, "companyName": v.NameAr, "ownerName": v.Contact, "phone": sval(v.Phone), "address": v.Address,
		"locationUrl": nil, "specialty": nil, "notes": v.Notes, "createdBy": nil, "createdAt": v.CreatedAt, "assignedTo": []string{},
	}
}

// supplierBody يترجم فورم القديم لـSupplierIn (الحقول اللي مو بـv2 تنضاف للملاحظات حتى ما تضيع).
func supplierBody(in map[string]any) map[string]any {
	notes := strings.TrimSpace(str(in, "notes"))
	var extra []string
	if sp := strings.TrimSpace(str(in, "specialty")); sp != "" {
		extra = append(extra, "يبيع: "+sp)
	}
	if u := strings.TrimSpace(str(in, "locationUrl")); u != "" {
		extra = append(extra, "الموقع: "+u)
	}
	if len(extra) > 0 && !strings.Contains(notes, extra[0]) {
		notes = strings.TrimSpace(notes + "\n" + strings.Join(extra, "\n"))
	}
	return map[string]any{"nameAr": str(in, "companyName"), "contact": str(in, "ownerName"), "phone": str(in, "phone"),
		"address": str(in, "address"), "notes": notes}
}

func (s *Service) mountSuppliers() {
	// /suppliers: مدير موردين الشركة ياخذ القائمة كلها، ومسؤول المشتريات ياخذ الفعالين (قائمة الاختيار).
	s.handle("GET /api/v1/old/suppliers", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var vs []v2Supplier
		if !s.getList(w, r, s.pick(r, supCompany, "/api/v1/purchasing/supplier-options"), &vs) {
			return
		}
		out := []map[string]any{}
		for _, v := range vs {
			if v.Kind == "technician" {
				continue
			}
			out = append(out, supplierOld(v))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/suppliers", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", supCompany, supplierBody(readBody(r)))
	})
	s.handle("PUT /api/v1/old/suppliers/{id}", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "PUT", supCompany+"/"+url.PathEscape(r.PathValue("id")), supplierBody(readBody(r)))
	})
	s.handle("DELETE /api/v1/old/suppliers/{id}", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", supCompany+"/"+url.PathEscape(r.PathValue("id"))+"/active", map[string]any{"active": false, "reason": "أوقفه من شاشة الموردين"})
	})
	s.handle("POST /api/v1/old/suppliers/{id}/rate", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, supCompany) {
			return
		}
		httpx.Error(w, 400, "تقييم المورد صار من طلب الشراء بعد «تم» (السعر والجودة والسرعة والالتزام والتعامل)")
	})
	s.handle("GET /api/v1/old/suppliers/specialties", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, supCompany) {
			return
		}
		httpx.JSON(w, 200, []any{})
	})
	s.handle("POST /api/v1/old/suppliers/specialties", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, supCompany) {
			return
		}
		httpx.Error(w, 400, "التخصصات ما صارت قائمة بالنظام الجديد — اكتب شنو يبيع بالملاحظات")
	})
	s.handle("GET /api/v1/old/suppliers/scores", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, supCompany) {
			return
		}
		rows, err := s.DB.QueryContext(r.Context(), `SELECT s.id::text, count(r.*),
				COALESCE(round(avg(r.price), 1), 0), COALESCE(round(avg(r.quality), 1), 0), COALESCE(round(avg(r.speed), 1), 0),
				COALESCE(round(avg(r.commitment), 1), 0), COALESCE(round(avg(r.dealing), 1), 0)
			FROM suppliers s JOIN supplier_ratings r ON r.supplier_id = s.id WHERE s.kind = 'company' GROUP BY s.id`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id string
			var n int
			var p, q, sp, c, d float64
			if err := rows.Scan(&id, &n, &p, &q, &sp, &c, &d); err != nil {
				httpx.Fail(w, err)
				return
			}
			out = append(out, map[string]any{"supplierId": id, "n": n, "price": p, "quality": q, "speed": sp, "punctuality": c, "dealing": d, "alerts": 0})
		}
		if err := rows.Err(); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, out)
	})

	// ── موردين التقنيين ──
	s.handle("GET /api/v1/old/tech-suppliers/can", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		c, _ := s.fwd(r, "GET", supTech, nil)
		httpx.JSON(w, 200, map[string]bool{"can": c == 200})
	})
	s.handle("GET /api/v1/old/tech-suppliers/mine", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		if c, _ := s.fwd(r, "GET", supTech, nil); c == 200 {
			var vs []v2Supplier
			if !s.getList(w, r, supTech, &vs) {
				return
			}
			for _, v := range vs {
				if v.Status == "active" {
					out = append(out, techSupplierOld(v))
				}
			}
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/tech-suppliers", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var vs []v2Supplier
		if !s.getList(w, r, supTech, &vs) {
			return
		}
		out := []map[string]any{}
		for _, v := range vs {
			if v.Status != "stopped" && v.Status != "rejected" {
				out = append(out, techSupplierOld(v))
			}
		}
		httpx.JSON(w, 200, map[string]any{"suppliers": out, "people": []any{}})
	})
	s.handle("POST /api/v1/old/tech-suppliers", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", supTech, supplierBody(readBody(r)), &res) {
			return
		}
		httpx.JSON(w, 201, map[string]string{"id": res.ID, "message": "انضاف — ينتظر الموافقة قبل ما يصير فعّال"})
	})
	s.handle("DELETE /api/v1/old/tech-suppliers/{id}", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.get(w, r, "POST", supTech+"/"+url.PathEscape(r.PathValue("id"))+"/active", map[string]any{"active": false, "reason": "أوقفه من شاشة موردين التقنيين"}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	s.handle("PUT /api/v1/old/tech-suppliers/access/{employee}", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, supTech) {
			return
		}
		httpx.Error(w, 400, "بالنظام الجديد موردين التقنيين يشوفهم ماسك صلاحيتهم — ماكو تخصيص لكل تقني")
	})

	// ── العلاقات: آخر تواصل وآخر شراء لكل مورد يشوفه الشخص ──
	s.handle("GET /api/v1/old/supplier-relations", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		const days = 30 // حد القديم الافتراضي — v2 ما بيه إعداد إله
		rows := []map[string]any{}
		seen := false
		for _, k := range []struct{ path, old string }{{supCompany, "PROC"}, {supTech, "TECH"}} {
			if c, _ := s.fwd(r, "GET", k.path, nil); c != 200 {
				continue
			}
			seen = true
			var vs []v2Supplier
			if !s.getList(w, r, k.path, &vs) {
				return
			}
			for _, v := range vs {
				if v.Status == "stopped" || v.Status == "rejected" {
					continue
				}
				var c90, b90 int
				if err := s.DB.QueryRowContext(r.Context(), `SELECT
						(SELECT count(*) FROM supplier_contacts WHERE supplier_id::text = $1 AND at > now() - interval '90 days'),
						(SELECT count(*) FROM material_lines WHERE provided_supplier::text = $1 AND done AND done_at > now() - interval '90 days')`, v.ID).Scan(&c90, &b90); err != nil {
					httpx.Fail(w, err)
					return
				}
				last := v.LastContact
				if v.LastPurchase != nil && (last == nil || v.LastPurchase.After(*last)) {
					last = v.LastPurchase
				}
				var since any
				overdue := true
				if last != nil {
					d := int(time.Since(*last).Hours() / 24)
					since, overdue = d, d > days
				}
				rows = append(rows, map[string]any{"kind": k.old, "id": v.ID, "name": v.NameAr, "phone": v.Phone, "specialty": nil,
					"lastContactAt": v.LastContact, "lastContact": nil, "lastContactBy": nil,
					"lastBuyAt": v.LastPurchase, "lastBuy": nil, "contacts90": c90, "buys90": b90, "daysSince": since, "overdue": overdue})
			}
		}
		if !seen {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		httpx.JSON(w, 200, map[string]any{"rows": rows, "contactDays": days, "kinds": map[string]string{"CALL": "📞 اتصال", "VISIT": "🚶 زيارة", "MESSAGE": "💬 رسالة"}})
	})
	kindPath := func(k string) string {
		if k == "TECH" {
			return supTech
		}
		return supCompany
	}
	s.handle("GET /api/v1/old/supplier-relations/{kind}/{id}/timeline", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var cs []struct {
			Note string    `json:"note"`
			By   string    `json:"by"`
			At   time.Time `json:"at"`
		}
		if !s.getList(w, r, kindPath(r.PathValue("kind"))+"/"+url.PathEscape(r.PathValue("id"))+"/contacts", &cs) {
			return
		}
		out := []map[string]any{}
		for _, c := range cs {
			out = append(out, map[string]any{"at": c.At, "type": "NOTE", "text": c.Note, "by": c.By})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/supplier-relations/{kind}/{id}/contact", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		note := strings.TrimSpace(str(in, "note"))
		if lbl := map[string]string{"CALL": "اتصال", "VISIT": "زيارة", "MESSAGE": "رسالة"}[str(in, "type")]; lbl != "" {
			note = strings.TrimSpace(lbl + ": " + note)
		}
		if !s.get(w, r, "POST", kindPath(r.PathValue("kind"))+"/"+url.PathEscape(r.PathValue("id"))+"/contacts", map[string]any{"note": note}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	s.handle("PUT /api/v1/old/supplier-relations/policy", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(nil, r, supCompany) && !s.needs(w, r, supTech) {
			return
		}
		httpx.Error(w, 400, "حد التذكير مو إعداد بالنظام الجديد بعد")
	})
}

// needs: المسار اللي يرد رسالة بلا ما ينادي v2 يتأكد أول إن الشخص يفتح مسار v2 المقابل — وإلا 404 (القاعدة ٢).
// w = nil يعني «افحص بس» بلا رد.
func (s *Service) needs(w http.ResponseWriter, r *http.Request, path string) bool {
	if c, _ := s.fwd(r, "GET", path, nil); c == 200 {
		return true
	}
	if w != nil {
		httpx.Error(w, 404, "مو موجود")
	}
	return false
}
