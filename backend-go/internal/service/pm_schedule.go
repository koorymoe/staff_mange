package service

// ═══ 📅 مركز القيادة ← الجدولة: المسار الحرج وخط الأساس (12-10، المرحلة د) ═══
//
// المسار الحرج يتحسب بكل فتحة مشروع (internal/pm/cpm.go) من الجدول الحالي ومن «اليوم».
// خط الأساس نسخة مجمّدة من الجدول (تواريخ ووزن كل مرحلة) — ما تتعدل، والجديدة تنضاف برقم،
// والمقارنة دائماً ويا آخر خط أساس.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

type PmBaseline struct {
	ID        string    `db:"id" json:"id"`
	Seq       int       `db:"seq" json:"seq"`
	Label     string    `db:"label" json:"label"`
	Note      *string   `db:"note" json:"note"`
	CreatedBy string    `db:"createdByName" json:"createdByName"`
	CreatedAt time.Time `db:"createdAt" json:"createdAt"`
	Tasks     int       `db:"tasks" json:"tasks"`
}

type PmBaselineTask struct {
	TaskID       string `db:"taskId" json:"taskId"`
	PlannedStart string `db:"plannedStart" json:"plannedStart"`
	PlannedEnd   string `db:"plannedEnd" json:"plannedEnd"`
}

type PmScheduleInfo struct {
	Cpm       pm.CpmResult              `json:"cpm"`
	Baselines []PmBaseline              `json:"baselines"`
	Baseline  map[string]PmBaselineTask `json:"baseline"` // آخر خط أساس، حسب المرحلة
}

func (s *PmService) scheduleDetail(d *PmDetail, today time.Time) error {
	info := PmScheduleInfo{Baselines: []PmBaseline{}, Baseline: map[string]PmBaselineTask{}}
	in := make([]pm.CpmTask, 0, len(d.Tasks))
	for _, t := range d.Tasks {
		ps, _ := time.Parse("2006-01-02", t.PlannedStart)
		pe, _ := time.Parse("2006-01-02", t.PlannedEnd)
		c := pm.CpmTask{ID: t.ID, Name: t.Name, PlannedStart: ps, PlannedEnd: pe, Progress: t.Progress}
		if t.PredecessorID != nil {
			c.Pred = *t.PredecessorID
		}
		if t.ActualStart != nil {
			v, _ := time.Parse("2006-01-02", *t.ActualStart)
			c.ActualStart = &v
		}
		if t.ActualEnd != nil {
			v, _ := time.Parse("2006-01-02", *t.ActualEnd)
			c.ActualEnd = &v
		}
		in = append(in, c)
	}
	info.Cpm = pm.Cpm(in, today)
	if err := s.db.Select(&info.Baselines, `SELECT b.id, b.seq, b.label, b.note, e.name AS "createdByName", b."createdAt",
		(SELECT COUNT(*) FROM "PmBaselineTask" bt WHERE bt."baselineId" = b.id)::int AS tasks
		FROM "PmBaseline" b JOIN "Employee" e ON e.id = b."createdById" WHERE b."projectId" = $1 ORDER BY b.seq DESC`, d.Project.ID); err != nil {
		return err
	}
	if len(info.Baselines) > 0 {
		var rows []PmBaselineTask
		if err := s.db.Select(&rows, `SELECT "taskId", to_char("plannedStart", 'YYYY-MM-DD') AS "plannedStart", to_char("plannedEnd", 'YYYY-MM-DD') AS "plannedEnd"
			FROM "PmBaselineTask" WHERE "baselineId" = $1`, info.Baselines[0].ID); err != nil {
			return err
		}
		for _, r := range rows {
			info.Baseline[r.TaskID] = r
		}
	}
	if len(d.Tasks) > 0 && d.Project.EndDate != nil {
		if end, err := time.Parse("2006-01-02", *d.Project.EndDate); err == nil {
			if f, _ := time.Parse("2006-01-02", info.Cpm.ForecastFinish); f.After(end) {
				late := int(f.Sub(end).Hours() / 24)
				d.Metrics.Alerts = append(d.Metrics.Alerts, pm.Alert{Level: "warn",
					Text: fmt.Sprintf("حسب المسار الحرج ينتهي المشروع في %s — بعد موعد العقد بـ%d يوم", info.Cpm.ForecastFinish, late)})
			}
		}
	}
	for _, r := range info.Cpm.Rows {
		if r.Cycle {
			d.Metrics.Alerts = append(d.Metrics.Alerts, pm.Alert{Level: "warn", Text: "في الجدول مراحل تسبق بعضها بحلقة — صحّح «المرحلة السابقة»"})
			break
		}
	}
	d.Schedule = info
	return nil
}

// SaveBaseline يجمّد الجدول الحالي كخط أساس جديد.
func (s *PmService) SaveBaseline(actor, projectID, label string, note *string) (string, error) {
	label, note = strings.TrimSpace(label), trim(note)
	if runes(label) < 2 || runes(label) > 120 {
		return "", PmUserErr("اسم خط الأساس (مثلاً: عند توقيع العقد)")
	}
	var id string
	err := s.tx(projectID, actor, "baseline.save", label, func(tx *sqlx.Tx) error {
		var n int
		if err := tx.Get(&n, `SELECT COUNT(*) FROM "PmTask" WHERE "projectId"=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return err
		}
		if n == 0 {
			return PmUserErr("الجدول فارغ — أضف المراحل أولاً")
		}
		if err := tx.Get(&id, `INSERT INTO "PmBaseline" ("projectId", seq, label, note, "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmBaseline" WHERE "projectId" = $1), $2, $3, $4) RETURNING id`, projectID, label, note, actor); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO "PmBaselineTask" ("baselineId", "taskId", "plannedStart", "plannedEnd", weight)
			SELECT $1, id, "plannedStart", "plannedEnd", weight FROM "PmTask" WHERE "projectId" = $2 AND "archivedAt" IS NULL`, id, projectID)
		return err
	})
	return id, err
}
