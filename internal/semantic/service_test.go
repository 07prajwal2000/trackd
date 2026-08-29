package semantic

import (
	"testing"

	"github.com/manua/track-mcp/internal/store"
)

func TestFuzzyResultsFindsTypo(t *testing.T) {
	documents := []store.SearchDocument{{ResourceType: "issue", ResourceID: "1", IssueKey: "TRK-1", Title: "Configure authentication", Body: "Add local login and session handling."}}
	results := fuzzyResults("authentcation", documents, 10)
	if len(results) != 1 || results[0].IssueKey != "TRK-1" {
		t.Fatalf("fuzzy search returned %#v", results)
	}
}
