// الـAPI الواحد لنظام الأماني v2: النظام، وتطبيق الزبائن، والوكلاء، والشركاء.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/attendance"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/authz"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/leaves"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/org"
	"alamani/internal/apps/profile"
	"alamani/internal/apps/remotehours"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/system"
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
	app.Attendance.Leaves = app.Leaves // الدوام ياخذ الإجازات المعتمدة من تطبيقها
	return app
}

// mount كل التطبيقات بمكان واحد — التطبيق الجديد ينضاف هنا بسطر.
func mount(rt *core.Router, app *App) {
	system.Mount(rt)
	accounts.Mount(rt, app.Accounts)
	org.Mount(rt, app.Org)
	authz.Mount(rt, app.Authz)
	geo.Mount(rt, app.Geo)
	profile.Mount(rt, app.Profile)
	notifications.Mount(rt, app.Notify)
	settings.Mount(rt, app.Settings)
	workflow.Mount(rt, app.Workflow)
	attendance.Mount(rt, app.Attendance)
	leaves.Mount(rt, app.Leaves)
	remotehours.Mount(rt, app.Remote)
	customers.Mount(rt, app.Customers)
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
	app := build(conn, cfg.FilesDir)
	rt := core.NewRouter(app.Engine, audit.Recorder{DB: conn})
	mount(rt, app)

	if u, p := os.Getenv("OWNER_USERNAME"), os.Getenv("OWNER_PASSWORD"); u != "" && p != "" {
		if made, err := app.Accounts.EnsureOwner(context.Background(), u, "المالك", p); err != nil {
			log.Fatal("⛔ حساب المالك: ", err)
		} else if made {
			log.Printf("👑 انفتح حساب المالك: %s", u)
		}
	}

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: app.Accounts.Authenticate(rt), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("✅ v2 شغال على :%s (%d مسار)", cfg.Port, len(rt.Routes()))
	log.Fatal(srv.ListenAndServe())
}
