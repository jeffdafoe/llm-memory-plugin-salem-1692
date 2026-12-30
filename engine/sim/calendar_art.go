package sim

import (
	"strconv"
	"strings"
	"time"
)

// calendar_art.go — LLM-1623. Two more ways in which a placed thing shows its state,
// both picked on the minute sweep of regenObjectRefresh (berry_state.go) and both looks
// only: nothing reads the state back.
//
//   - A plant with a year. Corn is sown once and cut once, on the real calendar, so its
//     look follows the month and not a regrow clock. A state says in which months it is
//     shown: 'month-7' and 'month-8' on the tall corn. Such a plant holds no stock. What
//     is harvested lies in the crib.
//   - A store that shows how full it is: the crib. A state says from how many percent of
//     the store's own stock on it is shown: 'fill-51'. yard_stock.go is the other case,
//     where the heap shows what the OWNER carries.

const (
	// TagMonthPrefix starts the tag of a state that is shown in one month, 1 to 12. A
	// state has one tag for each of its months.
	TagMonthPrefix = "month-"
	// TagFillPrefix starts the tag of a state that is shown from this many percent on.
	TagFillPrefix = "fill-"
)

// CornItem is what the crib holds.
const CornItem ItemKind = "corn"

// tagNumber is the number behind prefix in tag. Anything else than plain digits is no
// number, so a mistyped tag drops its one state and cannot stand for another.
func tagNumber(tag, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(tag, prefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || strconv.Itoa(n) != rest {
		return 0, false
	}
	return n, true
}

// FollowsTheYear says if asset is a plant with a year: any state with a tag for a month.
func FollowsTheYear(asset *Asset) bool {
	for i := range asset.States {
		for _, tag := range asset.States[i].Tags {
			if n, ok := tagNumber(tag, TagMonthPrefix); ok && n >= 1 && n <= 12 {
				return true
			}
		}
	}
	return false
}

// ShowsItsStore says if asset is a store that shows how full it is, such as the crib.
func ShowsItsStore(asset *Asset) bool { return fillTag(asset, nil) != "" }

// monthState is the state asset shows in month m, in the first look of looks that it has
// art for. "" when no state is for that month: the plant then stays as it is.
func monthState(asset *Asset, m time.Month, looks []string) string {
	return seasonState(asset, TagMonthPrefix+strconv.Itoa(int(m)), looks)
}

// fillTag is the tag of the fullest state that a store with row reaches, or "" for an
// asset that does not show how full it is. A store with anything in it is never at 0
// percent, so one ear of corn is enough for the state after the empty one.
func fillTag(asset *Asset, row *ObjectRefresh) string {
	full := 0
	if row != nil && row.AvailableQuantity != nil && row.MaxQuantity != nil && *row.AvailableQuantity > 0 && *row.MaxQuantity > 0 {
		// Rounded up. Both are Postgres integers of 32 bits, so times 100 fits an int.
		full = (min(*row.AvailableQuantity, *row.MaxQuantity)*100 + *row.MaxQuantity - 1) / *row.MaxQuantity
	}
	best, found := -1, ""
	for i := range asset.States {
		for _, tag := range asset.States[i].Tags {
			if n, ok := tagNumber(tag, TagFillPrefix); ok && n >= 0 && n <= full && n > best {
				best, found = n, tag
			}
		}
	}
	return found
}
