package legacy

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"alamani/internal/platform/httpx"
)

// ═══ 40–45 الحجوزات (العقد ٦.٤٠) ═══
// الحجز الحي ينكتب «جديد» ويمشي بالأسهم (bookings_guard) بالأدلة الموجودة بالقديم بس:
// الكادر (41) والمراحل (42 أو أعمدة الحجز) والتقرير (43) وصور «بعد» (44) — كلها بنفس SAVEPOINT الحجز.
// صفوف 41–45 اللي انكتبت ويا حجزها تنحسب بملفها؛ الباقي (حجز تاريخ، ضغطة ثانية، تقرير أقدم) أرشيف.

var childFiles = map[string]int{"booking_crew": 41, "booking_stages": 42, "booking_reports": 43, "booking_photos": 44, "booking_audits": 45, "quotation_items": 39}

func bookingsIndex(r *run, t *table) error {
	for ent, num := range childFiles {
		if num < 40 {
			continue
		}
		sp := &fileSpec{Num: num, Entity: ent}
		ct := r.pkg.tables[sp.File()]
		if ct == nil {
			continue
		}
		m := map[string][]row{}
		for _, rw := range ct.Rows {
			if b := rw.V["booking_old_id"]; b != "" && rw.V["old_id"] != "" {
				m[b] = append(m[b], rw)
			}
		}
		r.kids[ent] = m
	}
	// الآجل الحي (46) برقم الحجز — الحجز المعتمد بآجل يدخل تدقيق «آجل» والباقي = مبلغ الآجل
	if ct := r.pkg.tables["46_credits.csv"]; ct != nil {
		m := map[string][]row{}
		for _, rw := range ct.Rows {
			if b := rw.V["booking_old_id"]; b != "" && strings.ToLower(rw.V["scope"]) == "live" && strings.ToUpper(rw.V["kind"]) == "BOOKING" {
				m[b] = append(m[b], rw)
			}
		}
		r.kids["credits_by_booking"] = m
	}
	return nil
}

func bookingTitle(c *x) string {
	return strings.TrimSpace(fmt.Sprintf("حجز %s — %s", c.v("code"), c.v("status_old")))
}

