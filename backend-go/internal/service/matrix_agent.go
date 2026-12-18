package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/model"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/jmoiron/sqlx"
)

// ═══ ماتركس الوكيل — هايكو هو العقل (قرار (ع) 10-10) ═══
//
// «أريد هايكو هو الي يشتغل كلشي: يفحص بعينه ويحكم». قبل، الكود يجمع ملخص
// ثابت وهايكو يصيغه بس. هسه هايكو ياخذ «أدوات» (عيون على النظام) ويقرر
// بنفسه شنو يفحص وبأي ترتيب، وبعدين يحكم.
//
// السياج يبقى بالكود ولا ينكسر:
//   - الأسماء ما تطلع: كل اسم موظف يتبدّل بـ«موظف#n» قبل ما يوصل النموذج،
//     ويرجع بالخادم. أسماء الزبائن ما تدخل الأدوات أصلاً.
//   - المرحلة الأولى: أدوات قراءة بس — ما يكتب ولا يغيّر شي.
//   - حد خطوات وحد توكنات وعدّاد كلفة؛ وبلا مفتاح يرجع المحرّك القديم.

const (
	agentMaxSteps  = 12
	agentMaxTokens = 1200
	// ويا التفكير: التوكنات تشمل التفكير، فنوسّع حتى ما ينقص الجواب
	agentThinkMaxTokens = 6000
	agentTimeout        = 60 * time.Second
)

// agentLLM واجهة النموذج — حتى الاختبار يركّب نموذجاً وهمياً.
type agentLLM interface {
	New(ctx context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error)
}

type anthropicLLM struct{ c *anthropic.Client }

func (a anthropicLLM) New(ctx context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error) {
	return a.c.Messages.New(ctx, p)
}

// Stream مثل New بس يبث الأحداث أول بأول ويرجّع الرسالة الكاملة بالآخر.
func (a anthropicLLM) Stream(ctx context.Context, p anthropic.MessageNewParams, on func(anthropic.MessageStreamEventUnion)) (*anthropic.Message, error) {
	s := a.c.Messages.NewStreaming(ctx, p)
	defer s.Close()
	msg := anthropic.Message{}
	for s.Next() {
		e := s.Current()
		if err := msg.Accumulate(e); err != nil {
			return nil, err
		}
		on(e)
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return &msg, nil
}

// agentStreamer نموذج يكدر يبث (الحقيقي). الوهمي بالاختبار ما يحتاجه.
type agentStreamer interface {
	Stream(ctx context.Context, p anthropic.MessageNewParams, on func(anthropic.MessageStreamEventUnion)) (*anthropic.Message, error)
}

// AgentEvent حدث يطلع للواجهة وهو يشتغل (دازاي 10-28: «اريد يطلع ثينكينك بلنكليزي»).
//   - thinking: قطعة تفكير تنضاف لما قبلها
//   - tool: اسم الأداة الي بدى يفتش بيها
//   - text: الجواب لحد هسه (كامل، يتبدّل كل مرة)
type AgentEvent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Name string `json:"name,omitempty"`
}

// llmStep خطوة وحدة ويا النموذج: بث (تفكير + نص) إذا ممكن، وإلا طلب عادي.
// إذا الموديل رفض التفكير، يطفّيه (*think=false) ويعيد الخطوة بدونه.
// show يرجّع الأسماء الحقيقية للي يطلع للمستخدم.
func llmStep(ctx context.Context, llm agentLLM, p *anthropic.MessageNewParams, canStream bool, think *bool,
	emit func(AgentEvent), show func(string) string) (*anthropic.Message, error) {
	streamer, ok := llm.(agentStreamer)
	if !canStream || !ok {
		return llm.New(ctx, *p)
	}
	base := p.MaxTokens
	if *think {
		if p.MaxTokens < agentThinkMaxTokens {
			p.MaxTokens = agentThinkMaxTokens
		}
		p.Thinking = anthropic.ThinkingConfigParamUnion{OfAdaptive: &anthropic.ThinkingConfigAdaptiveParam{Display: anthropic.ThinkingConfigAdaptiveDisplaySummarized}}
	}
	var stepText strings.Builder
	on := func(e anthropic.MessageStreamEventUnion) {
		d, ok := e.AsAny().(anthropic.ContentBlockDeltaEvent)
		if !ok {
			return
		}
		switch x := d.Delta.AsAny().(type) {
		case anthropic.TextDelta:
			stepText.WriteString(x.Text)
			emit(AgentEvent{Type: "text", Text: show(stepText.String())})
		case anthropic.ThinkingDelta:
			emit(AgentEvent{Type: "thinking", Text: show(x.Thinking)})
		}
	}
	resp, err := streamer.Stream(ctx, *p, on)
	if err != nil && *think {
		// الموديل ما يقبل التفكير؟ نكمل بدونه بدل ما نفشل
		log.Printf("ai stream: thinking off (%v)", err)
		*think = false
		p.Thinking = anthropic.ThinkingConfigParamUnion{}
		p.MaxTokens = base
		stepText.Reset()
		resp, err = streamer.Stream(ctx, *p, on)
	}
	return resp, err
}

