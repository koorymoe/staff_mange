package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"alamani/internal/apps/leaves"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// ═══ بروفة النقل ١ (12-07) — الملفات اللي چانت أرشيف بس وصارت حية ═══
// 21–23 العُدد · 34–35 أسعار وتجديدات الـGPS · 38–39 عروض الأسعار · 48–49 المشاريع ودفعاتها · 52 الدوّار · 55–56 الإجازات.
// نفس القواعد: ماكو أرقام مزيفة، الموجود بالجديد ما يتبدل (ربط وتنبيه)، والناقص يرجع خطأ بالسطر (والصف ينحفظ بالأرشيف).

// indexKids يفهرس ملف ابن برقم أبوه القديم (مثل 41–45 للحجز).
func indexKids(r *run, file, ent, parentCol string) {
	t := r.pkg.tables[file]
	if t == nil {
		return
	}
	m := map[string][]row{}
	for _, rw := range t.Rows {
		if p := rw.V[parentCol]; p != "" && rw.V["old_id"] != "" {
			m[p] = append(m[p], rw)
		}
	}
	r.kids[ent] = m
}

// flushPend يسجّل أبناء انكتبوا ويا أبوهم (يتعدون بملفهم).
func flushPend(r *run, pend []pending) {
	for _, p := range pend {
		if r.preDone[p.ent] == nil {
			r.preDone[p.ent] = map[string]string{}
		}
		r.preDone[p.ent][p.oid] = p.kind
		if p.kind == "created" {
			r.counts[(&fileSpec{Num: childFiles[p.ent], Entity: p.ent}).File()].Create++
		}
	}
}

