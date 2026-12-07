package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"alamani/internal/apps/agents/llm"
	"alamani/internal/platform/clock"
)

// ═══ بوابة الخصوصية والسقف (AI-PORT ٤.٥) — المكان الوحيد اللي يطلع منه أي شي لمزوّد خارجي ═══
// 1. المدخل محدد: نص التعليمات والسؤال + أشخاص معروفين + حقول بأسماء + مرفقات.
// 2. حقل اسمه بالقائمة السودة (راتب، صورة، توقيع، هاتف، هوية، عنوان، كلمة سر، مفتاح…) = رفض كامل.
// 3. أي مرفق (صورة، صوت، ملف) = رفض — حتى لكمال. والصورة المضمنة بالنص (data:image) هم.
// 4. ذكر راتب أو مبلغ راتب بالنص = رفض. التلفونات تتبدّل «هاتف».
// 5. الأسماء (المعروفة + كل أسماء الموظفين الفعالين) تتبدّل «موظف#n» / «زبون#n» وترجع بالرد بالسيرفر بس.
//    كمال بس يعبر الأسماء، وبشرطين: sees_names بملفه (القاعدة تمنعه لغيره) + قرار المالك (kamal_names).
// 6. السقف قبل الطلب (الوكيل اليومي والشهري، والكل اليومي والشهري) ويا حجز الكلفة المتوقعة، والكلفة الحقيقية بعده.
// كل محاولة تنكتب بـagent_usage — المرفوض بسببه بس، **مو بمحتواه**.

type Person struct {
	Name     string
	Customer bool
}

type Field struct {
	Key   string
	Value string
}

type Attachment struct {
	Kind string // image · audio · file
	Name string
}

type Input struct {
	Purpose     string // رمز قصير: chat · summary · exam…
	System      string
	Ask         string
	People      []Person
	Fields      []Field
	Attachments []Attachment
	MaxOut      int
}

type Answer struct {
	Text   string  `json:"text"`
	USD    float64 `json:"usd"`
	Masked int     `json:"masked"`
}

// ErrPrivacy البوابة رفضت قبل ما يطلع شي.
type ErrPrivacy struct{ Why string }

func (e ErrPrivacy) Error() string { return "الخصوصية: " + e.Why }

// ErrBudget السقف خلص — الميزة ترجع لقواعدها (الدرجة ٠).
type ErrBudget struct{ Why string }

func (e ErrBudget) Error() string { return "السقف: " + e.Why }

// ErrStopped الوكيل أو الكل موقوف.
var ErrStopped = errors.New("الوكيل موقوف")

// blocked أسماء الحقول الممنوعة (تنقارن بعد التصغير وشيل _ و- والفراغ).
var blocked = []string{
	"salary", "wage", "pay", "bonus", "allowance", "advance", "deduction", "fine",
	"photo", "image", "picture", "selfie", "avatar", "signature", "voice", "audio",
	"phone", "mobile", "whatsapp", "nationalid", "idnumber", "passport", "address", "location",
	"password", "token", "secret", "apikey", "otp",
	"راتب", "رواتب", "اجر", "أجر", "سلفة", "مكافأة", "صورة", "صوره", "توقيع", "بصمة", "هاتف", "تلفون", "موبايل", "هوية", "عنوان", "كلمةالسر",
}

func blockedKey(k string) string {
	n := strings.ToLower(k)
	n = strings.NewReplacer("_", "", "-", "", " ", "", ".", "").Replace(n)
	for _, b := range blocked {
		if strings.Contains(n, b) {
			return b
		}
	}
	return ""
}

var (
	// راتب أو مبلغ راتب: كلمة الراتب وقريبها رقم (لحد 40 حرف)، بالعربي أو الإنگليزي
	salaryRe = regexp.MustCompile(`(?i)(راتب|رواتب|معاش|الاجر|الأجر|salary|salaries|wage|payroll)[^\n]{0,40}?[0-9٠-٩]|[0-9٠-٩][^\n]{0,40}?(راتب|رواتب|معاش|salary|wage)`)
	imageRe  = regexp.MustCompile(`(?i)data:(image|audio|video)/|base64,[A-Za-z0-9+/]{200,}`)
	phoneRe  = regexp.MustCompile(`(\+?964|0)\s?7[0-9]{2}[\s-]?[0-9]{3}[\s-]?[0-9]{4}|٠٧[٠-٩]{9}`)
)

