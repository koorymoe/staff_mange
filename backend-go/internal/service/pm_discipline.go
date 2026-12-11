package service

// ═══ 📚 مركز القيادة ← الاختصاصات ومكتبة القوالب (الموجة الثانية، الوحدة ١٣) ═══
// المشروع يحمل أكثر من اختصاص (مدني، كهرباء، طرق…). القالب يقترح المراحل والبنود القياسية
// للاختصاص، والمهندس يختار منها ويكتب المدة والكمية والسعر بنفسه — القالب ما يحط أي رقم.
// كل التطبيق بمعاملة وحدة: المراحل تنربط ببعض بالتسلسل (نهاية ← بداية)، والبنود تاخذ
// بادئة الاختصاص (CV-03) حتى ما تتصادم ويا بنود اختصاص ثاني.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

func (s *PmService) Disciplines() []pm.Discipline { return pm.Disciplines }

func cleanDisciplines(keys []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if _, ok := pm.DisciplineOf(k); !ok {
			return nil, PmUserErr("اختصاص غير معروف: " + k)
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) > 20 {
		return nil, PmUserErr("الحد 20 اختصاصاً للمشروع")
	}
	return out, nil
}

func disciplineNames(keys []string) string {
	names := make([]string, 0, len(keys))
	for _, k := range keys {
		if d, ok := pm.DisciplineOf(k); ok {
			names = append(names, d.Name)
		}
	}
	if len(names) == 0 {
		return "بلا اختصاص"
	}
	return strings.Join(names, "، ")
}

// SetDisciplines يبدّل اختصاصات المشروع.
func (s *PmService) SetDisciplines(actor, projectID string, keys []string) error {
	ks, err := cleanDisciplines(keys)
	if err != nil {
		return err
	}
	return s.tx(projectID, actor, "project.disciplines", disciplineNames(ks), func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmProject" SET disciplines=$2, "updatedAt"=now() WHERE id=$1 AND "archivedAt" IS NULL`, projectID, pq.StringArray(ks))
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}

type PmTplPhaseIn struct {
	Code string `json:"code"`
	Days int    `json:"days"`
}

type PmTplItemIn struct {
	Code      string  `json:"code"`
	Qty       float64 `json:"qty"`
	UnitPrice float64 `json:"unitPrice"`
	UnitCost  float64 `json:"unitCost"`
}

type PmApplyTemplateInput struct {
	Discipline string         `json:"discipline"`
	Start      string         `json:"start"` // بداية أول مرحلة مختارة
	Phases     []PmTplPhaseIn `json:"phases"`
	Items      []PmTplItemIn  `json:"items"`
}

type PmApplyResult struct {
	Phases int `json:"phases"`
	Items  int `json:"items"`
}

// ApplyTemplate يضيف المراحل والبنود المختارة من قالب الاختصاص، ويضيف الاختصاص للمشروع إذا ما چان بيه.
func (s *PmService) ApplyTemplate(actor, projectID string, in PmApplyTemplateInput) (PmApplyResult, error) {
	var res PmApplyResult
	d, ok := pm.DisciplineOf(in.Discipline)
	if !ok {
		return res, PmUserErr("اختر الاختصاص")
	}
	if len(in.Phases) == 0 && len(in.Items) == 0 {
		return res, PmUserErr("اختر مرحلة أو بنداً واحداً على الأقل")
	}
	phase := map[string]pm.TplPhase{}
	for _, p := range d.Phases {
		phase[p.Code] = p
	}
	item := map[string]pm.TplItem{}
	for _, it := range d.Items {
		item[it.Code] = it
	}
	var start time.Time
	if len(in.Phases) > 0 {
		st, err := pdate(&in.Start, "بداية أول مرحلة")
		if err != nil {
			return res, err
		}
		if st == nil {
			return res, PmUserErr("حدّد بداية أول مرحلة")
		}
		start = *st
	}
	seen := map[string]bool{}
	for _, p := range in.Phases {
		if _, ok := phase[p.Code]; !ok || seen["p"+p.Code] {
			return res, PmUserErr("مرحلة غير معروفة بالقالب: " + p.Code)
		}
		seen["p"+p.Code] = true
		if p.Days < 1 || p.Days > 1000 {
			return res, PmUserErr("مدة «" + phase[p.Code].Name + "» من 1 إلى 1000 يوم")
		}
	}
	for _, it := range in.Items {
		t, ok := item[it.Code]
		if !ok || seen["i"+it.Code] {
			return res, PmUserErr("بند غير معروف بالقالب: " + it.Code)
		}
		seen["i"+it.Code] = true
		if it.Qty <= 0 || it.Qty > 1e9 {
			return res, PmUserErr("اكتب كمية «" + t.Description + "»")
		}
		if it.UnitPrice < 0 || it.UnitCost < 0 || it.UnitPrice > 1e12 || it.UnitCost > 1e12 {
			return res, PmUserErr("السعر والكلفة لا يكونان سالبين")
		}
	}
	detail := fmt.Sprintf("%s · %d مرحلة · %d بند", d.Name, len(in.Phases), len(in.Items))
	err := s.tx(projectID, actor, "template.apply", detail, func(tx *sqlx.Tx) error {
		var sort int
		if err := tx.Get(&sort, `SELECT COALESCE(MAX("sortOrder"), 0) FROM "PmTask" WHERE "projectId"=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return err
		}
		var prev *string
		cur := start
		for _, p := range in.Phases {
			end := cur.AddDate(0, 0, p.Days-1)
			sort++
			var id string
			if err := tx.Get(&id, `INSERT INTO "PmTask" ("projectId", code, name, weight, "plannedStart", "plannedEnd", progress, "predecessorId", "sortOrder")
				VALUES ($1,$2,$3,$4,$5,$6,0,$7,$8) RETURNING id`,
				projectID, d.Prefix+"-"+p.Code, phase[p.Code].Name, p.Days, cur, end, prev, sort); err != nil {
				return err
			}
			prev = &id
			cur = end.AddDate(0, 0, 1)
			res.Phases++
		}
		for _, it := range in.Items {
			t := item[it.Code]
			if _, err := tx.Exec(`INSERT INTO "PmBoqItem" ("projectId", code, section, description, unit, qty, "unitCost", "unitPrice")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, projectID, d.Prefix+"-"+t.Code, d.Name+" · "+t.Section, t.Description, t.Unit, it.Qty, it.UnitCost, it.UnitPrice); err != nil {
				return dupErr(err, "البند "+d.Prefix+"-"+t.Code+" موجود مسبقاً بهذا المشروع")
			}
			res.Items++
		}
		_, err := tx.Exec(`UPDATE "PmProject" SET disciplines = array_append(disciplines, $2), "updatedAt"=now()
			WHERE id=$1 AND NOT ($2 = ANY(disciplines)) AND cardinality(disciplines) < 20`, projectID, d.Key)
		return err
	})
	return res, err
}
