package service

// ═══ 🏗️ مركز القيادة ← العقود والمستخلصات والضمانات (12-10، المرحلة ج من خطة المركز) ═══
//
// - دليل المقاولين الثانويين والموردين (PmParty) — واحد للشركة.
// - عقود الباطن (PmSubcontract) على المشروع: قيمة، مقدمة، محتجز.
// - المستخلصات (PmCertificate): للزبون أو للباطن. الحساب بـpm.Ipc والأرقام تنحفظ وقت الإعداد.
//   مستخلص الزبون لمن ينعتمد يصير «دفعة زبون مفوترة» (PmBilling) — مصدر واحد للفلوس.
//   مستخلص الباطن لمن ينصرف يصير «كلفة فعلية» (PmCost فئة subcontract) — فالربح يبين صح.
// - الضمانات (PmBond): خطابات الضمان المعطاة والمستلمة، وتنبيه قبل الانتهاء.
//
// ماكو غرامات (قاعدة ع) — الخصومات اليدوية بالمستخلص هي مواد أو شغل مجهز من عدنا، بسبب مكتوب.

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

// ═══ الأنواع ═══

type PmParty struct {
	ID          string   `db:"id" json:"id"`
	Name        string   `db:"name" json:"name"`
	Trade       string   `db:"trade" json:"trade"`
	Phone       *string  `db:"phone" json:"phone"`
	Note        *string  `db:"note" json:"note"`
	Contracts   int      `db:"contracts" json:"contracts"`
	TotalValue  float64  `db:"totalValue" json:"totalValue"`
	TotalPaid   float64  `db:"totalPaid" json:"totalPaid"`
	ActiveCount int      `db:"activeCount" json:"activeCount"`
	RatingAvg   *float64 `db:"ratingAvg" json:"ratingAvg"` // متوسط تقييماته (الموجة الثانية ٢٢)
	RatingCount int      `db:"ratingCount" json:"ratingCount"`
}

type PmSubcontract struct {
	ID                string     `db:"id" json:"id"`
	Code              string     `db:"code" json:"code"`
	PartyID           string     `db:"partyId" json:"partyId"`
	PartyName         string     `db:"partyName" json:"partyName"`
	PartyTrade        string     `db:"partyTrade" json:"partyTrade"`
	Title             string     `db:"title" json:"title"`
	Scope             *string    `db:"scope" json:"scope"`
	Value             float64    `db:"value" json:"value"`
	RetentionPct      float64    `db:"retentionPct" json:"retentionPct"`
	AdvanceAmount     float64    `db:"advanceAmount" json:"advanceAmount"`
	StartDate         *string    `db:"startDate" json:"startDate"`
	EndDate           *string    `db:"endDate" json:"endDate"`
	Status            string     `db:"status" json:"status"`
	Certified         float64    `db:"certified" json:"certified"`
	NetApproved       float64    `db:"netApproved" json:"netApproved"`
	Paid              float64    `db:"paid" json:"paid"`
	RetentionHeld     float64    `db:"retentionHeld" json:"retentionHeld"`
	RetentionReleased float64    `db:"retentionReleased" json:"retentionReleased"`
	ReleasedAt        *time.Time `db:"retentionReleasedAt" json:"retentionReleasedAt"`
}

type PmCertificate struct {
	ID              string     `db:"id" json:"id"`
	SubcontractID   *string    `db:"subcontractId" json:"subcontractId"`
	SubCode         *string    `db:"subCode" json:"subCode"`
	PartyName       *string    `db:"partyName" json:"partyName"`
	Seq             int        `db:"seq" json:"seq"`
	PeriodEnd       string     `db:"periodEnd" json:"periodEnd"`
	GrossToDate     float64    `db:"grossToDate" json:"grossToDate"`
	PrevGross       float64    `db:"prevGross" json:"prevGross"`
	ThisGross       float64    `db:"thisGross" json:"thisGross"`
	Retention       float64    `db:"retention" json:"retention"`
	AdvanceRecovery float64    `db:"advanceRecovery" json:"advanceRecovery"`
	Deductions      float64    `db:"deductions" json:"deductions"`
	Net             float64    `db:"net" json:"net"`
	Status          string     `db:"status" json:"status"`
	Note            *string    `db:"note" json:"note"`
	ApprovedBy      *string    `db:"approvedByName" json:"approvedByName"`
	ApprovedAt      *time.Time `db:"approvedAt" json:"approvedAt"`
	BillingID       *string    `db:"billingId" json:"billingId"`
	BillingPaid     *float64   `db:"billingPaid" json:"billingPaid"`
	PaidAmount      float64    `db:"paidAmount" json:"paidAmount"`
	PaidAt          *time.Time `db:"paidAt" json:"paidAt"`
	CreatedBy       string     `db:"createdByName" json:"createdByName"`
	CreatedByID     string     `db:"createdById" json:"createdById"`
	VoidedAt        *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason      *string    `db:"voidReason" json:"voidReason"`
	CreatedAt       time.Time  `db:"createdAt" json:"createdAt"`
}

