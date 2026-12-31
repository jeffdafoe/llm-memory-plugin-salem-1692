package sim

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// journey_village_goods.go — LLM-1683: goods that belong to a village, on the road between two
// villages (village_goods.go has what they are).
//
// Whoever sends such a good says which good of which village it is, and describes it. Whoever gets
// it and does not know it makes an entry in the catalog. The other village can send anything, so:
//
//   - Its words go to our models. Names have the spelling of names, a length, small letters and
//     the name of the village behind them. No other text is taken.
//   - What the good can do is little: it can be carried, eaten and given, and stills no more
//     hunger than our own best food.
//   - One village can make us learn ForeignGoodsPerVillage goods, all together ForeignGoodsMax. The
//     village counts that sends, and not the one that it names.
//   - The first description stays, until the village whose good it is sends one.
//
// The order is that of item/set and of a guest's look (JourneyStep.Dress): the entry is written to
// the database first, then it is in the world, and then the person comes with his pack. So a
// message with a good that is not known yet is worked on twice. The first time it says only what to
// store (JourneyStep.Learn).
//
// What our own people bring home and cannot have now is kept for them (KeptGood) and not lost.

// The limits, when the owner has set none (settings with the same names).
const (
	DefaultForeignGoodsPerVillage = 30
	DefaultForeignGoodsMax        = 200
)

// VillageGood says which good of which village something on the road is, and what it is.
type VillageGood struct {
	Village     string   `json:"village"` // the id of the village whose good it is
	Key         ItemKind `json:"key"`     // what it is called in the catalog there
	VillageName string   `json:"village_name,omitempty"`

	// The names, without the village.
	Label string `json:"label,omitempty"`
	One   string `json:"one,omitempty"`
	Many  string `json:"many,omitempty"`

	Category     ItemCategory    `json:"category,omitempty"`
	Eases        map[NeedKey]int `json:"eases,omitempty"`
	Capabilities []string        `json:"capabilities,omitempty"`
}

const (
	maxGoodName  = 40 // letters of a name, as for a person
	maxGoodWords = 5  // "small jar of salted cherries". A name is no sentence
	// maxVillageWords is for a village that nobody has told us of but the one that sends the good.
	maxVillageWords = 3
	maxGoodKey      = 32 // letters of a key, as the column has it

	// CapabilityMap marks a map of a village. Our own can be opened (ItemActionOpen).
	CapabilityMap = "map"
)

// The needs that food of another village can still.
var foreignFoodEases = []NeedKey{"hunger", "thirst"}

// villageGood describes one of our goods for the road, or nil for a shared one.
func (w *World) villageGood(def *ItemKindDef) *VillageGood {
	if def == nil || !def.OfVillage && !def.Learned() {
		return nil
	}
	g := &VillageGood{
		Village: w.Settings.VillageID, Key: def.Name, VillageName: VillageNameOr(w.Settings.VillageName),
		Label: def.DisplayLabel, One: def.DisplayLabelSingular, Many: def.DisplayLabelPlural, Category: def.Category,
	}
	if o := def.Ours; o != nil { // each village adds the name of ours by itself
		g.Label, g.One, g.Many = o.Label, o.One, o.Many
	}
	if o := def.Origin; o != nil {
		g.Village, g.Key, g.VillageName, g.Label, g.One, g.Many = o.Village, o.Key, o.VillageName, o.Label, o.One, o.Many
	}
	for _, s := range def.Satisfies {
		if slices.Contains(foreignFoodEases, s.Attribute) && s.Immediate > 0 {
			if g.Eases == nil {
				g.Eases = map[NeedKey]int{}
			}
			g.Eases[s.Attribute] = s.Immediate
		}
	}
	if def.HasCapability(CapabilityMap) {
		g.Capabilities = []string{CapabilityMap}
	}
	return g
}

// roadKey is a short name for a good of a village on the road: the same one each time, and with
// LearnedKeyMark in it.
func roadKey(village string, key ItemKind) ItemKind {
	return shortKey(key) + ItemKind(LearnedKeyMark+hashOf(village, key, 0))
}

