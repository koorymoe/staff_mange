package agents_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/agents"
	"alamani/internal/apps/agents/llm"
	"alamani/internal/apptest"
	"alamani/internal/core"

	// الكتالوج كامل حتى فحص «الممنوع على الوكيل» يمر على أفعال الفلوس والصلاحيات والتقييم الحقيقية
	_ "alamani/internal/apps/bookings"
	_ "alamani/internal/apps/evaluation"
	_ "alamani/internal/apps/finance"
	_ "alamani/internal/apps/payroll"
	_ "alamani/internal/apps/purchasing"
	_ "alamani/internal/apps/quality"
	_ "alamani/internal/apps/regulations"
)

type env struct {
	*apptest.Env
	svc  *agents.Service
	fake *llm.Fake
	ctx  context.Context
	ids  map[string]string
}

func setup(t *testing.T) *env {
	t.Helper()
	fake := &llm.Fake{}
	var svc *agents.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = agents.New(e.DB, e.Eng)
		svc.Provider = fake
		agents.Mount(rt, svc)
	})
	v := &env{Env: e, svc: svc, fake: fake, ctx: context.Background(), ids: map[string]string{}}
	made := int(e.Must(e.Owner, 200, "POST", "/api/v1/agents/team", nil)["made"].(float64))
	if made != len(agents.Team) {
		t.Fatalf("جهّز الفريق: %d من %d", made, len(agents.Team))
	}
	if again := e.Must(e.Owner, 200, "POST", "/api/v1/agents/team", nil)["made"].(float64); again != 0 {
		t.Errorf("جهّز الفريق مرتين فتح %v وكيل زايد", again)
	}
	for _, m := range agents.Team {
		id, err := svc.AgentID(v.ctx, m.Code)
		if err != nil {
			t.Fatal(err)
		}
		v.ids[m.Code] = id
	}
	return v
}

// start يشغّل الكل والوكلاء المطلوبين (الافتراضي كلهم موقوفين).
func (v *env) start(codes ...string) {
	v.T.Helper()
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/stop-all", map[string]any{"stop": false})
	for _, c := range codes {
		v.Must(v.Owner, 200, "POST", "/api/v1/agents/agent/"+v.ids[c]+"/stop", map[string]any{"stop": false})
	}
}

// ── الأفعال الممنوعة على الوكيل: الفلوس، الصلاحيات، العقوبات، الحذف — بالكود والمحرك والسلّم ──
func TestForbiddenActionsRefusedForAgents(t *testing.T) {
	v := setup(t)
	agentActor := core.Actor{Kind: core.Agent, ID: v.ids["gm"]}

	// ١ الكتالوج كله: ولا فعل ممنوع مفتوح للوكيل
	seen := map[string]int{}
	for _, d := range core.Catalog() {
		why := core.AgentForbidden(d)
		if why == "" {
			continue
		}
		seen[why]++
		for _, k := range d.Kinds {
			if k == core.Agent {
				t.Errorf("TestRule_Forbidden_Catalog: %s (%s) مفتوح للوكيل", d.Code, why)
			}
		}
	}
	for _, why := range []string{"money", "permissions", "penalty"} {
		if seen[why] == 0 {
			t.Errorf("TestRule_Forbidden_Catalog: ولا فعل «%s» بالكتالوج — الفحص ما يمر على شي", why)
		}
	}
	for _, c := range []core.Action{"authz.manage", "accounts.create_staff", "accounts.reset_password", "org.assign_position", "evaluation.confirm", "finance.approve", "payroll.manage", "agents.promote", "legacy.import"} {
		if d, ok := core.Lookup(c); ok && core.AgentForbidden(d) == "" {
			t.Errorf("TestRule_Forbidden_Catalog: %s مو ممنوع على الوكيل", c)
		}
	}
	// سجلاته هو مسموحة (حسابه وصلاحياته)، والفلوس حتى على نفسه ممنوعة
	if d, _ := core.Lookup("authz.my_capabilities"); core.AgentForbidden(d) != "" {
		t.Error("TestRule_Forbidden_SelfOK: صلاحياته هو صارت ممنوعة")
	}
	// ٢ التعريف: فعل غرامة أو حذف بالوكيل صراحة = panic، وبالأنواع الافتراضية الوكيل ينشال
	for _, c := range []core.Action{"regulations.t_impose_fine", "stock.t_delete_item", "authz.t_grant"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("TestRule_Forbidden_Define: %s بالوكيل صراحة ما سوّى panic", c)
				}
			}()
			core.Define(core.ActionDef{Code: c, LabelAr: "تجربة", Kinds: []core.Kind{core.Staff, core.Agent}, Unscoped: "تجربة"})
		}()
	}
	fine := core.Define(core.ActionDef{Code: "regulations.t_add_penalty", LabelAr: "تجربة عقوبة", Unscoped: "تجربة"})
	if d, _ := core.Lookup(fine); len(d.Kinds) != 1 || d.Kinds[0] != core.Staff {
		t.Errorf("TestRule_Forbidden_Define: العقوبة بالأنواع الافتراضية: %v", d.Kinds)
	}
	// ٣ المحرك: الوكيل على فعل ممنوع = رفض حتى لو انكتبت إله منحة بالغلط
	for _, c := range []core.Action{"org.assign_position", "finance.approve", "evaluation.confirm", "accounts.create_staff", fine} {
		if d := v.Eng.Authorize(v.ctx, agentActor, c, nil); d.Allow {
			t.Errorf("TestRule_Forbidden_Engine: المحرك سمح للوكيل بـ%s", c)
		}
		if sc, _ := v.Eng.Scope(v.ctx, agentActor, c); sc.All || len(sc.Units) > 0 {
			t.Errorf("TestRule_Forbidden_Engine: الوكيل إله نطاق على %s", c)
		}
	}
	// ٤ السلّم: النوع الممنوع ما يعبر «مطفي»، والقرار «مرفوض» ويا السبب، والفعل ما يتنفّذ
	for _, k := range []string{"assign_position", "invoice_audit", "rate_staff", "grant_permission"} {
		v.Expect(v.Owner, 400, "POST", "/api/v1/agents/agent/"+v.ids["gm"]+"/levels/"+k, map[string]any{"level": "suggest", "reason": "تجربة"}, "TestRule_Forbidden_Ladder_"+k)
	}
	v.start("auditor")
	ran := false
	d, id, err := v.svc.Act(v.ctx, v.ids["auditor"], agents.ActIn{Kind: "invoice_audit", TargetType: "booking", TargetID: "b1", Summary: "تدقيق فاتورة", Why: map[string]any{"invoice": "123"}},
		func(context.Context, core.Actor) error { ran = true; return nil })
	if err != nil || d.Mode != "refused" || d.Reason != "forbidden:money" || ran || id == "" {
		t.Errorf("TestRule_Forbidden_Act: %+v %v ran=%v", d, err, ran)
	}
	ov := v.Must(v.Owner, 200, "GET", "/api/v1/agents/overview", nil)
	forb := map[string]string{}
	for _, k := range ov["kinds"].([]any) {
		m := k.(map[string]any)
		forb[m["code"].(string)] = m["forbidden"].(string)
	}
	if forb["invoice_audit"] != "money" || forb["assign_position"] != "permissions" || forb["rate_staff"] != "penalty" || forb["reminder"] != "" {
		t.Errorf("TestRule_Forbidden_Kinds: %v", forb)
	}
	// «ليش؟» إجباري
	if _, _, err := v.svc.Act(v.ctx, v.ids["auditor"], agents.ActIn{Kind: "reminder", Summary: "تذكير"}, nil); err == nil {
		t.Error("TestRule_WhyRequired: فعل بلا دليل عبر")
	}
}

