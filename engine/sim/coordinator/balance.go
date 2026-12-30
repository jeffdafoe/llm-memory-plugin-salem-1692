package coordinator

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// balance.go — does a village make coins (LLM-1640)? Each village has limits for one journey,
// and none for many of them. So the coordinator adds up what travelers carry into a village
// and out of it, over balanceDays days. It warns its owner when many more coins come out than
// went in, and can shut the roads.
//
// A village is judged only by what the other one says, or a liar would just say that all is
// well. A journey has two accounts, and they are for two different villages:
//
//   - The home says what he took and what he brought back (wire.Ended). That is for the host.
//   - The host says each minute what he has. The first and the last word are for the home.
//
// The price is that a village can lie about its neighbor. So a balance is kept for each one
// who tells it, and the warning names them. A village is heard only about its own neighbors.
//
// The limits are for coins alone. A village that buys goods with coins that it made pays a
// fair price, so coins and goods added up would hide just that. The goods are shown, because
// a person who looks at a warning wants to know if goods went in for the coins.
//
// Nobody can take away what another one says: a liar could have a second village that says how
// many coins went in. So the coins that came out are added up over those neighbors who say that
// more came out than went in.
//
// Each account counts once. The table trip remembers that for an hour, and is written in one
// transaction with the numbers, so after a crash both are from the same moment. A village that
// tells of a journey again after that is a liar, and could as well invent a new one. The table
// has no names. As with the rest of the diary, nothing here writes a stamp.

const balanceSchema = `
CREATE TABLE IF NOT EXISTS trip ( -- a journey, so that it is counted once. Without his name
	home        bigint NOT NULL REFERENCES village (id),
	host        bigint NOT NULL REFERENCES village (id),
	trip        text NOT NULL,
	first_coins bigint NOT NULL, -- what the host said first that he has, and last
	first_goods bigint NOT NULL,
	last_coins  bigint NOT NULL,
	last_goods  bigint NOT NULL,
	seen        boolean NOT NULL, -- the host has said something
	gone        boolean NOT NULL, -- he has left the host, and its account is counted
	told        boolean NOT NULL, -- the account of the home is counted
	first_by    bigint NOT NULL, -- the village that told of it first
	at          timestamptz NOT NULL, -- the last change
	PRIMARY KEY (home, host, trip)
);
CREATE TABLE IF NOT EXISTS balance_writer ( -- which start of the service may write the two tables
	only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
	run      text NOT NULL,
	version  bigint NOT NULL -- of its last write
);
INSERT INTO balance_writer (run, version) VALUES ('', 0) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS balance ( -- what went into a village and came out of it
	day       date NOT NULL, -- in UTC
	village   bigint NOT NULL REFERENCES village (id),
	told_by   bigint NOT NULL REFERENCES village (id),
	trips     bigint NOT NULL,
	coins_in  bigint NOT NULL,
	coins_out bigint NOT NULL,
	goods_in  bigint NOT NULL,
	goods_out bigint NOT NULL,
	PRIMARY KEY (day, village, told_by)
);
ALTER TABLE state ADD COLUMN IF NOT EXISTS coins_warn bigint NOT NULL DEFAULT 1000;
ALTER TABLE state ADD COLUMN IF NOT EXISTS coins_shut bigint NOT NULL DEFAULT 0;`

const (
	// balanceDays is how many days are added up, with today. A village that sells little and
	// buys much would reach any limit at last if it were all days.
	balanceDays = 30
	// An engine tells of an ended journey for ten minutes (sim/journey_ended.go), so a journey
	// that was counted is remembered for longer than that.
	tripKept = time.Hour
	// openTripKept is for a guest whose host never comes back.
	openTripKept = 60 * 24 * time.Hour

	maxCoinLimit = 1_000_000_000
	// maxGoods is for one person. So the sums of a month cannot grow over an int64.
	maxGoods = 1 << 31
)

// burden is what somebody carries. The goods are pieces of any kind: the kinds are words of
// another village, and nobody here knows what one is worth.
type burden struct{ coins, goods int64 }

