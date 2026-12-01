package service

import (
	"testing"
	"time"
)

func TestCappedWeights(t *testing.T) {
	w, ok := cappedWeights([]float64{5, 30, 5}, 80, 40)
	if !ok || !near(w[1], 40) || !near(w[0], 20) || !near(w[2], 20) {
		t.Fatalf("%v %v", w, ok)
	}
	if w, ok = cappedWeights([]float64{30, 20, 10}, 80, 50); !ok || !near(w[0], 40) || !near(w[2], 13.3333) {
		t.Fatalf("بلا سقف لازم تبقى نفس النسب: %v", w)
	}
	if _, ok = cappedWeights([]float64{30}, 80, 40); ok {
		t.Fatal("بند واحد ما يكفي")
	}
}

func TestScoreRulesFor(t *testing.T) {
	jan := time.Date(2027, 1, 1, 0, 0, 0, 0, debriefLoc)
	dec := jan.AddDate(0, -1, 0)
	if !ScoreEvidenceStart.IsZero() {
		t.Fatal("القواعد لازم تبقى مطفّية لحد الموافقة")
	}
	if scoreRulesFor(time.Time{}, jan, jan).on || scoreRulesFor(jan, dec, jan).on {
		t.Fatal("المطفّية أو الشهر القديم ما تتغيّر حسبته")
	}
	if r := scoreRulesFor(jan, jan, jan.AddDate(0, 0, 3)); !r.on || !r.grace {
		t.Fatalf("أول ٧ أيام: %+v", r)
	}
	if r := scoreRulesFor(jan, jan.AddDate(0, 0, 14), jan.AddDate(0, 0, 16)); !r.on || r.grace {
		t.Fatalf("تغيير دور بنص الشهر ما يفتح مهلة جديدة: %+v", r)
	}
}

func TestEvidenceRulesOnScore(t *testing.T) {
	run := func(r scoreRules, money map[string]MoneyFact, rel ...ReliabilityPart) StaffScore {
		rows := []StaffScore{{ID: "x", Group: GroupTechs, RelParts: rel}}
		applyRoleScoresR(rows, nil, nil, money, nil, r)
		return rows[0]
	}
	peers := ReliabilityPart{Key: "PEERS", Pct: 100}
	inv := ReliabilityPart{Key: "INVENTORY", Pct: 100}
	on := scoreRules{on: true}
	money := map[string]MoneyFact{"x": {Pct: 0}}

	if s := run(scoreRules{}, nil, peers); s.Final == nil || !near(*s.Final, 100) || s.LowEvidence {
		t.Fatal("المطفّية لازم تبقى مثل قبل")
	}
	if s := run(on, nil, peers); s.Final != nil || !s.LowEvidence || len(s.TechParts) == 0 {
		t.Fatal("الزملاء وحدهم ما يطلّعون نهائي، والبنود تبقى ظاهرة")
	}
	if s := run(on, money, peers, inv); s.Final == nil {
		t.Fatal("بندين شغل يكفون")
	} else {
		sum := 0.0
		for _, p := range s.TechParts {
			if sum += p.Weight; p.Weight > evidenceMaxWeight+1e-6 {
				t.Fatalf("بند عبر السقف: %+v", p)
			}
		}
		if !near(sum, 100) {
			t.Fatalf("مجموع الأوزان %.2f", sum)
		}
	}
	if s := run(scoreRules{on: true, grace: true}, money, peers, inv); s.Final != nil || !s.LowEvidence {
		t.Fatal("بأول الشهر الفلوس ما تنعد، فيبقى بند شغل واحد")
	}
	if s := run(on, nil, peers, ReliabilityPart{Key: "ATTENDANCE", Pct: 0}); s.Final == nil || *s.Final > 10 || s.LowEvidence {
		t.Fatalf("الغياب الطويل ما يخفي الرقم: %+v", s.Final)
	}
}

func TestScoreMemo(t *testing.T) {
	m, n := &scoreMemo[int]{}, 0
	calc := func() (int, bool, error) { n++; return n, true, nil }
	a, _ := m.get("k", calc)
	b, _ := m.get("k", calc)
	InvalidateBoard()
	c, _ := m.get("k", calc)
	if a != 1 || b != 1 || c != 2 {
		t.Fatalf("%d %d %d", a, b, c)
	}
	// انمسح بنص الحساب: النتيجة القديمة ما تنحفظ للطلب الجاي
	d, _ := m.get("z", func() (int, bool, error) { InvalidateBoard(); return 7, true, nil })
	if e, _ := m.get("z", calc); d != 7 || e == 7 {
		t.Fatalf("%d %d", d, e)
	}
}
