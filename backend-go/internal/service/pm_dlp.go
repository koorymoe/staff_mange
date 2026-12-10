package service

// ═══ 🛡 مركز القيادة ← تسليم المشروع وفترة الضمان (DLP) ═══
//
// التسليم يصير مرة وحدة: تاريخ + أشهر الضمان (افتراضي 12) + ملاحظة، والمشروع
// يصير «بالتسليم». من هاللحظة أي «نقص» ينفتح بسجل الموقع ينعلّم «عيب ضمان»
// تلقائياً لحد ما تخلص الفترة. ونفس الشي للوحدة المبيوعة: من يوم استلامها.
//
// قرارات:
//   - ما ينسلّم المشروع وعليه نقص حرج مفتوح أو عدم مطابقة عالية مفتوحة.
//   - ما يتسكّر («مسلّم ومغلق») وعليه عيب ضمان أو نقص حرج مفتوح.
//   - إطلاق المحتجز ما ينقفل بالنظام — بس تنبيه لمن تخلص الفترة، والقرار للإنسان.
//   - بلا غرامات: العيب يتسجل ويتابَع ويتسكّر بشنو انعمل.

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

type PmHandoverInput struct {
	Date      string  `json:"date"`
	DlpMonths int     `json:"dlpMonths"`
	Note      *string `json:"note"`
}

// HandoverProject يسلّم المشروع للزبون ويبدي فترة الضمان.
func (s *PmService) HandoverProject(actor, id string, in PmHandoverInput) error {
	in.Note = trim(in.Note)
	d, err := pdate(&in.Date, "تاريخ التسليم")
	if err != nil {
		return err
	}
	switch {
	case d == nil:
		return PmUserErr("اكتب تاريخ التسليم")
	case d.After(s.Today()):
		return PmUserErr("التسليم ما يصير بتاريخ جاي — سجّله يوم يصير")
	case in.DlpMonths < 0 || in.DlpMonths > 60:
		return PmUserErr("فترة الضمان من 0 لحد 60 شهر")
	}
	return s.tx(id, actor, "project.handover", fmt.Sprintf("%s · ضمان %d شهر", in.Date, in.DlpMonths), func(tx *sqlx.Tx) error {
		var p struct {
			Status   string     `db:"status"`
			Start    *time.Time `db:"startDate"`
			Handover *time.Time `db:"handoverDate"`
		}
		if err := tx.Get(&p, `SELECT status, "startDate", "handoverDate" FROM "PmProject" WHERE id=$1`, id); err != nil {
			return ErrPmNotFound
		}
		switch {
		case p.Handover != nil:
			return PmUserErr("المشروع متسلّم من قبل بـ" + p.Handover.Format("2006-01-02"))
		case !oneOf(p.Status, "contracted", "active", "on_hold", "closing"):
			return PmUserErr("التسليم بس لمشروع متعاقد أو قيد التنفيذ")
		case p.Start == nil || d.Before(*p.Start):
			return PmUserErr("تاريخ التسليم لازم بعد بداية المشروع")
		}
		var c struct {
			Punch int `db:"punch"`
			Ncr   int `db:"ncr"`
		}
		if err := tx.Get(&c, `SELECT
			COUNT(*) FILTER (WHERE kind='punch' AND severity='critical') AS punch,
			COUNT(*) FILTER (WHERE kind='ncr' AND severity IN ('high','critical')) AS ncr
			FROM "PmSiteItem" si WHERE "projectId"=$1 AND `+pmSiteOpen, id); err != nil {
			return err
		}
		if c.Punch > 0 {
			return PmUserErr(fmt.Sprintf("ما ينسلّم: %d نقص حرج مفتوح بسجل الموقع", c.Punch))
		}
		if c.Ncr > 0 {
			return PmUserErr(fmt.Sprintf("ما ينسلّم: %d عدم مطابقة عالية مفتوحة", c.Ncr))
		}
		_, err := tx.Exec(`UPDATE "PmProject" SET "handoverDate"=$2, "dlpMonths"=$3, "handoverNote"=$4, "handoverById"=$5, status='closing', "updatedAt"=now() WHERE id=$1`,
			id, d, in.DlpMonths, in.Note, actor)
		return err
	})
}

