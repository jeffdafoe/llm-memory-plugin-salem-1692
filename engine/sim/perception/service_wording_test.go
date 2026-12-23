package perception

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
)

// service_wording_test.go — LLM-1431: what the buyer and the seller of a mend or a room
// read, on sales a live world makes. service_deposit_test.go has the wright's work and
// the world they share.

// goodsWords are said of a thing that goes into a pack. No line about a service has them.
var goodsWords = []string{"in your pack", "hand it over", "hand them over", "hand over", "to keep", "to consume", "delivered", "goods are"}

func noGoodsWords(t *testing.T, what, line string) {
	t.Helper()
	for _, w := range goodsWords {
		if strings.Contains(line, w) {
			t.Errorf("%s says %q:\n%s", what, w, line)
		}
	}
}

type serviceSale struct {
	name   string
	item   sim.ItemKind
	qty    int
	inDays int  // the first night, counted from today
	lodges bool // Hannah has a room at Lewis's up to tomorrow's checkout
	offer  string
	bought string // the buyer's line after the sale, from "you paid"
	trail  string // the seller's own record of what he did; "" when nothing is done yet
}

// serviceSales lists each way a mend or a room is sold.
func serviceSales() []serviceSale {
	const done = " That deal is done — don't offer for it again"
	later := time.Now().UTC().AddDate(0, 0, 3).Format("Mon Jan 2")
	return []serviceSale{
		{name: "mending", item: "mending", qty: 1, offer: "1 mending",
			bought: "1 mending; your clothes are mended, good as new." + done, trail: "You mended Hannah Boggs's clothes"},
		{name: "a room tonight", item: "nights_stay", qty: 1, offer: "1 night's stay",
			bought: "1 night's stay; the room is yours now." + done, trail: "You showed Hannah Boggs to a room for 1 night's stay"},
		{name: "a room for three nights", item: "nights_stay", qty: 3, offer: "3 night's stay",
			bought: "3 night's stay; the room is yours now." + done, trail: "You showed Hannah Boggs to a room for 3 night's stay"},
		{name: "a room tomorrow", item: "nights_stay", qty: 1, inDays: 1, offer: "1 night's stay, booked ahead for tomorrow night",
			bought: "1 night's stay; your room is booked for tomorrow night, and Lewis Walker will check you in then. You've already booked it, so don't offer for it again"},
		{name: "a room later, two nights", item: "nights_stay", qty: 2, inDays: 3, offer: "2 night's stay, booked ahead from the night of " + later,
			bought: "2 night's stay; your room is booked from the night of " + later + ", and Lewis Walker will check you in then. You've already booked it, so don't offer for it again"},
		{name: "the night after her stay", item: "nights_stay", qty: 1, inDays: 1, lodges: true, offer: "1 night's stay, booked ahead for tomorrow night",
			bought: "1 night's stay; it follows straight on from your stay, so you keep the room you have. You've already paid for it, so don't offer for it again"},
	}
}

