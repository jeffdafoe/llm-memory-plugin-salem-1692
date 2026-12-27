// Command village-people gives a new village people of its own: other names, looks and
// characters than those of our villagers (engine/sim/villagepeople, LLM-1555). The
// installer runs its three steps in this order.
//
//	village-people draw -people FILE [-seed N]
//	    draws the people and writes them to FILE, which must not exist yet
//	village-people agents -people FILE -from DIR -to DIR [-village NAME]
//	    writes the list of llm-memory-api accounts for them, made from ours in -from
//	DATABASE_URL=... village-people move-in -people FILE [-village NAME]
//	    puts them into a new starter village, and gives it its name. On any other database it changes
//	    nothing and fails.
//
// NAME is what the village is called, "Salem" without it (LLM-1541). Give both steps the
// same one.
//
// FILE is kept on the server. The people cannot be drawn again from the seed alone
// once the lists of names and characters have changed.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagepeople"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("village-people: ")
	if len(os.Args) < 2 {
		log.Fatal("want draw, agents or move-in")
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	people := flags.String("people", "", "the file with the people")
	village := flags.String("village", sim.DefaultVillageName, "the name of the village")
	var err error
	switch os.Args[1] {
	case "draw":
		// Small enough to read out and type in again.
		seed := flags.Uint64("seed", rand.Uint64N(1_000_000_000), "the people to draw; the same number draws the same people")
		parse(flags, people)
		err = draw(*people, *seed)
	case "agents":
		from := flags.String("from", "", "the directory with our list of accounts")
		to := flags.String("to", "", "the directory for the new list")
		parse(flags, people, from, to)
		err = agents(*people, *from, *to, *village)
	case "move-in":
		parse(flags, people)
		err = moveIn(*people, *village)
	default:
		log.Fatalf("unknown step %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

// parse reads the flags, and needs a value for each of required.
func parse(flags *flag.FlagSet, required ...*string) {
	_ = flags.Parse(os.Args[2:]) // it ends the program at an error
	if flags.NArg() > 0 {
		log.Fatalf("unknown argument %q", flags.Arg(0))
	}
	for _, value := range required {
		if *value == "" {
			flags.Usage()
			os.Exit(2)
		}
	}
}

func draw(file string, seed uint64) error {
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is there already (%v): a village keeps its people", file, err)
	}
	village, err := villagepeople.Draw(seed)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(village, "", "  ")
	if err != nil {
		return err
	}
	// Written beside it and then renamed, so that a half-written file is never taken for
	// the people of the village.
	half := file + ".new"
	if err := os.WriteFile(half, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(half, file); err != nil {
		return err
	}
	fmt.Printf("the people are drawn from seed %d\n", seed)
	return nil
}

func agents(file, from, to, name string) error {
	name, err := sim.ParseVillageName(name)
	if err != nil {
		return err
	}
	village, err := villagepeople.Read(file)
	if err != nil {
		return err
	}
	return village.WriteAgents(from, to, name)
}

func moveIn(file, name string) error {
	village, err := villagepeople.Read(file)
	if err != nil {
		return err
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pg.MoveIn(ctx, pool, village, name); err != nil {
		return err
	}
	fmt.Printf("%d people have moved into %s, drawn from seed %d\n", len(village.People), name, village.Seed)
	return nil
}
