package court

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// keep.go — LLM-1507, the time between two of his calls. The model provider has what he
// has read of a session in its cache, and forgets it five minutes after the last request
// that used it. Then his next call pays the full price for all of it again: 1.7 dollars on
// a day with a long record. But he reads half an hour before the court sits, a second
// matter waits until the first one is finished, and a question in the room can take
// minutes. So while a session waits, a small request goes out now and then that uses the
// cached prompt and asks for no answer. It costs 4 cents in the dollar of a new reading.
//
// At the worst it costs as much as one more reading: it is sent only while the cache must
// still be there, not more often than a new reading is worth, and if one finds the cache
// gone all the same, it was the last one of the session.

const (
	// keepEvery is how long a cached prompt is left alone. The provider counts its five
	// minutes from the start of a request, and so does cachedPrompt.
	keepEvery = 4 * time.Minute
	// keepUntil is the age at which the cache could be gone when a request arrives. After it
	// none is sent: it would pay the full price itself, and he may not need it any more.
	keepUntil = 4*time.Minute + 45*time.Second
	// keepCheck is how often the sessions are looked at, and so how soon a request that
	// failed is sent again.
	keepCheck = 10 * time.Second
	// keepTimeout bounds one request: his own next call waits for it. keepSend is the part
	// of it in which memory-api may still send the request on. So when the engine stops
	// waiting, none can go out any more beside his own call.
	keepTimeout = 20 * time.Second
	keepSend    = 10 * time.Second
	// maxKeeps is how many are sent in one wait. On his model, 25 of them cost as much as
	// reading all of it anew.
	maxKeeps = 20
)

// cachedPrompt is what the model provider still has of one session.
type cachedPrompt struct {
	// of is the case, for the log. On the open floor session.info gets another one, and
	// that belongs to the court's goroutine.
	of sim.CourtCaseID
	// mu is held during a model call of the session, his own or one that keeps the cache.
	// Two at once could both write to the cache, and both would be paid.
	mu sync.Mutex
	// used is when the last request that used the cache was started. Zero: nothing is known
	// to be cached.
	used time.Time
	// keeps counts the requests that kept it since his last call.
	keeps int
	// off: it cannot be kept, for the rest of the session.
	off bool
}

// use makes one of his own calls. It waits for a request that is keeping the cache.
func (c *cachedPrompt) use(now func() time.Time, call func() (llm.Response, error)) (llm.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	start := now()
	resp, err := call()
	c.used, c.keeps = start, 0
	if err != nil {
		c.used = time.Time{}
	}
	return resp, err
}

// keepCached has the cached prompt of a session kept from now on, and letGoCached ends that.
func (r *Runner) keepCached(s *session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept = append(r.kept, s)
}

func (r *Runner) letGoCached(s *session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept = slices.DeleteFunc(r.kept, func(k *session) bool { return k == s })
}

// keepLoop looks after the sessions of one live court until ctx ends. It has a goroutine of
// its own, because the court's is busy with the wait itself.
func (r *Runner) keepLoop(ctx context.Context) {
	ticker := time.NewTicker(keepCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.keepCaches(ctx)
		}
	}
}

// keepCaches keeps the cached prompt of each session for which it is time.
func (r *Runner) keepCaches(ctx context.Context) {
	keeper, ok := r.client.(llm.CacheKeeper)
	if !ok {
		return
	}
	r.mu.Lock()
	sessions := slices.Clone(r.kept)
	r.mu.Unlock()
	// All at once: a slow answer for one session must not make it too late for the next.
	var all sync.WaitGroup
	for _, s := range sessions {
		all.Go(func() { s.keepCache(ctx, keeper) })
	}
	all.Wait()
}

// keepCache sends one request that keeps the session's cached prompt, if it is time for it.
func (s *session) keepCache(ctx context.Context, keeper llm.CacheKeeper) {
	c := &s.cached
	// A call of his is running. That one uses the cache.
	if !c.mu.TryLock() {
		return
	}
	defer c.mu.Unlock()
	start := s.r.time()
	age := start.Sub(c.used)
	if c.off || c.used.IsZero() || age < keepEvery || age >= keepUntil || c.keeps >= maxKeeps {
		return
	}
	asking, cancel := context.WithTimeout(ctx, keepTimeout)
	defer cancel()
	kept, err := keeper.KeepCache(asking, s.request(), min(keepSend, keepUntil-age))
	if ctx.Err() != nil {
		return // the court is over
	}
	switch {
	case err != nil:
		var failed *llm.Error
		if errors.As(err, &failed) {
			switch failed.Class {
			case llm.ErrorMalformed, llm.ErrorBudgetExceeded:
				// memory-api does not know the request, or his budget is spent.
				c.off = true
			}
		}
		log.Printf("court: %s: what he has read is not kept in the cache: %v", c.of, err)
	case !kept.Kept:
		c.off = true
		log.Printf("court: %s: what he has read cannot be kept in the cache: %s (%.0f tokens read, %.0f written)", c.of, kept.Reason, kept.ReadTokens, kept.WrittenTokens)
	default:
		c.used = start
		c.keeps++
		if c.keeps == maxKeeps {
			log.Printf("court: %s: what he has read is kept in the cache no longer, after %d times", c.of, c.keeps)
		}
	}
}
