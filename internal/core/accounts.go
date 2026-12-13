package core

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"berth/internal/store"
)

const (
	minPassword    = 12
	passwordRounds = 600_000 // PBKDF2-SHA256: slow on purpose, but needs no memory
)

// How long a login lasts.
const (
	BrowserSession = 30 * 24 * time.Hour
	CLISession     = 90 * 24 * time.Hour
)

var accountRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

// CleanAccount validates a username. Upper and lower case are the same.
func CleanAccount(name string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if !accountRe.MatchString(n) {
		return "", fmt.Errorf("invalid username %q: use up to 32 letters, digits, dots, dashes and underscores", name)
	}
	return n, nil
}

// CheckNewPassword refuses passwords that are too short.
func CheckNewPassword(password string) error {
	if len([]rune(password)) < minPassword {
		return fmt.Errorf("the password needs at least %d characters: it protects the whole server", minPassword)
	}
	return nil
}

// Accounts lists everybody who can log in to the dashboard.
func (c *Core) Accounts() ([]*store.Account, error) { return c.Store.Accounts() }

// AddAccount creates an account. Admins can also manage accounts and edit the
// Caddy config; everybody can manage apps.
func (c *Core) AddAccount(name, password string, admin bool) error {
	name, hash, err := credentials(name, password)
	if err != nil {
		return err
	}
	if err = c.Store.AddAccount(name, hash, admin); store.IsDuplicate(err) {
		return fmt.Errorf("there is already an account named %s", name)
	}
	return err
}

// SetPassword changes the password of an account and logs it out everywhere.
func (c *Core) SetPassword(name, password string) error {
	name, hash, err := credentials(name, password)
	if err != nil {
		return err
	}
	return noAccount(name, c.Store.SetPassword(name, hash))
}

// RemoveAccount deletes an account and logs it out.
func (c *Core) RemoveAccount(name string) error {
	name, err := CleanAccount(name)
	if err != nil {
		return err
	}
	if err = c.Store.RemoveAccount(name); errors.Is(err, store.ErrLastAdmin) {
		return fmt.Errorf("%s is the only admin: add another admin first", name)
	}
	return noAccount(name, err)
}

func noAccount(name string, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no account named %s", name)
	}
	return err
}

func credentials(name, password string) (clean, hash string, err error) {
	if clean, err = CleanAccount(name); err != nil {
		return "", "", err
	}
	if err = CheckNewPassword(password); err != nil {
		return "", "", err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	hash, err = hashPassword(password, salt, passwordRounds)
	return clean, hash, err
}

func hashPassword(password string, salt []byte, rounds int) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	return fmt.Sprintf("%d$%x$%x", rounds, salt, key), err
}

// CheckLogin returns the account that name and password belong to, or nil.
func (c *Core) CheckLogin(name, password string) (*store.Account, error) {
	account, err := c.Store.Account(name)
	if errors.Is(err, store.ErrNotFound) {
		// Take as long as for a wrong password, so that the time does not tell
		// which names exist.
		_, err = hashPassword(password, make([]byte, 16), passwordRounds)
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	damaged := fmt.Errorf("the stored password of %s is damaged: set a new one with `berth account password %s`", name, name)
	parts := strings.Split(account.Password, "$")
	if len(parts) != 3 {
		return nil, damaged
	}
	rounds, err1 := strconv.Atoi(parts[0])
	salt, err2 := hex.DecodeString(parts[1])
	if errors.Join(err1, err2) != nil {
		return nil, damaged
	}
	got, err := hashPassword(password, salt, rounds)
	if err != nil || subtle.ConstantTimeCompare([]byte(got), []byte(account.Password)) != 1 {
		return nil, err
	}
	return account, nil
}

// The database holds only hashes of session tokens, so a copy of it does not
// let anybody in.
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewSession logs somebody in.
func (c *Core) NewSession(account *store.Account, lifetime time.Duration) (token string, err error) {
	token = rand.Text()
	return token, c.Store.AddSession(tokenHash(token), account.ID, time.Now().Add(lifetime))
}

// Session returns who is logged in with token, or nil.
func (c *Core) Session(token string) (*store.Account, error) {
	if token == "" {
		return nil, nil
	}
	account, err := c.Store.Session(tokenHash(token))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return account, err
}

// EndSession logs somebody out.
func (c *Core) EndSession(token string) error { return c.Store.DeleteSession(tokenHash(token)) }