// learnedKey is the key of a learned good in our catalog. It stands in prompts beside the good's
// name, as what to put into a tool call, so it is one that can be read and copied:
// "eel_pie~beverly". try is for the case that another good has it.
func learnedKey(village, name string, key ItemKind, try int) ItemKind {
	town := villagename.Key(name)
	if town = town[:min(len(town), 12)]; try > 0 {
		town = hashOf(village, key, try)
	}
	return shortKey(key) + ItemKind(LearnedKeyMark+town)
}

func shortKey(key ItemKind) ItemKind {
	short := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return -1
	}, strings.ToLower(string(key)))
	return ItemKind(cmp.Or(short[:min(len(short), 19)], "ware"))
}

func hashOf(village string, key ItemKind, try int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s/%d/%s", village, try, key))
	return hex.EncodeToString(sum[:6])
}

// asRead takes off what no honest village sends. What is left can still be nonsense.
func (g *VillageGood) asRead() *VillageGood {
	if g == nil {
		return nil
	}
	if len(g.Village) > maxWordRead || len(g.Key) > maxWordRead {
		return &VillageGood{} // no good at all. Not nil: that is a shared one
	}
	word := func(s string) string {
		if len(s) > maxWordRead {
			return ""
		}
		return s
	}
	out := &VillageGood{Village: g.Village, Key: g.Key, VillageName: word(g.VillageName), Label: word(g.Label), One: word(g.One), Many: word(g.Many), Category: ItemCategory(word(string(g.Category)))}
	for _, need := range foreignFoodEases {
		if n := g.Eases[need]; n > 0 {
			if out.Eases == nil {
				out.Eases = map[NeedKey]int{}
			}
			out.Eases[need] = n
		}
	}
	if slices.Contains(g.Capabilities, CapabilityMap) {
		out.Capabilities = []string{CapabilityMap}
	}
	return out
}

// identity is the village and the key, or false when it is none. nil has none.
func (g *VillageGood) identity() (village string, key ItemKind, ok bool) {
	if g == nil {
		return "", "", false
	}
	village, err := ParseVillageID(g.Village)
	odd := func(r rune) bool { return r < ' ' || r > '~' || string(r) == LearnedKeyMark }
	if err != nil || g.Key == "" || len(g.Key) > maxGoodKey || strings.ContainsFunc(string(g.Key), odd) {
		return "", "", false
	}
	return village, g.Key, true
}

// wordsOf cuts a name at its spaces and hyphens.
func wordsOf(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '-' })
}

var errGoodName = errors.New("a name that cannot stand in a prompt")

// goodName reads a name of a good that another village has sent: letters, spaces, hyphen and
// apostrophe, as in the name of a person, and never a word for coins or work.
func goodName(s string) (string, error) {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' }) // any other space is refused below
	s = strings.ToLower(norm.NFC.String(strings.Join(words, " ")))
	money := func(word string) bool { return IsCoinToken(word) || isLaborToken(word) }
	if slices.ContainsFunc(wordsOf(s), money) || len(wordsOf(s)) > maxGoodWords || !playerNameSpelled(s) || strings.ContainsAny(s, "0123456789.") || utf8.RuneCountInString(s) > maxGoodName {
		return "", errGoodName
	}
	return s, nil
}

// names reads the three names of a good. One and Many may be missing.
func (g *VillageGood) names() (label, one, many string, err error) {
	if label, err = goodName(g.Label); err != nil {
		return "", "", "", err
	}
	if one, many = label, label; strings.TrimSpace(g.One) != "" {
		if one, err = goodName(g.One); err != nil {
			return "", "", "", err
		}
		many = one
	}
	if strings.TrimSpace(g.Many) != "" {
		if many, err = goodName(g.Many); err != nil {
			return "", "", "", err
		}
	}
	first, size := utf8.DecodeRuneInString(label)
	return strings.ToUpper(string(first)) + label[size:], one, many, nil
}

