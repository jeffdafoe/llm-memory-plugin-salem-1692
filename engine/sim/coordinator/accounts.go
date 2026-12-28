package coordinator

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// accounts.go — who may use the dashboard (dashboard.go), and the history of what was done.
//
// Accounts are made by a command on the server only. The command also makes the password,
// so it is always long and random: nobody can guess it, not even with the database in hand.
// That is why passwordRounds is low, and why there is no lock after wrong passwords. If a
// person may choose a password one day, both must change.
//
// A new account, a new password and a removed account go through Store.change, as a new key
// does. So a restored backup does not bring an old password back. A login must not go through
// it: a crash there would make the keys of all villages invalid.

// AccountRow is one account.
type AccountRow struct {
	Row          int64
	Name         string
	PasswordHash []byte // see hashPassword. nil: no login, until `admin reset`
	CodeSecret   []byte
}

// Login is what the owner of an account gets, once.
type Login struct {
	Password string
	// CodeSecret is for the authenticator app, in the form in which it is typed in.
	CodeSecret string
}

const (
	saltSize = 16
	// passwordRounds makes a hash take about a millisecond. More would only help a password
	// that can be guessed, and would let strangers keep the server busy with logins.
	passwordRounds = 10_000
)

// hashPassword returns the salt and the hash behind it.
func hashPassword(password string, salt []byte) []byte {
	hash, err := pbkdf2.Key(sha256.New, password, salt, passwordRounds, sha256.Size)
	if err != nil {
		panic(err) // only for sizes that are not allowed
	}
	return slices.Concat(salt, hash)
}

// passwordIs compares a password with what is stored. It takes as long for an account that
// does not exist or has no password (nil), so the time does not tell which names there are.
func passwordIs(stored []byte, password string) bool {
	salt := make([]byte, saltSize)
	copy(salt, stored)
	return subtle.ConstantTimeCompare(stored, hashPassword(password, salt)) == 1
}

var accountShape = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// The apps want base32 without the "=" at the end.
var codeSecretText = base32.StdEncoding.WithPadding(base32.NoPadding)

// newLogin makes a password and a secret, and what the database stores of them.
func newLogin() (login Login, passwordHash, codeSecret []byte) {
	codeSecret, salt := make([]byte, sha1.Size), make([]byte, saltSize)
	_, _ = rand.Read(codeSecret) // never fails, see wire.Random
	_, _ = rand.Read(salt)
	login = Login{Password: rand.Text(), CodeSecret: codeSecretText.EncodeToString(codeSecret)}
	return login, hashPassword(login.Password, salt), codeSecret
}

// AddAccount makes an account. The returned stamp is for Confirm, as with Invite.
func (s *Store) AddAccount(ctx context.Context, name string) (login Login, stamp string, err error) {
	if !accountShape.MatchString(name) {
		return Login{}, "", refused("the name of an account has at most 32 of a-z, 0-9, _ and -, and starts with a letter, got %q", name)
	}
	login, hash, secret := newLogin()
	stamp, err = s.change(ctx, "add an account", func(tx pgx.Tx) (string, error) {
		_, err := tx.Exec(ctx, `INSERT INTO admin_account (name, password_hash, code_secret) VALUES ($1, $2, $3)`, name, hash, secret)
		if isUnique(err) {
			err = refused("there is an account %s already. A new password for it is `admin reset`", name)
		}
		return name, err
	})
	return login, stamp, err
}

// ResetAccount gives an account a new password and a new secret. All that is old ends,
// also its sessions. It is always both, because after a stolen password, a lost phone or a
// restored backup nobody has to think about which of the two is still good.
func (s *Store) ResetAccount(ctx context.Context, name string) (login Login, stamp string, err error) {
	login, hash, secret := newLogin()
	stamp, err = s.changeAccount(ctx, "reset an account", name, `UPDATE admin_account SET password_hash = $2, code_secret = $3, last_code_step = 0 WHERE name = $1`, hash, secret)
	return login, stamp, err
}

