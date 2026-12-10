package agents_test

import (
	"strings"
	"testing"
	"time"

	"alamani/internal/platform/clock"
)

// ماتركس: مطفي = ولا شي · بالدرجة = تذكير مرة باليوم لأصحاب الفعل · اقتراح الليدر الأقل حمل · النتيجة من التكليف الفعلي.
func TestMatrixSweep(t *testing.T) {
	v := setup(t)
	day := clock.Day(time.Now())
	at := time.Date(day.Year(), day.Month(), day.Day(), 16, 0, 0, 0, clock.Baghdad)
	v.svc.Now = func() time.Time { return at }
	tomorrow := clock.Format(day.AddDate(0, 0, 1))

	coord, _ := v.Staff("coord", "منسق الحجوزات")
	acct, _ := v.Staff("acct", "محاسب التدقيق")
	l1, _ := v.Staff("lead1", "علي الليدر الاول")
	l2, _ := v.Staff("lead2", "حسن الليدر الثاني")
	grant := func(who, code, act string) {
		role := v.Must(v.Owner, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": []string{act}})["id"].(string)
		v.Must(v.Owner, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": who, "roleId": role, "scope": "global", "startDate": clock.Format(day.AddDate(0, 0, -1)), "reason": "اختبار"})
	}
	grant(coord, "coord_r", "bookings.coordinate")
	grant(acct, "audit_r", "finance.audit")

	var kind, cust, open, busy, old string
	tx, _ := v.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'كريم عباس الجبوري (تجربة)', '07701234567') RETURNING id`).Scan(&cust)
	ins := func(status, appt string) string {
		var id string
		var done any
		if status == "done" {
			done = at.Add(-72 * time.Hour)
		}
		if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at)
			VALUES ($1, $2, $3, $4::date, 'morning', 600, 60, $5) RETURNING id`, cust, kind, status, appt, done).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	open = ins("confirmed", tomorrow)                      // باچر بلا ليدر
	busy = ins("confirmed", tomorrow)                      // باچر ويا الليدر الثاني (حمله 1)
	old = ins("done", clock.Format(day.AddDate(0, 0, -5))) // منجز من 5 أيام بلا تدقيق — قاده الاول
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3), ($4, $5, 'leader', $3)`, busy, l2, v.OwnerID, old, l1)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	actions := func() int {
		var n int
		v.DB.QueryRow(`SELECT count(*) FROM agent_actions`).Scan(&n)
		return n
	}
	notes := func(who string) []string {
		rows, _ := v.DB.Query(`SELECT title FROM notifications WHERE account_id = $1 AND category = 'agents' ORDER BY created_at`, who)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}

	// ١ الافتراضي: موقوفين ومطفي = ولا شي (ولا سطر بالسجل)
	if r, err := v.svc.MatrixSweep(v.ctx); err != nil || r.Reminders+r.Suggestions != 0 || actions() != 0 {
		t.Fatalf("TestRule_Matrix_OffByDefault: %+v %v (أفعال %d)", r, err, actions())
	}

	// ٢ المالك شغّلهم: التذكير «ينفّذ لحاله» (إشعار بس)، والكادر «يقترح»
	v.start("coordinator", "auditor", "gm")
	tx, _ = v.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	for _, c := range []string{"coordinator", "auditor", "gm"} {
		if _, err := tx.Exec(`INSERT INTO agent_levels (agent_id, kind, level, changed_by, changed_at, reason) VALUES ($1, 'reminder', 'auto', $2, now(), 'اختبار الماتركس')`, v.ids[c], v.OwnerID); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/agent/"+v.ids["coordinator"]+"/levels/crew_tomorrow", map[string]any{"level": "suggest", "reason": "تجربة الاقتراح"})

	r, err := v.svc.MatrixSweep(v.ctx)
	if err != nil || r.Reminders != 3 || r.Suggestions != 1 {
		t.Fatalf("matrix: %+v %v", r, err)
	}
	if n := notes(coord); len(n) != 1 || !strings.Contains(n[0], "بلا ليدر") || !strings.Contains(n[0], "علي الليدر الاول") {
		t.Errorf("TestRule_Matrix_NoLeaderToCoordinators + LeastLoaded: %v", n)
	}
	if n := notes(acct); len(n) != 1 || !strings.Contains(n[0], "تدقيق") {
		t.Errorf("TestRule_Matrix_AuditToAuditors: %v", n)
	}
	if n := notes(v.OwnerID); len(n) != 1 || !strings.Contains(n[0], "الصبح") {
		t.Errorf("TestRule_Matrix_MorningToOwner: %v", n)
	}
	if n := notes(l2); len(n) != 0 {
		t.Errorf("TestRule_Matrix_OnlyHolders: %v", n)
	}
	for _, who := range []string{coord, acct, v.OwnerID} {
		for _, s := range notes(who) {
			if strings.Contains(s, "كريم") || strings.Contains(s, "0770") {
				t.Errorf("TestRule_Matrix_NoCustomers: %s", s)
			}
		}
	}
	var why string
	v.DB.QueryRow(`SELECT why::text FROM agent_actions WHERE kind = 'crew_tomorrow' AND mode = 'suggest' AND target_id = $1`, open).Scan(&why)
	if !strings.Contains(why, l1) {
		t.Errorf("TestRule_Matrix_SuggestWhy: %s", why)
	}

	// ٣ نفس اليوم مرة ثانية = ولا شي (مرة وحدة باليوم)
	before := actions()
	if r, err := v.svc.MatrixSweep(v.ctx); err != nil || r.Reminders+r.Suggestions != 0 || actions() != before {
		t.Errorf("TestRule_Matrix_OncePerDay: %+v %v", r, err)
	}

	// ٤ المنسق كلّف نفس المقترح = قبول بإيده (للبوابة)
	if _, err := v.DB.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, open, l1, coord); err != nil {
		t.Fatal(err)
	}
	if r, err := v.svc.MatrixSweep(v.ctx); err != nil || r.Outcomes != 1 {
		t.Fatalf("outcome: %+v %v", r, err)
	}
	var out, by string
	v.DB.QueryRow(`SELECT outcome, decided_by FROM agent_outcomes WHERE kind = 'crew_tomorrow'`).Scan(&out, &by)
	if out != "accepted" || by != coord {
		t.Errorf("TestRule_Matrix_OutcomeFromAssignment: %s %s", out, by)
	}
	if r, _ := v.svc.MatrixSweep(v.ctx); r.Outcomes != 0 {
		t.Errorf("TestRule_Matrix_OutcomeOnce: %+v", r)
	}
}