// customerOf زبون من old_id (15 أو 16)، وإلا بالهاتف بالجديد.
func customerOf(r *run, c *x, col, phoneCol, code, what string) (string, error) {
	if c.v(col) != "" {
		cust, err := c.ref(col, "customers")
		if err != nil {
			if id, e2 := c.ref(col, "gps_customers"); e2 == nil && id != "" {
				return id, nil
			}
			return "", err
		}
		return cust, nil
	}
	if p, ok := normPhone(c.v(phoneCol)); ok {
		var id string
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM customers WHERE phone = $1 AND merged_into IS NULL`, p).Scan(&id)
		if id != "" {
			return id, nil
		}
	}
	return "", rerr(code, col, "%s: الزبون «%s» مو مسجل — سجله بملف الزبون أو اكتب %s", what, c.v("customer_name"), col)
}

func nextCounter(r *run, table, prefix string, year int) (string, error) {
	var n int
	err := r.tx.QueryRowContext(r.ctx, `INSERT INTO `+table+` (year, last) VALUES ($1, 1) ON CONFLICT (year) DO UPDATE SET last = `+table+`.last + 1 RETURNING last`, year).Scan(&n)
	return fmt.Sprintf("%s-%d-%04d", prefix, year, n), err
}

// ═══ 38–39 عروض الأسعار (العقد ٦.٣٨أ) ═══

func quotation(r *run, c *x) (outcome, error) {
	st := map[string]string{"NEW": "draft", "SENT": "issued", "ACCEPTED": "accepted"}[strings.ToUpper(c.v("status"))]
	if st == "" {
		return outcome{}, rerr("E_SCOPE_MISMATCH", "status", "%s: الحالة «%s» ما تطابق live (NEW, SENT, ACCEPTED)", c.OldID, c.v("status"))
	}
	no := c.v("quotation_number")
	cust, err := customerOf(r, c, "customer_old_id", "customer_phone", "E_QUOTE_NO_CUSTOMER", "عرض "+no)
	if err != nil {
		return outcome{}, err
	}
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	owner := c.actor("created_by_old_id")
	grand, err := parseMoney("grand_total", c.v("grand_total"))
	if err != nil {
		return outcome{}, err
	}
	net, err := parseMoney("net_total", c.v("net_total"))
	if err != nil {
		return outcome{}, err
	}
	if grand < 0 || net < 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "net_total", "مجموع العرض سالب")
	}
	var dkind any
	var dval float64
	var discount, tax int64
	if p, err := c.numOpt("discount_percent"); err != nil {
		return outcome{}, err
	} else if p != nil && *p > 0 {
		dkind, dval = "pct", *p
		discount = int64(math.Round(float64(grand) * *p / 100))
	}
	if v, err := c.moneyOpt("discount_value"); err != nil {
		return outcome{}, err
	} else if v != nil && *v > 0 {
		if dkind == nil {
			dkind, dval = "amount", float64(*v)
		}
		discount = *v
	}
	taxPct := 0.0
	if p, err := c.numOpt("tax_percent"); err != nil {
		return outcome{}, err
	} else if p != nil && *p >= 0 && *p <= 100 {
		taxPct = *p
	}
	if v, err := c.moneyOpt("tax_value"); err != nil {
		return outcome{}, err
	} else if v != nil && *v > 0 {
		tax = *v
	}
	if discount > grand {
		return outcome{}, rerr("E_RANGE", "discount_value", "خصم العرض (%d) أكبر من مجموعه (%d)", discount, grand)
	}
	if d := grand - discount + tax - net; d > 1 || d < -1 {
		c.warn("W_TOTAL_MISMATCH", "net_total", "عرض %s: الصافي %d ≠ المجموع − الخصم + الضريبة (%d) — انكتب الصافي كما هو", no, net, grand-discount+tax)
	}
	terms := c.v("terms")
	var list []string
	if json.Unmarshal([]byte(terms), &list) == nil {
		terms = strings.Join(list, "\n")
	}
	var notes []string
	for _, k := range []struct{ col, label string }{{"notes", ""}, {"duration", "المدة: "}, {"project_name", "المشروع: "}} {
		if v := strings.TrimSpace(c.v(k.col)); v != "" {
			notes = append(notes, k.label+v)
		}
	}
	day := bdDay(created)
	var valid any
	if t, err := c.dateOpt("valid_until"); err != nil {
		return outcome{}, err
	} else if t != nil {
		valid = *t
	}
	code, err := nextCounter(r, "quotation_counters", "QT", day.Year())
	if err != nil {
		return outcome{}, err
	}
	var qid, vid string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO quotations (code, customer_id, owner_id, created_at, updated_at) VALUES ($1,$2,$3,$4,$4) RETURNING id`, code, cust, owner, created).Scan(&qid); err != nil {
		return outcome{}, err
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO quotation_versions (quotation_id, number, discount_kind, discount_value, subtotal, discount, tax_pct, tax, total, terms, notes, priced_on, valid_until, created_by, created_at)
		VALUES ($1, 1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id`,
		qid, dkind, dval, grand, discount, taxPct, tax, net, nz(cut(terms, 10000)), nz(cut(strings.Join(notes, "\n"), 2000)), day, valid, owner, created).Scan(&vid); err != nil {
		return outcome{}, err
	}
	// البنود (39)
	var pend []pending
	items := append([]row(nil), r.kids["quotation_items"][c.OldID]...)
	sort.SliceStable(items, func(i, j int) bool {
		a, _ := parseNum("sort", items[i].V["sort"])
		b, _ := parseNum("sort", items[j].V["sort"])
		return a < b
	})
	var sum int64
	for i, rw := range items {
		err := func() error {
			desc := httpx.CleanName(rw.V["product_name"])
			for _, k := range []string{"model_name", "specs"} {
				if v := httpx.CleanName(rw.V[k]); v != "" {
					desc += " — " + v
				}
			}
			if runeLen(desc) < 1 {
				return rerr("E_REQUIRED", "product_name", "اسم البند لازم")
			}
			qty, err := parseNum("quantity", rw.V["quantity"])
			if err != nil {
				return err
			}
			if qty <= 0 {
				return rerr("E_RANGE", "quantity", "كمية البند لازم أكثر من صفر")
			}
			price, err := parseMoney("unit_price", rw.V["unit_price"])
			if err != nil {
				return err
			}
			total, err := parseMoney("total_price", rw.V["total_price"])
			if err != nil {
				return err
			}
			if price < 0 || total < 0 {
				return rerr("E_MONEY_NEGATIVE", "total_price", "سعر البند سالب")
			}
			if d := float64(total) - qty*float64(price); d > 1 || d < -1 {
				c.warn("W_TOTAL_MISMATCH", "total_price", "بند «%s» بعرض %s: المجموع %d ≠ الكمية × السعر — انكتب كما هو", cut(desc, 40), no, total)
			}
			var lid string
			if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO quotation_lines (version_id, sort, kind, description, unit_label, qty, unit_price, total) VALUES ($1,$2,'manual',$3,$4,$5,$6,$7) RETURNING id`,
				vid, i+1, cut(desc, 300), nz(cut(httpx.CleanName(rw.V["unit"]), 30)), qty, price, total).Scan(&lid); err != nil {
				return err
			}
			sum += total
			return childPut(r, "quotation_items", rw, "quotation_lines", lid, &pend)
		}()
		if err != nil {
			if _, ok := dbErr(err).(rowErr); !ok {
				return outcome{}, err
			}
			childErr(r, "quotation_items", rw, err, &pend)
		}
	}
	if len(items) > 0 && sum != grand {
		c.warn("W_TOTAL_MISMATCH", "grand_total", "عرض %s: مجموع البنود %d ≠ grand_total %d", no, sum, grand)
	}
	if st != "draft" {
		var days int
		if err := r.tx.QueryRowContext(r.ctx, `SELECT validity_days FROM quotations_config`).Scan(&days); err != nil {
			days = 15
		}
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE quotation_versions SET state = 'issued', issued_at = $2, issued_by = $3, valid_until = COALESCE(valid_until, $4) WHERE id = $1`,
			vid, created, owner, day.AddDate(0, 0, days)); err != nil {
			return outcome{}, err
		}
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE quotations SET status = 'issued' WHERE id = $1`, qid); err != nil {
			return outcome{}, err
		}
	}
	if st == "accepted" {
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE quotations SET status = 'accepted', decided_by = $2, decided_at = $3 WHERE id = $1`, qid, r.by.ID, r.asOf); err != nil {
			return outcome{}, err
		}
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO quotation_events (quotation_id, kind, to_status, version, reason, by_id) VALUES ($1, 'imported', $2, 1, $3, $4)`,
		qid, st, cut("من النظام القديم — "+no, 500), r.by.ID); err != nil {
		return outcome{}, err
	}
	flushPend(r, pend)
	return outcome{Kind: "created", Table: "quotations", ID: qid, Code: no, Created: true, Data: map[string]any{"code": code, "status": st}}, nil
}