type masker struct {
	names       map[string]string // الاسم ← الرمز
	codes       map[string]string // الرمز ← الاسم
	order       []string          // الأطول أول حتى «علي حسين» ينبدّل قبل «علي»
	staff, cust int
}

func (m *masker) add(name string, customer bool) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < 3 || m.names[name] != "" {
		return
	}
	var code string
	if customer {
		m.cust++
		code = fmt.Sprintf("«زبون#%d»", m.cust)
	} else {
		m.staff++
		code = fmt.Sprintf("«موظف#%d»", m.staff)
	}
	m.names[name], m.codes[code] = code, name
	m.order = append(m.order, name)
}

// apply يبدّل الاسم ككلمة كاملة (مو جزء من كلمة: «علي» ما تنبدّل بـ«عليه»)، ويا حروف الجر الملصوقة (و ب ل ف ك).
func (m *masker) apply(s string) (string, int) {
	sort.SliceStable(m.order, func(i, j int) bool { return utf8.RuneCountInString(m.order[i]) > utf8.RuneCountInString(m.order[j]) })
	n := 0
	for _, name := range m.order {
		var b strings.Builder
		rest := s
		for {
			i := strings.Index(rest, name)
			if i < 0 {
				b.WriteString(rest)
				break
			}
			before, after := rest[:i], rest[i+len(name):]
			if wordStart(before) && !startsLetter(after) {
				b.WriteString(before)
				b.WriteString(m.names[name])
				n++
			} else {
				b.WriteString(rest[:i+len(name)])
			}
			rest = after
		}
		s = b.String()
	}
	return s, n
}

func isLetter(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) }

func startsLetter(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return s != "" && isLetter(r)
}

// wordStart اللي قبل الاسم نهاية كلمة؟ (فاضي، مو حرف، أو حرف جر ملصوق قبله مو حرف)
func wordStart(before string) bool {
	if before == "" {
		return true
	}
	r, size := utf8.DecodeLastRuneInString(before)
	if !isLetter(r) {
		return true
	}
	if !strings.ContainsRune("وبلفك", r) {
		return false
	}
	prev := before[:len(before)-size]
	p, _ := utf8.DecodeLastRuneInString(prev)
	return prev == "" || !isLetter(p)
}

func (m *masker) restore(s string) string {
	for code, name := range m.codes {
		s = strings.ReplaceAll(s, code, name)
	}
	return s
}

type gateAgent struct {
	id, code, model string
	seesNames       bool
	stopped         bool
	daily, monthly  float64
}

