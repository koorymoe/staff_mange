package oldui

import (
	"bytes"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"alamani/internal/apps/tools"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// عهدة الأدوات (صفحة «عهدة الأدوات» القديمة) ← تطبيق tools بـv2.
// الفروقات المقصودة:
//   - وقت الأخذ = وقت الضغط الحقيقي (v2) — وقت الأخذ اللي يكتبه الموظف بالقديم ما ينحسب (لا تقرّب ولا تخمّن).
//   - القديم ما بيه «وقت إرجاع»؛ v2 يطلبه، فنحطه أقصى حد يقبله v2 (٥٩ يوم) حتى ما تطلع عهدة «متأخرة» غلط.
//   - المسؤول ما يسجّل عهدة باسم غيره (v2 يسجلها على اللي ياخذها بنفسه) — يطلع له سبب واضح.

type oldCustody struct {
	ID                string  `json:"id"`
	ToolID            string  `json:"toolId"`
	ToolName          string  `json:"toolName"`
	EmployeeID        string  `json:"employeeId"`
	EmployeeName      string  `json:"employeeName"`
	TakenAt           *string `json:"takenAt"`
	SelfCheckout      bool    `json:"selfCheckout"`
	ByName            *string `json:"byName"`
	ReturnRequestedAt *string `json:"returnRequestedAt"`
	ReturnPhoto       *string `json:"returnPhoto"`
	ReturnNote        *string `json:"returnNote"`
	VerifyNote        *string `json:"verifyNote"`
}

func custodyOld(c tools.Custody) oldCustody {
	t := c.TakenAt.Format(time.RFC3339)
	o := oldCustody{ID: c.ID, ToolID: c.ToolID, ToolName: c.Tool, EmployeeID: c.AccountID, EmployeeName: c.Account, TakenAt: &t, SelfCheckout: true}
	if c.Status == "returning" && c.ReturnedAt != nil {
		r := c.ReturnedAt.Format(time.RFC3339)
		o.ReturnRequestedAt = &r
	}
	return o
}

func (s *Service) toolsResp(w http.ResponseWriter, r *http.Request, code int) {
	var m tools.Mine
	if !s.get(w, r, "GET", "/api/v1/me/tools", nil, &m) {
		return
	}
	out := map[string]any{"mine": []oldCustody{}, "tools": []map[string]any{}, "canManage": false}
	mine := []oldCustody{}
	for _, c := range m.Custody {
		if c.Status != "returned" {
			mine = append(mine, custodyOld(c))
		}
	}
	out["mine"] = mine
	ts := []map[string]any{}
	for _, t := range m.StoreTools {
		ts = append(ts, map[string]any{"id": t.ID, "name": t.NameAr, "available": t.InStore})
	}
	out["tools"] = ts
	// المخزن: يطلع بس لمن عنده فعل المخزن بـv2 (الراوتر يفحص)
	if c, b := s.fwd(r, "GET", "/api/v1/tools/store", nil); c == 200 {
		var st struct {
			Custody []tools.Custody `json:"custody"`
		}
		if jsonUnmarshal(b, &st) == nil {
			all := []oldCustody{}
			for _, c := range st.Custody {
				all = append(all, custodyOld(c))
			}
			out["canManage"] = true
			out["all"] = all
		}
	}
	httpx.JSON(w, code, out)
}

// photoBytes يفك الصورة القديمة (data URL من المتصفح). رابط ملف قديم ما ينقبل — v2 يحفظ الصورة بنفسه.
func photoBytes(p string) ([]byte, string, bool) {
	i := strings.Index(p, ";base64,")
	if !strings.HasPrefix(p, "data:image/") || i < 0 {
		return nil, "", false
	}
	b, err := base64.StdEncoding.DecodeString(p[i+8:])
	if err != nil || len(b) == 0 {
		return nil, "", false
	}
	ext := strings.TrimPrefix(p[len("data:"):i], "image/")
	return b, "return." + ext, true
}

func (s *Service) mountTools() {
	s.handle("GET /api/v1/old/tool-custody", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		s.toolsResp(w, r, 200)
	})
	s.handle("POST /api/v1/old/tool-custody/take", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		a := core.ActorFrom(r.Context())
		if e, _ := in["employeeId"].(string); e != "" && e != a.ID {
			httpx.Error(w, 400, "العهدة تنسجل على اللي ياخذ الأداة بنفسه — خلّي الموظف يسجلها من صفحته")
			return
		}
		tool, _ := in["toolId"].(string)
		due := time.Now().AddDate(0, 0, 59).UTC().Format(time.RFC3339)
		if !s.get(w, r, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": tool, "due": due}, nil) {
			return
		}
		s.toolsResp(w, r, 200)
	})
	s.handle("POST /api/v1/old/tool-custody/{id}/return", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		p, _ := in["photo"].(string)
		img, name, ok := photoBytes(p)
		if !ok {
			httpx.Error(w, 400, "صورة الأداة ناقصة")
			return
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", name)
		fw.Write(img)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/tools/custody/"+r.PathValue("id")+"/return", &buf).WithContext(r.Context())
		req.RemoteAddr = r.RemoteAddr
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		s.rt.ServeHTTP(rec, req)
		if rec.Code < 200 || rec.Code > 299 {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(rec.Code)
			w.Write(rec.Body.Bytes())
			return
		}
		s.toolsResp(w, r, 200)
	})
	s.handle("POST /api/v1/old/tool-custody/{id}/verify", tools.ActStore, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		ok, _ := in["ok"].(bool)
		note, _ := in["note"].(string)
		if !s.get(w, r, "POST", "/api/v1/tools/custody/"+r.PathValue("id")+"/verify", map[string]any{"ok": ok, "reason": note}, nil) {
			return
		}
		s.toolsResp(w, r, 200)
	})
}