// childArchive صفوف الأبناء (39، 49…) اللي ما انكتبت ويا أبوهم: أبوهم مرفوض = مرفوض؛ الباقي أرشيف.
func childArchive(parentEnt, parentCol string) func(r *run, c *x) (outcome, error) {
	return func(r *run, c *x) (outcome, error) {
		p := c.v(parentCol)
		if why, ok := r.rejected[parentEnt][p]; ok && p != "" {
			return outcome{}, rerr("E_REF_REJECTED", parentCol, "يأشر على %s اللي ما انقبل (%s)", p, why)
		}
		return outcome{Kind: "archive"}, nil
	}
}

// ═══ 48–49 المشاريع (العقد ٦.٤٨) ═══

var leadDigit = regexp.MustCompile(`^\s*([1-8])\s*[.\-)]`)

func projectStage(old string) (int, string) {
	if m := leadDigit.FindStringSubmatch(old); m != nil {
		n := int(m[1][0] - '0')
		if n == 4 && strings.Contains(old, "الإعلام") {
			return 4, "media"
		}
		return n, ""
	}
	switch {
	case strings.Contains(old, "إعادة التسعير"):
		return 3, ""
	case strings.Contains(old, "الإعلام"):
		return 4, "media"
	case strings.Contains(old, "مكتمل"), strings.Contains(old, "مرفوض"):
		return 0, "closed"
	}
	return 0, ""
}

func project(r *run, c *x) (outcome, error) {
	stage, flag := projectStage(c.v("stage"))
	if flag == "closed" {
		return outcome{}, rerr("E_SCOPE_MISMATCH", "stage", "%s: المرحلة «%s» محسومة — لازم history", c.OldID, c.v("stage"))
	}
	if stage < 1 || stage > 7 {
		return outcome{}, rerr("E_PROJECT_STAGE", "stage", "مرحلة «%s» ما إلها مقابل", c.v("stage"))
	}
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 160 {
		return outcome{}, rerr("E_TYPE", "name", "اسم المشروع لازم 2–160 حرف")
	}
	cust, err := customerOf(r, c, "customer_old_id", "phone", "E_PROJECT_NO_CUSTOMER", "مشروع "+name)
	if err != nil {
		return outcome{}, err
	}
	if c.v("responsible_old_id") == "" {
		return outcome{}, rerr("E_PROJECT_NO_OWNER", "responsible_old_id", "مشروع «%s» بلا مسؤول — اكتب responsible_old_id", name)
	}
	owner, err := c.ref("responsible_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	moved := created
	if t, err := c.tsOpt("updated_at"); err == nil && t != nil {
		moved = *t
	}
	if flag == "media" {
		c.warn("W_PROJECT_MEDIA", "stage", "مشروع «%s» بمرحلة «الإعلام» بالقديم — دخل مرحلة العقد (4)، والتصوير بالجديد طلب جانبي", name)
	}
	var notes []string
	for _, k := range []struct{ col, label string }{{"rep", "الممثل"}, {"phone", "الهاتف"}, {"location", "الموقع"}, {"location_url", "رابط الموقع"}, {"work_type", "نوع العمل"},
		{"ref_person", "المرجع"}, {"staff", "الكادر"}, {"time", "الوقت"}, {"task", "المهمة"}, {"priority", "الأولوية"}, {"delivery_date", "موعد التسليم"}} {
		if v := strings.TrimSpace(c.v(k.col)); v != "" {
			notes = append(notes, k.label+": "+v)
		}
	}
	if v := c.v("surveyor_old_id"); v != "" {
		if m, _ := r.mapGet("employees", v); m != nil {
			var n string
			r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, m.ID).Scan(&n)
			notes = append(notes, "المسّاح: "+n)
		}
	}
	var cval, signed, cfile any
	if v, err := c.moneyOpt("contract_value"); err != nil {
		return outcome{}, err
	} else if v != nil && *v > 0 {
		fid, err := c.fileID("signed_contract_file_old_id", "projects", "contract", false)
		if err != nil {
			return outcome{}, err
		}
		if fid != "" {
			at := created
			if t, err := c.tsOpt("contract_set_at"); err == nil && t != nil {
				at = *t
			}
			cval, signed, cfile = *v, at, fid
		} else {
			notes = append(notes, fmt.Sprintf("قيمة العقد بالقديم: %s د.ع (بلا عقد موقّع)", fmtMoney(*v)))
			c.warn("W_CONTRACT_NO_FILE", "contract_value", "مشروع «%s»: قيمة العقد %d بلا عقد موقّع — ارفع العقد بالجديد", name, *v)
			r.todo("projects_contract", todo{OldID: c.OldID, Code: c.v("code"), Text: fmt.Sprintf("%s · العقد %s د.ع — يحتاج رفع العقد الموقّع", name, fmtMoney(*v))})
		}
	}
	var booking any
	if b := c.v("booking_old_id"); b != "" {
		if m, _ := r.mapGet("bookings", b); m != nil {
			var other string
			r.tx.QueryRowContext(r.ctx, `SELECT code FROM projects WHERE booking_id::text = $1`, m.ID).Scan(&other)
			if other == "" {
				booking = m.ID
			}
		}
	}
	var quote any
	for _, qrw := range r.kids["quotations_by_project"][c.OldID] {
		if m, _ := r.mapGet("quotations", qrw.V["old_id"]); m != nil {
			var other string
			r.tx.QueryRowContext(r.ctx, `SELECT code FROM projects WHERE quotation_id::text = $1`, m.ID).Scan(&other)
			if other == "" {
				quote = m.ID
				break
			}
		}
	}
	code, err := nextCounter(r, "project_counters", "PRJ", bdDay(created).Year())
	if err != nil {
		return outcome{}, err
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO projects (code, name_ar, customer_id, booking_id, owner_id, stage, notes, quotation_id, contract_value, contract_signed_at, contract_file_id, last_move_at, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`,
		code, name, cust, booking, owner, stage, nz(cut(strings.Join(notes, "\n"), 2000)), quote, cval, signed, cfile, moved, c.actor("created_by_old_id"), created).Scan(&id); err != nil {
		return outcome{}, err
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO project_events (project_id, kind, to_v, note, by_id) VALUES ($1, 'imported', $2, $3, $4)`,
		id, fmt.Sprint(stage), cut("من النظام القديم — "+c.v("code")+" · "+c.v("stage"), 500), r.by.ID); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "projects", ID: id, Code: c.v("code"), Created: true, Data: map[string]any{"code": code, "stage": stage}}, nil
}

