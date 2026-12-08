package gps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٤ متابعة الاشتراك المنتهي ═══
// المرحلة تنحسب من: أيام من الانتهاء، وآخر اتصال على **نفس الانتهاء** (التجديد يبدي دورة جديدة)، وحالة الشريحة.

const (
	StageGrace    = "grace"    // لسه ما وصل 40 يوم
	StageCallDue  = "call_due" // وصل 40 — الجودة تتصل
	StageWaiting  = "waiting"  // رفض — بمهلة الـ40 الثانية
	StageBurnDue  = "burn_due" // خلصت المهلة الثانية — الشريحة تحتاج حرق
	StageResolved = "resolved" // راح يجدد/يحرّك، أو الشريحة محروقة، أو جهاز بلا شريحة رفض
)

var StageAr = map[string]string{StageGrace: "بفترة السماح", StageCallDue: "مستحق الاتصال", StageWaiting: "بانتظار المهلة الثانية", StageBurnDue: "الشريحة تحتاج حرق", StageResolved: "محسوم"}

type Expired struct {
	Device
	DaysSince   int        `json:"daysSince"`
	LastOutcome *string    `json:"lastOutcome"`
	LastAt      *time.Time `json:"lastAt"`
	Calls       int        `json:"calls"`
	SimID       *string    `json:"simId"`
	SimStatus   *string    `json:"simStatus"`
	Stage       string     `json:"stage"`
	StageAr     string     `json:"stageAr"`
	NextIn      *int       `json:"nextIn"` // أيام للخطوة الجاية
}

// stage القاعدة بمكان واحد (القائمة والفاحص يستعملوها سوة — القديم چان عنده نسختين).
func stage(daysSince int, last *string, lastAt *time.Time, simStatus *string, today time.Time) (string, *int) {
	left := func(n int) *int { return &n }
	switch {
	case simStatus != nil && *simStatus == "burned":
		return StageResolved, nil
	case last != nil && (*last == "will_renew" || *last == "will_move"):
		return StageResolved, nil
	case last != nil && *last == "refused":
		since := int(today.Sub(clock.Day(*lastAt)).Hours() / 24)
		if simStatus == nil { // جهاز بلا شريحة: ماكو شي ينحرق
			return StageResolved, nil
		}
		if since >= CallAfterDays {
			return StageBurnDue, nil
		}
		return StageWaiting, left(CallAfterDays - since)
	case daysSince >= CallAfterDays:
		return StageCallDue, nil
	}
	return StageGrace, left(CallAfterDays - daysSince)
}

