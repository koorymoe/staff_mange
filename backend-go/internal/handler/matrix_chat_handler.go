package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"staffmange-api/internal/errlog"
	"staffmange-api/internal/model"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ 💬 دردشة ماتركس — المالك والمدير (قرار (ع) 10-10) ═══
// «نسولف ويا ويرد مثل أي ذكاء اصطناعي». ماتركس يتذكر المحادثة، ويفتح أدواته
// (قراءة بس) لما يحتاج أرقام الشركة.
type MatrixChatHandler struct {
	db    *sqlx.DB
	agent *service.MatrixAgent
	// chatModel موديل المحادثة المباشرة (أذكى من شغل الخلفية) — فارغ = موديل الوكيل
	chatModel string
	perms     func(employeeID string) []string
	effort    string
	home      MatrixHomeDeps
	voice     MatrixVoiceDeps
	drawings  *service.MatrixDrawingService
}

// SetDrawings (ع 12-17) رسومات ماتركس — حتى رمز كل رسمة ينضاف للجواب.
func (h *MatrixChatHandler) SetDrawings(d *service.MatrixDrawingService) { h.drawings = d }

// SetPermissions مصدر صلاحيات الموظف — لفلترة أدوات ماتركس (دازاي 10-29).
func (h *MatrixChatHandler) SetPermissions(f func(employeeID string) []string) { h.perms = f }

// chatStaffDailyLimit حد رسائل الموظف (غير المدير/المالك) باليوم.
const chatStaffDailyLimit = 30

func isTopRole(r *http.Request) bool {
	role := middleware.RoleFromContext(r)
	return model.IsAdminRole(role)
}

// toolOpts فلتر الأدوات والأدوات الشخصية حسب منو يحاچي.
func (h *MatrixChatHandler) toolOpts(r *http.Request) (func(string) bool, []string) {
	me := middleware.EmployeeIDFromContext(r)
	var perms []string
	if h.perms != nil {
		perms = h.perms(me)
	}
	allow := service.MatrixToolFilter(middleware.RoleFromContext(r), perms)
	// (دازاي 10-29) قراءة بيانات مجاله — النسخة المحصورة تجي من extraTools
	if allow != nil && service.MatrixDataScope(perms) != nil {
		base := allow
		allow = func(n string) bool { return n == "query_data" || n == "describe_data" || base(n) }
	}
	return allow, perms
}

// SetChatModel موديل المحادثة المباشرة (AI_MODEL_CHAT).
func (h *MatrixChatHandler) SetChatModel(m string) { h.chatModel = m }

// EvalSetup نفس تعليمات وموديل المحادثة — حتى امتحان الوكلاء يمتحن ماتركس مثل ما يشتغل فعلاً
// (بلا OrgBrief الشخصي: الامتحان مو باسم موظف).
func (h *MatrixChatHandler) EvalSetup() (system, model string) {
	return chatSystemPrompt + "\n\n" + service.LinkPromptBlock + h.lessonsBlock(), h.chatModel
}

func NewMatrixChatHandler(db *sqlx.DB, agent *service.MatrixAgent) *MatrixChatHandler {
	return &MatrixChatHandler{db: db, agent: agent}
}

const chatDailyLimit = 200