func projectPayment(r *run, c *x) (outcome, error) {
	p := c.v("project_old_id")
	if why, ok := r.rejected["projects"][p]; ok {
		return outcome{}, rerr("E_REF_REJECTED", "project_old_id", "يأشر على مشروع %s اللي ما انقبل (%s)", p, why)
	}
	m, err := r.mapGet("projects", p)
	if err != nil {
		return outcome{}, err
	}
	if m == nil {
		return outcome{Kind: "archive"}, nil // مشروعه تاريخ
	}
	amt, err := c.moneyOpt("amount")
	if err != nil {
		return outcome{}, err
	}
	if amt == nil || *amt <= 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "amount", "مبلغ الدفعة لازم أكثر من صفر")
	}
	pv, err := c.need("paid_at")
	if err != nil {
		return outcome{}, err
	}
	paid, err := parseDate("paid_at", pv)
	if err != nil {
		t, e2 := parseTS("paid_at", pv)
		if e2 != nil {
			return outcome{}, err
		}
		paid = bdDay(t)
	}
	var notes []string
	for _, k := range []struct{ col, label string }{{"note", ""}, {"method", "الطريقة: "}, {"receipt_no", "الوصل: "}} {
		if v := strings.TrimSpace(c.v(k.col)); v != "" {
			notes = append(notes, k.label+v)
		}
	}
	rec := c.actor("created_by_old_id")
	status := "pending"
	var dec, decAt, reason any
	decider := ""
	if v := c.v("verified_by_old_id"); v != "" {
		if mm, _ := r.mapGet("employees", v); mm != nil {
			decider = mm.ID
		}
	}
	verified := c.v("verified_at") != "" || c.v("verified_by_old_id") != ""
	cancelled := c.v("cancelled_at") != ""
	if verified || cancelled {
		if decider == "" || decider == rec {
			decider = r.by.ID // القيد: المؤكد غير المسجّل ← المالك المستورِد
			if verified && !cancelled {
				c.warn("W_PAYMENT_DECIDER", "verified_by_old_id", "دفعة %s: المؤكد نفس المسجّل بالقديم (أو ما معروف) — التأكيد انكتب باسمك", c.OldID)
			}
		}
		if decider == rec {
			c.warn("W_PAYMENT_PENDING", "verified_by_old_id", "دفعة %s مؤكدة بالقديم بس المسجّل هو انت — دخلت «معلقة»، أكدها شخص ثاني", c.OldID)
		} else {
			status, dec, decAt = "confirmed", decider, r.asOf
			if t, err := c.tsOpt("verified_at"); err == nil && t != nil {
				decAt = *t
			}
			if cancelled {
				status = "cancelled"
				rs := httpx.CleanText(c.v("cancel_reason"))
				if runeLen(rs) < 3 {
					rs = "ملغية بالنظام القديم"
				}
				reason = rs
				if t, err := c.tsOpt("cancelled_at"); err == nil && t != nil {
					decAt = *t
				}
			}
		}
	}
	at := r.asOf
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO project_payments (project_id, amount, paid_on, note, status, recorded_by, recorded_at, decided_by, decided_at, reason)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, m.ID, *amt, paid, nz(cut(strings.Join(notes, " · "), 500)), status, rec, at, dec, decAt, reason).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "project_payments", ID: id, Created: true}, nil
}

// ═══ 52 الصندوق الدوّار ═══

