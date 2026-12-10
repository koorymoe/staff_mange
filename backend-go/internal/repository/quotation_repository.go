package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
	"staffmange-api/internal/timeutil"
)

type QuotationRepository struct {
	db *sqlx.DB
}

func NewQuotationRepository(db *sqlx.DB) *QuotationRepository {
	return &QuotationRepository{db: db}
}

func (r *QuotationRepository) loadEmployeeBrief(id string) *model.EmployeeBrief {
	var brief model.EmployeeBrief
	if err := r.db.Get(&brief, `SELECT id, name FROM "Employee" WHERE id = $1`, id); err != nil {
		return nil
	}
	return &brief
}

func (r *QuotationRepository) hydrate(q *model.Quotation) error {
	items := []model.QuotationItem{}
	// ⚠️ id فارز ثانوي: البنود القديمة كلها sortIndex=0، وبلا فارز
	// ثاني ترتيبهن يبقى غير مضمون بين قراءة وقراءة.
	if err := r.db.Select(&items, `SELECT * FROM "QuotationItem" WHERE "quotationId" = $1
		ORDER BY "sortIndex", id`, q.ID); err != nil {
		return err
	}
	q.Items = items
	q.CreatedByEmployee = r.loadEmployeeBrief(q.CreatedByEmployeeID)
	return nil
}

// List يرجّع كل عروض الأسعار — search (اختياري) يفلتر باسم الزبون أو المشروع
// أو رقم العرض (بحث سلس، جزئي، case-insensitive).
func (r *QuotationRepository) List(search string) ([]model.Quotation, error) {
	quotations := []model.Quotation{}
	var err error
	if search == "" {
		err = r.db.Select(&quotations, `SELECT * FROM "Quotation" ORDER BY "createdAt" DESC`)
	} else {
		err = r.db.Select(&quotations, `
			SELECT * FROM "Quotation"
			WHERE "customerName" ILIKE '%' || $1 || '%'
				OR "projectName" ILIKE '%' || $1 || '%'
				OR "quotationNumber" ILIKE '%' || $1 || '%'
			ORDER BY "createdAt" DESC
		`, search)
	}
	if err != nil {
		return nil, err
	}
	return quotations, r.hydrateAll(quotations)
}

// hydrateAll يعبّي البنود وأسماء المنشئين لكل العروض بـ**استعلامين**
// بدل استعلامين لكل عرض.
//
// قبل: ٨٠٠ عرض = ١٦٠١ استعلام و٠٫٨٥ ثانية بالسيرفر لوحده، والرقم يكبر
// خطياً مع كل عرض جديد — يعني الصفحة تبطّئ لحالها كل شهر بلا ما يتغير
// أي شي بالكود. هذا نمط N+1 الكلاسيكي.
func (r *QuotationRepository) hydrateAll(quotations []model.Quotation) error {
	if len(quotations) == 0 {
		return nil
	}

	ids := make([]string, 0, len(quotations))
	empIDs := map[string]bool{}
	for i := range quotations {
		ids = append(ids, quotations[i].ID)
		if quotations[i].CreatedByEmployeeID != "" {
			empIDs[quotations[i].CreatedByEmployeeID] = true
		}
		quotations[i].Items = []model.QuotationItem{}
	}

	// ── البنود بدفعة وحدة ──
	items := []model.QuotationItem{}
	q, args, err := sqlx.In(`SELECT * FROM "QuotationItem" WHERE "quotationId" IN (?)
		ORDER BY "quotationId", "sortIndex", id`, ids)
	if err != nil {
		return err
	}
	if err := r.db.Select(&items, r.db.Rebind(q), args...); err != nil {
		return err
	}
	byQuotation := map[string][]model.QuotationItem{}
	for _, it := range items {
		byQuotation[it.QuotationID] = append(byQuotation[it.QuotationID], it)
	}

	// ── أسماء المنشئين بدفعة وحدة ──
	byEmployee := map[string]model.EmployeeBrief{}
	if len(empIDs) > 0 {
		list := make([]string, 0, len(empIDs))
		for id := range empIDs {
			list = append(list, id)
		}
		briefs := []model.EmployeeBrief{}
		q, args, err := sqlx.In(`SELECT id, name FROM "Employee" WHERE id IN (?)`, list)
		if err != nil {
			return err
		}
		if err := r.db.Select(&briefs, r.db.Rebind(q), args...); err != nil {
			return err
		}
		for _, b := range briefs {
			byEmployee[b.ID] = b
		}
	}

	for i := range quotations {
		if rows, ok := byQuotation[quotations[i].ID]; ok {
			quotations[i].Items = rows
		}
		if b, ok := byEmployee[quotations[i].CreatedByEmployeeID]; ok {
			c := b
			quotations[i].CreatedByEmployee = &c
		}
	}
	return nil
}

