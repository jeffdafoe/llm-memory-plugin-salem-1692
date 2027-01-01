package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

// journeys_test.go — LLM-1546: the walk tables of the journeys. Two villages from the same
// starter data, each on a real PostgreSQL of its own, so that every person is there twice with
// the same name and the same id. The clock and the road between them are the test's: it says
// when a message arrives, gets lost or comes twice, and when an engine dies. A crash is a
// world that is thrown away and loaded from its last save.

// roadside is one village of these tests.
type roadside struct {
	j            *journeyTest
	name, id, db string
	pool         *pgxpool.Pool
	repo         sim.Repository
	w            *sim.World
	other        *roadside
	wantsSave    bool
	diskFull     bool
	dead         bool // its engine does not run
	days         *visitDays
	leaving      leavingRows // see leaving_rows_test.go
	noCatalog    bool        // no good of another village can be stored
	diesLearning bool        // the engine dies when it has stored the next one
}

// letter is a message on its way.
type letter struct {
	from, to *roadside
	kind     string
	body     []byte
	session  int
}

type journeyTest struct {
	t        *testing.T
	now      time.Time
	salem    *roadside // the home of the traveler in all rows
	beverly  *roadside
	open     bool
	session  int
	letters  []letter
	lose     map[string]bool // the kinds that get lost
	twice    bool            // each message arrives twice
	said     map[string]int  // how often each kind was said, and how many got "a yes"
	overdue  bool            // he came home without a word from Beverly: what he traded last is lost to him
	who      sim.ActorID     // the traveler, at home
	guest    sim.ActorID     // and as a guest
	company  []companion     // all travelers, when there are more than one. who and guest are one of them
	coins    int             // all that they and Beverly's Hannah have together, at the start
	restored bool            // goods may exist twice after a restore
	address  string          // of both villages, or "" for the usual ones
	noLooks  bool            // no look can be stored
	nights   int             // for how long he goes, 0 is one
}

// companion is one of several travelers.
type companion struct{ who, guest sim.ActorID }

// each does something for each traveler, as who and guest.
func (j *journeyTest) each(f func()) {
	if j.company == nil {
		f()
		return
	}
	who, guest := j.who, j.guest
	for _, p := range j.company {
		j.who, j.guest = p.who, p.guest
		f()
	}
	j.who, j.guest = who, guest
}

// brings gives John Ellis some neighbors who travel too. A list has more than one line then.
func (j *journeyTest) brings(names ...string) {
	j.t.Helper()
	j.company = []companion{{j.who, j.guest}}
	john := j.salem.person(johnEllis)
	for i, name := range names {
		a := sim.CloneActor(john)
		a.ID, a.DisplayName = sim.ActorID(fmt.Sprintf("99999999-9999-4999-8999-%012d", i)), name
		a.HomeStructureID, a.WorkStructureID, a.InsideStructureID, a.Role = "", "", "", ""
		guest, err := sim.GuestActorID(j.salem.id, a.ID)
		if err != nil {
			j.t.Fatal(err)
		}
		j.salem.w.Actors[a.ID] = a
		j.company = append(j.company, companion{a.ID, guest})
		j.coins += a.Coins
	}
	j.salem.save()
	j.salem.crash() // the world makes its lists of who is where when it is loaded
}

var journeyCopies atomic.Int64

const (
	johnEllis   = "John Ellis"
	journeyWare = sim.ItemKind("bread")
)

