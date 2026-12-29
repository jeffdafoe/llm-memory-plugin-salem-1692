package httpapi

import (
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// An operator edits an item or a setting while a player's client polls pc/me (LLM-1627).
// The handler must take the catalog and the setting from the published snapshot: a read of
// the live world field races the edit on the world goroutine. Only -race can see that, so
// without it this test checks no more than that pc/me answers during the edits.
//
// It does not depend on timing: no reader stops before enough edits were made, and the
// edits go on until every reader has stopped (same shape as TestAssetEditsWhileRequestsRead).
func TestPCMeWhileOperatorEdits(t *testing.T) {
	const readers, readsEach, minEdits = 2, 25, 25
	for _, tc := range []struct {
		name string
		edit func(n int) sim.Command
	}{
		{"item kind", func(n int) sim.Command {
			return sim.SetItemKind(sim.ItemKindDef{Name: "bread", DisplayLabel: "Bread " + strconv.Itoa(n), Category: sim.ItemCategoryFood})
		}},
		{"item satisfaction", func(n int) sim.Command {
			return sim.SetItemSatisfaction("bread", "hunger", n%5+1)
		}},
		{"presence setting", func(n int) sim.Command {
			return sim.Command{Fn: func(world *sim.World) (any, error) {
				return sim.ApplySetting(&world.Settings, "pc_presence_stale_seconds", strconv.Itoa(n%60+40))
			}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := pcMeWorld(t, 2)
			srv := NewServer(w, okAuth{})
			var done sync.WaitGroup
			var reading, edits atomic.Int32
			reading.Store(readers)
			for range readers {
				done.Go(func() {
					defer reading.Add(-1)
					for i := 0; i < readsEach || edits.Load() < minEdits; i++ {
						// Not pcMe: it ends the test with Fatal, which only the test's own goroutine may do.
						if rec := post(t, srv, "/api/village/pc/me", ""); rec.Code != http.StatusOK {
							t.Errorf("pc/me = %d %s", rec.Code, rec.Body)
							return
						}
					}
				})
			}
			// Also when an edit ends the test with Fatal: let the readers go, and wait for them.
			defer func() {
				edits.Store(minEdits)
				done.Wait()
			}()
			for n := 0; reading.Load() > 0; n++ {
				if _, err := w.Send(tc.edit(n)); err != nil {
					t.Fatalf("edit %d: %v", n, err)
				}
				edits.Add(1)
			}
		})
	}
}
