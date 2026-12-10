package legacy

import (
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"alamani/internal/apps/bookings"
	"alamani/internal/platform/httpx"
)

// ═══ 45 التدقيق ويا الحجز · 46–47 الآجل ودفعاته (بروفة 12-07) ═══
// الحجز المنجز بالقديم وفاتورته معتمدة ← تدقيق «معتمد» بالجديد والحجز يتسكّر (مثل اعتماد المحاسب بالضبط) — فما يرجع بقائمة التدقيق.
// عليه آجل حي ← التدقيق نوعه «آجل» والمستلم = المتوقع − مبلغ الآجل، والآجل نفسه ودفعاته من 46–47.
// مدقق ومو معتمد ← تدقيق «مدقق» ينتظر الاعتماد. ماكو تدقيق ← يبقى «منجز» والمحاسب يدققه (المتوقع = total، والمستلم القديم اقتراح).

var verdictMap = map[string]string{"OK": "match", "MATCHED": "match", "MATCH": "match", "MISMATCH": "mismatch", "PRICE_ERROR": "price_error"}

// auditRow آخر صف فاتورة ليدر (45) للحجز.
func auditRow(r *run, bookingOld string) *row {
	var best *row
	rows := r.kids["booking_audits"][bookingOld]
	for i := range rows {
		rw := &rows[i]
		if best == nil || rw.V["approved_at"]+rw.V["audited_at"] >= best.V["approved_at"]+best.V["audited_at"] {
			best = rw
		}
	}
	return best
}

