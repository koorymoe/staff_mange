package legacy

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"alamani/internal/platform/httpx"
)

// ═══ 12 الخدمات: مطابقة بس (الأسعار ما تنشأ — SERVICES ٣.٣) ═══

func service(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	var id, code string
	if v := strings.ToLower(c.v("v2_service_code")); v != "" {
		r.tx.QueryRowContext(r.ctx, `SELECT id, code FROM services WHERE code = $1 AND active`, v).Scan(&id, &code)
	}
	if id == "" {
		r.tx.QueryRowContext(r.ctx, `SELECT id, code FROM services WHERE active AND lower(btrim(name_ar)) = lower($1)`, name).Scan(&id, &code)
	}
	if id == "" {
		return outcome{}, rerr("E_SERVICE_UNMAPPED", "v2_service_code", "الخدمة «%s» ما إلها مقابل بالجديد — اكتب رمزها بعمود v2_service_code، أو ضيفها بصفحة الخدمات وعيد الفحص", name)
	}
	return outcome{Kind: "matched", Table: "services", ID: id, Data: map[string]any{"name": name, "v2": code}}, nil
}

// ═══ 15 الزبائن ═══

type custIn struct {
	kind, name, contact, phone, phone2, addr, notes, vipTitle string
	vip                                                       bool
}

func readCustomer(c *x) (custIn, error) {
	var in custIn
	p, ok := normPhone(c.v("phone"))
	if !ok {
		return in, rerr("E_PHONE", "phone", "رقم الهاتف %s مو عراقي صحيح (لازم 07 + 9 أرقام)", c.v("phone"))
	}
	in.phone = p
	in.name = httpx.CleanName(c.v("name"))
	if runeLen(in.name) < 2 || runeLen(in.name) > 160 {
		return in, rerr("E_TYPE", "name", "اسم الزبون لازم 2–160 حرف")
	}
	in.kind = strings.ToLower(c.v("kind"))
	switch in.kind {
	case "":
		in.kind = "person"
	case "person", "org":
	default:
		return in, rerr("E_ENUM", "kind", "kind: «%s» مو من القيم المقبولة (person, org)", c.v("kind"))
	}
	if in.kind == "person" && len(strings.Fields(in.name)) < 4 {
		return in, rerr("E_NAME_4", "name", "اسم الزبون «%s» مو رباعي — كمّله، أو اكتب org بعمود kind إذا شركة/جهة", in.name)
	}
	if in.kind == "org" {
		in.contact = httpx.CleanName(c.v("contact_name"))
		if runeLen(in.contact) < 2 {
			return in, rerr("E_REQUIRED", "contact_name", "الجهة «%s» تحتاج اسم المسؤول بعمود contact_name", in.name)
		}
		in.contact = cut(in.contact, 120)
	}
	if v := c.v("phone2"); v != "" {
		if p2, ok := normPhone(v); ok && p2 != p {
			in.phone2 = p2
		} else if !ok {
			c.warn("E_PHONE", "phone2", "الهاتف الثاني %s مو عراقي صحيح — انشال", v)
		}
	}
	var notes []string
	in.addr = httpx.CleanName(c.v("location"))
	if runeLen(in.addr) > 300 {
		notes = append(notes, "العنوان الكامل: "+in.addr)
		in.addr = cut(in.addr, 300)
		c.warn("W_CUT", "location", "العنوان أطول من 300 حرف — انقص والكامل بالملاحظات")
	}
	if v := c.v("location_url"); v != "" {
		notes = append(notes, "الموقع: "+v)
	}
	if v := c.v("position"); v != "" {
		notes = append(notes, "المنصب: "+v)
	}
	var err error
	if in.vip, err = parseBool("vip", c.v("vip")); err != nil {
		return in, err
	}
	if in.vip {
		in.vipTitle = httpx.CleanName(c.v("vip_title"))
		if runeLen(in.vipTitle) < 2 {
			in.vip, in.vipTitle = false, ""
			notes = append(notes, "VIP بالنظام القديم (بلا لقب)")
			c.warn("W_VIP_NO_TITLE", "vip_title", "الزبون %s VIP بالقديم بلا لقب — دخل عادي والـVIP انكتب بالملاحظات؛ اكتب لقبه وعيد الملف", in.name)
		}
		in.vipTitle = cut(in.vipTitle, 120)
	}
	if v := c.v("vip_note"); v != "" {
		notes = append(notes, "ملاحظة VIP: "+v)
	}
	if n, err := c.intOpt("false_claim_count"); err != nil {
		return in, err
	} else if n != nil && *n > 0 {
		notes = append(notes, fmt.Sprintf("ادعاءات كاذبة بالقديم: %d", *n))
	}
	in.notes = strings.Join(notes, "\n")
	if runeLen(in.notes) > 1000 {
		in.notes = cut(in.notes, 1000)
		c.warn("W_CUT", "", "ملاحظات الزبون أطول من 1000 حرف — انقصت")
	}
	return in, nil
}

