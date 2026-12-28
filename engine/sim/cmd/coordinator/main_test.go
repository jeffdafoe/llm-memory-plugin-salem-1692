package main

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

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

func TestCommands(t *testing.T) {
	env := map[string]string{
		"DATABASE_URL":           pgtest.Database(t),
		"STATE_DIRECTORY":        t.TempDir(),
		"COORDINATOR_LISTEN":     "127.0.0.1:0",
		"COORDINATOR_PUBLIC_URL": "wss://salem.example.com/coordinator/link",
	}
	do := func(line string) (string, error) {
		var out strings.Builder
		err := run(t.Context(), strings.Fields(line), func(k string) string { return env[k] }, &out)
		return out.String(), err
	}
	if out, err := do("invite Salem https://salem.example.com"); err == nil || !strings.Contains(out, "has not confirmed") {
		t.Errorf("without a running service: %v, %s", err, out)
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
		key := regexp.MustCompile(`coordinator_key: "([0-9a-f]{64})"`).FindStringSubmatch(out)
		if (key != nil) != hasKey || hasKey && (keys[key[1]] || !strings.Contains(out, `coordinator_url: "wss://salem.example.com/coordinator/link"`)) {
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
	out, err := do("list")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`(?m)^Beverly +none +never connected +https://beverly.example.com$`,
		`(?m)^Salem +valid +never connected +https://village.example.com$`,
		`(?m)^Salem - Beverly$`,
	} {
		if !regexp.MustCompile(line).MatchString(out) {
			t.Errorf("no line %s in\n%s", line, out)
		}
	}
	if regexp.MustCompile(`[0-9a-f]{32}`).MatchString(out) {
		t.Errorf("a key or a hash in\n%s", out)
	}

	for _, line := range []string{"", "invite Lynn", "road mend Salem Beverly", "road join Salem", "revoke Lynn", "drop Salem"} {
		if _, err := do(line); err == nil {
			t.Errorf("%q was accepted", line)
		}
	}
	env["STATE_DIRECTORY"] = ""
	if _, err := do("list"); err == nil {
		t.Error("it runs without its state directory")
	}
}
