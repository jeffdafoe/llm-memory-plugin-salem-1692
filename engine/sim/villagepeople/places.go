package villagepeople

import (
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// Trade is what a person of the starter village does, by our own word for it. The
// engine knows a trade by role, attributes and work structure, and none of those
// change here.
type Trade string

const (
	Tavern    Trade = "tavern"
	Inn       Trade = "inn"
	Store     Trade = "store"
	Smith     Trade = "smith"
	Iron      Trade = "iron"
	Herbs     Trade = "herbs"
	Constable Trade = "constable"

	Dairy  Trade = "dairy"
	Farmer Trade = "farmer"
	Miller Trade = "miller"
	Wright Trade = "wright"
	Worker Trade = "worker"
	Crier  Trade = "crier"
	Washer Trade = "washer"
	Lamps  Trade = "lamps"
	None   Trade = ""
)

// writtenTrades are the trades whose person has an llm-memory-api account of his
// own, and so a written character.
var writtenTrades = []Trade{Tavern, Inn, Store, Smith, Iron, Herbs, Constable}

// place is one of the 25 people of the starter village: who he is in the game's
// data, and what a new person in his place keeps. places_test.go holds this table
// to migrations/starter.sql.
type place struct {
	Actor sim.ActorID
	Trade Trade
	// Kin share a surname. The word is only a label for the group.
	Kin string
	// Woman is for a person without a written character. A character brings its own.
	Woman bool
	// OurAgent is the llm-memory-api account of our own villager in this place, "" for one
	// without an account of his own. The new person's account gets its settings.
	OurAgent string
	// OurHead is the hair or coif of our own villager in this place. The new person
	// with a written character does not wear it, so that he does not look like ours.
	OurHead string
}

var places = []place{
	{Actor: "019da6b2-7074-7b19-ab19-89b6fc3a29a1", Trade: Tavern, Kin: "tavern", OurAgent: "zbbs-john-ellis", OurHead: "hair"},
	{Actor: "70419d0c-3668-428c-8bd8-633993c3aa60", Trade: Inn, Kin: "inn", OurAgent: "zbbs-hannah-boggs", OurHead: "coif"},
	{Actor: "019dcac2-e78a-715e-91b7-101f339b0891", Trade: Store, Kin: "store", OurAgent: "zbbs-josiah-thorne", OurHead: "hair_balding"},
	{Actor: "019da6f9-1b4c-7dda-bb6b-3248cdafb2c4", Trade: Smith, Kin: "smith", OurAgent: "zbbs-ezekiel-crane", OurHead: "hair_cropped"},
	{Actor: "5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f", Trade: Iron, Kin: "iron", OurAgent: "zbbs-malcolm-reid", OurHead: "hair_balding"},
	{Actor: "019dbcec-1149-7149-8a49-2cdb54680b86", Trade: Herbs, Kin: "herbs", OurAgent: "zbbs-prudence-ward", OurHead: "hair_bound"},
	{Actor: "4561da54-eb08-46c8-8f05-ddc0aadaebff", Trade: Constable, Kin: "constable", OurAgent: "zbbs-gideon-marsh", OurHead: "hair"},

	{Actor: "019da6af-c8c9-7eb8-aead-759142785789", Trade: Dairy, Kin: "dairy", Woman: true},
	{Actor: "019da6ae-3376-73fc-8872-1cbb3ada1c78", Trade: Farmer, Kin: "farm"},
	{Actor: "019da6a7-2306-7d57-8747-0a49581d0467", Trade: Washer, Kin: "farm", Woman: true},
	{Actor: "019da6b7-a853-79fb-91eb-645e5d9915c1", Trade: Miller, Kin: "mill"},
	{Actor: "019da6be-d36d-789e-9bf1-580f9982ecb9", Trade: Worker, Kin: "mill", Woman: true},
	{Actor: "019da6d4-24d2-7461-88b0-72b2b288bd5c", Trade: Wright, Kin: "wright"},
	{Actor: "019da6d0-ef1b-7e27-9163-37a3f2ce5bb0", Trade: Worker, Kin: "wright"},
	{Actor: "019da6d3-5038-79cc-a09a-1a3356bda342", Trade: Worker, Kin: "wright", Woman: true},
	{Actor: "019da6d7-98fc-738d-859e-5614bae1b2d0", Trade: Worker, Kin: "wright", Woman: true},
	{Actor: "019da6b5-3143-71e0-9f47-6bf3af456524", Trade: Worker, Kin: "two"},
	{Actor: "019da6b4-57cb-714d-a35a-27457d37c938", Trade: None, Kin: "two", Woman: true},
	{Actor: "019dcaf9-1d10-73b8-a4a5-1debc3f2992e", Trade: Worker, Kin: "alone"},
	{Actor: "019da72e-9300-791e-a3a9-2d460013a669", Trade: Crier, Kin: "lodger", Woman: true},
	{Actor: "019da73b-4820-7700-9a77-de8ef9123803", Trade: Lamps, Kin: "lamps"},
	{Actor: "019da738-b31f-72da-b4dd-dd0a382cfc07", Trade: None, Kin: "lamps", Woman: true},
	{Actor: "019da739-6d4d-7f80-bd58-eef4d5f83a31", Trade: None, Kin: "lamps", Woman: true},
	{Actor: "019da6c5-209a-79eb-89a9-d154569ea579", Trade: None, Kin: "couple", Woman: true},
	{Actor: "019da6c5-ee74-7206-9662-5795f9c0cd56", Trade: None, Kin: "couple"},
}

// building is a building whose name has a person's name in it. Of is that person,
// and Name makes the building's name out of his.
type building struct {
	ID   sim.StructureID
	Of   sim.ActorID
	Name func(first, last string) string
}

func residence(_, last string) string  { return last + " Residence" }
func farm(_, last string) string       { return last + " Farm" }
func apothecary(_, last string) string { return last + " Apothecary" }
func workshop(first, _ string) string  { return first + "'s Workshop" }

var buildings = []building{
	{"019d98b0-a5e5-7117-8a8e-9551e152eb33", placeOf(Store), residence},
	{"019d9dd1-4246-7e87-bb4f-9755d3165aa2", placeOf(Dairy), residence},
	{"019d9dd1-b776-7869-a6ff-d319f72d2278", "019da6b5-3143-71e0-9f47-6bf3af456524", residence},
	{"019d9dd1-f7f4-7a51-be78-eaf1393863f7", placeOf(Miller), residence},
	{"019d9dd2-4562-7403-8b2c-177bedbcaa8f", placeOf(Constable), residence},
	{"019d9dd2-846d-7648-90ed-0744921c130f", "019da6c5-ee74-7206-9662-5795f9c0cd56", residence},
	{"019d9dd2-cb59-7887-ac76-1f24b3f24baa", placeOf(Wright), residence},
	{"019d9dd3-9a1a-7314-a4f8-417bdb148d0a", placeOf(Farmer), residence},
	{"019da653-985d-7d6b-886f-6520b275655e", placeOf(Lamps), residence},
	{"019dbcdb-4004-7991-9387-5b4cbf026eb0", placeOf(Herbs), residence},
	{"e9ef7763-c980-4174-bab3-b85b92d1fcac", placeOf(Iron), residence},
	{"f408836e-a2e2-4f7f-8528-ec40be681a17", "019dcaf9-1d10-73b8-a4a5-1debc3f2992e", residence},
	{"019e138d-724b-75d8-9374-9d931ebc93cd", placeOf(Dairy), farm},
	{"019e1390-0639-7bf6-8b66-08f95414079c", placeOf(Farmer), farm},
	{"019dc1d5-3fe1-76fe-bc39-5d554b9bc61c", placeOf(Herbs), apothecary},
	{"019e0e3c-56fb-71a2-96b3-0f0740b6077b", placeOf(Wright), workshop},
}

// placeOf is the person of a trade that only one person has.
func placeOf(t Trade) sim.ActorID {
	var found sim.ActorID
	for _, p := range places {
		if p.Trade != t {
			continue
		}
		if found != "" {
			panic("sim/villagepeople: more than one " + string(t))
		}
		found = p.Actor
	}
	return found
}

// title is what stands before the name of a person with an office.
func (p place) title() string {
	if p.Trade == Constable {
		return "Constable "
	}
	return ""
}

func splitName(name string) (first, last string) {
	first, last, _ = strings.Cut(name, " ")
	return first, last
}
