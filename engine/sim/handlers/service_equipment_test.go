package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// service_equipment_test.go — LLM-1092. The wright's job tools are advertised
// exactly with the rounds cue's start line (WrightRounds.Start), the tool
// decodes no arguments, and accept_pay's result for a booked job says the work
// is owed and where — not "the sale is settled".

// TestGateTools_WrightJobToolsOnlyWithStartLine — service_equipment rides an
// equipment start line, repair rides a repair start line, and neither rides a
// job he cannot start (short of material, or away from it).
func TestGateTools_WrightJobToolsOnlyWithStartLine(t *testing.T) {
	r := NewRegistry()
	if err := RegisterRepair(r); err != nil {
		t.Fatalf("RegisterRepair: %v", err)
	}
	if err := RegisterServiceEquipment(r); err != nil {
		t.Fatalf("RegisterServiceEquipment: %v", err)
	}
	equipJob := &perception.WrightJobView{Business: "Blacksmith", Need: 1, Have: 1, Here: true}
	repairJob := &perception.WrightJobView{Business: "Blacksmith", Repair: true, Need: 5, Have: 5, Here: true}
	cases := []struct {
		name               string
		rounds             *perception.WrightRoundsView
		wantEquip, wantRep int
	}{
		{"no rounds", nil, 0, 0},
		{"equipment start", &perception.WrightRoundsView{Start: equipJob}, 1, 0},
		{"repair start", &perception.WrightRoundsView{Start: repairJob}, 0, 1},
		{"short of material", &perception.WrightRoundsView{Short: &perception.WrightMaterialBuyView{Qty: 1}}, 0, 0},
		{"walk to the job", &perception.WrightRoundsView{WalkTo: repairJob}, 0, 0},
	}
	for _, c := range cases {
		got := specNameSet(gateTools(r, perception.Payload{ActorID: "lewis", WrightRounds: c.rounds}, nil))
		if got[serviceEquipmentToolName] != c.wantEquip || got["repair"] != c.wantRep {
			t.Errorf("%s: service_equipment %d repair %d, want %d and %d",
				c.name, got[serviceEquipmentToolName], got["repair"], c.wantEquip, c.wantRep)
		}
	}
}

// TestDecodeServiceEquipmentArgs — no arguments: empty and "{}" decode, a field
// or trailing data is refused.
func TestDecodeServiceEquipmentArgs(t *testing.T) {
	for _, ok := range []string{"", "{}", " { } "} {
		if _, err := DecodeServiceEquipmentArgs(json.RawMessage(ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{`{"business":"Blacksmith"}`, `{} {}`, `[]`} {
		if _, err := DecodeServiceEquipmentArgs(json.RawMessage(bad)); err == nil {
			t.Errorf("%q decoded; want a refusal", bad)
		}
	}
}

// TestAcceptSettleLead_WrightJob — a booked job reads as owed work, with the
// coin taken, the balance to come, where the work is done and what it takes.
func TestAcceptSettleLead_WrightJob(t *testing.T) {
	got := acceptSettleLead(payResponseResult{
		State: sim.PayLedgerStateAccepted,
		WrightJob: &sim.WrightJobTaken{OrderID: 51, BuyerName: "Ezekiel Crane", Work: "mend the Blacksmith",
			Charged: 6, BalanceDue: 10, Need: 5, Noun: "nails", Have: 2},
	})
	for _, want := range []string{
		"You've taken Ezekiel Crane's deposit of 6 coins, with up to 10 coins more to come from them when the work is done, as much as they have then.",
		"The work is not done yet — you owe it as order #51: mend the Blacksmith, on site, with 5 nails (you have 2 — get the rest first).",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lead lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "settled") {
		t.Errorf("a booked job must not read as settled:\n%s", got)
	}

	// A job that takes two things names both, and the one he lacks.
	job := sim.WrightJobTaken{OrderID: 51, BuyerName: "Ezekiel Crane", Work: "mend the Blacksmith",
		Need: 2, Noun: "boards", Have: 1, Takes: "5 nails and 2 boards"}
	if got, want := wrightJobTakenLead(job), "on site, with 5 nails and 2 boards (you have 1 of the 2 boards — get the rest first). "; !strings.HasSuffix(got, want) {
		t.Errorf("lead %q, want it to end %q", got, want)
	}
	job.Have = 2
	if got, want := wrightJobTakenLead(job), "with 5 nails and 2 boards (you have them). "; !strings.HasSuffix(got, want) {
		t.Errorf("lead %q, want it to end %q", got, want)
	}
}

// code_review round 1: the buyer's settle line for a booked service says a
// deposit is a deposit, with the rest taken as far as the purse holds then, and
// a full prepay is complete.
func TestSettledPayContent_ServiceBooked(t *testing.T) {
	deposit := settledPayContent(PayWithItemArgs{Seller: "Lewis Walker", Item: "business_repair", Qty: 1, Amount: 16},
		sim.PayWithItemResult{State: sim.PayLedgerStateAccepted, SellerName: "Lewis Walker", ServiceBooked: true, BalanceDue: 8}, "")
	if strings.Contains(deposit, "Payment is complete") || !strings.Contains(deposit, "Your deposit is paid.") ||
		!strings.Contains(deposit, "Up to 8 coins more will be taken from your purse when the work is done, as much as you have then.") {
		t.Errorf("deposit settle line:\n%s", deposit)
	}
	full := settledPayContent(PayWithItemArgs{Seller: "Lewis Walker", Item: "business_repair", Qty: 1, Amount: 16},
		sim.PayWithItemResult{State: sim.PayLedgerStateAccepted, SellerName: "Lewis Walker", ServiceBooked: true}, "")
	if !strings.Contains(full, "Payment is complete.") {
		t.Errorf("full prepay settle line:\n%s", full)
	}
}
