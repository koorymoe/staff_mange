package service

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// ═══ ✅ محرّك الموافقات العام — المرحلة ٧ب (12-12، قرار دازاي «اي ابني») ═══
//
// على طريقة `apps/workflow` بـv2: أي شي يحتاج موافقة ما يبني موافقته لحاله. تطبيقه يسجّل «مسار»
// (RegisterApprovalFlow) ويفتح طلب داخل معاملته (Open)، والمحرّك يمشّيه بسلسلة الهيكل:
//
//	عضو/نائب بوحدة ← رئيس الوحدة ← مدير الإدارة ← مدير الإدارة الأعلى … ← المالك
//
//   - الكرسي = (إدارة، وحدة) ومديره (DIRECTOR بـOrgAssignment، والوكيل الساري يحسب). فارغ = المالك.
//   - الكرسي ينعبر تلقائياً (وينسجل ليش) إذا شاغر، أو صاحب الطلب هو ماسكه — ماحد يوافق على طلبه.
//   - الي يقرر: يوافق · يرفض (بسبب) · يرفع للأعلى. صاحب الطلب يسحبه وهو مفتوح. المالك يقرر بأي خطوة.
//   - طلب المالك ينقبل فوراً، وطلب مفتوح واحد لنفس السجل بنفس المسار.
//   - النتيجة ترجع للتطبيق (OnClose) بنفس المعاملة — خطأ منه = القرار كله يرجع.
//
// قرار دازاي 12-12 «المحرّك بس بلا ربط هسه»: ولا موافقة موجودة انتقلت للمحرّك بعد.
// بعدين (مثل v2): المسارات المرسومة، وحدود القرار (DOA)، والنائب وقت إجازة المدير.

// ApprovalFlow مسار موافقة يسجّله تطبيقه (مثل «خصم على عرض سعر»).
type ApprovalFlow struct {
	Code        string // app.verb — مثل quotations.discount
	LabelAr     string
	AmountLabel string // «دينار»، «يوم»… فارغ = بلا مبلغ
	// OnClose ينادى داخل نفس المعاملة لما الطلب يتسكّر (approved | rejected | withdrawn).
	OnClose func(tx *sqlx.Tx, r ApprovalRequest, outcome string) error
}

