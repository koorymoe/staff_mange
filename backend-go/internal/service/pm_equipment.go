package service

// ═══ 🚜 مركز القيادة ← سجل المعدات والآليات (الموجة الثانية، الوحدة ١٧) ═══
// كل معدة (مملوكة أو مؤجرة) برمز EQ-NNN وكلفة ساعة. التشغيل على مشروع بيوم = ساعات × كلفة الساعة
// وقتها، والمبلغ ينكتب مصروفاً (فئة المعدات) على المشروع بنفس المعاملة. المعدة ما تشتغل أكثر من
// 24 ساعة باليوم عبر كل المشاريع (قفل على المعدة). ماكو حذف: إيقاف المعدة وإلغاء التشغيل بسبب.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type PmEquipment struct {
	ID          string     `db:"id" json:"id"`
	Code        string     `db:"code" json:"code"`
	Name        string     `db:"name" json:"name"`
	Kind        string     `db:"kind" json:"kind"`
	Ownership   string     `db:"ownership" json:"ownership"`
	PartyID     *string    `db:"partyId" json:"partyId"`
	Party       *string    `db:"partyName" json:"partyName"`
	Serial      *string    `db:"serial" json:"serial"`
	HourlyCost  float64    `db:"hourlyCost" json:"hourlyCost"`
	Note        *string    `db:"note" json:"note"`
	RetiredAt   *time.Time `db:"retiredAt" json:"retiredAt"`
	Reason      *string    `db:"retireReason" json:"retireReason"`
	HoursMonth  float64    `db:"hoursMonth" json:"hoursMonth"`
	CostMonth   float64    `db:"costMonth" json:"costMonth"`
	HoursTotal  float64    `db:"hoursTotal" json:"hoursTotal"`
	CostTotal   float64    `db:"costTotal" json:"costTotal"`
	LastUse     *string    `db:"lastUse" json:"lastUse"`
	LastProject *string    `db:"lastProject" json:"lastProject"`
}

type PmEquipmentInput struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Ownership  string  `json:"ownership"`
	PartyID    *string `json:"partyId"`
	Serial     *string `json:"serial"`
	HourlyCost float64 `json:"hourlyCost"`
	Note       *string `json:"note"`
}

type PmEquipmentUse struct {
	ID          string  `db:"id" json:"id"`
	EquipmentID string  `db:"equipmentId" json:"equipmentId"`
	Code        string  `db:"code" json:"code"`
	Name        string  `db:"name" json:"name"`
	ProjectID   string  `db:"projectId" json:"projectId"`
	Project     string  `db:"projectName" json:"projectName"`
	UseDate     string  `db:"useDate" json:"useDate"`
	Hours       float64 `db:"hours" json:"hours"`
	Rate        float64 `db:"rate" json:"rate"`
	Amount      float64 `db:"amount" json:"amount"`
	Note        *string `db:"note" json:"note"`
	CreatedBy   string  `db:"createdByName" json:"createdByName"`
}

type PmEquipmentUseInput struct {
	EquipmentID string  `json:"equipmentId"`
	UseDate     string  `json:"useDate"`
	Hours       float64 `json:"hours"`
	Note        *string `json:"note"`
}

const pmEquipCols = `SELECT q.id, q.code, q.name, q.kind, q.ownership, q."partyId", p.name AS "partyName", q.serial,
	q."hourlyCost"::float8 AS "hourlyCost", q.note, q."retiredAt", q."retireReason",
	COALESCE((SELECT sum(u.hours) FROM "PmEquipmentUse" u WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL AND date_trunc('month', u."useDate") = date_trunc('month', $1::date)), 0)::float8 AS "hoursMonth",
	COALESCE((SELECT sum(u.amount) FROM "PmEquipmentUse" u WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL AND date_trunc('month', u."useDate") = date_trunc('month', $1::date)), 0)::float8 AS "costMonth",
	COALESCE((SELECT sum(u.hours) FROM "PmEquipmentUse" u WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL), 0)::float8 AS "hoursTotal",
	COALESCE((SELECT sum(u.amount) FROM "PmEquipmentUse" u WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL), 0)::float8 AS "costTotal",
	(SELECT to_char(u."useDate",'YYYY-MM-DD') FROM "PmEquipmentUse" u WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL ORDER BY u."useDate" DESC, u."createdAt" DESC LIMIT 1) AS "lastUse",
	(SELECT pr.code || ' · ' || pr.name FROM "PmEquipmentUse" u JOIN "PmProject" pr ON pr.id=u."projectId" WHERE u."equipmentId"=q.id AND u."voidedAt" IS NULL ORDER BY u."useDate" DESC, u."createdAt" DESC LIMIT 1) AS "lastProject"
	FROM "PmEquipment" q LEFT JOIN "PmParty" p ON p.id=q."partyId"`

