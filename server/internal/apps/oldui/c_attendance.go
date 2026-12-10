package oldui

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/leaves"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ الدوام ═══
// بـv2 (قواعد الدوام المعتمدة 12-02): الحضور من شبكة الشركة أو أول شغلة بالميدان، والانصراف تلقائي بنهاية الشفت.
// فالبوابة القديمة ما تقفل الشاشات (الفني بالميدان ما يگدر يسجل من الشبكة)، وزر الحضور ينادي تسجيل v2،
// وزر الانصراف يوضّح إنه تلقائي — ما نسجّل وقت مو حقيقي (لا تقرّب ولا تخمّن).

type v2Day struct {
	Date     string     `json:"date"`
	Status   string     `json:"status"`
	CheckIn  *time.Time `json:"checkIn"`
	CheckOut *time.Time `json:"checkOut"`
	Shift    string     `json:"shift"`
}
type v2Month struct {
	Days     []v2Day `json:"days"`
	Schedule *struct {
		Kind  string `json:"kind"`
		Shift string `json:"shift"`
		Start int    `json:"start"`
		End   int    `json:"end"`
	} `json:"schedule"`
}

var baghdad = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Baghdad"); err == nil {
		return l
	}
	return time.FixedZone("Asia/Baghdad", 3*3600)
}()

func hm(min int) string { return fmt.Sprintf("%02d:%02d", (min/60)%24, min%60) }

func label(min int) string {
	h, m := (min/60)%24, min%60
	suf := "ص"
	if h >= 12 {
		suf = "م"
	}
	if h > 12 {
		h -= 12
	}
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d %s", h, m, suf)
}

func (s *Service) today(w http.ResponseWriter, r *http.Request) (*v2Month, *v2Day, bool) {
	var m v2Month
	if !s.get(w, r, "GET", "/api/v1/me/attendance", nil, &m) {
		return nil, nil, false
	}
	day := time.Now().In(baghdad).Format("2006-01-02")
	for i := range m.Days {
		if m.Days[i].Date == day {
			return &m, &m.Days[i], true
		}
	}
	return &m, &v2Day{Date: day}, true
}

func record(a core.Actor, name string, d *v2Day) map[string]any {
	var out any
	if d.CheckOut != nil && d.CheckOut.Before(time.Now()) {
		out = d.CheckOut
	}
	return map[string]any{"id": a.ID + ":" + d.Date, "employeeId": a.ID, "checkIn": d.CheckIn, "checkOut": out, "date": d.Date,
		"employee": map[string]string{"id": a.ID, "name": name}}
}

