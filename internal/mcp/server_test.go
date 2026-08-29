package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/manua/track-mcp/internal/store"
)

func TestInitializeListAndCallTools(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	handler := NewServer(database, nil).Handler()

	initialized := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-11-25"}})
	result := initialized["result"].(map[string]any)
	if got := result["protocolVersion"]; got != protocolVersion {
		t.Fatalf("protocolVersion = %v", got)
	}
	if _, ok := result["capabilities"].(map[string]any)["prompts"]; !ok {
		t.Fatal("expected prompts capability")
	}

	listed := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}})
	toolsResult := listed["result"].(map[string]any)["tools"].([]any)
	if len(toolsResult) < 10 {
		t.Fatalf("expected tool catalog, got %d tools", len(toolsResult))
	}
	resources := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 21, "method": "resources/read", "params": map[string]any{"uri": "trackd://guide"}})
	guide := resources["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(guide, "project's local workspace") {
		t.Fatal("expected trackd guide resource")
	}
	promptList := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 22, "method": "prompts/list", "params": map[string]any{}})
	if len(promptList["result"].(map[string]any)["prompts"].([]any)) < 3 {
		t.Fatal("expected prompt catalog")
	}
	prompt := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 23, "method": "prompts/get", "params": map[string]any{"name": "trackd", "arguments": map[string]string{"task": "create an issue for the login bug"}}})
	promptText := prompt["result"].(map[string]any)["messages"].([]any)[0].(map[string]any)["content"].(map[string]any)["text"].(string)
	if !strings.Contains(promptText, "login bug") {
		t.Fatal("expected rendered trackd prompt")
	}

	created := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "create_issue", "arguments": map[string]any{"title": "Agent-reported problem", "priority": "high"}}})
	content := created["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var issue store.Issue
	if err := json.Unmarshal([]byte(content), &issue); err != nil {
		t.Fatal(err)
	}
	if issue.Key != "TRK-1" || issue.Status != store.IssueOpen {
		t.Fatalf("unexpected issue: %+v", issue)
	}

	commented := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{"name": "add_issue_comment", "arguments": map[string]any{"issue_key": issue.Key, "body": "I reproduced this.", "author_name": "codex"}}})
	commentText := commented["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var comment store.IssueComment
	if err := json.Unmarshal([]byte(commentText), &comment); err != nil {
		t.Fatal(err)
	}
	if comment.AuthorKind != store.CommentAuthorAgent || comment.AuthorName != "codex" {
		t.Fatalf("unexpected comment: %+v", comment)
	}

	stored := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": map[string]any{"name": "create_file", "arguments": map[string]any{"path": "research/check.md", "content": "Useful finding", "mediaType": "text/markdown"}}})
	fileText := stored["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var file store.StoredFile
	if err := json.Unmarshal([]byte(fileText), &file); err != nil {
		t.Fatal(err)
	}
	read := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 6, "method": "tools/call", "params": map[string]any{"name": "get_file_contents", "arguments": map[string]any{"id": file.ID}}})
	readText := read["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(readText, "Useful finding") {
		t.Fatal("expected complete stored file content")
	}

	searched := invoke(t, handler, map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": map[string]any{"name": "search", "arguments": map[string]any{"query": "Useful finding"}}})
	searchText := searched["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var searchResults []store.SearchResult
	if err := json.Unmarshal([]byte(searchText), &searchResults); err != nil {
		t.Fatal(err)
	}
	if len(searchResults) == 0 {
		t.Fatal("expected search results with default limit")
	}

	comments, err := database.ListIssueComments(context.Background(), issue.ID)
	if err != nil || len(comments) != 1 {
		t.Fatalf("comments = %v, %v", comments, err)
	}
}

func TestRejectsNonLocalOrigin(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.RemoteAddr = "127.0.0.1:4444"
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Origin", "https://untrusted.example")
	recorder := httptest.NewRecorder()
	NewServer(database, nil).Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func invoke(t *testing.T, handler http.Handler, body map[string]any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(encoded))
	req.RemoteAddr = "127.0.0.1:4444"
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response
}
