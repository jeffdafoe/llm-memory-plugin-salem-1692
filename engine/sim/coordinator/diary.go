package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// diary.go — what happened, and the numbers of each day (LLM-1604). It is what somebody
// looks at who asks why a village was not there last night.
//
// This is not history.go, which says who changed something, and is written in the
// transaction of that change. Here things happen by themselves, up to one for each message.
// So they are collected in memory, and written together: once a minute, when somebody reads
// them, and at the stop. A crash loses a minute at most. A database that is slow, full or
// gone holds nobody up: all of it waits in memory, and the next minute tries again.
//
// Each row is written with its whole value and never as a difference, under a key that was
// chosen here. So it does not matter if the same row is written twice. That happens when a
// commit gets no answer, and nobody knows if it was done. A write that was given up can also
// be worked on by PostgreSQL after the next one, so a row is never replaced by an older one.
//
// Nothing here writes a stamp (stamp.go): a crash at the wrong moment would make the keys of
// all villages invalid, for a number.

const diarySchema = `
CREATE TABLE IF NOT EXISTS event ( -- what happened
	id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	at      timestamptz NOT NULL, -- the first time
	last_at timestamptz NOT NULL,
	times   bigint NOT NULL,
	what    text NOT NULL,
	village text NOT NULL, -- "" for the service, and for a login without a valid key
	other   text NOT NULL, -- the other end of a road, or ""
	reason  text NOT NULL,
	message text NOT NULL,
	UNIQUE (at, what, village, other, reason)
);
CREATE INDEX IF NOT EXISTS event_last_at ON event (last_at, id);
CREATE TABLE IF NOT EXISTS daily ( -- one row for each run of the service on that day
	day     date NOT NULL, -- in UTC
	run     text NOT NULL,
	a       text NOT NULL, -- a village, or one end of a road
	b       text NOT NULL, -- "", or the other end
	numbers jsonb NOT NULL,
	version bigint NOT NULL, -- which write of this run it is from
	PRIMARY KEY (day, run, a, b)
);`

const (
	eventDays = 30
	dailyDays = 400 // so that one can look at the same month of last year
	// foldWithin: the same thing that happens again so soon after the last time is counted in
	// the same row. A refused village tries again after 5 minutes at most, so a week of that
	// is one row.
	foldWithin = 10 * time.Minute
	// maxUnwritten is how many events wait in memory for a database that does not take them.
	maxUnwritten = 2000
)

// What can happen.
const (
	eventStarted      = "started" // the service
	eventConnected    = "connected"
	eventDisconnected = "disconnected"
	eventRefused      = "refused"
	eventInsane       = "insane" // connected, and its roads are impassable
	eventSane         = "sane"
	eventRoadOpen     = "road_open"
	eventRoadShut     = "road_shut"
	eventMakesCoins   = "makes_coins" // more came out of a village than the limit (balance.go)
	eventAsked        = "asked"       // villages ask to join. Without their names, or strangers could fill the table
)

// The numbers of a day. A new one is one more name here. Those that begin with "most_" are
// the largest of the day, all others are sums.
const (
	// of a village
	numConnected   = "connected_seconds"
	numInsane      = "insane_seconds" // a part of connected_seconds
	numConnections = "connections"
	numBreaks      = "breaks" // connections that ended, but not because the service stopped
	numRefusals    = "refusals"
	numSent        = "sent"
	numSentBytes   = "sent_bytes"
	numImpassable  = "impassable" // messages that were refused because of the road
	numSlowed      = "slowed"     // it sent more than its rate
	numMostAway    = "most_away"
	// and, with "villagers" or "players" behind them:
	numJourneysStarted = "journeys_started_"
	numJourneysEnded   = "journeys_ended_"
	// A village cannot tell these two for villagers and players apart.
	numJourneysRefused = "journeys_refused"
	numJourneysOverdue = "journeys_overdue" // over without a word from the other village
	// numMostUncounted is how many journeys were not counted at once, because the village told
	// of too many (balance.go).
	numMostUncounted = "most_trips_uncounted"
	// of the home village, whose villager thinks at home while he is away (minds.go)
	numMindCalls   = "mind_calls"
	numMindAnswers = "mind_answers"
	numMindMs      = "mind_ms" // of all answers together
	numMostMindMs  = "most_mind_ms"
	// of a road
	numOpen     = "open_seconds"
	numShut     = "impassable_seconds"
	numOpenings = "openings"
	numMessages = "messages"
	numBytes    = "bytes"
	numDropped  = "dropped" // taken, and lost with the road or the connection
	// of both
	numBusy = "busy" // messages that were refused because too much waited
)