// learnedGood finds the entry of a good of another village.
func (w *World) learnedGood(village string, key ItemKind) *ItemKindDef {
	for _, def := range w.ItemKinds {
		if def.Learned() && def.Origin.Village == village && def.Origin.Key == key {
			return def
		}
	}
	return nil
}

// goodFromTheRoad is what a good on the road is here, or false when we have no such good.
func (w *World) goodFromTheRoad(g JourneyGoods) (ItemKind, bool) {
	if g.Of == nil {
		// A shared one, or the sender is an engine from before LLM-1683, which cannot say whose
		// it is. Then it is not taken for our own eel pie.
		def := w.ItemKinds[g.Kind]
		return g.Kind, def != nil && !def.OfVillage && !def.Learned()
	}
	village, key, ok := g.Of.identity()
	if !ok {
		return "", false
	}
	if village == w.Settings.VillageID {
		def := w.ItemKinds[key]
		return key, def != nil && def.OfVillage // bread is nobody's, and is never sent as ours
	}
	if def := w.learnedGood(village, key); def != nil {
		return def.Name, true
	}
	return "", false
}

// lesson collects the entries that a command wants to have written.
type lesson struct {
	w     *World
	goods []ItemKindDef
}

// kindsWithThem is the catalog with the entries that are not written yet.
func (l *lesson) kindsWithThem() map[ItemKind]*ItemKindDef {
	if len(l.goods) == 0 {
		return l.w.ItemKinds
	}
	all := make(map[ItemKind]*ItemKindDef, len(l.w.ItemKinds)+len(l.goods))
	for kind, def := range l.w.ItemKinds {
		all[kind] = def
	}
	for i := range l.goods {
		all[l.goods[i].Name] = &l.goods[i]
	}
	return all
}

// count is how many goods of other villages are known, and how many of them a village has told of.
func (l *lesson) count(village string) (all, told int) {
	for _, def := range l.kindsWithThem() {
		if def.Learned() {
			all++
			if def.Origin.ToldBy == village {
				told++
			}
		}
	}
	return all, told
}

// roomFor is how many more goods a village can make us learn.
func (l *lesson) roomFor(village string) int {
	all, told := l.count(village)
	return max(0, min(l.w.Settings.ForeignGoodsMax-all, l.w.Settings.ForeignGoodsPerVillage-told))
}

// learn adds the entry for a good that from has sent, unless it is there. The error says why it
// cannot have one.
func (l *lesson) learn(from string, g *VillageGood) error {
	if g == nil {
		return errors.New("a good that nobody has described")
	}
	village, key, ok := g.identity()
	if !ok || village == l.w.Settings.VillageID {
		return errors.New("no good of another village")
	}
	known := l.w.learnedGood(village, key)
	for i := range l.goods {
		if o := l.goods[i].Origin; o.Village == village && o.Key == key {
			return nil // two people have brought it, or one in two lines
		}
	}
	if known != nil && (known.Origin.ToldBy == village || from != village) {
		return nil
	}
	label, one, many, err := g.names()
	if err != nil {
		return err
	}
	name, err := l.w.nameOfOrigin(village, g.VillageName)
	if err != nil {
		return err
	}
	// A better description counts for the village that sends it, and frees a place of the other
	// one. Without a limit two villages could go on for ever like that.
	if _, told := l.count(from); known != nil && told >= l.w.Settings.ForeignGoodsPerVillage {
		return nil
	}
	if known == nil && l.roomFor(from) == 0 {
		return fmt.Errorf("the village knows as many goods of others as it can (%d of one village, %d in all)", l.w.Settings.ForeignGoodsPerVillage, l.w.Settings.ForeignGoodsMax)
	}
	def := ItemKindDef{
		Category: g.Category, SortOrder: 900,
		// Somebody has carried it here. Else it is what everything can be: given, sold, eaten.
		Capabilities: []string{"portable"},
		Origin:       &GoodOrigin{Village: village, Key: key, ToldBy: from, Label: label, One: one, Many: many},
	}
	if slices.Contains(g.Capabilities, CapabilityMap) {
		def.Capabilities = append(def.Capabilities, CapabilityMap)
	}
	for _, need := range foreignFoodEases {
		if n := min(g.Eases[need], l.w.mostThatEases(need)); n > 0 {
			def.Satisfies = append(def.Satisfies, ItemSatisfaction{Attribute: need, Immediate: n})
		}
	}
	slices.SortStableFunc(def.Satisfies, func(a, b ItemSatisfaction) int { return cmp.Compare(b.Immediate, a.Immediate) }) // as LoadAll
	switch food := def.Category == ItemCategoryFood || def.Category == ItemCategoryDrink; {
	case def.Consumable() && !food:
		def.Category = ItemCategoryFood
	case !food && def.Category != ItemCategoryCraft:
		def.Category = ItemCategoryMaterial
	}
	if known != nil {
		def.Name = known.Name
	} else {
		for try := 0; def.Name == "" || l.kindsWithThem()[def.Name] != nil; try++ {
			def.Name = learnedKey(village, name, key, try)
		}
	}
	l.add(def, name)
	return nil
}

