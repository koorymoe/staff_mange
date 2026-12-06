// Package tools — العُدد (قواعد المخزن ١ — معتمدة 12-03): العدة القياسية، الجرد، النواقص، طلب الأداة، مخزن الأدوات، والعهدة.
package tools

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/bookings" // ١.٣ أولوية النقص تقرا شغل الفني (booking_crew)
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/stock"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: RequestFlow, App: "tools", LabelAr: "طلب أداة", OnClose: onRequestClose})
}

type Service struct {
	DB    *sql.DB
	WF    *workflow.Service
	Files *files.Service
	Now   func() time.Time
	// ToPurchase (المشتريات ٣.٩) «للشراء» يفتح طلب مواد باسم صاحب طلب الأداة — يتربط بـmain.
	ToPurchase func(ctx context.Context, tx *sql.Tx, by core.Actor, account, toolRequest, tool string, qty int) error
}

func New(db *sql.DB, wf *workflow.Service, fs *files.Service) *Service {
	return &Service{DB: db, WF: wf, Files: fs, Now: time.Now}
}

type uerr = httpx.UserError

var codeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}
func (s *Service) today() time.Time { return clock.Day(s.now()) }

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return dbErr(err)
	}
	return dbErr(tx.Commit())
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if i := strings.Index(err.Error(), "tools: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("tools: "):]}
	}
	if strings.Contains(err.Error(), "duplicate key") {
		return uerr{Msg: "موجود أصلاً"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func event(ctx context.Context, tx *sql.Tx, subject, ref, kind, reason, by string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO tool_events (subject, ref, kind, reason, by_id) VALUES ($1, $2, $3, $4, $5)`, subject, ref, kind, nz(reason), nz(by))
	return err
}

// ═══ الكتالوج والعدة القياسية (١.١) ═══

type Tool struct {
	ID      string  `json:"id"`
	Code    string  `json:"code"`
	NameAr  string  `json:"nameAr"`
	Active  bool    `json:"active"`
	Reason  *string `json:"reason,omitempty"`
	InStore int     `json:"inStore"` // الموجود بالمخزن (من الحركات)
	Out     int     `json:"out"`     // بالعهدة هسه
}

func (s *Service) Tools(ctx context.Context, all bool) ([]Tool, error) {
	q := `SELECT t.id, t.code, t.name_ar, t.active, t.reason, COALESCE((SELECT sum(delta) FROM tool_moves m WHERE m.tool_id = t.id), 0),
		(SELECT count(*) FROM tool_custody c WHERE c.tool_id = t.id AND c.status <> 'returned') FROM tool_items t`
	if !all {
		q += ` WHERE t.active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY t.active DESC, t.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tool{}
	for rows.Next() {
		var t Tool
		if err := rows.Scan(&t.ID, &t.Code, &t.NameAr, &t.Active, &t.Reason, &t.InStore, &t.Out); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) AddTool(ctx context.Context, by core.Actor, code, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if !codeRe.MatchString(code) {
		return "", uerr{Msg: "الرمز: حروف إنكليزية صغيرة وأرقام و_"}
	}
	if l := utf8.RuneCountInString(name); l < 2 || l > 120 {
		return "", uerr{Msg: "اسم الأداة من 2 لـ120 حرف"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO tool_items (code, name_ar, created_by) VALUES ($1, $2, $3) RETURNING id`, code, name, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActKits, "tool", id, map[string]any{"code": code, "name": name}, "")
	})
	return id, err
}

func (s *Service) SetToolActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	if !active {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE tool_items SET active = $2, reason = $3 WHERE id::text = $1 AND active <> $2`, id, active, nz(reason))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الأداة مو موجودة أو بنفس الحالة"}
		}
		return record(ctx, tx, by, ActKits, "tool", id, map[string]any{"active": active}, reason)
	})
}

type KitLine struct {
	ToolID string `json:"toolId"`
	Tool   string `json:"tool"`
	Qty    int    `json:"qty"`
}

type Kit struct {
	KindCode string    `json:"kindCode"`
	Kind     string    `json:"kind"`
	Lines    []KitLine `json:"lines"`
}

func (s *Service) Kits(ctx context.Context) ([]Kit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT k.code, k.name_ar, s.tool_id, t.name_ar, s.qty FROM org_position_kinds k
		LEFT JOIN tool_standard s ON s.kind_code = k.code LEFT JOIN tool_items t ON t.id = s.tool_id
		WHERE k.active ORDER BY k.name_ar, t.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Kit{}
	idx := map[string]int{}
	for rows.Next() {
		var code, name string
		var tid, tname sql.NullString
		var qty sql.NullInt64
		if err := rows.Scan(&code, &name, &tid, &tname, &qty); err != nil {
			return nil, err
		}
		i, ok := idx[code]
		if !ok {
			i = len(out)
			idx[code] = i
			out = append(out, Kit{KindCode: code, Kind: name, Lines: []KitLine{}})
		}
		if tid.Valid {
			out[i].Lines = append(out[i].Lines, KitLine{ToolID: tid.String, Tool: tname.String, Qty: int(qty.Int64)})
		}
	}
	return out, rows.Err()
}

// SetKit (١.١) عدة نوع المنصب كاملة — تنطبق فوراً على كل اللي بالمنصب والجديد (لأن العدة المطلوبة تنحسب وقت الجرد).
func (s *Service) SetKit(ctx context.Context, by core.Actor, kind string, lines []KitLine) error {
	seen := map[string]bool{}
	for _, l := range lines {
		if seen[l.ToolID] || l.Qty < 1 || l.Qty > 100 {
			return uerr{Msg: "أداة مكررة أو عدد غلط"}
		}
		seen[l.ToolID] = true
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_position_kinds WHERE code = $1 AND active)`, kind).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.NotFound{Msg: "نوع المنصب مو موجود"}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tool_standard WHERE kind_code = $1`, kind); err != nil {
			return err
		}
		for _, l := range lines {
			if _, err := tx.ExecContext(ctx, `INSERT INTO tool_standard (kind_code, tool_id, qty, added_by) SELECT $1, id, $3, $4 FROM tool_items WHERE id::text = $2 AND active`,
				kind, l.ToolID, l.Qty, by.ID); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM tool_standard WHERE kind_code = $1`, kind).Scan(&n); err != nil {
			return err
		}
		if n != len(lines) {
			return uerr{Msg: "أداة مو موجودة أو موقوفة"}
		}
		return record(ctx, tx, by, ActKits, "tool_kit", kind, lines, "")
	})
}

// ═══ عدتي والجرد (١.١–١.٣) ═══

type Expected struct {
	ToolID   string `json:"toolId"`
	Tool     string `json:"tool"`
	Qty      int    `json:"qty"`
	Personal bool   `json:"personal"` // أداة خاصة أضافها هو
}

// expected العدة المطلوبة من الشخص: العدة القياسية لأنواع مناصبه الفعالة (الأكبر عدد) + أدواته الخاصة.
func expected(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, account string, day time.Time) ([]Expected, error) {
	rows, err := x.QueryContext(ctx, `SELECT t.id, t.name_ar, max(k.qty), bool_and(k.personal) FROM (
			SELECT s.tool_id, s.qty, false AS personal FROM org_effective_assignments($2) e JOIN org_positions p ON p.id = e.position_id
			JOIN tool_standard s ON s.kind_code = p.kind_code WHERE e.account_id::text = $1
			UNION ALL SELECT tool_id, qty, true FROM tool_personal WHERE account_id::text = $1
		) k JOIN tool_items t ON t.id = k.tool_id AND t.active GROUP BY t.id, t.name_ar ORDER BY t.name_ar`, account, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expected{}
	for rows.Next() {
		var e Expected
		if err := rows.Scan(&e.ToolID, &e.Tool, &e.Qty, &e.Personal); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type Shortage struct {
	ID         string     `json:"id"`
	AccountID  string     `json:"accountId"`
	Account    string     `json:"account"`
	ToolID     string     `json:"toolId"`
	Tool       string     `json:"tool"`
	Missing    int        `json:"missing"`
	Priority   string     `json:"priority"`
	Manual     bool       `json:"manualPriority"`
	Status     string     `json:"status"`
	Resolution *string    `json:"resolution"`
	CreatedAt  time.Time  `json:"createdAt"`
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// priorityExpr (١.٣) عاجل = عنده شغل اليوم أو باچر · مهم = عنده شغل خلال 7 أيام · عادي. الإداري يغيّرها (priority).
const priorityExpr = `COALESCE(sh.priority, CASE
	WHEN EXISTS (SELECT 1 FROM booking_crew c JOIN bookings b ON b.id = c.booking_id WHERE c.account_id = sh.account_id AND c.removed_at IS NULL
		AND b.status IN ('confirmed','in_progress') AND b.appointment BETWEEN $1::date AND $1::date + 1) THEN 'urgent'
	WHEN EXISTS (SELECT 1 FROM booking_crew c JOIN bookings b ON b.id = c.booking_id WHERE c.account_id = sh.account_id AND c.removed_at IS NULL
		AND b.status IN ('confirmed','in_progress') AND b.appointment BETWEEN $1::date AND $1::date + 7) THEN 'important'
	ELSE 'normal' END)`

func (s *Service) shortages(ctx context.Context, where string, args ...any) ([]Shortage, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sh.id, sh.account_id, a.display_name, sh.tool_id, t.name_ar, sh.missing, `+priorityExpr+`, sh.priority IS NOT NULL,
		sh.status, sh.resolution, sh.created_at, sh.resolved_at FROM tool_shortages sh JOIN accounts a ON a.id = sh.account_id JOIN tool_items t ON t.id = sh.tool_id
		WHERE `+where+` ORDER BY sh.status, CASE `+priorityExpr+` WHEN 'urgent' THEN 0 WHEN 'important' THEN 1 ELSE 2 END, sh.created_at LIMIT 300`,
		append([]any{s.today()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Shortage{}
	for rows.Next() {
		var x Shortage
		if err := rows.Scan(&x.ID, &x.AccountID, &x.Account, &x.ToolID, &x.Tool, &x.Missing, &x.Priority, &x.Manual, &x.Status, &x.Resolution, &x.CreatedAt, &x.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type Mine struct {
	Expected   []Expected `json:"expected"`
	CheckedAt  *time.Time `json:"checkedToday"` // جرد اليوم (فاضي = بعد ما جرد)
	Shortages  []Shortage `json:"shortages"`
	Requests   []Request  `json:"requests"`
	Custody    []Custody  `json:"custody"`
	StoreTools []Tool     `json:"storeTools"` // أدوات المخزن (للعهدة والطلب)
}

func (s *Service) Mine(ctx context.Context, account string) (Mine, error) {
	var m Mine
	var err error
	if m.Expected, err = expected(ctx, s.DB, account, s.today()); err != nil {
		return m, err
	}
	var at sql.NullTime
	if err := s.DB.QueryRowContext(ctx, `SELECT at FROM tool_checks WHERE account_id::text = $1 AND day = $2`, account, s.today()).Scan(&at); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return m, err
	}
	if at.Valid {
		m.CheckedAt = &at.Time
	}
	if m.Shortages, err = s.shortages(ctx, `sh.account_id::text = $2 AND sh.status = 'open'`, account); err != nil {
		return m, err
	}
	if m.Requests, err = s.requests(ctx, `r.account_id::text = $1`, account); err != nil {
		return m, err
	}
	if m.Custody, err = s.custody(ctx, `c.account_id::text = $1 AND c.status <> 'returned'`, account); err != nil {
		return m, err
	}
	m.StoreTools, err = s.Tools(ctx, false)
	return m, err
}

// AddPersonal (١.١) الموظف يزيد أداة خاصة على عدته (أو يشيلها بعدد صفر).
func (s *Service) AddPersonal(ctx context.Context, by core.Actor, tool string, qty int) error {
	if qty < 0 || qty > 100 {
		return uerr{Msg: "العدد من 0 لـ100"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if qty == 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tool_personal WHERE account_id = $1 AND tool_id::text = $2`, by.ID, tool); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO tool_personal (account_id, tool_id, qty) SELECT $1, id, $3 FROM tool_items WHERE id::text = $2 AND active
				ON CONFLICT (account_id, tool_id) DO UPDATE SET qty = EXCLUDED.qty`, by.ID, tool, qty)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "الأداة مو موجودة"}
			}
		}
		return record(ctx, tx, by, ActMine, "tool_personal", tool, map[string]any{"qty": qty}, "")
	})
}

type CheckLine struct {
	ToolID  string `json:"toolId"`
	Present int    `json:"present"`
}

// Check (١.٢–١.٣) جرد اليوم: كل أداة من عدته بعددها الموجود. الناقص يصير «نقص» (واحد مفتوح لكل أداة)، والموجود يسكّر نقصه القديم لحاله.
func (s *Service) Check(ctx context.Context, by core.Actor, lines []CheckLine) (int, error) {
	opened := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		day := s.today()
		exp, err := expected(ctx, tx, by.ID, day)
		if err != nil {
			return err
		}
		if len(exp) == 0 {
			return uerr{Msg: "ماكو عدة مطلوبة منك"}
		}
		got := map[string]int{}
		for _, l := range lines {
			if l.Present < 0 || l.Present > 100000 { // مراجعة 12-04 (ثانية): حد معقول (چان رقم كبير يطيّح 500)
				return uerr{Msg: "العدد بين صفر و100,000"}
			}
			got[l.ToolID] = l.Present
		}
		for _, e := range exp {
			if _, ok := got[e.ToolID]; !ok {
				return uerr{Msg: "أشّر كل أدوات العدة — ناقص «" + e.Tool + "»"}
			}
		}
		var cid string
		if err := tx.QueryRowContext(ctx, `INSERT INTO tool_checks (account_id, day) VALUES ($1, $2) RETURNING id`, by.ID, day).Scan(&cid); err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return uerr{Msg: "جردت اليوم — الجرد مرة باليوم"}
			}
			return err
		}
		for _, e := range exp {
			present := got[e.ToolID]
			if _, err := tx.ExecContext(ctx, `INSERT INTO tool_check_lines (check_id, tool_id, expected, present) VALUES ($1, $2, $3, $4)`, cid, e.ToolID, e.Qty, present); err != nil {
				return err
			}
			if present >= e.Qty {
				// ١.٣ جرد لاحق لگى الأداة = النقص ينغلق لحاله
				if _, err := tx.ExecContext(ctx, `UPDATE tool_shortages SET status = 'resolved', resolution = 'found', resolved_at = now() WHERE account_id = $1 AND tool_id = $2 AND status = 'open'`,
					by.ID, e.ToolID); err != nil {
					return err
				}
				continue
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO tool_shortages (account_id, tool_id, missing, check_id) VALUES ($1, $2, $3, $4)
				ON CONFLICT (account_id, tool_id) WHERE status = 'open' DO UPDATE SET missing = EXCLUDED.missing`, by.ID, e.ToolID, e.Qty-present, cid)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				opened++
			}
		}
		return record(ctx, tx, by, ActMine, "tool_check", cid, map[string]any{"lines": len(exp)}, "")
	})
	return opened, err
}

// Missing (للحجوزات — ١.٢) منو من هالناس ما جرد بهاليوم وعنده عدة مطلوبة. فاضي = الكل جردوا.
func (s *Service) Missing(ctx context.Context, tx *sql.Tx, people []string, day time.Time) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.display_name FROM accounts a WHERE a.id::text = ANY($1)
		AND NOT EXISTS (SELECT 1 FROM tool_checks c WHERE c.account_id = a.id AND c.day = $2)
		AND (EXISTS (SELECT 1 FROM tool_personal p JOIN tool_items ti ON ti.id = p.tool_id AND ti.active WHERE p.account_id = a.id)
		  OR EXISTS (SELECT 1 FROM org_effective_assignments($2) e JOIN org_positions po ON po.id = e.position_id JOIN tool_standard st ON st.kind_code = po.kind_code
		             JOIN tool_items ti ON ti.id = st.tool_id AND ti.active WHERE e.account_id = a.id)) ORDER BY a.display_name`, pq.Array(people), day) // مراجعة 12-04: نفس `expected` (الموقوفة ما تنطلب)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Shortages (١.٣) للمتابعة: المفتوحة (أو المحلولة).
func (s *Service) Shortages(ctx context.Context, status string) ([]Shortage, error) {
	if status != "resolved" {
		status = "open"
	}
	return s.shortages(ctx, `sh.status = $2`, status)
}

// ResolveShortage «تم الحل» أو يغيّر الأولوية (priority فاضي = تنحسب).
func (s *Service) ResolveShortage(ctx context.Context, by core.Actor, id, priority, note string, resolve bool) error {
	if priority != "" && priority != "urgent" && priority != "important" && priority != "normal" {
		return uerr{Msg: "الأولوية: عاجل، مهم، عادي"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		q, args := `UPDATE tool_shortages SET priority = $2, note = COALESCE($3, note) WHERE id::text = $1 AND status = 'open'`, []any{id, nz(priority), nz(strings.TrimSpace(note))}
		if resolve {
			q = `UPDATE tool_shortages SET status = 'resolved', resolution = 'manual', resolved_by = $4, resolved_at = now(), note = COALESCE($3, note), priority = COALESCE($2, priority) WHERE id::text = $1 AND status = 'open'`
			args = append(args, by.ID)
		}
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "النقص مو موجود أو انحل"}
		}
		if err := event(ctx, tx, "shortage", id, map[bool]string{true: "resolved", false: "priority"}[resolve], note, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActKits, "tool_shortage", id, map[string]any{"priority": priority, "resolved": resolve}, note)
	})
}

