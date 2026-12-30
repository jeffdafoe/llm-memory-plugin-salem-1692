// Command coordinator connects villages (LLM-1543): `coordinator serve` is the service,
// and the other commands change who may connect. Package coordinator says how it works.
//
// The commands run on the server, as the user of the service; the deploy installs
// `salem-coordinator`, which does that (roles/coordinator). The umbilical can do the same
// over the web, if it is switched on. The commands work without it and without
// llm-memory-api.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/linelog"
)

const usage = `usage:
  list                      show the villages and roads
  requests                  show the villages that ask to join
  approve CODE              let the village in that shows this code to its owner
  approve --all-known       show the villages that come back after a restored database
  approve --all-known --yes let all of them in
  refuse CODE               refuse a village
  own NAME                  say which village is the one on this server
  invite NAME ADDRESS       let a village in that has not asked, with a key for its owner,
                            for example: invite Beverly https://village.example.com
  rekey NAME                give a village a new key; the old one ends at once
  revoke NAME               end the key of a village; its roads become impassable
  address NAME ADDRESS      change the address where a village is played
  road join NAME NAME       join two villages by a road, without signs
  road part NAME NAME       take the road away; signs do not bring it back, only road join does
  history                   show the last 100 changes, and who made them
  events                    show the last 100 things that happened: connections, refusals, roads
  balance                   show what travelers carried into each village and out of it
  coins warn NUMBER         warn when so many more coins came out of a village than went in
  coins shut NUMBER         shut its roads then; 0 is never, for both
  serve                     run the service
`

// confirmWait is how long a command waits for the service to say that it works with the
// change.
const confirmWait = 5 * time.Second