var stageMap = map[string]string{"ACCEPTED": "received", "MATERIALS": "materials", "DEPARTED": "departed", "ARRIVED": "arrived", "STARTED": "started", "COMPLETED": "finished"}
var stageCols = []struct{ col, stage string }{{"accepted_at", "received"}, {"materials_ready_at", "materials"}, {"departed_at", "departed"}, {"arrived_at", "arrived"}, {"started_at", "started"}, {"completed_at", "finished"}}
var stageOrder = map[string]int{"received": 1, "materials": 2, "departed": 3, "arrived": 4, "started": 5, "finished": 6}
var codeRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,30}$`)

type pending struct{ ent, oid, kind string }

func booking(r *run, c *x) (outcome, error) {
	st := strings.ToUpper(c.v("status_old"))
	switch st {
	case "PENDING", "WAITING", "CONFIRMED", "IN_PROGRESS", "PARTIAL", "COMPLETED":
	default:
		return outcome{}, rerr("E_SCOPE_MISMATCH", "status_old", "%s: الحالة «%s» ما تطابق live (المقبول: PENDING, WAITING, CONFIRMED, IN_PROGRESS, PARTIAL, COMPLETED)", c.OldID, c.v("status_old"))
	}
	cust, err := c.ref("customer_old_id", "customers")
	if err != nil {
		if id, e2 := c.ref("customer_old_id", "gps_customers"); e2 == nil && id != "" {
			cust, err = id, nil
		} else {
			return outcome{}, err
		}
	}
	kindID, err := bookingKind(r, c.v("booking_type"))
	if err != nil {
		return outcome{}, err
	}
	// تجربة النقل 12-09: المصدّر يحسب urgent = (priority = URGENT OR urgency = ASAP)، وurgency فاضي بأغلب الحجوزات
	// فالنتيجة NULL ← خانة فاضية. الفاضي هنا = «مو مستعجل» (الأولوية NORMAL)، مو خطأ يرمي الحجز للأرشيف.
	urgent := false
	if strings.TrimSpace(c.v("urgent")) != "" {
		if urgent, err = parseBool("urgent", c.v("urgent")); err != nil {
			return outcome{}, err
		}
	}
	created, err := parseTS("created_at", c.v("created_at"))
	if err != nil {
		return outcome{}, err
	}
	// الموعد (٥.٣)
	var appt, startMin, dur, shift any
	if t, err := c.tsOpt("scheduled_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		bt := t.In(bd)
		day := bdDay(*t)
		sm := bt.Hour()*60 + bt.Minute()
		d := 0
		if e, err := c.tsOpt("scheduled_end_at"); err != nil {
			return outcome{}, err
		} else if e != nil {
			d = int(e.Sub(*t).Minutes())
		}
		if d < 15 || d > 720 || sm+d > 1440 {
			if d != 0 {
				c.warn("W_DEFAULT_DURATION", "scheduled_end_at", "مدة الحجز %s بالقديم (%d دقيقة) برّا 15–720 أو تعبر اليوم — انحطت ساعة، عدّلها", c.v("code"), d)
			} else {
				c.warn("W_DEFAULT_DURATION", "scheduled_end_at", "مدة الحجز %s مو مسجلة بالقديم — انحطت ساعة، عدّلها", c.v("code"))
			}
			d = 60
			if sm+d > 1440 {
				d = 1440 - sm
			}
		}
		if d >= 15 {
			appt, startMin, dur = day, sm, d
			sh := strings.ToLower(c.v("shift"))
			if sh != "morning" && sh != "evening" {
				var split int
				if err := r.tx.QueryRowContext(r.ctx, `SELECT shift_split FROM bookings_config`).Scan(&split); err != nil {
					split = 840
				}
				sh = "morning"
				if sm >= split {
					sh = "evening"
				}
			}
			shift = sh
		} else {
			c.warn("W_NO_SLOT", "scheduled_at", "موعد الحجز %s بآخر الليل وما يكفي ربع ساعة — دخل بلا موعد", c.v("code"))
		}
	}
	addr := httpx.CleanName(strings.Trim(c.v("address")+" — "+c.v("address_description"), " —"))
	var notes []string
	if runeLen(addr) > 300 {
		notes = append(notes, "العنوان الكامل: "+addr)
		addr = cut(addr, 300)
	}
	for _, k := range []struct{ col, label string }{{"notes", "ملاحظات"}, {"admin_notes", "ملاحظات الإدارة"}, {"crew_notes", "ملاحظات الكادر"}, {"project_notes", "ملاحظات المشروع"},
		{"location_url", "الموقع"}, {"map_location", "الخريطة"}, {"internal_employee_name", "الموظف (حجز داخلي)"}, {"internal_department", "القسم (حجز داخلي)"}, {"waiting_note", "سبب الانتظار"}} {
		if v := c.v(k.col); v != "" {
			notes = append(notes, k.label+": "+v)
		}
	}
	var dc, vt any
	if n, err := c.intOpt("device_count"); err != nil {
		return outcome{}, err
	} else if n != nil && c.v("vehicle_type") != "" && *n >= 1 && *n <= 1000 && runeLen(c.v("vehicle_type")) >= 2 {
		dc, vt = *n, cut(c.v("vehicle_type"), 60)
	} else if n != nil || c.v("vehicle_type") != "" {
		notes = append(notes, fmt.Sprintf("الأجهزة: %s · نوع السيارة: %s", c.v("device_count"), c.v("vehicle_type")))
		c.warn("W_DEVICES_HALF", "device_count", "الحجز %s: عدد الأجهزة ونوع السيارة لازم سوة — انكتبوا بالملاحظات", c.v("code"))
	}
	allNotes := strings.Join(notes, "\n")
	overflow := ""
	if runeLen(allNotes) > 2000 {
		overflow = allNotes
		allNotes = cut(allNotes, 2000)
	}
	var lat, lng any
	if a, err := c.numOpt("lat"); err != nil {
		return outcome{}, err
	} else if b, err := c.numOpt("lng"); err != nil {
		return outcome{}, err
	} else if a != nil && b != nil && *a >= -90 && *a <= 90 && *b >= -180 && *b <= 180 {
		lat, lng = *a, *b
	}
	holder := strings.ToLower(c.v("holder_hint"))
	if holder != "bookings" && holder != "technicians" && holder != "projects" {
		return outcome{}, rerr("E_ENUM", "holder_hint", "holder_hint: «%s» مو من القيم المقبولة (bookings, technicians, projects)", c.v("holder_hint"))
	}
	source := map[string]string{"PARTNER": "partner", "CUSTOMER_APP": "customer_app"}[strings.ToUpper(c.v("source_old"))]
	if source == "" {
		source = "staff"
	}
	var total int64
	for _, k := range map[bool][]string{false: {"quoted_price"}, true: {"invoice_net_total", "quoted_price"}}[st == "COMPLETED"] {
		if m, err := c.moneyOpt(k); err != nil {
			return outcome{}, err
		} else if m != nil {
			if *m < 0 {
				return outcome{}, rerr("E_MONEY_NEGATIVE", k, "%s سالب", k)
			}
			total = *m
			break
		}
	}
	var codeArg any
	if code := c.v("code"); codeRe.MatchString(code) {
		var used string
		r.tx.QueryRowContext(r.ctx, `SELECT id FROM bookings WHERE code = $1`, code).Scan(&used)
		if used == "" {
			codeArg = code
		}
	}
	var returnOf any
	if p := c.v("parent_booking_old_id"); p != "" {
		if m, _ := r.mapGet("bookings", p); m != nil {
			returnOf = m.ID
		}
	}
	by := c.actor("created_by_old_id")
	var id, newCode string
	q := `INSERT INTO bookings (customer_id, kind_id, urgent, source, source_ref, address_text, notes, device_count, vehicle_type, holder, appointment, shift, start_min, duration_minutes,
		return_of, total, created_by, created_at, lat, lng` + map[bool]string{true: ", code", false: ""}[codeArg != nil] + `)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20` + map[bool]string{true: ",$21", false: ""}[codeArg != nil] + `) RETURNING id, code`
	args := []any{cust, kindID, urgent, source, cut("avg:"+c.v("code"), 120), nz(addr), nz(allNotes), dc, vt, holder, appt, shift, startMin, dur, returnOf, total, by, created, lat, lng}
	if codeArg != nil {
		args = append(args, codeArg)
	}
	if err := r.tx.QueryRowContext(r.ctx, q, args...).Scan(&id, &newCode); err != nil {
		return outcome{}, err
	}
	status := "new"
	var pend []pending
	downgrade := ""
	down := func(why string) {
		downgrade = why
		c.warn("W_STATE_DOWNGRADED", "status_old", "الحجز %s %s بالقديم بس %s — دخل «%s»", c.v("code"), st, why, statusAr[status])
		r.todo("bookings_downgraded", todo{OldID: c.OldID, Code: newCode, Text: why})
	}
	// بانتظار الزبون: القديم PENDING ويا waiting_since، أو WAITING صريح (المصدّر يطلّعه هيچ — بروفة 12-07)
	if st == "PENDING" || st == "WAITING" {
		if w, err := c.tsOpt("waiting_since"); err != nil {
			return outcome{}, err
		} else if w != nil {
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE bookings SET status = 'waiting', waiting_since = $2 WHERE id = $1`, id, *w); err != nil {
				return outcome{}, err
			}
			status = "waiting"
		} else if st == "WAITING" {
			down("ماكو وقت بداية الانتظار")
		}
	}
	// الكادر (41)
	crew, leader, err := bookingCrew(r, c, id, &pend)
	if err != nil {
		return outcome{}, err
	}
	// PARTIAL (القديم: انشغل جزء وتوقف بتقرير «متوقف») ← «بالشغل» ويا تقرير التوقف، و«إنجاز» ما ينكتب
	want := map[string]int{"PENDING": 0, "WAITING": 0, "CONFIRMED": 1, "IN_PROGRESS": 2, "PARTIAL": 2, "COMPLETED": 3}[st]
	if st == "PARTIAL" {
		c.warn("W_PARTIAL", "status_old", "الحجز %s «شغل جزئي» بالقديم — دخل «بالشغل» ويا تقرير التوقف؛ الليدر يكمّله (أو يأجله لزيارة ثانية)", c.v("code"))
		r.todo("bookings_partial", todo{OldID: c.OldID, Code: c.v("code"), Text: "شغل جزئي — ينسّق الزيارة الجاية"})
	}
	if want >= 1 {
		if leader == "" || appt == nil {
			why := "ماكو ليدر"
			if leader != "" {
				why = "ماكو موعد كامل"
			}
			down(why)
		} else {
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE bookings SET status = 'confirmed', waiting_since = NULL WHERE id = $1`, id); err != nil {
				return outcome{}, err
			}
			status = "confirmed"
		}
	}
	if status == "confirmed" {
		// «إنجاز» (6) ما ينكتب هنا: ينكتب بس بعد التقرير وقبل «منجز» — حتى الحجز اللي نزل «بالشغل» يقدر الليدر يكمّله (بروفة 12-07 B1123)
		maxStage := map[int]int{1: 4, 2: 5, 3: 5}[want]
		have, err := bookingStages(r, c, id, crew, leader, 1, maxStage, &pend)
		if err != nil {
			return outcome{}, err
		}
		if want >= 2 {
			if !have["started"] {
				down("ماكو ضغطة «بدء»")
			} else {
				if _, err := r.tx.ExecContext(r.ctx, `UPDATE bookings SET status = 'in_progress' WHERE id = $1`, id); err != nil {
					return outcome{}, err
				}
				status = "in_progress"
			}
		}
		if st == "PARTIAL" && status == "in_progress" {
			if _, err := bookingReport(r, c, id, &pend); err != nil {
				return outcome{}, err
			}
		}
		if want == 3 && status == "in_progress" {
			rep, err := bookingReport(r, c, id, &pend)
			if err != nil {
				return outcome{}, err
			}
			if rep {
				fin, err := bookingStages(r, c, id, crew, leader, 6, 6, &pend)
				if err != nil {
					return outcome{}, err
				}
				have["finished"] = fin["finished"]
			}
			switch {
			case !rep:
				down("ماكو تقرير عمل — الليدر يكمّله")
			case !have["finished"]:
				down("ماكو ضغطة «إنجاز»")
			default:
				var doneAt time.Time
				r.tx.QueryRowContext(r.ctx, `SELECT at FROM booking_stages WHERE booking_id = $1 AND round = 1 AND stage = 'finished'`, id).Scan(&doneAt)
				// رقم الفاتورة ينكتب بالجديد وقت «الورق» (المنجز بلا رقم؛ المسكّر بيه — bookings_closed_how) ← يبقى بالحدث
				if _, err := r.tx.ExecContext(r.ctx, `UPDATE bookings SET status = 'done', done_at = $2 WHERE id = $1`, id, doneAt); err != nil {
					return outcome{}, err
				}
				status = "done"
			}
		}
	}
	if err := bookingPhotos(r, c, id, &pend); err != nil {
		return outcome{}, err
	}
	// التدقيق من القديم: الفاتورة المعتمدة ← تدقيق معتمد والحجز يتسكّر (والآجل من 46)؛ المدقق بس ← «مدقق» ينتظر الاعتماد
	if status == "done" {
		if status, err = importAudit(r, c, id, total); err != nil {
			return outcome{}, err
		}
	}
	// الخدمات والسعر بالحدث (٦.٤٠ب)
	var services []map[string]any
	for _, s := range splitList(c.v("service_old_ids")) {
		e := map[string]any{"oldId": s}
		if m, _ := r.mapGet("services", s); m != nil {
			e["serviceId"], e["name"] = m.ID, m.Data["name"]
		} else {
			c.warn("W_SERVICE_UNMAPPED", "service_old_ids", "خدمة %s بالحجز %s ما إلها مقابل بالجديد — الحجز انتقل", s, c.v("code"))
		}
		services = append(services, e)
	}
	ev := map[string]any{"old_id": c.OldID, "old_code": c.v("code"), "old_status": st, "services": services}
	for _, k := range cols("quoted_price amount_collected advance_paid invoice_net_total invoice_status external_invoice_no maintenance_type work_type project_speed waiting_kind work_stopped_at work_stop_reason") {
		if v := c.v(k); v != "" {
			ev[k] = v
		}
	}
	if m, err := c.moneyOpt("amount_collected"); err == nil && m != nil && *m >= 0 {
		ev["collected"] = *m // رقم مقروء — اقتراح «المستلم» بشاشة التدقيق
	}
	if overflow != "" {
		ev["notes_overflow"] = overflow
	}
	if st == "PARTIAL" { // النسبة وشنو باقي من آخر تقرير تقدّم (ملف 43 BookingProgressReport:)
		if p := progressOf(r, c.OldID); p != nil {
			ev["partial_progress"] = p
		}
	}
	if downgrade != "" {
		ev["downgraded_reason"] = downgrade
	}
	evj, _ := json.Marshal(ev)
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO booking_events (booking_id, kind, to_status, data, reason, by_id) VALUES ($1, 'imported', $2, $3, 'من النظام القديم', $4)`, id, status, evj, r.by.ID); err != nil {
		return outcome{}, err
	}
	if status != "closed" {
		r.todo("bookings_need_lines", todo{OldID: c.OldID, Code: newCode, Text: fmt.Sprintf("%s · %s · %d د.ع", statusAr[status], c.v("code"), total)})
	}
	for _, p := range pend {
		if r.preDone[p.ent] == nil {
			r.preDone[p.ent] = map[string]string{}
		}
		r.preDone[p.ent][p.oid] = p.kind
		if p.kind == "created" {
			r.counts[(&fileSpec{Num: childFiles[p.ent], Entity: p.ent}).File()].Create++
		}
	}
	return outcome{Kind: "created", Table: "bookings", ID: id, Code: c.v("code"), Created: true, Data: map[string]any{"status": status, "code": newCode, "old_status": st}}, nil
}

