package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/repository"
)

// ═══ ساعات العمل من البيت ═══
// صلاحية «remote_hours_manage»: المسؤول يضيف ساعات/دقائق/ثواني لموظف بيوم
// معيّن، والنظام يجمع، وبنهاية الشهر ينزّل Excel. الحارس بـmain.go.
type RemoteHoursHandler struct {
	repo *repository.RemoteHoursRepository
	// مسار الوكيل (remote_hours_agent.go) — فاضي = مطفي
	agentToken, agentEmployee string
}

func NewRemoteHoursHandler(r *repository.RemoteHoursRepository) *RemoteHoursHandler {
	return &RemoteHoursHandler{repo: r}
}

var baghdad, _ = time.LoadLocation("Asia/Baghdad")

// month الفترة المطلوبة، وإلا الفترة الحالية حسب يوم البداية بالإعدادات.
func (h *RemoteHoursHandler) month(r *http.Request) string {
	m := r.URL.Query().Get("month")
	if _, err := time.Parse("2006-01", m); err != nil {
		return repository.PeriodOf(time.Now().In(baghdad), h.repo.Config().PeriodStartDay)
	}
	return m
}

// configJSON الإعداد ويا الفترة الحالية وموعد رفعها — حتى الصفحة تعرضها.
func (h *RemoteHoursHandler) configJSON() map[string]any {
	c := h.repo.Config()
	now := time.Now().In(baghdad)
	cur := repository.PeriodOf(now, c.PeriodStartDay)
	from, to := repository.PeriodRange(cur, c.PeriodStartDay)
	return map[string]any{
		"config": c, "period": cur,
		"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"),
		"closeAt": repository.CloseMoment(cur, c, baghdad).Format("2006-01-02 15:04"),
	}
}

// GET /api/remote-hours/config
func (h *RemoteHoursHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, h.configJSON())
}

// PUT /api/remote-hours/config (دازاي 11-26) الأدمن يحدد من ياهو يوم تبدي الفترة وشوكت ينرفعن.
func (h *RemoteHoursHandler) PutConfig(w http.ResponseWriter, r *http.Request) {
	var c repository.RemoteHoursConfig
	if err := DecodeJSON(r, &c); err != nil || !c.Valid() {
		WriteError(w, http.StatusBadRequest, "الأيام من 1 إلى 28 والساعة من 0 إلى 23")
		return
	}
	if err := h.repo.SaveConfig(c, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	WriteJSON(w, http.StatusOK, h.configJSON())
}

// HMS ثواني ← «س:د:ث» (الساعات ممكن تعدّي ٢٤ بمجموع الشهر).
func HMS(sec int) string {
	return fmt.Sprintf("%d:%02d:%02d", sec/3600, (sec%3600)/60, sec%60)
}

type addBody struct {
	EmployeeID string  `json:"employeeId"`
	Date       string  `json:"date"`
	Hours      int     `json:"hours"`
	Minutes    int     `json:"minutes"`
	Seconds    int     `json:"seconds"`
	Note       *string `json:"note"`
}

// add التحقق والحفظ — مشترك بين المسؤول («لأي موظف») والموظف («لنفسه»).
func (h *RemoteHoursHandler) add(w http.ResponseWriter, r *http.Request, b addBody) {
	h.addFrom(w, b, middleware.EmployeeIDFromContext(r), "MANUAL")
}

// addFrom التحقق والحفظ بمصدر (MANUAL من الشاشة، AGENT من Claude).
func (h *RemoteHoursHandler) addFrom(w http.ResponseWriter, b addBody, byID, source string) {
	day, err := time.ParseInLocation("2006-01-02", b.Date, baghdad)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "التاريخ غير صحيح")
		return
	}
	if day.After(time.Now().In(baghdad)) {
		WriteError(w, http.StatusBadRequest, "لا يمكنك تسجيل ساعات ليوم لم يأتِ بعد")
		return
	}
	if b.Hours < 0 || b.Minutes < 0 || b.Seconds < 0 || b.Minutes > 59 || b.Seconds > 59 {
		WriteError(w, http.StatusBadRequest, "الدقائق والثواني من 0 إلى 59، ولا أرقام سالبة")
		return
	}
	total := b.Hours*3600 + b.Minutes*60 + b.Seconds
	if total <= 0 {
		WriteError(w, http.StatusBadRequest, "اكتب المدة")
		return
	}
	if !h.repo.EmployeeActive(b.EmployeeID) {
		WriteError(w, http.StatusBadRequest, "الموظف غير موجود أو حسابه موقوف")
		return
	}
	if already := h.repo.DaySeconds(b.EmployeeID, b.Date); already+total > 24*3600 {
		WriteError(w, http.StatusBadRequest, fmt.Sprintf("مجموع هذا اليوم يصبح %s — أكثر من ٢٤ ساعة. المسجّل سابقاً: %s", HMS(already+total), HMS(already)))
		return
	}
	if b.Note != nil {
		n := strings.TrimSpace(*b.Note)
		b.Note = &n
	}
	id, err := h.repo.CreateFrom(b.EmployeeID, b.Date, total, b.Note, byID, source)
	if errors.Is(err, repository.ErrAgentDayCap) {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, repository.ErrAgentKeyUsed) {
		WriteJSON(w, http.StatusOK, map[string]any{"duplicate": true})
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "seconds": total})
}

