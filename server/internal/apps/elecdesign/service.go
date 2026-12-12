// Package elecdesign — «تصميم الكهرباء» (rules/ELEC-DESIGN.md): المحور الهندسي التأسيسي — الأحمال واختيار
// المنظومة، شبكة الألواح، الكابلات، الإنفرترات، بورد الكهرباء، التأريض، البطاريات، وبورد الحماية — كل رقم يدوي
// والمحرك يحسب جنبه، والمساعد يقترح وما يقرر، ورئيس التصميم يعتمد. وويّاه حاسبة الطاقة الشمسية (نقل القديم).
package elecdesign

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
	// Advisor (اختياري) رأي مكتوب من نموذج ذكاء عبر بوابة الوكلاء — نفس حكم المساعد: ملاحظة تنسجل اقتراح، ما تغيّر شي.
	Advisor func(ctx context.Context, summary string) (string, error)
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "مو موجود"}

var keyRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]{0,30}$`)

var StatusAr = map[string]string{"draft": "مسودة", "review": "بالمراجعة", "approved": "معتمد", "returned": "راجع للتعديل"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, typ, id string, ch map[string]any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: typ, TargetID: id, Changes: ch, Reason: reason}))
}

func (s *Service) holders(ctx context.Context, tx *sql.Tx, act core.Action) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2) ORDER BY a.id`, clock.Day(s.now()), string(act))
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

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string, high bool) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "elec", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// ── التحقق من المدخلات: أرقام منطقية بس، والباقي حر ──

