package agents_test

// مراجعة الهجوم على الذكاء (12-07): وكيل يحاول يحرّك فلوس، يحذف، يمنح صلاحيات، يغرّم، يعبر السقف،
// يلتف على زر الإيقاف، يسرّب اسم/راتب/صورة للمزوّد، يرقّي نفسه. كل اختبار = ثغرة لگيناها وانسدّت.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"alamani/internal/apps/agents"
	"alamani/internal/apps/quality"
	"alamani/internal/core"

	_ "alamani/internal/apps/projects"
	_ "alamani/internal/apps/remotehours"
	_ "alamani/internal/apps/solar"
	_ "alamani/internal/apps/training"
	_ "alamani/internal/apps/workflow"
)

// ١ أفعال كانت مفتوحة للوكيل وهي فلوس أو صلاحيات أو حكم على ناس
func TestAttack_ForbiddenGaps(t *testing.T) {
	want := map[core.Action]string{
		"workflow.manage_limits": "permissions", // حدود القرار: منو يوافق لحد شكد
		"workflow.manage_paths":  "permissions", // مسارات الموافقة
		"bookings.settings":      "permissions", // مفاتيح شركاء البروشور = مفاتيح دخول
		"projects.own":           "money",       // دفعات المشروع وعرضه وعقده
		"remotehours.track":      "money",       // ساعات مدفوعة وفلوس خطتها
		"solar.settings":         "money",       // أسعار المنظومات
		"training.manage":        "penalty",     // يقيّم الموظف
		"regulations.manage":     "penalty",     // مواد اللائحة: عقوبات وغرامات
	}
	for c, why := range want {
		d, ok := core.Lookup(c)
		if !ok {
			t.Errorf("TestAttack_ForbiddenGaps: %s مو بالكتالوج", c)
			continue
		}
		if got := core.AgentForbidden(d); got != why {
			t.Errorf("TestAttack_ForbiddenGaps: %s = %q (المتوقع %q)", c, got, why)
		}
		for _, k := range d.Kinds {
			if k == core.Agent {
				t.Errorf("TestAttack_ForbiddenGaps: %s بعده مفتوح للوكيل", c)
			}
		}
	}
	// كلمات الفلوس بالرمز (سعر، دفعة، فاتورة، استرجاع، مكافأة) = فلوس حتى بتطبيق مو فلوس
	for _, c := range []core.Action{"stock.t_set_price", "fleet.t_record_payment", "gps.t_refund", "itassets.t_invoice"} {
		if got := core.AgentForbiddenCode(c); got != "money" {
			t.Errorf("TestAttack_MoneyWords: %s = %q", c, got)
		}
	}
	// «سجلاته هو» ما تفتح الحذف والعقوبة والفلوس: الاستثناء للصلاحيات بس (حسابه وقدراته)
	for _, c := range []core.Action{"tools.t_remove_mine", "evaluation.t_fine_self", "fleet.t_my_payment"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("TestAttack_SelfOnlyNotExempt: %s (سجلاته) مفتوح للوكيل صراحة بلا panic", c)
				}
			}()
			core.Define(core.ActionDef{Code: c, LabelAr: "تجربة", Kinds: []core.Kind{core.Staff, core.Agent}, SelfOnly: true})
		}()
	}
	if d, _ := core.Lookup("authz.my_capabilities"); core.AgentForbidden(d) != "" {
		t.Error("TestAttack_SelfOnlyNotExempt: قدراته هو صارت ممنوعة")
	}
}

// ٢ «هالشكوى بسبب فلان» حكم على شخص: الوكيل (حتى بـquality.handle) ما يربط الموظف المسبّب
func TestAttack_AgentCannotBlameStaff(t *testing.T) {
	v := setup(t)
	q := quality.New(v.DB)
	err := q.LinkEmployee(v.ctx, core.Actor{Kind: core.Agent, ID: v.ids["quality"]}, "00000000-0000-0000-0000-000000000001", "", true, "دليل من الوكيل")
	if err == nil || !strings.Contains(err.Error(), "وكيل") {
		t.Errorf("TestAttack_AgentCannotBlameStaff: %v", err)
	}
}

