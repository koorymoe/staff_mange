package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/service"
	"staffmange-api/internal/storage"
)

// ═══ 🏠 واجهة ماتركس الجديدة (ع 12-17) ═══
// «محادثه ماتركس من افتحها اريدها هيج تكون… وضيف النقوصات الي عدنه»: أرقام حيّة فوك،
// وبطاقات «ماذا تريد أن تفعل اليوم؟». الخادم يقرر شنو يطلع لكل موظف من **نفس** خريطة أدوات
// ماتركس (MatrixToolFilter) — البطاقة تطلع بس إذا ماتركس يگدر فعلاً يسويها لهالشخص، فماكو
// بطاقة توعد بشي وترجع «مو ضمن صلاحياتك». والأرقام من نفس مصادر الأدوات، مو أرقام ثابتة.

// MatrixHomeDeps مصادر الأرقام الحية — نفس الي تستعملها أدوات ماتركس.
type MatrixHomeDeps struct {
	LateFocus func() (*service.LateFocus, error)
	Projects  func() (open, stuck int, err error)
	// ProjectsReport قائمة المشاريع بحكمها (نفس أداة project_delays) — لقسم «المشاريع» بماتركس
	ProjectsReport func() (*service.ProjectsReport, error)
}

// SetHomeDeps يربط مصادر الأرقام (من main بعد بناء الخدمات).
func (h *MatrixChatHandler) SetHomeDeps(d MatrixHomeDeps) { h.home = d }

type homeTile struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value int    `json:"value"`
	Hint  string `json:"hint,omitempty"`
	Tone  string `json:"tone"` // blue | violet | green | red | amber
	Icon  string `json:"icon"`
	// Ask سؤال ينرسل لماتركس لما تنضغط البطاقة؛ To رابط بدله (شاشة بالنظام)؛ Panel لوحة بالصفحة.
	Ask   string `json:"ask,omitempty"`
	To    string `json:"to,omitempty"`
	Panel string `json:"panel,omitempty"`
}

type homeAction struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Sub    string `json:"sub"`
	Icon   string `json:"icon"`
	Prompt string `json:"prompt"`
	// Fill: يعبّي خانة الكتابة بقالب يكمله الموظف، بدل ما ينرسل مباشرة (طلب يحتاج تفاصيل).
	Fill bool `json:"fill,omitempty"`
}

// homeActionDef بطاقة + الأدوات الي لازم وحدة منها تكون مفتوحة لهالشخص.
type homeActionDef struct {
	homeAction
	need        []string // فارغ = للكل
	staffPrompt string   // صياغة للموظف (أرقامه هو) — فارغ = نفس Prompt
}

