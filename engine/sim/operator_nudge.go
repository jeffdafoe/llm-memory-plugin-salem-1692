package sim

import (
	"fmt"
	"log"
	"time"
)

// operator_nudge.go — an operator's nudge (the umbilical /nudge route): it wakes
// the villager when he is asleep and asks for a turn, and he stays up for that turn.

// operatorNudgeHold is the longest an operator's nudge keeps a villager out of bed
// while its turn has not started. A turn normally starts within seconds, and within
// a minute or two behind a full tick queue.
const operatorNudgeHold = 10 * time.Minute

// NudgeResult is what NudgeActor returns.
type NudgeResult struct {
	Stamped   bool // the funnel recorded the warrant (see StampWarrantResult)
	WasAsleep bool // asleep when the nudge came
	Woken     bool // asleep, and this nudge woke him
	// SleepingUntil is the wake time he had when the nudge came. nil when awake, or
	// when only his State said that he slept.
	SleepingUntil *time.Time
	// News is true when the news form (NudgeActorWithNews) recorded its notice.
	News bool
}

// NudgeActor stamps an operator's forced warrant on the actor and wakes him when he
// is asleep: an operator who nudges a villager wants him up (Jeff, LLM-1354). Sleep
// still yields to nothing else — actorCanReactNow gives a sleeper no turn, so the
// nudge has to end the sleep itself.
//
// The stamp comes first, so a nudge the funnel declines (a player, a decorative, a
// visitor the operator sent away) wakes nobody. Both happen in this one command, so
// nothing can run between them.
func NudgeActor(actorID ActorID, reason WarrantReason, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			res, _, err := nudgeActor(w, actorID, reason, now)
			return res, err
		},
	}
}

// NudgeActorWithNews is the news form of the nudge (LLM-1398): the operator tells
// the villager a fact rather than an urge. It stamps the bare admin force, so the
// villager gets a turn now and a sleeper is woken for it, and then records the
// news as an operator_news change notice. The bare force renders no line of its
// own (isSectionSurfacedKind), so the notice section ("## While you were not
// looking") is the one place the text appears. The notice is an ordinary inbox
// entry: it outlasts a failed turn and shelving, is saved at the next DB
// checkpoint, ages out after NoticeRetention, and only a turn that showed it and
// answered clears it.
//
// The notice is recorded after the wake, so a woken sleeper reads it as news that
// came while he was up, not while he slept. A nudge the funnel declines records
// nothing, so a declined news nudge leaves no notice that would wait for a turn
// nobody asks for. The text is cleaned again here (NewOperatorNewsChange), so a
// caller that built the payload by hand cannot store raw text. News whose text is
// blank after cleaning is refused before the stamp, so a news nudge never becomes
// a bare one.
func NudgeActorWithNews(actorID ActorID, news OperatorNewsChange, now time.Time) Command {
	news = NewOperatorNewsChange(news.Text)
	return Command{
		Fn: func(w *World) (any, error) {
			if !DeliverableNotice(news) {
				return NudgeResult{}, fmt.Errorf("news text is empty")
			}
			res, a, err := nudgeActor(w, actorID, BasicWarrantReason{K: WarrantKindAdmin}, now)
			if err != nil || !res.Stamped {
				return res, err
			}
			res.News = RecordChangeNotice(w, a, news, now)
			if !res.News {
				log.Printf("sim/operator_nudge: news for %s not recorded", a.ID)
			}
			return res, nil
		},
	}
}

// nudgeActor is the body both nudge forms share. It returns the actor so the news
// form can record its notice on him; the actor is nil with an error.
func nudgeActor(w *World, actorID ActorID, reason WarrantReason, now time.Time) (NudgeResult, *Actor, error) {
	if reason == nil {
		return NudgeResult{}, nil, fmt.Errorf("nudge requires a non-nil reason")
	}
	a, ok := w.Actors[actorID]
	if !ok {
		return NudgeResult{}, nil, fmt.Errorf("actor %q not found", actorID)
	}
	res := NudgeResult{WasAsleep: actorAsleepAt(a, now)}
	if res.WasAsleep && a.SleepingUntil != nil {
		until := *a.SleepingUntil
		res.SleepingUntil = &until
	}
	meta := WarrantMeta{Force: true, Reason: reason, staysUpUntil: now.Add(operatorNudgeHold)}
	res.Stamped = tryStampWarrant(w, a, meta, now)
	if res.Stamped && res.WasAsleep {
		wakeNPC(w, a, now)
		res.Woken = true
		log.Printf("sim/operator_nudge: woke %s", a.ID)
	}
	return res, a, nil
}

// upForOperatorNudge reports whether a stays out of bed because an operator's nudge
// still waits for its turn. Without it the sleep sweep, once a minute, can put a
// woken villager back to bed before the turn starts, and the nudge then waits until
// morning.
//
// It ends by itself: the warrant is consumed when the turn starts (the bed gates skip
// an actor in a turn), and stops counting after operatorNudgeHold when no turn comes.
// The time limit goes with the warrant, so a turn put back before its prompt was
// built returns it too, and no other warrant can use it.
func upForOperatorNudge(a *Actor, now time.Time) bool {
	for _, m := range a.Warrants {
		if now.Before(m.staysUpUntil) {
			return true
		}
	}
	return false
}
