package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/xuri/excelize/v2"
)

// ═══ إكسل أسعار النظام القديم — لمراجعة دازاي قبل إدخالها بـv2 ═══
//
// قواعد الخدمات ٣.٣ (دازاي 12-03): «الأسعار الحالية تنطلع من النظام القديم
// بجدول، دازاي يراجعها ويصححها، وبعدين تندخل بـv2».
// قراءة بس (SELECT)، للمالك وحده (requireOwner → 404 لغيره).
// عمود «يقابله بـv2» يگول أي نمط سعر بـv2 يطابق البند بالضبط، وإذا ماكو.
type OldPricesExportHandler struct{ db *sqlx.DB }

func NewOldPricesExportHandler(db *sqlx.DB) *OldPricesExportHandler {
	return &OldPricesExportHandler{db: db}
}

type oldPriceSheet struct {
	name   string
	header []string
	sql    string
	row    func(v []any) []any // يرتّب الصف ويضيف أعمدة المقابلة
}

func opStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func opNum(v any) any {
	switch x := v.(type) {
	case []byte: // NUMERIC يجي نص
		var f float64
		if _, err := fmt.Sscan(string(x), &f); err == nil {
			return f
		}
		return string(x)
	case nil:
		return ""
	default:
		return x
	}
}

func opBool(v any) string {
	if b, ok := v.(bool); ok && b {
		return "نعم"
	}
	return "لا"
}

var oldPriceSheets = []oldPriceSheet{
	{
		name:   "الخدمات",
		header: []string{"الخدمة", "التصنيف", "الشعبة", "نوع الفاتورة", "وقت الالتزام (ساعات)", "أقل صور", "تفاصيل أجهزة", "الورق على المسؤول", "المهارات"},
		sql: `SELECT s.name, s.category, s.division, s."serviceKind", s."slaHours", s."minPhotos", s."requiresDeviceInfo", s."managerHandlesPaperwork",
			COALESCE((SELECT string_agg(k.name, '، ' ORDER BY k.name) FROM "Skill" k WHERE k."serviceId" = s.id), '')
			FROM "Service" s ORDER BY s.division, s.name`,
		row: func(v []any) []any {
			return []any{opStr(v[0]), opStr(v[1]), opStr(v[2]), opStr(v[3]), v[4], v[5], opBool(v[6]), opBool(v[7]), opStr(v[8])}
		},
	},
	{
		name:   "خيارات الفاتورة",
		header: []string{"الخدمة", "البند", "الوحدة", "سعر الوحدة", "يقابله بـv2"},
		sql: `SELECT s.name, o.label, o.unit, o."unitPrice" FROM "ServiceInvoiceOption" o JOIN "Service" s ON s.id = o."serviceId"
			ORDER BY s.name, o."sortOrder", o.label`,
		row: func(v []any) []any {
			return []any{opStr(v[0]), opStr(v[1]), opStr(v[2]), opNum(v[3]), "بالوحدة"}
		},
	},
	{
		name:   "الشبكات",
		header: []string{"البند", "الوحدة", "النمط القديم", "المبلغ", "الكمية المشمولة", "سعر الزيادة", "الشرائح", "ملاحظة", "فعال", "يقابله بـv2"},
		sql:    `SELECT label, unit, "pricingMode", "basePrice", "includedQty", "extraPerUnit", brackets, note, active FROM "NetworkPriceItem" ORDER BY "sortOrder", label`,
		row: func(v []any) []any {
			mode := opStr(v[2])
			match := map[string]string{
				"FLAT":    "بالوحدة",
				"TIERED":  "⚠️ لا يوجد نمط يطابقه: مبلغ مقطوع حتى الكمية المشمولة + سعر لكل وحدة زائدة",
				"BRACKET": "⚠️ لا يوجد نمط يطابقه: كل الكمية بسعر الشريحة التي تقع فيها",
			}[mode]
			var bs []struct {
				UpTo      float64 `json:"upTo"`
				UnitPrice float64 `json:"unitPrice"`
			}
			_ = json.Unmarshal([]byte(opStr(v[6])), &bs)
			parts := []string{}
			for _, b := range bs {
				lim := "وأكثر"
				if b.UpTo > 0 {
					lim = fmt.Sprintf("حتى %g", b.UpTo)
				}
				parts = append(parts, fmt.Sprintf("%s: %g", lim, b.UnitPrice))
			}
			return []any{opStr(v[0]), opStr(v[1]), mode, opNum(v[3]), opNum(v[4]), opNum(v[5]), strings.Join(parts, " · "), opStr(v[7]), opBool(v[8]), match}
		},
	},
	{
		name:   "الديكور",
		header: []string{"الخدمة", "البند", "الوحدة", "السعر", "فعال", "يقابله بـv2"},
		sql:    `SELECT s.name, d.name, d.unit, d.price, d.active FROM "DecorRate" d JOIN "Service" s ON s.id = d."serviceId" ORDER BY s.name, d.name`,
		row: func(v []any) []any {
			return []any{opStr(v[0]), opStr(v[1]), opStr(v[2]), opNum(v[3]), opBool(v[4]), "بالوحدة"}
		},
	},
	{
		name:   "المنظومات (فاتورة الليدر)",
		header: []string{"المنظومة", "البند", "النوع", "القيمة", "ملاحظة"},
		sql:    `SELECT "systemName", "itemName", category, value FROM "SystemPriceCatalog" ORDER BY "systemName", category, "itemName"`,
		row: func(v []any) []any {
			kind := map[string]string{"install": "تركيب", "wiring": "تمديد", "programming": "برمجة"}[opStr(v[2])]
			return []any{opStr(v[0]), opStr(v[1]), kind, opNum(v[3]), "من فاتورة الليدر — تأكد أنه سعر للزبون لا كلفة"}
		},
	},
	{
		name:   "اشتراك GPS",
		header: []string{"المدة", "السعر", "يقابله بـv2"},
		sql:    `SELECT "subscriptionType"::text, price FROM "GpsSubscriptionPrice" ORDER BY price`,
		row: func(v []any) []any {
			d := map[string]string{"THREE_MONTHS": "3 أشهر", "SIX_MONTHS": "6 أشهر", "YEARLY": "سنة"}[opStr(v[0])]
			return []any{d, opNum(v[1]), "ثابت (بند لكل مدة)"}
		},
	},
	{
		name:   "مواد الشد",
		header: []string{"المادة", "الكود", "سعر البيع"},
		sql:    `SELECT name, code, "sellPrice" FROM "Material" ORDER BY name`,
		row:    func(v []any) []any { return []any{opStr(v[0]), opStr(v[1]), opNum(v[2])} },
	},
}