// ChatOpts خيارات المحادثة الحية: موديل غير الافتراضي، وبث الأحداث، والتفكير.
type ChatOpts struct {
	// Ctx سياق الطلب — إذا المستخدم وكّف البث، ينقطع نداء الموديل (فارغ = Background)
	Ctx   context.Context
	Model string
	Think bool
	Emit  func(AgentEvent)
	// AllowTool يفلتر أدوات الوكيل حسب صلاحيات المستخدم (دازاي 10-29) — nil = كلها
	AllowTool func(name string) bool
	// DryTool (امتحان الوكلاء 11-06): أداة يرجّع لها true تنسجل بالخطوات بس ما تتنفّذ —
	// حتى الامتحان على بيانات برود ما يكتب شي. وبلا قياس أدوات (AgentToolStat).
	DryTool func(name string) bool
	// Actor الموظف الي طلب — ينسجل ويا أفعال الوكيل (فكرة ٦). فارغ = خلفية/نظام.
	Actor string
	// ExtraTools أدوات خاصة بهالطلب (مثل my_stats للمستخدم نفسه)
	ExtraTools []agentTool
	// ── (ع 12-17) «اريد ماتركس يصير محترف بلجواب ماريد ردود غبيه» ──
	// المحادثة الحية ياخذ مجال أوسع من شغل الخلفية: الحد القديم (١٢٠٠ توكن ويا التفكير ٦٠٠٠)
	// چان يقص الجواب أو يخنق التفكير، فيطلع رد ناقص أو سطحي. الصفر = قيم الخلفية القديمة.
	MaxTokens int           // سقف توكنات الخطوة (يشمل التفكير)
	MaxSteps  int           // سقف خطوات الأدوات
	Timeout   time.Duration // مهلة التشغيلة كلها
	// Effort عمق التفكير (low…max) — فارغ = افتراضي الموديل. موديل ما يقبله = يرجع بلاه.
	Effort string
	// Markdown يبقي ** والقوائم والجداول — شاشة المحادثة تعرضها مرتبة.
	Markdown bool
	// SystemTail الجزء المتغيّر من التعليمات (منو يحاچي، الوقت، ذاكرة المحادثة) — ينحط بعد
	// الجزء الثابت حتى كاش التعليمات يمسك الثابت لكل الناس.
	SystemTail string
	// CacheTurns كاش تلقائي لآخر الرسائل — كل خطوة أدوات تعيد نفس المحادثة، فتنقرا من الكاش.
	CacheTurns bool
	// WebLinks (ع 12-18) أداة open_link: تفتح الروابط الي دزّها المستخدم (link_tool.go). المحادثة الحية بس،
	// والصلاحية تمر بـAllowTool (matrixToolAccess) ومفتاح المالك ai_web_links.
	WebLinks bool
}

