// Package court runs the magistrates' sittings (LLM-695).
//
// Once a day, at the sitting time, every pending case filed before the sitting
// is heard by the magistrate — an Opus virtual agent (sim.CourtMagistrateModel)
// with read-only tools over the engine's records. Each case is its own session
// on its own scene, so one case's reading never bleeds into another's. The
// session ends when he calls `rule`; the engine applies the ruling
// (sim.ApplyCourtRuling) and delivers it to everyone the matter concerns.
//
// He is not ticked. Nothing runs where nothing is pending.
//
// With the setting court_live on, he comes to the Meeting House instead, and one
// session lasts from his reading in private to his last words in the room: live.go has
// the day, hearing.go what happens in the room, and floor.go the time after the last
// ruling, when anybody there may bring him something. What this file does is then the
// fallback, and how the operator's plain sit-now hears a case.
//
// Everything he can do is read, except two writes: the ruling itself (a closed
// set the engine validates and applies) and his own bench book — one note in his
// namespace, loaded into every session, that he rewrites to carry what he has
// learned about the village from one sitting to the next. With a ruling he may
// also ask to be shown more in later cases, which goes to the people who maintain
// the village and to nobody in it (requests.go).
package court

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// RecordStore is the durable record the read tools query (agent_action_log,
// through pg.ActionLogRepo). Retained indefinitely.
type RecordStore interface {
	// LoadPersonEvents: a villager's own rows, the speech overheard in the conversations
	// they were part of, and the rows of others that brought them goods or coins (LLM-1513),
	// in [start, end).
	LoadPersonEvents(ctx context.Context, id sim.ActorID, name string, start, end time.Time) ([]sim.SimDayEvent, error)
	// LoadDealingsBetween: every conversation both were part of, plus each one's
	// rows naming the other, in [start, end), at most limit rows.
	LoadDealingsBetween(ctx context.Context, a, b sim.ActorID, aName, bName string, start, end time.Time, limit int) ([]sim.SimDayEvent, error)
	// LoadTravelerNames: the travelers with rows of their own in [start, end) or on the
	// day before it, and those that others' rows name. A traveler has no actor id in the
	// record (LLM-1505).
	LoadTravelerNames(ctx context.Context, start, end time.Time) ([]string, error)
	// LoadTravelerEvents: the same for the traveler with these names, with every row of
	// others that names him.
	LoadTravelerEvents(ctx context.Context, names []string, start, end time.Time) ([]sim.SimDayEvent, error)
	// LoadTravelerDealings: LoadDealingsBetween for a traveler and a villager.
	LoadTravelerDealings(ctx context.Context, names []string, villager sim.ActorID, villagerName string, start, end time.Time, limit int) ([]sim.SimDayEvent, error)
	// LoadVillageRecord: every row of everybody, travelers too, in [start, end), oldest
	// first, at most limit rows (LLM-1562).
	LoadVillageRecord(ctx context.Context, start, end time.Time, limit int) ([]sim.SimDayEvent, error)
	// LoadDealings: the rows of these people that can be a trade, a payment or a job
	// (sim.CourtDealingKinds), in [start, end), oldest first.
	LoadDealings(ctx context.Context, ids []sim.ActorID, start, end time.Time) ([]sim.CourtRecordRow, error)
	// LoadCourtRecord: what the record holds for a case — a ruling already
	// given (and to whom it was written) and whether its payment is on record —
	// before a crash lost the checkpoint that would have saved the case.
	LoadCourtRecord(ctx context.Context, caseID sim.CourtCaseID) (sim.CourtRecord, bool, error)
}

// CaseStore saves a case at the moment he opens it (floor.go). Every other change of a case
// is saved by the checkpoint.
type CaseStore interface {
	SaveOpenedCase(ctx context.Context, c *sim.CourtCase) error
}

// NoteStore reads and writes the bench book (memory-api documents).
type NoteStore interface {
	ReadNote(ctx context.Context, namespace, slug string) (string, bool, error)
	SaveNote(ctx context.Context, namespace, slug, title, content, cognitiveType string) error
}