// POST /api/remote-hours — المسؤول، لأي موظف.
func (h *RemoteHoursHandler) Create(w http.ResponseWriter, r *http.Request) {
	var b addBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	h.add(w, r, b)
}

// POST /api/remote-hours/mine — الموظف لنفسه بس (employeeId يتجاهل).
func (h *RemoteHoursHandler) AddMine(w http.ResponseWriter, r *http.Request) {
	var b addBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	b.EmployeeID = middleware.EmployeeIDFromContext(r)
	h.add(w, r, b)
}

// GET /api/remote-hours/mine — سجلاتي بالفترة المفتوحة + العدّاد.
func (h *RemoteHoursHandler) Mine(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	rows, err := h.repo.Open(me)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الساعات")
		return
	}
	total := 0
	for _, x := range rows {
		total += x.Seconds
	}
	WriteJSON(w, http.StatusOK, map[string]any{"entries": rows, "totalSeconds": total, "timer": h.timerView(me), "plan": h.repo.Plan(me)})
}

// ── العدّاد الحي (محفوظ بالخادم — التحديث أو سد الجهاز ما يضيّعه) ──

func (h *RemoteHoursHandler) timerView(emp string) map[string]any {
	t := h.repo.Timer(emp)
	elapsed := t.Accumulated
	if t.StartedAt != nil {
		elapsed += int(time.Since(*t.StartedAt).Seconds())
	}
	return map[string]any{"running": t.StartedAt != nil, "elapsed": elapsed, "startedAt": t.StartedAt}
}

// POST /api/remote-hours/timer/{action} — start | pause | finish
func (h *RemoteHoursHandler) TimerAction(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	t := h.repo.Timer(me)
	now := time.Now()
	switch r.PathValue("action") {
	case "start":
		if t.StartedAt == nil {
			if err := h.repo.SaveTimer(me, &now, t.Accumulated); err != nil {
				WriteError(w, http.StatusInternalServerError, "تعذر تشغيل العدّاد")
				return
			}
		}
	case "pause":
		if t.StartedAt != nil {
			acc := t.Accumulated + int(now.Sub(*t.StartedAt).Seconds())
			if err := h.repo.SaveTimer(me, nil, acc); err != nil {
				WriteError(w, http.StatusInternalServerError, "تعذر إيقاف العدّاد")
				return
			}
		}
	case "finish":
		// إنهاء: الوقت ينضاف لجدول الساعات (بيوم اليوم) والعدّاد يتصفّر.
		var b struct {
			Note *string `json:"note"`
		}
		_ = DecodeJSON(r, &b)
		total := t.Accumulated
		if t.StartedAt != nil {
			total += int(now.Sub(*t.StartedAt).Seconds())
		}
		if total <= 0 {
			WriteError(w, http.StatusBadRequest, "العدّاد صفر — لا يوجد ما يُحفظ")
			return
		}
		date := now.In(baghdad).Format("2006-01-02")
		if room := 24*3600 - h.repo.DaySeconds(me, date); total > room {
			total = room // ما يعدّي ٢٤ ساعة باليوم
		}
		if total > 0 {
			if b.Note != nil {
				n := strings.TrimSpace(*b.Note)
				b.Note = &n
			}
			if _, err := h.repo.CreateFrom(me, date, total, b.Note, me, "TIMER"); err != nil {
				WriteError(w, http.StatusInternalServerError, "تعذر حفظ الساعات")
				return
			}
		}
		if err := h.repo.SaveTimer(me, nil, 0); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر تصفير العدّاد")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"saved": total, "timer": h.timerView(me)})
		return
	default:
		WriteError(w, http.StatusBadRequest, "إجراء غير معروف")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"timer": h.timerView(me)})
}

