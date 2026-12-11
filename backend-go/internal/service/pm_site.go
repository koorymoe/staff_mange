package service

// ═══ 🦺 مركز القيادة ← سجل الموقع (12-10، المرحلة هـ من خطة المركز) ═══
//
// سجل واحد لخمس أنواع، كل بند برقم بنوعه (INSP-001، NCR-001…) ومسؤول وموعد:
//   inspection طلب فحص واستلام (ITP): يتسكر بنتيجة مقبول/مرفوض — والمرفوض يفتح عدم مطابقة لحاله.
//   ncr        عدم مطابقة: يتسكر بالإجراء التصحيحي، واللي يسكّره غير اللي فتحه (تحقق مستقل) إلا المالك.
//   punch      نقص قبل التسليم (ممكن مربوط بوحدة بيع): النقص الحرج المفتوح يمنع تسليم الوحدة.
//   hse        سلامة (حادث/شبه حادث/ملاحظة): تسجيل ومتابعة — بلا غرامات أبداً.
//   rfi        استفسار من الموقع: يتسكر بالجواب.
// ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع (PmEvent) بنفس المعاملة.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

type PmSiteItem struct {
	ID            string     `db:"id" json:"id"`
	Kind          string     `db:"kind" json:"kind"`
	Code          string     `db:"code" json:"code"`
	Title         string     `db:"title" json:"title"`
	Description   *string    `db:"description" json:"description"`
	Location      *string    `db:"location" json:"location"`
	TaskID        *string    `db:"taskId" json:"taskId"`
	TaskName      *string    `db:"taskName" json:"taskName"`
	UnitID        *string    `db:"unitId" json:"unitId"`
	UnitCode      *string    `db:"unitCode" json:"unitCode"`
	SubcontractID *string    `db:"subcontractId" json:"subcontractId"`
	SubName       *string    `db:"subName" json:"subName"`
	ParentID      *string    `db:"parentId" json:"parentId"`
	ParentCode    *string    `db:"parentCode" json:"parentCode"`
	Responsible   *string    `db:"responsible" json:"responsible"`
	Severity      string     `db:"severity" json:"severity"`
	DueDate       *string    `db:"dueDate" json:"dueDate"`
	LateDays      int        `db:"lateDays" json:"lateDays"`
	Status        string     `db:"status" json:"status"`
	Result        *string    `db:"result" json:"result"`
	RootCause     *string    `db:"rootCause" json:"rootCause"`
	Action        *string    `db:"action" json:"action"`
	Answer        *string    `db:"answer" json:"answer"`
	CloseNote     *string    `db:"closeNote" json:"closeNote"`
	Dlp           bool       `db:"dlp" json:"dlp"` // نقص انفتح بفترة الضمان = عيب ضمان
	ClosedAt      *time.Time `db:"closedAt" json:"closedAt"`
	ClosedByName  *string    `db:"closedByName" json:"closedByName"`
	RaisedByID    string     `db:"raisedById" json:"raisedById"`
	RaisedByName  string     `db:"raisedByName" json:"raisedByName"`
	CreatedAt     time.Time  `db:"createdAt" json:"createdAt"`
	ChecksTotal   int        `db:"checksTotal" json:"checksTotal"` // بنود قائمة الفحص (ITP) المربوطة
	ChecksDone    int        `db:"checksDone" json:"checksDone"`
	ChecksFail    int        `db:"checksFail" json:"checksFail"`
}

type PmSiteDetail struct {
	Items   []PmSiteItem              `json:"items"`
	Summary map[string]map[string]int `json:"summary"` // kind → open/overdue/closed/critical
}

var pmSitePrefix = map[string]string{"inspection": "INSP", "ncr": "NCR", "punch": "PL", "hse": "HSE", "rfi": "RFI"}
var pmSiteKindAr = map[string]string{"inspection": "طلب فحص", "ncr": "عدم مطابقة", "punch": "نقص", "hse": "ملاحظة سلامة", "rfi": "استفسار"}

const pmSiteOpen = `si.status IN ('open', 'in_progress')`

