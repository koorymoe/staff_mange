package service

// ═══ 🗓️ مركز القيادة ← محاضر الاجتماعات ومتابعة القرارات (الموجة الثانية، الوحدة ٢١) ═══
// كل اجتماع بالمشروع برقم MTG-NNN ونوع وتاريخ وحضور وخلاصة، وقراراته كل وحدة بمسؤول وموعد.
// القرار المفتوح يبقى بالمتابعة لحد ما يتسكر «أُنجز» أو «أُسقط» (بسبب). المحضر الغلط يُلغى بسبب
// وقراراته تطلع من المتابعة. كل حركة بسجل المشروع بنفس المعاملة.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmMeetingKinds = []string{"progress", "coordination", "site", "client", "safety", "handover", "other"}

type PmMeetingAction struct {
	ID          string     `db:"id" json:"id"`
	MeetingID   string     `db:"meetingId" json:"meetingId"`
	MeetingCode string     `db:"meetingCode" json:"meetingCode"`
	MeetingDate string     `db:"meetingDate" json:"meetingDate"`
	Seq         int        `db:"seq" json:"seq"`
	Text        string     `db:"text" json:"text"`
	Owner       string     `db:"owner" json:"owner"`
	DueDate     *string    `db:"dueDate" json:"dueDate"`
	LateDays    int        `db:"lateDays" json:"lateDays"`
	Status      string     `db:"status" json:"status"`
	ClosedAt    *time.Time `db:"closedAt" json:"closedAt"`
	ClosedBy    *string    `db:"closedByName" json:"closedByName"`
	CloseNote   *string    `db:"closeNote" json:"closeNote"`
}

type PmMeeting struct {
	ID          string            `db:"id" json:"id"`
	Code        string            `db:"code" json:"code"`
	Kind        string            `db:"kind" json:"kind"`
	MeetingDate string            `db:"meetingDate" json:"meetingDate"`
	Title       string            `db:"title" json:"title"`
	Location    *string           `db:"location" json:"location"`
	Attendees   *string           `db:"attendees" json:"attendees"`
	Summary     *string           `db:"summary" json:"summary"`
	CreatedBy   string            `db:"createdByName" json:"createdByName"`
	CreatedAt   time.Time         `db:"createdAt" json:"createdAt"`
	VoidedAt    *time.Time        `db:"voidedAt" json:"voidedAt"`
	VoidReason  *string           `db:"voidReason" json:"voidReason"`
	Actions     []PmMeetingAction `db:"-" json:"actions"`
}

type PmMeetings struct {
	Meetings []PmMeeting       `json:"meetings"`
	Open     []PmMeetingAction `json:"open"` // كل القرارات المفتوحة بالمشروع، الأقدم موعداً أولاً
	Overdue  int               `json:"overdue"`
}

const pmMeetingCode = `'MTG-' || lpad(m.seq::text, 3, '0')`

func pmActionCols(today string) string {
	return `SELECT a.id, a."meetingId", ` + pmMeetingCode + ` AS "meetingCode", to_char(m."meetingDate",'YYYY-MM-DD') AS "meetingDate", a.seq, a.text, a.owner,
		to_char(a."dueDate",'YYYY-MM-DD') AS "dueDate", CASE WHEN a.status='open' AND a."dueDate" < ` + today + ` THEN (` + today + ` - a."dueDate") ELSE 0 END AS "lateDays",
		a.status, a."closedAt", e.name AS "closedByName", a."closeNote"
		FROM "PmMeetingAction" a JOIN "PmMeeting" m ON m.id=a."meetingId" LEFT JOIN "Employee" e ON e.id=a."closedById"`
}

