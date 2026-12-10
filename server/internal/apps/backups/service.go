// Package backups — حالة النسخ الاحتياطية للمالك (نقل OwnerBackups القديم 12-10): قراءة بس.
// الكتابة من سكربت النسخ على السيرفر (scripts/backup/backup.sh) — صف لكل تشغيل، ما يتعدل.
package backups

import (
	"context"
	"database/sql"
	"time"
)

type Service struct{ DB *sql.DB }

func New(db *sql.DB) *Service { return &Service{DB: db} }

type Run struct {
	ID            int64     `json:"id"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	OK            bool      `json:"ok"`
	FileName      *string   `json:"fileName"`
	SizeBytes     int64     `json:"sizeBytes"`
	TableCount    int       `json:"tableCount"`
	Encrypted     bool      `json:"encrypted"`
	Offsite       bool      `json:"offsite"`
	OffsiteTarget *string   `json:"offsiteTarget"`
	HasFiles      bool      `json:"hasFiles"`
	KeptCount     int       `json:"keptCount"`
	Verified      bool      `json:"verified"`
	VerifyNote    *string   `json:"verifyNote"`
	Warnings      *string   `json:"warnings"`
	Error         *string   `json:"error"`
}

type Overview struct {
	LastOK    *Run  `json:"lastOk"`
	Last      *Run  `json:"last"`
	OK7       int   `json:"ok7"`
	Failed7   int   `json:"failed7"`
	AgeHours  *int  `json:"ageHours"` // عمر آخر نسخة ناجحة
	Stale     bool  `json:"stale"`    // ماكو نسخة ناجحة بآخر 26 ساعة
	Runs      []Run `json:"runs"`
	NeverRuns bool  `json:"neverRuns"`
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	o := Overview{Runs: []Run{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, started_at, finished_at, ok, file_name, size_bytes, table_count, encrypted, offsite, offsite_target,
		has_files, kept_count, verified, verify_note, warnings, error FROM backup_runs ORDER BY started_at DESC LIMIT 60`)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.OK, &r.FileName, &r.SizeBytes, &r.TableCount, &r.Encrypted, &r.Offsite, &r.OffsiteTarget,
			&r.HasFiles, &r.KeptCount, &r.Verified, &r.VerifyNote, &r.Warnings, &r.Error); err != nil {
			return o, err
		}
		o.Runs = append(o.Runs, r)
		if r.StartedAt.After(weekAgo) {
			if r.OK {
				o.OK7++
			} else {
				o.Failed7++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return o, err
	}
	o.NeverRuns = len(o.Runs) == 0
	if len(o.Runs) > 0 {
		o.Last = &o.Runs[0]
	}
	for i := range o.Runs {
		if o.Runs[i].OK {
			o.LastOK = &o.Runs[i]
			h := int(time.Since(o.Runs[i].FinishedAt).Hours())
			o.AgeHours = &h
			break
		}
	}
	o.Stale = o.AgeHours == nil || *o.AgeHours >= 26
	return o, nil
}