func validate(in Inputs, ov Overrides) error {
	bad := func(ok bool, msg string) error {
		if !ok {
			return uerr{Msg: msg}
		}
		return nil
	}
	if len(in.Loads.Items) > 200 || len(in.Cables.Runs) > 60 {
		return uerr{Msg: "الأجهزة لحد 200 والكابلات لحد 60"}
	}
	for _, a := range in.Loads.Items {
		if utf8.RuneCountInString(a.Name) > 100 || a.Watts < 0 || a.Watts > 1e6 || a.Qty < 0 || a.Qty > 1000 ||
			a.DayHours < 0 || a.NightHours < 0 || a.DayHours+a.NightHours > 24 || a.Surge < 0 || a.Surge > 10 {
			return uerr{Msg: "جهاز «" + a.Name + "»: الواط والعدد موجبة، والساعات (نهار + ليل) لحد 24، والإقلاع لحد 10"}
		}
	}
	for _, r := range in.Cables.Runs {
		if utf8.RuneCountInString(r.Name) > 100 || r.Current < 0 || r.Length < 0 || r.Length > 2000 || r.Voltage < 0 || r.MaxDrop < 0 || r.MaxDrop > 20 ||
			(r.Kind != "" && r.Kind != "dc" && r.Kind != "ac1" && r.Kind != "ac3") || (r.Material != "" && r.Material != "cu" && r.Material != "al") {
			return uerr{Msg: "كابل «" + r.Name + "»: النوع dc/ac1/ac3، والمادة نحاس/ألمنيوم، والأرقام موجبة"}
		}
	}
	l, p, b, e := in.Loads, in.PV, in.Battery, in.Earthing
	for _, err := range []error{
		bad(l.Diversity >= 0 && l.Diversity <= 1, "معامل التزامن بين 0 و1"),
		bad(l.GridHours >= 0 && l.GridHours <= 24, "ساعات الوطنية لحد 24"),
		bad(l.Phases == 0 || l.Phases == 1 || l.Phases == 3, "الفاز 1 أو 3"),
		bad(l.SystemType == "" || l.SystemType == "auto" || SysTypeAr[l.SystemType] != "", "نوع المنظومة مو معروف"),
		bad(p.PR >= 0 && p.PR <= 1, "نسبة الأداء بين 0 و1"),
		bad(p.SunHours >= 0 && p.SunHours <= 12, "ساعات الشمس لحد 12"),
		bad(p.CoefVoc <= 0 && p.CoefVoc > -2, "معامل حرارة Voc سالب (مثلاً −0.28)"),
		bad(p.TMin >= -40 && p.TMin <= 40 && p.TCellMax >= 0 && p.TCellMax <= 100, "درجات الحرارة مو منطقية"),
		bad(p.MpptCount >= 0 && p.MpptCount <= 12, "عدد الـMPPT لحد 12"),
		bad(in.Inverters.UnitPhases == 0 || in.Inverters.UnitPhases == 1 || in.Inverters.UnitPhases == 3, "فاز الإنفرتر 1 أو 3"),
		bad(in.Inverters.MaxParallel >= 0 && in.Inverters.MaxParallel <= 16, "التوازي لحد 16"),
		bad(in.Dist.Levels == 0 || in.Dist.Levels == 1 || in.Dist.Levels == 2, "البورد مرحلة وحدة أو مرحلتين"),
		bad(in.Dist.SubBoards >= 0 && in.Dist.SubBoards <= 12, "البوردات الفرعية لحد 12"),
		bad(in.Dist.FeederLen >= 0 && in.Dist.FeederLen <= 500, "طول التغذية لحد 500 m"),
		bad(in.Dist.Spare >= 0 && in.Dist.Spare <= 1, "الاحتياط بين 0 و1"),
		bad(in.Dist.Phases == 0 || in.Dist.Phases == 1 || in.Dist.Phases == 3, "فاز البورد 1 أو 3"),
		bad(len(in.Dist.Sources) <= 3, "المصادر لحد 3"),
		bad(e.System == "" || e.System == "TT" || e.System == "TN-S" || e.System == "TN-C-S", "نظام التأريض TT أو TN-S أو TN-C-S"),
		bad(e.Resistivity >= 0 && e.Resistivity <= 10000 && e.RodLength >= 0 && e.RodLength <= 30, "مقاومة التربة أو طول القضيب مو منطقي"),
		bad(b.DoD >= 0 && b.DoD <= 1 && b.Efficiency >= 0 && b.Efficiency <= 1, "عمق التفريغ والكفاءة بين 0 و1"),
		bad(b.Autonomy >= 0 && b.Autonomy <= 7, "أيام الاستقلال لحد 7"),
		bad(b.Chemistry == "" || b.Chemistry == "lifepo4" || b.Chemistry == "lead", "نوع البطارية ليثيوم أو رصاص"),
	} {
		if err != nil {
			return err
		}
	}
	for _, src := range in.Dist.Sources {
		if SourceAr[src] == "" {
			return uerr{Msg: "مصدر مو معروف: " + src}
		}
	}
	secs := map[string]bool{}
	for _, k := range SectionKeys {
		secs[k.Key] = true
	}
	if len(ov) > 200 {
		return uerr{Msg: "الأرقام اليدوية لحد 200"}
	}
	for k, v := range ov {
		sec, key, found := strings.Cut(k, ".")
		if !found || !secs[sec] || !keyRe.MatchString(key) {
			return uerr{Msg: "رقم يدوي على حقل مو معروف: " + k}
		}
		if v < 0 || v > 1e7 {
			return uerr{Msg: "الرقم اليدوي لازم موجب: " + k}
		}
	}
	return nil
}

// ── ١ التصميم ──

type DesignIn struct {
	Title     string `json:"title"`
	ProjectID string `json:"projectId"`
	PlanSetID string `json:"plansetId"`
}

