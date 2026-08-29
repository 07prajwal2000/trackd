package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Store) ListScratchpadEntries(ctx context.Context) ([]ScratchpadEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, body, created_at, updated_at, version FROM scratchpad_entries ORDER BY updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list scratchpad entries: %w", err)
	}
	defer rows.Close()

	entries := make([]ScratchpadEntry, 0)
	for rows.Next() {
		entry, err := scanScratchpadEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) CreateScratchpadEntry(ctx context.Context, input CreateScratchpadInput) (ScratchpadEntry, error) {
	input.Body = strings.TrimSpace(input.Body)
	if input.Body == "" {
		return ScratchpadEntry{}, fmt.Errorf("scratchpad body is required")
	}
	now := time.Now().UTC()
	entry := ScratchpadEntry{ID: mustID(), Body: input.Body, CreatedAt: now, UpdatedAt: now, Version: 1}
	err := s.withWrite(func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO scratchpad_entries (id, body, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?)`, entry.ID, entry.Body, formatTime(entry.CreatedAt), formatTime(entry.UpdatedAt), entry.Version)
		return err
	})
	if err != nil {
		return ScratchpadEntry{}, fmt.Errorf("create scratchpad entry: %w", err)
	}
	return entry, nil
}

func (s *Store) UpdateScratchpadEntry(ctx context.Context, id string, input UpdateScratchpadInput) (ScratchpadEntry, error) {
	input.Body = strings.TrimSpace(input.Body)
	if input.Body == "" {
		return ScratchpadEntry{}, fmt.Errorf("scratchpad body is required")
	}
	var updated ScratchpadEntry
	err := s.withWrite(func() error {
		current, err := s.getScratchpadEntry(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != input.Version {
			return ErrConflict
		}
		current.Body = input.Body
		current.UpdatedAt = time.Now().UTC()
		current.Version++
		result, err := s.db.ExecContext(ctx, "UPDATE scratchpad_entries SET body = ?, updated_at = ?, version = ? WHERE id = ? AND version = ?", current.Body, formatTime(current.UpdatedAt), current.Version, id, input.Version)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			return ErrConflict
		}
		updated = current
		return nil
	})
	if err != nil {
		return ScratchpadEntry{}, fmt.Errorf("update scratchpad entry: %w", err)
	}
	return updated, nil
}

func (s *Store) DeleteScratchpadEntry(ctx context.Context, id string, version int64) error {
	return s.deleteVersioned(ctx, "scratchpad_entries", id, version, s.getScratchpadEntry)
}

func (s *Store) getScratchpadEntry(ctx context.Context, id string) (ScratchpadEntry, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, body, created_at, updated_at, version FROM scratchpad_entries WHERE id = ?", id)
	entry, err := scanScratchpadEntry(row)
	if err == sql.ErrNoRows {
		return ScratchpadEntry{}, ErrNotFound
	}
	if err != nil {
		return ScratchpadEntry{}, fmt.Errorf("get scratchpad entry: %w", err)
	}
	return entry, nil
}

func scanScratchpadEntry(row rowScanner) (ScratchpadEntry, error) {
	var entry ScratchpadEntry
	var createdAt, updatedAt string
	if err := row.Scan(&entry.ID, &entry.Body, &createdAt, &updatedAt, &entry.Version); err != nil {
		return ScratchpadEntry{}, err
	}
	var err error
	entry.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return ScratchpadEntry{}, err
	}
	entry.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return ScratchpadEntry{}, err
	}
	return entry, nil
}

func (s *Store) deleteVersioned(ctx context.Context, table, id string, version int64, exists func(context.Context, string) (ScratchpadEntry, error)) error {
	return s.withWrite(func() error {
		result, err := s.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE id = ? AND version = ?", id, version)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed > 0 {
			return nil
		}
		if _, err := exists(ctx, id); err == ErrNotFound {
			return ErrNotFound
		}
		return ErrConflict
	})
}
