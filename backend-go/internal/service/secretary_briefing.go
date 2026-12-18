package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// ═══ 🎧 ملخصات كمال الطويلة (ع 12-18) ═══
// «اريده يسويلي ملخصات… ملخصات طويله مدتها مثلا 40 دقيقه مو يدز الرساله؟ من يقراها اريده يطول
// 40 دقيقه بدون اخطاء بالكلام».
//
// ملخص ٤٠ دقيقة ≈ ٥٠٠٠ كلمة — هذا ما ينكتب بجواب واحد بلا ما يتكرر أو يخترع. فينكتب على مراحل،
// وكل مرحلة تنحفظ أول ما تخلص (إذا وگف يكمل من نفس المكان):
//   ١) بحث: كمال يجمع الحقائق من النظام بأدوات القراءة بس (ولا أداة تنفّذ شي).
//   ٢) خطة: عنوان وأقسام (كل قسم ≈ ٦٥٠ كلمة ≈ ٥ دقايق كلام).
//   ٣) كتابة: قسم قسم، مكتوب للإلقاء (جمل واضحة، الأرقام بالحروف، بلا رموز)، وكل قسم يشوف
//      الخطة كلها وآخر الي انكتب حتى ما يتكرر ويتصل الكلام.
// والصوت بعدها مقطع مقطع (NarrationTTS) — راجع BriefingSpeech.

const (
	BriefingWPM            = 125 // كلمة بالدقيقة — إلقاء هادي وواضح بالعربي
	briefingSectionWords   = 650
	briefingMaxSections    = 10
	briefingResearchSteps  = 12
	briefingResearchTokens = 4000
	briefingWriteTokens    = 4096
	briefingChunkRunes     = 700 // ≈ ٤٥ ثانية صوت — طويل كفاية للنبرة، قصير كفاية للتحميل السريع
)

// BriefingStatuses المراحل.
const (
	BriefingQueued   = "QUEUED"
	BriefingResearch = "RESEARCH"
	BriefingPlan     = "PLAN"
	BriefingWriting  = "WRITING"
	BriefingReady    = "READY"
	BriefingPaused   = "PAUSED"
	BriefingFailed   = "FAILED"
)

var ErrBriefingBusy = errors.New("الملخص يُكتب الآن — انتظر حتى ينتهي")

// briefingReadTools أدوات القراءة بس — البحث للملخص ما ينفّذ ولا يرسل ولا يحفظ شي.
// أي أداة جديدة تنضاف لكمال ما تدخل هنا إلا إذا انضافت بالاسم (الافتراضي: ممنوعة).
var briefingReadTools = setOf(
	"money_month", "invoices_status", "late_bookings", "late_paperwork", "team_performance",
	"employee_profile", "employee_dossier", "employee_signals", "attendance_today", "attendance_now",
	"project_delays", "procurement_watch", "staff_scores", "system_guide", "system_changelog",
	"lookup_code", "booking_check", "booking_timeline", "service_economics", "revenue_by_responsible",
	"field_timing", "customer_profile", "sla_board", "fleet_logs_day", "daily_report_match",
	"training_study", "org_structure", "regulations", "price_lookup", "catalog_products",
	"today_facts", "pending_decisions", "find_booking", "find_employee", "find_customer",
	"find_project", "find_any", "whoami", "my_notes", "list_reminders", "list_watches",
	"executive_review", "output_scorecard", "unit_status", "maintenance_due", "describe_data",
	"query_data", "car_wash_today", "active_offers", "free_slots", "list_services",
)

// BriefingService يكتب الملخصات بالخلفية.
type BriefingService struct {
	repo  *repository.SecretaryRepository
	brain *SecretaryBrain
	// Notify إشعار لصاحب الملخص من يجهز أو يوگف
	Notify func(ownerID, msg string)

	mu      sync.Mutex
	running map[string]bool
}

func NewBriefingService(repo *repository.SecretaryRepository, brain *SecretaryBrain) *BriefingService {
	return &BriefingService{repo: repo, brain: brain, running: map[string]bool{}}
}

// BriefingTargetWords كم كلمة يحتاج الملخص حتى يطول هالدقايق.
func BriefingTargetWords(minutes int) int { return minutes * BriefingWPM }

