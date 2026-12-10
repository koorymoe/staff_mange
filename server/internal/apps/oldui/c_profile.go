package oldui

import (
	"net/http"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// صفحة «ملفي» (me/profile): المعلومات من نفس «أنا» القديم، والراتب من راتبه بـv2، والحضور من حضوره بـv2.
// الخصومات = فاضية دائماً (ماكو غرامات فلوس).
func (s *Service) mountProfile() {
	s.handle("GET /api/v1/old/me/profile", ActMe, func(w http.ResponseWriter, r *http.Request) {
		a := core.ActorFrom(r.Context())
		e, err := s.Me(r.Context(), a)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		var created time.Time
		_ = s.DB.QueryRowContext(r.Context(), `SELECT created_at FROM accounts WHERE id = $1`, a.ID).Scan(&created)
		salary := e.Salary
		var sal struct {
			Salary *int64 `json:"salary"`
		}
		if c, b := s.fwd(r, "GET", "/api/v1/me/salary", nil); c == 200 && jsonUnmarshal(b, &sal) == nil && sal.Salary != nil {
			salary = sal.Salary
		}
		info := map[string]any{"name": e.Name, "username": e.Username, "phone": e.Phone, "email": e.Email, "role": e.Role, "jobTitle": e.JobTitle,
			"certificate": e.Certificate, "salary": salary, "shift": e.Shift, "shiftStart": e.ShiftStart, "shiftEnd": e.ShiftEnd, "hireDate": e.HireDate,
			"contractEnd": nil, "experienceYears": e.ExperienceYears, "hasDrivingLicense": e.HasDrivingLicense, "isLeader": e.IsLeader, "createdAt": created}
		att := []map[string]any{}
		var m struct {
			Days []struct {
				Date     string     `json:"date"`
				CheckIn  *time.Time `json:"checkIn"`
				CheckOut *time.Time `json:"checkOut"`
			} `json:"days"`
		}
		if c, b := s.fwd(r, "GET", "/api/v1/me/attendance", nil); c == 200 && jsonUnmarshal(b, &m) == nil {
			for i := len(m.Days) - 1; i >= 0; i-- {
				d := m.Days[i]
				if d.CheckIn == nil {
					continue
				}
				var min any
				if d.CheckOut != nil {
					min = int(d.CheckOut.Sub(*d.CheckIn).Minutes())
				}
				att = append(att, map[string]any{"day": d.Date, "checkIn": d.CheckIn, "checkOut": d.CheckOut, "minutes": min})
			}
		}
		httpx.JSON(w, 200, map[string]any{"info": info, "attendance": att, "deductions": []any{}})
	})
}