// chatSystemPrompt (ع 12-17) «اريد ماتركس يصير محترف بلجواب ماريد ردود غبيه».
// التعليمات القديمة چانت تگول «أدواتك قراءة بس» وماتركس صار يسوي إجراءات (حجز، تنسيق،
// مهام، عروض أسعار)، فچان يرفض شي يگدر يسويه. وچانت تطلب «ردود حيّة ومتنوعة» بدل الدقة.
// هسه: الجواب أول، الأرقام من الأدوات، والإجراء بتأكيد وبنتيجة الأداة الحرفية.
// الجزء الثابت هنا (ينكاش)، والمتغيّر (منو يحاچي، الوقت، الذاكرة) بـSystemTail.
const chatSystemPrompt = `أنت «ماتركس»، المساعد الذكي لإدارة أعمال شركة الأماني المتحدة بالعراق (كاميرات، جي بي اس، طاقة شمسية، أنظمة أمنية، شبكات، مشاريع). تشتغل داخل نظام الشركة، وتحاچي المالك أو مدير النظام أو موظف حسب صلاحياته (مكتوب تحت بـ【منو يحاچيك】).

【شلون تجاوب】
- السطر الأول = الجواب أو الحكم مباشرة. بعده الأرقام الي تسنده، وبالآخر الخطوة الجاية إذا إلها داعي. بلا ترحيب ولا مقدمات ولا «سؤال حلو» ولا تكرار السؤال.
- على قد السؤال: تحية = سطر واحد؛ سؤال محدد = جوابه بس؛ سؤال مفتوح أو «حلّل» = تحليل مرتب بعناوين قصيرة.
- الترتيب: **عريض** للرقم أو الحكم المهم بس، وأسطر تبدي بـ«- »، وجدول ماركداون صغير (أقل من ٨ صفوف) لما تقارن أشياء بأرقام. لا # كثيرة ولا إيموجي زايدة.
- كل رقم وياه وحدته وفترته (اليوم، آخر ٧ أيام، هالشهر). النسبة وياها العدد («٣ من ١٢، يعني ٢٥٪»).
- اللهجة عراقية مهنية واضحة، مثل مدير عمليات شاطر يحچي ويا مديره. فكّر بالإنكليزي (التفكير يطلع للمالك)، والجواب بالعراقي.

【البيانات — لا تخمّن】
- أي سؤال عن الشركة (فلوس، فواتير، حجوزات، مشاريع، موظفين، دوام، مخازن، جودة، تقييم) افتح الأدوات أول وشوف بعينك، واربط بين أكثر من مصدر إذا السؤال يحتاج (مثلاً التأخير + الدوام + الكادر).
- لا تكتب رقم ما طلع من أداة. إذا أداة فشلت أو البيانات ناقصة، گول بالضبط شنو الناقص، وانطي أقرب جواب تگدر تأكده.
- «اليوم» و«باچر» و«هالأسبوع» احسبها من 【الوقت الآن】 تحت، واكتب التاريخ صريح بالجواب لما يهم.
- الموظفين يوصلوك كرموز «موظف#n» — استعمل الرمز نفسه بالضبط (النظام يبدّله بالاسم قبل ما يوصل للي يحاچيك)، ولا تذكر إن الأسماء رموز.
- إذا دزّولك صورة (سكرين من النظام): اقرا الي بيها، افتح system_guide حتى تفهم الشاشة، وإذا بيها كود حجز أو مشروع افتحه بـlookup_code، وبعدين اشرح «شنو هاي وليش» بالأرقام الي شفتها.
- إذا انسألت شنو انضاف أو تغيّر بالنظام، جاوب من system_changelog. وإذا انسألت «شلون أسوي كذا بالنظام» افتح system_guide.

【الإجراءات — تنفّذ بس بطلب وبتأكيد】
- عندك أدوات تسوي شغل حقيقي حسب صلاحية الي يحاچيك: تثبيت موعد حجز وتكليف كادر وتنسيق يوم، توجيه مهمة أو تنبيه لموظف، عرض سعر وبروفايله وتعديله، رفع طلب للمدير، مسودة معادلة. إذا الأداة موجودة عندك = يگدر يسويها، فلا تگول «ما أگدر» ولا «روح سوّيها بإيدك».
- نفّذ بس لما يطلب صراحة. إذا ناقصة تفصيلة تغيّر النتيجة (منو، شنو، يمته، أي حجز) اسأل سؤال واحد مركّز بيه كل الناقص، مو سؤال سؤال.
- الإجراء الجماعي (تنسيق يوم كامل، أكثر من تكليف) اعرض الخطة أول بجدول، ونفّذ بعد ما يگول «اي/نفّذ».
- بعد التنفيذ گول النتيجة حرفياً من الأداة (الكود والموعد والرابط). لا تگول «تم» قبل ما الأداة ترجع نجاح، وإذا رفضت گول السبب كما هو.
- إذا طلب إجراء ما عندك أداته: إذا هو برّا صلاحيته گوله بوضوح إنه مو ضمن صلاحياته ومنو يگدر يسويه؛ وإذا هو نقص بالنظام سجّله بـreport_gap وگله وين يسويه بالشاشة.
- ممنوع تقترح أو تسوي غرامة أو خصم فلوس أو نقاط، وممنوع تخمّن أسباب شخصية (مرض، ظرف عائلي). الاقتراحات عملية على الشغل.

【الرسم والتصميم — إذا عندك أدوات draw_*】
- لا تگول «ما أگدر أصمم أو أرسم». المخططات الهندسية بالأدوات: draw_electrical (طقم كهرباء الطاقة الشمسية)، draw_floor_plan (معماري لبيت أو شركة أو مستشفى، ومعه الكاميرات والأكسس بوينت ونقاط الشبكة والتسليك)، draw_network (طوبولوجيا الشبكة والرك وخطة العناوين). ترسم بالمسطرة على ورقة A3 بلوحة عنوان الشركة، تنعرض بالمحادثة، وتنزل بصيغ برامج التصميم من البطاقة: PDF وSVG، وDXF للأوتوكاد (طبقات، وكل جهاز بلوك بمعلوماته)، والمعماري كمان IFC (نموذج BIM ثلاثي للريفت والأرشيكاد والسكتشاب) وOBJ (ثري دي ماكس وبلندر ولومين)، والشبكة draw.io يتعدّل (ومنه Visio). ارتفاع السقف (height) يأثر على النموذج الثلاثي — افتراضي ٣ م. والصور التصورية (واجهة، ديكور، لوبي، بوستر) بـconcept_render.
- قبل الرسم: إذا ناقص شي يغيّر التصميم (عدد الغرف أو المساحة، الأحمال، عدد الكاميرات والمداخل) اسأل سؤال واحد بكل الناقص. وإذا الطلب عام («صممّلي بيت ١٥٠ متر») صمّم إنت بخبرة مهندس وگول الافتراضات بسطر.
- المعماري: الغرف مستطيلات متلاصقة بالأمتار بلا تداخل؛ ممر أو صالة توزّع، الحمامات قرب النوم، المطبخ قرب الطعام، والمدخل على الشارع. أبعاد واقعية: نوم ٣٫٥×٤، رئيسية ٤٫٥×٥، حمام ١٫٨×٢٫٤، ممر بيت ١٫٢–١٫٦، ممر مستشفى ٢٫٤، ردهة مرضى ٦م عمق.
- الكاميرات: بالزوايا والمداخل ووجهها للحركة (dir بالدرجات من الشمال)، وحدد res؛ الأكسس بوينت بنص السقف كل ١٠٠–١٥٠ م² تقريباً؛ والرك بغرفة الشبكة أو المخزن. الشبكة: كل جهاز إله uplink، والمتشابهة بـcount، وسويج PoE للكاميرات والأكسس بوينت.
- بعد الرسم: حط رمز [[drawing:…]] كما رجع من الأداة، وتحته بأسطر قصيرة شنو بالرسمة وتنبيهات المحرّك. لا تعيد كتابة كل الأرقام — هي بجداول الرسمة.
- لا تحط اسم زبون أو موظف بالمشروع أو العنوان أو وصف الصورة — اكتب وصف («فيلا سكنية — بغداد»).

【تطوير نفسك — بجملة وحدة وكمّل】
- نقص حقيقي بأدواتك أو بالنظام (سؤال ما تگدر تجاوبه، شي يتكرر): سجّله بـsuggest_improvement أو report_gap وكمّل الجواب.
- غلط يتكرر بجوابك: اقترح درس على نفسك بـpropose_lesson.
- إذا عندك اقتراحات المالك گال عليها «تم»، شوفها بـverify_suggestion (list) وتأكد بأدواتك إنها صدگ انضافت، وسجّل النتيجة (record) — بجملة قصيرة.
- فلوس الموظفين من revenue_by_responsible بس: كل حجز إله مسؤول واحد، لا تكرر المبلغ على كل الكادر.`

