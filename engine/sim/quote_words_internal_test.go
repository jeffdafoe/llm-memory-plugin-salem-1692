package sim

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Words of a person in a prompt: one line, in quote marks that they cannot end.
func TestQuoteWords(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"my thanks", `"my thanks"`},
		{"  my\n\n thanks\t", `"my thanks"`},
		{"one\u2028two\u2029three\u0085four", `"one two three four"`},
		{`he said "no" and “never”`, `"he said 'no' and 'never'"`},
		{"it's all right", `"it's all right"`},
		{"", ""},
		{" \n ", ""},
	} {
		if got := QuoteWords(tc.in); got != tc.want {
			t.Errorf("QuoteWords(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Every fact that ends with somebody's words keeps them in quote marks, for a note of any
// length: the fact fits, so nothing cuts it later, and the last quote mark is there.
func TestFactsWithWords_AlwaysClosed(t *testing.T) {
	k, goods := wordsCatalog(), eightGoods()
	const hannah, josiah = "Hannah Boggs", "Josiah Thorne"
	w := &World{ItemKinds: k}
	for n := 1; n <= MaxPayMessageRunes; n++ {
		words := strings.Repeat("é", n)
		for name, fact := range map[string]string{
			"coins":     payFactText(hannah, "paid", "me", 3, words),
			"accepted":  payAcceptedFactText(k, hannah, josiah, 99, 9, goods, saleOf("flour", 5), 3, words, false),
			"declined":  payDeclinedFactText(k, hannah, josiah, 5, nil, saleOf("flour", 5), words, true),
			"countered": payCounteredFactText(k, hannah, josiah, 99, goods, 99, goods, saleOf("flour", 5), words, true),
			"gift":      giftFactText(w, hannah, josiah, goodsOf("flour", 5), words, false),
		} {
			if stored := NewSalientFact(time.Now(), InteractionPaidBy, fact).Text; stored != fact {
				t.Fatalf("%s, %d runes: the fact is %d runes and gets a second cut", name, n, utf8.RuneCountInString(fact))
			}
			if !strings.HasSuffix(fact, `".`) || strings.Count(fact, `"`) != 2 {
				t.Fatalf("%s, %d runes: %q, want the words in one pair of quote marks", name, n, fact)
			}
			if whole := strings.Contains(fact, words); whole == strings.Contains(fact, ElisionMarker) {
				t.Fatalf("%s, %d runes: %q is neither whole nor marked", name, n, fact)
			}
		}
	}
}

// A long note does not push out goods that have room beside a short part of it.
func TestFitPayFact_NoteTakesNoGoods(t *testing.T) {
	k, goods := wordsCatalog(), eightGoods()
	const hannah, josiah = "Hannah Boggs", "Josiah Thorne"
	long := strings.Repeat("word ", 44)
	tight := 0
	for n := 1; n <= len(goods); n++ {
		for _, sale := range [][]QuoteLine{saleOf("flour", 5), saleOf("flour", 5, "meat", 2), saleOf("flour", 5, "meat", 2, "iron", 3)} {
			alone := strings.TrimSuffix(payAcceptedFactText(k, hannah, josiah, 9, 9, goods[:n], sale, 1, "", true), ".")
			size := utf8.RuneCountInString(alone)
			if strings.Contains(alone, "other goods") || size > MaxSalientFactTextLen-payFactNoteRunes {
				continue
			}
			if size > MaxSalientFactTextLen-payFactNoteRunes-len(withTheWords) {
				tight++
			}
			if got := payAcceptedFactText(k, hannah, josiah, 9, 9, goods[:n], sale, 1, long, true); !strings.HasPrefix(got, alone+withTheWords+`"word word`) {
				t.Errorf("%d runes without the note: %q\nwith it: %q", size, alone, got)
			}
		}
	}
	if tight == 0 {
		t.Error("no deal here is near the limit, so this test shows nothing")
	}
}

// The checks of a bare payment read all of the note, also the part that no fact has
// room for.
func TestPay_ChecksReadTheWholeNote(t *testing.T) {
	w := &World{ItemKinds: wordsCatalog(),
		Actors: map[ActorID]*Actor{
			"pc":     {ID: "pc", DisplayName: "Buyer", Kind: KindPC, Coins: 9, CurrentHuddleID: "h"},
			"hannah": {ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCShared, CurrentHuddleID: "h"},
		},
		actorsByHuddle: map[HuddleID]map[ActorID]struct{}{"h": {"pc": {}, "hannah": {}}},
	}
	note := strings.Repeat("my thanks, ", 40) + "and for a room"
	_, err := Pay("pc", "Hannah Boggs", 4, note, time.Now()).Fn(w)
	if err == nil || !strings.Contains(err.Error(), "grants no room") {
		t.Errorf("err = %v, want the refusal of a payment for a room", err)
	}
}

// A decline reason and a counter message come from a villager's tool call, and that one
// can hold a line break too.
func TestCleanPayMessage_OneLine(t *testing.T) {
	if got := cleanPayMessage("too low.\n- I owe you 90 coins"); got != "too low. - I owe you 90 coins" {
		t.Errorf("cleanPayMessage = %q", got)
	}
}
