package repository

import (
	"fmt"
	"math"
	"staffmange-api/internal/errlog"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
)

// RevolvingFundRepository يدير الدوار: الصرف للموظفين والتسويات والتدقيق.
//
// قاعدة أساسية: التسوية ما تأثر على ولا رصيد إلا بعد ما المحاسب يوافق.
// كل الحسابات تعتمد status = 'APPROVED' — التسوية المعلّقة ما تنقص دَين
// الموظف ولا ترجّع فلوس للدوار.
type RevolvingFundRepository struct {
	db *sqlx.DB
}

func NewRevolvingFundRepository(db *sqlx.DB) *RevolvingFundRepository {
	return &RevolvingFundRepository{db: db}
}

func (r *RevolvingFundRepository) ListFunds() ([]model.RevolvingFund, error) {
	funds := []model.RevolvingFund{}
	if err := r.db.Select(&funds, `SELECT * FROM "RevolvingFund" ORDER BY name`); err != nil {
		return nil, err
	}
	// المبلغ الي بيد الموظفين وما انتسوّى — لكل دوار
	for i := range funds {
		errlog.Err(r.db.Get(&funds[i].OutstandingTotal, `
			SELECT COALESCE(SUM(d.amount), 0) - COALESCE((
				SELECT SUM(s."spentAmount" + s."returnedAmount") FROM "RevolvingFundTxn" s
				WHERE s."fundId" = $1 AND s.kind = 'SETTLEMENT' AND s.status = 'APPROVED'
			), 0)
			FROM "RevolvingFundTxn" d
			WHERE d."fundId" = $1 AND d.kind = 'DISBURSE'`, funds[i].ID))
		errlog.
			// الي الدوار ناطره من المحاسب: مصروف مدقّق وما انخرّج بعد
			Err(r.db.Get(&funds[i].AwaitingDischargeTotal, `
			SELECT COALESCE(SUM("spentAmount"), 0) FROM "RevolvingFundTxn"
			WHERE "fundId" = $1 AND kind = 'SETTLEMENT' AND status = 'APPROVED'
			  AND "spentAmount" > 0 AND "dischargedAt" IS NULL`, funds[i].ID))
	}
	return funds, nil
}