// Event is one thing that happened, or happened several times in a row.
type Event struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	LastAt  time.Time `json:"last_at"`
	Times   int64     `json:"times"`
	What    string    `json:"what"`
	Village string    `json:"village,omitempty"`
	Other   string    `json:"other,omitempty"`
	Reason  string    `json:"reason,omitempty"` // a word of package wire
	Message string    `json:"message,omitempty"`
}

type eventKey struct{ what, village, other, reason string }

type numbers map[string]float64

// add adds other numbers of the same day.
func (n numbers) add(more numbers) {
	for name, value := range more {
		if strings.HasPrefix(name, "most_") {
			n[name] = max(n[name], value)
		} else {
			n[name] += value
		}
	}
}

func (n numbers) round() {
	for name, value := range n {
		n[name] = math.Round(value)
	}
}

type dayKey struct{ day, a, b string }

// diary is the part in memory. It is under the hub's lock, but for writing.
type diary struct {
	run string // of this start of the service
	now func() time.Time

	last      map[eventKey]*Event // the newest one of each kind
	unwritten []*Event

	days   map[dayKey]numbers
	passed time.Time // until when the lengths of time are counted

	version int64     // of the last write that was tried
	written time.Time // the last good write
	failing bool      // the last write failed, and the log says so
	losing  bool      // events are lost, and the log says so
	lost    int       // how many, since the start

	// writing has room for one value: who puts it in may write, and takes it out after. A
	// channel and not a lock, because one can stop waiting for it.
	writing chan struct{}
}

func newDiary() diary {
	return diary{run: wire.Random(8), now: time.Now, last: map[eventKey]*Event{}, days: map[dayKey]numbers{}, writing: make(chan struct{}, 1)}
}

