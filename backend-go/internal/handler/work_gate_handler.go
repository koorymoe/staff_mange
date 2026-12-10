package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
	"staffmange-api/internal/timeutil"
)

// ═══ 🧠 بوابة الالتزام (دازاي 11-02 — تعديلات ٩.١) ═══
// ١. استمارة معلومات الموظف: مرة وحدة. الموظف يكتب والإدارة تطابق — إذا الراتب
//    أو نهاية العقد يختلف عن ملفه، تنبيه للإدارة. (الراتب ما يطلع لأي ذكاء خارجي.)
// ٢. تقرير الإنجاز اليومي: كل يوم داوم بيه (عدا الإجازة) لازم إله تقرير. الي فاته،
//    أول ما يفتح النظام تنقفل الشاشات لحد ما يكتبه — وينأشّر «متأخر».
// ماتركس يقرا التقارير ويطابقها بالشغل المسجّل (٩.٤).

type WorkGateHandler struct {
	db    *sqlx.DB
	notif *repository.NotificationRepository
	duty  *service.RatingDuty
	match *service.ReportMatcher
}

func NewWorkGateHandler(db *sqlx.DB, n *repository.NotificationRepository) *WorkGateHandler {
	return &WorkGateHandler{db: db, notif: n, duty: service.NewRatingDuty(db), match: service.NewReportMatcher(db)}
}

type workGate struct {
	Survey     bool    `json:"survey"`     // لازم يعبّي الاستمارة
	MissingDay *string `json:"missingDay"` // يوم داوم بيه وما كتب تقريره (YYYY-MM-DD)
	TodayDone  bool    `json:"todayDone"`  // كتب تقرير اليوم
	// TodayAt وقت رفع تقرير اليوم (دازاي 11-05: «اريد اشوف بيش الساعه رافع»)
	TodayAt     *time.Time `json:"todayAt"`
	JobTitle    string     `json:"jobTitle"`    // للتعبئة المسبقة
	ReportSince string     `json:"reportSince"` // من وين يبدي الإلزام
	// ٩.٢: تقييمات فاتته (أقدم يوم خلال ٣ أيام) — تنقفل الشاشات لحد ما يعوّض ويبرّر
	RatingDuty *ratingDutyGate `json:"ratingDuty"`
}

type ratingDutyGate struct {
	Day    string             `json:"day"`
	Items  []service.DutyItem `json:"items"`
	Labels map[string]string  `json:"labels"`
}

func gateExempt(r *http.Request) bool {
	return middleware.IsStealth(r) || model.IsAdminRole(middleware.RoleFromContext(r))
}

func companyToday() time.Time {
	n := time.Now().In(timeutil.CompanyLocation())
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, timeutil.CompanyLocation())
}

// missingReportDay آخر يوم (قبل اليوم، خلال ٧ أيام، ومن يوم تشغيل الميزة) داوم
// بيه الموظف، وما عنده إجازة معتمدة، وما كتب تقريره.
func (h *WorkGateHandler) missingReportDay(emp string) (*string, string) {
	var since string
	errlog.Err(h.db.Get(&since, `SELECT value FROM "OrgGovernorState" WHERE key = 'daily_report_since'`))
	var day *string
	errlog.Err(h.db.Get(&day, `
		SELECT to_char(max(a.date::date), 'YYYY-MM-DD') FROM "Attendance" a
		WHERE a."employeeId" = $1
		  AND a.date::date < $2::date AND a.date::date >= $2::date - 7
		  AND ($3 = '' OR a.date::date >= $3::date)
		  AND NOT EXISTS (SELECT 1 FROM "DailyWorkReport" d WHERE d."employeeId" = $1 AND d.day = a.date::date)
		  AND NOT EXISTS (SELECT 1 FROM "LeaveRequest" l WHERE l."employeeId" = $1 AND l.status = 'APPROVED'
		                  AND a.date::date BETWEEN l."startDate" AND l."endDate")`,
		emp, companyToday().Format("2006-01-02"), since))
	return day, since
}

