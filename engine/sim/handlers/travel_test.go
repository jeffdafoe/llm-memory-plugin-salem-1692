package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// travel_test.go — LLM-1551: the tool travel.

func TestTravelIsOfferedWithItsSection(t *testing.T) {
	r := NewRegistry()
	if err := RegisterTravel(r); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		view    *perception.TravelView
		atCourt bool
		want    bool
	}{
		"no such day":          {nil, false, false},
		"he could go":          {&perception.TravelView{Offers: []perception.TravelChoice{{Village: "Beverly", MaxNights: 1}}}, false, true},
		"on his way":           {&perception.TravelView{Plan: &sim.TravelPlan{Village: "Beverly"}}, false, false},
		"while the court sits": {&perception.TravelView{Offers: []perception.TravelChoice{{Village: "Beverly", MaxNights: 1}}}, true, false},
	} {
		if got := len(gateTools(r, perception.Payload{Travel: c.view, AtCourt: c.atCourt}, nil)) == 1; got != c.want {
			t.Errorf("%s: offered %v, want %v", name, got, c.want)
		}
	}
}

func TestDecodeTravelArgs(t *testing.T) {
	for raw, want := range map[string]string{ // a part of the error, or "" for none
		`{"village":"Beverly","nights":2}`:                       "",
		`{"village":" Beverly ","nights":"2","say":"I am off."}`: "",
		`{"nights":2}`:                                              "village is required",
		`{"village":"Beverly"}`:                                     "nights must be 1 to 3 (got 0)",
		`{"village":"Beverly","nights":4}`:                          "nights must be 1 to 3 (got 4)",
		`{"village":"Beverly","nights":2,"coins":9}`:                "unknown field",
		`{"village":"Beverly","nights":2} {}`:                       "trailing data",
		`["Beverly"]`:                                               "must be a JSON object",
		`{"village":"` + strings.Repeat("a", 129) + `","nights":2}`: "longer than 128",
		`{"village":"Beverly","nights":2,"say":"` + strings.Repeat("a", 1001) + `"}`: "cap",
	} {
		got, err := DecodeTravelArgs(json.RawMessage(raw))
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s: %v, want %q", raw, err, want)
		}
		if err == nil && (got.(TravelArgs).Village != "Beverly" || got.(TravelArgs).Nights != 2) {
			t.Errorf("%s: %+v", raw, got)
		}
	}
}

func TestWhatTheToolTravelAnswers(t *testing.T) {
	for want, got := range map[string]string{
		"[ok] You take your pack and set out for the signpost of the Beverly road. From there you go to Beverly, for 2 nights.": travelReceipt("", sim.TravelChosen{Village: "Beverly", Nights: 2, Road: "Beverly road"}),
		`[ok] You said: "I am off.". You stand at the signpost with your pack. From there you go to Beverly, for one night.`:     travelReceipt("I am off.", sim.TravelChosen{Village: "Beverly", Nights: 1, AtSign: true, Announced: true}),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
