package villagelink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// join_test.go — the rows of the walk tables of LLM-1638 that need no real coordinator: R1, R2,
// R16 to R20 and C1 to C8. The way with a real one is in cmd/engine.

const home = "https://salem.example.com"

// owner is a coordinator that says what the test wants.
type owner struct {
	url    string
	mu     sync.Mutex
	answer wire.Refusal // the zero value: come in
	logins []http.Header
	talk   func(ctx context.Context, conn *websocket.Conn)
}

func newOwner(t *testing.T, first wire.Refusal) *owner {
	t.Helper()
	o := &owner{answer: first, talk: silent}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.logins = append(o.logins, r.Header)
		answer, talk := o.answer, o.talk
		o.mu.Unlock()
		if answer.Refused != "" {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(answer)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		talk(t.Context(), conn)
	}))
	t.Cleanup(server.Close)
	o.url = "ws" + strings.TrimPrefix(server.URL, "http") + "/link"
	return o
}

func (o *owner) says(r wire.Refusal) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.answer = r
}

// came is how often somebody logged in, and the keys in their order, each one once.
func (o *owner) came() (n int, keys []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, h := range o.logins {
		k := strings.TrimPrefix(h.Get("Authorization"), "Bearer ")
		if len(keys) == 0 || keys[len(keys)-1] != k {
			keys = append(keys, k)
		}
	}
	return len(o.logins), keys
}

// quiet reports whether nobody logs in any more.
func (o *owner) quiet() bool {
	before, _ := o.came()
	time.Sleep(100 * time.Millisecond) // five times the longest wait of quick
	after, _ := o.came()
	return before == after
}

var waits = wire.Refusal{Refused: wire.Waiting, Message: "the owner has not answered yet", Code: "K7QM-2XRD"}

// clock is one that the test sets.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func salemIn(dir string) Config {
	return Config{StateDir: dir, VillageID: salem, VillageName: func() string { return "Salem" }, VillageAddress: home}
}

// quick makes a link that tries again at once.
func quick(c Config) (*Link, *clock) {
	l := New(c)
	l.limits = fastLimits
	l.limits.askWait, l.limits.look = 20*time.Millisecond, 10*time.Millisecond
	at := &clock{at: time.Date(2026, 12, 30, 14, 2, 11, 0, time.UTC)}
	l.clock = at.now
	return l, at
}

func (l *Link) is(t *testing.T, want State) Membership {
	t.Helper()
	until(t, l, string(want), func(Status) bool { return l.state() == want })
	return l.Membership()
}

// state may be called by until, which holds no lock.
func (l *Link) state() State { return l.Membership().State }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func onDisk(t *testing.T, dir string) stored {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	for late := time.Now().Add(patience); err != nil && time.Now().Before(late); { // on Windows it cannot be read while it is replaced
		time.Sleep(time.Millisecond)
		data, err = os.ReadFile(filepath.Join(dir, fileName))
	}
	must(t, err)
	var f stored
	must(t, json.Unmarshal(data, &f))
	return f
}

func TestAddressOfACoordinator(t *testing.T) {
	const good = "wss://world.example.com/link"
	for raw, want := range map[string]string{
		"world.example.com": good, " World.Example.com ": good, "https://world.example.com": good, "https://world.example.com/": good,
		"wss://world.example.com/link": good, "wss://world.example.com": good, "world.example.com/link": good,
		"ws://127.0.0.1:8091/link": "ws://127.0.0.1:8091/link", "ws://[::1]:8091": "ws://[::1]:8091/link", "ws://localhost/link": "ws://localhost/link",
		"": "", "world": "", "localhost": "", "http://world.example.com": "", "ws://world.example.com/link": "", "ws://localhost.example.com/link": "",
		"wss://world.example.com:8443/link": "", "10.0.0.5": "", "https://[::1]": "", "wss://127.0.0.1/link": "", "world.example.com/other": "",
		"https://me:" + key + "@world.example.com": "", "https://world.example.com?x=" + key: "", "https://world.example.com#x": "",
		"-world.example.com": "", "world..com": "", "wörld.example.com": "", "world.example.com\nx": "", "javascript://world.example.com": "",
		strings.Repeat("a", 60) + "." + strings.Repeat("b.", 150) + "com": "",
	} {
		got, err := ParseAddress(raw)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q becomes %q, %v", raw, got, err)
		}
		if err != nil && strings.Contains(err.Error(), key[:20]) {
			t.Errorf("the error repeats what was typed: %v", err)
		}
		if again, err := ParseAddress(got); want != "" && (again != got || err != nil) {
			t.Errorf("%q becomes %q the second time, %v", got, again, err)
		}
	}
	if HostOf(good) != "world.example.com" || HostOf("") != "" || !OnThisMachine("ws://127.0.0.1:1/link") || OnThisMachine(good) {
		t.Error("HostOf or OnThisMachine")
	}
}