const allKnown = "--all-known"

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
	words := map[string]int{"requests": 1, "approve": 2, "refuse": 2, "own": 2, "list": 1, "serve": 1, "history": 1, "events": 1, "invite": 3, "rekey": 2, "revoke": 2, "address": 3, "road": 4, "balance": 1, "coins": 3}
	all := len(args) == 3 && args[0] == "approve" && args[1] == allKnown && args[2] == "--yes"
	if !all && (len(args) == 0 || words[args[0]] != len(args)) {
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
	open := coordinator.OpenStore
	if args[0] == "serve" {
		open = coordinator.SetUp // the only one that makes and changes the tables
	}
	store, err := open(ctx, pool, env("STATE_DIRECTORY"))
	if err != nil {
		return err
	}
	switch args[0] {
	case "serve":
		return serve(ctx, store, env)
	case "list":
		return list(ctx, store, env("COORDINATOR_LISTEN"), out)
	case "history":
		return history(ctx, store, out)
	case "events":
		return events(ctx, store, out)
	case "requests":
		return requests(ctx, store, "", out)
	case "balance":
		return balance(ctx, store, out)
	}

	// All others change something. sudo says who called it.
	if user := env("SUDO_USER"); user != "" {
		store = store.As(coordinator.Actor{Name: "the server (" + user + ")"})
	}
	switch {
	case all:
		names, err := store.ApproveKnown(ctx)
		fmt.Fprintf(out, "Approved: %d %s\n", len(names), strings.Join(names, ", "))
		return err
	case args[0] == "approve" && args[1] == allKnown:
		if err := requests(ctx, store, "same_key", out); err != nil {
			return err
		}
		fmt.Fprintln(out, "\nThese come with the key from before the database was restored. If you have revoked one of\nthem or given it a new key since that backup, refuse it by its code first. Then: approve --all-known --yes")
		return nil
	case args[0] == "approve" || args[0] == "refuse":
		live, err := store.Decide(ctx, args[1], args[0] == "approve")
		if err != nil {
			return err
		}
		return confirmed(live, out)
	}
	var key string
	live, err := store.Confirm(ctx, confirmWait, func() (stamp string, err error) {
		switch args[0] {
		case "invite":
			key, stamp, err = store.Invite(ctx, args[1], args[2])
		case "rekey":
			key, stamp, err = store.Rekey(ctx, args[1])
		case "revoke":
			stamp, err = store.Revoke(ctx, args[1])
		case "own":
			stamp, err = store.SetOwn(ctx, args[1])
		case "address":
			stamp, err = store.SetAddress(ctx, args[1], args[2])
		case "coins":
			var n int64
			if n, err = strconv.ParseInt(args[2], 10, 64); err != nil {
				return "", fmt.Errorf("%q is not a number", args[2])
			}
			switch args[1] {
			case "warn":
				stamp, err = store.SetCoinLimits(ctx, &n, nil)
			case "shut":
				stamp, err = store.SetCoinLimits(ctx, nil, &n)
			default:
				err = fmt.Errorf("coins warn or coins shut, not %q", args[1])
			}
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
		// The one line is the body of the route, and can be put into a file for it.
		fmt.Fprintf(out, "The village joins with this key, and nobody has to approve it. The key is not shown again.\nSend it on a way that nobody else can read. An operator of the village gives it to the\nvillage's umbilical, POST /api/village/umbilical/coordinator/join:\n\n{\"address\":%q,\"key\":%q}\n\n",
			env("COORDINATOR_PUBLIC_URL"), key)
	}
	return confirmed(live, out)
}

func confirmed(live bool, out io.Writer) error {
	if live {
		fmt.Fprintln(out, "Done. The coordinator works with it now.")
		return nil
	}
	fmt.Fprintln(out, "It is stored, but the coordinator has not confirmed it. If it runs, an old key or road\nmay still work there: look at it, and restart it.")
	return errors.New("no answer from the running coordinator")
}

func serve(ctx context.Context, store *coordinator.Store, env func(string) string) error {
	address := env("COORDINATOR_LISTEN")
	if address == "" {
		return errors.New("COORDINATOR_LISTEN is not set")
	}
	server := coordinator.NewServer(store)
	if err := server.CalledAt(env("COORDINATOR_PUBLIC_URL")); err != nil {
		return fmt.Errorf("COORDINATOR_PUBLIC_URL: %w", err)
	}
	if origin := env("COORDINATOR_ADMIN_ORIGIN"); origin != "" { // the switch of the umbilical
		if err := server.EnableUmbilical(coordinator.UmbilicalSettings{Origin: origin, PublicURL: env("COORDINATOR_PUBLIC_URL"), MemoryURL: env("LLM_MEMORY_URL")}); err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	return server.Serve(ctx, listener)
}

// requests prints the villages that ask to join: all of them, or those of one kind.
func requests(ctx context.Context, store *coordinator.Store, known string, out io.Writer) error {
	list, notReady, err := store.Requests(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CODE\tVILLAGE\tADDRESS\tSINCE\tNOTE")
	for _, r := range list {
		if known == "" || r.Known == known {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Code, r.Name, r.Address, r.Since.Format(time.DateTime), r.Warning)
		}
	}
	if err := w.Flush(); err != nil || known != "" || notReady == 0 {
		return err
	}
	fmt.Fprintf(out, "\n%d more are not shown: they are not at their address, or cannot save, or were not looked at yet.\n", notReady)
	return nil
}

// history prints the oldest first, so that the last line is the last thing that was done.
func history(ctx context.Context, store *coordinator.Store, out io.Writer) error {
	entries, err := store.History(ctx, math.MaxInt64)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "WHEN\tWHO\tFROM\tWHAT\tABOUT")
	for _, e := range slices.Backward(entries) {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", e.At.Format(time.DateTime), e.Who, e.Address, e.Action, e.About)
	}
	return w.Flush()
}

// events prints the oldest first too. The service writes them once a minute, so the last
// ones can be missing.
func events(ctx context.Context, store *coordinator.Store, out io.Writer) error {
	list, _, err := store.Events(ctx, "", "")
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FIRST\tLAST\tTIMES\tWHAT\tVILLAGE\tWHY")
	for _, e := range slices.Backward(list) {
		who, why := e.Village, e.Message
		if e.Other != "" {
			who += " - " + e.Other
		}
		if e.Reason != "" {
			why = e.Reason + ": " + why
		}
		// A part of the reason can be from a village, and must not steer the terminal.
		why = strings.Map(func(r rune) rune {
			if unicode.IsPrint(r) {
				return r
			}
			return '?'
		}, why)
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n", e.At.Format(time.DateTime), e.LastAt.Format(time.DateTime), e.Times, e.What, who, why)
	}
	return w.Flush()
}

// balance prints what the neighbors of each village say. The service writes it once a minute.
func balance(ctx context.Context, store *coordinator.Store, out io.Writer) error {
	list, limits, err := store.Balances(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VILLAGE\tTOLD BY\tJOURNEYS\tCOINS IN\tCOINS OUT\tGOODS IN\tGOODS OUT\tNOTE")
	line := func(name, by string, f coordinator.Flow, note string) {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%s\n", name, by, f.Trips, f.CoinsIn, f.CoinsOut, f.GoodsIn, f.GoodsOut, note)
	}
	for _, b := range list {
		line(b.Name, "all", b.Flow, b.Warning)
		for _, t := range b.By {
			line("", t.Name, t.Flow, "")
		}
	}
	fmt.Fprintf(w, "\nThe last 30 days. Limits, 0 is never: warn at %d coins, shut the roads at %d.\n", limits.Warn, limits.Shut)
	return w.Flush()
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
		if v.RevokedAt != nil {
			key = "revoked"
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
		by := "by command"
		if r.BySigns {
			by = "by signs"
		}
		fmt.Fprintf(w, "%s - %s\t%s\n", names[r.A], names[r.B], by)
	}
	for _, p := range t.Parted {
		fmt.Fprintf(w, "%s - %s\ttaken away; signs do not bring it back\n", names[p.A], names[p.B])
	}
	fmt.Fprintln(w, "\nSIGN\tLEADS TO")
	for _, s := range t.Wishes {
		fmt.Fprintf(w, "%s\t%s\n", names[s.Village], names[s.LeadsTo])
	}
	return w.Flush()
}