// prepare ينظّف المدخل ويبني الطلب اللي يطلع. أي شي ممنوع = ErrPrivacy (بلا ما يطلع شي).
func (s *Service) prepare(ctx context.Context, a gateAgent, kamalNames string, in Input) (llm.Request, *masker, int, error) {
	if len(in.Attachments) > 0 {
		return llm.Request{}, nil, 0, ErrPrivacy{"مرفق (" + in.Attachments[0].Kind + ") — الصور والصوت والملفات ما تطلع لأي ذكاء خارجي"}
	}
	for _, f := range in.Fields {
		if b := blockedKey(f.Key); b != "" {
			return llm.Request{}, nil, 0, ErrPrivacy{"حقل ممنوع «" + f.Key + "»"}
		}
	}
	texts := []string{in.System, in.Ask}
	for _, f := range in.Fields {
		texts = append(texts, f.Key, f.Value)
	}
	for _, t := range texts {
		if imageRe.MatchString(t) {
			return llm.Request{}, nil, 0, ErrPrivacy{"صورة أو صوت مضمّن بالنص"}
		}
		if salaryRe.MatchString(t) {
			return llm.Request{}, nil, 0, ErrPrivacy{"ذكر راتب بالنص"}
		}
	}
	// الأسماء: كمال يعبرها بس بالشرطين، وغيره دائماً تتبدّل
	passStaff := a.code == KamalCode && a.seesNames && (kamalNames == "staff" || kamalNames == "staff_customers")
	passCust := a.code == KamalCode && a.seesNames && kamalNames == "staff_customers"
	m := &masker{names: map[string]string{}, codes: map[string]string{}}
	for _, p := range in.People {
		if (p.Customer && !passCust) || (!p.Customer && !passStaff) {
			m.add(p.Name, p.Customer)
		}
	}
	if !passStaff {
		rows, err := s.DB.QueryContext(ctx, `SELECT display_name FROM accounts WHERE kind = 'staff' AND active`)
		if err != nil {
			return llm.Request{}, nil, 0, err
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return llm.Request{}, nil, 0, err
			}
			m.add(n, false)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return llm.Request{}, nil, 0, err
		}
	}
	masked := 0
	clean := func(t string) string {
		t, n := m.apply(t)
		masked += n
		return phoneRe.ReplaceAllString(t, "«هاتف»")
	}
	ask := clean(in.Ask)
	if len(in.Fields) > 0 {
		var b strings.Builder
		for _, f := range in.Fields {
			b.WriteString("\n- " + clean(f.Key) + ": " + clean(f.Value))
		}
		ask += "\n" + b.String()
	}
	maxOut := in.MaxOut
	if maxOut <= 0 || maxOut > 4000 {
		maxOut = 800
	}
	return llm.Request{Agent: a.code, Model: a.model, System: clean(in.System), Messages: []llm.Message{{Role: "user", Text: ask}}, MaxOut: maxOut}, m, masked, nil
}

var purposeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// Ask الوكيل يسأل المزوّد عبر البوابة: الإيقاف ← الخصوصية ← السقف (ويا حجز الكلفة) ← الطلب ← الكلفة الحقيقية.
func (s *Service) Ask(ctx context.Context, agentID string, in Input) (Answer, error) {
	if !purposeRe.MatchString(in.Purpose) {
		in.Purpose = "chat"
	}
	var a gateAgent
	err := s.DB.QueryRowContext(ctx, `SELECT account_id, code, model, sees_names, stopped, daily_usd, monthly_usd FROM agent_profiles WHERE account_id::text = $1`, agentID).
		Scan(&a.id, &a.code, &a.model, &a.seesNames, &a.stopped, &a.daily, &a.monthly)
	if errors.Is(err, sql.ErrNoRows) {
		return Answer{}, errNo
	}
	if err != nil {
		return Answer{}, err
	}
	cfg, err := s.Config(ctx)
	if err != nil {
		return Answer{}, err
	}
	provider := s.Provider
	if provider == nil {
		provider = llm.Off{}
	}
	logRefused := func(outcome, note string) error {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO agent_usage (agent_id, at, day, purpose, provider, model, outcome, note) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			a.id, s.now(), s.today(), in.Purpose, provider.Name(), a.model, outcome, note)
		return err
	}
	if cfg.Stopped || a.stopped {
		if err := logRefused("refused_stopped", "موقوف"); err != nil {
			return Answer{}, err
		}
		return Answer{}, ErrStopped
	}
	req, m, masked, err := s.prepare(ctx, a, cfg.KamalNames, in)
	var pe ErrPrivacy
	if errors.As(err, &pe) {
		if lerr := logRefused("refused_privacy", pe.Why); lerr != nil {
			return Answer{}, lerr
		}
		return Answer{}, err
	}
	if err != nil {
		return Answer{}, err
	}
	// الكلفة المتوقعة: الدخول تقريباً حرفين للتوكن، والخروج بأقصاه
	chars := utf8.RuneCountInString(req.System)
	for _, msg := range req.Messages {
		chars += utf8.RuneCountInString(msg.Text)
	}
	estimate := llm.Cost(a.model, chars/2+100, req.MaxOut)
	usageID, why, err := s.reserve(ctx, a, cfg, in.Purpose, provider.Name(), estimate)
	if err != nil {
		return Answer{}, err
	}
	if why != "" {
		return Answer{}, ErrBudget{why}
	}
	resp, err := provider.Complete(ctx, req)
	if err != nil {
		// المزوّد يمكن حسب: الحجز يبقى كلفة (الأحوط للسقف)
		if _, uerr := s.DB.ExecContext(ctx, `UPDATE agent_usage SET outcome = 'failed', note = $2 WHERE id = $1`, usageID, "فشل المزوّد"); uerr != nil {
			return Answer{}, uerr
		}
		return Answer{}, err
	}
	cost := llm.Cost(a.model, resp.TokensIn, resp.TokensOut)
	if _, err := s.DB.ExecContext(ctx, `UPDATE agent_usage SET outcome = 'ok', tokens_in = $2, tokens_out = $3, usd = $4 WHERE id = $1`, usageID, resp.TokensIn, resp.TokensOut, cost); err != nil {
		return Answer{}, err
	}
	return Answer{Text: m.restore(resp.Text), USD: cost, Masked: masked}, nil
}

