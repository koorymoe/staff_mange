package service

// ═══ 📥 مركز القيادة ← استيراد الجدول الزمني وجدول الكميات من ملف (الموجة الثانية ٣٩) ═══
// حتى تدخل مشاريع الشركة القائمة بلا كتابة سطر سطر: المراحل وبنود الكميات تنلصق من Excel (الواجهة
// تقرأ الأعمدة وتحوّل التواريخ)، والخادم يفحص كل سطر بنفس قواعد الإضافة اليدوية، ويا الأرقام
// المكررة، والمرحلة السابقة بالرقم (من الملف أو من المشروع) بلا حلقات، وربط البند بمرحلته بالرقم.
// المعاينة (dryRun) ترجع كل الأخطاء بسطورها؛ والحفظ كله أو لا شي بمعاملة واحدة وحدث واحد بالسجل.

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

type PmImportTask struct {
	PmTaskInput
	PredecessorCode string `json:"predecessorCode"`
}

type PmImportBoq struct {
	PmBoqInput
	TaskCode string `json:"taskCode"`
}

type PmImportInput struct {
	Tasks  []PmImportTask `json:"tasks"`
	Boq    []PmImportBoq  `json:"boq"`
	DryRun bool           `json:"dryRun"`
}

type PmImportError struct {
	Sheet string `json:"sheet"` // tasks | boq
	Row   int    `json:"row"`   // من 1
	Error string `json:"error"`
}

type PmImportResult struct {
	Errors []PmImportError `json:"errors"`
	Tasks  int             `json:"tasks"`
	Boq    int             `json:"boq"`
	Saved  bool            `json:"saved"`
}

const pmImportMax = 2000

