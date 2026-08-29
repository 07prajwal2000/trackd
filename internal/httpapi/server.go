package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/manua/track-mcp/internal/mcp"
	"github.com/manua/track-mcp/internal/semantic"
	"github.com/manua/track-mcp/internal/store"
	"github.com/manua/track-mcp/internal/web"
)

type Server struct {
	store          *store.Store
	semantic       *semantic.Service
	mcpURL         string
	mcpAllowRemote bool
}

func NewServer(store *store.Store, semanticService ...*semantic.Service) *Server {
	server := &Server{store: store}
	if len(semanticService) > 0 {
		server.semantic = semanticService[0]
	}
	return server
}

// NewServerWithMCPURL gives the portal the canonical endpoint even when Vite
// is proxying requests during development.
func NewServerWithMCPURL(dataStore *store.Store, semanticService *semantic.Service, mcpURL string, mcpAllowRemote ...bool) *Server {
	server := &Server{store: dataStore, semantic: semanticService, mcpURL: mcpURL}
	if len(mcpAllowRemote) > 0 {
		server.mcpAllowRemote = mcpAllowRemote[0]
	}
	return server
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.Handle("/mcp", mcp.NewServer(s.store, s.semantic, s.mcpAllowRemote).Handler())
	mux.HandleFunc("GET /api/v1/settings", s.settings)
	mux.HandleFunc("GET /api/v1/mcp/tools", s.mcpTools)
	mux.HandleFunc("GET /api/v1/issues", s.listIssues)
	mux.HandleFunc("POST /api/v1/issues", s.createIssue)
	mux.HandleFunc("GET /api/v1/issue-key/{key}", s.getIssueByKey)
	mux.HandleFunc("PATCH /api/v1/issues/{id}", s.updateIssue)
	mux.HandleFunc("DELETE /api/v1/issues/{id}", s.deleteIssue)
	mux.HandleFunc("GET /api/v1/issues/{id}/comments", s.listIssueComments)
	mux.HandleFunc("POST /api/v1/issues/{id}/comments", s.createIssueComment)
	mux.HandleFunc("GET /api/v1/scratchpad", s.listScratchpad)
	mux.HandleFunc("POST /api/v1/scratchpad", s.createScratchpad)
	mux.HandleFunc("PATCH /api/v1/scratchpad/{id}", s.updateScratchpad)
	mux.HandleFunc("DELETE /api/v1/scratchpad/{id}", s.deleteScratchpad)
	mux.HandleFunc("GET /api/v1/files", s.listFiles)
	mux.HandleFunc("GET /api/v1/search", s.search)
	mux.HandleFunc("GET /api/v1/search/status", s.searchStatus)
	mux.HandleFunc("POST /api/v1/files", s.createFile)
	mux.HandleFunc("POST /api/v1/files/upload", s.uploadFile)
	mux.HandleFunc("PATCH /api/v1/files/{id}", s.updateFile)
	mux.HandleFunc("DELETE /api/v1/files/{id}", s.deleteFile)
	mux.Handle("/", web.Handler())
	return recoverer(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	mcpURL := s.mcpURL
	if mcpURL == "" {
		mcpURL = "http://" + r.Host + "/mcp"
	}
	respondJSON(w, http.StatusOK, map[string]string{"mcpUrl": mcpURL})
}

func (s *Server) mcpTools(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, mcp.Tools())
}

func (s *Server) listIssues(w http.ResponseWriter, r *http.Request) {
	issues, err := s.store.ListIssues(r.Context())
	respondStore(w, err, issues, http.StatusOK)
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request) {
	var input store.CreateIssueInput
	if !decodeJSON(w, r, &input) {
		return
	}
	issue, err := s.store.CreateIssue(r.Context(), input)
	respondStore(w, err, issue, http.StatusCreated)
}

func (s *Server) updateIssue(w http.ResponseWriter, r *http.Request) {
	var input store.UpdateIssueInput
	if !decodeJSON(w, r, &input) {
		return
	}
	issue, err := s.store.UpdateIssue(r.Context(), r.PathValue("id"), input)
	respondStore(w, err, issue, http.StatusOK)
}

func (s *Server) getIssueByKey(w http.ResponseWriter, r *http.Request) {
	issue, err := s.store.GetIssueByKey(r.Context(), r.PathValue("key"))
	respondStore(w, err, issue, http.StatusOK)
}

func (s *Server) deleteIssue(w http.ResponseWriter, r *http.Request) {
	version, ok := versionFromQuery(w, r)
	if !ok {
		return
	}
	respondStore(w, s.store.DeleteIssue(r.Context(), r.PathValue("id"), version), nil, http.StatusNoContent)
}

func (s *Server) listIssueComments(w http.ResponseWriter, r *http.Request) {
	comments, err := s.store.ListIssueComments(r.Context(), r.PathValue("id"))
	respondStore(w, err, comments, http.StatusOK)
}