// TestServiceSale_BothSides sells each of them, and pins the seller's offer line, the
// buyer's settled line and the seller's trail.
func TestServiceSale_BothSides(t *testing.T) {
	for _, tc := range serviceSales() {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildServiceWorld(t)
			defer stop()
			now := time.Now().UTC()
			today := now.Truncate(24 * time.Hour)
			send(t, w, func(world *sim.World) (any, error) { return sim.EnsureColocatedHuddle("hannah", now).Fn(world) })
			send(t, w, func(world *sim.World) (any, error) {
				cascade.RegisterActionLog(context.Background(), world) // the seller's trail reads the real log
				world.Settings.Location = time.UTC                     // the nights below are UTC dates
				world.Settings.LodgingCheckOutHour = 11
				if tc.lodges {
					checkout := sim.ComputeLodgerUntil(today, 1, 11, time.UTC)
					world.Actors["hannah"].RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{
						{RoomID: 1, Source: sim.AccessSourceLedger}: {RoomID: 1, Source: sim.AccessSourceLedger, LedgerID: 5, ExpiresAt: &checkout, Active: true},
					}
				}
				world.PayLedger[77] = &sim.PayLedgerEntry{
					ID: 77, BuyerID: "hannah", SellerID: "lewis", ItemKind: tc.item, Qty: tc.qty, Amount: 16,
					ConsumerIDs: []sim.ActorID{"hannah"}, State: sim.PayLedgerStatePending, ReadyBy: today.AddDate(0, 0, tc.inDays),
					HuddleID: world.Actors["hannah"].CurrentHuddleID, CreatedAt: now, ExpiresAt: now.Add(3 * time.Minute),
				}
				return nil, nil
			})
			offers := promptSection(combinedPrompt(Render(Build(w.Published(), "lewis", nil), DefaultRenderConfig())), "## Offers awaiting your decision")
			if want := "1. Hannah Boggs offers 16 coins for " + tc.offer + " (offer id 77)\n"; !strings.Contains(offers, want) {
				t.Errorf("the seller wants the line\n%s\ngot\n%s", want, offers)
			}

			state := send(t, w, func(world *sim.World) (any, error) { return sim.AcceptPay("lewis", 77, now).Fn(world) })
			if state != sim.PayLedgerStateAccepted {
				t.Fatalf("accept left the offer %v", state)
			}
			section := settledSection(w)
			if want := "1. Lewis Walker accepted your offer — you paid 16 coins for " + tc.bought + " (offer id 77)."; !strings.Contains(section, want) {
				t.Errorf("the buyer wants the line\n%s\ngot\n%s", want, section)
			}
			noGoodsWords(t, "the buyer's settled line", section)

			snap := w.Published()
			if o := snap.Orders[77]; o == nil || (o.State == sim.OrderStateDelivered) != (tc.trail != "") {
				t.Fatalf("order = %+v, want it closed = %v", o, tc.trail != "")
			}
			prompt := combinedPrompt(Render(Build(snap, "lewis", nil), DefaultRenderConfig()))
			if tc.trail == "" {
				if strings.Contains(prompt, "## What you've recently done") {
					t.Errorf("the seller has done nothing yet:\n%s", promptSection(prompt, "## What you've recently done"))
				}
				return
			}
			trail := promptSection(prompt, "## What you've recently done")
			if !strings.Contains(trail, "- "+tc.trail+" (") {
				t.Errorf("the seller wants the trail line\n%s\ngot\n%s", tc.trail, trail)
			}
			noGoodsWords(t, "the seller's trail", trail)
		})
	}
}

// TestNoServiceLineSpeaksOfGoods renders every line about a sale for every kind of
// service in every state, also a service that no arm knows, and looks for goods words.
func TestNoServiceLineSpeaksOfGoods(t *testing.T) {
	services := []sim.ServiceKind{sim.ServiceRoom, sim.ServiceMending, sim.ServiceWrightWork, sim.ServiceOther}
	for _, service := range services {
		for _, qty := range []int{1, 3} {
			var settled []ResolvedOfferView
			base := ResolvedOfferView{LedgerID: 77, SellerName: "Lewis Walker", Item: "thing", Qty: qty, Amount: 4, Accepted: true, Service: service}
			switch service {
			case sim.ServiceWrightWork:
				for _, work := range []OrderedWorkView{{}, {Deposit: 2}, {Done: true}} {
					v := base
					v.Work = &work
					settled = append(settled, v)
				}
			case sim.ServiceRoom:
				for _, booking := range []*RoomBookingView{nil, {Night: "tomorrow night"}, {Night: "tomorrow night", StaysOn: true}} {
					v := base
					v.Booking, v.DeliveryPending, v.RoomGiven = booking, booking != nil, booking == nil
					settled = append(settled, v)
				}
				settled = append(settled, base) // the order is not in the snapshot
			default:
				pending := base
				pending.DeliveryPending = true
				settled = append(settled, base, pending)
			}
			for _, v := range settled {
				var b strings.Builder
				renderRecentlyResolvedOffersFromMe(&b, []ResolvedOfferView{v}, nil)
				noGoodsWords(t, fmt.Sprintf("settled %s %+v", service, v), b.String())
				if !strings.Contains(b.String(), "don't offer for it again (offer id 77).") {
					t.Errorf("settled %s does not stop a second purchase:\n%s", service, b.String())
				}
			}
			for _, consumeNow := range []bool{false, true} {
				var b strings.Builder
				renderPayOffers(&b, []sim.PayOfferWarrantReason{{LedgerID: 77, Buyer: "hannah", Item: "thing", Qty: qty, Amount: 4, Service: service, ConsumeNow: consumeNow}},
					func(sim.ActorID) string { return "Hannah Boggs" }, nil, nil, nil, nil)
				noGoodsWords(t, "offered "+string(service), b.String())
			}
			for _, r := range []sim.ServeHandoverWarrantReason{{}, {PaidAhead: true}} {
				r.ItemKind, r.Qty, r.Amount, r.Service = "thing", qty, 4, service
				if service == sim.ServiceWrightWork {
					r.PaidAhead = true // it is never done at the sale
				}
				noGoodsWords(t, "handover "+string(service), renderServeHandoverWarrantLine(1, "Hannah Boggs", r, nil, nil))
			}
		}
	}
}

