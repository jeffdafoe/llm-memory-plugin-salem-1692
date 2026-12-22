package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/httpapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// startup_test.go — a second engine must not touch what the first one uses
// (LLM-1453). An engine writes its whole world over the database at each
// checkpoint, so a second one on the same database replaces the live village.
//
// main() ends with log.Fatal, which ends the process. So these tests start the
// test binary again as a child process that runs only TestMainChild, and that
// calls main().

// childArgsEnv marks the child process and holds the engine arguments,
// separated by spaces.
const childArgsEnv = "ENGINE_STARTUP_TEST_ARGS"

func TestMainChild(t *testing.T) {
	args, isChild := os.LookupEnv(childArgsEnv)
	if !isChild {
		t.Skip("only runs as the child process of the startup tests")
	}
	os.Args = append([]string{"engine"}, strings.Fields(args)...)
	main()
}

// startupResult is what a child engine did before it exited.
type startupResult struct {
	output     string
	dbCalls    int32
	crashFiles []string
}

// startEngine runs main() in a child process with the given arguments and port,
// and waits for it to exit. The database is a stub that counts the connections
// and closes them, so an engine that gets that far fails there.
func startEngine(t *testing.T, args, port string) startupResult {
	t.Helper()
	db, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var dbCalls atomic.Int32
	go func() {
		for {
			conn, err := db.Accept()
			if err != nil {
				return
			}
			dbCalls.Add(1)
			conn.Close()
		}
	}()

	stateDir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMainChild$")
	cmd.Env = append(os.Environ(),
		childArgsEnv+"="+args,
		"ENGINE_HOST=127.0.0.1",
		"PORT="+port,
		"STATE_DIRECTORY="+stateDir,
		"DATABASE_URL=postgresql://engine:x@"+db.Addr().String()+"/village?sslmode=disable",
		"LLM_MEMORY_ENGINE_KEY=x",
	)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the engine did not exit:\n%s", out)
	}
	if err == nil {
		t.Fatalf("the engine exited without an error:\n%s", out)
	}
	crashFiles, err := filepath.Glob(filepath.Join(stateDir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return startupResult{output: string(out), dbCalls: dbCalls.Load(), crashFiles: crashFiles}
}

// requireUntouched checks that the engine stopped for the given reason, and
// before it opened the database or the crash file.
func (r startupResult) requireUntouched(t *testing.T, reason string) {
	t.Helper()
	if !strings.Contains(r.output, reason) {
		t.Errorf("the output does not say %q:\n%s", reason, r.output)
	}
	if r.dbCalls != 0 {
		t.Errorf("the engine opened %d database connections before it stopped, want 0", r.dbCalls)
	}
	if len(r.crashFiles) != 0 {
		t.Errorf("the engine wrote %v before it stopped, want nothing", r.crashFiles)
	}
}

func TestMain_StopsOnAnUnknownArgument(t *testing.T) {
	startEngine(t, "reset-password someone", "0").requireUntouched(t, `unknown argument "reset-password"`)
}

func TestMain_StopsWhenThePortIsInUse(t *testing.T) {
	first, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	_, port, err := net.SplitHostPort(first.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	startEngine(t, "", port).requireUntouched(t, "cannot listen, is another engine running?")
}

// The two tests above count the database connections and the crash files. This
// one shows that the count works: with no argument and a free port, the engine
// gets as far as both.
func TestMain_GoesOnWithAFreePort(t *testing.T) {
	got := startEngine(t, "", "0")
	if got.dbCalls == 0 {
		t.Errorf("the engine never opened the database:\n%s", got.output)
	}
	if len(got.crashFiles) == 0 {
		t.Errorf("the engine never armed its crash file:\n%s", got.output)
	}
}

// TestRun_ServesOnTheGivenListener checks that run serves the port that main
// opened, and closes it on the way out.
func TestRun_ServesOnTheGivenListener(t *testing.T) {
	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	force := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(runtime{
			World:        world,
			LLMClient:    llm.NewFakeClient(),
			Save:         func(context.Context, *sim.CheckpointSnapshot) error { return nil },
			HTTPListener: listener,
			Auth:         httpapi.NewTokenVerifier("http://127.0.0.1:1", 0), // never called: the test sends no token
		}, stopSignals{force: force})
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + addr + "/no-such-page")
	if err != nil {
		t.Fatalf("run does not serve the listener: %v", err)
	}
	resp.Body.Close()
	client.CloseIdleConnections()

	force <- struct{}{}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return within 10s of a force stop")
	}
	if conn, err := net.Dial("tcp", addr); err == nil {
		conn.Close()
		t.Error("the port is still open after run returned")
	}
}
