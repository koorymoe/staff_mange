package legacy

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"alamani/internal/platform/httpx"
)

// ═══ 60–61 الشكاوى المفتوحة ═══

func complaint(r *run, c *x) (outcome, error) {
	cust, err := c.ref("customer_old_id", "customers")
	if err != nil {
		if id, e2 := c.ref("customer_old_id", "gps_customers"); e2 == nil && id != "" {
			cust, err = id, nil
		} else {
			return outcome{}, err
		}
	}
	desc := httpx.CleanText(c.v("description"))
	if runeLen(desc) < 5 || runeLen(desc) > 2000 {
		return outcome{}, rerr("E_TYPE", "description", "وصف الشكوى لازم 5–2000 حرف")
	}
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	st := map[string]string{"NEW": "new", "IN_PROGRESS": "in_progress", "RESOLVED": "handled"}[strings.ToUpper(c.v("status"))]
	if st == "" {
		return outcome{}, rerr("E_SCOPE_MISMATCH", "status", "%s: الحالة «%s» ما تطابق live", c.OldID, c.v("status"))
	}
	var handled any
	if st == "handled" {
		if t, err := c.tsOpt("resolved_at"); err != nil {
			return outcome{}, err
		} else if t != nil {
			handled = *t
		} else {
			st = "in_progress"
			c.warn("W_STATE_DOWNGRADED", "status", "الشكوى %s محلولة بالقديم بلا وقت حل — دخلت «بالمتابعة»", c.OldID)
		}
	}
	var cat any
	if t := strings.ToLower(c.v("type")); t != "" {
		var id string
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM settings_items WHERE kind = 'complaint_types' AND code = $1 AND active`, t).Scan(&id)
		if id != "" {
			cat = id
		} else {
			c.warn("W_COMPLAINT_TYPE", "type", "نوع الشكوى «%s» مو بقائمة أنواع الشكاوى بالجديد — انتركت بلا نوع", c.v("type"))
		}
	}
	assignee, err := c.ref("assigned_to_old_id", "employees")
	if err != nil {
		c.warn("W_REF_DROPPED", "assigned_to_old_id", "المكلّف بالشكوى ما انلگى — انتركت بلا مكلّف")
		assignee = ""
	}
	empl := ""
	if v := c.v("related_employee_old_id"); v != "" {
		if m, _ := r.mapGet("employees", v); m != nil {
			empl = m.ID
		}
	}
	ref := ""
	if b := c.v("booking_old_id"); b != "" {
		ref = b
		if m, _ := r.mapGet("bookings", b); m != nil {
			if code, ok := m.Data["code"].(string); ok {
				ref = code
			}
		} else {
			var old string
			r.tx.QueryRowContext(r.ctx, `SELECT COALESCE(old_code, '') FROM legacy_records WHERE entity = 'bookings' AND old_id = $1`, b).Scan(&old)
			if old != "" {
				ref = old
			}
		}
	}
	var contactH, resolveD, vipH float64
	if err := r.tx.QueryRowContext(r.ctx, `SELECT contact_hours, resolve_days, vip_hours FROM quality_settings`).Scan(&contactH, &resolveD, &vipH); err != nil {
		contactH, resolveD, vipH = 2, 3, 24
	}
	var vip bool
	r.tx.QueryRowContext(r.ctx, `SELECT vip FROM customers WHERE id::text = $1`, cust).Scan(&vip)
	hrs := func(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }
	resolve := created.Add(hrs(resolveD * 24))
	if vip {
		resolve = created.Add(hrs(vipH))
	}
	var first any
	if t, err := c.tsOpt("contacted_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		first = *t
	}
	by := c.actor("created_by_old_id")
	var id, code string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO complaints (customer_id, booking_ref, category_id, description, vip, status, assignee_id, employee_id, contact_due, resolve_due,
		first_contact_at, handled_at, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id, code`,
		cust, nz(cut(ref, 80)), cat, desc, vip, st, nz(assignee), nz(empl), created.Add(hrs(contactH)), resolve, first, handled, by, created).Scan(&id, &code); err != nil {
		return outcome{}, err
	}
	note := "من النظام القديم"
	for _, k := range []struct{ col, label string }{{"resolution", "الحل"}, {"notes", "ملاحظات"}, {"customer_rating", "تقييم الزبون"}, {"no_answer_count", "ما رد"}, {"related_employee_name", "الموظف المعني"}} {
		if v := c.v(k.col); v != "" {
			note += "\n" + k.label + ": " + v
		}
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO complaint_events (complaint_id, event, actor_id, note, at) VALUES ($1, 'created', $2, $3, $4)`, id, by, cut(note, 2000), created); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "complaints", ID: id, Code: c.OldID, Created: true, Data: map[string]any{"code": code}}, nil
}

var complaintEventMap = map[string]string{"CREATED": "created", "ASSIGNED": "assigned", "CONTACTED": "contacted", "NOTED": "note", "RATED": "note", "AUDITED": "note",
	"NO_ANSWER": "note", "RESOLVED": "handled", "BOOKED": "booking_linked"}

func complaintEvent(r *run, c *x) (outcome, error) {
	p := c.v("complaint_old_id")
	if why, ok := r.rejected["complaints"][p]; ok {
		return outcome{}, rerr("E_REF_REJECTED", "complaint_old_id", "يأشر على شكوى %s اللي ما انقبلت (%s)", p, why)
	}
	m, err := r.mapGet("complaints", p)
	if err != nil {
		return outcome{}, err
	}
	if m == nil {
		return outcome{Kind: "archive"}, nil // شكواه تاريخ
	}
	kind := strings.ToUpper(c.v("kind"))
	ev := complaintEventMap[kind]
	if ev == "" {
		ev = "note"
	}
	note := c.v("detail")
	if ev == "note" && kind != "NOTED" {
		note = strings.TrimSpace(kind + ": " + note)
	}
	if n := c.v("by_name"); n != "" {
		note = strings.TrimSpace(note + " — " + n)
	}
	at, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	var actor any
	if v := c.v("by_old_id"); v != "" {
		if mm, _ := r.mapGet("employees", v); mm != nil {
			actor = mm.ID
		}
	}
	var id int64
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO complaint_events (complaint_id, event, actor_id, note, at) VALUES ($1,$2,$3,$4,$5) RETURNING id`, m.ID, ev, actor, nz(cut(note, 2000)), at).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "complaint_events", ID: fmt.Sprint(id), Created: true}, nil
}

