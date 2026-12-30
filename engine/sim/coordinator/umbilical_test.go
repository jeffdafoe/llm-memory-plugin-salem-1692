package coordinator

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// umbilical_test.go — the rows of the walk tables of LLM-1609: who gets in, and each action.
// The service and PostgreSQL are real, and llm-memory-api is a stand-in.

const page = "https://world.example.com"

// The tokens that the stand-in knows.
const (
	keeper = "token-of-the-keeper" // an operator
	player = "token-of-a-player"
)

const keepersAnswer = `{"valid":true,"agent":"keeper","realms":["salem"],"permissions":{"plugins":["administer"]}}`

type panel struct {
	*service
	memory *httptest.Server
	mu     sync.Mutex
	knows  map[string]string // token → what llm-memory-api answers
	asked  []string          // the tokens it was asked about
}

func startPanel(t *testing.T) *panel {
	t.Helper()
	p := newPanel(t)
	p.serve("127.0.0.1:0")
	return p
}

// newPanel is startPanel before the start.
func newPanel(t *testing.T) *panel {
	t.Helper()
	p := &panel{service: newService(t), knows: map[string]string{
		keeper: keepersAnswer,
		player: `{"valid":true,"agent":"goody","realms":["salem"],"permissions":{}}`,
	}}
	p.memory = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var question struct{ Token string }
		_ = json.NewDecoder(r.Body).Decode(&question)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.asked = append(p.asked, question.Token)
		reply, known := p.knows[question.Token]
		switch {
		case r.URL.Path != "/v1/auth/verify" || r.Method != http.MethodPost:
			w.WriteHeader(http.StatusNotFound)
		case !known:
			_, _ = io.WriteString(w, `{"valid":false}`)
		default:
			_, _ = io.WriteString(w, reply)
		}
	}))
	t.Cleanup(p.memory.Close)
	if err := p.EnableUmbilical(p.settings()); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *panel) settings() UmbilicalSettings {
	return UmbilicalSettings{Origin: page, PublicURL: "wss://world.example.com/link", MemoryURL: p.memory.URL}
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

// A request that hangs fails its test, and does not hold up the others.
var client = &http.Client{Timeout: patience}

// ask sends a request with these headers, given as pairs. "" sends none.
func (p *panel) ask(method, path, body string, headers ...string) reply {
	p.t.Helper()
	address := strings.TrimSuffix(strings.Replace(p.url, "ws:", "http:", 1), "/link")
	req, err := http.NewRequestWithContext(p.t.Context(), method, address+path, strings.NewReader(body))
	if err != nil {
		p.t.Error(err) // not Fatal: some callers are other goroutines
		return reply{}
	}
	req.Header.Set("X-Real-IP", "192.0.2.7")
	for i := 0; i < len(headers); i += 2 {
		if headers[i+1] != "" {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		p.t.Error(err)
		return reply{}
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(resp.Body)
	r := reply{status: resp.StatusCode, text: string(text), header: resp.Header}
	_ = json.Unmarshal(text, &r.body)
	return r
}

func (p *panel) get(path, token string) reply {
	p.t.Helper()
	return p.ask(http.MethodGet, path, "", "Authorization", "Bearer "+token)
}

func (p *panel) post(path, token string, fields ...string) reply {
	p.t.Helper()
	return p.ask(http.MethodPost, path, asJSON(fields), "Authorization", "Bearer "+token)
}

func asJSON(fields []string) string {
	body := map[string]string{}
	for i := 0; i < len(fields); i += 2 {
		body[fields[i]] = fields[i+1]
	}
	text, _ := json.Marshal(body)
	return string(text)
}

// answers changes what llm-memory-api says about a token.
func (p *panel) answers(token, reply string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.knows[token] = reply
}

func (p *panel) wasAsked(token string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, asked := range p.asked {
		if asked == token {
			return true
		}
	}
	return false
}

// actions has each route that changes something, with a request that is right.
var actions = []struct {
	path   string
	fields []string
	action string // in the history
	about  string
}{
	{"/api/villages/invite", []string{"name", "Rowley", "address", "https://rowley.example.com"}, "invite", "Rowley, https://rowley.example.com"},
	{"/api/villages/rekey", []string{"name", "beverly"}, "rekey", "Beverly"},
	{"/api/villages/address", []string{"name", "Beverly", "address", "https://new.example.com"}, "address", "Beverly, https://new.example.com"},
	{"/api/roads/join", []string{"a", "Beverly", "b", "Lynn"}, "join a road", "Beverly - Lynn"},
	{"/api/roads/part", []string{"a", "Beverly", "b", "Salem"}, "part a road", "Beverly - Salem"},
	{"/api/villages/revoke", []string{"name", "Lynn"}, "revoke", "Lynn"},
}

// Each row is tried on each route.
func TestWhoGetsIn(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	before := load(t, p.store).Stamp
	villageKey := p.keys["Salem"]
	long := strings.Repeat("x", maxToken+1)
	cookie := sessionCookie + "=" + keeper
	bearer := "Bearer " + keeper
	for what, tc := range map[string]struct {
		headers []string
		status  int
		word    string
	}{
		"nothing":                    {nil, 401, "login"},
		"no token":                   {[]string{"Authorization", "Bearer "}, 401, "login"},
		"another kind of login":      {[]string{"Authorization", "Basic " + keeper}, 401, "login"},
		"an unknown token":           {[]string{"Authorization", "Bearer nobody"}, 401, "login"},
		"a token that is too long":   {[]string{"Authorization", "Bearer " + long}, 401, "login"},
		"the key of a village":       {[]string{"Authorization", "Bearer " + villageKey}, 401, "login"},
		"the key as a cookie":        {[]string{"Cookie", sessionCookie + "=" + villageKey, "Origin", page, "Sec-Fetch-Site", "same-origin"}, 401, "login"},
		"a player":                   {[]string{"Authorization", "Bearer " + player}, 403, "right"},
		"a player's cookie":          {[]string{"Cookie", sessionCookie + "=" + player, "Origin", page}, 403, "right"},
		"another cookie":             {[]string{"Cookie", "session=" + keeper, "Origin", page}, 401, "login"},
		"the cookie without a page":  {[]string{"Cookie", cookie}, 403, "origin"},
		"the game's page":            {[]string{"Cookie", cookie, "Origin", "https://village.example.com", "Sec-Fetch-Site", "same-site"}, 403, "origin"},
		"a page without a name":      {[]string{"Cookie", cookie, "Origin", "null"}, 403, "origin"},
		"http":                       {[]string{"Cookie", cookie, "Origin", "http://world.example.com"}, 403, "origin"},
		"a longer name":              {[]string{"Cookie", cookie, "Origin", page + ".evil.example"}, 403, "origin"},
		"another page with a header": {[]string{"Cookie", cookie, "Origin", "https://village.example.com", "Authorization", bearer}, 403, "origin"},
		"no page, but a header":      {[]string{"Cookie", cookie, "Authorization", bearer}, 403, "origin"},
	} {
		for _, r := range p.umbilical.routes() {
			if got := p.ask(r.Method, r.Path, `{"name":"Salem","a":"Salem","b":"Lynn"}`, tc.headers...); !got.is(tc.status, tc.word) {
				t.Errorf("%s, %s: %d %s", what, r.Path, got.status, got.text)
			}
		}
	}
	// A GET of another page has no Origin.
	if r := p.ask(http.MethodGet, "/api/overview", "", "Cookie", cookie, "Sec-Fetch-Site", "same-site"); !r.is(403, "origin") {
		t.Errorf("a GET of another page: %d %s", r.status, r.text)
	}
	if r := p.ask(http.MethodPost, "/api/villages/revoke", `{"name":"Salem"}`, "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); !r.is(403, "origin") {
		t.Errorf("a POST without an Origin: %d %s", r.status, r.text)
	}
	if after := load(t, p.store); after.Stamp != before {
		t.Errorf("something was changed: %+v", after)
	}
	if p.wasAsked(villageKey) || p.wasAsked(long) {
		t.Error("llm-memory-api was shown a village's key, or a token without an end")
	}

	// The two right ways.
	for what, headers := range map[string][]string{
		"an agent":              {"Authorization", bearer},
		"an agent, small":       {"Authorization", "bearer  " + keeper},
		"the page":              {"Cookie", cookie, "Sec-Fetch-Site", "same-origin"},
		"the page, with Origin": {"Cookie", cookie, "Origin", page},
	} {
		if r := p.ask(http.MethodGet, "/api/overview", "", headers...); r.status != http.StatusOK || r.body["who"] != "keeper" || r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", what, r.status, r.text)
		}
	}
	if r := p.ask(http.MethodPost, "/api/roads/part", `{"a":"Salem","b":"Lynn"}`, "Cookie", cookie, "Origin", page); r.status != http.StatusOK {
		t.Errorf("an action of the page: %d %s", r.status, r.text)
	}

	// A session token opens no link.
	h := p.header("Salem", salemID)
	h.Set("Authorization", bearer)
	if _, refused := p.dial(h); refused != wire.WrongKey {
		t.Errorf("a session token at /link: %q", refused)
	}
}

func TestWhatLLMMemoryAnswers(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	with := func(realms, permissions string) string {
		return fmt.Sprintf(`{"valid":true,"agent":"keeper","realms":%s,"permissions":%s}`, realms, permissions)
	}
	for text, want := range map[string]string{ // "" is a yes
		with(`["salem"]`, `{"plugins":["administer"]}`):                                 "",
		with(`["other","salem"]`, `{"plugins":["read","*"]}`):                           "",
		with(`["salem"]`, `{"*":["*"]}`):                                                "",
		with(`["salem"]`, `{"plugins":["read","write","delete"]}`):                      "right",
		with(`["salem"]`, `{"agents":["administer","*"]}`):                              "right",
		with(`["salem"]`, `null`):                                                       "right",
		with(`["other"]`, `{"*":["*"]}`):                                                "right",
		with(`null`, `{"*":["*"]}`):                                                     "right",
		`{"valid":true,"realms":["salem"],"permissions":{"*":["*"]}}`:                   "unavailable", // nobody
		`{"valid":false,"agent":"keeper","realms":["salem"],"permissions":{"*":["*"]}}`: "login",
		`{}`:                 "unavailable",
		`null`:               "unavailable",
		keepersAnswer + `{}`: "unavailable",
		keepersAnswer + strings.Repeat(" ", maxAnswer): "unavailable",
		`yes`:                          "unavailable",
		``:                             "unavailable",
		`{"valid":`:                    "unavailable",
		with(`"salem"`, `{"*":["*"]}`): "unavailable",
	} {
		p.answers(keeper, text)
		if r := p.get("/api/overview", keeper); want == "" && r.status != http.StatusOK || want != "" && r.body["error"] != want {
			t.Errorf("%s: %d %s, want %q", text, r.status, r.text, want)
		}
	}

	// No answer is kept: a right that is taken away ends at once.
	p.answers(keeper, keepersAnswer)
	if r := p.get("/api/overview", keeper); r.status != http.StatusOK {
		t.Errorf("%d %s", r.status, r.text)
	}
	p.answers(keeper, `{"valid":false}`)
	if r := p.get("/api/overview", keeper); !r.is(401, "login") {
		t.Errorf("after the logout: %d %s", r.status, r.text)
	}
}

// Whatever llm-memory-api does, nobody gets in by it, and the villages and the commands do
// not notice.
func TestWithoutLLMMemory(t *testing.T) {
	t.Parallel()
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the token went somewhere else")
		_, _ = io.WriteString(w, keepersAnswer)
	}))
	defer elsewhere.Close()
	ended := make(chan struct{})
	for what, handler := range map[string]http.HandlerFunc{
		"it is down": nil,
		"an error that looks like a yes": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, keepersAnswer)
		},
		"another good status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, keepersAnswer)
		},
		"it stops in the middle of the answer": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = io.WriteString(w, keepersAnswer)
		},
		"it sends us somewhere else": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
		},
		"it does not answer": func(http.ResponseWriter, *http.Request) { <-ended },
	} {
		t.Run(what, func(t *testing.T) {
			p := startPanel(t)
			p.memory.Close()
			if handler != nil {
				other := httptest.NewServer(handler)
				defer other.Close()
				p.umbilical.MemoryURL = other.URL
			}
			if what == "it does not answer" {
				p.umbilical.asks.Timeout = 200 * time.Millisecond
				defer close(ended)
			}
			if r := p.get("/api/overview", keeper); !r.is(503, "unavailable") {
				t.Errorf("a look: %d %s", r.status, r.text)
			}
			if r := p.post("/api/villages/revoke", keeper, "name", "Salem"); !r.is(503, "unavailable") {
				t.Errorf("an action: %d %s", r.status, r.text)
			}
			salem, lynn := p.connect("Salem"), p.connect("Lynn")
			salem.untilOpen("Lynn")
			salem.send(salem.roads["Lynn"], `"still"`)
			if got := lynn.getsMessage(); string(got.Body) != `"still"` {
				t.Errorf("Lynn got %s", got.Body)
			}
			p.part("Salem", "Lynn")
			salem.untilShut("Lynn")
		})
	}
}