// However somebody prints what has the key in it, the key is not there.
func TestTheKeyIsNeverPrinted(t *testing.T) {
	k, err := NewKey(key)
	must(t, err)
	l := newLink(config("wss://world.example.com/link"))
	l.target = &target{address: "a", key: k}
	for what, v := range map[string]any{"the key": k, "a pointer": &k, "a membership": l.member, "a target": l.target, "the link": l, "what an admin reads": l.Membership()} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			if text := fmt.Sprintf(format, v); strings.Contains(text, key) || strings.Contains(text, fmt.Sprintf("%x", key)) {
				t.Errorf("%s with %s has the key", what, format)
			}
		}
	}
	if data, _ := json.Marshal(struct{ K Key }{k}); string(data) != `{"K":"(key)"}` {
		t.Errorf("as JSON it is %s", data)
	}
	if _, err := NewKey(key[:60]); err == nil || strings.Contains(err.Error(), key[:20]) {
		t.Errorf("a bad key: %v", err)
	}
}

func TestTheFile(t *testing.T) {
	out := logged(t)
	const address = "wss://world.example.com/link"
	k, err := NewKey(key)
	must(t, err)
	since := time.Date(2026, 12, 30, 14, 2, 11, 0, time.UTC)
	for _, m := range []membership{
		{State: None, Since: since, AnswerRead: true, SignsOf: address},
		{State: Asking, Address: address, Key: k, Since: since, AnswerRead: true},
		{State: Joined, Address: address, Key: k, Since: since, SignsOf: address},
		{State: Declined, Address: address, Since: since},
		{State: Unanswered, Address: address, Key: k, Since: since},
	} {
		dir := t.TempDir()
		must(t, writeFile(dir, m))
		got, err := readFile(dir)
		if err != nil || got.State != m.State || got.Address != m.Address || got.Key.text() != m.Key.text() || !got.Since.Equal(m.Since) || got.AnswerRead != m.AnswerRead || got.SignsOf != m.SignsOf {
			t.Errorf("%s: %+v, %v", m.State, got, err)
		}
		files, _ := os.ReadDir(dir)
		info, err := os.Stat(filepath.Join(dir, fileName))
		must(t, err)
		if len(files) != 1 || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %d files, mode %v", m.State, len(files), info.Mode())
		}
	}
	// C4: a file that cannot be used is kept, and the log has nothing of it.
	for what, text := range map[string]string{
		"no JSON": key, "half": `{"state":"joined","address":"` + address + `","key":"` + key, "nothing": "", "another state": `{"state":"x","key":"` + key + `"}`,
		"a bad key": `{"state":"joined","address":"` + address + `","key":"` + key[:60] + `"}`, "no key": `{"state":"asking","address":"` + address + `"}`,
		"a bad address": `{"state":"joined","address":"ws://world.example.com/link","key":"` + key + `"}`, "an address without a state": `{"state":"none","address":"` + address + `"}`,
	} {
		for setting, want := range map[string]State{"": None, address: Lost, "no address": None} {
			dir := t.TempDir()
			must(t, os.WriteFile(filepath.Join(dir, fileName), []byte(text), 0o600))
			c := salemIn(dir)
			c.Setting = setting
			m := New(c).Membership()
			if m.State != want || want == Lost && m.Address != address {
				t.Errorf("%s with the setting %q: %+v", what, setting, m)
			}
			if kept, err := os.ReadFile(filepath.Join(dir, fileName+".bad")); err != nil || string(kept) != text {
				t.Errorf("%s: it is not kept: %v", what, err)
			}
		}
	}
	if strings.Contains(out(), key[:20]) {
		t.Error("the key is in the log")
	}
	// And it goes when there is something new.
	{
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, fileName), []byte(key), 0o600))
		c := salemIn(dir)
		c.Setting = address
		l, _ := quick(c)
		start(t, l)
		must(t, l.Leave(t.Context()))
		if files, _ := os.ReadDir(dir); len(files) != 1 || onDisk(t, dir).State != None {
			t.Errorf("after leaving there are %d files", len(files))
		}
	}
	// What an engine left that died while it wrote the file is taken away.
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, fileName+"-123"), []byte(key), 0o600))
	New(salemIn(dir))
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("%d files are left", len(files))
	}
	// Without a place nothing is written anywhere.
	if err := writeFile("", membership{State: None}); !errors.Is(err, ErrNoPlace) {
		t.Error(err)
	}
}

