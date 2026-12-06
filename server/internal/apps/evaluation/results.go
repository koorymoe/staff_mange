package evaluation

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/lib/pq"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func (s *Service) monthOr(month string) (time.Time, error) {
	if month == "" {
		d := s.today()
		return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC), nil
	}
	return parseMonth(month)
}

// MyScore (٠.٨) تقييمي بالتفصيل وترتيبي بمجموعتي — بلا أسماء غيري.
func (s *Service) MyScore(ctx context.Context, by core.Actor, month string) (Result, error) {
	m, err := s.monthOr(month)
	if err != nil {
		return Result{}, err
	}
	rs, err := s.Compute(ctx, m)
	if err != nil {
		return Result{}, err
	}
	for _, r := range rs {
		if r.AccountID == by.ID {
			return r, nil
		}
	}
	return Result{}, httpx.NotFound{Msg: "ما تنقيّم"}
}

// Results (٠.٨) المدير: موظفين وحداته · بنطاق عام: الكل.
func (s *Service) Results(ctx context.Context, by core.Actor, sc core.Scope, month string) ([]Result, error) {
	m, err := s.monthOr(month)
	if err != nil {
		return nil, err
	}
	rs, err := s.Compute(ctx, m)
	if err != nil {
		return nil, err
	}
	if !by.IsOwner { // ٧.١ الهدف مشتق من الراتب — المبالغ للمالك بس؛ المدير يشوف النسبة وأثرها
		for i := range rs {
			if mo := rs[i].Money; mo != nil {
				c := *mo
				c.Target, c.Brought = nil, nil // L1: مخفي = null مو صفر
				rs[i].Money = &c
			}
		}
	}
	if sc.All {
		return rs, nil
	}
	in := map[string]bool{}
	rows, err := s.DB.QueryContext(ctx, `SELECT account_id FROM org_effective_assignments($1) WHERE unit_id = ANY($2::uuid[])`, s.today(), pq.Array(sc.UnitIDs()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		in[id] = true
	}
	out := []Result{}
	for _, r := range rs {
		if in[r.AccountID] {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

type WeightsView struct {
	Group   Group  `json:"group"`
	From    string `json:"from"`
	Items   []Item `json:"items"`
	Members int    `json:"members"`
}

// Weights الأوزان السارية لكل مجموعة بشهر.
func (s *Service) Weights(ctx context.Context, month string) ([]WeightsView, error) {
	m, err := s.monthOr(month)
	if err != nil {
		return nil, err
	}
	ws, err := s.weights(ctx, m)
	if err != nil {
		return nil, err
	}
	people, err := s.members(ctx)
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, p := range people {
		count[p.Group]++
	}
	out := []WeightsView{}
	for _, g := range Groups {
		var from sql.NullTime
		if err := s.DB.QueryRowContext(ctx, `SELECT max(valid_from) FROM eval_weights WHERE group_code = $1 AND valid_from <= $2`, g.Code, m).Scan(&from); err != nil {
			return nil, err
		}
		v := WeightsView{Group: g, Items: ws[g.Code], Members: count[g.Code]}
		if v.Items == nil {
			v.Items = []Item{}
		}
		if from.Valid {
			v.From = fmtMonth(from.Time)
		}
		out = append(out, v)
	}
	return out, nil
}

type WeightsIn struct {
	From    string         `json:"from"`
	Weights map[string]int `json:"weights"`
}

// SetWeights (٠.٣) أوزان جديدة لمجموعة من شهر (هالشهر أو بعده). المجموع 80 (البنود) — الـ20 للملاحظات.
func (s *Service) SetWeights(ctx context.Context, by core.Actor, group string, in WeightsIn) error {
	if _, ok := groupOf(group); !ok {
		return httpx.NotFound{Msg: "المجموعة مو موجودة"}
	}
	from, err := parseMonth(in.From)
	if err != nil {
		return err
	}
	if cur, _ := s.monthOr(""); from.Before(cur) {
		return uerr{Msg: "الأوزان من هالشهر أو بعده — الأشهر اللي فاتت ما تتغير"}
	}
	total := 0
	for k, w := range in.Weights {
		if _, ok := ItemAr[k]; !ok || k == "projects_all" {
			return uerr{Msg: "بند مو معروف: " + k}
		}
		if w < 0 || w > 80 {
			return uerr{Msg: "الوزن من 0 لـ80"}
		}
		total += w
	}
	if total != 80 {
		return uerr{Msg: fmt.Sprintf("مجموع الأوزان لازم 80 (هسه %d) — الـ20 للملاحظات", total)}
	}
	keys := make([]string, 0, len(in.Weights))
	for k := range in.Weights {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM eval_weights WHERE group_code = $1 AND valid_from = $2)`, group, from).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return uerr{Msg: "اكو أوزان لهالمجموعة من هالشهر — اختار شهر بعده"}
		}
		for _, k := range keys {
			if _, err := tx.ExecContext(ctx, `INSERT INTO eval_weights (group_code, item, weight, valid_from, set_by) VALUES ($1, $2, $3, $4, $5)`, group, k, in.Weights[k], from, by.ID); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActWeights, "eval_weights", group, map[string]any{"from": in.From, "weights": in.Weights}, "")
	})
}

// SetMember (٠.٣) مجموعة الموظف (بدل المقترحة من منصبه).
func (s *Service) SetMember(ctx context.Context, by core.Actor, account, group string) error {
	if _, ok := groupOf(group); !ok && group != Exempt {
		return uerr{Msg: "المجموعة مو معروفة"}
	}
	if _, err := staffMember(ctx, s.DB, account, ""); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO eval_members (account_id, group_code, set_by) VALUES ($1, $2, $3)
			ON CONFLICT (account_id) DO UPDATE SET group_code = $2, set_by = $3, set_at = now()`, account, group, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWeights, "eval_member", account, map[string]any{"group": group}, "")
	})
}

// Members (المالك) كل موظف ومجموعته (المحددة أو المقترحة).
func (s *Service) Members(ctx context.Context) ([]Result, error) {
	rs, err := s.members(ctx)
	if rs == nil {
		rs = []Result{}
	}
	return rs, err
}