func briefingSectionsFor(minutes int) int {
	n := int(math.Ceil(float64(BriefingTargetWords(minutes)) / briefingSectionWords))
	if n < 1 {
		n = 1
	}
	if n > briefingMaxSections {
		n = briefingMaxSections
	}
	return n
}

// Enabled كمال يگدر يكتب هسه؟
func (s *BriefingService) Enabled() bool { return s != nil && s.brain.Enabled() }

// Running الملخص بعده ينكتب بهالسيرفر؟
func (s *BriefingService) Running(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[id]
}

// Start ملخص جديد — يرجع فوراً والكتابة تكمل بالخلفية.
func (s *BriefingService) Start(owner, topic string, minutes int, style string) (*repository.SecretaryBriefing, error) {
	if !s.Enabled() {
		return nil, ErrSecretaryOff
	}
	topic = strings.TrimSpace(topic)
	if r := []rune(topic); len(r) > 600 {
		topic = string(r[:600])
	}
	if topic == "" {
		return nil, errors.New("اكتب موضوع الملخص")
	}
	if minutes < 1 || minutes > 60 {
		return nil, errors.New("مدة الملخص من دقيقة لستين دقيقة")
	}
	if style != "IRAQI" {
		style = "FUSHA"
	}
	b, err := s.repo.CreateBriefing(owner, topic, minutes, style)
	if err != nil {
		return nil, err
	}
	s.launch(b.ID)
	return b, nil
}

// Resume يكمل ملخص وگف (حد الصرف، خلل، أو إعادة تشغيل السيرفر) من نفس القسم.
func (s *BriefingService) Resume(owner, id string) (*repository.SecretaryBriefing, error) {
	b, err := s.repo.Briefing(owner, id)
	if err != nil {
		return nil, err
	}
	if s.Running(id) {
		return nil, ErrBriefingBusy
	}
	if b.Status == BriefingReady {
		return b, nil
	}
	if !s.Enabled() {
		return nil, ErrSecretaryOff
	}
	if err := s.repo.SetBriefingStatus(id, BriefingQueued, nil); err != nil {
		return nil, err
	}
	b.Status, b.Error = BriefingQueued, nil
	s.launch(id)
	return b, nil
}

// ResumeAll بعد تشغيل السيرفر: الملخصات الي انقطعت بالنص تكمل لحالها.
func (s *BriefingService) ResumeAll() {
	if !s.Enabled() {
		return
	}
	ids, err := s.repo.ActiveBriefings()
	if err != nil {
		return
	}
	for _, id := range ids {
		s.launch(id)
	}
}

func (s *BriefingService) launch(id string) {
	s.mu.Lock()
	if s.running[id] {
		s.mu.Unlock()
		return
	}
	s.running[id] = true
	s.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[briefing %s] panic: %v", id, r)
				msg := "صار خلل أثناء الكتابة — اضغط «كمّل» حتى يكمل من نفس القسم."
				_ = s.repo.SetBriefingStatus(id, BriefingFailed, &msg)
			}
			s.mu.Lock()
			delete(s.running, id)
			s.mu.Unlock()
		}()
		s.run(id)
	}()
}

type briefingUser struct {
	ID, Name, Title string
}

func (s *BriefingService) user(id string) briefingUser {
	u := briefingUser{ID: id, Name: "المدير", Title: "سيدنا"}
	var row struct {
		Name        string  `db:"name"`
		Certificate *string `db:"certificate"`
	}
	if err := s.brain.db.Get(&row, `SELECT name, certificate FROM "Employee" WHERE id = $1`, id); err == nil {
		u.Name = row.Name
		u.Title = SecretaryHonorific(row.Certificate)
	}
	return u
}