func burdenOf(p *wire.Purse) burden {
	b := burden{coins: int64(p.Coins)}
	for _, n := range p.Goods {
		b.goods += int64(n) // goodPurse has looked at each number
	}
	b.goods = min(b.goods, maxGoods)
	return b
}

// samePurse is for the kinds, too.
func samePurse(a, b *wire.Purse) bool { return a.Coins == b.Coins && maps.Equal(a.Goods, b.Goods) }

// tripKey has the numbers of the two villages (VillageRow.Row).
type tripKey struct {
	home, host int64
	trip       string
}

// countedTrip is a row of the table trip.
type countedTrip struct {
	first, last      burden
	seen, gone, told bool
	at               time.Time
	by               int64 // the village that told of it first, for limits.trips
	unwritten        bool
}

func (t *countedTrip) changed(now time.Time) { t.at, t.unwritten = now, true }

// open: he is still at the host, and its account is not counted yet.
func (t *countedTrip) open() bool { return t.seen && !t.gone }

// Flow is what travelers carried into a village and out of it.
type Flow struct {
	Trips    int64 `json:"trips"`
	CoinsIn  int64 `json:"coins_in"`
	CoinsOut int64 `json:"coins_out"`
	GoodsIn  int64 `json:"goods_in"`
	GoodsOut int64 `json:"goods_out"`
}

func (f *Flow) add(more Flow) {
	f.Trips += more.Trips
	f.CoinsIn += more.CoinsIn
	f.CoinsOut += more.CoinsOut
	f.GoodsIn += more.GoodsIn
	f.GoodsOut += more.GoodsOut
}

type flowKey struct {
	day             string
	village, toldBy int64
}

type dayFlow struct {
	Flow
	unwritten bool
}

// CoinLimits are how many more coins may come out of a village than went in. 0 is "never".
type CoinLimits struct {
	Warn int64 `json:"warn"`
	Shut int64 `json:"shut"`
}

// balancing is the hub's part of this.
type balancing struct {
	balanceRead bool // the tables were read. The database has them only from up to a minute ago later
	trips       map[tripKey]*countedTrip
	flows       map[flowKey]*dayFlow // of the last balanceDays days
	coinLimits  CoinLimits
	// coinsShut has why the roads of a village are shut, by VillageRow.Row. findCoins makes it.
	coinsShut map[int64]string
}

func newBalancing() balancing {
	return balancing{trips: map[tripKey]*countedTrip{}, flows: map[flowKey]*dayFlow{}}
}

// weighing is the part of a village.
type weighing struct {
	// weighed is false until the first look, which writes no event: after a restart the
	// warning is not new.
	weighed, warned bool
}

// firstBalanceDay is the oldest day that counts.
func firstBalanceDay(now time.Time) string { return dayOf(now.UTC().AddDate(0, 0, 1-balanceDays)) }

