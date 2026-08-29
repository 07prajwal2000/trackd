package semantic

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"
	"github.com/manua/track-mcp/internal/store"
)

const (
	modelName  = "jinaai/jina-embeddings-v2-small-en"
	modelLabel = "jina-embeddings-v2-small-en"
)

type Status struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// Service owns the local model and the SQLite-backed vector index. It starts in
// the background so a first-run 130 MB download never prevents the portal or
// REST API from starting.
type Service struct {
	store           *store.Store
	modelDir        string
	downloadEnabled bool
	mu              sync.RWMutex
	status          Status
	session         *hugot.Session
	pipeline        *pipelines.FeatureExtractionPipeline
}

func New(ctx context.Context, dataStore *store.Store, modelDir string, downloadEnabled bool) *Service {
	service := &Service{store: dataStore, modelDir: modelDir, downloadEnabled: downloadEnabled}
	service.setStatus("starting", "Preparing local semantic search")
	go service.initialize(ctx)
	return service
}

func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return nil
	}
	err := s.session.Destroy()
	s.session = nil
	s.pipeline = nil
	return err
}
func (s *Service) Status() Status { s.mu.RLock(); defer s.mu.RUnlock(); return s.status }

func (s *Service) initialize(ctx context.Context) {
	modelPath := filepath.Join(s.modelDir, "jinaai_jina-embeddings-v2-small-en")
	if !modelAvailable(modelPath) {
		if !s.downloadEnabled {
			s.setStatus("unavailable", "Model download is disabled. Set TRACKD_MODEL_DOWNLOAD=true or install the model in "+modelPath)
			return
		}
		s.setStatus("downloading", "Downloading the local Jina embedding model (one-time, about 130 MB)")
		if err := os.MkdirAll(s.modelDir, 0o700); err != nil {
			s.setStatus("failed", fmt.Sprintf("create model directory: %v", err))
			return
		}
		if err := downloadModel(ctx, modelPath); err != nil {
			s.setStatus("failed", fmt.Sprintf("download %s: %v", modelLabel, err))
			return
		}
	}
	s.setStatus("loading", "Loading the local Jina embedding model")
	session, err := hugot.NewGoSession(ctx)
	if err != nil {
		s.setStatus("failed", fmt.Sprintf("start embedding runtime: %v", err))
		return
	}
	pipeline, err := hugot.NewPipeline(session, hugot.FeatureExtractionConfig{ModelPath: modelPath, Name: "trackd-semantic-search", OnnxFilename: "model.onnx", Options: []hugot.FeatureExtractionOption{pipelines.WithNormalization()}})
	if err != nil {
		_ = session.Destroy()
		s.setStatus("failed", fmt.Sprintf("load embedding model: %v", err))
		return
	}
	s.mu.Lock()
	s.session = session
	s.pipeline = pipeline
	s.mu.Unlock()

	// Run the first inference and build the project index now rather than
	// charging the first person who searches for the runtime startup cost.
	s.setStatus("warming", "Warming up the local embedding runtime")
	if _, err := embed(ctx, pipeline, "trackd semantic search startup warmup"); err != nil {
		s.setStatus("failed", fmt.Sprintf("warm embedding runtime: %v", err))
		return
	}
	documents, err := s.store.SearchDocuments(ctx)
	if err != nil {
		s.setStatus("failed", fmt.Sprintf("load project content for semantic indexing: %v", err))
		return
	}
	total := len(documents)
	s.setStatus("indexing", fmt.Sprintf("Indexing %d local resources for semantic search", total))
	if _, err := s.indexDocuments(ctx, pipeline, documents, func(done int) {
		if done == total || done%10 == 0 {
			s.setStatus("indexing", fmt.Sprintf("Indexing local resources for semantic search (%d/%d)", done, total))
		}
	}); err != nil {
		s.setStatus("failed", fmt.Sprintf("index project content: %v", err))
		return
	}
	s.setStatus("ready", "Semantic search is ready")
}

