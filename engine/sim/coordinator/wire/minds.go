package wire

// minds.go — LLM-1549: a villager who is in another village thinks at home. The host sends
// his scene in a MindCall, and his home sends back what he does in a MindAnswer. The bodies
// are in package handlers (mind_road.go); the coordinator does not read them.
//
// The MindAnswer has the ID of the MindCall that it answers. So the coordinator knows how
// long a home took, from what it sees of every message.
const (
	MindCall    = "mind_call"    // host to home
	MindAnswer  = "mind_answer"  // home to host
	MindResults = "mind_results" // host to home: what his last tools said. It has no answer
)
