// Package mcp exposes the project-local store through the Model Context
// Protocol. It deliberately has no network client or shared state: every
// instance only operates on the database opened by its trackd process.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/manua/track-mcp/internal/semantic"
	"github.com/manua/track-mcp/internal/store"
)

const protocolVersion = "2025-11-25"

type Server struct {
	store            *store.Store
	semantic         *semantic.Service
	allowRemotePeers bool
}

func NewServer(dataStore *store.Store, semanticSearch *semantic.Service, allowRemotePeers ...bool) *Server {
	server := &Server{store: dataStore, semantic: semanticSearch}
	if len(allowRemotePeers) > 0 {
		server.allowRemotePeers = allowRemotePeers[0]
	}
	return server
}

func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.serveHTTP) }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.allowRemotePeers && !localRemote(r.RemoteAddr) {
		http.Error(w, "the local MCP server only accepts loopback connections", http.StatusForbidden)
		return
	}
	if !validOrigin(r) {
		http.Error(w, "origin is not allowed", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "this MCP endpoint accepts JSON-RPC POST requests", http.StatusMethodNotAllowed)
		return
	}
	if !acceptsJSON(r.Header.Get("Accept")) {
		http.Error(w, "Accept must include application/json", http.StatusNotAcceptable)
		return
	}
	if headerVersion := r.Header.Get("MCP-Protocol-Version"); headerVersion != "" && negotiatedVersion(headerVersion) == "" {
		http.Error(w, "unsupported MCP protocol version", http.StatusBadRequest)
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(contentType, "application/json") {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	var message request
	if err := decoder.Decode(&message); err != nil || message.JSONRPC != "2.0" || strings.TrimSpace(message.Method) == "" {
		s.writeError(w, message.ID, -32600, "invalid JSON-RPC request")
		return
	}
	if len(message.ID) == 0 || string(message.ID) == "null" {
		// MCP notifications intentionally do not receive a JSON-RPC response.
		w.WriteHeader(http.StatusAccepted)
		return
	}

	result, callErr := s.handle(r.Context(), message)
	if callErr != nil {
		var rpc *rpcError
		if errors.As(callErr, &rpc) {
			s.writeError(w, message.ID, rpc.Code, rpc.Message)
			return
		}
		s.writeError(w, message.ID, -32603, "internal server error")
		return
	}
	s.writeJSON(w, http.StatusOK, response{JSONRPC: "2.0", ID: message.ID, Result: result})
}

func (s *Server) handle(ctx context.Context, message request) (any, error) {
	switch message.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil {
			return nil, invalidParams(err)
		}
		version := negotiatedVersion(params.ProtocolVersion)
		if version == "" {
			return nil, &rpcError{Code: -32602, Message: "unsupported MCP protocol version"}
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}, "prompts": map[string]any{}, "resources": map[string]any{}},
			"serverInfo":      map[string]string{"name": "trackd", "version": "0.1.0"},
			"instructions":    "trackd is a project-local issue tracker. Use issue keys such as TRK-42 when referring to issues.",
		}, nil
	case "notifications/initialized", "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": Tools()}, nil
	case "resources/list":
		return map[string]any{"resources": resources()}, nil
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil {
			return nil, invalidParams(err)
		}
		contents, err := readResource(params.URI)
		if err != nil {
			return nil, invalidParams(err)
		}
		return map[string]any{"contents": []map[string]string{{"uri": params.URI, "mimeType": "text/markdown", "text": contents}}}, nil
	case "prompts/list":
		return map[string]any{"prompts": prompts()}, nil
	case "prompts/get":
		var params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil {
			return nil, invalidParams(err)
		}
		prompt, err := getPrompt(params.Name, params.Arguments)
		if err != nil {
			return nil, invalidParams(err)
		}
		return prompt, nil
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil {
			return nil, invalidParams(err)
		}
		if len(params.Arguments) == 0 {
			params.Arguments = json.RawMessage(`{}`)
		}
		payload, err := s.callTool(ctx, params.Name, params.Arguments)
		if err != nil {
			return toolError(err), nil
		}
		return toolResult(payload), nil
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found"}
	}
}

