package oldui

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/customers"
	"alamani/internal/platform/httpx"
)

// صفحة الزبائن (customers/page): قراءة بس على نفس فعل «يشوف الزبائن» — الأرقام كلها من القاعدة (مو مخمّنة).
//   - المنطقة = المحافظة بالعنوان المقسّم (v2)، وإذا ماكو فالنص.
//   - «بلاغ كاذب»: v2 ما يسجله بالزبون، فالفلتر «عنده بلاغ كاذب» يرجع فاضي و«بلا بلاغات» = الكل.
//   - المدموج ما يطلع (مثل بحث v2).
func (s *Service) mountCustomersPage() {
	// نجمة VIP بقائمة الحجوزات: أرقام الزبائن المميزين الفعالين (علامة بس — بلا بيانات ثانية)
	s.handle("GET /api/v1/old/vip-customers/ids", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.DB.QueryContext(r.Context(), `SELECT id::text FROM customers WHERE vip AND active`)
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
		httpx.JSON(w, 200, ids)
	})
	s.handle("GET /api/v1/old/customers/page", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		per, _ := strconv.Atoi(q.Get("perPage"))
		if page < 1 {
			page = 1
		}
		if per < 1 || per > 200 {
			per = 50
		}
		where, args := []string{"c.active", "c.merged_into IS NULL"}, []any{}
		arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
		if t := strings.TrimSpace(q.Get("q")); t != "" {
			p := arg("%" + t + "%")
			where = append(where, "(c.name ILIKE "+p+" OR c.phone ILIKE "+p+" OR c.code ILIKE "+p+" OR c.address_text ILIKE "+p+")")
		}
		if l := q.Get("location"); l != "" {
			where = append(where, "COALESCE(g.name_ar, '') = "+arg(l))
		}
		switch q.Get("kind") {
		case "vip":
			where = append(where, "c.vip")
		case "normal":
			where = append(where, "NOT c.vip")
		}
		if q.Get("claim") == "false" {
			where = append(where, "false")
		}
		gpsSQL := `EXISTS (SELECT 1 FROM gps_devices d JOIN customers c2 ON c2.id = d.customer_id WHERE d.status = 'delivered' AND COALESCE(c2.merged_into, c2.id) = c.id)`
		if q.Get("gps") == "1" {
			where = append(where, gpsSQL)
		}
		from := ` FROM customers c LEFT JOIN geo_divisions g ON g.code = c.governorate_code WHERE ` + strings.Join(where, " AND ")
		ctx := r.Context()
		var total int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
			httpx.Fail(w, err)
			return
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.code, c.name, c.phone, COALESCE(NULLIF(concat_ws(' – ', g.name_ar, c.address_text), ''), ''), c.vip_title, c.created_at`+
			from+` ORDER BY c.created_at DESC, c.code DESC LIMIT `+strconv.Itoa(per)+` OFFSET `+strconv.Itoa((page-1)*per), args...)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		list := []map[string]any{}
		for rows.Next() {
			var id, code, name, phone, loc string
			var vipTitle *string
			var created time.Time
			if err := rows.Scan(&id, &code, &name, &phone, &loc, &vipTitle, &created); err != nil {
				httpx.Fail(w, err)
				return
			}
			c := oldCustomer(map[string]any{"id": id, "code": code, "name": name, "phone": phone, "address": map[string]any{"text": loc}, "vipTitle": vipTitle, "createdAt": created})
			c["gpsNumber"], c["deviceId"], c["subscriptionEnd"] = nil, nil, nil
			list = append(list, c)
		}
		if err := rows.Err(); err != nil {
			httpx.Fail(w, err)
			return
		}
		var all, newMonth, vip, gps int
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE date_trunc('month', c.created_at AT TIME ZONE 'Asia/Baghdad') = date_trunc('month', now() AT TIME ZONE 'Asia/Baghdad')),
				count(*) FILTER (WHERE c.vip), count(*) FILTER (WHERE `+gpsSQL+`) FROM customers c WHERE c.active AND c.merged_into IS NULL`).Scan(&all, &newMonth, &vip, &gps); err != nil {
			httpx.Fail(w, err)
			return
		}
		locs := []string{}
		lr, err := s.DB.QueryContext(ctx, `SELECT DISTINCT g.name_ar FROM customers c JOIN geo_divisions g ON g.code = c.governorate_code WHERE c.active AND c.merged_into IS NULL ORDER BY 1`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer lr.Close()
		for lr.Next() {
			var n string
			if lr.Scan(&n) == nil {
				locs = append(locs, n)
			}
		}
		httpx.JSON(w, 200, map[string]any{"rows": list, "total": total, "all": all, "newThisMonth": newMonth, "vip": vip, "gpsCount": gps, "locations": locs})
	})
}
