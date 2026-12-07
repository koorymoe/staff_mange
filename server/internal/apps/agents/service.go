// Package agents — الذكاء الداخلي (AI-PORT م١ — الأساس): الوكيل حساب نوعه agent، سلّم التطوير
// لكل وكيل × نوع فعل (الترقية بإيد المالك بس)، الذاكرة، طلبات التحديث، سجل الأفعال ويا «ليش؟»،
// السقوف والصرف، وزر الإيقاف لكل وكيل وللكل. والبوابة (gateway.go) هي الطريق الوحيد لأي مزوّد خارجي.
package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/agents/llm"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

type Service struct {
	DB       *sql.DB
	Provider llm.Provider    // الافتراضي llm.Off — ماكو طلب يطلع
	Eng      core.Authorizer // يتأكد إن الوكيل عنده منحة لفعل «ينفّذ لحاله»
	Now      func() time.Time
}

func New(db *sql.DB, eng core.Authorizer) *Service {
	return &Service{DB: db, Provider: llm.Off{}, Eng: eng, Now: time.Now}
}

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

func (s *Service) monthStart() time.Time {
	d := s.today()
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func ownerOnly(by core.Actor) error {
	if by.Kind != core.Staff || !by.IsOwner {
		return errNo
	}
	return nil
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if n := utf8.RuneCountInString(r); n < 3 || n > 500 {
		return "", uerr{Msg: "اكتب السبب (3 حروف على الأقل)"}
	}
	return r, nil
}

func owners(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) ([]string, error) {
	var out []string
	err := x.QueryRowContext(ctx, `SELECT COALESCE(array_agg(id::text ORDER BY id), '{}') FROM accounts WHERE is_owner AND active`).Scan(pq.Array(&out))
	return out, err
}

func notifyOwners(ctx context.Context, tx *sql.Tx, title, key string, high bool) error {
	to, err := owners(ctx, tx)
	if err != nil {
		return err
	}
	for _, o := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: o, Category: "agents", Title: title, Link: "/admin/ai", High: high, EventKey: key}); err != nil {
			return err
		}
	}
	return nil
}

// ═══ الفريق ═══

// EnsureTeam «جهّز الفريق»: يفتح الوكلاء الناقصين حسابات agent **موقوفة** بلا أي درجة. يتكرر بأمان.
func (s *Service) EnsureTeam(ctx context.Context, by core.Actor) (int, error) {
	if err := ownerOnly(by); err != nil {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:team'))`); err != nil {
		return 0, err
	}
	made := 0
	for _, m := range Team {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_profiles WHERE code = $1)`, m.Code).Scan(&exists); err != nil {
			return 0, err
		}
		if exists {
			continue
		}
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO accounts (kind, username, display_name) VALUES ('agent', $1, $2) RETURNING id`,
			"agent."+m.Code, m.NameAr).Scan(&id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_profiles (account_id, code, name_ar, job_ar, color, brain, legacy_code, daily_usd, monthly_usd,
			stopped, stop_reason, stopped_by, stopped_at, sort_order, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::numeric, $8::numeric * 30, true, 'جديد — ما تشغّل بعد', $9, $10, $11, $9, $10, $10)`,
			id, m.Code, m.NameAr, m.JobAr, m.Color, m.Brain, m.Legacy, m.DailyUSD, by.ID, s.now(), m.Sort); err != nil {
			return 0, err
		}
		if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent", TargetID: id,
			Changes: map[string]any{"code": m.Code, "name": m.NameAr, "legacy": m.Legacy, "dailyUsd": m.DailyUSD}})); err != nil {
			return 0, err
		}
		made++
	}
	return made, tx.Commit()
}

// AgentID رقم حساب الوكيل برمزه.
func (s *Service) AgentID(ctx context.Context, code string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM agent_profiles WHERE code = $1`, code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNo
	}
	return id, err
}

type Edit struct {
	NameAr     string  `json:"nameAr"`
	Color      string  `json:"color"`
	Model      string  `json:"model"`
	DailyUSD   float64 `json:"dailyUsd"`
	MonthlyUSD float64 `json:"monthlyUsd"`
	SeesNames  bool    `json:"seesNames"`
}

