package service

// ═══ 🧮 مركز القيادة ← تحليل سعر بند جدول الكميات ═══
//
// كل بند يكدر ياخذ سطور تحليل: مادة / عمالة / معدة / باطن / أخرى، بكميتها لوحدة البند
// وسعرها وهدرها. ويا نسبة غير مباشرة ونسبة ربح على البند. الحساب (`pm.Rate`) يقترح
// كلفة وسعر للوحدة، وما يكتب على البند إلا لمن أحد يضغط «طبّق» — والرقم اليدوي يبقى ممكن.
// ماكو حذف: السطر ينشال بسبب ويبقى بالقاعدة.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmRateKinds = []string{"material", "labor", "equipment", "subcontract", "other"}
var pmRateKindAr = map[string]string{"material": "مادة", "labor": "عمالة", "equipment": "معدة", "subcontract": "باطن", "other": "أخرى"}

type PmBoqRate struct {
	ID          string    `db:"id" json:"id"`
	Kind        string    `db:"kind" json:"kind"`
	Description string    `db:"description" json:"description"`
	Unit        string    `db:"unit" json:"unit"`
	QtyPerUnit  float64   `db:"qtyPerUnit" json:"qtyPerUnit"`
	Rate        float64   `db:"rate" json:"rate"`
	WastePct    float64   `db:"wastePct" json:"wastePct"`
	LineCost    float64   `db:"-" json:"lineCost"` // لوحدة البند بعد الهدر
	CreatedBy   string    `db:"createdByName" json:"createdByName"`
	CreatedAt   time.Time `db:"createdAt" json:"createdAt"`
}

type PmBoqAnalysis struct {
	Item  PmBoq       `json:"item"`
	Lines []PmBoqRate `json:"lines"`
	Calc  pm.RateCalc `json:"calc"`
}

const pmRateCols = `SELECT r.id, r.kind, r.description, r.unit, r."qtyPerUnit"::float8 AS "qtyPerUnit", r.rate::float8 AS rate,
	r."wastePct"::float8 AS "wastePct", e.name AS "createdByName", r."createdAt"
	FROM "PmBoqRate" r JOIN "Employee" e ON e.id = r."createdById"`

func rateLines(rs []PmBoqRate) []pm.RateLine {
	out := make([]pm.RateLine, 0, len(rs))
	for _, r := range rs {
		out = append(out, pm.RateLine{Kind: r.Kind, QtyPerUnit: r.QtyPerUnit, Rate: r.Rate, WastePct: r.WastePct})
	}
	return out
}

// boqRates يكمّل بنود المشروع بعدد سطور التحليل والكلفة والسعر المقترحين.
func (s *PmService) boqRates(d *PmDetail) error {
	var rs []struct {
		PmBoqRate
		Item string `db:"boqItemId"`
	}
	if err := s.db.Select(&rs, `SELECT r."boqItemId", r.id, r.kind, r.description, r.unit, r."qtyPerUnit"::float8 AS "qtyPerUnit", r.rate::float8 AS rate,
		r."wastePct"::float8 AS "wastePct", '' AS "createdByName", r."createdAt"
		FROM "PmBoqRate" r JOIN "PmBoqItem" b ON b.id = r."boqItemId"
		WHERE b."projectId" = $1 AND r."archivedAt" IS NULL`, d.Project.ID); err != nil {
		return err
	}
	by := map[string][]PmBoqRate{}
	for _, r := range rs {
		by[r.Item] = append(by[r.Item], r.PmBoqRate)
	}
	for i := range d.Boq {
		b := &d.Boq[i]
		if ls := by[b.ID]; len(ls) > 0 {
			c := pm.Rate(rateLines(ls), b.OverheadPct, b.ProfitPct)
			b.Rates, b.RateCost, b.RatePrice = len(ls), c.Cost, c.Price
		}
	}
	return nil
}

// boqOf البند ومشروعه (للقفل والحدث). المؤرشف ما ينحلل.
func (s *PmService) boqOf(id string) (pid, code string, err error) {
	var r struct {
		P string `db:"projectId"`
		C string `db:"code"`
	}
	if e := s.db.Get(&r, `SELECT "projectId", code FROM "PmBoqItem" WHERE id=$1 AND "archivedAt" IS NULL`, id); e != nil {
		return "", "", ErrPmNotFound
	}
	return r.P, r.C, nil
}

func (s *PmService) BoqAnalysis(id string) (*PmBoqAnalysis, error) {
	a := &PmBoqAnalysis{Lines: []PmBoqRate{}}
	if err := s.db.Get(&a.Item, `SELECT b.id, b.code, b.section, b.description, b.unit, b.qty::float8 AS qty, b."unitCost"::float8 AS "unitCost", b."unitPrice"::float8 AS "unitPrice",
		b."doneQty"::float8 AS "doneQty", b."taskId", b."overheadPct"::float8 AS "overheadPct", b."profitPct"::float8 AS "profitPct", 0::float8 AS spent
		FROM "PmBoqItem" b JOIN "PmProject" p ON p.id = b."projectId" WHERE b.id=$1 AND b."archivedAt" IS NULL AND p."archivedAt" IS NULL`, id); err != nil {
		return nil, ErrPmNotFound
	}
	if err := s.db.Select(&a.Lines, pmRateCols+` WHERE r."boqItemId"=$1 AND r."archivedAt" IS NULL ORDER BY r.kind, r."createdAt"`, id); err != nil {
		return nil, err
	}
	for i := range a.Lines {
		l := &a.Lines[i]
		l.LineCost = pm.Rate([]pm.RateLine{{Kind: l.Kind, QtyPerUnit: l.QtyPerUnit, Rate: l.Rate, WastePct: l.WastePct}}, 0, 0).Direct
	}
	a.Calc = pm.Rate(rateLines(a.Lines), a.Item.OverheadPct, a.Item.ProfitPct)
	a.Item.Rates, a.Item.RateCost, a.Item.RatePrice = len(a.Lines), a.Calc.Cost, a.Calc.Price
	return a, nil
}

