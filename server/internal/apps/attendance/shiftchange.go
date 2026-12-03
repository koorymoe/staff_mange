package attendance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/db"
)

// ═══ ١.٤ تغيير الشفت ليوم معين بموافقة: حضوره بوقت الشفت الجديد مو تأخير ═══

const ShiftFlow = "attendance.shift_change"

var ActShiftChange = core.Define(core.ActionDef{Code: "attendance.request_shift_change", LabelAr: "يطلب تغيير شفته ليوم معين (بموافقة)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: ShiftFlow, App: "attendance", LabelAr: "تغيير شفت ليوم", OnClose: onShiftClose})
	db.Register(db.Migration{Version: 18, App: "attendance", Name: "shift_changes", SQL: `
CREATE TABLE attendance_shift_changes (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	day         date NOT NULL,
	shift       text NOT NULL CHECK (shift IN ('morning','evening')),
	start_min   smallint NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
	end_min     smallint NOT NULL CHECK (end_min BETWEEN 1 AND 1440),
	reason      text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	workflow_id uuid REFERENCES workflow_requests(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	decided_at  timestamptz,
	CHECK (start_min <> end_min),
	CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX attendance_shift_change_once ON attendance_shift_changes (account_id, day) WHERE status IN ('pending','approved');
CREATE FUNCTION attendance_shift_change_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'attendance: ماكو حذف — اسحب الطلب'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'attendance: الطلب مسكّر وما يتغير'; END IF;
	IF OLD.workflow_id IS NOT NULL AND NEW.workflow_id IS DISTINCT FROM OLD.workflow_id THEN RAISE EXCEPTION 'attendance: مسار الطلب ما يتغير'; END IF;
	IF to_jsonb(NEW) - 'status' - 'decided_at' - 'workflow_id' IS DISTINCT FROM to_jsonb(OLD) - 'status' - 'decided_at' - 'workflow_id' THEN
		RAISE EXCEPTION 'attendance: تفاصيل الطلب ما تتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER attendance_shift_change_guard BEFORE UPDATE OR DELETE ON attendance_shift_changes FOR EACH ROW EXECUTE FUNCTION attendance_shift_change_guard();
`})
}

func onShiftClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	res, err := tx.ExecContext(ctx, `UPDATE attendance_shift_changes SET status = $2, decided_at = now(), workflow_id = COALESCE(workflow_id, $3::uuid) WHERE id::text = $1 AND status = 'pending'`, r.SubjectID, string(o), r.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("attendance: طلب تغيير الشفت مو معلق: " + r.SubjectID)
	}
	return nil
}

type ShiftChangeIn struct {
	Day    string `json:"day"`
	Shift  string `json:"shift"`
	Start  string `json:"start"`
	End    string `json:"end"`
	Reason string `json:"reason"`
}

type ShiftChange struct {
	ID     string `json:"id"`
	Day    string `json:"day"`
	Shift  string `json:"shift"`
	Start  string `json:"start"`
	End    string `json:"end"`
	Reason string `json:"reason"`
	Status string `json:"status"`
}

// RequestShiftChange الموظف يطلب شفت ثاني ليوم (اليوم أو بعده). يمشي بالسلسلة (اللي فوگ كرسيه يقرر).
func (s *Service) RequestShiftChange(ctx context.Context, by core.Actor, in ShiftChangeIn) (string, error) {
	if s.WF == nil {
		return "", errors.New("attendance: محرك الموافقات مو مربوط")
	}
	day, err := clock.ParseDay(in.Day)
	if err != nil {
		return "", uerr{Msg: "اليوم بصيغة 2026-12-01"}
	}
	if day.Before(clock.Day(s.now())) {
		return "", uerr{Msg: "تغيير الشفت لليوم أو بعده"}
	}
	st, ok1 := minutes(in.Start, 1439)
	en, ok2 := minutes(in.End, 1440)
	if !ok1 || !ok2 || en == 0 || st == en || (in.Shift != "morning" && in.Shift != "evening") {
		return "", uerr{Msg: "الشفت (صباحي/مسائي) والساعات بصيغة 08:00"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if l := utf8.RuneCountInString(in.Reason); l < 3 || l > 500 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	scs, err := s.schedules(ctx, by.ID, day, day)
	if err != nil {
		return "", err
	}
	if sc := scheduleOn(scs, day); sc == nil || sc.Kind != KindFixed {
		return "", uerr{Msg: "تغيير الشفت لصاحب الجدول الثابت بس (المرن بلا شفت)"}
	}
	var unitID string
	err = s.DB.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, clock.Day(s.now()), by.ID).Scan(&unitID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", uerr{Msg: "ما ماسك كرسي بالهيكل — الطلب يمشي بوحدتك"}
	}
	if err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO attendance_shift_changes (account_id, day, shift, start_min, end_min, reason) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		by.ID, day, in.Shift, st, en, in.Reason).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "attendance_shift_change_once") {
			return "", uerr{Msg: "عندك طلب تغيير شفت لنفس اليوم"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActShiftChange, TargetType: "attendance_shift_change", TargetID: id,
		Changes: map[string]any{"day": in.Day, "shift": in.Shift, "start": in.Start, "end": in.End}, Reason: in.Reason})); err != nil {
		return "", err
	}
	title := fmt.Sprintf("تغيير شفت %s: %s %s – %s", in.Day, map[string]string{"morning": "صباحي", "evening": "مسائي"}[in.Shift], in.Start, in.End)
	wfID, _, err := s.WF.Open(ctx, tx, by, workflow.Start{Flow: ShiftFlow, SubjectType: "attendance_shift_change", SubjectID: id, UnitID: unitID, Title: title, Link: "/me/attendance"})
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE attendance_shift_changes SET workflow_id = $2 WHERE id = $1 AND workflow_id IS NULL`, id, wfID); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Service) ShiftChanges(ctx context.Context, accountID string) ([]ShiftChange, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, day, shift, start_min, end_min, reason, status FROM attendance_shift_changes WHERE account_id = $1 ORDER BY day DESC LIMIT 50`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShiftChange{}
	hm := func(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }
	for rows.Next() {
		var c ShiftChange
		var d time.Time
		var st, en int
		if err := rows.Scan(&c.ID, &d, &c.Shift, &st, &en, &c.Reason, &c.Status); err != nil {
			return nil, err
		}
		c.Day, c.Start, c.End = clock.Format(d), hm(st), hm(en)
		out = append(out, c)
	}
	return out, rows.Err()
}

// approvedShifts التغييرات المعتمدة بفترة: اليوم ← جدول ذاك اليوم.
func (s *Service) approvedShifts(ctx context.Context, accountID string, from, to time.Time) (map[string]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT day, shift, start_min, end_min FROM attendance_shift_changes WHERE account_id = $1 AND status = 'approved' AND day BETWEEN $2 AND $3`, accountID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Schedule{}
	for rows.Next() {
		var d time.Time
		var sc Schedule
		if err := rows.Scan(&d, &sc.Shift, &sc.Start, &sc.End); err != nil {
			return nil, err
		}
		sc.Kind, sc.Days = KindFixed, AllDays
		out[clock.Format(d)] = sc
	}
	return out, rows.Err()
}
