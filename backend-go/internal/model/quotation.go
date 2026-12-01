package model

import (
	"encoding/json"
	"time"
)

type Quotation struct {
	ID              string  `db:"id" json:"id"`
	QuotationNumber string  `db:"quotationNumber" json:"quotationNumber"`
	CustomerName    string  `db:"customerName" json:"customerName"`
	CustomerPhone   *string `db:"customerPhone" json:"customerPhone"`
	CustomerAddress *string `db:"customerAddress" json:"customerAddress"`
	ProjectName     *string `db:"projectName" json:"projectName"`
	ProjectID       *string `db:"projectId" json:"projectId"`
	GrandTotal      float64 `db:"grandTotal" json:"grandTotal"`
	DiscountPercent float64 `db:"discountPercent" json:"discountPercent"`
	DiscountValue   float64 `db:"discountValue" json:"discountValue"`
	NetTotal        float64 `db:"netTotal" json:"netTotal"`
	// بلاغ #66 (11-30): ضريبة نسبة من المبلغ بعد الخصم وتنضاف على الصافي
	TaxPercent float64 `db:"taxPercent" json:"taxPercent"`
	TaxValue   float64 `db:"taxValue" json:"taxValue"`
	Notes      *string `db:"notes" json:"notes"`
	Duration   *string `db:"duration" json:"duration"`
	// (ع) 10-14: شروط هذا العرض (مصفوفة نصوص) — null = الشروط الافتراضية
	Terms *json.RawMessage `db:"terms" json:"terms"`
	// (دازاي 11-06) «عرض مشاريع»: الشكل (CLASSIC/PROJECT)، والغلاف، والملحق الفني
	Layout string           `db:"layout" json:"layout"`
	Cover  *json.RawMessage `db:"cover" json:"cover"`
	Annex  *json.RawMessage `db:"annex" json:"annex"`
	Status string           `db:"status" json:"status"`
	// (ع) 11-07: صلاحية العرض — بعدها السعر يحتاج تأكيد. وتنبيه للمنشئ قبل يومين.
	ValidUntil *time.Time `db:"validUntil" json:"validUntil"`
	// بلاغ #61 (11-27): خانة توقيع الزبون بالمطبوع — للعروض الي تنضاف للعقود
	CustomerSignature bool       `db:"customerSignature" json:"customerSignature"`
	ExpiryRemindedAt  *time.Time `db:"expiryRemindedAt" json:"-"`
	// (دازاي 11-30) «بروشور عرض السعر الأولي»: الخدمات المختارة وترتيبها والضمان والأعمال المماثلة
	Profile             *json.RawMessage `db:"profile" json:"profile"`
	CreatedByEmployeeID string           `db:"createdByEmployeeId" json:"-"`
	CreatedAt           time.Time        `db:"createdAt" json:"createdAt"`

	Items             []QuotationItem `db:"-" json:"items"`
	CreatedByEmployee *EmployeeBrief  `db:"-" json:"createdByEmployee"`
}

type QuotationItem struct {
	ID          string `db:"id" json:"id"`
	QuotationID string `db:"quotationId" json:"quotationId"`
	// مرجع صورة المنتج وقت إصدار العرض (مسار ملف أو data: قديمة).
	// ⚠️ عمود بالجدول → لازم حقل هنا (الجلب SELECT *).
	ImageBase64 *string `db:"imageBase64" json:"imageBase64"`
	ProductName string  `db:"productName" json:"productName"`
	Unit        *string `db:"unit" json:"unit"`
	Quantity    int     `db:"quantity" json:"quantity"`
	UnitPrice   float64 `db:"unitPrice" json:"unitPrice"`
	TotalPrice  float64 `db:"totalPrice" json:"totalPrice"`
	// SortIndex ترتيب البند بالعرض — محله بالقائمة الي انحفظت.
	// ⚠️ عمود بالجدول → لازم حقل هنا (الجلب SELECT *).
	SortIndex int `db:"sortIndex" json:"sortIndex"`
	// (دازاي 11-06) عرض مشاريع: الموديل والمواصفات (نسخة وقت العرض) والفصل
	ModelName *string `db:"modelName" json:"modelName"`
	Specs     *string `db:"specs" json:"specs"`
	Category  *string `db:"category" json:"category"`
}

type QuotationItemInput struct {
	// صورة المنتج تنتنسخ بالعرض وقت الحفظ: العرض وثيقة انرسلت للزبون
	// بتاريخ معيّن، فلو تغيّرت صورة المنتج بعدين ما تتغيّر الوثيقة.
	ImageBase64 *string `json:"imageBase64"`
	ProductName string  `json:"productName"`
	Unit        *string `json:"unit"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unitPrice"`
	ModelName   *string `json:"modelName"`
	Specs       *string `json:"specs"`
	Category    *string `json:"category"`
}

type CreateQuotationRequest struct {
	CustomerName        string               `json:"customerName"`
	CustomerPhone       *string              `json:"customerPhone"`
	CustomerAddress     *string              `json:"customerAddress"`
	ProjectName         *string              `json:"projectName"`
	ProjectID           *string              `json:"projectId"`
	Items               []QuotationItemInput `json:"items"`
	DiscountPercent     *float64             `json:"discountPercent"`
	TaxPercent          *float64             `json:"taxPercent"`
	Notes               *string              `json:"notes"`
	Duration            *string              `json:"duration"`
	Terms               []string             `json:"terms"`
	Layout              *string              `json:"layout"`
	Cover               *json.RawMessage     `json:"cover"`
	Annex               *json.RawMessage     `json:"annex"`
	CreatedByEmployeeID string               `json:"createdByEmployeeId"`
	// ValidUntil YYYY-MM-DD — فاضي = ١٥ يوم من اليوم
	ValidUntil        *string `json:"validUntil"`
	CustomerSignature bool    `json:"customerSignature"`
}

type UpdateQuotationRequest struct {
	CustomerName    *string              `json:"customerName"`
	CustomerPhone   *string              `json:"customerPhone"`
	CustomerAddress *string              `json:"customerAddress"`
	ProjectName     *string              `json:"projectName"`
	DiscountPercent *float64             `json:"discountPercent"`
	TaxPercent      *float64             `json:"taxPercent"`
	Notes           *string              `json:"notes"`
	Duration        *string              `json:"duration"`
	Status          *string              `json:"status"`
	Terms           []string             `json:"terms"`
	Items           []QuotationItemInput `json:"items"`
	Cover           *json.RawMessage     `json:"cover"`
	Annex           *json.RawMessage     `json:"annex"`
	ValidUntil      *string              `json:"validUntil"`
	// nil = بلا تغيير
	CustomerSignature *bool `json:"customerSignature"`
}

// ═══ نسخة مؤرشفة من عرض سعر ═══
//
// (ع): «أريد ينحفظ بدل القديم بس القديم يضل مؤرشف بغير مكان».
//
// Snapshot لقطة كاملة بـJSON للعرض مثل ما كان قبل التعديل — الرأس
// والبنود بترتيبهن وأسعارهن. نص خام مقصود: الوثيقة تُقرا ما تُعدَّل.
type QuotationVersion struct {
	ID             string    `db:"id" json:"id"`
	QuotationID    string    `db:"quotationId" json:"quotationId"`
	Version        int       `db:"version" json:"version"`
	Snapshot       []byte    `db:"snapshot" json:"snapshot"`
	ArchivedByID   *string   `db:"archivedById" json:"-"`
	ArchivedByName *string   `db:"archivedByName" json:"archivedByName"`
	ArchivedAt     time.Time `db:"archivedAt" json:"archivedAt"`
}
