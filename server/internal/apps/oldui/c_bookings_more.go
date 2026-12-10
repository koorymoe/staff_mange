package oldui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/platform/httpx"
)

// قصة الحجز (history/timeline) وطلب الحذف بالقديم ← أحداث الحجز وإلغاؤه بـv2.
// طلب الحذف بالقديم چان ينتظر موافقة؛ بـv2 ماسك «إدارة الحجوزات» يلغي بسبب مباشرة (والحجز يبقى بالسجل «ملغي»).

type v2Event struct {
	Kind   string          `json:"kind"`
	From   *string         `json:"from"`
	To     *string         `json:"to"`
	Data   json.RawMessage `json:"data"`
	Reason *string         `json:"reason"`
	By     *string         `json:"by"`
	At     time.Time       `json:"at"`
}

var eventKindAr = map[string]string{"created": "انسجل", "crew": "تغيير الكادر", "duplicate_requested": "طلب «مكرر»", "line_removed": "شيل بند", "lines_added": "إضافة بنود",
	"location": "تحديد الموقع", "photo": "صورة", "postpone": "تأجيل", "postpone_requested": "طلب تأجيل", "report": "تقرير العمل", "return": "رجعة",
	"stage": "مرحلة", "status": "الحالة", "tech_crew": "التقنيين: يحتاج طاقم", "tech_visit": "التقنيين: زيارة", "transfer": "ترحيل"}

func eventText(e v2Event) (string, string) {
	title := eventKindAr[e.Kind]
	if title == "" {
		title = e.Kind
	}
	switch e.Kind {
	case "status":
		if e.To != nil {
			title = "صار " + bookings.StatusAr[*e.To]
		}
	case "stage":
		if e.To != nil {
			title = bookings.StageAr[*e.To]
		}
	case "transfer":
		var d struct {
			To string `json:"to"`
		}
		if json.Unmarshal(e.Data, &d) == nil && d.To != "" {
			title += " ← " + map[string]string{"projects": "المشاريع", "technicians": "التقنيين"}[d.To]
		}
	}
	return title, sval(e.Reason)
}

// bookingEvents أحداث الحجز من مسار v2 اللي يفتحه الشخص (كل الحجوزات، وإلا حجوزاته هو).
func (s *Service) bookingEvents(w http.ResponseWriter, r *http.Request, id string) (string, []v2Event, bool) {
	var d struct {
		Code   string    `json:"code"`
		Events []v2Event `json:"events"`
	}
	path := "/api/v1/bookings/" + url.PathEscape(id)
	if c, _ := s.fwd(r, "GET", path, nil); c != 200 {
		path = "/api/v1/me/bookings/" + url.PathEscape(id)
	}
	if !s.get(w, r, "GET", path, nil, &d) {
		return "", nil, false
	}
	return d.Code, d.Events, true
}

func (s *Service) mountBookingsMore() {
	s.handle("GET /api/v1/old/bookings/{id}/history", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		_, evs, ok := s.bookingEvents(w, r, r.PathValue("id"))
		if !ok {
			return
		}
		out := []map[string]any{}
		for _, e := range evs {
			t, d := eventText(e)
			if d != "" {
				t += " — " + d
			}
			out = append(out, map[string]any{"at": e.At, "by": sval(e.By), "text": t})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/bookings/{id}/timeline", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		code, evs, ok := s.bookingEvents(w, r, r.PathValue("id"))
		if !ok {
			return
		}
		out := []map[string]any{}
		for _, e := range evs {
			t, d := eventText(e)
			out = append(out, map[string]any{"at": e.At, "kind": strings.ToUpper(e.Kind), "title": t, "detail": d, "actor": sval(e.By)})
		}
		httpx.JSON(w, 200, map[string]any{"bookingId": r.PathValue("id"), "code": code, "events": out, "delays": []any{}})
	})
	s.handle("POST /api/v1/old/bookings/{id}/delete-request", bookings.ActManage, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		reason := strings.TrimSpace(str(in, "reason"))
		if lbl := map[string]string{"RECURRING_DUPLICATE": "مكرر", "CUSTOMER_CANCEL": "الزبون ألغى", "DATA_CORRECTION": "تصحيح بيانات", "CUSTOMER_INQUIRY": "استفسار مو حجز"}[str(in, "requestType")]; lbl != "" {
			reason = strings.TrimSpace(lbl + ": " + reason)
		}
		id := r.PathValue("id")
		if !s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/cancel", map[string]any{"reason": reason}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]any{"id": id, "bookingId": id, "reason": reason, "status": "APPROVED", "statusLabel": "انلغى", "decisionNote": nil, "createdAt": time.Now()})
	})
}
