package service

import (
	"math"
	"time"

	"staffmange-api/internal/timeutil"
)

// ═══ قواعد البيانات القليلة (ك 12-01) — مجهّزة ومطفّية ═══
// أول الشهر بند أو اثنين يحددون أغلب الرقم: «ماكو مشاكل ويا الزملاء» وحدها تطلّع ١٠٠٪،
// ويوم واحد بلا حجز يطلّع ٤٠٪. القواعد:
//  1. ما يطلع نهائي إلا ببندين على الأقل من شغل الدور (الحضور والمهام والزملاء عامة، ما تنعد).
//  2. بعد التوزيع، البند الواحد ما يعبر ٤٠٪ من النهائي. إذا البنود ما تكفي، ما يطلع نهائي.
//  3. الفلوس واستغلال الدوام ما يدخلون بأول ٧ أيام من الشهر.
// الي غيابه طويل (تحت AbsenceThreshold) يبقى ينحسب حتى ببنود قليلة — الغياب ما يخفي الرقم.
//
// ⚠️ ScoreEvidenceStart صفر = مطفّية. ما تنحط إلا بعد موافقة المدير ودازاي على المقارنة،
// وتكون أول يوم بشهر جاي حتى الأشهر القديمة تبقى على حسبتها.

var ScoreEvidenceStart time.Time

const (
	evidenceMinParts  = 2
	evidenceMaxWeight = 40.0
	evidenceGraceDays = 7
)

// scoreRules الي ينطبق على فترة وحدة. الصفر = الحسبة الحالية.
type scoreRules struct {
	on    bool
	grace bool
}

func scoreRulesFor(start, from, now time.Time) scoreRules {
	if start.IsZero() || from.Before(start) {
		return scoreRules{}
	}
	r := scoreRules{on: true}
	// بداية الشهر نفسه، مو بداية الدور الجديد إذا تغيّر بنص الشهر
	if pf, _, ok := timeutil.PeriodStart(timeutil.PeriodOf(from)); ok {
		r.grace = now.Before(pf.AddDate(0, 0, evidenceGraceDays))
	}
	return r
}

var commonScoreParts = map[string]bool{"ATTENDANCE": true, "TASK_DUE": true, "PEERS": true}

func workPartCount(pct map[string]float64) int {
	n := 0
	for k := range pct {
		if !commonScoreParts[k] {
			n++
		}
	}
	return n
}

// cappedWeights يوزع share على الأوزان بنسبتها بلا ما يعبر أي بند limit.
// false = البنود ما تكفي (عددها × limit أقل من share).
func cappedWeights(weights []float64, share, limit float64) ([]float64, bool) {
	out := make([]float64, len(weights))
	capped := make([]bool, len(weights))
	if share > float64(len(weights))*limit+1e-9 {
		return nil, false
	}
	for {
		left, total := share, 0.0
		for i, w := range weights {
			if capped[i] {
				left -= limit
			} else {
				total += w
			}
		}
		if total <= 0 {
			return out, math.Abs(left) < 1e-6
		}
		again := false
		for i, w := range weights {
			if capped[i] {
				continue
			}
			out[i] = w / total * left
			if out[i] > limit+1e-9 {
				out[i], capped[i], again = limit, true, true
			}
		}
		if !again {
			return out, true
		}
	}
}
