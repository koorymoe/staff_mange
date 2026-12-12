package service

// ═══ 🧾 مركز القيادة ← فواتير الموردين ودفعاتهم (الموجة الثانية، الوحدة ٣٨ — اختيار دازاي) ═══
// فاتورة SI-001 من مورد أو مقاول بسجل المقاولين والموردين، برقم فاتورة المورد (ما تنسجل مرتين).
// ثلاث حالات:
//   - على أمر شراء: المفوتر على الأمر ما يتجاوز قيمة المستلم منه (مطابقة الأمر والاستلام والفاتورة)،
//     والكلفة على المشروع تجي من صرف المواد مو من الدفع (حتى ما تنحسب مرتين).
//   - على مشروع بفئة كلفة (نقل، تأجير معدات، خدمة...): كل دفعة تكتب كلفة فعلية على المشروع بنفس
//     المعاملة (نفس طريقة صرف مستخلص الباطن)، والباقي غير المدفوع يطلع بالتدفق النقدي المتوقع.
//   - عامة للشركة: بلا مشروع.
// الدفعة SP-001 (نقد، حوالة، صك برقمه) ما تتجاوز الباقي. أعمار الديون لكل مورد، ويا مستخلصات الباطن
// المعتمدة غير المصروفة (قراءة بس). إنذار للمشروع اللي عليه فواتير فات موعد دفعها. ماكو حذف: إلغاء بسبب.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

var pmPayMethods = []string{"cash", "transfer", "cheque"}

