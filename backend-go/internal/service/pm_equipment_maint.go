package service

// ═══ 🔧 مركز القيادة ← صيانة المعدات والآليات (الموجة الثانية، الوحدة ٢٨) ═══
// خطة صيانة لكل معدة: بنود دورية كل كذا ساعة تشغيل (الساعات من سجل التشغيل نفسه) أو كل كذا يوم.
// سجل الصيانة (دورية، تصليح، فحص) بتاريخها وساعات المعدة وقتها وكلفتها. الصيانة على بند تصفّر عدّه.
// إذا انربطت الصيانة بمشروع تنكتب كلفتها مصروفاً عليه بنفس المعاملة، وتنلغى وياها.
// الحالة لكل بند: مستحقة (فاتت ساعاتها أو تاريخها)، قريبة (باقي 10% من الساعات أو 14 يوماً)، أو سليمة.
// ماكو حذف: إيقاف البند وإلغاء الصيانة بسبب.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

var pmServiceKinds = []string{"preventive", "repair", "inspection"}

const pmMaintSoonDays = 14

type PmEqPlan struct {
	ID            string   `db:"id" json:"id"`
	EquipmentID   string   `db:"equipmentId" json:"equipmentId"`
	EquipmentCode string   `db:"equipmentCode" json:"equipmentCode"`
	EquipmentName string   `db:"equipmentName" json:"equipmentName"`
	Title         string   `db:"title" json:"title"`
	EveryHours    *int     `db:"everyHours" json:"everyHours"`
	EveryDays     *int     `db:"everyDays" json:"everyDays"`
	LastOn        string   `db:"lastOn" json:"lastOn"` // آخر صيانة على البند، أو تاريخ الأساس
	LastHours     float64  `db:"lastHours" json:"lastHours"`
	Serviced      bool     `db:"serviced" json:"serviced"` // انسوت عليه صيانة فعلاً
	HoursNow      float64  `db:"hoursNow" json:"hoursNow"`
	HoursLeft     *float64 `json:"hoursLeft"`
	DueOn         *string  `json:"dueOn"`
	DaysLeft      *int     `json:"daysLeft"`
	State         string   `json:"state"` // due | soon | ok
}

type PmEqService struct {
	ID            string     `db:"id" json:"id"`
	EquipmentID   string     `db:"equipmentId" json:"equipmentId"`
	EquipmentCode string     `db:"equipmentCode" json:"equipmentCode"`
	EquipmentName string     `db:"equipmentName" json:"equipmentName"`
	PlanTitle     *string    `db:"planTitle" json:"planTitle"`
	Kind          string     `db:"kind" json:"kind"`
	ServicedOn    string     `db:"servicedOn" json:"servicedOn"`
	HoursAt       float64    `db:"hoursAt" json:"hoursAt"`
	Description   string     `db:"description" json:"description"`
	Vendor        *string    `db:"vendor" json:"vendor"`
	Cost          *float64   `db:"cost" json:"cost"`
	ProjectName   *string    `db:"projectName" json:"projectName"`
	CreatedBy     string     `db:"createdByName" json:"createdByName"`
	VoidedAt      *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason    *string    `db:"voidReason" json:"voidReason"`
}

type PmMaintenance struct {
	Plans    []PmEqPlan    `json:"plans"`
	Services []PmEqService `json:"services"`
	Summary  struct {
		Due      int     `json:"due"`
		Soon     int     `json:"soon"`
		Plans    int     `json:"plans"`
		CostYear float64 `json:"costYear"` // كلفة الصيانة المسجلة هذه السنة
	} `json:"summary"`
}

const pmEqHours = `COALESCE((SELECT SUM(u.hours) FROM "PmEquipmentUse" u WHERE u."equipmentId" = q.id AND u."voidedAt" IS NULL), 0)::float8`

