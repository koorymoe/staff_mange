package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
)

// ═══ الذاكرة: دروس وتعليمات شاشات (AI-PORT ٢.٣ و٤.٤) ═══
// درس المالك فعّال فوراً · اللي يقترحه الوكيل ينتظر المالك (حد 10 وبلا تكرار) · المنقول من القديم ينتظر المالك هم (سؤال ١٢).
// ماكو حذف: «تقاعد» بسبب.

type Memory struct {
	ID         string     `json:"id"`
	Number     int64      `json:"number"`
	AgentID    string     `json:"agentId"`
	Agent      string     `json:"agent"`
	Kind       string     `json:"kind"`
	Text       string     `json:"text"`
	Context    *string    `json:"context"`
	Route      *string    `json:"route"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	DecidedBy  *string    `json:"decidedBy"`
	DecidedAt  *time.Time `json:"decidedAt"`
	Note       *string    `json:"note"`
	Retired    *string    `json:"retiredReason"`
	Hits       int        `json:"hits"`
	LegacyID   *string    `json:"legacyId"`
	LegacyAt   *time.Time `json:"legacyAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	ProposedBy *string    `json:"proposedBy"`
}

type MemoryIn struct {
	AgentID string `json:"agentId"`
	Kind    string `json:"kind"` // lesson · guide
	Text    string `json:"text"`
	Context string `json:"context"`
	Route   string `json:"route"` // تعليمة الشاشة بس
}

func (in *MemoryIn) clean() error {
	in.Text, in.Context, in.Route = strings.TrimSpace(in.Text), strings.TrimSpace(in.Context), strings.TrimSpace(in.Route)
	if in.Kind != "lesson" && in.Kind != "guide" {
		return uerr{Msg: "النوع: درس أو تعليمة شاشة"}
	}
	if n := utf8.RuneCountInString(in.Text); n < 5 || n > 1000 {
		return uerr{Msg: "النص من 5 لـ1000 حرف"}
	}
	if utf8.RuneCountInString(in.Context) > 300 {
		return uerr{Msg: "السياق طويل (300 حرف)"}
	}
	if in.Kind == "guide" && (!strings.HasPrefix(in.Route, "/") || len(in.Route) > 200) {
		return uerr{Msg: "تعليمة الشاشة تحتاج مسار الصفحة (يبدي بـ/)"}
	}
	if in.Kind == "lesson" {
		in.Route = ""
	}
	return nil
}

// AddMemory المالك يكتب درس أو تعليمة — فعّالة فوراً.
func (s *Service) AddMemory(ctx context.Context, by core.Actor, in MemoryIn) (string, error) {
	if err := ownerOnly(by); err != nil {
		return "", err
	}
	if err := in.clean(); err != nil {
		return "", err
	}
	if _, err := s.agentExists(ctx, in.AgentID); err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO agent_memory (agent_id, kind, text, context, route, source, status, proposed_by, decided_by, decided_at, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), 'owner', 'active', $6, $6, $7, $7) RETURNING id`,
		in.AgentID, in.Kind, in.Text, in.Context, in.Route, by.ID, s.now()).Scan(&id); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_memory", TargetID: id, Changes: map[string]any{"agent": in.AgentID, "kind": in.Kind, "status": "active"}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// ProposeMemory الوكيل يقترح درس أو تعليمة — تنتظر المالك. حد MaxPendingLessons وبلا تكرار نفس النص.
func (s *Service) ProposeMemory(ctx context.Context, agentID string, in MemoryIn) (string, error) {
	in.AgentID = agentID
	if err := in.clean(); err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:memory:' || $1))`, agentID); err != nil {
		return "", err
	}
	var pending int
	var dup bool
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status = 'proposed' AND source = 'agent'),
		COALESCE(bool_or(status IN ('proposed','active') AND lower(btrim(text)) = lower($2)), false)
		FROM agent_memory WHERE agent_id::text = $1`, agentID, in.Text).Scan(&pending, &dup); err != nil {
		return "", err
	}
	if dup {
		return "", uerr{Msg: "نفس الدرس موجود"}
	}
	if pending >= MaxPendingLessons {
		return "", uerr{Msg: "اكو 10 دروس تنتظر المالك — ينطر لحد ما يقرر"}
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO agent_memory (agent_id, kind, text, context, route, source, status, proposed_by, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), 'agent', 'proposed', $1, $6) RETURNING id`,
		agentID, in.Kind, in.Text, in.Context, in.Route, s.now()).Scan(&id); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: string(core.Agent), ActorID: agentID, Action: ActManage, TargetType: "agent_memory", TargetID: id, Changes: map[string]any{"kind": in.Kind, "status": "proposed"}}); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// DecideMemory المالك يقبل أو يرفض (بسبب) اللي ينتظر.
