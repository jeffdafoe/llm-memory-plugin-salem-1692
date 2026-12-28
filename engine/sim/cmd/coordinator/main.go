// Command coordinator connects villages (LLM-1543): `coordinator serve` is the service,
// and the other commands change who is invited. Package coordinator says how it works.
//
// The commands run on the server, as the user of the service; the deploy installs
// `salem-coordinator`, which does that (roles/coordinator). The dashboard can do the same
// over the web, if it is switched on. Only the commands make its accounts, and they are the
// way in when it does not work.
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
  history                   show the last 100 changes and logins
  admin list                show the accounts of the dashboard
  admin add NAME            make an account, with a password and a secret for the codes
  admin reset NAME          make both new; the old ones and all sessions end at once
  admin remove NAME         take an account away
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
	words := map[string]int{"list": 1, "serve": 1, "history": 1, "invite": 3, "rekey": 2, "revoke": 2, "address": 3, "road": 4, "admin": 3}
	accounts := len(args) == 2 && args[0] == "admin" && args[1] == "list"
	if !accounts && (len(args) == 0 || words[args[0]] != len(args)) {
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
	switch {
	case args[0] == "serve":
		return serve(ctx, store, env)
	case args[0] == "list":
		return list(ctx, store, env("COORDINATOR_LISTEN"), out)
	case args[0] == "history":
		return history(ctx, store, out)
	case accounts:
		return listAccounts(ctx, store, out)
	}

	// All others change something. sudo says who called it.
	if user := env("SUDO_USER"); user != "" {
		store = store.As(coordinator.Actor{Name: "the server (" + user + ")"})
	}
	var key string
	var login coordinator.Login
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
		case "admin":
			switch args[1] {
			case "add":
				login, stamp, err = store.AddAccount(ctx, args[2])
			case "reset":
				login, stamp, err = store.ResetAccount(ctx, args[2])
			case "remove":
				stamp, err = store.RemoveAccount(ctx, args[2])
			default:
				err = fmt.Errorf("admin list, add, reset or remove, not %q", args[1])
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
	if login.Password != "" {
		showLogin(out, args[2], login, env("COORDINATOR_ADMIN_ORIGIN"))
	}
	if live {
		fmt.Fprintln(out, "Done. The coordinator works with it now.")
		return nil
	}
	fmt.Fprintln(out, "It is stored, but the coordinator has not confirmed it. If it runs, an old key, road\nor login may still work there: look at it, and restart it.")
	return errors.New("no answer from the running coordinator")
}

func showLogin(out io.Writer, name string, login coordinator.Login, origin string) {
	if origin == "" {
		fmt.Fprint(out, "The dashboard is switched off. The account is there when it is switched on.\n\n")
	}
	const label = "Salem%20coordinator"
	fmt.Fprintf(out, `Neither of these is shown again. Put the password into a password manager, and the
secret into an authenticator app (by time, 6 digits, 30 seconds).

name:      %s
password:  %s
secret:    %s
the same for a QR code:
otpauth://totp/%s:%s?secret=%s&issuer=%s

`, name, login.Password, login.CodeSecret, label, name, login.CodeSecret, label)
}

func serve(ctx context.Context, store *coordinator.Store, env func(string) string) error {
	address := env("COORDINATOR_LISTEN")
	if address == "" {
		return errors.New("COORDINATOR_LISTEN is not set")
	}
	server := coordinator.NewServer(store)
	if origin := env("COORDINATOR_ADMIN_ORIGIN"); origin != "" { // the switch of the dashboard
		if err := server.EnableDashboard(origin, env("COORDINATOR_PUBLIC_URL")); err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	return server.Serve(ctx, listener)
}

func listAccounts(ctx context.Context, store *coordinator.Store, out io.Writer) error {
	t, err := store.Load(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ACCOUNT\tLOGIN")
	for _, a := range t.Accounts {
		login := "possible"
		if a.PasswordHash == nil {
			login = "not until `admin reset`"
		}
		fmt.Fprintf(w, "%s\t%s\n", a.Name, login)
	}
	return w.Flush()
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