// journeyDatabases makes the two databases from which every row starts: the starter village
// with a sign to the other one, and John Ellis with some coins and bread.
func journeyDatabases(t *testing.T) (salem, beverly string) {
	t.Helper()
	salem, beverly = twoDatabases(t)
	for _, db := range []string{salem, beverly} { // a new install draws names of its own
		pgtest.Exec(t, pgtest.Address(t, db), `UPDATE actor SET display_name = 'John Ellis' WHERE role = 'tavernkeeper'`)
		pgtest.Exec(t, pgtest.Address(t, db), `UPDATE actor SET display_name = 'Hannah Boggs' WHERE role = 'innkeeper'`)
		// Nobody else has a part in this, and nearly all the time of these tests goes into
		// saving them.
		pgtest.Exec(t, pgtest.Address(t, db), `DELETE FROM actor WHERE coalesce(role, '') NOT IN ('tavernkeeper', 'innkeeper', 'merchant')`)
		pgtest.Exec(t, pgtest.Address(t, db), `DELETE FROM village_object o WHERE NOT EXISTS (SELECT 1 FROM structure s WHERE s.id = o.id::text)
			AND NOT EXISTS (SELECT 1 FROM village_object p WHERE p.attached_to = o.id)`)
	}
	base := &journeyTest{t: t, now: time.Now().Round(0), lose: map[string]bool{}, said: map[string]int{}}
	base.salem, base.beverly = base.village(salem), base.village(beverly)
	base.salem.other, base.beverly.other = base.beverly, base.salem
	base.roads(true)
	for _, v := range []*roadside{base.salem, base.beverly} {
		v.must(sim.SettleRoads(base.now))
		road, err := roadInTheWest(v.w)
		if err != nil {
			t.Fatal(err)
		}
		at := sim.TilePos{X: road.X + 3, Y: road.Y}.Center()
		made := v.must(sim.CreateVillageObject(signPostAsset, at.X, at.Y, "", "the test")).(sim.CreateObjectResult)
		v.must(sim.SetRoadSign(made.Object.ID, []string{v.other.id}, false, base.now))
		john := v.person(johnEllis)
		john.Coins = 60
		john.Goods = sim.GoodsOf(map[sim.ItemKind]int{journeyWare: 8, "ale": 5})
		john.Goods = john.Goods.WithBought(map[sim.ItemKind]sim.Purchase{journeyWare: {Seller: "Hannah Boggs", At: base.now.Add(-time.Hour).UTC().Truncate(time.Second)}})
		v.save()
		v.pool.Close()
	}
	return salem, beverly
}

// newJourney starts a row with copies of the two databases.
func newJourney(t *testing.T, salem, beverly string) *journeyTest {
	t.Helper()
	j := &journeyTest{t: t, now: time.Now().Round(0), lose: map[string]bool{}, said: map[string]int{}}
	j.salem, j.beverly = j.village(j.copyOf(salem)), j.village(j.copyOf(beverly))
	j.salem.other, j.beverly.other = j.beverly, j.salem
	john := j.salem.person(johnEllis)
	j.who = john.ID
	guest, err := sim.GuestActorID(j.salem.id, j.who)
	if err != nil {
		t.Fatal(err)
	}
	j.guest = guest
	if j.beverly.person(johnEllis).ID != j.who {
		t.Fatal("the two villages have another John Ellis each, so this shows nothing")
	}
	j.coins = john.Coins + j.beverly.person("Hannah Boggs").Coins
	j.roads(true)
	j.settle() // the terms
	return j
}

func (j *journeyTest) copyOf(db string) string {
	j.t.Helper()
	copied := fmt.Sprintf("%.20s_copy%d", db, journeyCopies.Add(1))
	admin := pgtest.Address(j.t, "postgres")
	pgtest.Exec(j.t, admin, "CREATE DATABASE "+copied+" TEMPLATE "+db+pgtest.CopyFiles)
	j.t.Cleanup(func() { pgtest.Exec(j.t, admin, "DROP DATABASE IF EXISTS "+copied+" WITH (FORCE)") })
	return copied
}

func (j *journeyTest) village(db string) *roadside {
	v := &roadside{j: j, db: db}
	v.load()
	v.name, v.id = v.w.Settings.VillageName, v.w.Settings.VillageID
	j.t.Cleanup(func() { v.pool.Close() })
	return v
}

func (v *roadside) load() {
	v.j.t.Helper()
	var err error
	if v.pool == nil {
		if v.pool, err = pgxpool.New(v.j.t.Context(), pgtest.Address(v.j.t, v.db)); err != nil {
			v.j.t.Fatal(err)
		}
		v.repo = pg.NewRepository(v.pool)
	}
	if v.w, err = pg.LoadWorld(v.j.t.Context(), v.repo, true); err != nil {
		v.j.t.Fatalf("%s: %v", v.name, err)
	}
	v.wantsSave = false
	sim.RegisterJourneys(v.w)
	v.leaving.load(v)
}

func (v *roadside) must(c sim.Command) any {
	v.j.t.Helper()
	res, err := c.Fn(v.w)
	if err != nil {
		v.j.t.Fatalf("%s: %v", v.name, err)
	}
	return res
}

func (v *roadside) person(name string) *sim.Actor {
	v.j.t.Helper()
	for _, people := range []map[sim.ActorID]*sim.Actor{v.w.Actors, v.w.AwayActors} {
		for _, a := range people {
			if a.DisplayName == name {
				return a
			}
		}
	}
	v.j.t.Fatalf("%s has no %s", v.name, name)
	return nil
}

// roads opens the road with a new session, or shuts it. What is on its way is lost then.
func (j *journeyTest) roads(open bool) {
	j.open = open
	j.session++
	j.letters = nil
	for _, v := range []*roadside{j.salem, j.beverly} {
		v.hearsOfRoad()
	}
}

