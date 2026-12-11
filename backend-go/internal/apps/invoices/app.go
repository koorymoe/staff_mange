// Package invoices — فواتير الليدرية والخدمات ودفعات المشاريع على «ون بيس».
// كل حارس قديم صار قاعدة بنفس المعنى، ومنع التكرار (idem) باقي على كل كتابة فلوس.
package invoices

import (
	"net/http"

	"staffmange-api/internal/core"
)

type Deps struct {
	// IsBookingManager مسؤول خدمة الحجز (PaperworkGuard.IsBookingManager)
	IsBookingManager func(employeeID, bookingID string) (bool, error)
	// IsBookingLeader ليدر هذا الحجز بالتعريف الموحّد (PaperworkGuard.IsBookingLeader)
	IsBookingLeader func(employeeID, bookingID string) (bool, error)
}

// bookingLeader (12-04 بلاغ #69) ليدر **الحجز الي بالطلب** — الفني الي صار ليدر
// مهمته يسوي ورق هذا الحجز بس. چان القرار «ليدر عام؟» وبس، فيطلعله زر
// «باقي عليك الفاتورة» و٤٠٣ عند الحفظ (وكل ٤٠٣ مخالفة تقرّب قفل حسابه).
func (d Deps) bookingLeader(a *core.Actor, r *http.Request) bool {
	if d.IsBookingLeader == nil {
		return false
	}
	ok, err := d.IsBookingLeader(a.ID, core.BodyField(r, "bookingId"))
	return err == nil && ok
}

// basketPerms سلة الليدر — نفس requireLeaderBasket القديم
var basketPerms = []string{"leader_basket", "finance", "finance_audit", "invoice_gps", "invoice_dashcam", "invoice_internal", "leader_invoices_view", "monitoring"}

func New(d Deps) *core.SetApp {
	basket := func(l string) core.Rule { return core.LeaderPermRule(l, basketPerms...) }
	finance := func(l string) core.Rule { return core.RolePermRule(l, []string{"ADMIN", "FINANCE"}, "finance_audit") }
	monInbox := func(l string) core.Rule {
		return core.RolePermRule(l, []string{"ADMIN", "MONITOR"}, "monitoring", "auditing", "mon_inbox")
	}
	cost := func(l string) core.Rule { return core.LeaderPermRule(l, "execution_cost") }
	byHandler := func(l string) core.Rule {
		return core.Rule{Label: l + " — القرار بالمعالج (authz.ProjectPayments…)", Anyone: true}
	}
	return core.NewSetApp("invoices", map[core.Action]core.Rule{
		"invoices.list":      basket("يطّلع على فواتير الليدرية"),
		"invoices.page":      basket("يطّلع على صفحة فواتير"),
		"invoices.view":      basket("يطّلع على فاتورة"),
		"invoices.by_number": basket("يدوّر فاتورة برقمها"),
		"invoices.create": {Label: "يسجّل فاتورة حجز — الليدر أو ليدر هذا الحجز أو مسؤول خدمة الحجز (bookingId من الطلب)", Check: func(a *core.Actor, r *http.Request) bool {
			if a.IsLeader() || d.bookingLeader(a, r) {
				return true
			}
			ok, err := d.IsBookingManager(a.ID, core.BodyField(r, "bookingId"))
			return err == nil && ok
		}},
		"invoices.create_service": core.RolePermRule("يسجّل فاتورة GPS/داش كام", []string{"ADMIN", "OWNER"}, "invoice_gps", "invoice_dashcam"),
		"invoices.create_manual":  core.RolePermRule("يسجّل فاتورة بكلفة يدوية", []string{"ADMIN", "OWNER"}, "invoice_manual"),
		// (ع): «لازم الليدر يسوي فاتورة حتى للحجوزات داخل الشركة — ياما يقدرها إداري الكوادر ياما الليدر»
		"invoices.create_internal": {Label: "يسجّل فاتورة شغل داخلي — إداري الكوادر أو صاحب الصلاحية أو ليدر هذا الحجز", Check: func(a *core.Actor, r *http.Request) bool {
			return a.HasRole("ADMIN", "HR_COORDINATOR") || a.Can("coordinator", "invoice_internal") || d.bookingLeader(a, r)
		}},
		// الحساب قبل الحفظ: ليدر هذا الحجز يحسب فاتورته (الشاشة ترسل bookingId ويا البنود)
		"invoices.estimate": {Label: "يحسب كلفة تقديرية (مع شرط التسليم الناقص) — الليدر أو صاحب الصلاحية أو ليدر هذا الحجز", Check: func(a *core.Actor, r *http.Request) bool {
			return a.IsLeader() || a.Can("execution_cost") || d.bookingLeader(a, r)
		}},
		"invoices.camera_cost":          cost("يحسب كلفة كاميرات"),
		"invoices.camera_options":       cost("يطّلع على خيارات كلفة الكاميرات"),
		"invoices.late":                 monInbox("يطّلع على الفواتير المتأخرة"),
		"invoices.monitor_decide":       monInbox("يقرّر على فاتورة بصندوق المراقب"),
		"invoices.approve":              finance("يعتمد فاتورة"),
		"invoices.audit":                finance("يدقق فاتورة"),
		"invoices.monitor_request":      finance("يحوّل فاتورة للمراقب"),
		"invoices.revoke":               finance("يسحب اعتماد فاتورة"),
		"invoices.delete_request":       finance("يطلب حذف فاتورة"),
		"invoices.delete_requests":      finance("يطّلع على طلبات حذف الفواتير"),
		"invoices.no_number":            finance("يطّلع على المعتمدة بلا رقم"),
		"invoices.set_number":           finance("يحط رقم الفاتورة الخارجي"),
		"invoices.adjust":               finance("يعدّل مبلغ فاتورة"),
		"invoices.adjustments":          core.RolePermRule("يطّلع على تعديلات فاتورة", []string{"ADMIN", "OWNER", "FINANCE", "MONITOR"}, "leader_invoices_view", "finance", "monitoring", "auditing"),
		"invoices.return":               {Label: "يُرجع فاتورة للمحاسب", OwnerOnly: true},
		"invoices.delete_decide":        {Label: "يقرّر على طلب حذف فاتورة", OwnerOnly: true},
		"invoices.project_payments":     byHandler("يطّلع على دفعات مشروع"),
		"invoices.project_payment_add":  byHandler("يسجّل دفعة مشروع"),
		"invoices.project_payment_ok":   byHandler("يأكد دفعة"),
		"invoices.project_payment_void": byHandler("يلغي دفعة"),
		"invoices.payments_overview":    byHandler("يطّلع على فلوس كل المشاريع"),
		"invoices.payments_audit":       byHandler("يطّلع على سجل الدفعات (المالك)"),
		"invoices.payment_amount":       byHandler("يصحّح مبلغ دفعة (المالك)"),
	})
}