type PmBond struct {
	ID            string     `db:"id" json:"id"`
	SubcontractID *string    `db:"subcontractId" json:"subcontractId"`
	SubCode       *string    `db:"subCode" json:"subCode"`
	Direction     string     `db:"direction" json:"direction"`
	Kind          string     `db:"kind" json:"kind"`
	Issuer        string     `db:"issuer" json:"issuer"`
	Number        *string    `db:"number" json:"number"`
	Amount        float64    `db:"amount" json:"amount"`
	IssuedOn      *string    `db:"issuedOn" json:"issuedOn"`
	ExpiresOn     string     `db:"expiresOn" json:"expiresOn"`
	Status        string     `db:"status" json:"status"`
	ReleasedAt    *time.Time `db:"releasedAt" json:"releasedAt"`
	ReleaseNote   *string    `db:"releaseNote" json:"releaseNote"`
	Note          *string    `db:"note" json:"note"`
	DaysLeft      int        `db:"daysLeft" json:"daysLeft"`
}

const pmSubCols = `SELECT s.id, s.code, s."partyId", p.name AS "partyName", p.trade AS "partyTrade", s.title, s.scope, s.value::float8 AS value,
	s."retentionPct"::float8 AS "retentionPct", s."advanceAmount"::float8 AS "advanceAmount",
	to_char(s."startDate", 'YYYY-MM-DD') AS "startDate", to_char(s."endDate", 'YYYY-MM-DD') AS "endDate", s.status,
	COALESCE(c.gross, 0)::float8 AS certified, COALESCE(c.net, 0)::float8 AS "netApproved", COALESCE(c.paid, 0)::float8 AS paid,
	(COALESCE(c.ret, 0) - s."retentionReleased")::float8 AS "retentionHeld", s."retentionReleased"::float8 AS "retentionReleased", s."retentionReleasedAt"
	FROM "PmSubcontract" s JOIN "PmParty" p ON p.id = s."partyId"
	LEFT JOIN LATERAL (SELECT MAX("grossToDate") AS gross, SUM(net) FILTER (WHERE status <> 'draft') AS net, SUM("paidAmount") AS paid,
		SUM(retention) FILTER (WHERE status <> 'draft') AS ret
		FROM "PmCertificate" WHERE "subcontractId" = s.id AND "voidedAt" IS NULL) c ON true`

const pmCertCols = `SELECT c.id, c."subcontractId", s.code AS "subCode", p.name AS "partyName", c.seq, to_char(c."periodEnd", 'YYYY-MM-DD') AS "periodEnd",
	c."grossToDate"::float8 AS "grossToDate", c."prevGross"::float8 AS "prevGross", c."thisGross"::float8 AS "thisGross", c.retention::float8 AS retention,
	c."advanceRecovery"::float8 AS "advanceRecovery", c.deductions::float8 AS deductions, c.net::float8 AS net, c.status, c.note,
	a.name AS "approvedByName", c."approvedAt", c."billingId", b."paidAmount"::float8 AS "billingPaid", c."paidAmount"::float8 AS "paidAmount", c."paidAt",
	e.name AS "createdByName", c."createdById", c."voidedAt", c."voidReason", c."createdAt"
	FROM "PmCertificate" c
	LEFT JOIN "PmSubcontract" s ON s.id = c."subcontractId" LEFT JOIN "PmParty" p ON p.id = s."partyId"
	LEFT JOIN "Employee" a ON a.id = c."approvedById" LEFT JOIN "PmBilling" b ON b.id = c."billingId"
	JOIN "Employee" e ON e.id = c."createdById"`

const pmBondCols = `SELECT d.id, d."subcontractId", s.code AS "subCode", d.direction, d.kind, d.issuer, d.number, d.amount::float8 AS amount,
	to_char(d."issuedOn", 'YYYY-MM-DD') AS "issuedOn", to_char(d."expiresOn", 'YYYY-MM-DD') AS "expiresOn", d.status, d."releasedAt", d."releaseNote", d.note,
	(d."expiresOn" - $2::date) AS "daysLeft"
	FROM "PmBond" d LEFT JOIN "PmSubcontract" s ON s.id = d."subcontractId"`

// contractDetail يعبّي عقود الباطن والمستخلصات والضمانات بتفاصيل المشروع.
func (s *PmService) contractDetail(d *PmDetail, today time.Time) error {
	d.Subcontracts, d.Certificates, d.Bonds = []PmSubcontract{}, []PmCertificate{}, []PmBond{}
	pid := d.Project.ID
	if err := s.db.Select(&d.Subcontracts, pmSubCols+` WHERE s."projectId" = $1 AND s."archivedAt" IS NULL ORDER BY s.code`, pid); err != nil {
		return err
	}
	if err := s.db.Select(&d.Certificates, pmCertCols+` WHERE c."projectId" = $1 ORDER BY s.code NULLS FIRST, c.seq DESC`, pid); err != nil {
		return err
	}
	return s.db.Select(&d.Bonds, pmBondCols+` WHERE d."projectId" = $1 ORDER BY (d.status = 'active') DESC, d."expiresOn"`, pid, today)
}

