package coordinator

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// dashboard_test.go — the rows of the two walk tables of LLM-1609: the login, and each
// action. The service and PostgreSQL are real. The clock of the dashboard is the test's.

const page = "https://world.example.com"

// A request that hangs fails its test, and does not hold up the others.
var client = &http.Client{Timeout: patience}

type panel struct {
	*service
	clock atomic.Int64 // seconds since 1970
	login Login        // of the account jeff
}

func startPanel(t *testing.T) *panel {
	t.Helper()
	p := &panel{service: newService(t)}
	p.clock.Store(time.Now().Unix())
	var err error
	if p.login, _, err = p.store.AddAccount(t.Context(), "jeff"); err != nil {
		t.Fatal(err)
	}
	p.start()
	return p
}

// start runs a new service on the database that is there.
func (p *panel) start() {
	p.t.Helper()
	p.Server = NewServer(p.store)
	if err := p.EnableDashboard(page, "wss://world.example.com/link"); err != nil {
		p.t.Fatal(err)
	}
	p.dashboard.now = func() time.Time { return time.Unix(p.clock.Load(), 0) }
	p.serve("127.0.0.1:0")
	p.eventually("the service knows the accounts", func() bool {
		p.dashboard.mu.Lock()
		defer p.dashboard.mu.Unlock()
		return p.dashboard.accounts != nil
	})
}

func (p *panel) later(d time.Duration) { p.clock.Add(int64(d / time.Second)) }

// code is what the authenticator app shows, with a clock that is wrong by so many steps.
func (p *panel) code(login Login, steps int64) string {
	secret, err := codeSecretText.DecodeString(login.CodeSecret)
	if err != nil {
		p.t.Error(err)
	}
	return codeAt(secret, p.clock.Load()/codeSeconds+steps)
}

// wrongCode has the right shape and is not good now.
func (p *panel) wrongCode() string {
	for n := 0; ; n++ {
		code := fmt.Sprintf("%06d", n)
		if code != p.code(p.login, -1) && code != p.code(p.login, 0) && code != p.code(p.login, 1) {
			return code
		}
	}
}

type reply struct {
	status int
	text   string
	header http.Header
	body   map[string]any
}

func (r reply) is(status int, word string) bool {
	got, _ := r.body["error"].(string)
	return r.status == status && got == word
}

