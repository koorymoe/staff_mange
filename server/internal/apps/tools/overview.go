package tools

import (
	"context"
	"time"
)

// ═══ متابعة الجرد بشكل «جرد الأدوات» القديم (12-10): قراءة بس ═══

type CheckRow struct {
	AccountID string    `json:"accountId"`
	Account   string    `json:"account"`
	At        time.Time `json:"at"`
	Lines     int       `json:"lines"`
	Missing   int       `json:"missing"`
}

type PersonalRow struct {
	AccountID string `json:"accountId"`
	Account   string `json:"account"`
	Tool      string `json:"tool"`
	Qty       int    `json:"qty"`
}

type Overview struct {
	Day      string        `json:"day"`
	Checks   []CheckRow    `json:"checks"`
	Personal []PersonalRow `json:"personal"`
	Requests []Request     `json:"requests"`
	Custody  []Custody     `json:"custody"`
}

// Overview جرد اليوم (منو جرد وشكد ناقصه)، والأدوات الخاصة، والطلبات، والعهدة المفتوحة.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	day := s.today()
	o := Overview{Day: day.Format("2006-01-02"), Checks: []CheckRow{}, Personal: []PersonalRow{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.account_id, a.display_name, c.at, count(l.tool_id),
		COALESCE(sum(GREATEST(l.expected - l.present, 0)), 0)
		FROM tool_checks c JOIN accounts a ON a.id = c.account_id LEFT JOIN tool_check_lines l ON l.check_id = c.id
		WHERE c.day = $1 GROUP BY c.account_id, a.display_name, c.at ORDER BY 5 DESC, c.at`, day)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var c CheckRow
		if err := rows.Scan(&c.AccountID, &c.Account, &c.At, &c.Lines, &c.Missing); err != nil {
			rows.Close()
			return o, err
		}
		o.Checks = append(o.Checks, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT p.account_id, a.display_name, t.name_ar, p.qty FROM tool_personal p
		JOIN accounts a ON a.id = p.account_id JOIN tool_items t ON t.id = p.tool_id ORDER BY a.display_name, t.name_ar LIMIT 500`)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var p PersonalRow
		if err := rows.Scan(&p.AccountID, &p.Account, &p.Tool, &p.Qty); err != nil {
			rows.Close()
			return o, err
		}
		o.Personal = append(o.Personal, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	if o.Requests, err = s.requests(ctx, `true`); err != nil {
		return o, err
	}
	o.Custody, err = s.CustodyOpen(ctx)
	return o, err
}