// Update الاسم واللون والموديل والسقوف. «يشوف الأسماء» لكمال بس — والقاعدة ترفضه لغيره.
func (s *Service) Update(ctx context.Context, by core.Actor, id string, e Edit) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	e.NameAr = httpx.CleanName(e.NameAr)
	if n := utf8.RuneCountInString(e.NameAr); n < 2 || n > 40 {
		return uerr{Msg: "اسم الوكيل من 2 لـ40 حرف"}
	}
	e.Color = strings.ToLower(strings.TrimSpace(e.Color))
	if len(e.Color) != 7 || e.Color[0] != '#' || strings.Trim(e.Color[1:], "0123456789abcdef") != "" {
		return uerr{Msg: "اللون بصيغة #rrggbb"}
	}
	if e.Model != "haiku" && e.Model != "sonnet" {
		return uerr{Msg: "الموديل: haiku أو sonnet"}
	}
	if err := capsOK(e.DailyUSD, e.MonthlyUSD); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var code string
	if err := tx.QueryRowContext(ctx, `SELECT code FROM agent_profiles WHERE account_id::text = $1 FOR UPDATE`, id).Scan(&code); errors.Is(err, sql.ErrNoRows) {
		return errNo
	} else if err != nil {
		return err
	}
	if e.SeesNames && code != KamalCode {
		return uerr{Msg: "الأسماء تعبر لكمال بس (AI-PORT ٤.٥)"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_profiles SET name_ar = $2, color = $3, model = $4, daily_usd = $5, monthly_usd = $6, sees_names = $7, updated_at = $8
		WHERE account_id::text = $1`, id, e.NameAr, e.Color, e.Model, e.DailyUSD, e.MonthlyUSD, e.SeesNames, s.now()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET display_name = $2, updated_at = now() WHERE id::text = $1`, id, e.NameAr); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent", TargetID: id, Changes: e})); err != nil {
		return err
	}
	return tx.Commit()
}

func capsOK(daily, monthly float64) error {
	if daily <= 0 || monthly <= 0 || daily > 1000 || monthly > 30000 {
		return uerr{Msg: "السقف بالدولار: أكثر من صفر (اليومي لحد 1000، الشهري لحد 30000)"}
	}
	if daily > monthly {
		return uerr{Msg: "السقف اليومي أكبر من الشهري"}
	}
	return nil
}