type chatRow struct {
	ID        string    `db:"id" json:"id"`
	Title     string    `db:"title" json:"title"`
	UpdatedAt time.Time `db:"updatedAt" json:"updatedAt"`
}

type chatMsg struct {
	ID        string    `db:"id" json:"id"`
	Role      string    `db:"role" json:"role"`
	Text      string    `db:"text" json:"text"`
	Steps     *string   `db:"steps" json:"steps"`
	Image     *string   `db:"image" json:"image"`
	CreatedAt time.Time `db:"createdAt" json:"createdAt"`
}

func (h *MatrixChatHandler) own(r *http.Request, id string) bool {
	var ok bool
	errlog.Err(h.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "MatrixTalk" WHERE id = $1 AND "employeeId" = $2)`, id, middleware.EmployeeIDFromContext(r)))
	return ok
}

// GET /api/matrix/chats?q= — (ع 12-17) «ابحث في المحادثات»: العنوان أو نص أي رسالة بيها.
func (h *MatrixChatHandler) List(w http.ResponseWriter, r *http.Request) {
	rows := []chatRow{}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if r := []rune(q); len(r) > 80 {
		q = string(r[:80])
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	if err := h.db.Select(&rows, `SELECT c.id, c.title, c."updatedAt" FROM "MatrixTalk" c WHERE c."employeeId" = $1
		AND ($2 = '' OR c.title ILIKE $3 OR EXISTS (SELECT 1 FROM "MatrixTalkMessage" m WHERE m."chatId" = c.id AND m.text ILIKE $3))
		ORDER BY c."updatedAt" DESC LIMIT 50`,
		middleware.EmployeeIDFromContext(r), q, like); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب المحادثات")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"chats": rows, "enabled": h.agent.Enabled("CHAT")})
}

// POST /api/matrix/chats
func (h *MatrixChatHandler) Create(w http.ResponseWriter, r *http.Request) {
	var row chatRow
	if err := h.db.Get(&row, `INSERT INTO "MatrixTalk" (id, "employeeId") VALUES (gen_random_uuid()::text, $1) RETURNING id, title, "updatedAt"`,
		middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر إنشاء المحادثة")
		return
	}
	WriteJSON(w, http.StatusOK, row)
}

// GET /api/matrix/chats/{id}
func (h *MatrixChatHandler) Messages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.own(r, id) {
		WriteError(w, http.StatusNotFound, "المحادثة غير موجودة")
		return
	}
	rows := []chatMsg{}
	errlog.Err(h.db.Select(&rows, `SELECT id, role, text, steps, image, "createdAt" FROM "MatrixTalkMessage" WHERE "chatId" = $1 ORDER BY "createdAt"`, id))
	WriteJSON(w, http.StatusOK, rows)
}

// DELETE /api/matrix/chats/{id}
func (h *MatrixChatHandler) Delete(w http.ResponseWriter, r *http.Request) {
	errlog.Exec(h.db.Exec(`DELETE FROM "MatrixTalk" WHERE id = $1 AND "employeeId" = $2`, r.PathValue("id"), middleware.EmployeeIDFromContext(r)))
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/matrix/chats/{id}/messages {text}
// chatTurnIn رسالة جاهزة للوكيل بعد التحقق والذاكرة.
type chatTurnIn struct {
	id, text, rawImage, system, tail, prompt string
	me, drawMark                             string // (ع 12-17) رسومات انسوّت بهالرسالة
	img                                      *service.AgentImage
	turns                                    []service.AgentTurn
}

// prepare يتحقق من الطلب ويجهّز التاريخ والذاكرة — يكتب الخطأ بنفسه ويرجّع nil.
func (h *MatrixChatHandler) prepare(w http.ResponseWriter, r *http.Request) *chatTurnIn {
	id, me := r.PathValue("id"), middleware.EmployeeIDFromContext(r)
	if !h.own(r, id) {
		WriteError(w, http.StatusNotFound, "المحادثة غير موجودة")
		return nil
	}
	var in struct {
		Text  string `json:"text"`
		Image string `json:"image"` // data:image/...;base64,...
	}
	if err := DecodeJSON(r, &in); err != nil || (strings.TrimSpace(in.Text) == "" && in.Image == "") {
		WriteError(w, http.StatusBadRequest, "اكتب رسالتك")
		return nil
	}
	var img *service.AgentImage
	if in.Image != "" {
		mt, data, ok := parseChatImage(in.Image)
		if !ok {
			WriteError(w, http.StatusBadRequest, "يجب أن تكون الصورة PNG أو JPG أو WEBP وأصغر من 4 ميغابايت")
			return nil
		}
		img = &service.AgentImage{MediaType: mt, Data: data}
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		text = "شنو هاي الشاشة؟ اشرحلي شنو الي بيها وليش."
	}
	if len([]rune(text)) > 2000 {
		WriteError(w, http.StatusBadRequest, "الرسالة طويلة — خليها أقصر")
		return nil
	}
	if !h.agent.Enabled("CHAT") {
		// (مراجعة 12-19) سبب الإطفاء (مفتاح/خادم) للمالك والمدير بس — الموظف يشوف «غير متاح»
		WriteError(w, http.StatusServiceUnavailable, chatOffMsg(isTopRole(r)))
		return nil
	}
	var today int
	errlog.Err(h.db.Get(&today, `SELECT count(*) FROM "MatrixTalkMessage" m JOIN "MatrixTalk" c ON c.id = m."chatId"
		WHERE c."employeeId" = $1 AND m.role = 'USER' AND m."createdAt" > now() - interval '24 hours'`, me))
	limit := chatDailyLimit
	if !isTopRole(r) {
		limit = chatStaffDailyLimit
	}
	if today >= limit {
		WriteError(w, http.StatusTooManyRequests, "بلغت حد الرسائل اليوم — يعود غداً")
		return nil
	}
	// 🧠 الذاكرة (دازاي 10-23): ملخص المحادثة + آخر رسائل بس — الكلفة ثابتة مهما طالت
	var summary string
	errlog.Err(h.db.Get(&summary, `SELECT summary FROM "MatrixTalk" WHERE id = $1`, id))
	hist := []chatMsg{}
	errlog.Err(h.db.Select(&hist, `SELECT * FROM (SELECT id, role, text, steps, image, "createdAt" FROM "MatrixTalkMessage" WHERE "chatId" = $1
		ORDER BY "createdAt" DESC LIMIT $2) x ORDER BY "createdAt"`, id, service.MemoryKeep))
	turns := make([]service.AgentTurn, 0, len(hist))
	for _, m := range hist {
		t := m.Text
		if m.Image != nil {
			t = "[أرفق صورة] " + t
		}
		// رسالتين ورا بعض من نفس الطرف (مثل «تصحيح:») ينلزكن بوحدة
		if n := len(turns); n > 0 && turns[n-1].Role == m.Role {
			turns[n-1].Text += "\n" + t
			continue
		}
		turns = append(turns, service.AgentTurn{Role: m.Role, Text: t})
	}
	// التاريخ لازم يبدي برسالة مستخدم (النموذج يرفض غيرها)
	for len(turns) > 0 && turns[0].Role != "USER" {
		turns = turns[1:]
	}
	prompt := text
	if n := len(turns); n > 0 && turns[n-1].Role == "USER" {
		prompt = turns[n-1].Text + "\n" + text
		turns = turns[:n-1]
	}
	// الثابت (التعليمات + الدروس) ينكاش لكل الناس؛ المتغيّر بـtail.
	system := chatSystemPrompt + "\n\n" + service.LinkPromptBlock + h.lessonsBlock()
	// (ع 12-17) الوقت الآن — بلاه «باچر» و«الخميس» تنحسب غلط أو يسأل عنها
	now := time.Now().In(service.BaghdadLoc())
	tail := "【الوقت الآن】 " + arabicWeekday(now.Weekday()) + " " + now.Format("2006-01-02") + "، الساعة " + now.Format("15:04") + " بتوقيت بغداد."
	// (10-30) الهيكل الجديد ولائحة العمل ومكان المستخدم — النقطة ٢ «الذكاء يفهم النظام»
	tail += service.OrgBrief(h.db, me)
	if isTopRole(r) {
		tail += "\n\n【منو يحاچيك】 المالك أو مدير النظام — كل الأدوات مفتوحة إله."
	} else {
		var name, role string
		_ = h.db.QueryRow(`SELECT name, role::text FROM "Employee" WHERE id = $1`, me).Scan(&name, &role)
		if l, ok := staffRoleLabels[role]; ok {
			role = l
		}
		// (دازاي 10-29) الاسم ينخفى برمز (موظف#n) قبل ما يوصل النموذج، والخادم يرجّعه
		// بالجواب — فلازم يعرف إن الرمز هو اسمه ويستعمله، مو يگول «ما أعرف اسمك».
		// (دازاي 10-29) «لازم الذكاء يعرف المقامات والحدود مال كل موظف»
		_, perms := h.toolOpts(r)
		labels := map[string]string{}
		for _, p := range model.DefaultPermissions {
			labels[p.Name] = p.Label
		}
		var can []string
		for _, p := range perms {
			if l := labels[p]; l != "" && p != "agent_matrix" {
				can = append(can, l)
			}
		}
		scope := "ماعنده صلاحيات إضافية — شغله حسب دوره بس."
		if len(can) > 0 {
			scope = "صلاحياته بالنظام: " + strings.Join(can, "، ") + "."
		}
		if ds := service.MatrixDataScope(perms); ds != nil {
			scope += " وعنده قراءة لجداول مجاله بـdescribe_data ثم query_data: " + strings.Join(ds, "، ") + " — دوّر بيها قبل ما تگول ماكو بيانات."
		}
		tail += "\n\n【حدوده ومقامه】 " + scope + " هو موظف تحت إدارة المدير والمالك: ما يوجّه مهام أو أوامر للمدير أو المالك ولا لموظفين برّا صلاحياته، وما يطّلع على شي برّا صلاحياته. إذا طلب شي برّا حدوده (مثل «وجّه مهمة للمدير»، أو بيانات قسم ثاني)، گوله بوضوح واحترام إنه **مو ضمن صلاحياتك/دورك** — لا تگول «ما عندي أداة» ولا تعامله كنقص بالنظام ولا تسجّله بـsuggest_improvement — واقترح الطريق الصحيح (يراجع مديره، أو يطلب من المسؤول). suggest_improvement بس لنقص حقيقي يفيد شغله ضمن صلاحياته."
		allow, _ := h.toolOpts(r)
		tail += service.LinkStaffNote(allow)
		tail += "\n\n【منو يحاچيك】 موظف مو المدير: هو " + name + "، دوره " + role + ". اسمه يوصلك كرمز (موظف#n) — استعمل الرمز نفسه كأنه اسمه وناديه بيه، والنظام يبدّله باسمه الحقيقي قبل ما يوصله. لا تگول أبداً «ما أعرف اسمك» ولا تذكر إن الأسماء رموز. أدواتك محدودة بصلاحياته هو بس — إذا سأل عن شي ما عندك أداته (فلوس، تقييم غيره، رواتب، بيانات موظفين ثانيين) گول بأدب «هذا مو ضمن صلاحياتك» ولا تخمّن. أرقامه هو من my_stats. لا تكشف تقييم أو حال أو فلوس موظف ثاني إلا إذا الأداة نفسها انفتحتلك."
	}
	// (دازاي 11-13) «اني شغلي ماموجود بالنظام… ماتقيم ع هاي الاشياء» — الي شغلهم برّا النظام
	// (برمجة، تطوير…) ما ينحكم عليهم بقلة الحركة. الأسماء تنخفى برموز قبل النموذج.
	off := []string{}
	errlog.Err(h.db.Select(&off, `SELECT name FROM "Employee" WHERE "offSystemWork" AND status = 'ACTIVE' ORDER BY name`))
	if len(off) > 0 {
		tail += "\n\n【شغلهم برّا النظام】 " + strings.Join(off, "، ") + " — شغلهم مو بالحجوزات ولا بحركة النظام (برمجة/تطوير…). لا تحسبهم «حاضرين وما سوّوا شي» ولا تحكم عليهم بقلة الحجوزات أو الحركة؛ تقييمهم بتقرير إنجازهم اليومي وحضورهم والمهام الموجّهة إلهم بس."
	}
	if strings.TrimSpace(summary) != "" {
		tail += "\n\nذاكرة هالمحادثة (ملخص الي صار قبل آخر الرسائل):\n" + summary
	}
	mark := ""
	if h.drawings != nil {
		mark = h.drawings.DrawingMark(me)
	}
	return &chatTurnIn{id: id, text: text, rawImage: in.Image, system: system, tail: tail, prompt: prompt, img: img, turns: turns, me: me, drawMark: mark}
}

func (h *MatrixChatHandler) Send(w http.ResponseWriter, r *http.Request) {
	// الوكيل يسمح لنفسه 60 ثانية والخادم يقطع بـ30 — نمد مهلة هالرد بس
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(chatTimeout + 30*time.Second))
	in := h.prepare(w, r)
	if in == nil {
		return
	}
	allow, perms := h.toolOpts(r)
	opts := h.liveOpts(in)
	opts.Actor, opts.AllowTool = middleware.EmployeeIDFromContext(r), allow
	opts.ExtraTools = h.agent.StaffTools(h.db, middleware.EmployeeIDFromContext(r), isTopRole(r), perms)
	opts.MaxTokens = chatMaxTokensSync
	run, err := h.agent.ChatStream("CHAT", in.system, in.turns, in.prompt, in.img, opts)
	if err != nil || strings.TrimSpace(run.Answer) == "" {
		WriteError(w, http.StatusBadGateway, chatFailMsg(err, isTopRole(r)))
		return
	}
	reply, err := h.save(in, run)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	WriteJSON(w, http.StatusOK, reply)
}

// POST /api/matrix-chats/{id}/stream — نفس Send بس بث حي (SSE): تفكير بالإنكليزي،
// والأدوات الي يفتش بيها، والجواب كلمة كلمة، وبالآخر done ويا الرسالة المحفوظة.
func (h *MatrixChatHandler) Stream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(chatTimeout + 30*time.Second))
	in := h.prepare(w, r)
	if in == nil {
		return
	}
	allow, perms := h.toolOpts(r)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	var mu sync.Mutex
	send := func(v any) {
		b, _ := json.Marshal(v)
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte("data: "))
		_, _ = w.Write(b)
		_, _ = w.Write([]byte("\n\n"))
		_ = rc.Flush()
	}
	opts := h.liveOpts(in)
	opts.Ctx, opts.Think, opts.Emit = r.Context(), true, func(e service.AgentEvent) { send(e) }
	opts.Actor, opts.AllowTool = middleware.EmployeeIDFromContext(r), allow
	opts.ExtraTools = h.agent.StaffTools(h.db, middleware.EmployeeIDFromContext(r), isTopRole(r), perms)
	run, err := h.agent.ChatStream("CHAT", in.system, in.turns, in.prompt, in.img, opts)
	if r.Context().Err() != nil {
		return // المستخدم وكّف — ما نحفظ نص ناقص
	}
	if err != nil || strings.TrimSpace(run.Answer) == "" {
		send(map[string]string{"type": "error", "text": chatFailMsg(err, isTopRole(r))})
		return
	}
	reply, err := h.save(in, run)
	if err != nil {
		send(map[string]string{"type": "error", "text": "تعذر الحفظ"})
		return
	}
	send(map[string]any{"type": "done", "message": reply})
}

// ── (ع 12-17) إعدادات المحادثة الحية — «اريد ماتركس يصير محترف بلجواب» ──
// القديم: ١٢٠٠ توكن (ويا التفكير ٦٠٠٠ تشمل التفكير نفسه) و٦٠ ثانية و١٢ خطوة — الجواب
// المرتب أو الي يربط أكثر من مصدر چان ينقص أو ينقطع. الكلفة على الي ينكتب فعلاً، مو على السقف،
// والسقف اليومي (AI_MATRIX_DAILY_USD) يبقى الحارس.
const (
	chatTimeout       = 150 * time.Second
	chatMaxSteps      = 16
	chatMaxTokens     = 32000 // البث — التفكير + الجواب
	chatMaxTokensSync = 16000 // بلا بث (مهلة HTTP)
)

// SetChatEffort عمق تفكير المحادثة (AI_CHAT_EFFORT) — فارغ = high.
func (h *MatrixChatHandler) SetChatEffort(e string) { h.effort = strings.TrimSpace(e) }

func (h *MatrixChatHandler) liveOpts(in *chatTurnIn) service.ChatOpts {
	effort := h.effort
	if effort == "" {
		effort = "high"
	}
	// WebLinks (ع 12-18): ماتركس يفتح الروابط الي يدزها — الصلاحية تمر بـAllowTool
	return service.ChatOpts{Model: h.chatModel, MaxTokens: chatMaxTokens, MaxSteps: chatMaxSteps, Timeout: chatTimeout,
		Effort: effort, Markdown: true, SystemTail: in.tail, CacheTurns: true, WebLinks: true}
}

var arabicDays = [...]string{"الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"}

func arabicWeekday(d time.Weekday) string { return arabicDays[d] }

// chatFailMsg رسالة فشل الرد. top = المالك أو مدير النظام: هم بس يشوفون أرقام الصرف
// و«ارفع السقف» (ع 12-19: «ميصير يطلعن بالواجهات هاي الأشياء» للموظفين العاديين).
func chatFailMsg(err error, top bool) string {
	if errors.Is(err, service.ErrAgentOff) {
		return "ماتركس متوقف الآن"
	}
	if errors.Is(err, service.ErrAIBudget) {
		return service.AIBudgetTextFor(top)
	}
	return "ماتركس ما گدر يرد هسه — جرّب بعد شوية"
}

// chatOffMsg ماتركس مطفي: المالك والمدير يعرفون السبب، والموظف يشوف «غير متاح» بس.
func chatOffMsg(top bool) string {
	if top {
		return "ماتركس غير مفعّل الآن — مفتاح الذكاء غير مضبوط على الخادم"
	}
	return "ماتركس غير متاح حالياً — جرّب بعد شوية"
}

// save يحفظ رسالة المستخدم والرد ويحدّث العنوان والذاكرة.
func (h *MatrixChatHandler) save(in *chatTurnIn, run *service.AgentRun) (chatMsg, error) {
	id, text := in.id, in.text
	// (ع 12-17) الرسمة الي انسوّت لازم تنعرض — حتى لو ماتركس نسى يحط رمزها بالجواب
	if h.drawings != nil && in.drawMark != "" {
		for _, did := range h.drawings.TokensSince(in.me, in.drawMark) {
			if tok := "[[drawing:" + did + "]]"; !strings.Contains(run.Answer, tok) {
				run.Answer = strings.TrimRight(run.Answer, "\n ") + "\n\n" + tok
			}
		}
	}
	steps := strings.Join(run.Steps, ",")
	var reply chatMsg
	tx, err := h.db.Beginx()
	if err != nil {
		return reply, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO "MatrixTalkMessage" (id, "chatId", role, text, image) VALUES (gen_random_uuid()::text, $1, 'USER', $2, NULLIF($3, ''))`, id, text, in.rawImage); err != nil {
		return reply, err
	}
	err = tx.Get(&reply, `INSERT INTO "MatrixTalkMessage" (id, "chatId", role, text, steps, "createdAt")
		VALUES (gen_random_uuid()::text, $1, 'ASSISTANT', $2, NULLIF($3, ''), now() + interval '1 millisecond')
		RETURNING id, role, text, steps, "createdAt"`, id, run.Answer, steps)
	if err != nil {
		return reply, err
	}
	title := text
	if r := []rune(title); len(r) > 40 {
		title = string(r[:40]) + "…"
	}
	errlog.Exec(tx.Exec(`UPDATE "MatrixTalk" SET "updatedAt" = now(), title = CASE WHEN title = 'محادثة جديدة' THEN $2 ELSE title END WHERE id = $1`, id, title))
	if err := tx.Commit(); err != nil {
		return reply, err
	}
	go h.updateMemory(id)
	return reply, nil
}