func (s *BriefingService) run(id string) {
	b, err := s.repo.Briefing("", id)
	if err != nil {
		return
	}
	u := s.user(b.OwnerID)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Minute)
	defer cancel()
	fail := func(err error) {
		status, msg := BriefingFailed, AIErrorText(err)
		switch {
		case errors.Is(err, ErrAIBudget) || strings.Contains(err.Error(), ErrAIBudget.Error()):
			status, msg = BriefingPaused, "وقف لأن حد صرف كمال اليومي خلص. اللي انكتب محفوظ — اضغط «كمّل» باچر أو بعد ما ترفع الحد (AI_IRIS_DAILY_USD) ويكمل من نفس القسم."
		case errors.Is(err, ErrSecretaryCap):
			status, msg = BriefingPaused, "وقف لأن كمال وصل عدد طلباته اليومي. اللي انكتب محفوظ — اضغط «كمّل» باچر ويكمل من نفس القسم."
		case errors.Is(err, ErrSecretaryOff):
			status, msg = BriefingPaused, "الذكاء مطفي هسه. اللي انكتب محفوظ — اضغط «كمّل» من يرجع."
		case msg == "":
			msg = "صار خلل أثناء الكتابة. اللي انكتب محفوظ — اضغط «كمّل» حتى يكمل من نفس القسم."
		}
		log.Printf("[briefing %s] %s: %v", id, status, err)
		_ = s.repo.SetBriefingStatus(id, status, &msg)
		if s.Notify != nil {
			s.Notify(b.OwnerID, "🎧 ملخص كمال «"+briefingName(b)+"» وقف: "+msg)
		}
	}
	if !s.brain.Enabled() {
		fail(ErrSecretaryOff)
		return
	}

	// ١) البحث
	dossier := b.Dossier
	if strings.TrimSpace(dossier) == "" {
		_ = s.repo.SetBriefingStatus(id, BriefingResearch, nil)
		dossier, err = s.research(ctx, b, u)
		if err != nil {
			fail(err)
			return
		}
		if err := s.repo.SaveBriefingDossier(id, dossier); err != nil {
			fail(err)
			return
		}
	}
	// ٢) الخطة
	outline := b.OutlineList()
	title := b.Title
	if len(outline) == 0 {
		_ = s.repo.SetBriefingStatus(id, BriefingPlan, nil)
		title, outline, err = s.plan(ctx, b, u, dossier)
		if err != nil {
			fail(err)
			return
		}
		if err := s.repo.SaveBriefingOutline(id, title, outline); err != nil {
			fail(err)
			return
		}
		b.Title = title
	}
	// ٣) الكتابة قسم قسم
	_ = s.repo.SetBriefingStatus(id, BriefingWriting, nil)
	sections := b.SectionList()
	words := 0
	for _, sec := range sections {
		words += countWords(sec.Text)
	}
	perSection := BriefingTargetWords(b.Minutes) / len(outline)
	for i := len(sections); i < len(outline); i++ {
		text, err := s.writeSection(ctx, b, u, dossier, outline, sections, i, perSection)
		if err != nil {
			fail(err)
			return
		}
		sections = append(sections, repository.BriefingSection{Title: outline[i].Title, Text: text})
		words += countWords(text)
		if err := s.repo.SaveBriefingSections(id, sections, words); err != nil {
			fail(err)
			return
		}
	}
	_ = s.repo.SetBriefingStatus(id, BriefingReady, nil)
	if s.Notify != nil {
		mins := int(math.Round(float64(words) / BriefingWPM))
		s.Notify(b.OwnerID, fmt.Sprintf("🎧 ملخص كمال جاهز: «%s» — حوالي %d دقيقة استماع.", briefingName(b), mins))
	}
}

func briefingName(b *repository.SecretaryBriefing) string {
	if t := strings.TrimSpace(b.Title); t != "" {
		return t
	}
	r := []rune(b.Topic)
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return b.Topic
}

func countWords(s string) int { return len(strings.Fields(s)) }

// ── ١) البحث ──

const briefingResearchPrompt = `انت «ايريس»، سكرتير %s بشركة الأماني (طاقة شمسية، كهرباء، شبكات، كاميرات).
مهمتك هسه وحدة: تجمع حقائق حقيقية من نظام الشركة حتى ينكتب منها ملخص صوتي طويل (حوالي %d دقيقة) عن:
«%s»

- استعمل الأدوات وجرّب أكثر من أداة (الأرقام، الأسماء، الحالات، التواريخ، المتأخر، المفتوح، المقارنة ويا الفترة الي قبل إذا متوفرة).
- كلما الملخص أطول تحتاج حقائق أكثر وأعمق: لملخص طويل اجمع من ٦ لـ١٢ أداة على الأقل، ومن زوايا مختلفة.
- أدواتك للقراءة بس. لا تحاول ترسل أو تنفّذ أو تحفظ أي شي.
- بالآخر اكتب «ملف الحقائق»: عناوين قصيرة، وتحت كل عنوان أسطر قصيرة، كل سطر حقيقة وحدة جاية من الأدوات برقمها أو اسمها أو تاريخها.
- لا تخمّن ولا تكمّل من عندك. الشي الي ما لكيته اكتب جنبه «غير متوفر بالنظام».
- لا تكتب الملخص نفسه — بس ملف الحقائق.`