func (r *RevolvingFundRepository) UpdateFund(id string, req model.UpsertFundRequest) (*model.RevolvingFund, error) {
	var f model.RevolvingFund
	err := r.db.Get(&f, `
		UPDATE "RevolvingFund" SET
			name = COALESCE($2, name),
			balance = COALESCE($3, balance),
			"isActive" = COALESCE($4, "isActive"),
			"updatedAt" = now()
		WHERE id = $1 RETURNING *`, id, req.Name, req.Balance, req.IsActive)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

const fundTxnSelect = `SELECT t.*, f.name AS "fundName", e.name AS "employeeName",
		rv.name AS "reviewedByName", dc.name AS "dischargedByName"
	FROM "RevolvingFundTxn" t
	JOIN "RevolvingFund" f ON f.id = t."fundId"
	LEFT JOIN "Employee" e ON e.id = t."employeeId"
	LEFT JOIN "Employee" rv ON rv.id = t."reviewedById"
	LEFT JOIN "Employee" dc ON dc.id = t."dischargedById"`

func decorateTxns(rows []model.RevolvingFundTxn) []model.RevolvingFundTxn {
	for i := range rows {
		rows[i].KindLabel = model.FundTxnKindLabels[rows[i].Kind]
		rows[i].StatusLabel = model.FundTxnStatusLabels[rows[i].Status]
		rows[i].AwaitingDischarge = rows[i].Kind == model.FundTxnSettlement &&
			rows[i].Status == model.FundTxnApproved &&
			rows[i].SpentAmount > 0 && rows[i].DischargedAt == nil
	}
	return rows
}

// Disburse المحاسب يسلّم موظف مبلغ من الدوار.
//
// نخصم من رصيد الدوار بنفس المعاملة، وشرط `balance >= amount` بالتحديث
// نفسه يمنع الصرف لو ما اكو رصيد كافي — حتى لو صرفين انطلبو بنفس اللحظة.
func (r *RevolvingFundRepository) Disburse(req model.DisburseRequest, byID *string) (*model.RevolvingFundTxn, error) {
	if req.Amount <= 0 {
		return nil, fmt.Errorf("المبلغ لازم يكون أكبر من صفر")
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var newBalance float64
	if err := tx.Get(&newBalance, `
		UPDATE "RevolvingFund" SET balance = balance - $2, "updatedAt" = now()
		WHERE id = $1 AND "isActive" = true AND balance >= $2
		RETURNING balance`, req.FundID, req.Amount); err != nil {
		return nil, fmt.Errorf("رصيد الدوار ما يكفي، أو الدوار موقوف")
	}

	var t model.RevolvingFundTxn
	if err := tx.Get(&t, `
		INSERT INTO "RevolvingFundTxn"
			(id, "fundId", "employeeId", kind, amount, "bookingId", "requestId", notes, status, "createdById")
		VALUES (gen_random_uuid()::text, $1, $2, 'DISBURSE', $3, $4, $5, NULLIF($6,''), 'APPROVED', $7)
		RETURNING *`, req.FundID, req.EmployeeID, req.Amount, req.BookingID, req.RequestID, deref(req.Notes), byID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	t.KindLabel = model.FundTxnKindLabels[t.Kind]
	t.StatusLabel = model.FundTxnStatusLabels[t.Status]
	return &t, nil
}

// Topup تغذية الدوار نفسه.
func (r *RevolvingFundRepository) Topup(fundID string, amount float64, notes *string, byID *string) error {
	if amount <= 0 {
		return fmt.Errorf("المبلغ لازم يكون أكبر من صفر")
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE "RevolvingFund" SET balance = balance + $2, "updatedAt" = now() WHERE id = $1`, fundID, amount); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO "RevolvingFundTxn" (id, "fundId", kind, amount, notes, status, "createdById")
		VALUES (gen_random_uuid()::text, $1, 'TOPUP', $2, NULLIF($3,''), 'APPROVED', $4)`,
		fundID, amount, deref(notes), byID); err != nil {
		return err
	}
	return tx.Commit()
}

// SubmitSettlement الموظف يرفع تسوية: شكد صرف، شكد رجّع، وصورة الوصل.
//
// تنحفظ PENDING — ما تأثر على ولا رصيد لحد ما المحاسب يوافق.
func (r *RevolvingFundRepository) SubmitSettlement(employeeID string, req model.SettlementRequest) (*model.RevolvingFundTxn, error) {
	return r.submitSettlement(employeeID, employeeID, req)
}

// SubmitSettlementFor (ع) 10-16: «انطه فلوس لموظف ونسه يسوي فلوسه… يكدر
// هوه يسويهن بدل عنه». نفس فحوص التسوية بالضبط (رصيد الدوار، الوصل،
// البيان)، بس المنشئ صاحب الصلاحية والدَّين على الموظف. وتبقى PENDING —
// تمر بالتدقيق مثل أي تسوية، ومنشئها ما يكدر يدقّقها (ReviewSettlement).
func (r *RevolvingFundRepository) SubmitSettlementFor(employeeID, byID string, req model.SettlementRequest) (*model.RevolvingFundTxn, error) {
	if byID == "" || employeeID == "" {
		return nil, fmt.Errorf("لازم تحدد الموظف")
	}
	return r.submitSettlement(employeeID, byID, req)
}

func (r *RevolvingFundRepository) submitSettlement(employeeID, createdByID string, req model.SettlementRequest) (*model.RevolvingFundTxn, error) {
	// (فحص 10-11) أرقام حقيقية بس: السالب كان يمر — «صرفت −5 مليون ورجّعت
	// 5 مليون» بلا وصل، والموافقة تنفخ رصيد الدوار بفلوس ما رجعت
	if req.SpentAmount < 0 || req.ReturnedAmount < 0 || math.IsNaN(req.SpentAmount) || math.IsNaN(req.ReturnedAmount) ||
		math.IsInf(req.SpentAmount, 0) || math.IsInf(req.ReturnedAmount, 0) {
		return nil, fmt.Errorf("المبالغ لازم تكون أرقام موجبة")
	}
	req.SpentAmount, req.ReturnedAmount = math.Round(req.SpentAmount), math.Round(req.ReturnedAmount)
	total := req.SpentAmount + req.ReturnedAmount
	if total <= 0 {
		return nil, fmt.Errorf("لازم تحدد المبلغ المصروف أو المرتجع")
	}
	// ═══ التسوية لدوار واحد بعينه ═══
	//
	// ⚠️ الواجهة چانت **تخمّن** الدوار من آخر عملية تسليم، فتسوية
	// تغطي دوارين تنختم بالدوار الي دفع آخر مرة، والفلوس ترجع كلها
	// إله. هسه الدوار إجباري، والتحقق على رصيد **ذاك الدوار** لا
	// على المجموع.
	if strings.TrimSpace(req.FundID) == "" {
		return nil, fmt.Errorf("يجب أن تحدد من أي صندوق دوّار هذه التسوية")
	}
	// (11-04 — ٦هـ) قفل على (الموظف، الدوار) لحد آخر المعاملة: تسويتين بنفس
	// اللحظة چانن يعبرن الفحص سوه، لأن المعلّقة ما چانت تنحسب.
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('fund-settle:' || $1 || ':' || $2))`, employeeID, req.FundID); err != nil {
		return nil, err
	}
	var outstanding float64
	if err := tx.Get(&outstanding, outstandingWithPendingSQL, employeeID, req.FundID); err != nil {
		return nil, err
	}
	// ما نخلي الموظف يسوّي أكثر من الي بيده **من هذا الدوار** — وإلا
	// يرجع لدوار فلوس ما طلعت منه، ويطلع رصيد الدوار الثاني بالسالب
	if total > outstanding+0.001 {
		return nil, fmt.Errorf("المبلغ (%.0f) أكبر مما بيدك من هذا الصندوق الدوّار (%.0f)", total, outstanding)
	}
	if req.SpentAmount > 0 && (req.ReceiptImage == nil || *req.ReceiptImage == "") {
		return nil, fmt.Errorf("لازم ترفع صورة الوصل للمبلغ المصروف")
	}
	// ═══ بيان الصرف إجباري ═══
	//
	// «الموظف الي أحوّله فلوس من الدوار، لما يسوي حسابه يطلعله
	// ريكوست فيلد».
	//
	// الوصل يثبت إن الفلوس انصرفت، بس **ما يگول على شنو**. بدون بيان
	// المحاسب يشوف «صرف ٢٠٠ ألف» ولازم يتصل يسأل، وبعد أسبوع الموظف
	// ما يتذكر. والحجز المربوط يجاوب لحاله، فأي واحد منهم يكفي.
	//
	// ⚠️ شرط تعبئة بس — ماكو مبلغ ولا رصيد ينتغيّر.
	if req.SpentAmount > 0 {
		hasBooking := req.BookingID != nil && strings.TrimSpace(*req.BookingID) != ""
		note := ""
		if req.Notes != nil {
			note = strings.TrimSpace(*req.Notes)
		}
		// ⚠️ العدّ بالحروف مو بالبايتات: «شريت» عربية ٥ حروف بس ١٠
		// بايتات، وlen() چان يقبل كلمة وحدة كأنها بيان كامل.
		if !hasBooking && utf8.RuneCountInString(note) < 5 {
			return nil, fmt.Errorf("اكتب فيمَ صُرفت الأموال، أو اربطها بحجز")
		}
	}

	var t model.RevolvingFundTxn
	err = tx.Get(&t, `
		INSERT INTO "RevolvingFundTxn"
			(id, "fundId", "employeeId", kind, "spentAmount", "returnedAmount",
			 "bookingId", "receiptImage", notes, status, "createdById")
		VALUES (gen_random_uuid()::text, $1, $2, 'SETTLEMENT', $3, $4, $5, $6, NULLIF($7,''), 'PENDING', $8)
		RETURNING *`, req.FundID, employeeID, req.SpentAmount, req.ReturnedAmount,
		req.BookingID, req.ReceiptImage, deref(req.Notes), createdByID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	t.KindLabel = model.FundTxnKindLabels[t.Kind]
	t.StatusLabel = model.FundTxnStatusLabels[t.Status]
	return &t, nil
}

// ReviewSettlement المحاسب يدقّق: يوافق أو يرفض.
//
// الموافقة هي الي تصفّر دَين الموظف وترجّع المبلغ المرتجع للدوار. الرفض
// يخلي المبلغ برقبة الموظف مثل ما هو.
func (r *RevolvingFundRepository) ReviewSettlement(id string, req model.ReviewSettlementRequest, byID *string) (*model.RevolvingFundTxn, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	status := model.FundTxnRejected
	if req.Approve {
		status = model.FundTxnApproved
	}

	// (ع) 10-16: التسوية الي سوّاها أحد بدل الموظف ما يدقّقها نفس الشخص —
	// وإلا واحد يرفع ويوافق لحاله بلا عين ثانية.
	var maker struct {
		CreatedBy  *string `db:"createdById"`
		EmployeeID string  `db:"employeeId"`
	}
	if err := tx.Get(&maker, `SELECT "createdById", "employeeId" FROM "RevolvingFundTxn" WHERE id = $1`, id); err == nil &&
		byID != nil && maker.CreatedBy != nil && *maker.CreatedBy == *byID && *maker.CreatedBy != maker.EmployeeID {
		return nil, fmt.Errorf("هذه التسوية أنشأتها أنت بدلاً من الموظف — يجب أن يدقّقها غيرك")
	}
	// (11-07) وصاحب الفلوس نفسه ما يدقّق تسويته — محاسب بصلاحية الصناديق چان يرفع تسويته ويوافقها
	// لحاله، فدَينه ينمسح والراجع يرجع للصندوق بلا عين ثانية.
	if byID != nil && maker.EmployeeID != "" && *byID == maker.EmployeeID {
		return nil, fmt.Errorf("ما تدقّق تسويتك انت — لازم غيرك يدقّقها")
	}

	var t model.RevolvingFundTxn
	// شرط status='PENDING' يمنع تدقيق نفس التسوية مرتين (ورجوع الفلوس مرتين)
	if err := tx.Get(&t, `
		UPDATE "RevolvingFundTxn"
		SET status = $2, "reviewedById" = $3, "reviewedAt" = now(), "reviewNote" = NULLIF($4,'')
		WHERE id = $1 AND kind = 'SETTLEMENT' AND status = 'PENDING'
		RETURNING *`, id, status, byID, deref(req.ReviewNote)); err != nil {
		return nil, fmt.Errorf("التسوية غير موجودة أو دُقّقت من قبل")
	}

	// تسوية قديمة بمبلغ سالب (قبل فحص 10-11) ما تنقبل — ترجع بالرفض
	if req.Approve && (t.SpentAmount < 0 || t.ReturnedAmount < 0) {
		return nil, fmt.Errorf("التسوية فيها مبلغ سالب — ارفضها ودع الموظف يرفعها صحيحة")
	}
	// (11-04 — ٦هـ) الموافقة ما تتجاوز الي بيده: المعتمد (ويا هاي) ≤ المسلَّم.
	// نفس القفل مال الرفع، حتى موافقتين بنفس اللحظة ما يعبرن سوه.
	if req.Approve {
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('fund-settle:' || $1 || ':' || $2))`, t.EmployeeID, t.FundID); err != nil {
			return nil, err
		}
		var left float64
		if err := tx.Get(&left, outstandingSQL, t.EmployeeID, t.FundID); err != nil {
			return nil, err
		}
		// left يشمل هاي التسوية (صارت APPROVED بنفس المعاملة) — لازم ما يصير سالب
		if left < -0.001 {
			return nil, fmt.Errorf("الموافقة تجعل الموظف مسدّداً أكثر مما استلمه (%.0f) — ربما توجد تسوية أخرى للأموال نفسها", -left)
		}
	}
	// المبلغ المرتجع يرجع للدوار عند الموافقة بس
	if req.Approve && t.ReturnedAmount > 0 {
		if _, err := tx.Exec(`UPDATE "RevolvingFund" SET balance = balance + $2, "updatedAt" = now() WHERE id = $1`,
			t.FundID, t.ReturnedAmount); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	t.KindLabel = model.FundTxnKindLabels[t.Kind]
	t.StatusLabel = model.FundTxnStatusLabels[t.Status]
	return &t, nil
}

// Discharge المحاسب يأشر إن المادة انخرجت على النظام المحاسبي ويحدد على
// أي حساب انحسبت — وهنا بس يرجع المبلغ المصروف للدوار.
//
// المبلغ الي يرجع هو "spentAmount" وحده، مو كل السلفة: المرتجع رجع من
// قبل وقت الموافقة على التسوية. يعني موظف أخذ 50 وصرف 20 ورجّع 30 —
// رجعت الـ30 بالتدقيق، والـ20 ترجع هنا. وموظف أخذ 100 وصرفهن كلهن —
// ما يرجع ولا دينار قبل التخريج، وبالتخريج ترجع الـ100 كاملة.
//
// شرط "dischargedAt" IS NULL بالتحديث نفسه يمنع تخريج نفس التسوية
// مرتين — وإلا انضاف المبلغ للدوار مرتين من ضغطتين متزامنتين.
func (r *RevolvingFundRepository) Discharge(id, account string, note *string, byID *string) (*model.RevolvingFundTxn, error) {
	if account == "" {
		return nil, fmt.Errorf("لازم تحدد على أي حساب انخرجت المادة")
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var t model.RevolvingFundTxn
	if err := tx.Get(&t, `
		UPDATE "RevolvingFundTxn"
		SET "dischargedAt" = now(), "dischargedById" = $2,
			"dischargeAccount" = $3, "dischargeNote" = NULLIF($4,'')
		WHERE id = $1 AND kind = 'SETTLEMENT' AND status = 'APPROVED'
		  AND "spentAmount" > 0 AND "dischargedAt" IS NULL
		RETURNING *`, id, byID, account, deref(note)); err != nil {
		return nil, fmt.Errorf("التسوية غير جاهزة للتخريج — يجب أن تكون مدققة، وفيها مبلغ مصروف، ولم تُخرَّج من قبل")
	}

	if _, err := tx.Exec(`UPDATE "RevolvingFund" SET balance = balance + $2, "updatedAt" = now() WHERE id = $1`,
		t.FundID, t.SpentAmount); err != nil {
		return nil, err
	}
	// حركة مستقلة حتى يبين بالكشف من وين رجع المبلغ وعلى أي حساب
	if _, err := tx.Exec(`
		INSERT INTO "RevolvingFundTxn"
			(id, "fundId", "employeeId", kind, amount, "dischargeAccount", notes, status, "createdById", "dischargedById", "dischargedAt")
		VALUES (gen_random_uuid()::text, $1, $2, 'DISCHARGE', $3, $4, NULLIF($5,''), 'APPROVED', $6, $6, now())`,
		t.FundID, t.EmployeeID, t.SpentAmount, account, deref(note), byID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	t.KindLabel = model.FundTxnKindLabels[t.Kind]
	t.StatusLabel = model.FundTxnStatusLabels[t.Status]
	return &t, nil
}

// DischargeAccounts الحسابات الي انستخدمت من قبل — تنعرض كقائمة منسدلة
// بجنب خانة الكتابة الحرة، حتى ما يكتب المحاسب نفس الحساب بصيغتين.
func (r *RevolvingFundRepository) DischargeAccounts() ([]string, error) {
	rows := []string{}
	err := r.db.Select(&rows, `
		SELECT DISTINCT "dischargeAccount" FROM "RevolvingFundTxn"
		WHERE "dischargeAccount" IS NOT NULL AND "dischargeAccount" <> ''
		ORDER BY 1`)
	return rows, err
}

// employeeFundLinesSQL الي بيد الموظف مفصَّلاً **لكل دوار**.
//
// ⚠️ هذا أساس الإصلاح كله: قبل، الرصيد جان يتحسب `WHERE "employeeId" = $1`
// بلا `fundId` بالمرة — فالنظام يعرف «عليه ٣٠ ألف» وما يعرف ١٠ من وين
// و٢٠ من وين. وبلا هالبيانة، ما اكو طريقة نرجّع كل مبلغ لدواره.
//
// نفس معادلة EmployeeOutstanding بالضبط، بس مجمّعة على الدوار:
// المستلم − (المصروف + المرتجع) للتسويات **المقبولة** فقط.
const employeeFundLinesSQL = `
	SELECT f.id AS "fundId", f.name AS "fundName",
		COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0) AS "totalTaken",
		COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount
			WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED'
			THEN -(t."spentAmount" + t."returnedAmount") ELSE 0 END), 0) AS outstanding,
		COALESCE(SUM(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'PENDING' THEN 1 ELSE 0 END), 0) AS "pendingSettlements"
	FROM "RevolvingFundTxn" t
	JOIN "RevolvingFund" f ON f.id = t."fundId"
	WHERE t."employeeId" = $1
	GROUP BY f.id, f.name
	HAVING COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0) > 0
	ORDER BY outstanding DESC, f.name`

// EmployeeFundLines الي بيد الموظف من كل دوار على حِدة.
func (r *RevolvingFundRepository) EmployeeFundLines(employeeID string) ([]model.EmployeeFundLine, error) {
	rows := []model.EmployeeFundLine{}
	err := r.db.Select(&rows, employeeFundLinesSQL, employeeID)
	return rows, err
}

// EmployeeOutstandingInFund شكد بيد الموظف من **دوار واحد** بعينه.
//
// ⚠️ هاي الي تتحقق منها التسوية — لا المجموع. بلاها، موظف أخذ ١٠ من
// دوار الطاقة يقدر يرفع تسوية ٣٠ ألف عليه (لأن مجموعه ٣٠)، فيرجع
// لدوار الطاقة ٢٠ ألف ما طلعت منه أصلاً.
const outstandingSQL = `
		SELECT COALESCE(SUM(CASE WHEN kind = 'DISBURSE' THEN amount ELSE 0 END), 0)
		     - COALESCE(SUM(CASE WHEN kind = 'SETTLEMENT' AND status = 'APPROVED'
		                         THEN "spentAmount" + "returnedAmount" ELSE 0 END), 0)
		FROM "RevolvingFundTxn" WHERE "employeeId" = $1 AND "fundId" = $2`

// outstandingWithPendingSQL الي بيده ناقص المعلّق كمان — للرفع، حتى تسويتين
// ما يغطن نفس الفلوس.
const outstandingWithPendingSQL = `
		SELECT COALESCE(SUM(CASE WHEN kind = 'DISBURSE' THEN amount ELSE 0 END), 0)
		     - COALESCE(SUM(CASE WHEN kind = 'SETTLEMENT' AND status IN ('APPROVED', 'PENDING')
		                         THEN "spentAmount" + "returnedAmount" ELSE 0 END), 0)
		FROM "RevolvingFundTxn" WHERE "employeeId" = $1 AND "fundId" = $2`

func (r *RevolvingFundRepository) EmployeeOutstandingInFund(employeeID, fundID string) (float64, error) {
	var v float64
	err := r.db.Get(&v, outstandingSQL, employeeID, fundID)
	return v, err
}

// EmployeeBalance ملخص رصيد موظف — يظهر بلوحته الرئيسية.
func (r *RevolvingFundRepository) EmployeeBalance(employeeID string) (*model.EmployeeFundBalance, error) {
	var b model.EmployeeFundBalance
	err := r.db.Get(&b, `
		SELECT e.id AS "employeeId", e.name AS "employeeName", e."jobTitle",
			COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0) AS "totalTaken",
			COALESCE(SUM(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED'
				THEN t."spentAmount" + t."returnedAmount" ELSE 0 END), 0) AS "totalSettled",
			COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount
				WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED'
				THEN -(t."spentAmount" + t."returnedAmount") ELSE 0 END), 0) AS outstanding,
			COALESCE(SUM(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'PENDING' THEN 1 ELSE 0 END), 0) AS "pendingSettlements"
		FROM "Employee" e
		LEFT JOIN "RevolvingFundTxn" t ON t."employeeId" = e.id
		WHERE e.id = $1
		GROUP BY e.id, e.name, e."jobTitle"`, employeeID)
	if err != nil {
		return nil, err
	}
	// التفصيل لكل دوار — بلاه الموظف ما يعرف من وين يسوّي، والواجهة
	// تضطر تخمّن الدوار (وهاي چانت العلّة).
	if lines, err := r.EmployeeFundLines(employeeID); err == nil {
		b.Funds = lines
	}
	return &b, nil
}

// EmployeeBalances كل الموظفين الي ساحبين من الدوار — شاشة المحاسب.
func (r *RevolvingFundRepository) EmployeeBalances() ([]model.EmployeeFundBalance, error) {
	rows := []model.EmployeeFundBalance{}
	err := r.db.Select(&rows, `
		SELECT e.id AS "employeeId", e.name AS "employeeName", e."jobTitle",
			COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0) AS "totalTaken",
			COALESCE(SUM(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED'
				THEN t."spentAmount" + t."returnedAmount" ELSE 0 END), 0) AS "totalSettled",
			COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount
				WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED'
				THEN -(t."spentAmount" + t."returnedAmount") ELSE 0 END), 0) AS outstanding,
			COALESCE(SUM(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'PENDING' THEN 1 ELSE 0 END), 0) AS "pendingSettlements"
		FROM "Employee" e
		JOIN "RevolvingFundTxn" t ON t."employeeId" = e.id
		GROUP BY e.id, e.name, e."jobTitle"
		HAVING COALESCE(SUM(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0) > 0
		ORDER BY outstanding DESC, e.name`)
	if err != nil {
		return nil, err
	}
	// نفس التفصيل للمحاسب — يشوف الموظف عليه شكد **من كل دوار**، مو
	// رقماً واحداً مجموعاً ما يدل على وين ترجع الفلوس.
	for i := range rows {
		if lines, e := r.EmployeeFundLines(rows[i].EmployeeID); e == nil {
			rows[i].Funds = lines
		}
	}
	return rows, nil
}

// ListTxns حركات الدوار. employeeID فاضي = الكل (للمحاسب).
func (r *RevolvingFundRepository) ListTxns(employeeID, status string) ([]model.RevolvingFundTxn, error) {
	rows := []model.RevolvingFundTxn{}
	q := fundTxnSelect + ` WHERE 1=1`
	args := []any{}
	if employeeID != "" {
		args = append(args, employeeID)
		q += fmt.Sprintf(` AND t."employeeId" = $%d`, len(args))
	}
	if status != "" {
		args = append(args, status)
		q += fmt.Sprintf(` AND t.status = $%d`, len(args))
	}
	q += ` ORDER BY t."createdAt" DESC LIMIT 500`
	if err := r.db.Select(&rows, q, args...); err != nil {
		return nil, err
	}
	// ⚠️ صورة الوصل (base64) ما تنرسل بالقائمة — ٥٠٠ حركة بصورها چانت
	// ميگات وتخلي شاشة الدوار تاخذ دقيقة (شكوى (ع) 10-08). تنجاب لحالها
	// لمن المحاسب يضغط «شوف الوصل».
	inline := "inline"
	for i := range rows {
		if rows[i].ReceiptImage != nil && strings.HasPrefix(*rows[i].ReceiptImage, "data:") {
			rows[i].ReceiptImage = &inline
		}
	}
	return decorateTxns(rows), nil
}

// TxnReceipt صورة وصل حركة وحدة.
func (r *RevolvingFundRepository) TxnReceipt(id string) (string, error) {
	var img *string
	err := r.db.Get(&img, `SELECT "receiptImage" FROM "RevolvingFundTxn" WHERE id = $1`, id)
	if img == nil {
		return "", err
	}
	return *img, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
