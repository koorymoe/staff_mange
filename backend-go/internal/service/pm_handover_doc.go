package service

// ═══ 📦 مركز القيادة ← ملف التسليم والضمانات (الموجة الثانية، الوحدة ٢٤) ═══
// كل ما يُسلَّم للزبون مع المشروع برقم HD-NNN: المخططات كما نُفذت، أدلة التشغيل، تقارير الفحص،
// ضمانات المصنّع (الأرقام التسلسلية وفترة الضمان)، التدريب، المفاتيح، المواد الاحتياطية.
// بالانتظار ← استُلم من المورد أو المقاول ← سُلّم للزبون (لمن ومتى)، أو أُعفي باتفاق (بسبب).
// «القائمة المعتادة» تضيف البنود الشائعة حسب نوع المشروع وتتخطى الموجود. الإنذارات تنبيه فقط:
// مشروع متسلَّم وبنود مطلوبة ما وصلت الزبون، وضمان مصنّع ينتهي قريباً (للمتابعة والصيانة).
// ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع وبنفس المعاملة.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmHandoverKinds = []string{"as_built", "om_manual", "test_report", "warranty", "certificate", "training", "keys", "spares", "other"}

// pmWarrantySoon كم يوم قبل انتهاء ضمان المصنّع يبدأ التنبيه.
const pmWarrantySoon = 60

type PmHandoverDoc struct {
	ID            string     `db:"id" json:"id"`
	Code          string     `db:"code" json:"code"`
	Kind          string     `db:"kind" json:"kind"`
	Title         string     `db:"title" json:"title"`
	Required      bool       `db:"required" json:"required"`
	Source        *string    `db:"source" json:"source"`
	Status        string     `db:"status" json:"status"`
	ReceivedOn    *string    `db:"receivedOn" json:"receivedOn"`
	DeliveredOn   *string    `db:"deliveredOn" json:"deliveredOn"`
	DeliveredTo   *string    `db:"deliveredTo" json:"deliveredTo"`
	WaiveNote     *string    `db:"waiveNote" json:"waiveNote"`
	Serials       *string    `db:"serials" json:"serials"`
	WarrantyFrom  *string    `db:"warrantyFrom" json:"warrantyFrom"`
	WarrantyUntil *string    `db:"warrantyUntil" json:"warrantyUntil"`
	WarrantyLeft  *int       `db:"warrantyLeft" json:"warrantyLeft"` // أيام باقية على ضمان المصنّع (سالب = انتهى)
	Note          *string    `db:"note" json:"note"`
	CreatedBy     string     `db:"createdByName" json:"createdByName"`
	CreatedAt     time.Time  `db:"createdAt" json:"createdAt"`
	VoidedAt      *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason    *string    `db:"voidReason" json:"voidReason"`
}

type PmHandoverSummary struct {
	Required     int `json:"required"`     // البنود المطلوبة الفعّالة (غير المعفاة)
	Delivered    int `json:"delivered"`    // منها سُلّم للزبون
	Received     int `json:"received"`     // عندنا وما سُلّم بعد
	Pending      int `json:"pending"`      // بانتظار المورد أو المقاول
	Waived       int `json:"waived"`       // معفاة باتفاق
	Warranties   int `json:"warranties"`   // ضمانات مصنّع سارية
	WarrantySoon int `json:"warrantySoon"` // تنتهي خلال 60 يوماً
}

type PmHandoverDocs struct {
	Docs         []PmHandoverDoc   `json:"docs"`
	Summary      PmHandoverSummary `json:"summary"`
	HandoverDate *string           `json:"handoverDate"`
}

func pmHandoverCode(a string) string { return `'HD-' || lpad(` + a + `.seq::text, 3, '0')` }