// bookingKind نوع الحجز: REGULAR ← install، MAINTENANCE ← maint، وغيرها (SOLAR، SURVEY، DECOR، INTERNAL، COMPLAINT…) ← نفس الرمز بحروف صغيرة.
// المالك يضيف النوع بالقوائم المرجعية برمزه — ماكو تخمين.
func bookingKind(r *run, old string) (string, error) {
	up := strings.ToUpper(strings.TrimSpace(old))
	kcode := map[string]string{"REGULAR": "install", "MAINTENANCE": "maint"}[up]
	if kcode == "" {
		kcode = strings.ToLower(up)
	}
	if !purposeRe.MatchString(kcode) {
		return "", rerr("E_ENUM", "booking_type", "booking_type: «%s» مو رمز نوع حجز", old)
	}
	var kindID string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM settings_items WHERE kind = 'booking_kinds' AND code = $1 AND active`, kcode).Scan(&kindID)
	if kindID == "" {
		return "", rerr("E_SETUP", "booking_type", "نوع الحجز «%s» مو موجود بقائمة «أنواع الحجز» بالجديد — ضيفه بالقوائم المرجعية برمز %s وعيد الفحص", old, kcode)
	}
	return kindID, nil
}

var statusAr = map[string]string{"new": "جديد", "waiting": "بانتظار الزبون", "confirmed": "مثبّت", "in_progress": "بالشغل", "done": "منجز", "closed": "مسكّر"}

// progressOf آخر تقرير تقدّم للحجز: percentDone وremainingWork من عمود sheet.
func progressOf(r *run, bookingOld string) map[string]any {
	var best *row
	rows := r.kids["booking_reports"][bookingOld]
	for i := range rows {
		if strings.HasPrefix(rows[i].V["old_id"], "BookingProgressReport:") && (best == nil || rows[i].V["created_at"] > best.V["created_at"]) {
			best = &rows[i]
		}
	}
	if best == nil {
		return nil
	}
	var sheet map[string]any
	json.Unmarshal([]byte(best.V["sheet"]), &sheet)
	out := map[string]any{"report": best.V["old_id"], "at": best.V["created_at"]}
	for _, k := range []string{"percentDone", "remainingWork"} {
		if v, ok := sheet[k]; ok {
			out[k] = v
		}
	}
	if v := best.V["notes"]; v != "" {
		out["notes"] = cut(v, 500)
	}
	return out
}

// childErr خطأ بصف ابن (41–44) أثناء نقل حجزه: ينكتب بملفه والصف ينرفض، والحجز يكمل.
func childErr(r *run, ent string, rw row, err error, pend *[]pending) {
	re, ok := dbErr(err).(rowErr)
	if !ok {
		re = rowErr{"E_DB", "", err.Error()}
	}
	sp := &fileSpec{Num: childFiles[ent], Entity: ent}
	r.issueIn(sp.File(), "error", re.Code, re.Col, re.Msg, rw.Line, rw.V["old_id"])
	if r.rejected[ent] == nil {
		r.rejected[ent] = map[string]string{}
	}
	r.rejected[ent][rw.V["old_id"]] = re.Msg
	*pend = append(*pend, pending{ent, rw.V["old_id"], "rejected_pre"})
}

func childPut(r *run, ent string, rw row, table, id string, pend *[]pending) error {
	if err := r.mapPut(ent, rw.V["old_id"], outcome{Table: table, ID: id, Created: true}, rowHash(rw.V)); err != nil {
		return err
	}
	*pend = append(*pend, pending{ent, rw.V["old_id"], "created"})
	return nil
}

func bookingCrew(r *run, c *x, bid string, pend *[]pending) (crew []string, leader string, err error) {
	rows := append([]row(nil), r.kids["booking_crew"][c.OldID]...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].V["created_at"] < rows[j].V["created_at"] })
	type cand struct {
		rw    row
		acc   string
		lead  bool
		flag  bool
		at    time.Time
		asgBy string
	}
	var cs []cand
	seen := map[string]bool{}
	for _, rw := range rows {
		cx := &x{r: r, row: rw, OldID: rw.V["old_id"]}
		acc, err := cx.ref("employee_old_id", "employees")
		if err == nil && acc == "" {
			err = rerr("E_REQUIRED", "employee_old_id", "العمود employee_old_id لازم")
		}
		at, e2 := parseTS("created_at", rw.V["created_at"])
		if err == nil {
			err = e2
		}
		role := strings.ToUpper(rw.V["role"])
		if err == nil && role != "TECH_1" && role != "TECH_2" && role != "TECH_3" {
			err = rerr("E_ENUM", "role", "role: «%s» مو من القيم المقبولة (TECH_1, TECH_2, TECH_3)", rw.V["role"])
		}
		if err != nil {
			childErr(r, "booking_crew", rw, err, pend)
			continue
		}
		if seen[acc] {
			continue // نفس الشخص مرتين ← الثاني أرشيف
		}
		seen[acc] = true
		flag, _ := parseBool("is_leader_flag", rw.V["is_leader_flag"])
		var active bool
		r.tx.QueryRowContext(r.ctx, `SELECT active FROM accounts WHERE id::text = $1`, acc).Scan(&active)
		if !active {
			c.warn("W_CREW_INACTIVE", "employee_old_id", "بكادر الحجز %s موظف موقوف بالجديد", c.v("code"))
		}
		cs = append(cs, cand{rw: rw, acc: acc, lead: role == "TECH_1", flag: flag, at: at, asgBy: cx.actor("assigned_by_old_id")})
	}
	li := -1
	for i, cd := range cs {
		if cd.lead {
			if li >= 0 {
				c.warn("W_TWO_LEADERS", "role", "الحجز %s بيه أكثر من ليدر بالقديم — الأقدم ليدر والباقي مساعدين", c.v("code"))
				continue
			}
			li = i
		}
	}
	if li < 0 {
		for i, cd := range cs {
			if cd.flag {
				li = i
				c.warn("W_LEADER_FROM_FLAG", "role", "الحجز %s ماكو بيه TECH_1 — %s صار ليدر لأنه ليدر بالقديم", c.v("code"), cd.rw.V["employee_old_id"])
				break
			}
		}
	}
	for i, cd := range cs {
		role := "helper"
		if i == li {
			role, leader = "leader", cd.acc
		}
		var cid string
		if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO booking_crew (booking_id, account_id, role, assigned_by, assigned_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			bid, cd.acc, role, cd.asgBy, cd.at).Scan(&cid); err != nil {
			return nil, "", err
		}
		crew = append(crew, cd.acc)
		if err := childPut(r, "booking_crew", cd.rw, "booking_crew", cid, pend); err != nil {
			return nil, "", err
		}
	}
	return crew, leader, nil
}

type stageIn struct {
	stage     string
	at, recv  time.Time
	by        string
	lat, lng  any
	acc, dist any
	rw        *row
}

// bookingStages يكتب المراحل من minStage لحد maxStage (بالترتيب). يتنادى مرتين للمنجز: 1–5 ثم «إنجاز» وحده بعد التقرير.
func bookingStages(r *run, c *x, bid string, crew []string, leader string, minStage, maxStage int, pend *[]pending) (map[string]bool, error) {
	got := map[string]*stageIn{}
	rows := append([]row(nil), r.kids["booking_stages"][c.OldID]...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].V["pressed_at"] < rows[j].V["pressed_at"] })
	for i := range rows {
		rw := rows[i]
		stg := stageMap[strings.ToUpper(rw.V["stage"])]
		if stg != "" && stageOrder[stg] < minStage {
			continue // انكتبت بالنداء الأول
		}
		if stg == "" {
			if minStage > 1 {
				continue
			}
			childErr(r, "booking_stages", rw, rerr("E_ENUM", "stage", "stage: «%s» مو من القيم المقبولة", rw.V["stage"]), pend)
			continue
		}
		if got[stg] != nil || stageOrder[stg] > maxStage {
			continue // أول ضغطة بس؛ والباقي أرشيف
		}
		at, err := parseTS("pressed_at", rw.V["pressed_at"])
		if err != nil {
			childErr(r, "booking_stages", rw, err, pend)
			continue
		}
		recv, err := parseTS("received_at", rw.V["received_at"])
		if err != nil {
			childErr(r, "booking_stages", rw, err, pend)
			continue
		}
		cx := &x{r: r, row: rw, OldID: rw.V["old_id"]}
		s := &stageIn{stage: stg, at: at, recv: recv, by: leader, rw: &rows[i]}
		if v := rw.V["employee_old_id"]; v != "" {
			if m, _ := r.mapGet("employees", v); m != nil {
				s.by = m.ID
			}
		}
		if s.by == "" {
			s.by = cx.actor("employee_old_id")
		}
		la, e1 := parseNum("lat", rw.V["lat"])
		ln, e2 := parseNum("lng", rw.V["lng"])
		if e1 == nil && e2 == nil && la >= -90 && la <= 90 && ln >= -180 && ln <= 180 {
			s.lat, s.lng = la, ln
		}
		if a, err := parseNum("accuracy_m", rw.V["accuracy_m"]); err == nil && a >= 0 {
			s.acc = int(a + 0.5)
		}
		if d, err := parseNum("distance_m", rw.V["distance_m"]); err == nil && d >= 0 {
			s.dist = int(d + 0.5)
		}
		got[stg] = s
	}
	for _, sc := range stageCols {
		if got[sc.stage] != nil || stageOrder[sc.stage] > maxStage || stageOrder[sc.stage] < minStage {
			continue
		}
		if t, err := c.tsOpt(sc.col); err != nil {
			return nil, err
		} else if t != nil {
			by := leader
			if by == "" {
				by = r.by.ID
			}
			got[sc.stage] = &stageIn{stage: sc.stage, at: *t, recv: *t, by: by}
		}
	}
	have := map[string]bool{}
	list := make([]*stageIn, 0, len(got))
	for _, s := range got {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return stageOrder[list[i].stage] < stageOrder[list[j].stage] })
	for _, s := range list {
		if s.stage == "departed" {
			// الجديد يطلب «منين انطلقوا» (الشركة/حجز سابق/برّا) والقديم ما يسجله — ما نخترعه
			r.skippedDeparted++
			continue
		}
		if s.at.After(s.recv.Add(5 * time.Minute)) {
			c.warn("W_STAGE_RECEIVED", "received_at", "مرحلة %s بالحجز %s: الضغط بعد الاستلام — وقت الاستلام صار وقت الضغط", s.stage, c.v("code"))
			s.recv = s.at
		}
		var sid int64
		if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO booking_stages (booking_id, round, stage, at, received_at, lat, lng, accuracy_m, distance_m, crew, by_id)
			VALUES ($1, 1, $2, $3, $4, $5, $6, $7, $8, $9::uuid[], $10) RETURNING id`, bid, s.stage, s.at, s.recv, s.lat, s.lng, s.acc, s.dist, "{"+strings.Join(crew, ",")+"}", s.by).Scan(&sid); err != nil {
			return nil, err
		}
		have[s.stage] = true
		if s.rw != nil {
			if err := childPut(r, "booking_stages", *s.rw, "booking_stages", fmt.Sprint(sid), pend); err != nil {
				return nil, err
			}
		}
	}
	return have, nil
}