// GET /api/me/work-gate
func (h *WorkGateHandler) Gate(w http.ResponseWriter, r *http.Request) {
	g := workGate{}
	if gateExempt(r) {
		WriteJSON(w, http.StatusOK, g)
		return
	}
	emp := middleware.EmployeeIDFromContext(r)
	errlog.Err(h.db.Get(&g.Survey, `SELECT NOT EXISTS (SELECT 1 FROM "EmployeeProfileSurvey" WHERE "employeeId" = $1)`, emp))
	errlog.Err(h.db.Get(&g.JobTitle, `SELECT COALESCE("jobTitle", position, '') FROM "Employee" WHERE id = $1`, emp))
	g.MissingDay, g.ReportSince = h.missingReportDay(emp)
	errlog.Err(h.db.Get(&g.TodayAt, `SELECT max("createdAt") FROM "DailyWorkReport" WHERE "employeeId" = $1 AND day = $2::date`, emp, companyToday().Format("2006-01-02")))
	g.TodayDone = g.TodayAt != nil
	if day, items, err := h.duty.Pending(emp); err != nil {
		log.Printf("[work-gate] rating duty %s: %v", emp, err) // ما ينبلع بصمت
	} else if len(items) > 0 {
		g.RatingDuty = &ratingDutyGate{Day: day, Items: items, Labels: service.DutyStageLabels}
	}
	WriteJSON(w, http.StatusOK, g)
}

// POST /api/me/profile-survey
func (h *WorkGateHandler) SubmitSurvey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Major         string   `json:"major"`
		Degree        string   `json:"degree"`
		SelfSalaryIQD *float64 `json:"selfSalaryIQD"`
		MonthlyHours  *int     `json:"monthlyHours"`
		CurrentJob    string   `json:"currentJob"`
		CompanyRating int      `json:"companyRating"`
		CompanyNote   string   `json:"companyNote"`
		ContractEnd   string   `json:"contractEnd"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	t := strings.TrimSpace
	switch {
	case len([]rune(t(in.Major))) < 2 || len([]rune(t(in.Degree))) < 2:
		WriteError(w, http.StatusBadRequest, "اكتب تخصصك الدراسي وشهادتك")
		return
	case len([]rune(t(in.CurrentJob))) < 2:
		WriteError(w, http.StatusBadRequest, "اكتب وظيفتك الحالية")
		return
	case in.CompanyRating < 1 || in.CompanyRating > 5:
		WriteError(w, http.StatusBadRequest, "قيّم العمل مع الأماني من ١ إلى ٥")
		return
	case in.MonthlyHours != nil && (*in.MonthlyHours < 1 || *in.MonthlyHours > 400):
		WriteError(w, http.StatusBadRequest, "الساعات بالشهر بين ١ و٤٠٠")
		return
	case in.SelfSalaryIQD != nil && *in.SelfSalaryIQD < 0:
		WriteError(w, http.StatusBadRequest, "الراتب ما يكون سالب")
		return
	}
	var contract *string
	if c := t(in.ContractEnd); c != "" {
		if _, err := time.Parse("2006-01-02", c); err != nil {
			WriteError(w, http.StatusBadRequest, "تاريخ نهاية العقد لازم يوم/شهر/سنة")
			return
		}
		contract = &c
	}
	emp := middleware.EmployeeIDFromContext(r)
	// المطابقة ويا ملف الموظف (الي تعبّيه الإدارة)
	var file struct {
		Name     string     `db:"name"`
		Salary   *float64   `db:"salary"`
		Contract *time.Time `db:"contractEndDate"`
	}
	errlog.Err(h.db.Get(&file, `SELECT name, salary, "contractEndDate" FROM "Employee" WHERE id = $1`, emp))
	diffs := []string{}
	// (ع) 11-08: 600 و600,000 نفس الراتب (انكتب بالآلاف)، والملف الفاضي (0) «ما مسجّل» مو اختلاف
	if in.SelfSalaryIQD != nil && file.Salary != nil && *file.Salary > 0 && math.Abs(thousandsIQD(*in.SelfSalaryIQD)-thousandsIQD(*file.Salary)) >= 1 {
		diffs = append(diffs, fmt.Sprintf("الراتب: كتب %.0f والملف %.0f", *in.SelfSalaryIQD, *file.Salary))
	}
	if contract != nil && file.Contract != nil && *contract != file.Contract.Format("2006-01-02") {
		diffs = append(diffs, fmt.Sprintf("نهاية العقد: كتب %s والملف %s", *contract, file.Contract.Format("2006-01-02")))
	}
	var mismatch *string
	if len(diffs) > 0 {
		m := strings.Join(diffs, " · ")
		mismatch = &m
	}
	res, err := h.db.Exec(`INSERT INTO "EmployeeProfileSurvey" ("employeeId", major, degree, "selfSalaryIQD", "monthlyHours", "currentJob",
			"companyRating", "companyNote", "contractEnd", mismatch)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::date, $10) ON CONFLICT ("employeeId") DO NOTHING`,
		emp, t(in.Major), t(in.Degree), in.SelfSalaryIQD, in.MonthlyHours, t(in.CurrentJob), in.CompanyRating, t(in.CompanyNote), contract, mismatch)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "تعذر الحفظ")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		WriteError(w, http.StatusConflict, "عبّيت الاستمارة من قبل — التعديل يصير من إدارة الكوادر")
		return
	}
	if mismatch != nil && h.notif != nil {
		_ = h.notif.CreateForRolesOrPermission([]string{"HR_COORDINATOR"}, "staff_management", "profile_survey_mismatch",
			"🧾 استمارة "+file.Name+" ما تطابق ملفه: "+*mismatch+" — راجعها بشاشة «تقارير الموظفين»")
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/me/daily-report {day, body}
func (h *WorkGateHandler) SubmitDaily(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Day  string `json:"day"`
		Body string `json:"body"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	body := strings.TrimSpace(in.Body)
	if len([]rune(body)) < 20 {
		WriteError(w, http.StatusBadRequest, "اكتب ما فعلته بالتفصيل (٢٠ حرفاً على الأقل)")
		return
	}
	today := companyToday()
	day, err := time.ParseInLocation("2006-01-02", in.Day, timeutil.CompanyLocation())
	if err != nil || day.After(today) || day.Before(today.AddDate(0, 0, -7)) {
		WriteError(w, http.StatusBadRequest, "اليوم لازم خلال آخر أسبوع")
		return
	}
	emp := middleware.EmployeeIDFromContext(r)
	late := day.Before(today)
	if _, err := h.db.Exec(`INSERT INTO "DailyWorkReport" ("employeeId", day, body, late) VALUES ($1, $2::date, $3, $4)
		ON CONFLICT ("employeeId", day) DO UPDATE SET body = EXCLUDED.body`, emp, in.Day, body, late); err != nil {
		WriteError(w, http.StatusBadRequest, "تعذر الحفظ")
		return
	}
	// 🧠 تحليل ماتركس بالخلفية
	service.AnalyzeReportSoon(emp, in.Day)
	if late { // يوم فات وانكنس — نعيد مطابقته
		if m, err := h.match.Match(emp, in.Day); err == nil && m != nil {
			if isNew, err := h.match.Save(m); err == nil && isNew {
				h.notifyMismatch([]*service.ReportMatch{m})
			}
		}
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true, "late": late})
}

