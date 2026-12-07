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
	// راتب أو مبلغ راتب: كلمة الراتب وقريبها رقم (لحد 40 حرف)، بالعربي أو الإنگليزي.
	// مراجعة الهجوم 12-07: ويا الأجور والسلف والغرامات والمكافآت (فلوس شخص بعينه)، والأرقام الهندية والفارسية
	salaryRe = regexp.MustCompile(`(?i)(` + moneyWords + `)[^\n]{0,40}?[0-9٠-٩۰-۹]|[0-9٠-٩۰-۹][^\n]{0,40}?(` + moneyWords + `)`)
	// صورة أو صوت مضمّن، أو كتلة base64 طويلة بلا بادئة (ملف ملصوق)
	imageRe = regexp.MustCompile(`(?i)data:(image|audio|video)/|base64,[A-Za-z0-9+/]{200,}|[A-Za-z0-9+/]{400,}={0,2}`)
	// مراجعة الهجوم 12-07 (الجولة ٢): ويا النقطة والشارطة والأقواس بين المجاميع («0770.123.4567»، «(0770) 123-4567»)
	phoneRe = regexp.MustCompile(`(\+?\(?964\)?|\(?0)[\s.\-]?\(?7[0-9]{2}\)?[\s.\-]?[0-9]{3}[\s.\-]?[0-9]{4}|[٠۰]\s?[٧۷][٠-٩۰-۹]{2}[\s.\-]?[٠-٩۰-۹]{3}[\s.\-]?[٠-٩۰-۹]{4}`)
	// رابط أو مسار ملف صورة/صوت/فيديو، أو ملف خاص من تطبيق الملفات = رفض (المزوّد ممكن يجيبه، والملف الخاص ما يطلع)
	mediaRe = regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp|heic|heif|bmp|tiff?|svg|mp3|m4a|aac|ogg|oga|opus|wav|amr|mp4|mov|webm|3gp|pdf)\b|/api/v1/files/|blob:`)
	// أي رقم طويل (8 مراتب فما فوگ، ويا فراغ أو شارطة بين المجاميع): هوية، جواز، بطاقة، حساب، تلفون أرضي
	longNumRe = regexp.MustCompile(`[0-9٠-٩۰-۹](?: ?[0-9٠-٩۰-۹]){7,}`)
	emailRe   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
)

// moneyWords كلمات فلوس الشخص (بلا «اجر» لحالها: تمسك «إجراء» و«تاجر»).
// الجولة ٢: ويا «يقبض/قبضه» و«مستحقاته» و«أجرة» وبالإنگليزي «earns/income».
const moneyWords = `راتب|رواتب|معاش|الاجر|الأجر|اجره|أجره|اجرته|أجرته|اجور|أجور|اجرة|أجرة|سلفة|سلفه|غرامة|غرامه|مكافأة|مكافاة|مكافئة|يقبض|قبضه|مستحقاته|مستحقاتها|salary|salaries|wage|payroll|payslip|paycheck|earns|income`

// nameStop أجزاء أسماء مشتركة ما تنبدّل لحالها (تنبدّل بس ضمن الاسم الكامل).
var nameStop = map[string]bool{"عبد": true, "الله": true, "اله": true, "ابو": true, "ام": true, "بن": true, "بنت": true, "ال": true, "الدين": true, "الرحمن": true}

// normName يوحّد الكتابة للمقارنة بس: أ إ آ ← ا، ة ← ه، ى ← ي، بلا تشكيل ولا تطويل ولا فراغات زايدة.
// («اسراء» تنمسك حتى لو الاسم بالقاعدة «إسراء»)
func normName(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case unicode.Is(unicode.Mn, r) || r == 'ـ':
			continue
		case unicode.IsSpace(r):
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		switch r {
		case 'أ', 'إ', 'آ', 'ٱ':
			r = 'ا'
		case 'ة':
			r = 'ه'
		case 'ى':
			r = 'ي'
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// masker يبدّل الأسماء ككلمات كاملة (مو جزء من كلمة: «علي» ما تنبدّل بـ«عليه»)، ويا حروف الجر الملصوقة (و ب ل ف ك).
// المقارنة بالكلمات (مو بحث نصي لكل اسم) حتى آلاف الأسماء (كل الزبائن) ما تبطّي الطلب.
type masker struct {
	names       map[string]string // الاسم الموحّد ← الرمز
	codes       map[string]string // الرمز ← الاسم مثل ما انكتب
	users       map[string]string // اسم الدخول (صغير) ← رمز صاحبه
	userRe      *regexp.Regexp
	maxWords    int
	staff, cust int
}

func newMasker() *masker {
	return &masker{names: map[string]string{}, codes: map[string]string{}, users: map[string]string{}}
}

// addUser اسم دخول الموظف (مراجعة الهجوم 12-07 الجولة ٢: «ali.hassan» اسم شخص باللاتيني) — ياخذ رمز صاحبه.
func (m *masker) addUser(username, name string) {
	u := strings.ToLower(strings.TrimSpace(username))
	if utf8.RuneCountInString(u) < 3 || m.users[u] != "" {
		return
	}
	code := m.names[normName(name)]
	if code == "" {
		m.staff++
		code = fmt.Sprintf("«موظف#%d»", m.staff)
		m.codes[code] = strings.TrimSpace(name)
	}
	m.users[u] = code
}

// compileUsers يبني نمط أسماء الدخول (الأطول أول، وحدود: مو جزء من اسم دخول أطول أو إيميل).
func (m *masker) compileUsers() {
	if len(m.users) == 0 {
		return
	}
	us := make([]string, 0, len(m.users))
	for u := range m.users {
		us = append(us, regexp.QuoteMeta(u))
	}
	sort.Slice(us, func(i, j int) bool { return len(us[i]) > len(us[j]) })
	m.userRe = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9._@-])(` + strings.Join(us, "|") + `)([^A-Za-z0-9_@-]|$)`)
}