type PmSupplierPayment struct {
	ID         string     `db:"id" json:"id"`
	InvoiceID  string     `db:"invoiceId" json:"-"`
	Code       string     `db:"code" json:"code"`
	PaidOn     string     `db:"paidOn" json:"paidOn"`
	Amount     float64    `db:"amount" json:"amount"`
	Method     string     `db:"method" json:"method"`
	Reference  *string    `db:"reference" json:"reference"`
	Note       *string    `db:"note" json:"note"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

type PmSupplierInvoice struct {
	ID          string              `db:"id" json:"id"`
	Code        string              `db:"code" json:"code"`
	PartyID     string              `db:"partyId" json:"partyId"`
	Party       string              `db:"party" json:"party"`
	InvoiceNo   string              `db:"invoiceNo" json:"invoiceNo"`
	InvoiceDate string              `db:"invoiceDate" json:"invoiceDate"`
	DueDate     string              `db:"dueDate" json:"dueDate"`
	ProjectID   *string             `db:"projectId" json:"projectId"`
	ProjectName *string             `db:"projectName" json:"projectName"`
	POID        *string             `db:"purchaseOrderId" json:"purchaseOrderId"`
	POCode      *string             `db:"poCode" json:"poCode"`
	Category    *string             `db:"category" json:"category"`
	Description string              `db:"description" json:"description"`
	Amount      float64             `db:"amount" json:"amount"`
	Paid        float64             `db:"paid" json:"paid"`
	Balance     float64             `db:"balance" json:"balance"`
	LateDays    *int                `db:"lateDays" json:"lateDays"` // فات موعد الدفع وبعده باقي
	Note        *string             `db:"note" json:"note"`
	CreatedBy   string              `db:"createdByName" json:"createdByName"`
	VoidedAt    *time.Time          `db:"voidedAt" json:"voidedAt"`
	VoidReason  *string             `db:"voidReason" json:"voidReason"`
	Payments    []PmSupplierPayment `db:"-" json:"payments"`
}

// PmPayableAging أعمار المستحق لكل طرف: غير مستحق بعد، ومتأخر 1-30، 31-60، 61-90، أكثر من 90.
type PmPayableAging struct {
	PartyID   string  `db:"partyId" json:"partyId"`
	Party     string  `db:"party" json:"party"`
	Phone     *string `db:"phone" json:"phone"`
	NotDue    float64 `db:"notDue" json:"notDue"`
	D30       float64 `db:"d30" json:"d30"`
	D60       float64 `db:"d60" json:"d60"`
	D90       float64 `db:"d90" json:"d90"`
	Over90    float64 `db:"over90" json:"over90"`
	Total     float64 `db:"total" json:"total"`
	CertsDue  float64 `db:"certsDue" json:"certsDue"` // مستخلصات باطن معتمدة غير مصروفة
	Invoices  int     `db:"invoices" json:"invoices"`
	OldestDue *string `db:"oldestDue" json:"oldestDue"`
}

type PmPayableSummary struct {
	Open     float64 `db:"open" json:"open"`         // الباقي بكل الفواتير
	Overdue  float64 `db:"overdue" json:"overdue"`   // منه فات موعده
	Due7     float64 `db:"due7" json:"due7"`         // يستحق خلال 7 أيام
	PaidMon  float64 `db:"paidMon" json:"paidMon"`   // المدفوع هذا الشهر
	CertsDue float64 `db:"certsDue" json:"certsDue"` // مستخلصات باطن معتمدة غير مصروفة
}

// PmPOInvoiceable أمر شراء بيه مستلم ما انفوتر بعد.
type PmPOInvoiceable struct {
	ID        string  `db:"id" json:"id"`
	Code      string  `db:"code" json:"code"`
	PartyID   string  `db:"partyId" json:"partyId"`
	ProjectID *string `db:"projectId" json:"projectId"`
	Received  float64 `db:"received" json:"received"`
	Invoiced  float64 `db:"invoiced" json:"invoiced"`
}

type PmPayables struct {
	Invoices []PmSupplierInvoice `json:"invoices"`
	Aging    []PmPayableAging    `json:"aging"`
	Summary  PmPayableSummary    `json:"summary"`
	POs      []PmPOInvoiceable   `json:"pos"`
	Today    string              `json:"today"`
}

const pmSICode = `'SI-' || lpad(i.seq::text, 3, '0')`

// pmSIPaid المدفوع الفعّال لفاتورة (alias i).
const pmSIPaid = `COALESCE((SELECT sum(p.amount) FROM "PmSupplierPayment" p WHERE p."invoiceId"=i.id AND p."voidedAt" IS NULL), 0)`

// pmPOReceivedValue قيمة المستلم من أمر شراء بسعر الأمر (alias o).
const pmPOReceivedValue = `COALESCE((SELECT sum(rl.qty * l."unitPrice") FROM "PmPurchaseReceiptLine" rl
	JOIN "PmPurchaseReceipt" rc ON rc.id=rl."receiptId" JOIN "PmPurchaseOrderLine" l ON l.id=rl."lineId"
	WHERE l."orderId"=o.id AND rc."voidedAt" IS NULL), 0)`

// pmPOInvoiced المفوتر على أمر شراء (alias o).
const pmPOInvoiced = `COALESCE((SELECT sum(x.amount) FROM "PmSupplierInvoice" x WHERE x."purchaseOrderId"=o.id AND x."voidedAt" IS NULL), 0)`

// Payables الفواتير (المفتوحة أولاً بالأقدم استحقاقاً، وتحتها المدفوعة والملغاة خلال 90 يوماً)،
// والأعمار لكل طرف، والملخص. projectID أو partyID يحصرها.
func (s *PmService) Payables(projectID, partyID string) (*PmPayables, error) {
	today := s.Today()
	out := &PmPayables{Invoices: []PmSupplierInvoice{}, Aging: []PmPayableAging{}, POs: []PmPOInvoiceable{}, Today: today.Format("2006-01-02")}
	filt := `($1::text IS NULL OR i."projectId"=$1) AND ($2::text IS NULL OR i."partyId"=$2)`
	pj, pt := nilIfEmpty(projectID), nilIfEmpty(partyID)
	if err := s.db.Select(&out.Invoices, `SELECT v.id, v.code, v."partyId", v.party, v."invoiceNo", v."invoiceDate", v."dueDate", v."projectId", v."projectName", v."purchaseOrderId", v."poCode",
		v.category, v.description, v.amount, v.paid, v.balance, v."lateDays", v.note, v."createdByName", v."voidedAt", v."voidReason" FROM (SELECT i.id, `+pmSICode+` AS code, i."partyId", pa.name AS party, i."invoiceNo",
		to_char(i."invoiceDate",'YYYY-MM-DD') AS "invoiceDate", to_char(i."dueDate",'YYYY-MM-DD') AS "dueDate", i."projectId", pr.name AS "projectName",
		i."purchaseOrderId", CASE WHEN o.id IS NULL THEN NULL ELSE `+pmPOCode("o")+` END AS "poCode", i.category, i.description, i.amount::float8 AS amount,
		`+pmSIPaid+`::float8 AS paid, (i.amount - `+pmSIPaid+`)::float8 AS balance,
		CASE WHEN i."voidedAt" IS NULL AND i.amount > `+pmSIPaid+` AND i."dueDate" < $3::date THEN $3::date - i."dueDate" END AS "lateDays",
		i.note, e.name AS "createdByName", i."voidedAt", i."voidReason", i."createdAt"
		FROM "PmSupplierInvoice" i JOIN "PmParty" pa ON pa.id=i."partyId" JOIN "Employee" e ON e.id=i."createdById"
		LEFT JOIN "PmProject" pr ON pr.id=i."projectId" LEFT JOIN "PmPurchaseOrder" o ON o.id=i."purchaseOrderId"
		WHERE `+filt+`) v
		WHERE (v."voidedAt" IS NULL AND v.balance > 0) OR GREATEST(v."createdAt", COALESCE(v."voidedAt", v."createdAt")) > now() - interval '90 days'
			OR (v."voidedAt" IS NULL AND EXISTS (SELECT 1 FROM "PmSupplierPayment" p WHERE p."invoiceId"=v.id AND p."createdAt" > now() - interval '90 days'))
		ORDER BY v."voidedAt" IS NOT NULL, v.balance <= 0, v."dueDate", v.code`, pj, pt, today); err != nil {
		return nil, err
	}
	ids := make([]string, len(out.Invoices))
	idx := map[string]int{}
	for i := range out.Invoices {
		out.Invoices[i].Payments = []PmSupplierPayment{}
		ids[i], idx[out.Invoices[i].ID] = out.Invoices[i].ID, i
	}
	var pays []PmSupplierPayment
	if err := s.db.Select(&pays, `SELECT p.id, p."invoiceId", 'SP-' || lpad(p.seq::text, 3, '0') AS code, to_char(p."paidOn",'YYYY-MM-DD') AS "paidOn",
		p.amount::float8 AS amount, p.method, p.reference, p.note, e.name AS "createdByName", p."voidedAt", p."voidReason"
		FROM "PmSupplierPayment" p JOIN "Employee" e ON e.id=p."createdById" WHERE p."invoiceId" = ANY($1)
		ORDER BY p."voidedAt" IS NOT NULL, p."paidOn" DESC, p.seq DESC`, pq.Array(ids)); err != nil {
		return nil, err
	}
	for _, p := range pays {
		inv := &out.Invoices[idx[p.InvoiceID]]
		inv.Payments = append(inv.Payments, p)
	}

	// الأعمار والملخص من كل الفواتير المفتوحة (مو بس المعروضة).
	open := `SELECT i."partyId", i."dueDate", (i.amount - ` + pmSIPaid + `) AS bal FROM "PmSupplierInvoice" i
		WHERE i."voidedAt" IS NULL AND ` + filt
	certs := `SELECT sc."partyId", (c.net - c."paidAmount") AS bal FROM "PmCertificate" c JOIN "PmSubcontract" sc ON sc.id=c."subcontractId"
		WHERE c."voidedAt" IS NULL AND c.status='approved' AND c.net > c."paidAmount" AND ($1::text IS NULL OR c."projectId"=$1) AND ($2::text IS NULL OR sc."partyId"=$2)`
	if err := s.db.Select(&out.Aging, `WITH o AS (`+open+`), c AS (`+certs+`),
		inv AS (SELECT "partyId",
			sum(bal) FILTER (WHERE "dueDate" >= $3::date) AS "notDue",
			sum(bal) FILTER (WHERE $3::date - "dueDate" BETWEEN 1 AND 30) AS d30,
			sum(bal) FILTER (WHERE $3::date - "dueDate" BETWEEN 31 AND 60) AS d60,
			sum(bal) FILTER (WHERE $3::date - "dueDate" BETWEEN 61 AND 90) AS d90,
			sum(bal) FILTER (WHERE $3::date - "dueDate" > 90) AS over90,
			sum(bal) AS total, count(*) AS n, min("dueDate") AS oldest
			FROM o WHERE bal > 0 GROUP BY "partyId"),
		cs AS (SELECT "partyId", sum(bal) AS due FROM c GROUP BY "partyId")
		SELECT pa.id AS "partyId", pa.name AS party, pa.phone,
			COALESCE(inv."notDue",0)::float8 AS "notDue", COALESCE(inv.d30,0)::float8 AS d30, COALESCE(inv.d60,0)::float8 AS d60,
			COALESCE(inv.d90,0)::float8 AS d90, COALESCE(inv.over90,0)::float8 AS over90, COALESCE(inv.total,0)::float8 AS total,
			COALESCE(cs.due,0)::float8 AS "certsDue", COALESCE(inv.n,0)::int AS invoices, to_char(inv.oldest,'YYYY-MM-DD') AS "oldestDue"
		FROM "PmParty" pa LEFT JOIN inv ON inv."partyId"=pa.id LEFT JOIN cs ON cs."partyId"=pa.id
		WHERE inv."partyId" IS NOT NULL OR cs."partyId" IS NOT NULL
		ORDER BY COALESCE(inv.over90,0)+COALESCE(inv.d90,0)+COALESCE(inv.d60,0)+COALESCE(inv.d30,0) DESC, COALESCE(inv.total,0)+COALESCE(cs.due,0) DESC`,
		pj, pt, today); err != nil {
		return nil, err
	}
	if err := s.db.Get(&out.Summary, `WITH o AS (`+open+`)
		SELECT COALESCE((SELECT sum(bal) FROM o WHERE bal > 0),0)::float8 AS open,
			COALESCE((SELECT sum(bal) FROM o WHERE bal > 0 AND "dueDate" < $3::date),0)::float8 AS overdue,
			COALESCE((SELECT sum(bal) FROM o WHERE bal > 0 AND "dueDate" BETWEEN $3::date AND $3::date + 7),0)::float8 AS due7,
			COALESCE((SELECT sum(p.amount) FROM "PmSupplierPayment" p JOIN "PmSupplierInvoice" i ON i.id=p."invoiceId"
				WHERE p."voidedAt" IS NULL AND date_trunc('month', p."paidOn") = date_trunc('month', $3::date) AND `+filt+`),0)::float8 AS "paidMon",
			COALESCE((SELECT sum(bal) FROM (`+certs+`) c),0)::float8 AS "certsDue"`, pj, pt, today); err != nil {
		return nil, err
	}
	if err := s.db.Select(&out.POs, `SELECT v.id, v.code, v."partyId", v."projectId", v.received, v.invoiced FROM (SELECT o.id, `+pmPOCode("o")+` AS code, o."partyId", o."projectId",
		`+pmPOReceivedValue+`::float8 AS received, `+pmPOInvoiced+`::float8 AS invoiced
		FROM "PmPurchaseOrder" o WHERE o.status <> 'cancelled' AND ($1::text IS NULL OR o."projectId"=$1) AND ($2::text IS NULL OR o."partyId"=$2)) v
		WHERE v.received > v.invoiced ORDER BY v.code`, pj, pt); err != nil {
		return nil, err
	}
	return out, nil
}

type PmSupplierInvoiceInput struct {
	PartyID     string  `json:"partyId"`
	InvoiceNo   string  `json:"invoiceNo"`
	InvoiceDate string  `json:"invoiceDate"`
	DueDate     *string `json:"dueDate"` // فارغ = تاريخ الفاتورة
	ProjectID   *string `json:"projectId"`
	POID        *string `json:"purchaseOrderId"`
	Category    *string `json:"category"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	Note        *string `json:"note"`
}