func TestTheActions(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	for _, a := range actions {
		r := p.post(a.path, keeper, a.fields...)
		if r.status != http.StatusOK || r.body["live"] != true || r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", a.path, r.status, r.text)
		}
		key, _ := r.body["coordinator_key"].(string)
		// The change works at once, before another one has the tables read again.
		name := map[string]string{"invite": "Rowley", "rekey": "Beverly"}[a.action]
		switch a.action {
		case "invite", "rekey":
			old := p.header(name, beverlyID)
			p.keys[name] = key
			if _, refused := p.dial(old); refused != wire.WrongKey {
				t.Errorf("the old key: %q", refused)
			}
			if _, refused := p.dial(p.header(name, map[string]string{"Rowley": salemID, "Beverly": beverlyID}[name])); refused != "" {
				t.Errorf("%s with its new key: %s", name, refused)
			}
			if r.body["coordinator_url"] != "wss://world.example.com/link" {
				t.Errorf("%s: %s", a.path, r.text)
			}
			continue
		case "revoke":
			if _, refused := p.dial(p.header("Lynn", lynnID)); refused != wire.WrongKey {
				t.Errorf("Lynn after the revocation: %q", refused)
			}
		}
		if strings.Contains(r.text, "key") {
			t.Errorf("%s answers a key", a.path)
		}
	}

	// The history has each one, the newest first, and the commands too.
	var done struct{ History []HistoryRow }
	r := p.get("/api/history", keeper)
	if err := json.Unmarshal([]byte(r.text), &done); err != nil || len(done.History) < len(actions)+2 {
		t.Fatalf("the history: %v, %s", err, r.text)
	}
	for i, a := range actions {
		h := done.History[len(actions)-1-i]
		if h.Who != "keeper" || h.Address != "192.0.2.7" || h.Action != a.action || h.About != a.about || time.Since(h.At).Abs() > time.Hour {
			t.Errorf("the history of %s: %+v", a.path, h)
		}
	}
	if h := done.History[len(actions)]; h.Action != "join a road" || h.Who != "the server" || h.About != "Salem - Lynn" || h.Address != "" {
		t.Errorf("the command: %+v", h)
	}
	r = p.get(fmt.Sprintf("/api/history?before=%d", done.History[2].ID), keeper)
	var older struct{ History []HistoryRow }
	if err := json.Unmarshal([]byte(r.text), &older); err != nil || len(older.History) == 0 || older.History[0] != done.History[3] {
		t.Errorf("the page before: %v, %s", err, r.text)
	}
	if r := p.get("/api/history?before=x", keeper); !r.is(400, "bad_request") {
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
		r := p.post(tc[0], keeper, tc[2:]...)
		if message, _ := r.body["message"].(string); !r.is(http.StatusConflict, "refused") || !strings.Contains(message, tc[1]) {
			t.Errorf("%v: %d %s", tc, r.status, r.text)
		}
	}
	for what, body := range map[string]string{
		"nothing":          "",
		"no JSON":          "name=Salem",
		"a list":           "[]",
		"a field too many": `{"name":"Salem","admin":true}`,
		"two values":       `{"name":"Salem"}{}`,
		"another type":     `{"name":1}`,
		"too long":         `{"name":"` + strings.Repeat("x", maxBody) + `"}`,
	} {
		if r := p.ask(http.MethodPost, "/api/villages/revoke", body, "Authorization", "Bearer "+keeper); !r.is(http.StatusBadRequest, "bad_request") {
			t.Errorf("%s: %d %s", what, r.status, r.text)
		}
	}
	for _, r := range p.umbilical.routes() {
		if r.Method == http.MethodPost && p.get(r.Path, keeper).status != http.StatusMethodNotAllowed {
			t.Errorf("GET %s has an answer", r.Path)
		}
	}
}