func bookingReport(r *run, c *x, bid string, pend *[]pending) (bool, error) {
	rows := append([]row(nil), r.kids["booking_reports"][c.OldID]...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].V["created_at"] > rows[j].V["created_at"] }) // الأحدث أول
	for _, rw := range rows {
		if strings.Contains(rw.V["old_id"], ":") && !strings.HasPrefix(rw.V["old_id"], "WorkReport:") {
			continue // تقرير التقدم/الكشف ← أرشيف
		}
		cx := &x{r: r, row: rw, OldID: rw.V["old_id"]}
		err := func() error {
			by, err := cx.ref("employee_old_id", "employees")
			if err != nil {
				return err
			}
			if by == "" {
				by = cx.actor("employee_old_id")
			}
			outc := map[string]string{"COMPLETED": "complete", "STOPPED": "stopped"}[strings.ToUpper(rw.V["work_status"])]
			if outc == "" {
				return rerr("E_ENUM", "work_status", "work_status: «%s» مو من القيم المقبولة (COMPLETED, STOPPED)", rw.V["work_status"])
			}
			var stop any
			if outc == "stopped" {
				s := httpx.CleanName(rw.V["stop_reason"])
				if runeLen(s) < 3 {
					s = httpx.CleanName(c.v("work_stop_reason"))
				}
				if runeLen(s) < 3 {
					return rerr("E_REQUIRED", "stop_reason", "التقرير «متوقف» يحتاج سبب التوقف")
				}
				stop = s
			}
			clean, err := parseBool("cleaned_site", rw.V["cleaned_site"])
			if err != nil {
				return err
			}
			info, err := parseBool("gave_info", rw.V["gave_info"])
			if err != nil {
				return err
			}
			at, err := parseTS("created_at", rw.V["created_at"])
			if err != nil {
				return err
			}
			var rid int64
			if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO booking_reports (booking_id, round, outcome, stop_reason, problems, extra_requests, site_cleaned, customer_informed, by_id, at)
				VALUES ($1, 1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`, bid, outc, stop, nz(cut(rw.V["events"], 2000)), nz(cut(rw.V["extra_requests"], 2000)), clean, info, by, at).Scan(&rid); err != nil {
				return err
			}
			return childPut(r, "booking_reports", rw, "booking_reports", fmt.Sprint(rid), pend)
		}()
		if err != nil {
			if _, ok := dbErr(err).(rowErr); !ok {
				return false, err
			}
			childErr(r, "booking_reports", rw, err, pend)
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func bookingPhotos(r *run, c *x, bid string, pend *[]pending) error {
	for _, rw := range r.kids["booking_photos"][c.OldID] {
		if strings.ToUpper(rw.V["phase"]) != "AFTER" {
			continue // قبل/كشف/زبون ← أرشيف
		}
		cx := &x{r: r, row: rw, OldID: rw.V["old_id"]}
		err := func() error {
			fid, err := cx.fileID("file_old_id", "bookings", "after_photo", true)
			if err != nil {
				return err
			}
			at, err := parseTS("created_at", rw.V["created_at"])
			if err != nil {
				return err
			}
			by := cx.actor("employee_old_id")
			var pid int64
			if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO booking_photos (booking_id, round, file_id, taken_at, by_id) VALUES ($1, 1, $2, $3, $4) RETURNING id`, bid, fid, at, by).Scan(&pid); err != nil {
				return err
			}
			return childPut(r, "booking_photos", rw, "booking_photos", fmt.Sprint(pid), pend)
		}()
		if err != nil {
			if _, ok := dbErr(err).(rowErr); !ok {
				return err
			}
			childErr(r, "booking_photos", rw, err, pend)
		}
	}
	return nil
}