func (s *Service) Create(ctx context.Context, by core.Actor, in DesignIn) (string, error) {
	in.Title = strings.TrimSpace(in.Title)
	if l := utf8.RuneCountInString(in.Title); l < 2 || l > 200 {
		return "", uerr{Msg: "اكتب عنوان التصميم (مثلاً: منظومة بيت أبو علي 10kW)"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var project, planset any
		if in.ProjectID != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id::text = $1 AND status IN ('active','hold'))`, in.ProjectID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return uerr{Msg: "المشروع مو موجود أو مسكّر"}
			}
			project = in.ProjectID
		}
		if in.PlanSetID != "" {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM plan_sets WHERE id::text = $1 AND archived_at IS NULL)`, in.PlanSetID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return uerr{Msg: "سيت المخططات مو موجود أو مؤرشف"}
			}
			planset = in.PlanSetID
		}
		def, _ := json.Marshal(Defaults())
		var code string
		if err := tx.QueryRowContext(ctx, `INSERT INTO elec_designs (title, project_id, planset_id, designer_id, inputs, created_by, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$4,$6,$6) RETURNING id, code`, in.Title, project, planset, by.ID, def, s.now()).Scan(&id, &code); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWork, "elec_design", id, map[string]any{"code": code, "title": in.Title}, "")
	})
	return id, err
}

type design struct {
	id, code, title, status, designer string
	inputs                            Inputs
	ov                                Overrides
	archived                          bool
}

func (s *Service) lock(ctx context.Context, tx *sql.Tx, id string) (design, error) {
	var d design
	var in, ov []byte
	err := tx.QueryRowContext(ctx, `SELECT id, code, title, status, designer_id, inputs, overrides, archived_at IS NOT NULL FROM elec_designs WHERE id::text = $1 FOR UPDATE`, id).
		Scan(&d.id, &d.code, &d.title, &d.status, &d.designer, &in, &ov, &d.archived)
	if errors.Is(err, sql.ErrNoRows) {
		return d, errNo
	}
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(in, &d.inputs); err != nil {
		return d, err
	}
	return d, json.Unmarshal(ov, &d.ov)
}

// mine المصمم على تصميمه هو بس (غيره = 404) وبمسودة أو راجع.
func (s *Service) mine(ctx context.Context, tx *sql.Tx, by core.Actor, id string) (design, error) {
	d, err := s.lock(ctx, tx, id)
	if err != nil {
		return d, err
	}
	if d.archived || d.designer != by.ID {
		return d, errNo
	}
	if d.status == "review" || d.status == "approved" {
		return d, uerr{Msg: "التصميم " + StatusAr[d.status] + " — ما يتعدل هسه"}
	}
	return d, nil
}

type SaveIn struct {
	Title     *string   `json:"title"`
	Inputs    Inputs    `json:"inputs"`
	Overrides Overrides `json:"overrides"`
}

// Save المدخلات والأرقام اليدوية — والاقتراحات المعلّقة تصير «قديمة» (انبنت على أرقام تغيّرت).
func (s *Service) Save(ctx context.Context, by core.Actor, id string, in SaveIn) (Result, error) {
	if in.Overrides == nil {
		in.Overrides = Overrides{}
	}
	if err := validate(in.Inputs, in.Overrides); err != nil {
		return Result{}, err
	}
	var res Result
	err := s.tx(ctx, func(tx *sql.Tx) error {
		d, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		title := d.title
		if in.Title != nil {
			title = strings.TrimSpace(*in.Title)
			if l := utf8.RuneCountInString(title); l < 2 || l > 200 {
				return uerr{Msg: "العنوان من 2 لـ200 حرف"}
			}
		}
		ib, _ := json.Marshal(in.Inputs)
		ob, _ := json.Marshal(in.Overrides)
		if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET title = $2, inputs = $3, overrides = $4, updated_at = $5 WHERE id = $1`, d.id, title, ib, ob, s.now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE elec_suggestions SET decision = 'stale' WHERE design_id = $1 AND decision = 'pending'`, d.id); err != nil {
			return err
		}
		res = Compute(in.Inputs, in.Overrides)
		return record(ctx, tx, by, ActWork, "elec_design", d.id, map[string]any{"saved": true, "manual": len(in.Overrides)}, "")
	})
	return res, err
}

