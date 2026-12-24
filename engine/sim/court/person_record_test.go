package court

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// person_record_test.go — read_record of one villager has what others handed over to them
// (LLM-1513).

// saleRecords is a buyer's record: a payment and its handover, after some lines of speech.
type saleRecords struct {
	longRecords
	seller, askedName string
}

func (r *saleRecords) LoadPersonEvents(_ context.Context, _ sim.ActorID, name string, start, _ time.Time) ([]sim.SimDayEvent, error) {
	r.askedName = name
	at := start.Add(20 * time.Hour)
	return append(r.events(start),
		sim.SimDayEvent{At: at, Kind: sim.ActionTypePaid, Speaker: name, Payload: map[string]any{"recipient": r.seller, "amount": float64(10), "for": "2x salt", "ledger_id": float64(1)}},
		sim.SimDayEvent{At: at, Kind: sim.ActionTypeDelivered, Speaker: r.seller, Payload: map[string]any{"recipient": name, "item": "salt", "qty": float64(2)}},
	), nil
}

// The payment and the handover of one sale are two lines, and each says who did what. They
// are on the last part of a record that is cut, each of them once.
func TestReadRecord_ABuyersRecordHasTheHandover(t *testing.T) {
	for _, c := range []struct {
		seller string
		speech int
		parts  int
	}{
		{"Lewis Walker", 0, 1},
		{"Asa Larkin the salt-peddler", 0, 1},
		{"Lewis Walker", maxRecordLines - 1, 2}, // the cut is between the two lines
	} {
		t.Run(fmt.Sprintf("%s, %d parts", c.seller, c.parts), func(t *testing.T) {
			records := &saleRecords{longRecords: longRecords{lines: c.speech, width: 5}, seller: c.seller}
			s, ctx := longSession(t, records)
			var all strings.Builder
			for part := range c.parts {
				all.WriteString(s.readRecord(ctx, "josiah thorne", "", "2026-12-22", "2026-12-22", everything, part+1) + "\n")
			}
			if records.askedName != "Josiah Thorne" {
				t.Errorf("asked for the rows that name %q", records.askedName)
			}
			paid := "Josiah Thorne paid " + c.seller + " 10 coins for "
			handed := c.seller + " handed over "
			got := all.String()
			if strings.Count(got, paid) != 1 || strings.Count(got, handed) != 1 || strings.Index(got, paid) > strings.Index(got, handed) {
				t.Errorf("want one line %q and after it one line %q:\n%s", paid, handed, got[max(0, len(got)-600):])
			}
			if !strings.Contains(got, " to Josiah Thorne\n") {
				t.Errorf("the handover does not say to whom:\n%s", got[max(0, len(got)-600):])
			}
		})
	}
}

func TestReadRecordSaysThatHandoversByOthersAreInIt(t *testing.T) {
	for _, spec := range toolSpecs {
		if spec.Name != "read_record" {
			continue
		}
		for _, want := range []string{"what others handed over, gave, paid or paid back to them", "Each line begins with the one who did it", "a payment alone does not show that nothing came"} {
			if !strings.Contains(spec.Description, want) {
				t.Errorf("the description lacks %q", want)
			}
		}
	}
}
