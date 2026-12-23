package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_busy_golden_test.go — LLM-1498: an offer of work now whose worker is at a timed
// task. accept_work would be refused, so the page says what he is at and asks for no
// answer. Lewis Walker, the wright, is at John Ellis's coppers in the Tavern.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_work_offer_waits_for_busy_wright",
			summary: "LLM-1498: Lewis asked Ezekiel for a job and then turned to the Tavern's equipment. The offer is told " +
				"under '## Work that cannot begin yet', with no offer id and no accept_work.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return busyWrightOffer("lewis"), "ezekiel", nil
			},
		},
		perceptionScenario{
			name: "busy_wright_is_asked_to_work",
			summary: "LLM-1498: Ezekiel asked Lewis to lend a hand, and Lewis is at the Tavern's equipment. He reads that he " +
				"must finish first; 'begins as soon as you accept' and 'accepting sends you there now' are gone.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return busyWrightOffer("ezekiel"), "lewis", nil
			},
		},
	)
}

// busyWrightOffer: Ezekiel and Lewis in the Tavern, a job at the Blacksmith on the table
// from `by`, and Lewis at the Tavern's equipment.
func busyWrightOffer(by sim.ActorID) *sim.Snapshot {
	snap := wrightVillageBase(0, 0)
	inTheTavern(snap, "ezekiel")
	knownHand(snap, "ezekiel")
	snap.Actors["lewis"].Acquaintances = map[string]sim.Acquaintance{"Ezekiel Crane": {}}
	putToService(snap, "lewis", "tavern")
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{51: {
		ID: 51, WorkerID: "lewis", EmployerID: "ezekiel", InitiatedBy: by, State: sim.LaborStatePending,
		Reward: 8, DurationMin: 240, HuddleID: "h1",
		CreatedAt: snap.PublishedAt.Add(-time.Minute), ExpiresAt: snap.PublishedAt.Add(2 * time.Minute),
	}}
	return snap
}

// TestOfferWaitsForTheTask walks who is asked to answer, for both sides of the offer.
func TestOfferWaitsForTheTask(t *testing.T) {
	const waiting = "## Work that cannot begin yet"
	for _, tc := range []struct {
		name   string
		change func(snap *sim.Snapshot)
		asked  bool // put to an answer
		told   bool // told under the waiting header
	}{
		{"at the equipment", func(*sim.Snapshot) {}, false, true},
		{"at a stoke", func(s *sim.Snapshot) { s.Actors["lewis"].SourceActivityKind = sim.SourceActivityStoke }, false, true},
		{"free", func(s *sim.Snapshot) {
			s.Actors["lewis"].SourceActivityKind, s.Actors["lewis"].SourceActivityObjectID = "", ""
		}, true, false},
		{"work for the opening", func(s *sim.Snapshot) { s.LaborLedger[51].StartsAt = s.PublishedAt.Add(20 * time.Hour) }, true, false},
		{"run out", func(s *sim.Snapshot) { s.LaborLedger[51].ExpiresAt = s.PublishedAt }, false, false},
		{"a guest of the party", func(s *sim.Snapshot) { s.Actors["lewis"].PartyAt = "tavern" }, false, false},
		{"the employer at a task", func(s *sim.Snapshot) {
			putToService(s, "ezekiel", "tavern")
			s.Actors["lewis"].SourceActivityKind, s.Actors["lewis"].SourceActivityObjectID = "", ""
		}, true, false},
	} {
		for by, reader := range map[sim.ActorID]sim.ActorID{"ezekiel": "lewis", "lewis": "ezekiel"} {
			snap := busyWrightOffer(by)
			tc.change(snap)
			p := Build(snap, reader, nil)
			page := combinedPrompt(Render(p, DefaultRenderConfig()))
			if got := len(PendingLaborOffers(p)) > 0; got != tc.asked || strings.Contains(page, "accept_work") != tc.asked {
				t.Errorf("%s, %s reads: asked to answer = %v, accept_work on the page = %v, want %v", tc.name, reader, got, strings.Contains(page, "accept_work"), tc.asked)
			}
			if got := strings.Contains(page, waiting); got != tc.told {
				t.Errorf("%s, %s reads: told that it waits = %v, want %v", tc.name, reader, got, tc.told)
			}
			for _, wrong := range []string{"begins as soon as you accept", "accepting sends you there now", "if you accept they go there now", "someone"} {
				if tc.told && strings.Contains(page, wrong) {
					t.Errorf("%s, %s reads %q", tc.name, reader, wrong)
				}
			}
		}
	}
}

// TestGoldensNoAnswerAskedOfOrForABusyWorker holds every scenario to the rule.
func TestGoldensNoAnswerAskedOfOrForABusyWorker(t *testing.T) {
	waiting := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		p := Build(snap, id, warrants, sc.opts...)
		waiting += len(p.LaborOffersWaiting)
		for _, o := range PendingLaborOffers(p) {
			if w := snap.Actors[o.Worker]; w != nil && w.SourceActivityKind != "" && o.StartsWhen == "" {
				t.Errorf("scenario %q: offer %d awaits an answer, and its worker is at a task (%s)", sc.name, o.LaborID, w.SourceActivityKind)
			}
		}
	}
	if waiting < 2 {
		t.Errorf("%d offers wait for a task in the matrix, want both sides", waiting)
	}
}

// The bake is offered to no hand who has a job to go to before dusk (StartOrJoinBake
// refuses on the same facts).
func TestHiredHandIsNotOfferedTheBake(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offer   *sim.LaborOffer
		offered bool
	}{
		{"no job", nil, true},
		{"sent to the job", &sim.LaborOffer{State: sim.LaborStateEnRoute}, false},
		{"booked before dusk", &sim.LaborOffer{State: sim.LaborStateBooked, StartsAt: time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC)}, false},
		{"booked for the morning", &sim.LaborOffer{State: sim.LaborStateBooked, StartsAt: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}, true},
		{"at the job", &sim.LaborOffer{State: sim.LaborStateWorking}, false},
	} {
		snap := eveningSnap(16 * 60)
		snap.PublishedAt = time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
		snap.Assets = emptyAssetSet
		snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{
			"anne":    homeBaker("cottage", 2),
			"ezekiel": {Kind: sim.KindNPCStateful, DisplayName: "Ezekiel Crane", WorkStructureID: "smithy"},
		}
		if tc.offer != nil {
			until := snap.PublishedAt.Add(time.Hour)
			tc.offer.ID, tc.offer.WorkerID, tc.offer.EmployerID, tc.offer.WorkingUntil = 1, "anne", "ezekiel", &until
			snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: tc.offer}
		}
		if got := Build(snap, "anne", nil).BakeChoice != nil; got != tc.offered {
			t.Errorf("%s: the bake is offered = %v, want %v", tc.name, got, tc.offered)
		}
	}
}
