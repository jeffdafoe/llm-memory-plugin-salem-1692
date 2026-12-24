// Package villagepeople draws the people of a new village: other names, looks and
// characters than those of our own villagers (LLM-1555). A new install starts with a
// copy of our village, and without this two villages would have the same man twice.
//
// Everybody keeps his place: the actor id, the trade, the home, the hours and the
// stock. So every trade stays filled, whoever is drawn. The same seed always gives
// the same people, as long as the lists in this package do not change. An install
// must therefore keep the result, not only the seed.
//
// characters.md has the written characters, names.go the names, looks.go the clothes
// and places.go the people and buildings of the starter village.
package villagepeople

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// agentPrefix begins the account name of a villager on llm-memory-api, which reads
// his own name out of the rest: zbbs-john-ellis is John Ellis. So the account must
// have the name that he has in the village, without his title.
const agentPrefix = "zbbs-"

// maxLooks is how often drawLook tries to find a look that nobody else has.
const maxLooks = 500

// Village is everybody of a new village. It is written to a file at install.
type Village struct {
	Seed      uint64     `json:"seed"`
	People    []Person   `json:"people"`
	Buildings []Building `json:"buildings"`
}

// Person is one villager, new in the place of one of ours.
type Person struct {
	Actor  sim.ActorID     `json:"actor"`
	Trade  Trade           `json:"trade"`
	Name   string          `json:"name"` // with his title, as the village shows it
	Layers json.RawMessage `json:"layers"`
	// Mind is nil for a villager without an account of his own.
	Mind *Mind `json:"mind,omitempty"`
}

// Mind is the account of a villager on llm-memory-api.
type Mind struct {
	Agent        string `json:"agent"`
	Character    string `json:"character"` // the title in characters.md
	Instructions string `json:"instructions"`
}

// Building is the new name of a building that has a person's name in it.
type Building struct {
	Structure sim.StructureID `json:"structure"`
	Name      string          `json:"name"`
}

// Read reads a village's people from the file that they were written to.
func Read(file string) (*Village, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var v Village
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := v.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &v, nil
}

// check refuses a village with a person or a building too few, or with an account that
// is not its person's. The file lies on a server for years.
func (v *Village) check() error {
	if len(v.People) != len(places) || len(v.Buildings) != len(buildings) {
		return fmt.Errorf("%d people and %d buildings, want %d and %d", len(v.People), len(v.Buildings), len(places), len(buildings))
	}
	names, accounts := map[string]bool{}, map[string]bool{}
	for i, p := range v.People {
		pl := places[i]
		name, titled := strings.CutPrefix(p.Name, pl.title())
		switch {
		case p.Actor != pl.Actor || p.Trade != pl.Trade:
			return fmt.Errorf("person %d is not the one of place %s", i+1, pl.Actor)
		case !titled || name == "" || names[name]:
			return fmt.Errorf("%q is not a name for place %s, or two people have it", p.Name, pl.Actor)
		case len(p.Layers) == 0:
			return fmt.Errorf("%s has no look", p.Name)
		case (p.Mind != nil) != (pl.OurAgent != ""):
			return fmt.Errorf("%s has an account and needs none, or needs one", p.Name)
		case p.Mind != nil && (p.Mind.Agent != agentPrefix+sim.Slugify(name) || p.Mind.Instructions == ""):
			return fmt.Errorf("the account %q is not that of %s", p.Mind.Agent, p.Name)
		case p.Mind != nil && accounts[p.Mind.Agent]:
			return fmt.Errorf("two people have the account %q", p.Mind.Agent)
		}
		names[name] = true
		if p.Mind != nil {
			accounts[p.Mind.Agent] = true
		}
	}
	for i, b := range v.Buildings {
		if b.Structure != buildings[i].ID || b.Name == "" {
			return fmt.Errorf("building %d is not %s", i+1, buildings[i].ID)
		}
	}
	return nil
}

