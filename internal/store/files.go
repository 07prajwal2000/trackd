package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Store) ListFiles(ctx context.Context) ([]StoredFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, path, content, media_type, created_at, updated_at, version FROM files ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()

	files := make([]StoredFile, 0)
	for rows.Next() {
		file, err := scanStoredFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

// GetFile returns a stored file, including its complete text content.
func (s *Store) GetFile(ctx context.Context, id string) (StoredFile, error) {
	return s.getFile(ctx, id)
}

func (s *Store) CreateFile(ctx context.Context, input CreateFileInput) (StoredFile, error) {
	input.Path = strings.TrimSpace(input.Path)
	if input.Path == "" {
		return StoredFile{}, fmt.Errorf("file path is required")
	}
	if input.MediaType == "" {
		input.MediaType = "text/plain"
	}
	now := time.Now().UTC()
	file := StoredFile{ID: mustID(), Path: input.Path, Content: input.Content, MediaType: input.MediaType, CreatedAt: now, UpdatedAt: now, Version: 1}
	err := s.withWrite(func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO files (id, path, content, media_type, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?)`, file.ID, file.Path, file.Content, file.MediaType, formatTime(file.CreatedAt), formatTime(file.UpdatedAt), file.Version)
		return err
	})
	if err != nil {
		return StoredFile{}, fmt.Errorf("create file: %w", err)
	}
	return file, nil
}

func (s *Store) UpdateFile(ctx context.Context, id string, input UpdateFileInput) (StoredFile, error) {
	var updated StoredFile
	err := s.withWrite(func() error {
		current, err := s.getFile(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != input.Version {
			return ErrConflict
		}
		if input.Path != nil {
			current.Path = strings.TrimSpace(*input.Path)
			if current.Path == "" {
				return fmt.Errorf("file path is required")
			}
		}
		if input.Content != nil {
			current.Content = *input.Content
		}
		if input.MediaType != nil && strings.TrimSpace(*input.MediaType) != "" {
			current.MediaType = strings.TrimSpace(*input.MediaType)
		}
		current.UpdatedAt = time.Now().UTC()
		current.Version++
		result, err := s.db.ExecContext(ctx, `UPDATE files SET path = ?, content = ?, media_type = ?, updated_at = ?, version = ? WHERE id = ? AND version = ?`, current.Path, current.Content, current.MediaType, formatTime(current.UpdatedAt), current.Version, id, input.Version)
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
		return StoredFile{}, fmt.Errorf("update file: %w", err)
	}
	return updated, nil
}

func (s *Store) DeleteFile(ctx context.Context, id string, version int64) error {
	return s.withWrite(func() error {
		result, err := s.db.ExecContext(ctx, "DELETE FROM files WHERE id = ? AND version = ?", id, version)
		if err != nil {
			return fmt.Errorf("delete file: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed > 0 {
			return nil
		}
		if _, err := s.getFile(ctx, id); err == ErrNotFound {
			return ErrNotFound
		}
		return ErrConflict
	})
}

func (s *Store) getFile(ctx context.Context, id string) (StoredFile, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, path, content, media_type, created_at, updated_at, version FROM files WHERE id = ?", id)
	file, err := scanStoredFile(row)
	if err == sql.ErrNoRows {
		return StoredFile{}, ErrNotFound
	}
	if err != nil {
		return StoredFile{}, fmt.Errorf("get file: %w", err)
	}
	return file, nil
}

func scanStoredFile(row rowScanner) (StoredFile, error) {
	var file StoredFile
	var createdAt, updatedAt string
	if err := row.Scan(&file.ID, &file.Path, &file.Content, &file.MediaType, &createdAt, &updatedAt, &file.Version); err != nil {
		return StoredFile{}, err
	}
	var err error
	file.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return StoredFile{}, err
	}
	file.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return StoredFile{}, err
	}
	return file, nil
}