// contractAlerts إنذارات العقود: ضمان قرّب ينتهي أو انتهى وهو بعده فعّال، ومستخلص ينتظر اعتماد.
func contractAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	out := []pm.Alert{}
	var bonds []struct {
		Kind     string `db:"kind"`
		Issuer   string `db:"issuer"`
		DaysLeft int    `db:"daysLeft"`
	}
	if err := sqlx.Select(q, &bonds, `SELECT kind, issuer, ("expiresOn" - $2::date) AS "daysLeft" FROM "PmBond"
		WHERE "projectId" = $1 AND status = 'active' AND "expiresOn" <= $2::date + 30 ORDER BY "expiresOn"`, pid, today); err != nil {
		return nil, err
	}
	for _, b := range bonds {
		k := pmBondKindAr[b.Kind]
		if b.DaysLeft < 0 {
			out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("ضمان %s (%s) منتهي من %d يوم وبعده مسجّل فعّال", k, b.Issuer, -b.DaysLeft)})
		} else {
			out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("ضمان %s (%s) ينتهي بعد %d يوم — مدّده أو استرجعه", k, b.Issuer, b.DaysLeft)})
		}
	}
	var drafts int
	if err := sqlx.Get(q, &drafts, `SELECT COUNT(*) FROM "PmCertificate" WHERE "projectId" = $1 AND status = 'draft' AND "voidedAt" IS NULL`, pid); err != nil {
		return nil, err
	}
	if drafts > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d مستخلص ينتظر اعتماد", drafts)})
	}
	var unpaid float64
	if err := sqlx.Get(q, &unpaid, `SELECT COALESCE(SUM(net - "paidAmount"), 0)::float8 FROM "PmCertificate"
		WHERE "projectId" = $1 AND "subcontractId" IS NOT NULL AND status = 'approved' AND "voidedAt" IS NULL`, pid); err != nil {
		return nil, err
	}
	if unpaid > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("مستحق لمقاولي الباطن %s د.ع غير مصروف", pmMoney(unpaid))})
	}
	return out, nil
}

var pmBondKindAr = map[string]string{"bid": "دخول مناقصة", "performance": "حسن تنفيذ", "advance": "دفعة مقدمة", "retention": "محتجز", "other": "آخر"}

func pmMoney(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// ═══ المقاولين والموردين ═══

var pmTrades = []string{"general", "civil", "electrical", "solar", "mechanical", "plumbing", "finishing", "steel", "supplier", "other"}

type PmPartyInput struct {
	Name  string  `json:"name"`
	Trade string  `json:"trade"`
	Phone *string `json:"phone"`
	Note  *string `json:"note"`
}

func (in *PmPartyInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone, in.Note = trim(in.Phone), trim(in.Note)
	switch {
	case runes(in.Name) < 2 || runes(in.Name) > 200:
		return PmUserErr("اسم المقاول أو المورد")
	case !oneOf(in.Trade, pmTrades...):
		return PmUserErr("اختار الاختصاص")
	}
	return nil
}

func (s *PmService) Parties() ([]PmParty, error) {
	out := []PmParty{}
	err := s.db.Select(&out, `SELECT p.id, p.name, p.trade, p.phone, p.note,
		COUNT(sc.id)::int AS contracts, COALESCE(SUM(sc.value), 0)::float8 AS "totalValue",
		COUNT(sc.id) FILTER (WHERE sc.status = 'active')::int AS "activeCount",
		COALESCE((SELECT SUM(c."paidAmount") FROM "PmCertificate" c JOIN "PmSubcontract" x ON x.id = c."subcontractId"
			WHERE x."partyId" = p.id AND c."voidedAt" IS NULL), 0)::float8 AS "totalPaid",
		(SELECT round(avg(`+pmRatingOverall+`), 2)::float8 FROM "PmPartyRating" r WHERE r."partyId" = p.id AND r."voidedAt" IS NULL) AS "ratingAvg",
		(SELECT count(*) FROM "PmPartyRating" r WHERE r."partyId" = p.id AND r."voidedAt" IS NULL)::int AS "ratingCount"
		FROM "PmParty" p LEFT JOIN "PmSubcontract" sc ON sc."partyId" = p.id AND sc."archivedAt" IS NULL
		WHERE p."archivedAt" IS NULL GROUP BY p.id ORDER BY p.name`)
	return out, err
}

func (s *PmService) AddParty(actor string, in PmPartyInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "PmParty" (name, trade, phone, note, "createdById") VALUES ($1,$2,$3,$4,$5) RETURNING id`, in.Name, in.Trade, in.Phone, in.Note, actor)
	return id, dupErr(err, "الاسم موجود بالدليل من قبل")
}

func (s *PmService) UpdateParty(id string, in PmPartyInput) error {
	if err := in.check(); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE "PmParty" SET name=$2, trade=$3, phone=$4, note=$5, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`, id, in.Name, in.Trade, in.Phone, in.Note)
	if err != nil {
		return dupErr(err, "الاسم موجود بالدليل من قبل")
	}
	return mustOne(r)
}

func (s *PmService) ArchiveParty(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب")
	}
	var active int
	if err := s.db.Get(&active, `SELECT COUNT(*) FROM "PmSubcontract" WHERE "partyId"=$1 AND status='active' AND "archivedAt" IS NULL`, id); err != nil {
		return err
	}
	if active > 0 {
		return PmUserErr("لديه عقد باطن ساري — أغلقه أولاً")
	}
	r, err := s.db.Exec(`UPDATE "PmParty" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1 AND "archivedAt" IS NULL`, id, actor, reason)
	if err != nil {
		return err
	}
	return mustOne(r)
}