// ask sends a request as the page does. change may make it another one.
func (p *panel) ask(method, path, cookie, body string, change func(*http.Request)) reply {
	p.t.Helper()
	address := strings.TrimSuffix(strings.Replace(p.url, "ws:", "http:", 1), "/link")
	req, err := http.NewRequestWithContext(p.t.Context(), method, address+path, strings.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	if method == http.MethodPost {
		req.Header.Set("Origin", page)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Real-IP", "192.0.2.7")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	if change != nil {
		change(req)
	}
	resp, err := client.Do(req)
	if err != nil {
		p.t.Error(err) // not Fatal: some callers are other goroutines
		return reply{}
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(resp.Body)
	r := reply{status: resp.StatusCode, text: string(text), header: resp.Header}
	_ = json.Unmarshal(text, &r.body)
	return r
}

func (p *panel) post(path, cookie string, fields ...string) reply {
	p.t.Helper()
	body := map[string]string{}
	for i := 0; i < len(fields); i += 2 {
		body[fields[i]] = fields[i+1]
	}
	text, _ := json.Marshal(body)
	return p.ask(http.MethodPost, path, cookie, string(text), nil)
}

func (p *panel) tryLogin(name, password, code string) reply {
	p.t.Helper()
	return p.post("/api/login", "", "name", name, "password", password, "code", code)
}

func cookieOf(r reply) *http.Cookie {
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	return nil
}

// logIn logs jeff in with a code that is new, and returns the cookie.
func (p *panel) logIn() string {
	p.t.Helper()
	p.later(codeSeconds * time.Second)
	r := p.tryLogin("jeff", p.login.Password, p.code(p.login, 0))
	if c := cookieOf(r); r.status == http.StatusOK && c != nil {
		return c.Value
	}
	p.t.Fatalf("the login failed: %d %s", r.status, r.text)
	return ""
}

func (p *panel) loggedIn(cookie string) bool {
	p.t.Helper()
	r := p.ask(http.MethodGet, "/api/overview", cookie, "", nil)
	if r.status != http.StatusOK && !r.is(http.StatusUnauthorized, "session") {
		p.t.Errorf("the overview: %d %s", r.status, r.text)
	}
	return r.status == http.StatusOK
}

// doneBy counts the entries of the history.
func (p *panel) doneBy(who, action string) (n int) {
	p.t.Helper()
	if err := p.store.pool.QueryRow(p.t.Context(), `SELECT count(*) FROM history WHERE who = $1 AND action = $2`, who, action).Scan(&n); err != nil {
		p.t.Fatal(err)
	}
	return n
}

func TestTheCodesOfTheStandard(t *testing.T) {
	t.Parallel()
	// RFC 6238, appendix B, the last six of the eight digits.
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := codeAt([]byte("12345678901234567890"), at/codeSeconds); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
	}
}

func TestTheLogin(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	r := p.tryLogin("jeff", p.login.Password, p.code(p.login, 0))
	c := cookieOf(r)
	if r.status != http.StatusOK || c == nil || !p.loggedIn(c.Value) {
		t.Fatalf("the right login: %d %s", r.status, r.text)
	}
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 0 || !c.Expires.IsZero() || len(c.Value) != 64 {
		t.Errorf("the cookie: %+v", c)
	}
	if r.header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(r.header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("the headers: %v", r.header)
	}

	p.later(time.Hour) // all tries are back, and codes of before are old
	password, code := p.login.Password, p.code(p.login, 0)
	answers := map[string]bool{}
	for what, tc := range map[string][3]string{
		"an unknown name":              {"nobody", password, code},
		"another case":                 {"Jeff", password, code},
		"no name":                      {"", password, code},
		"a wrong password":             {"jeff", password[1:] + "A", code},
		"a part of the password":       {"jeff", password[:25], code},
		"no password":                  {"jeff", "", code},
		"a code of another secret":     {"jeff", password, p.wrongCode()},
		"a code with a letter":         {"jeff", password, code[:5] + "x"},
		"no code":                      {"jeff", password, ""},
		"a code that is too old":       {"jeff", password, p.code(p.login, -2)},
		"a code that is far too early": {"jeff", password, p.code(p.login, 2)},
	} {
		r := p.tryLogin(tc[0], tc[1], tc[2])
		if !r.is(http.StatusUnauthorized, "login") || cookieOf(r) != nil {
			t.Errorf("%s: %d %s", what, r.status, r.text)
		}
		answers[r.text] = true
	}
	if len(answers) != 1 {
		t.Errorf("the answers say what was wrong: %v", answers)
	}
	if n := p.doneBy("jeff", "log in with a wrong or used code"); n != 5 {
		t.Errorf("%d wrong codes in the history, want 5", n)
	}

	for what, body := range map[string]string{
		"nothing":          "",
		"no JSON":          "name=jeff",
		"a list":           "[]",
		"a field too many": `{"name":"jeff","admin":true}`,
		"two values":       `{"name":"jeff"}{}`,
		"another type":     `{"name":1}`,
		"too long":         `{"name":"` + strings.Repeat("x", maxBody) + `"}`,
	} {
		if r := p.ask(http.MethodPost, "/api/login", "", body, nil); !r.is(http.StatusBadRequest, "bad_request") {
			t.Errorf("%s: %d %s", what, r.status, r.text)
		}
	}
	// The clock of the phone may be a little wrong.
	for _, steps := range []int64{-1, 1} {
		p.later(time.Hour)
		if r := p.tryLogin("jeff", password, p.code(p.login, steps)); r.status != http.StatusOK {
			t.Errorf("a clock that is wrong by %d: %d %s", steps, r.status, r.text)
		}
	}
}

func TestACodeIsGoodOnce(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	code := p.code(p.login, 0)
	var good atomic.Int32
	var wg sync.WaitGroup
	p.atOnce(2, func() {
		for range 2 {
			wg.Go(func() {
				if r := p.tryLogin("jeff", p.login.Password, code); r.status == http.StatusOK {
					good.Add(1)
				} else if !r.is(http.StatusUnauthorized, "login") {
					t.Errorf("%d %s", r.status, r.text)
				}
			})
		}
	})
	wg.Wait()
	if good.Load() != 1 {
		t.Errorf("%d logins with one code", good.Load())
	}
	p.stop()
	p.start()
	if r := p.tryLogin("jeff", p.login.Password, code); !r.is(http.StatusUnauthorized, "login") {
		t.Errorf("after a restart: %d %s", r.status, r.text)
	}
	if r := p.tryLogin("jeff", p.login.Password, p.code(p.login, -1)); !r.is(http.StatusUnauthorized, "login") {
		t.Errorf("the code before the used one: %d %s", r.status, r.text)
	}
	p.logIn()
}

func TestTooManyLogins(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	other, _, err := p.store.AddAccount(t.Context(), "wendy")
	if err != nil {
		t.Fatal(err)
	}
	p.eventually("the service knows her", func() bool {
		p.later(codeSeconds * time.Second)
		return p.tryLogin("wendy", other.Password, p.code(other, 0)).status == http.StatusOK
	})

	// A stranger knows the name only. He shuts nobody out.
	for range 30 {
		p.tryLogin("jeff", "guess", "123456")
	}
	p.logIn()

	// Somebody knows the password too. The owner is shut out then.
	wrong := func(n int) {
		for range n {
			p.tryLogin("jeff", p.login.Password, "wrong")
		}
	}
	right := func() bool {
		p.later(codeSeconds * time.Second)
		return p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)).status == http.StatusOK
	}
	wrong(codeTries - 1)
	if !right() {
		t.Error("shut out too early")
	}
	wrong(codeTries + 3) // the good login gave all tries back
	if right() {
		t.Error("no limit for wrong codes")
	}
	p.later(codeSeconds * time.Second)
	if r := p.tryLogin("wendy", other.Password, p.code(other, 0)); r.status != http.StatusOK {
		t.Errorf("another account is shut out too: %s", r.text)
	}
	if n := p.doneBy("jeff", "log in with a wrong or used code"); n != 2*codeTries-1 {
		t.Errorf("%d wrong codes in the history, want %d", n, 2*codeTries-1)
	}
	p.later(codeTryReturn)
	if !right() {
		t.Error("no try came back")
	}
	wrong(codeTries)
	p.reset()
	p.logIn()
}