func mountAttendance(s *Service) {
	nameOf := func(r *http.Request) string {
		var n string
		_ = s.DB.QueryRowContext(r.Context(), `SELECT display_name FROM accounts WHERE id = $1`, core.ActorFrom(r.Context()).ID).Scan(&n)
		return n
	}
	s.handle("GET /api/v1/old/attendance/gate", attendance.ActMine, func(w http.ResponseWriter, r *http.Request) {
		m, d, ok := s.today(w, r)
		if !ok {
			return
		}
		g := map[string]any{"required": false, "offer": false, "afterShift": false, "evening": false,
			"open": d.CheckIn != nil && (d.CheckOut == nil || d.CheckOut.After(time.Now())), "shiftStart": "", "shiftEnd": "", "endLabel": ""}
		if sc := m.Schedule; sc != nil && sc.Kind != "flexible" {
			g["shiftStart"], g["shiftEnd"], g["startLabel"], g["endLabel"], g["evening"] = hm(sc.Start), hm(sc.End), label(sc.Start), label(sc.End), sc.Shift == "evening"
			g["afterShift"] = d.CheckOut != nil && d.CheckOut.Before(time.Now())
		}
		httpx.JSON(w, 200, g)
	})
	s.handle("GET /api/v1/old/attendance/open", attendance.ActMine, func(w http.ResponseWriter, r *http.Request) {
		_, d, ok := s.today(w, r)
		if !ok {
			return
		}
		a := core.ActorFrom(r.Context())
		res := map[string]any{"open": nil, "sessions": []any{}, "totalMinutes": 0, "isOpen": false}
		if d.CheckIn != nil {
			rec := record(a, nameOf(r), d)
			end := time.Now()
			if d.CheckOut != nil && d.CheckOut.Before(end) {
				end = *d.CheckOut
			}
			res["sessions"], res["totalMinutes"] = []any{rec}, int(end.Sub(*d.CheckIn).Minutes())
			if rec["checkOut"] == nil {
				res["open"], res["isOpen"] = rec, true
			}
		}
		httpx.JSON(w, 200, res)
	})
	s.handle("POST /api/v1/old/attendance/checkin", attendance.ActCheckIn, func(w http.ResponseWriter, r *http.Request) {
		var res struct {
			CheckedIn bool       `json:"checkedIn"`
			At        *time.Time `json:"at"`
			Note      string     `json:"note"`
		}
		if !s.get(w, r, "POST", "/api/v1/me/attendance/check-in", nil, &res) {
			return
		}
		if !res.CheckedIn {
			msg := res.Note
			if msg == "" {
				msg = "الحضور يتسجل من شبكة الشركة، أو تلقائياً من أول شغلة بالميدان"
			}
			httpx.Error(w, 400, msg)
			return
		}
		a := core.ActorFrom(r.Context())
		httpx.JSON(w, 200, record(a, nameOf(r), &v2Day{Date: res.At.In(baghdad).Format("2006-01-02"), CheckIn: res.At}))
	})
	s.handle("POST /api/v1/old/attendance/checkout", attendance.ActCheckIn, func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, 400, "الانصراف صار يتسجل تلقائياً بنهاية شفتك — ما يحتاج تسوي شي")
	})

	// سجل الشهر: نفس حساب v2 (Month) — الانصراف المحسوب بنهاية الشفت يطلع «مفترض» مثل ما چان القديم يأشّره
	s.handle("GET /api/v1/old/attendance/employee/{id}", attendance.ActMine, func(w http.ResponseWriter, r *http.Request) {
		a := core.ActorFrom(r.Context())
		id, month := r.PathValue("id"), r.URL.Query().Get("month")
		path := "/api/v1/me/attendance?month=" + url.QueryEscape(month)
		if id != a.ID {
			path = "/api/v1/attendance/accounts/" + url.PathEscape(id) + "?month=" + url.QueryEscape(month)
		}
		var m struct {
			Days []struct {
				v2Day
				LateMin int `json:"lateMin"`
			} `json:"days"`
		}
		if !s.get(w, r, "GET", path, nil, &m) {
			return
		}
		var name string
		_ = s.DB.QueryRowContext(r.Context(), `SELECT display_name FROM accounts WHERE id = $1`, id).Scan(&name)
		who := core.Actor{ID: id}
		days, present, total := []map[string]any{}, 0, 0
		now := time.Now()
		for _, d := range m.Days {
			if d.CheckIn == nil {
				continue
			}
			rec := record(who, name, &d.v2Day)
			end, open := now, true
			if d.CheckOut != nil && d.CheckOut.Before(now) {
				end, open = *d.CheckOut, false
			}
			min := int(end.Sub(*d.CheckIn).Minutes())
			present++
			total += min
			days = append(days, map[string]any{"date": d.Date, "sessions": []any{rec}, "firstCheckIn": d.CheckIn, "lastCheckOut": rec["checkOut"],
				"stillOpen": open, "totalMinutes": min, "assumed": !open, "late": d.LateMin > 0})
		}
		httpx.JSON(w, 200, map[string]any{"employeeId": id, "month": month, "days": days, "daysPresent": present, "totalMinutes": total})
	})

	// ═══ الإجازات (الموظف) ═══ القديم: عادية/مستعجلة؛ v2: نوع الإجازة (الاعتيادية = أول نوع باليوم)
	type v2Leave struct {
		ID        string     `json:"id"`
		AccountID string     `json:"accountId"`
		Name      string     `json:"name"`
		TypeName  string     `json:"typeName"`
		Start     string     `json:"start"`
		End       string     `json:"end"`
		Amount    float64    `json:"amount"`
		Reason    *string    `json:"reason"`
		Status    string     `json:"status"`
		CreatedAt time.Time  `json:"createdAt"`
		DecidedAt *time.Time `json:"decidedAt"`
	}
	type v2Mine struct {
		Requests []v2Leave `json:"requests"`
		Types    []struct {
			ID        string `json:"id"`
			Unit      string `json:"unit"`
			SortOrder int    `json:"sortOrder"`
			Active    bool   `json:"active"`
		} `json:"types"`
	}
	statusAr := map[string][2]string{"pending": {"PENDING", "بانتظار الموافقة"}, "approved": {"APPROVED", "موافق عليها"},
		"rejected": {"REJECTED", "مرفوضة"}, "withdrawn": {"CANCELLED", "ملغية"}}
	conv := func(l v2Leave) map[string]any {
		st := statusAr[l.Status]
		return map[string]any{"id": l.ID, "employeeId": l.AccountID, "employeeName": l.Name, "employeeRole": "", "startDate": l.Start, "endDate": l.End,
			"days": l.Amount, "reason": l.Reason, "route": "MORNING", "routeLabel": "", "kind": "REGULAR", "kindLabel": l.TypeName,
			"status": st[0], "statusLabel": st[1], "decidedAt": l.DecidedAt, "createdAt": l.CreatedAt}
	}
	s.handle("GET /api/v1/old/leaves/mine", leaves.ActMine, func(w http.ResponseWriter, r *http.Request) {
		var m v2Mine
		if !s.get(w, r, "GET", "/api/v1/me/leaves", nil, &m) {
			return
		}
		out := make([]map[string]any, 0, len(m.Requests))
		for _, l := range m.Requests {
			out = append(out, conv(l))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/leaves", leaves.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		var m v2Mine
		if !s.get(w, r, "GET", "/api/v1/me/leaves", nil, &m) {
			return
		}
		typeID, best := "", 1<<30
		for _, t := range m.Types {
			if t.Active && t.Unit == "day" && t.SortOrder < best {
				typeID, best = t.ID, t.SortOrder
			}
		}
		start, _ := in["startDate"].(string)
		end, _ := in["endDate"].(string)
		if end == "" {
			end = start
		}
		reason, _ := in["reason"].(string)
		if k, _ := in["kind"].(string); k == "URGENT" && reason != "" {
			reason = "(مستعجلة) " + reason
		}
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", "/api/v1/me/leaves", map[string]any{"typeId": typeID, "start": start, "end": end, "reason": reason}, &res) {
			return
		}
		if !s.get(w, r, "GET", "/api/v1/me/leaves", nil, &m) {
			return
		}
		for _, l := range m.Requests {
			if l.ID == res.ID {
				httpx.JSON(w, 201, conv(l))
				return
			}
		}
		httpx.JSON(w, 201, map[string]string{"id": res.ID})
	})
	s.handle("DELETE /api/v1/old/leaves/{id}", leaves.ActMine, func(w http.ResponseWriter, r *http.Request) {
		if s.get(w, r, "POST", "/api/v1/me/leaves/"+url.PathEscape(r.PathValue("id"))+"/withdraw", map[string]any{"note": "سحبها من الواجهة"}, nil) {
			httpx.JSON(w, 200, map[string]bool{"ok": true})
		}
	})
}
