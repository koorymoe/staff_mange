package costcalc

import "testing"

func TestRule_CostCalc_FormulaEngine(t *testing.T) {
	ok := []struct {
		expr  string
		cost  float64
		count float64
		want  int64
	}{
		// مثال المالك: ٩ آلاف ← ١٤ ألف، ١٩ ألف ← ٢٤ ألف
		{"IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))", 9000, 1, 14000},
		{"IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))", 19000, 1, 24000},
		{"IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))", 40000, 1, 50000},
		{"=IF(cost<=9000, 14000, 24000)", 5000, 0, 14000},
		{"إذا(كلفة ≤ ٩٠٠٠، ١٤٠٠٠، ٢٤٠٠٠)", 9001, 0, 24000},
		{"cost + 5000", 9000, 0, 14000},
		{"cost × 120%", 10000, 0, 12000},
		{"ROUND(cost*1.3; -3)", 12345, 0, 16000},
		{"CEILING(cost*1.1; 250)", 1000, 0, 1250},
		{"MAX(cost*1.2; 15000)", 1000, 0, 15000},
		{"IF(AND(cost>10000; count>=4); cost*1.1; cost*1.3)", 20000, 4, 22000},
		{"IF(OR(cost<0; NOT(count)); 1; 2) * cost", 100, 0, 100},
		{"2^3*cost", 10, 0, 80},
		{"-(-cost)", 7, 0, 7},
		{"IF(cost=0; 0; 10/cost)", 0, 0, 0}, // الفرع الثاني ما ينحسب
	}
	for _, c := range ok {
		f, err := ParseFormula(c.expr)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		got, err := f.Price(c.cost, c.count)
		if err != nil || got != c.want {
			t.Errorf("%s @%v: got %d err %v, want %d", c.expr, c.cost, got, err, c.want)
		}
	}
	bad := []string{"", "cost +", "IF(cost)", "IF(cost>1, 2, 3, 4)", "SYSTEM(cost)", "price*2", "5000", "cost)", "(cost", "cost 5", "cost $ 2", "os.Exit(1)"}
	for _, e := range bad {
		if _, err := ParseFormula(e); err == nil {
			t.Errorf("TestRule_CostCalc_FormulaRejects %q", e)
		}
	}
	deep := "cost"
	for i := 0; i < 60; i++ {
		deep = "(" + deep + ")"
	}
	if _, err := ParseFormula(deep); err == nil {
		t.Error("TestRule_CostCalc_FormulaDepth")
	}
	f, _ := ParseFormula("10000/(cost-5000)")
	if _, err := f.Price(5000, 0); err == nil {
		t.Error("division by zero not caught")
	}
	f, _ = ParseFormula("cost-20000")
	if _, err := f.Price(1000, 0); err == nil {
		t.Error("negative not caught")
	}
}
