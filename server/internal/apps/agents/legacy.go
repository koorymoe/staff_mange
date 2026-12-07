package agents

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ═══ المنقول من القديم (MIGRATION-CSV.md §٦ «الذكاء» — 90 لـ93) ═══
// المستورد (legacy) يناديها بمعاملته. كلشي ينزل «ينتظر المالك» (AI-PORT سؤال ١٢): ولا درس قديم يصير فعّال بلا ما يشوفه.
// التكرار آمن: legacy_id فريد، والمكرر يتحدث بس إذا بعده ينتظر (قرار المالك ما ينمسح).
// السلّم ودقة القديم ما تنتقل: الخدمات تغيّرت، فالسلّم يبدي من الصفر.

// LegacyAgent رمز الوكيل القديم ← وكيل v2 (الافتراضي). ماتركس شغله انقسم على أربعة: دروسه للمدير العام
// إلا إذا الملف حدد target_agent.
var LegacyAgent = map[string]string{"MATRIX": "gm", "IRIS": KamalCode, "QUALITY": "quality", "BOOKING": "customer_service"}

// ErrAgentMissing الوكيل مو موجود بعد — «جهّز الفريق» من صفحة الذكاء أول.
var ErrAgentMissing = errors.New("E_AGENT_MISSING: الوكيل مو موجود — «جهّز الفريق» من صفحة الذكاء أول")

type LegacyMemory struct {
	OldID       string    // MatrixLesson:<id> · MatrixGuideRule:<id>
	OldAgent    string    // MATRIX · IRIS · QUALITY · BOOKING
	TargetAgent string    // اختياري: رمز وكيل v2
	Kind        string    // lesson · guide
	Text        string    // ≤1000
	Context     string    // ≤300
	Route       string    // للتعليمة
	CreatedAt   time.Time // وقت القديم
}

func agentFor(ctx context.Context, tx *sql.Tx, old, target string) (string, error) {
	code := strings.TrimSpace(target)
	if code == "" {
		code = LegacyAgent[strings.ToUpper(strings.TrimSpace(old))]
	}
	if code == "" {
		return "", errors.New("E_AGENT_UNKNOWN: وكيل قديم مو معروف «" + old + "»")
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT account_id FROM agent_profiles WHERE code = $1`, code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAgentMissing
	}
	return id, err
}

// ImportMemory درس أو تعليمة من القديم ← «ينتظر المالك». يرجع created=false إذا كان موجود.
func ImportMemory(ctx context.Context, tx *sql.Tx, l LegacyMemory) (id string, created bool, err error) {
	in := MemoryIn{Kind: l.Kind, Text: l.Text, Context: l.Context, Route: l.Route}
	if in.Kind == "" {
		in.Kind = "lesson"
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.Text)) > 1000 {
		in.Text = string([]rune(strings.TrimSpace(in.Text))[:999]) + "…"
	}
	if err := in.clean(); err != nil {
		return "", false, errors.New("E_AI_MEMORY: " + err.Error())
	}
	if l.OldID == "" || l.CreatedAt.IsZero() {
		return "", false, errors.New("E_AI_MEMORY: old_id ووقت الإنشاء إجباريات")
	}
	agentID, err := agentFor(ctx, tx, l.OldAgent, l.TargetAgent)
	if err != nil {
		return "", false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO agent_memory (agent_id, kind, text, context, route, source, status, legacy_id, legacy_at, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), 'legacy', 'proposed', $6, $7, now())
		ON CONFLICT (legacy_id) DO UPDATE SET text = EXCLUDED.text, context = EXCLUDED.context, route = EXCLUDED.route
			WHERE agent_memory.status = 'proposed' AND agent_memory.kind = EXCLUDED.kind
		RETURNING id, (xmax = 0)`, agentID, in.Kind, in.Text, in.Context, in.Route, l.OldID, l.CreatedAt).Scan(&id, &created)
	if errors.Is(err, sql.ErrNoRows) { // موجود وانحسم — يبقى مثل ما قرر المالك
		err = tx.QueryRowContext(ctx, `SELECT id FROM agent_memory WHERE legacy_id = $1`, l.OldID).Scan(&id)
	}
	return id, created, err
}

type LegacyRequest struct {
	OldID     string // AiSuggestion:<id>
	OldAgent  string
	Title     string
	Details   string
	NeedsCode bool
	CreatedAt time.Time
}

// ImportDevRequest طلب تطوير قديم **مفتوح** (NEW/ACCEPTED بالقديم) ← طلب «جديد» ينتظر المالك من جديد.
// المحسوم بالقديم يروح أرشيف (legacy_records) مو هنا.
func ImportDevRequest(ctx context.Context, tx *sql.Tx, r LegacyRequest) (id string, created bool, err error) {
	r.Title, r.Details = strings.TrimSpace(r.Title), strings.TrimSpace(r.Details)
	if n := utf8.RuneCountInString(r.Title); n < 3 || n > 200 {
		return "", false, errors.New("E_AI_REQUEST: العنوان من 3 لـ200 حرف")
	}
	if utf8.RuneCountInString(r.Details) > 3000 {
		r.Details = string([]rune(r.Details)[:2999]) + "…"
	}
	if r.OldID == "" || r.CreatedAt.IsZero() {
		return "", false, errors.New("E_AI_REQUEST: old_id ووقت الإنشاء إجباريات")
	}
	agentID, err := agentFor(ctx, tx, r.OldAgent, "")
	if err != nil {
		return "", false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO agent_requests (agent_id, kind, title, details, needs_code, legacy_id, created_at)
		VALUES ($1, 'dev', $2, NULLIF($3, ''), $4, $5, $6)
		ON CONFLICT (legacy_id) DO UPDATE SET title = EXCLUDED.title, details = EXCLUDED.details WHERE agent_requests.status = 'new'
		RETURNING id, (xmax = 0)`, agentID, r.Title, r.Details, r.NeedsCode, r.OldID, r.CreatedAt).Scan(&id, &created)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `SELECT id FROM agent_requests WHERE legacy_id = $1`, r.OldID).Scan(&id)
	}
	return id, created, err
}

// ImportAgentName اسم الوكيل اللي سمّاه المالك بالقديم (AiAgentName) — مثل «كمال» بدل «ايريس».
// يتطبق على كل وكيل v2 جاي من نفس الوكيل القديم إذا بعده بالاسم الافتراضي.
func ImportAgentName(ctx context.Context, tx *sql.Tx, oldAgent, name string) (int, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 2 || n > 40 {
		return 0, errors.New("E_AI_NAME: الاسم من 2 لـ40 حرف")
	}
	code := LegacyAgent[strings.ToUpper(strings.TrimSpace(oldAgent))]
	if code == "" {
		return 0, errors.New("E_AGENT_UNKNOWN: وكيل قديم مو معروف «" + oldAgent + "»")
	}
	def := ""
	for _, m := range Team {
		if m.Code == code {
			def = m.NameAr
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE agent_profiles SET name_ar = $2, updated_at = now() WHERE code = $1 AND name_ar = $3`, code, name, def)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET display_name = $2, updated_at = now() WHERE id = (SELECT account_id FROM agent_profiles WHERE code = $1)`, code, name); err != nil {
			return 0, err
		}
	}
	return int(n), nil
}