const (
	// Namespace is the magistrate's own memory-api namespace (the VA's name).
	Namespace = sim.CourtMagistrateModel
	// BenchBookSlug is the one note he keeps.
	BenchBookSlug = "bench-book"
	// MaxBenchBookRunes caps the bench book so it stays a working note.
	MaxBenchBookRunes = 4000

	// maxRounds bounds one session's model calls, without an audience. In the room it is
	// the setting court_rounds.
	maxRounds = 24
	// maxNudges is how many prose-only replies in a row are answered with a reminder
	// before the session gives up.
	maxNudges = 2
	// retryAfter spaces attempts at a case whose session failed.
	retryAfter = time.Hour
	// tickInterval is how often the runner looks for cases to hear.
	tickInterval = time.Minute
	// sessionTimeout bounds one case's whole session without an audience. In the room
	// the court's own limit does, and this is what he has to finish after it.
	sessionTimeout = 15 * time.Minute
	// persistTimeout bounds the trailing tool-result persist.
	persistTimeout = 5 * time.Second
	// dealingsTimeout bounds the look into the record before a question. The room waits.
	dealingsTimeout = 5 * time.Second
	// tickerName is the ticker-health name.
	tickerName = "court"
)

// ErrSitting is returned by SitNow while a sitting is already in progress.
var ErrSitting = errors.New("court: a sitting is already in progress")

// Runner owns the sittings.
type Runner struct {
	ctx     context.Context
	w       *sim.World
	client  llm.Client
	records RecordStore
	notes   NoteStore
	cases   CaseStore
	// asked is what he has asked to see in later cases (requests.go).
	asked *requestBook

	mu sync.Mutex
	// sitting: cases are being heard, or a live court is under way, from its reading
	// to its end. One at a time.
	sitting     bool
	lastAttempt map[sim.CourtCaseID]time.Time
	// heldCourt is the sitting time of the last live court that was started, so that
	// one whose reading failed is not started again every minute until noon.
	heldCourt time.Time
	// callOff ends a live court that is being prepared (CallOff). nil when there is none,
	// or when he has come in.
	callOff context.CancelFunc
	// inRoom: a live court sits.
	inRoom bool
	// begun is the cases that the village has heard read aloud and that got no ruling
	// there. He is told so when he hears them again.
	begun map[sim.CourtCaseID]bool

	// kept is the sessions of the live court whose cached prompt is kept (keep.go).
	kept []*session

	// now and sleep are the runner's clock; nil is the real one. Tests let
	// half an hour pass at once.
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

// Register starts the runner's two goroutines, the court and its mail, and returns the runner (the
// umbilical's sit-now route holds it). They and every sitting run on
// ctx — the engine's lifecycle, never a request's.
func Register(ctx context.Context, w *sim.World, client llm.Client, records RecordStore, notes NoteStore, cases CaseStore, requests RequestStore, mail Mailer) *Runner {
	if w == nil || client == nil || records == nil || notes == nil || cases == nil || requests == nil || mail == nil {
		panic("court: Register requires a world, an LLM client, a record store, a note store, a case store, a request store and a mailer")
	}
	r := &Runner{
		ctx:         ctx,
		w:           w,
		client:      client,
		records:     records,
		notes:       notes,
		cases:       cases,
		asked:       newRequestBook(requests, mail),
		lastAttempt: make(map[sim.CourtCaseID]time.Time),
		begun:       make(map[sim.CourtCaseID]bool),
	}
	w.RegisterTicker(tickerName, tickInterval)
	go r.loop()
	go r.mailLoop()
	return r
}

func (r *Runner) loop() {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	r.tick()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			r.w.BeatTicker(tickerName)
			r.syncNotices()
			r.tick()
		}
	}
}

