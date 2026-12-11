package service

// ═══ 📨 مركز القيادة ← المناقصات والتسعير (الموجة الثانية، الوحدة ١٩) ═══
// مناقصة وحدة لكل مشروع: بياناتها ومواعيدها ← قرار الدخول (go / no_go بسبب) ← التقديم بسعر ويا لقطة
// من كلفة وسعر جدول الكميات وقتها (تعديل الجدول بعدين ما يغيّر اللي انقدّم) ← محضر الفتح (أسعار
// المنافسين) ← النتيجة. الفوز يكتب السعر قيمةً للعقد إذا كانت فارغة. كل حركة بسجل المشروع بنفس المعاملة.
// ماكو حذف: سعر المنافس يُلغى بسبب، والمناقصة تنتهي بنتيجة (إلغاء أو انسحاب بسبب).

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmTenderMethodAr = map[string]string{"public": "مناقصة عامة", "limited": "مناقصة محدودة", "direct": "دعوة مباشرة", "private": "عرض لجهة خاصة"}
var pmTenderOutcomeAr = map[string]string{"won": "فوز", "lost": "خسارة", "cancelled": "ألغتها الجهة", "withdrawn": "انسحبنا"}

type PmTender struct {
	ID                 string     `db:"id" json:"id"`
	ProjectID          string     `db:"projectId" json:"projectId"`
	ProjectCode        string     `db:"projectCode" json:"projectCode"`
	ProjectName        string     `db:"projectName" json:"projectName"`
	ProjectStatus      string     `db:"projectStatus" json:"projectStatus"`
	Client             string     `db:"clientName" json:"clientName"`
	Reference          *string    `db:"reference" json:"reference"`
	Issuer             string     `db:"issuer" json:"issuer"`
	Method             string     `db:"method" json:"method"`
	IssuedDate         *string    `db:"issuedDate" json:"issuedDate"`
	QuestionsDeadline  *string    `db:"questionsDeadline" json:"questionsDeadline"`
	SiteVisitDate      *string    `db:"siteVisitDate" json:"siteVisitDate"`
	SubmissionDeadline string     `db:"submissionDeadline" json:"submissionDeadline"`
	DaysLeft           int        `db:"daysLeft" json:"daysLeft"` // للموعد (سالب = فات)
	BidBond            float64    `db:"bidBond" json:"bidBond"`
	ValidityDays       *int       `db:"validityDays" json:"validityDays"`
	Note               *string    `db:"note" json:"note"`
	Decision           string     `db:"decision" json:"decision"`
	DecisionNote       *string    `db:"decisionNote" json:"decisionNote"`
	DecidedBy          *string    `db:"decidedByName" json:"decidedByName"`
	DecidedAt          *time.Time `db:"decidedAt" json:"decidedAt"`
	SubmittedAt        *time.Time `db:"submittedAt" json:"submittedAt"`
	SubmittedBy        *string    `db:"submittedByName" json:"submittedByName"`
	SubmittedPrice     *float64   `db:"submittedPrice" json:"submittedPrice"`
	BoqCost            *float64   `db:"boqCost" json:"boqCost"`
	BoqPrice           *float64   `db:"boqPrice" json:"boqPrice"`
	Outcome            string     `db:"outcome" json:"outcome"`
	OutcomeDate        *string    `db:"outcomeDate" json:"outcomeDate"`
	OutcomeNote        *string    `db:"outcomeNote" json:"outcomeNote"`
	WinnerName         *string    `db:"winnerName" json:"winnerName"`
	WinnerPrice        *float64   `db:"winnerPrice" json:"winnerPrice"`
	Bids               int        `db:"bids" json:"bids"`
	LowestBid          *float64   `db:"lowestBid" json:"lowestBid"` // أقل سعر منافس فعّال
	Rank               *int       `db:"rank" json:"rank"`           // ترتيب سعرنا بين الكل (1 = الأقل)
}

type PmTenderBid struct {
	ID        string  `db:"id" json:"id"`
	Bidder    string  `db:"bidder" json:"bidder"`
	Price     float64 `db:"price" json:"price"`
	Note      *string `db:"note" json:"note"`
	CreatedBy string  `db:"createdByName" json:"createdByName"`
}