// agentTool أداة: وصف + مخطط مدخلات + تنفيذ يرجّع نصاً (بالأسماء الحقيقية —
// الإخفاء يصير مركزياً بالحلقة، حتى ما تنسى أداة تخفي).
type agentTool struct {
	Name  string
	Desc  string
	Props map[string]any
	Req   []string
	Run   func(in map[string]any, names *nameMask) (string, error)
	// MaxOut حد مخرجات الأداة بالحروف (صفر = ٦٠٠٠). open_link ياخذ أكثر حتى التقرير يكون على الصفحة كاملة.
	MaxOut int
}

type MatrixAgent struct {
	db    *sqlx.DB
	llm   agentLLM
	model string
	tools []agentTool
	// testNames للاختبار بلا قاعدة (اسم ← معرّف)
	testNames map[string]string
	// plainNames: الأسماء تطلع كما هي — للسكرتير بس (استثناء مكتوب من (ع)
	// 10-22، docs/secretary.md). ماتركس وكل عميل ثاني يبقى يخفي.
	plainNames bool
	// name اسم الوكيل بالقياس (MATRIX/IRIS) — RegisterGrowthTools يحدده. فارغ = بلا قياس.
	name string
	// formulaTools أدوات المعادلات لموظف (دازاي 12-16) — تنبني لكل رسالة حسب صلاحيته (RegisterFormulaTools)
	formulaTools func(userID string, top bool) []agentTool
	// drawingTools أدوات الرسم (ع 12-17) — حسب صلاحية التصميم (RegisterDrawingTools)
	drawingTools func(userID string, top bool, perms []string) []agentTool
	// actions خدمات إجراءات ماتركس بالمحادثة (ع 12-17) — تنربط بـSetActionDeps بعد بناء الأوامر
	actions ActionDeps
}

// ShowNames يطفّي إخفاء الأسماء لهالوكيل — للسكرتير وحده.
func (a *MatrixAgent) ShowNames() { a.plainNames = true }

func NewMatrixAgent(db *sqlx.DB, client *anthropic.Client, model string) *MatrixAgent {
	if model == "" {
		model = "claude-haiku-4-5"
	}
	a := &MatrixAgent{db: db, model: model}
	if client != nil {
		a.llm = anthropicLLM{c: client}
	}
	return a
}

// Enabled الوكيل يشتغل؟ (مفتاح موجود + مفتاح الكلفة مفتوح)
func (a *MatrixAgent) Enabled(feature string) bool {
	return a != nil && a.llm != nil && AIFeatureOn(feature)
}

func (a *MatrixAgent) AddTool(t agentTool) { a.tools = append(a.tools, t) }

// ── إخفاء الأسماء ──

// nameMask يبدّل أسماء الموظفين برموز ثابتة طول التشغيلة.
type nameMask struct {
	plain bool     // ما يخفي (السكرتير) — Resolve يبقى يشتغل
	names []string // مرتّبة الأطول أولاً
	ids   map[string]string
	tag   map[string]int // اسم ← رقم
	order []string       // رقم-1 ← اسم
}

func (a *MatrixAgent) newMask() *nameMask {
	m := &nameMask{ids: map[string]string{}, tag: map[string]int{}, plain: a.plainNames}
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if a.db != nil {
		errlog.Err(a.db.Select(&rows, `SELECT id, name FROM "Employee" WHERE COALESCE(name, '') <> ''`))
	}
	for n, id := range a.testNames {
		rows = append(rows, struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{id, n})
	}
	for _, r := range rows {
		n := strings.TrimSpace(r.Name)
		if len([]rune(n)) < 2 {
			continue
		}
		if _, dup := m.ids[n]; !dup {
			m.names = append(m.names, n)
		}
		m.ids[n] = r.ID
	}
	sort.SliceStable(m.names, func(i, j int) bool { return len([]rune(m.names[i])) > len([]rune(m.names[j])) })
	return m
}

func (m *nameMask) tagFor(name string) string {
	n, ok := m.tag[name]
	if !ok {
		m.order = append(m.order, name)
		n = len(m.order)
		m.tag[name] = n
	}
	return fmt.Sprintf("موظف#%d", n)
}

