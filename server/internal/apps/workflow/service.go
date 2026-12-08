// Package workflow — محرك الموافقات «يقرر/يرفع». أي تطبيق يفتح طلب على سجل عنده (Start داخل معاملته)،
// والطلب يمشي بسلسلة المناصب: اللي ماسك الكرسي اليوم يقرر، أو يرفع للأعلى، وآخر السلسلة المالك.
package workflow

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNotYours = httpx.NotFound{Msg: "الطلب مو موجود أو مو بانتظارك"}

func (s *Service) today() time.Time {
	if s.Now == nil {
		return clock.Day(time.Now())
	}
	return clock.Day(s.Now())
}

// ═══ السلسلة ═══

type pos struct {
	ID      string
	Unit    string
	Name    string
	Rank    int
	Reports sql.NullString
}

type q interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// المناصب الفعالة بس (النسخة الفعالة).
const posCols = `SELECT p.id, p.unit_id, p.name_ar, p.authority_rank, p.reports_to FROM org_positions p
	JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active'
	JOIN org_units u ON u.id = p.unit_id AND u.active WHERE p.active`

func onePos(ctx context.Context, x q, where string, args ...any) (*pos, error) {
	var p pos
	err := x.QueryRowContext(ctx, posCols+" AND "+where+` ORDER BY p.authority_rank DESC, p.sort_order, p.code LIMIT 1`, args...).
		Scan(&p.ID, &p.Unit, &p.Name, &p.Rank, &p.Reports)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

func parentUnit(ctx context.Context, x q, unit string) (string, error) {
	var p sql.NullString
	err := x.QueryRowContext(ctx, `SELECT parent_id FROM org_units WHERE id = $1`, unit).Scan(&p)
	return p.String, err
}

// topFrom أعلى كرسي بالوحدة، وإذا ماكو بأقرب وحدة فوگها.
func topFrom(ctx context.Context, x q, unit string) (*pos, error) {
	for u := unit; u != ""; {
		p, err := onePos(ctx, x, `p.unit_id = $1`, u)
		if err != nil || p != nil {
			return p, err
		}
		if u, err = parentUnit(ctx, x, u); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// next الكرسي الأعلى: المسؤول المكتوب (reports_to)، وإلا أعلى كرسي برتبة أعلى بنفس الوحدة،
// وإلا أعلى كرسي بالوحدة اللي فوگها. nil = المالك.
func next(ctx context.Context, x q, p *pos) (*pos, error) {
	if p.Reports.Valid {
		if n, err := onePos(ctx, x, `p.id = $1`, p.Reports.String); err != nil || n != nil {
			return n, err
		}
	}
	if n, err := onePos(ctx, x, `p.unit_id = $1 AND p.authority_rank > $2`, p.Unit, p.Rank); err != nil || n != nil {
		return n, err
	}
	parent, err := parentUnit(ctx, x, p.Unit)
	if err != nil || parent == "" {
		return nil, err
	}
	return topFrom(ctx, x, parent)
}

// first أول كرسي يقرر: فوگ كرسي صاحب الطلب بالوحدة (أو بأقرب وحدة فوگها)، وإذا ما إله كرسي بالسلسلة = أعلى كرسي بالوحدة.
func (s *Service) first(ctx context.Context, x q, requester, unit string) (*pos, error) {
	for u := unit; u != ""; {
		mine, err := onePos(ctx, x, `p.unit_id = $1 AND p.id IN (SELECT position_id FROM org_effective_assignments($2) WHERE account_id = $3)`, u, s.today(), requester)
		if err != nil {
			return nil, err
		}
		if mine != nil {
			return next(ctx, x, mine)
		}
		if u, err = parentUnit(ctx, x, u); err != nil {
			return nil, err
		}
	}
	return topFrom(ctx, x, unit)
}

// holders منو ماسك الكرسي اليوم (الوكيل بدل الأصلي). لو الهيكل تبدّل، الكرسي الجديد اللي ورثه.
func (s *Service) holders(ctx context.Context, x q, position string) ([]string, error) {
	rows, err := x.QueryContext(ctx, `SELECT DISTINCT account_id FROM org_effective_assignments($1)
		WHERE position_id = $2 OR position_id IN (SELECT id FROM org_positions WHERE predecessor_id = $2)`, s.today(), position)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func without(ids []string, x string) []string {
	out := ids[:0:0]
	for _, id := range ids {
		if id != x {
			out = append(out, id)
		}
	}
	return out
}

func ownerID(ctx context.Context, x q) (string, error) {
	var id string
	err := x.QueryRowContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// limitFor حد كرسي برتبة rank بمسار flow. has=false = المسار بلا حدود.
// اكو حدود بس ولا وحدة توصل لهاي الرتبة = حده صفر.
func limitFor(ctx context.Context, x q, flow string, rank int) (limit int64, enforced, has bool, err error) {
	err = x.QueryRowContext(ctx, `SELECT max_amount, enforced FROM workflow_limits WHERE flow = $1 AND active AND min_rank <= $2
		ORDER BY min_rank DESC LIMIT 1`, flow, rank).Scan(&limit, &enforced)
	if err == nil {
		return limit, enforced, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, err
	}
	var enf sql.NullBool
	if err = x.QueryRowContext(ctx, `SELECT bool_or(enforced) FROM workflow_limits WHERE flow = $1 AND active`, flow).Scan(&enf); err != nil {
		return 0, false, false, err
	}
	return 0, enf.Bool, enf.Valid, nil
}

func over(amount sql.NullInt64, limit int64, has bool) bool {
	return has && amount.Valid && amount.Int64 > limit
}

func step(ctx context.Context, x q, req string, no int, position *pos, event, actor, note string, overLimit bool) error {
	var pid any
	if position != nil {
		pid = position.ID
	}
	_, err := x.ExecContext(ctx, `INSERT INTO workflow_steps (request_id, step_no, position_id, event, actor_id, note, over_limit) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		req, no, pid, event, nz(actor), nz(note), overLimit)
	return err
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type row struct {
	ID, Flow, Unit, Title, RequestedBy, Status string
	OpenedBy                                   string // مراجعة 12-04: اللي فتحه (بالنيابة يختلف عن صاحبه) — ما يقرر هو هم
	SubjectType, SubjectID                     string
	Link                                       sql.NullString
	Amount                                     sql.NullInt64
	StepNo                                     int
	StepPos                                    sql.NullString
	Def                                        sql.NullString // تعريف المسار (NULL = السلسلة)
	DefStep                                    int            // الخطوة بالمسار؛ أكبر من عدد الخطوات = صعود بالحد
}

// settle يوصّل الطلب لأول كرسي بيه أحد غير صاحب الطلب (وإذا byLimit: وحده يقبل المبلغ لو الحد إجباري)،
// ويسجل كل كرسي انعبر وليش، ويبلّغ اللي صار عندهم. خطوات المسار المرسوم byLimit=false: كلها لازم توافق.
func (s *Service) settle(ctx context.Context, x q, r row, cand *pos, by string, byLimit bool) error {
	seen := map[string]bool{}
	no := r.StepNo
	for cand != nil {
		if seen[cand.ID] {
			cand = nil // دورة بالمسؤولين — للمالك
			break
		}
		seen[cand.ID] = true
		hs, err := s.holders(ctx, x, cand.ID)
		if err != nil {
			return err
		}
		why := ""
		avail := without(without(hs, r.RequestedBy), r.OpenedBy)
		if len(avail) == 0 {
			why = "الكرسي شاغر أو صاحب الطلب نفسه ماسكه"
			if len(hs) == 0 {
				why = "الكرسي شاغر"
			}
		} else if !byLimit {
			// خطوة مسار: الكرسي بيه أحد — يقرر هو
		} else if lim, enf, has, err := limitFor(ctx, x, r.Flow, cand.Rank); err != nil {
			return err
		} else if enf && over(r.Amount, lim, has) {
			why = "المبلغ فوگ حد الكرسي (" + strconv.FormatInt(lim, 10) + ")"
		}
		if why == "" {
			// ATTENDANCE ٦.٣ «ونائبه وقت إجازة المدير»: ماسكي الكرسي كلهم بإجازة اليوم ← نائبه (away.go)
			d, err := s.coverFor(ctx, x, r, cand, avail)
			if err != nil {
				return err
			}
			if d == nil || seen[d.ID] {
				break
			}
			no++
			if err := step(ctx, x, r.ID, no, cand, "skipped", "", "«"+cand.Name+"» بإجازة اليوم — للنائب «"+d.Name+"»", false); err != nil {
				return err
			}
			cand = d
			continue
		}
		no++
		if err := step(ctx, x, r.ID, no, cand, "skipped", "", why, false); err != nil {
			return err
		}
		if cand, err = next(ctx, x, cand); err != nil {
			return err
		}
	}
	no++
	var pid any
	if cand != nil {
		pid = cand.ID
	}
	if _, err := x.ExecContext(ctx, `UPDATE workflow_requests SET step_position = $2, step_no = $3 WHERE id = $1`, r.ID, pid, no); err != nil {
		return err
	}
	if err := step(ctx, x, r.ID, no, cand, "assigned", "", "", false); err != nil {
		return err
	}
	var to []string
	if cand != nil {
		hs, err := s.holders(ctx, x, cand.ID)
		if err != nil {
			return err
		}
		to = without(without(hs, r.RequestedBy), r.OpenedBy)
	} else {
		o, err := ownerID(ctx, x)
		if err != nil {
			return err
		}
		if o != "" {
			to = []string{o}
		}
	}
	for _, a := range to {
		if err := notifications.Notify(ctx, x, notifications.New{AccountID: a, Category: "approval", High: true,
			Title: "طلب بانتظار قرارك: " + r.Title, Link: "/me/approvals", CreatedBy: by,
			EventKey: "wf:" + r.ID + ":" + strconv.Itoa(no)}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ فتح طلب (للتطبيقات) ═══

// DefaultPath رمز المسار الافتراضي لأي مسار طلبات: إذا الأدمن نشر مسار بهالرمز، الطلبات اللي ما تحدد مسار تمشي بيه.
const DefaultPath = "default"

// Start طلب موافقة جديد. UnitID = وحدة السجل (منها تبدي السلسلة). Amount اختياري.
type Start struct {
	Flow        string
	SubjectType string
	SubjectID   string
	UnitID      string
	Title       string
	Link        string
	Amount      *int64
	// For صاحب الطلب لو المسؤول يفتحه بالنيابة (مثلاً إجازة موظف تلفونه مطفي). فاضي = اللي يفتحه.
	// السلسلة والمسار ومنع الموافقة على طلبك كلها على صاحب الطلب.
	For string
	// Path رمز مسار مرسوم (مثلاً leave_default). فاضي = السلسلة التلقائية. رمز بلا نسخة منشورة = خطأ (ما نرجع للسلسلة بصمت).
	Path string
}

// Open يفتح طلب **داخل معاملة اللي يناديه** ويوصله لأول كرسي يقرر. طلب المالك ينقبل فوراً
// (ما يحتاج موافقة) — والـOnClose ينادى بنفس المعاملة. يرجع رقم الطلب وحالته.
func (s *Service) Open(ctx context.Context, tx *sql.Tx, by core.Actor, in Start) (id, status string, err error) {
	f, ok := flowOf(in.Flow)
	if !ok {
		return "", "", errors.New("workflow: مسار مو مسجل: " + in.Flow)
	}
	if by.Kind != core.Staff || by.ID == "" {
		return "", "", uerr{Msg: "طلبات الموافقة للموظفين بس"}
	}
	requester := by.ID
	if in.For != "" && in.For != by.ID {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, in.For).Scan(&ok); err != nil {
			return "", "", err
		}
		if !ok {
			return "", "", uerr{Msg: "صاحب الطلب لازم موظف فعال"}
		}
		requester = in.For
	}
	in.Title = strings.TrimSpace(in.Title)
	if n := utf8.RuneCountInString(in.Title); n < 2 || n > 160 {
		return "", "", uerr{Msg: "عنوان الطلب من 2 لـ160 حرف"}
	}
	if in.Amount != nil && *in.Amount < 0 {
		return "", "", uerr{Msg: "المبلغ ما يكون بالسالب"}
	}
	if (f.AmountLabel != "") != (in.Amount != nil) {
		return "", "", errors.New("workflow: المسار " + in.Flow + " والمبلغ ما متطابقين")
	}
	var unitOK bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.id::text = $1 AND u.active)`, in.UnitID).Scan(&unitOK); err != nil {
		return "", "", err
	}
	if !unitOK {
		return "", "", uerr{Msg: "وحدة الطلب لازم تكون فعالة بالهيكل الفعال"}
	}
	var path *Path
	var defID, defStep any
	if in.Path == "" {
		// (لوفي 12-03) المسار اللي رمزه default = المسار الافتراضي لهالطلبات (الأدمن يرسمه). بلاه = السلسلة.
		if path, err = activePath(ctx, tx, in.Flow, DefaultPath); err != nil {
			return "", "", err
		}
		if path != nil {
			defID, defStep = path.ID, 1
		}
	} else {
		if path, err = activePath(ctx, tx, in.Flow, in.Path); err != nil {
			return "", "", err
		}
		if path == nil {
			return "", "", uerr{Msg: "مسار الموافقة «" + in.Path + "» ما منشور — الأدمن ينشره من «مسارات الموافقة»"}
		}
		defID, defStep = path.ID, 1
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO workflow_requests (flow, subject_type, subject_id, unit_id, title, link, amount, requested_by, definition_id, def_step)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		in.Flow, in.SubjectType, in.SubjectID, in.UnitID, in.Title, nz(in.Link), in.Amount, requester, defID, defStep).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "workflow_one_open") {
			return "", "", uerr{Msg: "اكو طلب مفتوح على نفس الشي — انتظر قراره أو اسحبه"}
		}
		return "", "", err
	}
	if err := step(ctx, tx, id, 1, nil, "opened", by.ID, "", false); err != nil {
		return "", "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActMine, TargetType: "workflow_request", TargetID: id,
		Changes: map[string]any{"opened": in.Flow, "path": in.Path, "for": requester, "subject": in.SubjectType + ":" + in.SubjectID, "unit": in.UnitID, "amount": in.Amount}})); err != nil {
		return "", "", err
	}
	r := row{ID: id, Flow: in.Flow, Unit: in.UnitID, Title: in.Title, RequestedBy: requester, OpenedBy: by.ID, Status: "pending", StepNo: 1,
		SubjectType: in.SubjectType, SubjectID: in.SubjectID}
	if in.Amount != nil {
		r.Amount = sql.NullInt64{Int64: *in.Amount, Valid: true}
	}
	if by.IsOwner {
		return id, string(Approved), s.close(ctx, tx, by, r, f, Approved, "المالك ما يحتاج موافقة", false)
	}
	if path != nil {
		r.Def, r.DefStep = sql.NullString{String: path.ID, Valid: true}, 1
		return id, "pending", s.openStep(ctx, tx, r, path.Steps, 1, by.ID)
	}
	cand, err := s.first(ctx, tx, requester, in.UnitID)
	if err != nil {
		return "", "", err
	}
	return id, "pending", s.settle(ctx, tx, r, cand, by.ID, true)
}

// close يسكّر الطلب ويبلّغ التطبيق (بنفس المعاملة) وصاحب الطلب.
func (s *Service) close(ctx context.Context, tx *sql.Tx, by core.Actor, r row, f Flow, o Outcome, note string, overLimit bool) error {
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_requests SET status = $2, decided_at = now(), decided_by = $3 WHERE id = $1`, r.ID, string(o), nz(by.ID)); err != nil {
		return err
	}
	var p *pos
	if r.StepPos.Valid {
		p = &pos{ID: r.StepPos.String}
	}
	if err := step(ctx, tx, r.ID, r.StepNo, p, string(o), by.ID, note, overLimit); err != nil {
		return err
	}
	if f.OnClose != nil {
		if err := f.OnClose(ctx, tx, publicOf(r), o); err != nil {
			return err
		}
	}
	if by.ID == r.RequestedBy {
		return nil
	}
	word := map[Outcome]string{Approved: "انقبل", Rejected: "انرفض", Withdrawn: "انسحب"}[o]
	return notifications.Notify(ctx, tx, notifications.New{AccountID: r.RequestedBy, Category: "approval", Title: "طلبك " + word + ": " + r.Title,
		Body: note, Link: "/me/approvals", CreatedBy: by.ID, EventKey: "wf:" + r.ID + ":closed"})
}

func publicOf(r row) Request {
	out := Request{ID: r.ID, Flow: r.Flow, UnitID: r.Unit, Title: r.Title, RequestedBy: r.RequestedBy, Status: r.Status, StepNo: r.StepNo,
		SubjectType: r.SubjectType, SubjectID: r.SubjectID}
	if r.Amount.Valid {
		v := r.Amount.Int64
		out.Amount = &v
	}
	return out
}

func lock(ctx context.Context, tx *sql.Tx, id string) (row, string, string, error) {
	var r row
	var st, sid string
	var ds sql.NullInt64
	var opened sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, flow, unit_id, title, link, amount, requested_by, status, step_no, step_position, subject_type, subject_id, definition_id, def_step,
		(SELECT s.actor_id::text FROM workflow_steps s WHERE s.request_id = workflow_requests.id AND s.event = 'opened' LIMIT 1)
		FROM workflow_requests WHERE id::text = $1 FOR UPDATE`, id).
		Scan(&r.ID, &r.Flow, &r.Unit, &r.Title, &r.Link, &r.Amount, &r.RequestedBy, &r.Status, &r.StepNo, &r.StepPos, &st, &sid, &r.Def, &ds, &opened)
	r.OpenedBy = opened.String
	r.DefStep = int(ds.Int64)
	r.SubjectType, r.SubjectID = st, sid
	if errors.Is(err, sql.ErrNoRows) {
		return r, "", "", errNotYours
	}
	return r, st, sid, err
}