// MirrorAchievement (دازاي 11-05 «ادمجهن بلقديم»): «إنجازاتي اليوم» القديم صار هو
// تقرير اليوم الإجباري. كل إنجاز ينرفع ينضاف لتقرير اليوم — فيفتح القفل، ويروح
// لمطابقة ماتركس ولشاشة المدير. أكثر من إنجاز باليوم = تقرير واحد بفقرات.
// الفويس بلا نص ينكتب سطر يدل عليه (القاعدة تطلب ٢٠ حرف على الأقل).
func (h *WorkGateHandler) MirrorAchievement(employeeID, text string) {
	text = strings.TrimSpace(text)
	if len([]rune(text)) < 20 {
		note := strings.TrimSpace(strings.TrimPrefix(text, "🎙️ فويس مسج"))
		text = "🎙️ تقرير صوتي من «إنجازاتي اليوم»"
		if note != "" {
			text += " — " + note
		}
	}
	errlog.Exec(h.db.Exec(`INSERT INTO "DailyWorkReport" ("employeeId", day, body, late) VALUES ($1, $2::date, $3, false)
		ON CONFLICT ("employeeId", day) DO UPDATE SET body = "DailyWorkReport".body || E'\n\n' || EXCLUDED.body`,
		employeeID, companyToday().Format("2006-01-02"), text))
	service.AnalyzeReportSoon(employeeID, companyToday().Format("2006-01-02"))
}