func (s *Server) createIssueComment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Body string `json:"body"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	comment, err := s.store.CreateIssueComment(r.Context(), r.PathValue("id"), input.Body, store.CommentAuthor{Kind: store.CommentAuthorUser, Name: "You"})
	respondStore(w, err, comment, http.StatusCreated)
}

func (s *Server) listScratchpad(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListScratchpadEntries(r.Context())
	respondStore(w, err, entries, http.StatusOK)
}

func (s *Server) createScratchpad(w http.ResponseWriter, r *http.Request) {
	var input store.CreateScratchpadInput
	if !decodeJSON(w, r, &input) {
		return
	}
	entry, err := s.store.CreateScratchpadEntry(r.Context(), input)
	respondStore(w, err, entry, http.StatusCreated)
}

func (s *Server) updateScratchpad(w http.ResponseWriter, r *http.Request) {
	var input store.UpdateScratchpadInput
	if !decodeJSON(w, r, &input) {
		return
	}
	entry, err := s.store.UpdateScratchpadEntry(r.Context(), r.PathValue("id"), input)
	respondStore(w, err, entry, http.StatusOK)
}

func (s *Server) deleteScratchpad(w http.ResponseWriter, r *http.Request) {
	version, ok := versionFromQuery(w, r)
	if !ok {
		return
	}
	respondStore(w, s.store.DeleteScratchpadEntry(r.Context(), r.PathValue("id"), version), nil, http.StatusNoContent)
}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.store.ListFiles(r.Context())
	respondStore(w, err, files, http.StatusOK)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	limit := 25
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			respondError(w, http.StatusBadRequest, "limit must be a number")
			return
		}
		limit = parsed
	}
	var results []store.SearchResult
	var err error
	if s.semantic != nil {
		results, err = s.semantic.Search(r.Context(), r.URL.Query().Get("q"), limit)
	} else {
		results, err = s.store.Search(r.Context(), r.URL.Query().Get("q"), limit)
	}
	respondStore(w, err, results, http.StatusOK)
}

func (s *Server) searchStatus(w http.ResponseWriter, _ *http.Request) {
	if s.semantic == nil {
		respondJSON(w, http.StatusOK, semantic.Status{State: "unavailable", Message: "Semantic search is not configured"})
		return
	}
	respondJSON(w, http.StatusOK, s.semantic.Status())
}

func (s *Server) createFile(w http.ResponseWriter, r *http.Request) {
	var input store.CreateFileInput
	if !decodeJSON(w, r, &input) {
		return
	}
	file, err := s.store.CreateFile(r.Context(), input)
	respondStore(w, err, file, http.StatusCreated)
}

func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	const maxUploadBytes = 5 << 20
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		respondError(w, http.StatusBadRequest, "upload must be a multipart form no larger than 5 MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		respondError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(contents) > maxUploadBytes {
		respondError(w, http.StatusBadRequest, "uploaded file must be no larger than 5 MB")
		return
	}
	if bytesAreBinary(contents) {
		respondError(w, http.StatusUnsupportedMediaType, "only text and Markdown uploads are supported")
		return
	}
	storedPath := strings.TrimSpace(r.FormValue("path"))
	if storedPath == "" {
		storedPath = filepath.Base(header.Filename)
	}
	storedPath = strings.TrimPrefix(path.Clean(strings.ReplaceAll(storedPath, "\\", "/")), "./")
	if storedPath == "." || storedPath == "" || strings.HasPrefix(storedPath, "../") {
		respondError(w, http.StatusBadRequest, "file path is invalid")
		return
	}
	mediaType := header.Header.Get("Content-Type")
	if mediaType == "" || mediaType == "application/octet-stream" {
		mediaType = mediaTypeForPath(storedPath)
	}
	stored, err := s.store.CreateFile(r.Context(), store.CreateFileInput{Path: storedPath, Content: string(contents), MediaType: mediaType})
	respondStore(w, err, stored, http.StatusCreated)
}

func (s *Server) updateFile(w http.ResponseWriter, r *http.Request) {
	var input store.UpdateFileInput
	if !decodeJSON(w, r, &input) {
		return
	}
	file, err := s.store.UpdateFile(r.Context(), r.PathValue("id"), input)
	respondStore(w, err, file, http.StatusOK)
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) {
	version, ok := versionFromQuery(w, r)
	if !ok {
		return
	}
	respondStore(w, s.store.DeleteFile(r.Context(), r.PathValue("id"), version), nil, http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid request body: %v", err))
		return false
	}
	return true
}

func versionFromQuery(w http.ResponseWriter, r *http.Request) (int64, bool) {
	version, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	if err != nil || version < 1 {
		respondError(w, http.StatusBadRequest, "version query parameter is required")
		return 0, false
	}
	return version, true
}

func respondStore(w http.ResponseWriter, err error, payload any, successStatus int) {
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			respondError(w, http.StatusNotFound, "resource not found")
		case errors.Is(err, store.ErrConflict):
			respondError(w, http.StatusConflict, "resource was modified by another client")
		default:
			respondError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	if successStatus == http.StatusNoContent {
		w.WriteHeader(successStatus)
		return
	}
	respondJSON(w, successStatus, payload)
}

func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{"error": message})
}

func bytesAreBinary(contents []byte) bool {
	for _, value := range contents {
		if value == 0 {
			return true
		}
	}
	return false
}

func mediaTypeForPath(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".md", ".markdown":
		return "text/markdown"
	case ".json":
		return "application/json"
	case ".yaml", ".yml":
		return "application/yaml"
	case ".csv":
		return "text/csv"
	default:
		return "text/plain"
	}
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				respondError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
