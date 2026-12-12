package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// ═══ 📏 قواعد الخصم المرتّب (دازاي 12-12) ═══
//
// سؤال دازاي: «احنه نبني على انو النظام يخصم بس شنو؟ بطريقه مرتبه» ثم «شلون نسوي القواعد اني
// عندي هواي اشياء ممكن ينخصم عليها الموظف مثلا ال kpi» — واختار «ابنيها، والقواعد مطفية لحد ما
// أفعّلها». فالمبدأ:
//
//   - الخصم بقاعدة مكتوبة بس: سبب من بيانات النظام (trigger) + حد + مقدار + موافق. ماكو خصم بالمزاج.
//   - كل قاعدة تبدأ مطفية، والمالك بس يفعّلها. والتفعيل ما يحسب الي فات (من لحظة التفعيل).
//   - كل خصم بسبب ودليل يرفقه النظام لحاله، ويمر على الموافق (المراقب، أو سلسلة الهيكل، أو المالك).
//   - بعد الموافقة الموظف يتبلّغ، وعنده مدة اعتراض (لائحة العمل م٦/ف٤: سبعة أيام)، والمالك يحسم.
//   - سقف شهري لكل موظف (نسبة من راتبه، أو مبلغ لمن ما عنده راتب) — الزايد ينقص للسقف.
//   - المدير والمالك ما ينخصمون (مثل التقييم). والغير فعّال ما ينخصم.
//   - ماكو حذف: الخصم يُرفض أو يُلغى بسبب، والنهائي ما يتغيّر (deduction_guard).
//
// ⚠️ هذا يبدّل قاعدة «ماكو غرامات فلوس» القديمة بموافقة دازاي — بس بهالشروط كلها، ومو قبل التفعيل.

const (
	DeductionTriggerKPI        = "kpi_points"
	DeductionTriggerLate       = "late_unexcused"
	DeductionTriggerAbsent     = "absent_unexcused"
	DeductionTriggerComplaint  = "complaint_proven"
	DeductionTriggerDiscipline = "discipline_below"
	DeductionTriggerManual     = "manual"
)

// DeductionTriggers الأسباب المتاحة — بالترتيب الي يطلع بالشاشة، ويا شرح الحد.
var DeductionTriggers = []struct {
	Code      string `json:"code"`
	Label     string `json:"label"`
	Threshold string `json:"threshold"`
	Help      string `json:"help"`
}{
	{DeductionTriggerKPI, "نقاط الـKPI المخصومة بالشهر", "من كم نقطة", "مجموع نقاط الـKPI الي انخصمت من الموظف بالشهر (غير الملغية) يوصل الحد أو يعبره."},
	{DeductionTriggerLate, "تأخير بلا عذر بالشهر", "من كم يوم", "أيام التأخير بلا عذر مقبول بالشهر (بعد نص ساعة السماح) توصل الحد أو تعبره."},
	{DeductionTriggerAbsent, "غياب بلا إجازة بالشهر", "من كم يوم", "أيام الغياب بلا إجازة معتمدة بالشهر توصل الحد أو تعبره."},
	{DeductionTriggerComplaint, "شكوى زبون ثابتة على الموظف", "", "كل شكوى حكم بيها مهندس الجودة على الموظف (والخصم ما انلغى) — خصم لكل شكوى."},
	{DeductionTriggerDiscipline, "رصيد الانضباط تحت حد", "تحت كم نقطة", "رصيد نقاط الانضباط (من ١٠٠) نزل تحت الحد — مرة بالشهر."},
	{DeductionTriggerManual, "يدوي بدليل", "", "المراقب أو المالك يسجّله على موظف بسبب ودليل مكتوب، ويمر بنفس الموافقة والاعتراض."},
}

func deductionTriggerKnown(code string) bool {
	for _, t := range DeductionTriggers {
		if t.Code == code {
			return true
		}
	}
	return false
}

func deductionTriggerLabel(code string) string {
	for _, t := range DeductionTriggers {
		if t.Code == code {
			return t.Label
		}
	}
	return code
}

var (
	ErrDeductionNotFound = errors.New("الخصم غير موجود")
	ErrDeductionClosed   = errors.New("الخصم مُغلق")
	ErrDeductionNotYours = errors.New("هذا الخصم ليس بانتظار قرارك")
)

