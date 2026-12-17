package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/repository"
)

// ═══ 🎯 ماتركس يسوي إجراءات بالمحادثة (ع — ١٢-١٧) ═══
// «اريد ماتركس يكدر يسوي اي اجراء داخل النظام: حجز، تنسيق، توجيه، مهمة. اريده يكدر
// يسويهن كلهن». نفس قاعدة عروض الأسعار بالضبط:
//   - كل أداة تنبني بس إذا الموظف عنده صلاحية مجالها وقت هالرسالة (تُقرأ من القاعدة
//     كل مرة). المنصب لو تغيّر، الأدوات تتغيّر فوراً بلا أسماء ثابتة.
//   - التنفيذ بنفس مسار الواجهة العادية (BookingService عبر أوامر ماتركس،
//     ExtraTask، الإشعارات). فماتركس ما ينطي الموظف أكثر من صلاحيته — بس يسهّل الي
//     يكدر يسويه أصلاً بإيده من الشاشة. وكله قابل للتراجع من شاشته.
//   - كلها كتابة، فتنسجل بـAgentActionLog (مو بقائمة agentReadOnly).
//
// الأدوات:
//   حجز/تنسيق (صلاحية coordinator أو crew_management):
//     booking_schedule     — يثبّت أو يغيّر موعد حجز.
//     booking_assign_crew  — يكلّف كادر لحجز (اقتراح المحرك أو موظف محدد).
//     booking_coordinate   — ينسّق كادر يوم كامل (كل حجز مثبّت بلا كادر).
//   توجيه المهام (صلاحية extra_tasks_assign، ومحصورة بنطاق التوجيه — منو يكدر يوجّهله):
//     assignable_people    — (قراءة) منو ضمن نطاقه، برموز موظف#n.
//     assign_task          — يوجّه مهمة لموظف.
//     send_directive       — يوجّه/ينبّه موظف برسالة من الإدارة.
//
// 🔐 الخصوصية: الأسماء ما تطلع للذكاء (موظف#n)، وماكو رواتب ولا هواتف بأي أداة.
// 🔴 ما بيه خصم نقاط ولا غرامات هنا — «النقاط بالقواعد حصراً» (AGENTS.md). الخصم يبقى
//    بأوامر المالك/المدير وقواعد الخصم، مو بإجراءات الموظف العادي.

// ActionDeps الخدمات الي تنفّذ إجراءات ماتركس — نفس مسارات الواجهة.
type ActionDeps struct {
	Orders  *MatrixOrderService             // تثبيت/تكليف/تنسيق الحجوزات (نفس مسار المنسّق)
	Tasks   *repository.ExtraTaskRepository // توجيه المهام
	Notif   *repository.NotificationRepository
	Targets *repository.PermissionTargetRepository // نطاق التوجيه (منو يكدر يوجّهله)
}

// SetActionDeps يربط خدمات الإجراءات بالوكيل (يُستدعى بعد بناء MatrixOrderService).
func (a *MatrixAgent) SetActionDeps(d ActionDeps) { a.actions = d }

// actionTaskPerm صلاحية توجيه المهام (نفس extra_task_handler.extraTasksPerm).
const actionTaskPerm = "extra_tasks_assign"

// permAny: الموظف عنده وحدة من هالصلاحيات؟
func permAny(perms []string, need ...string) bool {
	for _, p := range perms {
		for _, n := range need {
			if p == n {
				return true
			}
		}
	}
	return false
}

func actionStr(in map[string]any, k string) string { v, _ := in[k].(string); return strings.TrimSpace(v) }

func joinLink(res, link string) string {
	if strings.TrimSpace(link) != "" {
		return res + " (" + link + ")"
	}
	return res
}

// actionTools أدوات الإجراءات لهالموظف وقت هالرسالة. top = مالك/مدير (كل شي).
// perms = صلاحيات الموظف المقروءة من القاعدة هالطلب.
func (a *MatrixAgent) actionTools(userID string, top bool, perms []string) []agentTool {
	if a.actions.Orders == nil {
		return nil // الديبس ما انربطت (اختبارات بلا main) — بلا أدوات إجراءات
	}
	out := []agentTool{}
	if top || permAny(perms, "coordinator", "crew_management") {
		out = append(out, a.bookingActionTools(userID)...)
	}
	if (top || permAny(perms, actionTaskPerm)) && a.actions.Tasks != nil {
		out = append(out, a.peopleActionTools(userID, top)...)
	}
	return out
}

