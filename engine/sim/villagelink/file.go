package villagelink

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// file.go — the coordinator of this village, on the disk (LLM-1638). It is a file beside the
// crash log, and not in the database: GET /umbilical/settings shows every setting, and each
// copy of the database would be a village that can log in as this one. So a server that is
// rebuilt from a backup of its database has to ask again.

const fileName = "coordinator.json"

// Key is the key of this village for its coordinator. However it is printed or made into JSON,
// its text is "(key)". fmt calls Format only where it may read the field, so the text itself is
// behind a function: the worst that a field like that shows is an address in memory.
type Key struct{ reveal func() string }

// NewKey takes a key that somebody was given. The error does not repeat it.
func NewKey(text string) (Key, error) {
	if _, err := wire.HashKey(text); err != nil {
		return Key{}, err
	}
	return Key{func() string { return text }}, nil
}

func (k Key) text() string {
	if k.reveal == nil {
		return ""
	}
	return k.reveal()
}

func (k Key) none() bool { return k.reveal == nil }

func (Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "(key)") }

func (Key) MarshalJSON() ([]byte, error) { return []byte(`"(key)"`), nil }

// State is how this village stands with its coordinator.
type State string

const (
	None       State = "none"       // it has no coordinator
	Asking     State = "asking"     // it asks to join, and waits
	Joined     State = "joined"     // its coordinator has let it in
	Declined   State = "declined"   // the owner of the coordinator said no
	Ended      State = "ended"      // the owner has ended the connection
	Unanswered State = "unanswered" // the owner has not answered for long
	Lost       State = "lost"       // it has a coordinator, and the file with the key is gone
	Leaving    State = "leaving"    // it leaves it, and calls everybody home first (leave.go)
)

// tries reports whether the village wants a connection to its coordinator.
func (s State) tries() bool { return s == Asking || s == Joined }

// membership is what the file has. It is a value: a change makes another one.
type membership struct {
	State      State
	Address    string // like wss://world.example.com/link, and "" in None
	Key        Key    // none in None, Declined, Ended and Lost, and perhaps in Leaving
	Since      time.Time
	AnswerRead bool // an admin has read the last answer of the coordinator
	// Unconfirmed is the coordinator that the village has left without an answer, only in None.
	Unconfirmed string
}

// connects reports whether there is a coordinator to connect to. One that is left is still
// needed: the people come home through it.
func (m membership) connects() bool {
	return m.State.tries() || m.State == Leaving && !m.Key.none()
}

// stored is the file. Only this file has the key as a text.
type stored struct {
	State       State     `json:"state"`
	Address     string    `json:"address,omitempty"`
	Key         string    `json:"key,omitempty"`
	Since       time.Time `json:"since"`
	AnswerRead  bool      `json:"answer_read"`
	Unconfirmed string    `json:"unconfirmed,omitempty"`
}

// errNoFile: there is none, which is not a fault.
var errNoFile = errors.New("there is no file")

// readFile reads the file. An error never has a part of its content in it.
func readFile(dir string) (membership, error) {
	if dir == "" {
		return membership{}, errNoFile
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return membership{}, errNoFile
	}
	if err != nil {
		return membership{}, err // it has the path
	}
	var f stored
	if json.Unmarshal(data, &f) != nil {
		return membership{}, errors.New("it is not the JSON that it should be")
	}
	m := membership{State: f.State, Address: f.Address, Since: f.Since, AnswerRead: f.AnswerRead, Unconfirmed: f.Unconfirmed}
	for _, address := range []string{f.Address, f.Unconfirmed} {
		if address == "" {
			continue
		}
		if good, err := ParseAddress(address); err != nil || good != address {
			return membership{}, errors.New("an address in it is not good")
		}
	}
	switch f.State {
	case None, Asking, Joined, Declined, Ended, Unanswered, Lost, Leaving:
	default:
		return membership{}, errors.New("the state in it is not known")
	}
	if (f.State == None) != (f.Address == "") {
		return membership{}, errors.New("the state in it does not fit the address")
	}
	if f.State.tries() || f.State == Unanswered || f.State == Leaving && f.Key != "" {
		if m.Key, err = NewKey(f.Key); err != nil {
			return membership{}, errors.New("the key in it is not good")
		}
	}
	return m, nil
}

