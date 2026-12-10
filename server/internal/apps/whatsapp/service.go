// Package whatsapp — محادثات واتساب الشركة (نقل «محادثات الواتساب» القديمة 12-10).
// الوارد يجي من Meta بالـwebhook (موقّع)، والموظف المخوّل يستلم المحادثة ويرد ويسكّرها.
// الرد الآلي بالذكاء (الوكلاء) مو هنا — ينضاف بعدين عن طريق agents وبوابة الخصوصية.
package whatsapp

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/customers"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB *sql.DB
	WA *Client
}

func New(db *sql.DB, wa *Client) *Service { return &Service{DB: db, WA: wa} }

type uerr = httpx.UserError

// Window نافذة Meta للرد الحر بعد آخر رسالة من الزبون.
const Window = 24 * time.Hour

type Conversation struct {
	ID           string     `json:"id"`
	WaPhone      string     `json:"waPhone"`
	Phone        *string    `json:"phone"`
	ProfileName  *string    `json:"profileName"`
	CustomerID   *string    `json:"customerId"`
	CustomerName *string    `json:"customerName"`
	CustomerCode *string    `json:"customerCode"`
	Status       string     `json:"status"`
	TakenBy      *string    `json:"takenBy"`
	TakenByName  *string    `json:"takenByName"`
	Mine         bool       `json:"mine"`
	LastInAt     *time.Time `json:"lastInAt"`
	LastAt       time.Time  `json:"lastAt"`
	LastText     string     `json:"lastText"`
	LastDir      string     `json:"lastDir"`
	WaitingReply bool       `json:"waitingReply"` // آخر رسالة من الزبون
	CanReply     bool       `json:"canReply"`     // داخل ٢٤ ساعة
}

type Message struct {
	ID        int64     `json:"id"`
	Direction string    `json:"direction"`
	Kind      string    `json:"kind"`
	Body      string    `json:"body"`
	SentBy    *string   `json:"sentBy"`
	At        time.Time `json:"at"`
}

const convSelect = `SELECT c.id, c.wa_phone, c.phone, c.profile_name, cu.id, cu.name, cu.code, c.status, c.taken_by, ta.display_name, c.last_in_at, c.last_at,
	COALESCE(m.body, ''), COALESCE(m.direction, '')
	FROM wa_conversations c
	LEFT JOIN customers cu ON cu.phone = c.phone AND cu.merged_into IS NULL
	LEFT JOIN accounts ta ON ta.id = c.taken_by
	LEFT JOIN LATERAL (SELECT body, direction FROM wa_messages WHERE conversation_id = c.id ORDER BY at DESC, id DESC LIMIT 1) m ON true`

func scanConv(sc interface{ Scan(...any) error }, me string) (Conversation, error) {
	var c Conversation
	err := sc.Scan(&c.ID, &c.WaPhone, &c.Phone, &c.ProfileName, &c.CustomerID, &c.CustomerName, &c.CustomerCode, &c.Status, &c.TakenBy, &c.TakenByName, &c.LastInAt, &c.LastAt, &c.LastText, &c.LastDir)
	c.Mine = c.TakenBy != nil && *c.TakenBy == me
	c.WaitingReply = c.LastDir == "in" && c.Status != "closed"
	c.CanReply = c.LastInAt != nil && time.Since(*c.LastInAt) < Window
	return c, err
}