// HandoverDocs ملف تسليم المشروع: بالترتيب، والملغاة بالأخير.
func (s *PmService) HandoverDocs(projectID string) (*PmHandoverDocs, error) {
	out := &PmHandoverDocs{Docs: []PmHandoverDoc{}}
	if err := s.db.Get(&out.HandoverDate, `SELECT to_char("handoverDate",'YYYY-MM-DD') FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	if err := s.db.Select(&out.Docs, `SELECT d.id, `+pmHandoverCode("d")+` AS code, d.kind, d.title, d.required, d.source, d.status,
		to_char(d."receivedOn",'YYYY-MM-DD') AS "receivedOn", to_char(d."deliveredOn",'YYYY-MM-DD') AS "deliveredOn", d."deliveredTo", d."waiveNote",
		d.serials, to_char(d."warrantyFrom",'YYYY-MM-DD') AS "warrantyFrom", to_char(d."warrantyUntil",'YYYY-MM-DD') AS "warrantyUntil",
		(d."warrantyUntil" - $2::date) AS "warrantyLeft", d.note, e.name AS "createdByName", d."createdAt", d."voidedAt", d."voidReason"
		FROM "PmHandoverDoc" d JOIN "Employee" e ON e.id=d."createdById"
		WHERE d."projectId"=$1 ORDER BY d."voidedAt" IS NOT NULL, d.seq`, projectID, s.Today()); err != nil {
		return nil, err
	}
	sm := &out.Summary
	for _, d := range out.Docs {
		if d.VoidedAt != nil {
			continue
		}
		if d.Status == "waived" {
			sm.Waived++
		} else if d.Required {
			sm.Required++
			switch d.Status {
			case "delivered":
				sm.Delivered++
			case "received":
				sm.Received++
			default:
				sm.Pending++
			}
		}
		if d.WarrantyLeft != nil && *d.WarrantyLeft >= 0 && d.Status != "waived" {
			sm.Warranties++
			if *d.WarrantyLeft <= pmWarrantySoon {
				sm.WarrantySoon++
			}
		}
	}
	return out, nil
}

type PmHandoverDocInput struct {
	Kind          string  `json:"kind"`
	Title         string  `json:"title"`
	Required      *bool   `json:"required"`
	Source        *string `json:"source"`
	Serials       *string `json:"serials"`
	WarrantyFrom  *string `json:"warrantyFrom"`
	WarrantyUntil *string `json:"warrantyUntil"`
	Note          *string `json:"note"`
}

func warrantyDates(kind string, from, until *string) (*time.Time, *time.Time, error) {
	f, err := pdate(from, "بداية الضمان")
	if err != nil {
		return nil, nil, err
	}
	u, err := pdate(until, "نهاية الضمان")
	switch {
	case err != nil:
		return nil, nil, err
	case kind != "warranty" && (f != nil || u != nil):
		return nil, nil, PmUserErr("تواريخ الضمان لبنود الضمان فقط")
	case f != nil && u != nil && !u.After(*f):
		return nil, nil, PmUserErr("نهاية الضمان بعد بدايته")
	}
	return f, u, nil
}

const pmHandoverInsert = `INSERT INTO "PmHandoverDoc" ("projectId", seq, kind, title, required, source, serials, "warrantyFrom", "warrantyUntil", note, "createdById")
	VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmHandoverDoc" WHERE "projectId"=$1), $2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`

// AddHandoverDoc يضيف بنداً لملف التسليم.
func (s *PmService) AddHandoverDoc(actor, projectID string, in PmHandoverDocInput) (string, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Source, in.Serials, in.Note = trim(in.Source), trim(in.Serials), trim(in.Note)
	switch {
	case !oneOf(in.Kind, pmHandoverKinds...):
		return "", PmUserErr("نوع البند")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return "", PmUserErr("وصف البند من 3 إلى 200 حرف")
	case in.Source != nil && runes(*in.Source) > 160:
		return "", PmUserErr("الجهة المسلِّمة 160 حرفاً كحد أعلى")
	}
	f, u, err := warrantyDates(in.Kind, in.WarrantyFrom, in.WarrantyUntil)
	if err != nil {
		return "", err
	}
	req := in.Required == nil || *in.Required
	var id string
	err = s.tx(projectID, actor, "handover_doc.add", in.Title, func(tx *sqlx.Tx) error {
		return tx.Get(&id, pmHandoverInsert, projectID, in.Kind, in.Title, req, in.Source, in.Serials, f, u, in.Note, actor)
	})
	return id, err
}

type pmHandoverStarterItem struct{ Kind, Title string }

// pmHandoverStarter البنود المعتادة حسب نوع المشروع. «common» تنضاف للكل.
var pmHandoverStarter = map[string][]pmHandoverStarterItem{
	"common": {{"as_built", "المخططات كما نُفذت (As-Built)"}, {"om_manual", "دليل التشغيل والصيانة"}, {"training", "تدريب الزبون على التشغيل"}},
	"solar": {{"as_built", "المخطط الأحادي للمنظومة (Single Line Diagram)"}, {"warranty", "ضمان الألواح الشمسية من المصنّع"}, {"warranty", "ضمان العاكس (الإنفرتر) من المصنّع"},
		{"warranty", "ضمان البطاريات من المصنّع"}, {"test_report", "تقرير التشغيل والاختبار (Commissioning)"}, {"test_report", "فحص منظومة التأريض"}},
	"electrical": {{"test_report", "فحص العزل والاستمرارية"}, {"test_report", "فحص منظومة التأريض"}, {"warranty", "ضمان اللوحات والقواطع"}},
	"construction": {{"test_report", "نتائج فحص مكعبات الخرسانة"}, {"test_report", "فحوص التربة والحدل"}, {"warranty", "ضمان العزل المائي"},
		{"warranty", "ضمانات الأنظمة الكهروميكانيكية"}, {"keys", "تسليم المفاتيح"}},
	"finishing":   {{"warranty", "ضمانات المواد (الأرضيات والأصباغ والألمنيوم)"}, {"spares", "المواد الاحتياطية (بلاط وأصباغ)"}, {"keys", "تسليم المفاتيح"}},
	"maintenance": {{"test_report", "تقرير الفحص بعد الصيانة"}, {"warranty", "ضمان القطع المستبدلة"}},
	"real_estate": {{"keys", "تسليم المفاتيح"}},
}

// AddHandoverStarter يضيف البنود المعتادة لنوع المشروع، ويتخطى أي بند فعّال بنفس الوصف. يرجّع كم انضاف.
func (s *PmService) AddHandoverStarter(actor, projectID string) (int, error) {
	var kind string
	if err := s.db.Get(&kind, `SELECT kind FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return 0, ErrPmNotFound
	}
	items := append(append([]pmHandoverStarterItem{}, pmHandoverStarter["common"]...), pmHandoverStarter[kind]...)
	added := 0
	err := s.tx(projectID, actor, "handover_doc.starter", "القائمة المعتادة لملف التسليم", func(tx *sqlx.Tx) error {
		have := map[string]bool{}
		var titles []string
		if err := tx.Select(&titles, `SELECT title FROM "PmHandoverDoc" WHERE "projectId"=$1 AND "voidedAt" IS NULL`, projectID); err != nil {
			return err
		}
		for _, t := range titles {
			have[t] = true
		}
		for _, it := range items {
			if have[it.Title] {
				continue
			}
			have[it.Title] = true
			var id string
			if err := tx.Get(&id, pmHandoverInsert, projectID, it.Kind, it.Title, true, nil, nil, nil, nil, nil, actor); err != nil {
				return err
			}
			added++
		}
		if added == 0 {
			return PmUserErr("القائمة المعتادة مضافة مسبقاً")
		}
		return nil
	})
	return added, err
}

type pmHandoverRef struct {
	Project  string     `db:"projectId"`
	Code     string     `db:"code"`
	Kind     string     `db:"kind"`
	Status   string     `db:"status"`
	Received *time.Time `db:"receivedOn"`
}

func (s *PmService) handoverRef(id string) (pmHandoverRef, error) {
	var r pmHandoverRef
	if err := s.db.Get(&r, `SELECT d."projectId", `+pmHandoverCode("d")+` AS code, d.kind, d.status, d."receivedOn"
		FROM "PmHandoverDoc" d WHERE d.id=$1 AND d."voidedAt" IS NULL`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmHandoverReceive struct {
	ReceivedOn    string  `json:"receivedOn"`
	Source        *string `json:"source"`
	Serials       *string `json:"serials"`
	WarrantyFrom  *string `json:"warrantyFrom"`
	WarrantyUntil *string `json:"warrantyUntil"`
}

// ReceiveHandoverDoc يسجّل استلام البند من المورد أو المقاول، ويا أرقام وتواريخ الضمان إن وُجدت.
func (s *PmService) ReceiveHandoverDoc(actor, id string, in PmHandoverReceive) error {
	in.Source, in.Serials = trim(in.Source), trim(in.Serials)
	d, err := pdate(&in.ReceivedOn, "تاريخ الاستلام")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("حدّد تاريخ الاستلام")
	case d.After(s.Today()):
		return PmUserErr("تاريخ الاستلام في المستقبل")
	case in.Source != nil && runes(*in.Source) > 160:
		return PmUserErr("الجهة المسلِّمة 160 حرفاً كحد أعلى")
	}
	r, err := s.handoverRef(id)
	if err != nil {
		return err
	}
	f, u, err := warrantyDates(r.Kind, in.WarrantyFrom, in.WarrantyUntil)
	if err != nil {
		return err
	}
	return s.tx(r.Project, actor, "handover_doc.receive", r.Code+" استُلم", func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmHandoverDoc" SET status='received', "receivedOn"=$2, source=COALESCE($3, source), serials=COALESCE($4, serials),
			"warrantyFrom"=COALESCE($5, "warrantyFrom"), "warrantyUntil"=COALESCE($6, "warrantyUntil")
			WHERE id=$1 AND status='pending' AND "voidedAt" IS NULL`, id, d, in.Source, in.Serials, f, u)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("البند ليس بالانتظار")
		}
		return nil
	})
}

