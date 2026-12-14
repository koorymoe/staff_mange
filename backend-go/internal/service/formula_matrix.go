package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"staffmange-api/internal/formula"
)

// ═══ 🧮 ماتركس يكتب المعادلة (دازاي 12-13) ═══
// «اسوي معادله عد ماتركس اشرحله شنو اريد وهوه يطبقه ع النظام يكون ادخاله ع النظام يدوي».
// المالك يكتب بكلامه، ماتركس يقرا خانات القسم ويجرّب المعادلة على سجلات حقيقية لحد ما تشتغل،
// ويحفظها **مسودة** بس. ما تدخل الشغل إلا من يضغط المالك «اعتمد» (ويگدر يعدّلها قبلها).
// السجلات تروح للذكاء برموزها (رمز المشروع، زبون #n) — بلا أسماء.

type FormulaDraft struct {
	ID               string       `db:"id" json:"id"`
	Module           string       `db:"module" json:"module"`
	Request          string       `db:"request" json:"request"`
	FormulaID        *string      `db:"formulaId" json:"formulaId"`
	Name             *string      `db:"name" json:"name"`
	Description      *string      `db:"description" json:"description"`
	Expression       *string      `db:"expression" json:"expression"`
	ResultType       *string      `db:"resultType" json:"resultType"`
	Direction        *string      `db:"direction" json:"direction"`
	Reply            *string      `db:"reply" json:"reply"`
	Status           string       `db:"status" json:"status"`
	AppliedFormulaID *string      `db:"appliedFormulaId" json:"appliedFormulaId"`
	CreatedByID      *string      `db:"createdById" json:"-"`
	CreatedAt        time.Time    `db:"createdAt" json:"createdAt"`
	DecidedAt        *time.Time   `db:"decidedAt" json:"decidedAt"`
	Test             *FormulaTest `db:"-" json:"test,omitempty"`
}

var ErrDraftNotFound = errors.New("المسودة غير موجودة")

// FormulaGuide شرح اللغة — نفسه لماتركس وللشاشة.
func FormulaGuide() string {
	var b strings.Builder
	b.WriteString(`لغة المعادلات (عربي، بلا برمجة):
- الحساب: + - * / ^ وأقواس. ٪ بعد الرقم = تقسيم على ١٠٠ (5% = 0.05). الأرقام عربية أو إنگليزية، وفاصل الآلاف _ (100_000_000).
- المقارنة: < > <= >= = (يساوي) != (ما يساوي). ما تنربط مقارنتين ورا بعض: اكتب س > 1 و س < 5.
- الشروط: و · او · ليس (أو مو). صح / غلط.
- اذا الشرط فـ النتيجة والا نتيجة_ثانية — وتنربط: اذا … فـ … والا اذا … فـ … والا …  (بلا «والا» والنتيجة فارغة إذا الشرط غلط).
- متغيرات: خلي الاسم = قيمة (أو ليكن الاسم = قيمة) — كل سطر وحدة، والسطر الأخير هو النتيجة.
- النص بين "…" أو «…». التاريخ ناقص تاريخ = أيام، وتاريخ + رقم = تاريخ. «اليوم» = تاريخ اليوم.
- خانة فارغة بالحساب تطلع خطأ: استعمل بديل(الخانة، 0) أو فارغ(الخانة).
- «بلا_قيمة» = نتيجة فارغة مقصودة: قسمة(أ × 100، ب، بلا_قيمة) تطلع «—» إذا ب صفر (بدل صفر وهمي).
- أقسام «مقاس الوحدات» (unit_…): السجل = شهر، والخانات مجاميع الشهر للوحدة كلها. النسبة اكتبها رقم من ١٠٠ بنوع «نسبة»، وحدد الاتجاه: up إذا الأعلى أحسن، down إذا الأقل أحسن.
- ملاحظة: # لآخر السطر.
- النسب بالخانات أرقام من ١٠٠ (نسبة_المحتجز = 10 يعني ١٠٪): قيمة_العقد * نسبة_المحتجز / 100 أو قيمة_العقد * نسبة_المحتجز%.
- نوع النتيجة: رقم · مبلغ · نسبة (رقم من ١٠٠) · نص · صح/غلط · تاريخ · لون (النتيجة نص: "أحمر" أو "أصفر" أو "أخضر" أو "أزرق" أو "رمادي").
الدوال:
`)
	for _, f := range formula.Funcs() {
		fmt.Fprintf(&b, "- %s: %s — مثال: %s\n", f.Name, f.Desc, f.Example)
	}
	return b.String()
}

