// Package training — «الماتشينغ» (rules/TRAINING.md — مسودة ت٦١ على قرار دازاي 11-12):
// «اسم الموظف والأشياء اللي يحتاج يتدرب عليها». مصدرين: مشكلة بحجز (إلزامي، 7 أيام، ما ينلغي) واقتراح يدوي.
// وحدة التدريب تبدي التدريب، ولما يخلص تكتب التقرير وتقيّم الموظف 1–5 — والتقرير يوصل للمالك.
package training

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// MandatoryDue ١.١ الإلزامي يخلص خلال 7 أيام من فتحه.
const MandatoryDue = 7 * 24 * time.Hour

// BadStars ١.١ تقييم الليدر اللي ينحسب مشكلة (بعد ما ينأكد).
const BadStars = 2

// dontKnow ١.١ كلمات الليدر اللي تعني «ما يعرف» — وحدة منهن = إلزامي حتى لو النجوم عالية (القديم).
var dontKnow = []string{"ما يعرف", "مايعرف", "ميعرف", "ما يفتهم", "مايفتهم", "ما يفهم", "يحتاج تدريب", "يحتاج يتدرب", "ما عنده خبرة", "ماعنده خبرة", "ضعيف"}

func SaysUntrained(note string) bool {
	for _, w := range dontKnow {
		if strings.Contains(note, w) {
			return true
		}
	}
	return false
}

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// managers حاملين training.manage اليوم (+ المالك إذا owner).
func (s *Service) managers(ctx context.Context, tx *sql.Tx, owner bool) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND (($3 AND a.is_owner) OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)) ORDER BY a.id`, clock.Day(s.now()), string(ActManage), owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string, high bool) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "training", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// Generate ١.١ يقرا تقييمات الليدر (آخر 60 يوم): المأكد ≤2 نجمة، أو ملاحظة «ما يعرف…» بتقييم منحسب — ويفتح تدريب إلزامي.
// ما يتكرر: نفس الموظف ونفس الموضوع وبعده مفتوح، أو انفتح بعد هذا التقييم. المالك ما ينحسب.
func (s *Service) Generate(ctx context.Context) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT r.id, r.subject_id, a.display_name, r.booking_id, b.code, r.stars, COALESCE(r.reason, ''), r.created_at,
				COALESCE((SELECT string_agg(DISTINCT sv.name_ar, '، ') FROM booking_lines l JOIN services sv ON sv.id = l.service_id WHERE l.booking_id = b.id AND l.removed_at IS NULL), '')
			FROM eval_ratings r JOIN accounts a ON a.id = r.subject_id AND NOT a.is_owner AND a.active JOIN bookings b ON b.id = r.booking_id
			WHERE r.source = 'crew' AND r.created_at > $1::timestamptz - interval '60 days' AND r.status IN ('counted','confirmed')
			AND NOT EXISTS (SELECT 1 FROM training_needs n WHERE n.rating_id = r.id) ORDER BY r.created_at`, s.now())
		if err != nil {
			return err
		}
		type rating struct {
			id, acc, name, booking, code, note, services string
			stars                                        int
			at                                           time.Time
		}
		var list []rating
		for rows.Next() {
			var r rating
			if err := rows.Scan(&r.id, &r.acc, &r.name, &r.booking, &r.code, &r.stars, &r.note, &r.at, &r.services); err != nil {
				rows.Close()
				return err
			}
			if r.stars <= BadStars || SaysUntrained(r.note) {
				list = append(list, r)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(list) == 0 {
			return err
		}
		to, err := s.managers(ctx, tx, false)
		if err != nil {
			return err
		}
		for _, r := range list {
			topic := r.services
			if topic == "" {
				topic = "شغل الحجز"
			}
			if utf8.RuneCountInString(topic) > 200 {
				topic = string([]rune(topic)[:200])
			}
			var dup bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM training_needs n WHERE n.account_id = $1 AND n.kind = 'booking_issue'
				AND lower(btrim(n.topic)) = lower(btrim($2)) AND (n.status IN ('open','in_training') OR n.created_at >= $3 OR n.done_at >= $3))`, r.acc, topic, r.at).Scan(&dup); err != nil {
				return err
			}
			if dup {
				continue
			}
			reason := fmt.Sprintf("الليدر كتب بملاحظته إنه يحتاج تدريب بحجز %s", r.code)
			if r.stars <= BadStars {
				reason = fmt.Sprintf("الليدر قيّمه %d/5 بحجز %s (وانأكد)", r.stars, r.code)
			}
			if r.note != "" {
				reason += " — «" + r.note + "»"
			}
			if utf8.RuneCountInString(reason) > 1500 {
				reason = string([]rune(reason)[:1500])
			}
			var id string
			if err := tx.QueryRowContext(ctx, `INSERT INTO training_needs (account_id, kind, topic, reason, booking_id, rating_id, due_at, created_at)
				VALUES ($1, 'booking_issue', $2, $3, $4, $5, $6, $7) RETURNING id`, r.acc, topic, reason, r.booking, r.id, s.now().Add(MandatoryDue), s.now()).Scan(&id); err != nil {
				return err
			}
			if err := notify(ctx, tx, to, r.acc, fmt.Sprintf("🎯 تدريب إلزامي: %s يحتاج يتدرب على «%s» — لازم يخلص خلال 7 أيام", r.name, topic), "/admin/training", "tneed:"+id, true); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

type ManualIn struct {
	AccountID string `json:"accountId"`
	Topic     string `json:"topic"`
	Reason    string `json:"reason"`
}

// Suggest ١.٢ وحدة التدريب تقترح تدريب لموظف (ينلغي بسبب).
func (s *Service) Suggest(ctx context.Context, by core.Actor, in ManualIn) (string, error) {
	in.Topic, in.Reason = strings.TrimSpace(in.Topic), strings.TrimSpace(in.Reason)
	if l := utf8.RuneCountInString(in.Topic); l < 2 || l > 200 {
		return "", uerr{Msg: "اكتب موضوع التدريب"}
	}
	if l := utf8.RuneCountInString(in.Reason); l < 3 || l > 1500 {
		return "", uerr{Msg: "اكتب ليش يحتاجه"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active AND NOT is_owner)`, in.AccountID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "اختار موظف"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO training_needs (account_id, kind, topic, reason, created_by, created_at) VALUES ($1, 'manual', $2, $3, $4, $5) RETURNING id`,
			in.AccountID, in.Topic, in.Reason, by.ID, s.now()).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "training_need", TargetID: id, Changes: map[string]any{"account": in.AccountID, "topic": in.Topic}}))
	})
	return id, err
}

type need struct {
	id, acc, name, topic, kind, status string
}

func (s *Service) lock(ctx context.Context, tx *sql.Tx, id string) (need, error) {
	var n need
	err := tx.QueryRowContext(ctx, `SELECT n.id, n.account_id, a.display_name, n.topic, n.kind, n.status FROM training_needs n JOIN accounts a ON a.id = n.account_id
		WHERE n.id::text = $1 FOR UPDATE OF n`, id).Scan(&n.id, &n.acc, &n.name, &n.topic, &n.kind, &n.status)
	if errors.Is(err, sql.ErrNoRows) {
		return n, errNo
	}
	return n, err
}

// Start ٢.١ يبدي التدريب — الموظف يتبلّغ. ما يدرّب نفسه.
func (s *Service) Start(ctx context.Context, by core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		n, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if n.acc == by.ID {
			return uerr{Msg: "ما تدرّب نفسك — غيرك يبديه"}
		}
		if n.status != "open" {
			return uerr{Msg: "التدريب " + StatusAr[n.status]}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE training_needs SET status = 'in_training', started_at = $2, started_by = $3 WHERE id = $1`, n.id, s.now(), by.ID); err != nil {
			return err
		}
		if err := notify(ctx, tx, []string{n.acc}, "", "🎓 بدا تدريبك على «"+n.topic+"»", "/me/training", "tneed:"+n.id+":start", false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "training_need", TargetID: n.id, Changes: map[string]any{"status": "in_training"}}))
	})
}

