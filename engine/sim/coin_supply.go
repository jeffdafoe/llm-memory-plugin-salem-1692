package sim

import "math"

// CoinSupply is the on-map money-supply gauge: total coin held across every
// non-decorative actor, split by whether the holder is a transient visitor or
// a resident. It exists so an operator can watch external trade change the
// money supply — a wholesale factor (LLM-410) arrives carrying coin (Visitor
// rises), spends it into the village (Resident rises as Visitor falls), and
// departs with his unspent remainder (Visitor falls, that coin off-map). Before
// this we had no view of the money supply at all, and the import/export tier is
// about to start changing it.
//
// Decorative sprite-only actors are excluded: they are scenery, never economic
// participants — the same exclusion the cold sweep makes (coldEligible). Kind is
// derived at load from the login/agent columns (ClassifyActorKind) and copied
// onto the snapshot, so `Kind == KindDecorative` is exactly coldEligible's
// "no agent and no login" test without duplicating the classification. The count
// is over the published snapshot, so the /state read stays lock-free.
type CoinSupply struct {
	// Total is coin held across every non-decorative actor (Resident + Visitor).
	Total int `json:"total"`
	// Resident is coin held by non-visitor actors — the village's own NPCs and
	// any PC. This is the coin that stays put when travellers leave.
	Resident int `json:"resident"`
	// Visitor is coin carried by people from elsewhere (FromElsewhere): invented
	// travelers and guests from another village. It entered with them and leaves the map when they depart, so a spike here is
	// external coin passing through, not durable village money.
	Visitor int `json:"visitor"`
	// Holders is the number of non-decorative actors counted — the economic-
	// participant headcount, distinct from counts.actors (which includes
	// decoratives).
	Holders int `json:"holders"`
	// Chest is the town chest (WorldEnvironment.TownChest): coin the estate rate
	// has taken out of resident purses and not yet paid back out as wages or
	// bounties. Not part of Total, which counts purses only. Resident + Chest
	// changes only by visitor trade, grants, and wages to visitors.
	Chest int `json:"chest"`
	// Band is the coin band the visitor valve and the carter judge Resident
	// against, worked out for today's head count (LLM-1595).
	Band CoinBand `json:"band"`
}

// CoinBand is the coin band in whole coins: the per-villager settings times the
// number of resident villagers (LLM-1595). The band was two fixed numbers before,
// and grew tighter per head each time a villager was added.
type CoinBand struct {
	// Villagers is the head count the limits were worked out from.
	Villagers int `json:"villagers"`
	// Low is the resident coin at or under which the valve sends a buyer. 0 means
	// no low limit.
	Low int `json:"low"`
	// High is the resident coin at or over which the valve sends a seller, and at
	// which the carter stops pure export. 0 means the band is not configured.
	High int `json:"high"`
}

// newCoinBand is the one place the per-villager settings become limits; the world
// and the snapshot readings below both go through it. A setting of 0 gives a limit
// of 0, so "not configured" passes through unchanged. A village with no villagers
// reads as not configured too: there is no purse to judge.
func newCoinBand(lowPerVillager, highPerVillager, villagers int) CoinBand {
	return CoinBand{
		Villagers: villagers,
		Low:       coinBandLimit(lowPerVillager, villagers),
		High:      coinBandLimit(highPerVillager, villagers),
	}
}

// coinBandLimit multiplies one setting by the head count, stopping at the largest
// int. A Go int wraps around silently, so an absurd setting would otherwise come
// out negative and read as "not configured".
func coinBandLimit(perVillager, villagers int) int {
	if perVillager <= 0 || villagers <= 0 {
		return 0
	}
	if perVillager > math.MaxInt/villagers {
		return math.MaxInt
	}
	return perVillager * villagers
}

// countsForCoinBand reports whether an actor is a head in the coin band: a
// resident villager. A visitor takes his coin away again and a decorative actor
// has no trade. A player is left out so that a new account does not lift the
// limits, although a player's coin is part of the resident sum.
func countsForCoinBand(kind ActorKind, fromElsewhere bool) bool {
	return !fromElsewhere && (kind == KindNPCStateful || kind == KindNPCShared)
}

// effectiveCoinBand is the coin band of the live World, for the spawn valve
// (rollVisitorSpawn) and the carter (carterBandOpen). Called only from inside a
// Command.Fn, like residentCoinOnMap.
func effectiveCoinBand(w *World) CoinBand {
	villagers := 0
	for _, a := range w.Actors {
		if a != nil && countsForCoinBand(a.Kind, a.FromElsewhere()) {
			villagers++
		}
	}
	return newCoinBand(w.Settings.VisitorCoinBandLowPerVillager, w.Settings.VisitorCoinBandHighPerVillager, villagers)
}

// ComputeCoinSupply sums the on-map coin supply off a published snapshot,
// excluding decorative actors. Nil-safe (nil snapshot → zero value), following
// the ConfigWarnings pattern so the /state read stays a lock-free snapshot map.
func ComputeCoinSupply(s *Snapshot) CoinSupply {
	var cs CoinSupply
	if s == nil {
		return cs
	}
	cs.Chest = s.Environment.TownChest
	villagers := 0
	for _, a := range s.Actors {
		if a == nil || a.Kind == KindDecorative {
			continue
		}
		if countsForCoinBand(a.Kind, a.FromElsewhere()) {
			villagers++
		}
		cs.Total += a.Coins
		cs.Holders++
		if a.FromElsewhere() {
			cs.Visitor += a.Coins
		} else {
			cs.Resident += a.Coins
		}
	}
	cs.Band = newCoinBand(s.VisitorCoinBandLowPerVillager, s.VisitorCoinBandHighPerVillager, villagers)
	return cs
}

// residentCoinOnMap sums the coin held by resident actors (non-visitor,
// non-decorative) straight off the live World (LLM-455) — the same Resident total
// ComputeCoinSupply derives from a Snapshot, but read on the world goroutine where
// the visitor spawn valve runs, so it needs no published snapshot. The coin-valve
// (rollVisitorSpawn) reads it to bias a merchant visitor buy vs sell against the
// coin band (effectiveCoinBand). Called only from inside a Command.Fn.
func residentCoinOnMap(w *World) int {
	total := 0
	for _, a := range w.Actors {
		if a == nil || a.Kind == KindDecorative || a.FromElsewhere() {
			continue
		}
		total += a.Coins
	}
	return total
}
