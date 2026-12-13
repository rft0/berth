package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrLastAdmin means that nobody could manage the accounts any more.
var ErrLastAdmin = errors.New("last admin")

// Account is somebody who can log in to the dashboard.
type Account struct {
	ID        int64  `json:"-"`
	Name      string `json:"name"`
	Password  string `json:"-"` // hashed
	Admin     bool   `json:"admin"`
	CreatedAt int64  `json:"created_at"`
}

const accountCols = "accounts.id, accounts.name, accounts.password, accounts.admin, accounts.created_at"

func scanAccount(r scanner) (*Account, error) {
	var a Account
	err := r.Scan(&a.ID, &a.Name, &a.Password, &a.Admin, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

// Account finds an account by name.
func (s *Store) Account(name string) (*Account, error) {
	return scanAccount(s.db.QueryRow("SELECT "+accountCols+" FROM accounts WHERE name = ?", name))
}

// Accounts lists all accounts by name.
func (s *Store) Accounts() ([]*Account, error) {
	rows, err := s.db.Query("SELECT " + accountCols + " FROM accounts ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAccount creates an account.
func (s *Store) AddAccount(name, password string, admin bool) error {
	_, err := s.db.Exec("INSERT INTO accounts (name, password, admin, created_at) VALUES (?, ?, ?, ?)", name, password, admin, time.Now().Unix())
	return err
}

// SetPassword changes the password of an account and ends its logins.
func (s *Store) SetPassword(name, password string) error {
	return s.tx(func(tx *sql.Tx) error {
		if err := affected(tx.Exec("UPDATE accounts SET password = ? WHERE name = ?", password, name)); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM sessions WHERE account_id = (SELECT id FROM accounts WHERE name = ?)", name)
		return err
	})
}

// RemoveAccount deletes an account and its logins, but never the last admin.
func (s *Store) RemoveAccount(name string) error {
	err := affected(s.db.Exec(`DELETE FROM accounts WHERE name = ?
		AND (admin = 0 OR (SELECT count(*) FROM accounts WHERE admin = 1) > 1)`, name))
	if errors.Is(err, ErrNotFound) {
		if _, err := s.Account(name); err == nil {
			return ErrLastAdmin
		}
	}
	return err
}

// AddSession stores a login and drops those that ran out.
func (s *Store) AddSession(token string, accountID int64, expires time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM sessions WHERE expires < ?", time.Now().Unix()); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO sessions (token, account_id, expires) VALUES (?, ?, ?)", token, accountID, expires.Unix())
		return err
	})
}

// Session returns who is logged in with token, or ErrNotFound.
func (s *Store) Session(token string) (*Account, error) {
	return scanAccount(s.db.QueryRow("SELECT "+accountCols+` FROM sessions JOIN accounts ON accounts.id = account_id
		WHERE token = ? AND expires > ?`, token, time.Now().Unix()))
}

// DeleteSession removes one login.
func (s *Store) DeleteSession(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token = ?", token)
	return err
}

// DeleteSessions removes all logins.
func (s *Store) DeleteSessions() error {
	_, err := s.db.Exec("DELETE FROM sessions")
	return err
}