// ImportProject يفحص المراحل والبنود ويحفظها كلها مرة وحدة (إذا ماكو خطأ وما هي معاينة).
func (s *PmService) ImportProject(actor, projectID string, in PmImportInput) (*PmImportResult, error) {
	out := &PmImportResult{Errors: []PmImportError{}, Tasks: len(in.Tasks), Boq: len(in.Boq)}
	switch {
	case len(in.Tasks)+len(in.Boq) == 0:
		return nil, PmUserErr("الملف فارغ — الصق المراحل أو البنود")
	case len(in.Tasks) > pmImportMax || len(in.Boq) > pmImportMax:
		return nil, PmUserErr(fmt.Sprintf("الحد %d سطر لكل جدول", pmImportMax))
	}
	var exists bool
	if err := s.db.Get(&exists, `SELECT EXISTS (SELECT 1 FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL)`, projectID); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrPmNotFound
	}
	bad := func(sheet string, row int, msg string) {
		out.Errors = append(out.Errors, PmImportError{Sheet: sheet, Row: row, Error: msg})
	}

	// المراحل الموجودة (رقمها ← معرّفها) وبنود الكميات الموجودة.
	var have []struct {
		ID   string `db:"id"`
		Code string `db:"code"`
	}
	if err := s.db.Select(&have, `SELECT id, code FROM "PmTask" WHERE "projectId"=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, err
	}
	oldTask := map[string]string{}
	for _, t := range have {
		oldTask[strings.ToLower(strings.TrimSpace(t.Code))] = t.ID
	}
	var boqCodes []string
	if err := s.db.Select(&boqCodes, `SELECT lower(code) FROM "PmBoqItem" WHERE "projectId"=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, err
	}
	oldBoq := map[string]bool{}
	for _, c := range boqCodes {
		oldBoq[c] = true
	}

	key := func(c string) string { return strings.ToLower(strings.TrimSpace(c)) }
	newTask := map[string]int{} // الرقم ← ترتيبه بالملف
	type dates struct{ ps, pe, as, ae any }
	td := make([]dates, len(in.Tasks))
	for i := range in.Tasks {
		t := &in.Tasks[i]
		t.OwnerID, t.PredecessorID = nil, nil
		ps, pe, as, ae, err := t.check()
		if err != nil {
			bad("tasks", i+1, err.Error())
			continue
		}
		td[i] = dates{ps, pe, as, ae}
		k := key(t.Code)
		if _, dup := newTask[k]; dup {
			bad("tasks", i+1, "رقم المرحلة "+t.Code+" مكرر بالملف")
			continue
		}
		if _, dup := oldTask[k]; dup {
			bad("tasks", i+1, "رقم المرحلة "+t.Code+" موجود بالمشروع")
			continue
		}
		newTask[k] = i
	}
	// المرحلة السابقة: من الملف أو من المشروع، وبلا حلقات داخل الملف.
	pred := map[int]int{} // ترتيب ← ترتيب سابقتها بالملف
	for i, t := range in.Tasks {
		p := key(t.PredecessorCode)
		if p == "" {
			continue
		}
		if j, ok := newTask[p]; ok {
			if j == i {
				bad("tasks", i+1, "المرحلة ما تسبق نفسها")
				continue
			}
			pred[i] = j
		} else if _, ok := oldTask[p]; !ok {
			bad("tasks", i+1, "المرحلة السابقة "+t.PredecessorCode+" مو موجودة بالملف ولا بالمشروع")
		}
	}
	for i := range pred {
		seen := map[int]bool{i: true}
		for j, ok := pred[i]; ok; j, ok = pred[j] {
			if seen[j] {
				bad("tasks", i+1, "سلسلة المراحل السابقة ترجع على نفسها")
				break
			}
			seen[j] = true
		}
	}
	newBoq := map[string]bool{}
	for i := range in.Boq {
		b := &in.Boq[i]
		b.TaskID = nil
		if err := b.check(); err != nil {
			bad("boq", i+1, err.Error())
			continue
		}
		k := key(b.Code)
		switch {
		case newBoq[k]:
			bad("boq", i+1, "رقم البند "+b.Code+" مكرر بالملف")
		case oldBoq[k]:
			bad("boq", i+1, "رقم البند "+b.Code+" موجود بالمشروع")
		}
		newBoq[k] = true
		if tc := key(b.TaskCode); tc != "" {
			_, inFile := newTask[tc]
			_, inProj := oldTask[tc]
			if !inFile && !inProj {
				bad("boq", i+1, "المرحلة "+b.TaskCode+" مو موجودة بالملف ولا بالمشروع")
			}
		}
	}
	if len(out.Errors) > 0 || in.DryRun {
		return out, nil
	}

	detail := fmt.Sprintf("استيراد %d مرحلة و%d بند كميات", len(in.Tasks), len(in.Boq))
	err := s.tx(projectID, actor, "project.import", detail, func(tx *sqlx.Tx) error {
		var sort int
		if err := tx.Get(&sort, `SELECT COALESCE(max("sortOrder"),0) FROM "PmTask" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		ids := make([]string, len(in.Tasks))
		for i, t := range in.Tasks {
			d := td[i]
			if err := tx.Get(&ids[i], `INSERT INTO "PmTask" ("projectId", code, name, weight, "plannedStart", "plannedEnd", "actualStart", "actualEnd", progress, "sortOrder")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, projectID, t.Code, t.Name, t.Weight, d.ps, d.pe, d.as, d.ae, t.Progress, sort+i+1); err != nil {
				return fmt.Errorf("المرحلة %s: %w", t.Code, err)
			}
		}
		taskID := func(code string) *string {
			k := key(code)
			if k == "" {
				return nil
			}
			if j, ok := newTask[k]; ok {
				return &ids[j]
			}
			id := oldTask[k]
			return &id
		}
		for i, t := range in.Tasks {
			if p := taskID(t.PredecessorCode); p != nil {
				if _, err := tx.Exec(`UPDATE "PmTask" SET "predecessorId"=$2 WHERE id=$1`, ids[i], *p); err != nil {
					return err
				}
			}
		}
		for _, b := range in.Boq {
			if _, err := tx.Exec(`INSERT INTO "PmBoqItem" ("projectId", code, section, description, unit, qty, "unitCost", "unitPrice", "doneQty", "taskId")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, projectID, b.Code, b.Section, b.Description, b.Unit, b.Qty, b.UnitCost, b.UnitPrice, b.DoneQty, taskID(b.TaskCode)); err != nil {
				return dupErr(err, "رقم البند "+b.Code+" مكرر بهذا المشروع")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Saved = true
	return out, nil
}