func pettyBox(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 80 {
		return outcome{}, rerr("E_TYPE", "name", "اسم الصندوق لازم 2–80 حرف")
	}
	if a, err := c.boolOpt("active", true); err != nil {
		return outcome{}, err
	} else if !a {
		return outcome{Kind: "archive"}, nil
	}
	bal, err := c.moneyOpt("balance")
	if err != nil {
		return outcome{}, err
	}
	if bal == nil || *bal < 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "balance", "رصيد الصندوق لازم 0 أو أكثر")
	}
	// برقبة الموظفين (صرف ما تسوّى) — الجديد ما بي صرف لموظف من الصندوق: قائمة وتنبيه بالاسم والمبلغ
	if v := strings.TrimSpace(c.v("outstanding_with_employees")); v != "" {
		var m map[string]float64
		if json.Unmarshal([]byte(v), &m) != nil {
			c.warn("W_PETTY_OUTSTANDING", "outstanding_with_employees", "اللي برقبة الموظفين بالصندوق «%s» ما ينقرا — راجعه بالقديم", name)
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			amt := int64(math.Round(m[k]))
			if amt <= 0 {
				continue
			}
			who := k
			if mm, _ := r.mapGet("employees", k); mm != nil {
				r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, mm.ID).Scan(&who)
			}
			c.warn("W_PETTY_OUTSTANDING", "outstanding_with_employees", "برقبة %s %s د.ع من الدوّار القديم «%s» — سوّها قبل التحويل (لو يرجّعها للصندوق بالجديد)", who, fmtMoney(amt), name)
			r.todo("petty_outstanding", todo{OldID: c.OldID, Text: fmt.Sprintf("%s · %s د.ع · %s", who, fmtMoney(amt), name)})
		}
	}
	if c.v("holder_old_id") == "" {
		return outcome{}, rerr("E_PETTY_HOLDER", "holder_old_id", "الصندوق «%s» بلا ماسك — اكتب holder_old_id", name)
	}
	holder, err := c.ref("holder_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	ceil, err := c.moneyOpt("ceiling")
	if err != nil {
		return outcome{}, err
	}
	if ceil == nil || *ceil <= 0 {
		return outcome{}, rerr("E_PETTY_CEILING", "ceiling", "اكتب سقف الصندوق «%s» بعمود ceiling (القديم ما بي سقف — ما نخمّنه)", name)
	}
	if *bal > *ceil {
		return outcome{}, rerr("E_PETTY_CEILING", "ceiling", "رصيد الصندوق «%s» (%d) أكبر من السقف (%d)", name, *bal, *ceil)
	}
	var other string
	r.tx.QueryRowContext(r.ctx, `SELECT name_ar FROM petty_boxes WHERE holder_id::text = $1 AND status <> 'closed'`, holder).Scan(&other)
	if other != "" {
		return outcome{}, rerr("E_PETTY_HOLDER", "holder_old_id", "ماسك الصندوق «%s» عنده صندوق ثاني بالجديد («%s»)", name, other)
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO petty_boxes (name_ar, holder_id, ceiling, created_by) VALUES ($1,$2,$3,$4) RETURNING id`, name, holder, *ceil, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	if *bal > 0 {
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO petty_moves (box_id, kind, amount, statement, by_id) VALUES ($1, 'topup', $2, 'رصيد افتتاحي من النظام القديم', $3)`, id, *bal, r.by.ID); err != nil {
			return outcome{}, err
		}
	}
	return outcome{Kind: "created", Table: "petty_boxes", ID: id, Created: true, Data: map[string]any{"balance": *bal}}, nil
}

// ═══ 21–23 العُدد ═══

func toolItem(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 120 {
		return outcome{}, rerr("E_TYPE", "name", "اسم الأداة لازم 2–120 حرف")
	}
	store := int64(-1)
	if v, err := c.intOpt("store_available"); err != nil {
		return outcome{}, err
	} else if v != nil {
		if *v < 0 {
			return outcome{}, rerr("E_STOCK_NEGATIVE", "store_available", "المتوفر بالمخزن سالب")
		}
		store = *v
	}
	id, kind, created := "", "updated", true
	if c.Existing != nil {
		id, created = c.Existing.ID, c.Existing.Created
		if created {
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE tool_items SET name_ar = $2 WHERE id::text = $1 AND name_ar <> $2`, id, name); err != nil {
				return outcome{}, err
			}
		}
	} else {
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM tool_items WHERE name_ar = $1 AND active`, name).Scan(&id)
		if id != "" {
			kind, created = "linked", false
			if store > 0 {
				c.warn("W_TOOL_LINKED", "store_available", "الأداة «%s» موجودة بالجديد — انربطت ورصيدها ما تغيّر (بالقديم %d)", name, store)
			}
		} else {
			if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO tool_items (code, name_ar, created_by) VALUES ($1,$2,$3) RETURNING id`, avgCode(c.OldID), name, r.by.ID).Scan(&id); err != nil {
				return outcome{}, err
			}
			kind = "created"
		}
	}
	prev := int64(0)
	if c.Existing != nil {
		if p, ok := c.Existing.Data["store"].(float64); ok {
			prev = int64(p)
		}
	}
	data := map[string]any{"store": prev}
	if created && store >= 0 {
		data["store"] = store
		if d := store - prev; d != 0 {
			if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO tool_moves (tool_id, delta, kind, reason, by_id) VALUES ($1, $2, 'adjust', 'رصيد افتتاحي من القديم', $3)`, id, d, r.by.ID); err != nil {
				return outcome{}, err
			}
		}
	}
	for _, also := range splitList(c.v("also_old_ids")) {
		if also != c.OldID {
			if err := r.mapPut("tool_items", also, outcome{Table: "tool_items", ID: id, Created: created}, c.Hash); err != nil {
				return outcome{}, err
			}
		}
	}
	return outcome{Kind: kind, Table: "tool_items", ID: id, Created: created, Data: data}, nil
}

