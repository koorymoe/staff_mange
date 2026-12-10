package oldui

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"alamani/internal/apps/quality"
	"alamani/internal/platform/httpx"
)

// الشكاوى (مكتب الجودة وتسجيل شكوى) ← quality بـv2.
//   - القائمة: اللي عنده «يشوف كل الشكاوى» ياخذها كلها، وغيره ياخذ اللي سجّلها هو (نفس v2).
//   - المعالجة بخطوات v2: اتصال ← تمت المعالجة ← إغلاق (أو «ما يرد» يسدّها). التحويل لغيره بسبب.
//   - «ما رد» بالقديم (عدّاد ٣ محاولات): بـv2 = ملاحظة على الشكوى؛ والسدّ = خطوة «ما يرد».
//   - تقييم الزبون (نجوم) ما ينخزن بالشكوى بـv2 — ينكتب بالملاحظة.

var complaintStatus = map[string]string{"new": "NEW", "in_progress": "IN_PROGRESS", "handled": "RESOLVED", "closed": "CLOSED"}

var complaintTypeAr = map[string]string{"DELAY": "تأخير بالتنفيذ", "DISORGANIZED": "عمل غير منظم", "TECHNICAL": "مشكلة فنية",
	"EXECUTION_ERROR": "خطأ تنفيذي", "INCOMPLETE": "لم يتم إكمال العمل", "OTHER": "أخرى"}

func complaintOld(c quality.Complaint) map[string]any {
	ref := func(id, name *string) any {
		if id == nil {
			return nil
		}
		n := ""
		if name != nil {
			n = *name
		}
		return map[string]any{"id": *id, "name": n}
	}
	typ := "OTHER"
	if c.Category != nil {
		for k, v := range complaintTypeAr {
			if v == *c.Category {
				typ = k
			}
		}
	}
	var resolution any
	for _, e := range c.Events {
		if e.Event == "handled" && e.Note != nil {
			resolution = *e.Note
		}
	}
	return map[string]any{"id": c.ID, "isVip": c.VIP, "vipNote": nil, "customerId": c.CustomerID,
		"customer": map[string]any{"id": c.CustomerID, "name": c.CustomerName, "phone": ""}, "bookingId": c.BookingRef, "type": typ,
		"description": c.Description, "status": complaintStatus[c.Status], "createdByEmployeeId": "", "createdByEmployee": map[string]any{"id": "", "name": c.CreatedBy},
		"assignedToEmployeeId": c.AssigneeID, "assignedToEmployee": ref(c.AssigneeID, c.Assignee), "relatedEmployee": ref(c.EmployeeID, c.Employee),
		"resolution": resolution, "contactedAt": c.FirstContactAt, "customerRating": nil, "auditVerdict": nil, "auditNote": nil, "auditedAt": nil,
		"auditedBy": nil, "contactedByName": nil, "noAnswerCount": 0, "createdAt": c.CreatedAt, "updatedAt": c.CreatedAt, "code": c.Code,
		"categoryLabel": c.Category, "closedAt": c.ClosedAt}
}

func (s *Service) oneComplaint(w http.ResponseWriter, r *http.Request, id string) {
	var c quality.Complaint
	if s.get(w, r, "GET", "/api/v1/complaints/"+url.PathEscape(id), nil, &c) {
		httpx.JSON(w, 200, complaintOld(c))
	}
}