// reset gives jeff a new login, as the command does.
func (p *panel) reset() {
	p.t.Helper()
	p.change(func() (stamp string, err error) {
		p.login, stamp, err = p.store.ResetAccount(p.t.Context(), "jeff")
		return stamp, err
	})
}

func TestTheEndOfASession(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	if p.loggedIn("") || p.loggedIn(wire.Random(32)) {
		t.Error("a session that nobody opened")
	}

	idle := p.logIn()
	p.later(sessionIdle - time.Second)
	if !p.loggedIn(idle) { // which also counts as a use
		t.Error("it ended too early")
	}
	p.later(sessionIdle)
	if p.loggedIn(idle) {
		t.Error("it did not end after an hour without a request")
	}

	old := p.logIn()
	for range int(sessionLife/sessionIdle)*2 - 1 {
		p.later(sessionIdle / 2)
		if !p.loggedIn(old) {
			t.Fatal("it ended while it was used")
		}
	}
	p.later(sessionIdle / 2)
	if p.loggedIn(old) {
		t.Error("it lasts for ever")
	}

	out, stays := p.logIn(), p.logIn()
	if r := p.post("/api/logout", out); r.status != http.StatusOK || cookieOf(r) == nil || cookieOf(r).MaxAge >= 0 {
		t.Errorf("the logout: %d %v", r.status, r.header)
	}
	if p.loggedIn(out) || !p.loggedIn(stays) {
		t.Error("the logout ended the wrong one")
	}
	unused := p.logIn()
	for range maxSessions - 2 {
		p.logIn()
	}
	if !p.loggedIn(stays) { // which also counts as a use
		t.Error("it ended before there were too many")
	}
	last := p.logIn()
	if p.loggedIn(unused) || !p.loggedIn(stays) || !p.loggedIn(last) {
		t.Error("the eleventh login does not end the session that was unused for longest")
	}

	// The change is confirmed when the service has ended the sessions, not later.
	oldLogin := p.login
	p.reset()
	if p.loggedIn(last) {
		t.Error("a session from before the new password")
	}
	p.later(codeSeconds * time.Second)
	for what, r := range map[string]reply{
		"the old password": p.tryLogin("jeff", oldLogin.Password, p.code(p.login, 0)),
		"the old secret":   p.tryLogin("jeff", p.login.Password, p.code(oldLogin, 0)),
	} {
		if !r.is(http.StatusUnauthorized, "login") {
			t.Errorf("%s: %d %s", what, r.status, r.text)
		}
	}

	restarted := p.logIn()
	p.stop()
	p.start()
	if p.loggedIn(restarted) {
		t.Error("a session from before a restart")
	}

	removed := p.logIn()
	p.change(func() (string, error) { return p.store.RemoveAccount(t.Context(), "jeff") })
	if p.loggedIn(removed) {
		t.Error("a session of an account that is gone")
	}
	p.later(codeSeconds * time.Second)
	if r := p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)); !r.is(http.StatusUnauthorized, "login") {
		t.Errorf("a login of an account that is gone: %d %s", r.status, r.text)
	}
}

