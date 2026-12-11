package service

// ═══ 📜 مركز القيادة ← سجل الرخص والموافقات الرسمية (الموجة الثانية، الوحدة ٢٣) ═══
// لكل مشروع رخصه وموافقاته من الجهات الرسمية برقم PRM-NNN: قيد التحضير ← مقدّمة ← موافَق عليها
// (ويا تاريخ انتهاء اختياري) أو مرفوضة (بسبب). التجديد رخصة جديدة مربوطة بالموافَق عليها، والقديمة
// تبقى بتاريخها. «مطلوبة قبل» ينذر إذا فات والرخصة بعد ما صدرت. الرسوم بالدينار الكامل، وهي رسوم
// الجهة الرسمية — مو غرامة. ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع وبنفس المعاملة.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmPermitKinds = []string{"building", "excavation", "road", "power", "solar_grid", "water", "civil_defense", "environment", "municipality", "safety", "other"}

// pmPermitSoon كم يوم قبل الانتهاء يبدأ الإنذار.
const pmPermitSoon = 30

type PmPermit struct {
	ID           string     `db:"id" json:"id"`
	ProjectID    string     `db:"projectId" json:"projectId"`
	ProjectName  string     `db:"projectName" json:"projectName"`
	Code         string     `db:"code" json:"code"`
	Kind         string     `db:"kind" json:"kind"`
	Authority    string     `db:"authority" json:"authority"`
	Title        string     `db:"title" json:"title"`
	Status       string     `db:"status" json:"status"`
	RefNo        *string    `db:"refNo" json:"refNo"`
	NeededBy     *string    `db:"neededBy" json:"neededBy"`
	SubmittedOn  *string    `db:"submittedOn" json:"submittedOn"`
	DecidedOn    *string    `db:"decidedOn" json:"decidedOn"`
	ExpiresOn    *string    `db:"expiresOn" json:"expiresOn"`
	DaysLeft     *int       `db:"daysLeft" json:"daysLeft"`       // للموافَق عليها بتاريخ انتهاء (سالب = منتهية)
	WaitingDays  *int       `db:"waitingDays" json:"waitingDays"` // المقدّمة: أيام بلا قرار
	NeededLate   bool       `db:"neededLate" json:"neededLate"`   // فات «مطلوبة قبل» وما صدرت
	Fee          *float64   `db:"fee" json:"fee"`
	Note         *string    `db:"note" json:"note"`
	DecisionNote *string    `db:"decisionNote" json:"decisionNote"`
	RenewsID     *string    `db:"renewsId" json:"renewsId"`
	RenewsCode   *string    `db:"renewsCode" json:"renewsCode"`
	RenewedBy    *string    `db:"renewedBy" json:"renewedBy"`             // رمز التجديد الفعّال (غير المرفوض)
	RenewedOK    bool       `db:"renewedApproved" json:"renewedApproved"` // إلها تجديد موافَق عليه
	CreatedBy    string     `db:"createdByName" json:"createdByName"`
	CreatedAt    time.Time  `db:"createdAt" json:"createdAt"`
	VoidedAt     *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason   *string    `db:"voidReason" json:"voidReason"`
}

type PmPermitSummary struct {
	Total    int     `json:"total"`
	Pending  int     `json:"pending"`  // قيد التحضير أو مقدّمة
	Valid    int     `json:"valid"`    // موافَق عليها وما انتهت
	Soon     int     `json:"soon"`     // تنتهي خلال 30 يوماً
	Expired  int     `json:"expired"`  // منتهية بلا تجديد موافَق عليه
	Late     int     `json:"late"`     // فات «مطلوبة قبل»
	Rejected int     `json:"rejected"` // مرفوضة
	Fees     float64 `json:"fees"`     // رسوم الرخص الفعّالة
}

type PmPermits struct {
	Permits []PmPermit      `json:"permits"`
	Summary PmPermitSummary `json:"summary"`
}

func pmPermitCode(a string) string { return `'PRM-' || lpad(` + a + `.seq::text, 3, '0')` }

// pmPermitRenewed الرخصة إلها تجديد موافَق عليه (فتخرج من إنذارات الانتهاء).
const pmPermitRenewed = `EXISTS (SELECT 1 FROM "PmPermit" rn WHERE rn."renewsId"=p.id AND rn."voidedAt" IS NULL AND rn.status='approved')`