func (s *BriefingService) research(ctx context.Context, b *repository.SecretaryBriefing, u briefingUser) (string, error) {
	tc := &SecretaryTurnCtx{UserID: u.ID, Request: b.Topic}
	var all []agentTool
	if s.brain.toolsFor != nil {
		all = s.brain.toolsFor(tc)
	} else {
		all = s.brain.tools
	}
	byName := map[string]agentTool{}
	tools := []anthropic.ToolUnionParam{}
	for _, tl := range all {
		if !briefingReadTools[tl.Name] {
			continue
		}
		byName[tl.Name] = tl
		props := tl.Props
		if props == nil {
			props = map[string]any{}
		}
		tools = append(tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name: tl.Name, Description: anthropic.String(tl.Desc),
			InputSchema: anthropic.ToolInputSchemaParam{Properties: props, Required: tl.Req},
		}})
	}
	if len(tools) > 0 {
		tools[len(tools)-1].OfTool.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	system := fmt.Sprintf(briefingResearchPrompt, u.Name, b.Minutes, b.Topic) +
		"\nالوقت هسه (بغداد): " + time.Now().In(debriefLoc).Format("2006-01-02 15:04 Monday") + OrgBrief(s.brain.db, u.ID)
	msgs := []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(
		"اجمع الحقائق هسه، وبالآخر اكتب ملف الحقائق كامل."))}
	res := &SecretaryResult{}
	seen := map[string]bool{}
	mask := s.brain.mask()
	var last strings.Builder
	for step := 0; step < briefingResearchSteps; step++ {
		if !s.brain.takeQuota() {
			return "", ErrSecretaryCap
		}
		p := anthropic.MessageNewParams{
			Model: anthropic.Model(s.brain.model), MaxTokens: briefingResearchTokens,
			System:   []anthropic.TextBlockParam{{Text: model.Rebrand(system), CacheControl: anthropic.NewCacheControlEphemeralParam()}},
			Messages: msgs, Tools: tools,
		}
		// الخطوة الأخيرة: بلا أدوات — لازم يكتب الملف
		if step == briefingResearchSteps-1 {
			p.Tools = nil
			msgs = append(msgs, anthropic.NewUserMessage(anthropic.NewTextBlock("كافي بحث. اكتب ملف الحقائق هسه من الي جمعته.")))
			p.Messages = msgs
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		resp, err := s.brain.llm.New(cctx, p)
		cancel()
		if err != nil {
			return "", err
		}
		RecordAIUsage("SECRETARY", s.brain.model, resp.Usage)
		msgs = append(msgs, resp.ToParam())
		last.Reset()
		var results []anthropic.ContentBlockParamUnion
		for _, block := range resp.Content {
			switch blk := block.AsAny().(type) {
			case anthropic.TextBlock:
				last.WriteString(blk.Text)
			case anthropic.ToolUseBlock:
				out, isErr := s.brain.callTool(byName, blk, mask, res, seen)
				logAgentAction(s.brain.db, "IRIS", blk.Name, u.ID, string(blk.Input), out, isErr)
				results = append(results, anthropic.NewToolResultBlock(blk.ID, out, isErr))
			}
		}
		if len(results) == 0 || resp.StopReason != anthropic.StopReasonToolUse {
			break
		}
		msgs = append(msgs, anthropic.NewUserMessage(results...))
	}
	dossier := strings.TrimSpace(last.String())
	if dossier == "" {
		return "", errors.New("البحث ما طلّع حقائق")
	}
	return dossier, nil
}

// ── ٢) الخطة ──

