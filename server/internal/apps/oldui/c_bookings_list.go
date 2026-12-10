package oldui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"alamani/internal/apps/bookings"
	"alamani/internal/platform/httpx"
)

// محطات «الحجوزات» القديمة (pages/bookingBuckets.ts) ← حالة وماسك الحجز بـv2.
// كلها من قائمة v2 نفسها (bookings.view بنطاقه)، والفرز بالمحطة هنا.
var bucketStatus = map[string][]string{
	"pending":   {"new", "waiting"},
	"confirmed": {"confirmed"}, "assigned": {"confirmed", "in_progress"},
	"done": {"done", "closed"}, "done_full": {"closed"}, "done_no_invoice": {"done"}, "done_no_report": {"done"}, "done_no_both": {"done"},
	"at_projects": {"new", "waiting", "confirmed", "in_progress"}, "at_tech": {"new", "waiting", "confirmed", "in_progress"},
	"all": {""}, "delete_pending": nil,
}

func inBucket(bucket string, m map[string]any) bool {
	holder := str(m, "holder")
	switch bucket {
	case "at_projects":
		return holder == "projects"
	case "at_tech":
		return holder == "technicians"
	case "confirmed":
		return holder == "bookings" && m["leader"] == nil
	case "assigned":
		return holder == "bookings" && (m["leader"] != nil || str(m, "status") == "in_progress")
	case "pending":
		return holder == "bookings"
	}
	return true
}

// v2List كل حجوزات الحالة من v2 (صفحات المية) — سقف ٢٠٠٠ حتى ما يثقل.
func (s *Service) v2List(w http.ResponseWriter, r *http.Request, status, q string) ([]map[string]any, bool) {
	out := []map[string]any{}
	for off := 0; off < 2000; off += 100 {
		v := url.Values{"offset": {strconv.Itoa(off)}}
		if status != "" {
			v.Set("status", status)
		}
		if q != "" {
			v.Set("q", q)
		}
		var page []map[string]any
		if !s.get(w, r, "GET", "/api/v1/bookings?"+v.Encode(), nil, &page) {
			return nil, false
		}
		out = append(out, page...)
		if len(page) < 100 {
			break
		}
	}
	return out, true
}

func mountBookingList(s *Service) {
	collect := func(w http.ResponseWriter, r *http.Request, bucket, q string) ([]map[string]any, bool) {
		sts, ok := bucketStatus[bucket]
		if !ok {
			sts = bucketStatus["all"]
		}
		var all []map[string]any
		for _, st := range sts {
			l, ok := s.v2List(w, r, st, q)
			if !ok {
				return nil, false
			}
			for _, m := range l {
				if inBucket(bucket, m) {
					all = append(all, m)
				}
			}
		}
		return all, true
	}
	s.handle("GET /api/v1/old/bookings/paged", bookings.ActView, func(w http.ResponseWriter, r *http.Request) {
		qv := r.URL.Query()
		list, ok := collect(w, r, qv.Get("bucket"), qv.Get("search"))
		if !ok {
			return
		}
		date, month := qv.Get("date"), qv.Get("month")
		items, raw := []map[string]any{}, map[any]map[string]any{}
		for _, m := range list {
			ap := str(m, "appointment")
			if (date != "" && ap != date) || (month != "" && !strings.HasPrefix(ap, month)) {
				continue
			}
			raw[m["id"]] = m
			items = append(items, oldBooking(m))
		}
		sort.SliceStable(items, func(i, j int) bool { // الأقدم موعداً أول (مثل القديم)، وبلا موعد آخر شي
			a, _ := items[i]["scheduledAt"].(interface{ Unix() int64 })
			b, _ := items[j]["scheduledAt"].(interface{ Unix() int64 })
			if a == nil || b == nil {
				return a != nil
			}
			return a.Unix() < b.Unix()
		})
		page, _ := strconv.Atoi(qv.Get("page"))
		size, _ := strconv.Atoi(qv.Get("pageSize"))
		if page < 1 {
			page = 1
		}
		if size < 1 || size > 200 {
			size = 25
		}
		from, to := min((page-1)*size, len(items)), min(page*size, len(items))
		out := items[from:to]
		for i, it := range out { // الصفحة بس: التفاصيل (الخدمات والكادر والمراحل) من حجز v2
			var d map[string]any
			if c, b := s.fwd(r, "GET", "/api/v1/bookings/"+url.PathEscape(str(raw[it["id"]], "id")), nil); c == 200 && json.Unmarshal(b, &d) == nil {
				out[i] = oldBooking(d)
			}
		}
		httpx.JSON(w, 200, map[string]any{"items": out, "total": len(items), "page": page})
	})
	s.handle("GET /api/v1/old/bookings/station-counts", bookings.ActView, func(w http.ResponseWriter, r *http.Request) {
		open, ok := s.v2List(w, r, "", "")
		if !ok {
			return
		}
		counts := map[string]int{}
		for _, m := range open {
			for b, sts := range bucketStatus {
				if b == "all" || b == "delete_pending" || strings.HasPrefix(b, "done_") {
					continue
				}
				for _, st := range sts {
					if st == str(m, "status") && inBucket(b, m) {
						counts[b]++
						break
					}
				}
			}
		}
		counts["all"] = len(open)
		httpx.JSON(w, 200, counts)
	})
}
