// الـAPI الواحد لنظام الأماني v2: النظام، وتطبيق الزبائن، والوكلاء، والشركاء.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/agents"
	"alamani/internal/apps/agents/llm"
	"alamani/internal/apps/announcements"
	"alamani/internal/apps/attendance"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/authz"
	"alamani/internal/apps/backups"
	"alamani/internal/apps/bookings"
	"alamani/internal/apps/contracts"
	"alamani/internal/apps/costcalc"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/design"
	"alamani/internal/apps/desk"
	"alamani/internal/apps/devplans"
	"alamani/internal/apps/ear"
	"alamani/internal/apps/elecdesign"
	"alamani/internal/apps/employment"
	"alamani/internal/apps/evaluation"
	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/fleet"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/gps"
	"alamani/internal/apps/ideas"
	"alamani/internal/apps/itassets"
	"alamani/internal/apps/leaves"
	"alamani/internal/apps/legacy"
	"alamani/internal/apps/letters"
	"alamani/internal/apps/media"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/org"
	"alamani/internal/apps/orgdesk"
	"alamani/internal/apps/payroll"
	"alamani/internal/apps/plansets"
	"alamani/internal/apps/profile"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/quality"
	"alamani/internal/apps/quotations"
	"alamani/internal/apps/regulations"
	"alamani/internal/apps/remotehours"
	"alamani/internal/apps/repairs"
	"alamani/internal/apps/requests"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/solar"
	"alamani/internal/apps/stock"
	"alamani/internal/apps/system"
	"alamani/internal/apps/tools"
	"alamani/internal/apps/training"
	"alamani/internal/apps/whatsapp"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/config"
	"alamani/internal/platform/db"
)

// App الخدمات المشتركة — تنبني مرة وحدة.
type App struct {
	Accounts   *accounts.Service
	Org        *org.Service
	Engine     *authz.Engine
	Authz      *authz.Service
	Geo        *geo.Service
	Profile    *profile.Service
	Notify     *notifications.Service
	Files      *files.Service // خدمة بس — كل تطبيق يقدّم ملفاته بمساره وصلاحيته
	Settings   *settings.Service
	Workflow   *workflow.Service
	Attendance *attendance.Service
	Leaves     *leaves.Service
	Remote     *remotehours.Service
	Customers  *customers.Service
	Quality    *quality.Service
	GPS        *gps.Service
	Solar      *solar.Service
	Requests   *requests.Service
	Design     *design.Service
	Training   *training.Service
	Ideas      *ideas.Service
	DevPlans   *devplans.Service
	Employment *employment.Service
	Repairs    *repairs.Service
	Letters    *letters.Service
	ITAssets   *itassets.Service
	Announce   *announcements.Service
	Media      *media.Service
	Regs       *regulations.Service
	Fleet      *fleet.Service
	Services   *services.Service
	Bookings   *bookings.Service
	Contracts  *contracts.Service
	Quotes     *quotations.Service
	Tools      *tools.Service
	Stock      *stock.Service
	Purchasing *purchasing.Service
	Projects   *projects.Service
	Finance    *finance.Service
	Payroll    *payroll.Service
	Agents     *agents.Service // ماتركس بالكنس (12-10)
	Eval       *evaluation.Service
}