type DeductionRule struct {
	ID          string     `db:"id" json:"id"`
	Title       string     `db:"title" json:"title"`
	Trigger     string     `db:"trigger" json:"trigger"`
	Threshold   *int       `db:"threshold" json:"threshold"`
	AmountKind  string     `db:"amountKind" json:"amountKind"`
	Amount      float64    `db:"amount" json:"amount"`
	Approver    string     `db:"approver" json:"approver"`
	Active      bool       `db:"active" json:"active"`
	ActivatedAt *time.Time `db:"activatedAt" json:"activatedAt"`
	Note        *string    `db:"note" json:"note"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time  `db:"updatedAt" json:"updatedAt"`
	Count       int        `db:"count" json:"count"`
}

type DeductionRuleInput struct {
	Title      string  `json:"title"`
	Trigger    string  `json:"trigger"`
	Threshold  *int    `json:"threshold"`
	AmountKind string  `json:"amountKind"`
	Amount     float64 `json:"amount"`
	Approver   string  `json:"approver"`
	Note       string  `json:"note"`
}

type DeductionSettings struct {
	MonthlyCapPct float64 `db:"monthlyCapPct" json:"monthlyCapPct"`
	MonthlyCapIQD int64   `db:"monthlyCapIQD" json:"monthlyCapIQD"`
	ObjectionDays int     `db:"objectionDays" json:"objectionDays"`
}

// DeductionEvidence سطر دليل: شنو وقيمته ومتى.
type DeductionEvidence struct {
	Label string `json:"label"`
	Value string `json:"value,omitempty"`
	At    string `json:"at,omitempty"`
}

type Deduction struct {
	ID              string          `db:"id" json:"id"`
	RuleID          string          `db:"ruleId" json:"ruleId"`
	RuleTitle       string          `db:"ruleTitle" json:"ruleTitle"`
	Trigger         string          `db:"trigger" json:"trigger"`
	EmployeeID      string          `db:"employeeId" json:"employeeId"`
	Employee        string          `db:"employee" json:"employee"`
	Month           time.Time       `db:"month" json:"month"`
	Amount          int64           `db:"amount" json:"amount"`
	Reason          string          `db:"reason" json:"reason"`
	EvidenceRaw     json.RawMessage `db:"evidence" json:"evidence"`
	Status          string          `db:"status" json:"status"`
	Approver        string          `db:"approver" json:"approver"`
	DecidedBy       *string         `db:"decidedBy" json:"decidedBy"`
	DecidedAt       *time.Time      `db:"decidedAt" json:"decidedAt"`
	DecisionNote    *string         `db:"decisionNote" json:"decisionNote"`
	ObjectionUntil  *time.Time      `db:"objectionUntil" json:"objectionUntil"`
	ObjectionText   *string         `db:"objectionText" json:"objectionText"`
	ObjectedAt      *time.Time      `db:"objectedAt" json:"objectedAt"`
	ObjectionBy     *string         `db:"objectionBy" json:"objectionDecidedBy"`
	ObjectionNote   *string         `db:"objectionNote" json:"objectionNote"`
	FinalAt         *time.Time      `db:"finalAt" json:"finalAt"`
	CreatedBy       *string         `db:"createdBy" json:"createdBy"`
	CreatedAt       time.Time       `db:"createdAt" json:"createdAt"`
	CanDecide       bool            `db:"-" json:"canDecide"`
	CanObjectDecide bool            `db:"-" json:"canDecideObjection"`
}

// DeductionActor منو يسوي — يجي من المعالج.
type DeductionActor struct {
	ID        string
	IsOwner   bool
	IsAdmin   bool
	IsMonitor bool
}

func (a DeductionActor) boss() bool { return a.IsOwner || a.IsAdmin }

type DeductionService struct {
	db    *sqlx.DB
	notif *repository.NotificationRepository
	now   func() time.Time
}

func NewDeductionService(db *sqlx.DB, notif *repository.NotificationRepository) *DeductionService {
	return &DeductionService{db: db, notif: notif, now: time.Now}
}

func deductionMonth(t time.Time) time.Time {
	b := t.In(debriefLoc)
	return time.Date(b.Year(), b.Month(), 1, 0, 0, 0, 0, debriefLoc)
}

func dedIQD(v int64) string {
	s := strconv.FormatInt(v, 10)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out) + " د.ع"
}

// ═══ الإعدادات ═══

func (s *DeductionService) Settings() (DeductionSettings, error) {
	var st DeductionSettings
	if _, err := s.db.Exec(`INSERT INTO "DeductionSettings" (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return st, err
	}
	err := s.db.Get(&st, `SELECT "monthlyCapPct", "monthlyCapIQD", "objectionDays" FROM "DeductionSettings" WHERE id = 1`)
	return st, err
}

func (s *DeductionService) SaveSettings(actor string, in DeductionSettings) error {
	if in.MonthlyCapPct < 0 || in.MonthlyCapPct > 50 {
		return errors.New("السقف الشهري من صفر إلى ٥٠٪ من الراتب")
	}
	if in.MonthlyCapIQD < 0 {
		return errors.New("سقف من ليس له راتب مسجّل لا يكون سالباً")
	}
	if in.ObjectionDays < 1 || in.ObjectionDays > 30 {
		return errors.New("مدة الاعتراض من يوم إلى ٣٠ يوماً")
	}
	_, err := s.db.Exec(`INSERT INTO "DeductionSettings" (id, "monthlyCapPct", "monthlyCapIQD", "objectionDays", "updatedById", "updatedAt")
		VALUES (1, $1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET "monthlyCapPct" = $1, "monthlyCapIQD" = $2, "objectionDays" = $3, "updatedById" = $4, "updatedAt" = now()`,
		in.MonthlyCapPct, in.MonthlyCapIQD, in.ObjectionDays, actor)
	return err
}

// ═══ القواعد (المالك) ═══

func (s *DeductionService) Rules() ([]DeductionRule, error) {
	out := []DeductionRule{}
	err := s.db.Select(&out, `SELECT r.id, r.title, r.trigger, r.threshold, r."amountKind", r.amount::float8 AS amount, r.approver,
			r.active, r."activatedAt", r.note, r."createdAt", r."updatedAt",
			(SELECT count(*) FROM "Deduction" d WHERE d."ruleId" = r.id) AS count
		FROM "DeductionRule" r ORDER BY r.active DESC, r."createdAt"`)
	return out, err
}