const briefingPlanPrompt = `انت محرر ملخصات صوتية. عندك ملف حقائق من نظام شركة، وطلب ملخص صوتي مدته %d دقيقة عن:
«%s»
سوّي خطة من %d أقسام بالضبط. كل قسم حوالي %d كلمة كلام (حوالي %d دقايق).
- القسم الأول: مقدمة وصورة عامة وأهم ثلاث نقاط. القسم الأخير: الخلاصة والقرارات والخطوات المقترحة.
- الأقسام بالنص: كل قسم زاوية مختلفة من الحقائق، بلا تكرار بين الأقسام.
- رجّع JSON بس، بهذا الشكل بالضبط وبلا أي كلام ثاني:
{"title":"عنوان قصير للملخص","sections":[{"title":"عنوان القسم","goal":"شنو يغطي القسم بجملة أو جملتين، ويا الحقائق الي يعتمد عليها"}]}`

var briefJSONRe = regexp.MustCompile(`(?s)\{.*\}`)

func (s *BriefingService) plan(ctx context.Context, b *repository.SecretaryBriefing, u briefingUser, dossier string) (string, []repository.BriefingSection, error) {
	n := briefingSectionsFor(b.Minutes)
	per := BriefingTargetWords(b.Minutes) / n
	system := fmt.Sprintf(briefingPlanPrompt, b.Minutes, b.Topic, n, per, int(math.Max(1, math.Round(float64(per)/BriefingWPM))))
	for attempt := 0; attempt < 2; attempt++ {
		if !s.brain.takeQuota() {
			return "", nil, ErrSecretaryCap
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		resp, err := s.brain.llm.New(cctx, anthropic.MessageNewParams{
			Model: anthropic.Model(s.brain.model), MaxTokens: 2500,
			System:   []anthropic.TextBlockParam{{Text: system}},
			Messages: []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock("ملف الحقائق:\n" + dossier))},
		})
		cancel()
		if err != nil {
			return "", nil, err
		}
		RecordAIUsage("SECRETARY", s.brain.model, resp.Usage)
		var out struct {
			Title    string                       `json:"title"`
			Sections []repository.BriefingSection `json:"sections"`
		}
		raw := briefJSONRe.FindString(messageText(resp))
		if json.Unmarshal([]byte(raw), &out) == nil && len(out.Sections) > 0 {
			secs := make([]repository.BriefingSection, 0, n)
			for _, sec := range out.Sections {
				sec.Title = strings.TrimSpace(sec.Title)
				if sec.Title != "" {
					secs = append(secs, repository.BriefingSection{Title: sec.Title, Goal: strings.TrimSpace(sec.Goal)})
				}
			}
			if len(secs) > briefingMaxSections {
				secs = secs[:briefingMaxSections]
			}
			if len(secs) > 0 {
				title := strings.TrimSpace(out.Title)
				if title == "" {
					title = briefingName(b)
				}
				return title, secs, nil
			}
		}
	}
	// الخطة ما انفهمت مرتين — أقسام عامة بنفس العدد بدل ما يوگف الملخص
	secs := []repository.BriefingSection{{Title: "الصورة العامة", Goal: "مقدمة وأهم النقاط"}}
	for i := 1; i < n-1; i++ {
		secs = append(secs, repository.BriefingSection{Title: fmt.Sprintf("التفاصيل — الجزء %s", arOrdinal(i)), Goal: "زاوية جديدة من الحقائق بلا تكرار"})
	}
	if n > 1 {
		secs = append(secs, repository.BriefingSection{Title: "الخلاصة والخطوات المقترحة", Goal: "الخلاصة والقرارات"})
	}
	return briefingName(b), secs, nil
}

func messageText(resp *anthropic.Message) string {
	var t strings.Builder
	for _, block := range resp.Content {
		if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
			t.WriteString(tb.Text)
		}
	}
	return t.String()
}

var arOrdinals = []string{"", "الأول", "الثاني", "الثالث", "الرابع", "الخامس", "السادس", "السابع", "الثامن", "التاسع", "العاشر"}

func arOrdinal(i int) string {
	if i >= 1 && i < len(arOrdinals) {
		return arOrdinals[i]
	}
	return ArabicNumberWords(int64(i))
}

