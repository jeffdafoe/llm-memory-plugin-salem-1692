package coordinator

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// store.go — the coordinator's own database: the villages and the roads between them.
// The service and the commands on the server are two programs that both use it.

// schema makes the tables. It is here and not in migrations/, because the deploy runs
// those files on the village's database. Only SetUp runs it, and only when this text is not
// the one that made the tables. So it may be run again on tables of any older or newer version.
//
// The first statement is also a lock, which has to be the first one: each change of the
// coordinator locks state before all else (Store.locked). In any other order a change and this
// can wait for each other for ever, and PostgreSQL then ends one of them.
const schema = `
ALTER TABLE IF EXISTS state ADD COLUMN IF NOT EXISTS tables text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS village (
	id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name       text NOT NULL,
	name_key   text NOT NULL UNIQUE, -- villagename.Key
	address    text NOT NULL,
	key_hash   bytea UNIQUE,         -- NULL: no valid key
	village_id uuid UNIQUE,          -- NULL until its first connection
	invited_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS road (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	a  bigint NOT NULL REFERENCES village (id),
	b  bigint NOT NULL REFERENCES village (id),
	CHECK (a < b),
	UNIQUE (a, b)
);
CREATE TABLE IF NOT EXISTS state (
	only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
	stamp    text NOT NULL,
	tables   text NOT NULL DEFAULT '' -- schemaMark of the schema that made the tables
);
CREATE TABLE IF NOT EXISTS last_run ( -- of the engine of a village, see restored.go
	village bigint PRIMARY KEY REFERENCES village (id),
	run     text NOT NULL,
	save    bigint NOT NULL,
	seen    timestamptz NOT NULL,
	hold    timestamptz NOT NULL
);
INSERT INTO state (stamp) VALUES ('') ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS history ( -- what was done, by whom
	id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	at      timestamptz NOT NULL DEFAULT now(),
	who     text NOT NULL,
	address text NOT NULL, -- of who did it over the umbilical, "" for a command
	action  text NOT NULL,
	about   text NOT NULL
);
CREATE INDEX IF NOT EXISTS history_at ON history (at);` + diarySchema + wishSchema + mapSchema + joinSchema + balanceSchema

// schemaMark says which schema this program has. It is in the database when the tables are
// made, in the same transaction, so a setup that was cut off leaves no mark.
var schemaMark = fmt.Sprintf("%x", sha256.Sum256([]byte(schema)))

// setupLock is the number of the lock in PostgreSQL that a setup has. Any fixed number does.
const setupLock = 1543

// The channels of PostgreSQL's NOTIFY. A command says "changed", and the service answers
// "applied" when it works with the change. Both carry the stamp of the change.
const (
	changedChannel = "coordinator_changed"
	appliedChannel = "coordinator_applied"
)

// Store is the database and the stamp file beside it.
type Store struct {
	pool     *pgxpool.Pool
	stateDir string
	by       Actor // who makes the changes, for the history

	afterStampFile func() // nil, but for a test
}

// VillageRow is one invited village.
type VillageRow struct {
	Row       int64
	Name      string
	Address   string
	KeyHash   []byte // nil: no valid key
	VillageID string // "" until its first connection
	// KeyBefore is the last key that ended: it was revoked or replaced, or the database was
	// restored. Whoever comes with it is told so, or can ask again (requests.go).
	KeyBefore []byte
	RevokedAt *time.Time // nil: not revoked
	// Own is the village on the coordinator's own server.
	Own bool
	LastRun
}

// RoadRow joins two villages. A road that is parted and joined again has another Row.
type RoadRow struct {
	Row, A, B int64
	BySigns   bool // it ends when one of the two signs goes (wishes.go)
}

// Tables is all that the database has.
type Tables struct {
	Stamp    string
	Villages []VillageRow
	Roads    []RoadRow
	Wishes   []WishRow
	Parted   []PairRow
	Declined [][]byte // the hashes of the keys that were refused
	// CodeSecret is what the codes of the requests are made with.
	CodeSecret string
	CoinLimits CoinLimits // see balance.go
}

// RefusedError is a change that the rules do not allow. Its text is for the person who
// asked for it. Any other error is a fault, and its text is for the log.
type RefusedError struct{ message string }

func (e *RefusedError) Error() string { return e.message }

func refused(format string, args ...any) error {
	return &RefusedError{fmt.Sprintf(format, args...)}
}

