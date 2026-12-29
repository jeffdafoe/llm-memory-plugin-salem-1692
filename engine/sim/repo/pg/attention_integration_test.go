package pg

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// attention_integration_test.go — LLM-1642, real pg. A letter waits over a restart, and does
// not come back as new once it was read.

const attentionPlayer = sim.ActorID("00000000-0000-0000-0000-0000000a1642")

func newLetterVillage(t *testing.T) *noticeVillage {
	t.Helper()
	v := newNoticeVillage(t)
	v.do(func(w *sim.World) {
		w.Actors[attentionPlayer] = &sim.Actor{ID: attentionPlayer, DisplayName: "Jefferey", Kind: sim.KindPC, LoginUsername: "jeff",
			State: sim.StateIdle, IsAdmin: true, Inventory: map[sim.ItemKind]int{}}
	})
	v.save()
	return v
}

func (v *noticeVillage) list() sim.AttentionView {
	return v.w.Published().Attention.View(attentionPlayer, true)
}

func (v *noticeVillage) letters() []sim.PlayerLetter {
	if p := v.w.Published().Attention.Players[attentionPlayer]; p != nil {
		return p.Letters
	}
	return nil
}

func TestIntegration_Letters_WaitOverARestart(t *testing.T) {
	v := newLetterVillage(t)
	at := v.now.Truncate(time.Microsecond)
	write := func(title string, at time.Time) {
		v.do(func(w *sim.World) {
			if !w.SendLetter(attentionPlayer, sim.Letter{Kind: sim.LetterRuling, Title: title, Body: "one\n\ntwo"}, at) {
				t.Errorf("%s was not sent", title)
			}
		})
	}
	write("First", at)
	write("Second", at)
	write("Third", at.Add(-time.Hour)) // of an earlier event: the order of the mailbox stays
	sent := v.letters()
	run := v.list().Run
	v.restart()
	if got := v.letters(); len(got) != 3 || got[0].ID != sent[0].ID || got[1].Title != "Second" || got[2].Body != "one\n\ntwo" || !got[0].SentAt.Equal(at) {
		t.Fatalf("after a restart %+v, want %+v", got, sent)
	}
	if l := v.list(); l.Run == run || len(l.Lines) != 1 || len(l.Lines[0].New) != 3 {
		t.Errorf("the list after a restart: %+v", l)
	}

	// Opened the list, read one letter, keeps another one.
	v.send(sim.MarkAttentionSeen(attentionPlayer, map[sim.AttentionKind][]string{sim.AttentionLetters: {sent[0].ID, sent[1].ID, sent[2].ID}}, at))
	v.send(sim.ReadLetters(attentionPlayer, []string{sent[2].ID}, at))
	v.send(sim.KeepLetter(attentionPlayer, sent[1].ID, true))
	v.restart()
	got := v.letters()
	if len(got) != 3 || !got[0].ReadAt.IsZero() || got[0].Kept || !got[1].Kept || !got[2].ReadAt.Equal(at) {
		t.Errorf("read and kept after a restart: %+v", got)
	}
	if l := v.list().Lines[0]; l.Title != "You have 2 new letters" || len(l.New) != 0 {
		t.Errorf("something is new again: %+v", l)
	}

	// What was not saved is undone together.
	v.send(sim.ReadLetters(attentionPlayer, []string{sent[0].ID}, at))
	write("Fourth", at)
	v.crash()
	if got := v.letters(); len(got) != 3 || !got[0].ReadAt.IsZero() {
		t.Errorf("after a crash: %+v", got)
	}
}

