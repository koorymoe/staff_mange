// Package notifications — صندوق التبليغات. أي تطبيق يبلّغ داخل معاملته بـNotify.
package notifications

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/platform/httpx"
)

// New تبليغ جديد. AccountID والعنوان والتصنيف إجباريات.
type New struct {
	AccountID string
	Category  string
	Title     string
	Body      string
	Link      string
	High      bool
	EventKey  string // منع التكرار (اختياري)
	CreatedBy string // فاضي = النظام
}

type Notification struct {
	ID        string     `json:"id"`
	Category  string     `json:"category"`
	Title     string     `json:"title"`
	Body      *string    `json:"body"`
	Link      *string    `json:"link"`
	Priority  string     `json:"priority"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt"`
}

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func NewService(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Notify يبلّغ **داخل معاملة اللي يناديه** (x = *sql.Tx عادة). المكرر (نفس event_key) يرجع بلا خطأ وبلا تبليغ ثاني.
func Notify(ctx context.Context, x audit.Execer, n New) error {
	n.Title = strings.TrimSpace(n.Title)
	// مراجعة 12-04: العنوان يتقص لـ120 حرف (أسماء الزبائن الطويلة چانت تطيّح المعاملة كلها — الدمج والـVIP والشكوى)
	if r := []rune(n.Title); len(r) > 120 {
		n.Title = string(r[:119]) + "…"
	}
	if n.AccountID == "" || utf8.RuneCountInString(n.Title) < 2 || n.Category == "" {
		return errors.New("notifications: مستلم وعنوان وتصنيف إجباريات")
	}
	if n.Link != "" && !strings.HasPrefix(n.Link, "/") {
		return errors.New("notifications: الرابط لازم يبدي بـ/")
	}
	prio := "normal"
	if n.High {
		prio = "high"
	}
	_, err := x.ExecContext(ctx, `INSERT INTO notifications (account_id, category, title, body, link, priority, event_key, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (account_id, event_key) WHERE event_key IS NOT NULL DO NOTHING`,
		n.AccountID, n.Category, n.Title, nz(strings.TrimSpace(n.Body)), nz(n.Link), prio, nz(n.EventKey), nz(n.CreatedBy))
	return err
}

// Inbox تبليغات الشخص (آخر 100)، وعدد غير المقروء.
func (s *Service) Inbox(ctx context.Context, accountID string, unreadOnly bool) ([]Notification, int, error) {
	q := `SELECT id, category, title, body, link, priority, created_at, read_at FROM notifications WHERE account_id = $1`
	if unreadOnly {
		q += ` AND read_at IS NULL`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at DESC LIMIT 100`, accountID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Category, &n.Title, &n.Body, &n.Link, &n.Priority, &n.CreatedAt, &n.ReadAt); err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var unread int
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE account_id = $1 AND read_at IS NULL`, accountID).Scan(&unread)
	return out, unread, err
}

// Read يأشّر تبليغ واحد مقروء — بس إذا هو مستلمه (غيره = «مو موجود»).
func (s *Service) Read(ctx context.Context, accountID, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE notifications SET read_at = $3 WHERE id = $1 AND account_id = $2 AND read_at IS NULL`, id, accountID, s.Now())
	if err != nil {
		if strings.Contains(err.Error(), "invalid input syntax for type uuid") {
			return httpx.NotFound{Msg: "التبليغ مو موجود"}
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE id = $1 AND account_id = $2)`, id, accountID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return httpx.NotFound{Msg: "التبليغ مو موجود"}
		}
	}
	return nil
}

// ReadAll يأشّر كل تبليغاته مقروءة، ويرجع شكد تأشّر.
func (s *Service) ReadAll(ctx context.Context, accountID string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE notifications SET read_at = $2 WHERE account_id = $1 AND read_at IS NULL`, accountID, s.Now())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