// inDlp النقص الجديد عيب ضمان؟ إذا المشروع متسلّم وبعده بالفترة، أو الوحدة
// مستلمة وبعدها بفترتها (نفس أشهر ضمان المشروع).
func inDlp(tx *sqlx.Tx, pid string, unitID *string, today time.Time) (bool, error) {
	var ok bool
	err := tx.Get(&ok, `SELECT
		(p."handoverDate" IS NOT NULL AND $3::date <= p."handoverDate" + make_interval(months => p."dlpMonths"))
		OR EXISTS (SELECT 1 FROM "PmSale" sa WHERE sa."unitId" = $2 AND sa.status = 'active' AND sa."deliveredOn" IS NOT NULL
			AND $3::date <= sa."deliveredOn" + make_interval(months => p."dlpMonths"))
		FROM "PmProject" p WHERE p.id = $1`, pid, unitID, today)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrPmNotFound
	}
	return ok, err
}

// canCloseProject «مسلّم ومغلق» بس إذا ماكو عيب ضمان ولا نقص حرج مفتوح.
func canCloseProject(tx *sqlx.Tx, id string) error {
	var n int
	if err := tx.Get(&n, `SELECT COUNT(*) FROM "PmSiteItem" si WHERE "projectId"=$1 AND kind='punch' AND (dlp OR severity='critical') AND `+pmSiteOpen, id); err != nil {
		return err
	}
	if n > 0 {
		return PmUserErr(fmt.Sprintf("ما يتسكّر: %d عيب ضمان أو نقص حرج بعده مفتوح", n))
	}
	return nil
}

// dlpAlerts تنبيهات فترة الضمان للوحة المشروع والمحفظة.
func dlpAlerts(q sqlx.Queryer, p PmProject, today time.Time) ([]pm.Alert, error) {
	out := []pm.Alert{}
	var open int
	if err := sqlx.Get(q, &open, `SELECT COUNT(*) FROM "PmSiteItem" si WHERE "projectId"=$1 AND dlp AND `+pmSiteOpen, p.ID); err != nil {
		return nil, err
	}
	if p.DlpEnd == nil {
		if open > 0 { // عيوب على وحدات مستلمة بمشروع بعده ما تسلّم كله
			out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d عيب ضمان مفتوح على وحدات مستلمة", open)})
		}
		return out, nil
	}
	end, err := time.Parse("2006-01-02", *p.DlpEnd)
	if err != nil {
		return nil, err
	}
	left := int(end.Sub(today).Hours() / 24)
	switch {
	case left >= 0 && left <= 30 && open > 0:
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("فترة الضمان تخلص بعد %d يوم و%d عيب بعده مفتوح", left, open)})
	case open > 0:
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d عيب ضمان مفتوح", open)})
	}
	if left >= 0 {
		return out, nil
	}
	// الفترة خلصت: المحتجز ينتظر قرار إطلاق، والمشروع ينتظر تسكير.
	var held float64
	if err := sqlx.Get(q, &held, `SELECT COALESCE(SUM(GREATEST(COALESCE((SELECT SUM(retention) FROM "PmCertificate" c
		WHERE c."subcontractId" = s.id AND c.status <> 'draft' AND c."voidedAt" IS NULL), 0) - s."retentionReleased", 0)), 0)::float8
		FROM "PmSubcontract" s WHERE s."projectId" = $1`, p.ID); err != nil {
		return nil, err
	}
	if held > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("فترة الضمان خلصت — محتجز مقاولين الباطن %s د.ع ينتظر قرار الإطلاق", pmMoneyText(held))})
	}
	if p.RetentionPct > 0 {
		var asked bool
		if err := sqlx.Get(q, &asked, `SELECT EXISTS (SELECT 1 FROM "PmBilling" WHERE "projectId"=$1 AND kind='retention' AND "voidedAt" IS NULL)`, p.ID); err != nil {
			return nil, err
		}
		if !asked {
			out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("فترة الضمان خلصت — اطلب من الزبون إطلاق محتجزنا (%g%%)", p.RetentionPct)})
		}
	}
	if p.Status != "closed" && open == 0 {
		out = append(out, pm.Alert{Level: "warn", Text: "فترة الضمان خلصت وماكو عيوب مفتوحة — يكدر يتسكّر المشروع"})
	}
	return out, nil
}

// pmMoneyText رقم بفواصل (1,250,000).
func pmMoneyText(v float64) string {
	n := int64(v)
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