// The new password is stored after the code was found good, and before there is a session.
func TestAResetDuringALogin(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	a, _, _ := p.dashboard.checkPassword(body{Name: "jeff", Password: p.login.Password})
	if a == nil {
		t.Fatal("the password is not right")
	}
	p.reset()
	token := wire.Random(32)
	if p.dashboard.open(token, a) || p.loggedIn(token) {
		t.Error("a session for the old password")
	}
	// Or a moment earlier, while the code is looked at.
	by := Actor{Name: a.Name, account: a.Row, passwordHash: a.PasswordHash}
	if err := p.store.As(by).useCode(t.Context(), p.clock.Load()/codeSeconds+10); err != errCodeUsed {
		t.Errorf("a code for the old password: %v", err)
	}
}

func TestAnAccountFromAnOldBackup(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	old := p.login
	p.stop()
	restoreFromBefore(t, p.store, p.resetStored)
	p.start()
	for what, login := range map[string]Login{"of the backup": old, "from after it": p.login} {
		if r := p.tryLogin("jeff", login.Password, p.code(login, 0)); !r.is(http.StatusUnauthorized, "login") {
			t.Errorf("the login %s: %d %s", what, r.status, r.text)
		}
	}
	p.reset()
	p.logIn()

	// Now without stopping the service, against the rules. A session from before may still
	// look, but it cannot act, and a password from before is not good.
	session, old := p.logIn(), p.login
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `UPDATE state SET stamp = 'of a backup'`)
	if r := p.post("/api/villages/revoke", session, "name", "Salem"); !r.is(http.StatusUnauthorized, "session") {
		t.Errorf("an action: %d %s", r.status, r.text)
	}
	p.later(codeSeconds * time.Second)
	if r := p.tryLogin("jeff", old.Password, p.code(old, 0)); !r.is(http.StatusUnauthorized, "login") {
		t.Errorf("a login: %d %s", r.status, r.text)
	}
	p.eventually("the session ends", func() bool { return !p.loggedIn(session) })
}

// resetStored is reset while no service runs.
func (p *panel) resetStored() {
	var err error
	if p.login, _, err = p.store.ResetAccount(p.t.Context(), "jeff"); err != nil {
		p.t.Fatal(err)
	}
}

// actions has each route that changes something, with a request that is right.
var actions = []struct {
	path         string
	asksPassword bool
	fields       []string
	action       string // in the history
	about        string
}{
	{"/api/villages/invite", true, []string{"name", "Rowley", "address", "https://rowley.example.com"}, "invite", "Rowley, https://rowley.example.com"},
	{"/api/villages/rekey", true, []string{"name", "beverly"}, "rekey", "Beverly"},
	{"/api/villages/address", true, []string{"name", "Beverly", "address", "https://new.example.com"}, "address", "Beverly, https://new.example.com"},
	{"/api/roads/join", true, []string{"a", "Beverly", "b", "Lynn"}, "join a road", "Beverly - Lynn"},
	{"/api/roads/part", false, []string{"a", "Beverly", "b", "Salem"}, "part a road", "Beverly - Salem"},
	{"/api/villages/revoke", false, []string{"name", "Lynn"}, "revoke", "Lynn"},
}