// Draw draws the people of a village.
func Draw(seed uint64) (*Village, error) {
	r := rand.New(rand.NewPCG(seed, 1555))
	cast, err := drawCast(r)
	if err != nil {
		return nil, fmt.Errorf("villagepeople: seed %d: %w", seed, err)
	}
	men, women, families := shuffled(r, menNames), shuffled(r, womenNames), shuffled(r, surnames)
	take := func(from *[]string) string {
		name := (*from)[0]
		*from = (*from)[1:]
		return name
	}

	v := &Village{Seed: seed}
	kin := map[string]string{}
	names := map[sim.ActorID]string{}
	worn := map[tone]bool{}
	for _, pl := range places {
		p := person{trade: pl.Trade, woman: pl.Woman, age: 18 + r.IntN(49)}
		c := cast[pl.Trade]
		firsts := &men
		if c != nil {
			p.woman, p.age, p.notes = c.Woman, c.Age, c.Notes
			// A person with a character has no kin in the village, so his surname is
			// his alone.
			for _, note := range c.Notes {
				own, ok := foreignNames[note]
				if !ok {
					continue
				}
				list := []string{one(r, own.First)}
				firsts = &list
				if len(own.Last) > 0 {
					kin[pl.Kin] = one(r, own.Last)
				}
			}
		}
		if p.woman && firsts == &men {
			firsts = &women
		}
		if kin[pl.Kin] == "" {
			kin[pl.Kin] = take(&families)
		}
		name := take(firsts) + " " + kin[pl.Kin]
		names[pl.Actor] = name

		look, err := drawLook(r, p, pl, worn)
		if err != nil {
			return nil, fmt.Errorf("villagepeople: seed %d: %w", seed, err)
		}
		layers, err := sim.OutfitLayers(p.woman, look.pieces())
		if err != nil {
			return nil, fmt.Errorf("villagepeople: seed %d: %w", seed, err)
		}
		drawn := Person{Actor: pl.Actor, Trade: pl.Trade, Name: pl.title() + name, Layers: layers}
		if c != nil {
			drawn.Mind = &Mind{
				Agent:        agentPrefix + sim.Slugify(name),
				Character:    c.Title,
				Instructions: written.instructions(*c, pl.Trade, name),
			}
		}
		v.People = append(v.People, drawn)
	}
	for _, b := range buildings {
		v.Buildings = append(v.Buildings, Building{Structure: b.ID, Name: b.Name(splitName(names[b.Of]))})
	}
	return v, nil
}

// drawCast gives each written trade a character that suits it, nobody twice. At
// least as many characters suit each trade as there are trades (TestEveryTradeHasAChoice),
// so somebody is always left.
func drawCast(r *rand.Rand) (map[Trade]*character, error) {
	left := make([]*character, len(written.Characters))
	for i := range written.Characters {
		left[i] = &written.Characters[i]
	}
	left = shuffled(r, left)
	cast := map[Trade]*character{}
	// In another order each time, so that no trade always has the first choice.
	for _, trade := range shuffled(r, writtenTrades) {
		i := slices.IndexFunc(left, func(c *character) bool { return slices.Contains(c.Suits, trade) })
		if i < 0 {
			return nil, fmt.Errorf("no character is left for the %s", trade)
		}
		cast[trade] = left[i]
		left = slices.Delete(left, i, i+1)
	}
	return cast, nil
}

// drawLook dresses a person so that he is told from everybody drawn before him, and,
// if he has a written character, from our own villager in his place.
func drawLook(r *rand.Rand, p person, pl place, worn map[tone]bool) (outfit, error) {
	for range maxLooks {
		look := dress(r, p)
		if worn[look.tone()] || pl.OurHead != "" && look.head() == sameHead(pl.OurHead) {
			continue
		}
		worn[look.tone()] = true
		return look, nil
	}
	return nil, fmt.Errorf("no look for the %s", pl.Trade)
}

// instructions is the text that a villager's agent has on llm-memory-api.
func (t texts) instructions(c character, trade Trade, name string) string {
	return strings.ReplaceAll(t.Trades[trade], "{name}", name) + "\n\n" + c.Text + "\n\n" + t.Ending + "\n"
}

func shuffled[T any](r *rand.Rand, list []T) []T {
	out := slices.Clone(list)
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}
