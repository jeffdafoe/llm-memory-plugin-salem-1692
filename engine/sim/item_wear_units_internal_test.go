package sim

import (
	"slices"
	"testing"
)

// item_wear_units_internal_test.go — LLM-1192. Two units of one kind wear separately.

func TestWearUnits_FreshOneFirstThenTheWornSpare(t *testing.T) {
	coat := &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 2}).WithSpares(map[ItemKind][]int{"coat": {7}})}
	applyGarmentWear(coat, "coat", 100, 60)
	if coat.Goods.Row("coat").GarmentLeft != 40 || !slices.Equal(coat.Goods.Row("coat").Spares, []int{7}) {
		t.Fatalf("in use %d, spares %v; want the fresh coat at 40 and the spare still at 7", coat.Goods.Row("coat").GarmentLeft, coat.Goods.Row("coat").Spares)
	}
	applyGarmentWear(coat, "coat", 100, 42)
	if coat.Goods.Count("coat") != 1 || coat.Goods.Row("coat").GarmentLeft != 5 || len(coat.Goods.Row("coat").Spares) != 0 {
		t.Fatalf("held %d, in use %d, spares %v; want the old spare taken up with 5 left", coat.Goods.Count("coat"), coat.Goods.Row("coat").GarmentLeft, coat.Goods.Row("coat").Spares)
	}
	if applyGarmentWear(coat, "coat", 100, 5); coat.Goods.Count("coat") != 0 {
		t.Errorf("held %d coats, want none left", coat.Goods.Count("coat"))
	}

	pan := &Actor{Goods: GoodsOf(map[ItemKind]int{"skillet": 1}).WithSpares(map[ItemKind][]int{"skillet": {2}})}
	if res := applyToolWear(pan, "skillet", 20, 1); res.UsesLeft != 1 || res.Spent {
		t.Errorf("a skillet received with 2 uses left: %+v after one use, want 1 left", res)
	}
	if res := applyToolWear(pan, "skillet", 20, 1); !res.Spent || res.OnHand != 0 {
		t.Errorf("%+v after its last use, want it spent", res)
	}
}

func TestWornSpares_CountInEveryReadOfWear(t *testing.T) {
	kinds := garmentTestCatalog()
	const frac = 20 // a coat is threadbare below 120 of 600
	for _, c := range []struct {
		name   string
		qty    int
		inUse  int
		spares []int
		want   WarmGarmentTier
	}{
		{"one received threadbare", 1, 0, []int{60}, WarmGarmentThreadbare},
		{"two threadbare", 2, 60, []int{50}, WarmGarmentThreadbare},
		{"threadbare in use, sound spare", 2, 60, []int{400}, WarmGarmentSound},
		{"fresh in use, threadbare spare", 2, 0, []int{60}, WarmGarmentSound},
	} {
		got := ResolveWarmGarmentTier(kinds, GoodsOf(map[ItemKind]int{"coat": c.qty}).WithGarmentWear(map[ItemKind]int{"coat": c.inUse}).WithSpares(map[ItemKind][]int{"coat": c.spares}), frac)
		if got != c.want {
			t.Errorf("%s: tier = %d, want %d", c.name, got, c.want)
		}
	}

	if got := ToolRunwayUses(GoodsOf(map[ItemKind]int{"skillet": 3}).WithToolWear(map[ItemKind]int{"skillet": 5}).WithSpares(map[ItemKind][]int{"skillet": {2}}), "skillet", 3, 20); got != 27 {
		t.Errorf("ToolRunwayUses = %d, want 27 (5 in use, 2 on the spare, 20 on the fresh one)", got)
	}

	work := map[ItemKind]*ItemKindDef{"linens": {Name: "linens", WearMinutes: 600}}
	if got := clothesWear(work, GoodsOf(map[ItemKind]int{"linens": 1}).WithSpares(map[ItemKind][]int{"linens": {60}}), frac, true); got != ClothesThreadbare {
		t.Errorf("clothes = %v, want threadbare in linens received worn thin", got)
	}

	a := &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 2}).WithSpares(map[ItemKind][]int{"coat": {60}})}
	if mended := MendGarments(kinds, a); len(mended) != 1 || len(a.Goods.Row("coat").Spares) != 0 {
		t.Errorf("mended %v, spares %v; want the worn spare mended", mended, a.Goods.Row("coat").Spares)
	}
}