// Stop زر الإيقاف لوكيل (stop=true بسبب) أو تشغيله. id فاضي = الكل.
func (s *Service) Stop(ctx context.Context, by core.Actor, id string, stop bool, reason string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	var err error
	if stop {
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var res sql.Result
	if id == "" {
		if stop {
			res, err = tx.ExecContext(ctx, `UPDATE agent_config SET stopped = true, stop_reason = $1, stopped_by = $2, stopped_at = $3, updated_by = $2, updated_at = $3`, reason, by.ID, s.now())
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE agent_config SET stopped = false, stop_reason = NULL, stopped_by = NULL, stopped_at = NULL, updated_by = $1, updated_at = $2`, by.ID, s.now())
		}
	} else if stop {
		res, err = tx.ExecContext(ctx, `UPDATE agent_profiles SET stopped = true, stop_reason = $2, stopped_by = $3, stopped_at = $4, updated_at = $4 WHERE account_id::text = $1`, id, reason, by.ID, s.now())
	} else {
		res, err = tx.ExecContext(ctx, `UPDATE agent_profiles SET stopped = false, stop_reason = NULL, stopped_by = NULL, stopped_at = NULL, updated_at = $2 WHERE account_id::text = $1`, id, s.now())
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNo
	}
	target := id
	if target == "" {
		target = "all"
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_switch", TargetID: target, Changes: map[string]any{"stopped": stop}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

type ConfigIn struct {
	DailyUSD    float64 `json:"dailyUsd"`
	MonthlyUSD  float64 `json:"monthlyUsd"`
	KamalNames  string  `json:"kamalNames"`
	GateDecided int     `json:"gateDecided"`
	GatePct     int     `json:"gatePct"`
	AutoPerDay  int     `json:"autoPerDay"`
	DemoteAfter int     `json:"demoteAfter"`
}

// SetConfig سقف الكل، استثناء أسماء كمال، وأرقام البوابة (سؤال ١ و٤ و٧ — الافتراضي من القديم لحد ما يقرر دازاي).
func (s *Service) SetConfig(ctx context.Context, by core.Actor, in ConfigIn) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	if err := capsOK(in.DailyUSD, in.MonthlyUSD); err != nil {
		return err
	}
	if in.KamalNames != "none" && in.KamalNames != "staff" && in.KamalNames != "staff_customers" {
		return uerr{Msg: "أسماء كمال: ولا اسم، الموظفين، أو الموظفين والزبائن"}
	}
	if in.GateDecided < 5 || in.GateDecided > 500 || in.GatePct < 50 || in.GatePct > 100 || in.AutoPerDay < 1 || in.AutoPerDay > 100 || in.DemoteAfter < 1 || in.DemoteAfter > 20 {
		return uerr{Msg: "أرقام البوابة برّا الحد (القرارات 5–500، القبول 50–100٪، التلقائي باليوم 1–100، النزول بعد 1–20)"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE agent_config SET daily_usd = $1, monthly_usd = $2, kamal_names = $3, gate_decided = $4, gate_pct = $5, auto_per_day = $6, demote_after = $7, updated_by = $8, updated_at = $9`,
		in.DailyUSD, in.MonthlyUSD, in.KamalNames, in.GateDecided, in.GatePct, in.AutoPerDay, in.DemoteAfter, by.ID, s.now()); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_config", TargetID: "global", Changes: in})); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) config(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (Config, error) {
	var c Config
	err := q.QueryRowContext(ctx, `SELECT daily_usd, monthly_usd, stopped, stop_reason, stopped_at, kamal_names, gate_decided, gate_pct, auto_per_day, demote_after,
		(SELECT COALESCE(sum(usd), 0) FROM agent_usage WHERE day = $1),
		(SELECT COALESCE(sum(usd), 0) FROM agent_usage WHERE day >= $2)
		FROM agent_config`, s.today(), s.monthStart()).Scan(&c.DailyUSD, &c.MonthlyUSD, &c.Stopped, &c.StopReason, &c.StoppedAt, &c.KamalNames,
		&c.GateDecided, &c.GatePct, &c.AutoPerDay, &c.DemoteAfter, &c.SpentToday, &c.SpentMonth)
	return c, err
}

// Config الإعدادات العامة ويا صرف اليوم والشهر.
func (s *Service) Config(ctx context.Context) (Config, error) { return s.config(ctx, s.DB) }

// Agents كل الوكلاء ويا صرفهم ودرجاتهم.
func (s *Service) Agents(ctx context.Context) ([]Profile, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.account_id, p.code, p.name_ar, p.job_ar, p.color, p.brain, p.model, p.legacy_code, p.sees_names,
		p.daily_usd, p.monthly_usd, p.stopped, p.stop_reason, p.stopped_at,
		(SELECT COALESCE(sum(usd), 0) FROM agent_usage u WHERE u.agent_id = p.account_id AND u.day = $1),
		(SELECT COALESCE(sum(usd), 0) FROM agent_usage u WHERE u.agent_id = p.account_id AND u.day >= $2),
		(SELECT max(created_at) FROM agent_actions a WHERE a.agent_id = p.account_id),
		(SELECT count(*) FROM agent_requests r WHERE r.agent_id = p.account_id AND r.status IN ('new','verifying'))
		 + (SELECT count(*) FROM agent_memory m WHERE m.agent_id = p.account_id AND m.status = 'proposed')
		FROM agent_profiles p ORDER BY p.sort_order, p.code`, s.today(), s.monthStart())
	if err != nil {
		return nil, err
	}
	out := []Profile{}
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.Code, &p.NameAr, &p.JobAr, &p.Color, &p.Brain, &p.Model, &p.Legacy, &p.SeesNames, &p.DailyUSD, &p.MonthlyUSD,
			&p.Stopped, &p.StopReason, &p.StoppedAt, &p.SpentToday, &p.SpentMonth, &p.LastAction, &p.PendingReqs); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Levels, err = s.Levels(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ═══ السلّم ═══

// Levels درجة الوكيل بكل نوع، ويا البوابة (القرارات والقبول بالنافذة) والمنع بالكود.
func (s *Service) Levels(ctx context.Context, agentID string) ([]Level, error) {
	c, err := s.Config(ctx)
	if err != nil {
		return nil, err
	}
	out := []Level{}
	for _, k := range Kinds {
		l := Level{Kind: k.Code, LabelAr: k.LabelAr, Level: "off", Forbidden: k.Forbidden()}
		err := s.DB.QueryRowContext(ctx, `SELECT level, changed_at, reason FROM agent_levels WHERE agent_id::text = $1 AND kind = $2`, agentID, k.Code).Scan(&l.Level, &l.ChangedAt, &l.Reason)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE outcome IN ('accepted','rejected')), count(*) FILTER (WHERE outcome = 'accepted'),
			count(*) FILTER (WHERE outcome IN ('rejected','undone'))
			FROM agent_outcomes WHERE agent_id::text = $1 AND kind = $2 AND at > $3`, agentID, k.Code, s.now().Add(-Window)).Scan(&l.Decided, &l.Accepted, &l.Bad); err != nil {
			return nil, err
		}
		if l.Decided > 0 {
			l.Pct = l.Accepted * 100 / l.Decided
		}
		l.Eligible = l.Forbidden == "" && l.Decided >= c.GateDecided && l.Accepted*100 >= c.GatePct*l.Decided
		out = append(out, l)
	}
	return out, nil
}