// countPurses works on one whole answer of a village. It needs the hub's lock.
func (h *hub) countPurses(v *village, said *allTravelers) {
	now := h.diary.now().UTC().Truncate(time.Microsecond) // as PostgreSQL keeps it
	h.forgetTrips(now)
	rows, neighbor := map[string]int64{}, map[int64]bool{}
	for row, other := range h.villages {
		if other.VillageID != "" && other != v {
			rows[other.VillageID] = row
		}
	}
	for _, r := range h.roads {
		if r.a == v || r.b == v {
			neighbor[r.other(v).Row] = true
		}
	}
	remembered, uncounted := 0, 0
	for _, t := range h.trips {
		if t.by == v.Row {
			remembered++
		}
	}
	// find returns nil for a journey that is not counted: it is new, and the two have no road,
	// or this village has told of too many.
	find := func(key tripKey, other int64) *countedTrip {
		t := h.trips[key]
		switch {
		case t != nil:
		case !neighbor[other]:
		case remembered >= h.limits.trips:
			uncounted++
		default:
			remembered++
			t = &countedTrip{by: v.Row}
			h.trips[key] = t
		}
		return t
	}

	here := map[tripKey]bool{}
	for _, g := range said.Guests {
		home, known := rows[g.Village]
		if !known {
			continue
		}
		key := tripKey{home, v.Row, g.Trip}
		here[key] = true
		if g.Has == nil { // it does not say
			continue
		}
		t, has := find(key, home), burdenOf(g.Has)
		switch {
		case t == nil || t.gone:
		case !t.seen:
			t.first, t.last, t.seen = has, has, true
			t.changed(now)
		case t.last != has || now.Sub(t.at) > 24*time.Hour: // or openTripKept would pass
			t.last = has
			t.changed(now)
		}
	}
	for key, t := range h.trips {
		if key.host == v.Row && t.open() && !here[key] {
			t.gone = true
			t.changed(now)
			h.carried(now, key.home, v.Row, t.last, t.first)
		}
	}
	for _, e := range said.Ended {
		host, known := rows[e.Village]
		if !known || e.Took == nil || e.Brought == nil {
			continue
		}
		if e.How == "refused" && samePurse(e.Took, e.Brought) {
			continue // he never was there
		}
		if t := find(tripKey{v.Row, host, e.Trip}, host); t != nil && !t.told {
			t.told = true
			t.changed(now)
			h.carried(now, host, v.Row, burdenOf(e.Took), burdenOf(e.Brought))
		}
	}
	if uncounted > 0 {
		h.diary.of(dayOf(now), v.Name, "").add(numbers{numMostUncounted: float64(uncounted)})
	}
}

// carried counts one account of a journey.
func (h *hub) carried(now time.Time, village, toldBy int64, in, out burden) {
	key := flowKey{dayOf(now), village, toldBy}
	f := h.flows[key]
	if f == nil {
		f = &dayFlow{}
		h.flows[key] = f
	}
	f.add(Flow{Trips: 1, CoinsIn: in.coins, CoinsOut: out.coins, GoodsIn: in.goods, GoodsOut: out.goods})
	f.unwritten = true
}

// forgetTrips drops what is not needed any more. The database does the same (queueBalances).
func (h *hub) forgetTrips(now time.Time) {
	for key, t := range h.trips {
		kept := tripKept
		if t.open() {
			kept = openTripKept
		}
		if now.Sub(t.at) > kept && !t.unwritten || h.villages[key.home] == nil || h.villages[key.host] == nil { // a restored database can have fewer villages
			delete(h.trips, key)
		}
	}
	first := firstBalanceDay(now)
	for key, f := range h.flows {
		if key.day < first && !f.unwritten || h.villages[key.village] == nil || h.villages[key.toldBy] == nil {
			delete(h.flows, key)
		}
	}
}

// flowRows is what counts today, for balancesOf.
func (h *hub) flowRows() []FlowRow {
	first := firstBalanceDay(h.diary.now())
	var rows []FlowRow
	for key, f := range h.flows {
		if key.day >= first {
			rows = append(rows, FlowRow{key.village, key.toldBy, f.Flow})
		}
	}
	return rows
}

// balances is the balance of each village, by VillageRow.Row.
func (h *hub) balances() map[int64]VillageBalance {
	names := map[int64]string{}
	for row, v := range h.villages {
		names[row] = v.Name
	}
	return balancesOf(h.flowRows(), names, h.coinLimits)
}

// weigh looks at all villages again: once a minute, and when the tables are new. So a road
// that was shut opens again when the day with those coins is too long ago.
func (h *hub) weigh() {
	all := h.findCoins()
	for row, v := range h.villages {
		b := all[row]
		over := b.Warning != ""
		if over && !v.warned && v.weighed {
			h.diary.happened(eventMakesCoins, v.Name, "", "", b.Warning)
			log.Printf("coordinator: %s: %s", v.Name, b.Warning)
		}
		v.weighed, v.warned = true, over
		if l := v.link; l != nil {
			shut := h.madeCoins(v) != ""
			if was := l.insane != nil && l.insane.Refused == wire.MakesCoins; was != shut && (was || l.insane == nil) {
				h.judge(l)
			}
		}
	}
}