// ═══ 32–33 الـGPS ═══

func gpsSim(r *run, c *x) (outcome, error) {
	n, ok := normPhone(c.v("sim_number"))
	if !ok {
		return outcome{}, rerr("E_PHONE", "sim_number", "رقم الشريحة %s مو عراقي صحيح (لازم 07 + 9 أرقام)", c.v("sim_number"))
	}
	op := strings.ToLower(c.v("operator"))
	if op != "zain" && op != "asiacell" && op != "korek" && op != "other" {
		return outcome{}, rerr("E_ENUM", "operator", "operator: «%s» مو من القيم المقبولة (ZAIN, ASIACELL, KOREK, OTHER)", c.v("operator"))
	}
	st := map[string]string{"AVAILABLE": "available", "IN_USE": "in_use", "NEEDS_BURN": "needs_burn", "BURNED": "burned"}[strings.ToUpper(c.v("status"))]
	if st == "" {
		return outcome{}, rerr("E_ENUM", "status", "status: «%s» مو من القيم المقبولة (AVAILABLE, IN_USE, NEEDS_BURN, BURNED)", c.v("status"))
	}
	var iccid any
	if v := digitMap.Replace(c.v("iccid")); v != "" {
		if regexp.MustCompile(`^[0-9]{10,22}$`).MatchString(v) {
			iccid = v
		} else {
			c.warn("W_ICCID", "iccid", "ICCID «%s» مو 10–22 رقم — انشال", v)
		}
	}
	ts := func(k string) (any, error) {
		t, err := c.tsOpt(k)
		if err != nil || t == nil {
			return nil, err
		}
		return *t, nil
	}
	as, err := ts("assigned_at")
	if err != nil {
		return outcome{}, err
	}
	rel, err := ts("released_at")
	if err != nil {
		return outcome{}, err
	}
	burn, err := ts("burned_at")
	if err != nil {
		return outcome{}, err
	}
	if st == "burned" && burn == nil {
		st = "needs_burn"
		c.warn("W_STATE_DOWNGRADED", "burned_at", "الشريحة %s محروقة بالقديم بلا وقت حرق — دخلت «تحتاج حرق»", n)
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM gps_sims WHERE number = $1`, n).Scan(&id)
	if id != "" {
		return outcome{Kind: "linked", Table: "gps_sims", ID: id}, nil
	}
	var needs any
	if st == "needs_burn" {
		needs = r.asOf
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO gps_sims (number, iccid, operator, status, assigned_at, released_at, burned_at, needs_burn_at, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		n, iccid, op, st, as, rel, burn, needs, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "gps_sims", ID: id, Created: true}, nil
}

func gpsDevice(r *run, c *x) (outcome, error) {
	cust, err := c.ref("customer_old_id", "gps_customers")
	if err != nil {
		if id, e2 := c.ref("customer_old_id", "customers"); e2 == nil && id != "" {
			cust, err = id, nil
		} else {
			return outcome{}, err
		}
	}
	kind := map[string]string{"DEVICE_SIM": "device_sim", "DEVICE_ONLY": "device_only"}[strings.ToUpper(c.v("purchase_type"))]
	if kind == "" {
		return outcome{}, rerr("E_ENUM", "purchase_type", "purchase_type: «%s» مو من القيم المقبولة (DEVICE_SIM, DEVICE_ONLY)", c.v("purchase_type"))
	}
	plan := map[string]string{"THREE_MONTHS": "m3", "SIX_MONTHS": "m6", "YEARLY": "y1"}[strings.ToUpper(c.v("subscription_type"))]
	if plan == "" {
		return outcome{}, rerr("E_ENUM", "subscription_type", "subscription_type: «%s» مو من القيم المقبولة (THREE_MONTHS, SIX_MONTHS, YEARLY)", c.v("subscription_type"))
	}
	sold := c.actor("sold_by_old_id")
	var handled any
	if v := c.v("handled_by_old_id"); v != "" {
		if m, _ := r.mapGet("employees", v); m != nil {
			handled = m.ID
		}
	}
	devNo := cut(httpx.CleanName(c.v("gps_number")), 40)
	if devNo != "" && runeLen(devNo) < 3 {
		devNo = ""
	}
	if devNo != "" {
		var other string
		r.tx.QueryRowContext(r.ctx, `SELECT code FROM gps_devices WHERE lower(btrim(device_no)) = lower($1) AND status <> 'cancelled'`, devNo).Scan(&other)
		if other != "" {
			return outcome{}, rerr("E_DEVICE_NO_TAKEN", "gps_number", "رقم الجهاز %s مسجل بجهاز فعال ثاني بالجديد (%s)", devNo, other)
		}
	}
	sim, err := c.ref("sim_old_id", "gps_sims")
	if err != nil {
		return outcome{}, err
	}
	if sim != "" {
		var other string
		r.tx.QueryRowContext(r.ctx, `SELECT code FROM gps_devices WHERE sim_id::text = $1 AND status <> 'cancelled'`, sim).Scan(&other)
		if other != "" {
			return outcome{}, rerr("E_SIM_TAKEN", "sim_old_id", "الشريحة مربوطة بجهاز ثاني بالجديد (%s)", other)
		}
	}
	var subStart, subEnd any
	if t, err := c.tsOpt("subscription_start"); err != nil {
		return outcome{}, err
	} else if t != nil {
		subStart = bdDay(*t)
	}
	if t, err := c.tsOpt("subscription_end"); err != nil {
		return outcome{}, err
	} else if t != nil {
		subEnd = bdDay(*t)
	}
	want := map[string]string{"DELIVERED": "delivered", "ACTIVATED": "activated", "CHECKED": "checked", "PENDING": "new", "APPROVED": "new", "NEW": "new"}[strings.ToUpper(c.v("status"))]
	if want == "" {
		return outcome{}, rerr("E_ENUM", "status", "status: «%s» مو من القيم المقبولة (DELIVERED, ACTIVATED, CHECKED, PENDING, APPROVED)", c.v("status"))
	}
	st := want
	var reason any
	if strings.ToUpper(c.v("subscription_status")) == "CANCELLED" {
		st, reason = "cancelled", "ملغي بالنظام القديم"
	}
	if st == "delivered" {
		s, ok1 := subStart.(time.Time)
		e, ok2 := subEnd.(time.Time)
		if !ok1 || !ok2 || !e.After(s) || devNo == "" {
			st = "activated"
		}
	}
	if st == "activated" && (devNo == "" || (kind == "device_sim" && sim == "")) {
		st = "checked"
	}
	if st != want && reason == nil {
		c.warn("W_STATE_DOWNGRADED", "status", "جهاز GPS %s «%s» بالقديم بس ناقصه (رقم الجهاز/الشريحة/تواريخ الاشتراك) — دخل «%s»", c.OldID, want, st)
	}
	if st != "delivered" && st != "cancelled" {
		subStart, subEnd = nil, nil
	}
	if devNo == "" && st != "new" && st != "checked" && st != "cancelled" {
		st = "checked"
	}
	var simArg any
	if sim != "" {
		simArg = sim
	}
	var notes []string
	for _, k := range []string{"notes", "residence_card_number"} {
		if v := c.v(k); v != "" {
			notes = append(notes, v)
		}
	}
	created := time.Now()
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		created = *t
	}
	var id, code string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO gps_devices (customer_id, kind, plan, sold_by, note, status, device_no, sim_id, sub_start, sub_end, handled_by, cancel_reason, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id, code`,
		cust, kind, plan, sold, nz(cut(strings.Join(notes, "\n"), 1000)), st, nz(devNo), simArg, subStart, subEnd, handled, reason, created).Scan(&id, &code); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "gps_devices", ID: id, Code: devNo, Created: true, Data: map[string]any{"code": code, "status": st}}, nil
}