// List المحادثات: status فاضي = المفتوحة (new + human)، all = الكل. q يدور بالرقم والاسم.
func (s *Service) List(ctx context.Context, me, status, q string) ([]Conversation, error) {
	where := []string{}
	args := []any{}
	switch status {
	case "", "open":
		where = append(where, "c.status <> 'closed'")
	case "new", "human", "closed":
		args = append(args, status)
		where = append(where, "c.status = $1")
	case "mine":
		args = append(args, me)
		where = append(where, "c.taken_by::text = $1")
	case "all":
	default:
		return nil, uerr{Msg: "حالة مو معروفة"}
	}
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+q+"%")
		n := "$" + itoa(len(args))
		where = append(where, "(c.wa_phone LIKE "+n+" OR c.phone LIKE "+n+" OR c.profile_name ILIKE "+n+" OR cu.name ILIKE "+n+")")
	}
	sqlq := convSelect
	if len(where) > 0 {
		sqlq += " WHERE " + strings.Join(where, " AND ")
	}
	rows, err := s.DB.QueryContext(ctx, sqlq+" ORDER BY (c.status = 'new') DESC, c.last_at DESC LIMIT 200", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conversation{}
	for rows.Next() {
		c, err := scanConv(rows, me)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func itoa(n int) string { return strconv.Itoa(n) }

type Detail struct {
	Conversation Conversation `json:"conversation"`
	Messages     []Message    `json:"messages"`
	Connected    bool         `json:"connected"`
}

func (s *Service) Get(ctx context.Context, me, id string) (Detail, error) {
	var d Detail
	c, err := scanConv(s.DB.QueryRowContext(ctx, convSelect+" WHERE c.id::text = $1", id), me)
	if errors.Is(err, sql.ErrNoRows) {
		return d, httpx.NotFound{Msg: "المحادثة مو موجودة"}
	}
	if err != nil {
		return d, err
	}
	d.Conversation, d.Connected = c, s.WA.On()
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.direction, m.kind, m.body, a.display_name, m.at FROM wa_messages m
		LEFT JOIN accounts a ON a.id = m.sent_by WHERE m.conversation_id = $1 ORDER BY m.at, m.id LIMIT 500`, c.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Messages = []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Direction, &m.Kind, &m.Body, &m.SentBy, &m.At); err != nil {
			return d, err
		}
		d.Messages = append(d.Messages, m)
	}
	return d, rows.Err()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

type lockRow struct {
	status  string
	takenBy *string
	waPhone string
	lastIn  *time.Time
}

func lock(ctx context.Context, tx *sql.Tx, id string) (lockRow, error) {
	var l lockRow
	err := tx.QueryRowContext(ctx, `SELECT status, taken_by, wa_phone, last_in_at FROM wa_conversations WHERE id::text = $1 FOR UPDATE`, id).Scan(&l.status, &l.takenBy, &l.waPhone, &l.lastIn)
	if errors.Is(err, sql.ErrNoRows) {
		return l, httpx.NotFound{Msg: "المحادثة مو موجودة"}
	}
	return l, err
}

func rec(ctx context.Context, tx *sql.Tx, a core.Actor, id string, ch map[string]any) error {
	return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActChats, TargetType: "wa_conversation", TargetID: id, Changes: ch}))
}

// Takeover الموظف يستلم المحادثة. اللي ماسكها غيره = لازم يفلتها هو أول.
func (s *Service) Takeover(ctx context.Context, a core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		l, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if l.status == "human" {
			if *l.takenBy == a.ID {
				return nil
			}
			return uerr{Msg: "المحادثة ماسكها موظف ثاني — لازم يفلتها هو أول"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wa_conversations SET status = 'human', taken_by = $2, taken_at = now(), closed_by = NULL, closed_at = NULL WHERE id = $1`, id, a.ID); err != nil {
			return err
		}
		return rec(ctx, tx, a, id, map[string]any{"status": "human", "from": l.status})
	})
}

// Release يفلت المحادثة (ترجع «جديدة» لغيره). بس اللي ماسكها.
func (s *Service) Release(ctx context.Context, a core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		l, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if l.status != "human" || *l.takenBy != a.ID {
			return uerr{Msg: "المحادثة مو بإيدك"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wa_conversations SET status = 'new', taken_by = NULL, taken_at = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		return rec(ctx, tx, a, id, map[string]any{"status": "new", "released": true})
	})
}