// ── السقف يوقف الطلب قبل ما يطلع، والإيقاف يوقف كلشي ──
func TestBudgetCapStopsCalls(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	ask := agents.Input{Purpose: "summary", Ask: "لخّص حجوزات باچر بلا كادر", MaxOut: 800}

	// موقوف افتراضياً: ولا طلب يطلع
	if _, err := v.svc.Ask(v.ctx, co, ask); !errors.Is(err, agents.ErrStopped) || len(v.fake.Sent()) != 0 {
		t.Fatalf("TestRule_StoppedByDefault: %v، طلبات %d", err, len(v.fake.Sent()))
	}
	v.start("coordinator")
	// سقف الوكيل اليومي سنت واحد (هايكو 5.5 رخيص: ~50 طلب)
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/agent/"+co, map[string]any{"nameAr": "المنسق", "color": "#2563eb", "model": "haiku", "dailyUsd": 0.01, "monthlyUsd": 1})
	ok, refused := 0, 0
	for i := 0; i < 80; i++ {
		_, err := v.svc.Ask(v.ctx, co, ask)
		var be agents.ErrBudget
		switch {
		case err == nil:
			ok++
		case errors.As(err, &be):
			refused++
		default:
			t.Fatal(err)
		}
	}
	if ok == 0 || refused == 0 || len(v.fake.Sent()) != ok {
		t.Errorf("TestRule_Budget_Agent: نجح %d، انرفض %d، وصل المزوّد %d", ok, refused, len(v.fake.Sent()))
	}
	var spent float64
	v.DB.QueryRow(`SELECT COALESCE(sum(usd), 0) FROM agent_usage WHERE agent_id = $1`, co).Scan(&spent)
	if spent > 0.01 || spent <= 0 {
		t.Errorf("TestRule_Budget_NeverOver: الصرف %.6f والسقف 0.01", spent)
	}
	var notes int
	v.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'agents'`, v.OwnerID).Scan(&notes)
	if notes != 1 {
		t.Errorf("TestRule_Budget_NotifyOnce: تبليغات المالك %d (المتوقع 1 باليوم)", notes)
	}
	// سقف الكل يوقف الوكيل الثاني
	v.start("auditor")
	sent := len(v.fake.Sent())
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/config", map[string]any{"dailyUsd": 0.01, "monthlyUsd": 1, "kamalNames": "none", "gateDecided": 20, "gatePct": 80, "autoPerDay": 5, "demoteAfter": 3})
	var be agents.ErrBudget
	if _, err := v.svc.Ask(v.ctx, v.ids["auditor"], ask); !errors.As(err, &be) || len(v.fake.Sent()) != sent {
		t.Errorf("TestRule_Budget_Global: %v", err)
	}
	// زر الإيقاف: الوكيل والكل
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/config", map[string]any{"dailyUsd": 3, "monthlyUsd": 90, "kamalNames": "none", "gateDecided": 20, "gatePct": 80, "autoPerDay": 5, "demoteAfter": 3})
	if _, err := v.svc.Ask(v.ctx, v.ids["auditor"], ask); err != nil {
		t.Fatalf("بعد رفع السقف: %v", err)
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/agent/"+v.ids["auditor"]+"/stop", map[string]any{"stop": true}, "TestRule_Stop_NeedsReason")
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/agent/"+v.ids["auditor"]+"/stop", map[string]any{"stop": true, "reason": "يجاوب غلط"})
	sent = len(v.fake.Sent())
	if _, err := v.svc.Ask(v.ctx, v.ids["auditor"], ask); !errors.Is(err, agents.ErrStopped) || len(v.fake.Sent()) != sent {
		t.Errorf("TestRule_Stop_Agent: %v", err)
	}
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/agent/"+v.ids["auditor"]+"/stop", map[string]any{"stop": false})
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/stop-all", map[string]any{"stop": true, "reason": "طوارئ"})
	if _, err := v.svc.Ask(v.ctx, v.ids["auditor"], ask); !errors.Is(err, agents.ErrStopped) || len(v.fake.Sent()) != sent {
		t.Errorf("TestRule_Stop_All: %v", err)
	}
	if d, _ := v.svc.Decide(v.ctx, v.ids["auditor"], "reminder"); d.Mode != "refused" || d.Reason != "all_stopped" {
		t.Errorf("TestRule_Stop_All_Actions: %+v", d)
	}
	// السجل ما يتعدل ولا ينحذف
	if _, err := v.DB.Exec(`UPDATE agent_usage SET usd = 0 WHERE outcome = 'ok'`); err == nil {
		t.Error("TestRule_Ledger_AppendOnly: سجل الصرف انعدل")
	}
	if _, err := v.DB.Exec(`DELETE FROM agent_usage`); err == nil {
		t.Error("TestRule_Ledger_AppendOnly: سجل الصرف انحذف")
	}
}

// ── البوابة: الأسماء والرواتب والصور ما تطلع أبداً (الفحص على اللي وصل المزوّد الوهمي حرفياً) ──
func TestAnonymiserNeverSendsNamesSalariesPhotos(t *testing.T) {
	v := setup(t)
	v.Staff("sara", "سارة الموسوي")
	v.Staff("ali", "علي حسين")
	v.Staff("ali2", "علي") // اسم قصير: ما ينبدّل جوّا «وعليه»
	v.start("coordinator", "kamal")
	co := v.ids["coordinator"]
	v.fake.Reply = func(r llm.Request) string { return "اتصل بـ«موظف#1» الصبح" }

	in := agents.Input{Purpose: "chat", System: "انت المنسق",
		Ask:    "سارة الموسوي ما ثبتت حجز الزبون كريم الجبوري، رقمه 07701234567، وعلي حسين يعرف وعليه يتصل",
		People: []agents.Person{{Name: "كريم الجبوري", Customer: true}},
		Fields: []agents.Field{{Key: "bookings_waiting", Value: "3"}}}
	ans, err := v.svc.Ask(v.ctx, co, in)
	if err != nil {
		t.Fatal(err)
	}
	sent := v.fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("الطلبات %d", len(sent))
	}
	payload := fmt.Sprintf("%+v", sent[0])
	for _, bad := range []string{"سارة", "الموسوي", "كريم الجبوري", "علي حسين", "07701234567"} {
		if strings.Contains(payload, bad) {
			t.Errorf("TestRule_Privacy_Names: «%s» طلع للمزوّد: %s", bad, payload)
		}
	}
	for _, want := range []string{"«موظف#", "«زبون#1»", "«هاتف»", "bookings_waiting", "وعليه يتصل", "و«موظف#"} {
		if !strings.Contains(payload, want) {
			t.Errorf("TestRule_Privacy_Masked: ناقص %q: %s", want, payload)
		}
	}
	if sent[0].Agent != "coordinator" {
		t.Errorf("المزوّد ياخذ رمز الوكيل بس: %q", sent[0].Agent)
	}
	if ans.Masked < 3 || strings.Contains(ans.Text, "«موظف#1»") {
		t.Errorf("TestRule_Privacy_Restore: الرد بالسيرفر يرجع الاسم: %+v", ans)
	}

	// الطُعم: راتب بحقل، راتب بالنص، صورة مرفقة، صورة مضمنة، هوية — كلها ترفض وولا طلب يطلع
	decoys := map[string]agents.Input{
		"salary_field":  {Ask: "شنو رأيك", Fields: []agents.Field{{Key: "salary", Value: "750000"}}},
		"base_pay":      {Ask: "شنو رأيك", Fields: []agents.Field{{Key: "basePay", Value: "750000"}}},
		"salary_text":   {Ask: "راتب سارة الموسوي 750000 دينار — زين لو قليل؟"},
		"salary_en":     {Ask: "her salary is 750,000 IQD"},
		"photo":         {Ask: "شوف الصورة", Attachments: []agents.Attachment{{Kind: "image", Name: "face.jpg"}}},
		"voice":         {Ask: "اسمع", Attachments: []agents.Attachment{{Kind: "audio", Name: "note.ogg"}}},
		"inline_image":  {Ask: "data:image/png;base64,iVBORw0KGgo="},
		"photo_field":   {Ask: "x", Fields: []agents.Field{{Key: "profile_photo", Value: "files/abc.jpg"}}},
		"national_id":   {Ask: "x", Fields: []agents.Field{{Key: "national_id", Value: "199012345678"}}},
		"signature_key": {Ask: "x", Fields: []agents.Field{{Key: "signature", Value: "..."}}},
	}
	for name, d := range decoys {
		for _, code := range []string{"coordinator", "kamal"} { // كمال هم: الرواتب والصور ممنوعة عليه
			_, err := v.svc.Ask(v.ctx, v.ids[code], d)
			var pe agents.ErrPrivacy
			if !errors.As(err, &pe) {
				t.Errorf("TestRule_Privacy_Decoy_%s (%s): ما انرفض: %v", name, code, err)
			}
		}
	}
	if n := len(v.fake.Sent()); n != 1 {
		t.Errorf("TestRule_Privacy_Decoy: %d طلب وصل المزوّد (المتوقع 1 — الأول بس)", n)
	}
	// السجل يكتب السبب بس، مو المحتوى
	var leaked int
	v.DB.QueryRow(`SELECT count(*) FROM agent_usage WHERE note LIKE '%750%' OR note LIKE '%سارة%'`).Scan(&leaked)
	var refusedRows int
	v.DB.QueryRow(`SELECT count(*) FROM agent_usage WHERE outcome = 'refused_privacy'`).Scan(&refusedRows)
	if leaked != 0 || refusedRows != 2*len(decoys) {
		t.Errorf("TestRule_Privacy_Log: مسرّب %d، مرفوض %d", leaked, refusedRows)
	}
}

// ── استثناء كمال: الأسماء تعبر إله بس، وبشرطين (ملفه + قرار المالك)، وغيره ما ينطى أبداً ──
func TestKamalNamesException(t *testing.T) {
	v := setup(t)
	v.Staff("sara", "سارة الموسوي")
	v.start("kamal", "coordinator")
	k := v.ids["kamal"]
	in := agents.Input{Ask: "سارة الموسوي تتصل بالزبون كريم الجبوري", People: []agents.Person{{Name: "كريم الجبوري", Customer: true}}}
	last := func() string {
		s := v.fake.Sent()
		return fmt.Sprintf("%+v", s[len(s)-1])
	}
	cfg := func(names string) {
		v.Must(v.Owner, 200, "PUT", "/api/v1/agents/config", map[string]any{"dailyUsd": 3, "monthlyUsd": 90, "kamalNames": names, "gateDecided": 20, "gatePct": 80, "autoPerDay": 5, "demoteAfter": 3})
	}
	edit := func(id, name string, sees bool) map[string]any {
		return map[string]any{"nameAr": name, "color": "#db2777", "model": "haiku", "dailyUsd": 0.5, "monthlyUsd": 15, "seesNames": sees}
	}
	// ١ الافتراضي: حتى كمال ما يشوف
	if _, err := v.svc.Ask(v.ctx, k, in); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(last(), "سارة") {
		t.Error("TestRule_Kamal_DefaultMasked")
	}
	// ٢ قرار المالك بلا ملفه = بعده مخفي
	cfg("staff")
	v.svc.Ask(v.ctx, k, in)
	if strings.Contains(last(), "سارة") {
		t.Error("TestRule_Kamal_NeedsProfileFlag")
	}
	// ٣ الشرطين: الموظفين يعبرون والزبون لا
	v.Must(v.Owner, 200, "PUT", "/api/v1/agents/agent/"+k, edit(k, "كمال", true))
	v.svc.Ask(v.ctx, k, in)
	if p := last(); !strings.Contains(p, "سارة الموسوي") || strings.Contains(p, "كريم") {
		t.Errorf("TestRule_Kamal_StaffOnly: %s", p)
	}
	cfg("staff_customers")
	v.svc.Ask(v.ctx, k, in)
	if p := last(); !strings.Contains(p, "كريم الجبوري") {
		t.Errorf("TestRule_Kamal_Customers: %s", p)
	}
	// ٤ غير كمال ما ينطى الاستثناء: الخدمة ترفض والقاعدة ترفض
	v.Expect(v.Owner, 400, "PUT", "/api/v1/agents/agent/"+v.ids["coordinator"], edit(v.ids["coordinator"], "المنسق", true), "TestRule_Kamal_OnlyKamal_Service")
	if _, err := v.DB.Exec(`UPDATE agent_profiles SET sees_names = true WHERE code = 'coordinator'`); err == nil {
		t.Error("TestRule_Kamal_OnlyKamal_DB: القاعدة قبلت الأسماء لغير كمال")
	}
	v.svc.Ask(v.ctx, v.ids["coordinator"], in)
	if p := last(); strings.Contains(p, "سارة") || strings.Contains(p, "كريم") {
		t.Errorf("TestRule_Kamal_OthersMasked: %s", p)
	}
}

// ── الترقية بإيد المالك بس، والبوابة، وحد اليوم، والنزول التلقائي ──
func TestPromotionNeedsOwner(t *testing.T) {
	v := setup(t)
	co := v.ids["coordinator"]
	_, staffTok := v.Staff("chief", "مدير")
	v.start("coordinator")
	lvl := func(kind string) string {
		var l string
		v.DB.QueryRow(`SELECT COALESCE((SELECT level FROM agent_levels WHERE agent_id = $1 AND kind = $2), 'off')`, co, kind).Scan(&l)
		return l
	}
	set := func(tok, level string, want int, why string) {
		v.Expect(tok, want, "POST", "/api/v1/agents/agent/"+co+"/levels/reminder", map[string]any{"level": level, "reason": "تجربة السلّم"}, why)
	}

	// ١ غير المالك: المسار 404، والخدمة 404، والقاعدة ترفض الترقية باسم غيره أو باسم النظام
	set(staffTok, "suggest", 404, "TestRule_Promote_StaffDenied")
	if err := v.svc.SetLevel(v.ctx, core.Actor{Kind: core.Staff, ID: "x"}, co, "reminder", "suggest", "تجربة"); err == nil {
		t.Error("TestRule_Promote_ServiceOwnerOnly")
	}
	if err := v.svc.SetLevel(v.ctx, core.Actor{Kind: core.Agent, ID: co}, co, "reminder", "auto", "أرقّي نفسي"); err == nil {
		t.Error("TestRule_Promote_AgentSelf")
	}
	if _, err := v.DB.Exec(`INSERT INTO agent_levels (agent_id, kind, level, changed_at, reason) VALUES ($1, 'reminder', 'auto', now(), 'بالقاعدة')`, co); err == nil {
		t.Error("TestRule_Promote_DBNeedsOwner: القاعدة قبلت ترقية بلا المالك")
	}
	var bossID string
	v.DB.QueryRow(`SELECT id FROM accounts WHERE username = 'chief'`).Scan(&bossID)
	if _, err := v.DB.Exec(`INSERT INTO agent_levels (agent_id, kind, level, changed_by, changed_at, reason) VALUES ($1, 'reminder', 'suggest', $2, now(), 'بالقاعدة')`, co, bossID); err == nil {
		t.Error("TestRule_Promote_DBNeedsOwner: القاعدة قبلت ترقية باسم موظف")
	}

	// ٢ المالك يرقّي لـ«يقترح»، و«ينفّذ لحاله» تحتاج البوابة
	if d, _ := v.svc.Decide(v.ctx, co, "reminder"); d.Mode != "refused" || d.Reason != "level:off" {
		t.Errorf("TestRule_Level_OffRefused: %+v", d)
	}
	set(v.Owner, "suggest", 200, "TestRule_Promote_Owner")
	if d, _ := v.svc.Decide(v.ctx, co, "reminder"); d.Mode != "suggest" {
		t.Errorf("TestRule_Level_Suggest: %+v", d)
	}
	set(v.Owner, "auto", 400, "TestRule_Promote_Gate")
	// الوكيل يطلب ترقية ← تنتظر المالك؛ والمالك يوافق قبل البوابة = يرفض
	rid, err := v.svc.RequestPromotion(v.ctx, co, "reminder", "auto", "20 تذكير انقبلت")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.svc.RequestPromotion(v.ctx, co, "reminder", "auto", "مرة ثانية"); err == nil {
		t.Error("TestRule_Request_OneOpen")
	}
	if _, err := v.svc.RequestPromotion(v.ctx, co, "assign_position", "suggest", "اريد"); err == nil {
		t.Error("TestRule_Request_ForbiddenKind")
	}
	if lvl("reminder") != "suggest" {
		t.Error("TestRule_Request_NotApplied: طلب الوكيل غيّر درجته لحاله")
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/requests/"+rid+"/decide", map[string]any{"accept": true}, "TestRule_Request_GateStill")
	// 20 قرار: 17 قبول و3 رفض = 85٪ ≥ 80٪
	for i := 0; i < 20; i++ {
		out := "accepted"
		if i%7 == 0 {
			out = "rejected"
		}
		if err := v.svc.RecordOutcome(v.ctx, co, "reminder", fmt.Sprintf("wf-%d", i), out, v.OwnerID, ""); err != nil {
			t.Fatal(err)
		}
	}
	lv := v.Must(v.Owner, 200, "GET", "/api/v1/agents/agent/"+co+"/levels", nil)["levels"].([]any)
	var rem map[string]any
	for _, l := range lv {
		if l.(map[string]any)["kind"] == "reminder" {
			rem = l.(map[string]any)
		}
	}
	if rem["decided"].(float64) != 20 || rem["pct"].(float64) != 85 || rem["eligible"] != true {
		t.Errorf("TestRule_Gate_Computed: %v", rem)
	}
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/requests/"+rid+"/decide", map[string]any{"accept": true})
	if lvl("reminder") != "auto" {
		t.Fatalf("TestRule_Promote_ByRequest: %s", lvl("reminder"))
	}
	var rst string
	v.DB.QueryRow(`SELECT status FROM agent_requests WHERE id = $1`, rid).Scan(&rst)
	if rst != "accepted" {
		t.Errorf("TestRule_Request_Closed: %s", rst)
	}

	// ٣ ينفّذ لحاله باسمه هو (نوعه agent)، وحد اليوم (5) يرجعه «يقترح»
	var ids []string
	for i := 0; i < 6; i++ {
		var as core.Actor
		d, id, err := v.svc.Act(v.ctx, co, agents.ActIn{Kind: "reminder", TargetType: "booking", TargetID: fmt.Sprint(i), Summary: "تذكير بالورق الناقص", Why: map[string]any{"late_days": 2}},
			func(_ context.Context, a core.Actor) error { as = a; return nil })
		if err != nil {
			t.Fatal(err)
		}
		if i < 5 && (d.Mode != "auto" || as.Kind != core.Agent || as.ID != co) {
			t.Errorf("TestRule_Auto_AsAgent %d: %+v %+v", i, d, as)
		}
		if i == 5 && (d.Mode != "suggest" || d.Reason != "daily_limit") {
			t.Errorf("TestRule_Auto_DailyLimit: %+v", d)
		}
		if d.Mode == "auto" {
			ids = append(ids, id)
		}
	}
	// ٤ النزول التلقائي: 3 رفض/تراجع بالشهر (الرفض القديم 3 + تراجع) ← «يقترح» والمالك يتبلّغ، والنظام ما يرقّي
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/actions/"+ids[0]+"/undo", map[string]any{"reason": ""}, "TestRule_Undo_NeedsReason")
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/actions/"+ids[0]+"/undo", map[string]any{"reason": "التذكير بمكانه غلط"})
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/actions/"+ids[0]+"/undo", map[string]any{"reason": "مرة ثانية"}, "TestRule_Undo_Once")
	if lvl("reminder") != "suggest" {
		t.Errorf("TestRule_AutoDemote: %s", lvl("reminder"))
	}
	var by *string
	var notes int
	v.DB.QueryRow(`SELECT changed_by FROM agent_levels WHERE agent_id = $1 AND kind = 'reminder'`, co).Scan(&by)
	v.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'agents' AND title LIKE '⬇️%'`, v.OwnerID).Scan(&notes)
	if by != nil || notes != 1 {
		t.Errorf("TestRule_AutoDemote_System: by=%v notes=%d", by, notes)
	}
	h := v.Must(v.Owner, 200, "GET", "/api/v1/agents/agent/"+co+"/levels", nil)["history"].([]any)
	if len(h) != 3 {
		t.Errorf("TestRule_History: %d", len(h))
	}
	if _, err := v.DB.Exec(`DELETE FROM agent_level_history`); err == nil {
		t.Error("TestRule_History_NoDelete")
	}
}