// tick starts what is due: a live court, or a hearing without an audience.
func (r *Runner) tick() {
	if started, err := r.openCourtDay(); err != nil {
		log.Printf("court: %v", err)
	} else if started {
		return
	}
	if _, err := r.sit(false); err != nil && !errors.Is(err, ErrSitting) {
		log.Printf("court: %v", err)
	}
}

// syncNotices takes a ruling off the boards and the ticker once its notice days
// run out (LLM-706) — nothing else changes the court's notices with the clock.
func (r *Runner) syncNotices() {
	if _, err := r.w.SendContext(r.ctx, sim.SyncTownNotices(r.time())); err != nil && r.ctx.Err() == nil {
		log.Printf("court: sync notices: %v", err)
	}
}

// SitNow hears every pending case at once, regardless of the sitting time or a
// recent failed attempt — the umbilical's test route. The sitting runs in the
// background; the ids it will hear are returned.
func (r *Runner) SitNow() ([]sim.CourtCaseID, error) {
	return r.sit(true)
}

// sit collects the cases to hear and, unless a sitting is already running,
// hears them one by one in the background. The ticker only dispatches, so a
// long session never stalls its heartbeat.
func (r *Runner) sit(force bool) ([]sim.CourtCaseID, error) {
	if r.ctx.Err() != nil {
		return nil, nil
	}
	now := r.time()
	res, err := r.w.SendContext(r.ctx, sim.CourtCasesToHear(now, force))
	if err != nil {
		if r.ctx.Err() != nil {
			return nil, nil
		}
		return nil, err
	}
	cases, _ := res.([]*sim.CourtCase)

	r.mu.Lock()
	if r.sitting {
		r.mu.Unlock()
		if force {
			return nil, ErrSitting
		}
		return nil, nil
	}
	var hear []*sim.CourtCase
	for _, c := range cases {
		if !force {
			if last, ok := r.lastAttempt[c.ID]; ok && now.Sub(last) < retryAfter {
				continue
			}
		}
		r.lastAttempt[c.ID] = now
		hear = append(hear, c)
	}
	if len(hear) == 0 {
		r.mu.Unlock()
		return nil, nil
	}
	r.sitting = true
	r.mu.Unlock()

	ids := make([]sim.CourtCaseID, 0, len(hear))
	for _, c := range hear {
		ids = append(ids, c.ID)
	}
	go func() {
		defer func() {
			r.mu.Lock()
			r.sitting = false
			r.mu.Unlock()
		}()
		log.Printf("court: the magistrates sit — %d matter(s)", len(hear))
		for _, c := range hear {
			if r.ctx.Err() != nil {
				return
			}
			r.hear(c)
		}
	}()
	return ids, nil
}

// hear runs one case's session to a ruling, or gives up and leaves it pending
// for the next attempt.
func (r *Runner) hear(c *sim.CourtCase) {
	ctx, cancel := context.WithTimeout(r.ctx, sessionTimeout)
	defer cancel()

	if r.recordedRulingFinished(ctx, c.ID) {
		return
	}
	s := r.newSession(ctx, c.ID, nil)
	if s == nil {
		return
	}
	text := openingText
	r.mu.Lock()
	if r.begun[c.ID] {
		text += " " + begunText
	}
	r.mu.Unlock()
	s.tell(text)
	defer s.persistTrailing()
	if err := s.converse(ctx, maxRounds); err != nil {
		log.Printf("court: %s: %v — the case stays pending", c.ID, err)
	}
}

