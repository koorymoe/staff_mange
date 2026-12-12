package service

// ═══ 🧾 مركز القيادة ← أوامر الشراء من الموردين (الموجة الثانية، الوحدة ٣٢) ═══
// تكمّل حلقة المواد: نقص طلب مواد (أو حاجة المخزن) ← أمر شراء PO-001 لمورد من سجل المقاولين والموردين
// بالأسعار ← استلام على دفعات بموقع مخزن: كل سطر حركة «استلام» بالمخزن بسعر الأمر، فيصير متوسط كلفة
// الاستلام حقيقياً وتنحسب منه كلفة صرف المواد على المشاريع (فما تنكتب كلفة على المشروع هنا، حتى ما تنحسب
// مرتين). ينغلق الأمر تلقائياً لما تنستلم كل الكميات، أو يدوياً بسبب. إلغاء الاستلام بسبب = تسوية معاكسة
// بالمخزن (والحارس يمنعه إذا المادة انصرفت). ماكو حذف.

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

type PmPOLine struct {
	ID        string  `db:"id" json:"id"`
	OrderID   string  `db:"orderId" json:"-"`
	ProductID string  `db:"productId" json:"productId"`
	Product   string  `db:"product" json:"product"`
	Unit      *string `db:"unit" json:"unit"`
	Qty       float64 `db:"qty" json:"qty"`
	UnitPrice float64 `db:"unitPrice" json:"unitPrice"`
	Received  float64 `db:"received" json:"received"`
}

type PmPOReceiptLine struct {
	ReceiptID string  `db:"receiptId" json:"-"`
	Product   string  `db:"product" json:"product"`
	Qty       float64 `db:"qty" json:"qty"`
}