func TestWhoMayNotAct(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	ended := p.logIn()
	p.post("/api/logout", ended)
	session := p.logIn()
	before := load(t, p.store).Stamp
	for _, a := range actions {
		right := append([]string{"password", p.login.Password}, a.fields...)
		body := map[string]string{}
		for i := 0; i < len(right); i += 2 {
			body[right[i]] = right[i+1]
		}
		text, _ := json.Marshal(body)
		from := func(header, value string) reply {
			return p.ask(http.MethodPost, a.path, session, string(text), func(r *http.Request) {
				r.Header.Del(header)
				if value != "" {
					r.Header.Set(header, value)
				}
			})
		}
		type want struct {
			got    reply
			status int
			word   string
		}
		tries := map[string]want{
			"no session":             {p.post(a.path, "", right...), 401, "session"},
			"an ended session":       {p.post(a.path, ended, right...), 401, "session"},
			"no origin":              {from("Origin", ""), 403, "origin"},
			"the game's page":        {from("Origin", "https://village.example.com"), 403, "origin"},
			"http":                   {from("Origin", "http://world.example.com"), 403, "origin"},
			"a page without a name":  {from("Origin", "null"), 403, "origin"},
			"a longer name":          {from("Origin", page+".evil.example"), 403, "origin"},
			"another host's browser": {from("Sec-Fetch-Site", "same-site"), 403, "origin"},
			"no JSON":                {p.ask(http.MethodPost, a.path, session, "name=Salem", nil), 400, "bad_request"},
		}
		if a.asksPassword {
			tries["no password"] = want{p.post(a.path, session, a.fields...), 403, "password"}
			tries["a wrong password"] = want{p.post(a.path, session, append([]string{"password", "guess"}, a.fields...)...), 403, "password"}
		}
		for what, w := range tries {
			if !w.got.is(w.status, w.word) {
				t.Errorf("%s, %s: %d %s", a.path, what, w.got.status, w.got.text)
			}
		}
		if r := p.ask(http.MethodGet, a.path, session, "", nil); r.status != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: %d", a.path, r.status)
		}
	}
	// Another page can neither log in nor log out.
	p.later(codeSeconds * time.Second)
	right := fmt.Sprintf(`{"name":"jeff","password":%q,"code":%q}`, p.login.Password, p.code(p.login, 0))
	for _, path := range []string{"/api/login", "/api/logout"} {
		for _, origin := range []string{"", "https://village.example.com"} {
			r := p.ask(http.MethodPost, path, session, right, func(r *http.Request) { r.Header.Set("Origin", origin) })
			if !r.is(403, "origin") || cookieOf(r) != nil {
				t.Errorf("%s from %q: %d %s", path, origin, r.status, r.text)
			}
		}
	}
	if !p.loggedIn(session) {
		t.Error("another page ended the session")
	}

	// What only reads needs a session too, and does not answer another page.
	for _, path := range []string{"/api/overview", "/api/history"} {
		if r := p.ask(http.MethodGet, path, "", "", nil); !r.is(401, "session") {
			t.Errorf("%s without a session: %d %s", path, r.status, r.text)
		}
		if r := p.ask(http.MethodGet, path, session, "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); !r.is(403, "origin") {
			t.Errorf("%s for another page: %d %s", path, r.status, r.text)
		}
	}

	// The account has a new password, and the service has not heard of it yet.
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `UPDATE admin_account SET password_hash = sha256('new')`)
	for _, a := range actions {
		if r := p.post(a.path, session, append([]string{"password", p.login.Password}, a.fields...)...); !r.is(401, "session") {
			t.Errorf("%s with the old password: %d %s", a.path, r.status, r.text)
		}
	}
	if after := load(t, p.store); after.Stamp != before || len(after.Villages) != 3 || len(after.Roads) != 2 {
		t.Errorf("something was changed: %+v", after)
	}
}