type PmTenderDetail struct {
	Tender     *PmTender     `json:"tender"` // nil = ما انسجلت مناقصة بعد
	Bids       []PmTenderBid `json:"bids"`
	Boq        PmBoqTotals   `json:"boq"`        // جدول الكميات الحالي
	BondsGiven float64       `json:"bondsGiven"` // خطابات ضمان دخول المناقصة الفعّالة (من تبويب الضمانات)
	Project    struct {
		Status        string  `db:"status" json:"status"`
		ContractValue float64 `db:"contractValue" json:"contractValue"`
	} `json:"project"`
}

type PmBoqTotals struct {
	Items int     `db:"items" json:"items"`
	Cost  float64 `db:"cost" json:"cost"`
	Price float64 `db:"price" json:"price"`
}

type PmTenderStats struct {
	Open     int      `json:"open"`     // ما انحسمت (بلا «لا ندخل»)
	DueSoon  int      `json:"dueSoon"`  // ما انقدّمت وموعدها خلال 7 أيام
	Overdue  int      `json:"overdue"`  // ما انقدّمت وفات موعدها
	Awaiting int      `json:"awaiting"` // انقدّمت وتنتظر النتيجة
	Won      int      `json:"won"`
	Lost     int      `json:"lost"`
	WonValue float64  `json:"wonValue"`
	AvgGap   *float64 `json:"avgGap"` // متوسط فرق سعرنا عن الفائز بالخسارات (نسبة)
}

type PmTenderList struct {
	Tenders []PmTender    `json:"tenders"`
	Stats   PmTenderStats `json:"stats"`
}

const pmTenderCols = `SELECT t.id, t."projectId", p.code AS "projectCode", p.name AS "projectName", p.status AS "projectStatus", p."clientName",
	t.reference, t.issuer, t.method, to_char(t."issuedDate",'YYYY-MM-DD') AS "issuedDate", to_char(t."questionsDeadline",'YYYY-MM-DD') AS "questionsDeadline",
	to_char(t."siteVisitDate",'YYYY-MM-DD') AS "siteVisitDate", to_char(t."submissionDeadline",'YYYY-MM-DD') AS "submissionDeadline",
	(t."submissionDeadline" - $1::date) AS "daysLeft", t."bidBond"::float8 AS "bidBond", t."validityDays", t.note,
	t.decision, t."decisionNote", de.name AS "decidedByName", t."decidedAt",
	t."submittedAt", se.name AS "submittedByName", t."submittedPrice"::float8 AS "submittedPrice", t."boqCost"::float8 AS "boqCost", t."boqPrice"::float8 AS "boqPrice",
	t.outcome, to_char(t."outcomeDate",'YYYY-MM-DD') AS "outcomeDate", t."outcomeNote", t."winnerName", t."winnerPrice"::float8 AS "winnerPrice",
	(SELECT count(*) FROM "PmTenderBid" b WHERE b."tenderId"=t.id AND b."voidedAt" IS NULL)::int AS bids,
	(SELECT min(b.price) FROM "PmTenderBid" b WHERE b."tenderId"=t.id AND b."voidedAt" IS NULL)::float8 AS "lowestBid",
	CASE WHEN t."submittedPrice" IS NULL THEN NULL ELSE 1 + (SELECT count(*) FROM "PmTenderBid" b WHERE b."tenderId"=t.id AND b."voidedAt" IS NULL AND b.price < t."submittedPrice")::int END AS rank
	FROM "PmTender" t JOIN "PmProject" p ON p.id=t."projectId"
	LEFT JOIN "Employee" de ON de.id=t."decidedById" LEFT JOIN "Employee" se ON se.id=t."submittedById"`