// ═══ 19–20 المخزن ═══

var productCodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{1,40}$`)

func stockProduct(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 160 {
		return outcome{}, rerr("E_TYPE", "name", "اسم المادة لازم 2–160 حرف")
	}
	price := int64(0)
	if p, err := c.moneyOpt("sell_price"); err != nil {
		return outcome{}, err
	} else if p != nil {
		if *p < 0 {
			return outcome{}, rerr("E_MONEY_NEGATIVE", "sell_price", "سعر البيع سالب")
		}
		price = *p
	}
	unit := httpx.CleanName(c.v("unit"))
	if unit == "" {
		unit = "قطعة"
	}
	unit = cut(unit, 30)
	model := cut(c.v("model"), 80)
	specs := cut(c.v("specs"), 4000)
	if c.Existing != nil {
		if !c.Existing.Created {
			return outcome{Kind: "same", Table: "stock_products", ID: c.Existing.ID}, nil
		}
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE stock_products SET name_ar = $2, model = $3, unit_label = $4, specs = $5, default_price = $6, updated_at = now() WHERE id::text = $1`,
			c.Existing.ID, name, nz(model), unit, nz(specs), price); err != nil {
			return outcome{}, err
		}
		return outcome{Kind: "updated", Table: "stock_products", ID: c.Existing.ID}, nil
	}
	code := c.v("code")
	var used string
	if productCodeRe.MatchString(code) {
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM stock_products WHERE code = $1`, code).Scan(&used)
	}
	if !productCodeRe.MatchString(code) || used != "" {
		prefix := "M-"
		if strings.HasPrefix(c.OldID, "Product:") {
			prefix = "P-"
		}
		clean := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(c.OldID, "Material:"), "Product:"), "")
		if len(clean) > 10 {
			clean = clean[:10]
		}
		if len(clean) < 2 {
			clean = avgCode(c.OldID)[4:]
		}
		if code != "" {
			c.warn("W_CODE_CHANGED", "code", "رمز المادة «%s» ما يصلح أو مستعمل — صار %s", code, prefix+clean)
		}
		code = prefix + clean
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO stock_products (code, name_ar, model, unit_label, specs, default_price, min_qty, created_by) VALUES ($1,$2,$3,$4,$5,$6,0,$7) RETURNING id`,
		code, name, nz(model), unit, nz(specs), price, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	if fid, err := c.fileID("image_file_old_id", "stock", "product_image", false); err != nil {
		return outcome{}, err
	} else if fid != "" {
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE stock_products SET image_id = $2 WHERE id = $1`, id, fid); err != nil {
			return outcome{}, err
		}
	}
	return outcome{Kind: "created", Table: "stock_products", ID: id, Code: c.v("code"), Created: true}, nil
}

// stockBalance النمط B: يكتب الفرق بين رصيد الملف وكل اللي دخّله الاستيراد قبل (تسوية بالمخزن الرئيسي).
func stockBalance(r *run, c *x) (outcome, error) {
	pid, err := c.ref("product_old_id", "stock_products")
	if err != nil {
		return outcome{}, err
	}
	qty, err := parseNum("qty", c.v("qty"))
	if err != nil {
		return outcome{}, err
	}
	if qty < 0 {
		return outcome{}, rerr("E_STOCK_NEGATIVE", "qty", "رصيد المادة سالب بالقديم (%v)", qty)
	}
	prev := 0.0
	if c.Existing != nil {
		if p, ok := c.Existing.Data["qty"].(float64); ok {
			prev = p
		}
	}
	diff := qty - prev
	if diff == 0 && c.Existing != nil {
		return outcome{Kind: "same", Table: "stock_products", ID: pid, Data: map[string]any{"qty": qty}}, nil
	}
	var loc string
	if err := r.tx.QueryRowContext(r.ctx, `SELECT id FROM stock_locations WHERE code = 'main'`).Scan(&loc); err != nil {
		return outcome{}, rerr("E_SETUP", "", "المخزن الرئيسي (main) مو موجود بالجديد")
	}
	cost, err := c.moneyOpt("unit_cost")
	if err != nil {
		return outcome{}, err
	}
	var uc any
	if cost != nil && *cost >= 0 {
		uc = *cost
	}
	reason := "رصيد افتتاحي — جرد القديم"
	if v := c.v("counted_at"); v != "" {
		reason += " " + cut(v, 10)
	}
	if diff != 0 {
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO stock_moves (product_id, location_id, qty, kind, ref, unit_cost, reason, by_id) VALUES ($1,$2,$3,'adjust','افتتاح من النظام القديم',$4,$5,$6)`,
			pid, loc, diff, uc, reason, c.actor("counted_by_old_id")); err != nil {
			return outcome{}, err
		}
	}
	kind := "created"
	if c.Existing != nil {
		kind = "updated"
	}
	return outcome{Kind: kind, Table: "stock_products", ID: pid, Created: true, Data: map[string]any{"qty": qty}}, nil
}

// creditsAfter الآجل المفتوح بالقديم (للحين أرشيف) — قائمة للمحاسب بالمبلغ والباقي.
func creditsAfter(r *run) error {
	t := r.pkg.tables["46_credits.csv"]
	if t == nil {
		return nil
	}
	for _, rw := range t.Rows {
		if strings.ToLower(rw.V["scope"]) != "live" {
			continue
		}
		amt, _ := parseMoney("amount", rw.V["amount"])
		paid, _ := parseMoney("paid_total", rw.V["paid_total"])
		who := rw.V["customer_name"]
		if who == "" {
			who = rw.V["title"]
		}
		r.todo("credits_open_old", todo{OldID: rw.V["old_id"], Code: rw.V["booking_old_id"], Text: fmt.Sprintf("%s · المبلغ %d · الباقي %d د.ع", who, amt, amt-paid)})
	}
	return nil
}
