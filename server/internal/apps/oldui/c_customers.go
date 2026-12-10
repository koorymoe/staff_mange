package oldui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"alamani/internal/apps/customers"
	"alamani/internal/platform/httpx"
)

// الزبائن بشكل القديم: {id, code, customerCode, name, phone, location, ...}. الإضافة والتعديل بقواعد v2
// (الاسم الرباعي، الهاتف، العنوان المقسّم) — رسالة v2 توصل للشاشة القديمة كما هي.
func oldCustomer(c map[string]any) map[string]any {
	addr, _ := c["address"].(map[string]any)
	loc := any(nil)
	if addr != nil && str(addr, "text") != "" {
		loc = addr["text"]
	}
	codeNum := 0
	if code := str(c, "code"); code != "" {
		if i := strings.LastIndexAny(code, "-"); i >= 0 {
			codeNum, _ = strconv.Atoi(code[i+1:])
		}
	}
	return map[string]any{"id": c["id"], "code": c["code"], "customerCode": codeNum, "name": c["name"], "phone": c["phone"],
		"location": loc, "mapLatitude": nil, "mapLongitude": nil, "services": []string{}, "createdAt": c["createdAt"],
		"locationUrl": nil, "position": c["vipTitle"], "falseClaimCount": 0}
}

func mountCustomers(s *Service) {
	list := func(w http.ResponseWriter, r *http.Request, q string, limit int) ([]map[string]any, bool) {
		out := []map[string]any{}
		for off := 0; ; off += 100 {
			var p struct {
				List []map[string]any `json:"list"`
			}
			if !s.get(w, r, "GET", "/api/v1/customers?q="+url.QueryEscape(q)+"&offset="+strconv.Itoa(off), nil, &p) {
				return nil, false
			}
			for _, c := range p.List {
				out = append(out, oldCustomer(c))
			}
			if len(p.List) < 100 || (limit > 0 && len(out) >= limit) || off >= 5000 {
				break
			}
		}
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return out, true
	}
	s.handle("GET /api/v1/old/customers", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if l, ok := list(w, r, r.URL.Query().Get("search"), limit); ok {
			httpx.JSON(w, 200, l)
		}
	})
	s.handle("GET /api/v1/old/customers/lookup", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		phone := strings.TrimSpace(r.URL.Query().Get("phone"))
		if phone == "" {
			httpx.JSON(w, 200, nil)
			return
		}
		l, ok := list(w, r, phone, 5)
		if !ok {
			return
		}
		for _, c := range l {
			if c["phone"] == phone {
				httpx.JSON(w, 200, c)
				return
			}
		}
		httpx.JSON(w, 200, nil)
	})
	s.handle("GET /api/v1/old/customers/{id}", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		var c map[string]any
		if s.get(w, r, "GET", "/api/v1/customers/"+url.PathEscape(r.PathValue("id")), nil, &c) {
			httpx.JSON(w, 200, oldCustomer(c))
		}
	})
	save := func(w http.ResponseWriter, r *http.Request, method, path string, status int) {
		in := readBody(r)
		name, _ := in["name"].(string)
		phone, _ := in["phone"].(string)
		loc, _ := in["location"].(string)
		body := map[string]any{"kind": "person", "name": name, "phone": phone, "address": map[string]any{"text": loc}}
		if method == "PUT" { // التعديل: العنوان المقسّم يبقى مثل ما هو، والنص بس يتبدّل
			var cur map[string]any
			if !s.get(w, r, "GET", path, nil, &cur) {
				return
			}
			if a, ok := cur["address"].(map[string]any); ok {
				a["text"] = loc
				body["address"] = a
			}
			delete(body, "kind")
			for _, k := range []string{"contactName", "phone2", "notes"} {
				if v, ok := cur[k].(string); ok {
					body[k] = v
				}
			}
		}
		code, b := s.fwd(r, method, path, body)
		if code != 200 && code != 201 {
			w.Header().Set("Content-Type", "application/json; charset=utf-8") // نفس رد v2 (الرسالة والرقم)
			w.WriteHeader(code)
			w.Write(b)
			return
		}
		var c map[string]any
		if json.Unmarshal(b, &c) != nil {
			httpx.JSON(w, status, map[string]bool{"ok": true})
			return
		}
		out := oldCustomer(c)
		out["existed"] = false
		httpx.JSON(w, status, out)
	}
	s.handle("POST /api/v1/old/customers", customers.ActManage, func(w http.ResponseWriter, r *http.Request) {
		save(w, r, "POST", "/api/v1/customers", 201)
	})
	s.handle("PUT /api/v1/old/customers/{id}", customers.ActManage, func(w http.ResponseWriter, r *http.Request) {
		save(w, r, "PUT", "/api/v1/customers/"+url.PathEscape(r.PathValue("id")), 200)
	})
}
