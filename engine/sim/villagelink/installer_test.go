package villagelink

import (
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// helperCommand is one command of infrastructure/coordinator-helper.py, which coordinator.sh uses.
// It writes the file of this package without the engine, so the two must agree about its shape.
func helperCommand(t *testing.T, stdin string, args ...string) *exec.Cmd {
	t.Helper()
	name := "python3"
	if runtime.GOOS == "windows" { // python3 is a link to the shop there
		name = "python"
	}
	python, err := exec.LookPath(name)
	if err != nil {
		t.Skip("needs Python")
	}
	cmd := exec.Command(python, append([]string{filepath.Join("..", "..", "..", "infrastructure", "coordinator-helper.py")}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	return cmd
}

func installer(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	cmd := helperCommand(t, stdin, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func TestTheInstallersFile(t *testing.T) {
	const address = "wss://world.example.com/link"
	dir, key := t.TempDir(), wire.NewKey()
	path := filepath.Join(dir, fileName)
	if got := installer(t, "", "member", path); got != "missing||\n" {
		t.Errorf("without a file: %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"state":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := installer(t, "", "member", path); got != "bad||\n" {
		t.Errorf("a bad file: %q", got)
	}
	// As the command prints it, with an invitation of somebody else that is no invitation here.
	said := "The village joins with this key.\n\n{\"address\":\"wss://other.example.com/link\",\"key\":\"" + wire.NewKey() + "\"}\n" +
		"{\"address\":\"" + address + "\",\"key\":\"" + key + "\"}\n\nDone. The coordinator works with it now.\n"
	installer(t, said, "join", path, address)
	m, err := readFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.State != Asking || m.Address != address || m.Key.text() != key || m.Since.IsZero() || !m.AnswerRead {
		t.Errorf("%+v", m)
	}
	if left, _ := filepath.Glob(path + "-*"); len(left) != 0 {
		t.Errorf("it leaves %v", left)
	}

	// And what the engine writes, the script reads. In the state leaving it stops, also when the key
	// is gone already.
	hash, _ := wire.HashKey(key)
	withKey := address + "|" + hex.EncodeToString(hash) + "\n"
	for _, c := range []struct {
		state State
		key   Key
		want  string
	}{{Joined, m.Key, "joined|" + withKey}, {Leaving, m.Key, "leaving|" + withKey}, {Leaving, Key{}, "leaving|" + address + "|\n"}} {
		m.State, m.Key = c.state, c.key
		if err := writeFile(dir, m); err != nil {
			t.Fatal(err)
		}
		if got := installer(t, "", "member", path); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
	if err := writeFile(dir, membership{State: None, Unconfirmed: address}); err != nil {
		t.Fatal(err)
	}
	if got := installer(t, "", "member", path); got != "none||\n" {
		t.Errorf("after it has left: %q", got)
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "coordinator.sh"))
	if err != nil || !strings.Contains(string(script), `[ "$state" = `+string(Leaving)+` ]`) {
		t.Errorf("coordinator.sh does not know the state %q: %v", Leaving, err)
	}
}

func TestTheInstallersSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local-secrets.yml")
	const before = "# Settings of this Salem server.\nvillage_server_name: \"village.example.com\"\ndatabase_password: \"a: b\"\n"
	is := func(want string) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%v\ngot  %q\nwant %q", err, got, want)
		}
	}
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	installer(t, `{"coordinator_server_name": "world.example.com", "coordinator_admin": true}`, "store", path)
	is(before + "coordinator_server_name: \"world.example.com\"\ncoordinator_admin: true\n")
	installer(t, `{"coordinator_server_name": "world.example.com", "coordinator_admin": null}`, "store", path)
	is(before + "coordinator_server_name: \"world.example.com\"\n")
	installer(t, `{"coordinator_server_name": null, "coordinator_admin": null}`, "store", path)
	is(before)
	if err := os.WriteFile(path, []byte(before+"\"coordinator_server_name\": \"by.hand.example.com\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	installer(t, `{"coordinator_server_name": null}`, "store", path)
	is(before)
}

// The answer is the exit status. The text is only for a person.
func TestTheInstallerAsksWhoIsConnected(t *testing.T) {
	const states = `{"Old Town":{"connected":true},"Beverly":{"connected":false,"reason":{"refused":"cannot_save","message":"yes"}},"Lynn":{"connected":false}}`
	for name, want := range map[string]string{"Old Town": "", "Beverly": "yes", "Lynn": "it has not come yet", "Salem": "it has not come yet"} {
		cmd := helperCommand(t, states, "linked", name)
		out, err := cmd.Output()
		if got := strings.TrimSpace(string(out)); got != want || (err == nil) != (want == "") {
			t.Errorf("%s: %q, %v, want %q", name, got, err, want)
		}
	}
}