func cleanRuleInput(in *DeductionRuleInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)
	if n := len([]rune(in.Title)); n < 3 || n > 120 {
		return errors.New("اسم القاعدة من ٣ إلى ١٢٠ حرفاً")
	}
	if !deductionTriggerKnown(in.Trigger) {
		return errors.New("اختر سبب القاعدة من القائمة")
	}
	switch in.Trigger {
	case DeductionTriggerComplaint, DeductionTriggerManual:
		in.Threshold = nil
	default:
		if in.Threshold == nil || *in.Threshold < 1 {
			return errors.New("اكتب الحد (رقم ١ أو أكثر)")
		}
	}
	if in.AmountKind != "fixed" && in.AmountKind != "salary_pct" {
		return errors.New("المقدار: مبلغ ثابت أو نسبة من الراتب")
	}
	if in.Amount <= 0 || (in.AmountKind == "salary_pct" && in.Amount > 100) {
		return errors.New("المقدار أكبر من صفر (والنسبة لا تتجاوز ١٠٠٪)")
	}
	if in.AmountKind == "fixed" && in.Amount != math.Trunc(in.Amount) {
		return errors.New("المبلغ الثابت بالدينار بلا كسور")
	}
	if in.Approver != "monitor" && in.Approver != "chain" && in.Approver != "owner" {
		return errors.New("اختر الموافق: المراقب أو مدير الموظف أو المالك")
	}
	return nil
}

// CreateRule قاعدة جديدة — تبدأ مطفية دائماً.
func (s *DeductionService) CreateRule(actor string, in DeductionRuleInput) (string, error) {
	if err := cleanRuleInput(&in); err != nil {
		return "", err
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "DeductionRule" (title, trigger, threshold, "amountKind", amount, approver, note, "createdById")
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8) RETURNING id`,
		in.Title, in.Trigger, in.Threshold, in.AmountKind, in.Amount, in.Approver, in.Note, actor)
	return id, err
}

// UpdateRule تعديل القاعدة — السبب ما يتبدّل إذا انسجل عليها خصم (يصير شي ثاني؛ سوّ قاعدة جديدة).
// الخصومات الي انسجلت تبقى بمبلغها وسببها.
func (s *DeductionService) UpdateRule(id string, in DeductionRuleInput) error {
	if err := cleanRuleInput(&in); err != nil {
		return err
	}
	var cur struct {
		Trigger string `db:"trigger"`
		Count   int    `db:"count"`
	}
	err := s.db.Get(&cur, `SELECT trigger, (SELECT count(*) FROM "Deduction" WHERE "ruleId" = $1) AS count FROM "DeductionRule" WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("القاعدة غير موجودة")
	}
	if err != nil {
		return err
	}
	if cur.Count > 0 && cur.Trigger != in.Trigger {
		return errors.New("سُجّلت خصومات على هذه القاعدة — لا يتبدّل سببها؛ أطفئها وأضف قاعدة جديدة")
	}
	_, err = s.db.Exec(`UPDATE "DeductionRule" SET title = $2, trigger = $3, threshold = $4, "amountKind" = $5, amount = $6,
			approver = $7, note = NULLIF($8, ''), "updatedAt" = now() WHERE id = $1`,
		id, in.Title, in.Trigger, in.Threshold, in.AmountKind, in.Amount, in.Approver, in.Note)
	return err
}

// SetRuleActive التفعيل يبدّي العد من هسه (activatedAt = الآن) — ماكو أثر رجعي، حتى لو انطفت ورجعت.
func (s *DeductionService) SetRuleActive(id string, active bool) error {
	res, err := s.db.Exec(`UPDATE "DeductionRule" SET active = $2,
			"activatedAt" = CASE WHEN $2 AND NOT active THEN now() ELSE "activatedAt" END, "updatedAt" = now()
		WHERE id = $1`, id, active)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("القاعدة غير موجودة")
	}
	return nil
}

// ═══ تسجيل خصم (الكشف أو اليدوي) ═══

type deductionCandidate struct {
	EmployeeID  string
	EvidenceKey string
	Reason      string
	Evidence    []DeductionEvidence
}

type DeductionRunResult struct {
	Created int      `json:"created"`
	Skipped []string `json:"skipped"`
}