// AddSupplierInvoice يسجّل فاتورة مورد.
func (s *PmService) AddSupplierInvoice(actor string, in PmSupplierInvoiceInput) (string, error) {
	in.InvoiceNo, in.Description = strings.TrimSpace(in.InvoiceNo), strings.TrimSpace(in.Description)
	in.ProjectID, in.POID, in.Category, in.Note = trim(in.ProjectID), trim(in.POID), trim(in.Category), trim(in.Note)
	idate, err := pdate(&in.InvoiceDate, "تاريخ الفاتورة")
	if err != nil {
		return "", err
	}
	ddate, err := pdate(in.DueDate, "موعد الدفع")
	switch {
	case err != nil:
		return "", err
	case in.PartyID == "":
		return "", PmUserErr("اختر المورد")
	case runes(in.InvoiceNo) < 1 || runes(in.InvoiceNo) > 60:
		return "", PmUserErr("رقم فاتورة المورد")
	case idate == nil:
		return "", PmUserErr("تاريخ الفاتورة")
	case idate.After(s.Today()):
		return "", PmUserErr("تاريخ الفاتورة ما يكون بالمستقبل")
	case ddate != nil && ddate.Before(*idate):
		return "", PmUserErr("موعد الدفع قبل تاريخ الفاتورة")
	case runes(in.Description) < 3 || runes(in.Description) > 300:
		return "", PmUserErr("وصف الفاتورة من 3 إلى 300 حرف")
	case in.Amount < 1 || in.Amount > 1e13 || in.Amount != float64(int64(in.Amount)):
		return "", PmUserErr("المبلغ بالدينار الكامل وأكبر من صفر")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظة أطول من 500 حرف")
	case in.Category != nil && !oneOf(*in.Category, pmCostCats...):
		return "", PmUserErr("فئة الكلفة")
	case in.POID != nil && in.Category != nil:
		return "", PmUserErr("فاتورة أمر الشراء ما تاخذ فئة كلفة — كلفتها تجي من صرف المواد")
	case in.POID == nil && in.ProjectID != nil && in.Category == nil:
		return "", PmUserErr("اختر فئة الكلفة حتى تنكتب الدفعات على المشروع")
	}
	if ddate == nil {
		ddate = idate
	}
	var party struct {
		Name     string `db:"name"`
		Archived bool   `db:"archived"`
	}
	if err := s.db.Get(&party, `SELECT name, "archivedAt" IS NOT NULL AS archived FROM "PmParty" WHERE id=$1`, in.PartyID); err != nil {
		return "", PmUserErr("المورد غير موجود")
	}
	if party.Archived {
		return "", PmUserErr("المورد مؤرشف")
	}
	// فاتورة أمر الشراء تاخذ مشروعها من الأمر.
	if in.POID != nil {
		var po struct {
			Party   string  `db:"partyId"`
			Project *string `db:"projectId"`
			Status  string  `db:"status"`
		}
		if err := s.db.Get(&po, `SELECT "partyId", "projectId", status FROM "PmPurchaseOrder" WHERE id=$1`, *in.POID); err != nil {
			return "", PmUserErr("أمر الشراء غير موجود")
		}
		switch {
		case po.Party != in.PartyID:
			return "", PmUserErr("أمر الشراء لمورد آخر")
		case po.Status == "cancelled":
			return "", PmUserErr("أمر الشراء ملغى")
		case in.ProjectID != nil && (po.Project == nil || *po.Project != *in.ProjectID):
			return "", PmUserErr("المشروع غير مشروع أمر الشراء")
		}
		in.ProjectID = po.Project
	}
	pid := ""
	if in.ProjectID != nil {
		pid = *in.ProjectID
	}
	var id string
	err = s.tx(pid, actor, "payable.add", fmt.Sprintf("%s رقم %s · %s", party.Name, in.InvoiceNo, pmMoney(in.Amount)), func(tx *sqlx.Tx) error {
		var dup bool
		if err := tx.Get(&dup, `SELECT EXISTS (SELECT 1 FROM "PmSupplierInvoice" WHERE "partyId"=$1 AND lower("invoiceNo")=lower($2) AND "voidedAt" IS NULL)`, in.PartyID, in.InvoiceNo); err != nil {
			return err
		}
		if dup {
			return PmUserErr("فاتورة المورد رقم " + in.InvoiceNo + " مسجّلة من قبل")
		}
		if in.POID != nil {
			// قفل الأمر حتى فاتورتين بنفس الوقت ما يعبرن المستلم سوية.
			var room struct {
				Code     string  `db:"code"`
				Received float64 `db:"received"`
				Invoiced float64 `db:"invoiced"`
			}
			if err := tx.Get(&room, `SELECT `+pmPOCode("o")+` AS code FROM "PmPurchaseOrder" o WHERE o.id=$1 FOR UPDATE`, *in.POID); err != nil {
				return err
			}
			if err := tx.Get(&room, `SELECT `+pmPOCode("o")+` AS code, `+pmPOReceivedValue+`::float8 AS received, `+pmPOInvoiced+`::float8 AS invoiced
				FROM "PmPurchaseOrder" o WHERE o.id=$1`, *in.POID); err != nil {
				return err
			}
			if left := room.Received - room.Invoiced; in.Amount > left+0.5 {
				return PmUserErr(fmt.Sprintf("المفوتر على %s يتجاوز قيمة المستلم منه — الباقي للفوترة %s", room.Code, pmMoney(left)))
			}
		}
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmSupplierInvoice.seq'))`); err != nil {
			return err
		}
		return fkErr(tx.Get(&id, `INSERT INTO "PmSupplierInvoice" (seq, "partyId", "invoiceNo", "invoiceDate", "dueDate", "projectId", "purchaseOrderId", category, description, amount, note, "createdById")
			VALUES ((SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmSupplierInvoice"), $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			in.PartyID, in.InvoiceNo, idate, ddate, in.ProjectID, in.POID, in.Category, in.Description, int64(in.Amount), in.Note, actor))
	})
	return id, err
}

type pmSIRow struct {
	Code      string  `db:"code"`
	Project   *string `db:"projectId"`
	PO        *string `db:"purchaseOrderId"`
	Category  *string `db:"category"`
	Desc      string  `db:"description"`
	Party     string  `db:"party"`
	Amount    float64 `db:"amount"`
	Paid      float64 `db:"paid"`
	Voided    bool    `db:"voided"`
	IssueDate string  `db:"invoiceDate"`
}

func (s *PmService) siRow(q sqlx.Queryer, id string, lock bool) (pmSIRow, error) {
	var r pmSIRow
	lockSQL := ""
	if lock {
		lockSQL = " FOR UPDATE OF i"
	}
	err := sqlx.Get(q, &r, `SELECT `+pmSICode+` AS code, i."projectId", i."purchaseOrderId", i.category, i.description, pa.name AS party,
		i.amount::float8 AS amount, `+pmSIPaid+`::float8 AS paid, i."voidedAt" IS NOT NULL AS voided, to_char(i."invoiceDate",'YYYY-MM-DD') AS "invoiceDate"
		FROM "PmSupplierInvoice" i JOIN "PmParty" pa ON pa.id=i."partyId" WHERE i.id=$1`+lockSQL, id)
	if err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

func ptrStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

type PmSupplierPayInput struct {
	PaidOn    string  `json:"paidOn"`
	Amount    float64 `json:"amount"`
	Method    string  `json:"method"`
	Reference *string `json:"reference"`
	Note      *string `json:"note"`
}

// PaySupplierInvoice يسجّل دفعة على فاتورة (كاملة أو جزء). فاتورة مشروع بفئة كلفة: الدفعة كلفة فعلية عليه.
func (s *PmService) PaySupplierInvoice(actor, invoiceID string, in PmSupplierPayInput) (string, error) {
	in.Reference, in.Note = trim(in.Reference), trim(in.Note)
	d, err := pdate(&in.PaidOn, "تاريخ الدفع")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("تاريخ الدفع")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الدفع ما يكون بالمستقبل")
	case !oneOf(in.Method, pmPayMethods...):
		return "", PmUserErr("طريقة الدفع")
	case in.Method == "cheque" && in.Reference == nil:
		return "", PmUserErr("اكتب رقم الصك")
	case in.Reference != nil && runes(*in.Reference) > 80, in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("النص أطول من المسموح")
	case in.Amount < 1 || in.Amount != float64(int64(in.Amount)):
		return "", PmUserErr("المبلغ بالدينار الكامل وأكبر من صفر")
	}
	head, err := s.siRow(s.db, invoiceID, false)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ptrStr(head.Project), actor, "payable.pay", fmt.Sprintf("%s · %s · %s", head.Code, head.Party, pmMoney(in.Amount)), func(tx *sqlx.Tx) error {
		r, err := s.siRow(tx, invoiceID, true)
		if err != nil {
			return err
		}
		left := r.Amount - r.Paid
		switch {
		case r.Voided:
			return PmUserErr(r.Code + " ملغاة")
		case left <= 0:
			return PmUserErr(r.Code + " مدفوعة بالكامل")
		case in.Amount > left:
			return PmUserErr(fmt.Sprintf("المبلغ أكبر من الباقي على %s (%s)", r.Code, pmMoney(left)))
		case d.Format("2006-01-02") < r.IssueDate:
			return PmUserErr("تاريخ الدفع قبل تاريخ الفاتورة")
		}
		var cost *string
		if r.Project != nil && r.Category != nil {
			var cid string
			if err := tx.Get(&cid, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById") VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
				*r.Project, d, *r.Category, trimRunes("دفعة "+r.Code+": "+r.Desc, 300), int64(in.Amount), r.Party, actor); err != nil {
				return err
			}
			cost = &cid
		}
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmSupplierPayment.seq'))`); err != nil {
			return err
		}
		return tx.Get(&id, `INSERT INTO "PmSupplierPayment" (seq, "invoiceId", "paidOn", amount, method, reference, note, "costId", "createdById")
			VALUES ((SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmSupplierPayment"), $1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			invoiceID, d, int64(in.Amount), in.Method, in.Reference, in.Note, cost, actor)
	})
	return id, err
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// VoidSupplierPayment يلغي دفعة (بسبب)، ويلغي كلفتها على المشروع بنفس المعاملة.
func (s *PmService) VoidSupplierPayment(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var p struct {
		Code    string  `db:"code"`
		Invoice string  `db:"invoiceId"`
		Project *string `db:"projectId"`
	}
	if err := s.db.Get(&p, `SELECT 'SP-' || lpad(p.seq::text, 3, '0') AS code, p."invoiceId", i."projectId"
		FROM "PmSupplierPayment" p JOIN "PmSupplierInvoice" i ON i.id=p."invoiceId" WHERE p.id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	return s.tx(ptrStr(p.Project), actor, "payable.pay_void", p.Code+": "+reason, func(tx *sqlx.Tx) error {
		var cost *string
		if err := tx.Get(&cost, `UPDATE "PmSupplierPayment" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL RETURNING "costId"`, id, actor, reason); err != nil {
			return PmUserErr(p.Code + " ملغاة مسبقاً")
		}
		if cost != nil {
			if _, err := tx.Exec(`UPDATE "PmCost" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, *cost, actor, "إلغاء "+p.Code+": "+reason); err != nil {
				return err
			}
		}
		return nil
	})
}

// VoidSupplierInvoice يلغي فاتورة (بسبب) — بس إذا ما عليها دفعة فعّالة.
func (s *PmService) VoidSupplierInvoice(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	head, err := s.siRow(s.db, id, false)
	if err != nil {
		return err
	}
	return s.tx(ptrStr(head.Project), actor, "payable.void", head.Code+": "+reason, func(tx *sqlx.Tx) error {
		r, err := s.siRow(tx, id, true)
		if err != nil {
			return err
		}
		switch {
		case r.Voided:
			return PmUserErr(r.Code + " ملغاة مسبقاً")
		case r.Paid > 0:
			return PmUserErr(r.Code + " عليها دفعات — ألغِ الدفعات أولاً")
		}
		_, err = tx.Exec(`UPDATE "PmSupplierInvoice" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1`, id, actor, reason)
		return err
	})
}

// payableAlerts مشروع عليه فواتير موردين فات موعد دفعها.
func payableAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var r struct {
		N    int     `db:"n"`
		Sum  float64 `db:"sum"`
		Days *int    `db:"days"`
	}
	if err := sqlx.Get(q, &r, `SELECT count(*) AS n, COALESCE(sum(bal),0)::float8 AS sum, max($2::date - "dueDate") AS days FROM (
		SELECT i."dueDate", i.amount - `+pmSIPaid+` AS bal FROM "PmSupplierInvoice" i
		WHERE i."projectId"=$1 AND i."voidedAt" IS NULL AND i."dueDate" < $2::date) x WHERE bal > 0`, pid, today); err != nil {
		return nil, err
	}
	if r.N == 0 {
		return []pm.Alert{}, nil
	}
	lvl := "warn"
	if r.Days != nil && *r.Days > 30 {
		lvl = "danger"
	}
	return []pm.Alert{{Level: lvl, Text: fmt.Sprintf("%d فاتورة مورد فات موعد دفعها بمبلغ %s", r.N, pmMoney(r.Sum))}}, nil
}

// ═══ كشف حساب المورد (قراءة بس) ═══

type PmStatementLine struct {
	Date    string  `db:"d" json:"date"`
	Kind    string  `db:"kind" json:"kind"` // invoice | payment
	Code    string  `db:"code" json:"code"`
	Ref     *string `db:"ref" json:"ref"` // رقم فاتورة المورد أو مرجع الدفعة
	Label   string  `db:"label" json:"label"`
	Project *string `db:"project" json:"project"`
	Debit   float64 `db:"debit" json:"debit"`   // علينا (فاتورة)
	Credit  float64 `db:"credit" json:"credit"` // دفعنا
	Balance float64 `db:"-" json:"balance"`     // الرصيد بعد السطر
}

type PmStatement struct {
	Party struct {
		ID    string  `db:"id" json:"id"`
		Name  string  `db:"name" json:"name"`
		Phone *string `db:"phone" json:"phone"`
	} `json:"party"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Opening  float64           `json:"opening"` // الرصيد قبل «من»
	Lines    []PmStatementLine `json:"lines"`
	Debit    float64           `json:"debit"`
	Credit   float64           `json:"credit"`
	Closing  float64           `json:"closing"`
	CertsDue float64           `json:"certsDue"` // مستخلصات باطن معتمدة غير مصروفة (خارج الكشف)
	Today    string            `json:"today"`
}

// pmStatementRows الفواتير والدفعات الفعّالة لطرف: الفاتورة بتاريخها، والدفعة بتاريخ دفعها.
const pmStatementRows = `
	SELECT i."invoiceDate" AS d, 'invoice' AS kind, ` + pmSICode + ` AS code, i."invoiceNo" AS ref, i.description AS label, pr.name AS project,
		i.amount::float8 AS debit, 0::float8 AS credit, i.seq AS o
		FROM "PmSupplierInvoice" i LEFT JOIN "PmProject" pr ON pr.id=i."projectId" WHERE i."partyId"=$1 AND i."voidedAt" IS NULL
	UNION ALL
	SELECT p."paidOn", 'payment', 'SP-' || lpad(p.seq::text, 3, '0'), p.reference, 'دفعة على ' || ` + pmSICode + `, pr.name,
		0::float8, p.amount::float8, 100000000 + p.seq
		FROM "PmSupplierPayment" p JOIN "PmSupplierInvoice" i ON i.id=p."invoiceId" LEFT JOIN "PmProject" pr ON pr.id=i."projectId"
		WHERE i."partyId"=$1 AND p."voidedAt" IS NULL AND i."voidedAt" IS NULL`

// Statement كشف حساب المورد بين تاريخين (الافتراضي: من أول السنة لليوم)، برصيد افتتاحي ورصيد جاري.
func (s *PmService) Statement(partyID, from, to string) (*PmStatement, error) {
	today := s.Today()
	f, t := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC), today
	if p, err := pdate(&from, "من"); err != nil {
		return nil, err
	} else if p != nil {
		f = *p
	}
	if p, err := pdate(&to, "إلى"); err != nil {
		return nil, err
	} else if p != nil {
		t = *p
	}
	if t.Before(f) {
		return nil, PmUserErr("«إلى» قبل «من»")
	}
	out := &PmStatement{Lines: []PmStatementLine{}, From: f.Format("2006-01-02"), To: t.Format("2006-01-02"), Today: today.Format("2006-01-02")}
	if err := s.db.Get(&out.Party, `SELECT id, name, phone FROM "PmParty" WHERE id=$1`, partyID); err != nil {
		return nil, ErrPmNotFound
	}
	if err := s.db.Get(&out.Opening, `SELECT COALESCE(sum(debit - credit),0)::float8 FROM (`+pmStatementRows+`) x WHERE x.d < $2::date`, partyID, out.From); err != nil {
		return nil, err
	}
	if err := s.db.Select(&out.Lines, `SELECT to_char(x.d,'YYYY-MM-DD') AS d, x.kind, x.code, x.ref, x.label, x.project, x.debit, x.credit
		FROM (`+pmStatementRows+`) x WHERE x.d BETWEEN $2::date AND $3::date ORDER BY x.d, x.o`, partyID, out.From, out.To); err != nil {
		return nil, err
	}
	bal := out.Opening
	for i := range out.Lines {
		l := &out.Lines[i]
		bal += l.Debit - l.Credit
		l.Balance = bal
		out.Debit += l.Debit
		out.Credit += l.Credit
	}
	out.Closing = bal
	if err := s.db.Get(&out.CertsDue, `SELECT COALESCE(sum(c.net - c."paidAmount"),0)::float8 FROM "PmCertificate" c JOIN "PmSubcontract" sc ON sc.id=c."subcontractId"
		WHERE sc."partyId"=$1 AND c."voidedAt" IS NULL AND c.status='approved' AND c.net > c."paidAmount"`, partyID); err != nil {
		return nil, err
	}
	return out, nil
}