// madeCoins is a sanityCheck.
func (h *hub) madeCoins(v *village) string { return h.coinsShut[v.Row] }

// findCoins adds everything up, once for all villages, and says whose roads must be shut.
func (h *hub) findCoins() map[int64]VillageBalance {
	all := h.balances()
	h.coinsShut = map[int64]string{}
	for row, b := range all {
		if h.coinLimits.Shut > 0 && b.CoinsMissing >= h.coinLimits.Shut {
			h.coinsShut[row] = b.toItsOwner(h.coinLimits.Shut)
		}
	}
	return all
}

// toItsOwner is what the owner of the village reads.
func (b VillageBalance) toItsOwner(limit int64) string {
	// Its engine shows 200 letters of this (villagelink).
	return fmt.Sprintf("in %d days %d more coins came out of this village than went in, say its neighbors (%s). The limit here is %d", balanceDays, b.CoinsMissing, b.tellers(), limit)
}

// VillageBalance is what went into a village and came out of it in the last balanceDays days.
type VillageBalance struct {
	Name string `json:"name"`
	Flow
	// CoinsMissing is how many more coins came out than went in, by those neighbors who say that.
	// The limits are for this number.
	CoinsMissing int64 `json:"coins_missing"`
	// Warning is a sentence for the owner of the coordinator, or "".
	Warning string `json:"warning,omitempty"`
	// By is the same by who said it. It is never what the village says of itself.
	By []ToldBalance `json:"by"`
}

type ToldBalance struct {
	Name string `json:"name"`
	Flow
}

func (f Flow) net() int64 { return f.CoinsOut - f.CoinsIn }

// tellers is the neighbors who say that most coins came out, three at most.
func (b VillageBalance) tellers() string {
	by := slices.Clone(b.By)
	slices.SortStableFunc(by, func(x, y ToldBalance) int { return cmp.Compare(y.net(), x.net()) })
	var words []string
	for _, t := range by[:min(3, len(by))] {
		if n := t.net(); n > 0 {
			words = append(words, fmt.Sprintf("%s: %d", t.Name, n))
		}
	}
	return strings.Join(words, ", ")
}

func (b VillageBalance) inWords() string {
	words := fmt.Sprintf("in %d days %d more coins came out of %s with travelers than went in. Its neighbors say so (%s), and nobody can prove it. In all, %d goods went in and %d came out",
		balanceDays, b.CoinsMissing, b.Name, b.tellers(), b.GoodsIn, b.GoodsOut)
	if in := b.CoinsMissing - b.net(); in > 0 {
		words += fmt.Sprintf(". Other neighbors say that %d more coins went in", in)
	}
	return words
}

// FlowRow is one day of one balance.
type FlowRow struct {
	Village, ToldBy int64
	Flow
}

// balancesOf adds the days up. Each village of names has a balance.
func balancesOf(rows []FlowRow, names map[int64]string, limits CoinLimits) map[int64]VillageBalance {
	told := map[[2]int64]*Flow{}
	for _, r := range rows {
		if names[r.Village] == "" || names[r.ToldBy] == "" {
			continue // nobody who is not there any more is heard
		}
		key := [2]int64{r.Village, r.ToldBy}
		if told[key] == nil {
			told[key] = &Flow{}
		}
		told[key].add(r.Flow)
	}
	all := map[int64]VillageBalance{}
	for row, name := range names {
		all[row] = VillageBalance{Name: name, By: []ToldBalance{}}
	}
	for key, f := range told {
		b := all[key[0]]
		b.Flow.add(*f)
		b.CoinsMissing += max(0, f.net())
		b.By = append(b.By, ToldBalance{names[key[1]], *f})
		all[key[0]] = b
	}
	for row, b := range all {
		slices.SortFunc(b.By, func(x, y ToldBalance) int { return cmp.Compare(x.Name, y.Name) })
		if limits.Warn > 0 && b.CoinsMissing >= limits.Warn {
			b.Warning = b.inWords()
		}
		all[row] = b
	}
	return all
}