func (s *Service) DecideMemory(ctx context.Context, by core.Actor, id string, accept bool, note string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if !accept && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب ليش رفضته — الوكيل يتعلم من السبب"}
	}
	if utf8.RuneCountInString(note) > 500 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	st := "active"
	if !accept {
		st = "rejected"
	}
	return s.memUpdate(ctx, by, id, st, `UPDATE agent_memory SET status = $2, decided_by = $3, decided_at = $4, decision_note = NULLIF($5, '') WHERE id::text = $1 AND status = 'proposed'`,
		"ما ينتظر قرار", st, by.ID, s.now(), note)
}

// RetireMemory درس فعّال يتقاعد (بسبب) — ماكو حذف.
func (s *Service) RetireMemory(ctx context.Context, by core.Actor, id, reason string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.memUpdate(ctx, by, id, "retired", `UPDATE agent_memory SET status = 'retired', retired_reason = $2 WHERE id::text = $1 AND status = 'active'`, "مو فعّال", reason)
}

func (s *Service) memUpdate(ctx context.Context, by core.Actor, id, what, q, notMsg string, args ...any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_memory WHERE id::text = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return errNo
	}
	res, err := tx.ExecContext(ctx, q, append([]any{id}, args...)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr{Msg: notMsg}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_memory", TargetID: id, Changes: map[string]any{"status": what}, Reason: reasonOf(what, args)})); err != nil {
		return err
	}
	return tx.Commit()
}