// record يسجّل خصم واحد بالسقف، ويرجّع (id، سبب التخطي). سجل موجود بنفس المفتاح = تخطٍّ صامت.
func (s *DeductionService) record(r DeductionRule, c deductionCandidate, createdBy string, now time.Time) (string, string, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	// خصم واحد بالمرة لكل موظف — حتى السقف ينحسب صح لو انشغل الكشف واليدوي سوه.
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('deduction:' || $1))`, c.EmployeeID); err != nil {
		return "", "", err
	}
	var emp struct {
		Name   string   `db:"name"`
		Role   string   `db:"role"`
		Status string   `db:"status"`
		Salary *float64 `db:"salary"`
	}
	if err := tx.Get(&emp, `SELECT name, role::text AS role, status::text AS status, salary FROM "Employee" WHERE id = $1`, c.EmployeeID); err != nil {
		return "", "الموظف غير موجود", nil
	}
	if model.IsAdminRole(emp.Role) {
		return "", emp.Name + ": المدير والمالك لا يُخصم منهما", nil
	}
	if emp.Status != "ACTIVE" {
		return "", emp.Name + ": غير فعّال", nil
	}
	var st DeductionSettings
	if _, err := tx.Exec(`INSERT INTO "DeductionSettings" (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return "", "", err
	}
	if err := tx.Get(&st, `SELECT "monthlyCapPct", "monthlyCapIQD", "objectionDays" FROM "DeductionSettings" WHERE id = 1`); err != nil {
		return "", "", err
	}
	salary := 0.0
	if emp.Salary != nil {
		salary = *emp.Salary
	}
	amount := r.Amount
	if r.AmountKind == "salary_pct" {
		if salary <= 0 {
			return "", emp.Name + ": القاعدة بنسبة من الراتب ولا راتب مسجّل له", nil
		}
		amount = salary * r.Amount / 100
	}
	month := deductionMonth(now)
	capV := float64(st.MonthlyCapIQD)
	if salary > 0 {
		capV = salary * st.MonthlyCapPct / 100
	}
	var used int64
	if err := tx.Get(&used, `SELECT COALESCE(sum(amount), 0) FROM "Deduction"
		WHERE "employeeId" = $1 AND month = $2 AND status IN ('pending', 'notified', 'objected', 'final')`, c.EmployeeID, month.Format("2006-01-02")); err != nil {
		return "", "", err
	}
	reason := c.Reason
	room := capV - float64(used)
	if amount > room {
		amount = room
		reason += " (قُصّ إلى السقف الشهري)"
	}
	final := int64(math.Floor(amount/250) * 250) // أصغر فئة متداولة
	if final <= 0 {
		return "", emp.Name + ": بلغ السقف الشهري", nil
	}
	ev := c.Evidence
	if ev == nil {
		ev = []DeductionEvidence{}
	}
	evJSON, _ := json.Marshal(ev)
	var id string
	err = tx.Get(&id, `INSERT INTO "Deduction" ("ruleId", "employeeId", month, amount, reason, evidence, "evidenceKey", approver, "createdById")
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
		ON CONFLICT ("ruleId", "employeeId", "evidenceKey") DO NOTHING RETURNING id`,
		r.ID, c.EmployeeID, month.Format("2006-01-02"), final, reason, string(evJSON), c.EvidenceKey, r.Approver, createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil // انسجل قبل
	}
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	s.notifyApprovers(r.Approver, c.EmployeeID, fmt.Sprintf("📏 خصم بانتظار موافقتك: %s — %s (%s)", emp.Name, dedIQD(final), r.Title))
	return id, "", nil
}

// approverHolders منو يقرر على خصم موظف: «chain» = أول كرسي بسلسلته بالهيكل بيه أحد غيره
// (مثل محرّك الموافقات)، والفارغ = المالك. المالك والمدير يقررون دائماً.
func (s *DeductionService) chainHolders(employeeID string) ([]string, bool, error) {
	c, err := firstChair(s.db, employeeID)
	if err != nil {
		return nil, false, err
	}
	for i := 0; i < 20 && !c.owner(); i++ {
		h, err := chairHolders(s.db, c)
		if err != nil {
			return nil, false, err
		}
		if others := withoutID(h, employeeID); len(others) > 0 {
			return others, false, nil
		}
		if c, err = nextChair(s.db, c); err != nil {
			return nil, false, err
		}
	}
	return nil, true, nil // وصلت للمالك
}

func (s *DeductionService) notifyApprovers(kind, employeeID, msg string) {
	if s.notif == nil {
		return
	}
	switch kind {
	case "monitor":
		_ = s.notif.CreateForRolesOrPermission([]string{"MONITOR"}, "monitoring", "DEDUCTION_REVIEW", msg)
	case "chain":
		if ids, owner, err := s.chainHolders(employeeID); err == nil && !owner {
			for _, id := range ids {
				_ = s.notif.Create(id, "DEDUCTION_REVIEW", msg)
			}
			return
		}
		_ = s.notif.CreateForRole("OWNER", "DEDUCTION_REVIEW", msg)
	default:
		_ = s.notif.CreateForRole("OWNER", "DEDUCTION_REVIEW", msg)
	}
}

// canDecide الي يوافق أو يرفض: المالك والمدير دائماً؛ «monitor» = المراقب؛ «chain» = ماسك الكرسي.
// وماحد يقرر على خصمه هو.
func (s *DeductionService) canDecide(a DeductionActor, approver, employeeID string) bool {
	if a.ID == employeeID {
		return false
	}
	if a.boss() {
		return true
	}
	switch approver {
	case "monitor":
		return a.IsMonitor
	case "chain":
		ids, owner, err := s.chainHolders(employeeID)
		return err == nil && !owner && containsID(ids, a.ID)
	}
	return false
}

