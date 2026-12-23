// Command village-layout gives a new install a village of its own: it moves the
// starter village's buildings, fields and people to new places and lays new roads
// (engine/sim/villagegen, LLM-1489). It runs once, before the engine's first
// start. On any other database it changes nothing and fails.
//
//	DATABASE_URL=... village-layout [-seed N]
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("village-layout: ")
	// Small enough to read out and type in again.
	seed := flag.Uint64("seed", rand.Uint64N(1_000_000_000), "the village to make; the same number makes the same village")
	flag.Parse()
	if flag.NArg() > 0 {
		log.Fatalf("unknown argument %q", flag.Arg(0))
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	layout, err := pg.LayVillageOut(ctx, pool, *seed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("the village is laid out from seed %d\n", layout.Seed)
}
