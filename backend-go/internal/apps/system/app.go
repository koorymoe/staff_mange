// Package system — أول تطبيق على «ون بيس»: شاشة تدقيق الصلاحيات.
// (دازاي 11-10: «هاي الأشياء مهمة جداً، إذا نريد ندقق بيهن»)
package system

import (
	"encoding/json"
	"github.com/jmoiron/sqlx"
	"net/http"

	"staffmange-api/internal/core"
	"staffmange-api/internal/model"
)

// Deps معالجات قديمة تنتقل تحت قواعد النواة (المنطق نفسه، الحارس صار هنا).
type Deps struct {
	SetSwitch http.HandlerFunc
	DB        *sqlx.DB // لوحة الأدمن التلقائية (قراءة بس)
}

type App struct {
	router *core.Router
	deps   Deps
}

func New(d Deps) *App { return &App{deps: d} }

func (*App) Name() string { return "system" }

func (*App) Policies() map[core.Action]core.Rule {
	return map[core.Action]core.Rule{
		"system.matrix":       {Label: "يطّلع على مصفوفة الصلاحيات (كل فعل، ومن يقدر عليه، ومساراته)", OwnerOnly: true},
		"system.admin_tables": {Label: "يطّلع على جداول قاعدة البيانات (لوحة الأدمن — قراءة فقط)", OwnerOnly: true},
		"system.admin_rows":   {Label: "يتصفّح جدول بقاعدة البيانات (الأسرار مخفية — قراءة فقط)", OwnerOnly: true},
		"system.admin_edit":   {Label: "يعدّل صف بقاعدة البيانات من لوحة الأدمن (يُسجَّل — السجلات ممنوعة، والفلوس للمالك)", OwnerOnly: true},
		"system.admin_create": {Label: "يضيف صف بقاعدة البيانات من لوحة الأدمن (يُسجَّل)", OwnerOnly: true},
		"system.admin_log":    {Label: "يطّلع على سجل تعديلات لوحة الأدمن", OwnerOnly: true},
		// الإنطاء نفسه بيد المالك وحده — ما ينعطى
		"system.my_grants":         {Label: "يطّلع على صلاحيات المالك الممنوحة له (للواجهة)", Anyone: true},
		"system.owner_grants_view": {Label: "يطّلع على صلاحيات المالك الممنوحة لمديري النظام", OwnerOnly: true, NoDelegate: true},
		"system.owner_grants_set":  {Label: "يمنح/يسحب صلاحيات المالك من مدير نظام", OwnerOnly: true, NoDelegate: true},
		// المالك دايماً، ومدير النظام بس بالمفاتيح المسموحة له
		"system.switch_set": {Label: "يشغّل/يطفي مفتاح بالنظام", Strict: true, Check: func(a *core.Actor, r *http.Request) bool {
			return a.Owner() || (a.Role == "ADMIN" && model.SystemSwitchAdminAllowed(r.PathValue("key")))
		}},
	}
}

func (a *App) Routes(r *core.Router) {
	a.router = r
	r.Handle("PUT /api/system/switches/{key}", "system.switch_set", a.deps.SetSwitch)
	r.Handle("GET /api/core/my-grants", "system.my_grants", a.myGrants)
	r.Handle("GET /api/core/owner-grants", "system.owner_grants_view", a.grantsView)
	r.Handle("PUT /api/core/owner-grants/{employeeId}", "system.owner_grants_set", a.grantsSet)
	r.Handle("GET /api/core/admin/tables", "system.admin_tables", a.adminTables)
	r.Handle("GET /api/core/admin/tables/{table}", "system.admin_rows", a.adminRows)
	r.Handle("PUT /api/core/admin/tables/{table}/rows", "system.admin_edit", a.adminUpdate)
	r.Handle("POST /api/core/admin/tables/{table}/rows", "system.admin_create", a.adminCreate)
	r.Handle("GET /api/core/admin/log", "system.admin_log", a.adminEditLog)
	r.Handle("GET /api/core/matrix", "system.matrix", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"actions": a.router.Matrix(), "routes": a.router.Routes()})
	})
}
