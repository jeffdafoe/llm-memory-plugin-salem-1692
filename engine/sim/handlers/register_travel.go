package handlers

// RegisterTravel adds the tool travel (LLM-1551): a villager sets out for another village. It is
// terminal on success, like move_to: he is on his way then. It is offered only beside the section
// that names the villages (perception/travel.go, tool_gating.go).
func RegisterTravel(r *Registry) error {
	return r.RegisterCommit(
		travelToolName,
		travelSchema,
		DecodeTravelArgs,
		HandleTravel,
		true,
		WithDescription(travelDescription),
	)
}
