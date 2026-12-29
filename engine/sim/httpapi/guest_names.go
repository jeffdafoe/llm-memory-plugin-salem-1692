package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_names.go — LLM-1552: the names on the screen of a player who is a guest from another
// village.
//
// His own tavernkeeper at home is "John Ellis", so the one here must be "John Ellis of
// Beverly" to him (sim/guest_names.go). When he pays "John Ellis", he means his neighbor and
// is told that this one is not here. So what he reads must have the same names.
//
// As in a prompt, the finished answer is translated, and not each place that writes a name:
// names stand in many fields and in the middle of sentences. Every answer of a route
// (requireAuth) and every live frame (client.writePump) goes through here for a guest. What
// must stay as it is, is listed below. So a new field that nobody thought of is translated.

// noNamesIn is the reference data of the village, which has no people in it. A player can be
// called "Ale", and the ale must stay what it is. Much of it is also very large.
var noNamesIn = map[string]bool{
	"/api/village/terrain": true, "/api/village/assets": true, "/api/village/sprites": true, "/api/village/items": true,
	"/api/village/npc-behaviors": true, "/api/village/refresh-attributes": true, "/api/village/object-tags": true,
	"/api/assets/state-tags": true,
}

// keepsWords reports whether a field has the words of a person, or a text that is painted on
// a thing. They stay as they are. where is the path of the route or the type of the frame,
// and in is the object that has the field.
func keepsWords(where string, in map[string]any, field string) bool {
	switch field {
	case "text":
		kind, _ := in["kind"].(string)
		return where == "npc_spoke" || where == "/api/village/pc/look" || strings.HasPrefix(kind, "speech_") // a line of pc/me recent_speech
	case "message": // what a buyer or a seller says to an offer
		return strings.HasPrefix(where, "pay_") || where == "/api/village/pc/quotes"
	case "login_username", "sprite":
		return true
	}
	return false
}

// aWordOfTheEngine is a value like "speech_npc" or "night", or an id. A player can have such a
// name too, and then only a field for a name has it.
var aWordOfTheEngine = regexp.MustCompile(`^[a-z0-9_:.+-]*$`)

func isFieldOfAName(field string) bool {
	return field == "name" || strings.HasSuffix(field, "_name") || field == "seller" || field == "buyer" || field == "recipient"
}

// seenByGuest translates a decoded JSON value in place.
func seenByGuest(names *sim.ReaderNames, where, field string, v any) any {
	switch v := v.(type) {
	case string:
		if aWordOfTheEngine.MatchString(v) && !isFieldOfAName(field) {
			return v
		}
		if seen := names.Seen(v); seen != v {
			return seen
		}
		return names.SeenText(v)
	case []any:
		for i := range v {
			v[i] = seenByGuest(names, where, field, v[i])
		}
	case map[string]any:
		for key, value := range v {
			if !keepsWords(where, v, key) {
				v[key] = seenByGuest(names, where, key, value)
			}
		}
	}
	return v
}

func decodeAny(data []byte) (v any, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // a number stays as it is written
	if err = dec.Decode(&v); err == nil && dec.Decode(&struct{}{}) != io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return v, err
}

// guestReader is a guest who reads. The names change when somebody comes or is renamed, so
// they are those of the snapshot of the moment, kept as long as that is the same one. Not for
// two goroutines at once.
type guestReader struct {
	world *sim.World
	login string
	of    *sim.Snapshot
	names *sim.ReaderNames
}

// newGuestReader returns nil for everybody who lives here.
func newGuestReader(world *sim.World, login string) *guestReader {
	if !sim.IsGuestLogin(login) {
		return nil
	}
	return &guestReader{world: world, login: login}
}

// look returns the names as he knows them, or nil when he is not in the village now.
func (g *guestReader) look() *sim.ReaderNames {
	if snap := g.world.Published(); snap != g.of {
		g.of, g.names = snap, nil
		if id, _, ok := findPCSnapshotByLogin(snap, g.login); ok {
			g.names = sim.NamesSeenBy(snap, id)
		}
	}
	return g.names
}

// frameSettles is how long a frame about somebody new waits for the snapshot that knows him.
const frameSettles = time.Second

// frame translates a live frame. ok is false when he may not have it: he is not here, or the
// frame cannot be read.
func (g *guestReader) frame(data []byte) (out []byte, ok bool) {
	v, err := decodeAny(data)
	frame, isObject := v.(map[string]any)
	if err != nil || !isObject {
		log.Printf("httpapi: a live frame for %q cannot be read: %v", g.login, err)
		return nil, false
	}
	kind, _ := frame["type"].(string)
	if body, _ := frame["data"].(map[string]any); kind == "npc_created" || kind == "npc_display_name_changed" {
		// It leaves the world a moment before the snapshot that has this name.
		id, _ := body["id"].(string)
		name, _ := body["display_name"].(string)
		for late := time.Now().Add(frameSettles); time.Now().Before(late); time.Sleep(5 * time.Millisecond) {
			if a := g.world.Published().Actors[sim.ActorID(id)]; a != nil && a.DisplayName == name {
				break
			}
		}
	}
	names := g.look()
	if names == nil {
		return nil, false
	}
	if out, err = json.Marshal(seenByGuest(names, kind, "", v)); err != nil {
		log.Printf("httpapi: a live frame for %q cannot be written: %v", g.login, err)
		return nil, false
	}
	return out, true
}

// guestWriter collects the answer of a handler, and sends it with the names as he knows them.
type guestWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *guestWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *guestWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(p)
}

// forGuest runs a handler for a caller, and translates the answer if he is a guest.
func (s *Server) forGuest(w http.ResponseWriter, r *http.Request, login string, next http.HandlerFunc) {
	reader := newGuestReader(s.world, login)
	if reader == nil || noNamesIn[r.URL.Path] {
		next(w, r)
		return
	}
	held := &guestWriter{ResponseWriter: w}
	next(held, r)
	if held.status == 0 {
		return // the caller has gone, and the handler has written nothing
	}
	answer := held.body.Bytes()
	if len(answer) > 0 {
		names := reader.look()
		v, err := decodeAny(answer)
		if err == nil && names != nil {
			answer, err = json.Marshal(seenByGuest(names, r.URL.Path, "", v))
		}
		if err != nil || names == nil {
			// Never the names of the people here as his neighbors.
			log.Printf("httpapi: the answer of %s for %q is held back: guest here %v, %v", r.URL.Path, login, names != nil, err)
			writeError(w, http.StatusForbidden, "you are not in the village now")
			return
		}
	}
	w.Header().Del("Content-Length")
	w.WriteHeader(held.status)
	_, _ = w.Write(answer)
}
