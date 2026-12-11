package service

// ═══ 📏 مركز القيادة ← كشوف الذرعة (الموجة الثانية، الوحدة ١٤) ═══
// القياس = العدد × الأبعاد المكتوبة (الطول والعرض والارتفاع، اللي يناسب وحدة البند)، أو كمية مباشرة
// إذا ما انكتب بُعد. يبدأ مسودة؛ يعتمده شخص غير اللي قاسه، والمعتمد يضيف لمنجز البند بنفس المعاملة.
// إلغاء المعتمد (بسبب) ينقص المنجز. ماكو حذف.

import (
	"fmt"
	"math"
	"strings"

	"github.com/jmoiron/sqlx"
)

type PmMeasure struct {
	ID           string   `db:"id" json:"id"`
	BoqItemID    string   `db:"boqItemId" json:"boqItemId"`
	MeasDate     string   `db:"measDate" json:"measDate"`
	Location     string   `db:"location" json:"location"`
	Count        float64  `db:"count" json:"count"`
	Length       *float64 `db:"length" json:"length"`
	Width        *float64 `db:"width" json:"width"`
	Height       *float64 `db:"height" json:"height"`
	Qty          float64  `db:"qty" json:"qty"`
	Note         *string  `db:"note" json:"note"`
	Status       string   `db:"status" json:"status"`
	CreatedByID  string   `db:"createdById" json:"createdById"`
	CreatedBy    string   `db:"createdByName" json:"createdByName"`
	DecidedBy    *string  `db:"decidedByName" json:"decidedByName"`
	DecidedAt    *string  `db:"decidedAt" json:"decidedAt"`
	DecisionNote *string  `db:"decisionNote" json:"decisionNote"`
}

type PmMeasureSheet struct {
	Item     PmBoq       `json:"item"`
	Measures []PmMeasure `json:"measures"`
	Approved float64     `json:"approved"` // مجموع المعتمد
	Pending  float64     `json:"pending"`  // مجموع المسودات
}

type PmMeasureInput struct {
	MeasDate string   `json:"measDate"`
	Location string   `json:"location"`
	Count    float64  `json:"count"`
	Length   *float64 `json:"length"`
	Width    *float64 `json:"width"`
	Height   *float64 `json:"height"`
	Qty      *float64 `json:"qty"` // كمية مباشرة إذا ما انكتب بُعد
	Note     *string  `json:"note"`
}

// MeasureQty يحسب كمية القياس: العدد × الأبعاد المكتوبة، أو العدد × الكمية المباشرة.
func MeasureQty(in PmMeasureInput) (float64, error) {
	if in.Count <= 0 || in.Count > 1e6 {
		return 0, PmUserErr("العدد أكبر من صفر")
	}
	q, dims := in.Count, 0
	for _, d := range []*float64{in.Length, in.Width, in.Height} {
		if d == nil {
			continue
		}
		if *d <= 0 || *d > 1e6 {
			return 0, PmUserErr("الأبعاد أكبر من صفر")
		}
		q *= *d
		dims++
	}
	if dims == 0 {
		if in.Qty == nil || *in.Qty <= 0 || *in.Qty > 1e9 {
			return 0, PmUserErr("اكتب بُعداً واحداً على الأقل أو الكمية مباشرة")
		}
		q *= *in.Qty
	} else if in.Qty != nil {
		return 0, PmUserErr("إما الأبعاد أو الكمية المباشرة، لا الاثنتان")
	}
	q = math.Round(q*1000) / 1000
	if q <= 0 || q > 1e9 {
		return 0, PmUserErr("الكمية الناتجة خارج الحد")
	}
	return q, nil
}

func (s *PmService) boqItem(id string) (PmBoq, string, error) {
	var b PmBoq
	if err := s.db.Get(&b, `SELECT b.id, b.code, b.section, b.description, b.unit, b.qty::float8 AS qty, b."unitCost"::float8 AS "unitCost", b."unitPrice"::float8 AS "unitPrice",
		b."doneQty"::float8 AS "doneQty", b."taskId", b."overheadPct"::float8 AS "overheadPct", b."profitPct"::float8 AS "profitPct", 0::float8 AS spent
		FROM "PmBoqItem" b JOIN "PmProject" p ON p.id = b."projectId" WHERE b.id=$1 AND b."archivedAt" IS NULL AND p."archivedAt" IS NULL`, id); err != nil {
		return b, "", ErrPmNotFound
	}
	var pid string
	if err := s.db.Get(&pid, `SELECT "projectId" FROM "PmBoqItem" WHERE id=$1`, id); err != nil {
		return b, "", ErrPmNotFound
	}
	return b, pid, nil
}

