package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/manua/track-mcp/internal/store"
)

func TestIssueCommentsUploadAndSearchAPI(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	server := httptest.NewServer(NewServer(db).Handler())
	t.Cleanup(server.Close)

	issue := postJSON[store.Issue](t, server.URL+"/api/v1/issues", `{"title":"Portal needle"}`, http.StatusCreated)
	if issue.Key != "TRK-1" {
		t.Fatalf("wanted TRK-1, got %q", issue.Key)
	}
	comment := postJSON[store.IssueComment](t, server.URL+"/api/v1/issues/"+issue.ID+"/comments", `{"body":"needle comment"}`, http.StatusCreated)
	if comment.AuthorKind != store.CommentAuthorUser || comment.AuthorName != "You" {
		t.Fatalf("unexpected portal comment attribution: %#v", comment)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "needle.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("needle upload")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/files/upload", &body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(response.Body)
		response.Body.Close()
		t.Fatalf("upload status %d: %s", response.StatusCode, contents)
	}
	response.Body.Close()

	searchResponse, err := http.Get(server.URL + "/api/v1/search?q=needle")
	if err != nil {
		t.Fatal(err)
	}
	defer searchResponse.Body.Close()
	if searchResponse.StatusCode != http.StatusOK {
		t.Fatalf("search status %d", searchResponse.StatusCode)
	}
	var results []store.SearchResult
	if err := json.NewDecoder(searchResponse.Body).Decode(&results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("wanted three search results, got %#v", results)
	}
}

func postJSON[T any](t *testing.T, url, body string, expectedStatus int) T {
	t.Helper()
	response, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != expectedStatus {
		contents, _ := io.ReadAll(response.Body)
		t.Fatalf("POST %s: status %d: %s", url, response.StatusCode, contents)
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}
