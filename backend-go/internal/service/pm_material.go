package service

// ═══ 📦 مركز القيادة ← طلبات المواد من الموقع للمخزن (الموجة الثانية، الوحدة ٣١) ═══
// الموقع يطلب مواد من كتالوج "Product" (نفس كتالوج المخزن) بكمياتها وموعد الحاجة (MR-001). المخزن
// يوافق سطر سطر (بكمية أقل، أو صفر = السطر مرفوض) أو يرفض الطلب كله بسبب، ويصرف على دفعات من موقع
// مخزن: كل دفعة تسجّل حركة «صرف لمشروع» بالمخزن (والحارس بالقاعدة يمنع الرصيد السالب)، وكلفتها تنكتب
// مصروف مواد على المشروع من متوسط كلفة الاستلام (أو سعر الجملة بالكتالوج إذا ماكو استلام بكلفة).
// الموقع يؤكد الاستلام. إلغاء الدفعة قبل استلامها يرجّع المواد بحركة إرجاع ويلغي الكلفة. الطلب ينغلق
// تلقائياً لما ينصرف كل الموافَق عليه، أو يدوياً بسبب. ماكو حذف. كل حركة بسجل المشروع وبنفس المعاملة.

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

const (
	pmMaterialDecideDays  = 2 // طلب بلا قرار أكثر من هذا = إنذار
	pmMaterialReceiveDays = 3 // دفعة بلا تأكيد استلام أكثر من هذا = إنذار
)

type PmMaterialLine struct {
	ID          string   `db:"id" json:"id"`
	RequestID   string   `db:"requestId" json:"-"`
	ProductID   string   `db:"productId" json:"productId"`
	Product     string   `db:"product" json:"product"`
	Model       *string  `db:"modelName" json:"model"`
	Unit        *string  `db:"unit" json:"unit"`
	Qty         float64  `db:"qty" json:"qty"`
	ApprovedQty *float64 `db:"approvedQty" json:"approvedQty"`
	IssuedQty   float64  `db:"issuedQty" json:"issuedQty"`
	Stock       float64  `db:"stock" json:"stock"` // الرصيد الكلي بكل المواقع الآن
	Note        *string  `db:"note" json:"note"`
}

type PmMaterialIssueLine struct {
	IssueID  string   `db:"issueId" json:"-"`
	LineID   string   `db:"lineId" json:"lineId"`
	Product  string   `db:"product" json:"product"`
	Unit     *string  `db:"unit" json:"unit"`
	Qty      float64  `db:"qty" json:"qty"`
	UnitCost *float64 `db:"unitCost" json:"unitCost"`
}

