package sim

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// The requests to join make one line for all admins who live here, and only these hear that there
// is news (LLM-1638).
func TestCoordinatorNews(t *testing.T) {
	w, _ := attentionWorld()
	var told []string
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if c, ok := e.(*CoordinatorChanged); ok {
			told = append(told, string(c.ActorID)+" "+c.Login)
		}
	}))
	news := func(asking ...JoinRequest) {
		t.Helper()
		told = nil
		if _, err := CoordinatorNews(asking, attentionNoon).Fn(w); err != nil {
			t.Fatal(err)
		}
		slices.Sort(told)
		if fmt.Sprint(told) != "[ann ann-login jeff jeff-login]" {
			t.Errorf("told %v", told)
		}
	}
	first := JoinRequest{Code: "K7QM-2XRD", Name: "Beverly", Since: attentionNoon.Add(-time.Hour)}
	second := JoinRequest{Code: "0000-0001", Name: "Lynn", Since: attentionNoon.Add(-time.Minute)}

	news(first)
	v := viewOf(w, "jeff")
	if len(v.Lines) != 1 || v.Lines[0].Title != "Beverly would like to join your coordinator" || v.Lines[0].Text != "It waits for your answer." ||
		!v.Lines[0].Waits || !v.Lines[0].At.Equal(first.Since) || v.Lines[0].Opens.What != "join_requests" || v.Lines[0].Kind != AttentionJoinRequests {
		t.Fatalf("one: %+v", v)
	}
	news(first, second)
	v = viewOf(w, "ann")
	if len(v.Lines) != 1 || v.Lines[0].Title != "2 villages would like to join your coordinator" || v.Lines[0].Text != "They wait for your answer." ||
		!v.Lines[0].At.Equal(second.Since) || !slices.Equal(v.Lines[0].New, []string{first.Code, second.Code}) {
		t.Errorf("two: %+v", v)
	}
	for _, id := range []ActorID{"bob", "guest"} {
		if v := viewOf(w, id); len(v.Lines) != 0 {
			t.Errorf("%s reads %+v", id, v)
		}
	}
	news()
	if v := viewOf(w, "jeff"); len(v.Lines) != 0 {
		t.Errorf("none: %+v", v)
	}

	// The longest name is not cut.
	long := first
	long.Name = "Abcdefghij Abcdefghij Abcdefghij Abcdefg"
	news(long)
	if v := viewOf(w, "jeff"); v.Lines[0].Title != long.Name+" would like to join your coordinator" {
		t.Errorf("%q", v.Lines[0].Title)
	}
}