func TestTheActions(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	for _, a := range actions {
		fields := a.fields
		if a.asksPassword {
			fields = append([]string{"password", p.login.Password}, fields...)
		}
		r := p.post(a.path, session, fields...)
		if r.status != http.StatusOK || r.body["live"] != true || r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", a.path, r.status, r.text)
		}
		key, _ := r.body["coordinator_key"].(string)
		switch a.action {
		case "invite":
			p.keys["Rowley"] = key
		case "rekey":
			old := p.header("Beverly", beverlyID)
			p.keys["Beverly"] = key
			if _, refused := p.dial(old); refused != wire.WrongKey {
				t.Errorf("the old key: %q", refused)
			}
		case "revoke":
			if _, refused := p.dial(p.header("Lynn", lynnID)); refused != wire.WrongKey {
				t.Errorf("Lynn after the revocation: %q", refused)
			}
			fallthrough
		default:
			if key != "" || strings.Contains(r.text, "key") {
				t.Errorf("%s answers a key", a.path)
			}
			continue
		}
		if r.body["coordinator_url"] != "wss://world.example.com/link" {
			t.Errorf("%s: %s", a.path, r.text)
		}
		// The key is good at once, before another change has the tables read again.
		name := map[string]string{"invite": "Rowley", "rekey": "Beverly"}[a.action]
		if _, refused := p.dial(p.header(name, map[string]string{"Rowley": salemID, "Beverly": beverlyID}[name])); refused != "" {
			t.Errorf("%s with its new key: %s", name, refused)
		}
	}

	r := p.ask(http.MethodGet, "/api/overview", session, "", nil)
	var seen struct {
		Account  string
		Ready    bool
		Villages []villageView
		Roads    []roadView
	}
	if err := json.Unmarshal([]byte(r.text), &seen); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, v := range seen.Villages {
		lines = append(lines, fmt.Sprint(v.Name, " ", v.Address, " ", v.ID, " ", v.HasKey, " ", v.Connected, " ", v.Since.IsZero(), " ", v.Reason != nil))
	}
	for _, road := range seen.Roads {
		lines = append(lines, fmt.Sprint(road.A, "-", road.B, " ", road.Open))
	}
	if got, want := strings.Join(lines, "\n"), strings.Join([]string{
		"Beverly https://new.example.com " + beverlyID + " true true false false",
		"Lynn https://lynn.example.com  false false true false",
		"Rowley https://rowley.example.com " + salemID + " true true false false",
		"Salem https://salem.example.com  true false true false",
		"Beverly-Lynn false",
		"Salem-Lynn false",
	}, "\n"); got != want || seen.Account != "jeff" || !seen.Ready {
		t.Errorf("the overview is\n%s\nand not\n%s\nin %s", got, want, r.text)
	}

	// The history has each one, the newest first, and the commands too.
	r = p.ask(http.MethodGet, "/api/history", session, "", nil)
	var done struct{ History []HistoryRow }
	if err := json.Unmarshal([]byte(r.text), &done); err != nil || len(done.History) < len(actions)+2 {
		t.Fatalf("the history: %v, %s", err, r.text)
	}
	for i, a := range actions {
		h := done.History[len(actions)-1-i]
		if h.Who != "jeff" || h.Address != "192.0.2.7" || h.Action != a.action || h.About != a.about || time.Since(h.At).Abs() > time.Hour {
			t.Errorf("the history of %s: %+v", a.path, h)
		}
	}
	if h := done.History[len(actions)]; h.Action != "log in" || h.Who != "jeff" {
		t.Errorf("the login: %+v", h)
	}
	if h := done.History[len(actions)+1]; h.Action != "add an account" || h.Who != "the server" || h.About != "jeff" || h.Address != "" {
		t.Errorf("the command: %+v", h)
	}
	r = p.ask(http.MethodGet, fmt.Sprintf("/api/history?before=%d", done.History[2].ID), session, "", nil)
	var older struct{ History []HistoryRow }
	if err := json.Unmarshal([]byte(r.text), &older); err != nil || len(older.History) == 0 || older.History[0] != done.History[3] {
		t.Errorf("the page before: %v, %s", err, r.text)
	}
	if r := p.ask(http.MethodGet, "/api/history?before=x", session, "", nil); !r.is(400, "bad_request") {
		t.Errorf("before=x: %d %s", r.status, r.text)
	}

	// The rules are those of the commands, and their words are the answer.
	for _, tc := range [][]string{
		{"/api/villages/invite", "Rowley has this name", "name", "ROWley", "address", "https://a.b"},
		{"/api/villages/invite", "address", "name", "Ipswich", "address", "http://a.b"},
		{"/api/villages/invite", "Latin letters", "name", "<b>", "address", "https://a.b"},
		{"/api/villages/address", "address", "name", "Salem", "address", "javascript:alert(1)"},
		{"/api/villages/rekey", "no village", "name", "Ipswich"},
		{"/api/villages/revoke", "no village"},
		{"/api/roads/join", "a road already", "a", "Lynn", "b", "Beverly"},
		{"/api/roads/part", "no road", "a", "Lynn", "b", "Rowley"},
	} {
		r := p.post(tc[0], session, append([]string{"password", p.login.Password}, tc[2:]...)...)
		if message, _ := r.body["message"].(string); !r.is(http.StatusConflict, "refused") || !strings.Contains(message, tc[1]) {
			t.Errorf("%v: %d %s", tc, r.status, r.text)
		}
	}
}

func TestAnActionAndACommandAtOnce(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	for i := range 5 {
		name := "Rowley " + strings.Repeat("x", i+1)
		var command error
		var wg sync.WaitGroup
		var r reply
		p.atOnce(2, func() {
			wg.Go(func() { _, _, command = p.store.Invite(t.Context(), name, "https://a.b") })
			wg.Go(func() {
				r = p.post("/api/villages/invite", session, "password", p.login.Password, "name", name, "address", "https://a.b")
			})
		})
		wg.Wait()
		if ok := r.status == http.StatusOK; ok == (command == nil) || !ok && !r.is(http.StatusConflict, "refused") {
			t.Errorf("the page: %d %s, the command: %v", r.status, r.text, command)
		}
	}
	if got := load(t, p.store); len(got.Villages) != 8 || got.Villages[0].KeyHash == nil {
		t.Errorf("the villages: %+v", got.Villages)
	}
	if n := p.doneBy("jeff", "invite") + p.doneBy("the server", "invite"); n != 8 {
		t.Errorf("%d invitations in the history", n)
	}
}