// inOrder is a list of the balances, by name.
func inOrder(all map[int64]VillageBalance) []VillageBalance {
	list := []VillageBalance{}
	for _, b := range all {
		list = append(list, b)
	}
	slices.SortFunc(list, func(a, b VillageBalance) int { return cmp.Compare(a.Name, b.Name) })
	return list
}

// queueBalances adds what has changed to what the diary writes. The caller calls written after
// the commit, with the lock again. It needs the hub's lock.
//
// PostgreSQL can still finish a write that was given up here, after the next one, or after a new
// start of the service has read the tables. The two tables would not fit together then. So each
// write first takes the one row of balance_writer, which makes others wait, and all of it does
// fails when that row belongs to a later write or to another start.
func (h *hub) queueBalances(batch *pgx.Batch) (written func()) {
	if !h.balanceRead { // and so there is nothing to write
		return func() {}
	}
	run, version := h.diary.run, h.diary.version
	batch.Queue(`UPDATE balance_writer SET version = $2 WHERE run = $1 AND version < $2`, run, version).Exec(func(done pgconn.CommandTag) error {
		if done.RowsAffected() == 0 {
			return errors.New("a later write was done already, or another coordinator uses this database")
		}
		return nil
	})

	h.forgetTrips(h.diary.now())
	trips, flows := map[tripKey]countedTrip{}, map[flowKey]dayFlow{}
	for key, t := range h.trips {
		if !t.unwritten {
			continue
		}
		trips[key] = *t
		batch.Queue(`INSERT INTO trip (home, host, trip, first_coins, first_goods, last_coins, last_goods, seen, gone, told, first_by, at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (home, host, trip) DO UPDATE SET first_coins = EXCLUDED.first_coins, first_goods = EXCLUDED.first_goods,
				last_coins = EXCLUDED.last_coins, last_goods = EXCLUDED.last_goods, seen = EXCLUDED.seen, gone = EXCLUDED.gone,
				told = EXCLUDED.told, first_by = EXCLUDED.first_by, at = EXCLUDED.at`,
			key.home, key.host, key.trip, t.first.coins, t.first.goods, t.last.coins, t.last.goods, t.seen, t.gone, t.told, t.by, t.at)
	}
	for key, f := range h.flows {
		if !f.unwritten {
			continue
		}
		flows[key] = *f
		batch.Queue(`INSERT INTO balance (day, village, told_by, trips, coins_in, coins_out, goods_in, goods_out)
			VALUES ($1::text::date, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (day, village, told_by) DO UPDATE SET trips = EXCLUDED.trips, coins_in = EXCLUDED.coins_in,
				coins_out = EXCLUDED.coins_out, goods_in = EXCLUDED.goods_in, goods_out = EXCLUDED.goods_out`,
			key.day, key.village, key.toldBy, f.Trips, f.CoinsIn, f.CoinsOut, f.GoodsIn, f.GoodsOut)
	}
	now := h.diary.now().UTC()
	batch.Queue(`DELETE FROM trip WHERE at < $1 OR (gone OR NOT seen) AND at < $2`, now.Add(-openTripKept), now.Add(-tripKept))
	batch.Queue(`DELETE FROM balance WHERE day < $1::text::date`, dayOf(now.AddDate(0, 0, -dailyDays)))
	return func() {
		for key, was := range trips {
			if t := h.trips[key]; t != nil && *t == was { // or it has changed again since
				t.unwritten = false
			}
		}
		for key, was := range flows {
			if f := h.flows[key]; f != nil && *f == was {
				f.unwritten = false
			}
		}
	}
}

// readBalancesWait is how long a start waits for the last write of the one before it. Then it
// tries again (Store.watch).
const readBalancesWait = 30 * time.Second

