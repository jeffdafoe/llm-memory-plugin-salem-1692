// Command starter-export makes the starter village that a new install begins with
// from the village in the database (LLM-1489). It only reads the database, and it
// writes two files:
//
//	starter.sql             the village: map, buildings, catalogs and villagers
//	starter-migrations.txt  the migrations that are in it already
//
//	DATABASE_URL=... starter-export -out DIR [-allow NAME,NAME]
//
// The files go into a public repository. When the name of a player or an account, or
// of someone who placed things, is a word in the text, it prints where and writes
// nothing. A name such as "home" is also a plain word: look at each place, and give the
// names that are harmless to -allow. Read the difference to the last starter.sql before
// you commit the files: they are in migrations/ of this repository, and
// TestIntegration_StarterVillageMayBePublished checks them there.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("starter-export: ")
	out := flag.String("out", "", "the directory to write the two files to")
	allow := flag.String("allow", "", "names that may be in the files, with commas between them")
	flag.Parse()
	if *out == "" || flag.NArg() > 0 {
		log.Fatal("usage: DATABASE_URL=... starter-export -out DIR")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	village, err := pg.ExportStarterVillage(ctx, pool)
	if err != nil {
		log.Fatal(err)
	}
	allowed := strings.Split(strings.ToLower(*allow), ",")
	found := false
	for _, name := range slices.Sorted(maps.Keys(village.Names)) {
		if slices.Contains(allowed, name) {
			continue
		}
		found = true
		places := village.Names[name]
		fmt.Printf("%q is in the text %d times:\n", name, len(places))
		for _, p := range places {
			fmt.Printf("    %s\n", p)
		}
	}
	if found {
		log.Fatal("nothing is written: look at each place above, then change it in the village, or allow the name with -allow")
	}
	for name, data := range map[string][]byte{
		"starter.sql":            village.SQL,
		"starter-migrations.txt": []byte(strings.Join(village.Migrations, "\n") + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	for _, t := range village.Rows {
		fmt.Printf("%6d  %s\n", t.Rows, t.Table)
	}
	fmt.Printf("%6d  migrations are in it\n", len(village.Migrations))
	for _, n := range village.Notes {
		fmt.Println(n)
	}
}
