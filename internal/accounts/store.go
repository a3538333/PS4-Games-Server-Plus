// SPDX-License-Identifier: GPL-2.0-only
package accounts

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

const (
	Admin = "admin"
	User  = "user"
)

type Account struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Hash     string `json:"-"`
	Primary  bool   `json:"primary,omitempty"`
}

type Store struct{ db *sql.DB }

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "users.sqlite")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS users (
		username TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		role TEXT NOT NULL CHECK (role IN ('admin', 'user')),
		password_hash TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) List() ([]Account, error) {
	rows, err := s.db.Query(`SELECT username, name, role FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []Account
	for rows.Next() {
		var user Account
		if err := rows.Scan(&user.Username, &user.Name, &user.Role); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) Find(username string) (Account, bool, error) {
	user := Account{Username: username}
	err := s.db.QueryRow(`SELECT name, role, password_hash FROM users WHERE username = ?`, username).
		Scan(&user.Name, &user.Role, &user.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, false, nil
	}
	return user, err == nil, err
}

func (s *Store) Create(user Account) error {
	_, err := s.db.Exec(`INSERT INTO users (username, name, role, password_hash) VALUES (?, ?, ?, ?)`,
		user.Username, user.Name, user.Role, user.Hash)
	return err
}

func (s *Store) Update(user Account) error {
	_, err := s.db.Exec(`UPDATE users SET name = ?, role = ?, password_hash = ? WHERE username = ?`,
		user.Name, user.Role, user.Hash, user.Username)
	return err
}

func (s *Store) Delete(username string) error {
	_, err := s.db.Exec(`DELETE FROM users WHERE username = ?`, username)
	return err
}
