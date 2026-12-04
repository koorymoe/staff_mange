package training

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// SkillPassScore ٥.٣ تقرير نقص المهارة بتقييم 3+ ← المهارة تنحسب «يكدر».
const SkillPassScore = 3

// GapLookback ١.٥ نقص المهارة: اللي اشتغل بآخر 90 يوم (القديم).
const GapLookback = 90 * 24 * time.Hour

// Gaps ١.٥ يولّد اقتراحات نقص المهارة: كادر حجز منجز بآخر 90 يوم على خدمة تحتاج مهارة ما عنده «يكدر» بيها.
// اقتراح (ينلغي بسبب)، ما يتكرر، وما يبلّغ أحد (يطلع بقائمة الماتشينغ). المالك ما ينحسب.
func (s *Service) Gaps(ctx context.Context) (int, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO training_needs (account_id, kind, topic, reason, booking_id, skill_id, created_at)
		SELECT DISTINCT ON (k.account_id, sk.id) k.account_id, 'skill_gap', left(sk.name_ar, 200),
			left('اشتغل على «' || sv.name_ar || '» بحجز ' || b.code || ' وما عنده مهارة «' || sk.name_ar || '» بالنظام', 1500), b.id, sk.id, $2
		FROM booking_crew k JOIN accounts a ON a.id = k.account_id AND a.active AND NOT a.is_owner
		JOIN bookings b ON b.id = k.booking_id AND b.done_at > $1
		JOIN booking_lines l ON l.booking_id = b.id AND l.removed_at IS NULL
		JOIN services sv ON sv.id = l.service_id
		JOIN settings_items sk ON sk.id = ANY(sv.skills) AND sk.kind = 'skills' AND sk.active
		WHERE k.removed_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM employee_skills es WHERE es.account_id = k.account_id AND es.skill_id = sk.id AND es.can_perform)
		AND NOT EXISTS (SELECT 1 FROM training_needs n WHERE n.account_id = k.account_id AND n.skill_id = sk.id AND (n.status IN ('open','in_training') OR (n.status = 'dismissed' AND NOT n.auto_closed)))
		ORDER BY k.account_id, sk.id, b.done_at DESC
		ON CONFLICT DO NOTHING`, s.now().Add(-GapLookback), s.now())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

type Skill struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CanPerform *bool      `json:"canPerform"` // nil = ما انحدد
	Note       *string    `json:"note"`
	SetBy      *string    `json:"setBy"`
	SetAt      *time.Time `json:"setAt"`
}

// Skills ٥.١ مهارات موظف: كل قائمة «مهارات الفنيين» الفعّالة ويا حالته بكل وحدة.
func (s *Service) Skills(ctx context.Context, account string) ([]Skill, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sk.id, sk.name_ar, es.can_perform, es.note, b.display_name, es.set_at
		FROM settings_items sk LEFT JOIN employee_skills es ON es.skill_id = sk.id AND es.account_id::text = $1 LEFT JOIN accounts b ON b.id = es.set_by
		WHERE sk.kind = 'skills' AND (sk.active OR es.can_perform) ORDER BY sk.sort_order, sk.name_ar`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Skill{}
	for rows.Next() {
		var x Skill
		if err := rows.Scan(&x.ID, &x.Name, &x.CanPerform, &x.Note, &x.SetBy, &x.SetAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetSkill ٥.٢ وحدة التدريب تحدد: يكدر / ما يكدر (بملاحظة اختيارية). ما يحدد لنفسه. «يكدر» يسكّر اقتراح نقصها المفتوح.
func (s *Service) SetSkill(ctx context.Context, by core.Actor, account, skill string, can bool, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	if account == by.ID {
		return httpx.NotFound{Msg: "مو موجود"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active AND NOT is_owner)
			AND EXISTS (SELECT 1 FROM settings_items WHERE id::text = $2 AND kind = 'skills' AND (active OR NOT $3))`, account, skill, can).Scan(&ok); err != nil { // مراجعة: الموقوفة تنشال «ما يكدر» بس
			return err
		}
		if !ok {
			return httpx.NotFound{Msg: "الموظف أو المهارة مو موجودة"}
		}
		var n any
		if note != "" {
			n = note
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO employee_skills (account_id, skill_id, can_perform, note, set_by, set_at) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (account_id, skill_id) DO UPDATE SET can_perform = EXCLUDED.can_perform, set_by = EXCLUDED.set_by, set_at = EXCLUDED.set_at,
				note = CASE WHEN EXCLUDED.note IS NULL AND employee_skills.can_perform = EXCLUDED.can_perform THEN employee_skills.note ELSE EXCLUDED.note END`,
			account, skill, can, n, by.ID, s.now()); err != nil { // مراجعة: الضغط بلا ملاحظة ما يمسح الملاحظة (إلا إذا انقلبت الحالة)
			return err
		}
		if can {
			if _, err := tx.ExecContext(ctx, `UPDATE training_needs SET status = 'dismissed', dismiss_note = 'انحددت المهارة «يكدر»', dismissed_by = $3, auto_closed = true
				WHERE account_id::text = $1 AND skill_id::text = $2 AND kind = 'skill_gap' AND status = 'open'`, account, skill, by.ID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "employee_skill", TargetID: account, Changes: map[string]any{"skill": skill, "canPerform": can}, Reason: note}))
	})
}

// skillAfterReport ٥.٣ تقرير نقص مهارة بتقييم 3+ ← المهارة «يكدر» (داخل معاملة التقرير).
func (s *Service) skillAfterReport(ctx context.Context, tx *sql.Tx, by core.Actor, id string, score int) error {
	if score < SkillPassScore {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO employee_skills (account_id, skill_id, can_perform, note, set_by, set_at)
		SELECT account_id, skill_id, true, 'من تقرير التدريب', $2, $3 FROM training_needs WHERE id = $1 AND kind = 'skill_gap'
		ON CONFLICT (account_id, skill_id) DO UPDATE SET can_perform = true, note = EXCLUDED.note, set_by = EXCLUDED.set_by, set_at = EXCLUDED.set_at`, id, by.ID, s.now())
	return err
}