func (s *Service) level(ctx context.Context, agentID string, kind string) (Level, error) {
	ls, err := s.Levels(ctx, agentID)
	if err != nil {
		return Level{}, err
	}
	for _, l := range ls {
		if l.Kind == kind {
			return l, nil
		}
	}
	return Level{}, errNo
}

// SetLevel يرقّي أو ينزّل وكيل بنوع فعل (المالك بس، بسبب).
// الترقية لـ«ينفّذ لحاله» تحتاج البوابة (≥gate_decided قرار و≥gate_pct٪ قبول بالنافذة).
// النوع الممنوع بالكود ما يعبر «مطفي». والقاعدة نفسها ترفض أي ترقية مو باسم المالك.
func (s *Service) SetLevel(ctx context.Context, by core.Actor, agentID, kind, level, reason string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	k, ok := KindByCode(kind)
	if !ok {
		return errNo
	}
	if _, ok := levelRank[level]; !ok {
		return uerr{Msg: "الدرجة: مطفي، يشوف بس، يقترح، أو ينفّذ لحاله"}
	}
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	if why := k.Forbidden(); why != "" && level != "off" {
		return uerr{Msg: "«" + k.LabelAr + "» ممنوع على الوكلاء بالكود (" + forbiddenAr(why) + ") — ماكو درجة فوگ «مطفي»"}
	}
	if _, err := s.agentExists(ctx, agentID); err != nil {
		return err
	}
	cur, err := s.level(ctx, agentID, kind)
	if err != nil {
		return err
	}
	if cur.Level == level {
		return uerr{Msg: "هو أصلاً «" + LevelAr[level] + "»"}
	}
	if level == "auto" && !cur.Eligible {
		c, err := s.Config(ctx)
		if err != nil {
			return err
		}
		return uerr{Msg: fmt.Sprintf("ما وصل البوابة: %d قرار (المطلوب %d) وقبول %d٪ (المطلوب %d٪) بآخر 30 يوم", cur.Decided, c.GateDecided, cur.Pct, c.GatePct)}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.writeLevel(ctx, tx, agentID, kind, cur.Level, level, &by.ID, reason, map[string]any{"decided": cur.Decided, "accepted": cur.Accepted, "pct": cur.Pct}); err != nil {
		return err
	}
	// طلب ترقية مفتوح لنفس النوع ينحسم ويا القرار
	st, note := "accepted", reason
	if levelRank[level] < levelRank[cur.Level] {
		st = "rejected"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_requests SET status = $3, decided_by = $4, decided_at = $5, decision_note = $6
		WHERE agent_id::text = $1 AND kind = 'promotion' AND action_kind = $2 AND status = 'new'`, agentID, kind, st, by.ID, s.now(), note); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPromote, TargetType: "agent", TargetID: agentID,
		Changes: map[string]any{"kind": kind, "from": cur.Level, "to": level}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

func forbiddenAr(why string) string {
	if v := core.AgentForbiddenAr[why]; v != "" {
		return v
	}
	return "فعل مو معروف"
}

func (s *Service) agentExists(ctx context.Context, agentID string) (string, error) {
	var code string
	err := s.DB.QueryRowContext(ctx, `SELECT code FROM agent_profiles WHERE account_id::text = $1`, agentID).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNo
	}
	return code, err
}

func (s *Service) writeLevel(ctx context.Context, tx *sql.Tx, agentID, kind, from, to string, by *string, reason string, evidence map[string]any) error {
	// تحديث أول ثم إضافة (مو ON CONFLICT: حارس الإضافة يقارن بـ«مطفي» فيرفض نزول النظام)
	res, err := tx.ExecContext(ctx, `UPDATE agent_levels SET level = $3, changed_by = $4, changed_at = $5, reason = $6 WHERE agent_id::text = $1 AND kind = $2`,
		agentID, kind, to, by, s.now(), reason)
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO agent_levels (agent_id, kind, level, changed_by, changed_at, reason) VALUES ($1, $2, $3, $4, $5, $6)`,
				agentID, kind, to, by, s.now(), reason)
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "بإيد المالك") {
			return uerr{Msg: "الترقية بإيد المالك بس"}
		}
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO agent_level_history (agent_id, kind, from_level, to_level, changed_by, reason, evidence, at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		agentID, kind, from, to, by, reason, jsonOf(evidence), s.now())
	return err
}

