package oldui

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ فاتورة الليدر = إفادة (قرار دازاي 12-10: «تبقى الشاشة كإفادة للمحاسب») ═══
//
// الليدر يعبّي نفس الفورم القديم (المنظومات، البنود، الارتفاع، التسليك، المواد، الخصم، المجاني)، والكلفة بنفس
// معادلة القديم (leader_cost.go) بأسعار بنود v2. الإفادة تنحفظ بـoldui_leader_statements والمحاسب يشوفها ويا تدقيق v2:
// الحكم (مطابق/غير مطابق/خطأ سعر) والاعتماد برقم الفاتورة يروحون لـfinance (مو للإفادة).

func init() {
	settings.RegisterList(settings.List{Kind: "free_work_reasons", App: "oldui", LabelAr: "أسباب الشغل المجاني (فاتورة الليدر)"})
}

// leaderCatalog كتالوج المنظومات: التركيب والبرمجة من بنود v2 بالوحدة (السعر الساري اليوم)، ومعاملات التسليك من أرشيف القديم.
// بند مستورد من غير كتالوج الليدر (خيارات الخدمة، الديكور، الشبكات) ما يطلع هنا.
func (s *Service) leaderCatalog(ctx context.Context) ([]catalogRow, error) {
	out := []catalogRow{}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id::text, s.name_ar, i.name_ar, COALESCE(m.data->>'category', 'install'), (p.params->>'amount')::numeric, i.created_at
		FROM service_price_items i JOIN services s ON s.id = i.service_id AND s.active
		JOIN service_prices p ON p.item_id = i.id AND p.valid_from <= now()::date AND (p.valid_to IS NULL OR p.valid_to >= now()::date)
		LEFT JOIN legacy_map m ON m.new_table = 'service_price_items' AND m.new_id = i.id::text
		WHERE i.active AND i.mode = 'per_unit' AND (m.new_id IS NULL OR m.data->>'category' IN ('install', 'programming'))
		ORDER BY s.sort_order, s.name_ar, i.sort_order, i.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c catalogRow
		var at time.Time
		if err := rows.Scan(&c.ID, &c.SystemName, &c.ItemName, &c.Category, &c.Value, &at); err != nil {
			return nil, err
		}
		c.CreatedAt = at.Format(time.RFC3339)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// معاملات التسليك (أرشيف): details نص JSON بالقديم
	wr, err := s.DB.QueryContext(ctx, `SELECT old_id, data->>'label', COALESCE(data->>'price', ''), COALESCE(data->>'details', ''), updated_at
		FROM legacy_records WHERE entity = 'service_prices_old' AND data->>'table' = 'SystemPriceCatalog' AND NOT (data ? 'moved_live')
		AND lower(COALESCE(data->>'active', 'true')) IN ('true', 't', '1', 'yes')`)
	if err != nil {
		return nil, err
	}
	defer wr.Close()
	for wr.Next() {
		var id, label, price, det string
		var at time.Time
		if err := wr.Scan(&id, &label, &price, &det, &at); err != nil {
			return nil, err
		}
		var d struct {
			SystemName string `json:"systemName"`
			Category   string `json:"category"`
		}
		if json.Unmarshal([]byte(det), &d) != nil || d.Category != "wiring" {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(price), 64)
		if err != nil || v <= 0 || v > 10 {
			continue // معامل مو معقول = ما نخمّن
		}
		out = append(out, catalogRow{ID: "old:" + id, SystemName: strings.TrimSpace(d.SystemName), ItemName: strings.TrimSpace(label), Category: "wiring", Value: v, CreatedAt: at.Format(time.RFC3339)})
	}
	return out, wr.Err()
}

type matLine struct {
	MaterialCode  string  `json:"materialCode,omitempty"`
	Name          string  `json:"name,omitempty"`
	Quantity      float64 `json:"quantity"`
	UnitPrice     float64 `json:"unitPrice,omitempty"`
	ProfitPerUnit float64 `json:"profitPerUnit,omitempty"`
}

