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

// installer runs one command of infrastructure/coordinator-helper.py, which coordinator.sh uses.
// It writes the file of this package without the engine, so the two must agree about its shape.
func installer(t *testing.T, stdin string, args ...string) string {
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
	if got := installer(t, "", "member", path); got != "none\n\n\n\n" {
		t.Errorf("without a file: %q", got)
	}
	installer(t, `{"address":"`+address+`","key":"`+key+`"}`+"\n", "join", path)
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

	// And what the engine writes, the script reads.
	m.State, m.SignsOf = Joined, address
	if err := writeFile(dir, m); err != nil {
		t.Fatal(err)
	}
	hash, _ := wire.HashKey(key)
	want := "joined\n" + address + "\n" + address + "\n" + hex.EncodeToString(hash) + "\n"
	if got := installer(t, "", "member", path); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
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
}

func TestTheInstallerAsksWhoIsConnected(t *testing.T) {
	const states = `{"Old Town":{"connected":true},"Beverly":{"connected":false,"reason":{"refused":"cannot_save","message":"it has not saved"}},"Lynn":{"connected":false}}`
	for name, want := range map[string]string{"Old Town": "yes", "Beverly": "it has not saved", "Lynn": "it has not come yet", "Salem": "it has not come yet"} {
		if got := strings.TrimSpace(installer(t, states, "linked", name)); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