// homeActions بترتيب العرض. أول ٨ تطلع مباشرة (مثل التصميم)، والباقي بـ«المزيد».
var homeActions = []homeActionDef{
	{homeAction: homeAction{Key: "staff", Title: "الموظفون", Sub: "الأداء، الحضور، الإجازات", Icon: "users",
		Prompt: "أعطني صورة الموظفين اليوم: من الحاضر ومن الغائب أو المتأخر، ومن يحتاج متابعة هذا الأسبوع ولماذا."},
		need: []string{"attendance_today", "staff_scores", "team_performance"}},
	{homeAction: homeAction{Key: "tasks", Title: "متابعة المهام", Sub: "المهام والمستجدات", Icon: "list",
		Prompt: "ما مهامي المفتوحة والمتأخر منها؟ وما المهام التي وجّهتها لغيري وما زالت مفتوحة؟"}},
	{homeAction: homeAction{Key: "bookings", Title: "إدارة الحجوزات", Sub: "متابعة الحجوزات والمواعيد", Icon: "calendar",
		Prompt: "ما وضع الحجوزات؟ المتأخر منها وما ليس له كادر، وما الذي أفعله الآن بالترتيب؟"},
		need: []string{"late_bookings"}},
	{homeAction: homeAction{Key: "performance", Title: "تحليل الأداء", Sub: "تقارير وإحصائيات شاملة", Icon: "chart",
		Prompt: "حلّل أداء الفرق في آخر ٧ أيام مقابل الأيام السبعة التي قبلها: أين التحسن، وأين الخلل، وما السبب بالأرقام."},
		need: []string{"team_performance", "staff_scores"}},
	{homeAction: homeAction{Key: "finance", Title: "التقارير المالية", Sub: "الأرباح، التكاليف، والإيرادات", Icon: "pie",
		Prompt: "ما الوضع المالي هذا الشهر؟ الإيراد والمصاريف والصافي، والفواتير المعلّقة، مع مقارنة بالشهر الماضي."},
		need: []string{"money_month"}},
	{homeAction: homeAction{Key: "projects", Title: "المشاريع", Sub: "حالة المشاريع والتقدم", Icon: "layers",
		Prompt: "ما حالة المشاريع؟ المتأخر والمتوقف ولماذا، والخطوة التالية لكل مشروع."},
		need: []string{"project_delays"}},
	{homeAction: homeAction{Key: "quality", Title: "الشكاوى والجودة", Sub: "تحليل الشكاوى وتقييم الخدمة", Icon: "headset",
		Prompt: "ما وضع الجودة والشكاوى؟ الحجوزات التي اقترب أو فات موعد الالتزام فيها مع الزبون، وأكثر مشكلة تتكرر وحلّها."},
		need: []string{"sla_board", "customer_profile"}},
	{homeAction: homeAction{Key: "ideas", Title: "مقترحات التحسين", Sub: "أفكار لتطوير العمل", Icon: "sparkle",
		Prompt: "من أرقام الشركة الحالية، أعطني ٣ مقترحات عملية لتحسين العمل هذا الأسبوع: المشكلة بالرقم، والحل، والأثر المتوقع."},
		staffPrompt: "من أرقامي وعملي، أعطني ٣ مقترحات عملية أحسّن بها عملي هذا الأسبوع."},
	// ── الناقص بالتصميم (ع 12-17 «ضيف النقوصات الي عدنه») — شغل صار ماتركس يسويه بالمحادثة ──
	{homeAction: homeAction{Key: "quote", Title: "عرض سعر", Sub: "عرض وبروفايل بأسعار الكتالوج", Icon: "doc", Fill: true,
		Prompt: "أعدّ لي عرض سعر لـ (اسم الزبون أو المشروع) يتضمن: "},
		need: []string{"quotation_draft"}},
	{homeAction: homeAction{Key: "coordinate", Title: "تنسيق الكوادر", Sub: "تثبيت المواعيد وتكليف الكوادر", Icon: "route",
		Prompt: "راجع حجوزات الغد المثبّتة التي ليس لها كادر، واقترح تكليفاً لكل منها في جدول. لا تنفّذ قبل موافقتي."},
		need: []string{"booking_coordinate"}},
	{homeAction: homeAction{Key: "assign", Title: "توجيه مهمة", Sub: "مهمة أو تنبيه لموظف ضمن نطاقك", Icon: "send", Fill: true,
		Prompt: "وجّه مهمة إلى (الموظف): (المطلوب)، وموعدها بعد (عدد الأيام)."},
		need: []string{"assign_task"}},
	{homeAction: homeAction{Key: "field", Title: "الميدان الآن", Sub: "الكوادر بالمواقع والتأخير", Icon: "pin",
		Prompt: "ما وضع الميدان الآن؟ من وصل إلى الموقع، ومن تأخر في الطريق أو في العمل، وأين يجب أن نطلب صور العمل."},
		need: []string{"field_timing"}},
	{homeAction: homeAction{Key: "stock", Title: "المخازن والمشتريات", Sub: "الطلبات المعلّقة والنواقص", Icon: "box",
		Prompt: "ما وضع المخازن والمشتريات؟ الطلبات المعلّقة والنواقص والأسعار غير المعتادة."},
		need: []string{"procurement_watch"}},
	{homeAction: homeAction{Key: "guide", Title: "دليل النظام", Sub: "اسأل كيف تنجز أي عمل", Icon: "compass", Fill: true,
		Prompt: "كيف أنفّذ (ما تريده) في النظام؟"}},
}

