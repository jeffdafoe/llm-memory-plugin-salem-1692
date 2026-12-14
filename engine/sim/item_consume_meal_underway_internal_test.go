package sim

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// LLM-1315: a meal bought to eat on the spot never enters the pack, and the weak
// model called consume on it every turn of the meal ("you don't have any bowl of
// stew to consume"), retrying round after round in the same tick. A consume of
// the item the actor is eating right now, where it sits, is a TerminalNoOpError
// that says the meal goes on by itself. Every other no-stock consume keeps the
// plain retryable ErrInsufficientInventory.
func TestConsume_MealUnderwayIsTerminalNoOp(t *testing.T) {
	ticks := func(n int) *int { return &n }
	newWorld := func(credit *DwellCredit, inside StructureID) *World {
		actor := &Actor{ID: "elizabeth", InsideStructureID: inside, Inventory: map[ItemKind]int{}}
		if credit != nil {
			actor.DwellCredits = map[DwellCreditKey]*DwellCredit{
				{ObjectID: credit.ObjectID, Attribute: credit.Attribute, Source: credit.Source}: credit,
			}
		}
		return &World{
			ItemKinds: map[ItemKind]*ItemKindDef{
				"stew": {
					Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew",
					Category: ItemCategoryFood, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 2}},
				},
				"porridge": {
					Name: "porridge", DisplayLabel: "Porridge", DisplayLabelSingular: "bowl of porridge",
					Category: ItemCategoryFood, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 2}},
				},
				"ale": {
					Name: "ale", DisplayLabel: "Ale", DisplayLabelSingular: "tankard of ale",
					Category: ItemCategoryDrink, Satisfies: []ItemSatisfaction{{Attribute: "thirst", Immediate: 2}},
				},
			},
			Actors: map[ActorID]*Actor{"elizabeth": actor},
		}
	}
	stewAtTavern := func(remaining int) *DwellCredit {
		return &DwellCredit{ObjectID: "tavern", Kind: "stew", Attribute: "hunger", Source: DwellSourceItem, RemainingTicks: ticks(remaining), DwellPeriodMinutes: 2}
	}
	at := time.Now().UTC()

	t.Run("eating stew at the tavern: consume stew ends the turn", func(t *testing.T) {
		w := newWorld(stewAtTavern(8), "tavern")
		_, err := Consume("elizabeth", "stew", 1, at).Fn(w)
		var noop TerminalNoOpError
		if !errors.As(err, &noop) {
			t.Fatalf("want TerminalNoOpError, got %T %v", err, err)
		}
		if errors.Is(err, ErrInsufficientInventory) {
			t.Errorf("a meal underway must not read as an inventory shortfall: %v", err)
		}
		want := "You are already eating that bowl of stew, and none of it is in your pack. Your meal goes on as you sit — there is nothing more to do for it."
		if err.Error() != want {
			t.Errorf("message\n got:  %q\n want: %q", err.Error(), want)
		}
	})

	t.Run("drinking ale: drink wording", func(t *testing.T) {
		credit := &DwellCredit{ObjectID: "tavern", Kind: "ale", Attribute: "thirst", Source: DwellSourceItem, RemainingTicks: ticks(3), DwellPeriodMinutes: 2}
		w := newWorld(credit, "tavern")
		_, err := Consume("elizabeth", "ale", 1, at).Fn(w)
		var noop TerminalNoOpError
		if !errors.As(err, &noop) {
			t.Fatalf("want TerminalNoOpError, got %T %v", err, err)
		}
		if !strings.HasPrefix(err.Error(), "You are already drinking that tankard of ale") || !strings.Contains(err.Error(), "Your drink goes on as you sit") {
			t.Errorf("message = %q, want the drink wording", err.Error())
		}
	})

	// Each case below is NOT a meal underway for the named item, so the plain
	// retryable "you don't have any" error stands.
	plain := []struct {
		name   string
		credit *DwellCredit
		inside StructureID
		item   string
	}{
		{name: "a different food than the one being eaten", credit: stewAtTavern(8), inside: "tavern", item: "porridge"},
		{name: "walked away from the meal (credit not yet swept)", credit: stewAtTavern(8), inside: "", item: "stew"},
		{name: "meal already finished (no ticks left)", credit: stewAtTavern(0), inside: "tavern", item: "stew"},
		{name: "no meal at all", credit: nil, inside: "tavern", item: "stew"},
	}
	for _, tc := range plain {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(tc.credit, tc.inside)
			_, err := Consume("elizabeth", tc.item, 1, at).Fn(w)
			var noop TerminalNoOpError
			if errors.As(err, &noop) {
				t.Fatalf("want a plain shortfall, got TerminalNoOpError %q", err.Error())
			}
			if !errors.Is(err, ErrInsufficientInventory) {
				t.Errorf("want ErrInsufficientInventory, got %v", err)
			}
		})
	}
}