// ═══ مخزن الأدوات: الرصيد من الحركات (١.٦) ═══

func move(ctx context.Context, tx *sql.Tx, tool string, delta int, kind, ref, reason, by string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO tool_moves (tool_id, delta, kind, ref, reason, by_id) VALUES ($1, $2, $3, $4, $5, $6)`, tool, delta, kind, nz(ref), nz(reason), nz(by))
	return err
}

// Receive استلام أدوات للمخزن (من شراء أو غيره)، أو تسوية بسبب (delta سالب أو موجب).
func (s *Service) Receive(ctx context.Context, by core.Actor, tool string, qty int, adjust bool, reason string) error {
	if qty == 0 || (!adjust && qty < 0) || qty > 1000 || qty < -1000 {
		return uerr{Msg: "العدد غلط"}
	}
	kind := "receive"
	if adjust {
		kind = "adjust"
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT active FROM tool_items WHERE id::text = $1`, tool).Scan(&active); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.NotFound{Msg: "الأداة مو موجودة"}
			}
			return err
		}
		if !active && kind == "receive" { // مراجعة 12-04 (ثانية): مثل المخزن — المتوقفة ما تستلم (التصحيح يبقى)
			return uerr{Msg: "الأداة متوقفة — فعّلها أول"}
		}
		if err := move(ctx, tx, tool, qty, kind, "", reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActStore, "tool", tool, map[string]any{kind: qty}, reason)
	})
}

