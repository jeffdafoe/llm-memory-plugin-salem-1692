// Command coordinator connects villages (LLM-1543): `coordinator serve` is the service,
// and the other commands change who is invited. Package coordinator says how it works.
//
// It has no web page for its operator. The commands run on the server, as the user of the
// service; the deploy installs `salem-coordinator`, which does that (roles/coordinator).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/linelog"
)

const usage = `usage:
  list                      show the villages and roads
  invite NAME ADDRESS       invite a village, for example: invite Beverly https://village.example.com
  rekey NAME                give a village a new key; the old one ends at once
  revoke NAME               end the key of a village; its roads become impassable
  address NAME ADDRESS      change the address where a village is played
  road join NAME NAME       join two villages by a road
  road part NAME NAME       take the road away
  serve                     run the service
`

// confirmWait is how long a command waits for the service to say that it works with the
// change.
const confirmWait = 5 * time.Second

func main() {
	log.SetOutput(linelog.NewWriter(os.Stderr))
	// The context ends at Ctrl-C and at `systemctl stop`.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "coordinator:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, env func(string) string, out io.Writer) error {
	// The number of words of each command, with its own name.
	words := map[string]int{"list": 1, "serve": 1, "invite": 3, "rekey": 2, "revoke": 2, "address": 3, "road": 4}
	if len(args) == 0 || words[args[0]] != len(args) {
		fmt.Fprint(out, usage)
		return errors.New("nothing was done")
	}
	databaseURL := env("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	store, err := coordinator.OpenStore(ctx, pool, env("STATE_DIRECTORY"))
	if err != nil {
		return err
	}
	switch args[0] {
	case "serve":
		return serve(ctx, store, env("COORDINATOR_LISTEN"))
	case "list":
		return list(ctx, store, env("COORDINATOR_LISTEN"), out)
	}

	// All others change something.
	var key string
	live, err := store.Confirm(ctx, confirmWait, func() (stamp string, err error) {
		switch args[0] {
		case "invite":
			key, stamp, err = store.Invite(ctx, args[1], args[2])
		case "rekey":
			key, stamp, err = store.Rekey(ctx, args[1])
		case "revoke":
			stamp, err = store.Revoke(ctx, args[1])
		case "address":
			stamp, err = store.SetAddress(ctx, args[1], args[2])
		case "road":
			switch args[1] {
			case "join":
				stamp, err = store.JoinRoad(ctx, args[2], args[3])
			case "part":
				stamp, err = store.PartRoad(ctx, args[2], args[3])
			default:
				err = fmt.Errorf("road join or road part, not %q", args[1])
			}
		}
		return stamp, err
	})
	if err != nil {
		return err
	}
	if key != "" {
		fmt.Fprintf(out, "The owner of the village puts these two lines into infrastructure/local-secrets.yml and\ndeploys. The key is not shown again. Send it on a way that nobody else can read.\n\ncoordinator_url: %q\ncoordinator_key: %q\n\n",
			env("COORDINATOR_PUBLIC_URL"), key)
	}
	if live {
		fmt.Fprintln(out, "Done. The coordinator works with it now.")
		return nil
	}
	fmt.Fprintln(out, "It is stored, but the coordinator has not confirmed it. If it runs, an old key or road\nmay still work there: look at it, and restart it.")
	return errors.New("no answer from the running coordinator")
}

func serve(ctx context.Context, store *coordinator.Store, address string) error {
	if address == "" {
		return errors.New("COORDINATOR_LISTEN is not set")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	return coordinator.NewServer(store).Serve(ctx, listener)
}

// states asks the running service. It returns nil when there is none.
func states(ctx context.Context, address string) map[string]coordinator.State {
	ctx, cancel := context.WithTimeout(ctx, confirmWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/states", nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var all map[string]coordinator.State
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&all) != nil {
		return nil
	}
	return all
}

// describe is one state in words.
func describe(s coordinator.State, now time.Time) string {
	since := now.Sub(s.Since).Round(time.Second)
	switch {
	case s.Connected && s.Reason != nil:
		return fmt.Sprintf("connected, roads impassable (%s: %s)", s.Reason.Refused, s.Reason.Message)
	case s.Connected:
		return fmt.Sprintf("connected for %s", since)
	case s.Reason != nil:
		return fmt.Sprintf("refused %s ago (%s: %s)", since, s.Reason.Refused, s.Reason.Message)
	}
	return "not connected"
}

func list(ctx context.Context, store *coordinator.Store, address string, out io.Writer) error {
	t, err := store.Load(ctx)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	now := states(ctx, address)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VILLAGE\tKEY\tID\tADDRESS\tSTATE")
	for _, v := range t.Villages {
		names[v.Row] = v.Name
		key, id := "valid", v.VillageID
		if v.KeyHash == nil {
			key = "none"
		}
		if id == "" {
			id = "never connected"
		}
		state := "the service does not answer"
		if now != nil {
			state = describe(now[v.Name], time.Now())
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", v.Name, key, id, v.Address, state)
	}
	fmt.Fprintln(w, "\nROAD")
	for _, r := range t.Roads {
		fmt.Fprintf(w, "%s - %s\n", names[r.A], names[r.B])
	}
	return w.Flush()
}