func TestIntegration_Attention_SeenRequestsAndTheirLine(t *testing.T) {
	v := newLetterVillage(t)
	line := sim.AttentionLine{Kind: sim.AttentionJoinRequests, For: sim.ToAdmins, Title: "2 villages", Items: []string{"K7QM-2XRD", "AAAA-BBBB"}, At: v.now}
	v.do(func(w *sim.World) { w.SetAttention(line, v.now) })
	v.send(sim.MarkAttentionSeen(attentionPlayer, map[sim.AttentionKind][]string{sim.AttentionJoinRequests: {"K7QM-2XRD"}}, v.now))
	v.restart()
	if l := v.list(); len(l.Lines) != 0 {
		t.Errorf("the line was saved: %+v", l)
	}
	v.do(func(w *sim.World) { w.SetAttention(line, v.now) })
	if l := v.list(); len(l.Lines) != 1 || !reflect.DeepEqual(l.Lines[0].New, []string{"AAAA-BBBB"}) {
		t.Errorf("after the coordinator told us again: %+v", l)
	}
}

// A checkpoint that finds nothing new writes no row, and one of a player who is gone goes.
func TestIntegration_Letters_OnlyChangesAreWritten(t *testing.T) {
	v := newLetterVillage(t)
	for range sim.MaxLetters + 3 {
		v.do(func(w *sim.World) {
			w.SendLetter(attentionPlayer, sim.Letter{Kind: sim.LetterRuling, Title: "T", Body: "B"}, v.now)
		})
	}
	v.send(sim.MarkAttentionSeen(attentionPlayer, map[sim.AttentionKind][]string{sim.AttentionLetters: v.list().Lines[0].New}, v.now))
	v.save()
	versions := func() (letters, seen int, rows string) {
		t.Helper()
		if err := v.f.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM player_letter), (SELECT count(*) FROM attention_seen),
			(SELECT string_agg(xmin::text || id, ',' ORDER BY id) FROM player_letter) || (SELECT string_agg(xmin::text || item, ',' ORDER BY item) FROM attention_seen)`).Scan(&letters, &seen, &rows); err != nil {
			t.Fatal(err)
		}
		return
	}
	letters, seen, before := versions()
	if letters != sim.MaxLetters || seen != sim.MaxLetters {
		t.Errorf("%d letters and %d seen in the tables, want %d", letters, seen, sim.MaxLetters)
	}
	v.save()
	if _, _, after := versions(); after != before {
		t.Error("a checkpoint with nothing new wrote rows")
	}

	// A saved letter makes room for a new one, and its mark goes with it.
	oldest := v.letters()[0].ID
	v.do(func(w *sim.World) {
		w.SendLetter(attentionPlayer, sim.Letter{Kind: sim.LetterRuling, Title: "T", Body: "B"}, v.now)
	})
	v.save()
	var left int
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM player_letter WHERE id = $1) + (SELECT count(*) FROM attention_seen WHERE item = $1)`, oldest).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows of the letter that went (%v)", left, err)
	}

	v.exec(`INSERT INTO player_letter (actor_id, id, position, kind, title, body, sent_at) VALUES ('nobody', 'x', 0, 'ruling', 'T', 'B', now()), ($1, 'x', 0, 'ruling', 'T', 'B', now())`, string(noticeAwake))
	v.crash()
	if n := len(v.w.Published().Attention.Players); n != 1 {
		t.Errorf("%d people with letters, want only the player", n)
	}
	v.save()
	if n, _, _ := versions(); n != sim.MaxLetters {
		t.Errorf("%d rows, want the ones of nobody cleared away", n)
	}
	v.do(func(w *sim.World) { delete(w.Actors, attentionPlayer) })
	v.crash() // his row is still there
	v.exec(`DELETE FROM actor WHERE id = $1`, string(attentionPlayer))
	v.crash()
	v.save()
	var n int
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM player_letter) + (SELECT count(*) FROM attention_seen)`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows of a player who is gone (%v)", n, err)
	}
}

func TestIntegration_Letters_MigrationDownAndUp(t *testing.T) {
	v := newLetterVillage(t)
	v.stop()
	for _, file := range []string{"LLM-1642-player-letters_down", "LLM-1642-player-letters_up", "LLM-1642-player-letters_up"} {
		runMigration(t, v.f, file)
	}
	v.start()
}
