package coordinator

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// messages.go — the last messages of each road (LLM-1604), in memory and gone after a
// restart, like the buffers of the engine (telemetry, promptlog, chatlog).
//
// The list is always there, and has not what was said. The full text of a message is other
// people's data: what their villagers remember, and what players said near a guest. So it is
// kept only while an operator has switched it on, for one road, for an hour, and never
// outside of the memory. The history says who did that.

const (
	keptMessages = 300 // for each road
	keptText     = 8 << 20
	textsFor     = time.Hour
)

// What became of a message, next to wire.Impassable and wire.Busy, which its sender is told.
const (
	becameWaiting = "waiting"
	// becameDelivered: it was written to the connection of its receiver. Nobody knows
	// whether the village has worked on it.
	becameDelivered = "delivered"
	// becameDropped: the road was shut or the receiver was gone before it was written.
	becameDropped = "dropped"
)

// messageRecord is what is kept of a message. It is under the hub's lock.
type messageRecord struct {
	At     time.Time       `json:"at"`
	From   string          `json:"from"`
	To     string          `json:"to"`
	Kind   string          `json:"kind"`
	Bytes  int             `json:"bytes"`
	ID     string          `json:"id"` // its sender chose it
	Became string          `json:"became"`
	Text   json.RawMessage `json:"text,omitempty"`

	road *road
	// answered: this is a wire.MindCall, and its answer was here (minds.go).
	answered bool
}

// texts says of which road the text is kept.
type texts struct {
	road  *road // nil: none
	until time.Time
	bytes int
	// asked counts the requests to switch it on or off. The last one wins, also when an
	// earlier one had to wait for the database.
	asked int
}

// remember puts a message into the list of its road.
func (h *hub) remember(r *road, from *village, m wire.Send, bytes int) *messageRecord {
	h.endTexts(false)
	record := &messageRecord{
		At: h.diary.now().UTC(), From: from.Name, To: r.other(from).Name, Kind: m.Kind, Bytes: bytes, ID: m.ID,
		Became: becameWaiting, road: r,
	}
	if len(r.last) == keptMessages {
		h.forgetText(r.last[0])
		r.last[0] = nil // or the memory behind the slice would keep it
		r.last = r.last[1:]
	}
	r.last = append(r.last, record)
	if h.texts.road == r {
		record.Text = m.Body
		h.texts.bytes += len(m.Body)
		for _, old := range r.last { // the oldest first
			if h.texts.bytes <= keptText {
				break
			}
			h.forgetText(old)
		}
	}
	return record
}

func (h *hub) forgetText(m *messageRecord) {
	h.texts.bytes -= len(m.Text)
	m.Text = nil
}

// keepTexts keeps the text of what goes over a road from now on. One road at a time: if it
// was another one before, those texts are gone.
func (h *hub) keepTexts(r *road) (until time.Time) {
	if h.texts.road != r {
		h.endTexts(true)
	}
	h.texts.road, h.texts.until = r, h.diary.now().Add(textsFor)
	return h.texts.until
}

// endTexts deletes the texts and keeps no more, if the hour is over or now is true.
func (h *hub) endTexts(now bool) {
	if h.texts.road == nil || !now && h.diary.now().Before(h.texts.until) {
		return
	}
	for _, m := range h.texts.road.last {
		m.Text = nil
	}
	h.texts = texts{asked: h.texts.asked}
}

// lost says of messages that waited that they will not arrive.
func (h *hub) lost(waiting []waitingMessage) {
	for _, m := range waiting {
		m.record.Became = becameDropped
		h.diary.countRoad(m.record.road, numDropped, 1)
	}
}

// roadBetween finds a road by the names of its ends, or nil.
func (h *hub) roadBetween(a, b string) *road {
	is := func(v *village, name string) bool { return villagename.Key(v.Name) == villagename.Key(name) }
	for _, r := range h.roads {
		if is(r.a, a) && is(r.b, b) || is(r.a, b) && is(r.b, a) {
			return r
		}
	}
	return nil
}

// lastMessages is a copy of the newest messages of a road, the newest first.
func (h *hub) lastMessages(r *road, limit int, withText bool) []messageRecord {
	h.endTexts(false)
	list := []messageRecord{}
	for _, m := range slices.Backward(r.last) {
		if len(list) == limit {
			break
		}
		m := *m // nobody changes the bytes of a text, so the copy may share them
		if !withText {
			m.Text = nil
		}
		list = append(list, m)
	}
	return list
}
