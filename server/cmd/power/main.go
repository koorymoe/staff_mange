// نظام المولدات والكهرباء — نظام مستقل بذاته (مو جزء من نظام الشركة).
//
// نفس المستودع ونفس الأساس (الدخول، الصلاحيات، التدقيق، الملفات)، بس:
//   - قاعدة بيانات خاصة بيه (DATABASE_URL ثاني) — بيها جداول الأساس والمولدات بس
//   - حسابات ومالك خاصين بيه، وكوكي جلسة باسم ثاني (pwr_session)
//   - واجهة خاصة بيه (web/power → web/dist-power)
//
// التشغيل: docs/POWER-STANDALONE.md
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
	"time"

	_ "github.com/lib/pq"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/authz"
	"alamani/internal/apps/files"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/org"
	"alamani/internal/apps/power"
	"alamani/internal/apps/profile"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/system"
	"alamani/internal/core"
	"alamani/internal/platform/config"
	"alamani/internal/platform/db"
)

// App خدمات النظام المستقل.
type App struct {
	Accounts *accounts.Service
	Engine   *authz.Engine
	Authz    *authz.Service
	Org      *org.Service
	Geo      *geo.Service
	Profile  *profile.Service
	Notify   *notifications.Service
	Files    *files.Service
	Settings *settings.Service
	Power    *power.Service
}

func build(conn *sql.DB, filesDir string) *App {
	eng := authz.NewEngine(conn)
	o := org.New(conn)
	o.Guard = eng
	app := &App{Accounts: accounts.New(conn), Engine: eng, Authz: authz.New(conn, eng), Org: o, Geo: &geo.Service{DB: conn},
		Profile: profile.New(conn, eng), Notify: notifications.NewService(conn), Files: files.New(conn, filesDir), Settings: &settings.Service{DB: conn}}
	app.Profile.Files = app.Files
	app.Power = power.New(conn, app.Files)
	return app
}

// mount مسارات النظام المستقل: الأساس اللي يحتاجه + المولدات والكهرباء. ماكو أي تطبيق ثاني من الشركة.
func mount(rt *core.Router, app *App) {
	system.Mount(rt)
	accounts.Mount(rt, app.Accounts)
	org.Mount(rt, app.Org)
	authz.Mount(rt, app.Authz)
	geo.Mount(rt, app.Geo)
	profile.Mount(rt, app.Profile)
	notifications.Mount(rt, app.Notify)
	settings.Mount(rt, app.Settings)
	audit.Mount(rt, app.Accounts.DB)
	power.Mount(rt, app.Power)
}

func main() {
	if os.Getenv("PORT") == "" {
		_ = os.Setenv("PORT", "4200") // نظام الشركة على 4100 — هذا على منفذه
	}
	accounts.CookieName = "pwr_session"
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
	if err := audit.SetTrustedProxies(os.Getenv("TRUSTED_PROXIES")); err != nil {
		log.Fatal("⛔ ", err)
	}
	app := build(conn, cfg.FilesDir)
	app.Accounts.SetLoginKey(cfg.JWTSecret)
	rt := core.NewRouter(app.Engine, audit.Recorder{DB: conn})
	mount(rt, app)

	if u, p := os.Getenv("OWNER_USERNAME"), os.Getenv("OWNER_PASSWORD"); u != "" && p != "" {
		if made, err := app.Accounts.EnsureOwner(context.Background(), u, "مدير نظام المولدات", p); err != nil {
			log.Fatal("⛔ حساب المالك: ", err)
		} else if made {
			log.Printf("👑 انفتح حساب المالك: %s", u)
		}
	}

	// الذكاء (POWER ٩): يخطط ويوزّع ويذكّر ويصعّد — كل 10 دقايق، وأول مرة بعد دقيقة من التشغيل
	go func() {
		time.Sleep(time.Minute)
		for {
			sweep(app.Power)
			time.Sleep(10 * time.Minute)
		}
	}()

	var h http.Handler = app.Accounts.Authenticate(rt)
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		h = withWeb(h, dir)
		log.Printf("🌐 الواجهة من %s", dir)
	}
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("⚡ نظام المولدات والكهرباء شغال على :%s (%d مسار)", cfg.Port, len(rt.Routes()))
	log.Fatal(srv.ListenAndServe())
}

func sweep(p *power.Service) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	defer func() {
		if x := recover(); x != nil {
			log.Printf("power.Sweep: وقع (panic): %v\n%s", x, debug.Stack())
		}
	}()
	if r, err := p.Sweep(ctx); err != nil {
		log.Printf("power: sweep: %v", err)
	} else if r.Planned+r.Assigned+r.Reminded+r.Reassigned+r.Escalated+r.Alerts > 0 {
		log.Printf("power: خطط %d · وزّع %d · ذكّر %d · نقل %d · صعّد %d · تنبيه %d", r.Planned, r.Assigned, r.Reminded, r.Reassigned, r.Escalated, r.Alerts)
	}
}

// withWeb: /api/ للـAPI، والباقي ملفات الواجهة — والمسار اللي مو ملف يرجع index.html. (نفس cmd/api)
func withWeb(api http.Handler, dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", webCSP)
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			h.Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fs.ServeHTTP(w, r)
	})
}

const webCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; " +
	"font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