// The coordinator knows our key, and may send it back.
func TestTheCoordinatorSaysOurKey(t *testing.T) {
	out := logged(t)
	o := newOwner(t, wire.Refusal{Refused: "from the future", Message: "x " + key})
	k, _ := NewKey(key)
	l, _ := quick(salemIn(t.TempDir()))
	start(t, l)
	must(t, l.Join(t.Context(), o.url, k))
	s := until(t, l, "the refusal", func(s Status) bool { return s.LastFailure != nil })
	if text := fmt.Sprintf("%+v", s.LastFailure) + out(); strings.Contains(text, key) || !strings.Contains(text, "(key)") {
		t.Errorf("the key is in %s", text)
	}
	o.mu.Lock()
	o.answer, o.talk = wire.Refusal{}, func(ctx context.Context, conn *websocket.Conn) {
		list := roads()
		list.Insane = &wire.Refusal{Refused: "x", Message: key}
		say(t, conn, list)
		silent(ctx, conn)
	}
	o.mu.Unlock()
	s = until(t, l, "the reason", func(s Status) bool { return s.Insane != nil })
	if strings.Contains(fmt.Sprintf("%+v", *s.Insane)+out(), key) {
		t.Error("the key is in the reason or in the log")
	}
}

// A coordinator has the key of its villages, and could log in with it at another one as if it
// were the village. The proof is good for one host name only.
func TestTheProofIsForOneCoordinator(t *testing.T) {
	l := newLink(config("wss://world.example.com/link"))
	l.target = &target{address: l.member.Address, key: l.member.Key}
	hash, err := wire.HashKey(key)
	must(t, err)
	proof, ok := l.Proof("n")
	if !ok || proof != wire.Proof(hash, "world.example.com", "n") || proof == wire.Proof(hash, "other.example.com", "n") {
		t.Error("the proof is not for the coordinator of this village")
	}
}

// The world does not take the setting at first.
func TestTheSettingIsToldAgain(t *testing.T) {
	logged(t)
	o := newOwner(t, waits)
	l, _ := quick(salemIn(t.TempDir()))
	told := make(chan string, 10)
	fails := true
	l.OnAddress(func(_ context.Context, address string) error {
		if fails {
			fails = false
			return context.DeadlineExceeded
		}
		told <- address
		return nil
	})
	start(t, l)
	must(t, l.Join(t.Context(), o.url, Key{}))
	select {
	case address := <-told:
		if address != o.url {
			t.Error(address)
		}
	case <-time.After(patience):
		t.Error("it is never told")
	}
}

