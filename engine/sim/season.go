package sim

import (
	"fmt"
	"time"
)

// season.go — LLM-840 (seasons epic LLM-834). The village's time of year.
//
// The village runs on the real clock and believes the year is 1692: its
// calendar date is the real local date in WorldSettings.Location, carried back
// to VillageYear. The messenger news (messenger_news.go) and the court's date
// reading (court/tools.go recordWindow) use the same date. The season follows
// from it by whole months — winter is December to March, the months the village's
// trees stand bare (LLM-848) — so it needs no state of its own and no ticker.

// VillageYear is the year the village believes it is.
const VillageYear = 1692

// Season is the village's time of year.
type Season string

const (
	SeasonWinter Season = "winter"
	SeasonSpring Season = "spring"
	SeasonSummer Season = "summer"
	SeasonAutumn Season = "autumn"
)

// SeasonOf returns the season a calendar month falls in. "" for a month out of
// range (the zero month of a hand-built context included).
func SeasonOf(m time.Month) Season {
	switch m {
	case time.December, time.January, time.February, time.March:
		return SeasonWinter
	case time.April, time.May:
		return SeasonSpring
	case time.June, time.July, time.August:
		return SeasonSummer
	case time.September, time.October, time.November:
		return SeasonAutumn
	}
	return ""
}

// VillageMonthDay is the village's local calendar month and day at the instant
// at. Without a Location (a hand-built world) it reads at in its own zone.
//
// The operator month override (WorldSettings.VillageMonthOverride, LLM-889)
// replaces the month here, so everything that reads the village month follows
// it: the season art, the snow, the weather line, the winter regrow, the prose
// date. The real date stays on Snapshot.LocalDateUTC, which the order book,
// memory stamps and court records keep using.
func VillageMonthDay(w *World, at time.Time) (time.Month, int) {
	if loc := w.Settings.Location; loc != nil {
		at = at.In(loc)
	}
	return OverrideVillageMonth(at.Month(), at.Day(), w.Settings.VillageMonthOverride)
}

// MonthOverrideOn reports whether a VillageMonthOverride value names a month.
// The setter refuses anything else, but a hand-edited setting row can still
// hold one, and it reads as off.
func MonthOverrideOn(override int) bool {
	return override >= 1 && override <= 12
}

// OverrideVillageMonth puts month override (1–12) in place of m, and cuts day
// to that month's last day in VillageYear, so October 31 under a February
// override is February 29 (1692 is a leap year), never an impossible date. An
// override out of 1–12 (0 is off) leaves m and day as they are.
func OverrideVillageMonth(m time.Month, day, override int) (time.Month, int) {
	if !MonthOverrideOn(override) {
		return m, day
	}
	m = time.Month(override)
	// Day 0 of the next month is the last day of this one.
	if last := time.Date(VillageYear, m+1, 0, 0, 0, 0, 0, time.UTC).Day(); day > last {
		day = last
	}
	return m, day
}

// VillageDateStartsAt is the instant the village date holding at now began:
// the last local midnight in loc (UTC when loc is nil). Built with time.Date in
// loc rather than by subtracting the minute of day, so a DST day is right
// (LLM-1017: subtracting wall-clock minutes lands an hour off after the jump).
func VillageDateStartsAt(now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	onDate := func(t time.Time) bool {
		ty, tm, td := t.In(loc).Date()
		return ty == y && tm == m && td == d
	}
	start := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if onDate(start) && !onDate(start.Add(-time.Second)) {
		return start // the usual case: a real midnight with the day before it
	}
	// A zone transition skipped or repeated this midnight, and time.Date does not
	// say which side it picks (America/Sao_Paulo on 2018-11-04 gives 23:00 the day
	// before). Binary-search for the first instant on this date, between a point
	// safely on the day before (3h back covers any one-hour change) and now.
	lo, hi := start.Add(-3*time.Hour), now
	for hi.Sub(lo) > time.Second {
		mid := lo.Add(hi.Sub(lo) / 2)
		if onDate(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	// Zone transitions fall on whole seconds, so the truncated instant is the
	// transition itself whenever it is still on this date.
	if t := hi.Truncate(time.Second); onDate(t) {
		return t
	}
	return hi
}

// VillageDateEndsAt is the instant the village date holding at now ends: the
// next local midnight in loc (UTC when loc is nil). time.Date normalizes day+1
// across month and year ends and takes the zone's offset on that day, so a DST
// night comes out 23 or 25 hours long.
func VillageDateEndsAt(now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc)
}

// VillageUTCOffset is loc's offset from UTC at now, in seconds (-14400 in EDT,
// -18000 in EST). ok is false without a Location (LLM-854).
func VillageUTCOffset(now time.Time, loc *time.Location) (offset int, ok bool) {
	if loc == nil {
		return 0, false
	}
	_, offset = now.In(loc).Zone()
	return offset, true
}

// VillageUTCOffsetChangesAt is the first instant after now, up to and
// including until, at which loc's offset from UTC changes — a DST transition —
// or the zero time if it does not change in that window (LLM-854). A change
// exactly at until is reported as until; the client re-reads the world at the
// earlier of this and the date's end, so that is the same single re-read.
//
// It steps an hour at a time (no zone changes its offset twice within an hour)
// and then halves the step where the offset first differs, down to the second.
func VillageUTCOffsetChangesAt(now, until time.Time, loc *time.Location) time.Time {
	if loc == nil || !until.After(now) {
		return time.Time{}
	}
	_, current := now.In(loc).Zone()
	differs := func(t time.Time) bool {
		_, off := t.In(loc).Zone()
		return off != current
	}
	for lo := now; lo.Before(until); lo = lo.Add(time.Hour) {
		hi := lo.Add(time.Hour)
		if hi.After(until) {
			hi = until
		}
		if !differs(hi) {
			continue
		}
		for hi.Sub(lo) > time.Second {
			mid := lo.Add(hi.Sub(lo) / 2)
			if differs(mid) {
				hi = mid
			} else {
				lo = mid
			}
		}
		// Zone transitions fall on whole seconds; land on the first second
		// with the new offset.
		if at := hi.Truncate(time.Second); at.After(now) && differs(at) {
			return at
		}
		return hi
	}
	return time.Time{}
}

// VillageDateScene is the one sentence every engine-authored prose prompt uses
// to tell the model the date and season, so two surfaces cannot disagree about
// the time of year: "It is October 22, 1692, in the autumn." "" for the zero
// month, so a hand-built context renders no date line.
func VillageDateScene(m time.Month, day int) string {
	season := SeasonOf(m)
	if season == "" || day < 1 {
		return ""
	}
	return fmt.Sprintf("It is %s %d, %d, in the %s.", m, day, VillageYear, season)
}