// Equipment كل المعدات: الفعّالة أولاً، ويا ساعات وكلفة هذا الشهر والكلي وآخر مشروع.
func (s *PmService) Equipment() ([]PmEquipment, error) {
	out := []PmEquipment{}
	err := s.db.Select(&out, pmEquipCols+` ORDER BY q."retiredAt" IS NOT NULL, q.code`, s.Today())
	return out, err
}

func (in *PmEquipmentInput) check(s *PmService) error {
	in.Name, in.Kind = strings.TrimSpace(in.Name), strings.TrimSpace(in.Kind)
	in.Serial, in.Note = trim(in.Serial), trim(in.Note)
	if in.PartyID != nil && *in.PartyID == "" {
		in.PartyID = nil
	}
	switch {
	case runes(in.Name) < 2 || runes(in.Name) > 120:
		return PmUserErr("اسم المعدة من 2 إلى 120 حرفاً")
	case runes(in.Kind) < 2 || runes(in.Kind) > 60:
		return PmUserErr("نوع المعدة (حفارة، رافعة، مولدة…)")
	case in.Ownership != "owned" && in.Ownership != "rented":
		return PmUserErr("الملكية: مملوكة أو مؤجرة")
	case in.PartyID != nil && in.Ownership != "rented":
		return PmUserErr("المؤجر للمعدة المؤجرة فقط")
	case in.HourlyCost < 0 || in.HourlyCost > 1e9:
		return PmUserErr("كلفة الساعة صفر أو أكثر")
	}
	in.HourlyCost = math.Round(in.HourlyCost)
	if in.PartyID != nil {
		var ok bool
		if err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "PmParty" WHERE id=$1 AND "archivedAt" IS NULL)`, *in.PartyID); err != nil || !ok {
			return PmUserErr("المؤجر غير موجود بالدليل")
		}
	}
	return nil
}

// AddEquipment يسجّل معدة برمز EQ-NNN التالي. الرمز فريد بالقاعدة، والقفل الاستشاري يمنع سباق الترقيم.
func (s *PmService) AddEquipment(actor string, in PmEquipmentInput) (string, error) {
	if err := in.check(s); err != nil {
		return "", err
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmEquipment.code'))`); err != nil {
		return "", err
	}
	var id string
	if err := tx.Get(&id, `INSERT INTO "PmEquipment" (code, name, kind, ownership, "partyId", serial, "hourlyCost", note, "createdById")
		VALUES ('EQ-' || lpad(((SELECT COALESCE(MAX(substring(code from 4)::int), 0) FROM "PmEquipment" WHERE code ~ '^EQ-[0-9]+$') + 1)::text, 3, '0'),
		$1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.Name, in.Kind, in.Ownership, in.PartyID, in.Serial, int64(in.HourlyCost), in.Note, actor); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// UpdateEquipment يعدّل بيانات المعدة. كلفة الساعة الجديدة تسري على التشغيل القادم فقط
// (كل تشغيل محفوظ بكلفته وقتها).
func (s *PmService) UpdateEquipment(actor, id string, in PmEquipmentInput) error {
	if err := in.check(s); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE "PmEquipment" SET name=$2, kind=$3, ownership=$4, "partyId"=$5, serial=$6, "hourlyCost"=$7, note=$8, "updatedAt"=now()
		WHERE id=$1 AND "retiredAt" IS NULL`, id, in.Name, in.Kind, in.Ownership, in.PartyID, in.Serial, int64(in.HourlyCost), in.Note)
	if err != nil {
		return err
	}
	return mustOne(r)
}