func (r *QuotationRepository) FindByID(id string) (*model.Quotation, error) {
	var q model.Quotation
	err := r.db.Get(&q, `SELECT * FROM "Quotation" WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.hydrate(&q); err != nil {
		return nil, err
	}
	return &q, nil
}

// SaveProfile يحفظ إعدادات بروشور العرض الأولي (عمود profile بس).
func (r *QuotationRepository) SaveProfile(id string, profile []byte) error {
	_, err := r.db.Exec(`UPDATE "Quotation" SET profile = $2::jsonb WHERE id = $1`, id, string(profile))
	return err
}

// FindByProject يرجّع عرض المشروع (الأحدث إذا أكو مكررات قديمة) أو nil.
func (r *QuotationRepository) FindByProject(projectID string) (*model.Quotation, error) {
	var id string
	err := r.db.Get(&id, `SELECT id FROM "Quotation" WHERE "projectId" = $1 ORDER BY "createdAt" DESC LIMIT 1`, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.FindByID(id)
}

// nextQuotationNumber يحسب الرقم الجاي **داخل معاملة الإدخال**: قفل استشاري
// على السنة يسلسل الإنشاءات المتزامنة، والـMAX رقمي (مو نصي) حتى يعبر ٩٩٩٩.
func nextQuotationNumber(tx *sqlx.Tx, year int) (string, error) {
	prefix := "AM-" + strconv.Itoa(year) + "-"
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('quotation-number:' || $1))`, prefix); err != nil {
		return "", err
	}
	var last int64
	if err := tx.Get(&last, `
		SELECT COALESCE(MAX(substring("quotationNumber" FROM '^AM-[0-9]+-([0-9]+)$')::bigint), 0)
		FROM "Quotation" WHERE "quotationNumber" LIKE $1`, prefix+"%"); err != nil {
		return "", err
	}
	return formatQuotationNumber(prefix, last+1), nil
}

func formatQuotationNumber(prefix string, seq int64) string {
	return prefix + padLeft(strconv.FormatInt(seq, 10), 4, '0')
}

func padLeft(s string, length int, pad byte) string {
	for len(s) < length {
		s = string(pad) + s
	}
	return s
}

// insertItems يدخل البنود **بترتيب القائمة الي وصلت** — محل البند
// بالمصفوفة هو ترتيبه، فسحب البند بالواجهة يصير حفظاً للترتيب.
//
// 🔴 قبل هذا، الترتيب ماكان ينحفظ ولا ينقرا: العرض المطبوع للزبون
// ترتيب أجهزته هو الي ترجّعه القاعدة، ويتبدّل بين قراءة وقراءة.
func (r *QuotationRepository) insertItems(tx *sqlx.Tx, quotationID string, items []model.QuotationItemInput) error {
	for i, item := range items {
		totalPrice := float64(item.Quantity) * item.UnitPrice
		if _, err := tx.Exec(`
			INSERT INTO "QuotationItem" (id, "quotationId", "productName", unit, quantity, "unitPrice", "totalPrice", "imageBase64", "sortIndex", "modelName", specs, category)
			VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, $6, NULLIF($7,''), $8, NULLIF($9,''), NULLIF($10,''), NULLIF($11,''))
		`, quotationID, item.ProductName, item.Unit, item.Quantity, item.UnitPrice, totalPrice,
			derefStr(item.ImageBase64), i, derefStr(item.ModelName), derefStr(item.Specs), derefStr(item.Category)); err != nil {
			return err
		}
	}
	return nil
}

