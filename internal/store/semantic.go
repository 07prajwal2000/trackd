package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// SearchDocument is the canonical representation indexed by both FTS and the
// semantic layer. Keeping it here makes the vector index project-local.
type SearchDocument struct {
	ResourceType string
	ResourceID   string
	IssueKey     string
	Title        string
	Body         string
}

type SemanticEmbedding struct {
	ResourceType string
	ResourceID   string
	ContentHash  string
	Embedding    []float32
}

func (s *Store) SearchDocuments(ctx context.Context) ([]SearchDocument, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT resource_type, resource_id, issue_key, title, body FROM search_documents`)
	if err != nil {
		return nil, fmt.Errorf("list search documents: %w", err)
	}
	defer rows.Close()
	documents := make([]SearchDocument, 0)
	for rows.Next() {
		var document SearchDocument
		if err := rows.Scan(&document.ResourceType, &document.ResourceID, &document.IssueKey, &document.Title, &document.Body); err != nil {
			return nil, fmt.Errorf("scan search document: %w", err)
		}
		documents = append(documents, document)
	}
	return documents, rows.Err()
}

func (s *Store) SemanticEmbeddings(ctx context.Context) (map[string]SemanticEmbedding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT resource_type, resource_id, content_hash, embedding FROM semantic_embeddings`)
	if err != nil {
		return nil, fmt.Errorf("list semantic embeddings: %w", err)
	}
	defer rows.Close()
	values := make(map[string]SemanticEmbedding)
	for rows.Next() {
		var value SemanticEmbedding
		var raw []byte
		if err := rows.Scan(&value.ResourceType, &value.ResourceID, &value.ContentHash, &raw); err != nil {
			return nil, fmt.Errorf("scan semantic embedding: %w", err)
		}
		embedding, err := decodeEmbedding(raw)
		if err != nil {
			return nil, err
		}
		value.Embedding = embedding
		values[semanticKey(value.ResourceType, value.ResourceID)] = value
	}
	return values, rows.Err()
}

func (s *Store) UpsertSemanticEmbedding(ctx context.Context, embedding SemanticEmbedding) error {
	return s.withWrite(func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO semantic_embeddings(resource_type, resource_id, content_hash, embedding, updated_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT(resource_type, resource_id) DO UPDATE SET content_hash=excluded.content_hash, embedding=excluded.embedding, updated_at=excluded.updated_at`, embedding.ResourceType, embedding.ResourceID, embedding.ContentHash, encodeEmbedding(embedding.Embedding), time.Now().UTC().Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("save semantic embedding: %w", err)
		}
		return nil
	})
}

func SemanticContentHash(document SearchDocument) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(document.Title+"\n"+document.Body)))
}
func semanticKey(resourceType, resourceID string) string { return resourceType + ":" + resourceID }

func encodeEmbedding(values []float32) []byte {
	raw := make([]byte, len(values)*4)
	for index, value := range values {
		binary.LittleEndian.PutUint32(raw[index*4:], math.Float32bits(value))
	}
	return raw
}
func decodeEmbedding(raw []byte) ([]float32, error) {
	if len(raw) == 0 || len(raw)%4 != 0 {
		return nil, fmt.Errorf("semantic embedding is corrupted")
	}
	values := make([]float32, len(raw)/4)
	for index := range values {
		values[index] = math.Float32frombits(binary.LittleEndian.Uint32(raw[index*4:]))
	}
	return values, nil
}

// Keep sql imported in this file while permitting compile-time interface checks.
var _ = sql.ErrNoRows