// Hide يبدّل كل اسم معروف برمزه.
func (m *nameMask) Hide(text string) string {
	if m.plain {
		return text
	}
	for _, n := range m.names {
		if !strings.Contains(text, n) {
			continue
		}
		if len([]rune(n)) >= 4 {
			text = strings.ReplaceAll(text, n, m.tagFor(n))
			continue
		}
		// الاسم القصير (Hr، علي) ينبدّل بس إذا كلمة كاملة — مو جزء من كلمة ثانية
		re := regexp.MustCompile(`(^|[^\p{L}])` + regexp.QuoteMeta(n) + `($|[^\p{L}])`)
		text = re.ReplaceAllStringFunc(text, func(s string) string {
			return strings.Replace(s, n, m.tagFor(n), 1)
		})
	}
	return text
}

// HasName بالنص اسم موظف؟ يشتغل حتى بوضع السكرتير (الأسماء تظهر إله) — للي يطلع
// لمزوّد ثاني (مثل الصور التصورية) لأن الاستثناء للسكرتير وحده مو لغيره.
func (m *nameMask) HasName(text string) bool {
	if m == nil {
		return false
	}
	c := *m
	c.plain, c.tag, c.order = false, map[string]int{}, nil
	return c.Hide(text) != text
}

var agentTagRe = regexp.MustCompile(`موظف#(\d+)`)

var speechOrdinals = []string{"الأول", "الثاني", "الثالث", "الرابع", "الخامس", "السادس", "السابع", "الثامن", "التاسع", "العاشر"}

// SpeechSafe (ع 12-17) النص الي يروح لمزوّد الصوت بلا أسماء موظفين: ماتركس مو مستثنى من
// قاعدة «الاسم ما يروح لذكاء خارجي» (السكرتير وحده مستثنى). الاسم يتبدّل بـ«الزميل» (وإذا
// أكثر من واحد «الزميل الأول/الثاني»)، والاسم الحقيقي يبقى مكتوب بالشاشة.
func (a *MatrixAgent) SpeechSafe(text string) string {
	if a == nil || a.plainNames {
		return text
	}
	m := a.newMask()
	hidden := m.Hide(text)
	if len(m.order) == 0 {
		return text
	}
	return agentTagRe.ReplaceAllStringFunc(hidden, func(s string) string {
		var n int
		fmt.Sscanf(strings.TrimPrefix(s, "موظف#"), "%d", &n)
		if len(m.order) == 1 || n < 1 || n > len(speechOrdinals) {
			return "الزميل"
		}
		return "الزميل " + speechOrdinals[n-1]
	})
}

// Show يرجّع الأسماء الحقيقية بجواب النموذج.
func (m *nameMask) Show(text string) string {
	if m.plain {
		return text
	}
	return agentTagRe.ReplaceAllStringFunc(text, func(s string) string {
		var n int
		fmt.Sscanf(strings.TrimPrefix(s, "موظف#"), "%d", &n)
		if n >= 1 && n <= len(m.order) {
			return m.order[n-1]
		}
		return s
	})
}

// Resolve رمز أو اسم ← معرّف الموظف (للأدوات الي تاخذ «منو»).
func (m *nameMask) Resolve(ref string) (string, string) {
	ref = strings.TrimSpace(ref)
	if sm := agentTagRe.FindStringSubmatch(ref); sm != nil {
		var n int
		fmt.Sscanf(sm[1], "%d", &n)
		if n >= 1 && n <= len(m.order) {
			name := m.order[n-1]
			return m.ids[name], name
		}
	}
	if id, ok := m.ids[ref]; ok {
		return id, ref
	}
	for _, n := range m.names {
		if strings.Contains(n, ref) || strings.Contains(ref, n) {
			return m.ids[n], n
		}
	}
	return "", ""
}

// ── الحلقة ──

// AgentRun نتيجة تشغيلة: الجواب (بالأسماء الحقيقية) + الأدوات الي استعملها.
type AgentRun struct {
	Answer string   `json:"answer"`
	Steps  []string `json:"steps"`
}

var ErrAgentOff = errors.New("الوكيل مطفي")

// Run يشغّل الوكيل على طلب: هايكو يقرر الأدوات، والكود ينفذ ويخفي ويرجّع.
func (a *MatrixAgent) Run(feature, system, task string) (*AgentRun, error) {
	return a.Chat(feature, system, nil, task)
}