// CreateManual خصم يدوي بقاعدة «يدوي بدليل» مفعّلة — المراقب أو المالك أو المدير.
func (s *DeductionService) CreateManual(a DeductionActor, ruleID, employeeID, reason string, evidence []DeductionEvidence) (string, error) {
	if !a.boss() && !a.IsMonitor {
		return "", ErrDeductionNotYours
	}
	if employeeID == a.ID {
		return "", errors.New("لا يُسجَّل خصم على نفسك")
	}
	reason = strings.TrimSpace(reason)
	if n := len([]rune(reason)); n < 10 || n > 900 {
		return "", errors.New("اكتب السبب بوضوح (١٠ أحرف فأكثر)")
	}
	clean := []DeductionEvidence{}
	for _, e := range evidence {
		e.Label, e.Value = strings.TrimSpace(e.Label), strings.TrimSpace(e.Value)
		if e.Label != "" {
			clean = append(clean, e)
		}
	}
	if len(clean) == 0 {
		return "", errors.New("الخصم اليدوي يحتاج دليلاً واحداً على الأقل (رقم حجز، تقرير، تاريخ…)")
	}
	var r DeductionRule
	err := s.db.Get(&r, `SELECT id, title, trigger, threshold, "amountKind", amount::float8 AS amount, approver, active, "activatedAt", note, "createdAt", "updatedAt", 0 AS count
		FROM "DeductionRule" WHERE id = $1`, ruleID)
	if err != nil || r.Trigger != DeductionTriggerManual {
		return "", errors.New("اختر قاعدة «يدوي بدليل»")
	}
	if !r.Active {
		return "", errors.New("هذه القاعدة مطفأة — يفعّلها المالك أولاً")
	}
	now := s.now()
	id, skip, err := s.record(r, deductionCandidate{
		EmployeeID:  employeeID,
		EvidenceKey: "manual:" + strconv.FormatInt(now.UnixNano(), 36),
		Reason:      reason,
		Evidence:    clean,
	}, a.ID, now)
	if err != nil {
		return "", err
	}
	if skip != "" {
		return "", errors.New(skip)
	}
	return id, nil
}

// ═══ الكشف من بيانات النظام ═══

// Run يمر على القواعد المفعّلة (غير اليدوية) ويسجّل الخصومات الجديدة للشهر الحالي، من لحظة تفعيل كل قاعدة.
func (s *DeductionService) Run() (DeductionRunResult, error) {
	res := DeductionRunResult{Skipped: []string{}}
	s.Finalize()
	rules := []DeductionRule{}
	if err := s.db.Select(&rules, `SELECT id, title, trigger, threshold, "amountKind", amount::float8 AS amount, approver, active, "activatedAt", note, "createdAt", "updatedAt", 0 AS count
		FROM "DeductionRule" WHERE active AND trigger <> 'manual' ORDER BY "createdAt"`); err != nil {
		return res, err
	}
	now := s.now()
	for _, r := range rules {
		cands, err := s.detect(r, now)
		if err != nil {
			log.Printf("[deductions] كشف %s: %v", r.Title, err)
			res.Skipped = append(res.Skipped, r.Title+": تعذر الكشف")
			continue
		}
		for _, c := range cands {
			id, skip, err := s.record(r, c, "", now)
			if err != nil {
				log.Printf("[deductions] تسجيل %s: %v", r.Title, err)
				continue
			}
			if skip != "" {
				res.Skipped = append(res.Skipped, r.Title+" — "+skip)
			}
			if id != "" {
				res.Created++
			}
		}
	}
	return res, nil
}

