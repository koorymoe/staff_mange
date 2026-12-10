package oldui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// ═══ التنسيق القديم خطوة خطوة ← تثبيت v2 بخطوة وحدة ═══
// «تثبيت» و«الموعد» و«تكليف الفني» تنحفظ بالمسودة؛ أول ما يكمل (مثبّت + موعد + ليدر) التثبيت الحقيقي يصير بـv2
// (POST /bookings/{id}/confirm: الموعد والكادر سوا، ويا كل قواعده — تعارض الكادر، الموعد مو بالماضي…).
// بعد التثبيت، الموعد = تأجيل v2 والكادر = تغيير كادر v2 (بسبب).

var roleSlot = map[string]int{"TECH_1": 0, "TECH_2": 1, "TECH_3": 2}

// overlay يطبّق المسودة على حجز القديم (الحجز اللي بعده ما انثبّت بـv2 بس).
func (s *Service) overlay(ctx context.Context, items []map[string]any, v2status map[any]string) {
	ids := []string{}
	for _, it := range items {
		if st := v2status[it["id"]]; st == "new" || st == "waiting" {
			ids = append(ids, str(it, "id"))
		}
	}
	ds, err := s.drafts(ctx, ids)
	if err != nil || len(ds) == 0 {
		return
	}
	people := []string{}
	for _, d := range ds {
		people = append(people, d.HelperIDs...)
		if d.LeaderID != nil {
			people = append(people, *d.LeaderID)
		}
		if d.ConfirmedBy != nil {
			people = append(people, *d.ConfirmedBy)
		}
	}
	names := map[string]string{}
	if rows, err := s.DB.QueryContext(ctx, `SELECT id::text, display_name FROM accounts WHERE id::text = ANY ($1)`, pq.Array(people)); err == nil {
		for rows.Next() {
			var id, n string
			if rows.Scan(&id, &n) == nil {
				names[id] = n
			}
		}
		rows.Close()
	}
	for _, it := range items {
		d, ok := ds[str(it, "id")]
		if !ok || d.AppliedAt != nil {
			continue
		}
		if d.ScheduledAt != nil {
			it["scheduledAt"] = d.ScheduledAt
		}
		if d.ConfirmedAt == nil {
			continue
		}
		it["status"], it["confirmedAt"], it["confirmedByName"], it["adminNotes"] = "CONFIRMED", d.ConfirmedAt, names[deref(d.ConfirmedBy)], d.Note
		as := []map[string]any{}
		crew := append([]string{deref(d.LeaderID)}, d.HelperIDs...)
		for i, id := range crew {
			if id == "" {
				continue
			}
			as = append(as, map[string]any{"id": str(it, "id") + ":" + id, "role": []string{"TECH_1", "TECH_2", "TECH_3"}[i],
				"employee": map[string]any{"id": id, "name": names[id]}})
		}
		it["assignments"] = as
		if d.LeaderID != nil {
			it["completionState"], it["leaderName"] = "ASSIGNED", names[*d.LeaderID]
		}
	}
}

// oneOld حجز واحد بشكل القديم ويا المسودة.
func (s *Service) oneOld(r *http.Request, id string) (map[string]any, bool) {
	var d map[string]any
	c, b := s.fwd(r, "GET", "/api/v1/bookings/"+url.PathEscape(id), nil)
	if c != 200 || json.Unmarshal(b, &d) != nil {
		return nil, false
	}
	ob := oldBooking(d)
	s.overlay(r.Context(), []map[string]any{ob}, map[any]string{d["id"]: str(d, "status")})
	return ob, true
}

