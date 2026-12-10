package agents_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/agents/llm"
	"alamani/internal/apptest"
)

// كمال (السكرتير): صاحب الفعل بس، كل واحد محادثاته، لقطة اليوم بلا زبائن، والرد بالقواعد إذا الذكاء مو متوفر.
func TestKamalChat(t *testing.T) {
	v := setup(t)
	mgr, mgrTok := v.Staff("mgr", "مدير الشركة")
	_, staffTok := v.Staff("emp", "موظف عادي")
	leader, _ := v.Staff("lead", "حسين الليدر")
	role := v.Must(v.Owner, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "kamal_r", "nameAr": "كمال", "actions": []string{"agents.kamal_chat"}})["id"].(string)
	v.Must(v.Owner, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": mgr, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})

	// حجز اليوم ويا زبون (اسمه ما يطلع للمزوّد) وليدر (اسمه يعبر لكمال بقرار المالك)
	var cust, kind, bk string
	tx, _ := v.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'كريم عباس الجبوري (تجربة)', '07701234567') RETURNING id`).Scan(&cust)
	if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes)
		VALUES ($1, $2, 'confirmed', (now() AT TIME ZONE 'Asia/Baghdad')::date, 'morning', 600, 60) RETURNING code`, cust, kind).Scan(&bk); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) SELECT id, $2, 'leader', $3 FROM bookings WHERE code = $1`, bk, leader, v.OwnerID)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	v.Expect(staffTok, 404, "GET", "/api/v1/kamal/today", nil, "TestRule_Kamal_GrantOnly")
	today := v.Must(v.Owner, 200, "GET", "/api/v1/kamal/today", nil)
	if s := strings.Join(toStrings(today["lines"]), "\n"); !strings.Contains(s, bk) || !strings.Contains(s, "حسين الليدر") || strings.Contains(s, "كريم") || strings.Contains(s, "0770") {
		t.Errorf("TestRule_Kamal_SnapshotNoCustomers: %s", s)
	}
	// المدير بلا bookings.view: اللقطة بلا حجوزات
	if s := strings.Join(toStrings(v.Must(mgrTok, 200, "GET", "/api/v1/kamal/today", nil)["lines"]), "\n"); strings.Contains(s, bk) {
		t.Errorf("TestRule_Kamal_SnapshotScoped: %s", s)
	}

	// كمال موقوف (الافتراضي) = رد بالقواعد وماكو طلب يطلع
	r := v.Must(v.Owner, 200, "POST", "/api/v1/kamal/message", map[string]any{"text": "شكو اليوم؟"})
	if r["source"] != "rules" || len(v.fake.Sent()) != 0 || !strings.Contains(r["reply"].(string), bk) {
		t.Fatalf("TestRule_Kamal_RulesFallback: %v (طلبات %d)", r, len(v.fake.Sent()))
	}
	conv := r["conversationId"].(string)

	// شغّلناه، وقرار المالك: الموظفين بس
	v.start("kamal")
	k := v.ids["kamal"]
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/agent/"+k, map[string]any{"nameAr": "كمال", "color": "#db2777", "model": "haiku", "dailyUsd": 0.5, "monthlyUsd": 15, "seesNames": true})
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/config", map[string]any{"dailyUsd": 3, "monthlyUsd": 90, "kamalNames": "staff", "gateDecided": 20, "gatePct": 80, "autoPerDay": 5, "demoteAfter": 3})
	v.fake.Reply = func(llm.Request) string { return "عندك حجز واحد اليوم ويا حسين الليدر" }
	r = v.Must(v.Owner, 200, "POST", "/api/v1/kamal/message", map[string]any{"text": "منو الليدر اليوم؟", "conversationId": conv})
	if r["source"] != "ai" || !strings.Contains(r["reply"].(string), "حسين") {
		t.Fatalf("kamal ai: %v", r)
	}
	sent := v.fake.Sent()
	p := sent[len(sent)-1].System + sent[len(sent)-1].Messages[0].Text
	if !strings.Contains(p, "حسين الليدر") || strings.Contains(p, "كريم") || strings.Contains(p, "07701234567") || !strings.Contains(p, "شكو اليوم") {
		t.Errorf("TestRule_Kamal_StaffNamesOnly (ويا سياق المحادثة): %s", p)
	}

	// المحادثة لصاحبها بس، وما تنحذف (تتسكّر بسبب)
	v.Expect(mgrTok, 404, "GET", "/api/v1/kamal/conversations/"+conv+"/messages", nil, "TestRule_Kamal_OwnConversations")
	if l := v.Must(v.Owner, 200, "GET", "/api/v1/kamal/conversations/"+conv+"/messages", nil)["list"].([]any); len(l) != 4 {
		t.Errorf("history: %d", len(l))
	}
	if _, err := v.DB.Exec(`DELETE FROM kamal_messages`); err == nil {
		t.Error("TestRule_Kamal_NoDelete")
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/kamal/conversations/"+conv+"/close", map[string]any{"reason": ""}, "TestRule_Kamal_CloseNeedsReason")
	v.Must(v.Owner, 200, "POST", "/api/v1/kamal/conversations/"+conv+"/close", map[string]any{"reason": "خلصت"})
	if l := v.Must(v.Owner, 200, "GET", "/api/v1/kamal/conversations", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("closed still listed: %v", l)
	}
}

func toStrings(v any) []string {
	out := []string{}
	if l, ok := v.([]any); ok {
		for _, x := range l {
			out = append(out, x.(string))
		}
	}
	return out
}