func moduleFieldsText(m *formula.Module) string {
	var b strings.Builder
	fmt.Fprintf(&b, "القسم «%s» (%s) — %s. الخانات:\n", m.Label, m.Key, m.Desc)
	for _, fd := range m.Fields {
		fmt.Fprintf(&b, "- %s [%s]", fd.Name, formula.TypeLabels[fd.Type])
		if fd.Desc != "" {
			b.WriteString(": " + fd.Desc)
		}
		b.WriteString("\n")
	}
	return b.String()
}

const formulaSystem = `انت ماتركس، تساعد صاحب الشركة يكتب «معادلات» لأقسام النظام. هو يشرح بكلامه العراقي شنو يريد، وانت:
١) تختار القسم والخانات المناسبة (بس الخانات الموجودة — لا تخترع خانة).
٢) تكتب المعادلة بلغة المعادلات تحت، بأبسط شكل يفهمه شخص مو مبرمج، وتسمّيها اسم قصير واضح.
٣) تجربها بـformula_try على سجلات حقيقية. إذا طلع خطأ صلّحه وجرّب مرة ثانية (لحد ٤ مرات).
٤) من تشتغل، تحفظها بـformula_propose (مسودة — ما تدخل الشغل إلا من يعتمدها المالك).
٥) تجاوب بالعراقي بسطرين أو ثلاثة: شنو تسوي المعادلة، ومثال من نتيجة التجربة، وإذا أكو شي لازم ينتبهله (خانة فارغة ببعض السجلات مثلاً).
إذا الطلب ما ينحسب من الخانات الموجودة، گول بصراحة شنو الناقص وما تحفظ شي. لا تحط أرقام من عندك ما ذكرها.
اختار نوع النتيجة الصح: «color» إذا يريد ألوان، «yesno» إذا سؤال صح/غلط أو تنبيه، «money» للمبالغ، «percent» للنسب، «number» للأعداد، «date» للتواريخ، «text» للكلام.
إذا يريد «نبهني/بلغني» لما يصير شي: النوع yesno ويا notify=true.

`