func (v *roadside) hearsOfRoad() {
	road := sim.VillageRoad{VillageID: v.other.id, Name: v.other.name, Open: v.j.open, Address: "https://" + strings.ToLower(v.other.name) + ".example.com"}
	if v.j.address != "" {
		road.Address = v.j.address
	}
	if v.j.open {
		road.Session = fmt.Sprintf("%016x", v.j.session)
	}
	v.w.SetVillageRoads([]sim.VillageRoad{road}, true)
}

// do runs one of the journey commands and puts what it says on the road.
func (v *roadside) do(c sim.Command) {
	v.j.t.Helper()
	res, err := c.Fn(v.w)
	if err != nil {
		v.j.t.Fatalf("%s: %v", v.name, err)
	}
	v.took(res.(sim.JourneyStep))
	v.j.check()
}

func (v *roadside) took(step sim.JourneyStep) {
	v.wantsSave = v.wantsSave || step.Save
	if step.Dress != nil { // as journeyKeeper does
		err := pg.NewSpritesRepo(v.pool).UpsertRigSprite(v.j.t.Context(), step.Dress.Sprite)
		if err != nil && !v.j.noLooks {
			v.j.t.Fatal(err)
		}
		v.do(sim.GuestDressed(*step.Dress, err == nil && !v.j.noLooks, v.j.now))
	}
	if step.Learn != nil {
		stored := !v.noCatalog
		if stored {
			if err := pg.NewItemKindsRepo(v.pool).LearnItemKinds(v.j.t.Context(), step.Learn.Goods); err != nil {
				v.j.t.Fatal(err)
			}
		}
		if v.diesLearning {
			v.diesLearning = false
			v.crash()
			return
		}
		v.do(sim.GoodsLearned(*step.Learn, stored, v.j.now))
	}
	for _, m := range step.Say {
		body, err := json.Marshal(m.Body)
		if err != nil || m.To != v.other.id {
			v.j.t.Fatalf("%s to %s: %v", v.name, m.To, err)
		}
		v.j.said[m.Kind]++
		v.j.said["a yes"] += strings.Count(m.Body.May, "y")
		if len(m.Body.May) > 1 {
			v.j.said["for several"]++
		}
		if !v.j.open || v.j.lose[m.Kind] {
			continue
		}
		l := letter{v, v.other, m.Kind, body, v.j.session}
		v.j.letters = append(v.j.letters, l)
		if v.j.twice {
			v.j.letters = append(v.j.letters, l)
		}
	}
}

// yesTo is a yes for everybody in a journey_lease.
func yesTo(t *testing.T, m sim.JourneyMessage) []byte {
	t.Helper()
	n := len(m.Body.Trips)
	if m.Kind != "journey_lease" || n == 0 {
		t.Fatalf("no journey_lease: %+v", m)
	}
	yes, err := json.Marshal(sim.JourneyBody{Ask: m.Body.Ask, May: strings.Repeat("y", n), Heard: make([]int64, n)})
	if err != nil {
		t.Fatal(err)
	}
	return yes
}

// deliver gives the first message to its village, unless its road was shut since.
func (j *journeyTest) deliver() {
	j.t.Helper()
	l := j.letters[0]
	j.letters = j.letters[1:]
	if l.session == j.session && j.open && l.kind == sim.VisitDayKind {
		l.to.days.keeper(l.to).take(j.t.Context(), wire.Message{From: l.from.id, Kind: l.kind, Body: l.body})
	} else if l.session == j.session && j.open {
		l.to.do(sim.HearJourney(l.from.id, l.kind, l.body, j.now))
	}
}

func (v *roadside) save() {
	v.j.t.Helper()
	if v.dead {
		return
	}
	v.wantsSave = false
	cp := v.w.BuildCheckpointSnapshot()
	if v.diskFull {
		return
	}
	if err := pg.SaveWorld(v.j.t.Context(), v.repo, cp); err != nil {
		v.j.t.Fatalf("%s cannot save: %v", v.name, err)
	}
	v.do(sim.JourneysSaved(cp, v.j.now))
}

// crash is the death of the engine, and its start from the last save. The road shuts with it.
func (v *roadside) crash() {
	v.j.t.Helper()
	v.dead = false
	v.load()
	v.j.roads(true)
	v.j.check()
}

// backup is a copy of the database as it is now, as pg_dump makes one.
func (v *roadside) backup() string {
	v.closePool()
	return v.j.copyOf(v.db)
}

