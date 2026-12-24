package villagepeople

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/starterfile"
)

// seeds is how many villages the tests draw. A draw takes well under a millisecond.
const seeds = 2000

func mustDraw(t testing.TB, seed uint64) *Village {
	t.Helper()
	v, err := Draw(seed)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// layer is one entry of an npc_sprite row's layers.
type layer struct {
	Sheet  string         `json:"sheet"`
	Ramps  map[string]int `json:"ramps"`
	Behind bool           `json:"behind,omitempty"`
}

func readLayers(t testing.TB, raw []byte) []layer {
	t.Helper()
	var out []layer
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (l layer) name() string {
	name := strings.TrimSuffix(strings.TrimPrefix(l.Sheet, sim.SalemSheetRoot), ".png")
	return strings.TrimSuffix(name, "_curved")
}

func asOutfit(layers []layer) outfit {
	o := outfit{}
	for _, l := range layers {
		o[l.name()] = l.Ramps
	}
	return o
}

// ours is one of our own villagers, as starter.sql has him.
type ours struct {
	Name, Agent, Home string
	Layers            []layer
}

func starterFile(t testing.TB) string {
	t.Helper()
	raw, err := os.ReadFile("../../../migrations/starter.sql")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// ourVillagers are the actors of starter.sql that are people: their look is on the
// character rig, and an animal's is not.
func ourVillagers(t testing.TB) map[sim.ActorID]ours {
	t.Helper()
	file := starterFile(t)
	looks := map[string][]layer{}
	for _, row := range starterfile.Rows(t, file, "npc_sprite") {
		if row["rig"] == sim.SalemRig {
			looks[row["id"]] = readLayers(t, []byte(row["layers"]))
		}
	}
	out := map[sim.ActorID]ours{}
	for _, row := range starterfile.Rows(t, file, "actor") {
		if look := looks[row["sprite_id"]]; look != nil {
			out[sim.ActorID(row["id"])] = ours{row["display_name"], row["llm_memory_agent"], row["home_structure_id"], look}
		}
	}
	return out
}

func untitled(name string) string { return strings.TrimPrefix(name, "Constable ") }

// TestPlacesAreTheStarterVillage: when starter.sql gets another villager, or one
// moves or marries, this says what to change in places.go.
func TestPlacesAreTheStarterVillage(t *testing.T) {
	villagers := ourVillagers(t)
	seen := map[sim.ActorID]bool{}
	for _, p := range places {
		our, ok := villagers[p.Actor]
		if !ok {
			t.Errorf("places.go has %s, who is not in starter.sql", p.Actor)
			continue
		}
		if seen[p.Actor] {
			t.Errorf("%s has two places", our.Name)
		}
		seen[p.Actor] = true

		// An account of his own needs a written character, and the other way round.
		own := strings.HasPrefix(our.Agent, agentPrefix)
		if own != slices.Contains(writtenTrades, p.Trade) || own && p.OurAgent != our.Agent || !own && p.OurAgent != "" {
			t.Errorf("%s: account %q, trade %q, OurAgent %q", our.Name, our.Agent, p.Trade, p.OurAgent)
		}
		if woman := strings.HasSuffix(our.Layers[0].Sheet, "_curved.png"); woman != p.Woman && !slices.Contains(writtenTrades, p.Trade) {
			t.Errorf("%s: Woman is %v", our.Name, p.Woman)
		}
		if head := asOutfit(our.Layers).head(); slices.Contains(writtenTrades, p.Trade) && head != sameHead(p.OurHead) {
			t.Errorf("%s: OurHead is %q, the look has %q", our.Name, p.OurHead, head)
		}
		if p.title()+untitled(our.Name) != our.Name {
			t.Errorf("%s: title is %q", our.Name, p.title())
		}
		_, last := splitName(untitled(our.Name))
		for _, q := range places {
			other := villagers[q.Actor]
			_, otherLast := splitName(untitled(other.Name))
			if family := last == otherLast && our.Home == other.Home; family != (p.Kin == q.Kin) {
				t.Errorf("%s and %s: kin %q and %q", our.Name, other.Name, p.Kin, q.Kin)
			}
		}
	}
	for id, our := range villagers {
		if !seen[id] {
			t.Errorf("%s (%s) has no place in places.go, so every new village would have him", our.Name, id)
		}
	}
}

// TestNoBuildingKeepsAnOldName: each building that is named after one of our villagers
// is in places.go, and gets the name of the right person.
func TestNoBuildingKeepsAnOldName(t *testing.T) {
	villagers := ourVillagers(t)
	named := map[sim.StructureID]building{}
	for _, b := range buildings {
		named[b.ID] = b
	}
	file := starterFile(t)
	found := 0
	for _, table := range []string{"structure", "village_object"} {
		for _, row := range starterfile.Rows(t, file, table) {
			b, ok := named[sim.StructureID(row["id"])]
			if ok {
				found++
				want := b.Name(splitName(untitled(villagers[b.Of].Name)))
				if row["display_name"] == "PW Apothecary" { // our own has her letters
					want = "PW Apothecary"
				}
				// The object of a building may have no name of its own. It shows the
				// structure's then, so it stays blank.
				if row["display_name"] != want && !(table == "village_object" && row["display_name"] == "") {
					t.Errorf("%s: %q is %q by places.go", table, row["display_name"], want)
				}
				continue
			}
			for _, our := range villagers {
				first, last := splitName(untitled(our.Name))
				if name := row["display_name"]; hasWord(name, first) || hasWord(name, last) {
					t.Errorf("%s %q (%s) has the name of %s, and is not in places.go", table, name, row["id"], our.Name)
				}
			}
		}
	}
	if found != 2*len(buildings) {
		t.Errorf("%d rows of the buildings in places.go, want %d", found, 2*len(buildings))
	}
}

func hasWord(text, word string) bool {
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(word) + `\b`).MatchString(text)
}

func TestNames(t *testing.T) {
	taken := map[string]string{}
	for _, our := range ourVillagers(t) {
		first, last := splitName(untitled(our.Name))
		taken[first], taken[last] = our.Name, our.Name
	}
	for _, p := range sim.VisitorPersonas() {
		for _, word := range strings.Fields(p.Name) {
			taken[word] = p.Name
		}
	}
	lists := [][]string{menNames, womenNames, surnames}
	for _, own := range foreignNames {
		lists = append(lists, own.First, own.Last)
	}
	plain := regexp.MustCompile(`^[A-Z][a-z]+$`)
	seen := map[string]bool{}
	for _, name := range slices.Concat(lists...) {
		if who := taken[name]; who != "" {
			t.Errorf("%s is in the name of %s", name, who)
		}
		if seen[name] {
			t.Errorf("%s is there twice", name)
		}
		seen[name] = true
		if !plain.MatchString(name) {
			t.Errorf("%q cannot be read back out of an account's name", name)
		}
	}
}

func TestDrawManySeeds(t *testing.T) {
	villagers := ourVillagers(t)
	agent := regexp.MustCompile(`^zbbs-[a-z]+-[a-z]+$`)
	for seed := range uint64(seeds) {
		v := mustDraw(t, seed)
		if len(v.People) != len(places) || len(v.Buildings) != len(buildings) {
			t.Fatalf("seed %d: %d people, %d buildings", seed, len(v.People), len(v.Buildings))
		}
		names, tones, characters := map[string]bool{}, map[tone]bool{}, map[string]bool{}
		surnameOf, nameOf := map[string]string{}, map[sim.ActorID]string{}
		kinOf := map[string]string{}
		for i, p := range v.People {
			pl, our := places[i], villagers[places[i].Actor]
			if p.Actor != pl.Actor || p.Trade != pl.Trade {
				t.Fatalf("seed %d: %s has another place", seed, p.Name)
			}
			name := strings.TrimPrefix(p.Name, pl.title())
			first, last := splitName(name)
			if names[first] || first == "" || last == "" {
				t.Errorf("seed %d: %q: no name, or a first name that two people have", seed, p.Name)
			}
			names[first] = true
			nameOf[p.Actor] = name
			// Kin and surname go together, both ways.
			if surnameOf[pl.Kin] == "" {
				surnameOf[pl.Kin] = last
			}
			if kinOf[last] == "" {
				kinOf[last] = pl.Kin
			}
			if surnameOf[pl.Kin] != last || kinOf[last] != pl.Kin {
				t.Errorf("seed %d: %s of %q: a surname is one family's, and a family has one", seed, p.Name, pl.Kin)
			}

			o := asOutfit(readLayers(t, p.Layers))
			if tones[o.tone()] {
				t.Errorf("seed %d: %s looks like somebody else", seed, p.Name)
			}
			tones[o.tone()] = true
			checkLook(t, seed, p)

			if (p.Mind != nil) != slices.Contains(writtenTrades, p.Trade) {
				t.Fatalf("seed %d: %s, trade %q: mind %v", seed, p.Name, p.Trade, p.Mind)
			}
			if p.Mind == nil {
				continue
			}
			if o.head() == asOutfit(our.Layers).head() {
				t.Errorf("seed %d: %s has the head of %s", seed, p.Name, our.Name)
			}
			if characters[p.Mind.Character] {
				t.Errorf("seed %d: two people are %q", seed, p.Mind.Character)
			}
			characters[p.Mind.Character] = true
			if !agent.MatchString(p.Mind.Agent) || len(p.Mind.Agent) > 50 || p.Mind.Agent != agentPrefix+sim.Slugify(name) {
				t.Errorf("seed %d: %s has the account %q", seed, p.Name, p.Mind.Agent)
			}
			c := characterCalled(t, p.Mind.Character)
			want := strings.Replace(written.Trades[p.Trade], "{name}", name, 1) + "\n\n" + c.Text + "\n\n" + written.Ending + "\n"
			if p.Mind.Instructions != want || !strings.HasPrefix(want, "You are "+name+", ") {
				t.Errorf("seed %d: %s: %q", seed, p.Name, p.Mind.Instructions)
			}
			if !slices.Contains(c.Suits, p.Trade) {
				t.Errorf("seed %d: %q is the %s", seed, c.Title, p.Trade)
			}
			checkNotes(t, seed, p, c, o)
		}
		for i, b := range v.Buildings {
			of := buildings[i]
			if b.Structure != of.ID || b.Name != of.Name(splitName(nameOf[of.Of])) {
				t.Errorf("seed %d: building %s is %q", seed, b.Structure, b.Name)
			}
		}
		if t.Failed() {
			return
		}
	}
}

func characterCalled(t *testing.T, title string) character {
	t.Helper()
	i := slices.IndexFunc(written.Characters, func(c character) bool { return c.Title == title })
	if i < 0 {
		t.Fatalf("no character is called %q", title)
	}
	return written.Characters[i]
}

// checkNotes: the look and the name do what the character's line asks for.
func checkNotes(t *testing.T, seed uint64, p Person, c character, o outfit) {
	t.Helper()
	first, last := splitName(untitled(p.Name))
	for _, note := range c.Notes {
		ok := true
		if ramps, isHair := hairWords[note]; isHair {
			for layer, colours := range o { // hair and beard. Under a coif there is neither
				if !strings.HasPrefix(layer, "hair") && !strings.HasPrefix(layer, "beard") {
					continue
				}
				if hair, has := colours["hair"]; !has || !slices.Contains(ramps, hair) {
					t.Errorf("seed %d: %s: %s in colour %d", seed, p.Name, layer, hair)
				}
			}
		} else if own, isName := foreignNames[note]; isName {
			ok = slices.Contains(own.First, first) && (own.Last == nil || slices.Contains(own.Last, last))
		} else {
			switch note {
			case "full hair":
				ok = o["hair_balding"] == nil
			case "no beard":
				ok = o["beard"] == nil && o["beard_short"] == nil
			case "spectacles":
				ok = o["spectacles"] != nil
			default:
				t.Fatalf("no check for the note %q", note)
			}
		}
		if !ok {
			t.Errorf("seed %d: %s (%s): not %q", seed, p.Name, c.Title, note)
		}
	}
}

// checkLook holds a look to the character creator's own rules. The tall hat of the
// constable and the apron of the washerwoman are not in the creator, as with ours.
func checkLook(t *testing.T, seed uint64, p Person) {
	t.Helper()
	layers := slices.DeleteFunc(readLayers(t, p.Layers), func(l layer) bool {
		return p.Trade == Constable && l.name() == "hat_felt" || p.Trade == Washer && l.name() == "apron"
	})
	raw, err := json.Marshal(layers)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sim.ValidateFarmerOutfit(raw); err != nil {
		t.Errorf("seed %d: %s: %v", seed, p.Name, err)
	}
}

func TestSameSeedSamePeople(t *testing.T) {
	for seed := range uint64(50) {
		a, _ := json.Marshal(mustDraw(t, seed))
		b, _ := json.Marshal(mustDraw(t, seed))
		if !bytes.Equal(a, b) {
			t.Fatalf("seed %d draws two villages", seed)
		}
	}
}

// TestTwoInstallsHaveDifferentPeople compares each village with the next. A few names
// may meet by chance, and about two of the seven characters do, with other names.
func TestTwoInstallsHaveDifferentPeople(t *testing.T) {
	names, characters, trades := 0, 0, 0
	last := mustDraw(t, seeds)
	for seed := range uint64(seeds) {
		v := mustDraw(t, seed)
		sameNames := 0
		for i, p := range v.People {
			q := last.People[i]
			if p.Name == q.Name && bytes.Equal(p.Layers, q.Layers) {
				t.Errorf("seeds %d and before: %s is the same person", seed, p.Name)
			}
			if p.Mind != nil && p.Mind.Character == q.Mind.Character {
				trades++
			}
			for _, q := range last.People {
				if p.Name == q.Name {
					sameNames++
				}
				if p.Mind != nil && q.Mind != nil && p.Mind.Character == q.Mind.Character {
					characters++
				}
			}
		}
		if sameNames > 4 {
			t.Errorf("seeds %d and before share %d names", seed, sameNames)
		}
		names += sameNames
		last = v
	}
	t.Logf("two villages share %.2f names and %.2f characters, %.2f in the same trade",
		float64(names)/seeds, float64(characters)/seeds, float64(trades)/seeds)
	if characters > 3*seeds {
		t.Errorf("two villages share %.1f of the seven characters", float64(characters)/seeds)
	}
}

// TestLayersAsTheStarterVillageHasThem: OutfitLayers writes our own villagers' looks
// with the sheets, colours and marks that starter.sql has. The order there is the one
// they were written in, so the order is checked by itself below.
func TestLayersAsTheStarterVillageHasThem(t *testing.T) {
	for _, our := range ourVillagers(t) {
		raw, err := sim.OutfitLayers(strings.HasSuffix(our.Layers[0].Sheet, "_curved.png"), asOutfit(our.Layers).pieces())
		if err != nil {
			t.Fatal(err)
		}
		byName := func(a, b layer) int { return strings.Compare(a.Sheet, b.Sheet) }
		got, want := readLayers(t, raw), slices.Clone(our.Layers)
		slices.SortFunc(got, byName)
		slices.SortFunc(want, byName)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %v\nwant %v", our.Name, got, want)
		}
	}
}

// TestLayersAreStacked: the body, then what hangs behind it, then the rest from the
// skin outwards.
func TestLayersAreStacked(t *testing.T) {
	o := outfit{}
	for _, name := range []string{"hat_felt", "cape", "cloak", "waistcoat", "beard", "body", "shirt", "hair", "boots", "breeches", "cloak_back"} {
		o[name] = map[string]int{}
	}
	raw, err := sim.OutfitLayers(false, o.pieces())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range readLayers(t, raw) {
		got = append(got, l.name())
		if l.Behind != (l.name() == "cloak_back") {
			t.Errorf("%s: behind is %v", l.name(), l.Behind)
		}
	}
	want := []string{"body", "cloak_back", "breeches", "boots", "shirt", "waistcoat", "cloak", "cape", "beard", "hair", "hat_felt"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	delete(o, "body")
	if _, err := sim.OutfitLayers(false, o.pieces()); err == nil {
		t.Error("an outfit without a body has no error")
	}
	if _, err := sim.OutfitLayers(false, []sim.OutfitPiece{{Layer: "body"}, {Layer: "crown"}}); err == nil {
		t.Error("an unknown layer has no error")
	}
}