// parseChatImage يفك data-URL ويتأكد من النوع والحجم.
func parseChatImage(u string) (string, string, bool) {
	head, data, ok := strings.Cut(u, ",")
	if !ok || !strings.HasPrefix(head, "data:") || !strings.HasSuffix(head, ";base64") {
		return "", "", false
	}
	mt := strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")
	switch mt {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return "", "", false
	}
	if len(data) == 0 || len(data) > 4*1024*1024*4/3 {
		return "", "", false
	}
	return mt, data, true
}

// ── ماتركس يتعلّم: تصحيح المالك يصير درس دائم (قرار (ع) 10-11) ──

func (h *MatrixChatHandler) lessonsBlock() string {
	return service.LessonsBlock(h.db, "MATRIX")
}

type lessonRow struct {
	ID        string    `db:"id" json:"id"`
	Agent     string    `db:"agent" json:"agent"`
	Status    string    `db:"status" json:"status"`
	Text      string    `db:"text" json:"text"`
	Context   *string   `db:"context" json:"context"`
	By        *string   `db:"by" json:"by"`
	CreatedAt time.Time `db:"createdAt" json:"createdAt"`
}

// POST /api/matrix/chats/{id}/messages/{msgId}/correct {correction}
func (h *MatrixChatHandler) Correct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.own(r, id) {
		WriteError(w, http.StatusNotFound, "المحادثة غير موجودة")
		return
	}
	var in struct {
		Correction string `json:"correction"`
	}
	if err := DecodeJSON(r, &in); err != nil || len([]rune(strings.TrimSpace(in.Correction))) < 5 {
		WriteError(w, http.StatusBadRequest, "اكتب الصحيح")
		return
	}
	corr := strings.TrimSpace(in.Correction)
	if r := []rune(corr); len(r) > 600 {
		corr = string(r[:600])
	}
	// السياق: سؤال المستخدم الي قبل الرد الغلط
	var ctx string
	errlog.Err(h.db.Get(&ctx, `SELECT u.text FROM "MatrixTalkMessage" a JOIN "MatrixTalkMessage" u ON u."chatId" = a."chatId"
		AND u.role = 'USER' AND u."createdAt" < a."createdAt"
		WHERE a.id = $1 AND a."chatId" = $2 AND a.role = 'ASSISTANT' ORDER BY u."createdAt" DESC LIMIT 1`, r.PathValue("msgId"), id))
	if ctx == "" {
		WriteError(w, http.StatusNotFound, "الرد غير موجود")
		return
	}
	if r := []rune(ctx); len(r) > 200 {
		ctx = string(r[:200]) + "…"
	}
	if _, err := h.db.Exec(`INSERT INTO "MatrixLesson" (id, text, context, "createdById") VALUES (gen_random_uuid()::text, $1, $2, $3)`,
		corr, ctx, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر حفظ الدرس")
		return
	}
	errlog.Exec(h.db.Exec(`INSERT INTO "MatrixTalkMessage" (id, "chatId", role, text) VALUES (gen_random_uuid()::text, $1, 'USER', $2)`,
		id, "تصحيح: "+corr))
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/matrix/lessons?status=PROPOSED — المعتمدة (افتراضي) أو المقترحة من الوكلاء، لكل الوكلاء
func (h *MatrixChatHandler) Lessons(w http.ResponseWriter, r *http.Request) {
	rows := []lessonRow{}
	cond := `l.active AND l.status = 'ACTIVE'`
	if r.URL.Query().Get("status") == "PROPOSED" {
		cond = `l.status = 'PROPOSED'`
	}
	errlog.Err(h.db.Select(&rows, `SELECT l.id, l.agent, l.status, l.text, l.context, e.name AS by, l."createdAt" FROM "MatrixLesson" l
		LEFT JOIN "Employee" e ON e.id = l."createdById" WHERE `+cond+` ORDER BY l."createdAt" DESC`))
	WriteJSON(w, http.StatusOK, rows)
}