// Village finds a village by its name.
func (t Tables) Village(name string) (VillageRow, bool) {
	for _, v := range t.Villages {
		if villagename.Key(v.Name) == villagename.Key(name) {
			return v, true
		}
	}
	return VillageRow{}, false
}

// SetUp makes the tables, or brings them to the version of this program, and opens the store.
// Only the service does this. A statement that makes an index or a column locks its table also
// when there is nothing to make, so on tables that are right already it runs none.
func SetUp(ctx context.Context, pool *pgxpool.Pool, stateDir string) (*Store, error) {
	return openWith(ctx, pool, stateDir, func(tx pgx.Tx) error {
		// Two programs that start at once must not both make the tables. PostgreSQL gives
		// this lock back at the end of the transaction.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, setupLock); err != nil {
			return err
		}
		if right, err := tablesAreRight(ctx, tx); err != nil || right {
			return err
		}
		if _, err := tx.Exec(ctx, schema); err != nil {
			return fmt.Errorf("make the coordinator's tables: %w", err)
		}
		_, err := tx.Exec(ctx, `UPDATE state SET tables = $1, code_secret = CASE code_secret WHEN '' THEN $2 ELSE code_secret END`, schemaMark, wire.Random(32))
		return err
	})
}

// OpenStore opens the store on the tables that SetUp has made. It is for the commands, which
// run beside the service: it only reads, and is refused when the tables are not right. A command
// that is on its way can meet a later setup, so schema may only add what an older program can
// live with, for example a column with a default.
func OpenStore(ctx context.Context, pool *pgxpool.Pool, stateDir string) (*Store, error) {
	return openWith(ctx, pool, stateDir, func(tx pgx.Tx) error {
		// "shared": commands do not wait for each other here, only for a setup.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, setupLock); err != nil {
			return err
		}
		right, err := tablesAreRight(ctx, tx)
		if err == nil && !right {
			err = refused("the coordinator's tables are not there yet, or are from another version of this program. The service makes them when it starts: systemctl restart salem-coordinator")
		}
		return err
	})
}

func openWith(ctx context.Context, pool *pgxpool.Pool, stateDir string, prepare func(pgx.Tx) error) (*Store, error) {
	if err := checkStateDir(stateDir); err != nil {
		return nil, err
	}
	if err := pgx.BeginFunc(ctx, pool, prepare); err != nil {
		return nil, fmt.Errorf("open the coordinator's database: %w", err)
	}
	return &Store{pool: pool, stateDir: stateDir, by: Actor{Name: "the server"}}, nil
}

// tablesAreRight reports whether the schema of this program made the tables.
func tablesAreRight(ctx context.Context, tx pgx.Tx) (right bool, err error) {
	if err := tx.QueryRow(ctx, `SELECT to_regclass('state') IS NOT NULL`).Scan(&right); err != nil || !right {
		return false, err
	}
	// As JSON, because the column is not there in an older version. A statement that names it
	// would fail then.
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM state WHERE to_jsonb(state) ->> 'tables' = $1)`, schemaMark).Scan(&right)
	return right, err
}

// locked runs fn in a transaction that has the lock on the stamp, so that nobody sees the
// file and the database in the middle of a change. If the stamps differ, it first makes
// all keys invalid, in a transaction of its own that stays also when fn fails.
func (s *Store) locked(ctx context.Context, fn func(tx pgx.Tx, stamp string) error) error {
	differs := false
	check := func(tx pgx.Tx) (string, error) {
		var stamp string
		if err := tx.QueryRow(ctx, `SELECT stamp FROM state FOR UPDATE`).Scan(&stamp); err != nil {
			return "", err
		}
		inFile, err := readStamp(s.stateDir)
		differs = err == nil && (stamp == "" || stamp != inFile)
		return stamp, err
	}
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		stamp, err := check(tx)
		if err != nil || differs {
			return err
		}
		return fn(tx, stamp)
	})
	if err != nil || !differs {
		return err
	}
	err = s.transaction(ctx, func(tx pgx.Tx) error {
		// Another program may have done it since.
		if _, err := check(tx); err != nil || !differs {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE village SET key_before = key_hash, key_hash = NULL WHERE key_hash IS NOT NULL`)
		if err != nil {
			return err
		}
		// The saves of the villages that the database knows are old too, so it could not tell a
		// village that was restored together with it (restored.go).
		if _, err := tx.Exec(ctx, `INSERT INTO last_run (village, run, save, seen, hold)
			SELECT id, '', 0, 'epoch', now() + make_interval(secs => $1) FROM village
			ON CONFLICT (village) DO UPDATE SET hold = greatest(last_run.hold, EXCLUDED.hold)`, wire.RestoreWait.Seconds()); err != nil {
			return err
		}
		if n := tag.RowsAffected(); n > 0 {
			log.Printf("coordinator: THE DATABASE IS NOT THE ONE OF THE LAST CHANGE (a restored backup?). The keys of %d villages are invalid now. Look at the villages and roads with `list`. Villages that ask again by themselves are in `requests`, and `approve --all-known` lets them in. All others need a new key by `rekey`", n)
		}
		_, err = s.newStamp(ctx, tx)
		return err
	})
	if err != nil {
		return err
	}
	return s.locked(ctx, fn)
}

