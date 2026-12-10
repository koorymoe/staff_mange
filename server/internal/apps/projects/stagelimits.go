package projects

// ═══ حدود مراحل المشروع (نقل «حدود مراحل المشروع» القديمة — قرار (ع) 10-10، نقل 12-10) ═══
// «ليش المشرف أو التقني أو المهندس يتأخر؟ … ينحطله لمت على كل مرحلة».
// الحد يتعلّم من المشاريع: وسيط مدة المرحلة × ١٫٥ (أقل شي ٣ أيام، وبلا عينات ٧)، والإدارة تكدر تثبّت حد بإيدها.
// عرض السعر والعقد بإيد الزبون: أقل حد ٣٠ يوم (بلاغ #41 بالقديم) — الحد اليدوي الأعلى يبقى.
// اللي يتجاوز الحد يكتب سبب، والمراقب يشوفه بالمتابعة.

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

func init() {
	db.Register(db.Migration{Version: 109, App: "projects", Name: "stage_limits_delay_reasons", SQL: `
-- الحد اليدوي لكل مرحلة (فاضي = المتعلَّم). سطر لكل مرحلة 1–7 من البداية، فالرجوع للمتعلَّم = تفريغ، مو حذف.
CREATE TABLE project_stage_limits (
	stage      smallint PRIMARY KEY CHECK (stage BETWEEN 1 AND 7),
	days       integer CHECK (days IS NULL OR days BETWEEN 1 AND 365),
	updated_by uuid REFERENCES accounts(id),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CHECK (days IS NULL OR updated_by IS NOT NULL)
);
INSERT INTO project_stage_limits (stage) SELECT generate_series(1, 7);
-- سبب التأخير: ينضاف بس
CREATE TABLE project_delay_reasons (
	id         bigserial PRIMARY KEY,
	project_id uuid NOT NULL REFERENCES projects(id),
	stage      smallint NOT NULL CHECK (stage BETWEEN 1 AND 7),
	reason     text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 1000),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX project_delay_reasons_p ON project_delay_reasons (project_id, stage, at DESC);
CREATE FUNCTION project_stage_limits_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'projects: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'project_delay_reasons' THEN RAISE EXCEPTION 'projects: السجل ينضاف بس'; END IF;
	IF NEW.stage <> OLD.stage THEN RAISE EXCEPTION 'projects: رقم المرحلة ثابت'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER project_stage_limits_guard BEFORE UPDATE OR DELETE ON project_stage_limits FOR EACH ROW EXECUTE FUNCTION project_stage_limits_guard();
CREATE TRIGGER project_delay_reasons_guard BEFORE UPDATE OR DELETE ON project_delay_reasons FOR EACH ROW EXECUTE FUNCTION project_stage_limits_guard();
`})
}

const (
	defaultLimit     = 7  // ماكو عينات بعد: أسبوع
	minLearned       = 3  // أقل حد متعلَّم
	customerStageMin = 30 // عرض السعر (3) والعقد (4)
)

func customerStage(st int) bool { return st == 3 || st == 4 }

type StageLimit struct {
	Stage     int      `json:"stage"`
	StageAr   string   `json:"stageAr"`
	Samples   int      `json:"samples"`
	Median    *float64 `json:"median"`  // وسيط الأيام
	Learned   int      `json:"learned"` // من المشاريع
	Manual    *int     `json:"manual"`  // اليدوي
	Effective int      `json:"effective"`
	Floor     int      `json:"floor"` // أقل حد (مراحل الزبون)
	Open      int      `json:"open"`  // مشاريع هسه بهالمرحلة
	Over      int      `json:"over"`  // منها متجاوزة
}

