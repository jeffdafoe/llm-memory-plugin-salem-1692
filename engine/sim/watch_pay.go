package sim

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// watch_pay.go — LLM-1623. What a night watch brings and what it costs, when it has ended
// (EndWatchInHut):
//
//   - The town chest pays for a player's first watch of a village day: WatchPay for all the
//     sheaves, less for those that were eaten, nothing for a watch that is lost.
//   - The farmer loses corn from his crib for the sheaves that were eaten: WatchCornPerDay
//     baskets a day at most, for all the watches in the village together, and none that would
//     leave the crib less than half full.
//
// How many sheaves are left is the word of the player's client, as the steps of a repair are.

const (
	// WatchSheaves is how many sheaves a watch begins with: SHEAVES in client/scripts/night_watch.gd.
	WatchSheaves = 20
	// WatchPay is what the town pays for a watch with no sheaf lost (Jeff, 2027-01-01). The
	// client tells the player beforehand: TOWN_PAYS in client/scripts/night_watch_page.gd.
	WatchPay = 12
	// WatchCornPerDay is how many baskets of corn a village can lose in a day (Jeff, 2027-01-01).
	WatchCornPerDay = 3
)

// WatchDay is what the watches of one village day have brought so far. It is saved, because the
// village starts anew several times a day. REPLACED whole, its list too, never edited in place,
// so the checkpoint may share it.
type WatchDay struct {
	Day     string    `json:"day,omitempty"`     // villageDate
	Lost    int       `json:"lost,omitempty"`    // baskets of corn
	Watched []ActorID `json:"watched,omitempty"` // who has had their first watch
}

// WatchOutcome is what a watch has brought, for the player who kept it.
type WatchOutcome struct {
	Coins   int
	Baskets int    // of corn, gone from the crib
	Words   string // both, as the player reads it, a line for each
}

// shareOfSheaves is the part of most that n sheaves are worth, to the nearest whole.
func shareOfSheaves(most, n int) int {
	return (2*most*n + WatchSheaves) / (2 * WatchSheaves)
}

// settleWatch pays for a watch that has ended with this many sheaves left, and takes the corn.
//
// MUST run inside a Command.Fn.
func settleWatch(w *World, hut *VillageObject, player *Actor, sheaves int, now time.Time) WatchOutcome {
	sheaves = min(max(sheaves, 0), WatchSheaves)
	today := w.Environment.WatchDay
	if date := w.villageDate(now); today.Day != date {
		today = WatchDay{Day: date}
	}
	var out WatchOutcome
	var words []string

	farmer := w.Actors[hut.OwnerActorID] // nil too while he is in another village
	due := shareOfSheaves(WatchPay, sheaves)
	first := !slices.Contains(today.Watched, player.ID)
	if first {
		today.Watched = append(slices.Clip(today.Watched), player.ID) // Clip: append then makes a new list
		// The reserve of the chest is for the town's repairs.
		out.Coins = max(min(due, w.Environment.TownChest-max(w.Settings.PublicWorksChestReserve, 0)), 0)
	}
	switch {
	case out.Coins > 0 && farmer != nil && farmer.DisplayName != "":
		words = append(words, fmt.Sprintf("%s hands you %s out of the town chest.", farmer.DisplayName, coinCount(out.Coins)))
	case out.Coins > 0:
		words = append(words, fmt.Sprintf("The town pays you %s.", coinCount(out.Coins)))
	case !first:
		words = append(words, "The town pays for one watch a day, and you have had yours.")
	case due == 0:
		words = append(words, "The town pays nothing for a watch that is lost.")
	default:
		words = append(words, "The town chest has no coins to spare for your watch.")
	}

	out.Baskets = loseCorn(w, hut.OwnerActorID, min(shareOfSheaves(WatchCornPerDay, WatchSheaves-sheaves), WatchCornPerDay-today.Lost), now)
	corn := countGood(w.ItemKinds, CornItem, out.Baskets)
	if out.Baskets > 0 {
		today.Lost += out.Baskets
		words = append(words, fmt.Sprintf("%s %s gone from the crib.", corn, isOrAre(out.Baskets)))
	}
	w.Environment.WatchDay = today
	out.Words = strings.Join(words, "\n")

	if out.Coins > 0 {
		townPays(w, player, out.Coins, "keeping watch over the corn", map[string]any{"night_watch": true, "sheaves": sheaves}, now)
		syncPublicWorksNews(w, now) // the posted bounties read the chest
	}
	if farmer != nil && (out.Coins > 0 || out.Baskets > 0) {
		news := WatchKeptChange{Who: actorDisplayNameOrID(player), Coins: out.Coins}
		if out.Baskets > 0 {
			news.Corn, news.CornIsOne = corn, out.Baskets == 1
		}
		RecordChangeNotice(w, farmer, news, now)
	}
	log.Printf("sim/watch-pay: %s kept a watch with %d of %d sheaves left: %d coins, %d in the chest, %d baskets lost, %d today",
		player.ID, sheaves, WatchSheaves, out.Coins, w.Environment.TownChest, out.Baskets, today.Lost)
	return out
}

// loseCorn takes up to most baskets out of the farmer's crib, the fullest of several, and gives
// how many it took. It leaves at least half of what the crib can hold. The next sweep of
// the stocks (regenObjectRefresh) gives the crib its look.
func loseCorn(w *World, farmer ActorID, most int, now time.Time) int {
	if farmer == "" || most <= 0 {
		return 0
	}
	var crib *ObjectRefresh
	for _, row := range cribsOf(w, farmer) {
		if crib == nil || *row.AvailableQuantity > *crib.AvailableQuantity {
			crib = row
		}
	}
	if crib == nil {
		return 0
	}
	lost := max(min(most, *crib.AvailableQuantity-(*crib.MaxQuantity+1)/2), 0)
	drawDownStock(crib, lost, now)
	return lost
}

func isOrAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// WatchKeptChange tells the farmer that somebody has watched over his corn, and what came of it.
type WatchKeptChange struct {
	Who       string `json:"who"`
	Coins     int    `json:"coins,omitempty"` // of the town's, 0 when it paid nothing
	Corn      string `json:"corn,omitempty"`  // what is gone, "2 baskets of corn"
	CornIsOne bool   `json:"corn_is_one,omitempty"`
}

func (WatchKeptChange) isNoticeData()    {}
func (WatchKeptChange) Kind() NoticeKind { return NoticeKindWatchKept }

func (c WatchKeptChange) Line() string {
	line := fmt.Sprintf("%s kept watch over your corn from the watch hut.", c.Who)
	if c.Coins > 0 {
		line += fmt.Sprintf(" The town has paid %s for it out of the town chest, so you owe nothing.", coinCount(c.Coins))
	}
	switch {
	case c.Corn == "":
		line += " Nothing is missing from your crib."
	case c.CornIsOne:
		line += fmt.Sprintf(" The animals got in all the same, and %s is gone from your crib.", c.Corn)
	default:
		line += fmt.Sprintf(" The animals got in all the same, and %s are gone from your crib.", c.Corn)
	}
	return line
}
