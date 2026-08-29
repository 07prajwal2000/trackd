package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (s *Store) ListIssues(ctx context.Context) ([]Issue, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT number, id, title, description, status, priority, created_at, updated_at, version
		FROM issues ORDER BY updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list issues: %w", err)
	}
	defer rows.Close()

	issues := make([]Issue, 0)
	for rows.Next() {
		issue, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		issues = append(issues, issue)
	}
	return issues, rows.Err()
}

func (s *Store) CreateIssue(ctx context.Context, input CreateIssueInput) (Issue, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return Issue{}, fmt.Errorf("issue title is required")
	}
	if input.Status == "" {
		input.Status = IssueOpen
	}
	if input.Priority == "" {
		input.Priority = PriorityMedium
	}
	if !validStatus(input.Status) || !validPriority(input.Priority) {
		return Issue{}, fmt.Errorf("invalid issue status or priority")
	}

	issue := Issue{ID: mustID(), Title: input.Title, Description: input.Description, Status: input.Status, Priority: input.Priority, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Version: 1}
	err := s.withWrite(func() error {
		if _, err := s.db.ExecContext(ctx, "UPDATE issue_sequences SET value = value + 1 WHERE name = 'issues'"); err != nil {
			return err
		}
		if err := s.db.QueryRowContext(ctx, "SELECT value FROM issue_sequences WHERE name = 'issues'").Scan(&issue.Number); err != nil {
			return err
		}
		issue.Key = issueKey(issue.Number)
		_, err := s.db.ExecContext(ctx, `INSERT INTO issues (number, id, title, description, status, priority, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, issue.Number, issue.ID, issue.Title, issue.Description, issue.Status, issue.Priority, formatTime(issue.CreatedAt), formatTime(issue.UpdatedAt), issue.Version)
		return err
	})
	if err != nil {
		return Issue{}, fmt.Errorf("create issue: %w", err)
	}
	return issue, nil
}

func (s *Store) UpdateIssue(ctx context.Context, id string, input UpdateIssueInput) (Issue, error) {
	var updated Issue
	err := s.withWrite(func() error {
		current, err := s.getIssue(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != input.Version {
			return ErrConflict
		}
		if input.Title != nil {
			current.Title = strings.TrimSpace(*input.Title)
			if current.Title == "" {
				return fmt.Errorf("issue title is required")
			}
		}
		if input.Description != nil {
			current.Description = *input.Description
		}
		if input.Status != nil {
			if !validStatus(*input.Status) {
				return fmt.Errorf("invalid issue status")
			}
			current.Status = *input.Status
		}
		if input.Priority != nil {
			if !validPriority(*input.Priority) {
				return fmt.Errorf("invalid issue priority")
			}
			current.Priority = *input.Priority
		}
		current.UpdatedAt = time.Now().UTC()
		current.Version++
		result, err := s.db.ExecContext(ctx, `UPDATE issues SET title = ?, description = ?, status = ?, priority = ?, updated_at = ?, version = ? WHERE id = ? AND version = ?`, current.Title, current.Description, current.Status, current.Priority, formatTime(current.UpdatedAt), current.Version, id, input.Version)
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
		return Issue{}, fmt.Errorf("update issue: %w", err)
	}
	return updated, nil
}

func (s *Store) GetIssueByKey(ctx context.Context, key string) (Issue, error) {
	number, err := issueNumber(key)
	if err != nil {
		return Issue{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT number, id, title, description, status, priority, created_at, updated_at, version FROM issues WHERE number = ?`, number)
	issue, err := scanIssue(row)
	if err == sql.ErrNoRows {
		return Issue{}, ErrNotFound
	}
	if err != nil {
		return Issue{}, fmt.Errorf("get issue by key: %w", err)
	}
	return issue, nil
}

func (s *Store) DeleteIssue(ctx context.Context, id string, version int64) error {
	return s.withWrite(func() error {
		result, err := s.db.ExecContext(ctx, "DELETE FROM issues WHERE id = ? AND version = ?", id, version)
		if err != nil {
			return fmt.Errorf("delete issue: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			if _, err := s.getIssue(ctx, id); err == ErrNotFound {
				return ErrNotFound
			}
			return ErrConflict
		}
		return nil
	})
}

func (s *Store) getIssue(ctx context.Context, id string) (Issue, error) {
	row := s.db.QueryRowContext(ctx, `SELECT number, id, title, description, status, priority, created_at, updated_at, version FROM issues WHERE id = ?`, id)
	issue, err := scanIssue(row)
	if err == sql.ErrNoRows {
		return Issue{}, ErrNotFound
	}
	if err != nil {
		return Issue{}, fmt.Errorf("get issue: %w", err)
	}
	return issue, nil
}

type rowScanner interface{ Scan(...any) error }

func scanIssue(row rowScanner) (Issue, error) {
	var issue Issue
	var createdAt, updatedAt string
	if err := row.Scan(&issue.Number, &issue.ID, &issue.Title, &issue.Description, &issue.Status, &issue.Priority, &createdAt, &updatedAt, &issue.Version); err != nil {
		return Issue{}, err
	}
	var err error
	issue.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return Issue{}, err
	}
	issue.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return Issue{}, err
	}
	issue.Key = issueKey(issue.Number)
	return issue, nil
}

func issueKey(number int64) string { return fmt.Sprintf("TRK-%d", number) }

func issueNumber(key string) (int64, error) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(key)), "-")
	if len(parts) != 2 || parts[0] != "TRK" {
		return 0, fmt.Errorf("issue key must look like TRK-123")
	}
	number, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || number < 1 {
		return 0, fmt.Errorf("issue key must look like TRK-123")
	}
	return number, nil
}

func validStatus(status IssueStatus) bool {
	return status == IssueOpen || status == IssueInProgress || status == IssueDone || status == IssueClosed
}

func validPriority(priority IssuePriority) bool {
	return priority == PriorityLow || priority == PriorityMedium || priority == PriorityHigh || priority == PriorityUrgent
}