type PmMaterialIssue struct {
	ID         string                `db:"id" json:"id"`
	RequestID  string                `db:"requestId" json:"-"`
	Code       string                `db:"code" json:"code"`
	Location   string                `db:"location" json:"location"`
	IssuedOn   string                `db:"issuedOn" json:"issuedOn"`
	Cost       *float64              `db:"cost" json:"cost"`
	ReceivedOn *string               `db:"receivedOn" json:"receivedOn"`
	ReceivedBy *string               `db:"receivedBy" json:"receivedBy"`
	WaitDays   *int                  `db:"waitDays" json:"waitDays"`
	CreatedBy  string                `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time            `db:"voidedAt" json:"voidedAt"`
	VoidReason *string               `db:"voidReason" json:"voidReason"`
	Lines      []PmMaterialIssueLine `db:"-" json:"lines"`
}

type PmMaterialRequest struct {
	ID           string            `db:"id" json:"id"`
	ProjectID    string            `db:"projectId" json:"projectId"`
	ProjectName  string            `db:"projectName" json:"projectName"`
	ProjectCode  string            `db:"projectCode" json:"projectCode"`
	Code         string            `db:"code" json:"code"`
	NeededBy     string            `db:"neededBy" json:"neededBy"`
	DaysLeft     int               `db:"daysLeft" json:"daysLeft"` // حتى موعد الحاجة (سالب = فات)
	Note         *string           `db:"note" json:"note"`
	Status       string            `db:"status" json:"status"`
	DecidedOn    *string           `db:"decidedOn" json:"decidedOn"`
	DecidedBy    *string           `db:"decidedByName" json:"decidedByName"`
	DecisionNote *string           `db:"decisionNote" json:"decisionNote"`
	ClosedAt     *time.Time        `db:"closedAt" json:"closedAt"`
	CloseNote    *string           `db:"closeNote" json:"closeNote"`
	CreatedBy    string            `db:"createdByName" json:"createdByName"`
	CreatedAt    time.Time         `db:"createdAt" json:"createdAt"`
	Lines        []PmMaterialLine  `db:"-" json:"lines"`
	Issues       []PmMaterialIssue `db:"-" json:"issues"`
	Remaining    float64           `db:"-" json:"remaining"` // مجموع الموافَق عليه غير المصروف
	Shortage     bool              `db:"-" json:"shortage"`  // سطر باقيه أكثر من رصيد المخزن كله
}

type PmMaterialSummary struct {
	Submitted  int     `json:"submitted"`  // بانتظار القرار
	ToIssue    int     `json:"toIssue"`    // موافَق عليها وبيها باقٍ للصرف
	Late       int     `json:"late"`       // فات موعد حاجتها وبعدها ناقصة
	Shortage   int     `json:"shortage"`   // باقيها أكثر من الرصيد
	Unreceived int     `json:"unreceived"` // دفعات بلا تأكيد استلام
	Cost       float64 `json:"cost"`       // كلفة المواد المصروفة (الدفعات الفعّالة)
}

type PmMaterials struct {
	Requests []PmMaterialRequest `json:"requests"`
	Summary  PmMaterialSummary   `json:"summary"`
}

func pmMaterialCode(a string) string { return `'MR-' || lpad(` + a + `.seq::text, 3, '0')` }

// pmMaterialIssued المصروف الفعّال لسطر الطلب (alias l).
const pmMaterialIssued = `COALESCE((SELECT sum(il.qty) FROM "PmMaterialIssueLine" il JOIN "PmMaterialIssue" mi ON mi.id=il."issueId"
	WHERE il."lineId"=l.id AND mi."voidedAt" IS NULL), 0)`

// MaterialRequests طلبات مواد مشروع (projectID) أو كل المشاريع المفتوحة للمخزن (projectID فارغ):
// صفحة المخزن تعرض الطلبات بانتظار القرار أو الصرف، وتحتها المغلقة حديثاً (آخر 30 يوماً).
func (s *PmService) MaterialRequests(projectID string) (*PmMaterials, error) {
	where := `r."projectId"=$1 ORDER BY r.status IN ('submitted','approved') DESC, r.seq DESC`
	if projectID == "" {
		where = `$1::text IS NULL AND p."archivedAt" IS NULL AND (r.status IN ('submitted','approved') OR COALESCE(r."closedAt", r."createdAt") > now() - interval '30 days')
			ORDER BY r.status IN ('submitted','approved') DESC, r."neededBy", p.name, r.seq`
	} else {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
	}
	var arg any
	if projectID != "" {
		arg = projectID
	}
	out := &PmMaterials{Requests: []PmMaterialRequest{}}
	if err := s.db.Select(&out.Requests, `SELECT r.id, r."projectId", p.name AS "projectName", p.code AS "projectCode", `+pmMaterialCode("r")+` AS code,
		to_char(r."neededBy",'YYYY-MM-DD') AS "neededBy", (r."neededBy" - $2::date) AS "daysLeft", r.note, r.status,
		to_char(r."decidedOn",'YYYY-MM-DD') AS "decidedOn", d.name AS "decidedByName", r."decisionNote", r."closedAt", r."closeNote",
		e.name AS "createdByName", r."createdAt"
		FROM "PmMaterialRequest" r JOIN "PmProject" p ON p.id=r."projectId" JOIN "Employee" e ON e.id=r."createdById"
		LEFT JOIN "Employee" d ON d.id=r."decidedById"
		WHERE `+where, arg, s.Today()); err != nil {
		return nil, err
	}
	if len(out.Requests) == 0 {
		return out, nil
	}
	ids := make([]string, len(out.Requests))
	for i, r := range out.Requests {
		ids[i] = r.ID
	}
	var lines []PmMaterialLine
	if err := s.db.Select(&lines, `SELECT l.id, l."requestId", l."productId", pr.name AS product, pr."modelName", pr.unit,
		l.qty::float8 AS qty, l."approvedQty"::float8 AS "approvedQty", `+pmMaterialIssued+`::float8 AS "issuedQty",
		COALESCE((SELECT sum(m.qty) FROM "StockMove" m WHERE m."productId"=l."productId"), 0)::float8 AS stock, l.note
		FROM "PmMaterialRequestLine" l JOIN "Product" pr ON pr.id=l."productId"
		WHERE l."requestId" = ANY($1) ORDER BY pr.name`, pq.Array(ids)); err != nil {
		return nil, err
	}
	var issues []PmMaterialIssue
	if err := s.db.Select(&issues, `SELECT mi.id, mi."requestId", `+pmMaterialCode("r")+` || '/' || mi.seq AS code, lo.name AS location,
		to_char(mi."issuedOn",'YYYY-MM-DD') AS "issuedOn", c.amount::float8 AS cost,
		to_char(mi."receivedOn",'YYYY-MM-DD') AS "receivedOn", mi."receivedBy",
		CASE WHEN mi."receivedOn" IS NULL AND mi."voidedAt" IS NULL THEN ($2::date - mi."issuedOn") END AS "waitDays",
		e.name AS "createdByName", mi."voidedAt", mi."voidReason"
		FROM "PmMaterialIssue" mi JOIN "PmMaterialRequest" r ON r.id=mi."requestId" JOIN "StockLocation" lo ON lo.id=mi."locationId"
		JOIN "Employee" e ON e.id=mi."createdById" LEFT JOIN "PmCost" c ON c.id=mi."costId"
		WHERE mi."requestId" = ANY($1) ORDER BY mi."voidedAt" IS NOT NULL, mi.seq DESC`, pq.Array(ids), s.Today()); err != nil {
		return nil, err
	}
	var ilines []PmMaterialIssueLine
	if err := s.db.Select(&ilines, `SELECT il."issueId", il."lineId", pr.name AS product, pr.unit, il.qty::float8 AS qty, il."unitCost"::float8 AS "unitCost"
		FROM "PmMaterialIssueLine" il JOIN "PmMaterialIssue" mi ON mi.id=il."issueId" JOIN "PmMaterialRequestLine" l ON l.id=il."lineId"
		JOIN "Product" pr ON pr.id=l."productId" WHERE mi."requestId" = ANY($1) ORDER BY pr.name`, pq.Array(ids)); err != nil {
		return nil, err
	}
	byIssue := map[string][]PmMaterialIssueLine{}
	for _, il := range ilines {
		byIssue[il.IssueID] = append(byIssue[il.IssueID], il)
	}
	byReq := map[string][]PmMaterialIssue{}
	for _, mi := range issues {
		mi.Lines = byIssue[mi.ID]
		if mi.Lines == nil {
			mi.Lines = []PmMaterialIssueLine{}
		}
		byReq[mi.RequestID] = append(byReq[mi.RequestID], mi)
	}
	linesBy := map[string][]PmMaterialLine{}
	for _, l := range lines {
		linesBy[l.RequestID] = append(linesBy[l.RequestID], l)
	}
	sm := &out.Summary
	for i := range out.Requests {
		r := &out.Requests[i]
		r.Lines, r.Issues = linesBy[r.ID], byReq[r.ID]
		if r.Lines == nil {
			r.Lines = []PmMaterialLine{}
		}
		if r.Issues == nil {
			r.Issues = []PmMaterialIssue{}
		}
		for _, l := range r.Lines {
			if r.Status == "approved" && l.ApprovedQty != nil {
				left := math.Max(*l.ApprovedQty-l.IssuedQty, 0)
				r.Remaining += left
				if left > 0 && left > l.Stock {
					r.Shortage = true
				}
			}
		}
		for _, mi := range r.Issues {
			if mi.VoidedAt != nil {
				continue
			}
			if mi.Cost != nil {
				sm.Cost += *mi.Cost
			}
			if mi.ReceivedOn == nil {
				sm.Unreceived++
			}
		}
		switch r.Status {
		case "submitted":
			sm.Submitted++
		case "approved":
			if r.Remaining > 0 {
				sm.ToIssue++
				if r.DaysLeft < 0 {
					sm.Late++
				}
				if r.Shortage {
					sm.Shortage++
				}
			}
		}
	}
	return out, nil
}

// PmMaterialProduct مادة من الكتالوج ويا رصيدها الكلي ورصيد كل موقع (لاختيار المادة والموقع).
type PmMaterialProduct struct {
	ID    string             `db:"id" json:"id"`
	Name  string             `db:"name" json:"name"`
	Model *string            `db:"modelName" json:"model"`
	Unit  *string            `db:"unit" json:"unit"`
	Stock float64            `db:"stock" json:"stock"`
	ByLoc map[string]float64 `db:"-" json:"byLocation"`
}

type PmMaterialCatalog struct {
	Products  []PmMaterialProduct `json:"products"`
	Locations []struct {
		ID   string `db:"id" json:"id"`
		Name string `db:"name" json:"name"`
	} `json:"locations"`
}

// MaterialCatalog كتالوج المواد ويا الرصيد، والمواقع الفعّالة.
func (s *PmService) MaterialCatalog() (*PmMaterialCatalog, error) {
	out := &PmMaterialCatalog{Products: []PmMaterialProduct{}}
	if err := s.db.Select(&out.Products, `SELECT p.id, p.name, p."modelName", p.unit,
		COALESCE((SELECT sum(m.qty) FROM "StockMove" m WHERE m."productId"=p.id), 0)::float8 AS stock
		FROM "Product" p ORDER BY p.name LIMIT 5000`); err != nil {
		return nil, err
	}
	var bal []struct {
		P   string  `db:"productId"`
		L   string  `db:"locationId"`
		Qty float64 `db:"qty"`
	}
	if err := s.db.Select(&bal, `SELECT "productId", "locationId", sum(qty)::float8 AS qty FROM "StockMove" GROUP BY 1, 2 HAVING sum(qty) <> 0`); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i := range out.Products {
		idx[out.Products[i].ID] = i
		out.Products[i].ByLoc = map[string]float64{}
	}
	for _, b := range bal {
		if i, ok := idx[b.P]; ok {
			out.Products[i].ByLoc[b.L] = b.Qty
		}
	}
	if err := s.db.Select(&out.Locations, `SELECT id, name FROM "StockLocation" WHERE active ORDER BY "createdAt", name`); err != nil {
		return nil, err
	}
	return out, nil
}

func checkQty(q float64) bool { return q > 0 && q < 1e10 && math.Abs(q*100-math.Round(q*100)) < 1e-6 }

type PmMaterialLineInput struct {
	ProductID string  `json:"productId"`
	Qty       float64 `json:"qty"`
	Note      *string `json:"note"`
}

type PmMaterialRequestInput struct {
	NeededBy string                `json:"neededBy"`
	Note     *string               `json:"note"`
	Lines    []PmMaterialLineInput `json:"lines"`
}

// AddMaterialRequest طلب مواد جديد من الموقع.
func (s *PmService) AddMaterialRequest(actor, projectID string, in PmMaterialRequestInput) (string, error) {
	in.Note = trim(in.Note)
	d, err := pdate(&in.NeededBy, "موعد الحاجة")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد موعد الحاجة")
	case d.Before(s.Today()):
		return "", PmUserErr("موعد الحاجة قد فات")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظة أطول من 500 حرف")
	case len(in.Lines) == 0:
		return "", PmUserErr("أضف مادة واحدة على الأقل")
	case len(in.Lines) > 100:
		return "", PmUserErr("الطلب الواحد حتى 100 مادة")
	}
	seen := map[string]bool{}
	for i := range in.Lines {
		l := &in.Lines[i]
		l.Note = trim(l.Note)
		switch {
		case l.ProductID == "":
			return "", PmUserErr("اختر المادة")
		case seen[l.ProductID]:
			return "", PmUserErr("المادة مكررة بالطلب؛ اجمع الكمية بسطر واحد")
		case !checkQty(l.Qty):
			return "", PmUserErr("الكمية أكبر من صفر وبمنزلتين عشريتين كحد أقصى")
		case l.Note != nil && runes(*l.Note) > 200:
			return "", PmUserErr("ملاحظة السطر أطول من 200 حرف")
		}
		seen[l.ProductID] = true
	}
	var id string
	err = s.tx(projectID, actor, "material.request", fmt.Sprintf("طلب %d مادة قبل %s", len(in.Lines), d.Format("2006-01-02")), func(tx *sqlx.Tx) error {
		if err := tx.Get(&id, `INSERT INTO "PmMaterialRequest" ("projectId", seq, "neededBy", note, "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmMaterialRequest" WHERE "projectId"=$1), $2, $3, $4) RETURNING id`,
			projectID, d, in.Note, actor); err != nil {
			return err
		}
		for _, l := range in.Lines {
			if _, err := tx.Exec(`INSERT INTO "PmMaterialRequestLine" ("requestId", "productId", qty, note) VALUES ($1,$2,$3,$4)`, id, l.ProductID, l.Qty, l.Note); err != nil {
				if strings.Contains(err.Error(), "foreign key") {
					return PmUserErr("إحدى المواد غير موجودة بالكتالوج")
				}
				return err
			}
		}
		return nil
	})
	return id, err
}

type pmMaterialRef struct {
	ID      string `db:"id"`
	Project string `db:"projectId"`
	Code    string `db:"code"`
	Status  string `db:"status"`
	PCode   string `db:"pcode"`
}

// lockMaterial يقفل الطلب داخل المعاملة ويرجّع حالته.
func lockMaterial(tx *sqlx.Tx, id string) (pmMaterialRef, error) {
	var r pmMaterialRef
	if err := tx.Get(&r, `SELECT r.id, r."projectId", `+pmMaterialCode("r")+` AS code, r.status, p.code AS pcode
		FROM "PmMaterialRequest" r JOIN "PmProject" p ON p.id=r."projectId" WHERE r.id=$1 FOR UPDATE OF r`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

func (s *PmService) materialRef(id string) (pmMaterialRef, error) {
	var r pmMaterialRef
	if err := s.db.Get(&r, `SELECT r.id, r."projectId", `+pmMaterialCode("r")+` AS code, r.status, p.code AS pcode
		FROM "PmMaterialRequest" r JOIN "PmProject" p ON p.id=r."projectId" WHERE r.id=$1`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmMaterialDecision struct {
	Decision string  `json:"decision"` // approved | rejected
	Note     *string `json:"note"`
	Lines    []struct {
		LineID      string  `json:"lineId"`
		ApprovedQty float64 `json:"approvedQty"`
	} `json:"lines"` // السطور اللي ما تنذكر تنوافق بكميتها المطلوبة
}

// DecideMaterialRequest قرار المخزن: موافقة سطر سطر (صفر = رفض السطر) أو رفض الطلب كله بسبب.
func (s *PmService) DecideMaterialRequest(actor, id string, in PmMaterialDecision) error {
	in.Note = trim(in.Note)
	switch {
	case in.Decision != "approved" && in.Decision != "rejected":
		return PmUserErr("القرار: موافقة أو رفض")
	case in.Decision == "rejected" && (in.Note == nil || runes(*in.Note) < 3):
		return PmUserErr("اكتب سبب الرفض")
	case in.Note != nil && runes(*in.Note) > 500:
		return PmUserErr("الملاحظة أطول من 500 حرف")
	}
	r, err := s.materialRef(id)
	if err != nil {
		return err
	}
	word := map[string]string{"approved": " وافق عليه المخزن", "rejected": " رُفض"}[in.Decision]
	return s.tx(r.Project, actor, "material.decide", r.Code+word, func(tx *sqlx.Tx) error {
		r, err := lockMaterial(tx, id)
		if err != nil {
			return err
		}
		if r.Status != "submitted" {
			return PmUserErr("القرار لطلب بانتظار القرار فقط")
		}
		if in.Decision == "approved" {
			var lines []struct {
				ID  string  `db:"id"`
				Qty float64 `db:"qty"`
			}
			if err := tx.Select(&lines, `SELECT id, qty::float8 AS qty FROM "PmMaterialRequestLine" WHERE "requestId"=$1`, id); err != nil {
				return err
			}
			want := map[string]float64{}
			for _, l := range lines {
				want[l.ID] = l.Qty
			}
			for _, x := range in.Lines {
				if _, ok := want[x.LineID]; !ok {
					return PmUserErr("سطر ليس من هذا الطلب")
				}
				if x.ApprovedQty != 0 && !checkQty(x.ApprovedQty) {
					return PmUserErr("الكمية الموافَق عليها صفر أو أكبر، بمنزلتين عشريتين كحد أقصى")
				}
				want[x.LineID] = x.ApprovedQty
			}
			some := false
			for lid, q := range want {
				if q > 0 {
					some = true
				}
				if _, err := tx.Exec(`UPDATE "PmMaterialRequestLine" SET "approvedQty"=$2 WHERE id=$1`, lid, q); err != nil {
					return err
				}
			}
			if !some {
				return PmUserErr("كل السطور صفر؛ ارفض الطلب بسبب بدلاً من ذلك")
			}
		}
		_, err = tx.Exec(`UPDATE "PmMaterialRequest" SET status=$2, "decidedById"=$3, "decidedOn"=$4, "decisionNote"=$5 WHERE id=$1`,
			id, in.Decision, actor, s.Today(), in.Note)
		return err
	})
}

type PmMaterialIssueInput struct {
	LocationID string `json:"locationId"`
	IssuedOn   string `json:"issuedOn"`
	Lines      []struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	} `json:"lines"`
}

// IssueMaterials يصرف دفعة من موقع مخزن لطلب موافَق عليه: حركة «صرف لمشروع» لكل سطر، وكلفة الدفعة
// مصروف مواد على المشروع. ينغلق الطلب تلقائياً لما ينصرف كل الموافَق عليه.
func (s *PmService) IssueMaterials(actor, id string, in PmMaterialIssueInput) (string, error) {
	d, err := pdate(&in.IssuedOn, "تاريخ الصرف")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الصرف")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الصرف في المستقبل")
	case in.LocationID == "":
		return "", PmUserErr("اختر موقع المخزن")
	case len(in.Lines) == 0:
		return "", PmUserErr("حدّد كمية مادة واحدة على الأقل")
	}
	r, err := s.materialRef(id)
	if err != nil {
		return "", err
	}
	var issueID string
	err = s.tx(r.Project, actor, "material.issue", r.Code+" صرف دفعة", func(tx *sqlx.Tx) error {
		r, err := lockMaterial(tx, id)
		if err != nil {
			return err
		}
		if r.Status != "approved" {
			return PmUserErr("الصرف لطلب موافَق عليه وغير مغلق فقط")
		}
		var loc struct {
			Name   string `db:"name"`
			Active bool   `db:"active"`
		}
		if err := tx.Get(&loc, `SELECT name, active FROM "StockLocation" WHERE id=$1`, in.LocationID); err != nil {
			return PmUserErr("موقع المخزن غير موجود")
		}
		if !loc.Active {
			return PmUserErr("موقع المخزن موقوف")
		}
		var lines []pmIssueLineRow
		if err := tx.Select(&lines, `SELECT l.id, l."productId", pr.name, l."approvedQty"::float8 AS "approvedQty", `+pmMaterialIssued+`::float8 AS issued,
			COALESCE((SELECT round(sum(m.qty * m."unitCost") / NULLIF(sum(m.qty), 0)) FROM "StockMove" m
				WHERE m."productId"=l."productId" AND m.kind='receive' AND m."unitCost" IS NOT NULL),
				NULLIF(round(pr."wholesalePrice"), 0))::float8 AS cost
			FROM "PmMaterialRequestLine" l JOIN "Product" pr ON pr.id=l."productId" WHERE l."requestId"=$1`, id); err != nil {
			return err
		}
		byID := map[string]pmIssueLineRow{}
		for _, l := range lines {
			byID[l.ID] = l
		}
		var seq int
		if err := tx.Get(&seq, `SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmMaterialIssue" WHERE "requestId"=$1`, id); err != nil {
			return err
		}
		if err := tx.Get(&issueID, `INSERT INTO "PmMaterialIssue" ("requestId", seq, "locationId", "issuedOn", "createdById") VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			id, seq, in.LocationID, d, actor); err != nil {
			return err
		}
		ref := fmt.Sprintf("%s · %s/%d", r.PCode, r.Code, seq)
		total, seen, n := 0.0, map[string]bool{}, 0
		for _, x := range in.Lines {
			if x.Qty == 0 {
				continue
			}
			l, ok := byID[x.LineID]
			switch {
			case !ok:
				return PmUserErr("سطر ليس من هذا الطلب")
			case seen[x.LineID]:
				return PmUserErr("السطر مكرر بالدفعة")
			case !checkQty(x.Qty):
				return PmUserErr("الكمية أكبر من صفر وبمنزلتين عشريتين كحد أقصى")
			case l.Approved == nil || x.Qty > *l.Approved-l.Issued+1e-9:
				return PmUserErr(fmt.Sprintf("%s: الكمية أكبر من الباقي الموافَق عليه (%s)", l.Name, trimQty(math.Max(0, ptrF(l.Approved)-l.Issued))))
			}
			seen[x.LineID] = true
			n++
			var moveID string
			if err := tx.Get(&moveID, `INSERT INTO "StockMove" ("productId", "locationId", qty, kind, target, ref, "byId")
				VALUES ($1, $2, $3, 'issue', 'project', $4, $5) RETURNING id`, l.Product, in.LocationID, -x.Qty, ref, actor); err != nil {
				var pe *pq.Error
				if errors.As(err, &pe) && pe.Code == "P0001" {
					return PmUserErr(l.Name + ": " + pe.Message + " (" + loc.Name + ")")
				}
				return err
			}
			if l.Cost != nil {
				total += math.Round(x.Qty * *l.Cost)
			}
			if _, err := tx.Exec(`INSERT INTO "PmMaterialIssueLine" ("issueId", "lineId", qty, "unitCost", "moveId") VALUES ($1,$2,$3,$4,$5)`,
				issueID, x.LineID, x.Qty, l.Cost, moveID); err != nil {
				return err
			}
		}
		if n == 0 {
			return PmUserErr("حدّد كمية مادة واحدة على الأقل")
		}
		if total > 0 {
			var cid string
			if err := tx.Get(&cid, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById")
				VALUES ($1,$2,'material',$3,$4,$5,$6) RETURNING id`, r.Project, d, "مواد من المخزن "+r.Code+"/"+fmt.Sprint(seq), total, "المخزن: "+loc.Name, actor); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE "PmMaterialIssue" SET "costId"=$2 WHERE id=$1`, issueID, cid); err != nil {
				return err
			}
		}
		return closeIfDone(tx, id, actor)
	})
	return issueID, err
}

type pmIssueLineRow struct {
	ID       string   `db:"id"`
	Product  string   `db:"productId"`
	Name     string   `db:"name"`
	Approved *float64 `db:"approvedQty"`
	Issued   float64  `db:"issued"`
	Cost     *float64 `db:"cost"` // كلفة الوحدة: متوسط الاستلام بكلفة، أو سعر الجملة
}

func ptrF(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// closeIfDone يغلق الطلب تلقائياً إذا انصرف كل الموافَق عليه.
func closeIfDone(tx *sqlx.Tx, id, actor string) error {
	var left bool
	if err := tx.Get(&left, `SELECT EXISTS (SELECT 1 FROM "PmMaterialRequestLine" l WHERE l."requestId"=$1 AND COALESCE(l."approvedQty", 0) > `+pmMaterialIssued+`)`, id); err != nil {
		return err
	}
	if left {
		return nil
	}
	_, err := tx.Exec(`UPDATE "PmMaterialRequest" SET status='closed', "closedAt"=now(), "closedById"=$2 WHERE id=$1 AND status='approved'`, id, actor)
	return err
}

type pmIssueRef struct {
	Project  string    `db:"projectId"`
	Request  string    `db:"requestId"`
	Code     string    `db:"code"`
	IssuedOn time.Time `db:"issuedOn"`
	Received bool      `db:"received"`
}

func (s *PmService) issueRef(id string) (pmIssueRef, error) {
	var r pmIssueRef
	if err := s.db.Get(&r, `SELECT q."projectId", mi."requestId", `+pmMaterialCode("q")+` || '/' || mi.seq AS code, mi."issuedOn", mi."receivedOn" IS NOT NULL AS received
		FROM "PmMaterialIssue" mi JOIN "PmMaterialRequest" q ON q.id=mi."requestId" WHERE mi.id=$1 AND mi."voidedAt" IS NULL`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmMaterialReceipt struct {
	ReceivedOn string  `json:"receivedOn"`
	ReceivedBy *string `json:"receivedBy"`
}

// ReceiveMaterials يؤكد استلام الموقع لدفعة.
func (s *PmService) ReceiveMaterials(actor, id string, in PmMaterialReceipt) error {
	in.ReceivedBy = trim(in.ReceivedBy)
	d, err := pdate(&in.ReceivedOn, "تاريخ الاستلام")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("حدّد تاريخ الاستلام")
	case d.After(s.Today()):
		return PmUserErr("تاريخ الاستلام في المستقبل")
	case in.ReceivedBy == nil || runes(*in.ReceivedBy) < 2:
		return PmUserErr("اكتب اسم المستلم بالموقع")
	case runes(*in.ReceivedBy) > 120:
		return PmUserErr("اسم المستلم أطول من 120 حرفاً")
	}
	r, err := s.issueRef(id)
	switch {
	case err != nil:
		return err
	case r.Received:
		return PmUserErr("الاستلام مؤكد مسبقاً")
	case d.Before(r.IssuedOn):
		return PmUserErr("تاريخ الاستلام قبل تاريخ الصرف")
	}
	return s.tx(r.Project, actor, "material.receive", r.Code+" استلمها الموقع", func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmMaterialIssue" SET "receivedOn"=$2, "receivedBy"=$3 WHERE id=$1 AND "receivedOn" IS NULL AND "voidedAt" IS NULL`, id, d, in.ReceivedBy)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("الاستلام مؤكد مسبقاً")
		}
		return nil
	})
}

