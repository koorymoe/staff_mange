// Package me — «شغلي أنا» على «ون بيس»: أفعال الموظف على نفسه (حضوره، إشعاراته،
// إجازته، تقريره...). أي موظف داخل، والخدمة تشتغل على **صاحب الطلب بس**
// (معرّفه من الجلسة، مو من الطلب) — فما يگدر يسويها باسم غيره.
package me

import (
	"fmt"
	"net/http"

	"staffmange-api/internal/core"
)

const onSelf = " — على نفسه فقط (المعرّف من الجلسة)"

var labels = map[core.Action]string{
	"me.telegram_link":            "يربط حسابه بالتلغرام",
	"me.bot_report":               "يرفع بلاغ من النظام",
	"me.bot_report_clarify":       "يوضّح بلاغه الذي ينتظر توضيحاً",
	"me.profile_survey":           "يملي استمارة ملفه",
	"me.daily_report":             "يرفع تقريره اليومي",
	"me.rating_duty":              "يسلّم واجب التقييم اليومي",
	"me.courier_seen":             "يعلّم رسائل ماتركس إله مقروءة",
	"me.courier_delivered":        "يأكد وصول رسالة ماتركس إله",
	"me.push_subscribe":           "يفعّل إشعارات جهازه",
	"me.push_unsubscribe":         "يطفي إشعارات جهازه",
	"me.checkin":                  "يسجّل حضوره",
	"me.checkout":                 "يسجّل انصرافه",
	"me.attendance_answer":        "يجاوب سؤال الحضور التلقائي إله",
	"me.notification_read":        "يعلّم إشعاره مقروء",
	"me.notifications_read_all":   "يعلّم كل إشعاراته مقروءة",
	"me.privacy_accept":           "يوافق على سياسة الخصوصية",
	"me.attendance_icon_request":  "يطلب أيقونة حضور",
	"me.leave_request":            "يقدّم طلب إجازة إله",
	"me.leave_cancel":             "يلغي طلب إجازته",
	"me.late_excuses":             "يطّلع على أعذار تأخيره وانضباطه",
	"me.peer_note":                "يكتب رأيه بزملائه",
	"me.achievement":              "يسجّل إنجاز إله",
	"me.achievement_voice":        "يرفع فويس لإنجازه",
	"me.extra_task_seen":          "يعلّم مهمة إضافية إله مشافة",
	"me.booking_seen":             "يعلّم حجز موجّه إله مشاف (الرقم الأحمر ينقص)",
	"me.extra_task_start":         "يبدأ مهمة إضافية مكلّف بها",
	"me.extra_task_complete":      "يُنهي مهمة إضافية مكلّف بها",
	"me.justification_answer":     "يجاوب تبرير مطلوب منه",
	"me.peer_followup":            "يتابع ملاحظة كتبها",
	"me.peer_accept":              "يقبل/يرفض نتيجة ملاحظة كتبها",
	"me.workplace_party_followup": "يتابع مشكلة هو طرف فيها",
	"me.story_claim":              "يفتح قصة إله",
	"me.story_advance":            "يكمّل قصة إله",
}

// App المعالجات تنحط بمكانها بـmain (Set)، والتسجيل مرة وحدة بالأخير (Mount).
type App struct {
	routes []route
}

type route struct {
	pattern string
	act     core.Action
	h       http.HandlerFunc
}

func New() *App { return &App{} }

// Set يربط مسار بفعل معروف — فعل مو بالقائمة خطأ برمجي.
func (a *App) Set(pattern string, act core.Action, h http.HandlerFunc) {
	if _, ok := labels[act]; !ok {
		panic(fmt.Sprintf("me: فعل غير معرّف %q", act))
	}
	a.routes = append(a.routes, route{pattern, act, h})
}

func (*App) Name() string { return "me" }

func (*App) Policies() map[core.Action]core.Rule {
	out := map[core.Action]core.Rule{}
	for act, l := range labels {
		out[act] = core.Rule{Label: l + onSelf, Anyone: true}
	}
	return out
}

func (a *App) Routes(r *core.Router) {
	for _, rt := range a.routes {
		r.Handle(rt.pattern, rt.act, rt.h)
	}
}