// The usual way: asked, waited, approved, read. R1 and R2 are in it: the answer comes to each
// login, and after a new start of the engine the same request goes on.
func TestAVillageAsksAndIsApproved(t *testing.T) {
	out := logged(t)
	o, dir := newOwner(t, wire.Refusal{Refused: wire.Checking, Message: "looking"}), t.TempDir()
	var settings []string
	begin := func() (*Link, func()) {
		l, _ := quick(salemIn(dir))
		l.OnAddress(func(_ context.Context, address string) error { settings = append(settings, address); return nil })
		return l, start(t, l)
	}
	l, stop := begin()
	if m := l.Membership(); m.State != None || !m.AnswerRead || l.InUse() {
		t.Fatalf("at first: %+v", m)
	}
	if _, ok := l.Proof("n"); ok {
		t.Error("a proof without a coordinator")
	}
	must(t, l.Join(t.Context(), o.url, Key{}))
	if m := l.Membership(); m.State != Asking || m.Address != o.url || m.Code != "" || !m.AnswerRead || onDisk(t, dir).State != Asking {
		t.Errorf("after the join: %+v", m)
	}
	o.says(waits)
	until(t, l, "the code", func(Status) bool { return l.Membership().Code == waits.Code })
	proof, ok := l.Proof("nonce")
	hash, err := wire.HashKey(onDisk(t, dir).Key)
	if err != nil || !ok || proof != wire.Proof(hash, HostOf(o.url), "nonce") {
		t.Errorf("the proof: %v %v", ok, err)
	}
	if err := l.Join(t.Context(), o.url, Key{}); !errors.Is(err, ErrNotNow) {
		t.Errorf("a second join: %v", err)
	}
	if err := l.AskAgain(t.Context()); !errors.Is(err, ErrNothing) {
		t.Errorf("ask again while it asks: %v", err)
	}

	stop() // R1
	l, _ = begin()
	until(t, l, "the code after a new start", func(Status) bool { return l.Membership().Code == waits.Code })
	o.says(wire.Refusal{})
	m := l.is(t, Joined)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	if m = l.Membership(); m.Code != "" || m.AnswerRead {
		t.Errorf("approved: %+v", m)
	}
	if f := onDisk(t, dir); f.State != Joined || f.SignsOf != o.url || f.AnswerRead {
		t.Errorf("the file: %+v", f)
	}
	must(t, l.Seen(t.Context()))
	if !l.Membership().AnswerRead || !onDisk(t, dir).AnswerRead {
		t.Error("the answer is not read")
	}
	if _, keys := o.came(); len(keys) != 1 || len(keys[0]) != 64 {
		t.Errorf("it came with %d keys", len(keys))
	} else if strings.Contains(out(), keys[0]) {
		t.Error("the key is in the log")
	}
	o.mu.Lock()
	h := o.logins[0]
	o.mu.Unlock()
	if h.Get(wire.HeaderAddress) != home || h.Get(wire.HeaderVillageID) != salem {
		t.Errorf("the login: %v", h.Get(wire.HeaderAddress))
	}
	if len(settings) != 1 || settings[0] != o.url {
		t.Errorf("the setting was told %q", settings)
	}
}

// What each word of the coordinator does to a village that asks, and to one that has joined.
func TestWhatARefusalDoes(t *testing.T) {
	logged(t)
	for word, want := range map[string]State{
		wire.Waiting: "", wire.Checking: "", wire.Unreachable: "", wire.AnotherVillage: "", wire.Full: "", wire.NameTaken: "", wire.AnotherName: "",
		wire.InUse: "" /* C8 */, wire.Unavailable: "" /* R19 */, wire.WrongKey: "", wire.CannotSave: "", wire.Restored: "", "from the future": "",
		wire.Declined: Declined, wire.Revoked: Ended,
	} {
		for _, before := range []State{Asking, Joined} {
			t.Run(word+" "+string(before), func(t *testing.T) {
				t.Parallel()
				o, dir := newOwner(t, wire.Refusal{Refused: word, Message: "m"}), t.TempDir()
				k, _ := NewKey(key)
				must(t, writeFile(dir, membership{State: before, Address: o.url, Key: k, Since: time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC), AnswerRead: true}))
				l, _ := quick(salemIn(dir))
				start(t, l)
				if want == "" {
					until(t, l, "the refusal", func(s Status) bool { return s.LastFailure != nil && s.LastFailure.Refused == word })
					for late := time.Now().Add(patience); ; time.Sleep(time.Millisecond) {
						if n, _ := o.came(); n >= 3 {
							break
						}
						if time.Now().After(late) {
							t.Fatal("it does not come again")
						}
					}
					if m := l.Membership(); m.State != before || !m.AnswerRead {
						t.Errorf("%+v", m)
					}
					return
				}
				m := l.is(t, want)
				if f := onDisk(t, dir); m.AnswerRead || f.State != want || f.Key != "" || f.Address != o.url {
					t.Errorf("%+v, and the file %+v", m, f)
				}
				if !o.quiet() {
					t.Error("it goes on asking")
				}
				if _, ok := l.Proof("n"); ok {
					t.Error("a proof for a coordinator that is not in use")
				}
			})
		}
	}
}

