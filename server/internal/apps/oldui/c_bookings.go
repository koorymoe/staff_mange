package oldui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ الحجوزات ═══ شكل حجز القديم (apiTypes.ts Booking) من حجز v2. الحقول اللي ما إلها مقابل بـv2 تطلع فاضية (null/0) —
// مو أرقام مصطنعة. المراحل من سجل مراحل v2 (booking_stages) بوقت الضغطة الحقيقي.

var bookingStatus = map[string]string{"new": "PENDING", "waiting": "WAITING", "confirmed": "CONFIRMED", "in_progress": "IN_PROGRESS",
	"done": "COMPLETED", "closed": "COMPLETED", "cancelled": "CANCELLED"}

// القديم ← مرحلة v2
var stageOf = map[string]string{"accept": "received", "materials-ready": "materials", "depart": "departed", "arrived": "arrived", "start": "started", "complete": "finished"}

func str(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return v
}

// scheduled الموعد (يوم + ساعة البداية بتوقيت بغداد) — بلا ساعة = بداية الشفت (الصباحي ٨، المسائي ٢ الظهر) حتى الترتيب بالقديم يبقى صح.
func scheduled(m map[string]any) any {
	day := str(m, "appointment")
	if day == "" {
		return nil
	}
	hm := str(m, "start")
	if hm == "" {
		hm = "08:00"
		if str(m, "shift") == "evening" {
			hm = "14:00"
		}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+hm[:5], baghdad)
	if err != nil {
		return nil
	}
	return t
}

func oldBooking(m map[string]any) map[string]any {
	st := bookingStatus[str(m, "status")]
	shift := any(nil)
	switch str(m, "shift") {
	case "morning":
		shift = "MORNING"
	case "evening":
		shift = "EVENING"
	}
	prio := "NORMAL"
	if m["urgent"] == true {
		prio = "URGENT"
	}
	cust := map[string]any{"id": m["customerId"], "fullName": m["customer"], "name": m["customer"], "phone": m["phone"], "code": m["customerCode"], "address": m["address"]}
	var services []map[string]any
	seen := map[string]bool{}
	if lines, ok := m["lines"].([]any); ok {
		for _, l := range lines {
			lm, _ := l.(map[string]any)
			if lm == nil || lm["removed"] == true || seen[str(lm, "serviceId")] {
				continue
			}
			seen[str(lm, "serviceId")] = true
			services = append(services, map[string]any{"id": lm["serviceId"], "name": lm["service"]})
		}
	}
	var service any
	if len(services) > 0 {
		service = services[0]
	}
	assignments := []map[string]any{}
	leaderName := any(nil)
	if crew, ok := m["crew"].([]any); ok {
		for i, c := range crew {
			cm, _ := c.(map[string]any)
			if cm == nil {
				continue
			}
			role := "TECH_" + string(rune('1'+min(i, 2)))
			assignments = append(assignments, map[string]any{"id": str(m, "id") + ":" + str(cm, "accountId"), "role": role,
				"employee": map[string]any{"id": cm["accountId"], "name": cm["name"]}})
			if str(cm, "role") == "leader" {
				leaderName = cm["name"]
			}
		}
	}
	if leaderName == nil && m["leader"] != nil { // صف القائمة: اسم الليدر بس
		leaderName = m["leader"]
	}
	stageAt := map[string]any{}
	hasReport, photos := false, 0
	if f, ok := m["field"].(map[string]any); ok {
		round := f["round"]
		if rows, ok := f["stages"].([]any); ok {
			for _, x := range rows {
				r, _ := x.(map[string]any)
				if r != nil && r["round"] == round {
					stageAt[str(r, "stage")] = r["at"]
				}
			}
		}
		hasReport = f["report"] != nil
		if ph, ok := f["photos"].([]any); ok {
			photos = len(ph)
		}
	}
	at := func(k string) any {
		if v, ok := stageAt[k]; ok {
			return v
		}
		return nil
	}
	state := "CONFIRMED_ONLY"
	switch {
	case st == "COMPLETED" && m["invoiceNo"] != nil && hasReport:
		state = "DONE_FULL"
	case st == "COMPLETED" && m["invoiceNo"] != nil:
		state = "DONE_NO_REPORT"
	case st == "COMPLETED" && hasReport:
		state = "DONE_NO_INVOICE"
	case st == "COMPLETED":
		state = "DONE_NO_BOTH"
	case len(assignments) > 0 || m["leader"] != nil:
		state = "ASSIGNED"
	}
	completed := at("finished")
	if completed == nil {
		completed = m["doneAt"]
	}
	return map[string]any{
		"id": m["id"], "code": m["code"], "status": st, "priority": prio, "shift": shift, "scheduledAt": scheduled(m), "scheduledEndAt": nil,
		"customer": cust, "service": service, "services": services, "address": m["address"], "notes": m["notes"], "vehicleType": m["vehicleType"],
		"deviceCount": m["deviceCount"], "systemType": nil, "systemCount": nil, "bookingType": strings.ToUpper(str(m, "kind")), "source": m["source"],
		"mapLatitude": m["lat"], "mapLongitude": m["lng"], "mapLocation": nil, "locationUrl": nil,
		"acceptedAt": at("received"), "materialsReadyAt": at("materials"), "materialsReadyBy": nil, "departedAt": at("departed"),
		"arrivedAt": at("arrived"), "startedAt": at("started"), "completedAt": completed, "completionNotes": nil,
		"hasReport": hasReport, "hasInvoice": m["invoiceNo"] != nil, "photoCount": photos, "completionState": state,
		"assignments": assignments, "leaderName": leaderName, "leaderId": nil, "cartItems": []any{}, "scheduleLogs": []any{},
		"createdAt": m["createdAt"], "cancelReason": m["cancelReason"], "partialCount": 0, "lastPartialAt": nil, "postponeCount": 0,
		"awaitingReschedule": false, "lastPostponedAt": nil, "postponeReason": nil, "workStoppedAt": nil, "workStopReason": nil,
		"archivedAt": nil, "archivedById": nil, "archiveReason": nil, "waitingSince": nil, "waitingNote": nil, "contactAttempts": 0,
		"lastContactAttemptAt": nil, "sequenceNumber": nil, "responseMinutes": nil, "confirmationContactedAt": nil, "confirmedAt": nil,
		"confirmationContactedBy": nil, "transferEmployee": nil, "projectSupervisor": nil, "expenseResponsible": nil, "expenseResponsibleId": nil,
		"confirmedByEmployee": nil, "lastEditedBy": nil, "lastEditedAt": nil, "transferToProjects": str(m, "holder") == "projects",
		"projectLocked": false, "confirmedByName": nil, "adminNotes": nil, "assignedVehicle": nil, "quotedPrice": m["total"],
		"amountCollected": nil, "advancePaid": nil, "amountVerified": false, "partialJobBooking": nil, "workLocation": "ON_SITE", "holder": str(m, "holder"),
	}
}

