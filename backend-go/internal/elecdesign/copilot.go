package elecdesign

import (
	"fmt"
	"math"
)

// ═══ المساعد (Co-pilot) — يقترح وما يقرر ═══
// يقرا نتيجة المحرك ويطلّع اقتراحات: كل واحد إله سبب ورقم مقترح (Apply = أرقام يدوية تنكتب لو المصمم قبل).
// ماكو اقتراح ينطبق لحاله: القبول بإيد موظف (الخدمة تتأكد إنه إنسان)، والاعتماد النهائي للمراجع.
// هاي الطبقة قواعد هندسية ثابتة (تشتغل دائماً ومجاناً وما تطلّع شي برّا السيرفر).
// الرأي المكتوب من نموذج الذكاء (لو انفتح المزوّد ببوابة الوكلاء) ينضاف فوگها كملاحظة — نفس الحكم: اقتراح بس.

type Suggestion struct {
	Section string             `json:"section"`
	Code    string             `json:"code"`
	Level   string             `json:"level"` // info · warn · danger
	Text    string             `json:"text"`
	Why     string             `json:"why"`
	Apply   map[string]float64 `json:"apply,omitempty"`
}

func get(r Result, key string) (Val, bool) {
	for _, s := range r.Sections {
		for _, v := range s.Vals {
			if v.Key == key {
				return v, true
			}
		}
	}
	return Val{}, false
}

func fv(r Result, key string) float64 {
	v, _ := get(r, key)
	return v.Final
}