func TestTheOverview(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	p.change(func() (string, error) { return p.store.Revoke(t.Context(), "Lynn") })
	beverly := p.connect("Beverly")
	h := p.header("Salem", salemID)
	h.Set(wire.HeaderReport, `{"name":"Salem","saved":false}`)
	p.dial(h) // refused
	see := func() (service serviceView, villages map[string]villageView, roads map[string]roadView) {
		t.Helper()
		r := p.get("/api/overview", keeper)
		var seen struct {
			Service  serviceView
			Villages []villageView
			Roads    []roadView
		}
		if err := json.Unmarshal([]byte(r.text), &seen); err != nil {
			t.Fatal(err, r.text)
		}
		villages, roads = map[string]villageView{}, map[string]roadView{}
		for _, v := range seen.Villages {
			villages[v.Name] = v
		}
		for _, road := range seen.Roads {
			roads[road.A+"-"+road.B] = road
		}
		return seen.Service, villages, roads
	}
	service, villages, roads := see()
	if !service.Ready || !service.Database || time.Since(service.Since).Abs() > time.Hour || service.WaitingBytes != 0 {
		t.Errorf("the service: %+v", service)
	}
	if v := villages["Beverly"]; !v.Connected || !v.HasKey || v.ID != beverlyID || v.Since.IsZero() || v.Report == nil || v.Report.Name != "Beverly" || v.Reason != nil || v.Address != "https://beverly.example.com" {
		t.Errorf("a connected village: %+v", v)
	}
	if v := villages["Lynn"]; v.Connected || v.HasKey || v.ID != "" || !v.Since.IsZero() || v.Report != nil {
		t.Errorf("a revoked village: %+v", v)
	}
	if v := villages["Salem"]; v.Connected || v.Reason == nil || v.Reason.Refused != wire.CannotSave || v.Since.IsZero() {
		t.Errorf("a refused village: %+v", v)
	}
	if r := roads["Salem-Lynn"]; r.Open || strings.Join(r.Why, ", ") != "Salem is not connected, Lynn is not connected" {
		t.Errorf("a road between two that are away: %+v", r)
	}

	salem := p.connect("Salem")
	salem.untilOpen("Beverly")
	if _, _, roads := see(); !roads["Salem-Beverly"].Open || roads["Salem-Beverly"].Why != nil {
		t.Errorf("an open road: %+v", roads)
	}
	if err := beverly.write(`{"type":"report","report":{"name":"Beverly","failed_saves":3}}`); err != nil {
		t.Fatal(err)
	}
	salem.untilShut("Beverly")
	_, villages, roads = see()
	if v := villages["Beverly"]; !v.Connected || v.Reason == nil || v.Report == nil || v.Report.FailedSaves == nil || *v.Report.FailedSaves != 3 {
		t.Errorf("a village that is not sane: %+v", v)
	}
	if r := roads["Salem-Beverly"]; r.Open || strings.Join(r.Why, ", ") != "Beverly: the village cannot save: its last saves failed" {
		t.Errorf("its road: %+v", r)
	}
}

