package service

import (
	"errors"
	"math"
	"strings"
	"time"

	"staffmange-api/internal/formula"
)

// ═══ 📏 مقاس الوحدات + 📑 مسودات السجل الموحد (دازاي 12-14) ═══
// «تسويلي بمكتب المدير فدشي اسمه مقاس الوحدات يعني نتيجة هاي المعادلات وتطلع بنسب مئويه».
//
// - السجل الموحد (formula.Register): البنود الي بياناتها موجودة تنزرع مرة وحدة «مسودات» تنتظر
//   اعتماد المالك — ما تشتغل وحدة بلا اعتماده، وإذا رفضها ما ترجع.
// - المقاس: لكل وحدة، كل معادلة مفعّلة محسوبة على الشهر الحالي (لحد اليوم) والشهر الفات.
//   النسبة العامة للوحدة = معدل معادلاتها من نوع «نسبة» الي إلها اتجاه، والي «الأقل أحسن»
//   تنقلب (١٠٠ − النسبة) حتى كلها تصير «الأعلى أحسن». الفارغ (شهر بلا بيانات) ما ينحسب.

const registerPrefix = "📑 السجل الموحد"
const registerSeedKey = "formula_register_2026_12"

// SeedRegisterDrafts يزرع مسودات السجل الموحد مرة وحدة (SeedOnce). يرجع عدد المسودات.
func (s *FormulaService) SeedRegisterDrafts() (int, error) {
	var done bool
	if err := s.db.Get(&done, `SELECT EXISTS (SELECT 1 FROM "SeedOnce" WHERE key = $1)`, registerSeedKey); err != nil || done {
		return 0, err
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for _, it := range formula.Register() {
		if !it.Ready() {
			continue
		}
		m := formula.ModuleByKey(it.Unit)
		if m == nil {
			return 0, errors.New("وحدة السجل الموحد ما موجودة: " + it.Unit)
		}
		if _, err := compileFor(m, it.Expr); err != nil {
			return 0, errors.New("بند " + it.No + ": " + err.Error())
		}
		desc := it.Spec
		if it.Note != "" {
			desc = it.Note
		}
		if r := []rune(desc); len(r) > 500 {
			desc = string(r[:497]) + "…"
		}
		req := registerPrefix + " — بند " + it.No + ": " + it.Name + " — " + it.Spec
		if r := []rune(req); len(r) > 1500 {
			req = string(r[:1497]) + "…"
		}
		reply := "صياغتي لبند " + it.No + " من ملفك. راجعها: إذا تمام اعتمدها، أو عدّلها قبل الاعتماد."
		if it.Note != "" {
			reply += "\n" + it.Note
		}
		if _, err := tx.Exec(`INSERT INTO "FormulaDraft"(module, request, name, description, expression, "resultType", direction, reply, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'proposed')`,
			it.Unit, req, it.Name, desc, it.Expr, it.Type, nullStr(it.Direction), reply); err != nil {
			return 0, err
		}
		n++
	}
	if _, err := tx.Exec(`INSERT INTO "SeedOnce"(key) VALUES ($1) ON CONFLICT DO NOTHING`, registerSeedKey); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// UnitMeasure معادلة وحدة: نتيجة الشهر الحالي والفات.
type UnitMeasure struct {
	FormulaID   string        `json:"formulaId"`
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	ResultType  string        `json:"resultType"`
	Direction   *string       `json:"direction"`
	Now         FormulaResult `json:"now"`
	Prev        FormulaResult `json:"prev"`
	Score       *float64      `json:"score"` // النسبة بعد قلب «الأقل أحسن» (للنسب الي إلها اتجاه)
	Trend       string        `json:"trend"` // better | worse | same | ""
}

// UnitPending بند من السجل ينتظر بيانات أو اعتماد.
type UnitPending struct {
	No      string `json:"no"`
	Name    string `json:"name"`
	Spec    string `json:"spec"`
	Missing string `json:"missing,omitempty"`
	DraftID string `json:"draftId,omitempty"` // مسودة تنتظر الاعتماد
}

// UnitCard وحدة بالمقاس.
type UnitCard struct {
	Key       string        `json:"key"`
	Label     string        `json:"label"`
	Icon      string        `json:"icon"`
	Desc      string        `json:"desc"`
	Score     *float64      `json:"score"`
	PrevScore *float64      `json:"prevScore"`
	Measures  []UnitMeasure `json:"measures"`
	Pending   []UnitPending `json:"pending"`
}

// UnitMeasures كل الوحدات.
type UnitMeasures struct {
	Month     string     `json:"month"`
	PrevMonth string     `json:"prevMonth"`
	Units     []UnitCard `json:"units"`
}

func (s *FormulaService) UnitMeasures() (*UnitMeasures, error) {
	today := s.today()
	cur := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	prev := cur.AddDate(0, -1, 0)
	out := &UnitMeasures{Month: cur.Format("2006-01"), PrevMonth: prev.Format("2006-01"), Units: []UnitCard{}}

	// المسودات المفتوحة من السجل لكل وحدة (حتى البند الجاهز الي ما انعتمد يبين وين ينعتمد).
	type openDraft struct {
		ID      string `db:"id"`
		Module  string `db:"module"`
		Request string `db:"request"`
	}
	drafts := []openDraft{}
	if err := s.db.Select(&drafts, `SELECT id, module, request FROM "FormulaDraft" WHERE status = 'proposed' AND request LIKE $1 || '%'`, registerPrefix); err != nil {
		return nil, err
	}

	for _, m := range formula.Modules() {
		if !m.IsUnit() {
			continue
		}
		card := UnitCard{Key: m.Key, Label: m.Label, Icon: m.Icon, Desc: m.Desc, Measures: []UnitMeasure{}, Pending: []UnitPending{}}
		fs, need, err := s.enabled(m, false)
		if err != nil {
			return nil, err
		}
		if len(fs) > 0 {
			recs, err := s.loadRecords(m, need, "", "", 2) // آخر شهرين: الحالي ثم الفات
			if err != nil {
				return nil, err
			}
			byID := map[string]FormulaRecord{}
			for _, r := range recs {
				byID[r.ID] = r
			}
			rNow, okNow := byID[cur.Format("2006-01-02")]
			rPrev, okPrev := byID[prev.Format("2006-01-02")]
			var sumNow, sumPrev float64
			var nNow, nPrev int
			for _, f := range fs {
				um := UnitMeasure{FormulaID: f.ID, Name: f.Name, Description: f.Description, ResultType: f.ResultType, Direction: f.Direction}
				one := []enabledFormula{f}
				if okNow {
					um.Now = s.resultsFor(one, rNow)[0]
				}
				if okPrev {
					um.Prev = s.resultsFor(one, rPrev)[0]
				}
				vNow, hasNow := numResult(um.Now)
				vPrev, hasPrev := numResult(um.Prev)
				dir := derefStr(f.Direction)
				if f.ResultType == formula.TPct && dir != "" {
					if hasNow {
						sc := scoreOf(vNow, dir)
						um.Score = &sc
						sumNow += sc
						nNow++
					}
					if hasPrev {
						sumPrev += scoreOf(vPrev, dir)
						nPrev++
					}
				}
				if hasNow && hasPrev && dir != "" {
					switch d := vNow - vPrev; {
					case math.Abs(d) < 0.05:
						um.Trend = "same"
					case (d > 0) == (dir == formula.DirUp):
						um.Trend = "better"
					default:
						um.Trend = "worse"
					}
				}
				card.Measures = append(card.Measures, um)
			}
			if nNow > 0 {
				v := math.Round(sumNow/float64(nNow)*10) / 10
				card.Score = &v
			}
			if nPrev > 0 {
				v := math.Round(sumPrev/float64(nPrev)*10) / 10
				card.PrevScore = &v
			}
		}
		for _, it := range formula.Register() {
			if it.Unit != m.Key {
				continue
			}
			p := UnitPending{No: it.No, Name: it.Name, Spec: it.Spec, Missing: it.Missing}
			if it.Ready() {
				tag := registerPrefix + " — بند " + it.No + ":"
				for _, d := range drafts {
					if d.Module == m.Key && strings.HasPrefix(d.Request, tag) {
						p.DraftID = d.ID
					}
				}
				if p.DraftID == "" {
					continue // انعتمد (أو انرفض) — مكانه بالمعادلات
				}
			}
			card.Pending = append(card.Pending, p)
		}
		out.Units = append(out.Units, card)
	}
	return out, nil
}

func numResult(r FormulaResult) (float64, bool) {
	if r.Error != "" {
		return 0, false
	}
	v, ok := r.Value.(float64)
	return v, ok
}

// scoreOf النسبة كـ«الأعلى أحسن» بين ٠ و١٠٠.
func scoreOf(v float64, dir string) float64 {
	if dir == formula.DirDown {
		v = 100 - v
	}
	return math.Max(0, math.Min(100, v))
}
