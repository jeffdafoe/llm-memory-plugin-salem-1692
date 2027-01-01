package sim

import "time"

// events_pc_sleep.go — PCSleepStarted / PCSleepEnded: the player-facing sleep
// transitions of a human-controlled PC. These are the v2 source events the
// httpapi hub translates into the pc_sleep_started / pc_sleep_ended WS frames
// the Godot client already handles (event_client.gd → sleep_fade.gd overlay +
// top_bar.gd "Sleeping — wake HH:MM" chip). NPC sleep (npc_sleep.go) stays
// engine-internal with no client surface, so these events are PC-only — mirror
// of v1 engine/sleep.go's pc_sleep_started / pc_sleep_ended broadcasts.

// PCSleepStarted is emitted on a fresh PC bed-down (idle auto-bed or the
// explicit /pc/sleep route) after SleepingUntil is stamped. An already-sleeping
// PC is a no-op that emits nothing, so every PCSleepStarted is a real
// transition. WakeAt is the end of the sleep window, which is set again
// before it runs out (TendPCSleepers): it says that the player sleeps, not when they wake.
// At is the bed-down instant. Both UTC.
type PCSleepStarted struct {
	EventBase
	ActorID ActorID
	WakeAt  time.Time
	At      time.Time
}

func (PCSleepStarted) isSimEvent() {}

// PCSleepEnded is emitted when a PC's sleep actually clears (the PC was
// sleeping). Reason carries which path woke them, matching v1's three reasons:
//
//   - "manual" — the player hit Wake (the /pc/wake route, sim.WakePC).
//   - "auto"   — the sleep sweep woke them, as the bed is not theirs any more:
//     checkout, or something moved them out of the room (TendPCSleepers).
//   - "input"  — the player took an action while asleep (touchPCInput), so the
//     action both wakes them and proceeds.
//
// At is the wake instant (UTC).
type PCSleepEnded struct {
	EventBase
	ActorID ActorID
	Reason  string
	At      time.Time
}

func (PCSleepEnded) isSimEvent() {}