var (
	approvalFlowsMu sync.RWMutex
	approvalFlows   = map[string]ApprovalFlow{}
	approvalFlowRe  = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

// RegisterApprovalFlow ينادى من init() بالتطبيق صاحب المسار. غلط = panic وقت التشغيل.
func RegisterApprovalFlow(f ApprovalFlow) {
	if !approvalFlowRe.MatchString(f.Code) || f.LabelAr == "" {
		panic("approvals: مسار ناقص أو بصيغة غلط: " + f.Code)
	}
	approvalFlowsMu.Lock()
	defer approvalFlowsMu.Unlock()
	if _, dup := approvalFlows[f.Code]; dup {
		panic("approvals: مسار مسجل مرتين: " + f.Code)
	}
	approvalFlows[f.Code] = f
}

func approvalFlowOf(code string) (ApprovalFlow, bool) {
	approvalFlowsMu.RLock()
	defer approvalFlowsMu.RUnlock()
	f, ok := approvalFlows[code]
	return f, ok
}

// ApprovalFlowList المسارات المسجّلة (للعرض).
func ApprovalFlowList() []ApprovalFlow {
	approvalFlowsMu.RLock()
	defer approvalFlowsMu.RUnlock()
	out := make([]ApprovalFlow, 0, len(approvalFlows))
	for _, f := range approvalFlows {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

var (
	ErrApprovalNotFound = errors.New("طلب الموافقة غير موجود")
	ErrApprovalClosed   = errors.New("طلب الموافقة مُغلق")
	ErrApprovalNotYours = errors.New("هذا الطلب ليس بانتظار قرارك")
)

type ApprovalStepRow struct {
	StepNo   int       `db:"stepNo" json:"stepNo"`
	Event    string    `db:"event" json:"event"`
	Chair    string    `db:"chair" json:"chair"`
	Actor    *string   `db:"actor" json:"actor"`
	Note     *string   `db:"note" json:"note"`
	At       time.Time `db:"at" json:"at"`
	Division *string   `db:"divisionId" json:"-"`
	Unit     *string   `db:"unitId" json:"-"`
}

type ApprovalRequest struct {
	ID          string            `db:"id" json:"id"`
	Flow        string            `db:"flow" json:"flow"`
	FlowLabel   string            `db:"-" json:"flowLabel"`
	AmountLabel string            `db:"-" json:"amountLabel,omitempty"`
	SubjectType string            `db:"subjectType" json:"subjectType"`
	SubjectID   string            `db:"subjectId" json:"subjectId"`
	Title       string            `db:"title" json:"title"`
	Link        *string           `db:"link" json:"link"`
	Amount      *int64            `db:"amount" json:"amount"`
	RequestedBy string            `db:"requestedById" json:"requestedById"`
	Requester   string            `db:"requester" json:"requester"`
	Status      string            `db:"status" json:"status"`
	StepNo      int               `db:"stepNo" json:"stepNo"`
	StepDiv     *string           `db:"stepDivisionId" json:"-"`
	StepUnit    *string           `db:"stepUnitId" json:"-"`
	Chair       string            `db:"chair" json:"chair"`
	CreatedAt   time.Time         `db:"createdAt" json:"createdAt"`
	DecidedAt   *time.Time        `db:"decidedAt" json:"decidedAt"`
	Steps       []ApprovalStepRow `db:"-" json:"steps"`
}

// ApprovalStart طلب جديد من تطبيق.
type ApprovalStart struct {
	Flow        string
	SubjectType string
	SubjectID   string
	Title       string
	Link        string
	Amount      *int64
}

type ApprovalService struct {
	db    *sqlx.DB
	notif *repository.NotificationRepository
}

func NewApprovalService(db *sqlx.DB, notif *repository.NotificationRepository) *ApprovalService {
	return &ApprovalService{db: db, notif: notif}
}

// ═══ السلسلة ═══

type approvalChair struct{ Div, Unit string } // الاثنين فارغين = المالك

func (c approvalChair) owner() bool { return c.Div == "" && c.Unit == "" }

type sqlxQ interface {
	Get(dest interface{}, query string, args ...interface{}) error
	Select(dest interface{}, query string, args ...interface{}) error
}

// firstChair أول كرسي فوق صاحب الطلب: عضو/نائب الوحدة ← رئيس وحدته؛ رئيس الوحدة أو عضو الإدارة
// ← مدير إدارته؛ مدير الإدارة ← مدير الإدارة الأعلى. بلا منصب بالهيكل = المالك.
func firstChair(x sqlxQ, requester string) (approvalChair, error) {
	var seat struct {
		Div  string `db:"divisionId"`
		Unit string `db:"unitId"`
		Pos  string `db:"position"`
	}
	err := x.Get(&seat, `SELECT a."divisionId", COALESCE(a."unitId", '') AS "unitId", a.position
		FROM "OrgAssignment" a
		WHERE a."employeeId" = $1 AND a."endedAt" IS NULL
		  AND (NOT a.acting OR a."actingUntil" IS NULL OR a."actingUntil" > now())
		ORDER BY a.acting, (a."unitId" IS NOT NULL) DESC, a."startedAt" DESC NULLS LAST
		LIMIT 1`, requester)
	if errors.Is(err, sql.ErrNoRows) {
		return approvalChair{}, nil
	}
	if err != nil {
		return approvalChair{}, err
	}
	switch {
	case seat.Unit != "" && seat.Pos != "DIRECTOR":
		return approvalChair{seat.Div, seat.Unit}, nil
	case seat.Unit != "" || seat.Pos != "DIRECTOR":
		return approvalChair{seat.Div, ""}, nil
	default:
		return nextChair(x, approvalChair{seat.Div, ""})
	}
}

// nextChair الكرسي الأعلى: الوحدة ← إدارتها؛ الإدارة ← الإدارة الأم؛ الإدارة العليا ← المالك.
func nextChair(x sqlxQ, c approvalChair) (approvalChair, error) {
	if c.owner() {
		return c, nil
	}
	if c.Unit != "" {
		return approvalChair{c.Div, ""}, nil
	}
	var parent sql.NullString
	if err := x.Get(&parent, `SELECT "parentId" FROM "OrgDivision" WHERE id = $1`, c.Div); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return c, err
	}
	if parent.Valid && parent.String != "" && parent.String != c.Div {
		return approvalChair{parent.String, ""}, nil
	}
	return approvalChair{}, nil
}

// chairHolders ماسكو الكرسي اليوم: مديره (والوكيل الساري)، الفعّالين بس.
func chairHolders(x sqlxQ, c approvalChair) ([]string, error) {
	ids := []string{}
	if c.owner() {
		err := x.Select(&ids, `SELECT id FROM "Employee" WHERE role::text = 'OWNER' AND status::text = 'ACTIVE' ORDER BY id`)
		return ids, err
	}
	err := x.Select(&ids, `SELECT DISTINCT a."employeeId" FROM "OrgAssignment" a
		JOIN "Employee" e ON e.id = a."employeeId" AND e.status::text = 'ACTIVE'
		WHERE a."endedAt" IS NULL AND a.position = 'DIRECTOR' AND a."divisionId" = $1
		  AND a."unitId" IS NOT DISTINCT FROM NULLIF($2, '')
		  AND (NOT a.acting OR a."actingUntil" IS NULL OR a."actingUntil" > now())
		ORDER BY 1`, c.Div, c.Unit)
	return ids, err
}

func withoutID(ids []string, x string) []string {
	out := ids[:0:0]
	for _, id := range ids {
		if id != x {
			out = append(out, id)
		}
	}
	return out
}

func chairArgs(c approvalChair) (any, any) {
	var d, u any
	if c.Div != "" {
		d = c.Div
	}
	if c.Unit != "" {
		u = c.Unit
	}
	return d, u
}

func addApprovalStep(tx *sqlx.Tx, req string, no int, c approvalChair, event, actor, note string) error {
	d, u := chairArgs(c)
	_, err := tx.Exec(`INSERT INTO "ApprovalStep" ("requestId", "stepNo", "divisionId", "unitId", event, "actorId", note)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''))`, req, no, d, u, event, actor, note)
	return err
}

// settle يوصّل الطلب لأول كرسي بيه أحد غير صاحب الطلب، ويسجّل كل كرسي انعبر وليش، ويبلّغ ماسكيه.
func (s *ApprovalService) settle(tx *sqlx.Tx, id string, no int, requester string, c approvalChair, title string) (int, error) {
	for i := 0; i < 20; i++ {
		holders, err := chairHolders(tx, c)
		if err != nil {
			return no, err
		}
		others := withoutID(holders, requester)
		if len(others) > 0 || c.owner() {
			d, u := chairArgs(c)
			if _, err := tx.Exec(`UPDATE "ApprovalRequest" SET "stepNo" = $2, "stepDivisionId" = $3, "stepUnitId" = $4 WHERE id = $1`, id, no, d, u); err != nil {
				return no, err
			}
			if err := addApprovalStep(tx, id, no, c, "assigned", "", ""); err != nil {
				return no, err
			}
			msg := "✅ طلب بانتظار قرارك: " + title
			if c.owner() {
				if s.notif != nil {
					_ = s.notif.CreateForRole("OWNER", "APPROVAL", msg)
				}
			} else if s.notif != nil {
				for _, h := range others {
					_ = s.notif.Create(h, "APPROVAL", msg)
				}
			}
			return no, nil
		}
		reason := "الكرسي شاغر"
		if len(holders) > 0 {
			reason = "صاحب الطلب هو ماسك الكرسي"
		}
		if err := addApprovalStep(tx, id, no, c, "skipped", "", reason); err != nil {
			return no, err
		}
		if c, err = nextChair(tx, c); err != nil {
			return no, err
		}
		no++
	}
	return no, errors.New("سلسلة الهيكل أطول من المتوقع")
}

// ═══ فتح طلب (للتطبيقات، داخل معاملتها) ═══

// Open يفتح طلب ويوصله لأول كرسي يقرر. طلب المالك ينقبل فوراً (والـOnClose بنفس المعاملة).
func (s *ApprovalService) Open(tx *sqlx.Tx, requester string, in ApprovalStart) (id, status string, err error) {
	f, ok := approvalFlowOf(in.Flow)
	if !ok {
		return "", "", fmt.Errorf("approvals: مسار غير مسجّل %q", in.Flow)
	}
	in.Title = strings.TrimSpace(in.Title)
	if n := len([]rune(in.Title)); n < 2 || n > 160 {
		return "", "", errors.New("عنوان الطلب من حرفين إلى ١٦٠ حرفاً")
	}
	if in.Amount != nil && *in.Amount < 0 {
		return "", "", errors.New("المبلغ لا يكون سالباً")
	}
	err = tx.Get(&id, `INSERT INTO "ApprovalRequest" (flow, "subjectType", "subjectId", title, link, amount, "requestedById")
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7) RETURNING id`,
		in.Flow, in.SubjectType, in.SubjectID, in.Title, in.Link, in.Amount, requester)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return "", "", errors.New("يوجد طلب موافقة مفتوح لهذا السجل")
		}
		return "", "", err
	}
	if err := addApprovalStep(tx, id, 1, approvalChair{}, "opened", requester, ""); err != nil {
		return "", "", err
	}
	var role string
	_ = tx.Get(&role, `SELECT role::text FROM "Employee" WHERE id = $1`, requester)
	if role == "OWNER" {
		r := ApprovalRequest{ID: id, Flow: in.Flow, SubjectType: in.SubjectType, SubjectID: in.SubjectID, Title: in.Title, Amount: in.Amount, RequestedBy: requester}
		return id, "approved", s.close(tx, f, r, 1, approvalChair{}, "approved", requester, "طلب المالك — مقبول مباشرة")
	}
	c, err := firstChair(tx, requester)
	if err != nil {
		return "", "", err
	}
	if _, err := s.settle(tx, id, 1, requester, c, in.Title); err != nil {
		return "", "", err
	}
	return id, "pending", nil
}

