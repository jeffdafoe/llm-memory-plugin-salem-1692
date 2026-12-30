package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }

// A deploy of the village must not close the roads, so it restarts the coordinator only
// when this program changed. With package sim in it, it would change nearly every time.
func TestTheProgramDoesNotContainTheGame(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/"
	small := []string{"sim/villagename", "sim/linelog", "sim/coordinator", "sim/coordinator/wire", "sim/cmd/coordinator"}
	for pkg := range strings.FieldsSeq(string(out)) {
		if name, ours := strings.CutPrefix(pkg, module); ours && !strings.Contains(" "+strings.Join(small, " ")+" ", " "+name+" ") {
			t.Errorf("it contains %s", name)
		}
	}
}

func TestTheStateInWords(t *testing.T) {
	now := time.Unix(1000, 0)
	reason := &wire.Refusal{Refused: wire.CannotSave, Message: "its last saves failed"}
	for want, s := range map[string]coordinator.State{
		"not connected":       {},
		"connected for 1m30s": {Connected: true, Since: now.Add(-90 * time.Second)},
		"connected, roads impassable (cannot_save: its last saves failed)": {Connected: true, Since: now, Reason: reason},
		"refused 5s ago (cannot_save: its last saves failed)":              {Since: now.Add(-5 * time.Second), Reason: reason},
	} {
		if got := describe(s, now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestCommands(t *testing.T) {
	// A free port, which nothing takes in the moment until the service does.
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	free.Close()
	env := map[string]string{
		"DATABASE_URL":           pgtest.Database(t),
		"STATE_DIRECTORY":        t.TempDir(),
		"COORDINATOR_LISTEN":     address,
		"COORDINATOR_PUBLIC_URL": "wss://world.example.com/link",
	}
	do := func(line string) (string, error) {
		var out strings.Builder
		err := run(t.Context(), strings.Fields(line), func(k string) string { return env[k] }, &out)
		return out.String(), err
	}
	if _, err := do("list"); err == nil || !strings.Contains(err.Error(), "systemctl restart salem-coordinator") {
		t.Errorf("before the service has ever run: %v", err)
	}
	pool, err := pgxpool.New(t.Context(), env["DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	_, err = coordinator.SetUp(t.Context(), pool, env["STATE_DIRECTORY"]) // a service that has run and stopped
	pool.Close()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := do("invite Salem https://salem.example.com"); err == nil || !strings.Contains(out, "has not confirmed") {
		t.Errorf("without a running service: %v, %s", err, out)
	}
	if out, err := do("list"); err != nil || !strings.Contains(out, "the service does not answer") {
		t.Errorf("list without a running service: %v, %s", err, out)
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

	keys := map[string]bool{}
	for line, hasKey := range map[string]bool{
		"invite Beverly https://beverly.example.com": true,
		"rekey salem": true,
		"address Salem https://village.example.com": false,
	} {
		out, err := do(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		key := regexp.MustCompile(`"key":"([0-9a-f]{64})"`).FindStringSubmatch(out)
		if (key != nil) != hasKey || hasKey && (keys[key[1]] || !strings.Contains(out, `{"address":"wss://world.example.com/link",`)) {
			t.Errorf("%s: %s", line, out)
		}
		if key != nil {
			keys[key[1]] = true
		}
	}
	for _, line := range []string{"road join Salem Beverly", "revoke Beverly"} {
		if _, err := do(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	var out string
	for range 100 { // until the service listens
		if out, err = do("list"); err != nil || !strings.Contains(out, "does not answer") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`(?m)^Beverly +revoked +never connected +https://beverly.example.com +not connected$`,
		`(?m)^Salem +valid +never connected +https://village.example.com +not connected$`,
		`(?m)^Salem - Beverly +by command$`,
	} {
		if !regexp.MustCompile(line).MatchString(out) {
			t.Errorf("no line %s in\n%s", line, out)
		}
	}
	if regexp.MustCompile(`[0-9a-f]{32}`).MatchString(out) {
		t.Errorf("a key or a hash in\n%s", out)
	}

	// Nobody asks to join here. What the requests do is in requests_test.go of the package.
	for line, want := range map[string]string{"requests": "CODE", "approve --all-known": "--yes", "approve --all-known --yes": "Approved: 0", "own Salem": "Done"} {
		if out, err := do(line); err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: %v, %s", line, err, out)
		}
	}
	for _, line := range []string{"approve 0000-0000", "refuse 0000-0000"} {
		if _, err := do(line); err == nil || !strings.Contains(err.Error(), "no village asks with this code") {
			t.Errorf("%s: %v", line, err)
		}
	}

	for _, step := range [][2]string{{"coins warn 500", "Done"}, {"coins shut 900", "Done"}, {"balance", "warn at 500 coins, shut the roads at 900"}} {
		if out, err := do(step[0]); err != nil || !strings.Contains(out, step[1]) {
			t.Errorf("%s: %v, %s", step[0], err, out)
		}
	}
	for _, line := range []string{"coins shut many", "coins melt 5", "coins shut -1"} {
		if out, err := do(line); err == nil {
			t.Errorf("%s: %s", line, out)
		}
	}

	env["SUDO_USER"] = "goody"
	if _, err := do("road part Beverly Salem"); err != nil {
		t.Error(err)
	}
	out, err = do("history")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`(?m)^[-0-9]{10} [:0-9]{8} +the server +invite +Beverly, https://beverly.example.com$`,
		`(?m) +the server +revoke +Beverly$`,
		`(?m) +the server \(goody\) +part a road +Beverly - Salem$`,
	} {
		if !regexp.MustCompile(line).MatchString(out) {
			t.Errorf("no line %s in\n%s", line, out)
		}
	}
	// Signs, as the villages send them.
	pgtest.Exec(t, env["DATABASE_URL"], `INSERT INTO wish (village, leads_to) SELECT a.id, b.id FROM village a, village b WHERE a.name = 'Salem' AND b.name = 'Beverly'`)
	if list, err := do("list"); err != nil || !regexp.MustCompile(`(?m)^Salem - Beverly +taken away; signs do not bring it back$`).MatchString(list) || !regexp.MustCompile(`(?m)^Salem +Beverly$`).MatchString(list) {
		t.Errorf("the list: %v\n%s", err, list)
	}
	// The service writes them once a minute, so here are some of our own.
	pgtest.Exec(t, env["DATABASE_URL"], `INSERT INTO event (at, last_at, times, what, village, other, reason, message) VALUES
		(now() - interval '1 hour', now(), 7, 'refused', 'Salem', '', 'cannot_save', E'it \x1b[31m cannot'),
		(now(), now() - interval '1 minute', 1, 'road_open', 'Beverly', 'Salem', '', '')`)
	if events, err := do("events"); err != nil || !regexp.MustCompile(`(?m)^FIRST .*\n(?:.*started.*\n)?.* 1 +road_open +Beverly - Salem *\n.* 7 +refused +Salem +cannot_save: it \?\[31m cannot$`).MatchString(events) {
		t.Errorf("the events: %v\n%s", err, events)
	}
	for key := range keys {
		if strings.Contains(out, key) {
			t.Errorf("a key in\n%s", out)
		}
	}

	for _, line := range []string{"history all", "", "invite Lynn", "road mend Salem Beverly", "road join Salem", "revoke Lynn", "drop Salem", "own Lynn", "approve", "approve --all-known no", "refuse --all-known --yes"} {
		if _, err := do(line); err == nil {
			t.Errorf("%q was accepted", line)
		}
	}
	env["STATE_DIRECTORY"] = ""
	if _, err := do("list"); err == nil {
		t.Error("it runs without its state directory")
	}
}
