package store

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

// Store owns all access to the project's SQLite database.
type Store struct {
	db      *sql.DB
	writeMu sync.Mutex
}

func (s *Store) withWrite(fn func() error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return fn()
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	// A bounded pool avoids a pile-up of locked writers while still allowing
	// concurrent readers in WAL mode.
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)

	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA synchronous = FULL",
		`CREATE TABLE IF NOT EXISTS issues (
			number INTEGER NOT NULL UNIQUE,
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open', 'in_progress', 'done', 'closed')),
			priority TEXT NOT NULL DEFAULT 'medium' CHECK(priority IN ('low', 'medium', 'high', 'urgent')),
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1
		)`,
		"CREATE INDEX IF NOT EXISTS issues_status_updated_at_idx ON issues(status, updated_at DESC)",
		`CREATE TABLE IF NOT EXISTS issue_sequences (
			name TEXT PRIMARY KEY,
			value INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS issue_comments (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
			body TEXT NOT NULL,
			author_kind TEXT NOT NULL CHECK(author_kind IN ('user', 'agent')),
			author_name TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS scratchpad_entries (
			id TEXT PRIMARY KEY,
			body TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1
		)`,
		"CREATE INDEX IF NOT EXISTS scratchpad_updated_at_idx ON scratchpad_entries(updated_at DESC)",
		`CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY,
			path TEXT NOT NULL UNIQUE,
			content TEXT NOT NULL,
			media_type TEXT NOT NULL DEFAULT 'text/plain',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1
		)`,
		"CREATE INDEX IF NOT EXISTS files_path_idx ON files(path)",
		`CREATE TABLE IF NOT EXISTS semantic_embeddings (
			resource_type TEXT NOT NULL,
			resource_id TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			embedding BLOB NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(resource_type, resource_id)
		)`,
	}

	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("initialize database: %w", err)
		}
	}
	if err := s.ensureIssueNumbers(ctx); err != nil {
		return err
	}
	if err := s.initializeIssueSequence(ctx); err != nil {
		return err
	}
	if err := s.initializeFullTextSearch(ctx); err != nil {
		return err
	}
	return nil
}

func (s *Store) initializeIssueSequence(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO issue_sequences(name, value) SELECT 'issues', COALESCE(MAX(number), 0) FROM issues`); err != nil {
		return fmt.Errorf("initialize issue sequence: %w", err)
	}
	return nil
}

func (s *Store) ensureIssueNumbers(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "PRAGMA table_info(issues)")
	if err != nil {
		return fmt.Errorf("inspect issues schema: %w", err)
	}
	defer rows.Close()

	hasNumber := false
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return fmt.Errorf("read issues schema: %w", err)
		}
		if name == "number" {
			hasNumber = true
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("scan issues schema: %w", err)
	}
	if hasNumber {
		return nil
	}

	if _, err := s.db.ExecContext(ctx, "ALTER TABLE issues ADD COLUMN number INTEGER"); err != nil {
		return fmt.Errorf("add issue number: %w", err)
	}
	issueRows, err := s.db.QueryContext(ctx, "SELECT id FROM issues ORDER BY created_at, id")
	if err != nil {
		return fmt.Errorf("read legacy issues: %w", err)
	}
	defer issueRows.Close()
	var ids []string
	for issueRows.Next() {
		var id string
		if err := issueRows.Scan(&id); err != nil {
			return fmt.Errorf("scan legacy issue: %w", err)
		}
		ids = append(ids, id)
	}
	for number, id := range ids {
		if _, err := s.db.ExecContext(ctx, "UPDATE issues SET number = ? WHERE id = ?", number+1, id); err != nil {
			return fmt.Errorf("backfill issue number: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, "CREATE UNIQUE INDEX IF NOT EXISTS issues_number_idx ON issues(number)"); err != nil {
		return fmt.Errorf("index issue number: %w", err)
	}
	return nil
}