// whyStrange says for the log why a good has no entry in the catalog.
func (w *World) whyStrange(from string, g *VillageGood) string {
	if err := (&lesson{w: w}).learn(from, g); err != nil {
		return err.Error()
	}
	return "it could not be stored"
}

// add names a good after its village and puts it on the list. When another good has that name
// already, this one is of "the other Beverly", or of "Beverly III": a village that was set up again
// has its old name and is another one, and one village can give two goods one name.
//
// What the village itself says of its good goes before what others have told of it. Else a third
// village could take all the names of its goods.
func (l *lesson) add(def ItemKindDef, village string) {
	called := func(name string) (clash ItemKind) {
		origin := *def.Origin
		origin.VillageName = name
		def.Origin = &origin
		def = def.NamedAfterVillage()
		return NamedLike(l.kindsWithThem(), def, false)
	}
	if def.Origin.ToldBy == def.Origin.Village {
		for clash := called(village); clash != ""; clash = called(village) {
			other := l.kindsWithThem()[clash]
			if !other.Learned() || other.Origin.ToldBy == other.Origin.Village {
				break
			}
			l.put(def) // so that the other one finds the name taken
			l.add(*other, village)
		}
	}
	for try := 1; called(villageAgain(village, try)) != ""; try++ {
	}
	l.put(def)
}

// put has each good on the list once, as it was last.
func (l *lesson) put(def ItemKindDef) {
	if i := slices.IndexFunc(l.goods, func(g ItemKindDef) bool { return g.Name == def.Name }); i >= 0 {
		l.goods[i] = def
		return
	}
	l.goods = append(l.goods, def)
}

// villageAgain is what a village is called at the first try, the second and so on.
func villageAgain(village string, try int) string {
	switch try {
	case 1:
		return village
	case 2:
		return "the other " + village
	}
	return village + " " + strings.Repeat("C", try/100) + strings.Repeat("X", try%100/10) + []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX"}[try%10]
}

// isVillageAgain reports whether called is village as villageAgain has it.
func isVillageAgain(called, village string) bool {
	number, ok := strings.CutPrefix(called, village+" ")
	return called == village || called == "the other "+village || ok && strings.Trim(number, "CXVI") == ""
}

// nameOfOrigin is the name of a village whose good somebody has brought. For one that we do not
// know it is what was said, but never the name of a village that we do know.
func (w *World) nameOfOrigin(id, said string) (string, error) {
	if name := w.villageNamed(id); name != "" {
		return name, nil
	}
	name, err := ParseVillageName(said)
	if err != nil {
		return "", err
	}
	if len(wordsOf(name)) > maxVillageWords {
		return "", fmt.Errorf("a village called %q", name)
	}
	same := func(other string) bool { return villagename.Key(other) == villagename.Key(name) }
	taken := same(VillageNameOr(w.Settings.VillageName)) || w.isRealVillage(name)
	for _, v := range w.KnownVillages {
		taken = taken || same(v.Name)
	}
	if taken {
		return "", fmt.Errorf("%s is another village", name)
	}
	return name, nil
}