// Tenders كل المناقصات: المفتوحة أولاً بموعدها، ويا إحصاء الفوز والخسارة.
func (s *PmService) Tenders() (*PmTenderList, error) {
	out := &PmTenderList{Tenders: []PmTender{}}
	if err := s.db.Select(&out.Tenders, pmTenderCols+` WHERE p."archivedAt" IS NULL
		ORDER BY (t.outcome = 'pending' AND t.decision <> 'no_go') DESC, (t."submittedAt" IS NULL) DESC, t."submissionDeadline", t."createdAt" DESC`, s.Today()); err != nil {
		return nil, err
	}
	st := &out.Stats
	var gaps []float64
	for _, t := range out.Tenders {
		live := t.Outcome == "pending" && t.Decision != "no_go"
		switch {
		case live && t.SubmittedAt == nil:
			st.Open++
			if t.DaysLeft < 0 {
				st.Overdue++
			} else if t.DaysLeft <= 7 {
				st.DueSoon++
			}
		case live:
			st.Open++
			st.Awaiting++
		case t.Outcome == "won":
			st.Won++
			if t.SubmittedPrice != nil {
				st.WonValue += *t.SubmittedPrice
			}
		case t.Outcome == "lost":
			st.Lost++
			if t.SubmittedPrice != nil && t.WinnerPrice != nil && *t.WinnerPrice > 0 {
				gaps = append(gaps, *t.SubmittedPrice / *t.WinnerPrice - 1)
			}
		}
	}
	if len(gaps) > 0 {
		sum := 0.0
		for _, g := range gaps {
			sum += g
		}
		avg := sum / float64(len(gaps))
		st.AvgGap = &avg
	}
	return out, nil
}

func boqTotals(q sqlx.Queryer, pid string) (PmBoqTotals, error) {
	var b PmBoqTotals
	err := sqlx.Get(q, &b, `SELECT count(*)::int AS items, COALESCE(sum(round(qty * "unitCost")), 0)::float8 AS cost, COALESCE(sum(round(qty * "unitPrice")), 0)::float8 AS price
		FROM "PmBoqItem" WHERE "projectId"=$1 AND "archivedAt" IS NULL`, pid)
	return b, err
}

// Tender مناقصة المشروع (أو nil لو ما انسجلت)، وأسعار المنافسين، وجدول الكميات الحالي.
func (s *PmService) Tender(projectID string) (*PmTenderDetail, error) {
	d := &PmTenderDetail{Bids: []PmTenderBid{}}
	if err := s.db.Get(&d.Project, `SELECT status, "contractValue"::float8 AS "contractValue" FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	var t PmTender
	err := s.db.Get(&t, pmTenderCols+` WHERE t."projectId"=$2`, s.Today(), projectID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		d.Tender = &t
		if err := s.db.Select(&d.Bids, `SELECT b.id, b.bidder, b.price::float8 AS price, b.note, e.name AS "createdByName"
			FROM "PmTenderBid" b JOIN "Employee" e ON e.id=b."createdById" WHERE b."tenderId"=$1 AND b."voidedAt" IS NULL ORDER BY b.price, b."createdAt"`, t.ID); err != nil {
			return nil, err
		}
	}
	if d.Boq, err = boqTotals(s.db, projectID); err != nil {
		return nil, err
	}
	if err := s.db.Get(&d.BondsGiven, `SELECT COALESCE(sum(amount), 0)::float8 FROM "PmBond" WHERE "projectId"=$1 AND kind='bid' AND direction='given' AND status='active'`, projectID); err != nil {
		return nil, err
	}
	return d, nil
}

type PmTenderInput struct {
	Reference          *string `json:"reference"`
	Issuer             string  `json:"issuer"`
	Method             string  `json:"method"`
	IssuedDate         *string `json:"issuedDate"`
	QuestionsDeadline  *string `json:"questionsDeadline"`
	SiteVisitDate      *string `json:"siteVisitDate"`
	SubmissionDeadline string  `json:"submissionDeadline"`
	BidBond            float64 `json:"bidBond"`
	ValidityDays       *int    `json:"validityDays"`
	Note               *string `json:"note"`
}

type pmTenderDates struct{ issued, questions, visit, deadline *time.Time }

func (in *PmTenderInput) check() (pmTenderDates, error) {
	var d pmTenderDates
	in.Reference, in.Note, in.Issuer = trim(in.Reference), trim(in.Note), strings.TrimSpace(in.Issuer)
	switch {
	case runes(in.Issuer) < 2 || runes(in.Issuer) > 160:
		return d, PmUserErr("الجهة صاحبة المناقصة")
	case pmTenderMethodAr[in.Method] == "":
		return d, PmUserErr("طريقة التعاقد")
	case in.BidBond < 0 || in.BidBond > 1e13:
		return d, PmUserErr("التأمينات الأولية صفر أو أكثر")
	case in.ValidityDays != nil && (*in.ValidityDays < 1 || *in.ValidityDays > 365):
		return d, PmUserErr("نفاذية العطاء من يوم إلى 365 يوماً")
	}
	in.BidBond = math.Round(in.BidBond)
	var err error
	if d.issued, err = pdate(in.IssuedDate, "تاريخ الإعلان"); err != nil {
		return d, err
	}
	if d.questions, err = pdate(in.QuestionsDeadline, "آخر موعد للاستفسارات"); err != nil {
		return d, err
	}
	if d.visit, err = pdate(in.SiteVisitDate, "موعد زيارة الموقع"); err != nil {
		return d, err
	}
	if d.deadline, err = pdate(&in.SubmissionDeadline, "موعد التقديم"); err != nil {
		return d, err
	}
	switch {
	case d.deadline == nil:
		return d, PmUserErr("حدّد موعد التقديم")
	case d.issued != nil && d.issued.After(*d.deadline):
		return d, PmUserErr("تاريخ الإعلان بعد موعد التقديم")
	case d.questions != nil && d.questions.After(*d.deadline):
		return d, PmUserErr("موعد الاستفسارات بعد موعد التقديم")
	}
	return d, nil
}

// SaveTender يسجّل مناقصة المشروع أو يعدّل بياناتها ما دامت بلا نتيجة.
func (s *PmService) SaveTender(actor, projectID string, in PmTenderInput) error {
	d, err := in.check()
	if err != nil {
		return err
	}
	return s.tx(projectID, actor, "tender.save", in.Issuer+" — التقديم "+in.SubmissionDeadline, func(tx *sqlx.Tx) error {
		var outcome string
		err := tx.Get(&outcome, `SELECT outcome FROM "PmTender" WHERE "projectId"=$1 FOR UPDATE`, projectID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.Exec(`INSERT INTO "PmTender" ("projectId", reference, issuer, method, "issuedDate", "questionsDeadline", "siteVisitDate", "submissionDeadline", "bidBond", "validityDays", note, "createdById")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, projectID, in.Reference, in.Issuer, in.Method, d.issued, d.questions, d.visit, d.deadline, int64(in.BidBond), in.ValidityDays, in.Note, actor)
			return err
		case err != nil:
			return err
		case outcome != "pending":
			return PmUserErr("المناقصة محسومة — لا تُعدَّل")
		}
		_, err = tx.Exec(`UPDATE "PmTender" SET reference=$2, issuer=$3, method=$4, "issuedDate"=$5, "questionsDeadline"=$6, "siteVisitDate"=$7, "submissionDeadline"=$8,
			"bidBond"=$9, "validityDays"=$10, note=$11, "updatedAt"=now() WHERE "projectId"=$1`,
			projectID, in.Reference, in.Issuer, in.Method, d.issued, d.questions, d.visit, d.deadline, int64(in.BidBond), in.ValidityDays, in.Note)
		return err
	})
}

