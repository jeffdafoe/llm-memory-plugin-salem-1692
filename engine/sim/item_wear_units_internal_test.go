package sim

import (
	"slices"
	"testing"
)

// item_wear_units_internal_test.go — LLM-1192. Two units of one kind wear separately.

func TestWearUnits_FreshOneFirstThenTheWornSpare(t *testing.T) {
	coat := &Actor{Inventory: map[ItemKind]int{"coat": 2}, WornSpares: map[ItemKind][]int{"coat": {7}}}
	applyGarmentWear(coat, "coat", 100, 60)
	if coat.GarmentWear["coat"] != 40 || !slices.Equal(coat.WornSpares["coat"], []int{7}) {
		t.Fatalf("in use %d, spares %v; want the fresh coat at 40 and the spare still at 7", coat.GarmentWear["coat"], coat.WornSpares["coat"])
	}
	applyGarmentWear(coat, "coat", 100, 42)
	if coat.Inventory["coat"] != 1 || coat.GarmentWear["coat"] != 5 || len(coat.WornSpares["coat"]) != 0 {
		t.Fatalf("held %d, in use %d, spares %v; want the old spare taken up with 5 left", coat.Inventory["coat"], coat.GarmentWear["coat"], coat.WornSpares["coat"])
	}
	if applyGarmentWear(coat, "coat", 100, 5); coat.Inventory["coat"] != 0 {
		t.Errorf("held %d coats, want none left", coat.Inventory["coat"])
	}

	pan := &Actor{Inventory: map[ItemKind]int{"skillet": 1}, WornSpares: map[ItemKind][]int{"skillet": {2}}}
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
		got := ResolveWarmGarmentTier(kinds, map[ItemKind]int{"coat": c.qty}, map[ItemKind]int{"coat": c.inUse}, map[ItemKind][]int{"coat": c.spares}, frac)
		if got != c.want {
			t.Errorf("%s: tier = %d, want %d", c.name, got, c.want)
		}
	}

	if got := ToolRunwayUses(3, 5, []int{2}, 20); got != 27 {
		t.Errorf("ToolRunwayUses = %d, want 27 (5 in use, 2 on the spare, 20 on the fresh one)", got)
	}

	work := map[ItemKind]*ItemKindDef{"linens": {Name: "linens", WearMinutes: 600}}
	if got := clothesWear(work, map[ItemKind]int{"linens": 1}, nil, map[ItemKind][]int{"linens": {60}}, frac, true); got != ClothesThreadbare {
		t.Errorf("clothes = %v, want threadbare in linens received worn thin", got)
	}

	a := &Actor{Inventory: map[ItemKind]int{"coat": 2}, WornSpares: map[ItemKind][]int{"coat": {60}}}
	if mended := MendGarments(kinds, a); len(mended) != 1 || len(a.WornSpares["coat"]) != 0 {
		t.Errorf("mended %v, spares %v; want the worn spare mended", mended, a.WornSpares["coat"])
	}
}