func toolPersonal(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	tool, err := c.ref("tool_old_id", "tool_items")
	if err != nil {
		return outcome{}, err
	}
	if acc == "" || tool == "" {
		return outcome{}, rerr("E_REQUIRED", "tool_old_id", "الموظف والأداة لازم")
	}
	qty, err := parseInt("qty", c.v("qty"))
	if err != nil {
		return outcome{}, err
	}
	if qty < 1 || qty > 100 {
		return outcome{}, rerr("E_RANGE", "qty", "عدد العدة الشخصية %d برّا 1–100", qty)
	}
	if strings.Contains(strings.ToUpper(c.v("statuses")), "DAMAGED") {
		c.warn("W_TOOL_DAMAGED", "statuses", "عدة شخصية عاطلة بالقديم (%s) — انكتبت بالعدد، الموظف يبلّغ بالجرد", c.OldID)
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO tool_personal (account_id, tool_id, qty) VALUES ($1,$2,$3) ON CONFLICT (account_id, tool_id) DO UPDATE SET qty = EXCLUDED.qty`, acc, tool, qty); err != nil {
		return outcome{}, err
	}
	kind := "created"
	if c.Existing != nil {
		kind = "updated"
	}
	return outcome{Kind: kind, Table: "tool_personal", ID: acc + ":" + tool, Created: true}, nil
}

func toolCustody(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	tool, err := c.ref("tool_old_id", "tool_items")
	if err != nil {
		return outcome{}, err
	}
	if acc == "" || tool == "" {
		return outcome{}, rerr("E_REQUIRED", "tool_old_id", "الموظف والأداة لازم")
	}
	taken, err := parseTS("taken_at", c.v("taken_at"))
	if err != nil {
		return outcome{}, err
	}
	due := r.asOf.AddDate(0, 0, 7)
	if !due.After(taken) {
		due = taken.AddDate(0, 0, 7)
	}
	var tname, who string
	r.tx.QueryRowContext(r.ctx, `SELECT name_ar FROM tool_items WHERE id::text = $1`, tool).Scan(&tname)
	r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, acc).Scan(&who)
	c.warn("W_DEFAULT_DUE", "taken_at", "عهدة %s عند %s بلا موعد إرجاع بالقديم — انحط أسبوع", tname, who)
	status := "out"
	var photo any
	if c.v("return_requested_at") != "" {
		fid, err := c.fileID("return_photo_file_old_id", "tools", "return_photo", false)
		if err != nil {
			return outcome{}, err
		}
		if fid != "" {
			status, photo = "returning", fid
		} else {
			c.warn("W_STATE_DOWNGRADED", "return_requested_at", "عهدة %s عند %s طلب إرجاعها بالقديم بلا صورة — دخلت «عنده»", tname, who)
		}
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO tool_custody (tool_id, account_id, taken_at, due_at, status, photo_id) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		tool, acc, taken, due, status, photo).Scan(&id); err != nil {
		return outcome{}, err
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO tool_events (subject, ref, kind, reason, by_id) VALUES ('custody', $1, 'imported', 'من النظام القديم', $2)`, id, r.by.ID); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "tool_custody", ID: id, Created: true}, nil
}

// ═══ 34–35 أسعار الاشتراك والتجديدات ═══

var gpsPlan = map[string]string{"THREE_MONTHS": "m3", "SIX_MONTHS": "m6", "YEARLY": "y1"}

func gpsPrice(r *run, c *x) (outcome, error) {
	plan := gpsPlan[strings.ToUpper(c.v("subscription_type"))]
	if plan == "" {
		return outcome{}, rerr("E_ENUM", "subscription_type", "subscription_type: «%s» مو من القيم المقبولة (THREE_MONTHS, SIX_MONTHS, YEARLY)", c.v("subscription_type"))
	}
	price, err := c.moneyOpt("price")
	if err != nil {
		return outcome{}, err
	}
	if price == nil || *price <= 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "price", "سعر الاشتراك لازم أكثر من صفر")
	}
	var id string
	var cur int64
	err = r.tx.QueryRowContext(r.ctx, `SELECT id, amount FROM gps_prices WHERE plan = $1 AND valid_to IS NULL`, plan).Scan(&id, &cur)
	if err == nil {
		if cur != *price {
			c.warn("W_PRICE_DIFFERS", "price", "سعر اشتراك %s بالجديد %d وبالقديم %d — ما تبدل، صحّحه بصفحة الـGPS إذا لازم", plan, cur, *price)
		}
		return outcome{Kind: "linked", Table: "gps_prices", ID: id}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return outcome{}, err
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO gps_prices (plan, amount, valid_from, reason, created_by) VALUES ($1,$2,$3,'سعر الاشتراك من النظام القديم',$4) RETURNING id`,
		plan, *price, bdDay(r.asOf), r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "gps_prices", ID: id, Created: true}, nil
}

func gpsRenewal(r *run, c *x) (outcome, error) {
	if st := strings.ToUpper(c.v("status")); st != "PENDING" {
		return outcome{}, rerr("E_SCOPE_MISMATCH", "status", "%s: الحالة «%s» ما تطابق live (PENDING)", c.OldID, c.v("status"))
	}
	dev, err := c.ref("device_old_id", "gps_devices")
	if err != nil {
		return outcome{}, err
	}
	if dev == "" {
		return outcome{}, rerr("E_REQUIRED", "device_old_id", "العمود device_old_id لازم")
	}
	plan := gpsPlan[strings.ToUpper(c.v("subscription_type"))]
	if plan == "" {
		return outcome{}, rerr("E_ENUM", "subscription_type", "subscription_type: «%s» مو من القيم المقبولة (THREE_MONTHS, SIX_MONTHS, YEARLY)", c.v("subscription_type"))
	}
	var other string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM gps_renewals WHERE device_id::text = $1 AND status = 'pending'`, dev).Scan(&other)
	if other != "" {
		return outcome{Kind: "linked", Table: "gps_renewals", ID: other}, nil
	}
	note := "من النظام القديم"
	if v := c.v("price"); v != "" {
		note += " · السعر بالقديم " + v
	}
	if v := c.v("new_end_date"); v != "" {
		note += " · النهاية المطلوبة " + cut(v, 10)
	}
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO gps_renewals (device_id, plan, requested_by, note, created_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		dev, plan, c.actor("requested_by_old_id"), note, created).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "gps_renewals", ID: id, Created: true}, nil
}