// MemoryList الذاكرة (فلتر الوكيل والحالة اختياري).
func (s *Service) MemoryList(ctx context.Context, agentID, status string) ([]Memory, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.number, m.agent_id, p.name_ar, m.kind, m.text, m.context, m.route, m.source, m.status, d.display_name, m.decided_at,
		m.decision_note, m.retired_reason, m.hits, m.legacy_id, m.legacy_at, m.created_at, pb.display_name
		FROM agent_memory m JOIN agent_profiles p ON p.account_id = m.agent_id LEFT JOIN accounts d ON d.id = m.decided_by LEFT JOIN accounts pb ON pb.id = m.proposed_by
		WHERE ($1 = '' OR m.agent_id::text = $1) AND ($2 = '' OR m.status = $2)
		ORDER BY (m.status = 'proposed') DESC, m.created_at DESC LIMIT 500`, agentID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Number, &m.AgentID, &m.Agent, &m.Kind, &m.Text, &m.Context, &m.Route, &m.Source, &m.Status, &m.DecidedBy, &m.DecidedAt,
			&m.Note, &m.Retired, &m.Hits, &m.LegacyID, &m.LegacyAt, &m.CreatedAt, &m.ProposedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ActiveLessons الدروس الفعّالة لوكيل (آخر 50 — تدخل تعليماته بالمرحلة ٢ عبر البوابة).
func (s *Service) ActiveLessons(ctx context.Context, agentID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT text FROM agent_memory WHERE agent_id::text = $1 AND kind = 'lesson' AND status = 'active' ORDER BY created_at DESC LIMIT 50`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ═══ «طلبات تحديث الوكلاء»: تطوير وترقية ═══
// تطوير: new ← accepted/rejected ← (المالك «تم») verifying ← الوكيل يتأكد: لگاه done، ما لگاه يرجع accepted.
// ترقية: new ← accepted (المالك يرقّي من السلّم) / rejected.

type Request struct {
	ID           string     `json:"id"`
	Number       int64      `json:"number"`
	AgentID      string     `json:"agentId"`
	Agent        string     `json:"agent"`
	Color        string     `json:"color"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Details      *string    `json:"details"`
	NeedsCode    bool       `json:"needsCode"`
	ActionKind   *string    `json:"actionKind"`
	ToLevel      *string    `json:"toLevel"`
	Status       string     `json:"status"`
	DecidedBy    *string    `json:"decidedBy"`
	DecidedAt    *time.Time `json:"decidedAt"`
	Note         *string    `json:"note"`
	VerifyResult *string    `json:"verifyResult"`
	VerifyNote   *string    `json:"verifyNote"`
	CreatedAt    time.Time  `json:"createdAt"`
	Eligible     *bool      `json:"eligible,omitempty"` // الترقية: وصل البوابة؟
}

// RequestDev الوكيل يطلب تطوير (أداة ناقصة، تحسين) — حد MaxDevPerDay، وبلا تكرار نفس العنوان 30 يوم.
func (s *Service) RequestDev(ctx context.Context, agentID, title, details string, needsCode bool) (string, error) {
	title, details = strings.TrimSpace(title), strings.TrimSpace(details)
	if n := utf8.RuneCountInString(title); n < 3 || n > 200 {
		return "", uerr{Msg: "العنوان من 3 لـ200 حرف"}
	}
	if utf8.RuneCountInString(details) > 3000 {
		return "", uerr{Msg: "التفاصيل طويلة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:dev:' || $1))`, agentID); err != nil {
		return "", err
	}
	var today int
	var dup bool
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE created_at >= $2), COALESCE(bool_or(lower(btrim(title)) = lower($3) AND created_at > $4), false)
		FROM agent_requests WHERE agent_id::text = $1 AND kind = 'dev'`, agentID, s.today().Add(-3*time.Hour), title, s.now().Add(-Window)).Scan(&today, &dup); err != nil {
		return "", err
	}
	if dup {
		return "", uerr{Msg: "نفس الطلب انرفع بآخر 30 يوم"}
	}
	if today >= MaxDevPerDay {
		return "", uerr{Msg: "وصل حد طلبات التطوير اليوم (5)"}
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO agent_requests (agent_id, kind, title, details, needs_code, created_at) VALUES ($1, 'dev', $2, NULLIF($3, ''), $4, $5) RETURNING id`,
		agentID, title, details, needsCode, s.now()).Scan(&id); err != nil {
		return "", err
	}
	if needsCode {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM agent_profiles WHERE account_id::text = $1`, agentID).Scan(&name); err != nil {
			return "", err
		}
		if err := notifyOwners(ctx, tx, "🧠 "+name+" يطلب تطوير: "+title, "agents:dev:"+id, false); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

// DecideRequest المالك يقبل أو يرفض (بسبب). الترقية المقبولة تتطبق من السلّم (SetLevel) حتى البوابة تنفحص.
func (s *Service) DecideRequest(ctx context.Context, by core.Actor, id string, accept bool, note string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if !accept && utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب ليش رفضته"}
	}
	if utf8.RuneCountInString(note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	var kind, agentID, status string
	var actionKind, toLevel *string
	err := s.DB.QueryRowContext(ctx, `SELECT kind, agent_id, status, action_kind, to_level FROM agent_requests WHERE id::text = $1`, id).Scan(&kind, &agentID, &status, &actionKind, &toLevel)
	if errors.Is(err, sql.ErrNoRows) {
		return errNo
	}
	if err != nil {
		return err
	}
	if status != "new" {
		return uerr{Msg: "الطلب انحسم"}
	}
	if kind == "promotion" && accept {
		if note == "" {
			note = "موافقة المالك على طلب الترقية"
		}
		return s.SetLevel(ctx, by, agentID, *actionKind, *toLevel, note)
	}
	st := "accepted"
	if !accept {
		st = "rejected"
	}
	return s.reqUpdate(ctx, by, id, st, `UPDATE agent_requests SET status = $2, decided_by = $3, decided_at = $4, decision_note = NULLIF($5, '') WHERE id::text = $1 AND status = 'new'`,
		st, by.ID, s.now(), note)
}

// MarkDone المالك: «تم» لطلب تطوير مقبول ← ينتظر تأكد الوكيل.
func (s *Service) MarkDone(ctx context.Context, by core.Actor, id string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	return s.reqUpdate(ctx, by, id, "verifying", `UPDATE agent_requests SET status = 'verifying' WHERE id::text = $1 AND kind = 'dev' AND status = 'accepted'`)
}

// Verify الوكيل يتأكد بأدواته إن التطوير وصل: لگاه ← done، ما لگاه ← يرجع accepted ويتبلّغ المالك.
func (s *Service) Verify(ctx context.Context, agentID, id string, found bool, note string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, res := "done", "found"
	if !found {
		st, res = "accepted", "missing"
	}
	var title string
	err = tx.QueryRowContext(ctx, `UPDATE agent_requests SET status = $3, verify_result = $4, verify_note = NULLIF($5, ''), verified_at = $6
		WHERE id::text = $1 AND agent_id::text = $2 AND status = 'verifying' RETURNING title`, id, agentID, st, res, strings.TrimSpace(note), s.now()).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return errNo
	}
	if err != nil {
		return err
	}
	if !found {
		if err := notifyOwners(ctx, tx, "🔁 ما لگيت التطوير: "+title, "agents:verify:"+id+":"+s.now().Format(time.RFC3339), false); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: string(core.Agent), ActorID: agentID, Action: ActManage, TargetType: "agent_request", TargetID: id, Changes: map[string]any{"verify": res}}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) reqUpdate(ctx context.Context, by core.Actor, id, what, q string, args ...any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_requests WHERE id::text = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return errNo
	}
	res, err := tx.ExecContext(ctx, q, append([]any{id}, args...)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr{Msg: "الطلب مو بحالة تسمح"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_request", TargetID: id, Changes: map[string]any{"status": what}})); err != nil {
		return err
	}
	return tx.Commit()
}

// Requests طلبات التحديث (المفتوحة أول).
func (s *Service) Requests(ctx context.Context, status string) ([]Request, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.number, r.agent_id, p.name_ar, p.color, r.kind, r.title, r.details, r.needs_code, r.action_kind, r.to_level, r.status,
		d.display_name, r.decided_at, r.decision_note, r.verify_result, r.verify_note, r.created_at
		FROM agent_requests r JOIN agent_profiles p ON p.account_id = r.agent_id LEFT JOIN accounts d ON d.id = r.decided_by
		WHERE ($1 = '' OR r.status = $1) ORDER BY (r.status IN ('new','verifying')) DESC, r.created_at DESC LIMIT 300`, status)
	if err != nil {
		return nil, err
	}
	out := []Request{}
	for rows.Next() {
		var r Request
		if err := rows.Scan(&r.ID, &r.Number, &r.AgentID, &r.Agent, &r.Color, &r.Kind, &r.Title, &r.Details, &r.NeedsCode, &r.ActionKind, &r.ToLevel, &r.Status,
			&r.DecidedBy, &r.DecidedAt, &r.Note, &r.VerifyResult, &r.VerifyNote, &r.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Kind == "promotion" && out[i].Status == "new" && out[i].ActionKind != nil {
			l, err := s.level(ctx, out[i].AgentID, *out[i].ActionKind)
			if err != nil {
				return nil, err
			}
			ok := l.Forbidden == "" && (*out[i].ToLevel != "auto" || l.Eligible)
			out[i].Eligible = &ok
		}
	}
	return out, nil
}

func reasonOf(what string, args []any) string {
	if what == "retired" && len(args) > 0 {
		r, _ := args[0].(string)
		return r
	}
	return ""
}

func jsonOf(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte("{}")
	}
	return b
}

func unjson(b []byte) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	return out
}