func (s *PmService) Site(projectID string) (*PmSiteDetail, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	d := &PmSiteDetail{Items: []PmSiteItem{}, Summary: map[string]map[string]int{}}
	err := s.db.Select(&d.Items, `SELECT si.id, si.kind, `+pmSiteCode("si")+` AS code, si.title, si.description, si.location,
		si."taskId", t.name AS "taskName", si."unitId", u.code AS "unitCode", si."subcontractId", pa.name AS "subName",
		si."parentId", `+pmSiteCode("par")+` AS "parentCode", si.responsible, si.severity, to_char(si."dueDate", 'YYYY-MM-DD') AS "dueDate",
		CASE WHEN `+pmSiteOpen+` AND si."dueDate" < $2::date THEN ($2::date - si."dueDate") ELSE 0 END AS "lateDays",
		si.status, si.result, si."rootCause", si.action, si.answer, si."closeNote", si.dlp, si."closedAt", ce.name AS "closedByName",
		si."raisedById", re.name AS "raisedByName", si."createdAt",
		COALESCE(ck.total, 0) AS "checksTotal", COALESCE(ck.done, 0) AS "checksDone", COALESCE(ck.fail, 0) AS "checksFail"
		FROM "PmSiteItem" si
		LEFT JOIN (SELECT "siteItemId", count(*)::int AS total, count(result)::int AS done, count(*) FILTER (WHERE result='fail')::int AS fail
			FROM "PmInspectionCheck" GROUP BY "siteItemId") ck ON ck."siteItemId" = si.id
		LEFT JOIN "PmTask" t ON t.id = si."taskId" LEFT JOIN "PmSaleUnit" u ON u.id = si."unitId"
		LEFT JOIN "PmSubcontract" sc ON sc.id = si."subcontractId" LEFT JOIN "PmParty" pa ON pa.id = sc."partyId"
		LEFT JOIN "PmSiteItem" par ON par.id = si."parentId"
		LEFT JOIN "Employee" ce ON ce.id = si."closedById" JOIN "Employee" re ON re.id = si."raisedById"
		WHERE si."projectId" = $1
		ORDER BY (`+pmSiteOpen+`) DESC, CASE si.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END, si."dueDate" NULLS LAST, si."createdAt" DESC`,
		projectID, s.Today())
	if err != nil {
		return nil, err
	}
	for k := range pmSitePrefix {
		d.Summary[k] = map[string]int{"open": 0, "overdue": 0, "closed": 0, "critical": 0}
	}
	for _, i := range d.Items {
		m := d.Summary[i.Kind]
		switch i.Status {
		case "open", "in_progress":
			m["open"]++
			if i.LateDays > 0 {
				m["overdue"]++
			}
			if i.Severity == "critical" || i.Severity == "high" {
				m["critical"]++
			}
		case "closed":
			m["closed"]++
		}
	}
	return d, nil
}

func pmSiteCode(a string) string {
	return `CASE ` + a + `.kind WHEN 'inspection' THEN 'INSP' WHEN 'ncr' THEN 'NCR' WHEN 'punch' THEN 'PL' WHEN 'hse' THEN 'HSE' WHEN 'rfi' THEN 'RFI' END || '-' || lpad(` + a + `.seq::text, 3, '0')`
}

