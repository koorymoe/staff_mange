package service

// ═══ 📨 مركز القيادة ← التقديمات واعتماد المواد (الموجة الثانية، الوحدة ١٥) ═══
// سجل كل ما ينقدّم للاستشاري أو المالك: مادة، مخطط ورشي، طريقة عمل، نموذج. الرد يحتاج سبباً
// إلا «معتمد»، وإعادة التقديم تفتح مراجعة جديدة مربوطة بالسابقة. المتأخر عن موعد الرد ينذر بلوحة المشروع.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmSubKindAr = map[string]string{"material": "مادة", "shop_drawing": "مخطط ورشي", "method": "طريقة عمل", "sample": "نموذج", "other": "أخرى"}
var pmSubStatusAr = map[string]string{"approved": "معتمد", "approved_noted": "معتمد بملاحظات", "rejected": "مرفوض", "resubmit": "إعادة تقديم"}

type PmSubmittal struct {
	ID          string  `db:"id" json:"id"`
	Seq         int     `db:"seq" json:"seq"`
	Revision    int     `db:"revision" json:"revision"`
	ParentID    *string `db:"parentId" json:"parentId"`
	Kind        string  `db:"kind" json:"kind"`
	Discipline  *string `db:"discipline" json:"discipline"`
	Title       string  `db:"title" json:"title"`
	Reviewer    *string `db:"reviewer" json:"reviewer"`
	SubmittedOn string  `db:"submittedOn" json:"submittedOn"`
	DueDate     *string `db:"dueDate" json:"dueDate"`
	Status      string  `db:"status" json:"status"`
	Reply       *string `db:"reply" json:"reply"`
	RepliedOn   *string `db:"repliedOn" json:"repliedOn"`
	CreatedBy   string  `db:"createdByName" json:"createdByName"`
	DecidedBy   *string `db:"decidedByName" json:"decidedByName"`
	Superseded  bool    `db:"superseded" json:"superseded"` // له مراجعة أحدث
	Overdue     bool    `db:"overdue" json:"overdue"`
}

type PmSubmittalInput struct {
	Kind        string  `json:"kind"`
	Discipline  *string `json:"discipline"`
	Title       string  `json:"title"`
	Reviewer    *string `json:"reviewer"`
	SubmittedOn string  `json:"submittedOn"`
	DueDate     *string `json:"dueDate"`
}

func (s *PmService) Submittals(projectID string) ([]PmSubmittal, error) {
	out := []PmSubmittal{}
	err := s.db.Select(&out, `SELECT x.id, x.seq, x.revision, x."parentId", x.kind, x.discipline, x.title, x.reviewer,
		to_char(x."submittedOn",'YYYY-MM-DD') AS "submittedOn", to_char(x."dueDate",'YYYY-MM-DD') AS "dueDate", x.status, x.reply,
		to_char(x."repliedOn",'YYYY-MM-DD') AS "repliedOn", c.name AS "createdByName", d.name AS "decidedByName",
		EXISTS (SELECT 1 FROM "PmSubmittal" n WHERE n."parentId"=x.id) AS superseded,
		COALESCE(x.status='submitted' AND x."dueDate" < $2::date, false) AS overdue
		FROM "PmSubmittal" x JOIN "Employee" c ON c.id=x."createdById" LEFT JOIN "Employee" d ON d.id=x."decidedById"
		WHERE x."projectId"=$1 ORDER BY x.seq DESC, x.revision DESC`, projectID, s.Today())
	return out, err
}

func (in *PmSubmittalInput) check() (sub, due *time.Time, err error) {
	in.Title = strings.TrimSpace(in.Title)
	if _, ok := pmSubKindAr[in.Kind]; !ok {
		return nil, nil, PmUserErr("اختر نوع التقديم")
	}
	if r := runes(in.Title); r < 3 || r > 200 {
		return nil, nil, PmUserErr("عنوان التقديم من 3 إلى 200 حرف")
	}
	if in.Discipline != nil && *in.Discipline != "" {
		if _, ok := pm.DisciplineOf(*in.Discipline); !ok {
			return nil, nil, PmUserErr("اختصاص غير معروف")
		}
	} else {
		in.Discipline = nil
	}
	in.Reviewer = trim(in.Reviewer)
	if sub, err = pdate(&in.SubmittedOn, "تاريخ التقديم"); err != nil {
		return
	}
	if sub == nil {
		return nil, nil, PmUserErr("حدّد تاريخ التقديم")
	}
	if due, err = pdate(in.DueDate, "موعد الرد"); err != nil {
		return
	}
	if due != nil && due.Before(*sub) {
		return nil, nil, PmUserErr("موعد الرد بعد تاريخ التقديم")
	}
	return
}

func (s *PmService) AddSubmittal(actor, projectID string, in PmSubmittalInput) (string, error) {
	sub, due, err := in.check()
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(projectID, actor, "submittal.add", pmSubKindAr[in.Kind]+": "+in.Title, func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmSubmittal" ("projectId", seq, kind, discipline, title, reviewer, "submittedOn", "dueDate", "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq),0)+1 FROM "PmSubmittal" WHERE "projectId"=$1), $2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			projectID, in.Kind, in.Discipline, in.Title, in.Reviewer, sub, due, actor)
	})
	return id, err
}

type pmSubRow struct {
	ProjectID string  `db:"projectId"`
	Seq       int     `db:"seq"`
	Revision  int     `db:"revision"`
	Status    string  `db:"status"`
	Kind      string  `db:"kind"`
	Disc      *string `db:"discipline"`
	Title     string  `db:"title"`
	Reviewer  *string `db:"reviewer"`
}