// ═══ عقود الباطن ═══

type PmSubcontractInput struct {
	PartyID       string  `json:"partyId"`
	Title         string  `json:"title"`
	Scope         *string `json:"scope"`
	Value         float64 `json:"value"`
	RetentionPct  float64 `json:"retentionPct"`
	AdvanceAmount float64 `json:"advanceAmount"`
	StartDate     *string `json:"startDate"`
	EndDate       *string `json:"endDate"`
	Status        string  `json:"status"`
}

func (in *PmSubcontractInput) check() (*time.Time, *time.Time, error) {
	in.Title, in.Scope = strings.TrimSpace(in.Title), trim(in.Scope)
	if in.Status == "" {
		in.Status = "active"
	}
	in.Value, in.AdvanceAmount = float64(int64(in.Value)), float64(int64(in.AdvanceAmount))
	switch {
	case strings.TrimSpace(in.PartyID) == "":
		return nil, nil, PmUserErr("اختار المقاول")
	case runes(in.Title) < 2 || runes(in.Title) > 200:
		return nil, nil, PmUserErr("عنوان العقد (مثلاً: أعمال الهيكل الحديدي)")
	case in.Value < 1 || in.Value > 1e13:
		return nil, nil, PmUserErr("قيمة العقد أكبر من صفر")
	case in.RetentionPct < 0 || in.RetentionPct > 30:
		return nil, nil, PmUserErr("نسبة المحتجز من 0 إلى 30")
	case in.AdvanceAmount < 0 || in.AdvanceAmount > in.Value:
		return nil, nil, PmUserErr("المقدمة ما تزيد على قيمة العقد")
	case !oneOf(in.Status, "active", "completed", "terminated"):
		return nil, nil, PmUserErr("حالة العقد")
	}
	sd, err := pdate(in.StartDate, "البداية")
	if err != nil {
		return nil, nil, err
	}
	ed, err := pdate(in.EndDate, "النهاية")
	if err != nil {
		return nil, nil, err
	}
	if sd != nil && ed != nil && ed.Before(*sd) {
		return nil, nil, PmUserErr("النهاية لازم بعد البداية")
	}
	return sd, ed, nil
}