// Meetings محاضر المشروع (الأحدث أولاً) بقراراتها، والقرارات المفتوحة كلها للمتابعة.
func (s *PmService) Meetings(projectID string) (*PmMeetings, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	out := &PmMeetings{Meetings: []PmMeeting{}, Open: []PmMeetingAction{}}
	if err := s.db.Select(&out.Meetings, `SELECT m.id, `+pmMeetingCode+` AS code, m.kind, to_char(m."meetingDate",'YYYY-MM-DD') AS "meetingDate", m.title, m.location,
		m.attendees, m.summary, e.name AS "createdByName", m."createdAt", m."voidedAt", m."voidReason"
		FROM "PmMeeting" m JOIN "Employee" e ON e.id=m."createdById" WHERE m."projectId"=$1
		ORDER BY m."voidedAt" IS NOT NULL, m."meetingDate" DESC, m.seq DESC`, projectID); err != nil {
		return nil, err
	}
	acts := []PmMeetingAction{}
	if err := s.db.Select(&acts, pmActionCols("$2::date")+` WHERE m."projectId"=$1 ORDER BY a.seq`, projectID, s.Today()); err != nil {
		return nil, err
	}
	at := map[string]int{}
	for i := range out.Meetings {
		out.Meetings[i].Actions = []PmMeetingAction{}
		at[out.Meetings[i].ID] = i
	}
	for _, a := range acts {
		i := at[a.MeetingID]
		out.Meetings[i].Actions = append(out.Meetings[i].Actions, a)
		if a.Status == "open" && out.Meetings[i].VoidedAt == nil {
			out.Open = append(out.Open, a)
			if a.LateDays > 0 {
				out.Overdue++
			}
		}
	}
	// المفتوحة: المتأخر أولاً، ثم الأقرب موعداً، وبلا موعد آخراً
	for i := 1; i < len(out.Open); i++ {
		for j := i; j > 0 && actionBefore(out.Open[j], out.Open[j-1]); j-- {
			out.Open[j], out.Open[j-1] = out.Open[j-1], out.Open[j]
		}
	}
	return out, nil
}

func actionBefore(a, b PmMeetingAction) bool {
	switch {
	case a.DueDate == nil:
		return false
	case b.DueDate == nil:
		return true
	default:
		return *a.DueDate < *b.DueDate
	}
}

type PmMeetingActionInput struct {
	Text    string  `json:"text"`
	Owner   string  `json:"owner"`
	DueDate *string `json:"dueDate"`
}

type PmMeetingInput struct {
	Kind        string                 `json:"kind"`
	MeetingDate string                 `json:"meetingDate"`
	Title       string                 `json:"title"`
	Location    *string                `json:"location"`
	Attendees   *string                `json:"attendees"`
	Summary     *string                `json:"summary"`
	Actions     []PmMeetingActionInput `json:"actions"`
}

func (in *PmMeetingActionInput) check(meeting time.Time) (*time.Time, error) {
	in.Text, in.Owner = strings.TrimSpace(in.Text), strings.TrimSpace(in.Owner)
	switch {
	case runes(in.Text) < 3 || runes(in.Text) > 300:
		return nil, PmUserErr("نص القرار من 3 إلى 300 حرف")
	case runes(in.Owner) < 2 || runes(in.Owner) > 120:
		return nil, PmUserErr("المسؤول عن القرار")
	}
	d, err := pdate(in.DueDate, "موعد القرار")
	if err == nil && d != nil && d.Before(meeting) {
		return nil, PmUserErr("موعد القرار قبل تاريخ الاجتماع")
	}
	return d, err
}

func insertAction(tx *sqlx.Tx, meetingID string, in PmMeetingActionInput, due *time.Time) (string, error) {
	var id string
	err := tx.Get(&id, `INSERT INTO "PmMeetingAction" ("meetingId", seq, text, owner, "dueDate")
		VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmMeetingAction" WHERE "meetingId"=$1), $2, $3, $4) RETURNING id`, meetingID, in.Text, in.Owner, due)
	return id, err
}

