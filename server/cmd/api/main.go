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
	"alamani/internal/apps/audit"
	"alamani/internal/apps/org"
	"alamani/internal/apps/system"
	"alamani/internal/core"
	"alamani/internal/platform/config"
	"alamani/internal/platform/db"
)

// mount كل التطبيقات بمكان واحد — التطبيق الجديد ينضاف هنا بسطر.
func mount(rt *core.Router, conn *sql.DB) *accounts.Service {
	acc := accounts.New(conn)
	system.Mount(rt)
	accounts.Mount(rt, acc)
	org.Mount(rt, org.New(conn))
	return acc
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
	// المحرك الحقيقي يجي ويا تطبيق authz. لحد ذاك: كلشي مرفوض إلا العام والمالك و«سجلاته هو».
	rt := core.NewRouter(core.DenyAll{}, audit.Recorder{DB: conn})
	acc := mount(rt, conn)

	if u, p := os.Getenv("OWNER_USERNAME"), os.Getenv("OWNER_PASSWORD"); u != "" && p != "" {
		if made, err := acc.EnsureOwner(context.Background(), u, "المالك", p); err != nil {
			log.Fatal("⛔ حساب المالك: ", err)
		} else if made {
			log.Printf("👑 انفتح حساب المالك: %s", u)
		}
	}

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: acc.Authenticate(rt), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("✅ v2 شغال على :%s (%d مسار)", cfg.Port, len(rt.Routes()))
	log.Fatal(srv.ListenAndServe())
}