// reserve يقفل الصرف، يفحص السقوف الأربعة ويا الكلفة المتوقعة، ويحجزها بسطر «ينتظر» — طلبين سوا ما يعبرون السقف.
func (s *Service) reserve(ctx context.Context, a gateAgent, cfg Config, purpose, provider string, estimate float64) (int64, string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:budget'))`); err != nil {
		return 0, "", err
	}
	var agentDay, agentMonth, allDay, allMonth float64
	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(sum(usd) FILTER (WHERE agent_id = $1 AND day = $2), 0), COALESCE(sum(usd) FILTER (WHERE agent_id = $1), 0),
		COALESCE(sum(usd) FILTER (WHERE day = $2), 0), COALESCE(sum(usd), 0)
		FROM agent_usage WHERE day >= $3`, a.id, s.today(), s.monthStart()).Scan(&agentDay, &agentMonth, &allDay, &allMonth); err != nil {
		return 0, "", err
	}
	why := ""
	switch {
	case agentDay+estimate > a.daily:
		why = fmt.Sprintf("سقف الوكيل اليومي %.2f$ (صرف %.4f$)", a.daily, agentDay)
	case agentMonth+estimate > a.monthly:
		why = fmt.Sprintf("سقف الوكيل الشهري %.2f$ (صرف %.4f$)", a.monthly, agentMonth)
	case allDay+estimate > cfg.DailyUSD:
		why = fmt.Sprintf("سقف الكل اليومي %.2f$ (صرف %.4f$)", cfg.DailyUSD, allDay)
	case allMonth+estimate > cfg.MonthlyUSD:
		why = fmt.Sprintf("سقف الكل الشهري %.2f$ (صرف %.4f$)", cfg.MonthlyUSD, allMonth)
	}
	if why != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_usage (agent_id, at, day, purpose, provider, model, outcome, note) VALUES ($1, $2, $3, $4, $5, $6, 'refused_budget', $7)`,
			a.id, s.now(), s.today(), purpose, provider, a.model, why); err != nil {
			return 0, "", err
		}
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM agent_profiles WHERE account_id = $1`, a.id).Scan(&name); err != nil {
			return 0, "", err
		}
		// مرة باليوم لكل وكيل: السقف يوقف ويبلّغ، والميزة ترجع لقواعدها
		if err := notifyOwners(ctx, tx, "💸 "+name+" وصل السقف — "+why, "agents:budget:"+a.id+":"+clock.Format(s.today()), true); err != nil {
			return 0, "", err
		}
		return 0, why, tx.Commit()
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO agent_usage (agent_id, at, day, purpose, provider, model, usd, outcome) VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending') RETURNING id`,
		a.id, s.now(), s.today(), purpose, provider, a.model, estimate).Scan(&id); err != nil {
		return 0, "", err
	}
	return id, "", tx.Commit()
}
