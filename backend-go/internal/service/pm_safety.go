package service

// ═══ 🦺 مركز القيادة ← سجل السلامة بالموقع (الموجة الثانية، الوحدة ٣٣) ═══
// كل حادث أو ملاحظة سلامة برقم HSE-NNN لكل مشروع، بنوعه وخطورته وتاريخه ومكانه وشنو انسوّى فوراً.
// الإجراءات التصحيحية بمسؤول وموعد، ويتسجّل تنفيذها. الحادث ما ينغلق وبيه إجراء مفتوح، والإصابة أو
// الضرر يحتاج سبب جذري وإجراء واحد منفّذ على الأقل. وأحاديث التوعية قبل الشغل بعدد الحاضرين.
// الغاية الوقاية والتعلّم — ماكو غرامات ولا خصم على أحد. ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

var pmSafetyKinds = []string{"near_miss", "unsafe_act", "unsafe_condition", "first_aid", "medical", "lost_time", "property_damage", "fire", "electrical", "environment"}

// pmSafetyObservation ملاحظات بلا إصابة ولا ضرر: إغلاقها ما يحتاج سبباً جذرياً ولا إجراءً منفّذاً.
var pmSafetyObservation = []string{"near_miss", "unsafe_act", "unsafe_condition"}

// pmSafetyInjury أنواع الإصابة اللي تنذر بالخطر وهي مفتوحة.
var pmSafetyInjury = []string{"medical", "lost_time", "fire", "electrical"}

var pmSafetyLabels = map[string]string{
	"near_miss": "كاد أن يقع", "unsafe_act": "تصرف غير آمن", "unsafe_condition": "وضع غير آمن", "first_aid": "إسعاف أولي",
	"medical": "علاج طبي", "lost_time": "إصابة مع انقطاع عن العمل", "property_damage": "ضرر بالممتلكات", "fire": "حريق",
	"electrical": "حادث كهربائي", "environment": "حادث بيئي",
}

const (
	pmSafetyLateDanger = 7  // إجراء تصحيحي متأخر أكثر من هذا = خطر
	pmSafetyTalkGap    = 14 // مشروع قائم بلا حديث توعية من هذا العدد من الأيام
	pmSafetyRecentDays = 30
)