// all = ويا المحسوم (المحسوم يتراكم — بدونه الحد يخفي الجديد)
func (s *Service) expired(ctx context.Context, x interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, all bool) ([]Expired, error) {
	today := s.today()
	rows, err := x.QueryContext(ctx, `SELECT d.id, d.code, d.customer_id, c.name, c.phone, d.plan, d.sub_end, d.sim_id, m.number, m.status,
		f.outcome, f.at, (SELECT count(*) FROM gps_followups g WHERE g.device_id = d.id AND g.sub_end = d.sub_end)
		FROM gps_devices d JOIN customers c ON c.id = d.customer_id LEFT JOIN gps_sims m ON m.id = d.sim_id
		-- مراجعة 12-04: «ما رد» ما يمحي رفض قبله — الحاسم آخر جواب حقيقي على نفس الانتهاء
		LEFT JOIN LATERAL (SELECT outcome, at FROM gps_followups g WHERE g.device_id = d.id AND g.sub_end = d.sub_end AND g.outcome <> 'no_answer' ORDER BY g.at DESC LIMIT 1) f ON true
		WHERE d.status = 'delivered' AND d.sub_end < $1
		  AND NOT EXISTS (SELECT 1 FROM gps_renewals r WHERE r.device_id = d.id AND r.status = 'pending')
		  AND ($2 OR (COALESCE(m.status, '') <> 'burned' AND COALESCE(f.outcome, '') NOT IN ('will_renew','will_move')
			-- مراجعة 12-04 (ثانية): رفض على جهاز بلا شريحة = محسوم (ماكو شي ينحرق) — ما يزاحم الجديد
			AND NOT (COALESCE(f.outcome, '') = 'refused' AND d.sim_id IS NULL)))
		ORDER BY d.sub_end LIMIT 2000`, today, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expired{}
	for rows.Next() {
		var e Expired
		var end time.Time
		if err := rows.Scan(&e.ID, &e.Code, &e.CustomerID, &e.Customer, &e.Phone, &e.Plan, &end, &e.SimID, &e.Sim, &e.SimStatus, &e.LastOutcome, &e.LastAt, &e.Calls); err != nil {
			return nil, err
		}
		e.SubEnd, e.PlanAr, e.Status, e.Files = &end, PlanAr[e.Plan], "delivered", []DevFile{}
		e.DaysSince = int(today.Sub(end).Hours() / 24)
		e.Stage, e.NextIn = stage(e.DaysSince, e.LastOutcome, e.LastAt, e.SimStatus, today)
		e.StageAr = StageAr[e.Stage]
		out = append(out, e)
	}
	return out, rows.Err()
}

// Expired القائمة: stage فاضي = الكل غير المحسوم.
func (s *Service) Expired(ctx context.Context, which string) ([]Expired, error) {
	list, err := s.expired(ctx, s.DB, which == "all" || which == StageResolved)
	if err != nil {
		return nil, err
	}
	out := []Expired{}
	for _, e := range list {
		if (which == "" && e.Stage != StageResolved) || which == e.Stage || which == "all" {
			out = append(out, e)
		}
	}
	return out, nil
}

type CallIn struct {
	Outcome string `json:"outcome"`
	Note    string `json:"note"`
}

// LogCall ٤.١ نتيجة الاتصال — للمنتهي بس، وتنحسب على الانتهاء الحالي.
func (s *Service) LogCall(ctx context.Context, by core.Actor, device string, in CallIn) error {
	if OutcomeAr[in.Outcome] == "" {
		return uerr{Msg: "النتيجة: راح يجدد، راح يحرّك، ما يريد، ما رد"}
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st string
		var end sql.NullTime
		err := tx.QueryRowContext(ctx, `SELECT status, sub_end FROM gps_devices WHERE id::text = $1 FOR UPDATE`, device).Scan(&st, &end)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if st != "delivered" || !end.Valid || !end.Time.Before(s.today()) {
			return uerr{Msg: "الاتصال للاشتراك المنتهي بس"}
		}
		if days := int(s.today().Sub(end.Time).Hours() / 24); days < CallAfterDays { // ٤.١ — بدونه المهلة الثانية تقصر
			return uerr{Msg: fmt.Sprintf("بعده بفترة السماح — الاتصال بعد %d يوم", CallAfterDays-days)}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO gps_followups (device_id, outcome, note, sub_end, by_id) VALUES ($1, $2, $3, $4, $5)`, device, in.Outcome, nz(note), end.Time, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActFollowup, "gps_device", device, in, note)
	})
}

type SweepResult struct{ CallDue, BurnDue int }

// Sweep (الفاحص الدوري — ٤.٤): المستحق اتصاله يتبلّغ للجودة مرة وحدة لكل انتهاء، والشريحة اللي خلصت مهلتها تصير «تحتاج حرق» وتتبلّغ لمسؤول الـGPS.
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	err := s.tx(ctx, func(tx *sql.Tx) error {
		list, err := s.expired(ctx, tx, false)
		if err != nil {
			return err
		}
		var calls, burns []Expired
		for _, e := range list {
			switch {
			case e.Stage == StageCallDue && e.Calls == 0:
				calls = append(calls, e)
			case e.Stage == StageBurnDue && e.SimStatus != nil && *e.SimStatus == "in_use":
				burns = append(burns, e)
			}
		}
		if len(calls) > 0 {
			to, err := s.holders(ctx, tx, ActFollowup)
			if err != nil {
				return err
			}
			for _, e := range calls {
				if err := notifyAll(ctx, tx, to, "اشتراك "+e.Code+" ("+e.Customer+") منتهي من "+strconv.Itoa(e.DaysSince)+" يوم — اتصل بيه", "/admin/gps-followup", "gps-call:"+e.ID+":"+clock.Format(*e.SubEnd)); err != nil {
					return err
				}
			}
			res.CallDue = len(calls)
		}
		if len(burns) > 0 {
			to, err := s.holders(ctx, tx, ActManage)
			if err != nil {
				return err
			}
			for _, e := range burns {
				// مراجعة 12-04 (ثانية): نقفل الجهاز أول — تجديد يتوافق بنفس اللحظة نستنّاه، والجملة الجاية تشوف تاريخه الجديد
				if _, err := tx.ExecContext(ctx, `SELECT 1 FROM gps_devices WHERE id = $1 FOR UPDATE`, e.ID); err != nil {
					return err
				}
				// مراجعة 12-04: بنفس الجملة نتأكد ماكو تجديد لحگ (الاشتراك رجع شغّال)، وبتاريخ وتدقيق
				res2, err := tx.ExecContext(ctx, `UPDATE gps_sims SET status = 'needs_burn', needs_burn_at = now() WHERE id = $1 AND status = 'in_use'
					AND NOT EXISTS (SELECT 1 FROM gps_devices d WHERE d.sim_id = gps_sims.id AND d.status = 'delivered' AND d.sub_end >= $2)`, *e.SimID, s.today())
				if err != nil {
					return err
				}
				if n, _ := res2.RowsAffected(); n == 0 {
					continue
				}
				if err := audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: ActManage, TargetType: "gps_sim", TargetID: *e.SimID, Changes: map[string]any{"status": "needs_burn", "device": e.Code}, Reason: "40 يوم بعد رفض التجديد"}); err != nil {
					return err
				}
				if err := notifyAll(ctx, tx, to, "شريحة "+*e.Sim+" ("+e.Code+") تحتاج حرق — الزبون ما يريد يجدد", "/admin/gps?tab=sims", "gps-burn:"+*e.SimID+":"+clock.Format(*e.SubEnd)); err != nil { // مراجعة 12-04 (ثانية): لكل انتهاء — الرفض الثاني ينبّه هم
					return err
				}
			}
			res.BurnDue = len(burns)
		}
		return nil
	})
	return res, err
}
