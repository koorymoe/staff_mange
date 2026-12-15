package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// ═══ 📝 ماتركس يسوي عروض الأسعار (ع/ل — ١٢-١٥) ═══
// «اريد ماتركس يسويلي عروض اسعار… عرض سعر وبروفايل عرض سعر». ماتركس يصير يكدر:
//   - price_lookup / catalog_products: يدوّر سعر المنتج من جدول الأسعار (ما يخمّن).
//   - quotation_draft: يسوي مسودة عرض سعر كاملة بالبنود والأسعار (تنحفظ جديدة، المالك/الموظف
//     يراجعها من شاشة عروض الأسعار ويرسلها — ما تنرسل للزبون من ماتركس).
//   - quotation_profile: يسوي «بروفايل عرض السعر» (البروشور: الخدمات، الضمان، شنو يشمل السعر).
//   - quotation_edit: يعدّل عرض موجود (بنود، خصم، ضريبة، مدة، ملاحظات).
//   - my_quotations: عروض الموظف نفسه.
//
// 🔐 الصلاحيات بالكود مو بالبرومبت: كل أداة تفحص صلاحية الموظف وقت كل رسالة (quotePerms
// يقرا من القاعدة). المنصب لو تغيّر، الأدوات تتغيّر فوراً بلا أسماء ثابتة:
//   - عمل عرض بس (quotation_create): draft فقط — ما يشوف عروض سابقة.
//   - عروضي (quotation_edit_own): draft + edit/profile/my_quotations على عروضه هو.
//   - كل العروض (quotation_manage_all): نفس الشي على كل العروض.
//   والمالك/المدير ياخذون الكل. (الفلتر العام matrixToolAccess يخفي الأداة أصلاً لمن ما عنده
//   صلاحيتها، وهنا فحص ثاني بالخدمة — دفاع بطبقتين.)
//
// ⚠️ الخصوصية: ماتركس ما يطلب اسم الزبون ولا رقمه (قاعدة: لا أسماء زبائن للذكاء الخارجي).
// إذا الموظف ما ذكر الاسم، ينحفظ «يُكمَّل من الشاشة» ويكمله هو. وعروض الموظف تطلع بأرقامها
// بلا أسماء زبائن.

// quotePerms صلاحيات عروض الأسعار للموظف وقت هالرسالة (تُقرأ من القاعدة كل مرة).
func quotePerms(db *sqlx.DB, userID, role string) (canCreate, canEditOwn, canManageAll bool) {
	if model.IsAdminRole(role) {
		return true, true, true
	}
	names := []string{}
	_ = db.Select(&names, `SELECT p.name FROM "EmployeePermission" ep JOIN "Permission" p ON p.id = ep."permissionId"
		WHERE ep."employeeId" = $1 AND p.name IN ($2, $3, $4, 'quotation_system')`, userID, QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll)
	for _, n := range names {
		switch n {
		case QuotationPermManageAll, quotationPermLegacy:
			canManageAll, canEditOwn, canCreate = true, true, true
		case QuotationPermEditOwn:
			canEditOwn, canCreate = true, true
		case QuotationPermCreate:
			canCreate = true
		}
	}
	return
}

// brochureProfile «بروفايل عرض السعر» — يطابق BrochureProfile بالواجهة (utils/brochures.ts).
type brochureProfile struct {
	Services  []string          `json:"services,omitempty"`
	Manual    bool              `json:"manual,omitempty"`
	Theme     string            `json:"theme,omitempty"`
	Warranty  map[string]string `json:"warranty,omitempty"`
	Works     map[string]string `json:"works,omitempty"`
	Highlight string            `json:"highlight,omitempty"`
	Includes  []string          `json:"includes,omitempty"`
}

// brochureServiceKeys مفاتيح خدمات البروشور (utils/brochures.ts). الضمان ينحط لكلهن
// والواجهة تعرضه بس للخدمات الموجودة فعلاً بالعرض — فما نحتاج نكرر كشف الخدمات بالخادم.
var brochureServiceKeys = []string{"network", "cctv", "fire", "computers", "access", "backup", "solar", "smarthome", "intrusion", "maintenance"}

