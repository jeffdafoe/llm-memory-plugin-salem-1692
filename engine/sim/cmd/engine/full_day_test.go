package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagepeople"
)

// TestDayNamesTheVillage runs the engine in a new install that is called Beverly, and
// reads every prompt it sends (LLM-1541). None may say "Salem" but for Salem Town.
//
//	FULL_DAY=1 go test ./sim/cmd/engine -run TestDayNamesTheVillage -v -timeout 40m
//
// runs a whole day, which took 7 minutes on a PC, and takes longer with -race. Without
// FULL_DAY it is the part of the afternoon in which the travelers come.
//
// No model is asked: everybody says good day twice, and then ends each turn at once. The
// prompts of all other things that happen to people are in TestGoldensNameTheVillage
// (perception), and those for notices in TestCascadePromptsNameTheVillage: the starter
// village has no town crier, who would ask for them.
//
// synctest gives the engine a clock that jumps ahead whenever all its goroutines wait.
func TestDayNamesTheVillage(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	// A Tuesday, from before anybody is up or from just before the first traveler.
	hour, minute, length := 14, 58, 15*time.Minute
	if os.Getenv("FULL_DAY") != "" {
		hour, minute, length = 4, 0, 24*time.Hour
	}
	dsn := newBeverly(t)
	old := log.Writer()
	log.SetOutput(io.Discard) // the engine says a lot in a day
	defer log.SetOutput(old)

	c := &promptReader{kinds: map[string]int{}, spoken: map[string]int{}}
	synctest.Test(t, func(t *testing.T) {
		loc, err := time.LoadLocation(sim.DefaultTimezone)
		if err != nil {
			t.Fatal(err)
		}
		// The clock in here starts in the year 2000.
		time.Sleep(time.Until(time.Date(2026, time.October, 6, hour, minute, 0, 0, loc)))
		// All of this is made in here, or synctest does not know that it waits.
		pool, err := pgxpool.New(t.Context(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		world, err := pg.LoadWorld(t.Context(), pg.NewRepository(pool), true)
		if err != nil {
			t.Fatal(err)
		}
		stop, done := make(chan struct{}, 1), make(chan error, 1)
		go func() {
			done <- run(runtime{World: world, LLMClient: c, Save: func(context.Context, *sim.CheckpointSnapshot) error { return nil }},
				stopSignals{force: stop, graceful: make(chan struct{}, 1)})
		}()
		time.Sleep(length)
		stop <- struct{}{}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	t.Logf("%d prompts: %v", c.total, c.kinds)
	for _, prompt := range c.wrong {
		t.Error(prompt)
	}
	// Without these the test shows nothing.
	for _, kind := range []string{"villager", "traveler", "salem-news"} {
		if c.kinds[kind] == 0 {
			t.Errorf("the day had no prompt of the kind %q", kind)
		}
	}
}

// promptReader is the model of this test. It keeps the prompts that name Salem.
type promptReader struct {
	mu    sync.Mutex
	total int
	kinds map[string]int
	wrong []string
	// spoken counts the turns of each person.
	spoken map[string]int
}

func (c *promptReader) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	var b strings.Builder
	b.WriteString(req.StableContext + "\n" + req.EphemeralContext + "\n")
	for _, m := range req.Messages {
		b.WriteString(m.Content + "\n")
	}
	canSpeak := false
	for _, tool := range req.Tools {
		canSpeak = canSpeak || tool.Name == "speak"
		b.WriteString(tool.Description + "\n" + string(tool.Schema) + "\n")
	}
	c.read(req.Model, b.String())
	if len(req.Tools) == 0 {
		return llm.Response{Content: "nothing notable"}, nil
	}
	call := llm.RawToolCall{ID: "1", Name: "done", Arguments: json.RawMessage(`{}`)}
	c.mu.Lock()
	c.spoken[req.SimActorID]++
	early := c.spoken[req.SimActorID] <= 2 // or they answer each other for ever
	c.mu.Unlock()
	if canSpeak && early {
		call.Name, call.Arguments = "speak", json.RawMessage(`{"text":"Good day to you."}`)
	}
	return llm.Response{ToolCalls: []llm.RawToolCall{call}}, nil
}

func (c *promptReader) SynthesizeSoul(_ context.Context, req llm.SoulRequest) (string, error) {
	c.read("soul", req.CharacterDescription+"\n"+req.CurrentSoul+"\n"+req.DaySnapshot)
	return "I keep to my work.", nil
}

func (c *promptReader) read(model, prompt string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total++
	c.kinds[model]++
	for kind, words := range map[string]string{"villager": "## Around you", "traveler": "making your way through Beverly"} {
		if strings.Contains(prompt, words) {
			c.kinds[kind]++
		}
	}
	left := strings.ReplaceAll(prompt, "Salem Town", "")
	if at := strings.Index(left, "Salem"); at >= 0 && len(c.wrong) < 10 {
		c.wrong = append(c.wrong, fmt.Sprintf("a prompt for %s names Salem: ...%s...", model, left[max(0, at-60):min(len(left), at+60)]))
	}
}

func (c *promptReader) SearchMemory(context.Context, string, string, string, int) ([]llm.MemoryHit, error) {
	return nil, nil
}
func (c *promptReader) SearchOwnNotes(context.Context, string, string, string, int) ([]llm.MemoryHit, error) {
	return nil, nil
}
func (c *promptReader) SaveNote(context.Context, string, string, string, string, string) error {
	return nil
}
func (c *promptReader) ListNotes(context.Context, string, string) ([]llm.NoteMeta, error) {
	return nil, nil
}
func (c *promptReader) DeleteNote(context.Context, string, string) error { return nil }

// newBeverly is the address of a database made as deploy.yml makes it for a new install,
// in a PostgreSQL of its own. (The integration tests of repo/pg have a helper for this,
// which a test in another package cannot call.)
func newBeverly(t *testing.T) string {
	t.Helper()
	db := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V17).Port(0).Encoding("UTF8").Locale("C"))
	if err := db.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	dsn := db.ConnectionURL()

	dir := filepath.Join("..", "..", "..", "..", "migrations")
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// By ticket number and then by name, as deploy.yml orders them.
	var files []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_up.sql") {
			files = append(files, e.Name())
		}
	}
	ticket := func(name string) int {
		n, _ := strconv.Atoi(regexp.MustCompile(`^LLM-(\d+)`).FindStringSubmatch(name)[1])
		return n
	}
	slices.SortStableFunc(files, func(a, b string) int { return ticket(a) - ticket(b) })
	had := strings.Fields(read("starter-migrations.txt"))
	var first, later []string
	for _, f := range files {
		if slices.Contains(had, strings.TrimSuffix(f, "_up.sql")) {
			first = append(first, f)
		} else {
			later = append(later, f)
		}
	}

	conn, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	exec := func(what, sql string) {
		if _, err := conn.Exec(t.Context(), sql); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	// \restrict and its like are for psql only.
	exec("schema.sql", regexp.MustCompile(`(?m)^\\.*$`).ReplaceAllString(read("schema.sql"), ""))
	exec("search_path", "SET search_path = public")
	for _, f := range slices.Concat([]string{"seed.sql"}, first, []string{"starter.sql"}, later) {
		exec(f, read(f))
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	people, err := villagepeople.Draw(5)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.MoveIn(t.Context(), pool, people, "Beverly"); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.LayVillageOut(t.Context(), pool, 21); err != nil {
		t.Fatal(err)
	}
	// The travelers come one after the other, the messenger too, and no thinning of the turns while no player is there.
	exec("settings", `INSERT INTO setting (key, value) VALUES
		('eco_enabled', 'false'), ('reactor_evaluator_cadence_ms', '2000'), ('visitor_max_concurrent', '20'), ('visitor_passer_spawn_chance_permille', '1000'),
		('visitor_merchant_trickle_chance_permille', '100'), ('visitor_merchant_correction_chance_permille', '100')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	// What no prompt speaks of goes, because it takes most of the time: the engine copies
	// every person and thing each time one of them moves, and the ducks always do.
	exec("animals", `DELETE FROM actor a USING npc_sprite s WHERE s.id = a.sprite_id AND s.behaviors @> '["ambient"]'`)
	exec("scenery", `DELETE FROM village_object o
		WHERE coalesce(o.display_name, '') = '' AND o.owner_actor_id IS NULL AND o.attached_to IS NULL
		  AND NOT EXISTS (SELECT 1 FROM structure s WHERE s.id = o.id::text)
		  AND NOT EXISTS (SELECT 1 FROM object_refresh r WHERE r.object_id = o.id)
		  AND NOT EXISTS (SELECT 1 FROM village_object p WHERE p.attached_to = o.id)`)
	return dsn
}