// ═══ القرار ═══

type Decision string

const (
	Approve Decision = "approve"
	Reject  Decision = "reject"
	Raise   Decision = "raise"
	Return  Decision = "return" // بالمسار المرسوم: يرجّعه للخطوة اللي قبلها (بسبب)
)

// Decide اللي ماسك كرسي الخطوة اليوم (أو المالك) يوافق/يرفض/يرفع. صاحب الطلب ما يقرر على طلبه.
func (s *Service) Decide(ctx context.Context, by core.Actor, id string, d Decision, note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 1000 {
		return "", uerr{Msg: "الملاحظة أطول من 1000 حرف"}
	}
	if d == Reject && utf8.RuneCountInString(note) < 3 {
		return "", uerr{Msg: "اكتب سبب الرفض"}
	}
	if d == Return && utf8.RuneCountInString(note) < 3 {
		return "", uerr{Msg: "اكتب سبب الإرجاع"}
	}
	if d != Approve && d != Reject && d != Raise && d != Return {
		return "", uerr{Msg: "القرار: approve أو reject أو raise أو return"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	r, st, sid, err := lock(ctx, tx, id)
	if err != nil {
		return "", err
	}
	if r.Status != "pending" || r.RequestedBy == by.ID || r.OpenedBy == by.ID {
		return "", errNotYours
	}
	var cur *pos
	if r.StepPos.Valid {
		cur, err = onePosAny(ctx, tx, r.StepPos.String)
		if err != nil {
			return "", err
		}
	}
	if !by.IsOwner {
		if cur == nil {
			return "", errNotYours
		}
		hs, err := s.holders(ctx, tx, cur.ID)
		if err != nil {
			return "", err
		}
		if !contains(hs, by.ID) {
			return "", errNotYours
		}
	}
	f, ok := flowOf(r.Flow)
	if !ok {
		return "", errors.New("workflow: مسار الطلب مو مسجل: " + r.Flow)
	}
	ch := map[string]any{"decision": d, "note": note, "subject": st + ":" + sid}
	var steps []PathStep
	if r.Def.Valid {
		if steps, err = pathSteps(ctx, tx, r.Def.String); err != nil {
			return "", err
		}
	}
	inSteps := r.Def.Valid && r.DefStep <= len(steps) // بخطوات المسار (مو بالصعود بعدها)
	if inSteps {
		ch["pathStep"] = r.DefStep
	}
	pending := false
	switch {
	case d == Return:
		if !inSteps || r.DefStep < 2 {
			return "", uerr{Msg: "الإرجاع بس بالمسار المرسوم ومن الخطوة الثانية وطالع"}
		}
		if err := step(ctx, tx, r.ID, r.StepNo, cur, "returned", by.ID, note, false); err != nil {
			return "", err
		}
		r.DefStep--
		if err := s.openStep(ctx, tx, r, steps, r.DefStep, by.ID); err != nil {
			return "", err
		}
		pending = true
	case d == Approve && inSteps && r.DefStep < len(steps):
		// موافقة خطوة بالنص: الطلب يكمل للخطوة الجاية
		if err := step(ctx, tx, r.ID, r.StepNo, cur, "approved", by.ID, note, false); err != nil {
			return "", err
		}
		r.DefStep++
		if err := s.openStep(ctx, tx, r, steps, r.DefStep, by.ID); err != nil {
			return "", err
		}
		pending = true
	case d == Approve && inSteps && cur != nil && !by.IsOwner && s.enforcedOver(ctx, tx, r, cur):
		// آخر خطوة بالمسار والمبلغ فوگ حدها الإجباري: يصعد تلقائياً بالسلسلة
		if err := step(ctx, tx, r.ID, r.StepNo, cur, "approved", by.ID, note, true); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE workflow_requests SET def_step = $2 WHERE id = $1`, r.ID, len(steps)+1); err != nil {
			return "", err
		}
		up, err := next(ctx, tx, cur)
		if err != nil {
			return "", err
		}
		if err := s.settle(ctx, tx, r, up, by.ID, true); err != nil {
			return "", err
		}
		ch["escalated"] = "فوگ حد آخر خطوة"
		pending = true
	}
	switch {
	case pending:
	case d == Raise:
		if cur == nil {
			return "", uerr{Msg: "الطلب عند المالك — ماكو أعلى"}
		}
		if err := step(ctx, tx, r.ID, r.StepNo, cur, "raised", by.ID, note, false); err != nil {
			return "", err
		}
		up, err := next(ctx, tx, cur)
		if err != nil {
			return "", err
		}
		// بخطوة مسار: اللي فوگه ياخذ نفس الخطوة (والطلب يكمل بالمسار بعد موافقته)
		if err := s.settle(ctx, tx, r, up, by.ID, !inSteps); err != nil {
			return "", err
		}
		pending = true
	default:
		overLimit := false
		// عند المالك ما اكو حد. والمالك إذا قرر بدل كرسي، ينسجل «فوگ الحد» بس ما ينمنع.
		if cur != nil {
			lim, enf, has, err := limitFor(ctx, tx, r.Flow, cur.Rank)
			if err != nil {
				return "", err
			}
			if d == Approve && over(r.Amount, lim, has) {
				if enf && !by.IsOwner {
					return "", uerr{Msg: "المبلغ فوگ حد كرسيك (" + strconv.FormatInt(lim, 10) + ") — ارفعه للأعلى"}
				}
				overLimit = true
				ch["overLimit"] = lim
			}
		}
		o := Approved
		if d == Reject {
			o = Rejected
		}
		r.Status = string(o)
		if err := s.close(ctx, tx, by, r, f, o, note, overLimit); err != nil {
			return "", err
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActDecide, TargetType: "workflow_request", TargetID: r.ID, Changes: ch, Reason: note})); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if pending {
		return "pending", nil
	}
	return r.Status, nil
}

// enforcedOver المبلغ فوگ الحد الإجباري لكرسي cur؟
func (s *Service) enforcedOver(ctx context.Context, x q, r row, cur *pos) bool {
	lim, enf, has, err := limitFor(ctx, x, r.Flow, cur.Rank)
	return err == nil && enf && over(r.Amount, lim, has)
}

// onePosAny الكرسي حتى لو بنسخة قديمة (للحد والرتبة)، ويفضّل اللي ورثه بالنسخة الفعالة.
func onePosAny(ctx context.Context, x q, id string) (*pos, error) {
	if p, err := onePos(ctx, x, `p.predecessor_id = $1`, id); err != nil || p != nil {
		return p, err
	}
	var p pos
	err := x.QueryRowContext(ctx, `SELECT id, unit_id, name_ar, authority_rank, reports_to FROM org_positions WHERE id = $1`, id).
		Scan(&p.ID, &p.Unit, &p.Name, &p.Rank, &p.Reports)
	return &p, err
}

func contains(ids []string, x string) bool {
	for _, id := range ids {
		if id == x {
			return true
		}
	}
	return false
}

// Withdraw صاحب الطلب يسحبه وهو بعده مفتوح.
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 1000 {
		return uerr{Msg: "الملاحظة أطول من 1000 حرف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, st, sid, err := lock(ctx, tx, id)
	if err != nil {
		return err
	}
	if r.RequestedBy != by.ID || r.Status != "pending" {
		return httpx.NotFound{Msg: "الطلب مو موجود أو مسكّر"}
	}
	f, ok := flowOf(r.Flow)
	if !ok {
		return errors.New("workflow: مسار الطلب مو مسجل: " + r.Flow)
	}
	if !mayWithdraw(f, r.RequestedBy, r.OpenedBy) {
		return httpx.NotFound{Msg: "هالطلب فتحه غيرك عليك — ما تسحبه، القرار للي فوگ"}
	}
	r.Status = string(Withdrawn)
	if err := s.close(ctx, tx, by, r, f, Withdrawn, note, false); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActMine, TargetType: "workflow_request", TargetID: r.ID,
		Changes: map[string]any{"withdrawn": st + ":" + sid}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// mayWithdraw صاحب الطلب يسحبه — إلا طلب «عليه» (Against) فتحه غيره.
func mayWithdraw(f Flow, requestedBy, openedBy string) bool {
	return !f.Against || openedBy == "" || openedBy == requestedBy
}

// WithdrawFor (للتطبيقات، داخل معاملتها) يسحب طلب مفتوح لأن موضوعه انتهى — مثلاً الحجز انلغى فطلب تأجيله ما إله معنى.
// by.ID فارغ = النظام. الطلب المسكّر أو المو موجود ما يسوي شي.
func (s *Service) WithdrawFor(ctx context.Context, tx *sql.Tx, by core.Actor, id, note string) error {
	r, _, _, err := lock(ctx, tx, id)
	if errors.Is(err, errNotYours) {
		return nil
	}
	if err != nil || r.Status != "pending" {
		return err
	}
	f, ok := flowOf(r.Flow)
	if !ok {
		return errors.New("workflow: مسار الطلب مو مسجل: " + r.Flow)
	}
	r.Status = string(Withdrawn)
	return s.close(ctx, tx, by, r, f, Withdrawn, note, false)
}

// ═══ القراءة ═══

type Step struct {
	StepNo    int       `json:"stepNo"`
	Position  *string   `json:"position"` // null = المالك أو بداية الطلب
	Event     string    `json:"event"`
	Actor     *string   `json:"actor"` // null = النظام
	Note      *string   `json:"note"`
	OverLimit bool      `json:"overLimit"`
	At        time.Time `json:"at"`
}

type Request struct {
	ID          string     `json:"id"`
	Flow        string     `json:"flow"`
	FlowLabel   string     `json:"flowLabel"`
	AmountLabel string     `json:"amountLabel,omitempty"`
	SubjectType string     `json:"subjectType"`
	SubjectID   string     `json:"subjectId"`
	UnitID      string     `json:"unitId"`
	UnitName    string     `json:"unitName"`
	Title       string     `json:"title"`
	Link        *string    `json:"link"`
	Amount      *int64     `json:"amount"`
	PathName    *string    `json:"pathName,omitempty"`  // المسار المرسوم (null = السلسلة)
	PathStep    *int       `json:"pathStep,omitempty"`  // الخطوة الحالية بالمسار
	PathSteps   *int       `json:"pathSteps,omitempty"` // عدد خطوات المسار
	RequestedBy string     `json:"requestedBy"`
	Requester   string     `json:"requester"`
	Status      string     `json:"status"`
	StepNo      int        `json:"stepNo"`
	WaitingOn   string     `json:"waitingOn"` // اسم الكرسي، أو «المالك»
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedAt   *time.Time `json:"decidedAt"`
	Limit       *int64     `json:"limit,omitempty"` // حد كرسيك (بقائمة «بانتظار قراري»)
	OverLimit   bool       `json:"overLimit,omitempty"`
	Steps       []Step     `json:"steps"`
	CanWithdraw bool       `json:"canWithdraw"` // «طلباتي» بس: زر السحب (بالانتظار وصاحبه يگدر يسحبه)
	openedBy    string
}

const listCols = `SELECT r.id, r.flow, r.subject_type, r.subject_id, r.unit_id, u.name_ar, r.title, r.link, r.amount,
	r.requested_by, a.display_name, r.status, r.step_no, r.step_position, COALESCE(p.name_ar, 'المالك'), r.created_at, r.decided_at,
	d.name_ar, r.def_step, jsonb_array_length(d.steps),
	COALESCE((SELECT os.actor_id::text FROM workflow_steps os WHERE os.request_id = r.id AND os.event = 'opened' LIMIT 1), '')
	FROM workflow_requests r JOIN org_units u ON u.id = r.unit_id JOIN accounts a ON a.id = r.requested_by
	LEFT JOIN org_positions p ON p.id = r.step_position LEFT JOIN workflow_definitions d ON d.id = r.definition_id`

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Request, map[string]*string, error) {
	rows, err := s.DB.QueryContext(ctx, listCols+" WHERE "+where+" ORDER BY r.created_at DESC LIMIT 200", args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []Request{}
	stepPos := map[string]*string{}
	for rows.Next() {
		var x Request
		var sp *string
		if err := rows.Scan(&x.ID, &x.Flow, &x.SubjectType, &x.SubjectID, &x.UnitID, &x.UnitName, &x.Title, &x.Link, &x.Amount,
			&x.RequestedBy, &x.Requester, &x.Status, &x.StepNo, &sp, &x.WaitingOn, &x.CreatedAt, &x.DecidedAt,
			&x.PathName, &x.PathStep, &x.PathSteps, &x.openedBy); err != nil {
			return nil, nil, err
		}
		if x.Status != "pending" {
			x.WaitingOn = ""
		}
		if f, ok := flowOf(x.Flow); ok {
			x.FlowLabel, x.AmountLabel = f.LabelAr, f.AmountLabel
		} else {
			x.FlowLabel = x.Flow
		}
		x.Steps = []Step{}
		stepPos[x.ID] = sp
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return out, stepPos, s.fillSteps(ctx, out)
}

func (s *Service) fillSteps(ctx context.Context, list []Request) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	at := map[string]int{}
	for i, r := range list {
		ids[i], at[r.ID] = r.ID, i
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT s.request_id, s.step_no, p.name_ar, s.event, a.display_name, s.note, s.over_limit, s.at
		FROM workflow_steps s LEFT JOIN org_positions p ON p.id = s.position_id LEFT JOIN accounts a ON a.id = s.actor_id
		WHERE s.request_id = ANY($1::uuid[]) ORDER BY s.id`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rid string
		var st Step
		if err := rows.Scan(&rid, &st.StepNo, &st.Position, &st.Event, &st.Actor, &st.Note, &st.OverLimit, &st.At); err != nil {
			return err
		}
		i := at[rid]
		list[i].Steps = append(list[i].Steps, st)
	}
	return rows.Err()
}

// Mine الطلبات اللي فتحها الشخص.
func (s *Service) Mine(ctx context.Context, accountID string) ([]Request, error) {
	out, _, err := s.list(ctx, `r.requested_by = $1`, accountID)
	for i, x := range out {
		f, ok := flowOf(x.Flow)
		out[i].CanWithdraw = ok && x.Status == "pending" && mayWithdraw(f, x.RequestedBy, x.openedBy)
	}
	return out, err
}

// Tasks الطلبات اللي بانتظار قرار الشخص: كراسيه اليوم (أصلي أو وكيل)، والمالك = اللي وصلت للمالك.
// وكل طلب وياه حد كرسيه وهل المبلغ فوگه.
func (s *Service) Tasks(ctx context.Context, by core.Actor) ([]Request, error) {
	where := `r.status = 'pending' AND r.requested_by <> $1 AND NOT EXISTS (SELECT 1 FROM workflow_steps os WHERE os.request_id = r.id AND os.event = 'opened' AND os.actor_id = $1) AND (r.step_position IN (
		SELECT position_id FROM org_effective_assignments($2) WHERE account_id = $1
		UNION SELECT p.predecessor_id FROM org_effective_assignments($2) e JOIN org_positions p ON p.id = e.position_id WHERE e.account_id = $1 AND p.predecessor_id IS NOT NULL)`
	if by.IsOwner {
		where += ` OR r.step_position IS NULL`
	}
	out, sps, err := s.list(ctx, where+")", by.ID, s.today())
	if err != nil {
		return nil, err
	}
	for i := range out {
		sp := sps[out[i].ID]
		if sp == nil {
			continue
		}
		p, err := onePosAny(ctx, s.DB, *sp)
		if err != nil {
			return nil, err
		}
		lim, _, has, err := limitFor(ctx, s.DB, out[i].Flow, p.Rank)
		if err != nil {
			return nil, err
		}
		if has {
			out[i].Limit = &lim
			out[i].OverLimit = out[i].Amount != nil && *out[i].Amount > lim
		}
	}
	return out, nil
}

// Monitor (للمتابعة) طلبات الوحدات اللي يغطيها النطاق. status فاضي = الكل.
func (s *Service) Monitor(ctx context.Context, sc core.Scope, actorID, status string) ([]Request, error) {
	if sc.Empty() {
		return []Request{}, nil
	}
	where, args := `true`, []any{}
	if !sc.All {
		where, args = `(r.unit_id = ANY($1::uuid[]) OR ($2 AND r.requested_by = $3))`, []any{pq.Array(sc.UnitIDs()), sc.Self, actorID}
	}
	if status != "" {
		switch status {
		case "pending", "approved", "rejected", "withdrawn":
		default:
			return nil, uerr{Msg: "الحالة مو معروفة"}
		}
		args = append(args, status)
		where += ` AND r.status = $` + strconv.Itoa(len(args))
	}
	out, _, err := s.list(ctx, where, args...)
	return out, err
}

// ═══ حدود القرار ═══

type Limit struct {
	ID        string    `json:"id"`
	Flow      string    `json:"flow"`
	MinRank   int       `json:"minRank"`
	MaxAmount int64     `json:"maxAmount"`
	Enforced  bool      `json:"enforced"`
	Active    bool      `json:"active"`
	Reason    *string   `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) Limits(ctx context.Context) ([]Limit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, flow, min_rank, max_amount, enforced, active, reason, created_at FROM workflow_limits
		ORDER BY active DESC, flow, min_rank`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Limit{}
	for rows.Next() {
		var l Limit
		if err := rows.Scan(&l.ID, &l.Flow, &l.MinRank, &l.MaxAmount, &l.Enforced, &l.Active, &l.Reason, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type NewLimit struct {
	Flow      string `json:"flow"`
	MinRank   int    `json:"minRank"`
	MaxAmount int64  `json:"maxAmount"`
	Enforced  bool   `json:"enforced"`
}

func (s *Service) AddLimit(ctx context.Context, by core.Actor, in NewLimit) (string, error) {
	f, ok := flowOf(in.Flow)
	if !ok {
		return "", uerr{Msg: "المسار مو موجود"}
	}
	if f.AmountLabel == "" {
		return "", uerr{Msg: "هذا المسار بلا مبلغ — ما إله حدود"}
	}
	if in.MinRank < 1 || in.MinRank > 100 {
		return "", uerr{Msg: "الرتبة من 1 لـ100"}
	}
	if in.MaxAmount < 0 {
		return "", uerr{Msg: "الحد ما يكون بالسالب"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO workflow_limits (flow, min_rank, max_amount, enforced, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		in.Flow, in.MinRank, in.MaxAmount, in.Enforced, by.ID).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "workflow_limits_one") {
			return "", uerr{Msg: "اكو حد فعال لنفس المسار والرتبة — أوقفه أول"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActLimits, TargetType: "workflow_limit", TargetID: id, Changes: in})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Service) StopLimit(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE workflow_limits SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id::text = $1 AND active`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "الحد مو موجود أو موقوف"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActLimits, TargetType: "workflow_limit", TargetID: id,
		Changes: map[string]any{"active": []bool{true, false}}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}