// POST /api/remote-hours/reset — المسؤول، من يوم ٢٧ وطالع.
// ما يحذف: يسكّر الفترة، فالعدّادات تبدي من صفر والسجلات تبقى بالإكسل.
func (h *RemoteHoursHandler) Reset(w http.ResponseWriter, r *http.Request) {
	// (دازاي 10-26) التصفير للمالك وحده، وبأي يوم
	if middleware.RoleFromContext(r) != "OWNER" {
		WriteError(w, http.StatusNotFound, "تصفير الساعات للمالك فقط")
		return
	}
	n, err := h.repo.CloseAll(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر التصفير")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"closed": n})
}

// GET /api/remote-hours?employeeId=&month=
func (h *RemoteHoursHandler) List(w http.ResponseWriter, r *http.Request) {
	var rows []repository.RemoteEntry
	var err error
	if r.URL.Query().Get("scope") == "month" {
		rows, err = h.repo.List(r.URL.Query().Get("employeeId"), h.month(r))
	} else { // الفترة المفتوحة (من آخر تصفير)
		rows, err = h.repo.Open(r.URL.Query().Get("employeeId"))
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الساعات")
		return
	}
	total := 0
	for _, x := range rows {
		total += x.Seconds
	}
	var plan any
	if e := r.URL.Query().Get("employeeId"); e != "" {
		plan = h.repo.Plan(e)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"entries": rows, "totalSeconds": total, "plan": plan})
}

// GET /api/remote-hours/summary?month=
func (h *RemoteHoursHandler) Summary(w http.ResponseWriter, r *http.Request) {
	var rows []repository.RemoteSummary
	var err error
	if r.URL.Query().Get("scope") == "month" {
		rows, err = h.repo.Summary(h.month(r))
	} else {
		rows, err = h.repo.OpenSummary()
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الملخص")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// DELETE /api/remote-hours/{id} — للي سجّلها أو للمدير.
func (h *RemoteHoursHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	by, ok := h.repo.AddedBy(id)
	if !ok {
		WriteError(w, http.StatusNotFound, "السجل غير موجود")
		return
	}
	role := middleware.RoleFromContext(r)
	if role != "ADMIN" && role != "OWNER" && by != middleware.EmployeeIDFromContext(r) {
		WriteError(w, http.StatusNotFound, "تحذف فقط الساعات التي سجّلتها أنت")
		return
	}
	if err := h.repo.Delete(id); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحذف")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /api/remote-hours/{id} — {hours, minutes, seconds, note}: نفس صلاحية الحذف.
func (h *RemoteHoursHandler) Update(w http.ResponseWriter, r *http.Request) {
	e, err := h.repo.Entry(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "السجل غير موجود")
		return
	}
	role := middleware.RoleFromContext(r)
	if role != "ADMIN" && role != "OWNER" && (e.AddedByID == nil || *e.AddedByID != middleware.EmployeeIDFromContext(r)) {
		WriteError(w, http.StatusNotFound, "تعدّل فقط الساعات التي سجّلتها أنت")
		return
	}
	var b addBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	if b.Hours < 0 || b.Minutes < 0 || b.Seconds < 0 || b.Minutes > 59 || b.Seconds > 59 {
		WriteError(w, http.StatusBadRequest, "الدقائق والثواني من 0 إلى 59، ولا أرقام سالبة")
		return
	}
	total := b.Hours*3600 + b.Minutes*60 + b.Seconds
	if total <= 0 {
		WriteError(w, http.StatusBadRequest, "اكتب المدة — وإذا تريد تشيله كله استعمل «حذف»")
		return
	}
	date := e.WorkDate.Format("2006-01-02")
	if others := h.repo.DaySeconds(e.EmployeeID, date) - e.Seconds; others+total > 24*3600 {
		WriteError(w, http.StatusBadRequest, fmt.Sprintf("مجموع هذا اليوم يصبح %s — أكثر من ٢٤ ساعة. الباقي المسجّل: %s", HMS(others+total), HMS(others)))
		return
	}
	note := e.Note
	if b.Note != nil {
		n := strings.TrimSpace(*b.Note)
		note = &n
	}
	if err := h.repo.Update(e.ID, total, note); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "seconds": total})
}