// Maintenance خطة الصيانة لكل المعدات غير الموقوفة (المستحق أولاً)، وآخر سجل الصيانة.
func (s *PmService) Maintenance() (*PmMaintenance, error) {
	today := s.Today()
	out := &PmMaintenance{Plans: []PmEqPlan{}, Services: []PmEqService{}}
	if err := s.db.Select(&out.Plans, `SELECT pl.id, pl."equipmentId", q.code AS "equipmentCode", q.name AS "equipmentName", pl.title, pl."everyHours", pl."everyDays",
		to_char(COALESCE(ls."servicedOn", pl."baseOn"), 'YYYY-MM-DD') AS "lastOn", COALESCE(ls."hoursAt", pl."baseHours")::float8 AS "lastHours",
		ls."servicedOn" IS NOT NULL AS serviced, `+pmEqHours+` AS "hoursNow"
		FROM "PmEquipmentPlan" pl JOIN "PmEquipment" q ON q.id = pl."equipmentId"
		LEFT JOIN LATERAL (SELECT sv."servicedOn", sv."hoursAt" FROM "PmEquipmentService" sv
			WHERE sv."planId" = pl.id AND sv."voidedAt" IS NULL ORDER BY sv."servicedOn" DESC, sv."createdAt" DESC LIMIT 1) ls ON true
		WHERE pl."retiredAt" IS NULL AND q."retiredAt" IS NULL
		ORDER BY q.code, pl."createdAt"`); err != nil {
		return nil, err
	}
	for i := range out.Plans {
		p := &out.Plans[i]
		p.State = "ok"
		if p.EveryHours != nil {
			left := math.Round((p.LastHours+float64(*p.EveryHours)-p.HoursNow)*10) / 10
			p.HoursLeft = &left
			switch {
			case left <= 0:
				p.State = "due"
			case left <= float64(*p.EveryHours)*0.1:
				p.State = "soon"
			}
		}
		if p.EveryDays != nil {
			last, _ := time.Parse("2006-01-02", p.LastOn)
			due := last.AddDate(0, 0, *p.EveryDays)
			d := due.Format("2006-01-02")
			days := int(due.Sub(today).Hours() / 24)
			p.DueOn, p.DaysLeft = &d, &days
			switch {
			case days <= 0:
				p.State = "due"
			case days <= pmMaintSoonDays && p.State == "ok":
				p.State = "soon"
			}
		}
		switch p.State {
		case "due":
			out.Summary.Due++
		case "soon":
			out.Summary.Soon++
		}
	}
	out.Summary.Plans = len(out.Plans)
	rank := map[string]int{"due": 0, "soon": 1, "ok": 2}
	sort.SliceStable(out.Plans, func(i, j int) bool { return rank[out.Plans[i].State] < rank[out.Plans[j].State] })
	if err := s.db.Select(&out.Services, `SELECT sv.id, sv."equipmentId", q.code AS "equipmentCode", q.name AS "equipmentName", pl.title AS "planTitle", sv.kind,
		to_char(sv."servicedOn", 'YYYY-MM-DD') AS "servicedOn", sv."hoursAt"::float8 AS "hoursAt", sv.description, sv.vendor, sv.cost::float8 AS cost,
		pr.name AS "projectName", e.name AS "createdByName", sv."voidedAt", sv."voidReason"
		FROM "PmEquipmentService" sv JOIN "PmEquipment" q ON q.id = sv."equipmentId" JOIN "Employee" e ON e.id = sv."createdById"
		LEFT JOIN "PmEquipmentPlan" pl ON pl.id = sv."planId" LEFT JOIN "PmProject" pr ON pr.id = sv."projectId"
		ORDER BY sv."servicedOn" DESC, sv."createdAt" DESC LIMIT 300`); err != nil {
		return nil, err
	}
	if err := s.db.Get(&out.Summary.CostYear, `SELECT COALESCE(SUM(cost), 0)::float8 FROM "PmEquipmentService"
		WHERE "voidedAt" IS NULL AND date_trunc('year', "servicedOn") = date_trunc('year', $1::date)`, today); err != nil {
		return nil, err
	}
	return out, nil
}

type PmEqPlanInput struct {
	Title      string   `json:"title"`
	EveryHours *int     `json:"everyHours"`
	EveryDays  *int     `json:"everyDays"`
	BaseOn     *string  `json:"baseOn"`    // افتراضياً اليوم
	BaseHours  *float64 `json:"baseHours"` // افتراضياً ساعات المعدة الحالية
}

