package workflow

import (
	"context"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// RemindAfter القديم (changelog 146): «🔔 ذكّر المدير» للطلب اللي صارله يومين ما انحسم — مرة باليوم.
const RemindAfter = 48 * time.Hour

// Remind صاحب الطلب يذكّر اللي الطلب عندهم هسه (كرسي الخطوة الحالية، أو المالك).
func (s *Service) Remind(ctx context.Context, by core.Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, _, _, err := lock(ctx, tx, id)
	if err == errNotYours || (err == nil && (r.RequestedBy != by.ID || r.Status != "pending")) {
		return httpx.NotFound{Msg: "الطلب مو موجود أو مسكّر"}
	}
	if err != nil {
		return err
	}
	var created time.Time
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM workflow_requests WHERE id = $1`, r.ID).Scan(&created); err != nil {
		return err
	}
	now := s.Now()
	if now.Sub(created) < RemindAfter {
		return uerr{Msg: "التذكير بعد يومين من الطلب"}
	}
	day := clock.Format(clock.Day(now))
	key := "wf-remind:" + r.ID + ":" + day
	var to []string
	if r.StepPos.Valid {
		hs, err := s.holders(ctx, tx, r.StepPos.String)
		if err != nil {
			return err
		}
		to = without(without(hs, r.RequestedBy), r.OpenedBy)
	}
	if len(to) == 0 {
		o, err := ownerID(ctx, tx)
		if err != nil {
			return err
		}
		if o != "" && o != by.ID {
			to = []string{o}
		}
	}
	if len(to) == 0 { // مراجعة 12-04: چان يگول «وصل» وما وصل لأحد (وبلا حد باليوم)
		return uerr{Msg: "ماكو أحد يستلم التذكير هسه — الكرسي فاضي"}
	}
	var done bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE account_id = ANY($1::uuid[]) AND event_key = $2 || ':' || account_id::text)`, pq.Array(to), key).Scan(&done); err != nil {
		return err
	}
	if done {
		return uerr{Msg: "ذكّرت اليوم — باچر تكدر تذكّر مرة ثانية"}
	}
	for _, a := range to {
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "approval", High: true,
			Title: "🔔 تذكير: طلب ينتظر قرارك من يومين أو أكثر — " + r.Title, Link: "/me/approvals", CreatedBy: by.ID,
			EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActMine, TargetType: "workflow_request", TargetID: r.ID, Changes: map[string]any{"reminded": len(to)}})); err != nil {
		return err
	}
	return tx.Commit()
}