// R17: refused, and asked again. The old key is burnt, and a day has to pass.
func TestAskAgain(t *testing.T) {
	logged(t)
	o, dir := newOwner(t, wire.Refusal{Refused: wire.Declined}), t.TempDir()
	l, at := quick(salemIn(dir))
	start(t, l)
	must(t, l.Join(t.Context(), o.url, Key{}))
	l.is(t, Declined)
	var early ErrTooEarly
	for what, ask := range map[string]func() error{
		"ask again": func() error { return l.AskAgain(t.Context()) }, "join": func() error { return l.Join(t.Context(), o.url, Key{}) },
	} {
		if err := ask(); !errors.As(err, &early) || !early.At.Equal(l.Membership().AskAgainAt) || !early.At.Equal(at.now().Add(24*time.Hour)) {
			t.Errorf("%s at once: %v", what, err)
		}
	}
	at.add(24 * time.Hour)
	o.says(wire.Refusal{Refused: wire.Revoked})
	must(t, l.AskAgain(t.Context()))
	l.is(t, Ended)
	o.says(waits)
	must(t, l.AskAgain(t.Context())) // whose connection was ended need not wait
	until(t, l, "the code", func(Status) bool { return l.Membership().Code != "" })
	if _, keys := o.came(); len(keys) != 3 {
		t.Errorf("%d keys for three requests", len(keys))
	}
}

// R18 and R20: nobody answers. Only the wall clock counts, and it can jump.
func TestNobodyAnswers(t *testing.T) {
	logged(t)
	o, dir := newOwner(t, waits), t.TempDir()
	l, at := quick(salemIn(dir))
	start(t, l)
	must(t, l.Join(t.Context(), o.url, Key{}))
	until(t, l, "the code", func(Status) bool { return l.Membership().Code != "" })
	at.add(-48 * time.Hour)
	time.Sleep(50 * time.Millisecond)
	if l.state() != Asking {
		t.Error("a clock that goes back ends it")
	}
	at.add(48*time.Hour + 14*24*time.Hour)
	if m := l.is(t, Unanswered); m.AnswerRead || m.Code != "" {
		t.Errorf("%+v", m)
	}
	if !o.quiet() {
		t.Error("it goes on asking")
	}
	must(t, l.AskAgain(t.Context()))
	until(t, l, "the code again", func(Status) bool { return l.Membership().Code != "" })
	if _, keys := o.came(); len(keys) != 1 {
		t.Errorf("%d keys: the code would be another one", len(keys))
	}
	// One that has joined does not end by time.
	o.says(wire.Refusal{})
	l.is(t, Joined)
	at.add(1000 * time.Hour)
	time.Sleep(50 * time.Millisecond)
	if l.state() != Joined {
		t.Errorf("it is %s after a long time", l.state())
	}
}