// TestServeHandover_Services pins the seller's line when a buyer takes his posted price.
// Goods and the wright's work are in TestServeHandover_WorkDeposit and render_test.go.
func TestServeHandover_Services(t *testing.T) {
	for _, tc := range []struct {
		r    sim.ServeHandoverWarrantReason
		want string
	}{
		{sim.ServeHandoverWarrantReason{ItemKind: "mending", Qty: 1, Amount: 4, Service: sim.ServiceMending},
			"1. Hannah Boggs paid you 4 coins for 1 mending. Their clothes are mended already; answer them with a word.\n"},
		{sim.ServeHandoverWarrantReason{ItemKind: "room", Qty: 1, Amount: 1, Service: sim.ServiceRoom},
			"1. Hannah Boggs paid you 1 coin for 1 room. The room is theirs already; answer them with a word.\n"},
		{sim.ServeHandoverWarrantReason{ItemKind: "room", Qty: 1, Amount: 4, Service: sim.ServiceRoom, PaidAhead: true},
			"1. Hannah Boggs paid you 4 coins in advance for 1 room. Answer them with a word.\n"},
		{sim.ServeHandoverWarrantReason{ItemKind: "haircut", Qty: 1, Amount: 4, Service: sim.ServiceOther},
			"1. Hannah Boggs paid you 4 coins for 1 haircut. Answer them with a word.\n"},
	} {
		if got := renderServeHandoverWarrantLine(1, "Hannah Boggs", tc.r, nil, nil); got != tc.want {
			t.Errorf("got  %q\nwant %q", got, tc.want)
		}
	}
}

// TestSettledOffer_LapsedBooking: a booking that ran out has its own notice, so the
// settled line does not call the room booked or the guest's.
func TestSettledOffer_LapsedBooking(t *testing.T) {
	snap, _, _ := guestAfterRoomSale(1)
	snap.Orders[77].State = sim.OrderStateExpired
	if got := buildRecentlyResolvedOffersFromMe(snap, "ezekiel", snap.Actors["ezekiel"]); len(got) != 0 {
		t.Errorf("views = %+v, want none", got)
	}
}

// Without the order of the sale nothing shows that the guest has the room.
func TestSettledOffer_RoomWithoutItsOrder(t *testing.T) {
	snap, _, _ := guestAfterRoomSale(0)
	snap.Orders = nil
	var b strings.Builder
	renderRecentlyResolvedOffersFromMe(&b, buildRecentlyResolvedOffersFromMe(snap, "ezekiel", snap.Actors["ezekiel"]), nil)
	if out := b.String(); !strings.Contains(out, "; it is paid for. That deal is done") || strings.Contains(out, "yours") {
		t.Errorf("got\n%s", out)
	}
}

// A guest's own list of orders names the booked night, and a missed check-in is not
// goods undelivered. Goods keep their lines (TestRenderPendingDeliveriesToMe_OverdueSplit).
func TestOrdersWaitingOn_Room(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for days, want := range map[int]string{
		3:  "- #5: John Ellis owes you 1 night's stay — booked for Fri Dec 25\n",
		0:  "- #5: John Ellis owes you 1 night's stay\n",
		-1: "- #5: John Ellis owes you 1 night's stay — booked for Mon Dec 21, and you have not been checked in\n",
	} {
		var b strings.Builder
		renderPendingDeliveriesToMe(&b, []OrderView{{ID: 5, Room: true, Item: "nights_stay", QtyNoun: "night's stay", Qty: 1, SellerName: "John Ellis", ReadyBy: today.AddDate(0, 0, days)}}, today, today.Add(10*time.Hour))
		if !strings.Contains(b.String(), want) {
			t.Errorf("%d days ahead: want %q, got\n%s", days, want, b.String())
		}
	}
}

func TestNightPhrase(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for days, want := range map[int]string{-1: "the night of Mon Dec 21", 0: "tonight", 1: "tomorrow night", 3: "the night of Fri Dec 25"} {
		if got := nightPhrase(today.AddDate(0, 0, days), today); got != want {
			t.Errorf("%d days ahead = %q, want %q", days, got, want)
		}
	}
	if got := nightPhrase(time.Time{}, today); got != "the night agreed" {
		t.Errorf("no date = %q", got)
	}
}