// GET /api/me/daily-reports — تقاريري يوم بيوم (آخر ٦٠ يوم) ويا وقت الرفع والتأخير ومطابقة ماتركس
func (h *WorkGateHandler) MyDaily(w http.ResponseWriter, r *http.Request) {
	rows := []dailyReportRow{}
	errlog.Err(h.db.Select(&rows, `SELECT d.id, d."employeeId", '' AS "employeeName", to_char(d.day, 'YYYY-MM-DD') AS day, d.body, d.late, d."createdAt",
		m.status AS "matchStatus", m.note AS "matchNote", NULL::jsonb AS "matchDetail", m."reviewVerdict" AS "matchVerdict", m."reviewNote" AS "matchReview"
		FROM "DailyWorkReport" d
		LEFT JOIN "DailyReportMatch" m ON m."employeeId" = d."employeeId" AND m.day = d.day
		WHERE d."employeeId" = $1 AND d.day > current_date - 60 ORDER BY d.day DESC`, middleware.EmployeeIDFromContext(r)))
	WriteJSON(w, http.StatusOK, rows)
}

type dailyReportRow struct {
	ID           string    `db:"id" json:"id"`
	EmployeeID   string    `db:"employeeId" json:"employeeId"`
	EmployeeName string    `db:"employeeName" json:"employeeName"`
	Day          string    `db:"day" json:"day"`
	Body         string    `db:"body" json:"body"`
	Late         bool      `db:"late" json:"late"`
	CreatedAt    time.Time `db:"createdAt" json:"createdAt"`
	// ٩.٤ المطابقة
	MatchStatus  *string          `db:"matchStatus" json:"matchStatus"`
	MatchNote    *string          `db:"matchNote" json:"matchNote"`
	MatchDetail  *json.RawMessage `db:"matchDetail" json:"matchDetail"`
	MatchVerdict *string          `db:"matchVerdict" json:"matchVerdict"`
	MatchReview  *string          `db:"matchReview" json:"matchReview"`
}

type missingRow struct {
	EmployeeID   string `db:"employeeId" json:"employeeId"`
	EmployeeName string `db:"employeeName" json:"employeeName"`
}

// GET /api/daily-reports?day=YYYY-MM-DD — التقارير + منو داوم وما كتب
func (h *WorkGateHandler) ListDaily(w http.ResponseWriter, r *http.Request) {
	day := r.URL.Query().Get("day")
	if _, err := time.Parse("2006-01-02", day); err != nil {
		day = companyToday().AddDate(0, 0, -1).Format("2006-01-02")
	}
	rows := []dailyReportRow{}
	// (دازاي 11-21) «اريد احذف الزايدات» — كل تقارير موظف واحد (آخر ٩٠ يوم) بدل يوم واحد
	if emp := r.URL.Query().Get("employeeId"); emp != "" {
		errlog.Err(h.db.Select(&rows, `SELECT d.id, d."employeeId", e.name AS "employeeName", to_char(d.day, 'YYYY-MM-DD') AS day, d.body, d.late, d."createdAt",
			m.status AS "matchStatus", m.note AS "matchNote", m.detail AS "matchDetail", m."reviewVerdict" AS "matchVerdict", m."reviewNote" AS "matchReview"
			FROM "DailyWorkReport" d JOIN "Employee" e ON e.id = d."employeeId"
			LEFT JOIN "DailyReportMatch" m ON m."employeeId" = d."employeeId" AND m.day = d.day
			WHERE d."employeeId" = $1 AND d.day > current_date - 90 ORDER BY d.day DESC`, emp))
		WriteJSON(w, http.StatusOK, map[string]any{"day": "", "reports": rows, "missing": []missingRow{}})
		return
	}
	errlog.Err(h.db.Select(&rows, `SELECT d.id, d."employeeId", e.name AS "employeeName", to_char(d.day, 'YYYY-MM-DD') AS day, d.body, d.late, d."createdAt",
		m.status AS "matchStatus", m.note AS "matchNote", m.detail AS "matchDetail", m."reviewVerdict" AS "matchVerdict", m."reviewNote" AS "matchReview"
		FROM "DailyWorkReport" d JOIN "Employee" e ON e.id = d."employeeId"
		LEFT JOIN "DailyReportMatch" m ON m."employeeId" = d."employeeId" AND m.day = d.day WHERE d.day = $1::date ORDER BY e.name`, day))
	missing := []missingRow{}
	errlog.Err(h.db.Select(&missing, `SELECT DISTINCT e.id AS "employeeId", e.name AS "employeeName" FROM "Attendance" a JOIN "Employee" e ON e.id = a."employeeId"
		WHERE a.date::date = $1::date AND e.role::text NOT IN ('ADMIN', 'OWNER')
		  AND NOT EXISTS (SELECT 1 FROM "DailyWorkReport" d WHERE d."employeeId" = e.id AND d.day = $1::date)
		  AND NOT EXISTS (SELECT 1 FROM "LeaveRequest" l WHERE l."employeeId" = e.id AND l.status = 'APPROVED' AND $1::date BETWEEN l."startDate" AND l."endDate")
		ORDER BY 2`, day))
	WriteJSON(w, http.StatusOK, map[string]any{"day": day, "reports": rows, "missing": missing})
}