type PmSafetyAction struct {
	ID         string     `db:"id" json:"id"`
	EventID    string     `db:"eventId" json:"-"`
	Action     string     `db:"action" json:"action"`
	Owner      string     `db:"owner" json:"owner"`
	DueOn      string     `db:"dueOn" json:"dueOn"`
	LateDays   *int       `db:"lateDays" json:"lateDays"` // فات موعده وما تنفّذ
	DoneOn     *string    `db:"doneOn" json:"doneOn"`
	DoneBy     *string    `db:"doneByName" json:"doneByName"`
	DoneNote   *string    `db:"doneNote" json:"doneNote"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

type PmSafetyEvent struct {
	ID              string           `db:"id" json:"id"`
	ProjectID       string           `db:"projectId" json:"projectId"`
	ProjectName     string           `db:"projectName" json:"projectName"`
	Code            string           `db:"code" json:"code"`
	Kind            string           `db:"kind" json:"kind"`
	Severity        string           `db:"severity" json:"severity"`
	OccurredOn      string           `db:"occurredOn" json:"occurredOn"`
	Place           *string          `db:"place" json:"place"`
	Description     string           `db:"description" json:"description"`
	ImmediateAction *string          `db:"immediateAction" json:"immediateAction"`
	PersonName      *string          `db:"personName" json:"personName"`
	LostDays        *int             `db:"lostDays" json:"lostDays"`
	Status          string           `db:"status" json:"status"`
	RootCause       *string          `db:"rootCause" json:"rootCause"`
	ClosedOn        *string          `db:"closedOn" json:"closedOn"`
	ClosedBy        *string          `db:"closedByName" json:"closedByName"`
	CloseNote       *string          `db:"closeNote" json:"closeNote"`
	CreatedBy       string           `db:"createdByName" json:"createdByName"`
	VoidedAt        *time.Time       `db:"voidedAt" json:"voidedAt"`
	VoidReason      *string          `db:"voidReason" json:"voidReason"`
	Actions         []PmSafetyAction `db:"-" json:"actions"`
}

type PmSafetyTalk struct {
	ID          string     `db:"id" json:"id"`
	ProjectID   string     `db:"projectId" json:"projectId"`
	ProjectName string     `db:"projectName" json:"projectName"`
	HeldOn      string     `db:"heldOn" json:"heldOn"`
	Topic       string     `db:"topic" json:"topic"`
	Attendees   int        `db:"attendees" json:"attendees"`
	Leader      string     `db:"leader" json:"leader"`
	Note        *string    `db:"note" json:"note"`
	CreatedBy   string     `db:"createdByName" json:"createdByName"`
	VoidedAt    *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason  *string    `db:"voidReason" json:"voidReason"`
}

type PmSafetySummary struct {
	Open           int     `db:"open" json:"open"`                     // حوادث وملاحظات مفتوحة
	OpenInjury     int     `db:"openInjury" json:"openInjury"`         // منها إصابات أو حرائق أو حوادث كهربائية
	ActionsOpen    int     `db:"actionsOpen" json:"actionsOpen"`       // إجراءات تصحيحية ما تنفّذت
	ActionsLate    int     `db:"actionsLate" json:"actionsLate"`       // منها فات موعدها
	NearMiss30     int     `db:"nearMiss30" json:"nearMiss30"`         // ملاحظات بلا إصابة خلال 30 يوماً (الإبلاغ عنها علامة صحية)
	Injuries30     int     `db:"injuries30" json:"injuries30"`         // حوادث فعلية (إصابة أو ضرر) خلال 30 يوماً
	Talks30        int     `db:"talks30" json:"talks30"`               // أحاديث توعية خلال 30 يوماً
	Attendance30   int     `db:"attendance30" json:"attendance30"`     // مجموع حضورها
	LostDays       int     `db:"lostDays" json:"lostDays"`             // أيام الانقطاع المسجلة (الكل)
	DaysSinceLTI   *int    `db:"daysSinceLti" json:"daysSinceLti"`     // أيام بلا إصابة مع انقطاع (فارغ = ما صارت أبداً)
	LastLTI        *string `db:"lastLti" json:"lastLti"`               // تاريخ آخر إصابة مع انقطاع
	LastTalk       *string `db:"lastTalk" json:"lastTalk"`             // تاريخ آخر حديث توعية
	DaysSinceTalk  *int    `db:"daysSinceTalk" json:"daysSinceTalk"`   // أيام من آخر حديث
	RecordedEvents int     `db:"recordedEvents" json:"recordedEvents"` // كل المسجّل غير الملغى
}

type PmSafety struct {
	Events  []PmSafetyEvent `json:"events"`
	Talks   []PmSafetyTalk  `json:"talks"`
	Summary PmSafetySummary `json:"summary"`
	Today   string          `json:"today"`
}

const pmSafetyEventCols = `SELECT ev.id, ev."projectId", pr.name AS "projectName", ` + `'HSE-' || lpad(ev.seq::text, 3, '0')` + ` AS code, ev.kind, ev.severity,
	to_char(ev."occurredOn",'YYYY-MM-DD') AS "occurredOn", ev.place, ev.description, ev."immediateAction", ev."personName", ev."lostDays",
	ev.status, ev."rootCause", to_char(ev."closedOn",'YYYY-MM-DD') AS "closedOn", ce.name AS "closedByName", ev."closeNote",
	e.name AS "createdByName", ev."voidedAt", ev."voidReason"
	FROM "PmSafetyEvent" ev JOIN "PmProject" pr ON pr.id=ev."projectId" JOIN "Employee" e ON e.id=ev."createdById"
	LEFT JOIN "Employee" ce ON ce.id=ev."closedById" `

// Safety سجل السلامة: لمشروع (كل شي، الملغى بالأخير)، أو لكل المشاريع غير المؤرشفة ("" = المفتوح والمغلق
// خلال 30 يوماً، وأحاديث آخر 30 يوماً).
func (s *PmService) Safety(projectID string) (*PmSafety, error) {
	today := s.Today()
	out := &PmSafety{Events: []PmSafetyEvent{}, Talks: []PmSafetyTalk{}, Today: today.Format("2006-01-02")}
	var pid any
	if projectID != "" {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
		pid = projectID
		if err := s.db.Select(&out.Events, pmSafetyEventCols+`WHERE ev."projectId"=$1
			ORDER BY ev."voidedAt" IS NOT NULL, ev.status='closed', ev."occurredOn" DESC, ev.seq DESC`, projectID); err != nil {
			return nil, err
		}
		if err := s.db.Select(&out.Talks, `SELECT t.id, t."projectId", pr.name AS "projectName", to_char(t."heldOn",'YYYY-MM-DD') AS "heldOn",
			t.topic, t.attendees, t.leader, t.note, e.name AS "createdByName", t."voidedAt", t."voidReason"
			FROM "PmSafetyTalk" t JOIN "PmProject" pr ON pr.id=t."projectId" JOIN "Employee" e ON e.id=t."createdById"
			WHERE t."projectId"=$1 ORDER BY t."voidedAt" IS NOT NULL, t."heldOn" DESC, t."createdAt" DESC LIMIT 200`, projectID); err != nil {
			return nil, err
		}
	} else {
		if err := s.db.Select(&out.Events, pmSafetyEventCols+`WHERE pr."archivedAt" IS NULL AND ev."voidedAt" IS NULL
			AND (ev.status='open' OR ev."closedOn" >= $1::date - $2::int)
			ORDER BY ev.status='closed', ev.kind = ANY($3) DESC, ev."occurredOn" DESC, pr.name, ev.seq`, today, pmSafetyRecentDays, pq.Array(pmSafetyInjury)); err != nil {
			return nil, err
		}
		if err := s.db.Select(&out.Talks, `SELECT t.id, t."projectId", pr.name AS "projectName", to_char(t."heldOn",'YYYY-MM-DD') AS "heldOn",
			t.topic, t.attendees, t.leader, t.note, e.name AS "createdByName", t."voidedAt", t."voidReason"
			FROM "PmSafetyTalk" t JOIN "PmProject" pr ON pr.id=t."projectId" JOIN "Employee" e ON e.id=t."createdById"
			WHERE pr."archivedAt" IS NULL AND t."voidedAt" IS NULL AND t."heldOn" >= $1::date - $2::int
			ORDER BY t."heldOn" DESC, pr.name LIMIT 200`, today, pmSafetyRecentDays); err != nil {
			return nil, err
		}
	}
	ids := make([]string, 0, len(out.Events))
	at := map[string]int{}
	for i, e := range out.Events {
		out.Events[i].Actions = []PmSafetyAction{}
		ids = append(ids, e.ID)
		at[e.ID] = i
	}
	if len(ids) > 0 {
		var acts []PmSafetyAction
		if err := s.db.Select(&acts, `SELECT a.id, a."eventId", a.action, a.owner, to_char(a."dueOn",'YYYY-MM-DD') AS "dueOn",
			CASE WHEN a."doneOn" IS NULL AND a."voidedAt" IS NULL AND a."dueOn" < $2::date THEN ($2::date - a."dueOn") END AS "lateDays",
			to_char(a."doneOn",'YYYY-MM-DD') AS "doneOn", de.name AS "doneByName", a."doneNote", a."voidedAt", a."voidReason"
			FROM "PmSafetyAction" a LEFT JOIN "Employee" de ON de.id=a."doneById"
			WHERE a."eventId" = ANY($1) ORDER BY a."voidedAt" IS NOT NULL, a."doneOn" IS NOT NULL, a."dueOn", a."createdAt"`, pq.Array(ids), today); err != nil {
			return nil, err
		}
		for _, a := range acts {
			out.Events[at[a.EventID]].Actions = append(out.Events[at[a.EventID]].Actions, a)
		}
	}
	sm, err := s.safetySummary(pid, today)
	if err != nil {
		return nil, err
	}
	out.Summary = *sm
	return out, nil
}

// safetySummary المؤشرات من القاعدة مباشرة (ما تعتمد على المعروض). pid فارغ = كل المشاريع غير المؤرشفة.
func (s *PmService) safetySummary(pid any, today time.Time) (*PmSafetySummary, error) {
	var sm PmSafetySummary
	err := s.db.Get(&sm, `WITH p AS (SELECT id FROM "PmProject" WHERE "archivedAt" IS NULL AND ($1::text IS NULL OR id=$1)),
		ev AS (SELECT id, kind, status, "occurredOn", "lostDays" FROM "PmSafetyEvent" WHERE "voidedAt" IS NULL AND "projectId" IN (SELECT id FROM p)),
		ac AS (SELECT a.id, a."dueOn" FROM "PmSafetyAction" a JOIN ev ON ev.id=a."eventId" WHERE a."voidedAt" IS NULL AND a."doneOn" IS NULL AND ev.status='open'),
		tk AS (SELECT "heldOn", attendees FROM "PmSafetyTalk" WHERE "voidedAt" IS NULL AND "projectId" IN (SELECT id FROM p)),
		lt AS (SELECT max("occurredOn") AS d FROM ev WHERE kind='lost_time'),
		lk AS (SELECT max("heldOn") AS d FROM tk)
		SELECT (SELECT count(*) FROM ev WHERE status='open') AS open,
			(SELECT count(*) FROM ev WHERE status='open' AND kind = ANY($3)) AS "openInjury",
			(SELECT count(*) FROM ac) AS "actionsOpen",
			(SELECT count(*) FROM ac WHERE "dueOn" < $2::date) AS "actionsLate",
			(SELECT count(*) FROM ev WHERE kind = ANY($4) AND "occurredOn" > $2::date - $5::int) AS "nearMiss30",
			(SELECT count(*) FROM ev WHERE NOT (kind = ANY($4)) AND "occurredOn" > $2::date - $5::int) AS "injuries30",
			(SELECT count(*) FROM tk WHERE "heldOn" > $2::date - $5::int) AS "talks30",
			(SELECT COALESCE(sum(attendees),0) FROM tk WHERE "heldOn" > $2::date - $5::int) AS "attendance30",
			(SELECT COALESCE(sum("lostDays"),0) FROM ev) AS "lostDays",
			(SELECT count(*) FROM ev) AS "recordedEvents",
			to_char((SELECT d FROM lt),'YYYY-MM-DD') AS "lastLti", ($2::date - (SELECT d FROM lt)) AS "daysSinceLti",
			to_char((SELECT d FROM lk),'YYYY-MM-DD') AS "lastTalk", ($2::date - (SELECT d FROM lk)) AS "daysSinceTalk"`,
		pid, today, pq.Array(pmSafetyInjury), pq.Array(pmSafetyObservation), pmSafetyRecentDays)
	if err != nil {
		return nil, err
	}
	return &sm, nil
}

// ═══ الكتابة ═══

type PmSafetyActionInput struct {
	Action string `json:"action"`
	Owner  string `json:"owner"`
	DueOn  string `json:"dueOn"`
}

type PmSafetyEventInput struct {
	Kind            string                `json:"kind"`
	Severity        string                `json:"severity"`
	OccurredOn      string                `json:"occurredOn"`
	Place           *string               `json:"place"`
	Description     string                `json:"description"`
	ImmediateAction *string               `json:"immediateAction"`
	PersonName      *string               `json:"personName"`
	LostDays        *int                  `json:"lostDays"`
	Actions         []PmSafetyActionInput `json:"actions"`
}

func (s *PmService) safetyDay(v, what string) (time.Time, error) {
	d, err := pdate(&v, what)
	if err != nil {
		return time.Time{}, err
	}
	if d == nil {
		return time.Time{}, PmUserErr(what + " مطلوب")
	}
	return *d, nil
}

func (in *PmSafetyActionInput) check(s *PmService, occurred time.Time) (time.Time, error) {
	in.Action, in.Owner = strings.TrimSpace(in.Action), strings.TrimSpace(in.Owner)
	switch {
	case runes(in.Action) < 3 || runes(in.Action) > 300:
		return time.Time{}, PmUserErr("الإجراء التصحيحي من 3 إلى 300 حرف")
	case runes(in.Owner) < 2 || runes(in.Owner) > 120:
		return time.Time{}, PmUserErr("المسؤول عن الإجراء من حرفين إلى 120")
	}
	due, err := s.safetyDay(in.DueOn, "موعد الإجراء")
	if err != nil {
		return due, err
	}
	if due.Before(occurred) {
		return due, PmUserErr("موعد الإجراء قبل تاريخ الحادث")
	}
	return due, nil
}

func insertSafetyAction(tx *sqlx.Tx, actor, eventID string, in PmSafetyActionInput, due time.Time) error {
	_, err := tx.Exec(`INSERT INTO "PmSafetyAction" ("eventId", action, owner, "dueOn", "createdById") VALUES ($1,$2,$3,$4,$5)`,
		eventID, in.Action, in.Owner, due, actor)
	return err
}

// AddSafetyEvent يسجّل حادثاً أو ملاحظة سلامة، ويا إجراءات تصحيحية اختيارية.
func (s *PmService) AddSafetyEvent(actor, projectID string, in PmSafetyEventInput) (string, error) {
	in.Description = strings.TrimSpace(in.Description)
	in.Place, in.ImmediateAction, in.PersonName = trim(in.Place), trim(in.ImmediateAction), trim(in.PersonName)
	if in.Severity == "" {
		in.Severity = "low"
	}
	switch {
	case !oneOf(in.Kind, pmSafetyKinds...):
		return "", PmUserErr("نوع الحادث")
	case !oneOf(in.Severity, "low", "medium", "high"):
		return "", PmUserErr("درجة الخطورة")
	case runes(in.Description) < 5 || runes(in.Description) > 2000:
		return "", PmUserErr("وصف ما حدث من 5 إلى 2000 حرف")
	case in.Place != nil && runes(*in.Place) > 160:
		return "", PmUserErr("المكان أطول من 160 حرفاً")
	case in.PersonName != nil && runes(*in.PersonName) > 120:
		return "", PmUserErr("اسم المصاب أطول من 120 حرفاً")
	case in.ImmediateAction != nil && runes(*in.ImmediateAction) > 1000:
		return "", PmUserErr("الإجراء الفوري أطول من 1000 حرف")
	case in.LostDays != nil && in.Kind != "lost_time":
		return "", PmUserErr("أيام الانقطاع للإصابة مع انقطاع عن العمل فقط")
	case in.LostDays != nil && (*in.LostDays < 0 || *in.LostDays > 365):
		return "", PmUserErr("أيام الانقطاع من 0 إلى 365")
	case len(in.Actions) > 20:
		return "", PmUserErr("أكثر من 20 إجراءً بمرة وحدة")
	}
	occurred, err := s.safetyDay(in.OccurredOn, "تاريخ الحادث")
	if err != nil {
		return "", err
	}
	if occurred.After(s.Today()) {
		return "", PmUserErr("تاريخ الحادث بالمستقبل")
	}
	dues := make([]time.Time, len(in.Actions))
	for i := range in.Actions {
		if dues[i], err = in.Actions[i].check(s, occurred); err != nil {
			return "", err
		}
	}
	var id string
	var seq int
	// تفاصيل سجل المشروع بلا اسم المصاب.
	detail := pmSafetyLabels[in.Kind] + " · " + in.OccurredOn
	if in.Place != nil {
		detail += " · " + *in.Place
	}
	err = s.tx(projectID, actor, "safety.event", detail, func(tx *sqlx.Tx) error {
		if err := tx.Get(&seq, `SELECT COALESCE(max(seq),0)+1 FROM "PmSafetyEvent" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		if err := tx.Get(&id, `INSERT INTO "PmSafetyEvent" ("projectId", seq, kind, severity, "occurredOn", place, description, "immediateAction", "personName", "lostDays", "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			projectID, seq, in.Kind, in.Severity, occurred, in.Place, in.Description, in.ImmediateAction, in.PersonName, in.LostDays, actor); err != nil {
			return err
		}
		for i, a := range in.Actions {
			if err := insertSafetyAction(tx, actor, id, a, dues[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

type pmSafetyRef struct {
	Project  string     `db:"projectId"`
	Code     string     `db:"code"`
	Kind     string     `db:"kind"`
	Status   string     `db:"status"`
	Occurred time.Time  `db:"occurredOn"`
	Voided   *time.Time `db:"voidedAt"`
}

func (s *PmService) safetyRef(q sqlx.Queryer, id string, lock bool) (pmSafetyRef, error) {
	var r pmSafetyRef
	sql := `SELECT "projectId", 'HSE-' || lpad(seq::text, 3, '0') AS code, kind, status, "occurredOn", "voidedAt" FROM "PmSafetyEvent" WHERE id=$1`
	if lock {
		sql += ` FOR UPDATE`
	}
	if err := sqlx.Get(q, &r, sql, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

// AddSafetyAction يضيف إجراءً تصحيحياً لحادث مفتوح.
func (s *PmService) AddSafetyAction(actor, eventID string, in PmSafetyActionInput) error {
	r, err := s.safetyRef(s.db, eventID, false)
	if err != nil {
		return err
	}
	due, err := in.check(s, r.Occurred)
	if err != nil {
		return err
	}
	return s.tx(r.Project, actor, "safety.action", r.Code+": "+in.Action+" · "+in.Owner, func(tx *sqlx.Tx) error {
		r, err := s.safetyRef(tx, eventID, true)
		if err != nil {
			return err
		}
		if r.Voided != nil || r.Status != "open" {
			return PmUserErr("الحادث " + r.Code + " مغلق أو ملغى")
		}
		return insertSafetyAction(tx, actor, eventID, in, due)
	})
}

type pmSafetyActionRef struct {
	pmSafetyRef
	Event  string     `db:"eventId"`
	Action string     `db:"action"`
	Done   *time.Time `db:"doneOn"`
	AVoid  *time.Time `db:"aVoidedAt"`
}

func (s *PmService) safetyActionRef(q sqlx.Queryer, id string) (pmSafetyActionRef, error) {
	var r pmSafetyActionRef
	if err := sqlx.Get(q, &r, `SELECT ev."projectId", 'HSE-' || lpad(ev.seq::text, 3, '0') AS code, ev.kind, ev.status, ev."occurredOn", ev."voidedAt",
		a."eventId", a.action, a."doneOn", a."voidedAt" AS "aVoidedAt"
		FROM "PmSafetyAction" a JOIN "PmSafetyEvent" ev ON ev.id=a."eventId" WHERE a.id=$1 FOR UPDATE OF a, ev`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmSafetyDone struct {
	DoneOn string  `json:"doneOn"`
	Note   *string `json:"note"`
}

// DoneSafetyAction يسجّل تنفيذ الإجراء التصحيحي.
func (s *PmService) DoneSafetyAction(actor, actionID string, in PmSafetyDone) error {
	in.Note = trim(in.Note)
	if in.Note != nil && runes(*in.Note) > 500 {
		return PmUserErr("ملاحظة التنفيذ أطول من 500 حرف")
	}
	done, err := s.safetyDay(in.DoneOn, "تاريخ التنفيذ")
	if err != nil {
		return err
	}
	if done.After(s.Today()) {
		return PmUserErr("تاريخ التنفيذ بالمستقبل")
	}
	pre, err := s.safetyActionRef(s.db, actionID)
	if err != nil {
		return err
	}
	return s.tx(pre.Project, actor, "safety.action_done", pre.Code+": "+pre.Action, func(tx *sqlx.Tx) error {
		r, err := s.safetyActionRef(tx, actionID)
		if err != nil {
			return err
		}
		switch {
		case r.Voided != nil || r.Status != "open":
			return PmUserErr("الحادث " + r.Code + " مغلق أو ملغى")
		case r.AVoid != nil:
			return PmUserErr("الإجراء ملغى")
		case r.Done != nil:
			return PmUserErr("الإجراء منفّذ مسبقاً")
		case done.Before(r.Occurred):
			return PmUserErr("تاريخ التنفيذ قبل تاريخ الحادث")
		}
		res, err := tx.Exec(`UPDATE "PmSafetyAction" SET "doneOn"=$2, "doneById"=$3, "doneNote"=$4 WHERE id=$1 AND "doneOn" IS NULL AND "voidedAt" IS NULL`,
			actionID, done, actor, in.Note)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// VoidSafetyAction يلغي إجراءً ما تنفّذ (بسبب)، والحادث بعده مفتوح.
func (s *PmService) VoidSafetyAction(actor, actionID, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pre, err := s.safetyActionRef(s.db, actionID)
	if err != nil {
		return err
	}
	return s.tx(pre.Project, actor, "safety.action_void", pre.Code+": "+pre.Action+" — "+reason, func(tx *sqlx.Tx) error {
		r, err := s.safetyActionRef(tx, actionID)
		if err != nil {
			return err
		}
		switch {
		case r.Voided != nil || r.Status != "open":
			return PmUserErr("الحادث " + r.Code + " مغلق أو ملغى")
		case r.AVoid != nil:
			return PmUserErr("الإجراء ملغى مسبقاً")
		case r.Done != nil:
			return PmUserErr("الإجراء منفّذ — ما ينلغى")
		}
		res, err := tx.Exec(`UPDATE "PmSafetyAction" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL AND "doneOn" IS NULL`,
			actionID, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

type PmSafetyClose struct {
	ClosedOn  string  `json:"closedOn"`
	RootCause *string `json:"rootCause"`
	Note      *string `json:"note"`
}

// CloseSafetyEvent يغلق الحادث: كل إجراءاته منفّذة أو ملغاة، والإصابة أو الضرر يحتاج سبباً جذرياً
// وإجراءً منفّذاً واحداً على الأقل.
func (s *PmService) CloseSafetyEvent(actor, id string, in PmSafetyClose) error {
	in.RootCause, in.Note = trim(in.RootCause), trim(in.Note)
	switch {
	case in.RootCause != nil && runes(*in.RootCause) > 1000:
		return PmUserErr("السبب الجذري أطول من 1000 حرف")
	case in.Note != nil && runes(*in.Note) > 500:
		return PmUserErr("ملاحظة الإغلاق أطول من 500 حرف")
	}
	closed, err := s.safetyDay(in.ClosedOn, "تاريخ الإغلاق")
	if err != nil {
		return err
	}
	if closed.After(s.Today()) {
		return PmUserErr("تاريخ الإغلاق بالمستقبل")
	}
	pre, err := s.safetyRef(s.db, id, false)
	if err != nil {
		return err
	}
	return s.tx(pre.Project, actor, "safety.close", pre.Code, func(tx *sqlx.Tx) error {
		r, err := s.safetyRef(tx, id, true)
		if err != nil {
			return err
		}
		observation := oneOf(r.Kind, pmSafetyObservation...)
		switch {
		case r.Voided != nil:
			return PmUserErr("الحادث ملغى")
		case r.Status != "open":
			return PmUserErr("الحادث مغلق مسبقاً")
		case closed.Before(r.Occurred):
			return PmUserErr("تاريخ الإغلاق قبل تاريخ الحادث")
		case !observation && (in.RootCause == nil || runes(*in.RootCause) < 3):
			return PmUserErr("اكتب السبب الجذري للإصابة أو الضرر قبل الإغلاق")
		}
		var c struct {
			Open int `db:"open"`
			Done int `db:"done"`
		}
		if err := tx.Get(&c, `SELECT count(*) FILTER (WHERE "doneOn" IS NULL) AS open, count(*) FILTER (WHERE "doneOn" IS NOT NULL) AS done
			FROM "PmSafetyAction" WHERE "eventId"=$1 AND "voidedAt" IS NULL`, id); err != nil {
			return err
		}
		if c.Open > 0 {
			return PmUserErr(fmt.Sprintf("بالحادث %d إجراء تصحيحي ما تنفّذ — نفّذه أو ألغه بسبب أولاً", c.Open))
		}
		if !observation && c.Done == 0 {
			return PmUserErr("الإصابة أو الضرر يحتاج إجراءً تصحيحياً منفّذاً واحداً على الأقل حتى ما يتكرر")
		}
		res, err := tx.Exec(`UPDATE "PmSafetyEvent" SET status='closed', "closedOn"=$2, "closedById"=$3, "rootCause"=COALESCE($4, "rootCause"), "closeNote"=$5
			WHERE id=$1 AND status='open' AND "voidedAt" IS NULL`, id, closed, actor, in.RootCause, in.Note)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// VoidSafetyEvent يلغي حادثاً مسجلاً غلط (بسبب). إجراءاته تبقى بتاريخها وتختفي ويا الحادث.
func (s *PmService) VoidSafetyEvent(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pre, err := s.safetyRef(s.db, id, false)
	if err != nil {
		return err
	}
	return s.tx(pre.Project, actor, "safety.void", pre.Code+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmSafetyEvent" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return PmUserErr("الحادث ملغى مسبقاً")
		}
		return nil
	})
}

type PmSafetyTalkInput struct {
	HeldOn    string  `json:"heldOn"`
	Topic     string  `json:"topic"`
	Attendees int     `json:"attendees"`
	Leader    string  `json:"leader"`
	Note      *string `json:"note"`
}

// AddSafetyTalk يسجّل حديث توعية سلامة بالموقع.
func (s *PmService) AddSafetyTalk(actor, projectID string, in PmSafetyTalkInput) (string, error) {
	in.Topic, in.Leader, in.Note = strings.TrimSpace(in.Topic), strings.TrimSpace(in.Leader), trim(in.Note)
	switch {
	case runes(in.Topic) < 3 || runes(in.Topic) > 200:
		return "", PmUserErr("موضوع الحديث من 3 إلى 200 حرف")
	case runes(in.Leader) < 2 || runes(in.Leader) > 120:
		return "", PmUserErr("اسم مقدّم الحديث من حرفين إلى 120")
	case in.Attendees < 1 || in.Attendees > 500:
		return "", PmUserErr("عدد الحاضرين من 1 إلى 500")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظات أطول من 500 حرف")
	}
	held, err := s.safetyDay(in.HeldOn, "تاريخ الحديث")
	if err != nil {
		return "", err
	}
	if held.After(s.Today()) {
		return "", PmUserErr("تاريخ الحديث بالمستقبل")
	}
	var id string
	err = s.tx(projectID, actor, "safety.talk", fmt.Sprintf("%s · %d حاضراً · %s", in.Topic, in.Attendees, in.HeldOn), func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmSafetyTalk" ("projectId", "heldOn", topic, attendees, leader, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, projectID, held, in.Topic, in.Attendees, in.Leader, in.Note, actor)
	})
	return id, err
}

// VoidSafetyTalk يلغي حديث توعية مسجلاً غلط (بسبب).
func (s *PmService) VoidSafetyTalk(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var t struct {
		Project string `db:"projectId"`
		Topic   string `db:"topic"`
	}
	if err := s.db.Get(&t, `SELECT "projectId", topic FROM "PmSafetyTalk" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	return s.tx(t.Project, actor, "safety.talk_void", t.Topic+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmSafetyTalk" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return PmUserErr("الحديث ملغى مسبقاً")
		}
		return nil
	})
}