func customer(r *run, c *x) (outcome, error) {
	in, err := readCustomer(c)
	if err != nil {
		return outcome{}, err
	}
	data := map[string]any{}
	for _, k := range []string{"lat", "lng", "position"} {
		if v := c.v(k); v != "" {
			data[k] = v
		}
	}
	return upsertCustomer(r, c, in, c.v("customer_code"), data)
}

func upsertCustomer(r *run, c *x, in custIn, oldCode string, data map[string]any) (outcome, error) {
	var vt any
	if in.vip {
		vt = in.vipTitle
	}
	if c.Existing != nil {
		if !c.Existing.Created {
			return outcome{Kind: "same", Table: "customers", ID: c.Existing.ID, Code: oldCode, Data: data}, nil
		}
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE customers SET name = $2, kind = $3, contact_name = $4, phone2 = $5, address_text = $6, notes = $7, vip = $8, vip_title = $9,
			updated_by = $10, updated_at = now() WHERE id::text = $1`, c.Existing.ID, in.name, in.kind, nz(in.contact), nz(in.phone2), nz(in.addr), nz(in.notes), in.vip, vt, r.by.ID); err != nil {
			return outcome{}, err
		}
		return outcome{Kind: "updated", Table: "customers", ID: c.Existing.ID, Code: oldCode, Data: data}, nil
	}
	var id, name string
	r.tx.QueryRowContext(r.ctx, `SELECT id, name FROM customers WHERE phone = $1 AND merged_into IS NULL`, in.phone).Scan(&id, &name)
	if id != "" {
		var other string
		r.tx.QueryRowContext(r.ctx, `SELECT old_id FROM legacy_map WHERE new_table = 'customers' AND new_id = $1 AND created LIMIT 1`, id).Scan(&other)
		if other != "" {
			c.warn("W_DUPLICATE_PHONE", "phone", "الزبون «%s» بنفس هاتف زبون قديم ثاني (%s) — انربط بيه؛ إذا مو نفس الشخص اطلب دمج/فصل يدوي", in.name, other)
		} else {
			c.warn("W_CUSTOMER_LINKED", "phone", "الزبون «%s» موجود بالجديد بنفس الهاتف («%s») — انربط بيه وما تغيّر", in.name, name)
		}
		return outcome{Kind: "linked", Table: "customers", ID: id, Code: oldCode, Data: data}, nil
	}
	created := time.Now()
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		created = *t
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO customers (kind, name, contact_name, phone, phone2, address_text, notes, vip, vip_title, created_by, created_at, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$10) RETURNING id`,
		in.kind, in.name, nz(in.contact), in.phone, nz(in.phone2), nz(in.addr), nz(in.notes), in.vip, vt, r.by.ID, created).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "customers", ID: id, Code: oldCode, Created: true, Data: data}, nil
}

// ═══ 16 زبائن الـGPS (نفس جدول الزبائن) ═══