func importAudit(r *run, c *x, bid string, total int64) (string, error) {
	ar := auditRow(r, c.OldID)
	get := func(k string) string {
		if ar != nil && ar.V[k] != "" {
			return ar.V[k]
		}
		return c.v(k)
	}
	approved := strings.ToUpper(get("status")) == "APPROVED" || strings.ToUpper(c.v("invoice_status")) == "APPROVED"
	if ar != nil && ar.V["status"] != "" {
		approved = strings.ToUpper(ar.V["status"]) == "APPROVED"
	}
	verdictOld := ""
	if ar != nil {
		verdictOld = strings.ToUpper(ar.V["audit_verdict"])
	}
	if !approved && verdictOld == "" {
		return "done", nil // ما تدقق بالقديم ← المحاسب يدققه بالجديد
	}
	expected := total
	kind, verdict := "normal", "match"
	if verdictOld != "" && verdictOld != "FREE" && verdictOld != "CREDIT" {
		if v := verdictMap[verdictOld]; v != "" {
			verdict = v
		} else {
			c.warn("W_AUDIT_SKIPPED", "audit_verdict", "حكم التدقيق «%s» بالحجز %s مو معروف — دخل «منجز» والمحاسب يدققه", verdictOld, c.v("code"))
			return "done", nil
		}
	}
	free := verdictOld == "FREE"
	if ar != nil {
		if b, _ := parseBool("is_free", ar.V["is_free"]); b {
			free = true
		}
	}
	var received int64
	note := ""
	if ar != nil {
		note = httpx.CleanText(ar.V["audit_note"])
		if free && runeLen(note) < 3 {
			note = httpx.CleanText(ar.V["free_reason_note"])
		}
	}
	var creditAmt int64
	switch crs := r.kids["credits_by_booking"][c.OldID]; {
	case free:
		kind, received = "free", 0
	case len(crs) > 0:
		a, err := parseMoney("amount", crs[0].V["amount"])
		if err != nil || a <= 0 || a > expected {
			c.warn("W_AUDIT_SKIPPED", "", "آجل الحجز %s (%s) ما يطابق المتوقع %d — دخل «منجز» والمحاسب يدققه", c.v("code"), crs[0].V["amount"], expected)
			return "done", nil
		}
		kind, creditAmt, received = "credit", a, expected-a
	default:
		received = expected
		for _, k := range []string{"audited_amount", "amount_collected"} {
			var v string
			if k == "audited_amount" && ar != nil {
				v = ar.V[k]
			} else if k == "amount_collected" {
				v = c.v(k)
			}
			if v == "" {
				continue
			}
			if m, err := parseMoney(k, v); err == nil && m >= 0 {
				received = m
				break
			}
		}
	}
	if verdict != "match" || kind == "free" {
		if runeLen(note) < 3 {
			note = "تدقيق من النظام القديم"
		}
	}
	invoice := strings.TrimSpace(get("external_invoice_no"))
	if runeLen(invoice) > 60 {
		invoice = ""
	}
	status := "audited"
	if approved {
		switch {
		case verdict != "match":
			c.warn("W_AUDIT_SKIPPED", "audit_verdict", "الحجز %s معتمد بالقديم بس حكمه مو «مطابق» — دخل «مدقق» ينتظر الاعتماد", c.v("code"))
		case kind == "normal" && invoice == "":
			c.warn("W_AUDIT_NO_INVOICE", "external_invoice_no", "الحجز %s معتمد بالقديم بلا رقم فاتورة — دخل «مدقق» ينتظر الاعتماد برقم", c.v("code"))
		default:
			status = "approved"
		}
	}
	auditor := r.by.ID
	if ar != nil {
		if v := ar.V["audited_by_old_id"]; v != "" {
			if m, _ := r.mapGet("employees", v); m != nil {
				auditor = m.ID
			}
		}
	}
	approver := r.by.ID // المالك المستورِد يثبّت اعتماد القديم (القيد: اللي دقق ما يعتمد إلا المالك)
	auditedAt, approvedAt := r.asOf, r.asOf
	if ar != nil {
		if t, err := parseTS("audited_at", ar.V["audited_at"]); err == nil && ar.V["audited_at"] != "" {
			auditedAt = t
		}
		if t, err := parseTS("approved_at", ar.V["approved_at"]); err == nil && ar.V["approved_at"] != "" {
			approvedAt = t
		}
	}
	if _, err := r.tx.ExecContext(r.ctx, `SAVEPOINT fa`); err != nil {
		return "", err
	}
	toProjects := false
	err := func() error {
		var round int
		if err := r.tx.QueryRowContext(r.ctx, `SELECT round, holder = 'projects' FROM bookings WHERE id = $1`, bid).Scan(&round, &toProjects); err != nil {
			return err
		}
		ver := 1
		var appBy, appAt, inv any
		if status == "approved" {
			ver, appBy, appAt = 2, approver, approvedAt
			inv = nz(invoice)
		}
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO booking_audits (booking_id, version, verdict, kind, expected, received, note, status, invoice_no, audited_by, audited_at, approved_by, approved_at, round)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, bid, ver, verdict, kind, expected, received, nz(note), status, inv, auditor, auditedAt, appBy, appAt, round); err != nil {
			return err
		}
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO booking_audit_versions (booking_id, version, action, verdict, kind, expected, received, note, by_id, at) VALUES ($1, 1, 'audit', $2, $3, $4, $5, $6, $7, $8)`,
			bid, verdict, kind, expected, received, nz(note), auditor, auditedAt); err != nil {
			return err
		}
		if status != "approved" {
			return nil
		}
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO booking_audit_versions (booking_id, version, action, verdict, kind, expected, received, invoice_no, reason, by_id, at) VALUES ($1, 2, 'approve', $2, $3, $4, $5, $6, 'معتمد بالنظام القديم', $7, $8)`,
			bid, verdict, kind, expected, received, inv, approver, approvedAt); err != nil {
			return err
		}
		if toProjects {
			// (12-10 بروفة دازاي) الحجز المرحّل للمشاريع ما يتسكّر من الحجوزات (شغله بالمشاريع) — چان يطيّح الفحص كله
			return nil
		}
		return bookings.CloseFromAudit(r.ctx, r.tx, bid, invoice, approver)
	}()
	if err != nil {
		if _, e2 := r.tx.ExecContext(r.ctx, `ROLLBACK TO SAVEPOINT fa`); e2 != nil {
			return "", e2
		}
		r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT fa`) // ROLLBACK TO يخليه عايش
		if _, ok := dbErr(err).(rowErr); !ok {
			return "", err
		}
		c.warn("W_AUDIT_SKIPPED", "invoice_status", "تدقيق الحجز %s من القديم ما انكتب (%s) — دخل «منجز» والمحاسب يدققه", c.v("code"), dbErr(err).Error())
		return "done", nil
	}
	r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT fa`)
	if kind == "credit" {
		r.creditAudited[c.OldID] = creditAmt
	}
	if status == "approved" && !toProjects {
		return "closed", nil
	}
	return "done", nil
}

// ═══ 46 الآجل ═══