// While the database is away one can look, and messages go through. Nothing can be changed.
func TestTheDashboardWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	name := p.store.pool.Config().ConnConfig.Database
	allow := func(yes bool) {
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`ALTER DATABASE %s ALLOW_CONNECTIONS %v`, name, yes))
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '%s'`, name))
	}
	allow(false)
	if !p.loggedIn(session) {
		t.Error("the overview needs the database")
	}
	if r := p.post("/api/villages/revoke", session, "name", "Lynn"); !r.is(503, "unavailable") {
		t.Errorf("an action: %d %s", r.status, r.text)
	}
	if r := p.ask(http.MethodGet, "/api/history", session, "", nil); !r.is(503, "unavailable") {
		t.Errorf("the history: %d %s", r.status, r.text)
	}
	p.later(codeSeconds * time.Second)
	if r := p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)); !r.is(503, "unavailable") {
		t.Errorf("a login: %d %s", r.status, r.text)
	}
	if r := p.tryLogin("jeff", "guess", p.code(p.login, 0)); !r.is(401, "login") { // needs no database
		t.Errorf("a stranger: %d %s", r.status, r.text)
	}
	salem.send(salem.roads["Lynn"], `"still"`)
	if got := lynn.getsMessage(); string(got.Body) != `"still"` {
		t.Errorf("Lynn got %s", got.Body)
	}
	allow(true)
	p.store.pool.Reset()
	p.logIn()
	if got := validKeys(t, p.store); got != "Beverly Lynn Salem" {
		t.Errorf("the valid keys: %s", got)
	}
}

// atOnce holds the lock on the stamp until n of what start starts wait for it, so that they
// really meet.
func (p *panel) atOnce(n int, start func()) {
	p.t.Helper()
	if err := p.store.locked(p.t.Context(), func(pgx.Tx, string) error {
		start()
		p.waitingForTheStamp(n)
		return nil
	}); err != nil {
		p.t.Error(err)
	}
}

// waitingForTheStamp waits until so many connections want the lock on the stamp. It has a
// connection of its own, because the others may have all of the pool.
func (p *panel) waitingForTheStamp(n int) {
	p.t.Helper()
	conn, err := pgx.ConnectConfig(p.t.Context(), p.store.pool.Config().ConnConfig)
	if err != nil {
		p.t.Fatal(err)
	}
	defer conn.Close(p.t.Context())
	p.eventually("somebody waits for the stamp", func() bool {
		var waiting int
		err := conn.QueryRow(p.t.Context(), `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		return err == nil && waiting >= n
	})
}

