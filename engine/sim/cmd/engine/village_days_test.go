package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// orderOfWork notes in which order the host does things.
type orderOfWork struct{ did []string }

func (o *orderOfWork) DayEvents(context.Context, sim.ActorID, time.Time, time.Time) ([]sim.SimDayEvent, error) {
	o.did = append(o.did, "read")
	return nil, nil
}

// The log is read only when the rows that the world has given to it are in the table
// (LLM-1697). If that cannot be known, nothing is told: the day would have a gap for good.
func TestDayKeeper_WaitsForTheLog(t *testing.T) {
	stops := errors.New("the engine stops")
	for name, c := range map[string]struct {
		days    []sim.DayToTell
		written error
		want    []string
	}{
		"a day":            {[]sim.DayToTell{{Names: &sim.ReaderNames{}}}, nil, []string{"written", "read", "send"}},
		"no day":           {nil, nil, nil},
		"the engine stops": {[]sim.DayToTell{{Names: &sim.ReaderNames{}}}, stops, []string{"written"}},
	} {
		t.Run(name, func(t *testing.T) {
			o := &orderOfWork{}
			k := &dayKeeper{
				do:      func(context.Context, func(time.Time) sim.Command) (any, error) { return c.days, nil },
				written: func(context.Context) error { o.did = append(o.did, "written"); return c.written },
				send:    func(string, string, any) error { o.did = append(o.did, "send"); return nil },
				log:     o,
			}
			k.tell(t.Context())
			if !slices.Equal(o.did, c.want) {
				t.Errorf("it did %q, want %q", o.did, c.want)
			}
		})
	}
}