type leaderIn struct {
	BookingID       string     `json:"bookingId"`
	CustomerName    string     `json:"customerName"`
	CustomerPhone   string     `json:"customerPhone"`
	CustomerAddress string     `json:"customerAddress"`
	Systems         []string   `json:"systems"`
	Items           []costItem `json:"items"`
	Materials       []matLine  `json:"materials"`
	DiscountValue   float64    `json:"discountValue"`
	DecorLines      []any      `json:"decorLines"`
	IsFree          bool       `json:"isFree"`
	FreeReasonID    string     `json:"freeReasonId"`
	FreeReasonNote  string     `json:"freeReasonNote"`
}

const statementSQL = `SELECT st.id::text, st.booking_id::text, b.code, st.account_id::text, a.display_name, cu.name, cu.phone, b.address_text,
	st.payload, st.device_count, st.execution_cost, st.materials_total, st.discount, st.net_total, st.is_free, st.free_reason_id::text, fr.name_ar, st.free_note,
	st.created_at, ba.verdict, ba.kind, ba.received, ba.note, au.display_name, ba.audited_at, ba.status, ba.invoice_no, ba.approved_at, ap.display_name
	FROM oldui_leader_statements st JOIN bookings b ON b.id = st.booking_id JOIN customers cu ON cu.id = b.customer_id JOIN accounts a ON a.id = st.account_id
	LEFT JOIN settings_items fr ON fr.id = st.free_reason_id
	LEFT JOIN booking_audits ba ON ba.booking_id = st.booking_id LEFT JOIN accounts au ON au.id = ba.audited_by LEFT JOIN accounts ap ON ap.id = ba.approved_by
	WHERE st.active `

var verdictOld = map[string]string{"match": "MATCHED", "mismatch": "MISMATCH", "price_error": "PRICE_ERROR"}

func scanStatement(sc interface{ Scan(...any) error }) (map[string]any, error) {
	var id, bk, code, emp, empName, cust, phone, fr, frName, frNote, verdict, kind, note, auditor, ast, inv, approver sql.NullString
	var addr sql.NullString
	var payload []byte
	var devices int
	var exec, mats, disc, net int64
	var free bool
	var created time.Time
	var received sql.NullInt64
	var auditedAt, approvedAt sql.NullTime
	if err := sc.Scan(&id, &bk, &code, &emp, &empName, &cust, &phone, &addr, &payload, &devices, &exec, &mats, &disc, &net, &free, &fr, &frName, &frNote,
		&created, &verdict, &kind, &received, &note, &auditor, &auditedAt, &ast, &inv, &approvedAt, &approver); err != nil {
		return nil, err
	}
	var p struct {
		Systems   []string   `json:"systems"`
		Items     []costItem `json:"items"`
		Materials []matLine  `json:"materials"`
	}
	_ = json.Unmarshal(payload, &p)
	mats2 := []map[string]any{}
	for i, m := range p.Materials {
		mats2 = append(mats2, map[string]any{"id": id.String + "-" + strconv.Itoa(i), "leaderInvoiceId": id.String, "materialId": nil, "name": firstNonEmpty(m.Name, m.MaterialCode),
			"quantity": m.Quantity, "unitPrice": m.UnitPrice, "profitPerUnit": m.ProfitPerUnit, "lineTotal": m.Quantity * (m.UnitPrice + m.ProfitPerUnit), "createdAt": created})
	}
	if p.Systems == nil {
		p.Systems = []string{}
	}
	if p.Items == nil {
		p.Items = []costItem{}
	}
	status := "PENDING"
	if ast.String == "approved" {
		status = "APPROVED"
	}
	out := map[string]any{"id": id.String, "bookingId": bk.String, "bookingCode": code.String, "accountingCode": code.String, "employeeId": emp.String, "employeeName": empName.String,
		"customerName": cust.String, "customerPhone": phone.String, "customerAddress": nullStr(addr), "systems": p.Systems, "items": p.Items, "materials": mats2,
		"totalDeviceCount": devices, "executionCost": exec, "materialsTotal": mats, "discountValue": disc, "netTotal": net, "pricingMode": "CATALOG",
		"isFree": free, "freeReasonId": nullStr(fr), "freeReasonLabel": nullStr(frName), "freeReasonNote": nullStr(frNote),
		"status": status, "createdAt": created, "externalInvoiceNumber": nullStr(inv), "externalInvoiceAt": nil, "adjustedReason": nil, "adjustedAt": nil,
		"approvedByEmployeeId": nil, "approvedByName": nullStr(approver), "approvedAt": nil, "v2Statement": true}
	if approvedAt.Valid {
		out["approvedAt"] = approvedAt.Time
	}
	if verdict.Valid {
		v := verdictOld[verdict.String]
		if kind.String == "free" {
			v = "FREE"
		} else if kind.String == "credit" && verdict.String == "match" {
			v = "CREDIT"
		}
		out["auditVerdict"], out["auditNote"], out["auditedByName"], out["auditedAmount"] = v, note.String, auditor.String, received.Int64
		if auditedAt.Valid {
			out["auditedAt"] = auditedAt.Time
		}
	}
	return out, nil
}

