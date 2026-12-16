package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/court"
)

// sitter notes how the route asked for a hearing.
type sitter struct {
	silent int
	live   []time.Duration
	off    int
	err    error
}

func (s *sitter) SitNow() ([]sim.CourtCaseID, error) {
	s.silent++
	return []sim.CourtCaseID{"case-1"}, s.err
}

func (s *sitter) SitLive(in time.Duration) ([]sim.CourtCaseID, error) {
	s.live = append(s.live, in)
	return []sim.CourtCaseID{"case-1"}, s.err
}

func (s *sitter) CallOff() error {
	s.off++
	return s.err
}

// Calling off a court that is being prepared.
func TestUmbilicalCourtSitCancel(t *testing.T) {
	const cancel = "/api/village/umbilical/court/sit/cancel"
	srv, h := controlServer(t, operatorPerms)
	if rec := postReq(t, h, cancel, "tok", "{}"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no runner = %d, want 503", rec.Code)
	}
	_, gated := controlServer(t, nil)
	if rec := postReq(t, gated, cancel, "tok", "{}"); rec.Code != http.StatusForbidden {
		t.Errorf("not an operator = %d, want 403", rec.Code)
	}
	for _, tc := range []struct {
		err  error
		code int
	}{{nil, http.StatusOK}, {court.ErrNotPreparing, http.StatusConflict}, {court.ErrInRoom, http.StatusConflict}} {
		s := &sitter{err: tc.err}
		srv.SetCourt(s)
		if rec := postReq(t, h, cancel, "tok", "{}"); rec.Code != tc.code || s.off != 1 {
			t.Errorf("%v = %d, called off %d times; body=%s", tc.err, rec.Code, s.off, rec.Body.String())
		}
	}
}

// Hearing every pending case now: in silence, as before LLM-1321, or in the Meeting House.
func TestUmbilicalCourtSit(t *testing.T) {
	const sit = "/api/village/umbilical/court/sit"
	srv, h := controlServer(t, operatorPerms)
	if rec := postReq(t, h, sit, "tok", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no runner = %d, want 503", rec.Code)
	}
	_, gated := controlServer(t, nil)
	if rec := postReq(t, gated, sit, "tok", ""); rec.Code != http.StatusForbidden {
		t.Errorf("not an operator = %d, want 403", rec.Code)
	}
	for _, tc := range []struct {
		body   string
		err    error
		code   int
		silent int
		live   time.Duration
	}{
		{"", nil, http.StatusOK, 1, 0},
		{`{}`, nil, http.StatusOK, 1, 0},
		{`{"live":false}`, nil, http.StatusOK, 1, 0},
		{`{"live":true}`, nil, http.StatusOK, 0, 10 * time.Minute},
		{`{"live":true,"minutes":3}`, nil, http.StatusOK, 0, 3 * time.Minute},
		{`{"live":true,"minutes":0}`, nil, http.StatusBadRequest, 0, 0},
		{`{"live":true,"minutes":61}`, nil, http.StatusBadRequest, 0, 0},
		{`{"minutes":3}`, nil, http.StatusBadRequest, 0, 0},
		{`{"live":`, nil, http.StatusBadRequest, 0, 0},
		{`{"live":true} {}`, nil, http.StatusBadRequest, 0, 0},
		{`{"live":true}`, court.ErrSitting, http.StatusConflict, 0, 10 * time.Minute},
		{`{"live":true}`, sim.ErrCourtNoHouse, http.StatusConflict, 0, 10 * time.Minute},
	} {
		s := &sitter{err: tc.err}
		srv.SetCourt(s)
		rec := postReq(t, h, sit, "tok", tc.body)
		var live time.Duration
		if len(s.live) > 0 {
			live = s.live[0]
		}
		if rec.Code != tc.code || s.silent != tc.silent || live != tc.live {
			t.Errorf("%q = %d, silent %d, live in %v; body=%s", tc.body, rec.Code, s.silent, live, rec.Body.String())
		}
	}
}