// finishWait is how long a commit or a rollback may take. After a commit that took longer it
// is not known if it was done. The stamps tell it at the next look.
const finishWait = time.Minute

// transaction runs fn in a transaction. The commit goes on when ctx ends: a caller who goes
// away between the stamp file and the commit would make all keys invalid otherwise, and the
// context of a web request ends when its browser is closed.
//
// A program that stops waits for this, because pgxpool.Pool.Close does.
func (s *Store) transaction(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	finish := func(f func(context.Context) error) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishWait)
		defer cancel()
		return f(ctx)
	}
	defer func() { _ = finish(tx.Rollback) }() // does nothing after a commit
	if err := fn(tx); err != nil {
		return err
	}
	return finish(tx.Commit)
}

// newStamp is the last step of each change, before the commit. Nothing that can fail may
// come between the two.
func (s *Store) newStamp(ctx context.Context, tx pgx.Tx) (string, error) {
	stamp := wire.Random(16)
	if _, err := tx.Exec(ctx, `UPDATE state SET stamp = $1`, stamp); err != nil {
		return "", err
	}
	// PostgreSQL sends a notification at the commit, and not if the transaction fails.
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, changedChannel, stamp); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil { // the last moment at which the caller can take it back
		return "", err
	}
	if err := writeStamp(s.stateDir, stamp); err != nil {
		return "", err
	}
	if s.afterStampFile != nil {
		s.afterStampFile()
	}
	return stamp, nil
}

// change runs fn and gives the database a new stamp, which it returns. fn says what it
// changed, for the history. With action "" there is no entry.
func (s *Store) change(ctx context.Context, action string, fn func(tx pgx.Tx) (about string, err error)) (string, error) {
	var stamp string
	err := s.locked(ctx, func(tx pgx.Tx, _ string) error {
		about, err := fn(tx)
		if err != nil {
			return err
		}
		if action != "" {
			if err := s.by.record(ctx, tx, action, about); err != nil {
				return err
			}
		}
		stamp, err = s.newStamp(ctx, tx)
		return err
	})
	return stamp, err
}

// Load reads everything.
func (s *Store) Load(ctx context.Context) (Tables, error) {
	var t Tables
	err := s.locked(ctx, func(tx pgx.Tx, stamp string) error {
		t = Tables{Stamp: stamp}
		if err := tx.QueryRow(ctx, `SELECT code_secret, coins_warn, coins_shut FROM state`).Scan(&t.CodeSecret, &t.CoinLimits.Warn, &t.CoinLimits.Shut); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, name, address, key_hash, coalesce(village_id::text, ''), key_before, revoked_at, own,
			coalesce(run, ''), coalesce(save, 0), coalesce(seen, 'epoch'), coalesce(hold, 'epoch')
			FROM village LEFT JOIN last_run ON village = village.id ORDER BY lower(name)`)
		if err != nil {
			return err
		}
		if t.Villages, err = pgx.CollectRows(rows, pgx.RowToStructByPos[VillageRow]); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT id, a, b, by_signs FROM road ORDER BY id`); err != nil {
			return err
		}
		if t.Roads, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RoadRow]); err != nil {
			return err
		}
		if err := t.loadDeclined(ctx, tx); err != nil {
			return err
		}
		return t.loadWishes(ctx, tx)
	})
	return t, err
}