func (s *ApprovalService) close(tx *sqlx.Tx, f ApprovalFlow, r ApprovalRequest, no int, c approvalChair, outcome, actor, note string) error {
	if _, err := tx.Exec(`UPDATE "ApprovalRequest" SET status = $2, "decidedAt" = now(), "decidedById" = NULLIF($3, '') WHERE id = $1`, r.ID, outcome, actor); err != nil {
		return err
	}
	if err := addApprovalStep(tx, r.ID, no, c, outcome, actor, note); err != nil {
		return err
	}
	if f.OnClose != nil {
		r.Status = outcome
		if err := f.OnClose(tx, r, outcome); err != nil {
			return err
		}
	}
	if s.notif != nil && outcome != "withdrawn" && actor != r.RequestedBy {
		word := map[string]string{"approved": "✅ قُبل", "rejected": "❌ رُفض"}[outcome]
		msg := fmt.Sprintf("%s طلبك: %s", word, r.Title)
		if note != "" && outcome == "rejected" {
			msg += " — " + note
		}
		_ = s.notif.Create(r.RequestedBy, "APPROVAL", msg)
	}
	return nil
}

func lockApproval(tx *sqlx.Tx, id string) (ApprovalRequest, approvalChair, error) {
	var r ApprovalRequest
	err := tx.Get(&r, `SELECT id, flow, "subjectType", "subjectId", title, link, amount, "requestedById", status, "stepNo",
			"stepDivisionId", "stepUnitId", "createdAt", "decidedAt", '' AS requester, '' AS chair
		FROM "ApprovalRequest" WHERE id = $1 FOR UPDATE`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return r, approvalChair{}, ErrApprovalNotFound
	}
	if err != nil {
		return r, approvalChair{}, err
	}
	c := approvalChair{}
	if r.StepDiv != nil {
		c.Div = *r.StepDiv
	}
	if r.StepUnit != nil {
		c.Unit = *r.StepUnit
	}
	return r, c, nil
}

