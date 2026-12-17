package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_start_golden_test.go — LLM-1352: both sides read when and where a job begins,
// and an owner reads that a hired hand is on the way. On 2026-12-16 Josiah Thorne and
// Lewis Walker agreed in the Tavern on work "come morning"; Lewis was sent to the shut
// store that night, and nothing in Josiah's prompt told him so.

const (
	startsHereMarker    = "which begins as soon as you accept"
	startsThereMarker   = "the work begins once you are both there ("
	handOnWayMarker     = "at your workplace and is still to get there"
	handWaitsMarker     = "is waiting at your workplace"
	handFoundNoneMarker = "went to your workplace and did not find you"
	handComesMarker     = "is still to come to you here"
)

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "worker_offered_work_away_from_the_shop",
			summary: "LLM-1352: Josiah Thorne, in the Tavern, has offered Lewis Walker a job at the General Store. The " +
				"golden pins that the offer says that accepting sends him to Josiah's workplace now.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return tavernOffer(leftShopJosiah) },
		},
		perceptionScenario{
			name: "owner_offered_work_away_from_the_shop",
			summary: "LLM-1352: the same pair, and Lewis has asked Josiah for the job. The golden pins the same words on the " +
				"owner's side.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return tavernOffer(leftShopLewis) },
		},
		perceptionScenario{
			name: "owner_away_hand_waits_at_shop",
			summary: "LLM-1352: Josiah hired Lewis in the Tavern and stayed there. Lewis stands at the door of the General " +
				"Store. The golden pins the line that tells Josiah so, and that the job is lost if he does not come.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ownerOfLeftShop(leftShopRun().atShop, false)
			},
		},
		perceptionScenario{
			name: "owner_in_hand_comes_to_shop",
			summary: "LLM-1352: the same job with Josiah at work in the General Store and Lewis on his way. The golden pins " +
				"that he reads that the hand is still to come, with nothing about a lost job.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ownerOfLeftShop(leftShopRun().walkingAway, true)
			},
		},
	)
}

// ownerOfLeftShop is leftShopSnapshot read by Josiah, the owner.
func ownerOfLeftShop(m leftShopMoment, ownerIn bool) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _, warrants := leftShopSnapshot(m, ownerIn)
	return snap, leftShopJosiah, warrants
}

// tavernOffer puts both in the Tavern with a pending offer that `by` made. The subject
// is the other one, who must answer.
func tavernOffer(by sim.ActorID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _, _ := leftShopSnapshot(leftShopRun().inTavern, false)
	snap.Actors[leftShopLewis].AttributeSlugs = []string{sim.AttrWorker}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{39: {
		ID: 39, WorkerID: leftShopLewis, EmployerID: leftShopJosiah, InitiatedBy: by,
		Reward: 10, DurationMin: 240, State: sim.LaborStatePending, HuddleID: "h1",
		CreatedAt: snap.PublishedAt, ExpiresAt: snap.PublishedAt.Add(3 * time.Minute),
	}}
	if by == leftShopJosiah {
		return snap, leftShopLewis, nil
	}
	return snap, leftShopJosiah, nil
}

