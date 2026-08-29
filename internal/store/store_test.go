package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssueLifecycleRejectsStaleUpdate(t *testing.T) {
	t.Parallel()
	db, err := Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	created, err := db.CreateIssue(ctx, CreateIssueInput{Title: "Make a test", Priority: PriorityHigh})
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != IssueOpen || created.Version != 1 {
		t.Fatalf("unexpected created issue: %#v", created)
	}

	status := IssueInProgress
	updated, err := db.UpdateIssue(ctx, created.ID, UpdateIssueInput{Status: &status, Version: created.Version})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.Status != IssueInProgress {
		t.Fatalf("unexpected updated issue: %#v", updated)
	}

	_, err = db.UpdateIssue(ctx, created.ID, UpdateIssueInput{Status: &status, Version: created.Version})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("wanted conflict, got %v", err)
	}
	if err := db.DeleteIssue(ctx, updated.ID, updated.Version); err != nil {
		t.Fatal(err)
	}
	next, err := db.CreateIssue(ctx, CreateIssueInput{Title: "Never reuse keys"})
	if err != nil {
		t.Fatal(err)
	}
	if next.Key != "TRK-2" {
		t.Fatalf("wanted monotonic key TRK-2, got %q", next.Key)
	}
}

func TestFileLifecycle(t *testing.T) {
	t.Parallel()
	db, err := Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	file, err := db.CreateFile(ctx, CreateFileInput{Path: "notes/idea.md", Content: "# Idea", MediaType: "text/markdown"})
	if err != nil {
		t.Fatal(err)
	}
	content := "# Updated idea"
	updated, err := db.UpdateFile(ctx, file.ID, UpdateFileInput{Content: &content, Version: file.Version})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Content != content || updated.Version != 2 {
		t.Fatalf("unexpected updated file: %#v", updated)
	}
	if err := db.DeleteFile(ctx, file.ID, updated.Version); err != nil {
		t.Fatal(err)
	}
	files, err := db.ListFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("wanted no files, got %#v", files)
	}
}

func TestFullTextSearchIndexesCommentsAndResources(t *testing.T) {
	t.Parallel()
	db, err := Open(filepath.Join(t.TempDir(), "track.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	issue, err := db.CreateIssue(ctx, CreateIssueInput{Title: "Needle issue"})
	if err != nil {
		t.Fatal(err)
	}
	if issue.Key != "TRK-1" {
		t.Fatalf("wanted TRK-1, got %q", issue.Key)
	}
	if _, err := db.CreateIssueComment(ctx, issue.ID, "Needle agent context", CommentAuthor{Kind: CommentAuthorAgent, Name: "Codex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateScratchpadEntry(ctx, CreateScratchpadInput{Body: "Needle scratchpad note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateFile(ctx, CreateFileInput{Path: "needle.md", Content: "Needle file contents"}); err != nil {
		t.Fatal(err)
	}

	results, err := db.Search(ctx, "needle", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("wanted four indexed resources, got %#v", results)
	}
	var foundComment bool
	for _, result := range results {
		if result.ResourceType == "comment" && result.IssueKey == issue.Key && strings.Contains(strings.ToLower(result.Snippet), "needle") {
			foundComment = true
		}
	}
	if !foundComment {
		t.Fatalf("comment search result not found: %#v", results)
	}
}
