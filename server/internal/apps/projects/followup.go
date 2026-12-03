package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٥.٢ المواد وكلفتها مقابل العقد ═══

type MaterialLine struct {
	Source  string     `json:"source"` // stock (صرف من المخزن) · purchase (شراء نص حر) · voucher (سند صرف)
	Item    string     `json:"item"`
	Qty     float64    `json:"qty"`
	Unit    *int64     `json:"unitCost"` // nil = ماكو كلفة مسجلة (استلام بلا سعر)
	Total   int64      `json:"total"`
	Ref     *string    `json:"ref"`
	At      *time.Time `json:"at"`
	NoPrice bool       `json:"noPrice,omitempty"`
}

type Materials struct {
	Lines    []MaterialLine `json:"lines"`
	Cost     int64          `json:"cost"`
	Value    *int64         `json:"value"`        // قيمة العقد
	Margin   *int64         `json:"margin"`       // القيمة − الكلفة
	Open     []string       `json:"openRequests"` // طلبات مواد مفتوحة للمشروع (أرقامها)
	NoPrices int            `json:"noPrices"`     // مواد صرفت بلا كلفة مسجلة
}

// ExtraCost (الأموال ٥.٣) كلفة ثانية على المشروع (سندات الصرف) — تطبيق الأموال يسجلها بـinit.
var ExtraCost func(ctx context.Context, tx *sql.Tx, project string) ([]MaterialLine, error)