func creditTitle(c *x) string {
	who := c.v("customer_name")
	if who == "" {
		who = c.v("title")
	}
	amt, _ := parseMoney("amount", c.v("amount"))
	paid, _ := parseMoney("paid_total", c.v("paid_total"))
	return strings.TrimSpace(fmt.Sprintf("💳 آجل %s — %s · %s د.ع (الباقي %s)", who, c.v("title"), fmtMoney(amt), fmtMoney(amt-paid)))
}

func credit(r *run, c *x) (outcome, error) {
	amt, err := c.moneyOpt("amount")
	if err != nil {
		return outcome{}, err
	}
	if amt == nil || *amt <= 0 {
		return outcome{}, rerr("E_MONEY_NEGATIVE", "amount", "مبلغ الآجل لازم أكثر من صفر")
	}
	paid := int64(0)
	if p, err := c.moneyOpt("paid_total"); err != nil {
		return outcome{}, err
	} else if p != nil {
		paid = *p
	}
	who := c.v("customer_name")
	if who == "" {
		who = c.v("title")
	}
	kind := strings.ToUpper(c.v("kind"))
	if kind != "BOOKING" || c.v("booking_old_id") == "" {
		// آجل الجديد على الحجوزات بس: آجل المشروع يتابع بدفعات المشروع، والآجل اليدوي (بيع بلا حجز) ما إله مكان — أرشيف وقائمة للمحاسب
		if kind == "PROJECT" {
			c.warn("W_PROJECT_CREDIT", "kind", "آجل مشروع «%s» (الباقي %d): يتابع بدفعات المشروع بالجديد — انحفظ بالأرشيف", who, *amt-paid)
		} else {
			c.warn("W_CREDIT_NO_BOOKING", "kind", "آجل «%s» بلا حجز (الباقي %d) — الجديد ما بي آجل بلا حجز؛ انحفظ بالأرشيف وبقائمة «آجل مفتوح بالقديم»", who, *amt-paid)
		}
		r.todo("credits_open_old", todo{OldID: c.OldID, Code: c.v("booking_old_id"), Text: fmt.Sprintf("%s · %s · المبلغ %d · الباقي %d د.ع", who, c.v("title"), *amt, *amt-paid)})
		return outcome{Kind: "archive"}, nil
	}
	bid, err := c.ref("booking_old_id", "bookings")
	if err != nil {
		var re rowErr
		if e, ok := err.(rowErr); ok {
			re = e
		}
		if re.Code == "E_REF_MISSING" {
			var n int
			r.tx.QueryRowContext(r.ctx, `SELECT count(*) FROM legacy_records WHERE entity = 'bookings' AND old_id = $1`, c.v("booking_old_id")).Scan(&n)
			if n > 0 {
				c.warn("W_CREDIT_BOOKING_HISTORY", "booking_old_id", "آجل «%s» على حجز تاريخ (أرشيف) — انحفظ بالأرشيف وبقائمة «آجل مفتوح بالقديم»", who)
				r.todo("credits_open_old", todo{OldID: c.OldID, Code: c.v("booking_old_id"), Text: fmt.Sprintf("%s · المبلغ %d · الباقي %d د.ع", who, *amt, *amt-paid)})
				return outcome{Kind: "archive"}, nil
			}
		}
		return outcome{}, err
	}
	var cust, bstatus, bcode string
	if err := r.tx.QueryRowContext(r.ctx, `SELECT customer_id, status, code FROM bookings WHERE id::text = $1`, bid).Scan(&cust, &bstatus, &bcode); err != nil {
		return outcome{}, err
	}
	var other string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM credits WHERE booking_id::text = $1 AND status = 'open'`, bid).Scan(&other)
	if other != "" {
		c.warn("W_CREDIT_LINKED", "booking_old_id", "الحجز %s عليه آجل مفتوح بالجديد — انربط بيه وما تكرر", bcode)
		return outcome{Kind: "linked", Table: "credits", ID: other, Data: map[string]any{"amount": *amt, "paid_total": paid}}, nil
	}
	if a, ok := r.creditAudited[c.v("booking_old_id")]; !ok || a != *amt {
		c.warn("W_CREDIT_NOT_AUDITED", "booking_old_id", "آجل الحجز %s انفتح بالجديد بس تدقيقه (فاتورة الليدر) مو معتمد بالقديم — المحاسب يدقق الحجز «آجل» بنفس المبلغ", bcode)
	}
	var reason []string
	if v := c.v("due_date"); v != "" {
		if d, err := parseDate("due_date", v); err == nil {
			reason = append(reason, "يستحق "+d.Format("2006-01-02"))
		} else {
			c.warn("W_DUE_DATE", "due_date", "موعد الآجل «%s» ما ينقرا — انشال", v)
		}
	}
	if v := httpx.CleanText(c.v("note")); v != "" {
		reason = append(reason, v)
	}
	reason = append(reason, "من النظام القديم")
	opened := r.asOf
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		opened = *t
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO credits (booking_id, customer_id, amount, opened_by, opened_at, reason) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		bid, cust, *amt, c.actor("created_by_old_id"), opened, cut(strings.Join(reason, " · "), 500)).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "credits", ID: id, Created: true, Data: map[string]any{"amount": *amt, "paid_total": paid, "due_date": c.v("due_date")}}, nil
}

// ═══ 47 دفعات الآجل ═══

func creditPayment(r *run, c *x) (outcome, error) {
	p := c.v("credit_old_id")
	if why, ok := r.rejected["credits"][p]; ok {
		return outcome{}, rerr("E_REF_REJECTED", "credit_old_id", "يأشر على آجل %s اللي ما انقبل (%s)", p, why)
	}
	m, err := r.mapGet("credits", p)
	if err != nil {
		return outcome{}, err
	}
	if m == nil || m.Table != "credits" {
		return outcome{Kind: "archive"}, nil // آجله أرشيف (تاريخ/مشروع/بلا حجز)
	}
	if !m.Created {
		c.warn("W_CREDIT_LINKED", "credit_old_id", "دفعة %s على آجل كان موجود بالجديد — ما انكتبت (أرشيف)", c.OldID)
		return outcome{Kind: "archive"}, nil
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
	paidOn, err := parseDate("paid_at", pv)
	if err != nil {
		if t, e2 := parseTS("paid_at", pv); e2 == nil {
			paidOn, err = bdDay(t), nil
		} else {
			return outcome{}, err
		}
	}
	at := r.asOf
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		at = *t
	}
	var id string
	err = r.tx.QueryRowContext(r.ctx, `INSERT INTO credit_payments (credit_id, amount, paid_on, note, by_id, at) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		m.ID, *amt, paidOn, nz(cut(httpx.CleanText(c.v("note")), 500)), c.actor("by_old_id"), at).Scan(&id)
	if pe, ok := err.(*pq.Error); ok && strings.Contains(pe.Message, "تعبر باقي الآجل") {
		return outcome{}, rerr("E_CREDIT_OVERPAID", "amount", "دفعات الآجل تعبر مبلغه (%s)", pe.Message)
	}
	if err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "credit_payments", ID: id, Created: true}, nil
}