type PmPOReceipt struct {
	ID         string            `db:"id" json:"id"`
	OrderID    string            `db:"orderId" json:"-"`
	Code       string            `db:"code" json:"code"`
	Location   string            `db:"location" json:"location"`
	ReceivedOn string            `db:"receivedOn" json:"receivedOn"`
	Note       *string           `db:"note" json:"note"`
	CreatedBy  string            `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time        `db:"voidedAt" json:"voidedAt"`
	VoidReason *string           `db:"voidReason" json:"voidReason"`
	Lines      []PmPOReceiptLine `db:"-" json:"lines"`
}

type PmPurchaseOrder struct {
	ID          string        `db:"id" json:"id"`
	Code        string        `db:"code" json:"code"`
	PartyID     string        `db:"partyId" json:"partyId"`
	Party       string        `db:"party" json:"party"`
	PartyPhone  *string       `db:"partyPhone" json:"partyPhone"`
	ProjectID   *string       `db:"projectId" json:"projectId"`
	ProjectName *string       `db:"projectName" json:"projectName"`
	RequestID   *string       `db:"requestId" json:"requestId"`
	RequestCode *string       `db:"requestCode" json:"requestCode"`
	LocationID  string        `db:"locationId" json:"locationId"`
	Location    string        `db:"location" json:"location"`
	OrderedOn   string        `db:"orderedOn" json:"orderedOn"`
	ExpectedOn  *string       `db:"expectedOn" json:"expectedOn"`
	LateDays    *int          `db:"lateDays" json:"lateDays"` // فات موعد الوصول وما اكتمل
	Note        *string       `db:"note" json:"note"`
	Status      string        `db:"status" json:"status"`
	ClosedAt    *time.Time    `db:"closedAt" json:"closedAt"`
	CloseNote   *string       `db:"closeNote" json:"closeNote"`
	CreatedBy   string        `db:"createdByName" json:"createdByName"`
	Lines       []PmPOLine    `db:"-" json:"lines"`
	Receipts    []PmPOReceipt `db:"-" json:"receipts"`
	Total       float64       `db:"-" json:"total"`    // قيمة الأمر
	Received    float64       `db:"-" json:"received"` // قيمة المستلم
}

type PmPOSummary struct {
	Open     int     `json:"open"`     // أوامر قائمة
	Late     int     `json:"late"`     // فات موعد وصولها
	Pending  float64 `json:"pending"`  // قيمة الباقي غير المستلم بالأوامر القائمة
	Received float64 `json:"received"` // قيمة المستلم (بالأوامر المعروضة)
}

type PmPurchaseOrders struct {
	Orders  []PmPurchaseOrder `json:"orders"`
	Summary PmPOSummary       `json:"summary"`
}

func pmPOCode(a string) string { return `'PO-' || lpad(` + a + `.seq::text, 3, '0')` }

// pmPOReceived المستلم الفعّال لسطر أمر الشراء (alias l).
const pmPOReceived = `COALESCE((SELECT sum(rl.qty) FROM "PmPurchaseReceiptLine" rl JOIN "PmPurchaseReceipt" rc ON rc.id=rl."receiptId"
	WHERE rl."lineId"=l.id AND rc."voidedAt" IS NULL), 0)`

// PurchaseOrders أوامر الشراء: القائمة أولاً بالأقرب موعداً، وتحتها المغلقة خلال 60 يوماً. projectID
// يحصرها بمشروع.
func (s *PmService) PurchaseOrders(projectID string) (*PmPurchaseOrders, error) {
	out := &PmPurchaseOrders{Orders: []PmPurchaseOrder{}}
	if err := s.db.Select(&out.Orders, `SELECT o.id, `+pmPOCode("o")+` AS code, o."partyId", pa.name AS party, pa.phone AS "partyPhone",
		o."projectId", p.name AS "projectName", o."requestId", `+pmMaterialCode("r")+` AS "requestCode",
		o."locationId", lo.name AS location, to_char(o."orderedOn",'YYYY-MM-DD') AS "orderedOn", to_char(o."expectedOn",'YYYY-MM-DD') AS "expectedOn",
		CASE WHEN o.status='ordered' AND o."expectedOn" < $2::date THEN ($2::date - o."expectedOn") END AS "lateDays",
		o.note, o.status, o."closedAt", o."closeNote", e.name AS "createdByName"
		FROM "PmPurchaseOrder" o JOIN "PmParty" pa ON pa.id=o."partyId" JOIN "StockLocation" lo ON lo.id=o."locationId"
		JOIN "Employee" e ON e.id=o."createdById" LEFT JOIN "PmProject" p ON p.id=o."projectId" LEFT JOIN "PmMaterialRequest" r ON r.id=o."requestId"
		WHERE ($1::text IS NULL OR o."projectId"=$1) AND (o.status='ordered' OR COALESCE(o."closedAt", o."createdAt") > now() - interval '60 days')
		ORDER BY o.status='ordered' DESC, o."expectedOn" NULLS LAST, o.seq DESC`, nilIfEmpty(projectID), s.Today()); err != nil {
		return nil, err
	}
	if len(out.Orders) == 0 {
		return out, nil
	}
	ids := make([]string, len(out.Orders))
	for i, o := range out.Orders {
		ids[i] = o.ID
	}
	var lines []PmPOLine
	if err := s.db.Select(&lines, `SELECT l.id, l."orderId", l."productId", pr.name AS product, pr.unit, l.qty::float8 AS qty,
		l."unitPrice"::float8 AS "unitPrice", `+pmPOReceived+`::float8 AS received
		FROM "PmPurchaseOrderLine" l JOIN "Product" pr ON pr.id=l."productId" WHERE l."orderId" = ANY($1) ORDER BY pr.name`, pq.Array(ids)); err != nil {
		return nil, err
	}
	var recs []PmPOReceipt
	if err := s.db.Select(&recs, `SELECT rc.id, rc."orderId", `+pmPOCode("o")+` || '/' || rc.seq AS code, lo.name AS location,
		to_char(rc."receivedOn",'YYYY-MM-DD') AS "receivedOn", rc.note, e.name AS "createdByName", rc."voidedAt", rc."voidReason"
		FROM "PmPurchaseReceipt" rc JOIN "PmPurchaseOrder" o ON o.id=rc."orderId" JOIN "StockLocation" lo ON lo.id=rc."locationId"
		JOIN "Employee" e ON e.id=rc."createdById" WHERE rc."orderId" = ANY($1) ORDER BY rc."voidedAt" IS NOT NULL, rc.seq DESC`, pq.Array(ids)); err != nil {
		return nil, err
	}
	var rlines []PmPOReceiptLine
	if err := s.db.Select(&rlines, `SELECT rl."receiptId", pr.name AS product, rl.qty::float8 AS qty FROM "PmPurchaseReceiptLine" rl
		JOIN "PmPurchaseReceipt" rc ON rc.id=rl."receiptId" JOIN "PmPurchaseOrderLine" l ON l.id=rl."lineId" JOIN "Product" pr ON pr.id=l."productId"
		WHERE rc."orderId" = ANY($1) ORDER BY pr.name`, pq.Array(ids)); err != nil {
		return nil, err
	}
	byRec := map[string][]PmPOReceiptLine{}
	for _, x := range rlines {
		byRec[x.ReceiptID] = append(byRec[x.ReceiptID], x)
	}
	recBy := map[string][]PmPOReceipt{}
	for _, rc := range recs {
		rc.Lines = byRec[rc.ID]
		if rc.Lines == nil {
			rc.Lines = []PmPOReceiptLine{}
		}
		recBy[rc.OrderID] = append(recBy[rc.OrderID], rc)
	}
	lineBy := map[string][]PmPOLine{}
	for _, l := range lines {
		lineBy[l.OrderID] = append(lineBy[l.OrderID], l)
	}
	sm := &out.Summary
	for i := range out.Orders {
		o := &out.Orders[i]
		o.Lines, o.Receipts = lineBy[o.ID], recBy[o.ID]
		if o.Lines == nil {
			o.Lines = []PmPOLine{}
		}
		if o.Receipts == nil {
			o.Receipts = []PmPOReceipt{}
		}
		for _, l := range o.Lines {
			o.Total += math.Round(l.Qty * l.UnitPrice)
			o.Received += math.Round(l.Received * l.UnitPrice)
		}
		sm.Received += o.Received
		if o.Status == "ordered" {
			sm.Open++
			sm.Pending += math.Max(0, o.Total-o.Received)
			if o.LateDays != nil {
				sm.Late++
			}
		}
	}
	return out, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type PmPOLineInput struct {
	ProductID string  `json:"productId"`
	Qty       float64 `json:"qty"`
	UnitPrice float64 `json:"unitPrice"`
}

type PmPurchaseOrderInput struct {
	PartyID    string          `json:"partyId"`
	ProjectID  *string         `json:"projectId"`
	RequestID  *string         `json:"requestId"` // نقص طلب مواد (يحدّد المشروع)
	LocationID string          `json:"locationId"`
	OrderedOn  string          `json:"orderedOn"`
	ExpectedOn *string         `json:"expectedOn"`
	Note       *string         `json:"note"`
	Lines      []PmPOLineInput `json:"lines"`
}

// AddPurchaseOrder يسجّل أمر شراء لمورد.
func (s *PmService) AddPurchaseOrder(actor string, in PmPurchaseOrderInput) (string, error) {
	in.Note, in.ProjectID, in.RequestID = trim(in.Note), trim(in.ProjectID), trim(in.RequestID)
	od, err := pdate(&in.OrderedOn, "تاريخ الأمر")
	if err != nil {
		return "", err
	}
	ed, err := pdate(in.ExpectedOn, "موعد الوصول")
	switch {
	case err != nil:
		return "", err
	case in.PartyID == "":
		return "", PmUserErr("اختر المورد")
	case in.LocationID == "":
		return "", PmUserErr("اختر موقع المخزن للاستلام")
	case od == nil:
		return "", PmUserErr("حدّد تاريخ الأمر")
	case od.After(s.Today()):
		return "", PmUserErr("تاريخ الأمر في المستقبل")
	case ed != nil && ed.Before(*od):
		return "", PmUserErr("موعد الوصول قبل تاريخ الأمر")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظة أطول من 500 حرف")
	case len(in.Lines) == 0:
		return "", PmUserErr("أضف مادة واحدة على الأقل")
	case len(in.Lines) > 100:
		return "", PmUserErr("الأمر الواحد حتى 100 مادة")
	}
	seen := map[string]bool{}
	for _, l := range in.Lines {
		switch {
		case l.ProductID == "":
			return "", PmUserErr("اختر المادة")
		case seen[l.ProductID]:
			return "", PmUserErr("المادة مكررة بالأمر")
		case !checkQty(l.Qty):
			return "", PmUserErr("الكمية أكبر من صفر وبمنزلتين عشريتين كحد أقصى")
		case l.UnitPrice < 0 || l.UnitPrice != math.Trunc(l.UnitPrice) || l.UnitPrice > 1e12:
			return "", PmUserErr("سعر الوحدة بالدينار الكامل وبلا سالب")
		}
		seen[l.ProductID] = true
	}
	var pid string
	if in.RequestID != nil {
		r, err := s.materialRef(*in.RequestID)
		if err != nil {
			return "", PmUserErr("طلب المواد غير موجود")
		}
		if in.ProjectID != nil && *in.ProjectID != r.Project {
			return "", PmUserErr("طلب المواد ليس من هذا المشروع")
		}
		if r.Status != "submitted" && r.Status != "approved" {
			return "", PmUserErr("طلب المواد ليس مفتوحاً")
		}
		pid = r.Project
	} else if in.ProjectID != nil {
		pid = *in.ProjectID
	}
	var partyName string
	if err := s.db.Get(&partyName, `SELECT name FROM "PmParty" WHERE id=$1`, in.PartyID); err != nil {
		return "", PmUserErr("المورد غير موجود")
	}
	var id string
	err = s.tx(pid, actor, "purchase.order", fmt.Sprintf("أمر شراء من %s: %d مادة", partyName, len(in.Lines)), func(tx *sqlx.Tx) error {
		var party struct {
			Name     string `db:"name"`
			Archived bool   `db:"archived"`
		}
		if err := tx.Get(&party, `SELECT name, "archivedAt" IS NOT NULL AS archived FROM "PmParty" WHERE id=$1`, in.PartyID); err != nil {
			return PmUserErr("المورد غير موجود")
		}
		if party.Archived {
			return PmUserErr("المورد مؤرشف")
		}
		var active bool
		if err := tx.Get(&active, `SELECT active FROM "StockLocation" WHERE id=$1`, in.LocationID); err != nil {
			return PmUserErr("موقع المخزن غير موجود")
		}
		if !active {
			return PmUserErr("موقع المخزن موقوف")
		}
		// الترقيم عالمي: قفل استشاري يسلسل الأوامر المتزامنة.
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmPurchaseOrder.seq'))`); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "PmPurchaseOrder" (seq, "partyId", "projectId", "requestId", "locationId", "orderedOn", "expectedOn", note, "createdById")
			VALUES ((SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmPurchaseOrder"), $1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			in.PartyID, nilIfEmpty(pid), in.RequestID, in.LocationID, od, ed, in.Note, actor); err != nil {
			return err
		}
		for _, l := range in.Lines {
			if _, err := tx.Exec(`INSERT INTO "PmPurchaseOrderLine" ("orderId", "productId", qty, "unitPrice") VALUES ($1,$2,$3,$4)`, id, l.ProductID, l.Qty, l.UnitPrice); err != nil {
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

type pmPORef struct {
	ID      string    `db:"id"`
	Project *string   `db:"projectId"`
	Code    string    `db:"code"`
	Status  string    `db:"status"`
	Loc     string    `db:"locationId"`
	Ordered time.Time `db:"orderedOn"`
}

func (s *PmService) poRef(id string) (pmPORef, error) {
	var r pmPORef
	if err := s.db.Get(&r, `SELECT o.id, o."projectId", `+pmPOCode("o")+` AS code, o.status, o."locationId", o."orderedOn" FROM "PmPurchaseOrder" o WHERE o.id=$1`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

func lockPO(tx *sqlx.Tx, id string) (pmPORef, error) {
	var r pmPORef
	if err := tx.Get(&r, `SELECT o.id, o."projectId", `+pmPOCode("o")+` AS code, o.status, o."locationId", o."orderedOn" FROM "PmPurchaseOrder" o WHERE o.id=$1 FOR UPDATE`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmPOReceiveInput struct {
	ReceivedOn string  `json:"receivedOn"`
	LocationID string  `json:"locationId"` // فارغ = موقع الأمر
	Note       *string `json:"note"`
	Lines      []struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	} `json:"lines"`
}

// ReceivePurchase يستلم دفعة من المورد: حركة «استلام» بالمخزن لكل سطر بسعر الأمر. ينغلق الأمر
// تلقائياً لما تكتمل كل الكميات.
func (s *PmService) ReceivePurchase(actor, id string, in PmPOReceiveInput) (string, error) {
	in.Note = trim(in.Note)
	d, err := pdate(&in.ReceivedOn, "تاريخ الاستلام")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الاستلام")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الاستلام في المستقبل")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظة أطول من 500 حرف")
	}
	r, err := s.poRef(id)
	if err != nil {
		return "", err
	}
	var recID string
	err = s.tx(strOr(r.Project), actor, "purchase.receive", r.Code+" استلام دفعة", func(tx *sqlx.Tx) error {
		r, err := lockPO(tx, id)
		if err != nil {
			return err
		}
		switch {
		case r.Status != "ordered":
			return PmUserErr("الاستلام لأمر قائم فقط")
		case d.Before(r.Ordered):
			return PmUserErr("تاريخ الاستلام قبل تاريخ الأمر")
		}
		loc := in.LocationID
		if loc == "" {
			loc = r.Loc
		}
		var active bool
		if err := tx.Get(&active, `SELECT active FROM "StockLocation" WHERE id=$1`, loc); err != nil {
			return PmUserErr("موقع المخزن غير موجود")
		}
		if !active {
			return PmUserErr("موقع المخزن موقوف")
		}
		var lines []struct {
			ID       string  `db:"id"`
			Product  string  `db:"productId"`
			Name     string  `db:"name"`
			Qty      float64 `db:"qty"`
			Price    int64   `db:"unitPrice"`
			Received float64 `db:"received"`
		}
		if err := tx.Select(&lines, `SELECT l.id, l."productId", pr.name, l.qty::float8 AS qty, l."unitPrice"::bigint AS "unitPrice", `+pmPOReceived+`::float8 AS received
			FROM "PmPurchaseOrderLine" l JOIN "Product" pr ON pr.id=l."productId" WHERE l."orderId"=$1`, id); err != nil {
			return err
		}
		byID := map[string]int{}
		for i, l := range lines {
			byID[l.ID] = i
		}
		var seq int
		if err := tx.Get(&seq, `SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmPurchaseReceipt" WHERE "orderId"=$1`, id); err != nil {
			return err
		}
		if err := tx.Get(&recID, `INSERT INTO "PmPurchaseReceipt" ("orderId", seq, "locationId", "receivedOn", note, "createdById") VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			id, seq, loc, d, in.Note, actor); err != nil {
			return err
		}
		ref := fmt.Sprintf("%s/%d", r.Code, seq)
		n, seen := 0, map[string]bool{}
		for _, x := range in.Lines {
			if x.Qty == 0 {
				continue
			}
			i, ok := byID[x.LineID]
			switch {
			case !ok:
				return PmUserErr("سطر ليس من هذا الأمر")
			case seen[x.LineID]:
				return PmUserErr("السطر مكرر بالاستلام")
			case !checkQty(x.Qty):
				return PmUserErr("الكمية أكبر من صفر وبمنزلتين عشريتين كحد أقصى")
			case x.Qty > lines[i].Qty-lines[i].Received+1e-9:
				return PmUserErr(fmt.Sprintf("%s: الكمية أكبر من الباقي بالأمر (%s)", lines[i].Name, trimQty(math.Max(0, lines[i].Qty-lines[i].Received))))
			}
			seen[x.LineID] = true
			n++
			var mv string
			if err := tx.Get(&mv, `INSERT INTO "StockMove" ("productId", "locationId", qty, kind, ref, "unitCost", "byId") VALUES ($1,$2,$3,'receive',$4,$5,$6) RETURNING id`,
				lines[i].Product, loc, x.Qty, ref, lines[i].Price, actor); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO "PmPurchaseReceiptLine" ("receiptId", "lineId", qty, "moveId") VALUES ($1,$2,$3,$4)`, recID, x.LineID, x.Qty, mv); err != nil {
				return err
			}
		}
		if n == 0 {
			return PmUserErr("حدّد كمية مادة واحدة على الأقل")
		}
		var left bool
		if err := tx.Get(&left, `SELECT EXISTS (SELECT 1 FROM "PmPurchaseOrderLine" l WHERE l."orderId"=$1 AND l.qty > `+pmPOReceived+`)`, id); err != nil {
			return err
		}
		if !left {
			_, err := tx.Exec(`UPDATE "PmPurchaseOrder" SET status='closed', "closedAt"=now(), "closedById"=$2 WHERE id=$1`, id, actor)
			return err
		}
		return nil
	})
	return recID, err
}

// VoidPurchaseReceipt يلغي استلاماً انسجل غلط: تسوية معاكسة بالمخزن لكل سطر (والحارس يرفض إذا المادة
// انصرفت من الموقع)، والأمر المغلق تلقائياً يرجع قائماً.
func (s *PmService) VoidPurchaseReceipt(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var r struct {
		Order   string  `db:"orderId"`
		Project *string `db:"projectId"`
		Code    string  `db:"code"`
		Loc     string  `db:"locationId"`
	}
	if err := s.db.Get(&r, `SELECT rc."orderId", o."projectId", `+pmPOCode("o")+` || '/' || rc.seq AS code, rc."locationId"
		FROM "PmPurchaseReceipt" rc JOIN "PmPurchaseOrder" o ON o.id=rc."orderId" WHERE rc.id=$1 AND rc."voidedAt" IS NULL`, id); err != nil {
		return PmUserErr("الاستلام ملغى مسبقاً")
	}
	return s.tx(strOr(r.Project), actor, "purchase.receive_void", r.Code+": "+reason, func(tx *sqlx.Tx) error {
		if _, err := lockPO(tx, r.Order); err != nil {
			return err
		}
		var lines []struct {
			ID      string  `db:"id"`
			Product string  `db:"productId"`
			Name    string  `db:"name"`
			Qty     float64 `db:"qty"`
		}
		if err := tx.Select(&lines, `SELECT rl.id, l."productId", pr.name, rl.qty::float8 AS qty FROM "PmPurchaseReceiptLine" rl
			JOIN "PmPurchaseOrderLine" l ON l.id=rl."lineId" JOIN "Product" pr ON pr.id=l."productId" WHERE rl."receiptId"=$1`, id); err != nil {
			return err
		}
		for _, l := range lines {
			var mv string
			if err := tx.Get(&mv, `INSERT INTO "StockMove" ("productId", "locationId", qty, kind, ref, reason, "byId") VALUES ($1,$2,$3,'adjust',$4,$5,$6) RETURNING id`,
				l.Product, r.Loc, -l.Qty, "إلغاء استلام "+r.Code, "إلغاء استلام "+r.Code+": "+reason, actor); err != nil {
				var pe *pq.Error
				if errors.As(err, &pe) && pe.Code == "P0001" {
					return PmUserErr(l.Name + ": انصرف من المستلم؛ لا يُلغى الاستلام قبل إرجاعه للمخزن")
				}
				return err
			}
			if _, err := tx.Exec(`UPDATE "PmPurchaseReceiptLine" SET "reverseMoveId"=$2 WHERE id=$1`, l.ID, mv); err != nil {
				return err
			}
		}
		res, err := tx.Exec(`UPDATE "PmPurchaseReceipt" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if err := mustOne(res); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE "PmPurchaseOrder" SET status='ordered', "closedAt"=NULL, "closedById"=NULL WHERE id=$1 AND status='closed' AND "closeNote" IS NULL`, r.Order)
		return err
	})
}

// CancelPurchaseOrder يلغي أمراً ما انستلم منه شي (بسبب)؛ ClosePurchaseOrder يغلق أمراً انستلم بعضه
// والباقي ما راح يوصل (بسبب).
func (s *PmService) CancelPurchaseOrder(actor, id, reason string) error {
	return s.endPO(actor, id, reason, "cancelled")
}

func (s *PmService) ClosePurchaseOrder(actor, id, reason string) error {
	return s.endPO(actor, id, reason, "closed")
}

func (s *PmService) endPO(actor, id, reason, to string) error {
	reason = strings.TrimSpace(reason)
	switch {
	case runes(reason) < 3:
		return PmUserErr("اكتب السبب")
	case runes(reason) > 500:
		return PmUserErr("السبب أطول من 500 حرف")
	}
	r, err := s.poRef(id)
	if err != nil {
		return err
	}
	action := map[string]string{"cancelled": "purchase.cancel", "closed": "purchase.close"}[to]
	return s.tx(strOr(r.Project), actor, action, r.Code+": "+reason, func(tx *sqlx.Tx) error {
		r, err := lockPO(tx, id)
		if err != nil {
			return err
		}
		var got bool
		if err := tx.Get(&got, `SELECT EXISTS (SELECT 1 FROM "PmPurchaseReceipt" WHERE "orderId"=$1 AND "voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		switch {
		case r.Status != "ordered":
			return PmUserErr("الأمر ليس قائماً")
		case to == "cancelled" && got:
			return PmUserErr("انستلم من الأمر؛ أغلقه بدلاً من الإلغاء")
		case to == "closed" && !got:
			return PmUserErr("لم يُستلم شيء من الأمر؛ ألغه بدلاً من الإغلاق")
		}
		_, err = tx.Exec(`UPDATE "PmPurchaseOrder" SET status=$2, "closedAt"=now(), "closedById"=$3, "closeNote"=$4 WHERE id=$1`, id, to, actor, reason)
		return err
	})
}

// purchaseAlerts إنذار أوامر شراء المشروع اللي فات موعد وصولها.
func purchaseAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var late int
	if err := sqlx.Get(q, &late, `SELECT count(*) FROM "PmPurchaseOrder" WHERE "projectId"=$1 AND status='ordered' AND "expectedOn" < $2::date`, pid, today); err != nil {
		return nil, err
	}
	if late == 0 {
		return []pm.Alert{}, nil
	}
	return []pm.Alert{{Level: "warn", Text: fmt.Sprintf("%d أمر شراء للمشروع فات موعد وصوله ولم يكتمل", late)}}, nil
}