func (s *PmService) AddSubcontract(actor, projectID string, in PmSubcontractInput) (string, error) {
	sd, ed, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "subcontract.add", fmt.Sprintf("%s · %s", in.Title, pmMoney(in.Value)), func(tx *sqlx.Tx) error {
		var ok bool
		if err := tx.Get(&ok, `SELECT true FROM "PmParty" WHERE id=$1 AND "archivedAt" IS NULL`, in.PartyID); err != nil {
			return PmUserErr("المقاول غير موجود في الدليل")
		}
		var n int
		if err := tx.Get(&n, `SELECT COUNT(*) + 1 FROM "PmSubcontract" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmSubcontract" ("projectId", "partyId", code, title, scope, value, "retentionPct", "advanceAmount", "startDate", "endDate", status, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
			projectID, in.PartyID, fmt.Sprintf("SC-%02d", n), in.Title, in.Scope, in.Value, in.RetentionPct, in.AdvanceAmount, sd, ed, in.Status, actor)
	})
	return id, err
}

// UpdateSubcontract التعديل. القيمة ما تنزل تحت المنجز المصدّق، والمحتجز والمقدمة ينقفلن بعد أول مستخلص.
func (s *PmService) UpdateSubcontract(actor, id string, in PmSubcontractInput) error {
	sd, ed, err := in.check()
	if err != nil {
		return err
	}
	pid, err := s.projectOf("PmSubcontract", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "subcontract.update", in.Title+" · "+in.Status, func(tx *sqlx.Tx) error {
		var cur struct {
			PartyID   string  `db:"partyId"`
			Ret       float64 `db:"retentionPct"`
			Adv       float64 `db:"advanceAmount"`
			Certified float64 `db:"certified"`
			Certs     int     `db:"certs"`
		}
		if err := tx.Get(&cur, `SELECT s."partyId", s."retentionPct"::float8 AS "retentionPct", s."advanceAmount"::float8 AS "advanceAmount",
			COALESCE((SELECT MAX("grossToDate") FROM "PmCertificate" WHERE "subcontractId"=s.id AND "voidedAt" IS NULL), 0)::float8 AS certified,
			(SELECT COUNT(*) FROM "PmCertificate" WHERE "subcontractId"=s.id AND "voidedAt" IS NULL)::int AS certs
			FROM "PmSubcontract" s WHERE s.id=$1 AND s."archivedAt" IS NULL FOR UPDATE OF s`, id); err != nil {
			return ErrPmNotFound
		}
		if cur.Certs > 0 && (cur.PartyID != in.PartyID || cur.Ret != in.RetentionPct || cur.Adv != in.AdvanceAmount) {
			return PmUserErr("العقد عليه مستخلصات — المقاول والمحتجز والمقدمة ما يتغيرون")
		}
		if in.Value < cur.Certified {
			return PmUserErr(fmt.Sprintf("القيمة ما تنزل تحت المنجز المصدّق (%s)", pmMoney(cur.Certified)))
		}
		_, err := tx.Exec(`UPDATE "PmSubcontract" SET "partyId"=$2, title=$3, scope=$4, value=$5, "retentionPct"=$6, "advanceAmount"=$7, "startDate"=$8, "endDate"=$9, status=$10, "updatedAt"=now() WHERE id=$1`,
			id, in.PartyID, in.Title, in.Scope, in.Value, in.RetentionPct, in.AdvanceAmount, sd, ed, in.Status)
		return fkErr(err)
	})
}

func (s *PmService) ArchiveSubcontract(actor, id, reason string) error {
	var certs int
	if err := s.db.Get(&certs, `SELECT COUNT(*) FROM "PmCertificate" WHERE "subcontractId"=$1 AND "voidedAt" IS NULL`, id); err != nil {
		return err
	}
	if certs > 0 {
		return PmUserErr("العقد عليه مستخلصات — أغلقه (منتهي/مفسوخ) بدل الإزالة")
	}
	return s.archiveRow(actor, "PmSubcontract", "subcontract.archive", id, reason)
}

// ReleaseRetention إطلاق المحتجز لمقاول الباطن بعد ما يخلص: ينصرف ككلفة فعلية.
func (s *PmService) ReleaseRetention(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("اكتب ملاحظة (مثلاً: انتهت فترة الضمان بلا عيوب)")
	}
	pid, err := s.projectOf("PmSubcontract", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "subcontract.release", note, func(tx *sqlx.Tx) error {
		var sc struct {
			Code     string  `db:"code"`
			Status   string  `db:"status"`
			Party    string  `db:"party"`
			Held     float64 `db:"held"`
			Released float64 `db:"retentionReleased"`
		}
		if err := tx.Get(&sc, `SELECT s.code, s.status, p.name AS party, s."retentionReleased"::float8 AS "retentionReleased",
			(COALESCE((SELECT SUM(retention) FROM "PmCertificate" WHERE "subcontractId"=s.id AND status <> 'draft' AND "voidedAt" IS NULL), 0) - s."retentionReleased")::float8 AS held
			FROM "PmSubcontract" s JOIN "PmParty" p ON p.id = s."partyId" WHERE s.id=$1 AND s."archivedAt" IS NULL FOR UPDATE OF s`, id); err != nil {
			return ErrPmNotFound
		}
		if sc.Status != "completed" {
			return PmUserErr("لا يُطلق المحتجز إلا حين يكون العقد «منتهي»")
		}
		if sc.Held <= 0 {
			return PmUserErr("لا يوجد محتجز متبقٍّ")
		}
		if _, err := tx.Exec(`UPDATE "PmSubcontract" SET "retentionReleased"="retentionReleased"+$2, "retentionReleasedAt"=now(), "retentionReleasedById"=$3, "updatedAt"=now() WHERE id=$1`,
			id, sc.Held, actor); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById") VALUES ($1, $2, 'subcontract', $3, $4, $5, $6)`,
			pid, s.Today(), fmt.Sprintf("إطلاق محتجز %s — %s", sc.Code, note), sc.Held, sc.Party, actor)
		return err
	})
}

// ═══ المستخلصات ═══

type PmCertInput struct {
	SubcontractID *string `json:"subcontractId"`
	PeriodEnd     string  `json:"periodEnd"`
	GrossToDate   float64 `json:"grossToDate"`
	Deductions    float64 `json:"deductions"`
	Note          *string `json:"note"`
}

// PmCertPreview اللي يحتاجه الفورم: الأرقام السابقة والمقترح، والحساب لو انطى رقم.
type PmCertPreview struct {
	Seq           int        `json:"seq"`
	PrevGross     float64    `json:"prevGross"`
	Suggested     float64    `json:"suggested"`
	SuggestedFrom string     `json:"suggestedFrom"`
	Cap           float64    `json:"cap"`
	RetentionPct  float64    `json:"retentionPct"`
	AdvanceLeft   float64    `json:"advanceLeft"`
	Calc          *pm.IpcOut `json:"calc"`
	OpenDraft     bool       `json:"openDraft"`
}