// GET /api/remote-hours/export?month=&employeeId=
func (h *RemoteHoursHandler) Export(w http.ResponseWriter, r *http.Request) {
	month := h.month(r)
	empID := r.URL.Query().Get("employeeId")
	rows, err := h.repo.List(empID, month)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الساعات")
		return
	}
	f := excelize.NewFile()
	body, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Horizontal: "right", WrapText: true}})
	put := func(sheet string, row int, vals ...any) {
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = f.SetCellValue(sheet, cell, v)
			if row > 1 {
				_ = f.SetCellStyle(sheet, cell, cell, body)
			}
		}
	}

	// ═══ يوم بيوم (دازاي 10-26: «اريد كل يوم وشكد اشتغل بيه») — أول ورقة تنفتح ═══
	daily := "يوم بيوم"
	f.SetSheetName("Sheet1", daily)
	_ = f.SetSheetView(daily, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	put(daily, 1, "الموظف", "التاريخ", "اليوم", "المدة (س:د:ث)", "بالساعات", "عدد التسجيلات", "ملاحظات")
	setExcelHeaderStyle(f, daily, "G")
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"EEF2F7"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right"}})
	boldRow := func(row int) {
		a, _ := excelize.CoordinatesToCellName(1, row)
		g, _ := excelize.CoordinatesToCellName(7, row)
		_ = f.SetCellStyle(daily, a, g, bold)
	}
	type dayAgg struct {
		sec, n int
		notes  []string
	}
	weekday := []string{"الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"}
	empOrder := []string{}
	empName := map[string]string{}
	empDays := map[string]map[string]*dayAgg{}
	for _, x := range rows {
		if _, ok := empDays[x.EmployeeID]; !ok {
			empDays[x.EmployeeID] = map[string]*dayAgg{}
			empName[x.EmployeeID] = x.EmployeeName
			empOrder = append(empOrder, x.EmployeeID)
		}
		d := x.WorkDate.Format("2006-01-02")
		a := empDays[x.EmployeeID][d]
		if a == nil {
			a = &dayAgg{}
			empDays[x.EmployeeID][d] = a
		}
		a.sec += x.Seconds
		a.n++
		if x.Note != nil && strings.TrimSpace(*x.Note) != "" {
			a.notes = append(a.notes, strings.TrimSpace(*x.Note))
		}
	}
	sort.SliceStable(empOrder, func(i, j int) bool { return empName[empOrder[i]] < empName[empOrder[j]] })
	row, allSec := 2, 0
	for _, id := range empOrder {
		days := make([]string, 0, len(empDays[id]))
		for d := range empDays[id] {
			days = append(days, d)
		}
		sort.Strings(days)
		empSec := 0
		for _, d := range days {
			a := empDays[id][d]
			wd := ""
			if t, err := time.Parse("2006-01-02", d); err == nil {
				wd = weekday[t.Weekday()]
			}
			put(daily, row, empName[id], d, wd, HMS(a.sec), fmt.Sprintf("%.2f", float64(a.sec)/3600), a.n, strings.Join(a.notes, " · "))
			empSec += a.sec
			row++
		}
		put(daily, row, "مجموع "+empName[id], fmt.Sprintf("%d يوم", len(days)), "", HMS(empSec), fmt.Sprintf("%.2f", float64(empSec)/3600), "", "")
		boldRow(row)
		allSec += empSec
		row += 2
	}
	if len(empOrder) > 1 {
		put(daily, row, "المجموع الكلي", "", "", HMS(allSec), fmt.Sprintf("%.2f", float64(allSec)/3600), "", "")
		boldRow(row)
	}
	_ = f.SetColWidth(daily, "A", "A", 28)
	_ = f.SetColWidth(daily, "B", "F", 15)
	_ = f.SetColWidth(daily, "G", "G", 40)

	// الملخص
	sum := "الملخص"
	_, _ = f.NewSheet(sum)
	_ = f.SetSheetView(sum, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	put(sum, 1, "الموظف", "عدد الأيام", "المجموع (س:د:ث)", "المجموع بالساعات")
	setExcelHeaderStyle(f, sum, "D")
	type agg struct {
		name string
		days map[string]bool
		sec  int
	}
	order := []string{}
	byEmp := map[string]*agg{}
	grand := 0
	for _, x := range rows {
		a, ok := byEmp[x.EmployeeID]
		if !ok {
			a = &agg{name: x.EmployeeName, days: map[string]bool{}}
			byEmp[x.EmployeeID] = a
			order = append(order, x.EmployeeID)
		}
		a.days[x.WorkDate.Format("2006-01-02")] = true
		a.sec += x.Seconds
		grand += x.Seconds
	}
	i := 2
	for _, id := range order {
		a := byEmp[id]
		put(sum, i, a.name, len(a.days), HMS(a.sec), fmt.Sprintf("%.2f", float64(a.sec)/3600))
		i++
	}
	put(sum, i+1, "المجموع الكلي", "", HMS(grand), fmt.Sprintf("%.2f", float64(grand)/3600))
	_ = f.SetColWidth(sum, "A", "A", 28)
	_ = f.SetColWidth(sum, "B", "D", 18)

	// التفاصيل
	det := "التسجيلات"
	_, _ = f.NewSheet(det)
	_ = f.SetSheetView(det, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	put(det, 1, "الموظف", "التاريخ", "المدة (س:د:ث)", "ملاحظة", "سجّلها", "وقت التسجيل")
	setExcelHeaderStyle(f, det, "F")
	for j, x := range rows {
		note := ""
		if x.Note != nil {
			note = *x.Note
		}
		put(det, j+2, x.EmployeeName, x.WorkDate.Format("2006-01-02"), HMS(x.Seconds), note, x.AddedBy, x.CreatedAt.In(baghdad).Format("2006-01-02 15:04"))
	}
	_ = f.SetColWidth(det, "A", "A", 28)
	_ = f.SetColWidth(det, "B", "C", 16)
	_ = f.SetColWidth(det, "D", "D", 34)
	_ = f.SetColWidth(det, "E", "F", 20)

	name := fmt.Sprintf("remote-hours-%s.xlsx", month)
	if empID != "" && len(rows) > 0 {
		name = fmt.Sprintf("remote-hours-%s-%s.xlsx", rows[0].EmployeeName, month)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(name)))
	if err := f.Write(w); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر إنشاء ملف الإكسل")
	}
}