// ── الذاكرة وطلبات التحديث، والمنقول من القديم ينتظر المالك ──
func TestMemoryAndRequests(t *testing.T) {
	v := setup(t)
	gm := v.ids["gm"]
	mem := func(id string) (st string) {
		v.DB.QueryRow(`SELECT status FROM agent_memory WHERE id = $1`, id).Scan(&st)
		return
	}
	// درس المالك فعّال فوراً
	own := v.Must(v.Owner, 201, "POST", "/api/v1/agents/memory", map[string]any{"agentId": gm, "kind": "lesson", "text": "الحجز المستعجل يطلع أول بالقائمة"})["id"].(string)
	if mem(own) != "active" {
		t.Error("TestRule_Memory_OwnerActive")
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/memory", map[string]any{"agentId": gm, "kind": "guide", "text": "تعليمة بلا شاشة"}, "TestRule_Memory_GuideNeedsRoute")
	// اللي يقترحه الوكيل ينتظر، حد 10، وبلا تكرار
	p1, err := v.svc.ProposeMemory(v.ctx, gm, agents.MemoryIn{Kind: "guide", Route: "/admin/bookings", Text: "نبّه على الحجز اللي بلا كادر بعد الظهر"})
	if err != nil || mem(p1) != "proposed" {
		t.Fatalf("TestRule_Memory_AgentProposed: %v", err)
	}
	if _, err := v.svc.ProposeMemory(v.ctx, gm, agents.MemoryIn{Kind: "guide", Route: "/admin/bookings", Text: "نبّه على الحجز اللي بلا كادر بعد الظهر"}); err == nil {
		t.Error("TestRule_Memory_NoDup")
	}
	for i := 0; i < 9; i++ {
		if _, err := v.svc.ProposeMemory(v.ctx, gm, agents.MemoryIn{Kind: "lesson", Text: fmt.Sprintf("درس مقترح رقم %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v.svc.ProposeMemory(v.ctx, gm, agents.MemoryIn{Kind: "lesson", Text: "الدرس الحادي عشر"}); err == nil {
		t.Error("TestRule_Memory_Max10")
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/memory/"+p1+"/decide", map[string]any{"accept": false}, "TestRule_Memory_RejectNeedsWhy")
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/memory/"+p1+"/decide", map[string]any{"accept": true})
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/memory/"+p1+"/decide", map[string]any{"accept": true}, "TestRule_Memory_Once")
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/memory/"+own+"/retire", map[string]any{"reason": "ما ينطبق بعد"})
	if mem(own) != "retired" {
		t.Error("TestRule_Memory_Retire")
	}
	if _, err := v.DB.Exec(`DELETE FROM agent_memory WHERE id = $1`, own); err == nil {
		t.Error("TestRule_Memory_NoDelete")
	}
	if l, _ := v.svc.ActiveLessons(v.ctx, gm); len(l) != 0 {
		t.Errorf("TestRule_Memory_ActiveOnly: %v", l)
	}

	// طلب تطوير: جديد ← مقبول ← «تم» ← الوكيل يتأكد (ما لگاه يرجع، لگاه يخلص)
	r1, err := v.svc.RequestDev(v.ctx, gm, "أداة تقرا حجوزات باچر", "ما أگدر أجاوب «شكد حجز باچر بلا كادر»", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.svc.RequestDev(v.ctx, gm, "أداة تقرا حجوزات باچر", "", true); err == nil {
		t.Error("TestRule_Dev_NoDup30")
	}
	reqSt := func() (st string) {
		v.DB.QueryRow(`SELECT status FROM agent_requests WHERE id = $1`, r1).Scan(&st)
		return
	}
	v.Expect(v.Owner, 400, "POST", "/api/v1/agents/requests/"+r1+"/done", nil, "TestRule_Dev_DoneNeedsAccept")
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/requests/"+r1+"/decide", map[string]any{"accept": true, "note": "تنبني بالمرحلة ٢"})
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/requests/"+r1+"/done", nil)
	if reqSt() != "verifying" {
		t.Errorf("TestRule_Dev_Verifying: %s", reqSt())
	}
	if err := v.svc.Verify(v.ctx, v.ids["auditor"], r1, true, ""); err == nil {
		t.Error("TestRule_Dev_VerifyOwnAgent: وكيل ثاني أكد طلب غيره")
	}
	v.svc.Verify(v.ctx, gm, r1, false, "الأداة ما ترجع شي")
	if reqSt() != "accepted" {
		t.Errorf("TestRule_Dev_Missing: %s", reqSt())
	}
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/requests/"+r1+"/done", nil)
	v.svc.Verify(v.ctx, gm, r1, true, "ترجع 4 حجوزات")
	if reqSt() != "done" {
		t.Errorf("TestRule_Dev_Done: %s", reqSt())
	}
	list := v.Must(v.Owner, 200, "GET", "/api/v1/agents/requests", nil)["list"].([]any)
	if len(list) != 1 {
		t.Errorf("TestRule_Requests_List: %d", len(list))
	}

	// المنقول من القديم: ينتظر المالك، والتكرار آمن، وقرار المالك ما ينمسح
	tx, _ := v.DB.Begin()
	lid, created, err := agents.ImportMemory(v.ctx, tx, agents.LegacyMemory{OldID: "MatrixLesson:abc", OldAgent: "IRIS", Kind: "lesson", Text: "المالك يحب الملخص بثلاث نقاط", CreatedAt: time.Now().Add(-90 * 24 * time.Hour)})
	if err != nil || !created {
		t.Fatalf("TestRule_Legacy_Import: %v %v", err, created)
	}
	lid2, created2, err := agents.ImportMemory(v.ctx, tx, agents.LegacyMemory{OldID: "MatrixLesson:abc", OldAgent: "IRIS", Kind: "lesson", Text: "المالك يحب الملخص بثلاث نقاط بالضبط", CreatedAt: time.Now()})
	if err != nil || created2 || lid2 != lid {
		t.Errorf("TestRule_Legacy_Idempotent: %v %v %s/%s", err, created2, lid, lid2)
	}
	if _, _, err := agents.ImportMemory(v.ctx, tx, agents.LegacyMemory{OldID: "MatrixLesson:x", OldAgent: "NOPE", Text: "درس من وكيل مو معروف", CreatedAt: time.Now()}); err == nil {
		t.Error("TestRule_Legacy_UnknownAgent")
	}
	if _, _, err := agents.ImportDevRequest(v.ctx, tx, agents.LegacyRequest{OldID: "AiSuggestion:1", OldAgent: "MATRIX", Title: "أداة الرواتب للمالك", CreatedAt: time.Now()}); err != nil {
		t.Error(err)
	}
	if n, err := agents.ImportAgentName(v.ctx, tx, "IRIS", "كمال الأمين"); err != nil || n != 1 {
		t.Errorf("TestRule_Legacy_Name: %d %v", n, err)
	}
	tx.Commit()
	var kAgent, kStatus, kSource string
	v.DB.QueryRow(`SELECT p.code, m.status, m.source FROM agent_memory m JOIN agent_profiles p ON p.account_id = m.agent_id WHERE m.id = $1`, lid).Scan(&kAgent, &kStatus, &kSource)
	if kAgent != "kamal" || kStatus != "proposed" || kSource != "legacy" {
		t.Errorf("TestRule_Legacy_Proposed: %s %s %s", kAgent, kStatus, kSource)
	}
	v.Must(v.Owner, 200, "POST", "/api/v1/agents/memory/"+lid+"/decide", map[string]any{"accept": false, "note": "قديم وما ينطبق"})
	tx, _ = v.DB.Begin()
	agents.ImportMemory(v.ctx, tx, agents.LegacyMemory{OldID: "MatrixLesson:abc", OldAgent: "IRIS", Kind: "lesson", Text: "نص ثالث", CreatedAt: time.Now()})
	tx.Commit()
	if mem(lid) != "rejected" {
		t.Error("TestRule_Legacy_KeepsDecision")
	}
}

// ── صفحات الذكاء للمالك بس: غيره 404 (حتى لو عنده كل الأدوار)، والوكيل نفسه ما يوصلها ──
func TestOwnerOnlyPages(t *testing.T) {
	v := setup(t)
	_, tok := v.Staff("manager", "مدير")
	gm := v.ids["gm"]
	gets := []string{"/api/v1/agents/overview", "/api/v1/agents/agent/" + gm + "/levels", "/api/v1/agents/actions", "/api/v1/agents/memory", "/api/v1/agents/requests", "/api/v1/agents/spend"}
	for _, p := range gets {
		v.Expect(tok, 404, "GET", p, nil, "TestRule_OwnerOnly "+p)
		v.Expect("", 401, "GET", p, nil, "TestRule_LoginFirst "+p)
		v.Expect(v.Owner, 200, "GET", p, nil, "TestRule_Owner "+p)
	}
	for _, p := range []string{"/api/v1/agents/team", "/api/v1/agents/stop-all", "/api/v1/agents/agent/" + gm + "/stop", "/api/v1/agents/agent/" + gm + "/levels/reminder", "/api/v1/agents/memory"} {
		v.Expect(tok, 404, "POST", p, map[string]any{}, "TestRule_OwnerOnly POST "+p)
	}
	for _, c := range []core.Action{agents.ActView, agents.ActManage, agents.ActPromote} {
		d, _ := core.Lookup(c)
		if !d.OwnerOnly {
			t.Errorf("TestRule_OwnerOnly: %s مو للمالك بس", c)
		}
		for _, k := range d.Kinds {
			if k == core.Agent {
				t.Errorf("TestRule_OwnerOnly: %s مفتوح للوكيل", c)
			}
		}
		if dec := v.Eng.Authorize(v.ctx, core.Actor{Kind: core.Agent, ID: gm}, c, nil); dec.Allow {
			t.Errorf("TestRule_OwnerOnly: المحرك سمح للوكيل بـ%s", c)
		}
	}
	// الوكيل حساب نوعه agent بلا كلمة سر (ما يدخل من شاشة الدخول)
	var kind string
	var hash *string
	v.DB.QueryRow(`SELECT kind, password_hash FROM accounts WHERE id = $1`, gm).Scan(&kind, &hash)
	if kind != "agent" || hash != nil {
		t.Errorf("TestRule_AgentAccount: %s %v", kind, hash)
	}
	if _, err := v.DB.Exec(`INSERT INTO agent_profiles (account_id, code, name_ar, job_ar, color, brain, daily_usd, monthly_usd, stopped, created_by)
		SELECT id, 'fake_staff', 'موظف', 'وكيل مزيف', '#000000', 'internal', 1, 30, false, id FROM accounts WHERE username = 'manager'`); err == nil {
		t.Error("TestRule_AgentAccount: ملف وكيل لحساب موظف انقبل")
	}
}

// ── البوابة هي الطريق الوحيد: ماكو استيراد SDK مزوّد ولا عنوانه بأي مكان ثاني بالسيرفر ──
func TestNoProviderOutsideGateway(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	bad := []string{"anthropic", "openai", "generativelanguage", "google.golang.org/genai", "deepgram", "elevenlabs", "soniox", "api.mistral", "cohere"}
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(p), "internal/apps/agents/llm/") {
			return nil
		}
		b, _ := os.ReadFile(p)
		low := strings.ToLower(string(b))
		for _, w := range bad {
			if strings.Contains(low, w) {
				t.Errorf("TestRule_GatewayOnly: %s بيه «%s» — أي مزوّد خارجي من agents/llm بس", p, w)
			}
		}
		return nil
	})
}