// priceIncludes شنو يشمل السعر (PRICE_INCLUDES بالواجهة).
var priceIncludes = []string{"التجهيز", "التركيب", "البرمجة", "الضمان"}

// quotationBuildTools أدوات ماتركس لعروض الأسعار، محصورة بصلاحيات الموظف هالرسالة.
func quotationBuildTools(db *sqlx.DB, userID, role string) []agentTool {
	if role == "" {
		_ = db.Get(&role, `SELECT role::text FROM "Employee" WHERE id = $1`, userID)
	}
	canCreate, canEditOwn, canManageAll := quotePerms(db, userID, role)
	if !canCreate {
		return nil // ماكو صلاحية عروض أسعار إطلاقاً
	}
	quotes := NewQuotationService(repository.NewQuotationRepository(db), repository.NewPermissionRepository(db))
	str := func(in map[string]any, k string) string { v, _ := in[k].(string); return strings.TrimSpace(v) }
	optPtr := func(in map[string]any, k string) *string {
		if v := str(in, k); v != "" {
			return &v
		}
		return nil
	}

	tools := []agentTool{
		// ── أسعار المنتجات (قراءة) ──
		{Name: "price_lookup",
			Desc:  "دوّر على سعر منتج أو خدمة بجدول أسعار الشركة (المنتجات والأسعار القياسية). استعملها قبل quotation_draft حتى تحط أسعار حقيقية — لا تخمّن سعر.",
			Props: map[string]any{"query": map[string]any{"type": "string", "description": "اسم المنتج أو جزء منه (مثل: كاميرا 4 ميگا، بطارية، جي بي اس)"}},
			Req:   []string{"query"},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				q := str(in, "query")
				if q == "" {
					return "", fmt.Errorf("اكتب اسم المنتج")
				}
				rows := []struct {
					Name  string   `db:"name"`
					Model *string  `db:"model"`
					Unit  *string  `db:"unit"`
					Price *float64 `db:"price"`
					Src   string   `db:"src"`
				}{}
				if err := db.Select(&rows, `
					SELECT name, "modelName" AS model, unit, "defaultPrice" AS price, 'منتج' AS src FROM "Product" WHERE name ILIKE '%' || $1 || '%' OR "modelName" ILIKE '%' || $1 || '%'
					UNION ALL
					SELECT product AS name, NULL AS model, NULL AS unit, price, 'سعر قياسي' AS src FROM "StandardPrice" WHERE product ILIKE '%' || $1 || '%'
					LIMIT 15`, q); err != nil {
					return "", err
				}
				if len(rows) == 0 {
					return "ما لكيت سعر لـ«" + q + "» بجدول الأسعار. اطلب من الموظف السعر، لا تخمّن.", nil
				}
				var b strings.Builder
				for _, r := range rows {
					p := "بلا سعر"
					if r.Price != nil && *r.Price > 0 {
						p = money(*r.Price)
					}
					extra := ""
					if r.Model != nil && *r.Model != "" {
						extra += " · " + *r.Model
					}
					if r.Unit != nil && *r.Unit != "" {
						extra += " / " + *r.Unit
					}
					fmt.Fprintf(&b, "- %s: %s%s (%s)\n", r.Name, p, extra, r.Src)
				}
				return b.String(), nil
			}},

		// ── كتالوج المنتجات بلا أسعار (قراءة) — حتى يقترح الخيارات المناسبة ──
		{Name: "catalog_products",
			Desc:  "أسماء وموديلات ومواصفات منتجات كتالوج الشركة (بلا أسعار — الأسعار من price_lookup). استعملها حتى تعرف شنو متوفر وتقترح الخيارات المناسبة للعرض.",
			Props: map[string]any{"query": map[string]any{"type": "string", "description": "فلتر اختياري باسم أو صنف"}},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				q := str(in, "query")
				rows := []struct {
					Name  string  `db:"name"`
					Model *string `db:"modelName"`
					Specs *string `db:"specs"`
					Unit  *string `db:"unit"`
				}{}
				if err := db.Select(&rows, `SELECT p.name, p."modelName", p.specs, p.unit FROM "Product" p
					WHERE $1 = '' OR p.name ILIKE '%' || $1 || '%' OR p."modelName" ILIKE '%' || $1 || '%' OR COALESCE(p.specs,'') ILIKE '%' || $1 || '%'
					ORDER BY p.name LIMIT 60`, q); err != nil {
					return "", err
				}
				if len(rows) == 0 {
					return "ماكو منتجات بهالاسم بالكتالوج.", nil
				}
				var b strings.Builder
				for _, r := range rows {
					line := "- " + r.Name
					if r.Model != nil && *r.Model != "" {
						line += " · " + *r.Model
					}
					if r.Unit != nil && *r.Unit != "" {
						line += " / " + *r.Unit
					}
					if r.Specs != nil && strings.TrimSpace(*r.Specs) != "" {
						s := strings.TrimSpace(*r.Specs)
						if len([]rune(s)) > 80 {
							s = string([]rune(s)[:80]) + "…"
						}
						line += " — " + s
					}
					b.WriteString(line + "\n")
				}
				return b.String(), nil
			}},

		// ── مسودة عرض سعر (كتابة — بصلاحية الإنشاء) ──
		{Name: "quotation_draft",
			Desc: "سوّي مسودة عرض سعر جديدة (ما تنرسل للزبون — تنحفظ جديدة والموظف يراجعها ويرسلها من شاشة عروض الأسعار). لازم بند واحد على الأقل بسعر حقيقي من price_lookup. لا تطلب اسم الزبون ولا رقمه — إذا ما ذكرهن الموظف، يُكمَّلون من الشاشة. layout=PROJECT = «عرض مشاريع» (غلاف وفصول ومواصفات من الكتالوج) للمشاريع الكبيرة، واكتب cover_title وcategory لكل بند.",
			Props: map[string]any{
				"customer_name":  map[string]any{"type": "string", "description": "اختياري — لا تطلبه؛ إذا ذكره الموظف بس"},
				"project_name":   map[string]any{"type": "string", "description": "اسم المشروع أو وصف قصير"},
				"notes":          map[string]any{"type": "string"},
				"layout":         map[string]any{"type": "string", "enum": []string{"CLASSIC", "PROJECT"}},
				"cover_label":    map[string]any{"type": "string", "description": "السطر الصغير فوق العنوان (عرض مشاريع)"},
				"cover_title":    map[string]any{"type": "string", "description": "عنوان الغلاف (عرض مشاريع)"},
				"cover_subtitle": map[string]any{"type": "string", "description": "وصف الغلاف بجملة (عرض مشاريع)"},
				"discount_percent": map[string]any{"type": "number", "description": "نسبة خصم اختيارية ٠-١٠٠"},
				"items": map[string]any{"type": "array", "items": map[string]any{"type": "object",
					"properties": map[string]any{
						"name":       map[string]any{"type": "string"},
						"unit":       map[string]any{"type": "string"},
						"quantity":   map[string]any{"type": "integer"},
						"unit_price": map[string]any{"type": "number"},
						"category":   map[string]any{"type": "string", "description": "الفصل (لعرض المشاريع)"},
					}, "required": []string{"name", "quantity", "unit_price"}}},
			},
			Req: []string{"items"},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				if !canCreate {
					return "", fmt.Errorf("ما عندك صلاحية عمل عرض سعر")
				}
				cust := str(in, "customer_name")
				if cust == "" {
					cust = "يُكمَّل من الشاشة" // ماتركس ما يطلب اسم الزبون — الموظف يكمله
				}
				req := model.CreateQuotationRequest{CustomerName: cust, CreatedByEmployeeID: userID,
					ProjectName: optPtr(in, "project_name")}
				note := "📝 مسودة من " + model.AgentName("MATRIX") + " — راجعها قبل الإرسال."
				if n := optPtr(in, "notes"); n != nil {
					note += "\n" + *n
				}
				req.Notes = &note
				if dp, ok := in["discount_percent"].(float64); ok {
					req.DiscountPercent = &dp
				}
				project := str(in, "layout") == "PROJECT"
				if project {
					l := "PROJECT"
					req.Layout = &l
					cov := map[string]string{"label": str(in, "cover_label"), "title": str(in, "cover_title"), "subtitle": str(in, "cover_subtitle"), "city": "Karbala, Iraq"}
					if cov["label"] == "" && req.ProjectName != nil {
						cov["label"] = *req.ProjectName
					}
					cb, _ := json.Marshal(cov)
					cr := json.RawMessage(cb)
					req.Cover = &cr
				}
				raw, _ := in["items"].([]any)
				var total float64
				for _, it := range raw {
					m, _ := it.(map[string]any)
					name := strings.TrimSpace(fmt.Sprint(m["name"]))
					qty, _ := m["quantity"].(float64)
					price, _ := m["unit_price"].(float64)
					if name == "" || qty <= 0 || price < 0 {
						return "", fmt.Errorf("بند ناقص (الاسم أو الكمية أو السعر): %v", m)
					}
					item := model.QuotationItemInput{ProductName: name, Quantity: int(qty), UnitPrice: price}
					if u, ok := m["unit"].(string); ok && strings.TrimSpace(u) != "" {
						u = strings.TrimSpace(u)
						item.Unit = &u
					}
					if project {
						fillFromCatalog(db, &item, strings.TrimSpace(fmt.Sprint(m["category"])))
					}
					req.Items = append(req.Items, item)
					total += qty * price
				}
				if len(req.Items) == 0 {
					return "", fmt.Errorf("لا توجد بنود في العرض")
				}
				q, err := quotes.Create(req, userID, role)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("انحفظت مسودة العرض %s: %d بند، المجموع %s. ما انرسلت للزبون — تنفتح من «عروض الأسعار» ويكمّل الزبون والمراجعة من الشاشة.",
					q.QuotationNumber, len(req.Items), money(total)), nil
			}},
	}

	// ── أدوات الاطلاع/التعديل: بس لـ«عروضي» و«كل العروض» (مو للإنشاء فقط) ──
	if canEditOwn || canManageAll {
		tools = append(tools,
			// بروفايل عرض السعر (البروشور)
			agentTool{Name: "quotation_profile",
				Desc: "سوّي «بروفايل عرض السعر» (البروشور الأولي): شنو يشمل السعر، شكل الصفحات، نص الضمان، وفقرة منهجية مميزة. يشتغل على عرض موجود (برقمه). الخدمات تنكشف تلقائياً من بنود العرض.",
				Props: map[string]any{
					"quotation_number": map[string]any{"type": "string", "description": "رقم العرض مثل Q-2026-0042"},
					"includes":         map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": priceIncludes}, "description": "شنو يشمل السعر (فاضي = الكل): " + strings.Join(priceIncludes, "، ")},
					"theme":            map[string]any{"type": "string", "enum": []string{"slides", "brochure", "classic"}, "description": "شكل صفحات البروشور"},
					"warranty":         map[string]any{"type": "string", "description": "نص الضمان وما بعد البيع (يطلع للخدمات الموجودة بالعرض)"},
					"highlight":        map[string]any{"type": "string", "description": "فقرة مميزة أسفل منهجية التنفيذ"},
				},
				Req: []string{"quotation_number"},
				Run: func(in map[string]any, _ *nameMask) (string, error) {
					id, number, err := resolveQuotationRef(db, str(in, "quotation_number"))
					if err != nil {
						return "", err
					}
					prof := brochureProfile{Theme: "slides"}
					if t := str(in, "theme"); t == "slides" || t == "brochure" || t == "classic" {
						prof.Theme = t
					}
					if inc, ok := in["includes"].([]any); ok && len(inc) > 0 {
						for _, x := range inc {
							v := strings.TrimSpace(fmt.Sprint(x))
							for _, allowed := range priceIncludes {
								if v == allowed {
									prof.Includes = append(prof.Includes, v)
								}
							}
						}
					}
					if w := str(in, "warranty"); w != "" {
						prof.Warranty = map[string]string{}
						for _, k := range brochureServiceKeys {
							prof.Warranty[k] = w
						}
					}
					prof.Highlight = str(in, "highlight")
					buf, _ := json.Marshal(prof)
					if err := quotes.SaveProfile(id, userID, role, buf); err != nil {
						return "", err
					}
					return "انحفظ بروفايل العرض " + number + ". يفتحه الموظف من «بروفايل العرض» بشاشة عروض الأسعار ويراجعه ويطبعه.", nil
				}},

			// تعديل عرض موجود
			agentTool{Name: "quotation_edit",
				Desc: "عدّل عرض سعر موجود (برقمه): بنود (إضافة/تعديل/حذف بالاسم أو استبدال الكل)، خصم، ضريبة، مدة، ملاحظات. بس على عرض يحق لك تعديله.",
				Props: map[string]any{
					"quotation_number": map[string]any{"type": "string", "description": "رقم العرض"},
					"discount_percent": map[string]any{"type": "number"},
					"tax_percent":      map[string]any{"type": "number"},
					"duration":         map[string]any{"type": "string"},
					"notes":            map[string]any{"type": "string"},
					"replace_items":    map[string]any{"type": "boolean", "description": "true = البنود الجديدة بدل كل البنود"},
					"items": map[string]any{"type": "array", "description": "بنود تنضاف أو تتعدّل (بالاسم) أو تنشال (remove)", "items": map[string]any{"type": "object",
						"properties": map[string]any{
							"name":       map[string]any{"type": "string"},
							"unit":       map[string]any{"type": "string"},
							"quantity":   map[string]any{"type": "integer"},
							"unit_price": map[string]any{"type": "number"},
							"category":   map[string]any{"type": "string"},
							"remove":     map[string]any{"type": "boolean"},
						}, "required": []string{"name"}}},
				},
				Req: []string{"quotation_number"},
				Run: func(in map[string]any, _ *nameMask) (string, error) {
					id, number, err := resolveQuotationRef(db, str(in, "quotation_number"))
					if err != nil {
						return "", err
					}
					existing, err := quotes.Get(id, userID, role)
					if err != nil {
						return "", err // ErrQuotationHidden = «غير موجود» بلا كشف
					}
					req := model.UpdateQuotationRequest{Duration: optPtr(in, "duration"), Notes: optPtr(in, "notes")}
					if dp, ok := in["discount_percent"].(float64); ok {
						req.DiscountPercent = &dp
					}
					if tp, ok := in["tax_percent"].(float64); ok {
						req.TaxPercent = &tp
					}
					changes, _ := in["items"].([]any)
					replace, _ := in["replace_items"].(bool)
					if len(changes) > 0 || replace {
						items := []model.QuotationItemInput{}
						if !replace {
							for _, it := range existing.Items {
								items = append(items, model.QuotationItemInput{ProductName: it.ProductName, Unit: it.Unit, Quantity: it.Quantity,
									UnitPrice: it.UnitPrice, ModelName: it.ModelName, Specs: it.Specs, Category: it.Category, ImageBase64: it.ImageBase64})
							}
						}
						items, err = applyItemChanges(items, changes)
						if err != nil {
							return "", err
						}
						if len(items) == 0 {
							return "", fmt.Errorf("العرض ما يصير يبقى بلا بنود")
						}
						req.Items = items
					}
					q, err := quotes.Update(id, userID, role, req)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("انعدّل العرض %s: %d بند، الصافي %s. النسخة القديمة انحفظت مؤرشفة.", number, len(q.Items), money(q.NetTotal)), nil
				}},

			// عروض الموظف نفسه (بلا أسماء زبائن)
			agentTool{Name: "my_quotations",
				Desc:  "عروض الأسعار الي تخصك (أو الكل إذا عندك صلاحية كل العروض): رقم العرض وحالته وعدد بنوده وصافيه وتاريخه — بلا أسماء زبائن. للسؤال «شنو عروضي / آخر عروض سويتها».",
				Props: map[string]any{"search": map[string]any{"type": "string", "description": "فلتر اختياري برقم العرض"}},
				Run: func(in map[string]any, _ *nameMask) (string, error) {
					list, err := quotes.List(userID, role, str(in, "search"))
					if err != nil {
						return "", err
					}
					if len(list) == 0 {
						return "ماكو عروض تخصك.", nil
					}
					var b strings.Builder
					for i, q := range list {
						if i >= 30 {
							fmt.Fprintf(&b, "… و%d غيرها\n", len(list)-30)
							break
						}
						fmt.Fprintf(&b, "- %s · %s · %d بند · صافي %s · %s\n",
							q.QuotationNumber, quoteStatusLabel(q.Status), len(q.Items), money(q.NetTotal), bagh(q.CreatedAt).Format("2006-01-02"))
					}
					return b.String(), nil
				}},
		)
	}
	return tools
}