// ChatTurn رسالة سابقة بمحادثة (USER أو ASSISTANT) — بالأسماء الحقيقية.
type AgentTurn struct {
	Role string
	Text string
}

// AgentImage صورة مرفقة بالرسالة الحالية (سكرين من النظام) — قرار (ع) 10-11:
// الصورة تروح لهايكو بالدردشة، استثناء من قاعدة الأسماء.
type AgentImage struct {
	MediaType string // image/png | image/jpeg | image/webp
	Data      string // base64 بلا بادئة data:
}

// Chat محادثة: التاريخ + الرسالة الجديدة، وهايكو يرد ويفتح أدواته إذا يحتاج.
func (a *MatrixAgent) Chat(feature, system string, history []AgentTurn, message string) (*AgentRun, error) {
	return a.ChatWith(feature, system, history, message, nil)
}

// ChatWith مثل Chat ويا صورة اختيارية للرسالة الحالية.
func (a *MatrixAgent) ChatWith(feature, system string, history []AgentTurn, message string, img *AgentImage) (*AgentRun, error) {
	return a.ChatStream(feature, system, history, message, img, ChatOpts{})
}

// ChatStream مثل ChatWith ويا بث حي (تفكير، أدوات، الجواب كلمة كلمة).
func (a *MatrixAgent) ChatStream(feature, system string, history []AgentTurn, message string, img *AgentImage, opts ChatOpts) (*AgentRun, error) {
	if !a.Enabled(feature) {
		return nil, ErrAgentOff
	}
	mask := a.newMask()
	tools := make([]anthropic.ToolUnionParam, 0, len(a.tools))
	byName := map[string]agentTool{}
	// الأدوات الإضافية (مثل نسخة محصورة من query_data) تبدّل العامة بنفس الاسم
	override := map[string]bool{}
	for _, t := range opts.ExtraTools {
		override[t.Name] = true
	}
	all := make([]agentTool, 0, len(a.tools)+len(opts.ExtraTools))
	for _, t := range a.tools {
		if !override[t.Name] {
			all = append(all, t)
		}
	}
	all = append(all, opts.ExtraTools...)
	// 🌐 الروابط المسموحة = الي كتبها المستخدم (هالرسالة ورسائله القديمة) + روابط الصفحات الي تنفتح
	var links *linkSession
	if opts.WebLinks && WebLinksOn() && (opts.AllowTool == nil || opts.AllowTool(linkToolName)) {
		texts := []string{message}
		for _, t := range history {
			if t.Role != "ASSISTANT" {
				texts = append(texts, t.Text)
			}
		}
		links = newLinkSession(texts...)
		all = append(all, links.tool())
	}
	for _, t := range all {
		if opts.AllowTool != nil && !opts.AllowTool(t.Name) {
			continue
		}
		byName[t.Name] = t
		props := t.Props
		if props == nil {
			props = map[string]any{}
		}
		tools = append(tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name: t.Name, Description: anthropic.String(t.Desc),
			InputSchema: anthropic.ToolInputSchemaParam{Properties: props, Required: t.Req},
		}})
	}
	if len(tools) > 0 {
		tools[len(tools)-1].OfTool.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	msgs := []anthropic.MessageParam{}
	for _, t := range history {
		if strings.TrimSpace(t.Text) == "" {
			continue
		}
		block := anthropic.NewTextBlock(mask.Hide(t.Text))
		if t.Role == "ASSISTANT" {
			msgs = append(msgs, anthropic.NewAssistantMessage(block))
		} else {
			msgs = append(msgs, anthropic.NewUserMessage(block))
		}
	}
	cur := []anthropic.ContentBlockParamUnion{}
	if img != nil && img.Data != "" {
		cur = append(cur, anthropic.NewImageBlockBase64(img.MediaType, img.Data))
	}
	cur = append(cur, anthropic.NewTextBlock(mask.Hide(message)))
	msgs = append(msgs, anthropic.NewUserMessage(cur...))
	// الـsystem بيه دروس المالك (ممكن بيها أسماء) — ينخفى هو هم
	system = mask.Hide(system)
	sys := []anthropic.TextBlockParam{{Text: model.Rebrand(system), CacheControl: anthropic.NewCacheControlEphemeralParam()}}
	if tail := strings.TrimSpace(opts.SystemTail); tail != "" {
		sys = append(sys, anthropic.TextBlockParam{Text: model.Rebrand(mask.Hide(tail))})
	}
	parent := opts.Ctx
	if parent == nil {
		parent = context.Background()
	}
	timeout, maxSteps, maxTokens := agentTimeout, agentMaxSteps, int64(agentMaxTokens)
	if opts.Timeout > 0 {
		timeout = opts.Timeout
	}
	if opts.MaxSteps > 0 {
		maxSteps = opts.MaxSteps
	}
	if opts.MaxTokens > 0 {
		maxTokens = int64(opts.MaxTokens)
	}
	effort := opts.Effort
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	run := &AgentRun{}
	modelName := a.model
	if opts.Model != "" {
		modelName = opts.Model
	}
	canStream := opts.Emit != nil
	think := opts.Think && canStream
	emit := func(e AgentEvent) {
		if opts.Emit != nil {
			opts.Emit(e)
		}
	}
	for step := 0; step < maxSteps; step++ {
		p := anthropic.MessageNewParams{
			Model: anthropic.Model(modelName), MaxTokens: maxTokens,
			System: sys, Messages: msgs, Tools: tools,
		}
		if opts.CacheTurns {
			p.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		if effort != "" {
			p.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(effort)}
		}
		resp, err := llmStep(ctx, a.llm, &p, canStream, &think, emit, mask.Show)
		if err != nil && effort != "" && ctx.Err() == nil {
			// موديل قديم ما يقبل effort؟ نكمل بلاه بدل ما نفشل
			log.Printf("ai chat: effort off (%v)", err)
			effort = ""
			p.OutputConfig = anthropic.OutputConfigParam{}
			resp, err = llmStep(ctx, a.llm, &p, canStream, &think, emit, mask.Show)
		}
		if err != nil {
			return nil, err
		}
		RecordAIUsage(feature, modelName, resp.Usage)
		msgs = append(msgs, resp.ToParam())
		var results []anthropic.ContentBlockParamUnion
		var text strings.Builder
		for _, block := range resp.Content {
			switch b := block.AsAny().(type) {
			case anthropic.TextBlock:
				text.WriteString(b.Text)
			case anthropic.ToolUseBlock:
				emit(AgentEvent{Type: "tool", Name: b.Name})
				var out string
				var isErr bool
				switch {
				case opts.DryTool != nil && opts.DryTool(b.Name):
					out = "(امتحان: الأداة انطلبت وما تنفّذت — كمّل جوابك على هالأساس)"
				case links.Blocks(b.Name):
					// (ع 12-18) قرا محتوى من رابط بهالرسالة — الإجراءات تنتظر تأكيد برسالة جديدة
					out, isErr = linkLockedMsg, true
					a.logAction(b.Name, opts.Actor, string(b.Input), out, isErr, mask)
				default:
					out, isErr = a.callTool(byName, b, mask, opts.DryTool == nil)
					a.logAction(b.Name, opts.Actor, string(b.Input), out, isErr, mask)
				}
				run.Steps = append(run.Steps, b.Name)
				results = append(results, toolResultWith(b.ID, out, isErr, links.TakeDoc(b.Name)))
			}
		}
		if len(results) == 0 || resp.StopReason != anthropic.StopReasonToolUse {
			answer := mask.Show(strings.TrimSpace(text.String()))
			if resp.StopReason == anthropic.StopReasonRefusal && answer == "" {
				answer = "ما أگدر أساعد بهذا الطلب. إذا تقصد شي يخص شغل الشركة، وضّحه أكثر وأكمل وياك."
			}
			if resp.StopReason == anthropic.StopReasonMaxTokens && answer != "" {
				answer += "\n…(الجواب طويل وانقص — اطلب «كمّل» حتى أكمله)"
			}
			if !opts.Markdown {
				answer = stripMarkdown(answer)
			}
			run.Answer = answer
			return run, nil
		}
		msgs = append(msgs, anthropic.NewUserMessage(results...))
	}
	return nil, fmt.Errorf("الوكيل وصل حد الخطوات (%d) بلا جواب", maxSteps)
}