func (s *PmService) MeasureSheet(boqID string) (*PmMeasureSheet, error) {
	b, _, err := s.boqItem(boqID)
	if err != nil {
		return nil, err
	}
	out := &PmMeasureSheet{Item: b, Measures: []PmMeasure{}}
	if err := s.db.Select(&out.Measures, `SELECT m.id, m."boqItemId", to_char(m."measDate",'YYYY-MM-DD') AS "measDate", m.location,
		m.count::float8 AS count, m.length::float8 AS length, m.width::float8 AS width, m.height::float8 AS height, m.qty::float8 AS qty,
		m.note, m.status, m."createdById", c.name AS "createdByName", d.name AS "decidedByName",
		to_char(m."decidedAt" AT TIME ZONE 'Asia/Baghdad','YYYY-MM-DD HH24:MI') AS "decidedAt", m."decisionNote"
		FROM "PmMeasure" m JOIN "Employee" c ON c.id=m."createdById" LEFT JOIN "Employee" d ON d.id=m."decidedById"
		WHERE m."boqItemId"=$1 ORDER BY m."measDate" DESC, m."createdAt" DESC`, boqID); err != nil {
		return nil, err
	}
	for _, m := range out.Measures {
		switch m.Status {
		case "approved":
			out.Approved += m.Qty
		case "draft":
			out.Pending += m.Qty
		}
	}
	return out, nil
}

func (s *PmService) AddMeasure(actor, boqID string, in PmMeasureInput) (string, error) {
	in.Location = strings.TrimSpace(in.Location)
	if r := runes(in.Location); r < 2 || r > 200 {
		return "", PmUserErr("اكتب موقع القياس (مثل: الطابق الأول — المحور B)")
	}
	q, err := MeasureQty(in)
	if err != nil {
		return "", err
	}
	d, err := pdate(&in.MeasDate, "تاريخ القياس")
	if err != nil {
		return "", err
	}
	if d == nil || d.After(s.Today()) {
		return "", PmUserErr("تاريخ القياس لا يكون فارغاً ولا في المستقبل")
	}
	b, pid, err := s.boqItem(boqID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "measure.add", fmt.Sprintf("%s · %s · %g %s", b.Code, in.Location, q, b.Unit), func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmMeasure" ("projectId", "boqItemId", "measDate", location, count, length, width, height, qty, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, pid, boqID, d, in.Location, in.Count, in.Length, in.Width, in.Height, q, trim(in.Note), actor)
	})
	return id, err
}

type pmMeasureRow struct {
	ProjectID string  `db:"projectId"`
	BoqItemID string  `db:"boqItemId"`
	Code      string  `db:"code"`
	Qty       float64 `db:"qty"`
	Status    string  `db:"status"`
	CreatedBy string  `db:"createdById"`
}

func (s *PmService) measureOf(id string) (pmMeasureRow, error) {
	var m pmMeasureRow
	if err := s.db.Get(&m, `SELECT m."projectId", m."boqItemId", b.code, m.qty::float8 AS qty, m.status, m."createdById"
		FROM "PmMeasure" m JOIN "PmBoqItem" b ON b.id=m."boqItemId" WHERE m.id=$1`, id); err != nil {
		return m, ErrPmNotFound
	}
	return m, nil
}

// DecideMeasure يعتمد المسودة أو يرفضها. الاعتماد من غير القائس، ويضيف لمنجز البند.
func (s *PmService) DecideMeasure(actor, id string, approve bool, note *string) error {
	m, err := s.measureOf(id)
	if err != nil {
		return err
	}
	if approve && m.CreatedBy == actor {
		return PmUserErr("القياس يعتمده شخص غير الذي قاسه")
	}
	n := trim(note)
	if !approve && (n == nil || runes(*n) < 3) {
		return PmUserErr("اكتب سبب الرفض (3 حروف أو أكثر)")
	}
	status, act := "rejected", "measure.reject"
	if approve {
		status, act = "approved", "measure.approve"
	}
	return s.tx(m.ProjectID, actor, act, fmt.Sprintf("%s · %g", m.Code, m.Qty), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmMeasure" SET status=$2, "decidedById"=$3, "decidedAt"=now(), "decisionNote"=$4, "updatedAt"=now()
			WHERE id=$1 AND status='draft'`, id, status, actor, n)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return PmUserErr("القياس ليس مسودة")
		}
		if approve {
			_, err = tx.Exec(`UPDATE "PmBoqItem" SET "doneQty"="doneQty"+$2, "updatedAt"=now() WHERE id=$1`, m.BoqItemID, m.Qty)
		}
		return err
	})
}

// VoidMeasure يلغي قياساً معتمداً بسبب، وينقص منجز البند.
func (s *PmService) VoidMeasure(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب (3 حروف أو أكثر)")
	}
	m, err := s.measureOf(id)
	if err != nil {
		return err
	}
	return s.tx(m.ProjectID, actor, "measure.void", m.Code+" · "+reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmMeasure" SET status='voided', "decidedById"=$2, "decidedAt"=now(), "decisionNote"=$3, "updatedAt"=now()
			WHERE id=$1 AND status='approved'`, id, actor, reason)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return PmUserErr("يُلغى القياس المعتمد فقط")
		}
		_, err = tx.Exec(`UPDATE "PmBoqItem" SET "doneQty"=GREATEST("doneQty"-$2, 0), "updatedAt"=now() WHERE id=$1`, m.BoqItemID, m.Qty)
		return err
	})
}
