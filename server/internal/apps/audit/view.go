package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// PLAN ٩أ «audit: شاشة تدقيق ويا فلاتر: منو، شنو، إمتى، على أي سجل».
// منحة عامة. سطور أفعال المالك بس (OwnerOnly) والرواتب (payroll.*) تطلع للمالك بس — «الرواتب للمالك بس».
var ActView = core.Define(core.ActionDef{Code: "audit.view", LabelAr: "يشوف سجل التدقيق (منو سوى شنو وإمتى وعلى أي سجل، والمرفوض) — بلا سطور الرواتب وأفعال المالك", GlobalOnly: true})

type Row struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	ActorKind  string          `json:"actorKind"`
	ActorID    *string         `json:"actorId"`
	Actor      *string         `json:"actor"`
	Action     string          `json:"action"`
	ActionAr   string          `json:"actionAr"`
	TargetType *string         `json:"targetType"`
	TargetID   *string         `json:"targetId"`
	Changes    json.RawMessage `json:"changes"`
	Outcome    string          `json:"outcome"`
	Reason     *string         `json:"reason"`
	IP         *string         `json:"ip"`
	// للعرض بالعربي (labels.go): السبب، نوع السجل ورقمه المختصر، والتعديلات حقل حقل
	ReasonAr    string   `json:"reasonAr"`
	TargetAr    string   `json:"targetAr"`
	TargetShort string   `json:"targetShort"`
	ChangesAr   []Change `json:"changesAr"`
}

type Filter struct {
	Who, Action, Target, Outcome, From, To string
	Before                                 int64 // للصفحة الجاية: id أصغر منه
}

// ownerOnlyActions أفعال ما يشوف سطورها غير المالك.
func ownerOnlyActions() []string {
	out := []string{}
	for _, d := range core.Catalog() {
		if d.OwnerOnly {
			out = append(out, string(d.Code))
		}
	}
	return out
}

func List(ctx context.Context, x *sql.DB, by core.Actor, f Filter) ([]Row, error) {
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+strconv.Itoa(len(args))))
	}
	if !by.IsOwner {
		add("l.action <> ALL($?::text[])", pq.Array(ownerOnlyActions()))
		// ويا ساعات البيت (سعر الساعة) — حتى لو انشال OwnerOnly من فعلها يوماً (مراجعة 12-04)
		where = append(where, "l.action NOT LIKE 'payroll.%'", "l.action NOT LIKE 'remotehours.%'", "COALESCE(l.target_type, '') NOT LIKE 'payroll%'")
	}
	if v := strings.TrimSpace(f.Who); v != "" {
		add("a.display_name ILIKE '%' || $? || '%'", v)
	}
	if v := strings.TrimSpace(f.Action); v != "" {
		// الرمز (bookings.) أو كلمة عربية من اسم الفعل («حجز»)
		codes := []string{}
		for _, d := range core.Catalog() {
			if strings.Contains(d.LabelAr, v) {
				codes = append(codes, string(d.Code))
			}
		}
		args = append(args, v, pq.Array(codes))
		n := strconv.Itoa(len(args))
		where = append(where, "(l.action ILIKE $"+strconv.Itoa(len(args)-1)+" || '%' OR l.action = ANY($"+n+"::text[]))")
	}
	if v := strings.TrimSpace(f.Target); v != "" {
		add("(l.target_id = $? OR l.target_type = $?)", v) // نفس الرقم للاثنين
	}
	switch f.Outcome {
	case "":
	case "ok", "denied", "failed":
		add("l.outcome = $?", f.Outcome)
	default:
		return nil, httpx.UserError{Msg: "النتيجة: ok أو denied أو failed"}
	}
	for _, d := range []struct{ v, op string }{{f.From, ">="}, {f.To, "<="}} {
		if d.v == "" {
			continue
		}
		day, err := clock.ParseDay(d.v)
		if err != nil {
			return nil, httpx.UserError{Msg: "التاريخ بصيغة 2026-12-04"}
		}
		add("(l.at AT TIME ZONE 'Asia/Baghdad')::date "+d.op+" $?::date", clock.Format(day))
	}
	if f.Before > 0 {
		add("l.id < $?", f.Before)
	}
	rows, err := x.QueryContext(ctx, `SELECT l.id, l.at, l.actor_kind, l.actor_id, a.display_name, l.action, l.target_type, l.target_id, l.changes, l.outcome, l.reason, l.ip
		FROM audit_log l LEFT JOIN accounts a ON a.id = l.actor_id WHERE `+strings.Join(where, " AND ")+` ORDER BY l.id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		var ch []byte
		if err := rows.Scan(&r.ID, &r.At, &r.ActorKind, &r.ActorID, &r.Actor, &r.Action, &r.TargetType, &r.TargetID, &ch, &r.Outcome, &r.Reason, &r.IP); err != nil {
			return nil, err
		}
		r.Changes = ch
		if d, ok := core.Lookup(core.Action(r.Action)); ok {
			r.ActionAr = d.LabelAr
		}
		if r.Reason != nil {
			r.ReasonAr = ReasonAr(*r.Reason)
		}
		if r.TargetType != nil {
			r.TargetAr = TargetAr(*r.TargetType)
		}
		if r.TargetID != nil {
			r.TargetShort = Short(*r.TargetID)
		}
		r.ChangesAr = ChangesAr(ch)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Mount شاشة التدقيق.
func Mount(rt *core.Router, x *sql.DB) {
	rt.Handle("GET /api/v1/audit", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
		l, err := List(r.Context(), x, core.ActorFrom(r.Context()), Filter{Who: q.Get("who"), Action: q.Get("action"), Target: q.Get("target"),
			Outcome: q.Get("outcome"), From: q.Get("from"), To: q.Get("to"), Before: before})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": l})
	})
}