func (s *Server) callTool(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "list_issues":
		return s.store.ListIssues(ctx)
	case "get_issue":
		var input struct {
			Key string `json:"key"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.GetIssueByKey(ctx, input.Key)
	case "create_issue":
		var input store.CreateIssueInput
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.CreateIssue(ctx, input)
	case "update_issue":
		var input struct {
			ID string `json:"id"`
			store.UpdateIssueInput
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.UpdateIssue(ctx, input.ID, input.UpdateIssueInput)
	case "delete_issue":
		var input struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.store.DeleteIssue(ctx, input.ID, input.Version)
	case "list_issue_comments":
		var input struct {
			IssueKey string `json:"issue_key"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		issue, err := s.store.GetIssueByKey(ctx, input.IssueKey)
		if err != nil {
			return nil, err
		}
		return s.store.ListIssueComments(ctx, issue.ID)
	case "add_issue_comment":
		var input struct {
			IssueKey   string `json:"issue_key"`
			Body       string `json:"body"`
			AuthorName string `json:"author_name"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		issue, err := s.store.GetIssueByKey(ctx, input.IssueKey)
		if err != nil {
			return nil, err
		}
		return s.store.CreateIssueComment(ctx, issue.ID, input.Body, store.CommentAuthor{Kind: store.CommentAuthorAgent, Name: input.AuthorName})
	case "list_scratchpad":
		return s.store.ListScratchpadEntries(ctx)
	case "create_scratchpad_note":
		var input store.CreateScratchpadInput
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.CreateScratchpadEntry(ctx, input)
	case "update_scratchpad_note":
		var input struct {
			ID string `json:"id"`
			store.UpdateScratchpadInput
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.UpdateScratchpadEntry(ctx, input.ID, input.UpdateScratchpadInput)
	case "delete_scratchpad_note":
		var input struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.store.DeleteScratchpadEntry(ctx, input.ID, input.Version)
	case "list_files":
		return s.store.ListFiles(ctx)
	case "get_file_contents":
		var input struct {
			ID string `json:"id"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.GetFile(ctx, input.ID)
	case "create_file":
		var input store.CreateFileInput
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.CreateFile(ctx, input)
	case "update_file":
		var input struct {
			ID string `json:"id"`
			store.UpdateFileInput
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return s.store.UpdateFile(ctx, input.ID, input.UpdateFileInput)
	case "delete_file":
		var input struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.store.DeleteFile(ctx, input.ID, input.Version)
	case "search":
		var input struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		if input.Limit < 1 || input.Limit > 100 {
			input.Limit = 25
		}
		if s.semantic != nil {
			return s.semantic.Search(ctx, input.Query, input.Limit)
		}
		return s.store.Search(ctx, input.Query, input.Limit)
	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

func toolResult(payload any) map[string]any {
	encoded, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(encoded)}}}
}

func toolError(err error) map[string]any {
	message := err.Error()
	if errors.Is(err, store.ErrNotFound) {
		message = "resource not found"
	}
	if errors.Is(err, store.ErrConflict) {
		message = "resource was modified by another client; fetch it again and retry"
	}
	return map[string]any{"content": []map[string]string{{"type": "text", "text": message}}, "isError": true}
}

func decodeArgs(args json.RawMessage, target any) error {
	decoder := json.NewDecoder(strings.NewReader(string(args)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return invalidParams(err)
	}
	return nil
}

func invalidParams(err error) error {
	return &rpcError{Code: -32602, Message: "invalid parameters: " + err.Error()}
}

func (s *Server) writeError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	s.writeJSON(w, http.StatusOK, response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func acceptsJSON(accept string) bool {
	return accept == "" || strings.Contains(accept, "application/json") || strings.Contains(accept, "*/*")
}

func validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func localRemote(remoteAddr string) bool {
	if remoteAddr == "" {
		return true
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func negotiatedVersion(version string) string {
	switch version {
	case "2025-03-26", "2025-06-18", "2025-11-25":
		return version

	default:
		return ""
	}
}

func schema(properties map[string]any, required ...string) map[string]any {
	value := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		value["required"] = required
	}
	return value
}

func stringField(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}
func numberField(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

// Tools is the public catalog used by both the MCP transport and portal.
func Tools() []Tool {
	issueProperties := map[string]any{"title": stringField("Short issue title"), "description": stringField("Optional Markdown description"), "status": map[string]any{"type": "string", "enum": []string{"open", "in_progress", "done", "closed"}}, "priority": map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "urgent"}}}
	return []Tool{
		{Name: "list_issues", Description: "List all issues in this local project, newest activity first.", InputSchema: schema(map[string]any{})},
		{Name: "get_issue", Description: "Get one issue by its stable key, such as TRK-42.", InputSchema: schema(map[string]any{"key": stringField("Issue key, for example TRK-42")}, "key")},
		{Name: "create_issue", Description: "Create a local issue. Defaults are open status and medium priority.", InputSchema: schema(issueProperties, "title")},
		{Name: "update_issue", Description: "Update an issue. Use its id and current version returned by get_issue or list_issues.", InputSchema: schema(map[string]any{"id": stringField("Issue ID"), "version": numberField("Current issue version"), "title": issueProperties["title"], "description": issueProperties["description"], "status": issueProperties["status"], "priority": issueProperties["priority"]}, "id", "version")},
		{Name: "delete_issue", Description: "Delete an issue using its id and current version.", InputSchema: schema(map[string]any{"id": stringField("Issue ID"), "version": numberField("Current issue version")}, "id", "version")},
		{Name: "list_issue_comments", Description: "List comments for an issue key.", InputSchema: schema(map[string]any{"issue_key": stringField("Issue key, for example TRK-42")}, "issue_key")},
		{Name: "add_issue_comment", Description: "Add an agent-authored comment to an issue.", InputSchema: schema(map[string]any{"issue_key": stringField("Issue key"), "body": stringField("Comment text"), "author_name": stringField("Optional agent display name")}, "issue_key", "body")},
		{Name: "list_scratchpad", Description: "List durable project-local scratchpad notes.", InputSchema: schema(map[string]any{})},
		{Name: "create_scratchpad_note", Description: "Create a durable scratchpad note.", InputSchema: schema(map[string]any{"body": stringField("Note text, Markdown allowed")}, "body")},
		{Name: "update_scratchpad_note", Description: "Replace a scratchpad note using its id and current version.", InputSchema: schema(map[string]any{"id": stringField("Note ID"), "body": stringField("New note text"), "version": numberField("Current note version")}, "id", "body", "version")},
		{Name: "delete_scratchpad_note", Description: "Delete a scratchpad note using its id and current version.", InputSchema: schema(map[string]any{"id": stringField("Note ID"), "version": numberField("Current note version")}, "id", "version")},
		{Name: "list_files", Description: "List all text and Markdown files stored in this project.", InputSchema: schema(map[string]any{})},
		{Name: "get_file_contents", Description: "Read one stored text or Markdown file, including its complete content. Use list_files first to find its id.", InputSchema: schema(map[string]any{"id": stringField("Stored file ID")}, "id")},
		{Name: "create_file", Description: "Store a text or Markdown file in the project database.", InputSchema: schema(map[string]any{"path": stringField("Logical file path"), "content": stringField("File text"), "mediaType": stringField("Optional media type; defaults to text/plain")}, "path", "content")},
		{Name: "update_file", Description: "Update a stored file using its id and current version.", InputSchema: schema(map[string]any{"id": stringField("File ID"), "version": numberField("Current file version"), "path": stringField("Optional replacement path"), "content": stringField("Optional replacement text"), "mediaType": stringField("Optional replacement media type")}, "id", "version")},
		{Name: "delete_file", Description: "Delete a stored file using its id and current version.", InputSchema: schema(map[string]any{"id": stringField("File ID"), "version": numberField("Current file version")}, "id", "version")},
		{Name: "search", Description: "Search issues, comments, scratchpad notes, and stored files. Includes exact, typo-tolerant, and local semantic matches when the embedding model is ready.", InputSchema: schema(map[string]any{"query": stringField("Search query"), "limit": numberField("Optional result limit, up to 100")}, "query")},
	}
}

func resources() []map[string]string {
	return []map[string]string{
		{"uri": "trackd://guide", "name": "trackd guide", "title": "How to use trackd", "description": "Project-local workflow, tool conventions, and concurrency rules.", "mimeType": "text/markdown"},
		{"uri": "trackd://agent-workflows", "name": "trackd agent workflows", "title": "Common agent workflows", "description": "Examples for issues, handoff summaries, and research notes.", "mimeType": "text/markdown"},
	}
}

func readResource(uri string) (string, error) {
	switch uri {
	case "trackd://guide":
		return `# trackd

trackd is the connected project's local workspace. It stores issues, agent comments, scratchpad notes, text/Markdown files, and search indexes in that project's SQLite database. It does not send project contents to a hosted issue tracker.

## Working safely

- Use stable issue keys such as TRK-42 when discussing an issue.
- Call get_issue or a list tool before an update or delete. Mutations require the current id and version to avoid overwriting another agent's work.
- Use add_issue_comment for progress, decisions, and handoff context. MCP-created comments are marked as agent-authored.
- Use scratchpad notes for temporary but durable working context. Use stored files for named Markdown research, plans, or handoff documents.
- Search before creating a duplicate. The search tool covers exact, typo-tolerant, and local semantic matches when ready.
`, nil
	case "trackd://agent-workflows":
		return `# Common trackd workflows

## Create and work an issue

1. Search for related work.
2. Create an issue with a concise title, description, status, and priority.
3. Add agent comments when you make a decision, reach a milestone, or hand off.
4. Fetch the issue again before changing it so its version is current.

## Save a handoff summary

Create a scratchpad note containing the goal, changes made, verification, open questions, and the next recommended action. This survives agent context changes.

## Save research

Create a Markdown file with a descriptive path such as research/auth-options.md. Include sources, conclusion, constraints, and follow-up actions. Use get_file_contents to read it later.
`, nil
	default:
		return "", fmt.Errorf("unknown resource URI %q", uri)
	}
}

func prompts() []map[string]any {
	return []map[string]any{
		{"name": "trackd", "title": "Use trackd", "description": "Work with this project's local tracker. Example: create an issue, save a summary, or store research.", "arguments": []map[string]any{{"name": "task", "description": "What to save or manage in trackd", "required": true}}},
		{"name": "trackd_save_summary", "title": "Save current summary", "description": "Save a durable handoff summary to the scratchpad.", "arguments": []map[string]any{{"name": "summary", "description": "Summary to save", "required": true}}},
		{"name": "trackd_save_research", "title": "Save research", "description": "Store research as a named Markdown file.", "arguments": []map[string]any{{"name": "path", "description": "Markdown path, for example research/topic.md", "required": true}, {"name": "research", "description": "Research content to save", "required": true}}},
	}
}

func getPrompt(name string, arguments map[string]string) (map[string]any, error) {
	var text, description string
	switch name {
	case "trackd":
		task := strings.TrimSpace(arguments["task"])
		if task == "" {
			return nil, fmt.Errorf("task is required")
		}
		description = "Use trackd for a project-local task"
		text = "Use the connected trackd tools to complete this request in the current project: " + task + `

Read the trackd://guide resource if you need the workflow. Search before creating duplicates. For updates or deletes, fetch the resource first and use its current id and version. Add agent-authored comments to record meaningful progress.`
	case "trackd_save_summary":
		summary := strings.TrimSpace(arguments["summary"])
		if summary == "" {
			return nil, fmt.Errorf("summary is required")
		}
		description = "Save a durable scratchpad handoff summary"
		text = "Use create_scratchpad_note to save this durable current-work summary exactly as useful Markdown:\n\n" + summary
	case "trackd_save_research":
		filePath, research := strings.TrimSpace(arguments["path"]), strings.TrimSpace(arguments["research"])
		if filePath == "" || research == "" {
			return nil, fmt.Errorf("path and research are required")
		}
		description = "Save research as a project-local Markdown file"
		text = "Use create_file to save the following research as text/markdown at path `" + filePath + "`:\n\n" + research
	default:
		return nil, fmt.Errorf("unknown prompt %q", name)
	}
	return map[string]any{"description": description, "messages": []map[string]any{{"role": "user", "content": map[string]string{"type": "text", "text": text}}}}, nil
}
