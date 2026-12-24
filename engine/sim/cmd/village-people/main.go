// Command village-people draws the people of a new village: other names, looks and
// characters than those of our own villagers (engine/sim/villagepeople, LLM-1555).
// It writes them to standard output as JSON. It reads and changes no database.
//
//	village-people [-seed N]
package main

import (
	"encoding/json"
	"flag"
	"log"
	"math/rand/v2"
	"os"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagepeople"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("village-people: ")
	// Small enough to read out and type in again.
	seed := flag.Uint64("seed", rand.Uint64N(1_000_000_000), "the people to draw; the same number draws the same people")
	flag.Parse()
	if flag.NArg() > 0 {
		log.Fatalf("unknown argument %q", flag.Arg(0))
	}
	village, err := villagepeople.Draw(*seed)
	if err != nil {
		log.Fatal(err)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(village); err != nil {
		log.Fatal(err)
	}
}