// certBase أساس المستخلص الجاي لعقد (أو للزبون إذا sub فاضي).
func (s *PmService) certBase(q sqlx.Queryer, projectID string, sub *string) (pm.IpcInput, PmCertPreview, error) {
	var in pm.IpcInput
	var pv PmCertPreview
	subKey := ""
	if sub != nil {
		subKey = *sub
	}
	var agg struct {
		Seq    int     `db:"seq"`
		Prev   float64 `db:"prev"`
		AdvRec float64 `db:"advrec"`
		Drafts int     `db:"drafts"`
	}
	if err := sqlx.Get(q, &agg, `SELECT COALESCE(MAX(seq), 0) + 1 AS seq,
		COALESCE(MAX("grossToDate") FILTER (WHERE "voidedAt" IS NULL), 0)::float8 AS prev,
		COALESCE(SUM("advanceRecovery") FILTER (WHERE "voidedAt" IS NULL), 0)::float8 AS advrec,
		COUNT(*) FILTER (WHERE status = 'draft' AND "voidedAt" IS NULL)::int AS drafts
		FROM "PmCertificate" WHERE "projectId" = $1 AND COALESCE("subcontractId", '') = $2`, projectID, subKey); err != nil {
		return in, pv, err
	}
	pv.Seq, pv.PrevGross, pv.OpenDraft = agg.Seq, agg.Prev, agg.Drafts > 0
	in.PrevGross, in.AdvanceRecovered = agg.Prev, agg.AdvRec
	if sub == nil {
		var p struct {
			Value  float64 `db:"contractValue"`
			Adv    float64 `db:"advancePct"`
			Ret    float64 `db:"retentionPct"`
			Chg    float64 `db:"chg"`
			BoqSel float64 `db:"boqDone"`
		}
		if err := sqlx.Get(q, &p, `SELECT p."contractValue"::float8 AS "contractValue", p."advancePct"::float8 AS "advancePct", p."retentionPct"::float8 AS "retentionPct",
			COALESCE((SELECT SUM(amount) FROM "PmChange" WHERE "projectId"=p.id AND status='approved'), 0)::float8 AS chg,
			COALESCE((SELECT SUM(LEAST("doneQty", qty) * "unitPrice") FROM "PmBoqItem" WHERE "projectId"=p.id AND "archivedAt" IS NULL), 0)::float8 AS "boqDone"
			FROM "PmProject" p WHERE p.id=$1 AND p."archivedAt" IS NULL`, projectID); err != nil {
			return in, pv, ErrPmNotFound
		}
		in.ContractValue, in.RetentionPct = p.Value, p.Ret
		in.AdvanceAmount = float64(int64(p.Value * p.Adv / 100))
		pv.Cap = p.Value + p.Chg
		if p.BoqSel > 0 {
			pv.Suggested, pv.SuggestedFrom = float64(int64(p.BoqSel)), "المنجز من جدول الكميات × سعر البيع"
		}
	} else {
		var sc struct {
			Value float64 `db:"value"`
			Ret   float64 `db:"retentionPct"`
			Adv   float64 `db:"advanceAmount"`
		}
		if err := sqlx.Get(q, &sc, `SELECT value::float8 AS value, "retentionPct"::float8 AS "retentionPct", "advanceAmount"::float8 AS "advanceAmount"
			FROM "PmSubcontract" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *sub, projectID); err != nil {
			return in, pv, PmUserErr("عقد الباطن غير موجود في هذا المشروع")
		}
		in.ContractValue, in.RetentionPct, in.AdvanceAmount = sc.Value, sc.Ret, sc.Adv
		pv.Cap = sc.Value
	}
	pv.RetentionPct = in.RetentionPct
	pv.AdvanceLeft = in.AdvanceAmount - in.AdvanceRecovered
	return in, pv, nil
}

// PreviewCertificate الحساب بلا حفظ — الفورم يبين الصافي وهو يكتب.
func (s *PmService) PreviewCertificate(projectID string, in PmCertInput) (*PmCertPreview, error) {
	in.SubcontractID = trim(in.SubcontractID)
	base, pv, err := s.certBase(s.db, projectID, in.SubcontractID)
	if err != nil {
		return nil, err
	}
	if in.GrossToDate > 0 {
		base.GrossToDate, base.Deductions = in.GrossToDate, in.Deductions
		o, _ := pm.Ipc(base)
		pv.Calc = &o
	}
	return &pv, nil
}

func (s *PmService) AddCertificate(actor, projectID string, in PmCertInput) (string, error) {
	in.SubcontractID, in.Note = trim(in.SubcontractID), trim(in.Note)
	pe, err := pdate(&in.PeriodEnd, "نهاية الفترة")
	if err != nil {
		return "", err
	}
	if pe == nil {
		return "", PmUserErr("حدد نهاية فترة المستخلص")
	}
	if in.Deductions > 0 && in.Note == nil {
		return "", PmUserErr("الخصم يحتاج إلى سبب في الملاحظة (مواد أو عمل مجهّز من عندنا) — لا غرامات")
	}
	var id string
	err = s.tx(projectID, actor, "certificate.add", fmt.Sprintf("تراكمي %s", pmMoney(in.GrossToDate)), func(tx *sqlx.Tx) error {
		base, pv, err := s.certBase(tx, projectID, in.SubcontractID)
		if err != nil {
			return err
		}
		if pv.OpenDraft {
			return PmUserErr("يوجد مستخلص مسودة للعقد نفسه — اعتمده أو ألغه أولاً")
		}
		if pv.Cap > 0 && in.GrossToDate > pv.Cap {
			return PmUserErr(fmt.Sprintf("المنجز التراكمي أكثر من قيمة العقد (%s) — سوّ أمر تغييري أو عدّل العقد", pmMoney(pv.Cap)))
		}
		base.GrossToDate, base.Deductions = float64(int64(in.GrossToDate)), float64(int64(in.Deductions))
		o, ok := pm.Ipc(base)
		if !ok {
			if o.ThisGross < 0 {
				return PmUserErr(fmt.Sprintf("المنجز التراكمي لازم ما يقل عن السابق (%s)", pmMoney(base.PrevGross)))
			}
			return PmUserErr("الصافي يطلع سالب — راجع الخصومات")
		}
		if o.ThisGross == 0 {
			return PmUserErr("لا يوجد منجز جديد في هذه الفترة")
		}
		return tx.Get(&id, `INSERT INTO "PmCertificate" ("projectId", "subcontractId", seq, "periodEnd", "grossToDate", "prevGross", "thisGross", retention, "advanceRecovery", deductions, net, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
			projectID, in.SubcontractID, pv.Seq, pe, base.GrossToDate, base.PrevGross, o.ThisGross, o.Retention, o.AdvanceRecovery, o.Deductions, o.Net, in.Note, actor)
	})
	return id, err
}

