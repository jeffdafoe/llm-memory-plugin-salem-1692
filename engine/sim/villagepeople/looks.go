package villagepeople

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// looks.go dresses a person from the layers of the character rig, the ones that the
// character creator uses. A colour is a place in the list of its slot in the client's
// dye_palettes.gd: c3 is the slot of most clothes, c4 of linen, leather and hats.
//
// The colours were picked by eye with Jeff (LLM-1555): the greys, browns and soft
// dyes that our own villagers wear. The bright ones look wrong on a whole skirt.

// lookWords are what a line in characters.md may ask of a look, besides a word of
// hairWords. A woman's coif may still cover her hair, as it does on Hannah Boggs.
var lookWords = []string{"full hair", "no beard", "spectacles"}

// hairWords are the colours of hair that a line may ask for, one at most.
var hairWords = map[string][]int{
	"white hair": whiteHair,
	"grey hair":  greyHair,
	"fair hair":  fairHair,
	"dark hair":  darkHair,
	"red hair":   redHair,
}

var (
	greyHair  = []int{1, 2, 3}
	whiteHair = []int{58}
	fairHair  = []int{27, 31}
	darkHair  = []int{37}
	redHair   = []int{39}
	youngHair = []int{36, 36, 36, 36, 37, 37, 37, 37, 27, 27, 29, 29, 31, 39} // mostly brown

	skins      = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	linens     = []int{0, 24, 25, 26}
	aloneShirt = []int{24, 25, 26, 28} // a shirt with nothing over it
	leathers   = []int{36, 37, 59}
	hatFelts   = []int{3, 36, 37, 59}
	undyed     = []int{0, 1, 3, 20, 28, 32, 48}
	dyed       = []int{2, 2, 7, 11, 21, 22, 22, 23, 24, 26, 48}
	breeches   = []int{1, 2, 3, 20, 28, 32, 48}
	cloaks     = []int{1, 2, 3, 20, 32} // not 29, the constable's of our village
)

// person is what dress needs to know.
type person struct {
	trade Trade
	woman bool
	age   int
	notes []string // of the character
}

// outfit is what somebody wears, layer to colours.
type outfit map[string]map[string]int

