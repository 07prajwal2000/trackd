package store

import (
	"context"
	"fmt"
	"strings"
)

func (s *Store) initializeFullTextSearch(ctx context.Context) error {
	statements := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS search_documents USING fts5(
			resource_type UNINDEXED,
			resource_id UNINDEXED,
			issue_key UNINDEXED,
			title,
			body,
			tokenize = 'unicode61'
		)`,
		`CREATE TRIGGER IF NOT EXISTS issues_search_insert AFTER INSERT ON issues BEGIN
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('issue', new.id, 'TRK-' || new.number, 'TRK-' || new.number || ' · ' || new.title, new.description);
		END`,
		`CREATE TRIGGER IF NOT EXISTS issues_search_update AFTER UPDATE ON issues BEGIN
			DELETE FROM search_documents WHERE resource_type = 'issue' AND resource_id = old.id;
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('issue', new.id, 'TRK-' || new.number, 'TRK-' || new.number || ' · ' || new.title, new.description);
		END`,
		`CREATE TRIGGER IF NOT EXISTS issues_search_delete AFTER DELETE ON issues BEGIN
			DELETE FROM search_documents WHERE resource_type = 'issue' AND resource_id = old.id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS comments_search_insert AFTER INSERT ON issue_comments BEGIN
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			SELECT 'comment', new.id, 'TRK-' || number, 'Comment on TRK-' || number, new.body FROM issues WHERE id = new.issue_id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS comments_search_delete AFTER DELETE ON issue_comments BEGIN
			DELETE FROM search_documents WHERE resource_type = 'comment' AND resource_id = old.id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS scratchpad_search_insert AFTER INSERT ON scratchpad_entries BEGIN
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('scratchpad', new.id, '', 'Scratchpad note', new.body);
		END`,
		`CREATE TRIGGER IF NOT EXISTS scratchpad_search_update AFTER UPDATE ON scratchpad_entries BEGIN
			DELETE FROM search_documents WHERE resource_type = 'scratchpad' AND resource_id = old.id;
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('scratchpad', new.id, '', 'Scratchpad note', new.body);
		END`,
		`CREATE TRIGGER IF NOT EXISTS scratchpad_search_delete AFTER DELETE ON scratchpad_entries BEGIN
			DELETE FROM search_documents WHERE resource_type = 'scratchpad' AND resource_id = old.id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS files_search_insert AFTER INSERT ON files BEGIN
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('file', new.id, '', new.path, new.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS files_search_update AFTER UPDATE ON files BEGIN
			DELETE FROM search_documents WHERE resource_type = 'file' AND resource_id = old.id;
			INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body)
			VALUES ('file', new.id, '', new.path, new.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS files_search_delete AFTER DELETE ON files BEGIN
			DELETE FROM search_documents WHERE resource_type = 'file' AND resource_id = old.id;
		END`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("initialize full-text search: %w", err)
		}
	}

	// Rebuilding on startup keeps databases created before FTS was introduced in
	// sync. The data is project-local and expected to be small at this stage.
	for _, statement := range []string{
		"DELETE FROM search_documents",
		`INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body) SELECT 'issue', id, 'TRK-' || number, 'TRK-' || number || ' · ' || title, description FROM issues`,
		`INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body) SELECT 'comment', issue_comments.id, 'TRK-' || issues.number, 'Comment on TRK-' || issues.number, issue_comments.body FROM issue_comments JOIN issues ON issues.id = issue_comments.issue_id`,
		`INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body) SELECT 'scratchpad', id, '', 'Scratchpad note', body FROM scratchpad_entries`,
		`INSERT INTO search_documents(resource_type, resource_id, issue_key, title, body) SELECT 'file', id, '', path, content FROM files`,
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("rebuild full-text search: %w", err)
		}
	}
	return nil
}

func (s *Store) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	match := ftsQuery(query)
	if match == "" {
		return []SearchResult{}, nil
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT resource_type, resource_id, issue_key, title, snippet(search_documents, 4, '', '', '…', 18), bm25(search_documents)
		FROM search_documents WHERE search_documents MATCH ? ORDER BY bm25(search_documents) LIMIT ?`, match, limit)
	if err != nil {
		return nil, fmt.Errorf("full-text search: %w", err)
	}
	defer rows.Close()
	results := make([]SearchResult, 0)
	for rows.Next() {
		var result SearchResult
		if err := rows.Scan(&result.ResourceType, &result.ResourceID, &result.IssueKey, &result.Title, &result.Snippet, &result.Score); err != nil {
			return nil, fmt.Errorf("scan full-text search result: %w", err)
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

func ftsQuery(query string) string {
	terms := strings.Fields(query)
	for index, term := range terms {
		terms[index] = `"` + strings.ReplaceAll(term, `"`, "") + `"`
	}
	return strings.Join(terms, " AND ")
}