// Copilot ٤ المساعد: يقرا التصميم المحفوظ ويسجّل اقتراحاته (المعلّقة القديمة تصير «قديمة»). ما يغيّر شي بالتصميم.
func (s *Service) Copilot(ctx context.Context, by core.Actor, id string) ([]SuggestionRow, error) {
	var out []SuggestionRow
	err := s.tx(ctx, func(tx *sql.Tx) error {
		d, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		res := Compute(d.inputs, d.ov)
		list := Suggest(d.inputs, d.ov, res)
		if s.Advisor != nil {
			if txt, err := s.Advisor(ctx, summary(res)); err == nil && strings.TrimSpace(txt) != "" {
				r := []rune(strings.TrimSpace(txt))
				if len(r) > 480 {
					r = r[:480]
				}
				list = append(list, Suggestion{Section: "loads", Code: "ai_review", Level: "info", Text: string(r), Why: "رأي نموذج الذكاء — للاطلاع، القرار إلك", Apply: nil})
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE elec_suggestions SET decision = 'stale' WHERE design_id = $1 AND decision = 'pending'`, d.id); err != nil {
			return err
		}
		for _, sg := range list {
			var ap any
			if len(sg.Apply) > 0 {
				b, _ := json.Marshal(sg.Apply)
				ap = b
			}
			src := "rules"
			if sg.Code == "ai_review" {
				src = "ai"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO elec_suggestions (design_id, section, code, level, text, why, apply, source, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				d.id, sg.Section, sg.Code, sg.Level, sg.Text, sg.Why, ap, src, s.now()); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, by, ActWork, "elec_design", d.id, map[string]any{"copilot": len(list)}, ""); err != nil {
			return err
		}
		out, err = suggestions(ctx, tx, d.id)
		return err
	})
	return out, err
}

func summary(r Result) string {
	var b strings.Builder
	b.WriteString("راجع تصميم منظومة طاقة شمسية بالعراق، وجاوب بثلاث نقاط قصيرة بالعربي: شنو الخطر وشنو البديل. ماكو أسماء.\n")
	for _, s := range r.Sections {
		b.WriteString("\n# " + s.Title + "\n")
		for _, v := range s.Vals {
			fmt.Fprintf(&b, "- %s: %.2f %s\n", v.Label, v.Final, v.Unit)
		}
		for _, c := range s.Checks {
			if c.Level != "ok" {
				b.WriteString("! " + c.Text + "\n")
			}
		}
	}
	return b.String()
}

// Decide ٤.٢ قرار الاقتراح بإيد موظف: القبول يكتب أرقامه يدوي بالتصميم (بنفس المعاملة)، والتجاهل يتسجل.
func (s *Service) Decide(ctx context.Context, by core.Actor, sugID, decision string) error {
	if by.Kind != core.Staff {
		return errNo // المساعد (أو أي وكيل) ما يقرر اقتراحه
	}
	if decision != "accepted" && decision != "ignored" {
		return uerr{Msg: "القرار قبول أو تجاهل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var designID, st string
		var ap []byte
		err := tx.QueryRowContext(ctx, `SELECT design_id, decision, apply FROM elec_suggestions WHERE id::text = $1 FOR UPDATE`, sugID).Scan(&designID, &st, &ap)
		if errors.Is(err, sql.ErrNoRows) {
			return errNo
		}
		if err != nil {
			return err
		}
		d, err := s.mine(ctx, tx, by, designID)
		if err != nil {
			return err
		}
		if st != "pending" {
			return uerr{Msg: "الاقتراح محسوم أو قديم — شغّل المساعد من جديد"}
		}
		if decision == "accepted" {
			if len(ap) == 0 {
				return uerr{Msg: "هذا الاقتراح نصيحة بلا رقم — طبّقها بإيدك أو تجاهلها"}
			}
			var apply map[string]float64
			if err := json.Unmarshal(ap, &apply); err != nil {
				return err
			}
			if d.ov == nil {
				d.ov = Overrides{}
			}
			for k, v := range apply {
				d.ov[k] = v
			}
			ob, _ := json.Marshal(d.ov)
			if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET overrides = $2, updated_at = $3 WHERE id = $1`, d.id, ob, s.now()); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE elec_suggestions SET decision = $2, decided_by = $3, decided_at = $4 WHERE id::text = $1`, sugID, decision, by.ID, s.now()); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWork, "elec_suggestion", sugID, map[string]any{"decision": decision}, "")
	})
}

// Submit ٣.١ المصمم يرسل: لقطة النتيجة تنحفظ، والتصميم يتقفل، ورؤساء التصميم يتبلّغون.
func (s *Service) Submit(ctx context.Context, by core.Actor, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		d, err := s.mine(ctx, tx, by, id)
		if err != nil {
			return err
		}
		res := Compute(d.inputs, d.ov)
		if len(d.inputs.Loads.Items) == 0 {
			if _, ok := d.ov["loads.peakW"]; !ok {
				return uerr{Msg: "اكتب جدول الأحمال (أو الحمل الأقصى بإيدك) قبل الإرسال"}
			}
		}
		rb, _ := json.Marshal(res)
		if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET status = 'review', result = $2, submitted_at = $3, updated_at = $3 WHERE id = $1`, d.id, rb, s.now()); err != nil {
			return err
		}
		to, err := s.holders(ctx, tx, ActReview)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, to, by.ID, "⚡ تصميم كهرباء ينتظر اعتمادك: "+d.code+" — "+d.title, "/command/elec?open="+d.id, "elec:"+d.id+":submit:"+s.now().Format(time.RFC3339), false); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWork, "elec_design", d.id, map[string]any{"status": "review", "dangers": countLevel(res, "danger")}, "")
	})
}

