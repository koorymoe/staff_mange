package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ═══ ماتركس بـv2 = فريق المتابعة (AI-PORT م٣، قرار دازاي 12-10: «نبني الماتركس قبل التحويل») ═══
//
// «الطيار» القديم بقواعد (بلا ذكاء، بلا كلفة)، وكل شي يمر بـAct (السلّم + الأقفال + «ليش؟» + السجل):
//   - المنسق / تذكير: حجز باچر مثبّت وبلا ليدر (بعد 3 العصر) ← المنسقين.
//   - المنسق / كادر باچر: **اقتراح** ليدر (اللي قاد قبل ويا أقل حمل باچر) — يقترح بس، والتكليف بإيد المنسق.
//     الاقتراح ينحسب: إذا المنسق كلّف نفس الشخص = قبول، غيره = رفض (البوابة والنزول التلقائي من نفس الأرقام).
//   - المدقق / تذكير: حجوزات منجزة من يومين وبلا تدقيق ← أصحاب finance.audit (رسالة وحدة باليوم).
//   - المدير العام / تذكير: رسالة الصبح للمالك (بعد 8 الصبح) — أرقام اليوم.
// الافتراضي «مطفي» لكل وكيل × نوع: ولا شي يصير لحد ما المالك يرفع الدرجة من «🧠 الذكاء».
// ما يتجاوز تنبيهات v2 الموجودة (وقت الالتزام بالحجوزات، مهل الجودة…) — هذني إضافة فوگها.

type MatrixResult struct {
	Reminders   int `json:"reminders"`
	Suggestions int `json:"suggestions"`
	Outcomes    int `json:"outcomes"`
}

func (s *Service) holdersOf(ctx context.Context, act string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, s.today(), act)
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