func TestTheListOfRoutes(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	r := p.get("/api", keeper)
	var list struct {
		Routes []struct{ Method, Path, Summary string }
	}
	if err := json.Unmarshal([]byte(r.text), &list); err != nil || len(list.Routes) != 3+3+len(actions)+1+6+3 {
		t.Fatalf("%v %s", err, r.text)
	}
	for _, route := range list.Routes {
		if route.Method == "" || route.Summary == "" || p.ask(route.Method, route.Path, "").status != http.StatusUnauthorized {
			t.Errorf("a route that is not there, or without words: %+v", route)
		}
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

func TestAnActionAndACommandAtOnce(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	for i := range 5 {
		name := "Rowley " + strings.Repeat("x", i+1)
		var command error
		var r reply
		var wg sync.WaitGroup
		// Both wait for the lock on the stamp before one of them gets it.
		if err := p.store.locked(t.Context(), func(pgx.Tx, string) error {
			wg.Go(func() { _, _, command = p.store.Invite(t.Context(), name, "https://a.b") })
			wg.Go(func() { r = p.post("/api/villages/invite", keeper, "name", name, "address", "https://a.b") })
			p.waitingForTheStamp(2)
			return nil
		}); err != nil {
			t.Error(err)
		}
		wg.Wait()
		if ok := r.status == http.StatusOK; ok == (command == nil) || !ok && !r.is(http.StatusConflict, "refused") {
			t.Errorf("the page: %d %s, the command: %v", r.status, r.text, command)
		}
	}
	if got := load(t, p.store); len(got.Villages) != 8 || got.Villages[0].KeyHash == nil {
		t.Errorf("the villages: %+v", got.Villages)
	}
	var n int
	if err := p.store.pool.QueryRow(t.Context(), `SELECT count(*) FROM history WHERE action = 'invite'`).Scan(&n); err != nil || n != 8 {
		t.Errorf("%d invitations in the history, %v", n, err)
	}
}

// While the database is away one can look, and messages go through. Nothing can be changed.
func TestTheUmbilicalWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	name := p.store.pool.Config().ConnConfig.Database
	allow := func(yes bool) {
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`ALTER DATABASE %s ALLOW_CONNECTIONS %v`, name, yes))
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '%s'`, name))
	}
	allow(false)
	r := p.get("/api/overview", keeper)
	if service, _ := r.body["service"].(map[string]any); r.status != http.StatusOK || service["database"] != false || service["ready"] != true {
		t.Errorf("the overview: %d %s", r.status, r.text)
	}
	if r := p.post("/api/villages/revoke", keeper, "name", "Lynn"); !r.is(503, "unavailable") {
		t.Errorf("an action: %d %s", r.status, r.text)
	}
	for _, path := range []string{"/api/history", "/api/events", "/api/daily"} {
		if r := p.get(path, keeper); !r.is(503, "unavailable") {
			t.Errorf("%s: %d %s", path, r.status, r.text)
		}
	}
	if r := p.get("/api/messages?a=Salem&b=Lynn", keeper); r.status != http.StatusOK {
		t.Errorf("the messages: %d %s", r.status, r.text)
	}
	salem.send(salem.roads["Lynn"], `"still"`)
	if got := lynn.getsMessage(); string(got.Body) != `"still"` {
		t.Errorf("Lynn got %s", got.Body)
	}
	allow(true)
	p.store.pool.Reset()
	if got := validKeys(t, p.store); got != "Beverly Lynn Salem" {
		t.Errorf("the valid keys: %s", got)
	}
}

// An action that waits for the database holds nothing up, and a service that stops meanwhile
// leaves nothing half done.
func TestAnActionThatWaits(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	done := make(chan bool, 1)
	var before string
	err := p.store.locked(t.Context(), func(_ pgx.Tx, stamp string) error {
		before = stamp
		go func() {
			req, _ := http.NewRequest(http.MethodPost, strings.Replace(strings.TrimSuffix(p.url, "/link"), "ws:", "http:", 1)+"/api/villages/revoke", strings.NewReader(`{"name":"Salem"}`))
			req.Header.Set("Authorization", "Bearer "+keeper)
			resp, err := client.Do(req) // the service may stop without an answer
			if err == nil {
				resp.Body.Close()
			}
			done <- err == nil && resp.StatusCode == http.StatusOK
		}()
		p.waitingForTheStamp(1)
		if r := p.get("/api/overview", keeper); r.status != http.StatusOK {
			t.Errorf("the overview meanwhile: %d %s", r.status, r.text)
		}
		salem.send(salem.roads["Lynn"], `"meanwhile"`)
		if got := lynn.getsMessage(); string(got.Body) != `"meanwhile"` {
			t.Errorf("Lynn got %s", got.Body)
		}
		p.stop()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if <-done {
		t.Error("the action says that it is done")
	}
	if after := load(t, p.store); after.Stamp != before || validKeys(t, p.store) != "Beverly Lynn Salem" {
		t.Errorf("the service stopped in the middle, and left %+v", after)
	}
}

// The change is stored, but the service cannot read it. The answer says so, and has the key.
func TestAnActionThatIsNotConfirmed(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	rename := func(from, to string) {
		pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE `+from+` RENAME TO `+to)
	}
	rename("road", "road_away")
	r := p.post("/api/villages/rekey", keeper, "name", "Lynn")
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