// Decide ماسك كرسي الخطوة اليوم (أو المالك) يوافق أو يرفض (بسبب) أو يرفع للأعلى.
func (s *ApprovalService) Decide(actor string, isOwner bool, id, decision, note string) error {
	note = strings.TrimSpace(note)
	if decision != "approve" && decision != "reject" && decision != "raise" {
		return errors.New("القرار: موافقة أو رفض أو رفع")
	}
	if decision == "reject" && len([]rune(note)) < 3 {
		return errors.New("اكتب سبب الرفض حتى يصل لصاحب الطلب")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, c, err := lockApproval(tx, id)
	if err != nil {
		return err
	}
	if r.Status != "pending" {
		return ErrApprovalClosed
	}
	if r.RequestedBy == actor {
		return errors.New("لا يُقرَّر على طلبك أنت")
	}
	if !isOwner {
		holders, err := chairHolders(tx, c)
		if err != nil {
			return err
		}
		if c.owner() || !containsID(holders, actor) {
			return ErrApprovalNotYours
		}
	}
	f, ok := approvalFlowOf(r.Flow)
	if !ok {
		return fmt.Errorf("approvals: مسار غير مسجّل %q", r.Flow)
	}
	switch decision {
	case "approve":
		err = s.close(tx, f, r, r.StepNo, c, "approved", actor, note)
	case "reject":
		err = s.close(tx, f, r, r.StepNo, c, "rejected", actor, note)
	case "raise":
		if c.owner() {
			return errors.New("الطلب عند المالك — لا أعلى منه")
		}
		if err = addApprovalStep(tx, r.ID, r.StepNo, c, "raised", actor, note); err == nil {
			var next approvalChair
			if next, err = nextChair(tx, c); err == nil {
				_, err = s.settle(tx, r.ID, r.StepNo+1, r.RequestedBy, next, r.Title)
			}
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func containsID(ids []string, x string) bool {
	for _, id := range ids {
		if id == x {
			return true
		}
	}
	return false
}

// Withdraw صاحب الطلب يسحبه وهو مفتوح.
func (s *ApprovalService) Withdraw(actor, id, note string) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, c, err := lockApproval(tx, id)
	if err != nil {
		return err
	}
	if r.RequestedBy != actor {
		return ErrApprovalNotFound
	}
	if r.Status != "pending" {
		return ErrApprovalClosed
	}
	f, ok := approvalFlowOf(r.Flow)
	if !ok {
		return fmt.Errorf("approvals: مسار غير مسجّل %q", r.Flow)
	}
	if err := s.close(tx, f, r, r.StepNo, c, "withdrawn", actor, strings.TrimSpace(note)); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ القراءة ═══

const approvalChairSQL = `CASE
		WHEN %[1]s."stepDivisionId" IS NULL AND %[1]s."stepUnitId" IS NULL THEN 'المالك'
		WHEN %[1]s."stepUnitId" IS NOT NULL THEN 'رئيس ' || COALESCE((SELECT name FROM "OrgUnit" WHERE id = %[1]s."stepUnitId"), 'الوحدة')
		ELSE 'مدير ' || COALESCE((SELECT name FROM "OrgDivision" WHERE id = %[1]s."stepDivisionId"), 'الإدارة') END`

func (s *ApprovalService) list(where string, args ...any) ([]ApprovalRequest, error) {
	out := []ApprovalRequest{}
	err := s.db.Select(&out, `SELECT r.id, r.flow, r."subjectType", r."subjectId", r.title, r.link, r.amount, r."requestedById",
			COALESCE(e.name, '—') AS requester, r.status, r."stepNo", r."stepDivisionId", r."stepUnitId",
			`+fmt.Sprintf(approvalChairSQL, "r")+` AS chair, r."createdAt", r."decidedAt"
		FROM "ApprovalRequest" r LEFT JOIN "Employee" e ON e.id = r."requestedById"
		WHERE `+where+` ORDER BY r."createdAt" DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]string, len(out))
	idx := map[string]int{}
	for i := range out {
		ids[i] = out[i].ID
		idx[out[i].ID] = i
		out[i].Steps = []ApprovalStepRow{}
		if f, ok := approvalFlowOf(out[i].Flow); ok {
			out[i].FlowLabel, out[i].AmountLabel = f.LabelAr, f.AmountLabel
		} else {
			out[i].FlowLabel = out[i].Flow
		}
	}
	steps := []struct {
		Req string `db:"requestId"`
		ApprovalStepRow
	}{}
	if err := s.db.Select(&steps, `SELECT st."requestId", st."stepNo", st.event, st.note, st.at, st."divisionId", st."unitId",
			x.name AS actor, `+fmt.Sprintf(strings.NewReplacer(`"stepDivisionId"`, `"divisionId"`, `"stepUnitId"`, `"unitId"`).Replace(approvalChairSQL), "st")+` AS chair
		FROM "ApprovalStep" st LEFT JOIN "Employee" x ON x.id = st."actorId"
		WHERE st."requestId" = ANY($1) ORDER BY st.at, st.id`, pq.Array(ids)); err != nil {
		return nil, err
	}
	for _, st := range steps {
		if i, ok := idx[st.Req]; ok {
			out[i].Steps = append(out[i].Steps, st.ApprovalStepRow)
		}
	}
	return out, nil
}

// Mine الطلبات الي فتحها الشخص.
func (s *ApprovalService) Mine(actor string) ([]ApprovalRequest, error) {
	return s.list(`r."requestedById" = $1`, actor)
}

// Tasks الطلبات بانتظار قرار الشخص: كراسيه اليوم (أصلي أو وكيل)، والمالك = الي وصلت للمالك.
func (s *ApprovalService) Tasks(actor string, isOwner bool) ([]ApprovalRequest, error) {
	return s.list(`r.status = 'pending' AND r."requestedById" <> $1 AND (
		($2 AND r."stepDivisionId" IS NULL AND r."stepUnitId" IS NULL)
		OR EXISTS (SELECT 1 FROM "OrgAssignment" a
			WHERE a."employeeId" = $1 AND a."endedAt" IS NULL AND a.position = 'DIRECTOR'
			  AND (NOT a.acting OR a."actingUntil" IS NULL OR a."actingUntil" > now())
			  AND a."divisionId" = r."stepDivisionId" AND a."unitId" IS NOT DISTINCT FROM r."stepUnitId"))`, actor, isOwner)
}

// All كل الطلبات (للمالك والمتابعة)، وبالإمكان بحالة.
func (s *ApprovalService) All(status string) ([]ApprovalRequest, error) {
	return s.list(`($1 = '' OR r.status = $1)`, status)
}