type surveyRow struct {
	EmployeeID    string   `db:"employeeId" json:"employeeId"`
	EmployeeName  string   `db:"employeeName" json:"employeeName"`
	Major         string   `db:"major" json:"major"`
	Degree        string   `db:"degree" json:"degree"`
	SelfSalaryIQD *float64 `db:"selfSalaryIQD" json:"selfSalaryIQD"`
	FileSalary    *float64 `db:"fileSalary" json:"fileSalary"`
	// (ك) 11-21 زينا: شكد دخّل فلوس هذا الشهر من حجوزاته — للفنيين والليدرية بس (غيرهم nil)
	Brought       *float64   `db:"brought" json:"brought"`
	Role          string     `db:"role" json:"-"`
	MonthlyHours  *int       `db:"monthlyHours" json:"monthlyHours"`
	CurrentJob    string     `db:"currentJob" json:"currentJob"`
	CompanyRating int        `db:"companyRating" json:"companyRating"`
	CompanyNote   string     `db:"companyNote" json:"companyNote"`
	ContractEnd   *string    `db:"contractEnd" json:"contractEnd"`
	FileContract  *string    `db:"fileContract" json:"fileContract"`
	Mismatch      *string    `db:"mismatch" json:"mismatch"`
	SubmittedAt   time.Time  `db:"submittedAt" json:"submittedAt"`
	ReviewedAt    *time.Time `db:"reviewedAt" json:"reviewedAt"`
}

// GET /api/profile-surveys — الاستمارات + منو بعده ما عبّى (إدارة الكوادر)
func (h *WorkGateHandler) ListSurveys(w http.ResponseWriter, r *http.Request) {
	rows := []surveyRow{}
	errlog.Err(h.db.Select(&rows, `SELECT s."employeeId", e.name AS "employeeName", s.major, s.degree, s."selfSalaryIQD", e.salary AS "fileSalary",
			s."monthlyHours", s."currentJob", s."companyRating", s."companyNote", to_char(s."contractEnd", 'YYYY-MM-DD') AS "contractEnd",
			to_char(e."contractEndDate", 'YYYY-MM-DD') AS "fileContract", s.mismatch, s."submittedAt", s."reviewedAt",
			-- (ل) 11-24 دازاي: «شكد دخّل» صار نفس حساب التقييم (توزيع الفلوس من الإعدادات) — ينملأ تحت
			NULL::float8 AS brought, e.role::text AS role
		FROM "EmployeeProfileSurvey" s JOIN "Employee" e ON e.id = s."employeeId"
		ORDER BY (s.mismatch IS NOT NULL AND s."reviewedAt" IS NULL) DESC, s."submittedAt" DESC`))
	// (ل) 11-24: «جاب فلوس» من مصدر واحد ويا التقييم — repository.Revenue (WORK) هذا الشهر، للفنيين بس
	if from, to, ok := timeutil.MonthStart(timeutil.ThisMonth()); ok {
		if rev, err := repository.NewMatrixScoreRepository(h.db).Revenue(from.UTC(), to.UTC(), ""); err == nil {
			work := map[string]float64{}
			for _, x := range rev {
				if x.Kind == "WORK" {
					work[x.EmployeeID] += x.Amount
				}
			}
			for i := range rows {
				if rows[i].Role == "TECHNICIAN" {
					v := math.Round(work[rows[i].EmployeeID])
					rows[i].Brought = &v
				}
			}
		}
	}
	pending := []missingRow{}
	errlog.Err(h.db.Select(&pending, `SELECT e.id AS "employeeId", e.name AS "employeeName" FROM "Employee" e
		WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN', 'OWNER')
		  AND NOT EXISTS (SELECT 1 FROM "EmployeeProfileSurvey" s WHERE s."employeeId" = e.id) ORDER BY e.name`))
	WriteJSON(w, http.StatusOK, map[string]any{"surveys": rows, "pending": pending})
}

