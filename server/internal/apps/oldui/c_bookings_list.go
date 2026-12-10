package oldui

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/platform/httpx"
)

// محطات «الحجوزات» القديمة (pages/bookingBuckets.ts) ← حالة وماسك الحجز بـv2.
// كلها من قائمة v2 نفسها (bookings.view بنطاقه)، والفرز بالمحطة هنا.
var bucketStatus = map[string][]string{
	"pending": {"new", "waiting"}, "confirmed": {"new", "waiting", "confirmed"}, "assigned": {"new", "waiting", "confirmed", "in_progress"},
	"done": {"done", "closed"}, "done_full": {"closed"}, "done_no_invoice": {"done"}, "done_no_report": {"done"}, "done_no_both": {"done"},
	"at_projects": {"new", "waiting", "confirmed", "in_progress"}, "at_tech": {"new", "waiting", "confirmed", "in_progress"},
	"all": {""}, "delete_pending": nil,
}

// inBucket بالحجز بشكل القديم (بعد المسودة) — نفس معنى محطات القديم.
func inBucket(bucket string, ob map[string]any) bool {
	holder, st := str(ob, "holder"), str(ob, "status")
	crew := len(ob["assignments"].([]map[string]any)) > 0 || ob["leaderName"] != nil
	switch bucket {
	case "at_projects":
		return holder == "projects"
	case "at_tech":
		return holder == "technicians"
	case "pending":
		return holder == "bookings" && (st == "PENDING" || st == "WAITING")
	case "confirmed":
		return holder == "bookings" && st == "CONFIRMED" && !crew
	case "assigned":
		return holder == "bookings" && ((st == "CONFIRMED" && crew) || st == "IN_PROGRESS")
	case "done_full":
		return str(ob, "completionState") == "DONE_FULL"
	case "done_no_invoice", "done_no_report", "done_no_both":
		return str(ob, "completionState") == map[string]string{"done_no_invoice": "DONE_NO_INVOICE", "done_no_report": "DONE_NO_REPORT", "done_no_both": "DONE_NO_BOTH"}[bucket]
	}
	return true
}

// convert حجوزات v2 ← شكل القديم ويا مسودات التنسيق.
func (s *Service) convert(r *http.Request, list []map[string]any) []map[string]any {
	out, st := make([]map[string]any, 0, len(list)), map[any]string{}
	for _, m := range list {
		out = append(out, oldBooking(m))
		st[m["id"]] = str(m, "status")
	}
	s.overlay(r.Context(), out, st)
	return out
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
			for _, ob := range s.convert(r, l) {
				if inBucket(bucket, ob) {
					all = append(all, ob)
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
		items := []map[string]any{}
		for _, ob := range list {
			ap := ""
			if t, ok := ob["scheduledAt"].(interface {
				In(*time.Location) time.Time
			}); ok {
				ap = t.In(baghdad).Format("2006-01-02")
			}
			if (date != "" && ap != date) || (month != "" && !strings.HasPrefix(ap, month)) {
				continue
			}
			items = append(items, ob)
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
			if ob, ok := s.oneOld(r, str(it, "id")); ok {
				out[i] = ob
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
		for _, ob := range s.convert(r, open) {
			for _, b := range []string{"pending", "confirmed", "assigned", "done", "at_projects", "at_tech"} {
				if b == "done" {
					if st := str(ob, "status"); st == "COMPLETED" {
						counts[b]++
					}
					continue
				}
				if inBucket(b, ob) && str(ob, "status") != "CANCELLED" && str(ob, "status") != "COMPLETED" {
					counts[b]++
				}
			}
		}
		counts["all"] = len(open)
		httpx.JSON(w, 200, counts)
	})
}
