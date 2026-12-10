package legacy

import (
	"encoding/json"
	"strings"
	"time"

	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ 13 أسعار القديم ← بنود وأسعار الخدمات (قرار دازاي 12-10: «أسحبها من أسعار القديم») ═══
//
// قبل: أرشيف بس. هسه البند اللي إله خدمة بالجديد ينشأ بند سعر بخدمته (service_price_items + service_prices)،
// والسعر من يوم الاستيراد ويا سبب «من أسعار القديم — راجعه». المالك يراجعها بصفحة الخدمات.
//   - خيارات فاتورة الخدمة والديكور: بالوحدة، بخدمتها (service_old_id).
//   - كتالوج المنظومات (فاتورة الليدر): بالوحدة، الخدمة من اسم المنظومة.
//   - الشبكات: FLAT بالوحدة · TIERED «مقطوع + زيادة» · BRACKET «سعر الوحدة حسب الكمية» — بخدمة الشبكات.
//   - الأسعار المرجعية للشراء (StandardPrice) وحد العمل الأدنى (ServiceInvoiceRule): أرشيف (مو سعر بند).
//   - سعر أقل من 250 دينار (مثل «1» بالكتالوج) = مو سعر حقيقي ← أرشيف ويا تنبيه، ما نخترع سعر.
//   - معامل التسليك بكتالوج الليدر (category=wiring: 1، 1.5…) مو سعر ← أرشيف بلا تنبيه، وoldui يقراه لمعادلة فاتورة الليدر.
//   - النقل الثاني: البند ما يتعدل (السعر صار يتدار بـv2) — إذا تغيّر بالقديم يطلع تنبيه.

// systemAlias أسماء المنظومات بكتالوج الليدر اللي تختلف عن اسم الخدمة.
var systemAlias = map[string]string{"منظومة الصوت": "انظمة الصوت"}

func normName(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

func (r *run) serviceByName(name string) string {
	n := normName(name)
	if a, ok := systemAlias[n]; ok {
		n = a
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM services WHERE active AND lower(regexp_replace(btrim(name_ar), '\s+', ' ', 'g')) = $1 ORDER BY sort_order LIMIT 1`, n).Scan(&id)
	return id
}

func servicePriceOld(r *run, c *x) (outcome, error) {
	table := c.v("table")
	label := cut(httpx.CleanName(c.v("label")), 120)
	var details struct {
		SystemName string `json:"systemName"`
		Category   string `json:"category"`
		SortOrder  int    `json:"sortOrder"`
		Brackets   []struct {
			UpTo      float64 `json:"upTo"`
			UnitPrice float64 `json:"unitPrice"`
		} `json:"brackets"`
	}
	if d := c.v("details"); d != "" {
		_ = json.Unmarshal([]byte(d), &details)
	}
	if active, err := c.boolOpt("active", true); err != nil {
		return outcome{}, err
	} else if !active {
		return outcome{Kind: "archive"}, nil
	}
	if table == "SystemPriceCatalog" && details.Category == "wiring" {
		// معامل تسليك (1، 1.5…) مو سعر — يبقى بالأرشيف وفاتورة الليدر (oldui) تقراه منه
		return outcome{Kind: "archive"}, nil
	}
	svc := ""
	switch table {
	case "ServiceInvoiceOption", "DecorRate":
		var err error
		if svc, err = c.ref("service_old_id", "services"); err != nil {
			return outcome{}, err
		}
	case "SystemPriceCatalog":
		if svc = r.serviceByName(details.SystemName); svc == "" {
			return outcome{}, rerr("E_SERVICE_UNMAPPED", "details", "المنظومة «%s» ما إلها خدمة بالجديد بنفس الاسم — ضيفها أو صحّح اسمها وعيد الفحص", details.SystemName)
		}
	case "NetworkPriceItem":
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM services WHERE active AND category = 'network' ORDER BY (btrim(name_ar) = 'شبكات') DESC, sort_order LIMIT 1`).Scan(&svc)
		if svc == "" {
			return outcome{}, rerr("E_SERVICE_UNMAPPED", "table", "ماكو خدمة شبكات بالجديد — ضيفها وعيد الفحص")
		}
	default: // StandardPrice، ServiceInvoiceRule: مرجع مو بند سعر
		return outcome{Kind: "archive"}, nil
	}
	if svc == "" {
		return outcome{}, rerr("E_REF_MISSING", "service_old_id", "البند بلا خدمة")
	}
	if runeLen(label) < 2 {
		return outcome{}, rerr("E_TYPE", "label", "اسم البند لازم حرفين فما فوق")
	}
	price, err := c.moneyOpt("price")
	if err != nil {
		return outcome{}, err
	}
	mode, params := "per_unit", map[string]any{}
	switch {
	case table == "NetworkPriceItem" && c.v("mode") == "TIERED":
		inc, err := c.numOpt("included_qty")
		if err != nil {
			return outcome{}, err
		}
		extra, err := c.moneyOpt("extra_per_unit")
		if err != nil {
			return outcome{}, err
		}
		if price == nil || inc == nil || extra == nil || *price <= 0 || *inc <= 0 || *extra <= 0 {
			return outcome{}, rerr("E_PRICE", "price", "«%s»: المقطوع والكمية المشمولة وسعر الزيادة لازم كلهن", label)
		}
		mode, params = "base_extra", map[string]any{"amount": *price, "included": *inc, "extra": *extra}
	case table == "NetworkPriceItem" && c.v("mode") == "BRACKET":
		if len(details.Brackets) == 0 {
			return outcome{}, rerr("E_PRICE", "details", "«%s»: شرائح بلا قيم", label)
		}
		bands := []map[string]any{}
		for i, b := range details.Brackets {
			up := b.UpTo
			if i == len(details.Brackets)-1 {
				up = 0
			}
			bands = append(bands, map[string]any{"upTo": up, "amount": int64(b.UnitPrice)})
		}
		mode, params = "volume", map[string]any{"bands": bands}
	default:
		if price == nil || *price < 250 {
			p := int64(0)
			if price != nil {
				p = *price
			}
			c.warn("W_PRICE_PLACEHOLDER", "price", "«%s» سعره بالقديم %d — مو سعر حقيقي، ما انضاف كبند (ضيفه بسعره من صفحة الخدمات)", label, p)
			return outcome{Kind: "archive"}, nil
		}
		params = map[string]any{"amount": *price}
	}
	unit := cut(httpx.CleanName(c.v("unit")), 30)
	if c.Existing != nil { // البند صار بـv2 — ما نكتب فوگ تعديل المالك
		c.warn("W_PRICE_MANAGED", "price", "«%s» تغيّر بالقديم بعد النقل — سعره بالجديد يتعدل من صفحة الخدمات", label)
		return outcome{Kind: "same", Table: "service_price_items", ID: c.Existing.ID, Data: c.Existing.Data}, nil
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO service_price_items (service_id, code, name_ar, unit_label, mode, sort_order, created_by)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7) RETURNING id`, svc, avgCode(c.OldID), label, unit, mode, details.SortOrder, r.by.ID).Scan(&id); err != nil {
		return outcome{}, dbErr(err)
	}
	pj, _ := json.Marshal(params)
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO service_prices (item_id, params, valid_from, reason, created_by) VALUES ($1, $2, $3, 'من أسعار القديم — راجعه', $4)`,
		id, pj, clock.Format(clock.Day(time.Now())), r.by.ID); err != nil {
		return outcome{}, dbErr(err)
	}
	return outcome{Kind: "created", Table: "service_price_items", ID: id, Created: true, Data: map[string]any{"service": svc, "mode": mode, "params": params, "category": details.Category}}, nil
}
