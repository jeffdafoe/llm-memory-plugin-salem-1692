package coordinator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }

const (
	salemID   = "11111111-1111-4111-8111-111111111111"
	beverlyID = "22222222-2222-4222-8222-222222222222"
	lynnID    = "33333333-3333-4333-8333-333333333333"
)

func openStore(t *testing.T, dsn, dir string) *Store {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s, err := OpenStore(t.Context(), pool, dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return openStore(t, pgtest.Database(t), t.TempDir())
}

func invite(t *testing.T, s *Store, name string) (key string) {
	t.Helper()
	key, _, err := s.Invite(t.Context(), name, "https://"+strings.ToLower(name)+".example.com")
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func load(t *testing.T, s *Store) Tables {
	t.Helper()
	tables, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return tables
}

// validKeys is the names of the villages with a valid key.
func validKeys(t *testing.T, s *Store) string {
	t.Helper()
	var names []string
	for _, v := range load(t, s).Villages {
		if v.KeyHash != nil {
			names = append(names, v.Name)
		}
	}
	return strings.Join(names, " ")
}

func TestCommandsRefuse(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	invite(t, s, "Beverly")
	invite(t, s, "Lynn")
	if _, err := s.JoinRoad(t.Context(), "beverly", "Salem"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Revoke(t.Context(), "Lynn"); err != nil { // whose name stays taken
		t.Fatal(err)
	}
	before := load(t, s)
	for what, f := range map[string]func() (string, error){
		"a name twice": func() (string, error) { _, _, err := s.Invite(t.Context(), "SAlem", "https://a.b"); return "", err },
		"a name that looks the same": func() (string, error) {
			_, _, err := s.Invite(t.Context(), "Bev-er'Ly", "https://a.b")
			if err == nil || !strings.Contains(err.Error(), "Beverly") {
				t.Errorf("it does not say who has the name: %v", err)
			}
			return "", err
		},
		"a bad name": func() (string, error) {
			_, _, err := s.Invite(t.Context(), "Isle of Wight", "https://a.b")
			return "", err
		},
		"http":                 func() (string, error) { _, _, err := s.Invite(t.Context(), "Rowley", "http://a.b"); return "", err },
		"a path":               func() (string, error) { return s.SetAddress(t.Context(), "Salem", "https://a.b/c") },
		"a login":              func() (string, error) { return s.SetAddress(t.Context(), "Salem", "https://me@a.b") },
		"a query":              func() (string, error) { return s.SetAddress(t.Context(), "Salem", "https://a.b?c") },
		"a revoked one's name": func() (string, error) { _, _, err := s.Invite(t.Context(), "L-ynn", "https://a.b"); return "", err },
		"nobody's key":         func() (string, error) { _, _, err := s.Rekey(t.Context(), "Rowley"); return "", err },
		"nobody's end":         func() (string, error) { return s.Revoke(t.Context(), "Rowley") },
		"a road to nobody":     func() (string, error) { return s.JoinRoad(t.Context(), "Salem", "Rowley") },
		"a road to itself":     func() (string, error) { return s.JoinRoad(t.Context(), "Salem", "salem") },
		"a road twice":         func() (string, error) { return s.JoinRoad(t.Context(), "Salem", "Beverly") },
		"a road that is not":   func() (string, error) { return s.PartRoad(t.Context(), "Lynn", "Beverly") },
	} {
		if _, err := f(); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	if after := load(t, s); after.Stamp != before.Stamp || len(after.Villages) != 3 || len(after.Roads) != 1 {
		t.Errorf("a refused command changed something: %+v", after)
	}
	if got, err := parseAddress(" https://Village.Example.com:8443/ "); err != nil || got != "https://village.example.com:8443" {
		t.Error(got, err)
	}
}

func TestTheDatabaseDoesNotHaveTheKey(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	key := invite(t, s, "Salem")
	hash, err := wire.HashKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := load(t, s).Village("salem"); string(v.KeyHash) != string(hash) {
		t.Error("the hash is not the one of the key")
	}
	var all string
	if err := s.pool.QueryRow(t.Context(), `SELECT string_agg(v::text, ' ') FROM village v`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(all, key) {
		t.Error("the key is in the database")
	}
	if _, err := wire.HashKey(key + "0"); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("a key of a wrong shape: %v", err)
	}
}

// Rows R1, R2, R3, R5 and D11 of the walk tables: how the database and the stamp file can
// come apart.
func TestARestoredDatabaseHasNoValidKeys(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		apart func(t *testing.T, s *Store)
		valid string
	}{
		"nothing happened": {func(*testing.T, *Store) {}, "Beverly Salem"},
		"R1 a backup from before a revocation": {func(t *testing.T, s *Store) {
			restoreFromBefore(t, s, func() {
				if _, err := s.Revoke(t.Context(), "Beverly"); err != nil {
					t.Fatal(err)
				}
			})
		}, ""},
		"R1 a backup from before the first connection": {func(t *testing.T, s *Store) {
			restoreFromBefore(t, s, func() {
				v, _ := load(t, s).Village("Beverly")
				if err := s.tieID(t.Context(), v, beverlyID); err != nil {
					t.Fatal(err)
				}
			})
		}, ""},
		"a backup from before a new password": {func(t *testing.T, s *Store) {
			restoreFromBefore(t, s, func() {
				if _, _, err := s.ResetAccount(t.Context(), "jeff"); err != nil {
					t.Fatal(err)
				}
			})
		}, ""},
		"a backup from before an account was removed": {func(t *testing.T, s *Store) {
			restoreFromBefore(t, s, func() {
				if _, err := s.RemoveAccount(t.Context(), "jeff"); err != nil {
					t.Fatal(err)
				}
			})
		}, ""},
		"R2 the file is missing": {func(t *testing.T, s *Store) {
			if err := os.Remove(filepath.Join(s.stateDir, stampFileName)); err != nil {
				t.Fatal(err)
			}
		}, ""},
		"D11 a command died before its commit": {func(t *testing.T, s *Store) {
			if err := writeStamp(s.stateDir, wire.Random(16)); err != nil {
				t.Fatal(err)
			}
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStore(t)
			invite(t, s, "Salem")
			old := invite(t, s, "Beverly")
			if _, _, err := s.AddAccount(t.Context(), "jeff"); err != nil {
				t.Fatal(err)
			}
			tc.apart(t, s)
			if got := validKeys(t, s); got != tc.valid {
				t.Fatalf("valid keys: %q, want %q", got, tc.valid)
			}
			if a := load(t, s).Accounts[0]; (a.PasswordHash == nil) != (tc.valid == "") || (a.CodeSecret == nil) != (tc.valid == "") {
				t.Errorf("the account has a login: %v, a secret for codes: %v", a.PasswordHash != nil, a.CodeSecret != nil)
			}
			// Later changes do not make an old key valid again.
			for range 3 {
				if _, _, err := s.Rekey(t.Context(), "Salem"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.valid == "" && validKeys(t, s) != "Salem" {
				t.Errorf("valid keys after a new one for Salem: %q", validKeys(t, s))
			}
			hash, _ := wire.HashKey(old)
			if v, _ := load(t, s).Village("Beverly"); tc.valid == "" && string(v.KeyHash) == string(hash) {
				t.Error("the old key is valid")
			}
		})
	}
}

// restoreFromBefore makes a backup, calls change, and puts the backup back.
func restoreFromBefore(t *testing.T, s *Store, change func()) {
	t.Helper()
	exec := func(sql string) {
		if _, err := s.pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE backup_account AS TABLE admin_account; CREATE TABLE backup_village AS TABLE village; CREATE TABLE backup_road AS TABLE road; CREATE TABLE backup_state AS TABLE state`)
	change()
	exec(`DELETE FROM admin_account; INSERT INTO admin_account OVERRIDING SYSTEM VALUE SELECT * FROM backup_account;
		DELETE FROM road; DELETE FROM village; DELETE FROM state;
		INSERT INTO village OVERRIDING SYSTEM VALUE SELECT * FROM backup_village;
		INSERT INTO road OVERRIDING SYSTEM VALUE SELECT * FROM backup_road;
		INSERT INTO state SELECT * FROM backup_state;`)
}

// goneAfterTheFile is a context that ends at the moment when the stamp file is new. pgx
// asks it before each statement.
type goneAfterTheFile struct {
	context.Context
	dir, before string
}

func (c *goneAfterTheFile) Done() <-chan struct{} {
	done := make(chan struct{})
	if stamp, _ := readStamp(c.dir); stamp != c.before {
		close(done)
	}
	return done
}

func (c *goneAfterTheFile) Err() error {
	select {
	case <-c.Done():
		return context.Canceled
	default:
		return nil
	}
}

// Whoever asks for a change may go away at any moment, for example a browser or a village
// at its first connection. The worst moment is between the stamp file and the commit: a
// commit that is not sent then makes all keys invalid.
func TestACallerWhoGoesAwayDoesNotBreakAChange(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	before := load(t, s).Stamp
	stamp, err := s.SetAddress(&goneAfterTheFile{t.Context(), s.stateDir, before}, "Salem", "https://new.example.com")
	if err != nil {
		t.Fatal(err)
	}
	after := load(t, s)
	if v, _ := after.Village("Salem"); after.Stamp != stamp || v.KeyHash == nil || v.Address != "https://new.example.com" {
		t.Errorf("the change is not whole: %+v", after)
	}
	// And a little earlier, before the file: nothing is changed.
	ctx, goAway := context.WithCancel(t.Context())
	if _, err := s.change(ctx, "test", func(tx pgx.Tx) (string, error) {
		_, err := tx.Exec(ctx, `UPDATE village SET key_hash = NULL`)
		goAway()
		return "", err
	}); err == nil {
		t.Error("a change by somebody who is gone")
	}
	if after := load(t, s); after.Stamp != stamp || stamp == before || validKeys(t, s) != "Salem" {
		t.Errorf("the change is not nothing: %+v", after)
	}
}

// A wrong setting or a directory that cannot be read is no restored backup.
func TestATroubledStateDirectoryChangesNothing(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	for _, dir := range []string{"", filepath.Join(s.stateDir, "missing"), filepath.Join(s.stateDir, stampFileName)} {
		if _, err := OpenStore(t.Context(), s.pool, dir); err == nil {
			t.Errorf("opened with the state directory %q", dir)
		}
	}
	right := s.stateDir
	unreadable := t.TempDir()
	if err := os.Mkdir(filepath.Join(unreadable, stampFileName), 0o700); err != nil { // a directory in place of the file
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(right, "gone"), unreadable} {
		s.stateDir = dir
		if _, err := s.Load(t.Context()); err == nil {
			t.Errorf("loaded with the state directory %q", dir)
		}
		if _, err := s.Revoke(t.Context(), "Salem"); err == nil {
			t.Errorf("changed with the state directory %q", dir)
		}
	}
	s.stateDir = right
	if got := validKeys(t, s); got != "Salem" {
		t.Errorf("valid keys: %q", got)
	}
}

// Rows O11 and O12: changes and reads at once, from two programs.
func TestCommandsAtOnce(t *testing.T) {
	t.Parallel()
	dsn, dir := pgtest.Database(t), t.TempDir()
	a, b := openStore(t, dsn, dir), openStore(t, dsn, dir)
	var wg sync.WaitGroup
	for i := range 20 {
		s := []*Store{a, b}[i%2]
		wg.Go(func() {
			name := "Village " + strings.Repeat("x", i+1)
			if _, _, err := s.Invite(t.Context(), name, fmt.Sprintf("https://v%d.example.com", i)); err != nil {
				t.Error(err)
			}
			if _, err := s.Load(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := len(strings.Split(validKeys(t, a), "Village")) - 1; got != 20 {
		t.Errorf("%d valid keys, want 20", got)
	}
}

func TestTheFirstConnectionTiesTheID(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	invite(t, s, "Beverly")
	tables := load(t, s)
	salem, _ := tables.Village("Salem")
	beverly, _ := tables.Village("Beverly")
	for _, tc := range []struct {
		v    VillageRow
		id   string
		want error
	}{
		{salem, salemID, nil},
		{salem, salemID, nil}, // again: the coordinator died before the connection was made
		{salem, lynnID, errIDTaken},
		{beverly, salemID, errIDTaken},
		{VillageRow{Row: beverly.Row, KeyHash: []byte("old")}, beverlyID, errKeyGone},
		{beverly, beverlyID, nil},
	} {
		if err := s.tieID(t.Context(), tc.v, tc.id); err != tc.want {
			t.Errorf("%s to %s: %v, want %v", tc.v.Name, tc.id, err, tc.want)
		}
	}
	if got := validKeys(t, s); got != "Beverly Salem" {
		t.Errorf("valid keys: %q", got)
	}
}

// A command says whether the running service has the change.
func TestACommandIsConfirmed(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	inviteLynn := func() (string, error) {
		_, stamp, err := s.Invite(t.Context(), "Lynn", "https://lynn.example.com")
		return stamp, err
	}
	if live, err := s.Confirm(t.Context(), 100*time.Millisecond, inviteLynn); err != nil || live {
		t.Errorf("without a service: %v, %v", live, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var revoked atomic.Bool // the last refresh had no key of Lynn
	go func() {
		defer close(done)
		s.watch(ctx, func(ctx context.Context) (string, error) {
			tables, err := s.Load(ctx)
			v, _ := tables.Village("Lynn")
			revoked.Store(v.KeyHash == nil)
			return tables.Stamp, err
		})
	}()
	defer func() { cancel(); <-done }()
	// The first one waits until the service listens.
	for _, change := range []func() (string, error){
		func() (string, error) { _, stamp, err := s.Rekey(t.Context(), "Lynn"); return stamp, err },
		func() (string, error) { return s.Revoke(t.Context(), "Lynn") },
	} {
		if live, err := s.Confirm(t.Context(), patience, change); err != nil || !live {
			t.Fatalf("with a service: %v, %v", live, err)
		}
	}
	if !revoked.Load() {
		t.Error("it was confirmed before the service had read it")
	}
}
