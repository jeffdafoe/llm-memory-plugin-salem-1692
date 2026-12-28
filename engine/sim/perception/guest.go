package perception

import "slices"

// guest.go — LLM-1544: the prompt of a guest from another village.
//
// Build and all the sections use the names of the world, as for everybody. Render puts the
// names as the guest knows them into the finished text, with Payload.Names (sim/
// guest_names.go says why it is done there and not in the snapshot). So a new section needs
// nothing for it, with one exception: words of a person that it writes WITHOUT quote marks
// must be protected here, or the names in them are changed too.

// keepWords returns the payload with the words that people said, and that the subject
// itself has written, protected from the translation. For everybody who is not a guest it
// is the same payload.
func keepWords(p Payload) Payload {
	if p.Names == nil {
		return p
	}
	// Copies, because the caller has the same slices.
	p.RecentConversation = slices.Clone(p.RecentConversation)
	for i := range p.RecentConversation {
		p.RecentConversation[i].Text = p.Names.Keep(p.RecentConversation[i].Text)
	}
	if p.CourtQuestion != nil {
		// The question with the talk: the section leaves out the last line when it is that.
		view, asked := *p.CourtQuestion, *p.CourtQuestion.CourtQuestionSnapshot
		asked.Text = p.Names.Keep(asked.Text)
		asked.Testimony = slices.Clone(asked.Testimony)
		for i := range asked.Testimony {
			asked.Testimony[i].Text = p.Names.Keep(asked.Testimony[i].Text)
		}
		view.CourtQuestionSnapshot = &asked
		p.CourtQuestion = &view
	}
	p.Relationships = slices.Clone(p.Relationships)
	for i := range p.Relationships {
		p.Relationships[i].SummaryText = p.Names.Keep(p.Relationships[i].SummaryText)
	}
	p.OwnNotes = slices.Clone(p.OwnNotes)
	for i := range p.OwnNotes {
		p.OwnNotes[i].Topic = p.Names.Keep(p.OwnNotes[i].Topic)
		p.OwnNotes[i].Text = p.Names.Keep(p.OwnNotes[i].Text)
	}
	if p.NarrativeState != nil {
		soul := *p.NarrativeState
		soul.AboutMe = p.Names.Keep(soul.AboutMe)
		p.NarrativeState = &soul
	}
	return p
}