func dayOf(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// happened writes an event down.
func (d *diary) happened(what, village, other, reason, message string) {
	// PostgreSQL refuses a text with these, and a part of the message can be from a village.
	// One such row would stop all that is written after it.
	message = strings.ReplaceAll(strings.ToValidUTF8(message, "?"), "\x00", "?")
	now := d.now().UTC().Truncate(time.Microsecond) // as PostgreSQL keeps it
	key := eventKey{what, village, other, reason}
	e := d.last[key]
	if e == nil || now.Sub(e.LastAt) > foldWithin {
		e = &Event{At: now, What: what, Village: village, Other: other, Reason: reason}
		d.last[key] = e
	}
	e.LastAt, e.Message = now, message
	e.Times++
	if slices.Contains(d.unwritten, e) {
		return
	}
	if len(d.unwritten) >= maxUnwritten {
		if !d.losing {
			d.losing = true
			log.Printf("coordinator: too many events wait for the database, the oldest are lost")
		}
		d.lost++
		d.unwritten = slices.Delete(d.unwritten, 0, 1)
	}
	d.unwritten = append(d.unwritten, e)
}

func (d *diary) of(day, a, b string) numbers {
	key := dayKey{day, a, b}
	if d.days[key] == nil {
		d.days[key] = numbers{}
	}
	return d.days[key]
}

// count adds to a number of a village, today.
func (d *diary) count(v *village, name string, n int) {
	d.of(dayOf(d.now()), v.Name, "")[name] += float64(n)
}

// countRoad adds to a number of a road, today.
func (d *diary) countRoad(r *road, name string, n int) {
	d.of(dayOf(d.now()), r.a.Name, r.b.Name)[name] += float64(n)
}

// pass adds the time since the last call to how long the villages were connected and the
// roads open. So it must run before each change of these, and before each write.
func (h *hub) pass() {
	d := &h.diary
	from, now := d.passed, d.now()
	d.passed = now
	// The difference of two times of one run comes from a steady clock, also when somebody
	// sets the clock of the server.
	length := now.Sub(from)
	if from.IsZero() || length <= 0 {
		return
	}
	today := time.Duration(0)
	if dayOf(from) == dayOf(now) {
		today = length
	} else {
		midnight := now.UTC().Truncate(24 * time.Hour)
		today = min(length, now.Sub(midnight))
	}
	for _, part := range []struct {
		day    string
		length time.Duration
	}{{dayOf(from), length - today}, {dayOf(now), today}} {
		if part.length <= 0 {
			continue
		}
		seconds := part.length.Seconds()
		for _, v := range h.villages {
			if v.link != nil {
				d.of(part.day, v.Name, "")[numConnected] += seconds
				if v.link.insane != nil {
					d.of(part.day, v.Name, "")[numInsane] += seconds
				}
			}
		}
		for _, r := range h.roads {
			name := numShut
			if r.session != "" {
				name = numOpen
			}
			d.of(part.day, r.a.Name, r.b.Name)[name] += seconds
		}
	}
}

// writeDiary writes all that waits. When it fails, all of it still waits.
func (h *hub) writeDiary(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, h.limits.diary)
	defer cancel()
	d := &h.diary
	select {
	case d.writing <- struct{}{}:
		defer func() { <-d.writing }()
	case <-ctx.Done():
		return ctx.Err()
	}

	// A copy, because the lock is not held while the database is written.
	h.mu.Lock()
	h.pass()
	events := slices.Clone(d.unwritten)
	batch := &pgx.Batch{} // all statements go to the database together
	seen := map[*Event]int64{}
	for _, e := range events {
		seen[e] = e.Times
		batch.Queue(`INSERT INTO event (at, last_at, times, what, village, other, reason, message) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (at, what, village, other, reason) DO UPDATE SET last_at = EXCLUDED.last_at, times = EXCLUDED.times, message = EXCLUDED.message
			WHERE event.times <= EXCLUDED.times`,
			e.At, e.LastAt, e.Times, e.What, e.Village, e.Other, e.Reason, e.Message)
	}
	d.version++
	for key, n := range d.days {
		batch.Queue(`INSERT INTO daily (day, run, a, b, numbers, version) VALUES ($1::text::date, $2, $3, $4, $5, $6)
			ON CONFLICT (day, run, a, b) DO UPDATE SET numbers = EXCLUDED.numbers, version = EXCLUDED.version
			WHERE daily.version < EXCLUDED.version`, key.day, d.run, key.a, key.b, maps.Clone(n), d.version)
	}
	h.queueLastRuns(batch)
	balancesWritten := h.queueBalances(batch)
	today := d.now()
	h.mu.Unlock()
	batch.Queue(`DELETE FROM event WHERE last_at < now() - make_interval(days => $1)`, eventDays)
	batch.Queue(`DELETE FROM daily WHERE day < (now() AT TIME ZONE 'UTC')::date - $1::int`, dailyDays)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return tx.SendBatch(ctx, batch).Close() })

	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		if !d.failing {
			d.failing = true
			log.Printf("coordinator: the events and the daily numbers cannot be written, and wait in memory: %v", err)
		}
		return err
	}
	if d.failing {
		d.failing = false
		log.Printf("coordinator: the events and the daily numbers are written again")
	}
	d.written, d.losing = today, false
	balancesWritten()
	d.unwritten = slices.DeleteFunc(d.unwritten, func(e *Event) bool {
		times, was := seen[e]
		return was && times == e.Times // or it has happened again since
	})
	for key, e := range d.last {
		if today.Sub(e.LastAt) > foldWithin && !slices.Contains(d.unwritten, e) {
			delete(d.last, key)
		}
	}
	// The rows of yesterday stay for one day more. If somebody sets the clock back over
	// midnight, they go on, and do not start again from zero.
	yesterday := dayOf(today.Add(-24 * time.Hour))
	for key := range d.days {
		if key.day < yesterday {
			delete(d.days, key)
		}
	}
	return nil
}