// ── ٣) الكتابة ──

const briefingStyleFusha = `اللغة: عربية فصحى مبسّطة وواضحة، مثل نشرة إذاعية هادئة يفهمها أي موظف عراقي.`
const briefingStyleIraqi = `اللغة: لهجة عراقية بغدادية مهذبة وواضحة، مثل مدير يحچي ويا زميله. تجنّب الكلمات العامية الثقيلة،
واكتب بحروف عربية عادية بلا «چ» و«گ» و«پ» و«ڤ» (إذا الكلمة تحتاجها اختار كلمة ثانية بمعناها) حتى الصوت ينطقها صح.`

const briefingWritePrompt = `انت «ايريس»، سكرتير %s (ناديه «%s»). تكتب نص ملخص صوتي طويل راح ينقرا بصوت عالٍ كامل، مدته الكلية %d دقيقة، عن:
«%s»
%s

قواعد الكتابة للإلقاء — مهمة جداً حتى الصوت ما يغلط:
- نص متصل بفقرات بس. ممنوع: عناوين، قوائم، ترقيم، جداول، نجوم، شرطات، أقواس، إيموجي، روابط.
- كل الأرقام والمبالغ والنسب والتواريخ والأوقات تنكتب بالحروف: «خمسة وعشرون ألف دينار»، «واحد وسبعون بالمئة»، «الثامن عشر من كانون الأول»، «الساعة العاشرة صباحاً».
- جمل قصيرة ومتوسطة، كل جملة تنتهي بنقطة. لا جمل طويلة متداخلة.
- الاختصارات الإنگليزية اكتبها كلام عربي (كيلوواط، أمبير، إنفرتر) إلا إذا ماكو بديل.
- كل حقيقة (رقم، اسم، حالة، تاريخ) لازم تكون موجودة بملف الحقائق تحت. ممنوع تخترع أي رقم أو اسم أو حدث.
- إذا الحقائق ما تكفي للطول المطلوب: اشرح معنى الأرقام، وأسبابها المحتملة (وگول إنها احتمال)، وأثرها على الشغل، وقارن بينها، واقترح خطوات عملية — بلا حشو وبلا تكرار جمل.
- لا تعيد شي انگال بالأقسام الي قبل.

خطة الملخص كاملة (حتى تعرف شنو بكل قسم وما تتعدى على غيره):
%s

ملف الحقائق من نظام الشركة:
%s`

func (s *BriefingService) writeSection(ctx context.Context, b *repository.SecretaryBriefing, u briefingUser, dossier string,
	outline, done []repository.BriefingSection, i, words int) (string, error) {
	var plan strings.Builder
	for k, sec := range outline {
		fmt.Fprintf(&plan, "القسم %s: %s — %s\n", arOrdinal(k+1), sec.Title, sec.Goal)
	}
	style := briefingStyleFusha
	if b.Style == "IRAQI" {
		style = briefingStyleIraqi
	}
	system := fmt.Sprintf(briefingWritePrompt, u.Name, u.Title, b.Minutes, b.Topic, style, plan.String(), dossier)
	var ask strings.Builder
	fmt.Fprintf(&ask, "اكتب هسه القسم %s من %s: «%s».\nهدفه: %s\nالطول: حوالي %d كلمة (لا أقل من %d).\n",
		arOrdinal(i+1), ArabicNumberWords(int64(len(outline))), outline[i].Title, outline[i].Goal, words, words*85/100)
	switch {
	case i == 0:
		fmt.Fprintf(&ask, "هذا أول قسم: ابدي بتحية قصيرة («أهلاً %s») وجملة تگول شنو راح يسمع بهالملخص ومدته تقريباً، وبعدها ادخل بالموضوع.\n", u.Title)
	case i == len(outline)-1:
		ask.WriteString("هذا آخر قسم: لخّص أهم النقاط، واذكر القرارات أو الخطوات المقترحة بوضوح، واختم بجملة ختام قصيرة.\n")
	}
	if i > 0 && len(done) >= i {
		ask.WriteString("آخر الي انگال بالقسم الي قبل (كمّل منه بانتقال طبيعي وبلا تكرار):\n«" + tailRunes(done[i-1].Text, 600) + "»\n")
	}
	if i > 0 {
		fmt.Fprintf(&ask, "ابدي القسم بجملة انتقال تذكر موضوعه («ننتقل الآن إلى…» أو ما يشبهها).\n")
	}
	ask.WriteString("اكتب نص القسم بس، بلا عنوان وبلا أي ملاحظة قبله أو بعده.")
	msgs := []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(ask.String()))}
	text, err := s.writeCall(ctx, system, msgs)
	if err != nil {
		return "", err
	}
	// القسم طلع قصير؟ نكمّله مرة وحدة من نفس المكان — حتى المدة تطلع قريبة من المطلوب
	if got := countWords(text); got < words*70/100 {
		msgs = append(msgs, anthropic.NewAssistantMessage(anthropic.NewTextBlock(text)),
			anthropic.NewUserMessage(anthropic.NewTextBlock(fmt.Sprintf(
				"القسم قصير (%d كلمة). كمّل نفس القسم من حيث وگفت بحوالي %d كلمة إضافية، بنفس القواعد، بلا إعادة أي جملة. اكتب التكملة بس.",
				got, words-got))))
		more, err := s.writeCall(ctx, system, msgs)
		if err == nil && more != "" {
			text = text + "\n\n" + more
		}
	}
	return text, nil
}