// TestOwnerReadsWhereHisHandIs covers each place a hired hand can be, also at court.
func TestOwnerReadsWhereHisHandIs(t *testing.T) {
	run := leftShopRun()
	firstTime := run.walkingAway
	firstTime.offer = sim.CloneLaborOffer(firstTime.offer)
	firstTime.offer.EnRouteWaiting = false
	markers := []string{handOnWayMarker, handWaitsMarker, handFoundNoneMarker, handComesMarker}
	cases := []struct {
		name    string
		moment  leftShopMoment
		ownerIn bool
		want    string
		stake   bool
	}{
		{name: "on the way for the first time", moment: firstTime, want: handOnWayMarker, stake: true},
		{name: "waiting at the door", moment: run.atShop, want: handWaitsMarker, stake: true},
		{name: "came and left", moment: run.inTavern, want: handFoundNoneMarker, stake: true},
		{name: "on the way, owner at work", moment: run.walkingAway, ownerIn: true, want: handComesMarker},
		{name: "at the door, owner at work", moment: run.atShop, ownerIn: true, want: handComesMarker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, josiah, warrants := ownerOfLeftShop(tc.moment, tc.ownerIn)
			p := Build(snap, josiah, warrants)
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			for _, m := range markers {
				if got := strings.Contains(out, m); got != (m == tc.want) {
					t.Errorf("%q shown = %v, want %v", m, got, m == tc.want)
				}
			}
			if got := strings.Contains(out, "the job is lost"); got != tc.stake {
				t.Errorf("the stake shown = %v, want %v", got, tc.stake)
			}
			snap.Structures["meeting_house"] = plainStructure("meeting_house", "Meeting House")
			snap.Actors[josiah].CourtCall = &sim.CourtCallSnapshot{At: "meeting_house", Here: true, Summoned: true}
			atCourt := combinedPrompt(Render(Build(snap, josiah, warrants), DefaultRenderConfig()))
			if strings.Contains(atCourt, "the job is lost") || !strings.Contains(atCourt, "It has not begun yet") {
				t.Error("an owner answering the court must read a fact, not a reason to leave")
			}
		})
	}
}

// TestHireSendsToWorkplaceMatchesAccept: the words follow AcceptWork's own choice
// between a job that starts in place and one that sends the worker off.
func TestHireSendsToWorkplaceMatchesAccept(t *testing.T) {
	cases := []struct {
		name             string
		ownerAt, handAt  sim.StructureID
		post             sim.StructureID
		offer, hiringCue bool
	}{
		{name: "both at the shop", ownerAt: leftShopStore, handAt: leftShopStore, post: leftShopStore},
		{name: "both away", ownerAt: leftShopTavern, handAt: leftShopTavern, post: leftShopStore, offer: true, hiringCue: true},
		{name: "owner in, hand out", ownerAt: leftShopStore, handAt: leftShopTavern, post: leftShopStore, offer: true},
		{name: "no shop", ownerAt: leftShopTavern, handAt: leftShopTavern},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, _, _ := leftShopSnapshot(leftShopRun().inTavern, false)
			owner, hand := snap.Actors[leftShopJosiah], snap.Actors[leftShopLewis]
			owner.InsideStructureID, hand.InsideStructureID, owner.WorkStructureID = tc.ownerAt, tc.handAt, tc.post
			if got := hireSendsToWorkplace(snap, owner, hand); got != tc.offer {
				t.Errorf("offer = %v, want %v", got, tc.offer)
			}
			if got := hireSendsToWorkplace(snap, owner, nil); got != tc.hiringCue {
				t.Errorf("hiring cue = %v, want %v", got, tc.hiringCue)
			}
		})
	}
}

// TestOfferAtAShutShopSaysItIsForNow: after closing time an offer still binds both at
// once, and no word of it may leave room for the morning.
func TestOfferAtAShutShopSaysItIsForNow(t *testing.T) {
	for _, by := range []sim.ActorID{leftShopJosiah, leftShopLewis} {
		snap, subject, warrants := tavernOffer(by)
		late := 21*60 + 30
		snap.LocalMinuteOfDay = &late
		out := combinedPrompt(Render(Build(snap, subject, warrants), DefaultRenderConfig()))
		if !strings.Contains(out, startsThereMarker) || !strings.Contains(out, "there now") {
			t.Errorf("offer by %s at 21:30 does not say that the work is for now", by)
		}
	}
}

// TestGoldensPendingOfferSaysWhenItBegins: no offer awaiting an answer leaves the start
// to the villagers' own guess.
func TestGoldensPendingOfferSaysWhenItBegins(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		snap, subject, warrants := sc.build()
		p := Build(snap, subject, warrants)
		if len(p.LaborOffersForMe) == 0 {
			continue
		}
		seen++
		out := renderScenario(sc)
		if got := strings.Count(out, startsHereMarker) + strings.Count(out, startsThereMarker) + strings.Count(out, "of work, beginning "); got < len(p.LaborOffersForMe) {
			t.Errorf("%s: %d offers, %d say when the work begins", sc.name, len(p.LaborOffersForMe), got)
		}
	}
	if seen == 0 {
		t.Fatal("no scenario has an offer to answer")
	}
}