func pmPermitSelect(where string) string {
	return `SELECT p.id, p."projectId", pr.name AS "projectName", ` + pmPermitCode("p") + ` AS code, p.kind, p.authority, p.title, p.status, p."refNo",
		to_char(p."neededBy",'YYYY-MM-DD') AS "neededBy", to_char(p."submittedOn",'YYYY-MM-DD') AS "submittedOn",
		to_char(p."decidedOn",'YYYY-MM-DD') AS "decidedOn", to_char(p."expiresOn",'YYYY-MM-DD') AS "expiresOn",
		CASE WHEN p.status='approved' AND p."expiresOn" IS NOT NULL THEN (p."expiresOn" - $2::date) END AS "daysLeft",
		CASE WHEN p.status='submitted' THEN ($2::date - p."submittedOn") END AS "waitingDays",
		COALESCE(p.status IN ('preparing','submitted') AND p."neededBy" < $2::date, false) AS "neededLate",
		p.fee, p.note, p."decisionNote", p."renewsId", ` + pmPermitCode("o") + ` AS "renewsCode",
		(SELECT string_agg(` + pmPermitCode("x") + `, '، ' ORDER BY x.seq) FROM "PmPermit" x WHERE x."renewsId"=p.id AND x."voidedAt" IS NULL AND x.status<>'rejected') AS "renewedBy",
		` + pmPermitRenewed + ` AS "renewedApproved", e.name AS "createdByName", p."createdAt", p."voidedAt", p."voidReason"
		FROM "PmPermit" p JOIN "PmProject" pr ON pr.id=p."projectId" JOIN "Employee" e ON e.id=p."createdById" LEFT JOIN "PmPermit" o ON o.id=p."renewsId"
		WHERE ` + where
}

func permitSummary(list []PmPermit) PmPermitSummary {
	var sm PmPermitSummary
	for _, p := range list {
		if p.VoidedAt != nil {
			continue
		}
		sm.Total++
		if p.Fee != nil {
			sm.Fees += *p.Fee
		}
		if p.NeededLate {
			sm.Late++
		}
		switch p.Status {
		case "preparing", "submitted":
			sm.Pending++
		case "rejected":
			sm.Rejected++
		case "approved":
			switch {
			case p.DaysLeft == nil || *p.DaysLeft >= 0:
				sm.Valid++
				if p.DaysLeft != nil && *p.DaysLeft <= pmPermitSoon && !p.RenewedOK {
					sm.Soon++
				}
			case !p.RenewedOK:
				sm.Expired++
			}
		}
	}
	return sm
}

// Permits رخص المشروع: الفعّالة أولاً بالأحدث، والملغاة بالأخير.
func (s *PmService) Permits(projectID string) (*PmPermits, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	return s.permitList(`p."projectId"=$1 ORDER BY p."voidedAt" IS NOT NULL, p.seq DESC`, projectID)
}

// AllPermits رخص كل المشاريع غير المؤرشفة (الفعّالة بس) لصفحة الرخص العامة: الأقرب انتهاءً أولاً.
func (s *PmService) AllPermits() (*PmPermits, error) {
	return s.permitList(`$1::text IS NULL AND pr."archivedAt" IS NULL AND p."voidedAt" IS NULL
		ORDER BY (p.status IN ('preparing','submitted') AND p."neededBy" < $2::date) DESC,
		CASE WHEN p.status='approved' THEN p."expiresOn" END NULLS LAST, pr.name, p.seq`, nil)
}

func (s *PmService) permitList(where string, arg any) (*PmPermits, error) {
	out := &PmPermits{Permits: []PmPermit{}}
	if err := s.db.Select(&out.Permits, pmPermitSelect(where), arg, s.Today()); err != nil {
		return nil, err
	}
	out.Summary = permitSummary(out.Permits)
	return out, nil
}

type PmPermitInput struct {
	Kind      string   `json:"kind"`
	Authority string   `json:"authority"`
	Title     string   `json:"title"`
	RefNo     *string  `json:"refNo"`
	NeededBy  *string  `json:"neededBy"`
	Fee       *float64 `json:"fee"`
	Note      *string  `json:"note"`
	RenewsID  *string  `json:"renewsId"`
}

func checkFee(f *float64) error {
	if f != nil && (*f < 0 || *f != math.Trunc(*f) || *f > 1e13) {
		return PmUserErr("الرسوم بالدينار الكامل وبلا سالب")
	}
	return nil
}