// mostThatEases is what our own strongest food does for a need.
func (w *World) mostThatEases(need NeedKey) (most int) {
	for _, def := range w.ItemKinds {
		if def == nil || def.Learned() || def.HasCapability("service") {
			continue
		}
		for _, s := range def.Satisfies {
			if s.Attribute == need {
				most = max(most, s.Immediate)
			}
		}
	}
	return most
}

// GoodsToLearn are entries of the catalog that must be in the database before the world has them.
// The engine writes them, and then runs GoodsLearned.
type GoodsToLearn struct {
	Goods []ItemKindDef
	// The message that has brought them, which is not worked on yet. Without one they are for
	// goods that are kept, or they have a new name.
	from, kind string
	body       JourneyBody
}

// toLearn is what must be learned before a message is worked on, or nil.
func (w *World) toLearn(from, kind string, b JourneyBody, now time.Time) *GoodsToLearn {
	l := &lesson{w: w}
	take := func(pack []JourneyGoods) {
		for _, g := range pack[:min(len(pack), maxKindsCarried)] {
			if g.Of != nil && g.Qty > 0 {
				_ = l.learn(from, g.Of) // what cannot be learned is kept, or he is refused
			}
		}
	}
	switch kind {
	case journeyGuest:
		if !w.guestBringsNewGoods(from, b, now) {
			return nil
		}
		take(b.Pack)
	case journeyBack:
		if traveler(w.AwayActors, tripKey{from, b.Trip}) != nil {
			take(b.Pack)
		}
	case journeyCarries:
		away := byTrip(w.AwayActors, from)
		for _, g := range b.Goods {
			a := away[g.Trip]
			delete(away, g.Trip) // each once, as homeHearsGoods
			if a != nil && g.Carries > a.Away.Trip.Carries {
				take(g.Pack)
			}
		}
	}
	if len(l.goods) == 0 {
		return nil
	}
	return &GoodsToLearn{Goods: l.goods, from: from, kind: kind, body: b}
}

// guestBringsNewGoods reports whether somebody is on his way here who can come in once his goods
// are known. For one who will be refused nothing is learned: a village could fill the catalog with
// people who never come.
func (w *World) guestBringsNewGoods(from string, b JourneyBody, now time.Time) bool {
	key := tripKey{from, b.Trip}
	if w.guestOn(key) != nil || !w.Settings.ForeignGoods {
		return false
	}
	l := &lesson{w: w}
	for _, g := range b.Pack[:min(len(b.Pack), maxKindsCarried)] {
		if g.Of != nil {
			_ = l.learn(from, g.Of) // what cannot be learned makes arrivalFrom refuse him
		}
	}
	// The whole of the check that he must pass, in a village that knows them already.
	before := w.ItemKinds
	w.ItemKinds = l.kindsWithThem()
	defer func() { w.ItemKinds = before }()
	in, err := w.arrivalFrom(key, b, now)
	if err != nil {
		return false
	}
	id, err := GuestActorID(in.Mark.VillageID, in.Mark.HomeActorID)
	return err == nil && w.roomForGuest(id, now) == nil && in.hasRoomForName(w, id) == nil
}

// GoodsLearned goes on after the entries are in the database, or could not be written.
func GoodsLearned(g GoodsToLearn, stored bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		w.journeysNow(now)
		if stored {
			for _, def := range g.Goods {
				own := cloneItemKindDef(def)
				if has := w.ItemKinds[def.Name]; has != nil && !has.Learned() {
					continue // no key of ours has the mark
				}
				w.ItemKinds = withItemKind(w.ItemKinds, own.Name, &own)
				log.Printf("sim/journey: the village knows %q now, told by %s", own.DisplayLabel, w.villageNamed(own.Origin.ToldBy))
			}
		}
		var step JourneyStep
		switch {
		case g.kind == "":
			if stored {
				w.unpackKept(now)
			}
		case g.kind == journeyGuest && !stored:
			// His home tells of him again. For our own people the message counts: what cannot be
			// known now is kept.
		default:
			return w.workOnJourney(g.from, g.kind, g.body, now)
		}
		return w.finishStep(step), nil
	}}
}