func countLevel(r Result, level string) int {
	n := 0
	for _, s := range r.Sections {
		for _, c := range s.Checks {
			if c.Level == level {
				n++
			}
		}
	}
	return n
}

// Review ٣.٢ رئيس التصميم: يعتمد (بالمراجعة بس، مو شغله هو، وماكو فحص «خطر» إلا بملاحظة) أو يرجّع بملاحظة.
func (s *Service) Review(ctx context.Context, by core.Actor, id, decision, note string) error {
	note = strings.TrimSpace(note)
	if by.Kind != core.Staff {
		return errNo
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		d, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if d.archived {
			return errNo
		}
		if d.designer == by.ID {
			return uerr{Msg: "ما تراجع تصميمك إنت — يراجعه رئيس تصميم ثاني"}
		}
		switch decision {
		case "approve":
			if d.status != "review" {
				return uerr{Msg: "يعتمد اللي بالمراجعة بس"}
			}
			var dangers int
			var rb []byte
			if err := tx.QueryRowContext(ctx, `SELECT result FROM elec_designs WHERE id = $1`, d.id).Scan(&rb); err != nil {
				return err
			}
			var res Result
			if err := json.Unmarshal(rb, &res); err == nil {
				dangers = countLevel(res, "danger")
			}
			if dangers > 0 && utf8.RuneCountInString(note) < 5 {
				return uerr{Msg: fmt.Sprintf("بالتصميم %d فحص خطر — اكتب ليش تعتمده (ملاحظة 5 أحرف+)", dangers)}
			}
			var n any
			if note != "" {
				n = note
			}
			if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET status = 'approved', review_note = $2, reviewed_by = $3, reviewed_at = $4, updated_at = $4 WHERE id = $1`, d.id, n, by.ID, s.now()); err != nil {
				return err
			}
			if err := notify(ctx, tx, []string{d.designer}, by.ID, "✅ انعتمد تصميم الكهرباء "+d.code+" — "+d.title, "/command/elec?open="+d.id, "elec:"+d.id+":approved", false); err != nil {
				return err
			}
		case "return":
			if d.status != "review" && d.status != "approved" {
				return uerr{Msg: "يرجع اللي بالمراجعة أو المعتمد بس"}
			}
			if utf8.RuneCountInString(note) < 5 || utf8.RuneCountInString(note) > 1000 {
				return uerr{Msg: "اكتب ملاحظة الإرجاع (5 أحرف على الأقل)"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET status = 'returned', review_note = $2, reviewed_by = $3, reviewed_at = $4, updated_at = $4 WHERE id = $1`, d.id, note, by.ID, s.now()); err != nil {
				return err
			}
			if err := notify(ctx, tx, []string{d.designer}, by.ID, "↩️ رجع تصميم الكهرباء "+d.code+" للتعديل: "+note, "/command/elec?open="+d.id, "elec:"+d.id+":returned:"+s.now().Format(time.RFC3339), true); err != nil {
				return err
			}
		default:
			return uerr{Msg: "القرار اعتماد أو إرجاع"}
		}
		return record(ctx, tx, by, ActReview, "elec_design", d.id, map[string]any{"decision": decision}, note)
	})
}