// computeTotals — بلاغ #66 (11-30): الضريبة نسبة من المبلغ **بعد الخصم** وتنضاف عليه:
// 10,000 بضريبة 3٪ = 10,300.
func computeTotals(items []model.QuotationItemInput, discountPercent, taxPercent float64) (grandTotal, discountValue, taxValue, netTotal float64) {
	for _, item := range items {
		grandTotal += float64(item.Quantity) * item.UnitPrice
	}
	discountValue = grandTotal * (discountPercent / 100)
	taxValue = (grandTotal - discountValue) * (taxPercent / 100)
	netTotal = grandTotal - discountValue + taxValue
	return
}

func validQuoteDate(v *string) error {
	if v == nil || *v == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", *v); err != nil {
		return errors.New("تاريخ صلاحية العرض غلط")
	}
	return nil
}

func (r *QuotationRepository) Create(req model.CreateQuotationRequest) (*model.Quotation, error) {
	if err := validQuoteDate(req.ValidUntil); err != nil {
		return nil, err
	}
	year := time.Now().In(timeutil.CompanyLocation()).Year() // (11-07) سنة بغداد — ليلة رأس السنة چان يطلع رقم السنة الماضية

	discountPercent := 0.0
	if req.DiscountPercent != nil {
		discountPercent = *req.DiscountPercent
	}
	taxPercent := 0.0
	if req.TaxPercent != nil {
		taxPercent = *req.TaxPercent
	}
	grandTotal, discountValue, taxValue, netTotal := computeTotals(req.Items, discountPercent, taxPercent)

	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	quotationNumber, err := nextQuotationNumber(tx, year)
	if err != nil {
		return nil, err
	}

	var q model.Quotation
	err = tx.Get(&q, `
		INSERT INTO "Quotation" (id, "quotationNumber", "customerName", "customerPhone", "customerAddress", "projectName", "discountPercent", "discountValue", "grandTotal", "netTotal", notes, duration, "createdByEmployeeId", "projectId", terms, layout, cover, annex, "validUntil", "customerSignature", "taxPercent", "taxValue")
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::jsonb, $15, $16::jsonb, $17::jsonb,
		        COALESCE(NULLIF($18, '')::date, baghdad_today() + `+QuotationDefaultValidityDays+`), $19, $20, $21)
		RETURNING *
	`, quotationNumber, req.CustomerName, req.CustomerPhone, req.CustomerAddress, req.ProjectName, discountPercent, discountValue, grandTotal, netTotal, req.Notes, req.Duration, req.CreatedByEmployeeID, req.ProjectID, termsJSON(req.Terms),
		quotationLayout(req.Layout), rawJSON(req.Cover), rawJSON(req.Annex), derefStr(req.ValidUntil), req.CustomerSignature, taxPercent, taxValue)
	if err != nil {
		return nil, err
	}

	if err := r.insertItems(tx, q.ID, req.Items); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if err := r.hydrate(&q); err != nil {
		return nil, err
	}
	return &q, nil
}