// Who cannot join, and why. C5 and C5b, and C7: a copy of the database has no file.
func TestWhoCannotJoin(t *testing.T) {
	logged(t)
	const here, there = "wss://world.example.com/link", "wss://other.example.com/link"
	k, _ := NewKey(key)
	signs := func() ([]string, bool) { return []string{beverly}, true }
	for what, tc := range map[string]struct {
		file    *membership
		change  func(*Config)
		signs   func() ([]string, bool)
		address string
		key     Key
		want    error
	}{
		"nothing stands against it":        {address: here},
		"no place":                         {change: func(c *Config) { c.StateDir = "" }, address: here, want: ErrNoPlace},
		"no id":                            {change: func(c *Config) { c.VillageID = "" }, address: here, want: ErrNoID},
		"no address of its own":            {change: func(c *Config) { c.VillageAddress = "" }, address: here, want: ErrNoAddress},
		"no address, but an invitation":    {change: func(c *Config) { c.VillageAddress = "" }, address: here, key: k},
		"joined":                           {file: &membership{State: Joined, Address: here, Key: k}, address: here, want: ErrNotNow},
		"joined elsewhere, invited":        {file: &membership{State: Joined, Address: here, Key: k}, address: there, key: k, want: ErrNotNow},
		"joined, with a new key":           {file: &membership{State: Joined, Address: here, Key: k}, address: here, key: k},
		"refused, another one":             {file: &membership{State: Declined, Address: here}, address: there, want: ErrLeaveFirst{"world.example.com"}},
		"refused, now invited":             {file: &membership{State: Declined, Address: here, Since: time.Now()}, address: here, key: k},
		"lost, the same one":               {change: func(c *Config) { c.Setting = here }, signs: signs, address: here},
		"lost, another one":                {change: func(c *Config) { c.Setting = here }, address: there, want: ErrLeaveFirst{"world.example.com"}},
		"left, with signs, another one":    {file: &membership{State: None, SignsOf: here}, signs: signs, address: there, want: ErrOldSigns{"world.example.com"}},
		"left, with signs, the same one":   {file: &membership{State: None, SignsOf: here}, signs: signs, address: here},
		"left, without signs, another one": {file: &membership{State: None, SignsOf: here}, address: there},
		"signs of nobody knows where":      {signs: signs, address: here, want: ErrOldSigns{}},
		"nobody knows if there are signs":  {signs: func() ([]string, bool) { return nil, false }, address: here, want: ErrOldSigns{}},
	} {
		dir := t.TempDir()
		if tc.file != nil {
			must(t, writeFile(dir, *tc.file))
		}
		c := salemIn(dir)
		if tc.change != nil {
			tc.change(&c)
		}
		l, _ := quick(c)
		l.SetWishes(tc.signs)
		before := l.Membership()
		ctx, end := context.WithCancel(t.Context())
		l.clock = time.Now
		if err := l.join(ctx, tc.address, tc.key); err != tc.want {
			t.Errorf("%s: %v, want %v", what, err, tc.want)
		}
		after := l.Membership()
		if tc.want == nil && (after.State != Asking || after.Address != tc.address) || tc.want != nil && after != before {
			t.Errorf("%s: %+v", what, after)
		}
		end()
		l.halt()
	}
}

// Leaving, and R16: a request that is called off. Nothing of the key stays.
func TestLeave(t *testing.T) {
	logged(t)
	o, dir := newOwner(t, waits), t.TempDir()
	l, _ := quick(salemIn(dir))
	var between Between
	asked := 0
	var second *Between // what the second question of one order hears
	l.SetBetween(func(context.Context) (Between, error) {
		if asked++; second != nil && asked%2 == 0 {
			return *second, nil
		}
		return between, nil
	})
	start(t, l)
	gone := func(what, signsOf string) {
		t.Helper()
		if m := l.Membership(); m.State != None || m.Address != "" || m.Code != "" {
			t.Errorf("%s: %+v", what, m)
		}
		if f := onDisk(t, dir); f.State != None || f.Key != "" || f.Address != "" || f.SignsOf != signsOf {
			t.Errorf("%s: the file %+v", what, f)
		}
		if !o.quiet() {
			t.Errorf("%s: it goes on asking", what)
		}
	}
	must(t, l.Leave(t.Context())) // nothing to leave
	must(t, l.Join(t.Context(), o.url, Key{}))
	until(t, l, "the code", func(Status) bool { return l.Membership().Code != "" })
	must(t, l.Leave(t.Context()))
	gone("called off", "")

	o.says(wire.Refusal{})
	must(t, l.Join(t.Context(), o.url, Key{}))
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	l.is(t, Joined)
	josiah := Between{Away: []Traveler{{"Josiah Thorne", "Beverly"}}}
	between = josiah
	came, _ := o.came()
	var travelers ErrTravelers
	if err := l.Leave(t.Context()); !errors.As(err, &travelers) || len(travelers.Away) != 1 || travelers.Away[0].Name != "Josiah Thorne" {
		t.Errorf("with somebody away: %v", err)
	}
	if n, _ := o.came(); n != came {
		t.Error("the connection was cut for a no")
	}
	// Somebody went in the last moment, when the roads were not shut yet.
	between, second, asked = Between{}, &josiah, 0
	if err := l.Leave(t.Context()); !errors.As(err, &travelers) {
		t.Errorf("in the last moment: %v", err)
	}
	until(t, l, "linked again", func(s Status) bool { return s.Linked })
	if l.state() != Joined {
		t.Errorf("it is %s", l.state())
	}
	second = nil
	l.between = func(context.Context) (Between, error) { return Between{}, context.DeadlineExceeded }
	if err := l.Leave(t.Context()); err == nil || l.state() != Joined {
		t.Errorf("the world does not answer: %v, and it is %s", err, l.state())
	}
	l.between = func(context.Context) (Between, error) { return Between{}, nil }
	must(t, l.Leave(t.Context()))
	gone("left", o.url)
	if _, err := l.Send(beverly, "talk", 1); err != ErrImpassable {
		t.Errorf("a message after that: %v", err)
	}
}