// Invite makes a village and returns its key, which nobody can read again, and the stamp
// of the change.
func (s *Store) Invite(ctx context.Context, name, address string) (key, stamp string, err error) {
	if name, err = villagename.Parse(name); err != nil {
		return "", "", refused("%v", err)
	}
	if address, err = parseAddress(address); err != nil {
		return "", "", err
	}
	key = wire.NewKey()
	hash, err := wire.HashKey(key)
	if err != nil {
		return "", "", err
	}
	stamp, err = s.change(ctx, "invite", func(tx pgx.Tx) (string, error) {
		var taken string
		err := tx.QueryRow(ctx, `SELECT name FROM village WHERE name_key = $1`, villagename.Key(name)).Scan(&taken)
		if err == nil {
			return "", refused("the village %s has this name already, or one with the same letters. A new key for it is `rekey`", taken)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		_, err = tx.Exec(ctx, `INSERT INTO village (name, name_key, address, key_hash) VALUES ($1, $2, $3, $4)`, name, villagename.Key(name), address, hash)
		return name + ", " + address, err
	})
	return key, stamp, err
}

// Rekey gives a village a new key. The old one ends.
func (s *Store) Rekey(ctx context.Context, name string) (key, stamp string, err error) {
	key = wire.NewKey()
	hash, err := wire.HashKey(key)
	if err != nil {
		return "", "", err
	}
	stamp, err = s.update(ctx, "rekey", name, `UPDATE village SET key_before = coalesce(key_hash, key_before), key_hash = $2, revoked_at = NULL WHERE name_key = $1 RETURNING name`, hash)
	return key, stamp, err
}

// Revoke ends the key of a village. Its roads stay, and are impassable. Its map goes: we
// have no more business with this village, and if it comes back it sends a new one.
func (s *Store) Revoke(ctx context.Context, name string) (string, error) {
	return s.change(ctx, "revoke", func(tx pgx.Tx) (about string, err error) {
		var row int64
		err = tx.QueryRow(ctx, `UPDATE village SET key_before = coalesce(key_hash, key_before), key_hash = NULL, revoked_at = now() WHERE name_key = $1 RETURNING id, name`, villagename.Key(name)).Scan(&row, &about)
		if err != nil {
			return "", noVillage(err, name)
		}
		// A statement of its own, after the UPDATE has the lock on the village: see storeMap.
		_, err = tx.Exec(ctx, `DELETE FROM village_map WHERE village = $1`, row)
		return about, err
	})
}

// noVillage makes the answer for a person out of "no rows".
func noVillage(err error, name string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return refused("there is no village called %q", name)
	}
	return err
}

// SetAddress is for a village that moved to another host name.
func (s *Store) SetAddress(ctx context.Context, name, address string) (string, error) {
	address, err := parseAddress(address)
	if err != nil {
		return "", err
	}
	return s.update(ctx, "address", name, `UPDATE village SET address = $2 WHERE name_key = $1 RETURNING name || ', ' || address`, address)
}

// update changes one village. The statement returns what the history shows.
func (s *Store) update(ctx context.Context, action, name, sql string, args ...any) (string, error) {
	return s.change(ctx, action, func(tx pgx.Tx) (about string, err error) {
		err = tx.QueryRow(ctx, sql, append([]any{villagename.Key(name)}, args...)...).Scan(&about)
		return about, noVillage(err, name)
	})
}

// JoinRoad joins two villages by a road, which needs no signs.
func (s *Store) JoinRoad(ctx context.Context, a, b string) (string, error) {
	return s.road(ctx, "join a road", a, b, func(tx pgx.Tx, p PairRow) error {
		if _, err := tx.Exec(ctx, `DELETE FROM parted WHERE a = $1 AND b = $2`, p.A, p.B); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO road (a, b) VALUES ($1, $2) ON CONFLICT DO NOTHING`, p.A, p.B)
		if err == nil && tag.RowsAffected() == 0 {
			err = refused("they have a road already")
		}
		return err
	})
}

// PartRoad takes the road between two villages away. Signs do not bring it back, only
// JoinRoad does. It also keeps a road from coming that only one of the two has a sign for.
func (s *Store) PartRoad(ctx context.Context, a, b string) (string, error) {
	return s.road(ctx, "part a road", a, b, func(tx pgx.Tx, p PairRow) error {
		tag, err := tx.Exec(ctx, `DELETE FROM road WHERE a = $1 AND b = $2`, p.A, p.B)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var wanted bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM wish WHERE village IN ($1, $2) AND leads_to IN ($1, $2))`, p.A, p.B).Scan(&wanted); err != nil {
				return err
			}
			if !wanted {
				return refused("they have no road")
			}
		}
		tag, err = tx.Exec(ctx, `INSERT INTO parted (a, b) VALUES ($1, $2) ON CONFLICT DO NOTHING`, p.A, p.B)
		if err == nil && tag.RowsAffected() == 0 {
			err = refused("their road is taken away already, and their signs do not bring it back")
		}
		return err
	})
}