// Close يسكّر المحادثة. الماسوكة بس اللي ماسكها يسكّرها.
func (s *Service) Close(ctx context.Context, a core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		l, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if l.status == "closed" {
			return nil
		}
		if l.status == "human" && *l.takenBy != a.ID {
			return uerr{Msg: "المحادثة ماسكها موظف ثاني — هو يسكّرها"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wa_conversations SET status = 'closed', taken_by = NULL, taken_at = NULL, closed_by = $2, closed_at = now() WHERE id = $1`, id, a.ID); err != nil {
			return err
		}
		return rec(ctx, tx, a, id, map[string]any{"status": "closed", "from": l.status})
	})
}

// Send رد الموظف: المحادثة لازم بإيده، وداخل ٢٤ ساعة من آخر رسالة للزبون، والواتساب مربوط.
// الإرسال لـMeta يصير أول، وإذا نجح تنكتب الرسالة ويا التدقيق بنفس المعاملة (والقفل ماسك المحادثة).
func (s *Service) Send(ctx context.Context, a core.Actor, id, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return uerr{Msg: "اكتب الرد"}
	}
	if utf8.RuneCountInString(text) > 4096 {
		return uerr{Msg: "الرد أطول من 4096 حرف"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		l, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if l.status != "human" || *l.takenBy != a.ID {
			return uerr{Msg: "استلم المحادثة أول حتى ترد"}
		}
		if l.lastIn == nil || time.Since(*l.lastIn) >= Window {
			return uerr{Msg: "فاتت ٢٤ ساعة على آخر رسالة من الزبون — واتساب ما يقبل رد حر، لازم قالب موافق عليه من Meta"}
		}
		if !s.WA.On() {
			return uerr{Msg: ErrOff.Error()}
		}
		metaID, err := s.WA.SendText(ctx, l.waPhone, text)
		if err != nil {
			return uerr{Msg: err.Error()}
		}
		var mid int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO wa_messages (conversation_id, direction, kind, body, meta_id, sent_by) VALUES ($1,'out','text',$2,NULLIF($3,''),$4) RETURNING id`,
			id, text, metaID, a.ID).Scan(&mid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wa_conversations SET last_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActChats, TargetType: "wa_conversation", TargetID: id, Changes: map[string]any{"sent": mid}}))
	})
}

// Receive يخزّن الوارد من Meta (بعد ما المعالج تأكد من التوقيع). نفس الرسالة مرتين = مرة وحدة.
func (s *Service) Receive(ctx context.Context, ins []Inbound) error {
	for _, in := range ins {
		if !validWa(in.From) {
			continue
		}
		var phone *string
		if p := customers.NormalizePhone(in.From); p != "" {
			phone = &p
		}
		name := strings.TrimSpace(in.Name)
		if utf8.RuneCountInString(name) > 120 {
			name = string([]rune(name)[:120])
		}
		body := in.Text
		if utf8.RuneCountInString(body) > 4096 {
			body = string([]rune(body)[:4096])
		}
		err := s.tx(ctx, func(tx *sql.Tx) error {
			var id string
			if err := tx.QueryRowContext(ctx, `INSERT INTO wa_conversations (wa_phone, phone, profile_name, last_in_at, last_at) VALUES ($1,$2,NULLIF($3,''),$4,$4)
				ON CONFLICT (wa_phone) DO UPDATE SET profile_name = COALESCE(EXCLUDED.profile_name, wa_conversations.profile_name),
					last_in_at = GREATEST(wa_conversations.last_in_at, EXCLUDED.last_in_at), last_at = GREATEST(wa_conversations.last_at, EXCLUDED.last_at),
					status = CASE WHEN wa_conversations.status = 'closed' THEN 'new' ELSE wa_conversations.status END,
					closed_by = CASE WHEN wa_conversations.status = 'closed' THEN NULL ELSE wa_conversations.closed_by END,
					closed_at = CASE WHEN wa_conversations.status = 'closed' THEN NULL ELSE wa_conversations.closed_at END
				RETURNING id`, in.From, phone, name, in.At).Scan(&id); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO wa_messages (conversation_id, direction, kind, body, meta_id, at) VALUES ($1,'in',$2,$3,NULLIF($4,''),$5) ON CONFLICT (meta_id) DO NOTHING`,
				id, in.Kind, body, in.MetaID, in.At)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func validWa(p string) bool {
	if len(p) < 8 || len(p) > 15 {
		return false
	}
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