// C1 and C1b: the coordinator changes while a handler works, or waits for the world, and while
// something runs beside the handlers. Nothing of the old one goes on after it.
func TestNothingRunsAfterAChange(t *testing.T) {
	logged(t)
	o := newOwner(t, wire.Refusal{})
	o.talk = func(ctx context.Context, conn *websocket.Conn) {
		for i := range 20 {
			say(t, conn, wire.Message{Type: wire.TypeMessage, From: beverly, Session: "s", ID: fmt.Sprint(i), Kind: "talk", Body: []byte("1")})
		}
		silent(ctx, conn)
	}
	l, _ := quick(salemIn(t.TempDir()))
	began := make(chan struct{}, 100)
	var mu sync.Mutex
	handled, beside, late := 0, false, false
	world := make(chan struct{}) // it never answers, like a world that waits for the link would
	l.Handle("talk", func(ctx context.Context, _ wire.Message) {
		began <- struct{}{}
		select {
		case <-world:
		case <-ctx.Done():
		}
		mu.Lock()
		defer mu.Unlock()
		handled++
		late = late || beside
	})
	l.OnEnd(func() { mu.Lock(); defer mu.Unlock(); beside = true })
	start(t, l)
	must(t, l.Join(t.Context(), o.url, Key{}))
	<-began
	must(t, l.Leave(t.Context()))
	mu.Lock()
	n, ended := handled, beside
	mu.Unlock()
	if n != 1 || !ended {
		t.Errorf("%d messages were handled, and what runs beside has ended: %v", n, ended)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if handled != n || late {
		t.Errorf("a message was handled after the change")
	}
}

// C2: the engine stops while somebody joins.
func TestTheEngineStopsMeanwhile(t *testing.T) {
	logged(t)
	o := newOwner(t, waits)
	l, _ := quick(salemIn(t.TempDir()))
	hold, held := make(chan struct{}), make(chan struct{})
	var once sync.Once
	l.OnAddress(func(ctx context.Context, _ string) error { once.Do(func() { close(held) }); <-hold; return ctx.Err() })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); l.Run(ctx) }()
	first := make(chan error, 1)
	go func() { first <- l.Join(t.Context(), o.url, Key{}) }()
	<-held
	cancel()
	close(hold)
	<-done
	if err := <-first; err != nil && !errors.Is(err, ErrStopped) {
		t.Errorf("the join that was under way: %v", err)
	}
	if err := l.Leave(t.Context()); !errors.Is(err, ErrStopped) {
		t.Errorf("an order after the end: %v", err)
	}
	// Whoever waits for an order and goes away is not held.
	l, _ = quick(salemIn(t.TempDir()))
	short, end := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer end()
	if err := l.Join(short, o.url, Key{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("nobody runs it: %v", err)
	}
}