// bookingActionTools تثبيت/تكليف/تنسيق — تنفّذ فوراً بنفس مسار شاشة التنسيق.
func (a *MatrixAgent) bookingActionTools(userID string) []agentTool {
	codeProp := map[string]any{"type": "string", "description": "كود الحجز مثل B120"}
	exec := func(act OrderAction) (string, error) {
		res, link, err := a.actions.Orders.execBooking(userID, act)
		if err != nil {
			return "", err
		}
		return joinLink(res, link), nil
	}
	return []agentTool{{
		Name: "booking_assign_crew",
		Desc: "يكلّف كادر لحجز مثبّت بموعد وينفّذ فوراً: بلا employee = أحسن كادر فاضي من محرك الاقتراح (ليدر + فنيين)؛ ويا employee (رمز موظف#n) = هذا الموظف بالذات. نفس مسار شاشة التنسيق، وقابل للتراجع منها. استعمله بس إذا الموظف طلب التكليف صراحة.",
		Props: map[string]any{"booking": codeProp,
			"employee": map[string]any{"type": "string", "description": "اختياري — رمز موظف#n"}},
		Req: []string{"booking"},
		Run: func(in map[string]any, names *nameMask) (string, error) {
			id, name := "", ""
			if ref := actionStr(in, "employee"); ref != "" {
				if id, name = names.Resolve(ref); id == "" {
					return "", errors.New("ما لكيت هذا الموظف — استعمل رمز موظف#n من أدوات القراءة")
				}
			}
			act, err := a.actions.Orders.proposeCrew(actionStr(in, "booking"), id, name)
			if err != nil {
				return "", err
			}
			return exec(act)
		},
	}, {
		Name:  "booking_schedule",
		Desc:  "يثبّت أو يغيّر موعد حجز وينفّذ فوراً. at بتوقيت بغداد YYYY-MM-DDTHH:MM إذا الموظف حدد وقت؛ بلاه = أقرب وقت فاضي بجدول الكوادر. الحجز الي بعده مو مثبّت يتثبّت بهالموعد.",
		Props: map[string]any{"booking": codeProp, "at": map[string]any{"type": "string"}},
		Req:   []string{"booking"},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			act, err := a.actions.Orders.proposeSchedule(actionStr(in, "booking"), actionStr(in, "at"))
			if err != nil {
				return "", err
			}
			return exec(act)
		},
	}, {
		Name:  "booking_coordinate",
		Desc:  "«نسّق حجوزات اليوم الفلاني»: يكلّف كادر لكل حجز مثبّت بلا كادر بذاك اليوم (بلا تعارض بيناتهن) وينفّذ. day بصيغة YYYY-MM-DD.",
		Props: map[string]any{"day": map[string]any{"type": "string"}},
		Req:   []string{"day"},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			acts, msg, err := a.actions.Orders.proposeCoordinate(actionStr(in, "day"))
			if err != nil {
				return "", err
			}
			done, failed := 0, 0
			for _, act := range acts {
				if _, _, err := a.actions.Orders.execBooking(userID, act); err != nil {
					failed++
				} else {
					done++
				}
			}
			if len(acts) > 0 {
				msg += fmt.Sprintf(" نفّذت %d تكليف", done)
				if failed > 0 {
					msg += fmt.Sprintf(" وفشل %d (يحتاج المنسّق)", failed)
				}
				msg += "."
			}
			return msg, nil
		},
	}}
}