func gpsCustomer(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(strings.Join([]string{c.v("full_name"), c.v("father_name"), c.v("grandfather_name")}, " "))
	p, ok := normPhone(c.v("phone"))
	if !ok {
		return outcome{}, rerr("E_PHONE", "phone", "رقم الهاتف %s مو عراقي صحيح (لازم 07 + 9 أرقام)", c.v("phone"))
	}
	if len(strings.Fields(name)) < 4 {
		return outcome{}, rerr("E_NAME_4", "full_name", "اسم الزبون «%s» مو رباعي — كمّله، أو اكتب org بعمود kind إذا شركة/جهة", name)
	}
	addr := httpx.CleanName(strings.Trim(c.v("governorate")+" — "+c.v("address"), " —"))
	in := custIn{kind: "person", name: cut(name, 160), phone: p, addr: cut(addr, 300)}
	data := map[string]any{}
	for _, k := range cols("id_card_front_file_old_id id_card_back_file_old_id residence_front_file_old_id residence_back_file_old_id") {
		if fid, err := c.fileID(k, "legacy", "id_card", false); err != nil {
			return outcome{}, err
		} else if fid != "" {
			data[k] = fid
		}
	}
	return upsertCustomer(r, c, in, "", data)
}

// ═══ 17 الموردين ═══