// lettingIn says which of our goods somebody can take to a village, by what it has said to
// journey_ask_terms. A yes for a good of a village counts, so ask for each kind once, and last.
func (w *World) lettingIn(village string, terms JourneyBody) func(ItemKind) bool {
	knows, own := map[ItemKind]bool{}, map[ItemKind]bool{}
	for _, kind := range terms.Kinds {
		knows[kind] = true
	}
	for _, kind := range terms.OwnKinds {
		own[kind] = true
	}
	left := terms.VillageGoods
	return func(kind ItemKind) bool {
		def := w.ItemKinds[kind]
		switch {
		case def == nil || w.staysAtHome(kind):
			return false
		case def.Learned() && def.Origin.Village == village:
			return own[def.Origin.Key]
		case !def.OfVillage && !def.Learned():
			return knows[kind]
		}
		g := w.villageGood(def)
		if _, _, ok := g.identity(); !ok || left <= 0 {
			return false
		}
		if _, _, _, err := g.names(); err != nil {
			return false // the other village would turn him away with it
		}
		left--
		return true
	}
}

// --- What is kept ---

// KeptGood is a good that one of our own people has brought home and that he cannot have yet: the
// village has no entry for it. It waits on his record. It is no thing (Thing), because a thing is
// of a kind that the catalog has.
type KeptGood struct {
	JourneyGoods
	// From is the village that he brought it from. It counts for the limit.
	From string `json:"from"`
}

// maxKept is how many kinds of goods are kept for one person.
const maxKept = 60

// toKeep is a line from the road as it can be saved. It is there because something was wrong with
// it, and a text that the database cannot hold would stop every save of the village. So only what
// has been read and found good stays: which good it is, how many, and a description that is whole.
func (w *World) toKeep(g JourneyGoods, from string, now time.Time) KeptGood {
	village, key, _ := g.Of.identity()
	of := &VillageGood{Village: village, Key: key}
	if label, one, many, err := g.Of.names(); err == nil {
		of.Label, of.One, of.Many = label, one, many
		of.Eases, of.Capabilities = g.Of.Eases, g.Of.Capabilities
		if c := g.Of.Category; slices.Contains([]ItemCategory{ItemCategoryFood, ItemCategoryDrink, ItemCategoryCraft, ItemCategoryMaterial}, c) {
			of.Category = c
		}
	}
	if name, err := ParseVillageName(g.Of.VillageName); err == nil {
		of.VillageName = name
	}
	kept := KeptGood{JourneyGoods: JourneyGoods{Kind: roadKey(village, key), Of: of, Qty: g.Qty}, From: from}
	if w.nameFromTheRoad(g.Seller) != "" {
		kept.Seller = g.Seller
		if ago := now.Sub(g.BoughtAt); ago >= 0 && ago < tenYears {
			kept.BoughtAt = g.BoughtAt.UTC()
		}
	}
	return kept
}

// keep puts goods away for one of our people who is coming home, and tells him if he is a
// villager. It returns how many kinds, and what there is no room for.
func (w *World) keep(a *Actor, goods []KeptGood, now time.Time) (kinds int, over []ActorInventoryRow) {
	if len(goods) == 0 {
		return 0, nil
	}
	t := a.Away.Trip
	a.Kept, over = withKept(a.Kept, goods)
	kinds = len(goods)
	for _, no := range over {
		if slices.ContainsFunc(goods, func(g KeptGood) bool { return string(g.Kind) == no.ItemKind && g.Qty == no.Quantity }) {
			kinds-- // nothing of it is kept
		}
	}
	log.Printf("sim/journey: %d kinds of goods are kept for %s, one of them because: %s", kinds, a.DisplayName, w.whyStrange(t.VillageID, goods[0].Of))
	if len(over) > 0 {
		log.Printf("sim/journey: there is no room to keep %s", strings.Join(goodsInWords(over), ", "))
	}
	if kinds > 0 && isAgentNPC(a) {
		RecordChangeNotice(w, a, GoodsKeptChange{Village: t.VillageName}, now)
	}
	return kinds, over
}