func build(conn *sql.DB, filesDir string) *App {
	eng := authz.NewEngine(conn)
	o := org.New(conn)
	o.Guard = eng // التعيين بالمناصب: النطاق والرتبة من المحرك
	app := &App{Accounts: accounts.New(conn), Org: o, Engine: eng, Authz: authz.New(conn, eng), Geo: &geo.Service{DB: conn}, Profile: profile.New(conn, eng), Notify: notifications.NewService(conn), Files: files.New(conn, filesDir), Settings: &settings.Service{DB: conn}, Workflow: workflow.New(conn), Attendance: nil}
	app.Attendance = attendance.New(conn, app.Workflow)
	app.Leaves = leaves.New(conn, app.Workflow)
	app.Remote = remotehours.New(conn)
	app.Customers = customers.New(conn, app.Workflow)
	app.Quality = quality.New(conn)
	app.GPS = gps.New(conn)
	app.GPS.Files = app.Files // قبول النظام: المستمسكات والفاتورة
	app.Solar = solar.New(conn)
	app.Requests = requests.New(conn)
	app.Design = design.New(conn, app.Files)
	app.Training = training.New(conn)
	app.Ideas = ideas.New(conn, app.Engine)
	app.DevPlans = devplans.New(conn, app.Engine)
	app.Employment = employment.New(conn)
	app.Repairs = repairs.New(conn)
	app.Letters = letters.New(conn)
	app.ITAssets = itassets.New(conn)
	app.Announce = announcements.New(conn)
	app.Media = media.New(conn)
	app.Regs = regulations.New(conn)
	app.Services = services.New(conn)
	app.Bookings = bookings.New(conn, app.Workflow, app.Files)
	app.Bookings.Presence = app.Attendance                                                       // الحضور ٢.٥: أول شغلة ميدانية = حضور
	app.Contracts = contracts.New(conn, app.Bookings, app.Services, app.Customers, app.Settings) // عقود الصيانة: الزيارة تصير حجز بنفس التسجيل
	app.Quotes = quotations.New(conn, app.Workflow, app.Engine, app.Bookings)
	app.Tools = tools.New(conn, app.Workflow, app.Files)
	app.Stock = stock.New(conn, app.Files)
	app.Purchasing = purchasing.New(conn, app.Workflow)
	app.Projects = projects.New(conn, app.Workflow, app.Engine, app.Files)
	app.Projects.Media = app.Media // ت٦٨ «📸 إعلام»
	app.Finance = finance.New(conn, app.Workflow, app.Files)
	app.Fleet = fleet.New(conn, app.Files)
	app.Payroll = payroll.New(conn, app.Remote)
	app.Eval = evaluation.New(conn, app.Engine)
	app.Eval.Att, app.Eval.Pay = app.Attendance, app.Payroll // التقييم يقرا الدوام والهدف من دوالهم
	app.Projects.Bookings = app.Bookings                     // المشاريع ٥.١: خيارات الكادر من محرك الحجوزات
	app.Bookings.ToProjects = app.Projects.Inbound           // المشاريع ٣.١: الحجز المحوّل يوصل لصندوقهم
	app.Tools.ToPurchase = app.Purchasing.FromTools          // المشتريات ٣.٩: «للشراء» من العُدد طلب مواد
	app.Bookings.ToolsCheck = app.Tools.Missing              // المخزن ١.٢: «انطلاق» بعد جرد العدة
	app.Customers.Open = app.Quality                         // الزبائن اللي عدهم شكوى مفتوحة يطلعون أول
	app.Profile.Files = app.Files                            // الصورة الشخصية
	app.Customers.GPS = app.GPS                              // عدد أجهزة الـGPS بقائمة الزبائن
	app.Attendance.Leaves = app.Leaves                       // الدوام ياخذ الإجازات المعتمدة من تطبيقها
	return app
}