// Update يعدّل العرض — ويأرشف النسخة السابقة قبل ما يلمسها.
//
// 🔴 قبل هذا، التعديل يسوي DELETE على كل البنود ويعيد إدخالهن:
// فالعرض الي انرسل للزبون بتاريخ معيّن، بأسعاره وبنوده، **يضيع
// للأبد** أول ما أحد يعدّل. وخسارة مستمرة مو احتمال: كل تعديل يمحي
// وثيقة انرسلت فعلاً، والزبون يرجع يسأل «إنت كتلي كذا» وماكو إثبات.
//
// الأرشفة **جوّا نفس المعاملة**: لو فشل الحفظ ترجع اللقطة معاه، ولو
// فشلت اللقطة ما ينمحي شي. بلا هذا يصير أرشيف لنسخة انحفظت أو
// تعديل بلا أرشيف — والاثنان أسوأ من ماكو أرشيف.
func (r *QuotationRepository) Update(id string, req model.UpdateQuotationRequest, editorID string) (*model.Quotation, error) {
	if err := validQuoteDate(req.ValidUntil); err != nil {
		return nil, err
	}
	existing, err := r.FindByID(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("عرض السعر غير موجود")
	}

	discountPercent := existing.DiscountPercent
	if req.DiscountPercent != nil {
		discountPercent = *req.DiscountPercent
	}
	taxPercent := existing.TaxPercent
	if req.TaxPercent != nil {
		taxPercent = *req.TaxPercent
	}

	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// ═══ اللقطة — قبل أي لمسة ═══
	// `existing` مهدرَج كاملاً (الرأس والبنود بترتيبهن)، فاللقطة هي
	// العرض مثل ما هو بهاي اللحظة بالضبط.
	snapshot, err := json.Marshal(existing)
	if err != nil {
		return nil, err
	}
	// رقم النسخة: التالي لأعلى رقم مؤرشف. COALESCE حتى أول أرشفة
	// تصير ١ مو صفراً.
	// (11-13) قفل العرض قبل «أكبر رقم + ١» حتى تعديلين بنفس اللحظة ما ياخذون نفس رقم النسخة.
	if _, err := tx.Exec(`SELECT 1 FROM "Quotation" WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	var nextVersion int
	if err := tx.Get(&nextVersion, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM "QuotationVersion" WHERE "quotationId" = $1`, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`
		INSERT INTO "QuotationVersion" (id, "quotationId", version, snapshot, "archivedById")
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4)
	`, id, nextVersion, snapshot, nullIfEmpty(editorID)); err != nil {
		return nil, err
	}

	var grandTotal, discountValue, taxValue, netTotal *float64
	if req.Items != nil {
		if _, err := tx.Exec(`DELETE FROM "QuotationItem" WHERE "quotationId" = $1`, id); err != nil {
			return nil, err
		}
		if err := r.insertItems(tx, id, req.Items); err != nil {
			return nil, err
		}
		gt, dv, tv, nt := computeTotals(req.Items, discountPercent, taxPercent)
		grandTotal, discountValue, taxValue, netTotal = &gt, &dv, &tv, &nt
	} else if (req.DiscountPercent != nil && *req.DiscountPercent != existing.DiscountPercent) ||
		(req.TaxPercent != nil && *req.TaxPercent != existing.TaxPercent) {
		// 🔴 تبديل الخصم وحده ماكان يعيد الحساب: الأعمدة تبقى
		// COALESCE على القديم، فالعرض يطلع «خصم ١٠٪» والصافي هو
		// **نفس** المجموع بلا نقص. مقيس: خصم ١٠٪ ومجموع ٨٨٠,٠٠٠
		// والصافي بقى ٨٨٠,٠٠٠ — والزبون يشوف رقماً غلط بوثيقة سعر.
		//
		// نعيد الحساب من بنود العرض الموجودة (مهدرَجة بـexisting)
		// بنفس دالة الحساب الوحدة — مو بصيغة ثانية تنفرز عنها.
		items := make([]model.QuotationItemInput, 0, len(existing.Items))
		for _, it := range existing.Items {
			items = append(items, model.QuotationItemInput{Quantity: it.Quantity, UnitPrice: it.UnitPrice})
		}
		gt, dv, tv, nt := computeTotals(items, discountPercent, taxPercent)
		grandTotal, discountValue, taxValue, netTotal = &gt, &dv, &tv, &nt
	}

	var q model.Quotation
	err = tx.Get(&q, `
		UPDATE "Quotation" SET
			"customerName" = COALESCE($2, "customerName"),
			"customerPhone" = COALESCE($3, "customerPhone"),
			"customerAddress" = COALESCE($4, "customerAddress"),
			"projectName" = COALESCE($5, "projectName"),
			"discountPercent" = COALESCE($6, "discountPercent"),
			notes = COALESCE($7, notes),
			duration = COALESCE($8, duration),
			status = COALESCE($9, status),
			"grandTotal" = COALESCE($10, "grandTotal"),
			"discountValue" = COALESCE($11, "discountValue"),
			"netTotal" = COALESCE($12, "netTotal"),
			terms = COALESCE($13::jsonb, terms),
			cover = COALESCE($14::jsonb, cover),
			annex = COALESCE($15::jsonb, annex),
			-- تمديد الصلاحية يرجّع التنبيه (حتى ينبّه مرة ثانية قبل الموعد الجديد)
			"expiryRemindedAt" = CASE WHEN NULLIF($16, '')::date IS DISTINCT FROM "validUntil" AND NULLIF($16, '') IS NOT NULL THEN NULL ELSE "expiryRemindedAt" END,
			"validUntil" = COALESCE(NULLIF($16, '')::date, "validUntil"),
			"customerSignature" = COALESCE($17, "customerSignature"),
			"taxPercent" = COALESCE($18, "taxPercent"),
			"taxValue" = COALESCE($19, "taxValue")
		WHERE id = $1
		RETURNING *
	`, id, req.CustomerName, req.CustomerPhone, req.CustomerAddress, req.ProjectName,
		req.DiscountPercent, req.Notes, req.Duration, req.Status, grandTotal, discountValue, netTotal, termsJSON(req.Terms),
		rawJSON(req.Cover), rawJSON(req.Annex), derefStr(req.ValidUntil), req.CustomerSignature, req.TaxPercent, taxValue)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if err := r.hydrate(&q); err != nil {
		return nil, err
	}
	return &q, nil
}