// creditPaymentsAfter يقارن مجموع الدفعات بالجديد ويا paid_total بالقديم، والمسدد كامل يتسكّر.
func creditPaymentsAfter(r *run) error {
	rows, err := r.tx.QueryContext(r.ctx, `SELECT m.old_id, c.id, c.amount, COALESCE((SELECT sum(p.amount) FROM credit_payments p WHERE p.credit_id = c.id AND p.status = 'active'), 0),
		COALESCE((m.data->>'paid_total')::bigint, -1), c.status
		FROM legacy_map m JOIN credits c ON c.id::text = m.new_id WHERE m.entity = 'credits' AND m.created`)
	if err != nil {
		return err
	}
	type cr struct {
		old, id, st       string
		amt, paid, oldPay int64
	}
	var list []cr
	for rows.Next() {
		var x cr
		if err := rows.Scan(&x.old, &x.id, &x.amt, &x.paid, &x.oldPay, &x.st); err != nil {
			rows.Close()
			return err
		}
		list = append(list, x)
	}
	rows.Close()
	for _, x := range list {
		if x.oldPay >= 0 && x.oldPay != x.paid {
			r.issue("warning", "W_CREDIT_PAID_DIFFERS", "", fmt.Sprintf("آجل %s: المدفوع بالقديم %d وبالجديد %d — راجع ملف الدفعات", x.old, x.oldPay, x.paid), 0, x.old)
		}
		if x.st == "open" && x.paid == x.amt {
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE credits SET status = 'paid', closed_at = now() WHERE id = $1`, x.id); err != nil {
				return err
			}
		}
	}
	return nil
}

func fmtMoney(n int64) string {
	s := fmt.Sprint(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

var _ = time.Now
