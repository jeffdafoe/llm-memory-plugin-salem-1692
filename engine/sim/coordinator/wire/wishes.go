package wire

// wishes.go — the list of the villages, and the wish for a road (LLM-1626). The owners make
// the roads themselves: a road is there when each of two villages has a sign that leads to
// the other.
//
// Both frames always have the whole list and never a change of it. So a frame that is lost,
// comes twice or comes late does no harm.

const (
	TypeVillages = "villages"
	TypeWishes   = "wishes"
)

// Villages is every village that can be chosen, but not the one that gets the list. The
// coordinator sends it after the first Roads of a connection, and again when it changes.
//
// It also says that the coordinator takes Wishes: one from before LLM-1626 sends no list,
// and ends a connection on which a frame comes that it does not know. An engine from before
// LLM-1626 ignores the list.
type Villages struct {
	Type     string    `json:"type"`
	Villages []Village `json:"villages"`
}

// Village is one other village. A village that never connected is not in the list, because
// it has no id, and neither is one whose key was revoked.
type Village struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Address is where its players play, like https://village.example.com. An owner reads it
	// before he takes a village for the one that he knows. An older coordinator does not send it.
	Address string `json:"address,omitempty"`
	Online  bool   `json:"online"` // it is connected now
	// Wants: it has a sign that leads to the village that gets this list.
	Wants bool `json:"wants,omitempty"`
	// Parted: whoever runs the coordinator has taken the road between the two away. Signs
	// do not bring it back.
	Parted bool `json:"parted,omitempty"`
}

// Wishes is the villages to which the signs of the sender lead, by id. A village sends it
// after the first Villages of a connection, and again when its signs change. An id that the
// coordinator does not know is no fault.
type Wishes struct {
	Type     string   `json:"type"`
	Villages []string `json:"villages"` // [] for none; it may not be left out
}

// MaxWishes is the most villages in one Wishes.
const MaxWishes = 256