// A login or an action that waits for the database holds nothing up, and a service that
// stops meanwhile leaves nothing half done.
func TestWhatWaitsForTheDatabase(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	p.later(codeSeconds * time.Second)
	login, action := make(chan reply, 1), make(chan bool, 1)
	var before Tables
	err := p.store.locked(t.Context(), func(tx pgx.Tx, stamp string) error {
		before.Stamp = stamp
		go func() { login <- p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)) }()
		p.waitingForTheStamp(1)
		if !p.loggedIn(session) {
			t.Error("the overview waits for a login")
		}
		salem.send(salem.roads["Lynn"], `"meanwhile"`)
		if got := lynn.getsMessage(); string(got.Body) != `"meanwhile"` {
			t.Errorf("Lynn got %s", got.Body)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := <-login; r.status != http.StatusOK {
		t.Errorf("the login after the wait: %d %s", r.status, r.text)
	}
	err = p.store.locked(t.Context(), func(pgx.Tx, string) error {
		go func() {
			req, _ := http.NewRequest(http.MethodPost, strings.Replace(strings.TrimSuffix(p.url, "/link"), "ws:", "http:", 1)+"/api/villages/revoke", strings.NewReader(`{"name":"Salem"}`))
			req.Header.Set("Origin", page)
			req.AddCookie(&http.Cookie{Name: cookieName, Value: session})
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
			}
			action <- err == nil && resp.StatusCode == http.StatusOK
		}()
		p.waitingForTheStamp(1)
		p.stop()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if <-action {
		t.Error("the action says that it is done")
	}
	if after := load(t, p.store); after.Stamp != before.Stamp || validKeys(t, p.store) != "Beverly Lynn Salem" {
		t.Errorf("the service stopped in the middle, and left %+v", after)
	}
}

// The change is stored, but the service cannot read it. The answer says so, and has the key.
func TestAnActionThatIsNotConfirmed(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	rename := func(from, to string) {
		pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE `+from+` RENAME TO `+to)
	}
	rename("road", "road_away")
	r := p.post("/api/villages/rekey", session, "password", p.login.Password, "name", "Lynn")
	if key, _ := r.body["coordinator_key"].(string); r.status != http.StatusOK || r.body["live"] != false || len(key) != 64 {
		t.Errorf("%d %s", r.status, r.text)
	} else {
		p.keys["Lynn"] = key
	}
	rename("road_away", "road")
	p.eventually("the service has the new key", func() bool {
		_, refused := p.dial(p.header("Lynn", lynnID))
		return refused == ""
	})
}

// Without the stamp file it is not known which passwords are good.
func TestTheDashboardWithoutTheStampFile(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	session := p.logIn()
	file := filepath.Join(p.store.stateDir, stampFileName)
	if err := p.store.locked(t.Context(), func(pgx.Tx, string) error { return os.Rename(file, file+"-away") }); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil { // a directory cannot be read as a file
		t.Fatal(err)
	}
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `SELECT pg_notify('`+changedChannel+`', '')`)
	p.eventually("the session ends", func() bool { return !p.loggedIn(session) })
	p.later(codeSeconds * time.Second)
	if r := p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)); !r.is(503, "unavailable") {
		t.Errorf("a login meanwhile: %d %s", r.status, r.text)
	}
	p.eventually("the file is back", func() bool {
		_ = os.Remove(file)
		return os.Rename(file+"-away", file) == nil
	})
	p.eventually("one can log in again", func() bool {
		p.later(codeSeconds * time.Second)
		return p.tryLogin("jeff", p.login.Password, p.code(p.login, 0)).status == http.StatusOK
	})
	if p.loggedIn(session) {
		t.Error("the old session is back")
	}
}

func TestTheDashboardIsOff(t *testing.T) {
	t.Parallel()
	p := &panel{service: startService(t, nil)}
	paths := []string{"/api/login", "/api/logout"}
	for _, a := range actions {
		paths = append(paths, a.path)
	}
	for _, path := range paths {
		if r := p.post(path, ""); r.status != http.StatusNotFound {
			t.Errorf("%s: %d", path, r.status)
		}
	}
	for _, path := range []string{"/api/overview", "/api/history"} {
		if r := p.ask(http.MethodGet, path, "", "", nil); r.status != http.StatusNotFound {
			t.Errorf("%s: %d", path, r.status)
		}
	}
	if err := p.EnableDashboard(page, ""); err != nil {
		t.Error(err)
	}
	for _, origin := range []string{"", "world.example.com", "http://world.example.com", page + "/", "https://World.example.com"} {
		if p.EnableDashboard(origin, "") == nil {
			t.Errorf("it is on with the address %q", origin)
		}
	}
}

func TestTheHistoryDoesNotGrowForEver(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	pgtest.Exec(t, s.pool.Config().ConnString(), `INSERT INTO history (at, who, address, action, about)
		VALUES (now() - interval '13 months', 'a', '', '', ''), (now() - interval '11 months', 'b', '', '', '')`)
	invite(t, s, "Beverly")
	rows, err := s.History(t.Context(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	var who []string
	for _, r := range rows {
		who = append(who, r.Who)
	}
	if got := strings.Join(who, ", "); got != "the server, b, the server" {
		t.Errorf("the history is by %s", got)
	}
}

// A password, a secret, a code, a session or a key is in no log, no list and no table, and
// a key is in no answer but the one that makes it. Not parallel, because of the log.
func TestNothingSecretIsWrittenDown(t *testing.T) {
	var out syncBuffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	p := startPanel(t)
	p.later(time.Hour)
	secrets := map[string]string{"password": p.login.Password, "secret": p.login.CodeSecret, "code": p.code(p.login, 0)}
	p.tryLogin(p.login.Password, "a-typed-password", secrets["code"]) // the password in the wrong field
	p.tryLogin("jeff", p.login.Password, "a-wrong-code")
	r := p.tryLogin("jeff", p.login.Password, secrets["code"])
	if r.status != http.StatusOK {
		t.Fatalf("%d %s", r.status, r.text)
	}
	session := cookieOf(r).Value
	secrets["session"] = session
	r = p.post("/api/villages/invite", session, "password", p.login.Password, "name", "Rowley", "address", "https://a.b")
	secrets["key"], _ = r.body["coordinator_key"].(string)
	p.post("/api/villages/invite", session, "password", p.login.Password, "name", "Rowley", "address", "https://a.b") // refused
	seen := p.ask(http.MethodGet, "/api/overview", session, "", nil).text + p.ask(http.MethodGet, "/api/history", session, "", nil).text
	var tables string
	if err := p.store.pool.QueryRow(t.Context(), `SELECT concat((SELECT string_agg(a::text, ' ') FROM admin_account a),
		(SELECT string_agg(h::text, ' ') FROM history h), (SELECT string_agg(v::text, ' ') FROM village v))`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	p.stop()
	secrets["typed password"], secrets["wrong code"] = "a-typed-password", "a-wrong-code"
	for what, secret := range secrets {
		for where, text := range map[string]string{"the log": out.String(), "an answer": seen, "the database": tables} {
			if secret == "" || strings.Contains(text, secret) {
				t.Errorf("the %s is in %s:\n%s", what, where, text)
			}
		}
	}
	for _, line := range []string{"jeff logged in from 192.0.2.7", "with the right password and a wrong or used code, 4 tries left", "refused 1 logins to the dashboard"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("no line %q in the log:\n%s", line, out.String())
		}
	}
}