func one[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

func chance(r *rand.Rand, p float64) bool { return r.Float64() < p }

func dress(r *rand.Rand, p person) outfit {
	o := outfit{"body": {"skin": one(r, skins)}, "shirt": {"c4": one(r, linens)}}
	hair := hairColour(r, p)
	if p.woman {
		dressWoman(r, p, o, hair)
	} else {
		dressMan(r, p, o, hair)
	}
	if slices.Contains(p.notes, "spectacles") {
		o["spectacles"] = map[string]int{"tool_metal": 3}
	}
	return o
}

func hairColour(r *rand.Rand, p person) int {
	for _, note := range p.notes {
		if ramps, ok := hairWords[note]; ok {
			return one(r, ramps)
		}
	}
	switch {
	case p.age > 55:
		return one(r, slices.Concat(greyHair, whiteHair))
	case p.age > 45 && chance(r, 0.25):
		return one(r, greyHair)
	default:
		return one(r, youngHair)
	}
}

// cloth is a colour of clothes, never one of not.
func cloth(r *rand.Rand, not ...int) int {
	from := undyed
	if chance(r, 0.45) {
		from = dyed
	}
	return one(r, slices.DeleteFunc(slices.Clone(from), func(c int) bool { return slices.Contains(not, c) }))
}

func dressMan(r *rand.Rand, p person, o outfit, hair int) {
	low := one(r, breeches)
	o["breeches"] = map[string]int{"c3": low}
	outdoors := slices.Contains([]Trade{Smith, Iron, Constable, Farmer, Miller, Wright, Worker, Lamps}, p.trade)
	if outdoors && chance(r, 0.6) {
		o[one(r, []string{"boots", "cuffed_boots"})] = map[string]int{"c4": one(r, leathers)}
	} else {
		o["stockings"] = map[string]int{"c3": one(r, []int{0, 1, 2, 28})}
		o["shoes"] = map[string]int{"c4": one(r, leathers)}
	}

	styles := []string{"hair", "hair_cropped", "hair_bushy", "hair_bound", "hair_bob"}
	if p.age > 50 && !slices.Contains(p.notes, "full hair") {
		styles = []string{"hair_balding", "hair", "hair_cropped"}
	}
	o[one(r, styles)] = map[string]int{"hair": hair}
	bearded := 0.25
	if p.age > 50 {
		bearded = 0.6
	}
	if chance(r, bearded) && !slices.Contains(p.notes, "no beard") {
		o[one(r, []string{"beard", "beard_short"})] = map[string]int{"hair": hair}
	}

	if chance(r, 0.75) {
		o["waistcoat"] = map[string]int{"c3": cloth(r, low)}
	} else {
		o["shirt"] = map[string]int{"c4": one(r, aloneShirt)}
		o["belt"] = map[string]int{"c3": one(r, []int{3, 28, 32}), "tool_metal": 1}
	}

	switch {
	case p.trade == Constable: // the coat and tall hat of his office
		c := map[string]int{"c3": one(r, cloaks)}
		o["cloak_back"], o["cloak"], o["cape"] = c, c, c
		o["hat_felt"] = map[string]int{"c4": one(r, hatFelts), "c3": one(r, []int{1, 3, 28})}
		return
	case chance(r, 0.3):
		o["neckerchief"] = map[string]int{"c4": one(r, linens)}
	}
	switch {
	case p.trade == Farmer:
		o["hat_straw"] = map[string]int{"c4": 26, "c3": one(r, []int{3, 28, 29})}
	case !slices.Contains([]Trade{Smith, Iron, Tavern}, p.trade) && chance(r, 0.3):
		o[one(r, []string{"hat_soft", "hat_low"})] = map[string]int{"c4": one(r, hatFelts), "c3": one(r, []int{1, 3, 28})}
	}
}

func dressWoman(r *rand.Rand, p person, o outfit, hair int) {
	o["shoes"] = map[string]int{"c4": one(r, leathers)}
	low := cloth(r)
	top := low
	if chance(r, 0.5) {
		top = cloth(r)
	}
	o["skirt"] = map[string]int{"c3": low}
	o["bodice"] = map[string]int{"c3": top}
	if chance(r, 0.4) {
		o["coif"] = map[string]int{"c4": one(r, []int{0, 25, 26})}
	} else {
		styles := []string{"hair_bound"}
		if p.age < 40 {
			styles = []string{"hair_bound", "hair_bound", "hair_bob", "hair_long"}
		}
		o[one(r, styles)] = map[string]int{"hair": hair}
	}
	switch {
	case p.trade == Crier || chance(r, 0.15):
		o["cape"] = map[string]int{"c3": cloth(r)}
	case chance(r, 0.6):
		o["neckerchief"] = map[string]int{"c4": one(r, linens)}
	}
	if p.trade == Washer {
		o["apron"] = map[string]int{"c4": 26}
	}
}

// head is the hair or the coif of an outfit. The two loose cuts look the same at
// game size, so they count as one.
func (o outfit) head() string {
	for layer := range o {
		if layer == "coif" || strings.HasPrefix(layer, "hair") {
			return sameHead(layer)
		}
	}
	return ""
}

func sameHead(layer string) string {
	if layer == "hair_bob" {
		return "hair"
	}
	return layer
}

// chest is the garment and the colour that one sees first at game size.
func (o outfit) chest() [2]int {
	for i, layer := range []string{"cape", "waistcoat", "bodice"} {
		if ramps, ok := o[layer]; ok {
			return [2]int{i, ramps["c3"]}
		}
	}
	return [2]int{3, o["shirt"]["c4"]}
}

// tone is how a person is told from the others across the village.
type tone struct {
	head  string
	chest [2]int
}

func (o outfit) tone() tone { return tone{o.head(), o.chest()} }

func (o outfit) pieces() []sim.OutfitPiece {
	var out []sim.OutfitPiece
	for layer, ramps := range o {
		out = append(out, sim.OutfitPiece{Layer: layer, Ramps: ramps})
	}
	return out // sim.OutfitLayers sorts them
}