// writeFile replaces the file in one step, and returns when it is on the disk. After an error
// the new one can be there all the same, when only the last sync failed.
func writeFile(dir string, m membership) error {
	if dir == "" { // CreateTemp would take the directory for temporary files
		return ErrNoPlace
	}
	data, err := json.Marshal(stored{State: m.State, Address: m.Address, Key: m.Key.text(), Since: m.Since, AnswerRead: m.AnswerRead, Unconfirmed: m.Unconfirmed})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, fileName+"-*") // with the mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // does nothing after the rename
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, fileName)); err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // it cannot sync a directory; only tests run there
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// removeOld takes files away that nobody needs any more and that can have a key in them: "-*" is
// what an engine left that died while it wrote.
func removeOld(dir, what string) {
	if dir == "" {
		return
	}
	left, _ := filepath.Glob(filepath.Join(dir, fileName+what))
	for _, name := range left {
		if err := os.Remove(name); err != nil {
			log.Printf("village link: an old file of the coordinator cannot be removed: %v", err)
		}
	}
}

// tidy takes the bad file away too, which was kept.
func tidy(dir string) { removeOld(dir, "-*"); removeOld(dir, ".bad") }

// loadMembership is what the village begins with. setting is the address that the database has.
// The file counts, and the setting only says that there should be one.
func loadMembership(dir, setting string) membership {
	removeOld(dir, "-*")
	m, err := readFile(dir)
	if err == nil {
		return m
	}
	if !errors.Is(err, errNoFile) {
		log.Printf("village link: the file with the key of the coordinator cannot be used: %v. It is kept as %s.bad", err, fileName)
		if err := os.Rename(filepath.Join(dir, fileName), filepath.Join(dir, fileName+".bad")); err != nil {
			log.Printf("village link: and it cannot be renamed: %v", err)
		}
	}
	if setting == "" {
		return membership{State: None, AnswerRead: true}
	}
	address, err := ParseAddress(setting)
	if err != nil {
		log.Printf("village link: the setting coordinator_address is not an address, and there is no file with a key. This village has no coordinator")
		return membership{State: None, AnswerRead: true}
	}
	log.Printf("village link: NO KEY for %s: %s is not there. An admin has to join again, or leave it", address, fileName)
	return membership{State: Lost, Address: address, Since: time.Now().UTC()}
}

// hostShape is a host name with a dot in it, and never an IP address with a port or a path.
var hostShape = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// ParseAddress makes the address of a coordinator out of what an owner types:
// world.example.com, https://world.example.com or wss://world.example.com/link. All of them are
// the last one. ws:// is only for this same machine, or everybody on the way could read the key.
func ParseAddress(raw string) (string, error) {
	bad := errors.New("the address of a coordinator is like world.example.com")
	text := strings.ToLower(strings.TrimSpace(raw))
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", bad // without what was typed: it could have a password in it
	}
	if path := strings.TrimSuffix(u.Path, "/"); path != "" && path != "/link" {
		return "", bad
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	switch u.Scheme {
	case "https", "wss":
		if u.Port() != "" || ip != nil || len(host) > 253 || !hostShape.MatchString(host) {
			return "", bad
		}
		return "wss://" + host + "/link", nil
	case "ws":
		if host == "localhost" || ip != nil && ip.IsLoopback() {
			return "ws://" + u.Host + "/link", nil
		}
		return "", errors.New("the address of a coordinator begins with wss://, or everybody on the way can read the key")
	}
	return "", bad
}

// OnThisMachine reports whether an address from ParseAddress is one of this same machine, which
// is only for tests and for an operator.
func OnThisMachine(address string) bool { return strings.HasPrefix(address, "ws://") }

// HostOf is what an owner reads of an address: world.example.com.
func HostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Host
}
