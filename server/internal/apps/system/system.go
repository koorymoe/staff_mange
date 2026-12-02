// Package system — صحة السيرفر وكتالوج الأفعال. أول تطبيق، ومثال لشكل أي تطبيق.
package system

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

var (
	ActHealth  = core.Define(core.ActionDef{Code: "system.health", LabelAr: "فحص إن السيرفر شغال (عام: يحتاجه المراقب الخارجي)", Public: true})
	ActCatalog = core.Define(core.ActionDef{Code: "system.catalog", LabelAr: "يشوف كل أفعال النظام ووصفها (شاشة الصلاحيات)",
		Unscoped: "قائمة الأفعال نفسها — ما بيها بيانات ناس ولا وحدات"})
)

func Mount(rt *core.Router) {
	rt.Handle("GET /api/v1/system/health", ActHealth, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	rt.Handle("GET /api/v1/system/catalog", ActCatalog, func(w http.ResponseWriter, r *http.Request) {
		type row struct {
			Code   core.Action `json:"code"`
			Label  string      `json:"label"`
			Public bool        `json:"public"`
		}
		out := []row{}
		for _, d := range core.Catalog() {
			out = append(out, row{d.Code, d.LabelAr, d.Public})
		}
		httpx.JSON(w, http.StatusOK, out)
	})
}
