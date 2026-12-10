package pm

import "testing"

// متر مكعب خرسانة: إسمنت 7 كيس بهدر 5%، رمل وحصى، عمالة، خباطة، وتحليل ما يتأثر بالترتيب.
func TestRateConcrete(t *testing.T) {
	c := Rate([]RateLine{
		{Kind: "material", QtyPerUnit: 7, Rate: 9_000, WastePct: 5}, // 66,150
		{Kind: "material", QtyPerUnit: 1.3, Rate: 25_000},           // 32,500
		{Kind: "labor", QtyPerUnit: 1, Rate: 30_000},
		{Kind: "equipment", QtyPerUnit: 0.25, Rate: 40_000},
	}, 10, 15)
	if c.ByKind["material"] != 98_650 || c.ByKind["labor"] != 30_000 || c.ByKind["equipment"] != 10_000 {
		t.Fatalf("حسب النوع %+v", c.ByKind)
	}
	if c.Direct != 138_650 || c.Cost != 152_515 || c.Price != 175_392 {
		t.Fatalf("المباشر %v الكلفة %v السعر %v", c.Direct, c.Cost, c.Price)
	}
}

func TestRateEmpty(t *testing.T) {
	if c := Rate(nil, 10, 20); c.Direct != 0 || c.Cost != 0 || c.Price != 0 {
		t.Fatalf("فاضي %+v", c)
	}
}