func (s *Store) road(ctx context.Context, action, a, b string, do func(pgx.Tx, PairRow) error) (string, error) {
	return s.change(ctx, action, func(tx pgx.Tx) (string, error) {
		var rows [2]int64
		var names [2]string
		for i, name := range []string{a, b} {
			err := tx.QueryRow(ctx, `SELECT id, name FROM village WHERE name_key = $1`, villagename.Key(name)).Scan(&rows[i], &names[i])
			if errors.Is(err, pgx.ErrNoRows) {
				return "", refused("there is no village called %q", name)
			}
			if err != nil {
				return "", err
			}
		}
		if rows[0] == rows[1] {
			return "", refused("a road joins two villages")
		}
		if err := do(tx, pairOf(rows[0], rows[1])); err != nil {
			return "", err
		}
		return names[0] + " - " + names[1], settleSigns(ctx, tx, s.by)
	})
}

var (
	errIDTaken = errors.New("the id belongs to another invitation, or the invitation to another id")
	errKeyGone = errors.New("the key is not valid any more")
)

// tieID ties an invitation to the id of the village that uses it first.
func (s *Store) tieID(ctx context.Context, v VillageRow, id string) error {
	_, err := s.change(ctx, "", func(tx pgx.Tx) (string, error) {
		var now string
		err := tx.QueryRow(ctx, `SELECT coalesce(village_id::text, '') FROM village WHERE id = $1 AND key_hash = $2`, v.Row, v.KeyHash).Scan(&now)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return "", errKeyGone
		case err != nil:
			return "", err
		case now != "" && now != id:
			return "", errIDTaken
		}
		_, err = tx.Exec(ctx, `UPDATE village SET village_id = $2 WHERE id = $1`, v.Row, id)
		if isUnique(err) {
			return "", errIDTaken
		}
		return "", err
	})
	return err
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// addressShape is https, a host and perhaps a port. The browsers of players will go
// there, so nothing else may be in it.
var addressShape = regexp.MustCompile(`^https://[a-z0-9-]+(?:\.[a-z0-9-]+)*(?::[0-9]{1,5})?$`)

func parseAddress(raw string) (string, error) {
	address := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), "/")
	if len(address) > 300 || !addressShape.MatchString(address) { // a host name has at most 253
		return "", refused("the address of a village is like https://village.example.com, got %q", raw)
	}
	return address, nil
}

// watch calls refresh at the start and after each change, one call at a time, until ctx
// ends. It listens before it reads, so no change falls between the two. When it loses the
// database it tries again each second, and reads everything again: a notification from
// the time in between is lost.
func (s *Store) watch(ctx context.Context, refresh func(context.Context) (string, error)) {
	for ctx.Err() == nil {
		err := s.watchOnce(ctx, refresh)
		if ctx.Err() != nil {
			return
		}
		log.Printf("coordinator: reading the villages again in a second: %v", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (s *Store) watchOnce(ctx context.Context, refresh func(context.Context) (string, error)) error {
	// A connection of its own: LISTEN belongs to a connection, and this one waits for ever.
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, `LISTEN `+changedChannel); err != nil {
		return err
	}
	change := ""
	for {
		stamp, err := refresh(ctx)
		if err != nil {
			return err
		}
		if change == "" {
			change = stamp
		}
		if _, err := conn.Exec(ctx, `SELECT pg_notify($1, $2)`, appliedChannel, change); err != nil {
			return err
		}
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		change = n.Payload
	}
}

// Confirm runs a change, and then waits until the running service works with it. It
// returns false when the service does not say so in time: it may not be running.
func (s *Store) Confirm(ctx context.Context, wait time.Duration, change func() (string, error)) (bool, error) {
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return false, err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, `LISTEN `+appliedChannel); err != nil {
		return false, err
	}
	stamp, err := change()
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return false, nil
		}
		if n.Payload == stamp {
			return true, nil
		}
	}
}