// AddPermit يسجّل رخصة أو موافقة مطلوبة (قيد التحضير). التجديد = رخصة جديدة تشير لرخصة موافَق عليها
// بنفس المشروع وما إلها تجديد فعّال ثاني؛ نوعها نوع الأصل.
func (s *PmService) AddPermit(actor, projectID string, in PmPermitInput) (string, error) {
	in.Authority, in.Title = strings.TrimSpace(in.Authority), strings.TrimSpace(in.Title)
	in.RefNo, in.Note, in.RenewsID = trim(in.RefNo), trim(in.Note), trim(in.RenewsID)
	need, err := pdate(in.NeededBy, "مطلوبة قبل")
	switch {
	case err != nil:
		return "", err
	case in.RenewsID == nil && !oneOf(in.Kind, pmPermitKinds...):
		return "", PmUserErr("نوع الرخصة")
	case runes(in.Authority) < 2 || runes(in.Authority) > 160:
		return "", PmUserErr("الجهة الرسمية من 2 إلى 160 حرفاً")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return "", PmUserErr("وصف الرخصة من 3 إلى 200 حرف")
	}
	if err := checkFee(in.Fee); err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "permit.add", in.Authority+": "+in.Title, func(tx *sqlx.Tx) error {
		if in.RenewsID != nil {
			var o struct {
				Project string `db:"projectId"`
				Kind    string `db:"kind"`
				Status  string `db:"status"`
				Voided  bool   `db:"voided"`
				Taken   bool   `db:"taken"`
			}
			if err := tx.Get(&o, `SELECT "projectId", kind, status, "voidedAt" IS NOT NULL AS voided,
				EXISTS (SELECT 1 FROM "PmPermit" x WHERE x."renewsId"=p.id AND x."voidedAt" IS NULL AND x.status<>'rejected') AS taken
				FROM "PmPermit" p WHERE id=$1 FOR UPDATE`, *in.RenewsID); err != nil || o.Project != projectID {
				return PmUserErr("الرخصة الأصل ليست من هذا المشروع")
			}
			switch {
			case o.Voided:
				return PmUserErr("الرخصة الأصل ملغاة")
			case o.Status != "approved":
				return PmUserErr("التجديد لرخصة موافَق عليها فقط")
			case o.Taken:
				return PmUserErr("للرخصة تجديد قائم")
			case in.Kind != "" && in.Kind != o.Kind:
				return PmUserErr("التجديد بنفس نوع الرخصة الأصل")
			}
			in.Kind = o.Kind
		}
		return tx.Get(&id, `INSERT INTO "PmPermit" ("projectId", seq, kind, authority, title, "refNo", "neededBy", fee, note, "renewsId", "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmPermit" WHERE "projectId"=$1), $2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			projectID, in.Kind, in.Authority, in.Title, in.RefNo, need, in.Fee, in.Note, in.RenewsID, actor)
	})
	return id, err
}

type pmPermitRef struct {
	Project string    `db:"projectId"`
	Code    string    `db:"code"`
	Status  string    `db:"status"`
	Sub     time.Time `db:"sub"`
}

func (s *PmService) permitRef(id string) (pmPermitRef, error) {
	var r pmPermitRef
	if err := s.db.Get(&r, `SELECT p."projectId", `+pmPermitCode("p")+` AS code, p.status, COALESCE(p."submittedOn", p."createdAt"::date) AS sub
		FROM "PmPermit" p WHERE p.id=$1 AND p."voidedAt" IS NULL`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmPermitSubmit struct {
	SubmittedOn string  `json:"submittedOn"`
	RefNo       *string `json:"refNo"` // رقم المعاملة عند الجهة
}

// SubmitPermit يسجّل تقديم الطلب للجهة الرسمية.
func (s *PmService) SubmitPermit(actor, id string, in PmPermitSubmit) error {
	d, err := pdate(&in.SubmittedOn, "تاريخ التقديم")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("حدّد تاريخ التقديم")
	case d.After(s.Today()):
		return PmUserErr("تاريخ التقديم في المستقبل")
	}
	r, err := s.permitRef(id)
	if err != nil {
		return err
	}
	return s.tx(r.Project, actor, "permit.submit", r.Code+" قُدّمت بتاريخ "+d.Format("2006-01-02"), func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmPermit" SET status='submitted', "submittedOn"=$2, "refNo"=COALESCE($3, "refNo") WHERE id=$1 AND status='preparing' AND "voidedAt" IS NULL`, id, d, trim(in.RefNo))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("الرخصة ليست قيد التحضير")
		}
		return nil
	})
}

type PmPermitDecision struct {
	Decision  string  `json:"decision"` // approved | rejected
	DecidedOn string  `json:"decidedOn"`
	ExpiresOn *string `json:"expiresOn"`
	RefNo     *string `json:"refNo"` // رقم الرخصة الصادرة
	Note      *string `json:"note"`
}