// POST /api/profile-surveys/{id}/review — الإدارة طابقت (والتصحيح بملف الموظف نفسه)
func (h *WorkGateHandler) ReviewSurvey(w http.ResponseWriter, r *http.Request) {
	res, err := h.db.Exec(`UPDATE "EmployeeProfileSurvey" SET "reviewedById" = $2, "reviewedAt" = now() WHERE "employeeId" = $1`,
		r.PathValue("id"), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "تعذر الحفظ")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/me/rating-duty?day= — الي عليه يقيّمه (اليوم افتراضياً)
func (h *WorkGateHandler) MyDuty(w http.ResponseWriter, r *http.Request) {
	day := r.URL.Query().Get("day")
	if _, err := time.Parse("2006-01-02", day); err != nil {
		day = companyToday().Format("2006-01-02")
	}
	items, err := h.duty.Owed(middleware.EmployeeIDFromContext(r), day)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"day": day, "items": items, "labels": service.DutyStageLabels})
}

// POST /api/me/rating-duty {day, reason, ratings[]}
func (h *WorkGateHandler) SubmitDuty(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Day     string               `json:"day"`
		Reason  string               `json:"reason"`
		Ratings []service.DutyRating `json:"ratings"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	if _, err := time.Parse("2006-01-02", in.Day); err != nil {
		WriteError(w, http.StatusBadRequest, "اليوم غلط")
		return
	}
	if err := h.duty.Compensate(middleware.EmployeeIDFromContext(r), in.Day, in.Reason, in.Ratings); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type negligenceRow struct {
	ID            string     `db:"id" json:"id"`
	EmployeeName  string     `db:"employeeName" json:"employeeName"`
	Day           string     `db:"day" json:"day"`
	Kind          string     `db:"kind" json:"kind"`
	Detail        string     `db:"detail" json:"detail"`
	Reason        string     `db:"reason" json:"reason"`
	CompensatedAt *time.Time `db:"compensatedAt" json:"compensatedAt"`
}

// GET /api/negligence — سجل الإهمال (آخر ٦٠ يوم)
func (h *WorkGateHandler) Negligence(w http.ResponseWriter, r *http.Request) {
	rows := []negligenceRow{}
	errlog.Err(h.db.Select(&rows, `SELECT n.id, e.name AS "employeeName", to_char(n.day, 'YYYY-MM-DD') AS day, n.kind, n.detail, n.reason, n."compensatedAt"
		FROM "EmployeeNegligence" n JOIN "Employee" e ON e.id = n."employeeId"
		WHERE n.day >= current_date - 60 AND n."voidedAt" IS NULL ORDER BY n.day DESC, e.name LIMIT 300`))
	WriteJSON(w, http.StatusOK, rows)
}

// Sweep للحلقة الساعية.
func (h *WorkGateHandler) Sweep() (int, error) { return h.duty.Sweep() }

// GET /api/employees/{id}/dossier — 📂 ملف الموظف الكامل (٩.٣) — بلا راتب
func (h *WorkGateHandler) Dossier(w http.ResponseWriter, r *http.Request) {
	d, err := service.BuildDossier(h.db, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// ═══ ٩.٤ مطابقة التقارير ═══

func (h *WorkGateHandler) notifyMismatch(ms []*service.ReportMatch) {
	if len(ms) == 0 {
		return
	}
	msg := fmt.Sprintf("🔎 %d تقرير إنجاز ما يطابق الشغل المسجّل (%s) — راجعها بتقارير الموظفين.", len(ms), ms[0].Day)
	_ = h.notif.CreateForRolesOrPermission([]string{"MONITOR"}, "monitoring", "daily_report_mismatch", msg)
}

// SweepMatches يطابق تقارير أمس (والي قبله لو انكتب متأخر). للحلقة.
func (h *WorkGateHandler) SweepMatches() (int, error) {
	n := 0
	for back := 1; back <= 2; back++ {
		day := companyToday().AddDate(0, 0, -back).Format("2006-01-02")
		flagged, err := h.match.SweepDay(day)
		if err != nil {
			return n, err
		}
		h.notifyMismatch(flagged)
		n += len(flagged)
		// 🧠 تحليل ماتركس للتقارير الي ما انحللت (أو انعدلت) — يطفى ويا مفتاح الذكاء
		if k, err := service.SweepReportAnalyses(day); err != nil {
			log.Printf("[report-analysis] sweep %s: %v", day, err)
		} else if k > 0 {
			log.Printf("[report-analysis] %s: %d تقرير انحلّل", day, k)
		}
	}
	return n, nil
}

// GET /api/daily-reports/{id}/match — التفصيل (يعيد المطابقة حيّة)
func (h *WorkGateHandler) MatchDetail(w http.ResponseWriter, r *http.Request) {
	var rep struct {
		Emp string `db:"employeeId"`
		Day string `db:"day"`
	}
	if err := h.db.Get(&rep, `SELECT "employeeId", to_char(day, 'YYYY-MM-DD') AS day FROM "DailyWorkReport" WHERE id = $1`, r.PathValue("id")); err != nil {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	m, err := h.match.Match(rep.Emp, rep.Day)
	if err != nil || m == nil {
		log.Printf("[report-match] %s %s: %v", rep.Emp, rep.Day, err)
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	if _, err := h.match.Save(m); err != nil {
		log.Printf("[report-match] save: %v", err)
	}
	WriteJSON(w, http.StatusOK, m)
}

// POST /api/daily-reports/{id}/match-review {verdict: JUSTIFIED|UNJUSTIFIED, note}
func (h *WorkGateHandler) ReviewMatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Verdict string `json:"verdict"`
		Note    string `json:"note"`
	}
	if err := DecodeJSON(r, &in); err != nil || (in.Verdict != "JUSTIFIED" && in.Verdict != "UNJUSTIFIED") {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	res, err := h.db.Exec(`UPDATE "DailyReportMatch" SET "reviewVerdict" = $2, "reviewNote" = NULLIF($3, ''), "reviewedById" = $4, "reviewedAt" = now(), "updatedAt" = now()
		WHERE "reportId" = $1 AND status <> 'MATCH'`, r.PathValue("id"), in.Verdict, strings.TrimSpace(in.Note), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "تعذر الحفظ")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		WriteError(w, http.StatusNotFound, "لا يوجد فرق للمراجعة")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /api/daily-reports/{id} — (ك) 11-21 زينا: المالك بس يحذف تقرير إنجاز يومي.
// التحليل والمطابقة ينحذفن وياه (ON DELETE CASCADE)، والحذف ينكتب بالسجل.
func (h *WorkGateHandler) DeleteReport(w http.ResponseWriter, r *http.Request) {
	var emp string
	err := h.db.Get(&emp, `DELETE FROM "DailyWorkReport" WHERE id = $1 RETURNING "employeeId"`, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "التقرير غير موجود")
		return
	}
	log.Printf("[daily-report] حذف التقرير %s (الموظف %s) بيد %s", r.PathValue("id"), emp, middleware.EmployeeIDFromContext(r))
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/field-timing — ⏱️ أوقات الميدان + التحليل (أرقام وأكواد بس، بلا أسماء)
func (h *WorkGateHandler) FieldTiming(w http.ResponseWriter, r *http.Request) {
	rows, err := service.FieldTiming(h.db, "")
	if err != nil {
		log.Printf("[field-timing] %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر التحليل")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// thousandsIQD راتب شهري أقل من ١٠,٠٠٠ = مكتوب بالآلاف (600 ← 600,000).
func thousandsIQD(v float64) float64 {
	if v > 0 && v < 10000 {
		return v * 1000
	}
	return v
}
