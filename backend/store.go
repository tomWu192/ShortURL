package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

const codeLength = 8

type linkStore struct {
	db    *sql.DB
	mu    sync.RWMutex
	links map[string]string
}

func openStore(path string) (*linkStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	store := &linkStore{db: db, links: make(map[string]string)}
	if err := store.load(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *linkStore) load() error {
	for _, statement := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = FULL",
		"PRAGMA busy_timeout = 5000",
		"CREATE TABLE IF NOT EXISTS links (code TEXT PRIMARY KEY, destination TEXT NOT NULL) WITHOUT ROWID",
	} {
		if _, err := s.db.Exec(statement); err != nil {
			return err
		}
	}

	rows, err := s.db.Query("SELECT code, destination FROM links")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code, destination string
		if err := rows.Scan(&code, &destination); err != nil {
			return err
		}
		s.links[code] = destination
	}
	return rows.Err()
}

func (s *linkStore) create(ctx context.Context, destination string) (string, error) {
	for range 8 {
		var random [6]byte
		rand.Read(random[:])
		code := base64.RawURLEncoding.EncodeToString(random[:])
		result, err := s.db.ExecContext(ctx,
			"INSERT INTO links (code, destination) VALUES (?, ?) ON CONFLICT(code) DO NOTHING",
			code, destination,
		)
		if err != nil {
			return "", fmt.Errorf("insert link: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return "", err
		}
		if count == 0 {
			continue
		}

		s.mu.Lock()
		s.links[code] = destination
		s.mu.Unlock()
		return code, nil
	}
	return "", errors.New("could not allocate a unique short code")
}

func (s *linkStore) lookup(code string) (string, bool) {
	s.mu.RLock()
	destination, ok := s.links[code]
	s.mu.RUnlock()
	return destination, ok
}