// peopleActionTools توجيه المهام والتوجيهات — محصورة بنطاق الموظف.
func (a *MatrixAgent) peopleActionTools(userID string, top bool) []agentTool {
	// نفس mayAssignTo بالمعالج: غير محدَّد النطاق = الكل؛ خطأ القراءة = لا (يضيّق).
	inScope := func(targetID string) bool {
		if top || a.actions.Targets == nil {
			return true
		}
		ok, err := a.actions.Targets.Allows(userID, actionTaskPerm, targetID)
		return err == nil && ok
	}
	resolve := func(names *nameMask, ref string) (string, string, error) {
		id, name := names.Resolve(ref)
		if id == "" {
			return "", "", errors.New("ما لكيت هذا الموظف — شوف assignable_people واستعمل رمز موظف#n")
		}
		if !inScope(id) {
			return "", "", errors.New("هذا الموظف خارج نطاق توجيهك — ما تكدر توجّهله")
		}
		return id, name, nil
	}
	return []agentTool{{
		Name: "assignable_people",
		Desc: "منو تكدر توجّهله مهمة أو توجيه (ضمن نطاقك): يرجّع الموظفين بمناصبهم برموز موظف#n. استعمله أول حتى تعرف الرمز قبل assign_task أو send_directive.",
		Run: func(_ map[string]any, _ *nameMask) (string, error) {
			return a.assignablePeople(userID, top)
		},
	}, {
		Name:  "assign_task",
		Desc:  "يوجّه مهمة لموظف ضمن نطاقك وينفّذ فوراً (تطلعله بـ«مهامي» ويوصله إشعار). employee = رمز موظف#n. days = موعد التسليم بالأيام (١–٣٠، افتراضي ٣).",
		Props: map[string]any{"employee": map[string]any{"type": "string", "description": "رمز موظف#n"},
			"title":   map[string]any{"type": "string", "description": "عنوان المهمة"},
			"details": map[string]any{"type": "string", "description": "تفاصيل (اختياري)"},
			"days":    map[string]any{"type": "integer"}},
		Req: []string{"employee", "title"},
		Run: func(in map[string]any, names *nameMask) (string, error) {
			id, name, err := resolve(names, actionStr(in, "employee"))
			if err != nil {
				return "", err
			}
			title := actionStr(in, "title")
			if title == "" {
				return "", errors.New("اكتب عنوان المهمة")
			}
			d := 3
			if v, ok := in["days"].(float64); ok && int(v) >= 1 && int(v) <= 30 {
				d = int(v)
			}
			due := time.Now().AddDate(0, 0, d)
			if _, err := a.actions.Tasks.CreateFor(title, actionStr(in, "details"), id, userID, due); err != nil {
				return "", err
			}
			return fmt.Sprintf("انطيت مهمة «%s» لـ%s، موعدها %s.", title, name, due.In(baghdad).Format("2006-01-02")), nil
		},
	}, {
		Name:  "send_directive",
		Desc:  "يوجّه/ينبّه موظف ضمن نطاقك برسالة من الإدارة (يوصله إشعار فوراً). employee = رمز موظف#n.",
		Props: map[string]any{"employee": map[string]any{"type": "string", "description": "رمز موظف#n"},
			"message": map[string]any{"type": "string", "description": "نص التوجيه"}},
		Req: []string{"employee", "message"},
		Run: func(in map[string]any, names *nameMask) (string, error) {
			id, name, err := resolve(names, actionStr(in, "employee"))
			if err != nil {
				return "", err
			}
			msg := actionStr(in, "message")
			if msg == "" {
				return "", errors.New("اكتب نص التوجيه")
			}
			if err := a.actions.Notif.Create(id, "MATRIX_ORDER", "🎯 توجيه من الإدارة: "+msg); err != nil {
				return "", err
			}
			return "وصل التوجيه لـ" + name + ".", nil
		},
	}}
}

// assignablePeople الموظفين ضمن نطاق التوجيه (اسم + منصب بس، بلا راتب ولا هاتف).
func (a *MatrixAgent) assignablePeople(userID string, top bool) (string, error) {
	const cols = `name, COALESCE(NULLIF("jobTitle", ''), NULLIF(position, ''), role, '') AS position`
	type row struct {
		Name     string `db:"name"`
		Position string `db:"position"`
	}
	rows := []row{}
	all := top || a.actions.Targets == nil
	var ids []string
	if !all {
		var err error
		if all, ids, err = a.actions.Targets.AllowedEmployeeIDs(userID, actionTaskPerm); err != nil {
			return "", errors.New("تعذّر جلب نطاقك")
		}
	}
	if all {
		if err := a.db.Select(&rows, `SELECT `+cols+` FROM "Employee"
			WHERE status = 'ACTIVE' AND role NOT IN ('ADMIN', 'OWNER') ORDER BY name LIMIT 200`); err != nil {
			return "", err
		}
	} else {
		if len(ids) == 0 {
			return "ماكو أحد ضمن نطاق توجيهك.", nil
		}
		q, args, err := sqlx.In(`SELECT `+cols+` FROM "Employee" WHERE id IN (?) AND status = 'ACTIVE' ORDER BY name`, ids)
		if err != nil {
			return "", err
		}
		if err := a.db.Select(&rows, a.db.Rebind(q), args...); err != nil {
			return "", err
		}
	}
	if len(rows) == 0 {
		return "ماكو أحد ضمن نطاق توجيهك.", nil
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("- ")
		b.WriteString(r.Name)
		if r.Position != "" {
			b.WriteString(" (" + r.Position + ")")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}