func (s *BriefingService) writeCall(ctx context.Context, system string, msgs []anthropic.MessageParam) (string, error) {
	if !s.brain.takeQuota() {
		return "", ErrSecretaryCap
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	resp, err := s.brain.llm.New(cctx, anthropic.MessageNewParams{
		Model: anthropic.Model(s.brain.model), MaxTokens: briefingWriteTokens,
		// الخطة والحقائق نفسها لكل الأقسام — الكاش يخلّي إعادة قراءتها بعُشر الكلفة
		System:   []anthropic.TextBlockParam{{Text: model.Rebrand(system), CacheControl: anthropic.NewCacheControlEphemeralParam()}},
		Messages: msgs,
	})
	if err != nil {
		return "", err
	}
	RecordAIUsage("SECRETARY", s.brain.model, resp.Usage)
	return cleanBriefingText(messageText(resp)), nil
}

var (
	briefHeadRe   = regexp.MustCompile(`(?m)^\s*#{1,6}.*$`)
	briefBulletRe = regexp.MustCompile(`(?m)^\s*(?:[-•*▪●]+|\d+[.)]|[٠-٩]+[.)])\s+`)
	briefBlankRe  = regexp.MustCompile(`\n{3,}`)
)

// cleanBriefingText يشيل أي عنوان أو علامة قائمة فلتت من الموديل.
func cleanBriefingText(s string) string {
	s = briefHeadRe.ReplaceAllString(s, "")
	s = briefBulletRe.ReplaceAllString(s, "")
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
	s = briefBlankRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// ── الصوت ──

// BriefingChunk مقطع صوت واحد بالترتيب.
type BriefingChunk struct {
	N       int    `json:"n"`
	Section int    `json:"section"`
	Text    string `json:"text"`
	// Seconds تقدير مدة المقطع (للشريط قبل ما ينزل الصوت)
	Seconds float64 `json:"seconds"`
}

// BriefingSpeech يقطّع الملخص لمقاطع صوت (≤ ٧٠٠ حرف) على حدود الجمل، وكل قسم يبدي بعنوانه.
// نفس الملخص = نفس المقاطع دايماً، فالصوت المحفوظ يرجع يشتغل.
func BriefingSpeech(b *repository.SecretaryBriefing) []BriefingChunk {
	var out []BriefingChunk
	secs := b.SectionList()
	for i, sec := range secs {
		intro := "القسم " + arOrdinal(i+1) + ": " + strings.TrimSpace(sec.Title) + "."
		if i == 0 && strings.TrimSpace(b.Title) != "" {
			intro = strings.TrimSpace(b.Title) + ".\n" + intro
		}
		for _, part := range SplitSpeech(intro+"\n"+sec.Text, briefingChunkRunes) {
			out = append(out, BriefingChunk{N: len(out), Section: i, Text: part,
				Seconds: math.Round(float64(countWords(part))*60/BriefingWPM*10) / 10})
		}
	}
	return out
}
