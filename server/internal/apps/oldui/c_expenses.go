package oldui

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/finance"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// المصاريف (مصاريفي + مراجعة المحاسب) ← مصاريف v2 (finance ٣): الإيصال والنوع إجباريين (قرار دازاي: نضيفهن بالفورم القديم).
// الحالات: مرفوع/راجع للموظف/بالموافقة = PENDING، معتمد = APPROVED، مرفوض/مسحوب = REJECTED (والسبب وياه).
// الحجز بالقديم ينكتب بالوصف (v2 ما يربط المصروف بحجز).

type v2Expense struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Account     string    `json:"account"`
	Type        string    `json:"type"`
	Amount      int64     `json:"amount"`
	Description string    `json:"description"`
	SpentOn     time.Time `json:"spentOn"`
	Status      string    `json:"status"`
	Reason      *string   `json:"reason"`
	CreatedAt   time.Time `json:"createdAt"`
}

var expStatusOld = map[string]string{"submitted": "PENDING", "returned": "PENDING", "approval": "PENDING", "approved": "APPROVED", "rejected": "REJECTED", "withdrawn": "REJECTED"}

func expenseOld(e v2Expense, empID string) map[string]any {
	return map[string]any{"id": e.ID, "code": e.Code, "employeeId": empID, "employee": map[string]any{"id": empID, "name": e.Account, "position": nil},
		"amount": e.Amount, "description": e.Description, "status": expStatusOld[e.Status], "v2Status": e.Status, "reason": e.Reason, "type": e.Type,
		"createdAt": e.CreatedAt, "bookingId": nil}
}

// fwdMultipart ينادي مسار v2 اللي ياخذ ملف (multipart) — نفس الشخص ونفس السياق مثل fwd.
func (s *Service) fwdMultipart(r *http.Request, path string, fields map[string]string, fileField, name string, data []byte) (int, []byte) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile(fileField, name)
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf).WithContext(r.Context())
	req.RemoteAddr = r.RemoteAddr
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.rt.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (s *Service) mountExpenses() {
	s.handle("GET /api/v1/old/expense-types", finance.ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		// قائمة الأنواع الفعالة (بيانات مرجعية للفورم)
		rows, err := s.DB.QueryContext(r.Context(), `SELECT id::text, name_ar FROM settings_items WHERE kind = 'expense_types' AND active ORDER BY sort_order, name_ar`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]string{}
		for rows.Next() {
			var id, n string
			if err := rows.Scan(&id, &n); err != nil {
				httpx.Fail(w, err)
				return
			}
			out = append(out, map[string]string{"id": id, "name": n})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/expenses", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		me := core.ActorFrom(r.Context()).ID
		emp := r.URL.Query().Get("employeeId")
		path := "/api/v1/me/expenses"
		if emp == "" || emp != me {
			if c, _ := s.fwd(r, "GET", "/api/v1/finance/expenses?status=all", nil); c == 200 {
				path = "/api/v1/finance/expenses?status=all"
			} else if emp != "" {
				httpx.Error(w, 404, "مو موجود")
				return
			}
		}
		var es []v2Expense
		if !s.getList(w, r, path, &es) {
			return
		}
		ids := map[string]string{}
		if path != "/api/v1/me/expenses" {
			// رقم الموظف لكل مصروف (المحاسب يفلتر بالموظف بالقديم)
			rows, err := s.DB.QueryContext(r.Context(), `SELECT id::text, account_id::text FROM expenses`)
			if err != nil {
				httpx.Fail(w, err)
				return
			}
			for rows.Next() {
				var a, b string
				if rows.Scan(&a, &b) == nil {
					ids[a] = b
				}
			}
			rows.Close()
		}
		out := []map[string]any{}
		for _, e := range es {
			acc := me
			if path != "/api/v1/me/expenses" {
				acc = ids[e.ID]
				if emp != "" && acc != emp {
					continue
				}
			}
			out = append(out, expenseOld(e, acc))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/expenses", finance.ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		img, _, ok := photoBytes(str(in, "receiptImage"))
		if !ok {
			httpx.Error(w, 400, "صورة الإيصال إجبارية")
			return
		}
		desc := strings.TrimSpace(str(in, "description"))
		if b := str(in, "bookingId"); b != "" {
			var code string
			if s.DB.QueryRowContext(r.Context(), `SELECT code FROM bookings WHERE id::text = $1`, b).Scan(&code) == nil {
				desc = strings.TrimSpace(desc + " — حجز " + code)
			}
		}
		amt, _ := num(in, "amount")
		day := str(in, "spentOn")
		if day == "" {
			day = time.Now().In(baghdad).Format("2006-01-02")
		}
		code, body := s.fwdMultipart(r, "/api/v1/me/expenses", map[string]string{"typeId": str(in, "typeId"), "amount": strconv.FormatInt(int64(amt), 10),
			"description": desc, "spentOn": day}, "receipt", "receipt.jpg", img)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		w.Write(body)
	})
	s.handle("PUT /api/v1/old/expenses/{id}/status", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		body := map[string]any{"ok": true}
		switch str(in, "status") {
		case "APPROVED":
		case "REJECTED":
			reason := strings.TrimSpace(str(in, "reason"))
			if reason == "" {
				reason = "رجّعه المحاسب — راجعه"
			}
			body = map[string]any{"ok": false, "reason": reason}
		default:
			httpx.Error(w, 400, "الحالة مو معروفة")
			return
		}
		if !s.get(w, r, "POST", "/api/v1/finance/expenses/"+url.PathEscape(r.PathValue("id"))+"/check", body, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
