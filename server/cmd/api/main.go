// الـAPI الواحد لنظام الأماني v2: النظام، وتطبيق الزبائن، والوكلاء، والشركاء.
package main

import (
	"log"
	"net/http"
	"time"

	"alamani/internal/apps/system"
	"alamani/internal/core"
	"alamani/internal/platform/config"
)

// mount كل التطبيقات بمكان واحد — التطبيق الجديد ينضاف هنا بسطر.
func mount(rt *core.Router) {
	system.Mount(rt)
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("⛔ ", err)
	}
	// المحرك الحقيقي يجي ويا تطبيق authz. لحد ذاك: كلشي مرفوض إلا العام والمالك.
	rt := core.NewRouter(core.DenyAll{}, nil)
	mount(rt)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: rt, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("✅ v2 شغال على :%s (%d مسار)", cfg.Port, len(rt.Routes()))
	log.Fatal(srv.ListenAndServe())
}
