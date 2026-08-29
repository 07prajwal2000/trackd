package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (s *Store) ListIssueComments(ctx context.Context, issueID string) ([]IssueComment, error) {
	if _, err := s.getIssue(ctx, issueID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, issue_id, body, author_kind, author_name, created_at FROM issue_comments WHERE issue_id = ? ORDER BY created_at`, issueID)
	if err != nil {
		return nil, fmt.Errorf("list issue comments: %w", err)
	}
	defer rows.Close()

	comments := make([]IssueComment, 0)
	for rows.Next() {
		comment, err := scanIssueComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) CreateIssueComment(ctx context.Context, issueID string, body string, author CommentAuthor) (IssueComment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return IssueComment{}, fmt.Errorf("comment body is required")
	}
	if author.Kind != CommentAuthorUser && author.Kind != CommentAuthorAgent {
		return IssueComment{}, fmt.Errorf("invalid comment author")
	}
	author.Name = strings.TrimSpace(author.Name)
	if author.Name == "" {
		if author.Kind == CommentAuthorUser {
			author.Name = "You"
		} else {
			author.Name = "Agent"
		}
	}
	comment := IssueComment{ID: mustID(), IssueID: issueID, Body: body, AuthorKind: author.Kind, AuthorName: author.Name, CreatedAt: time.Now().UTC()}
	err := s.withWrite(func() error {
		if _, err := s.getIssue(ctx, issueID); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `INSERT INTO issue_comments (id, issue_id, body, author_kind, author_name, created_at) VALUES (?, ?, ?, ?, ?, ?)`, comment.ID, comment.IssueID, comment.Body, comment.AuthorKind, comment.AuthorName, formatTime(comment.CreatedAt))
		return err
	})
	if err != nil {
		return IssueComment{}, fmt.Errorf("create issue comment: %w", err)
	}
	return comment, nil
}

func scanIssueComment(row rowScanner) (IssueComment, error) {
	var comment IssueComment
	var createdAt string
	if err := row.Scan(&comment.ID, &comment.IssueID, &comment.Body, &comment.AuthorKind, &comment.AuthorName, &createdAt); err != nil {
		return IssueComment{}, err
	}
	var err error
	comment.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return IssueComment{}, err
	}
	return comment, nil
}