func (s *PmService) certLock(tx *sqlx.Tx, id string) (*PmCertificate, error) {
	var c PmCertificate
	if err := tx.Get(&c, pmCertCols+` WHERE c.id=$1 FOR UPDATE OF c`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPmNotFound
		}
		return nil, err
	}
	if c.VoidedAt != nil {
		return nil, PmUserErr("المستخلص ملغى")
	}
	return &c, nil
}

func certLabel(c *PmCertificate) string {
	if c.SubCode != nil {
		return fmt.Sprintf("مستخلص %s رقم %d", *c.SubCode, c.Seq)
	}
	return fmt.Sprintf("مستخلص رقم %d", c.Seq)
}

// ApproveCertificate الاعتماد. اللي أعدّه ما يعتمده بنفسه إلا المالك.
// مستخلص الزبون يصير دفعة زبون مفوترة بنفس المعاملة.
func (s *PmService) ApproveCertificate(actor string, isOwner bool, id string) error {
	pid, err := s.projectOf("PmCertificate", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "certificate.approve", "", func(tx *sqlx.Tx) error {
		c, err := s.certLock(tx, id)
		if err != nil {
			return err
		}
		if c.Status != "draft" {
			return PmUserErr("المستخلص معتمد من قبل")
		}
		if c.CreatedByID == actor && !isOwner {
			return PmUserErr("من أعدّ المستخلص لا يعتمده بنفسه — دع غيره يراجع")
		}
		var billing *string
		if c.SubcontractID == nil && c.Net > 0 {
			var bid string
			if err := tx.Get(&bid, `INSERT INTO "PmBilling" ("projectId", title, kind, amount, status, "invoicedAt", note, "createdById")
				VALUES ($1, $2, 'progress', $3, 'invoiced', now(), $4, $5) RETURNING id`,
				pid, certLabel(c), c.Net, fmt.Sprintf("من المستخلص: منجز %s − محتجز %s − استرداد مقدمة %s", pmMoney(c.ThisGross), pmMoney(c.Retention), pmMoney(c.AdvanceRecovery)), actor); err != nil {
				return err
			}
			billing = &bid
		}
		_, err = tx.Exec(`UPDATE "PmCertificate" SET status='approved', "approvedAt"=now(), "approvedById"=$2, "billingId"=$3, "updatedAt"=now() WHERE id=$1`, id, actor, billing)
		return err
	})
}

// PayCertificate صرف مستخلص باطن (كامل أو جزء) — ينكتب ككلفة فعلية على المشروع.
func (s *PmService) PayCertificate(actor, id string, amount float64) error {
	pid, err := s.projectOf("PmCertificate", id)
	if err != nil {
		return err
	}
	amount = float64(int64(amount))
	return s.tx(pid, actor, "certificate.pay", pmMoney(amount), func(tx *sqlx.Tx) error {
		c, err := s.certLock(tx, id)
		if err != nil {
			return err
		}
		if c.SubcontractID == nil {
			return PmUserErr("مستخلص الزبون ينستلم من «دفعات الزبون»")
		}
		if c.Status == "draft" {
			return PmUserErr("اعتمد المستخلص أول")
		}
		left := c.Net - c.PaidAmount
		if amount < 1 || amount > left {
			return PmUserErr(fmt.Sprintf("المبلغ بين 1 و%s", pmMoney(left)))
		}
		st := "approved"
		if amount == left {
			st = "paid"
		}
		if _, err := tx.Exec(`UPDATE "PmCertificate" SET "paidAmount"="paidAmount"+$2, "paidAt"=now(), status=$3, "updatedAt"=now() WHERE id=$1`, id, amount, st); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById") VALUES ($1, $2, 'subcontract', $3, $4, $5, $6)`,
			pid, s.Today(), "صرف "+certLabel(c), amount, c.PartyName, actor)
		return err
	})
}

