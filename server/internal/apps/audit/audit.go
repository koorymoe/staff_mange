// Package audit — سجل كل كتابة وكل رفض. يُضاف بس، ما يتعدل ولا ينحذف (القاعدة تمنع).
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

func init() {
	db.Register(db.Migration{Version: 1, App: "audit", Name: "audit_log", SQL: `
CREATE TABLE audit_log (
	id          bigserial PRIMARY KEY,
	at          timestamptz NOT NULL DEFAULT now(),
	actor_kind  text NOT NULL CHECK (actor_kind IN ('anonymous','staff','customer','agent','partner','system')),
	actor_id    uuid,
	action      text NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	target_type text,
	target_id   text,
	changes     jsonb NOT NULL DEFAULT '{}'::jsonb,
	outcome     text NOT NULL CHECK (outcome IN ('ok','denied','failed')),
	reason      text,
	ip          text,
	CHECK ((target_type IS NULL) = (target_id IS NULL))
);
CREATE INDEX audit_log_target ON audit_log (target_type, target_id, at DESC);
CREATE INDEX audit_log_actor  ON audit_log (actor_id, at DESC);
CREATE FUNCTION audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'audit_log: السجل يُضاف بس — ما يتعدل ولا ينحذف'; END $$;
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
	FOR EACH ROW EXECUTE FUNCTION audit_log_append_only();
`})
}

// Entry سطر بالسجل. Changes: {"field": {"old": x, "new": y}} أو أي شي يوضح شنو صار.
type Entry struct {
	ActorKind  string
	ActorID    string // فاضي = بلا حساب
	Action     core.Action
	TargetType string
	TargetID   string
	Changes    any
	Outcome    string // ok · denied · failed
	Reason     string
	IP         string
}

// Execer ‹*sql.Tx› أو ‹*sql.DB›. الكتابة الناجحة تتسجل **بنفس المعاملة** (Tx) —
// لو السجل فشل، الكتابة كلها ترجع.
type Execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func Record(ctx context.Context, x Execer, e Entry) error {
	if e.Outcome == "" {
		e.Outcome = "ok"
	}
	ch := []byte("{}")
	if e.Changes != nil {
		b, err := json.Marshal(e.Changes)
		if err != nil {
			return err
		}
		ch = b
	}
	_, err := x.ExecContext(ctx, `INSERT INTO audit_log
		(actor_kind, actor_id, action, target_type, target_id, changes, outcome, reason, ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ActorKind, nullStr(e.ActorID), string(e.Action), nullStr(e.TargetType), nullStr(e.TargetID),
		ch, e.Outcome, nullStr(e.Reason), nullStr(e.IP))
	return err
}

// FromActor يملي منو سوّاها من الممثل.
func FromActor(a core.Actor, e Entry) Entry {
	e.ActorKind, e.ActorID = string(a.Kind), a.ID
	return e
}

// Recorder يسجل رفض المحرك (core.Recorder). الرفض بلا معاملة، فيكتب مباشرة.
type Recorder struct{ DB *sql.DB }

func (r Recorder) Denied(ctx context.Context, a core.Actor, code core.Action, reason string, req *http.Request) {
	if r.DB == nil {
		return
	}
	if err := Record(ctx, r.DB, FromActor(a, Entry{Action: code, Outcome: "denied", Reason: reason, IP: ClientIP(req)})); err != nil {
		log.Printf("audit: تعذر تسجيل الرفض: %v", err)
	}
}

// ClientIP عنوان الطالب. X-Real-IP نصدّقه **بس إذا الطلب جاي من البروكسي** (Caddy على نفس الجهاز أو شبكة داخلية) —
// مراجعة 12-04: چان أي واحد يگدر يكتب عنوان شبكة الشركة بالهيدر ويبصم من البيت (الحضور ٢.١).
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" && fromProxy(r.RemoteAddr) {
		return ip
	}
	return r.RemoteAddr
}

func fromProxy(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}