func (s *PmService) submittalOf(id string) (pmSubRow, error) {
	var r pmSubRow
	if err := s.db.Get(&r, `SELECT "projectId", seq, revision, status, kind, discipline, title, reviewer FROM "PmSubmittal" WHERE id=$1`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmSubmittalReply struct {
	Status    string  `json:"status"`
	Reply     *string `json:"reply"`
	RepliedOn string  `json:"repliedOn"`
}

// ReplySubmittal يسجّل رد الاستشاري. كل رد غير «معتمد» يحتاج سبباً.
func (s *PmService) ReplySubmittal(actor, id string, in PmSubmittalReply) error {
	if _, ok := pmSubStatusAr[in.Status]; !ok {
		return PmUserErr("اختر الرد")
	}
	rep := trim(in.Reply)
	if in.Status != "approved" && (rep == nil || runes(*rep) < 3) {
		return PmUserErr("اكتب الملاحظات أو سبب الرفض (3 حروف أو أكثر)")
	}
	d, err := pdate(&in.RepliedOn, "تاريخ الرد")
	if err != nil {
		return err
	}
	if d == nil || d.After(s.Today()) {
		return PmUserErr("تاريخ الرد لا يكون فارغاً ولا في المستقبل")
	}
	x, err := s.submittalOf(id)
	if err != nil {
		return err
	}
	return s.tx(x.ProjectID, actor, "submittal.reply", fmt.Sprintf("#%d-R%d %s · %s", x.Seq, x.Revision, x.Title, pmSubStatusAr[in.Status]), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSubmittal" SET status=$2, reply=$3, "repliedOn"=$4, "decidedById"=$5, "updatedAt"=now()
			WHERE id=$1 AND status='submitted' AND "submittedOn" <= $4`, id, in.Status, rep, d, actor)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return PmUserErr("التقديم ليس بانتظار الرد، أو تاريخ الرد قبل التقديم")
		}
		return nil
	})
}

// ResubmitSubmittal يفتح مراجعة جديدة لتقديم مرفوض أو مطلوب إعادته.
func (s *PmService) ResubmitSubmittal(actor, id, submittedOn string, dueDate *string) (string, error) {
	x, err := s.submittalOf(id)
	if err != nil {
		return "", err
	}
	in := PmSubmittalInput{Kind: x.Kind, Discipline: x.Disc, Title: x.Title, Reviewer: x.Reviewer, SubmittedOn: submittedOn, DueDate: dueDate}
	sub, due, err := in.check()
	if err != nil {
		return "", err
	}
	var nid string
	err = s.tx(x.ProjectID, actor, "submittal.resubmit", fmt.Sprintf("#%d-R%d %s", x.Seq, x.Revision+1, x.Title), func(tx *sqlx.Tx) error {
		var ok bool
		if err := tx.Get(&ok, `SELECT status IN ('rejected','resubmit') AND NOT EXISTS (SELECT 1 FROM "PmSubmittal" n WHERE n."parentId"=$1)
			FROM "PmSubmittal" WHERE id=$1`, id); err != nil {
			return err
		}
		if !ok {
			return PmUserErr("يُعاد تقديم المرفوض أو المطلوب إعادته فقط، ومرة واحدة لكل مراجعة")
		}
		return tx.Get(&nid, `INSERT INTO "PmSubmittal" ("projectId", seq, revision, "parentId", kind, discipline, title, reviewer, "submittedOn", "dueDate", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, x.ProjectID, x.Seq, x.Revision+1, id, x.Kind, x.Disc, x.Title, x.Reviewer, sub, due, actor)
	})
	return nid, err
}

func (s *PmService) CancelSubmittal(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب السبب (3 حروف أو أكثر)")
	}
	x, err := s.submittalOf(id)
	if err != nil {
		return err
	}
	return s.tx(x.ProjectID, actor, "submittal.cancel", fmt.Sprintf("#%d-R%d · %s", x.Seq, x.Revision, reason), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmSubmittal" SET status='cancelled', reply=$2, "repliedOn"=$3, "decidedById"=$4, "updatedAt"=now()
			WHERE id=$1 AND status='submitted'`, id, reason, s.Today(), actor)
		if err != nil {
			return err
		}
		if err := mustOne(r); err != nil {
			return PmUserErr("يُلغى التقديم الذي ينتظر الرد فقط")
		}
		return nil
	})
}

// submittalAlerts تنبيهات التقديمات للوحة المشروع.
func submittalAlerts(q sqlx.Queryer, projectID string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Overdue int `db:"overdue"`
		Pending int `db:"pending"`
	}
	if err := sqlx.Get(q, &c, `SELECT COUNT(*) FILTER (WHERE status='submitted' AND "dueDate" < $2::date) AS overdue,
		COUNT(*) FILTER (WHERE x.status IN ('rejected','resubmit') AND NOT EXISTS (SELECT 1 FROM "PmSubmittal" n WHERE n."parentId"=x.id)) AS pending
		FROM "PmSubmittal" x WHERE "projectId"=$1 AND (status='submitted' OR status IN ('rejected','resubmit'))`, projectID, today); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Overdue > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d تقديم تجاوز موعد الرد — تابع الاستشاري", c.Overdue)})
	}
	if c.Pending > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d تقديم مرفوض أو مطلوب إعادته ولم يُعد تقديمه", c.Pending)})
	}
	return out, nil
}