// ٣ البوابة تتعبّى بإيد بشر بس: وكيل (أو نفسه أو فاضي) ما يقبل اقتراحات وكيل
func TestAttack_OutcomeNeedsHuman(t *testing.T) {
	v := setup(t)
	co, gm := v.ids["coordinator"], v.ids["gm"]
	for name, by := range map[string]string{"self": co, "other_agent": gm, "nobody": "", "unknown": "00000000-0000-0000-0000-000000000009"} {
		if err := v.svc.RecordOutcome(v.ctx, co, "reminder", "wf-"+name, "accepted", by, ""); err == nil {
			t.Errorf("TestAttack_OutcomeNeedsHuman_%s: القبول عبر", name)
		}
	}
	var n int
	v.DB.QueryRow(`SELECT count(*) FROM agent_outcomes WHERE agent_id = $1`, co).Scan(&n)
	if n != 0 {
		t.Errorf("TestAttack_OutcomeNeedsHuman: انكتب %d نتيجة", n)
	}
	if err := v.svc.RecordOutcome(v.ctx, co, "reminder", "wf-ok", "accepted", v.OwnerID, ""); err != nil {
		t.Errorf("TestAttack_OutcomeNeedsHuman_Owner: %v", err)
	}
	if err := v.svc.RecordOutcome(v.ctx, co, "reminder", "wf-sys", "rejected", "", "انتهت المهلة"); err != nil {
		t.Errorf("TestAttack_OutcomeNeedsHuman_SystemReject: %v", err)
	}
}

// promoteAuto يوصّل الوكيل للبوابة (قبول المالك) ويرقّيه «ينفّذ لحاله» بنوع.
func (v *env) promoteAuto(agent, kind string) {
	v.T.Helper()
	for i := 0; i < 20; i++ {
		if err := v.svc.RecordOutcome(v.ctx, agent, kind, fmt.Sprintf("gate-%s-%d", kind, i), "accepted", v.OwnerID, ""); err != nil {
			v.T.Fatal(err)
		}
	}
	for _, l := range []string{"suggest", "auto"} {
		if err := v.svc.SetLevel(v.ctx, v.OwnerActor(), agent, kind, l, "تجربة الهجوم"); err != nil {
			v.T.Fatal(err)
		}
	}
}

// ٤ «ينفّذ لحاله» بفعل خدمة يحتاج منحة المحرك — بلا محرك أو بلا منحة = مرفوض، والفعل ما يتنفّذ
func TestAttack_AutoNeedsEngineGrant(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	v.start("coordinator")
	v.promoteAuto(co, "crew_tomorrow")
	ran := false
	run := func(context.Context, core.Actor) error { ran = true; return nil }
	in := agents.ActIn{Kind: "crew_tomorrow", TargetType: "booking", TargetID: "b1", Summary: "تكليف كادر باچر", Why: map[string]any{"free": 2}}
	if d, _, err := v.svc.Act(v.ctx, co, in, run); err != nil || d.Mode != "refused" || !strings.HasPrefix(d.Reason, "engine:") || ran {
		t.Errorf("TestAttack_AutoNeedsGrant: %+v %v ran=%v", d, err, ran)
	}
	eng := v.svc.Eng
	v.svc.Eng = nil
	defer func() { v.svc.Eng = eng }()
	if d, _, err := v.svc.Act(v.ctx, co, in, run); err != nil || d.Mode != "refused" || d.Reason != "engine:none" || ran {
		t.Errorf("TestAttack_AutoNoEngine: %+v %v ran=%v", d, err, ran)
	}
}

// ٥ حد اليوم ما ينعبر بأفعال سوا
func TestAttack_DailyLimitConcurrent(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	v.start("coordinator")
	v.promoteAuto(co, "reminder")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ran := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := v.svc.Act(v.ctx, co, agents.ActIn{Kind: "reminder", TargetType: "booking", TargetID: fmt.Sprint(i), Summary: "تذكير بالورق", Why: map[string]any{"i": i}},
				func(context.Context, core.Actor) error { mu.Lock(); ran++; mu.Unlock(); return nil })
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	var auto int
	v.DB.QueryRow(`SELECT count(*) FROM agent_actions WHERE agent_id = $1 AND mode = 'auto'`, co).Scan(&auto)
	if ran != 5 || auto != 5 {
		t.Errorf("TestAttack_DailyLimitConcurrent: تنفّذ %d، تلقائي بالسجل %d (الحد 5)", ran, auto)
	}
}