func (s *FormulaService) draftTools(actor string, fixedModule string, onPropose func(d FormulaDraft) (string, error)) []agentTool {
	modProp := map[string]any{"type": "string", "description": "رمز القسم مثل pm_projects"}
	getMod := func(in map[string]any) (*formula.Module, error) {
		k := strArg(in, "module")
		if fixedModule != "" && k == "" {
			k = fixedModule
		}
		m := formula.ModuleByKey(k)
		if m == nil {
			return nil, fmt.Errorf("ماكو قسم بالرمز «%s» — شوف formula_modules", k)
		}
		return m, nil
	}
	return []agentTool{{
		Name: "formula_modules",
		Desc: "أقسام النظام الي تنكتبلها معادلات (رمز القسم واسمه ووصفه).",
		Run: func(map[string]any, *nameMask) (string, error) {
			var b strings.Builder
			for _, m := range formula.Modules() {
				fmt.Fprintf(&b, "- %s: %s %s — %s\n", m.Key, m.Icon, m.Label, m.Desc)
			}
			return b.String(), nil
		},
	}, {
		Name:  "formula_fields",
		Desc:  "خانات قسم (أسماؤها كما تنكتب بالمعادلة وأنواعها) والمعادلات الموجودة بيه، وشرح لغة المعادلات.",
		Props: map[string]any{"module": modProp},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			m, err := getMod(in)
			if err != nil {
				return "", err
			}
			out := moduleFieldsText(m)
			fs, _ := s.List(m.Key, false)
			if len(fs) > 0 {
				out += "\nالمعادلات الموجودة:\n"
				for _, f := range fs {
					out += fmt.Sprintf("- [%s] %s (%s): %s\n", f.ID, f.Name, f.ResultType, strings.ReplaceAll(f.Expression, "\n", " ⏎ "))
				}
			}
			return out + "\n" + FormulaGuide(), nil
		},
	}, {
		Name: "formula_try",
		Desc: "يجرّب معادلة على سجلات حقيقية من القسم ويرجّع النتيجة لكل سجل أو الخطأ بمكانه.",
		Props: map[string]any{"module": modProp, "expression": map[string]any{"type": "string"},
			"resultType": map[string]any{"type": "string", "enum": formula.ResultTypes}},
		Req: []string{"expression", "resultType"},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			m, err := getMod(in)
			if err != nil {
				return "", err
			}
			t, err := s.Test(m.Key, strArg(in, "expression"), strArg(in, "resultType"), "", 6)
			if err != nil {
				return "", err
			}
			return testText(t), nil
		},
	}, {
		Name: "formula_propose",
		Desc: "يحفظ المعادلة مسودة تنتظر اعتماد المالك (ما تدخل الشغل لحد ما يعتمدها). formulaId إذا تعديل معادلة موجودة.",
		Props: map[string]any{"module": modProp, "name": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"},
			"expression": map[string]any{"type": "string"}, "resultType": map[string]any{"type": "string", "enum": formula.ResultTypes},
			"notify":    map[string]any{"type": "boolean", "description": "تنبيه المالك لما تصير صح (للنوع yesno بس)"},
			"direction": map[string]any{"type": "string", "enum": []string{formula.DirUp, formula.DirDown}, "description": "للنسب: up الأعلى أحسن، down الأقل أحسن"},
			"formulaId": map[string]any{"type": "string"}},
		Req: []string{"name", "expression", "resultType"},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			m, err := getMod(in)
			if err != nil {
				return "", err
			}
			expr, typ := strArg(in, "expression"), strArg(in, "resultType")
			if !validResultType(typ) {
				return "", errors.New("نوع النتيجة غير معروف")
			}
			if _, err := compileFor(m, expr); err != nil {
				return "", fmt.Errorf("المعادلة بيها خطأ، صلّحها وجرّبها قبل الحفظ: %v", err)
			}
			desc := strArg(in, "description")
			if n, _ := in["notify"].(bool); n && typ == formula.TBool && !strings.Contains(desc, "🔔") {
				desc = strings.TrimSpace("🔔 " + desc)
			}
			d := FormulaDraft{Module: m.Key, Name: nullStr(strArg(in, "name")), Description: nullStr(desc), Expression: &expr, ResultType: &typ}
			if dir := strArg(in, "direction"); dir == formula.DirUp || dir == formula.DirDown {
				d.Direction = &dir
			}
			if fid := strArg(in, "formulaId"); fid != "" {
				f, err := s.Get(fid)
				if err != nil || f.Module != m.Key || f.ArchivedAt != nil {
					return "", errors.New("المعادلة المطلوب تعديلها ما موجودة بهذا القسم")
				}
				d.FormulaID = &fid
			}
			return onPropose(d)
		},
	}}
}

func testText(t *FormulaTest) string {
	if t.Error != nil {
		out := "❌ خطأ: " + t.Error.Error()
		return out
	}
	var b strings.Builder
	if len(t.Records) == 0 {
		return "✅ المعادلة صحيحة، بس ماكو سجلات بالقسم حتى تنجرّب."
	}
	for _, r := range t.Records {
		inputs := []string{}
		for _, u := range t.Uses {
			inputs = append(inputs, u+"="+r.Inputs[u])
		}
		if r.Error != "" {
			fmt.Fprintf(&b, "- %s: ⚠️ %s (%s)\n", r.Code, r.Error, strings.Join(inputs, "، "))
		} else {
			fmt.Fprintf(&b, "- %s: %s (%s)\n", r.Code, r.Display, strings.Join(inputs, "، "))
		}
	}
	return b.String()
}