// Report ٢.٢ خلص: التقرير (10 أحرف+) وتقييم الموظف 1–5 — يوصل للمالك، والموظف يتبلّغ.
func (s *Service) Report(ctx context.Context, by core.Actor, id, text string, score int) error {
	text = strings.TrimSpace(text)
	if l := utf8.RuneCountInString(text); l < 10 || l > 4000 {
		return uerr{Msg: "اكتب تقرير التدريب (شنو تدرّب وشلون صار) — 10 أحرف على الأقل"}
	}
	if score < 1 || score > 5 {
		return uerr{Msg: "قيّم الموظف من 1 لـ5"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		n, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if n.acc == by.ID {
			return uerr{Msg: "ما تكتب تقرير تدريبك"}
		}
		if n.status != "in_training" {
			return uerr{Msg: "التقرير بعد ما يبدي التدريب"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE training_needs SET status = 'done', done_at = $2, report_text = $3, report_score = $4, reported_by = $5 WHERE id = $1`, n.id, s.now(), text, score, by.ID); err != nil {
			return err
		}
		if err := s.skillAfterReport(ctx, tx, by, n.id, score); err != nil {
			return err
		}
		var ownerOnly []string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(array_agg(id::text), '{}') FROM accounts WHERE is_owner AND active`).Scan(pq.Array(&ownerOnly)); err != nil {
			return err
		}
		if err := notify(ctx, tx, ownerOnly, by.ID, fmt.Sprintf("📋 تقرير تدريب: %s على «%s» — %d/5", n.name, n.topic, score), "/admin/training?tab=done", "tneed:"+n.id+":done", false); err != nil {
			return err
		}
		if err := notify(ctx, tx, []string{n.acc}, "", "✅ خلص تدريبك على «"+n.topic+"»", "/me/training", "tneed:"+n.id+":done", false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "training_need", TargetID: n.id, Changes: map[string]any{"status": "done", "score": score}}))
	})
}