type PmHandoverDeliver struct {
	DeliveredOn string `json:"deliveredOn"`
	DeliveredTo string `json:"deliveredTo"`
}

// DeliverHandoverDoc يسجّل تسليم البند للزبون (لمن ومتى). يصح من الانتظار مباشرة (مثل التدريب).
func (s *PmService) DeliverHandoverDoc(actor, id string, in PmHandoverDeliver) error {
	in.DeliveredTo = strings.TrimSpace(in.DeliveredTo)
	d, err := pdate(&in.DeliveredOn, "تاريخ التسليم")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("حدّد تاريخ التسليم")
	case d.After(s.Today()):
		return PmUserErr("تاريخ التسليم في المستقبل")
	case runes(in.DeliveredTo) < 2 || runes(in.DeliveredTo) > 160:
		return PmUserErr("اكتب اسم من استلم من جهة الزبون")
	}
	r, err := s.handoverRef(id)
	if err != nil {
		return err
	}
	if r.Received != nil && d.Before(*r.Received) {
		return PmUserErr("تاريخ التسليم قبل تاريخ الاستلام")
	}
	return s.tx(r.Project, actor, "handover_doc.deliver", r.Code+" سُلّم إلى "+in.DeliveredTo, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmHandoverDoc" SET status='delivered', "deliveredOn"=$2, "deliveredTo"=$3
			WHERE id=$1 AND status IN ('pending','received') AND "voidedAt" IS NULL`, id, d, in.DeliveredTo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("البند مسلَّم أو معفى مسبقاً")
		}
		return nil
	})
}

// WaiveHandoverDoc يعفي بنداً لم يعد مطلوباً باتفاق مع الزبون (بسبب). يبقى بالملف للتاريخ.
func (s *PmService) WaiveHandoverDoc(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("اكتب سبب الإعفاء")
	}
	r, err := s.handoverRef(id)
	if err != nil {
		return err
	}
	return s.tx(r.Project, actor, "handover_doc.waive", r.Code+": "+note, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmHandoverDoc" SET status='waived', "waiveNote"=$2 WHERE id=$1 AND status IN ('pending','received') AND "voidedAt" IS NULL`, id, note)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("البند مسلَّم أو معفى مسبقاً")
		}
		return nil
	})
}