// materials (٥.٢) الكلفة = المصروف من المخزن للمشروع بآخر كلفة استلام للمادة قبل الصرف + المشتريات النص الحر للمشروع.
func materials(ctx context.Context, tx *sql.Tx, project string) (Materials, error) {
	m := Materials{Lines: []MaterialLine{}, Open: []string{}}
	rows, err := tx.QueryContext(ctx, `SELECT p.name_ar, -m.qty, (SELECT r.unit_cost FROM stock_moves r WHERE r.product_id = m.product_id AND r.kind = 'receive' AND r.unit_cost IS NOT NULL AND r.at <= m.at ORDER BY r.at DESC LIMIT 1),
		m.ref, m.at FROM stock_moves m JOIN stock_products p ON p.id = m.product_id WHERE m.project_id = $1 AND m.kind = 'issue' ORDER BY m.at`, project)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var l MaterialLine
		var at time.Time
		if err := rows.Scan(&l.Item, &l.Qty, &l.Unit, &l.Ref, &at); err != nil {
			rows.Close()
			return m, err
		}
		l.Source, l.At = "stock", &at
		if l.Unit != nil {
			l.Total = int64(float64(*l.Unit)*l.Qty + 0.5)
		} else {
			l.NoPrice = true
			m.NoPrices++
		}
		m.Cost += l.Total
		m.Lines = append(m.Lines, l)
	}
	rows.Close()
	rows, err = tx.QueryContext(ctx, `SELECT l.description, l.provided_qty::float8, l.provided_price, r.code, l.done_at FROM material_lines l JOIN material_requests r ON r.id = l.request_id
		WHERE r.project_id = $1 AND l.done AND l.product_id IS NULL AND l.provided_qty > 0 ORDER BY l.done_at`, project)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var l MaterialLine
		var price int64
		var code string
		var at time.Time
		if err := rows.Scan(&l.Item, &l.Qty, &price, &code, &at); err != nil {
			rows.Close()
			return m, err
		}
		l.Source, l.Unit, l.Ref, l.At = "purchase", &price, &code, &at
		l.Total = int64(float64(price)*l.Qty + 0.5)
		m.Cost += l.Total
		m.Lines = append(m.Lines, l)
	}
	rows.Close()
	if ExtraCost != nil { // الأموال ٥.٣: سندات الصرف للمشروع
		extra, err := ExtraCost(ctx, tx, project)
		if err != nil {
			return m, err
		}
		for _, l := range extra {
			m.Cost += l.Total
			m.Lines = append(m.Lines, l)
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT code FROM material_requests WHERE project_id = $1 AND status IN ('new','approval','buying') ORDER BY created_at`, project)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return m, err
		}
		m.Open = append(m.Open, c)
	}
	rows.Close()
	v, _, err := contractValue(ctx, tx, project)
	if err != nil {
		return m, err
	}
	if v != nil {
		margin := *v - m.Cost
		m.Value, m.Margin = v, &margin
	}
	return m, nil
}

func (s *Service) Materials(ctx context.Context, by core.Actor, id string) (Materials, error) {
	var m Materials
	err := s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, viewAccess)
		if err != nil {
			return err
		}
		m, err = materials(ctx, tx, h.id)
		return err
	})
	return m, err
}

// ═══ ٦.١ الواكف ═══

type FollowRow struct {
	Project
	Idle      int        `json:"idleDays"` // أيام بلا حركة
	Stalled   bool       `json:"stalled"`
	Deadline  *time.Time `json:"deadline"` // المهلة المفتوحة
	Watched   bool       `json:"watched"`  // 👁️ المراقب متابع
	Escalated int        `json:"escalations"`
}

// Followup (٦) المشاريع المفتوحة ويا أيام بلا حركة، والواكف (بلا حركة stall_days، ومو بانتظار الزبون)، والمهلة والمتابعة.
func (s *Service) Followup(ctx context.Context, by core.Actor, stalledOnly bool) ([]FollowRow, error) {
	var stall int
	if err := s.DB.QueryRowContext(ctx, `SELECT stall_days FROM projects_config WHERE id = 1`).Scan(&stall); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+strings.Replace(projCols, "p.id, p.code,", `GREATEST(0, ($1::date - (p.last_move_at AT TIME ZONE 'Asia/Baghdad')::date)),
		(SELECT d.due FROM project_deadlines d WHERE d.project_id = p.id AND d.status = 'open'),
		EXISTS (SELECT 1 FROM project_watchers w WHERE w.project_id = p.id AND w.active),
		(SELECT count(*) FROM project_escalations x WHERE x.project_id = p.id),
		p.id, p.code,`, 1)+` WHERE p.status IN ('active','hold') ORDER BY p.last_move_at LIMIT 500`, s.today())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FollowRow{}
	for rows.Next() {
		var f FollowRow
		var idle, esc int
		var due *time.Time
		var watched bool
		x, err := scanProject(prefixScanner{rows, []any{&idle, &due, &watched, &esc}})
		if err != nil {
			return nil, err
		}
		f.Project, f.Idle, f.Deadline, f.Watched, f.Escalated = x, idle, due, watched, esc
		f.Stalled = x.Status == "active" && idle >= stall
		if stalledOnly && !f.Stalled {
			continue
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// prefixScanner يقرا أعمدة إضافية قبل أعمدة المشروع.
type prefixScanner struct {
	rows  *sql.Rows
	extra []any
}

func (p prefixScanner) Scan(dst ...any) error { return p.rows.Scan(append(p.extra, dst...)...) }

// StallSweep (٦.١) المشروع الماشي بلا حركة stall_days ← رئيس إدارة المشاريع وصاحبه، مرة لكل وقفة.
// وكذلك (٦.٢) المهلة اللي فاتت: إذا صار تحرّك بعدها = انلتزمت، وإلا فاتت ← صاحبه واللي حطها.
func (s *Service) StallSweep(ctx context.Context) (stalled, missed int, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT p.id, p.code, p.owner_id, p.last_move_at, c.stall_days FROM projects p CROSS JOIN projects_config c
			WHERE p.status = 'active' AND p.last_move_at < $1::timestamptz - make_interval(days => c.stall_days)`, s.now())
		if err != nil {
			return err
		}
		type st struct {
			id, code, owner string
			last            time.Time
			days            int
		}
		var list []st
		for rows.Next() {
			var x st
			if err := rows.Scan(&x.id, &x.code, &x.owner, &x.last, &x.days); err != nil {
				rows.Close()
				return err
			}
			list = append(list, x)
		}
		rows.Close()
		for _, x := range list {
			// مفتاح التبليغ بآخر حركة: نفس الوقفة ما تتكرر، والوقفة الجديدة بعد حركة تنبّه من جديد
			if err := s.notifyHeads(ctx, tx, fmt.Sprintf("المشروع %s واكف — بلا حركة من %d يوم أو أكثر", x.code, x.days), "/admin/projects?id="+x.id,
				fmt.Sprintf("prj-stall:%s:%d", x.id, x.last.Unix()), x.owner); err != nil {
				return err
			}
			stalled++
		}
		rows, err = tx.QueryContext(ctx, `SELECT d.id, d.project_id, p.code, p.owner_id, d.by_id, p.last_move_at > d.at FROM project_deadlines d JOIN projects p ON p.id = d.project_id
			WHERE d.status = 'open' AND d.due < $1::date FOR UPDATE OF d`, s.today())
		if err != nil {
			return err
		}
		type dl struct {
			id, project, code, owner, setter string
			moved                            bool
		}
		var dls []dl
		for rows.Next() {
			var x dl
			if err := rows.Scan(&x.id, &x.project, &x.code, &x.owner, &x.setter, &x.moved); err != nil {
				rows.Close()
				return err
			}
			dls = append(dls, x)
		}
		rows.Close()
		for _, x := range dls {
			to := "met"
			if !x.moved {
				to = "missed"
			}
			if _, err := tx.ExecContext(ctx, `UPDATE project_deadlines SET status = $2, closed_at = now() WHERE id = $1`, x.id, to); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, to_v) VALUES ($1, 'deadline', $2)`, x.project, to); err != nil {
				return err
			}
			if to == "missed" {
				if err := notifyAll(ctx, tx, []string{x.owner, x.setter}, "فاتت مهلة المشروع "+x.code+" بلا حركة", "/admin/projects?id="+x.project, "prj-missed:"+x.id); err != nil {
					return err
				}
				missed++
			}
		}
		return nil
	})
	return stalled, missed, err
}

// ═══ ٦.٢ المراقبة: مهلة · تصعيد · متابع — بلا نقاط ═══

// SetDeadline مهلة لصاحب المشروع (موعد + شنو المطلوب). وحدة مفتوحة بكل وقت.
func (s *Service) SetDeadline(ctx context.Context, by core.Actor, id, due, note string) error {
	note = strings.TrimSpace(note)
	d, err := clock.ParseDay(due)
	if err != nil || d.Before(s.today()) {
		return uerr{Msg: "موعد المهلة غلط (ما يكون بالماضي)"}
	}
	if l := utf8.RuneCountInString(note); l < 3 || l > 500 {
		return uerr{Msg: "اكتب شنو المطلوب بالمهلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.monitored(ctx, tx, by, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_deadlines (project_id, due, note, by_id) VALUES ($1, $2, $3, $4)`, h.id, d, note, by.ID); err != nil {
			if strings.Contains(err.Error(), "project_deadlines_one") {
				return uerr{Msg: "اكو مهلة مفتوحة على المشروع"}
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, to_v, note, by_id) VALUES ($1, 'deadline_set', $2, $3, $4)`, h.id, due, note, by.ID); err != nil {
			return err
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: h.owner, Category: "projects", High: true,
			Title: "⏰ مهلة على المشروع " + h.code + " لحد " + due + ": " + note, Link: "/admin/projects?id=" + h.id}); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMonitor, h.id, map[string]any{"deadline": due}, note)
	})
}

// Escalate 📌 تصعيد لمدير الهندسية (أعلى كرسي بوحدة eng) والمالك وصاحب المشروع.
func (s *Service) Escalate(ctx context.Context, by core.Actor, id, note string) error {
	note, err := reasonOK(note)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.monitored(ctx, tx, by, id)
		if err != nil {
			return err
		}
		var eid int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO project_escalations (project_id, note, by_id) VALUES ($1, $2, $3) RETURNING id`, h.id, note, by.ID).Scan(&eid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, note, by_id) VALUES ($1, 'escalation', $2, $3)`, h.id, note, by.ID); err != nil {
			return err
		}
		to := []string{h.owner}
		rows, err := tx.QueryContext(ctx, `WITH e AS (SELECT e.account_id, p.authority_rank FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
				JOIN org_units u ON u.id = e.unit_id JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = 'eng')
			SELECT account_id FROM e WHERE authority_rank = (SELECT max(authority_rank) FROM e)
			UNION SELECT id FROM accounts WHERE is_owner AND active`, s.today())
		if err != nil {
			return err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return err
			}
			to = append(to, v)
		}
		rows.Close()
		if err := notifyAll(ctx, tx, to, "📌 تصعيد على المشروع "+h.code+": "+note, "/admin/projects?id="+h.id, fmt.Sprintf("prj-esc:%d", eid)); err != nil {
			return err
		}
		return record(ctx, tx, by, ActMonitor, h.id, map[string]any{"escalation": eid}, note)
	})
}

// Watch «👁️ المراقب متابع» يشغّل أو يطفّي.
func (s *Service) Watch(ctx context.Context, by core.Actor, id string, on bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, err := s.monitored(ctx, tx, by, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO project_watchers (project_id, account_id, active) VALUES ($1, $2, $3)
			ON CONFLICT (project_id, account_id) DO UPDATE SET active = $3, at = now()`, h.id, by.ID, on)
		return err
	})
}

// monitored المشروع المفتوح للمراقبة (أي مشروع ماشي أو بانتظار الزبون).
func (s *Service) monitored(ctx context.Context, tx *sql.Tx, by core.Actor, id string) (head, error) {
	var h head
	err := tx.QueryRowContext(ctx, `SELECT id, code, owner_id, status FROM projects WHERE id::text = $1 FOR UPDATE`, id).Scan(&h.id, &h.code, &h.owner, &h.status)
	if errors.Is(err, sql.ErrNoRows) {
		return h, httpx.NotFound{Msg: "المشروع مو موجود"}
	}
	if err != nil {
		return h, err
	}
	if h.status != "active" && h.status != "hold" {
		return h, uerr{Msg: "المشروع " + StatusAr[h.status]}
	}
	return h, nil
}
