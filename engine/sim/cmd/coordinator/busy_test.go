package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// Commands of an owner while the service works, many times (LLM-1665). When each command made
// the tables again, PostgreSQL ended some of them, or the service's own work, with "deadlock
// detected". This service is busy because it reads everything again after each change.
//
// It is not parallel, because it reads the log, which is one for the whole program.
func TestCommandsBesideABusyService(t *testing.T) {
	before := log.Writer()
	var logged bytes.Buffer // package log writes one line after the other
	log.SetOutput(io.MultiWriter(os.Stderr, &logged))
	env := map[string]string{
		"DATABASE_URL":           pgtest.Database(t),
		"STATE_DIRECTORY":        t.TempDir(),
		"COORDINATOR_LISTEN":     "127.0.0.1:0",
		"COORDINATOR_PUBLIC_URL": "wss://world.example.com/link",
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	// A slow machine may not confirm a change in time, so that alone is no fault.
	do := func(line string) (confirmed bool, err error) {
		err = run(ctx, strings.Fields(line), func(k string) string { return env[k] }, io.Discard)
		if err != nil && err.Error() == "no answer from the running coordinator" {
			return false, nil
		}
		return err == nil, err
	}
	serving, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(serving, []string{"serve"}, func(k string) string { return env[k] }, io.Discard) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
		log.SetOutput(before)
		if strings.Contains(logged.String(), "reading the villages again") {
			t.Error("the service could not read its villages, see the log")
		}
	}()
	// Until it has its tables, and then until it listens.
	for ready := false; !ready; time.Sleep(20 * time.Millisecond) {
		if ctx.Err() != nil {
			t.Fatal("the service does not start")
		}
		var err error
		if ready, err = do("coins warn 1"); err != nil && !strings.Contains(err.Error(), "tables are not there yet") {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Salem", "Beverly"} {
		if confirmed, err := do("invite " + name + " https://first.example.com"); err != nil || !confirmed {
			t.Fatalf("invite %s: confirmed %v, %v", name, confirmed, err)
		}
	}
	var wg sync.WaitGroup
	for _, command := range []string{"address Salem https://v%d.example.com", "address Beverly https://v%d.example.com", "coins warn %d", "history"} {
		wg.Go(func() {
			good := 0
			for i := range 30 {
				line := command
				if strings.Contains(line, "%d") {
					line = fmt.Sprintf(line, i)
				}
				confirmed, err := do(line)
				if err != nil {
					t.Errorf("%s: %v", line, err)
				}
				if confirmed {
					good++
				}
			}
			if good == 0 {
				t.Errorf("the service has confirmed no %q", command)
			}
		})
	}
	wg.Wait()
}