func (v *roadside) closePool() {
	v.pool.Close()
	v.pool = nil
	defer func() {
		var err error
		if v.pool, err = pgxpool.New(v.j.t.Context(), pgtest.Address(v.j.t, v.db)); err != nil {
			v.j.t.Fatal(err)
		}
		v.repo = pg.NewRepository(v.pool)
	}()
}

// restore stops the engine and starts it again from a backup, after the wait that the rule
// for a restore asks for.
func (v *roadside) restore(backup string, wait time.Duration) {
	v.j.t.Helper()
	v.db = backup
	v.closePool()
	v.j.restored = true
	v.j.roads(false)
	for ; wait > 0; wait -= time.Minute { // the other village lives on
		v.j.now = v.j.now.Add(time.Minute)
		v.other.tick()
	}
	v.load()
	v.j.roads(true)
	v.j.check()
}

func (v *roadside) tick() {
	v.j.t.Helper()
	if !v.dead {
		differs := map[sim.ActorID]bool{}
		v.j.each(func() { differs[v.j.who] = v.j.differs() })
		v.must(sim.SettleRoads(v.j.now))
		v.j.each(func() {
			if differs[v.j.who] && v.j.atHome() == "home" {
				v.j.overdue = true
			}
		})
		v.leaving.step(v)
		v.do(sim.TendJourneys(v.j.now))
		if v.days != nil {
			v.days.keeper(v).tell(v.j.t.Context())
		}
	}
}

// differs reports whether he has other coins in Beverly now than his home knows of. If he
// comes home without a word from there in this moment, what he traded last is lost to him.
func (j *journeyTest) differs() bool {
	if j.who == "" || j.atHome() != "away" {
		return false
	}
	home := j.salem.w.AwayActors[j.who].Away
	guest := j.beverly.w.Actors[j.guest]
	if guest == nil {
		guest = j.beverly.w.AwayActors[j.guest]
	}
	if guest == nil || home.Trip == nil || guest.Guest.Trip != home.Trip.ID {
		return false
	}
	coins := guest.Coins
	if guest.Away != nil {
		coins += guest.Away.Coins
	}
	return coins != home.Coins
}

// dies stops the engine of a village for good, until crash starts it again.
func (v *roadside) dies() {
	v.dead = true
	v.j.roads(false)
}

// settle lets everything happen that needs no time.
func (j *journeyTest) settle() {
	j.t.Helper()
	for range 200 {
		switch {
		case len(j.letters) > 0:
			j.deliver()
		case j.salem.wantsSave:
			j.salem.save()
		case j.beverly.wantsSave:
			j.beverly.save()
		default:
			before := j.session
			j.salem.tick()
			j.beverly.tick()
			if len(j.letters) == 0 && !j.salem.wantsSave && !j.beverly.wantsSave && before == j.session {
				return
			}
		}
	}
	j.t.Fatalf("they never come to an end: %d messages wait", len(j.letters))
}

// pass lets time go by, with a tick of both villages each time.
func (j *journeyTest) pass(d, step time.Duration) {
	j.t.Helper()
	for ; d > 0; d -= step {
		j.now = j.now.Add(step)
		j.settle()
	}
}

// goes sends John Ellis to Beverly.
func (j *journeyTest) goes() {
	j.t.Helper()
	j.salem.must(sim.StartJourney(j.who, j.beverly.id, max(j.nights, 1), 40, []sim.ActorInventoryRow{{ItemKind: string(journeyWare), Quantity: 6}}, j.now))
	j.salem.wantsSave = true
	j.check()
}

// comes sends him, and has him in Beverly at the end.
func (j *journeyTest) comes() {
	j.t.Helper()
	j.goes()
	j.settle()
	j.is("away", "here")
}

// leaves sends him home, and lets no message through yet.
func (j *journeyTest) leaves() {
	j.t.Helper()
	j.beverly.must(sim.GuestLeaves(j.guest, j.now))
	j.beverly.wantsSave = true
}

// buys lets him buy a thing of Beverly's Hannah for 10 coins, without a talk.
func (j *journeyTest) buys() {
	j.t.Helper()
	john, hannah := j.beverly.w.Actors[j.guest], j.beverly.person("Hannah Boggs")
	john.Coins -= 10
	hannah.Coins += 10
	john.Goods.Add("ale", 2)
	john.Goods = john.Goods.WithBought(map[sim.ItemKind]sim.Purchase{"ale": {Seller: "Hannah Boggs", At: j.now.UTC().Truncate(time.Second)}})
}

func (j *journeyTest) atHome() string {
	switch a := j.salem.w.AwayActors[j.who]; {
	case a != nil && j.salem.w.Actors[j.who] != nil:
		return "both"
	case a != nil:
		return "away"
	}
	return "home"
}