// RequestPromotion الوكيل (أو النظام لما يوصل البوابة) يطلب ترقية — تنتظر المالك. وحدة مفتوحة لكل نوع.
func (s *Service) RequestPromotion(ctx context.Context, agentID, kind, to, why string) (string, error) {
	k, ok := KindByCode(kind)
	if !ok {
		return "", errNo
	}
	if k.Forbidden() != "" {
		return "", uerr{Msg: "«" + k.LabelAr + "» ممنوع على الوكلاء بالكود — ماكو ترقية"}
	}
	if to != "read" && to != "suggest" && to != "auto" {
		return "", uerr{Msg: "الدرجة المطلوبة: يشوف بس، يقترح، أو ينفّذ لحاله"}
	}
	why = strings.TrimSpace(why)
	var id string
	err := s.DB.QueryRowContext(ctx, `INSERT INTO agent_requests (agent_id, kind, title, details, action_kind, to_level, created_at)
		VALUES ($1, 'promotion', $2, NULLIF($3, ''), $4, $5, $6) ON CONFLICT (agent_id, action_kind) WHERE kind = 'promotion' AND status = 'new' DO NOTHING RETURNING id`,
		agentID, "ترقية «"+k.LabelAr+"» لـ«"+LevelAr[to]+"»", why, kind, to, s.now()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "اكو طلب ترقية مفتوح لنفس النوع"}
	}
	return id, err
}

// RecordOutcome نتيجة اقتراح الوكيل (من الموافقات بالمرحلة ٣): قبول أو رفض — للبوابة والنزول التلقائي.
func (s *Service) RecordOutcome(ctx context.Context, agentID, kind, ref, outcome, decidedBy, note string) error {
	if outcome != "accepted" && outcome != "rejected" {
		return uerr{Msg: "النتيجة: قبول أو رفض"}
	}
	if _, ok := KindByCode(kind); !ok {
		return errNo
	}
	// القبول يحسب للبوابة (طريق «ينفّذ لحاله»)، فلازم يكون بإيد بشر: موظف فعّال، مو وكيل ولا الوكيل نفسه
	// (مراجعة الهجوم 12-07: وكيل يقبل اقتراحاته يعبّي البوابة لحاله). الرفض يقبل النظام (فاضي).
	if outcome == "accepted" || decidedBy != "" {
		var human bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, decidedBy).Scan(&human); err != nil {
			return err
		}
		if !human || decidedBy == agentID {
			return uerr{Msg: "القرار على اقتراح الوكيل لازم بإيد موظف"}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_outcomes (agent_id, kind, outcome, ref, decided_by, note, at) VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, NULLIF($6, ''), $7)
		ON CONFLICT DO NOTHING`, agentID, kind, outcome, ref, decidedBy, note, s.now()); err != nil {
		return err
	}
	if outcome == "rejected" {
		if err := s.maybeDemote(ctx, tx, agentID, kind); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// maybeDemote النزول التلقائي (AI-PORT ٤.٣): demote_after رفض/تراجع بالنافذة لنوع «ينفّذ لحاله» ← يرجع «يقترح» ويتبلّغ المالك.
func (s *Service) maybeDemote(ctx context.Context, tx *sql.Tx, agentID, kind string) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:level:' || $1 || ':' || $2))`, agentID, kind); err != nil {
		return err
	}
	var level string
	err := tx.QueryRowContext(ctx, `SELECT level FROM agent_levels WHERE agent_id::text = $1 AND kind = $2 FOR UPDATE`, agentID, kind).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && level != "auto") {
		return nil
	}
	if err != nil {
		return err
	}
	var bad, limit int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM agent_outcomes WHERE agent_id::text = $1 AND kind = $2 AND outcome IN ('rejected','undone') AND at > $3), demote_after FROM agent_config`,
		agentID, kind, s.now().Add(-Window)).Scan(&bad, &limit); err != nil {
		return err
	}
	if bad < limit {
		return nil
	}
	reason := fmt.Sprintf("نزول تلقائي: %d رفض/تراجع بآخر 30 يوم", bad)
	if err := s.writeLevel(ctx, tx, agentID, kind, "auto", "suggest", nil, reason, map[string]any{"bad": bad, "limit": limit}); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: ActPromote, TargetType: "agent", TargetID: agentID,
		Changes: map[string]any{"kind": kind, "from": "auto", "to": "suggest"}, Reason: reason}); err != nil {
		return err
	}
	var name string
	if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM agent_profiles WHERE account_id::text = $1`, agentID).Scan(&name); err != nil {
		return err
	}
	k, _ := KindByCode(kind)
	return notifyOwners(ctx, tx, fmt.Sprintf("⬇️ %s نزل «يقترح» بـ«%s» — %d رفض/تراجع بشهر", name, k.LabelAr, bad), "agents:demote:"+agentID+":"+kind+":"+clock.Format(s.today()), true)
}