// RemoveAccount takes an account away. What it did stays in the history.
func (s *Store) RemoveAccount(ctx context.Context, name string) (string, error) {
	return s.changeAccount(ctx, "remove an account", name, `DELETE FROM admin_account WHERE name = $1`)
}

func (s *Store) changeAccount(ctx context.Context, action, name, sql string, args ...any) (string, error) {
	return s.change(ctx, action, func(tx pgx.Tx) (string, error) {
		tag, err := tx.Exec(ctx, sql, append([]any{name}, args...)...)
		if err == nil && tag.RowsAffected() == 0 {
			err = refused("there is no account called %q", name)
		}
		return name, err
	})
}

// Actor is who makes a change. The zero values are right for a command on the server: who
// can run one may do everything.
type Actor struct {
	Name string
	// The rest is for the dashboard: the account, the hash of its password at the login,
	// and the address of the browser.
	account      int64
	passwordHash []byte
	address      string
}

// As returns the same store, with changes made by somebody else.
func (s *Store) As(by Actor) *Store {
	other := *s
	other.by = by
	return &other
}

var errAccountGone = errors.New("the account is gone or has a new password")

// mayAct asks the database itself, in the transaction of the change. The service hears of a
// new password a moment after it is stored, and an old session must not act in that moment.
func (a Actor) mayAct(ctx context.Context, tx pgx.Tx) error {
	if a.account == 0 {
		return nil
	}
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM admin_account WHERE id = $1 AND password_hash = $2`, a.account, a.passwordHash).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return errAccountGone
	}
	return err
}

// record writes an entry of the history, and takes those away that are older than a year.
func (a Actor) record(ctx context.Context, tx pgx.Tx, action, about string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM history WHERE at < now() - interval '1 year'`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO history (who, address, action, about) VALUES ($1, $2, $3, $4)`, a.Name, a.address, action, about)
	return err
}

// HistoryRow is one thing that was done. It never has a key or a password.
type HistoryRow struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	Who     string    `json:"who"`
	Address string    `json:"address"`
	Action  string    `json:"action"`
	About   string    `json:"about"`
}

// History returns up to 100 entries, the newest first, from before the entry with this id.
func (s *Store) History(ctx context.Context, before int64) ([]HistoryRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, at, who, address, action, about FROM history WHERE id < $1 ORDER BY id DESC LIMIT 100`, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[HistoryRow])
}

var errCodeUsed = errors.New("the code was used before, or the account has changed")

// useCode is the last step of a login: it marks the code of this time step as used. It
// returns errCodeUsed if that code or a later one was used before, or if the account has
// changed. A code is used once also when two logins come at the same moment, because each
// has the lock on the stamp.
func (s *Store) useCode(ctx context.Context, step int64) error {
	return s.locked(ctx, func(tx pgx.Tx, _ string) error {
		tag, err := tx.Exec(ctx, `UPDATE admin_account SET last_code_step = $3 WHERE id = $1 AND password_hash = $2 AND last_code_step < $3`, s.by.account, s.by.passwordHash, step)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errCodeUsed
		}
		return s.by.record(ctx, tx, "log in", "")
	})
}

// recordWrongCode writes down that somebody has the password and not the code.
func (s *Store) recordWrongCode(ctx context.Context) error {
	return s.locked(ctx, func(tx pgx.Tx, _ string) error {
		return s.by.record(ctx, tx, "log in with a wrong or used code", "")
	})
}

// The codes of authenticator apps (RFC 6238, with the values that all apps know): six
// digits, made from the secret and the number of half minutes since 1970.
const codeSeconds = 30

func codeAt(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1_000_000)
}

// stepOf finds the time step that a code belongs to. The clock of the phone may be half a
// minute wrong.
func stepOf(secret []byte, code string, now time.Time) (int64, bool) {
	step := now.Unix() / codeSeconds
	for _, step := range []int64{step, step - 1, step + 1} {
		if hmac.Equal([]byte(codeAt(secret, step)), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}
