package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// Commands of an owner while the service works, many times (LLM-1665). When each command made
// the tables again, PostgreSQL ended some of them, or the service's own work, with "deadlock
// detected". This service is busy because it reads everything again after each change.
func TestCommandsBesideABusyService(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		"DATABASE_URL":           pgtest.Database(t),
		"STATE_DIRECTORY":        t.TempDir(),
		"COORDINATOR_LISTEN":     "127.0.0.1:0",
		"COORDINATOR_PUBLIC_URL": "wss://world.example.com/link",
	}
	do := func(line string) error {
		return run(t.Context(), strings.Fields(line), func(k string) string { return env[k] }, io.Discard)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, func(k string) string { return env[k] }, os.Stderr) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for end := time.Now().Add(30 * time.Second); do("list") != nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the service does not make its tables")
		}
	}
	for _, name := range []string{"Salem", "Beverly"} {
		if err := do("invite " + name + " https://first.example.com"); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for _, command := range []string{"address Salem https://v%d.example.com", "address Beverly https://v%d.example.com", "coins warn %d", "history"} {
		wg.Go(func() {
			for i := range 60 {
				line := command
				if strings.Contains(line, "%d") {
					line = fmt.Sprintf(line, i)
				}
				// A slow machine may not confirm a change in time. That is not looked at here.
				var pgErr *pgconn.PgError
				if err := do(line); errors.As(err, &pgErr) {
					t.Errorf("%s: %v (%s)", line, err, pgErr.Detail)
				}
			}
		})
	}
	wg.Wait()
}