// Archive أرشفة بسبب (المصمم لمسودته، أو رئيس التصميم لأي تصميم).
func (s *Service) Archive(ctx context.Context, by core.Actor, id, reason string, reviewer bool) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الأرشفة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		d, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if d.archived || (!reviewer && d.designer != by.ID) {
			return errNo
		}
		if _, err := tx.ExecContext(ctx, `UPDATE elec_designs SET archived_at = $2, archived_by = $3, archive_reason = $4 WHERE id = $1`, d.id, s.now(), by.ID, reason); err != nil {
			return err
		}
		return record(ctx, tx, by, ActWork, "elec_design", d.id, map[string]any{"archived": true}, reason)
	})
}

// ── الحاسبة والإعدادات ──

func (s *Service) SolarDefaults(ctx context.Context) (SolarParams, error) {
	var b []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT solar FROM elec_settings`).Scan(&b); err != nil {
		return SolarParams{}, err
	}
	var p SolarParams
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	return merge(p, DefaultSolar()), nil
}

func (s *Service) Solar(ctx context.Context, in SolarIn) (SolarOut, error) {
	if len(in.Lines) > 50 || in.MonthlyKWh < 0 || in.MonthlyKWh > 1e6 || in.DailyKWh < 0 || in.KW < 0 || in.Panels < 0 || in.BatteryAh < 0 ||
		in.PanelPrice < 0 || in.InverterPrice < 0 || in.BatteryPrice < 0 || in.BoardPrice < 0 || in.Warranty < 0 {
		return SolarOut{}, uerr{Msg: "الأرقام لازم موجبة، والسطور لحد 50"}
	}
	for _, p := range []*int64{in.Iron, in.Program, in.Install} {
		if p != nil && *p < 0 {
			return SolarOut{}, uerr{Msg: "الأسعار لازم موجبة"}
		}
	}
	def, err := s.SolarDefaults(ctx)
	if err != nil {
		return SolarOut{}, err
	}
	out, err := SolarCalc(in, def)
	if err != nil {
		return out, uerr{Msg: err.Error()}
	}
	return out, nil
}

func (s *Service) SetSolarDefaults(ctx context.Context, by core.Actor, p SolarParams) error {
	if p.SunHours <= 0 || p.SunHours > 12 || p.PanelW <= 0 || p.PanelW > 1500 || p.BatteryV <= 0 || p.BatteryV > 1000 || p.DoD <= 0 || p.DoD > 1 || p.DaysInMonth < 28 || p.DaysInMonth > 31 ||
		p.IronPerKW < 0 || p.ProgramPerKW < 0 || p.InstallPerKW < 0 || p.IronPerAmp < 0 || p.ProgramPerAmp < 0 || p.InstallPerAmp < 0 {
		return uerr{Msg: "الأرقام مو منطقية: ساعات الشمس 0–12، اللوح لحد 1500 W، عمق التفريغ 0–1، أيام الشهر 28–31، والأسعار موجبة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		b, _ := json.Marshal(p)
		if _, err := tx.ExecContext(ctx, `UPDATE elec_settings SET solar = $1, updated_by = $2, updated_at = $3`, b, by.ID, s.now()); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSettings, "elec_settings", "solar", map[string]any{"solar": p}, "")
	})
}