// mount كل التطبيقات بمكان واحد — التطبيق الجديد ينضاف هنا بسطر.
func mount(rt *core.Router, app *App) {
	system.Mount(rt)
	system.MountMap(rt)
	system.MountWhatsNew(rt)
	accounts.Mount(rt, app.Accounts)
	org.Mount(rt, app.Org)
	authz.Mount(rt, app.Authz)
	geo.Mount(rt, app.Geo)
	profile.Mount(rt, app.Profile)
	profile.MountToday(rt, app.Profile)
	notifications.Mount(rt, app.Notify)
	settings.Mount(rt, app.Settings)
	workflow.Mount(rt, app.Workflow)
	attendance.Mount(rt, app.Attendance)
	leaves.Mount(rt, app.Leaves)
	remotehours.Mount(rt, app.Remote)
	customers.Mount(rt, app.Customers)
	// مراجعة الهجوم C9/C17: كل فورم إنشاء يختار الزبون بفعله هو (بلا customers.view)
	customers.MountPicker(rt, app.Customers, "GET /api/v1/bookings/customers", bookings.ActManage)
	customers.MountPicker(rt, app.Customers, "GET /api/v1/quotations/customers", quotations.ActCreate)
	customers.MountPicker(rt, app.Customers, "GET /api/v1/projects/customers", projects.ActOwn)
	quality.Mount(rt, app.Quality)
	gps.Mount(rt, app.GPS)
	solar.Mount(rt, app.Solar)
	requests.Mount(rt, app.Requests)
	design.Mount(rt, app.Design)
	training.Mount(rt, app.Training)
	ideas.Mount(rt, app.Ideas)
	devplans.Mount(rt, app.DevPlans)
	audit.Mount(rt, app.Accounts.DB) // شاشة التدقيق (PLAN ٩أ)
	employment.Mount(rt, app.Employment)
	repairs.Mount(rt, app.Repairs)
	letters.Mount(rt, app.Letters)
	itassets.Mount(rt, app.ITAssets)
	announcements.Mount(rt, app.Announce)
	media.Mount(rt, app.Media)
	regulations.Mount(rt, app.Regs)
	fleet.Mount(rt, app.Fleet)
	services.Mount(rt, app.Services)
	bookings.Mount(rt, app.Bookings)
	contracts.Mount(rt, app.Contracts)
	quotations.Mount(rt, app.Quotes)
	tools.Mount(rt, app.Tools)
	stock.Mount(rt, app.Stock)
	purchasing.Mount(rt, app.Purchasing)
	projects.Mount(rt, app.Projects)
	finance.Mount(rt, app.Finance)
	desk.Mount(rt, desk.New(app.Accounts.DB, app.Bookings))
	orgdesk.Mount(rt, orgdesk.New(app.Accounts.DB, app.Engine))                 // مكتب الإدارة (نقل من القديم 12-09)
	oldui.Mount(rt, oldui.New(app.Accounts.DB, app.Engine))                     // الواجهة القديمة على v2 (طلب دازاي 12-10)
	backups.Mount(rt, backups.New(app.Accounts.DB))                             // حالة النسخ الاحتياطية للمالك (نقل من القديم 12-10)
	whatsapp.Mount(rt, whatsapp.New(app.Accounts.DB, whatsapp.ClientFromEnv())) // محادثات الواتساب (نقل من القديم 12-10) — بلا مفاتيح Meta: يقرا بس
	costcalc.Mount(rt, costcalc.New(app.Accounts.DB))                           // حاسبات الكلفة: الشبكات والكاميرات (نقل من القديم 12-10)
	plansets.Mount(rt, plansets.New(app.Accounts.DB, app.Files))                // النظام الأحمر: سيت المخططات (نقل من القديم 12-10)
	elecdesign.Mount(rt, elecdesign.New(app.Accounts.DB))                       // النظام الأحمر: تصميم الكهرباء + حاسبة الطاقة الشمسية (12-10)
	ear.Mount(rt, ear.New(app.Accounts.DB))                                     // قاموس الأذن (نقل من القديم 12-09) // مكتب المدير بالرئيسية: «المتابعة» بالأرقام (نقل من القديم 12-09)
	payroll.Mount(rt, app.Payroll)
	evaluation.Mount(rt, app.Eval)
	legacy.Mount(rt, legacy.New(app.Accounts.DB, app.Files)) // MIGRATION-CSV ٧: الاستيراد من القديم (المالك بس)
	// AI-PORT م١+م٢: «🧠 الذكاء» (المالك بس) وكمال. المزوّد من مفتاح بـ.env المالك بس (ماكو مفتاح = llm.Off، ولا طلب يطلع).
	ag := agents.New(app.Accounts.DB, app.Engine)
	ag.Provider = llm.FromEnv()
	agents.Mount(rt, ag)
	app.Agents = ag
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("⛔ ", err)
	}
	conn, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatal("⛔ ", err)
	}
	conn.SetMaxOpenConns(20)
	if err := db.Migrate(conn); err != nil {
		log.Fatal("⛔ الترحيلات: ", err)
	}
	// مراجعة الهجوم C37: X-Real-IP ينصدّق بس من البروكسي المسجّل (مثلاً Caddy على نفس الجهاز: 127.0.0.1)
	if err := audit.SetTrustedProxies(os.Getenv("TRUSTED_PROXIES")); err != nil {
		log.Fatal("⛔ ", err)
	} else if os.Getenv("TRUSTED_PROXIES") == "" {
		// الجولة الثانية: ورا Caddy بلا هذا كل الناس تبين بعنوان البروكسي (قفل الدخول للكل) — README «النشر»
		log.Printf("ℹ️ TRUSTED_PROXIES فاضي: X-Real-IP ما ينصدّق من أحد. ورا Caddy على نفس الجهاز: TRUSTED_PROXIES=127.0.0.1")
	}
	app := build(conn, cfg.FilesDir)
	app.Accounts.SetLoginKey(cfg.JWTSecret) // بصمة الاسم المجهول بالسجل (C25، C36)
	rt := core.NewRouter(app.Engine, audit.Recorder{DB: conn})
	mount(rt, app)

	if u, p := os.Getenv("OWNER_USERNAME"), os.Getenv("OWNER_PASSWORD"); u != "" && p != "" {
		if made, err := app.Accounts.EnsureOwner(context.Background(), u, "المالك", p); err != nil {
			log.Fatal("⛔ حساب المالك: ", err)
		} else if made {
			log.Printf("👑 انفتح حساب المالك: %s", u)
		}
	}

	// قاموس الأذن: ورقة المصطلحات تدخل مرة (اللي موجود أو مشال ما ينمس)
	if err := ear.New(conn).Seed(context.Background()); err != nil {
		log.Printf("ear: ورقة المصطلحات ما دخلت: %v", err)
	}

	// الشغل الدوري: المتأخر عن مهلته ينبلغ (الجودة ٦.٥)
	go func() {
		for range time.Tick(10 * time.Minute) {
			sweep("quality.Sweep", func(ctx context.Context) {
				if n, err := app.Quality.Sweep(ctx); err != nil {
					log.Printf("quality: sweep: %v", err)
				} else if n > 0 {
					log.Printf("quality: %d مهلة متأخرة انبلغت", n)
				}
			})
			// طلبات للمدير (REQUESTS ٢.٣): بلا رد 48 ساعة ← تذكير
			sweep("requests.Sweep", func(ctx context.Context) {
				if n, err := app.Requests.Sweep(ctx); err != nil {
					log.Printf("requests: sweep: %v", err)
				} else if n > 0 {
					log.Printf("requests: ذكّرت بـ%d طلب", n)
				}
			})
			// عقود الموظفين (EMPLOYMENT ٣): تنتهي خلال شهر، وأسبوعياً اللي بلا عقد
			sweep("employment.Sweep", func(ctx context.Context) {
				if a, b, err := app.Employment.Sweep(ctx); err != nil {
					log.Printf("employment: sweep: %v", err)
				} else if a > 0 {
					log.Printf("employment: %d عقد ينتهي قريب، %d بلا عقد", a, b)
				}
			})
			// عندي فكرة (IDEAS ٢.٢): بلا رد 48 ساعة ← المالك
			sweep("ideas.Escalate", func(ctx context.Context) {
				if n, err := app.Ideas.Escalate(ctx); err != nil {
					log.Printf("ideas: escalate: %v", err)
				} else if n > 0 {
					log.Printf("ideas: %d فكرة صعدت للمالك", n)
				}
			})
			// الماتشينغ (TRAINING ١.١): تقييم الليدر السيئ ← تدريب إلزامي، والمتأخر ينبلغ
			sweep("training.Sweep", func(ctx context.Context) {
				if a, b, err := app.Training.Sweep(ctx); err != nil {
					log.Printf("training: sweep: %v", err)
				} else if a+b > 0 {
					log.Printf("training: %d تدريب إلزامي جديد، %d متأخر", a, b)
				}
			})
			// صيت التصاميم (DESIGN-WORK ٢.٥): فات الموعد وما انرسل
			sweep("design.Sweep", func(ctx context.Context) {
				if n, err := app.Design.Sweep(ctx); err != nil {
					log.Printf("design: sweep: %v", err)
				} else if n > 0 {
					log.Printf("design: %d تخصص فات موعده", n)
				}
			})
			// الطاقة الشمسية (SOLAR ٢.٢): استفسار بلا تقني 24 ساعة
			sweep("solar.Sweep", func(ctx context.Context) {
				if n, err := app.Solar.Sweep(ctx); err != nil {
					log.Printf("solar: sweep: %v", err)
				} else if n > 0 {
					log.Printf("solar: %d استفسار متأخر انبلغ", n)
				}
			})
			// الـGPS (٤.٤): المنتهي المستحق اتصاله، والشريحة اللي تحتاج حرق
			sweep("gps.Sweep", func(ctx context.Context) {
				if r, err := app.GPS.Sweep(ctx); err != nil {
					log.Printf("gps: sweep: %v", err)
				} else if r.CallDue+r.BurnDue > 0 {
					log.Printf("gps: %d مستحق اتصال، %d شريحة تحتاج حرق", r.CallDue, r.BurnDue)
				}
			})
			// السيارات (٤.١، ١.٣، ٥.٧): الورق والصيانة، وغير المقيّم من الساعة 2
			sweep("fleet.Sweep", func(ctx context.Context) {
				if r, err := app.Fleet.Sweep(ctx); err != nil {
					log.Printf("fleet: sweep: %v", err)
				} else if r.Alerts+r.Unrated > 0 {
					log.Printf("fleet: %d تنبيه، %d سيارة ما انقيّمت", r.Alerts, r.Unrated)
				}
			})
		}
	}()

	// الحجوزات: تنبيهات وقت الالتزام (٧.٢) وأرشفة «بانتظار الزبون» (١.٦)
	go func() {
		for range time.Tick(10 * time.Minute) {
			// عقود الصيانة (MAINTENANCE ٢): قبل الموعد بأسبوع ينفتح حجز الزيارة
			sweep("contracts.Sweep", func(ctx context.Context) {
				if r, err := app.Contracts.Sweep(ctx); err != nil {
					log.Printf("contracts: sweep: %v", err)
				} else if r.Booked+r.Failed > 0 {
					log.Printf("contracts: انفتح %d حجز زيارة · ما انفتح %d", r.Booked, r.Failed)
				}
			})
			sweep("bookings.Sweep", func(ctx context.Context) {
				if r, err := app.Bookings.Sweep(ctx); err != nil {
					log.Printf("bookings: sweep: %v", err)
				} else if r.Warned+r.Overdue+r.Archived > 0 {
					log.Printf("bookings: قرب %d · فات %d · انأرشف %d", r.Warned, r.Overdue, r.Archived)
				}
			})
			// المخازن (٤.١): ملخص يومي بعد 11 الصبح، مرة باليوم
			sweep("tools.DailySummary", func(ctx context.Context) {
				if _, sent, err := app.Tools.DailySummary(ctx); err != nil {
					log.Printf("tools: summary: %v", err)
				} else if sent {
					log.Printf("tools: انرسل ملخص المخازن")
				}
			})
			// عروض الأسعار (٣.٣): تنبيه قبل يومين، وبعد الصلاحية «منتهي»
			sweep("quotes.Sweep", func(ctx context.Context) {
				if w, x, err := app.Quotes.Sweep(ctx); err != nil {
					log.Printf("quotations: sweep: %v", err)
				} else if w+x > 0 {
					log.Printf("quotations: تنبيه %d · انتهى %d", w, x)
				}
			})
			// المشاريع (٤.٣): العرض بلا قبول أو العقد بلا توقيع بعد الحد
			sweep("projects.Sweep", func(ctx context.Context) {
				if n, err := app.Projects.Sweep(ctx); err != nil {
					log.Printf("projects: sweep: %v", err)
				} else if n > 0 {
					log.Printf("projects: تنبيه العرض/العقد %d", n)
				}
			})
			// الأموال (٢.٢): الآجل المتأخر
			sweep("finance.Sweep", func(ctx context.Context) {
				if n, err := app.Finance.Sweep(ctx); err != nil {
					log.Printf("finance: sweep: %v", err)
				} else if n > 0 {
					log.Printf("finance: آجل متأخر %d", n)
				}
			})
			// التقييم (٥.٨): تذكير يومي بالسلبي والمشاكل اللي تنتظر التأكيد
			sweep("eval.Sweep", func(ctx context.Context) {
				if n, err := app.Eval.Sweep(ctx); err != nil {
					log.Printf("evaluation: sweep: %v", err)
				} else if n > 0 {
					log.Printf("evaluation: تذكير تأكيد %d", n)
				}
			})
			// التقييم (٠.٦): الشهر اللي فات ينفتح للاعتراض، وبعد المهلة ينقفل
			sweep("eval.MonthSweep", func(ctx context.Context) {
				if op, lk, err := app.Eval.MonthSweep(ctx); err != nil {
					log.Printf("evaluation: month: %v", err)
				} else if op || lk {
					log.Printf("evaluation: شهر — انفتح %v انقفل %v", op, lk)
				}
			})
			// الرواتب (٧.٣): مسودة كشف الشهر اللي فات بعد سكّة ساعات البيت
			sweep("payroll.Sweep", func(ctx context.Context) {
				if made, err := app.Payroll.Sweep(ctx); err != nil {
					log.Printf("payroll: sweep: %v", err)
				} else if made {
					log.Printf("payroll: انسحبت مسودة كشف")
				}
			})
			// المشاريع (٦): الواكف والمهلة اللي فاتت
			sweep("projects.StallSweep", func(ctx context.Context) {
				if st, ms, err := app.Projects.StallSweep(ctx); err != nil {
					log.Printf("projects: stall sweep: %v", err)
				} else if st+ms > 0 {
					log.Printf("projects: واكف %d · مهلة فاتت %d", st, ms)
				}
			})
			// ماتركس (12-10): تذكيرات واقتراحات الفريق بقواعد — كلشي بالسلّم (الافتراضي مطفي)
			sweep("agents.Matrix", func(ctx context.Context) {
				if r, err := app.Agents.MatrixSweep(ctx); err != nil {
					log.Printf("agents: matrix: %v", err)
				} else if r.Reminders+r.Suggestions+r.Outcomes > 0 {
					log.Printf("agents: ماتركس تذكير %d · اقتراح %d · نتيجة %d", r.Reminders, r.Suggestions, r.Outcomes)
				}
			})
		}
	}()

	var h http.Handler = app.Accounts.Authenticate(rt)
	if dir := os.Getenv("WEB_DIR"); dir != "" { // التجربة/النشر بعملية وحدة: الواجهة المبنية من نفس الأصل (الكوكي بلا CORS)
		h = withWeb(h, dir)
		log.Printf("🌐 الواجهة من %s", dir)
	}
	// (12-10) الواجهة القديمة بالمكان الرئيسي (WEB_DIR=oldweb/dist) وواجهة v2 تحت /v2/ — إضافاتنا للمالك من داخل القديمة
	if dir := os.Getenv("WEB2_DIR"); dir != "" {
		h = withWebAt(h, "/v2/", dir)
		log.Printf("🌐 واجهة v2 تحت /v2/ من %s", dir)
	}
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("✅ v2 شغال على :%s (%d مسار)", cfg.Port, len(rt.Routes()))
	log.Fatal(srv.ListenAndServe())
}