func nullStr(n sql.NullString) any {
	if !n.Valid {
		return nil
	}
	return n.String
}

func firstNonEmpty(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}

func (s *Service) statements(ctx context.Context, where string, args ...any) ([]map[string]any, error) {
	rows, err := s.DB.QueryContext(ctx, statementSQL+where+` ORDER BY st.created_at DESC LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		m, err := scanStatement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) mountLeader() {
	s.handle("GET /api/v1/old/system-price-catalog", services.ActView, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.leaderCatalog(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if sys := strings.TrimSpace(r.URL.Query().Get("systemName")); sys != "" {
			f := []catalogRow{}
			for _, x := range c {
				if x.SystemName == sys {
					f = append(f, x)
				}
			}
			c = f
		}
		httpx.JSON(w, 200, c)
	})
	s.handle("GET /api/v1/old/free-work-reasons", services.ActView, func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.DB.QueryContext(r.Context(), `SELECT id::text, name_ar, sort_order FROM settings_items WHERE kind = 'free_work_reasons' AND active ORDER BY sort_order, name_ar`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, n string
			var so int
			if err := rows.Scan(&id, &n, &so); err != nil {
				httpx.Fail(w, err)
				return
			}
			out = append(out, map[string]any{"id": id, "label": n, "sortOrder": so, "active": true, "needsNote": strings.Contains(n, "آخر") || strings.Contains(n, "أخرى")})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/leader-invoices/estimate", services.ActView, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Items     []costItem `json:"items"`
			BookingID string     `json:"bookingId"`
		}
		if !decodeLoose(w, r, &in) {
			return
		}
		c, err := s.leaderCatalog(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		res, err := executionCost(in.Items, c)
		if err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		httpx.JSON(w, 200, res)
	})
	s.handle("POST /api/v1/old/leader-invoices", bookings.ActField, func(w http.ResponseWriter, r *http.Request) {
		var in leaderIn
		if !decodeLoose(w, r, &in) {
			return
		}
		if len(in.DecorLines) > 0 {
			httpx.Error(w, 400, "فاتورة الديكور بالنظام الجديد تنكتب ببنود الحجز")
			return
		}
		if in.BookingID == "" {
			httpx.Error(w, 400, "اختار الحجز — الإفادة تنربط بحجز منجز")
			return
		}
		if len(in.Systems) == 0 || len(in.Items) == 0 {
			httpx.Error(w, 400, "اختر منظومة وبند تنفيذ واحد على الأقل")
			return
		}
		cat, err := s.leaderCatalog(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		res, err := executionCost(in.Items, cat)
		if err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		var matTotal float64
		for _, m := range in.Materials {
			if m.Quantity < 0 || m.UnitPrice < 0 || m.ProfitPerUnit < 0 || m.Quantity > 100000 {
				httpx.Error(w, 400, "كمية أو سعر مادة غلط")
				return
			}
			matTotal += m.Quantity * (m.UnitPrice + m.ProfitPerUnit)
		}
		if in.DiscountValue < 0 || matTotal > float64(services.MaxTotal) || in.DiscountValue > float64(services.MaxTotal) {
			httpx.Error(w, 400, "الخصم أو المواد برقم غلط")
			return
		}
		if in.IsFree && in.FreeReasonID == "" {
			httpx.Error(w, 400, "اختار سبب المجانية")
			return
		}
		by := core.ActorFrom(r.Context())
		id, err := s.addStatement(r.Context(), by, statementIn{Booking: in.BookingID, Devices: res.TotalDeviceCount, Execution: res.ExecutionCost,
			Materials: int64(matTotal + 0.5), Discount: int64(in.DiscountValue + 0.5), IsFree: in.IsFree, FreeReason: in.FreeReasonID, FreeNote: httpx.CleanText(in.FreeReasonNote),
			Payload: map[string]any{"systems": in.Systems, "items": in.Items, "materials": in.Materials, "breakdown": res.Breakdown, "systemMinimums": res.SystemMinimums}})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		l, err := s.statements(r.Context(), `AND st.id::text = $1`, id)
		if err != nil || len(l) == 0 {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 201, l[0])
	})
	// قائمة الإفادات: المحاسب يشوف الكل (ويفلتر بالموظف)، والليدر إفاداته بس.
	s.handle("GET /api/v1/old/leader-invoices", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		by := core.ActorFrom(r.Context())
		emp := r.URL.Query().Get("employeeId")
		var l []map[string]any
		var err error
		switch {
		case s.needs(nil, r, "/api/v1/finance/audits"):
			if emp != "" {
				l, err = s.statements(r.Context(), `AND st.account_id::text = $1`, emp)
			} else {
				l, err = s.statements(r.Context(), ``)
			}
		case emp == "" || emp == by.ID:
			l, err = s.statements(r.Context(), `AND st.account_id = $1`, by.ID)
		default:
			httpx.Error(w, 404, "مو موجود")
			return
		}
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, l)
	})
	s.handle("GET /api/v1/old/leader-invoices/page", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		all, err := s.statements(r.Context(), ``)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		tabOf := func(m map[string]any) []string {
			t := []string{"ALL"}
			_, audited := m["auditVerdict"]
			switch {
			case m["status"] == "APPROVED":
				t = append(t, "APPROVED", "REVIEWED")
			case audited:
				t = append(t, "PENDING", "REVIEWED")
			default:
				t = append(t, "AUDIT", "PENDING")
			}
			return t
		}
		counts := map[string]int{}
		leaders, customers, systems := map[string]bool{}, map[string]bool{}, map[string]bool{}
		rows := []map[string]any{}
		var sum int64
		tab := q.Get("tab")
		needle := strings.ToLower(strings.TrimSpace(q.Get("q")))
		for _, m := range all {
			ts := tabOf(m)
			for _, t := range ts {
				counts[t]++
			}
			leaders[m["employeeName"].(string)] = true
			customers[m["customerName"].(string)] = true
			for _, sy := range m["systems"].([]string) {
				systems[sy] = true
			}
			in := tab == "" || tab == "ALL"
			for _, t := range ts {
				in = in || t == tab
			}
			if !in || (q.Get("leader") != "" && m["employeeName"] != q.Get("leader")) || (q.Get("customer") != "" && m["customerName"] != q.Get("customer")) {
				continue
			}
			if sy := q.Get("system"); sy != "" && !strings.Contains("|"+strings.Join(m["systems"].([]string), "|")+"|", "|"+sy+"|") {
				continue
			}
			if mo := q.Get("month"); mo != "" && m["createdAt"].(time.Time).Format("2006-01") != mo {
				continue
			}
			if needle != "" && !strings.Contains(strings.ToLower(m["bookingCode"].(string)+" "+m["customerName"].(string)+" "+m["customerPhone"].(string)+" "+m["employeeName"].(string)), needle) {
				continue
			}
			rows = append(rows, m)
			sum += m["netTotal"].(int64)
		}
		page, _ := strconv.Atoi(q.Get("page"))
		per, _ := strconv.Atoi(q.Get("perPage"))
		if page < 1 {
			page = 1
		}
		if per < 1 || per > 200 {
			per = 50
		}
		total := len(rows)
		from, to := (page-1)*per, page*per
		if from > total {
			from = total
		}
		if to > total {
			to = total
		}
		httpx.JSON(w, 200, map[string]any{"rows": rows[from:to], "total": total, "sum": sum, "counts": counts,
			"leaders": keys(leaders), "customers": keys(customers), "systems": keys(systems)})
	})
	// حكم المحاسب ← تدقيق v2 للحجز (الإفادة نفسها ما تتغيّر)
	s.handle("PUT /api/v1/old/leader-invoices/{id}/audit", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Verdict       string `json:"verdict"`
			Note          string `json:"note"`
			AuditedAmount *int64 `json:"auditedAmount"`
		}
		if !decodeLoose(w, r, &in) {
			return
		}
		l, err := s.statements(r.Context(), `AND st.id::text = $1`, r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if len(l) == 0 {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		st := l[0]
		received := st["netTotal"].(int64)
		if in.AuditedAmount != nil {
			received = *in.AuditedAmount
		}
		body := map[string]any{"verdict": "match", "kind": "normal", "received": received, "note": in.Note}
		switch in.Verdict {
		case "MATCHED":
		case "MISMATCH":
			body["verdict"] = "mismatch"
		case "PRICE_ERROR":
			body["verdict"] = "price_error"
		case "FREE":
			body["kind"], body["received"] = "free", 0
		case "CREDIT":
			body["kind"] = "credit"
		default:
			httpx.Error(w, 400, "الحكم مو معروف")
			return
		}
		if !s.get(w, r, "PUT", "/api/v1/finance/audits/"+st["bookingId"].(string), body, nil) {
			return
		}
		l, _ = s.statements(r.Context(), `AND st.id::text = $1`, r.PathValue("id"))
		httpx.JSON(w, 200, l[0])
	})
	s.handle("PUT /api/v1/old/leader-invoices/{id}/approve", finance.ActApprove, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ExternalInvoiceNumber string `json:"externalInvoiceNumber"`
		}
		if !decodeLoose(w, r, &in) {
			return
		}
		l, err := s.statements(r.Context(), `AND st.id::text = $1`, r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if len(l) == 0 {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		if !s.get(w, r, "POST", "/api/v1/finance/audits/"+l[0]["bookingId"].(string)+"/approve", map[string]any{"invoiceNo": in.ExternalInvoiceNumber}, nil) {
			return
		}
		l, _ = s.statements(r.Context(), `AND st.id::text = $1`, r.PathValue("id"))
		httpx.JSON(w, 200, l[0])
	})
	// طلبات حذف الفواتير: الإفادة ما تنحذف (تتوقف بسبب) — القائمة فاضية دائماً
	s.handle("GET /api/v1/old/leader-invoices/delete-requests", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
	// حجوزاتي المنجزة اللي بعدها بلا إفادة (ليدر سابق / تسليم)
	s.handle("GET /api/v1/old/paperwork/handover-bookings", bookings.ActField, func(w http.ResponseWriter, r *http.Request) {
		by := core.ActorFrom(r.Context())
		rows, err := s.DB.QueryContext(r.Context(), `SELECT b.id::text FROM bookings b JOIN booking_crew c ON c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL AND c.account_id = $1
			WHERE b.status IN ('done','closed') AND NOT EXISTS (SELECT 1 FROM oldui_leader_statements st WHERE st.booking_id = b.id AND st.active)
			ORDER BY b.updated_at DESC LIMIT 200`, by.ID)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				httpx.Fail(w, err)
				return
			}
			ids = append(ids, id)
		}
		out := []any{}
		for _, id := range ids {
			var b map[string]any
			if c, body := s.fwd(r, "GET", "/api/v1/me/bookings/"+id, nil); c == 200 && json.Unmarshal(body, &b) == nil {
				out = append(out, oldBooking(b))
			}
		}
		httpx.JSON(w, 200, out)
	})
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		if k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// decodeLoose الواجهة القديمة ترسل حقول زايدة (مثل key للبنود) — نقرا اللي نعرفه بس، والرد 400 لو الجسم مو JSON.
func decodeLoose(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(dst); err != nil {
		httpx.Error(w, 400, "البيانات مو مفهومة")
		return false
	}
	return true
}