// Dismiss ١.٢ الاقتراح ينلغي بسبب. الإلزامي (مشكلة بحجز) ما ينلغي.
func (s *Service) Dismiss(ctx context.Context, by core.Actor, id, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) < 3 {
		return uerr{Msg: "اكتب سبب الإلغاء"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		n, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if n.acc == by.ID {
			return errNo // مراجعة 12-04: ما يلغي تدريبه
		}
		if n.kind == "booking_issue" {
			return uerr{Msg: "هذا تدريب إلزامي بسبب مشكلة بحجز — ما ينلغي، لازم يتدرب"}
		}
		if n.status != "open" && n.status != "in_training" {
			return uerr{Msg: "التدريب " + StatusAr[n.status]}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE training_needs SET status = 'dismissed', dismiss_note = $2, dismissed_by = $3 WHERE id = $1`, n.id, note, by.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "training_need", TargetID: n.id, Changes: map[string]any{"status": "dismissed"}, Reason: note}))
	})
}

// Overdue ١.١ الإلزامي اللي فات موعده وما خلص ← مرة وحدة لوحدة التدريب والمالك.
func (s *Service) Overdue(ctx context.Context) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `UPDATE training_needs n SET overdue_sent = true FROM accounts a WHERE a.id = n.account_id AND n.kind = 'booking_issue'
			AND n.status IN ('open','in_training') AND n.due_at < $1 AND NOT n.overdue_sent RETURNING n.id, a.display_name, n.topic`, s.now())
		if err != nil {
			return err
		}
		type late struct{ id, name, topic string }
		var list []late
		for rows.Next() {
			var l late
			if err := rows.Scan(&l.id, &l.name, &l.topic); err != nil {
				rows.Close()
				return err
			}
			list = append(list, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(list) == 0 {
			return err
		}
		to, err := s.managers(ctx, tx, true)
		if err != nil {
			return err
		}
		for _, l := range list {
			if err := notify(ctx, tx, to, "", fmt.Sprintf("⏰ تدريب إلزامي متأخر: %s بعده ما خلص تدريبه على «%s» وفات موعده", l.name, l.topic), "/admin/training", "tneed:"+l.id+":late", true); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

// Sweep للمؤقت: يولّد (الإلزامي ونقص المهارة) ويبلّغ المتأخر.
func (s *Service) Sweep(ctx context.Context) (int, int, error) {
	a, err := s.Generate(ctx)
	if err != nil {
		return 0, 0, err
	}
	g, err := s.Gaps(ctx)
	if err != nil {
		return 0, 0, err
	}
	a += g
	b, err := s.Overdue(ctx)
	return a, b, err
}

var StatusAr = map[string]string{"open": "ينتظر", "in_training": "بالتدريب", "done": "خلص", "dismissed": "انلغى"}

type Need struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"accountId"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	Topic       string     `json:"topic"`
	Reason      string     `json:"reason,omitempty"`
	BookingCode *string    `json:"bookingCode,omitempty"`
	Status      string     `json:"status"`
	DueAt       *time.Time `json:"dueAt"`
	Overdue     bool       `json:"overdue"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt"`
	DoneAt      *time.Time `json:"doneAt"`
	ReportText  *string    `json:"reportText"`
	ReportScore *int       `json:"reportScore"`
	ReportedBy  *string    `json:"reportedBy"`
	DismissNote *string    `json:"dismissNote,omitempty"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Need, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.account_id, a.display_name, n.kind, n.topic, n.reason, b.code, n.status, n.due_at, n.created_at, n.started_at, n.done_at,
			n.report_text, n.report_score, rb.display_name, n.dismiss_note
		FROM training_needs n JOIN accounts a ON a.id = n.account_id LEFT JOIN bookings b ON b.id = n.booking_id LEFT JOIN accounts rb ON rb.id = n.reported_by
		WHERE `+where+` ORDER BY (n.status IN ('open','in_training')) DESC, (n.kind = 'booking_issue') DESC, n.due_at NULLS LAST, n.created_at DESC LIMIT 400`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Need{}
	for rows.Next() {
		var x Need
		if err := rows.Scan(&x.ID, &x.AccountID, &x.Name, &x.Kind, &x.Topic, &x.Reason, &x.BookingCode, &x.Status, &x.DueAt, &x.CreatedAt, &x.StartedAt, &x.DoneAt,
			&x.ReportText, &x.ReportScore, &x.ReportedBy, &x.DismissNote); err != nil {
			return nil, err
		}
		x.Overdue = x.DueAt != nil && (x.Status == "open" || x.Status == "in_training") && x.DueAt.Before(s.now())
		out = append(out, x)
	}
	return out, rows.Err()
}

// List ٢ وحدة التدريب: المفتوح، أو المحسوم (90 يوم).
// مراجعة 12-04: تدريباته هو ما تطلعله هنا (سبب الحاجة وملاحظة الليدر تبقى عند غيره).
func (s *Service) List(ctx context.Context, by core.Actor, done bool) ([]Need, error) {
	if done {
		return s.list(ctx, `n.account_id <> $2 AND n.status IN ('done','dismissed') AND COALESCE(n.done_at, n.created_at) > $1::timestamptz - interval '90 days'`, s.now(), by.ID)
	}
	return s.list(ctx, `n.account_id <> $1 AND n.status IN ('open','in_training')`, by.ID)
}

// Mine ٣ الموظف يشوف تدريباته: الموضوع والموعد والتقرير — بلا سبب الحاجة (ملاحظة الليدر تبقى عند وحدة التدريب).
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Need, error) {
	l, err := s.list(ctx, `n.account_id = $1 AND n.status <> 'dismissed'`, by.ID)
	for i := range l {
		l[i].Reason, l[i].BookingCode, l[i].DismissNote = "", nil, nil
	}
	return l, err
}

type Opt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Staff ١.٢ الموظفين للاقتراح (بلا المالك).
func (s *Service) Staff(ctx context.Context) ([]Opt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND active AND NOT is_owner ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opt{}
	for rows.Next() {
		var o Opt
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