func (j *journeyTest) atHost() string {
	here, gone := j.beverly.w.Actors[j.guest], j.beverly.w.AwayActors[j.guest]
	switch {
	case here != nil && gone != nil:
		return "both"
	case here != nil:
		return "here"
	case gone == nil:
		return "unknown"
	}
	if gone.Away.Status == sim.AwayLeft && gone.Away.Settled {
		return "left, settled"
	}
	return string(gone.Away.Status)
}

// check is the rule of it all: nobody is active in two villages. It runs after everything
// that happens.
func (j *journeyTest) check() {
	j.t.Helper()
	if j.salem == nil || j.beverly == nil || j.who == "" {
		return
	}
	j.each(func() {
		if !j.salem.dead && !j.beverly.dead && j.salem.w.Actors[j.who] != nil && j.beverly.w.Actors[j.guest] != nil {
			j.t.Fatalf("%s is active in both villages", j.who)
		}
	})
}

func (j *journeyTest) is(home, host string) {
	j.t.Helper()
	if h, g := j.atHome(), j.atHost(); h != home || g != host {
		j.t.Fatalf("at home he is %q and in Beverly %q, want %q and %q", h, g, home, host)
	}
}

// has compares what he owns, at home and on the road together.
func (j *journeyTest) has(coins int, goods map[sim.ItemKind]int) {
	j.t.Helper()
	a := j.salem.person(johnEllis)
	got, gotGoods := a.Coins, maps.Clone(a.Goods.Counts())
	if a.Away != nil {
		got += a.Away.Coins
		for kind, qty := range a.Away.Pack.Kinds() {
			gotGoods[kind] += qty
		}
	}
	if got != coins || !maps.Equal(gotGoods, goods) {
		j.t.Errorf("he has %d coins and %v, want %d and %v", got, gotGoods, coins, goods)
	}
}

var (
	journeyAll    = map[sim.ItemKind]int{journeyWare: 8, "ale": 5} // what he has at the start, with 60 coins
	journeyBought = map[sim.ItemKind]int{journeyWare: 8, "ale": 7} // after buys, with 50
)

func (j *journeyTest) waiting() string {
	var kinds []string
	for _, l := range j.letters {
		kinds = append(kinds, l.kind)
	}
	slices.Sort(kinds)
	return strings.Join(slices.Compact(kinds), " ")
}

func TestJourneys(t *testing.T) {
	t.Parallel()
	salem, beverly := journeyDatabases(t)
	run := func(name string, f func(*journeyTest)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f(newJourney(t, salem, beverly))
		})
	}
	run("there and back", journeyThereAndBack)
	for _, row := range journeyRows {
		run(row.name, row.do)
	}
	for _, row := range playerRows {
		run("player "+row.name, func(j *journeyTest) {
			j.asPlayer()
			row.do(j)
		})
	}
	for _, row := range visitDayRows {
		run("days "+row.name, func(j *journeyTest) {
			j.withDays()
			row.do(j)
		})
	}
	for _, row := range rowsOfLeaving {
		run("leaving "+row.name, row.do)
	}
	for _, row := range travelRows {
		run("travel "+row.name, row.do)
	}
	for seed := range uint64(journeySeeds) {
		run(fmt.Sprintf("random %d", seed), func(j *journeyTest) { randomJourneys(j, seed) })
	}
}

func journeyThereAndBack(j *journeyTest) {
	t := j.t
	j.comes()
	j.has(60, journeyAll)
	john := j.beverly.w.Actors[j.guest]
	if john.DisplayName != "John Ellis of Salem" || john.Coins != 40 || john.Goods.Row(journeyWare).Bought.Seller != "Hannah Boggs of Salem" {
		t.Errorf("in Beverly he is %q with %d coins and bread of %+v", john.DisplayName, john.Coins, john.Goods.Row(journeyWare).Bought)
	}
	j.buys()
	j.beverly.save()
	j.settle()
	j.has(50, journeyBought) // his home knows it while he is away
	j.leaves()
	j.settle()
	j.is("home", "left, settled")
	j.has(50, journeyBought)
	john = j.salem.w.Actors[j.who]
	if john.Goods.Row("ale").Bought.Seller != "" { // some of the ale is his own
		t.Errorf("the ale is of %+v", john.Goods.Row("ale").Bought)
	}
	if d := john.Pos.Chebyshev(j.salem.w.SignTo(j.beverly.id, john.Pos).Pos.Tile()); d > 2 {
		t.Errorf("he comes in %d tiles from the sign for Beverly", d)
	}
}