func (s *DeductionService) detect(r DeductionRule, now time.Time) ([]deductionCandidate, error) {
	if r.ActivatedAt == nil {
		return nil, nil
	}
	month := deductionMonth(now)
	next := month.AddDate(0, 1, 0)
	from := *r.ActivatedAt
	if from.Before(month) {
		from = month
	}
	key := "m:" + month.Format("2006-01")
	th := 1
	if r.Threshold != nil {
		th = *r.Threshold
	}
	out := []deductionCandidate{}
	switch r.Trigger {
	case DeductionTriggerKPI:
		rows := []struct {
			Emp    string    `db:"employeeId"`
			Points int       `db:"points"`
			Reason string    `db:"reason"`
			At     time.Time `db:"createdAt"`
		}{}
		if err := s.db.Select(&rows, `SELECT k."employeeId", -k.points AS points, k.reason, k."createdAt"
			FROM "KpiEvaluation" k
			WHERE NOT k.cancelled AND k.points < 0 AND k."createdAt" >= $1 AND k."createdAt" < $2
			ORDER BY k."employeeId", k."createdAt"`, from, next); err != nil {
			return nil, err
		}
		sum := map[string]int{}
		ev := map[string][]DeductionEvidence{}
		order := []string{}
		for _, x := range rows {
			if _, ok := sum[x.Emp]; !ok {
				order = append(order, x.Emp)
			}
			sum[x.Emp] += x.Points
			ev[x.Emp] = append(ev[x.Emp], DeductionEvidence{Label: "خصم KPI: " + x.Reason, Value: strconv.Itoa(x.Points) + " نقطة", At: x.At.Format("2006-01-02")})
		}
		for _, e := range order {
			if sum[e] >= th {
				out = append(out, deductionCandidate{e, key, fmt.Sprintf("انخصم من الـKPI %d نقطة هذا الشهر (الحد %d)", sum[e], th), ev[e]})
			}
		}
	case DeductionTriggerLate, DeductionTriggerAbsent:
		// الدوام بالأيام: يبدّي من اليوم الي بعد التفعيل حتى ما ينحسب يوم التفعيل (صار قبل التفعيل جزئياً).
		day := r.ActivatedAt.In(debriefLoc)
		start := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, debriefLoc)
		if start.Before(month) {
			start = month
		}
		d, err := Disciplines(s.db, nil, start, next, now)
		if err != nil {
			return nil, err
		}
		want, word := "LATE", "تأخير بلا عذر"
		if r.Trigger == DeductionTriggerAbsent {
			want, word = "ABSENT", "غياب بلا إجازة"
		}
		for emp, x := range d {
			n := x.Late
			if want == "ABSENT" {
				n = x.Absent
			}
			if n < th {
				continue
			}
			ev := []DeductionEvidence{}
			for _, it := range x.Items {
				if it.Status != want {
					continue
				}
				v := ""
				if it.LateMin > 0 {
					v = strconv.Itoa(it.LateMin) + " دقيقة"
					if it.CheckIn != "" {
						v += " (حضور " + it.CheckIn + "، الشفت " + it.Shift + ")"
					}
				}
				ev = append(ev, DeductionEvidence{Label: word, Value: v, At: it.Date})
			}
			out = append(out, deductionCandidate{emp, key, fmt.Sprintf("%s %d يوم هذا الشهر (الحد %d)", word, n, th), ev})
		}
	case DeductionTriggerComplaint:
		rows := []struct {
			ID    string    `db:"id"`
			Emp   string    `db:"employeeId"`
			Code  *string   `db:"code"`
			Notes *string   `db:"notes"`
			At    time.Time `db:"inspectedAt"`
		}{}
		if err := s.db.Select(&rows, `SELECT q.id, q."penalizedEmployeeId" AS "employeeId", b.code,
				COALESCE(q."inspectionNotes", q."inspectionResult") AS notes, q."inspectedAt"
			FROM "QualityFollowUp" q
			LEFT JOIN "Booking" b ON b.id = q."bookingId"
			LEFT JOIN "KpiEvaluation" k ON k.id = q."kpiEvaluationId"
			WHERE q."penalizedEmployeeId" IS NOT NULL AND q."inspectedAt" >= $1 AND q."inspectedAt" < $2
			  AND (k.id IS NULL OR NOT k.cancelled)
			ORDER BY q."inspectedAt"`, from, next); err != nil {
			return nil, err
		}
		for _, x := range rows {
			ev := []DeductionEvidence{{Label: "حكم مهندس الجودة على الشكوى", At: x.At.In(debriefLoc).Format("2006-01-02")}}
			if x.Code != nil {
				ev = append(ev, DeductionEvidence{Label: "رقم الحجز", Value: *x.Code})
			}
			if x.Notes != nil && strings.TrimSpace(*x.Notes) != "" {
				ev = append(ev, DeductionEvidence{Label: "ملاحظة الفحص", Value: strings.TrimSpace(*x.Notes)})
			}
			out = append(out, deductionCandidate{x.Emp, "q:" + x.ID, "شكوى زبون ثبتت على الموظف بحكم مهندس الجودة", ev})
		}
	case DeductionTriggerDiscipline:
		rows := []struct {
			Emp    string `db:"employeeId"`
			Points int    `db:"points"`
		}{}
		if err := s.db.Select(&rows, `SELECT "employeeId", points FROM "DisciplinePoints" WHERE points < $1`, th); err != nil {
			return nil, err
		}
		for _, x := range rows {
			out = append(out, deductionCandidate{x.Emp, key, fmt.Sprintf("رصيد الانضباط %d من ١٠٠ (تحت الحد %d)", x.Points, th),
				[]DeductionEvidence{{Label: "رصيد نقاط الانضباط", Value: strconv.Itoa(x.Points) + " من ١٠٠", At: now.In(debriefLoc).Format("2006-01-02")}}})
		}
	}
	return out, nil
}

// ═══ القرار والاعتراض ═══

func (s *DeductionService) lock(tx *sqlx.Tx, id string) (Deduction, error) {
	var d Deduction
	err := tx.Get(&d, `SELECT d.id, d."ruleId", '' AS "ruleTitle", '' AS trigger, d."employeeId", '' AS employee, d.month, d.amount, d.reason,
			d.evidence, d.status, d.approver, NULL::text AS "decidedBy", d."decidedAt", d."decisionNote", d."objectionUntil",
			d."objectionText", d."objectedAt", NULL::text AS "objectionBy", d."objectionNote", d."finalAt", NULL::text AS "createdBy", d."createdAt"
		FROM "Deduction" d WHERE d.id = $1 FOR UPDATE`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrDeductionNotFound
	}
	return d, err
}

