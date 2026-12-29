package handlers

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// At court the tools of trade, gifts, hiring and lodging are not offered, whatever
// would offer them elsewhere; speech, the way out and the end of a turn are
// (LLM-1323).
func TestGateTools_AtCourt(t *testing.T) {
	r := laborSpeakOnlyRegistry(t)
	for _, register := range []func(*Registry) error{
		RegisterGiveFamily, RegisterLaborFamily, RegisterDeliverOrder, RegisterSendMessenger, RegisterSummon, RegisterTravel,
		RegisterAcceptPay, RegisterDeclinePay, RegisterCounterPay, RegisterWithdrawPay,
	} {
		if err := register(r); err != nil {
			t.Fatal(err)
		}
	}
	// Somebody with every such matter in hand at once. A hire asked of him and a
	// room booked with him ride the same tools.
	p := payOfferPayload(7)
	p.ActorID = "john"
	p.Surroundings = speakAudience()
	p.PendingOffersFromMe = []perception.PendingOfferView{{}}
	p.GiftsForMe = []perception.GiftOfferView{{}}
	p.LaborOffersForMe = []perception.LaborOfferView{{}}
	p.CanSolicitWork = true
	p.Travel = &perception.TravelView{Offers: []perception.TravelChoice{{Village: "Beverly", MaxNights: 1}}}
	p.HireableWorkers = []sim.ActorID{"peer"}
	p.BookedWork = &perception.BookedJobView{LaborID: 4, Other: "peer", WithYou: true}
	p.WageDebts = []perception.WageDebtView{{LaborID: 3, Other: "peer", SubjectOwes: true, Coins: 6, WithYou: true, HasSome: true}}
	p.PendingDeliveriesFromMe = []perception.OrderView{
		{Item: "nights_stay"},
		{Item: "shovel", AbsentRecipientNames: []string{"Elizabeth"}, SetBy: &perception.SetByView{Messenger: "Zechariah Fox"}},
	}

	before := specNameSet(gateTools(r, p, nil))
	p.AtCourt = true
	after := specNameSet(gateTools(r, p, nil))
	for tool := range courtRoomOffTools {
		if before[tool] != 1 {
			t.Errorf("away from court %s is offered %d times; the test proves nothing for it", tool, before[tool])
		}
		if after[tool] != 0 {
			t.Errorf("at court %s is offered", tool)
		}
	}
	for _, tool := range []string{"speak", "move_to", "consume", "done"} {
		if after[tool] != 1 {
			t.Errorf("at court %s is not offered", tool)
		}
	}
}
