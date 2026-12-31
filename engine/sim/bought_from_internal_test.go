package sim

import (
	"testing"
	"time"
)

// bought_from_internal_test.go — LLM-1462: the rules of the purchase record itself, on
// one pack. bought_from_test.go drives every real way goods enter and leave.

func TestBoughtFrom_RulesOfTheRecord(t *testing.T) {
	const salt ItemKind = "salt"
	tue := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	fri := tue.AddDate(0, 0, 3)
	type step func(a *Actor)
	buy := func(seller string, qty int, at time.Time) step {
		return func(a *Actor) { a.Goods.PutBought(Lot{Kind: salt, Qty: qty}, seller, at) }
	}
	given := func(a *Actor) { a.Goods.Add(salt, 1) }
	lose := func(qty int) step { return func(a *Actor) { a.Goods.Take(salt, qty) } }
	ward := func(at time.Time) *Purchase { return &Purchase{Seller: "Prudence Ward", At: at} }

	for name, c := range map[string]struct {
		steps []step
		want  *Purchase
	}{
		"bought once":                                              {[]step{buy("Prudence Ward", 1, fri)}, ward(fri)},
		"bought twice of one seller":                               {[]step{buy("Prudence Ward", 1, tue), buy("Prudence Ward", 1, fri)}, ward(time.Time{})},
		"bought twice of one, then one is gone":                    {[]step{buy("Prudence Ward", 1, tue), buy("Prudence Ward", 1, fri), lose(1)}, ward(time.Time{})},
		"bought twice of one, all gone, once more":                 {[]step{buy("Prudence Ward", 1, tue), buy("Prudence Ward", 1, fri), lose(2), buy("Prudence Ward", 1, fri)}, ward(fri)},
		"two portions of one sale":                                 {[]step{buy("Prudence Ward", 1, fri), buy("Prudence Ward", 1, fri)}, ward(fri)},
		"an older order handed over late":                          {[]step{buy("Prudence Ward", 1, fri), buy("Prudence Ward", 1, tue)}, ward(time.Time{})},
		"two sellers":                                              {[]step{buy("Josiah Thorne", 1, tue), buy("Prudence Ward", 1, fri)}, nil},
		"two sellers, and the goods of the first are gone":         {[]step{buy("Josiah Thorne", 1, tue), buy("Prudence Ward", 1, fri), lose(1)}, ward(fri)},
		"two sellers, and some of the first are left":              {[]step{buy("Josiah Thorne", 2, tue), buy("Prudence Ward", 1, fri), lose(1)}, nil},
		"given one, then bought, and the gift is gone":             {[]step{given, buy("Prudence Ward", 2, fri), lose(1)}, ward(fri)},
		"bought, then given one more, and the bought one is gone":  {[]step{buy("Prudence Ward", 1, fri), given, lose(1)}, nil},
		"two of his days with another seller between, who is gone": {[]step{buy("Josiah Thorne", 1, tue), buy("Prudence Ward", 1, tue), buy("Prudence Ward", 1, fri), lose(1)}, ward(time.Time{})},
		"two sellers, all gone, bought again":                      {[]step{buy("Josiah Thorne", 1, tue), buy("Prudence Ward", 1, fri), lose(2), buy("Prudence Ward", 1, fri)}, ward(fri)},
		"bought some, sold or ate some":                            {[]step{buy("Prudence Ward", 3, fri), lose(2)}, ward(fri)},
		"bought, all gone":                                         {[]step{buy("Prudence Ward", 2, fri), lose(2)}, nil},
		"bought, all gone, then given one":                         {[]step{buy("Prudence Ward", 1, fri), lose(1), given}, nil},
		"bought, then given one more":                              {[]step{buy("Prudence Ward", 1, fri), given}, nil},
		"given one, then bought":                                   {[]step{given, buy("Prudence Ward", 1, fri)}, nil},
		"a seller with no name":                                    {[]step{buy("", 1, fri)}, nil},
		"no time":                                                  {[]step{buy("Prudence Ward", 1, time.Time{})}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			a := &Actor{}
			for _, s := range c.steps {
				s(a)
			}
			got, ok := a.Goods.BoughtOf(salt)
			if ok != (c.want != nil) || ok && got != *c.want {
				t.Errorf("BoughtFrom = %v, want %v", got, c.want)
			}
		})
	}
}

// Two sellers of one name are one seller: the villager is told the name, and that is
// who sold him the good.
func TestBoughtFrom_TwoSellersOfOneName(t *testing.T) {
	at := time.Unix(1, 0)
	buyer := &Actor{}
	for _, id := range []ActorID{"vstr-1", "vstr-2"} {
		seller := &Actor{ID: id, DisplayName: "Asa Larkin the salt-peddler", Goods: GoodsOf(map[ItemKind]int{"salt": 1})}
		if err := transferUnits(seller, buyer, "salt", 1, (*Goods).Take, at); err != nil {
			t.Fatal(err)
		}
	}
	if want := (Purchase{Seller: "Asa Larkin the salt-peddler", At: at}); buyer.Goods.Row("salt").Bought != want {
		t.Errorf("BoughtFrom = %v, want %v", buyer.Goods.Rows(), want)
	}
}

// A snapshot and a checkpoint copy keep their own record.
func TestBoughtFrom_CopiesDoNotShare(t *testing.T) {
	a := &Actor{}
	a.Goods.PutBought(Lot{Kind: "salt", Qty: 1}, "Prudence Ward", time.Unix(1, 0))
	cp := CloneActor(a)
	a.Goods.Take("salt", 1)
	if _, known := cp.Goods.BoughtOf("salt"); !known {
		t.Errorf("the copy lost its record with the live pack: %v", cp.Goods.Rows())
	}
}