func supplier(r *run, c *x) (outcome, error) {
	kind := strings.ToLower(c.v("kind"))
	if kind != "company" && kind != "technician" {
		return outcome{}, rerr("E_ENUM", "kind", "kind: «%s» مو من القيم المقبولة (company, technician)", c.v("kind"))
	}
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 120 {
		return outcome{}, rerr("E_TYPE", "name", "اسم المورد لازم 2–120 حرف")
	}
	if comp, _ := c.boolOpt("is_competitor", false); comp {
		c.warn("W_COMPETITOR", "is_competitor", "«%s» منافس مو مورد — انحفظ بالأرشيف بس", name)
		return outcome{Kind: "archive"}, nil
	}
	var phone any
	if v := c.v("phone"); v != "" {
		s := strings.Map(func(r rune) rune {
			if (r >= '0' && r <= '9') || r == '+' || r == ' ' {
				return r
			}
			return -1
		}, digitMap.Replace(v))
		if n, ok := normPhone(s); ok {
			s = n
		}
		if l := len(strings.TrimSpace(s)); l >= 6 && l <= 20 {
			phone = strings.TrimSpace(s)
		} else {
			c.warn("E_PHONE", "phone", "هاتف المورد %s ما يصلح — انشال", v)
		}
	}
	var notes []string
	for _, k := range []string{"notes", "specialty", "trader_types", "location_url"} {
		if v := c.v(k); v != "" {
			notes = append(notes, map[string]string{"notes": "", "specialty": "الاختصاص: ", "trader_types": "نوع التاجر: ", "location_url": "الموقع: "}[k]+v)
		}
	}
	for _, k := range []string{"is_material_supplier", "is_contractor"} {
		if b, _ := c.boolOpt(k, false); b {
			notes = append(notes, map[string]string{"is_material_supplier": "مورد مواد", "is_contractor": "مقاول"}[k])
		}
	}
	note := cut(strings.Join(notes, "\n"), 2000)
	contact := cut(httpx.CleanName(c.v("owner_name")), 120)
	addr := cut(httpx.CleanName(c.v("address")), 300)
	if c.Existing != nil {
		if !c.Existing.Created {
			return outcome{Kind: "same", Table: "suppliers", ID: c.Existing.ID}, nil
		}
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE suppliers SET name_ar = $2, phone = $3, contact = $4, address = $5, notes = $6 WHERE id::text = $1`,
			c.Existing.ID, name, phone, nz(contact), nz(addr), nz(note)); err != nil {
			return outcome{}, err
		}
		return outcome{Kind: "updated", Table: "suppliers", ID: c.Existing.ID}, nil
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM suppliers WHERE lower(btrim(name_ar)) = lower($1) AND status <> 'rejected'`, name).Scan(&id)
	if id != "" {
		return outcome{Kind: "linked", Table: "suppliers", ID: id}, nil
	}
	created := time.Now()
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		created = *t
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO suppliers (kind, name_ar, phone, contact, address, notes, status, created_by, created_at, decided_at)
		VALUES ($1,$2,$3,$4,$5,$6,'active',$7,$8,now()) RETURNING id`, kind, name, phone, nz(contact), nz(addr), nz(note), r.by.ID, created).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "suppliers", ID: id, Created: true}, nil
}

// ═══ 24 السيارات ═══

var fuelMap = map[string]string{"بنزين": "petrol", "petrol": "petrol", "gasoline": "petrol", "ديزل": "diesel", "كاز": "diesel", "gasoil": "diesel", "diesel": "diesel",
	"هايبرد": "hybrid", "hybrid": "hybrid", "كهرباء": "electric", "electric": "electric", "غاز": "gas", "gas": "gas"}

func vehicle(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	plate := httpx.CleanName(c.v("plate"))
	if runeLen(name) < 2 || runeLen(name) > 80 {
		return outcome{}, rerr("E_TYPE", "name", "اسم السيارة لازم 2–80 حرف")
	}
	if runeLen(plate) < 2 || runeLen(plate) > 20 {
		return outcome{}, rerr("E_TYPE", "plate", "رقم اللوحة لازم 2–20 حرف")
	}
	odo, err := parseInt("odometer", c.v("odometer"))
	if err != nil {
		return outcome{}, err
	}
	if odo < 0 || odo > 3000000 {
		return outcome{}, rerr("E_TYPE", "odometer", "العداد %d برّا 0–3,000,000", odo)
	}
	active, err := parseBool("active", c.v("active"))
	if err != nil {
		return outcome{}, err
	}
	var year any
	if y, err := c.intOpt("year"); err != nil {
		return outcome{}, err
	} else if y != nil && *y >= 1980 && *y <= 2100 {
		year = *y
	} else if y != nil {
		c.warn("W_RANGE", "year", "سنة الصنع %d برّا 1980–2100 — انشالت", *y)
	}
	var fuel any
	if f := strings.ToLower(strings.TrimSpace(c.v("fuel"))); f != "" {
		if m, ok := fuelMap[f]; ok {
			fuel = m
		} else {
			c.warn("W_FUEL", "fuel", "نوع الوقود «%s» مو معروف — انشال", c.v("fuel"))
		}
	}
	model := cut(c.v("model"), 80)
	data := map[string]any{}
	for _, k := range cols("color type chassis_number engine_number condition") {
		if v := c.v(k); v != "" {
			data[k] = v
		}
	}
	if c.Existing != nil {
		if !c.Existing.Created {
			return outcome{Kind: "same", Table: "fleet_vehicles", ID: c.Existing.ID, Data: data}, nil
		}
		// العداد ما ينزل (الجديد يزيده بالمشاوير) — ناخذ الأكبر
		q := `UPDATE fleet_vehicles SET name = $2, model = $3, year = $4, fuel = $5, odometer = GREATEST(odometer, $6)`
		args := []any{c.Existing.ID, name, nz(model), year, fuel, odo}
		var was bool
		r.tx.QueryRowContext(r.ctx, `SELECT active FROM fleet_vehicles WHERE id::text = $1`, c.Existing.ID).Scan(&was)
		if was && !active {
			q += `, active = false, deactivated_at = now(), reason = 'موقفة بالنظام القديم'`
		} else if !was && active {
			q += `, active = true, deactivated_at = NULL, reason = NULL`
		}
		if _, err := r.tx.ExecContext(r.ctx, q+` WHERE id::text = $1`, args...); err != nil {
			return outcome{}, err
		}
		return outcome{Kind: "updated", Table: "fleet_vehicles", ID: c.Existing.ID, Data: data}, nil
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM fleet_vehicles WHERE upper(replace(plate, ' ', '')) = upper(replace($1, ' ', ''))`, plate).Scan(&id)
	if id != "" {
		return outcome{Kind: "linked", Table: "fleet_vehicles", ID: id, Data: data}, nil
	}
	var deact, reason any
	if !active {
		deact, reason = time.Now(), "موقفة بالنظام القديم"
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO fleet_vehicles (name, plate, model, year, fuel, odometer, active, deactivated_at, reason, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, name, plate, nz(model), year, fuel, odo, active, deact, reason, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "fleet_vehicles", ID: id, Created: true, Data: data}, nil
}

var _ = sql.ErrNoRows
var _ = errors.New
