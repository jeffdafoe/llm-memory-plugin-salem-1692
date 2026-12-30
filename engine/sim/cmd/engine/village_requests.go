package main

import (
	"context"
	"log"
	"reflect"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// village_requests.go — LLM-1638: the admins of this village hear in the game what is new about
// the coordinator. Each of them gets a frame without content, and his page asks again. When this is
// the village on the coordinator's own server, the villages that ask to join make a line on the
// list "For your attention".
//
// It looks at the link from the outside and has no list of its own that could be wrong. So after a
// restart, or a new connection, the line is there again as soon as the coordinator has sent its
// list.

// coordinatorNews tells the world what is new.
type coordinatorNews struct {
	world *sim.World
	link  *villagelink.Link
	// pause is the time between two looks. Each piece of news is a command of the world, and the
	// coordinator could make some all the time.
	pause time.Duration
	// forget is how long the line stays when the connection is gone. A short break is no news.
	forget time.Duration
}

func newCoordinatorNews(world *sim.World, link *villagelink.Link) *coordinatorNews {
	return &coordinatorNews{world: world, link: link, pause: time.Second, forget: 5 * time.Minute}
}

// coordinatorView is all that an admin can read of it (GET /api/village/coordinator), to be
// compared with the last one.
type coordinatorView struct {
	membership       villagelink.Membership
	linked           bool
	problem          string
	refused, message string // of the last failure, without its time
	insane           *wire.Refusal
	requests         []wire.Request
	told             bool
	line             []sim.JoinRequest
	travelers        []sim.BetweenVillages // only while the village leaves
}

// look returns the view without the line, and a channel that is closed at the next change.
func (n *coordinatorNews) look() (coordinatorView, <-chan struct{}) {
	// The status first: whatever changes after it closes the channel, so nothing is missed.
	status, changed := n.link.Status()
	v := coordinatorView{membership: n.link.Membership(), linked: status.Linked, problem: status.Problem, insane: status.Insane}
	v.requests, v.told = n.link.Requests()
	if f := status.LastFailure; f != nil {
		v.refused, v.message = f.Refused, f.Message
	}
	if v.membership.State == villagelink.Leaving {
		v.travelers = n.world.BetweenVillagesNow()
	}
	return v, changed
}

// waiting is the requests that the admins should answer. One whose connection the owner has ended
// before is in the list only, or it could nag.
func waiting(requests []wire.Request) (line []sim.JoinRequest) {
	for _, r := range requests {
		if r.Known != wire.KnownRevoked {
			line = append(line, sim.JoinRequest{Code: r.Code, Name: r.Name, Since: r.Since})
		}
	}
	return line
}

// run tells the news until ctx ends.
func (n *coordinatorNews) run(ctx context.Context) {
	last, _ := n.look()
	last.told, last.requests = false, nil // the first list is news, also when it came before this
	var (
		line []sim.JoinRequest
		from string    // the coordinator that the line is from
		gone time.Time // since when nobody can say whether the line is still right, or zero
	)
	for ctx.Err() == nil {
		now := time.Now()
		view, changed := n.look()
		var forget <-chan time.Time // nil: never
		switch {
		case view.told:
			line, from, gone = waiting(view.requests), view.membership.Address, time.Time{}
		case !n.link.InUse() || view.membership.State == villagelink.Leaving || view.membership.Address != from:
			// It has left, or is about to, or its connection was ended.
			line = nil
		case len(line) > 0:
			if gone.IsZero() {
				gone = now
			}
			if left := n.forget - now.Sub(gone); left > 0 {
				forget = time.After(left)
			} else {
				line = nil
			}
		}
		view.line = line
		if !reflect.DeepEqual(view, last) {
			if _, err := n.world.SendContext(ctx, sim.CoordinatorNews(line, now.UTC())); err != nil {
				if ctx.Err() == nil {
					log.Printf("village requests: the world has not taken the news about the coordinator: %v", err)
				}
				return
			}
			last = view
		}
		var look <-chan time.Time
		if view.membership.State == villagelink.Leaving { // the link does not tell who has got home
			look = time.After(sim.JourneyTick)
		}
		select {
		case <-ctx.Done():
		case <-changed:
		case <-forget:
		case <-look:
		}
		select {
		case <-ctx.Done():
		case <-time.After(n.pause):
		}
	}
}