// bookingChild صفوف 41–45: اللي انكتب ويا حجزه انحسب؛ حجزه مرفوض = مرفوض؛ الباقي أرشيف.
func bookingChild(r *run, c *x) (outcome, error) {
	b := c.v("booking_old_id")
	if why, ok := r.rejected["bookings"][b]; ok && b != "" {
		return outcome{}, rerr("E_REF_REJECTED", "booking_old_id", "يأشر على حجز %s اللي ما انقبل (%s)", b, why)
	}
	if b != "" {
		if m, _ := r.mapGet("bookings", b); m != nil && r.cur.Entity == "booking_audits" {
			c.warn("W_AUDIT_IN_V2", "", "تدقيق الحجز %s انحفظ أرشيف — المحاسب يدققه بالجديد", b)
		}
	}
	return outcome{Kind: "archive"}, nil
}

// bookingsAfter تنبيه وحد للانطلاق اللي ما انكتب.
func bookingsAfter(r *run) error {
	if r.skippedDeparted > 0 {
		r.issue("warning", "W_DEPARTED_SKIPPED", "", fmt.Sprintf("%d ضغطة «انطلاق» ما انكتبت بالمراحل — الجديد يطلب منين انطلقوا والقديم ما يسجله (الوقت بقى بالأرشيف)", r.skippedDeparted), 0, "")
	}
	return nil
}

// pendingExpenses «مصاريف معلقة يرفعوها من جديد» (ملف 51).
func pendingExpenses(r *run) error {
	t := r.pkg.tables["51_expenses.csv"]
	if t == nil {
		return nil
	}
	for _, rw := range t.Rows {
		if strings.ToUpper(rw.V["status"]) == "PENDING" {
			r.todo("expenses_pending", todo{OldID: rw.V["old_id"], Text: fmt.Sprintf("%s · %s د.ع · %s", rw.V["employee_old_id"], rw.V["amount"], cut(rw.V["description"], 80))})
		}
	}
	return nil
}