// VoidMaterialIssue يلغي دفعة قبل استلامها: حركة إرجاع لنفس موقع المخزن لكل سطر، وتنلغي كلفتها،
// والطلب المغلق تلقائياً يرجع مفتوحاً.
func (s *PmService) VoidMaterialIssue(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	r, err := s.issueRef(id)
	if err != nil {
		return PmUserErr("الدفعة ملغاة مسبقاً")
	}
	if r.Received {
		return PmUserErr("الموقع استلم الدفعة؛ أرجع المواد للمخزن بحركة إرجاع بدلاً من الإلغاء")
	}
	return s.tx(r.Project, actor, "material.issue_void", r.Code+": "+reason, func(tx *sqlx.Tx) error {
		if _, err := lockMaterial(tx, r.Request); err != nil {
			return err
		}
		var mi struct {
			Location string  `db:"locationId"`
			CostID   *string `db:"costId"`
		}
		if err := tx.Get(&mi, `SELECT "locationId", "costId" FROM "PmMaterialIssue" WHERE id=$1 AND "voidedAt" IS NULL AND "receivedOn" IS NULL FOR UPDATE`, id); err != nil {
			return PmUserErr("الدفعة ملغاة أو مستلمة")
		}
		var lines []struct {
			ID      string  `db:"id"`
			Product string  `db:"productId"`
			Qty     float64 `db:"qty"`
		}
		if err := tx.Select(&lines, `SELECT il.id, l."productId", il.qty::float8 AS qty FROM "PmMaterialIssueLine" il
			JOIN "PmMaterialRequestLine" l ON l.id=il."lineId" WHERE il."issueId"=$1`, id); err != nil {
			return err
		}
		for _, l := range lines {
			var mv string
			if err := tx.Get(&mv, `INSERT INTO "StockMove" ("productId", "locationId", qty, kind, ref, reason, "byId")
				VALUES ($1,$2,$3,'return',$4,$5,$6) RETURNING id`, l.Product, mi.Location, l.Qty, "إلغاء صرف "+r.Code, reason, actor); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE "PmMaterialIssueLine" SET "returnMoveId"=$2 WHERE id=$1`, l.ID, mv); err != nil {
				return err
			}
		}
		if mi.CostID != nil {
			if _, err := tx.Exec(`UPDATE "PmCost" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`,
				*mi.CostID, actor, "إلغاء صرف "+r.Code+": "+reason); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE "PmMaterialIssue" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1`, id, actor, reason); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE "PmMaterialRequest" SET status='approved', "closedAt"=NULL, "closedById"=NULL, "closeNote"=NULL
			WHERE id=$1 AND status='closed' AND "closeNote" IS NULL`, r.Request)
		return err
	})
}

// CancelMaterialRequest يلغي طلباً ما انصرف منه شي (بسبب).
func (s *PmService) CancelMaterialRequest(actor, id, reason string) error {
	return s.endMaterial(actor, id, reason, "cancelled")
}

// CloseMaterialRequest يغلق طلباً موافَقاً عليه انصرف بعضه والباقي ما عاد مطلوباً (بسبب).
func (s *PmService) CloseMaterialRequest(actor, id, reason string) error {
	return s.endMaterial(actor, id, reason, "closed")
}

func (s *PmService) endMaterial(actor, id, reason, to string) error {
	reason = strings.TrimSpace(reason)
	switch {
	case runes(reason) < 3:
		return PmUserErr("اكتب السبب")
	case runes(reason) > 500:
		return PmUserErr("السبب أطول من 500 حرف")
	}
	r, err := s.materialRef(id)
	if err != nil {
		return err
	}
	action := map[string]string{"cancelled": "material.cancel", "closed": "material.close"}[to]
	return s.tx(r.Project, actor, action, r.Code+": "+reason, func(tx *sqlx.Tx) error {
		r, err := lockMaterial(tx, id)
		if err != nil {
			return err
		}
		var issued bool
		if err := tx.Get(&issued, `SELECT EXISTS (SELECT 1 FROM "PmMaterialIssue" WHERE "requestId"=$1 AND "voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		switch {
		case to == "cancelled" && r.Status != "submitted" && r.Status != "approved":
			return PmUserErr("الإلغاء لطلب مفتوح فقط")
		case to == "cancelled" && issued:
			return PmUserErr("انصرف من الطلب؛ أغلقه بدلاً من الإلغاء")
		case to == "closed" && r.Status != "approved":
			return PmUserErr("الإغلاق لطلب موافَق عليه فقط")
		case to == "closed" && !issued:
			return PmUserErr("لم يُصرف شيء من الطلب؛ ألغه بدلاً من الإغلاق")
		}
		_, err = tx.Exec(`UPDATE "PmMaterialRequest" SET status=$2, "closedAt"=now(), "closedById"=$3, "closeNote"=$4 WHERE id=$1`, id, to, actor, reason)
		return err
	})
}