// C3: the disk is full, or only the last sync fails. The answer says what is true.
func TestTheFileCannotBeWritten(t *testing.T) {
	logged(t)
	full := func(string, membership) error { return fs.ErrPermission }
	o, dir := newOwner(t, wire.Refusal{}), t.TempDir()
	l, _ := quick(salemIn(dir))
	var mu sync.Mutex
	disk := full
	l.toDisk = func(dir string, m membership) error { mu.Lock(); defer mu.Unlock(); return disk(dir, m) }
	is := func(f func(string, membership) error) { mu.Lock(); defer mu.Unlock(); disk = f }
	start(t, l)
	if err := l.Join(t.Context(), o.url, Key{}); !errors.Is(err, ErrNotStored) || l.state() != None {
		t.Errorf("a full disk: %v, and it is %s", err, l.state())
	}
	if n, _ := o.came(); n != 0 {
		t.Error("it asked with a key that is stored nowhere")
	}
	// The file is there, and only the sync of the directory fails.
	is(func(dir string, m membership) error { _ = writeFile(dir, m); return errors.New("the sync failed") })
	must(t, l.Join(t.Context(), o.url, Key{}))
	l.is(t, Joined)
	until(t, l, "linked", func(s Status) bool { return s.Linked })

	is(full)
	if err := l.Leave(t.Context()); !errors.Is(err, ErrNotStored) || l.state() != Joined {
		t.Errorf("leave with a full disk: %v, and it is %s", err, l.state())
	}
	until(t, l, "linked again", func(s Status) bool { return s.Linked })

	// What the coordinator says has happened, whatever the disk does. It is written later.
	o.says(wire.Refusal{Refused: wire.Revoked})
	is(writeFile)
	must(t, l.Leave(t.Context()))
	must(t, l.Join(t.Context(), o.url, Key{}))
	is(full)
	l.is(t, Ended)
	is(writeFile)
	for late := time.Now().Add(patience); onDisk(t, dir).State != Ended; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("it is never written")
		}
	}
}

// With an invitation the village gets a new key while it is joined, for example because the old
// one got into wrong hands.
func TestAnInvitation(t *testing.T) {
	logged(t)
	o, dir := newOwner(t, wire.Refusal{}), t.TempDir()
	c := salemIn(dir)
	c.VillageAddress = ""
	l, _ := quick(c)
	start(t, l)
	for _, text := range []string{key, strings.Repeat("ab", 32)} {
		k, err := NewKey(text)
		must(t, err)
		must(t, l.Join(t.Context(), o.url, k))
		l.is(t, Joined)
		if f := onDisk(t, dir); f.Key != text {
			t.Error("another key is stored")
		}
	}
	if _, keys := o.came(); len(keys) != 2 || keys[0] != key {
		t.Errorf("it came with %d keys", len(keys))
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, sent := o.logins[0][http.CanonicalHeaderKey(wire.HeaderAddress)]; sent {
		t.Error("it says an address that it does not know")
	}
}

// A new name while it asks: the code is for another name, so it asks at once.
func TestANewNameIsAskedWithAtOnce(t *testing.T) {
	logged(t)
	o := newOwner(t, wire.Refusal{Refused: wire.NameTaken})
	var mu sync.Mutex
	name := "Salem"
	c := salemIn(t.TempDir())
	c.VillageName = func() string { mu.Lock(); defer mu.Unlock(); return name }
	l, _ := quick(c)
	l.limits.personWait, l.limits.report = time.Hour, 10*time.Millisecond
	start(t, l)
	must(t, l.Join(t.Context(), o.url, Key{}))
	until(t, l, "the refusal", func(s Status) bool { return s.LastFailure != nil })
	mu.Lock()
	name = "Lynn"
	mu.Unlock()
	o.says(waits)
	until(t, l, "the code", func(Status) bool { return l.Membership().Code != "" })
	o.mu.Lock()
	defer o.mu.Unlock()
	if last := o.logins[len(o.logins)-1].Get(wire.HeaderReport); !strings.Contains(last, `"Lynn"`) {
		t.Errorf("it says %s", last)
	}
}