func TestTheUmbilicalIsOff(t *testing.T) {
	t.Parallel()
	on := startPanel(t)
	off := &panel{service: startService(t, nil)}
	for _, r := range on.umbilical.routes() {
		if got := off.ask(r.Method, r.Path, "{}", "Authorization", "Bearer "+keeper); got.status != http.StatusNotFound {
			t.Errorf("%s: %d", r.Path, got.status)
		}
	}
	for _, origin := range []string{"", "world.example.com", "http://world.example.com", page + "/", "https://World.example.com"} {
		settings := on.settings()
		settings.Origin = origin
		if off.EnableUmbilical(settings) == nil {
			t.Errorf("it is on with the address %q", origin)
		}
	}
	settings := on.settings()
	settings.MemoryURL = ""
	if off.EnableUmbilical(settings) == nil {
		t.Error("it is on without llm-memory-api")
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

// A token or a key is in no log, no list and no table, and a key is in no answer but the one
// that makes it. Not parallel, because of the log.
func TestNothingSecretIsWrittenDown(t *testing.T) {
	var out syncBuffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	p := startPanel(t)
	p.get("/api/overview", "an-unknown-token")
	p.answers("a-token-with-a-fault", "not JSON")
	p.get("/api/overview", "a-token-with-a-fault")
	r := p.post("/api/villages/invite", keeper, "name", "Rowley", "address", "https://a.b")
	key, _ := r.body["coordinator_key"].(string)
	p.post("/api/villages/invite", keeper, "name", "Rowley", "address", "https://a.b") // refused
	seen := p.get("/api/overview", keeper).text + p.get("/api/history", keeper).text
	var tables string
	if err := p.store.pool.QueryRow(t.Context(), `SELECT concat((SELECT string_agg(h::text, ' ') FROM history h), (SELECT string_agg(v::text, ' ') FROM village v))`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	p.memory.Close()
	p.get("/api/overview", keeper)
	p.stop()
	for what, secret := range map[string]string{"key": key, "token": keeper, "unknown token": "an-unknown-token", "token with a fault": "a-token-with-a-fault"} {
		for where, text := range map[string]string{"the log": out.String(), "an answer": seen, "the database": tables} {
			if secret == "" || strings.Contains(text, secret) {
				t.Errorf("the %s is in %s:\n%s", what, where, text)
			}
		}
	}
	if n := strings.Count(out.String(), "ask llm-memory-api about a login"); n != 2 {
		t.Errorf("%d lines about llm-memory-api in the log, want 2:\n%s", n, out.String())
	}
}