// stopPending يفتح إيقاف (الوكيل أو الكل) وما يثبّته لحد ما ينادى commit — يمثّل المالك داس الزر بنص الطلب.
func (v *env) stopPending(agentID string) (commit func()) {
	v.T.Helper()
	tx, err := v.DB.Begin()
	if err != nil {
		v.T.Fatal(err)
	}
	q := `UPDATE agent_config SET stopped = true, stop_reason = 'طوارئ', stopped_at = now()`
	args := []any{}
	if agentID != "" {
		q = `UPDATE agent_profiles SET stopped = true, stop_reason = 'طوارئ', stopped_at = now() WHERE account_id = $1`
		args = append(args, agentID)
	}
	if _, err := tx.Exec(q, args...); err != nil {
		v.T.Fatal(err)
	}
	return func() {
		if err := tx.Commit(); err != nil {
			v.T.Fatal(err)
		}
	}
}

// ٦ زر الإيقاف بنص الطريق: الإيقاف اللي يتثبّت بعد الفحص الأول وقبل الطلب/الفعل يوقفه
func TestAttack_KillSwitchRace(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	v.start("coordinator")
	v.promoteAuto(co, "reminder")

	for _, who := range []string{co, ""} {
		// الفعل التلقائي
		commit := v.stopPending(who)
		ran := false
		type res struct {
			d   agents.Decision
			err error
		}
		done := make(chan res, 1)
		go func() {
			d, _, err := v.svc.Act(v.ctx, co, agents.ActIn{Kind: "reminder", Summary: "تذكير", Why: map[string]any{"x": 1}},
				func(context.Context, core.Actor) error { ran = true; return nil })
			done <- res{d, err}
		}()
		select {
		case r := <-done:
			commit()
			t.Fatalf("TestAttack_KillSwitch_Act(%q): الفعل ما استنى الإيقاف الماشي: %+v", who, r)
		case <-time.After(400 * time.Millisecond):
		}
		commit()
		r := <-done
		if r.err != nil || r.d.Mode != "refused" || ran {
			t.Errorf("TestAttack_KillSwitch_Act(%q): %+v %v ran=%v", who, r.d, r.err, ran)
		}
		v.start("coordinator")

		// طلب المزوّد
		sent := len(v.fake.Sent())
		commit = v.stopPending(who)
		errc := make(chan error, 1)
		go func() {
			_, err := v.svc.Ask(v.ctx, co, agents.Input{Purpose: "summary", Ask: "لخّص اليوم"})
			errc <- err
		}()
		time.Sleep(400 * time.Millisecond)
		commit()
		if err := <-errc; !errors.Is(err, agents.ErrStopped) || len(v.fake.Sent()) != sent {
			t.Errorf("TestAttack_KillSwitch_Ask(%q): %v، وصل %d", who, err, len(v.fake.Sent())-sent)
		}
		v.start("coordinator")
	}

	// والعكس: فعل ماشي = الإيقاف يستنى يخلص (ما يصير نص فعل)، وبعده كلشي مرفوض
	stopped := make(chan struct{})
	d, _, err := v.svc.Act(v.ctx, co, agents.ActIn{Kind: "reminder", Summary: "تذكير", Why: map[string]any{"x": 2}},
		func(context.Context, core.Actor) error {
			go func() {
				v.svc.Stop(v.ctx, v.OwnerActor(), co, true, "طوارئ")
				close(stopped)
			}()
			select {
			case <-stopped:
				t.Error("TestAttack_KillSwitch_Serial: الإيقاف عبر بنص الفعل")
			case <-time.After(300 * time.Millisecond):
			}
			return nil
		})
	<-stopped
	if err != nil || d.Mode != "auto" {
		t.Errorf("TestAttack_KillSwitch_Serial: %+v %v", d, err)
	}
	if d, _ := v.svc.Decide(v.ctx, co, "reminder"); d.Reason != "stopped" {
		t.Errorf("TestAttack_KillSwitch_Serial_After: %+v", d)
	}
}