// sweep يشغّل شغل دوري واحد بمعزل (مراجعة الهجوم L20): مهلة لكل واحد، وأي panic يتسجل —
// ما يوقف السيرفر ولا الشغل اللي بعده.
// الجولة الثانية: يشتغل بـgoroutine وحده — اللي يعلگ بكود ما يحترم المهلة ننطره لحد المهلة وشوية ونكمل
// بالباقي، والمرات الجاية لنفس الشغل تنعبر لحد ما يخلص (ما يتكدسون).
func sweep(name string, fn func(ctx context.Context)) {
	if _, busy := sweepBusy.LoadOrStore(name, true); busy {
		log.Printf("%s: المرة اللي فاتت بعدها شغالة — نعبرها", name)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sweepLimit)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer sweepBusy.Delete(name)
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				log.Printf("%s: وقع (panic): %v\n%s", name, p, debug.Stack())
			}
		}()
		fn(ctx)
	}()
	select {
	case <-done:
	case <-time.After(sweepLimit + sweepGrace):
		log.Printf("%s: علگ وما احترم المهلة — نكمل بالباقي", name)
	}
}

var (
	sweepLimit = 2 * time.Minute
	sweepGrace = 30 * time.Second
	sweepBusy  sync.Map // اسم الشغل ← بعده شغال
)

// withWeb: /api/ للـAPI، والباقي ملفات web/dist — والمسار اللي مو ملف يرجع index.html (روابط الصفحات).
func withWeb(api http.Handler, dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		webHeaders(w, r)
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// withWebAt واجهة ثانية تحت بادئة (/v2/): ملفاتها، والمسار اللي مو ملف يرجع index.html مالها. الباقي يكمل للي قبلها.
func withWebAt(next http.Handler, prefix, dir string) http.Handler {
	files := http.StripPrefix(strings.TrimSuffix(prefix, "/"), http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path+"/" == prefix {
			http.Redirect(w, r, prefix, http.StatusMovedPermanently)
			return
		}
		if !strings.HasPrefix(r.URL.Path, prefix) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		webHeaders(w, r)
		p := filepath.Join(dir, filepath.Clean("/"+strings.TrimPrefix(r.URL.Path, prefix)))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(r.URL.Path, prefix+"assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// webCSP الواجهة من أصلنا بس، وما تنعرض داخل إطار موقع ثاني (clickjacking). الـstyle المضمّن لازم (React).
const webCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; " +
	"font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// webHeaders مراجعة الهجوم L5، L22: هيدرات الأمان على الواجهة وملفاتها.
func webHeaders(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", webCSP)
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}