// ═══ ١.٤ طلب الأداة ═══

type Request struct {
	ID         string     `json:"id"`
	AccountID  string     `json:"accountId"`
	Account    string     `json:"account"`
	ToolID     string     `json:"toolId"`
	Tool       string     `json:"tool"`
	Qty        int        `json:"qty"`
	ReasonCode string     `json:"reasonCode"`
	Reason     string     `json:"reason"`
	ReasonText *string    `json:"reasonText"`
	Status     string     `json:"status"`
	InStore    int        `json:"inStore"`
	CreatedAt  time.Time  `json:"createdAt"`
	DoneAt     *time.Time `json:"doneAt"`
}

func (s *Service) requests(ctx context.Context, where string, args ...any) ([]Request, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.account_id, a.display_name, r.tool_id, t.name_ar, r.qty, r.reason_code, r.reason_text, r.status,
		COALESCE((SELECT sum(delta) FROM tool_moves m WHERE m.tool_id = r.tool_id), 0), r.created_at, r.done_at
		FROM tool_requests r JOIN accounts a ON a.id = r.account_id JOIN tool_items t ON t.id = r.tool_id WHERE `+where+` ORDER BY r.created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		var r Request
		if err := rows.Scan(&r.ID, &r.AccountID, &r.Account, &r.ToolID, &r.Tool, &r.Qty, &r.ReasonCode, &r.ReasonText, &r.Status, &r.InStore, &r.CreatedAt, &r.DoneAt); err != nil {
			return nil, err
		}
		r.Reason = ReasonAr[r.ReasonCode]
		out = append(out, r)
	}
	return out, rows.Err()
}