func (m *masker) applyUsers(s string) (string, int) {
	if m.userRe == nil {
		return s, 0
	}
	n := 0
	// مرتين: الحد الأخير يتاكل، فاسمين ورا بعض بفراغ واحد يحتاجون عبرة ثانية
	for i := 0; i < 2; i++ {
		s = m.userRe.ReplaceAllStringFunc(s, func(x string) string {
			sm := m.userRe.FindStringSubmatch(x)
			n++
			return sm[1] + m.users[strings.ToLower(sm[2])] + sm[3]
		})
	}
	return s, n
}

func (m *masker) put(name string, customer bool) {
	key := normName(name)
	if utf8.RuneCountInString(key) < 2 || m.names[key] != "" {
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
	m.names[key], m.codes[code] = code, strings.TrimSpace(name)
	if n := len(strings.Fields(key)); n > m.maxWords {
		m.maxWords = n
	}
}

// add الاسم الكامل، وللموظف كل جزء منه (3 حروف فما فوگ) لحاله — «سارة» وحدها تكشف «سارة الموسوي» بشركة صغيرة.
func (m *masker) add(name string, customer bool) {
	m.put(name, customer)
	if customer {
		return
	}
	for _, part := range strings.Fields(name) {
		if p := normName(part); utf8.RuneCountInString(p) >= 3 && !nameStop[p] {
			m.put(part, false)
		}
	}
}

type mtok struct {
	s    string
	word bool
}

func tokenize(s string) []mtok {
	var out []mtok
	start, word := 0, false
	for i, r := range s {
		w := isLetter(r)
		if i > start && w != word {
			out = append(out, mtok{s[start:i], word})
			start = i
		}
		word = w
	}
	if start < len(s) {
		out = append(out, mtok{s[start:], word})
	}
	return out
}

func (m *masker) apply(s string) (string, int) {
	if len(m.names) == 0 {
		return s, 0
	}
	toks := tokenize(s)
	var b strings.Builder
	n := 0
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if !t.word {
			b.WriteString(t.s)
			continue
		}
		// أطول اسم أول: «علي حسين» قبل «علي». الكلمات بيناتها فراغ بس.
		words, ends := []string{}, []int{}
		for j := i; j < len(toks) && len(words) < m.maxWords; j += 2 {
			if !toks[j].word {
				break
			}
			words, ends = append(words, toks[j].s), append(ends, j)
			if j+1 >= len(toks) || strings.TrimSpace(toks[j+1].s) != "" || strings.ContainsRune(toks[j+1].s, '\n') {
				break
			}
		}
		done := false
		for k := len(words); k > 0 && !done; k-- {
			key := normName(strings.Join(words[:k], " "))
			prefix := ""
			code := m.names[key]
			if code == "" {
				// حرف جر ملصوق بأول الكلمة: «وسارة»، «لعلي»
				r, size := utf8.DecodeRuneInString(words[0])
				if strings.ContainsRune("وبلفك", r) && utf8.RuneCountInString(words[0]) > 2 {
					if c := m.names[normName(strings.Join(append([]string{words[0][size:]}, words[1:k]...), " "))]; c != "" {
						code, prefix = c, words[0][:size]
					}
				}
			}
			if code != "" {
				b.WriteString(prefix + code)
				n++
				i = ends[k-1]
				done = true
			}
		}
		if !done {
			b.WriteString(t.s)
		}
	}
	return b.String(), n
}

func isLetter(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || r == 'ـ' }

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

