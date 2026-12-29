package wire

import "time"

// own.go — the village on the coordinator's own server hears which villages ask to join, and its
// admins decide about them in the game (LLM-1638). The coordinator says these things to that one
// village only.

const (
	TypeRequests = "requests"
	TypeDecide   = "decide"
	TypeDecided  = "decided"
)

// Requests is every village that asks to join and that can be decided about, the oldest first.
// Always the whole list. The coordinator sends it to its own village after the first Roads of a
// connection, and again when it changes.
//
// It also says that the coordinator takes Decide: an older one sends no list, and ends a
// connection on which a frame comes that it does not know. An older engine ignores the list.
type Requests struct {
	Type string `json:"type"`
	// Requests is null when this village is not the coordinator's own any more. [] says that
	// nobody asks.
	Requests []Request `json:"requests"`
}

// Request is one village that asks.
type Request struct {
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Since   time.Time `json:"since"`
	Known   string    `json:"known"` // one of the Known words
}

// What the coordinator knows of a village that asks.
const (
	KnownNew     = ""
	KnownMember  = "member"   // it has a valid key. An approval ends that one
	KnownBack    = "back"     // it was here, and its key has ended
	KnownSameKey = "same_key" // it has the key from before the database was restored, at the same address
	KnownRevoked = "revoked"  // the owner has ended its connection
)

// MaxRequests is the most entries of one Requests. Strangers have only 50 places. The others are
// members, who all ask again after the coordinator's database was restored. With the longest
// names and addresses this is about half of MaxFrame.
const MaxRequests = 500

// Decide is what an admin of the coordinator's own village has decided about a request.
type Decide struct {
	Type string `json:"type"`
	// ID is any word of the village. It comes back in the Decided: without it the late answer to
	// "refuse" could be taken for the one to "approve" about the same code.
	ID      string `json:"id"`
	Code    string `json:"code"`
	Approve bool   `json:"approve"` // or refuse
	// Known is that of the Request that the admin has seen. The code stays the same when it
	// changes, for example because the village was revoked meanwhile, and then the admin must
	// look again.
	Known string `json:"known"`
	By    string `json:"by"` // the admin, for the coordinator's history
}

// Decided is the answer to a Decide. Problem is why it was not done, in words for the admin, or "".
type Decided struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Code    string `json:"code"`
	Problem string `json:"problem"`
}