type pmTenderRow struct {
	ID        string     `db:"id"`
	Decision  string     `db:"decision"`
	Outcome   string     `db:"outcome"`
	Submitted *time.Time `db:"submittedAt"`
	Deadline  time.Time  `db:"submissionDeadline"`
	Price     *float64   `db:"submittedPrice"`
}

func lockTender(tx *sqlx.Tx, pid string) (pmTenderRow, error) {
	var t pmTenderRow
	if err := tx.Get(&t, `SELECT id, decision, outcome, "submittedAt", "submissionDeadline", "submittedPrice"::float8 AS "submittedPrice" FROM "PmTender" WHERE "projectId"=$1 FOR UPDATE`, pid); err != nil {
		return t, PmUserErr("سجّل بيانات المناقصة أولاً")
	}
	return t, nil
}

// DecideTender قرار الدخول: go أو no_go (بسبب). يتغير ما دام العطاء ما انقدّم.
func (s *PmService) DecideTender(actor, projectID, decision string, note *string) error {
	note = trim(note)
	switch {
	case decision != "go" && decision != "no_go":
		return PmUserErr("القرار: ندخل أو لا ندخل")
	case decision == "no_go" && (note == nil || runes(*note) < 3):
		return PmUserErr("اكتب سبب عدم الدخول")
	}
	label := map[string]string{"go": "قرار: ندخل", "no_go": "قرار: لا ندخل"}[decision]
	if note != nil {
		label += " — " + *note
	}
	return s.tx(projectID, actor, "tender.decide", label, func(tx *sqlx.Tx) error {
		t, err := lockTender(tx, projectID)
		if err != nil {
			return err
		}
		if t.Submitted != nil || t.Outcome != "pending" {
			return PmUserErr("العطاء مقدَّم أو محسوم — القرار لا يتغير")
		}
		_, err = tx.Exec(`UPDATE "PmTender" SET decision=$2, "decisionNote"=$3, "decidedById"=$4, "decidedAt"=now(), "updatedAt"=now() WHERE id=$1`, t.ID, decision, note, actor)
		return err
	})
}