func boolPtr(b bool) *bool { return &b }

// PUT /api/remote-hours/plan {employeeId?, targetHours, hourlyRateIQD} — دازاي 11-01:
// الموظف يحدد المطلوب منه بالشهر وسعر ساعته **مرة وحدة**؛ بعدها التعديل لإدارة الساعات.
func (h *RemoteHoursHandler) SetPlan(canManage func(r *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			EmployeeID    string  `json:"employeeId"`
			TargetHours   int     `json:"targetHours"`
			HourlyRateIQD float64 `json:"hourlyRateIQD"`
		}
		if err := DecodeJSON(r, &b); err != nil || b.TargetHours <= 0 || b.TargetHours > 400 || b.HourlyRateIQD < 0 || b.HourlyRateIQD > 10000000 {
			WriteError(w, http.StatusBadRequest, "اكتب الساعات المطلوبة بالشهر (١–٤٠٠) وسعر الساعة")
			return
		}
		me := middleware.EmployeeIDFromContext(r)
		emp, onlyIfNew := me, true
		if canManage(r) {
			onlyIfNew = false
			if b.EmployeeID != "" {
				emp = b.EmployeeID
			}
		} else if b.EmployeeID != "" && b.EmployeeID != me {
			WriteError(w, http.StatusNotFound, "غير موجود")
			return
		}
		// (ع) 11-08: «سعر ساعتي 2.7 الف دينار بس جاي يحسب بالدينار» — انكتب بالآلاف.
		// ماكو ساعة أقل من ١٠٠ دينار، فهذا أكيد غلط كتابة: نرفضه برسالة واضحة.
		if b.HourlyRateIQD > 0 && b.HourlyRateIQD < 100 {
			WriteError(w, http.StatusBadRequest, fmt.Sprintf("اكتب سعر الساعة بالدينار كاملاً — مثلاً %s لا %s", strconv.FormatFloat(b.HourlyRateIQD*1000, 'f', 0, 64), strconv.FormatFloat(b.HourlyRateIQD, 'f', -1, 64)))
			return
		}
		saved, err := h.repo.SetPlan(emp, me, repository.RemoteHoursPlan{TargetHours: b.TargetHours, HourlyRateIQD: b.HourlyRateIQD}, onlyIfNew)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
			return
		}
		if !saved {
			WriteError(w, http.StatusBadRequest, "حددتها من قبل — التعديل يصير من إدارة الساعات")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"plan": h.repo.Plan(emp)})
	}
}

// GET /api/remote-hours/history?month=&employeeId= — 📅 سجل الأشهر السابقة (المالك بس)
func (h *RemoteHoursHandler) History(w http.ResponseWriter, r *http.Request) {
	months, err := h.repo.Months()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب السجل")
		return
	}
	out := map[string]any{"months": months}
	month := r.URL.Query().Get("month")
	if month == "" && len(months) > 0 {
		month = months[0].Month
	}
	if month != "" {
		out["month"] = month
		if out["rows"], err = h.repo.MonthDetail(month); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب الشهر")
			return
		}
		if emp := r.URL.Query().Get("employeeId"); emp != "" {
			if out["entries"], err = h.repo.List(emp, month); err != nil {
				WriteError(w, http.StatusInternalServerError, "تعذر جلب السجلات")
				return
			}
		}
	}
	WriteJSON(w, http.StatusOK, out)
}