func (r *QuotationRepository) Delete(id string) error {
	_, err := r.db.Exec(`DELETE FROM "Quotation" WHERE id = $1`, id)
	return err
}

// Versions النسخ المؤرشفة لعرض واحد — الأحدث أولاً.
//
// ⚠️ ترجّع اللقطة خاماً (JSON) مو كائن عرض: النسخة القديمة وثيقة
// تاريخية، ولو أرجعناها بنفس نوع العرض الحالي يصير أي تعديل بشكل
// العرض يغيّر كيف تُقرا وثائق الماضي — ويوهم إنها تنعدّل.
func (r *QuotationRepository) Versions(quotationID string) ([]model.QuotationVersion, error) {
	rows := []model.QuotationVersion{}
	err := r.db.Select(&rows, `
		SELECT v.id, v."quotationId", v.version, v.snapshot, v."archivedById",
		       v."archivedAt", e.name AS "archivedByName"
		FROM "QuotationVersion" v
		LEFT JOIN "Employee" e ON e.id = v."archivedById"
		WHERE v."quotationId" = $1
		ORDER BY v.version DESC`, quotationID)
	return rows, err
}

// ═══ قائمة العروض مقسّمة (قرار (ع) 10-06: «صلح عروض الاسعار بتقسيم الشاشه») ═══
// القائمة القديمة چانت تجيب كل العروض من أول يوم ويا بنودها وصور منتجاتها
// (نص base64 طويل) حتى تعرض أسماء وأرقام بس. هسه: صفحة بصفحة، بلا بنود ولا
// صور — البنود والصور تنزل بس من ينفتح العرض (FindByID).

type QuotationPage struct {
	Items []model.Quotation `json:"items"`
	Total int               `json:"total"`
	Page  int               `json:"page"`
	Pages int               `json:"pages"`
}