type PmRateInput struct {
	Kind        string  `json:"kind"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	QtyPerUnit  float64 `json:"qtyPerUnit"`
	Rate        float64 `json:"rate"`
	WastePct    float64 `json:"wastePct"`
}

func (in *PmRateInput) check() error {
	in.Description, in.Unit = strings.TrimSpace(in.Description), strings.TrimSpace(in.Unit)
	switch {
	case !oneOf(in.Kind, pmRateKinds...):
		return PmUserErr("نوع السطر: مادة، عمالة، معدة، باطن، أخرى")
	case runes(in.Description) < 2 || runes(in.Description) > 200:
		return PmUserErr("وصف السطر")
	case runes(in.Unit) < 1 || runes(in.Unit) > 20:
		return PmUserErr("وحدة السطر (كيس، م³، ساعة، يومية…)")
	case in.QtyPerUnit <= 0 || in.QtyPerUnit > 1e9:
		return PmUserErr("الكمية لكل وحدة بند أكبر من صفر")
	case in.Rate < 0 || in.Rate > 1e12:
		return PmUserErr("السعر غلط")
	case in.WastePct < 0 || in.WastePct > 50:
		return PmUserErr("الهدر من 0 لحد 50%")
	}
	in.Rate = float64(int64(in.Rate))
	return nil
}

func (s *PmService) AddBoqRate(actor, boqID string, in PmRateInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	pid, code, err := s.boqOf(boqID)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(pid, actor, "boq.rate.add", fmt.Sprintf("%s · %s: %s", code, pmRateKindAr[in.Kind], in.Description), func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmBoqRate" ("boqItemId", kind, description, unit, "qtyPerUnit", rate, "wastePct", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, boqID, in.Kind, in.Description, in.Unit, in.QtyPerUnit, in.Rate, in.WastePct, actor)
	})
	return id, err
}

func (s *PmService) ArchiveBoqRate(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب (3 حروف أو أكثر)")
	}
	var boq string
	if err := s.db.Get(&boq, `SELECT "boqItemId" FROM "PmBoqRate" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	pid, code, err := s.boqOf(boq)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "boq.rate.archive", code+" · "+reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmBoqRate" SET "archivedAt"=now(), "archivedById"=$2, "archiveReason"=$3 WHERE id=$1 AND "archivedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

type PmMarkupInput struct {
	OverheadPct float64 `json:"overheadPct"`
	ProfitPct   float64 `json:"profitPct"`
}

func (s *PmService) SetBoqMarkup(actor, boqID string, in PmMarkupInput) error {
	if in.OverheadPct < 0 || in.OverheadPct > 100 || in.ProfitPct < 0 || in.ProfitPct > 100 {
		return PmUserErr("النسب من 0 لحد 100")
	}
	pid, code, err := s.boqOf(boqID)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "boq.markup", fmt.Sprintf("%s · غير مباشر %g%% · ربح %g%%", code, in.OverheadPct, in.ProfitPct), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmBoqItem" SET "overheadPct"=$2, "profitPct"=$3, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`, boqID, in.OverheadPct, in.ProfitPct)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// ApplyBoqAnalysis يكتب الكلفة والسعر المقترحين على البند. بلا سطور = رفض (ما نصفّر بند بالغلط).
func (s *PmService) ApplyBoqAnalysis(actor, boqID string) error {
	pid, code, err := s.boqOf(boqID)
	if err != nil {
		return err
	}
	a, err := s.BoqAnalysis(boqID)
	if err != nil {
		return err
	}
	if len(a.Lines) == 0 {
		return PmUserErr("ماكو سطور تحليل — ضيف مواد أو عمالة أول")
	}
	detail := fmt.Sprintf("%s · كلفة %s ← %s · سعر %s ← %s", code, pmMoneyText(a.Item.UnitCost), pmMoneyText(a.Calc.Cost), pmMoneyText(a.Item.UnitPrice), pmMoneyText(a.Calc.Price))
	return s.tx(pid, actor, "boq.rate.apply", detail, func(tx *sqlx.Tx) error {
		// نعيد الحساب داخل القفل: لو أحد غيّر سطر بين القراءة والكتابة، الرقم يبقى صحيح.
		var rs []PmBoqRate
		if err := tx.Select(&rs, `SELECT id, kind, description, unit, "qtyPerUnit"::float8 AS "qtyPerUnit", rate::float8 AS rate, "wastePct"::float8 AS "wastePct", '' AS "createdByName", "createdAt"
			FROM "PmBoqRate" WHERE "boqItemId"=$1 AND "archivedAt" IS NULL`, boqID); err != nil {
			return err
		}
		var mk PmMarkupInput
		if err := tx.Get(&mk, `SELECT "overheadPct"::float8 AS "overheadpct", "profitPct"::float8 AS "profitpct" FROM "PmBoqItem" WHERE id=$1`, boqID); err != nil {
			return err
		}
		if len(rs) == 0 {
			return PmUserErr("ماكو سطور تحليل — ضيف مواد أو عمالة أول")
		}
		c := pm.Rate(rateLines(rs), mk.OverheadPct, mk.ProfitPct)
		r, err := tx.Exec(`UPDATE "PmBoqItem" SET "unitCost"=$2, "unitPrice"=$3, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`, boqID, c.Cost, c.Price)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}
