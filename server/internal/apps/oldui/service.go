package oldui

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/bookings"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// ═══ مسودة التنسيق (الطريق الوحيد للكتابة بهذا التطبيق — القاعدة ٤) ═══

type draft struct {
	BookingID   string
	ConfirmedBy *string
	ConfirmedAt *time.Time
	ScheduledAt *time.Time
	LeaderID    *string
	HelperIDs   []string
	Note        *string
	AppliedAt   *time.Time
}

func (s *Service) drafts(ctx context.Context, ids []string) (map[string]draft, error) {
	out := map[string]draft{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT booking_id, confirmed_by, confirmed_at, scheduled_at, leader_id, helper_ids::text[], note, applied_at
		FROM oldui_coord_drafts WHERE booking_id::text = ANY ($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d draft
		if err := rows.Scan(&d.BookingID, &d.ConfirmedBy, &d.ConfirmedAt, &d.ScheduledAt, &d.LeaderID, pq.Array(&d.HelperIDs), &d.Note, &d.AppliedAt); err != nil {
			return nil, err
		}
		out[d.BookingID] = d
	}
	return out, rows.Err()
}

// editDraft يقفل المسودة (أو يسويها)، يعدّلها بـfn، ويسجل بالتدقيق بنفس المعاملة.
// الحجز لازم موجود وبعده ما انثبّت بـv2 (جديد أو بالانتظار) — بعد التثبيت التعديل يروح لـv2 مباشرة.
func (s *Service) editDraft(ctx context.Context, by core.Actor, booking, what string, fn func(d *draft) error) (draft, error) {
	var d draft
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	var st string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM bookings WHERE id::text = $1 FOR UPDATE`, booking).Scan(&st); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return d, httpx.NotFound{Msg: "الحجز مو موجود"}
		}
		return d, err
	}
	if st != "new" && st != "waiting" {
		return d, httpx.UserError{Msg: "الحجز مثبّت — التعديل من التنسيق مباشرة"}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO oldui_coord_drafts (booking_id, updated_by) VALUES ($1, $2) ON CONFLICT (booking_id) DO NOTHING`, booking, by.ID); err != nil {
		return d, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT booking_id, confirmed_by, confirmed_at, scheduled_at, leader_id, helper_ids::text[], note, applied_at
		FROM oldui_coord_drafts WHERE booking_id = $1 FOR UPDATE`, booking).
		Scan(&d.BookingID, &d.ConfirmedBy, &d.ConfirmedAt, &d.ScheduledAt, &d.LeaderID, pq.Array(&d.HelperIDs), &d.Note, &d.AppliedAt); err != nil {
		return d, err
	}
	if d.AppliedAt != nil {
		return d, httpx.UserError{Msg: "التنسيق انطبق — التعديل من التنسيق مباشرة"}
	}
	before := d
	if err := fn(&d); err != nil {
		return d, err
	}
	for _, id := range append(append([]string{}, d.HelperIDs...), deref(d.LeaderID)) {
		if id == "" {
			continue
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND active)`, id).Scan(&ok); err != nil {
			return d, err
		}
		if !ok {
			return d, httpx.UserError{Msg: "الموظف مو موجود أو موقوف"}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE oldui_coord_drafts SET confirmed_by = $2, confirmed_at = $3, scheduled_at = $4, leader_id = $5, helper_ids = $6::uuid[],
		note = $7, applied_at = $8, updated_by = $9, updated_at = now() WHERE booking_id = $1`,
		booking, d.ConfirmedBy, d.ConfirmedAt, d.ScheduledAt, d.LeaderID, pq.Array(d.HelperIDs), d.Note, d.AppliedAt, by.ID); err != nil {
		return d, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: bookings.ActCoordinate, TargetType: "booking", TargetID: booking,
		Changes: map[string]any{"oldui": what, "before": snap(before), "after": snap(d)}})); err != nil {
		return d, err
	}
	return d, tx.Commit()
}

// markApplied بعد ما خدمة v2 ثبّتت الحجز بنجاح.
func (s *Service) markApplied(ctx context.Context, by core.Actor, booking string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE oldui_coord_drafts SET applied_at = now(), updated_by = $2, updated_at = now() WHERE booking_id::text = $1 AND applied_at IS NULL`, booking, by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: bookings.ActCoordinate, TargetType: "booking", TargetID: booking,
		Changes: map[string]any{"oldui": "applied"}})); err != nil {
		return err
	}
	return tx.Commit()
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func snap(d draft) map[string]any {
	return map[string]any{"confirmedAt": d.ConfirmedAt, "scheduledAt": d.ScheduledAt, "leader": d.LeaderID, "helpers": d.HelperIDs, "note": d.Note}
}