// GET /api/owner/old-prices.xlsx
func (h *OldPricesExportHandler) Export(w http.ResponseWriter, r *http.Request) {
	f := excelize.NewFile()
	defer f.Close()
	body, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Horizontal: "right", WrapText: true}})
	for i, sh := range oldPriceSheets {
		if i == 0 {
			_ = f.SetSheetName("Sheet1", sh.name)
		} else if _, err := f.NewSheet(sh.name); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر تجهيز الإكسل")
			return
		}
		_ = f.SetSheetView(sh.name, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
		for c, head := range sh.header {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = f.SetCellValue(sh.name, cell, head)
		}
		last, _ := excelize.ColumnNumberToName(len(sh.header))
		setExcelHeaderStyle(f, sh.name, last)
		_ = f.SetColWidth(sh.name, "A", last, 22)

		rows, err := h.db.Queryx(sh.sql)
		if err != nil {
			// جدول مو موجود بهالنسخة: نكتبها بالورقة بدل ما يفشل الملف كله
			_ = f.SetCellValue(sh.name, "A2", "تعذرت القراءة: "+err.Error())
			continue
		}
		n := 2
		for rows.Next() {
			v, err := rows.SliceScan()
			if err != nil {
				break
			}
			for c, val := range sh.row(v) {
				cell, _ := excelize.CoordinatesToCellName(c+1, n)
				_ = f.SetCellValue(sh.name, cell, val)
			}
			n++
		}
		rows.Close()
		if n > 2 {
			end, _ := excelize.CoordinatesToCellName(len(sh.header), n-1)
			_ = f.SetCellStyle(sh.name, "A2", end, body)
		}
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="old-prices.xlsx"`)
	_ = f.Write(w)
}