// ═══ 55–56 الإجازات ═══

type leaveType struct {
	id, path string
	has      bool
}

func annualType(r *run) (leaveType, bool) {
	var t leaveType
	var path sql.NullString
	if err := r.tx.QueryRowContext(r.ctx, `SELECT id, has_balance, path_code FROM leave_types WHERE code = 'annual' AND active`).Scan(&t.id, &t.has, &path); err != nil {
		return t, false
	}
	t.path = path.String
	return t, true
}

// leaveBalance 55 (النمط B): افتتاح = إجازات الشهر × 12، وتعديل = −المستهلك. التكرار يكتب الفرق.
func leaveBalance(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	year, err := parseInt("year", c.v("year"))
	if err != nil {
		return outcome{}, err
	}
	monthly, err := parseNum("monthly_leaves", c.v("monthly_leaves"))
	if err != nil {
		return outcome{}, err
	}
	used, err := parseNum("approved_days", c.v("approved_days"))
	if err != nil {
		return outcome{}, err
	}
	t, ok := annualType(r)
	if !ok || !t.has {
		if !r.cur.warnedNotLive {
			r.cur.warnedNotLive = true
			r.issue("warning", "W_NO_BALANCE_TYPE", "", "الإجازة الاعتيادية بالجديد بلا رصيد — الأرصدة ما انكتبت (فعّل الرصيد وعيد الملف)", 0, "")
		}
		return outcome{Kind: "archive"}, nil
	}
	open := monthly * 12
	prevOpen, prevUsed := 0.0, 0.0
	if c.Existing != nil {
		prevOpen, _ = c.Existing.Data["opening"].(float64)
		prevUsed, _ = c.Existing.Data["used"].(float64)
	}
	add := func(kind string, amount float64, note string) error {
		if amount == 0 {
			return nil
		}
		_, err := r.tx.ExecContext(r.ctx, `INSERT INTO leave_balance_entries (account_id, type_id, year, kind, amount, note, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			acc, t.id, year, kind, amount, note, r.by.ID)
		return err
	}
	if c.Existing == nil && open > 0 {
		var has bool
		r.tx.QueryRowContext(r.ctx, `SELECT EXISTS (SELECT 1 FROM leave_balance_entries WHERE account_id::text = $1 AND type_id = $2 AND year = $3 AND kind = 'opening')`, acc, t.id, year).Scan(&has)
		if has {
			c.warn("W_BALANCE_EXISTS", "monthly_leaves", "%s عنده رصيد افتتاحي بالجديد لسنة %d — ما تبدل", c.v("employee_old_id"), year)
			open = 0
		} else if err := add("opening", open, fmt.Sprintf("رصيد سنوي من القديم: %v يوم بالشهر × 12", monthly)); err != nil {
			return outcome{}, err
		}
	} else if c.Existing != nil {
		if err := add("adjust", open-prevOpen, "تعديل رصيد القديم (إجازات الشهر تغيّرت)"); err != nil {
			return outcome{}, err
		}
	}
	if err := add("adjust", -(used - prevUsed), fmt.Sprintf("المستهلك بالقديم لحد %s", bdDay(r.asOf).Format("2006-01-02"))); err != nil {
		return outcome{}, err
	}
	kind := "created"
	if c.Existing != nil {
		kind = "updated"
	}
	return outcome{Kind: kind, Table: "leave_balance_entries", ID: acc + ":" + fmt.Sprint(year), Created: true, Data: map[string]any{"opening": open, "used": used}}, nil
}

// leaveRequest 56: المعتمد ينكتب «معتمد»؛ المعلّق (PENDING/PRELIMINARY) يتقدم من جديد بمحرك الموافقات باسم الموظف (المدير يشوفه).
func leaveRequest(r *run, c *x) (outcome, error) {
	st := strings.ToUpper(c.v("status"))
	if st != "APPROVED" && st != "PENDING" && st != "PRELIMINARY" {
		return outcome{}, rerr("E_SCOPE_MISMATCH", "status", "%s: الحالة «%s» ما تطابق live (PENDING, PRELIMINARY, APPROVED)", c.OldID, c.v("status"))
	}
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	if acc == "" {
		return outcome{}, rerr("E_REQUIRED", "employee_old_id", "العمود employee_old_id لازم")
	}
	start, err := parseDate("start_date", c.v("start_date"))
	if err != nil {
		return outcome{}, err
	}
	end, err := parseDate("end_date", c.v("end_date"))
	if err != nil {
		return outcome{}, err
	}
	if end.Before(start) {
		return outcome{}, rerr("E_RANGE", "end_date", "نهاية الإجازة قبل بدايتها")
	}
	t, ok := annualType(r)
	if !ok {
		return outcome{}, rerr("E_SETUP", "kind", "نوع الإجازة «اعتيادية» (annual) مو موجود أو موقوف بالجديد")
	}
	var name string
	r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, acc).Scan(&name)
	var unit string
	err = r.tx.QueryRowContext(r.ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id::text = $2 ORDER BY p.authority_rank DESC LIMIT 1`, bdDay(r.asOf), acc).Scan(&unit)
	if errors.Is(err, sql.ErrNoRows) {
		return outcome{}, rerr("E_LEAVE_NO_UNIT", "employee_old_id", "%s بلا وحدة بالجديد — طلب إجازته ما ينقل؛ عيّنه وعيد الملف", name)
	}
	if err != nil {
		return outcome{}, err
	}
	reason := httpx.CleanText(c.v("reason"))
	if strings.ToUpper(c.v("kind")) == "URGENT" {
		reason = strings.TrimSpace("(مستعجلة) " + reason)
	}
	amount := end.Sub(start).Hours()/24 + 1
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	if st == "APPROVED" {
		decided := r.asOf
		if t, err := c.tsOpt("decided_at"); err == nil && t != nil {
			decided = *t
		}
		var id string
		if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, amount, reason, status, created_by, created_at, decided_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'approved',$8,$9,$10) RETURNING id`, acc, t.id, unit, start, end, amount, nz(cut(reason, 500)), acc, created, decided).Scan(&id); err != nil {
			return outcome{}, err
		}
		return outcome{Kind: "created", Table: "leave_requests", ID: id, Created: true, Data: map[string]any{"status": "approved"}}, nil
	}
	if st == "PRELIMINARY" {
		c.warn("W_PRELIMINARY", "status", "إجازة %s عليها موافقة أولية بالقديم — بالجديد تبدي من أول خطوة بمسار الموافقة", name)
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, amount, reason, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, acc, t.id, unit, start, end, amount, nz(cut(reason, 500)), acc, created).Scan(&id); err != nil {
		return outcome{}, err
	}
	if t.has {
		var avail float64
		r.tx.QueryRowContext(r.ctx, `SELECT COALESCE(sum(amount), 0) FROM leave_balance_entries WHERE account_id::text = $1 AND type_id = $2 AND year = $3`, acc, t.id, start.Year()).Scan(&avail)
		if avail < amount {
			return outcome{}, rerr("E_SERVICE_REJECTED", "end_date", "إجازة %s: الرصيد ما يكفي (المتاح %v والطلب %v)", name, avail, amount)
		}
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO leave_balance_entries (account_id, type_id, year, kind, amount, request_id, created_by) VALUES ($1,$2,$3,'reserve',$4,$5,$6)`,
			acc, t.id, start.Year(), -amount, id, acc); err != nil {
			return outcome{}, err
		}
	}
	days := int64(amount)
	title := "اعتيادية: " + start.Format("2006-01-02")
	if !end.Equal(start) {
		title += " ← " + end.Format("2006-01-02")
	}
	title += " · من النظام القديم"
	ws := workflow.Start{Flow: leaves.Flow, SubjectType: "leave_request", SubjectID: id, UnitID: unit, Title: title, Link: "/me/attendance", Amount: &days, Path: t.path}
	wfID, status, err := workflow.New(r.s.DB).Open(r.ctx, r.tx, core.Actor{Kind: core.Staff, ID: acc}, ws)
	if err != nil {
		var ue httpx.UserError
		if errors.As(err, &ue) {
			return outcome{}, rerr("E_SERVICE_REJECTED", "status", "إجازة %s: %s", name, ue.Msg)
		}
		return outcome{}, err
	}
	if _, err := r.tx.ExecContext(r.ctx, `UPDATE leave_requests SET workflow_id = $2 WHERE id = $1 AND workflow_id IS NULL`, id, wfID); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "leave_requests", ID: id, Created: true, Data: map[string]any{"status": status}}, nil
}

