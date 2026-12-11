package service

import (
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ═══ المرحلة ٢ (12-10): سجل التدقيق الموحّد — نفس apps/audit بـv2 ═══
//
// كل كتابة وكل رفض يمر على النواة ينكتب سطر: منو، شنو (الفعل)، على أي سجل، النتيجة، والـIP.
// الكتابة بالخلفية (طابور) حتى ما تبطّئ الموظف. لو الطابور امتلى (ضغط غير طبيعي) السطر
// ينسجل بالـlog بدل ما يوقف الطلب. التفاصيل حقل حقل تبقى بـ"AuditTrail".

// AuditEntry سطر واحد (نسخة core.AuditEvent — الخدمات ما تستورد النواة).
type AuditEntry struct {
	ActorID, Action, Method, Pattern, TargetID, Outcome, IP string
	Stealth                                                 bool
	Status                                                  int
}

type AuditLogService struct {
	db    *sqlx.DB
	queue chan AuditEntry
}

func NewAuditLogService(db *sqlx.DB) *AuditLogService {
	s := &AuditLogService{db: db, queue: make(chan AuditEntry, 4096)}
	go s.run()
	return s
}

// Record يحط السطر بالطابور (ما يوقف الطلب أبداً).
func (s *AuditLogService) Record(ev AuditEntry) {
	select {
	case s.queue <- ev:
	default:
		log.Printf("⚠️ سجل التدقيق: الطابور ممتلئ — %s %s %s (%s)", ev.ActorID, ev.Action, ev.TargetID, ev.Outcome)
	}
}

func (s *AuditLogService) run() {
	for ev := range s.queue {
		if err := s.write(ev); err != nil {
			log.Printf("⚠️ سجل التدقيق: %v — %s %s", err, ev.Action, ev.Outcome)
		}
	}
}

func (s *AuditLogService) write(ev AuditEntry) error {
	kind := "employee"
	if ev.ActorID == "" {
		kind = "anonymous"
	}
	_, err := s.db.Exec(`INSERT INTO "AuditLog" ("actorId", "actorKind", stealth, action, method, pattern, "targetId", outcome, status, ip)
		VALUES (NULLIF($1, ''), $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, NULLIF($10, ''))`,
		ev.ActorID, kind, ev.Stealth, ev.Action, ev.Method, ev.Pattern, ev.TargetID, ev.Outcome, ev.Status, ev.IP)
	return err
}

// Flush ينتظر لحد ما الطابور يفرغ (للاختبارات).
func (s *AuditLogService) Flush(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for len(s.queue) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
}

// AuditFilter فلاتر الشاشة. التواريخ بتوقيت بغداد (YYYY-MM-DD).
type AuditFilter struct {
	Who     string
	Action  string
	Target  string
	Outcome string
	From    string
	To      string
	Before  string // RFC3339: للصفحة الجاية
	Limit   int
	// HideStealth: دخول المالك بحساب موظف ما يطلع لغير المالك
	HideStealth bool
}

type AuditLogRow struct {
	ID       string    `json:"id" db:"id"`
	At       time.Time `json:"at" db:"at"`
	ActorID  *string   `json:"actorId" db:"actorId"`
	Actor    *string   `json:"actor" db:"actor"`
	Stealth  bool      `json:"stealth" db:"stealth"`
	Action   string    `json:"action" db:"action"`
	ActionAr string    `json:"actionAr" db:"-"`
	Method   string    `json:"method" db:"method"`
	Pattern  string    `json:"pattern" db:"pattern"`
	TargetID *string   `json:"targetId" db:"targetId"`
	Outcome  string    `json:"outcome" db:"outcome"`
	Status   int       `json:"status" db:"status"`
	IP       *string   `json:"ip" db:"ip"`
}

// List آخر السطور حسب الفلاتر. hidden: أفعال ما تطلع للي يشوف (أفعال المالك بس لغير المالك).
func (s *AuditLogService) List(f AuditFilter, hidden []string, label func(string) string) ([]AuditLogRow, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 200
	}
	if hidden == nil {
		hidden = []string{} // NULL هنا يخفي كل شي
	}
	where := []string{`NOT (l.action = ANY($1))`}
	args := []any{pq.Array(hidden)}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.HideStealth {
		where = append(where, `NOT l.stealth`)
	}
	if f.Who != "" {
		add(`(l."actorId" = ? OR e.name ILIKE '%' || ? || '%')`, f.Who)
	}
	if f.Action != "" {
		add(`l.action ILIKE '%' || ? || '%'`, f.Action)
	}
	if f.Target != "" {
		add(`l."targetId" = ?`, f.Target)
	}
	if f.Outcome != "" {
		add(`l.outcome = ?`, f.Outcome)
	}
	if f.From != "" {
		add(`l.at >= (?::date::timestamp AT TIME ZONE 'Asia/Baghdad')`, f.From)
	}
	if f.To != "" {
		add(`l.at < ((?::date + 1)::timestamp AT TIME ZONE 'Asia/Baghdad')`, f.To)
	}
	if f.Before != "" {
		add(`l.at < ?::timestamptz`, f.Before)
	}
	args = append(args, f.Limit)
	rows := []AuditLogRow{}
	err := s.db.Select(&rows, `
		SELECT l.id, l.at, l."actorId", e.name AS actor, l.stealth, l.action, l.method, l.pattern, l."targetId",
			l.outcome, l.status, l.ip
		FROM "AuditLog" l LEFT JOIN "Employee" e ON e.id = l."actorId"
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY l.at DESC, l.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].ActionAr = label(rows[i].Action)
	}
	return rows, nil
}