// loadNames يحمّل الأسماء من القاعدة: كل الموظفين (حتى اللي تركوا — اسمه يبقى اسم شخص) ويا أسمائهم الكاملة
// بالملف، وكل الزبائن (الاسم واسم المسؤول للشركات). مراجعة الهجوم 12-07: چانت الفعالين بس، وأسماء الزبائن
// تطلع إذا المتصل ما مرّرها بـPeople.
func (s *Service) loadNames(ctx context.Context, m *masker, staff, customers bool) error {
	var qs []string
	if staff {
		// أسماء الدخول ويا أسمائهم (الحساب الموقوف هم)
		rows, err := s.DB.QueryContext(ctx, `SELECT username, display_name FROM accounts WHERE kind = 'staff' AND username IS NOT NULL`)
		if err != nil {
			return err
		}
		type un struct{ u, n string }
		var us []un
		for rows.Next() {
			var x un
			if err := rows.Scan(&x.u, &x.n); err != nil {
				rows.Close()
				return err
			}
			us = append(us, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		defer func() {
			for _, x := range us {
				m.addUser(x.u, x.n)
			}
			m.compileUsers()
		}()
		qs = append(qs, `SELECT display_name, false FROM accounts WHERE kind = 'staff'`,
			`SELECT p.full_name, false FROM profiles p JOIN accounts a ON a.id = p.account_id WHERE a.kind = 'staff'`)
	}
	if customers {
		qs = append(qs, `SELECT name, true FROM customers`, `SELECT contact_name, true FROM customers WHERE contact_name IS NOT NULL`)
	}
	for _, q := range qs {
		rows, err := s.DB.QueryContext(ctx, q)
		if err != nil {
			return err
		}
		for rows.Next() {
			var n string
			var cust bool
			if err := rows.Scan(&n, &cust); err != nil {
				rows.Close()
				return err
			}
			m.add(n, cust)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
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
			return llm.Request{}, nil, 0, ErrPrivacy{"صورة أو صوت أو ملف مضمّن بالنص"}
		}
		if mediaRe.MatchString(t) {
			return llm.Request{}, nil, 0, ErrPrivacy{"رابط صورة أو صوت أو ملف"}
		}
		if salaryRe.MatchString(t) {
			return llm.Request{}, nil, 0, ErrPrivacy{"ذكر راتب أو فلوس شخص بالنص"}
		}
	}
	// الأسماء: كمال يعبرها بس بالشرطين، وغيره دائماً تتبدّل
	passStaff := a.code == KamalCode && a.seesNames && (kamalNames == "staff" || kamalNames == "staff_customers")
	passCust := a.code == KamalCode && a.seesNames && kamalNames == "staff_customers"
	m := newMasker()
	// المعروفين بالطلب أول (أرقامهم صغيرة وثابتة)، بعدين كل الأسماء من القاعدة
	for _, p := range in.People {
		if (p.Customer && !passCust) || (!p.Customer && !passStaff) {
			m.add(p.Name, p.Customer)
		}
	}
	if err := s.loadNames(ctx, m, !passStaff, !passCust); err != nil {
		return llm.Request{}, nil, 0, err
	}
	masked := 0
	clean := func(t string) string {
		t = emailRe.ReplaceAllString(t, "«بريد»") // الإيميل قبل أسماء الدخول (بيه اسم الدخول أحياناً)
		t, u := m.applyUsers(t)
		t, n := m.apply(t)
		masked += n + u
		t = phoneRe.ReplaceAllString(t, "«هاتف»")
		return longNumRe.ReplaceAllString(t, "«رقم»")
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
	// الكلفة المتوقعة **بأقصاها** حتى الحجز يغطي الطلب كله والسقف ما ينعبر (مراجعة الهجوم 12-07: چانت
	// «حرفين للتوكن» والعربي يطلع توكن أكثر من هيچ): التوكن ما يصير أقل من بايت، فالدخول ≤ عدد البايتات
	// (ويا 64 لغلاف الرسالة)، والخروج بأقصاه.
	bytes := len(req.System)
	for _, msg := range req.Messages {
		bytes += len(msg.Text)
	}
	estimate := llm.Cost(a.model, bytes+64, req.MaxOut)
	usageID, why, err := s.reserve(ctx, a, cfg, in.Purpose, provider.Name(), estimate)
	if err != nil { // ويا ErrStopped: انوقف بين الفحص الأول والحجز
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
	// زر الإيقاف مرة ثانية تحت القفل (مراجعة الهجوم 12-07): الإيقاف اللي صار بعد الفحص الأول وقبل الحجز
	// ما يعبر طلب. FOR SHARE يستنى أي إيقاف ماشي هسه.
	var allStopped, agentStopped bool
	if err := tx.QueryRowContext(ctx, `SELECT c.stopped, p.stopped FROM agent_config c, agent_profiles p WHERE p.account_id = $1 FOR SHARE`, a.id).Scan(&allStopped, &agentStopped); err != nil {
		return 0, "", err
	}
	if allStopped || agentStopped {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_usage (agent_id, at, day, purpose, provider, model, outcome, note) VALUES ($1, $2, $3, $4, $5, $6, 'refused_stopped', 'موقوف')`,
			a.id, s.now(), s.today(), purpose, provider, a.model); err != nil {
			return 0, "", err
		}
		if err := tx.Commit(); err != nil {
			return 0, "", err
		}
		return 0, "", ErrStopped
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