// homeActionLimit أقصى بطاقات ترجع — الواجهة تعرض ٨ وتخلي الباقي بـ«المزيد».
const homeActionLimit = 12

// GET /api/matrix/home
func (h *MatrixChatHandler) Home(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	top := isTopRole(r)
	allow, perms := h.toolOpts(r)
	can := func(tools ...string) bool {
		if len(tools) == 0 || allow == nil {
			return true
		}
		for _, t := range tools {
			if allow(t) {
				return true
			}
		}
		return false
	}
	has := func(p string) bool {
		for _, x := range perms {
			if x == p {
				return true
			}
		}
		return false
	}

	// 🧭 (ع 12-17) قسم من قائمة ماتركس اليمنى: يبقى داخل ماتركس بدل ما يرجع للنظام
	if key := r.URL.Query().Get("area"); key != "" && key != "home" {
		h.areaView(w, key, areaCtx{me: me, top: top, can: can, has: has})
		return
	}

	actions := make([]homeAction, 0, homeActionLimit)
	for _, d := range homeActions {
		if len(actions) >= homeActionLimit {
			break
		}
		if !can(d.need...) {
			continue
		}
		a := d.homeAction
		if !top && d.staffPrompt != "" {
			a.Prompt = d.staffPrompt
		}
		actions = append(actions, a)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"tiles":   h.homeTiles(me, top, can, has),
		"actions": actions,
		"areas":   visibleAreas(areaCtx{me: me, top: top, can: can, has: has}),
		"voice":   map[string]bool{"listen": len(h.voice.chain()) > 0, "speak": h.voice.TTS.Enabled()},
		"enabled": h.agent.Enabled("CHAT"),
	})
}