// logAction يسجّل أي أداة مو بقائمة القراءة بـAgentActionLog (فكرة ٦) — المدخلات والنتيجة
// مخفية الأسماء ومقصوصة. فشل السجل ما يوقف الوكيل.
func (a *MatrixAgent) logAction(tool, actor, input, out string, failed bool, mask *nameMask) {
	if evalReadTools[tool] {
		return
	}
	name := a.name
	if name == "" {
		name = "MATRIX"
	}
	logAgentAction(a.db, name, tool, actor, mask.Hide(input), out, failed)
}

// agentReadOnly أدوات قراءة بس — ما تنسجل بسجل الأفعال (كل وكيل).
var agentReadOnly = map[string]bool{"find_booking": true, "booking_timeline": true, "list_reminders": true, "my_notes": true,
	"pending_decisions": true, "price_lookup": true, "today_facts": true, "whoami": true, "attendance_now": true,
	"catalog_products": true, "my_quotations": true, "assignable_people": true, "my_tasks": true}

// logAgentAction يكتب سطر بـAgentActionLog (فكرة ٦). المدخلات لازم تجي مخفية الأسماء من الوكيل
// الي يخفي (ماتركس)؛ كمال يشتغل بالأسماء داخلياً والسجل داخلي (ما يطلع للذكاء).
func logAgentAction(db *sqlx.DB, agent, tool, actor, input, out string, failed bool) {
	if db == nil || agentReadOnly[tool] {
		return
	}
	cut := func(s string, n int) string {
		if r := []rune(s); len(r) > n {
			return string(r[:n]) + "…"
		}
		return s
	}
	_, _ = db.Exec(`INSERT INTO "AgentActionLog" (agent, tool, "actorId", input, result, failed) VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6)`,
		agent, tool, actor, cut(input, 500), cut(out, 500), failed)
}