// Decide الموافق يوافق (يتبلّغ الموظف وتبدي مدة الاعتراض) أو يرفض بسبب.
func (s *DeductionService) Decide(a DeductionActor, id string, approve bool, note string) error {
	note = strings.TrimSpace(note)
	if !approve && len([]rune(note)) < 3 {
		return errors.New("اكتب سبب الرفض")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d, err := s.lock(tx, id)
	if err != nil {
		return err
	}
	if d.Status != "pending" {
		return ErrDeductionClosed
	}
	if !s.canDecide(a, d.Approver, d.EmployeeID) {
		return ErrDeductionNotYours
	}
	var days int
	if err := tx.Get(&days, `SELECT COALESCE((SELECT "objectionDays" FROM "DeductionSettings" WHERE id = 1), 7)`); err != nil {
		return err
	}
	if approve {
		_, err = tx.Exec(`UPDATE "Deduction" SET status = 'notified', "decidedById" = $2, "decidedAt" = now(), "decisionNote" = NULLIF($3, ''),
			"objectionUntil" = now() + make_interval(days => $4) WHERE id = $1`, id, a.ID, note, days)
	} else {
		_, err = tx.Exec(`UPDATE "Deduction" SET status = 'rejected', "decidedById" = $2, "decidedAt" = now(), "decisionNote" = $3 WHERE id = $1`, id, a.ID, note)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if approve && s.notif != nil {
		_ = s.notif.Create(d.EmployeeID, "DEDUCTION_NOTICE", fmt.Sprintf(
			"📏 خصم %s — %s. الدليل والتفاصيل بصفحة «خصوماتي»، ويحق لك الاعتراض خلال %d أيام.", dedIQD(d.Amount), d.Reason, days))
	}
	return nil
}

// Object الموظف يعترض على خصمه بسبب، داخل المدة.
func (s *DeductionService) Object(employeeID, id, text string) error {
	text = strings.TrimSpace(text)
	if n := len([]rune(text)); n < 10 || n > 1000 {
		return errors.New("اكتب سبب اعتراضك بوضوح (١٠ أحرف فأكثر)")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d, err := s.lock(tx, id)
	if err != nil {
		return err
	}
	if d.EmployeeID != employeeID {
		return ErrDeductionNotFound
	}
	if d.Status != "notified" {
		return errors.New("الاعتراض متاح فقط على خصم مبلَّغ لم يُحسم بعد")
	}
	if d.ObjectionUntil != nil && s.now().After(*d.ObjectionUntil) {
		return errors.New("انتهت مدة الاعتراض")
	}
	if _, err := tx.Exec(`UPDATE "Deduction" SET status = 'objected', "objectionText" = $2, "objectedAt" = now() WHERE id = $1`, id, text); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.notif != nil {
		_ = s.notif.CreateForRole("OWNER", "DEDUCTION_REVIEW", "📏 اعتراض على خصم بانتظار حسمك: "+dedIQD(d.Amount)+" — "+d.Reason)
	}
	return nil
}

// DecideObjection المالك يحسم الاعتراض: يقبله (ينلغي الخصم) أو يرفضه (يصير نهائياً) — بملاحظة.
func (s *DeductionService) DecideObjection(a DeductionActor, id string, accept bool, note string) error {
	if !a.IsOwner {
		return ErrDeductionNotYours
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) < 3 {
		return errors.New("اكتب ملاحظة الحسم حتى تصل للموظف")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d, err := s.lock(tx, id)
	if err != nil {
		return err
	}
	if d.Status != "objected" {
		return ErrDeductionClosed
	}
	if d.EmployeeID == a.ID {
		return ErrDeductionNotYours
	}
	status, word := "final", "رُفض اعتراضك وصار الخصم نهائياً"
	if accept {
		status, word = "cancelled", "قُبل اعتراضك وأُلغي الخصم"
	}
	if _, err := tx.Exec(`UPDATE "Deduction" SET status = $2, "objectionDecidedById" = $3, "objectionDecidedAt" = now(), "objectionNote" = $4,
			"finalAt" = CASE WHEN $2 = 'final' THEN now() ELSE NULL END WHERE id = $1`, id, status, a.ID, note); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.notif != nil {
		_ = s.notif.Create(d.EmployeeID, "DEDUCTION_NOTICE", fmt.Sprintf("📏 %s (%s): %s", word, dedIQD(d.Amount), note))
	}
	return nil
}

// Cancel المالك يلغي خصماً مفتوحاً بسبب (مثلاً الدليل غلط).
func (s *DeductionService) Cancel(a DeductionActor, id, note string) error {
	if !a.IsOwner {
		return ErrDeductionNotYours
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) < 3 {
		return errors.New("اكتب سبب الإلغاء")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d, err := s.lock(tx, id)
	if err != nil {
		return err
	}
	if d.Status == "final" || d.Status == "rejected" || d.Status == "cancelled" {
		return ErrDeductionClosed
	}
	col := `"decisionNote"`
	if d.Status != "pending" {
		col = `"objectionNote"`
	}
	if _, err := tx.Exec(`UPDATE "Deduction" SET status = 'cancelled', `+col+` = $2,
			"decidedById" = COALESCE("decidedById", $3), "decidedAt" = COALESCE("decidedAt", now()) WHERE id = $1`, id, note, a.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if d.Status != "pending" && s.notif != nil {
		_ = s.notif.Create(d.EmployeeID, "DEDUCTION_NOTICE", fmt.Sprintf("📏 أُلغي الخصم (%s): %s", dedIQD(d.Amount), note))
	}
	return nil
}

// Finalize الخصم المبلَّغ الي عبرت مدة اعتراضه بلا اعتراض يصير نهائياً.
func (s *DeductionService) Finalize() int {
	res, err := s.db.Exec(`UPDATE "Deduction" SET status = 'final', "finalAt" = now()
		WHERE status = 'notified' AND "objectionUntil" < now()`)
	if err != nil {
		log.Printf("[deductions] تثبيت: %v", err)
		return 0
	}
	n, _ := res.RowsAffected()
	return int(n)
}

// ═══ القراءة ═══

const deductionSelect = `SELECT d.id, d."ruleId", r.title AS "ruleTitle", r.trigger, d."employeeId", COALESCE(e.name, '—') AS employee,
		d.month, d.amount, d.reason, d.evidence, d.status, d.approver, x.name AS "decidedBy", d."decidedAt", d."decisionNote",
		d."objectionUntil", d."objectionText", d."objectedAt", o.name AS "objectionBy", d."objectionNote", d."finalAt",
		c.name AS "createdBy", d."createdAt"
	FROM "Deduction" d
	JOIN "DeductionRule" r ON r.id = d."ruleId"
	LEFT JOIN "Employee" e ON e.id = d."employeeId"
	LEFT JOIN "Employee" x ON x.id = d."decidedById"
	LEFT JOIN "Employee" o ON o.id = d."objectionDecidedById"
	LEFT JOIN "Employee" c ON c.id = d."createdById"`

// List للمراجعين: المالك والمدير يشوفون الكل؛ المراقب يشوف الكل (هو المتابع)؛ ماسك الكرسي يشوف
// خصومات موظفيه الي بانتظاره. status و month اختياريين.
func (s *DeductionService) List(a DeductionActor, status, month string) ([]Deduction, error) {
	s.Finalize()
	out := []Deduction{}
	err := s.db.Select(&out, deductionSelect+`
		WHERE ($1 = '' OR d.status = $1) AND ($2 = '' OR to_char(d.month, 'YYYY-MM') = $2)
		ORDER BY d."createdAt" DESC LIMIT 1000`, status, month)
	if err != nil {
		return nil, err
	}
	shown := out[:0]
	for _, d := range out {
		d.CanDecide = d.Status == "pending" && s.canDecide(a, d.Approver, d.EmployeeID)
		d.CanObjectDecide = d.Status == "objected" && a.IsOwner && d.EmployeeID != a.ID
		if a.boss() || a.IsMonitor || d.CanDecide {
			shown = append(shown, d)
		}
	}
	return shown, nil
}

// Mine خصومات الموظف نفسه — بعد الموافقة بس (الي بانتظار الموافق أو المرفوض ما يخصّه بعد).
func (s *DeductionService) Mine(employeeID string) ([]Deduction, error) {
	s.Finalize()
	out := []Deduction{}
	err := s.db.Select(&out, deductionSelect+`
		WHERE d."employeeId" = $1 AND d.status IN ('notified', 'objected', 'final', 'cancelled') AND d."decidedAt" IS NOT NULL
		  AND NOT (d.status = 'cancelled' AND d."objectionUntil" IS NULL)
		ORDER BY d."createdAt" DESC`, employeeID)
	return out, err
}

// DeductionSheetRow كشف الشهر لكل موظف: النهائي، والي بالطريق (مبلّغ أو معترض عليه أو ينتظر الموافقة).
type DeductionSheetRow struct {
	EmployeeID string   `db:"employeeId" json:"employeeId"`
	Employee   string   `db:"employee" json:"employee"`
	Final      int64    `db:"final" json:"final"`
	Open       int64    `db:"open" json:"open"`
	Count      int      `db:"count" json:"count"`
}

func (s *DeductionService) Sheet(month string) ([]DeductionSheetRow, error) {
	s.Finalize()
	out := []DeductionSheetRow{}
	err := s.db.Select(&out, `SELECT d."employeeId", COALESCE(e.name, '—') AS employee,
			COALESCE(sum(d.amount) FILTER (WHERE d.status = 'final'), 0) AS final,
			COALESCE(sum(d.amount) FILTER (WHERE d.status IN ('pending', 'notified', 'objected')), 0) AS open,
			count(*) FILTER (WHERE d.status IN ('pending', 'notified', 'objected', 'final')) AS count
		FROM "Deduction" d LEFT JOIN "Employee" e ON e.id = d."employeeId"
		WHERE to_char(d.month, 'YYYY-MM') = $1
		GROUP BY d."employeeId", e.name
		HAVING count(*) FILTER (WHERE d.status IN ('pending', 'notified', 'objected', 'final')) > 0
		ORDER BY final DESC, employee`, month)
	return out, err
}

// DeductionPeople قائمة خفيفة للخصم اليدوي (بلا المدير والمالك).
func (s *DeductionService) People() ([]DeductionPick, error) {
	out := []DeductionPick{}
	err := s.db.Select(&out, `SELECT id, name FROM "Employee" WHERE status::text = 'ACTIVE' AND role::text NOT IN ('ADMIN', 'OWNER') ORDER BY name`)
	return out, err
}

// DeductionPick صف اختيار بسيط.
type DeductionPick struct {
	ID   string `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

// StartDeductionWatch كل ٣ ساعات: يثبّت المنتهية مدة اعتراضها، ويكشف القواعد المفعّلة. القواعد
// المطفأة ما تسوي شي، فقبل ما يفعّل المالك أي قاعدة هذا ما يخصم من أحد.
func StartDeductionWatch(s *DeductionService) {
	go func() {
		time.Sleep(9 * time.Minute)
		for {
			if res, err := s.Run(); err != nil {
				log.Printf("[deductions] الكشف: %v", err)
			} else if res.Created > 0 {
				log.Printf("[deductions] خصومات جديدة بانتظار الموافقة: %d", res.Created)
			}
			time.Sleep(3 * time.Hour)
		}
	}()
}