// safetyAlerts إنذارات السلامة للمشروع: إصابة أو حادث خطير مفتوح، وإجراء تصحيحي متأخر، ومشروع قائم
// انقطعت أحاديث التوعية بيه (إذا بدأ يسجّلها).
func safetyAlerts(q sqlx.Queryer, pid, status string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Serious  int  `db:"serious"`
		Late     int  `db:"late"`
		VeryLate int  `db:"veryLate"`
		TalkGap  *int `db:"talkGap"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		(SELECT count(*) FROM "PmSafetyEvent" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND status='open' AND (kind = ANY($3) OR severity='high')) AS serious,
		(SELECT count(*) FROM "PmSafetyAction" a JOIN "PmSafetyEvent" ev ON ev.id=a."eventId"
			WHERE ev."projectId"=$1 AND ev."voidedAt" IS NULL AND ev.status='open' AND a."voidedAt" IS NULL AND a."doneOn" IS NULL AND a."dueOn" < $2::date) AS late,
		(SELECT count(*) FROM "PmSafetyAction" a JOIN "PmSafetyEvent" ev ON ev.id=a."eventId"
			WHERE ev."projectId"=$1 AND ev."voidedAt" IS NULL AND ev.status='open' AND a."voidedAt" IS NULL AND a."doneOn" IS NULL AND a."dueOn" < $2::date - $4::int) AS "veryLate",
		($2::date - (SELECT max("heldOn") FROM "PmSafetyTalk" WHERE "projectId"=$1 AND "voidedAt" IS NULL)) AS "talkGap"`,
		pid, today, pq.Array(pmSafetyInjury), pmSafetyLateDanger); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Serious > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d حادث سلامة خطير أو بإصابة ما زال مفتوحاً", c.Serious)})
	}
	if c.Late > 0 {
		lv := "warn"
		if c.VeryLate > 0 {
			lv = "danger"
		}
		out = append(out, pm.Alert{Level: lv, Text: fmt.Sprintf("%d إجراء سلامة تصحيحي فات موعده ولم يُنفّذ", c.Late)})
	}
	if status == "active" && c.TalkGap != nil && *c.TalkGap > pmSafetyTalkGap {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("لا حديث توعية سلامة بالموقع منذ أكثر من %d يوماً", pmSafetyTalkGap)})
	}
	return out, nil
}