// DecidePermit يسجّل قرار الجهة: موافقة (ويا تاريخ الانتهاء إن وُجد) أو رفض (بسبب).
func (s *PmService) DecidePermit(actor, id string, in PmPermitDecision) error {
	in.Note, in.RefNo = trim(in.Note), trim(in.RefNo)
	d, err := pdate(&in.DecidedOn, "تاريخ القرار")
	if err != nil {
		return err
	}
	exp, err := pdate(in.ExpiresOn, "تاريخ الانتهاء")
	switch {
	case err != nil:
		return err
	case in.Decision != "approved" && in.Decision != "rejected":
		return PmUserErr("القرار: موافقة أو رفض")
	case d == nil:
		return PmUserErr("حدّد تاريخ القرار")
	case d.After(s.Today()):
		return PmUserErr("تاريخ القرار في المستقبل")
	case in.Decision == "rejected" && (in.Note == nil || runes(*in.Note) < 3):
		return PmUserErr("اكتب سبب الرفض كما ورد من الجهة")
	case in.Decision == "rejected" && exp != nil:
		return PmUserErr("لا تاريخ انتهاء لرخصة مرفوضة")
	case exp != nil && !exp.After(*d):
		return PmUserErr("تاريخ الانتهاء بعد تاريخ القرار")
	}
	r, err := s.permitRef(id)
	if err != nil {
		return err
	}
	if r.Status != "submitted" {
		return PmUserErr("القرار لطلب مقدَّم فقط")
	}
	if d.Before(r.Sub) {
		return PmUserErr("تاريخ القرار قبل تاريخ التقديم")
	}
	word := map[string]string{"approved": " صدرت الموافقة", "rejected": " رُفضت"}[in.Decision]
	return s.tx(r.Project, actor, "permit.decide", r.Code+word, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmPermit" SET status=$2, "decidedOn"=$3, "expiresOn"=$4, "refNo"=COALESCE($5, "refNo"), "decisionNote"=$6
			WHERE id=$1 AND status='submitted' AND "voidedAt" IS NULL`, id, in.Decision, d, exp, in.RefNo, in.Note)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("القرار لطلب مقدَّم فقط")
		}
		return nil
	})
}

// VoidPermit يلغي رخصة انسجلت غلط (بسبب). الرخصة اللي إلها تجديد قائم تُلغى بعد إلغاء تجديدها.
func (s *PmService) VoidPermit(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	r, err := s.permitRef(id)
	if err != nil {
		return PmUserErr("الرخصة ملغاة مسبقاً")
	}
	return s.tx(r.Project, actor, "permit.void", r.Code+": "+reason, func(tx *sqlx.Tx) error {
		var taken bool
		if err := tx.Get(&taken, `SELECT EXISTS (SELECT 1 FROM "PmPermit" WHERE "renewsId"=$1 AND "voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		if taken {
			return PmUserErr("ألغِ تجديد هذه الرخصة أولاً")
		}
		res, err := tx.Exec(`UPDATE "PmPermit" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// permitAlerts إنذارات الرخص للوحة المشروع.
func permitAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Expired int `db:"expired"`
		Soon    int `db:"soon"`
		Late    int `db:"late"`
		Waiting int `db:"waiting"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		count(*) FILTER (WHERE p.status='approved' AND p."expiresOn" < $2::date AND NOT `+pmPermitRenewed+`) AS expired,
		count(*) FILTER (WHERE p.status='approved' AND p."expiresOn" BETWEEN $2::date AND $2::date + $3::int AND NOT `+pmPermitRenewed+`) AS soon,
		count(*) FILTER (WHERE p.status IN ('preparing','submitted') AND p."neededBy" < $2::date) AS late,
		count(*) FILTER (WHERE p.status='submitted' AND p."submittedOn" < $2::date - $3::int) AS waiting
		FROM "PmPermit" p WHERE p."projectId"=$1 AND p."voidedAt" IS NULL`, pid, today, pmPermitSoon); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Expired > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d رخصة منتهية الصلاحية بلا تجديد", c.Expired)})
	}
	if c.Late > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d رخصة فات موعد الحاجة إليها ولم تصدر", c.Late)})
	}
	if c.Soon > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d رخصة تنتهي خلال %d يوماً", c.Soon, pmPermitSoon)})
	}
	if c.Waiting > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d طلب رخصة مقدَّم منذ أكثر من %d يوماً بلا قرار", c.Waiting, pmPermitSoon)})
	}
	return out, nil
}