// actedToday نفس الوكيل سوّى نفس النوع على نفس الهدف اليوم (أي درجة) — ما نكرر.
func (s *Service) actedToday(ctx context.Context, agentID, kind, target string) (bool, error) {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_actions WHERE agent_id::text = $1 AND kind = $2 AND target_id = $3 AND created_at >= $4)`,
		agentID, kind, target, s.today().Add(-3*time.Hour)).Scan(&ok)
	return ok, err
}

// remind تذكير (إشعار بس) عبر Act: الدرجة «ينفّذ لحاله» = يوصل الإشعار، «يقترح» = ينكتب بالسجل بس، أقل = ولا شي.
func (s *Service) remind(ctx context.Context, agentID, ttype, target, summary string, why map[string]any, to []string, title, link, key string, high bool) (bool, error) {
	if len(to) == 0 {
		return false, nil
	}
	d, err := s.Decide(ctx, agentID, "reminder")
	if err != nil || d.Mode == "refused" {
		return false, err
	}
	if done, err := s.actedToday(ctx, agentID, "reminder", target); err != nil || done {
		return false, err
	}
	sent := false
	_, _, err = s.Act(ctx, agentID, ActIn{Kind: "reminder", TargetType: ttype, TargetID: target, Summary: summary, Why: why}, func(ctx context.Context, as core.Actor) error {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, a := range to {
			if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "agents", Title: clip(title, 120), Link: link, High: high, EventKey: key, CreatedBy: as.ID}); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		sent = true
		return nil
	})
	return sent, err
}

func (s *Service) MatrixSweep(ctx context.Context) (MatrixResult, error) {
	var res MatrixResult
	var errs []error
	now := s.now()
	day := clock.Day(now)
	tomorrow := day.AddDate(0, 0, 1)
	hour := now.In(clock.Baghdad).Hour()
	ids := map[string]string{}
	for _, c := range []string{"coordinator", "auditor", "gm"} {
		id, err := s.AgentID(ctx, c)
		if errors.Is(err, errNo) {
			continue // الفريق ما انجهّز
		}
		if err != nil {
			return res, err
		}
		ids[c] = id
	}

	// ١ نتائج اقتراحات الكادر: الحجز تكلّف ← قبول أو رفض بإيد اللي كلّف
	if co := ids["coordinator"]; co != "" {
		n, err := s.crewOutcomes(ctx, co)
		res.Outcomes += n
		if err != nil {
			errs = append(errs, err)
		}
	}

	// ٢ المنسق: حجوزات باچر بلا ليدر (بعد 3 العصر)
	if co := ids["coordinator"]; co != "" && hour >= 15 {
		type bk struct{ id, code string }
		rows, err := s.DB.QueryContext(ctx, `SELECT b.id, b.code FROM bookings b WHERE b.appointment = $1 AND b.status = 'confirmed' AND b.holder <> 'projects'
			AND NOT EXISTS (SELECT 1 FROM booking_crew c WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL) ORDER BY b.code`, tomorrow)
		if err != nil {
			return res, err
		}
		var list []bk
		for rows.Next() {
			var b bk
			if err := rows.Scan(&b.id, &b.code); err != nil {
				rows.Close()
				return res, err
			}
			list = append(list, b)
		}
		rows.Close()
		coords, err := s.holdersOf(ctx, "bookings.coordinate")
		if err != nil {
			return res, err
		}
		for _, b := range list {
			lead, leadName, load, err := s.suggestLeader(ctx, tomorrow)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			title := "ماتركس: حجز باچر " + b.code + " مثبّت وبلا ليدر"
			if lead != "" {
				title += " — أقترح " + leadName
			}
			why := map[string]any{"booking": b.code, "appointment": clock.Format(tomorrow), "leader": false}
			ok, err := s.remind(ctx, co, "booking", b.id, "تذكير: حجز باچر "+b.code+" بلا ليدر", why, coords, title, "/bookings/"+b.id, "matrix:noleader:"+b.id+":"+clock.Format(day), true)
			if err != nil {
				errs = append(errs, err)
			} else if ok {
				res.Reminders++
			}
			if lead == "" {
				continue
			}
			// الاقتراح نفسه (درجة «يقترح» بس — التكليف بإيد المنسق لحد م٤)
			d, err := s.Decide(ctx, co, "crew_tomorrow")
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if d.Mode != "suggest" {
				continue
			}
			if done, err := s.actedToday(ctx, co, "crew_tomorrow", b.id); err != nil || done {
				continue
			}
			if _, _, err := s.Act(ctx, co, ActIn{Kind: "crew_tomorrow", TargetType: "booking", TargetID: b.id, Summary: "أقترح الليدر " + leadName + " لحجز " + b.code,
				Why: map[string]any{"booking": b.code, "leader": lead, "ledBefore": true, "loadTomorrow": load}}, nil); err != nil {
				errs = append(errs, err)
			} else {
				res.Suggestions++
			}
		}
	}

	// ٣ المدقق: منجز من يومين وبلا تدقيق — رسالة وحدة باليوم
	if au := ids["auditor"]; au != "" {
		var n int
		var oldest sql.NullString
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*), min(b.code) FROM bookings b WHERE b.status = 'done'
			AND b.done_at < $1
			AND NOT EXISTS (SELECT 1 FROM booking_audits a WHERE a.booking_id = b.id)`, now.Add(-48*time.Hour)).Scan(&n, &oldest); err != nil {
			return res, err
		}
		if n > 0 {
			to, err := s.holdersOf(ctx, "finance.audit")
			if err != nil {
				return res, err
			}
			ok, err := s.remind(ctx, au, "day", "audit:"+clock.Format(day), fmt.Sprintf("تذكير: %d حجز منجز من يومين وبلا تدقيق", n),
				map[string]any{"count": n, "olderThanHours": 48, "first": oldest.String}, to,
				fmt.Sprintf("ماتركس: %d حجز منجز من يومين وبعده بلا تدقيق", n), "/admin/finance", "matrix:audit:"+clock.Format(day), false)
			if err != nil {
				errs = append(errs, err)
			} else if ok {
				res.Reminders++
			}
		}
	}

	// ٤ المدير العام: رسالة الصبح للمالك
	if gm := ids["gm"]; gm != "" && hour >= 8 {
		lines, why, err := s.morning(ctx, day, tomorrow)
		if err != nil {
			return res, err
		}
		to, err := owners(ctx, s.DB)
		if err != nil {
			return res, err
		}
		ok, err := s.remind(ctx, gm, "day", "morning:"+clock.Format(day), "رسالة الصبح", why, to, "ماتركس — الصبح: "+strings.Join(lines, " · "), "/", "matrix:morning:"+clock.Format(day), false)
		if err != nil {
			errs = append(errs, err)
		} else if ok {
			res.Reminders++
		}
	}
	return res, errors.Join(errs...)
}