// eventsPage is how many events one answer has.
const eventsPage = 100

// Events returns the last events, the newest first, from before the place where another
// answer ended ("" for the first one), and the place where this one ends, or "" if there
// are no more. With a village it has only those of this village and its roads.
func (s *Store) Events(ctx context.Context, village, before string) (events []Event, next string, err error) {
	at, id := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), int64(0)
	if before != "" {
		if at, id, err = parsePlace(before); err != nil {
			return nil, "", err
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT id, at, last_at, times, what, village, other, reason, message FROM event
		WHERE (last_at, id) < ($1, $2) AND ($3 = '' OR lower(village) = lower($3) OR lower(other) = lower($3))
		ORDER BY last_at DESC, id DESC LIMIT $4`, at, id, village, eventsPage+1)
	if err != nil {
		return nil, "", err
	}
	if events, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Event]); err != nil {
		return nil, "", err
	}
	if len(events) > eventsPage {
		events = events[:eventsPage]
		last := events[eventsPage-1]
		next = fmt.Sprintf("%d-%d", last.LastAt.UnixMicro(), last.ID)
	}
	return events, next, nil
}

// parsePlace reads a place in the list of events: the last_at in microseconds and the id.
func parsePlace(text string) (time.Time, int64, error) {
	micros, id, _ := strings.Cut(text, "-")
	m, err1 := strconv.ParseInt(micros, 10, 64)
	n, err2 := strconv.ParseInt(id, 10, 64)
	if err1 != nil || err2 != nil || m < 0 || m > 1<<53 {
		return time.Time{}, 0, refused("before must be the next of another answer")
	}
	return time.UnixMicro(m), n, nil
}

// Day has the numbers of one day.
type Day struct {
	Day      string         `json:"day"`
	Villages []VillageOfDay `json:"villages"`
	Roads    []RoadOfDay    `json:"roads"`
}

type VillageOfDay struct {
	Name    string  `json:"name"`
	Numbers numbers `json:"numbers"`
}

type RoadOfDay struct {
	A       string  `json:"a"`
	B       string  `json:"b"`
	Numbers numbers `json:"numbers"`
}

// Daily returns the numbers of the last days, today first. Days without any are left out.
func (s *Store) Daily(ctx context.Context, days int) ([]Day, error) {
	rows, err := s.pool.Query(ctx, `SELECT day::text, a, b, numbers FROM daily
		WHERE day > (now() AT TIME ZONE 'UTC')::date - $1::int ORDER BY day DESC, a, b, run`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Day{}
	var last dayKey
	var sum numbers // of the row that is put together from the runs of the service
	for rows.Next() {
		var key dayKey
		var raw []byte
		if err := rows.Scan(&key.day, &key.a, &key.b, &raw); err != nil {
			return nil, err
		}
		var n numbers
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, err
		}
		if key != last {
			if len(list) == 0 || list[len(list)-1].Day != key.day {
				list = append(list, Day{Day: key.day, Villages: []VillageOfDay{}, Roads: []RoadOfDay{}})
			}
			last, sum = key, numbers{}
			day := &list[len(list)-1]
			// A Go map is a reference: what is added to sum later is in the list too.
			if key.b == "" {
				day.Villages = append(day.Villages, VillageOfDay{key.a, sum})
			} else {
				day.Roads = append(day.Roads, RoadOfDay{key.a, key.b, sum})
			}
		}
		sum.add(n)
	}
	// Only now, or many short connections would add up to nothing.
	for _, day := range list {
		for _, v := range day.Villages {
			v.Numbers.round()
		}
		for _, r := range day.Roads {
			r.Numbers.round()
		}
	}
	return list, rows.Err()
}