// ═══ المطابقة لملفات الجولة الثانية (العقد ٩) ═══

func init() {
	count := func(q string) func(ctx context.Context, db *sql.DB) (any, error) {
		return func(ctx context.Context, db *sql.DB) (any, error) {
			var n sql.NullInt64
			err := db.QueryRowContext(ctx, q).Scan(&n)
			return n.Int64, err
		}
	}
	liveChecks["quotations_open"] = count(`SELECT count(*) FROM legacy_map m JOIN quotations q ON q.id::text = m.new_id WHERE m.entity = 'quotations' AND q.status IN ('draft','pending','issued')`)
	liveChecks["petty_balance"] = count(`SELECT sum(p.amount) FROM legacy_map m JOIN petty_moves p ON p.box_id::text = m.new_id WHERE m.entity = 'petty_boxes'`)
	liveChecks["leaves_pending"] = count(`SELECT count(*) FROM legacy_map m JOIN leave_requests l ON l.id::text = m.new_id WHERE m.entity = 'leave_requests' AND l.status = 'pending'`)
	liveChecks["tools_out"] = count(`SELECT count(*) FROM legacy_map m JOIN tool_custody t ON t.id::text = m.new_id WHERE m.entity = 'tool_custody' AND t.status <> 'returned'`)
	liveChecks["tools_store"] = count(`SELECT sum(mv.delta) FROM (SELECT DISTINCT new_id FROM legacy_map WHERE entity = 'tool_items' AND created) m JOIN tool_moves mv ON mv.tool_id::text = m.new_id`)
	liveChecks["project_payments_total"] = count(`SELECT sum(p.amount) FROM legacy_map m JOIN projects j ON j.id::text = m.new_id AND j.status = 'active'
		JOIN project_payments p ON p.project_id = j.id AND p.status <> 'cancelled' WHERE m.entity = 'projects'`)
	liveChecks["projects_by_stage"] = func(ctx context.Context, db *sql.DB) (any, error) {
		rows, err := db.QueryContext(ctx, `SELECT j.stage::text, count(*) FROM legacy_map m JOIN projects j ON j.id::text = m.new_id WHERE m.entity = 'projects' AND j.status = 'active' GROUP BY 1`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var k string
			var n int64
			if err := rows.Scan(&k, &n); err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, rows.Err()
	}
}

var _ = time.Now
