package coordinator

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// umbilical_watch.go — the routes that show what the villages do (LLM-1604): who travels,
// the last messages, what happened, and the numbers of each day.

func (u *umbilical) watchRoutes() []route {
	return []route{
		{"GET", "/api/travelers", "Who is traveling now. It asks all connected villages, so it can take 5 seconds. For each journey: state (there: both villages know of it; on_the_way: only the home; only_host: only the other one; conflict: they name two different people; unknown: one of the two cannot be asked), fault (they have not agreed for 5 minutes), message, name, player, from, to, since. At most 1000 of them, the faults first; all is how many there are, and faults how many of these are faults. villages has what each said last and when, or the problem.", u.travelers},
		{"GET", "/api/messages", "The last messages of a road, at most 300, the newest first, since the last start of the service: at, from, to, kind, bytes, id and became (waiting, delivered to the connection of the receiver, impassable, busy, dropped). Query: a, b (the villages), limit (optional, 100), text=true (optional, with the texts that were kept).", u.messages},
		{"POST", "/api/messages/texts", "Keep the full text of the messages of one road from now on, in memory only, for an hour or until on is false. This is what other people's villagers and players say: only to find a fault. The history says who did it. Body: a, b, on.", u.keepTexts},
		{"GET", "/api/events", "What happened in the last 30 days, the newest first: when a village was connected, disconnected, refused, insane (its roads are impassable) or sane again, a road_open or road_shut, a village that makes_coins (/api/balance), and the service started. The same thing again within 10 minutes is one entry, with times and last_at. Up to 100 entries. Query: village (optional), before (optional, the next of the answer before).", u.events},
		{"GET", "/api/daily", "The numbers of each day (in UTC) for each village and road, today first. Query: days (optional, 30, at most 400).", u.daily},
		{"GET", "/api/balance", "What travelers carried into each village and out of it in the last 30 days: trips, coins_in, coins_out, goods_in, goods_out (pieces of any kind). coins_missing is how many more coins came out than went in, added up over those neighbors who say that, and warning, a sentence to show, is there when that is too many. All of it is what the neighbors say, never the village itself: by has each of them. A neighbor can lie, and honest trade also moves coins. limits: warn and shut, 0 is never.", u.balance},
	}
}

func badRequest(w http.ResponseWriter, message string) {
	(&problem{http.StatusBadRequest, "bad_request", message}).send(w)
}

func refusedRequest(w http.ResponseWriter, message string) {
	(&problem{http.StatusConflict, "refused", message}).send(w)
}

// number reads a number of the query, between 1 and most.
func number(r *http.Request, name string, otherwise, most int) (int, bool) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return otherwise, true
	}
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= 1 && n <= most
}

type travelsView struct {
	Name string `json:"name"`
	// AsOf is when it said something last. Zero: never since the start of the service.
	AsOf time.Time `json:"as_of,omitzero"`
	// Problem is why that is all, or "".
	Problem string `json:"problem,omitempty"`
	Away    int    `json:"away"`
	Guests  int    `json:"guests"`
}

func (u *umbilical) travelers(w http.ResponseWriter, r *http.Request, _ *Store) {
	h := u.hub
	// A long answer comes in pieces. Whoever looks does not wait for all of them, and sees what
	// the village said the last time.
	ctx, cancel := context.WithTimeout(r.Context(), h.limits.answer+time.Second)
	h.askAll(ctx, askTravelers)
	cancel()
	villages := []travelsView{}
	h.mu.Lock()
	journeys := h.journeys()
	for _, v := range h.villages {
		t := &v.travels
		villages = append(villages, travelsView{Name: v.Name, AsOf: t.at, Problem: h.notAsked(v), Away: len(t.away), Guests: len(t.guests)})
	}
	h.mu.Unlock()
	slices.SortFunc(villages, func(a, b travelsView) int { return strings.Compare(a.Name, b.Name) })
	all, faults := len(journeys), 0
	for _, j := range journeys {
		if j.Fault {
			faults++
		}
	}
	answer(w, http.StatusOK, map[string]any{"journeys": journeys[:min(all, shownJourneys)], "all": all, "faults": faults, "villages": villages})
}

const noRoad = "there is no road between two villages with these names"

func (u *umbilical) messages(w http.ResponseWriter, r *http.Request, _ *Store) {
	limit, ok := number(r, "limit", 100, keptMessages)
	if !ok {
		badRequest(w, "limit is not a number from 1 to 300")
		return
	}
	query := r.URL.Query()
	h := u.hub
	h.mu.Lock()
	road := h.roadBetween(query.Get("a"), query.Get("b"))
	if road == nil {
		h.mu.Unlock()
		refusedRequest(w, noRoad)
		return
	}
	list := h.lastMessages(road, limit, query.Get("text") == "true")
	result := map[string]any{"messages": list}
	if h.texts.road == road {
		result["texts_until"] = h.texts.until.UTC()
	}
	h.mu.Unlock()
	answer(w, http.StatusOK, result)
}

