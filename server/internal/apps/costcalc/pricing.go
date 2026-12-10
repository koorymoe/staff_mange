package costcalc

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// الحاسبات اللي تقبل معادلة. «عام» تنطبق على أي حاسبة ما عدها معادلة خاصة.
var FormulaTargets = []struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}{
	{"general", "عامة (لكل الحاسبات)"},
	{"network", "حاسبة الشبكات"},
	{"camera", "حاسبة الكاميرات"},
}

func validTarget(t string) bool {
	for _, x := range FormulaTargets {
		if x.Code == t {
			return true
		}
	}
	return false
}

type PricingFormula struct {
	ID        string     `json:"id"`
	Target    string     `json:"target"`
	Name      string     `json:"name"`
	Expr      string     `json:"expr"`
	Note      *string    `json:"note"`
	CreatedBy string     `json:"createdBy"`
	CreatedAt time.Time  `json:"createdAt"`
	Active    bool       `json:"active"`
	OffAt     *time.Time `json:"deactivatedAt"`
	Reason    *string    `json:"reason"`
}

type FormulaIn struct {
	Target string `json:"target"`
	Name   string `json:"name"`
	Expr   string `json:"expr"`
	Note   string `json:"note"`
}

// CustomerPrice سعر الزبون حسب المعادلة الفعّالة، يرجع ويا نتيجة الحاسبة.
type CustomerPrice struct {
	Price   *int64 `json:"price"`
	Cost    int64  `json:"cost"`
	Formula string `json:"formula"`
	Target  string `json:"target"`
	Expr    string `json:"expr"`
	Error   string `json:"error,omitempty"`
}

type TryRow struct {
	Cost  int64  `json:"cost"`
	Price *int64 `json:"price"`
	Error string `json:"error,omitempty"`
}

// عينات الفحص قبل الحفظ: المعادلة لازم تنحسب بلا خطأ على كل هذني.
var sampleCosts = []float64{0, 1000, 5000, 9000, 10000, 19000, 25000, 50000, 100000, 250000, 500000, 1000000, 5000000, 20000000}

func (s *Service) Formulas(ctx context.Context) ([]PricingFormula, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, f.target, f.name, f.expr, f.note, a.display_name, f.created_at, f.active, f.deactivated_at, f.reason
		FROM cost_pricing_formulas f JOIN accounts a ON a.id = f.created_by ORDER BY f.active DESC, f.created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PricingFormula{}
	for rows.Next() {
		var f PricingFormula
		if err := rows.Scan(&f.ID, &f.Target, &f.Name, &f.Expr, &f.Note, &f.CreatedBy, &f.CreatedAt, &f.Active, &f.OffAt, &f.Reason); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Try يجرّب معادلة (محفوظة أو لا) على كلف معيّنة — ما يحفظ شي.
func Try(expr string, costs []int64, count float64) ([]TryRow, error) {
	f, err := ParseFormula(expr)
	if err != nil {
		return nil, uerr{Msg: err.Error()}
	}
	if len(costs) > 50 {
		return nil, uerr{Msg: "أكثر شي 50 كلفة بالتجربة"}
	}
	out := make([]TryRow, 0, len(costs))
	for _, c := range costs {
		r := TryRow{Cost: c}
		p, err := f.Price(float64(c), count)
		if err != nil {
			r.Error = err.Error()
		} else {
			r.Price = &p
		}
		out = append(out, r)
	}
	return out, nil
}

// SaveFormula يكتب نسخة جديدة؛ الفعّالة القديمة لنفس الحاسبة تنطفي بنفس المعاملة.
func (s *Service) SaveFormula(ctx context.Context, a core.Actor, in FormulaIn) (string, error) {
	in.Name, in.Expr, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Expr), strings.TrimSpace(in.Note)
	if !validTarget(in.Target) {
		return "", uerr{Msg: "اختار الحاسبة"}
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 120 {
		return "", uerr{Msg: "اسم المعادلة من 2 إلى 120 حرف"}
	}
	if utf8.RuneCountInString(in.Note) > 500 {
		return "", uerr{Msg: "الملاحظة أطول من 500 حرف"}
	}
	f, err := ParseFormula(in.Expr)
	if err != nil {
		return "", uerr{Msg: err.Error()}
	}
	for _, c := range sampleCosts {
		if _, err := f.Price(c, 1); err != nil {
			return "", uerr{Msg: "المعادلة تطلع خطأ لما الكلفة " + money(int64(c)) + ": " + err.Error()}
		}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var oldID, oldExpr string
		err := tx.QueryRowContext(ctx, `SELECT id, expr FROM cost_pricing_formulas WHERE target = $1 AND active FOR UPDATE`, in.Target).Scan(&oldID, &oldExpr)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if oldID != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE cost_pricing_formulas SET active = false, deactivated_at = now(), deactivated_by = $2, reason = 'استُبدلت بنسخة أحدث' WHERE id = $1`, oldID, a.ID); err != nil {
				return err
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO cost_pricing_formulas (target, name, expr, note, created_by) VALUES ($1,$2,$3,NULLIF($4,''),$5) RETURNING id`,
			in.Target, in.Name, in.Expr, in.Note, a.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActFormulas, TargetType: "cost_pricing_formula", TargetID: id,
			Changes: map[string]any{"target": in.Target, "name": in.Name, "expr": in.Expr, "replaced": oldID, "oldExpr": oldExpr}}))
	})
	return id, err
}

func (s *Service) FormulaOff(ctx context.Context, a core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإطفاء (3 حروف أو أكثر)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE cost_pricing_formulas SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id::text = $1 AND active`, id, a.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "المعادلة مو موجودة أو مطفية"}
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActFormulas, TargetType: "cost_pricing_formula", TargetID: id, Reason: reason, Changes: map[string]any{"active": false}}))
	})
}

// priceFor يطبّق معادلة الحاسبة، وإذا ماكو فالعامة. ماكو معادلة = nil.
func (s *Service) priceFor(ctx context.Context, target string, cost int64, count float64) (*CustomerPrice, error) {
	var cp CustomerPrice
	err := s.DB.QueryRowContext(ctx, `SELECT target, name, expr FROM cost_pricing_formulas WHERE active AND target IN ($1, 'general')
		ORDER BY (target = 'general') LIMIT 1`, target).Scan(&cp.Target, &cp.Formula, &cp.Expr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cp.Cost = cost
	f, err := ParseFormula(cp.Expr)
	if err == nil {
		var p int64
		if p, err = f.Price(float64(cost), count); err == nil {
			cp.Price = &p
		}
	}
	if err != nil {
		cp.Error = err.Error()
	}
	return &cp, nil
}

// Price سعر الزبون لكلفة محسوبة برّا (مثل حساب الكلفة العام من الخدمات).
func (s *Service) Price(ctx context.Context, cost int64, count float64) (*CustomerPrice, error) {
	if cost < 0 {
		return nil, uerr{Msg: "الكلفة ما تكون بالسالب"}
	}
	return s.priceFor(ctx, "general", cost, count)
}

func money(n int64) string {
	s := []byte{}
	str := []byte(strings.TrimPrefix(strconv.FormatInt(n, 10), "-"))
	for i, c := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			s = append(s, ',')
		}
		s = append(s, c)
	}
	return string(s)
}
