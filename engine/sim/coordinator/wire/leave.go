package wire

// leave.go — a village leaves its coordinator (LLM-1638).

// TypeLeave is the type of Leave.
const TypeLeave = "leave"

// Leave says that the village of this connection leaves the coordinator. It comes behind all that
// the village has sent before. The coordinator ends its key, and only when that is stored it closes
// the connection with the reason Left. That is the answer.
//
// It can get lost. A village that leaves sends no HeaderAddress, so when it comes again its key is
// refused with WrongKey, and that says the same. An older coordinator does not know the frame and
// ends the connection for it. The key is still good there then.
type Leave struct {
	Type string `json:"type"`
}

// Left is the reason with which the connection of a village that has left is closed.
const Left = "left"