func mountCoord(s *Service) {
	v2 := func(r *http.Request, id string) (map[string]any, bool) {
		var d map[string]any
		c, b := s.fwd(r, "GET", "/api/v1/bookings/"+url.PathEscape(id), nil)
		return d, c == 200 && json.Unmarshal(b, &d) == nil
	}
	reply := func(w http.ResponseWriter, r *http.Request, id string) {
		if ob, ok := s.oneOld(r, id); ok {
			httpx.JSON(w, 200, ob)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	}
	// tryApply: المسودة كملت ← تثبيت v2. فشل v2 (تعارض…) يرجع للشاشة برسالته، والمسودة تبقى.
	tryApply := func(w http.ResponseWriter, r *http.Request, id string, d draft) bool {
		if d.ConfirmedAt == nil || d.ScheduledAt == nil || d.LeaderID == nil {
			return true
		}
		at := d.ScheduledAt.In(baghdad)
		body := map[string]any{"date": at.Format("2006-01-02"), "start": at.Format("15:04"), "duration": 0, "leader": *d.LeaderID, "helpers": d.HelperIDs}
		if !s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/confirm", body, nil) {
			return false
		}
		if err := s.markApplied(r.Context(), core.ActorFrom(r.Context()), id); err != nil {
			httpx.Fail(w, err)
			return false
		}
		return true
	}
	confirmed := func(d map[string]any) bool { st := str(d, "status"); return st == "confirmed" || st == "in_progress" }

	s.handle("PUT /api/v1/old/bookings/{id}/confirm", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		id, in := r.PathValue("id"), readBody(r)
		if in["transferToProjects"] == true { // ترحيل لإدارة المشاريع = ترحيل v2
			if s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/transfer", map[string]any{"to": "projects", "reason": "ترحيل من التثبيت"}, nil) {
				reply(w, r, id)
			}
			return
		}
		a := core.ActorFrom(r.Context())
		note, _ := in["adminNotes"].(string)
		d, err := s.editDraft(r.Context(), a, id, "confirm", func(d *draft) error {
			now := time.Now()
			d.ConfirmedBy, d.ConfirmedAt = &a.ID, &now
			if note != "" {
				d.Note = &note
			}
			return nil
		})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if tryApply(w, r, id, d) {
			reply(w, r, id)
		}
	})
	s.handle("PUT /api/v1/old/bookings/{id}/schedule", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		id, in := r.PathValue("id"), readBody(r)
		raw, _ := in["scheduledAt"].(string)
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			if at, err = time.ParseInLocation("2006-01-02T15:04", raw, baghdad); err != nil {
				httpx.Error(w, 400, "الموعد مو مفهوم")
				return
			}
		}
		if cur, ok := v2(r, id); ok && confirmed(cur) { // مثبّت بـv2 = تأجيل v2
			b := at.In(baghdad)
			if s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/postpone",
				map[string]any{"date": b.Format("2006-01-02"), "start": b.Format("15:04"), "duration": 0, "reason": "تعديل الموعد من التنسيق"}, nil) {
				reply(w, r, id)
			}
			return
		}
		d, err := s.editDraft(r.Context(), core.ActorFrom(r.Context()), id, "schedule", func(d *draft) error { d.ScheduledAt = &at; return nil })
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if tryApply(w, r, id, d) {
			reply(w, r, id)
		}
	})
	// التأجيل بسبب (القديم) = تأجيل v2: لحد ٣ أيام مباشر، وأكثر يروح موافقة (v2 يقرر)
	s.handle("PUT /api/v1/old/bookings/{id}/postpone", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		id, in := r.PathValue("id"), readBody(r)
		raw, _ := in["scheduledAt"].(string)
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			if at, err = time.ParseInLocation("2006-01-02T15:04", raw, baghdad); err != nil {
				httpx.Error(w, 400, "الموعد مو مفهوم")
				return
			}
		}
		cur, ok := v2(r, id)
		if !ok {
			httpx.Error(w, 404, "الحجز مو موجود")
			return
		}
		if !confirmed(cur) {
			httpx.Error(w, 400, "التأجيل للحجز المثبّت — الحجز الجديد عدّل موعده من التنسيق")
			return
		}
		b := at.In(baghdad)
		if s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/postpone",
			map[string]any{"date": b.Format("2006-01-02"), "start": b.Format("15:04"), "duration": 0, "reason": str(in, "reason")}, nil) {
			reply(w, r, id)
		}
	})
	assign := func(w http.ResponseWriter, r *http.Request, id, role, emp string) {
		slot, ok := roleSlot[role]
		if !ok {
			httpx.Error(w, 400, "الخانة مو معروفة")
			return
		}
		set := func(crew []string) []string { // [ليدر، مساعد، مساعد]
			for len(crew) < 3 {
				crew = append(crew, "")
			}
			for i := range crew {
				if crew[i] == emp && emp != "" && i != slot {
					crew[i] = ""
				}
			}
			crew[slot] = emp
			return crew
		}
		if cur, ok := v2(r, id); ok && confirmed(cur) { // مثبّت = تغيير كادر v2
			crew := []string{"", "", ""}
			hi := 1
			if cs, ok := cur["crew"].([]any); ok {
				for _, c := range cs {
					cm, _ := c.(map[string]any)
					if str(cm, "role") == "leader" {
						crew[0] = str(cm, "accountId")
					} else if hi < 3 {
						crew[hi] = str(cm, "accountId")
						hi++
					}
				}
			}
			crew = set(crew)
			if crew[0] == "" {
				httpx.Error(w, 400, "الحجز المثبّت لازم يبقى إله ليدر — بدّله بدل ما تشيله")
				return
			}
			helpers := []string{}
			for _, h := range crew[1:] {
				if h != "" {
					helpers = append(helpers, h)
				}
			}
			if s.get(w, r, "PUT", "/api/v1/bookings/"+url.PathEscape(id)+"/crew", map[string]any{"leader": crew[0], "helpers": helpers, "reason": "تكليف من التنسيق"}, nil) {
				reply(w, r, id)
			}
			return
		}
		d, err := s.editDraft(r.Context(), core.ActorFrom(r.Context()), id, "assign", func(d *draft) error {
			crew := set(append([]string{deref(d.LeaderID)}, d.HelperIDs...))
			d.LeaderID = nil
			if crew[0] != "" {
				d.LeaderID = &crew[0]
			}
			d.HelperIDs = []string{}
			for _, h := range crew[1:] {
				if h != "" {
					d.HelperIDs = append(d.HelperIDs, h)
				}
			}
			return nil
		})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if tryApply(w, r, id, d) {
			reply(w, r, id)
		}
	}
	s.handle("PUT /api/v1/old/bookings/{id}/assign", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		emp, _ := in["employeeId"].(string)
		role, _ := in["role"].(string)
		if emp == "" {
			httpx.Error(w, 400, "اختار الموظف")
			return
		}
		assign(w, r, r.PathValue("id"), role, emp)
	})
	s.handle("DELETE /api/v1/old/bookings/{id}/assign", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		assign(w, r, r.PathValue("id"), r.URL.Query().Get("role"), "")
	})
}