// resolveQuotationRef رقم العرض (أو id) ← id + رقم. بلا كشف بيانات الزبون.
func resolveQuotationRef(db *sqlx.DB, ref string) (id, number string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", fmt.Errorf("اكتب رقم العرض")
	}
	var row struct {
		ID     string `db:"id"`
		Number string `db:"quotationNumber"`
	}
	if e := db.Get(&row, `SELECT id, "quotationNumber" FROM "Quotation" WHERE id = $1 OR "quotationNumber" = $1 LIMIT 1`, ref); e != nil {
		return "", "", fmt.Errorf("عرض السعر غير موجود")
	}
	return row.ID, row.Number, nil
}

// applyItemChanges يطبّق إضافة/تعديل/حذف البنود بالاسم على قائمة البنود.
func applyItemChanges(items []model.QuotationItemInput, changes []any) ([]model.QuotationItemInput, error) {
	setP := func(dst **string, v string) {
		if strings.TrimSpace(v) != "" {
			s := strings.TrimSpace(v)
			*dst = &s
		}
	}
	for _, ch := range changes {
		m, _ := ch.(map[string]any)
		name := strings.TrimSpace(fmt.Sprint(m["name"]))
		if name == "" || name == "<nil>" {
			return nil, fmt.Errorf("بند بلا اسم")
		}
		idx := -1
		for i := range items {
			if strings.EqualFold(strings.TrimSpace(items[i].ProductName), name) {
				idx = i
				break
			}
		}
		if rm, _ := m["remove"].(bool); rm {
			if idx >= 0 {
				items = append(items[:idx], items[idx+1:]...)
			}
			continue
		}
		if idx < 0 {
			items = append(items, model.QuotationItemInput{ProductName: name, Quantity: 1})
			idx = len(items) - 1
		}
		it := &items[idx]
		if u, ok := m["unit"].(string); ok {
			setP(&it.Unit, u)
		}
		if c, ok := m["category"].(string); ok {
			setP(&it.Category, c)
		}
		if qf, ok := m["quantity"].(float64); ok {
			it.Quantity = int(qf)
		}
		if pf, ok := m["unit_price"].(float64); ok {
			if pf < 0 {
				return nil, fmt.Errorf("السعر ما يصير سالب")
			}
			it.UnitPrice = pf
		}
	}
	return items, nil
}

// quoteStatusLabel حالة العرض بالعربي القصير.
func quoteStatusLabel(s string) string {
	switch strings.ToUpper(s) {
	case "NEW", "":
		return "مسودة"
	case "SENT":
		return "مُرسل"
	case "ACCEPTED":
		return "مقبول"
	case "REJECTED":
		return "مرفوض"
	case "EXPIRED":
		return "منتهي"
	}
	return s
}