// eqLabel رمز المعدة واسمها، والمعدة لازم تكون غير موقوفة.
func (s *PmService) eqLabel(q sqlx.Queryer, id string) (string, error) {
	var r struct {
		Label   string `db:"label"`
		Retired bool   `db:"retired"`
	}
	if err := sqlx.Get(q, &r, `SELECT code || ' ' || name AS label, "retiredAt" IS NOT NULL AS retired FROM "PmEquipment" WHERE id=$1`, id); err != nil {
		return "", PmUserErr("المعدة غير موجودة")
	}
	if r.Retired {
		return "", PmUserErr("المعدة موقوفة")
	}
	return r.Label, nil
}

// AddEquipmentPlan يضيف بند صيانة دورية للمعدة.
func (s *PmService) AddEquipmentPlan(actor, equipmentID string, in PmEqPlanInput) (string, error) {
	in.Title = strings.TrimSpace(in.Title)
	base, err := pdate(in.BaseOn, "تاريخ الأساس")
	switch {
	case err != nil:
		return "", err
	case runes(in.Title) < 3 || runes(in.Title) > 120:
		return "", PmUserErr("وصف البند من 3 إلى 120 حرفاً")
	case in.EveryHours == nil && in.EveryDays == nil:
		return "", PmUserErr("حدّد كل كم ساعة تشغيل أو كل كم يوم")
	case in.EveryHours != nil && (*in.EveryHours < 1 || *in.EveryHours > 20000):
		return "", PmUserErr("الساعات من 1 إلى 20000")
	case in.EveryDays != nil && (*in.EveryDays < 1 || *in.EveryDays > 3650):
		return "", PmUserErr("الأيام من 1 إلى 3650")
	case base != nil && base.After(s.Today()):
		return "", PmUserErr("تاريخ الأساس في المستقبل")
	case in.BaseHours != nil && *in.BaseHours < 0:
		return "", PmUserErr("ساعات الأساس بلا سالب")
	}
	if base == nil {
		t := s.Today()
		base = &t
	}
	if _, err := s.eqLabel(s.db, equipmentID); err != nil {
		return "", err
	}
	var id string
	err = s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		var hours float64
		if in.BaseHours != nil {
			hours = math.Round(*in.BaseHours*10) / 10
		} else if err := tx.Get(&hours, `SELECT `+strings.ReplaceAll(pmEqHours, "q.id", "$1")+``, equipmentID); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmEquipmentPlan" ("equipmentId", title, "everyHours", "everyDays", "baseOn", "baseHours", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, equipmentID, in.Title, in.EveryHours, in.EveryDays, base, hours, actor)
	})
	return id, err
}

// RetireEquipmentPlan يوقف بند صيانة ما عاد مطلوباً (بسبب).
func (s *PmService) RetireEquipmentPlan(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإيقاف")
	}
	return s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmEquipmentPlan" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3 WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("البند موقوف مسبقاً أو غير موجود")
		}
		return nil
	})
}

type PmEqServiceInput struct {
	PlanID      *string  `json:"planId"`
	Kind        string   `json:"kind"`
	ServicedOn  string   `json:"servicedOn"`
	HoursAt     *float64 `json:"hoursAt"` // افتراضياً ساعات التشغيل المسجلة لحد يوم الصيانة
	Description string   `json:"description"`
	Vendor      *string  `json:"vendor"`
	Cost        *float64 `json:"cost"`
	ProjectID   *string  `json:"projectId"` // تُحمَّل الكلفة على هذا المشروع
}

