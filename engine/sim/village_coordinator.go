package sim

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// village_coordinator.go — LLM-1638: what the world has to do with the coordinator, through
// which the village reaches others. The connection, the key and the state are in package
// villagelink and in a file beside the database.

// CoordinatorAddressSettingKey is the setting with the address of the coordinator, or "". It is
// there to be read, and it is saved with the village: a village that has it and not the file
// knows that something is lost. The engine writes it. Nobody else may, because the address alone
// changes nothing (ValidateSettingForWorld).
const CoordinatorAddressSettingKey = "coordinator_address"

func coordinatorAddressSetting() SettingSpec {
	return optionalStringSetting(CoordinatorAddressSettingKey, SettingEffectNever, func(s *WorldSettings) *string { return &s.CoordinatorAddress })
}

var errCoordinatorAddress = errors.New(CoordinatorAddressSettingKey + " is only read here. To join a coordinator or to leave it, use /coordinator/join and /coordinator/leave")

// BetweenVillages is somebody who is on a journey between this village and another one.
type BetweenVillages struct {
	Name    string
	Village string // the other one
	Guest   bool   // he is from there. Else he is ours
}

// WhoIsBetweenVillages lists our own people who are away, and the guests who are here or held.
// The names of the guests are as at home.
func (w *World) WhoIsBetweenVillages(ctx context.Context) ([]BetweenVillages, error) {
	res, err := w.SendContext(ctx, Command{Fn: func(w *World) (any, error) {
		out := []BetweenVillages{}
		for _, p := range awayPeople(w) {
			if p.Status == AwayTraveling && p.Trip != nil {
				out = append(out, BetweenVillages{Name: p.DisplayName, Village: p.Trip.VillageName})
			}
		}
		for _, a := range w.sortedGuests() {
			out = append(out, BetweenVillages{Name: a.BareName(), Village: a.Guest.VillageName, Guest: true})
		}
		return out, nil
	}})
	if err != nil {
		return nil, err
	}
	return res.([]BetweenVillages), nil
}

// BetweenVillagesNow is the same list for somebody who may not wait for the world: it is that of the
// last snapshot, by name.
func (w *World) BetweenVillagesNow() []BetweenVillages {
	s := w.Published()
	if s == nil {
		return nil
	}
	var out []BetweenVillages
	guest := func(g *GuestMark, name string) {
		out = append(out, BetweenVillages{Name: g.bareName(name), Village: g.VillageName, Guest: true})
	}
	for _, p := range s.Away {
		switch {
		case p.Status == AwayTraveling && p.Trip != nil:
			out = append(out, BetweenVillages{Name: p.DisplayName, Village: p.Trip.VillageName})
		case p.Status == AwayHeld:
			guest(p.Guest, p.DisplayName)
		}
	}
	for _, a := range s.Actors {
		if a.Guest != nil {
			guest(a.Guest, a.DisplayName)
		}
	}
	slices.SortFunc(out, func(a, b BetweenVillages) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Village, b.Village))
	})
	return out
}

// AnybodyBetweenVillages is whether that list has anybody in it.
func (w *World) AnybodyBetweenVillages() bool { return len(w.BetweenVillagesNow()) > 0 }

// GoodsKept is whether something is kept for somebody here (KeptGood).
func (w *World) GoodsKept() bool {
	s := w.Published()
	return s != nil && s.GoodsKept
}

// JoinRequest is a village that asks to join the coordinator on this village's own server.
type JoinRequest struct {
	Code  string // what the two owners compare
	Name  string
	Since time.Time
}

// CoordinatorChanged says to one admin that something about the coordinator is different now. It
// has no content: his page asks again. Login is stamped at the emit, as in AttentionChanged.
type CoordinatorChanged struct {
	EventBase
	ActorID ActorID
	Login   string
}

func (CoordinatorChanged) isSimEvent() {}

// CoordinatorNews is the command with which the link says that something about the coordinator is
// different. asking is the villages that wait for an answer of the admins here: they make one line
// on the list "For your attention" of every admin, and none of them can put it away. Without any
// the line goes.
func CoordinatorNews(asking []JoinRequest, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if len(asking) == 0 {
			w.ClearAttention(AttentionJoinRequests, ToAdmins, now)
		} else {
			w.SetAttention(joinRequestsLine(asking), now)
		}
		for id, a := range w.Actors {
			if attendedPlayer(a) && adminHere(a) {
				w.emit(&CoordinatorChanged{ActorID: id, Login: a.LoginUsername})
			}
		}
		return nil, nil
	}}
}

func joinRequestsLine(asking []JoinRequest) AttentionLine {
	l := AttentionLine{
		Kind: AttentionJoinRequests, For: ToAdmins, Opens: AttentionTarget{What: "join_requests"},
		Title: asking[0].Name + " would like to join your coordinator", Text: "It waits for your answer.",
	}
	if len(asking) > 1 {
		l.Title, l.Text = fmt.Sprintf("%d villages would like to join your coordinator", len(asking)), "They wait for your answer."
	}
	for _, r := range asking {
		l.Items = append(l.Items, r.Code)
		if r.Since.After(l.At) {
			l.At = r.Since
		}
	}
	return l
}