// VoidCertificate إلغاء بسبب — بس آخر مستخلص للعقد (حتى السلسلة تبقى صحيحة) وبلا أي مبلغ مصروف أو مستلم.
func (s *PmService) VoidCertificate(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.projectOf("PmCertificate", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "certificate.void", reason, func(tx *sqlx.Tx) error {
		c, err := s.certLock(tx, id)
		if err != nil {
			return err
		}
		if c.PaidAmount > 0 || (c.BillingPaid != nil && *c.BillingPaid > 0) {
			return PmUserErr("المستخلص عليه مبلغ مصروف أو مستلم — لا يمكن إلغاؤه")
		}
		var later int
		if err := tx.Get(&later, `SELECT COUNT(*) FROM "PmCertificate" WHERE "projectId"=$1 AND COALESCE("subcontractId", '')=COALESCE($2, '') AND seq > $3 AND "voidedAt" IS NULL`,
			pid, c.SubcontractID, c.Seq); err != nil {
			return err
		}
		if later > 0 {
			return PmUserErr("يوجد مستخلص بعده — ألغِ الأحدث أولاً")
		}
		if c.BillingID != nil {
			if _, err := tx.Exec(`UPDATE "PmBilling" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3, "updatedAt"=now() WHERE id=$1 AND "voidedAt" IS NULL`,
				*c.BillingID, actor, "إلغاء "+certLabel(c)+": "+reason); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE "PmCertificate" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3, "updatedAt"=now() WHERE id=$1`, id, actor, reason)
		return err
	})
}

// ═══ الضمانات ═══

type PmBondInput struct {
	SubcontractID *string `json:"subcontractId"`
	Direction     string  `json:"direction"`
	Kind          string  `json:"kind"`
	Issuer        string  `json:"issuer"`
	Number        *string `json:"number"`
	Amount        float64 `json:"amount"`
	IssuedOn      *string `json:"issuedOn"`
	ExpiresOn     string  `json:"expiresOn"`
	Note          *string `json:"note"`
}

func (in *PmBondInput) check() (*time.Time, *time.Time, error) {
	in.Issuer, in.Number, in.Note, in.SubcontractID = strings.TrimSpace(in.Issuer), trim(in.Number), trim(in.Note), trim(in.SubcontractID)
	in.Amount = float64(int64(in.Amount))
	switch {
	case !oneOf(in.Direction, "given", "received"):
		return nil, nil, PmUserErr("الاتجاه: معطى للزبون أو مستلم من مقاول")
	case !oneOf(in.Kind, "bid", "performance", "advance", "retention", "other"):
		return nil, nil, PmUserErr("نوع الضمان")
	case runes(in.Issuer) < 2 || runes(in.Issuer) > 200:
		return nil, nil, PmUserErr("اسم المصرف أو الجهة المصدرة")
	case in.Amount < 1 || in.Amount > 1e13:
		return nil, nil, PmUserErr("مبلغ الضمان")
	case in.Direction == "given" && in.SubcontractID != nil:
		return nil, nil, PmUserErr("الضمان المعطى للزبون ما يرتبط بعقد باطن")
	}
	is, err := pdate(in.IssuedOn, "تاريخ الإصدار")
	if err != nil {
		return nil, nil, err
	}
	ex, err := pdate(&in.ExpiresOn, "تاريخ الانتهاء")
	if err != nil {
		return nil, nil, err
	}
	if ex == nil {
		return nil, nil, PmUserErr("تاريخ الانتهاء إجباري — منه يطلع التنبيه")
	}
	if is != nil && ex.Before(*is) {
		return nil, nil, PmUserErr("الانتهاء لازم بعد الإصدار")
	}
	return is, ex, nil
}

func (s *PmService) AddBond(actor, projectID string, in PmBondInput) (string, error) {
	is, ex, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "bond.add", fmt.Sprintf("%s · %s · %s", pmBondKindAr[in.Kind], in.Issuer, pmMoney(in.Amount)), func(tx *sqlx.Tx) error {
		if in.SubcontractID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "PmSubcontract" WHERE id=$1 AND "projectId"=$2`, *in.SubcontractID, projectID); err != nil {
				return PmUserErr("عقد الباطن ليس من هذا المشروع")
			}
		}
		return tx.Get(&id, `INSERT INTO "PmBond" ("projectId", "subcontractId", direction, kind, issuer, number, amount, "issuedOn", "expiresOn", note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			projectID, in.SubcontractID, in.Direction, in.Kind, in.Issuer, in.Number, in.Amount, is, ex, in.Note, actor)
	})
	return id, err
}

// UpdateBond تمديد أو تصحيح (بس الفعّال).
func (s *PmService) UpdateBond(actor, id string, in PmBondInput) error {
	is, ex, err := in.check()
	if err != nil {
		return err
	}
	pid, err := s.projectOf("PmBond", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "bond.update", fmt.Sprintf("%s · ينتهي %s", in.Issuer, in.ExpiresOn), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmBond" SET "subcontractId"=$2, direction=$3, kind=$4, issuer=$5, number=$6, amount=$7, "issuedOn"=$8, "expiresOn"=$9, note=$10, "updatedAt"=now()
			WHERE id=$1 AND status='active'`, id, in.SubcontractID, in.Direction, in.Kind, in.Issuer, in.Number, in.Amount, is, ex, in.Note)
		if err != nil {
			return fkErr(err)
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("الضمان مسترجع — ما يتعدل")
		}
		return nil
	})
}

func (s *PmService) ReleaseBond(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("اكتب ملاحظة الاسترجاع")
	}
	pid, err := s.projectOf("PmBond", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "bond.release", note, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmBond" SET status='released', "releasedAt"=now(), "releasedById"=$2, "releaseNote"=$3, "updatedAt"=now() WHERE id=$1 AND status='active'`, id, actor, note)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("الضمان مسترجع من قبل")
		}
		return nil
	})
}