// ListPage صفحة من العروض. ownerID غير فارغ = عروض هالموظف بس.
func (r *QuotationRepository) ListPage(search, ownerID string, page, limit int) (*QuotationPage, error) {
	where := `WHERE ($1 = '' OR "customerName" ILIKE '%' || $1 || '%' OR "projectName" ILIKE '%' || $1 || '%'
		OR "quotationNumber" ILIKE '%' || $1 || '%') AND ($2 = '' OR "createdByEmployeeId" = $2)`
	out := &QuotationPage{Items: []model.Quotation{}, Page: page}
	if err := r.db.Get(&out.Total, `SELECT count(*) FROM "Quotation" `+where, search, ownerID); err != nil {
		return nil, err
	}
	out.Pages = (out.Total + limit - 1) / limit
	if err := r.db.Select(&out.Items, `SELECT * FROM "Quotation" `+where+` ORDER BY "createdAt" DESC LIMIT $3 OFFSET $4`,
		search, ownerID, limit, (page-1)*limit); err != nil {
		return nil, err
	}
	// أسماء المنشئين بس — بلا بنود.
	empIDs := map[string]bool{}
	for i := range out.Items {
		out.Items[i].Items = []model.QuotationItem{}
		if out.Items[i].CreatedByEmployeeID != "" {
			empIDs[out.Items[i].CreatedByEmployeeID] = true
		}
	}
	if len(empIDs) > 0 {
		list := make([]string, 0, len(empIDs))
		for id := range empIDs {
			list = append(list, id)
		}
		briefs := []model.EmployeeBrief{}
		q, args, err := sqlx.In(`SELECT id, name FROM "Employee" WHERE id IN (?)`, list)
		if err != nil {
			return nil, err
		}
		if err := r.db.Select(&briefs, r.db.Rebind(q), args...); err != nil {
			return nil, err
		}
		by := map[string]model.EmployeeBrief{}
		for _, b := range briefs {
			by[b.ID] = b
		}
		for i := range out.Items {
			if b, ok := by[out.Items[i].CreatedByEmployeeID]; ok {
				c := b
				out.Items[i].CreatedByEmployee = &c
			}
		}
	}
	return out, nil
}

// termsJSON — شروط العرض كـJSON، أو nil (ما تتغير / الافتراضية) إذا ما انبعثت.
func termsJSON(t []string) *string {
	if t == nil {
		return nil
	}
	clean := make([]string, 0, len(t))
	for _, x := range t {
		if x = strings.TrimSpace(x); x != "" {
			clean = append(clean, x)
		}
	}
	b, _ := json.Marshal(clean)
	s := string(b)
	return &s
}

// quotationLayout (دازاي 11-06): PROJECT = «عرض مشاريع»، وأي شي ثاني = العرض الكلاسيكي.
func quotationLayout(l *string) string {
	if l != nil && *l == "PROJECT" {
		return "PROJECT"
	}
	return "CLASSIC"
}

// rawJSON يحوّل JSON خام لنص للقاعدة (nil = ما يتغيّر).
func rawJSON(r *json.RawMessage) *string {
	if r == nil || len(*r) == 0 || string(*r) == "null" {
		return nil
	}
	s := string(*r)
	return &s
}

// QuotationDefaultValidityDays صلاحية العرض إذا المنشئ ما حدّدها.
const QuotationDefaultValidityDays = "15"

// ExpiringQuotation عرض جديد/مرسل قرّب ينتهي وبعده ما انبّه عليه.
type ExpiringQuotation struct {
	ID              string    `db:"id"`
	QuotationNumber string    `db:"quotationNumber"`
	CustomerName    string    `db:"customerName"`
	CreatorID       string    `db:"createdByEmployeeId"`
	ValidUntil      time.Time `db:"validUntil"`
}

// ClaimExpiringQuotations (ع) 11-07: العروض الي باقي عليها يومين أو أقل (أو انتهت
// خلال آخر أسبوع) وبعدها ما انقبلت ولا انرفضت. يأشّرها «انبّه» بنفس الاستعلام
// حتى ما تتكرر الرسالة. القديم من أسبوع وأكثر ما ينبّه (لا نغرق المنشئ بالقديم).
func (r *QuotationRepository) ClaimExpiringQuotations() ([]ExpiringQuotation, error) {
	rows := []ExpiringQuotation{}
	err := r.db.Select(&rows, `
		UPDATE "Quotation" SET "expiryRemindedAt" = now()
		WHERE status IN ('NEW', 'SENT') AND "expiryRemindedAt" IS NULL
		  AND "validUntil" IS NOT NULL
		  AND "validUntil" <= baghdad_today() + 2 AND "validUntil" >= baghdad_today() - 7
		RETURNING id, "quotationNumber", "customerName", "createdByEmployeeId", "validUntil"`)
	return rows, err
}