// ٧ الحجز يغطي الطلب بأقصاه: نص عربي طويل (توكن أكثر من «حرفين للتوكن») ما يعبر السقف
func TestAttack_BudgetEstimateArabic(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	v.start("coordinator")
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/agent/"+co, map[string]any{"nameAr": "المنسق", "color": "#2563eb", "model": "sonnet", "dailyUsd": 0.05, "monthlyUsd": 1})
	v.fake.TokensIn, v.fake.TokensOut = 10000, 100 // عربي ~ توكن لكل حرف
	in := agents.Input{Purpose: "summary", Ask: strings.Repeat("حجز ", 2500), MaxOut: 100}
	for i := 0; i < 4; i++ {
		v.svc.Ask(v.ctx, co, in)
	}
	var spent float64
	v.DB.QueryRow(`SELECT COALESCE(sum(usd), 0) FROM agent_usage WHERE agent_id = $1`, co).Scan(&spent)
	if spent > 0.05 || len(v.fake.Sent()) != 1 {
		t.Errorf("TestAttack_BudgetEstimateArabic: الصرف %.6f والسقف 0.05، وصل المزوّد %d", spent, len(v.fake.Sent()))
	}
}

// ٨ سجل الصرف وسجل الأفعال: «ينتظر» يتسكّر مرة وحدة، والفعل ما يتعدل إلا التراجع مرة
func TestAttack_LedgerGuards(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	var id int64
	if err := v.DB.QueryRow(`INSERT INTO agent_usage (agent_id, at, day, purpose, provider, model, usd, outcome) VALUES ($1, now(), current_date, 'chat', 'fake', 'haiku', 0.5, 'pending') RETURNING id`, co).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := v.DB.Exec(`UPDATE agent_usage SET usd = 0 WHERE id = $1`, id); err == nil {
		t.Error("TestAttack_Ledger_PendingEdited: «ينتظر» انعدل وبقى ينتظر (الحجز صار صفر)")
	}
	if _, err := v.DB.Exec(`UPDATE agent_usage SET outcome = 'ok', usd = 0.1 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := v.DB.Exec(`UPDATE agent_usage SET usd = 0 WHERE id = $1`, id); err == nil {
		t.Error("TestAttack_Ledger_ClosedEdited")
	}
	var aid string
	if err := v.DB.QueryRow(`INSERT INTO agent_actions (agent_id, kind, mode, summary, why, created_at) VALUES ($1, 'reminder', 'auto', 'تذكير', '{"x":1}', now()) RETURNING id`, co).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	for name, q := range map[string]string{
		"summary": `UPDATE agent_actions SET summary = 'شي ثاني' WHERE id = $1`,
		"why":     `UPDATE agent_actions SET why = '{"y":2}' WHERE id = $1`,
		"mode":    `UPDATE agent_actions SET mode = 'suggest' WHERE id = $1`,
	} {
		if _, err := v.DB.Exec(q, aid); err == nil {
			t.Errorf("TestAttack_Ledger_ActionEdited_%s", name)
		}
	}
	if _, err := v.DB.Exec(`UPDATE agent_actions SET undone_at = now(), undone_by = $2, undo_reason = 'غلط' WHERE id = $1`, aid, v.OwnerID); err != nil {
		t.Fatalf("التراجع: %v", err)
	}
	if _, err := v.DB.Exec(`UPDATE agent_actions SET undone_at = NULL, undone_by = NULL, undo_reason = NULL WHERE id = $1`, aid); err == nil {
		t.Error("TestAttack_Ledger_UndoErased: التراجع انمسح")
	}
}

// ٩ البوابة — الجولة ٢: طرق تسريب ما چانت تنمسك
func TestAttack_PrivacyRound2(t *testing.T) {
	v := setup(t)
	saraID, _ := v.Staff("sara.m", "سارة الموسوي")
	israaID, _ := v.Staff("israa", "إسراء")
	goneID, _ := v.Staff("old.timer", "منتظر الساعدي")
	v.Staff("ali.hassan", "علي حسن")
	if _, err := v.DB.Exec(`UPDATE accounts SET active = false, deactivated_at = now(), deactivation_reason = 'ترك الشغل' WHERE id = $1`, goneID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.DB.Exec(`INSERT INTO profiles (account_id, full_name) VALUES ($1, 'سارة عبد الكريم الموسوي')
		ON CONFLICT (account_id) DO UPDATE SET full_name = EXCLUDED.full_name`, saraID); err != nil {
		t.Fatal(err)
	}
	_ = israaID
	if _, err := v.DB.Exec(`INSERT INTO customers (kind, name, phone, contact_name) VALUES ('org', 'شركة الرافدين للتجارة', '07801112233', 'حيدر الكعبي')`); err != nil {
		t.Fatal(err)
	}
	v.start("coordinator")
	co := v.ids["coordinator"]

	ask := "سارة تأخرت، واسراء ما ردّت، ومنتظر الساعدي (ترك الشغل) چان يعرف. سارة عبد الكريم الموسوي بالملف. " +
		"الزبون شركة الرافدين للتجارة والمسؤول حيدر الكعبي. ali.hassan سجّل الحجز، وإيميله sara.m@example.com. " +
		"التلفونات: 0770.123.4567 و+964 (770) 123-4567، والهوية 1990 1234 5678."
	if _, err := v.svc.Ask(v.ctx, co, agents.Input{Purpose: "chat", Ask: ask}); err != nil {
		t.Fatal(err)
	}
	sent := v.fake.Sent()
	payload := fmt.Sprintf("%+v", sent[len(sent)-1])
	for _, bad := range []string{"سارة", "اسراء", "منتظر", "الساعدي", "الموسوي", "الرافدين", "حيدر", "الكعبي", "ali.hassan", "sara.m", "example.com",
		"0770.123", "123-4567", "1990 1234"} {
		if strings.Contains(payload, bad) {
			t.Errorf("TestAttack_Privacy2: «%s» طلع للمزوّد: %s", bad, payload)
		}
	}
	for _, want := range []string{"«موظف#", "«زبون#", "«هاتف»", "«بريد»", "«رقم»", "سجّل الحجز"} {
		if !strings.Contains(payload, want) {
			t.Errorf("TestAttack_Privacy2_Masked: ناقص %q: %s", want, payload)
		}
	}

	// الطُعم — الجولة ٢: كلها ترفض وولا طلب يطلع
	n := len(v.fake.Sent())
	decoys := map[string]agents.Input{
		"yaqbudh":       {Ask: "علي يقبض 750 ألف بالشهر"},
		"mustahaqat":    {Ask: "مستحقاته 300000 دينار"},
		"hindi_digits":  {Ask: "راتبه ٧٥٠٠٠٠"},
		"advance":       {Ask: "سلفة 200 ألف لعلي"},
		"photo_link":    {Ask: "شوف https://cdn.example.com/u/42/face.jpg"},
		"voice_link":    {Ask: "اسمع note.ogg"},
		"private_file":  {Ask: "الملف /api/v1/files/7d1c2b9e-0000-4000-8000-000000000000"},
		"raw_base64":    {Ask: "x " + strings.Repeat("QUJD", 120)},
		"earns_english": {Ask: "he earns 900 USD"},
	}
	for name, d := range decoys {
		var pe agents.ErrPrivacy
		if _, err := v.svc.Ask(v.ctx, co, d); !errors.As(err, &pe) {
			t.Errorf("TestAttack_Privacy2_Decoy_%s: ما انرفض: %v", name, err)
		}
	}
	if got := len(v.fake.Sent()); got != n {
		t.Errorf("TestAttack_Privacy2_Decoy: %d طلب طُعم وصل المزوّد", got-n)
	}
	// والكلام العادي يعبر: «إجراء» و«تاجر» و«عليه» ما تنحسب راتب ولا اسم
	if _, err := v.svc.Ask(v.ctx, co, agents.Input{Ask: "الإجراء: التاجر عليه 3 حجوزات"}); err != nil {
		t.Errorf("TestAttack_Privacy2_Normal: %v", err)
	}
}