// readBalances reads the two tables into the hub, once, before anybody is connected. Only
// Store.watch calls it, so never two at a time.
func (s *Server) readBalances(ctx context.Context) error {
	h := s.hub
	h.mu.Lock()
	read, first, run := h.balanceRead, firstBalanceDay(h.diary.now()), h.diary.run
	h.mu.Unlock()
	if read {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, readBalancesWait)
	defer cancel()
	fresh := newBalancing()
	err := pgx.BeginFunc(ctx, s.store.pool, func(tx pgx.Tx) error {
		// It waits for a write that is still on its way, and none of that start can follow.
		if _, err := tx.Exec(ctx, `UPDATE balance_writer SET run = $1, version = 0`, run); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT home, host, trip, first_coins, first_goods, last_coins, last_goods, seen, gone, told, first_by, at FROM trip`)
		if err != nil {
			return err
		}
		var key tripKey
		var t countedTrip
		if _, err := pgx.ForEachRow(rows, []any{&key.home, &key.host, &key.trip, &t.first.coins, &t.first.goods, &t.last.coins, &t.last.goods, &t.seen, &t.gone, &t.told, &t.by, &t.at}, func() error {
			one := t
			one.at = t.at.UTC()
			fresh.trips[key] = &one
			return nil
		}); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT day::text, village, told_by, trips, coins_in, coins_out, goods_in, goods_out FROM balance WHERE day >= $1::text::date`, first); err != nil {
			return err
		}
		var day flowKey
		var f Flow
		_, err = pgx.ForEachRow(rows, []any{&day.day, &day.village, &day.toldBy, &f.Trips, &f.CoinsIn, &f.CoinsOut, &f.GoodsIn, &f.GoodsOut}, func() error {
			fresh.flows[day] = &dayFlow{Flow: f}
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.balanceRead, h.trips, h.flows = true, fresh.trips, fresh.flows
	return nil
}

// Balances reads the balances for the command on the server. The last minute can be missing.
func (s *Store) Balances(ctx context.Context) ([]VillageBalance, CoinLimits, error) {
	t, err := s.Load(ctx)
	if err != nil {
		return nil, CoinLimits{}, err
	}
	names := map[int64]string{}
	for _, v := range t.Villages {
		names[v.Row] = v.Name
	}
	rows, err := s.pool.Query(ctx, `SELECT village, told_by, trips, coins_in, coins_out, goods_in, goods_out FROM balance WHERE day >= $1::text::date`, firstBalanceDay(time.Now()))
	if err != nil {
		return nil, CoinLimits{}, err
	}
	flows, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FlowRow])
	if err != nil {
		return nil, CoinLimits{}, err
	}
	return inOrder(balancesOf(flows, names, t.CoinLimits)), t.CoinLimits, nil
}

// SetCoinLimits changes the limits. nil leaves one as it is, and 0 switches it off.
func (s *Store) SetCoinLimits(ctx context.Context, warn, shut *int64) (string, error) {
	if warn == nil && shut == nil {
		return "", refused("say warn or shut, or both")
	}
	for _, n := range []*int64{warn, shut} {
		if n != nil && (*n < 0 || *n > maxCoinLimit) {
			return "", refused("a limit is a number of coins from 0 (never) to %d", maxCoinLimit)
		}
	}
	return s.change(ctx, "coin limits", func(tx pgx.Tx) (string, error) {
		var now CoinLimits
		err := tx.QueryRow(ctx, `UPDATE state SET coins_warn = coalesce($1, coins_warn), coins_shut = coalesce($2, coins_shut) RETURNING coins_warn, coins_shut`, warn, shut).Scan(&now.Warn, &now.Shut)
		if err != nil {
			return "", err
		}
		if now.Shut > 0 && (now.Warn == 0 || now.Warn > now.Shut) {
			return "", refused("the roads would be shut at %d coins without a warning before: warn is %d", now.Shut, now.Warn)
		}
		return fmt.Sprintf("warn at %d, shut at %d", now.Warn, now.Shut), nil
	})
}
