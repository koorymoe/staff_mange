package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// ═══ كمال — السكرتير (AI-PORT م٢، قرار دازاي 12-10: «نبني السكرتير والماتركس قبل التحويل») ═══
//
// - يحچي وياه صاحب الفعل agents.kamal_chat (المالك والمدير — قرار دازاي 12-10)، وكل واحد محادثاته هو بس.
// - كمال **يقرا بس**: لقطة اليوم من القاعدة بنطاق اللي يسأل (حجوزات اليوم إذا عنده bookings.view، والموافقات اللي
//   تنتظره)، بلا زبائن بأسمائهم (البوابة تبدّلهم «زبون#n» — قرار دازاي: الموظفين بس)، بلا تلفونات ولا عناوين ولا رواتب.
// - كل طلب للمزوّد يمر بالبوابة (Ask): الإيقاف ← الخصوصية ← السقف. البوابة رفضت أو ماكو مزوّد = رد بالقواعد
//   (الدرجة ٠): لقطة اليوم نفسها، والنظام ما يوقف.
// - المحادثة ما تنحذف: «تسكير» بسبب.

var ActKamal = core.Define(core.ActionDef{Code: "agents.kamal_chat", LabelAr: "يحچي ويا كمال (السكرتير): يسأله عن اليوم والحجوزات والموافقات — محادثاته هو بس",
	Kinds: []core.Kind{core.Staff}, Unscoped: "محادثة شخصية: كل واحد محادثاته، واللقطة بصلاحياته هو"})

func init() {
	// ⚠️ لناروتو: رقم 113 جديد (12-10). محادثات كمال (السكرتير).
	db.Register(db.Migration{Version: 113, App: "agents", Name: "kamal_chats", SQL: `
CREATE TABLE kamal_conversations (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id     uuid NOT NULL REFERENCES accounts(id),
	title          text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 80),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text CHECK (reason IS NULL OR length(btrim(reason)) >= 3),
	created_at     timestamptz NOT NULL DEFAULT now(),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	CHECK (active = (deactivated_at IS NULL) AND active = (deactivated_by IS NULL) AND active = (reason IS NULL))
);
CREATE INDEX kamal_conversations_mine ON kamal_conversations (account_id, updated_at DESC) WHERE active;
CREATE TABLE kamal_messages (
	id              bigserial PRIMARY KEY,
	conversation_id uuid NOT NULL REFERENCES kamal_conversations(id),
	role            text NOT NULL CHECK (role IN ('user','assistant')),
	text            text NOT NULL CHECK (length(text) BETWEEN 1 AND 8000),
	source          text NOT NULL DEFAULT 'user' CHECK (source IN ('user','ai','rules')),
	usd             numeric(10,6) NOT NULL DEFAULT 0 CHECK (usd >= 0),
	created_at      timestamptz NOT NULL DEFAULT now(),
	CHECK ((role = 'user') = (source = 'user'))
);
CREATE INDEX kamal_messages_conv ON kamal_messages (conversation_id, id);
CREATE FUNCTION kamal_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'agents: ماكو حذف — المحادثة تتسكّر بسبب'; END $$;
CREATE TRIGGER kamal_conv_no_delete BEFORE DELETE ON kamal_conversations FOR EACH ROW EXECUTE FUNCTION kamal_no_delete();
CREATE FUNCTION kamal_msg_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'agents: رسائل كمال تنضاف بس'; END $$;
CREATE TRIGGER kamal_msg_append_only BEFORE UPDATE OR DELETE ON kamal_messages FOR EACH ROW EXECUTE FUNCTION kamal_msg_append_only();
`})
}

type KamalConv struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Messages  int       `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type KamalMsg struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"at"`
}

type KamalReply struct {
	ConversationID string   `json:"conversationId"`
	MessageID      int64    `json:"messageId"`
	Reply          string   `json:"reply"`
	Source         string   `json:"source"` // ai · rules
	Note           string   `json:"note,omitempty"`
	Lines          []string `json:"lines"`
}

// ═══ اللقطة (عيون كمال) — بنطاق اللي يسأل ═══

type Snapshot struct {
	Greeting string   `json:"greeting"`
	Lines    []string `json:"lines"`
}