// RegisterFormulaTools يضيف أدوات المعادلات لمحادثة ماتركس العامة (للمالك والمدير — مو بخريطة الصلاحيات).
func (s *FormulaService) RegisterFormulaTools(a *MatrixAgent) {
	if a == nil {
		return
	}
	for _, t := range s.draftTools("", "", func(d FormulaDraft) (string, error) {
		d.Request = "من محادثة ماتركس: " + derefStr(d.Name)
		id, err := s.insertDraft(d, nil, "proposed", "")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("✅ انحفظت مسودة (%s) — تنتظر اعتماد المالك من شاشة «🧮 المعادلات» (/formulas?draft=%s).", id, id), nil
	}) {
		a.AddTool(t)
	}
	s.agent = a
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *FormulaService) insertDraft(d FormulaDraft, actor *string, status, reply string) (string, error) {
	var id string
	err := s.db.Get(&id, `INSERT INTO "FormulaDraft"(module, request, "formulaId", name, description, expression, "resultType", reply, status, "createdById", direction)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11) RETURNING id`,
		d.Module, d.Request, d.FormulaID, d.Name, d.Description, d.Expression, d.ResultType, reply, status, actor, d.Direction)
	return id, err
}

// DraftRequest طلب من شاشة المعادلات.
type DraftRequest struct {
	Module    string `json:"module"`
	Request   string `json:"request"`
	FormulaID string `json:"formulaId"`
}

// Draft ماتركس يكتب معادلة من كلام المالك ويحفظها مسودة.
func (s *FormulaService) Draft(actor string, in DraftRequest) (*FormulaDraft, error) {
	in.Request = strings.TrimSpace(in.Request)
	if len([]rune(in.Request)) < 3 {
		return nil, errors.New("اكتب شنو تريد المعادلة تحسب")
	}
	if len([]rune(in.Request)) > 1500 {
		return nil, errors.New("الطلب طويل — اختصره")
	}
	m, err := module(in.Module)
	if err != nil {
		return nil, err
	}
	var cur *Formula
	if in.FormulaID != "" {
		if cur, err = s.Get(in.FormulaID); err != nil || cur.Module != m.Key {
			return nil, ErrFormulaNotFound
		}
	}
	if s.draft == nil && (s.agent == nil || !s.agent.Enabled("CHAT")) {
		return nil, errors.New("ماتركس مطفي هسه (ماكو مفتاح الذكاء أو الحد اليومي خلص) — تگدر تكتب المعادلة بإيدك")
	}
	var proposed *FormulaDraft
	tools := s.draftTools(actor, m.Key, func(d FormulaDraft) (string, error) {
		if d.Module != m.Key {
			return "", fmt.Errorf("الطلب على قسم %s — لا تغيّر القسم", m.Key)
		}
		proposed = &d
		return "✅ انحفظت مسودة — تنتظر اعتماد المالك.", nil
	})
	task := moduleFieldsText(m) + "\n" + FormulaGuide()
	fs, _ := s.List(m.Key, false)
	if len(fs) > 0 {
		task += "\nالمعادلات الموجودة بالقسم (تگدر تستعمل أسماءها كأفكار، بس المعادلة ما تشوف نتيجة معادلة ثانية):\n"
		for _, f := range fs {
			task += fmt.Sprintf("- [%s] %s: %s\n", f.ID, f.Name, strings.ReplaceAll(f.Expression, "\n", " ⏎ "))
		}
	}
	if cur != nil {
		task += fmt.Sprintf("\nالمطلوب تعديل المعادلة الموجودة [%s] «%s» (نوعها %s):\n%s\nاحفظ التعديل بنفس formulaId.\n", cur.ID, cur.Name, cur.ResultType, cur.Expression)
	}
	task += "\nطلب المالك: " + in.Request
	var answer string
	if s.draft != nil { // الاختبار
		answer, err = s.draft(task, tools)
	} else {
		var run *AgentRun
		run, err = s.agent.ChatStream("CHAT", formulaSystem, nil, task, nil, ChatOpts{ExtraTools: tools, Actor: actor,
			AllowTool: func(n string) bool { return strings.HasPrefix(n, "formula_") && n != "formula_modules" }})
		if run != nil {
			answer = run.Answer
		}
	}
	if err != nil {
		return nil, err
	}
	answer = strings.TrimSpace(stripMarkdown(answer))
	d := FormulaDraft{Module: m.Key, Request: in.Request}
	status := "failed"
	if proposed != nil {
		d = *proposed
		d.Request = in.Request
		status = "proposed"
		if cur != nil && d.FormulaID == nil {
			d.FormulaID = &cur.ID
		}
	} else if answer == "" {
		answer = "ما گدرت أكتبها من الخانات الموجودة — وضّح أكثر شنو تريد تحسب."
	}
	id, err := s.insertDraft(d, nullStr(actor), status, answer)
	if err != nil {
		return nil, err
	}
	return s.GetDraft(id)
}