// materialAlerts إنذارات طلبات المواد للوحة المشروع.
func materialAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Late    int `db:"late"`
		Waiting int `db:"waiting"`
		Unrecvd int `db:"unrecvd"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		(SELECT count(*) FROM "PmMaterialRequest" r WHERE r."projectId"=$1 AND r.status IN ('submitted','approved') AND r."neededBy" < $2::date
			AND (r.status='submitted' OR EXISTS (SELECT 1 FROM "PmMaterialRequestLine" l WHERE l."requestId"=r.id AND COALESCE(l."approvedQty",0) > `+pmMaterialIssued+`))) AS late,
		(SELECT count(*) FROM "PmMaterialRequest" r WHERE r."projectId"=$1 AND r.status='submitted' AND r."neededBy" >= $2::date AND r."createdAt"::date < $2::date - $3::int) AS waiting,
		(SELECT count(*) FROM "PmMaterialIssue" mi JOIN "PmMaterialRequest" r ON r.id=mi."requestId"
			WHERE r."projectId"=$1 AND mi."voidedAt" IS NULL AND mi."receivedOn" IS NULL AND mi."issuedOn" < $2::date - $4::int) AS unrecvd`,
		pid, today, pmMaterialDecideDays, pmMaterialReceiveDays); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Late > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d طلب مواد فات موعد حاجته ولم يُصرف كاملاً", c.Late)})
	}
	if c.Waiting > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d طلب مواد بلا قرار من المخزن منذ أكثر من يومين", c.Waiting)})
	}
	if c.Unrecvd > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d دفعة مواد مصروفة لم يؤكد الموقع استلامها منذ أكثر من %d أيام", c.Unrecvd, pmMaterialReceiveDays)})
	}
	return out, nil
}