// ═══ بلاغ #33 (مؤمل 11-12): عرض انسوّى قبل ما الزبون يصعد مشروع — يرتبط بالمشروع بعدين ═══

// LinkCandidate عرض بلا مشروع ينفع يرتبط.
type LinkCandidate struct {
	ID              string    `db:"id" json:"id"`
	QuotationNumber string    `db:"quotationNumber" json:"quotationNumber"`
	CustomerName    string    `db:"customerName" json:"customerName"`
	CustomerPhone   *string   `db:"customerPhone" json:"customerPhone"`
	NetTotal        float64   `db:"netTotal" json:"netTotal"`
	CreatedAt       time.Time `db:"createdAt" json:"createdAt"`
	Match           bool      `db:"match" json:"match"`
}

// ProjectBasics اسم ورقم زبون المشروع (nil إذا ما موجود).
func (r *QuotationRepository) ProjectBasics(projectID string) (name string, phone string, ok bool) {
	var row struct {
		Name  string  `db:"name"`
		Phone *string `db:"phone"`
	}
	if err := r.db.Get(&row, `SELECT name, phone FROM "Project" WHERE id = $1`, projectID); err != nil {
		return "", "", false
	}
	if row.Phone != nil {
		phone = *row.Phone
	}
	return row.Name, phone, true
}

// LinkCandidates عروض بلا مشروع: نفس الزبون (رقم/اسم) أولاً، ويا بحث برقم العرض أو الاسم.
// ownerID != "" = يشوف عروضه هو بس.
func (r *QuotationRepository) LinkCandidates(name, phone, q, ownerID string) ([]LinkCandidate, error) {
	rows := []LinkCandidate{}
	digits := func(s string) string {
		out := []rune{}
		for _, c := range s {
			if c >= '0' && c <= '9' {
				out = append(out, c)
			}
		}
		s = string(out)
		if len(s) > 10 {
			s = s[len(s)-10:]
		}
		return s
	}
	ph := digits(phone)
	err := r.db.Select(&rows, `
		SELECT id, "quotationNumber", "customerName", "customerPhone", "netTotal", "createdAt",
		       ((length($2) >= 7 AND right(regexp_replace(COALESCE("customerPhone",''), '\D', '', 'g'), 10) = $2)
		        OR lower(trim("customerName")) = lower(trim($1))) AS match
		  FROM "Quotation"
		 WHERE "projectId" IS NULL
		   AND ($4 = '' OR "createdByEmployeeId" = $4)
		   AND ( (length($2) >= 7 AND right(regexp_replace(COALESCE("customerPhone",''), '\D', '', 'g'), 10) = $2)
		      OR lower(trim("customerName")) = lower(trim($1))
		      OR ($3 <> '' AND ("quotationNumber" ILIKE '%' || $3 || '%' OR "customerName" ILIKE '%' || $3 || '%')) )
		 ORDER BY match DESC, "createdAt" DESC
		 LIMIT 30`, name, ph, q, ownerID)
	return rows, err
}

// LinkToProject يربط العرض بالمشروع بس إذا العرض بعده بلا مشروع والمشروع بلا عرض.
func (r *QuotationRepository) LinkToProject(quotationID, projectID string) (bool, error) {
	res, err := r.db.Exec(`UPDATE "Quotation" SET "projectId" = $2
		WHERE id = $1 AND "projectId" IS NULL
		  AND NOT EXISTS (SELECT 1 FROM "Quotation" WHERE "projectId" = $2)`, quotationID, projectID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
