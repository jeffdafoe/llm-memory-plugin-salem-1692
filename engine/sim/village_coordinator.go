package sim

import (
	"context"
	"errors"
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

// SetCoordinatorAddress is the command with which the link says that the address is another one.
func SetCoordinatorAddress(address string) Command {
	return Command{Fn: func(w *World) (any, error) {
		w.Settings.CoordinatorAddress = address
		return nil, nil
	}}
}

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

// AnybodyBetweenVillages is the same question for somebody who may not wait for the world: it is
// about the last snapshot.
func (w *World) AnybodyBetweenVillages() bool {
	s := w.Published()
	if s == nil {
		return false
	}
	for _, p := range s.Away {
		if p.Status == AwayTraveling && p.Trip != nil || p.Status == AwayHeld {
			return true
		}
	}
	for _, a := range s.Actors {
		if a.Guest != nil {
			return true
		}
	}
	return false
}