var bkStatusAr = map[string]string{"new": "جديد", "waiting": "بانتظار الزبون", "confirmed": "مثبّت", "in_progress": "بالشغل", "done": "منجز", "closed": "مسكّر", "cancelled": "ملغي"}

func (s *Service) allowed(ctx context.Context, by core.Actor, code core.Action) bool {
	if by.IsOwner {
		return true
	}
	if s.Eng == nil {
		return false
	}
	return s.Eng.Authorize(ctx, by, code, nil).Allow
}

// KamalSnapshot لقطة اليوم: الموافقات اللي تنتظره، وحجوزات اليوم (إذا يشوف الحجوزات) بلا زبائن ولا تلفونات.
func (s *Service) KamalSnapshot(ctx context.Context, by core.Actor) (Snapshot, error) {
	now := s.now()
	day := clock.Day(now)
	var name string
	_ = s.DB.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id = $1`, by.ID).Scan(&name)
	greet := "صباح الخير"
	if h := now.In(clock.Baghdad).Hour(); h >= 12 {
		greet = "مساء الخير"
	}
	out := Snapshot{Greeting: strings.TrimSpace(greet + " " + firstWord(name)), Lines: []string{"اليوم " + clock.Format(day)}}

	// الموافقات اللي تنتظره (نفس شرط صندوق المهام بالمحرك)
	ownerOr := ""
	if by.IsOwner {
		ownerOr = ` OR r.step_position IS NULL`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.title FROM workflow_requests r WHERE r.status = 'pending' AND r.requested_by <> $1 AND (r.step_position IN (
		SELECT position_id FROM org_effective_assignments($2) WHERE account_id = $1)`+ownerOr+`) ORDER BY r.created_at LIMIT 15`, by.ID, day)
	if err != nil {
		return out, err
	}
	var waits []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return out, err
		}
		waits = append(waits, t)
	}
	rows.Close()
	if len(waits) == 0 {
		out.Lines = append(out.Lines, "ماكو موافقات تنتظرك")
	} else {
		out.Lines = append(out.Lines, fmt.Sprintf("موافقات تنتظرك: %d", len(waits)))
		for _, w := range waits {
			out.Lines = append(out.Lines, "  • "+w)
		}
	}

	// حجوزات اليوم — لصاحب bookings.view بس
	if s.allowed(ctx, by, "bookings.view") {
		rows, err := s.DB.QueryContext(ctx, `SELECT b.code, b.status, COALESCE(b.shift, ''), COALESCE(l.display_name, '')
			FROM bookings b LEFT JOIN booking_crew c ON c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL LEFT JOIN accounts l ON l.id = c.account_id
			WHERE b.appointment = $1 ORDER BY b.status, b.code LIMIT 40`, day)
		if err != nil {
			return out, err
		}
		counts := map[string]int{}
		var list []string
		for rows.Next() {
			var code, st, shift, leader string
			if err := rows.Scan(&code, &st, &shift, &leader); err != nil {
				rows.Close()
				return out, err
			}
			counts[st]++
			l := code + " · " + bkStatusAr[st]
			if shift == "morning" {
				l += " · صباحي"
			} else if shift == "evening" {
				l += " · مسائي"
			}
			if leader != "" {
				l += " · الليدر " + leader
			} else if st != "cancelled" {
				l += " · بلا ليدر"
			}
			list = append(list, "  • "+l)
		}
		rows.Close()
		if len(list) == 0 {
			out.Lines = append(out.Lines, "ماكو حجوزات بموعد اليوم")
		} else {
			parts := []string{}
			for _, st := range []string{"new", "waiting", "confirmed", "in_progress", "done", "closed", "cancelled"} {
				if counts[st] > 0 {
					parts = append(parts, fmt.Sprintf("%s %d", bkStatusAr[st], counts[st]))
				}
			}
			out.Lines = append(out.Lines, fmt.Sprintf("حجوزات اليوم %d: %s", len(list), strings.Join(parts, "، ")))
			out.Lines = append(out.Lines, list...)
		}
		var late int
		_ = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM bookings WHERE appointment < $1 AND status IN ('confirmed','in_progress')`, day).Scan(&late)
		if late > 0 {
			out.Lines = append(out.Lines, fmt.Sprintf("حجوزات موعدها فات وبعدها ما خلصت: %d", late))
		}
	}
	return out, nil
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// ═══ المحادثات ═══

func (s *Service) KamalConversations(ctx context.Context, by core.Actor) ([]KamalConv, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.title, (SELECT count(*) FROM kamal_messages m WHERE m.conversation_id = c.id), c.created_at, c.updated_at
		FROM kamal_conversations c WHERE c.account_id = $1 AND c.active ORDER BY c.updated_at DESC LIMIT 100`, by.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KamalConv{}
	for rows.Next() {
		var c KamalConv
		if err := rows.Scan(&c.ID, &c.Title, &c.Messages, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) KamalNewConversation(ctx context.Context, by core.Actor, title string) (KamalConv, error) {
	title = strings.TrimSpace(httpx.CleanName(title))
	if title == "" {
		title = "محادثة " + clock.Format(clock.Day(s.now()))
	}
	if utf8.RuneCountInString(title) > 80 {
		return KamalConv{}, uerr{Msg: "العنوان طويل (80 حرف)"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return KamalConv{}, err
	}
	defer tx.Rollback()
	var c KamalConv
	if err := tx.QueryRowContext(ctx, `INSERT INTO kamal_conversations (account_id, title) VALUES ($1, $2) RETURNING id, title, created_at, updated_at`, by.ID, title).
		Scan(&c.ID, &c.Title, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return c, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActKamal, TargetType: "kamal_conversation", TargetID: c.ID, Changes: map[string]any{"opened": true}})); err != nil {
		return c, err
	}
	return c, tx.Commit()
}

// mine يقفل محادثة فعالة لصاحبها؛ غيرها = 404.
func mineConv(ctx context.Context, tx *sql.Tx, by core.Actor, id string) error {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT true FROM kamal_conversations WHERE id::text = $1 AND account_id = $2 AND active FOR UPDATE`, id, by.ID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "المحادثة مو موجودة"}
	}
	return err
}

func (s *Service) KamalRename(ctx context.Context, by core.Actor, id, title string) error {
	title = strings.TrimSpace(httpx.CleanName(title))
	if title == "" || utf8.RuneCountInString(title) > 80 {
		return uerr{Msg: "العنوان من حرف لـ80"}
	}
	return s.kamalTx(ctx, by, id, map[string]any{"title": title}, `UPDATE kamal_conversations SET title = $2, updated_at = now() WHERE id::text = $1`, title)
}

func (s *Service) KamalClose(ctx context.Context, by core.Actor, id, reason string) error {
	r, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.kamalTx(ctx, by, id, map[string]any{"closed": r}, `UPDATE kamal_conversations SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id::text = $1`, by.ID, r)
}

func (s *Service) kamalTx(ctx context.Context, by core.Actor, id string, changes map[string]any, q string, args ...any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := mineConv(ctx, tx, by, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, q, append([]any{id}, args...)...); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActKamal, TargetType: "kamal_conversation", TargetID: id, Changes: changes})); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) KamalHistory(ctx context.Context, by core.Actor, id string, limit int) ([]KamalMsg, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM kamal_conversations WHERE id::text = $1 AND account_id = $2 AND active)`, id, by.ID).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, httpx.NotFound{Msg: "المحادثة مو موجودة"}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, role, text, source, created_at FROM (SELECT * FROM kamal_messages WHERE conversation_id::text = $1 ORDER BY id DESC LIMIT $2) x ORDER BY id`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KamalMsg{}
	for rows.Next() {
		var m KamalMsg
		if err := rows.Scan(&m.ID, &m.Role, &m.Text, &m.Source, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) addMsg(ctx context.Context, by core.Actor, conv, role, text, source string, usd float64) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := mineConv(ctx, tx, by, conv); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO kamal_messages (conversation_id, role, text, source, usd) VALUES ($1, $2, $3, $4, $5) RETURNING id`, conv, role, text, source, usd).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE kamal_conversations SET updated_at = now() WHERE id = $1`, conv); err != nil {
		return 0, err
	}
	// التدقيق بلا نص الرسالة (منو ووين بس)
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActKamal, TargetType: "kamal_conversation", TargetID: conv, Changes: map[string]any{"message": id, "role": role, "source": source}})); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

const kamalSystem = `إنت «كمال»، سكرتير شركة الأماني (تنصيب كاميرات وجي بي اس وشبكات وطاقة شمسية بالعراق).
تحچي باللهجة العراقية، قصير وواضح، وبالأرقام اللي بالمعطيات بس.
عندك لقطة اليوم من النظام (تحت). إذا السؤال يحتاج شي مو باللقطة، گول بصراحة «ما عندي هالمعلومة بالنظام هسه» — لا تخمّن ولا تخترع أرقام أو أسماء.
ما تنفّذ شي بنفسك: إذا انطلب منك فعل، گول شنو الخطوة وبيا شاشة تنسوى.
الرواتب والصور وأرقام التلفونات والعناوين ما تشوفها ولا تسأل عنها.`

// KamalMessage يحفظ السؤال، يسأل كمال عبر البوابة، ويحفظ الرد. البوابة رفضت أو ماكو مزوّد = رد بالقواعد (اللقطة).
func (s *Service) KamalMessage(ctx context.Context, by core.Actor, conv, text string) (KamalReply, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		return KamalReply{}, uerr{Msg: "الرسالة من حرف لـ2000"}
	}
	if conv == "" {
		l, err := s.KamalConversations(ctx, by)
		if err != nil {
			return KamalReply{}, err
		}
		if len(l) > 0 {
			conv = l[0].ID
		} else {
			c, err := s.KamalNewConversation(ctx, by, "")
			if err != nil {
				return KamalReply{}, err
			}
			conv = c.ID
		}
	}
	hist, err := s.KamalHistory(ctx, by, conv, 12)
	if err != nil {
		return KamalReply{}, err
	}
	if _, err := s.addMsg(ctx, by, conv, "user", text, "user", 0); err != nil {
		return KamalReply{}, err
	}
	snap, err := s.KamalSnapshot(ctx, by)
	if err != nil {
		return KamalReply{}, err
	}
	out := KamalReply{ConversationID: conv, Lines: snap.Lines}
	var reply, source, note string
	var usd float64
	kamal, err := s.AgentID(ctx, KamalCode)
	switch {
	case errors.Is(err, errNo):
		note = "كمال بعده ما انفتح — من «🧠 الذكاء» جهّز الفريق وشغّله"
	case err != nil:
		return out, err
	default:
		system := kamalSystem
		if lessons, err := s.ActiveLessons(ctx, kamal); err == nil && len(lessons) > 0 {
			system += "\n\nدروس من المالك:\n- " + strings.Join(lessons, "\n- ")
		}
		var b strings.Builder
		b.WriteString("لقطة اليوم:\n" + strings.Join(snap.Lines, "\n") + "\n\n")
		if len(hist) > 0 {
			b.WriteString("آخر المحادثة:\n")
			for _, m := range hist {
				who := "المدير"
				if m.Role == "assistant" {
					who = "كمال"
				}
				b.WriteString(who + ": " + m.Text + "\n")
			}
			b.WriteString("\n")
		}
		b.WriteString("السؤال: " + text)
		ans, err := s.Ask(ctx, kamal, Input{Purpose: "kamal_chat", System: system, Ask: b.String(), MaxOut: 900})
		var pe ErrPrivacy
		var be ErrBudget
		switch {
		case err == nil && strings.TrimSpace(ans.Text) != "":
			reply, source, usd = strings.TrimSpace(ans.Text), "ai", ans.USD
		case errors.Is(err, ErrStopped):
			note = "كمال موقوف هسه"
		case errors.As(err, &pe):
			note = "ما أگدر أرسل هالسؤال للذكاء (" + pe.Why + ")"
		case errors.As(err, &be):
			note = "خلص سقف الصرف لليوم"
		case err != nil:
			note = "الذكاء مو متوفر هسه"
		}
	}
	if reply == "" {
		source = "rules"
		reply = note + " — هاي لقطة اليوم من النظام:\n" + strings.Join(snap.Lines, "\n")
	}
	if utf8.RuneCountInString(reply) > 8000 {
		reply = string([]rune(reply)[:8000])
	}
	id, err := s.addMsg(ctx, by, conv, "assistant", reply, source, usd)
	if err != nil {
		return out, err
	}
	out.MessageID, out.Reply, out.Source, out.Note = id, reply, source, note
	return out, nil
}