// VoidHandoverDoc يلغي بنداً انسجل غلط (بسبب).
func (s *PmService) VoidHandoverDoc(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	r, err := s.handoverRef(id)
	if err != nil {
		return PmUserErr("البند ملغى مسبقاً")
	}
	return s.tx(r.Project, actor, "handover_doc.void", r.Code+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmHandoverDoc" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// handoverDocAlerts تنبيهات ملف التسليم: مشروع متسلَّم وبنود مطلوبة ما وصلت الزبون، وضمان مصنّع ينتهي قريباً.
func handoverDocAlerts(q sqlx.Queryer, p PmProject, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Missing int `db:"missing"`
		Soon    int `db:"soon"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		count(*) FILTER (WHERE required AND status IN ('pending','received') AND $3) AS missing,
		count(*) FILTER (WHERE status<>'waived' AND "warrantyUntil" BETWEEN $2::date AND $2::date + $4::int) AS soon
		FROM "PmHandoverDoc" WHERE "projectId"=$1 AND "voidedAt" IS NULL`, p.ID, today, p.HandoverDate != nil, pmWarrantySoon); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Missing > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("المشروع مسلَّم و%d من بنود ملف التسليم المطلوبة لم تصل الزبون", c.Missing)})
	}
	if c.Soon > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d ضمان مصنّع ينتهي خلال %d يوماً", c.Soon, pmWarrantySoon)})
	}
	return out, nil
}
