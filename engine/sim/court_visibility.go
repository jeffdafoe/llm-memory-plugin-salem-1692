package sim

import "time"

// CourtVisibilityRequest is what the Magistrate asked, with a ruling, to be able to see in
// later cases (LLM-1319). It is for the people who maintain the village.
//
// No villager may ever learn of one, so it has no place in the World: not on a CourtCase,
// not in the action log, not in an event. Prompts, notice boards, the ticker, the talk
// panel and dreams are all made from those. The court's runner keeps it (court/requests.go).
type CourtVisibilityRequest struct {
	CaseID CourtCaseID
	Want   string
	Why    string
	// SceneID is the session in which he gave the ruling.
	SceneID string
	// AskedAt is the time of that ruling. It ties the two together: another time on the
	// case means that the ruling of this request was refused, or undone by a crash.
	AskedAt time.Time
	// MailedAt is zero until the mail has gone out.
	MailedAt time.Time
}
