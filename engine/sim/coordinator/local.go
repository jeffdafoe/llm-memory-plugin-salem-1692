package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// local.go — how a command on the server asks the running service about the requests to join.
// The requests are in its memory only, so a command cannot read them or decide by itself.
//
// They talk over a socket file in the state directory. Only the user of the service and root
// can open that directory, so whoever gets there needs no login. GET /states of the service
// would not do for this: every user of the server can ask it.

const socketName = "sock"

// decideRequest is what a command sends.
type decideRequest struct {
	Code    string `json:"code"`
	Approve bool   `json:"approve"`
	By      string `json:"by"`
}

type localAnswer struct {
	Requests []RequestView `json:"requests,omitempty"`
	NotReady int           `json:"not_ready,omitempty"`
	Live     bool          `json:"live"`
	Names    []string      `json:"names,omitempty"`
	Refused  string        `json:"refused,omitempty"` // for the person
}

// serveLocal answers the commands until ctx ends. Without it the service goes on.
func (s *Server) serveLocal(ctx context.Context) {
	path := filepath.Join(s.store.stateDir, socketName)
	// The file of a service that was killed is still there, and nobody listens at it.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(path)
	}
	listener, err := net.Listen("unix", path)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	if err != nil {
		if listener != nil {
			listener.Close()
		}
		log.Printf("coordinator: the commands about requests do not work: %v", err)
		return
	}
	decided := func(w http.ResponseWriter, a localAnswer, err error) {
		var no *RefusedError
		switch {
		case errors.As(err, &no):
			a.Refused = err.Error()
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		answer(w, http.StatusOK, a)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /requests", func(w http.ResponseWriter, _ *http.Request) {
		ready, others := s.hub.requestViews()
		answer(w, http.StatusOK, localAnswer{Requests: ready, NotReady: others})
	})
	mux.HandleFunc("POST /decide", func(w http.ResponseWriter, r *http.Request) {
		d, p := readBody[decideRequest](w, r)
		if p != nil {
			p.send(w)
			return
		}
		live, err := s.decide(r.Context(), d.Code, d.Approve, "", Actor{Name: d.By})
		decided(w, localAnswer{Live: live}, err)
	})
	mux.HandleFunc("POST /approve-known", func(w http.ResponseWriter, r *http.Request) {
		d, p := readBody[decideRequest](w, r)
		if p != nil {
			p.send(w)
			return
		}
		names, err := s.approveKnown(r.Context(), Actor{Name: d.By})
		decided(w, localAnswer{Live: true, Names: names}, err)
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if server.Shutdown(stop) != nil {
			_ = server.Close()
		}
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		log.Printf("coordinator: the commands about requests do not work any more: %v", err)
	}
	<-stopped
}

// Requests asks the running service which villages want to join. notReady is how many more
// there are whose state or address is not good.
func (s *Store) Requests(ctx context.Context) (ready []RequestView, notReady int, err error) {
	a, err := s.askService(ctx, http.MethodGet, "/requests", nil)
	return a.Requests, a.NotReady, err
}

// Decide has the running service approve or refuse the request with this code.
func (s *Store) Decide(ctx context.Context, code string, approve bool) (live bool, err error) {
	a, err := s.askService(ctx, http.MethodPost, "/decide", decideRequest{Code: code, Approve: approve, By: s.by.Name})
	return a.Live, err
}

// ApproveKnown has it approve all villages that came back after a restored database.
func (s *Store) ApproveKnown(ctx context.Context) (names []string, err error) {
	a, err := s.askService(ctx, http.MethodPost, "/approve-known", decideRequest{By: s.by.Name})
	return a.Names, err
}

func (s *Store) askService(ctx context.Context, method, path string, body any) (localAnswer, error) {
	var a localAnswer
	ctx, cancel := context.WithTimeout(ctx, finishWait)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		return a, err
	}
	// The host in the address means nothing: the connection goes to the socket file.
	req, err := http.NewRequestWithContext(ctx, method, "http://coordinator"+path, bytes.NewReader(data))
	if err != nil {
		return a, err
	}
	client := http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(s.stateDir, socketName))
	}}}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return a, fmt.Errorf("the coordinator does not answer. Does it run? %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&a) != nil {
		return a, errors.New("the coordinator could not do it. Look at its log, and at the list before you try again")
	}
	if a.Refused != "" {
		return a, refused("%s", a.Refused)
	}
	return a, nil
}