func (u *umbilical) keepTexts(w http.ResponseWriter, r *http.Request, s *Store) {
	b, p := readBody[struct {
		A  string `json:"a"`
		B  string `json:"b"`
		On *bool  `json:"on"`
	}](w, r)
	if p != nil {
		p.send(w)
		return
	}
	if b.On == nil {
		badRequest(w, "on must be true or false")
		return
	}
	h := u.hub
	h.mu.Lock()
	road, name := h.roadBetween(b.A, b.B), ""
	if road != nil {
		h.texts.asked++
		name = road.a.Name + " - " + road.b.Name
		if !*b.On && h.texts.road == road {
			h.endTexts(true)
		}
	}
	asked := h.texts.asked
	h.mu.Unlock()
	if road == nil {
		refusedRequest(w, noRoad)
		return
	}
	action := "keep no texts"
	if *b.On {
		action = "keep the texts of messages for an hour"
	}
	ctx, cancel := context.WithTimeout(r.Context(), readWait)
	defer cancel()
	err := s.Note(ctx, action, name)
	if err != nil {
		log.Printf("coordinator: write into the history that %s wants to %s: %v", s.by.Name, action, err)
	}
	if !*b.On { // which is done, also when nobody could write it down
		answer(w, http.StatusOK, map[string]any{"on": false})
		return
	}
	if err != nil {
		(&problem{http.StatusServiceUnavailable, "unavailable", "The database does not answer, so nobody could write down who asked for the texts. They are not kept"}).send(w)
		return
	}
	h.mu.Lock()
	if h.texts.asked != asked || h.roadBetween(b.A, b.B) != road {
		h.mu.Unlock()
		refusedRequest(w, "meanwhile somebody else has switched the texts on or off, or the road was taken away")
		return
	}
	until := h.keepTexts(road)
	h.mu.Unlock()
	answer(w, http.StatusOK, map[string]any{"on": true, "until": until.UTC()})
}

// fresh writes what still waits in memory, so that the answer has it. If that does not work
// the answer has less, and says when it was written last.
func (u *umbilical) fresh(ctx context.Context, s *Store) (written time.Time) {
	_ = u.hub.writeDiary(ctx, s.pool)
	u.hub.mu.Lock()
	defer u.hub.mu.Unlock()
	return u.hub.diary.written.UTC()
}

// stored answers with what the database has.
func (u *umbilical) stored(w http.ResponseWriter, r *http.Request, s *Store, what string, read func(ctx context.Context) (map[string]any, error)) {
	written := u.fresh(r.Context(), s)
	ctx, cancel := context.WithTimeout(r.Context(), readWait)
	defer cancel()
	result, err := read(ctx)
	var no *RefusedError
	switch {
	case errors.As(err, &no):
		badRequest(w, no.Error())
	case err != nil:
		log.Printf("coordinator: read %s: %v", what, err)
		noDatabase.send(w)
	default:
		if !written.IsZero() {
			result["written"] = written
		}
		answer(w, http.StatusOK, result)
	}
}

func (u *umbilical) events(w http.ResponseWriter, r *http.Request, s *Store) {
	query := r.URL.Query()
	u.stored(w, r, s, "the events", func(ctx context.Context) (map[string]any, error) {
		events, next, err := s.Events(ctx, query.Get("village"), query.Get("before"))
		return map[string]any{"events": events, "next": next}, err
	})
}

// balance is made from memory, as the overview.
func (u *umbilical) balance(w http.ResponseWriter, _ *http.Request, _ *Store) {
	h := u.hub
	h.mu.Lock()
	villages, limits := inOrder(h.balances()), h.coinLimits
	h.mu.Unlock()
	answer(w, http.StatusOK, map[string]any{"days": balanceDays, "limits": limits, "villages": villages})
}

func (u *umbilical) daily(w http.ResponseWriter, r *http.Request, s *Store) {
	days, ok := number(r, "days", 30, dailyDays)
	if !ok {
		badRequest(w, "days is not a number from 1 to 400")
		return
	}
	u.stored(w, r, s, "the daily numbers", func(ctx context.Context) (map[string]any, error) {
		list, err := s.Daily(ctx, days)
		return map[string]any{"days": list}, err
	})
}