// suggestLeader ليدر قاد حجز بآخر 60 يوم، فعّال، مو بإجازة باچر، وأقل حمل باچر (التعادل: الأكثر خبرة).
func (s *Service) suggestLeader(ctx context.Context, day time.Time) (string, string, int, error) {
	var id, name string
	var load int
	err := s.DB.QueryRowContext(ctx, `SELECT a.id, a.display_name,
			(SELECT count(*) FROM booking_crew c2 JOIN bookings b2 ON b2.id = c2.booking_id WHERE c2.account_id = a.id AND c2.removed_at IS NULL AND b2.appointment = $1 AND b2.status NOT IN ('cancelled')) AS load,
			(SELECT count(*) FROM booking_crew c3 WHERE c3.account_id = a.id AND c3.role = 'leader' AND c3.assigned_at > $2) AS led
		FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
			AND EXISTS (SELECT 1 FROM booking_crew c WHERE c.account_id = a.id AND c.role = 'leader' AND c.assigned_at > $2)
			AND NOT EXISTS (SELECT 1 FROM leave_requests l WHERE l.account_id = a.id AND l.status = 'approved' AND $1 BETWEEN l.start_date AND l.end_date)
		ORDER BY load, led DESC, a.display_name LIMIT 1`, day, s.now().AddDate(0, 0, -60)).Scan(&id, &name, &load, new(int))
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, nil
	}
	return id, name, load, err
}

// crewOutcomes الاقتراحات اللي حجزها تكلّف من بعد: نفس الليدر = قبول، غيره = رفض — بإيد اللي كلّف.
func (s *Service) crewOutcomes(ctx context.Context, agentID string) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id, x.why->>'leader', c.account_id, c.assigned_by FROM agent_actions x
		JOIN booking_crew c ON c.booking_id::text = x.target_id AND c.role = 'leader' AND c.removed_at IS NULL
		WHERE x.agent_id = $1 AND x.kind = 'crew_tomorrow' AND x.mode = 'suggest' AND x.created_at > $2
			AND NOT EXISTS (SELECT 1 FROM agent_outcomes o WHERE o.agent_id = x.agent_id AND o.kind = 'crew_tomorrow' AND o.ref = x.id::text)`, agentID, s.now().AddDate(0, 0, -30))
	if err != nil {
		return 0, err
	}
	type oc struct{ ref, sug, got, by string }
	var list []oc
	for rows.Next() {
		var o oc
		if err := rows.Scan(&o.ref, &o.sug, &o.got, &o.by); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, o)
	}
	rows.Close()
	n := 0
	for _, o := range list {
		out := "rejected"
		if o.sug == o.got {
			out = "accepted"
		}
		if err := s.RecordOutcome(ctx, agentID, "crew_tomorrow", o.ref, out, o.by, "التكليف الفعلي"); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (s *Service) morning(ctx context.Context, day, tomorrow time.Time) ([]string, map[string]any, error) {
	var today, noLeader, noAudit, pending int
	if err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM bookings WHERE appointment = $1 AND status NOT IN ('cancelled')),
		(SELECT count(*) FROM bookings b WHERE b.appointment IN ($1, $2) AND b.status = 'confirmed'
			AND NOT EXISTS (SELECT 1 FROM booking_crew c WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL)),
		(SELECT count(*) FROM bookings b WHERE b.status = 'done' AND NOT EXISTS (SELECT 1 FROM booking_audits a WHERE a.booking_id = b.id)),
		(SELECT count(*) FROM workflow_requests WHERE status = 'pending' AND step_position IS NULL)`, day, tomorrow).Scan(&today, &noLeader, &noAudit, &pending); err != nil {
		return nil, nil, err
	}
	lines := []string{fmt.Sprintf("حجوزات اليوم %d", today)}
	if noLeader > 0 {
		lines = append(lines, fmt.Sprintf("بلا ليدر (اليوم وباچر) %d", noLeader))
	}
	if noAudit > 0 {
		lines = append(lines, fmt.Sprintf("منجز بلا تدقيق %d", noAudit))
	}
	if pending > 0 {
		lines = append(lines, fmt.Sprintf("موافقات تنتظرك %d", pending))
	}
	return lines, map[string]any{"today": today, "noLeader": noLeader, "noAudit": noAudit, "pendingOwner": pending}, nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