// AddEquipmentService يسجّل صيانة على المعدة. على بند خطة: يصفّر عدّه. على مشروع: كلفتها مصروف عليه.
func (s *PmService) AddEquipmentService(actor, equipmentID string, in PmEqServiceInput) (string, error) {
	in.Description, in.Vendor, in.PlanID, in.ProjectID = strings.TrimSpace(in.Description), trim(in.Vendor), trim(in.PlanID), trim(in.ProjectID)
	d, err := pdate(&in.ServicedOn, "تاريخ الصيانة")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الصيانة")
	case d.After(s.Today()):
		return "", PmUserErr("الصيانة لا تُسجَّل للمستقبل")
	case !oneOf(in.Kind, pmServiceKinds...):
		return "", PmUserErr("نوع الصيانة")
	case runes(in.Description) < 3 || runes(in.Description) > 300:
		return "", PmUserErr("وصف الصيانة من 3 إلى 300 حرف")
	case in.Vendor != nil && runes(*in.Vendor) > 160:
		return "", PmUserErr("الجهة المنفذة 160 حرفاً كحد أعلى")
	case in.Cost != nil && (*in.Cost < 0 || *in.Cost != math.Trunc(*in.Cost) || *in.Cost > 1e13):
		return "", PmUserErr("الكلفة بالدينار الكامل وبلا سالب")
	case in.HoursAt != nil && *in.HoursAt < 0:
		return "", PmUserErr("ساعات المعدة بلا سالب")
	}
	label, err := s.eqLabel(s.db, equipmentID)
	if err != nil {
		return "", err
	}
	pid := ""
	if in.ProjectID != nil {
		pid = *in.ProjectID
	}
	detail := fmt.Sprintf("صيانة %s · %s · %s", label, in.ServicedOn, in.Description)
	var id string
	err = s.tx(pid, actor, "equipment.service", detail, func(tx *sqlx.Tx) error {
		if in.PlanID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT "retiredAt" IS NULL FROM "PmEquipmentPlan" WHERE id=$1 AND "equipmentId"=$2`, *in.PlanID, equipmentID); err != nil {
				return PmUserErr("بند الخطة ليس لهذه المعدة")
			}
			if !ok {
				return PmUserErr("بند الخطة موقوف")
			}
		}
		var hours float64
		if in.HoursAt != nil {
			hours = math.Round(*in.HoursAt*10) / 10
		} else if err := tx.Get(&hours, `SELECT COALESCE(SUM(hours), 0)::float8 FROM "PmEquipmentUse" WHERE "equipmentId"=$1 AND "voidedAt" IS NULL AND "useDate" <= $2`, equipmentID, d); err != nil {
			return err
		}
		var costID *string
		if pid != "" && in.Cost != nil && *in.Cost > 0 {
			var cid string
			if err := tx.Get(&cid, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById")
				VALUES ($1,$2,'equipment',$3,$4,$5,$6) RETURNING id`, pid, d, "صيانة "+label+": "+in.Description, int64(*in.Cost), in.Vendor, actor); err != nil {
				return err
			}
			costID = &cid
		}
		if err := tx.Get(&id, `INSERT INTO "PmEquipmentService" ("equipmentId", "planId", kind, "servicedOn", "hoursAt", description, vendor, cost, "projectId", "costId", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, equipmentID, in.PlanID, in.Kind, d, hours, in.Description, in.Vendor, in.Cost, in.ProjectID, costID, actor); err != nil {
			return fkErr(err)
		}
		_, err := tx.Exec(`UPDATE "PmEquipment" SET "updatedAt"=now() WHERE id=$1`, equipmentID)
		return err
	})
	return id, err
}

// VoidEquipmentService يلغي صيانة انسجلت غلط (بسبب)، ويلغي مصروفها على المشروع معها.
func (s *PmService) VoidEquipmentService(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var sv struct {
		ProjectID *string    `db:"projectId"`
		CostID    *string    `db:"costId"`
		Voided    *time.Time `db:"voidedAt"`
		Code      string     `db:"code"`
	}
	if err := s.db.Get(&sv, `SELECT sv."projectId", sv."costId", sv."voidedAt", q.code FROM "PmEquipmentService" sv JOIN "PmEquipment" q ON q.id=sv."equipmentId" WHERE sv.id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	if sv.Voided != nil {
		return PmUserErr("الصيانة ملغاة مسبقاً")
	}
	pid := ""
	if sv.ProjectID != nil {
		pid = *sv.ProjectID
	}
	return s.tx(pid, actor, "equipment.service.void", sv.Code+" — "+reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmEquipmentService" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return err
		}
		if sv.CostID != nil {
			_, err = tx.Exec(`UPDATE "PmCost" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, *sv.CostID, actor, "إلغاء صيانة معدة: "+reason)
		}
		return err
	})
}
