package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestEstateRatePaidFromSQL pins the load rule for actor.estate_rate_paid_*
// (LLM-1016): all three columns set and a positive amount make a record;
// anything else loads as no record rather than a half-built one.
func TestEstateRatePaidFromSQL(t *testing.T) {
	coins, zero, by := 38, 0, "Constable Gideon Marsh"
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	if p := estateRatePaidFromSQL(&coins, &by, &at); p == nil || p.Coins != 38 || p.CollectedBy != by || !p.At.Equal(at) {
		t.Errorf("full row = %+v", p)
	}
	for name, p := range map[string]*sim.EstateRatePaid{
		"all NULL":   estateRatePaidFromSQL(nil, nil, nil),
		"no amount":  estateRatePaidFromSQL(nil, &by, &at),
		"no name":    estateRatePaidFromSQL(&coins, nil, &at),
		"no time":    estateRatePaidFromSQL(&coins, &by, nil),
		"zero coins": estateRatePaidFromSQL(&zero, &by, &at),
	} {
		if p != nil {
			t.Errorf("%s: loaded %+v, want no record", name, p)
		}
	}
}