// ═══ الأفعال ═══

// Decision شنو يسوي الوكيل بهالنوع هسه: auto (ينفّذ) · suggest (يفتح طلب موافقة) · refused (ويا السبب).
type Decision struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
}

// Decide القرار من الأقفال بالترتيب: الكل موقوف ← الوكيل موقوف ← ممنوع بالكود ← الدرجة ← حد اليوم ← منحة المحرك.
func (s *Service) Decide(ctx context.Context, agentID, kind string) (Decision, error) {
	k, ok := KindByCode(kind)
	if !ok {
		return Decision{Mode: "refused", Reason: "unknown_kind"}, nil
	}
	c, err := s.Config(ctx)
	if err != nil {
		return Decision{}, err
	}
	if c.Stopped {
		return Decision{Mode: "refused", Reason: "all_stopped"}, nil
	}
	var stopped bool
	if err := s.DB.QueryRowContext(ctx, `SELECT stopped FROM agent_profiles WHERE account_id::text = $1`, agentID).Scan(&stopped); errors.Is(err, sql.ErrNoRows) {
		return Decision{}, errNo
	} else if err != nil {
		return Decision{}, err
	}
	if stopped {
		return Decision{Mode: "refused", Reason: "stopped"}, nil
	}
	if why := k.Forbidden(); why != "" {
		return Decision{Mode: "refused", Reason: "forbidden:" + why}, nil
	}
	l, err := s.level(ctx, agentID, kind)
	if err != nil {
		return Decision{}, err
	}
	switch l.Level {
	case "off", "read":
		return Decision{Mode: "refused", Reason: "level:" + l.Level}, nil
	case "suggest":
		return Decision{Mode: "suggest"}, nil
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM agent_actions WHERE agent_id::text = $1 AND kind = $2 AND mode = 'auto' AND created_at >= $3`,
		agentID, kind, s.today().Add(-3*time.Hour)).Scan(&n); err != nil { // بداية يوم بغداد = 21:00 UTC أمس
		return Decision{}, err
	}
	if n >= c.AutoPerDay {
		return Decision{Mode: "suggest", Reason: "daily_limit"}, nil
	}
	if k.Action != "" {
		if s.Eng == nil { // بلا محرك ماكو منحة تنفحص = ماكو تنفيذ
			return Decision{Mode: "refused", Reason: "engine:none"}, nil
		}
		if d := s.Eng.Authorize(ctx, core.Actor{Kind: core.Agent, ID: agentID}, k.Action, nil); !d.Allow {
			return Decision{Mode: "refused", Reason: "engine:" + d.Reason}, nil
		}
	}
	return Decision{Mode: "auto"}, nil
}

type ActIn struct {
	Kind       string
	TargetType string
	TargetID   string
	Summary    string
	Why        map[string]any // الدليل: أرقام وروابط سجلات — إجباري
}

// Act الطريق الوحيد لفعل وكيل: يقرر (Decide)، والتلقائي ينفّذ run **باسم الوكيل** (نفس الخدمات والمحرك)،
// والاقتراح يرجع suggest (المتصل يفتح طلب بالموافقات — المرحلة ٣)، وكلشي ينكتب بالسجل ويا «ليش؟».
func (s *Service) Act(ctx context.Context, agentID string, in ActIn, run func(ctx context.Context, as core.Actor) error) (Decision, string, error) {
	if len(in.Why) == 0 {
		return Decision{}, "", uerr{Msg: "«ليش؟» إجباري: الدليل"}
	}
	in.Summary = strings.TrimSpace(in.Summary)
	if n := utf8.RuneCountInString(in.Summary); n < 3 || n > 300 {
		return Decision{}, "", uerr{Msg: "ملخص الفعل من 3 لـ300 حرف"}
	}
	// قفل لكل وكيل × نوع من القرار لحد ما ينكتب الفعل (مراجعة الهجوم 12-07): بلاه فعلين سوا يشوفون
	// نفس العدد ويعبرون حد اليوم (auto_per_day) سوا.
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Decision{}, "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('agents:act:' || $1 || ':' || $2))`, agentID, in.Kind); err != nil {
		return Decision{}, "", err
	}
	// زر الإيقاف ما ينعبر بالنص (مراجعة الهجوم 12-07): FOR SHARE على سطر «الكل» وسطر الوكيل لحد ما يخلص
	// الفعل — الإيقاف اللي يجي هسه يستنى الفعل يخلص، والإيقاف الماشي هسه نستناه ونشوفه بـDecide.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent_config c, agent_profiles p WHERE p.account_id::text = $1 FOR SHARE`, agentID); err != nil {
		return Decision{}, "", err
	}
	d, err := s.Decide(ctx, agentID, in.Kind)
	if err != nil {
		return d, "", err
	}
	if d.Mode == "auto" && run != nil {
		if err := run(ctx, core.Actor{Kind: core.Agent, ID: agentID}); err != nil {
			d = Decision{Mode: "refused", Reason: "failed"}
		}
	}
	var refused any
	if d.Mode == "refused" {
		refused = d.Reason
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO agent_actions (agent_id, kind, mode, target_type, target_id, summary, why, refused, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, $7, $8, $9) RETURNING id`,
		agentID, kindOrUnknown(in.Kind), d.Mode, in.TargetType, in.TargetID, in.Summary, jsonOf(in.Why), refused, s.now()).Scan(&id); err != nil {
		return d, "", err
	}
	outcome := "ok"
	if d.Mode == "refused" {
		outcome = "denied"
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorKind: string(core.Agent), ActorID: agentID, Action: ActManage, TargetType: "agent_action", TargetID: id,
		Changes: map[string]any{"kind": in.Kind, "mode": d.Mode, "target": in.TargetType + ":" + in.TargetID}, Outcome: outcome, Reason: d.Reason}); err != nil {
		return d, "", err
	}
	return d, id, tx.Commit()
}

func kindOrUnknown(k string) string {
	if _, ok := KindByCode(k); ok {
		return k
	}
	return "unknown"
}

// Undo المالك يتراجع عن فعل تلقائي (بسبب): ينحسب «تراجع» للنزول التلقائي.
// شيل أثر الفعل نفسه يصير بهوك النوع لما ينبني أول فعل تلقائي حقيقي (المرحلة ٤).
func (s *Service) Undo(ctx context.Context, by core.Actor, actionID, reason string) error {
	if err := ownerOnly(by); err != nil {
		return err
	}
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var agentID, kind, mode string
	var undone *time.Time
	err = tx.QueryRowContext(ctx, `SELECT agent_id, kind, mode, undone_at FROM agent_actions WHERE id::text = $1 FOR UPDATE`, actionID).Scan(&agentID, &kind, &mode, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return errNo
	}
	if err != nil {
		return err
	}
	if mode != "auto" {
		return uerr{Msg: "التراجع بس عن فعل سوّاه الوكيل لحاله"}
	}
	if undone != nil {
		return uerr{Msg: "انرجع قبل"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_actions SET undone_at = $2, undone_by = $3, undo_reason = $4 WHERE id::text = $1`, actionID, s.now(), by.ID, reason); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_outcomes (agent_id, kind, outcome, ref, decided_by, note, at) VALUES ($1, $2, 'undone', $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
		agentID, kind, actionID, by.ID, reason, s.now()); err != nil {
		return err
	}
	if err := s.maybeDemote(ctx, tx, agentID, kind); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "agent_action", TargetID: actionID, Changes: map[string]any{"undone": true}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