// AddMeeting يسجّل محضر اجتماع بقراراته (لحد 60 قرار) برقمه التالي بالمشروع.
func (s *PmService) AddMeeting(actor, projectID string, in PmMeetingInput) (string, error) {
	in.Title, in.Location, in.Attendees, in.Summary = strings.TrimSpace(in.Title), trim(in.Location), trim(in.Attendees), trim(in.Summary)
	d, err := pdate(&in.MeetingDate, "تاريخ الاجتماع")
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الاجتماع")
	case d.After(s.Today()):
		return "", PmUserErr("المحضر لاجتماع حصل — التاريخ في المستقبل")
	case !oneOf(in.Kind, pmMeetingKinds...):
		return "", PmUserErr("نوع الاجتماع")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return "", PmUserErr("عنوان الاجتماع من 3 إلى 200 حرف")
	case len(in.Actions) > 60:
		return "", PmUserErr("القرارات 60 بالأكثر بالمحضر الواحد")
	}
	dues := make([]*time.Time, len(in.Actions))
	for i := range in.Actions {
		if dues[i], err = in.Actions[i].check(*d); err != nil {
			return "", PmUserErr(fmt.Sprintf("القرار %d: %s", i+1, err.Error()))
		}
	}
	var id string
	err = s.tx(projectID, actor, "meeting.add", fmt.Sprintf("%s — %d قرار", in.Title, len(in.Actions)), func(tx *sqlx.Tx) error {
		if err := tx.Get(&id, `INSERT INTO "PmMeeting" ("projectId", seq, kind, "meetingDate", title, location, attendees, summary, "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmMeeting" WHERE "projectId"=$1), $2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			projectID, in.Kind, d, in.Title, in.Location, in.Attendees, in.Summary, actor); err != nil {
			return err
		}
		for i, a := range in.Actions {
			if _, err := insertAction(tx, id, a, dues[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

type pmMeetingRef struct {
	Project string    `db:"projectId"`
	Code    string    `db:"code"`
	Date    time.Time `db:"meetingDate"`
	Voided  bool      `db:"voided"`
}

func (s *PmService) meetingRef(where string, id string) (pmMeetingRef, error) {
	var r pmMeetingRef
	err := s.db.Get(&r, `SELECT m."projectId", `+pmMeetingCode+` AS code, m."meetingDate", m."voidedAt" IS NOT NULL AS voided FROM "PmMeeting" m `+where, id)
	if err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

// AddMeetingAction يضيف قراراً لمحضر موجود (نُسي بالتسجيل).
func (s *PmService) AddMeetingAction(actor, meetingID string, in PmMeetingActionInput) (string, error) {
	m, err := s.meetingRef(`WHERE m.id=$1`, meetingID)
	if err != nil {
		return "", err
	}
	if m.Voided {
		return "", PmUserErr("المحضر ملغي")
	}
	due, err := in.check(m.Date)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(m.Project, actor, "meeting.action", m.Code+": "+in.Text, func(tx *sqlx.Tx) error {
		var voided bool
		if err := tx.Get(&voided, `SELECT "voidedAt" IS NOT NULL FROM "PmMeeting" WHERE id=$1 FOR UPDATE`, meetingID); err != nil || voided {
			return PmUserErr("المحضر ملغي")
		}
		id, err = insertAction(tx, meetingID, in, due)
		return err
	})
	return id, err
}

// CloseMeetingAction يسكّر قراراً: done (أُنجز، الملاحظة اختيارية) أو dropped (أُسقط، بسبب).
func (s *PmService) CloseMeetingAction(actor, actionID, status string, note *string) error {
	note = trim(note)
	switch {
	case status != "done" && status != "dropped":
		return PmUserErr("الحالة: أُنجز أو أُسقط")
	case status == "dropped" && (note == nil || runes(*note) < 3):
		return PmUserErr("اكتب سبب إسقاط القرار")
	}
	m, err := s.meetingRef(`JOIN "PmMeetingAction" a ON a."meetingId"=m.id WHERE a.id=$1`, actionID)
	if err != nil {
		return err
	}
	label := map[string]string{"done": "أُنجز", "dropped": "أُسقط"}[status]
	return s.tx(m.Project, actor, "meeting.action.close", m.Code+": "+label, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmMeetingAction" a SET status=$2, "closedAt"=now(), "closedById"=$3, "closeNote"=$4
			FROM "PmMeeting" m WHERE a.id=$1 AND m.id=a."meetingId" AND m."voidedAt" IS NULL AND a.status='open'`, actionID, status, actor, note)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("القرار مغلق مسبقاً أو محضره ملغي")
		}
		return nil
	})
}

// VoidMeeting يلغي محضراً مسجلاً غلط (بسبب)؛ قراراته تطلع من المتابعة.
func (s *PmService) VoidMeeting(actor, meetingID, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	m, err := s.meetingRef(`WHERE m.id=$1`, meetingID)
	if err != nil {
		return err
	}
	return s.tx(m.Project, actor, "meeting.void", m.Code+": "+reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmMeeting" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, meetingID, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

// meetingAlerts إنذار قرارات الاجتماعات المتأخرة للوحة المشروع.
func meetingAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var n int
	if err := sqlx.Get(q, &n, `SELECT count(*) FROM "PmMeetingAction" a JOIN "PmMeeting" m ON m.id=a."meetingId"
		WHERE m."projectId"=$1 AND m."voidedAt" IS NULL AND a.status='open' AND a."dueDate" < $2::date`, pid, today); err != nil {
		return nil, err
	}
	if n == 0 {
		return []pm.Alert{}, nil
	}
	return []pm.Alert{{Level: "warn", Text: fmt.Sprintf("%d قرار اجتماع فات موعده ولم يُنجز", n)}}, nil
}