func (s *Service) setStatus(state, message string) {
	s.mu.Lock()
	s.status = Status{State: state, Message: message}
	s.mu.Unlock()
	log.Printf("semantic search: %s", message)
}

func modelAvailable(modelPath string) bool {
	for _, name := range []string{"model.onnx", "tokenizer.json"} {
		info, err := os.Stat(filepath.Join(modelPath, name))
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

func downloadModel(ctx context.Context, destination string) error {
	for _, name := range []string{"model.onnx", "tokenizer.json", "tokenizer_config.json", "special_tokens_map.json", "config.json"} {
		if err := downloadFile(ctx, name, filepath.Join(destination, name)); err != nil {
			return err
		}
	}
	return nil
}

func downloadFile(ctx context.Context, name, destination string) error {
	if info, err := os.Stat(destination); err == nil && info.Size() > 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://huggingface.co/"+modelName+"/resolve/main/"+name+"?download=true", nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "trackd/0.1")
	response, err := (&http.Client{}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: server returned %s", name, response.Status)
	}
	temporary := destination + ".partial"
	file, err := os.Create(temporary)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, response.Body)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(temporary)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(temporary)
		return closeErr
	}
	if err := os.Rename(temporary, destination); err != nil {
		return err
	}
	return nil
}

func (s *Service) Search(ctx context.Context, query string, limit int) ([]store.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []store.SearchResult{}, nil
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	lexical, err := s.store.Search(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	documents, err := s.store.SearchDocuments(ctx)
	if err != nil {
		return nil, err
	}
	results := make(map[string]store.SearchResult, len(lexical))
	for index, result := range lexical {
		// SQLite BM25 returns negative values. Preserve exact FTS matches above
		// approximate matches while exposing a comparable score to the UI.
		result.Score = 1 - float64(index)*0.01
		results[key(result.ResourceType, result.ResourceID)] = result
	}
	for _, result := range fuzzyResults(query, documents, limit) {
		if _, exists := results[key(result.ResourceType, result.ResourceID)]; !exists {
			results[key(result.ResourceType, result.ResourceID)] = result
		}
	}
	semantic, ready := s.semanticResults(ctx, query, documents, limit)
	if ready {
		for _, result := range semantic {
			if current, exists := results[key(result.ResourceType, result.ResourceID)]; !exists || result.Score > current.Score {
				results[key(result.ResourceType, result.ResourceID)] = result
			}
		}
	}
	merged := make([]store.SearchResult, 0, len(results))
	for _, result := range results {
		merged = append(merged, result)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Score > merged[j].Score })
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

func (s *Service) semanticResults(ctx context.Context, query string, documents []store.SearchDocument, limit int) ([]store.SearchResult, bool) {
	s.mu.RLock()
	pipeline := s.pipeline
	ready := s.status.State == "ready"
	s.mu.RUnlock()
	if !ready || pipeline == nil {
		return nil, false
	}
	current, err := s.indexDocuments(ctx, pipeline, documents, nil)
	if err != nil {
		return nil, false
	}
	queryEmbedding, err := embed(ctx, pipeline, query)
	if err != nil {
		return nil, false
	}
	results := make([]store.SearchResult, 0, len(documents))
	for _, document := range documents {
		embedding, exists := current[key(document.ResourceType, document.ResourceID)]
		if !exists {
			continue
		}
		score := cosine(queryEmbedding, embedding.Embedding)
		if score < 0.22 {
			continue
		}
		results = append(results, store.SearchResult{ResourceType: document.ResourceType, ResourceID: document.ResourceID, IssueKey: document.IssueKey, Title: document.Title, Snippet: excerpt(document.Body), Score: score})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > limit {
		results = results[:limit]
	}
	return results, true
}

// indexDocuments only embeds stale content, so it is safe to run once at
// startup and again after resources are added or edited.
func (s *Service) indexDocuments(ctx context.Context, pipeline *pipelines.FeatureExtractionPipeline, documents []store.SearchDocument, progress func(int)) (map[string]store.SemanticEmbedding, error) {
	current, err := s.store.SemanticEmbeddings(ctx)
	if err != nil {
		return nil, err
	}
	for index, document := range documents {
		hash := store.SemanticContentHash(document)
		cached, exists := current[key(document.ResourceType, document.ResourceID)]
		if !exists || cached.ContentHash != hash {
			embedding, err := embed(ctx, pipeline, document.Title+"\n"+document.Body)
			if err != nil {
				return nil, err
			}
			cached = store.SemanticEmbedding{ResourceType: document.ResourceType, ResourceID: document.ResourceID, ContentHash: hash, Embedding: embedding}
			if err := s.store.UpsertSemanticEmbedding(ctx, cached); err != nil {
				return nil, err
			}
			current[key(document.ResourceType, document.ResourceID)] = cached
		}
		if progress != nil {
			progress(index + 1)
		}
	}
	return current, nil
}

func embed(ctx context.Context, pipeline *pipelines.FeatureExtractionPipeline, text string) ([]float32, error) {
	output, err := pipeline.RunPipeline(ctx, []string{truncate(text, 7000)})
	if err != nil {
		return nil, err
	}
	if len(output.Embeddings) != 1 {
		return nil, fmt.Errorf("embedding runtime returned %d vectors", len(output.Embeddings))
	}
	return output.Embeddings[0], nil
}
func truncate(value string, maximum int) string {
	if utf8.RuneCountInString(value) <= maximum {
		return value
	}
	return string([]rune(value)[:maximum])
}
func cosine(left, right []float32) float64 {
	var dot, leftNorm, rightNorm float64
	for index := 0; index < len(left) && index < len(right); index++ {
		dot += float64(left[index] * right[index])
		leftNorm += float64(left[index] * left[index])
		rightNorm += float64(right[index] * right[index])
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0
	}
	return dot / math.Sqrt(leftNorm*rightNorm)
}
func key(resourceType, resourceID string) string { return resourceType + ":" + resourceID }
func excerpt(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > 220 {
		return value[:217] + "…"
	}
	return value
}

func fuzzyResults(query string, documents []store.SearchDocument, limit int) []store.SearchResult {
	queryTerms := strings.Fields(strings.ToLower(query))
	if len(queryTerms) == 0 {
		return nil
	}
	results := make([]store.SearchResult, 0)
	for _, document := range documents {
		score := fuzzyScore(queryTerms, strings.ToLower(document.Title+" "+document.Body))
		if score < 0.55 {
			continue
		}
		results = append(results, store.SearchResult{ResourceType: document.ResourceType, ResourceID: document.ResourceID, IssueKey: document.IssueKey, Title: document.Title, Snippet: excerpt(document.Body), Score: score * 0.8})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}
func fuzzyScore(queryTerms []string, text string) float64 {
	words := strings.FieldsFunc(text, func(r rune) bool { return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) })
	var total float64
	for _, term := range queryTerms {
		best := 0.0
		for _, word := range words {
			if strings.Contains(word, term) {
				best = 1
				break
			}
			distance := levenshtein(term, word)
			threshold := 1
			if len(term) > 5 {
				threshold = 2
			}
			if distance <= threshold {
				score := 1 - float64(distance)/float64(max(len(term), len(word)))
				if score > best {
					best = score
				}
			}
		}
		total += best
	}
	return total / float64(len(queryTerms))
}
func levenshtein(left, right string) int {
	previous := make([]int, len(right)+1)
	for index := range previous {
		previous[index] = index
	}
	for i, l := range left {
		current := make([]int, len(right)+1)
		current[0] = i + 1
		for j, r := range right {
			cost := 0
			if l != r {
				cost = 1
			}
			current[j+1] = min(min(current[j]+1, previous[j+1]+1), previous[j]+cost)
		}
		previous = current
	}
	return previous[len(right)]
}
func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