type RequestIn struct {
	ToolID     string `json:"toolId"`
	Qty        int    `json:"qty"`
	ReasonCode string `json:"reasonCode"`
	ReasonText string `json:"reasonText"`
}

// RequestTool الموظف يطلب أداة بسبب من القائمة — حتى لو مو موجودة بالمخزن. الموافقة بمسار tools.request (رئيس العُدد والمركبات).
func (s *Service) RequestTool(ctx context.Context, by core.Actor, in RequestIn) (string, error) {
	if in.Qty == 0 {
		in.Qty = 1
	}
	in.ReasonText = strings.TrimSpace(in.ReasonText)
	if ReasonAr[in.ReasonCode] == "" {
		return "", uerr{Msg: "اختار السبب من القائمة"}
	}
	if in.ReasonCode == "other" && utf8.RuneCountInString(in.ReasonText) < 3 {
		return "", uerr{Msg: "اشرح السبب"}
	}
	if in.Qty < 1 || in.Qty > 20 {
		return "", uerr{Msg: "العدد من 1 لـ20"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM tool_items WHERE id::text = $1 AND active`, in.ToolID).Scan(&name); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return uerr{Msg: "الأداة مو موجودة أو موقوفة"}
			}
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO tool_requests (account_id, tool_id, qty, reason_code, reason_text) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			by.ID, in.ToolID, in.Qty, in.ReasonCode, nz(in.ReasonText)).Scan(&id); err != nil {
			return err
		}
		unit, err := s.unitOf(ctx, tx, by.ID)
		if err != nil {
			return err
		}
		wf, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: RequestFlow, SubjectType: "tool_request", SubjectID: id, UnitID: unit,
			Title: fmt.Sprintf("%s × %d — %s", name, in.Qty, ReasonAr[in.ReasonCode]), Link: "/admin/tools?request=" + id})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tool_requests SET workflow_id = $2 WHERE id = $1`, id, wf); err != nil {
			return err
		}
		if err := event(ctx, tx, "request", id, "created", in.ReasonText, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "tool_request", id, in, "")
	})
	return id, err
}

func onRequestClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	to := "rejected"
	if o == workflow.Approved {
		to = "approved"
	} else if o == workflow.Withdrawn {
		to = "withdrawn"
	}
	var account, tool string
	err := tx.QueryRowContext(ctx, `UPDATE tool_requests SET status = $2, done_at = CASE WHEN $2 = 'approved' THEN NULL ELSE now() END
		WHERE id::text = $1 AND status = 'pending' RETURNING account_id, (SELECT name_ar FROM tool_items WHERE id = tool_id)`, r.SubjectID, to).Scan(&account, &tool)
	if err != nil {
		return err
	}
	if err := event(ctx, tx, "request", r.SubjectID, to, "", ""); err != nil {
		return err
	}
	if to == "approved" {
		// المخزن يصرف
		store, err := holders(ctx, tx, ActStore)
		if err != nil {
			return err
		}
		for _, a := range store {
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "tools", Title: "طلب أداة انوافق عليه — «" + tool + "» ينتظر الصرف",
				Link: StorePage, EventKey: "tool-req:" + r.SubjectID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Dispense (١.٤) عضو المخزن: الموافَق عليه ينصرف إذا موجود (الرصيد ينقص)، وإلا يتحوّل «للشراء». مرة وحدة.
func (s *Service) Dispense(ctx context.Context, by core.Actor, id string, toPurchase bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var tool, account, status string
		var qty int
		err := tx.QueryRowContext(ctx, `SELECT tool_id, account_id, status, qty FROM tool_requests WHERE id::text = $1 FOR UPDATE`, id).Scan(&tool, &account, &status, &qty)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الطلب مو موجود"}
		}
		if err != nil {
			return err
		}
		if status != "approved" {
			return uerr{Msg: "الصرف للطلب الموافَق عليه بس (والمحسوم ما ينعاد)"}
		}
		to := "issued"
		if toPurchase {
			to = "to_purchase"
			if s.ToPurchase != nil {
				var name string
				if err := tx.QueryRowContext(ctx, `SELECT name_ar FROM tool_items WHERE id = $1`, tool).Scan(&name); err != nil {
					return err
				}
				if err := s.ToPurchase(ctx, tx, by, account, id, name, qty); err != nil {
					return err
				}
			}
		} else if err := move(ctx, tx, tool, -qty, "issue", id, "", by.ID); err != nil {
			return dbErr(err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tool_requests SET status = $2, done_by = $3, done_at = now() WHERE id = $1`, id, to, by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, "request", id, to, "", by.ID); err != nil {
			return err
		}
		title := map[string]string{"issued": "انصرفت الأداة اللي طلبتها — استلمها من المخزن", "to_purchase": "الأداة اللي طلبتها مو موجودة — انرفعت للشراء"}[to]
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: account, Category: "tools", Title: title, Link: "/me/tools"}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActStore, "tool_request", id, map[string]any{"status": to}, "")
	})
}

func (s *Service) Requests(ctx context.Context, status string) ([]Request, error) {
	if status == "" {
		return s.requests(ctx, `r.status IN ('pending','approved')`)
	}
	return s.requests(ctx, `r.status = $1`, status)
}

// ═══ ١.٥ العهدة ═══

type Custody struct {
	ID         string     `json:"id"`
	ToolID     string     `json:"toolId"`
	Tool       string     `json:"tool"`
	AccountID  string     `json:"accountId"`
	Account    string     `json:"account"`
	TakenAt    time.Time  `json:"takenAt"`
	DueAt      time.Time  `json:"dueAt"`
	Status     string     `json:"status"`
	PhotoID    *string    `json:"photoId"`
	ReturnedAt *time.Time `json:"returnedAt"`
	Overdue    bool       `json:"overdue"`
}

func (s *Service) custody(ctx context.Context, where string, args ...any) ([]Custody, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.tool_id, t.name_ar, c.account_id, a.display_name, c.taken_at, c.due_at, c.status, c.photo_id, c.returned_at,
		c.status = 'out' AND c.due_at < now() FROM tool_custody c JOIN tool_items t ON t.id = c.tool_id JOIN accounts a ON a.id = c.account_id
		WHERE `+where+` ORDER BY c.status DESC, c.due_at LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Custody{}
	for rows.Next() {
		var c Custody
		if err := rows.Scan(&c.ID, &c.ToolID, &c.Tool, &c.AccountID, &c.Account, &c.TakenAt, &c.DueAt, &c.Status, &c.PhotoID, &c.ReturnedAt, &c.Overdue); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) CustodyOpen(ctx context.Context) ([]Custody, error) {
	return s.custody(ctx, `c.status <> 'returned'`)
}

// Take الموظف ياخذ أداة من المخزن لحد وقت يحدده — تنقص من المخزن وتبقى بعهدته.
func (s *Service) Take(ctx context.Context, by core.Actor, tool, due string) (string, error) {
	d, err := time.Parse(time.RFC3339, due)
	if err != nil || !d.After(s.now()) || d.After(s.now().AddDate(0, 0, 60)) {
		return "", uerr{Msg: "وقت الإرجاع لازم بالمستقبل (لحد 60 يوم)"}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO tool_custody (tool_id, account_id, taken_at, due_at) SELECT id, $2, $3, $4 FROM tool_items WHERE id::text = $1 AND active RETURNING id`,
			tool, by.ID, s.now(), d).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return uerr{Msg: "الأداة مو موجودة أو موقوفة"}
			}
			return err
		}
		if err := move(ctx, tx, tool, -1, "custody_out", id, "", by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, "custody", id, "taken", "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "tool_custody", id, map[string]any{"tool": tool, "due": due}, "")
	})
	return id, err
}