// recordedRulingFinished looks in the durable record for a ruling on the case, and
// finishes it if there is one. True means that the case is not to be heard.
func (r *Runner) recordedRulingFinished(ctx context.Context, id sim.CourtCaseID) bool {
	// A pending case can already have been ruled: the ruling's rows are written
	// through as it is given (every `ruled` row, then the `paid` row), the case
	// and the purses only at the next checkpoint, and a crash between the two
	// reloads the case pending. Finish THAT ruling and write whatever rows are
	// missing; never ask the magistrate again, who could rule differently and
	// leave the record with two rulings for one matter. A failed lookup, an
	// unreadable record, or a payment with no ruling behind it leaves the case
	// pending rather than risk a second ruling.
	rec, found, err := r.records.LoadCourtRecord(ctx, id)
	if err != nil {
		log.Printf("court: %s: recovery lookup: %v (the case waits for the next attempt)", id, err)
		return true
	}
	if !found {
		return false
	}
	if rec.Ruling == nil {
		log.Printf("court: %s: the record holds a payment for this case but no ruling — left pending for the operator", id)
		return true
	}
	ruling, err := sim.CourtRulingFromRecord(rec)
	if err != nil {
		log.Printf("court: %s: the recorded ruling cannot be finished: %v — left pending for the operator", id, err)
		return true
	}
	if _, err := r.w.SendContext(ctx, sim.ApplyCourtRuling(id, ruling, r.time())); err != nil {
		log.Printf("court: %s: recovering the recorded ruling: %v", id, err)
	}
	return true
}

// newSession opens a session on its own scene, or nil when the case cannot be heard:
// it is not pending any more, or the world does not answer. day is the live court it
// is for; nil for a hearing without an audience.
func (r *Runner) newSession(ctx context.Context, id sim.CourtCaseID, day *sim.CourtDay) *session {
	res, err := r.w.SendContext(ctx, sim.CourtSessionContext(id))
	if err != nil {
		log.Printf("court: %s: session context: %v", id, err)
		return nil
	}
	info, ok := res.(sim.CourtSessionInfo)
	if !ok {
		log.Printf("court: %s: session context returned %T", id, res)
		return nil
	}
	if info.Case.Status != sim.CourtCaseStatusPending {
		return nil
	}
	bench, _, err := r.notes.ReadNote(ctx, Namespace, BenchBookSlug)
	if err != nil {
		log.Printf("court: %s: read bench book: %v (hearing without it)", id, err)
		bench = ""
	}
	return &session{
		r:       r,
		info:    info,
		sceneID: llm.NewSceneID(),
		// The matter, the roster and the bench book ride as stable context, which
		// memory-api puts in the (cached) system prompt on every call — never in
		// history, where a long session's 50-row replay window could drop it.
		matter: renderOpening(info, bench, r.earlierRequests(ctx, info.Location), r.time(), day),
		tools:  toolsOfDay(day),
		nudge:  nudgeText,
		cached: cachedPrompt{of: id},
	}
}

// errNoAnswer: the model did its part, but the session ran out of rounds or got only
// prose. Any other error from converse is a failed call.
var errNoAnswer = errors.New("no answer from the magistrate")

// converse gives him up to rounds model calls with the session's tools, until he has
// done what this part of the session is for (settled).
func (s *session) converse(ctx context.Context, rounds int) error {
	for range rounds {
		if err := s.round(ctx); err != nil {
			return err
		}
		if s.settled() {
			return nil
		}
	}
	return fmt.Errorf("%w after %d rounds", errNoAnswer, rounds)
}

// request is what every model call of the session has in common.
func (s *session) request() llm.Request {
	return llm.Request{
		Model:         sim.CourtMagistrateModel,
		SceneID:       s.sceneID,
		Tools:         s.tools,
		StableContext: s.matter,
		SimActorName:  "the magistrates",
	}
}

// round is one model call, with what he does in it.
func (s *session) round(ctx context.Context) error {
	req := s.request()
	req.Messages = s.transcript
	resp, err := s.cached.use(s.r.time, func() (llm.Response, error) { return s.r.client.Complete(ctx, req) })
	if err != nil {
		return fmt.Errorf("round %d: %w", s.rounds, err)
	}
	s.rounds++
	if len(resp.ToolCalls) == 0 {
		s.transcript = append(s.transcript, llm.Message{Role: llm.RoleAssistant, Content: resp.Content})
		s.prose++
		if s.prose > maxNudges {
			return fmt.Errorf("%w: prose %d times", errNoAnswer, s.prose)
		}
		s.tell(s.nudge)
		return nil
	}
	s.prose = 0
	s.transcript = append(s.transcript, llm.Message{Role: llm.RoleAssistant, Content: resp.Content, ToolCalls: resp.ToolCalls})
	for _, call := range resp.ToolCalls {
		content := "[skipped] The session is over."
		if !s.over() {
			// Over the limit the whole call would be refused, and the session with it.
			content = clip(s.run(ctx, call), maxMessageUnits)
		}
		s.transcript = append(s.transcript, llm.Message{Role: llm.RoleTool, ToolCallID: call.ID, Content: content})
	}
	return nil
}