// durations مدة كل مرحلة خلصت: من دخولها (حدث «stage» إلها، أو فتح المشروع للأولى) لحد الحدث اللي بعده.
func (s *Service) durations(ctx context.Context) (map[int][]float64, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH st AS (
		SELECT p.id, 1 AS stage, p.created_at AS at FROM projects p
		UNION ALL
		SELECT e.project_id, e.to_v::int, e.at FROM project_events e WHERE e.kind = 'stage' AND e.to_v ~ '^[1-8]$' AND e.from_v IS NOT NULL
	), seq AS (SELECT stage, at, lead(at) OVER (PARTITION BY id ORDER BY at) AS nxt FROM st)
	SELECT stage, extract(epoch FROM nxt - at) / 86400 FROM seq WHERE nxt IS NOT NULL AND stage BETWEEN 1 AND 7`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]float64{}
	for rows.Next() {
		var st int
		var d float64
		if err := rows.Scan(&st, &d); err != nil {
			return nil, err
		}
		out[st] = append(out[st], d)
	}
	return out, rows.Err()
}

func learned(v []float64) (int, *float64) {
	if len(v) == 0 {
		return defaultLimit, nil
	}
	sort.Float64s(v)
	m := v[len(v)/2]
	r := math.Round(m*10) / 10
	l := int(math.Ceil(m * 1.5))
	if l < minLearned {
		l = minLearned
	}
	return l, &r
}

// StageLimits لشاشة «حدود المراحل».
func (s *Service) StageLimits(ctx context.Context) ([]StageLimit, error) {
	dur, err := s.durations(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT stage, days FROM project_stage_limits ORDER BY stage`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StageLimit{}
	for rows.Next() {
		var l StageLimit
		if err := rows.Scan(&l.Stage, &l.Manual); err != nil {
			return nil, err
		}
		l.StageAr, l.Samples = StageAr[l.Stage], len(dur[l.Stage])
		l.Learned, l.Median = learned(dur[l.Stage])
		l.Effective, l.Floor = effective(l.Stage, l.Learned, l.Manual), 0
		if customerStage(l.Stage) {
			l.Floor = customerStageMin
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// المفتوحة والمتجاوزة هسه
	lim := map[int]int{}
	for _, l := range out {
		lim[l.Stage] = l.Effective
	}
	r2, err := s.DB.QueryContext(ctx, `SELECT p.stage, COALESCE((SELECT max(e.at) FROM project_events e WHERE e.project_id = p.id AND e.kind = 'stage'), p.created_at)
		FROM projects p WHERE p.status = 'active' AND p.stage BETWEEN 1 AND 7`)
	if err != nil {
		return nil, err
	}
	defer r2.Close()
	for r2.Next() {
		var st int
		var since time.Time
		if err := r2.Scan(&st, &since); err != nil {
			return nil, err
		}
		out[st-1].Open++
		if daysSince(since, s.now()) > lim[st] {
			out[st-1].Over++
		}
	}
	return out, r2.Err()
}

func effective(stage, learnedDays int, manual *int) int {
	e := learnedDays
	if manual != nil {
		e = *manual
	}
	if customerStage(stage) && e < customerStageMin {
		e = customerStageMin
	}
	return e
}

func daysSince(t, now time.Time) int { return int(now.Sub(t).Hours() / 24) }

// limitMap الحد المعتمد لكل مرحلة (لقوائم المشاريع).
func (s *Service) limitMap(ctx context.Context) (map[int]int, error) {
	dur, err := s.durations(ctx)
	if err != nil {
		return nil, err
	}
	man := map[int]*int{}
	rows, err := s.DB.QueryContext(ctx, `SELECT stage, days FROM project_stage_limits`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st int
		var d *int
		if err := rows.Scan(&st, &d); err != nil {
			return nil, err
		}
		man[st] = d
	}
	out := map[int]int{}
	for st := 1; st <= 7; st++ {
		l, _ := learned(dur[st])
		out[st] = effective(st, l, man[st])
	}
	return out, rows.Err()
}

// judgeLimit يعبّي أيام المرحلة وحدها وهل متجاوز. «بانتظار الزبون» والمحسوم ما يتجاوزون.
func (s *Service) judgeLimit(p *Project, lim map[int]int) {
	p.StageDays = daysSince(p.StageSince, s.now())
	p.StageLimit = lim[p.Stage]
	p.OverLimit = p.Status == "active" && p.Stage < 8 && p.StageLimit > 0 && p.StageDays > p.StageLimit
}

// SetStageLimit يثبّت حد يدوي (days = nil يرجّعه للمتعلَّم).
func (s *Service) SetStageLimit(ctx context.Context, by core.Actor, stage int, days *int) error {
	if stage < 1 || stage > 7 {
		return httpx.UserError{Msg: "المرحلة من 1 إلى 7"}
	}
	if days != nil && (*days < 1 || *days > 365) {
		return httpx.UserError{Msg: "الحد من 1 إلى 365 يوم"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old *int
		if err := tx.QueryRowContext(ctx, `SELECT days FROM project_stage_limits WHERE stage = $1 FOR UPDATE`, stage).Scan(&old); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE project_stage_limits SET days = $2, updated_by = $3, updated_at = now() WHERE stage = $1`, stage, days, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSettings, fmt.Sprintf("stage-%d", stage), map[string]any{"stageLimit": stage, "before": old, "after": days}, "")
	})
}

// DelayReason صاحب المشروع (أو اللي يديره) يكتب ليش متأخر بالمرحلة. بس إذا متجاوز الحد.
func (s *Service) DelayReason(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 3 || n > 1000 {
		return httpx.UserError{Msg: "اكتب السبب (3 إلى 1000 حرف)"}
	}
	lim, err := s.limitMap(ctx)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		var since time.Time
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT max(e.at) FROM project_events e WHERE e.project_id = p.id AND e.kind = 'stage'), p.created_at) FROM projects p WHERE p.id = $1`, h.id).Scan(&since); err != nil {
			return err
		}
		if h.status != "active" || h.stage >= 8 || daysSince(since, s.now()) <= lim[h.stage] {
			return httpx.UserError{Msg: "المشروع مو متجاوز حد مرحلته"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_delay_reasons (project_id, stage, reason, by_id) VALUES ($1,$2,$3,$4)`, h.id, h.stage, reason, by.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_events (project_id, kind, to_v, note, by_id) VALUES ($1, 'delay_reason', $2, $3, $4)`, h.id, StageAr[h.stage], reason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"delayReason": reason, "stage": h.stage}, "")
	})
}