// homeTiles ٤ أرقام حيّة: للمالك والمدير نفس التصميم (مشاريع، موظفين، متأخر، تنبيهات)،
// وللموظف أرقام مجاله هو + مهامه وتنبيهاته. أي مصدر يفشل ينشال رقمه بس — ما يوگف الصفحة.
func (h *MatrixChatHandler) homeTiles(me string, top bool, can func(...string) bool, has func(string) bool) []homeTile {
	count := func(q string, args ...any) (int, bool) {
		var n int
		if err := h.db.Get(&n, q, args...); err != nil {
			errlog.Err(err)
			return 0, false
		}
		return n, true
	}
	var tiles []homeTile
	add := func(t homeTile, ok bool) {
		if ok {
			tiles = append(tiles, t)
		}
	}
	projects := func(late bool) {
		if h.home.Projects == nil {
			return
		}
		open, stuck, err := h.home.Projects()
		if err != nil {
			log.Printf("matrix home projects: %v", err)
			return
		}
		if late {
			add(homeTile{Key: "projects_late", Label: "مشاريع متأخرة", Value: stuck, Tone: "green", Icon: "trend",
				Ask: "ما المشاريع المتأخرة أو المتوقفة؟ ولماذا، ومن المسؤول، وما الحل لكل منها؟"}, true)
			return
		}
		add(homeTile{Key: "projects_active", Label: "مشروع قيد التنفيذ", Value: open, Tone: "violet", Icon: "layers",
			Ask: "اعرض حالة المشاريع المفتوحة: أين توقف كل مشروع، ومن المسؤول، وما الخطوة التالية."}, true)
	}
	staff := func() {
		var row struct {
			Active  int `db:"active"`
			Present int `db:"present"`
		}
		if err := h.db.Get(&row, `SELECT count(*) AS active,
			count(*) FILTER (WHERE EXISTS (SELECT 1 FROM "Attendance" x WHERE x."employeeId" = e.id AND x.date = baghdad_today())) AS present
			FROM "Employee" e WHERE e.status = 'ACTIVE' AND e.role::text NOT IN ('ADMIN','OWNER')`); err != nil {
			errlog.Err(err)
			return
		}
		add(homeTile{Key: "staff_active", Label: "موظف نشط", Value: row.Active, Hint: "حاضر اليوم " + strconv.Itoa(row.Present), Tone: "blue", Icon: "users",
			Ask: "ما وضع الدوام اليوم؟ من الحاضر ومن الغائب أو المتأخر، وهل يؤثر ذلك على عمل اليوم؟"}, true)
	}
	alerts := func() {
		n, ok := count(`SELECT count(*) FROM "Notification" WHERE "employeeId" = $1 AND NOT read`, me)
		add(homeTile{Key: "alerts", Label: "تنبيهات مهمة", Value: n, Tone: "red", Icon: "alert", Panel: "notifications"}, ok)
	}
	if top {
		projects(false)
		staff()
		projects(true)
		alerts()
		return tiles
	}
	// الموظف: أرقام مجاله أول (كل بطاقة بنفس شرط أداة ماتركس)، وبعدها مهامه وتنبيهاته.
	if can("late_bookings") {
		n, ok := count(`SELECT count(*) FROM "Booking" WHERE "scheduledAt" IS NOT NULL AND baghdad_date("scheduledAt") = baghdad_today() AND status::text <> 'CANCELLED'`)
		add(homeTile{Key: "bookings_today", Label: "حجز اليوم", Value: n, Tone: "blue", Icon: "calendar",
			Ask: "ما حجوزات اليوم؟ المثبّت منها وما ينقصه كادر والمتأخر."}, ok)
		if h.home.LateFocus != nil {
			if lf, err := h.home.LateFocus(); err == nil && lf != nil && lf.Recent != nil {
				add(homeTile{Key: "bookings_late", Label: "حجز متأخر", Value: lf.Recent.OpenNow, Tone: "green", Icon: "trend",
					Ask: "ما الحجوزات المتأخرة الآن ولماذا، وماذا أفعل في كل منها؟"}, true)
			}
		}
	}
	if has(model.PermSitePhotoAlerts) && len(tiles) < 2 {
		n, ok := count(`SELECT count(*) FROM "SiteAlert" WHERE day = baghdad_today() AND "handledAt" IS NULL`)
		add(homeTile{Key: "site_alerts", Label: "تنبيه ميداني اليوم", Value: n, Tone: "amber", Icon: "pin", To: "/site-photos"}, ok)
	}
	if can("project_delays") && len(tiles) < 2 {
		projects(false)
		projects(true)
	}
	if can("my_quotations") && len(tiles) < 2 {
		n, ok := count(`SELECT count(*) FROM "Quotation" WHERE "createdByEmployeeId" = $1 AND "createdAt" >= date_trunc('month', now())`, me)
		add(homeTile{Key: "quotes_month", Label: "عرض سعر هذا الشهر", Value: n, Tone: "violet", Icon: "doc",
			Ask: "اعرض عروض الأسعار التي أعددتها هذا الشهر وحالة كل منها."}, ok)
	}
	if len(tiles) > 2 {
		tiles = tiles[:2]
	}
	n, ok := count(`SELECT count(*) FROM "ExtraTask" WHERE "assignedToId" = $1 AND status IN ('NEW','IN_PROGRESS')`, me)
	add(homeTile{Key: "my_tasks", Label: "مهمة مفتوحة لي", Value: n, Tone: "violet", Icon: "list",
		Ask: "ما مهامي المفتوحة والمتأخر منها؟"}, ok)
	alerts()
	return tiles
}