// Suggest الاقتراحات للتصميم الحالي. كل اقتراح مجرّب: نطبّقه على نسخة ونتأكد إنه يحسّن قبل ما نعرضه.
func Suggest(in Inputs, ov Overrides, r Result) []Suggestion {
	out := []Suggestion{}
	add := func(s Suggestion) { out = append(out, s) }
	clone := func(extra map[string]float64) Overrides {
		o := Overrides{}
		for k, v := range ov {
			o[k] = v
		}
		for k, v := range extra {
			o[k] = v
		}
		return o
	}
	worse := func(extra map[string]float64, sec string) bool { // الاقتراح يزيد الخطر؟ ما نعرضه
		after := Compute(in, clone(extra))
		return dangers(after, sec) > dangers(r, sec)
	}
	f := fill(in)

	// ── الألواح: جهد السلسلة ──
	series, vocCold, vmpHot := fv(r, "pv.series"), fv(r, "pv.vocCold"), fv(r, "pv.vmpHot")
	maxS, minS := fv(r, "pv.maxSeries"), fv(r, "pv.minSeries")
	if series > maxS && maxS > 0 {
		st := math.Ceil(fv(r, "pv.panels") / maxS)
		ap := map[string]float64{"pv.series": maxS, "pv.strings": st}
		if !worse(ap, "pv") {
			add(Suggestion{"pv", "series_over", "danger", fmt.Sprintf("اجعل كل سلسلة %.0f ألواح و%.0f سلاسل", maxS, st),
				fmt.Sprintf("%.0f × %.1f V = %.0f V في أبرد صباح، فوق حد الإنفرتر", series, vocCold, series*vocCold), ap})
		}
	}
	if series < minS && minS <= maxS {
		st := math.Ceil(fv(r, "pv.panels") / minS)
		add(Suggestion{"pv", "series_under", "warn", fmt.Sprintf("اجعل كل سلسلة %.0f ألواح (%.0f سلاسل)", minS, st),
			fmt.Sprintf("بالحر جهد السلسلة %.0f V أقل من بداية الـMPPT", series*vmpHot), map[string]float64{"pv.series": minS, "pv.strings": st}})
	}
	// ── الإنفرتر: قدرة وعدد ──
	units, unitKW := fv(r, "inverters.units"), fv(r, "inverters.unitKW")
	need := fv(r, "inverters.requiredKW")
	if units >= 3 && f.Loads.Phases == 1 {
		if big, ok := next(stdInvKW, need/2); ok && big > unitKW {
			add(Suggestion{"inverters", "fewer_units", "info", fmt.Sprintf("بديل: جهازين %.1f kW بدل %.0f × %.1f kW", big, units, unitKW),
				"أجهزة أقل = ربط توازي أبسط ونقاط عطل أقل وكلفة تركيب أقل", map[string]float64{"inverters.unitKW": big, "inverters.units": 2}})
		}
	}
	if dangers(r, "inverters") > 0 {
		if u := math.Ceil(fv(r, "loads.surgeW") / (unitKW * 1000 * f.Inverters.SurgeFactor)); u > units {
			add(Suggestion{"inverters", "surge", "danger", fmt.Sprintf("زيد الإنفرترات لـ%.0f", u), "ذروة الإقلاع أكبر من ذروة الأجهزة", map[string]float64{"inverters.units": u}})
		}
	}
	if ratio := fv(r, "pv.dcAcRatio"); ratio > 1.35 && units > 0 {
		add(Suggestion{"pv", "dcac", "warn", fmt.Sprintf("قلّل الألواح أو كبّر الإنفرتر — النسبة %.0f%%", ratio*100), "فوق 130% يقص الإنفرتر الإنتاج وقت الظهر", nil})
	} else if ratio > 0 && ratio < 0.8 {
		add(Suggestion{"pv", "dcac_low", "info", fmt.Sprintf("الإنفرتر يتحمّل ألواح أكثر (النسبة %.0f%%)", ratio*100), "يمكنك زيادة الألواح مستقبلاً بلا تبديل الإنفرتر", nil})
	}
	// ── الكابلات ──
	for _, s := range r.Sections {
		if s.Key != "cables" {
			continue
		}
		for _, v := range s.Vals {
			key := v.Key
			var idx int
			if _, err := fmt.Sscanf(key, "cables.area%d", &idx); err != nil {
				continue
			}
			runs := cableRuns(f, r)
			if idx >= len(runs) {
				continue
			}
			run := runs[idx]
			best, d, _, _, _ := CableSize(run)
			if v.Final < best {
				add(Suggestion{"cables", fmt.Sprintf("area%d", idx), "danger", fmt.Sprintf("%s: كبّر المقطع لـ%.1f mm²", run.Name, best),
					fmt.Sprintf("بالمقطع %.1f mm² هبوط الجهد %.2f%% (المسموح %.1f%%) أو التحمّل ما يكفي — بـ%.1f mm² يصير %.2f%%", v.Final, DropPct(run, v.Final), run.MaxDrop, best, d), map[string]float64{key: best}})
			}
		}
	}
	// ── البطاريات ──
	if par := fv(r, "battery.parallel"); par >= 4 && f.Battery.UnitAh < 280 {
		bigger := 280.0
		p2 := math.Ceil(fv(r, "battery.requiredAh") / bigger)
		add(Suggestion{"battery", "bigger_cells", "info", fmt.Sprintf("بديل: بطاريات %.0f Ah (%.0f سلاسل بدل %.0f)", bigger, p2, par),
			"سلاسل أقل بالتوازي = توزيع تيار أعدل وتوصيلات أقل", nil})
	}
	if per, max := fv(r, "battery.perString"), f.Battery.UnitMaxA; per > max && max > 0 {
		p := math.Ceil(fv(r, "battery.maxCurrent") / max)
		add(Suggestion{"battery", "current", "danger", fmt.Sprintf("زيد السلاسل لـ%.0f", p), fmt.Sprintf("تيار كل سلسلة %.0f A فوق حد التفريغ %.0f A", per, max), map[string]float64{"battery.parallel": p}})
	}
	// ── التأريض ──
	if res, tgt := fv(r, "earthing.resistance"), f.Earthing.TargetOhm; res > tgt {
		rods := fv(r, "earthing.rods")
		add(Suggestion{"earthing", "rods", "danger", fmt.Sprintf("زيد القضبان لـ%.0f أو استعمل قضبان أطول (3 m)", rods+2), fmt.Sprintf("المقاومة %.1f Ω فوق الهدف %.1f Ω", res, tgt), map[string]float64{"earthing.rods": rods + 2}})
	}
	// ── الأحمال: نوع المنظومة ──
	if f.Loads.SystemType == "on_grid" && fv(r, "loads.nightWh") > 0 {
		add(Suggestion{"loads", "hybrid", "warn", "فكّر بهايبرد", "يوجد استهلاك ليلي والوطنية تنقطع — منظومة الربط بالشبكة تتوقف مع انقطاعها", nil})
	}
	return out
}

func dangers(r Result, sec string) int {
	n := 0
	for _, s := range r.Sections {
		if s.Key != sec {
			continue
		}
		for _, c := range s.Checks {
			if c.Level == "danger" {
				n++
			}
		}
	}
	return n
}

// cableRuns الكابلات اللي انحسبت (اليدوية أو المولّدة) — بنفس ترتيب «areaN».
func cableRuns(in Inputs, r Result) []CableRun {
	for _, s := range r.Sections {
		if s.Key != "cables" {
			continue
		}
		if ex, ok := s.Extra.(map[string]any); ok {
			if rows, ok := ex["runs"].([]cableRow); ok {
				out := make([]CableRun, len(rows))
				for i, x := range rows {
					out[i] = x.CableRun
				}
				return out
			}
		}
	}
	return in.Cables.Runs
}