type Action struct {
	ID         string         `json:"id"`
	Number     int64          `json:"number"`
	AgentID    string         `json:"agentId"`
	Agent      string         `json:"agent"`
	Color      string         `json:"color"`
	Kind       string         `json:"kind"`
	KindAr     string         `json:"kindAr"`
	Mode       string         `json:"mode"`
	Target     string         `json:"target"`
	Summary    string         `json:"summary"`
	Why        map[string]any `json:"why"`
	Refused    *string        `json:"refused"`
	UndoneAt   *time.Time     `json:"undoneAt"`
	UndoReason *string        `json:"undoReason"`
	CreatedAt  time.Time      `json:"createdAt"`
}

// Actions آخر أفعال الوكلاء (أو وكيل واحد).
func (s *Service) Actions(ctx context.Context, agentID string, limit int) ([]Action, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.number, a.agent_id, p.name_ar, p.color, a.kind, a.mode, COALESCE(a.target_type || ':' || a.target_id, ''), a.summary, a.why, a.refused, a.undone_at, a.undo_reason, a.created_at
		FROM agent_actions a JOIN agent_profiles p ON p.account_id = a.agent_id WHERE ($1 = '' OR a.agent_id::text = $1) ORDER BY a.created_at DESC, a.number DESC LIMIT $2`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Action{}
	for rows.Next() {
		var a Action
		var why []byte
		if err := rows.Scan(&a.ID, &a.Number, &a.AgentID, &a.Agent, &a.Color, &a.Kind, &a.Mode, &a.Target, &a.Summary, &why, &a.Refused, &a.UndoneAt, &a.UndoReason, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Why = unjson(why)
		if k, ok := KindByCode(a.Kind); ok {
			a.KindAr = k.LabelAr
		} else {
			a.KindAr = a.Kind
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type HistoryRow struct {
	Kind   string    `json:"kind"`
	KindAr string    `json:"kindAr"`
	From   *string   `json:"from"`
	To     string    `json:"to"`
	By     *string   `json:"by"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// History تاريخ درجات وكيل.
func (s *Service) History(ctx context.Context, agentID string) ([]HistoryRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT h.kind, h.from_level, h.to_level, a.display_name, h.reason, h.at FROM agent_level_history h
		LEFT JOIN accounts a ON a.id = h.changed_by WHERE h.agent_id::text = $1 ORDER BY h.at DESC, h.id DESC LIMIT 200`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRow{}
	for rows.Next() {
		var h HistoryRow
		if err := rows.Scan(&h.Kind, &h.From, &h.To, &h.By, &h.Reason, &h.At); err != nil {
			return nil, err
		}
		h.KindAr = h.Kind
		if k, ok := KindByCode(h.Kind); ok {
			h.KindAr = k.LabelAr
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

type DaySpend struct {
	Day     string  `json:"day"`
	AgentID string  `json:"agentId"`
	Agent   string  `json:"agent"`
	USD     float64 `json:"usd"`
	Calls   int     `json:"calls"`
	Refused int     `json:"refused"`
}

// Spend الصرف باليوم لكل وكيل (آخر days يوم).
func (s *Service) Spend(ctx context.Context, days int) ([]DaySpend, error) {
	if days <= 0 || days > 92 {
		days = 30
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT u.day, u.agent_id, p.name_ar, COALESCE(sum(u.usd), 0), count(*) FILTER (WHERE u.outcome IN ('ok','failed','pending')),
		count(*) FILTER (WHERE u.outcome LIKE 'refused%')
		FROM agent_usage u JOIN agent_profiles p ON p.account_id = u.agent_id WHERE u.day > $1 GROUP BY u.day, u.agent_id, p.name_ar ORDER BY u.day DESC, p.name_ar`,
		s.today().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DaySpend{}
	for rows.Next() {
		var d DaySpend
		var day time.Time
		if err := rows.Scan(&day, &d.AgentID, &d.Agent, &d.USD, &d.Calls, &d.Refused); err != nil {
			return nil, err
		}
		d.Day = clock.Format(day)
		out = append(out, d)
	}
	return out, rows.Err()
}