// Return الموظف يسلّم الأداة بصورة — تنتظر تدقيق المخزن.
func (s *Service) Return(ctx context.Context, by core.Actor, id, name string, body io.Reader) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM tool_custody WHERE id::text = $1 AND account_id = $2 FOR UPDATE`, id, by.ID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "العهدة مو موجودة"}
		}
		if err != nil {
			return err
		}
		if status != "out" {
			return uerr{Msg: "الأداة سلّمتها وتنتظر التدقيق"}
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "tools", Purpose: "custody_return", Action: ActMine, Name: name, Body: body, Kinds: files.Images})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tool_custody SET status = 'returning', photo_id = $2, returned_at = now() WHERE id::text = $1`, id, ref.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, "custody", id, "returning", "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMine, "tool_custody", id, map[string]any{"status": "returning"}, "") // مراجعة 12-04 (ثانية)
	})
}

// Verify (١.٥) عضو المخزن يدقق: صحيح = ترجع للمخزن (+1 بالضبط)، مو صحيح = ترجع لعهدة الموظف ويا السبب. ما يدقق إرجاع نفسه.
func (s *Service) Verify(ctx context.Context, by core.Actor, id string, ok bool, reason string) error {
	if !ok {
		var err error
		if reason, err = reasonOK(reason); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var tool, account, status string
		err := tx.QueryRowContext(ctx, `SELECT tool_id, account_id, status FROM tool_custody WHERE id::text = $1 FOR UPDATE`, id).Scan(&tool, &account, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "العهدة مو موجودة"}
		}
		if err != nil {
			return err
		}
		if status != "returning" {
			return uerr{Msg: "التدقيق للأداة المسلّمة بس"}
		}
		if account == by.ID {
			return uerr{Msg: "ما تدقق إرجاع نفسك — عضو مخزن ثاني يدققه"}
		}
		if ok {
			if _, err := tx.ExecContext(ctx, `UPDATE tool_custody SET status = 'returned', verified_by = $2, verified_at = now() WHERE id::text = $1`, id, by.ID); err != nil {
				return err
			}
			if err := move(ctx, tx, tool, 1, "custody_in", id, "", by.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE tool_custody SET status = 'out', returned_at = NULL WHERE id::text = $1`, id); err != nil {
				return err
			}
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: account, Category: "tools", Title: "إرجاع الأداة ما انقبل: " + reason, Link: "/me/tools", High: true}); err != nil {
				return err
			}
		}
		if err := event(ctx, tx, "custody", id, map[bool]string{true: "verified", false: "rejected"}[ok], reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActStore, "tool_custody", id, map[string]any{"ok": ok}, reason)
	})
}

// CustodyPhoto صورة الإرجاع — لصاحب العهدة أو المخزن.
func (s *Service) CustodyPhoto(ctx context.Context, id string, owner string) (string, error) {
	var photo sql.NullString
	q := `SELECT photo_id FROM tool_custody WHERE id::text = $1`
	args := []any{id}
	if owner != "" {
		q += ` AND account_id::text = $2`
		args = append(args, owner)
	}
	err := s.DB.QueryRowContext(ctx, q, args...).Scan(&photo)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !photo.Valid) {
		return "", httpx.NotFound{Msg: "الصورة مو موجودة"}
	}
	return photo.String, err
}

// ═══ ٤.١ ملخص المخازن اليومي (مرة باليوم بعد 11 الصبح) ═══

// holders أصحاب الفعل اليوم — **يوم بغداد** (current_date بالقاعدة = UTC، وبين 00:00 و03:00 بغداد يطلع اليوم اللي فات).
// StorePage صفحة المخزن (tools.store) — تبليغات حاملي tools.store تودي هنا، مو «العُدد» (tools.kits) (مراجعة الهجوم C32).
const StorePage = "/admin/tool-store"

func holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $1)`, string(act), clock.Day(time.Now()))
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

type Summary struct {
	OldRequests     int `json:"oldRequests"`     // معلّقة +3 أيام
	UrgentShortages int `json:"urgentShortages"` // نواقص عاجلة
	OverdueCustody  int `json:"overdueCustody"`  // عهدة فات وقت إرجاعها
	BelowMin        int `json:"belowMin"`        // مواد المخزن تحت حدها (المخزن ٢.٤)
}

func (s *Service) DailySummary(ctx context.Context) (Summary, bool, error) {
	var sum Summary
	sent := false
	now := s.now().In(clock.Baghdad)
	if now.Hour() < 11 {
		return sum, false, nil
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		day := s.today()
		if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM tool_requests WHERE status IN ('pending','approved') AND created_at < now() - interval '3 days'),
			(SELECT count(*) FROM tool_shortages sh WHERE sh.status = 'open' AND `+priorityExpr+` = 'urgent'),
			(SELECT count(*) FROM tool_custody WHERE status = 'out' AND due_at < now())`, day).Scan(&sum.OldRequests, &sum.UrgentShortages, &sum.OverdueCustody); err != nil {
			return err
		}
		var err error
		if sum.BelowMin, err = stock.BelowMin(ctx, tx); err != nil {
			return err
		}
		if sum.OldRequests+sum.UrgentShortages+sum.OverdueCustody+sum.BelowMin == 0 {
			return nil
		}
		to, err := holders(ctx, tx, ActStore)
		if err != nil {
			return err
		}
		title := fmt.Sprintf("ملخص المخازن: %d طلب معلّق +3 أيام · %d نقص عاجل · %d عهدة فات وقتها · %d مادة تحت حدها", sum.OldRequests, sum.UrgentShortages, sum.OverdueCustody, sum.BelowMin)
		for _, a := range to {
			res, err := tx.ExecContext(ctx, `INSERT INTO notifications (account_id, category, title, link, priority, event_key) VALUES ($1, 'tools', $2, $4, 'normal', $3)
				ON CONFLICT (account_id, event_key) WHERE event_key IS NOT NULL DO NOTHING`, a, title, "tools-daily:"+clock.Format(day), StorePage)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				sent = true
			}
		}
		return nil
	})
	return sum, sent, err
}

func (s *Service) unitOf(ctx context.Context, tx *sql.Tx, account string) (string, error) {
	var u string
	err := tx.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, s.today(), account).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — الطلب يمشي بمسار وحدتك"}
	}
	return u, err
}