// withKept adds goods to those that are kept for somebody, in a new list. over is what there is
// no room for.
func withKept(kept, more []KeptGood) (all []KeptGood, over []ActorInventoryRow) {
	all = slices.Clone(kept)
	for _, g := range more {
		village, key, _ := g.Of.identity()
		i := slices.IndexFunc(all, func(k KeptGood) bool {
			v, other, _ := k.Of.identity()
			return v == village && other == key
		})
		no := 0
		switch {
		case i >= 0:
			sum := min(all[i].Qty+g.Qty, maxOfKind)
			no = all[i].Qty + g.Qty - sum
			all[i].Qty = sum
		case len(all) < maxKept:
			all = append(all, g)
		default:
			no = g.Qty
		}
		if no > 0 {
			over = append(over, ActorInventoryRow{ItemKind: string(g.Kind), Quantity: no})
		}
	}
	return all, over
}

// unpackKept gives people what was kept for them, as far as the village has an entry for it now.
// It returns what must be learned for the rest, or nil.
func (w *World) unpackKept(now time.Time) *lesson {
	l := &lesson{w: w}
	for _, id := range slices.Sorted(maps.Keys(w.Actors)) {
		a := w.Actors[id]
		if a == nil || len(a.Kept) == 0 {
			continue
		}
		var rest []KeptGood
		for _, g := range a.Kept {
			kind, ok := w.goodFromTheRoad(g.JourneyGoods)
			if !ok {
				_ = l.learn(g.From, g.Of)
				rest = append(rest, g)
				continue
			}
			qty := min(g.Qty, maxOfKind-a.Goods.Count(kind))
			if qty < g.Qty {
				left := g
				left.Qty -= max(qty, 0)
				rest = append(rest, left)
			}
			if qty <= 0 {
				continue
			}
			g.Qty = qty
			a.Goods.PutBack(w.lotFromTheRoad(kind, g.JourneyGoods, now))
			log.Printf("sim/journey: %s has %d of %q now, which was kept", a.DisplayName, qty, w.ItemKinds[kind].DisplayLabel)
		}
		a.Kept = rest
	}
	return l
}

// tendVillageGoods looks once a minute after the goods that are kept, and after the names of the
// villages whose goods we know.
func (w *World) tendVillageGoods(now time.Time, step *JourneyStep) {
	if !w.journeys.due("goods", tripKey{}, time.Minute, now) {
		return
	}
	l := w.unpackKept(now)
	for _, kind := range slices.Sorted(maps.Keys(w.ItemKinds)) {
		def := w.ItemKinds[kind]
		if !def.Learned() || slices.ContainsFunc(l.goods, func(g ItemKindDef) bool { return g.Name == kind }) {
			continue
		}
		name := w.villageNamed(def.Origin.Village)
		if name != "" && !isVillageAgain(def.Origin.VillageName, name) {
			l.add(*def, name)
		}
	}
	if len(l.goods) > 0 {
		step.Learn = &GoodsToLearn{Goods: l.goods}
	}
}

// GoodsKeptChange is what a villager reads who has brought home what nobody here knows.
type GoodsKeptChange struct {
	Village string `json:"village"`
}

func (GoodsKeptChange) isNoticeData()    {}
func (GoodsKeptChange) Kind() NoticeKind { return NoticeKindGoodsKept }
func (c GoodsKeptChange) Line() string {
	return fmt.Sprintf("Some of what you brought home from %s is a thing that nobody here has a name for yet. It lies packed away for you, and you cannot use it or sell it for now.", c.Village)
}