// callTool ينفذ أداة ويرجّع مخرجاتها مخفية الأسماء ومقصوصة.
func (a *MatrixAgent) callTool(byName map[string]agentTool, b anthropic.ToolUseBlock, mask *nameMask, record bool) (string, bool) {
	t, ok := byName[b.Name]
	if !ok {
		return "أداة غير معروفة: " + b.Name, true
	}
	in := map[string]any{}
	if len(b.Input) > 0 {
		_ = json.Unmarshal(b.Input, &in)
	}
	start := time.Now()
	out, err := t.Run(in, mask)
	if record {
		RecordToolStat(a.db, a.name, b.Name, time.Since(start), err)
	}
	if err != nil {
		log.Printf("matrix agent tool %s: %v", b.Name, err)
		return "تعذر: " + err.Error(), true
	}
	out = mask.Hide(out)
	return capToolOut(out, t.MaxOut), false
}

// capToolOut يقص مخرجات الأداة (الافتراضي ٦٠٠٠ حرف، أو MaxOut الأداة).
func capToolOut(out string, max int) string {
	if max <= 0 {
		max = 6000
	}
	if r := []rune(out); len(r) > max {
		return string(r[:max]) + "\n…(انقص)"
	}
	return out
}

func strArg(in map[string]any, k string) string {
	if v, ok := in[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// Remember يحدّث ذاكرة محادثة ماتركس (ملخص + رسائل جديدة).
func (a *MatrixAgent) Remember(feature, prev string, turns []AgentTurn) (string, error) {
	if !a.Enabled(feature) {
		return "", ErrAgentOff
	}
	return Remember(context.Background(), a.llm, a.model, feature, prev, turns)
}

// stripMarkdown يشيل ** و## الي ينساها النموذج — الشاشة تعرض نص خام.
func stripMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimLeft(l, "#")
		if len(lines[i]) != len(l) {
			lines[i] = strings.TrimSpace(lines[i])
		}
	}
	return strings.Join(lines, "\n")
}