// SubmitTender يسجّل تقديم العطاء بسعره، ويجمّد كلفة وسعر جدول الكميات وقتها.
func (s *PmService) SubmitTender(actor, projectID string, price float64) error {
	if price <= 0 || price > 1e13 {
		return PmUserErr("سعر العطاء أكثر من صفر")
	}
	price = math.Round(price)
	return s.tx(projectID, actor, "tender.submit", fmt.Sprintf("قدّمنا العطاء بـ %s دينار", pmMoney(price)), func(tx *sqlx.Tx) error {
		t, err := lockTender(tx, projectID)
		if err != nil {
			return err
		}
		switch {
		case t.Decision != "go":
			return PmUserErr("قرار الدخول أولاً (ندخل)")
		case t.Submitted != nil:
			return PmUserErr("العطاء مقدَّم مسبقاً")
		case t.Outcome != "pending":
			return PmUserErr("المناقصة محسومة")
		case s.Today().After(t.Deadline):
			return PmUserErr("فات موعد التقديم — لو مُدِّد الموعد عدّله أولاً")
		}
		b, err := boqTotals(tx, projectID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE "PmTender" SET "submittedAt"=now(), "submittedById"=$2, "submittedPrice"=$3, "boqCost"=$4, "boqPrice"=$5, "updatedAt"=now() WHERE id=$1`,
			t.ID, actor, int64(price), int64(b.Cost), int64(b.Price))
		return err
	})
}

type PmTenderBidInput struct {
	Bidder string  `json:"bidder"`
	Price  float64 `json:"price"`
	Note   *string `json:"note"`
}

// AddTenderBid يسجّل سعر منافس من محضر الفتح (بعد التقديم، وقبل الحسم أو بعده).
func (s *PmService) AddTenderBid(actor, projectID string, in PmTenderBidInput) (string, error) {
	in.Bidder, in.Note = strings.TrimSpace(in.Bidder), trim(in.Note)
	switch {
	case runes(in.Bidder) < 2 || runes(in.Bidder) > 120:
		return "", PmUserErr("اسم المنافس")
	case in.Price <= 0 || in.Price > 1e13:
		return "", PmUserErr("سعر المنافس أكثر من صفر")
	}
	in.Price = math.Round(in.Price)
	var id string
	err := s.tx(projectID, actor, "tender.bid", fmt.Sprintf("%s: %s دينار", in.Bidder, pmMoney(in.Price)), func(tx *sqlx.Tx) error {
		t, err := lockTender(tx, projectID)
		if err != nil {
			return err
		}
		if t.Submitted == nil {
			return PmUserErr("أسعار المنافسين تُسجَّل بعد تقديم عطائنا")
		}
		err = tx.Get(&id, `INSERT INTO "PmTenderBid" ("tenderId", bidder, price, note, "createdById") VALUES ($1,$2,$3,$4,$5) RETURNING id`, t.ID, in.Bidder, int64(in.Price), in.Note, actor)
		return dupErr(err, "هذا المنافس مسجَّل مسبقاً")
	})
	return id, err
}

// VoidTenderBid يلغي سعر منافس انكتب غلط (بسبب).
func (s *PmService) VoidTenderBid(actor, bidID, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var pid string
	if err := s.db.Get(&pid, `SELECT t."projectId" FROM "PmTenderBid" b JOIN "PmTender" t ON t.id=b."tenderId" WHERE b.id=$1`, bidID); err != nil {
		return ErrPmNotFound
	}
	return s.tx(pid, actor, "tender.bid.void", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmTenderBid" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, bidID, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

type PmTenderOutcomeInput struct {
	Outcome     string   `json:"outcome"`
	Date        string   `json:"date"`
	Note        *string  `json:"note"`
	WinnerName  *string  `json:"winnerName"`
	WinnerPrice *float64 `json:"winnerPrice"`
}

// SetTenderOutcome يحسم المناقصة. الفوز يكتب سعرنا قيمةً للعقد إذا كانت فارغة.
func (s *PmService) SetTenderOutcome(actor, projectID string, in PmTenderOutcomeInput) error {
	in.Note, in.WinnerName = trim(in.Note), trim(in.WinnerName)
	d, err := pdate(&in.Date, "تاريخ النتيجة")
	switch {
	case err != nil:
		return err
	case pmTenderOutcomeAr[in.Outcome] == "":
		return PmUserErr("النتيجة")
	case d == nil:
		return PmUserErr("حدّد تاريخ النتيجة")
	case d.After(s.Today()):
		return PmUserErr("تاريخ النتيجة في المستقبل")
	case (in.Outcome == "cancelled" || in.Outcome == "withdrawn") && (in.Note == nil || runes(*in.Note) < 3):
		return PmUserErr("اكتب السبب")
	case in.Outcome != "lost" && (in.WinnerName != nil || in.WinnerPrice != nil):
		return PmUserErr("الفائز يُسجَّل للخسارة فقط")
	case in.WinnerPrice != nil && in.WinnerName == nil:
		return PmUserErr("اكتب اسم الفائز مع سعره")
	case in.WinnerName != nil && (runes(*in.WinnerName) < 2 || runes(*in.WinnerName) > 120):
		return PmUserErr("اسم الفائز")
	case in.WinnerPrice != nil && (*in.WinnerPrice <= 0 || *in.WinnerPrice > 1e13):
		return PmUserErr("سعر الفائز أكثر من صفر")
	}
	var wp *int64
	if in.WinnerPrice != nil {
		v := int64(math.Round(*in.WinnerPrice))
		wp = &v
	}
	detail := pmTenderOutcomeAr[in.Outcome]
	if in.WinnerName != nil {
		detail += " — الفائز " + *in.WinnerName
	}
	if in.Note != nil {
		detail += " — " + *in.Note
	}
	return s.tx(projectID, actor, "tender.outcome", detail, func(tx *sqlx.Tx) error {
		t, err := lockTender(tx, projectID)
		if err != nil {
			return err
		}
		switch {
		case t.Outcome != "pending":
			return PmUserErr("المناقصة محسومة مسبقاً")
		case t.Decision == "no_go":
			return PmUserErr("قرارنا عدم الدخول — لا نتيجة لها")
		case (in.Outcome == "won" || in.Outcome == "lost") && t.Submitted == nil:
			return PmUserErr("الفوز أو الخسارة بعد تقديم العطاء")
		}
		if _, err := tx.Exec(`UPDATE "PmTender" SET outcome=$2, "outcomeDate"=$3, "outcomeNote"=$4, "outcomeById"=$5, "winnerName"=$6, "winnerPrice"=$7, "updatedAt"=now() WHERE id=$1`,
			t.ID, in.Outcome, d, in.Note, actor, in.WinnerName, wp); err != nil {
			return err
		}
		if in.Outcome == "won" && t.Price != nil {
			_, err = tx.Exec(`UPDATE "PmProject" SET "contractValue"=$2 WHERE id=$1 AND "contractValue"=0`, projectID, int64(*t.Price))
		}
		return err
	})
}

// tenderAlerts إنذارات المناقصة للوحة المشروع والمحفظة: موعد قريب أو فائت بلا تقديم، أو قرار معلّق.
func tenderAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var t []struct {
		Decision string `db:"decision"`
		Left     int    `db:"left"`
	}
	if err := sqlx.Select(q, &t, `SELECT decision, ("submissionDeadline" - $2::date) AS left FROM "PmTender"
		WHERE "projectId"=$1 AND outcome='pending' AND decision<>'no_go' AND "submittedAt" IS NULL`, pid, today); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	for _, x := range t {
		switch {
		case x.Left < 0:
			out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("فات موعد تقديم المناقصة منذ %d يوم ولم يُسجَّل تقديم", -x.Left)})
		case x.Left <= 3:
			out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("موعد تقديم المناقصة بعد %d يوم", x.Left)})
		case x.Left <= 7:
			out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("موعد تقديم المناقصة بعد %d أيام", x.Left)})
		}
		if x.Decision == "pending" && x.Left >= 0 && x.Left <= 7 {
			out = append(out, pm.Alert{Level: "warn", Text: "قرار الدخول بالمناقصة لم يُتخذ بعد"})
		}
	}
	return out, nil
}