// ═══ 🎙️ ماتركس يسمع ويحچي (ع 12-17) ═══
// «ماتركس وكمال ثنينهم اريدهم يفهمون الفويس مسج ويردون بمثله». نفس أذن كمال (مزوّدات
// التحويل بالترتيب، الأساسي أول) ونفس صوته (ElevenLabs ثم Gemini، وإلا صوت المتصفح).
// 🔐 الفرق عن كمال: ماتركس مو مستثنى من قاعدة الأسماء، فالنص الي يروح لمزوّد الصوت
// تنشال منه أسماء الموظفين (تتبدّل بـ«الزميل») — الاسم يبقى مكتوب بالشاشة بس.

// MatrixVoiceDeps الأذن والصوت — نفس سلسلة كمال.
type MatrixVoiceDeps struct {
	STT []service.NamedSTT
	// Ears (ع 12-18) نفس أذن كمال بالأساسي الي يختاره المالك — تغلب STT.
	Ears *service.Ears
	TTS  *service.TTSChain
}

func (d MatrixVoiceDeps) chain() []service.NamedSTT {
	if d.Ears != nil {
		return d.Ears.Chain()
	}
	return d.STT
}

// SetVoice يربط الأذن والصوت.
func (h *MatrixChatHandler) SetVoice(d MatrixVoiceDeps) { h.voice = d }

// POST /api/matrix/transcribe — multipart بحقل file ← {text}
func (h *MatrixChatHandler) Transcribe(w http.ResponseWriter, r *http.Request) {
	if len(h.voice.chain()) == 0 {
		WriteError(w, http.StatusServiceUnavailable, "تحويل الصوت غير مفعّل على الخادم — اكتب سؤالك بدلاً من ذلك")
		return
	}
	extendDeadlines(w, 60*time.Second, 90*time.Second)
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceBytes+64<<10)
	if err := r.ParseMultipartForm(maxVoiceBytes); err != nil {
		WriteError(w, http.StatusBadRequest, multipartError(err))
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "لا يوجد تسجيل صوتي في الطلب")
		return
	}
	defer file.Close()
	data, err := storage.ReadLimited(file, maxVoiceBytes)
	if err != nil {
		WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	}
	ct := sniffAudio(data)
	if ct == "" {
		WriteError(w, http.StatusBadRequest, "صيغة الصوت غير مدعومة")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 70*time.Second)
	defer cancel()
	if mp3, err := service.ToMP3(ctx, data); err == nil {
		data, ct = mp3, "audio/mpeg"
	}
	text, provider, err := service.TranscribeChain(ctx, h.voice.chain(), data, ct)
	if err != nil || strings.TrimSpace(text) == "" {
		log.Printf("[matrix voice] تحويل: %v", err) // بلا صوت ولا نص
		WriteError(w, http.StatusBadGateway, "تعذّر فهم التسجيل الصوتي — أعد المحاولة أو اكتب سؤالك")
		return
	}
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > 2000 {
		text = string(r[:2000])
	}
	WriteJSON(w, http.StatusOK, map[string]string{"text": text, "provider": provider})
}

// POST /api/matrix/speak {text} ← صوت (mp3/wav). 404 = ماكو صوت بالسيرفر (المتصفح يحچي).
func (h *MatrixChatHandler) Speak(w http.ResponseWriter, r *http.Request) {
	if !h.voice.TTS.Enabled() {
		WriteError(w, http.StatusNotFound, service.ErrTTSOff.Error())
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := DecodeJSON(r, &in); err != nil || service.SpeakText(in.Text) == "" {
		WriteError(w, http.StatusBadRequest, "لا يوجد كلام ليُقال")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	a, err := h.voice.TTS.Speak(ctx, h.agent.SpeechSafe(in.Text))
	if err != nil {
		if errors.Is(err, service.ErrTTSOff) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		log.Printf("[matrix speak] %v", err)
		WriteError(w, http.StatusBadGateway, "تعذّر تحويل الرد لصوت")
		return
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(a.Data)
}