func (s *FormulaService) GetDraft(id string) (*FormulaDraft, error) {
	var d FormulaDraft
	if err := s.db.Get(&d, `SELECT * FROM "FormulaDraft" WHERE id = $1`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrDraftNotFound
		}
		return nil, err
	}
	if d.Status == "proposed" && d.Expression != nil {
		typ := formula.TNum
		if d.ResultType != nil {
			typ = *d.ResultType
		}
		if t, err := s.Test(d.Module, *d.Expression, typ, "", 5); err == nil {
			d.Test = t
		}
	}
	return &d, nil
}

// Drafts آخر المسودات (المفتوحة أول).
func (s *FormulaService) Drafts(moduleKey string) ([]FormulaDraft, error) {
	rows := []FormulaDraft{}
	err := s.db.Select(&rows, `SELECT * FROM "FormulaDraft" WHERE ($1 = '' OR module = $1)
		ORDER BY (status = 'proposed') DESC, "createdAt" DESC LIMIT 80`, moduleKey)
	return rows, err
}

// ApplyDraft المالك يعتمد المسودة (ويگدر يعدّلها قبل). ترجع المعادلة الي انحفظت.
func (s *FormulaService) ApplyDraft(actor, id string, in FormulaInput) (*Formula, error) {
	d, err := s.GetDraft(id)
	if err != nil {
		return nil, err
	}
	if d.Status != "proposed" {
		return nil, errors.New("المسودة مو مفتوحة")
	}
	in.Module = d.Module
	if in.Name == "" {
		in.Name = derefStr(d.Name)
	}
	if in.Expression == "" {
		in.Expression = derefStr(d.Expression)
	}
	if in.ResultType == "" {
		in.ResultType = derefStr(d.ResultType)
	}
	if in.Direction == "" {
		in.Direction = derefStr(d.Direction)
	}
	if in.Description == "" {
		in.Description = strings.TrimSpace(strings.TrimPrefix(derefStr(d.Description), "🔔"))
		if strings.HasPrefix(derefStr(d.Description), "🔔") && in.ResultType == formula.TBool {
			in.Notify = true
		}
	}
	source, from := "matrix", "من ماتركس: "
	if strings.HasPrefix(d.Request, registerPrefix) {
		source, from = "manual", "" // مسودة السجل الموحد: المالك هو الي يعتمدها، مو ماتركس
	}
	if in.Note == "" {
		in.Note = from + d.Request
		if r := []rune(in.Note); len(r) > 300 {
			in.Note = string(r[:297]) + "…"
		}
	}
	var f *Formula
	if d.FormulaID != nil {
		f, err = s.Update(actor, *d.FormulaID, in, source)
	} else {
		f, err = s.Create(actor, in, source)
	}
	if err != nil {
		return nil, err
	}
	res, err := s.db.Exec(`UPDATE "FormulaDraft" SET status = 'applied', "appliedFormulaId" = $2, "decidedAt" = now() WHERE id = $1 AND status = 'proposed'`, id, f.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errors.New("المسودة انحسمت من مكان ثاني")
	}
	return f, nil
}

func (s *FormulaService) RejectDraft(id string) error {
	res, err := s.db.Exec(`UPDATE "FormulaDraft" SET status = 'rejected', "decidedAt" = now() WHERE id = $1 AND status IN ('proposed', 'failed')`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDraftNotFound
	}
	return nil
}