type PmSiteInput struct {
	Kind          string  `json:"kind"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	Location      *string `json:"location"`
	TaskID        *string `json:"taskId"`
	UnitID        *string `json:"unitId"`
	SubcontractID *string `json:"subcontractId"`
	Responsible   *string `json:"responsible"`
	Severity      string  `json:"severity"`
	DueDate       *string `json:"dueDate"`
	ChecklistID   *string `json:"checklistId"` // عند فتح طلب فحص: قائمة فحص الجودة (ITP) تنربط وياه
}

func (in *PmSiteInput) check() (*time.Time, error) {
	in.Title, in.Description, in.Location, in.Responsible = strings.TrimSpace(in.Title), trim(in.Description), trim(in.Location), trim(in.Responsible)
	in.TaskID, in.UnitID, in.SubcontractID, in.ChecklistID = trim(in.TaskID), trim(in.UnitID), trim(in.SubcontractID), trim(in.ChecklistID)
	if in.Severity == "" {
		in.Severity = "medium"
	}
	switch {
	case pmSitePrefix[in.Kind] == "":
		return nil, PmUserErr("نوع البند")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return nil, PmUserErr("العنوان من 3 إلى 200 حرف")
	case in.ChecklistID != nil && *in.ChecklistID != "" && in.Kind != "inspection":
		return nil, PmUserErr("قوائم الفحص لطلبات الفحص فقط")
	case !oneOf(in.Severity, "low", "medium", "high", "critical"):
		return nil, PmUserErr("الخطورة")
	}
	return pdate(in.DueDate, "الموعد")
}

// sameProjectRefs المرحلة والوحدة وعقد الباطن لازم من نفس المشروع.
func sameProjectRefs(tx *sqlx.Tx, pid string, in *PmSiteInput) error {
	for _, r := range []struct {
		id         *string
		table, msg string
	}{{in.TaskID, "PmTask", "المرحلة"}, {in.UnitID, "PmSaleUnit", "الوحدة"}, {in.SubcontractID, "PmSubcontract", "عقد الباطن"}} {
		if r.id == nil {
			continue
		}
		var ok bool
		if err := tx.Get(&ok, `SELECT true FROM "`+r.table+`" WHERE id=$1 AND "projectId"=$2`, *r.id, pid); err != nil {
			return PmUserErr(r.msg + " ليس من هذا المشروع")
		}
	}
	return nil
}

func (s *PmService) insertSiteItem(tx *sqlx.Tx, actor, pid string, in PmSiteInput, due *time.Time, parent *string) (id, code string, err error) {
	var seq int
	if err = tx.Get(&seq, `SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmSiteItem" WHERE "projectId"=$1 AND kind=$2`, pid, in.Kind); err != nil {
		return
	}
	dlp := false
	if in.Kind == "punch" {
		if dlp, err = inDlp(tx, pid, in.UnitID, s.Today()); err != nil {
			return
		}
	}
	err = tx.Get(&id, `INSERT INTO "PmSiteItem" ("projectId", kind, seq, title, description, location, "taskId", "unitId", "subcontractId", "parentId", responsible, severity, "dueDate", "raisedById", dlp)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
		pid, in.Kind, seq, in.Title, in.Description, in.Location, in.TaskID, in.UnitID, in.SubcontractID, parent, in.Responsible, in.Severity, due, actor, dlp)
	return id, fmt.Sprintf("%s-%03d", pmSitePrefix[in.Kind], seq), err
}

func (s *PmService) AddSiteItem(actor, projectID string, in PmSiteInput) (string, error) {
	due, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "site.add", pmSiteKindAr[in.Kind]+": "+in.Title, func(tx *sqlx.Tx) error {
		if err := sameProjectRefs(tx, projectID, &in); err != nil {
			return err
		}
		if id, _, err = s.insertSiteItem(tx, actor, projectID, in, due, nil); err != nil {
			return err
		}
		if in.ChecklistID != nil {
			_, err = applyChecklist(tx, id, *in.ChecklistID)
		}
		return err
	})
	return id, err
}

func (s *PmService) UpdateSiteItem(actor, id string, in PmSiteInput) error {
	pid, err := s.projectOf("PmSiteItem", id)
	if err != nil {
		return err
	}
	var kind string
	if err := s.db.Get(&kind, `SELECT kind FROM "PmSiteItem" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	in.Kind = kind // النوع ما يتبدل بعد الفتح
	due, err := in.check()
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "site.update", in.Title, func(tx *sqlx.Tx) error {
		if err := sameProjectRefs(tx, pid, &in); err != nil {
			return err
		}
		r, err := tx.Exec(`UPDATE "PmSiteItem" SET title=$2, description=$3, location=$4, "taskId"=$5, "unitId"=$6, "subcontractId"=$7, responsible=$8, severity=$9, "dueDate"=$10, "updatedAt"=now()
			WHERE id=$1 AND status IN ('open', 'in_progress')`, id, in.Title, in.Description, in.Location, in.TaskID, in.UnitID, in.SubcontractID, in.Responsible, in.Severity, due)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("البند مغلق — لا يمكن تعديله")
		}
		return nil
	})
}

// StartSiteItem «قيد المعالجة».
func (s *PmService) StartSiteItem(actor, id string) error {
	pid, err := s.projectOf("PmSiteItem", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "site.start", "", func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSiteItem" SET status='in_progress', "updatedAt"=now() WHERE id=$1 AND status='open'`, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("البند غير مفتوح")
		}
		return nil
	})
}

type PmSiteCloseInput struct {
	Result    *string `json:"result"`
	RootCause *string `json:"rootCause"`
	Action    *string `json:"action"`
	Answer    *string `json:"answer"`
	Note      *string `json:"note"`
}