func mountBookings(s *Service) {
	// قائمة حجوزاته: اللي عنده «عرض الحجوزات» بـv2 تطلعله القائمة العامة بنطاقه، والباقي حجوزاته هو (الفني)
	s.handle("GET /api/v1/old/bookings", bookings.ActMine, func(w http.ResponseWriter, r *http.Request) {
		qv := r.URL.Query()
		var list []map[string]any
		mine := qv.Get("assignedTo") == "me"
		if !mine { // اللي ما عنده «عرض الحجوزات» بـv2 (الفني) = حجوزاته هو
			if c, _ := s.fwd(r, "GET", "/api/v1/bookings?offset=0", nil); c != 200 {
				mine = true
			}
		}
		if mine {
			if !s.get(w, r, "GET", "/api/v1/me/bookings", nil, &list) {
				return
			}
		} else {
			old := map[string][]string{"PENDING": {"new"}, "WAITING": {"waiting"}, "CONFIRMED": {"confirmed"}, "IN_PROGRESS": {"in_progress"},
				"COMPLETED": {"done", "closed"}, "CANCELLED": {"cancelled"}, "PARTIAL": {"in_progress"}}
			sts := []string{""}
			if v := qv.Get("status"); v != "" {
				sts = nil
				for _, o := range strings.Split(v, ",") {
					sts = append(sts, old[strings.TrimSpace(o)]...)
				}
			}
			for _, st := range sts {
				l, ok := s.v2List(w, r, st, "")
				if !ok {
					return
				}
				list = append(list, l...)
			}
		}
		cust, date := qv.Get("customerId"), qv.Get("date")
		limit, _ := strconv.Atoi(qv.Get("limit"))
		raw := []map[string]any{}
		for _, m := range list {
			if (cust != "" && str(m, "customerId") != cust) || (date != "" && str(m, "appointment") != date) {
				continue
			}
			if mine || limit > 0 && limit <= 50 { // التفاصيل (المراحل والكادر) — قوائم قليلة بس
				path := "/api/v1/bookings/"
				if mine {
					path = "/api/v1/me/bookings/"
				}
				var d map[string]any
				if c, db := s.fwd(r, "GET", path+url.PathEscape(str(m, "id")), nil); c == 200 && json.Unmarshal(db, &d) == nil {
					m = d
				}
			}
			raw = append(raw, m)
			if limit > 0 && len(raw) >= limit {
				break
			}
		}
		httpx.JSON(w, 200, s.convert(r, raw))
	})

	// مراحل الميدان: كل زر قديم = مرحلة v2 بوقت الضغطة الحقيقي (stageCtx بالواجهة) وموقعها
	for path, stage := range stageOf {
		stage := stage
		s.handle("PUT /api/v1/old/bookings/{id}/"+path, bookings.ActField, func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			in := readBody(r)
			at, _ := in["pressedAt"].(string)
			if at == "" {
				at = time.Now().UTC().Format(time.RFC3339)
			} else if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
				at = t.UTC().Format(time.RFC3339)
			}
			body := map[string]any{"stage": stage, "at": at}
			if lat, ok := in["lat"].(float64); ok {
				if lng, ok := in["lng"].(float64); ok {
					body["lat"], body["lng"] = lat, lng
					if acc, ok := in["accuracy"].(float64); ok {
						body["accuracy"] = acc
					}
				}
			}
			if stage == "departed" {
				body["origin"] = s.departOrigin(r, id)
			}
			if stage == "finished" { // الإنجاز بالقديم = تقرير مكتمل (بـv2 التقرير قبل «إنجاز») + المرحلة
				var d map[string]any
				if c, db := s.fwd(r, "GET", "/api/v1/me/bookings/"+url.PathEscape(id), nil); c == 200 && json.Unmarshal(db, &d) == nil {
					if f, _ := d["field"].(map[string]any); f != nil && f["report"] == nil {
						notes, _ := in["completionNotes"].(string)
						if !s.get(w, r, "POST", "/api/v1/me/bookings/"+url.PathEscape(id)+"/report", map[string]any{"outcome": "complete", "problems": notes}, nil) {
							return
						}
					}
				}
			}
			if !s.get(w, r, "POST", "/api/v1/me/bookings/"+url.PathEscape(id)+"/stages", body, nil) {
				return
			}
			var d map[string]any
			if c, db := s.fwd(r, "GET", "/api/v1/me/bookings/"+url.PathEscape(id), nil); c == 200 && json.Unmarshal(db, &d) == nil {
				ob := oldBooking(d)
				ob["ok"] = true
				if stage == "departed" {
					ob["origin"] = map[string]string{"company": "COMPANY", "previous": "PREV_BOOKING", "outside": "OUTSIDE"}[body["origin"].(string)]
				}
				httpx.JSON(w, 200, ob)
				return
			}
			httpx.JSON(w, 200, map[string]bool{"ok": true})
		})
	}
	// دليل المرحلة بالقديم چان طلب ثاني بعد الزر — بـv2 الوقت والموقع راحوا ويا المرحلة نفسها
	s.handle("POST /api/v1/old/bookings/{id}/stage-proof", bookings.ActField, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"ok": true, "verdict": "OK", "distanceM": nil})
	})
}

// departOrigin منين انطلق الكادر: إذا خلّص حجز ثاني اليوم = «من حجز سابق»، وإلا «من الشركة» —
// نفس قاعدة القديم (چان يحسبها السيرفر، الفني ما يختار).
func (s *Service) departOrigin(r *http.Request, booking string) string {
	var n int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM booking_stages WHERE by_id = $1 AND stage = 'finished' AND booking_id::text <> $2
		AND (at AT TIME ZONE 'Asia/Baghdad')::date = (now() AT TIME ZONE 'Asia/Baghdad')::date`, core.ActorFrom(r.Context()).ID, booking).Scan(&n)
	if n > 0 {
		return "previous"
	}
	return "company"
}