// RetireEquipment يوقف المعدة (بيعت، أُرجعت للمؤجر، تلفت) بسبب. تاريخها يبقى.
func (s *PmService) RetireEquipment(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإيقاف")
	}
	r, err := s.db.Exec(`UPDATE "PmEquipment" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3, "updatedAt"=now() WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
	if err != nil {
		return err
	}
	return mustOne(r)
}

const pmEquipUseCols = `SELECT u.id, u."equipmentId", q.code, q.name, u."projectId", pr.code || ' · ' || pr.name AS "projectName",
	to_char(u."useDate",'YYYY-MM-DD') AS "useDate", u.hours::float8 AS hours, u.rate::float8 AS rate, u.amount::float8 AS amount, u.note, e.name AS "createdByName"
	FROM "PmEquipmentUse" u JOIN "PmEquipment" q ON q.id=u."equipmentId" JOIN "PmProject" pr ON pr.id=u."projectId" JOIN "Employee" e ON e.id=u."createdById"`

// EquipmentUses تشغيل المعدات على مشروع، أو تاريخ معدة وحدة (byEquipment).
func (s *PmService) EquipmentUses(projectID, equipmentID string) ([]PmEquipmentUse, error) {
	out := []PmEquipmentUse{}
	var err error
	if equipmentID != "" {
		err = s.db.Select(&out, pmEquipUseCols+` WHERE u."equipmentId"=$1 AND u."voidedAt" IS NULL ORDER BY u."useDate" DESC, u."createdAt" DESC LIMIT 500`, equipmentID)
	} else {
		err = s.db.Select(&out, pmEquipUseCols+` WHERE u."projectId"=$1 AND u."voidedAt" IS NULL ORDER BY u."useDate" DESC, u."createdAt" DESC LIMIT 500`, projectID)
	}
	return out, err
}

// AddEquipmentUse يسجّل تشغيل معدة على المشروع، ويكتب كلفته مصروفاً على المشروع بنفس المعاملة.
func (s *PmService) AddEquipmentUse(actor, projectID string, in PmEquipmentUseInput) (string, error) {
	d, err := pdate(&in.UseDate, "تاريخ التشغيل")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ التشغيل")
	case d.After(s.Today()):
		return "", PmUserErr("التشغيل لا يُسجَّل للمستقبل")
	case in.Hours <= 0 || in.Hours > 24:
		return "", PmUserErr("الساعات أكثر من صفر وحتى 24")
	}
	in.Hours = math.Round(in.Hours*10) / 10
	in.Note = trim(in.Note)
	var id string
	var eq struct {
		Code    string  `db:"code"`
		Name    string  `db:"name"`
		Rate    float64 `db:"hourlyCost"`
		Retired bool    `db:"retired"`
		Owner   string  `db:"ownership"`
		Party   *string `db:"partyName"`
	}
	var label string
	if err := s.db.Get(&label, `SELECT code || ' ' || name FROM "PmEquipment" WHERE id=$1`, in.EquipmentID); err != nil {
		return "", PmUserErr("المعدة غير موجودة")
	}
	detail := fmt.Sprintf("%s · %s · %g ساعة", label, in.UseDate, in.Hours)
	err = s.tx(projectID, actor, "equipment.use", detail, func(tx *sqlx.Tx) error {
		if err := tx.Get(&eq, `SELECT q.code, q.name, q."hourlyCost"::float8 AS "hourlyCost", q."retiredAt" IS NOT NULL AS retired, q.ownership, p.name AS "partyName"
			FROM "PmEquipment" q LEFT JOIN "PmParty" p ON p.id=q."partyId" WHERE q.id=$1 FOR UPDATE OF q`, in.EquipmentID); err != nil {
			return PmUserErr("المعدة غير موجودة")
		}
		if eq.Retired {
			return PmUserErr("المعدة موقوفة")
		}
		var used float64
		if err := tx.Get(&used, `SELECT COALESCE(sum(hours), 0)::float8 FROM "PmEquipmentUse" WHERE "equipmentId"=$1 AND "useDate"=$2 AND "voidedAt" IS NULL`, in.EquipmentID, d); err != nil {
			return err
		}
		if used+in.Hours > 24 {
			return PmUserErr(fmt.Sprintf("المعدة مسجّلة %g ساعة بهذا اليوم، والمجموع يتجاوز 24", used))
		}
		amount := math.Round(in.Hours * eq.Rate)
		var costID *string
		if amount > 0 {
			vendor := "مملوكة"
			if eq.Party != nil {
				vendor = *eq.Party
			} else if eq.Owner == "rented" {
				vendor = "مؤجرة"
			}
			var cid string
			if err := tx.Get(&cid, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById")
				VALUES ($1,$2,'equipment',$3,$4,$5,$6) RETURNING id`, projectID, d, fmt.Sprintf("تشغيل %s %s · %g ساعة", eq.Code, eq.Name, in.Hours), int64(amount), vendor, actor); err != nil {
				return err
			}
			costID = &cid
		}
		if _, err := tx.Exec(`UPDATE "PmEquipment" SET "updatedAt"=now() WHERE id=$1`, in.EquipmentID); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmEquipmentUse" ("equipmentId", "projectId", "useDate", hours, rate, amount, "costId", note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, in.EquipmentID, projectID, d, in.Hours, int64(eq.Rate), int64(amount), costID, in.Note, actor)
	})
	return id, err
}

// VoidEquipmentUse يلغي التشغيل بسبب، ويلغي مصروفه على المشروع معه.
func (s *PmService) VoidEquipmentUse(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var u struct {
		ProjectID string     `db:"projectId"`
		CostID    *string    `db:"costId"`
		Voided    *time.Time `db:"voidedAt"`
		Code      string     `db:"code"`
	}
	if err := s.db.Get(&u, `SELECT u."projectId", u."costId", u."voidedAt", q.code FROM "PmEquipmentUse" u JOIN "PmEquipment" q ON q.id=u."equipmentId" WHERE u.id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	if u.Voided != nil {
		return PmUserErr("التشغيل ملغى من قبل")
	}
	return s.tx(u.ProjectID, actor, "equipment.use.void", u.Code+" — "+reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmEquipmentUse" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return err
		}
		if u.CostID != nil {
			_, err = tx.Exec(`UPDATE "PmCost" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, *u.CostID, actor, "إلغاء تشغيل معدة: "+reason)
		}
		return err
	})
}