// CloseSiteItem يسكّر البند بنتيجته حسب نوعه. يرجع رقم عدم المطابقة إذا الفحص انرفض.
func (s *PmService) CloseSiteItem(actor string, owner bool, id string, in PmSiteCloseInput) (string, error) {
	in.Result, in.RootCause, in.Action, in.Answer, in.Note = trim(in.Result), trim(in.RootCause), trim(in.Action), trim(in.Answer), trim(in.Note)
	pid, err := s.projectOf("PmSiteItem", id)
	if err != nil {
		return "", err
	}
	var ncrID, failed string
	err = s.tx(pid, actor, "site.close", "", func(tx *sqlx.Tx) error {
		var it struct {
			PmSiteInput
			RaisedBy string `db:"raisedById"`
			Status   string `db:"status"`
			Code     string `db:"code"`
		}
		if err := tx.Get(&it, `SELECT kind AS "kind", title AS "title", location AS "location", "taskId" AS "taskid", "unitId" AS "unitid", "subcontractId" AS "subcontractid",
			responsible AS "responsible", "raisedById", status, `+pmSiteCode(`"PmSiteItem"`)+` AS code
			FROM "PmSiteItem" WHERE id=$1 FOR UPDATE`, id); err != nil {
			return ErrPmNotFound
		}
		if it.Status != "open" && it.Status != "in_progress" {
			return PmUserErr("البند مغلق مسبقاً")
		}
		short := func(p *string, n int, msg string) error {
			if p == nil || runes(*p) < n {
				return PmUserErr(msg)
			}
			return nil
		}
		switch it.Kind {
		case "inspection":
			if in.Result == nil || !oneOf(*in.Result, "pass", "fail") {
				return PmUserErr("نتيجة الفحص: مقبول أو مرفوض")
			}
			var err error
			if failed, err = inspectionGate(tx, id, *in.Result == "pass"); err != nil {
				return err
			}
			if *in.Result == "fail" && failed != "" && (in.Note == nil || runes(*in.Note) < 3) {
				note := failed // البنود غير المطابقة هي سبب الرفض
				in.Note, failed = &note, ""
			}
			if *in.Result == "fail" {
				if err := short(in.Note, 3, "اكتب سبب رفض الفحص"); err != nil {
					return err
				}
			}
		case "ncr":
			if err := short(in.Action, 3, "اكتب الإجراء التصحيحي المنفَّذ"); err != nil {
				return err
			}
			if it.RaisedBy == actor && !owner {
				return PmUserErr("يغلق عدم المطابقة شخص غير الذي فتحها (تحقق مستقل)")
			}
		case "rfi":
			if err := short(in.Answer, 3, "اكتب جواب الاستفسار"); err != nil {
				return err
			}
		default:
			if err := short(in.Note, 3, "اكتب ما نُفِّذ"); err != nil {
				return err
			}
		}
		if it.Kind != "inspection" {
			in.Result = nil
		}
		if _, err := tx.Exec(`UPDATE "PmSiteItem" SET status='closed', result=$2, "rootCause"=COALESCE($3, "rootCause"), action=$4, answer=$5, "closeNote"=$6,
			"closedAt"=now(), "closedById"=$7, "updatedAt"=now() WHERE id=$1`, id, in.Result, in.RootCause, in.Action, in.Answer, in.Note, actor); err != nil {
			return err
		}
		if it.Kind == "inspection" && *in.Result == "fail" {
			desc := *in.Note
			if failed != "" {
				desc += "\n" + failed
			}
			n := PmSiteInput{Kind: "ncr", Title: "رفض فحص " + it.Code + ": " + it.Title, Description: &desc, Location: it.Location,
				TaskID: it.TaskID, UnitID: it.UnitID, SubcontractID: it.SubcontractID, Responsible: it.Responsible, Severity: "high"}
			if runes(n.Title) > 200 {
				n.Title = string([]rune(n.Title)[:200])
			}
			var code string
			var err error
			if ncrID, code, err = s.insertSiteItem(tx, actor, pid, n, nil, &id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO "PmEvent" ("projectId", "actorId", action, detail) VALUES ($1,$2,'site.add',$3)`, pid, actor, "عدم مطابقة "+code+" من رفض "+it.Code); err != nil {
				return err
			}
		}
		return nil
	})
	return ncrID, err
}

func (s *PmService) CancelSiteItem(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.projectOf("PmSiteItem", id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "site.cancel", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSiteItem" SET status='cancelled', "closeNote"=$2, "closedAt"=now(), "closedById"=$3, "updatedAt"=now()
			WHERE id=$1 AND status IN ('open', 'in_progress')`, id, reason, actor)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("البند مغلق مسبقاً")
		}
		return nil
	})
}

// siteAlerts تنبيهات الموقع للوحة المشروع والمحفظة.
func siteAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		NcrHigh  int `db:"ncrHigh"`
		HseHigh  int `db:"hseHigh"`
		Overdue  int `db:"overdue"`
		InspOpen int `db:"inspOpen"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		COUNT(*) FILTER (WHERE kind='ncr' AND severity IN ('high','critical')) AS "ncrHigh",
		COUNT(*) FILTER (WHERE kind='hse' AND severity IN ('high','critical')) AS "hseHigh",
		COUNT(*) FILTER (WHERE "dueDate" < $2::date) AS overdue,
		COUNT(*) FILTER (WHERE kind='inspection') AS "inspOpen"
		FROM "PmSiteItem" si WHERE "projectId"=$1 AND `+pmSiteOpen, pid, today); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.HseHigh > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d ملاحظة سلامة خطيرة مفتوحة", c.HseHigh)})
	}
	if c.NcrHigh > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d عدم مطابقة عالية الخطورة مفتوحة", c.NcrHigh)})
	}
	if c.Overdue > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d بند في سجل الموقع فات موعده", c.Overdue)})
	}
	if c.InspOpen > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d طلب فحص ينتظر", c.InspOpen)})
	}
	return out, nil
}