func (s *Service) mountComplaints() {
	s.handle("GET /api/v1/old/complaints", quality.ActReport, func(w http.ResponseWriter, r *http.Request) {
		var l []quality.Complaint
		path := "/api/v1/complaints"
		if c, _ := s.fwd(r, "GET", path, nil); c == 404 {
			path = "/api/v1/me/complaints"
		}
		if !s.get(w, r, "GET", path, nil, &l) {
			return
		}
		open := r.URL.Query().Get("open") == "1"
		out := []map[string]any{}
		for _, c := range l {
			if open && c.Status == "closed" {
				continue
			}
			out = append(out, complaintOld(c))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/complaints", quality.ActReport, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		// النوع القديم ← نوع v2 بنفس الاسم (قائمة complaint_types — بيانات مرجعية)
		cat := ""
		if t, _ := in["type"].(string); complaintTypeAr[t] != "" {
			_ = s.DB.QueryRowContext(r.Context(), `SELECT id FROM settings_items WHERE kind = 'complaint_types' AND active AND name_ar = $1 ORDER BY sort_order LIMIT 1`, complaintTypeAr[t]).Scan(&cat)
		}
		body := map[string]any{"customerId": in["customerId"], "categoryId": cat, "description": in["description"]}
		if b, _ := in["bookingId"].(string); b != "" {
			body["bookingRef"] = b
		}
		if e, _ := in["relatedEmployeeId"].(string); e != "" {
			body["employeeId"] = e
		}
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", "/api/v1/me/complaints", body, &res) {
			return
		}
		httpx.JSON(w, 201, map[string]any{"id": res.ID, "status": "NEW", "createdAt": time.Now().UTC()})
	})
	act := func(w http.ResponseWriter, r *http.Request, step, note string) {
		id := r.PathValue("id")
		if s.get(w, r, "POST", "/api/v1/complaints/"+url.PathEscape(id)+"/act", map[string]any{"step": step, "note": note}, nil) {
			s.oneComplaint(w, r, id)
		}
	}
	s.handle("PUT /api/v1/old/complaints/{id}/contact", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		if c, _ := in["contacted"].(bool); !c {
			httpx.Error(w, 400, "الاتصال ينسجل مرة وحدة وما ينشال")
			return
		}
		note := "اتصلت بالزبون"
		if rt, ok := in["rating"].(float64); ok && rt > 0 {
			note += " — تقييمه " + map[int]string{1: "١", 2: "٢", 3: "٣", 4: "٤", 5: "٥"}[int(rt)] + " من ٥"
		}
		act(w, r, "contact", note)
	})
	s.handle("PUT /api/v1/old/complaints/{id}/no-answer", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		act(w, r, "note", "اتصلنا والزبون ما رد")
	})
	s.handle("PUT /api/v1/old/complaints/{id}/no-answer-close", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		act(w, r, "no_answer", "الزبون ما يرد")
	})
	s.handle("PUT /api/v1/old/complaints/{id}/notes", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		n, _ := readBody(r)["notes"].(string)
		act(w, r, "note", n)
	})
	s.handle("PUT /api/v1/old/complaints/{id}/resolve", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		n, _ := readBody(r)["resolution"].(string)
		act(w, r, "handled", n)
	})
	s.handle("PUT /api/v1/old/complaints/{id}", quality.ActHandle, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		id := r.PathValue("id")
		if to, _ := in["assignedToEmployeeId"].(string); to != "" {
			if !s.get(w, r, "POST", "/api/v1/complaints/"+url.PathEscape(id)+"/assign", map[string]any{"to": to, "reason": "تحويل من مكتب الجودة"}, nil) {
				return
			}
			s.oneComplaint(w, r, id)
			return
		}
		switch st, _ := in["status"].(string); st {
		case "CLOSED":
			act(w, r, "close", "الزبون راضي")
		case "IN_PROGRESS":
			act(w, r, "reopen", "الزبون مو راضي")
		case "RESOLVED":
			act(w, r, "handled", "")
		default:
			httpx.Error(w, 400, "الحالة مو معروفة")
		}
	})
	s.handle("GET /api/v1/old/complaints/{id}/events", quality.ActView, func(w http.ResponseWriter, r *http.Request) {
		var c quality.Complaint
		if !s.get(w, r, "GET", "/api/v1/complaints/"+url.PathEscape(r.PathValue("id")), nil, &c) {
			return
		}
		kinds := map[string]string{"contact": "CONTACTED", "note": "NOTED", "handled": "RESOLVED", "assigned": "ASSIGNED", "created": "CREATED"}
		out := []map[string]any{}
		for i, e := range c.Events {
			k := kinds[e.Event]
			if k == "" {
				k = "NOTED"
			}
			out = append(out, map[string]any{"id": c.ID + "-" + strconv.Itoa(i), "complaintId": c.ID, "kind": k, "detail": e.Note, "byName": e.Actor, "createdAt": e.At})
		}
		httpx.JSON(w, 200, out)
	})
}