// over reports whether nothing more can be done in this session: without an audience the
// ruling ends it, in the room his last words do.
func (s *session) over() bool {
	if s.h != nil {
		return s.h.closed || s.aborted
	}
	return s.ruled || s.aborted
}

// settled reports whether this part of the session is over: the ruling is given or
// could not be recorded, or, in a reading, he has named the people he wants.
func (s *session) settled() bool {
	return s.ruled || s.aborted || (s.reading && s.named)
}

// tell gives him text from the court's clerk. With tool calls still unanswered the text
// goes into the last answer: a call sends either answers or a message, never both
// (memapi extractTurn), and the model provider refuses a history in which a tool call
// has no answer. A message that has not gone out yet takes the text too: a call sends
// only the newest one.
func (s *session) tell(text string) {
	if n := len(s.transcript); n > 0 && s.transcript[n-1].Role != llm.RoleAssistant {
		s.transcript[n-1].Content = addText(s.transcript[n-1].Content, text)
		return
	}
	s.transcript = append(s.transcript, llm.Message{Role: llm.RoleUser, Content: clip(text, maxMessageUnits)})
}

const openingText = "The court is in session. Hear the matter set out before you and give your ruling."

// begunText follows openingText when the matter was before the people already.
const begunText = "You began to hear it before the people in the Meeting House, and gave no ruling there. What was said in the room is in the record of those who were in it."

const nudgeText = "The court is waiting on your ruling. Read what you still need, then give it with the rule tool."

// session is one case's hearing.
type session struct {
	r       *Runner
	info    sim.CourtSessionInfo
	sceneID string
	// matter is the stable context, the same on every call.
	matter string
	// tools is the same on every call too (toolsOfDay). nudge belongs to the part of the
	// session that is under way.
	tools []llm.ToolSpec
	nudge string
	// cached is what the provider still has of the session.
	cached     cachedPrompt
	transcript []llm.Message
	// rounds is how many calls he has answered, prose how many of the last ones in a row
	// used no tool.
	rounds  int
	prose   int
	ruled   bool
	aborted bool
	// lastRuling is the time of the last ruling he tried to give.
	lastRuling time.Time

	// reading: the session is for a court in the Meeting House (live.go) and in its
	// first part, in private. named: he has said whom he wants there. h: it is in its
	// second part, in the room (hearing.go).
	h       *hearing
	reading bool
	named   bool
	wanted  []sim.CourtVillager
}

// persistTrailing writes the session's last tool results to the VA's history so
// the scene never ends on a tool call without its result.
func (s *session) persistTrailing() {
	persister, ok := s.r.client.(llm.ToolResultPersister)
	if !ok || s.r.ctx.Err() != nil {
		return
	}
	var results []llm.ToolResult
	for i := len(s.transcript) - 1; i >= 0; i-- {
		m := s.transcript[i]
		if m.Role != llm.RoleTool {
			break
		}
		results = append([]llm.ToolResult{{ID: m.ToolCallID, Content: m.Content}}, results...)
	}
	if len(results) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	if err := persister.PersistToolResults(ctx, llm.PersistRequest{
		Model:   sim.CourtMagistrateModel,
		SceneID: s.sceneID,
		Results: results,
	}); err != nil {
		log.Printf("court: %s: persist tool results: %v", s.info.Case.ID, err)
	}
}