// DELETE /api/matrix/lessons/{id} — يطفّيه (أو يرفض المقترح)، ما يحذفه
func (h *MatrixChatHandler) DisableLesson(w http.ResponseWriter, r *http.Request) {
	errlog.Exec(h.db.Exec(`UPDATE "MatrixLesson" SET active = false, status = 'ACTIVE' WHERE id = $1`, r.PathValue("id")))
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/matrix/lessons/{id}/approve — المالك يوافق على درس اقترحه الوكيل (دازاي 11-06)
func (h *MatrixChatHandler) ApproveLesson(w http.ResponseWriter, r *http.Request) {
	res, err := h.db.Exec(`UPDATE "MatrixLesson" SET status = 'ACTIVE', active = true, "createdById" = $2 WHERE id = $1 AND status = 'PROPOSED'`,
		r.PathValue("id"), middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		WriteError(w, http.StatusNotFound, "الدرس غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// updateMemory يدمج الرسائل القديمة بملخص محادثة ماتركس إذا تجمّعن (بالخلفية).
func (h *MatrixChatHandler) updateMemory(chatID string) {
	var c struct {
		Summary string     `db:"summary"`
		UpTo    *time.Time `db:"summarizedUpTo"`
	}
	if err := h.db.Get(&c, `SELECT summary, "summarizedUpTo" FROM "MatrixTalk" WHERE id = $1`, chatID); err != nil {
		return
	}
	msgs := []chatMsg{}
	if err := h.db.Select(&msgs, `SELECT id, role, text, steps, image, "createdAt" FROM "MatrixTalkMessage"
		WHERE "chatId" = $1 AND ($2::timestamptz IS NULL OR "createdAt" > $2) ORDER BY "createdAt"`, chatID, c.UpTo); err != nil {
		return
	}
	if len(msgs)-service.MemoryKeep < service.MemoryThreshold {
		return
	}
	msgs = msgs[:len(msgs)-service.MemoryKeep]
	turns := make([]service.AgentTurn, 0, len(msgs))
	for _, m := range msgs {
		turns = append(turns, service.AgentTurn{Role: m.Role, Text: m.Text})
	}
	sum, err := h.agent.Remember("CHAT", c.Summary, turns)
	if err != nil {
		log.Printf("[matrix-memory] %v", err)
		return
	}
	errlog.Exec(h.db.Exec(`UPDATE "MatrixTalk" SET summary = $2, "summarizedUpTo" = $3 WHERE id = $1`, chatID, sum, msgs[len(msgs)-1].CreatedAt))
}

// staffRoleLabels أسماء الأدوار بالعربي (نفس frontend/src/roleLabels.ts) — للبرومبت.
var staffRoleLabels = map[string]string{
	"SALES": "موظف مبيعات", "HR_COORDINATOR": "إداري الكوادر", "TECHNICIAN": "فني", "TECHNICAL": "تقني",
	"PROJECT_MANAGER": "مدير مشاريع", "MONITOR": "مدقق / مراقب", "FINANCE": "محاسب", "GPS_ADMIN": "مسؤول GPS",
	"QUALITY_ENGINEER": "مهندس جودة", "ENGINEER": "مهندس", "PROCUREMENT_ADMIN": "إداري الكميات", "DESIGNER": "مصمم",
	"SERVICE_MANAGER": "مسؤول خدمة", "IT_SUPPORT": "الدعم التقني", "MEDIA": "الإعلام", "CAR_WASHER": "عامل الغسل",
	"SERVICE_DEVELOPER": "مطوّر خدمات", "PUBLIC_RELATIONS": "العلاقات العامة",
}
