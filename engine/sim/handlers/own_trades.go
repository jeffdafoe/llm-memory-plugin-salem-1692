package handlers

import (
	"context"
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// own_trades.go — a villager's own trades with somebody who is named to him and is not
// there (LLM-1601). Which turns have it: perception/own_trades.go.
//
// The rows come from the durable action log, as in the court (sim/court_dealings.go):
// the ledgers in memory are empty after an engine restart, and Salem restarts often. The
// harness runs off the world goroutine, so the read holds up nobody but this villager.

// ownTradesTimeout bounds the read. It goes through an index and takes milliseconds.
const ownTradesTimeout = time.Second

// OwnTradesReader reads a villager's own `paid` and `settled` rows in [start, end),
// oldest first. *pg.ActionLogRepo is the one in use.
type OwnTradesReader interface {
	LoadOwnTrades(ctx context.Context, villager sim.ActorID, start, end time.Time) ([]sim.CourtRecordRow, error)
}

// ownTradesFor returns the actor's trades with those just named to him. When the read
// fails he goes without, as on every turn before LLM-1601.
func (h *Harness) ownTradesFor(ctx context.Context, snap *sim.Snapshot, actorID sim.ActorID, payload perception.Payload) []sim.CourtDealings {
	if h.ownTrades == nil || len(payload.NamedAbsent) == 0 {
		return nil
	}
	loc, now := snap.VillageLocation, snap.PublishedAt
	if loc == nil {
		loc = time.UTC
	}
	ctx, cancel := context.WithTimeout(ctx, ownTradesTimeout)
	defer cancel()
	rows, err := h.ownTrades.LoadOwnTrades(ctx, actorID, sim.CourtDealingsSince(now, loc), now)
	if err != nil {
		log.Printf("handlers: own trades of actor %q: %v", actorID, err)
		return nil
	}
	return sim.OwnTradesFrom(rows, payload.NamedAbsent, snap.ItemKinds, loc, now)
}
